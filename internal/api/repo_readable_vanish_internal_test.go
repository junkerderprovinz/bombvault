package api

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// goneEntry is a listed entry that no longer exists by the time the walk looks
// at it, as with a lock restic drops or a pack a prune deletes mid-walk.
type goneEntry struct {
	parent, name string
	dir          bool
}

func (g goneEntry) Name() string { return g.name }
func (g goneEntry) IsDir() bool  { return g.dir }

func (g goneEntry) Type() fs.FileMode {
	if g.dir {
		return fs.ModeDir
	}
	return 0
}

func (g goneEntry) Info() (fs.FileInfo, error) {
	return os.Lstat(filepath.Join(g.parent, g.name))
}

// listWith makes every directory listing during the test go through list.
func listWith(t *testing.T, list func(dir string) ([]fs.DirEntry, error)) {
	t.Helper()
	old := readDir
	readDir = list
	t.Cleanup(func() { readDir = old })
}

// listingAlso adds entries that are gone to the listing of their parent.
func listingAlso(gone ...goneEntry) func(string) ([]fs.DirEntry, error) {
	return func(dir string) ([]fs.DirEntry, error) {
		entries, err := os.ReadDir(dir)
		for _, g := range gone {
			if filepath.Clean(g.parent) == filepath.Clean(dir) {
				entries = append(entries, g)
			}
		}
		return entries, err
	}
}

func newWalkRepo(t *testing.T) (repo, stampDir string) {
	t.Helper()
	repo, stampDir = t.TempDir(), t.TempDir()
	pack := filepath.Join(repo, "data", "aa", "pack")
	if err := os.MkdirAll(filepath.Dir(pack), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "locks"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pack, []byte("pack"), 0o600); err != nil {
		t.Fatal(err)
	}
	return repo, stampDir
}

func hasStamp(stampDir, repo string) bool {
	_, err := os.Stat(permStampPath(stampDir, repo))
	return err == nil
}

func TestAFileRemovedDuringTheWalkStillLeavesAStamp(t *testing.T) {
	repo, stampDir := newWalkRepo(t)
	listWith(t, listingAlso(goneEntry{parent: filepath.Join(repo, "locks"), name: "lock"}))

	makeRepoReadable(repo, stampDir)

	if !hasStamp(stampDir, repo) {
		t.Fatal("a lock that went away during the walk cost the pass its stamp, so the next pass walks everything")
	}
}

func TestADirectoryRemovedDuringTheWalkStillLeavesAStamp(t *testing.T) {
	repo, stampDir := newWalkRepo(t)
	listWith(t, listingAlso(goneEntry{parent: filepath.Join(repo, "data"), name: "bb", dir: true}))

	makeRepoReadable(repo, stampDir)

	if !hasStamp(stampDir, repo) {
		t.Fatal("a directory that went away during the walk cost the pass its stamp")
	}
}

func TestADirectoryRemovedBeforeItIsListedStillLeavesAStamp(t *testing.T) {
	repo, stampDir := newWalkRepo(t)
	vanishing := filepath.Join(repo, "data", "aa")
	listWith(t, func(dir string) ([]fs.DirEntry, error) {
		if filepath.Clean(dir) == vanishing {
			return nil, &fs.PathError{Op: "open", Path: dir, Err: fs.ErrNotExist}
		}
		return os.ReadDir(dir)
	})

	makeRepoReadable(repo, stampDir)

	if !hasStamp(stampDir, repo) {
		t.Fatal("a directory that went away before it was listed cost the pass its stamp")
	}
}

func TestADirectoryThatCannotBeListedLeavesNoStamp(t *testing.T) {
	repo, stampDir := newWalkRepo(t)
	locked := filepath.Join(repo, "data", "aa")
	listWith(t, func(dir string) ([]fs.DirEntry, error) {
		if filepath.Clean(dir) == locked {
			return nil, &fs.PathError{Op: "open", Path: dir, Err: fs.ErrPermission}
		}
		return os.ReadDir(dir)
	})

	makeRepoReadable(repo, stampDir)

	if hasStamp(stampDir, repo) {
		t.Fatal("a pass that could not list a directory left a stamp, so the next pass would skip what this one never saw")
	}
}
