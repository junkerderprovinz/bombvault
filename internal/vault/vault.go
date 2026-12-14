// Package vault is the protected folder of the desktop app: an append-only
// rest-server that a background service runs for the whole computer. The
// folder it keeps belongs to that service alone, so the person signed in, and
// whatever runs as them, can add backups through the server but cannot delete
// or overwrite one.
package vault

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	restserver "github.com/restic/rest-server"
)

// Port is where the service listens, on the loopback only. It sits below the
// ranges the systems hand to outgoing connections (32768 and up on Linux, 49152
// and up on Windows, where blocks of it are reserved for Hyper-V and WSL).
const Port = 24731

// canaryName is the file the service keeps in the folder for the delete test.
const canaryName = ".bombvault-canary"

// Address is the rest-server address of the service, as the storage location
// wizard takes it.
func Address() string {
	return "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(Port))
}

// Handler is the append-only rest-server over dir. Anybody who reaches it can
// add objects, and a delete is refused whatever its path.
func Handler(dir string) (http.Handler, error) {
	return restserver.NewHandler(&restserver.Server{Path: dir, NoAuth: true, AppendOnly: true})
}

// Serve prepares dir, which only the service may open, and serves it on ln
// until ctx ends.
func Serve(ctx context.Context, dir string, ln net.Listener) error {
	if err := Prepare(dir); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, canaryName), []byte("BombVault delete test\n"), 0o600); err != nil {
		return err
	}
	h, err := Handler(dir)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 30 * time.Second}
	go func() {
		<-ctx.Done()
		shut, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shut); err != nil {
			log.Printf("vault: shut down: %v", err)
		}
	}()
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// RemoveProbe tries to delete the canary at path as the person running it.
// The delete being refused is the protection working. A canary the person may
// delete means the folder is open, and one that is not there leaves the
// question open, so the service is probably not running.
func RemoveProbe(path string) (protected bool, err error) {
	err = os.Remove(path)
	switch {
	case err == nil:
		return false, nil
	case errors.Is(err, fs.ErrPermission):
		return true, nil
	case errors.Is(err, fs.ErrNotExist):
		return false, fmt.Errorf("the test file is not there, so the protected folder is not running: %w", err)
	}
	return false, err
}

// Canary is the path of the file RemoveProbe tries to delete in the folder at
// dir.
func Canary(dir string) string { return filepath.Join(dir, canaryName) }

// Listen opens the loopback port of the service.
func Listen() (net.Listener, error) {
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(Port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("the protected folder cannot listen on %s, another program may hold the port: %w", addr, err)
	}
	return ln, nil
}
