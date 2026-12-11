package diskimage_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/diskimagetest"
)

func TestSegmentSizeKeepsADiskWithinSixtyFiveThousandSegments(t *testing.T) {
	cases := map[int64]int64{
		1 << 30:   8 << 20,
		2 << 40:   32 << 20,
		8 << 40:   128 << 20,
		500 << 30: 8 << 20,
	}
	for size, want := range cases {
		if got := diskimage.SegmentSize(size); got != want {
			t.Errorf("SegmentSize(%d) = %d, want %d", size, got, want)
		}
	}
}

type run struct {
	t     *testing.T
	repo  *diskimagetest.Repo
	dir   string
	disks []*testDisk
	opts  diskimage.BackupOptions
}

func newRun(t *testing.T, sizes ...int) *run {
	t.Helper()
	dir := t.TempDir()
	r := &run{t: t, repo: diskimagetest.NewRepo(), dir: dir}
	var src diskimage.ImageSource
	for i, size := range sizes {
		d := newTestDisk(t, dir, "SN"+string(rune('A'+i)), size)
		r.disks = append(r.disks, d)
		src.Images = append(src.Images, d.image())
		r.opts.Disks = append(r.opts.Disks, d.id)
	}
	r.opts.SetID = "7"
	r.opts.Source = src
	r.opts.Repo = r.repo
	r.opts.StageDir = filepath.Join(dir, "stage")
	r.opts.CacheDir = filepath.Join(dir, "cache")
	clock := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	r.opts.Now = func() time.Time { clock = clock.Add(time.Second); return clock }
	return r
}

func (r *run) backup() diskimage.BackupResult {
	r.t.Helper()
	res, err := diskimage.Backup(context.Background(), r.opts)
	if err != nil {
		r.t.Fatal(err)
	}
	return res
}

func TestFirstRunStoresTheUsedBlocksAndTheLayout(t *testing.T) {
	r := newRun(t, 4<<20)
	res := r.backup()
	d := r.disks[0]

	id, snap := r.repo.Latest()
	if res.Summary.SnapshotID != id {
		t.Fatalf("result names %s, the repository's newest is %s", res.Summary.SnapshotID, id)
	}
	if !slices.Contains(snap.Tags, "disk:7") || !slices.Contains(snap.Tags, backup.BlocksTag) {
		t.Fatalf("tags %v", snap.Tags)
	}
	if got := segments(t, snap, "SNA", len(d.data)); !bytes.Equal(got, d.view()) {
		t.Fatal("the segments do not hold the used blocks with zeros elsewhere")
	}
	if !bytes.Equal(snap.Files["SNA/layout/head.bin"].Data, d.data[:34*512]) {
		t.Fatal("head.bin is not the start of the disk")
	}
	if !bytes.Equal(snap.Files["SNA/layout/tail.bin"].Data, d.data[len(d.data)-33*512:]) {
		t.Fatal("tail.bin is not the end of the disk")
	}
	var layout diskimage.Layout
	if err := json.Unmarshal(snap.Files["SNA/layout/layout.json"].Data, &layout); err != nil {
		t.Fatal(err)
	}
	if layout.Scheme != diskimage.SchemeGPT || len(layout.Partitions) != 2 || layout.Partitions[0].Role != diskimage.RoleESP {
		t.Fatalf("layout %+v", layout)
	}
	m, err := diskimage.ParseManifest(snap.Files["SNA/bombvault-disk.json"].Data)
	if err != nil {
		t.Fatal(err)
	}
	if m.Size != int64(len(d.data)) || m.Segment != testSegment || m.Identity.Serial != "SNA" {
		t.Fatalf("manifest %+v", m)
	}
	hashes := snap.Files["SNA/hashes.bin"].Data
	view := d.view()
	for idx := range m.Count() {
		want := sha256.Sum256(view[idx*testSegment : idx*testSegment+m.SegmentLen(idx)])
		if !bytes.Equal(hashes[24+idx*32:24+idx*32+32], want[:]) {
			t.Fatalf("hash of segment %d does not match its stored data", idx)
		}
	}
	if res.Disks[0].Mode != diskimage.ModeFull || res.Disks[0].Reason != diskimage.ReasonFirst {
		t.Fatalf("disk result %+v", res.Disks[0])
	}
}

