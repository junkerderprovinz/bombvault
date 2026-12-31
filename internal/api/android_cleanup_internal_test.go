package api

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
	"github.com/junkerderprovinz/bombvault/internal/hostfs"
	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

func newPhoneFixture(t *testing.T) *resticFixture {
	t.Helper()
	f := newResticFixture(t)
	f.svc.SetPlatform(platform.Android{})
	return f
}

// noise is content that does not shrink or deduplicate, so a prune shows.
func noise(t *testing.T, size int) string {
	t.Helper()
	b := make([]byte, size)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// appBackup backs up the data of an app and notes it as a version.
func (f *resticFixture) appBackup(pkg string) restic.Snapshot {
	f.t.Helper()
	f.write(pkg, map[string]string{"data.bin": noise(f.t, 400_000)})
	sn := f.backup("files", pkg, androidapps.Tags(pkg, androidapps.PartData)...)
	err := f.st.RecordAndroidAppBackup(store.AndroidAppBackup{
		Package: pkg, Part: string(androidapps.PartData), SnapshotID: sn.ID, At: snapshotUnix(sn), Bytes: 400_000,
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return sn
}

// setBackup backs up a folder of the phone.
func (f *resticFixture) setBackup(name string) restic.Snapshot {
	f.t.Helper()
	f.write(name, map[string]string{"photo.jpg": noise(f.t, 400_000)})
	return f.backup("files", name, "fileset:"+name)
}

func (f *resticFixture) fileSet(name string) store.FileSet {
	f.t.Helper()
	set, err := f.st.CreateFileSet(store.FileSet{Name: name, Path: "src/" + name, Enabled: true})
	if err != nil {
		f.t.Fatal(err)
	}
	return set
}

func (f *resticFixture) snapshotIDs() []string {
	f.t.Helper()
	repo, mode := f.repoOf("files")
	snaps, err := f.svc.engine.Snapshots(context.Background(), repo, mode)
	if err != nil {
		f.t.Fatal(err)
	}
	ids := []string{}
	for _, sn := range snaps {
		ids = append(ids, sn.ID)
	}
	return ids
}

func (f *resticFixture) packBytes() int64 {
	f.t.Helper()
	repo, _ := f.repoOf("files")
	size, err := folderBytes(filepath.Join(filepath.FromSlash(repo), "data"))
	if err != nil {
		f.t.Fatal(err)
	}
	return size
}

func (f *resticFixture) cleanup(ids ...string) map[string]any {
	f.t.Helper()
	return f.do(http.MethodPost, "/api/android/cleanup", map[string]any{"repo": "", "snapshots": ids})
}

func (f *resticFixture) cleanupState() map[string]any {
	f.t.Helper()
	return f.do(http.MethodGet, "/api/android/cleanup", nil)["cleanup"].(map[string]any)
}

func (f *resticFixture) cleanupEnd() map[string]any {
	f.t.Helper()
	for range 1200 {
		if st := f.cleanupState(); st["running"] == false && st["endedAt"] != nil {
			return st
		}
		time.Sleep(50 * time.Millisecond)
	}
	f.t.Fatal("the clean-up did not end")
	return nil
}

func TestACleanUpDeletesTheChosenBackupsAndFreesTheirSpace(t *testing.T) {
	f := newPhoneFixture(t)
	f.fileSet("photos")
	oldApp, oldSet := f.appBackup("org.notes"), f.setBackup("photos")
	newApp, newSet := f.appBackup("org.notes"), f.setBackup("photos")
	before := f.packBytes()

	if out := f.cleanup(oldApp.ID, oldSet.ID); out["ok"] != true {
		t.Fatalf("refused: %v", out)
	}
	st := f.cleanupEnd()
	if st["error"] != "" || st["deleted"] != float64(2) {
		t.Fatalf("the clean-up ended with %v", st)
	}

	left := f.snapshotIDs()
	slices.Sort(left)
	want := []string{newApp.ID, newSet.ID}
	slices.Sort(want)
	if !slices.Equal(left, want) {
		t.Errorf("left in the repository: %v, want %v", left, want)
	}
	freed := before - f.packBytes()
	if freed < 600_000 {
		t.Errorf("the packs shrank by %d bytes, want the size of both backups", freed)
	}
	if said, _ := st["freed"].(float64); said < 600_000 {
		t.Errorf("the clean-up reports %v bytes freed", st["freed"])
	}
	versions, err := f.st.AndroidAppVersions("org.notes")
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != 1 || versions[0].SnapshotID != newApp.ID {
		t.Errorf("versions after the clean-up: %+v", versions)
	}
	repo, mode := f.repoOf("files")
	if err := f.svc.engine.CheckData(context.Background(), repo, restic.Sample{Percent: 100}, mode); err != nil {
		t.Errorf("the repository after the clean-up: %v", err)
	}
}

func TestACleanUpRefusesWhatHasToStayAndDeletesNothing(t *testing.T) {
	f := newPhoneFixture(t)
	f.fileSet("photos")
	protected := f.appBackup("org.notes")
	spare := f.appBackup("org.notes")
	newest := f.appBackup("org.notes")
	newestSet := f.setBackup("photos")
	stranger := f.backup("files", "photos", "container:web")
	foreignApp := f.backup("files", "photos", androidapps.Tags("org.elsewhere", androidapps.PartData)...)

	versions, err := f.st.AndroidAppVersions("org.notes")
	if err != nil {
		t.Fatal(err)
	}
	on := true
	if err := f.svc.setAndroidVersion(context.Background(), versions[2].ID, nil, &on); err != nil {
		t.Fatal(err)
	}
	v, err := f.st.AndroidAppVersion(versions[2].ID)
	if err != nil {
		t.Fatal(err)
	}
	if v.SnapshotID == protected.ID {
		t.Fatal("protecting a backup kept its snapshot id")
	}
	before := f.snapshotIDs()

	for name, c := range map[string]struct {
		ids  []string
		code string
	}{
		"protected":                {[]string{spare.ID, v.SnapshotID}, codeCleanupProtected},
		"newest of an app":         {[]string{spare.ID, newest.ID}, codeCleanupNewest},
		"newest of a folder":       {[]string{newestSet.ID}, codeCleanupNewest},
		"no backup of the phone":   {[]string{stranger.ID}, codeCleanupUnknown},
		"an app of another phone":  {[]string{foreignApp.ID}, codeCleanupUnknown},
		"already gone":             {[]string{spare.ID, protected.ID}, codeCleanupUnknown},
		"a short id":               {[]string{spare.ID[:8]}, codeCleanupUnknown},
		"nothing chosen":           {[]string{}, codeCleanupEmpty},
		"every backup of the app":  {[]string{v.SnapshotID, spare.ID, newest.ID}, codeCleanupProtected},
		"an argument for a binary": {[]string{"--help"}, codeCleanupUnknown},
	} {
		out := f.cleanup(c.ids...)
		if out["ok"] != false || out["code"] != c.code {
			t.Errorf("%s: %v, want code %s", name, out, c.code)
		}
	}
	if after := f.snapshotIDs(); !slices.Equal(after, before) {
		t.Errorf("a refused clean-up changed the repository: %v, was %v", after, before)
	}
}

func TestAnAppendOnlyPlaceRefusesACleanUp(t *testing.T) {
	f := newPhoneFixture(t)
	old := f.appBackup("org.notes")
	f.appBackup("org.notes")
	row, err := f.st.UpsertOffsiteTarget(store.OffsiteTarget{Role: store.RoleRepo, Name: "vault", Repo: "backups/files", Enabled: true, Immutable: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE android_app_versions SET repo = ?`, row.ID); err != nil {
		t.Fatal(err)
	}
	before := f.snapshotIDs()
	out := f.do(http.MethodPost, "/api/android/cleanup", map[string]any{"repo": row.ID, "snapshots": []string{old.ID}})
	if out["ok"] != false || out["code"] != codeCleanupAppendOnly {
		t.Errorf("got %v, want the append-only refusal", out)
	}
	if after := f.snapshotIDs(); !slices.Equal(after, before) {
		t.Errorf("a refused clean-up changed the repository: %v, was %v", after, before)
	}
}

func TestTheCleanUpListSaysWhatMayGo(t *testing.T) {
	f := newPhoneFixture(t)
	f.fileSet("photos")
	old := f.appBackup("org.notes")
	set := f.setBackup("photos")
	newest := f.appBackup("org.notes")
	f.backup("files", "photos", "container:web")

	out := f.do(http.MethodGet, "/api/android/backups?repo=", nil)
	got := map[string]map[string]any{}
	for _, row := range out["backups"].([]any) {
		m := row.(map[string]any)
		got[m["id"].(string)] = m
	}
	if len(got) != 3 {
		t.Fatalf("listed %v, want the two app backups and the folder", out["backups"])
	}
	if m := got[old.ID]; m["newest"] != false || m["package"] != "org.notes" || m["part"] != "data" || m["at"] != float64(snapshotUnix(old)) {
		t.Errorf("old app backup: %v", m)
	}
	if m := got[old.ID]; m["added"].(float64) < 300_000 {
		t.Errorf("the old backup says it added %v bytes", m["added"])
	}
	if got[newest.ID]["newest"] != true || got[set.ID]["newest"] != true || got[set.ID]["set"] != "photos" {
		t.Errorf("newest app %v, newest folder %v", got[newest.ID], got[set.ID])
	}
}

func TestAFailedPruneIsReportedWithTheBackupsGone(t *testing.T) {
	f := newPhoneFixture(t)
	old := f.appBackup("org.notes")
	f.appBackup("org.notes")
	f.svc.engine = failingPrune{f.svc.engine}

	if out := f.cleanup(old.ID); out["ok"] != true {
		t.Fatalf("refused: %v", out)
	}
	st := f.cleanupEnd()
	if st["error"] == "" || st["step"] != cleanupPruning || st["deleted"] != float64(1) {
		t.Errorf("the clean-up ended with %v", st)
	}
	if slices.Contains(f.snapshotIDs(), old.ID) {
		t.Error("the backup is still there")
	}
}

type failingPrune struct{ ResticEngine }

func (failingPrune) Prune(context.Context, string, restic.Mode) error {
	return errors.New("the disk is full")
}

func TestAPlaceOnThePhoneSaysHowFullItIs(t *testing.T) {
	f := newPhoneFixture(t)
	var asked string
	f.svc.diskStat = func(path string) (diskStatResult, error) {
		asked = path
		return diskStatResult{Free: 100, Used: 900, Total: 1024, Volume: "dev:1"}, nil
	}
	out := f.do(http.MethodGet, "/api/android/storage", nil)
	if out["used"] != float64(900) || out["free"] != float64(100) {
		t.Errorf("got %v", out)
	}
	if _, err := os.Stat(asked); err != nil {
		t.Errorf("the folder of a place without a backup was asked by %q: %v", asked, err)
	}
	if repo, _ := f.repoOf("files"); !localRepoMissing(repo) {
		t.Error("asking for the room made a repository")
	}

	f.svc.diskStat = func(string) (diskStatResult, error) { return diskStatResult{}, errors.New("no statfs") }
	if out := f.do(http.MethodGet, "/api/android/storage", nil); out["ok"] != true || out["used"] != nil || out["free"] != nil {
		t.Errorf("a place that cannot say answered %v", out)
	}
}

func TestAFolderThatIsGoneOrTakesNoFilesDoesNotAnswer(t *testing.T) {
	f := newPhoneFixture(t)
	f.svc.diskStat = func(string) (diskStatResult, error) {
		return diskStatResult{Free: 100, Used: 900, Total: 1024, Volume: "dev:1"}, nil
	}
	repo, mode := f.repoOf("files")
	if err := f.svc.EnsureRepo(context.Background(), repo, mode); err != nil {
		t.Fatal(err)
	}
	if out := f.do(http.MethodGet, "/api/android/storage", nil); out["ok"] != true || out["free"] != float64(100) {
		t.Fatalf("a folder with backups answered %v", out)
	}
	if left, _ := filepath.Glob(filepath.Join(hostfs.Native(repo), ".bombvault*")); len(left) != 0 {
		t.Errorf("looking at the folder left %v", left)
	}

	if err := os.RemoveAll(hostfs.Native(repo)); err != nil {
		t.Fatal(err)
	}
	if out := f.do(http.MethodGet, "/api/android/storage", nil); out["ok"] != false {
		t.Errorf("a deleted folder answered %v", out)
	}

	// A file in its place refuses new files on every system.
	if err := os.WriteFile(hostfs.Native(repo), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if out := f.do(http.MethodGet, "/api/android/storage", nil); out["ok"] != false {
		t.Errorf("a folder that takes no files answered %v", out)
	}
}

func TestARemotePlaceIsAskedForItsRoomOnceAMinute(t *testing.T) {
	f := newPhoneFixture(t)
	row, err := f.st.UpsertOffsiteTarget(store.OffsiteTarget{Role: store.RoleRepo, Name: "cloud", Repo: "rclone:cloud:phone", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	total, calls := int64(1000), 0
	f.svc.rcloneAbout = func(context.Context, string) (aboutResult, error) {
		calls++
		return aboutResult{Free: 50, Total: &total}, nil
	}
	for i := range 2 {
		out := f.do(http.MethodGet, "/api/android/storage?repo="+row.ID, nil)
		if out["used"] != float64(950) || out["free"] != float64(50) {
			t.Errorf("read %d: %v", i, out)
		}
	}
	if calls != 1 {
		t.Errorf("the remote was asked %d times", calls)
	}
}

func snapshotUnix(sn restic.Snapshot) int64 { return parseSnapshotTime(sn.Time).Unix() }

func TestTheNewestOfTwoBackupsInOneSecondIsTheLaterOne(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	st := store.New(db)
	if _, err := st.CreateFileSet(store.FileSet{Name: "photos", Path: "src/photos", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	tags := []string{"fileset:photos"}
	list, err := (&Service{store: st}).phoneBackupsIn("", []restic.Snapshot{
		{ID: "earlier", Time: "2026-12-21T10:00:00.2Z", Tags: tags},
		{ID: "later", Time: "2026-12-21T10:00:00.7Z", Tags: tags},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != "later" || !list[0].Newest || list[1].Newest {
		t.Errorf("got %+v", list)
	}
}
