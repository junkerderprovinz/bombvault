package backup_test

import (
	"errors"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/backup"
)

// fakeStack writes what a member asks its stack into the Docker fake's log.
type fakeStack struct {
	d  *fakeDocker
	up backup.StackUp
}

func (s *fakeStack) Ready() *backup.DeferredError {
	s.d.log = append(s.d.log, "ready")
	return nil
}

func (s *fakeStack) Down([]backup.StopContainer) error {
	s.d.log = append(s.d.log, "down")
	return nil
}

func (s *fakeStack) Up() backup.StackUp {
	s.d.log = append(s.d.log, "up")
	return s.up
}

func runInStack(t *testing.T, configure func(*backup.BackupDeps, *fakeSnapshot)) snapshotRun {
	t.Helper()
	return runSnapshotBackup(t.Context(), t, func(d *backup.BackupDeps, s *fakeSnapshot) {
		d.Stack = &fakeStack{d: s.d, up: backup.StackUp{Window: 7 * time.Second}}
		if configure != nil {
			configure(d, s)
		}
	})
}

func TestAMemberOnZFSIsReadOnceItsStackRunsAgain(t *testing.T) {
	r := runInStack(t, nil)
	if r.err != nil {
		t.Fatal(r.err)
	}
	order := []string{"ready", "down", "take", "up", "exec:app:sh -c post", "read", "release", "committed"}
	for i := range len(order) - 1 {
		if !before(r.docker.log, order[i], order[i+1]) {
			t.Errorf("%s has to come before %s: %v", order[i], order[i+1], r.docker.log)
		}
	}
	for _, once := range []string{"up", "exec:app:sh -c post"} {
		if countOf(r.docker.log, once) != 1 {
			t.Errorf("%s has to happen exactly once: %v", once, r.docker.log)
		}
	}
	for _, own := range []string{"stop:app", "stop:db", "start:app", "start:db"} {
		if countOf(r.docker.log, own) != 0 {
			t.Errorf("%s is the stack's to do: %v", own, r.docker.log)
		}
	}
	if r.windows != 1 || r.window != 7*time.Second {
		t.Errorf("the downtime was reported %d times, last as %v", r.windows, r.window)
	}
}

func TestAMemberOffZFSIsReadBeforeItsStackRunsAgain(t *testing.T) {
	r := runInStack(t, func(d *backup.BackupDeps, _ *fakeSnapshot) { d.Snapshot = nil })
	if r.err != nil {
		t.Fatal(r.err)
	}
	if len(r.restic.log) == 0 {
		t.Fatal("nothing was read")
	}
	order := []string{"down", "committed", "up", "exec:app:sh -c post"}
	for i := range len(order) - 1 {
		if !before(r.docker.log, order[i], order[i+1]) {
			t.Errorf("%s has to come before %s: %v", order[i], order[i+1], r.docker.log)
		}
	}
	if r.windows != 0 {
		t.Error("a backup without a snapshot reported a snapshot's downtime")
	}
}

func TestAMemberWhoseSnapshotFailsStillBringsItsStackUp(t *testing.T) {
	r := runInStack(t, func(_ *backup.BackupDeps, s *fakeSnapshot) { s.takeErr = errors.New("dataset is busy") })
	if r.err == nil || countOf(r.docker.log, "up") != 1 || countOf(r.docker.log, "read") != 0 {
		t.Fatalf("err = %v, log = %v", r.err, r.docker.log)
	}
}
