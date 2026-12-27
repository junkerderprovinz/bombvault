// Package flatpak tells whether the program runs inside a Flatpak sandbox.
// There it reaches folders but no disks, sets up no service that runs as root,
// and asks the desktop through a portal to start it when the user signs in.
package flatpak

import (
	"os"
	"strings"
)

// infoFile is where Flatpak describes the sandbox to the program in it.
var infoFile = "/.flatpak-info"

// ID returns the application ID the program runs under inside a Flatpak, or ""
// outside one.
func ID() string {
	if id := os.Getenv("FLATPAK_ID"); id != "" {
		return id
	}
	info, err := os.ReadFile(infoFile)
	if err != nil {
		return ""
	}
	for line := range strings.Lines(string(info)) {
		if id, ok := strings.CutPrefix(strings.TrimSpace(line), "name="); ok {
			return id
		}
	}
	return ""
}
