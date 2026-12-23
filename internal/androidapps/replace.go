package androidapps

import (
	"errors"
	"os"
)

// replaceFile gives the file at path a new body and keeps its owner, mode and
// security label. A kill leaves either the old file or the new one there.
func replaceFile(path string, body []byte) error {
	old, err := os.Stat(path)
	if err != nil {
		return err
	}
	// Android reads and clears names such as .new and .bak itself.
	next := path + ".bombvault"
	f, err := os.OpenFile(next, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600) //nolint:gosec // G304: beside the file the engine replaces
	if err != nil {
		return err
	}
	defer os.Remove(next) //nolint:errcheck // gone after the rename
	_, err = f.Write(body)
	if err = errors.Join(err, f.Chmod(old.Mode().Perm()), copyOwner(f, path, old), f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(next, path)
}
