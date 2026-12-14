package vault

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"time"

	restserver "github.com/restic/rest-server"
)

// windowName is the file an administrator leaves in the folder while old
// backups may be deleted. Only an administrator can create it there.
const windowName = ".bombvault-window"

// maxWindow is how long a window counts, so one that was left behind closes
// by itself.
const maxWindow = 30 * time.Minute

// WindowHeader is the health answer's header that tells the app a window is
// open.
const WindowHeader = "X-Vault-Window"

type windowed struct {
	dir        string
	appendOnly http.Handler
	open       http.Handler
}

func newHandler(dir string) (http.Handler, error) {
	ao, err := restserver.NewHandler(&restserver.Server{Path: dir, NoAuth: true, AppendOnly: true})
	if err != nil {
		return nil, err
	}
	open, err := restserver.NewHandler(&restserver.Server{Path: dir, NoAuth: true})
	if err != nil {
		return nil, err
	}
	return windowed{dir: dir, appendOnly: ao, open: open}, nil
}

func (h windowed) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if windowOpen(h.dir) {
		w.Header().Set(WindowHeader, "open")
		h.open.ServeHTTP(w, r)
		return
	}
	h.appendOnly.ServeHTTP(w, r)
}

func windowOpen(dir string) bool {
	fi, err := os.Stat(filepath.Join(dir, windowName))
	return err == nil && time.Since(fi.ModTime()) < maxWindow
}

// HoldWindow lets deletes through in the folder at dir until the file at done
// exists, ctx ends or limit passes. It runs as an administrator, who is the
// only one able to open the window.
func HoldWindow(ctx context.Context, dir, done string, limit time.Duration) error {
	marker := filepath.Join(dir, windowName)
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		return err
	}
	defer func() { _ = os.Remove(marker) }()
	ctx, cancel := context.WithTimeout(ctx, min(limit, maxWindow))
	defer cancel()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		if _, err := os.Stat(done); err == nil {
			_ = os.Remove(done)
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}
