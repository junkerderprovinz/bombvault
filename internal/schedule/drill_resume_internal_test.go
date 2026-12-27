package schedule

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

var resumeSettings = store.Settings{
	DrillsEnabled: true, DrillsSchedule: "everyN 7 03:00", OffsiteDrillsEnabled: true,
	FlashEnabled: true, FilesEnabled: true,
}

// drillRig is a scheduler on a real store whose checks are only noted. stopAt
// is the check BombVault is stopped in, killAt the one it is killed in.
type drillRig struct {
	sc     *Scheduler
	st     *store.Repo
	ran    []string
	stopAt string
	killAt string
}

func newDrillRig(t *testing.T, st *store.Repo) *drillRig {
	t.Helper()
	r := &drillRig{sc: New(func(string) error { return nil }, func() ([]store.Target, error) { return nil, nil }), st: st}
	r.sc.SetJobRunStore(st)
	r.sc.SetDrillQueue(st)
	r.sc.SetDrillJob(func(domain, source, kind string) error {
		name := domain + "/" + kind
		r.ran = append(r.ran, name)
		switch name {
		case r.stopAt:
			return fmt.Errorf("%w: context canceled", ErrDrillStopped)
		case r.killAt:
			panic(errKilled)
		}
		return nil
	})
	return r
}

var errKilled = errors.New("killed")

func (r *drillRig) run(f func()) {
	defer func() {
		if p := recover(); p != nil && p != errKilled {
			panic(p)
		}
	}()
	f()
}

func (r *drillRig) fire() {
	r.run(func() { r.sc.runDrills(drillTasks(resumeSettings)) })
}

func (r *drillRig) restart(t *testing.T) *drillRig {
	t.Helper()
	return newDrillRig(t, r.st)
}

func (r *drillRig) counted(t *testing.T) bool {
	t.Helper()
	at, err := r.st.LastScheduleJobRun(store.ScheduleJobDrills)
	if err != nil {
		t.Fatal(err)
	}
	return !at.IsZero()
}

func drillStore(t *testing.T) *store.Repo {
	t.Helper()
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	return store.New(db)
}

func TestAStoppedDrillPassGoesOnAfterTheStart(t *testing.T) {
	r := newDrillRig(t, drillStore(t))
	r.stopAt = "flash/dr"
	r.fire()
	if want := []string{"flash/subset", "files/subset", "flash/dr"}; !reflect.DeepEqual(r.ran, want) {
		t.Fatalf("ran %v, want %v and nothing after the stop", r.ran, want)
	}
	if r.counted(t) {
		t.Fatal("the pass counts as done although two checks are left")
	}

	next := r.restart(t)
	next.sc.ResumeDrills(resumeSettings)
	if want := []string{"flash/dr", "files/dr"}; !reflect.DeepEqual(next.ran, want) {
		t.Fatalf("ran %v after the start, want %v", next.ran, want)
	}
	if !next.counted(t) {
		t.Fatal("the finished pass does not count, so an everyN cadence would run it again")
	}

	again := next.restart(t)
	again.sc.ResumeDrills(resumeSettings)
	if len(again.ran) != 0 {
		t.Fatalf("ran %v although nothing was left", again.ran)
	}
}

func TestAKilledDrillPassGoesOnAfterTheStart(t *testing.T) {
	r := newDrillRig(t, drillStore(t))
	r.killAt = "files/dr"
	r.fire()
	next := r.restart(t)
	next.sc.ResumeDrills(resumeSettings)
	if want := []string{"files/dr"}; !reflect.DeepEqual(next.ran, want) {
		t.Fatalf("ran %v, want %v", next.ran, want)
	}
}

func TestACheckBombVaultKeepsDyingInIsGivenUp(t *testing.T) {
	r := newDrillRig(t, drillStore(t))
	r.killAt = "flash/dr"
	r.fire()
	for range maxDrillStarts - 1 {
		r = r.restart(t)
		r.killAt = "flash/dr"
		r.run(func() { r.sc.ResumeDrills(resumeSettings) })
		if len(r.ran) != 1 {
			t.Fatalf("ran %v, want another try", r.ran)
		}
	}
	r = r.restart(t)
	r.sc.ResumeDrills(resumeSettings)
	if want := []string{"files/dr"}; !reflect.DeepEqual(r.ran, want) {
		t.Fatalf("ran %v, want %v", r.ran, want)
	}
}

func TestACheckTakenOffTheScheduleIsNotResumed(t *testing.T) {
	r := newDrillRig(t, drillStore(t))
	r.stopAt = "flash/dr"
	r.fire()
	off := resumeSettings
	off.DrillsEnabled = false
	next := r.restart(t)
	next.sc.ResumeDrills(off)
	if len(next.ran) != 0 || next.counted(t) {
		t.Fatalf("ran %v, counted %v with the checks switched off", next.ran, next.counted(t))
	}
	if left, _ := next.st.PendingDrills(); len(left) != 0 {
		t.Fatalf("still pending: %+v", left)
	}
}

func TestACheckStartedByHandIsResumedWithoutCountingAsAPass(t *testing.T) {
	r := newDrillRig(t, drillStore(t))
	if err := r.st.QueueDrills([]store.PendingDrill{{Domain: "files", Source: "offsite:b2", Kind: "dr"}}); err != nil {
		t.Fatal(err)
	}
	r.sc.ResumeDrills(store.Settings{})
	if want := []string{"files/dr"}; !reflect.DeepEqual(r.ran, want) {
		t.Fatalf("ran %v, want %v", r.ran, want)
	}
	if r.counted(t) {
		t.Fatal("one check by hand postponed the whole scheduled pass")
	}
}

func TestAFiredPassReplacesWhatAnEarlierOneLeft(t *testing.T) {
	r := newDrillRig(t, drillStore(t))
	r.stopAt = "flash/subset"
	r.fire()
	next := r.restart(t)
	next.fire()
	if len(next.ran) != 4 {
		t.Fatalf("ran %v, want the whole pass once", next.ran)
	}
	if left, _ := next.st.PendingDrills(); len(left) != 0 {
		t.Fatalf("still pending: %+v", left)
	}
}
