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

// exportLockFile is the file beside the database that holds what locks the
// exports with the passwords of the sign-in. No backup or export carries it,
// since the next sign-in makes it again.
const exportLockFile = "export-lock"

// oldBackupPasswordFile holds the password older versions kept for the
// settings export alone.
const oldBackupPasswordFile = "backup-password"

// exportLock locks an export with the password of one account without knowing
// it. Recipient is a key that only encrypts, and Opener holds the key that
// opens, locked with the password as a typed one locks a whole export.
type exportLock struct {
	Opener    string `json:"opener"`
	Recipient string `json:"recipient"`
	// Classic is a second key for exports that also go to classic age keys,
	// which age refuses to put beside a post-quantum one. Opener opens both.
	Classic string `json:"classic"`
}

// exportLockWork is the scrypt cost of an Opener.
var exportLockWork = settingsWorkFactor

func newExportLock(password string) (exportLock, error) {
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		return exportLock{}, err
	}
	classic, err := age.GenerateX25519Identity() //nolint:staticcheck // SA1019: only for exports that go to classic keys anyway
	if err != nil {
		return exportLock{}, err
	}
	opener, err := lockWith([]byte(id.String()+"\n"+classic.String()+"\n"), password, exportLockWork)
	if err != nil {
		return exportLock{}, err
	}
	return exportLock{Opener: string(opener), Recipient: id.Recipient().String(), Classic: classic.Recipient().String()}, nil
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
			return nil, fmt.Errorf("read what locks the exports: %w", err)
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
func (s *Service) readExportLocks() (map[string]exportLock, error) {
	locks := map[string]exportLock{}
	raw, err := s.cfg.Box.ReadFile(s.exportLockPath())
	if errors.Is(err, fs.ErrNotExist) {
		return locks, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &locks)
	}
	if err != nil {
		return nil, fmt.Errorf("read what locks the exports: %w", err)
	}
	return locks, nil
}

func (s *Service) exportLockPath() string { return filepath.Join(s.cfg.DataDir, exportLockFile) }

func (s *Service) oldBackupPasswordPath() string {
	return filepath.Join(s.cfg.DataDir, oldBackupPasswordFile)
}

// lockExportsWith lets password lock the exports from here on, in place of the
// one the account had before.
func (s *Service) lockExportsWith(account, password string) error {
	s.exportLockMu.Lock()
	defer s.exportLockMu.Unlock()
	locks, err := s.readExportLocks()
	if err != nil {
		// A file nobody can read locks nothing, and this one replaces it.
		locks = map[string]exportLock{}
	}
	if _, err := unlockPart([]byte(locks[account].Opener), password); err != nil {
		if locks[account], err = newExportLock(password); err != nil {
			return err
		}
		if err := s.writeExportLocks(locks); err != nil {
			return err
		}
	}
	return removeIfThere(s.oldBackupPasswordPath())
}

// unlockExportsOf ends that for an account whose password is gone.
func (s *Service) unlockExportsOf(account string) error {
	s.exportLockMu.Lock()
	defer s.exportLockMu.Unlock()
	locks, err := s.readExportLocks()
	if err != nil {
		return err
	}
	if _, ok := locks[account]; !ok {
		return nil
	}
	delete(locks, account)
	return s.writeExportLocks(locks)
}

func (s *Service) writeExportLocks(locks map[string]exportLock) error {
	if len(locks) == 0 {
		return removeIfThere(s.exportLockPath())
	}
	raw, err := json.Marshal(locks)
	if err != nil {
		return err
	}
	return s.cfg.Box.WriteFile(s.exportLockPath(), raw, 0o600)
}

func removeIfThere(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// exportLocks returns the locks of every password that opens an export, none
// where there is no password.
func (s *Service) exportLocks() ([]exportLock, error) {
	s.exportLockMu.Lock()
	defer s.exportLockMu.Unlock()
	locks, err := s.readExportLocks()
	if err != nil {
		return nil, err
	}
	if len(locks) == 0 {
		if err := s.adoptOldBackupPassword(locks); err != nil {
			return nil, err
		}
	}
	out := make([]exportLock, 0, len(locks))
	for _, account := range slices.Sorted(maps.Keys(locks)) {
		out = append(out, locks[account])
	}
	return out, nil
}

// adoptOldBackupPassword lets the password an older version kept for the
// export lock it until the owner signs in. The caller holds exportLockMu.
func (s *Service) adoptOldBackupPassword(locks map[string]exportLock) error {
	sealed, err := os.ReadFile(s.oldBackupPasswordPath())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the backup password: %w", err)
	}
	password, err := secret.Decrypt(s.cfg.AppKey, sealed)
	if err != nil {
		return fmt.Errorf("the stored backup password does not open: %w", err)
	}
	if locks[ownerID], err = newExportLock(string(password)); err != nil {
		return err
	}
	if err := s.writeExportLocks(locks); err != nil {
		return err
	}
	return removeIfThere(s.oldBackupPasswordPath())
}
