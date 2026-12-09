//go:build !windows

package desktop

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
)

// unitName is the systemd user unit that runs the instance.
const unitName = "bombvault-desktop.service"

const unitUsage = `  install-unit [run flags]
                  write the systemd user unit that starts it at login
  uninstall-unit  switch that unit off and remove it
`

// installUnit writes the user unit that runs this program with the run flags
// args, and says how to switch it on.
func installUnit(args []string, out io.Writer) int {
	exe, err := os.Executable()
	if err != nil {
		_, _ = fmt.Fprintf(out, "cannot tell where this program lies: %v\n", err)
		return 1
	}
	// An AppImage runs from a folder that is gone once it ends, and its
	// runtime leaves the path of the AppImage itself in APPIMAGE.
	if img := os.Getenv("APPIMAGE"); img != "" {
		exe = img
	}
	path, err := unitPath()
	if err != nil {
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // G301: systemd reads the unit folder as the user
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	if err := os.WriteFile(path, []byte(unitFile(exe, args)), 0o644); err != nil { //nolint:gosec // G306: a unit file holds no secret
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	_, _ = fmt.Fprintf(out, "wrote %s\nswitch it on with:\n  systemctl --user daemon-reload\n  systemctl --user enable --now bombvault-desktop\n", path)
	return 0
}

// uninstallUnit switches the user unit off and removes it. The unit stays
// while systemd cannot switch it off, since the link enable left would start
// it again at the next login.
func uninstallUnit(out io.Writer) int {
	path, err := unitPath()
	if err != nil {
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		_, _ = fmt.Fprintf(out, "there is no user unit at %s\n", path)
		return 0
	}
	if msg, err := exec.Command("systemctl", "--user", "disable", "--now", unitName).CombinedOutput(); err != nil {
		_, _ = fmt.Fprintf(out, "systemctl --user disable --now %s: %v\n%s", unitName, err, msg)
		return 1
	}
	if err := os.Remove(path); err != nil {
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	if msg, err := exec.Command("systemctl", "--user", "daemon-reload").CombinedOutput(); err != nil {
		_, _ = fmt.Fprintf(out, "systemctl --user daemon-reload: %v\n%s", err, msg)
		return 1
	}
	_, _ = fmt.Fprintf(out, "switched off and removed %s\n", path)
	return 0
}

func unitPath() (string, error) {
	conf, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(conf, "systemd", "user", unitName), nil
}
