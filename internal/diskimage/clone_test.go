package diskimage_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/progress"
)

// cloneOnto clones src onto a new image file of size bytes and returns the
// bytes of that file with the plan that was used.
func cloneOnto(t *testing.T, src *testDisk, size int64, serial, grow string) ([]byte, *diskimage.Plan) {
	t.Helper()
	d, err := diskimage.OpenImage(diskimage.ImageFile{Path: src.path, Identity: src.id})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close() //nolint:errcheck // opened for reading only
	target := diskimage.Identity{Serial: serial, Model: "New Disk", Size: size, Sector: 512}
	plan, err := diskimage.PlanClone(context.Background(), d, target, grow)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), serial+".img")
	tgt, err := diskimage.CreateImageTarget(p, target)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := diskimage.Clone(context.Background(), diskimage.CloneOptions{Source: d, Plan: plan, Target: tgt}); err != nil {
		t.Fatal(err)
	}
	if err := tgt.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(p) //nolint:gosec // a temp file of the test
	if err != nil {
		t.Fatal(err)
	}
	return out, plan
}

func sum(b []byte) [sha256.Size]byte { return sha256.Sum256(b) }

func TestCloneOntoADiskOfTheSameSizeCopiesEveryPartition(t *testing.T) {
	src := newTestDisk(t, t.TempDir(), "SRC", 4<<20)
	got, plan := cloneOnto(t, src, int64(len(src.data)), "DST", diskimage.GrowNone)
	if plan.SameDisk || plan.Bigger {
		t.Fatalf("plan %+v", plan)
	}
	if len(plan.Partitions) != 2 {
		t.Fatalf("plan holds %d partitions, want 2", len(plan.Partitions))
	}
	for _, p := range plan.Partitions {
		if sum(got[p.NewStart:p.NewStart+p.NewSize]) != sum(src.data[p.Start:p.Start+p.Size]) {
			t.Errorf("partition %d differs from the source", p.Index)
		}
	}
	if !bytes.Equal(got, src.data) {
		t.Error("the clone is not byte for byte the source")
	}
}

func TestCloneOntoABiggerDiskKeepsEveryPartitionAndMovesTheBackupTable(t *testing.T) {
	src := newTestDisk(t, t.TempDir(), "SRC", 4<<20)
	got, plan := cloneOnto(t, src, 6<<20, "BIG", diskimage.GrowNone)
	l := checkGPT(t, got)
	if len(l.Partitions) != 2 || !plan.Bigger {
		t.Fatalf("partitions %+v", l.Partitions)
	}
	for _, p := range plan.Partitions {
		if p.NewStart != p.Start || p.NewSize != p.Size {
			t.Fatalf("partition %d moved or grew without being asked", p.Index)
		}
		if sum(got[p.Start:p.Start+p.Size]) != sum(src.data[p.Start:p.Start+p.Size]) {
			t.Errorf("partition %d differs from the source", p.Index)
		}
	}
}

func TestCloneGrowsTheLastPartitionIntoTheNewRoom(t *testing.T) {
	src := newTestDisk(t, t.TempDir(), "SRC", 4<<20)
	got, plan := cloneOnto(t, src, 8<<20, "BIG", diskimage.GrowLast)
	l := checkGPT(t, got)
	last := plan.Partitions[1]
	if last.NewSize <= last.Size {
		t.Fatalf("the last partition stayed at %d bytes", last.NewSize)
	}
	if end := last.NewStart + last.NewSize; end < int64(len(got))-34*512-1<<20 {
		t.Fatalf("the last partition ends at %d, far from the end of the disk", end)
	}
	if l.Partitions[1].Size != last.NewSize {
		t.Fatalf("the table on the clone says %d bytes, the plan %d", l.Partitions[1].Size, last.NewSize)
	}
	for _, p := range plan.Partitions {
		if sum(got[p.NewStart:p.NewStart+p.Size]) != sum(src.data[p.Start:p.Start+p.Size]) {
			t.Errorf("the data of partition %d differs from the source", p.Index)
		}
	}
	if !bytes.Equal(got[last.NewStart+last.Size:last.NewStart+last.NewSize], make([]byte, last.NewSize-last.Size)) {
		t.Error("the new room of the last partition holds data")
	}
}

