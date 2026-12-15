package api

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// prunedEngine fails a restore of a snapshot that retention has removed.
type prunedEngine struct {
	*startTestEngine
	gone string
}

func (e *prunedEngine) RestoreAll(ctx context.Context, repo, snapshotID, target string, m restic.Mode, ex ...string) error {
	if snapshotID == e.gone {
		return errors.New("Fatal: no matching ID found for prefix " + snapshotID)
	}
	return e.startTestEngine.RestoreAll(ctx, repo, snapshotID, target, m, ex...)
}

func TestScheduledStartTestRestoresTheBackupThatIsNewestOnceItHoldsTheLock(t *testing.T) {
	poll := drillLockPoll
	drillLockPoll = 5 * time.Millisecond
	t.Cleanup(func() { drillLockPoll = poll })
	d := &startTestDocker{states: []dockercli.IsolatedState{{Running: true, Health: "healthy"}}}
	s, tg, eng := newStartTestService(t, d, whoamiRecipe())
	s.engine = &prunedEngine{startTestEngine: eng, gone: "abcd1234"}

	unlockBackup := s.lockDomain("containers")
	type result struct {
		ok  bool
		err error
	}
	done := make(chan result, 1)
	go func() {
		rec, err := s.startTest(context.Background(), tg, "schedule")
		done <- result{rec.OK, err}
	}()
	time.Sleep(100 * time.Millisecond)
	// The backup ends and its retention removes the older snapshot.
	recordBackup(t, s.store, tg.ID, "ef567890")
	unlockBackup()

	select {
	case r := <-done:
		if r.err != nil || !r.ok {
			t.Fatalf("start test ok=%v err=%v, want a pass on the new backup", r.ok, r.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the start test did not finish")
	}
	if len(eng.restored) != 1 || eng.restored[0][:8] != "ef567890" {
		t.Errorf("restores = %v, want the new backup", eng.restored)
	}
}
