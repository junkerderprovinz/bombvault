package api

import (
	"errors"
	"net/http"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/parleyport/kit/sealedkey"
	"github.com/junkerderprovinz/parleyport/kit/signin"
)

// handleGetEncryption tells how this instance keeps its own files, without
// anything that opens them.
// GET /api/encryption
func (h *Handler) handleGetEncryption(w http.ResponseWriter, _ *http.Request) {
	locks, err := h.svc.exportLocks()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	key := h.cfg.Box.State()
	failed, changing := h.cfg.Box.Behind()
	if failed == nil {
		failed = []string{}
	}
	answer := map[string]any{
		// Offered is off on the desktop and on a phone, where the system's own
		// key store keeps the key.
		"offered": h.cfg.Box.Movable(),
		// Recoverable says that a password opens the key on another machine,
		// which is when the files are to be sealed.
		"recoverable": key.Recoverable,
		// Encrypted says that every one of them is.
		"encrypted": key.Recoverable && len(failed) == 0 && !changing,
		// Unconverted names what is still in the other form because changing
		// it failed, by the names given to Follow. While changing is set the
		// change still goes on.
		"unconverted": failed,
		"changing":    changing,
		// Readable says that the key lies open in the data folder, which it
		// does without a password and where nothing identifies the machine.
		"readable":     key.Readable,
		"codes":        key.Codes,
		"exportLocked": len(locks) > 0,
	}
	// A node has no login of its own.
	if h.cfg.Mode != config.ModeNode {
		if answer["passwordKey"], err = h.svc.passwordKeyState(); err != nil {
			writeJSON(w, http.StatusOK, failEnvelope(err))
			return
		}
	}
	writeJSON(w, http.StatusOK, okEnvelope(answer))
}

// handleNewKeyCodes replaces the recovery codes, which open the settings on
// another machine like the password does. They are shown this once. With the
// sign-in off the password comes along, as no sign-in can stand in for it.
// POST /api/encryption/codes
func (h *Handler) handleNewKeyCodes(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Password string `json:"password"`
	}
	if !decodeOptionalBody(w, r, &in) {
		return
	}
	var codes []string
	add := func() (err error) {
		codes, err = h.cfg.Box.NewCodes()
		return err
	}
	var done bool
	var err error
	if in.Password != "" && letInBySwitch(r) {
		if done = h.passwordTyped(w, r, "codes", in.Password); done {
			err = add()
		}
	} else {
		done, err = h.mint(w, r, "making new recovery codes", add)
	}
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

// handlePasswordKey has the login password typed open the backups at the
// places that still wait for it, and answers once each was tried. Two-factor
// needs a sign-in for its code, and that sign-in passes the password on by
// itself.
// POST /api/encryption/password-key
func (h *Handler) handlePasswordKey(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Password string `json:"password"`
	}
	const action = "opening the backups with the login password"
	if !decodeBody(w, r, &in) || !h.requireSignIn(w, r, action) {
		return
	}
	if h.signInOpen() {
		writeJSON(w, http.StatusConflict, codedFailEnvelope(errors.New("set a password first, so it can open the backups"), "encryption-needs-password"))
		return
	}
	owner, err := h.auth.Account(r.Context(), ownerID)
	switch {
	case err != nil:
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	case in.Password == "" && letInBySwitch(r):
		h.signInAgain(w, r)
		return
	case owner.TwoFactor:
		if !h.fresh(w, r, action) {
			return
		}
	case !h.passwordTyped(w, r, "password-key", in.Password):
		return
	default:
		select {
		case <-h.svc.openBackupsWith(in.Password):
		case <-r.Context().Done():
			return
		}
	}
	state, err := h.svc.passwordKeyState()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"passwordKey": state}))
}

// passwordTyped checks the password of the account the request comes from, and
// answers in the kit's form when it is not right. Guesses count under bucket.
// An account with two-factor is sent to the sign-in, which asks for the code
// too.
func (h *Handler) passwordTyped(w http.ResponseWriter, r *http.Request, bucket, password string) bool {
	v, _ := visitor(r)
	acc, err := h.auth.Account(r.Context(), v.Account)
	if err == nil && acc.TwoFactor {
		h.signInAgain(w, r)
		return false
	}
	if err == nil {
		_, err = h.auth.CheckPassword(r, bucket, v.Name, password)
	}
	var no *signin.Refusal
	switch {
	case err == nil:
		return true
	case !errors.As(err, &no):
		writeJSON(w, http.StatusOK, failEnvelope(err))
	case no.Retry > 0:
		w.Header().Set("Retry-After", retryAfterSeconds(no.Retry))
		writeJSON(w, no.Status, map[string]any{"error": no.Code, "retryAfter": secondsUntil(no.Retry)})
	default:
		writeJSON(w, no.Status, map[string]any{"error": no.Code})
	}
	return false
}
