package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// fileModeSource is a disk source that can keep the mounted file systems
// of a Linux disk set as files beside the blocks, the helper on Linux. Its
// restore targets bring those files back.
type fileModeSource interface {
	OpenFiles(ctx context.Context, ids []diskimage.Identity, mode string, r linuxdisk.FileRepo) ([]diskimage.Disk, error)
}

// filesTarget is a restore target that brings back what a file mode image
// keeps as files, once the image's blocks are on it.
type filesTarget interface {
	RestoreFiles(ctx context.Context, records, keys map[string][]byte, r linuxdisk.FileRepo, progress func(phase string, done float64)) ([]linuxdisk.Note, error)
}

// keyChecker tries the passphrases of a restore of a file mode image on the
// LUKS headers the image kept, before anything is written.
type keyChecker interface {
	CheckKeys(ctx context.Context, records, keys map[string][]byte) error
}

var (
	errDiskFilesNeedHelper = errors.New("this image keeps the files of its Linux system apart from the blocks, and only BombVault on Linux or the rescue stick can put them back. Start the rescue stick to restore it here")
	errPartitionInFiles    = errors.New("this image keeps the files of this partition apart from its blocks, so it comes back only with a restore of the whole disk")
)

// filesFirst opens the disks of a set through open instead of Open.
type filesFirst struct {
	diskimage.Source
	open func(ctx context.Context, ids []diskimage.Identity) ([]diskimage.Disk, error)
}

func (s filesFirst) Open(ctx context.Context, ids []diskimage.Identity) ([]diskimage.Disk, error) {
	return s.open(ctx, ids)
}

// resticEnv is an engine that hands out the environment its restic runs
// in, for the helper's restic to open the same repository.
type resticEnv interface {
	Env(m restic.Mode) []string
}

// fileRepo is where the helper's restic finds repo, with tags for the
// snapshots it makes there.
func fileRepo(eng ResticEngine, repo string, mode restic.Mode, tags ...string) (linuxdisk.FileRepo, error) {
	e, ok := engineAs[resticEnv](eng)
	if !ok {
		return linuxdisk.FileRepo{}, errors.New("this restic engine can't hand its repository on to the disk image helper")
	}
	return linuxdisk.FileRepo{Location: repo, Env: e.Env(mode), Host: mode.BackupHost(), Tags: tags}, nil
}

// newRunID names one run of a disk set for its run tag.
func newRunID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// forgetRun drops every snapshot a failed run left, so no file set lies in
// the repository without the image that names it.
func (s *Service) forgetRun(ctx context.Context, r diskimage.Repo, run string) {
	snaps, err := r.Snapshots(ctx, diskimage.RunTag(run))
	if err != nil {
		log.Printf("api: disks: list the snapshots of a failed run: %v", scrubError(err)) //nolint:gosec // G706: an error of restic
		return
	}
	var ids []string
	for _, sn := range snaps {
		ids = append(ids, sn.ID)
	}
	if len(ids) == 0 {
		return
	}
	if err := r.Forget(ctx, ids); err != nil {
		log.Printf("api: disks: forget the snapshots of a failed run: %v", scrubError(err)) //nolint:gosec // G706: an error of restic
	}
}

// diskSnapshot tells whether sn is a disk image or a file set of one.
func diskSnapshot(sn restic.Snapshot) bool {
	return slices.ContainsFunc(sn.Tags, func(t string) bool {
		return strings.HasPrefix(t, diskimage.SetTag("")) || strings.HasPrefix(t, diskimage.FilesTag(""))
	})
}

// looseFiles are the IDs of the file sets among snaps whose image is not
// among them. An image and its file sets share their run's tag.
func looseFiles(snaps []restic.Snapshot) []string {
	kept := map[string]bool{}
	for _, sn := range snaps {
		if slices.ContainsFunc(sn.Tags, func(t string) bool { return strings.HasPrefix(t, diskimage.SetTag("")) }) {
			for _, t := range sn.Tags {
				if strings.HasPrefix(t, diskimage.RunTag("")) {
					kept[t] = true
				}
			}
		}
	}
	var loose []string
	for _, sn := range snaps {
		files := slices.ContainsFunc(sn.Tags, func(t string) bool { return strings.HasPrefix(t, diskimage.FilesTag("")) })
		if files && !slices.ContainsFunc(sn.Tags, func(t string) bool { return kept[t] }) {
			loose = append(loose, sn.ID)
		}
	}
	return loose
}

// forgetLooseFilesAt drops the file sets at repo whose image is gone, as the
// keep rule of a target let it go.
func (s *Service) forgetLooseFilesAt(ctx context.Context, repo string, mode restic.Mode) error {
	snaps, err := s.listSnapshots(ctx, repo, mode)
	if err != nil {
		return err
	}
	if loose := looseFiles(snaps); len(loose) > 0 {
		return s.engine.Forget(ctx, repo, loose, false, mode)
	}
	return nil
}

