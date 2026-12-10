package api

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// plantedLinks makes a folder with a junction and, where Windows allows it, a
// symbolic link that both lead to outside, as another user could in a folder
// they share with the one who restores.
func plantedLinks(t *testing.T) (data, outside string, links []string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	data, outside = filepath.Join(base, "data"), filepath.Join(base, "outside")
	for _, dir := range []string{data, outside} {
		if err := os.Mkdir(dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(data, "junction"), outside).CombinedOutput(); err != nil { //nolint:gosec // G204: both paths are the test's own
		t.Fatalf("mklink /J: %v: %s", err, out)
	}
	links = []string{"junction"}
	if err := os.Symlink(outside, filepath.Join(data, "symlink")); err == nil {
		links = append(links, "symlink")
	}
	return data, outside, links
}

func TestADesktopRestoreStopsAtAPlantedLinkOrJunction(t *testing.T) {
	data, _, links := plantedLinks(t)
	eng := &stackEngine{}
	s := &Service{engine: eng}
	s.cfg.HostMountRoot, s.cfg.HostSourceRoot = "/", "/"
	adapter := &resticAdapter{engine: eng, refuseWrite: s.refuseLinkOutOfMount}
	ctx := context.Background()

	for _, link := range links {
		target := hostfs.Virtual(filepath.Join(data, link, "config"))
		if err := adapter.RestorePaths(ctx, "repo", "abcd", []string{target}); !errors.Is(err, errLinkOutOfMount) {
			t.Errorf("%s: RestorePaths = %v, want the link refused", link, err)
		}
		if err := adapter.RestoreSubtreeTo(ctx, "repo", "abcd", "/x", target); !errors.Is(err, errLinkOutOfMount) {
			t.Errorf("%s: RestoreSubtreeTo = %v, want the link refused", link, err)
		}
	}
	if eng.restored != 0 {
		t.Errorf("restic restored %d times", eng.restored)
	}
}

func TestADesktopRestoreToAFolderStopsAtAPlantedLinkOrJunction(t *testing.T) {
	data, outside, links := plantedLinks(t)
	f := newPlacementFixture(t)
	f.svc.cfg.HostMountRoot, f.svc.cfg.HostSourceRoot = "/", "/"
	set, err := f.st.CreateFileSet(store.FileSet{Name: "docs", Path: strings.TrimPrefix(hostfs.Virtual(data), "/")})
	if err != nil {
		t.Fatal(err)
	}
	settings, err := f.st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}

	for _, link := range links {
		folder := strings.TrimPrefix(hostfs.Virtual(filepath.Join(data, link, "Restored")), "/")
		if _, err := f.svc.prepareRestoreFileSet(context.Background(), set.ID, "aaaa1111", "local", folder, false); err == nil || !strings.Contains(err.Error(), "invalid target folder") {
			t.Errorf("%s: planning a restore into %s = %v, want the folder refused", link, folder, err)
		}
		settings.RestoreFolder = folder
		if _, cleanup, err := f.svc.newDrillSandbox(settings, "bombvault-drill"); err == nil {
			cleanup()
			t.Errorf("%s: the restore check made its folder in %s", link, folder)
		}
	}
	entries, err := os.ReadDir(outside)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) > 0 {
		t.Errorf("%s got %s through the link", outside, entries[0].Name())
	}
}
