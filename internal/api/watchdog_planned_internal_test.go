package api

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestTheWatchdogLeavesTheContainersOfAnInstanceAHomePlansToThatHome(t *testing.T) {
	svc, st, hits, seeded := watchdogTestService(t)
	if err := st.SetNodeLinkHome(store.NodeLink{HomeID: "home-1", KeyEnc: []byte{1}, HomeKey: []byte{2}, RelayMode: "project"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetNodeLinkAdopted("home-1", 1); err != nil {
		t.Fatal(err)
	}
	if err := st.SetNodePlanner("home-1"); err != nil {
		t.Fatal(err)
	}

	if err := svc.runWatchdogAt(context.Background(), seeded+3*86400); err != nil {
		t.Fatalf("runWatchdogAt: %v", err)
	}
	if n := atomic.LoadInt32(hits); n != 0 {
		t.Errorf("the watchdog warned %d times about a schedule home has taken over", n)
	}

	if err := st.SetNodePlanner(""); err != nil {
		t.Fatal(err)
	}
	if err := svc.runWatchdogAt(context.Background(), seeded+3*86400); err != nil {
		t.Fatalf("runWatchdogAt: %v", err)
	}
	if n := atomic.LoadInt32(hits); n != 1 {
		t.Errorf("back on its own plan the watchdog warned %d times, want 1", n)
	}
}
