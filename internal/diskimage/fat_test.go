package diskimage_test

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// fatBuilder lays out a FAT16 volume of 4 MiB with 512-byte clusters and
// one cluster per folder or file.
type fatBuilder struct {
	img  []byte
	next uint16
}

const (
	fatSectors  = 8192
	fatSize     = 32
	fatRootEnts = 512
	fatData     = 1 + 2*fatSize + fatRootEnts*32/512
)

func newFAT16() *fatBuilder {
	b := &fatBuilder{img: make([]byte, fatSectors*512), next: 2}
	boot := b.img
	copy(boot[3:], "MSDOS5.0")
	binary.LittleEndian.PutUint16(boot[11:], 512)
	boot[13] = 1
	binary.LittleEndian.PutUint16(boot[14:], 1)
	boot[16] = 2
	binary.LittleEndian.PutUint16(boot[17:], fatRootEnts)
	binary.LittleEndian.PutUint16(boot[19:], fatSectors)
	binary.LittleEndian.PutUint16(boot[22:], fatSize)
	boot[510], boot[511] = 0x55, 0xAA
	return b
}

func (b *fatBuilder) cluster(c uint16) []byte {
	off := (fatData + int(c) - 2) * 512
	return b.img[off : off+512]
}

// alloc takes the next cluster and marks it as the end of its chain in both
// FATs.
func (b *fatBuilder) alloc() uint16 {
	c := b.next
	b.next++
	for i := range 2 {
		binary.LittleEndian.PutUint16(b.img[(1+i*fatSize)*512+int(c)*2:], 0xFFFF)
	}
	return c
}

// add writes an entry for name into dir, the root when dir is 0, with long
// name entries in front when long is set.
func (b *fatBuilder) add(dir uint16, short, long string, isDir bool, data []byte) uint16 {
	area := b.img[(1+2*fatSize)*512 : fatData*512]
	if dir != 0 {
		area = b.cluster(dir)
	}
	slot := 0
	for area[slot*32] != 0 {
		slot++
	}
	name := []byte(strings.Repeat(" ", 11))
	base, ext, _ := strings.Cut(short, ".")
	copy(name, base)
	copy(name[8:], ext)
	if long != "" {
		var sum byte
		for _, c := range name {
			sum = (sum&1)<<7 + sum>>1 + c
		}
		units := append(utf16.Encode([]rune(long)), 0)
		for len(units)%13 != 0 {
			units = append(units, 0xFFFF)
		}
		n := len(units) / 13
		for i := n; i >= 1; i-- {
			e := area[slot*32 : slot*32+32]
			e[0] = byte(i) //nolint:gosec // G115: a name of a few long entries
			if i == n {
				e[0] |= 0x40
			}
			e[11], e[13] = 0x0F, sum
			part := units[(i-1)*13 : i*13]
			for k, at := range []int{1, 3, 5, 7, 9, 14, 16, 18, 20, 22, 24, 28, 30} {
				binary.LittleEndian.PutUint16(e[at:], part[k])
			}
			slot++
		}
	}
	c := b.alloc()
	e := area[slot*32 : slot*32+32]
	copy(e, name)
	if isDir {
		e[11] = 0x10
	} else {
		e[11] = 0x20
		binary.LittleEndian.PutUint32(e[28:], uint32(len(data))) //nolint:gosec // G115: test files are a few bytes
		copy(b.cluster(c), data)
	}
	binary.LittleEndian.PutUint16(e[26:], c)
	return c
}

// windowsESP is an ESP with the boot manager and, when bcd is set, its store.
func windowsESP(bcd bool) []byte {
	b := newFAT16()
	efi := b.add(0, "EFI", "", true, nil)
	ms := b.add(efi, "MICROS~1", "Microsoft", true, nil)
	boot := b.add(ms, "BOOT", "Boot", true, nil)
	b.add(boot, "BOOTMGFW.EFI", "bootmgfw.efi", false, []byte("MZ"))
	if bcd {
		b.add(boot, "BCD", "", false, []byte("regf"))
	}
	return b.img
}

func TestAFATVolumeFindsFilesByTheirLongAndShortNames(t *testing.T) {
	img := windowsESP(true)
	for p, want := range map[string]bool{
		"EFI/Microsoft/Boot/bootmgfw.efi": true,
		"efi/MICROS~1/boot/BCD":           true,
		"EFI/Microsoft/Boot/missing.efi":  false,
		"EFI/Boot/bootx64.efi":            false,
	} {
		got, err := diskimage.FATHas(bytes.NewReader(img), 0, int64(len(img)), p)
		if err != nil || got != want {
			t.Errorf("%s: %v, %v, want %v", p, got, err, want)
		}
	}
}

func TestAPartitionWithoutFATIsNotReadAsOne(t *testing.T) {
	if _, err := diskimage.FATHas(bytes.NewReader(make([]byte, 1<<20)), 0, 1<<20, "EFI"); err == nil {
		t.Error("an empty partition opened as FAT")
	}
}
