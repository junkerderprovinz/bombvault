package diskimage

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
)

var le = binary.LittleEndian

// i64 reads a little-endian offset, length or cluster number, fields that
// stay far below 1<<63 and use -1 to mark a hole.
func i64(b []byte) int64 { return int64(le.Uint64(b)) } //nolint:gosec // G115: signed on purpose, see above

func putI64(b []byte, v int64) { le.PutUint64(b, uint64(v)) } //nolint:gosec // G115: cluster numbers are never negative

// GPT partition types of disks a block image of one disk can't hold.
const (
	typeLDMMetadata   = "5808C8AA-7E8F-42E0-85D2-E1E90434CFB3"
	typeLDMData       = "AF9B60A0-1431-4F62-BC68-3311714A69AD"
	typeStorageSpaces = "E75CAF8F-F680-4CEE-AFA3-B001E56EFC2D"
)

// layoutGUID reads the disk GUID, or the MBR signature, from the head of a
// DRIVE_LAYOUT_INFORMATION_EX, in the form ReadLayout gives it.
func layoutGUID(b []byte) string {
	if len(b) < 24 {
		return ""
	}
	switch le.Uint32(b[0:4]) {
	case 0:
		return fmt.Sprintf("%08X", le.Uint32(b[8:12]))
	case 1:
		return guidString(b[8:24])
	}
	return ""
}

// unsupportedError says why a disk cannot be imaged at all.
type unsupportedError string

func errUnsupported(reason string) error { return unsupportedError(reason) }

func (e unsupportedError) Error() string { return string(e) }

// checkSupported refuses the layouts a block image of one disk can't hold.
func checkSupported(parts []Partition) error {
	for _, p := range parts {
		switch p.Type {
		case typeLDMMetadata, typeLDMData, "0x42":
			return errUnsupported("this disk is a dynamic disk, and BombVault can only image basic disks")
		case typeStorageSpaces:
			return errUnsupported("this disk belongs to a storage pool, and BombVault can't image Storage Spaces")
		}
	}
	return nil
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
