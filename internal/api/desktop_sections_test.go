package api_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/schedule"
	"github.com/junkerderprovinz/bombvault/internal/spike"
	"github.com/junkerderprovinz/bombvault/internal/store"
	"github.com/junkerderprovinz/bombvault/internal/virshcli"
)

// The folders an instance installed on a computer keeps its backups in and
// restores into, below its root.
const (
	desktopSectionRoot = "home/anna/.local/share/bombvault-desktop"
	desktopRestoreRoot = "home/anna/BombVault/Restored"
)

// desktopRouter is the router of an instance installed on a computer.
func desktopRouter(t *testing.T, p platform.Platform) (http.Handler, *store.Repo, *api.Service) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Config{
		AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir, HostSourceRoot: dir,
		SectionRoot: desktopSectionRoot, RestoreRoot: desktopRestoreRoot,
	}
	st := newMemStore(t)
	svc := api.NewService(cfg, st, dockercli.Absent{}, virshcli.Absent{}, &restic.Restic{})
	svc.SetPlatform(p)
	t.Cleanup(svc.WaitForSamples)
	h := api.NewHandler(cfg, st, dockercli.Absent{}, svc, schedule.New(nil, st.ListTargetsScheduleOrder), spike.DefaultProbes())
	return h.Router(), st, svc
}

