//go:build !windows

package desktop

import (
	"io/fs"
	"os"
	"syscall"
)

// makeToolDir creates dir for the user BombVault runs as alone, or checks
// that a dir already there is that user's and nobody else may write to it.
func makeToolDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() || !ownFile(dir, fi) || fi.Mode().Perm()&0o022 != 0 {
		return errToolDirShared
	}
	return nil
}

// ownFile reports whether the user BombVault runs as owns fi.
func ownFile(_ string, fi fs.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && int64(st.Uid) == int64(os.Getuid())
}
