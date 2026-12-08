package api

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
)

// A repository is stored by its virtual path, /C/..., which Windows reads
// against the current drive.
func TestALocalRepoIsFoundByItsVirtualPathOnWindows(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "snapshots"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"config", filepath.Join("snapshots", "aa11")} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	repo := hostfs.Virtual(dir)
	if localRepoMissing(repo) {
		t.Errorf("localRepoMissing(%s) with a config in it", repo)
	}
	if err := (&Service{}).requireExistingRepo(repo, "not yet"); err != nil {
		t.Errorf("requireExistingRepo(%s) = %v", repo, err)
	}
	if names, err := snapshotFileNames(repo); err != nil || names != "aa11" {
		t.Errorf("snapshotFileNames(%s) = %q, %v", repo, names, err)
	}
}
