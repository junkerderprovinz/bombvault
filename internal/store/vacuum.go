package store

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/junkerderprovinz/parleyport/kit/sealeddb"
)

// CopyTo writes a consistent single-file snapshot of the live database to dst
// with VACUUM INTO, encrypted with key unless that is nil. Unlike copying the
// files of a WAL-mode database, it includes the WAL and cannot catch a
// half-written page. SQLite refuses to overwrite, so dst must not exist yet.
// Only a Repo from NewKeyed can encrypt.
func (r *Repo) CopyTo(ctx context.Context, dst string, key []byte) error {
	var err error
	switch {
	case r.keyed != nil:
		err = r.keyed.Copy(ctx, dst, key)
	case key != nil:
		err = errors.New("it was opened without a key")
	default:
		_, err = r.db.ExecContext(ctx, "VACUUM INTO ?", dst)
	}
	if err != nil {
		return fmt.Errorf("copy the database to %q: %w", dst, err)
	}
	return nil
}

// Reseal encrypts the live database with the key it was opened with, or takes
// it back to the clear.
func (r *Repo) Reseal(ctx context.Context, sealed bool) error {
	return r.keyed.Reseal(ctx, !sealed)
}

// RekeyStaged encrypts a settings database that is not the live one, and that
// from opens, with the key to instead. A nil to leaves it in the clear.
func RekeyStaged(path string, from, to []byte) error {
	ctx := context.Background()
	db, err := sealeddb.Open(ctx, path, sealeddb.Options{Key: from})
	if err != nil {
		return fmt.Errorf("RekeyStaged: %w", err)
	}
	next := path + ".rekeyed"
	err = db.Copy(ctx, next, to)
	if cErr := db.Close(); err == nil {
		err = cErr
	}
	if err == nil {
		err = os.Rename(next, path)
	}
	if err != nil {
		_ = os.Remove(next)
		return fmt.Errorf("RekeyStaged: %w", err)
	}
	return nil
}
