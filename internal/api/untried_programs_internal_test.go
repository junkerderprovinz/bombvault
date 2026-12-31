package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/programs"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// installs makes these the programs on this computer.
func installs(t *testing.T, found ...programs.Program) {
	t.Helper()
	before := findPrograms
	findPrograms = func() []programs.Program { return found }
	t.Cleanup(func() { findPrograms = before })
}

// notesRig is a backup rig on a desktop with a backup of the folder of Notes,
// which nobody tried. The set was made for it, with found as its folder.
func notesRig(t *testing.T, found string) (r *restoreRig, notes string, set store.FileSet, snap string) {
	t.Helper()
	r, _ = firefoxRig(t)
	notes = filepath.Join(r.root, "config", "notes")
	installs(t)
	writeProfile(t, notes, map[string]string{"settings.json": "{}", "sub/a.db": "a"})
	set, err := r.st.CreateFileSet(store.FileSet{
		Name: "Notes", Path: belowSlash(notes), Enabled: true,
		Program: store.SetProgram{ID: "app:notes", Name: "Notes", Path: strings.ReplaceAll(found, "NOTES", belowSlash(notes))},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.BackupFileSet(context.Background(), set.ID); err != nil {
		t.Fatalf("seed backup: %v", err)
	}
	return r, notes, set, r.lastRun(t, set.ID, "backup").SnapshotID
}

func TestAnUntriedProgramIsOfferedAsWhatItIs(t *testing.T) {
	f := newPlacementFixture(t)
	f.svc.cfg.HostMountRoot, f.svc.cfg.HostSourceRoot = "/", "/"
	f.svc.SetPlatform(platform.Desktop{})
	dir := t.TempDir()
	installs(t, programs.Untried("app:notes", "Notes", dir), programs.Untried("app:git", "Git", ""))

	got := f.do(http.MethodGet, "/api/files/sets/preset", nil)["programs"].([]any)
	if len(got) != 2 {
		t.Fatalf("offers = %v, want Notes and Git", got)
	}
	notes, git := got[0].(map[string]any), got[1].(map[string]any)
	if notes["tried"] != false || notes["group"] != "other" || notes["path"] != belowSlash(dir) || notes["bound"] != false {
		t.Errorf("Notes is offered as %v", notes)
	}
	if git["path"] != "" || len(offerStrings(git["excludes"])) != 0 || git["icon"] != false {
		t.Errorf("Git without a folder is offered as %v", git)
	}
}

func TestASetRemembersTheProgramItIsMadeFor(t *testing.T) {
	f := newPlacementFixture(t)
	home := t.TempDir()
	firefox := homeIn(t, home)
	f.svc.cfg.HostMountRoot, f.svc.cfg.HostSourceRoot = "/", "/"
	f.svc.SetPlatform(platform.Desktop{})
	notes, chosen := filepath.Join(home, "notes"), filepath.Join(home, "chosen")
	for _, dir := range []string{notes, chosen, firefox} {
		writeProfile(t, dir, map[string]string{"profiles.ini": profilesIni})
	}
	tried, _ := programs.At(firefox)
	installs(t, tried, programs.Untried("app:notes", "Notes", notes), programs.Untried("app:git", "Git", ""))

	for _, c := range []struct {
		program, dir string
		want         store.SetProgram
	}{
		{"app:notes", notes, store.SetProgram{ID: "app:notes", Name: "Notes", Path: belowSlash(notes)}},
		{"app:git", chosen, store.SetProgram{ID: "app:git", Name: "Git"}},
	} {
		res := f.do(http.MethodPost, "/api/files/sets", map[string]any{"name": c.want.Name, "path": belowSlash(c.dir), "excludes": []string{}, "program": c.program})
		if res["ok"] != true {
			t.Fatalf("%s: %v", c.program, res)
		}
		set, err := f.st.GetFileSetByName(c.want.Name)
		if err != nil || set.Program != c.want {
			t.Errorf("%s is kept as %+v (%v), want %+v", c.program, set.Program, err, c.want)
		}
		if views, err := f.svc.ListFileSetViews(t.Context()); err != nil || !slices.ContainsFunc(views, func(v FileSetView) bool { return v.ID == set.ID && v.Program == c.program }) {
			t.Errorf("the list of sets does not name %s (%v)", c.program, err)
		}
	}
	for _, id := range []string{"app:gone", "firefox"} {
		res := f.do(http.MethodPost, "/api/files/sets", map[string]any{"name": "No", "path": belowSlash(notes), "excludes": []string{}, "program": id})
		if res["ok"] != false {
			t.Errorf("a set for %s is accepted", id)
		}
	}
}

func TestAnUntriedProgramIsReplacedWithTheHintThatItMayBeOpen(t *testing.T) {
	r, notes, set, snap := notesRig(t, "NOTES")
	writeProfile(t, notes, map[string]string{"newer.db": "x"})
	before := treeSum(t, notes, false)
	aside := notes + programAsideSuffix

	res := r.check(t, RestoreCheckRequest{Kind: checkFileSet, Name: set.ID, SnapshotID: snap})
	if c := lineOf(t, res, lineProgram); !res.Ready || c.Status != lineSkip || c.Reason != reasonProgramUnseen || c.Detail != "Notes" || res.Plan.SetAside != aside {
		t.Fatalf("ready=%v line=%+v plan=%+v, want Notes set aside and the hint", res.Ready, c, res.Plan)
	}
	r.restoreFirefox(t, set, snap)
	if run := r.lastRun(t, set.ID, "restore"); run.Status != "success" {
		t.Fatalf("run = %+v", run)
	}
	if got, want := filesBelow(t, notes), []string{"settings.json", "sub/a.db"}; !slices.Equal(got, want) {
		t.Errorf("restored %v, want %v", got, want)
	}
	if treeSum(t, aside, false) != before {
		t.Error("the folder set aside is not what was there before")
	}

	files := r.check(t, RestoreCheckRequest{Kind: checkFileSetFiles, Name: set.ID, SnapshotID: snap, Paths: []string{"/" + belowSlash(filepath.Join(notes, "settings.json"))}})
	if c := lineOf(t, files, lineProgram); c.Reason != reasonProgramUnseen {
		t.Errorf("single files are checked with %+v", c)
	}
}

func TestAFolderSomebodyChoseForAProgramStaysWhereItIs(t *testing.T) {
	r, notes, set, snap := notesRig(t, "")
	writeProfile(t, notes, map[string]string{"letter.txt": "not the program's"})
	res := r.check(t, RestoreCheckRequest{Kind: checkFileSet, Name: set.ID, SnapshotID: snap})
	if c := lineOf(t, res, lineProgram); c.Reason != reasonProgramUnseen || res.Plan.SetAside != "" {
		t.Errorf("line=%+v aside=%q, want the hint and nothing moved", c, res.Plan.SetAside)
	}
	r.restoreFirefox(t, set, snap)
	if got := read(t, filepath.Join(notes, "letter.txt")); got != "not the program's" {
		t.Errorf("letter.txt = %q", got)
	}
}

func TestAProgramThatLiesElsewhereOnThisComputerIsReplacedThere(t *testing.T) {
	r, _, set, snap := notesRig(t, "home/old/notes")
	here, documents := filepath.Join(r.root, "local", "Notes"), filepath.Join(r.root, "Documents")
	writeProfile(t, here, map[string]string{"settings.json": "newer"})
	writeProfile(t, documents, map[string]string{"letter.txt": "x"})
	installs(t, programs.Untried("app:notes", "Notes", here))

	res := r.check(t, RestoreCheckRequest{Kind: checkFileSet, Name: set.ID, SnapshotID: snap, TargetPath: belowSlash(here)})
	if res.Plan == nil || res.Plan.SetAside != here+programAsideSuffix {
		t.Errorf("check = %+v, want %s set aside", res, here)
	}
	res = r.check(t, RestoreCheckRequest{Kind: checkFileSet, Name: set.ID, SnapshotID: snap, TargetPath: belowSlash(documents)})
	if res.Plan == nil || res.Plan.SetAside != "" || slices.ContainsFunc(res.Checks, func(c CheckLine) bool { return c.ID == lineProgram }) {
		t.Errorf("a restore into Documents is checked with %+v", res)
	}
}

func TestAnIconIsServedForAFoundProgramAlone(t *testing.T) {
	f := newPlacementFixture(t)
	drawing := filepath.Join(t.TempDir(), "notes.svg")
	if err := os.WriteFile(drawing, []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), 0o600); err != nil {
		t.Fatal(err)
	}
	notes := programs.Untried("app:notes", "Notes", t.TempDir())
	notes.IconFile.Path = drawing
	installs(t, notes, programs.Untried("app:git", "Git", ""))
	get := func(id string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		f.h.Router().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/files/programs/icon?id="+id, nil))
		return w
	}
	if w := get("app:notes"); w.Code != http.StatusNotFound {
		t.Errorf("a server answers %d", w.Code)
	}
	f.svc.SetPlatform(platform.Desktop{})
	w := get("app:notes")
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/svg+xml" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("the icon of Notes: %d %v", w.Code, w.Header())
	}
	for _, id := range []string{"app:git", "app:gone", "", drawing} {
		if w := get(id); w.Code != http.StatusNotFound {
			t.Errorf("%q answers %d", id, w.Code)
		}
	}
}
