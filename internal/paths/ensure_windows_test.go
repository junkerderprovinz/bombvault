package paths_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
	"github.com/junkerderprovinz/bombvault/internal/paths"
)

// Resolve under the root of a desktop answers /C/Users/... and Windows would
// take that for a folder C in the root of the current drive.
func TestAFolderInVirtualFormIsMadeOnItsOwnDrive(t *testing.T) {
	dir := t.TempDir()
	for name, ensure := range map[string]func(string) error{
		"EnsureDir":         paths.EnsureDir,
		"EnsureDirReadable": paths.EnsureDirReadable,
		"EnsureEmptyDir":    paths.EnsureEmptyDir,
	} {
		want := filepath.Join(dir, name, "Restored")
		if err := ensure(hostfs.Virtual(want)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if fi, err := os.Stat(want); err != nil || !fi.IsDir() {
			t.Errorf("%s(%s) made no folder at %s: %v", name, hostfs.Virtual(want), want, err)
		}
	}
}

func TestAFolderInVirtualFormIsReadOnItsOwnDrive(t *testing.T) {
	full := filepath.Join(t.TempDir(), "full")
	if err := os.Mkdir(full, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(full, "a.txt"), []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	if paths.EmptyOrMissing(hostfs.Virtual(full)) {
		t.Errorf("EmptyOrMissing(%s) took the folder with a file for an empty one", hostfs.Virtual(full))
	}
}
