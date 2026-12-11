package linuxdisk

import (
	"slices"
	"testing"
)

func TestMountsOfFindsEveryPlaceADeviceIsMounted(t *testing.T) {
	info := []byte(`22 1 252:1 / / rw,relatime shared:1 - ext4 /dev/vda1 rw
95 22 8:17 / /media/alice/My\040Data rw,nosuid shared:50 - ext4 /dev/sdb1 rw
96 22 8:17 /photos /srv/photos ro,relatime shared:50 - ext4 /dev/sdb1 rw
97 95 8:18 / /media/alice/My\040Data/inner rw - vfat /dev/sdb2 rw
`)
	got := mountsOf(info, 8, 17)
	want := []mountPoint{
		{target: "/media/alice/My Data", root: "/", opts: "rw,nosuid"},
		{target: "/srv/photos", root: "/photos", opts: "ro,relatime"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("mounts = %+v", got)
	}
	if got := mountsOf(info, 8, 33); len(got) != 0 {
		t.Fatalf("an unmounted device has %+v", got)
	}
}
