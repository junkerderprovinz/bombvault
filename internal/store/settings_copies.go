package store

import (
	"database/sql"
	"fmt"
)

// CopyPlan says when and where automatic copies of the settings are written. A
// blank Folder is the one in the config directory.
type CopyPlan struct {
	On        bool
	EveryDays int
	At        string
	Keep      int
	Folder    string
}

// SettingsCopy is a copy of the settings this install wrote. Print tells two
// setups apart, since a locked file differs with every writing.
type SettingsCopy struct {
	Name  string
	Print string
}

// settingsCopiesListed bounds the list, which a moved folder leaves behind. It
// is above the number of copies a plan can keep.
const settingsCopiesListed = 1001

// SettingsCopies returns the copies written so far, newest first.
func (r *Repo) SettingsCopies() ([]SettingsCopy, error) {
	rows, err := r.db.Query(`SELECT name, print FROM settings_copies ORDER BY name DESC`)
	if err != nil {
		return nil, fmt.Errorf("SettingsCopies: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Err reports what matters
	var out []SettingsCopy
	for rows.Next() {
		var c SettingsCopy
		if err := rows.Scan(&c.Name, &c.Print); err != nil {
			return nil, fmt.Errorf("SettingsCopies: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// AddSettingsCopy puts c on the list.
func (r *Repo) AddSettingsCopy(c SettingsCopy) error {
	return r.inTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO settings_copies (name, print) VALUES (?, ?)`, c.Name, c.Print); err != nil {
			return fmt.Errorf("AddSettingsCopy: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM settings_copies WHERE name NOT IN (SELECT name FROM settings_copies ORDER BY name DESC LIMIT ?)`, settingsCopiesListed); err != nil {
			return fmt.Errorf("AddSettingsCopy: %w", err)
		}
		return nil
	})
}

// ForgetSettingsCopy takes a copy off the list.
func (r *Repo) ForgetSettingsCopy(name string) error {
	if _, err := r.db.Exec(`DELETE FROM settings_copies WHERE name = ?`, name); err != nil {
		return fmt.Errorf("ForgetSettingsCopy: %w", err)
	}
	return nil
}
