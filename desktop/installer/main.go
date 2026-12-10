// Command installer installs BombVault's desktop app on Windows. build.mjs
// --installer copies BombVault.exe and the logo into build/ and builds this
// around them. Linux gets the AppImage instead.
package main

import (
	"embed"
	"fmt"
	"io/fs"
	"os"

	"github.com/junkerderprovinz/pommelporter"

	"github.com/junkerderprovinz/bombvault/internal/config"
)

var (
	//go:embed build/payload
	payload embed.FS
	//go:embed build/logo.svg
	logo []byte
)

// Set by the build.
var version = "0.0.0"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	files, err := fs.Sub(payload, "build/payload")
	if err != nil {
		return err
	}
	paths, err := config.DefaultNativePaths()
	if err != nil {
		return err
	}
	return pommelporter.Run(pommelporter.App{
		Name:       "BombVault",
		ID:         "com.junkerderprovinz.bombvault.desktop",
		Executable: "BombVault.exe",
		Version:    version,
		Publisher:  "junkerderprovinz",
		Homepage:   "https://github.com/junkerderprovinz/bombvault",
		Accent:     "#FCC419",
		Logo:       logo,
		Payload:    files,
		// The lock of the copy on the usual data folder, so an update or an
		// uninstall asks it to quit and lets a running backup stop cleanly.
		InstanceID: config.AppID(paths.DataDir),
		Choices: []pommelporter.Choice{{
			ID: "autostart",
			Label: map[string]string{
				"en": "Start BombVault in the tray when I sign in",
				"de": "BombVault beim Anmelden im Infobereich starten",
			},
			Do:   []string{"install-unit"},
			Undo: []string{"uninstall-unit"},
		}},
		// The data folder and the storage locations are outside the install
		// folder and stay.
		Stays: map[string]pommelporter.Stay{
			"en": {Item: "Your backups, folders and settings", Note: "Your backups, folders and settings are still there."},
			"de": {Item: "Deine Sicherungen, Ordner und Einstellungen", Note: "Deine Sicherungen, Ordner und Einstellungen sind noch da."},
		},
	})
}
