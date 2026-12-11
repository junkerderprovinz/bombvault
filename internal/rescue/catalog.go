package rescue

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
	"github.com/junkerderprovinz/bombvault/internal/progress"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// ResticCatalog reads disk images with restic, by the layout the image core
// writes.
type ResticCatalog struct {
	Restic restic.Restic
	// Work holds the staging and cache folders of a backup.
	Work string
}

var _ Catalog = ResticCatalog{}

// readRepo is a repository the stick only reads from.
type readRepo struct {
	r    restic.Restic
	repo Repo
}

var errReadOnly = errors.New("the rescue stick only reads from a repository")

func (rr readRepo) Snapshots(ctx context.Context, tag string) ([]diskimage.Snapshot, error) {
	snaps, err := rr.r.Snapshots(ctx, rr.repo.Location, rr.repo.Mode)
	if err != nil {
		return nil, err
	}
	var out []diskimage.Snapshot
	for _, s := range snaps {
		for _, t := range s.Tags {
			if t == tag {
				at, _ := time.Parse(time.RFC3339Nano, s.Time)
				out = append(out, diskimage.Snapshot{ID: s.ID, Time: at, Tags: s.Tags})
				break
			}
		}
	}
	return out, nil
}

func (rr readRepo) Files(ctx context.Context, snap, dir string) ([]backup.BlockNode, error) {
	nodes, err := rr.r.LsTreeTimes(ctx, rr.repo.Location, snap, dir, rr.repo.Mode)
	if err != nil {
		return nil, err
	}
	var out []backup.BlockNode
	for _, n := range nodes {
		if n.Type == "file" {
			rel, _ := filepath.Rel(dir, n.Path)
			out = append(out, backup.BlockNode{Name: filepath.ToSlash(rel), Size: n.Size, Mtime: n.Mtime})
		}
	}
	return out, nil
}

func (rr readRepo) Dump(ctx context.Context, snapshotID, p string, w io.Writer) error {
	return rr.r.DumpRaw(ctx, rr.repo.Location, snapshotID, p, w, rr.repo.Mode)
}

func (readRepo) Backup(context.Context, string, string, []string) (backup.BlockBackup, error) {
	return backup.BlockBackup{}, errReadOnly
}

func (readRepo) Forget(context.Context, []string) error { return errReadOnly }

// writeRepo is a repository the stick backs a disk up into.
type writeRepo struct {
	readRepo
}

func (w writeRepo) Backup(ctx context.Context, dir, parent string, tags []string) (backup.BlockBackup, error) {
	sum, err := w.r.BackupDirFrom(ctx, w.repo.Location, dir, parent, tags, w.repo.Mode)
	if err != nil {
		return backup.BlockBackup{}, err
	}
	return backup.BlockBackup{
		Summary: backup.Summary{SnapshotID: sum.SnapshotID, Bytes: int64(sum.BytesAdded)},
		New:     sum.FilesNew, Changed: sum.FilesChanged, Unmodified: sum.FilesUnmodified,
	}, nil
}

func (w writeRepo) Forget(ctx context.Context, ids []string) error {
	return w.r.Forget(ctx, w.repo.Location, ids, false, w.repo.Mode)
}

// Backup writes an image of disks from src into repo, staged and cached
// below Work for set.
func (c ResticCatalog) Backup(ctx context.Context, repo Repo, set string, src diskimage.Source, disks []diskimage.Identity) (diskimage.BackupResult, error) {
	stage, cache := filepath.Join(c.Work, "backup", set, "stage"), filepath.Join(c.Work, "backup", set, "cache")
	for _, dir := range []string{stage, cache} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return diskimage.BackupResult{}, err
		}
	}
	return diskimage.Backup(ctx, diskimage.BackupOptions{
		SetID:    set,
		Source:   src,
		Disks:    disks,
		Repo:     writeRepo{readRepo{r: c.Restic, repo: repo}},
		StageDir: stage,
		CacheDir: cache,
		Budget:   stageBytes,
	})
}

// stageBytes bounds what one restic run of a backup stages. The stick keeps
// its files in memory.
const stageBytes = 256 << 20

// readCacheBytes bounds the segments the files of one image keep in memory.
const readCacheBytes = 128 << 20

// Open reads disk of img from its repository.
func (c ResticCatalog) Open(ctx context.Context, img Image, disk int) (io.ReaderAt, error) {
	segments := int(readCacheBytes / diskimage.SegmentSize(img.Disks[disk].Identity.Size))
	return diskimage.OpenReader(ctx, readRepo{r: c.Restic, repo: img.Repo}, img.ID, img.Keys[disk], max(2, segments))
}

// diskTagPrefix starts the tag of every finished image of a disk set.
const diskTagPrefix = "disk:"

