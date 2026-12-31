package store

import (
	"database/sql"
	"errors"
	"fmt"
)

// AndroidCheck is the last check of a phone's place that came to a result.
type AndroidCheck struct {
	// Repo names the place, empty for the one the folders back up to.
	Repo    string
	At      int64
	Damaged bool
	// Automatic is whether the phone checked by itself.
	Automatic bool
}

// SaveAndroidCheck replaces the last check of its place.
func (r *Repo) SaveAndroidCheck(c AndroidCheck) error {
	_, err := r.db.Exec(`INSERT INTO android_checks (repo, at, damaged, automatic) VALUES (?, ?, ?, ?)
		ON CONFLICT (repo) DO UPDATE SET at = excluded.at, damaged = excluded.damaged, automatic = excluded.automatic`,
		c.Repo, c.At, c.Damaged, c.Automatic)
	if err != nil {
		return fmt.Errorf("SaveAndroidCheck: %w", err)
	}
	return nil
}

// LastAndroidCheck is the last check of the place repo names, nil when it never
// had one.
func (r *Repo) LastAndroidCheck(repo string) (*AndroidCheck, error) {
	c := AndroidCheck{Repo: repo}
	err := r.db.QueryRow(`SELECT at, damaged, automatic FROM android_checks WHERE repo = ?`, repo).Scan(&c.At, &c.Damaged, &c.Automatic)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("LastAndroidCheck: %w", err)
	}
	return &c, nil
}

// AndroidAutoCheck is whether the phone checks its backups by itself.
func (r *Repo) AndroidAutoCheck() (bool, error) {
	var on bool
	if err := r.db.QueryRow(`SELECT auto_check FROM android_settings`).Scan(&on); err != nil {
		return false, fmt.Errorf("AndroidAutoCheck: %w", err)
	}
	return on, nil
}

// SetAndroidAutoCheck turns the checks the phone starts by itself on or off.
func (r *Repo) SetAndroidAutoCheck(on bool) error {
	if _, err := r.db.Exec(`UPDATE android_settings SET auto_check = ?`, on); err != nil {
		return fmt.Errorf("SetAndroidAutoCheck: %w", err)
	}
	return nil
}

// AndroidCheckPercent is how much of a place each check of the phone reads.
func (r *Repo) AndroidCheckPercent() (int, error) {
	var percent int
	if err := r.db.QueryRow(`SELECT check_percent FROM android_settings`).Scan(&percent); err != nil {
		return 0, fmt.Errorf("AndroidCheckPercent: %w", err)
	}
	return percent, nil
}

// SetAndroidCheckPercent sets how much of a place each check of the phone reads.
func (r *Repo) SetAndroidCheckPercent(percent int) error {
	if _, err := r.db.Exec(`UPDATE android_settings SET check_percent = ?`, percent); err != nil {
		return fmt.Errorf("SetAndroidCheckPercent: %w", err)
	}
	return nil
}
