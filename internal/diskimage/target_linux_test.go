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
