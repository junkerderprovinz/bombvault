package api

import (
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// holdProgram locks a profile as a running Firefox does, until the test ends.
func holdProgram(t *testing.T, profile string) {
	t.Helper()
	name, err := windows.UTF16PtrFromString(filepath.Join(profile, "parent.lock"))
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.CREATE_ALWAYS, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = windows.CloseHandle(h) })
}
