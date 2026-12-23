package api

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/junkerderprovinz/parleyport/kit/sealedkey"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/lockbox"
)

// startSecretPause holds the answer to a wrong secret back, so nobody guesses
// at speed. The next guess waits for it as well.
var startSecretPause = time.Second

// WaitForKey serves a page that asks for the password or a recovery code, on
// the server's own address, until cfg.Box is open. It fails when ctx ends
// first.
func WaitForKey(ctx context.Context, cfg config.Config, spaFS fs.FS) error {
	log.Printf("the settings are encrypted, and this machine cannot open them. Open the web interface and enter the password or a recovery code")
	serving, stop := context.WithCancel(ctx)
	defer stop()
	gate := &Server{cfg: cfg, handler: newStartGate(cfg.Box, spaFS, stop), waiting: true}
	if err := gate.Run(serving); err != nil {
		return err
	}
	return ctx.Err()
}

// newStartGate answers for a server whose key is locked. It serves the pages,
// takes the secret and refuses everything else, and calls opened once.
func newStartGate(box *lockbox.Box, spaFS fs.FS, opened func()) http.Handler {
	take := takeStartSecret(box, opened)
	return securityHeaders(withCompression(NewSPAHandler(spaFS, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/health":
			writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"version": Version}))
		case "GET /api/auth":
			writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"enabled": false, "authed": false, "waitsForKey": true}))
		case "POST /api/start-secret":
			take(w, r)
		default:
			writeJSON(w, http.StatusLocked, codedFailEnvelope(errors.New("the settings are encrypted, open the web interface and enter the password"), "startLocked"))
		}
	}))))
}

// takeStartSecret opens the box with the password or the recovery code of a
// request, one request at a time.
func takeStartSecret(box *lockbox.Box, opened func()) http.HandlerFunc {
	var one sync.Mutex
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Secret string `json:"secret"`
		}
		if !decodeBody(w, r, &body) {
			return
		}
		one.Lock()
		defer one.Unlock()
		if box.Locked() {
			err := box.Unlock(body.Secret)
			if errors.Is(err, sealedkey.ErrWrong) {
				time.Sleep(startSecretPause)
				writeJSON(w, http.StatusForbidden, codedFailEnvelope(errors.New("this is neither the password nor a recovery code"), "startSecret"))
				return
			}
			if err != nil {
				log.Printf("start: open the key: %v", err)
				writeJSON(w, http.StatusInternalServerError, failEnvelope(errors.New("the key could not be opened, see the log")))
				return
			}
			defer opened()
		}
		writeJSON(w, http.StatusOK, okEnvelope(nil))
	}
}
