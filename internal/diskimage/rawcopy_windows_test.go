package diskimage

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

func fat32Boot(size int) []byte {
	b := make([]byte, size)
	copy(b[3:], "MSDOS5.0")
	binary.LittleEndian.PutUint16(b[0x0b:], 512)
	binary.LittleEndian.PutUint16(b[0x0e:], 32)
	b[0x10] = 2
	binary.LittleEndian.PutUint32(b[0x24:], 8)
	copy(b[0x52:], "FAT32   ")
	b[510], b[511] = 0x55, 0xaa
	return b
}

func TestFATRegionCoversReservedSectorsAndBothFATs(t *testing.T) {
	if got := fatRegion(fat32Boot(512)); got != (32+2*8)*512 {
		t.Fatalf("got %d", got)
	}
	if got := fatRegion(make([]byte, 512)); got != 0 {
		t.Fatalf("a blank sector got %d", got)
	}
}

// changingDisk changes one byte of the FAT region on the first reads, as a
// firmware or Windows writing the ESP would.
type changingDisk struct {
	data    []byte
	changes int
	reads   int
}

func (d *changingDisk) ReadAt(p []byte, off int64) (int, error) {
	d.reads++
	if d.changes > 0 && d.reads%3 == 0 {
		d.data[1024]++
		d.changes--
	}
	return copy(p, d.data[off:]), nil
}

type memTarget struct{ b []byte }

func (m *memTarget) WriteAt(p []byte, off int64) (int, error) {
	if need := int(off) + len(p); need > len(m.b) {
		m.b = append(m.b, make([]byte, need-len(m.b))...)
	}
	return copy(m.b[off:], p), nil
}

func TestCopyStableCopiesAQuietPartition(t *testing.T) {
	disk := &changingDisk{data: fat32Boot(1 << 20)}
	disk.data[500000] = 7
	var out memTarget
	if err := copyStable(disk, 0, int64(len(disk.data)), &out); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.b, disk.data) {
		t.Fatal("copy differs")
	}
}

func TestCopyStableStartsOverWhenTheFATChanges(t *testing.T) {
	disk := &changingDisk{data: fat32Boot(1 << 20), changes: 1}
	var out memTarget
	if err := copyStable(disk, 0, int64(len(disk.data)), &out); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.b, disk.data) {
		t.Fatal("copy differs from the settled partition")
	}
}

func TestCopyStableGivesUpOnAPartitionThatNeverSettles(t *testing.T) {
	disk := &changingDisk{data: fat32Boot(1 << 20), changes: 1000}
	var out memTarget
	if err := copyStable(disk, 0, int64(len(disk.data)), &out); !errors.Is(err, errKeptChanging) {
		t.Fatalf("got %v", err)
	}
}
