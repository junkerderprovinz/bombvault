package desktop

import (
	"context"
	"os"

	"github.com/junkerderprovinz/bombvault/internal/rescuemedia"
)

var usbSticks = rescuemedia.Sticks

// writeStick writes through a copy of this program that Windows starts as
// administrator once the person allows it.
func writeStick(dataDir string) func(context.Context, string, rescuemedia.Stick, rescuemedia.Settings, func(string, float64)) error {
	return func(ctx context.Context, iso string, s rescuemedia.Stick, settings rescuemedia.Settings, report func(string, float64)) error {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		return rescuemedia.Elevated(exe, dataDir)(ctx, iso, s, settings, report)
	}
}

// PlatformCommand runs the commands only Windows has, and reports whether
// args named one.
func PlatformCommand(args []string) (int, bool) {
	if len(args) > 0 && args[0] == rescuemedia.WriteCommand {
		return rescuemedia.RunWriteCommand(args[1:]), true
	}
	return 0, false
}
