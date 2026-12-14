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

// PlatformCommand runs the commands of the services the app sets up, and reports whether
// args named one.
func PlatformCommand(args []string) (int, bool) {
	if len(args) == 0 {
		return 0, false
	}
	switch args[0] {
	case rescuemedia.WriteCommand:
		return rescuemedia.RunWriteCommand(args[1:]), true
	case "serve-imager":
		return serveImager(args[1:], os.Stderr), true
	}
	return vaultCommand(args)
}