func TestCloneGrowingTheSystemPartitionMovesTheRecoveryPartitionToTheEnd(t *testing.T) {
	src := newRecoveryDisk(t, t.TempDir(), "SRC", 4<<20)
	got, plan := cloneOnto(t, src, 8<<20, "BIG", diskimage.GrowSystem)
	checkGPT(t, got)
	if !plan.Moves() {
		t.Fatal("no partition moved")
	}
	var grew, moved bool
	for _, p := range plan.Partitions {
		grew = grew || p.NewSize > p.Size
		moved = moved || p.NewStart != p.Start
		if sum(got[p.NewStart:p.NewStart+p.Size]) != sum(src.data[p.Start:p.Start+p.Size]) {
			t.Errorf("the data of partition %d differs from the source", p.Index)
		}
	}
	if !grew || !moved {
		t.Fatalf("grew %v, moved %v", grew, moved)
	}
}

func TestCloneWritesOnlyWhatTheSourceUses(t *testing.T) {
	src := newTestDisk(t, t.TempDir(), "SRC", 4<<20)
	d, err := diskimage.OpenImage(src.image())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close() //nolint:errcheck // opened for reading only
	target := diskimage.Identity{Serial: "DST", Model: "New Disk", Size: int64(len(src.data)), Sector: 512}
	plan, err := diskimage.PlanClone(context.Background(), d, target, diskimage.GrowNone)
	if err != nil {
		t.Fatal(err)
	}
	tgt, err := diskimage.CreateImageTarget(filepath.Join(t.TempDir(), "dst.img"), target)
	if err != nil {
		t.Fatal(err)
	}
	defer tgt.Close() //nolint:errcheck // a temp file of the test
	res, err := diskimage.Clone(context.Background(), diskimage.CloneOptions{Source: d, Plan: plan, Target: tgt})
	if err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(src.data))
	if _, err := tgt.ReadAt(got, 0); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, src.view()) {
		t.Fatal("the clone holds more or less than the used ranges and the table")
	}
	if res.Copied != plan.Used() {
		t.Fatalf("copied %d bytes, the plan names %d", res.Copied, plan.Used())
	}
}

func TestCloneReportsProgressUpToTheEnd(t *testing.T) {
	src := newTestDisk(t, t.TempDir(), "SRC", 4<<20)
	d, err := diskimage.OpenImage(diskimage.ImageFile{Path: src.path, Identity: src.id})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close() //nolint:errcheck // opened for reading only
	target := diskimage.Identity{Serial: "DST", Model: "New Disk", Size: int64(len(src.data)), Sector: 512}
	plan, err := diskimage.PlanClone(context.Background(), d, target, diskimage.GrowNone)
	if err != nil {
		t.Fatal(err)
	}
	tgt, err := diskimage.CreateImageTarget(filepath.Join(t.TempDir(), "dst.img"), target)
	if err != nil {
		t.Fatal(err)
	}
	defer tgt.Close() //nolint:errcheck // a temp file of the test
	var seen []float64
	ctx := progress.WithSink(context.Background(), func(p float64) { seen = append(seen, p) })
	if _, err := diskimage.Clone(ctx, diskimage.CloneOptions{Source: d, Plan: plan, Target: tgt}); err != nil {
		t.Fatal(err)
	}
	if len(seen) < 2 {
		t.Fatalf("got %d progress reports", len(seen))
	}
	for i := 1; i < len(seen); i++ {
		if seen[i] < seen[i-1] {
			t.Fatalf("progress went back from %v to %v", seen[i-1], seen[i])
		}
	}
	if seen[len(seen)-1] != 100 {
		t.Fatalf("the last report is %v, want 100", seen[len(seen)-1])
	}
}

