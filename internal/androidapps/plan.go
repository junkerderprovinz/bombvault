package androidapps

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/schedule"
)

// TaskCleanup is the task of a template that deletes the backups of apps that
// were removed from the phone.
const TaskCleanup = "cleanup"

const maxHours = 24 * 365

// hoursOf reads a cadence of the form "hours N", zero for any other.
func hoursOf(cadence string) (time.Duration, error) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(cadence), "hours ")
	if !ok {
		return 0, nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(rest))
	if err != nil || n < 1 || n > maxHours {
		return 0, fmt.Errorf("%q needs between 1 and %d hours", cadence, maxHours)
	}
	return time.Duration(n) * time.Hour, nil
}

func checkCadence(cadence string) error {
	if every, err := hoursOf(cadence); err != nil || every > 0 {
		return err
	}
	_, err := schedule.ParseCadence(cadence)
	return err
}

// Due reports whether a scheduled run should start. Hours count from the last
// run, so they do not start over at midnight, and a time that passed before the
// cadence was set does not count.
func (t Template) Due(now time.Time) bool {
	if every, err := hoursOf(t.Cadence); err != nil || every > 0 {
		return err == nil && !t.lastStart(now).Add(every).After(now)
	}
	cad, err := schedule.ParseCadence(t.Cadence)
	if err != nil {
		return false
	}
	fire, ok := cad.LastFire(now)
	set := time.Unix(t.ScheduledAt, 0)
	return ok && (fire.After(set) || set.After(now)) && cad.FireDue(t.lastRun(), now)
}

// Next is when the template runs next if nothing holds it back, and the zero
// time when it has no schedule.
func (t Template) Next(now time.Time) time.Time {
	if t.Due(now) {
		return now
	}
	if every, err := hoursOf(t.Cadence); err != nil || every > 0 {
		if err != nil {
			return time.Time{}
		}
		return t.lastStart(now).Add(every)
	}
	cad, err := schedule.ParseCadence(t.Cadence)
	if err != nil {
		return time.Time{}
	}
	next, _ := cad.NextDue(t.lastRun(), now)
	return next
}

// lastRun is the zero time for a template that never ran, which the schedule
// package takes as due at the first time that comes.
func (t Template) lastRun() time.Time {
	if t.LastRunAt == 0 {
		return time.Time{}
	}
	return time.Unix(t.LastRunAt, 0)
}

// lastStart is what hours count from: the last run, or the moment the cadence
// was set. A time in the future came from a wrong clock and does not count.
func (t Template) lastStart(now time.Time) time.Time {
	at := t.LastRunAt
	if at == 0 {
		at = t.ScheduledAt
	}
	if at > now.Unix() {
		at = 0
	}
	return time.Unix(at, 0)
}
