package rescue

import "github.com/junkerderprovinz/bombvault/internal/diskimage"

func openDevice(root, name string, want diskimage.Identity, typed string, need int64) (diskimage.Target, error) {
	return diskimage.OpenDeviceTarget(root, name, want, typed, need)
}
