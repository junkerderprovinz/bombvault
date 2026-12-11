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
// mounted, and unlock mounts it there again. A partition that stays busy is
// refused and left mounted.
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
	targets := mountsOf(info, unix.Major(st.Rdev), unix.Minor(st.Rdev))
	if len(targets) == 0 {
		return func() error { return nil }, nil
	}
	mount := func(done []string) error {
		var errs []error
		for _, t := range slices.Backward(done) {
			errs = append(errs, RunCommand(context.WithoutCancel(ctx), nil, "mount", dev, t))
		}
		return errors.Join(errs...)
	}
	// Deeper mounts go first, so a bind mount below another comes off
	// before the one it lies in.
	slices.SortStableFunc(targets, func(a, b string) int { return len(b) - len(a) })
	var done []string
	for _, t := range targets {
		if err := RunCommand(ctx, nil, "umount", t); err != nil {
			return nil, errors.Join(fmt.Errorf("%s is in use at %s. Close what holds it, then try again: %w", dev, t, err), mount(done))
		}
		done = append(done, t)
	}
	// An exclusive open fails while anything else, such as LVM or LUKS,
	// still holds the partition.
	f, err := os.OpenFile(dev, os.O_RDONLY|unix.O_EXCL|unix.O_CLOEXEC, 0) //nolint:gosec // G304: a partition of the target disk
	if err != nil {
		return nil, errors.Join(fmt.Errorf("%s is still in use. Close what holds it, then try again: %w", dev, err), mount(done))
	}
	_ = f.Close()
	return func() error { return mount(done) }, nil
}

// mountsOf lists where the device major:minor is mounted, as mountinfo
// lines tell it.
func mountsOf(info []byte, major, minor uint32) []string {
	want := fmt.Sprintf("%d:%d", major, minor)
	var out []string
	for line := range bytes.Lines(info) {
		f := strings.Fields(string(line))
		if len(f) > 4 && f[2] == want {
			out = append(out, unescapeMount(f[4]))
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
