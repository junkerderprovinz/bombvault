package config

import (
	"os"
	"path/filepath"
)

// DefaultNativePaths are where the desktop instance keeps its files on
// Windows: its own in ProgramData, the user's backups and the programs it
// runs in their local app data and what they restore in their profile. Its paths are virtual POSIX
// paths, so "/" holds every drive.
func DefaultNativePaths() (NativePaths, error) {
	dir := filepath.Join(stringOr(os.Getenv("ProgramData"), `C:\ProgramData`), "BombVault Desktop")
	local, err := os.UserCacheDir()
	if err != nil {
		return NativePaths{}, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return NativePaths{}, err
	}
	return NativePaths{
		DataDir:       dir,
		KeyFile:       filepath.Join(dir, "app.key"),
		HostMountRoot: "/",
		BackupDir:     filepath.Join(local, "BombVault Desktop"),
		RestoreDir:    filepath.Join(home, "BombVault", "Restored"),
		// Not in ProgramData, where whoever comes first owns the folder.
		ToolsDir: filepath.Join(local, "BombVault Desktop", "bin"),
	}, nil
}
