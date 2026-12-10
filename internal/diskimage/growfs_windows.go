package diskimage

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// GrowNTFSVolume makes the NTFS volume on partition number part of disk
// number disk fill its partition. Windows sees a restored partition table
// only after a rescan, and the disk may come up offline or read-only.
func GrowNTFSVolume(ctx context.Context, disk, part int) error {
	script := fmt.Sprintf("rescan\nselect disk %d\nonline disk noerr\nattributes disk clear readonly noerr\nselect partition %d\nextend filesystem\n", disk, part)
	dir, err := os.MkdirTemp("", "bombvault-grow-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // a folder of our own
	file := filepath.Join(dir, "grow.txt")
	if err := os.WriteFile(file, []byte(script), 0o600); err != nil {
		return err
	}
	out, err := exec.CommandContext(ctx, "diskpart", "/s", file).CombinedOutput() //nolint:gosec // G204: diskpart with a script of our own
	if err != nil {
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		return fmt.Errorf("diskpart: %s: %w", strings.TrimSpace(lines[len(lines)-1]), err)
	}
	return nil
}
