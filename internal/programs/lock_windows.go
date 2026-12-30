package programs

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// locked reports whether a running program uses the profile. It keeps
// parent.lock open without sharing it, and leaves the file behind when it ends.
func locked(profile string) bool {
	f, err := os.Open(filepath.Join(profile, "parent.lock")) //nolint:gosec // G304: a file of the user's own profile
	if err == nil {
		_ = f.Close()
	}
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION)
}
