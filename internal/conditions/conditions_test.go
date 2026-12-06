package conditions_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/conditions"
)

// supply writes one power supply into a fake /sys/class/power_supply.
func supply(t *testing.T, dir, name string, attrs map[string]string) {
	t.Helper()
	at := filepath.Join(dir, name)
	if err := os.MkdirAll(at, 0o755); err != nil { //nolint:gosec // G301: test folder
		t.Fatal(err)
	}
	for k, v := range attrs {
		if err := os.WriteFile(filepath.Join(at, k), []byte(v+"\n"), 0o644); err != nil { //nolint:gosec // G306: test file
			t.Fatal(err)
		}
	}
}

func TestPowerTellsBatteryFromMains(t *testing.T) {
	for _, tc := range []struct {
		name     string
		supplies map[string]map[string]string
		want     bool
	}{
		{"plugged in", map[string]map[string]string{
			"AC":   {"type": "Mains", "online": "1"},
			"BAT0": {"type": "Battery", "status": "Charging", "scope": "System"},
		}, false},
		{"unplugged", map[string]map[string]string{
			"AC":   {"type": "Mains", "online": "0"},
			"BAT0": {"type": "Battery", "status": "Full"},
		}, true},
		{"charged over USB-C", map[string]map[string]string{
			"ADP1":  {"type": "Mains", "online": "0"},
			"ucsi0": {"type": "USB", "online": "1"},
			"BAT0":  {"type": "Battery", "status": "Charging"},
		}, false},
		{"no mains supply listed, battery discharging", map[string]map[string]string{
			"BAT1": {"type": "Battery", "status": "Discharging"},
		}, true},
		{"no mains supply listed, battery full", map[string]map[string]string{
			"BAT1": {"type": "Battery", "status": "Full"},
		}, false},
		{"a desktop with a wireless mouse", map[string]map[string]string{
			"hidpp_battery_0": {"type": "Battery", "status": "Discharging", "scope": "Device"},
		}, false},
		{"a desktop", map[string]map[string]string{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, attrs := range tc.supplies {
				supply(t, dir, name, attrs)
			}
			if got := (conditions.Power{Dir: dir}).OnBattery(); got != tc.want {
				t.Errorf("OnBattery = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPowerWithoutSysfsIsNoBattery(t *testing.T) {
	if (conditions.Power{Dir: filepath.Join(t.TempDir(), "missing")}).OnBattery() {
		t.Error("a computer without the power supply class runs on battery")
	}
}

func TestPowerHoldsBackOnBatteryAlone(t *testing.T) {
	dir := t.TempDir()
	supply(t, dir, "AC", map[string]string{"type": "Mains", "online": "0"})
	supply(t, dir, "BAT0", map[string]string{"type": "Battery", "status": "Discharging"})
	if got := (conditions.Power{Dir: dir}).Reason(); got != conditions.Battery {
		t.Errorf("Reason on battery = %q, want %q", got, conditions.Battery)
	}
	supply(t, dir, "AC", map[string]string{"online": "1"})
	if got := (conditions.Power{Dir: dir}).Reason(); got != "" {
		t.Errorf("Reason on mains = %q, want none", got)
	}
}

func TestAGateHoldsWorkWhileAConditionStandsAndSaysWhy(t *testing.T) {
	var battery atomic.Bool
	battery.Store(true)
	g := conditions.NewGate(5*time.Millisecond, func() conditions.Reason {
		if battery.Load() {
			return conditions.Battery
		}
		return ""
	})

	done := make(chan error, 1)
	go func() { done <- g.Wait(context.Background(), "files", "set-1") }()

	deadline := time.Now().Add(5 * time.Second)
	for len(g.Waiting()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the work never showed up as waiting")
		}
		time.Sleep(time.Millisecond)
	}
	w := g.Waiting()[0]
	if w.Domain != "files" || w.ID != "set-1" || w.Reason != conditions.Battery || w.Since.IsZero() {
		t.Errorf("waiting = %+v", w)
	}
	select {
	case err := <-done:
		t.Fatalf("the work went ahead on battery: %v", err)
	case <-time.After(30 * time.Millisecond):
	}

	battery.Store(false)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the work still waits on mains")
	}
	if n := len(g.Waiting()); n != 0 {
		t.Errorf("%d still listed as waiting", n)
	}
}

func TestAGateLetsWorkThroughAtOnceWithoutACondition(t *testing.T) {
	g := conditions.NewGate(time.Hour, func() conditions.Reason { return "" })
	if err := g.Wait(context.Background(), "files", "set-1"); err != nil {
		t.Fatal(err)
	}
}

func TestAGateStopsWaitingWithItsContext(t *testing.T) {
	g := conditions.NewGate(time.Hour, func() conditions.Reason { return conditions.Battery })
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- g.Wait(ctx, "files", "set-1") }()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, want the context's", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the wait outlived its context")
	}
	if n := len(g.Waiting()); n != 0 {
		t.Errorf("%d still listed as waiting", n)
	}
}
