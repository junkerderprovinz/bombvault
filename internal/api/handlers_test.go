package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/notify"
	"github.com/junkerderprovinz/bombvault/internal/paths"
	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/schedule"
	"github.com/junkerderprovinz/bombvault/internal/spike"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// newTestRouter wires a handler over fakes and returns the http.Handler plus the
// underlying fakes for assertions.
func newTestRouter(t *testing.T, d *fakeServiceDocker, eng *fakeResticEngine) (http.Handler, *store.Repo) {
	t.Helper()
	h, st, _ := newTestRouterSvc(t, d, eng)
	return h, st
}

// newTestRouterSvc is newTestRouter that also returns the service, so backup
// tests can wait for the now-async backup goroutine to fully finish (the work is
// detached, so without waiting it can outlive the test and touch a closed store).
func newTestRouterSvc(t *testing.T, d *fakeServiceDocker, eng *fakeResticEngine) (http.Handler, *store.Repo, *api.Service) {
	t.Helper()
	h, st, svc, _ := newTestRouterSvcDir(t, d, eng)
	return h, st, svc
}

// newTestRouterSvcDir is newTestRouterSvc that also returns the host mount root
// dir, so a test can seed a foreign repo (a config marker under the mount) and
// point a foreign session at a LOCAL mounted path — the only kind OpenForeign
// accepts (a remote backend is rejected).
func newTestRouterSvcDir(t *testing.T, d *fakeServiceDocker, eng *fakeResticEngine) (http.Handler, *store.Repo, *api.Service, string) {
	t.Helper()
	dir := t.TempDir()
	// The conventional appdata dir for the "plex" container the backup tests use,
	// so the (now existence-filtered) backup actually has a source to snapshot.
	if err := os.MkdirAll(filepath.Join(dir, "appdata", "plex"), 0o750); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir, DataRootSegments: []string{"appdata"}} // config.Load's default; this helper builds Config by hand
	st := newMemStore(t)
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	sched := schedule.New(
		func(string) error { return nil },
		st.ListTargets,
	)
	h := api.NewHandler(cfg, st, d, svc, sched, spike.DefaultProbes())
	return h.Router(), st, svc, dir
}

// waitForBackupDone blocks until the detached single-backup/batch goroutine has
// released the shared guard, i.e. all of its work (run record + best-effort
// retention/stats) is done. This keeps async-backup tests from racing cleanup.
func waitForBackupDone(t *testing.T, svc *api.Service) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !svc.BackupInProgress() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for the async backup goroutine to finish")
}

func doJSON(t *testing.T, h http.Handler, method, path, body string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	var m map[string]any
	if w.Body.Len() > 0 {
		_ = json.Unmarshal(w.Body.Bytes(), &m)
	}
	return w, m
}

func TestHealth(t *testing.T) {
	h, _ := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
	w, m := doJSON(t, h, http.MethodGet, "/api/health", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if m["ok"] != true {
		t.Fatalf("health body = %v", m)
	}
}

// TestForgetContainerRoute pins DELETE /api/containers/{name}, the container
// twin of DELETE /api/vms/{name} (#232): it removes the entry and nothing else.
func TestForgetContainerRoute(t *testing.T) {
	eng := &fakeResticEngine{}
	h, st := newTestRouter(t, &fakeServiceDocker{}, eng)
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies"}); err != nil {
		t.Fatal(err)
	}
	w, m := doJSON(t, h, http.MethodDelete, "/api/containers/radarr-movies", "")
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("forget failed: %d %v", w.Code, m)
	}
	if _, err := st.GetTargetByContainer("radarr-movies"); err == nil {
		t.Fatal("the container entry must be gone")
	}
	if len(eng.forgotten) != 0 {
		t.Fatalf("removing an entry must not forget snapshots, forgot %v", eng.forgotten)
	}
}

