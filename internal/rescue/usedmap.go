package rescue

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// partclone names the partclone program that maps the used blocks of each
// file system, by the name lsblk gives the file system.
var partclone = map[string]string{
	"ext2": "partclone.extfs", "ext3": "partclone.extfs", "ext4": "partclone.extfs",
	"xfs": "partclone.xfs", "btrfs": "partclone.btrfs", "ntfs": "partclone.ntfs",
	"vfat": "partclone.fat", "exfat": "partclone.exfat",
}

// usedOf lists the ranges of the partition at off on its disk that hold data.
// partclone writes them as a ddrescue domain file of the partition device
// dev. A partition whose file system partclone does not know counts whole.
func usedOf(ctx context.Context, run Runner, work, dev, fs string, off, size int64) ([]diskimage.Range, error) {
	tool, ok := partclone[fs]
	if !ok {
		return []diskimage.Range{{Off: off, Len: size}}, nil
	}
	if err := os.MkdirAll(work, 0o700); err != nil {
		return nil, err
	}
	out := filepath.Join(work, filepath.Base(dev)+".domain")
	if _, err := run.Run(ctx, tool, "-D", "-s", dev, "-O", out); err != nil {
		return nil, fmt.Errorf("%s could not map %s: %w", tool, filepath.Base(dev), err)
	}
	b, err := os.ReadFile(out) //nolint:gosec // G304: the file partclone just wrote
	if err != nil {
		return nil, err
	}
	return parseDomain(string(b), off)
}

// parseDomain reads the finished blocks of a ddrescue domain file as disk
// ranges. The file counts from the start of the partition, which lies at base.
func parseDomain(text string, base int64) ([]diskimage.Range, error) {
	var out []diskimage.Range
	for line := range strings.Lines(text) {
		f := strings.Fields(line)
		// The status line holds a position, a status and maybe a pass.
		if len(f) < 3 || strings.HasPrefix(f[0], "#") || len(f[1]) == 1 {
			continue
		}
		pos, err := strconv.ParseInt(f[0], 0, 64)
		if err != nil {
			return nil, fmt.Errorf("domain file: %w", err)
		}
		size, err := strconv.ParseInt(f[1], 0, 64)
		if err != nil {
			return nil, fmt.Errorf("domain file: %w", err)
		}
		if f[2] == "+" {
			out = append(out, diskimage.Range{Off: base + pos, Len: size})
		}
	}
	return out, nil
}
