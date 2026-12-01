package backup_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/model"
)

// loggedRestic writes its restores into the Docker log, so one list shows
// the order of everything a restore does.
type loggedRestic struct {
	*fakeRestic
	log *[]string
}

func (r loggedRestic) RestorePaths(ctx context.Context, repo, snapshotID string, paths []string) error {
	*r.log = append(*r.log, "restorePaths:"+strings.Join(paths, ","))
	return r.fakeRestic.RestorePaths(ctx, repo, snapshotID, paths)
}

type fakeVolumes struct {
	log        *[]string
	createErr  error
	restoreErr error
}

func (v *fakeVolumes) CreateMissing(_ context.Context, vols []backup.VolumeRestore) error {
	for _, vr := range vols {
		*v.log = append(*v.log, "createVolume:"+vr.Volume.Name)
	}
	return v.createErr
}

func (v *fakeVolumes) Restore(_ context.Context, _, snapshotID string, vols []backup.VolumeRestore) error {
	for _, vr := range vols {
		*v.log = append(*v.log, "restoreVolume:"+snapshotID+":"+vr.Subtree+"->"+vr.Volume.Name)
	}
	return v.restoreErr
}

func volumeRestoreDeps(d *fakeDocker, r *fakeRestic, v *fakeVolumes, runs *fakeRuns) backup.RestoreDeps {
	deps := restoreDeps(d, r, &fakeTemplates{}, runs)
	deps.Restic = loggedRestic{fakeRestic: r, log: &d.log}
	v.log = &d.log
	deps.Volumes = []backup.VolumeRestore{{Volume: model.Volume{Name: "pgdata", Driver: "local"}, Subtree: "/volumes/pgdata"}}
	deps.VolumeViews = v
	return deps
}

func TestRestoreCreatesAMissingVolumeBeforeTheTeardownAndFillsItBeforeTheRecreate(t *testing.T) {
	d := &fakeDocker{liveName: "/plex"}
	runs := &fakeRuns{}

	if err := backup.RestoreContainer(t.Context(), volumeRestoreDeps(d, &fakeRestic{}, &fakeVolumes{}, runs)); err != nil {
		t.Fatal(err)
	}

	order := slices.DeleteFunc(slices.Clone(d.log), func(l string) bool {
		return !slices.ContainsFunc([]string{"createVolume:", "stop:", "remove:", "restorePaths:", "restoreVolume:", "createAndStart:"}, func(p string) bool {
			return strings.HasPrefix(l, p)
		})
	})
	want := []string{
		"createVolume:pgdata",
		"stop:plex",
		"remove:plex",
		"restorePaths:/host/user/user/appdata/plex",
		"restoreVolume:deadbeef12345678:/volumes/pgdata->pgdata",
		"createAndStart:/plex",
	}
	if !slices.Equal(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
	if !slices.Equal(runs.finishes, []string{"success"}) {
		t.Fatalf("finishes = %v", runs.finishes)
	}
}

func TestARestoreOfOnlyVolumesChecksTheSnapshotFirst(t *testing.T) {
	d := &fakeDocker{liveName: "/plex"}
	r := &fakeRestic{}
	deps := volumeRestoreDeps(d, r, &fakeVolumes{}, &fakeRuns{})
	deps.AppdataPaths = nil

	if err := backup.RestoreContainer(t.Context(), deps); err != nil {
		t.Fatalf("a snapshot that holds only a volume has something to restore: %v", err)
	}
	if !slices.Contains(r.log, "verify:/repo:deadbeef12345678") {
		t.Fatalf("restic log = %v; the snapshot has to be checked before the container goes", r.log)
	}
	if !slices.Contains(d.log, "restoreVolume:deadbeef12345678:/volumes/pgdata->pgdata") || slices.ContainsFunc(d.log, func(l string) bool { return strings.HasPrefix(l, "restorePaths:") }) {
		t.Fatalf("log = %v, want the volume restored and no Host Data path", d.log)
	}
}

func TestAVolumeThatCannotBeCreatedLeavesTheContainerAsItWas(t *testing.T) {
	d := &fakeDocker{liveName: "/plex"}
	runs := &fakeRuns{}
	deps := volumeRestoreDeps(d, &fakeRestic{}, &fakeVolumes{createErr: errors.New("plugin not found")}, runs)

	err := backup.RestoreContainer(t.Context(), deps)

	if err == nil || !strings.Contains(err.Error(), "plugin not found") {
		t.Fatalf("err = %v", err)
	}
	if slices.ContainsFunc(d.log, func(l string) bool { return strings.HasPrefix(l, "stop:") || strings.HasPrefix(l, "remove:") }) {
		t.Fatalf("log = %v; the container must not be touched when its volume cannot be made", d.log)
	}
	if !slices.Equal(runs.finishes, []string{"failed"}) {
		t.Fatalf("finishes = %v", runs.finishes)
	}
}

func TestAFailedVolumeRestoreCreatesTheContainerAgainStopped(t *testing.T) {
	d := &fakeDocker{liveName: "/plex"}
	deps := volumeRestoreDeps(d, &fakeRestic{}, &fakeVolumes{restoreErr: errors.New("view did not start")}, &fakeRuns{})

	err := backup.RestoreContainer(t.Context(), deps)

	if err == nil || !strings.Contains(err.Error(), "view did not start") {
		t.Fatalf("err = %v", err)
	}
	if d.createdStart || !slices.Contains(d.log, "createAndStart:/plex") {
		t.Fatalf("log = %v, start %v; a half-restored container comes back stopped", d.log, d.createdStart)
	}
}
