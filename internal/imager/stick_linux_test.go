package imager

import (
	"errors"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
)

// stickStack is a machine running from vda with a USB stick sdb, a USB
// disk sdc with a mounted partition, a removable card reader mmcblk0 used
// as swap, and a loop device.
func stickStack() linuxdisk.Stack {
	return linuxdisk.Stack{Devices: []linuxdisk.Device{
		{Name: "vda", Path: "/dev/vda", Kind: linuxdisk.KindDisk, Size: 20 << 30},
		{Name: "vda1", Kind: linuxdisk.KindPart, Parents: []string{"vda"}, Mounts: []linuxdisk.Mount{{Target: "/"}}},
		{Name: "sdb", Path: "/dev/sdb", Kind: linuxdisk.KindDisk, Size: 8 << 30, Tran: "usb"},
		{Name: "sdc", Path: "/dev/sdc", Kind: linuxdisk.KindDisk, Size: 500 << 30, Tran: "usb"},
		{Name: "sdc1", Kind: linuxdisk.KindPart, Parents: []string{"sdc"}, Mounts: []linuxdisk.Mount{{Target: "/media/alice/Backup"}}},
		{Name: "mmcblk0", Path: "/dev/mmcblk0", Kind: linuxdisk.KindDisk, Size: 32 << 30, Removable: true, Swap: true},
		{Name: "loop3", Path: "/dev/loop3", Kind: linuxdisk.KindDisk, Size: 1 << 30},
		{Name: "usbroot", Path: "/dev/sdd", Kind: linuxdisk.KindDisk, Size: 64 << 30, Tran: "usb"},
		{Name: "usbroot2", Kind: linuxdisk.KindPart, Parents: []string{"usbroot"}},
		{Name: "rootvg-root", Kind: linuxdisk.KindLVM, Parents: []string{"usbroot2"}, Mounts: []linuxdisk.Mount{{Target: "/"}}},
	}}
}

func TestAStickGoesOnlyOntoAnIdleRemovableDisk(t *testing.T) {
	st := stickStack()
	if dev, err := stickTarget(st, "sdb", 1<<30, false); err != nil || dev != "/dev/sdb" {
		t.Fatalf("sdb: %q, %v", dev, err)
	}
	for _, c := range []struct {
		name  string
		size  int64
		loops bool
		says  string
	}{
		{"vda", 1 << 30, false, "isn't a removable disk"},
		{"usbroot", 1 << 30, false, "this computer runs from"},
		{"sdc", 1 << 30, false, "/media/alice/Backup"},
		{"mmcblk0", 1 << 30, false, "swap"},
		{"sdb", 9 << 30, false, "too small"},
		{"loop3", 1 << 20, false, "isn't a removable disk"},
		{"sdb1", 1 << 20, false, "isn't a disk"},
		{"../sda", 1 << 20, false, "isn't a disk"},
	} {
		_, err := stickTarget(st, c.name, c.size, c.loops)
		var e *Error
		if !errors.As(err, &e) || !strings.Contains(e.Msg, c.says) {
			t.Errorf("%s: %v, want it to say %q", c.name, err, c.says)
		}
	}
	if _, err := stickTarget(st, "loop3", 1<<20, true); err != nil {
		t.Fatalf("a loop device in the lab: %v", err)
	}
}

func TestStickProgressReadsThePhaseAndTheShareDone(t *testing.T) {
	phase, done, ok := parseProgress("verify 0.2500")
	if !ok || phase != "verify" || done != 0.25 {
		t.Fatalf("%q %v %v", phase, done, ok)
	}
	if _, _, ok := parseProgress("restic says hi"); ok {
		t.Fatal("a line without a share counts as progress")
	}
}
