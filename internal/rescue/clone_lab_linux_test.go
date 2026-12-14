//go:build imagelab

package rescue_test

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/diskimagetest"
	"github.com/junkerderprovinz/bombvault/internal/rescue"
)

// These tests clone one loop device onto another with real partclone, a real
// ext4 file system and the exclusive open of a real block device. They need
// root on a machine of their own: they run on a throwaway CI runner or in
// the test bank, never on a workstation.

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

// loop attaches size bytes of file from start as a loop device and detaches
// it when the test ends.
func loop(t *testing.T, file string, start, size int64) string {
	t.Helper()
	args := "-f --show"
	if size > 0 {
		args += fmt.Sprintf(" -o %d --sizelimit %d", start, size)
	}
	dev := sh(t, fmt.Sprintf("losetup %s %s", args, file))
	t.Cleanup(func() { _ = exec.Command("losetup", "-d", dev).Run() }) //nolint:gosec // G204: a loop device the lab attached
	return dev
}

// lsblkRun answers lsblk with the lab's two disks, since the real one lists
// the loop devices under other names, and runs everything else for real.
type lsblkRun struct {
	rescue.Exec
	json string
}

func (l lsblkRun) Run(ctx context.Context, name string, args ...string) (string, error) {
	if name == "lsblk" {
		return l.json, nil
	}
	return l.Exec.Run(ctx, name, args...)
}

