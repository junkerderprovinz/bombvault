//go:build !windows

package desktop

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// privateDir creates dir for the user BombVault runs as alone. A dir of that
// user others may enter loses their access, unless something in it belongs
// to someone else.
func privateDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() || !ownedHere(dir, fi) {
		return errFolderShared
	}
	if fi.Mode().Perm()&0o077 == 0 {
		return nil
	}
	if err := os.Chmod(dir, 0o700); err != nil { //nolint:gosec // G302: a folder needs x to be entered
		return err
	}
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		if !ownedHere(p, fi) {
			return errFolderShared
		}
		return nil
	})
}

// ownFile reports whether the user BombVault runs as owns fi.
func ownFile(_ string, fi fs.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && int64(st.Uid) == int64(os.Getuid())
}
