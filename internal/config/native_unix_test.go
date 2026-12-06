//go:build !windows

package config_test

import (
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/config"
)

func TestANodeOnLinuxKeepsItsFilesWhereXDGSays(t *testing.T) {
	t.Setenv("HOME", "/home/anna")
	t.Setenv("XDG_STATE_HOME", "/srv/state")
	t.Setenv("XDG_CONFIG_HOME", "/srv/conf")
	p, err := config.DefaultNativePaths()
	if err != nil {
		t.Fatal(err)
	}
	want := config.NativePaths{
		DataDir:       "/srv/state/bombvault-node",
		KeyFile:       "/srv/conf/bombvault-node/node.key",
		HostMountRoot: "/home/anna",
	}
	if p != want {
		t.Errorf("paths = %+v, want %+v", p, want)
	}
}

func TestANodeOnLinuxFallsBackToTheXDGDefaults(t *testing.T) {
	t.Setenv("HOME", "/home/anna")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	p, err := config.DefaultNativePaths()
	if err != nil {
		t.Fatal(err)
	}
	want := config.NativePaths{
		DataDir:       "/home/anna/.local/state/bombvault-node",
		KeyFile:       "/home/anna/.config/bombvault-node/node.key",
		HostMountRoot: "/home/anna",
	}
	if p != want {
		t.Errorf("paths = %+v, want %+v", p, want)
	}
}
