package api

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/paths"
	"github.com/junkerderprovinz/bombvault/internal/platform"
)

// danglingTree is a mount root with links below it that lead out of it
// through targets that do not exist, one that loops and one that stays inside.
func danglingTree(t *testing.T) (root string) {
	t.Helper()
	base := filepath.ToSlash(t.TempDir())
	root = base + "/mount"
	if err := os.MkdirAll(root+"/appdata", 0o750); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{
		"dangling": base + "/outside/not-yet",
		"relative": "../../outside/not-yet",
		"loop":     root + "/appdata/loop",
		"inside":   root + "/appdata/later",
	} {
		if err := os.Symlink(filepath.FromSlash(target), filepath.FromSlash(root+"/appdata/"+name)); err != nil {
			t.Skipf("no symlinks here: %v", err)
		}
	}
	return root
}

func TestABackupSourceBehindALinkWithoutATargetIsRefused(t *testing.T) {
	root := danglingTree(t)
	s := &Service{}
	s.cfg.HostMountRoot = root
	for _, name := range []string{"dangling", "relative", "loop"} {
		for _, p := range []string{root + "/appdata/" + name, root + "/appdata/" + name + "/docs"} {
			err := s.refuseLinkOutOfMount([]string{p})
			if err == nil || (name != "loop" && !errors.Is(err, errLinkOutOfMount)) {
				t.Errorf("source %s: %v, want it refused", p, err)
			}
		}
	}
	if err := s.refuseLinkOutOfMount([]string{root + "/appdata/inside/docs"}); err != nil {
		t.Errorf("a link to a place below the root: %v", err)
	}
}

func TestARestoreTargetBehindALinkWithoutATargetIsRefused(t *testing.T) {
	root := danglingTree(t)
	s := &Service{}
	s.cfg.HostMountRoot = root
	for _, name := range []string{"dangling", "relative", "loop"} {
		sub := "appdata/" + name + "/restore"
		_, err := paths.ResolveForWrite(root, sub)
		if err == nil {
			t.Errorf("target %s was accepted", sub)
			continue
		}
		if err := s.folderRefusal(sub, err, "invalid"); name != "loop" && !errors.Is(err, errLinkOutOfMount) {
			t.Errorf("target %s: %v, want the link refused", sub, err)
		}
	}
}

func TestACopyNextToTheOriginalIsRefusedBehindALinkWithoutATarget(t *testing.T) {
	root := danglingTree(t)
	s := &Service{}
	s.cfg.HostMountRoot = root
	s.SetPlatform(platform.Desktop{})
	for _, name := range []string{"dangling", "relative", "loop"} {
		original := root + "/appdata/" + name + "/app"
		err := s.guardBesideRoots([]besideRoot{{original: original, copy: original + besideSuffix}})
		if err == nil {
			t.Errorf("a copy below the link %s was accepted", name)
		}
	}
}
