package api

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/junkerderprovinz/parleyport/kit/sealeddb"

	"github.com/junkerderprovinz/bombvault/internal/lockbox"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// FollowBox has everything this instance keeps in its data folder follow the
// box: sealed while a password opens it on another machine, in the clear
// otherwise.
func (s *Service) FollowBox() {
	box := s.cfg.Box
	if box == nil {
		return
	}
	box.Follow("settings and the history", func(sealed bool) error {
		return s.store.Reseal(context.Background(), sealed)
	})
	box.Follow("cloud sign-ins", func(bool) error { return s.WriteRcloneConfFile() })
	for name, dir := range map[string]string{
		"templates of the container backups": s.snapshotTemplatesDir(),
		"checkpoints of the VM backups":      filepath.Join(s.cfg.DataDir, vmCheckpointsDir),
		"screens of the start tests":         s.bootScreensDir(),
	} {
		box.Follow(name, func(bool) error { return box.RewriteDir(dir) })
	}
}

// eachFile hands the content of every file below dir to use, with its path
// inside dir. A lent file comes under its own name alone.
func (s *Service) eachFile(dir string, use func(rel string, data []byte) error) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(path, lockbox.SealedSuffix) {
			return err
		}
		data, err := s.cfg.Box.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		return use(rel, data)
	})
}

// rekeyStaged brings a staged settings backup that was sealed under from, the
// APP_KEY of the install an emergency was started for, into the form this
// instance keeps its own files in. One that opens under this instance's key or
// was never sealed stays as it is.
func (s *Service) rekeyStaged(staged, from string) error {
	own := lockbox.Bytes(s.cfg.AppKey)
	path := filepath.Join(staged, "bombvault.sqlite")
	db, err := store.OpenStaged(path, own)
	if err == nil {
		return db.Close()
	}
	if !errors.Is(err, sealeddb.ErrKey) {
		return err
	}
	if from == "" {
		return errSettingsOtherKey
	}
	var to []byte
	if s.cfg.Box.Sealed() {
		to = own
	}
	old := lockbox.Bytes(from)
	if err := store.RekeyStaged(path, old, to); err != nil {
		if errors.Is(err, sealeddb.ErrKey) {
			return errSettingsOtherKey
		}
		return err
	}
	return filepath.WalkDir(staged, func(file string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() || file == path {
			return err
		}
		raw, err := os.ReadFile(file) //nolint:gosec // G304: a file of the staged restore
		if err != nil || !lockbox.IsSealed(raw) {
			return err
		}
		plain, err := lockbox.Unseal(old, raw)
		if err != nil {
			return fmt.Errorf("%s: %w", d.Name(), err)
		}
		if to != nil {
			plain = lockbox.Seal(to, plain)
		}
		return os.WriteFile(file, plain, 0o600) //nolint:gosec // G122: only BombVault writes to the staging folder
	})
}
