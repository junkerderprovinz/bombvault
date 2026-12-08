// Package keystore keeps the instance key on disk: sealed with DPAPI for the
// machine on Windows, and elsewhere in a file only its owner can read.
package keystore

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// errEmpty is a key file cut short, or a key no one should store.
var errEmpty = errors.New("empty key")

// Load reads the key Save stored at path. A missing file gives an error that
// wraps fs.ErrNotExist.
func Load(path string) ([]byte, error) {
	data, err := os.ReadFile(path) //nolint:gosec // G304: the key file the program names
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("keystore: open %s: %w", path, errEmpty)
	}
	key, err := unseal(data)
	if err != nil {
		return nil, fmt.Errorf("keystore: open %s: %w", path, err)
	}
	return key, nil
}

// Save stores key at path, replacing the file in one step so a crash leaves
// either the old key or the new one.
func Save(path string, key []byte) error {
	if len(key) == 0 {
		return fmt.Errorf("keystore: save %s: %w", path, errEmpty)
	}
	data, err := seal(key)
	if err != nil {
		return fmt.Errorf("keystore: seal: %w", err)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// CreateTemp makes the file 0600, and on Windows it takes the ACL of the
	// data folder, which the installer limits to SYSTEM and Administrators.
	f, err := os.CreateTemp(dir, ".key-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) //nolint:errcheck // gone after the rename
	if _, err := f.Write(data); err != nil {
		f.Close() //nolint:errcheck,gosec // the write error is the one to report
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close() //nolint:errcheck,gosec // the sync error is the one to report
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
