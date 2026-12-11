//go:build imagelab

package imager

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
	"github.com/junkerderprovinz/bombvault/internal/rescue"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// These tests build real disk stacks on loop devices and need root and a
// machine of their own: they run inside the throwaway VM of
// scripts/imagelab, never on a workstation.

const labKey = "lab passphrase"

func labOnly(t *testing.T) {
	t.Helper()
	if os.Getenv("BV_IMAGELAB") != "1" || os.Geteuid() != 0 {
		t.Skip("runs only as root inside the image lab VM")
	}
}

func sh(t *testing.T, script string) string {
	t.Helper()
	out, err := exec.Command("sh", "-ec", script).CombinedOutput()
	if err != nil {
		t.Fatalf("%s\n%s%v", script, out, err)
	}
	return strings.TrimSpace(string(out))
}

// loop makes a sparse image file of size and attaches it.
func loop(t *testing.T, name string, size string) string {
	t.Helper()
	dir := filepath.Join("/var/tmp/bvlab", t.Name())
	file := filepath.Join(dir, name+".img")
	dev := sh(t, fmt.Sprintf("mkdir -p %s && truncate -s %s %s && losetup -fP --show %s", dir, size, file, file))
	t.Cleanup(func() {
		_ = exec.Command("losetup", "-d", dev).Run()
		_ = os.Remove(file)
	})
	return dev
}

// labServer runs the helper as root on a socket of its own and returns a
// Source for it. root is where the probed system keeps its /etc.
func labServer(t *testing.T, root string) Source {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "s")
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	srv := &Server{
		UID: 0, Version: "lab", Loops: true, Run: Exec, Root: os.DirFS(root),
		Restic: "/usr/bin/restic", Rclone: "/nonexistent",
		WorkDir: filepath.Join(dir, "work"), StateDir: filepath.Join(dir, "state"),
	}
	for _, d := range []string{srv.WorkDir, srv.StateDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx, ln) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(30 * time.Second):
			t.Error("the helper did not stop")
		}
	})
	return Source{Socket: path}
}

// identities are the identities the helper's probe gives the disks with the
// given device paths.
func identities(t *testing.T, src Source, devs ...string) []diskimage.Identity {
	t.Helper()
	ctx := context.Background()
	c, err := src.dial(ctx)
	if err != nil {
		t.Fatal(err)
	}
	st, err := c.Probe(ctx)
	_ = c.Close()
	if err != nil {
		t.Fatal(err)
	}
	var ids []diskimage.Identity
	for _, dev := range devs {
		d, ok := st.Device(filepath.Base(dev))
		if !ok {
			t.Fatalf("the probe does not list %s", dev)
		}
		ids = append(ids, identity(d))
	}
	return ids
}

// openSet opens the disks with the given device paths.
func openSet(t *testing.T, src Source, devs ...string) *Set {
	t.Helper()
	set, err := src.OpenSet(context.Background(), identities(t, src, devs...))
	if err != nil {
		t.Fatal(err)
	}
	return set
}

// image keeps what a backup of one disk keeps: its used ranges and its
// layout. It stands in for the segment store of the image core.
type image struct {
	ranges []diskimage.Range
	data   map[int64][]byte
	layout diskimage.Layout
}

func (im image) size() int64 {
	var n int64
	for _, r := range im.ranges {
		n += r.Len
	}
	return n
}