func TestADesktopReportsTheFolderAndDiskSections(t *testing.T) {
	h, _, _ := desktopRouter(t, platform.Desktop{})
	w, m := doJSON(t, h, http.MethodGet, "/api/status", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	if got := m["sections"]; !slices.Equal(anyStrings(got), []string{"files", "disks"}) {
		t.Errorf("sections = %v, want [files disks]", got)
	}
	var domains []string
	for _, d := range m["domains"].([]any) {
		domains = append(domains, d.(map[string]any)["domain"].(string))
	}
	if !slices.Equal(domains, []string{"files"}) {
		t.Errorf("status domains = %v, want [files]", domains)
	}
}

func TestADesktopAnswersEveryOtherSectionAsNotOffered(t *testing.T) {
	h, _, _ := desktopRouter(t, platform.Desktop{})
	for _, route := range []string{
		"GET /api/containers",
		"GET /api/containers/plex/dbdumps",
		"GET /api/vms",
		"GET /api/vm/ssh",
		"POST /api/flash/backup",
		"GET /api/zfs",
		"GET /api/receiver/server",
		"GET /api/pull/sources",
		"GET /api/host-snapshots",
		"GET /api/stacks/web/dir",
		"POST /api/config/backup",
		"POST /api/prune/containers",
		"POST /api/repair/vms",
		"GET /api/retention/preview/vms",
		"GET /api/items/zfs/tank/timeline",
		"PUT /api/storage/sections/flash/local",
	} {
		method, path, _ := strings.Cut(route, " ")
		w, m := doJSON(t, h, method, path, "")
		if w.Code != http.StatusNotFound || m["code"] != "section-not-offered" {
			t.Errorf("%s = %d %s, want 404 section-not-offered", route, w.Code, w.Body)
		}
	}
}

func TestADesktopServesTheFolderAndDiskSections(t *testing.T) {
	h, _, _ := desktopRouter(t, platform.Desktop{})
	for _, route := range []string{
		"GET /api/files",
		"GET /api/disks",
		"GET /api/disks/sets",
		"GET /api/settings",
		"GET /api/retention/preview/files",
		"GET /api/storage/locations",
	} {
		method, path, _ := strings.Cut(route, " ")
		if w, m := doJSON(t, h, method, path, ""); m["code"] == "section-not-offered" {
			t.Errorf("%s = %d %s, want it served", route, w.Code, w.Body)
		}
	}
}

func TestAServerOffersEverySection(t *testing.T) {
	h, _, _ := desktopRouter(t, platform.Generic{})
	if w, m := doJSON(t, h, http.MethodGet, "/api/vms", ""); m["code"] == "section-not-offered" {
		t.Errorf("GET /api/vms on a server = %d %s", w.Code, w.Body)
	}
	_, m := doJSON(t, h, http.MethodGet, "/api/status", "")
	if got := anyStrings(m["sections"]); !slices.Contains(got, "containers") || !slices.Contains(got, "files") {
		t.Errorf("sections on a server = %v", got)
	}
}

func TestADesktopKeepsItsSectionsWhatever(t *testing.T) {
	h, st, svc := desktopRouter(t, platform.Desktop{})
	if err := svc.FitSections(); err != nil {
		t.Fatal(err)
	}
	s, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if !s.FilesEnabled || s.ContainersEnabled || s.VMsEnabled || s.FlashEnabled || s.ConfigEnabled || s.ZFSEnabled {
		t.Fatalf("after the start: files %v, containers %v, vms %v, flash %v, config %v, zfs %v",
			s.FilesEnabled, s.ContainersEnabled, s.VMsEnabled, s.FlashEnabled, s.ConfigEnabled, s.ZFSEnabled)
	}
	if want := desktopSectionRoot + "/files"; s.FilesPath != want {
		t.Errorf("files path = %q, want %q", s.FilesPath, want)
	}
	for domain, p := range map[string]string{"containers": s.ContainersPath, "vms": s.VMsPath, "flash": s.FlashPath, "config": s.ConfigPath, "zfs": s.ZFSPath} {
		if p != "" {
			t.Errorf("%s path = %q, want none on a computer", domain, p)
		}
	}
	if s.RestoreFolder != desktopRestoreRoot {
		t.Errorf("restore folder = %q, want %q", s.RestoreFolder, desktopRestoreRoot)
	}

	_, got := doJSON(t, h, http.MethodGet, "/api/settings", "")
	view := got["settings"].(map[string]any)
	view["containersEnabled"] = true
	view["filesEnabled"] = false
	view["filesPath"] = ""
	if w, m := doJSON(t, h, http.MethodPut, "/api/settings", jsonOf(t, view)); m["ok"] != true {
		t.Fatalf("save = %d %s", w.Code, w.Body)
	}
	s, err = st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if !s.FilesEnabled || s.ContainersEnabled {
		t.Errorf("after a save: files %v, containers %v, want folders alone", s.FilesEnabled, s.ContainersEnabled)
	}
	if want := desktopSectionRoot + "/files"; s.FilesPath != want {
		t.Errorf("after a save without a folder: files path = %q, want %q", s.FilesPath, want)
	}
}

func TestADesktopOffersItsOwnFolderForFoldersAlone(t *testing.T) {
	h, _, svc := desktopRouter(t, platform.Desktop{})
	if err := svc.FitSections(); err != nil {
		t.Fatal(err)
	}
	_, m := doJSON(t, h, http.MethodGet, "/api/storage/locations", "")
	locations, _ := m["locations"].([]any)
	if len(locations) != 1 {
		t.Fatalf("locations = %v, want the computer's own folder alone", m["locations"])
	}
	loc := locations[0].(map[string]any)
	if loc["where"] != desktopSectionRoot {
		t.Errorf("where = %v, want %s", loc["where"], desktopSectionRoot)
	}
	var domains []string
	for _, sec := range loc["sections"].([]any) {
		domains = append(domains, sec.(map[string]any)["domain"].(string))
	}
	if !slices.Equal(domains, []string{"files"}) {
		t.Errorf("sections = %v, want [files]", domains)
	}
}

func anyStrings(v any) []string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, x := range list {
		s, _ := x.(string)
		out = append(out, s)
	}
	return out
}

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestTheWaitingListShowsBackupsTheComputerHoldsBack(t *testing.T) {
	h, _, svc := desktopRouter(t, platform.Desktop{})
	svc.SetHeldWaits(func() []api.IdleWait {
		return []api.IdleWait{{Domain: "files", ID: "set-1", Name: "Documents", Reason: "battery", Since: 1700000000}}
	})
	_, m := doJSON(t, h, http.MethodGet, "/api/schedule/waiting", "")
	list, _ := m["waiting"].([]any)
	if len(list) != 1 {
		t.Fatalf("waiting = %v, want the held folder set", m["waiting"])
	}
	w := list[0].(map[string]any)
	if w["domain"] != "files" || w["id"] != "set-1" || w["name"] != "Documents" || w["reason"] != "battery" {
		t.Errorf("waiting = %v", w)
	}
}

func TestADesktopListsItsItemsWithoutAskingForContainersOrVMs(t *testing.T) {
	h, _, _ := desktopRouter(t, platform.Desktop{})
	_, m := doJSON(t, h, http.MethodGet, "/api/items", "")
	if m["ok"] != true {
		t.Fatalf("items = %v", m)
	}
	if got := anyStrings(m["unlisted"]); len(got) > 0 {
		t.Errorf("unlisted = %v, want none on a computer", got)
	}
}

func TestARouteOfTheHostIsServed(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir, HostSourceRoot: dir}
	st := newMemStore(t)
	svc := api.NewService(cfg, st, dockercli.Absent{}, virshcli.Absent{}, &restic.Restic{})
	svc.SetPlatform(platform.Desktop{})
	t.Cleanup(svc.WaitForSamples)
	h := api.NewHandler(cfg, st, dockercli.Absent{}, svc, schedule.New(nil, st.ListTargetsScheduleOrder), nil)
	h.Handle("GET /api/disks/rescue-media", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	w, m := doJSON(t, h.Router(), http.MethodGet, "/api/disks/rescue-media", "")
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}
