package api_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/notify"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/schedule"
	"github.com/junkerderprovinz/bombvault/internal/store"
	kit "github.com/junkerderprovinz/parleyport/kit/notify"
)

// stoppedMidDrill sets up a containers domain with an off-site copy whose
// checks end the way they do when BombVault is told to stop: restic is killed
// and the work comes back with a cancelled context. alerts counts what the
// webhook heard.
func stoppedMidDrill(t *testing.T) (st *store.Repo, svc *api.Service, alerts *int) {
	t.Helper()
	eng := &fakeResticEngine{
		snaps:     []restic.Snapshot{{ID: "cccc3333dddd4444", Time: "2026-07-01T00:00:00Z", Tags: []string{"container:plex"}}},
		lsEntries: []restic.FileEntry{{Path: "/appdata/plex/a.conf", Type: "file", Size: 100}},
	}
	_, st, svc = newTestRouterSvc(t, &fakeServiceDocker{}, eng)
	alerts = new(int)
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		*alerts++
	}))
	t.Cleanup(hook.Close)
	settings := mustSettings(t, st)
	settings.EncryptionEnabled = false
	settings.ContainersOffsite = "rest:http://192.168.20.9:8000/containers"
	settings.DRDrillTarget = "plex"
	if err := st.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetNotifyConfig(notify.Config{Channels: []kit.Channel{{
		ID: "hook", Kind: kit.KindWebhook, Enabled: true, On: kit.OnAlways, Webhook: &kit.Webhook{URL: hook.URL, Body: `{}`},
	}}}); err != nil {
		t.Fatal(err)
	}
	eng.duringRestore = svc.BeginShutdown
	eng.restoreAfterErr = context.Canceled
	return st, svc, alerts
}

func TestARestoreCheckTheShutdownCutsOffIsNoFailure(t *testing.T) {
	st, svc, alerts := stoppedMidDrill(t)

	_, err := svc.RunRestoreDrill(context.Background(), "containers", "offsite", "dr", true)
	if !errors.Is(err, schedule.ErrDrillStopped) {
		t.Fatalf("err = %v, want it to say the check was stopped", err)
	}
	if d, found, _ := svc.LatestDrill("containers", "offsite"); found {
		t.Fatalf("recorded the verdict %+v for a check that never finished", d)
	}
	runs, err := st.ListRuns(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Status != "cancelled" || runs[0].Error != store.ReasonShutdown {
		t.Fatalf("runs = %+v, want one cancelled with the shutdown reason", runs)
	}
	if *alerts != 0 {
		t.Fatalf("sent %d alerts about a backup nothing is wrong with", *alerts)
	}
}

func TestAStoppedCheckOfTheSchedulerStaysOutOfTheManualQueue(t *testing.T) {
	st, svc, _ := stoppedMidDrill(t)
	_, _ = svc.RunRestoreDrill(context.Background(), "containers", "offsite", "dr", true)
	if left, err := st.PendingDrills(); err != nil || len(left) != 0 {
		t.Fatalf("pending = %+v, %v; the scheduler keeps its own", left, err)
	}
}

func TestACheckStartedByHandIsKeptForTheNextStart(t *testing.T) {
	st, svc, _ := stoppedMidDrill(t)
	if _, err := svc.RunRestoreDrill(context.Background(), "containers", "offsite", "dr", false); !errors.Is(err, schedule.ErrDrillStopped) {
		t.Fatalf("err = %v, want it to say the check was stopped", err)
	}
	left, err := st.PendingDrills()
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 1 || left[0].Domain != "containers" || left[0].Source != "offsite" || left[0].Kind != "dr" || left[0].Scheduled {
		t.Fatalf("pending = %+v, want the off-site check of the containers", left)
	}
}

func TestACheckThatFailsOnItsOwnIsStillAFailure(t *testing.T) {
	eng := &fakeResticEngine{
		snaps:      []restic.Snapshot{{ID: "cccc3333dddd4444", Time: "2026-07-01T00:00:00Z", Tags: []string{"container:plex"}}},
		restoreErr: errors.New("restic: pack file is damaged"),
	}
	_, st, svc := newTestRouterSvc(t, &fakeServiceDocker{}, eng)
	settings := mustSettings(t, st)
	settings.EncryptionEnabled = false
	settings.ContainersOffsite = "rest:http://192.168.20.9:8000/containers"
	settings.DRDrillTarget = "plex"
	if err := st.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	_, err := svc.RunRestoreDrill(context.Background(), "containers", "offsite", "dr", false)
	if err == nil || errors.Is(err, schedule.ErrDrillStopped) {
		t.Fatalf("err = %v, want the failure itself", err)
	}
	if d, found, _ := svc.LatestDrill("containers", "offsite"); !found || d.OK {
		t.Fatalf("latest = %+v, %v; want the failure on record", d, found)
	}
	if left, _ := st.PendingDrills(); len(left) != 0 {
		t.Fatalf("pending = %+v, want nothing to repeat", left)
	}
}