func TestListContainers(t *testing.T) {
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{
		{ID: "abc", Name: "plex", Image: "plex:latest", State: "running", Status: "Up 2h"},
	}}
	h, st := newTestRouter(t, d, &fakeResticEngine{})
	// Mark plex as included to exercise the include flag.
	if _, err := st.UpsertTarget(store.Target{ContainerName: "plex", AppdataPaths: []string{"/x"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetInclude("plex", true); err != nil {
		t.Fatal(err)
	}

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/containers", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Containers []struct {
			Name    string `json:"name"`
			Image   string `json:"image"`
			Status  string `json:"status"`
			Include bool   `json:"includeInSchedule"`
		} `json:"containers"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v (%s)", err, w.Body.String())
	}
	if len(resp.Containers) != 1 || resp.Containers[0].Name != "plex" {
		t.Fatalf("containers = %+v", resp.Containers)
	}
	if !resp.Containers[0].Include {
		t.Fatalf("expected include flag true: %+v", resp.Containers[0])
	}
}

// containerRow returns the row for name from the "containers" array of a
// decoded GET /api/containers response and fails the test if there is none.
func containerRow(t *testing.T, containers []any, name string) map[string]any {
	t.Helper()
	for _, c := range containers {
		if cm, ok := c.(map[string]any); ok && cm["name"] == name {
			return cm
		}
	}
	t.Fatalf("row %q not found in %v", name, containers)
	return nil
}

// TestListContainersSuggestsRename: a live container without backups of its
// own whose appdata bind mount matches a not-installed entry's gets that
// entry's name as a suggestion, so the UI can offer to keep its history.
func TestListContainersSuggestsRename(t *testing.T) {
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{
		{
			Name: "radarr",
			ID:   "live-1",
			Mounts: []dockercli.MountPoint{
				{Source: "/mnt/user/appdata/radarr", Destination: "/config"},
			},
		},
	}}
	h, st := newTestRouter(t, d, &fakeResticEngine{})

	defJSON, err := marshalDefinition(model.Inspect{
		ID: "orphan-1",
		Mounts: []model.Mount{
			{Type: "bind", Source: "/mnt/user/appdata/radarr", Destination: "/config"},
		},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies", Definition: string(defJSON)}); err != nil {
		t.Fatal(err)
	}

	w, m := doJSON(t, h, http.MethodGet, "/api/containers", "")
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("list failed: %d %v", w.Code, m)
	}
	radarr := containerRow(t, m["containers"].([]any), "radarr")
	if radarr["renameFrom"] != "radarr-movies" {
		t.Fatalf("renameFrom = %v, want %q", radarr["renameFrom"], "radarr-movies")
	}
	if radarr["renameReason"] != "appdata-bind" {
		t.Fatalf("renameReason = %v, want %q", radarr["renameReason"], "appdata-bind")
	}
}

// TestListContainersMatchesAppdataUnderTheConfiguredDataRoot: the appdata
// signal takes the data-root segments from the configuration, so a bind under
// /mnt/user/config counts where that is the configured root.
func TestListContainersMatchesAppdataUnderTheConfiguredDataRoot(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir, DataRootSegments: []string{"config"}}
	st := newMemStore(t)
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{{
		Name:   "radarr",
		ID:     "live-1",
		Mounts: []dockercli.MountPoint{{Source: "/mnt/user/config/radarr", Destination: "/config"}},
	}}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	sched := schedule.New(func(string) error { return nil }, st.ListTargets)
	h := api.NewHandler(cfg, st, d, svc, sched, spike.DefaultProbes()).Router()

	defJSON, err := marshalDefinition(model.Inspect{
		ID:     "orphan-1",
		Mounts: []model.Mount{{Type: "bind", Source: "/mnt/user/config/radarr", Destination: "/config"}},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies", Definition: string(defJSON)}); err != nil {
		t.Fatal(err)
	}

	w, m := doJSON(t, h, http.MethodGet, "/api/containers", "")
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("list failed: %d %v", w.Code, m)
	}
	radarr := containerRow(t, m["containers"].([]any), "radarr")
	if radarr["renameFrom"] != "radarr-movies" || radarr["renameReason"] != "appdata-bind" {
		t.Fatalf("suggestion = %v / %v, want radarr-movies by appdata-bind", radarr["renameFrom"], radarr["renameReason"])
	}
}

// TestListContainersShowsAliasConflict: a container named like a retired alias
// is a real container again, so the link must not keep claiming its name.
func TestListContainersShowsAliasConflict(t *testing.T) {
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{
		{Name: "radarr", ID: "a1"},
		{Name: "radarr-movies", ID: "b2"}, // the old name is back
		{Name: "sonarr", ID: "c3"},
	}}
	h, st := newTestRouter(t, d, &fakeResticEngine{})
	tg, err := st.UpsertTarget(store.Target{ContainerName: "radarr"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddAlias("container", "radarr-movies", tg.ID); err != nil {
		t.Fatal(err)
	}
	// sonarr's alias is not live again and must stay silent, or every
	// ordinary rename would report a conflict.
	sonarrTg, err := st.UpsertTarget(store.Target{ContainerName: "sonarr"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddAlias("container", "sonarr-legacy", sonarrTg.ID); err != nil {
		t.Fatal(err)
	}
	w, m := doJSON(t, h, http.MethodGet, "/api/containers", "")
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("list failed: %d %v", w.Code, m)
	}
	rows := m["containers"].([]any)
	// The warning belongs to the entry whose history is at risk, not to the
	// container that took the retired name back.
	for name, want := range map[string][]any{
		"radarr":        {"radarr-movies"},
		"radarr-movies": {},
		"sonarr":        {}, // its alias is not live
	} {
		row := containerRow(t, rows, name)
		if got := row["aliasConflicts"]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s aliasConflicts = %#v, want %#v", name, got, want)
		}
		if _, ok := row["aliasConflict"]; ok {
			t.Errorf("%s has an aliasConflict field, want aliasConflicts alone", name)
		}
	}
}

// TestListContainersShowsAliasConflictOnOrphanRow: the conflict also shows on
// a not-installed entry when one of its retired names is live again as a
// different container.
func TestListContainersShowsAliasConflictOnOrphanRow(t *testing.T) {
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{
		{Name: "radarr-movies", ID: "b2"}, // the retired name, live again as a different container
	}}
	h, st := newTestRouter(t, d, &fakeResticEngine{})
	tg, err := st.UpsertTarget(store.Target{ContainerName: "radarr"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddAlias("container", "radarr-movies", tg.ID); err != nil {
		t.Fatal(err)
	}

	w, m := doJSON(t, h, http.MethodGet, "/api/containers", "")
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("list failed: %d %v", w.Code, m)
	}
	radarr := containerRow(t, m["containers"].([]any), "radarr")
	if radarr["installed"] != false {
		t.Fatalf("radarr should be the not-installed row here, got %v", radarr)
	}
	if got, want := radarr["aliasConflicts"], []any{"radarr-movies"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("aliasConflicts = %#v, want %#v", got, want)
	}
}

// TestListContainersListsEveryLiveFormerNameAsAConflict: with several aliases
// live again, aliasConflicts names each of them, alphabetically, so none of
// them is offered for an unlink.
func TestListContainersListsEveryLiveFormerNameAsAConflict(t *testing.T) {
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{
		{Name: "radarr", ID: "a1"},
		{Name: "radarr-zulu", ID: "b2"},
		{Name: "radarr-alpha", ID: "c3"},
	}}
	h, st := newTestRouter(t, d, &fakeResticEngine{})
	tg, err := st.UpsertTarget(store.Target{ContainerName: "radarr"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddAlias("container", "radarr-zulu", tg.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddAlias("container", "radarr-alpha", tg.ID); err != nil {
		t.Fatal(err)
	}

	w, m := doJSON(t, h, http.MethodGet, "/api/containers", "")
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("list failed: %d %v", w.Code, m)
	}
	radarr := containerRow(t, m["containers"].([]any), "radarr")
	if got, want := radarr["aliasConflicts"], []any{"radarr-alpha", "radarr-zulu"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("aliasConflicts = %#v, want %#v", got, want)
	}
}

func TestListContainersListsFormerNamesInLinkOrder(t *testing.T) {
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{
		{Name: "radarr", ID: "a1"},
		{Name: "sonarr", ID: "b2"},
		{Name: "plex", ID: "c3"},
	}}
	h, st := newTestRouter(t, d, &fakeResticEngine{})
	radarr, err := st.UpsertTarget(store.Target{ContainerName: "radarr"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "sonarr"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddAliasAt("container", "radarr-zulu", radarr.ID, 100); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddAliasAt("container", "radarr-alpha", radarr.ID, 200); err != nil {
		t.Fatal(err)
	}
	lidarr, err := st.UpsertTarget(store.Target{ContainerName: "lidarr"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddAliasAt("container", "lidarr-old", lidarr.ID, 100); err != nil {
		t.Fatal(err)
	}

	w, m := doJSON(t, h, http.MethodGet, "/api/containers", "")
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("list failed: %d %v", w.Code, m)
	}
	rows := m["containers"].([]any)
	for name, want := range map[string][]any{
		"radarr": {"radarr-zulu", "radarr-alpha"},
		"sonarr": {},
		"plex":   {},
		"lidarr": {"lidarr-old"},
	} {
		if got := containerRow(t, rows, name)["aliases"]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s aliases = %#v, want %#v", name, got, want)
		}
	}
}

// What counts as a container's own history is the backups it owns, not its run
// records: radarr ran a successful backup here, but the repository holds
// nothing under its name, so the match with a not-installed entry is offered.
// "unrelated" has no backups either, so the suggestion pass still runs and the
// per-row filter is what gets tested.
func TestListContainersOffersARenameWhenTheRunsBackupIsGone(t *testing.T) {
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{
		{
			Name: "radarr",
			ID:   "live-radarr",
			Mounts: []dockercli.MountPoint{
				{Source: "/mnt/user/appdata/radarr", Destination: "/config"},
			},
		},
		{Name: "unrelated"}, // no backups: keeps the suggestion pass' gate open
	}}
	h, st := newTestRouter(t, d, &fakeResticEngine{})

	tg, err := st.UpsertTarget(store.Target{ContainerName: "radarr"})
	if err != nil {
		t.Fatal(err)
	}
	runID, err := st.StartRun(tg.ID, "backup")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.FinishRun(runID, "success", "deadbeef12345678", 1024, ""); err != nil {
		t.Fatal(err)
	}

	defJSON, err := marshalDefinition(model.Inspect{
		ID: "orphan-1",
		Mounts: []model.Mount{
			{Type: "bind", Source: "/mnt/user/appdata/radarr", Destination: "/config"},
		},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies", Definition: string(defJSON)}); err != nil {
		t.Fatal(err)
	}

	w, m := doJSON(t, h, http.MethodGet, "/api/containers", "")
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("list failed: %d %v", w.Code, m)
	}
	radarr := containerRow(t, m["containers"].([]any), "radarr")
	if radarr["renameFrom"] != "radarr-movies" {
		t.Fatalf("renameFrom = %v, want radarr-movies: a run record is not a backup", radarr["renameFrom"])
	}
}

// TestListContainersSuppressesRenameWhenLiveHasSnapshotHistory: a container's
// own history can also be snapshots without a run record, as with a target
// Discover rebuilt. radarr has neither a target nor a run record here, only a
// snapshot tagged container:radarr.
func TestListContainersSuppressesRenameWhenLiveHasSnapshotHistory(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir, DataRootSegments: []string{"appdata"}}
	st := newMemStore(t)
	s, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	s.ContainersPath = "backups/c"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "backups", "c")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{
		{
			Name: "radarr",
			ID:   "live-radarr",
			Mounts: []dockercli.MountPoint{
				{Source: "/mnt/user/appdata/radarr", Destination: "/config"},
			},
		},
		{Name: "unrelated"}, // no backups: keeps the suggestion pass' gate open
	}}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Time: "2024-01-01T00:00:00Z", Tags: []string{"container:radarr", "p1"}},
	}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	sched := schedule.New(func(string) error { return nil }, st.ListTargets)
	h := api.NewHandler(cfg, st, d, svc, sched, spike.DefaultProbes()).Router()

	defJSON, err := marshalDefinition(model.Inspect{
		ID: "orphan-1",
		Mounts: []model.Mount{
			{Type: "bind", Source: "/mnt/user/appdata/radarr", Destination: "/config"},
		},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies", Definition: string(defJSON)}); err != nil {
		t.Fatal(err)
	}

	w, m := doJSON(t, h, http.MethodGet, "/api/containers", "")
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("list failed: %d %v", w.Code, m)
	}
	radarr := containerRow(t, m["containers"].([]any), "radarr")
	if radarr["renameFrom"] != "" {
		t.Fatalf("renameFrom = %v, want empty: radarr already has snapshot history under its own name", radarr["renameFrom"])
	}
}

// TestListContainersSkipsRenameSuggestionsWhenBackupTimesFail: when the backup
// times cannot be read the list still succeeds, but suggests nothing. An
// absolute ContainersPath, which paths.Resolve always refuses, makes
// LatestContainerBackupTimes fail without touching Docker or the store.
func TestListContainersSkipsRenameSuggestionsWhenBackupTimesFail(t *testing.T) {
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{
		{
			Name: "radarr",
			ID:   "live-radarr",
			Mounts: []dockercli.MountPoint{
				{Source: "/mnt/user/appdata/radarr", Destination: "/config"},
			},
		},
	}}
	h, st := newTestRouter(t, d, &fakeResticEngine{})

	s, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	s.ContainersPath = "/absolute-path-is-always-refused"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}

	defJSON, err := marshalDefinition(model.Inspect{
		ID: "orphan-1",
		Mounts: []model.Mount{
			{Type: "bind", Source: "/mnt/user/appdata/radarr", Destination: "/config"},
		},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies", Definition: string(defJSON)}); err != nil {
		t.Fatal(err)
	}

	w, m := doJSON(t, h, http.MethodGet, "/api/containers", "")
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("list must still succeed despite the backup-times failure: %d %v", w.Code, m)
	}
	radarr := containerRow(t, m["containers"].([]any), "radarr")
	if radarr["renameFrom"] != "" {
		t.Fatalf("renameFrom = %v, want empty: a failed backup-times read must skip the whole suggestion pass", radarr["renameFrom"])
	}
}

// waitForBackupRun polls the runs store until a backup run reaches a terminal
// (success/failed) state, then returns it. Single backups are asynchronous: the
// handler returns immediately and the work runs in a detached goroutine, so a
// test must wait for the recorded run before reading the outcome, and before
// the in-memory store closes on cleanup.
func waitForBackupRun(t *testing.T, st *store.Repo) store.Run {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		runs, err := st.ListRuns(10)
		if err != nil {
			t.Fatalf("ListRuns: %v", err)
		}
		for _, r := range runs {
			if r.Kind == "backup" && (r.Status == "success" || r.Status == "failed") {
				return r
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("timed out waiting for the async backup run to finish")
	return store.Run{}
}

func TestBackupOK(t *testing.T) {
	d := &fakeServiceDocker{inspect: model.Inspect{Name: "/plex", Image: "plex:latest"}}
	h, st, svc := newTestRouterSvc(t, d, &fakeResticEngine{})
	// The single backup is now ASYNC: the handler only acknowledges acceptance.
	w, m := doJSON(t, h, http.MethodPost, "/api/containers/plex/backup", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if m["ok"] != true || m["started"] != true {
		t.Fatalf("expected ok:true, started:true, got %v", m)
	}
	// The outcome is recorded on the run, not returned synchronously.
	run := waitForBackupRun(t, st)
	if run.Status != "success" {
		t.Fatalf("expected a successful run, got %q (%s)", run.Status, run.Error)
	}
	if run.SnapshotID != "deadbeef12345678" {
		t.Fatalf("expected snapshot id on the run, got %q", run.SnapshotID)
	}
	waitForBackupDone(t, svc)
}

func TestBackupFailureGraceful(t *testing.T) {
	d := &fakeServiceDocker{inspect: model.Inspect{Name: "/plex", Image: "plex:latest"}}
	eng := &fakeResticEngine{backupErr: errors.New("restic backup failed: /secret/repo/path")}
	h, st, svc := newTestRouterSvc(t, d, eng)
	// Async: the handler accepts the job (200, started:true) and the failure is
	// recorded on the run rather than returned in the response.
	w, m := doJSON(t, h, http.MethodPost, "/api/containers/plex/backup", "")
	if w.Code != http.StatusOK {
		t.Fatalf("expected graceful 200, got %d", w.Code)
	}
	if m["ok"] != true || m["started"] != true {
		t.Fatalf("expected the job to be accepted (ok:true, started:true), got %v", m)
	}
	run := waitForBackupRun(t, st)
	if run.Status != "failed" {
		t.Fatalf("expected a failed run, got %q", run.Status)
	}
	if run.Error == "" {
		t.Fatalf("expected an error message on the run, got %+v", run)
	}
	waitForBackupDone(t, svc)
}

func TestSnapshots(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	s.ContainersPath = "backups/c"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	// Initialise the repo marker so Snapshots calls the engine.
	repo := filepath.Join(dir, "backups", "c")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	d := &fakeServiceDocker{}
	// Two snapshots in the shared repo; only the plex-tagged one must come back.
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "deadbeef12345678", Time: "2026-06-09T00:00:00Z", Tags: []string{"container:plex", "p1"}},
		{ID: "cafebabe87654321", Time: "2026-06-09T00:00:00Z", Tags: []string{"container:sonarr", "p1"}},
	}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	sched := schedule.New(func(string) error { return nil }, st.ListTargets)
	h := api.NewHandler(cfg, st, d, svc, sched, spike.DefaultProbes()).Router()

	w, m := doJSON(t, h, http.MethodGet, "/api/containers/plex/snapshots", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if m["ok"] != true {
		t.Fatalf("expected ok, got %v", m)
	}
	snaps, _ := m["snapshots"].([]any)
	if len(snaps) != 1 {
		t.Fatalf("expected 1 plex snapshot (filtered by tag), got %v", m)
	}
}

func TestRestoreNotConfirmed(t *testing.T) {
	d := &fakeServiceDocker{liveName: "/plex"}
	h, _ := newTestRouter(t, d, &fakeResticEngine{})
	w, m := doJSON(t, h, http.MethodPost, "/api/containers/plex/restore",
		`{"snapshotId":"deadbeef12345678","confirm":false}`)
	if w.Code != http.StatusOK {
		t.Fatalf("expected graceful 200, got %d", w.Code)
	}
	if m["ok"] != false {
		t.Fatalf("expected ok:false, got %v", m)
	}
	errStr, _ := m["error"].(string)
	if !strings.Contains(strings.ToLower(errStr), "confirm") {
		t.Fatalf("expected a confirm message, got %q", errStr)
	}
}

// TestRestoreCancelUnknownKey pins the cancel endpoint's idempotent no-op:
// cancelling a key with no in-flight restore is a graceful success reporting
// cancelled:false (never an error), so the button is safe to click any time.
func TestRestoreCancelUnknownKey(t *testing.T) {
	h, _ := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
	w, m := doJSON(t, h, http.MethodPost, "/api/restore/cancel", `{"key":"container:plex"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if m["ok"] != true {
		t.Fatalf("expected ok:true, got %v", m)
	}
	if m["cancelled"] != false {
		t.Fatalf("cancelling an unknown key must report cancelled:false, got %v", m["cancelled"])
	}
}

func TestPatchInclude(t *testing.T) {
	d := &fakeServiceDocker{}
	h, st := newTestRouter(t, d, &fakeResticEngine{})
	if _, err := st.UpsertTarget(store.Target{ContainerName: "plex", AppdataPaths: []string{"/x"}}); err != nil {
		t.Fatal(err)
	}
	w, m := doJSON(t, h, http.MethodPatch, "/api/containers/plex",
		`{"includeInSchedule":true}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	if m["ok"] != true {
		t.Fatalf("expected ok, got %v", m)
	}
	tg, err := st.GetTargetByContainer("plex")
	if err != nil {
		t.Fatal(err)
	}
	if !tg.IncludeInSchedule {
		t.Fatal("include flag not persisted")
	}
}

// TestPatchIncludeBeforeFirstBackup exercises the find-or-create path: the
// container toggle must succeed even when no target row exists yet.
func TestPatchIncludeBeforeFirstBackup(t *testing.T) {
	d := &fakeServiceDocker{inspect: model.Inspect{
		Name:  "/sonarr",
		Image: "sonarr:latest",
		Mounts: []model.Mount{
			{Type: "bind", Source: "/host/user/appdata/sonarr", Destination: "/config"},
		},
	}}
	h, st := newTestRouter(t, d, &fakeResticEngine{})

	// No target row exists yet — the PATCH must still succeed.
	w, m := doJSON(t, h, http.MethodPatch, "/api/containers/sonarr",
		`{"includeInSchedule":true}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	if m["ok"] != true {
		t.Fatalf("expected ok (find-or-create path), got %v", m)
	}
	tg, err := st.GetTargetByContainer("sonarr")
	if err != nil {
		t.Fatalf("target must have been created: %v", err)
	}
	if !tg.IncludeInSchedule {
		t.Fatal("include flag not set on new target")
	}
}

// TestPatchExcludesAndPreview pins Task 4's API surface: a PATCH carrying
// "excludes" persists to the target and surfaces in the container list view, and
// the preview endpoint resolves a candidate list into one entry per non-empty
// line.
func TestPatchExcludesAndPreview(t *testing.T) {
	d := &fakeServiceDocker{
		listOut: []dockercli.ContainerInfo{
			{ID: "abc", Name: "plex", Image: "plex:latest", State: "running", Status: "Up 2h"},
		},
		inspect: model.Inspect{
			Name: "/plex",
			Mounts: []model.Mount{
				{Type: "bind", Source: "/mnt/user/appdata/plex", Destination: "/config"},
			},
		},
	}
	h, st := newTestRouter(t, d, &fakeResticEngine{})
	if _, err := st.UpsertTarget(store.Target{ContainerName: "plex", AppdataPaths: []string{"/x"}}); err != nil {
		t.Fatal(err)
	}

	// PATCH excludes → persisted on the target (trimmed, order preserved).
	w, m := doJSON(t, h, http.MethodPatch, "/api/containers/plex",
		`{"excludes":["/config/Cache",".git"]}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("patch status=%d body=%s", w.Code, w.Body.String())
	}
	tg, err := st.GetTargetByContainer("plex")
	if err != nil {
		t.Fatal(err)
	}
	if len(tg.Excludes) != 2 || tg.Excludes[0] != "/config/Cache" || tg.Excludes[1] != ".git" {
		t.Fatalf("excludes not persisted: %+v", tg.Excludes)
	}

	// The list view exposes the persisted excludes.
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/containers", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Containers []struct {
			Name     string   `json:"name"`
			Excludes []string `json:"excludes"`
		} `json:"containers"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v (%s)", err, w.Body.String())
	}
	if len(resp.Containers) != 1 || len(resp.Containers[0].Excludes) != 2 {
		t.Fatalf("list view excludes = %+v", resp.Containers)
	}

	// The preview endpoint returns one entry per non-empty candidate line.
	w, m = doJSON(t, h, http.MethodPost, "/api/containers/plex/excludes/preview",
		`{"patterns":["/config/Cache",".git","   "]}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("preview status=%d body=%s", w.Code, w.Body.String())
	}
	preview, ok := m["preview"].([]any)
	if !ok || len(preview) != 2 {
		t.Fatalf("expected 2 preview entries (blank dropped), got %v", m["preview"])
	}
	first, _ := preview[0].(map[string]any)
	if first["raw"] != "/config/Cache" || first["status"] == nil {
		t.Fatalf("unexpected first preview entry: %v", preview[0])
	}
}

// excludeCachesRouterHarness builds a router whose HostSourceRoot=/mnt sits on a
// temp HostMountRoot (split-root translation, mirroring TestEmptySelectionGuard)
// with a "plex" container carrying one bind mount, so exclude-caches PATCH keys
// (host paths) can be validated against the mount exactly like backupPaths.
func excludeCachesRouterHarness(t *testing.T) (http.Handler, *store.Repo) {
	t.Helper()
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{
		AppKey: strings.Repeat("a", 64), DataDir: dir,
		HostMountRoot: root, HostSourceRoot: "/mnt",
	}
	st := newMemStore(t)
	mustSettings(t, st)
	d := &fakeServiceDocker{inspect: model.Inspect{
		Name: "/plex", Image: "plex:latest",
		Mounts: []model.Mount{
			{Type: "bind", Source: "/mnt/user/appdata/plex", Destination: "/config"},
		},
	}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	sched := schedule.New(func(string) error { return nil }, st.ListTargets)
	h := api.NewHandler(cfg, st, d, svc, sched, spike.DefaultProbes()).Router()
	return h, st
}

// TestPatchContainerExcludeCaches pins the RESTIC-01 write side: the PATCH
// excludeCaches field persists a root-to-bool map on the target, rejects a map
// whose keys fall outside the host mount ATOMICALLY (whole save refused, nothing
// partially written), lets decodeBody reject non-boolean values, and leaves the
// stored column untouched when the key is absent (nil = untouched, like the
// sibling pointer fields).
func TestPatchContainerExcludeCaches(t *testing.T) {
	patch := func(t *testing.T, h http.Handler, body string) map[string]any {
		t.Helper()
		_, m := doJSON(t, h, http.MethodPatch, "/api/containers/plex", body)
		return m
	}
	storedMap := func(t *testing.T, st *store.Repo) map[string]bool {
		t.Helper()
		tg, err := st.GetTargetByContainer("plex")
		if err != nil {
			t.Fatal(err)
		}
		return tg.ExcludeCaches
	}

	t.Run("valid host-path keys persist as the stored map", func(t *testing.T) {
		h, st := excludeCachesRouterHarness(t)
		m := patch(t, h, `{"excludeCaches":{"/mnt/user/appdata/plex":true,"/mnt/user/appdata/plex/custom":false}}`)
		if m["ok"] != true {
			t.Fatalf("patch must succeed, got %v", m)
		}
		want := map[string]bool{"/mnt/user/appdata/plex": true, "/mnt/user/appdata/plex/custom": false}
		if got := storedMap(t, st); !reflect.DeepEqual(got, want) {
			t.Fatalf("stored excludeCaches = %v, want %v", got, want)
		}
	})

	t.Run("a key outside the host mount rejects the whole save atomically", func(t *testing.T) {
		h, st := excludeCachesRouterHarness(t)
		if m := patch(t, h, `{"excludeCaches":{"/mnt/user/appdata/plex":true}}`); m["ok"] != true {
			t.Fatalf("seed patch must succeed, got %v", m)
		}
		before := storedMap(t, st)
		m := patch(t, h, `{"excludeCaches":{"/mnt/user/appdata/plex":true,"/elsewhere/evil":true}}`)
		if m["ok"] == true {
			t.Fatal("a key not under the host mount must fail the whole save")
		}
		if m["error"] == nil || m["error"] == "" {
			t.Fatalf("the refusal must carry a scrubbed error, got %v", m)
		}
		if got := storedMap(t, st); !reflect.DeepEqual(got, before) {
			t.Fatalf("a rejected save must not partially write: got %v, want %v", got, before)
		}
	})

	t.Run("a non-boolean value is rejected at decode", func(t *testing.T) {
		h, _ := excludeCachesRouterHarness(t)
		m := patch(t, h, `{"excludeCaches":{"/mnt/user/appdata/plex":"yes"}}`)
		if m["ok"] == true {
			t.Fatal("a string value must fail the map[string]bool decode in decodeBody")
		}
	})

	t.Run("an absent key leaves the stored column untouched", func(t *testing.T) {
		h, st := excludeCachesRouterHarness(t)
		if m := patch(t, h, `{"excludeCaches":{"/mnt/user/appdata/plex":true}}`); m["ok"] != true {
			t.Fatalf("seed patch must succeed, got %v", m)
		}
		before := storedMap(t, st)
		// A sibling-field PATCH that omits excludeCaches entirely.
		m := patch(t, h, `{"excludes":[".git"]}`)
		if m["ok"] != true {
			t.Fatalf("sibling patch must succeed, got %v", m)
		}
		if got := storedMap(t, st); !reflect.DeepEqual(got, before) {
			t.Fatalf("absent key must leave the column untouched: got %v, want %v", got, before)
		}
	})
}

// TestContainerMountsExcludeCaches pins the RESTIC-01 read side: the mounts
// response always carries excludeCaches as a JSON OBJECT ({} when never set, so
// the SPA can read it unconditionally) and serves back the identical stored map
// once set.
func TestContainerMountsExcludeCaches(t *testing.T) {
	h, st := excludeCachesRouterHarness(t)

	// Never set: {} on the wire, never null.
	_, m := doJSON(t, h, http.MethodGet, "/api/containers/plex/mounts", "")
	if m["ok"] != true {
		t.Fatalf("mounts must succeed, got %v", m)
	}
	ec, ok := m["excludeCaches"].(map[string]any)
	if !ok {
		t.Fatalf("excludeCaches must be a JSON object when unset, got %T (%v)", m["excludeCaches"], m["excludeCaches"])
	}
	if len(ec) != 0 {
		t.Fatalf("excludeCaches must be empty when never set, got %v", ec)
	}

	// Set: the identical map serves back under the same key.
	if _, pm := doJSON(t, h, http.MethodPatch, "/api/containers/plex",
		`{"excludeCaches":{"/mnt/user/appdata/plex":true,"/mnt/user/appdata/plex/custom":false}}`); pm["ok"] != true {
		t.Fatalf("seed patch must succeed, got %v", pm)
	}
	tg, err := st.GetTargetByContainer("plex")
	if err != nil {
		t.Fatal(err)
	}
	if len(tg.ExcludeCaches) != 2 {
		t.Fatalf("seed must have stored the map, got %v", tg.ExcludeCaches)
	}
	_, m = doJSON(t, h, http.MethodGet, "/api/containers/plex/mounts", "")
	ec, ok = m["excludeCaches"].(map[string]any)
	if !ok || len(ec) != 2 || ec["/mnt/user/appdata/plex"] != true || ec["/mnt/user/appdata/plex/custom"] != false {
		t.Fatalf("excludeCaches on the wire = %v (%T), want the identical stored map", m["excludeCaches"], m["excludeCaches"])
	}
}

// TestSettingsGetPlatformField pins the platform.Kind exposure added for
// Task 7 of the platform-expansion plan (the "Host system config" preset
// needs a way to know it shouldn't be offered on Unraid): "platform" is a
// sibling of "settings" (like hostMountRoot), defaults to "unraid" when no
// Platform is injected (platformFn()'s documented nil-safe fallback), and
// reflects whatever Platform IS injected.
func TestSettingsGetPlatformField(t *testing.T) {
	d := &fakeServiceDocker{}
	h, _, svc := newTestRouterSvc(t, d, &fakeResticEngine{})

	_, m := doJSON(t, h, http.MethodGet, "/api/settings", "")
	if m["platform"] != "unraid" {
		t.Fatalf(`platform = %v, want "unraid" (the default with no Platform injected)`, m["platform"])
	}

	svc.SetPlatform(platform.Generic{})
	_, m = doJSON(t, h, http.MethodGet, "/api/settings", "")
	if m["platform"] != "generic" {
		t.Fatalf(`platform = %v, want "generic" after SetPlatform(Generic{})`, m["platform"])
	}
}

func TestSettingsGetSaysWhetherPLATFORMChoseThePlatform(t *testing.T) {
	h, _, _ := newTestRouterSvc(t, &fakeServiceDocker{}, &fakeResticEngine{})
	if _, m := doJSON(t, h, http.MethodGet, "/api/settings", ""); m["platformSet"] != false {
		t.Fatalf("platformSet = %v, want false without PLATFORM", m["platformSet"])
	}

	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: t.TempDir(), PlatformOverride: "generic"}
	st := newMemStore(t)
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	sched := schedule.New(func(string) error { return nil }, st.ListTargets)
	set := api.NewHandler(cfg, st, &fakeServiceDocker{}, svc, sched, spike.DefaultProbes()).Router()
	if _, m := doJSON(t, set, http.MethodGet, "/api/settings", ""); m["platformSet"] != true {
		t.Fatalf("platformSet = %v, want true with PLATFORM=generic", m["platformSet"])
	}
}

func TestSettingsGetSaysWhetherTheAppRunsInASandbox(t *testing.T) {
	h, _, svc := newTestRouterSvc(t, &fakeServiceDocker{}, &fakeResticEngine{})
	for _, want := range []bool{false, true} {
		svc.SetSandboxed(want)
		if _, m := doJSON(t, h, http.MethodGet, "/api/settings", ""); m["sandboxed"] != want {
			t.Errorf("sandboxed = %v, want %v", m["sandboxed"], want)
		}
	}
}

func TestSettingsGetNamesTheClockSchedulesRunOn(t *testing.T) {
	h, _, _ := newTestRouterSvc(t, &fakeServiceDocker{}, &fakeResticEngine{})

	_, m := doJSON(t, h, http.MethodGet, "/api/settings", "")
	zone, ok := m["scheduleZone"].(map[string]any)
	if !ok {
		t.Fatalf("scheduleZone = %v (%T), want an object", m["scheduleZone"], m["scheduleZone"])
	}
	name, offset := time.Now().Zone()
	if zone["name"] != name || zone["offsetSeconds"] != float64(offset) {
		t.Fatalf("scheduleZone = %v, want name %q and offsetSeconds %d", zone, name, offset)
	}
}

func TestSettingsGetPut(t *testing.T) {
	d := &fakeServiceDocker{}
	h, _ := newTestRouter(t, d, &fakeResticEngine{})

	// GET defaults — settings are nested under "settings" (symmetric with PUT).
	w, m := doJSON(t, h, http.MethodGet, "/api/settings", "")
	if w.Code != http.StatusOK {
		t.Fatalf("get status = %d", w.Code)
	}
	settings, ok := m["settings"].(map[string]any)
	if !ok {
		t.Fatalf("settings missing or not nested: %v", m)
	}
	if settings["containersPath"] == nil {
		t.Fatalf("settings missing containersPath: %v", settings)
	}

	// PUT a valid update.
	body := `{
		"encryptionEnabled": false,
		"containersEnabled": true,
		"containersPath": "backups/c",
		"vmsPath": "backups/v",
		"flashPath": "backups/f",
		"containersSchedule": "daily 02:30",
		"vmsSchedule": "off",
		"flashSchedule": "off"
	}`
	w, m = doJSON(t, h, http.MethodPut, "/api/settings", body)
	if w.Code != http.StatusOK {
		t.Fatalf("put status = %d body=%s", w.Code, w.Body.String())
	}
	if m["ok"] != true {
		t.Fatalf("expected ok, got %v", m)
	}
}

// TestSettingsPutImmutableRetentionWarning pins the notes extension of the
// PUT /api/settings envelope: saving an immutable off-site flag together with
// an off-site retention policy succeeds (ok:true) but carries a "notes" entry,
// since BombVault will not prune an append-only repo and the policy is inert
// until enforced far-side. Without the conflict the notes list is empty.
func TestSettingsPutImmutableRetentionWarning(t *testing.T) {
	d := &fakeServiceDocker{}
	h, _ := newTestRouter(t, d, &fakeResticEngine{})

	// Immutable flag + off-site retention set → ok with a note.
	body := `{
		"containersPath": "backups/c",
		"vmsPath": "backups/v",
		"flashPath": "backups/f",
		"containersSchedule": "off",
		"vmsSchedule": "off",
		"flashSchedule": "off",
		"containersOffsite": "rest:http://192.168.1.2:8000/containers",
		"containersOffsiteImmutable": true,
		"offsiteRetentionKeepDaily": 14
	}`
	w, m := doJSON(t, h, http.MethodPut, "/api/settings", body)
	if w.Code != http.StatusOK {
		t.Fatalf("put status = %d body=%s", w.Code, w.Body.String())
	}
	if m["ok"] != true {
		t.Fatalf("immutable + retention must still save (warn, not fail), got %v", m)
	}
	notes, ok := m["notes"].([]any)
	if !ok || len(notes) == 0 {
		t.Fatalf("expected a non-empty notes array, got %v", m)
	}
	if s, _ := notes[0].(string); !strings.Contains(s, "append-only") {
		t.Fatalf("note must explain the append-only conflict, got %q", notes[0])
	}

	// Immutable without off-site retention → ok, no note. A fresh instance,
	// since the target the first save created keeps its daily 14.
	h, _ = newTestRouter(t, d, &fakeResticEngine{})
	body = `{
		"containersPath": "backups/c",
		"vmsPath": "backups/v",
		"flashPath": "backups/f",
		"containersSchedule": "off",
		"vmsSchedule": "off",
		"flashSchedule": "off",
		"containersOffsite": "rest:http://192.168.1.2:8000/containers",
		"containersOffsiteImmutable": true
	}`
	w, m = doJSON(t, h, http.MethodPut, "/api/settings", body)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("put status = %d body=%s", w.Code, w.Body.String())
	}
	if notes, ok := m["notes"].([]any); !ok || len(notes) != 0 {
		t.Fatalf("no notes expected without an off-site retention policy, got %v", m)
	}
}

// TestSettingsPutAcceptsDrDrillTargetVmWithSpace pins the fix for the finding
// that handlePutSettings validated settings.drDrillTargetVm with
// validResourceName (charset [A-Za-z0-9._-], which rejects spaces) instead of
// validVMName (the libvirt-aware validator that correctly allows them) — the
// identical bug class already fixed at handleSetVmBackupOrder for the VM
// ordering list (#127), never carried over to this adjacent, similar check. A
// VM named "Windows 11" must now save; a genuinely unsafe value must still be
// refused.
func TestSettingsPutAcceptsDrDrillTargetVmWithSpace(t *testing.T) {
	d := &fakeServiceDocker{}
	h, _ := newTestRouter(t, d, &fakeResticEngine{})

	body := `{
		"containersPath": "backups/c",
		"vmsPath": "backups/v",
		"flashPath": "backups/f",
		"containersSchedule": "off",
		"vmsSchedule": "off",
		"flashSchedule": "off",
		"drDrillTargetVm": "Windows 11"
	}`
	w, m := doJSON(t, h, http.MethodPut, "/api/settings", body)
	if w.Code != http.StatusOK {
		t.Fatalf("put status = %d body=%s", w.Code, w.Body.String())
	}
	if m["ok"] != true {
		t.Fatalf("a VM name with a space must be accepted (validVMName, not validResourceName), got %v", m)
	}

	// GET reflects the saved value.
	w, m = doJSON(t, h, http.MethodGet, "/api/settings", "")
	if w.Code != http.StatusOK {
		t.Fatalf("get status = %d", w.Code)
	}
	settings, ok := m["settings"].(map[string]any)
	if !ok {
		t.Fatalf("settings missing or not nested: %v", m)
	}
	if settings["drDrillTargetVm"] != "Windows 11" {
		t.Fatalf("expected the saved DR-drill target to round-trip, got %v", settings["drDrillTargetVm"])
	}

	// Control: a genuinely unsafe value (path traversal) must still be refused —
	// the fix must not have widened the check into a no-op.
	badBody := `{
		"containersPath": "backups/c",
		"vmsPath": "backups/v",
		"flashPath": "backups/f",
		"containersSchedule": "off",
		"vmsSchedule": "off",
		"flashSchedule": "off",
		"drDrillTargetVm": "../etc/passwd"
	}`
	w, m = doJSON(t, h, http.MethodPut, "/api/settings", badBody)
	if w.Code != http.StatusOK {
		t.Fatalf("put status = %d body=%s", w.Code, w.Body.String())
	}
	if m["ok"] != false {
		t.Fatalf("a path-traversal-shaped VM name must still be refused, got %v", m)
	}
}

func TestSettingsPutRejectsBadCadence(t *testing.T) {
	d := &fakeServiceDocker{}
	h, _ := newTestRouter(t, d, &fakeResticEngine{})
	body := `{"containersPath":"backups/c","vmsPath":"backups/v","flashPath":"backups/f",
		"containersSchedule":"daily 99:99","vmsSchedule":"off","flashSchedule":"off"}`
	w, m := doJSON(t, h, http.MethodPut, "/api/settings", body)
	if w.Code != http.StatusOK {
		t.Fatalf("expected graceful 200, got %d", w.Code)
	}
	if m["ok"] != false {
		t.Fatalf("expected ok:false for bad cadence, got %v", m)
	}
}

func TestSettingsPutRejectsTraversalPath(t *testing.T) {
	d := &fakeServiceDocker{}
	h, _ := newTestRouter(t, d, &fakeResticEngine{})
	body := `{"containersPath":"../../etc","vmsPath":"backups/v","flashPath":"backups/f",
		"containersSchedule":"off","vmsSchedule":"off","flashSchedule":"off"}`
	w, m := doJSON(t, h, http.MethodPut, "/api/settings", body)
	if w.Code != http.StatusOK {
		t.Fatalf("expected graceful 200, got %d", w.Code)
	}
	if m["ok"] != false {
		t.Fatalf("expected ok:false for traversal path, got %v", m)
	}
}

// TestSettingsConfigFieldsRoundTrip pins the settings DTO's config self-backup
// fields: a PUT carrying every config* field is persisted and comes back verbatim
// on the following GET (the JSON DTO round-trips them both directions, like flash).
func TestSettingsConfigFieldsRoundTrip(t *testing.T) {
	d := &fakeServiceDocker{}
	h, _ := newTestRouter(t, d, &fakeResticEngine{})

	body := `{
		"containersPath": "backups/c",
		"vmsPath": "backups/v",
		"flashPath": "backups/f",
		"containersSchedule": "off",
		"vmsSchedule": "off",
		"flashSchedule": "off",
		"configEnabled": true,
		"configPath": "backups/config",
		"configSchedule": "daily 03:30",
		"configOffsite": "rest:http://192.168.1.2:8000/config",
		"configOffsiteSchedule": "weekly Sun 04:00",
		"configOffsiteImmutable": true
	}`
	w, m := doJSON(t, h, http.MethodPut, "/api/settings", body)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("put status=%d body=%s", w.Code, w.Body.String())
	}

	w, m = doJSON(t, h, http.MethodGet, "/api/settings", "")
	if w.Code != http.StatusOK {
		t.Fatalf("get status=%d", w.Code)
	}
	settings, ok := m["settings"].(map[string]any)
	if !ok {
		t.Fatalf("settings missing or not nested: %v", m)
	}
	for k, want := range map[string]any{
		"configEnabled":          true,
		"configPath":             "backups/config",
		"configSchedule":         "daily 03:30",
		"configOffsite":          "rest:http://192.168.1.2:8000/config",
		"configOffsiteSchedule":  "weekly Sun 04:00",
		"configOffsiteImmutable": true,
	} {
		if settings[k] != want {
			t.Fatalf("%s not round-tripped: got %v, want %v", k, settings[k], want)
		}
	}
}

// TestSettingsFilesFieldsRoundTrip pins the settings DTO's files-domain fields:
// a PUT carrying every files* field is persisted and comes back verbatim on the
// following GET (the JSON DTO round-trips them both directions, like config).
func TestSettingsFilesFieldsRoundTrip(t *testing.T) {
	d := &fakeServiceDocker{}
	h, _ := newTestRouter(t, d, &fakeResticEngine{})

	body := `{
		"containersPath": "backups/c",
		"vmsPath": "backups/v",
		"flashPath": "backups/f",
		"containersSchedule": "off",
		"vmsSchedule": "off",
		"flashSchedule": "off",
		"filesEnabled": true,
		"filesPath": "backups/files",
		"filesSchedule": "daily 03:00",
		"filesOffsite": "rest:http://192.168.1.2:8000/files",
		"filesOffsiteSchedule": "weekly Sun 05:00",
		"filesOffsiteImmutable": true
	}`
	w, m := doJSON(t, h, http.MethodPut, "/api/settings", body)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("put status=%d body=%s", w.Code, w.Body.String())
	}

	w, m = doJSON(t, h, http.MethodGet, "/api/settings", "")
	if w.Code != http.StatusOK {
		t.Fatalf("get status=%d", w.Code)
	}
	settings, ok := m["settings"].(map[string]any)
	if !ok {
		t.Fatalf("settings missing or not nested: %v", m)
	}
	for k, want := range map[string]any{
		"filesEnabled":          true,
		"filesPath":             "backups/files",
		"filesSchedule":         "daily 03:00",
		"filesOffsite":          "rest:http://192.168.1.2:8000/files",
		"filesOffsiteSchedule":  "weekly Sun 05:00",
		"filesOffsiteImmutable": true,
	} {
		if settings[k] != want {
			t.Fatalf("%s not round-tripped: got %v, want %v", k, settings[k], want)
		}
	}
}

// TestSettingsFilesImmutableRetentionWarning pins that the immutable-vs-offsite-
// retention note also fires when only the files domain is flagged append-only
// (the condition must include FilesOffsiteImmutable).
func TestSettingsFilesImmutableRetentionWarning(t *testing.T) {
	d := &fakeServiceDocker{}
	h, _ := newTestRouter(t, d, &fakeResticEngine{})

	body := `{
		"containersPath": "backups/c",
		"vmsPath": "backups/v",
		"flashPath": "backups/f",
		"containersSchedule": "off",
		"vmsSchedule": "off",
		"flashSchedule": "off",
		"filesOffsite": "rest:http://192.168.1.2:8000/files",
		"filesOffsiteImmutable": true,
		"offsiteRetentionKeepDaily": 14
	}`
	w, m := doJSON(t, h, http.MethodPut, "/api/settings", body)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("put status=%d body=%s", w.Code, w.Body.String())
	}
	notes, ok := m["notes"].([]any)
	if !ok || len(notes) == 0 {
		t.Fatalf("expected the append-only note for a files-only immutable flag, got %v", m)
	}
}

// TestSettingsEverythingFieldsRoundTrip pins the settings DTO's "Backup
// Everything" fields (Task 5 of the backup-everything plan,
// the design notes): a PUT carrying
// everythingSchedule/everythingPreHook/everythingPostHook is persisted and
// comes back verbatim on the following GET — the same round-trip contract as
// every other domain's fields (see TestSettingsConfigFieldsRoundTrip/
// TestSettingsFilesFieldsRoundTrip).
func TestSettingsEverythingFieldsRoundTrip(t *testing.T) {
	d := &fakeServiceDocker{}
	h, _ := newTestRouter(t, d, &fakeResticEngine{})

	body := `{
		"containersPath": "backups/c",
		"vmsPath": "backups/v",
		"flashPath": "backups/f",
		"containersSchedule": "off",
		"vmsSchedule": "off",
		"flashSchedule": "off",
		"everythingSchedule": "daily 04:00",
		"everythingPreHook": "echo pre",
		"everythingPostHook": "curl -fsS https://hc-ping.com/test-uuid"
	}`
	w, m := doJSON(t, h, http.MethodPut, "/api/settings", body)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("put status=%d body=%s", w.Code, w.Body.String())
	}

	w, m = doJSON(t, h, http.MethodGet, "/api/settings", "")
	if w.Code != http.StatusOK {
		t.Fatalf("get status=%d", w.Code)
	}
	settings, ok := m["settings"].(map[string]any)
	if !ok {
		t.Fatalf("settings missing or not nested: %v", m)
	}
	if settings["everythingSchedule"] != "daily 04:00" {
		t.Fatalf("everythingSchedule not round-tripped: got %v", settings["everythingSchedule"])
	}
	// The hooks deliberately do NOT round-trip. A hook's whole value is often
	// the secret (this test's own post-hook is a healthchecks.io UUID), and
	// with no login password set authGate is a pass-through, so echoing them
	// handed them to any host on the LAN. The GET reports presence instead.
	for _, k := range []string{"everythingPreHook", "everythingPostHook"} {
		if settings[k] != "" {
			t.Fatalf("%s must never be echoed, got %v", k, settings[k])
		}
	}
	for _, k := range []string{"everythingPreHookSet", "everythingPostHookSet"} {
		if settings[k] != true {
			t.Fatalf("%s must report the stored hook, got %v", k, settings[k])
		}
	}

	// A blank hook on PUT keeps the stored command: every tab's baseline
	// submits blanks, so taking them at face value would erase a hook on the
	// next save of an unrelated card.
	w, m = doJSON(t, h, http.MethodPut, "/api/settings", `{"containersPath":"backups/c","everythingSchedule":"daily 04:00"}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("blank-hook put status=%d body=%s", w.Code, w.Body.String())
	}
	_, m = doJSON(t, h, http.MethodGet, "/api/settings", "")
	settings, _ = m["settings"].(map[string]any)
	if settings["everythingPreHookSet"] != true || settings["everythingPostHookSet"] != true {
		t.Fatalf("a blank hook must keep the stored one, got pre=%v post=%v",
			settings["everythingPreHookSet"], settings["everythingPostHookSet"])
	}

	// …and the Clear flag is the one way to actually remove one, so a set hook
	// cannot become undeletable.
	w, m = doJSON(t, h, http.MethodPut, "/api/settings",
		`{"containersPath":"backups/c","everythingSchedule":"daily 04:00","everythingPreHookClear":true}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("clear put status=%d body=%s", w.Code, w.Body.String())
	}
	_, m = doJSON(t, h, http.MethodGet, "/api/settings", "")
	settings, _ = m["settings"].(map[string]any)
	if settings["everythingPreHookSet"] != false {
		t.Fatalf("the pre-hook should be gone after a clear, got set=%v", settings["everythingPreHookSet"])
	}
	if settings["everythingPostHookSet"] != true {
		t.Fatalf("clearing the pre-hook must not touch the post-hook, got set=%v", settings["everythingPostHookSet"])
	}
}

// TestSettingsPutRejectsBadEverythingCadence mirrors
// TestSettingsPutRejectsBadCadence for the new EverythingSchedule field: an
// invalid cadence is rejected with ok:false at save time, exactly like every
// other domain's schedule.
func TestSettingsPutRejectsBadEverythingCadence(t *testing.T) {
	d := &fakeServiceDocker{}
	h, _ := newTestRouter(t, d, &fakeResticEngine{})
	body := `{"containersPath":"backups/c","vmsPath":"backups/v","flashPath":"backups/f",
		"containersSchedule":"off","vmsSchedule":"off","flashSchedule":"off",
		"everythingSchedule":"daily 99:99"}`
	w, m := doJSON(t, h, http.MethodPut, "/api/settings", body)
	if w.Code != http.StatusOK {
		t.Fatalf("expected graceful 200, got %d", w.Code)
	}
	if m["ok"] != false {
		t.Fatalf("expected ok:false for bad everything cadence, got %v", m)
	}
}

// TestSettingsEverythingScheduleAllowsEveryN proves EverythingSchedule was
// added to the cadence-validation loop that ALLOWS 'everyN' (the due-gate is
// wired via LastEverythingPass, matching the five domain schedules), NOT the
// separate loop that rejects 'everyN' for the off-site/
// drills/tamper/digest schedules — the design spec's explicit call-out
// ("Settings / API surface" section of the design notes
// ). Without this, a save would fail
// with "this schedule does not support 'everyN'".
func TestSettingsEverythingScheduleAllowsEveryN(t *testing.T) {
	d := &fakeServiceDocker{}
	h, _ := newTestRouter(t, d, &fakeResticEngine{})
	body := `{"containersPath":"backups/c","vmsPath":"backups/v","flashPath":"backups/f",
		"containersSchedule":"off","vmsSchedule":"off","flashSchedule":"off",
		"everythingSchedule":"everyN 3 04:00"}`
	w, m := doJSON(t, h, http.MethodPut, "/api/settings", body)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("everyN must be accepted for everythingSchedule, got status=%d body=%v", w.Code, m)
	}
}

// TestSettingsEveryNSplitPinned pins WHICH schedules accept "everyN" and which
// refuse it, field by field, so the split can never silently invert (#166).
//
// The split is not arbitrary — it is exactly "can this job answer WHEN IT LAST
// RAN?", because an everyN cadence is a daily cron trigger plus a due-gate that
// asks precisely that. The five domain schedules answer it from their own
// due-gate queries (schedule.ContainersDueGate and friends for the multi-item
// ones, LastSuccessfulFlash/ConfigBackup for the singletons) and Backup
// Everything from LastEverythingPass. The drills, tamper-test and digest passes answer it
// from schedule_job_runs (migration v89), recorded by the pass itself and read
// back through the scheduler's SetJobRunStore — which is what moved them into the
// accepted half. The five OFF-SITE replication schedules still have no such fact,
// so an everyN cadence there would silently degrade into firing daily.
//
// This table changed direction once already, which is why it is worth keeping
// sharp in BOTH halves. BaukeZwart reported that the picker offered "Every N
// days" on the drills card and the save then refused it; the first fix withheld
// the mode in the picker, and the fix that superseded it gave those three jobs a
// real last-run record instead, so the cadence is honoured rather than hidden.
// The frontend half of the same contract is CadenceBuilder.dom.test.tsx.
func TestSettingsEveryNSplitPinned(t *testing.T) {
	// The everyN cadence from the report, sent one schedule field at a time.
	const everyN = "everyN 3 04:00"

	accepted := []string{
		"containersSchedule", "vmsSchedule", "flashSchedule", "configSchedule", "filesSchedule",
		"everythingSchedule",
		// #166: these three enforce the interval via schedule_job_runs now.
		"drillsSchedule", "tamperTestSchedule", "digestSchedule",
	}
	rejected := []string{
		"containersOffsiteSchedule", "vmsOffsiteSchedule", "flashOffsiteSchedule",
		"configOffsiteSchedule", "filesOffsiteSchedule",
	}

	// put sends a settings save with exactly ONE schedule field set to everyN,
	// every other cadence left at its default, mirroring a single card's edit
	// arriving inside the full-object PUT the UI performs.
	put := func(t *testing.T, field string) map[string]any {
		t.Helper()
		h, _ := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
		body := fmt.Sprintf(`{"containersPath":"backups/c","vmsPath":"backups/v","flashPath":"backups/f",
			"containersSchedule":"off","vmsSchedule":"off","flashSchedule":"off",
			%q:%q}`, field, everyN)
		w, m := doJSON(t, h, http.MethodPut, "/api/settings", body)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: expected a graceful 200 envelope, got %d", field, w.Code)
		}
		return m
	}

	for _, field := range accepted {
		t.Run("accepted/"+field, func(t *testing.T) {
			if m := put(t, field); m["ok"] != true {
				t.Fatalf("%s must accept %q (it has a last-run gate), got %v", field, everyN, m)
			}
		})
	}

	for _, field := range rejected {
		t.Run("rejected/"+field, func(t *testing.T) {
			m := put(t, field)
			if m["ok"] != false {
				t.Fatalf("%s must reject %q (no last-run gate — it would fire daily), got %v", field, everyN, m)
			}
			errMsg, _ := m["error"].(string)
			if !strings.Contains(errMsg, "does not support 'everyN'") {
				t.Fatalf("%s: want the everyN guidance error, got %q", field, errMsg)
			}
		})
	}
}

// TestCheckFilesDomainAccepted pins that POST /api/check/files reaches the
// service (the domain switch no longer 400s "unknown domain"): with no files
// repo initialised yet it reports the friendly not-yet error instead.
func TestCheckFilesDomainAccepted(t *testing.T) {
	h, _ := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
	w, m := doJSON(t, h, http.MethodPost, "/api/check/files", "")
	if w.Code != http.StatusOK {
		t.Fatalf("POST /api/check/files must not 400 anymore, got %d body=%s", w.Code, w.Body.String())
	}
	errMsg, _ := m["error"].(string)
	if strings.Contains(errMsg, "unknown domain") {
		t.Fatalf("files must be an accepted check domain, got error %q", errMsg)
	}
	if m["ok"] != false || !strings.Contains(errMsg, "no backups to verify yet") {
		t.Fatalf("expected the friendly no-repo-yet error, got %v", m)
	}
}

// TestRunsAttributesFileSetRuns pins /api/runs' target_id resolution for the
// files domain: a run recorded against a file set's id comes back with the
// set's name and domain "files" (the dashboard run history shows WHICH set).
func TestRunsAttributesFileSetRuns(t *testing.T) {
	h, st := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
	fs, err := st.CreateFileSet(store.FileSet{Name: "docs", Path: "data/docs"})
	if err != nil {
		t.Fatal(err)
	}
	runID, err := st.StartRun(fs.ID, "backup")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.FinishRun(runID, "success", "deadbeef12345678", 1024, ""); err != nil {
		t.Fatal(err)
	}

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/runs", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Runs []struct {
			Target string `json:"target"`
			Domain string `json:"domain"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v (%s)", err, w.Body.String())
	}
	if len(resp.Runs) != 1 {
		t.Fatalf("expected 1 run, got %d", len(resp.Runs))
	}
	if resp.Runs[0].Target != "docs" || resp.Runs[0].Domain != "files" {
		t.Fatalf("file-set run not attributed: target=%q domain=%q, want docs/files",
			resp.Runs[0].Target, resp.Runs[0].Domain)
	}
}

// A link to one run opens the dashboard log on it, so /api/runs?run= has to
// include that run even when it is older than the window the log loads.
func TestRunsIncludeALinkedRunOutsideTheWindow(t *testing.T) {
	h, st := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
	fs, err := st.CreateFileSet(store.FileSet{Name: "docs", Path: "data/docs"})
	if err != nil {
		t.Fatal(err)
	}
	all := map[string]bool{}
	for range 501 {
		id, sErr := st.StartRun(fs.ID, "backup")
		if sErr != nil {
			t.Fatal(sErr)
		}
		if fErr := st.FinishRun(id, "success", "", 0, ""); fErr != nil {
			t.Fatal(fErr)
		}
		all[id] = true
	}

	listed := func(query string) map[string]bool {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/runs"+query, nil))
		var resp struct {
			Runs []struct {
				ID string `json:"id"`
			} `json:"runs"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v (%s)", err, w.Body.String())
		}
		ids := map[string]bool{}
		for _, r := range resp.Runs {
			ids[r.ID] = true
		}
		return ids
	}

	window := listed("")
	if len(window) != 500 {
		t.Fatalf("the log window holds %d runs, want 500", len(window))
	}
	var outside string
	for id := range all {
		if !window[id] {
			outside = id
		}
	}
	if got := listed("?run=" + outside); len(got) != 501 || !got[outside] {
		t.Fatalf("with ?run the list holds %d runs and the linked one: %v", len(got), got[outside])
	}
	if got := listed("?run=nosuchrun"); len(got) != 500 {
		t.Fatalf("an unknown run changed the list to %d runs", len(got))
	}
}

// TestSettingsPruneImageAfterUpdateRoundTrip guards the /api/settings wire boundary
// for the #56 image-prune toggle: the strict decoder rejects unknown fields, so the
// field must be in settingsView (PUT) and mapped by toView (GET). Regression test for
// the DTO omission that made the Save button always error and the toggle unreachable.
func TestSettingsPruneImageAfterUpdateRoundTrip(t *testing.T) {
	d := &fakeServiceDocker{}
	h, _ := newTestRouter(t, d, &fakeResticEngine{})

	body := `{
		"containersPath": "backups/c",
		"vmsPath": "backups/v",
		"flashPath": "backups/f",
		"containersSchedule": "off",
		"vmsSchedule": "off",
		"flashSchedule": "off",
		"pruneImageAfterUpdate": true
	}`
	w, m := doJSON(t, h, http.MethodPut, "/api/settings", body)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("put status=%d body=%s", w.Code, w.Body.String())
	}
	w, m = doJSON(t, h, http.MethodGet, "/api/settings", "")
	if w.Code != http.StatusOK {
		t.Fatalf("get status=%d", w.Code)
	}
	settings, ok := m["settings"].(map[string]any)
	if !ok {
		t.Fatalf("settings missing or not nested: %v", m)
	}
	if settings["pruneImageAfterUpdate"] != true {
		t.Fatalf("pruneImageAfterUpdate not round-tripped: got %v", settings["pruneImageAfterUpdate"])
	}
}

// TestSettingsCatchUpAndWatchdogRoundTrip guards the /api/settings wire boundary
// for the anacron catch-up + overdue-watchdog toggles: the strict PUT decoder
// rejects unknown fields, so both must be in settingsView (PUT) and mapped by
// toView (GET). Opposite values prove each is decoded and persisted (not just
// echoing the DB defaults, which are both ON).
func TestSettingsCatchUpAndWatchdogRoundTrip(t *testing.T) {
	d := &fakeServiceDocker{}
	h, _ := newTestRouter(t, d, &fakeResticEngine{})

	body := `{
		"containersPath": "backups/c",
		"vmsPath": "backups/v",
		"flashPath": "backups/f",
		"containersSchedule": "off",
		"vmsSchedule": "off",
		"flashSchedule": "off",
		"catchUpMissed": false,
		"watchdogEnabled": true
	}`
	w, m := doJSON(t, h, http.MethodPut, "/api/settings", body)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("put status=%d body=%s", w.Code, w.Body.String())
	}
	w, m = doJSON(t, h, http.MethodGet, "/api/settings", "")
	if w.Code != http.StatusOK {
		t.Fatalf("get status=%d", w.Code)
	}
	settings, ok := m["settings"].(map[string]any)
	if !ok {
		t.Fatalf("settings missing or not nested: %v", m)
	}
	if settings["catchUpMissed"] != false {
		t.Fatalf("catchUpMissed not round-tripped: got %v", settings["catchUpMissed"])
	}
	if settings["watchdogEnabled"] != true {
		t.Fatalf("watchdogEnabled not round-tripped: got %v", settings["watchdogEnabled"])
	}
}

// TestSettingsRestartHealthWaitRoundTrip guards the /api/settings wire boundary
// for the health-gated ordered restart toggle + timeout (#119). The strict PUT
// decoder rejects unknown fields, so restartHealthWait / restartHealthTimeoutSec
// must live in settingsView (PUT) and be mapped by toView (GET). The default is
// ON with a 120s timeout, so opposite/other values prove real decode+persist.
func TestSettingsRestartHealthWaitRoundTrip(t *testing.T) {
	d := &fakeServiceDocker{}
	h, _ := newTestRouter(t, d, &fakeResticEngine{})

	body := `{
		"containersPath": "backups/c",
		"vmsPath": "backups/v",
		"flashPath": "backups/f",
		"containersSchedule": "off",
		"vmsSchedule": "off",
		"flashSchedule": "off",
		"restartHealthWait": false,
		"restartHealthTimeoutSec": 45
	}`
	w, m := doJSON(t, h, http.MethodPut, "/api/settings", body)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("put status=%d body=%s", w.Code, w.Body.String())
	}
	w, m = doJSON(t, h, http.MethodGet, "/api/settings", "")
	if w.Code != http.StatusOK {
		t.Fatalf("get status=%d", w.Code)
	}
	settings, ok := m["settings"].(map[string]any)
	if !ok {
		t.Fatalf("settings missing or not nested: %v", m)
	}
	if settings["restartHealthWait"] != false {
		t.Fatalf("restartHealthWait not round-tripped: got %v", settings["restartHealthWait"])
	}
	if settings["restartHealthTimeoutSec"] != float64(45) {
		t.Fatalf("restartHealthTimeoutSec not round-tripped: got %v", settings["restartHealthTimeoutSec"])
	}
}

// TestNotifyChannelsRoundTrip guards the /api/notify wire boundary: a channel
// list goes in, comes back with its addresses as typed and its secrets as the
// placeholder, and the placeholder sent back keeps the secret.
func TestNotifyChannelsRoundTrip(t *testing.T) {
	h, _, svc := newTestRouterSvc(t, &fakeServiceDocker{}, &fakeResticEngine{})

	body := `{"channels":[
		{"id":"apprise","kind":"apprise","enabled":true,"on":"failure","apprise":{"url":"http://apprise:8000/notify","urls":["tgram://bot/chat"],"tags":"backups"}},
		{"id":"phone","kind":"ntfy","enabled":true,"on":"always","ntfy":{"url":"https://ntfy.example/vault","token":"tk_secret"}}
	],"scheduledSummary":true,"notifyOnUpdate":false}`
	w, m := doJSON(t, h, http.MethodPost, "/api/notify", body)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("post status=%d body=%s", w.Code, w.Body.String())
	}
	w, _ = doJSON(t, h, http.MethodGet, "/api/notify", "")
	var got struct {
		Notify notify.Config `json:"notify"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	c := got.Notify
	if len(c.Channels) != 2 || !c.ScheduledSummary {
		t.Fatalf("read back %+v", c)
	}
	if a := c.Channels[0].Apprise; a == nil || a.URL != "http://apprise:8000/notify" || len(a.URLs) != 1 || a.Tags != "backups" {
		t.Fatalf("apprise read back as %+v", a)
	}
	if n := c.Channels[1].Ntfy; n == nil || n.Token != "********" {
		t.Fatalf("the ntfy token reached the browser: %+v", n)
	}

	echo, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if w, m := doJSON(t, h, http.MethodPost, "/api/notify", string(echo)); w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("posting the form back: status=%d body=%s", w.Code, w.Body.String())
	}
	stored, err := svc.NotifyConfig()
	if err != nil || stored.Channels[1].Ntfy.Token != "tk_secret" {
		t.Fatalf("the placeholder lost the token: %+v (%v)", stored.Channels[1].Ntfy, err)
	}
}

// TestNotifyRejectsUnknownField pins the strict decoding of both POST routes. A
// misspelled key would otherwise be dropped in silence, and a channel the user
// switched off could come back on.
func TestNotifyRejectsUnknownField(t *testing.T) {
	h, _, svc := newTestRouterSvc(t, &fakeServiceDocker{}, &fakeResticEngine{})

	for path, body := range map[string]string{
		"/api/notify":      `{"channels":[{"id":"hook","kind":"webhook","enabld":false,"webhook":{"url":"https://hooks.example/in"}}]}`,
		"/api/notify/test": `{"channel":{"id":"hook","kind":"webhook","enabld":false,"webhook":{"url":"https://hooks.example/in"}}}`,
	} {
		w, m := doJSON(t, h, http.MethodPost, path, body)
		if w.Code == http.StatusOK && m["ok"] == true {
			t.Fatalf("POST %s accepted an unknown field: status=%d body=%s", path, w.Code, w.Body.String())
		}
	}
	if w, m := doJSON(t, h, http.MethodPost, "/api/notify", `{"on":"failure","webhookUrl":"https://hooks.example/in"}`); w.Code == http.StatusOK && m["ok"] == true {
		t.Fatalf("the form of before channels was accepted: %s", w.Body.String())
	}

	stored, err := svc.NotifyConfig()
	if err != nil || len(stored.Channels) != 0 {
		t.Fatalf("a refused body was stored anyway: %+v (%v)", stored, err)
	}
}

// TestNotifyNamesTheProblemsOfARefusedChannel lets the card put each problem at
// its field.
func TestNotifyNamesTheProblemsOfARefusedChannel(t *testing.T) {
	h, _ := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
	w, m := doJSON(t, h, http.MethodPost, "/api/notify", `{"channels":[{"id":"hook","kind":"webhook","enabled":true,"webhook":{"url":"ftp://hooks.example/in"}}]}`)
	problems, _ := m["problems"].([]any)
	if w.Code != http.StatusOK || m["ok"] != false || len(problems) == 0 {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if p, _ := problems[0].(map[string]any); p["code"] != "bad_url" || p["field"] != "webhook.url" {
		t.Fatalf("problem = %v", problems[0])
	}
}

// TestStatsCarriesForecast pins the /api/stats payload extension: the response
// always carries the "forecast" key (null when nothing could be determined —
// here: no samples and no statfs-able repo dir), so the Storage card's future
// consumer has a stable shape to bind to.
func TestStatsCarriesForecast(t *testing.T) {
	h, _ := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})

	w, m := doJSON(t, h, http.MethodGet, "/api/stats?domain=containers", "")
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if _, present := m["forecast"]; !present {
		t.Fatalf("stats response must carry the forecast key, got %v", m)
	}
}

// TestRestoreConfigHandlerStagesAndAutoRestarts drives POST /api/config/restore
// end-to-end over the real service + fakes: the restore is staged (staged:true)
// and, because the self container name resolves, the response reports an
// auto-restart was scheduled (autoRestart:true — the SPA then waits for the app
// to come back rather than telling the user to restart manually).
func TestRestoreConfigHandlerStagesAndAutoRestarts(t *testing.T) {
	skipStagingOnWindows(t)
	t.Setenv("BOMBVAULT_SELF_CONTAINER", "") // ignore any ambient override; resolve via docker.Self
	d := &fakeServiceDocker{selfName: "BombVault"}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222"}}}
	h, st, _ := newTestRouterSvc(t, d, eng)
	eng.stageFrom = st

	s, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	s.ConfigEnabled = true
	s.ConfigPath = "backups/config"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}

	w, m := doJSON(t, h, http.MethodPost, "/api/config/restore", `{"source":"local","snapshot":"latest"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if m["ok"] != true || m["staged"] != true {
		t.Fatalf("expected ok:true, staged:true, got %v", m)
	}
	if m["autoRestart"] != true {
		t.Fatalf("expected autoRestart:true when the self container is known, got %v", m["autoRestart"])
	}
}

// TestRestoreConfigHandlerManualRestartWhenSelfUnknown pins the fallback: when the
// own-container name can't be resolved (Docker unreachable / not in a container),
// the restore is still staged but autoRestart:false — the SPA then instructs the
// user to restart the BombVault container manually to apply the restore.
func TestRestoreConfigHandlerManualRestartWhenSelfUnknown(t *testing.T) {
	skipStagingOnWindows(t)
	t.Setenv("BOMBVAULT_SELF_CONTAINER", "") // no ambient override; docker.Self returns "" below
	d := &fakeServiceDocker{selfName: ""}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222"}}}
	h, st, _ := newTestRouterSvc(t, d, eng)
	eng.stageFrom = st

	s, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	s.ConfigPath = "backups/config"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}

	w, m := doJSON(t, h, http.MethodPost, "/api/config/restore", `{"source":"local","snapshot":"latest"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if m["ok"] != true || m["staged"] != true {
		t.Fatalf("expected ok:true, staged:true, got %v", m)
	}
	if m["autoRestart"] != false {
		t.Fatalf("expected autoRestart:false when the self container is unknown, got %v", m["autoRestart"])
	}
}

func TestSpike(t *testing.T) {
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{{Name: "plex"}}}
	// Inject a single stub probe so the test does not depend on a real restic.
	h := newSpikeRouter(t, d)
	w, m := doJSON(t, h, http.MethodPost, "/api/spike", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	checks, _ := m["checks"].([]any)
	if len(checks) == 0 {
		t.Fatalf("expected spike checks, got %v", m)
	}
}

// ---------------------------------------------------------------------------
// VM handler tests
// ---------------------------------------------------------------------------

func TestListVMsEmpty(t *testing.T) {
	h, _ := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
	w, m := doJSON(t, h, http.MethodGet, "/api/vms", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	if m["ok"] != true {
		t.Fatalf("expected ok, got %v", m)
	}
	vms, ok := m["vms"].([]any)
	if !ok {
		t.Fatalf("vms field missing or wrong type: %v", m)
	}
	if len(vms) != 0 {
		t.Fatalf("expected empty vms slice, got %v", vms)
	}
}

func TestListVMsWithEntry(t *testing.T) {
	h, st := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
	_, err := st.UpsertVMTarget(store.VMTarget{
		Name:   "win11",
		Method: "graceful",
	})
	if err != nil {
		t.Fatal(err)
	}

	w, m := doJSON(t, h, http.MethodGet, "/api/vms", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	vms, ok := m["vms"].([]any)
	if !ok || len(vms) != 1 {
		t.Fatalf("expected 1 vm, got %v", m)
	}
	vm := vms[0].(map[string]any)
	if vm["name"] != "win11" {
		t.Fatalf("unexpected vm name: %v", vm)
	}
	// libvirtName must be present in the JSON contract and equal to name here
	// (no friendly-name platform in play) — the frontend action call sites key
	// off this field, never off the display "name".
	if vm["libvirtName"] != "win11" {
		t.Fatalf("unexpected vm libvirtName: %v", vm)
	}
}

func TestBackupVMHandlerReturnsOK(t *testing.T) {
	h, _, svc := newTestRouterSvc(t, &fakeServiceDocker{}, &fakeResticEngine{})
	// The VM backup is now ASYNC: the handler accepts the job and returns
	// immediately; the actual backup (which fails in the background here, since
	// the fake VM has no disks) runs detached.
	w, m := doJSON(t, h, http.MethodPost, "/api/vms/win11/backup", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	if m["ok"] != true || m["started"] != true {
		t.Fatalf("expected the job to be accepted (ok:true, started:true), got %v", m)
	}
	// Wait for the detached goroutine so it can't outlive the test and touch a
	// closed store.
	waitForBackupDone(t, svc)
}

func TestSnapshotsVMHandlerEmpty(t *testing.T) {
	h, _ := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
	// vmsPath not configured → expect ok:false error, not a panic.
	w, m := doJSON(t, h, http.MethodGet, "/api/vms/win11/snapshots", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	if m["ok"] == nil {
		t.Fatalf("missing ok field: %v", m)
	}
}

func TestRestoreVMHandlerRequiresConfirm(t *testing.T) {
	h, _ := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
	w, m := doJSON(t, h, http.MethodPost, "/api/vms/win11/restore",
		`{"snapshotId":"abc123def456","confirm":false}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	if m["ok"] != false {
		t.Fatalf("expected ok:false (not confirmed), got %v", m)
	}
}

func TestPatchVMHandlerMethod(t *testing.T) {
	h, st := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
	_, err := st.UpsertVMTarget(store.VMTarget{Name: "win11", Method: "graceful"})
	if err != nil {
		t.Fatal(err)
	}
	w, m := doJSON(t, h, http.MethodPatch, "/api/vms/win11",
		`{"method":"graceful"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	if m["ok"] != true {
		t.Fatalf("expected ok, got %v", m)
	}
}

func TestPatchVMHandlerInclude(t *testing.T) {
	h, st := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
	_, err := st.UpsertVMTarget(store.VMTarget{Name: "ubuntu", Method: "graceful"})
	if err != nil {
		t.Fatal(err)
	}
	w, m := doJSON(t, h, http.MethodPatch, "/api/vms/ubuntu",
		`{"includeInSchedule":true}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	if m["ok"] != true {
		t.Fatalf("expected ok, got %v", m)
	}
	tg, err := st.GetVMTargetByName("ubuntu")
	if err != nil {
		t.Fatal(err)
	}
	if !tg.IncludeInSchedule {
		t.Fatal("include flag not persisted")
	}
}

func newSpikeRouter(t *testing.T, d *fakeServiceDocker) http.Handler {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	sched := schedule.New(func(string) error { return nil }, st.ListTargets)
	probes := []spike.Probe{
		{Name: "stub", Fn: func(spike.Deps) (string, error) { return "ok", nil }},
	}
	h := api.NewHandler(cfg, st, d, svc, sched, probes)
	return h.Router()
}

func TestRuns(t *testing.T) {
	d := &fakeServiceDocker{inspect: model.Inspect{Name: "/plex", Image: "plex:latest"}}
	h, st, svc := newTestRouterSvc(t, d, &fakeResticEngine{})
	// Drive one backup so a run exists. It's async now, so wait for it to record.
	doJSON(t, h, http.MethodPost, "/api/containers/plex/backup", "")
	waitForBackupRun(t, st)
	waitForBackupDone(t, svc)
	w, m := doJSON(t, h, http.MethodGet, "/api/runs", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	runs, _ := m["runs"].([]any)
	if len(runs) == 0 {
		t.Fatalf("expected at least one run, got %v", m)
	}
}

// TestScheduleNext verifies GET /api/schedule/next reaches the wired
// *schedule.Scheduler and returns its upcoming fire times wrapped in the same
// {"ok":...} envelope every other GET endpoint uses (under "runs") — the
// dashboard activity log's api.ts client (getScheduleNext) unwraps it the same
// way as every other list endpoint.
func TestScheduleNext(t *testing.T) {
	d := &fakeServiceDocker{}
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	sched := schedule.New(func(string) error { return nil }, st.ListTargets)
	if err := sched.Reload(store.Settings{ContainersEnabled: true, ContainersSchedule: "daily 03:00"}); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	sched.Start()
	defer sched.Stop()

	h := api.NewHandler(cfg, st, d, svc, sched, spike.DefaultProbes()).Router()

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/schedule/next", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}

	var got struct {
		OK   bool `json:"ok"`
		Runs []struct {
			Job    string    `json:"job"`
			Domain string    `json:"domain"`
			Next   time.Time `json:"next"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v (%s)", err, w.Body.String())
	}
	if !got.OK {
		t.Fatalf("expected ok=true, got %+v", got)
	}
	if len(got.Runs) != 1 {
		t.Fatalf("expected exactly 1 entry, got %d: %+v", len(got.Runs), got.Runs)
	}
	if got.Runs[0].Job != "backup" || got.Runs[0].Domain != "containers" {
		t.Fatalf("expected job=backup domain=containers, got %+v", got.Runs[0])
	}
	if !got.Runs[0].Next.After(time.Now()) {
		t.Fatalf("expected Next in the future, got %v", got.Runs[0].Next)
	}
}

// ---------------------------------------------------------------------------
// Browse handler tests
// ---------------------------------------------------------------------------

// newBrowseRouter builds a minimal router whose HostMountRoot points to
// the supplied temp dir, making it easy to test the browse handler in isolation.
func newBrowseRouter(t *testing.T, mountRoot string) http.Handler {
	t.Helper()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: t.TempDir(), HostMountRoot: mountRoot}
	st := newMemStore(t)
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	sched := schedule.New(func(string) error { return nil }, st.ListTargets)
	h := api.NewHandler(cfg, st, &fakeServiceDocker{}, svc, sched, spike.DefaultProbes())
	return h.Router()
}

func TestBrowseListsMountRoot(t *testing.T) {
	root := t.TempDir()
	// Create some subdirectories in the mount root.
	for _, d := range []string{"appdata", "downloads", "media"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// Also create a file (must NOT appear in results) and a hidden dir.
	if err := os.WriteFile(filepath.Join(root, "readme.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".hidden"), 0o700); err != nil {
		t.Fatal(err)
	}

	h := newBrowseRouter(t, root)
	w, m := doJSON(t, h, http.MethodGet, "/api/browse", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	if m["ok"] != true {
		t.Fatalf("expected ok:true, got %v", m)
	}
	dirsRaw, _ := m["dirs"].([]any)
	names := make([]string, 0, len(dirsRaw))
	for _, d := range dirsRaw {
		dm, _ := d.(map[string]any)
		names = append(names, dm["name"].(string))
	}
	// Should contain the three dirs but not the file or the hidden dir.
	if len(names) != 3 {
		t.Fatalf("expected 3 dirs, got %v", names)
	}
	for i, want := range []string{"appdata", "downloads", "media"} {
		if names[i] != want {
			t.Fatalf("dir[%d]: expected %q, got %q", i, want, names[i])
		}
	}
}

func TestBrowseListsSubpath(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "appdata", "plex"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "appdata", "sonarr"), 0o700); err != nil {
		t.Fatal(err)
	}

	h := newBrowseRouter(t, root)
	w, m := doJSON(t, h, http.MethodGet, "/api/browse?path=appdata", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	if m["ok"] != true {
		t.Fatalf("expected ok:true, got %v", m)
	}
	dirsRaw, _ := m["dirs"].([]any)
	if len(dirsRaw) != 2 {
		t.Fatalf("expected 2 dirs under appdata, got %v", dirsRaw)
	}
	// paths must be relative to mount root.
	first, _ := dirsRaw[0].(map[string]any)
	if first["path"] != "appdata/plex" {
		t.Fatalf("expected path 'appdata/plex', got %v", first["path"])
	}
}

func TestBrowseRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	h := newBrowseRouter(t, root)

	for _, bad := range []string{"../etc", "../../etc"} {
		w, m := doJSON(t, h, http.MethodGet, "/api/browse?path="+bad, "")
		if w.Code != http.StatusOK {
			t.Fatalf("expected graceful 200 for %q, got %d", bad, w.Code)
		}
		if m["ok"] != false {
			t.Fatalf("expected ok:false for traversal %q, got %v", bad, m)
		}
	}
}

func TestBrowseRejectsAbsolutePath(t *testing.T) {
	root := t.TempDir()
	h := newBrowseRouter(t, root)

	w, m := doJSON(t, h, http.MethodGet, "/api/browse?path=%2Fetc", "")
	if w.Code != http.StatusOK {
		t.Fatalf("expected graceful 200, got %d", w.Code)
	}
	if m["ok"] != false {
		t.Fatalf("expected ok:false for absolute path, got %v", m)
	}
}

func TestMkdirStaysInsideTheMountRootThroughALink(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	h := newBrowseRouter(t, root)
	if w, m := doJSON(t, h, http.MethodPost, "/api/browse/mkdir", `{"path":"","name":"backups"}`); w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("a plain new folder = %d %v", w.Code, m)
	}
	if err := os.Symlink(outside, filepath.Join(root, "away")); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	if _, m := doJSON(t, h, http.MethodPost, "/api/browse/mkdir", `{"path":"away","name":"n"}`); m["ok"] != false {
		t.Fatalf("a folder through a link out of the root = %v", m)
	}
	if _, err := os.Stat(filepath.Join(outside, "n")); !os.IsNotExist(err) {
		t.Fatalf("the folder was made outside the root: %v", err)
	}
}

// ensure context import is used (Router handlers run under request context).
var _ = context.Background

// ---------------------------------------------------------------------------
// Files endpoints (the files domain — named host folders backed up as file sets)
// ---------------------------------------------------------------------------

// newFilesTestRouter builds a router over a temp HostMountRoot with the files
// repo marker initialised (so snapshot listings reach the engine), a
// "data/docs" source folder to point sets at, and the given fake engine.
// Returns the router, the store, the service (for waitForBackupDone), and the
// mount root dir.
func newFilesTestRouter(t *testing.T, eng *fakeResticEngine) (http.Handler, *store.Repo, *api.Service, string) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	s.FilesPath = "backups/files"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "backups", "files")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "data", "docs"), 0o750); err != nil {
		t.Fatal(err)
	}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	sched := schedule.New(func(string) error { return nil }, st.ListTargets)
	h := api.NewHandler(cfg, st, &fakeServiceDocker{}, svc, sched, spike.DefaultProbes())
	return h.Router(), st, svc, dir
}

// fileSetRow mirrors the FileSetView JSON shape for list assertions.
type fileSetRow struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Path       string   `json:"path"`
	Excludes   []string `json:"excludes"`
	Enabled    bool     `json:"enabled"`
	LastBackup int64    `json:"lastBackup"`
	PathExists bool     `json:"pathExists"`
	// MaxFileSize is the set's size limit in bytes, 0 for none.
	MaxFileSize int64 `json:"maxFileSize"`
	// SelectedPaths is the set's tree selection served back by the view
	// (Phase 4 plan 02, D-03); absent for a set never touched by the tree
	// (the NULL legacy switch stays distinguishable from a written selection).
	SelectedPaths []string `json:"selectedPaths"`
}

// fileSetsOf decodes the GET /api/files list response.
func fileSetsOf(t *testing.T, h http.Handler) []fileSetRow {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/files", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET /api/files status = %d body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		OK       bool         `json:"ok"`
		FileSets []fileSetRow `json:"fileSets"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode list: %v (%s)", err, w.Body.String())
	}
	if !resp.OK {
		t.Fatalf("GET /api/files not ok: %s", w.Body.String())
	}
	return resp.FileSets
}

// TestFileSetCRUDRoundTrip pins the manage surface: create returns the new id;
// the list carries the full FileSetView shape (enabled-by-default, excludes
// round-trip, pathExists for a real folder); PATCH merges partial fields; and
// DELETE removes the set.
func TestFileSetCRUDRoundTrip(t *testing.T) {
	h, _, _, _ := newFilesTestRouter(t, &fakeResticEngine{})

	// Create.
	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"docs","path":"data/docs","excludes":["*.tmp"]}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("create failed: %d %v", w.Code, m)
	}
	id, _ := m["id"].(string)
	if id == "" {
		t.Fatalf("create must return the new set id, got %v", m)
	}

	// List: the full view row.
	sets := fileSetsOf(t, h)
	if len(sets) != 1 {
		t.Fatalf("expected 1 set, got %+v", sets)
	}
	got := sets[0]
	if got.ID != id || got.Name != "docs" || got.Path != "data/docs" {
		t.Fatalf("row = %+v", got)
	}
	if !got.Enabled {
		t.Fatal("a created set must be enabled by default")
	}
	if len(got.Excludes) != 1 || got.Excludes[0] != "*.tmp" {
		t.Fatalf("excludes did not round-trip: %+v", got.Excludes)
	}
	if !got.PathExists {
		t.Fatal("pathExists must be true for an existing source folder")
	}
	if got.LastBackup != 0 {
		t.Fatalf("lastBackup must be 0 before any backup, got %d", got.LastBackup)
	}

	// Patch: partial update must not reset the untouched fields.
	w, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, `{"enabled":false,"excludes":["*.log","cache"]}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("patch failed: %d %v", w.Code, m)
	}
	got = fileSetsOf(t, h)[0]
	if got.Enabled {
		t.Fatal("patch must disable the set")
	}
	if len(got.Excludes) != 2 || got.Excludes[0] != "*.log" {
		t.Fatalf("patched excludes = %+v", got.Excludes)
	}
	if got.Name != "docs" || got.Path != "data/docs" {
		t.Fatalf("patch must not clobber name/path: %+v", got)
	}

	// Delete.
	w, m = doJSON(t, h, http.MethodDelete, "/api/files/sets/"+id, "")
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("delete failed: %d %v", w.Code, m)
	}
	if left := fileSetsOf(t, h); len(left) != 0 {
		t.Fatalf("expected no sets after delete, got %+v", left)
	}
}

func TestFileSetSizeLimitRoundTrips(t *testing.T) {
	h, _, _, _ := newFilesTestRouter(t, &fakeResticEngine{})

	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"videos","path":"data/docs","maxFileSize":2147483648}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("create failed: %d %v", w.Code, m)
	}
	id, _ := m["id"].(string)
	if got := fileSetsOf(t, h)[0].MaxFileSize; got != 2<<30 {
		t.Fatalf("created with a limit of 2 GiB, listed with %d", got)
	}

	if w, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, `{"excludes":["*.tmp"]}`); m["ok"] != true {
		t.Fatalf("patch excludes: %d %v", w.Code, m)
	}
	if got := fileSetsOf(t, h)[0].MaxFileSize; got != 2<<30 {
		t.Fatalf("a patch without the limit changed it to %d", got)
	}

	if w, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, `{"maxFileSize":314572800}`); m["ok"] != true {
		t.Fatalf("patch the limit: %d %v", w.Code, m)
	}
	if got := fileSetsOf(t, h)[0].MaxFileSize; got != 300<<20 {
		t.Fatalf("patched to 300 MiB, listed with %d", got)
	}

	if w, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, `{"maxFileSize":0}`); m["ok"] != true {
		t.Fatalf("clear the limit: %d %v", w.Code, m)
	}
	if got := fileSetsOf(t, h)[0].MaxFileSize; got != 0 {
		t.Fatalf("a cleared limit is listed as %d", got)
	}
}

