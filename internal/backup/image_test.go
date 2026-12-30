package backup_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

const otherImage = "sha256:2222222222222222222222222222222222222222222222222222222222222222"

func TestImageIsSavedBeforeTheDumpAndTheStop(t *testing.T) {
	d, r, runs, dumper := dumpFakes(t)
	deps := dumpDeps(d, r, runs, dumper)
	deps.SaveImage = func(context.Context) error {
		d.log = append(d.log, "image")
		return nil
	}
	if _, err := backup.BackupContainer(t.Context(), deps); err != nil {
		t.Fatal(err)
	}
	if len(d.log) < 3 || !slices.Equal(d.log[:3], []string{"image", "dbdump", "stop:pg"}) {
		t.Fatalf("docker log = %v, want image, dbdump, stop first", d.log)
	}
}

func TestImageOfAStoppedContainerIsSaved(t *testing.T) {
	d, r, runs, dumper := dumpFakes(t)
	deps := dumpDeps(d, r, runs, dumper)
	deps.WasRunning = false
	saved := false
	deps.SaveImage = func(context.Context) error { saved = true; return nil }
	if _, err := backup.BackupContainer(t.Context(), deps); err != nil {
		t.Fatal(err)
	}
	if !saved {
		t.Fatal("the image of a stopped container was not saved")
	}
}

func TestBackupStaysGreenWithANoteWhenTheImageCannotBeSaved(t *testing.T) {
	d, r, runs, dumper := dumpFakes(t)
	deps := dumpDeps(d, r, runs, dumper)
	deps.MissingData = []string{"/mnt/user/gone"}
	deps.SaveImage = func(context.Context) error { return errors.New("no space left on device") }
	sum, err := backup.BackupContainer(t.Context(), deps)
	if err != nil || sum.SnapshotID == "" {
		t.Fatalf("summary %+v, err %v, want the data backed up", sum, err)
	}
	f := runs.finishOf(t, "run-1")
	want := store.NoteDataMissing + ": /mnt/user/gone; " + store.NoteImageNotSaved
	if f.status != "success" || f.note != want {
		t.Fatalf("run = %+v, want success with %q", f, want)
	}
}

func TestCancelWhileTheImageIsSavedEndsTheBackup(t *testing.T) {
	d, r, runs, dumper := dumpFakes(t)
	deps := dumpDeps(d, r, runs, dumper)
	ctx, cancel := context.WithCancel(t.Context())
	deps.SaveImage = func(ctx context.Context) error {
		cancel()
		return ctx.Err()
	}
	if _, err := backup.BackupContainer(ctx, deps); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want the cancel", err)
	}
	if len(d.log) != 0 || len(r.log) != 0 {
		t.Fatalf("the backup went on after the cancel: docker=%v restic=%v", d.log, r.log)
	}
	if f := runs.finishOf(t, "run-1"); f.status != "failed" {
		t.Fatalf("run = %+v, want failed", f)
	}
}

// loadsImage answers for a repository that holds the image want, and makes it
// known to d under the id it got there.
func loadsImage(d *fakeDocker, want, got string) func(context.Context, string) (string, error) {
	return func(_ context.Context, id string) (string, error) {
		d.log = append(d.log, "load:"+id)
		if id != want {
			return "", nil
		}
		if d.images == nil {
			d.images = map[string]string{}
		}
		d.images[got] = got
		return got, nil
	}
}

func TestRestoreLoadsTheSavedImageBeforeTheStop(t *testing.T) {
	for name, loaded := range map[string]string{
		"same image store":  sampleInspect().Image,
		"other image store": otherImage,
	} {
		t.Run(name, func(t *testing.T) {
			in := sampleInspect()
			d := &fakeDocker{liveName: "/plex", pullErr: errors.New("pull access denied")}
			deps := restoreDeps(d, &fakeRestic{}, &fakeTemplates{}, &fakeRuns{})
			deps.LoadImage = loadsImage(d, in.Image, loaded)
			if err := backup.RestoreContainer(t.Context(), deps); err != nil {
				t.Fatal(err)
			}
			load := slices.Index(d.log, "load:"+in.Image)
			tag := slices.Index(d.log, "tag:"+loaded+"->"+in.Config.Image)
			stop := slices.Index(d.log, "stop:plex")
			if load < 0 || tag < load || stop < tag || contains(d.log, "pull:") {
				t.Fatalf("docker log = %v, want load, tag, stop and no pull", d.log)
			}
		})
	}
}

