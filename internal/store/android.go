package store

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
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

// AndroidAppBackup is one backup of one part of one app.
type AndroidAppBackup struct {
	Package    string
	Part       string
	Repo       string
	SnapshotID string
	At         int64
	Bytes      int64
	// Label, VersionName and VersionCode are the app as it was then, empty for
	// a backup that did not say.
	Label       string
	VersionName string
	VersionCode int64
	// Files is how many files it read, nil when that is not known.
	Files *int64
	// Imported is a backup another phone made. It does not show that the app
	// was ever on this one.
	Imported bool
	// MinSDK is the oldest Android the app runs on, ABIs the processors it has
	// native code for with a plus between them, and Installer the store it came
	// from. Only a backup of the app itself says so.
	MinSDK    int
	ABIs      string
	Installer string
}

// AndroidAppVersion is a backup of a part as the Apps page lists it, with the
// note and the protect flag its owner gave it.
type AndroidAppVersion struct {
	AndroidAppBackup
	ID        int64
	Note      string
	Protected bool
}

// ErrNoAndroidVersion is the answer to a version id that is not there.
var ErrNoAndroidVersion = errors.New("no such backup version")

// RecordAndroidAppBackup notes a finished backup of a part as a new version.
func (r *Repo) RecordAndroidAppBackup(b AndroidAppBackup) error {
	_, err := r.db.Exec(`INSERT INTO android_app_versions
		(package, part, repo, snapshot_id, at, bytes, label, version_name, version_code, files, imported, min_sdk, abis, installer) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		b.Package, b.Part, b.Repo, b.SnapshotID, b.At, b.Bytes, b.Label, b.VersionName, b.VersionCode, b.Files, b.Imported, b.MinSDK, b.ABIs, b.Installer)
	if err != nil {
		return fmt.Errorf("RecordAndroidAppBackup: %w", err)
	}
	return nil
}

// AndroidAppBackups lists the newest backup of every part of every app.
func (r *Repo) AndroidAppBackups() ([]AndroidAppBackup, error) {
	rows, err := r.db.Query(`SELECT ` + androidBackupColumns + ` FROM android_app_versions v
		WHERE id = (SELECT id FROM android_app_versions WHERE package = v.package AND part = v.part ORDER BY at DESC, id DESC LIMIT 1)
		ORDER BY package, part`)
	if err != nil {
		return nil, fmt.Errorf("AndroidAppBackups: %w", err)
	}
	defer rows.Close() //nolint:errcheck // read only
	var out []AndroidAppBackup
	for rows.Next() {
		var b AndroidAppBackup
		if err := rows.Scan(b.columns()...); err != nil {
			return nil, fmt.Errorf("AndroidAppBackups: %w", err)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

const (
	androidBackupColumns  = `package, part, repo, snapshot_id, at, bytes, label, version_name, version_code, files, imported, min_sdk, abis, installer`
	androidVersionColumns = androidBackupColumns + `, id, note, protected`
)

// columns are the places a row of androidBackupColumns is read into.
func (b *AndroidAppBackup) columns() []any {
	return []any{&b.Package, &b.Part, &b.Repo, &b.SnapshotID, &b.At, &b.Bytes, &b.Label, &b.VersionName, &b.VersionCode, &b.Files, &b.Imported, &b.MinSDK, &b.ABIs, &b.Installer}
}

func scanAndroidVersion(sc interface{ Scan(...any) error }) (AndroidAppVersion, error) {
	var v AndroidAppVersion
	err := sc.Scan(append(v.columns(), &v.ID, &v.Note, &v.Protected)...)
	return v, err
}

// AndroidAppVersions lists every backup of an app, or of all of them for an
// empty package, newest first.
func (r *Repo) AndroidAppVersions(pkg string) ([]AndroidAppVersion, error) {
	rows, err := r.db.Query(`SELECT `+androidVersionColumns+` FROM android_app_versions WHERE ?1 = '' OR package = ?1 ORDER BY at DESC, id DESC`, pkg)
	if err != nil {
		return nil, fmt.Errorf("AndroidAppVersions: %w", err)
	}
	defer rows.Close() //nolint:errcheck // read only
	var out []AndroidAppVersion
	for rows.Next() {
		v, err := scanAndroidVersion(rows)
		if err != nil {
			return nil, fmt.Errorf("AndroidAppVersions: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// AndroidAppVersion reads one version.
func (r *Repo) AndroidAppVersion(id int64) (AndroidAppVersion, error) {
	v, err := scanAndroidVersion(r.db.QueryRow(`SELECT `+androidVersionColumns+` FROM android_app_versions WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return v, ErrNoAndroidVersion
	}
	if err != nil {
		return v, fmt.Errorf("AndroidAppVersion: %w", err)
	}
	return v, nil
}

