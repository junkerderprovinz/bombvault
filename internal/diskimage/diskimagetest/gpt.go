package diskimagetest

import (
	"encoding/binary"
	"hash/crc32"
	"unicode/utf16"
)

// Part is a partition of a disk WriteGPT lays out, by its first and last
// 512-byte sector.
type Part struct {
	First, Last int64
	Type        [16]byte
	Name        string
}

// Partition type GUIDs as a GPT stores them.
var (
	TypeBasicData = [16]byte{0xA2, 0xA0, 0xD0, 0xEB, 0xE5, 0xB9, 0x33, 0x44, 0x87, 0xC0, 0x68, 0xB6, 0xB7, 0x26, 0x99, 0xC7}
	TypeESP       = [16]byte{0x28, 0x73, 0x2A, 0xC1, 0x1F, 0xF8, 0xD2, 0x11, 0xBA, 0x4B, 0x00, 0xA0, 0xC9, 0x3E, 0xC9, 0x3B}
	TypeRecovery  = [16]byte{0xA4, 0xBB, 0x94, 0xDE, 0xD1, 0x06, 0x40, 0x4D, 0xA1, 0x6A, 0xBF, 0xD5, 0x01, 0x79, 0xD6, 0xAC}
	TypeLinux     = [16]byte{0xAF, 0x3D, 0xC6, 0x0F, 0x83, 0x84, 0x72, 0x47, 0x8E, 0x79, 0x3D, 0x69, 0xD8, 0x47, 0x7D, 0xE4}
	TypeLinuxSwap = [16]byte{0x6D, 0xFD, 0x57, 0x06, 0xAB, 0xA4, 0xC4, 0x43, 0x84, 0xE5, 0x09, 0x33, 0xC8, 0x4B, 0x4F, 0x4F}
)

// WriteGPT lays a protective MBR and both GPT copies onto img, a disk with
// 512-byte sectors.
func WriteGPT(img []byte, parts []Part) {
	const sector = 512
	size := int64(len(img))
	last := size/sector - 1
	img[446+4] = 0xEE
	binary.LittleEndian.PutUint32(img[446+8:], 1)
	binary.LittleEndian.PutUint32(img[446+12:], uint32(last)) //nolint:gosec // G115: test disks are small
	img[510], img[511] = 0x55, 0xAA

	entries := make([]byte, 128*128)
	for i, p := range parts {
		e := entries[i*128:]
		copy(e, p.Type[:])
		for j := range 16 {
			e[16+j] = byte(i*16 + j + 1)
		}
		le64(e[32:], p.First)
		le64(e[40:], p.Last)
		for j, c := range utf16.Encode([]rune(p.Name)) {
			binary.LittleEndian.PutUint16(e[56+2*j:], c)
		}
	}
	header := func(my, alt, entryLBA int64) []byte {
		h := make([]byte, sector)
		copy(h, "EFI PART")
		binary.LittleEndian.PutUint32(h[8:], 0x00010000)
		binary.LittleEndian.PutUint32(h[12:], 92)
		le64(h[24:], my)
		le64(h[32:], alt)
		binary.LittleEndian.PutUint64(h[40:], 34)
		le64(h[48:], last-33)
		copy(h[56:], []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16})
		le64(h[72:], entryLBA)
		binary.LittleEndian.PutUint32(h[80:], 128)
		binary.LittleEndian.PutUint32(h[84:], 128)
		binary.LittleEndian.PutUint32(h[88:], crc32.ChecksumIEEE(entries))
		binary.LittleEndian.PutUint32(h[16:], crc32.ChecksumIEEE(h[:92]))
		return h
	}
	copy(img[sector:], header(1, last, 2))
	copy(img[2*sector:], entries)
	copy(img[(last-32)*sector:], entries)
	copy(img[last*sector:], header(last, 1, last-32))
}

func le64(b []byte, v int64) { binary.LittleEndian.PutUint64(b, uint64(v)) } //nolint:gosec // G115: test offsets are small and positive
