package backup_test

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/backup"
)

// memDisk is an io.WriterAt that records every byte written and where.
type memDisk struct {
	data    []byte
	written []bool
}

func newMemDisk(size int, fill byte) *memDisk {
	d := &memDisk{data: bytes.Repeat([]byte{fill}, size), written: make([]bool, size)}
	return d
}

func (d *memDisk) WriteAt(p []byte, off int64) (int, error) {
	copy(d.data[off:], p)
	for i := range p {
		d.written[int(off)+i] = true
	}
	return len(p), nil
}

func segmentTar(t *testing.T, files map[string][]byte, order []string) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, name := range order {
		data := files[name]
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(data)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf
}

func TestSegmentSinkWritesNestedSegmentsAtTheirOffsets(t *testing.T) {
	const seg = 128 << 10
	size := int64(2*seg + 1000)
	first := bytes.Repeat([]byte{1}, seg)
	second := make([]byte, seg)
	copy(second[seg-10:], "0123456789")
	third := bytes.Repeat([]byte{3}, 1000)
	tr := segmentTar(t, map[string][]byte{
		"disk/seg/000/00000000": first,
		"disk/seg/000/00000001": second,
		"disk/seg/000/00000002": third,
	}, []string{"disk/seg/000/00000000", "disk/seg/000/00000001", "disk/seg/000/00000002"})

	d := newMemDisk(int(size), 0xEE)
	sink := backup.SegmentSink{W: d, Size: size, Segment: seg}
	if err := sink.WriteTar(context.Background(), tr); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(d.data[:seg], first) || !bytes.Equal(d.data[2*seg:], third) {
		t.Fatal("first or last segment not written in place")
	}
	if !bytes.Equal(d.data[2*seg-10:2*seg], []byte("0123456789")) {
		t.Fatal("data at the end of the second segment is missing")
	}
	if d.written[seg] {
		t.Fatal("a block of zeros outside any dense range was written")
	}
}

func TestSegmentSinkWritesZerosInsideDenseRanges(t *testing.T) {
	const seg = 128 << 10
	tr := segmentTar(t, map[string][]byte{"seg/000/00000000": make([]byte, seg)}, []string{"seg/000/00000000"})
	d := newMemDisk(seg, 0xEE)
	sink := backup.SegmentSink{W: d, Size: seg, Segment: seg, Dense: []backup.Range{{Off: 70 << 10, Len: 1}}}
	if err := sink.WriteTar(context.Background(), tr); err != nil {
		t.Fatal(err)
	}
	if d.data[70<<10] != 0 {
		t.Fatal("the zero block holding a dense byte kept its old content")
	}
	if d.written[0] {
		t.Fatal("the zero block before the dense range was written")
	}
}

func TestSegmentSinkLeavesSkippedSegmentsAlone(t *testing.T) {
	const seg = 64 << 10
	files := map[string][]byte{
		"seg/000/00000000": bytes.Repeat([]byte{1}, seg),
		"seg/000/00000001": bytes.Repeat([]byte{2}, seg),
	}
	tr := segmentTar(t, files, []string{"seg/000/00000000", "seg/000/00000001"})
	d := newMemDisk(2*seg, 0xEE)
	sink := backup.SegmentSink{W: d, Size: 2 * seg, Segment: seg, Skip: func(idx int64) bool { return idx == 0 }}
	if err := sink.WriteTar(context.Background(), tr); err != nil {
		t.Fatal(err)
	}
	if d.data[0] != 0xEE || d.data[seg] != 2 {
		t.Fatalf("got %x and %x, want the first segment untouched and the second written", d.data[0], d.data[seg])
	}
}

func TestSegmentSinkRefusesAnIncompleteStream(t *testing.T) {
	const seg = 64 << 10
	tr := segmentTar(t, map[string][]byte{"seg/000/00000000": make([]byte, seg)}, []string{"seg/000/00000000"})
	sink := backup.SegmentSink{W: newMemDisk(2*seg, 0), Size: 2 * seg, Segment: seg}
	if err := sink.WriteTar(context.Background(), tr); err == nil {
		t.Fatal("a stream missing a segment was accepted")
	}
}

func TestSegmentSinkWritesOneSegmentFromARawStream(t *testing.T) {
	const seg = 64 << 10
	d := newMemDisk(2*seg+5, 0xEE)
	sink := backup.SegmentSink{W: d, Size: 2*seg + 5, Segment: seg}
	if err := sink.WriteSegment(context.Background(), 2, bytes.NewReader([]byte("abcde"))); err != nil {
		t.Fatal(err)
	}
	if string(d.data[2*seg:]) != "abcde" {
		t.Fatalf("got %q", d.data[2*seg:])
	}
	if err := sink.WriteSegment(context.Background(), 1, io.LimitReader(bytes.NewReader(make([]byte, seg)), 10)); err == nil {
		t.Fatal("a short segment was accepted")
	}
}
