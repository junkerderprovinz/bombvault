package diskimage_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// restoreTo plans and runs a restore of the newest snapshot onto a new image
// file of size bytes and returns its content.
func (r *run) restoreTo(size int64, serial, grow string) ([]byte, *diskimage.Plan) {
	r.t.Helper()
	id, _ := r.repo.Latest()
	target := diskimage.Identity{Serial: serial, Model: "Test Disk", Size: size, Sector: 512}
	plan, err := diskimage.PlanRestore(context.Background(), r.repo, id, "", target, grow)
	if err != nil {
		r.t.Fatal(err)
	}
	p := filepath.Join(r.dir, "target-"+serial+".img")
	tgt, err := diskimage.CreateImageTarget(p, target)
	if err != nil {
		r.t.Fatal(err)
	}
	if _, err := diskimage.Restore(context.Background(), diskimage.RestoreOptions{Repo: r.repo, Plan: plan, Target: tgt}); err != nil {
		r.t.Fatal(err)
	}
	if err := tgt.Close(); err != nil {
		r.t.Fatal(err)
	}
	out, err := os.ReadFile(p) //nolint:gosec // a temp file of the test
	if err != nil {
		r.t.Fatal(err)
	}
	return out, plan
}

func TestRestoreRebuildsTheDiskByteForByte(t *testing.T) {
	r := newRun(t, 4<<20)
	r.backup()
	d := r.disks[0]
	d.data[d.used[1].Off+77] ^= 0xFF
	d.save(t)
	r.backup()

	got, plan := r.restoreTo(int64(len(d.data)), "NEW1", diskimage.GrowNone)
	if !bytes.Equal(got, d.view()) {
		t.Fatal("the restored disk differs from the backed up one")
	}
	if plan.SameDisk || plan.Bigger || plan.Scheme != diskimage.SchemeGPT {
		t.Fatalf("plan %+v", plan)
	}
}

func TestPlanRefusesASmallerTarget(t *testing.T) {
	r := newRun(t, 4<<20)
	r.backup()
	id, _ := r.repo.Latest()
	_, err := diskimage.PlanRestore(context.Background(), r.repo, id, "", diskimage.Identity{Serial: "X", Size: 4<<20 - 512, Sector: 512}, "")
	if !errors.Is(err, diskimage.ErrTargetTooSmall) {
		t.Fatalf("got %v, want the target refused as too small", err)
	}
}

func TestPlanRefusesAnotherSectorSize(t *testing.T) {
	r := newRun(t, 2<<20)
	r.backup()
	id, _ := r.repo.Latest()
	_, err := diskimage.PlanRestore(context.Background(), r.repo, id, "", diskimage.Identity{Serial: "X", Size: 4 << 20, Sector: 4096}, "")
	if err == nil || !strings.Contains(err.Error(), "sectors") {
		t.Fatalf("got %v, want a sector size refusal", err)
	}
}

func TestPlanKnowsTheSameDiskBySerialAndModel(t *testing.T) {
	r := newRun(t, 2<<20)
	r.backup()
	id, _ := r.repo.Latest()
	plan, err := diskimage.PlanRestore(context.Background(), r.repo, id, "SNA", diskimage.Identity{Serial: "SNA", Model: "Test Disk", Size: 2 << 20, Sector: 512}, "")
	if err != nil {
		t.Fatal(err)
	}
	if !plan.SameDisk {
		t.Fatal("the disk the image was taken of is not recognised")
	}
}

// checkGPT reads the table of a restored disk and checks both copies.
func checkGPT(t *testing.T, img []byte) diskimage.Layout {
	t.Helper()
	l, err := diskimage.ReadLayout(bytes.NewReader(img), diskimage.Identity{Size: int64(len(img)), Sector: 512})
	if err != nil {
		t.Fatal(err)
	}
	last := uint64(len(img)/512 - 1) //nolint:gosec // G115: a test disk of a few MiB
	primary := img[512:1024]
	backupHdr := img[last*512:]
	if !bytes.Equal(backupHdr[:8], []byte("EFI PART")) {
		t.Fatal("no backup GPT header at the last sector")
	}
	h := bytes.Clone(backupHdr[:92])
	sum := binary.LittleEndian.Uint32(h[16:])
	binary.LittleEndian.PutUint32(h[16:], 0)
	if crc32.ChecksumIEEE(h) != sum {
		t.Fatal("backup GPT header checksum is wrong")
	}
	if binary.LittleEndian.Uint64(primary[32:]) != last || binary.LittleEndian.Uint64(backupHdr[24:]) != last || binary.LittleEndian.Uint64(backupHdr[32:]) != 1 {
		t.Fatal("the headers do not point at each other")
	}
	entries := img[(last-32)*512 : last*512]
	if crc32.ChecksumIEEE(entries) != binary.LittleEndian.Uint32(backupHdr[88:]) {
		t.Fatal("backup partition array checksum is wrong")
	}
	if !bytes.Equal(entries, img[1024:1024+128*128]) {
		t.Fatal("backup partition array differs from the primary one")
	}
	if pmbr := binary.LittleEndian.Uint32(img[446+12:]); uint64(pmbr) != last {
		t.Fatalf("protective MBR covers %d sectors, want %d", pmbr, last)
	}
	return l
}

