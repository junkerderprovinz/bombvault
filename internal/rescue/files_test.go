package rescue_test

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/rescue"
)

// linuxImages is one image of a disk with an EFI partition, an ext4 root
// and a BitLocker volume, each partition carrying only the signature that
// tells its file system.
func linuxImages() ([]rescue.Image, []byte) {
	const mib = 1 << 20
	disk := make([]byte, 16*mib)
	copy(disk[1*mib+82:], "FAT32   ")
	binary.LittleEndian.PutUint16(disk[2*mib+1024+56:], 0xEF53)
	copy(disk[10*mib+3:], "-FVE-FS-")
	layout := diskimage.Layout{
		Identity: diskimage.Identity{Serial: "LIN1", Model: "Linux disk", Size: int64(len(disk))},
		Scheme:   "gpt",
		Partitions: []diskimage.Partition{
			{Index: 1, Start: 1 * mib, Size: 1 * mib, Label: "EFI", Role: diskimage.RoleESP},
			{Index: 2, Start: 2 * mib, Size: 8 * mib, Role: diskimage.RoleSystem},
			{Index: 3, Start: 10 * mib, Size: 4 * mib, Role: diskimage.RoleData},
		},
	}
	return []rescue.Image{{ID: "img-linux", SetID: "set3", SetName: "Linux", At: time.Unix(1_765_000_000, 0), Keys: []string{"LIN1"}, Disks: []diskimage.Layout{layout}}}, disk
}