func TestFileSetSizeLimitCannotBeNegative(t *testing.T) {
	h, _, _, _ := newFilesTestRouter(t, &fakeResticEngine{})

	if _, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"videos","path":"data/docs","maxFileSize":-1}`); m["error"] != "the size limit cannot be negative" {
		t.Fatalf("a negative limit on create answered %v", m)
	}
	_, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"videos","path":"data/docs"}`)
	id, _ := m["id"].(string)
	if _, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, `{"maxFileSize":-1048576}`); m["error"] != "the size limit cannot be negative" {
		t.Fatalf("a negative limit on patch answered %v", m)
	}
	if got := fileSetsOf(t, h)[0].MaxFileSize; got != 0 {
		t.Fatalf("the refused patch left a limit of %d", got)
	}
}

// TestFileSetPresetHostConfig pins the "Host system config" preset endpoint
// (Task 7 of the platform-expansion plan): it is offered — with a sensible,
// relative-to-HostMountRoot path — on a generic platform, and never offered
// on Unraid (the default when no Platform is injected), which already has
// the dedicated flash domain for this purpose.
func TestFileSetPresetHostConfig(t *testing.T) {
	h, _, svc, dir := newFilesTestRouter(t, &fakeResticEngine{})

	// Default (no SetPlatform call) is Unraid — matches platformFn()'s documented
	// nil-safe fallback, so the preset must not be offered.
	w, m := doJSON(t, h, http.MethodGet, "/api/files/sets/preset", "")
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("preset (default/unraid) request failed: %d %v", w.Code, m)
	}
	if m["offered"] != false {
		t.Fatalf("preset must not be offered on Unraid, got %v", m)
	}

	svc.SetPlatform(platform.Generic{})
	_, m = doJSON(t, h, http.MethodGet, "/api/files/sets/preset", "")
	if m["offered"] != false {
		t.Fatalf("preset must not be offered while the host mount has no etc folder, got %v", m)
	}

	if err := os.MkdirAll(filepath.Join(dir, "etc"), 0o750); err != nil {
		t.Fatal(err)
	}
	w, m = doJSON(t, h, http.MethodGet, "/api/files/sets/preset", "")
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("preset (generic) request failed: %d %v", w.Code, m)
	}
	if m["offered"] != true {
		t.Fatalf("preset must be offered on generic, got %v", m)
	}
	name, _ := m["name"].(string)
	path, _ := m["path"].(string)
	if name == "" || path == "" {
		t.Fatalf("preset must carry a non-empty name/path, got %v", m)
	}
	if strings.HasPrefix(path, "/") {
		t.Fatalf("preset path %q must be relative to hostMountRoot, not absolute", path)
	}
}

