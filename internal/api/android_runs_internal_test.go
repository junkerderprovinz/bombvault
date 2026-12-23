package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

type quietRunner struct{}

func (quietRunner) Run(context.Context, string, ...string) (string, error) { return "", nil }

// phoneApp is an app whose APK and data are real files below the fixture's
// sources.
func (f *resticFixture) phoneApp(pkg, label, version string, code int64) androidapps.App {
	src := f.root + "/src/" + pkg
	return androidapps.App{
		Package: pkg, Label: label, VersionName: version, VersionCode: code,
		APKs: []string{src + "/apk/base.apk"}, DataDir: src + "/data", UID: 10123,
	}
}

// install makes apps the ones on the phone.
func (f *resticFixture) install(apps ...androidapps.App) {
	f.t.Helper()
	body, err := json.Marshal(apps)
	if err != nil {
		f.t.Fatal(err)
	}
	path := androidapps.ListPath(f.svc.cfg.DataDir)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o600); err != nil {
		f.t.Fatal(err)
	}
}

// rootedPhone is a phone with root whose commands do nothing.
func rootedPhone(t *testing.T) *resticFixture {
	t.Helper()
	f := newPhoneFixture(t)
	f.svc.cfg.AndroidRoot, f.svc.cfg.AndroidStorage = true, f.root
	f.svc.SetAndroidRunner(quietRunner{})
	f.svc.engine = landingEngine{ResticEngine: f.svc.engine, dir: filepath.Join(filepath.FromSlash(f.root), "landed")}
	return f
}

// landingEngine restores into dir what belongs in its original place, so a test
// writes nowhere else.
type landingEngine struct {
	ResticEngine
	dir string
}

func (e landingEngine) RestoreInclude(ctx context.Context, repo, snapshot, include, target string, mode restic.Mode) error {
	if target == "/" {
		target = e.dir
	}
	return e.ResticEngine.RestoreInclude(ctx, repo, snapshot, include, target, mode)
}

func (e landingEngine) RestoreExact(ctx context.Context, repo, snapshot, include, target string, mode restic.Mode) error {
	if target == "/" {
		target = e.dir
	}
	return e.ResticEngine.RestoreExact(ctx, repo, snapshot, include, target, mode)
}

// Snapshots names the paths the way the snapshot tree does, which on Windows has
// the drive as its first folder.
func (e landingEngine) Snapshots(ctx context.Context, repo string, mode restic.Mode) ([]restic.Snapshot, error) {
	snaps, err := e.ResticEngine.Snapshots(ctx, repo, mode)
	for _, sn := range snaps {
		for i, p := range sn.Paths {
			if drive := filepath.VolumeName(p); drive != "" {
				sn.Paths[i] = "/" + strings.TrimSuffix(drive, ":") + filepath.ToSlash(strings.TrimPrefix(p, drive))
			}
		}
	}
	return snaps, err
}

// landed reads a file of a source folder that a restore put back.
func (f *resticFixture) landed(source string) string {
	f.t.Helper()
	path := strings.Replace(f.root+"/src/"+source, ":", "", 1)
	body, err := os.ReadFile(filepath.Join(filepath.FromSlash(f.root), "landed", filepath.FromSlash(path))) //nolint:gosec // G304: a file of this test
	if err != nil {
		f.t.Fatal(err)
	}
	return string(body)
}

func (f *resticFixture) runEnd() map[string]any {
	f.t.Helper()
	phoneIsDone(f.t, func() bool { return !f.svc.androidJobNow().Running })
	run := f.do(http.MethodGet, "/api/android/status", nil)["run"].(map[string]any)
	if errs := run["errors"].([]any); len(errs) > 0 {
		f.t.Fatalf("the run failed: %v", errs)
	}
	return run
}

func (f *resticFixture) history() []map[string]any {
	f.t.Helper()
	var out []map[string]any
	for _, r := range f.do(http.MethodGet, "/api/android/runs?limit=100", nil)["runs"].([]any) {
		out = append(out, r.(map[string]any))
	}
	return out
}

