package androidapps_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
)

// log is the shared record of every command and every repository call, so a
// test can assert what came before what.
type log struct{ lines []string }

func (l *log) add(s string) { l.lines = append(l.lines, s) }

func (l *log) index(prefix string) int {
	for i, s := range l.lines {
		if strings.HasPrefix(s, prefix) {
			return i
		}
	}
	return -1
}

func (l *log) last(prefix string) int {
	at := -1
	for i, s := range l.lines {
		if strings.HasPrefix(s, prefix) {
			at = i
		}
	}
	return at
}

type fakeRunner struct {
	log *log
	out map[string]string
	err map[string]error
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) (string, error) {
	line := strings.TrimSpace(name + " " + strings.Join(args, " "))
	f.log.add(line)
	for prefix, err := range f.err {
		if strings.HasPrefix(line, prefix) {
			return "", err
		}
	}
	for prefix, out := range f.out {
		if strings.HasPrefix(line, prefix) {
			return out, nil
		}
	}
	return "", nil
}

type fakeRepo struct {
	log *log
	// latest maps "app:x,part:y" to a snapshot id.
	latest map[string]string
	// files are what a restore of a snapshot writes below its target.
	files map[string][]string
	// content overrides what a restored file holds, by the file's name.
	content map[string]string
	replace func() error
	// reading runs while the files of a backup are read.
	reading func()
	fail    error
}

func (r *fakeRepo) Backup(_ context.Context, paths, tags, excludes []string) (androidapps.Result, error) {
	r.log.add("restic backup " + strings.Join(paths, ",") + " tags=" + strings.Join(tags, ",") + " exclude=" + strings.Join(excludes, ","))
	if r.reading != nil {
		r.reading()
	}
	if r.fail != nil {
		return androidapps.Result{}, r.fail
	}
	return androidapps.Result{SnapshotID: "snap-" + strings.Join(tags, "-"), Bytes: 1000}, nil
}

func (r *fakeRepo) Latest(_ context.Context, tags []string) (string, error) {
	return r.latest[strings.Join(tags, ",")], nil
}

func (r *fakeRepo) Restore(_ context.Context, snapshot, target string) error {
	r.log.add("restic restore " + snapshot + " -> " + target)
	for _, f := range r.files[snapshot] {
		p := filepath.Join(target, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			return err
		}
		data := "apk-bytes"
		if c, ok := r.content[f]; ok {
			data = c
		}
		if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
			return err
		}
	}
	return nil
}

func (r *fakeRepo) Replace(_ context.Context, snapshot string) error {
	r.log.add("restic replace " + snapshot)
	if r.replace != nil {
		return r.replace()
	}
	return nil
}

func (r *fakeRepo) Drop(ctx context.Context, snapshot string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	r.log.add("restic drop " + snapshot)
	return nil
}

func (r *fakeRepo) Extract(_ context.Context, snapshot, dir string) error {
	r.log.add("restic extract " + snapshot + " -> " + filepath.ToSlash(dir))
	return r.fail
}

var notes = androidapps.App{
	Package: "org.example.notes", Label: "Notes", UID: 10231,
	APKs:                   []string{"/data/app/x/base.apk", "/data/app/x/split_config.apk"},
	DataDir:                "/data/user/0/org.example.notes",
	DeviceProtectedDataDir: "/data/user_de/0/org.example.notes",
}

func newEngine(t *testing.T) (*androidapps.Engine, *log, *fakeRunner, *fakeRepo) {
	t.Helper()
	l := &log{}
	run := &fakeRunner{log: l, out: map[string]string{
		"/system/bin/pm install-create": "Success: created install session [4711]",
		"/system/bin/pm install-commit": "Success",
		"/system/bin/pm list packages":  "package:org.example.notes uid:10333",
	}}
	repo := &fakeRepo{log: l, latest: map[string]string{}, files: map[string][]string{}}
	e := &androidapps.Engine{
		Runner: run, Repo: repo, Storage: "/storage/emulated/0", Scratch: t.TempDir(),
		Exists: func(string) bool { return true },
	}
	return e, l, run, repo
}

