package diskimage_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// fakeRoot lays out the files of a fake /sys, /run/udev and /proc under a
// temporary folder.
type fakeRoot string

func (r fakeRoot) file(t *testing.T, rel, body string) {
	t.Helper()
	p := filepath.Join(string(r), filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil { //nolint:gosec // G301: test folder
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil { //nolint:gosec // G306: test file
		t.Fatal(err)
	}
}

// disk adds a whole disk with its partitions to the fake sysfs.
func (r fakeRoot) disk(t *testing.T, name, dev string, sectors string, udev string, parts ...string) {
	t.Helper()
	base := "sys/block/" + name + "/"
	r.file(t, base+"dev", dev+"\n")
	r.file(t, base+"size", sectors+"\n")
	r.file(t, base+"removable", "0\n")
	r.file(t, base+"queue/logical_block_size", "512\n")
	r.file(t, base+"queue/physical_block_size", "4096\n")
	for _, p := range parts {
		r.file(t, base+p+"/partition", "1\n")
	}
	if udev != "" {
		r.file(t, "run/udev/data/b"+dev, udev)
	}
}

func TestListBlockDevicesReadsIdentityFromUdev(t *testing.T) {
	root := fakeRoot(t.TempDir())
	root.disk(t, "nvme0n1", "259:0", "1953525168",
		"E:ID_SERIAL_SHORT=S6B0NL0T123456\nE:ID_MODEL=Samsung SSD 980 PRO 1TB\nE:ID_PART_TABLE_UUID=4f1e2c3a-0000-4000-8000-00000000abcd\nE:ID_PART_TABLE_TYPE=gpt\n",
		"nvme0n1p1", "nvme0n1p2")
	root.disk(t, "sda", "8:0", "62521344", "E:ID_SERIAL_SHORT=4C530001\nE:ID_MODEL=Ultra_Fit\nE:ID_BUS=usb\n", "sda1")
	root.file(t, "sys/block/sda/removable", "1\n")
	root.disk(t, "loop0", "7:0", "1000", "")
	root.disk(t, "sr0", "11:0", "1000", "")
	root.disk(t, "zram0", "252:0", "1000", "")
	root.disk(t, "dm-0", "254:0", "1000", "")

	devs, err := diskimage.ListBlockDevices(string(root))
	if err != nil {
		t.Fatal(err)
	}
	if len(devs) != 2 {
		t.Fatalf("listed %d disks, want nvme0n1 and sda: %+v", len(devs), devs)
	}
	nvme, usb := devs[0], devs[1]
	if nvme.Name != "nvme0n1" || nvme.Path != "/dev/nvme0n1" {
		t.Errorf("first disk is %s at %s", nvme.Name, nvme.Path)
	}
	want := diskimage.Identity{
		Serial: "S6B0NL0T123456", Model: "Samsung SSD 980 PRO 1TB", Bus: "nvme",
		GUID: "4f1e2c3a-0000-4000-8000-00000000abcd", Size: 1953525168 * 512, Sector: 512, PhysSector: 4096,
	}
	if nvme.Identity != want {
		t.Errorf("identity\n got %+v\nwant %+v", nvme.Identity, want)
	}
	if len(nvme.Partitions) != 2 || nvme.Partitions[0] != "nvme0n1p1" {
		t.Errorf("partitions %v", nvme.Partitions)
	}
	if !usb.Removable || usb.Identity.Bus != "usb" || usb.Identity.Model != "Ultra Fit" {
		t.Errorf("usb stick read as %+v", usb)
	}
}

func TestBlockDeviceFallsBackToSysfsWithoutUdev(t *testing.T) {
	root := fakeRoot(t.TempDir())
	root.disk(t, "vda", "253:0", "41943040", "")
	root.file(t, "sys/block/vda/serial", "rescue-target\n")
	root.disk(t, "sdb", "8:16", "41943040", "")
	root.file(t, "sys/block/sdb/device/model", "QEMU HARDDISK   \n")

	devs, err := diskimage.ListBlockDevices(string(root))
	if err != nil {
		t.Fatal(err)
	}
	if len(devs) != 2 {
		t.Fatalf("listed %+v", devs)
	}
	if devs[0].Name != "sdb" || devs[0].Identity.Model != "QEMU HARDDISK" {
		t.Errorf("sdb read as %+v", devs[0])
	}
	if devs[1].Identity.Serial != "rescue-target" || devs[1].Identity.Bus != "virtio" {
		t.Errorf("vda read as %+v", devs[1])
	}
}

func TestDiskNameIsTheModelOrTheDevice(t *testing.T) {
	if got := diskimage.DiskName(diskimage.BlockDevice{Name: "sda", Identity: diskimage.Identity{Model: "WD Blue SN570"}}); got != "WD Blue SN570" {
		t.Errorf("named %q", got)
	}
	if got := diskimage.DiskName(diskimage.BlockDevice{Name: "vda"}); got != "vda" {
		t.Errorf("named %q", got)
	}
}

func TestUsageFindsMountsHoldersSwapAndTheLiveMedium(t *testing.T) {
	root := fakeRoot(t.TempDir())
	root.disk(t, "nvme0n1", "259:0", "100", "", "nvme0n1p1", "nvme0n1p2")
	root.disk(t, "sda", "8:0", "100", "", "sda1")
	root.disk(t, "sdb", "8:16", "100", "", "sdb1", "sdb2")
	root.disk(t, "sdc", "8:32", "100", "")
	root.disk(t, "sdd", "8:48", "100", "", "sdd1")
	root.file(t, "sys/block/sdb/sdb2/holders/dm-0", "")
	root.file(t, "proc/self/mountinfo",
		"22 1 0:21 / /run/live/medium ro,noatime - iso9660 /dev/sda1 ro\n"+
			"30 22 259:1 / /mnt/old rw - ext4 /dev/nvme0n1p1 rw\n")
	root.file(t, "proc/swaps", "Filename\tType\tSize\tUsed\tPriority\n/dev/sdd1 partition 1024 0 -2\n")

	u, err := diskimage.ReadUsage(string(root))
	if err != nil {
		t.Fatal(err)
	}
	if u.BootDisk != "sda" {
		t.Errorf("boot disk %q, want sda", u.BootDisk)
	}
	for _, tc := range []struct {
		disk string
		busy bool
	}{{"nvme0n1", true}, {"sda", true}, {"sdb", true}, {"sdc", false}, {"sdd", true}} {
		if got := u.Busy(tc.disk) != ""; got != tc.busy {
			t.Errorf("%s busy = %v, want %v", tc.disk, got, tc.busy)
		}
	}
}
