package diskimage_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/diskimagetest"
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

func diskOffline(t *testing.T, disk int) bool {
	t.Helper()
	query := fmt.Sprintf("(Get-Disk -Number %d).IsOffline", disk)
	out, err := exec.Command("powershell", "-NoProfile", "-Command", query).Output() //nolint:gosec // G204: a disk number the test made
	if err != nil {
		t.Fatalf("ask whether disk %d is offline: %v", disk, err)
	}
	return strings.TrimSpace(string(out)) == "True"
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
	root, err := diskimage.VolumeOfMountForTest(mount + `\`)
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

func identity(t *testing.T, disk int) diskimage.Identity {
	t.Helper()
	id, err := diskimage.IdentifyForTest(disk)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func openOne(t *testing.T, src diskimage.Source, disk int) diskimage.Disk {
	t.Helper()
	disks, err := src.Open(context.Background(), []diskimage.Identity{identity(t, disk)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = disks[0].Close() })
	return disks[0]
}

func restoreOnto(t *testing.T, repo diskimage.Repo, snap, key string, disk int, twoWay bool) diskimage.RestoreResult {
	t.Helper()
	ctx := context.Background()
	plan, err := diskimage.PlanRestore(ctx, repo, snap, key, identity(t, disk), "")
	if err != nil {
		t.Fatal(err)
	}
	tgt, err := diskimage.OpenTargetDiskForTest(disk)
	if err != nil {
		t.Fatal(err)
	}
	res, err := diskimage.Restore(ctx, diskimage.RestoreOptions{Repo: repo, Plan: plan, Target: tgt, TwoWay: twoWay})
	if cerr := tgt.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestAWindowsDiskImagedThroughVSSRestoresOntoAnotherAndAChangedRunStoresLittle(t *testing.T) {
	needVHD(t)
	ctx := context.Background()
	dir := t.TempDir()
	a := newSystemLikeVHD(t, dir, "a", 1024)
	want := relSums(a.mount, fillFiles(t, a.mount, 1))
	state := filepath.Join(dir, "state")
	src := diskimage.NewSource(state)

	describer := src.(interface {
		Describe(context.Context, diskimage.Identity) (diskimage.Layout, error)
	})
	l, err := describer.Describe(ctx, identity(t, a.disk))
	if err != nil {
		t.Fatal(err)
	}
	if l.Scheme != diskimage.SchemeGPT || len(l.Partitions) != 3 {
		t.Fatalf("scheme %s, partitions %+v", l.Scheme, l.Partitions)
	}
	roles := map[string]diskimage.Partition{}
	for _, p := range l.Partitions {
		roles[p.Role] = p
	}
	if roles[diskimage.RoleMSR].Size == 0 || roles[diskimage.RoleESP].FS != "vfat" || roles[diskimage.RoleData].FS != "ntfs" || roles[diskimage.RoleData].Label != "Data" {
		t.Fatalf("partitions %+v", l.Partitions)
	}

	repo := diskimagetest.NewRepo()
	opts := diskimage.BackupOptions{
		SetID: "vhd", Source: src, Disks: []diskimage.Identity{identity(t, a.disk)}, Repo: repo,
		StageDir: filepath.Join(dir, "stage"), CacheDir: filepath.Join(dir, "cache"),
	}
	first, err := diskimage.Backup(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	d1 := first.Disks[0]
	t.Logf("first run: %s, %d MiB used, %d of %d segments stored", d1.Mode, d1.Used>>20, d1.Stored, d1.Segments)
	if d1.Mode != diskimage.ModeFull || d1.Used > l.Identity.Size/2 {
		t.Fatalf("first run %+v", d1)
	}
	if _, err := os.Stat(filepath.Join(state, "shadow-set")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("shadow set marker left behind: %v", err)
	}

	b := newBlankVHD(t, dir, "b", 1024)
	restoreOnto(t, repo, first.Summary.SnapshotID, d1.Key, b.disk, false)
	if !diskOffline(t, b.disk) {
		t.Fatal("the restored copy came online next to the disk it was imaged from")
	}
	// A two-way restore hashes the target against the image; finding every
	// segment equal shows the restore wrote the image byte for byte.
	again := restoreOnto(t, repo, first.Summary.SnapshotID, d1.Key, b.disk, true)
	if again.Written != 0 {
		t.Fatalf("%d of %d segments differ from the image after the restore", again.Written, again.Written+again.Equal)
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
	second, err := diskimage.Backup(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	d2 := second.Disks[0]
	t.Logf("second run: %s, %d of %d segments stored, %d bytes", d2.Mode, d2.Stored, d2.Segments, second.Summary.Bytes)
	if d2.Mode != diskimage.ModeChanged || d2.Stored == 0 || d2.Stored*10 > d1.Stored {
		t.Fatalf("second run after three small edits: %+v, first stored %d", d2, d1.Stored)
	}
}

func TestASetLeftBehindIsSweptAtTheNextOpen(t *testing.T) {
	needVHD(t)
	dir := t.TempDir()
	a := newSystemLikeVHD(t, dir, "a", 1024)
	fillFiles(t, a.mount, 2)
	state := filepath.Join(dir, "state")
	dev, release, err := diskimage.LeaveShadowSetForTest(a.disk, state)
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	d := openOne(t, diskimage.NewSource(state), a.disk)
	if _, err := os.Stat(dev + `\`); err == nil {
		t.Error("the earlier shadow copy is still there")
	}
	_ = d.Close()
}

func TestADroppedShadowCopyEndsTheReadWithAReason(t *testing.T) {
	needVHD(t)
	dir := t.TempDir()
	a := newSystemLikeVHD(t, dir, "a", 1024)
	fillFiles(t, a.mount, 3)
	d := openOne(t, diskimage.NewSource(filepath.Join(dir, "state")), a.disk)
	if err := diskimage.DropShadowSetForTest(d); err != nil {
		t.Fatal(err)
	}
	var data diskimage.Partition
	for _, p := range d.Layout().Partitions {
		if p.FS == "ntfs" {
			data = p
		}
	}
	_, err := d.ReadAt(make([]byte, 1<<20), data.Start+data.Size/2)
	var lost *diskimage.ShadowLostError
	if !errors.As(err, &lost) {
		t.Fatalf("got %v", err)
	}
	if _, err := io.ReadAll(io.NewSectionReader(d, 0, 4096)); err != nil {
		t.Fatalf("the disk start still reads from the disk itself: %v", err)
	}
}

// TestAnUnlockedBitLockerVolumeRestoresDecrypted turns BitLocker on for the
// data volume, which the CI runners cannot, so it runs only with
// BOMBVAULT_BITLOCKER_TESTS set as well.
func TestAnUnlockedBitLockerVolumeRestoresDecrypted(t *testing.T) {
	needVHD(t)
	if os.Getenv("BOMBVAULT_BITLOCKER_TESTS") == "" {
		t.Skip("set BOMBVAULT_BITLOCKER_TESTS where BitLocker can encrypt a VHDX")
	}
	ctx := context.Background()
	dir := t.TempDir()
	a := newSystemLikeVHD(t, dir, "a", 1024)
	want := relSums(a.mount, fillFiles(t, a.mount, 3))
	vol, err := diskimage.VolumeOfMountForTest(a.mount + `\`)
	if err != nil {
		t.Fatal(err)
	}
	script := fmt.Sprintf(`$pw = ConvertTo-SecureString 'Bv-Test-Only-1' -AsPlainText -Force
Enable-BitLocker -MountPoint '%[1]s' -PasswordProtector -Password $pw -UsedSpaceOnly -SkipHardwareTest | Out-Null
while ((Get-BitLockerVolume -MountPoint '%[1]s').VolumeStatus -ne 'FullyEncrypted') { Start-Sleep -Seconds 1 }`, vol)
	if out, err := exec.Command("powershell", "-NoProfile", "-Command", script).CombinedOutput(); err != nil { //nolint:gosec // G204: a volume path of the test's own disk
		t.Fatalf("turning BitLocker on: %v\n%s", err, out)
	}

	src := diskimage.NewSource(filepath.Join(dir, "state"))
	repo := diskimagetest.NewRepo()
	res, err := diskimage.Backup(ctx, diskimage.BackupOptions{
		SetID: "bitlocker", Source: src, Disks: []diskimage.Identity{identity(t, a.disk)}, Repo: repo,
		StageDir: filepath.Join(dir, "stage"), CacheDir: filepath.Join(dir, "cache"),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, snap := repo.Latest()
	var stored diskimage.Layout
	if err := json.Unmarshal(snap.Files[res.Disks[0].Key+"/layout/layout.json"].Content(), &stored); err != nil {
		t.Fatal(err)
	}
	var data diskimage.Partition
	for _, p := range stored.Partitions {
		if p.Role == diskimage.RoleData {
			data = p
		}
	}
	if !data.BitLocker {
		t.Fatalf("the image does not record BitLocker on %+v", data)
	}

	b := newBlankVHD(t, dir, "b", 1024)
	restoreOnto(t, repo, res.Summary.SnapshotID, res.Disks[0].Key, b.disk, false)
	a.detach(t)
	b.detach(t)
	b.reattach(t, filepath.Join(dir, "b-mnt"))
	got := treeSums(t, b.mount)
	for name, sum := range want {
		if got[name] != sum {
			t.Errorf("%s differs after the restore", name)
		}
	}
	l, err := src.(interface {
		Describe(context.Context, diskimage.Identity) (diskimage.Layout, error)
	}).Describe(ctx, identity(t, b.disk))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range l.Partitions {
		if p.Role == diskimage.RoleData && (p.BitLocker || p.FS != "ntfs") {
			t.Fatalf("restored data partition %+v, want plain NTFS", p)
		}
	}
}

func restoreGrowing(t *testing.T, repo diskimage.Repo, snap, key string, disk int) diskimage.RestoreResult {
	t.Helper()
	ctx := context.Background()
	plan, err := diskimage.PlanRestore(ctx, repo, snap, key, identity(t, disk), diskimage.GrowLast)
	if err != nil {
		t.Fatal(err)
	}
	tgt, err := diskimage.OpenTargetDiskForTest(disk)
	if err != nil {
		t.Fatal(err)
	}
	res, err := diskimage.Restore(ctx, diskimage.RestoreOptions{Repo: repo, Plan: plan, Target: tgt})
	if cerr := tgt.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Grown) != 1 {
		t.Fatalf("grown partitions %+v, want the data partition", res.Grown)
	}
	return res
}

func TestARestoreOntoABiggerDiskGrowsTheNTFSVolumeOnceTheOriginalIsGone(t *testing.T) {
	needVHD(t)
	ctx := context.Background()
	dir := t.TempDir()
	a := newSystemLikeVHD(t, dir, "a", 512)
	want := relSums(a.mount, fillFiles(t, a.mount, 4))
	repo := diskimagetest.NewRepo()
	res, err := diskimage.Backup(ctx, diskimage.BackupOptions{
		SetID: "grow", Source: diskimage.NewSource(filepath.Join(dir, "state")), Disks: []diskimage.Identity{identity(t, a.disk)}, Repo: repo,
		StageDir: filepath.Join(dir, "stage"), CacheDir: filepath.Join(dir, "cache"),
	})
	if err != nil {
		t.Fatal(err)
	}
	snap, key := res.Summary.SnapshotID, res.Disks[0].Key
	b := newBlankVHD(t, dir, "b", 1024)

	// Online next to the original, the copy would get new IDs, so its volume
	// keeps the old size and the disk stays offline.
	if g := restoreGrowing(t, repo, snap, key, b.disk).Grown[0]; g.Filled || g.Why != diskimage.WhyNotHere {
		t.Fatalf("with the original attached: %+v", g)
	}
	if !diskOffline(t, b.disk) {
		t.Fatal("the copy came online next to the original")
	}

	a.detach(t)
	if g := restoreGrowing(t, repo, snap, key, b.disk).Grown[0]; !g.Filled {
		t.Fatalf("without the original: %+v", g)
	}
	b.detach(t)
	b.reattach(t, filepath.Join(dir, "b-mnt"))
	out, err := exec.Command("powershell", "-NoProfile", "-Command", fmt.Sprintf("(Get-Partition -DiskNumber %d -PartitionNumber 3 | Get-Volume).Size", b.disk)).Output() //nolint:gosec // G204: a disk number the test made
	if err != nil {
		t.Fatal(err)
	}
	if size, _ := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64); size < 900<<20 {
		t.Fatalf("the NTFS volume holds %d bytes after the restore, want it to fill the bigger disk", size)
	}
	got := treeSums(t, b.mount)
	for name, sum := range want {
		if got[name] != sum {
			t.Errorf("%s differs after the restore", name)
		}
	}
}

func TestAPartitionRestoreTakesAMountedVolumeAndGivesItBackWithTheImagesFiles(t *testing.T) {
	needVHD(t)
	ctx := context.Background()
	dir := t.TempDir()
	a := newSystemLikeVHD(t, dir, "a", 1024)
	want := relSums(a.mount, fillFiles(t, a.mount, 5))
	repo := diskimagetest.NewRepo()
	src := diskimage.NewSource(filepath.Join(dir, "state"))
	res, err := diskimage.Backup(ctx, diskimage.BackupOptions{
		SetID: "part", Source: src, Disks: []diskimage.Identity{identity(t, a.disk)}, Repo: repo,
		StageDir: filepath.Join(dir, "stage"), CacheDir: filepath.Join(dir, "cache"),
	})
	if err != nil {
		t.Fatal(err)
	}

	c := newSystemLikeVHD(t, dir, "c", 1024)
	fillFiles(t, c.mount, 6)
	cid := identity(t, c.disk)
	l, err := src.(diskimage.Describer).Describe(ctx, cid)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(l.Partitions, func(p diskimage.Partition) bool { return p.Index == 3 })
	if i < 0 || l.Partitions[i].Mount == "" {
		t.Fatalf("the data partition of the target is not mounted: %+v", l.Partitions)
	}
	plan, err := diskimage.PlanPartitionRestore(ctx, repo, res.Summary.SnapshotID, res.Disks[0].Key, 3, cid, l.Partitions[i])
	if err != nil {
		t.Fatal(err)
	}
	tgt, err := diskimage.OpenTargetDiskForTest(c.disk)
	if err != nil {
		t.Fatal(err)
	}
	_, err = diskimage.RestorePartition(ctx, diskimage.PartitionRestoreOptions{Repo: repo, Plan: plan, Target: tgt})
	if cerr := tgt.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		t.Fatal(err)
	}
	if diskOffline(t, c.disk) {
		t.Fatal("the disk went offline for a restore of one partition")
	}
	got := treeSums(t, c.mount)
	if len(got) != len(want) {
		t.Errorf("the volume holds %d files after the restore, the image %d", len(got), len(want))
	}
	for name, sum := range want {
		if got[name] != sum {
			t.Errorf("%s differs after the restore", name)
		}
	}
}
