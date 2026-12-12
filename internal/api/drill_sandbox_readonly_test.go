package api

import (
	"os"
	"path/filepath"
	"testing"
)

// A restore carries a folder's read-only attribute along, as the probe does
// with C:\Users on Windows, and the sandbox still has to go.
func TestCleanupRemovesASandboxWithAReadOnlyFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bombvault-probe-1")
	locked := filepath.Join(dir, "C", "Users")
	if err := os.MkdirAll(locked, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, drillMarkerName), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(locked, "a.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o500); err != nil { //nolint:gosec // G302: a directory needs its execute bit
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) }) //nolint:gosec // G302: as above
	if err := cleanupDrillSandbox(dir); err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("the sandbox is still there, stat=%v", err)
	}
}