func TestEachPartitionRecordsTheBytesItHoldsInUse(t *testing.T) {
	r := newRun(t, 4<<20)
	r.backup()
	_, snap := r.repo.Latest()
	var layout diskimage.Layout
	if err := json.Unmarshal(snap.Files["SNA/layout/layout.json"].Data, &layout); err != nil {
		t.Fatal(err)
	}
	inUse := make([]bool, len(r.disks[0].data)/512)
	for _, u := range r.disks[0].used {
		for s := u.Off / 512; s < (u.Off+u.Len)/512; s++ {
			inUse[s] = true
		}
	}
	for _, p := range layout.Partitions {
		var want int64
		for s := p.Start / 512; s < (p.Start+p.Size)/512; s++ {
			if inUse[s] {
				want += 512
			}
		}
		if want == 0 || p.Used != want {
			t.Errorf("partition %d records %d bytes in use, want %d", p.Index, p.Used, want)
		}
	}
}

func TestSecondRunStoresOnlyTheChangedSegments(t *testing.T) {
	r := newRun(t, 4<<20)
	first := r.backup()
	d := r.disks[0]
	used := d.used[1].Off + 5*testSegment + 100
	d.data[used] ^= 0xFF
	d.data[len(d.data)-40*512] ^= 0xFF // unused, so not part of the image
	d.save(t)

	second := r.backup()
	if second.Disks[0].Mode != diskimage.ModeChanged || second.Disks[0].Stored != 1 {
		t.Fatalf("disk result %+v, want one stored segment", second.Disks[0])
	}
	if second.Summary.Bytes*10 > first.Summary.Bytes {
		t.Fatalf("second run added %d bytes after %d on the first", second.Summary.Bytes, first.Summary.Bytes)
	}
	_, snap := r.repo.Latest()
	if got := segments(t, snap, "SNA", len(d.data)); !bytes.Equal(got, d.view()) {
		t.Fatal("the second snapshot does not hold the disk as it is now")
	}
}

func TestTwoImagesOfADiskDifferByTheSegmentsThatChanged(t *testing.T) {
	r := newRun(t, 4<<20)
	r.backup()
	first, _ := r.repo.Latest()
	d := r.disks[0]
	d.data[d.used[1].Off+5*testSegment+100] ^= 0xFF
	d.save(t)
	r.backup()
	second, _ := r.repo.Latest()

	n, err := diskimage.DifferingBytes(context.Background(), r.repo, "SNA", first, second)
	if err != nil || n != testSegment {
		t.Fatalf("DifferingBytes = %d, %v, want one segment of %d", n, err, testSegment)
	}
	if n, err := diskimage.DifferingBytes(context.Background(), r.repo, "SNA", second, second); err != nil || n != 0 {
		t.Fatalf("an image differs from itself by %d, %v", n, err)
	}
}

func TestSecondRunRebuildsTheHashCacheFromTheSnapshot(t *testing.T) {
	r := newRun(t, 2<<20)
	r.backup()
	if err := os.RemoveAll(r.opts.CacheDir); err != nil {
		t.Fatal(err)
	}
	r.repo.Dumps = nil
	res := r.backup()
	if res.Disks[0].Mode != diskimage.ModeChanged || res.Disks[0].Stored != 0 {
		t.Fatalf("disk result %+v", res.Disks[0])
	}
	if !slices.Contains(r.repo.Dumps, "/SNA/hashes.bin") {
		t.Fatalf("dumps %v, want the hashes read from the snapshot", r.repo.Dumps)
	}

	r.repo.Dumps = nil
	r.backup()
	if slices.Contains(r.repo.Dumps, "/SNA/hashes.bin") {
		t.Fatal("the hashes were read from the snapshot although the cache had them")
	}
}

func TestAPlaceholderResticReadsMakesTheRunReadEverything(t *testing.T) {
	r := newRun(t, 2<<20)
	r.backup()
	d := r.disks[0]
	d.data[d.used[1].Off+10] ^= 0xFF
	d.save(t)

	r.repo.IgnoreParentOnce = true
	res := r.backup()
	if res.Disks[0].Mode != diskimage.ModeFull || res.Disks[0].Reason != diskimage.ReasonChainBroken {
		t.Fatalf("disk result %+v", res.Disks[0])
	}
	_, snap := r.repo.Latest()
	if got := segments(t, snap, "SNA", len(d.data)); !bytes.Equal(got, d.view()) {
		t.Fatal("the snapshot after the fallback does not hold the disk")
	}
	if len(r.repo.Order()) != 2 {
		t.Fatalf("%d snapshots, want the bad one forgotten", len(r.repo.Order()))
	}
}