func TestBackupStopsTheAppBeforeAnythingIsCopied(t *testing.T) {
	e, l, _, _ := newEngine(t)
	if _, err := e.BackupApp(context.Background(), notes, []androidapps.Part{androidapps.PartAPK, androidapps.PartData}); err != nil {
		t.Fatal(err)
	}
	stop := l.index("/system/bin/am stop-app org.example.notes")
	first := l.index("restic backup")
	if stop != 0 || first < 0 || stop > first {
		t.Fatalf("the stop must come first: %v", l.lines)
	}
	if l.index("/system/bin/am force-stop") >= 0 {
		t.Fatalf("a forced stop costs the app its alarms: %v", l.lines)
	}
}

func TestBackupForcesTheStopWhereAndroidKnowsNoGentleOne(t *testing.T) {
	e, l, run, _ := newEngine(t)
	run.err = map[string]error{"/system/bin/am stop-app": errors.New("Unknown command: stop-app")}
	if _, err := e.BackupApp(context.Background(), notes, []androidapps.Part{androidapps.PartData}); err != nil {
		t.Fatal(err)
	}
	stop := l.index("/system/bin/am force-stop org.example.notes")
	if stop < 0 || stop > l.index("restic backup") {
		t.Fatalf("the forced stop must come first: %v", l.lines)
	}
}

// writingApp is an app whose data folder is really there, and a func that
// writes into it the way an app that woke up would.
func writingApp(t *testing.T, file string) (androidapps.App, func()) {
	t.Helper()
	app := notes
	app.DataDir = filepath.ToSlash(t.TempDir())
	p := filepath.Join(app.DataDir, file)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	return app, func() {
		time.Sleep(20 * time.Millisecond)
		if err := os.WriteFile(p, []byte("new"), 0o600); err != nil {
			t.Error(err)
		}
	}
}

func TestBackupReadsAnAppThatWroteMeanwhileAgain(t *testing.T) {
	e, l, _, repo := newEngine(t)
	app, write := writingApp(t, "databases/a.db")
	reads := 0
	repo.reading = func() {
		if reads++; reads == 2 {
			write()
		}
	}
	rep, err := e.BackupApp(context.Background(), app, []androidapps.Part{androidapps.PartAPK, androidapps.PartData, androidapps.PartDeviceData})
	if err != nil {
		t.Fatal(err)
	}
	stop := l.index("/system/bin/am force-stop org.example.notes")
	first, second := l.index("restic backup "+app.DataDir), l.last("restic backup "+app.DataDir)
	drop := l.index("restic drop ")
	if first < 0 || drop < first || stop < first || second < stop || second < drop {
		t.Fatalf("want the first copy dropped and the data read again behind a forced stop: %v", l.lines)
	}
	if at := l.index("restic backup /data/user_de"); at < 0 || at != l.last("restic backup /data/user_de") {
		t.Fatalf("a stopped app is read once: %v", l.lines)
	}
	if len(rep.Parts) != 3 {
		t.Fatalf("report wrong: %+v", rep.Parts)
	}
}

func TestBackupReadsAnAppOnceWhenOnlyItsCacheChanged(t *testing.T) {
	e, l, _, repo := newEngine(t)
	app, write := writingApp(t, "cache/x")
	repo.reading = write
	if _, err := e.BackupApp(context.Background(), app, []androidapps.Part{androidapps.PartData}); err != nil {
		t.Fatal(err)
	}
	if l.index("restic backup") != l.last("restic backup") || l.index("/system/bin/am force-stop") >= 0 {
		t.Fatalf("want one read and no forced stop: %v", l.lines)
	}
}

