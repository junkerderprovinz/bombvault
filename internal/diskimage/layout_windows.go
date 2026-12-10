package diskimage

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"
)

var le = binary.LittleEndian

// i64 reads a little-endian offset, length or cluster number, fields that
// stay far below 1<<63 and use -1 to mark a hole.
func i64(b []byte) int64 { return int64(le.Uint64(b)) } //nolint:gosec // G115: signed on purpose, see above

func putI64(b []byte, v int64) { le.PutUint64(b, uint64(v)) } //nolint:gosec // G115: cluster numbers are never negative

const (
	partitionStyleMBR = 0
	partitionStyleGPT = 1
)

// GPT partition types that decide a role or refuse a disk.
const (
	gptESP           = "c12a7328-f81f-11d2-ba4b-00a0c93ec93b"
	gptMSR           = "e3c9e316-0b5c-4db8-817d-f92df00215ae"
	gptWinRE         = "de94bba4-06d1-4d40-a16a-bfd50179d6ac"
	gptLDMMetadata   = "5808c8aa-7e8f-42e0-85d2-e1e90434cfb3"
	gptLDMData       = "af9b60a0-1431-4f62-bc68-3311714a69ad"
	gptStorageSpaces = "e75caf8f-f680-4cee-afa3-b001e56efc2d"
	gptBIOSBoot      = "21686148-6449-6e6f-744e-656564454649"
	gptLinuxSwap     = "0657fd6d-a4ab-43c4-84e5-0933c84b4f4f"
)

// guidString formats a GUID as it is stored on disk, mixed endian, in the
// lower-case form the layout uses.
func guidString(b []byte) string {
	return fmt.Sprintf("%08x-%04x-%04x-%x-%x", le.Uint32(b[0:4]), le.Uint16(b[4:6]), le.Uint16(b[6:8]), b[8:10], b[10:16])
}

// driveLayout is IOCTL_DISK_GET_DRIVE_LAYOUT_EX parsed.
type driveLayout struct {
	scheme     string
	guid       string
	partitions []Partition
}

// parseDriveLayout reads a DRIVE_LAYOUT_INFORMATION_EX. Entries Windows
// keeps for unused MBR slots carry no length and are dropped.
func parseDriveLayout(b []byte) (driveLayout, error) {
	const head, entry = 48, 144
	if len(b) < head {
		return driveLayout{}, errors.New("drive layout too short")
	}
	style := le.Uint32(b[0:4])
	count := int(le.Uint32(b[4:8]))
	if len(b) < head+count*entry {
		return driveLayout{}, fmt.Errorf("drive layout holds %d bytes for %d partitions", len(b), count)
	}
	var d driveLayout
	switch style {
	case partitionStyleMBR:
		d.scheme = "mbr"
		d.guid = fmt.Sprintf("%08x", le.Uint32(b[8:12]))
	case partitionStyleGPT:
		d.scheme = "gpt"
		d.guid = guidString(b[8:24])
	default:
		return driveLayout{}, errUnsupported("the disk has no partition table")
	}
	for i := range count {
		e := b[head+i*entry : head+(i+1)*entry]
		p := Partition{
			Start: i64(e[8:16]),
			Size:  i64(e[16:24]),
			Index: int(le.Uint32(e[24:28])),
		}
		if p.Size == 0 {
			continue
		}
		u := e[32:]
		if style == partitionStyleGPT {
			p.Type = guidString(u[0:16])
			p.GUID = guidString(u[16:32])
			p.Attrs = le.Uint64(u[32:40])
			p.Name = utf16String(u[40:112])
		} else {
			p.Type = fmt.Sprintf("0x%02x", u[0])
			if u[1] != 0 {
				p.Attrs = 0x80
			}
		}
		d.partitions = append(d.partitions, p)
	}
	slices.SortFunc(d.partitions, func(a, b Partition) int { return int(a.Start - b.Start) })
	return d, nil
}

func utf16String(b []byte) string {
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = le.Uint16(b[2*i:])
	}
	if i := slices.Index(u, 0); i >= 0 {
		u = u[:i]
	}
	return string(utf16.Decode(u))
}

// unsupportedError says why a disk cannot be imaged at all.
type unsupportedError string

func errUnsupported(reason string) error { return unsupportedError(reason) }

func (e unsupportedError) Error() string { return string(e) }

// checkSupported refuses the layouts a block image of one disk cannot hold.
func checkSupported(d driveLayout) error {
	for _, p := range d.partitions {
		switch p.Type {
		case gptLDMMetadata, gptLDMData, "0x42":
			return errUnsupported("this disk is a dynamic disk, and BombVault can only image basic disks")
		case gptStorageSpaces:
			return errUnsupported("this disk belongs to a storage pool, and BombVault can't image Storage Spaces")
		}
	}
	return nil
}

