package schedule

import (
	"errors"
	"log"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

// ErrDrillStopped is returned by a restore check that BombVault's own stop cut
// off, which says nothing about the backup.
var ErrDrillStopped = errors.New("BombVault stopped before the restore check was done")

// maxDrillStarts is how often a restore check may begin without BombVault
// living to see its end. One that brings the process down every time would
// otherwise do so after every start.
const maxDrillStarts = 3

// DrillQueue keeps the restore checks that are still to do across a restart.
type DrillQueue interface {
	QueueDrills(drills []store.PendingDrill) error
	PendingDrills() ([]store.PendingDrill, error)
	CountDrillStart(d store.PendingDrill) error
	ResetDrillStarts(d store.PendingDrill) error
	DropPendingDrill(d store.PendingDrill) error
}

// SetDrillQueue wires the list ResumeDrills goes on with after a restart.
func (s *Scheduler) SetDrillQueue(q DrillQueue) { s.drillQueue = q }

// runDrills works through a scheduled pass of restore checks.
func (s *Scheduler) runDrills(tasks []drillTask) {
	s.drillPass.Lock()
	defer s.drillPass.Unlock()
	var due []store.PendingDrill
	for _, tk := range tasks {
		if tk.source == "offsite" && s.offsiteOff(tk.domain) {
			log.Printf("schedule: drills job: %s/%s(%s) skipped: %s", tk.domain, tk.source, tk.kind, targetsOffReason(tk.domain))
			continue
		}
		due = append(due, store.PendingDrill{Domain: tk.domain, Source: tk.source, Kind: tk.kind, Scheduled: true})
	}
	if len(due) == 0 {
		// Recording a run here would hold off the first real pass for a whole
		// everyN interval once a domain is switched on.
		return
	}
	if s.drillQueue != nil {
		if err := s.drillQueue.QueueDrills(due); err != nil {
			log.Printf("schedule: drills job: a restart would lose the rest of this pass: %v", err)
		}
	}
	if s.workDrills(due) {
		s.recordJobRun(store.ScheduleJobDrills)
	}
}

// ResumeDrills goes on with the restore checks an earlier process did not get
// to the end of. Call it once after the start. A scheduled check that is not
// planned any more is dropped, as is one BombVault keeps dying in.
func (s *Scheduler) ResumeDrills(settings store.Settings) {
	if s.drillQueue == nil || s.drillFn == nil {
		return
	}
	s.drillPass.Lock()
	defer s.drillPass.Unlock()
	pending, err := s.drillQueue.PendingDrills()
	if err != nil {
		log.Printf("schedule: could not read the restore checks left to do: %v", err)
		return
	}
	planned := map[drillTask]bool{}
	if settings.DrillsEnabled {
		for _, tk := range drillTasks(settings) {
			planned[tk] = tk.source != "offsite" || !s.offsiteOff(tk.domain)
		}
	}
	var due []store.PendingDrill
	pass := false
	for _, d := range pending {
		if d.Scheduled && !planned[drillTask{d.Domain, d.Source, d.Kind}] {
			s.dropDrill(d)
			continue
		}
		pass = pass || d.Scheduled
		if d.Starts >= maxDrillStarts {
			log.Printf("schedule: giving up the restore check %s/%s(%s): BombVault ended %d times in it", d.Domain, d.Source, d.Kind, d.Starts) //nolint:gosec // G706: a domain, source and kind BombVault queued itself
			s.dropDrill(d)
			continue
		}
		due = append(due, d)
	}
	if len(due) > 0 {
		log.Printf("schedule: going on with %d restore check(s) a restart cut short", len(due))
	}
	if s.workDrills(due) && pass {
		s.recordJobRun(store.ScheduleJobDrills)
	}
}

// workDrills runs checks one after the other and reports whether it got
// through all of them, whatever their verdicts. A check costs the same whether
// it passes or fails, so a pass counts once everything was attempted. Failures
// are not lost, since drillFn records one per check.
func (s *Scheduler) workDrills(drills []store.PendingDrill) bool {
	for _, d := range drills {
		if s.drillQueue != nil {
			if err := s.drillQueue.CountDrillStart(d); err != nil {
				log.Printf("schedule: drills job: %v", err)
			}
		}
		err := s.drillFn(d.Domain, d.Source, d.Kind)
		if errors.Is(err, ErrDrillStopped) {
			if s.drillQueue != nil {
				if err := s.drillQueue.ResetDrillStarts(d); err != nil {
					log.Printf("schedule: drills job: %v", err)
				}
			}
			return false
		}
		if err != nil {
			log.Printf("schedule: drills job: %s/%s(%s): %v", d.Domain, d.Source, d.Kind, err) //nolint:gosec // G706: a domain, source and kind BombVault queued itself
		}
		s.dropDrill(d)
	}
	return true
}

func (s *Scheduler) dropDrill(d store.PendingDrill) {
	if s.drillQueue == nil {
		return
	}
	if err := s.drillQueue.DropPendingDrill(d); err != nil {
		log.Printf("schedule: drills job: %v", err)
	}
}
