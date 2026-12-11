//go:build imagelab

package diskimage_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/diskimagetest"
)

// This test attaches a VHD and writes to it as a raw disk, so it needs an
// administrator on a machine of its own: it runs on a throwaway CI runner,
// never on a workstation.

func powershell(t *testing.T, script string) string {
	t.Helper()
	out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop'; "+script).CombinedOutput() //nolint:gosec // G204: the lab's own scripts
	if err != nil {
		t.Fatalf("%s\n%s%v", script, out, err)
	}
	return strings.TrimSpace(string(out))
}

func diskpartLines(t *testing.T, dir string, lines ...string) {
	t.Helper()
	if out, err := runDiskpart(dir, lines...); err != nil {
		t.Fatalf("diskpart %q\n%s%v", lines, out, err)
	}
}

func runDiskpart(dir string, lines ...string) ([]byte, error) {
	script := filepath.Join(dir, "diskpart.txt")
	if err := os.WriteFile(script, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		return nil, err
	}
	return exec.Command("diskpart", "/s", script).CombinedOutput() //nolint:gosec // G204: the lab's own script
}

// rawDisk is an attached VHD as a restore target, written sector by sector
// the way Windows wants a raw disk written.
type rawDisk struct {
	f      *os.File
	id     diskimage.Identity
	number int
}

func (d *rawDisk) WriteAt(p []byte, off int64) (int, error) {
	const sector = 512
	lo, hi := off/sector*sector, (off+int64(len(p))+sector-1)/sector*sector
	if lo == off && hi == off+int64(len(p)) {
		return d.f.WriteAt(p, off)
	}
	buf := make([]byte, hi-lo)
	if _, err := d.f.ReadAt(buf, lo); err != nil {
		return 0, err
	}
	copy(buf[off-lo:], p)
	if _, err := d.f.WriteAt(buf, lo); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (d *rawDisk) ReadAt(p []byte, off int64) (int, error) { return d.f.ReadAt(p, off) }
func (d *rawDisk) Identity() diskimage.Identity            { return d.id }
func (d *rawDisk) Sync() error                             { return d.f.Sync() }
func (d *rawDisk) Close() error                            { return d.f.Close() }

func (d *rawDisk) GrowFileSystem(ctx context.Context, p diskimage.Partition) error {
	return diskimage.GrowNTFSVolume(ctx, d.number, p.Index)
}

func TestALabRestoreGrowsTheNTFSVolumeIntoTheBiggerPartition(t *testing.T) {
	if os.Getenv("BV_IMAGELAB") != "1" {
		t.Skip("runs only as an administrator in the image lab")
	}
	vol := ntfsVolume(t)
	img := make([]byte, 32<<20)
	diskimagetest.WriteGPT(img, []diskimagetest.Part{{First: 2048, Last: 2048 + int64(len(vol))/512 - 1, Type: diskimagetest.TypeBasicData, Name: "Basic data partition"}})
	copy(img[2048*512:], vol)
	dir := t.TempDir()
	src := filepath.Join(dir, "src.img")
	if err := os.WriteFile(src, img, 0o600); err != nil {
		t.Fatal(err)
	}
	repo := newRepoRun(t, diskimage.ImageFile{Path: src, Identity: diskimage.Identity{Serial: "LAB1", Model: "Lab Disk", Sector: 512}})
	id, _ := repo.Latest()

	// The VHD lives outside the test's temporary folder: the runner is thrown
	// away afterwards, so a disk Windows keeps busy only costs a log line
	// rather than failing the folder's cleanup.
	vhdDir, err := os.MkdirTemp("", "fslab-")
	if err != nil {
		t.Fatal(err)
	}
	vhd := filepath.Join(vhdDir, "lab.vhd")
	diskpartLines(t, dir, "create vdisk file="+vhd+" maximum=256 type=fixed", "select vdisk file="+vhd, "attach vdisk")
	t.Cleanup(func() {
		if out, err := runDiskpart(dir, "select vdisk file="+vhd, "detach vdisk"); err != nil {
			t.Logf("detach %s: %s%v", vhd, out, err)
		}
		if err := os.RemoveAll(vhdDir); err != nil {
			t.Log(err)
		}
	})
	number, err := strconv.Atoi(powershell(t, fmt.Sprintf("(Get-DiskImage -ImagePath '%s' | Get-Disk).Number", vhd)))
	if err != nil {
		t.Fatal(err)
	}
	size, err := strconv.ParseInt(powershell(t, fmt.Sprintf("(Get-Disk -Number %d).Size", number)), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	// An offline disk takes raw writes; Windows would otherwise mount the
	// partition the moment its table lands and refuse the rest.
	diskpartLines(t, dir, fmt.Sprintf("select disk %d", number), "offline disk noerr", "attributes disk clear readonly noerr")

	f, err := os.OpenFile(fmt.Sprintf(`\\.\PhysicalDrive%d`, number), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	target := &rawDisk{f: f, id: diskimage.Identity{Serial: "LAB2", Model: "Lab Disk", Size: size, Sector: 512}, number: number}
	plan, err := diskimage.PlanRestore(context.Background(), repo, id, "", target.id, diskimage.GrowLast)
	if err != nil {
		t.Fatal(err)
	}
	res, err := diskimage.Restore(context.Background(), diskimage.RestoreOptions{Repo: repo, Plan: plan, Target: target})
	_ = f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Grown) != 1 || !res.Grown[0].Filled {
		t.Fatalf("grown = %+v", res.Grown)
	}
	got, err := strconv.ParseInt(powershell(t, fmt.Sprintf("(Get-Partition -DiskNumber %d -PartitionNumber 1 | Get-Volume).Size", number)), 10, 64)
	if err != nil || got < 200<<20 {
		t.Fatalf("the volume holds %d bytes after the restore (%v), want nearly 256 MiB", got, err)
	}
}
