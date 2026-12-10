package boot

import (
	"bytes"
	"context"
	"log"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/conditions"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/secret"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// batteryGate is a gate whose one condition is the returned switch.
func batteryGate() (*conditions.Gate, *atomic.Bool) {
	var battery atomic.Bool
	battery.Store(true)
	return conditions.NewGate(5*time.Millisecond, func() conditions.Reason {
		if battery.Load() {
			return conditions.Battery
		}
		return ""
	}), &battery
}

func TestAScheduledFolderBackupWaitsWhileTheLaptopRunsOnBattery(t *testing.T) {
	gate, battery := batteryGate()
	ran := make(chan string, 1)
	job := heldJob(context.Background(), gate, "files", func(id string) error {
		ran <- id
		return nil
	})
	done := make(chan error, 1)
	go func() { done <- job("set-1") }()

	deadline := time.Now().Add(5 * time.Second)
	for len(gate.Waiting()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the backup never showed up as waiting")
		}
		time.Sleep(time.Millisecond)
	}
	select {
	case id := <-ran:
		t.Fatalf("%s was backed up on battery", id)
	case <-time.After(30 * time.Millisecond):
	}

	battery.Store(false)
	select {
	case id := <-ran:
		if id != "set-1" {
			t.Errorf("backed up %q, want set-1", id)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the backup still waits on mains")
	}
	if err := <-done; err != nil {
		t.Errorf("job = %v", err)
	}
}

func TestAHeldBackupEndsWithoutARunWhenTheInstanceStops(t *testing.T) {
	gate, _ := batteryGate()
	ctx, cancel := context.WithCancel(context.Background())
	job := heldJob(ctx, gate, "files", func(id string) error {
		t.Errorf("%s was backed up while the instance stopped", id)
		return nil
	})
	done := make(chan error, 1)
	go func() { done <- job("set-1") }()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("job = %v, want a quiet end", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the held backup outlived the instance")
	}
}

func TestTheWaitingListNamesTheHeldFolderSet(t *testing.T) {
	dir := t.TempDir()
	st, err := OpenStore(config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, DBPath: filepath.Join(dir, "bombvault.sqlite")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DB().Close() })
	set, err := st.CreateFileSet(store.FileSet{Name: "Documents", Path: "home/anna/Documents", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	gate, _ := batteryGate()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = gate.Wait(ctx, "files", set.ID) }()

	deadline := time.Now().Add(5 * time.Second)
	for len(gate.Waiting()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the backup never showed up as waiting")
		}
		time.Sleep(time.Millisecond)
	}
	waits := heldWaits(gate, st)()
	if len(waits) != 1 {
		t.Fatalf("waits = %+v", waits)
	}
	w := waits[0]
	if w.Domain != "files" || w.ID != set.ID || w.Name != "Documents" || w.Reason != string(conditions.Battery) || w.Since == 0 {
		t.Errorf("wait = %+v", w)
	}
}

func TestAComputerAHomePlansLeavesItsFoldersToThatHome(t *testing.T) {
	dir := t.TempDir()
	appKey := strings.Repeat("a", 64)
	st, err := OpenStore(config.Config{AppKey: appKey, DataDir: dir, DBPath: filepath.Join(dir, "bombvault.sqlite")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DB().Close() })
	settings, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.FilesEnabled, settings.FilesSchedule = true, "30 3 * * *"
	if err := st.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordScheduleJobRun(store.ScheduleJobDomainPass("files"), time.Now().Add(-72*time.Hour)); err != nil {
		t.Fatal(err)
	}
	keyEnc, err := secret.Encrypt(appKey, []byte(strings.Repeat("d", 64)))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetNodeLinkHome(store.NodeLink{HomeID: "home-1", KeyEnc: keyEnc, HomeKey: []byte{2}, RelayMode: "project"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetNodeLinkAdopted("home-1", 1); err != nil {
		t.Fatal(err)
	}
	if err := st.SetNodePlanner("home-1"); err != nil {
		t.Fatal(err)
	}
	svc := api.NewService(config.Config{AppKey: appKey, DataDir: dir}, st, nil, nil, nil)
	gate, battery := batteryGate()
	battery.Store(false)
	s := FolderScheduler(context.Background(), svc, st, gate)

	var out bytes.Buffer
	was := log.Writer()
	log.SetOutput(&out)
	s.CatchUpMissed(time.Now())
	log.SetOutput(was)
	if !strings.Contains(out.String(), "schedule: files job skipped: a home plans this instance") {
		t.Errorf("the computer ran its own folder round while a home plans it:\n%s", out.String())
	}
}
