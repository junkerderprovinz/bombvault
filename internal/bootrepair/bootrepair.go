// Package bootrepair makes a disk a restore wrote start on the computer it
// now sits in: the firmware's boot entry for Windows and the values its first
// start needs, or the boot loader and initramfs of a Linux reinstalled from a
// chroot.
package bootrepair

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// Runner runs a program and returns what it printed.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (string, error)
}

// Exec runs programs on this system.
type Exec struct{}

func (Exec) Run(ctx context.Context, name string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput() //nolint:gosec // G204: the boot repair's own programs
	if err != nil {
		return string(out), fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// Disk is the disk a restore wrote, with the partitions of the image.
type Disk struct {
	Path       string
	Partitions []diskimage.Partition
}

// PartitionDevice is the device of partition index on disk: a "p" goes
// between them when the disk's name ends in a digit.
func PartitionDevice(disk string, index int) string {
	if r := rune(disk[len(disk)-1]); unicode.IsDigit(r) {
		return fmt.Sprintf("%sp%d", disk, index)
	}
	return fmt.Sprintf("%s%d", disk, index)
}

func (d Disk) byRole(role string) (diskimage.Partition, bool) {
	for _, p := range d.Partitions {
		if p.Role == role {
			return p, true
		}
	}
	return diskimage.Partition{}, false
}

// Options are the choices of the restore that boot repair carries out.
type Options struct {
	// NoTPM prepares Windows to start and update on a computer without
	// TPM 2.0 or Secure Boot.
	NoTPM bool
	// MovedRecovery says the recovery partition lies elsewhere than in the
	// image, so Windows has to find its recovery environment again.
	MovedRecovery bool
}

// What the person is told after a repair.
const (
	// NoticeBitLocker: the image held a BitLocker volume, which came back
	// unencrypted and can be encrypted again.
	NoticeBitLocker = "bitlocker"
	// NoticeHello: Windows Hello PIN and keys bound to the TPM need setting up
	// again.
	NoticeHello = "hello"
	// NoticeNoEntry: the firmware keeps no boot entries to write to, as when
	// the stick started without UEFI.
	NoticeNoEntry = "no-entry"
)

// Result is what a repair did.
type Result struct {
	System  string   `json:"system"`
	Notices []string `json:"notices"`
}

var (
	ErrNoWindows = errors.New("the disk holds no Windows partition next to an EFI system partition")
	ErrNoRoot    = errors.New("no partition of the disk holds a Linux root file system")
)

// Windows repairs the start of a restored Windows disk. GPT keeps the
// partition GUIDs, so the boot configuration in the ESP stays valid and only
// the firmware may lack an entry. mnt is an empty folder to mount the Windows
// partition at.
func Windows(ctx context.Context, r Runner, disk Disk, mnt string, opt Options) (Result, error) {
	esp, ok := disk.byRole(diskimage.RoleESP)
	sys, okSys := disk.byRole(diskimage.RoleSystem)
	if !ok || !okSys {
		return Result{}, ErrNoWindows
	}
	res := Result{System: "windows", Notices: []string{}}
	for _, p := range disk.Partitions {
		if p.BitLocker {
			res.Notices = append(res.Notices, NoticeBitLocker)
			break
		}
	}
	if opt.NoTPM {
		res.Notices = append(res.Notices, NoticeHello)
	}
	entries, err := r.Run(ctx, "efibootmgr", "-v")
	switch {
	case err != nil:
		res.Notices = append(res.Notices, NoticeNoEntry)
	case !hasWindowsEntry(entries, esp.GUID):
		if _, err := r.Run(ctx, "efibootmgr", "--create", "--disk", disk.Path, "--part", fmt.Sprint(esp.Index),
			"--label", "Windows Boot Manager", "--loader", `\EFI\Microsoft\Boot\bootmgfw.efi`); err != nil {
			return res, fmt.Errorf("add the boot entry: %w", err)
		}
	}
	if !opt.NoTPM && !opt.MovedRecovery {
		return res, nil
	}
	return res, editHives(ctx, r, PartitionDevice(disk.Path, sys.Index), mnt, opt)
}

// hasWindowsEntry says whether the firmware's entries list Windows Boot
// Manager on the ESP with partition GUID guid.
func hasWindowsEntry(entries, guid string) bool {
	for line := range strings.Lines(strings.ToLower(entries)) {
		if guid != "" && strings.Contains(line, strings.ToLower(guid)) && strings.Contains(line, "bootmgfw.efi") {
			return true
		}
	}
	return false
}

func editHives(ctx context.Context, r Runner, dev, mnt string, opt Options) error {
	if _, err := r.Run(ctx, "mount", "-t", "ntfs3", dev, mnt); err != nil {
		// A Windows that hibernated or started fast leaves the volume marked
		// in use, which the kernel driver refuses to write.
		if _, err := r.Run(ctx, "ntfs-3g", "-o", "remove_hiberfile", dev, mnt); err != nil {
			return fmt.Errorf("mount the Windows partition: %w", err)
		}
	}
	err := writeHives(ctx, r, filepath.Join(mnt, "Windows", "System32", "config"), opt)
	if _, uerr := r.Run(ctx, "umount", mnt); uerr != nil && err == nil {
		err = fmt.Errorf("let go of the Windows partition: %w", uerr)
	}
	return err
}

func writeHives(ctx context.Context, r Runner, config string, opt Options) error {
	if opt.NoTPM {
		system := filepath.Join(config, "SYSTEM")
		out, err := r.Run(ctx, "hivexget", system, `\Select`, "Current")
		if err != nil {
			return fmt.Errorf("read the current control set: %w", err)
		}
		set, err := strconv.Atoi(strings.TrimSpace(out))
		if err != nil || set < 1 || set > 999 {
			return fmt.Errorf("the SYSTEM hive names control set %q", strings.TrimSpace(out))
		}
		reg := `[HKEY_LOCAL_MACHINE\SYSTEM\Setup\MoSetup]
"AllowUpgradesWithUnsupportedTPMOrCPU"=dword:00000001

[HKEY_LOCAL_MACHINE\SYSTEM\Setup\LabConfig]
"BypassTPMCheck"=dword:00000001
"BypassSecureBootCheck"=dword:00000001
"BypassCPUCheck"=dword:00000001

[HKEY_LOCAL_MACHINE\SYSTEM\ControlSet` + fmt.Sprintf("%03d", set) + `\Control\BitLocker]
"PreventDeviceEncryption"=dword:00000001
`
		if err := merge(ctx, r, system, `HKEY_LOCAL_MACHINE\SYSTEM`, reg); err != nil {
			return err
		}
	}
	if opt.MovedRecovery {
		// reagentc finds the recovery partition anew when it is turned off
		// and on again, which runs as the first administrator signs in.
		reg := `[HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Windows\CurrentVersion\RunOnce]
"BombVaultRecovery"="cmd.exe /c reagentc /disable & reagentc /enable"
`
		if err := merge(ctx, r, filepath.Join(config, "SOFTWARE"), `HKEY_LOCAL_MACHINE\SOFTWARE`, reg); err != nil {
			return err
		}
	}
	return nil
}

// merge writes the values of reg into the offline hive at hive.
func merge(ctx context.Context, r Runner, hive, prefix, reg string) error {
	f, err := os.CreateTemp("", "bombvault-*.reg")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) //nolint:errcheck // a temporary file
	body := "Windows Registry Editor Version 5.00\n\n" + reg
	if _, err := f.WriteString(body); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if _, err := r.Run(ctx, "hivexregedit", "--merge", "--prefix", prefix, hive, f.Name()); err != nil {
		return fmt.Errorf("write %s: %w", filepath.Base(hive), err)
	}
	return nil
}