// UpdateAndroidAppVersion sets the note and the protect flag of a version.
func (r *Repo) UpdateAndroidAppVersion(id int64, note string, protected bool) error {
	res, err := r.db.Exec(`UPDATE android_app_versions SET note = ?, protected = ? WHERE id = ?`, note, protected, id)
	if err != nil {
		return fmt.Errorf("UpdateAndroidAppVersion: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoAndroidVersion
	}
	return nil
}

// SetAndroidAppVersionSnapshot points a version at the snapshot restic wrote
// in place of the one it had, which a tag change does.
func (r *Repo) SetAndroidAppVersionSnapshot(id int64, snapshotID string) error {
	if _, err := r.db.Exec(`UPDATE android_app_versions SET snapshot_id = ? WHERE id = ?`, snapshotID, id); err != nil {
		return fmt.Errorf("SetAndroidAppVersionSnapshot: %w", err)
	}
	return nil
}

// KeepAndroidAppVersions drops the versions of a part in a repository whose
// snapshot is not in snapshotIDs, the ones a forget has taken out.
func (r *Repo) KeepAndroidAppVersions(pkg, part, repo string, snapshotIDs []string) error {
	rows, err := r.db.Query(`SELECT id, snapshot_id FROM android_app_versions WHERE package = ? AND part = ? AND repo = ?`, pkg, part, repo)
	if err != nil {
		return fmt.Errorf("KeepAndroidAppVersions: %w", err)
	}
	var gone []int64
	for rows.Next() {
		var id int64
		var snap string
		if err := rows.Scan(&id, &snap); err != nil {
			_ = rows.Close()
			return fmt.Errorf("KeepAndroidAppVersions: %w", err)
		}
		if !slices.Contains(snapshotIDs, snap) {
			gone = append(gone, id)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("KeepAndroidAppVersions: %w", err)
	}
	_ = rows.Close()
	for _, id := range gone {
		if _, err := r.db.Exec(`DELETE FROM android_app_versions WHERE id = ?`, id); err != nil {
			return fmt.Errorf("KeepAndroidAppVersions: %w", err)
		}
	}
	return nil
}

// SetAndroidLabels replaces the labels of an app. Blank labels and repeats
// in any case go, so the set is what the chips show.
func (r *Repo) SetAndroidLabels(pkg string, labels []string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("SetAndroidLabels: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after the commit
	if _, err := tx.Exec(`DELETE FROM android_app_labels WHERE package = ?`, pkg); err != nil {
		return fmt.Errorf("SetAndroidLabels: %w", err)
	}
	seen := map[string]bool{}
	for _, l := range labels {
		l = strings.TrimSpace(l)
		if l == "" || seen[strings.ToLower(l)] {
			continue
		}
		seen[strings.ToLower(l)] = true
		if _, err := tx.Exec(`INSERT INTO android_app_labels (package, label) VALUES (?, ?)`, pkg, l); err != nil {
			return fmt.Errorf("SetAndroidLabels: %w", err)
		}
	}
	return tx.Commit()
}

// AndroidLabels lists the labels of every app that has one, each sorted.
func (r *Repo) AndroidLabels() (map[string][]string, error) {
	rows, err := r.db.Query(`SELECT package, label FROM android_app_labels ORDER BY package, label COLLATE NOCASE`)
	if err != nil {
		return nil, fmt.Errorf("AndroidLabels: %w", err)
	}
	defer rows.Close() //nolint:errcheck // read only
	out := map[string][]string{}
	for rows.Next() {
		var pkg, label string
		if err := rows.Scan(&pkg, &label); err != nil {
			return nil, fmt.Errorf("AndroidLabels: %w", err)
		}
		out[pkg] = append(out[pkg], label)
	}
	return out, rows.Err()
}
