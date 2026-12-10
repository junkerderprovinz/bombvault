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

func attach(t *testing.T, file string) string {
	t.Helper()
	dev := sh(t, "losetup -fP --show "+file+" && udevadm settle")
	t.Cleanup(func() { _ = exec.Command("losetup", "-d", dev).Run() }) //nolint:gosec // G204: a loop device the lab attached
	return dev
}

// loopTarget is an image file as a restore target that grows a file system
// on the loop device of the finished image.
type loopTarget struct {
	diskimage.Target
	file string
	t    *testing.T
}

func (l loopTarget) GrowFileSystem(ctx context.Context, p diskimage.Partition) error {
	dev := attach(l.t, l.file)
	defer exec.Command("losetup", "-d", dev).Run() //nolint:errcheck,gosec // the cleanup detaches it as well
	return diskimage.GrowDeviceFileSystem(ctx, fmt.Sprintf("%sp%d", dev, p.Index), p.FS)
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
			sh(t, fmt.Sprintf("truncate -s 384M %s && sgdisk -q -n1:2048:0 -t1:8300 %s && mkdir %s", src, src, mnt))
			dev := attach(t, src)
			sh(t, fmt.Sprintf("%s %sp1 && mount -t %s %sp1 %s && echo kept > %s/file && umount %s", c.mkfs, dev, c.mount, dev, mnt, mnt, mnt))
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

			dev = attach(t, dst)
			out := sh(t, fmt.Sprintf("mount -t %s %sp1 %s && cat %s/file && df -B1 --output=size %s | tail -1 && umount %s", c.mount, dev, mnt, mnt, mnt, mnt))
			lines := strings.Split(out, "\n")
			size, _ := strconv.ParseInt(strings.TrimSpace(lines[len(lines)-1]), 10, 64)
			if lines[0] != "kept" || size < 680<<20 {
				t.Fatalf("the restored file system holds %q and %d bytes, want the file and nearly 768 MiB", lines[0], size)
			}
		})
	}
}
