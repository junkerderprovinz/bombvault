// Package store manages the SQLite database for bombvault.
package store

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/junkerderprovinz/parleyport/kit/sealeddb"
)

// pragmas apply to every connection the pool opens.
var pragmas = []string{"journal_mode=WAL", "foreign_keys=1"}

// Open opens (or creates) the SQLite database at path in the clear.
func Open(path string) (*sql.DB, error) {
	db, err := OpenKeyed(path, nil, false)
	if err != nil {
		return nil, err
	}
	return db.DB, nil
}

// OpenKeyed opens (or creates) the SQLite database at path, encrypted with key
// where sealed is set. One in the other form is converted first.
func OpenKeyed(path string, key []byte, sealed bool) (*sealeddb.DB, error) {
	db, err := sealeddb.Open(context.Background(), path, sealeddb.Options{Key: key, Clear: !sealed, Pragmas: pragmas})
	if err != nil {
		return nil, fmt.Errorf("store.Open: %w", err)
	}
	// Single writer to avoid SQLITE_BUSY; WAL for concurrent reads.
	db.SetMaxOpenConns(1)
	return db, nil
}

// OpenStaged opens a settings database that is not the live one, in the form
// it has. key opens an encrypted one. CloseStaged has to close it, so that
// everything written is in the file itself before the file is moved.
func OpenStaged(path string, key []byte) (*sql.DB, error) {
	sealed, err := isSealed(path)
	if err != nil {
		return nil, fmt.Errorf("OpenStaged: %w", err)
	}
	if sealed && len(key) == 0 {
		return nil, fmt.Errorf("OpenStaged: %w: %s", sealeddb.ErrKey, path)
	}
	db, err := sealeddb.Open(context.Background(), path, sealeddb.Options{Key: key, Clear: !sealed})
	if err != nil {
		return nil, fmt.Errorf("OpenStaged: %w", err)
	}
	db.SetMaxOpenConns(1)
	return db.DB, nil
}

// isSealed reports whether the file at path has content that is not a SQLite
// database in the clear.
func isSealed(path string) (bool, error) {
	f, err := os.Open(path) //nolint:gosec // G304: the instance's own database
	if err != nil {
		return false, err
	}
	defer f.Close() //nolint:errcheck // only read
	magic := []byte("SQLite format 3\x00")
	head := make([]byte, len(magic))
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return false, err
	}
	return n > 0 && !bytes.Equal(head, magic), nil
}
