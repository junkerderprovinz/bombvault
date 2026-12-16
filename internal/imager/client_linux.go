package imager

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"sync"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
)

// Client is one connection to the helper. Its open disk set lives as long
// as the connection.
type Client struct {
	c  *net.UnixConn
	cn conn
	mu sync.Mutex
}

// Dial connects to the helper's socket at path, Socket outside of tests.
func Dial(ctx context.Context, path string) (*Client, error) {
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", path)
	if err != nil {
		return nil, err
	}
	uc := c.(*net.UnixConn)
	return &Client{c: uc, cn: conn{c: uc}}, nil
}

// Close ends the connection, and with it the open disk set.
func (c *Client) Close() error { return c.c.Close() }

// call sends req with the descriptors fds and reads the answer. onEvent,
// when set, hears every event before it.
func (c *Client) call(ctx context.Context, req Request, fds []int, onEvent func(string)) (resp Response, files []*os.File, err error) {
	log.Printf("imager client: %s sent to the helper", req.Verb)
	start := time.Now()
	defer func() {
		took := time.Since(start).Round(time.Millisecond)
		if err != nil {
			log.Printf("imager client: %s failed after %s: %v", req.Verb, took, err)
			return
		}
		log.Printf("imager client: %s answered in %s", req.Verb, took)
	}()
	c.mu.Lock()
	defer c.mu.Unlock()
	stop := context.AfterFunc(ctx, func() { _ = c.c.Close() })
	defer stop()
	if err := c.cn.send(req, fds); err != nil {
		// The helper turns a peer away without reading its request, so its
		// answer can be waiting behind a write that failed on the closed end.
		var resp Response
		if fds, rerr := c.cn.recv(&resp); rerr == nil && resp.Error != "" {
			closeAll(fds)
			return resp, nil, &Error{Code: resp.Code, Msg: resp.Error}
		}
		return Response{}, nil, ctxErr(ctx, err)
	}
	for {
		var resp Response
		fds, err := c.cn.recv(&resp)
		if err != nil {
			return Response{}, nil, ctxErr(ctx, err)
		}
		if resp.Event != "" && resp.Exit == nil && resp.Error == "" {
			closeAll(fds)
			if onEvent != nil {
				onEvent(resp.Event)
			}
			continue
		}
		if resp.Error != "" && resp.Exit == nil {
			closeAll(fds)
			return resp, nil, &Error{Code: resp.Code, Msg: resp.Error}
		}
		files := make([]*os.File, len(fds))
		for i, fd := range fds {
			name := fmt.Sprintf("fd%d", i)
			if i < len(resp.FDs) {
				name = resp.FDs[i]
			}
			files[i] = os.NewFile(uintptr(fd), name)
		}
		return resp, files, nil
	}
}

func ctxErr(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

// Hello asks the helper for its protocol and version.
func (c *Client) Hello(ctx context.Context) (Hello, error) {
	resp, _, err := c.call(ctx, Request{Verb: VerbHello}, nil, nil)
	if err != nil {
		return Hello{}, err
	}
	if resp.Hello == nil {
		return Hello{}, errors.New("the helper sent no greeting")
	}
	return *resp.Hello, nil
}

// Probe reads the stack of every disk.
func (c *Client) Probe(ctx context.Context) (linuxdisk.Stack, error) {
	resp, _, err := c.call(ctx, Request{Verb: VerbProbe}, nil, nil)
	if err != nil {
		return linuxdisk.Stack{}, err
	}
	if resp.Stack == nil {
		return linuxdisk.Stack{}, errors.New("the helper sent no stack")
	}
	return *resp.Stack, nil
}

// Open freezes the named disks as mode asks and returns what the helper made
// of them, with a file for each descriptor by its name.
func (c *Client) Open(ctx context.Context, disks []string, mode string) (Opened, map[string]*os.File, error) {
	resp, files, err := c.call(ctx, Request{Verb: VerbOpen, Disks: disks, Mode: mode}, nil, nil)
	if err != nil {
		return Opened{}, nil, err
	}
	byName := map[string]*os.File{}
	for _, f := range files {
		byName[f.Name()] = f
	}
	if resp.Open == nil {
		for _, f := range files {
			_ = f.Close()
		}
		return Opened{}, nil, errors.New("the helper opened nothing")
	}
	return *resp.Open, byName, nil
}

// Map asks partclone for the used ranges of an unmounted device of the
// open set, or of a busy volume's snapshot.
func (c *Client) Map(ctx context.Context, device, fstype string) ([]linuxdisk.Range, error) {
	resp, _, err := c.call(ctx, Request{Verb: VerbMap, Device: device, FSType: fstype}, nil, nil)
	if err != nil {
		return nil, err
	}
	return resp.Ranges, nil
}

// Backup has restic back up one file set of the open disk set and returns
// its exit code; onEvent hears each JSON line restic prints.
func (c *Client) Backup(ctx context.Context, b BackupRequest, onEvent func(string)) (int, error) {
	resp, _, err := c.call(ctx, Request{Verb: VerbBackup, Backup: &b}, nil, onEvent)
	if err != nil {
		return -1, err
	}
	if resp.Exit == nil {
		return -1, errors.New("the helper sent no exit code")
	}
	if *resp.Exit != 0 {
		return *resp.Exit, fmt.Errorf("restic exited with %d: %s", *resp.Exit, resp.Error)
	}
	return 0, nil
}

// Target opens disk name for a restore and returns it to write through.
func (c *Client) Target(ctx context.Context, name string) (*os.File, error) {
	_, files, err := c.call(ctx, Request{Verb: VerbTarget, Device: name}, nil, nil)
	if err != nil {
		return nil, err
	}
	if len(files) != 1 {
		for _, f := range files {
			_ = f.Close()
		}
		return nil, errors.New("the helper opened no disk")
	}
	return files[0], nil
}

// Sync flushes disk name, open for a restore, and has the kernel read its
// new partition table.
func (c *Client) Sync(ctx context.Context, name string) error {
	_, _, err := c.call(ctx, Request{Verb: VerbSync, Device: name}, nil, nil)
	return err
}

// Restore has the helper bring back what a file mode image keeps as files
// onto the disks this connection opened with Target. onEvent hears each
// RestoreEvent as JSON.
func (c *Client) Restore(ctx context.Context, r RestoreRequest, onEvent func(string)) ([]linuxdisk.Note, error) {
	resp, _, err := c.call(ctx, Request{Verb: VerbRestore, Restore: &r}, nil, onEvent)
	if err != nil {
		return nil, err
	}
	return resp.Notes, nil
}

// CheckKeys has the helper try the passphrases r.Keys on the LUKS headers
// the image of r.Records kept.
func (c *Client) CheckKeys(ctx context.Context, r RestoreRequest) error {
	_, _, err := c.call(ctx, Request{Verb: VerbKeys, Restore: &r}, nil, nil)
	return err
}

// Release drops the snapshots and mounts of the open disk set.
func (c *Client) Release(ctx context.Context) error {
	_, _, err := c.call(ctx, Request{Verb: VerbRelease}, nil, nil)
	return err
}
