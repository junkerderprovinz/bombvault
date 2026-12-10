package diskimage_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/diskimagetest"
)

// ntfsVolume is the small NTFS volume go-ntfs tests itself with (Apache 2.0).
func ntfsVolume(t *testing.T) []byte {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "ntfs.img.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // opened for reading only
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestAnNTFSVolumeListsItsFilesAndReadsOne(t *testing.T) {
	img := ntfsVolume(t)
	v, err := diskimage.OpenVolume(bytes.NewReader(img), 0, int64(len(img)))
	if err != nil {
		t.Fatal(err)
	}
	var entries []diskimage.Entry
	if err := v.Walk(func(e diskimage.Entry) error { entries = append(entries, e); return nil }); err != nil {
		t.Fatal(err)
	}
	const file = "Folder A/Folder B/Hello world text document.txt"
	i := slices.IndexFunc(entries, func(e diskimage.Entry) bool { return e.Path == file })
	if i < 0 {
		t.Fatalf("%s is not among %v", file, entries)
	}
	if entries[i].Dir || entries[i].Size != 12 {
		t.Errorf("entry = %+v, want a file of 12 bytes", entries[i])
	}
	if j := slices.IndexFunc(entries, func(e diskimage.Entry) bool { return e.Path == "Folder A/Folder B" }); j < 0 || j > i || !entries[j].Dir {
		t.Errorf("the folder is missing or listed after its file")
	}
	for _, e := range entries {
		if e.Path[0] == '$' || bytes.ContainsRune([]byte(e.Path), ':') {
			t.Errorf("listed %s, a file of NTFS itself or a stream", e.Path)
		}
	}

	r, size, err := v.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	if err != nil || size != 12 || string(got) != "Hello world!" {
		t.Fatalf("read %q (%d of %d bytes): %v", got, len(got), size, err)
	}
}

func TestAFolderIsListedOnePageAtATime(t *testing.T) {
	img := ntfsVolume(t)
	v, err := diskimage.OpenVolume(bytes.NewReader(img), 0, int64(len(img)))
	if err != nil {
		t.Fatal(err)
	}
	names := func(es []diskimage.Entry) []string {
		var out []string
		for _, e := range es {
			out = append(out, e.Path)
		}
		return out
	}
	page, more, err := v.List("", "", 2)
	if err != nil || !more || !slices.Equal(names(page), []string{"Folder A", "ones.bin"}) {
		t.Fatalf("first page = %v, more %v, %v", names(page), more, err)
	}
	page, more, err = v.List("", "ones.bin", 2)
	if err != nil || more || !slices.Equal(names(page), []string{"System Volume Information"}) || !page[0].Dir {
		t.Fatalf("second page = %+v, more %v, %v", page, more, err)
	}
	page, _, err = v.List("Folder A/Folder B", "", 10)
	if err != nil || len(page) != 1 || page[0].Path != "Folder A/Folder B/Hello world text document.txt" || page[0].Size != 12 {
		t.Fatalf("subfolder = %+v, %v", page, err)
	}
	if _, _, err := v.List("ones.bin", "", 10); err == nil {
		t.Error("a file was listed as a folder")
	}
}

func TestAPartitionThatHoldsNoNTFSIsRefused(t *testing.T) {
	if _, err := diskimage.OpenVolume(bytes.NewReader(make([]byte, 1<<20)), 0, 1<<20); err != diskimage.ErrNoFileSystem {
		t.Errorf("err = %v, want ErrNoFileSystem", err)
	}
}

func TestTheFilesOfAnImageAreReadFromItsSegments(t *testing.T) {
	vol := ntfsVolume(t)
	size := 16 << 20
	img := make([]byte, size)
	diskimagetest.WriteGPT(img, []diskimagetest.Part{{First: 2048, Last: 2048 + int64(len(vol))/512 - 1, Type: diskimagetest.TypeBasicData, Name: "Basic data partition"}})
	copy(img[2048*512:], vol)
	dir := t.TempDir()
	path := filepath.Join(dir, "ntfs.img")
	if err := os.WriteFile(path, img, 0o600); err != nil {
		t.Fatal(err)
	}
	repo := newRepoRun(t, diskimage.ImageFile{Path: path, Identity: diskimage.Identity{Serial: "NT1", Sector: 512}})
	id, _ := repo.Latest()

	rd, err := diskimage.OpenReader(context.Background(), repo, id, "", 8)
	if err != nil {
		t.Fatal(err)
	}
	part := rd.Layout().Partitions[0]
	v, err := diskimage.OpenVolume(rd, part.Start, part.Size)
	if err != nil {
		t.Fatal(err)
	}
	r, _, err := v.Open("Folder A/Folder B/Hello world text document.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(r); err != nil || string(got) != "Hello world!" {
		t.Errorf("read %q: %v", got, err)
	}
}
