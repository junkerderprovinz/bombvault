// Package store manages the SQLite database for bombvault.
package store

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite" // register "sqlite" driver
)

// Open opens (or creates) the SQLite database at path and configures it.
func Open(path string) (*sql.DB, error) {
	// The pragmas go in the DSN so every connection the pool opens gets them,
	// not only the first one.
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, fmt.Errorf("store.Open: %w", err)
	}
	// Single writer to avoid SQLITE_BUSY; WAL for concurrent reads.
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close() //nolint:errcheck,gosec // cleanup on error path; original error takes priority
		return nil, fmt.Errorf("store.Open: %w", err)
	}
	return db, nil
}
