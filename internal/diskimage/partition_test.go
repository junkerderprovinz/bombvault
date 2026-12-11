package diskimage_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/diskimagetest"
)

// otherDisk is a disk of 6 MiB that holds an older life: every byte 0xAB
// and a GPT with a partition of 512 KiB and a big one behind it.
type otherDisk struct {
	path  string
	data  []byte
	id    diskimage.Identity
	parts []diskimage.Partition
}

func newOtherDisk(t *testing.T, dir string) *otherDisk {
	t.Helper()
	const size = 6 << 20
	img := bytes.Repeat([]byte{0xAB}, size)
	diskimagetest.WriteGPT(img, []diskimagetest.Part{
		{First: 2048, Last: 2048 + 1023, Type: diskimagetest.TypeBasicData, Name: "Small"},
		{First: 4096, Last: size/512 - 35, Type: diskimagetest.TypeBasicData, Name: "Big"},
	})
	d := &otherDisk{path: filepath.Join(dir, "other.img"), data: img, id: diskimage.Identity{Serial: "OTHER", Model: "Other Disk", Size: size, Sector: 512}}
	if err := os.WriteFile(d.path, img, 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := diskimage.ReadLayout(bytes.NewReader(img), d.id)
	if err != nil {
		t.Fatal(err)
	}
	d.parts = l.Partitions
	return d
}

func (d *otherDisk) open(t *testing.T) *diskimage.ImageTarget {
	t.Helper()
	tgt, err := diskimage.CreateImageTarget(d.path, d.id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tgt.Close() })
	return tgt
}

