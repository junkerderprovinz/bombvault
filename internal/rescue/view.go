package rescue

import (
	"strconv"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// DiskView is a disk as the screens show it, in the shape of the interface's
// Disk.
type DiskView struct {
	ID         string          `json:"id"`
	Model      string          `json:"model"`
	Serial     string          `json:"serial"`
	Bytes      int64           `json:"bytes"`
	Bus        string          `json:"bus"`
	System     bool            `json:"system,omitempty"`
	Removable  bool            `json:"removable,omitempty"`
	OS         string          `json:"os,omitempty"`
	Partitions []PartitionView `json:"partitions"`
}

// PartitionView is one partition of a DiskView.
type PartitionView struct {
	ID        string `json:"id"`
	Role      string `json:"role"`
	FS        string `json:"fs"`
	Mount     string `json:"mount,omitempty"`
	Label     string `json:"label,omitempty"`
	Bytes     int64  `json:"bytes"`
	UsedBytes int64  `json:"usedBytes,omitempty"`
	BitLocker bool   `json:"bitlocker,omitempty"`
	LVM       bool   `json:"lvm,omitempty"`
}

// diskID names a disk the same way on every screen and across restarts of
// the stick: by its bus and serial, or by its device when it has no serial.
func diskID(id diskimage.Identity, dev string) string {
	switch {
	case id.Serial == "":
		return dev
	case id.Bus == "":
		return id.Serial
	}
	return id.Bus + "-" + id.Serial
}

// busLabel is the bus as the screens name it.
func busLabel(bus string) string {
	switch bus {
	case "nvme":
		return "NVMe"
	case "usb":
		return "USB"
	case "sata", "ata":
		return "SATA"
	}
	return strings.ToUpper(bus)
}

// uiRole maps a partition's role in the image to the role the screens colour
// it by.
func uiRole(p diskimage.Partition) string {
	switch p.Role {
	case diskimage.RoleSystem:
		if p.FS == "ntfs" {
			return "windows"
		}
		return "linux-root"
	case diskimage.RoleBIOSBoot:
		return "linux-boot"
	case diskimage.RoleESP, diskimage.RoleMSR, diskimage.RoleRecovery, diskimage.RoleSwap:
		return p.Role
	}
	return "data"
}

// fsLabel is a file system as the screens name it.
func fsLabel(fs string) string {
	switch fs {
	case "vfat":
		return "FAT32"
	case "ntfs":
		return "NTFS"
	case "":
		return ""
	}
	return fs
}

// layoutView shows the disk of an image.
func layoutView(l diskimage.Layout) DiskView {
	v := DiskView{
		ID: diskID(l.Identity, l.Identity.GUID), Model: l.Identity.Model, Serial: l.Identity.Serial,
		Bytes: l.Identity.Size, Bus: busLabel(l.Identity.Bus), Partitions: []PartitionView{},
	}
	for _, p := range l.Partitions {
		pv := PartitionView{
			ID: partID(p.Index), Role: uiRole(p), FS: fsLabel(p.FS), Label: p.Label,
			Bytes: p.Size, BitLocker: p.BitLocker, LVM: p.FS == "lvm",
		}
		switch pv.Role {
		case "windows":
			v.OS = "windows"
		case "linux-root":
			if v.OS == "" {
				v.OS = "linux"
			}
		}
		v.Partitions = append(v.Partitions, pv)
	}
	return v
}

func partID(index int) string { return "p" + strconv.Itoa(index) }
