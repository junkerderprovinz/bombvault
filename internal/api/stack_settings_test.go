package api_test

import (
	"net/http"
	"testing"
)

func TestTheStackSwitchesAreSavedAndKeptByABodyThatDoesNotNameThem(t *testing.T) {
	h, _ := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
	want := func(on bool) {
		t.Helper()
		_, m := doJSON(t, h, http.MethodGet, "/api/settings", "")
		settings, _ := m["settings"].(map[string]any)
		if settings["stacksTogether"] != on || settings["includeNewContainers"] != on {
			t.Fatalf("stacksTogether = %v, includeNewContainers = %v, want %v", settings["stacksTogether"], settings["includeNewContainers"], on)
		}
	}
	want(false)
	for _, body := range []string{
		`{"containersPath": "backups/c", "containersSchedule": "off", "vmsSchedule": "off", "flashSchedule": "off", "stacksTogether": true, "includeNewContainers": true}`,
		`{"containersPath": "backups/c", "containersSchedule": "off", "vmsSchedule": "off", "flashSchedule": "off"}`,
	} {
		if w, env := doJSON(t, h, http.MethodPut, "/api/settings", body); w.Code != http.StatusOK || env["ok"] != true {
			t.Fatalf("put status = %d body = %v", w.Code, env)
		}
		want(true)
	}
}
