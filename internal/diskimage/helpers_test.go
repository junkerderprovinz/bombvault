package diskimage_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/diskimagetest"
)

const testSegment = 64 << 10

func TestMain(m *testing.M) {
	restore := diskimage.SetMinSegmentForTest(testSegment)
	restoreChunk := diskimage.SetCloneChunkForTest(256 << 10)
	code := m.Run()
	restoreChunk()
	restore()
	os.Exit(code)
}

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
	parts := []diskimagetest.Part{
		{First: 2048, Last: 2048 + 255, Type: diskimagetest.TypeESP, Name: "EFI system partition"},
		{First: 2048 + 256, Last: sectors - 34 - 1, Type: diskimagetest.TypeBasicData, Name: "Basic data partition"},
	}
	diskimagetest.WriteGPT(img, parts)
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
	diskimagetest.WriteGPT(d.data, []diskimagetest.Part{
		{First: 2048, Last: 2048 + 255, Type: diskimagetest.TypeESP, Name: "EFI system partition"},
		{First: 2048 + 256, Last: recFirst - 1, Type: diskimagetest.TypeBasicData, Name: "Basic data partition"},
		{First: recFirst, Last: sectors - 34 - 1, Type: diskimagetest.TypeRecovery, Name: "Recovery"},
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
