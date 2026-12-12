package api

import (
	"net/http"
	"testing"
)

// A run that made no image leaves the set's last image where the last good
// run put it, so the set page does not name a failed run as its last image.
func TestAFailedImageRunIsNoLastImage(t *testing.T) {
	f := newDiskFixture(t)
	id := f.createSet()
	run, err := f.svc.store.StartRun(id, diskRunKind)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.store.FinishRun(run, runFailed, "", 0, "restic repository is not absolute"); err != nil {
		t.Fatal(err)
	}
	set := f.do(http.MethodGet, "/api/disks/sets", nil)["sets"].([]any)[0].(map[string]any)
	if set["lastImage"] != float64(0) || set["lastOk"] != false {
		t.Errorf("after a failed first run: lastImage = %v, lastOk = %v, want 0 and false", set["lastImage"], set["lastOk"])
	}
}

// The run history names the disk set an image run was for.
func TestAnImageRunIsListedUnderItsSetsName(t *testing.T) {
	f := newDiskFixture(t)
	id := f.createSet()
	run, err := f.svc.store.StartRun(id, diskRunKind)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.store.FinishRun(run, runFailed, "", 0, "no room"); err != nil {
		t.Fatal(err)
	}
	for _, r := range f.do(http.MethodGet, "/api/runs", nil)["runs"].([]any) {
		if row := r.(map[string]any); row["id"] == run && row["target"] != "system" {
			t.Errorf("target = %q, want the set's name", row["target"])
		}
	}
}