// TestFileSetPresetHostConfigCreatable exercises the full loop: the preset's
// suggested values, once the corresponding folder exists under the host
// mount (exactly as documented — an identity-bind deployment reaching /etc),
// successfully create a file set through the EXISTING POST /api/files/sets
// endpoint with no special-casing.
func TestFileSetPresetHostConfigCreatable(t *testing.T) {
	h, _, svc, dir := newFilesTestRouter(t, &fakeResticEngine{})
	svc.SetPlatform(platform.Generic{})
	if err := os.MkdirAll(filepath.Join(dir, "etc"), 0o750); err != nil {
		t.Fatalf("seed preset source dir: %v", err)
	}

	w, m := doJSON(t, h, http.MethodGet, "/api/files/sets/preset", "")
	if w.Code != http.StatusOK || m["offered"] != true {
		t.Fatalf("preset request: %d %v", w.Code, m)
	}
	name, _ := m["name"].(string)
	path, _ := m["path"].(string)

	body := fmt.Sprintf(`{"name":%q,"path":%q,"excludes":[]}`, name, path)
	w, m = doJSON(t, h, http.MethodPost, "/api/files/sets", body)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("create from preset failed: %d %v", w.Code, m)
	}
}

// TestFileSetRenameRefusedWhenBackedUp pins the data-integrity fix: renaming a
// file set that already has a recorded backup is refused (its snapshots are
// tagged fileset:<oldName> and would be stranded), while path/excludes/enabled
// edits on that same set stay allowed.
func TestFileSetRenameRefusedWhenBackedUp(t *testing.T) {
	h, st, _, _ := newFilesTestRouter(t, &fakeResticEngine{})

	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"docs","path":"data/docs"}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("create: %d %v", w.Code, m)
	}
	id, _ := m["id"].(string)

	// Record one successful backup run against the set id (runs.target_id).
	runID, err := st.StartRun(id, "backup")
	if err != nil {
		t.Fatalf("start run: %v", err)
	}
	if err := st.FinishRun(runID, "success", "eeeeeeee55555555", 1024, ""); err != nil {
		t.Fatalf("finish run: %v", err)
	}

	// A name change is refused with the clear message; the name does not change.
	w, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, `{"name":"docs-renamed"}`)
	if w.Code != http.StatusOK || m["ok"] != false {
		t.Fatalf("rename must be refused: %d %v", w.Code, m)
	}
	if msg, _ := m["error"].(string); !strings.Contains(msg, "already has backups") {
		t.Fatalf("want the has-backups message, got %q", msg)
	}
	if got := fileSetsOf(t, h)[0]; got.Name != "docs" {
		t.Fatalf("name must be unchanged after a refused rename, got %q", got.Name)
	}

	// Non-name edits (path/excludes/enabled) are still allowed on a backed-up set.
	w, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, `{"enabled":false,"excludes":["*.tmp"]}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("non-name edit must be allowed: %d %v", w.Code, m)
	}
	got := fileSetsOf(t, h)[0]
	if got.Enabled || len(got.Excludes) != 1 || got.Excludes[0] != "*.tmp" || got.Name != "docs" {
		t.Fatalf("non-name edit did not apply cleanly: %+v", got)
	}
}

// TestFileSetRenameRefusedWhenSnapshotsExistWithoutRuns pins the completeness
// of the rename guard: a Discover-rebuilt set has real fileset:<Name> snapshots
// in the repo but no run rows, so a runs-only check would wrongly allow the
// rename and strand the snapshots. itemBackups must also see the tags.
func TestFileSetRenameRefusedWhenSnapshotsExistWithoutRuns(t *testing.T) {
	eng := &fakeResticEngine{}
	h, _, _, dir := newFilesTestRouter(t, eng)

	// The snapshot records the set's own source, so the create below adopts
	// it instead of refusing it as another folder's history.
	resolved, err := paths.Resolve(dir, "data/docs")
	if err != nil {
		t.Fatalf("resolve test source path: %v", err)
	}
	eng.snaps = []restic.Snapshot{
		{ID: "deadbeef12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:orphan"}, Paths: []string{resolved}},
	}

	// A set named exactly like the tag, with no recorded run (mirrors Discover).
	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"orphan","path":"data/docs"}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("create: %d %v", w.Code, m)
	}
	id, _ := m["id"].(string)

	w, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, `{"name":"orphan-renamed"}`)
	if w.Code != http.StatusOK || m["ok"] != false {
		t.Fatalf("rename must be refused when tagged snapshots exist: %d %v", w.Code, m)
	}
	if msg, _ := m["error"].(string); !strings.Contains(msg, "already has backups") {
		t.Fatalf("want the has-backups message, got %q", msg)
	}
	if got := fileSetsOf(t, h)[0]; got.Name != "orphan" {
		t.Fatalf("name must be unchanged after a refused rename, got %q", got.Name)
	}
}

// TestFileSetRenameRefusedWhileBackupRunning: BackupFileSet tags the snapshot
// with the name it read at the start, so a rename during the set's first
// backup would strand that snapshot under the old name.
func TestFileSetRenameRefusedWhileBackupRunning(t *testing.T) {
	eng := &fakeResticEngine{block: make(chan struct{}), backupEntered: make(chan struct{}, 1)}
	h, _, svc, _ := newFilesTestRouter(t, eng)

	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"docs","path":"data/docs"}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("create: %d %v", w.Code, m)
	}
	id, _ := m["id"].(string)

	// Once the backup has reached restic it holds the files domain lock.
	if started, err := svc.StartBackupFileSet(context.Background(), id); err != nil || !started {
		t.Fatalf("backup should start: started=%v err=%v", started, err)
	}
	select {
	case <-eng.backupEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("backup never reached the engine")
	}

	w, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, `{"name":"docs-renamed"}`)
	if w.Code != http.StatusOK || m["ok"] != false {
		t.Fatalf("rename during a running backup must be refused: %d %v", w.Code, m)
	}
	if msg, _ := m["error"].(string); !strings.Contains(msg, "running") {
		t.Fatalf("want a busy/running message, got %q", msg)
	}
	if got := fileSetsOf(t, h)[0]; got.Name != "docs" {
		t.Fatalf("name must be unchanged while the backup is in flight, got %q", got.Name)
	}

	close(eng.block) // let the backup finish
	waitForBackupDone(t, svc)

	// After the run the rename is still refused, because the set has backups.
	w, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, `{"name":"docs-renamed"}`)
	if w.Code != http.StatusOK || m["ok"] != false {
		t.Fatalf("rename after a completed backup must still be refused: %d %v", w.Code, m)
	}
	if msg, _ := m["error"].(string); !strings.Contains(msg, "already has backups") {
		t.Fatalf("want the has-backups message once the run is done, got %q", msg)
	}
}

// TestFileSetRepoChangeRefusedWhileBackupRunning: a repository change takes the
// same files domain lock a rename does, so it cannot land mid-backup and leave
// that run's snapshot in the old repository while the set already points at
// the new one.
func TestFileSetRepoChangeRefusedWhileBackupRunning(t *testing.T) {
	eng := &fakeResticEngine{block: make(chan struct{}), backupEntered: make(chan struct{}, 1), backupErr: errors.New("simulated failure")}
	h, st, svc, dir := newFilesTestRouter(t, eng)

	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"docs","path":"data/docs"}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("create: %d %v", w.Code, m)
	}
	id, _ := m["id"].(string)

	altRepoDir := filepath.Join(dir, "backups", "altrepo")
	if err := os.MkdirAll(altRepoDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(altRepoDir, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertOffsiteTarget(store.OffsiteTarget{Role: store.RoleRepo, Name: "alt", Repo: "backups/altrepo", Enabled: true}); err != nil {
		t.Fatalf("seed named repo: %v", err)
	}
	namedRepos, err := st.ListNamedRepos()
	if err != nil || len(namedRepos) == 0 {
		t.Fatalf("list named repos: %v %v", namedRepos, err)
	}
	altID := namedRepos[0].ID

	// Once the backup has reached restic it holds the files domain lock.
	if started, err := svc.StartBackupFileSet(context.Background(), id); err != nil || !started {
		t.Fatalf("backup should start: started=%v err=%v", started, err)
	}
	select {
	case <-eng.backupEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("backup never reached the engine")
	}

	w, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, fmt.Sprintf(`{"repo":%q}`, altID))
	if w.Code != http.StatusOK || m["ok"] != false {
		t.Fatalf("repository change during a running backup must be refused: %d %v", w.Code, m)
	}
	if msg, _ := m["error"].(string); !strings.Contains(msg, "running") {
		t.Fatalf("want a busy/running message, got %q", msg)
	}
	if got, gErr := st.GetFileSet(id); gErr != nil || got.Repo != "" {
		t.Fatalf("repo must be unchanged while the backup is in flight, got %q err=%v", got.Repo, gErr)
	}

	close(eng.block) // let the (failing) backup finish and release the lock
	waitForBackupDone(t, svc)

	w, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, fmt.Sprintf(`{"repo":%q}`, altID))
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("repository change must succeed once the lock is free: %d %v", w.Code, m)
	}
	if got, gErr := st.GetFileSet(id); gErr != nil || got.Repo != altID {
		t.Fatalf("repo must be updated, got %q err=%v", got.Repo, gErr)
	}
}

// TestDiscoverFileSetsLeavesTheRepositoryAloneWhileABackupRuns: a set never
// moves under a running backup. The backup settles the set's location before
// it writes, and a discovery that finds snapshots elsewhere leaves a settled
// location alone.
func TestDiscoverFileSetsLeavesTheRepositoryAloneWhileABackupRuns(t *testing.T) {
	eng := &fakeResticEngine{block: make(chan struct{}), backupEntered: make(chan struct{}, 1), backupErr: errors.New("simulated failure")}
	h, st, svc, dir := newFilesTestRouter(t, eng)

	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"docs","path":"data/docs"}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("create: %d %v", w.Code, m)
	}
	id, _ := m["id"].(string)
	if _, err := st.UpsertOffsiteTarget(store.OffsiteTarget{Role: store.RoleRepo, Name: "alt", Repo: "backups/altrepo", Enabled: true}); err != nil {
		t.Fatalf("seed named repo: %v", err)
	}
	eng.snapsByRepo = map[string][]restic.Snapshot{
		establishLocalRepo(t, dir, "backups/altrepo"): {{ID: "cafe0001", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:docs"}}},
	}

	if started, err := svc.StartBackupFileSet(context.Background(), id); err != nil || !started {
		t.Fatalf("backup should start: started=%v err=%v", started, err)
	}
	select {
	case <-eng.backupEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("backup never reached the engine")
	}

	if _, err := svc.DiscoverFileSets(context.Background(), false); err != nil {
		t.Fatalf("DiscoverFileSets: %v", err)
	}
	if got, gErr := st.GetFileSet(id); gErr != nil || got.Repo != "" {
		t.Fatalf("repo = %q, %v; want it unchanged while the backup is in flight", got.Repo, gErr)
	}

	close(eng.block)
	waitForBackupDone(t, svc)

	if _, err := svc.DiscoverFileSets(context.Background(), false); err != nil {
		t.Fatalf("DiscoverFileSets: %v", err)
	}
	if got, gErr := st.GetFileSet(id); gErr != nil || got.Repo != "" {
		t.Fatalf("repo = %q, %v; want the location the backup settled", got.Repo, gErr)
	}
}

// TestFileSetRenameRefusedWhenRepoUnreachable: an established repository that
// is not mounted cannot be checked, which refuses the rename too, but with its
// own reason instead of claiming backups nobody could confirm.
func TestFileSetRenameRefusedWhenRepoUnreachable(t *testing.T) {
	eng := &fakeResticEngine{}
	h, st, _, dir := newFilesTestRouter(t, eng)

	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"docs","path":"data/docs"}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("create: %d %v", w.Code, m)
	}
	id, _ := m["id"].(string)

	// MarkRepoEstablished must key off the same resolved path the service uses.
	repo, err := paths.Resolve(dir, "backups/files")
	if err != nil {
		t.Fatalf("resolve files repo: %v", err)
	}
	if err := st.MarkRepoEstablished(repo); err != nil {
		t.Fatalf("mark established: %v", err)
	}
	// The share vanishes: its config marker is gone and mountinfo has no
	// mount backing the repo path, so it reads as not mounted.
	if err := os.Remove(filepath.Join(dir, "backups", "files", "config")); err != nil {
		t.Fatalf("remove repo config marker: %v", err)
	}
	writeMountinfo(t, "/", slashRepo(dir))

	w, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, `{"name":"docs-renamed"}`)
	if w.Code != http.StatusOK || m["ok"] != false {
		t.Fatalf("rename with an unreachable repository must be refused: %d %v", w.Code, m)
	}
	msg, _ := m["error"].(string)
	if !strings.Contains(msg, "could not be checked") {
		t.Fatalf("want the 'could not be checked' reason, got %q", msg)
	}
	if strings.Contains(msg, "already has backups") {
		t.Fatalf("must not claim backups nobody could confirm, got %q", msg)
	}
	if got := fileSetsOf(t, h)[0]; got.Name != "docs" {
		t.Fatalf("name must be unchanged, got %q", got.Name)
	}

	// A repository change is refused with the same reason.
	if _, err := st.UpsertOffsiteTarget(store.OffsiteTarget{Role: store.RoleRepo, Name: "alt", Repo: "backups/altrepo", Enabled: true}); err != nil {
		t.Fatalf("seed named repo: %v", err)
	}
	namedRepos, err := st.ListNamedRepos()
	if err != nil || len(namedRepos) == 0 {
		t.Fatalf("list named repos: %v %v", namedRepos, err)
	}
	w, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, fmt.Sprintf(`{"repo":%q}`, namedRepos[0].ID))
	if w.Code != http.StatusOK || m["ok"] != false {
		t.Fatalf("repository change with an unreachable repository must be refused: %d %v", w.Code, m)
	}
	msg = m["error"].(string)
	if !strings.Contains(msg, "could not be checked") {
		t.Fatalf("want the 'could not be checked' reason, got %q", msg)
	}
	if strings.Contains(msg, "already has backups") {
		t.Fatalf("must not claim backups nobody could confirm, got %q", msg)
	}
}

// TestFileSetRenameAllowedWithPlainlyEmptyRepo: a reachable repository with no
// snapshots yet is not "cannot tell", so the rename goes through.
func TestFileSetRenameAllowedWithPlainlyEmptyRepo(t *testing.T) {
	h, _, _, _ := newFilesTestRouter(t, &fakeResticEngine{})

	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"docs","path":"data/docs"}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("create: %d %v", w.Code, m)
	}
	id, _ := m["id"].(string)

	w, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, `{"name":"docs-renamed"}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("rename with no backups yet must be allowed: %d %v", w.Code, m)
	}
	if got := fileSetsOf(t, h)[0]; got.Name != "docs-renamed" {
		t.Fatalf("name must be updated, got %q", got.Name)
	}
}

