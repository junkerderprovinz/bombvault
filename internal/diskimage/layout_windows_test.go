package diskimage

import (
	"encoding/binary"
	"errors"
	"testing"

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

func TestLayoutGUIDReadsTheDiskGUIDOrTheMBRSignature(t *testing.T) {
	gpt := make([]byte, 48)
	binary.LittleEndian.PutUint32(gpt[0:], 1)
	copy(gpt[8:], guidBytes(t, "11111111-2222-3333-4444-555555555555"))
	if got := layoutGUID(gpt); got != "11111111-2222-3333-4444-555555555555" {
		t.Fatalf("gpt: %s", got)
	}
	mbr := make([]byte, 48)
	binary.LittleEndian.PutUint32(mbr[8:], 0xdeadbeef)
	if got := layoutGUID(mbr); got != "DEADBEEF" {
		t.Fatalf("mbr: %s", got)
	}
}

func TestDynamicDisksAndStoragePoolsAreRefused(t *testing.T) {
	for _, typ := range []string{typeLDMMetadata, typeStorageSpaces, "0x42"} {
		err := checkSupported([]Partition{{Type: typ}})
		var u unsupportedError
		if !errors.As(err, &u) {
			t.Fatalf("%s: got %v", typ, err)
		}
	}
	if err := checkSupported([]Partition{{Type: typeESP}, {Type: typeRecovery}}); err != nil {
		t.Fatal(err)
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

func TestTheProductNameOfWindows11SaysEleven(t *testing.T) {
	if got := productName("Windows 10 Enterprise Evaluation", 26100); got != "Windows 11 Enterprise Evaluation" {
		t.Errorf("build 26100: %q", got)
	}
	if got := productName("Windows 10 Pro", 19045); got != "Windows 10 Pro" {
		t.Errorf("build 19045: %q", got)
	}
}

func TestAPartitionIsNamedByWhereItIsMounted(t *testing.T) {
	for _, c := range []struct {
		mounts []string
		want   string
	}{
		{[]string{`C:\`}, "C:"},
		{[]string{`D:\Games\`, `E:\`}, "E:"},
		{[]string{`D:\Games\`}, `D:\Games`},
		{nil, ""},
	} {
		p := part{vol: &volume{fs: "ntfs", mounts: c.mounts}}
		classify(&p, "")
		if p.Mount != c.want {
			t.Errorf("%q: got %q, want %q", c.mounts, p.Mount, c.want)
		}
	}
}