func TestBackupReadsAnAppOnceWhenAFileIsDatedInTheFuture(t *testing.T) {
	e, l, _, _ := newEngine(t)
	app, _ := writingApp(t, "databases/a.db")
	ahead := time.Now().AddDate(1, 0, 0)
	if err := os.Chtimes(filepath.Join(app.DataDir, "databases/a.db"), ahead, ahead); err != nil {
		t.Fatal(err)
	}
	if _, err := e.BackupApp(context.Background(), app, []androidapps.Part{androidapps.PartData}); err != nil {
		t.Fatal(err)
	}
	if l.index("restic backup") != l.last("restic backup") || l.index("/system/bin/am force-stop") >= 0 {
		t.Fatalf("want one read and no forced stop: %v", l.lines)
	}
}

func TestBackupDropsATornCopyAlsoWhenTheSecondReadFails(t *testing.T) {
	e, l, _, repo := newEngine(t)
	app, write := writingApp(t, "databases/a.db")
	ctx, cancel := context.WithCancel(context.Background())
	repo.reading = func() {
		if l.index("restic backup") != l.last("restic backup") {
			repo.fail = errors.New("the place is gone")
			cancel()
			return
		}
		write()
	}
	if _, err := e.BackupApp(ctx, app, []androidapps.Part{androidapps.PartData}); err == nil {
		t.Fatal("the failure got lost")
	}
	if l.index("restic drop ") < 0 {
		t.Fatalf("the torn copy stayed: %v", l.lines)
	}
}

func TestBackupTagsEachPartOfEachPackage(t *testing.T) {
	e, l, _, _ := newEngine(t)
	rep, err := e.BackupApp(context.Background(), notes, []androidapps.Part{androidapps.PartAPK, androidapps.PartData})
	if err != nil {
		t.Fatal(err)
	}
	if l.index("restic backup /data/app/x/base.apk,/data/app/x/split_config.apk tags=app:org.example.notes,app:org.example.notes:apk") < 0 {
		t.Fatalf("apk backup missing: %v", l.lines)
	}
	if l.index("restic backup /data/user/0/org.example.notes tags=app:org.example.notes,app:org.example.notes:data") < 0 {
		t.Fatalf("data backup missing: %v", l.lines)
	}
	if len(rep.Parts) != 2 || rep.Parts[0].Part != androidapps.PartAPK || rep.Parts[1].Bytes != 1000 {
		t.Fatalf("report wrong: %+v", rep)
	}
}

func TestBackupLeavesCachesOutOfTheDataParts(t *testing.T) {
	e, l, _, _ := newEngine(t)
	if _, err := e.BackupApp(context.Background(), notes, []androidapps.Part{androidapps.PartData}); err != nil {
		t.Fatal(err)
	}
	at := l.index("restic backup /data/user/0/org.example.notes")
	if at < 0 || !strings.Contains(l.lines[at], "/data/user/0/org.example.notes/cache") || !strings.Contains(l.lines[at], "/data/user/0/org.example.notes/code_cache") {
		t.Fatalf("caches must be excluded: %v", l.lines)
	}
}

func TestBackupSkipsAPartThatIsNotThere(t *testing.T) {
	e, l, _, _ := newEngine(t)
	e.Exists = func(p string) bool { return !strings.Contains(p, "Android/") }
	rep, err := e.BackupApp(context.Background(), notes, []androidapps.Part{androidapps.PartData, androidapps.PartExternal})
	if err != nil {
		t.Fatal(err)
	}
	if l.index("restic backup /storage") >= 0 {
		t.Fatalf("a missing folder must not reach restic: %v", l.lines)
	}
	if len(rep.Parts) != 2 || !rep.Parts[1].Skipped || rep.Parts[0].Skipped {
		t.Fatalf("report wrong: %+v", rep.Parts)
	}
}

