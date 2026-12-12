package diskimage

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"github.com/junkerderprovinz/bombvault/internal/nowindow"
)

// GrowNTFSVolume makes the NTFS volume on partition number part of disk
// number disk fill its partition. Windows sees a restored partition table
// only after a rescan, and the disk may come up offline or read-only.
func GrowNTFSVolume(ctx context.Context, disk, part int) error {
	if err := diskpart(ctx, "rescan", fmt.Sprintf("select disk %d", disk), "online disk noerr", "attributes disk clear readonly noerr"); err != nil {
		return err
	}
	// The volume of a disk that just came online arrives a moment later, and
	// until then diskpart has no volume to extend.
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for {
		err := diskpart(ctx, fmt.Sprintf("select disk %d", disk), fmt.Sprintf("select partition %d", part), "extend filesystem")
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(time.Second):
		}
	}
}

func diskpart(ctx context.Context, lines ...string) error {
	dir, err := os.MkdirTemp("", "bombvault-grow-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // a folder of our own
	file := filepath.Join(dir, "grow.txt")
	if err := os.WriteFile(file, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil { //nolint:gosec // G703: a file in a folder of our own
		return err
	}
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, filepath.Join(sys, "diskpart.exe"), "/s", file) //nolint:gosec // G204: diskpart with a script of our own
	nowindow.Hide(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		last := strings.Split(strings.TrimSpace(string(out)), "\n")
		return fmt.Errorf("diskpart: %s: %w", strings.TrimSpace(last[len(last)-1]), err)
	}
	return nil
}