func TestRestoreLoadsNothingWhenTheImageIsOnTheHost(t *testing.T) {
	in := sampleInspect()
	d := &fakeDocker{liveName: "/plex", images: map[string]string{in.Image: in.Image}}
	deps := restoreDeps(d, &fakeRestic{}, &fakeTemplates{}, &fakeRuns{})
	deps.LoadImage = loadsImage(d, in.Image, in.Image)
	if err := backup.RestoreContainer(t.Context(), deps); err != nil {
		t.Fatal(err)
	}
	if contains(d.log, "load:") {
		t.Fatalf("docker log = %v, want no load", d.log)
	}
}

func TestRestorePullsWhenTheRepositoryHoldsNoImage(t *testing.T) {
	in := sampleInspect()
	d := &fakeDocker{liveName: "/plex"}
	deps := restoreDeps(d, &fakeRestic{}, &fakeTemplates{}, &fakeRuns{})
	deps.LoadImage = loadsImage(d, otherImage, otherImage)
	if err := backup.RestoreContainer(t.Context(), deps); err != nil {
		t.Fatal(err)
	}
	if !contains(d.log, "pull:"+in.Config.Image) || contains(d.log, "tag:") {
		t.Fatalf("docker log = %v, want a pull and no tag", d.log)
	}
}

func TestRestoreSaysWhyTheSavedImageDidNotLoad(t *testing.T) {
	d := &fakeDocker{liveName: "/plex", pullErr: errors.New("pull access denied")}
	deps := restoreDeps(d, &fakeRestic{}, &fakeTemplates{}, &fakeRuns{})
	deps.LoadImage = func(context.Context, string) (string, error) { return "", errors.New("no space left on device") }
	err := backup.RestoreContainer(t.Context(), deps)
	if err == nil || !strings.Contains(err.Error(), "no space left on device") || !strings.Contains(err.Error(), "pull access denied") {
		t.Fatalf("err = %v, want both reasons", err)
	}
	if contains(d.log, "stop:") {
		t.Fatalf("the running container was touched: %v", d.log)
	}
}

func TestCancelWhileTheSavedImageLoadsEndsTheRestore(t *testing.T) {
	d := &fakeDocker{liveName: "/plex"}
	runs := &fakeRuns{}
	deps := restoreDeps(d, &fakeRestic{}, &fakeTemplates{}, runs)
	ctx, cancel := context.WithCancel(t.Context())
	deps.LoadImage = func(ctx context.Context, _ string) (string, error) {
		cancel()
		return "", ctx.Err()
	}
	if err := backup.RestoreContainer(ctx, deps); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want the cancel", err)
	}
	if contains(d.log, "stop:") || contains(d.log, "pull:") || runs.finishes[0] != "cancelled" {
		t.Fatalf("docker log = %v, run = %v, want no pull, no stop and a cancelled run", d.log, runs.finishes)
	}
}

func TestACopyBesideStartsOnTheSavedImage(t *testing.T) {
	in := sampleInspect()
	for name, tc := range map[string]struct {
		tagNow, wantImage string
	}{
		"the name is free":   {"", in.Config.Image},
		"the name is in use": {otherImage, in.Image},
	} {
		t.Run(name, func(t *testing.T) {
			docker := &fakeDocker{images: map[string]string{}}
			if tc.tagNow != "" {
				docker.images[in.Config.Image] = tc.tagNow
			}
			d := besideDeps(docker, &fakeRestic{}, &fakeRuns{})
			d.ImageID = func(_ context.Context, ref string) string { return docker.images[ref] }
			d.ImageTag = docker.ImageTag
			d.LoadImage = loadsImage(docker, in.Image, in.Image)
			if err := backup.RestoreContainerBeside(t.Context(), d); err != nil {
				t.Fatal(err)
			}
			if got := docker.createdInspect.Config.Image; got != tc.wantImage {
				t.Errorf("created from %q, want %q", got, tc.wantImage)
			}
			if contains(docker.log, "pull:") {
				t.Errorf("docker log = %v, want no pull", docker.log)
			}
			if tagged := contains(docker.log, "tag:"); tagged != (tc.tagNow == "") {
				t.Errorf("tagged = %v, docker log = %v", tagged, docker.log)
			}
		})
	}
}
