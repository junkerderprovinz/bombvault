//go:build !windows

package config_test

import (
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/config"
)

func TestADesktopOnLinuxKeepsItsFilesWhereXDGSays(t *testing.T) {
	t.Setenv("HOME", "/home/anna")
	t.Setenv("XDG_STATE_HOME", "/srv/state")
	t.Setenv("XDG_CONFIG_HOME", "/srv/conf")
	p, err := config.DefaultNativePaths()
	if err != nil {
		t.Fatal(err)
	}
	want := config.NativePaths{
		DataDir:       "/srv/state/bombvault-desktop",
		KeyFile:       "/srv/conf/bombvault-desktop/app.key",
		HostMountRoot: "/",
	}
	if p != want {
		t.Errorf("paths = %+v, want %+v", p, want)
	}
}

func TestADesktopOnLinuxFallsBackToTheXDGDefaults(t *testing.T) {
	t.Setenv("HOME", "/home/anna")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	p, err := config.DefaultNativePaths()
	if err != nil {
		t.Fatal(err)
	}
	want := config.NativePaths{
		DataDir:       "/home/anna/.local/state/bombvault-desktop",
		KeyFile:       "/home/anna/.config/bombvault-desktop/app.key",
		HostMountRoot: "/",
	}
	if p != want {
		t.Errorf("paths = %+v, want %+v", p, want)
	}
}
