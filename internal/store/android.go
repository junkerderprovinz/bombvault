package store

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// AndroidTemplate is a stored template of an Android phone's app backups. The
// store keeps its body as it got it and reads none of it.
type AndroidTemplate struct {
	ID        string
	Name      string
	Body      string
	CreatedAt int64
}

// ErrAndroidTemplateName is the refusal of a name another template has.
var ErrAndroidTemplateName = errors.New("a template with this name exists")

// PutAndroidTemplate writes a template, a new one when it has no ID.
func (r *Repo) PutAndroidTemplate(t AndroidTemplate) (AndroidTemplate, error) {
	if t.ID == "" {
		t.ID = newID()
		t.CreatedAt = time.Now().Unix()
		_, err := r.db.Exec(`INSERT INTO android_templates (id, name, body, created_at) VALUES (?, ?, ?, ?)`, t.ID, t.Name, t.Body, t.CreatedAt)
		return t, androidTemplateErr(err)
	}
	_, err := r.db.Exec(`UPDATE android_templates SET name = ?, body = ? WHERE id = ?`, t.Name, t.Body, t.ID)
	return t, androidTemplateErr(err)
}

func androidTemplateErr(err error) error {
	if err == nil {
		return nil
	}
	if strings.Contains(err.Error(), "UNIQUE") {
		return ErrAndroidTemplateName
	}
	return fmt.Errorf("android template: %w", err)
}

// ListAndroidTemplates lists the stored templates, oldest first.
func (r *Repo) ListAndroidTemplates() ([]AndroidTemplate, error) {
	rows, err := r.db.Query(`SELECT id, name, body, created_at FROM android_templates ORDER BY created_at, name`)
	if err != nil {
		return nil, fmt.Errorf("ListAndroidTemplates: %w", err)
	}
	defer rows.Close() //nolint:errcheck // read only
	var out []AndroidTemplate
	for rows.Next() {
		var t AndroidTemplate
		if err := rows.Scan(&t.ID, &t.Name, &t.Body, &t.CreatedAt); err != nil {
			return nil, fmt.Errorf("ListAndroidTemplates: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// DeleteAndroidTemplate removes a template.
func (r *Repo) DeleteAndroidTemplate(id string) error {
	if _, err := r.db.Exec(`DELETE FROM android_templates WHERE id = ?`, id); err != nil {
		return fmt.Errorf("DeleteAndroidTemplate: %w", err)
	}
	return nil
}

// AndroidAppBackup is the last backup of one part of one app.
type AndroidAppBackup struct {
	Package    string
	Part       string
	Repo       string
	SnapshotID string
	At         int64
	Bytes      int64
}

// RecordAndroidAppBackup notes a finished backup of a part, replacing the
// one before it.
func (r *Repo) RecordAndroidAppBackup(b AndroidAppBackup) error {
	_, err := r.db.Exec(`INSERT INTO android_app_backups (package, part, repo, snapshot_id, at, bytes) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (package, part) DO UPDATE SET repo = excluded.repo, snapshot_id = excluded.snapshot_id, at = excluded.at, bytes = excluded.bytes`,
		b.Package, b.Part, b.Repo, b.SnapshotID, b.At, b.Bytes)
	if err != nil {
		return fmt.Errorf("RecordAndroidAppBackup: %w", err)
	}
	return nil
}

// AndroidAppBackups lists the last backup of every part of every app.
func (r *Repo) AndroidAppBackups() ([]AndroidAppBackup, error) {
	rows, err := r.db.Query(`SELECT package, part, repo, snapshot_id, at, bytes FROM android_app_backups ORDER BY package, part`)
	if err != nil {
		return nil, fmt.Errorf("AndroidAppBackups: %w", err)
	}
	defer rows.Close() //nolint:errcheck // read only
	var out []AndroidAppBackup
	for rows.Next() {
		var b AndroidAppBackup
		if err := rows.Scan(&b.Package, &b.Part, &b.Repo, &b.SnapshotID, &b.At, &b.Bytes); err != nil {
			return nil, fmt.Errorf("AndroidAppBackups: %w", err)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
