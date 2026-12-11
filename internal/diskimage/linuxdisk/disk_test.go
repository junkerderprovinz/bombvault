package linuxdisk

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// memDisk is a disk in memory with a byte pattern, so reads show where they
// came from.
func memDisk(size int64, fill byte) []byte {
	b := make([]byte, size)
	for i := range b {
		b[i] = fill
	}
	return b
}

func inside(rs []Range, off, n int64) bool {
	_, ok := covers(rs, []Range{{Off: off, Len: n}})
	return ok
}

func overlapsAny(rs []Range, off, n int64) bool {
	for _, r := range rs {
		if r.Off < off+n && off < r.Off+r.Len {
			return true
		}
	}
	return false
}

// plainStack is a 200 MiB disk with an ESP, an ext4 partition, swap and a
// partition without a file system.
func plainStack(mounted bool) Stack {
	ext := Device{Name: "sda2", Kind: KindPart, Parents: []string{"sda"}, PartN: 2, Start: 2 * mib, Size: 64 * mib, FSType: "ext4", UUID: "e"}
	if mounted {
		ext.Mounts = []Mount{{Target: "/", Root: "/"}}
	}
	return Stack{
		System: map[string]string{"linux.id": "debian"},
		Devices: []Device{
			{Name: "sda", Kind: KindDisk, Size: 200 * mib, PTType: "gpt", PTUUID: "g", LogSec: 512, PhySec: 4096, Serial: "S1", Model: "M", Tran: "nvme"},
			{Name: "sda1", Kind: KindPart, Parents: []string{"sda"}, PartN: 1, Start: mib, Size: mib, PartType: espType, FSType: "vfat"},
			ext,
			{Name: "sda3", Kind: KindPart, Parents: []string{"sda"}, PartN: 3, Start: 66 * mib, Size: 8 * mib, FSType: "swap"},
			{Name: "sda4", Kind: KindPart, Parents: []string{"sda"}, PartN: 4, Start: 74 * mib, Size: 4 * mib},
		},
	}
}

func TestDiskLayoutCarriesTheTableAndTheHeaderRegions(t *testing.T) {
	raw := memDisk(200*mib, 0)
	raw[0] = 0xAA
	raw[len(raw)-1] = 0xBB
	s := plainStack(false)
	d, err := NewDisk(s, PlanSet(s), "sda", Views{Disk: bytes.NewReader(raw)})
	if err != nil {
		t.Fatal(err)
	}
	l := d.Layout()
	if l.Scheme != "gpt" || len(l.Head) != 34*512 || len(l.Tail) != 33*512 || l.Head[0] != 0xAA || l.Tail[len(l.Tail)-1] != 0xBB {
		t.Fatalf("scheme %s head %d tail %d", l.Scheme, len(l.Head), len(l.Tail))
	}
	want := diskimage.Identity{Serial: "S1", Model: "M", Bus: "nvme", GUID: "g", Size: 200 * mib, Sector: 512, PhysSector: 4096}
	if l.Identity != want {
		t.Fatalf("identity = %+v", l.Identity)
	}
	if len(l.Partitions) != 4 || l.Partitions[0].Role != diskimage.RoleESP || l.Partitions[2].Role != diskimage.RoleSwap || l.Partitions[1].Start != 2*mib {
		t.Fatalf("partitions = %+v", l.Partitions)
	}
	if l.System["linux.id"] != "debian" || l.System["linux.mode"] != ModeBlock {
		t.Fatalf("system = %+v", l.System)
	}
}

