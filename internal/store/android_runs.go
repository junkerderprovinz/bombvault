package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// AndroidRun is one backup, restore or clean-up of a phone over its apps and
// folders.
type AndroidRun struct {
	ID   string
	Kind string
	// Plan names the plan whose time had come, empty for a run a person started.
	Plan string
	// Subject is the one app or part of the phone the run was about, empty for
	// several.
	Subject    string
	Status     string
	StartedAt  int64
	FinishedAt int64
	// Apps and Folders count what went well, Failed what did not.
	Apps    int
	Folders int
	Failed  int
	Bytes   int64
	// The file counts compare each backup with the one before it.
	FilesNew     int64
	FilesChanged int64
	FilesRemoved int64
	Error        string
	// ErrorCode says what Error is about, empty for a rare one. ErrorItem names
	// the app or folder it happened to and ErrorCount how many bytes or
	// attachments are missing.
	ErrorCode  string
	ErrorItem  string
	ErrorCount int64
	// Note is what a person wrote about the backup.
	Note string
}

// StartAndroidRun notes that run began and returns it with its id.
func (r *Repo) StartAndroidRun(run AndroidRun) (AndroidRun, error) {
	run.ID, run.Status, run.StartedAt = newID(), "running", time.Now().Unix()
	_, err := r.db.Exec(`INSERT INTO android_runs (id, kind, plan, subject, status, started_at) VALUES (?, ?, ?, ?, ?, ?)`,
		run.ID, run.Kind, run.Plan, run.Subject, run.Status, run.StartedAt)
	if err != nil {
		return run, fmt.Errorf("StartAndroidRun: %w", err)
	}
	return run, nil
}

// FinishAndroidRun notes how run ended.
func (r *Repo) FinishAndroidRun(run AndroidRun) error {
	_, err := r.db.Exec(`UPDATE android_runs SET status = ?, finished_at = ?, apps = ?, folders = ?, failed = ?,
		bytes = ?, files_new = ?, files_changed = ?, files_removed = ?,
		error = ?, error_code = ?, error_item = ?, error_count = ? WHERE id = ?`,
		run.Status, time.Now().Unix(), run.Apps, run.Folders, run.Failed,
		run.Bytes, run.FilesNew, run.FilesChanged, run.FilesRemoved,
		run.Error, run.ErrorCode, run.ErrorItem, run.ErrorCount, run.ID)
	if err != nil {
		return fmt.Errorf("FinishAndroidRun: %w", err)
	}
	return nil
}

// SetAndroidRunNote saves what a person wrote about the backup id.
func (r *Repo) SetAndroidRunNote(id, note string) error {
	if _, err := r.db.Exec(`UPDATE android_runs SET note = ? WHERE id = ?`, note, id); err != nil {
		return fmt.Errorf("SetAndroidRunNote: %w", err)
	}
	return nil
}

// ListAndroidRuns lists the last runs, newest first.
func (r *Repo) ListAndroidRuns(limit int) ([]AndroidRun, error) {
	rows, err := r.db.Query(`SELECT id, kind, plan, subject, status, started_at, finished_at, apps, folders, failed,
		bytes, files_new, files_changed, files_removed, error, error_code, error_item, error_count, note
		FROM android_runs ORDER BY started_at DESC, rowid DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("ListAndroidRuns: %w", err)
	}
	defer rows.Close() //nolint:errcheck // read only
	var out []AndroidRun
	for rows.Next() {
		var a AndroidRun
		if err := rows.Scan(&a.ID, &a.Kind, &a.Plan, &a.Subject, &a.Status, &a.StartedAt, &a.FinishedAt, &a.Apps, &a.Folders, &a.Failed,
			&a.Bytes, &a.FilesNew, &a.FilesChanged, &a.FilesRemoved,
			&a.Error, &a.ErrorCode, &a.ErrorItem, &a.ErrorCount, &a.Note); err != nil {
			return nil, fmt.Errorf("ListAndroidRuns: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// LastSourceFiles is how many files the last good backup of a target read, and
// false when none was measured.
func (r *Repo) LastSourceFiles(targetID string) (int64, bool, error) {
	var n int64
	err := r.db.QueryRow(`SELECT source_files FROM runs
		WHERE target_id = ? AND kind = 'backup' AND status = 'success' AND source_files IS NOT NULL
		ORDER BY started_at DESC, rowid DESC LIMIT 1`, targetID).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("LastSourceFiles: %w", err)
	}
	return n, true, nil
}
