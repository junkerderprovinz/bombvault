package rescuemedia

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Device is a whole stick opened for writing and reading back.
type Device interface {
	io.ReaderAt
	io.WriterAt
	Sync() error
}

// block is what a write to a raw disk is padded to: a whole number of
// sectors on any stick.
const block = 4096

// ErrVerify is a stick that does not read back what was written onto it.
var ErrVerify = errors.New("the stick does not read back what was written onto it, so it may be failing")

// Copy writes iso onto dev from its first byte, with settings in place of
// the settings sector unless they are nil, and reads it back, telling report
// the phase and the share done.
func Copy(ctx context.Context, iso string, dev Device, settings []byte, report func(phase string, done float64)) error {
	f, err := os.Open(iso) //nolint:gosec // G304: the app's own ISO
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck // opened for reading
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	size := fi.Size()
	buf := make([]byte, 4<<20)
	for off := int64(0); off < size; {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := io.ReadFull(f, buf)
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
			return err
		}
		patchSettings(buf[:n], settings)
		padded := (n + block - 1) / block * block
		clear(buf[n:padded])
		if _, err := dev.WriteAt(buf[:padded], off); err != nil {
			return err
		}
		off += int64(n)
		report("write", float64(off)/float64(size))
	}
	if err := dev.Sync(); err != nil {
		return err
	}
	back := make([]byte, len(buf))
	for off := int64(0); off < size; {
		n, err := f.ReadAt(buf, off)
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		patchSettings(buf[:n], settings)
		padded := (n + block - 1) / block * block
		if _, err := dev.ReadAt(back[:padded], off); err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		if !bytes.Equal(buf[:n], back[:n]) {
			return ErrVerify
		}
		off += int64(n)
		report("verify", float64(off)/float64(size))
	}
	return nil
}

// appPrefix starts the application identifier of a rescue ISO, which names
// its version after it.
const appPrefix = "BOMBVAULT RESCUE "

// VersionOn reads the rescue version from the ISO 9660 volume at the start
// of r, "" when r holds none.
func VersionOn(r io.ReaderAt) string {
	pvd := make([]byte, 2048)
	if _, err := r.ReadAt(pvd, 16*2048); err != nil {
		return ""
	}
	if pvd[0] != 1 || string(pvd[1:6]) != "CD001" {
		return ""
	}
	app := strings.TrimSpace(string(pvd[574:702]))
	if len(app) <= len(appPrefix) || !strings.EqualFold(app[:len(appPrefix)], appPrefix) {
		return ""
	}
	return app[len(appPrefix):]
}

// WriteThrough puts iso with settings onto s through write, which copies a
// whole image onto a disk, such as the Linux disk helper. The settings go
// into a copy of iso beside it, which is removed again.
func WriteThrough(ctx context.Context, iso string, s Stick, settings Settings, report func(string, float64), write func(ctx context.Context, iso, dev string, report func(string, float64)) error) error {
	f, err := os.CreateTemp(filepath.Dir(iso), "stick-*.iso")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) //nolint:errcheck // a leftover copy only takes room
	err = Copy(ctx, iso, f, settings.Block(), func(string, float64) {})
	if cErr := f.Close(); err == nil {
		err = cErr
	}
	if err != nil {
		return err
	}
	return write(ctx, f.Name(), s.Where, report)
}
