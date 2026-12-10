package bootrepair

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// efivars is where the running kernel shows the firmware's variables, which
// a boot loader installed in the chroot writes its entry to.
var efivars = "/sys/firmware/efi/efivars"

// rootFS are the file systems a Linux root is looked for on. "" stands for
// a partition the image names no file system for, which mount works out.
var rootFS = []string{"ext4", "ext3", "ext2", "xfs", "btrfs", ""}

// mounts keeps what a repair mounted, to let go of it in reverse.
type mounts struct {
	r    Runner
	done []string
}

func (m *mounts) mount(ctx context.Context, at string, args ...string) error {
	if _, err := m.r.Run(ctx, "mount", append(args, at)...); err != nil {
		return err
	}
	m.done = append(m.done, at)
	return nil
}

func (m *mounts) release(ctx context.Context) error {
	var errs []error
	for _, at := range slices.Backward(m.done) {
		if _, err := m.r.Run(ctx, "umount", at); err != nil {
			errs = append(errs, err)
		}
	}
	m.done = nil
	return errors.Join(errs...)
}

// Linux reinstalls the boot loader of a restored Linux disk and builds its
// initramfs anew, from a chroot into its root at mnt.
func Linux(ctx context.Context, r Runner, disk Disk, mnt string) (res Result, err error) {
	m := &mounts{r: r}
	defer func() {
		if rerr := m.release(ctx); rerr != nil && err == nil {
			err = fmt.Errorf("let go of the restored disk: %w", rerr)
		}
	}()
	if err := mountRoot(ctx, m, disk, mnt); err != nil {
		return Result{}, err
	}
	espAt, err := mountBoot(ctx, m, disk, mnt)
	if err != nil {
		return Result{}, err
	}
	for _, at := range []string{"/dev", "/dev/pts", "/proc", "/sys", "/run"} {
		if err := m.mount(ctx, filepath.Join(mnt, at), "--bind", at); err != nil {
			return Result{}, err
		}
	}
	if _, err := os.Stat(efivars); err == nil && espAt != "" {
		if err := m.mount(ctx, filepath.Join(mnt, efivars), "--bind", efivars); err != nil {
			return Result{}, err
		}
	}
	chroot := func(args ...string) error {
		_, err := r.Run(ctx, "chroot", append([]string{mnt}, args...)...)
		return err
	}
	has := func(p string) bool {
		_, err := os.Stat(filepath.Join(mnt, filepath.FromSlash(p)))
		return err == nil
	}
	if err := installLoader(disk, espAt, osID(mnt), has, chroot); err != nil {
		return Result{}, fmt.Errorf("install the boot loader: %w", err)
	}
	switch {
	case has("usr/sbin/update-initramfs"):
		err = chroot("update-initramfs", "-u", "-k", "all")
	case has("usr/bin/dracut"), has("usr/sbin/dracut"):
		err = chroot("dracut", "--regenerate-all", "-f")
	case has("usr/bin/mkinitcpio"):
		err = chroot("mkinitcpio", "-P")
	}
	if err != nil {
		return Result{}, fmt.Errorf("build the initramfs: %w", err)
	}
	return Result{System: "linux", Notices: []string{}}, nil
}

// mountRoot mounts at mnt the first partition that holds an /etc/fstab.
func mountRoot(ctx context.Context, m *mounts, disk Disk, mnt string) error {
	for _, p := range disk.Partitions {
		if !slices.Contains(rootFS, p.FS) || p.Role != diskimage.RoleSystem && p.Role != diskimage.RoleData {
			continue
		}
		if err := m.mount(ctx, mnt, PartitionDevice(disk.Path, p.Index)); err != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(mnt, "etc", "fstab")); err == nil {
			return nil
		}
		if err := m.release(ctx); err != nil {
			return err
		}
	}
	return ErrNoRoot
}

