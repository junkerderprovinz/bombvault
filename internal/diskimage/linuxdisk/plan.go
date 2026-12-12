package linuxdisk

import (
	"path"
	"slices"
	"strings"
)

// Modes a disk set goes into an image with.
const (
	// ModeBlock reads every byte that holds data from a view that stands
	// still: snapshots of the logical volumes in use, the rest unmounted.
	ModeBlock = "block"
	// ModeFiles keeps the layout and the boot partitions as blocks and
	// backs up each mounted file system as files.
	ModeFiles = "files"
)

// Reasons a plan gives for file mode.
const (
	ReasonPlainMount    = "plain_mount"
	ReasonNoFreeExtents = "no_free_extents"
	// ReasonZFS is an imported pool, whose disks change under any reader
	// but ZFS itself.
	ReasonZFS = "zfs"
	// ReasonStackedGroup is a mounted volume of a group that lies on an
	// array or a LUKS container, whose disks don't show its snapshot.
	ReasonStackedGroup = "stacked_group"
)

// Ways a file set is read.
const (
	ViaLVM   = "lvm"
	ViaBtrfs = "btrfs"
	ViaZFS   = "zfs"
	ViaLive  = "live"
)

// Partition types restored as raw blocks in every mode.
const (
	TypeESP      = "c12a7328-f81f-11d2-ba4b-00a0c93ec93b"
	TypeBIOSBoot = "21686148-6449-6e6f-744e-656564454649"
	TypeSwap     = "0657fd6d-a4ab-43c4-84e5-0933c84b4f4f"
	TypeMSR      = "e3c9e316-0b5c-4db8-817d-f92df00215ae"
	TypeRecovery = "de94bba4-06d1-4d40-a16a-bfd50179d6ac"
)

// minSnapshot is the least room a snapshot gets; less fills up during the
// read of a busy volume.
const minSnapshot = 256 << 20

// Plan says how the devices of a disk set are read for one image.
type Plan struct {
	Mode   string `json:"mode"`
	Reason string `json:"reason,omitempty"`
	// Snapshots are taken of the logical volumes in use before anything is
	// read, in both modes.
	Snapshots []SnapshotLV `json:"snapshots,omitempty"`
	// Files are the mounted file systems file mode backs up.
	Files []FileSet `json:"files,omitempty"`
	// Raw names the boot partitions copied from the live disk, checked to
	// read the same twice.
	Raw []string `json:"raw,omitempty"`
	// Volumes are the ZFS volumes imaged block for block beside the disks,
	// by dataset name.
	Volumes []string `json:"volumes,omitempty"`
}

// SnapshotLV is a snapshot of one logical volume.
type SnapshotLV struct {
	Group  string `json:"group"`
	LV     string `json:"lv"`
	Device string `json:"device"`
	Size   int64  `json:"size"`
}

// FileSet is one mounted file system backed up as files. Root is the
// subvolume or dataset folder that is mounted at Target.
type FileSet struct {
	Device string `json:"device"`
	FSType string `json:"fstype"`
	UUID   string `json:"uuid"`
	Label  string `json:"label,omitempty"`
	Target string `json:"target"`
	Root   string `json:"root,omitempty"`
	Via    string `json:"via"`
}

// Role is how a restore treats a partition, one of the diskimage Role
// constants.
func (s *Stack) Role(d Device) string {
	switch strings.ToLower(d.PartType) {
	case TypeESP, "0xef", "ef":
		return "esp"
	case TypeBIOSBoot:
		return "biosboot"
	case TypeMSR:
		return "msr"
	case TypeRecovery:
		return "recovery"
	case TypeSwap, "0x82":
		return "swap"
	}
	if d.FSType == "swap" {
		return "swap"
	}
	system := false
	var walk func(Device)
	walk = func(x Device) {
		for _, m := range x.Mounts {
			switch m.Target {
			case "/", "/usr", "/boot", "/var":
				system = true
			}
		}
		for _, c := range s.Children(x.Name) {
			walk(c)
		}
	}
	walk(d)
	if p, ok := s.PoolOf(d.Name); ok {
		for _, ds := range p.Datasets {
			switch ds.Target {
			case "/", "/usr", "/boot", "/var":
				system = true
			}
		}
	}
	if system {
		return "system"
	}
	return "data"
}

