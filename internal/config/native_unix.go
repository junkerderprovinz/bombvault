//go:build !windows && !darwin

package config

import (
	"os"
	"path/filepath"
)

// DefaultNativePaths are where the systemd user unit of the desktop instance
// keeps its files, in the XDG folders of the user it runs as. Its root is /,
// so an external disk or a mounted share can hold backups as well as be
// backed up; the user's own permissions draw the line.
func DefaultNativePaths() (NativePaths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return NativePaths{}, err
	}
	state := xdgDir("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
	conf := xdgDir("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	share := xdgDir("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	data := filepath.Join(state, "bombvault-desktop")
	return NativePaths{
		DataDir:       data,
		KeyFile:       filepath.Join(conf, "bombvault-desktop", "app.key"),
		HostMountRoot: "/",
		BackupDir:     filepath.Join(share, "bombvault-desktop"),
		RestoreDir:    filepath.Join(home, "BombVault", "Restored"),
		ToolsDir:      filepath.Join(data, "bin"),
	}, nil
}

// xdgDir is the folder the variable env names, or def when it is unset. The
// XDG spec has a relative path ignored as well.
func xdgDir(env, def string) string {
	if dir := os.Getenv(env); filepath.IsAbs(dir) {
		return dir
	}
	return def
}
