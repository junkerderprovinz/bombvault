//go:build !windows

package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAToolFolderOfTheUserThatOthersMayChangeIsClosed(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bin")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o770); err != nil { //nolint:gosec // G302: the folder is meant to be too open
		t.Fatal(err)
	}

	if _, err := UnpackTools(packedTools(t, "restic", "rclone"), dir); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(dir); err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("the folder has mode %v, %v, want 0700", fi.Mode().Perm(), err)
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
