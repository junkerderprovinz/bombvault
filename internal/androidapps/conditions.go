package androidapps

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Conditions are what has to hold on the phone for a scheduled run to start.
type Conditions struct {
	Charging      bool `json:"charging,omitempty"`
	UnmeteredWifi bool `json:"unmeteredWifi,omitempty"`
	// MinBattery is a percentage, zero for no limit.
	MinBattery int  `json:"minBattery,omitempty"`
	Idle       bool `json:"idle,omitempty"`
}

// Any is whether a condition is set.
func (c Conditions) Any() bool {
	return c.Charging || c.UnmeteredWifi || c.MinBattery > 0 || c.Idle
}

// Validate refuses a battery level that is no percentage.
func (c Conditions) Validate() error {
	if c.MinBattery < 0 || c.MinBattery > 100 {
		return errors.New("battery between 0 and 100 percent")
	}
	return nil
}

// DeviceState is what the Android app writes about the phone: the engine cannot
// read the battery or the network itself.
type DeviceState struct {
	Charging      bool `json:"charging"`
	UnmeteredWifi bool `json:"unmetered"`
	Battery       int  `json:"battery"`
	Idle          bool `json:"idle"`
	// Shizuku is whether Shizuku runs and the app may use it.
	Shizuku bool `json:"shizuku"`
	// At is when the app wrote it, in Unix milliseconds.
	At int64 `json:"at"`
}

// Fresh is whether the app wrote the state recently enough to trust it.
func (s DeviceState) Fresh(now time.Time) bool {
	age := now.Sub(time.UnixMilli(s.At))
	return age >= 0 && age <= StateMaxAge
}

// StateMaxAge is how old a device state may be and still count. The app
// rewrites it every minute while the engine runs.
const StateMaxAge = 3 * time.Minute

// ConditionsPath is where the Android app leaves the device state.
func ConditionsPath(dataDir string) string {
	return filepath.Join(dataDir, "android", "conditions.json")
}

// LoadDeviceState reads the device state. A phone whose app has not written
// one has none, which is no error.
func LoadDeviceState(dataDir string) (*DeviceState, error) {
	raw, err := os.ReadFile(ConditionsPath(dataDir)) //nolint:gosec // G304: the file the Android app writes in the data folder
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var s DeviceState
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("conditions.json: %w", err)
	}
	return &s, nil
}

// Unmet names the first condition that does not hold, "unknown" when the
// state is missing or too old to trust, and "" when the run may start.
func (c Conditions) Unmet(s *DeviceState, now time.Time) string {
	if !c.Any() {
		return ""
	}
	if s == nil {
		return "unknown"
	}
	if !s.Fresh(now) {
		return "unknown"
	}
	switch {
	case c.Charging && !s.Charging:
		return "charging"
	case c.UnmeteredWifi && !s.UnmeteredWifi:
		return "wifi"
	case c.MinBattery > 0 && s.Battery < c.MinBattery:
		return "battery"
	case c.Idle && !s.Idle:
		return "idle"
	}
	return ""
}
