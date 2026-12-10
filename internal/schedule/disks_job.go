package schedule

import "time"

// SetDisksJob wires the images of the disk sets. fn takes the images that are
// due and next says when the soonest one comes. Call before Reload.
func (s *Scheduler) SetDisksJob(fn func() error, next func(time.Time) (time.Time, bool)) {
	s.disksFn, s.disksNext = fn, next
}
