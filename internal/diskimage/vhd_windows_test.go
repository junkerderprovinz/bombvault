package diskimage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The tests in this file make VHDX files with diskpart, attach them and take
// real shadow copies, so they need an elevated Windows. They run when
// BOMBVAULT_VHD_TESTS is set, which the Windows CI job does.
func needVHD(t *testing.T) {
	t.Helper()
	if os.Getenv("BOMBVAULT_VHD_TESTS") == "" {
		t.Skip("set BOMBVAULT_VHD_TESTS on an elevated Windows to run the VHDX tests")
	}
}

type vhd struct {
	path  string
	mount string
	disk  int
}

func diskpart(t *testing.T, script string) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "script.txt")
	if err := os.WriteFile(f, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("diskpart", "/s", f).CombinedOutput() //nolint:gosec // G204: a script the test wrote
	if err != nil {
		t.Fatalf("diskpart: %v\n%s\nscript:\n%s", err, out, script)
	}
	return string(out)
}

func diskNumber(t *testing.T, path string) int {
	t.Helper()
	var last error
	for range 20 {
		query := fmt.Sprintf("(Get-DiskImage -ImagePath '%s' | Get-Disk).Number", path)
		out, err := exec.Command("powershell", "-NoProfile", "-Command", query).Output() //nolint:gosec // G204: a path under the test's temp folder
		if n, perr := strconv.Atoi(strings.TrimSpace(string(out))); err == nil && perr == nil {
			return n
		}
		last = err
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("no disk number for %s: %v", path, last)
	return 0
}

// newSystemLikeVHD makes a GPT disk laid out much as Windows lays out its
// own: the reserved partition diskpart puts first, an EFI system partition
// and an NTFS data volume, the third partition, mounted on a folder.
func newSystemLikeVHD(t *testing.T, dir, name string, mb int) *vhd {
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
create partition primary
format quick fs=ntfs label="Data"
assign mount="%s"
`, v.path, mb, v.path, v.mount))
	v.disk = diskNumber(t, v.path)
	t.Cleanup(func() { v.detach(t) })
	return v
}

// newBlankVHD makes an attached disk with nothing on it.
func newBlankVHD(t *testing.T, dir, name string, mb int) *vhd {
	t.Helper()
	v := &vhd{path: filepath.Join(dir, name+".vhdx")}
	diskpart(t, fmt.Sprintf("create vdisk file=\"%s\" maximum=%d type=expandable\nselect vdisk file=\"%s\"\nattach vdisk\n", v.path, mb, v.path))
	v.disk = diskNumber(t, v.path)
	t.Cleanup(func() { v.detach(t) })
	return v
}

func (v *vhd) detach(t *testing.T) {
	t.Helper()
	f := filepath.Join(t.TempDir(), "detach.txt")
	_ = os.WriteFile(f, []byte(fmt.Sprintf("select vdisk file=\"%s\"\ndetach vdisk noerr\n", v.path)), 0o600)
	_ = exec.Command("diskpart", "/s", f).Run() //nolint:gosec // G204: a script the test wrote
}

// reattach attaches the disk again and mounts its NTFS volume on a folder,
// so its files can be read.
func (v *vhd) reattach(t *testing.T, mount string) {
	t.Helper()
	if err := os.MkdirAll(mount, 0o700); err != nil {
		t.Fatal(err)
	}
	diskpart(t, fmt.Sprintf("select vdisk file=\"%s\"\nattach vdisk\n", v.path))
	v.disk = diskNumber(t, v.path)
	diskpart(t, fmt.Sprintf("select disk %d\nonline disk noerr\nattributes disk clear readonly noerr\nselect partition 3\nassign mount=\"%s\"\n", v.disk, mount))
	v.mount = mount
}

// fillFiles writes files of random content and deletes some again, so the
// volume has used clusters, free clusters that once held data, and files
// spread over the disk.
func fillFiles(t *testing.T, root string, seed uint64) map[string][32]byte {
	t.Helper()
	r := rand.New(rand.NewPCG(seed, 7)) //nolint:gosec // G404: a fixed seed, so a failure repeats
	sums := map[string][32]byte{}
	for i := range 40 {
		name := filepath.Join(root, "dir"+strconv.Itoa(i%4), fmt.Sprintf("file%02d.bin", i))
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		b := make([]byte, 64<<10+r.IntN(4<<20))
		for j := range b {
			b[j] = byte(r.Uint32()) //nolint:gosec // G115: random bytes
		}
		if err := os.WriteFile(name, b, 0o600); err != nil {
			t.Fatal(err)
		}
		if i%5 == 4 {
			if err := os.Remove(name); err != nil {
				t.Fatal(err)
			}
			continue
		}
		sums[name] = sha256.Sum256(b)
	}
	return sums
}

// treeSums hashes every file on the volume mounted at mount. It walks the
// volume by its GUID path, since Go can't list a mount folder itself.
func treeSums(t *testing.T, mount string) map[string][32]byte {
	t.Helper()
	root, err := volumeOfPath(mount + `\`)
	if err != nil {
		t.Fatal(err)
	}
	sums := map[string][32]byte{}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "System Volume Information" || d.Name() == "$RECYCLE.BIN" {
				return filepath.SkipDir
			}
			return nil
		}
		b, err := os.ReadFile(p) //nolint:gosec // G304: the test's own files
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		sums[rel] = sha256.Sum256(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return sums
}

func relSums(root string, sums map[string][32]byte) map[string][32]byte {
	out := map[string][32]byte{}
	for p, s := range sums {
		rel, _ := filepath.Rel(root, p)
		out[rel] = s
	}
	return out
}

func openOne(t *testing.T, src Source, disk int) Disk {
	t.Helper()
	id, err := identify(disk)
	if err != nil {
		t.Fatal(err)
	}
	disks, err := src.Open(context.Background(), []Identity{id})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = disks[0].Close() })
	return disks[0]
}

const segment = 8 << 20

// segmentHashes hashes the disk in segments as the image core sees it:
// bytes outside the used ranges read as zeros.
func segmentHashes(t *testing.T, d Disk) [][32]byte {
	t.Helper()
	used, err := d.Used(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	size := d.Layout().Identity.Size
	var out [][32]byte
	buf := make([]byte, segment)
	for off := int64(0); off < size; off += segment {
		n := min(segment, size-off)
		clear(buf)
		for _, r := range clip(used, off, n) {
			if _, err := d.ReadAt(buf[r.Off-off:r.Off-off+r.Len], r.Off); err != nil {
				t.Fatalf("read at %d: %v", r.Off, err)
			}
		}
		out = append(out, sha256.Sum256(buf[:n]))
	}
	return out
}

func copyImage(t *testing.T, d Disk, tgt Target) {
	t.Helper()
	l := d.Layout()
	used, err := d.Used(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tgt.WriteAt(l.Head, 0); err != nil {
		t.Fatal(err)
	}
	if len(l.Tail) > 0 {
		if _, err := tgt.WriteAt(l.Tail, l.Identity.Size-int64(len(l.Tail))); err != nil {
			t.Fatal(err)
		}
	}
	buf := make([]byte, readUnit)
	for _, r := range used {
		for off := r.Off; off < r.Off+r.Len; off += readUnit {
			n := min(readUnit, r.Off+r.Len-off)
			if _, err := d.ReadAt(buf[:n], off); err != nil {
				t.Fatalf("read at %d: %v", off, err)
			}
			if _, err := tgt.WriteAt(buf[:n], off); err != nil {
				t.Fatalf("write at %d: %v", off, err)
			}
		}
	}
	if err := tgt.Sync(); err != nil {
		t.Fatal(err)
	}
}

func TestAnImageOfAVHDXRestoresOntoAnotherAndAChangedRunTouchesFewSegments(t *testing.T) {
	needVHD(t)
	dir := t.TempDir()
	a := newSystemLikeVHD(t, dir, "a", 1024)
	want := relSums(a.mount, fillFiles(t, a.mount, 1))
	src := NewSource(filepath.Join(dir, "state"))

	d := openOne(t, src, a.disk)
	l := d.Layout()
	if l.Scheme != "gpt" || len(l.Partitions) != 3 {
		t.Fatalf("scheme %s, partitions %+v", l.Scheme, l.Partitions)
	}
	msr, esp, data := l.Partitions[0], l.Partitions[1], l.Partitions[2]
	if msr.Role != RoleMSR || esp.Role != RoleESP || esp.FS != "vfat" || data.Role != RoleData || data.FS != "ntfs" || data.Label != "Data" {
		t.Fatalf("partitions %+v", l.Partitions)
	}
	used, err := d.Used(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var total int64
	for _, r := range used {
		total += r.Len
	}
	t.Logf("used %d MiB of %d MiB in %d ranges", total>>20, l.Identity.Size>>20, len(used))
	if total > l.Identity.Size/2 {
		t.Fatalf("%d of %d bytes counted as used", total, l.Identity.Size)
	}
	first := segmentHashes(t, d)

	b := newBlankVHD(t, dir, "b", 1024)
	tgt, err := OpenTargetDisk(b.disk)
	if err != nil {
		t.Fatal(err)
	}
	copyImage(t, d, tgt)
	// Read back before Close: once Windows reads the new partition table it
	// mounts the volume, and NTFS notes the mount on it.
	restored, err := openSectorReader(physicalDrive(b.disk), 512)
	if err != nil {
		t.Fatal(err)
	}
	x, y := make([]byte, readUnit), make([]byte, readUnit)
	for _, r := range used {
		for off := r.Off; off < r.Off+r.Len; off += readUnit {
			n := min(readUnit, r.Off+r.Len-off)
			if _, err := d.ReadAt(x[:n], off); err != nil {
				t.Fatal(err)
			}
			if _, err := restored.ReadAt(y[:n], off); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(x[:n], y[:n]) {
				i := 0
				for x[i] == y[i] {
					i++
				}
				t.Fatalf("restored disk differs at %d+%d: %x vs %x", off, i, x[i:i+32], y[i:i+32])
			}
		}
	}
	_ = restored.Close()
	if err := tgt.Close(); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "state", "shadow-set")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("shadow set marker left behind: %v", err)
	}

	// The restored disk carries the same disk and partition IDs, so it only
	// comes online without the original attached.
	a.detach(t)
	b.detach(t)
	b.reattach(t, filepath.Join(dir, "b-mnt"))
	got := treeSums(t, b.mount)
	for name, sum := range want {
		if got[name] != sum {
			t.Errorf("%s differs after the restore", name)
		}
	}
	b.detach(t)

	a.reattach(t, filepath.Join(dir, "a-mnt2"))
	for _, i := range []int{1, 5, 13} {
		name := filepath.Join(a.mount, "dir1", fmt.Sprintf("file%02d.bin", i))
		f, err := os.OpenFile(name, os.O_WRONLY, 0) //nolint:gosec // G304: the test's own files
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.WriteAt([]byte("changed"), 4096); err != nil {
			t.Fatal(err)
		}
		_ = f.Close()
	}
	d = openOne(t, src, a.disk)
	second := segmentHashes(t, d)
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	changed := 0
	for i := range first {
		if first[i] != second[i] {
			changed++
		}
	}
	t.Logf("%d of %d segments changed", changed, len(first))
	if changed == 0 || changed > len(first)/8 {
		t.Fatalf("%d of %d segments changed after three small edits", changed, len(first))
	}
}

func TestASetLeftBehindIsSweptAtTheNextOpen(t *testing.T) {
	needVHD(t)
	dir := t.TempDir()
	a := newSystemLikeVHD(t, dir, "a", 1024)
	fillFiles(t, a.mount, 2)
	vols, err := volumesOn(map[int]bool{a.disk: true})
	if err != nil {
		t.Fatal(err)
	}
	var ntfsVols []volume
	for _, v := range vols {
		if v.fs == "ntfs" {
			ntfsVols = append(ntfsVols, v)
		}
	}
	state := filepath.Join(dir, "state")
	if err := os.MkdirAll(state, 0o700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(state, "shadow-set")
	old, err := createShadowSet(ntfsVols, marker)
	if err != nil {
		t.Fatal(err)
	}
	dev := old.devices[ntfsVols[0].path]

	d := openOne(t, NewSource(state), a.disk)
	if _, err := os.Stat(dev + `\`); err == nil {
		t.Error("the earlier shadow copy is still there")
	}
	_ = d.Close()
	_ = com.do(func() error { old.c.Release(); return nil })
}

func TestADroppedShadowCopyEndsTheReadWithAReason(t *testing.T) {
	needVHD(t)
	dir := t.TempDir()
	a := newSystemLikeVHD(t, dir, "a", 1024)
	fillFiles(t, a.mount, 3)
	d := openOne(t, NewSource(filepath.Join(dir, "state")), a.disk)
	defer d.Close() //nolint:errcheck // the set is gone already
	wd := d.(*winDisk)
	err := com.do(func() error {
		c, err := newComponents(vssCtxAll)
		if err != nil {
			return err
		}
		defer c.Release()
		return c.deleteSnapshots(wd.sess.set.id, vssObjectSnapshotSet)
	})
	if err != nil {
		t.Fatal(err)
	}
	data := wd.layout.Partitions[2]
	_, err = d.ReadAt(make([]byte, 1<<20), data.Start+data.Size/2)
	var lost *ShadowLostError
	if !errors.As(err, &lost) {
		t.Fatalf("got %v", err)
	}
	if _, err := io.ReadAll(io.NewSectionReader(d, 0, 4096)); err != nil {
		t.Fatalf("the disk start still reads from the disk itself: %v", err)
	}
}
