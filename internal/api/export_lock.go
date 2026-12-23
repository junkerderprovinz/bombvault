package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"filippo.io/age"
	"filippo.io/age/armor"

	"github.com/junkerderprovinz/bombvault/internal/ageseal"
	"github.com/junkerderprovinz/bombvault/internal/secret"
)

// exportLockFile is the file beside the database that holds what locks a
// settings export with the passwords of the sign-in. No backup or export
// carries it, since the next sign-in makes it again.
const exportLockFile = "export-lock"

// oldBackupPasswordFile holds the password older versions kept for the export
// alone. It locks the export until a password of the sign-in does.
const oldBackupPasswordFile = "backup-password"

// exportLock locks an export with the password of one account without knowing
// it. Recipient is a key that only encrypts, and Opener is the key that opens
// again, locked with the password as a typed one locks a whole export.
type exportLock struct {
	Opener    string `json:"opener"`
	Recipient string `json:"recipient"`
}

// exportLockWork is the scrypt cost of an Opener.
var exportLockWork = settingsWorkFactor

func newExportLock(password string) (exportLock, error) {
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		return exportLock{}, err
	}
	opener, err := lockWith([]byte(id.String()), password, exportLockWork)
	if err != nil {
		return exportLock{}, err
	}
	return exportLock{Opener: string(opener), Recipient: id.Recipient().String()}, nil
}

// lockSettingsWith seals an export for every one of locks. The file starts
// with their openers, each an age file of its own, so whoever has one of the
// passwords gets the key of the last part.
func lockSettingsWith(body []byte, locks []exportLock) ([]byte, error) {
	var out bytes.Buffer
	var to []age.Recipient
	for _, l := range locks {
		r, err := age.ParseHybridRecipient(l.Recipient)
		if err != nil {
			return nil, fmt.Errorf("read what locks the settings export: %w", err)
		}
		to = append(to, r)
		out.WriteString(l.Opener)
	}
	sealed, err := ageseal.SealArmored(body, to)
	if err != nil {
		return nil, err
	}
	out.Write(sealed)
	return out.Bytes(), nil
}

// lockedParts splits a locked export into its age files. One that a typed
// password locks has a single part.
func lockedParts(body []byte) [][]byte {
	var parts [][]byte
	for body = bytes.TrimSpace(body); len(body) > 0; body = bytes.TrimSpace(body) {
		end := len(body)
		if at := bytes.Index(body, []byte(armor.Footer)); at >= 0 {
			end = at + len(armor.Footer)
		}
		parts = append(parts, body[:end])
		body = body[end:]
	}
	return parts
}

// readExportLocks returns the locks by account. The caller holds exportLockMu.
func (h *Handler) readExportLocks() (map[string]exportLock, error) {
	locks := map[string]exportLock{}
	raw, err := h.cfg.Box.ReadFile(h.exportLockPath())
	if errors.Is(err, fs.ErrNotExist) {
		return locks, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &locks)
	}
	if err != nil {
		return nil, fmt.Errorf("read what locks the settings export: %w", err)
	}
	return locks, nil
}

func (h *Handler) exportLockPath() string { return filepath.Join(h.cfg.DataDir, exportLockFile) }

func (h *Handler) oldBackupPasswordPath() string {
	return filepath.Join(h.cfg.DataDir, oldBackupPasswordFile)
}

// lockExportsWith lets password lock the exports from here on, in place of the
// one the account had before.
func (h *Handler) lockExportsWith(account, password string) error {
	h.exportLockMu.Lock()
	defer h.exportLockMu.Unlock()
	locks, err := h.readExportLocks()
	if err != nil {
		// A file nobody can read locks nothing, and this one replaces it.
		locks = map[string]exportLock{}
	}
	if _, err := unlockPart([]byte(locks[account].Opener), password); err != nil {
		if locks[account], err = newExportLock(password); err != nil {
			return err
		}
		if err := h.writeExportLocks(locks); err != nil {
			return err
		}
	}
	return removeIfThere(h.oldBackupPasswordPath())
}

// unlockExportsOf ends that for an account whose password is gone.
func (h *Handler) unlockExportsOf(account string) error {
	h.exportLockMu.Lock()
	defer h.exportLockMu.Unlock()
	locks, err := h.readExportLocks()
	if err != nil {
		return err
	}
	if _, ok := locks[account]; !ok {
		return nil
	}
	delete(locks, account)
	return h.writeExportLocks(locks)
}

func (h *Handler) writeExportLocks(locks map[string]exportLock) error {
	if len(locks) == 0 {
		return removeIfThere(h.exportLockPath())
	}
	raw, err := json.Marshal(locks)
	if err != nil {
		return err
	}
	return h.cfg.Box.WriteFile(h.exportLockPath(), raw, 0o600)
}

func removeIfThere(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// exportSeal returns what seals an export nobody typed a password for: the
// passwords of the sign-in, or the one an older version kept. It is nil when
// there is neither.
func (h *Handler) exportSeal() (func(body []byte) ([]byte, error), error) {
	h.exportLockMu.Lock()
	defer h.exportLockMu.Unlock()
	locks, err := h.readExportLocks()
	if err != nil {
		return nil, err
	}
	if len(locks) > 0 {
		return func(body []byte) ([]byte, error) {
			return lockSettingsWith(body, slices.Collect(maps.Values(locks)))
		}, nil
	}
	sealed, err := os.ReadFile(h.oldBackupPasswordPath())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the backup password: %w", err)
	}
	password, err := secret.Decrypt(h.cfg.AppKey, sealed)
	if err != nil {
		return nil, fmt.Errorf("the stored backup password does not open: %w", err)
	}
	return func(body []byte) ([]byte, error) { return lockSettings(body, string(password)) }, nil
}