// rawRole tells the partitions that are copied as blocks in every mode.
func rawRole(role string) bool {
	return role == "esp" || role == "biosboot" || role == "msr"
}

// PlanSet decides how the disk set s is read. Block mode needs every mounted
// file system to lie on a logical volume that has room for a snapshot;
// anything else mounted, or an imported ZFS pool, means file mode.
func PlanSet(s Stack) Plan {
	p := Plan{Mode: ModeBlock}
	busy := map[string]bool{}
	var mounted []Device
	for _, d := range s.Devices {
		if d.Kind == KindPart && rawRole(s.Role(d)) {
			p.Raw = append(p.Raw, d.Name)
			continue
		}
		if len(d.Mounts) == 0 {
			continue
		}
		mounted = append(mounted, d)
		// A volume under an open LUKS container counts too: its snapshot
		// holds the ciphertext as it stood.
		if lv, _ := s.volumeUnder(d); lv != "" {
			busy[lv] = true
		} else {
			p.Mode, p.Reason = ModeFiles, ReasonPlainMount
		}
	}
	if len(s.Pools) > 0 {
		p.Mode, p.Reason = ModeFiles, ReasonZFS
	}
	for lv := range busy {
		if p.Mode == ModeBlock && !s.groupOnDisks(lv) {
			p.Mode, p.Reason = ModeFiles, ReasonStackedGroup
		}
	}
	if p.Mode == ModeBlock {
		snaps, ok := s.planSnapshots(busy)
		if ok {
			p.Snapshots = snaps
			return p
		}
		p.Mode, p.Reason = ModeFiles, ReasonNoFreeExtents
	}
	// In file mode only file systems right on a volume read through its
	// snapshot; LUKS above a volume would need its key again.
	direct := map[string]bool{}
	for _, d := range mounted {
		if lv, isLV := s.volumeUnder(d); isLV {
			direct[lv] = true
		}
	}
	fileSnaps, ok := s.planSnapshots(direct)
	if ok {
		p.Snapshots = fileSnaps
	}
	for _, d := range mounted {
		for _, m := range fileMounts(d) {
			f := FileSet{Device: d.Name, FSType: d.FSType, UUID: d.UUID, Label: d.Label, Target: m.Target, Root: m.Root, Via: ViaLive}
			switch {
			case d.FSType == "btrfs":
				f.Via = ViaBtrfs
			case slices.ContainsFunc(p.Snapshots, func(sn SnapshotLV) bool { return sn.Device == d.Name }):
				f.Via = ViaLVM
			}
			p.Files = append(p.Files, f)
		}
		sets, _ := s.subvolumes(d)
		for _, m := range sets {
			p.Files = append(p.Files, FileSet{Device: d.Name, FSType: d.FSType, UUID: d.UUID, Label: d.Label, Target: m.Target, Root: m.Root, Via: ViaBtrfs})
		}
	}
	for _, pool := range s.Pools {
		for _, ds := range pool.Datasets {
			switch {
			case ds.Type == "filesystem" && ds.Target != "":
				p.Files = append(p.Files, FileSet{Device: ds.Name, FSType: "zfs", Target: ds.Target, Via: ViaZFS})
			case ds.Type == "volume":
				p.Volumes = append(p.Volumes, ds.Name)
			}
		}
	}
	return p
}

// fileMounts picks one mount per folder of the file system: every btrfs
// subvolume on its own, anything else where its root is mounted.
func fileMounts(d Device) []Mount {
	var out []Mount
	for _, m := range d.Mounts {
		if slices.ContainsFunc(out, func(o Mount) bool { return o.Root == m.Root }) {
			continue
		}
		out = append(out, m)
	}
	if d.FSType == "btrfs" {
		return out
	}
	for _, m := range out {
		if m.Root == "/" || m.Root == "" {
			return []Mount{m}
		}
	}
	return out[:1]
}