// TestCreateFileSetAdoptsMatchingLeftoverSnapshots: snapshots left under a
// name (Remove set keeps them) are adopted by a new set of that name when they
// record the set's own source folder.
func TestCreateFileSetAdoptsMatchingLeftoverSnapshots(t *testing.T) {
	eng := &fakeResticEngine{}
	h, _, _, dir := newFilesTestRouter(t, eng)
	resolved, err := paths.Resolve(dir, "data/docs")
	if err != nil {
		t.Fatal(err)
	}
	eng.snaps = []restic.Snapshot{
		{ID: "deadbeef12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:reborn"}, Paths: []string{resolved}},
	}

	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"reborn","path":"data/docs"}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("create onto a matching-path leftover must be allowed (adopted): %d %v", w.Code, m)
	}
}

// TestCreateFileSetRefusesMismatchedLeftoverSnapshots: a leftover snapshot of
// a different folder under the same name refuses the create, and nothing is
// written.
func TestCreateFileSetRefusesMismatchedLeftoverSnapshots(t *testing.T) {
	eng := &fakeResticEngine{}
	h, _, _, _ := newFilesTestRouter(t, eng)
	eng.snaps = []restic.Snapshot{
		{ID: "deadbeef12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:reborn"}, Paths: []string{"/host/some/unrelated/folder"}},
	}

	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"reborn","path":"data/docs"}`)
	if w.Code != http.StatusOK || m["ok"] != false {
		t.Fatalf("create onto a mismatched-path leftover must be refused: %d %v", w.Code, m)
	}
	msg, _ := m["error"].(string)
	if !strings.Contains(msg, "different source folder") {
		t.Fatalf("want the mismatch message, got %q", msg)
	}
	if !strings.Contains(msg, "Discover") {
		t.Fatalf("want the message to name Discover as an exit, got %q", msg)
	}
	if sets := fileSetsOf(t, h); len(sets) != 0 {
		t.Fatalf("a refused create must not leave a row behind, got %+v", sets)
	}
}

// TestCreateFileSetRefusesLeftoverSnapshotUnderAParentPath: a snapshot of a
// parent folder covers more than the set claims, so it is not the same folder
// coming back.
func TestCreateFileSetRefusesLeftoverSnapshotUnderAParentPath(t *testing.T) {
	eng := &fakeResticEngine{}
	h, _, _, dir := newFilesTestRouter(t, eng)
	parent, err := paths.Resolve(dir, "data")
	if err != nil {
		t.Fatal(err)
	}
	eng.snaps = []restic.Snapshot{
		{ID: "deadbeef12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:reborn"}, Paths: []string{parent}},
	}

	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"reborn","path":"data/docs"}`)
	if w.Code != http.StatusOK || m["ok"] != false {
		t.Fatalf("create onto a leftover snapshot recording a parent path must be refused: %d %v", w.Code, m)
	}
	if msg, _ := m["error"].(string); !strings.Contains(msg, "different source folder") {
		t.Fatalf("want the mismatch message, got %q", msg)
	}
}

// TestCreateFileSetAdoptsSelectionShapedLeftoverHistory: a set with a tree
// selection records the selected subpaths rather than its root, so history is
// adopted as long as every recorded path lies at or below the root.
func TestCreateFileSetAdoptsSelectionShapedLeftoverHistory(t *testing.T) {
	eng := &fakeResticEngine{}
	h, _, _, dir := newFilesTestRouter(t, eng)
	resolved, err := paths.Resolve(dir, "data/docs")
	if err != nil {
		t.Fatal(err)
	}
	eng.snaps = []restic.Snapshot{
		{ID: "deadbeef12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:reborn"}, Paths: []string{resolved}},
		{ID: "cafefeed12345678", Time: "2026-07-15T00:00:00Z", Tags: []string{"fileset:reborn"}, Paths: []string{resolved + "/keep-a", resolved + "/keep-b"}},
	}

	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"reborn","path":"data/docs"}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("create onto history mixing a root snapshot and a selection-shaped one must be allowed (adopted): %d %v", w.Code, m)
	}
}

// TestCreateFileSetRefusesWhenOnlySomeLeftoverSnapshotsMatch: one mismatched
// snapshot refuses the create, even next to a matching one.
func TestCreateFileSetRefusesWhenOnlySomeLeftoverSnapshotsMatch(t *testing.T) {
	eng := &fakeResticEngine{}
	h, _, _, dir := newFilesTestRouter(t, eng)
	resolved, err := paths.Resolve(dir, "data/docs")
	if err != nil {
		t.Fatal(err)
	}
	eng.snaps = []restic.Snapshot{
		{ID: "deadbeef12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:reborn"}, Paths: []string{"/host/some/unrelated/folder"}},
		{ID: "cafefeed12345678", Time: "2026-07-15T00:00:00Z", Tags: []string{"fileset:reborn"}, Paths: []string{resolved}},
	}

	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"reborn","path":"data/docs"}`)
	if w.Code != http.StatusOK || m["ok"] != false {
		t.Fatalf("create must refuse when any leftover snapshot mismatches, even with a later matching one: %d %v", w.Code, m)
	}
}

// TestCreateFileSetRefusesWhenLeftoverListingFails: if the leftover snapshots
// cannot be listed, the create is refused rather than assuming there is
// nothing to adopt.
func TestCreateFileSetRefusesWhenLeftoverListingFails(t *testing.T) {
	eng := &fakeResticEngine{}
	h, _, _, dir := newFilesTestRouter(t, eng)
	repo, err := paths.Resolve(dir, "backups/files")
	if err != nil {
		t.Fatal(err)
	}
	eng.snapsErrFor = map[string]error{repo: errors.New("boom: repo unreadable")}

	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"docs","path":"data/docs"}`)
	if w.Code != http.StatusOK || m["ok"] != false {
		t.Fatalf("create must refuse when the leftover listing fails (fail closed): %d %v", w.Code, m)
	}
	if sets := fileSetsOf(t, h); len(sets) != 0 {
		t.Fatalf("a refused create must not leave a row behind, got %+v", sets)
	}
}

// TestCreateFileSetOntoLiveNameSaysAlreadyExists: the duplicate-name check
// runs before the adoption check, which would otherwise treat the live set's
// own history as another folder's leftovers.
func TestCreateFileSetOntoLiveNameSaysAlreadyExists(t *testing.T) {
	eng := &fakeResticEngine{}
	h, _, _, dir := newFilesTestRouter(t, eng)
	if err := os.MkdirAll(filepath.Join(dir, "data", "other"), 0o750); err != nil {
		t.Fatal(err)
	}
	resolved, err := paths.Resolve(dir, "data/docs")
	if err != nil {
		t.Fatal(err)
	}
	eng.snaps = []restic.Snapshot{
		{ID: "deadbeef12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:docs"}, Paths: []string{resolved}},
	}
	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"docs","path":"data/docs"}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("create the live set: %d %v", w.Code, m)
	}

	w, m = doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"docs","path":"data/other"}`)
	if w.Code != http.StatusOK || m["ok"] != false {
		t.Fatalf("create onto a live set's name must be refused: %d %v", w.Code, m)
	}
	if msg, _ := m["error"].(string); msg != "a file set with this name already exists" {
		t.Fatalf("want the duplicate-name message, got %q", msg)
	}
}

// TestFileSetRenameMatchesLeftoverSnapshotsByResolvedPath: a rename onto a name
// with leftover snapshots is refused while they record another folder and
// allowed once they record the set's own source.
func TestFileSetRenameMatchesLeftoverSnapshotsByResolvedPath(t *testing.T) {
	eng := &fakeResticEngine{}
	h, _, _, dir := newFilesTestRouter(t, eng)

	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"docs","path":"data/docs"}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("create: %d %v", w.Code, m)
	}
	id, _ := m["id"].(string)

	resolved, err := paths.Resolve(dir, "data/docs")
	if err != nil {
		t.Fatal(err)
	}
	// Leftover snapshots under the target name, from an unrelated folder.
	eng.snaps = []restic.Snapshot{
		{ID: "cafefeed12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:reborn"}, Paths: []string{"/host/unrelated"}},
	}

	w, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, `{"name":"reborn"}`)
	if w.Code != http.StatusOK || m["ok"] != false {
		t.Fatalf("rename onto a mismatched-path leftover must be refused: %d %v", w.Code, m)
	}
	if msg, _ := m["error"].(string); !strings.Contains(msg, "different source folder") {
		t.Fatalf("want the mismatch message, got %q", msg)
	}
	if got := fileSetsOf(t, h)[0]; got.Name != "docs" {
		t.Fatalf("name must be unchanged, got %q", got.Name)
	}

	// The same folder coming back is adopted.
	eng.snaps[0].Paths = []string{resolved}
	w, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, `{"name":"reborn"}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("rename onto a matching-path leftover must be allowed (adopted): %d %v", w.Code, m)
	}
	if got := fileSetsOf(t, h)[0]; got.Name != "reborn" {
		t.Fatalf("name must be updated, got %q", got.Name)
	}
}

