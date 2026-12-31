package api

import (
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// backedUpPhone is a phone with one backup of an app and a folder in one run.
func backedUpPhone(t *testing.T) (f *resticFixture, run string, version float64, set, snapshot string) {
	t.Helper()
	f = rootedPhone(t)
	f.write("org.notes", map[string]string{"apk/base.apk": "v1", "data/a": "a"})
	f.write("photos", map[string]string{"one.jpg": "1"})
	f.install(f.phoneApp("org.notes", "Notes", "1.0", 1))
	set = f.fileSet("photos").ID
	body := map[string]any{"packages": []string{"org.notes"}, "parts": []string{"data"}, "folders": []string{set}}
	if res := f.do(http.MethodPost, "/api/android/apps/backup", body); res["ok"] != true {
		t.Fatalf("backup: %v", res)
	}
	f.runEnd()
	v := f.do(http.MethodGet, "/api/android/versions", nil)["versions"].([]any)[0].(map[string]any)
	return f, f.history()[0]["id"].(string), v["id"].(float64), set, f.folderSnapshot(set)["id"].(string)
}

func (f *resticFixture) folderSnapshot(set string) map[string]any {
	f.t.Helper()
	return f.do(http.MethodGet, "/api/files/sets/"+set+"/snapshots", nil)["snapshots"].([]any)[0].(map[string]any)
}

func TestABackupIsProtectedWithItsAppsAndFoldersAndKeepsItsNote(t *testing.T) {
	f, run, version, set, snapshot := backedUpPhone(t)
	patch := map[string]any{
		"run": run, "versions": []float64{version}, "folders": []map[string]string{{"set": set, "snapshot": snapshot}},
		"note": " before the trip ", "protected": true,
	}
	if res := f.do(http.MethodPatch, "/api/android/backup", patch); res["ok"] != true {
		t.Fatalf("patch: %v", res)
	}
	v := f.do(http.MethodGet, "/api/android/versions", nil)["versions"].([]any)[0].(map[string]any)
	if v["protected"] != true || !slices.Contains(f.snapshotIDs(), v["snapshot"].(string)) {
		t.Fatalf("the app's backup is protected and still found: %v", v)
	}
	if tags := f.folderSnapshot(set)["tags"].([]any); !slices.Contains(tags, any(restic.ProtectedTag)) {
		t.Fatalf("the folder's backup is protected: %v", tags)
	}
	if note := f.history()[0]["note"]; note != "before the trip" {
		t.Fatalf("note %q", note)
	}

	patch["folders"] = []map[string]string{{"set": set, "snapshot": f.folderSnapshot(set)["id"].(string)}}
	patch["protected"] = false
	delete(patch, "note")
	if res := f.do(http.MethodPatch, "/api/android/backup", patch); res["ok"] != true {
		t.Fatalf("patch: %v", res)
	}
	v = f.do(http.MethodGet, "/api/android/versions", nil)["versions"].([]any)[0].(map[string]any)
	if v["protected"] != false || f.history()[0]["note"] != "before the trip" {
		t.Fatalf("only the protection goes: %v, %v", v, f.history()[0])
	}
}

func TestANoteOfABackupHasALimit(t *testing.T) {
	f, run, _, _, _ := backedUpPhone(t)
	long := slices.Repeat([]rune{'x'}, maxAndroidNoteLen+1)
	if res := f.do(http.MethodPatch, "/api/android/backup", map[string]any{"run": run, "note": string(long)}); res["ok"] != false {
		t.Fatalf("a note without end was taken: %v", res)
	}
}

func TestAProtectedFolderBackupOutlivesTheKeepRule(t *testing.T) {
	f, _, _, set, snapshot := backedUpPhone(t)
	patch := map[string]any{"folders": []map[string]string{{"set": set, "snapshot": snapshot}}, "protected": true}
	if res := f.do(http.MethodPatch, "/api/android/backup", patch); res["ok"] != true {
		t.Fatalf("patch: %v", res)
	}
	settings, err := f.st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.RetentionKeepLast = 1
	if err := f.st.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{"2", "3"} {
		f.write("photos", map[string]string{"one.jpg": body})
		if res := f.do(http.MethodPost, "/api/android/apps/backup", map[string]any{"folders": []string{set}}); res["ok"] != true {
			t.Fatalf("backup: %v", res)
		}
		f.runEnd()
	}
	list := f.do(http.MethodGet, "/api/files/sets/"+set+"/snapshots", nil)["snapshots"].([]any)
	if len(list) != 2 {
		t.Fatalf("the newest and the protected one stay: %v", list)
	}
}

func TestTheNumberOfBackupsToKeepIsChosenPerRun(t *testing.T) {
	f := rootedPhone(t)
	f.write("org.notes", map[string]string{"apk/base.apk": "v1", "data/a": "a"})
	f.install(f.phoneApp("org.notes", "Notes", "1.0", 1))
	body := map[string]any{"packages": []string{"org.notes"}, "parts": []string{"data"}, "keep": 1}
	for range 2 {
		if res := f.do(http.MethodPost, "/api/android/apps/backup", body); res["ok"] != true {
			t.Fatalf("backup: %v", res)
		}
		f.runEnd()
	}
	if vs := f.do(http.MethodGet, "/api/android/versions", nil)["versions"].([]any); len(vs) != 1 {
		t.Fatalf("one backup stays, got %v", vs)
	}
	body["keep"] = 400
	if res := f.do(http.MethodPost, "/api/android/apps/backup", body); res["ok"] != false {
		t.Fatalf("a keep out of range was taken: %v", res)
	}
}

func TestManyRunsInADayLeaveTheBackupsOfTheDaysBefore(t *testing.T) {
	start := time.Date(2026, 3, 1, 0, 30, 0, 0, time.UTC)
	var snaps []restic.Snapshot
	for h := range 5 * 24 {
		at := start.Add(time.Duration(h) * time.Hour)
		snaps = append(snaps, restic.Snapshot{ID: at.Format("02 15h"), Time: at.Format(time.RFC3339Nano)})
	}
	removed, ok := androidKeepPolicy(3).Forgets(snaps)
	if !ok {
		t.Fatal("the policy could not be worked out")
	}
	var left []string
	for _, sn := range snaps {
		if !removed[sn.ID] {
			left = append(left, sn.ID)
		}
	}
	if want := []string{"03 23h", "04 23h", "05 21h", "05 22h", "05 23h"}; !slices.Equal(left, want) {
		t.Fatalf("left = %v, want %v", left, want)
	}
}

func TestAChosenNumberOfBackupsHoldsForFoldersToo(t *testing.T) {
	for name, tc := range map[string]struct{ keep, left int }{"chosen": {1, 1}, "not chosen": {0, 3}} {
		t.Run(name, func(t *testing.T) {
			f := rootedPhone(t)
			f.write("photos", map[string]string{"one.jpg": "0"})
			set := f.fileSet("photos").ID
			for _, body := range []string{"1", "2", "3"} {
				f.write("photos", map[string]string{"one.jpg": body})
				if res := f.do(http.MethodPost, "/api/android/apps/backup", map[string]any{"folders": []string{set}, "keep": tc.keep}); res["ok"] != true {
					t.Fatalf("backup: %v", res)
				}
				f.runEnd()
			}
			list := f.do(http.MethodGet, "/api/files/sets/"+set+"/snapshots", nil)["snapshots"].([]any)
			if len(list) != tc.left {
				t.Fatalf("%d backups are left, want %d", len(list), tc.left)
			}
		})
	}
}

func TestACheckReadsTheBackupsAndSaysWhetherTheyAreWhole(t *testing.T) {
	f, _, _, _, _ := backedUpPhone(t)
	end := f.checkEnd()
	if end["error"] != "" {
		t.Fatalf("a good place failed its check: %v", end)
	}
	f.damagePack()
	if end = f.checkEnd(); end["error"] == "" {
		t.Fatalf("a damaged place passed its check: %v", end)
	}
}

func (f *resticFixture) checkEnd() map[string]any {
	f.t.Helper()
	if res := f.do(http.MethodPost, "/api/android/check", map[string]any{"repo": ""}); res["ok"] != true {
		f.t.Fatalf("check: %v", res)
	}
	var state map[string]any
	phoneIsDone(f.t, func() bool {
		state = f.do(http.MethodGet, "/api/android/check", nil)["check"].(map[string]any)
		return state["running"] == false
	})
	return state
}

// flipFirstByte damages a file. A second call mends it.
func flipFirstByte(path string) error {
	body, err := os.ReadFile(path) //nolint:gosec // G304: a file of this test
	if err != nil {
		return err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return err
	}
	body[0] ^= 0xff
	return os.WriteFile(path, body, 0o600) //nolint:gosec // G703: a file of this test
}

// damagePack flips bytes in every pack of the place.
func (f *resticFixture) damagePack() {
	f.t.Helper()
	repo, _ := f.repoOf("files")
	err := filepath.WalkDir(filepath.Join(filepath.FromSlash(repo), "data"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		return flipFirstByte(path)
	})
	if err != nil {
		f.t.Fatal(err)
	}
}
