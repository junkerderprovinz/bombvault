package linuxdisk

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// LockPartition takes partition p of the whole disk disk from the running
// system for a restore into it: it unmounts the partition wherever it is
// mounted, and unlock mounts it there again with the same mount flags. A
// partition that stays busy, or that is mounted only in part, is refused and
// left mounted.
func LockPartition(ctx context.Context, disk string, p diskimage.Partition) (unlock func() error, err error) {
	dev := PartPath(disk, p.Index)
	var st unix.Stat_t
	if err := unix.Stat(dev, &st); err != nil {
		return nil, err
	}
	info, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	points := mountsOf(info, unix.Major(st.Rdev), unix.Minor(st.Rdev))
	if len(points) == 0 {
		return func() error { return nil }, nil
	}
	// Mounted again after the restore, such a mount would show the whole
	// new file system where only a part of the old one was.
	for _, m := range points {
		if m.root != "/" {
			return nil, fmt.Errorf("%s shows only %s of %s, which BombVault can't mount the same way after the restore. Please unmount it there and try again", m.target, m.root, dev)
		}
	}
	// Deeper mounts go first, so a bind mount below another comes off
	// before the one it lies in.
	slices.SortStableFunc(points, func(a, b mountPoint) int { return len(b.target) - len(a.target) })
	var done []mountPoint
	for _, m := range points {
		if err := RunCommand(ctx, nil, "umount", m.target); err != nil {
			return nil, errors.Join(fmt.Errorf("%s is in use at %s. Close what holds it, then try again: %w", dev, m.target, err), remount(ctx, dev, m.target, done))
		}
		done = append(done, m)
	}
	// An exclusive open fails while anything else, such as LVM or LUKS,
	// still holds the partition.
	f, err := os.OpenFile(dev, os.O_RDONLY|unix.O_EXCL|unix.O_CLOEXEC, 0) //nolint:gosec // G304: a partition of the target disk
	if err != nil {
		return nil, errors.Join(fmt.Errorf("%s is still in use. Close what holds it, then try again: %w", dev, err), remount(ctx, dev, "", done))
	}
	_ = f.Close()
	return func() error { return remount(ctx, dev, "", done) }, nil
}

// mountPoint is one place a device is mounted: the directory, the path
// within the file system it shows, and its per-mount flags.
type mountPoint struct {
	target, root, opts string
}

// remount mounts dev again at the places in done, which came off deepest
// first. They bind from, where dev is still mounted, or else the first of
// them, so they share one file system as before, each with its own flags.
// The old type and options stay out, since the restore may have put another
// file system there.
func remount(ctx context.Context, dev, from string, done []mountPoint) error {
	ctx = context.WithoutCancel(ctx)
	ro := true
	for _, m := range done {
		ro = ro && slices.Contains(strings.Split(m.opts, ","), "ro")
	}
	var errs []error
	first := from
	for _, m := range slices.Backward(done) {
		var err error
		switch {
		case first != "":
			err = RunCommand(ctx, nil, "mount", "--bind", first, m.target)
		case ro:
			err = RunCommand(ctx, nil, "mount", "-o", "ro", dev, m.target)
		default:
			err = RunCommand(ctx, nil, "mount", dev, m.target)
		}
		if err == nil {
			if first == "" {
				first = m.target
			}
			err = RunCommand(ctx, nil, "mount", "-o", "remount,bind,"+m.opts, m.target)
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// mountsOf lists where the device major:minor is mounted, as mountinfo
// lines tell it.
func mountsOf(info []byte, major, minor uint32) []mountPoint {
	want := fmt.Sprintf("%d:%d", major, minor)
	var out []mountPoint
	for line := range bytes.Lines(info) {
		f := strings.Fields(string(line))
		if len(f) > 5 && f[2] == want {
			out = append(out, mountPoint{target: unescapeMount(f[4]), root: unescapeMount(f[3]), opts: f[5]})
		}
	}
	return out
}

// unescapeMount turns the octal escapes mountinfo writes for spaces, tabs,
// newlines and backslashes back into the characters.
func unescapeMount(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+4 <= len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
