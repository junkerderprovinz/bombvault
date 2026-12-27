package desktop

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

const flatpakID = "io.github.junkerderprovinz.bombvault"

// answers opens an instance and returns a func that asks its interface for a
// path.
func answers(t *testing.T) func(path string) (int, map[string]any) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	in, err := Open(tempPaths(t), Tools{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Close(true) })
	return func(path string) (int, map[string]any) {
		w := httptest.NewRecorder()
		in.Pages.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		var body map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		return w.Code, body
	}
}

func TestAFlatpakOffersNothingThatNeedsDisksOrRoot(t *testing.T) {
	t.Setenv("FLATPAK_ID", flatpakID)
	ask := answers(t)

	if _, settings := ask("/api/settings"); settings["sandboxed"] != true {
		t.Errorf("sandboxed = %v, want true", settings["sandboxed"])
	}
	if _, imager := ask("/api/disks/imager"); imager["state"] != "unsupported" {
		t.Errorf("disk images are %v, want unsupported", imager["state"])
	}
	if _, mounts := ask("/api/disks/mounts"); mounts["supported"] != false {
		t.Errorf("mounting images is supported = %v, want false", mounts["supported"])
	}
	if _, vault := ask("/api/desktop/vault"); vault["state"] != "unsupported" {
		t.Errorf("the protected folder is %v, want unsupported", vault["state"])
	}
	if code, _ := ask("/api/disks/rescue-media"); code != http.StatusNotFound {
		t.Errorf("the rescue stick answers %d, want 404", code)
	}
}

func TestOutsideAFlatpakTheRescueStickIsOnOffer(t *testing.T) {
	t.Setenv("FLATPAK_ID", "")
	ask := answers(t)
	if _, settings := ask("/api/settings"); settings["sandboxed"] != false {
		t.Errorf("sandboxed = %v, want false", settings["sandboxed"])
	}
	if code, _ := ask("/api/disks/rescue-media"); code != http.StatusOK {
		t.Errorf("the rescue stick answers %d, want 200", code)
	}
}
