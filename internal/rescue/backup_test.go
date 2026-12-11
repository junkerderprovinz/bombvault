package rescue_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/diskimagetest"
	"github.com/junkerderprovinz/bombvault/internal/rescue"
)

// oldDisk adds vdb to root: a 16 MiB disk with an ext4 partition and one
// without a file system partclone knows, each filled with its own byte.
func oldDisk(t *testing.T, root sysRoot) []byte {
	t.Helper()
	const mib = 1 << 20
	img := make([]byte, 16*mib)
	diskimagetest.WriteGPT(img, []diskimagetest.Part{
		{First: 2048, Last: 18431, Type: diskimagetest.TypeBasicData, Name: "root"},
		{First: 18432, Last: 30719, Type: diskimagetest.TypeBasicData, Name: "raw"},
	})
	for i := range 8 * mib {
		img[1*mib+i] = 'e'
	}
	for i := range 6 * mib {
		img[9*mib+i] = 'r'
	}
	root.disk(t, "vdb", "OLD1", "Old disk", int64(len(img)), "vdb1", "vdb2")
	root.file(t, "sys/block/vdb/vdb2/partition", "2\n")
	root.file(t, "dev/vdb", string(img))
	return img
}

const oldLsblk = `{"blockdevices":[
 {"name":"sda","partn":null,"size":32000000000,"fstype":"iso9660","label":"BOMBVAULT","parttype":null,"children":[
  {"name":"sda1","partn":1,"size":900000000,"fstype":"iso9660","label":"BOMBVAULT","parttype":null}]},
 {"name":"vdb","partn":null,"size":16777216,"fstype":null,"label":null,"parttype":null,"children":[
  {"name":"vdb1","partn":1,"size":8388608,"fstype":"ext4","label":"root","parttype":"0fc63daf-8483-4772-8e79-3d69d8477de4"},
  {"name":"vdb2","partn":2,"size":6291456,"fstype":null,"label":null,"parttype":"0fc63daf-8483-4772-8e79-3d69d8477de4"}]}
]}`

func TestADiskIsBackedUpFromTheStickWithTheBlocksPartcloneFindsInUse(t *testing.T) {
	root := computer(t)
	img := oldDisk(t, root)
	const loc = "rest:https://tower:8000/images"
	r := &fakeRunner{do: map[string]func([]string){
		"partclone.extfs -D -s ": func(args []string) {
			out := args[slices.Index(args, "-O")+1]
			domain := "# Domain logfile created by partclone\n0x00000000 +\n0x00000000 0x00010000 +\n0x00010000 0x00030000 ?\n0x00040000 0x00002000 +\n"
			if err := os.WriteFile(out, []byte(domain), 0o600); err != nil {
				t.Error(err)
			}
		},
	}}
	cat := &fakeCatalog{images: map[string][]rescue.Image{loc: windowsImages()}}
	s := newService(t, root, r, cat, nil, fakeProbe{loc: "pw"})
	r.replies["lsblk"] = oldLsblk
	if _, err := s.Find(context.Background(), "rest", map[string]string{"url": loc, "password": "pw"}); err != nil {
		t.Fatal(err)
	}

	if _, err := s.StartBackup(context.Background(), rescue.BackupAsk{Image: "img-new", Disk: "0408"}); !errors.Is(err, rescue.ErrBackupBusy) {
		t.Errorf("backing up the stick itself: %v", err)
	}
	j, err := s.StartBackup(context.Background(), rescue.BackupAsk{Image: "img-new", Disk: "virtio-OLD1"})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for j.Phase == "backup" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		j, _ = s.Job(j.ID)
	}
	if j.Phase != "done" {
		t.Fatalf("job %+v", j)
	}

	const mib = 1 << 20
	want := []diskimage.Range{{Off: 1 * mib, Len: 0x10000}, {Off: 1*mib + 0x40000, Len: 0x2000}, {Off: 9 * mib, Len: 6 * mib}}
	if !slices.Equal(cat.backedUp, want) {
		t.Errorf("used ranges %v, want %v", cat.backedUp, want)
	}
	var stored []byte
	for _, rg := range want {
		stored = append(stored, img[rg.Off:rg.Off+rg.Len]...)
	}
	if !bytes.Equal(cat.backedUpBytes, stored) {
		t.Error("the backup read other bytes than the disk holds")
	}
	if cat.backupSet != "rescue-OLD1" || cat.backupRepo.Location != loc || cat.backupRepo.Mode.Host != "bv-1a2b3c4d5e6f" {
		t.Errorf("backed up into %q of %+v", cat.backupSet, cat.backupRepo)
	}
	if l := cat.backedUpLayout; l.Identity.Serial != "OLD1" || len(l.Partitions) != 2 {
		t.Errorf("layout %+v", l)
	}
	if !r.ranLike("partclone.extfs -D -s "+filepath.Join(string(root), "dev", "vdb1")) || r.ranWith("partclone.extfs -D -s "+filepath.Join(string(root), "dev", "vdb2")) {
		t.Errorf("ran:\n%s", strings.Join(r.ran, "\n"))
	}
}

func TestADiskSomethingHoldsIsNotBackedUp(t *testing.T) {
	root := computer(t)
	oldDisk(t, root)
	root.file(t, "proc/self/mountinfo", "22 1 0:21 / /run/live/medium ro - iso9660 /dev/sda1 ro\n30 1 8:17 / /mnt/old rw - ext4 /dev/vdb1 rw\n")
	const loc = "rest:https://tower:8000/images"
	r := &fakeRunner{}
	cat := &fakeCatalog{images: map[string][]rescue.Image{loc: windowsImages()}}
	s := newService(t, root, r, cat, nil, fakeProbe{loc: "pw"})
	r.replies["lsblk"] = oldLsblk
	if _, err := s.Find(context.Background(), "rest", map[string]string{"url": loc, "password": "pw"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartBackup(context.Background(), rescue.BackupAsk{Image: "img-new", Disk: "virtio-OLD1"}); !errors.Is(err, rescue.ErrBackupBusy) {
		t.Errorf("a mounted disk: %v", err)
	}
	if _, err := s.StartBackup(context.Background(), rescue.BackupAsk{Image: "img-gone", Disk: "virtio-OLD1"}); !errors.Is(err, rescue.ErrNoImage) {
		t.Errorf("an image nobody found: %v", err)
	}
}
