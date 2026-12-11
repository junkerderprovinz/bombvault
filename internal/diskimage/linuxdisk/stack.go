package linuxdisk

import (
	"fmt"
	"slices"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// StackVersion is the version of the stack record a backup writes.
const StackVersion = 1

// Stack is everything between the disks and the files of one disk set, as a
// restore builds it again from the bottom: partitions, LVM volume groups,
// LUKS containers, ZFS pools and file systems, each with the UUIDs the
// system finds them by, plus what boot repair has to know.
type Stack struct {
	Version  int             `json:"version"`
	Devices  []Device        `json:"devices"`
	Groups   []VolumeGroup   `json:"groups,omitempty"`
	Crypts   []Crypt         `json:"crypts,omitempty"`
	Arrays   []Array         `json:"arrays,omitempty"`
	Pools    []Pool          `json:"pools,omitempty"`
	Crypttab []CrypttabEntry `json:"crypttab,omitempty"`
	Fstab    []FstabEntry    `json:"fstab,omitempty"`
	// SwapFiles are the files the system uses as swap.
	SwapFiles []string `json:"swapFiles,omitempty"`
	// System holds "linux.distro", "linux.id", "linux.bootloader",
	// "linux.initramfs", "firmware" and "machine".
	System map[string]string `json:"system,omitempty"`
}

// Device kinds.
const (
	KindDisk  = "disk"
	KindPart  = "part"
	KindLVM   = "lvm"
	KindCrypt = "crypt"
	KindRaid  = "raid"
)

// Device is one block device of the stack. Parents name the devices it lies
// on: the disk of a partition, the physical volumes of a logical volume, the
// backing device of an open LUKS container.
type Device struct {
	Name      string   `json:"name"`
	Path      string   `json:"path"`
	Kind      string   `json:"kind"`
	Parents   []string `json:"parents,omitempty"`
	Size      int64    `json:"size"`
	Start     int64    `json:"start,omitempty"`
	PartN     int      `json:"partn,omitempty"`
	PartType  string   `json:"partType,omitempty"`
	PartUUID  string   `json:"partUUID,omitempty"`
	PartLabel string   `json:"partLabel,omitempty"`
	FSType    string   `json:"fstype,omitempty"`
	UUID      string   `json:"uuid,omitempty"`
	Label     string   `json:"label,omitempty"`
	Mounts    []Mount  `json:"mounts,omitempty"`
	// Subvolumes are the btrfs subvolumes of a mounted file system.
	Subvolumes []Subvolume `json:"subvolumes,omitempty"`
	// Swap is set while the device is in use as swap.
	Swap bool `json:"swap,omitempty"`

	Serial string `json:"serial,omitempty"`
	Model  string `json:"model,omitempty"`
	Tran   string `json:"tran,omitempty"`
	PTType string `json:"ptType,omitempty"`
	PTUUID string `json:"ptUUID,omitempty"`
	LogSec int    `json:"logSec,omitempty"`
	PhySec int    `json:"phySec,omitempty"`
	// Removable is set for media the kernel lets go of while running, such
	// as USB sticks and card readers.
	Removable bool `json:"removable,omitempty"`
}

// Subvolume is a btrfs subvolume, by its path from the top level as a mount
// root names it.
type Subvolume struct {
	Path     string `json:"path"`
	ReadOnly bool   `json:"readOnly,omitempty"`
}

// Mount is one place a file system is mounted. Root is the folder of the
// file system that appears there, such as a btrfs subvolume.
type Mount struct {
	Target string `json:"target"`
	Root   string `json:"root,omitempty"`
}

// VolumeGroup is an LVM volume group with its metadata file under Files.
type VolumeGroup struct {
	Name       string           `json:"name"`
	UUID       string           `json:"uuid"`
	ExtentSize int64            `json:"extentSize"`
	Free       int64            `json:"free"`
	PVs        []PhysicalVolume `json:"pvs"`
	LVs        []LogicalVolume  `json:"lvs"`
}

// PhysicalVolume is a device of a volume group. PEStart is where its first
// extent begins on the device.
type PhysicalVolume struct {
	Device  string `json:"device"`
	UUID    string `json:"uuid"`
	PEStart int64  `json:"peStart"`
}

// LogicalVolume is a volume of a group. Device is its name among Devices,
// empty while it is not active.
type LogicalVolume struct {
	Name     string    `json:"name"`
	UUID     string    `json:"uuid"`
	Size     int64     `json:"size"`
	Attr     string    `json:"attr"`
	Origin   string    `json:"origin,omitempty"`
	Device   string    `json:"device,omitempty"`
	Segments []Segment `json:"segments"`
}

// Segment maps a run of a logical volume onto a physical volume, in bytes:
// the volume's bytes from LVOff on lie at PVOff of the device PV.
type Segment struct {
	Type  string `json:"type"`
	PV    string `json:"pv,omitempty"`
	LVOff int64  `json:"lvOff"`
	PVOff int64  `json:"pvOff"`
	Len   int64  `json:"len"`
}

// Crypt is a LUKS container. Device is its backing device among Devices,
// Mapper the device it opens as, empty while closed.
type Crypt struct {
	Device     string `json:"device"`
	Mapper     string `json:"mapper,omitempty"`
	UUID       string `json:"uuid"`
	Type       string `json:"type"`
	DataOffset int64  `json:"dataOffset"`
	SectorSize int    `json:"sectorSize,omitempty"`
	Cipher     string `json:"cipher,omitempty"`
	KeyBits    int    `json:"keyBits,omitempty"`
}

// Array is an assembled Linux software RAID. Members are its devices in
// the order of their roles, spares after the Devices active ones, Name and
// UUID as mdadm reports them.
type Array struct {
	Device   string   `json:"device"`
	Name     string   `json:"name,omitempty"`
	UUID     string   `json:"uuid"`
	Level    string   `json:"level"`
	Metadata string   `json:"metadata"`
	Devices  int      `json:"devices"`
	Members  []string `json:"members"`
}

// Pool is an imported ZFS pool. Props are the pool properties set on it,
// Datasets its file systems and volumes, parents first.
type Pool struct {
	Name     string            `json:"name"`
	GUID     string            `json:"guid"`
	Vdevs    []Vdev            `json:"vdevs"`
	Props    map[string]string `json:"props,omitempty"`
	Datasets []Dataset         `json:"datasets"`
}

// Vdev is a top-level vdev of a pool. Class is log, cache, spare, special
// or dedup, empty for data. Type is mirror, raidz1 and the like, empty for
// a single device. Devices are names among the stack's devices.
type Vdev struct {
	Class   string   `json:"class,omitempty"`
	Type    string   `json:"type,omitempty"`
	Devices []string `json:"devices"`
}

// Dataset is a ZFS file system or volume. Props are the properties set on
// it, without the encryption settings, which only the encryption root
// carries. Target is where it is mounted, empty while it is not.
type Dataset struct {
	Name       string            `json:"name"`
	Type       string            `json:"type"`
	Target     string            `json:"target,omitempty"`
	Mountpoint string            `json:"mountpoint,omitempty"`
	VolSize    int64             `json:"volsize,omitempty"`
	Encryption string            `json:"encryption,omitempty"`
	KeyFormat  string            `json:"keyformat,omitempty"`
	Props      map[string]string `json:"props,omitempty"`
}

// CrypttabEntry is a line of /etc/crypttab.
type CrypttabEntry struct {
	Name    string   `json:"name"`
	Device  string   `json:"device"`
	Key     string   `json:"key"`
	Options []string `json:"options,omitempty"`
}

// RandomKey tells an entry that gets a fresh key at every boot, such as
// encrypted swap, whose content nothing has to keep.
func (e CrypttabEntry) RandomKey() bool {
	return e.Key == "/dev/urandom" || e.Key == "/dev/random" || e.Key == "/dev/hw_random"
}

// FstabEntry is a line of /etc/fstab.
type FstabEntry struct {
	Spec    string `json:"spec"`
	Target  string `json:"target"`
	Type    string `json:"type"`
	Options string `json:"options"`
}

// Device returns the device called name.
func (s *Stack) Device(name string) (Device, bool) {
	for _, d := range s.Devices {
		if d.Name == name {
			return d, true
		}
	}
	return Device{}, false
}

// Children lists the devices that lie on name.
func (s *Stack) Children(name string) []Device {
	var out []Device
	for _, d := range s.Devices {
		if slices.Contains(d.Parents, name) {
			out = append(out, d)
		}
	}
	return out
}

// MountOf is where the running system has the file system on device name,
// or one that lies on top of it, the shortest such path; "" when none is
// mounted.
func (s *Stack) MountOf(name string) string {
	best := ""
	keep := func(target string) {
		if target != "" && (best == "" || len(target) < len(best)) {
			best = target
		}
	}
	var walk func(name string)
	walk = func(name string) {
		if d, ok := s.Device(name); ok {
			for _, m := range d.Mounts {
				keep(m.Target)
			}
		}
		if p, ok := s.PoolOf(name); ok {
			for _, ds := range p.Datasets {
				keep(ds.Target)
			}
		}
		for _, c := range s.Children(name) {
			walk(c.Name)
		}
	}
	walk(name)
	return best
}

// Disks lists the whole disks of the stack.
func (s *Stack) Disks() []Device {
	var out []Device
	for _, d := range s.Devices {
		if d.Kind == KindDisk {
			out = append(out, d)
		}
	}
	return out
}

// DiskFor finds the disk of s that id names: by serial and size, or by the
// partition table's GUID when the disk has no serial.
func (s *Stack) DiskFor(id diskimage.Identity) (string, bool) {
	for _, d := range s.Disks() {
		if id.Serial != "" && d.Serial == id.Serial && d.Size == id.Size {
			return d.Name, true
		}
	}
	for _, d := range s.Disks() {
		if id.Serial == "" && id.GUID != "" && strings.EqualFold(d.PTUUID, id.GUID) {
			return d.Name, true
		}
	}
	return "", false
}

// DiskOf names the disks a device lies on, following its parents down.
func (s *Stack) DiskOf(name string) []string {
	var out []string
	seen := map[string]bool{}
	var walk func(string)
	walk = func(n string) {
		if seen[n] {
			return
		}
		seen[n] = true
		d, ok := s.Device(n)
		if !ok {
			return
		}
		if d.Kind == KindDisk {
			out = append(out, n)
			return
		}
		for _, p := range d.Parents {
			walk(p)
		}
	}
	walk(name)
	slices.Sort(out)
	return out
}

// Crypt returns the LUKS container on the device called name.
func (s *Stack) Crypt(device string) (Crypt, bool) {
	for _, c := range s.Crypts {
		if c.Device == device {
			return c, true
		}
	}
	return Crypt{}, false
}

// GroupOf returns the volume group that has device as a physical volume.
func (s *Stack) GroupOf(device string) (VolumeGroup, bool) {
	for _, g := range s.Groups {
		for _, pv := range g.PVs {
			if pv.Device == device {
				return g, true
			}
		}
	}
	return VolumeGroup{}, false
}

// ArrayOf returns the array that device is a member of.
func (s *Stack) ArrayOf(device string) (Array, bool) {
	for _, a := range s.Arrays {
		if slices.Contains(a.Members, device) {
			return a, true
		}
	}
	return Array{}, false
}

// PoolOf returns the pool that device belongs to.
func (s *Stack) PoolOf(device string) (Pool, bool) {
	for _, p := range s.Pools {
		for _, v := range p.Vdevs {
			if slices.Contains(v.Devices, device) {
				return p, true
			}
		}
	}
	return Pool{}, false
}

// Dataset finds a ZFS dataset by name.
func (s *Stack) Dataset(name string) (Dataset, bool) {
	for _, p := range s.Pools {
		for _, ds := range p.Datasets {
			if ds.Name == name {
				return ds, true
			}
		}
	}
	return Dataset{}, false
}

// Members lists every device of the pool.
func (p Pool) Members() []string {
	var out []string
	for _, v := range p.Vdevs {
		out = append(out, v.Devices...)
	}
	return out
}

// Select keeps the part of the stack that lies on the named disks. A volume
// group with physical volumes on a disk outside the set refuses, since it
// can only come back as one unit.
func (s *Stack) Select(disks []string) (Stack, error) {
	keep := map[string]bool{}
	for _, d := range s.Devices {
		on := s.DiskOf(d.Name)
		if len(on) == 0 {
			continue
		}
		all := true
		for _, disk := range on {
			if !slices.Contains(disks, disk) {
				all = false
			}
		}
		some := slices.ContainsFunc(on, func(disk string) bool { return slices.Contains(disks, disk) })
		if some && !all {
			var missing []string
			for _, disk := range on {
				if !slices.Contains(disks, disk) {
					missing = append(missing, disk)
				}
			}
			return Stack{}, fmt.Errorf("%s also lies on %s, so those disks have to be in the set too", d.Name, strings.Join(missing, ", "))
		}
		if all {
			keep[d.Name] = true
		}
	}
	for _, disk := range disks {
		if d, ok := s.Device(disk); !ok || d.Kind != KindDisk {
			return Stack{}, fmt.Errorf("%s is not a disk", disk)
		}
	}
	var pools []Pool
	for _, p := range s.Pools {
		var in, out []string
		for _, m := range p.Members() {
			for _, disk := range s.DiskOf(m) {
				if slices.Contains(disks, disk) {
					in = append(in, disk)
				} else if !slices.Contains(out, disk) {
					out = append(out, disk)
				}
			}
		}
		if len(in) > 0 && len(out) > 0 {
			return Stack{}, fmt.Errorf("the pool %s also lies on %s, so those disks have to be in the set too", p.Name, strings.Join(out, ", "))
		}
		if len(in) > 0 {
			pools = append(pools, p)
		}
	}
	out := Stack{Version: s.Version, System: s.System, Crypttab: s.Crypttab, Fstab: s.Fstab}
	for _, d := range s.Devices {
		if keep[d.Name] {
			out.Devices = append(out.Devices, d)
		}
	}
	for _, g := range s.Groups {
		if len(g.PVs) > 0 && keep[g.PVs[0].Device] {
			out.Groups = append(out.Groups, g)
		}
	}
	for _, c := range s.Crypts {
		if keep[c.Device] {
			out.Crypts = append(out.Crypts, c)
		}
	}
	for _, a := range s.Arrays {
		if keep[a.Device] {
			out.Arrays = append(out.Arrays, a)
		}
	}
	out.Pools = pools
	return out, nil
}

// Mounted tells whether the device called name, or anything on top of it,
// is mounted or in use as swap.
func (s *Stack) Mounted(name string) bool {
	d, ok := s.Device(name)
	if !ok {
		return false
	}
	if len(d.Mounts) > 0 || d.Swap {
		return true
	}
	if p, ok := s.PoolOf(name); ok && slices.ContainsFunc(p.Datasets, func(ds Dataset) bool { return ds.Target != "" }) {
		return true
	}
	for _, c := range s.Children(name) {
		if s.Mounted(c.Name) {
			return true
		}
	}
	return false
}

// RandomKey tells whether crypttab gives the device a fresh key at every
// boot, so nothing on it outlives a restart.
func (s *Stack) RandomKey(d Device) bool {
	for _, e := range s.Crypttab {
		if !e.RandomKey() {
			continue
		}
		spec := e.Device
		switch {
		case spec == d.Path,
			d.PartUUID != "" && strings.EqualFold(spec, "PARTUUID="+d.PartUUID),
			d.PartUUID != "" && strings.EqualFold(spec, "/dev/disk/by-partuuid/"+d.PartUUID),
			d.PartLabel != "" && spec == "PARTLABEL="+d.PartLabel,
			d.Kind == KindLVM && strings.HasSuffix(spec, "/"+strings.Replace(d.Name, "-", "/", 1)):
			return true
		}
	}
	return false
}
