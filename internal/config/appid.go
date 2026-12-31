package config

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/flatpak"
)

// DesktopID is the name of the app's desktop entry, without the file's ending.
func DesktopID() string {
	return cmp.Or(flatpak.ID(), "com.junkerderprovinz.bombvault.desktop")
}

// AppID names the app to the system for one data folder, so a second start on
// the same folder brings the running window up while a copy with a folder of
// its own runs beside it. The hash element starts with a letter because on
// Linux the id is a D-Bus name, which a Flatpak may only own below its own ID.
func AppID(dataDir string) string {
	dir, err := filepath.Abs(dataDir)
	if err == nil {
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real
		}
	}
	if runtime.GOOS == "windows" {
		dir = strings.ToLower(dir)
	}
	sum := sha256.Sum256([]byte(dir))
	return DesktopID() + ".d" + hex.EncodeToString(sum[:6])
}
