package api

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// homeIn makes home the signed-in user's, and returns the folder Firefox
// keeps its profiles.ini in there.
func homeIn(t *testing.T, home string) string {
	t.Helper()
	config := filepath.Join(home, "config")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("APPDATA", config)
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "local"))
	switch runtime.GOOS {
	case "windows":
		return filepath.Join(config, "Mozilla", "Firefox")
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Firefox")
	}
	return filepath.Join(home, ".mozilla", "firefox")
}

// firefoxRig is a backup rig on a desktop where root is the user's home.
func firefoxRig(t *testing.T) (r *restoreRig, firefox string) {
	t.Helper()
	r = newBackupRig(t)
	firefox = homeIn(t, r.root)
	r.svc.SetPlatform(platform.Desktop{})
	r.svc.cfg.HostMountRoot, r.svc.cfg.HostSourceRoot = "/", "/"
	settings, err := r.st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.FilesPath = belowSlash(filepath.Join(r.root, "backups", "files"))
	if err := r.st.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	return r, firefox
}

func belowSlash(native string) string {
	return strings.TrimPrefix(hostfs.Virtual(native), "/")
}

func writeProfile(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

const profilesIni = "[Profile0]\nName=default\nIsRelative=1\nPath=Profiles/abc.default\n"

// seedFirefox backs up a Firefox folder with the excludes its offer carries.
func (r *restoreRig) seedFirefox(t *testing.T, firefox string) (store.FileSet, string) {
	t.Helper()
	writeProfile(t, firefox, map[string]string{
		"profiles.ini":                                            profilesIni,
		"installs.ini":                                            "[308046B0AF4A39CB]\n",
		"Crash Reports/pending/a.dmp":                             "x",
		"Profiles/abc.default/places.sqlite":                      "bookmarks",
		"Profiles/abc.default/key4.db":                            "key",
		"Profiles/abc.default/logins.json":                        "logins",
		"Profiles/abc.default/parent.lock":                        "",
		"Profiles/abc.default/.parentlock":                        "",
		"Profiles/abc.default/lock":                               "",
		"Profiles/abc.default/cache2/entries":                     "x",
		"Profiles/abc.default/startupCache/a":                     "x",
		"Profiles/abc.default/shader-cache/a":                     "x",
		"Profiles/abc.default/thumbnails/a":                       "x",
		"Profiles/abc.default/crashes/a":                          "x",
		"Profiles/abc.default/minidumps/a":                        "x",
		"Profiles/abc.default/OfflineCache/a":                     "x",
		"Profiles/abc.default/places.sqlite-shm":                  "x",
		"Profiles/abc.default/logins.db-shm":                      "x",
		"Profiles/abc.default/storage/default/a/idb/1.sqlite-shm": "x",
		"Profiles/abc.default/storage/default/a/idb/1.sqlite-wal": "changes not in the database yet",
		"Profiles/abc.default/ImapMail/h/lock":                    "mail in a folder called lock",
		"Profiles/abc.default/Mail/h/crashes":                     "mail in a folder called crashes",
	})
	offers := r.svc.programOffers()
	// The registry of a Windows computer lists what is really installed there.
	offers = slices.DeleteFunc(offers, func(o programOffer) bool { return !o.Tried })
	if len(offers) != 1 {
		t.Fatalf("offers = %+v, want Firefox alone", offers)
	}
	set, err := r.st.CreateFileSet(store.FileSet{Name: offers[0].Name, Path: offers[0].Path, Excludes: offers[0].Excludes, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.BackupFileSet(context.Background(), set.ID); err != nil {
		t.Fatalf("seed backup: %v", err)
	}
	return set, r.lastRun(t, set.ID, "backup").SnapshotID
}

var keptOfFirefox = []string{
	"Profiles/abc.default/ImapMail/h/lock",
	"Profiles/abc.default/Mail/h/crashes",
	"Profiles/abc.default/key4.db",
	"Profiles/abc.default/logins.json",
	"Profiles/abc.default/places.sqlite",
	"Profiles/abc.default/storage/default/a/idb/1.sqlite-wal",
	"installs.ini",
	"profiles.ini",
}

func (r *restoreRig) restoreFirefox(t *testing.T, set store.FileSet, snap string) fileSetRestoreStart {
	t.Helper()
	ack, started, err := r.svc.StartRestoreFileSet(context.Background(), set.ID, snap, "local", "", true, RestoreOptions{})
	if err != nil || !started {
		t.Fatalf("StartRestoreFileSet: started=%v err=%v", started, err)
	}
	r.wait(t)
	return ack
}

func TestOnlyADesktopOffersThePrograms(t *testing.T) {
	f := newPlacementFixture(t)
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	firefox := homeIn(t, home)
	work := filepath.Join(home, "work")
	writeProfile(t, firefox, map[string]string{"profiles.ini": profilesIni + "\n[Profile1]\nName=work\nIsRelative=0\nPath=" + work + "\n"})
	f.svc.cfg.HostMountRoot, f.svc.cfg.HostSourceRoot = "/", "/"

	if got := f.do(http.MethodGet, "/api/files/sets/preset", nil)["programs"]; len(got.([]any)) != 0 {
		t.Errorf("a server offers %v", got)
	}
	f.svc.SetPlatform(platform.Desktop{})
	got := f.do(http.MethodGet, "/api/files/sets/preset", nil)["programs"].([]any)
	got = slices.DeleteFunc(got, func(o any) bool { return o.(map[string]any)["tried"] == false })
	if len(got) != 1 {
		t.Fatalf("a desktop offers %v, want Firefox", got)
	}
	offer := got[0].(map[string]any)
	if offer["name"] != "Firefox" || offer["path"] != belowSlash(firefox) || len(offerStrings(offer["excludes"])) == 0 {
		t.Errorf("offer = %v, want Firefox in %s with its excludes", offer, belowSlash(firefox))
	}
	if elsewhere := offerStrings(offer["elsewhere"]); !slices.Equal(elsewhere, []string{work}) {
		t.Errorf("elsewhere = %v, want %s", elsewhere, work)
	}
}

func TestTheListNamesTheProgramAFolderBelongsTo(t *testing.T) {
	f := newPlacementFixture(t)
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	firefox := homeIn(t, home)
	writeProfile(t, firefox, map[string]string{"profiles.ini": profilesIni})
	documents := filepath.Join(home, "Documents")
	writeProfile(t, documents, map[string]string{"a.txt": "a"})
	f.svc.cfg.HostMountRoot, f.svc.cfg.HostSourceRoot = "/", "/"
	for name, dir := range map[string]string{"Browser": firefox, "Documents": documents} {
		if _, err := f.st.CreateFileSet(store.FileSet{Name: name, Path: belowSlash(dir), Enabled: true}); err != nil {
			t.Fatal(err)
		}
	}
	named := func() map[string]any {
		got := map[string]any{}
		for _, item := range f.do(http.MethodGet, "/api/items", nil)["items"].([]any) {
			if row := item.(map[string]any); row["kind"] == "files" {
				got[row["name"].(string)] = row["program"]
			}
		}
		return got
	}

	if got := named(); got["Browser"] != nil {
		t.Errorf("a server names %v", got)
	}
	f.svc.SetPlatform(platform.Desktop{})
	if got := named(); got["Browser"] != "firefox" || got["Documents"] != nil {
		t.Errorf("a desktop names %v, want firefox for the browser alone", got)
	}
}

func offerStrings(v any) []string {
	var out []string
	for _, e := range v.([]any) {
		out = append(out, e.(string))
	}
	return out
}

func TestARestoredProgramReplacesItsFolderAndKeepsTheOldOne(t *testing.T) {
	r, firefox := firefoxRig(t)
	set, snap := r.seedFirefox(t, firefox)
	writeProfile(t, firefox, map[string]string{
		"Profiles/abc.default/places.sqlite":     "newer bookmarks",
		"Profiles/abc.default/places.sqlite-wal": "belongs to the newer bookmarks",
	})
	before := treeSum(t, firefox, false)
	aside := firefox + programAsideSuffix

	res := r.check(t, RestoreCheckRequest{Kind: checkFileSet, Name: set.ID, SnapshotID: snap})
	if !res.Ready || lineOf(t, res, lineProgram).Status != lineOK || res.Plan.SetAside != aside {
		t.Fatalf("check = %+v, plan %+v, want it ready and the folder set aside at %s", res, res.Plan, aside)
	}
	if res.Plan.Added != len(keptOfFirefox) || res.Plan.Changed != 0 || res.Plan.Extra != 0 {
		t.Errorf("plan = %+v, want every file new", res.Plan)
	}

	if ack := r.restoreFirefox(t, set, snap); ack.aside != aside {
		t.Errorf("the start names %q, want %s", ack.aside, aside)
	}
	if run := r.lastRun(t, set.ID, "restore"); run.Status != "success" {
		t.Fatalf("run = %+v", run)
	}
	if got := filesBelow(t, firefox); !slices.Equal(got, keptOfFirefox) {
		t.Errorf("restored %v, want %v", got, keptOfFirefox)
	}
	if got := read(t, filepath.Join(firefox, "Profiles", "abc.default", "places.sqlite")); got != "bookmarks" {
		t.Errorf("places.sqlite = %q", got)
	}
	if treeSum(t, aside, false) != before {
		t.Error("the folder set aside is not what was there before")
	}

	if ack := r.restoreFirefox(t, set, snap); ack.aside != aside+"-2" {
		t.Errorf("a second restore names %q, want a name of its own", ack.aside)
	}
	if treeSum(t, aside, false) != before {
		t.Error("a second restore touched the folder set aside first")
	}
}

func TestAProgramComesBackOnAComputerThatNeverHadIt(t *testing.T) {
	r, firefox := firefoxRig(t)
	set, snap := r.seedFirefox(t, firefox)
	if err := os.RemoveAll(filepath.Dir(firefox)); err != nil {
		t.Fatal(err)
	}
	if ack := r.restoreFirefox(t, set, snap); ack.aside != "" {
		t.Errorf("the start names %q with nothing to set aside", ack.aside)
	}
	if got := filesBelow(t, firefox); !slices.Equal(got, keptOfFirefox) {
		t.Errorf("restored %v, want %v", got, keptOfFirefox)
	}
}

func TestAnOpenProgramKeepsItsFolderFromBeingReplaced(t *testing.T) {
	r, firefox := firefoxRig(t)
	set, snap := r.seedFirefox(t, firefox)
	holdProgram(t, filepath.Join(firefox, "Profiles", "abc.default"))
	before := entries(t, filepath.Dir(firefox))

	res := r.check(t, RestoreCheckRequest{Kind: checkFileSet, Name: set.ID, SnapshotID: snap})
	if c := lineOf(t, res, lineProgram); res.Ready || c.Status != lineFail || c.Reason != reasonProgramOpen || c.Detail != "Firefox" {
		t.Errorf("ready=%v line=%+v, want Firefox named as open", res.Ready, c)
	}
	_, started, err := r.svc.StartRestoreFileSet(context.Background(), set.ID, snap, "local", "", true, RestoreOptions{})
	if started || err == nil || !strings.Contains(err.Error(), "Firefox is open") {
		t.Errorf("started=%v err=%v, want a refusal naming Firefox", started, err)
	}
	if got := entries(t, filepath.Dir(firefox)); !slices.Equal(got, before) {
		t.Errorf("the refused restore left %v, want %v", got, before)
	}

	// A copy next to it touches nothing Firefox uses.
	if res := r.check(t, RestoreCheckRequest{Kind: checkFileSet, Name: set.ID, SnapshotID: snap, Target: targetBeside}); !res.Ready {
		t.Errorf("a copy next to the folder is refused as well: %+v", res.Checks)
	}
}

// brokenRestores writes half a restore and fails.
type brokenRestores struct {
	ResticEngine
	half string
}

func (b brokenRestores) RestorePath(context.Context, string, string, string, restic.Mode) error {
	if err := os.MkdirAll(b.half, 0o700); err != nil {
		return err
	}
	return context.DeadlineExceeded
}

func TestAFailedRestorePutsTheProgramsFolderBack(t *testing.T) {
	r, firefox := firefoxRig(t)
	set, snap := r.seedFirefox(t, firefox)
	before := treeSum(t, firefox, false)
	r.svc.engine = brokenRestores{r.svc.engine, filepath.Join(firefox, "Profiles", "half")}
	r.restoreFirefox(t, set, snap)
	if run := r.lastRun(t, set.ID, "restore"); run.Status != "failed" {
		t.Fatalf("run = %+v, want it failed", run)
	}
	if treeSum(t, firefox, false) != before {
		t.Error("the folder is not what it was before the restore")
	}
	if _, err := os.Stat(firefox + programAsideSuffix); !os.IsNotExist(err) {
		t.Errorf("the folder set aside is still there: %v", err)
	}
}

func TestABackupLeavesOutOnlyWhatFirefoxMakesAgain(t *testing.T) {
	r, firefox := firefoxRig(t)
	set, snap := r.seedFirefox(t, firefox)
	files, _, err := r.svc.ListSnapshotFilesFileSet(context.Background(), set.ID, snap, "local")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range files {
		if rel, ok := below(f.Path, hostfs.Virtual(firefox)); ok && f.Type == "file" {
			got = append(got, rel)
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, keptOfFirefox) {
		t.Errorf("backed up %v, want %v", got, keptOfFirefox)
	}
}