// role gives the partition's role from its type, before the volumes on it
// are known.
func role(p Partition) string {
	switch p.Type {
	case gptESP, "0xef":
		return RoleESP
	case gptMSR:
		return RoleMSR
	case gptWinRE, "0x27":
		return RoleRecovery
	case gptBIOSBoot:
		return RoleBIOSBoot
	case gptLinuxSwap, "0x82":
		return RoleSwap
	}
	return RoleData
}

// headTail returns where the raw partition table regions of a disk lie: for
// GPT the protective MBR, header and entries at the start and the entries
// and backup header at the end, for MBR the first MiB.
func headTail(scheme string, size int64, sector int, gptHeader []byte) (head, tail int64) {
	if scheme != "gpt" {
		return min(1<<20, size), 0
	}
	entries, entrySize := int64(128), int64(128)
	if len(gptHeader) >= 92 && bytes.Equal(gptHeader[:8], []byte("EFI PART")) {
		entries, entrySize = int64(le.Uint32(gptHeader[80:84])), int64(le.Uint32(gptHeader[84:88]))
	}
	s := int64(sector)
	table := (entries*entrySize + s - 1) / s * s
	return 2*s + table, s + table
}

// busName names a STORAGE_BUS_TYPE.
func busName(t uint32) string {
	names := map[uint32]string{
		0x1: "scsi", 0x2: "atapi", 0x3: "ata", 0x4: "1394", 0x6: "fibre", 0x7: "usb",
		0x8: "raid", 0x9: "iscsi", 0xa: "sas", 0xb: "sata", 0xc: "sd", 0xd: "mmc",
		0xe: "virtual", 0xf: "vhd", 0x10: "spaces", 0x11: "nvme", 0x12: "scm", 0x13: "ufs",
	}
	if n, ok := names[t]; ok {
		return n
	}
	return "unknown"
}

// parseDeviceDescriptor reads serial, model and bus from a
// STORAGE_DEVICE_DESCRIPTOR.
func parseDeviceDescriptor(b []byte) (serial, model, bus string) {
	if len(b) < 36 {
		return "", "", "unknown"
	}
	at := func(off uint32) string {
		if off == 0 || int(off) >= len(b) {
			return ""
		}
		s := b[off:]
		if i := bytes.IndexByte(s, 0); i >= 0 {
			s = s[:i]
		}
		return strings.TrimSpace(string(s))
	}
	vendor, product := at(le.Uint32(b[12:16])), at(le.Uint32(b[16:20]))
	model = strings.TrimSpace(vendor + " " + product)
	return at(le.Uint32(b[24:28])), model, busName(le.Uint32(b[28:32]))
}

// diskExtent is one piece of a volume on a disk.
type diskExtent struct {
	disk  int
	start int64
	size  int64
}

func parseDiskExtents(b []byte) []diskExtent {
	if len(b) < 8 {
		return nil
	}
	n := int(le.Uint32(b[0:4]))
	var out []diskExtent
	for i := 0; i < n && 8+(i+1)*24 <= len(b); i++ {
		e := b[8+i*24:]
		out = append(out, diskExtent{disk: int(le.Uint32(e[0:4])), start: i64(e[8:16]), size: i64(e[16:24])})
	}
	return out
}

// bootSectorFS reads the file system and its serial off a volume's first
// sector. BitLocker hides the file system behind its own signature.
func bootSectorFS(b []byte) (fs, serial string, bitlocker bool) {
	if len(b) < 512 {
		return "", "", false
	}
	oem := string(b[3:11])
	switch {
	case oem == "-FVE-FS-":
		return "", "", true
	case oem == "NTFS    ":
		return "ntfs", fmt.Sprintf("%016X", le.Uint64(b[0x48:0x50])), false
	case oem == "EXFAT   ":
		return "exfat", fmt.Sprintf("%08X", le.Uint32(b[0x64:0x68])), false
	case oem == "ReFS\x00\x00\x00\x00":
		return "refs", "", false
	case string(b[0x52:0x5a]) == "FAT32   ":
		s := le.Uint32(b[0x43:0x47])
		return "vfat", fmt.Sprintf("%04X-%04X", s>>16, s&0xffff), false
	case string(b[0x36:0x3b]) == "FAT16" || string(b[0x36:0x3b]) == "FAT12":
		s := le.Uint32(b[0x27:0x2b])
		return "vfat", fmt.Sprintf("%04X-%04X", s>>16, s&0xffff), false
	}
	return "", "", false
}

// fsName maps what GetVolumeInformation calls a file system to the names
// the layout uses.
func fsName(s string) string {
	switch strings.ToUpper(s) {
	case "FAT", "FAT32":
		return "vfat"
	case "":
		return ""
	}
	return strings.ToLower(s)
}
