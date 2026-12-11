package linuxdisk

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

var (
	_ diskimage.FileSystemGrower = DeviceTarget{}
	_ diskimage.PartitionLocker  = DeviceTarget{}
)

func TestAPartitionTargetGrowsTheFileSystemOnThePartitionOfItsDisk(t *testing.T) {
	root := t.TempDir()
	for rel, body := range map[string]string{
		"sys/block/vdb/dev":                       "253:16\n",
		"sys/block/vdb/size":                      "2048\n",
		"sys/block/vdb/removable":                 "0\n",
		"sys/block/vdb/queue/logical_block_size":  "512\n",
		"sys/block/vdb/queue/physical_block_size": "512\n",
		"sys/block/vdb/vdb1/partition":            "1\n",
		"dev/vdb":                                 "",
	} {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dev, err := diskimage.ReadBlockDevice(root, "vdb")
	if err != nil {
		t.Fatal(err)
	}
	tgt, err := OpenPartitionTarget(root, "vdb", dev.Identity, "vdb")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tgt.Close() }()

	var grew string
	growDevice = func(_ context.Context, dev, fs string) error {
		grew = dev + " " + fs
		return nil
	}
	t.Cleanup(func() { growDevice = diskimage.GrowDeviceFileSystem })
	if err := tgt.GrowFileSystem(context.Background(), diskimage.Partition{Index: 1, FS: "ext4"}); err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, "dev", "vdb1") + " ext4"; grew != want {
		t.Fatalf("grew %q, want %q", grew, want)
	}
}
