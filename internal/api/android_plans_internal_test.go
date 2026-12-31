package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

func (f *resticFixture) plan(fields map[string]any) map[string]any {
	f.t.Helper()
	res := f.do(http.MethodPost, "/api/android/templates", fields)
	if res["ok"] != true {
		f.t.Fatalf("plan: %v", res)
	}
	return res["template"].(map[string]any)
}

func (f *resticFixture) deviceState(st androidapps.DeviceState) {
	f.t.Helper()
	body, err := json.Marshal(st)
	if err == nil {
		err = os.MkdirAll(filepath.Join(f.svc.cfg.DataDir, "android"), 0o750)
	}
	if err == nil {
		err = os.WriteFile(androidapps.ConditionsPath(f.svc.cfg.DataDir), body, 0o600)
	}
	if err != nil {
		f.t.Fatal(err)
	}
}

func TestSavingAPlanAgainKeepsItsLastRun(t *testing.T) {
	f := rootedPhone(t)
	f.write("org.notes", map[string]string{"apk/base.apk": "v1"})
	f.install(f.phoneApp("org.notes", "Notes", "1", 1))
	fields := map[string]any{"name": "Nightly", "select": map[string]any{"user": true}, "parts": []string{"apk"}, "cadence": "hours 6"}
	p := f.plan(fields)
	path := "/api/android/templates/" + p["id"].(string)
	f.do(http.MethodPost, path+"/run", nil)
	f.runEnd()

	fields["conditions"] = map[string]any{"charging": true}
	saved := f.do(http.MethodPut, path, fields)["template"].(map[string]any)
	if last, _ := saved["lastRunAt"].(float64); last == 0 || saved["scheduledAt"] != p["scheduledAt"] {
		t.Errorf("before %v, after %v", p, saved)
	}
	f.svc.androidScheduleTick(time.Now())
	if runs := f.history(); len(runs) != 1 {
		t.Errorf("saving the plan started it: %v", runs)
	}
}

func TestAPlanBacksUpFoldersOnceItsConditionsHold(t *testing.T) {
	f := rootedPhone(t)
	f.write("photos", map[string]string{"one.jpg": "1"})
	f.fileSet("photos")
	off := f.fileSet("music")
	off.Enabled = false
	if err := f.st.UpdateFileSet(off); err != nil {
		t.Fatal(err)
	}
	f.plan(map[string]any{"name": "Folders", "folders": true, "cadence": "hours 1", "conditions": map[string]any{"charging": true}})

	later := time.Now().Add(2 * time.Hour)
	f.svc.androidScheduleTick(later)
	if runs := f.history(); len(runs) != 0 {
		t.Fatalf("ran without knowing that the phone charges: %v", runs)
	}
	f.deviceState(androidapps.DeviceState{Charging: true, At: later.UnixMilli()})
	f.svc.androidScheduleTick(later)
	f.runEnd()
	runs := f.history()
	if len(runs) != 1 || runs[0]["plan"] != "Folders" || runs[0]["folders"] != float64(1) || runs[0]["failed"] != float64(0) {
		t.Fatalf("got %v", runs)
	}
}

// phoneWithRemovedApps has backups of an app that is there, of one that was
// removed and of one an old phone left.
func phoneWithRemovedApps(t *testing.T) (f *resticFixture, stay []string) {
	t.Helper()
	f = newPhoneFixture(t)
	f.fileSet("photos")
	stay = append(stay, f.appBackup("org.notes").ID, f.setBackup("photos").ID, f.backup("files", "photos", "container:web").ID)
	guarded := f.appBackup("org.gone")
	f.appBackup("org.gone")
	f.appBackup("org.gone")
	f.appBackup("org.lost")

	f.write("org.moved", map[string]string{"data.bin": "moved"})
	moved := f.backup("files", "org.moved", androidapps.Tags("org.moved", androidapps.PartData)...)
	if err := f.st.RecordAndroidAppBackup(store.AndroidAppBackup{Package: "org.moved", Part: "data", SnapshotID: moved.ID, At: snapshotUnix(moved), Imported: true}); err != nil {
		t.Fatal(err)
	}
	stay = append(stay, moved.ID)

	versions, err := f.st.AndroidAppVersions("org.gone")
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(versions, func(v store.AndroidAppVersion) bool { return v.SnapshotID == guarded.ID })
	on := true
	if err := f.svc.setAndroidVersion(context.Background(), versions[i].ID, nil, &on); err != nil {
		t.Fatal(err)
	}
	v, err := f.st.AndroidAppVersion(versions[i].ID)
	if err != nil {
		t.Fatal(err)
	}
	f.install(f.phoneApp("org.notes", "Notes", "1", 1))
	return f, append(stay, v.SnapshotID)
}

