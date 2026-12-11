package diskimage

import (
	"errors"
	"fmt"
	"strings"
)

// The refusals of a write to a disk.
var (
	ErrTargetChanged = errors.New("this is not the disk the plan was made for")
	ErrTargetName    = errors.New("the name typed is not the name of the disk")
	ErrTargetBoot    = errors.New("the computer runs from this disk")
	ErrTargetBusy    = errors.New("the disk is in use")
	ErrTargetSmall   = errors.New("the disk is too small")
)

// CheckTarget says whether a restore may write need bytes onto dev: it has to
// be the disk want names, by serial, model and size, the person typed its
// name, and nothing runs from it or holds it.
func CheckTarget(dev BlockDevice, want Identity, typed string, usage Usage, need int64) error {
	id := dev.Identity
	if id.Serial != want.Serial || id.Model != want.Model || id.Size != want.Size {
		return fmt.Errorf("%w: %s is %s %s with %d bytes now", ErrTargetChanged, dev.Name, id.Model, id.Serial, id.Size)
	}
	if !strings.EqualFold(strings.Join(strings.Fields(typed), " "), strings.Join(strings.Fields(DiskName(dev)), " ")) {
		return ErrTargetName
	}
	if dev.Name == usage.BootDisk {
		return ErrTargetBoot
	}
	if why := usage.Busy(dev.Name); why != "" {
		return fmt.Errorf("%w: %s", ErrTargetBusy, why)
	}
	if need > id.Size {
		return fmt.Errorf("%w: it holds %d bytes and the image needs %d", ErrTargetSmall, id.Size, need)
	}
	return nil
}