// TestFileSetPatchRepoChangeRefusesLeftoverSnapshotsFromAnotherFolder: moving a
// set to a repository that holds another folder's snapshots under its name is
// refused, and allowed once those snapshots record the set's own source.
func TestFileSetPatchRepoChangeRefusesLeftoverSnapshotsFromAnotherFolder(t *testing.T) {
	eng := &fakeResticEngine{}
	h, st, _, dir := newFilesTestRouter(t, eng)

	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"docs","path":"data/docs"}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("create: %d %v", w.Code, m)
	}
	id, _ := m["id"].(string)

	altRepoDir := filepath.Join(dir, "backups", "altrepo")
	if err := os.MkdirAll(altRepoDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(altRepoDir, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	altRepoResolved, err := paths.Resolve(dir, "backups/altrepo")
	if err != nil {
		t.Fatal(err)
	}
	eng.snapsByRepo = map[string][]restic.Snapshot{
		altRepoResolved: {{ID: "deadbeef12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:docs"}, Paths: []string{"/host/unrelated"}}},
	}
	if _, err := st.UpsertOffsiteTarget(store.OffsiteTarget{Role: store.RoleRepo, Name: "alt", Repo: "backups/altrepo", Enabled: true}); err != nil {
		t.Fatalf("seed named repo: %v", err)
	}
	namedRepos, err := st.ListNamedRepos()
	if err != nil || len(namedRepos) == 0 {
		t.Fatalf("list named repos: %v %v", namedRepos, err)
	}
	altID := namedRepos[0].ID

	w, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, fmt.Sprintf(`{"repo":%q}`, altID))
	if w.Code != http.StatusOK || m["ok"] != false {
		t.Fatalf("repository change onto a leftover from another folder must be refused: %d %v", w.Code, m)
	}
	if msg, _ := m["error"].(string); !strings.Contains(msg, "different source folder") {
		t.Fatalf("want the mismatch message, got %q", msg)
	}
	if got, gErr := st.GetFileSet(id); gErr != nil || got.Repo != "" {
		t.Fatalf("a refused repository change must not persist, got repo=%q err=%v", got.Repo, gErr)
	}

	resolved, err := paths.Resolve(dir, "data/docs")
	if err != nil {
		t.Fatal(err)
	}
	eng.snapsByRepo[altRepoResolved][0].Paths = []string{resolved}
	w, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, fmt.Sprintf(`{"repo":%q}`, altID))
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("repository change onto a matching-path leftover must be allowed (adopted): %d %v", w.Code, m)
	}
	if got, gErr := st.GetFileSet(id); gErr != nil || got.Repo != altID {
		t.Fatalf("repo must be updated, got %q err=%v", got.Repo, gErr)
	}
}

// TestFileSetPatchDeadPathBlocksOnlyPathChangeAndEnable: a set whose folder is
// gone can still be disabled or have its excludes, cadence and repository
// edited. Only enabling it or changing to another missing path is refused.
func TestFileSetPatchDeadPathBlocksOnlyPathChangeAndEnable(t *testing.T) {
	h, st, _, dir := newFilesTestRouter(t, &fakeResticEngine{})

	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"docs","path":"data/docs"}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("create: %d %v", w.Code, m)
	}
	id, _ := m["id"].(string)

	if err := os.RemoveAll(filepath.Join(dir, "data", "docs")); err != nil {
		t.Fatal(err)
	}

	w, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, `{"enabled":false}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("disabling a set with a dead path must pass: %d %v", w.Code, m)
	}

	// The edit dialog resends name, path and enabled unchanged.
	w, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, `{"name":"docs","path":"data/docs","excludes":["*.tmp"],"enabled":false}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("editing excludes on a set with a dead path must pass: %d %v", w.Code, m)
	}

	w, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, `{"scheduleCadence":"off"}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("editing cadence on a set with a dead path must pass: %d %v", w.Code, m)
	}

	if _, err := st.UpsertOffsiteTarget(store.OffsiteTarget{Role: store.RoleRepo, Name: "alt", Repo: "backups/altrepo", Enabled: true}); err != nil {
		t.Fatalf("seed named repo: %v", err)
	}
	namedRepos, err := st.ListNamedRepos()
	if err != nil || len(namedRepos) == 0 {
		t.Fatalf("list named repos: %v %v", namedRepos, err)
	}
	w, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, fmt.Sprintf(`{"repo":%q}`, namedRepos[0].ID))
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("changing the repository on a set with a dead path must pass: %d %v", w.Code, m)
	}

	w, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, `{"enabled":true}`)
	if w.Code != http.StatusOK || m["ok"] != false {
		t.Fatalf("enabling a set with a dead path must be refused: %d %v", w.Code, m)
	}

	w, m = doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, `{"path":"data/still-gone"}`)
	if w.Code != http.StatusOK || m["ok"] != false {
		t.Fatalf("changing to another dead path must be refused: %d %v", w.Code, m)
	}
}

// TestStatsFilesDomainAccepted: GET /api/stats?domain=files is accepted, so the
// Storage card can show the files repo's samples; an unknown domain is still
// rejected.
func TestStatsFilesDomainAccepted(t *testing.T) {
	h, st := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
	// Seed one files sample so the handler returns it directly (no async collect).
	if err := st.AddRepoStat(store.RepoStat{Domain: "files", Source: "local", At: 1700000000, RawSize: 4096, RestoreSize: 8192, Snapshots: 3}); err != nil {
		t.Fatalf("seed files stat: %v", err)
	}
	w, m := doJSON(t, h, http.MethodGet, "/api/stats?domain=files", "")
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("GET /api/stats?domain=files: status=%d body=%v (want 200 ok:true)", w.Code, m)
	}
	if stats, _ := m["stats"].([]any); len(stats) != 1 {
		t.Fatalf("want the one seeded files sample, got %v", m["stats"])
	}
	w, _ = doJSON(t, h, http.MethodGet, "/api/stats?domain=bogus", "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("unknown domain must still 400, got %d", w.Code)
	}
}

// TestCreateFileSetRejectsBadPaths pins the save-time path guard: a traversal
// path and a non-existent path are both refused gracefully and nothing is
// stored (the path is validated before the row is written).
func TestCreateFileSetRejectsBadPaths(t *testing.T) {
	h, _, _, _ := newFilesTestRouter(t, &fakeResticEngine{})

	for _, c := range []struct{ name, body string }{
		{"traversal", `{"name":"evil","path":"../etc"}`},
		{"absolute", `{"name":"evil","path":"/etc"}`},
		{"non-existent", `{"name":"ghost","path":"data/missing"}`},
		{"empty path", `{"name":"empty","path":""}`},
	} {
		w, m := doJSON(t, h, http.MethodPost, "/api/files/sets", c.body)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: expected graceful 200, got %d", c.name, w.Code)
		}
		if m["ok"] != false {
			t.Fatalf("%s: expected ok:false, got %v", c.name, m)
		}
	}
	if sets := fileSetsOf(t, h); len(sets) != 0 {
		t.Fatalf("no set may be stored from a rejected create, got %+v", sets)
	}
}

// TestRestoreFileSetUnconfirmedInPlace pins the never-silent rule: an in-place
// restore (no targetPath) without confirm:true fails synchronously with the
// familiar not-confirmed sentinel and starts no restic work.
func TestRestoreFileSetUnconfirmedInPlace(t *testing.T) {
	eng := &fakeResticEngine{}
	h, _, _, _ := newFilesTestRouter(t, eng)
	_, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"docs","path":"data/docs"}`)
	id, _ := m["id"].(string)
	// Seeded after the create so its leftover check does not see the
	// snapshot, which stands for a backup the set already ran.
	eng.snaps = []restic.Snapshot{
		{ID: "deadbeef12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:docs"}},
	}

	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets/"+id+"/restore", `{"snapshotId":"deadbeef12345678","confirm":false}`)
	if w.Code != http.StatusOK {
		t.Fatalf("expected graceful 200, got %d", w.Code)
	}
	if m["ok"] != false || !strings.Contains(m["error"].(string), "not confirmed") {
		t.Fatalf("expected the not-confirmed error, got %v", m)
	}
	if len(eng.restored) != 0 {
		t.Fatalf("an unconfirmed restore must start no restic work, got %v", eng.restored)
	}
}

// TestRestoreFileSetInPlaceConfirmed pins the destructive path: with
// confirm:true and no targetPath the snapshot is restored back over the set's
// resolved source folder via RestorePath, and the outcome is recorded as a
// kind "restore" run against the set's stable id.
func TestRestoreFileSetInPlaceConfirmed(t *testing.T) {
	eng := &fakeResticEngine{}
	h, st, svc, dir := newFilesTestRouter(t, eng)
	_, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"docs","path":"data/docs"}`)
	id, _ := m["id"].(string)
	// Seeded after the create: see TestRestoreFileSetUnconfirmedInPlace.
	eng.snaps = []restic.Snapshot{
		{ID: "deadbeef12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:docs"}},
	}

	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets/"+id+"/restore", `{"snapshotId":"deadbeef12345678","confirm":true}`)
	if w.Code != http.StatusOK || m["ok"] != true || m["started"] != true {
		t.Fatalf("expected ok/started, got %d %v", w.Code, m)
	}
	if m["target"] != "" {
		t.Fatalf("an in-place restore acks no alternate target, got %v", m["target"])
	}
	waitForBackupDone(t, svc)

	// The service resolves both the repo and the source with slash joins
	// (paths.Resolve), so the expectation is built the same way.
	repo := dir + "/backups/files"
	wantSuffix := repo + ":deadbeef12345678:" + dir + "/data/docs"
	if len(eng.restored) != 1 || eng.restored[0] != wantSuffix {
		t.Fatalf("restored = %v, want [%s]", eng.restored, wantSuffix)
	}
	runs, err := st.ListRuns(10)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range runs {
		if r.Kind == "restore" && r.Status == "success" && r.TargetID == id {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected a successful restore run against the set id, got %+v", runs)
	}
}

// TestRestoreFileSetToFolder pins issue #62's fix on the non-destructive path: a
// relative targetPath is resolved + created under the mount root, the ack returns
// the resolved folder, and the snapshot's OWN subtree is extracted directly INTO
// it via RestoreSubtreeTo(<id>:<snapshot path> -> target) — NOT the nested
// RestoreInclude("/"). The snapshot's recorded path is under a DIFFERENT root than
// set.Path resolves to (HostMountRoot changed since the backup), proving the
// subtree comes from the snapshot, not a recompute of set.Path.
func TestRestoreFileSetToFolder(t *testing.T) {
	eng := &fakeResticEngine{}
	h, _, svc, dir := newFilesTestRouter(t, eng)
	_, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"docs","path":"data/docs"}`)
	id, _ := m["id"].(string)
	// Seeded after the create: see TestRestoreFileSetUnconfirmedInPlace.
	eng.snaps = []restic.Snapshot{
		{ID: "deadbeef12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:docs"}, Paths: []string{"/host/olduser/data/docs"}},
	}

	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets/"+id+"/restore", `{"snapshotId":"deadbeef12345678","targetPath":"restore-here/docs"}`)
	if w.Code != http.StatusOK || m["ok"] != true || m["started"] != true {
		t.Fatalf("expected ok/started, got %d %v", w.Code, m)
	}
	wantTarget := dir + "/restore-here/docs"
	if m["target"] != wantTarget {
		t.Fatalf("target = %v, want %s", m["target"], wantTarget)
	}
	if _, err := os.Stat(filepath.Join(dir, "restore-here", "docs")); err != nil {
		t.Fatalf("the target folder must be created under the mount root: %v", err)
	}
	waitForBackupDone(t, svc)

	// <id>:<snapshot's own path> -> target: contents land IN the folder (not nested),
	// and the subtree is the snapshot's Paths[0], not a recompute (dir+"/data/docs").
	repo := dir + "/backups/files"
	want := repo + ":deadbeef12345678:/host/olduser/data/docs->" + wantTarget
	if len(eng.restored) != 1 || eng.restored[0] != want {
		t.Fatalf("restored = %v, want [%s]", eng.restored, want)
	}
}

// TestRestoreFileSetToFolderMultiRoot is the multi-root half of the same
// contract, and it is the one that was missing: a set whose selection is two
// sub-folders records TWO paths in its snapshot, and the to-folder restore has
// to bring back BOTH.
//
// It used to extract Paths[0] alone. One restic call ran, keep-b never reached
// the target, no error surfaced, and the run was written success - the operator
// saw files in the folder and believed the set had come back. The same read
// drives the cross-instance route, where a target folder is mandatory, so after
// a host loss there was no route at all to the second root.
//
// The restore root is now the node covering every recorded path, so one call
// still does it. That is safe because a snapshot tree holds only what was
// backed up: TestRestoreCommonAncestorOfRecordedRoots in internal/restic proves
// against the real engine that the ancestor yields exactly the recorded roots
// and leaves a never-backed-up sibling alone.
func TestRestoreFileSetToFolderMultiRoot(t *testing.T) {
	eng := &fakeResticEngine{}
	h, _, svc, dir := newFilesTestRouter(t, eng)
	_, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"docs","path":"data/docs"}`)
	id, _ := m["id"].(string)
	// Seeded after the create: see TestRestoreFileSetUnconfirmedInPlace.
	eng.snaps = []restic.Snapshot{
		{ID: "deadbeef12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:docs"}, Paths: []string{
			"/host/olduser/data/docs/keep-a",
			"/host/olduser/data/docs/keep-b",
		}},
	}

	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets/"+id+"/restore", `{"snapshotId":"deadbeef12345678","targetPath":"restore-here/docs"}`)
	if w.Code != http.StatusOK || m["ok"] != true || m["started"] != true {
		t.Fatalf("expected ok/started, got %d %v", w.Code, m)
	}
	waitForBackupDone(t, svc)

	// One call, rooted at the shared parent: keep-a and keep-b both land in the
	// target, each under its own name. Asserting "/host/olduser/data/docs/keep-a"
	// here would be re-pinning the defect.
	repo := dir + "/backups/files"
	want := repo + ":deadbeef12345678:/host/olduser/data/docs->" + dir + "/restore-here/docs"
	if len(eng.restored) != 1 || eng.restored[0] != want {
		t.Fatalf("restored = %v, want [%s]", eng.restored, want)
	}
}

// TestRestoreFileSetFilesUnderSecondRecordedRoot: the file picker lists the
// whole snapshot, so the selective restore's containment guard measures
// against the node covering every recorded path. On the cross-instance route a
// target folder is the only option, and a refusal there would leave the file
// unreachable.
func TestRestoreFileSetFilesUnderSecondRecordedRoot(t *testing.T) {
	eng := &fakeResticEngine{}
	h, _, svc, _ := newFilesTestRouter(t, eng)
	_, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"docs","path":"data/docs"}`)
	id, _ := m["id"].(string)
	// Seeded after the create: see TestRestoreFileSetUnconfirmedInPlace.
	eng.snaps = []restic.Snapshot{
		{ID: "deadbeef12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:docs"}, Paths: []string{
			"/host/user/data/docs/keep-a",
			"/host/user/data/docs/keep-b",
		}},
	}

	// A file under keep-b, the second recorded root.
	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets/"+id+"/restore-files",
		`{"snapshotId":"deadbeef12345678","paths":["/host/user/data/docs/keep-b/report.pdf"],"targetPath":"restore-here/docs","confirm":true}`)
	if w.Code != http.StatusOK || m["ok"] != true || m["started"] != true {
		t.Fatalf("a file under the second recorded root must restore, got %d %v", w.Code, m)
	}
	waitForBackupDone(t, svc)
	if len(eng.restored) != 1 {
		t.Fatalf("restored = %v, want exactly one call", eng.restored)
	}
	if !strings.Contains(eng.restored[0], "keep-b") {
		t.Fatalf("restored = %v, want the call to name the selected file under keep-b", eng.restored)
	}
}

// TestRestoreFileSetMetadataOnlyIsSuccessWithWarning pins issue #62's "restore
// failed" half: when restic extracted all data but could not set ownership/
// metadata on the /mnt/user (FUSE) target (restic.ErrRestoreMetadataOnly), the run
// is recorded as a success with a warning message, not as a hard failure.
func TestRestoreFileSetMetadataOnlyIsSuccessWithWarning(t *testing.T) {
	eng := &fakeResticEngine{
		restoreErr: restic.ErrRestoreMetadataOnly,
	}
	h, st, svc, _ := newFilesTestRouter(t, eng)
	_, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"docs","path":"data/docs"}`)
	id, _ := m["id"].(string)
	// Seeded after the create: see TestRestoreFileSetUnconfirmedInPlace.
	eng.snaps = []restic.Snapshot{
		{ID: "deadbeef12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:docs"}, Paths: []string{"/host/user/data/docs"}},
	}

	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets/"+id+"/restore", `{"snapshotId":"deadbeef12345678","targetPath":"restore-here/docs"}`)
	if w.Code != http.StatusOK || m["ok"] != true || m["started"] != true {
		t.Fatalf("expected ok/started, got %d %v", w.Code, m)
	}
	waitForBackupDone(t, svc)

	run := latestRestoreRun(t, st, id)
	if run.Status != "success" {
		t.Fatalf("a metadata-only restore must record success, got status %q (err %q)", run.Status, run.Error)
	}
	if run.SnapshotID != "deadbeef12345678" {
		t.Fatalf("the run must record the restored snapshot id, got %q", run.SnapshotID)
	}
	if run.Error != restic.RestoreMetadataWarning {
		t.Fatalf("the run must carry the metadata warning, got %q", run.Error)
	}
}

// TestRestoreFileSetGenuineErrorStaysFailed is the guardrail for the above: a real
// restore failure (not metadata-only) is still recorded as failed.
func TestRestoreFileSetGenuineErrorStaysFailed(t *testing.T) {
	eng := &fakeResticEngine{
		restoreErr: errors.New("restic restore failed: no space left on device"),
	}
	h, st, svc, _ := newFilesTestRouter(t, eng)
	_, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"docs","path":"data/docs"}`)
	id, _ := m["id"].(string)
	// Seeded after the create: see TestRestoreFileSetUnconfirmedInPlace.
	eng.snaps = []restic.Snapshot{
		{ID: "deadbeef12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:docs"}, Paths: []string{"/host/user/data/docs"}},
	}

	w, _ := doJSON(t, h, http.MethodPost, "/api/files/sets/"+id+"/restore", `{"snapshotId":"deadbeef12345678","targetPath":"restore-here/docs"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	waitForBackupDone(t, svc)

	run := latestRestoreRun(t, st, id)
	if run.Status != "failed" {
		t.Fatalf("a genuine restore error must record failed, got status %q", run.Status)
	}
}

// latestRestoreRun returns the most recent kind "restore" run for targetID
// (ListRuns is newest-first).
func latestRestoreRun(t *testing.T, st *store.Repo, targetID string) store.Run {
	t.Helper()
	runs, err := st.ListRuns(50)
	if err != nil {
		t.Fatalf("ListRuns: %v", err)
	}
	for _, r := range runs {
		if r.Kind == "restore" && r.TargetID == targetID {
			return r
		}
	}
	t.Fatalf("no restore run recorded for target %s, got %+v", targetID, runs)
	return store.Run{}
}

// TestRestoreFileSetRefusesTraversalTarget pins the containment guard on the
// alternate folder: a "../" target is refused synchronously and no restic work
// starts.
func TestRestoreFileSetRefusesTraversalTarget(t *testing.T) {
	eng := &fakeResticEngine{}
	h, _, _, _ := newFilesTestRouter(t, eng)
	_, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"docs","path":"data/docs"}`)
	id, _ := m["id"].(string)
	// Seeded after the create: see TestRestoreFileSetUnconfirmedInPlace.
	eng.snaps = []restic.Snapshot{
		{ID: "deadbeef12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:docs"}},
	}

	w, m := doJSON(t, h, http.MethodPost, "/api/files/sets/"+id+"/restore", `{"snapshotId":"deadbeef12345678","targetPath":"../escape"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("expected graceful 200, got %d", w.Code)
	}
	if m["ok"] != false || !strings.Contains(m["error"].(string), "invalid target folder") {
		t.Fatalf("expected the invalid-target-folder error, got %v", m)
	}
	if len(eng.restored) != 0 {
		t.Fatalf("a refused restore must start no restic work, got %v", eng.restored)
	}
}

// TestSnapshotsFileSetFilteredByTag pins the tag scoping: only this set's
// fileset:<Name> snapshots come back, never another set's or another domain's
// from the shared repo.
func TestSnapshotsFileSetFilteredByTag(t *testing.T) {
	eng := &fakeResticEngine{}
	h, _, _, _ := newFilesTestRouter(t, eng)
	_, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"docs","path":"data/docs"}`)
	id, _ := m["id"].(string)
	// Seeded after the create: see TestRestoreFileSetUnconfirmedInPlace.
	eng.snaps = []restic.Snapshot{
		{ID: "deadbeef12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:docs"}},
		{ID: "cafebabe87654321", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:other"}},
		{ID: "abcdef0123456789", Time: "2026-07-14T00:00:00Z", Tags: []string{"container:plex"}},
	}

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/files/sets/"+id+"/snapshots", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	var resp struct {
		OK        bool              `json:"ok"`
		Snapshots []restic.Snapshot `json:"snapshots"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v (%s)", err, w.Body.String())
	}
	if !resp.OK || len(resp.Snapshots) != 1 || resp.Snapshots[0].ID != "deadbeef12345678" {
		t.Fatalf("expected exactly the docs-tagged snapshot, got %s", w.Body.String())
	}
}

// TestDiscoverFileSets pins the defs-less rebuild: names come from fileset:
// tags alone; ?probe=true counts without writing (the Recovery readability
// check must never resurrect entries); the real run creates a DISABLED,
// PATH-LESS set per unknown name and never clobbers an existing set.
func TestDiscoverFileSets(t *testing.T) {
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "deadbeef12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:docs"}},
		{ID: "abcdef0123456789", Time: "2026-07-14T00:00:00Z", Tags: []string{"container:plex"}},
	}}
	h, _, _, _ := newFilesTestRouter(t, eng)

	// Probe: count only, write nothing.
	w, m := doJSON(t, h, http.MethodPost, "/api/files/discover?probe=true", "")
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("probe failed: %d %v", w.Code, m)
	}
	if m["discovered"] != float64(1) {
		t.Fatalf("probe discovered = %v, want 1", m["discovered"])
	}
	if sets := fileSetsOf(t, h); len(sets) != 0 {
		t.Fatalf("a probe must create no sets, got %+v", sets)
	}

	// Real run: one disabled, path-less set.
	w, m = doJSON(t, h, http.MethodPost, "/api/files/discover", "")
	if w.Code != http.StatusOK || m["ok"] != true || m["discovered"] != float64(1) {
		t.Fatalf("discover failed: %d %v", w.Code, m)
	}
	sets := fileSetsOf(t, h)
	if len(sets) != 1 {
		t.Fatalf("expected 1 discovered set, got %+v", sets)
	}
	if sets[0].Name != "docs" || sets[0].Path != "" || sets[0].Enabled || sets[0].PathExists {
		t.Fatalf("discovered set must be disabled and path-less: %+v", sets[0])
	}

	// Idempotent: a second run counts the (now known) set but never duplicates
	// or re-enables it.
	_, m = doJSON(t, h, http.MethodPost, "/api/files/discover", "")
	if m["discovered"] != float64(1) {
		t.Fatalf("re-discover = %v, want 1", m["discovered"])
	}
	sets = fileSetsOf(t, h)
	if len(sets) != 1 || sets[0].Enabled {
		t.Fatalf("re-discover must not duplicate or enable: %+v", sets)
	}
}

// ---------------------------------------------------------------------------
// Phase 4 plan 02: the file-set PATCH selectedPaths boundary (D-03/D-06)
// ---------------------------------------------------------------------------

// newDocsSet creates the "docs" set over the harness' data/docs folder through
// the wire and returns its id plus the set's resolved absolute root — the
// anchor space selection entries are stored in (A2: entries live in mount-root
// absolute space, never container-translated). The root is computed with the
// same paths.Resolve the service uses, so expectations hold on every OS's
// temp-dir shape.
func newDocsSet(t *testing.T, h http.Handler, dir string) (string, string) {
	t.Helper()
	root, err := paths.Resolve(dir, "data/docs")
	if err != nil {
		t.Fatal(err)
	}
	_, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"docs","path":"data/docs"}`)
	id, _ := m["id"].(string)
	if id == "" {
		t.Fatalf("create failed: %v", m)
	}
	return id, root
}

// patchFileSet marshals body and PATCHes /api/files/sets/{id}. Bodies are built
// as values, never string literals: selection entries contain the resolved
// root, whose raw OS separators (backslashes on the Windows dev box) must be
// JSON-escaped by the marshaller, not hand-interpolated.
func patchFileSet(t *testing.T, h http.Handler, id string, body map[string]any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return doJSON(t, h, http.MethodPatch, "/api/files/sets/"+id, string(b))
}

