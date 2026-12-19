package api_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/platform"
)

func TestAPhoneReportsTheFolderSectionOnly(t *testing.T) {
	h, _, _ := desktopRouter(t, platform.Android{})
	w, m := doJSON(t, h, http.MethodGet, "/api/status", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	if got := anyStrings(m["sections"]); !slices.Equal(got, []string{"files"}) {
		t.Errorf("sections = %v, want [files]", got)
	}
}

func TestAPhoneAnswersContainersVMsFlashAndDisksAsNotOffered(t *testing.T) {
	h, _, _ := desktopRouter(t, platform.Android{})
	for _, route := range []string{
		"GET /api/containers",
		"GET /api/vms",
		"POST /api/flash/backup",
		"GET /api/zfs",
		"GET /api/disks",
		"GET /api/disks/sets",
		"POST /api/config/backup",
		"PUT /api/storage/sections/vms/local",
	} {
		method, path, _ := strings.Cut(route, " ")
		w, m := doJSON(t, h, method, path, "")
		if w.Code != http.StatusNotFound || m["code"] != "section-not-offered" {
			t.Errorf("%s = %d %s, want 404 section-not-offered", route, w.Code, w.Body)
		}
	}
}

func TestAPhoneServesFoldersAndStorage(t *testing.T) {
	h, _, _ := desktopRouter(t, platform.Android{})
	for _, route := range []string{"GET /api/files", "GET /api/settings", "GET /api/storage/locations"} {
		method, path, _ := strings.Cut(route, " ")
		if w, m := doJSON(t, h, method, path, ""); m["code"] == "section-not-offered" {
			t.Errorf("%s = %d %s, want it served", route, w.Code, w.Body)
		}
	}
}

func TestAPhoneReportsItsPlatform(t *testing.T) {
	h, _, _ := desktopRouter(t, platform.Android{})
	if _, m := doJSON(t, h, http.MethodGet, "/api/settings", ""); m["platform"] != "android" {
		t.Errorf("platform = %v", m["platform"])
	}
}
