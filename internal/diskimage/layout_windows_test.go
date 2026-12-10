package diskimage

import (
	"encoding/binary"
	"errors"
	"testing"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// guidBytes is the on-disk form of a GUID written as text.
func guidBytes(t *testing.T, s string) []byte {
	t.Helper()
	g, err := windows.GUIDFromString("{" + s + "}")
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 16)
	binary.LittleEndian.PutUint32(b[0:], g.Data1)
	binary.LittleEndian.PutUint16(b[4:], g.Data2)
	binary.LittleEndian.PutUint16(b[6:], g.Data3)
	copy(b[8:], g.Data4[:])
	return b
}

type gptEntry struct {
	start, size uint64
	number      uint32
	typ, id     string
	attrs       uint64
	name        string
}

func gptLayout(t *testing.T, disk string, entries ...gptEntry) []byte {
	b := make([]byte, 48+144*len(entries))
	binary.LittleEndian.PutUint32(b[0:], partitionStyleGPT)
	binary.LittleEndian.PutUint32(b[4:], uint32(len(entries))) //nolint:gosec // G115: a few test entries
	copy(b[8:], guidBytes(t, disk))
	for i, e := range entries {
		p := b[48+144*i:]
		binary.LittleEndian.PutUint32(p[0:], partitionStyleGPT)
		binary.LittleEndian.PutUint64(p[8:], e.start)
		binary.LittleEndian.PutUint64(p[16:], e.size)
		binary.LittleEndian.PutUint32(p[24:], e.number)
		copy(p[32:], guidBytes(t, e.typ))
		copy(p[48:], guidBytes(t, e.id))
		binary.LittleEndian.PutUint64(p[64:], e.attrs)
		for j, c := range utf16.Encode([]rune(e.name)) {
			binary.LittleEndian.PutUint16(p[72+2*j:], c)
		}
	}
	return b
}

func TestParseDriveLayoutReadsAGPTDisk(t *testing.T) {
	b := gptLayout(t, "11111111-2222-3333-4444-555555555555",
		gptEntry{start: 1 << 20, size: 100 << 20, number: 1, typ: gptESP, id: "aaaaaaaa-0000-0000-0000-000000000001", attrs: 0x8000000000000001, name: "EFI system partition"},
		gptEntry{start: 101 << 20, size: 16 << 20, number: 2, typ: gptMSR, id: "aaaaaaaa-0000-0000-0000-000000000002", name: "Microsoft reserved partition"},
	)
	d, err := parseDriveLayout(b)
	if err != nil {
		t.Fatal(err)
	}
	if d.scheme != "gpt" || d.guid != "11111111-2222-3333-4444-555555555555" {
		t.Fatalf("scheme %q guid %q", d.scheme, d.guid)
	}
	if len(d.partitions) != 2 {
		t.Fatalf("got %d partitions", len(d.partitions))
	}
	esp := d.partitions[0]
	if esp.Index != 1 || esp.Start != 1<<20 || esp.Size != 100<<20 || esp.Type != gptESP ||
		esp.GUID != "aaaaaaaa-0000-0000-0000-000000000001" || esp.Attrs != 0x8000000000000001 || esp.Name != "EFI system partition" {
		t.Fatalf("esp %+v", esp)
	}
	if role(esp) != RoleESP || role(d.partitions[1]) != RoleMSR {
		t.Fatalf("roles %s %s", role(esp), role(d.partitions[1]))
	}
}

func TestParseDriveLayoutDropsEmptyMBRSlots(t *testing.T) {
	b := make([]byte, 48+144*4)
	binary.LittleEndian.PutUint32(b[0:], partitionStyleMBR)
	binary.LittleEndian.PutUint32(b[4:], 4)
	binary.LittleEndian.PutUint32(b[8:], 0xdeadbeef)
	p := b[48:]
	binary.LittleEndian.PutUint64(p[8:], 1<<20)
	binary.LittleEndian.PutUint64(p[16:], 500<<20)
	binary.LittleEndian.PutUint32(p[24:], 1)
	p[32], p[33] = 0x07, 1
	d, err := parseDriveLayout(b)
	if err != nil {
		t.Fatal(err)
	}
	if d.scheme != "mbr" || d.guid != "deadbeef" || len(d.partitions) != 1 {
		t.Fatalf("%+v", d)
	}
	if got := d.partitions[0]; got.Type != "0x07" || got.Attrs != 0x80 {
		t.Fatalf("%+v", got)
	}
}

func TestDynamicDisksAndStoragePoolsAreRefused(t *testing.T) {
	for _, typ := range []string{gptLDMMetadata, gptStorageSpaces, "0x42"} {
		err := checkSupported(driveLayout{partitions: []Partition{{Type: typ}}})
		var u unsupportedError
		if !errors.As(err, &u) {
			t.Fatalf("%s: got %v", typ, err)
		}
	}
	if err := checkSupported(driveLayout{partitions: []Partition{{Type: gptESP}, {Type: gptWinRE}}}); err != nil {
		t.Fatal(err)
	}
}

