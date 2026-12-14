package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// linuxImageFixture backs up the Linux test disk and returns the snapshot of
// its image.
func linuxImageFixture(t *testing.T) (diskFixture, string) {
	t.Helper()
	f := newDiskFixture(t)
	f.svc.SetDiskSource(writableImages{diskimage.ImageSource{Images: []diskimage.ImageFile{
		{Path: linuxDiskImage(t), Identity: diskimage.Identity{Serial: "LNX1", Model: "Disk L"}},
	}}})
	res := f.do(http.MethodPost, "/api/disks/sets", map[string]any{"name": "linux", "disks": []string{"LNX1"}})
	id := res["set"].(map[string]any)["id"].(string)
	if _, err := f.svc.BackupDiskSet(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	image := f.do(http.MethodGet, "/api/disks/images?set="+id, nil)["images"].([]any)[0].(map[string]any)["id"].(string)
	return f, image
}

func (f diskFixture) raw(method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	f.h.Router().ServeHTTP(rec, jsonReq(method, path, nil))
	return rec
}

func TestASingleFileOfAnImageIsDownloaded(t *testing.T) {
	f, image := linuxImageFixture(t)
	rec := f.raw(http.MethodGet, "/api/disks/images/"+image+"/download?path=%2Froot%2Fboot%2Fvmlinuz-6.1.0-lab")
	if rec.Code != http.StatusOK || rec.Body.String() != "kernel" {
		t.Fatalf("download = %d %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Disposition"); got != `attachment; filename=vmlinuz-6.1.0-lab` {
		t.Errorf("Content-Disposition = %q", got)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("the download is not marked nosniff")
	}
}

func TestADownloadOfAFolderOrAMissingFileIsRefused(t *testing.T) {
	f, image := linuxImageFixture(t)
	for _, p := range []string{"%2Froot%2Fboot", "%2Froot%2Fnothing", "%2Froot", "", "%2Fnothing%2Ffile"} {
		rec := f.raw(http.MethodGet, "/api/disks/images/"+image+"/download?path="+p)
		if rec.Code == http.StatusOK || rec.Header().Get("Content-Disposition") != "" {
			t.Errorf("path %q = %d, want a refusal", p, rec.Code)
		}
	}
}

// fakeMounter reads the tree it is given as a mounted drive would.
type fakeMounter struct {
	unavailable string
	tree        *diskimage.Tree
	label       string
	unmounted   bool
}

func (m *fakeMounter) Available() (bool, string) { return m.unavailable == "", m.unavailable }

func (m *fakeMounter) Mount(label string, tree *diskimage.Tree) (MountedImage, error) {
	m.tree, m.label = tree, label
	return fakeMount{m}, nil
}

type fakeMount struct{ m *fakeMounter }

func (fakeMount) Point() string { return "Z:" }
func (m fakeMount) Unmount() error {
	m.m.unmounted = true
	return nil
}

func TestAnImageIsMountedAndLetGo(t *testing.T) {
	f, image := linuxImageFixture(t)
	m := &fakeMounter{}
	f.svc.SetImageMounter(m)

	state := f.do(http.MethodGet, "/api/disks/mounts", nil)
	if state["supported"] != true || state["available"] != true {
		t.Fatalf("state = %v", state)
	}
	res := f.do(http.MethodPost, "/api/disks/images/"+image+"/mount", nil)
	if res["point"] != "Z:" {
		t.Fatalf("mount = %v", res)
	}
	file, err := m.tree.Open("/root/boot/vmlinuz-6.1.0-lab")
	if err != nil {
		t.Fatal(err)
	}
	buf, _ := io.ReadAll(io.NewSectionReader(file, 0, file.Size()))
	if string(buf) != "kernel" {
		t.Errorf("the mounted tree reads %q", buf)
	}
	again := f.do(http.MethodPost, "/api/disks/images/"+image+"/mount", nil)
	if again["point"] != "Z:" {
		t.Errorf("a second mount of the image = %v, want the first", again)
	}
	listed := f.do(http.MethodGet, "/api/disks/mounts", nil)["mounts"].([]any)
	if len(listed) != 1 || listed[0].(map[string]any)["image"] != image {
		t.Fatalf("mounts = %v", listed)
	}
	f.do(http.MethodDelete, "/api/disks/mounts/"+image, nil)
	if !m.unmounted {
		t.Error("the drive stays mounted")
	}
	if left := f.do(http.MethodGet, "/api/disks/mounts", nil)["mounts"].([]any); len(left) != 0 {
		t.Errorf("mounts after = %v", left)
	}
}

func TestAMountIsRefusedWhereNothingCanMount(t *testing.T) {
	f, image := linuxImageFixture(t)
	if st := f.do(http.MethodGet, "/api/disks/mounts", nil); st["supported"] != false || st["available"] != false {
		t.Errorf("without a mounter = %v", st)
	}
	f.svc.SetImageMounter(&fakeMounter{unavailable: "winfsp"})
	st := f.do(http.MethodGet, "/api/disks/mounts", nil)
	if st["supported"] != true || st["available"] != false || st["reason"] != "winfsp" {
		t.Errorf("state = %v", st)
	}
	code, res := f.call(http.MethodPost, "/api/disks/images/"+image+"/mount", nil)
	if code == http.StatusOK || res["ok"] == true {
		t.Errorf("mount = %d %v", code, res)
	}
}

func TestACheckBeforeADownloadAnswersWithoutTheFile(t *testing.T) {
	f, image := linuxImageFixture(t)
	base := "/api/disks/images/" + image + "/download?check=1&path="
	rec := f.raw(http.MethodGet, base+"%2Froot%2Fboot%2Fvmlinuz-6.1.0-lab")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Disposition") != "" || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Errorf("check of a file = %d %q", rec.Code, rec.Body.String())
	}
	rec = f.raw(http.MethodGet, base+"%2Froot%2Fboot")
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "not a file") {
		t.Errorf("check of a folder = %d %q", rec.Code, rec.Body.String())
	}
}
