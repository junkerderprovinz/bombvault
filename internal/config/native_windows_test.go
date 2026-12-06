package config_test

import (
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/config"
)

func TestADesktopOnWindowsKeepsItsFilesForTheWholeMachine(t *testing.T) {
	t.Setenv("ProgramData", `D:\ProgramData`)
	p, err := config.DefaultNativePaths()
	if err != nil {
		t.Fatal(err)
	}
	want := config.NativePaths{
		DataDir:       `D:\ProgramData\BombVault Desktop`,
		KeyFile:       `D:\ProgramData\BombVault Desktop\app.key`,
		HostMountRoot: "/",
	}
	if p != want {
		t.Errorf("paths = %+v, want %+v", p, want)
	}
}
