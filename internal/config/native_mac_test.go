package config

import "testing"

func TestADesktopOnMacKeepsItsFilesWhereMacAppsDo(t *testing.T) {
	want := NativePaths{
		DataDir:       "/Users/anna/Library/Application Support/BombVault/Data",
		KeyFile:       "/Users/anna/Library/Application Support/BombVault/Config/app.key",
		HostMountRoot: "/",
		BackupDir:     "/Users/anna/Library/Application Support/BombVault/Backups",
		RestoreDir:    "/Users/anna/BombVault/Restored",
		CacheDir:      "/Users/anna/Library/Caches/BombVault",
		ToolsDir:      "/Users/anna/Library/Application Support/BombVault/Data/bin",
	}
	if got := macPaths("/Users/anna"); got != want {
		t.Errorf("paths = %+v, want %+v", got, want)
	}
}
