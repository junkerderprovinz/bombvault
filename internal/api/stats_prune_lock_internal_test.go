package api

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

// The sample reads the repository without a restic lock, so a prune that
// deletes packs under it makes the walk fail with ReadFull on a pack that is
// gone.
func TestSizeSampleWaitsWhileItsDomainIsPruned(t *testing.T) {
	eng := &statsFakeEngine{entered: make(chan struct{}, 4)}
	svc, _ := statsTestService(t, eng)
	svc.repoMu = map[string]*sync.Mutex{"containers": {}}

	unlock, ok := svc.tryLockDomainFor("containers", "prune")
	if !ok {
		t.Fatal("the prune could not take its domain")
	}
	svc.CollectStatsAsync("containers", "local")

	select {
	case <-eng.entered:
		t.Fatal("the size sample read the repository while it was being pruned")
	case <-time.After(300 * time.Millisecond):
	}

	unlock()
	select {
	case <-eng.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the size sample never ran once the prune was done")
	}
}

func TestPruneStopsARunningSizeSample(t *testing.T) {
	prev := statsLocalTimeout
	statsLocalTimeout = 3 * time.Second
	t.Cleanup(func() { statsLocalTimeout = prev })

	eng := &walkingStatsEngine{entered: make(chan struct{}, 1)}
	svc, _ := statsTestService(t, eng)
	svc.repoMu = map[string]*sync.Mutex{"containers": {}}

	out := logOf(func() {
		done := make(chan struct{})
		go func() {
			defer close(done)
			svc.sampleInBackground(context.Background(), "containers", "local")
		}()
		select {
		case <-eng.entered:
		case <-time.After(10 * time.Second):
			t.Fatal("the size sample never started")
		}

		unlock, ok := svc.tryLockDomainFor("containers", "prune")
		if !ok {
			t.Fatal("a prune must not be refused because a size sample runs")
		}
		if n := eng.walking.Load(); n != 0 {
			t.Errorf("the prune took its domain while %d size sample read the repository", n)
		}
		unlock()
		<-done
	})

	if strings.Contains(out, "failed") || strings.Contains(out, "longer than") {
		t.Fatalf("a sample that gave way to a prune is no failure:\n%s", out)
	}
	if svc.statsSampledRecently("containers", "local") {
		t.Fatal("a sample that gave way must not hold off the next one")
	}
}
