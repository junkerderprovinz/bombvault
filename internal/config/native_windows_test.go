package config_test

import (
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/config"
)

func TestADesktopOnWindowsKeepsItsFilesWithTheUserItRunsAs(t *testing.T) {
	t.Setenv("ProgramData", `D:\ProgramData`)
	t.Setenv("LOCALAPPDATA", `D:\Users\anna\AppData\Local`)
	t.Setenv("USERPROFILE", `D:\Users\anna`)
	p, err := config.DefaultNativePaths()
	if err != nil {
		t.Fatal(err)
	}
	want := config.NativePaths{
		DataDir:       `D:\Users\anna\AppData\Local\BombVault Desktop\Data`,
		KeyFile:       `D:\Users\anna\AppData\Local\BombVault Desktop\Data\app.key`,
		HostMountRoot: "/",
		BackupDir:     `D:\Users\anna\AppData\Local\BombVault Desktop\Backups`,
		RestoreDir:    `D:\Users\anna\BombVault\Restored`,
		ToolsDir:      `D:\Users\anna\AppData\Local\BombVault Desktop\Data\bin`,
	}
	if p != want {
		t.Errorf("paths = %+v, want %+v", p, want)
	}
}
