package diskimage_test

import (
	"context"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/diskimagetest"
)

const testSegment = 64 << 10

func TestMain(m *testing.M) {
	restore := diskimage.SetMinSegmentForTest(testSegment)
	code := m.Run()
	restore()
	os.Exit(code)
}

type testPart struct {
	first, last int64
	typ         [16]byte
	name        string
}

var (
	typeBasicData = [16]byte{0xA2, 0xA0, 0xD0, 0xEB, 0xE5, 0xB9, 0x33, 0x44, 0x87, 0xC0, 0x68, 0xB6, 0xB7, 0x26, 0x99, 0xC7}
	typeESP       = [16]byte{0x28, 0x73, 0x2A, 0xC1, 0x1F, 0xF8, 0xD2, 0x11, 0xBA, 0x4B, 0x00, 0xA0, 0xC9, 0x3E, 0xC9, 0x3B}
	typeRecovery  = [16]byte{0xA4, 0xBB, 0x94, 0xDE, 0xD1, 0x06, 0x40, 0x4D, 0xA1, 0x6A, 0xBF, 0xD5, 0x01, 0x79, 0xD6, 0xAC}
)

// writeGPT lays a protective MBR and both GPT copies onto img for a disk of
// size bytes with 512-byte sectors.
func writeGPT(t *testing.T, img []byte, parts []testPart) {
	t.Helper()
	const sector = 512
	size := int64(len(img))
	last := size/sector - 1
	img[446+4] = 0xEE
	binary.LittleEndian.PutUint32(img[446+8:], 1)
	binary.LittleEndian.PutUint32(img[446+12:], uint32(last)) //nolint:gosec // G115: test disks are a few MiB
	img[510], img[511] = 0x55, 0xAA

	entries := make([]byte, 128*128)
	for i, p := range parts {
		e := entries[i*128:]
		copy(e, p.typ[:])
		for j := range 16 {
			e[16+j] = byte(i*16 + j + 1)
		}
		le64(e[32:], p.first)
		le64(e[40:], p.last)
		for j, c := range utf16.Encode([]rune(p.name)) {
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

// testDisk is an image on disk with the ranges its file system uses.
type testDisk struct {
	path string
	data []byte
	used []diskimage.Range
	id   diskimage.Identity
}

// newTestDisk builds a GPT disk of size bytes with an ESP and a data
// partition, fills the partitions with a pattern and marks part of them used.
func newTestDisk(t *testing.T, dir, serial string, size int) *testDisk {
	t.Helper()
	img := make([]byte, size)
	sectors := int64(size / 512)
	parts := []testPart{
		{first: 2048, last: 2048 + 255, typ: typeESP, name: "EFI system partition"},
		{first: 2048 + 256, last: sectors - 34 - 1, typ: typeBasicData, name: "Basic data partition"},
	}
	writeGPT(t, img, parts)
	for i := 2048 * 512; i < int(sectors-34)*512; i++ {
		img[i] = byte(i*7 + i/4096) //nolint:gosec // G115: a pattern, wrapping is fine
	}
	d := &testDisk{
		path: filepath.Join(dir, serial+".img"),
		data: img,
		id:   diskimage.Identity{Serial: serial, Model: "Test Disk", Sector: 512},
	}
	d.used = []diskimage.Range{
		{Off: 2048 * 512, Len: 256 * 512},
		{Off: (2048 + 256) * 512, Len: int64(size / 4)},
		{Off: int64(size / 2), Len: 3 * testSegment / 2},
	}
	d.save(t)
	return d
}

// newRecoveryDisk is newTestDisk with a recovery partition of 256 KiB at the
// end of the disk, behind the data partition, used in full.
func newRecoveryDisk(t *testing.T, dir, serial string, size int) *testDisk {
	t.Helper()
	d := newTestDisk(t, dir, serial, size)
	sectors := int64(size / 512)
	recFirst := sectors - 34 - 512
	clear(d.data[:34*512])
	clear(d.data[len(d.data)-33*512:])
	writeGPT(t, d.data, []testPart{
		{first: 2048, last: 2048 + 255, typ: typeESP, name: "EFI system partition"},
		{first: 2048 + 256, last: recFirst - 1, typ: typeBasicData, name: "Basic data partition"},
		{first: recFirst, last: sectors - 34 - 1, typ: typeRecovery, name: "Recovery"},
	})
	d.used = append(d.used, diskimage.Range{Off: recFirst * 512, Len: 512 * 512})
	d.save(t)
	return d
}

func (d *testDisk) save(t *testing.T) {
	t.Helper()
	if err := os.WriteFile(d.path, d.data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// view is the disk as an image stores it: the used ranges and the table
// regions as they are, everything else zero.
func (d *testDisk) view() []byte {
	out := make([]byte, len(d.data))
	keep := append(slices.Clone(d.used), diskimage.Range{Off: 0, Len: 34 * 512}, diskimage.Range{Off: int64(len(d.data)) - 33*512, Len: 33 * 512})
	for _, r := range keep {
		copy(out[r.Off:r.Off+r.Len], d.data[r.Off:r.Off+r.Len])
	}
	return out
}

func (d *testDisk) image() diskimage.ImageFile {
	return diskimage.ImageFile{Path: d.path, Identity: d.id, Used: d.used}
}

// segments puts the segments of one disk of a snapshot back together.
func segments(t *testing.T, s *diskimagetest.Snap, key string, size int) []byte {
	t.Helper()
	out := make([]byte, size)
	n := 0
	for rel, file := range s.Files {
		name, ok := strings.CutPrefix(rel, key+"/seg/")
		if !ok {
			continue
		}
		var idx int
		if _, err := fmt.Sscanf(name[strings.LastIndex(name, "/")+1:], "%d", &idx); err != nil {
			t.Fatal(err)
		}
		copy(out[idx*testSegment:], file.Content())
		n++
	}
	if want := (size + testSegment - 1) / testSegment; n != want {
		t.Fatalf("snapshot holds %d segments of %s, want %d", n, key, want)
	}
	return out
}

// newRepoRun takes one image of imgs into a new repository.
func newRepoRun(t *testing.T, imgs ...diskimage.ImageFile) *diskimagetest.Repo {
	t.Helper()
	src := diskimage.ImageSource{Images: imgs}
	ids, err := src.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	repo := diskimagetest.NewRepo()
	dir := t.TempDir()
	_, err = diskimage.Backup(context.Background(), diskimage.BackupOptions{
		SetID: "1", Source: src, Disks: ids, Repo: repo,
		StageDir: filepath.Join(dir, "stage"), CacheDir: filepath.Join(dir, "cache"),
	})
	if err != nil {
		t.Fatal(err)
	}
	return repo
}
