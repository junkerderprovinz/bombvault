package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/junkerderprovinz/bombvault/internal/secret"
)

// backupPasswordFile is the file beside the database that keeps the password a
// settings export is sealed with when none is typed. Neither the config
// self-backup nor an export carries it, and no response hands it out.
const backupPasswordFile = "backup-password"

var backupPasswordMu sync.Mutex

func (h *Handler) backupPasswordPath() string {
	return filepath.Join(h.cfg.DataDir, backupPasswordFile)
}

// storedBackupPassword opens the stored password, which is empty when none is set.
func (h *Handler) storedBackupPassword() (string, error) {
	backupPasswordMu.Lock()
	defer backupPasswordMu.Unlock()
	sealed, err := os.ReadFile(h.backupPasswordPath())
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read the backup password: %w", err)
	}
	plain, err := secret.Decrypt(h.cfg.AppKey, sealed)
	if err != nil {
		return "", fmt.Errorf("the stored backup password does not open: %w", err)
	}
	return string(plain), nil
}

// setBackupPassword seals password into the file. An empty one removes it.
func (h *Handler) setBackupPassword(password string) error {
	backupPasswordMu.Lock()
	defer backupPasswordMu.Unlock()
	path := h.backupPasswordPath()
	if password == "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove the backup password: %w", err)
		}
		return nil
	}
	sealed, err := secret.Encrypt(h.cfg.AppKey, []byte(password))
	if err != nil {
		return fmt.Errorf("seal the backup password: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, sealed, 0o600); err != nil {
		return fmt.Errorf("write the backup password: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("write the backup password: %w", err)
	}
	return nil
}

// backupPasswordSet reports whether a password is stored, whether or not it opens.
func (h *Handler) backupPasswordSet() bool {
	_, err := os.Stat(h.backupPasswordPath())
	return err == nil
}

func (h *Handler) handleGetBackupPassword(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "locked": h.backupPasswordSet()})
}

// handlePutBackupPassword sets the stored backup password, or removes it when
// the body's password is empty. It decides what seals every credential in an
// export, so it wants a sign-in from moments ago. It answers with the locked
// flag alone.
func (h *Handler) handlePutBackupPassword(w http.ResponseWriter, r *http.Request) {
	if !h.fresh(w, r, "changing the backup password") {
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, failEnvelope(fmt.Errorf("send the password as {\"password\": \"...\"}: %w", err)))
		return
	}
	if err := h.setBackupPassword(body.Password); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "locked": body.Password != ""})
}
