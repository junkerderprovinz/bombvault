package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
	"github.com/junkerderprovinz/bombvault/internal/platform"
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
		if _, err := f.svc.prepareRestoreFileSet(context.Background(), set.ID, "aaaa1111", "local", folder, false); !errors.Is(err, errLinkOutOfMount) {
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

// On a desktop a refusal names the folder and the folder the link leads to,
// so the person can pick that one, and says nothing of a Host Data mount.
func TestADesktopRefusalNamesTheFolderAndWhereTheLinkLeads(t *testing.T) {
	data, outside, links := plantedLinks(t)
	f := newPlacementFixture(t)
	f.svc.SetPlatform(platform.Desktop{})
	f.svc.cfg.HostMountRoot, f.svc.cfg.HostSourceRoot = "/", "/"
	set, err := f.st.CreateFileSet(store.FileSet{Name: "docs", Path: strings.TrimPrefix(hostfs.Virtual(data), "/")})
	if err != nil {
		t.Fatal(err)
	}
	settings, err := f.st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	real := filepath.Join(outside, "Restored")

	for _, link := range links {
		folder := filepath.Join(data, link, "Restored")
		sub := strings.TrimPrefix(hostfs.Virtual(folder), "/")
		_, planErr := f.svc.prepareRestoreFileSet(context.Background(), set.ID, "aaaa1111", "local", sub, false)
		settings.RestoreFolder = sub
		_, _, drillErr := f.svc.newDrillSandbox(settings, "bombvault-drill")
		storedErr := f.svc.refuseLinkOutOfMount([]string{hostfs.Virtual(folder)})
		for what, err := range map[string]error{"a restore to a folder": planErr, "the restore check": drillErr, "a restore in place": storedErr} {
			msg := fmt.Sprint(err)
			if !errors.Is(err, errLinkOutOfMount) || !strings.Contains(msg, folder) || !strings.Contains(msg, real) || strings.Contains(msg, "Host Data") {
				t.Errorf("%s behind the %s: %q, want %s and %s named", what, link, msg, folder, real)
			}
		}

		rec := httptest.NewRecorder()
		placementFail(rec, planErr, nil)
		var env map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		if env["code"] != "link-out-of-mount" || env["at"] != folder || env["suggest"] != real {
			t.Errorf("%s: the refusal sent %v, want the code with %s and %s", link, env, folder, real)
		}
	}
}

func TestADesktopCopyOutOfAnImageNamesTheFolderAndWhereTheLinkLeads(t *testing.T) {
	data, outside, links := plantedLinks(t)
	f := newDiskFixture(t)
	image := f.diskImageOf(t)
	f.svc.cfg.HostMountRoot, f.svc.cfg.HostSourceRoot = "/", "/"

	for _, link := range links {
		folder := filepath.Join(data, link, "Restored")
		target := strings.TrimPrefix(hostfs.Virtual(folder), "/")
		res := f.do("POST", "/api/disks/images/"+image+"/extract", map[string]any{"paths": []string{"/Partition 1/Folder A"}, "target": target})
		if res["ok"] == true || res["code"] != "link-out-of-mount" || res["at"] != folder || res["suggest"] != filepath.Join(outside, "Restored") {
			t.Errorf("%s: extract = %v, want the code with %s and where the link leads", link, res, folder)
		}
	}
	if entries, _ := os.ReadDir(outside); len(entries) > 0 {
		t.Errorf("%s got %s through the link", outside, entries[0].Name())
	}
}
