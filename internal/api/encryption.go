package api

import (
	"errors"
	"net/http"

	"github.com/junkerderprovinz/parleyport/kit/sealedkey"
)

// handleGetEncryption tells how this instance keeps its own files, without
// anything that opens them.
// GET /api/encryption
func (h *Handler) handleGetEncryption(w http.ResponseWriter, _ *http.Request) {
	seal, err := h.exportSeal()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	key := h.cfg.Box.State()
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{
		// Offered is off on the desktop and on a phone, where the system's own
		// key store keeps the key.
		"offered": h.cfg.Box.Movable(),
		// Encrypted says that the files are sealed, which they are once a
		// password opens them on another machine.
		"encrypted": key.Recoverable,
		// Readable says that the key lies open in the data folder, which it
		// does without a password and where nothing identifies the machine.
		"readable":     key.Readable,
		"codes":        key.Codes,
		"exportLocked": seal != nil,
	}))
}

// handleNewKeyCodes replaces the recovery codes, which open the settings on
// another machine like the password does. They are shown this once.
// POST /api/encryption/codes
func (h *Handler) handleNewKeyCodes(w http.ResponseWriter, r *http.Request) {
	if !crossOriginGuard(w, r) {
		return
	}
	var codes []string
	done, err := h.mint(w, r, "making new recovery codes", func() (err error) {
		codes, err = h.cfg.Box.NewCodes()
		return err
	})
	switch {
	case errors.Is(err, sealedkey.ErrNoPassword):
		writeJSON(w, http.StatusConflict, codedFailEnvelope(errors.New("set a password first, the recovery codes stand in for it"), "encryption-needs-password"))
	case err != nil:
		writeJSON(w, http.StatusOK, failEnvelope(err))
	case done:
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"codes": codes}))
	}
}
