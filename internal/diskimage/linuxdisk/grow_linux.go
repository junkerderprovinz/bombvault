package linuxdisk

import (
	"context"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

var growDevice = diskimage.GrowDeviceFileSystem

// GrowPartition makes the file system of partition p of the whole disk disk
// fill the partition, once the kernel has read the new table. A restore
// target on a Linux disk grows what a restore made bigger with it.
func GrowPartition(ctx context.Context, disk string, p diskimage.Partition) error {
	return growDevice(ctx, PartPath(disk, p.Index), p.FS)
}
