package linuxdisk

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// fakeMachine answers the programs Probe runs from the files of the stack
// a test names: LUKS in two logical volumes and a LUKS partition on a second
// disk, the layout of an Arch install with /home on its own disk.
func fakeMachine(t *testing.T, prefix string) (Runner, fs.FS) {
	t.Helper()
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join("testdata", name)) //nolint:gosec // G304: a fixture
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	run := func(_ context.Context, name string, args ...string) ([]byte, error) {
		switch name {
		case "lsblk":
			return read(prefix + "-lsblk.json"), nil
		case "pvs", "vgs", "lvs":
			return read(prefix + "-" + name + ".json"), nil
		case "cryptsetup":
			if len(args) > 0 && args[0] == "luksDump" {
				return read("luks2-dump.json"), nil
			}
		case "btrfs":
			if slices.Contains(args, "-r") {
				return nil, nil
			}
			return []byte("ID 256 gen 9 top level 5 path projects\n"), nil
		case "findmnt":
			return read(prefix + "-findmnt.json"), nil
		case "mdadm":
			return read(prefix + "-mdadm.txt"), nil
		case "zpool", "zfs":
			if name == "zpool" && args[0] == "list" {
				return []byte("labzfs\n"), nil
			}
			return read(prefix + "-" + name + "-" + args[0] + ".txt"), nil
		}
		return nil, errors.New("unexpected " + name + " " + strings.Join(args, " "))
	}
	root := fstest.MapFS{
		"etc/os-release":                     {Data: []byte("PRETTY_NAME=\"Arch Linux\"\nID=arch\n")},
		"proc/swaps":                         {Data: []byte("Filename\t\t\t\tType\t\tSize\t\tUsed\t\tPriority\n/dev/dm-3                               partition\t1048572\t\t0\t\t-2\n/mnt/r/home/my\\040swap/file              file\t\t524284\t\t0\t\t-3\n")},
		"etc/crypttab":                       {Data: []byte("# <name> <device> <password> <options>\nhome UUID=8243a694-6cbb-4ff8-afb7-2dedcdbb036e none luks,discard\nswap /dev/labvg/swap /dev/urandom swap,cipher=aes-xts-plain64,size=512\n")},
		"etc/fstab":                          {Data: []byte("UUID=a022c6d3 / ext4 rw,relatime 0 1\n/dev/mapper/swap none swap defaults 0 0\n")},
		"usr/bin/mkinitcpio":                 {},
		"boot/grub/grub.cfg":                 {},
		"sys/firmware/efi/fw":                {},
		"usr/lib/grub/x86_64-efi/normal.mod": {},
		"etc/zfs/zpool.cache":                {},
		"sys/class/dmi/id/product_uuid":      {Data: []byte("4C4C4544-0042-3510-8051-B4C04F4E3732\n")},
	}
	return run, root
}

