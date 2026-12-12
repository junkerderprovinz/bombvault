//go:build !windows

package api

import (
	"io/fs"
	"os"
	"path/filepath"
)

// loosenSandbox makes every folder below dir writable again, since a restore
// brings a read-only folder's mode along and its files could not go.
func loosenSandbox(dir string) error {
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		return os.Chmod(p, 0o700) //nolint:gosec // G302: the sandbox is about to be removed
	})
}
