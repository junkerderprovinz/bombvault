//go:build !linux && !windows

package desktop

import (
	"context"

	"github.com/junkerderprovinz/bombvault/internal/rescuemedia"
)

var usbSticks = rescuemedia.Sticks("/")

func writeStick(string) func(ctx context.Context, iso string, s rescuemedia.Stick, settings rescuemedia.Settings, report func(string, float64)) error {
	return rescuemedia.WriteAsRoot
}

// PlatformCommand runs the commands only Windows has, and reports whether
// args named one.
func PlatformCommand([]string) (int, bool) { return 0, false }
