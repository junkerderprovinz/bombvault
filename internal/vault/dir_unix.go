//go:build !windows

package vault

import "os"

// Dir is the folder the service keeps.
func Dir() string { return "/var/lib/bombvault-vault" }

// Prepare creates dir for the user the service runs as alone.
func Prepare(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.Chmod(dir, 0o700) //nolint:gosec // G302: a folder needs x to be entered
}
