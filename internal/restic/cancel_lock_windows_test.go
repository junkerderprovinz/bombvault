package restic

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// cancelBackup starts a backup into repo, cancels it once its lock is there
// and returns when the run has ended.
func cancelBackup(t *testing.T, repo string, locksBefore int) {
	t.Helper()
	stopBackup(t, Restic{Bin: "restic"}, repo, locksBefore, func(cancel context.CancelFunc) { cancel() })
}

// stopBackup starts a backup into repo, calls stop once its lock is there and
// returns when the run has ended.
func stopBackup(t *testing.T, r Restic, repo string, locksBefore int, stop func(context.CancelFunc)) {
	t.Helper()
	rd, wr, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer rd.Close() //nolint:errcheck // a pipe
	defer wr.Close() //nolint:errcheck // a pipe
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ended := make(chan error, 1)
	go func() {
		_, err := r.BackupStdin(ctx, repo, rd, "cancelled", nil, Mode{})
		ended <- err
	}()
	waitForLocks(t, repo, locksBefore+1)
	stop(cancel)
	select {
	case err := <-ended:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want a cancelled run", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the cancelled backup did not end")
	}
}

// Windows ends a cancelled restic with TerminateProcess, which leaves restic
// no time to remove its lock, and restic check refuses to run beside it.
func TestACancelledRunLeavesNoLockBehind(t *testing.T) {
	needsRestic(t)
	repo := newRepo(t)
	cancelBackup(t, repo, 0)
	if n := lockFiles(t, filepath.Join(repo, "locks")); n != 0 {
		t.Fatalf("%d locks left after a cancelled backup", n)
	}
}

func TestACancelledRunLeavesTheLockOfARunningResticAlone(t *testing.T) {
	needsRestic(t)
	repo := newRepo(t)
	holdLock(t, repo)
	cancelBackup(t, repo, 1)
	if n := lockFiles(t, filepath.Join(repo, "locks")); n != 1 {
		t.Fatalf("%d locks left, want the one of the backup that still runs", n)
	}
}

func TestABackupStoppedAtShutdownLeavesNoLockBehind(t *testing.T) {
	needsRestic(t)
	repo := newRepo(t)
	r := Restic{Bin: "restic", Processes: &Processes{}}
	stopBackup(t, r, repo, 0, func(context.CancelFunc) {
		if !r.Processes.End(30 * time.Second) {
			t.Error("the backup outlasted End")
		}
	})
	if n := lockFiles(t, filepath.Join(repo, "locks")); n != 0 {
		t.Fatalf("%d locks left after a backup stopped at shutdown", n)
	}
}
