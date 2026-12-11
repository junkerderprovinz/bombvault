package diskimage

import (
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"unicode/utf16"
)

// fatVolume is a FAT12, FAT16 or FAT32 file system read far enough to find
// files by their path, which is what the check of an ESP needs.
type fatVolume struct {
	r        io.ReaderAt
	bits     int
	cluster  int64 // bytes per cluster
	fat      int64 // offset of the first FAT
	root     int64 // offset of the fixed root folder of FAT12 and FAT16
	rootLen  int64
	rootClus uint32 // first cluster of the root folder of FAT32
	data     int64  // offset of cluster 2
	clusters uint32
}

var errNoFAT = errors.New("the partition holds no FAT file system")

func openFAT(r io.ReaderAt, off, size int64) (*fatVolume, error) {
	b := make([]byte, 512)
	if _, err := r.ReadAt(b, off); err != nil {
		return nil, err
	}
	bps := int64(binary.LittleEndian.Uint16(b[11:]))
	spc := int64(b[13])
	reserved := int64(binary.LittleEndian.Uint16(b[14:]))
	fats := int64(b[16])
	rootEnts := int64(binary.LittleEndian.Uint16(b[17:]))
	total := int64(binary.LittleEndian.Uint16(b[19:]))
	if total == 0 {
		total = int64(binary.LittleEndian.Uint32(b[32:]))
	}
	fatLen := int64(binary.LittleEndian.Uint16(b[22:]))
	if fatLen == 0 {
		fatLen = int64(binary.LittleEndian.Uint32(b[36:]))
	}
	if b[510] != 0x55 || b[511] != 0xAA || bps < 512 || bps > 4096 || bps&(bps-1) != 0 ||
		spc == 0 || spc&(spc-1) != 0 || reserved == 0 || fats == 0 || fatLen == 0 || total*bps > size {
		return nil, errNoFAT
	}
	rootSectors := (rootEnts*32 + bps - 1) / bps
	first := reserved + fats*fatLen + rootSectors
	if first >= total {
		return nil, errNoFAT
	}
	v := &fatVolume{
		r: r, cluster: spc * bps, fat: off + reserved*bps,
		root: off + (reserved+fats*fatLen)*bps, rootLen: rootSectors * bps,
		data: off + first*bps, clusters: uint32((total - first) / spc), //nolint:gosec // G115: bounded by a 32-bit sector count
	}
	switch {
	case v.clusters < 4085:
		v.bits = 12
	case v.clusters < 65525:
		v.bits = 16
	default:
		v.bits, v.rootClus = 32, binary.LittleEndian.Uint32(b[44:])
	}
	return v, nil
}

// next is the cluster after c in its chain, 0 at the end.
func (v *fatVolume) next(c uint32) (uint32, error) {
	var b [4]byte
	switch v.bits {
	case 12:
		if _, err := v.r.ReadAt(b[:2], v.fat+int64(c)+int64(c/2)); err != nil {
			return 0, err
		}
		n := uint32(binary.LittleEndian.Uint16(b[:2]))
		if c%2 == 1 {
			n >>= 4
		}
		n &= 0xFFF
		if n >= 0xFF8 {
			return 0, nil
		}
		return n, nil
	case 16:
		if _, err := v.r.ReadAt(b[:2], v.fat+int64(c)*2); err != nil {
			return 0, err
		}
		if n := uint32(binary.LittleEndian.Uint16(b[:2])); n < 0xFFF8 {
			return n, nil
		}
		return 0, nil
	}
	if _, err := v.r.ReadAt(b[:], v.fat+int64(c)*4); err != nil {
		return 0, err
	}
	if n := binary.LittleEndian.Uint32(b[:]) & 0x0FFFFFFF; n < 0x0FFFFFF8 {
		return n, nil
	}
	return 0, nil
}

// folder reads the folder that starts at cluster c, or the fixed root folder
// of FAT12 and FAT16 when c is 0.
func (v *fatVolume) folder(c uint32) ([]byte, error) {
	if c == 0 && v.bits != 32 {
		b := make([]byte, v.rootLen)
		_, err := v.r.ReadAt(b, v.root)
		return b, err
	}
	if c == 0 {
		c = v.rootClus
	}
	var out []byte
	for steps := uint32(0); c >= 2; steps++ {
		if c >= v.clusters+2 || steps > v.clusters {
			return nil, errors.New("a FAT folder runs off its volume")
		}
		b := make([]byte, v.cluster)
		if _, err := v.r.ReadAt(b, v.data+int64(c-2)*v.cluster); err != nil {
			return nil, err
		}
		out = append(out, b...)
		var err error
		if c, err = v.next(c); err != nil {
			return nil, err
		}
	}
	return out, nil
}

