package androidapps_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
)

var clock = time.Date(2026, 6, 1, 3, 0, 0, 0, time.UTC)

func fresh(s androidapps.DeviceState) *androidapps.DeviceState {
	s.At = clock.Add(-30 * time.Second).UnixMilli()
	return &s
}

func TestATemplateWithoutConditionsNeedsNoDeviceState(t *testing.T) {
	if why := (androidapps.Conditions{}).Unmet(nil, clock); why != "" {
		t.Fatalf("unmet = %q", why)
	}
}

func TestEachConditionIsCheckedAgainstTheDeviceState(t *testing.T) {
	cases := []struct {
		name  string
		c     androidapps.Conditions
		state androidapps.DeviceState
		want  string
	}{
		{"charging, on the charger", androidapps.Conditions{Charging: true}, androidapps.DeviceState{Charging: true}, ""},
		{"charging, on battery", androidapps.Conditions{Charging: true}, androidapps.DeviceState{}, "charging"},
		{"wifi, unmetered", androidapps.Conditions{UnmeteredWifi: true}, androidapps.DeviceState{UnmeteredWifi: true}, ""},
		{"wifi, mobile data", androidapps.Conditions{UnmeteredWifi: true}, androidapps.DeviceState{}, "wifi"},
		{"battery, enough", androidapps.Conditions{MinBattery: 50}, androidapps.DeviceState{Battery: 50}, ""},
		{"battery, too low", androidapps.Conditions{MinBattery: 50}, androidapps.DeviceState{Battery: 49}, "battery"},
		{"idle, phone idle", androidapps.Conditions{Idle: true}, androidapps.DeviceState{Idle: true}, ""},
		{"idle, phone in use", androidapps.Conditions{Idle: true}, androidapps.DeviceState{}, "idle"},
		{"all of them, one missing", androidapps.Conditions{Charging: true, UnmeteredWifi: true, Idle: true}, androidapps.DeviceState{Charging: true, UnmeteredWifi: true}, "idle"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.c.Unmet(fresh(tc.state), clock); got != tc.want {
				t.Fatalf("unmet = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestMissingOrStaleDeviceStateMeansUnknownOnlyWhereConditionsAreSet(t *testing.T) {
	c := androidapps.Conditions{Charging: true}
	if got := c.Unmet(nil, clock); got != "unknown" {
		t.Fatalf("missing file: %q", got)
	}
	old := androidapps.DeviceState{Charging: true, At: clock.Add(-10 * time.Minute).UnixMilli()}
	if got := c.Unmet(&old, clock); got != "unknown" {
		t.Fatalf("stale file: %q", got)
	}
	if got := (androidapps.Conditions{}).Unmet(&old, clock); got != "" {
		t.Fatalf("a template without conditions must not care: %q", got)
	}
}

func TestADeviceStateFromTheFutureIsNotTrusted(t *testing.T) {
	s := androidapps.DeviceState{Charging: true, At: clock.Add(time.Hour).UnixMilli()}
	if got := (androidapps.Conditions{Charging: true}).Unmet(&s, clock); got != "unknown" {
		t.Fatalf("unmet = %q", got)
	}
}

func TestTheDeviceStateIsReadFromTheFileTheAppWrites(t *testing.T) {
	dir := t.TempDir()
	if got, err := androidapps.LoadDeviceState(dir); err != nil || got != nil {
		t.Fatalf("no file: %v %v", got, err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "android"), 0o750); err != nil {
		t.Fatal(err)
	}
	body := `{"charging":true,"unmetered":true,"battery":81,"idle":false,"at":1780000000000}`
	if err := os.WriteFile(androidapps.ConditionsPath(dir), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := androidapps.LoadDeviceState(dir)
	want := androidapps.DeviceState{Charging: true, UnmeteredWifi: true, Battery: 81, At: 1780000000000}
	if err != nil || got == nil || *got != want {
		t.Fatalf("got %+v %v, want %+v", got, err, want)
	}
}

func TestAHalfWrittenDeviceStateCountsAsUnknown(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "android"), 0o750)
	_ = os.WriteFile(androidapps.ConditionsPath(dir), []byte(`{"charging":tr`), 0o600)
	if got, err := androidapps.LoadDeviceState(dir); err == nil || got != nil {
		t.Fatalf("got %+v %v", got, err)
	}
}

func TestATemplateRefusesABatteryLevelOutsideZeroToHundred(t *testing.T) {
	tpl := androidapps.Template{Name: "x", Select: androidapps.Selector{User: true}, Parts: []androidapps.Part{androidapps.PartAPK}, Conditions: androidapps.Conditions{MinBattery: 101}}
	if err := tpl.Validate(); err == nil || !strings.Contains(err.Error(), "battery") {
		t.Fatalf("err = %v", err)
	}
	tpl.Conditions.MinBattery = 100
	if err := tpl.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestACopyKeepsTheConditions(t *testing.T) {
	c := androidapps.Template{Conditions: androidapps.Conditions{Idle: true, MinBattery: 30}}.Copy("x")
	if !c.Conditions.Idle || c.Conditions.MinBattery != 30 {
		t.Fatalf("conditions = %+v", c.Conditions)
	}
}