func TestBackupStopsAtTheFirstFailedPart(t *testing.T) {
	e, _, _, repo := newEngine(t)
	repo.fail = errors.New("repository full")
	_, err := e.BackupApp(context.Background(), notes, []androidapps.Part{androidapps.PartData})
	if err == nil || !strings.Contains(err.Error(), "repository full") || !strings.Contains(err.Error(), "org.example.notes") {
		t.Fatalf("want the repository error naming the app, got %v", err)
	}
}

func TestBackupDoesNotCopyWhenTheAppCannotBeStopped(t *testing.T) {
	e, l, run, _ := newEngine(t)
	run.err = map[string]error{"/system/bin/am": errors.New("no root")}
	if _, err := e.BackupApp(context.Background(), notes, []androidapps.Part{androidapps.PartData}); err == nil {
		t.Fatal("an app that cannot be stopped must not be backed up")
	}
	if l.index("restic") >= 0 {
		t.Fatalf("nothing may be copied from a running app: %v", l.lines)
	}
}

func TestRestoreOrder(t *testing.T) {
	e, l, _, repo := newEngine(t)
	repo.latest["app:org.example.notes,app:org.example.notes:apk"] = "s-apk"
	repo.latest["app:org.example.notes,app:org.example.notes:data"] = "s-data"
	repo.files["s-apk"] = []string{"/data/app/x/base.apk", "/data/app/x/split_config.apk"}
	parts := []androidapps.Part{androidapps.PartAPK, androidapps.PartData}
	if err := e.RestoreApp(context.Background(), notes, parts); err != nil {
		t.Fatal(err)
	}
	steps := []string{
		"restic restore s-apk",
		"/system/bin/pm install-create",
		"/system/bin/pm install-write",
		"/system/bin/pm install-commit 4711",
		"/system/bin/am force-stop org.example.notes",
		"restic replace s-data",
		"/system/bin/chown -R 10333:10333 /data/user/0/org.example.notes",
		"/system/bin/restorecon -RD /data/user/0/org.example.notes",
	}
	prev := -1
	for _, s := range steps {
		at := l.index(s)
		if at < 0 || at <= prev {
			t.Fatalf("step %q is missing or out of order (at %d after %d): %v", s, at, prev, l.lines)
		}
		prev = at
	}
}

func TestRestoreInstallsEverySplitIntoOneSession(t *testing.T) {
	e, l, _, repo := newEngine(t)
	repo.latest["app:org.example.notes,app:org.example.notes:apk"] = "s-apk"
	repo.files["s-apk"] = []string{"/data/app/x/base.apk", "/data/app/x/split_config.apk"}
	if err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartAPK}); err != nil {
		t.Fatal(err)
	}
	writes := 0
	for _, s := range l.lines {
		if strings.HasPrefix(s, "/system/bin/pm install-write -S 9 4711 ") {
			writes++
		}
	}
	if writes != 2 {
		t.Fatalf("want one install-write per apk in the one session, got %d: %v", writes, l.lines)
	}
}

func TestRestoreChownsToTheUIDTheInstallGot(t *testing.T) {
	e, l, _, repo := newEngine(t)
	repo.latest["app:org.example.notes,app:org.example.notes:data"] = "s-data"
	if err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartData}); err != nil {
		t.Fatal(err)
	}
	if l.index("/system/bin/chown -R 10333:10333 /data/user/0/org.example.notes") < 0 {
		t.Fatalf("the uid pm reports wins over the stale one: %v", l.lines)
	}
}

func TestRestoreFallsBackToTheListedUID(t *testing.T) {
	e, l, run, repo := newEngine(t)
	run.out["/system/bin/pm list packages"] = ""
	repo.latest["app:org.example.notes,app:org.example.notes:data"] = "s-data"
	if err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartData}); err != nil {
		t.Fatal(err)
	}
	if l.index("/system/bin/chown -R 10231:10231 ") < 0 {
		t.Fatalf("apps.json uid expected: %v", l.lines)
	}
}

