package linuxdisk

import (
	"context"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

func TestGrowPartitionGrowsTheFileSystemOnThePartitionsDevice(t *testing.T) {
	var got []string
	growDevice = func(_ context.Context, dev, fs string) error {
		got = append(got, dev+" "+fs)
		return nil
	}
	t.Cleanup(func() { growDevice = diskimage.GrowDeviceFileSystem })
	for _, disk := range []string{"/dev/sdb", "/dev/nvme0n1"} {
		if err := GrowPartition(context.Background(), disk, diskimage.Partition{Index: 2, FS: "ext4"}); err != nil {
			t.Fatal(err)
		}
	}
	if len(got) != 2 || got[0] != "/dev/sdb2 ext4" || got[1] != "/dev/nvme0n1p2 ext4" {
		t.Fatalf("grew %q", got)
	}
}