type fatEntry struct {
	short, long string
	first       uint32
	size        int64
	dir         bool
}

func (e fatEntry) name() string { return cmp.Or(e.long, e.short) }

// is reports whether name is the entry's long or short name, case ignored.
func (e fatEntry) is(name string) bool {
	return strings.EqualFold(name, e.short) || (e.long != "" && strings.EqualFold(name, e.long))
}

// entries reads the files and folders of the folder that starts at cluster
// c, each with its short and, where it has one, its long name.
func (v *fatVolume) entries(c uint32) ([]fatEntry, error) {
	b, err := v.folder(c)
	if err != nil {
		return nil, err
	}
	var out []fatEntry
	var long []uint16
	for i := 0; i+32 <= len(b); i += 32 {
		e := b[i : i+32]
		switch {
		case e[0] == 0:
			return out, nil
		case e[0] == 0xE5:
			long = nil
			continue
		case e[11] == 0x0F:
			var part []uint16
			for _, at := range []int{1, 3, 5, 7, 9, 14, 16, 18, 20, 22, 24, 28, 30} {
				part = append(part, binary.LittleEndian.Uint16(e[at:]))
			}
			if e[0]&0x40 != 0 {
				long = nil
			}
			long = append(part, long...)
			continue
		case e[11]&0x08 != 0:
			long = nil
			continue
		}
		base, ext := strings.TrimRight(string(e[:8]), " "), strings.TrimRight(string(e[8:11]), " ")
		// Windows keeps an all lower-case name as a short one with these flags.
		if e[12]&0x08 != 0 {
			base = strings.ToLower(base)
		}
		if e[12]&0x10 != 0 {
			ext = strings.ToLower(ext)
		}
		f := fatEntry{short: base, dir: e[11]&0x10 != 0}
		if ext != "" {
			f.short += "." + ext
		}
		if long != nil {
			if end := indexUnit(long); end >= 0 {
				long = long[:end]
			}
			f.long = string(utf16.Decode(long))
		}
		long = nil
		f.first = uint32(binary.LittleEndian.Uint16(e[26:]))
		f.size = int64(binary.LittleEndian.Uint32(e[28:]))
		if v.bits == 32 {
			f.first |= uint32(binary.LittleEndian.Uint16(e[20:])) << 16
		}
		out = append(out, f)
	}
	return out, nil
}

// lookup finds name in the folder that starts at cluster c, by its long or
// its short name, case ignored.
func (v *fatVolume) lookup(c uint32, name string) (uint32, bool, error) {
	entries, err := v.entries(c)
	if err != nil {
		return 0, false, err
	}
	for _, e := range entries {
		if e.is(name) {
			return e.first, true, nil
		}
	}
	return 0, false, nil
}

func indexUnit(units []uint16) int {
	for i, u := range units {
		if u == 0 || u == 0xFFFF {
			return i
		}
	}
	return -1
}

// exists reports whether the volume holds a file or folder at the
// slash-separated path p.
func (v *fatVolume) exists(p string) (bool, error) {
	var c uint32
	for _, name := range strings.Split(strings.Trim(p, "/"), "/") {
		next, ok, err := v.lookup(c, name)
		if err != nil || !ok {
			return false, err
		}
		c = next
	}
	return true, nil
}

// list returns the names in the folder at the slash-separated path p, long
// names where there are any.
func (v *fatVolume) list(p string) ([]string, error) {
	var c uint32
	for _, name := range strings.Split(strings.Trim(p, "/"), "/") {
		if name == "" {
			continue
		}
		next, ok, err := v.lookup(c, name)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("%s: %w", p, fs.ErrNotExist)
		}
		c = next
	}
	entries, err := v.entries(c)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.short == "." || e.short == ".." {
			continue
		}
		names = append(names, e.name())
	}
	return names, nil
}