func write(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil { //nolint:gosec // G301: test folder
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil { //nolint:gosec // G306: test file
		t.Fatal(err)
	}
}

func TestTheFilesOfAFoundImageAreMountedReadOnlyAndCopiedOntoAStick(t *testing.T) {
	root := computer(t)
	root.file(t, "sys/block/sdb/dev", "8:16\n")
	root.file(t, "run/udev/data/b8:16", "E:ID_BUS=usb\n")
	root.file(t, "sys/block/nbd0/pid", "77\n")
	const loc = "rest:https://tower:8000/files"
	images, disk := linuxImages()
	r := &fakeRunner{}
	cat := &fakeCatalog{images: map[string][]rescue.Image{loc: images}, disk: disk}
	s := newService(t, root, r, cat, nil, fakeProbe{loc: "pw"})
	if _, err := s.Find(context.Background(), "rest", map[string]string{"url": loc, "password": "pw"}); err != nil {
		t.Fatal(err)
	}
	// What the kernel shows once it mounted the root through NBD.
	mounted := filepath.Join(s.Work, "image", "Partition 2")
	write(t, filepath.Join(mounted, "etc", "hostname"), "old-laptop\n")
	for i := range 1005 {
		write(t, filepath.Join(mounted, "var", "log", fmt.Sprintf("%04d.log", i)), "")
	}
	write(t, filepath.Join(mounted, "var", "log", "Readme"), "")
	write(t, filepath.Join(mounted, "var", "log", "apple"), "")
	h := s.Handler(http.NotFoundHandler(), nil, "", nil)

	var listed struct {
		OK    bool
		Files []rescue.FileView
		Next  string
	}
	get(t, h, "/api/disks/images/img-linux/files", &listed)
	if !listed.OK || len(listed.Files) != 2 || listed.Files[0].Path != "/EFI" || listed.Files[1].Path != "/Partition 2" {
		t.Fatalf("volumes %+v", listed)
	}
	if !r.ranLike("modprobe nbd") || !r.ranLike("nbd-client -N d0p2 -readonly 127.0.0.1 ") || !r.ranLike("mount -t ext4 -o ro,noload /dev/nbd2 "+mounted) ||
		!r.ranLike("mount -t vfat -o ro /dev/nbd1 ") || r.ranWith("d0p3") || r.ranWith("/dev/nbd0") {
		t.Errorf("ran:\n%s", strings.Join(r.ran, "\n"))
	}

	get(t, h, "/api/disks/images/img-linux/files?path="+url.QueryEscape("/Partition 2/var/log"), &listed)
	if !listed.OK || len(listed.Files) != 1000 || listed.Next != "0999.log" || listed.Files[0].Path != "/Partition 2/var/log/0000.log" {
		t.Fatalf("first page: %d files, next %q", len(listed.Files), listed.Next)
	}
	get(t, h, "/api/disks/images/img-linux/files?path="+url.QueryEscape("/Partition 2/var/log")+"&after="+listed.Next, &listed)
	if !listed.OK || len(listed.Files) != 7 || listed.Next != "" || listed.Files[5].Path != "/Partition 2/var/log/apple" {
		t.Fatalf("second page: %+v, next %q", listed.Files, listed.Next)
	}

	var copied struct {
		OK    bool
		Count int
	}
	post(t, h, "/api/disks/images/img-linux/extract", map[string]any{"paths": []string{"/Partition 2/etc"}, "target": "media/sdb1/rescued"}, &copied)
	if !copied.OK || copied.Count != 1 {
		t.Fatalf("copied %+v", copied)
	}
	got, err := os.ReadFile(filepath.Join(string(root), "media", "sdb1", "rescued", "Partition 2", "etc", "hostname"))
	if err != nil || string(got) != "old-laptop\n" {
		t.Errorf("copied file %q, %v", got, err)
	}
	if !r.ranLike("mount /dev/sdb1 "+filepath.Join(string(root), "media", "sdb1")) || r.ranLike("mount /dev/nvme") {
		t.Errorf("mounted:\n%s", strings.Join(r.ran, "\n"))
	}
	for _, target := range []string{"media", "media/nvme1n1p4", "run/bombvault", "media/sdb1/../../etc"} {
		copied.OK = false
		post(t, h, "/api/disks/images/img-linux/extract", map[string]any{"paths": []string{"/Partition 2/etc"}, "target": target}, &copied)
		if copied.OK {
			t.Errorf("copied onto %s", target)
		}
	}

	// The stick runs on Linux, where the folder browser's paths are the real ones.
	outside := t.TempDir()
	if runtime.GOOS == "linux" {
		if err := os.Symlink(outside, filepath.Join(string(root), "media", "sdb1", "elsewhere")); err != nil {
			t.Fatal(err)
		}
		var refused struct {
			OK   bool
			Code string
			At   string
		}
		post(t, h, "/api/disks/images/img-linux/extract", map[string]any{"paths": []string{"/Partition 2/etc"}, "target": "media/sdb1/elsewhere/rescued"}, &refused)
		if refused.OK || refused.Code != "link-out-of-mount" || refused.At != "/media/sdb1/elsewhere/rescued" {
			t.Errorf("a target behind a link: %+v", refused)
		}
		if entries, _ := os.ReadDir(outside); len(entries) != 0 {
			t.Errorf("wrote through the link: %v", entries)
		}
	}

	if err := s.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !r.ranLike("umount "+mounted) || !r.ranLike("nbd-client -d /dev/nbd2") {
		t.Errorf("the image was not let go:\n%s", strings.Join(r.ran, "\n"))
	}
}

func TestAVolumeMountsWhenItsNBDDeviceIsHeldForAMoment(t *testing.T) {
	const loc = "rest:https://tower:8000/files"
	images, disk := linuxImages()
	// The kernel refuses a device udev still holds open while it probes the
	// devices modprobe just made.
	r := &fakeRunner{failOnce: map[string]error{
		"nbd-client -N d0p1 ": errors.New("nbd-client: exit status 1: Negotiation: ..size = 1MB\nError: Failed to setup device, check dmesg"),
	}}
	cat := &fakeCatalog{images: map[string][]rescue.Image{loc: images}, disk: disk}
	s := newService(t, computer(t), r, cat, nil, fakeProbe{loc: "pw"})
	if _, err := s.Find(context.Background(), "rest", map[string]string{"url": loc, "password": "pw"}); err != nil {
		t.Fatal(err)
	}
	files, _, err := s.Files(context.Background(), "img-linux", "", "")
	if err != nil || len(files) != 2 || files[0].Path != "/EFI" || files[1].Path != "/Partition 2" {
		t.Fatalf("volumes %+v, %v", files, err)
	}
	if !r.ranLike("mount -t vfat -o ro /dev/nbd0 ") || !r.ranLike("mount -t ext4 -o ro,noload /dev/nbd1 ") {
		t.Errorf("ran:\n%s", strings.Join(r.ran, "\n"))
	}
}

func TestTheFilesOfAnImageTheStickDidNotFindAreRefused(t *testing.T) {
	s := newService(t, computer(t), &fakeRunner{}, &fakeCatalog{}, nil, nil)
	if _, _, err := s.Files(context.Background(), "img-elsewhere", "", ""); err != rescue.ErrNoImage {
		t.Errorf("err = %v, want ErrNoImage", err)
	}
	if _, err := s.Extract(context.Background(), "img-elsewhere", []string{"/x"}, "media/sdb1"); err == nil {
		t.Error("copied files of an image nobody found")
	}
}
