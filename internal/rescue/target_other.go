//go:build !linux

package rescue

import (
	"errors"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

func openDevice(string, string, diskimage.Identity, string, int64) (diskimage.Target, error) {
	return nil, errors.New("the rescue writes disks on Linux only")
}
