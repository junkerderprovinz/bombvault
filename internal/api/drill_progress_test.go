package api_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/progress"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// drillRig is a containers domain with an off-site copy of plex holding two
// files, 100 and 50 bytes.
func drillRig(t *testing.T) (*fakeResticEngine, *store.Repo, *api.Service) {
	t.Helper()
	eng := &fakeResticEngine{
		snaps: []restic.Snapshot{{ID: "cccc3333dddd4444", Time: "2026-07-01T00:00:00Z", Tags: []string{"container:plex"}}},
		lsEntries: []restic.FileEntry{
			{Path: "/appdata/plex/a.conf", Type: "file", Size: 100},
			{Path: "/appdata/plex/b.db", Type: "file", Size: 50},
		},
	}
	_, st, svc := newTestRouterSvc(t, &fakeServiceDocker{}, eng)
	settings := mustSettings(t, st)
	settings.EncryptionEnabled = false
	settings.ContainersOffsite = "rest:http://192.168.20.9:8000/containers"
	settings.DRDrillTarget = "plex"
	if err := st.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	return eng, st, svc
}

func runsOfKind(t *testing.T, st *store.Repo, kind string) []store.Run {
	t.Helper()
	runs, err := st.ListRuns(50)
	if err != nil {
		t.Fatal(err)
	}
	var out []store.Run
	for _, r := range runs {
		if r.Kind == kind {
			out = append(out, r)
		}
	}
	return out
}

func TestARestoreCheckRunCoversTheReadBack(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status string
	}{
		{"passing", nil, "success"},
		{"failing", errors.New("pack is damaged"), "failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222"}}, checkDataErr: tc.err}
			svc, st := initRepoSvcWithStore(t, eng)
			var during []store.Run
			eng.duringCheckData = func() { during = runsOfKind(t, st, "drill") }

			_, _ = svc.RunRestoreDrill(context.Background(), "containers", "local", "subset", false)

			if len(during) != 1 || during[0].Status != "running" {
				t.Fatalf("runs during the read-back = %+v, want one running drill run", during)
			}
			runs := runsOfKind(t, st, "drill")
			if len(runs) != 1 || runs[0].ID != during[0].ID || runs[0].Status != tc.status {
				t.Fatalf("drill runs = %+v, want the same row finished as %s", runs, tc.status)
			}
		})
	}
}

func TestARestoreCheckWithNothingToReadLeavesNoRun(t *testing.T) {
	eng := &fakeResticEngine{}
	svc, st := initRepoSvcWithStore(t, eng)

	if _, err := svc.RunRestoreDrill(context.Background(), "containers", "local", "subset", false); err == nil {
		t.Fatal("RunRestoreDrill on an empty repository succeeded, want it refused")
	}
	if runs := runsOfKind(t, st, "drill"); len(runs) != 0 {
		t.Fatalf("drill runs = %+v, want none when there was nothing to read", runs)
	}
}

func TestADRDrillPublishesTheRestorePercentageWhileItRestores(t *testing.T) {
	eng, _, svc := drillRig(t)
	eng.restorePercents = []float64{40}
	prog := progress.NewStore()
	svc.SetProgress(prog)
	events, stop := prog.Subscribe()
	defer stop()

	if _, err := svc.RunRestoreDrill(context.Background(), "containers", "offsite", "dr", false); err != nil {
		t.Fatalf("RunRestoreDrill: %v", err)
	}

	var seen []progress.Event
	for {
		select {
		case e := <-events:
			if e.Key != "drdrill:containers" {
				continue
			}
			seen = append(seen, e)
			if e.Active && e.Percent == 40 {
				return
			}
			if !e.Active {
				t.Fatalf("drill ended without reporting 40%%; events %+v", seen)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("no drill events after %+v", seen)
		}
	}
}

func TestADRDrillRunRecordsTheRestoredSizeAndCoversTheRestore(t *testing.T) {
	eng, st, svc := drillRig(t)
	var during []store.Run
	eng.duringRestore = func() { during = runsOfKind(t, st, "drdrill") }

	if _, err := svc.RunRestoreDrill(context.Background(), "containers", "offsite", "dr", false); err != nil {
		t.Fatalf("RunRestoreDrill: %v", err)
	}

	if len(during) != 1 || during[0].Status != "running" {
		t.Fatalf("runs during the restore = %+v, want one running drdrill run, so its start is the drill's", during)
	}
	runs := runsOfKind(t, st, "drdrill")
	if len(runs) != 1 {
		t.Fatalf("drdrill runs = %+v, want one", runs)
	}
	got := runs[0]
	if got.ID != during[0].ID || got.Status != "success" || got.Bytes != 150 || got.Subject != "plex" || got.SnapshotID != "cccc3333" {
		t.Fatalf("run = %+v, want the same row finished as success with 150 bytes on plex at cccc3333", got)
	}
	if got.FinishedAt == nil || *got.FinishedAt < got.StartedAt {
		t.Fatalf("run = %+v, want a finish at or after its start", got)
	}
}

func TestADRDrillOfAnEmptySnapshotLeavesNoRun(t *testing.T) {
	eng, st, svc := drillRig(t)
	eng.lsEntries = nil

	if _, err := svc.RunRestoreDrill(context.Background(), "containers", "offsite", "dr", false); err == nil {
		t.Fatal("RunRestoreDrill on an empty snapshot succeeded, want it refused")
	}
	if runs := runsOfKind(t, st, "drdrill"); len(runs) != 0 {
		t.Fatalf("drdrill runs = %+v, want none for a snapshot without files", runs)
	}
}
