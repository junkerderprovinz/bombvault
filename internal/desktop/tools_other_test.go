//go:build !windows

package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestAToolFolderOtherUsersMayChangeIsRefused(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bin")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o770); err != nil { //nolint:gosec // G302: the folder is meant to be too open
		t.Fatal(err)
	}

	if _, err := UnpackTools(packedTools(t, "restic", "rclone"), dir); !errors.Is(err, errToolDirShared) {
		t.Fatalf("UnpackTools = %v, want the folder refused", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) > 0 {
		t.Errorf("a refused folder got %s", entries[0].Name())
	}
}

func TestTheToolFolderIsMadeForThisUserAlone(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bin")
	if _, err := UnpackTools(packedTools(t, "restic", "rclone"), dir); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		t.Errorf("the folder has mode %v", fi.Mode().Perm())
	}
}
