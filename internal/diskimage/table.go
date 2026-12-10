package diskimage

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"strings"
	"unicode/utf16"
)

// Partition table schemes a Layout reports.
const (
	SchemeGPT = "gpt"
	SchemeMBR = "mbr"
	SchemeRaw = "raw"
)

const mbrHead = 1 << 20

// GPT partition type GUIDs the restore and the role guess know.
const (
	typeESP       = "C12A7328-F81F-11D2-BA4B-00A0C93EC93B"
	typeMSR       = "E3C9E316-0B5C-4DB8-817D-F92DF00215AE"
	typeRecovery  = "DE94BBA4-06D1-4D40-A16A-BFD50179D6AC"
	typeBIOSBoot  = "21686148-6449-6E6F-744E-656564454649"
	typeLinuxSwap = "0657FD6D-A4AB-43C4-84E5-0933C84B4F4F"
)

// ReadLayout reads the partition table of a disk and fills in Head, Tail,
// Scheme and Partitions. Roles are guessed from the partition types; a
// source that knows which partition holds the running system sets that one
// to RoleSystem itself.
func ReadLayout(r io.ReaderAt, id Identity) (Layout, error) {
	if id.Sector <= 0 {
		id.Sector = 512
	}
	l := Layout{Identity: id}
	sector := int64(id.Sector)
	lba1 := make([]byte, 2*sector)
	if _, err := r.ReadAt(lba1, 0); err != nil {
		return Layout{}, fmt.Errorf("read partition table: %w", err)
	}
	if t, err := parseGPTHeader(lba1[sector:], id.Sector); err == nil {
		head := make([]byte, t.headLen())
		if _, err := r.ReadAt(head, 0); err != nil {
			return Layout{}, fmt.Errorf("read partition table: %w", err)
		}
		if t, err = parseGPT(head, id.Sector); err != nil {
			return Layout{}, err
		}
		tail := make([]byte, t.tailLen())
		if _, err := r.ReadAt(tail, id.Size-int64(len(tail))); err != nil {
			return Layout{}, fmt.Errorf("read backup partition table: %w", err)
		}
		l.Scheme, l.Head, l.Tail = SchemeGPT, head, tail
		l.Identity.GUID = t.diskGUID()
		l.Partitions = t.partitions()
		return l, nil
	}
	head := make([]byte, min(mbrHead, id.Size))
	if _, err := r.ReadAt(head, 0); err != nil {
		return Layout{}, fmt.Errorf("read partition table: %w", err)
	}
	l.Head = head
	if head[510] == 0x55 && head[511] == 0xAA {
		l.Scheme = SchemeMBR
		l.Identity.GUID = fmt.Sprintf("%08X", binary.LittleEndian.Uint32(head[440:]))
		for i := range 4 {
			e := head[446+16*i:]
			start, count := int64(binary.LittleEndian.Uint32(e[8:])), int64(binary.LittleEndian.Uint32(e[12:]))
			if e[4] == 0 || count == 0 {
				continue
			}
			p := Partition{Index: i + 1, Start: start * sector, Size: count * sector, Type: fmt.Sprintf("0x%02X", e[4]), Role: RoleData}
			switch e[4] {
			case 0xEF:
				p.Role = RoleESP
			case 0x82:
				p.Role = RoleSwap
			case 0x27:
				p.Role = RoleRecovery
			}
			l.Partitions = append(l.Partitions, p)
		}
		return l, nil
	}
	l.Scheme = SchemeRaw
	return l, nil
}

// gptTable is a GPT read from the head of a disk: the primary header and the
// partition entry array.
type gptTable struct {
	sector  int
	header  []byte
	entries []byte
}

func (t *gptTable) entryLBA() int64   { return get64(t.header[72:]) }
func (t *gptTable) numEntries() int   { return int(binary.LittleEndian.Uint32(t.header[80:])) }
func (t *gptTable) entrySize() int    { return int(binary.LittleEndian.Uint32(t.header[84:])) }
func (t *gptTable) entryBytes() int64 { return int64(t.numEntries() * t.entrySize()) }
func (t *gptTable) entrySectors() int64 {
	return (t.entryBytes() + int64(t.sector) - 1) / int64(t.sector)
}
func (t *gptTable) headLen() int64 { return (t.entryLBA() + t.entrySectors()) * int64(t.sector) }
func (t *gptTable) tailLen() int64 { return (t.entrySectors() + 1) * int64(t.sector) }

func (t *gptTable) diskGUID() string { return guidString(t.header[56:72]) }

func parseGPTHeader(b []byte, sector int) (*gptTable, error) {
	if len(b) < 92 || !bytes.Equal(b[:8], []byte("EFI PART")) {
		return nil, errors.New("no GPT header")
	}
	size := binary.LittleEndian.Uint32(b[12:])
	if size < 92 || int(size) > len(b) {
		return nil, errors.New("GPT header has a bad size")
	}
	h := bytes.Clone(b[:sector])
	want := binary.LittleEndian.Uint32(h[16:])
	binary.LittleEndian.PutUint32(h[16:], 0)
	if crc32.ChecksumIEEE(h[:size]) != want {
		return nil, errors.New("GPT header checksum does not match")
	}
	binary.LittleEndian.PutUint32(h[16:], want)
	t := &gptTable{sector: sector, header: h}
	if t.entrySize() < 128 || t.numEntries() <= 0 || t.numEntries() > 1024 || t.entryLBA() < 2 || t.entryLBA() > 64 {
		return nil, errors.New("GPT header describes an odd partition array")
	}
	return t, nil
}

