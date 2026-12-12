package linuxdisk

import (
	"slices"
	"strings"
	"testing"
)

const (
	gib     = int64(1) << 30
	mib     = int64(1) << 20
	espType = "c12a7328-f81f-11d2-ba4b-00a0c93ec93b"
)

// lvmStack is one disk with an ESP and a physical volume holding root and
// swap, root formatted directly with fstype.
func lvmStack(fstype string, free int64) Stack {
	return Stack{
		Devices: []Device{
			{Name: "sda", Kind: KindDisk, Size: 100 * gib, PTType: "gpt"},
			{Name: "sda1", Kind: KindPart, Parents: []string{"sda"}, Start: mib, Size: 512 * mib, PartType: espType, FSType: "vfat", Mounts: []Mount{{Target: "/boot/efi", Root: "/"}}},
			{Name: "sda2", Kind: KindPart, Parents: []string{"sda"}, Start: 513 * mib, Size: 99 * gib, FSType: "LVM2_member"},
			{Name: "vg-root", Kind: KindLVM, Parents: []string{"sda2"}, Size: 40 * gib, FSType: fstype, UUID: "r", Mounts: []Mount{{Target: "/", Root: "/"}}},
			{Name: "vg-swap", Kind: KindLVM, Parents: []string{"sda2"}, Size: 4 * gib, FSType: "swap", Swap: true},
		},
		Groups: []VolumeGroup{{
			Name: "vg", ExtentSize: 4 * mib, Free: free,
			PVs: []PhysicalVolume{{Device: "sda2", PEStart: mib}},
			LVs: []LogicalVolume{
				{Name: "root", Device: "vg-root", Size: 40 * gib, Segments: []Segment{{Type: "linear", PV: "sda2", PVOff: mib, Len: 40 * gib}}},
				{Name: "swap", Device: "vg-swap", Size: 4 * gib, Segments: []Segment{{Type: "linear", PV: "sda2", LVOff: 0, PVOff: mib + 40*gib, Len: 4 * gib}}},
			},
		}},
	}
}

func TestPlanTakesABlockImageWhenEveryMountedVolumeCanBeSnapshotted(t *testing.T) {
	p := PlanSet(lvmStack("ext4", 10*gib))
	if p.Mode != ModeBlock {
		t.Fatalf("mode = %s: %s", p.Mode, p.Reason)
	}
	if len(p.Snapshots) != 1 || p.Snapshots[0].Group != "vg" || p.Snapshots[0].LV != "root" {
		t.Fatalf("snapshots = %+v", p.Snapshots)
	}
	if s := p.Snapshots[0].Size; s < 256*mib || s > 10*gib {
		t.Fatalf("snapshot size %d", s)
	}
	if !slices.Equal(p.Raw, []string{"sda1"}) {
		t.Fatalf("raw = %v", p.Raw)
	}
}

// A snapshot holds a volume as it stood, but the image reads the disks
// under the array or the LUKS container, which only show it live.
func TestPlanBacksUpAVolumeAboveAnArrayAsFiles(t *testing.T) {
	s := lvmStack("ext4", 10*gib)
	s.Devices = append(s.Devices,
		Device{Name: "sdb", Kind: KindDisk, Size: 100 * gib, PTType: "gpt"},
		Device{Name: "sdb2", Kind: KindPart, Parents: []string{"sdb"}, Start: 513 * mib, Size: 99 * gib, FSType: "linux_raid_member"},
		Device{Name: "md0", Kind: KindRaid, Parents: []string{"sda2", "sdb2"}, Size: 99 * gib, FSType: "LVM2_member"})
	s.Devices[2].FSType = "linux_raid_member"
	s.Devices[3].Parents = []string{"md0"}
	s.Devices[4].Parents = []string{"md0"}
	g := &s.Groups[0]
	g.PVs[0].Device = "md0"
	for i := range g.LVs {
		g.LVs[i].Segments[0].PV = "md0"
	}
	p := PlanSet(s)
	if p.Mode != ModeFiles || p.Reason != ReasonStackedGroup {
		t.Fatalf("mode = %s (%s)", p.Mode, p.Reason)
	}
	if len(p.Files) != 1 || p.Files[0].Device != "vg-root" || p.Files[0].Via != ViaLVM {
		t.Fatalf("files = %+v", p.Files)
	}
}

func TestPlanFallsBackToFilesWithoutFreeExtents(t *testing.T) {
	p := PlanSet(lvmStack("ext4", 0))
	if p.Mode != ModeFiles {
		t.Fatalf("mode = %s", p.Mode)
	}
	if p.Reason != ReasonNoFreeExtents {
		t.Fatalf("reason = %s", p.Reason)
	}
	if len(p.Files) != 1 || p.Files[0].Device != "vg-root" || p.Files[0].Target != "/" || p.Files[0].Via != ViaLive {
		t.Fatalf("files = %+v", p.Files)
	}
}

