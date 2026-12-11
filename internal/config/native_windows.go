package config

import (
	"os"
	"path/filepath"
)

// DefaultNativePaths are where the desktop instance keeps its files on
// Windows: its own, the programs it runs and the user's backups in their local
// app data, and what they restore in their profile. The data folder is closed
// to everybody but the user, so each Windows account needs one of its own. Its
// paths are virtual POSIX paths, so "/" holds every drive.
func DefaultNativePaths() (NativePaths, error) {
	local, err := os.UserCacheDir()
	if err != nil {
		return NativePaths{}, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return NativePaths{}, err
	}
	app := filepath.Join(local, "BombVault Desktop")
	data := filepath.Join(app, "Data")
	return NativePaths{
		DataDir:       data,
		KeyFile:       filepath.Join(data, "app.key"),
		HostMountRoot: "/",
		BackupDir:     filepath.Join(app, "Backups"),
		RestoreDir:    filepath.Join(home, "BombVault", "Restored"),
		ToolsDir:      filepath.Join(data, "bin"),
	}, nil
}
