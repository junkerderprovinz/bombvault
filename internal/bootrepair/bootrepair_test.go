package bootrepair_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/bootrepair"
	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// fakeRunner records the commands and answers each by the first reply whose
// prefix the command line starts with.
type fakeRunner struct {
	ran     []string
	replies map[string]string
	fail    map[string]bool
	// regs keeps the .reg files hivexregedit was handed, by hive.
	regs map[string]string
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) (string, error) {
	line := strings.Join(append([]string{name}, args...), " ")
	f.ran = append(f.ran, line)
	if name == "hivexregedit" {
		if f.regs == nil {
			f.regs = map[string]string{}
		}
		b, err := os.ReadFile(args[len(args)-1])
		if err != nil {
			return "", err
		}
		f.regs[filepath.Base(args[len(args)-2])] = string(b)
	}
	for prefix, failed := range f.fail {
		if failed && strings.HasPrefix(line, prefix) {
			return "", errors.New("exit status 1")
		}
	}
	for prefix, out := range f.replies {
		if strings.HasPrefix(line, prefix) {
			return out, nil
		}
	}
	return "", nil
}

func (f *fakeRunner) ranLike(prefix string) bool {
	return slices.ContainsFunc(f.ran, func(l string) bool { return strings.HasPrefix(l, prefix) })
}

func windowsDisk() bootrepair.Disk {
	return bootrepair.Disk{Path: "/dev/nvme0n1", Partitions: []diskimage.Partition{
		{Index: 1, Role: diskimage.RoleESP, FS: "vfat", GUID: "0f6d0b1e-1111-4a5b-9c0d-aaaaaaaaaaaa"},
		{Index: 2, Role: diskimage.RoleMSR},
		{Index: 3, Role: diskimage.RoleSystem, FS: "ntfs", BitLocker: true},
		{Index: 4, Role: diskimage.RoleRecovery, FS: "ntfs"},
	}}
}

func TestPartitionDeviceNames(t *testing.T) {
	for disk, want := range map[string]string{"/dev/sda": "/dev/sda3", "/dev/nvme0n1": "/dev/nvme0n1p3", "/dev/mmcblk0": "/dev/mmcblk0p3", "/dev/vdb": "/dev/vdb3"} {
		if got := bootrepair.PartitionDevice(disk, 3); got != want {
			t.Errorf("%s partition 3 is %s, want %s", disk, got, want)
		}
	}
}

func TestWindowsGetsABootEntryAndTheNoTPMValues(t *testing.T) {
	mnt := t.TempDir()
	r := &fakeRunner{replies: map[string]string{
		"efibootmgr -v": "BootCurrent: 0001\nBoot0001* UEFI QEMU DVD-ROM\tPciRoot(0x0)/Pci(0x1,0x1)/Ata(0,0,0)\n",
		"hivexget":      "1\n",
	}}
	res, err := bootrepair.Windows(context.Background(), r, windowsDisk(), mnt, bootrepair.Options{NoTPM: true, MovedRecovery: true})
	if err != nil {
		t.Fatal(err)
	}
	if !r.ranLike(`efibootmgr --create --disk /dev/nvme0n1 --part 1 --label Windows Boot Manager --loader \EFI\Microsoft\Boot\bootmgfw.efi`) {
		t.Errorf("no boot entry was made: %q", r.ran)
	}
	if !r.ranLike("mount -t ntfs3 /dev/nvme0n1p3 ") || !r.ranLike("umount ") {
		t.Errorf("the Windows partition was not mounted and let go: %q", r.ran)
	}
	sys := r.regs["SYSTEM"]
	for _, want := range []string{
		`[HKEY_LOCAL_MACHINE\SYSTEM\Setup\MoSetup]`, `"AllowUpgradesWithUnsupportedTPMOrCPU"=dword:00000001`,
		`[HKEY_LOCAL_MACHINE\SYSTEM\Setup\LabConfig]`, `"BypassTPMCheck"=dword:00000001`, `"BypassSecureBootCheck"=dword:00000001`, `"BypassCPUCheck"=dword:00000001`,
		`[HKEY_LOCAL_MACHINE\SYSTEM\ControlSet001\Control\BitLocker]`, `"PreventDeviceEncryption"=dword:00000001`,
	} {
		if !strings.Contains(sys, want) {
			t.Errorf("SYSTEM hive misses %s:\n%s", want, sys)
		}
	}
	if !strings.Contains(r.regs["SOFTWARE"], `reagentc /disable`) || !strings.Contains(r.regs["SOFTWARE"], `\CurrentVersion\RunOnce]`) {
		t.Errorf("no first-boot task moves the recovery environment:\n%s", r.regs["SOFTWARE"])
	}
	for _, n := range []string{bootrepair.NoticeBitLocker, bootrepair.NoticeHello} {
		if !slices.Contains(res.Notices, n) {
			t.Errorf("notices %v miss %s", res.Notices, n)
		}
	}
}

