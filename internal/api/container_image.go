package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// imageIdentityPrefix starts the identity tag of the snapshot that holds the
// image of a container, taken when no registry has that image. Which image it
// is stands in the tag imageTagPrefix starts, as on the container's backups.
const imageIdentityPrefix = "image:"

// imageStdinPath is the path the image is stored under inside its snapshot.
func imageStdinPath(name string) string { return "/image/" + name + ".tar" }

// imageSaveLimit ends a save that hangs, and with it the wait of the backup.
const imageSaveLimit = 6*time.Hour + 30*time.Minute

// isImageSnapshot reports whether sn holds an image rather than a backup. A
// container's own backup names its image too and can carry a tag added by hand.
func isImageSnapshot(sn restic.Snapshot) bool {
	return taggedImage(sn.Tags) != "" && nameUnder(sn, imageIdentityPrefix) != "" && nameUnder(sn, "container:") == ""
}

// nameUnder is the name in the first tag of sn that starts with prefix.
func nameUnder(sn restic.Snapshot, prefix string) string {
	for _, tag := range sn.Tags {
		if name, ok := strings.CutPrefix(tag, prefix); ok {
			return name
		}
	}
	return ""
}

// withoutImages leaves the saved images out of a listing whose snapshots are
// counted or shown as backups.
func withoutImages(snaps []restic.Snapshot) []restic.Snapshot {
	return slices.DeleteFunc(slices.Clone(snaps), isImageSnapshot)
}

func holdsImages(snaps []restic.Snapshot) bool { return slices.ContainsFunc(snaps, isImageSnapshot) }

// containerImageIdentity is the container entry under the tag its saved images
// carry.
func (s *Service) containerImageIdentity(name string) entryIdentity {
	ownID := ""
	tg, err := s.store.GetTargetByContainer(name)
	if err == nil {
		ownID = tg.ID
	}
	return withRowReadErr(s.aliasedIdentity("container", imageIdentityPrefix, name, ownID), err)
}

// imageBackup saves the image of one container into the repository its backup
// goes to.
type imageBackup struct {
	svc         *Service
	engine      ResticEngine
	mode        restic.Mode
	repo        string
	container   string
	image       string
	formerNames []string
	extraTags   []string
}

// imageBackupFor returns the step that saves the container's image, nil when a
// registry has the image or Docker cannot tell.
func (s *Service) imageBackupFor(ctx context.Context, b imageBackup, in model.Inspect) func(context.Context) error {
	images, ok := s.docker.(dockercli.ImageStreamer)
	if !ok || in.Image == "" {
		return nil
	}
	built, err := images.BuiltHere(ctx, in.Image)
	if err != nil {
		log.Printf("api: backup of %q: its image could not be looked up, so it is not saved: %v", b.container, err) //nolint:gosec // G706: name is %q-quoted
		return nil
	}
	if !built {
		return nil
	}
	b.svc, b.image = s, in.Image
	return b.save
}

// save stores the image unless the repository holds it already.
func (b imageBackup) save(ctx context.Context) error {
	held, err := b.svc.snapshotsOwnedBy(ctx, b.repo, b.mode, b.svc.containerImageIdentity(b.container))
	if err != nil {
		return fmt.Errorf("look for the image in the repository: %w", err)
	}
	if slices.ContainsFunc(held, func(sn restic.Snapshot) bool { return isImageSnapshot(sn) && taggedImage(sn.Tags) == b.image }) {
		return nil
	}

	tags := []string{imageIdentityPrefix + b.container, "p1", imageTagPrefix + b.image}
	for _, name := range b.formerNames {
		tags = append(tags, "formerly:"+name)
	}
	sctx, cancel := context.WithTimeout(ctx, imageSaveLimit)
	defer cancel()
	sctx, stop := context.WithCancelCause(sctx)
	defer stop(nil)
	sctx = armStallGuard(sctx, stop, "image")
	command := []string{b.svc.dbDumpHelper, "image-stream", "--image", b.image}
	_, lines, err := b.engine.BackupFromCommand(sctx, b.repo, imageStdinPath(b.container), withTags(tags, b.extraTags), command, b.mode)
	if err == nil {
		return nil
	}
	var partial *restic.CommandSnapshotPartialError
	if errors.As(err, &partial) && partial.SnapshotID != "" {
		err = errors.Join(err, b.forget(ctx, partial.SnapshotID))
	}
	if len(lines) > 0 {
		err = fmt.Errorf("%w: %s", err, strings.Join(lines, "; "))
	}
	return err
}

// forget removes a snapshot that holds only part of the image, also after a
// cancel.
func (b imageBackup) forget(ctx context.Context, id string) error {
	fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), dbDumpForgetTimeout)
	defer cancel()
	if err := b.engine.Forget(fctx, b.repo, []string{id}, false, b.mode); err != nil {
		return fmt.Errorf("remove the incomplete image %s: %w", shortID(id), err)
	}
	return nil
}