func takeImage(t *testing.T, d diskimage.Disk) image {
	t.Helper()
	rs, err := d.Used(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	im := image{ranges: rs, data: map[int64][]byte{}, layout: d.Layout()}
	for _, r := range rs {
		b := make([]byte, r.Len)
		if _, err := d.ReadAt(b, r.Off); err != nil && !errors.Is(err, io.EOF) {
			t.Fatalf("reading %d+%d: %v", r.Off, r.Len, err)
		}
		im.data[r.Off] = b
	}
	return im
}

func (im image) writeTo(target string) error {
	f, err := os.OpenFile(target, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	for _, r := range im.ranges {
		if _, err := f.WriteAt(im.data[r.Off], r.Off); err != nil {
			_ = f.Close()
			return err
		}
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// backupFiles backs up every file set of the plan into repo and returns the
// snapshot of each.
func backupFiles(t *testing.T, set *Set, repo string) []string {
	t.Helper()
	var snaps []string
	for i := range set.Plan().Files {
		snap, err := set.Backup(context.Background(), i, BackupRequest{Repo: repo, Env: map[string]string{"RESTIC_PASSWORD": labKey}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		snaps = append(snaps, snap.ID)
	}
	return snaps
}

func newRepo(t *testing.T) string {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "repo")
	sh(t, "RESTIC_PASSWORD='"+labKey+"' restic init --quiet --repo "+repo)
	return repo
}

// restore puts the imaged disks back onto the targets through the lab's
// hooks. o carries the choices beyond the targets, such as what is taken.
func restore(t *testing.T, st linuxdisk.Stack, plan linuxdisk.Plan, paths []string, images map[string]image, targets map[string]string, repo string, snaps []string, o linuxdisk.RestoreOptions) string {
	t.Helper()
	records := map[string][]byte{}
	for _, im := range images {
		maps.Copy(records, im.layout.Files)
	}
	mount := filepath.Join(t.TempDir(), "restore")
	o.Targets, o.Records, o.Mount = targets, records, mount
	o.Keys = map[string][]byte{"*": []byte(labKey)}
	rp, err := linuxdisk.PlanRestore(st, plan, o)
	if err != nil {
		t.Fatal(err)
	}
	err = linuxdisk.Execute(context.Background(), rp, records, linuxdisk.Hooks{
		Run: linuxdisk.RunCommand,
		Blocks: func(_ context.Context, disk, target string) error {
			return images[disk].writeTo(target)
		},
		Files: func(ctx context.Context, set int, target string) error {
			// The app's restores keep runs of zeros as holes too.
			out, err := exec.CommandContext(ctx, "env", "RESTIC_PASSWORD="+labKey, "restic", "restore", "--quiet", "--sparse", //nolint:gosec // G204: the lab's own restic
				"--repo", repo, snaps[set]+":"+paths[set], "--target", target).CombinedOutput()
			if err != nil {
				df, _ := exec.Command("df", "-h", target).CombinedOutput() //nolint:gosec // G204: a folder of the restore
				return fmt.Errorf("restic restore: %w\n%s%s", err, out, df)
			}
			return nil
		},
		Step: func(s linuxdisk.Step, done bool, err error) {
			if done {
				t.Logf("%s: %v", s.Do, err)
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return mount
}

// partitions has the kernel read the new table of dev and waits for its n
// partitions to show up.
func partitions(t *testing.T, dev string, n int) {
	t.Helper()
	nodes := ""
	for i := 1; i <= n; i++ {
		nodes += " " + linuxdisk.PartPath(dev, i)
	}
	sh(t, "partx --update "+dev+" && udevadm wait --settle --timeout=30"+nodes)
}

func blkid(t *testing.T, dev, tag string) string {
	t.Helper()
	return sh(t, "blkid -p -s "+tag+" -o value "+dev)
}

func sameTree(t *testing.T, want, got string) {
	t.Helper()
	if out, err := exec.Command("diff", "-r", "--no-dereference", want, got).CombinedOutput(); err != nil {
		t.Fatalf("%s and %s differ:\n%s", want, got, out)
	}
}

// fill writes a few files, one of them large and one with an extended
// attribute, under dir.
func fill(t *testing.T, dir, tag string) {
	t.Helper()
	sh(t, fmt.Sprintf(`mkdir -p %[1]s/docs/deep
echo %[2]s > %[1]s/docs/hello.txt
head -c 6M /dev/urandom > %[1]s/docs/deep/blob.bin
ln -s hello.txt %[1]s/docs/link
setfattr -n user.lab -v %[2]s %[1]s/docs/hello.txt 2>/dev/null || true`, dir, tag))
}

func TestLabUnmountedExt4AndXfsComeBackBlockForBlock(t *testing.T) {
	labOnly(t)
	src := loop(t, "src", "700M")
	sh(t, "sgdisk -n1:0:+200M -t1:8300 -n2:0:0 -t2:8300 "+src+" >/dev/null")
	partitions(t, src, 2)
	m := t.TempDir()
	orig := t.TempDir()
	sh(t, fmt.Sprintf(`mkfs.ext4 -q -L labext %[1]sp1
mkfs.xfs -q -f -L labxfs %[1]sp2
mkdir -p %[2]s/a %[2]s/b
mount %[1]sp1 %[2]s/a && mount %[1]sp2 %[2]s/b`, src, m))
	fill(t, m+"/a", "ext")
	fill(t, m+"/b", "xfs")
	sh(t, fmt.Sprintf("cp -a %[1]s/a %[1]s/b %[2]s/ && umount %[1]s/a %[1]s/b", m, orig))
	uuids := []string{blkid(t, src+"p1", "UUID"), blkid(t, src+"p2", "UUID")}

	set := openSet(t, labServer(t, "/"), src)
	if set.Plan().Mode != linuxdisk.ModeBlock {
		t.Fatalf("plan %+v", set.Plan())
	}
	st, plan := set.Stack(), set.Plan()
	im := takeImage(t, set.Disks()[0])
	_ = set.Close()
	if im.size() > im.layout.Identity.Size/4 {
		t.Errorf("the image holds %d bytes; the maps of ext4 and xfs should leave far less", im.size())
	}
	t.Logf("imaged %d of %d bytes", im.size(), im.layout.Identity.Size)
	if _, ok := im.layout.Files["sfdisk/"+filepath.Base(src)+".dump"]; !ok {
		t.Errorf("the layout keeps no partition table: %v", recordNames(im.layout.Files))
	}

	dst := loop(t, "dst", "700M")
	name := filepath.Base(src)
	sh(t, "losetup -d "+src)
	restore(t, st, plan, nil, map[string]image{name: im}, map[string]string{name: dst}, "", nil, linuxdisk.RestoreOptions{})

	sh(t, "udevadm settle")
	got := []string{blkid(t, dst+"p1", "UUID"), blkid(t, dst+"p2", "UUID")}
	if got[0] != uuids[0] || got[1] != uuids[1] {
		t.Errorf("UUIDs %v, want %v", got, uuids)
	}
	r := t.TempDir()
	sh(t, fmt.Sprintf("mkdir -p %[2]s/a %[2]s/b && mount -o ro %[1]sp1 %[2]s/a && mount -o ro %[1]sp2 %[2]s/b", dst, r))
	t.Cleanup(func() { _ = exec.Command("umount", r+"/a", r+"/b").Run() })
	sameTree(t, orig+"/a", r+"/a")
	sameTree(t, orig+"/b", r+"/b")
}

func recordNames(m map[string][]byte) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestLabMountedLogicalVolumeIsReadFromItsSnapshot(t *testing.T) {
	labOnly(t)
	src := loop(t, "src", "1G")
	m := filepath.Join(t.TempDir(), "root")
	orig := t.TempDir()
	sh(t, "sgdisk -n1:0:0 -t1:8e00 "+src+" >/dev/null")
	partitions(t, src, 1)
	sh(t, fmt.Sprintf(`pvcreate -q %[1]sp1 && vgcreate -q labsnap %[1]sp1
lvcreate -q -y -L 300M -n root labsnap
mkfs.ext4 -q -L labsnaproot /dev/labsnap/root
mkdir -p %[2]s && mount /dev/labsnap/root %[2]s`, src, m))
	t.Cleanup(func() {
		_ = exec.Command("umount", m).Run()
		_ = exec.Command("vgchange", "-q", "-an", "labsnap").Run()
	})
	fill(t, m, "before")
	sh(t, fmt.Sprintf("sync && cp -a %s/docs %s/", m, orig))

	set := openSet(t, labServer(t, "/"), src)
	if set.Plan().Mode != linuxdisk.ModeBlock || len(set.Plan().Snapshots) != 1 {
		t.Fatalf("plan %+v", set.Plan())
	}
	if !strings.Contains(sh(t, "lvs --noheadings -o lv_name labsnap"), snapPrefix) {
		t.Fatal("the open set has no snapshot")
	}
	sh(t, fmt.Sprintf("echo after > %[1]s/docs/hello.txt && echo after > %[1]s/after.txt && sync", m))
	st, plan := set.Stack(), set.Plan()
	im := takeImage(t, set.Disks()[0])
	for _, d := range set.Disks() {
		_ = d.Close()
	}
	if out := sh(t, "lvs --noheadings -o lv_name labsnap"); strings.Contains(out, snapPrefix) {
		t.Fatalf("the snapshot outlived the set:\n%s", out)
	}

	name := filepath.Base(src)
	sh(t, fmt.Sprintf("umount %s && vgchange -q -an labsnap && losetup -d %s", m, src))
	dst := loop(t, "dst", "1G")
	restore(t, st, plan, nil, map[string]image{name: im}, map[string]string{name: dst}, "", nil, linuxdisk.RestoreOptions{})

	r := t.TempDir()
	sh(t, "vgchange -q -ay labsnap && mount -o ro /dev/labsnap/root "+r)
	if _, err := os.Stat(filepath.Join(r, "after.txt")); err == nil {
		t.Error("the image holds a file written after the snapshot")
	}
	sameTree(t, orig+"/docs", r+"/docs")
	sh(t, "umount "+r)
}

// TestLabStackedSetComesBackInFileMode builds the layout of two disks
// with LUKS inside logical volumes on one and a LUKS partition holding
// btrfs subvolumes on the other, backs it up in file mode and restores it
// onto empty disks.
func TestLabStackedSetComesBackInFileMode(t *testing.T) {
	labOnly(t)
	a := loop(t, "a", "1500M")
	b := loop(t, "b", "700M")
	m := filepath.Join(t.TempDir(), "sys")
	sh(t, "sgdisk -n1:0:+64M -t1:ef00 -n2:0:0 -t2:8e00 "+a+" >/dev/null && sgdisk -n1:0:0 -t1:8309 "+b+" >/dev/null")
	partitions(t, a, 2)
	partitions(t, b, 1)
	luks := "cryptsetup luksFormat -q --type luks2 --pbkdf pbkdf2 --pbkdf-force-iterations 1000"
	sh(t, fmt.Sprintf(`printf '%%s' '%[4]s' > /run/labkey
mkfs.vfat -n LABESP %[1]sp1 >/dev/null
pvcreate -q %[1]sp2 && vgcreate -q labvg %[1]sp2
lvcreate -q -y -L 400M -n root labvg && lvcreate -q -y -L 400M -n var labvg && lvcreate -q -y -L 64M -n swap labvg
%[3]s /dev/labvg/root /run/labkey && cryptsetup open --key-file /run/labkey /dev/labvg/root labroot
%[3]s /dev/labvg/var /run/labkey && cryptsetup open --key-file /run/labkey /dev/labvg/var labvar
%[3]s %[2]sp1 /run/labkey && cryptsetup open --key-file /run/labkey %[2]sp1 labhome
cryptsetup open --type plain --key-file /dev/urandom --cipher aes-xts-plain64 --key-size 256 /dev/labvg/swap labswap
mkswap -q /dev/mapper/labswap >/dev/null
mkfs.ext4 -q -L labroot /dev/mapper/labroot
mkfs.xfs -q -f -L labvar /dev/mapper/labvar
mkfs.btrfs -q -f -L labhome /dev/mapper/labhome
mkdir -p %[5]s && mount /dev/mapper/labroot %[5]s
mkdir -p %[5]s/var %[5]s/home %[5]s/boot/efi %[5]s/etc
mount /dev/mapper/labvar %[5]s/var
mount %[1]sp1 %[5]s/boot/efi
mount /dev/mapper/labhome %[5]s/home && btrfs -q subvolume create %[5]s/home/@home >/dev/null && umount %[5]s/home
mount -o subvol=@home /dev/mapper/labhome %[5]s/home
echo 'labswap /dev/labvg/swap /dev/urandom swap,cipher=aes-xts-plain64,size=256' > %[5]s/etc/crypttab
echo 'ID=debian' > %[5]s/etc/os-release`, a, b, luks, labKey, m))
	t.Cleanup(func() {
		_ = exec.Command("umount", "--recursive", m).Run()
		for _, mp := range []string{"labroot", "labvar", "labhome", "labswap"} {
			_ = exec.Command("cryptsetup", "close", mp).Run()
		}
		_ = exec.Command("vgchange", "-q", "-an", "labvg").Run()
	})
	fill(t, m, "root")
	fill(t, m+"/var", "var")
	fill(t, m+"/home", "home")
	sh(t, "echo efi > "+m+"/boot/efi/startup.nsh")
	orig := t.TempDir()
	sh(t, fmt.Sprintf(`sync
mkdir -p %[2]s/root %[2]s/var %[2]s/home %[2]s/efi
cp -a %[1]s/docs %[1]s/etc %[2]s/root/
cp -a %[1]s/var/docs %[2]s/var/
cp -a %[1]s/home/docs %[2]s/home/
cp -a %[1]s/boot/efi/. %[2]s/efi/`, m, orig))
	luksUUIDs := map[string]string{
		"root": blkid(t, "/dev/labvg/root", "UUID"),
		"var":  blkid(t, "/dev/labvg/var", "UUID"),
		"home": blkid(t, b+"p1", "UUID"),
	}
	fsUUIDs := map[string]string{
		"root": blkid(t, "/dev/mapper/labroot", "UUID"),
		"var":  blkid(t, "/dev/mapper/labvar", "UUID"),
		"home": blkid(t, "/dev/mapper/labhome", "UUID"),
	}

	set := openSet(t, labServer(t, m), a, b)
	st, plan, paths := set.Stack(), set.Plan(), set.Paths()
	if plan.Mode != linuxdisk.ModeFiles || len(plan.Files) != 3 {
		t.Fatalf("plan %+v", plan)
	}
	repo := newRepo(t)
	snaps := backupFiles(t, set, repo)
	images := map[string]image{}
	for i, d := range set.Disks() {
		images[set.Names()[i]] = takeImage(t, d)
		t.Logf("%s: imaged %d bytes", set.Names()[i], images[set.Names()[i]].size())
	}
	for _, d := range set.Disks() {
		_ = d.Close()
	}
	if out := sh(t, "lvs --noheadings -o lv_name labvg"); strings.Contains(out, snapPrefix) {
		t.Fatalf("a snapshot outlived the set:\n%s", out)
	}
	if ln := images[filepath.Base(a)].layout.Files["luks/"+luksUUIDs["root"]+".img"]; len(ln) == 0 {
		t.Errorf("the layout of %s keeps no LUKS header of the root volume: %v", a, recordNames(images[filepath.Base(a)].layout.Files))
	}

	sh(t, fmt.Sprintf(`umount --recursive %[1]s
cryptsetup close labroot; cryptsetup close labvar; cryptsetup close labhome; cryptsetup close labswap
vgchange -q -an labvg
losetup -d %[2]s; losetup -d %[3]s`, m, a, b))
	c := loop(t, "c", "1500M")
	d := loop(t, "d", "700M")
	targets := map[string]string{filepath.Base(a): c, filepath.Base(b): d}
	mount := restore(t, st, plan, paths, images, targets, repo, snaps, linuxdisk.RestoreOptions{})

	sh(t, "udevadm settle && vgchange -q -ay labvg")
	got := map[string]string{
		"root": blkid(t, "/dev/labvg/root", "UUID"),
		"var":  blkid(t, "/dev/labvg/var", "UUID"),
		"home": blkid(t, d+"p1", "UUID"),
	}
	if !maps.Equal(got, luksUUIDs) {
		t.Errorf("LUKS UUIDs %v, want %v", got, luksUUIDs)
	}
	if out := sh(t, "lvs --noheadings -o lv_name labvg"); !strings.Contains(out, "swap") {
		t.Errorf("the swap volume is gone:\n%s", out)
	}
	r := filepath.Join(t.TempDir(), "check")
	sh(t, fmt.Sprintf(`cryptsetup open --key-file /run/labkey /dev/labvg/root labroot
cryptsetup open --key-file /run/labkey /dev/labvg/var labvar
cryptsetup open --key-file /run/labkey %[1]sp1 labhome
mkdir -p %[2]s/root %[2]s/var %[2]s/home %[2]s/efi
mount -o ro /dev/mapper/labroot %[2]s/root
mount -o ro /dev/mapper/labvar %[2]s/var
mount -o ro,subvol=@home /dev/mapper/labhome %[2]s/home
mount -o ro %[3]sp1 %[2]s/efi`, d, r, c))
	t.Cleanup(func() {
		for _, sub := range []string{"efi", "home", "var", "root"} {
			_ = exec.Command("umount", filepath.Join(r, sub)).Run()
		}
	})
	gotFS := map[string]string{
		"root": blkid(t, "/dev/mapper/labroot", "UUID"),
		"var":  blkid(t, "/dev/mapper/labvar", "UUID"),
		"home": blkid(t, "/dev/mapper/labhome", "UUID"),
	}
	if !maps.Equal(gotFS, fsUUIDs) {
		t.Errorf("file system UUIDs %v, want %v", gotFS, fsUUIDs)
	}
	sameTree(t, orig+"/root/docs", r+"/root/docs")
	sameTree(t, orig+"/root/etc", r+"/root/etc")
	sameTree(t, orig+"/var/docs", r+"/var/docs")
	sameTree(t, orig+"/home/docs", r+"/home/docs")
	sameTree(t, orig+"/efi", r+"/efi")
	if xa := sh(t, "getfattr --only-values -n user.lab "+r+"/root/docs/hello.txt 2>/dev/null || true"); xa != "" && xa != "root" {
		t.Errorf("extended attribute %q", xa)
	}
	t.Logf("restored under %s", mount)
}

// TestLabRestoredSystemDiskBoots images the system disk attached as
// BV_LAB_SUBJECT in file mode and restores it onto BV_LAB_TARGET with every
// UUID kept. The lab then boots the target on its own, with BIOS and UEFI.
func TestLabRestoredSystemDiskBoots(t *testing.T) {
	restoreSystem(t, os.Getenv("BV_LAB_TARGET"), false)
}

// TestLabRestoredSystemDiskBootsWithANewUUID restores the system disk onto
// BV_LAB_TARGET2 while the original stays attached, so the root file system
// gets a new UUID and the restore repairs the boot.
func TestLabRestoredSystemDiskBootsWithANewUUID(t *testing.T) {
	restoreSystem(t, os.Getenv("BV_LAB_TARGET2"), true)
}

func restoreSystem(t *testing.T, target string, newUUID bool) {
	labOnly(t)
	subject := os.Getenv("BV_LAB_SUBJECT")
	if subject == "" || target == "" {
		t.Skip("no system disk attached")
	}
	m := filepath.Join(t.TempDir(), "sys")
	root := linuxdisk.PartPath(subject, 1)
	sh(t, fmt.Sprintf("mkdir -p %[2]s && mount %[1]s %[2]s", root, m))
	t.Cleanup(func() { _ = exec.Command("umount", m).Run() })

	set := openSet(t, labServer(t, m), subject)
	st, plan, paths := set.Stack(), set.Plan(), set.Paths()
	if plan.Mode != linuxdisk.ModeFiles {
		t.Fatalf("plan %+v", plan)
	}
	t.Logf("plan %+v, system %v", plan, st.System)
	repo := newRepo(t)
	snaps := backupFiles(t, set, repo)
	im := takeImage(t, set.Disks()[0])
	_ = set.Close()
	t.Logf("imaged %d bytes beside the files", im.size())
	sh(t, "umount "+m)

	old := blkid(t, root, "UUID")
	var o linuxdisk.RestoreOptions
	if newUUID {
		if _, err := os.Stat("/sys/firmware/efi/efivars"); err != nil {
			t.Fatal("the lab VM runs without UEFI, so the firmware entry cannot be tested")
		}
		o.Taken.UUIDs = []string{old}
		o.FirmwareEntry = true
		sh(t, `for b in $(efibootmgr | sed -n 's/^Boot\([0-9A-F]\{4\}\)\*\{0,1\} debian.*/\1/p'); do efibootmgr -q -b "$b" -B; done`)
	}
	name := filepath.Base(subject)
	restore(t, st, plan, paths, map[string]image{name: im}, map[string]string{name: target}, repo, snaps, o)
	got := blkid(t, linuxdisk.PartPath(target, 1), "UUID")
	switch {
	case newUUID && got == old:
		t.Errorf("root UUID %s kept though it was taken", got)
	case !newUUID && got != old:
		t.Errorf("root UUID %s, want %s", got, old)
	}
	t.Logf("root UUID %s, was %s", got, old)
	if !newUUID {
		return
	}
	check := t.TempDir()
	sh(t, fmt.Sprintf("mount -o ro %s %s && mkdir -p /run/labesp && mount -o ro %s /run/labesp", linuxdisk.PartPath(target, 1), check, linuxdisk.PartPath(target, 15)))
	defer func() { _ = exec.Command("umount", check, "/run/labesp").Run() }()
	for _, cfg := range []string{check + "/boot/grub/grub.cfg", "/run/labesp/EFI/*/grub.cfg"} {
		out := sh(t, "cat "+cfg)
		if strings.Contains(out, old) || !strings.Contains(out, got) {
			t.Errorf("%s does not point at the new UUID:\n%s", cfg, out)
		}
	}
	esp := strings.ToLower(blkid(t, linuxdisk.PartPath(target, 15), "PART_ENTRY_UUID"))
	entries := sh(t, "efibootmgr -v")
	if !slices.ContainsFunc(strings.Split(entries, "\n"), func(l string) bool {
		return strings.Contains(l, " debian") && strings.Contains(strings.ToLower(l), esp)
	}) {
		t.Errorf("no firmware entry for the ESP %s:\n%s", esp, entries)
	}
	t.Logf("firmware entries:\n%s", entries)
}

// filesSource opens disk sets the way the app does for a set in file mode,
// with the file sets backed up into r.
type filesSource struct {
	Source
	r linuxdisk.FileRepo
}

func (s filesSource) Open(ctx context.Context, ids []diskimage.Identity) ([]diskimage.Disk, error) {
	return s.OpenFiles(ctx, ids, linuxdisk.ModeFiles, s.r)
}

// TestLabRunningSystemDiskComesBackThroughTheHelper images the system disk
// attached as BV_LAB_SUBJECT the way the app images a running system, its
// root mounted and its files in snapshots beside the blocks. It restores the
// image from a copy of its repository onto BV_LAB_TARGET3 through the
// helper. The subject stays attached, so the root comes back with a new
// UUID. The lab then boots the target with BIOS and UEFI.
func TestLabRunningSystemDiskComesBackThroughTheHelper(t *testing.T) {
	labOnly(t)
	subject, target := os.Getenv("BV_LAB_SUBJECT"), os.Getenv("BV_LAB_TARGET3")
	if subject == "" || target == "" {
		t.Skip("no system disk attached")
	}
	ctx := context.Background()
	m := filepath.Join(t.TempDir(), "sys")
	root := linuxdisk.PartPath(subject, 1)
	sh(t, fmt.Sprintf("mkdir -p %[2]s && mount %[1]s %[2]s", root, m))
	t.Cleanup(func() { _ = exec.Command("umount", m).Run() })
	src := labServer(t, m)

	// The image goes into one repository and comes back from a copy of it
	// in another, as from an off-site copy.
	mode := restic.Mode{Encrypted: true, Password: labKey}
	here, offsite := newRepo(t), newRepo(t)
	files := linuxdisk.FileRepo{
		Location: here, Env: []string{"RESTIC_PASSWORD=" + labKey}, Host: "lab",
		Tags: []string{diskimage.FilesTag("lab"), diskimage.RunTag("1")},
	}
	cat := rescue.ResticCatalog{Restic: restic.Restic{Bin: "restic", CacheDir: t.TempDir()}, Work: t.TempDir()}
	res, err := cat.Backup(ctx, rescue.Repo{Location: here, Mode: mode}, "lab", filesSource{src, files}, identities(t, src, subject))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("imaged %d bytes beside the files", res.Disks[0].Used)
	sh(t, fmt.Sprintf("RESTIC_PASSWORD='%[1]s' RESTIC_FROM_PASSWORD='%[1]s' restic copy --quiet --repo %[2]s --from-repo %[3]s", labKey, offsite, here))
	images, err := cat.Images(ctx, rescue.Repo{Location: offsite, Mode: mode})
	if err != nil || len(images) != 1 {
		t.Fatalf("the copy holds images %+v: %v", images, err)
	}
	img := images[0]
	records, err := cat.Records(ctx, img, 0)
	if err != nil {
		t.Fatal(err)
	}
	files.Location = offsite

	tg, err := src.OpenTarget(ctx, identities(t, src, target)[0])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tg.Close() }()
	plan, err := cat.Plan(ctx, img, 0, tg.Identity(), diskimage.GrowNone)
	if err != nil {
		t.Fatal(err)
	}
	if err := cat.Restore(ctx, img, plan, tg, false, func(float64) {}); err != nil {
		t.Fatal(err)
	}
	var phases []string
	notes, err := tg.(*Target).RestoreFiles(ctx, records, nil, files, func(phase string, _ float64) {
		if len(phases) == 0 || phases[len(phases)-1] != phase {
			phases = append(phases, phase)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(phases, []string{"files", "boot"}) {
		t.Errorf("phases %v", phases)
	}
	if !slices.ContainsFunc(notes, func(n linuxdisk.Note) bool { return n.Code == linuxdisk.NoteFirmwareFallback }) {
		t.Errorf("notes %+v", notes)
	}

	old, got := blkid(t, root, "UUID"), blkid(t, linuxdisk.PartPath(target, 1), "UUID")
	if got == old {
		t.Errorf("root UUID %s kept though the subject holds it", got)
	}
	check := t.TempDir()
	sh(t, fmt.Sprintf("mount -o ro %s %s", linuxdisk.PartPath(target, 1), check))
	defer func() { _ = exec.Command("umount", check).Run() }()
	sameTree(t, m+"/usr/bin", check+"/usr/bin")
	sameTree(t, m+"/etc/apt", check+"/etc/apt")
	if fstab := sh(t, "cat "+check+"/etc/fstab"); strings.Contains(fstab, old) {
		t.Errorf("fstab still names the old root:\n%s", fstab)
	}
	t.Logf("root UUID %s, was %s, notes %+v", got, old, notes)
}

// TestLabEncryptedRootInLVMComesBackThroughTheHelper images a disk whose
// root lies in a LUKS container on a logical volume, mounted as a running
// system has it, and restores it onto another disk through the helper. The
// plain /boot partition puts the image in file mode, so the restore needs
// the passphrase: it is tried before anything is written, then opens the
// restored container.
func TestLabEncryptedRootInLVMComesBackThroughTheHelper(t *testing.T) {
	labOnly(t)
	ctx := context.Background()
	a := loop(t, "a", "900M")
	m := filepath.Join(t.TempDir(), "sys")
	sh(t, fmt.Sprintf(`sgdisk -n1:0:+64M -t1:ef00 -n2:0:+128M -t2:8300 -n3:0:0 -t3:8e00 %[1]s >/dev/null
udevadm settle
mkfs.vfat -n LABESP %[1]sp1 >/dev/null
mkfs.ext4 -q -L labcboot %[1]sp2
pvcreate -q %[1]sp3 && vgcreate -q labcvg %[1]sp3
lvcreate -q -y -L 400M -n root labcvg
printf '%%s' '%[2]s' | cryptsetup luksFormat -q --type luks2 --pbkdf pbkdf2 --pbkdf-force-iterations 1000 /dev/labcvg/root -
printf '%%s' '%[2]s' | cryptsetup open --key-file - /dev/labcvg/root labcroot
mkfs.ext4 -q -L labcroot /dev/mapper/labcroot
mkdir -p %[3]s && mount /dev/mapper/labcroot %[3]s
mkdir -p %[3]s/boot && mount %[1]sp2 %[3]s/boot
mkdir -p %[3]s/boot/efi %[3]s/etc && mount %[1]sp1 %[3]s/boot/efi
echo 'labcroot /dev/labcvg/root none luks' > %[3]s/etc/crypttab
echo 'ID=debian' > %[3]s/etc/os-release`, a, labKey, m))
	t.Cleanup(func() {
		_ = exec.Command("umount", "--recursive", m).Run()
		_ = exec.Command("cryptsetup", "close", "labcroot").Run()
		_ = exec.Command("vgchange", "-q", "-an", "labcvg").Run()
	})
	fill(t, m, "root")
	orig := t.TempDir()
	sh(t, fmt.Sprintf("sync && cp -a %s/docs %s/etc %s/", m, m, orig))
	luksUUID := blkid(t, "/dev/labcvg/root", "UUID")
	fsUUID := blkid(t, "/dev/mapper/labcroot", "UUID")

	src := labServer(t, m)
	here := newRepo(t)
	files := linuxdisk.FileRepo{
		Location: here, Env: []string{"RESTIC_PASSWORD=" + labKey}, Host: "lab",
		Tags: []string{diskimage.FilesTag("lab"), diskimage.RunTag("1")},
	}
	repo := rescue.Repo{Location: here, Mode: restic.Mode{Encrypted: true, Password: labKey}}
	cat := rescue.ResticCatalog{Restic: restic.Restic{Bin: "restic", CacheDir: t.TempDir()}, Work: t.TempDir()}
	if _, err := cat.Backup(ctx, repo, "lab", filesSource{src, files}, identities(t, src, a)); err != nil {
		t.Fatal(err)
	}
	images, err := cat.Images(ctx, repo)
	if err != nil || len(images) != 1 {
		t.Fatalf("images %+v: %v", images, err)
	}
	records, err := cat.Records(ctx, images[0], 0)
	if err != nil {
		t.Fatal(err)
	}
	sh(t, fmt.Sprintf(`umount --recursive %s
cryptsetup close labcroot
vgchange -q -an labcvg
losetup -d %s`, m, a))

	if err := src.CheckKeys(ctx, records, map[string][]byte{luksUUID: []byte("not it")}); !errors.As(err, new(linuxdisk.PassphraseError)) {
		im, _, _ := linuxdisk.ReadImage(records)
		secrets, serr := im.Secrets()
		t.Fatalf("a wrong passphrase: %v, with records %v and secrets %+v (%v), crypts %+v", err, slices.Sorted(maps.Keys(records)), secrets, serr, im.Stack.Crypts)
	}
	keys := map[string][]byte{luksUUID: []byte(labKey)}
	if err := src.CheckKeys(ctx, records, keys); err != nil {
		t.Fatal(err)
	}
	c := loop(t, "c", "900M")
	sh(t, "sgdisk -o "+c+" >/dev/null")
	tg, err := src.OpenTarget(ctx, identities(t, src, c)[0])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tg.Close() }()
	plan, err := cat.Plan(ctx, images[0], 0, tg.Identity(), diskimage.GrowNone)
	if err != nil {
		t.Fatal(err)
	}
	if err := cat.Restore(ctx, images[0], plan, tg, false, func(float64) {}); err != nil {
		t.Fatal(err)
	}
	if _, err := tg.(*Target).RestoreFiles(ctx, records, keys, files, nil); err != nil {
		t.Fatal(err)
	}

	sh(t, "udevadm settle && vgchange -q -ay labcvg")
	if got := blkid(t, "/dev/labcvg/root", "UUID"); got != luksUUID {
		t.Errorf("LUKS UUID %s, want %s", got, luksUUID)
	}
	r := t.TempDir()
	sh(t, fmt.Sprintf("printf '%%s' '%s' | cryptsetup open --key-file - /dev/labcvg/root labcroot && mount -o ro /dev/mapper/labcroot %s", labKey, r))
	t.Cleanup(func() { _ = exec.Command("umount", r).Run() })
	if got := blkid(t, "/dev/mapper/labcroot", "UUID"); got != fsUUID {
		t.Errorf("root UUID %s, want %s", got, fsUUID)
	}
	sameTree(t, orig+"/docs", r+"/docs")
	sameTree(t, orig+"/etc", r+"/etc")
}

// TestLabGroupAndPoolInUseComeBackUnderNewNames images a disk with a
// volume group and a pool and restores it through the helper while both are
// still in use on the machine. They come back under new names, and the
// restored system's fstab and boot settings follow them.
func TestLabGroupAndPoolInUseComeBackUnderNewNames(t *testing.T) {
	labOnly(t)
	ctx := context.Background()
	a := loop(t, "a", "900M")
	m := filepath.Join(t.TempDir(), "sys")
	sh(t, fmt.Sprintf(`sgdisk -n1:0:+400M -t1:8e00 -n2:0:0 -t2:bf01 %[1]s >/dev/null
udevadm settle
pvcreate -q %[1]sp1 && vgcreate -q labrvg %[1]sp1
lvcreate -q -y -L 300M -n root labrvg
mkfs.ext4 -q /dev/labrvg/root
mkdir -p %[2]s && mount /dev/labrvg/root %[2]s
zpool create -f -O mountpoint=%[2]s/data labrpool %[1]sp2
zfs create labrpool/home
mkdir -p %[2]s/etc/default %[2]s/dev %[2]s/proc %[2]s/sys %[2]s/run
printf '/dev/mapper/labrvg-root / ext4 defaults 0 1\nlabrpool/home /home zfs defaults 0 0\n' > %[2]s/etc/fstab
printf 'GRUB_CMDLINE_LINUX="rd.lvm.lv=labrvg/root root=ZFS=labrpool/home"\n' > %[2]s/etc/default/grub
echo 'ID=debian' > %[2]s/etc/os-release`, a, m))
	t.Cleanup(func() {
		_ = exec.Command("zpool", "export", "-f", "labrpool").Run()
		_ = exec.Command("umount", "--recursive", m).Run()
		_ = exec.Command("vgchange", "-q", "-an", "labrvg").Run()
	})
	fill(t, m, "root")
	fill(t, m+"/data/home", "home")
	sh(t, "sync")

	src := labServer(t, m)
	here := newRepo(t)
	files := linuxdisk.FileRepo{
		Location: here, Env: []string{"RESTIC_PASSWORD=" + labKey}, Host: "lab",
		Tags: []string{diskimage.FilesTag("lab"), diskimage.RunTag("1")},
	}
	repo := rescue.Repo{Location: here, Mode: restic.Mode{Encrypted: true, Password: labKey}}
	cat := rescue.ResticCatalog{Restic: restic.Restic{Bin: "restic", CacheDir: t.TempDir()}, Work: t.TempDir()}
	if _, err := cat.Backup(ctx, repo, "lab", filesSource{src, files}, identities(t, src, a)); err != nil {
		t.Fatal(err)
	}
	images, err := cat.Images(ctx, repo)
	if err != nil || len(images) != 1 {
		t.Fatalf("images %+v: %v", images, err)
	}
	records, err := cat.Records(ctx, images[0], 0)
	if err != nil {
		t.Fatal(err)
	}

	b := loop(t, "b", "900M")
	sh(t, "sgdisk -o "+b+" >/dev/null")
	tg, err := src.OpenTarget(ctx, identities(t, src, b)[0])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tg.Close() }()
	plan, err := cat.Plan(ctx, images[0], 0, tg.Identity(), diskimage.GrowNone)
	if err != nil {
		t.Fatal(err)
	}
	if err := cat.Restore(ctx, images[0], plan, tg, false, func(float64) {}); err != nil {
		t.Fatal(err)
	}
	notes, err := tg.(*Target).RestoreFiles(ctx, records, nil, files, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{linuxdisk.NoteGroupRenamed, linuxdisk.NotePoolRenamed} {
		if !slices.ContainsFunc(notes, func(n linuxdisk.Note) bool { return n.Code == code }) {
			t.Errorf("no %s note among %+v", code, notes)
		}
	}

	r, pool := t.TempDir(), t.TempDir()
	sh(t, fmt.Sprintf(`udevadm settle && vgchange -q -ay labrvg_restored
mount -o ro /dev/labrvg_restored/root %s
zpool import -d /dev -R %s labrpool_restored`, r, pool))
	t.Cleanup(func() {
		_ = exec.Command("zpool", "export", "-f", "labrpool_restored").Run()
		_ = exec.Command("umount", "--recursive", r).Run()
		_ = exec.Command("vgchange", "-q", "-an", "labrvg_restored").Run()
	})
	sameTree(t, m+"/docs", r+"/docs")
	sameTree(t, m+"/data/home/docs", pool+m+"/data/home/docs")
	if got := sh(t, "cat "+r+"/etc/fstab"); got != "/dev/mapper/labrvg_restored-root / ext4 defaults 0 1\nlabrpool_restored/home /home zfs defaults 0 0" {
		t.Errorf("fstab:\n%s", got)
	}
	if got := sh(t, "cat "+r+"/etc/default/grub"); got != `GRUB_CMDLINE_LINUX="rd.lvm.lv=labrvg_restored/root root=ZFS=labrpool_restored/home"` {
		t.Errorf("grub defaults:\n%s", got)
	}
}

// TestLabGroupOverTwoDisksComesBackOntoTwoTargets images a system whose root
// lies on a volume group over a partition of each of two disks, in file mode
// for its plain /boot, and restores it onto two other disks that one session
// of the helper opened.
func TestLabGroupOverTwoDisksComesBackOntoTwoTargets(t *testing.T) {
	labOnly(t)
	ctx := context.Background()
	a, b := loop(t, "a", "500M"), loop(t, "b", "500M")
	m := filepath.Join(t.TempDir(), "sys")
	sh(t, fmt.Sprintf(`sgdisk -n1:0:+100M -t1:8300 -n2:0:0 -t2:8e00 %[1]s >/dev/null
sgdisk -n1:0:0 -t1:8e00 %[2]s >/dev/null
udevadm settle
mkfs.ext4 -q -L labsboot %[1]sp1
pvcreate -q %[1]sp2 %[2]sp1 && vgcreate -q labsvg %[1]sp2 %[2]sp1
lvcreate -q -y -l 100%%FREE -n root labsvg
mkfs.ext4 -q /dev/labsvg/root
mkdir -p %[3]s && mount /dev/labsvg/root %[3]s
mkdir -p %[3]s/boot %[3]s/etc && mount %[1]sp1 %[3]s/boot
printf '/dev/mapper/labsvg-root / ext4 defaults 0 1\n' > %[3]s/etc/fstab
echo 'ID=debian' > %[3]s/etc/os-release`, a, b, m))
	t.Cleanup(func() {
		_ = exec.Command("umount", "--recursive", m).Run()
		_ = exec.Command("vgchange", "-q", "-an", "labsvg").Run()
	})
	fill(t, m, "root")
	orig := t.TempDir()
	sh(t, fmt.Sprintf("sync && cp -a %s/docs %s/", m, orig))

	src := labServer(t, m)
	here := newRepo(t)
	files := linuxdisk.FileRepo{
		Location: here, Env: []string{"RESTIC_PASSWORD=" + labKey}, Host: "lab",
		Tags: []string{diskimage.FilesTag("lab"), diskimage.RunTag("1")},
	}
	repo := rescue.Repo{Location: here, Mode: restic.Mode{Encrypted: true, Password: labKey}}
	cat := rescue.ResticCatalog{Restic: restic.Restic{Bin: "restic", CacheDir: t.TempDir()}, Work: t.TempDir()}
	if _, err := cat.Backup(ctx, repo, "lab", filesSource{src, files}, identities(t, src, a, b)); err != nil {
		t.Fatal(err)
	}
	images, err := cat.Images(ctx, repo)
	if err != nil || len(images) != 1 || len(images[0].Disks) != 2 {
		t.Fatalf("images %+v: %v", images, err)
	}
	records := map[string][]byte{}
	for i := range images[0].Disks {
		recs, err := cat.Records(ctx, images[0], i)
		if err != nil {
			t.Fatal(err)
		}
		maps.Copy(records, recs)
	}
	sh(t, fmt.Sprintf(`umount --recursive %s
vgchange -q -an labsvg
losetup -d %s %s`, m, a, b))

	c, d := loop(t, "c", "500M"), loop(t, "d", "500M")
	sh(t, "sgdisk -o "+c+" >/dev/null && sgdisk -o "+d+" >/dev/null")
	ts, err := src.OpenTargets(ctx, identities(t, src, c, d))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		for _, tg := range ts {
			_ = tg.Close()
		}
	}()
	for i, tg := range ts {
		plan, err := cat.Plan(ctx, images[0], i, tg.Identity(), diskimage.GrowNone)
		if err != nil {
			t.Fatal(err)
		}
		if err := cat.Restore(ctx, images[0], plan, tg, false, func(float64) {}); err != nil {
			t.Fatal(err)
		}
	}
	targets := map[string]diskimage.Target{filepath.Base(a): ts[0], filepath.Base(b): ts[1]}
	if _, err := src.RestoreFiles(ctx, targets, records, nil, files, nil); err != nil {
		t.Fatal(err)
	}

	r := t.TempDir()
	sh(t, fmt.Sprintf("udevadm settle && vgchange -q -ay labsvg && mount -o ro /dev/labsvg/root %s", r))
	t.Cleanup(func() {
		_ = exec.Command("umount", r).Run()
		_ = exec.Command("vgchange", "-q", "-an", "labsvg").Run()
	})
	if got := sh(t, "pvs --noheadings -o pv_name -S vg_name=labsvg | sort"); !strings.Contains(got, filepath.Base(c)) || !strings.Contains(got, filepath.Base(d)) {
		t.Errorf("labsvg lies on %q, want %s and %s", got, c, d)
	}
	sameTree(t, orig+"/docs", r+"/docs")
}

// TestLabZFSImageForTheStick images a disk whose system lives on a ZFS pool
// in file mode into BV_STICK_REPO, for the rescue stick's end-to-end run to
// restore, and writes the checksums of its files to BV_STICK_SUMS. The pool
// keeps to the features of OpenZFS 2.1, so the runner can import the pool
// the stick makes and compare them.
func TestLabZFSImageForTheStick(t *testing.T) {
	labOnly(t)
	repo, sums := os.Getenv("BV_STICK_REPO"), os.Getenv("BV_STICK_SUMS")
	if repo == "" || sums == "" {
		t.Skip("BV_STICK_REPO and BV_STICK_SUMS name the repository and the checksum file")
	}
	password := os.Getenv("BV_STICK_PASSWORD")
	ctx := context.Background()
	a := loop(t, "zstick", "600M")
	m := filepath.Join(t.TempDir(), "sys")
	sh(t, fmt.Sprintf(`sgdisk -n1:0:0 -t1:bf01 %[1]s >/dev/null
udevadm settle
zpool create -f -o compatibility=openzfs-2.1-linux -O mountpoint=%[2]s labstick %[1]sp1
zfs create labstick/home
mkdir -p %[2]s/etc %[2]s/dev %[2]s/proc %[2]s/sys %[2]s/run
echo 'ID=debian' > %[2]s/etc/os-release`, a, m))
	t.Cleanup(func() { _ = exec.Command("zpool", "export", "-f", "labstick").Run() })
	fill(t, m, "root")
	fill(t, m+"/home", "home")
	sh(t, fmt.Sprintf("sync && cd %s && sha256sum docs/hello.txt docs/deep/blob.bin home/docs/hello.txt home/docs/deep/blob.bin > %s", m, sums))

	src := labServer(t, m)
	files := linuxdisk.FileRepo{
		Location: repo, Env: []string{"RESTIC_PASSWORD=" + password, "RESTIC_CACHE_DIR=" + t.TempDir()}, Host: "zfs",
		Tags: []string{diskimage.FilesTag("zfs"), diskimage.RunTag("1")},
	}
	r := rescue.Repo{Location: repo, Mode: restic.Mode{Encrypted: true, Password: password}}
	cat := rescue.ResticCatalog{Restic: restic.Restic{Bin: "restic", CacheDir: t.TempDir()}, Work: t.TempDir()}
	if _, err := cat.Backup(ctx, r, "zfs", filesSource{src, files}, identities(t, src, a)); err != nil {
		t.Fatal(err)
	}
}

// raidPair makes a RAID1 array of a partition on each of two loop devices
// with a file system on it, mounted at m.
func raidPair(t *testing.T, a, b, name, m string) {
	t.Helper()
	sh(t, fmt.Sprintf(`for d in %[1]s %[2]s; do sgdisk -n1:0:0 -t1:fd00 $d >/dev/null; done
udevadm settle
mdadm --create /dev/md/%[3]s --run --level=1 --raid-devices=2 --metadata=1.2 --homehost=lab --name=%[3]s %[1]sp1 %[2]sp1
mkfs.ext4 -q -L %[3]s /dev/md/%[3]s
udevadm trigger --settle /dev/md/%[3]s
mkdir -p %[4]s && mount /dev/md/%[3]s %[4]s
mkdir -p %[4]s/etc && echo 'ID=debian' > %[4]s/etc/os-release`, a, b, name, m))
	t.Cleanup(func() {
		_ = exec.Command("umount", m).Run()
		_ = exec.Command("mdadm", "--stop", "/dev/md/"+name).Run()
	})
	fill(t, m, name)
}

// assembled assembles the array on the first partitions of disks under a
// name of its own, mounts it and returns where, with its UUID. udev may have
// assembled the restored members on its own, so that array stops first.
func assembled(t *testing.T, name string, disks ...string) (string, string) {
	t.Helper()
	var members string
	for _, d := range disks {
		members += " " + linuxdisk.PartPath(d, 1)
	}
	r := t.TempDir()
	sh(t, fmt.Sprintf(`udevadm settle
for p in %[2]s; do
	for h in /sys/class/block/${p#/dev/}/holders/*; do [ -e "$h" ] && mdadm --stop /dev/${h##*/}; done
done
mdadm --assemble /dev/md/%[1]s%[2]s && mount -o ro /dev/md/%[1]s %[3]s`, name, members, r))
	t.Cleanup(func() {
		_ = exec.Command("umount", r).Run()
		_ = exec.Command("mdadm", "--stop", "/dev/md/"+name).Run()
	})
	return r, sh(t, "mdadm --detail --export /dev/md/"+name+" | sed -n 's/^MD_UUID=//p'")
}

// TestLabUnmountedArrayComesBackBlockForBlock images both disks of a RAID1
// array that nothing mounts and writes them onto two other disks, where the
// array assembles again with its UUID and files.
func TestLabUnmountedArrayComesBackBlockForBlock(t *testing.T) {
	labOnly(t)
	a, b := loop(t, "ma", "300M"), loop(t, "mb", "300M")
	m := filepath.Join(t.TempDir(), "md")
	raidPair(t, a, b, "labmdb", m)
	orig := t.TempDir()
	sh(t, fmt.Sprintf("cp -a %s/docs %s/ && umount %s", m, orig, m))
	uuid := sh(t, "mdadm --detail --export /dev/md/labmdb | sed -n 's/^MD_UUID=//p'")

	set := openSet(t, labServer(t, "/"), a, b)
	if set.Plan().Mode != linuxdisk.ModeBlock || len(set.Stack().Arrays) != 1 {
		t.Fatalf("plan %+v, arrays %+v", set.Plan(), set.Stack().Arrays)
	}
	st, plan := set.Stack(), set.Plan()
	images := map[string]image{filepath.Base(a): takeImage(t, set.Disks()[0]), filepath.Base(b): takeImage(t, set.Disks()[1])}
	_ = set.Close()
	sh(t, fmt.Sprintf("mdadm --stop /dev/md/labmdb && losetup -d %s %s", a, b))

	c, d := loop(t, "mc", "300M"), loop(t, "md", "300M")
	restore(t, st, plan, nil, images, map[string]string{filepath.Base(a): c, filepath.Base(b): d}, "", nil, linuxdisk.RestoreOptions{})
	r, got := assembled(t, "labmdbr", c, d)
	if got != uuid {
		t.Errorf("array UUID %s, want %s", got, uuid)
	}
	sameTree(t, orig+"/docs", r+"/docs")
}

// TestLabMountedArrayComesBackInFileMode images a mounted RAID1 array in
// file mode and restores it onto two other disks through the helper, which
// creates the array again with its UUID before the files go back.
func TestLabMountedArrayComesBackInFileMode(t *testing.T) {
	labOnly(t)
	ctx := context.Background()
	a, b := loop(t, "fa1", "300M"), loop(t, "fb1", "300M")
	m := filepath.Join(t.TempDir(), "md")
	raidPair(t, a, b, "labmdf", m)
	orig := t.TempDir()
	sh(t, fmt.Sprintf("sync && cp -a %s/docs %s/", m, orig))
	uuid := sh(t, "mdadm --detail --export /dev/md/labmdf | sed -n 's/^MD_UUID=//p'")

	src := labServer(t, m)
	here := newRepo(t)
	files := linuxdisk.FileRepo{
		Location: here, Env: []string{"RESTIC_PASSWORD=" + labKey}, Host: "lab",
		Tags: []string{diskimage.FilesTag("lab"), diskimage.RunTag("1")},
	}
	repo := rescue.Repo{Location: here, Mode: restic.Mode{Encrypted: true, Password: labKey}}
	cat := rescue.ResticCatalog{Restic: restic.Restic{Bin: "restic", CacheDir: t.TempDir()}, Work: t.TempDir()}
	if _, err := cat.Backup(ctx, repo, "lab", filesSource{src, files}, identities(t, src, a, b)); err != nil {
		t.Fatal(err)
	}
	images, err := cat.Images(ctx, repo)
	if err != nil || len(images) != 1 || len(images[0].Disks) != 2 {
		t.Fatalf("images %+v: %v", images, err)
	}
	records := map[string][]byte{}
	for i := range images[0].Disks {
		recs, err := cat.Records(ctx, images[0], i)
		if err != nil {
			t.Fatal(err)
		}
		maps.Copy(records, recs)
	}
	sh(t, fmt.Sprintf("umount %s && mdadm --stop /dev/md/labmdf && losetup -d %s %s", m, a, b))

	c, d := loop(t, "fc1", "300M"), loop(t, "fd1", "300M")
	sh(t, "sgdisk -o "+c+" >/dev/null && sgdisk -o "+d+" >/dev/null")
	ts, err := src.OpenTargets(ctx, identities(t, src, c, d))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		for _, tg := range ts {
			_ = tg.Close()
		}
	}()
	for i, tg := range ts {
		plan, err := cat.Plan(ctx, images[0], i, tg.Identity(), diskimage.GrowNone)
		if err != nil {
			t.Fatal(err)
		}
		if err := cat.Restore(ctx, images[0], plan, tg, false, func(float64) {}); err != nil {
			t.Fatal(err)
		}
	}
	targets := map[string]diskimage.Target{filepath.Base(a): ts[0], filepath.Base(b): ts[1]}
	if _, err := src.RestoreFiles(ctx, targets, records, nil, files, nil); err != nil {
		t.Fatal(err)
	}
	for _, tg := range ts {
		_ = tg.Close()
	}

	r, got := assembled(t, "labmdfr", c, d)
	if got != uuid {
		t.Errorf("array UUID %s, want %s", got, uuid)
	}
	sameTree(t, orig+"/docs", r+"/docs")
}

// TestLabFileModeImageComesBackIntoAnImageFile images a disk with its root
// mounted in file mode and restores it into a plain image file, as the
// start test does: the blocks go in without the helper, the files through a
// loop device the helper puts over the file.
func TestLabFileModeImageComesBackIntoAnImageFile(t *testing.T) {
	labOnly(t)
	ctx := context.Background()
	a := loop(t, "fa", "300M")
	m := filepath.Join(t.TempDir(), "sys")
	sh(t, fmt.Sprintf(`sgdisk -n1:0:0 -t1:8300 %[1]s >/dev/null
udevadm settle
mkfs.ext4 -q -L labfile %[1]sp1
mkdir -p %[2]s && mount %[1]sp1 %[2]s
mkdir -p %[2]s/etc %[2]s/dev %[2]s/proc %[2]s/sys %[2]s/run && echo 'ID=debian' > %[2]s/etc/os-release`, a, m))
	t.Cleanup(func() { _ = exec.Command("umount", m).Run() })
	fill(t, m, "root")
	orig := t.TempDir()
	sh(t, fmt.Sprintf("sync && cp -a %s/docs %s/", m, orig))

	src := labServer(t, m)
	here := newRepo(t)
	files := linuxdisk.FileRepo{
		Location: here, Env: []string{"RESTIC_PASSWORD=" + labKey}, Host: "lab",
		Tags: []string{diskimage.FilesTag("lab"), diskimage.RunTag("1")},
	}
	repo := rescue.Repo{Location: here, Mode: restic.Mode{Encrypted: true, Password: labKey}}
	cat := rescue.ResticCatalog{Restic: restic.Restic{Bin: "restic", CacheDir: t.TempDir()}, Work: t.TempDir()}
	ids := identities(t, src, a)
	if _, err := cat.Backup(ctx, repo, "lab", filesSource{src, files}, ids); err != nil {
		t.Fatal(err)
	}
	images, err := cat.Images(ctx, repo)
	if err != nil || len(images) != 1 {
		t.Fatalf("images %+v: %v", images, err)
	}
	records, err := cat.Records(ctx, images[0], 0)
	if err != nil {
		t.Fatal(err)
	}

	file := filepath.Join(t.TempDir(), "disk.img")
	it, err := diskimage.CreateImageTarget(file, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	plan, err := cat.Plan(ctx, images[0], 0, it.Identity(), diskimage.GrowNone)
	if err != nil {
		t.Fatal(err)
	}
	if err := cat.Restore(ctx, images[0], plan, it, false, func(float64) {}); err != nil {
		t.Fatal(err)
	}
	if err := it.Close(); err != nil {
		t.Fatal(err)
	}
	ts, err := src.AttachImages(ctx, []string{file}, ids)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ts[0].Close() })
	if _, err := src.RestoreFiles(ctx, map[string]diskimage.Target{filepath.Base(a): ts[0]}, records, nil, files, nil); err != nil {
		t.Fatal(err)
	}
	if err := ts[0].Close(); err != nil {
		t.Fatal(err)
	}
	// The helper lets go of the loop device once it sees the session end.
	if left := sh(t, fmt.Sprintf(`for i in $(seq 50); do [ -z "$(losetup -j %[1]s)" ] && exit 0; sleep 0.1; done; losetup -j %[1]s`, file)); left != "" {
		t.Errorf("the helper left the image file attached: %s", left)
	}

	dev := sh(t, "losetup -fP --show "+file)
	t.Cleanup(func() { _ = exec.Command("losetup", "-d", dev).Run() })
	r := t.TempDir()
	sh(t, fmt.Sprintf("udevadm settle && mount -o ro %sp1 %s", dev, r))
	t.Cleanup(func() { _ = exec.Command("umount", r).Run() })
	sameTree(t, orig+"/docs", r+"/docs")
}

// TestLabSpanningImageForTheStick images a system whose root lies on a
// volume group over a partition of each of two disks, in file mode into
// BV_STICK_REPO, for the rescue stick's end-to-end run to restore onto two
// disks, and writes the checksums of its files to BV_STICK_SUMS.
func TestLabSpanningImageForTheStick(t *testing.T) {
	labOnly(t)
	repo, sums := os.Getenv("BV_STICK_REPO"), os.Getenv("BV_STICK_SUMS")
	if repo == "" || sums == "" {
		t.Skip("BV_STICK_REPO and BV_STICK_SUMS name the repository and the checksum file")
	}
	password := os.Getenv("BV_STICK_PASSWORD")
	ctx := context.Background()
	a, b := loop(t, "sa", "400M"), loop(t, "sb", "400M")
	m := filepath.Join(t.TempDir(), "sys")
	sh(t, fmt.Sprintf(`sgdisk -n1:0:+100M -t1:8300 -n2:0:0 -t2:8e00 %[1]s >/dev/null
sgdisk -n1:0:0 -t1:8e00 %[2]s >/dev/null
udevadm settle
mkfs.ext4 -q -L labspanboot %[1]sp1
pvcreate -q %[1]sp2 %[2]sp1 && vgcreate -q labspan %[1]sp2 %[2]sp1
lvcreate -q -y -l 100%%FREE -n root labspan
mkfs.ext4 -q /dev/labspan/root
mkdir -p %[3]s && mount /dev/labspan/root %[3]s
mkdir -p %[3]s/boot %[3]s/etc %[3]s/dev %[3]s/proc %[3]s/sys %[3]s/run && mount %[1]sp1 %[3]s/boot
printf '/dev/mapper/labspan-root / ext4 defaults 0 1\n' > %[3]s/etc/fstab
echo 'ID=debian' > %[3]s/etc/os-release`, a, b, m))
	t.Cleanup(func() {
		_ = exec.Command("umount", "--recursive", m).Run()
		_ = exec.Command("vgchange", "-q", "-an", "labspan").Run()
	})
	fill(t, m, "root")
	sh(t, fmt.Sprintf("sync && cd %s && sha256sum docs/hello.txt docs/deep/blob.bin > %s", m, sums))

	src := labServer(t, m)
	files := linuxdisk.FileRepo{
		Location: repo, Env: []string{"RESTIC_PASSWORD=" + password, "RESTIC_CACHE_DIR=" + t.TempDir()}, Host: "span",
		Tags: []string{diskimage.FilesTag("span"), diskimage.RunTag("1")},
	}
	r := rescue.Repo{Location: repo, Mode: restic.Mode{Encrypted: true, Password: password}}
	cat := rescue.ResticCatalog{Restic: restic.Restic{Bin: "restic", CacheDir: t.TempDir()}, Work: t.TempDir()}
	if _, err := cat.Backup(ctx, r, "span", filesSource{src, files}, identities(t, src, a, b)); err != nil {
		t.Fatal(err)
	}
}

// TestLabZFSPoolComesBackInFileMode backs up a mirrored pool with a log
// device, nested datasets, a legacy mount, an encrypted dataset and a
// volume through a recursive snapshot, and creates it again on empty disks.
func TestLabZFSPoolComesBackInFileMode(t *testing.T) {
	labOnly(t)
	var disks []string
	for _, n := range []string{"z0", "z1", "z2"} {
		d := loop(t, n, "500M")
		sh(t, "sgdisk -n1:0:0 -t1:bf01 "+d+" >/dev/null")
		partitions(t, d, 1)
		disks = append(disks, d)
	}
	m := filepath.Join(t.TempDir(), "z")
	legacy := filepath.Join(t.TempDir(), "legacy")
	sh(t, fmt.Sprintf(`zpool create -f -o autotrim=on -o comment=lab -O compression=lz4 -O mountpoint=%[1]s labzfs mirror %[2]s %[3]s log %[4]s
zfs create -o compression=zstd labzfs/home
zfs create -o recordsize=16K labzfs/home/alice
zfs create -o mountpoint=legacy labzfs/legacy
mkdir -p %[5]s && mount -t zfs labzfs/legacy %[5]s
printf '%%s' '%[6]s' | zfs create -o encryption=aes-256-gcm -o keyformat=passphrase -o keylocation=prompt labzfs/secret
zfs create -o canmount=off labzfs/off
zfs create -V 64M labzfs/vol
udevadm wait --settle --timeout=60 /dev/zvol/labzfs/vol
head -c 40M /dev/urandom > /dev/zvol/labzfs/vol`, m, disks[0]+"p1", disks[1]+"p1", disks[2]+"p1", legacy, labKey))
	volSum := sh(t, "sync && sha256sum /dev/zvol/labzfs/vol | cut -d' ' -f1")
	t.Cleanup(func() {
		_ = exec.Command("umount", legacy).Run()
		_ = exec.Command("zpool", "export", "-f", "labzfs").Run()
	})
	fill(t, m, "root")
	fill(t, m+"/home/alice", "alice")
	fill(t, m+"/secret", "secret")
	fill(t, legacy, "legacy")
	orig := t.TempDir()
	sh(t, fmt.Sprintf("sync && cp -a %s/. %s/z/ && cp -a %s/. %s/legacy/", m, orig, legacy, orig))

	set := openSet(t, labServer(t, "/"), disks...)
	st, plan, paths := set.Stack(), set.Plan(), set.Paths()
	if plan.Mode != linuxdisk.ModeFiles || plan.Reason != linuxdisk.ReasonZFS || len(plan.Files) != 5 || !slices.Equal(plan.Volumes, []string{"labzfs/vol"}) {
		t.Fatalf("plan %+v", plan)
	}
	if !strings.Contains(sh(t, "zfs list -H -t snapshot -o name"), "labzfs/home/alice@"+zfsSnapName) {
		t.Fatal("the open set has no recursive snapshot")
	}
	sh(t, "echo after > "+m+"/home/alice/after.txt && printf after | dd of=/dev/zvol/labzfs/vol conv=notrunc status=none")
	repo := newRepo(t)
	snaps := backupFiles(t, set, repo)
	images := map[string]image{}
	for i, d := range set.Disks() {
		images[set.Names()[i]] = takeImage(t, d)
		t.Logf("%s: imaged %d bytes", set.Names()[i], images[set.Names()[i]].size())
	}
	for _, d := range set.Disks() {
		_ = d.Close()
	}
	if out := sh(t, "zfs list -H -t snapshot,volume -o name"); strings.Contains(out, zfsSnapName) {
		t.Fatalf("the snapshot or the clone outlived the set:\n%s", out)
	}
	for name, im := range images {
		if im.size() > 1<<20 && !slices.Contains(plan.Volumes, name) {
			t.Errorf("%s: %d bytes imaged, the pool belongs to restic", name, im.size())
		}
	}

	sh(t, "umount "+legacy+" && zpool export labzfs")
	targets := map[string]string{}
	for i, d := range disks {
		sh(t, "losetup -d "+d)
		targets[filepath.Base(d)] = loop(t, fmt.Sprintf("t%d", i), "500M")
	}
	restore(t, st, plan, paths, images, targets, repo, snaps, linuxdisk.RestoreOptions{})

	r := t.TempDir()
	sh(t, fmt.Sprintf(`zpool import -d /dev -R %[1]s labzfs
printf '%%s' '%[2]s' | zfs load-key labzfs/secret
zfs mount -a
mkdir -p %[1]s/legacy-check && mount -t zfs labzfs/legacy %[1]s/legacy-check`, r, labKey))
	t.Cleanup(func() {
		_ = exec.Command("umount", r+"/legacy-check").Run()
		_ = exec.Command("zpool", "export", "-f", "labzfs").Run()
	})
	if _, err := os.Stat(filepath.Join(r, m, "home/alice/after.txt")); err == nil {
		t.Error("the backup holds a file written after the snapshot")
	}
	sameTree(t, orig+"/z", filepath.Join(r, m))
	if got := sh(t, "udevadm wait --settle --timeout=60 /dev/zvol/labzfs/vol && sha256sum /dev/zvol/labzfs/vol | cut -d' ' -f1"); got != volSum {
		t.Errorf("the volume came back with sum %s, want %s", got, volSum)
	}
	sameTree(t, orig+"/legacy", r+"/legacy-check")
	props := sh(t, `zfs get -H -o name,property,value compression,recordsize,encryption,canmount,volsize,mountpoint labzfs/home labzfs/home/alice labzfs/secret labzfs/off labzfs/vol labzfs/legacy | awk '$3 != "-"'`)
	for _, want := range []string{
		"labzfs/home\tcompression\tzstd", "labzfs/home/alice\trecordsize\t16K", "labzfs/secret\tencryption\taes-256-gcm",
		"labzfs/off\tcanmount\toff", "labzfs/vol\tvolsize\t64M", "labzfs/legacy\tmountpoint\tlegacy",
	} {
		if !strings.Contains(props, want) {
			t.Errorf("missing %q in\n%s", want, props)
		}
	}
	status := sh(t, "zpool status -P labzfs")
	if !strings.Contains(status, "mirror-0") || !strings.Contains(status, "logs") {
		t.Errorf("layout:\n%s", status)
	}
	if got := sh(t, "zpool get -H -o value autotrim,comment labzfs"); got != "on\nlab" {
		t.Errorf("pool properties %q", got)
	}
}

// TestLabSystemOnZFSBootsFromItsNewPool builds a Debian system that boots
// from a ZFS pool out of the lab VM's own root, images it and restores it
// onto BV_LAB_ZTARGET, where the pool comes back with a new GUID. The lab
// then boots the target with BIOS and UEFI.
func TestLabSystemOnZFSBootsFromItsNewPool(t *testing.T) {
	labOnly(t)
	target := os.Getenv("BV_LAB_ZTARGET")
	if target == "" {
		t.Skip("no disk for the system on ZFS attached")
	}
	src := loop(t, "zsys", "6G")
	sh(t, "sgdisk -n1:0:+1M -t1:ef02 -n2:0:+128M -t2:ef00 -n3:0:0 -t3:bf00 "+src+" >/dev/null")
	partitions(t, src, 3)
	m := "/mnt/zsys"
	cache := filepath.Join(t.TempDir(), "zpool.cache")
	// The pool keeps to the features grub reads, since /boot lives on it.
	sh(t, fmt.Sprintf(`mkfs.vfat -F 32 -n EFI %[1]sp2 >/dev/null
zpool create -f -o ashift=12 -o compatibility=grub2 -o cachefile=%[3]s -R %[2]s \
	-O canmount=off -O mountpoint=/ -O compression=lz4 -O acltype=posixacl -O xattr=sa rpool %[1]sp3
zfs create -o canmount=off -o mountpoint=none rpool/ROOT
zfs create -o canmount=noauto -o mountpoint=/ rpool/ROOT/debian
zfs mount rpool/ROOT/debian
zfs create -o mountpoint=/home rpool/home
zpool set bootfs=rpool/ROOT/debian rpool`, src, m, cache))
	t.Cleanup(func() {
		_ = exec.Command("umount", "-R", m+"/boot/efi").Run()
		_ = exec.Command("zpool", "export", "-f", "rpool").Run()
	})
	// Something in the copied system can keep its sysfs busy after the
	// chroot. The log then shows what before the lazy unmount.
	t.Log(sh(t, fmt.Sprintf(`rsync -aHAX --one-file-system --exclude=/tmp/* --exclude=/var/tmp/* --exclude=/usr/src/* \
	--exclude=/var/lib/dkms/* --exclude=/var/cache/apt/* --exclude=/var/lib/apt/lists/* --exclude=/usr/share/doc/* \
	--exclude=/usr/share/man/* --exclude=/var/log/journal/* --exclude=/home/* --exclude=/root/* --exclude=/mnt/* / %[1]s/
mkdir -p %[1]s/boot/efi %[1]s/etc/zfs %[1]s/etc/default/grub.d %[1]s/home/alice && echo alice > %[1]s/home/alice/hello.txt
cp %[2]s %[1]s/etc/zfs/zpool.cache
mount %[3]sp2 %[1]s/boot/efi && cp -r /boot/efi/EFI %[1]s/boot/efi/
printf 'UUID=%%s /boot/efi vfat umask=0077 0 1\n' "$(blkid -s UUID -o value %[3]sp2)" > %[1]s/etc/fstab
echo 'GRUB_CMDLINE_LINUX="$GRUB_CMDLINE_LINUX root=ZFS=rpool/ROOT/debian"' > %[1]s/etc/default/grub.d/90-zfs.cfg
mount --bind /dev %[1]s/dev && mount -t proc proc %[1]s/proc && mount -t sysfs sysfs %[1]s/sys && mount --bind /run %[1]s/run
chroot %[1]s update-initramfs -u -k all >/dev/null
chroot %[1]s grub-mkconfig -o /boot/grub/grub.cfg 2>/dev/null
chroot %[1]s grub-install --target=x86_64-efi --efi-directory=/boot/efi --no-nvram 2>&1
echo MODULES=dep > %[1]s/etc/initramfs-tools/conf.d/dep
umount %[1]s/dev %[1]s/proc %[1]s/run
umount %[1]s/sys || { grep " %[1]s/sys" /proc/self/mountinfo; ls -l /proc/*/root /proc/*/cwd 2>/dev/null | grep %[1]s; umount -R -l %[1]s/sys; }
umount %[1]s/boot/efi`, m, cache, src)))
	oldGUID := sh(t, "zpool get -H -o value guid rpool")

	set := openSet(t, labServer(t, m), src)
	st, plan, paths := set.Stack(), set.Plan(), set.Paths()
	if plan.Mode != linuxdisk.ModeFiles || plan.Reason != linuxdisk.ReasonZFS {
		t.Fatalf("plan %+v", plan)
	}
	if ds, _ := st.Dataset("rpool/ROOT/debian"); ds.Target != "/" || ds.Props["mountpoint"] != "/" {
		t.Fatalf("the root dataset reads as %+v", ds)
	}
	if st.System["linux.zpool-cache"] == "" {
		t.Fatalf("the system's zpool.cache went unseen: %v", st.System)
	}
	repo := newRepo(t)
	snaps := backupFiles(t, set, repo)
	images := map[string]image{}
	for i, d := range set.Disks() {
		images[set.Names()[i]] = takeImage(t, d)
	}
	_ = set.Close()
	sh(t, "zpool export rpool && losetup -d "+src)

	// The system builds its initramfs for its own machine alone. Restored
	// for another one, it has to carry every storage driver.
	restore(t, st, plan, paths, images, map[string]string{filepath.Base(src): target}, repo, snaps, linuxdisk.RestoreOptions{OtherHardware: true})

	chk := "/mnt/zchk"
	sh(t, fmt.Sprintf("zpool import -d /dev -N -o readonly=on -R %[1]s rpool && zfs mount rpool/ROOT/debian && zfs mount rpool/home", chk))
	t.Cleanup(func() { _ = exec.Command("zpool", "export", "-f", "rpool").Run() })
	newGUID := sh(t, "zpool get -H -o value guid rpool")
	if newGUID == oldGUID {
		t.Fatalf("the pool kept its GUID %s", oldGUID)
	}
	if out := sh(t, "zdb -C -U "+chk+"/etc/zfs/zpool.cache | awk '$1 == \"pool_guid:\" {print $2}'"); out != newGUID {
		t.Errorf("the restored zpool.cache names pool %q, the pool is %s", out, newGUID)
	}
	unpacked := t.TempDir()
	sh(t, fmt.Sprintf("unmkinitramfs $(ls %s/boot/initrd.img-* | tail -n 1) %s", chk, unpacked))
	if out := sh(t, fmt.Sprintf("find %s -path '*etc/zfs/zpool.cache' -exec cmp {} %s/etc/zfs/zpool.cache \\; -print", unpacked, chk)); out == "" {
		t.Error("the initramfs does not carry the new zpool.cache")
	}
	// The lab VM's disks hang off virtio, so a build for it alone leaves
	// the SATA driver out.
	if out := sh(t, fmt.Sprintf("find %s -name 'ahci.ko*'", unpacked)); out == "" {
		t.Error("the initramfs lacks the storage drivers of other machines")
	}
	if _, err := os.Stat(chk + "/etc/initramfs-tools/conf.d/zz-bombvault-generic"); err == nil {
		t.Error("the setting for the new hardware stayed in the system")
	}
	if got := sh(t, "cat "+chk+"/home/alice/hello.txt"); got != "alice" {
		t.Errorf("home holds %q", got)
	}
	t.Logf("pool GUID %s, was %s", newGUID, oldGUID)
}

// TestLabNestedBtrfsSubvolumesComeBack backs up a btrfs disk in file mode
// whose mounted subvolume holds subvolumes without a mount of their own, a
// snapper style snapshot among them, and restores it onto an empty disk.
func TestLabNestedBtrfsSubvolumesComeBack(t *testing.T) {
	labOnly(t)
	src := loop(t, "nested", "1G")
	sh(t, "sgdisk -n1:0:0 "+src+" >/dev/null")
	partitions(t, src, 1)
	part := linuxdisk.PartPath(src, 1)
	top := filepath.Join(t.TempDir(), "top")
	m := filepath.Join(t.TempDir(), "b")
	sh(t, fmt.Sprintf(`mkfs.btrfs -q %[1]s && mkdir -p %[2]s %[3]s && mount %[1]s %[2]s
btrfs subvolume create %[2]s/@ >/dev/null
mkdir -p %[2]s/@/home/alice
btrfs subvolume create %[2]s/@/home/alice/project >/dev/null
echo nested > %[2]s/@/home/alice/project/hello.txt
btrfs subvolume create %[2]s/@/home/alice/project/build >/dev/null
echo deeper > %[2]s/@/home/alice/project/build/out.txt
echo root > %[2]s/@/root.txt
btrfs subvolume create %[2]s/@/.snapshots >/dev/null
mkdir %[2]s/@/.snapshots/1 && echo '<snapshot/>' > %[2]s/@/.snapshots/1/info.xml
btrfs subvolume snapshot -r %[2]s/@ %[2]s/@/.snapshots/1/snapshot >/dev/null
btrfs subvolume create %[2]s/@data >/dev/null
umount %[2]s && mount -o subvol=@ %[1]s %[3]s`, part, top, m))
	t.Cleanup(func() { _ = exec.Command("umount", m).Run() })

	set := openSet(t, labServer(t, "/"), src)
	st, plan, paths := set.Stack(), set.Plan(), set.Paths()
	got := map[string]string{}
	for _, f := range plan.Files {
		got[strings.TrimPrefix(f.Target, m)] = f.Root
	}
	want := map[string]string{"": "/@", "/home/alice/project": "/@/home/alice/project", "/home/alice/project/build": "/@/home/alice/project/build", "/.snapshots": "/@/.snapshots"}
	if plan.Mode != linuxdisk.ModeFiles || !maps.Equal(got, want) {
		t.Fatalf("plan %+v", plan)
	}
	repo := newRepo(t)
	snaps := backupFiles(t, set, repo)
	im := takeImage(t, set.Disks()[0])
	_ = set.Close()
	d, _ := st.Device(filepath.Base(part))
	if left := st.LeftOutSubvolumes(d); !slices.Equal(left, []string{"/@/.snapshots/1/snapshot", "/@data"}) {
		t.Errorf("left out %q", left)
	}
	// mkfs.btrfs refuses a UUID that another disk still carries.
	sh(t, "umount "+m+" && losetup -d "+src+" && btrfs device scan --forget")
	target := loop(t, "nested-target", "1G")

	name := filepath.Base(src)
	restore(t, st, plan, paths, map[string]image{name: im}, map[string]string{name: target}, repo, snaps, linuxdisk.RestoreOptions{})
	chk := filepath.Join(t.TempDir(), "chk")
	sh(t, fmt.Sprintf("mkdir -p %[2]s && mount -o ro,subvol=@ %[1]s %[2]s", linuxdisk.PartPath(target, 1), chk))
	t.Cleanup(func() { _ = exec.Command("umount", chk).Run() })
	for file, content := range map[string]string{"root.txt": "root", "home/alice/project/hello.txt": "nested", "home/alice/project/build/out.txt": "deeper", ".snapshots/1/info.xml": "<snapshot/>"} {
		if b, err := os.ReadFile(filepath.Join(chk, file)); err != nil || strings.TrimSpace(string(b)) != content {
			t.Errorf("%s: %q, %v", file, b, err)
		}
	}
	// The root folder of a subvolume is inode 256.
	for _, sv := range []string{"home/alice/project", "home/alice/project/build", ".snapshots"} {
		if ino := sh(t, "stat -c %i "+filepath.Join(chk, sv)); ino != "256" {
			t.Errorf("%s came back as a plain folder, inode %s", sv, ino)
		}
	}
	t.Logf("subvolumes:\n%s", sh(t, "btrfs subvolume list "+chk))
}

// TestLabFedoraBootsOnOtherHardware restores the Fedora cloud system on
// BV_LAB_FEDORA, set to build its initramfs with dracut for its own machine
// alone, for other hardware onto BV_LAB_FEDORA_TARGET. The lab then boots
// the target with BIOS and UEFI.
func TestLabFedoraBootsOnOtherHardware(t *testing.T) {
	restoreForOtherHardware(t, os.Getenv("BV_LAB_FEDORA"), os.Getenv("BV_LAB_FEDORA_TARGET"), distro{
		name: "fedora", initramfs: "dracut",
		mount: `mount -o subvol=root,compress=zstd:1 {root} {m}
mount -o subvol=boot {root} {m}/boot
mount -o subvol=home {root} {m}/home
mount -o subvol=var {root} {m}/var
mount {esp} {m}/boot/efi`,
		ownMachine: `echo 'hostonly="yes"' > {m}/etc/dracut.conf.d/90-lab-own-machine.conf`,
		check:      `mount -o ro,subvol=root {root} {m} && mount -o ro,subvol=boot {root} {m}/boot`,
		image:      "boot/initramfs-*.img",
	})
}

// TestLabArchBootsOnOtherHardware restores the Arch cloud system on
// BV_LAB_ARCH, set to build its initramfs with mkinitcpio's autodetect, for
// other hardware onto BV_LAB_ARCH_TARGET. The lab then boots the target with
// BIOS and UEFI.
func TestLabArchBootsOnOtherHardware(t *testing.T) {
	restoreForOtherHardware(t, os.Getenv("BV_LAB_ARCH"), os.Getenv("BV_LAB_ARCH_TARGET"), distro{
		name: "arch", initramfs: "mkinitcpio",
		mount: `mount -o compress=zstd:1 {root} {m} && mount {esp} {m}/efi`,
		// A cloud image may leave autodetect out to start anywhere, so the lab
		// puts it back.
		ownMachine: `f={m}/etc/mkinitcpio.conf
grep -q '^HOOKS=.*autodetect' $f || sed -i -E 's/^HOOKS=\((base( udev| systemd)?)/HOOKS=(\1 autodetect/' $f
grep '^HOOKS=.*autodetect' $f`,
		check: `mount -o ro {root} {m}`,
		image: "boot/initramfs-linux.img",
	})
}

// distro is how the lab handles a cloud image whose ESP is partition 2 and
// whose btrfs root is partition 3. The shell snippets get {root}, {esp} and
// {m}, the folder the system goes to.
type distro struct {
	name, initramfs          string
	mount, ownMachine, check string
	// image is the initramfs to look into, as a glob under the root.
	image string
}

func restoreForOtherHardware(t *testing.T, subject, target string, d distro) {
	labOnly(t)
	if subject == "" || target == "" {
		t.Skip("no " + d.name + " disk attached")
	}
	at := func(disk, m string) *strings.Replacer {
		return strings.NewReplacer("{root}", linuxdisk.PartPath(disk, 3), "{esp}", linuxdisk.PartPath(disk, 2), "{m}", m)
	}
	m := "/mnt/" + d.name
	sh(t, "mkdir -p "+m+"\n"+at(subject, m).Replace(d.mount))
	t.Cleanup(func() { _ = exec.Command("umount", "-R", m).Run() })
	// The first start on the new machine must not stop at a prompt.
	sh(t, at(subject, m).Replace(d.ownMachine+"\nln -sf /dev/null {m}/etc/systemd/system/systemd-firstboot.service"))

	set := openSet(t, labServer(t, m), subject)
	st, plan, paths := set.Stack(), set.Plan(), set.Paths()
	if plan.Mode != linuxdisk.ModeFiles || st.System["linux.initramfs"] != d.initramfs {
		t.Fatalf("plan %+v, system %v", plan, st.System)
	}
	repo := newRepo(t)
	snaps := backupFiles(t, set, repo)
	im := takeImage(t, set.Disks()[0])
	_ = set.Close()
	st, plan = asRoot(st, plan, m)
	t.Logf("files %+v, system %v", plan.Files, st.System)
	// The new machine lacks the old disk, and mkfs.btrfs refuses a UUID
	// that another disk still carries.
	sh(t, "umount -R "+m+" && wipefs -qa "+subject+"?* && btrfs device scan --forget")

	name := filepath.Base(subject)
	restore(t, st, plan, paths, map[string]image{name: im}, map[string]string{name: target}, repo, snaps, linuxdisk.RestoreOptions{OtherHardware: true})

	chk := m + "-check"
	sh(t, "mkdir -p "+chk+"\n"+at(target, chk).Replace(d.check))
	t.Cleanup(func() { _ = exec.Command("umount", "-R", chk).Run() })
	unpacked := t.TempDir()
	sh(t, fmt.Sprintf("unmkinitramfs $(ls %s/%s | tail -n 1) %s", chk, d.image, unpacked))
	names := func(dir string) []string {
		return strings.Fields(sh(t, "find "+dir+" -name '*.ko*' | sed 's#.*/##; s#\\.ko.*##' | sort -u"))
	}
	system, carried := names(chk+"/usr/lib/modules"), names(unpacked)
	// The lab VM has none of these, so a build for it alone leaves them out.
	var want []string
	for _, mod := range []string{"nvme", "mpt3sas", "megaraid_sas", "vmw_pvscsi", "hv_storvsc", "xen-blkfront", "smartpqi", "aacraid"} {
		if slices.Contains(system, mod) {
			want = append(want, mod)
		}
	}
	if len(want) == 0 {
		t.Fatal("the system has none of the storage drivers the check looks for")
	}
	for _, mod := range want {
		if !slices.Contains(carried, mod) {
			t.Errorf("the initramfs lacks %s", mod)
		}
	}
	t.Logf("the initramfs carries %d modules, among them %v", len(carried), want)
}

// asRoot has the plan and stack of a system mounted at m read as if the
// helper had run inside that system, where m is /.
func asRoot(st linuxdisk.Stack, plan linuxdisk.Plan, m string) (linuxdisk.Stack, linuxdisk.Plan) {
	trim := func(p string) string {
		if p == m {
			return "/"
		}
		if rest, ok := strings.CutPrefix(p, m+"/"); ok {
			return "/" + rest
		}
		return p
	}
	plan.Files = slices.Clone(plan.Files)
	for i := range plan.Files {
		plan.Files[i].Target = trim(plan.Files[i].Target)
	}
	st.Devices = slices.Clone(st.Devices)
	for i := range st.Devices {
		st.Devices[i].Mounts = slices.Clone(st.Devices[i].Mounts)
		for j := range st.Devices[i].Mounts {
			st.Devices[i].Mounts[j].Target = trim(st.Devices[i].Mounts[j].Target)
		}
	}
	return st, plan
}

// TestLabGrowPartitionFillsTheBiggerPartitionOfADisk grows ext4 into its
// partition on a loop device once the table makes the partition bigger, as
// a restore target on a Linux disk does after the core wrote the new table.
func TestLabGrowPartitionFillsTheBiggerPartitionOfADisk(t *testing.T) {
	labOnly(t)
	dev := loop(t, "grow", "256M")
	part := linuxdisk.PartPath(dev, 1)
	sh(t, "sgdisk -n1:2048:+64M "+dev+" >/dev/null")
	partitions(t, dev, 1)
	sh(t, "mkfs.ext4 -q "+part)
	sh(t, "sgdisk -d1 -n1:2048:0 "+dev+" >/dev/null")
	partitions(t, dev, 1)
	if err := linuxdisk.GrowPartition(context.Background(), dev, diskimage.Partition{Index: 1, FS: "ext4"}); err != nil {
		t.Fatal(err)
	}
	fs, _ := strconv.ParseInt(sh(t, "dumpe2fs -h "+part+" 2>/dev/null | awk -F: '/^Block count/ {c = $2} /^Block size/ {s = $2} END {printf \"%d\", c * s}'"), 10, 64)
	size, _ := strconv.ParseInt(sh(t, "blockdev --getsize64 "+part), 10, 64)
	if fs > size || fs <= size-4096 {
		t.Fatalf("the file system holds %d bytes of the partition's %d", fs, size)
	}
}

// TestLabStickImageGoesOntoALoopDeviceAndNowhereElse writes a stick image
// through the helper onto a loop device and has the helper refuse the disk
// the VM runs from and a loop device with a mounted file system.
func TestLabStickImageGoesOntoALoopDeviceAndNowhereElse(t *testing.T) {
	labOnly(t)
	ctx := context.Background()
	src := labServer(t, "/")
	iso := filepath.Join(t.TempDir(), "stick.iso")
	sh(t, "head -c 20M /dev/urandom > "+iso)
	stick := loop(t, "stick", "64M")
	var finished []string
	err := src.WriteStick(ctx, iso, stick, func(phase string, done float64) {
		if done == 1 {
			finished = append(finished, phase)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(finished, []string{"write", "verify"}) {
		t.Fatalf("finished %v", finished)
	}
	sh(t, fmt.Sprintf("cmp -n $(stat -c %%s %[1]s) %[1]s %[2]s", iso, stick))

	system := sh(t, "lsblk -no PKNAME $(findmnt -no SOURCE /)")
	if err := src.WriteStick(ctx, iso, system, nil); err == nil {
		t.Fatalf("the stick went onto %s, the disk the VM runs from", system)
	} else {
		t.Logf("%s: %v", system, err)
	}
	busy := loop(t, "busy", "64M")
	sh(t, "mkfs.ext4 -q "+busy+" && mkdir -p /mnt/busy && mount "+busy+" /mnt/busy")
	t.Cleanup(func() { _ = exec.Command("umount", "/mnt/busy").Run() })
	if err := src.WriteStick(ctx, iso, busy, nil); err == nil || !strings.Contains(err.Error(), "mounted at /mnt/busy") {
		t.Fatalf("a mounted loop device: %v", err)
	}
}

// TestLabLockPartitionUnmountsAPartitionAndRefusesABusyOne takes a mounted
// partition of a loop device, read-only bind mount and all, from the system
// and gives it back with the same flags. It leaves the partition alone while
// a process works inside it or while a mount shows only a directory of it.
func TestLabLockPartitionUnmountsAPartitionAndRefusesABusyOne(t *testing.T) {
	labOnly(t)
	ctx := context.Background()
	dev := loop(t, "lock", "64M")
	sh(t, "sgdisk -n1:2048:0 "+dev+" >/dev/null")
	partitions(t, dev, 1)
	part := linuxdisk.PartPath(dev, 1)
	sh(t, "mkfs.ext4 -q "+part+" && mkdir -p /mnt/lock /mnt/lockbind && mount "+part+" /mnt/lock && mount --bind /mnt/lock /mnt/lockbind && mount -o remount,bind,ro /mnt/lockbind")
	t.Cleanup(func() { _ = exec.Command("umount", "/mnt/lockbind", "/mnt/lock").Run() })
	p := diskimage.Partition{Index: 1, Mount: "/mnt/lock"}

	unlock, err := linuxdisk.LockPartition(ctx, dev, p)
	if err != nil {
		t.Fatal(err)
	}
	if out, _ := exec.Command("findmnt", "-rn", "-S", part).Output(); len(out) != 0 {
		t.Fatalf("still mounted:\n%s", out)
	}
	if err := unlock(); err != nil {
		t.Fatal(err)
	}
	if got := sh(t, "findmnt -rn -o TARGET -S "+part+" | sort | tr '\\n' ' '"); got != "/mnt/lock /mnt/lockbind" {
		t.Fatalf("mounted again at %q", got)
	}
	if got := sh(t, "findmnt -rn -o OPTIONS /mnt/lockbind"); !strings.HasPrefix(got, "ro,") {
		t.Fatalf("the read-only bind mount came back with %q", got)
	}
	if got := sh(t, "findmnt -rn -o OPTIONS /mnt/lock"); !strings.HasPrefix(got, "rw,") {
		t.Fatalf("the partition came back with %q", got)
	}

	busy := exec.Command("sleep", "60")
	busy.Dir = "/mnt/lock"
	if err := busy.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = busy.Process.Kill(); _ = busy.Wait() }()
	if _, err := linuxdisk.LockPartition(ctx, dev, p); err == nil || !strings.Contains(err.Error(), "in use") {
		t.Fatalf("a busy partition: %v", err)
	}
	if got := sh(t, "findmnt -rn -o TARGET -S "+part+" | sort | tr '\\n' ' '"); got != "/mnt/lock /mnt/lockbind" {
		t.Fatalf("after the refusal it is mounted at %q", got)
	}

	sh(t, "mkdir -p /mnt/lock/sub /mnt/locksub && mount --bind /mnt/lock/sub /mnt/locksub")
	t.Cleanup(func() { _ = exec.Command("umount", "/mnt/locksub").Run() })
	if _, err := linuxdisk.LockPartition(ctx, dev, p); err == nil || !strings.Contains(err.Error(), "shows only /sub") {
		t.Fatalf("a partition bound from a directory: %v", err)
	}
	if got := sh(t, "findmnt -rn -o TARGET | grep '^/mnt/lock' | sort | tr '\\n' ' '"); got != "/mnt/lock /mnt/lockbind /mnt/locksub" {
		t.Fatalf("after refusing the directory it is mounted at %q", got)
	}
}
