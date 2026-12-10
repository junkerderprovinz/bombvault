package rescuemedia

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"golang.org/x/sys/unix"
)

// ErrNeedsRoot is a write the app cannot do as the person signed in: the
// stick's device belongs to root.
var ErrNeedsRoot = errors.New("writing a stick needs the BombVault helper, which runs as root")

// Sticks lists the USB sticks of the system under root, leaving out the disk
// the system runs from.
func Sticks(root string) func(context.Context) ([]Stick, error) {
	return func(context.Context) ([]Stick, error) {
		devs, err := diskimage.ListBlockDevices(root)
		if err != nil {
			return nil, err
		}
		usage, err := diskimage.ReadUsage(root)
		if err != nil {
			return nil, err
		}
		var out []Stick
		for _, d := range devs {
			if d.Identity.Bus != "usb" || d.Name == usage.BootDisk {
				continue
			}
			s := Stick{ID: d.Name, Model: diskimage.DiskName(d), Bytes: d.Identity.Size, Where: "/dev/" + d.Name}
			if d.Identity.Serial != "" {
				s.ID = d.Identity.Serial
			}
			if f, err := os.Open(filepath.Join(root, "dev", d.Name)); err == nil { //nolint:gosec // G304: a USB stick of this computer
				s.Version = VersionOn(f)
				_ = f.Close()
			}
			out = append(out, s)
		}
		return out, nil
	}
}

// WriteAsRoot puts iso onto s when the app runs as root, as on the rescue
// stick itself.
func WriteAsRoot(ctx context.Context, iso string, s Stick, report func(string, float64)) error {
	if os.Geteuid() != 0 {
		return ErrNeedsRoot
	}
	f, err := os.OpenFile(s.Where, os.O_RDWR|unix.O_EXCL|unix.O_CLOEXEC, 0) //nolint:gosec // G304: the stick the person picked
	if errors.Is(err, unix.EBUSY) {
		return errors.New("the stick is mounted, so unmount it first")
	}
	if err != nil {
		return err
	}
	if err := Copy(ctx, iso, f, report); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
