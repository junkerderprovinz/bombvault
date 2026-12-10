package api

import (
	"log"
	"time"
)

// slowBackupStep is how long one step of a backup runs before the log names
// it. Between two containers of a pass the section is held with nothing on the
// activity list, and these lines are what tells where the time goes.
var slowBackupStep = time.Minute

// backupSteps logs the steps of one backup that outlast slowBackupStep: once
// when the bound passes, so a step that never ends shows too, and again with
// its length when it ends.
type backupSteps struct {
	item  string
	step  string
	start time.Time
	timer *time.Timer
}

// enter ends the current step and starts the next.
func (b *backupSteps) enter(step string) {
	b.end()
	item, bound := b.item, slowBackupStep
	b.step, b.start = step, time.Now()
	b.timer = time.AfterFunc(bound, func() {
		log.Printf("api: backup of %q: still %s after %s", item, step, bound) //nolint:gosec // G706: item is %q-quoted, step a fixed literal
	})
}

// end ends the current step.
func (b *backupSteps) end() {
	if b.timer == nil {
		return
	}
	if !b.timer.Stop() {
		log.Printf("api: backup of %q: %s took %s", b.item, b.step, time.Since(b.start).Round(time.Second)) //nolint:gosec // G706: item is %q-quoted, step a fixed literal
	}
	b.timer = nil
}