// storedFileSetSelection reads the set's stored selection straight from the
// store — the PATCH boundary's ground truth (the wire view is asserted
// separately).
func storedFileSetSelection(t *testing.T, st *store.Repo, id string) []string {
	t.Helper()
	fs, err := st.GetFileSet(id)
	if err != nil {
		t.Fatal(err)
	}
	return fs.SelectedPaths
}

// TestPatchFileSetSelectedPaths pins the PATCH boundary for a file set's tree
// selection (Phase 4 plan 02, D-03): entries are validated against the set's
// resolved root BEFORE any store write (atomic whole-save rejection), the
// stored list is the normalized canonical form no matter what order the client
// sent, a 64-entry cap bounds the column, an absent key never touches the
// stored selection, and a path change clears the selection with clear-wins
// precedence over entries in the same request (Pitfall 2 layer 1 / A3 — the
// PATCH is the only writer that can move the anchor a stored selection
// dangles from).
func TestPatchFileSetSelectedPaths(t *testing.T) {
	t.Run("stores the normalized canonical form and the view serves it back", func(t *testing.T) {
		h, st, _, dir := newFilesTestRouter(t, &fakeResticEngine{})
		id, root := newDocsSet(t, h, dir)

		// Wire order is deliberately non-canonical (reversed, exclusion in the
		// middle): the stored form must be the normalized canonical set
		// regardless of what order the client sent.
		w, m := patchFileSet(t, h, id, map[string]any{
			"selectedPaths": []string{
				root + "/b.md",
				"!" + root + "/tmp",
				root + "/a.md",
			},
		})
		if w.Code != http.StatusOK || m["ok"] != true {
			t.Fatalf("PATCH failed: %d %v", w.Code, m)
		}
		want := []string{root + "/a.md", root + "/b.md", "!" + root + "/tmp"}
		if got := storedFileSetSelection(t, st, id); !reflect.DeepEqual(got, want) {
			t.Fatalf("stored = %v, want %v", got, want)
		}
		// The list view carries the selection back for the tree editor.
		sets := fileSetsOf(t, h)
		if len(sets) != 1 || !reflect.DeepEqual(sets[0].SelectedPaths, want) {
			t.Fatalf("view selection = %+v, want %v", sets[0].SelectedPaths, want)
		}
	})

	t.Run("collapses a redundant descendant to its maximal root", func(t *testing.T) {
		h, st, _, dir := newFilesTestRouter(t, &fakeResticEngine{})
		id, root := newDocsSet(t, h, dir)
		w, m := patchFileSet(t, h, id, map[string]any{
			"selectedPaths": []string{root, root + "/child"},
		})
		if w.Code != http.StatusOK || m["ok"] != true {
			t.Fatalf("PATCH failed: %d %v", w.Code, m)
		}
		if got := storedFileSetSelection(t, st, id); !reflect.DeepEqual(got, []string{root}) {
			t.Fatalf("stored = %v, want [%s]", got, root)
		}
	})

	t.Run("atomic rejection keeps the prior selection byte-identical", func(t *testing.T) {
		h, st, _, dir := newFilesTestRouter(t, &fakeResticEngine{})
		id, root := newDocsSet(t, h, dir)
		prior := []string{root + "/kept"}
		if w, m := patchFileSet(t, h, id, map[string]any{"selectedPaths": prior}); w.Code != http.StatusOK || m["ok"] != true {
			t.Fatalf("seed PATCH failed: %d %v", w.Code, m)
		}

		// One escaping entry (cleans outside the root) and one sibling-prefix
		// trap (data/doc vs data/docs — a naive prefix check accepts it): the
		// whole save must be rejected before ANY store write.
		w, m := patchFileSet(t, h, id, map[string]any{
			"selectedPaths": []string{
				root + "/../escape",
				strings.TrimSuffix(root, "docs") + "doc",
			},
		})
		if w.Code != http.StatusOK || m["ok"] != false {
			t.Fatalf("expected a graceful refusal, got %d %v", w.Code, m)
		}
		if errMsg, _ := m["error"].(string); errMsg == "" {
			t.Fatalf("refusal must carry a scrubbed message, got %v", m)
		}
		if got := storedFileSetSelection(t, st, id); !reflect.DeepEqual(got, prior) {
			t.Fatalf("prior selection must be byte-identical after the refusal, got %v", got)
		}
	})

	t.Run("refuses more than 64 entries and accepts exactly 64", func(t *testing.T) {
		h, st, _, dir := newFilesTestRouter(t, &fakeResticEngine{})
		id, root := newDocsSet(t, h, dir)
		entries := func(n int) []string {
			out := make([]string, 0, n)
			for i := 0; i < n; i++ {
				out = append(out, fmt.Sprintf("%s/f%02d", root, i))
			}
			return out
		}
		w, m := patchFileSet(t, h, id, map[string]any{"selectedPaths": entries(65)})
		if w.Code != http.StatusOK || m["ok"] != false {
			t.Fatalf("65 entries must be refused, got %d %v", w.Code, m)
		}
		if got := storedFileSetSelection(t, st, id); got != nil {
			t.Fatalf("a refused save must write nothing, got %v", got)
		}
		w, m = patchFileSet(t, h, id, map[string]any{"selectedPaths": entries(64)})
		if w.Code != http.StatusOK || m["ok"] != true {
			t.Fatalf("64 entries must be accepted, got %d %v", w.Code, m)
		}
		if got := storedFileSetSelection(t, st, id); len(got) != 64 {
			t.Fatalf("stored %d entries, want 64", len(got))
		}
	})

	t.Run("an absent selectedPaths key leaves the stored selection untouched", func(t *testing.T) {
		h, st, _, dir := newFilesTestRouter(t, &fakeResticEngine{})
		id, root := newDocsSet(t, h, dir)
		prior := []string{root + "/kept"}
		if w, m := patchFileSet(t, h, id, map[string]any{"selectedPaths": prior}); m["ok"] != true {
			t.Fatalf("seed PATCH failed: %d %v", w.Code, m)
		}
		// An ordinary name edit must not clear (or rewrite) the selection —
		// the pointer-nil decode path is "untouched", not "clear".
		w, m := patchFileSet(t, h, id, map[string]any{"name": "docs2"})
		if w.Code != http.StatusOK || m["ok"] != true {
			t.Fatalf("name PATCH failed: %d %v", w.Code, m)
		}
		if got := storedFileSetSelection(t, st, id); !reflect.DeepEqual(got, prior) {
			t.Fatalf("selection = %v, want %v (an absent key never touches it)", got, prior)
		}
	})

	t.Run("changing the set path clears the stored selection", func(t *testing.T) {
		h, st, _, dir := newFilesTestRouter(t, &fakeResticEngine{})
		id, root := newDocsSet(t, h, dir)
		if w, m := patchFileSet(t, h, id, map[string]any{"selectedPaths": []string{root + "/kept"}}); m["ok"] != true {
			t.Fatalf("seed PATCH failed: %d %v", w.Code, m)
		}
		// validateFileSet stats the new path, so the folder must exist first.
		if err := os.MkdirAll(filepath.Join(dir, "data", "other"), 0o750); err != nil {
			t.Fatal(err)
		}
		w, m := patchFileSet(t, h, id, map[string]any{"path": "data/other"})
		if w.Code != http.StatusOK || m["ok"] != true {
			t.Fatalf("path PATCH failed: %d %v", w.Code, m)
		}
		if got := storedFileSetSelection(t, st, id); got != nil {
			t.Fatalf("a path edit must clear the selection to the NULL legacy state, got %v", got)
		}
	})

	t.Run("a path change wins over entries in the same request", func(t *testing.T) {
		h, st, _, dir := newFilesTestRouter(t, &fakeResticEngine{})
		id, root := newDocsSet(t, h, dir)
		if err := os.MkdirAll(filepath.Join(dir, "data", "other"), 0o750); err != nil {
			t.Fatal(err)
		}
		// Entries valid under the OLD root arrive alongside the path change:
		// clear-wins precedence means they must not survive re-anchored under
		// the new root (the client asked to move the set AND select folders —
		// honoring both would silently rewrite the selection's meaning).
		w, m := patchFileSet(t, h, id, map[string]any{
			"path":          "data/other",
			"selectedPaths": []string{root + "/kept"},
		})
		if w.Code != http.StatusOK || m["ok"] != true {
			t.Fatalf("PATCH failed: %d %v", w.Code, m)
		}
		if got := storedFileSetSelection(t, st, id); got != nil {
			t.Fatalf("clear must win over same-request entries, got %v", got)
		}
		fs, err := st.GetFileSet(id)
		if err != nil {
			t.Fatal(err)
		}
		if fs.Path != "data/other" {
			t.Fatalf("path = %q, want data/other", fs.Path)
		}
	})
}

// TestFileSetEmptySelection pins D-06 on the file-set boundary: a selection
// that normalizes to zero includes is refused with the machine-routable
// empty-selection code and a message that orients to removing the set (the
// tree cannot express "back up nothing" for a set — DELETE is the exit), and
// the refusal leaves the prior selection structurally untouched.
func TestFileSetEmptySelection(t *testing.T) {
	refused := func(t *testing.T, h http.Handler, id string, entries []string) {
		t.Helper()
		w, m := patchFileSet(t, h, id, map[string]any{"selectedPaths": entries})
		if w.Code != http.StatusOK || m["ok"] != false {
			t.Fatalf("expected a graceful refusal, got %d %v", w.Code, m)
		}
		if m["code"] != "empty-selection" {
			t.Fatalf("code = %v, want empty-selection (machine-routable)", m["code"])
		}
		if errMsg, _ := m["error"].(string); !strings.Contains(errMsg, "Remove set") {
			t.Fatalf("refusal must orient to removing the set, got %q", errMsg)
		}
	}

	t.Run("an exclusions-only selection is refused", func(t *testing.T) {
		h, st, _, dir := newFilesTestRouter(t, &fakeResticEngine{})
		id, root := newDocsSet(t, h, dir)
		refused(t, h, id, []string{"!" + root + "/x"})
		if got := storedFileSetSelection(t, st, id); got != nil {
			t.Fatalf("prior state must be untouched (NULL), got %v", got)
		}
	})

	t.Run("an empty list is refused", func(t *testing.T) {
		h, st, _, dir := newFilesTestRouter(t, &fakeResticEngine{})
		id, _ := newDocsSet(t, h, dir)
		refused(t, h, id, []string{})
		if got := storedFileSetSelection(t, st, id); got != nil {
			t.Fatalf("prior state must be untouched (NULL), got %v", got)
		}
	})

	t.Run("a refusal never clears an existing selection", func(t *testing.T) {
		h, st, _, dir := newFilesTestRouter(t, &fakeResticEngine{})
		id, root := newDocsSet(t, h, dir)
		prior := []string{root + "/kept"}
		if w, m := patchFileSet(t, h, id, map[string]any{"selectedPaths": prior}); m["ok"] != true {
			t.Fatalf("seed PATCH failed: %d %v", w.Code, m)
		}
		refused(t, h, id, []string{})
		if got := storedFileSetSelection(t, st, id); !reflect.DeepEqual(got, prior) {
			t.Fatalf("prior selection must survive the refusal byte-identically, got %v", got)
		}
	})
}

// TestFileSetSelectedPathsViewShape pins the wire contract of the view field:
// a set never touched by the tree omits selectedPaths entirely (the NULL
// legacy switch must stay distinguishable on the wire from a written
// selection), while an edited set carries the stored entries back.
func TestFileSetSelectedPathsViewShape(t *testing.T) {
	h, _, _, dir := newFilesTestRouter(t, &fakeResticEngine{})
	id, root := newDocsSet(t, h, dir)

	rawList := func() string {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/files", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("GET /api/files status = %d", w.Code)
		}
		return w.Body.String()
	}

	if body := rawList(); strings.Contains(body, "selectedPaths") {
		t.Fatalf("a never-edited set must omit selectedPaths (NULL legacy switch), got %s", body)
	}

	if w, m := patchFileSet(t, h, id, map[string]any{"selectedPaths": []string{root + "/a.md"}}); w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("PATCH failed: %d %v", w.Code, m)
	}
	if body := rawList(); !strings.Contains(body, "selectedPaths") {
		t.Fatalf("an edited set must serve selectedPaths back, got %s", body)
	}
}

// ---------------------------------------------------------------------------
// Phase 4 plan 02: the D-08 restore selection guard
// ---------------------------------------------------------------------------

// TestRestoreFileSetSelectionGuard pins the file-set twin of the container
// restore mapping guard (D-08): an IN-PLACE restore replays the set's compiled
// selection against the chosen snapshot's recorded Paths via mapRestorePaths,
// and an empty intersection is refused synchronously in prepare — before any
// destructive work starts. The to-folder route deliberately keeps its
// whole-snapshot-subtree semantics (Open Question 1).
func TestRestoreFileSetSelectionGuard(t *testing.T) {
	t.Run("old mono-path snapshot still restores a multi-root selection in place", func(t *testing.T) {
		// The snapshot predates the tree: one whole-root Paths entry, the shape
		// every pre-phase backup produced. mapRestorePaths' pass-2 fallback
		// maps both stored branches onto that ancestor, so the restore
		// proceeds exactly as before the selection existed.
		eng := &fakeResticEngine{}
		h, _, svc, dir := newFilesTestRouter(t, eng)
		eng.snaps = []restic.Snapshot{
			{ID: "deadbeef12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:docs"}, Paths: []string{dir + "/data/docs"}},
		}
		id, root := newDocsSet(t, h, dir)
		if w, m := patchFileSet(t, h, id, map[string]any{
			"selectedPaths": []string{root + "/keep-a", root + "/keep-b"},
		}); w.Code != http.StatusOK || m["ok"] != true {
			t.Fatalf("seed PATCH failed: %d %v", w.Code, m)
		}

		w, m := doJSON(t, h, http.MethodPost, "/api/files/sets/"+id+"/restore", `{"snapshotId":"deadbeef12345678","confirm":true}`)
		if w.Code != http.StatusOK || m["ok"] != true || m["started"] != true {
			t.Fatalf("expected ok/started, got %d %v", w.Code, m)
		}
		waitForBackupDone(t, svc)
		repo := dir + "/backups/files"
		want := repo + ":deadbeef12345678:" + dir + "/data/docs"
		if len(eng.restored) != 1 || eng.restored[0] != want {
			t.Fatalf("restored = %v, want [%s]", eng.restored, want)
		}
	})

	t.Run("disjoint snapshot paths abort before any destructive work", func(t *testing.T) {
		// The selection's branches and the snapshot's recorded path share no
		// ancestor/descendant relation: restoring would overwrite the source
		// folder with a snapshot that contains none of what the set now
		// selects. The refusal must land synchronously (prepare), with zero
		// restic calls.
		eng := &fakeResticEngine{}
		h, _, svc, dir := newFilesTestRouter(t, eng)
		id, root := newDocsSet(t, h, dir)
		// Seeded after the create so its leftover check does not see the
		// snapshot; the restore guard is what this subtest exercises.
		eng.snaps = []restic.Snapshot{
			{ID: "deadbeef12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:docs"}, Paths: []string{dir + "/data/docs/elsewhere"}},
		}
		if w, m := patchFileSet(t, h, id, map[string]any{
			"selectedPaths": []string{root + "/keep-a"},
		}); w.Code != http.StatusOK || m["ok"] != true {
			t.Fatalf("seed PATCH failed: %d %v", w.Code, m)
		}

		w, m := doJSON(t, h, http.MethodPost, "/api/files/sets/"+id+"/restore", `{"snapshotId":"deadbeef12345678","confirm":true}`)
		if w.Code != http.StatusOK || m["ok"] != false {
			t.Fatalf("expected a synchronous refusal, got %d %v", w.Code, m)
		}
		if errMsg, _ := m["error"].(string); !strings.Contains(errMsg, "nothing to restore") {
			t.Fatalf("expected the nothing-to-restore error, got %q", errMsg)
		}
		waitForBackupDone(t, svc)
		if len(eng.restored) != 0 {
			t.Fatalf("a refused restore must start no restic work, got %v", eng.restored)
		}
	})

	t.Run("to-folder route keeps whole-snapshot semantics even when the selection maps empty", func(t *testing.T) {
		// A to-folder restore is non-destructive and takes its subtree from
		// the snapshot, not the stored selection, so a selection disjoint from
		// the snapshot's path must not abort it.
		eng := &fakeResticEngine{}
		h, _, svc, dir := newFilesTestRouter(t, eng)
		id, root := newDocsSet(t, h, dir)
		// Seeded after the create, as in the subtest above.
		eng.snaps = []restic.Snapshot{
			{ID: "deadbeef12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:docs"}, Paths: []string{"/host/olduser/data/docs"}},
		}
		if w, m := patchFileSet(t, h, id, map[string]any{
			"selectedPaths": []string{root + "/keep-a"},
		}); w.Code != http.StatusOK || m["ok"] != true {
			t.Fatalf("seed PATCH failed: %d %v", w.Code, m)
		}

		w, m := doJSON(t, h, http.MethodPost, "/api/files/sets/"+id+"/restore", `{"snapshotId":"deadbeef12345678","targetPath":"restore-here/docs"}`)
		if w.Code != http.StatusOK || m["ok"] != true || m["started"] != true {
			t.Fatalf("expected ok/started, got %d %v", w.Code, m)
		}
		waitForBackupDone(t, svc)
		repo := dir + "/backups/files"
		want := repo + ":deadbeef12345678:/host/olduser/data/docs->" + dir + "/restore-here/docs"
		if len(eng.restored) != 1 || eng.restored[0] != want {
			t.Fatalf("restored = %v, want [%s]", eng.restored, want)
		}
	})

	t.Run("NULL selection compiles to the legacy root and maps a mono-path snapshot", func(t *testing.T) {
		// The never-tree-edited set: the guard's compile is the legacy single
		// positional, which EQUALS the snapshot's recorded path — the restore
		// proceeds, byte-compat with the pre-phase behavior.
		eng := &fakeResticEngine{}
		h, _, svc, dir := newFilesTestRouter(t, eng)
		eng.snaps = []restic.Snapshot{
			{ID: "deadbeef12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:docs"}, Paths: []string{dir + "/data/docs"}},
		}
		id, _ := newDocsSet(t, h, dir)

		w, m := doJSON(t, h, http.MethodPost, "/api/files/sets/"+id+"/restore", `{"snapshotId":"deadbeef12345678","confirm":true}`)
		if w.Code != http.StatusOK || m["ok"] != true || m["started"] != true {
			t.Fatalf("expected ok/started, got %d %v", w.Code, m)
		}
		waitForBackupDone(t, svc)
		repo := dir + "/backups/files"
		want := repo + ":deadbeef12345678:" + dir + "/data/docs"
		if len(eng.restored) != 1 || eng.restored[0] != want {
			t.Fatalf("restored = %v, want [%s]", eng.restored, want)
		}
	})
}

// TestReleaseNotesHandler covers the "What's new" dialog's backend (#54, #68):
// there was no existing coverage of this handler at all. It confirms the
// embedded-notes lookup, the ok=false degrade path for a version with no
// bundled notes, and the version-defaults-to-the-running-build behavior — the
// end-to-end mechanism a browser report ("Couldn't load the release notes
// here") can't otherwise be distinguished from a client-side/network issue.
func TestReleaseNotesHandler(t *testing.T) {
	h, _ := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})

	w, m := doJSON(t, h, http.MethodGet, "/api/release-notes?version=v6.1.0", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	if m["ok"] != true {
		t.Fatalf("expected ok=true for an embedded version, got %v", m)
	}
	if body, _ := m["body"].(string); body == "" {
		t.Fatalf("expected a non-empty body, got %v", m)
	}
	if m["version"] != "v6.1.0" {
		t.Fatalf("version = %v, want v6.1.0", m["version"])
	}

	// A version with notes neither here nor on GitHub degrades to ok=false
	// (the dialog then shows its GitHub-link fallback) instead of erroring.
	api.NoGitHubNotes(t)
	_, m = doJSON(t, h, http.MethodGet, "/api/release-notes?version=v0.0.1", "")
	if m["ok"] != false {
		t.Fatalf("expected ok=false for a version with no bundled notes, got %v", m)
	}

	// version defaults to the running build when the query param is omitted.
	prev := api.Version
	api.Version = "v6.1.0"
	defer func() { api.Version = prev }()
	_, m = doJSON(t, h, http.MethodGet, "/api/release-notes", "")
	if m["ok"] != true || m["version"] != "v6.1.0" {
		t.Fatalf("default-to-running-version result = %v", m)
	}
}

func TestReleaseVersionsListsWhatAnUpdateSkipped(t *testing.T) {
	h, _ := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
	prev := api.Version
	api.Version = "v8.12.1+main.abc1"
	defer func() { api.Version = prev }()

	_, m := doJSON(t, h, http.MethodGet, "/api/release-notes/versions?from=v8.10.0", "")
	got, _ := m["versions"].([]any)
	if m["ok"] != true || len(got) != 3 || got[0] != "v8.12.1" || got[2] != "v8.11.0" {
		t.Fatalf("versions after v8.10.0 up to v8.12.1 = %v", m)
	}
}