func (d *otherDisk) read(t *testing.T) []byte {
	t.Helper()
	got, err := os.ReadFile(d.path)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func (r *run) planPartition(index int, d *otherDisk, onto int) (*diskimage.PartitionPlan, error) {
	r.t.Helper()
	id, _ := r.repo.Latest()
	return diskimage.PlanPartitionRestore(context.Background(), r.repo, id, "", index, d.id, d.parts[onto-1])
}

func TestAPartitionGoesOntoAnotherPartitionAndLeavesTheRestOfTheDiskAlone(t *testing.T) {
	r := newRun(t, 4<<20)
	r.backup()
	src := r.disks[0]
	d := newOtherDisk(t, r.dir)
	plan, err := r.planPartition(2, d, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := diskimage.RestorePartition(context.Background(), diskimage.PartitionRestoreOptions{Repo: r.repo, Plan: plan, Target: d.open(t)}); err != nil {
		t.Fatal(err)
	}

	got := d.read(t)
	part, onto := plan.Partition, plan.Onto
	view := src.view()
	for _, u := range src.used[1:] {
		at := onto.Start + u.Off - part.Start
		if !bytes.Equal(got[at:at+u.Len], view[u.Off:u.Off+u.Len]) {
			t.Fatalf("the used range at %d of the image is not at %d of the target", u.Off, at)
		}
	}
	if !bytes.Equal(got[:onto.Start], d.data[:onto.Start]) {
		t.Fatal("the target changed in front of the partition")
	}
	if end := onto.Start + onto.Size; !bytes.Equal(got[end:], d.data[end:]) {
		t.Fatal("the target changed behind the partition")
	}
}

func TestAPartitionRestoreFetchesOnlyTheSegmentsOfThatPartition(t *testing.T) {
	r := newRun(t, 4<<20)
	r.backup()
	d := newOtherDisk(t, r.dir)
	plan, err := r.planPartition(1, d, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.repo.Dumps = nil
	res, err := diskimage.RestorePartition(context.Background(), diskimage.PartitionRestoreOptions{Repo: r.repo, Plan: plan, Target: d.open(t)})
	if err != nil {
		t.Fatal(err)
	}
	var segs []string
	for _, p := range r.repo.Dumps {
		if strings.Contains(p, "/seg") {
			segs = append(segs, p)
		}
	}
	want := []string{"/SNA/seg/000/00000016", "/SNA/seg/000/00000017"}
	if strings.Join(segs, " ") != strings.Join(want, " ") || res.Written != 2 {
		t.Fatalf("fetched %v and counted %d written, want %v", segs, res.Written, want)
	}
}

func TestAPartitionPlanRefusesASmallerTargetPartition(t *testing.T) {
	r := newRun(t, 4<<20)
	r.backup()
	_, err := r.planPartition(2, newOtherDisk(t, r.dir), 1)
	if !errors.Is(err, diskimage.ErrPartitionTooSmall) {
		t.Fatalf("got %v, want the target partition refused as too small", err)
	}
}

func TestAPartitionPlanRefusesAPartitionTheImageDoesNotHold(t *testing.T) {
	r := newRun(t, 4<<20)
	r.backup()
	if _, err := r.planPartition(9, newOtherDisk(t, r.dir), 2); err == nil {
		t.Fatal("a plan for partition 9 of a disk with two")
	}
}

func TestAPartitionRestoreGrowsTheFileSystemIntoABiggerPartition(t *testing.T) {
	r := newRun(t, 4<<20)
	r.backup()
	d := newOtherDisk(t, r.dir)
	plan, err := r.planPartition(2, d, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !plan.Grows() {
		t.Fatal("the plan does not see the bigger partition")
	}
	g := &growingTarget{Target: d.open(t)}
	res, err := diskimage.RestorePartition(context.Background(), diskimage.PartitionRestoreOptions{Repo: r.repo, Plan: plan, Target: g})
	if err != nil {
		t.Fatal(err)
	}
	onto := d.parts[1]
	if len(g.grown) != 1 || g.grown[0].Index != onto.Index || g.grown[0].Start != onto.Start || g.grown[0].Size != onto.Size {
		t.Fatalf("grew %+v, want partition %d where it lies on the target", g.grown, onto.Index)
	}
	if len(res.Grown) != 1 || !res.Grown[0].Filled || res.Grown[0].Index != onto.Index {
		t.Fatalf("result %+v, want the target partition's file system filled", res.Grown)
	}
}

// lockingTarget is an image target that takes a partition away from the
// system while a restore writes it, and records what it saw.
type lockingTarget struct {
	diskimage.Target
	locked     *diskimage.Partition
	unlocked   bool
	strayWrite bool
	grewLocked bool
}

func (l *lockingTarget) LockPartition(_ context.Context, p diskimage.Partition) (func() error, error) {
	l.locked = &p
	return func() error { l.unlocked = true; return nil }, nil
}

func (l *lockingTarget) WriteAt(b []byte, off int64) (int, error) {
	if l.locked == nil || l.unlocked {
		l.strayWrite = true
	}
	return l.Target.WriteAt(b, off)
}

func (l *lockingTarget) GrowFileSystem(context.Context, diskimage.Partition) error {
	l.grewLocked = !l.unlocked
	return nil
}

func TestAPartitionRestoreWritesOnlyWhileThePartitionIsLocked(t *testing.T) {
	r := newRun(t, 4<<20)
	r.backup()
	d := newOtherDisk(t, r.dir)
	plan, err := r.planPartition(2, d, 2)
	if err != nil {
		t.Fatal(err)
	}
	l := &lockingTarget{Target: d.open(t)}
	if _, err := diskimage.RestorePartition(context.Background(), diskimage.PartitionRestoreOptions{Repo: r.repo, Plan: plan, Target: l}); err != nil {
		t.Fatal(err)
	}
	if l.locked == nil || l.locked.Start != d.parts[1].Start || !l.unlocked {
		t.Fatalf("locked %+v, unlocked %v, want the target partition locked and given back", l.locked, l.unlocked)
	}
	if l.strayWrite {
		t.Fatal("the restore wrote while the partition was not locked")
	}
	if l.grewLocked {
		t.Fatal("the file system was grown while the partition was still locked")
	}
}

func TestAPartitionRestoreRefusesAnotherDiskThanThePlansOne(t *testing.T) {
	r := newRun(t, 4<<20)
	r.backup()
	d := newOtherDisk(t, r.dir)
	plan, err := r.planPartition(1, d, 1)
	if err != nil {
		t.Fatal(err)
	}
	wrong := d.id
	wrong.Serial = "WRONG"
	tgt, err := diskimage.CreateImageTarget(filepath.Join(r.dir, "wrong.img"), wrong)
	if err != nil {
		t.Fatal(err)
	}
	defer tgt.Close() //nolint:errcheck // a temp file of the test
	if _, err := diskimage.RestorePartition(context.Background(), diskimage.PartitionRestoreOptions{Repo: r.repo, Plan: plan, Target: tgt}); err == nil {
		t.Fatal("a partition restore wrote onto another disk than the plan's")
	}
}

func TestAPartitionRestoreLeavesAMountedPartitionAloneWhenTheTargetCannotLockIt(t *testing.T) {
	r := newRun(t, 4<<20)
	r.backup()
	d := newOtherDisk(t, r.dir)
	plan, err := r.planPartition(2, d, 2)
	if err != nil {
		t.Fatal(err)
	}
	plan.Onto.Mount = "E:"
	if _, err := diskimage.RestorePartition(context.Background(), diskimage.PartitionRestoreOptions{Repo: r.repo, Plan: plan, Target: d.open(t)}); !errors.Is(err, diskimage.ErrPartitionMounted) {
		t.Fatalf("got %v, want the mounted partition refused", err)
	}
}