func fileSums(t *testing.T, dir string) map[string][32]byte {
	t.Helper()
	sums := map[string][32]byte{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.Contains(p, "lost+found") {
			return err
		}
		b, err := os.ReadFile(p) //nolint:gosec // G304: a file of the lab's file system
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		sums[rel] = sha256.Sum256(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return sums
}

func partSum(t *testing.T, dev string, p diskimage.Partition) [32]byte {
	t.Helper()
	f, err := os.Open(dev) //nolint:gosec // G304: a loop device the lab attached
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // read only
	h := sha256.New()
	if _, err := io.Copy(h, io.NewSectionReader(f, p.Start, p.Size)); err != nil {
		t.Fatal(err)
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

func readLayout(t *testing.T, dev string) diskimage.Layout {
	t.Helper()
	f, err := os.Open(dev) //nolint:gosec // G304: a loop device the lab attached
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // read only
	fi, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil || size == 0 {
		t.Fatalf("size of %s fi=%v: %v", dev, fi.Mode(), err)
	}
	l, err := diskimage.ReadLayout(f, diskimage.Identity{Size: size, Sector: 512})
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestTheStickClonesALoopDiskWithRealPartcloneOntoAnEqualAndABiggerOne(t *testing.T) {
	labOnly(t)
	for _, c := range []struct {
		name string
		size int64
	}{{"equal", 64 * cloneMiB}, {"bigger", 128 * cloneMiB}} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			srcFile, dstFile := filepath.Join(dir, "src.img"), filepath.Join(dir, "dst.img")
			img := make([]byte, 64*cloneMiB)
			diskimagetest.WriteGPT(img, []diskimagetest.Part{
				{First: 2048, Last: 98303, Type: diskimagetest.TypeBasicData, Name: "root"},
				{First: 98304, Last: 131037, Type: diskimagetest.TypeBasicData, Name: "raw"},
			})
			r := rand.New(rand.NewPCG(5, 9)) //nolint:gosec // G404: a fixed seed, so a failure repeats
			for i := 98304 * 512; i < 131038*512; i++ {
				img[i] = byte(r.Uint32()) //nolint:gosec // G115: random bytes
			}
			if err := os.WriteFile(srcFile, img, 0o600); err != nil {
				t.Fatal(err)
			}
			f, err := os.Create(dstFile) //nolint:gosec // G304: a file under the test's folder
			if err != nil {
				t.Fatal(err)
			}
			if err := f.Truncate(c.size); err != nil {
				t.Fatal(err)
			}
			_ = f.Close()

			src := loop(t, srcFile, 0, 0)
			dst := loop(t, dstFile, 0, 0)
			part1 := loop(t, srcFile, 2048*512, (98304-2048)*512)
			sh(t, "mkfs.ext4 -q -F "+part1)
			mnt := filepath.Join(dir, "mnt")
			sh(t, fmt.Sprintf("mkdir -p %s && mount %s %s", mnt, part1, mnt))
			for i := range 30 {
				name := filepath.Join(mnt, fmt.Sprintf("d%d", i%3), fmt.Sprintf("f%02d", i))
				if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil { //nolint:gosec // G301: lab folder
					t.Fatal(err)
				}
				b := make([]byte, 32<<10+r.IntN(1<<20))
				for j := range b {
					b[j] = byte(r.Uint32()) //nolint:gosec // G115: random bytes
				}
				if err := os.WriteFile(name, b, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			want := fileSums(t, mnt)
			sh(t, "sync && umount "+mnt)

			root := computer(t)
			root.disk(t, "vdb", "LABSRC", "Lab source", int64(len(img)), "vdb1", "vdb2")
			root.file(t, "sys/block/vdb/vdb2/partition", "2\n")
			root.disk(t, "vdc", "LABDST", "Lab target", c.size)
			if err := os.MkdirAll(filepath.Join(string(root), "dev"), 0o755); err != nil { //nolint:gosec // G301: lab folder
				t.Fatal(err)
			}
			for link, dev := range map[string]string{"vdb": src, "vdb1": part1, "vdb2": loop(t, srcFile, 98304*512, (131038-98304)*512), "vdc": dst} {
				if err := os.Symlink(dev, filepath.Join(string(root), "dev", link)); err != nil && !os.IsExist(err) {
					t.Fatal(err)
				}
			}
			lsblk := fmt.Sprintf(`{"blockdevices":[
 {"name":"sda","partn":null,"size":32000000000,"fstype":"iso9660","label":"BOMBVAULT","parttype":null,"children":[
  {"name":"sda1","partn":1,"size":900000000,"fstype":"iso9660","label":"BOMBVAULT","parttype":null}]},
 {"name":"vdb","partn":null,"size":%d,"fstype":null,"label":null,"parttype":null,"children":[
  {"name":"vdb1","partn":1,"size":%d,"fstype":"ext4","label":null,"parttype":"0fc63daf-8483-4772-8e79-3d69d8477de4"},
  {"name":"vdb2","partn":2,"size":%d,"fstype":null,"label":null,"parttype":"0fc63daf-8483-4772-8e79-3d69d8477de4"}]},
 {"name":"vdc","partn":null,"size":%d,"fstype":null,"label":null,"parttype":null}
]}`, len(img), (98304-2048)*512, (131038-98304)*512, c.size)
			s := rescue.New(rescue.Options{Root: string(root), Run: lsblkRun{json: lsblk}, Work: t.TempDir(), Version: "10.9.0"})
			j, err := s.StartClone(context.Background(), rescue.CloneAsk{Source: "virtio-LABSRC", Target: "virtio-LABDST"})
			if err != nil {
				t.Fatal(err)
			}
			if job := waitForJob(t, s, j, "done", "failed"); job.Phase != "done" {
				t.Fatalf("the clone ended as %+v", job)
			}

			got, orig := readLayout(t, dst), readLayout(t, src)
			if len(got.Partitions) != len(orig.Partitions) {
				t.Fatalf("the clone has %d partitions, the source %d", len(got.Partitions), len(orig.Partitions))
			}
			for i, p := range got.Partitions {
				if p.Start != orig.Partitions[i].Start || p.Size != orig.Partitions[i].Size {
					t.Errorf("partition %d lies at %d+%d on the clone, at %d+%d on the source", p.Index, p.Start, p.Size, orig.Partitions[i].Start, orig.Partitions[i].Size)
				}
			}
			if partSum(t, dst, got.Partitions[1]) != partSum(t, src, orig.Partitions[1]) {
				t.Error("the raw partition differs between the source and the clone")
			}

			copied := loop(t, dstFile, got.Partitions[0].Start, got.Partitions[0].Size)
			sh(t, "e2fsck -f -n "+copied)
			sh(t, fmt.Sprintf("mount -o ro %s %s", copied, mnt))
			have := fileSums(t, mnt)
			sh(t, "umount "+mnt)
			if len(have) != len(want) {
				t.Fatalf("the clone holds %d files, the source %d", len(have), len(want))
			}
			for name, sum := range want {
				if have[name] != sum {
					t.Errorf("%s differs on the clone", name)
				}
			}
		})
	}
}