func TestWindowsKeepsAnEntryThatPointsAtTheRestoredESP(t *testing.T) {
	r := &fakeRunner{replies: map[string]string{
		"efibootmgr -v": "Boot0000* Windows Boot Manager\tHD(1,GPT,0F6D0B1E-1111-4A5B-9C0D-AAAAAAAAAAAA,0x800,0x32000)/File(\\EFI\\Microsoft\\Boot\\bootmgfw.efi)\n",
	}}
	res, err := bootrepair.Windows(context.Background(), r, windowsDisk(), t.TempDir(), bootrepair.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r.ranLike("efibootmgr --create") {
		t.Errorf("a second entry was made: %q", r.ran)
	}
	if r.ranLike("mount") || len(r.regs) > 0 {
		t.Errorf("the hive was touched with nothing to write: %q", r.ran)
	}
	if slices.Contains(res.Notices, bootrepair.NoticeHello) || !slices.Contains(res.Notices, bootrepair.NoticeBitLocker) {
		t.Errorf("notices %v", res.Notices)
	}
}

func TestWindowsFallsBackToNTFS3GWhenTheKernelDriverRefuses(t *testing.T) {
	r := &fakeRunner{replies: map[string]string{"hivexget": "2\n"}, fail: map[string]bool{"mount -t ntfs3": true}}
	if _, err := bootrepair.Windows(context.Background(), r, windowsDisk(), t.TempDir(), bootrepair.Options{NoTPM: true}); err != nil {
		t.Fatal(err)
	}
	if !r.ranLike("ntfs-3g -o remove_hiberfile /dev/nvme0n1p3 ") {
		t.Errorf("ntfs-3g was not tried: %q", r.ran)
	}
	if !strings.Contains(r.regs["SYSTEM"], `ControlSet002\Control\BitLocker`) {
		t.Errorf("the current control set was not used:\n%s", r.regs["SYSTEM"])
	}
}

func TestWindowsWithoutEFIVariablesSkipsTheEntry(t *testing.T) {
	r := &fakeRunner{fail: map[string]bool{"efibootmgr": true}}
	res, err := bootrepair.Windows(context.Background(), r, windowsDisk(), t.TempDir(), bootrepair.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(res.Notices, bootrepair.NoticeNoEntry) {
		t.Errorf("notices %v", res.Notices)
	}
}

// linuxRoot fakes the files of a restored Linux root under mnt, which the
// fake mount leaves where they are.
func linuxRoot(t *testing.T, mnt string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		p := filepath.Join(mnt, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil { //nolint:gosec // G301: test folder
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o755); err != nil { //nolint:gosec // G306: a fake program
			t.Fatal(err)
		}
	}
}

func linuxDisk() bootrepair.Disk {
	return bootrepair.Disk{Path: "/dev/vda", Partitions: []diskimage.Partition{
		{Index: 1, Role: diskimage.RoleESP, FS: "vfat"},
		{Index: 2, Role: diskimage.RoleSwap, FS: "swap"},
		{Index: 3, Role: diskimage.RoleSystem, FS: "ext4"},
	}}
}

func TestLinuxReinstallsGrubInAChroot(t *testing.T) {
	mnt := t.TempDir()
	linuxRoot(t, mnt, map[string]string{
		"etc/fstab":                 "UUID=1234 / ext4 defaults 0 1\nUUID=ABCD-EF01 /boot/efi vfat umask=0077 0 1\n",
		"etc/os-release":            "ID=debian\nVERSION_ID=\"13\"\n",
		"usr/sbin/grub-install":     "",
		"usr/sbin/update-grub":      "",
		"usr/sbin/update-initramfs": "",
	})
	r := &fakeRunner{replies: map[string]string{"blkid -U ABCD-EF01": "/dev/vda1\n"}}
	res, err := bootrepair.Linux(context.Background(), r, linuxDisk(), mnt)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"mount /dev/vda3 " + mnt,
		"mount /dev/vda1 " + filepath.Join(mnt, "boot/efi"),
		"mount --bind /dev " + filepath.Join(mnt, "dev"),
		"chroot " + mnt + " grub-install --target=x86_64-efi --efi-directory=/boot/efi --bootloader-id=debian",
		"chroot " + mnt + " update-grub",
		"chroot " + mnt + " update-initramfs -u -k all",
	} {
		if !r.ranLike(want) {
			t.Errorf("did not run %q:\n%s", want, strings.Join(r.ran, "\n"))
		}
	}
	last := r.ran[len(r.ran)-1]
	if last != "umount "+mnt {
		t.Errorf("the root was not let go last: %q", last)
	}
	if res.System != "linux" {
		t.Errorf("system %q", res.System)
	}
}

func TestLinuxWithSystemdBootRunsBootctlAndDracut(t *testing.T) {
	mnt := t.TempDir()
	linuxRoot(t, mnt, map[string]string{
		"etc/fstab":              "UUID=1234 / ext4 defaults 0 1\nUUID=ABCD-EF01 /efi vfat umask=0077 0 1\n",
		"etc/os-release":         "ID=fedora\n",
		"usr/bin/bootctl":        "",
		"efi/loader/loader.conf": "",
		"usr/bin/dracut":         "",
	})
	r := &fakeRunner{replies: map[string]string{"blkid -U ABCD-EF01": "/dev/vda1\n"}}
	if _, err := bootrepair.Linux(context.Background(), r, linuxDisk(), mnt); err != nil {
		t.Fatal(err)
	}
	if !r.ranLike("chroot "+mnt+" bootctl install") || !r.ranLike("chroot "+mnt+" dracut --regenerate-all -f") {
		t.Errorf("ran:\n%s", strings.Join(r.ran, "\n"))
	}
	if r.ranLike("chroot " + mnt + " grub") {
		t.Errorf("grub was run for systemd-boot")
	}
}

func TestLinuxLooksForTheRootOnPartitionsOfUnknownFileSystem(t *testing.T) {
	mnt := t.TempDir()
	linuxRoot(t, mnt, map[string]string{
		"etc/fstab":             "UUID=1234 / ext4 defaults 0 1\n",
		"usr/sbin/grub-install": "",
	})
	disk := bootrepair.Disk{Path: "/dev/vda", Partitions: []diskimage.Partition{
		{Index: 1, Role: diskimage.RoleBIOSBoot},
		{Index: 2, Role: diskimage.RoleData},
	}}
	r := &fakeRunner{}
	if _, err := bootrepair.Linux(context.Background(), r, disk, mnt); err != nil {
		t.Fatal(err)
	}
	if r.ranLike("mount /dev/vda1") || !r.ranLike("mount /dev/vda2 "+mnt) || !r.ranLike("chroot "+mnt+" grub-install --target=i386-pc /dev/vda") {
		t.Errorf("ran:\n%s", strings.Join(r.ran, "\n"))
	}
}

func TestLinuxWithoutARootSaysSo(t *testing.T) {
	r := &fakeRunner{}
	if _, err := bootrepair.Linux(context.Background(), r, linuxDisk(), t.TempDir()); !errors.Is(err, bootrepair.ErrNoRoot) {
		t.Errorf("got %v", err)
	}
	if mounted, unmounted := strings.Count(strings.Join(r.ran, "\n"), "\nmount ")+boolInt(strings.HasPrefix(r.ran[0], "mount ")), strings.Count(strings.Join(r.ran, "\n"), "umount "); mounted != unmounted {
		t.Errorf("mounted %d times and let go %d times:\n%s", mounted, unmounted, strings.Join(r.ran, "\n"))
	}
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
