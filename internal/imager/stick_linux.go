package imager

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
)

// stickBlock is how much a stick write moves at a time.
const stickBlock = 4 << 20

// stickTarget returns the device of disk name once it may take a stick
// image of size bytes: a removable whole disk, a loop device only in the
// lab, with nothing on it mounted or used as swap.
func stickTarget(st linuxdisk.Stack, name string, size int64, loops bool) (string, error) {
	d, ok := st.Device(name)
	if !ok || d.Kind != linuxdisk.KindDisk || d.Path == "" {
		return "", &Error{Code: CodeInvalid, Msg: fmt.Sprintf("%s is no disk of this computer", name)}
	}
	loop := strings.HasPrefix(name, "loop")
	if loop && !loops || !loop && !d.Removable && d.Tran != "usb" {
		return "", &Error{Code: CodeDenied, Msg: fmt.Sprintf("%s isn't a removable disk, so BombVault won't write the rescue stick onto it", name)}
	}
	var used error
	var walk func(name string)
	walk = func(name string) {
		dev, _ := st.Device(name)
		for _, m := range dev.Mounts {
			if m.Target == "/" {
				used = &Error{Code: CodeDenied, Msg: fmt.Sprintf("%s is the disk this computer runs from, so BombVault won't write the rescue stick onto it", d.Name)}
				return
			}
			if used == nil {
				used = &Error{Code: CodeBusy, Msg: fmt.Sprintf("%s is mounted at %s. Unmount it, then try again", d.Name, m.Target)}
			}
		}
		if dev.Swap && used == nil {
			used = &Error{Code: CodeBusy, Msg: fmt.Sprintf("%s is in use as swap. Switch that off, then try again", d.Name)}
		}
		for _, c := range st.Children(name) {
			walk(c.Name)
		}
	}
	walk(name)
	if used != nil {
		return "", used
	}
	if size > d.Size {
		return "", &Error{Code: CodeInvalid, Msg: fmt.Sprintf("%s is too small: the rescue stick needs %d MB, and it holds %d MB", d.Name, size>>20, d.Size>>20)}
	}
	return d.Path, nil
}

// writeStick writes img onto disk name, flushes it, and reads it back from
// the disk itself, sending the progress of each as events.
func (x *session) writeStick(ctx context.Context, cn conn, name string, img *os.File) error {
	if img == nil {
		return &Error{Code: CodeInvalid, Msg: "a write without an image"}
	}
	fi, err := img.Stat()
	if err != nil {
		return err
	}
	size := fi.Size()
	st, err := x.srv.probe(ctx)
	if err != nil {
		return err
	}
	path, err := stickTarget(st, name, size, x.srv.Loops)
	if err != nil {
		return err
	}
	// The kernel refuses an exclusive open while anything holds the disk,
	// which also covers what changed since the probe.
	dev, err := os.OpenFile(path, os.O_RDWR|unix.O_EXCL|unix.O_CLOEXEC, 0) //nolint:gosec // G304: a removable disk the checks let through
	if errors.Is(err, unix.EBUSY) {
		return &Error{Code: CodeBusy, Msg: fmt.Sprintf("%s is in use. Close what holds it, then try again", name)}
	}
	if err != nil {
		return err
	}
	defer dev.Close() //nolint:errcheck // synced before the answer
	progress := func(phase string, done int64) error {
		return cn.send(Response{Event: fmt.Sprintf("%s %.4f", phase, float64(done)/float64(max(size, 1)))}, nil)
	}
	buf := make([]byte, stickBlock)
	for off := int64(0); off < size; off += stickBlock {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := img.ReadAt(buf, off)
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		if _, err := dev.WriteAt(buf[:n], off); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
		if err := progress("write", off+int64(n)); err != nil {
			return err
		}
	}
	if err := dev.Sync(); err != nil {
		return fmt.Errorf("flush %s: %w", name, err)
	}
	// Without dropping the cached pages the read back would see the cache,
	// not the stick.
	if err := unix.IoctlSetInt(int(dev.Fd()), unix.BLKFLSBUF, 0); err != nil { //nolint:gosec // G115: a file descriptor fits an int
		return fmt.Errorf("drop the cache of %s: %w", name, err)
	}
	back := make([]byte, stickBlock)
	for off := int64(0); off < size; off += stickBlock {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := img.ReadAt(buf, off)
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		if _, err := dev.ReadAt(back[:n], off); err != nil {
			return fmt.Errorf("read back %s: %w", name, err)
		}
		if !bytes.Equal(buf[:n], back[:n]) {
			return &Error{Code: CodeFailed, Msg: fmt.Sprintf("%s reads back differently from what BombVault wrote. The stick may be faulty, so try another one", name)}
		}
		if err := progress("verify", off+int64(n)); err != nil {
			return err
		}
	}
	return cn.send(Response{}, nil)
}

// WriteStick has the helper write the image at iso onto the removable disk
// dev, named as sdb or /dev/sdb, and read it back. report hears the phase,
// "write" or "verify", and the share of it done.
func (c *Client) WriteStick(ctx context.Context, iso, dev string, report func(phase string, done float64)) error {
	f, err := os.Open(iso) //nolint:gosec // G304: the image the app downloaded and checked
	if err != nil {
		return err
	}
	defer f.Close()   //nolint:errcheck // read only
	fd := int(f.Fd()) //nolint:gosec // G115: a file descriptor fits an int
	req := Request{Verb: VerbWrite, Device: strings.TrimPrefix(dev, "/dev/")}
	_, _, err = c.call(ctx, req, []int{fd}, func(ev string) {
		if phase, done, ok := parseProgress(ev); ok && report != nil {
			report(phase, done)
		}
	})
	return err
}

// WriteStick writes the rescue stick image iso onto the removable disk dev
// through the helper, for an app that runs without root.
func (s Source) WriteStick(ctx context.Context, iso, dev string, report func(phase string, done float64)) error {
	c, err := s.dial(ctx)
	if err != nil {
		return err
	}
	defer c.Close() //nolint:errcheck // nothing open
	return c.WriteStick(ctx, iso, dev, report)
}

func parseProgress(ev string) (string, float64, bool) {
	phase, share, ok := strings.Cut(ev, " ")
	if !ok {
		return "", 0, false
	}
	done, err := strconv.ParseFloat(share, 64)
	return phase, done, err == nil
}
