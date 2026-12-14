//go:build !windows

package vault

import (
	"os"
	"path/filepath"
	"testing"
)

func lockedFile(t *testing.T) string {
	t.Helper()
	if os.Getuid() == 0 {
		t.Skip("root deletes anything")
	}
	dir := filepath.Join(t.TempDir(), "locked")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, "canary")
	if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil { //nolint:gosec // G302: a folder needs x to be entered
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) }) //nolint:gosec // G302: a folder needs x to be entered
	return f
}
