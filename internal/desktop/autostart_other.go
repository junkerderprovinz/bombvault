//go:build !windows

package desktop

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// unitName is the systemd user unit that runs the instance.
const unitName = "bombvault-desktop.service"

const installUsage = `  install-unit [run flags]
                  write the systemd user unit that starts it at login
`

// installUnit writes the user unit that runs this program with the run flags
// args, and says how to switch it on.
func installUnit(args []string, out io.Writer) int {
	exe, err := os.Executable()
	if err != nil {
		_, _ = fmt.Fprintf(out, "cannot tell where this program lies: %v\n", err)
		return 1
	}
	conf, err := os.UserConfigDir()
	if err != nil {
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	dir := filepath.Join(conf, "systemd", "user")
	if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // G301: systemd reads the unit folder as the user
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	path := filepath.Join(dir, unitName)
	if err := os.WriteFile(path, []byte(unitFile(exe, args)), 0o644); err != nil { //nolint:gosec // G306: a unit file holds no secret
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	_, _ = fmt.Fprintf(out, "wrote %s\nswitch it on with:\n  systemctl --user daemon-reload\n  systemctl --user enable --now bombvault-desktop\n", path)
	return 0
}
