package programs

import (
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// holdProfile locks a profile the way a running program does, with a handle
// that shares nothing.
func holdProfile(t *testing.T, profile string) (release func()) {
	t.Helper()
	return hold(t, filepath.Join(profile, "parent.lock"), 0)
}

// holdChromium locks a folder as Chromium does: others may read the file and
// may not delete it, and it goes with the handle.
func holdChromium(t *testing.T, dir string) (release func()) {
	t.Helper()
	return hold(t, filepath.Join(dir, "lockfile"), windows.FILE_FLAG_DELETE_ON_CLOSE)
}

func hold(t *testing.T, file string, flags uint32) (release func()) {
	t.Helper()
	var share uint32
	if flags != 0 {
		share = windows.FILE_SHARE_READ
	}
	name, err := windows.UTF16PtrFromString(file)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, share, nil, windows.CREATE_ALWAYS, flags, 0)
	if err != nil {
		t.Fatal(err)
	}
	return func() { _ = windows.CloseHandle(h) }
}
