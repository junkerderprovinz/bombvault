package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/desktop"
)

// unpackTools writes the restic and rclone programs packed into the app,
// and on Linux the disk image helper, under dir, where they can run, and
// returns where they lie. A program already there from the same build stays
// as it is.
func unpackTools(packed fs.FS, dir string) (desktop.Tools, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return desktop.Tools{}, err
	}
	var t desktop.Tools
	for _, name := range []string{"restic", "rclone"} {
		exe := name
		if runtime.GOOS == "windows" {
			exe += ".exe"
		}
		dst := filepath.Join(dir, exe)
		if err := unpack(packed, "build/tools/"+exe+".gz", dst); err != nil {
			return desktop.Tools{}, fmt.Errorf("%s: %w", name, err)
		}
		if name == "restic" {
			t.Restic = dst
		} else {
			t.Rclone = dst
		}
	}
	// The disk image helper is packed on Linux only, and a build without it
	// still runs everything else.
	if runtime.GOOS == "linux" {
		if _, err := fs.Stat(packed, "build/tools/bombvault-imager.gz"); err == nil {
			dst := filepath.Join(dir, "bombvault-imager")
			if err := unpack(packed, "build/tools/bombvault-imager.gz", dst); err != nil {
				return desktop.Tools{}, fmt.Errorf("bombvault-imager: %w", err)
			}
			t.Imager = dst
		}
	}
	return t, nil
}

// unpack gunzips src of packed to dst, unless the stamp beside dst says it
// holds this very src already.
func unpack(packed fs.FS, src, dst string) error {
	raw, err := fs.ReadFile(packed, src)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(raw)
	want := hex.EncodeToString(sum[:])
	stamp := dst + ".sha256"
	if got, err := os.ReadFile(stamp); err == nil && strings.TrimSpace(string(got)) == want { //nolint:gosec // G304: beside the app's own program
		if _, err := os.Stat(dst); err == nil {
			return nil
		}
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".unpack-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())                 //nolint:errcheck // gone after the rename
	if _, err := io.Copy(tmp, zr); err != nil { //nolint:gosec // G110: the archive is the app's own
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o700); err != nil { //nolint:gosec // G302: a program has to be executable
		return err
	}
	if err := os.Rename(tmp.Name(), dst); err != nil {
		return err
	}
	return os.WriteFile(stamp, []byte(want+"\n"), 0o600)
}
