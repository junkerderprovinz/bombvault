package store

import (
	"database/sql"
	"errors"
	"fmt"
)

// What is known about the key the login password has in a repository.
const (
	// PasswordKeyHeld is a key that is there, and no older password has one.
	PasswordKeyHeld = "held"
	// PasswordKeyOlder is a repository an older password still opens, since
	// its key could not be removed.
	PasswordKeyOlder = "older"
	// PasswordKeyUnsettled is a change that was begun and not seen through, so
	// a key can be there or not.
	PasswordKeyUnsettled = "unsettled"
)

// PasswordKey is the key the login password has in one repository. A
// repository without a row holds none that this install added.
type PasswordKey struct {
	Repo  string
	KeyID string
	State string
	// Mark tells which password of the account the key was added for. It is
	// empty when that has to be looked up in the repository.
	Mark string
	At   int64
}

// PasswordKeys lists the keys by repository.
func (r *Repo) PasswordKeys() ([]PasswordKey, error) {
	rows, err := r.db.Query(`SELECT repo, key_id, state, mark, at FROM password_keys ORDER BY repo`)
	if err != nil {
		return nil, fmt.Errorf("PasswordKeys: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Err reports what matters
	var out []PasswordKey
	for rows.Next() {
		var k PasswordKey
		if err := rows.Scan(&k.Repo, &k.KeyID, &k.State, &k.Mark, &k.At); err != nil {
			return nil, fmt.Errorf("PasswordKeys: %w", err)
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// SavePasswordKey stores k in place of what is known about its repository.
func (r *Repo) SavePasswordKey(k PasswordKey) error {
	_, err := r.db.Exec(`INSERT INTO password_keys (repo, key_id, state, mark, at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (repo) DO UPDATE SET key_id = excluded.key_id, state = excluded.state, mark = excluded.mark, at = excluded.at`,
		k.Repo, k.KeyID, k.State, k.Mark, k.At)
	if err != nil {
		return fmt.Errorf("SavePasswordKey: %w", err)
	}
	return nil
}

// ForgetPasswordKey drops the row of a repository that holds no such key.
func (r *Repo) ForgetPasswordKey(repo string) error {
	if _, err := r.db.Exec(`DELETE FROM password_keys WHERE repo = ?`, repo); err != nil {
		return fmt.Errorf("ForgetPasswordKey: %w", err)
	}
	return nil
}

// DoubtPasswordKeys has the next sign-in look into every repository of db
// again. A database out of a backup remembers the keys of that time.
func DoubtPasswordKeys(db *sql.DB) error {
	cols, err := tableColumns(db, "password_keys")
	if err != nil || len(cols) == 0 {
		return err
	}
	if _, err := db.Exec(`UPDATE password_keys SET mark = ''`); err != nil {
		return fmt.Errorf("DoubtPasswordKeys: %w", err)
	}
	return nil
}

// ShortPassword is the mark of the password that was too short to open the
// backups, empty when none was.
func (r *Repo) ShortPassword() (string, error) {
	var mark string
	err := r.db.QueryRow(`SELECT mark FROM password_short WHERE id = 1`).Scan(&mark)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("ShortPassword: %w", err)
	}
	return mark, nil
}

// SetShortPassword remembers that the password mark stands for is too short.
func (r *Repo) SetShortPassword(mark string) error {
	_, err := r.db.Exec(`INSERT INTO password_short (id, mark) VALUES (1, ?)
		ON CONFLICT (id) DO UPDATE SET mark = excluded.mark`, mark)
	if err != nil {
		return fmt.Errorf("SetShortPassword: %w", err)
	}
	return nil
}

// PasswordHashOf returns the stored hash of an account's password, empty for
// an account that has none.
func (r *Repo) PasswordHashOf(account string) (string, error) {
	var hash string
	err := r.db.QueryRow(`SELECT coalesce(nullif(json_extract(CAST(data AS TEXT), '$.password'), ''),
			json_extract(CAST(data AS TEXT), '$.legacyPassword'), '')
		FROM `+SignInTable+` WHERE kind = 'account' AND id = ?`, account).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("PasswordHashOf: %w", err)
	}
	return hash, nil
}
