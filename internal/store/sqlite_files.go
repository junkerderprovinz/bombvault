package store

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
)

// SQLiteFile is one database file in the backups of an item and what the last
// check of a backed-up copy found.
type SQLiteFile struct {
	TargetID string
	Path     string
	// CheckedAt is when a copy was last checked, 0 for a file that never was,
	// and Content is what that copy looked like on disk.
	CheckedAt int64
	Content   string
	// RunID is the newest backup that holds this content, RunAt when it read it.
	RunID string
	RunAt int64
	// Problem is what is broken in it, empty for a sound file, and BadRunID the
	// first backup it was found in.
	Problem  string
	BadRunID string
	// LastGoodRunID is the newest backup that holds a sound copy, empty when
	// none is known.
	LastGoodRunID string
	LastGoodAt    int64
}

// SQLiteListing is the last search for database files in a backup of an item:
// when it was, 0 for never, and what the item was set up to back up then.
type SQLiteListing struct {
	At        int64
	Selection string
}

// SQLiteFiles returns the known database files of an item by path, and the last
// search for them.
func (r *Repo) SQLiteFiles(targetID string) ([]SQLiteFile, SQLiteListing, error) {
	var listing SQLiteListing
	err := r.db.QueryRow(`SELECT listed_at, selection FROM database_listings WHERE target_id = ?`, targetID).
		Scan(&listing.At, &listing.Selection)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, SQLiteListing{}, fmt.Errorf("SQLiteFiles: %w", err)
	}
	rows, err := r.db.Query(`
		SELECT target_id, path, checked_at, content, run_id, run_at, problem, bad_run_id, last_good_run_id, last_good_at
		FROM database_files WHERE target_id = ? ORDER BY path`, targetID)
	if err != nil {
		return nil, SQLiteListing{}, fmt.Errorf("SQLiteFiles: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite
	var out []SQLiteFile
	for rows.Next() {
		var f SQLiteFile
		if err := rows.Scan(&f.TargetID, &f.Path, &f.CheckedAt, &f.Content, &f.RunID, &f.RunAt,
			&f.Problem, &f.BadRunID, &f.LastGoodRunID, &f.LastGoodAt); err != nil {
			return nil, SQLiteListing{}, fmt.Errorf("SQLiteFiles: %w", err)
		}
		out = append(out, f)
	}
	return out, listing, rows.Err()
}

// ListedSQLiteFiles records which database files the newest backup of an item
// holds. The others are forgotten.
func (r *Repo) ListedSQLiteFiles(targetID string, paths []string, listing SQLiteListing) error {
	known, _, err := r.SQLiteFiles(targetID)
	if err != nil {
		return err
	}
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("ListedSQLiteFiles: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	for _, f := range known {
		if slices.Contains(paths, f.Path) {
			continue
		}
		if _, err := tx.Exec(`DELETE FROM database_files WHERE target_id = ? AND path = ?`, targetID, f.Path); err != nil {
			return fmt.Errorf("ListedSQLiteFiles: %w", err)
		}
	}
	for _, p := range paths {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO database_files (target_id, path) VALUES (?, ?)`, targetID, p); err != nil {
			return fmt.Errorf("ListedSQLiteFiles: %w", err)
		}
	}
	if _, err := tx.Exec(`INSERT OR REPLACE INTO database_listings (target_id, listed_at, selection) VALUES (?, ?, ?)`,
		targetID, listing.At, listing.Selection); err != nil {
		return fmt.Errorf("ListedSQLiteFiles: %w", err)
	}
	return tx.Commit()
}

// SaveSQLiteFile records what a check found out about a known file.
func (r *Repo) SaveSQLiteFile(f SQLiteFile) error {
	_, err := r.db.Exec(`
		UPDATE database_files SET checked_at = ?, content = ?, run_id = ?, run_at = ?,
			problem = ?, bad_run_id = ?, last_good_run_id = ?, last_good_at = ?
		WHERE target_id = ? AND path = ?`,
		f.CheckedAt, f.Content, f.RunID, f.RunAt, f.Problem, f.BadRunID, f.LastGoodRunID, f.LastGoodAt, f.TargetID, f.Path)
	if err != nil {
		return fmt.Errorf("SaveSQLiteFile: %w", err)
	}
	return nil
}
