package diskimage_test

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// These tests clone one attached VHDX onto another through the same raw disk
// target a restore uses, so they need an elevated Windows. They run when
// BOMBVAULT_CLONE_TESTS is set, which the Windows CI job does.
func needClone(t *testing.T) {
	t.Helper()
	if os.Getenv("BOMBVAULT_CLONE_TESTS") == "" {
		t.Skip("set BOMBVAULT_CLONE_TESTS on an elevated Windows to run the clone tests")
	}
}

// newRecoveryVHD makes a GPT disk with an EFI partition, an NTFS data
// volume mounted on a folder and an NTFS recovery partition last, the way a
// Windows machine lays out its disk.
func newRecoveryVHD(t *testing.T, dir, name string, mb int) *vhd {
	t.Helper()
	v := &vhd{path: filepath.Join(dir, name+".vhdx"), mount: filepath.Join(dir, name+"-mnt")}
	if err := os.MkdirAll(v.mount, 0o700); err != nil {
		t.Fatal(err)
	}
	diskpart(t, fmt.Sprintf(`create vdisk file="%s" maximum=%d type=expandable
select vdisk file="%s"
attach vdisk
convert gpt
create partition efi size=100
format quick fs=fat32 label="SYSTEM"
create partition primary size=700
format quick fs=ntfs label="Data"
assign mount="%s"
create partition primary size=100
format quick fs=ntfs label="Recovery"
set id="de94bba4-06d1-4d40-a16a-bfd50179d6ac" override
gpt attributes=0x8000000000000001
`, v.path, mb, v.path, v.mount))
	v.disk = diskNumber(t, v.path)
	t.Cleanup(func() { v.detach(t) })
	return v
}

// usedSums hashes the blocks in use of every partition, reading the data of
// a partition at its position on each disk.
func usedSums(t *testing.T, r io.ReaderAt, parts []diskimage.Partition, used []diskimage.Range) [][32]byte {
	t.Helper()
	out := make([][32]byte, len(parts))
	for i, p := range parts {
		h := sha256.New()
		for _, u := range used {
			lo, hi := max(u.Off, p.Start), min(u.Off+u.Len, p.Start+p.Size)
			if lo >= hi {
				continue
			}
			buf := make([]byte, hi-lo)
			if _, err := r.ReadAt(buf, lo); err != nil {
				t.Fatalf("read partition %d at %d: %v", p.Index, lo, err)
			}
			h.Write(buf)
		}
		copy(out[i][:], h.Sum(nil))
	}
	return out
}

func cloneVHD(t *testing.T, src diskimage.Source, from, to *vhd, grow string) (diskimage.Disk, []diskimage.Range, diskimage.Layout, io.ReaderAt) {
	t.Helper()
	ctx := context.Background()
	disk := openOne(t, src, from.disk)
	used, err := disk.Used(ctx)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := diskimage.PlanClone(ctx, disk, identity(t, to.disk), grow)
	if err != nil {
		t.Fatal(err)
	}
	tgt, err := diskimage.OpenTargetDiskForTest(to.disk)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tgt.Close() })
	if _, err := diskimage.Clone(ctx, diskimage.CloneOptions{Source: disk, Plan: plan, Target: tgt}); err != nil {
		t.Fatal(err)
	}
	back, ok := tgt.(io.ReaderAt)
	if !ok {
		t.Fatal("the raw disk target cannot be read back")
	}
	l, err := diskimage.ReadLayout(back, tgt.Identity())
	if err != nil {
		t.Fatal(err)
	}
	return disk, used, l, back
}

func TestCloningAWindowsDiskOntoAnEqualDiskKeepsEveryPartitionsData(t *testing.T) {
	needClone(t)
	dir := t.TempDir()
	a := newRecoveryVHD(t, dir, "a", 1024)
	fillFiles(t, a.mount, 11)
	b := newBlankVHD(t, dir, "b", 1024)

	disk, used, got, back := cloneVHD(t, diskimage.NewSource(filepath.Join(dir, "state")), a, b, diskimage.GrowNone)
	want := disk.Layout().Partitions
	if len(got.Partitions) != len(want) {
		t.Fatalf("the clone has %d partitions, the source %d", len(got.Partitions), len(want))
	}
	for i, p := range got.Partitions {
		if p.Start != want[i].Start || p.Size != want[i].Size || p.Type != want[i].Type {
			t.Errorf("partition %d is %+v on the clone, want %+v", i+1, p, want[i])
		}
	}
	src := usedSums(t, disk, want, used)
	dst := usedSums(t, back, got.Partitions, used)
	for i := range src {
		if src[i] != dst[i] {
			t.Errorf("partition %d differs between the source and the clone", i+1)
		}
	}
}

func TestCloningAWindowsDiskOntoABiggerOneGrowsTheLastPartitionAndKeepsTheData(t *testing.T) {
	needClone(t)
	dir := t.TempDir()
	a := newRecoveryVHD(t, dir, "a", 1024)
	fillFiles(t, a.mount, 12)
	b := newBlankVHD(t, dir, "b", 1536)

	disk, used, got, back := cloneVHD(t, diskimage.NewSource(filepath.Join(dir, "state")), a, b, diskimage.GrowLast)
	want := disk.Layout().Partitions
	if len(got.Partitions) != len(want) {
		t.Fatalf("the clone has %d partitions, the source %d", len(got.Partitions), len(want))
	}
	last := got.Partitions[len(got.Partitions)-1]
	if last.Size <= want[len(want)-1].Size {
		t.Errorf("the last partition holds %d bytes, want it bigger than the source's %d", last.Size, want[len(want)-1].Size)
	}
	// The grown partition reaches over the end of the source disk, which
	// counts as used, so each partition is compared in the source's size.
	kept := slices.Clone(got.Partitions)
	for i := range kept {
		kept[i].Size = want[i].Size
	}
	src := usedSums(t, disk, want, used)
	dst := usedSums(t, back, kept, used)
	for i := range src {
		if src[i] != dst[i] {
			t.Errorf("partition %d differs between the source and the clone", i+1)
		}
	}
}