func TestPlanReadsAVolumeWithRoomThroughItsSnapshotInFileMode(t *testing.T) {
	s := lvmStack("ext4", 10*gib)
	s.Devices = append(s.Devices,
		Device{Name: "sda3", Kind: KindPart, Parents: []string{"sda"}, FSType: "ext4", Mounts: []Mount{{Target: "/data", Root: "/"}}})
	p := PlanSet(s)
	if p.Mode != ModeFiles || p.Reason != ReasonPlainMount {
		t.Fatalf("mode = %s (%s)", p.Mode, p.Reason)
	}
	var vias []string
	for _, f := range p.Files {
		vias = append(vias, f.Device+":"+f.Via)
	}
	if !slices.Equal(vias, []string{"vg-root:" + ViaLVM, "sda3:" + ViaLive}) {
		t.Fatalf("files = %v", vias)
	}
}

func TestPlanBacksUpPlainPartitionsAsFiles(t *testing.T) {
	s := Stack{Devices: []Device{
		{Name: "nvme0n1", Kind: KindDisk, PTType: "gpt"},
		{Name: "nvme0n1p1", Kind: KindPart, Parents: []string{"nvme0n1"}, PartType: espType, FSType: "vfat", Mounts: []Mount{{Target: "/boot/efi"}}},
		{Name: "nvme0n1p2", Kind: KindPart, Parents: []string{"nvme0n1"}, FSType: "ext4", Mounts: []Mount{{Target: "/", Root: "/"}}},
		{Name: "nvme0n1p3", Kind: KindPart, Parents: []string{"nvme0n1"}, FSType: "ntfs"},
	}}
	p := PlanSet(s)
	if p.Mode != ModeFiles || len(p.Files) != 1 || p.Files[0].Via != ViaLive {
		t.Fatalf("plan = %+v", p)
	}
	if !slices.Equal(p.Raw, []string{"nvme0n1p1"}) {
		t.Fatalf("raw = %v", p.Raw)
	}
}

func TestPlanSnapshotsEveryMountedBtrfsSubvolume(t *testing.T) {
	s := Stack{Devices: []Device{
		{Name: "sda", Kind: KindDisk, PTType: "gpt"},
		{Name: "sda1", Kind: KindPart, Parents: []string{"sda"}, FSType: "btrfs", UUID: "6f1c2e9a-77d4-4c1b-9a1e-0c5d2b8e4f10",
			Mounts: []Mount{{Target: "/", Root: "/@"}, {Target: "/home", Root: "/@home"}, {Target: "/srv/again", Root: "/@home"}}},
	}}
	p := PlanSet(s)
	if p.Mode != ModeFiles || len(p.Files) != 2 {
		t.Fatalf("plan = %+v", p)
	}
	if p.Files[0].Root != "/@" || p.Files[1].Root != "/@home" || p.Files[1].Target != "/home" || p.Files[0].Via != ViaBtrfs {
		t.Fatalf("files = %+v", p.Files)
	}
}

// nestedBtrfs is a btrfs disk whose root and home subvolumes are mounted,
// with subvolumes inside them that are not, a read-only snapshot and one
// subvolume no mount reaches.
func nestedBtrfs() Stack {
	return Stack{Devices: []Device{
		{Name: "sda", Kind: KindDisk, PTType: "gpt", Size: 10 * gib},
		{Name: "sda1", Kind: KindPart, Parents: []string{"sda"}, PartN: 1, Size: 9 * gib, FSType: "btrfs", UUID: "6f1c2e9a-77d4-4c1b-9a1e-0c5d2b8e4f10",
			Mounts: []Mount{{Target: "/", Root: "/@"}, {Target: "/home", Root: "/@home"}},
			Subvolumes: []Subvolume{
				{Path: "/@"}, {Path: "/@home"}, {Path: "/@/swap"}, {Path: "/@home/alice/project"}, {Path: "/@/.snapshots"},
				{Path: "/@/.snapshots/1/snapshot", ReadOnly: true}, {Path: "/@data"},
			}},
	}}
}

