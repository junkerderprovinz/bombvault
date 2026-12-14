//go:build !linux && !windows

package desktop

import (
	"context"
	"errors"

	"github.com/junkerderprovinz/bombvault/internal/rescuemedia"
)

var usbSticks = rescuemedia.Sticks("/")

var errNoStickWriter = errors.New("this system cannot write the rescue stick")

func writeStick(string) func(ctx context.Context, iso string, s rescuemedia.Stick, settings rescuemedia.Settings, report func(string, float64)) error {
	return func(context.Context, string, rescuemedia.Stick, rescuemedia.Settings, func(string, float64)) error {
		return errNoStickWriter
	}
}

// PlatformCommand runs the commands of the services the app sets up, and reports whether
// args named one.
func PlatformCommand(args []string) (int, bool) {
	if len(args) == 0 {
		return 0, false
	}
	return vaultCommand(args)
}
