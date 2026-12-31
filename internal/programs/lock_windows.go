package programs

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// locked reports whether a running program uses the profile. It keeps
// parent.lock open without sharing it, and leaves the file behind when it ends.
func locked(profile string) bool { return held(filepath.Join(profile, "parent.lock")) }

// chromiumHeld is the same for a browser of the Chromium family.
func chromiumHeld(dir string, _ bool) bool { return held(filepath.Join(dir, "lockfile")) }

func held(file string) bool {
	f, err := os.Open(file) //nolint:gosec // G304: a file of the user's own profile
	if err == nil {
		_ = f.Close()
	}
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION)
}