func TestPlanBacksUpNestedBtrfsSubvolumesOnTheirOwn(t *testing.T) {
	s := nestedBtrfs()
	p := PlanSet(s)
	got := map[string]string{}
	for _, f := range p.Files {
		if f.Via != ViaBtrfs || f.Device != "sda1" {
			t.Errorf("file set %+v", f)
		}
		got[f.Target] = f.Root
	}
	want := map[string]string{"/": "/@", "/home": "/@home", "/swap": "/@/swap", "/home/alice/project": "/@home/alice/project", "/.snapshots": "/@/.snapshots"}
	if len(got) != len(want) {
		t.Fatalf("files %+v", p.Files)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s holds %q, want %q", k, got[k], v)
		}
	}
	if left := s.LeftOutSubvolumes(s.Devices[1]); !slices.Equal(left, []string{"/@/.snapshots/1/snapshot", "/@data"}) {
		t.Fatalf("left out %q", left)
	}

	// btrfs refuses to snapshot a subvolume with a swap file in use.
	swap := nestedBtrfs()
	swap.SwapFiles = []string{"/swap/swapfile"}
	if p := PlanSet(swap); slices.ContainsFunc(p.Files, func(f FileSet) bool { return f.Root == "/@/swap" }) {
		t.Fatalf("the swap subvolume is backed up: %+v", p.Files)
	}
	if left := swap.LeftOutSubvolumes(swap.Devices[1]); !slices.Contains(left, "/@/swap") {
		t.Fatalf("left out %q", left)
	}

	// With a disk of its own mounted at /srv, the subvolume under it is out
	// of sight.
	s.Devices[1].Subvolumes = append(s.Devices[1].Subvolumes, Subvolume{Path: "/@/srv/www"})
	s.Devices = append(s.Devices, Device{Name: "sdb1", Kind: KindPart, FSType: "ext4", Mounts: []Mount{{Target: "/srv", Root: "/"}}})
	if p := PlanSet(s); slices.ContainsFunc(p.Files, func(f FileSet) bool { return f.Root == "/@/srv/www" }) {
		t.Fatalf("a covered subvolume is backed up: %+v", p.Files)
	}
	if left := s.LeftOutSubvolumes(s.Devices[1]); !slices.Contains(left, "/@/srv/www") {
		t.Fatalf("left out %q", left)
	}

	top := Stack{Devices: []Device{{Name: "vda3", Kind: KindPart, FSType: "btrfs", Mounts: []Mount{{Target: "/", Root: "/"}}, Subvolumes: []Subvolume{{Path: "/swap"}}}}}
	if p := PlanSet(top); len(p.Files) != 2 || p.Files[1].Target != "/swap" || p.Files[1].Root != "/swap" {
		t.Fatalf("a subvolume in the top level: %+v", p.Files)
	}
}

func TestPlanReadsLUKSStackedOnVolumesLiveAndTheBtrfsDiskBySnapshot(t *testing.T) {
	s := probe577(t)
	sel, err := s.Select([]string{"loop0", "loop1"})
	if err != nil {
		t.Fatal(err)
	}
	p := PlanSet(sel)
	if p.Mode != ModeFiles {
		t.Fatalf("mode = %s", p.Mode)
	}
	got := map[string]string{}
	for _, f := range p.Files {
		got[f.Target] = f.Via + " " + f.Device
	}
	want := map[string]string{
		"/mnt/r": ViaLive + " labroot", "/mnt/r/var": ViaLive + " labvar",
		"/mnt/r/home": ViaBtrfs + " labhome", "/mnt/r/home/projects": ViaBtrfs + " labhome",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	if !slices.Contains(p.Raw, "loop0p2") || !slices.Contains(p.Raw, "loop0p1") {
		t.Fatalf("raw = %v", p.Raw)
	}
}

func TestPlanTakesAnUnmountedDiskWhole(t *testing.T) {
	s := lvmStack("ext4", 0)
	for i := range s.Devices {
		s.Devices[i].Mounts = nil
		s.Devices[i].Swap = false
	}
	p := PlanSet(s)
	if p.Mode != ModeBlock || len(p.Snapshots) != 0 {
		t.Fatalf("plan = %+v", p)
	}
}

func TestPlanLeavesActiveSwapOutOfTheSnapshots(t *testing.T) {
	p := PlanSet(lvmStack("xfs", 10*gib))
	for _, s := range p.Snapshots {
		if s.LV == "swap" {
			t.Fatal("swap gets a snapshot")
		}
	}
}

func TestPlanBacksUpEveryMountedDatasetThroughZFS(t *testing.T) {
	s := probeZFSLab(t)
	sel, err := s.Select([]string{"loop0", "loop1", "loop2"})
	if err != nil {
		t.Fatal(err)
	}
	p := PlanSet(sel)
	if p.Mode != ModeFiles || p.Reason != ReasonZFS {
		t.Fatalf("plan %+v", p)
	}
	var got []string
	for _, f := range p.Files {
		if f.Via != ViaZFS || f.FSType != "zfs" {
			t.Errorf("file set %+v", f)
		}
		got = append(got, f.Device+" "+f.Target)
	}
	want := []string{"labzfs /mnt/z", "labzfs/home /mnt/z/home", "labzfs/home/alice /mnt/z/home/alice", "labzfs/legacy /mnt/legacy", "labzfs/secret /mnt/z/secret"}
	if !slices.Equal(got, want) {
		t.Fatalf("file sets %v, want %v", got, want)
	}
	if !slices.Equal(p.Volumes, []string{"labzfs/vol"}) {
		t.Fatalf("volumes %v, want labzfs/vol imaged as blocks", p.Volumes)
	}
}

func TestSelectRefusesHalfAPool(t *testing.T) {
	s := probeZFSLab(t)
	if _, err := s.Select([]string{"loop0", "loop1"}); err == nil || !strings.Contains(err.Error(), "loop2") {
		t.Fatalf("err = %v", err)
	}
}
