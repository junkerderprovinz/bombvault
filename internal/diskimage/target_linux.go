package diskimage

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// DeviceTarget is a whole disk a restore writes to.
type DeviceTarget struct {
	f  *os.File
	id Identity
}

var (
	_ Target      = (*DeviceTarget)(nil)
	_ io.ReaderAt = (*DeviceTarget)(nil)
)

// OpenDeviceTarget opens the disk name of the system under root for a
// restore of need bytes, once CheckTarget lets it. The kernel refuses the
// exclusive open while anything mounts or holds the disk, which also covers
// what changed since the usage was read.
func OpenDeviceTarget(root, name string, want Identity, typed string, need int64) (*DeviceTarget, error) {
	return openDevice(root, name, want, typed, need, true)
}

// OpenSharedDeviceTarget opens the disk name for a restore into one of its
// partitions while the system keeps using the others. The disk is not opened
// exclusively, so the caller takes each partition from the system before it
// writes there.
func OpenSharedDeviceTarget(root, name string, want Identity, typed string) (*DeviceTarget, error) {
	return openDevice(root, name, want, typed, 0, false)
}

func openDevice(root, name string, want Identity, typed string, need int64, exclusive bool) (*DeviceTarget, error) {
	dev, err := ReadBlockDevice(root, name)
	if err != nil {
		return nil, err
	}
	usage, err := ReadUsage(root)
	if err != nil {
		return nil, err
	}
	flags := os.O_RDWR | unix.O_CLOEXEC
	if exclusive {
		flags |= unix.O_EXCL
	} else {
		usage = Usage{BootDisk: usage.BootDisk}
	}
	if err := CheckTarget(dev, want, typed, usage, need); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(root, "dev", name), flags, 0) //nolint:gosec // G304: the disk the person picked and named
	if errors.Is(err, unix.EBUSY) {
		return nil, fmt.Errorf("%w: the system holds it", ErrTargetBusy)
	}
	if err != nil {
		return nil, err
	}
	return &DeviceTarget{f: f, id: dev.Identity}, nil
}

// Name is the path of the disk's device.
func (t *DeviceTarget) Name() string { return t.f.Name() }

func (t *DeviceTarget) WriteAt(p []byte, off int64) (int, error) { return t.f.WriteAt(p, off) }

// ReadAt reads the disk, which lets a two-way restore skip what matches.
func (t *DeviceTarget) ReadAt(p []byte, off int64) (int, error) { return t.f.ReadAt(p, off) }

func (t *DeviceTarget) Identity() Identity { return t.id }

// Sync flushes what was written to the disk and has the kernel read the new
// partition table, so boot repair finds the partitions.
func (t *DeviceTarget) Sync() error {
	if err := t.f.Sync(); err != nil {
		return err
	}
	err := unix.IoctlSetInt(int(t.f.Fd()), unix.BLKRRPART, 0) //nolint:gosec // G115: a file descriptor fits an int
	if err != nil && !errors.Is(err, unix.ENOTTY) && !errors.Is(err, unix.EINVAL) {
		return fmt.Errorf("re-read the partition table: %w", err)
	}
	return nil
}

func (t *DeviceTarget) Close() error { return t.f.Close() }
