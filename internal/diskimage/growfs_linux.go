package diskimage

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// runTool runs a file system tool with stdin and returns what it printed.
var runTool = func(ctx context.Context, stdin, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: file system tools by fixed names
	cmd.Stdin = strings.NewReader(stdin)
	return cmd.CombinedOutput()
}

// GrowDeviceFileSystem makes the file system on the block device dev fill
// it. fs is the type as blkid names it, read from the device when empty.
// Types without a tool known to grow them safely return ErrGrowUnsafe.
func GrowDeviceFileSystem(ctx context.Context, dev, fs string) error {
	if fs == "" {
		out, err := runTool(ctx, "", "blkid", "-o", "value", "-s", "TYPE", dev)
		if err != nil {
			return fmt.Errorf("%w: the file system on %s is unknown", ErrGrowUnsafe, dev)
		}
		fs = strings.TrimSpace(string(out))
	}
	switch fs {
	case "ext2", "ext3", "ext4":
		// resize2fs refuses a file system that was not checked since it was
		// last mounted. Exit status 1 means e2fsck fixed something, which
		// leaves it clean.
		if out, err := runTool(ctx, "", "e2fsck", "-f", "-p", dev); err != nil && exitCode(err) != 1 {
			return toolError("e2fsck", out, err)
		}
		return run(ctx, "", "resize2fs", dev)
	case "xfs":
		return mounted(ctx, dev, fs, func(dir string) error { return run(ctx, "", "xfs_growfs", dir) })
	case "btrfs":
		return mounted(ctx, dev, fs, func(dir string) error { return run(ctx, "", "btrfs", "filesystem", "resize", "max", dir) })
	case "ntfs":
		// ntfsresize grows to the end of the partition when given no size,
		// and asks before it writes.
		return run(ctx, "y\n", "ntfsresize", "--force", "--no-progress-bar", dev)
	}
	return fmt.Errorf("%w: BombVault doesn't grow %s file systems", ErrGrowUnsafe, cmp.Or(fs, "unknown"))
}

// mounted mounts dev on a folder of its own for the length of fn, for the
// file systems that only grow while mounted.
func mounted(ctx context.Context, dev, fs string, fn func(dir string) error) error {
	dir, err := os.MkdirTemp("", "bombvault-grow-")
	if err != nil {
		return err
	}
	defer os.Remove(dir) //nolint:errcheck // an empty folder of our own
	if err := run(ctx, "", "mount", "-t", fs, dev, dir); err != nil {
		return err
	}
	ferr := fn(dir)
	if err := run(context.WithoutCancel(ctx), "", "umount", dir); err != nil {
		return errors.Join(ferr, err)
	}
	return ferr
}

func run(ctx context.Context, stdin, name string, args ...string) error {
	if out, err := runTool(ctx, stdin, name, args...); err != nil {
		return toolError(name, out, err)
	}
	return nil
}

func toolError(name string, out []byte, err error) error {
	if msg := strings.TrimSpace(string(out)); msg != "" {
		lines := strings.Split(msg, "\n")
		return fmt.Errorf("%s: %s: %w", name, lines[len(lines)-1], err)
	}
	return fmt.Errorf("%s: %w", name, err)
}

func exitCode(err error) int {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	return -1
}
