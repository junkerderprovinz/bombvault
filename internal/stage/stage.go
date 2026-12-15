// Package stage copies programs out of the running app into a folder a
// program running as root can read.
//
// An AppImage lives in a FUSE mount that only its own user can enter, root
// included, and in a temporary folder that is often mounted noexec. A root
// setup therefore takes its files from a private folder under the user's
// runtime or cache folder instead.
package stage

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Dir makes a private folder for one setup and returns it with the function
// that removes it.
func Dir() (string, func(), error) {
	return dirIn(os.Getenv("XDG_RUNTIME_DIR"), os.UserCacheDir)
}

func dirIn(runtime string, cache func() (string, error)) (string, func(), error) {
	base := runtime
	if !filepath.IsAbs(base) {
		c, err := cache()
		if err != nil {
			return "", nil, fmt.Errorf("no runtime or cache folder to stage the programs in: %w", err)
		}
		base = filepath.Join(c, "bombvault")
		if err := os.MkdirAll(base, 0o700); err != nil {
			return "", nil, err
		}
	}
	dir, err := os.MkdirTemp(base, "stage-")
	if err != nil {
		return "", nil, err
	}
	return dir, func() { _ = os.RemoveAll(dir) }, nil //nolint:gosec // G703: dir was just made by MkdirTemp
}

// Program copies src into dir and returns the copy with the SHA-256 of its
// bytes, which the root side checks before it uses the file.
func Program(dir, src string) (path, sum string, err error) {
	if src == "" {
		return "", "", errors.New("no program to stage")
	}
	in, err := os.Open(src) //nolint:gosec // G304: the app's own program
	if err != nil {
		return "", "", err
	}
	defer in.Close() //nolint:errcheck // read only
	path = filepath.Join(dir, filepath.Base(src))
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o700) //nolint:gosec // G302: a program
	if err != nil {
		return "", "", err
	}
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(out, h), in); err != nil {
		_ = out.Close()
		return "", "", err
	}
	if err := out.Close(); err != nil {
		return "", "", err
	}
	return path, hex.EncodeToString(h.Sum(nil)), nil
}
