package linuxdisk

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// The images are 64 MiB file systems from mkfs.ext4 with a few files written
// and one removed; the .domain files are what partclone.ext4 -D made of each.
var ext4Fixtures = []string{"ext4a", "ext4b", "ext4c", "ext4d"}

func loadGz(t *testing.T, name string) []byte {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name)) //nolint:gosec // G304: a fixture
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // read only
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if _, err := b.ReadFrom(zr); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func loadDomain(t *testing.T, name string) []Range {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name)) //nolint:gosec // G304: a fixture
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // read only
	rs, err := ParseDomain(f)
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

func total(rs []Range) int64 {
	var n int64
	for _, r := range rs {
		n += r.Len
	}
	return n
}

// covers tells whether every byte of want lies inside got.
func covers(got, want []Range) (Range, bool) {
	for _, w := range want {
		off := w.Off
		for off < w.Off+w.Len {
			found := false
			for _, g := range got {
				if off >= g.Off && off < g.Off+g.Len {
					off = g.Off + g.Len
					found = true
					break
				}
			}
			if !found {
				return Range{Off: off, Len: w.Off + w.Len - off}, false
			}
		}
	}
	return Range{}, true
}

func TestExt4UsedCoversEveryBlockPartcloneCopies(t *testing.T) {
	for _, name := range ext4Fixtures {
		t.Run(name, func(t *testing.T) {
			img := loadGz(t, name+".img.gz")
			want := loadDomain(t, name+".domain")
			got, err := Ext4Used(bytes.NewReader(img))
			if err != nil {
				t.Fatal(err)
			}
			if miss, ok := covers(got, want); !ok {
				t.Fatalf("misses %+v that partclone copies", miss)
			}
			// Metadata of groups whose bitmap was never written is all it
			// may add.
			if extra := total(got) - total(want); extra > int64(len(img))/50 {
				t.Fatalf("lists %d bytes more than partclone's %d", extra, total(want))
			}
		})
	}
}

func TestExt4UsedRangesAreSortedAndInside(t *testing.T) {
	img := loadGz(t, "ext4b.img.gz")
	got, err := Ext4Used(bytes.NewReader(img))
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range got {
		if r.Len <= 0 || r.Off+r.Len > int64(len(img)) {
			t.Fatalf("range %d %+v outside the file system", i, r)
		}
		if i > 0 && r.Off <= got[i-1].Off+got[i-1].Len {
			t.Fatalf("range %d %+v overlaps or touches %+v", i, r, got[i-1])
		}
	}
}

// journalStart finds the journal superblock's s_start field of the image.
func journalStart(t *testing.T, img []byte) int {
	t.Helper()
	r := bytes.NewReader(img)
	sb, err := readExt4Super(r)
	if err != nil {
		t.Fatal(err)
	}
	gds, err := readExt4Groups(r, sb, (sb.blocks-sb.firstDataBlock+sb.blocksPerGroup-1)/sb.blocksPerGroup)
	if err != nil {
		t.Fatal(err)
	}
	off := gds[0].inodeTable*sb.blockSize + 7*sb.inodeSize
	ext := img[off+40+12:]
	start := uint64(binary.LittleEndian.Uint16(ext[6:]))<<32 | uint64(binary.LittleEndian.Uint32(ext[8:]))
	return int(start*sb.blockSize) + 28 //nolint:gosec // G115: a small fixture
}

func setRecover(img []byte) {
	f := binary.LittleEndian.Uint32(img[1024+96:])
	binary.LittleEndian.PutUint32(img[1024+96:], f|ext4IncompatRecover)
}

func TestExt4UsedRefusesAJournalWithTransactions(t *testing.T) {
	img := loadGz(t, "ext4d.img.gz")
	setRecover(img)
	binary.BigEndian.PutUint32(img[journalStart(t, img):], 1)
	if _, err := Ext4Used(bytes.NewReader(img)); !errors.Is(err, ErrNeedsRecovery) {
		t.Fatalf("err = %v, want ErrNeedsRecovery", err)
	}
}

func TestExt4UsedReadsAFrozenSnapshotWithAnEmptyJournal(t *testing.T) {
	img := loadGz(t, "ext4d.img.gz")
	setRecover(img)
	if binary.BigEndian.Uint32(img[journalStart(t, img):]) != 0 {
		t.Fatal("the fixture's journal is not empty")
	}
	if _, err := Ext4Used(bytes.NewReader(img)); err != nil {
		t.Fatal(err)
	}
}

func TestExt4UsedRefusesSomethingElse(t *testing.T) {
	if _, err := Ext4Used(bytes.NewReader(make([]byte, 8192))); err == nil {
		t.Fatal("a zeroed device passed as ext4")
	}
}

func TestExt4UsedRefusesABlockSizeShiftedOutOfRange(t *testing.T) {
	img := loadGz(t, "ext4a.img.gz")
	binary.LittleEndian.PutUint32(img[1024+24:], 60)
	if _, err := Ext4Used(bytes.NewReader(img)); err == nil {
		t.Fatal("a block size of zero passed")
	}
}
