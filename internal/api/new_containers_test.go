package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/schedule"
	"github.com/junkerderprovinz/bombvault/internal/spike"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

func includeNew(t *testing.T, st *store.Repo) {
	t.Helper()
	s := mustSettings(t, st)
	s.IncludeNewContainers = true
	s.ContainersEnabled = true
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
}

func scheduledContainers(t *testing.T, st *store.Repo) []string {
	t.Helper()
	targets, err := st.ListTargets()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tg := range targets {
		if tg.IncludeInSchedule {
			names = append(names, tg.ContainerName)
		}
	}
	slices.Sort(names)
	return names
}

func TestNewContainersEnterTheSchedule(t *testing.T) {
	job := sharingContainer("nightly-job", "", true)
	job.HostConfig.AutoRemove = true
	d := newSharingDocker(
		sharingContainer("plex", "", true),
		sharingContainer("paused", "", true),
		sharingContainer("declined", "", true),
		sharingContainer("copy", "", false),
		sharingContainer("bombvault", "", true),
		job,
	)
	d.selfName = "bombvault"
	for i := range d.listOut {
		if d.listOut[i].Name == "copy" {
			d.listOut[i].Labels = map[string]string{"bombvault.restored-from": "plex"}
		}
	}
	svc, st := sharingService(t, d)
	if err := svc.SetInclude(context.Background(), "paused", false); err != nil {
		t.Fatal(err)
	}
	if err := st.DeclineBackup(store.BackupEntry{Kind: "container", Key: "declined"}); err != nil {
		t.Fatal(err)
	}

	svc.IncludeNewContainers(context.Background())
	if got := scheduledContainers(t, st); len(got) > 0 {
		t.Fatalf("scheduled with the switch off: %v", got)
	}

	includeNew(t, st)
	svc.IncludeNewContainers(context.Background())
	if got := scheduledContainers(t, st); !slices.Equal(got, []string{"plex"}) {
		t.Fatalf("scheduled = %v, want plex alone", got)
	}

	if err := svc.SetInclude(context.Background(), "plex", false); err != nil {
		t.Fatal(err)
	}
	svc.IncludeNewContainers(context.Background())
	if got := scheduledContainers(t, st); len(got) > 0 {
		t.Fatalf("a container taken out came back: %v", got)
	}
}

func TestANewContainerIsListedInTheSchedule(t *testing.T) {
	d := newSharingDocker(sharingContainer("plex", "", true))
	svc, st := sharingService(t, d)
	includeNew(t, st)
	h := api.NewHandler(config.Config{AppKey: strings.Repeat("a", 64)}, st, d, svc, schedule.New(nil, st.ListTargetsScheduleOrder), spike.DefaultProbes()).Router()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/containers", nil))
	var out struct {
		Containers []struct {
			Name              string `json:"name"`
			IncludeInSchedule bool   `json:"includeInSchedule"`
		} `json:"containers"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("%v: %s", err, w.Body)
	}
	if len(out.Containers) != 1 || !out.Containers[0].IncludeInSchedule {
		t.Fatalf("containers = %+v", out.Containers)
	}
}

func TestBackupEverythingTakesNewContainersAlong(t *testing.T) {
	d := newSharingDocker(sharingContainer("plex", "", true))
	svc, st := sharingService(t, d)
	includeNew(t, st)
	if _, err := svc.BackupEverything(context.Background()); err != nil {
		t.Fatal(err)
	}
	if run := lastBackupRun(t, st, "plex"); run == nil || run.Status != "success" {
		t.Fatalf("run = %+v", run)
	}
}