func TestHeadTailFollowTheGPTHeader(t *testing.T) {
	hdr := make([]byte, 92)
	copy(hdr, "EFI PART")
	binary.LittleEndian.PutUint32(hdr[80:], 128)
	binary.LittleEndian.PutUint32(hdr[84:], 128)
	if h, tl := headTail("gpt", 1<<30, 512, hdr); h != 34*512 || tl != 33*512 {
		t.Fatalf("512: head %d tail %d", h, tl)
	}
	if h, tl := headTail("gpt", 1<<30, 4096, hdr); h != 6*4096 || tl != 5*4096 {
		t.Fatalf("4096: head %d tail %d", h, tl)
	}
	if h, tl := headTail("mbr", 1<<30, 512, nil); h != 1<<20 || tl != 0 {
		t.Fatalf("mbr: head %d tail %d", h, tl)
	}
}

func TestBootSectorTellsFileSystemsApart(t *testing.T) {
	sector := func(f func(b []byte)) []byte {
		b := make([]byte, 512)
		f(b)
		return b
	}
	ntfs := sector(func(b []byte) {
		copy(b[3:], "NTFS    ")
		binary.LittleEndian.PutUint64(b[0x48:], 0x0123456789abcdef)
	})
	fat := sector(func(b []byte) {
		copy(b[3:], "MSDOS5.0")
		copy(b[0x52:], "FAT32   ")
		binary.LittleEndian.PutUint32(b[0x43:], 0x1234abcd)
	})
	fve := sector(func(b []byte) { copy(b[3:], "-FVE-FS-") })
	if fs, s, bl := bootSectorFS(ntfs); fs != "ntfs" || s != "0123456789ABCDEF" || bl {
		t.Fatalf("ntfs: %s %s %v", fs, s, bl)
	}
	if fs, s, _ := bootSectorFS(fat); fs != "vfat" || s != "1234-ABCD" {
		t.Fatalf("fat: %s %s", fs, s)
	}
	if _, _, bl := bootSectorFS(fve); !bl {
		t.Fatal("bitlocker not seen")
	}
}

func TestDeviceDescriptorGivesSerialModelAndBus(t *testing.T) {
	b := make([]byte, 128)
	binary.LittleEndian.PutUint32(b[12:], 40)
	binary.LittleEndian.PutUint32(b[16:], 50)
	binary.LittleEndian.PutUint32(b[24:], 80)
	binary.LittleEndian.PutUint32(b[28:], 0x11)
	copy(b[40:], "Samsung\x00")
	copy(b[50:], "SSD 990 PRO 2TB\x00")
	copy(b[80:], "  S7KHNJ0X123456  \x00")
	serial, model, bus := parseDeviceDescriptor(b)
	if serial != "S7KHNJ0X123456" || model != "Samsung SSD 990 PRO 2TB" || bus != "nvme" {
		t.Fatalf("%q %q %q", serial, model, bus)
	}
}

func TestADiskIsKnownByItsTableIDOrItsSerial(t *testing.T) {
	a := Identity{Serial: "S1", Model: "M", GUID: "g1", Size: 100}
	if !sameDisk(a, Identity{Serial: "other", GUID: "G1", Size: 100}) {
		t.Fatal("same table ID not matched")
	}
	if sameDisk(a, Identity{Serial: "S1", Model: "M", GUID: "g2", Size: 100}) {
		t.Fatal("a different table ID matched")
	}
	if !sameDisk(Identity{Serial: "S1", Model: "M", Size: 100}, Identity{Serial: "S1", Model: "M", GUID: "g9", Size: 100}) {
		t.Fatal("serial and model not matched on a blank disk")
	}
	if sameDisk(a, Identity{Serial: "S1", Model: "M", GUID: "g1", Size: 200}) {
		t.Fatal("a disk of another size matched")
	}
}

func TestReAgentFactsFindTheRecoveryPartition(t *testing.T) {
	xml := `<?xml version='1.0' encoding='utf-8' standalone='yes'?>
<WindowsRE version="2.0">
  <WinreBCD id="{a1b2c3d4-0000-0000-0000-000000000000}"/>
  <WinreLocation path="\Recovery\WindowsRE" id="0" offset="135266304" guid="{00000000-0000-0000-0000-000000000000}"/>
  <InstallState state="1"/>
</WindowsRE>`
	parts := []Partition{{Index: 1, Start: 1 << 20}, {Index: 4, Start: 135266304}}
	f := reAgentFacts([]byte(xml), parts)
	if f["winre"] != "on" || f["winre.path"] != `\Recovery\WindowsRE` || f["winre.partition"] != "4" || f["winre.bcd"] != "{a1b2c3d4-0000-0000-0000-000000000000}" {
		t.Fatalf("%v", f)
	}
}

func TestInstanceIDComesFromTheInterfacePath(t *testing.T) {
	got := instanceID(`\\?\scsi#disk&ven_nvme&prod_samsung#4&2a1b&0&000000#{53f56307-b6bf-11d0-94f2-00a0c91efb8b}`)
	if got != `scsi\disk&ven_nvme&prod_samsung\4&2a1b&0&000000` {
		t.Fatal(got)
	}
}
