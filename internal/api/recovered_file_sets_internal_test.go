package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/programs"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// newComputer gives the rig an empty database and an empty folder for its
// backups, with second as a location that holds those of the lost computer.
func (r *restoreRig) newComputer(t *testing.T, second string) store.OffsiteTarget {
	t.Helper()
	st := newTestStore(t)
	settings, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.FilesPath = belowSlash(filepath.Join(r.root, "new", "files"))
	settings.EncryptionEnabled = false
	if err := st.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	target, err := st.UpsertOffsiteTarget(store.OffsiteTarget{Domain: "files", Name: "USB disk", Repo: second, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	r.st = st
	r.svc = NewService(r.svc.cfg, st, r.docker, r.virsh, restic.Restic{Bin: "restic"})
	r.svc.SetPlatform(platform.Desktop{})
	r.svc.SetProgress(r.progress)
	return target
}

func (r *restoreRig) request(t *testing.T, method, path string) map[string]any {
	t.Helper()
	w := httptest.NewRecorder()
	NewHandler(r.svc.cfg, r.st, r.docker, r.svc, nil, nil).Router().ServeHTTP(w, jsonReq(method, path, strings.NewReader("{}")))
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != http.StatusOK || out["ok"] != true {
		t.Fatalf("%s %s = %d: %s", method, path, w.Code, w.Body)
	}
	return out
}

// recover brings the entries back the way the emergency window does and
// returns the one called name.
func (r *restoreRig) recover(t *testing.T, name string) store.FileSet {
	t.Helper()
	r.request(t, http.MethodPost, "/api/emergency/offsite-entries")
	set, err := r.st.GetFileSetByName(name)
	if err != nil {
		t.Fatalf("%s did not come back: %v", name, err)
	}
	return set
}

func (r *restoreRig) item(t *testing.T, id string) map[string]any {
	t.Helper()
	items := r.request(t, http.MethodGet, "/api/items")["items"].([]any)
	i := slices.IndexFunc(items, func(it any) bool { return it.(map[string]any)["key"] == id })
	if i < 0 {
		t.Fatalf("no item %s in %v", id, items)
	}
	return items[i].(map[string]any)
}

func (r *restoreRig) filesRepo() string {
	return belowSlash(filepath.Join(r.root, "backups", "files"))
}

// listCounter counts the listings of each repository.
type listCounter struct {
	ResticEngine
	lists map[string]int
}

func (c listCounter) Snapshots(ctx context.Context, repo string, mode restic.Mode) ([]restic.Snapshot, error) {
	c.lists[repo]++
	return c.ResticEngine.Snapshots(ctx, repo, mode)
}

func TestARecoveredEntryKnowsTheBackupsAtTheSecondLocation(t *testing.T) {
	r, _, old, _ := notesRig(t, "NOTES")
	taken := r.lastRun(t, old.ID, "backup").StartedAt
	target := r.newComputer(t, r.filesRepo())
	set := r.recover(t, "Notes")

	counted := listCounter{r.svc.engine, map[string]int{}}
	r.svc.engine = counted
	item := r.item(t, set.ID)
	held, _ := item["heldBackup"].(map[string]any)
	if at, _ := held["at"].(float64); held["place"] != offsiteSourcePrefix+target.ID || int64(at) < taken {
		t.Errorf("heldBackup = %v, want the one of %d at the USB disk", item["heldBackup"], taken)
	}
	if item["lastBackup"] != float64(0) {
		t.Errorf("lastBackup = %v, but this computer made none", item["lastBackup"])
	}
	if len(counted.lists) != 0 {
		t.Errorf("the list of entries read %v", counted.lists)
	}
	one := r.request(t, http.MethodGet, "/api/items/files/"+set.ID)["item"].(map[string]any)
	if got, _ := one["heldBackup"].(map[string]any); got["place"] != held["place"] || got["at"] != held["at"] {
		t.Errorf("the entry alone names %v, the list %v", got, held)
	}

	target.Enabled = false
	if _, err := r.st.UpsertOffsiteTarget(target); err != nil {
		t.Fatal(err)
	}
	if got := r.item(t, set.ID)["heldBackup"]; got != nil {
		t.Errorf("heldBackup = %v with the location switched off", got)
	}
}

func TestARecoveredEntryKnowsTheBackupsInTheOwnFolder(t *testing.T) {
	r, _, _, _ := notesRig(t, "NOTES")
	repo := r.filesRepo()
	r.newComputer(t, "elsewhere")
	settings, err := r.st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.FilesPath = repo
	if err := r.st.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.DiscoverFileSets(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	set, err := r.st.GetFileSetByName("Notes")
	if err != nil {
		t.Fatal(err)
	}
	if held, _ := r.item(t, set.ID)["heldBackup"].(map[string]any); held["at"] == nil || held["place"] != nil {
		t.Errorf("heldBackup = %v, want one without a place to read first", held)
	}
	if set.Program.ID != "app:notes" {
		t.Errorf("program = %+v, want Notes", set.Program)
	}
}

func TestAServerNamesNoHeldBackup(t *testing.T) {
	r, _, _, _ := notesRig(t, "NOTES")
	r.newComputer(t, r.filesRepo())
	r.svc.SetPlatform(platform.Generic{})
	set := r.recover(t, "Notes")
	if got := r.item(t, set.ID)["heldBackup"]; got != nil {
		t.Errorf("heldBackup = %v", got)
	}
	if copies, err := r.st.ItemCopiesForDomain("files"); err != nil || len(copies) != 0 {
		t.Errorf("the emergency recorded %v (%v)", copies, err)
	}
	if set.Program.ID != "" {
		t.Errorf("program = %+v", set.Program)
	}
}

func TestARecoveredProgramSetsItsFolderOnTheNewComputerAside(t *testing.T) {
	r, _, _, snap := notesRig(t, "NOTES")
	r.newComputer(t, r.filesRepo())
	here, documents := filepath.Join(r.root, "local", "Notes"), filepath.Join(r.root, "Documents")
	writeProfile(t, here, map[string]string{"settings.json": "newer", "newer.db": "x"})
	writeProfile(t, documents, map[string]string{"letter.txt": "x"})
	before := treeSum(t, here, false)
	installs(t, programs.Untried("app:notes", "Notes", here), programs.Untried("app:other", "Other", documents))
	set := r.recover(t, "Notes")

	res := r.check(t, RestoreCheckRequest{Kind: checkFileSet, Name: set.ID, SnapshotID: snap, Source: "offsite", TargetPath: belowSlash(documents)})
	if res.Plan == nil || res.Plan.SetAside != "" {
		t.Errorf("a restore into the folder of another program is checked with %+v", res)
	}
	aside := here + programAsideSuffix
	res = r.check(t, RestoreCheckRequest{Kind: checkFileSet, Name: set.ID, SnapshotID: snap, Source: "offsite", TargetPath: belowSlash(here)})
	if res.Plan == nil || res.Plan.SetAside != aside {
		t.Fatalf("check = %+v, want %s set aside", res, here)
	}
	if _, started, err := r.svc.StartRestoreFileSet(t.Context(), set.ID, snap, "offsite", belowSlash(here), true, RestoreOptions{}); err != nil || !started {
		t.Fatalf("started=%v err=%v", started, err)
	}
	r.wait(t)
	if got, want := filesBelow(t, here), []string{"settings.json", "sub/a.db"}; !slices.Equal(got, want) {
		t.Errorf("restored %v, want %v", got, want)
	}
	if treeSum(t, aside, false) != before {
		t.Error("the folder set aside is not what was there before")
	}
}

func TestABackupThatNamesNoProgramMovesNothing(t *testing.T) {
	r, notes, old, _ := notesRig(t, "NOTES")
	plain, err := r.st.CreateFileSet(store.FileSet{Name: "Plain", Path: old.Path, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.BackupFileSet(t.Context(), plain.ID); err != nil {
		t.Fatal(err)
	}
	snap := r.lastRun(t, plain.ID, "backup").SnapshotID
	r.newComputer(t, r.filesRepo())
	installs(t, programs.Untried("app:notes", "Notes", notes))
	set := r.recover(t, "Plain")
	res := r.check(t, RestoreCheckRequest{Kind: checkFileSet, Name: set.ID, SnapshotID: snap, Source: "offsite", TargetPath: belowSlash(notes)})
	if set.Program.ID != "" || res.Plan == nil || res.Plan.SetAside != "" {
		t.Errorf("program = %+v, check = %+v, want nothing moved", set.Program, res)
	}
}

func TestAProgramFromAnOldFolderSetsItsFolderAside(t *testing.T) {
	r, _, _, snap := notesRig(t, "NOTES")
	r.newComputer(t, "elsewhere")
	here := filepath.Join(r.root, "local", "Notes")
	writeProfile(t, here, map[string]string{"newer.db": "x"})
	installs(t, programs.Untried("app:notes", "Notes", here))
	session, err := r.svc.openOwnRepoSession(filepath.Join(r.root, "backups", "files"), "", restic.Mode{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.svc.CloseForeign(session) })

	res := r.check(t, RestoreCheckRequest{Kind: checkForeign, Session: session, Domain: "files", Name: "Notes", SnapshotID: snap, TargetPath: belowSlash(here)})
	if res.Plan == nil || res.Plan.SetAside != here+programAsideSuffix {
		t.Errorf("check = %+v, want %s set aside", res, here)
	}
	r.svc.SetPlatform(platform.Generic{})
	if res = r.check(t, RestoreCheckRequest{Kind: checkForeign, Session: session, Domain: "files", Name: "Notes", SnapshotID: snap, TargetPath: belowSlash(here)}); !res.Ready || res.Plan.SetAside != "" {
		t.Errorf("a server checks it with %+v", res)
	}
	if sets, err := r.st.ListFileSets(); err != nil || len(sets) != 0 {
		t.Errorf("the check left %v (%v)", sets, err)
	}
}

func TestAProgramTagHoldsAnyID(t *testing.T) {
	for _, id := range []string{"list:notes", "app:Foo, Inc. 2:5%", "flatpak:org.example.Notes"} {
		tags := programTags(store.SetProgram{ID: id})
		if len(tags) != 1 || tagValueError(tags[0]) != nil || taggedProgram(append([]string{"fileset:N"}, tags...)) != id {
			t.Errorf("%q is tagged %q and read back as %q", id, tags, taggedProgram(tags))
		}
	}
}