// TestMountsExcluded pins the mounts endpoint's exclusions contract (the read
// side of INTEG-04): stored "!-prefixed entries render in a top-level excluded
// array in HOST form and never leak into custom as stale Exists:false phantom
// paths (01-RESEARCH.md Pitfall 3 — the interim window recorded by plan 01-01),
// MountInfo.Selected keeps its include-only semantics, and an include-only
// save's response is unchanged apart from the additive empty (never null)
// excluded field.
func TestMountsExcluded(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{
		AppKey: strings.Repeat("a", 64), DataDir: dir,
		HostMountRoot: root, HostSourceRoot: "/mnt",
	}
	st := newMemStore(t)
	mustSettings(t, st)
	d := &fakeServiceDocker{inspect: model.Inspect{
		Name: "/plex", Image: "plex:latest",
		Mounts: []model.Mount{
			{Type: "bind", Source: "/mnt/user/appdata/plex", Destination: "/config"},
		},
	}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	sched := schedule.New(func(string) error { return nil }, st.ListTargets)
	h := api.NewHandler(cfg, st, d, svc, sched, spike.DefaultProbes()).Router()

	hostPlex := "/mnt/user/appdata/plex"
	patch := func(paths []string) map[string]any {
		t.Helper()
		b, err := json.Marshal(map[string]any{"backupPaths": paths})
		if err != nil {
			t.Fatal(err)
		}
		_, m := doJSON(t, h, http.MethodPatch, "/api/containers/plex", string(b))
		return m
	}
	getMounts := func() map[string]any {
		t.Helper()
		_, m := doJSON(t, h, http.MethodGet, "/api/containers/plex/mounts", "")
		if m["ok"] != true {
			t.Fatalf("mounts list must succeed, got %v", m)
		}
		return m
	}
	mountByDest := func(m map[string]any, dest string) map[string]any {
		t.Helper()
		ms, _ := m["mounts"].([]any)
		for _, e := range ms {
			if mm, ok := e.(map[string]any); ok && mm["dest"] == dest {
				return mm
			}
		}
		t.Fatalf("no mount with dest %q in %+v", dest, m)
		return nil
	}
	customPaths := func(m map[string]any) []string {
		t.Helper()
		cs, _ := m["custom"].([]any)
		out := make([]string, 0, len(cs))
		for _, e := range cs {
			if cm, ok := e.(map[string]any); ok {
				out = append(out, fmt.Sprint(cm["path"]))
			}
		}
		return out
	}

	// Mixed save: the root is a selected mount, the branch is a first-class
	// excluded entry (host form), and neither shows up as a custom path.
	if m := patch([]string{hostPlex, "!" + hostPlex + "/transcoding"}); m["ok"] != true {
		t.Fatalf("mixed save must succeed: %v", m)
	}
	m := getMounts()
	if got := mountByDest(m, "/config")["selected"]; got != true {
		t.Fatalf("included root must select its mount, got %v", got)
	}
	excluded, ok := m["excluded"].([]any)
	if !ok {
		t.Fatalf("excluded must be a JSON array, got %T (%v)", m["excluded"], m)
	}
	if len(excluded) != 1 || excluded[0] != hostPlex+"/transcoding" {
		t.Fatalf("excluded = %v, want [%s] in HOST form", excluded, hostPlex+"/transcoding")
	}
	for _, cp := range customPaths(m) {
		if strings.Contains(cp, "transcoding") {
			t.Fatalf("an exclusion must never render as a custom path, got %q", cp)
		}
	}

	// Exclusions-only save (the deselected branch is the mount root itself, the
	// strongest discriminator: a raw-list selSet would wrongly match the
	// mount): the entry shows up in excluded, the mount is NOT selected
	// (Selected is computed from includes only), and no Exists:false phantom
	// custom path is fabricated.
	if m := patch([]string{"!" + hostPlex}); m["ok"] != true {
		t.Fatalf("exclusions-only save must succeed: %v", m)
	}
	m = getMounts()
	excluded, ok = m["excluded"].([]any)
	if !ok || len(excluded) != 1 || excluded[0] != hostPlex {
		t.Fatalf("excluded = %v (%T), want [%s]", m["excluded"], m["excluded"], hostPlex)
	}
	if got := mountByDest(m, "/config")["selected"]; got == true {
		t.Fatal("an exclusion must never mark a mount selected")
	}
	if cps := customPaths(m); len(cps) != 0 {
		t.Fatalf("exclusions-only save must fabricate no custom paths, got %v", cps)
	}

	// Include-only save: today's behavior byte-for-byte apart from the additive
	// excluded field, which is an empty ARRAY, never null.
	if m := patch([]string{hostPlex}); m["ok"] != true {
		t.Fatalf("include-only save must succeed: %v", m)
	}
	m = getMounts()
	excluded, ok = m["excluded"].([]any)
	if !ok {
		t.Fatalf("excluded must be an empty array, not null: %T (%v)", m["excluded"], m)
	}
	if len(excluded) != 0 {
		t.Fatalf("excluded = %v, want empty", excluded)
	}
	if got := mountByDest(m, "/config")["selected"]; got != true {
		t.Fatalf("include-only behavior must be unchanged, selected = %v", got)
	}
	if cps := customPaths(m); len(cps) != 0 {
		t.Fatalf("include-only save must fabricate no custom paths, got %v", cps)
	}
}

// TestEmptySelectionGuard pins the PATCH boundary's empty-selection guard
// (the write side of INTEG-04): a tree-sourced save that normalizes to NOTHING
// is refused with a machine-routable code when a non-empty selection is stored
// to protect — a bare [] silently re-enables automatic appdata detection, the
// exact surprise deselect-all must never produce (threat T-01-13). Strictly
// source-gated per RESEARCH Open Question 2: legacy clients (no
// selectionSource) and unknown source values keep today's clears-to-auto
// behavior byte-for-byte, an exclusions-only save IS the explicitly-deselected
// state and passes (D-03), and a fresh container has nothing to protect.
func TestEmptySelectionGuard(t *testing.T) {
	// harness builds a router whose HostSourceRoot=/mnt sits on a temp
	// HostMountRoot (split-root translation), mirroring
	// TestServiceContainerMountsAndSelection.
	harness := func(t *testing.T) (http.Handler, *store.Repo, string) {
		t.Helper()
		dir := t.TempDir()
		root := filepath.ToSlash(dir)
		cfg := config.Config{
			AppKey: strings.Repeat("a", 64), DataDir: dir,
			HostMountRoot: root, HostSourceRoot: "/mnt",
		}
		st := newMemStore(t)
		mustSettings(t, st)
		d := &fakeServiceDocker{}
		svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
		t.Cleanup(svc.WaitForSamples)
		sched := schedule.New(func(string) error { return nil }, st.ListTargets)
		h := api.NewHandler(cfg, st, d, svc, sched, spike.DefaultProbes()).Router()
		return h, st, root
	}
	patch := func(t *testing.T, h http.Handler, name string, body map[string]any) map[string]any {
		t.Helper()
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		_, m := doJSON(t, h, http.MethodPatch, "/api/containers/"+name, string(b))
		return m
	}
	// preSave stores a non-empty explicit selection and asserts it landed.
	preSave := func(t *testing.T, h http.Handler, st *store.Repo, root string) {
		t.Helper()
		if m := patch(t, h, "plex", map[string]any{"backupPaths": []string{"/mnt/user/appdata/plex"}}); m["ok"] != true {
			t.Fatalf("prior save must succeed: %v", m)
		}
		tg, err := st.GetTargetByContainer("plex")
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{root + "/user/appdata/plex"}; !reflect.DeepEqual(tg.SelectedPaths, want) {
			t.Fatalf("prior selection = %v, want %v", tg.SelectedPaths, want)
		}
	}

	t.Run("tree-source empty list over a non-empty selection is refused", func(t *testing.T) {
		h, st, root := harness(t)
		preSave(t, h, st, root)
		m := patch(t, h, "plex", map[string]any{"backupPaths": []string{}, "selectionSource": "tree"})
		if m["ok"] != false {
			t.Fatalf("tree-source deselect-everything must be refused, got %v", m)
		}
		if m["code"] != "empty-selection" {
			t.Fatalf("code = %v, want empty-selection (machine-routable)", m["code"])
		}
		if errMsg, _ := m["error"].(string); errMsg == "" {
			t.Fatalf("refusal must carry a scrubbed error message, got %v", m)
		}
		tg, err := st.GetTargetByContainer("plex")
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{root + "/user/appdata/plex"}; !reflect.DeepEqual(tg.SelectedPaths, want) {
			t.Fatalf("stored selection must be untouched after a refusal, got %v", tg.SelectedPaths)
		}
	})

	t.Run("legacy empty list still clears to auto-detection", func(t *testing.T) {
		h, st, root := harness(t)
		preSave(t, h, st, root)
		// No selectionSource field at all — the legacy client shape.
		m := patch(t, h, "plex", map[string]any{"backupPaths": []string{}})
		if m["ok"] != true {
			t.Fatalf("legacy empty list must clear byte-for-byte as today, got %v", m)
		}
		tg, err := st.GetTargetByContainer("plex")
		if err != nil {
			t.Fatal(err)
		}
		if len(tg.SelectedPaths) != 0 {
			t.Fatalf("legacy empty list must persist [] (auto-detect), got %v", tg.SelectedPaths)
		}
	})

	t.Run("exclusions-only tree save is accepted", func(t *testing.T) {
		h, st, root := harness(t)
		preSave(t, h, st, root)
		// An exclusions-only result is non-empty: it IS the explicitly
		// deselected state (D-03), never refused — even from the tree source.
		m := patch(t, h, "plex", map[string]any{
			"backupPaths":     []string{"!/mnt/user/appdata/plex/transcoding"},
			"selectionSource": "tree",
		})
		if m["ok"] != true {
			t.Fatalf("exclusions-only save must succeed, got %v", m)
		}
		tg, err := st.GetTargetByContainer("plex")
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"!" + root + "/user/appdata/plex/transcoding"}
		if !reflect.DeepEqual(tg.SelectedPaths, want) {
			t.Fatalf("stored selection = %v, want %v", tg.SelectedPaths, want)
		}
	})

	t.Run("unknown selectionSource is ignored", func(t *testing.T) {
		h, st, root := harness(t)
		preSave(t, h, st, root)
		// Only the literal "tree" carries meaning; any other value is treated
		// as absent, so no source value can fail a save (T-01-14).
		m := patch(t, h, "plex", map[string]any{
			"backupPaths":     []string{},
			"selectionSource": "future-client-value",
		})
		if m["ok"] != true {
			t.Fatalf("unknown source must behave exactly as absent, got %v", m)
		}
		tg, err := st.GetTargetByContainer("plex")
		if err != nil {
			t.Fatal(err)
		}
		if len(tg.SelectedPaths) != 0 {
			t.Fatalf("unknown-source empty list must clear to auto-detect, got %v", tg.SelectedPaths)
		}
	})

	t.Run("fresh container has nothing to protect", func(t *testing.T) {
		h, st, _ := harness(t)
		// No prior selection exists: a tree-source empty list is a no-op save,
		// not a destructive deselect, so it must succeed.
		m := patch(t, h, "fresh", map[string]any{"backupPaths": []string{}, "selectionSource": "tree"})
		if m["ok"] != true {
			t.Fatalf("fresh container tree-source empty list must succeed, got %v", m)
		}
		tg, err := st.GetTargetByContainer("fresh")
		if err != nil {
			t.Fatal(err)
		}
		if len(tg.SelectedPaths) != 0 {
			t.Fatalf("stored selection = %v, want empty", tg.SelectedPaths)
		}
	})
}

// TestTakeOverContainerRoute pins POST /api/containers/{name}/takeover
// {"from":"<old name>"}: the not-installed entry moves onto {name} and the old
// name becomes an alias.
func TestTakeOverContainerRoute(t *testing.T) {
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{{Name: "radarr"}}}
	h, st := newTestRouter(t, d, &fakeResticEngine{})
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies"}); err != nil {
		t.Fatal(err)
	}
	w, m := doJSON(t, h, http.MethodPost, "/api/containers/radarr/takeover", `{"from":"radarr-movies"}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("takeover failed: %d %v", w.Code, m)
	}
	tg, err := st.GetTargetByContainer("radarr")
	if err != nil {
		t.Fatal("entry must now live under the new name")
	}
	names, _ := st.AliasNames("container", tg.ID)
	if len(names) != 1 || names[0] != "radarr-movies" {
		t.Fatalf("alias = %v", names)
	}
}

// TestTakeOverContainerRouteRejectsBadFrom: decodeBody only proves the body is
// JSON, so the route validates "from" before it can reach
// target_aliases.old_name.
func TestTakeOverContainerRouteRejectsBadFrom(t *testing.T) {
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{{Name: "radarr"}}}
	h, _ := newTestRouter(t, d, &fakeResticEngine{})
	w, m := doJSON(t, h, http.MethodPost, "/api/containers/radarr/takeover", `{"from":"../etc/passwd"}`)
	if w.Code != http.StatusBadRequest || m["ok"] == true {
		t.Fatalf("an invalid 'from' name must be refused at the boundary, got %d %v", w.Code, m)
	}
}

// TestUnlinkContainerAliasRoute pins DELETE /api/containers/{name}/alias/{old},
// the reverse of the takeover route: the entry goes back to its old name.
func TestUnlinkContainerAliasRoute(t *testing.T) {
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{{Name: "radarr"}}}
	h, st := newTestRouter(t, d, &fakeResticEngine{})
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies"}); err != nil {
		t.Fatal(err)
	}
	if w, m := doJSON(t, h, http.MethodPost, "/api/containers/radarr/takeover", `{"from":"radarr-movies"}`); w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("setup takeover failed: %d %v", w.Code, m)
	}

	w, m := doJSON(t, h, http.MethodDelete, "/api/containers/radarr/alias/radarr-movies", "")
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("unlink failed: %d %v", w.Code, m)
	}
	if _, err := st.GetTargetByContainer("radarr-movies"); err != nil {
		t.Fatal("entry must be back under its old name")
	}
	if _, err := st.GetTargetByContainer("radarr"); err == nil {
		t.Fatal("the taken-over name must no longer have an entry of its own")
	}
}

// TestPatchContainerDBDumpFields pins the write side of the per-container dump
// switches: both fields are pointers, so a PATCH that carries one leaves the
// other alone, a container without a target row gets one, and an engine the
// dump scripts do not know is refused at the boundary rather than stored.
func TestPatchContainerDBDumpFields(t *testing.T) {
	stored := func(t *testing.T, st *store.Repo) store.Target {
		t.Helper()
		tg, err := st.GetTargetByContainer("pg")
		if err != nil {
			t.Fatal(err)
		}
		return tg
	}

	t.Run("the toggle persists for a container with no target row", func(t *testing.T) {
		h, st := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
		_, m := doJSON(t, h, http.MethodPatch, "/api/containers/pg", `{"dbDumpOff":true}`)
		if m["ok"] != true {
			t.Fatalf("patch must succeed, got %v", m)
		}
		if !stored(t, st).DBDumpOff {
			t.Fatal("the stored target must carry the opt-out")
		}
	})

	t.Run("the engine persists and the toggle stays untouched", func(t *testing.T) {
		h, st := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
		if _, m := doJSON(t, h, http.MethodPatch, "/api/containers/pg", `{"dbDumpOff":true}`); m["ok"] != true {
			t.Fatalf("seed patch must succeed, got %v", m)
		}
		_, m := doJSON(t, h, http.MethodPatch, "/api/containers/pg", `{"dbDumpEngine":"mariadb"}`)
		if m["ok"] != true {
			t.Fatalf("patch must succeed, got %v", m)
		}
		tg := stored(t, st)
		if tg.DBDumpEngine != "mariadb" {
			t.Errorf("stored engine = %q, want mariadb", tg.DBDumpEngine)
		}
		if !tg.DBDumpOff {
			t.Error("a patch that names only the engine must leave the opt-out alone")
		}
	})

	t.Run("an unknown engine is refused with 400", func(t *testing.T) {
		h, st := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
		w, m := doJSON(t, h, http.MethodPatch, "/api/containers/pg", `{"dbDumpEngine":"oracle"}`)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", w.Code)
		}
		if m["ok"] == true {
			t.Fatal("an engine no dump script knows must not be stored")
		}
		if _, err := st.GetTargetByContainer("pg"); err == nil {
			t.Fatal("a refused engine must not create a target row")
		}
	})

	t.Run("the engine can be cleared", func(t *testing.T) {
		h, st := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
		if _, m := doJSON(t, h, http.MethodPatch, "/api/containers/pg", `{"dbDumpEngine":"postgres"}`); m["ok"] != true {
			t.Fatalf("seed patch must succeed, got %v", m)
		}
		if _, m := doJSON(t, h, http.MethodPatch, "/api/containers/pg", `{"dbDumpEngine":""}`); m["ok"] != true {
			t.Fatalf("patch must succeed, got %v", m)
		}
		if got := stored(t, st).DBDumpEngine; got != "" {
			t.Fatalf("stored engine = %q, want it cleared", got)
		}
	})
}

// dbFieldsRouterHarness wires a router over a host mount that really holds the
// appdata folder of one database container, so the data coverage of that row is
// computed from paths that exist rather than from a fake answer.
func dbFieldsRouterHarness(t *testing.T, d *fakeServiceDocker) (http.Handler, *store.Repo) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "user", "appdata", "immich_postgres"), 0o750); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{
		AppKey: strings.Repeat("a", 64), DataDir: dir,
		HostMountRoot: dir, HostSourceRoot: "/mnt", DataRootSegments: []string{"appdata"},
	}
	st := newMemStore(t)
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	sched := schedule.New(func(string) error { return nil }, st.ListTargets)
	return api.NewHandler(cfg, st, d, svc, sched, spike.DefaultProbes()).Router(), st
}

// containerRows indexes the list response by container name.
func containerRows(t *testing.T, m map[string]any) map[string]map[string]any {
	t.Helper()
	rows, _ := m["containers"].([]any)
	out := make(map[string]map[string]any, len(rows))
	for _, r := range rows {
		row, _ := r.(map[string]any)
		name, _ := row["name"].(string)
		out[name] = row
	}
	return out
}

// TestListContainersDBFields pins the read side of the Containers page: every
// row says what would be dumped and what stands in the way, the rows that
// cannot be a database are never inspected, and a container whose image is a
// bare digest after an update is resolved through the one inspect it gets.
func TestListContainersDBFields(t *testing.T) {
	d := &fakeServiceDocker{
		listOut: []dockercli.ContainerInfo{
			{Name: "immich_postgres", Image: "ghcr.io/immich-app/postgres:14-vectorchord0.4.3"},
			{Name: "plex", Image: "plexinc/pms-docker:latest"},
			{Name: "nextcloud_db", Image: "acme/my-mariadb:1"},
			{Name: "wiki_db", Image: "postgres:16", Labels: map[string]string{"bombvault.dbdump": "false"}},
			{Name: "dangling_db", Image: "sha256:9f2c1e"},
		},
		inspects: map[string]model.Inspect{
			"immich_postgres": {Running: true, Config: model.Config{
				Image: "ghcr.io/immich-app/postgres:14-vectorchord0.4.3",
				Env:   []string{"POSTGRES_PASSWORD=secret"},
			}, Mounts: []model.Mount{
				{Type: "bind", Source: "/mnt/user/appdata/immich_postgres", Destination: "/var/lib/postgresql/data"},
			}},
			"nextcloud_db": {Running: true, Config: model.Config{
				Image: "acme/my-mariadb:1",
				Env:   []string{"MARIADB_ROOT_PASSWORD=secret"},
			}},
			"wiki_db": {Running: true, Config: model.Config{
				Image:  "postgres:16",
				Labels: map[string]string{"bombvault.dbdump": "false"},
			}},
			"dangling_db": {Running: true, Config: model.Config{Image: "postgres:16"}},
		},
	}
	h, st := dbFieldsRouterHarness(t, d)

	if _, err := st.UpsertTarget(store.Target{ContainerName: "immich_postgres", PreHook: "pg_dump -U postgres app > /tmp/x.sql"}); err != nil {
		t.Fatal(err)
	}
	tg, err := st.GetTargetByContainer("immich_postgres")
	if err != nil {
		t.Fatal(err)
	}
	runID, err := st.StartRun(tg.ID, "dbdump")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.FinishRun(runID, "failed", "", 0, "database dump failed: the database refused the login: role does not exist"); err != nil {
		t.Fatal(err)
	}

	_, m := doJSON(t, h, http.MethodGet, "/api/containers", "")
	if m["ok"] != true {
		t.Fatalf("list must succeed, got %v", m)
	}
	rows := containerRows(t, m)

	t.Run("a curated database carries engine, tier, coverage and its last dump", func(t *testing.T) {
		row := rows["immich_postgres"]
		if row["dbEngine"] != "postgres" || row["dbTier"] != "curated" {
			t.Fatalf("engine/tier = %v/%v, want postgres/curated", row["dbEngine"], row["dbTier"])
		}
		if row["dbDataCoverage"] != "stopped" {
			t.Errorf("coverage = %v, want stopped: the data folder is inside the container's own backup", row["dbDataCoverage"])
		}
		if row["dbDumpHookOverlap"] != true {
			t.Error("a stored pre-hook that already runs pg_dump must be reported")
		}
		last, _ := row["lastDbDump"].(map[string]any)
		if last == nil || last["status"] != "failed" {
			t.Fatalf("lastDbDump = %v, want the failed run", row["lastDbDump"])
		}
		if detail, _ := last["error"].(string); !strings.HasPrefix(detail, "database dump failed: ") {
			t.Errorf("lastDbDump error = %q", detail)
		}
	})

	t.Run("a container that cannot be a database carries zero values", func(t *testing.T) {
		row := rows["plex"]
		for _, field := range []string{"dbEngine", "dbSuggestedEngine", "dbTier", "dbDumpEngine", "dbDataCoverage"} {
			if row[field] != "" {
				t.Errorf("%s = %v, want empty", field, row[field])
			}
		}
		if row["dbDumpOff"] != false || row["dbDumpLabelOff"] != false || row["dbDumpHookOverlap"] != false {
			t.Error("a non-database row must carry no switch state")
		}
		if _, ok := row["lastDbDump"]; ok {
			t.Error("a non-database row must not carry a last dump")
		}
		for _, call := range d.calls {
			if call == "inspect:plex" {
				t.Fatal("a row that cannot be a database must not cost an inspect")
			}
		}
	})

	t.Run("a lookalike offers its guess until an engine is chosen", func(t *testing.T) {
		row := rows["nextcloud_db"]
		if row["dbEngine"] != "" || row["dbSuggestedEngine"] != "mariadb" || row["dbTier"] != "lookalike" {
			t.Fatalf("engine/suggested/tier = %v/%v/%v", row["dbEngine"], row["dbSuggestedEngine"], row["dbTier"])
		}
		if row["dbDataCoverage"] != "unknown" {
			t.Errorf("coverage = %v, want unknown: no mount holds the data directory", row["dbDataCoverage"])
		}
	})

	t.Run("a label that switches the dump off is reported", func(t *testing.T) {
		row := rows["wiki_db"]
		if row["dbDumpLabelOff"] != true {
			t.Fatal("the label veto must reach the row, or the page shows a toggle that does nothing")
		}
		if row["dbEngine"] != "postgres" {
			t.Errorf("engine = %v, want the image's engine even with the label off", row["dbEngine"])
		}
	})

	t.Run("a dangling image is resolved through the inspect", func(t *testing.T) {
		row := rows["dangling_db"]
		if row["dbEngine"] != "postgres" || row["dbTier"] != "curated" {
			t.Fatalf("engine/tier = %v/%v, want the image the inspect names", row["dbEngine"], row["dbTier"])
		}
		inspects := 0
		for _, call := range d.calls {
			if call == "inspect:dangling_db" {
				inspects++
			}
		}
		if inspects != 1 {
			t.Fatalf("%d inspects of one row, want one", inspects)
		}
	})

	t.Run("the global switch reaches every row", func(t *testing.T) {
		if rows["immich_postgres"]["dbDumpsGlobalOff"] != false {
			t.Fatal("dumps are on by default")
		}
		s, err := st.GetSettings()
		if err != nil {
			t.Fatal(err)
		}
		s.DBDumpsEnabled = false
		if err := st.UpdateSettings(s); err != nil {
			t.Fatal(err)
		}
		_, m := doJSON(t, h, http.MethodGet, "/api/containers", "")
		if containerRows(t, m)["immich_postgres"]["dbDumpsGlobalOff"] != true {
			t.Fatal("the Containers page never loads settings, so the row has to carry the global switch")
		}
	})
}

// TestPutSettingsWithoutDBDumpsFieldKeepsIt: the GET always names the switch,
// but a tab that was loaded before this release submits the old shape, and
// every other bool in the body is copied as it stands. Absent has to mean keep,
// or an unrelated save switches the dumps off.
func TestPutSettingsWithoutDBDumpsFieldKeepsIt(t *testing.T) {
	h, st := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})

	_, m := doJSON(t, h, http.MethodGet, "/api/settings", "")
	settings, _ := m["settings"].(map[string]any)
	if settings["dbDumpsEnabled"] != true {
		t.Fatalf("dbDumpsEnabled = %v, want true by default", settings["dbDumpsEnabled"])
	}

	const oldShape = `{
		"containersPath": "backups/c",
		"containersSchedule": "off",
		"vmsSchedule": "off",
		"flashSchedule": "off"
	}`
	if w, env := doJSON(t, h, http.MethodPut, "/api/settings", oldShape); w.Code != http.StatusOK || env["ok"] != true {
		t.Fatalf("put status = %d body = %v", w.Code, env)
	}
	stored, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if !stored.DBDumpsEnabled {
		t.Fatal("a body that does not know the switch must leave it on")
	}

	const off = `{
		"containersPath": "backups/c",
		"containersSchedule": "off",
		"vmsSchedule": "off",
		"flashSchedule": "off",
		"dbDumpsEnabled": false
	}`
	if w, env := doJSON(t, h, http.MethodPut, "/api/settings", off); w.Code != http.StatusOK || env["ok"] != true {
		t.Fatalf("put status = %d body = %v", w.Code, env)
	}
	stored, err = st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if stored.DBDumpsEnabled {
		t.Fatal("a body that names the switch must be able to switch it off")
	}
}
