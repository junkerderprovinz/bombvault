package diskimage_test

import (
	"bytes"
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

func TestAReaderReadsTheDiskOfASnapshotAsTheImageStoresIt(t *testing.T) {
	r := newRun(t, 3<<20)
	r.backup()
	r.disks[0].data[(2048+300)*512] ^= 0xff
	r.disks[0].save(t)
	r.backup()
	id, _ := r.repo.Latest()

	rd, err := diskimage.OpenReader(context.Background(), r.repo, id, "SNA", 4)
	if err != nil {
		t.Fatal(err)
	}
	if rd.Size() != 3<<20 || len(rd.Layout().Partitions) != 2 {
		t.Fatalf("size %d, %d partitions", rd.Size(), len(rd.Layout().Partitions))
	}
	got, err := io.ReadAll(io.NewSectionReader(rd, 0, rd.Size()))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, r.disks[0].view()) {
		t.Error("the reader does not give back the disk")
	}

	buf := make([]byte, 100)
	if n, err := rd.ReadAt(buf, rd.Size()-40); n != 40 || err != io.EOF {
		t.Errorf("read across the end = %d, %v", n, err)
	}
}

func TestAReaderFetchesASegmentOnceWhileItStaysInItsCache(t *testing.T) {
	r := newRun(t, 3<<20)
	r.backup()
	id, _ := r.repo.Latest()
	rd, err := diskimage.OpenReader(context.Background(), r.repo, id, "SNA", 2)
	if err != nil {
		t.Fatal(err)
	}
	seg := int64(testSegment)
	start := int64((2048 + 256) * 512)
	fetches := func() int {
		return len(slices.DeleteFunc(slices.Clone(r.repo.Dumps), func(p string) bool { return !strings.Contains(p, "/seg/") }))
	}
	buf := make([]byte, 16)
	read := func(off int64) {
		t.Helper()
		if _, err := rd.ReadAt(buf, off); err != nil {
			t.Fatal(err)
		}
	}
	read(start)
	read(start + 100)
	read(start + seg)
	read(start + 200)
	if n := fetches(); n != 2 {
		t.Errorf("two segments read %d times, want once each", n)
	}
	read(start + 2*seg)
	read(start + 3*seg)
	read(start)
	if n := fetches(); n != 5 {
		t.Errorf("after the cache let the first segment go: %d fetches, want 5", n)
	}
}