func TestRestoreOntoABiggerDiskMovesTheBackupTable(t *testing.T) {
	r := newRun(t, 4<<20)
	r.backup()
	d := r.disks[0]
	got, _ := r.restoreTo(6<<20, "BIG", diskimage.GrowNone)
	l := checkGPT(t, got)
	if len(l.Partitions) != 2 || l.Partitions[1].Start+l.Partitions[1].Size != int64(len(d.data))-34*512 {
		t.Fatalf("partitions %+v, want them where they were", l.Partitions)
	}
	view := d.view()
	for _, u := range d.used {
		if !bytes.Equal(got[u.Off:u.Off+u.Len], view[u.Off:u.Off+u.Len]) {
			t.Fatalf("used range at %d differs", u.Off)
		}
	}
}

func TestRestoreOntoABiggerDiskGrowsTheLastPartition(t *testing.T) {
	r := newRun(t, 4<<20)
	r.backup()
	got, plan := r.restoreTo(8<<20, "BIG", diskimage.GrowLast)
	l := checkGPT(t, got)
	end := l.Partitions[1].Start + l.Partitions[1].Size
	if end < 7<<20 || end > 8<<20-34*512 {
		t.Fatalf("last partition ends at %d", end)
	}
	if plan.Partitions[1].NewSize != l.Partitions[1].Size {
		t.Fatal("the plan does not say how big the partition gets")
	}
}

// growingTarget is an image target that grows file systems by recording them.
type growingTarget struct {
	diskimage.Target
	grown []diskimage.Partition
	err   error
}

func (g *growingTarget) GrowFileSystem(_ context.Context, p diskimage.Partition) error {
	g.grown = append(g.grown, p)
	return g.err
}

func TestARestoreGrowsTheFileSystemOfThePartitionItMadeBigger(t *testing.T) {
	r := newRun(t, 4<<20)
	r.backup()
	id, _ := r.repo.Latest()
	target := diskimage.Identity{Serial: "BIG", Model: "Test Disk", Size: 8 << 20, Sector: 512}
	restore := func(tgt diskimage.Target) (diskimage.RestoreResult, *diskimage.Plan) {
		t.Helper()
		plan, err := diskimage.PlanRestore(context.Background(), r.repo, id, "", target, diskimage.GrowLast)
		if err != nil {
			t.Fatal(err)
		}
		res, err := diskimage.Restore(context.Background(), diskimage.RestoreOptions{Repo: r.repo, Plan: plan, Target: tgt})
		if err != nil {
			t.Fatal(err)
		}
		return res, plan
	}
	open := func(name string) diskimage.Target {
		tgt, err := diskimage.CreateImageTarget(filepath.Join(r.dir, name), target)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = tgt.Close() })
		return tgt
	}

	g := &growingTarget{Target: open("grow.img")}
	res, plan := restore(g)
	want := plan.Partitions[1]
	if len(g.grown) != 1 || g.grown[0].Index != want.Index || g.grown[0].Start != want.NewStart || g.grown[0].Size != want.NewSize {
		t.Fatalf("grew %+v, want partition %d at its new size %d", g.grown, want.Index, want.NewSize)
	}
	if len(res.Grown) != 1 || !res.Grown[0].Filled {
		t.Fatalf("result %+v, want the partition's file system filled", res.Grown)
	}

	g = &growingTarget{Target: open("unsafe.img"), err: fmt.Errorf("%w: it is encrypted", diskimage.ErrGrowUnsafe)}
	if res, _ = restore(g); len(res.Grown) != 1 || res.Grown[0].Filled || res.Grown[0].Why != diskimage.WhyUnsafe {
		t.Fatalf("result %+v, want a file system left alone as unsafe", res.Grown)
	}
	if res, _ = restore(open("plain.img")); len(res.Grown) != 1 || res.Grown[0].Filled || res.Grown[0].Why != diskimage.WhyNotHere {
		t.Fatalf("result %+v, want a file system this target cannot grow", res.Grown)
	}
	g = &growingTarget{Target: open("elsewhere.img"), err: diskimage.ErrGrowNotHere}
	if res, _ = restore(g); len(res.Grown) != 1 || res.Grown[0].Filled || res.Grown[0].Why != diskimage.WhyNotHere {
		t.Fatalf("result %+v, want a file system to grow on the computer the disk goes into", res.Grown)
	}
}