func TestRestoreRefusesAPartWithoutABackup(t *testing.T) {
	e, l, _, _ := newEngine(t)
	err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartData})
	if err == nil || !strings.Contains(err.Error(), "no backup") {
		t.Fatalf("want a no-backup error, got %v", err)
	}
	if l.index("restic restore") >= 0 || l.index("/system/bin/chown") >= 0 {
		t.Fatalf("nothing may be written: %v", l.lines)
	}
}

func TestRestoreAbandonsTheSessionWhenAnApkFails(t *testing.T) {
	e, l, run, repo := newEngine(t)
	repo.latest["app:org.example.notes,app:org.example.notes:apk"] = "s-apk"
	repo.files["s-apk"] = []string{"/data/app/x/base.apk"}
	repo.latest["app:org.example.notes,app:org.example.notes:data"] = "s-data"
	run.out["/system/bin/pm install-commit"] = "Failure [INSTALL_FAILED_VERSION_DOWNGRADE]"
	err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartAPK, androidapps.PartData})
	if err == nil || !strings.Contains(err.Error(), "INSTALL_FAILED_VERSION_DOWNGRADE") {
		t.Fatalf("want the install failure, got %v", err)
	}
	if l.index("restic replace s-data") >= 0 || l.last("/system/bin/chown") >= 0 {
		t.Fatalf("data must not be written over an app that did not install: %v", l.lines)
	}
}

func TestRestoreLeavesNewerFilesInTheSharedFolders(t *testing.T) {
	e, l, _, repo := newEngine(t)
	for _, part := range []string{"data", "devdata", "extdata", "media"} {
		repo.latest["app:org.example.notes,app:org.example.notes:"+part] = "s-" + part
	}
	parts := []androidapps.Part{androidapps.PartData, androidapps.PartDeviceData, androidapps.PartExternal, androidapps.PartMedia}
	if err := e.RestoreApp(context.Background(), notes, parts); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"restic replace s-data", "restic replace s-devdata", "restic restore s-extdata -> /", "restic restore s-media -> /"} {
		if l.index(want) < 0 {
			t.Fatalf("%q is missing: %v", want, l.lines)
		}
	}
}

func TestRestoreKeepsTheLinkToTheNativeLibraries(t *testing.T) {
	e, _, _, repo := newEngine(t)
	app := notes
	app.DataDir = t.TempDir()
	lib := filepath.Join(app.DataDir, "lib")
	if err := os.Symlink("/data/app/x/lib/arm", lib); err != nil {
		t.Skip(err)
	}
	repo.replace = func() error { return os.Remove(lib) }
	repo.latest["app:org.example.notes,app:org.example.notes:data"] = "s-data"
	if err := e.RestoreApp(context.Background(), app, []androidapps.Part{androidapps.PartData}); err != nil {
		t.Fatal(err)
	}
	if to, err := os.Readlink(lib); err != nil || filepath.ToSlash(to) != "/data/app/x/lib/arm" {
		t.Fatalf("link = %q, %v", to, err)
	}
}

func TestAFailedRestoreKeepsTheLinkToTheNativeLibraries(t *testing.T) {
	e, _, _, repo := newEngine(t)
	app := notes
	app.DataDir = t.TempDir()
	lib := filepath.Join(app.DataDir, "lib")
	if err := os.Symlink("/data/app/x/lib/arm", lib); err != nil {
		t.Skip(err)
	}
	repo.replace = func() error { return errors.Join(os.Remove(lib), errors.New("the place is gone")) }
	repo.latest["app:org.example.notes,app:org.example.notes:data"] = "s-data"
	if err := e.RestoreApp(context.Background(), app, []androidapps.Part{androidapps.PartData}); err == nil {
		t.Fatal("the failure got lost")
	}
	if _, err := os.Readlink(lib); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreExternalPartsKeepTheirGroupAndGetTheNewUser(t *testing.T) {
	e, l, _, repo := newEngine(t)
	repo.latest["app:org.example.notes,app:org.example.notes:extdata"] = "s-ext"
	if err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartExternal}); err != nil {
		t.Fatal(err)
	}
	if l.index("restic restore s-ext -> /") < 0 {
		t.Fatalf("the snapshot is restored in place: %v", l.lines)
	}
	if l.index("/system/bin/chown -R 10333 /storage/emulated/0/Android/data/org.example.notes") < 0 {
		t.Fatalf("only the owner changes, the group the file system gave stays: %v", l.lines)
	}
	if l.index("/system/bin/chown -R 10333:") >= 0 {
		t.Fatalf("a group must not be set on shared storage: %v", l.lines)
	}
	if l.index("/system/bin/restorecon -RD /storage/emulated/0/Android/data/org.example.notes") < 0 {
		t.Fatalf("labels are reset: %v", l.lines)
	}
}

