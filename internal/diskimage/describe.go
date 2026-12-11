package diskimage

import (
	"context"
	"fmt"
	"slices"
)

// Describer is a Source that reads a disk's layout without freezing it, for
// the page that lists the disks of the computer.
type Describer interface {
	Describe(ctx context.Context, id Identity) (Layout, error)
}

// TargetOpener is a Source that can also open one of its disks for a restore.
// It refuses the disk the running system starts from.
type TargetOpener interface {
	OpenTarget(ctx context.Context, id Identity) (Target, error)
}

// Keys of Layout.System a source fills in when it knows them.
const (
	// SystemRunning is "true" on the disk the running system starts from.
	SystemRunning = "running"
	// SystemOS is "windows" or "linux" for a disk that holds a system.
	SystemOS = "os"
	// SystemWindowsProduct and SystemWindowsRelease name a Windows, such as
	// "Windows 11 Pro" and "24H2".
	SystemWindowsProduct = "windows.product"
	SystemWindowsRelease = "windows.release"
	// SystemLinuxDistro is the PRETTY_NAME of the distribution's os-release.
	SystemLinuxDistro = "linux.distro"
)

// Describe reads the partition table of the image with id's serial and GUID.
func (s ImageSource) Describe(_ context.Context, id Identity) (Layout, error) {
	i := slices.IndexFunc(s.Images, func(img ImageFile) bool {
		return img.Identity.Serial == id.Serial && img.Identity.GUID == id.GUID
	})
	if i < 0 {
		return Layout{}, fmt.Errorf("disk %s is not attached", id.Serial)
	}
	d, err := OpenImage(s.Images[i])
	if err != nil {
		return Layout{}, err
	}
	defer d.Close() //nolint:errcheck // opened for reading only
	return d.Layout(), nil
}