func sameNumbers(t *testing.T, got map[string]any, want map[string]float64) {
	t.Helper()
	for k, n := range want {
		if got[k] != n {
			t.Errorf("%s is %v, want %v in %v", k, got[k], n, got)
		}
	}
}

func TestTheHistoryCountsWhatChangedInTheAppsAndFoldersOfARun(t *testing.T) {
	f := rootedPhone(t)
	f.write("org.notes", map[string]string{"apk/base.apk": "v1", "data/a": "a", "data/b": "b", "data/c": "c"})
	f.write("photos", map[string]string{"one.jpg": "1", "two.jpg": "2"})
	f.install(f.phoneApp("org.notes", "Notes", "1.0", 1))
	set := f.fileSet("photos")
	body := map[string]any{"packages": []string{"org.notes"}, "parts": []string{"apk", "data"}, "folders": []string{set.ID}}

	if res := f.do(http.MethodPost, "/api/android/apps/backup", body); res["ok"] != true {
		t.Fatalf("backup: %v", res)
	}
	if run := f.runEnd(); run["total"] != float64(2) || run["done"] != float64(2) {
		t.Fatalf("the app and the folder are one run: %v", run)
	}
	first := f.history()[0]
	sameNumbers(t, first, map[string]float64{"apps": 1, "folders": 1, "failed": 0, "filesNew": 6, "filesChanged": 0, "filesRemoved": 0, "bytes": 7})
	if first["kind"] != "backup" || first["plan"] != "" || first["status"] != "success" || first["finishedAt"].(float64) < first["startedAt"].(float64) {
		t.Fatalf("got %v", first)
	}

	src := filepath.Join(filepath.FromSlash(f.root), "src")
	for _, gone := range []string{"org.notes/data/b", "photos/two.jpg"} {
		if err := os.Remove(filepath.Join(src, filepath.FromSlash(gone))); err != nil {
			t.Fatal(err)
		}
	}
	f.write("org.notes", map[string]string{"data/a": "a changed"})
	f.write("photos", map[string]string{"three.jpg": "3"})
	f.do(http.MethodPost, "/api/android/apps/backup", body)
	f.runEnd()
	sameNumbers(t, f.history()[0], map[string]float64{"filesNew": 1, "filesChanged": 1, "filesRemoved": 2})
}

func TestTheHistoryNamesThePlanThatStartedARun(t *testing.T) {
	f := rootedPhone(t)
	f.write("org.notes", map[string]string{"apk/base.apk": "v1"})
	f.install(f.phoneApp("org.notes", "Notes", "1.0", 1))
	saved := f.do(http.MethodPost, "/api/android/templates", map[string]any{
		"name": "Every night", "select": map[string]any{"user": true}, "parts": []string{"apk"}, "cadence": "daily 02:00",
	})
	id := saved["template"].(map[string]any)["id"].(string)

	f.svc.androidScheduleTick(time.Now().AddDate(0, 0, 1))
	f.runEnd()
	f.do(http.MethodPost, "/api/android/templates/"+id+"/run", nil)
	f.runEnd()

	runs := f.history()
	if len(runs) != 2 || runs[0]["plan"] != "" || runs[1]["plan"] != "Every night" {
		t.Fatalf("the first run came from the plan, the second from a person: %v", runs)
	}
}

func TestARestoreShowsInTheHistoryWithItsAppAndSize(t *testing.T) {
	f := rootedPhone(t)
	f.write("org.notes", map[string]string{"data/a": "twelve bytes"})
	f.install(f.phoneApp("org.notes", "Notes", "1.0", 1))
	body := map[string]any{"packages": []string{"org.notes"}, "parts": []string{"data"}}
	f.do(http.MethodPost, "/api/android/apps/backup", body)
	f.runEnd()
	f.do(http.MethodPost, "/api/android/apps/restore", body)
	f.runEnd()
	got := f.history()[0]
	if got["kind"] != "restore" || got["subject"] != "Notes" || got["bytes"] != float64(12) || got["apps"] != float64(1) {
		t.Fatalf("got %v", got)
	}
}