func TestDiskUsedReadsExt4BitmapsAndKeepsOnlySwapHeaders(t *testing.T) {
	raw := memDisk(200*mib, 0x11)
	img := loadGz(t, "ext4b.img.gz")
	copy(raw[2*mib:], img)
	s := plainStack(false)
	d, err := NewDisk(s, PlanSet(s), "sda", Views{Disk: bytes.NewReader(raw)})
	if err != nil {
		t.Fatal(err)
	}
	used, err := d.Used(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	extUsed, _ := Ext4Used(bytes.NewReader(img))
	if _, ok := covers(used, shift(extUsed, 2*mib, 64*mib)); !ok {
		t.Fatal("ext4 data missing")
	}
	if inside(used, 2*mib+60*mib, mib) {
		t.Fatal("free ext4 blocks listed")
	}
	if !inside(used, 0, 34*512) || !inside(used, 200*mib-33*512, 33*512) {
		t.Fatal("header regions missing")
	}
	if !inside(used, mib, mib) {
		t.Fatal("ESP missing")
	}
	if !inside(used, 66*mib, 4096) || overlapsAny(used, 66*mib+mib, 7*mib) {
		t.Fatal("swap should give its header only")
	}
	if !inside(used, 74*mib, 4*mib) {
		t.Fatal("a partition without a known file system goes whole")
	}
}

func TestDiskUsedLeavesFileModeFileSystemsToRestic(t *testing.T) {
	raw := memDisk(200*mib, 0x11)
	copy(raw[2*mib:], loadGz(t, "ext4b.img.gz"))
	s := plainStack(true)
	p := PlanSet(s)
	if p.Mode != ModeFiles {
		t.Fatalf("mode %s", p.Mode)
	}
	d, err := NewDisk(s, p, "sda", Views{Disk: bytes.NewReader(raw)})
	if err != nil {
		t.Fatal(err)
	}
	used, err := d.Used(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if overlapsAny(used, 2*mib, 64*mib) {
		t.Fatal("the mounted ext4 is read as blocks")
	}
	if !inside(used, mib, mib) {
		t.Fatal("ESP missing")
	}
}

func TestDiskReadsBootPartitionsFromTheirCheckedCopy(t *testing.T) {
	raw := memDisk(200*mib, 0x11)
	s := plainStack(true)
	esp := memDisk(mib, 0xEE)
	d, err := NewDisk(s, PlanSet(s), "sda", Views{Disk: bytes.NewReader(raw), Raw: map[string]io.ReaderAt{"sda1": bytes.NewReader(esp)}})
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 16)
	if _, err := d.ReadAt(b, mib-8); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b, append(bytes.Repeat([]byte{0x11}, 8), bytes.Repeat([]byte{0xEE}, 8)...)) {
		t.Fatalf("read %x", b)
	}
}

// lvmDisk is a 300 MiB disk whose second partition is a physical volume
// with root at extent 2, root holding ext4.
func lvmDisk(mounted bool) Stack {
	root := Device{Name: "vg-root", Kind: KindLVM, Parents: []string{"sda2"}, Size: 64 * mib, FSType: "ext4", UUID: "r"}
	if mounted {
		root.Mounts = []Mount{{Target: "/", Root: "/"}}
	}
	return Stack{
		Devices: []Device{
			{Name: "sda", Kind: KindDisk, Size: 300 * mib, PTType: "gpt", LogSec: 512},
			{Name: "sda1", Kind: KindPart, Parents: []string{"sda"}, PartN: 1, Start: mib, Size: mib, PartType: TypeBIOSBoot},
			{Name: "sda2", Kind: KindPart, Parents: []string{"sda"}, PartN: 2, Start: 2 * mib, Size: 290 * mib, FSType: "LVM2_member"},
			root,
		},
		Groups: []VolumeGroup{{
			Name: "vg", ExtentSize: 4 * mib, Free: 200 * mib,
			PVs: []PhysicalVolume{{Device: "sda2", PEStart: mib}},
			LVs: []LogicalVolume{{Name: "root", Device: "vg-root", Size: 64 * mib,
				Segments: []Segment{{Type: "linear", PV: "sda2", LVOff: 0, PVOff: mib + 2*4*mib, Len: 64 * mib}}}},
		}},
	}
}

func TestDiskReadsABusyVolumeThroughItsSnapshot(t *testing.T) {
	raw := memDisk(300*mib, 0x22)
	img := loadGz(t, "ext4d.img.gz")
	s := lvmDisk(true)
	p := PlanSet(s)
	if p.Mode != ModeBlock || len(p.Snapshots) != 1 {
		t.Fatalf("plan = %+v", p)
	}
	d, err := NewDisk(s, p, "sda", Views{Disk: bytes.NewReader(raw), Snapshots: map[string]io.ReaderAt{"vg-root": bytes.NewReader(img)}})
	if err != nil {
		t.Fatal(err)
	}
	lvStart := int64(2*mib + mib + 8*mib)
	b := make([]byte, 4096)
	if _, err := d.ReadAt(b, lvStart+1024); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b, img[1024:1024+4096]) {
		t.Fatal("the volume area does not read from the snapshot")
	}
	used, err := d.Used(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	extUsed, _ := Ext4Used(bytes.NewReader(img))
	if _, ok := covers(used, shift(extUsed, lvStart, 64*mib)); !ok {
		t.Fatal("ext4 data of the volume missing")
	}
	if !inside(used, 2*mib, mib) {
		t.Fatal("physical volume header missing")
	}
	if overlapsAny(used, lvStart+64*mib, 50*mib) {
		t.Fatal("free extents listed")
	}
	if !inside(used, mib, mib) {
		t.Fatal("BIOS boot partition missing")
	}
}

