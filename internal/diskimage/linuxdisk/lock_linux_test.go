package linuxdisk

import (
	"slices"
	"testing"
)

func TestMountsOfFindsEveryPlaceADeviceIsMounted(t *testing.T) {
	info := []byte(`22 1 252:1 / / rw,relatime shared:1 - ext4 /dev/vda1 rw
95 22 8:17 / /media/alice/My\040Data rw,nosuid shared:50 - ext4 /dev/sdb1 rw
96 22 8:17 /photos /srv/photos rw shared:50 - ext4 /dev/sdb1 rw
97 95 8:18 / /media/alice/My\040Data/inner rw - vfat /dev/sdb2 rw
`)
	got := mountsOf(info, 8, 17)
	if !slices.Equal(got, []string{"/media/alice/My Data", "/srv/photos"}) {
		t.Fatalf("mounts = %q", got)
	}
	if got := mountsOf(info, 8, 33); len(got) != 0 {
		t.Fatalf("an unmounted device has %q", got)
	}
}
