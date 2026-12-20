package androidapps_test

import (
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
)

func onMarch(day, hour, minute int) time.Time {
	return time.Date(2026, 3, day, hour, minute, 0, 0, time.Local)
}

func TestAPlanByTheHourCountsFromItsLastRun(t *testing.T) {
	p := androidapps.Template{Cadence: "hours 7", LastRunAt: onMarch(3, 20, 30).Unix()}
	for at, want := range map[time.Time]bool{onMarch(3, 23, 59): false, onMarch(4, 0, 0): false, onMarch(4, 3, 29): false, onMarch(4, 3, 30): true, onMarch(4, 9, 0): true} {
		if got := p.Due(at); got != want {
			t.Errorf("%s: due %v", at, got)
		}
	}
	if next := p.Next(onMarch(3, 21, 0)); !next.Equal(onMarch(4, 3, 30)) {
		t.Errorf("next %s", next)
	}
	if next := p.Next(onMarch(5, 12, 0)); !next.Equal(onMarch(5, 12, 0)) {
		t.Errorf("an overdue plan runs next at %s", next)
	}
}

func TestAPlanByTheHourThatNeverRanCountsFromWhenItWasSet(t *testing.T) {
	p := androidapps.Template{Cadence: "hours 2", ScheduledAt: onMarch(3, 14, 0).Unix()}
	if p.Due(onMarch(3, 15, 59)) || !p.Due(onMarch(3, 16, 0)) {
		t.Error("the first run does not come two hours after the plan was set")
	}
}

func TestAPlanDoesNotMakeUpForATimeBeforeItWasSet(t *testing.T) {
	p := androidapps.Template{Cadence: "daily 02:00", ScheduledAt: onMarch(3, 14, 0).Unix()}
	if p.Due(onMarch(3, 14, 1)) {
		t.Error("due right after it was set")
	}
	if !p.Due(onMarch(4, 2, 0)) {
		t.Error("not due the next night")
	}
	p.LastRunAt, p.ScheduledAt = onMarch(2, 2, 0).Unix(), onMarch(3, 14, 0).Unix()
	if p.Due(onMarch(3, 14, 1)) {
		t.Error("a new time makes up for the old one")
	}
}

func TestAPlanForEverySecondDayStartsAtItsFirstTime(t *testing.T) {
	p := androidapps.Template{Cadence: "everyN 2 02:00", ScheduledAt: onMarch(3, 14, 0).Unix()}
	if !p.Due(onMarch(4, 2, 0)) {
		t.Error("not due at its first time")
	}
	p.LastRunAt = onMarch(4, 2, 0).Unix()
	if p.Due(onMarch(5, 2, 0)) || !p.Due(onMarch(6, 2, 0)) {
		t.Error("the next run does not come after two days")
	}
	if next := p.Next(onMarch(4, 12, 0)); !next.Equal(onMarch(6, 2, 0)) {
		t.Errorf("next %s", next)
	}
}

func TestAClockThatWasAheadHoldsNoPlanBack(t *testing.T) {
	for _, p := range []androidapps.Template{
		{Cadence: "hours 2", LastRunAt: onMarch(20, 0, 0).Unix()},
		{Cadence: "daily 02:00", LastRunAt: onMarch(20, 0, 0).Unix(), ScheduledAt: onMarch(19, 0, 0).Unix()},
	} {
		if !p.Due(onMarch(4, 2, 0)) {
			t.Errorf("%s waits for a day in the future", p.Cadence)
		}
	}
}

func TestAPlanThatIsOffHasNoNextRun(t *testing.T) {
	for _, cadence := range []string{"", "off"} {
		p := androidapps.Template{Cadence: cadence}
		if p.Due(onMarch(4, 2, 0)) || !p.Next(onMarch(4, 2, 0)).IsZero() {
			t.Errorf("%q runs", cadence)
		}
	}
}

func TestAPlanNeedsNoAppsWhenItHasSomethingElseToDo(t *testing.T) {
	for name, p := range map[string]androidapps.Template{
		"folders":  {Name: "x", Folders: true},
		"networks": {Name: "x", Phone: true, Cadence: "hours 12"},
		"cleanup":  {Name: "x", Task: androidapps.TaskCleanup, OlderThanDays: 90},
	} {
		if err := p.Validate(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