func TestRestoreGrowsTheSystemPartitionAndMovesTheRecoveryBehindIt(t *testing.T) {
	dir := t.TempDir()
	d := newRecoveryDisk(t, dir, "SNA", 4<<20)
	r := newRun(t, 4<<20)
	r.disks[0] = d
	r.opts.Source = diskimage.ImageSource{Images: []diskimage.ImageFile{d.image()}}
	r.backup()

	got, plan := r.restoreTo(8<<20, "BIG", diskimage.GrowSystem)
	if !plan.Moves() {
		t.Fatal("the plan moves nothing")
	}
	l := checkGPT(t, got)
	if len(l.Partitions) != 3 || l.Partitions[2].Role != diskimage.RoleRecovery {
		t.Fatalf("partitions %+v", l.Partitions)
	}
	sys, rec := l.Partitions[1], l.Partitions[2]
	oldRec := plan.Partitions[2]
	if rec.Start <= oldRec.Start || rec.Size != oldRec.Size || rec.Start+rec.Size > 8<<20-34*512 {
		t.Fatalf("recovery at %d+%d, was at %d+%d", rec.Start, rec.Size, oldRec.Start, oldRec.Size)
	}
	if sys.Start+sys.Size != rec.Start {
		t.Fatalf("system partition ends at %d, recovery starts at %d", sys.Start+sys.Size, rec.Start)
	}
	if !bytes.Equal(got[rec.Start:rec.Start+rec.Size], d.data[oldRec.Start:oldRec.Start+oldRec.Size]) {
		t.Fatal("the recovery partition did not move with its content")
	}
	view := d.view()
	u := d.used[1]
	if !bytes.Equal(got[u.Off:u.Off+u.Len], view[u.Off:u.Off+u.Len]) {
		t.Fatal("the system partition's data moved")
	}
}

func TestTwoWayRestoreWritesOnlyTheSegmentsThatDiffer(t *testing.T) {
	r := newRun(t, 4<<20)
	r.backup()
	d := r.disks[0]
	want := d.view()

	// The disk goes on living after the backup; two segments change.
	d.data[d.used[1].Off+10] ^= 0xFF
	d.data[d.used[2].Off+testSegment+3] ^= 0xFF
	d.save(t)

	id, _ := r.repo.Latest()
	target := diskimage.Identity{Serial: "SNA", Model: "Test Disk", Size: int64(len(d.data)), Sector: 512}
	plan, err := diskimage.PlanRestore(context.Background(), r.repo, id, "", target, "")
	if err != nil {
		t.Fatal(err)
	}
	tgt, err := diskimage.CreateImageTarget(d.path, target)
	if err != nil {
		t.Fatal(err)
	}
	r.repo.Dumps = nil
	res, err := diskimage.Restore(context.Background(), diskimage.RestoreOptions{Repo: r.repo, Plan: plan, Target: tgt, TwoWay: true})
	if err != nil {
		t.Fatal(err)
	}
	_ = tgt.Close()
	if res.Written != 2 || res.Written+res.Equal != int64(len(d.data)/testSegment) {
		t.Fatalf("result %+v, want two segments written", res)
	}
	for _, p := range r.repo.Dumps {
		if strings.HasSuffix(p, "/seg") {
			t.Fatal("a two-way restore of two segments streamed the whole disk")
		}
	}
	got, err := os.ReadFile(d.path)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range d.used {
		if !bytes.Equal(got[u.Off:u.Off+u.Len], want[u.Off:u.Off+u.Len]) {
			t.Fatalf("used range at %d is not back to the image", u.Off)
		}
	}
}

func TestRestoreWritesZerosInsideUsedRangesOfADirtyTarget(t *testing.T) {
	r := newRun(t, 2<<20)
	d := r.disks[0]
	zeroAt := d.used[1].Off + testSegment
	clear(d.data[zeroAt : zeroAt+testSegment])
	d.save(t)
	r.backup()

	id, _ := r.repo.Latest()
	target := diskimage.Identity{Serial: "OLD", Size: int64(len(d.data)), Sector: 512}
	plan, err := diskimage.PlanRestore(context.Background(), r.repo, id, "", target, "")
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(r.dir, "dirty.img")
	if err := os.WriteFile(p, bytes.Repeat([]byte{0xAB}, len(d.data)), 0o600); err != nil {
		t.Fatal(err)
	}
	tgt, err := diskimage.CreateImageTarget(p, target)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := diskimage.Restore(context.Background(), diskimage.RestoreOptions{Repo: r.repo, Plan: plan, Target: tgt}); err != nil {
		t.Fatal(err)
	}
	_ = tgt.Close()
	got, _ := os.ReadFile(p) //nolint:gosec // a temp file of the test
	if !bytes.Equal(got[zeroAt:zeroAt+testSegment], make([]byte, testSegment)) {
		t.Fatal("zeros inside a used range kept the old disk's bytes")
	}
}