// imageLoader returns what a restore from repo gets a missing image with: it
// looks the image up by its id alone, since a container can have had another
// name when the image was saved.
func (s *Service) imageLoader(repo string, mode restic.Mode) func(context.Context, string) (string, error) {
	images, ok := s.docker.(dockercli.ImageStreamer)
	if !ok {
		return nil
	}
	return func(ctx context.Context, id string) (string, error) {
		snaps, err := s.listSnapshots(ctx, repo, mode)
		if err != nil {
			return "", err
		}
		i := slices.IndexFunc(snaps, func(sn restic.Snapshot) bool { return isImageSnapshot(sn) && taggedImage(sn.Tags) == id })
		if i < 0 {
			return "", nil
		}
		return s.loadImage(ctx, images, repo, mode, snaps[i])
	}
}

// loadImage streams the image of sn from the repository into Docker.
func (s *Service) loadImage(ctx context.Context, images dockercli.ImageStreamer, repo string, mode restic.Mode, sn restic.Snapshot) (string, error) {
	archive, dump := io.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = dump.CloseWithError(s.engine.DumpRaw(ctx, repo, sn.ID, imageStdinPath(nameUnder(sn, imageIdentityPrefix)), dump, mode))
	}()
	id, err := images.ImageLoad(ctx, archive)
	// Docker can stop reading before the end, and restic would then wait for a
	// reader for good.
	_ = archive.Close()
	<-done
	return id, err
}

// unneededImages are the saved images among snaps that no backup of a
// container ran on. The newest image of a container stays while the container
// has no newer backup: the backup it was saved for may still be running, and a
// container without data never gets one.
func unneededImages(snaps []restic.Snapshot) []restic.Snapshot {
	used := map[string]bool{}
	backedUp, saved := map[string]time.Time{}, map[string]time.Time{}
	newest := func(of map[string]time.Time, name string, sn restic.Snapshot) {
		if at := parseSnapshotTime(sn.Time); at.After(of[name]) {
			of[name] = at
		}
	}
	for _, sn := range snaps {
		if isImageSnapshot(sn) {
			newest(saved, nameUnder(sn, imageIdentityPrefix), sn)
		} else if name := nameUnder(sn, "container:"); name != "" {
			used[taggedImage(sn.Tags)] = true
			newest(backedUp, name, sn)
		}
	}
	var out []restic.Snapshot
	for _, sn := range snaps {
		if !isImageSnapshot(sn) || used[taggedImage(sn.Tags)] {
			continue
		}
		name, at := nameUnder(sn, imageIdentityPrefix), parseSnapshotTime(sn.Time)
		if at.Equal(saved[name]) && at.After(backedUp[name]) {
			continue
		}
		out = append(out, sn)
	}
	return out
}

// addUnneededImages adds to gone, the snapshots an aging of snaps lets go, the
// images that nothing needs once those are gone.
func addUnneededImages(gone map[string]bool, snaps []restic.Snapshot) {
	left := slices.DeleteFunc(slices.Clone(snaps), func(sn restic.Snapshot) bool { return gone[sn.ID] })
	for _, sn := range unneededImages(left) {
		gone[sn.ID] = true
	}
}

// forgetUnneededImages forgets the images in repo that no backup there needs
// any more, without pruning, and returns how many went.
func (s *Service) forgetUnneededImages(ctx context.Context, repo string, mode restic.Mode) (int, error) {
	snaps, err := s.engine.Snapshots(ctx, repo, mode)
	if err != nil {
		return 0, fmt.Errorf("list the saved images: %w", err)
	}
	ids := snapshotIDs(unneededImages(snaps))
	if len(ids) == 0 {
		return 0, nil
	}
	if err := s.retryAfterUnlock(ctx, repo, mode, func() error { return s.engine.Forget(ctx, repo, ids, false, mode) }); err != nil {
		return 0, fmt.Errorf("forget saved images: %w", err)
	}
	s.setForgot(repo, true)
	return len(ids), nil
}

// forgetContainerImages is forgetUnneededImages after a container's backup
// aged the others.
func (s *Service) forgetContainerImages(ctx context.Context, repo string, settings store.Settings, mode restic.Mode, name string) {
	if s.primaryIsImmutable("containers", repo) || isBeforeRestore(ctx) || !s.retentionPolicyForRef(settings, "containers", s.refFor(settings, "containers", repo)).Any() {
		return
	}
	if _, err := s.forgetUnneededImages(ctx, repo, mode); err != nil {
		log.Printf("api: old images of %q stay in the repository for now: %v", name, err) //nolint:gosec // G706: name is %q-quoted
	}
}
