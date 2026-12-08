// Package conditions holds scheduled backups back while the computer they run
// on should not start one, such as a laptop on its battery, and says why.
package conditions

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Reason is why scheduled work waits. The page shows each in words of its
// own.
type Reason string

const (
	Battery     Reason = "battery"
	Metered     Reason = "metered"
	Paused      Reason = "paused"
	Unreachable Reason = "unreachable"
)

// Check is one condition: the reason work waits now, "" for none.
type Check func() Reason

// SysPowerSupply is where Linux lists the computer's power supplies.
const SysPowerSupply = "/sys/class/power_supply"

// Power reads the power supplies a Linux kernel lists in Dir.
type Power struct {
	Dir string
}

// OnBattery reports whether the computer runs on its own battery. A mains or
// USB supply that is online says no. Otherwise a battery of the system says
// yes when the mains supply is offline or the battery discharges. The battery
// of a mouse or a headset, which the kernel scopes to its device, counts for
// nothing.
func (p Power) OnBattery() bool {
	entries, err := os.ReadDir(p.Dir)
	if err != nil {
		return false
	}
	var battery, discharging, mainsOff bool
	for _, e := range entries {
		at := filepath.Join(p.Dir, e.Name())
		switch kind := attr(at, "type"); kind {
		case "Mains", "USB", "USB_C", "USB_PD", "USB_PD_DRP", "Wireless":
			if attr(at, "online") == "1" {
				return false
			}
			mainsOff = mainsOff || kind == "Mains"
		case "Battery":
			if attr(at, "scope") == "Device" {
				continue
			}
			battery = true
			discharging = discharging || attr(at, "status") == "Discharging"
		}
	}
	return battery && (mainsOff || discharging)
}

// Reason is Battery while the computer runs on its battery.
func (p Power) Reason() Reason {
	if p.OnBattery() {
		return Battery
	}
	return ""
}

func attr(dir, name string) string {
	b, err := os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // G304: a sysfs attribute below the power supply class
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// Wait is one piece of work a gate holds back.
type Wait struct {
	Domain string
	ID     string
	Reason Reason
	Since  time.Time
}

// Gate holds scheduled work back while one of its checks names a reason,
// and keeps a list of what waits so the page can show it.
type Gate struct {
	checks []Check
	poll   time.Duration

	mu    sync.Mutex
	waits map[[2]string]Wait
}

// NewGate is a gate that asks checks again every poll while work waits.
func NewGate(poll time.Duration, checks ...Check) *Gate {
	return &Gate{checks: checks, poll: poll, waits: map[[2]string]Wait{}}
}

// Reason is the first reason one of the checks names now, "" for none.
func (g *Gate) Reason() Reason {
	for _, c := range g.checks {
		if r := c(); r != "" {
			return r
		}
	}
	return ""
}

// Wait returns once no check names a reason, or with ctx's error when it ends
// first. While it waits, the work shows in Waiting.
func (g *Gate) Wait(ctx context.Context, domain, id string) error {
	reason := g.Reason()
	if reason == "" {
		return nil
	}
	key := [2]string{domain, id}
	since := time.Now()
	defer func() {
		g.mu.Lock()
		delete(g.waits, key)
		g.mu.Unlock()
	}()
	tick := time.NewTicker(g.poll)
	defer tick.Stop()
	for reason != "" {
		g.mu.Lock()
		g.waits[key] = Wait{Domain: domain, ID: id, Reason: reason, Since: since}
		g.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
		reason = g.Reason()
	}
	return nil
}

// Waiting lists the work held back now, the longest waiting first.
func (g *Gate) Waiting() []Wait {
	g.mu.Lock()
	out := make([]Wait, 0, len(g.waits))
	for _, w := range g.waits {
		out = append(out, w)
	}
	g.mu.Unlock()
	slices.SortFunc(out, func(a, b Wait) int {
		if c := a.Since.Compare(b.Since); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}