func TestCloneStopsWhenCancelled(t *testing.T) {
	src := newTestDisk(t, t.TempDir(), "SRC", 4<<20)
	d, err := diskimage.OpenImage(diskimage.ImageFile{Path: src.path, Identity: src.id})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close() //nolint:errcheck // opened for reading only
	target := diskimage.Identity{Serial: "DST", Model: "New Disk", Size: int64(len(src.data)), Sector: 512}
	plan, err := diskimage.PlanClone(context.Background(), d, target, diskimage.GrowNone)
	if err != nil {
		t.Fatal(err)
	}
	tgt, err := diskimage.CreateImageTarget(filepath.Join(t.TempDir(), "dst.img"), target)
	if err != nil {
		t.Fatal(err)
	}
	defer tgt.Close() //nolint:errcheck // a temp file of the test
	ctx, cancel := context.WithCancel(context.Background())
	ctx = progress.WithSink(ctx, func(float64) { cancel() })
	_, err = diskimage.Clone(ctx, diskimage.CloneOptions{Source: d, Plan: plan, Target: tgt})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want the clone cancelled", err)
	}
}

func TestPlanCloneRefusesASmallerTarget(t *testing.T) {
	src := newTestDisk(t, t.TempDir(), "SRC", 4<<20)
	d, err := diskimage.OpenImage(diskimage.ImageFile{Path: src.path, Identity: src.id})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close() //nolint:errcheck // opened for reading only
	_, err = diskimage.PlanClone(context.Background(), d, diskimage.Identity{Serial: "DST", Size: 4<<20 - 512, Sector: 512}, diskimage.GrowNone)
	if !errors.Is(err, diskimage.ErrTargetTooSmall) {
		t.Fatalf("got %v, want the target refused as too small", err)
	}
}

func TestCloneRefusesATargetThePlanWasNotMadeFor(t *testing.T) {
	src := newTestDisk(t, t.TempDir(), "SRC", 4<<20)
	d, err := diskimage.OpenImage(diskimage.ImageFile{Path: src.path, Identity: src.id})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close() //nolint:errcheck // opened for reading only
	planned := diskimage.Identity{Serial: "DST", Model: "New Disk", Size: int64(len(src.data)), Sector: 512}
	plan, err := diskimage.PlanClone(context.Background(), d, planned, diskimage.GrowNone)
	if err != nil {
		t.Fatal(err)
	}
	other := planned
	other.Serial = "OTHER"
	tgt, err := diskimage.CreateImageTarget(filepath.Join(t.TempDir(), "dst.img"), other)
	if err != nil {
		t.Fatal(err)
	}
	defer tgt.Close() //nolint:errcheck // a temp file of the test
	if _, err := diskimage.Clone(context.Background(), diskimage.CloneOptions{Source: d, Plan: plan, Target: tgt}); err == nil {
		t.Fatal("the clone went onto another disk than the one planned")
	}
}

func TestCheckCloneRefusals(t *testing.T) {
	src := diskimage.Identity{Serial: "S1", Model: "Fast SSD", Size: 1 << 30, Sector: 512}
	for _, c := range []struct {
		name   string
		target diskimage.Identity
		boot   bool
		want   error
	}{
		{"another disk", diskimage.Identity{Serial: "T1", Model: "Fast SSD", Size: 2 << 30, Sector: 512}, false, nil},
		{"the source itself", src, false, diskimage.ErrCloneSameDisk},
		{"the source under another size report", diskimage.Identity{Serial: "S1", Model: "Fast SSD", Size: 2 << 30}, false, diskimage.ErrCloneSameDisk},
		{"the disk the system runs from", diskimage.Identity{Serial: "T1", Model: "Fast SSD", Size: 2 << 30}, true, diskimage.ErrTargetBoot},
		{"a disk without a serial that looks like the source", diskimage.Identity{GUID: "G", Model: "Fast SSD", Size: 1 << 30}, false, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			if err := diskimage.CheckClone(src, c.target, c.boot); !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
		})
	}
	noSerial := diskimage.Identity{GUID: "G", Model: "Fast SSD", Size: 1 << 30}
	if err := diskimage.CheckClone(noSerial, noSerial, false); !errors.Is(err, diskimage.ErrCloneSameDisk) {
		t.Fatalf("a disk known by its GUID alone is not told apart from itself: %v", err)
	}
}
