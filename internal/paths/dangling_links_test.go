package paths_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/paths"
)

func linkOrSkip(t *testing.T, target, name string) {
	t.Helper()
	if err := os.Symlink(target, name); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
}

func TestResolveForWriteRefusesLinksThatLeadOutThroughTargetsThatDoNotExist(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "mount")
	outside := filepath.Join(base, "outside")
	for _, dir := range []string{filepath.Join(root, "appdata"), outside} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	app := filepath.Join(root, "appdata")
	linkOrSkip(t, filepath.Join(outside, "not-yet"), filepath.Join(app, "dangling"))
	linkOrSkip(t, filepath.Join("..", "..", "outside", "not-yet"), filepath.Join(app, "relative"))
	linkOrSkip(t, filepath.Join(app, "dangling"), filepath.Join(app, "chain"))
	linkOrSkip(t, filepath.Join(app, "loop"), filepath.Join(app, "loop"))
	linkOrSkip(t, filepath.Join(app, "b"), filepath.Join(app, "a"))
	linkOrSkip(t, filepath.Join(app, "a"), filepath.Join(app, "b"))
	linkOrSkip(t, filepath.Join(root, "appdata", "later"), filepath.Join(app, "inside"))

	for _, sub := range []string{
		"appdata/dangling", "appdata/dangling/restore", "appdata/relative", "appdata/relative/restore/new",
		"appdata/chain", "appdata/chain/restore", "appdata/loop", "appdata/loop/restore", "appdata/a", "appdata/a/restore",
	} {
		if _, err := paths.ResolveForWrite(filepath.ToSlash(root), sub); err == nil {
			t.Errorf("%s was accepted, want it refused", sub)
		}
	}
	for _, sub := range []string{"appdata/inside", "appdata/inside/restore"} {
		if _, err := paths.ResolveForWrite(filepath.ToSlash(root), sub); err != nil {
			t.Errorf("%s: %v, a link to a place below the root that does not exist yet is fine", sub, err)
		}
	}
}

func TestCheckStoredPathRefusesADanglingLinkOutOfTheRoot(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "mount")
	if err := os.MkdirAll(filepath.Join(root, "appdata"), 0o750); err != nil {
		t.Fatal(err)
	}
	linkOrSkip(t, filepath.Join(base, "outside", "not-yet"), filepath.Join(root, "appdata", "x"))
	stored := filepath.ToSlash(filepath.Join(root, "appdata", "x", "app"))
	if err := paths.CheckStoredPath(filepath.ToSlash(root), stored); !errors.Is(err, paths.ErrLinkEscape) {
		t.Errorf("CheckStoredPath(%s) = %v, want ErrLinkEscape", stored, err)
	}
}
