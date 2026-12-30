//go:build !windows

package api

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// holdProgram locks a profile as a Firefox does on a file system without
// fcntl locks, until the test ends. This process would not see its own fcntl
// lock.
func holdProgram(t *testing.T, profile string) {
	t.Helper()
	link := filepath.Join(profile, "lock")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("127.0.1.1:"+strconv.Itoa(os.Getpid()), link); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(link) })
}
