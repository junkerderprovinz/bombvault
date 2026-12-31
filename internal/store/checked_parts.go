package store

import (
	"database/sql"
	"errors"
	"fmt"
)

// CheckedPart is the part of repo the last good check read when it splits the
// repository into parts, 0 before the first one.
func (r *Repo) CheckedPart(repo string, parts int) (int, error) {
	var part int
	err := r.db.QueryRow(`SELECT part FROM checked_parts WHERE repo = ? AND parts = ?`, repo, parts).Scan(&part)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("CheckedPart: %w", err)
	}
	return part, nil
}

// SaveCheckedPart records the part of repo a good check read.
func (r *Repo) SaveCheckedPart(repo string, parts, part int) error {
	_, err := r.db.Exec(`INSERT INTO checked_parts (repo, parts, part) VALUES (?, ?, ?)
		ON CONFLICT (repo, parts) DO UPDATE SET part = excluded.part`, repo, parts, part)
	if err != nil {
		return fmt.Errorf("SaveCheckedPart: %w", err)
	}
	return nil
}
