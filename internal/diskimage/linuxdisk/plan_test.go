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
		{Name: "sda1", Kind: KindPart, Parents: []string{"sda"}, FSType: "btrfs", UUID: "b",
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
		got[f.Device] = f.Via + " " + f.Target
	}
	want := map[string]string{"labroot": ViaLive + " /mnt/r", "labvar": ViaLive + " /mnt/r/var", "labhome": ViaBtrfs + " /mnt/r/home"}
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
