package desktop

import (
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/windows/registry"
)

const unitUsage = `  install-unit    start BombVault in the tray when you sign in to Windows
  uninstall-unit  undo install-unit
`

// runKey is where Windows looks up the programs it starts when the user signs
// in, below HKEY_CURRENT_USER.
var runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

// runValue names BombVault's entry there.
const runValue = "BombVault"

// installUnit has Windows start this program in the tray when the user signs
// in. It has to be the app, which backs up from the tray: a command such as
// run would leave it without its window and tray.
func installUnit(args []string, out io.Writer, _ bool) int {
	if len(args) > 0 {
		_, _ = fmt.Fprintln(out, "install-unit takes no flags on Windows")
		return 2
	}
	exe, err := os.Executable()
	if err != nil {
		_, _ = fmt.Fprintf(out, "cannot tell where this program lies: %v\n", err)
		return 1
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	defer func() { _ = k.Close() }()
	if err := k.SetStringValue(runValue, `"`+exe+`" `+TrayFlag); err != nil {
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	_, _ = fmt.Fprintln(out, "BombVault starts when you sign in to Windows")
	return 0
}

// uninstallUnit takes BombVault out of what Windows starts when the user signs
// in.
func uninstallUnit(out io.Writer) int {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err == nil {
		err = k.DeleteValue(runValue)
		_ = k.Close()
	}
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	_, _ = fmt.Fprintln(out, "BombVault does not start when you sign in to Windows")
	return 0
}
