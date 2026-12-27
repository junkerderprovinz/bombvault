//go:build linux

package desktop

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/junkerderprovinz/bombvault/internal/flatpak"
)

// unitName is the systemd user unit that runs the instance.
const unitName = "bombvault-desktop.service"

// autostartName is the entry in the session's autostart folder that starts
// the desktop app in the tray.
const autostartName = "bombvault-desktop.desktop"

const unitUsage = `  install-unit [run flags]
                  start BombVault when you sign in: the desktop app in the
                  tray, this command as a systemd user unit
  uninstall-unit  undo install-unit
`

// installUnit has BombVault start when the user signs in. The desktop app
// starts in the tray, as on Windows, and the bare command as a systemd user
// unit with the run flags args.
func installUnit(args []string, out io.Writer, app bool) int {
	if id := flatpak.ID(); id != "" {
		return installFlatpakAutostart(id, args, out)
	}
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
	if app {
		return installAutostart(exe, args, out)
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

// installAutostart writes the autostart entry that starts the app at exe in
// the tray. A unit an earlier install-unit wrote goes first, since it would
// hold the data folder and leave the app without a window.
func installAutostart(exe string, args []string, out io.Writer) int {
	if len(args) > 0 {
		_, _ = fmt.Fprintln(out, errAppFlags)
		return 2
	}
	if code := removeUnit(out); code != 0 {
		return code
	}
	path, err := writeAutostart(autostartEntry(exe))
	if err != nil {
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	_, _ = fmt.Fprintf(out, "BombVault starts in the tray when you sign in (%s)\n", path)
	return 0
}

// installFlatpakAutostart asks the desktop to start the Flatpak id in the
// tray. A desktop without the Background portal reads the entry the portal
// would have written.
func installFlatpakAutostart(id string, args []string, out io.Writer) int {
	if len(args) > 0 {
		_, _ = fmt.Fprintln(out, errAppFlags)
		return 2
	}
	exe, err := os.Executable()
	if err != nil {
		_, _ = fmt.Fprintf(out, "cannot tell where this program lies: %v\n", err)
		return 1
	}
	granted, err := background(true, []string{filepath.Base(exe), TrayFlag})
	if portalMissing(err) {
		_, err = writeAutostart(flatpakEntry(id))
		granted = true
	}
	if err != nil {
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	if !granted {
		_, _ = fmt.Fprintln(out, "the desktop did not allow BombVault to start when you sign in")
		return 1
	}
	_, _ = fmt.Fprintln(out, "BombVault starts in the tray when you sign in")
	return 0
}

// flatpakEntry is the desktop entry that has the session start the Flatpak id
// in the tray, as the Background portal writes it. X-Flatpak tells the desktop
// which app the entry belongs to.
func flatpakEntry(id string) string {
	return trayEntry("flatpak run "+id) + "X-Flatpak=" + id + "\n"
}

var errAppFlags = errors.New("install-unit takes no flags in the desktop app")

// writeAutostart writes entry where the session looks for it at login and
// returns its path.
func writeAutostart(entry string) (string, error) {
	path, err := autostartPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // G301: the session reads the autostart folder as the user
		return "", err
	}
	return path, os.WriteFile(path, []byte(entry), 0o644) //nolint:gosec // G306: a desktop entry holds no secret
}

// uninstallUnit takes the autostart entry and the user unit away.
func uninstallUnit(out io.Writer) int {
	if flatpak.ID() != "" {
		if _, err := background(false, nil); err != nil && !portalMissing(err) {
			_, _ = fmt.Fprintln(out, err)
			return 1
		}
	}
	path, err := autostartPath()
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
	return removeUnit(out)
}

// removeUnit switches the user unit off and removes it. The unit stays while
// a running systemd cannot switch it off, since the link enable left would
// start it again at the next login. Without a user manager nothing runs it,
// so the link goes by hand, as disable would take it.
func removeUnit(out io.Writer) int {
	path, err := unitPath()
	if err != nil {
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return 0
	}
	if !userManagerRuns() {
		link := filepath.Join(filepath.Dir(path), "default.target.wants", unitName)
		for _, p := range []string{link, path} {
			if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
				_, _ = fmt.Fprintln(out, err)
				return 1
			}
		}
		_, _ = fmt.Fprintf(out, "removed %s, no systemd user manager runs\n", path)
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

// userManagerRuns reports whether the user's systemd manager listens where
// systemctl --user looks for it.
func userManagerRuns() bool {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(dir, "systemd", "private")) //nolint:gosec // G703: the user's own runtime folder, read the way systemctl reads it
	return err == nil
}

func unitPath() (string, error) {
	conf, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(conf, "systemd", "user", unitName), nil
}

// autostartPath is the entry's file. The sandbox of a Flatpak points
// XDG_CONFIG_HOME into ~/.var/app, which the session never reads, and passes
// the session's own value on as HOST_XDG_CONFIG_HOME.
func autostartPath() (string, error) {
	if id := flatpak.ID(); id != "" {
		conf := os.Getenv("HOST_XDG_CONFIG_HOME")
		if conf == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			conf = filepath.Join(home, ".config")
		}
		return filepath.Join(conf, "autostart", id+".desktop"), nil
	}
	conf, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(conf, "autostart", autostartName), nil
}