func (f *resticFixture) leftAre(want []string) {
	f.t.Helper()
	left := f.snapshotIDs()
	slices.Sort(left)
	slices.Sort(want)
	if !slices.Equal(left, want) {
		f.t.Errorf("left in the repository: %v, want %v", left, want)
	}
}

func TestACleanUpPlanDeletesOnlyTheBackupsOfRemovedApps(t *testing.T) {
	f, stay := phoneWithRemovedApps(t)
	f.plan(map[string]any{"name": "Tidy", "task": "cleanup", "cadence": "hours 1"})
	f.svc.androidScheduleTick(time.Now().Add(2 * time.Hour))
	if st := f.cleanupEnd(); st["error"] != "" || st["deleted"] != float64(3) {
		t.Fatalf("the clean-up ended with %v", st)
	}
	f.leftAre(stay)
	repo, mode := f.repoOf("files")
	if err := f.svc.engine.CheckData(context.Background(), repo, restic.Sample{Percent: 100}, mode); err != nil {
		t.Errorf("the repository after the clean-up: %v", err)
	}
	runs := f.history()
	if len(runs) != 1 || runs[0]["kind"] != "cleanup" || runs[0]["plan"] != "Tidy" || runs[0]["status"] != "success" || runs[0]["apps"] != float64(2) || runs[0]["bytes"].(float64) < 900_000 {
		t.Errorf("the history says %v", runs)
	}
	f.svc.androidScheduleTick(time.Now().Add(4 * time.Hour))
	if again := f.history(); len(again) != 1 {
		t.Errorf("a plan with nothing to delete left a run: %v", again)
	}
}

func TestACleanUpPlanWithAnAgeSparesYoungerBackups(t *testing.T) {
	f, _ := phoneWithRemovedApps(t)
	before := f.snapshotIDs()
	f.plan(map[string]any{"name": "Tidy", "task": "cleanup", "olderThanDays": 30, "cadence": "hours 1"})
	f.svc.androidScheduleTick(time.Now().Add(2 * time.Hour))
	f.leftAre(before)
}

func TestWithoutAListOfAppsNothingCountsAsRemoved(t *testing.T) {
	f, _ := phoneWithRemovedApps(t)
	before := f.snapshotIDs()
	f.install()
	p := f.plan(map[string]any{"name": "Tidy", "task": "cleanup", "cadence": "hours 1"})
	if res := f.do(http.MethodPost, "/api/android/templates/"+p["id"].(string)+"/run", nil); res["ok"] != false {
		t.Errorf("the plan ran: %v", res)
	}
	if res := f.do(http.MethodPost, "/api/android/cleanup", map[string]any{"packages": []string{"org.gone"}}); res["ok"] != false {
		t.Errorf("the clean-up ran: %v", res)
	}
	f.leftAre(before)
}

func TestTheBackupsOfChosenRemovedAppsGo(t *testing.T) {
	f, stay := phoneWithRemovedApps(t)
	list := f.do(http.MethodGet, "/api/android/removed?repo=", nil)["apps"].([]any)
	got := map[string]map[string]any{}
	for _, a := range list {
		got[a.(map[string]any)["package"].(string)] = a.(map[string]any)
	}
	if len(got) != 2 || len(got["org.gone"]["ids"].([]any)) != 2 || len(got["org.lost"]["ids"].([]any)) != 1 || got["org.lost"]["bytes"].(float64) < 300_000 {
		t.Fatalf("listed %v", list)
	}
	before := f.snapshotIDs()
	for _, packages := range [][]string{{"org.lost", "org.notes"}, {"org.moved"}, {"org.unknown"}, {""}} {
		res := f.do(http.MethodPost, "/api/android/cleanup", map[string]any{"packages": packages})
		if res["ok"] != false || res["code"] != codeCleanupUnknown {
			t.Errorf("%v: %v", packages, res)
		}
	}
	f.leftAre(before)

	if res := f.do(http.MethodPost, "/api/android/cleanup", map[string]any{"packages": []string{"org.gone", "org.lost"}}); res["deleting"] != float64(3) {
		t.Fatalf("got %v", res)
	}
	if st := f.cleanupEnd(); st["error"] != "" {
		t.Fatalf("the clean-up ended with %v", st)
	}
	f.leftAre(stay)
}

func TestTheAgeOfACleanUpPlanDecides(t *testing.T) {
	list := []phoneBackup{
		{ID: "old", Package: "org.gone", At: 100, Newest: true},
		{ID: "guarded", Package: "org.gone", At: 100, Protected: true},
		{ID: "young", Package: "org.gone", At: 200},
		{ID: "there", Package: "org.notes", At: 100},
		{ID: "folder", Set: "photos", At: 100},
	}
	got := removedBackups(list, map[string]removedApp{"org.gone": {}}, 200)
	if len(got) != 1 || got[0].ID != "old" {
		t.Errorf("got %+v", got)
	}
}
