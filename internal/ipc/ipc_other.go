//go:build !windows

package ipc

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"syscall"
)

// socketName is the default socket in $XDG_RUNTIME_DIR.
const socketName = "bombvault.sock"

// Listen opens the socket with mode 0600. A socket a crashed run left behind
// is removed; one another process still answers on is an error.
func Listen(opts ...Option) (net.Listener, error) {
	path, err := address(collect(opts))
	if err != nil {
		return nil, err
	}
	l, err := net.Listen("unix", path)
	if errors.Is(err, syscall.EADDRINUSE) {
		if c, dialErr := net.Dial("unix", path); dialErr == nil {
			c.Close() //nolint:errcheck,gosec // only probed
			return nil, fmt.Errorf("ipc: another process listens on %s", path)
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
		l, err = net.Listen("unix", path)
	}
	if err != nil {
		return nil, err
	}
	// The runtime folder is the user's alone, so the moment before the chmod
	// lets no one else in.
	if err := os.Chmod(path, 0o600); err != nil {
		l.Close() //nolint:errcheck,gosec // the chmod error is the one to report
		return nil, err
	}
	return l, nil
}

// Dial connects to the socket Listen opened.
func Dial(ctx context.Context, opts ...Option) (net.Conn, error) {
	path, err := address(collect(opts))
	if err != nil {
		return nil, err
	}
	var d net.Dialer
	return d.DialContext(ctx, "unix", path)
}

func address(o options) (string, error) {
	if o.address != "" {
		return o.address, nil
	}
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		return "", errors.New("ipc: XDG_RUNTIME_DIR is not set")
	}
	return filepath.Join(dir, socketName), nil
}
