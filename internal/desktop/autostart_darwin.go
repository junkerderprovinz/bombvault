package desktop

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

const unitUsage = `  install-unit [run flags]
                  start BombVault when you sign in: the desktop app in the
                  tray, this command as a launchd agent
  uninstall-unit  undo install-unit
`

// installUnit has launchd start BombVault when the user signs in: the desktop
// app in the tray, the bare command with run and the flags args.
func installUnit(args []string, out io.Writer, app bool) int {
	exe, err := os.Executable()
	if err != nil {
		_, _ = fmt.Fprintf(out, "cannot tell where this program lies: %v\n", err)
		return 1
	}
	launch := append([]string{"run"}, args...)
	if app {
		if len(args) > 0 {
			_, _ = fmt.Fprintln(out, "install-unit takes no flags in the desktop app")
			return 2
		}
		launch = []string{TrayFlag}
	}
	path, err := launchAgentPath()
	if err != nil {
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // G301: launchd reads the folder as the user
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	if err := os.WriteFile(path, []byte(launchAgent(exe, launch)), 0o644); err != nil { //nolint:gosec // G306: a property list holds no secret
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	_, _ = fmt.Fprintf(out, "BombVault starts when you sign in (%s)\n", path)
	return 0
}

// uninstallUnit takes the launch agent away.
func uninstallUnit(out io.Writer) int {
	path, err := launchAgentPath()
	if err != nil {
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	switch err := os.Remove(path); {
	case err == nil:
		_, _ = fmt.Fprintf(out, "removed %s\n", path)
	case !errors.Is(err, fs.ErrNotExist):
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	return 0
}

func launchAgentPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", launchAgentLabel+".plist"), nil
}
