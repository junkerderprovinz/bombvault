package api

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// fsckRecPattern matches the recovery dumps (FSCK0000.REC) that dosfsck writes
// to the filesystem root when it finds orphaned clusters.
var fsckRecPattern = regexp.MustCompile(`^FSCK\d+\.REC$`)

// flashZipJunkEntry reports whether a zip entry does not belong in a flash
// export. That covers litter from other tools (a stray .git checkout, the
// System Volume Information folder and empty .bmp files Windows leaves on the
// FAT32 stick, fsck recovery dumps) and Unraid's previous/ folder. Only empty
// .bmp files go, because a syslinux background image is a .bmp too. previous/
// holds the prior OS version for rollback; Unraid recreates it on the next
// upgrade, and it can take up a third of the export.
func flashZipJunkEntry(name string, uncompressedSize uint64) bool {
	name = strings.TrimPrefix(name, "/")
	base := path.Base(strings.TrimSuffix(name, "/"))
	switch {
	case name == ".git" || strings.HasPrefix(name, ".git/"):
		return true
	case name == ".gitattributes":
		return true
	case name == "System Volume Information" || strings.HasPrefix(name, "System Volume Information/"):
		return true
	case fsckRecPattern.MatchString(base):
		return true
	case uncompressedSize == 0 && strings.EqualFold(path.Ext(base), ".bmp"):
		return true
	case name == "previous" || strings.HasPrefix(name, "previous/"):
		return true
	}
	return false
}

// filterFlashZip copies the zip from restic's `dump -a zip` into dst without
// its junk entries. The entries go across as restic compressed them.
func filterFlashZip(src io.ReaderAt, size int64, dst io.Writer) error {
	zr, err := zip.NewReader(src, size)
	if err != nil {
		return fmt.Errorf("open dumped zip: %w", err)
	}
	zw := zip.NewWriter(dst)
	for _, f := range zr.File {
		if flashZipJunkEntry(f.Name, f.UncompressedSize64) {
			continue
		}
		if err := zw.Copy(f); err != nil {
			return fmt.Errorf("copy %s: %w", f.Name, err)
		}
	}
	return zw.Close()
}

// dumpFlashZip runs engine.DumpZip and passes its output through
// filterFlashZip on the way to dst. Reading a zip needs random access,
// which the HTTP response or an age pipe cannot give, so the dump is staged
// in a scratch file under DataDir that is removed afterwards. Each call gets
// a scratch file of its own, since two downloads and the export after a
// flash backup can all run at once.
func (s *Service) dumpFlashZip(ctx context.Context, repo, snapshotID, subfolder string, dst io.Writer, mode restic.Mode) error {
	if err := os.MkdirAll(s.cfg.DataDir, 0o700); err != nil { //nolint:gosec // G301: app-private data dir, not shared
		return fmt.Errorf("flash zip: create data dir: %w", err)
	}
	f, err := os.CreateTemp(s.cfg.DataDir, ".flash-download-*.zip")
	if err != nil {
		return fmt.Errorf("flash zip: create scratch file: %w", err)
	}
	defer func() {
		_ = f.Close()
		_ = os.Remove(f.Name()) //nolint:gosec // G104: best-effort scratch cleanup, never the deliverable
	}()

	if err := s.engine.DumpZip(ctx, repo, snapshotID, subfolder, f, mode); err != nil {
		return err
	}
	fi, err := f.Stat()
	if err != nil {
		return fmt.Errorf("flash zip: stat scratch file: %w", err)
	}
	if err := filterFlashZip(f, fi.Size(), dst); err != nil {
		return fmt.Errorf("flash zip: filter: %w", err)
	}
	return nil
}

// SweepFlashZipScratch removes the scratch files of flash zips that were
// being built when BombVault stopped. Each has a name of its own, so no later
// run overwrites one.
func (s *Service) SweepFlashZipScratch() {
	left, _ := filepath.Glob(filepath.Join(s.cfg.DataDir, ".flash-download*.zip"))
	for _, f := range left {
		if err := os.Remove(f); err != nil {
			log.Printf("api: flash zip scratch: %v", err)
		}
	}
}
