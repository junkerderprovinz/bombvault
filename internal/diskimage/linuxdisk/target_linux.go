package linuxdisk

import (
	"context"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// DeviceTarget is a Linux disk a restore writes to. It grows the file systems
// a restore made bigger and takes a partition from the system before a
// restore writes into it.
type DeviceTarget struct {
	*diskimage.DeviceTarget
}

// OpenPartitionTarget opens the disk name under root for a restore into one
// of its partitions, while the system may still mount the others.
func OpenPartitionTarget(root, name string, want diskimage.Identity, typed string) (DeviceTarget, error) {
	t, err := diskimage.OpenSharedDeviceTarget(root, name, want, typed)
	return DeviceTarget{t}, err
}

func (t DeviceTarget) GrowFileSystem(ctx context.Context, p diskimage.Partition) error {
	return GrowPartition(ctx, t.Name(), p)
}

func (t DeviceTarget) LockPartition(ctx context.Context, p diskimage.Partition) (func() error, error) {
	return LockPartition(ctx, t.Name(), p)
}
