package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

const (
	copyOfDay1      = "bombvault-auto-20260301-120000.json"
	copyOfDay2      = "bombvault-auto-20260302-030000.json"
	copyOfDay3      = "bombvault-auto-20260303-030000.json"
	laterCopyOfDay3 = "bombvault-auto-20260303-040000.json"
)

func march(day, hour, minute int) time.Time {
	return time.Date(2026, 3, day, hour, minute, 0, 0, time.UTC)
}

func planCopies(t *testing.T, st *store.Repo, change func(*store.CopyPlan)) {
	t.Helper()
	if _, err := st.MutateSettings(func(s *store.Settings) error {
		change(&s.Copies)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func nameInstance(t *testing.T, st *store.Repo, name string) {
	t.Helper()
	if _, err := st.MutateSettings(func(s *store.Settings) error {
		s.InstanceName = name
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func wantFiles(t *testing.T, dir string, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	if !slices.Equal(got, want) {
		t.Fatalf("the folder holds %v, want %v", got, want)
	}
}

func copiesState(t *testing.T, h *Handler) map[string]any {
	t.Helper()
	w := httptest.NewRecorder()
	h.handleSettingsCopies(w, httptest.NewRequest(http.MethodGet, "/api/settings/copies", nil))
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestACopyIsWrittenWhenItIsDue(t *testing.T) {
	h, st := newPortableHandler(t, appKeyA)
	dir := h.defaultCopiesFolder()

	h.copySettingsIfDue(march(1, 12, 0))
	wantFiles(t, dir, copyOfDay1)
	info, err := os.Stat(filepath.Join(dir, copyOfDay1))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("the copy has mode %v", info.Mode())
	}

	nameInstance(t, st, "attic")
	h.copySettingsIfDue(march(2, 2, 59))
	wantFiles(t, dir, copyOfDay1)
	h.copySettingsIfDue(march(2, 3, 0))
	wantFiles(t, dir, copyOfDay1, copyOfDay2)
}

func TestTheTimeOfACopyIsTheServersOwn(t *testing.T) {
	h, st := newPortableHandler(t, appKeyA)
	east := time.FixedZone("east", 2*60*60)
	h.copySettingsIfDue(march(1, 12, 0).In(east))
	nameInstance(t, st, "attic")
	h.copySettingsIfDue(march(2, 0, 59).In(east))
	wantFiles(t, h.defaultCopiesFolder(), copyOfDay1)
	h.copySettingsIfDue(march(2, 1, 0).In(east))
	wantFiles(t, h.defaultCopiesFolder(), copyOfDay1, "bombvault-auto-20260302-010000.json")
}

func TestAnUnchangedSetupWritesNothing(t *testing.T) {
	h, st := newPortableHandler(t, appKeyA)
	planCopies(t, st, func(p *store.CopyPlan) { p.EveryDays = 2 })
	dir := h.defaultCopiesFolder()
	h.copySettingsIfDue(march(1, 12, 0))
	h.copySettingsIfDue(march(3, 3, 0))
	wantFiles(t, dir, copyOfDay1)

	nameInstance(t, st, "attic")
	h.copySettingsIfDue(march(4, 3, 0))
	wantFiles(t, dir, copyOfDay1)
	h.copySettingsIfDue(march(5, 3, 0))
	wantFiles(t, dir, copyOfDay1, "bombvault-auto-20260305-030000.json")
}

func TestASwitchedOffPlanWritesNothing(t *testing.T) {
	h, st := newPortableHandler(t, appKeyA)
	planCopies(t, st, func(p *store.CopyPlan) { p.On = false })
	h.copySettingsIfDue(march(1, 12, 0))
	wantFiles(t, h.defaultCopiesFolder())
}

func TestOnlyOwnCopiesMakeRoom(t *testing.T) {
	h, st := newPortableHandler(t, appKeyA)
	planCopies(t, st, func(p *store.CopyPlan) { p.Keep = 2 })
	dir := h.defaultCopiesFolder()
	foreign, byHand := "bombvault-auto-20200101-030000.json", "bombvault-settings-2020-01-01.json"
	writeFile(t, filepath.Join(dir, foreign), "{}")
	writeFile(t, filepath.Join(dir, byHand), "{}")
	for i, now := range []time.Time{march(1, 12, 0), march(2, 3, 0), march(3, 3, 0)} {
		nameInstance(t, st, strings.Repeat("x", i+1))
		h.copySettingsIfDue(now)
	}
	wantFiles(t, dir, foreign, copyOfDay2, copyOfDay3, byHand)
}

func TestACopyLeavesAFileOfItsNameAlone(t *testing.T) {
	h, _ := newPortableHandler(t, appKeyA)
	dir := h.defaultCopiesFolder()
	writeFile(t, filepath.Join(dir, copyOfDay1), "another install")
	h.copySettingsIfDue(march(1, 12, 0))
	wantFiles(t, dir, copyOfDay1, "bombvault-auto-20260301-120001.json")
	if got := readFile(t, filepath.Join(dir, copyOfDay1)); string(got) != "another install" {
		t.Errorf("the file reads %q", got)
	}
}

func TestAFailedCopyIsTriedAgainAfterAnHour(t *testing.T) {
	h, st := newPortableHandler(t, appKeyA)
	dir := h.defaultCopiesFolder()
	writeFile(t, dir, "")
	h.copySettingsIfDue(march(3, 3, 0))
	if got := copiesState(t, h); got["failed"] == nil {
		t.Fatalf("the card hears of no failure: %v", got)
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	h.copySettingsIfDue(march(3, 3, 59))
	wantFiles(t, dir)
	h.copySettingsIfDue(march(3, 4, 0))
	wantFiles(t, dir, laterCopyOfDay3)
	if got := copiesState(t, h); got["failed"] != nil {
		t.Fatalf("the failure outlives a good copy: %v", got)
	}

	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "")
	h.copySettingsIfDue(march(4, 3, 0))
	planCopies(t, st, func(p *store.CopyPlan) { p.Folder = "elsewhere" })
	if got := copiesState(t, h); got["failed"] != nil {
		t.Fatalf("the failure outlives the folder it is about: %v", got)
	}
}

func TestTheCardHearsOfTheCopies(t *testing.T) {
	h, st := newPortableHandler(t, appKeyA)
	if got := copiesState(t, h); got["ok"] != true || got["folder"] != h.defaultCopiesFolder() || len(got["files"].([]any)) != 0 {
		t.Fatalf("before the first copy: %v", got)
	}
	h.copySettingsIfDue(march(1, 12, 0))
	nameInstance(t, st, "attic")
	h.copySettingsIfDue(march(2, 3, 0))
	files := copiesState(t, h)["files"].([]any)
	if len(files) != 2 {
		t.Fatalf("files = %v", files)
	}
	if newest := files[0].(map[string]any); newest["name"] != copyOfDay2 || newest["made"] != "2026-03-02T03:00:00Z" {
		t.Errorf("the newest copy reads %v", newest)
	}

	if err := os.Remove(filepath.Join(h.defaultCopiesFolder(), copyOfDay2)); err != nil {
		t.Fatal(err)
	}
	if files := copiesState(t, h)["files"].([]any); len(files) != 1 {
		t.Errorf("a deleted copy is still listed: %v", files)
	}
}

func TestWithoutAPasswordACopyIsOpenAndCarriesNoCredentials(t *testing.T) {
	h, st := newPortableHandler(t, appKeyA)
	seedSource(t, h, st)
	h.copySettingsIfDue(march(1, 12, 0))
	exp := exported(t, readFile(t, filepath.Join(h.defaultCopiesFolder(), copyOfDay1)))
	if exp.Credentials != nil || exp.BackupKey != "" {
		t.Error("an open copy carries secrets")
	}
	if exp.Settings.ContainersSchedule != "daily 02:00" {
		t.Errorf("the copy lacks the settings: %+v", exp.Settings)
	}
}

func TestThePasswordOfTheSignInLocksACopy(t *testing.T) {
	in := newInstance(t, "attic", appKeyA)
	dir := in.h.defaultCopiesFolder()
	opened := func(body []byte, password string) settingsExport {
		t.Helper()
		if !settingsLocked(body) {
			t.Fatalf("the copy is open: %.60s", body)
		}
		plain, err := unlockSettings(body, password)
		if err != nil {
			t.Fatal(err)
		}
		return exported(t, plain)
	}

	in.h.copySettingsIfDue(march(1, 12, 0))
	automatic, byHand := opened(readFile(t, filepath.Join(dir, copyOfDay1)), testPassword), opened(exportOf(t, in), testPassword)
	if automatic.Credentials == nil {
		t.Error("the credentials stayed out")
	}
	automatic.ExportedAt = byHand.ExportedAt
	got, err := json.Marshal(automatic)
	if err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(byHand)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("the copy differs from an export by hand:\n%s\n%s", got, want)
	}

	setExportCredentials(t, in.st, false)
	in.h.copySettingsIfDue(march(2, 3, 0))
	if opened(readFile(t, filepath.Join(dir, copyOfDay2)), testPassword).Credentials != nil {
		t.Error("the credentials went along uninvited")
	}

	lockWithPassword(t, in.svc, "another password")
	in.h.copySettingsIfDue(march(3, 3, 0))
	opened(readFile(t, filepath.Join(dir, copyOfDay3)), "another password")
}

func TestTheCopyPlanIsSavedAndChecked(t *testing.T) {
	f := newPlacementFixture(t)
	plan := func() store.CopyPlan {
		t.Helper()
		s, err := f.st.GetSettings()
		if err != nil {
			t.Fatal(err)
		}
		return s.Copies
	}
	stored, err := f.st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	want := store.CopyPlan{EveryDays: 3, At: "21:30", Keep: 12, Folder: "copies/settings"}
	stored.Copies = want
	if res := f.do("PUT", "/api/settings", toView(stored)); res["ok"] != true {
		t.Fatalf("PUT: %v", res["error"])
	}
	if got := plan(); got != want {
		t.Fatalf("stored %+v, want %+v", got, want)
	}
	if _, err := os.Stat(filepath.Join(f.root, "copies")); !os.IsNotExist(err) {
		t.Errorf("the check of the folder left it behind: %v", err)
	}

	bare := toView(stored)
	bare.CopiesOn, bare.CopiesEveryDays, bare.CopiesAt, bare.CopiesKeep, bare.CopiesFolder = nil, nil, nil, nil, nil
	if res := f.do("PUT", "/api/settings", bare); res["ok"] != true {
		t.Fatalf("PUT without the plan: %v", res["error"])
	}
	if got := plan(); got != want {
		t.Errorf("a body without the plan changed it to %+v", got)
	}

	writeFile(t, filepath.Join(f.root, "taken"), "")
	for name, change := range map[string]func(*store.CopyPlan){
		"no days":               func(p *store.CopyPlan) { p.EveryDays = 0 },
		"no copies":             func(p *store.CopyPlan) { p.Keep = 0 },
		"no time":               func(p *store.CopyPlan) { p.At = "" },
		"an hour past midnight": func(p *store.CopyPlan) { p.At = "24:00" },
		"a folder outside":      func(p *store.CopyPlan) { p.Folder = "../etc" },
		"a remote":              func(p *store.CopyPlan) { p.Folder = "s3:bucket" },
		"a folder in a file":    func(p *store.CopyPlan) { p.Folder = "taken/copies" },
	} {
		t.Run(name, func(t *testing.T) {
			s := stored
			change(&s.Copies)
			if res := f.do("PUT", "/api/settings", toView(s)); res["ok"] == true {
				t.Error("it was taken")
			}
			if got := plan(); got != want {
				t.Errorf("it changed the plan to %+v", got)
			}
		})
	}
}

func TestAnImportBringsTheCopyPlan(t *testing.T) {
	src, srcStore := newPortableHandler(t, appKeyA)
	seedSource(t, src, srcStore)
	want := store.CopyPlan{EveryDays: 5, At: "04:20", Keep: 9, Folder: "user/copies"}
	planCopies(t, srcStore, func(p *store.CopyPlan) { *p = want })
	file, exp := doExport(t, src, "")

	dst, dstStore := newPortableHandler(t, appKeyB)
	if env := doImport(t, dst, file, "?apply=true"); env["ok"] != true {
		t.Fatalf("import: %v", env)
	}
	s, err := dstStore.GetSettings()
	if err != nil || s.Copies != want {
		t.Fatalf("imported %+v (%v), want %+v", s.Copies, err, want)
	}

	none := 0
	exp.Settings.CopiesKeep = &none
	if err := validateExport(exp, "/host/user", "/mnt/user"); err == nil {
		t.Error("a file that keeps no copies is taken")
	}
}