func TestRootReadsAndRestoresExternalDataThroughTheRawFolder(t *testing.T) {
	e, l, _, repo := newEngine(t)
	e.RawStorage = "/data/media/0"
	parts := []androidapps.Part{androidapps.PartExternal, androidapps.PartMedia, androidapps.PartData}
	if _, err := e.BackupApp(context.Background(), notes, parts); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"restic backup /data/media/0/Android/data/org.example.notes ",
		"restic backup /data/media/0/Android/media/org.example.notes,/data/media/0/Android/obb/org.example.notes ",
		"restic backup /data/user/0/org.example.notes ",
	} {
		if l.index(want) < 0 {
			t.Fatalf("missing %q in %v", want, l.lines)
		}
	}
	repo.latest["app:org.example.notes,app:org.example.notes:media"] = "s-media"
	if err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartMedia}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"/system/bin/chown -R 10333 /data/media/0/Android/media/org.example.notes",
		"/system/bin/chown -R 10333 /data/media/0/Android/obb/org.example.notes",
		"/system/bin/restorecon -RD /data/media/0/Android/obb/org.example.notes",
	} {
		if l.index(want) < 0 {
			t.Fatalf("missing %q in %v", want, l.lines)
		}
	}
}

func TestSortedPartsStayInRestoreOrder(t *testing.T) {
	parts, _ := androidapps.ParseParts([]string{"media", "data", "apk"})
	if !slices.Equal(parts, []androidapps.Part{androidapps.PartAPK, androidapps.PartData, androidapps.PartMedia}) {
		t.Fatalf("the apk has to come first: %v", parts)
	}
}

func TestRestoringChosenSnapshotsSkipsTheLookupOfTheNewest(t *testing.T) {
	e, l, _, repo := newEngine(t)
	repo.latest["app:org.example.notes,app:org.example.notes:data"] = "s-newest"
	snaps := map[androidapps.Part]string{androidapps.PartData: "s-older"}
	if err := e.RestoreAppFrom(context.Background(), notes, snaps); err != nil {
		t.Fatal(err)
	}
	if l.index("restic replace s-older") < 0 || l.index("restic replace s-newest") >= 0 {
		t.Fatalf("the chosen snapshot must be restored: %v", l.lines)
	}
}

func TestSystemCommandsAreStartedByAbsolutePath(t *testing.T) {
	e, l, _, repo := newEngine(t)
	repo.latest["app:org.example.notes,app:org.example.notes:apk"] = "s-apk"
	repo.latest["app:org.example.notes,app:org.example.notes:data"] = "s-data"
	repo.files["s-apk"] = []string{"/data/app/x/base.apk"}
	repo.latest["app:org.example.notes,app:org.example.notes:perms"] = "s-perms"
	repo.files["s-perms"] = []string{"/perms/org.example.notes/permissions.json"}
	repo.content = map[string]string{"/perms/org.example.notes/permissions.json": `{"granted":["android.permission.CAMERA"]}`}
	parts := []androidapps.Part{androidapps.PartAPK, androidapps.PartData, androidapps.PartPermissions}
	if _, err := e.BackupApp(context.Background(), notes, parts); err != nil {
		t.Fatal(err)
	}
	if err := e.RestoreApp(context.Background(), notes, parts); err != nil {
		t.Fatal(err)
	}
	for _, line := range l.lines {
		if !strings.HasPrefix(line, "restic ") && !strings.HasPrefix(line, "/system/bin/") {
			t.Errorf("%q is started by name, which Android 10 and 11 kill with SIGSYS", line)
		}
	}
}

