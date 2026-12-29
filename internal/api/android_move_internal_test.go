package api

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

const oldPhoneKey = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"

// phoneWithKey is a phone whose shared storage is the fixture's folder and
// whose backups are under key.
func phoneWithKey(t *testing.T, key string) *resticFixture {
	t.Helper()
	f := newPhoneFixture(t)
	f.svc.cfg.AppKey, f.svc.cfg.AndroidStorage = key, f.root
	f.svc.forgetBackupKey()
	return f
}

// oldPhoneIn is a phone that backed up an app twice and a folder, whose
// repository then moved below the storage of next.
func oldPhoneIn(t *testing.T, next *resticFixture) (repoID string) {
	t.Helper()
	old := phoneWithKey(t, oldPhoneKey)
	apps := `[{"package":"org.notes","label":"My notes","apks":["/data/app/n/base.apk"]}]`
	if err := os.MkdirAll(filepath.Join(old.svc.cfg.DataDir, "android"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(androidapps.ListPath(old.svc.cfg.DataDir), []byte(apps), 0o600); err != nil {
		t.Fatal(err)
	}
	old.do(http.MethodPut, "/api/android/choices", map[string]any{"device": "Old phone", "settings": map[string]any{"sched.min": "90"}})
	for i, body := range []string{"first", "second"} {
		old.write("notes", map[string]string{"base.apk": body})
		old.backup("files", "notes", append(androidapps.Tags("org.notes", androidapps.PartAPK), fmt.Sprintf("appversion:%d:1.%d", i+1, i+1), fmt.Sprintf("appneeds:%d:arm64-v8a+x86", 29+i), "appstore:org.fdroid.fdroid")...)
	}
	old.write("notes-data", map[string]string{"db": "rows"})
	old.backup("files", "notes-data", androidapps.Tags("org.notes", androidapps.PartData)...)
	old.write("photos", map[string]string{"one.jpg": "old one", "two.jpg": "old two"})
	set := old.fileSet("photos")
	if started, err := old.svc.StartBackupFilesAll(context.Background(), []string{set.ID}); err != nil || !started {
		t.Fatalf("backing up the folder: %v %v", started, err)
	}
	phoneIsDone(t, func() bool { return !old.svc.BackupInProgress() })
	old.svc.WaitForSamples()

	repo, _ := old.repoOf("files")
	if err := os.MkdirAll(filepath.Join(filepath.FromSlash(next.root), "card"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.FromSlash(repo), filepath.Join(filepath.FromSlash(next.root), "card", "old")); err != nil {
		t.Fatal(err)
	}
	return next.place("old", "card/old")
}

func (f *resticFixture) place(name, location string) string {
	f.t.Helper()
	row, err := f.st.UpsertOffsiteTarget(store.OffsiteTarget{Role: store.RoleRepo, Name: name, Repo: location, Enabled: true})
	if err != nil {
		f.t.Fatal(err)
	}
	return row.ID
}

func phoneIsDone(t *testing.T, done func() bool) {
	t.Helper()
	for range 1200 {
		if done() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("it did not end")
}

// treeOf is every file and folder below dir with its size and time of change.
func treeOf(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		out = append(out, strings.Join([]string{p, info.ModTime().String(), info.Mode().String()}, " "))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// settledTreeOf is treeOf once the disk has caught up: NTFS notes the deletion of
// the last lock on its folder a moment later.
func settledTreeOf(t *testing.T, dir string) []string {
	t.Helper()
	tree := treeOf(t, dir)
	for {
		time.Sleep(time.Second)
		next := treeOf(t, dir)
		if slices.Equal(next, tree) {
			return tree
		}
		tree = next
	}
}

func (f *resticFixture) look(repoID, key string) map[string]any {
	f.t.Helper()
	return f.do(http.MethodPost, "/api/android/move/look", map[string]any{"repo": repoID, "key": key})
}

func TestLookingAtAnOldPhoneListsItsBackupsAndWritesNothing(t *testing.T) {
	f := phoneWithKey(t, strings.Repeat("b", 64))
	id := oldPhoneIn(t, f)
	card := filepath.Join(filepath.FromSlash(f.root), "card", "old")
	before := settledTreeOf(t, card)

	typed := strings.ToUpper(oldPhoneKey[:32]) + "\n " + oldPhoneKey[32:]
	out := f.look(id, typed)
	if out["ok"] != true {
		t.Fatalf("refused: %v", out)
	}
	phone := out["phone"].(map[string]any)
	apps, sets := phone["apps"].([]any), phone["sets"].([]any)
	if len(apps) != 1 || len(sets) != 1 {
		t.Fatalf("got %v", phone)
	}
	app := apps[0].(map[string]any)
	if app["package"] != "org.notes" || app["label"] != "My notes" || len(app["parts"].([]any)) != 2 {
		t.Errorf("app: %v", app)
	}
	if app["minSdk"] != float64(30) || !reflect.DeepEqual(app["abis"], []any{"arm64-v8a", "x86"}) {
		t.Errorf("the newest backup needs Android 30 and one of two processors: %v", app)
	}
	if sets[0].(map[string]any)["name"] != "photos" {
		t.Errorf("folder: %v", sets[0])
	}
	if phone["device"] != "Old phone" || phone["settings"].(map[string]any)["sched.min"] != "90" {
		t.Errorf("device %v, settings %v", phone["device"], phone["settings"])
	}

	if after := treeOf(t, card); !slices.Equal(after, before) {
		t.Errorf("looking changed the repository:\n%s\nwas\n%s", strings.Join(after, "\n"), strings.Join(before, "\n"))
	}
	if key, _ := f.svc.backupKey(); key != strings.Repeat("b", 64) {
		t.Error("looking took the key over")
	}
	if rows, _ := f.st.AndroidAppBackups(); len(rows) != 0 {
		t.Errorf("looking listed backups as this phone's: %v", rows)
	}
}

func TestAnOldPhoneDoesNotOfferBombVaultItself(t *testing.T) {
	s := &Service{cfg: config.Config{AndroidPackage: "org.example.vault"}}
	snap := func(pkg string) restic.Snapshot {
		return restic.Snapshot{ID: pkg, Time: "2026-01-02T03:04:05Z", Tags: androidapps.Tags(pkg, androidapps.PartData)}
	}
	old := s.sortOldPhone([]restic.Snapshot{snap("org.example.vault"), snap("org.example.notes")})
	if len(old.Apps) != 1 || old.Apps[0].Package != "org.example.notes" || len(old.snaps) != 1 {
		t.Fatalf("got %+v", old)
	}
}

func TestABackupUnderANameNoAppCanHaveIsLeftOut(t *testing.T) {
	for _, name := range []string{"../../bombvault", "org.example/../..", "org..example", ".hidden", "org.example.", `org\example`} {
		if pkg, part := appOfTags(androidapps.Tags(name, androidapps.PartData)); pkg != "" || part != "" {
			t.Errorf("%q was read as the app %q", name, pkg)
		}
	}
	for _, name := range []string{"org.example.notes", "com.Example_2.app", "android", string(androidapps.PartMessages)} {
		if pkg, _ := appOfTags(androidapps.Tags(name, androidapps.PartData)); pkg != name {
			t.Errorf("%q was read as %q", name, pkg)
		}
	}
}

func TestLookingAtAnOldPhoneTellsTheFailuresApart(t *testing.T) {
	f := phoneWithKey(t, strings.Repeat("b", 64))
	id := oldPhoneIn(t, f)
	if err := os.MkdirAll(filepath.Join(filepath.FromSlash(f.root), "card", "empty"), 0o750); err != nil {
		t.Fatal(err)
	}
	f.write("web", map[string]string{"index.html": "hello"})
	f.backup("files", "web", "container:web")
	longest := moveLookLongest
	moveLookLongest = 15 * time.Second
	t.Cleanup(func() { moveLookLongest = longest })
	for name, c := range map[string]struct{ repo, key, code string }{
		"another key":             {id, strings.Repeat("c", 64), codeMoveWrongKey},
		"twelve words":            {id, "one two three four five six seven eight nine ten eleven twelve", codeMoveWrongKey},
		"an empty folder":         {f.place("empty", "card/empty"), oldPhoneKey, codeMoveNothing},
		"no backup of a phone":    {"", strings.Repeat("b", 64), codeMoveNothing},
		"a card that is not in":   {f.place("gone", "other-card/backups/old"), oldPhoneKey, codeMoveUnreachable},
		"a server that is not up": {f.place("server", "rest:http://127.0.0.1:1/old"), oldPhoneKey, codeMoveUnreachable},
	} {
		if out := f.look(c.repo, c.key); out["ok"] != false || out["code"] != c.code {
			t.Errorf("%s: %v, want %s", name, out, c.code)
		}
	}
}

func TestAMoveRestoresWhatWasChosenAndBacksUpOnFromHere(t *testing.T) {
	f := phoneWithKey(t, strings.Repeat("b", 64))
	id := oldPhoneIn(t, f)
	f.write("photos", map[string]string{"new.jpg": "taken here"})
	req := map[string]any{"repo": id, "key": oldPhoneKey, "apps": []string{"org.notes"}, "sets": []map[string]any{{"name": "photos", "excludes": []string{"*.mp4"}}}}

	if out := f.do(http.MethodPost, "/api/android/move", req); out["ok"] != false {
		t.Fatalf("started without a confirmation: %v", out)
	}
	if key, _ := f.svc.backupKey(); key == oldPhoneKey {
		t.Fatal("the key was taken over without a confirmation")
	}

	// The folder was backed up from the storage of the old phone, which the
	// test keeps in another folder than this phone's.
	old, err := f.svc.lookAtOldPhone(context.Background(), id, oldPhoneKey)
	if err != nil {
		t.Fatal(err)
	}
	oldRoot := filepath.ToSlash(commonAncestor(old.snaps[slices.IndexFunc(old.snaps, func(sn restic.Snapshot) bool {
		return slices.Contains(sn.Tags, "fileset:photos")
	})].Paths))
	f.svc.cfg.AndroidStorage = strings.TrimSuffix(oldRoot, "/src/photos")

	req["confirm"] = true
	if out := f.do(http.MethodPost, "/api/android/move", req); out["ok"] != true {
		t.Fatalf("refused: %v", out)
	}
	phoneIsDone(t, func() bool { return !f.svc.androidMoveNow().Running })
	if m := f.svc.androidMoveNow(); len(m.Errors) != 0 || m.Installs != 1 || m.Done != 1 {
		t.Errorf("the move ended with %+v", m)
	}

	apk, err := os.ReadFile(filepath.Join(androidapps.InstallDir(f.svc.cfg.DataDir), "org.notes", "base.apk"))
	if err != nil || string(apk) != "second" {
		t.Errorf("handed over for install: %q %v, want the newest", apk, err)
	}
	photos := filepath.Join(filepath.FromSlash(f.root), "src", "photos")
	for name, want := range map[string]string{"one.jpg": "old one", "two.jpg": "old two", "new.jpg": "taken here"} {
		if got, err := os.ReadFile(filepath.Join(photos, name)); err != nil || string(got) != want { //nolint:gosec // G304: a file of this test
			t.Errorf("%s: %q %v, want %q", name, got, err, want)
		}
	}
	if key, _ := f.svc.backupKey(); key != oldPhoneKey {
		t.Error("the key of the old backups was not taken over")
	}
	versions, err := f.st.AndroidAppVersions("org.notes")
	if err != nil || len(versions) != 3 {
		t.Errorf("versions of the old phone here: %+v %v", versions, err)
	}
	if v := versions[slices.IndexFunc(versions, func(v store.AndroidAppVersion) bool { return v.Part == "apk" })]; !v.Imported || v.Label != "My notes" || v.VersionCode != 2 || v.VersionName != "1.2" {
		t.Errorf("the newest app backup of the old phone: %+v", v)
	}

	set, err := f.st.GetFileSetByName("photos")
	if err != nil || set.Repo != id || !slices.Equal(set.Excludes, []string{"*.mp4"}) {
		t.Fatalf("the folder here: %+v %v", set, err)
	}
	if _, err := f.svc.BackupFileSet(context.Background(), set.ID); err != nil {
		t.Fatalf("backing up on from here: %v", err)
	}
	snaps, err := f.svc.SnapshotsFileSet(context.Background(), set.ID, "local")
	if err != nil || len(snaps) != 2 {
		t.Errorf("backups of the folder after the next run: %d %v", len(snaps), err)
	}
}

func TestAPhoneWithBackupsOfItsOwnKeepsItsKey(t *testing.T) {
	f := phoneWithKey(t, strings.Repeat("b", 64))
	id := oldPhoneIn(t, f)
	f.appBackup("org.mine")
	out := f.do(http.MethodPost, "/api/android/move", map[string]any{"repo": id, "key": oldPhoneKey, "apps": []string{"org.notes"}, "confirm": true})
	if out["ok"] != false || out["code"] != "adopt-own-backups" {
		t.Errorf("got %v", out)
	}
	if key, _ := f.svc.backupKey(); key != strings.Repeat("b", 64) {
		t.Error("the key was replaced")
	}
	if f.svc.BackupInProgress() {
		t.Error("the refused move still holds the backups")
	}
}

func TestAMoveTakesTheRecordsThisPhoneCanAdd(t *testing.T) {
	old := oldPhone{own: map[androidapps.Part]string{androidapps.PartMessages: "s-sms", androidapps.PartCalendar: "s-cal", androidapps.PartWifi: "s-wifi"}}
	req := moveRequest{Records: []string{"sms", "calendar"}, Wifi: true}
	for name, c := range map[string]struct {
		cfg     config.Config
		items   []string
		refused []string
	}{
		"root":                 {config.Config{AndroidRoot: true}, []string{"sms", "calendar", "wifi"}, nil},
		"the app without root": {config.Config{AndroidRecords: "@records"}, []string{"sms", "calendar"}, []string{"Wi-Fi: this backup needs root"}},
		"neither of them":      {config.Config{}, nil, []string{"SMS: this backup needs root", "Calendar: this backup needs root", "Wi-Fi: this backup needs root"}},
	} {
		var problems, items []string
		run := (&Service{cfg: c.cfg}).moveRun("card", old, req, &problems)
		for _, it := range run.items {
			items = append(items, it.app.Package)
			if part := it.parts[0]; it.repoID != "card" || it.snaps[part] != old.own[part] {
				t.Errorf("%s: %+v", name, it)
			}
		}
		if !slices.Equal(items, c.items) || !slices.Equal(problems, c.refused) {
			t.Errorf("%s: items %v, problems %v", name, items, problems)
		}
	}
}

func TestAStartClearsWhatAnEndedRunLeftOnThePhone(t *testing.T) {
	data := t.TempDir()
	put := func(name string) string {
		p := filepath.Join(data, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	left := []string{put("android/scratch/restore-1/messages.json"), put("android/scratch/wifi/wifi.json"), put("android/scratch/profile-7/profile.json")}
	kept := []string{put("android/install/org.example.notes/request.json"), put("profile-pictures/notes.jpg")}
	(&Service{cfg: config.Config{DataDir: data}}).SweepAndroidScratch()
	for _, p := range left {
		if _, err := os.Stat(p); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s is still there", p)
		}
	}
	for _, p := range kept {
		if _, err := os.Stat(p); err != nil {
			t.Error(err)
		}
	}
}
