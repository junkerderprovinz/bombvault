package imager

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"golang.org/x/sys/unix"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
)

// attach puts img behind a free loop device with its partitions scanned,
// where a restore of this session can go, until the session ends.
func (x *session) attach(cn conn, img *os.File) error {
	if img == nil {
		return &Error{Code: CodeInvalid, Msg: "an attach without an image"}
	}
	var st unix.Stat_t
	if err := unix.Fstat(int(img.Fd()), &st); err != nil { //nolint:gosec // G115: a file descriptor fits an int
		return err
	}
	flags, err := unix.FcntlInt(img.Fd(), unix.F_GETFL, 0)
	if err != nil {
		return err
	}
	// A regular file the instance opened for writing gives it no disk it
	// could not write without the helper.
	if st.Mode&unix.S_IFMT != unix.S_IFREG || flags&unix.O_ACCMODE != unix.O_RDWR {
		return &Error{Code: CodeDenied, Msg: "only an image file open for writing can be attached"}
	}
	dev, err := attachLoop(img)
	if err != nil {
		return err
	}
	name := filepath.Base(dev.Name())
	x.undo = append(x.undo, func(context.Context) error { return detachLoop(name) })
	if x.targets == nil {
		x.targets, x.written = map[string]*os.File{}, map[string]bool{}
	}
	if x.attached == nil {
		x.attached = map[string]bool{}
	}
	x.targets[name], x.written[name], x.attached[name] = dev, true, true
	return cn.send(Response{Device: name}, nil)
}

func attachLoop(img *os.File) (*os.File, error) {
	ctl, err := os.OpenFile("/dev/loop-control", os.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	defer ctl.Close() //nolint:errcheck // nothing written
	// Another program may take the free device between the two calls.
	for range 5 {
		n, err := unix.IoctlRetInt(int(ctl.Fd()), unix.LOOP_CTL_GET_FREE) //nolint:gosec // G115: a file descriptor fits an int
		if err != nil {
			return nil, err
		}
		dev, err := os.OpenFile(fmt.Sprintf("/dev/loop%d", n), os.O_RDWR|unix.O_CLOEXEC, 0)
		if err != nil {
			return nil, err
		}
		cfg := unix.LoopConfig{Fd: uint32(img.Fd())} //nolint:gosec // G115: a file descriptor fits
		cfg.Info.Flags = unix.LO_FLAGS_PARTSCAN
		err = unix.IoctlLoopConfigure(int(dev.Fd()), &cfg) //nolint:gosec // G115: a file descriptor fits an int
		if err == nil {
			return dev, nil
		}
		_ = dev.Close()
		if !errors.Is(err, unix.EBUSY) {
			return nil, fmt.Errorf("attach the image: %w", err)
		}
	}
	return nil, errors.New("no loop device is free")
}

// detachLoop lets go of loop device name, at once or, while something still
// holds it, once that lets go too.
func detachLoop(name string) error {
	dev, err := os.OpenFile("/dev/"+name, os.O_RDONLY|unix.O_CLOEXEC, 0) //nolint:gosec // G304: a loop device this session attached
	if err != nil {
		return err
	}
	defer dev.Close()                                          //nolint:errcheck // read only
	_, err = unix.IoctlRetInt(int(dev.Fd()), unix.LOOP_CLR_FD) //nolint:gosec // G115: a file descriptor fits an int
	return err
}

// probe reads the stack with the loop devices over the instance's image
// files among the disks.
func (x *session) probe(ctx context.Context) (linuxdisk.Stack, error) {
	return linuxdisk.Probe(ctx, x.srv.Run, x.srv.Root, linuxdisk.ProbeOptions{Loops: x.srv.Loops, Images: slices.Collect(maps.Keys(x.attached))})
}

// Attach puts the image file f behind a loop device for the session and
// returns the device's name.
func (c *Client) Attach(ctx context.Context, f *os.File) (string, error) {
	res, files, err := c.call(ctx, Request{Verb: VerbAttach}, []int{int(f.Fd())}, nil) //nolint:gosec // G115: a file descriptor fits an int
	for _, f := range files {
		_ = f.Close()
	}
	if err != nil {
		return "", err
	}
	if res.Device == "" {
		return "", errors.New("the helper attached no image")
	}
	return res.Device, nil
}

// AttachImages puts the image files paths, which hold the blocks of the
// disks ids of an image, behind loop devices in one session of the helper,
// so the restore of the image's files can go into them.
func (s Source) AttachImages(ctx context.Context, paths []string, ids []diskimage.Identity) ([]diskimage.Target, error) {
	c, err := s.dial(ctx)
	if err != nil {
		return nil, err
	}
	g := &targetGroup{}
	var out []diskimage.Target
	fail := func(err error) ([]diskimage.Target, error) {
		for _, t := range out {
			_ = t.(*Target).f.Close()
		}
		_ = c.Close()
		return nil, err
	}
	for i, p := range paths {
		f, err := os.OpenFile(p, os.O_RDWR, 0) //nolint:gosec // G304: an image file of the start test
		if err != nil {
			return fail(err)
		}
		name, err := c.Attach(ctx, f)
		if err != nil {
			_ = f.Close()
			return fail(err)
		}
		out = append(out, &Target{c: c, f: f, name: name, id: ids[i], group: g})
	}
	g.open = len(out)
	return out, nil
}