func TestABackupCarriesTheVersionOfTheApp(t *testing.T) {
	l := &log{}
	e := &androidapps.Engine{Runner: &fakeRunner{log: l}, Repo: &fakeRepo{log: l}, Exists: func(string) bool { return true }}
	app := androidapps.App{Package: "org.notes", VersionName: "2.1, beta", VersionCode: 21, APKs: []string{"/a/base.apk"}}
	if _, err := e.BackupApp(context.Background(), app, []androidapps.Part{androidapps.PartAPK}); err != nil {
		t.Fatal(err)
	}
	if l.index("restic backup /a/base.apk tags=app:org.notes,app:org.notes:apk,appversion:21:2.1  beta ") < 0 {
		t.Fatalf("got %v", l.lines)
	}
	if code, name := androidapps.VersionOf([]string{"app:org.notes", "appversion:21:2.1  beta"}); code != 21 || name != "2.1  beta" {
		t.Fatalf("read back %d %q", code, name)
	}
	if code, name := androidapps.VersionOf([]string{"app:org.notes"}); code != 0 || name != "" {
		t.Fatalf("read %d %q out of nothing", code, name)
	}
}

func TestDataOfAnAppThatIsGoneIsNotWrittenWithoutTheApp(t *testing.T) {
	l := &log{}
	e := &androidapps.Engine{Runner: &fakeRunner{log: l}, Repo: &fakeRepo{log: l}, Exists: func(string) bool { return true }}
	err := e.RestoreAppFrom(context.Background(), androidapps.App{Package: "org.notes"}, map[androidapps.Part]string{androidapps.PartData: "s"})
	if err == nil || l.index("restic restore") >= 0 {
		t.Fatalf("got %v after %v", err, l.lines)
	}
}

func TestAnAppGoesIntoAFolderWithoutBeingTouched(t *testing.T) {
	e, l, _, _ := newEngine(t)
	err := e.ExtractApp(context.Background(), notes, map[androidapps.Part]string{
		androidapps.PartMedia: "s3", androidapps.PartAPK: "s1", androidapps.PartData: "s2", androidapps.PartPermissions: "s4",
	}, "/storage/emulated/0/Old")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"restic extract s1 -> /storage/emulated/0/Old/org.example.notes/app",
		"restic extract s2 -> /storage/emulated/0/Old/org.example.notes/data",
		"restic extract s3 -> /storage/emulated/0/Old/org.example.notes/media",
	}
	if !slices.Equal(l.lines, want) {
		t.Fatalf("got %v", l.lines)
	}
}

func TestAPackageNameThatLeavesTheFolderIsRefused(t *testing.T) {
	for _, pkg := range []string{"", "..", "../x", "a/b"} {
		e, l, _, _ := newEngine(t)
		if err := e.ExtractApp(context.Background(), androidapps.App{Package: pkg}, map[androidapps.Part]string{androidapps.PartAPK: "s"}, "/storage/emulated/0/Old"); err == nil || len(l.lines) > 0 {
			t.Errorf("%q: %v after %v", pkg, err, l.lines)
		}
	}
}

func TestTheCacheOfAnAppOnSharedStorageStaysOut(t *testing.T) {
	e, l, _, _ := newEngine(t)
	if _, err := e.BackupApp(context.Background(), notes, []androidapps.Part{androidapps.PartExternal}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(l.lines[l.index("restic backup")], "exclude=/storage/emulated/0/Android/data/org.example.notes/cache") {
		t.Fatalf("got %v", l.lines)
	}
}
