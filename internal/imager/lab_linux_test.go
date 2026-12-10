//go:build imagelab

package imager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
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

// openSet opens the disks with the given device paths.
func openSet(t *testing.T, src Source, devs ...string) *Set {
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
	set, err := src.OpenSet(ctx, ids)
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
		var id string
		err := set.Backup(context.Background(), i, BackupRequest{Repo: repo, Env: map[string]string{"RESTIC_PASSWORD": labKey}}, func(line string) {
			var ev struct {
				MessageType string `json:"message_type"`
				SnapshotID  string `json:"snapshot_id"`
			}
			if json.Unmarshal([]byte(line), &ev) == nil && ev.MessageType == "summary" {
				id = ev.SnapshotID
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		if id == "" {
			t.Fatalf("restic named no snapshot for file set %d", i)
		}
		snaps = append(snaps, id)
	}
	return snaps
}

func newRepo(t *testing.T) string {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "repo")
	sh(t, "RESTIC_PASSWORD='"+labKey+"' restic init --quiet --repo "+repo)
	return repo
}

// restore puts the imaged disks back onto the targets through the lab's hooks.
func restore(t *testing.T, st linuxdisk.Stack, plan linuxdisk.Plan, paths []string, images map[string]image, targets map[string]string, repo string, snaps []string) string {
	t.Helper()
	records := map[string][]byte{}
	for _, im := range images {
		maps.Copy(records, im.layout.Files)
	}
	mount := filepath.Join(t.TempDir(), "restore")
	rp, err := linuxdisk.PlanRestore(st, plan, linuxdisk.RestoreOptions{
		Targets: targets, Records: records, Mount: mount,
		Keys: map[string][]byte{"*": []byte(labKey)},
	})
	if err != nil {
		t.Fatal(err)
	}
	err = linuxdisk.Execute(context.Background(), rp, records, linuxdisk.Hooks{
		Run: linuxdisk.RunCommand,
		Blocks: func(_ context.Context, disk, target string) error {
			return images[disk].writeTo(target)
		},
		Files: func(ctx context.Context, set int, target string) error {
			return linuxdisk.RunCommand(ctx, nil, "env", "RESTIC_PASSWORD="+labKey, "restic", "restore", "--quiet",
				"--repo", repo, snaps[set]+":"+paths[set], "--target", target)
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
	restore(t, st, plan, nil, map[string]image{name: im}, map[string]string{name: dst}, "", nil)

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
	restore(t, st, plan, nil, map[string]image{name: im}, map[string]string{name: dst}, "", nil)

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
	mount := restore(t, st, plan, paths, images, targets, repo, snaps)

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
// BV_LAB_SUBJECT in file mode and restores it onto BV_LAB_TARGET, which
// the lab then boots on its own.
func TestLabRestoredSystemDiskBoots(t *testing.T) {
	labOnly(t)
	subject, target := os.Getenv("BV_LAB_SUBJECT"), os.Getenv("BV_LAB_TARGET")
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

	name := filepath.Base(subject)
	restore(t, st, plan, paths, map[string]image{name: im}, map[string]string{name: target}, repo, snaps)
	if got, want := blkid(t, linuxdisk.PartPath(target, 1), "UUID"), blkid(t, root, "UUID"); got != want {
		t.Errorf("root UUID %s, want %s", got, want)
	}
}
