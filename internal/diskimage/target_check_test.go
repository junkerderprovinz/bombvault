package diskimage_test

import (
	"errors"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

func TestCheckTargetRefusesEveryWrongDisk(t *testing.T) {
	picked := diskimage.Identity{Serial: "S6B0", Model: "Samsung SSD 980 PRO 1TB", Size: 1 << 40}
	dev := diskimage.BlockDevice{Name: "nvme1n1", Identity: picked}
	stick := diskimage.BlockDevice{Name: "sda", Identity: diskimage.Identity{Serial: "4C53", Model: "Ultra Fit", Size: 32 << 30}}
	usage, err := diskimage.ReadUsage(string(func() fakeRoot {
		root := fakeRoot(t.TempDir())
		root.disk(t, "nvme1n1", "259:0", "100", "")
		root.disk(t, "nvme2n1", "259:1", "100", "", "nvme2n1p1")
		root.disk(t, "sda", "8:0", "100", "", "sda1")
		root.file(t, "proc/self/mountinfo",
			"22 1 0:21 / /run/live/medium ro - iso9660 /dev/sda1 ro\n"+
				"23 1 0:22 / /mnt rw - ext4 /dev/nvme2n1p1 rw\n")
		return root
	}()))
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name  string
		dev   diskimage.BlockDevice
		want  diskimage.Identity
		typed string
		need  int64
		err   error
	}{
		{"the picked disk with its name typed", dev, picked, "samsung ssd  980 PRO 1TB ", 1 << 39, nil},
		{"another serial", diskimage.BlockDevice{Name: "nvme1n1", Identity: diskimage.Identity{Serial: "X", Model: picked.Model, Size: picked.Size}}, picked, picked.Model, 1, diskimage.ErrTargetChanged},
		{"another size", diskimage.BlockDevice{Name: "nvme1n1", Identity: diskimage.Identity{Serial: "S6B0", Model: picked.Model, Size: 1 << 30}}, picked, picked.Model, 1, diskimage.ErrTargetChanged},
		{"another model", diskimage.BlockDevice{Name: "nvme1n1", Identity: diskimage.Identity{Serial: "S6B0", Model: "Other", Size: picked.Size}}, picked, picked.Model, 1, diskimage.ErrTargetChanged},
		{"a wrong name typed", dev, picked, "Samsung", 1, diskimage.ErrTargetName},
		{"nothing typed", dev, picked, "", 1, diskimage.ErrTargetName},
		{"the stick itself", stick, stick.Identity, "Ultra Fit", 1, diskimage.ErrTargetBoot},
		{"a mounted disk", diskimage.BlockDevice{Name: "nvme2n1", Identity: picked}, picked, picked.Model, 1, diskimage.ErrTargetBusy},
		{"too small", dev, picked, picked.Model, 2 << 40, diskimage.ErrTargetSmall},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := diskimage.CheckTarget(tc.dev, tc.want, tc.typed, usage, tc.need)
			if !errors.Is(err, tc.err) || (tc.err == nil) != (err == nil) {
				t.Errorf("got %v, want %v", err, tc.err)
			}
		})
	}
}