// forgetLooseFiles drops the file sets whose image the keep rule let go.
func (s *Service) forgetLooseFiles(ctx context.Context, setID string, r diskimage.Repo) {
	var snaps []restic.Snapshot
	for _, tag := range []string{diskimage.FilesTag(setID), diskimage.SetTag(setID)} {
		found, err := r.Snapshots(ctx, tag)
		if err != nil {
			return
		}
		for _, sn := range found {
			snaps = append(snaps, restic.Snapshot{ID: sn.ID, Tags: sn.Tags})
		}
	}
	loose := looseFiles(snaps)
	if len(loose) == 0 {
		return
	}
	if err := r.Forget(ctx, loose); err != nil {
		log.Printf("api: disks: forget the file sets of images the keep rule let go: %v", scrubError(err)) //nolint:gosec // G706: an error of restic
	}
}

// fileModeImage reads what a file mode image of a Linux disk set needs for
// a restore, before anything is written, and the passphrases it asks for:
// nil when the disk holds blocks alone.
func (s *Service) fileModeImage(ctx context.Context, repo diskimage.Repo, image string, disk diskimage.SnapshotDisk) (map[string][]byte, []linuxdisk.Secret, error) {
	if disk.Layout.System["linux.mode"] != linuxdisk.ModeFiles {
		return nil, nil, nil
	}
	src, err := s.diskSource()
	if err != nil {
		return nil, nil, err
	}
	if _, ok := src.(fileModeSource); !ok {
		return nil, nil, errDiskFilesNeedHelper
	}
	records, err := diskimage.ReadRecords(ctx, repo, image, disk.Manifest.Key)
	if err != nil {
		return nil, nil, err
	}
	im, _, err := linuxdisk.ReadImage(records)
	if err != nil {
		return nil, nil, err
	}
	if n := len(im.Stack.Disks()); n > 1 {
		return nil, nil, fmt.Errorf("this image spans %d disks, and the app can only restore an image of one disk", n)
	}
	secrets, err := im.Secrets()
	if err != nil {
		return nil, nil, err
	}
	return records, secrets, nil
}

// checkKeys tells whether keys open every encrypted volume of the file mode
// image of records, before anything is written.
func (s *Service) checkKeys(ctx context.Context, records, keys map[string][]byte) error {
	src, err := s.diskSource()
	if err != nil {
		return err
	}
	kc, ok := src.(keyChecker)
	if !ok {
		return errDiskFilesNeedHelper
	}
	return kc.CheckKeys(ctx, records, keys)
}

// restoreFiles brings back the files of a file mode image once its blocks
// are on t, and leaves the notes of the restore on the job.
func restoreFiles(ctx context.Context, t diskimage.Target, records, keys map[string][]byte, r linuxdisk.FileRepo, job *diskRestoreJob, blocks float64) error {
	ft, ok := t.(filesTarget)
	if !ok {
		return errDiskFilesNeedHelper
	}
	notes, err := ft.RestoreFiles(ctx, records, keys, r, func(phase string, done float64) {
		switch phase {
		case "files":
			job.progress(100 * (blocks + done*(1-blocks)))
		case "boot":
			if job.snapshot().Phase != "boot" {
				job.setPhase("boot")
			}
			job.progress(100 * done)
		}
	})
	if err != nil {
		return err
	}
	job.mu.Lock()
	job.view.Notes = notes
	job.mu.Unlock()
	return nil
}

// imageFileRoots returns the file systems a disk of a file mode image keeps
// as files, read through repo under ctx, or nil when it keeps blocks alone.
func imageFileRoots(ctx context.Context, repo diskimage.Repo, image string, disk diskimage.SnapshotDisk) ([]diskimage.FileRoot, error) {
	if disk.Layout.System["linux.mode"] != linuxdisk.ModeFiles {
		return nil, nil
	}
	records, err := diskimage.ReadRecords(ctx, repo, image, disk.Manifest.Key)
	if err != nil {
		return nil, err
	}
	im, _, err := linuxdisk.ReadImage(records)
	if err != nil {
		return nil, err
	}
	out := make([]diskimage.FileRoot, len(im.Files))
	for i, snap := range im.Files {
		set := im.Plan.Files[i]
		out[i] = diskimage.FileRoot{
			Mount: set.Target, Kind: set.FSType, UUID: set.UUID, Label: set.Label,
			Files: diskimage.OpenSnapshotFiles(ctx, repo, snap.ID, snap.Path),
		}
	}
	return out, nil
}
