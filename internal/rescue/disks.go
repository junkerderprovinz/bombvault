package rescue

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// Partition type GUIDs whose role the screens show.
var partTypes = map[string]string{
	"c12a7328-f81f-11d2-ba4b-00a0c93ec93b": "esp",
	"e3c9e316-0b5c-4db8-817d-f92df00215ae": "msr",
	"de94bba4-06d1-4d40-a16a-bfd50179d6ac": "recovery",
	"0657fd6d-a4ab-43c4-84e5-0933c84b4f4f": "swap",
	"21686148-6449-6e6f-744e-656564454649": "linux-boot",
	"bc13c2ff-59e6-4262-a352-b275fd6f7172": "linux-boot",
	"4f68bce3-e8cd-4db1-96e7-fbcaf984b709": "linux-root",
}

type lsblkDev struct {
	Name     string     `json:"name"`
	PartN    int        `json:"partn"`
	Size     int64      `json:"size"`
	FSType   string     `json:"fstype"`
	Label    string     `json:"label"`
	PartType string     `json:"parttype"`
	Children []lsblkDev `json:"children"`
}

// lsblk lists the disks with their partitions.
func lsblk(ctx context.Context, r Runner) ([]lsblkDev, error) {
	out, err := r.Run(ctx, "lsblk", "--json", "--bytes", "--output", "NAME,PARTN,SIZE,FSTYPE,LABEL,PARTTYPE")
	if err != nil {
		return nil, err
	}
	var tree struct {
		Devices []lsblkDev `json:"blockdevices"`
	}
	if err := json.Unmarshal([]byte(out), &tree); err != nil {
		return nil, fmt.Errorf("lsblk: %w", err)
	}
	return tree.Devices, nil
}

// readPartitions asks lsblk for the partitions of every disk, by disk name.
func readPartitions(ctx context.Context, r Runner) (map[string][]PartitionView, error) {
	devs, err := lsblk(ctx, r)
	if err != nil {
		return nil, err
	}
	parts := map[string][]PartitionView{}
	for _, d := range devs {
		parts[d.Name] = []PartitionView{}
		for _, c := range d.Children {
			if c.PartN == 0 {
				continue
			}
			fs := strings.ToLower(c.FSType)
			role, ok := partTypes[strings.ToLower(c.PartType)]
			switch {
			case ok:
			case fs == "ntfs" || fs == "bitlocker":
				role = "data"
			case fs == "ext4" || fs == "xfs" || fs == "btrfs":
				role = "linux-root"
			default:
				role = "data"
			}
			parts[d.Name] = append(parts[d.Name], PartitionView{
				ID: partID(c.PartN), Role: role, FS: fsLabel(fs), Label: c.Label, Bytes: c.Size,
				BitLocker: fs == "bitlocker", LVM: fs == "lvm2_member",
			})
		}
	}
	return parts, nil
}

// liveDisk is a disk of the computer the stick started, with the device it
// is reached at.
type liveDisk struct {
	view DiskView
	dev  diskimage.BlockDevice
}

// liveDisks lists the disks of the computer the stick started. The stick's
// own disk is marked as the system one, which takes no restore.
func (s *Service) liveDisks(ctx context.Context) ([]liveDisk, error) {
	devs, err := diskimage.ListBlockDevices(s.Root)
	if err != nil {
		return nil, err
	}
	usage, err := diskimage.ReadUsage(s.Root)
	if err != nil {
		return nil, err
	}
	parts, err := readPartitions(ctx, s.Run)
	if err != nil {
		return nil, err
	}
	out := make([]liveDisk, 0, len(devs))
	for _, d := range devs {
		v := DiskView{
			ID: diskID(d.Identity, d.Name), Model: diskimage.DiskName(d), Serial: d.Identity.Serial,
			Bytes: d.Identity.Size, Bus: busLabel(d.Identity.Bus), System: d.Name == usage.BootDisk,
			Removable: d.Removable, Partitions: parts[d.Name],
		}
		if v.Partitions == nil {
			v.Partitions = []PartitionView{}
		}
		for _, p := range v.Partitions {
			switch {
			case p.Role == "msr" || p.FS == "NTFS":
				v.OS = "windows"
			case p.Role == "linux-root" && v.OS == "":
				v.OS = "linux"
			}
		}
		out = append(out, liveDisk{view: v, dev: d})
	}
	return out, nil
}
