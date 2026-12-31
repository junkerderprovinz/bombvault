package config_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/config"
)

// Two copies on one data folder hand over to the window that runs, and a copy
// with a folder of its own runs beside it.
func TestTheAppIDFollowsTheDataFolder(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	for _, d := range []string{a, b} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if config.AppID(a) != config.AppID(filepath.Join(dir, "b", "..", "a")) {
		t.Error("one folder written two ways got two ids")
	}
	if config.AppID(a) == config.AppID(b) {
		t.Error("two folders share one id")
	}
	if !strings.HasPrefix(config.AppID(a), "com.junkerderprovinz.bombvault.desktop.") {
		t.Errorf("AppID = %s, want it below the app's own name", config.AppID(a))
	}
}

// On Linux the id is a D-Bus name, whose elements may not start with a digit.
func TestTheAppIDIsAValidBusName(t *testing.T) {
	element := regexp.MustCompile(`^[A-Za-z_-][A-Za-z0-9_-]*$`)
	for _, dir := range []string{t.TempDir(), "/home/x/.local/state/bombvault-desktop", `C:\Users\anna\AppData\Local\BombVault Desktop\Data`} {
		for _, e := range strings.Split(config.AppID(dir), ".") {
			if !element.MatchString(e) {
				t.Errorf("AppID(%s) has the element %q", dir, e)
			}
		}
	}
}

// The sandbox of a Flatpak lets the app own bus names below its own ID alone.
func TestTheAppIDInAFlatpakLiesBelowItsID(t *testing.T) {
	t.Setenv("FLATPAK_ID", "io.github.junkerderprovinz.bombvault")
	if id := config.AppID(t.TempDir()); !strings.HasPrefix(id, "io.github.junkerderprovinz.bombvault.d") {
		t.Errorf("AppID = %s, want it below the Flatpak's ID", id)
	}
}

func TestTheDesktopIDNamesTheEntryTheAppIsInstalledWith(t *testing.T) {
	t.Setenv("FLATPAK_ID", "")
	if got := config.DesktopID(); got != "com.junkerderprovinz.bombvault.desktop" {
		t.Errorf("outside a Flatpak the desktop id is %q", got)
	}
	t.Setenv("FLATPAK_ID", "io.github.junkerderprovinz.bombvault")
	if got := config.DesktopID(); got != "io.github.junkerderprovinz.bombvault" {
		t.Errorf("in the Flatpak the desktop id is %q", got)
	}
}
