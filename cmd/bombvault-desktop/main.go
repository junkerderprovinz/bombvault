// Command bombvault-desktop is BombVault installed on a computer, run as a
// systemd user unit that serves its interface to this computer alone.
package main

import (
	"os"

	"github.com/junkerderprovinz/bombvault/internal/desktop"
)

func main() {
	if code, ok := desktop.PlatformCommand(os.Args[1:]); ok {
		os.Exit(code)
	}
	os.Exit(desktop.CLI(os.Args[1:], os.Stdout, os.Stderr, desktop.Tools{}, false))
}
