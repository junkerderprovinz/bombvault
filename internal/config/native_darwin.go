package config

import "os"

// DefaultNativePaths are where the desktop app on macOS keeps its files. Its
// root is /, so an external disk can hold backups as well as be backed up.
func DefaultNativePaths() (NativePaths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return NativePaths{}, err
	}
	return macPaths(home), nil
}