func TestDiskReadsAnIdleVolumeThroughItsExtents(t *testing.T) {
	raw := memDisk(300*mib, 0x22)
	img := loadGz(t, "ext4d.img.gz")
	lvStart := int64(2*mib + mib + 8*mib)
	copy(raw[lvStart:], img)
	s := lvmDisk(false)
	d, err := NewDisk(s, PlanSet(s), "sda", Views{Disk: bytes.NewReader(raw)})
	if err != nil {
		t.Fatal(err)
	}
	used, err := d.Used(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	extUsed, _ := Ext4Used(bytes.NewReader(img))
	if _, ok := covers(used, shift(extUsed, lvStart, 64*mib)); !ok {
		t.Fatal("ext4 data of the volume missing")
	}
	if inside(used, lvStart+50*mib, mib) {
		t.Fatal("free ext4 blocks of the volume listed")
	}
}

func TestDiskAsksForAMapOfOtherFileSystems(t *testing.T) {
	raw := memDisk(200*mib, 0)
	s := plainStack(false)
	s.Devices[2].FSType = "xfs"
	asked := ""
	views := Views{Disk: bytes.NewReader(raw), Map: func(_ context.Context, dev, fstype string) ([]Range, error) {
		asked = dev + " " + fstype
		return []Range{{Off: 0, Len: 4096}}, nil
	}}
	d, _ := NewDisk(s, PlanSet(s), "sda", views)
	used, err := d.Used(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if asked != "sda2 xfs" || !inside(used, 2*mib, 4096) || overlapsAny(used, 2*mib+4096, 60*mib) {
		t.Fatalf("asked %q, used %+v", asked, used)
	}
	views.Map = func(context.Context, string, string) ([]Range, error) { return nil, errors.New("no partclone") }
	d, _ = NewDisk(s, PlanSet(s), "sda", views)
	used, _ = d.Used(context.Background())
	if !inside(used, 2*mib, 64*mib) {
		t.Fatal("without a map the file system goes whole")
	}
}

func TestDiskUsedLeavesAnImportedPoolToRestic(t *testing.T) {
	all := probeZFSLab(t)
	s, err := all.Select([]string{"loop0", "loop1", "loop2"})
	if err != nil {
		t.Fatal(err)
	}
	disk, _ := s.Device("loop0")
	part, _ := s.Device("loop0p1")
	d, err := NewDisk(s, PlanSet(s), "loop0", Views{Disk: bytes.NewReader(memDisk(disk.Size, 0x22))})
	if err != nil {
		t.Fatal(err)
	}
	used, err := d.Used(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if overlapsAny(used, part.Start, part.Size) {
		t.Fatalf("the pool member is read as blocks: %v", used)
	}
}

func TestAZFSVolumeIsImagedWholeAsADiskOfItsOwn(t *testing.T) {
	data := bytes.Repeat([]byte{7}, 4096)
	closed := false
	d := NewVolume(Dataset{Name: "tank/vm/disk0", Type: "volume", VolSize: int64(len(data))}, bytes.NewReader(data), func() error {
		closed = true
		return nil
	})
	l := d.Layout()
	if l.Scheme != diskimage.SchemeRaw || l.Identity.Size != 4096 || l.Identity.Serial != "zvol-tank-vm-disk0" || l.Identity.Model != "ZFS volume" {
		t.Fatalf("layout %+v", l)
	}
	used, err := d.Used(context.Background())
	if err != nil || !slices.Equal(used, []Range{{Off: 0, Len: 4096}}) {
		t.Fatalf("used %v, %v", used, err)
	}
	b := make([]byte, 16)
	if _, err := d.ReadAt(b, 100); err != nil || b[0] != 7 {
		t.Fatalf("read %v, %v", b, err)
	}
	if err := d.Close(); err != nil || !closed {
		t.Fatal("closing the volume did not release it")
	}
}

func TestDiskLayoutTellsWhereEachPartitionIsMounted(t *testing.T) {
	s := plainStack(true)
	d, err := NewDisk(s, PlanSet(s), "sda", Views{Disk: bytes.NewReader(memDisk(200*mib, 0))})
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Layout().Partitions; got[1].Mount != "/" || got[0].Mount != "" {
		t.Fatalf("partitions = %+v", got)
	}
	lvm := lvmDisk(true)
	if got := lvm.MountOf("sda2"); got != "/" {
		t.Fatalf("the physical volume under root reads as mounted at %q", got)
	}
	pool := Stack{
		Devices: []Device{{Name: "sdb1", Kind: KindPart, FSType: "zfs_member"}},
		Pools: []Pool{{Name: "tank", Vdevs: []Vdev{{Devices: []string{"sdb1"}}},
			Datasets: []Dataset{{Name: "tank/data", Target: "/srv/data"}, {Name: "tank", Target: "/srv"}}}},
	}
	if got := pool.MountOf("sdb1"); got != "/srv" {
		t.Fatalf("the pool member reads as mounted at %q", got)
	}
}
