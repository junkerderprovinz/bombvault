package desktop

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

// UnpackTools puts the restic and rclone programs packed into the app, and on
// Linux the disk image helper, in dir, where they can run, and returns where
// they lie. BombVault runs whatever lies there, so dir has to be a folder only
// its user can change, and each program is read back against the packed one
// on every start.
func UnpackTools(packed fs.FS, dir string) (Tools, error) {
	if err := privateDir(dir); err != nil {
		if errors.Is(err, errFolderShared) {
			return Tools{}, fmt.Errorf("%s: %w, so BombVault won't run restic or rclone from it. Delete the folder and start BombVault again", dir, err)
		}
		return Tools{}, err
	}
	var t Tools
	for _, name := range []string{"restic", "rclone"} {
		exe := name
		if runtime.GOOS == "windows" {
			exe += ".exe"
		}
		dst := filepath.Join(dir, exe)
		if err := unpack(packed, exe+".gz", dst); err != nil {
			return Tools{}, fmt.Errorf("%s: %w", name, err)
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
		if _, err := fs.Stat(packed, "bombvault-imager.gz"); err == nil {
			dst := filepath.Join(dir, "bombvault-imager")
			if err := unpack(packed, "bombvault-imager.gz", dst); err != nil {
				return Tools{}, fmt.Errorf("bombvault-imager: %w", err)
			}
			t.Imager = dst
		}
	}
	return t, nil
}

// unpack writes the program packed gzipped as src to dst, unless a file of
// this user with the very same bytes lies there already.
func unpack(packed fs.FS, src, dst string) error {
	raw, err := fs.ReadFile(packed, src)
	if err != nil {
		return err
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	want, err := sum(zr)
	if err != nil {
		return err
	}
	if same, err := holds(dst, want); err != nil || same {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".unpack-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // gone after the rename
	if err := zr.Reset(bytes.NewReader(raw)); err != nil {
		_ = tmp.Close()
		return err
	}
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
	return os.Rename(tmp.Name(), dst)
}

func sum(r io.Reader) ([sha256.Size]byte, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil { //nolint:gosec // G110: the archive is the app's own
		return [sha256.Size]byte{}, err
	}
	return [sha256.Size]byte(h.Sum(nil)), nil
}

// holds reports whether dst is a file of this user that holds bytes with the
// hash want. Anything else in its place, a link included, is taken away.
func holds(dst string, want [sha256.Size]byte) (bool, error) {
	fi, err := os.Lstat(dst)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !fi.Mode().IsRegular() {
		return false, os.Remove(dst)
	}
	if !ownedHere(dst, fi) {
		return false, nil
	}
	f, err := os.Open(dst) //nolint:gosec // G304: a program in the app's own folder
	if err != nil {
		return false, err
	}
	defer f.Close() //nolint:errcheck // read only
	got, err := sum(f)
	return got == want, err
}
