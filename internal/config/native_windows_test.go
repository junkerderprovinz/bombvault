package config_test

import (
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/config"
)

func TestANodeOnWindowsKeepsItsFilesForTheWholeMachine(t *testing.T) {
	t.Setenv("ProgramData", `D:\ProgramData`)
	p, err := config.DefaultNativePaths()
	if err != nil {
		t.Fatal(err)
	}
	want := config.NativePaths{
		DataDir:       `D:\ProgramData\BombVault Node`,
		KeyFile:       `D:\ProgramData\BombVault Node\node.key`,
		HostMountRoot: "/",
	}
	if p != want {
		t.Errorf("paths = %+v, want %+v", p, want)
	}
}