// mountBoot mounts what the restored fstab has under /boot, /efi included,
// and returns where in the root the ESP lies, "" for a disk without one.
func mountBoot(ctx context.Context, m *mounts, disk Disk, mnt string) (string, error) {
	entries, err := fstabBoot(filepath.Join(mnt, "etc", "fstab"))
	if err != nil {
		return "", err
	}
	espAt := ""
	for _, e := range entries {
		dev, err := resolveSpec(ctx, m.r, e.spec)
		if err != nil {
			return "", fmt.Errorf("find %s for %s: %w", e.spec, e.at, err)
		}
		if err := m.mount(ctx, filepath.Join(mnt, filepath.FromSlash(e.at)), dev); err != nil {
			return "", err
		}
		if e.fs == "vfat" {
			espAt = e.at
		}
	}
	if esp, ok := disk.byRole(diskimage.RoleESP); ok && espAt == "" {
		espAt = "/boot/efi"
		if err := m.mount(ctx, filepath.Join(mnt, "boot", "efi"), PartitionDevice(disk.Path, esp.Index)); err != nil {
			return "", err
		}
	}
	return espAt, nil
}

type fstabEntry struct{ spec, at, fs string }

// fstabBoot lists the entries of the fstab at p mounted at /boot, /efi or
// below them, the shorter paths first.
func fstabBoot(p string) ([]fstabEntry, error) {
	f, err := os.Open(p) //nolint:gosec // G304: the restored system's fstab
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read only
	var out []fstabEntry
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 3 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		at := fields[1]
		if at == "/boot" || at == "/efi" || strings.HasPrefix(at, "/boot/") || strings.HasPrefix(at, "/efi/") {
			out = append(out, fstabEntry{spec: fields[0], at: at, fs: fields[2]})
		}
	}
	slices.SortStableFunc(out, func(a, b fstabEntry) int { return cmp.Compare(len(a.at), len(b.at)) })
	return out, sc.Err()
}

// resolveSpec turns the first field of an fstab line into a device.
func resolveSpec(ctx context.Context, r Runner, spec string) (string, error) {
	var out string
	var err error
	switch {
	case strings.HasPrefix(spec, "/dev/"):
		return spec, nil
	case strings.HasPrefix(spec, "UUID="):
		out, err = r.Run(ctx, "blkid", "-U", strings.TrimPrefix(spec, "UUID="))
	case strings.HasPrefix(spec, "LABEL="):
		out, err = r.Run(ctx, "blkid", "-L", strings.TrimPrefix(spec, "LABEL="))
	case strings.HasPrefix(spec, "PARTUUID="):
		out, err = r.Run(ctx, "blkid", "-o", "device", "-t", spec)
	default:
		return "", fmt.Errorf("unknown device %q", spec)
	}
	if err != nil {
		return "", err
	}
	dev, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	if dev == "" {
		return "", errors.New("no such device")
	}
	return dev, nil
}

// osID is the ID of the restored system's os-release, which names its
// folder in the ESP.
func osID(mnt string) string {
	for _, p := range []string{"etc/os-release", "usr/lib/os-release"} {
		b, err := os.ReadFile(filepath.Join(mnt, p)) //nolint:gosec // G304: the restored system's os-release
		if err != nil {
			continue
		}
		for line := range strings.Lines(string(b)) {
			if v, ok := strings.CutPrefix(strings.TrimSpace(line), "ID="); ok {
				return strings.Trim(v, `"'`)
			}
		}
	}
	return "linux"
}

func installLoader(disk Disk, espAt, id string, has func(string) bool, chroot func(...string) error) error {
	if espAt != "" && has("usr/bin/bootctl") && (has(espAt+"/loader") || has("boot/loader")) {
		return chroot("bootctl", "install")
	}
	grub := ""
	for _, name := range []string{"grub-install", "grub2-install"} {
		if has("usr/sbin/"+name) || has("usr/bin/"+name) {
			grub = name
			break
		}
	}
	if grub == "" {
		return errors.New("the restored system has neither GRUB nor systemd-boot")
	}
	var err error
	if espAt != "" {
		err = chroot(grub, "--target=x86_64-efi", "--efi-directory="+espAt, "--bootloader-id="+id)
	} else {
		err = chroot(grub, "--target=i386-pc", disk.Path)
	}
	if err != nil {
		return err
	}
	switch {
	case has("usr/sbin/update-grub"):
		return chroot("update-grub")
	case grub == "grub2-install":
		return chroot("grub2-mkconfig", "-o", "/boot/grub2/grub.cfg")
	default:
		return chroot("grub-mkconfig", "-o", "/boot/grub/grub.cfg")
	}
}