// parseGPT reads the GPT out of head, which holds the disk from LBA 0 to the
// end of the partition array.
func parseGPT(head []byte, sector int) (*gptTable, error) {
	if len(head) < 2*sector {
		return nil, errors.New("partition table cut short")
	}
	t, err := parseGPTHeader(head[sector:2*sector], sector)
	if err != nil {
		return nil, err
	}
	off := t.entryLBA() * int64(sector)
	if int64(len(head)) < off+t.entryBytes() {
		return nil, errors.New("GPT partition array cut short")
	}
	t.entries = bytes.Clone(head[off : off+t.entryBytes()])
	if crc32.ChecksumIEEE(t.entries) != binary.LittleEndian.Uint32(t.header[88:]) {
		return nil, errors.New("GPT partition array checksum does not match")
	}
	return t, nil
}

func (t *gptTable) entry(i int) []byte { return t.entries[i*t.entrySize() : (i+1)*t.entrySize()] }

func (t *gptTable) span(i int) (first, last int64) {
	e := t.entry(i)
	return get64(e[32:]), get64(e[40:])
}

func (t *gptTable) used(i int) bool { return !allZero(t.entry(i)[:16]) }

func (t *gptTable) partitions() []Partition {
	var out []Partition
	sector := int64(t.sector)
	for i := range t.numEntries() {
		if !t.used(i) {
			continue
		}
		e := t.entry(i)
		first, last := t.span(i)
		name := make([]uint16, 0, 36)
		for j := 56; j+1 < min(128, len(e)); j += 2 {
			c := binary.LittleEndian.Uint16(e[j:])
			if c == 0 {
				break
			}
			name = append(name, c)
		}
		p := Partition{
			Index: i + 1,
			Start: first * sector,
			Size:  (last - first + 1) * sector,
			Type:  guidString(e[:16]),
			GUID:  guidString(e[16:32]),
			Name:  string(utf16.Decode(name)),
			Attrs: binary.LittleEndian.Uint64(e[48:]),
			Role:  RoleData,
		}
		switch p.Type {
		case typeESP:
			p.Role = RoleESP
		case typeMSR:
			p.Role = RoleMSR
		case typeRecovery:
			p.Role = RoleRecovery
		case typeBIOSBoot:
			p.Role = RoleBIOSBoot
		case typeLinuxSwap:
			p.Role = RoleSwap
		}
		out = append(out, p)
	}
	return out
}

func (t *gptTable) setSpan(i int, first, last int64) {
	e := t.entry(i)
	set64(e[32:], first)
	set64(e[40:], last)
}

// render lays the table out for a disk of size bytes: head is the disk's
// start from LBA 0 with the protective MBR, the primary header and the array,
// tail the array and the backup header that end the disk. base supplies the
// bytes of the head the table does not own, such as boot code.
func (t *gptTable) render(base []byte, size int64) (head, tail []byte) {
	sector := int64(t.sector)
	last := size/sector - 1
	arr := make([]byte, t.entrySectors()*sector)
	copy(arr, t.entries)

	h := bytes.Clone(t.header)
	set64(h[32:], last)
	set64(h[48:], last-t.entrySectors()-1)
	binary.LittleEndian.PutUint32(h[88:], crc32.ChecksumIEEE(t.entries))
	b := bytes.Clone(h)
	set64(b[24:], last)
	binary.LittleEndian.PutUint64(b[32:], 1)
	set64(b[72:], last-t.entrySectors())
	sealHeader(h)
	sealHeader(b)

	head = bytes.Clone(base[:t.headLen()])
	if head[510] == 0x55 && head[511] == 0xAA && head[450] == 0xEE {
		binary.LittleEndian.PutUint32(head[458:], uint32(min(last, 0xFFFFFFFF))) //nolint:gosec // G115: capped to 32 bits on the line itself
	}
	copy(head[sector:], h)
	copy(head[t.entryLBA()*sector:], arr)
	tail = append(arr, b...)
	return head, tail
}

func sealHeader(h []byte) {
	size := binary.LittleEndian.Uint32(h[12:])
	binary.LittleEndian.PutUint32(h[16:], 0)
	binary.LittleEndian.PutUint32(h[16:], crc32.ChecksumIEEE(h[:size]))
}

// guidString formats a GUID stored the mixed-endian way GPT stores it.
func guidString(b []byte) string {
	return strings.ToUpper(fmt.Sprintf("%08x-%04x-%04x-%x-%x",
		binary.LittleEndian.Uint32(b[0:]), binary.LittleEndian.Uint16(b[4:]), binary.LittleEndian.Uint16(b[6:]), b[8:10], b[10:16]))
}

func allZero(b []byte) bool {
	for _, c := range b {
		if c != 0 {
			return false
		}
	}
	return true
}
