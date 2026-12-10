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
	"github.com/junkerderprovinz/bombvault/internal/store"
)

func pruneDeadlineService(t *testing.T) (*api.Service, *fakeResticEngine) {
	t.Helper()
	svc, eng, _ := pruneDeadlineServiceStore(t)
	return svc, eng
}

func pruneDeadlineServiceStore(t *testing.T) (*api.Service, *fakeResticEngine, *store.Repo) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: filepath.ToSlash(dir)}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.ContainersPath = "backups/containers"
	s.RetentionKeepLast = 3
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
	eng := &fakeResticEngine{}
	return api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng), eng, st
}

// The prune after a round may run as long as a backup may, so a large remote
// repository is not cut off after half an hour every night.
func TestPruneAfterBulkGetsTheBackupCap(t *testing.T) {
	t.Run("default", func(t *testing.T) {
		t.Setenv("BACKUP_MAX_HOURS", "")
		svc, eng := pruneDeadlineService(t)
		svc.PruneAfterBulk(context.Background(), "containers")
		if len(eng.pruneDeadlines) != 1 {
			t.Fatalf("prunes = %d, want 1", len(eng.pruneDeadlines))
		}
		if left := eng.pruneDeadlines[0]; left < 47*time.Hour {
			t.Fatalf("prune had %v, want the 48h backup cap", left)
		}
	})
	t.Run("unlimited", func(t *testing.T) {
		t.Setenv("BACKUP_MAX_HOURS", "0")
		svc, eng := pruneDeadlineService(t)
		svc.PruneAfterBulk(context.Background(), "containers")
		if len(eng.pruneDeadlines) != 1 || eng.pruneDeadlines[0] != 0 {
			t.Fatalf("prune deadlines = %v, want one without a deadline", eng.pruneDeadlines)
		}
	})
}

func TestNoPruneFollowsAPassOnceTheShutdownBegan(t *testing.T) {
	svc, eng := pruneDeadlineService(t)
	svc.BeginShutdown()
	svc.PruneAfterBulk(context.Background(), "containers")
	if len(eng.pruneDeadlines) != 0 {
		t.Fatalf("prunes = %d after the stop signal, want none", len(eng.pruneDeadlines))
	}
}

func TestAPruneTheShutdownCutsOffIsRecordedAsCancelled(t *testing.T) {
	svc, eng, st := pruneDeadlineServiceStore(t)
	eng.onPrune = svc.BeginShutdown
	eng.pruneErr = context.Canceled
	svc.PruneAfterBulk(context.Background(), "containers")

	runs, err := st.ListRuns(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("runs = %d, want the one prune", len(runs))
	}
	if runs[0].Status != "cancelled" || runs[0].Error != store.ReasonShutdown {
		t.Fatalf("prune run = %q %q, want cancelled with the shutdown reason", runs[0].Status, runs[0].Error)
	}
}

// The server ends the stop context before it waits for open requests, and the
// stop signal reaches BeginShutdown only after that, so a manual prune writes
// its run in between.
func TestAManualPruneTheStopContextEndsIsRecordedAsCancelled(t *testing.T) {
	svc, eng, st := pruneDeadlineServiceStore(t)
	eng.forgetPolicyErr = context.Canceled
	ctx := svc.StopContext()
	svc.EndDetachedWork()
	_, _ = svc.PruneDomain(ctx, "containers", "")

	runs, err := st.ListRuns(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("runs = %d, want the one prune", len(runs))
	}
	if runs[0].Status != "cancelled" || runs[0].Error != store.ReasonShutdown {
		t.Fatalf("prune run = %q %q, want cancelled with the shutdown reason", runs[0].Status, runs[0].Error)
	}
}

func TestNoCacheTrimRunsOnceTheShutdownBegan(t *testing.T) {
	svc, eng := pruneDeadlineService(t)
	svc.BeginShutdown()
	svc.TrimResticCache(context.Background())
	if eng.cacheCleanups != 0 {
		t.Fatalf("cache cleanups = %d after the stop signal, want none", eng.cacheCleanups)
	}
}