// Images lists the finished images in repo with the layout of every disk.
func (c ResticCatalog) Images(ctx context.Context, repo Repo) ([]Image, error) {
	snaps, err := c.Restic.Snapshots(ctx, repo.Location, repo.Mode)
	if err != nil {
		return nil, err
	}
	added := map[string]int64{}
	if metas, err := c.Restic.SnapshotsMeta(ctx, repo.Location, repo.Mode); err == nil {
		for _, m := range metas {
			if m.Summary != nil {
				added[m.ID] = int64(m.Summary.DataAdded) //nolint:gosec // G115: a repository holds far less than 2^63 bytes
			}
		}
	}
	rr := readRepo{r: c.Restic, repo: repo}
	var out []Image
	for _, s := range snaps {
		set := ""
		for _, t := range s.Tags {
			if id, ok := strings.CutPrefix(t, diskTagPrefix); ok {
				set = id
			}
		}
		if set == "" {
			continue
		}
		img, err := c.image(ctx, rr, s, set)
		if err != nil {
			return nil, err
		}
		img.Added = added[s.ID]
		out = append(out, img)
	}
	return out, nil
}

func (c ResticCatalog) image(ctx context.Context, rr readRepo, s restic.Snapshot, set string) (Image, error) {
	at, _ := time.Parse(time.RFC3339Nano, s.Time)
	img := Image{ID: s.ID, Repo: rr.repo, Host: s.Hostname, SetID: set, At: at}
	var keys struct {
		Disks []string `json:"disks"`
		Name  string   `json:"name"`
	}
	if err := dumpJSON(ctx, rr, s.ID, "/"+diskimage.SetManifestName, &keys); err != nil {
		return Image{}, err
	}
	img.SetName = keys.Name
	for _, key := range keys.Disks {
		var m diskimage.Manifest
		if err := dumpJSON(ctx, rr, s.ID, path.Join("/", key, diskimage.ManifestName), &m); err != nil {
			return Image{}, err
		}
		var l diskimage.Layout
		if err := dumpJSON(ctx, rr, s.ID, path.Join("/", key, "layout", "layout.json"), &l); err != nil {
			return Image{}, err
		}
		if l.Identity.Size == 0 {
			l.Identity = m.Identity
		}
		img.Keys = append(img.Keys, key)
		img.Disks = append(img.Disks, l)
		img.Stored = append(img.Stored, m.Used)
	}
	return img, nil
}

func dumpJSON(ctx context.Context, rr readRepo, snap, p string, v any) error {
	var buf bytes.Buffer
	if err := rr.Dump(ctx, snap, p, &buf); err != nil {
		return err
	}
	return json.Unmarshal(buf.Bytes(), v)
}

// Plan works out how disk of img goes onto a disk like target.
func (c ResticCatalog) Plan(ctx context.Context, img Image, disk int, target diskimage.Identity, grow string) (*diskimage.Plan, error) {
	return diskimage.PlanRestore(ctx, readRepo{r: c.Restic, repo: img.Repo}, img.ID, img.Keys[disk], target, grow)
}

// Restore writes the disk of plan onto t.
func (c ResticCatalog) Restore(ctx context.Context, img Image, plan *diskimage.Plan, t diskimage.Target, twoWay bool, report func(done float64)) error {
	ctx = progress.WithSink(ctx, func(pct float64) { report(pct / 100) })
	_, err := diskimage.Restore(ctx, diskimage.RestoreOptions{Repo: readRepo{r: c.Restic, repo: img.Repo}, Plan: plan, Target: t, TwoWay: twoWay})
	return err
}

// Records reads the records disk of img keeps beside its layout, with the
// file sets they name as img's repository holds them: a copy into another
// repository gives every snapshot a new ID.
func (c ResticCatalog) Records(ctx context.Context, img Image, disk int) (map[string][]byte, error) {
	recs, err := diskimage.ReadRecords(ctx, readRepo{r: c.Restic, repo: img.Repo}, img.ID, img.Keys[disk])
	if err != nil {
		return nil, err
	}
	if _, ok := recs[linuxdisk.RecordFiles]; !ok {
		return recs, nil
	}
	snaps, err := c.Restic.Snapshots(ctx, img.Repo.Location, img.Repo.Mode)
	if err != nil {
		return nil, err
	}
	return recs, fileSetsHere(recs, snaps)
}

// fileSetsHere points the file sets the records name at the snapshots in
// snaps that hold them, the snapshots themselves or their copies.
func fileSetsHere(recs map[string][]byte, snaps []restic.Snapshot) error {
	b, ok := recs[linuxdisk.RecordFiles]
	if !ok {
		return nil
	}
	var files []linuxdisk.FileSnapshot
	if err := json.Unmarshal(b, &files); err != nil {
		return err
	}
	for i, f := range files {
		j := slices.IndexFunc(snaps, func(s restic.Snapshot) bool { return s.ID == f.ID })
		if j < 0 {
			j = slices.IndexFunc(snaps, func(s restic.Snapshot) bool { return restic.Identity(s) == f.ID })
		}
		if j < 0 {
			return fmt.Errorf("the files of %s aren't in this repository, so this image can't come back from here. Restore it from the repository it was taken into", f.Path)
		}
		files[i].ID = snaps[j].ID
	}
	b, err := json.Marshal(files)
	recs[linuxdisk.RecordFiles] = b
	return err
}

// RestoreFiles restores the file set snap of img into the folder target.
// restic tells no share done of such a restore, so report hears only its end.
func (c ResticCatalog) RestoreFiles(ctx context.Context, img Image, snap linuxdisk.FileSnapshot, target string, report func(done float64)) error {
	if err := c.Restic.RestoreSubtreeTo(ctx, img.Repo.Location, snap.ID, snap.Path, target, img.Repo.Mode); err != nil {
		return err
	}
	report(1)
	return nil
}