func probe577(t *testing.T) Stack {
	t.Helper()
	run, root := fakeMachine(t, "stack577")
	s, err := Probe(context.Background(), run, root, ProbeOptions{Loops: true})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestProbeFollowsLUKSInsideLogicalVolumesAndOnAPartition(t *testing.T) {
	s := probe577(t)
	root, ok := s.Device("labroot")
	if !ok || root.Kind != KindCrypt || root.FSType != "ext4" || !slices.Equal(root.Parents, []string{"labvg-root"}) {
		t.Fatalf("labroot = %+v", root)
	}
	if len(root.Mounts) != 1 || root.Mounts[0].Target != "/mnt/r" {
		t.Fatalf("labroot mounts = %+v", root.Mounts)
	}
	lv, _ := s.Device("labvg-root")
	if lv.Kind != KindLVM || lv.FSType != "crypto_LUKS" || !slices.Equal(lv.Parents, []string{"loop0p3"}) {
		t.Fatalf("labvg-root = %+v", lv)
	}
	home, _ := s.Device("labhome")
	if !slices.Equal(s.SwapFiles, []string{"/mnt/r/home/my swap/file"}) {
		t.Fatalf("swap files %q", s.SwapFiles)
	}
	if home.FSType != "btrfs" || !slices.Equal(s.DiskOf("labhome"), []string{"loop1"}) || !slices.Equal(home.Subvolumes, []Subvolume{{Path: "/projects"}}) {
		t.Fatalf("labhome = %+v on %v", home, s.DiskOf("labhome"))
	}
	if got := s.DiskOf("labroot"); !slices.Equal(got, []string{"loop0"}) {
		t.Fatalf("labroot lies on %v", got)
	}
}

func TestProbeRecordsPartitionsInBytes(t *testing.T) {
	s := probe577(t)
	p, _ := s.Device("loop0p3")
	if p.Kind != KindPart || p.Start != 208896*512 || p.PartN != 3 || p.PartUUID != "6f94d4ba-2def-4ae8-bc81-477000604911" {
		t.Fatalf("loop0p3 = %+v", p)
	}
	d, _ := s.Device("loop0")
	if d.Kind != KindDisk || d.PTType != "gpt" || d.LogSec != 512 || d.Size != 2<<30 {
		t.Fatalf("loop0 = %+v", d)
	}
}

func TestProbeMapsLogicalVolumesOntoTheirPhysicalVolume(t *testing.T) {
	s := probe577(t)
	if len(s.Groups) != 1 {
		t.Fatalf("groups = %+v", s.Groups)
	}
	g := s.Groups[0]
	if g.Name != "labvg" || g.ExtentSize != 4<<20 || len(g.PVs) != 1 || g.PVs[0].Device != "loop0p3" || g.PVs[0].PEStart != 1<<20 {
		t.Fatalf("group = %+v", g)
	}
	var root LogicalVolume
	for _, lv := range g.LVs {
		if lv.Name == "root" {
			root = lv
		}
	}
	want := Segment{Type: "linear", PV: "loop0p3", LVOff: 0, PVOff: 1<<20 + 132*(4<<20), Len: 838860800}
	if root.Device != "labvg-root" || len(root.Segments) != 1 || root.Segments[0] != want {
		t.Fatalf("root = %+v, want segment %+v", root, want)
	}
}

func TestProbeReadsTheLUKSHeaders(t *testing.T) {
	s := probe577(t)
	c, ok := s.Crypt("labvg-root")
	if !ok || c.Mapper != "labroot" || c.Type != "luks2" || c.DataOffset != 16<<20 || c.SectorSize != 512 || c.Cipher != "aes-xts-plain64" || c.KeyBits != 512 {
		t.Fatalf("crypt = %+v", c)
	}
	if c.UUID == "" {
		t.Fatal("crypt without UUID")
	}
	if len(s.Crypts) != 3 {
		t.Fatalf("crypts = %+v", s.Crypts)
	}
}

func TestProbeKnowsTheSystem(t *testing.T) {
	s := probe577(t)
	want := map[string]string{
		"linux.distro": "Arch Linux", "linux.id": "arch", "linux.bootloader": "grub",
		"linux.initramfs": "mkinitcpio", "firmware": "uefi", "linux.grub-efi": "x86_64-efi",
		"linux.zpool-cache": "etc/zfs/zpool.cache", "machine": "4c4c4544-0042-3510-8051-b4c04f4e3732",
	}
	for k, v := range want {
		if s.System[k] != v {
			t.Errorf("System[%s] = %q, want %q", k, s.System[k], v)
		}
	}
	if len(s.Crypttab) != 2 || s.Crypttab[0].RandomKey() || !s.Crypttab[1].RandomKey() {
		t.Fatalf("crypttab = %+v", s.Crypttab)
	}
	if len(s.Fstab) != 2 || s.Fstab[0].Target != "/" {
		t.Fatalf("fstab = %+v", s.Fstab)
	}
}

// Fedora and the RHEL family boot UEFI machines through the signed grub in
// the ESP, so the restore leaves it alone even with the EFI modules there.
func TestProbeKeepsTheEFIGrubOfFedoraAndItsRelatives(t *testing.T) {
	for _, release := range []string{"ID=fedora\n", "ID=\"rocky\"\nID_LIKE=\"rhel centos fedora\"\n"} {
		root := fstest.MapFS{
			"etc/os-release":                     {Data: []byte(release)},
			"boot/grub2/grub.cfg":                {},
			"usr/bin/dracut":                     {},
			"usr/lib/grub/x86_64-efi/kernel.img": {},
		}
		sys := probeSystem(root)
		if sys["linux.bootloader"] != "grub2" || sys["linux.grub-efi"] != "" {
			t.Errorf("%q: %v", release, sys)
		}
	}
	sys := probeSystem(fstest.MapFS{"etc/os-release": {Data: []byte("ID=arch\n")}, "usr/lib/grub/x86_64-efi/kernel.img": {}})
	if sys["linux.grub-efi"] != "x86_64-efi" {
		t.Errorf("arch: %v", sys)
	}
}

func TestParseSubvolumesNamesThemFromTheTopLevel(t *testing.T) {
	all := []byte(`ID 256 gen 40 top level 5 path <FS_TREE>/@
ID 257 gen 41 top level 256 path @/home/alice/my project
ID 258 gen 42 top level 256 path @/.snapshots/1/snapshot
ID 259 gen 43 top level 5 path <FS_TREE>/@data
`)
	ro := []byte("ID 258 gen 42 top level 256 path @/.snapshots/1/snapshot\n")
	got := parseSubvolumes(all, ro)
	want := []Subvolume{{Path: "/@"}, {Path: "/@/home/alice/my project"}, {Path: "/@/.snapshots/1/snapshot", ReadOnly: true}, {Path: "/@data"}}
	if !slices.Equal(got, want) {
		t.Fatalf("subvolumes %+v", got)
	}
}

func TestProbeLeavesLoopDevicesOutUnlessAsked(t *testing.T) {
	run, root := fakeMachine(t, "stack577")
	s, err := Probe(context.Background(), run, root, ProbeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Device("loop0"); ok {
		t.Fatal("loop0 listed")
	}
	if _, ok := s.Device("vda"); !ok {
		t.Fatal("vda missing")
	}
	if _, ok := s.Device("sr0"); ok {
		t.Fatal("the optical drive is listed")
	}
}

func TestSelectKeepsTheStackOfTheChosenDisks(t *testing.T) {
	s := probe577(t)
	sel, err := s.Select([]string{"loop0", "loop1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := sel.Device("vda1"); ok {
		t.Fatal("vda1 kept")
	}
	if _, ok := sel.Device("labhome"); !ok {
		t.Fatal("labhome lost")
	}
	if len(sel.Groups) != 1 || len(sel.Crypts) != 3 {
		t.Fatalf("groups %d, crypts %d", len(sel.Groups), len(sel.Crypts))
	}
	one, err := s.Select([]string{"loop1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(one.Groups) != 0 || len(one.Crypts) != 1 {
		t.Fatalf("loop1 alone: groups %d, crypts %d", len(one.Groups), len(one.Crypts))
	}
}

func TestSelectRefusesHalfAVolumeGroup(t *testing.T) {
	s := Stack{Devices: []Device{
		{Name: "sda", Kind: KindDisk}, {Name: "sdb", Kind: KindDisk},
		{Name: "sda1", Kind: KindPart, Parents: []string{"sda"}},
		{Name: "sdb1", Kind: KindPart, Parents: []string{"sdb"}},
		{Name: "vg-data", Kind: KindLVM, Parents: []string{"sda1", "sdb1"}},
	}}
	if _, err := s.Select([]string{"sda"}); err == nil || !strings.Contains(err.Error(), "sdb") {
		t.Fatalf("err = %v, want one that names sdb", err)
	}
	if _, err := s.Select([]string{"sda", "sdb"}); err != nil {
		t.Fatal(err)
	}
}

func TestParseCrypttabAndFstabSkipComments(t *testing.T) {
	ct := ParseCrypttab([]byte("# c\n\ncr UUID=1 /root/key luks,discard\nplain /dev/sdb2\n"))
	if len(ct) != 2 || ct[0].Name != "cr" || ct[0].Key != "/root/key" || !slices.Equal(ct[0].Options, []string{"luks", "discard"}) || ct[1].Key != "" {
		t.Fatalf("crypttab = %+v", ct)
	}
	ft := ParseFstab([]byte("# c\nLABEL=x /data xfs defaults 0 2\nbroken\n"))
	if len(ft) != 1 || ft[0].Spec != "LABEL=x" || ft[0].Type != "xfs" {
		t.Fatalf("fstab = %+v", ft)
	}
}

func probeZFSLab(t *testing.T) Stack {
	t.Helper()
	run, root := fakeMachine(t, "zfslab")
	s, err := Probe(context.Background(), run, root, ProbeOptions{Loops: true})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestProbeReadsAZFSPoolWithItsVdevsAndDatasets(t *testing.T) {
	s := probeZFSLab(t)
	if len(s.Pools) != 1 {
		t.Fatalf("pools = %+v", s.Pools)
	}
	p := s.Pools[0]
	want := []Vdev{{Type: "mirror", Devices: []string{"loop0p1", "loop1p1"}}, {Class: "log", Devices: []string{"loop2p1"}}}
	if p.Name != "labzfs" || p.GUID != "9207742028519461619" || !slices.EqualFunc(p.Vdevs, want, func(a, b Vdev) bool {
		return a.Class == b.Class && a.Type == b.Type && slices.Equal(a.Devices, b.Devices)
	}) {
		t.Fatalf("pool = %+v", p)
	}
	if p.Props["autotrim"] != "on" || p.Props["comment"] != "lab" || p.Props["cachefile"] != "" || p.Props["ashift"] != "" {
		t.Errorf("pool props = %v", p.Props)
	}
	byName := map[string]Dataset{}
	for _, ds := range p.Datasets {
		byName[ds.Name] = ds
	}
	if len(p.Datasets) != 7 || p.Datasets[0].Name != "labzfs" {
		t.Fatalf("datasets = %+v", p.Datasets)
	}
	if ds := byName["labzfs/home"]; ds.Props["compression"] != "zstd" || ds.Target != "/mnt/z/home" || ds.Mountpoint != "/mnt/z/home" {
		t.Errorf("home = %+v", ds)
	}
	if ds := byName["labzfs/legacy"]; ds.Mountpoint != "legacy" || ds.Target != "/mnt/legacy" {
		t.Errorf("legacy = %+v", ds)
	}
	if ds := byName["labzfs/secret"]; ds.Encryption != "aes-256-gcm" || ds.KeyFormat != "passphrase" {
		t.Errorf("secret = %+v", ds)
	}
	if ds := byName["labzfs/home/alice"]; ds.Encryption != "" {
		t.Errorf("alice is no encryption root: %+v", ds)
	}
	if ds := byName["labzfs/vol"]; ds.Type != "volume" || ds.VolSize != 64<<20 || ds.Target != "" {
		t.Errorf("vol = %+v", ds)
	}
	if ds := byName["labzfs/off"]; ds.Target != "" {
		t.Errorf("off is not mounted: %+v", ds)
	}
}

func TestProbeLeavesZFSVolumesOutOfTheDisks(t *testing.T) {
	s := probeZFSLab(t)
	for _, d := range s.Disks() {
		if strings.HasPrefix(d.Name, "zd") {
			t.Errorf("%s listed as a disk", d.Name)
		}
	}
}

func TestDatasetsOfAPoolUnderAnAltrootKeepTheirOwnMountpoints(t *testing.T) {
	list := []byte("rpool\tfilesystem\t/mnt/zsrc\t-\toff\tnone\t-\n" +
		"rpool/ROOT/debian\tfilesystem\t/mnt/zsrc\t-\toff\tnone\t-\n" +
		"rpool/home\tfilesystem\t/mnt/zsrc/home\t-\toff\tnone\t-\n" +
		"rpool/legacy\tfilesystem\tlegacy\t-\toff\tnone\t-\n")
	local := []byte("rpool/ROOT/debian\tmountpoint\t/mnt/zsrc\nrpool/home\tmountpoint\t/mnt/zsrc/home\nrpool\tcanmount\toff\n")
	mounts := map[string]string{"rpool/ROOT/debian": "/mnt/zsrc", "rpool/home": "/mnt/zsrc/home", "rpool/legacy": "/srv/legacy"}
	got := map[string]Dataset{}
	for _, ds := range parseDatasets(list, local, mounts, "/mnt/zsrc") {
		got[ds.Name] = ds
	}
	for name, want := range map[string][2]string{
		"rpool/ROOT/debian": {"/", "/"}, "rpool/home": {"/home", "/home"}, "rpool/legacy": {"legacy", "/srv/legacy"},
	} {
		ds := got[name]
		if ds.Mountpoint != want[0] || ds.Target != want[1] {
			t.Errorf("%s: mountpoint %q at %q, want %q at %q", name, ds.Mountpoint, ds.Target, want[0], want[1])
		}
	}
	if p := got["rpool/home"].Props["mountpoint"]; p != "/home" {
		t.Errorf("rpool/home is created with mountpoint=%s", p)
	}
	if got["rpool"].Target != "" || got["rpool"].Props["canmount"] != "off" {
		t.Errorf("rpool = %+v", got["rpool"])
	}
}

func TestPoolPropertiesTellTheAltroot(t *testing.T) {
	b := []byte("altroot\t/mnt/zsrc\tlocal\nguid\t42\t-\ncomment\tx\tlocal\n")
	guid, props := parsePoolProps(b)
	if guid != "42" || props["comment"] != "x" || props["altroot"] != "" {
		t.Fatalf("guid %s, props %v", guid, props)
	}
	if got := poolAltroot(b); got != "/mnt/zsrc" {
		t.Fatalf("altroot %q", got)
	}
	if got := poolAltroot([]byte("altroot\t-\tdefault\n")); got != "" {
		t.Fatalf("altroot %q without one", got)
	}
}

func TestOtherHardwareComparesTheMachinesWhenBothAreKnown(t *testing.T) {
	s := Stack{System: map[string]string{"machine": "4c4c4544-0042-3510-8051-b4c04f4e3732"}}
	for _, c := range []struct {
		machine string
		want    bool
	}{
		{"4C4C4544-0042-3510-8051-B4C04F4E3732", false},
		{"0d1f6a3e-6f53-4c8e-9a51-2b3c4d5e6f70", true},
		{"", false},
	} {
		if got := OtherHardware(s, c.machine); got != c.want {
			t.Errorf("OtherHardware(%q) = %v, want %v", c.machine, got, c.want)
		}
	}
	if OtherHardware(Stack{}, "0d1f6a3e-6f53-4c8e-9a51-2b3c4d5e6f70") {
		t.Error("an image without a machine counts as other hardware")
	}
}

func TestProbeTellsARemovableDisk(t *testing.T) {
	devs, err := parseLsblk([]byte(`{"blockdevices":[{"name":"sdb","type":"disk","size":8,"rm":true},{"name":"sdc","type":"disk","size":8,"hotplug":true},{"name":"sda","type":"disk","size":8}]}`), ProbeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(devs) != 3 || !devs[0].Removable || !devs[1].Removable || devs[2].Removable {
		t.Fatalf("devices = %+v", devs)
	}
}

func TestProbeAsksBlkidAboutAMountedDeviceUdevHasNotRead(t *testing.T) {
	machine, root := fakeMachine(t, "md")
	var asked []string
	run := func(ctx context.Context, name string, args ...string) ([]byte, error) {
		switch name {
		case "lsblk":
			b, err := machine(ctx, name, args...)
			return bytes.ReplaceAll(b, []byte(`"fstype": "ext4", "uuid": "c0ffee00-1111-4222-8333-444455556666", "label": "labmd"`), []byte(`"fstype": null, "uuid": null, "label": null`)), err
		case "blkid":
			asked = append(asked, strings.Join(args, " "))
			return []byte("DEVNAME=/dev/md127\nUUID=c0ffee00-1111-4222-8333-444455556666\nLABEL=labmd\nTYPE=ext4\n"), nil
		}
		return machine(ctx, name, args...)
	}
	s, err := Probe(context.Background(), run, root, ProbeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	md, _ := s.Device("md127")
	if md.FSType != "ext4" || md.UUID != "c0ffee00-1111-4222-8333-444455556666" || md.Label != "labmd" {
		t.Errorf("md127 = %+v", md)
	}
	if !slices.Equal(asked, []string{"-p -o export /dev/md127"}) {
		t.Errorf("blkid was asked %q, want only about the mounted device without a type", asked)
	}
}

func TestProbeReadsAnArrayWithItsMembersInTheirRoles(t *testing.T) {
	run, root := fakeMachine(t, "md")
	s, err := Probe(context.Background(), run, root, ProbeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	md, ok := s.Device("md127")
	if !ok || md.Kind != KindRaid || !slices.Equal(md.Parents, []string{"vda1", "vdb1"}) {
		t.Fatalf("md127 = %+v", md)
	}
	want := Array{Device: "md127", Name: "lab:0", UUID: "5d9a0b8e:3c1f2a77:9e410c2b:7a1d6f30", Level: "raid1", Metadata: "1.2", Devices: 2, Members: []string{"vda1", "vdb1"}}
	if len(s.Arrays) != 1 || !reflect.DeepEqual(s.Arrays[0], want) {
		t.Fatalf("arrays = %+v", s.Arrays)
	}
	if a, ok := s.ArrayOf("vdb1"); !ok || a.Device != "md127" {
		t.Errorf("vdb1 belongs to %+v", a)
	}
	p := PlanSet(s)
	if p.Mode != ModeFiles || len(p.Files) != 1 || p.Files[0].Device != "md127" {
		t.Errorf("plan = %+v", p)
	}
	if sel, err := s.Select([]string{"vda", "vdb"}); err != nil || len(sel.Arrays) != 1 {
		t.Errorf("the set of both disks keeps arrays %+v: %v", sel.Arrays, err)
	}
	if _, err := s.Select([]string{"vda"}); err == nil {
		t.Error("a set of one disk of the array is let through")
	}
	d := &Disk{stack: s, plan: p}
	if member, _ := s.Device("vda1"); !d.inFiles(member) {
		t.Error("file mode keeps the blocks of a member whose array it backs up as files")
	}
}
