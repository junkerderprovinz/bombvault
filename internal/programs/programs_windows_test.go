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
	name, err := windows.UTF16PtrFromString(filepath.Join(profile, "parent.lock"))
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.CREATE_ALWAYS, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return func() { _ = windows.CloseHandle(h) }
}
