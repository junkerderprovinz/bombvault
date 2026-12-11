package diskimage

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// BlockDevice is a whole disk as Linux lists it under /sys/block.
type BlockDevice struct {
	Name       string   `json:"name"`
	Path       string   `json:"path"`
	Identity   Identity `json:"identity"`
	Removable  bool     `json:"removable"`
	Partitions []string `json:"partitions"`
}

// DiskName is what a person types to confirm a write to dev: its model, the
// name its label and the firmware show, or the device name when it has none.
func DiskName(dev BlockDevice) string {
	if dev.Identity.Model != "" {
		return dev.Identity.Model
	}
	return dev.Name
}

// notDisks are the prefixes of block devices that are no disk a restore
// could go to: loop files, RAM disks, optical drives, device mapper and md.
var notDisks = []string{"loop", "ram", "zram", "sr", "dm-", "md", "nbd", "fd"}

// ListBlockDevices lists the whole disks of the system whose /sys, /run and
// /proc lie under root, sorted by name.
func ListBlockDevices(root string) ([]BlockDevice, error) {
	entries, err := os.ReadDir(filepath.Join(root, "sys", "block"))
	if err != nil {
		return nil, err
	}
	var devs []BlockDevice
	for _, e := range entries {
		name := e.Name()
		if slices.ContainsFunc(notDisks, func(p string) bool { return strings.HasPrefix(name, p) }) {
			continue
		}
		dev, err := ReadBlockDevice(root, name)
		if err != nil {
			return nil, err
		}
		devs = append(devs, dev)
	}
	slices.SortFunc(devs, func(a, b BlockDevice) int { return strings.Compare(a.Name, b.Name) })
	return devs, nil
}

// ReadBlockDevice reads the disk name names. udev's database is asked first,
// since the kernel keeps no serial in sysfs for SATA and USB disks.
func ReadBlockDevice(root, name string) (BlockDevice, error) {
	sys := filepath.Join(root, "sys", "block", name)
	sectors, err := readInt(filepath.Join(sys, "size"))
	if err != nil {
		return BlockDevice{}, fmt.Errorf("disk %s: %w", name, err)
	}
	dev := BlockDevice{Name: name, Path: "/dev/" + name}
	dev.Identity.Size = sectors * 512
	if n, err := readInt(filepath.Join(sys, "queue", "logical_block_size")); err == nil {
		dev.Identity.Sector = int(n)
	}
	if n, err := readInt(filepath.Join(sys, "queue", "physical_block_size")); err == nil {
		dev.Identity.PhysSector = int(n)
	}
	if n, err := readInt(filepath.Join(sys, "removable")); err == nil {
		dev.Removable = n == 1
	}
	udev := map[string]string{}
	if nums, err := readText(filepath.Join(sys, "dev")); err == nil {
		udev = readUdev(filepath.Join(root, "run", "udev", "data", "b"+nums))
	}
	dev.Identity.Serial = cmp.Or(udev["ID_SERIAL_SHORT"], text(filepath.Join(sys, "serial")), text(filepath.Join(sys, "device", "serial")))
	dev.Identity.Model = strings.ReplaceAll(cmp.Or(udev["ID_MODEL"], text(filepath.Join(sys, "device", "model"))), "_", " ")
	dev.Identity.GUID = udev["ID_PART_TABLE_UUID"]
	dev.Identity.Bus = busOf(name, udev["ID_BUS"])
	parts, err := os.ReadDir(sys)
	if err != nil {
		return BlockDevice{}, err
	}
	for _, p := range parts {
		if _, err := os.Stat(filepath.Join(sys, p.Name(), "partition")); err == nil {
			dev.Partitions = append(dev.Partitions, p.Name())
		}
	}
	return dev, nil
}

// busOf names how a disk is attached the way Identity keeps it.
func busOf(name, udevBus string) string {
	switch {
	case strings.HasPrefix(name, "nvme"):
		return "nvme"
	case strings.HasPrefix(name, "vd"):
		return "virtio"
	case udevBus == "ata":
		return "sata"
	}
	return udevBus
}

// readUdev reads the E: properties of a udev database file. A missing file
// leaves the map empty.
func readUdev(p string) map[string]string {
	props := map[string]string{}
	f, err := os.Open(p) //nolint:gosec // G304: udev's database
	if err != nil {
		return props
	}
	defer f.Close() //nolint:errcheck // read only
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if k, v, ok := strings.Cut(strings.TrimPrefix(sc.Text(), "E:"), "="); ok && strings.HasPrefix(sc.Text(), "E:") {
			props[k] = v
		}
	}
	return props
}

// Usage is what of the system's disks is in use right now.
type Usage struct {
	// BootDisk is the disk the running system started from, the rescue
	// stick, "" when the medium is no disk.
	BootDisk string
	busy     map[string]string
}

// Busy names why nothing may be written to disk, "" when nothing holds it.
func (u Usage) Busy(disk string) string {
	if disk == u.BootDisk {
		return "the computer runs from this disk"
	}
	return u.busy[disk]
}

// ReadUsage finds the disks under root that something holds: a mounted
// partition, active swap, a device mapper or md device on top, and the disk
// the live system started from.
func ReadUsage(root string) (Usage, error) {
	devs, err := ListBlockDevices(root)
	if err != nil {
		return Usage{}, err
	}
	diskOf := map[string]string{}
	u := Usage{busy: map[string]string{}}
	for _, d := range devs {
		diskOf[d.Name] = d.Name
		for _, p := range d.Partitions {
			diskOf[p] = d.Name
			if held, _ := os.ReadDir(filepath.Join(root, "sys", "block", d.Name, p, "holders")); len(held) > 0 {
				u.busy[d.Name] = "a volume on " + p + " is in use"
			}
		}
		if held, _ := os.ReadDir(filepath.Join(root, "sys", "block", d.Name, "holders")); len(held) > 0 {
			u.busy[d.Name] = "a volume on it is in use"
		}
	}
	mounts, err := os.ReadFile(filepath.Join(root, "proc", "self", "mountinfo")) //nolint:gosec // G304: the kernel's mount table
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Usage{}, err
	}
	for line := range strings.Lines(string(mounts)) {
		fields := strings.Fields(line)
		sep := slices.Index(fields, "-")
		if sep < 0 || sep+2 >= len(fields) || len(fields) < 5 {
			continue
		}
		disk, ok := diskOf[strings.TrimPrefix(fields[sep+2], "/dev/")]
		if !ok {
			continue
		}
		if fields[4] == "/run/live/medium" {
			u.BootDisk = disk
		}
		u.busy[disk] = "it is mounted at " + fields[4]
	}
	swaps, err := os.ReadFile(filepath.Join(root, "proc", "swaps")) //nolint:gosec // G304: the kernel's swap table
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Usage{}, err
	}
	for line := range strings.Lines(string(swaps)) {
		if fields := strings.Fields(line); len(fields) > 0 {
			if disk, ok := diskOf[strings.TrimPrefix(fields[0], "/dev/")]; ok {
				u.busy[disk] = "it holds active swap"
			}
		}
	}
	return u, nil
}

func readText(p string) (string, error) {
	b, err := os.ReadFile(p) //nolint:gosec // G304: sysfs
	return strings.TrimSpace(string(b)), err
}

func text(p string) string {
	s, _ := readText(p)
	return s
}

func readInt(p string) (int64, error) {
	s, err := readText(p)
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(s, 10, 64)
}
