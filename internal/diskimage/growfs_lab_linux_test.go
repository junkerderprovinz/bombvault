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

// These tests make file systems on loop devices and need root on a machine
// of their own: they run on a throwaway CI runner, never on a workstation.

func labOnly(t *testing.T) {
	t.Helper()
	if os.Getenv("BV_IMAGELAB") != "1" || os.Geteuid() != 0 {
		t.Skip("runs only as root in the image lab")
	}
}

func sh(t *testing.T, script string) string {
	t.Helper()
	out, err := exec.Command("sh", "-ec", script).CombinedOutput() //nolint:gosec // G204: the lab's own scripts
	if err != nil {
		t.Fatalf("%s\n%s%v", script, out, err)
	}
	return strings.TrimSpace(string(out))
}

// attach puts a byte range of file on a loop device of its own. A loop
// device with partition scanning gets its partition nodes from udev a moment
// later, which a test cannot wait for reliably.
func attach(t *testing.T, file string, start, size int64) string {
	t.Helper()
	dev := sh(t, fmt.Sprintf("losetup -f --show -o %d --sizelimit %d %s", start, size, file))
	t.Cleanup(func() { _ = exec.Command("losetup", "-d", dev).Run() }) //nolint:gosec // G204: a loop device the lab attached
	return dev
}

// firstPartition answers where partition 1 of a disk image lies, in bytes.
func firstPartition(t *testing.T, file string) (start, size int64) {
	t.Helper()
	f, err := os.Open(file) //nolint:gosec // G304: an image the test made
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // read only
	fi, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	l, err := diskimage.ReadLayout(f, diskimage.Identity{Size: fi.Size(), Sector: 512})
	if err != nil || len(l.Partitions) == 0 {
		t.Fatalf("the partition table of %s: %v", file, err)
	}
	return l.Partitions[0].Start, l.Partitions[0].Size
}

// loopTarget is an image file as a restore target that grows a file system
// on a loop device over the restored partition.
type loopTarget struct {
	diskimage.Target
	file string
	t    *testing.T
}

func (l loopTarget) GrowFileSystem(ctx context.Context, p diskimage.Partition) error {
	dev := attach(l.t, l.file, p.Start, p.Size)
	defer exec.Command("losetup", "-d", dev).Run() //nolint:errcheck,gosec // the cleanup detaches it as well
	return diskimage.GrowDeviceFileSystem(ctx, dev, p.FS)
}

func TestALabRestoreGrowsTheFileSystemIntoTheBiggerPartition(t *testing.T) {
	labOnly(t)
	for _, c := range []struct{ fs, mkfs, mount string }{
		{"ext4", "mkfs.ext4 -q", "ext4"},
		{"xfs", "mkfs.xfs -q", "xfs"},
		{"btrfs", "mkfs.btrfs -q", "btrfs"},
		{"ntfs", "mkntfs -Q -q", "ntfs-3g"},
	} {
		t.Run(c.fs, func(t *testing.T) {
			dir := t.TempDir()
			src, dst, mnt := filepath.Join(dir, "src.img"), filepath.Join(dir, "dst.img"), filepath.Join(dir, "mnt")
			img := make([]byte, 384<<20)
			diskimagetest.WriteGPT(img, []diskimagetest.Part{{First: 2048, Last: int64(len(img))/512 - 34, Type: diskimagetest.TypeBasicData, Name: "data"}})
			if err := os.WriteFile(src, img, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(mnt, 0o750); err != nil {
				t.Fatal(err)
			}
			start, size := firstPartition(t, src)
			dev := attach(t, src, start, size)
			sh(t, fmt.Sprintf("%s %s && mount -t %s %s %s && echo kept > %s/file && umount %s", c.mkfs, dev, c.mount, dev, mnt, mnt, mnt))
			sh(t, "losetup -d "+dev)

			repo := newRepoRun(t, diskimage.ImageFile{Path: src, Identity: diskimage.Identity{Serial: "LAB1", Model: "Lab Disk", Sector: 512}})
			id, _ := repo.Latest()
			target := diskimage.Identity{Serial: "LAB2", Model: "Lab Disk", Size: 768 << 20, Sector: 512}
			plan, err := diskimage.PlanRestore(context.Background(), repo, id, "", target, diskimage.GrowLast)
			if err != nil {
				t.Fatal(err)
			}
			tgt, err := diskimage.CreateImageTarget(dst, target)
			if err != nil {
				t.Fatal(err)
			}
			res, err := diskimage.Restore(context.Background(), diskimage.RestoreOptions{Repo: repo, Plan: plan, Target: loopTarget{Target: tgt, file: dst, t: t}})
			if err != nil {
				t.Fatal(err)
			}
			if err := tgt.Close(); err != nil {
				t.Fatal(err)
			}
			if len(res.Grown) != 1 || !res.Grown[0].Filled {
				t.Fatalf("grown = %+v", res.Grown)
			}

			start, size = firstPartition(t, dst)
			dev = attach(t, dst, start, size)
			out := sh(t, fmt.Sprintf("mount -t %s %s %s && cat %s/file && df -B1 --output=size %s | tail -1 && umount %s", c.mount, dev, mnt, mnt, mnt, mnt))
			lines := strings.Split(out, "\n")
			fsSize, _ := strconv.ParseInt(strings.TrimSpace(lines[len(lines)-1]), 10, 64)
			if lines[0] != "kept" || fsSize < 680<<20 {
				t.Fatalf("the restored file system holds %q and %d bytes, want the file and nearly 768 MiB", lines[0], fsSize)
			}
		})
	}
}
