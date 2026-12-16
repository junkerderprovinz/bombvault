package desktop

import (
	"context"
	"errors"
	"os"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/imager"
	"github.com/junkerderprovinz/bombvault/internal/rescuemedia"
)

var usbSticks = rescuemedia.Sticks("/")

// writeStick writes the stick itself when the app runs as root, as on the
// rescue stick, and through the disk image helper otherwise.
func writeStick(string) func(ctx context.Context, iso string, s rescuemedia.Stick, settings rescuemedia.Settings, report func(string, float64)) error {
	return func(ctx context.Context, iso string, s rescuemedia.Stick, settings rescuemedia.Settings, report func(string, float64)) error {
		if os.Geteuid() == 0 {
			return rescuemedia.WriteAsRoot(ctx, iso, s, settings, report)
		}
		err := rescuemedia.WriteThrough(ctx, iso, s, settings, report, imager.Source{Version: api.Version}.WriteStick)
		if errors.Is(err, imager.ErrNoHelper) {
			return rescuemedia.ErrNeedsRoot
		}
		return err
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
