package api

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// lockHealEngine records the Unlock and ForgetPolicy calls of
// forgetWithLockHeal. Any other engine call panics on the nil embed.
type lockHealEngine struct {
	ResticEngine
	forgetErr   error
	forgetCalls int
	unlockCalls int
	unlockAll   bool
}

func (e *lockHealEngine) ForgetPolicy(_ context.Context, _ string, _ restic.RetentionPolicy, _ restic.Mode, _ []string, _ bool) (int, error) {
	e.forgetCalls++
	return 0, e.forgetErr
}

func (e *lockHealEngine) Unlock(_ context.Context, _ string, removeAll bool, _ restic.Mode) error {
	e.unlockCalls++
	e.unlockAll = removeAll
	return nil
}

func TestForgetWithLockHealForgetsOnceAndUnlocksNothingWithoutALock(t *testing.T) {
	eng := &lockHealEngine{}
	s := &Service{engine: eng}

	err := s.forgetWithLockHeal(context.Background(), "/repo", restic.RetentionPolicy{KeepLast: 5}, restic.Mode{}, []string{"container:x"}, true)
	if err != nil {
		t.Fatalf("want no error, got %v", err)
	}
	if eng.forgetCalls != 1 || eng.unlockCalls != 0 {
		t.Fatalf("want 1 forget and no unlock, got forget=%d unlock=%d", eng.forgetCalls, eng.unlockCalls)
	}
}

// A lock error clears the stale locks without force and tries once more. A
// lock that is still there then belongs to a live holder that a forced unlock
// would strip of its protection (#94), so its error surfaces unchanged and
// applyRetention notifies.
func TestForgetWithLockHealClearsStaleLocksOnceWithoutForceOnALockErr(t *testing.T) {
	lockErr := fmt.Errorf(`restic forget failed: unable to create lock in backend: repository is already locked by PID 12339 on 87379e1b0ca6 by root (UID 0, GID 0): %w`, restic.ErrRepoLocked)
	eng := &lockHealEngine{forgetErr: lockErr}
	s := &Service{engine: eng}

	err := s.forgetWithLockHeal(context.Background(), "/repo", restic.RetentionPolicy{KeepLast: 5}, restic.Mode{}, []string{"container:x"}, true)
	if !errors.Is(err, lockErr) {
		t.Fatalf("want the original lock error surfaced unchanged, got %v", err)
	}
	if eng.forgetCalls != 2 {
		t.Fatalf("want 2 forget attempts, got %d", eng.forgetCalls)
	}
	if eng.unlockCalls != 1 || eng.unlockAll {
		t.Fatalf("want exactly one plain Unlock(removeAll=false), got calls=%d removeAll=%v", eng.unlockCalls, eng.unlockAll)
	}
}

func TestForgetWithLockHealPassesThroughOtherErrors(t *testing.T) {
	boom := errors.New("repository does not exist")
	eng := &lockHealEngine{forgetErr: boom}
	s := &Service{engine: eng}

	err := s.forgetWithLockHeal(context.Background(), "/repo", restic.RetentionPolicy{KeepLast: 5}, restic.Mode{}, []string{"container:x"}, true)
	if !errors.Is(err, boom) {
		t.Fatalf("want the original error back, got %v", err)
	}
	if eng.forgetCalls != 1 || eng.unlockCalls != 0 {
		t.Fatalf("want 1 forget and no unlock, got forget=%d unlock=%d", eng.forgetCalls, eng.unlockCalls)
	}
}

// restic exits 1, not 11, when it may not write its lock file at all, and no
// unlock makes room for that.
func TestForgetWithLockHealLeavesLocksAloneWhenNoLockCanBeWritten(t *testing.T) {
	denied := errors.New("restic forget failed: Fatal: unable to create lock in backend: open /repo/locks/1a2b: permission denied")
	eng := &lockHealEngine{forgetErr: denied}
	s := &Service{engine: eng}

	err := s.forgetWithLockHeal(context.Background(), "/repo", restic.RetentionPolicy{KeepLast: 5}, restic.Mode{}, []string{"container:x"}, true)
	if !errors.Is(err, denied) {
		t.Fatalf("want the original error back, got %v", err)
	}
	if eng.forgetCalls != 1 || eng.unlockCalls != 0 {
		t.Fatalf("want 1 forget and no unlock, got forget=%d unlock=%d", eng.forgetCalls, eng.unlockCalls)
	}
}