func TestABudgetSplitsTheRunAndKeepsOnlyTheLastSnapshot(t *testing.T) {
	r := newRun(t, 2<<20, 3<<20)
	r.opts.Budget = 3 * testSegment
	r.backup()
	if len(r.repo.Order()) != 1 {
		t.Fatalf("%d snapshots left, want the partial ones forgotten", len(r.repo.Order()))
	}
	_, snap := r.repo.Latest()
	for _, d := range r.disks {
		if got := segments(t, snap, d.id.Serial, len(d.data)); !bytes.Equal(got, d.view()) {
			t.Fatalf("disk %s does not match", d.id.Serial)
		}
	}
	var set diskimage.SetManifest
	if err := json.Unmarshal(snap.Files[diskimage.SetManifestName].Data, &set); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(set.Disks, []string{"SNA", "SNB"}) {
		t.Fatalf("set manifest %+v", set)
	}
}

func TestADiskThatChangedSizeIsReadWhole(t *testing.T) {
	r := newRun(t, 2<<20)
	r.backup()
	grown := newTestDisk(t, r.dir, "SNA", 3<<20)
	r.disks[0] = grown
	r.opts.Source = diskimage.ImageSource{Images: []diskimage.ImageFile{grown.image()}}

	res := r.backup()
	if res.Disks[0].Mode != diskimage.ModeFull || res.Disks[0].Reason != diskimage.ReasonResized {
		t.Fatalf("disk result %+v", res.Disks[0])
	}
	_, snap := r.repo.Latest()
	if got := segments(t, snap, "SNA", len(grown.data)); !bytes.Equal(got, grown.view()) {
		t.Fatal("the grown disk does not match")
	}
}

// innerSource opens the disks it is asked for and one more that lives
// inside them, the way a ZFS pool carries its volumes.
type innerSource struct {
	diskimage.Source
	inner *innerDisk
}

func (s innerSource) Open(ctx context.Context, ids []diskimage.Identity) ([]diskimage.Disk, error) {
	disks, err := s.Source.Open(ctx, ids)
	return append(disks, s.inner), err
}

type innerDisk struct {
	*bytes.Reader
	id diskimage.Identity
}

func (d *innerDisk) Layout() diskimage.Layout {
	return diskimage.Layout{Identity: d.id, Scheme: diskimage.SchemeRaw}
}

func (d *innerDisk) Used(context.Context) ([]diskimage.Range, error) {
	return []diskimage.Range{{Off: 0, Len: d.id.Size}}, nil
}

func (d *innerDisk) Close() error { return nil }

func TestADiskInsideTheSetIsImagedUnderAKeyOfItsOwn(t *testing.T) {
	r := newRun(t, 4<<20)
	data := bytes.Repeat([]byte("zvol"), 1<<18)
	vol := &innerDisk{Reader: bytes.NewReader(data), id: diskimage.Identity{Serial: "zvol-tank-vol", Model: "ZFS volume", Size: int64(len(data))}}
	r.opts.Source = innerSource{Source: r.opts.Source, inner: vol}
	res := r.backup()
	if len(res.Disks) != 2 || res.Disks[1].Key != "zvol-tank-vol" {
		t.Fatalf("disks %+v", res.Disks)
	}
	id, snap := r.repo.Latest()
	var set diskimage.SetManifest
	if err := json.Unmarshal(snap.Files[diskimage.SetManifestName].Data, &set); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(set.Disks, []string{"SNA", "zvol-tank-vol"}) {
		t.Fatalf("set manifest lists %v", set.Disks)
	}
	target := diskimage.Identity{Serial: "NEWVOL", Size: int64(len(data))}
	plan, err := diskimage.PlanRestore(context.Background(), r.repo, id, "zvol-tank-vol", target, diskimage.GrowNone)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(r.dir, "vol.img")
	tgt, err := diskimage.CreateImageTarget(p, target)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := diskimage.Restore(context.Background(), diskimage.RestoreOptions{Repo: r.repo, Plan: plan, Target: tgt}); err != nil {
		t.Fatal(err)
	}
	if err := tgt.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(p) //nolint:gosec // a temp file of the test
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Fatal("the volume came back different")
	}
}