func TestAFolderThatFailsShowsInTheHistoryAndTheRestGoesOn(t *testing.T) {
	f := rootedPhone(t)
	f.write("photos", map[string]string{"one.jpg": "1"})
	gone, set := f.fileSet("gone"), f.fileSet("photos")
	f.do(http.MethodPost, "/api/android/apps/backup", map[string]any{"folders": []string{gone.ID, set.ID}})
	phoneIsDone(t, func() bool { return !f.svc.androidJobNow().Running })
	got := f.history()[0]
	sameNumbers(t, got, map[string]float64{"folders": 1, "failed": 1})
	if got["status"] != "failed" || got["error"] == "" {
		t.Fatalf("got %v", got)
	}
}

// hookedEngine calls listing before it lists snapshots and read with the tags
// of each backup that ended.
type hookedEngine struct {
	ResticEngine
	listing func()
	read    func(tags []string)
}

func (e hookedEngine) Snapshots(ctx context.Context, repo string, mode restic.Mode) ([]restic.Snapshot, error) {
	if e.listing != nil {
		e.listing()
	}
	return e.ResticEngine.Snapshots(ctx, repo, mode)
}

func (e hookedEngine) Backup(ctx context.Context, repo string, paths, tags []string, mode restic.Mode, excludes ...string) (restic.Summary, error) {
	sum, err := e.ResticEngine.Backup(ctx, repo, paths, tags, mode, excludes...)
	if e.read != nil {
		e.read(tags)
	}
	return sum, err
}

func TestAFolderRestoreThatIsStillGettingReadyCountsAsRunning(t *testing.T) {
	f := rootedPhone(t)
	f.write("photos", map[string]string{"one.jpg": "1"})
	set := f.fileSet("photos")
	snap := f.backup("files", "photos", "fileset:"+set.Name)
	asked, answer := make(chan struct{}, 10), make(chan struct{})
	f.svc.engine = hookedEngine{ResticEngine: f.svc.engine, listing: func() {
		asked <- struct{}{}
		<-answer
	}}
	done := make(chan error, 1)
	go func() {
		_, _, err := f.svc.StartRestoreFileSet(context.Background(), set.ID, snap.ID, "local", "back", true, RestoreOptions{})
		done <- err
	}()
	select {
	case <-asked:
	case err := <-done:
		t.Fatalf("it ended before it asked for the snapshots: %v", err)
	}
	if n := f.svc.runningJobs(); n != 1 {
		t.Errorf("%d jobs run, want the restore", n)
	}
	close(answer)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	phoneIsDone(t, func() bool { return f.svc.runningJobs() == 0 })
}

func TestAnAppThatIsReadTwiceIsCountedAgainstTheBackupBefore(t *testing.T) {
	f := rootedPhone(t)
	f.write("org.notes", map[string]string{"data/a": "a", "data/b": "b", "data/c": "c"})
	f.install(f.phoneApp("org.notes", "Notes", "1.0", 1))
	reads := 0
	f.svc.engine = hookedEngine{ResticEngine: f.svc.engine, read: func(tags []string) {
		if !slices.Contains(tags, "app:org.notes") {
			return
		}
		if reads++; reads == 1 {
			f.write("org.notes", map[string]string{"data/a": "written meanwhile"})
		}
	}}
	f.do(http.MethodPost, "/api/android/apps/backup", map[string]any{"packages": []string{"org.notes"}, "parts": []string{"data"}})
	f.runEnd()
	if reads != 2 {
		t.Fatalf("%d reads, want 2", reads)
	}
	sameNumbers(t, f.history()[0], map[string]float64{"filesNew": 3, "filesChanged": 0, "filesRemoved": 0})
}
