//go:build !windows

package config

import (
	"os"
	"path/filepath"
)

// DefaultNativePaths are where the node's systemd user unit keeps its files,
// in the XDG folders of the user it runs as. It backs up that user's home.
func DefaultNativePaths() (NativePaths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return NativePaths{}, err
	}
	state := xdgDir("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
	conf := xdgDir("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	return NativePaths{
		DataDir:       filepath.Join(state, "bombvault-node"),
		KeyFile:       filepath.Join(conf, "bombvault-node", "node.key"),
		HostMountRoot: home,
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
