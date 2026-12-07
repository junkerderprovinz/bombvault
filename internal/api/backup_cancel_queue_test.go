package api_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// heldPruneEngine holds the section in its prune until release closes.
type heldPruneEngine struct {
	*fakeResticEngine
	pruning chan struct{}
	release chan struct{}
}

func (e *heldPruneEngine) Prune(context.Context, string, restic.Mode) error {
	close(e.pruning)
	<-e.release
	return nil
}

// A backup queued behind another operation on its section has not started, so
// a cancel or a shutdown has nothing of it to reach yet. Taking its cancel early
// let a queued backup stand in for the one running under the same name.
func TestABackupWaitingForItsSectionCannotBeCancelledYet(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: filepath.ToSlash(dir)}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "backups", "containers")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "app"}); err != nil {
		t.Fatal(err)
	}
	eng := &heldPruneEngine{fakeResticEngine: &fakeResticEngine{}, pruning: make(chan struct{}), release: make(chan struct{})}
	svc := api.NewService(cfg, st, &fakeServiceDocker{inspect: model.Inspect{Name: "/app", Image: "app:latest", Running: true}}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	pruned := make(chan error, 1)
	go func() {
		_, err := svc.PruneDomain(context.Background(), "containers", "local")
		pruned <- err
	}()
	<-eng.pruning

	backedUp := make(chan error, 1)
	go func() {
		_, err := svc.Backup(context.Background(), "app")
		backedUp <- err
	}()
	time.Sleep(200 * time.Millisecond)
	cancelled := svc.CancelBackupRun("container:app", "")
	close(eng.release)
	if err := <-pruned; err != nil {
		t.Fatalf("prune: %v", err)
	}
	err := <-backedUp
	if cancelled {
		t.Fatal("a cancel reached a backup that was still waiting for its section")
	}
	if api.IsBackupCancelled(err) {
		t.Fatalf("the queued backup ran as cancelled: %v", err)
	}
}
