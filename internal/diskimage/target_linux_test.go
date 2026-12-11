package diskimage_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

func TestDeviceTargetWritesThePickedDiskOnly(t *testing.T) {
	root := fakeRoot(t.TempDir())
	root.disk(t, "vdb", "253:16", "2048", "")
	root.file(t, "sys/block/vdb/serial", "target\n")
	root.file(t, "dev/vdb", "")
	want := diskimage.Identity{Serial: "target", Bus: "virtio", Size: 2048 * 512, Sector: 512, PhysSector: 4096}

	if _, err := diskimage.OpenDeviceTarget(string(root), "vdb", want, "sda", 1); !errors.Is(err, diskimage.ErrTargetName) {
		t.Fatalf("a wrong name opened the disk: %v", err)
	}
	tgt, err := diskimage.OpenDeviceTarget(string(root), "vdb", want, "vdb", 4096)
	if err != nil {
		t.Fatal(err)
	}
	if tgt.Identity() != want {
		t.Errorf("identity %+v", tgt.Identity())
	}
	if _, err := tgt.WriteAt([]byte("EFI PART"), 512); err != nil {
		t.Fatal(err)
	}
	back := make([]byte, 8)
	if _, err := tgt.ReadAt(back, 512); err != nil || string(back) != "EFI PART" {
		t.Errorf("read back %q, %v", back, err)
	}
	if err := tgt.Sync(); err != nil {
		t.Fatalf("sync on a file: %v", err)
	}
	if err := tgt.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(string(root), "dev", "vdb"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got[512:520], []byte("EFI PART")) {
		t.Errorf("disk holds %q", got)
	}
}

func TestSharedDeviceTargetOpensADiskWhileOneOfItsPartitionsIsMounted(t *testing.T) {
	root := fakeRoot(t.TempDir())
	root.disk(t, "vdb", "253:16", "2048", "", "vdb1")
	root.disk(t, "sda", "8:0", "2048", "", "sda1")
	root.file(t, "sys/block/vdb/serial", "target\n")
	root.file(t, "dev/vdb", "")
	root.file(t, "dev/sda", "")
	root.file(t, "proc/self/mountinfo",
		"22 1 0:21 / /run/live/medium ro - iso9660 /dev/sda1 ro\n"+
			"23 1 0:22 / /home rw - ext4 /dev/vdb1 rw\n")
	want := diskimage.Identity{Serial: "target", Bus: "virtio", Size: 2048 * 512, Sector: 512, PhysSector: 4096}

	if _, err := diskimage.OpenDeviceTarget(string(root), "vdb", want, "vdb", 1); !errors.Is(err, diskimage.ErrTargetBusy) {
		t.Fatalf("the whole-disk open let a mounted disk through: %v", err)
	}
	if _, err := diskimage.OpenSharedDeviceTarget(string(root), "vdb", want, "sda"); !errors.Is(err, diskimage.ErrTargetName) {
		t.Fatalf("a wrong name opened the disk: %v", err)
	}
	boot := diskimage.Identity{Bus: "", Size: 2048 * 512, Sector: 512, PhysSector: 4096}
	if _, err := diskimage.OpenSharedDeviceTarget(string(root), "sda", boot, "sda"); !errors.Is(err, diskimage.ErrTargetBoot) {
		t.Fatalf("the disk the computer runs from opened: %v", err)
	}
	tgt, err := diskimage.OpenSharedDeviceTarget(string(root), "vdb", want, "vdb")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tgt.Close() }()
	if tgt.Name() != filepath.Join(string(root), "dev", "vdb") {
		t.Errorf("name %s", tgt.Name())
	}
}
