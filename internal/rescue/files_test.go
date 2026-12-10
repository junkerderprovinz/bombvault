package rescue_test

import (
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/rescue"
)

// ntfsImages is one image of a disk whose only partition holds the small NTFS
// volume go-ntfs tests itself with.
func ntfsImages(t *testing.T) ([]rescue.Image, []byte) {
	t.Helper()
	f, err := os.Open(filepath.Join("..", "diskimage", "testdata", "ntfs.img.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // opened for reading only
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	vol, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	disk := make([]byte, 16<<20)
	copy(disk[1<<20:], vol)
	layout := diskimage.Layout{
		Identity:   diskimage.Identity{Serial: "DATA1", Model: "Data disk", Size: int64(len(disk))},
		Scheme:     "gpt",
		Partitions: []diskimage.Partition{{Index: 1, Start: 1 << 20, Size: int64(len(vol)), FS: "ntfs", Role: diskimage.RoleData}},
	}
	return []rescue.Image{{ID: "img-data", SetID: "set2", SetName: "Data", At: time.Unix(1_765_000_000, 0), Keys: []string{"DATA1"}, Disks: []diskimage.Layout{layout}}}, disk
}

func TestTheFilesOfAFoundImageGoOntoAPluggedInStick(t *testing.T) {
	root := computer(t)
	root.file(t, "sys/block/sdb/dev", "8:16\n")
	root.file(t, "run/udev/data/b8:16", "E:ID_BUS=usb\n")
	const loc = "rest:https://tower:8000/files"
	images, disk := ntfsImages(t)
	r := &fakeRunner{}
	cat := &fakeCatalog{images: map[string][]rescue.Image{loc: images}, disk: disk}
	s := newService(t, root, r, cat, nil, fakeProbe{loc: "pw"})
	if _, err := s.Find(context.Background(), "rest", map[string]string{"url": loc, "password": "pw"}); err != nil {
		t.Fatal(err)
	}
	h := s.Handler(http.NotFoundHandler(), nil, "", nil)

	const file = "/Partition 1/Folder A/Folder B/Hello world text document.txt"
	var listed struct {
		OK    bool
		Files []rescue.FileView
	}
	get(t, h, "/api/disks/images/img-data/files", &listed)
	kinds := map[string]string{}
	for _, f := range listed.Files {
		kinds[f.Path] = f.Type
	}
	if !listed.OK || kinds[file] != "file" || kinds["/Partition 1/Folder A"] != "dir" || kinds["/Partition 1"] != "dir" {
		t.Fatalf("files %+v", listed)
	}

	var copied struct {
		OK    bool
		Count int
		Error string
	}
	post(t, h, "/api/disks/images/img-data/extract", map[string]any{"paths": []string{"/Partition 1/Folder A"}, "target": "media/sdb1/rescued"}, &copied)
	if !copied.OK || copied.Count < 1 {
		t.Fatalf("copied %+v", copied)
	}
	got, err := os.ReadFile(filepath.Join(string(root), "media", "sdb1", "rescued", "Partition 1", "Folder A", "Folder B", "Hello world text document.txt"))
	if err != nil || string(got) != "Hello world!" {
		t.Errorf("copied file %q, %v", got, err)
	}
	if !r.ranLike("mount /dev/sdb1 "+filepath.Join(string(root), "media", "sdb1")) || r.ranLike("mount /dev/nvme") || r.ranLike("mount /dev/sda") {
		t.Errorf("mounted:\n%s", strings.Join(r.ran, "\n"))
	}

	for _, target := range []string{"media", "media/nvme1n1p4", "run/bombvault", "media/sdb1/../../etc"} {
		copied.OK = false
		post(t, h, "/api/disks/images/img-data/extract", map[string]any{"paths": []string{file}, "target": target}, &copied)
		if copied.OK {
			t.Errorf("copied onto %s", target)
		}
	}
	if _, err := os.Stat(filepath.Join(string(root), "etc")); err == nil {
		t.Error("a copy left the stick")
	}
}

func TestTheFilesOfAnImageTheStickDidNotFindAreRefused(t *testing.T) {
	s := newService(t, computer(t), &fakeRunner{}, &fakeCatalog{}, nil, nil)
	if _, err := s.Files(context.Background(), "img-elsewhere"); err != rescue.ErrNoImage {
		t.Errorf("err = %v, want ErrNoImage", err)
	}
	if _, err := s.Extract(context.Background(), "img-elsewhere", nil, "media/sdb1"); err == nil {
		t.Error("copied files of an image nobody found")
	}
}