// subvolumes sorts the unmounted subvolumes of d into those a file mode
// image backs up on their own, each where it shows up, and those it leaves
// out: read-only ones such as snapper's snapshots, which would come back as
// full copies, ones holding a swap file in use, which btrfs refuses to
// snapshot, and ones no mount shows. A snapshot of the mounted subvolume
// around them holds them as empty folders.
func (s *Stack) subvolumes(d Device) (sets []Mount, left []string) {
	for _, sv := range d.Subvolumes {
		if slices.ContainsFunc(d.Mounts, func(m Mount) bool { return rootOf(m) == sv.Path }) {
			continue
		}
		if m, ok := s.reach(d, sv); ok && !sv.ReadOnly {
			sets = append(sets, m)
		} else {
			left = append(left, sv.Path)
		}
	}
	// A swap file belongs to the deepest subvolume around it.
	for _, f := range s.SwapFiles {
		best := -1
		for i, m := range sets {
			if within(f, m.Target) && (best < 0 || len(m.Target) > len(sets[best].Target)) {
				best = i
			}
		}
		if best >= 0 {
			left = append(left, sets[best].Root)
			sets = slices.Delete(sets, best, best+1)
		}
	}
	return sets, left
}

// LeftOutSubvolumes are the subvolumes of d a file mode image holds no copy
// of.
func (s *Stack) LeftOutSubvolumes(d Device) []string {
	_, left := s.subvolumes(d)
	return left
}

// reach is where the unmounted subvolume sv of d shows up: inside the mount
// of d whose subvolume holds it deepest, unless another mount covers it.
func (s *Stack) reach(d Device, sv Subvolume) (Mount, bool) {
	var holder Mount
	found := false
	for _, m := range d.Mounts {
		root := rootOf(m)
		if root == sv.Path {
			return Mount{}, false
		}
		if within(sv.Path, root) && (!found || len(root) > len(holder.Root)) {
			holder, found = Mount{Target: m.Target, Root: root}, true
		}
	}
	if !found {
		return Mount{}, false
	}
	target := path.Join(holder.Target, strings.TrimPrefix(sv.Path, strings.TrimSuffix(holder.Root, "/")))
	for _, o := range s.Devices {
		for _, m := range o.Mounts {
			if m.Target != holder.Target && within(m.Target, holder.Target) && within(target, m.Target) {
				return Mount{}, false
			}
		}
	}
	return Mount{Target: target, Root: sv.Path}, true
}

func rootOf(m Mount) string {
	if m.Root == "" {
		return "/"
	}
	return m.Root
}

// within tells whether p is dir or lies below it.
func within(p, dir string) bool {
	return dir == "/" || p == dir || strings.HasPrefix(p, dir+"/")
}

// volumeUnder follows d down to the logical volume it lies on. direct tells
// whether d is that volume itself; an empty name means d lies on no volume.
func (s *Stack) volumeUnder(d Device) (string, bool) {
	cur := d
	for range 8 {
		if cur.Kind == KindLVM {
			return cur.Name, cur.Name == d.Name
		}
		if cur.Kind != KindCrypt || len(cur.Parents) != 1 {
			return "", false
		}
		next, ok := s.Device(cur.Parents[0])
		if !ok {
			return "", false
		}
		cur = next
	}
	return "", false
}

// groupOnDisks tells whether every physical volume of the group of the
// volume lv lies right on a disk or a partition, where the image can lay
// the volume's snapshot over the disk.
func (s *Stack) groupOnDisks(lv string) bool {
	_, g, ok := s.volume(lv)
	if !ok {
		return false
	}
	for _, pv := range g.PVs {
		d, ok := s.Device(pv.Device)
		if !ok || (d.Kind != KindDisk && d.Kind != KindPart) {
			return false
		}
	}
	return true
}

// planSnapshots sizes a snapshot for each volume named in want, sharing the
// free room of each group. It fails when a group cannot give each of its
// volumes the least a snapshot needs.
func (s *Stack) planSnapshots(want map[string]bool) ([]SnapshotLV, bool) {
	var out []SnapshotLV
	for _, g := range s.Groups {
		var lvs []LogicalVolume
		for _, lv := range g.LVs {
			if lv.Device != "" && want[lv.Device] {
				lvs = append(lvs, lv)
			}
		}
		if len(lvs) == 0 {
			continue
		}
		share := g.Free / int64(len(lvs))
		if g.ExtentSize > 0 {
			share -= share % g.ExtentSize
		}
		for _, lv := range lvs {
			// A snapshot never needs more room than its volume has.
			if share < min(minSnapshot, lv.Size) {
				return nil, false
			}
			out = append(out, SnapshotLV{Group: g.Name, LV: lv.Name, Device: lv.Device, Size: min(share, lv.Size)})
		}
	}
	slices.SortFunc(out, func(a, b SnapshotLV) int { return strings.Compare(a.Device, b.Device) })
	return out, true
}
