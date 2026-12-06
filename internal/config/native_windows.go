package config

import (
	"os"
	"path/filepath"
)

// DefaultNativePaths are where the node's Windows service keeps its files,
// for the whole machine. Its paths are virtual POSIX paths, so "/" holds
// every drive.
func DefaultNativePaths() (NativePaths, error) {
	dir := filepath.Join(stringOr(os.Getenv("ProgramData"), `C:\ProgramData`), "BombVault Node")
	return NativePaths{DataDir: dir, KeyFile: filepath.Join(dir, "node.key"), HostMountRoot: "/"}, nil
}
