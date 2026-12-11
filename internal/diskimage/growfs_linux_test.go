package diskimage

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestEachFileSystemGrowsWithItsOwnTool(t *testing.T) {
	var calls []string
	defer func(f func(context.Context, string, string, ...string) ([]byte, error)) { runTool = f }(runTool)
	runTool = func(_ context.Context, stdin, name string, args ...string) ([]byte, error) {
		call := name + " " + strings.Join(args, " ")
		if name == "mount" || name == "umount" || name == "xfs_growfs" || name == "btrfs" {
			call = name
		}
		if stdin != "" {
			call += " <" + strings.TrimSpace(stdin)
		}
		calls = append(calls, call)
		switch name {
		case "blkid":
			return []byte("xfs\n"), nil
		case "e2fsck":
			return nil, exec.Command("sh", "-c", "exit 1").Run()
		}
		return nil, nil
	}
	for fs, want := range map[string][]string{
		"ext4": {"e2fsck -f -p /dev/x1", "resize2fs /dev/x1"},
		"ntfs": {"ntfsresize --force --no-progress-bar /dev/x1 <y"},
		"":     {"blkid -o value -s TYPE /dev/x1", "mount", "xfs_growfs", "umount"},
	} {
		calls = nil
		if err := GrowDeviceFileSystem(context.Background(), "/dev/x1", fs); err != nil {
			t.Fatalf("%q: %v", fs, err)
		}
		if !slices.Equal(calls, want) {
			t.Errorf("%q ran %q, want %q", fs, calls, want)
		}
	}
	for _, fs := range []string{"vfat", "crypto_LUKS", "swap"} {
		calls = nil
		if err := GrowDeviceFileSystem(context.Background(), "/dev/x1", fs); !errors.Is(err, ErrGrowUnsafe) || len(calls) != 0 {
			t.Errorf("%s: %v after %q, want it left alone", fs, err, calls)
		}
	}
}
