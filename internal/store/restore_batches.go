package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrRestoreBatchItem is returned for an item no batch holds.
var ErrRestoreBatchItem = errors.New("no such restore batch item")

// The outcomes a restore batch item goes through.
const (
	RestoreWaiting   = "waiting"
	RestoreRunning   = "running"
	RestoreDone      = "done"
	RestoreFailed    = "failed"
	RestoreCancelled = "cancelled"
	RestoreSkipped   = "skipped"
)

// RestoreBatchItem is one entry of a restore of several. Request is the
// pre-flight request of the restore as JSON and Choice what the window needs
// to start it again, both kept as the caller wrote them.
type RestoreBatchItem struct {
	Idx     int    `json:"idx"`
	Label   string `json:"label"`
	Request string `json:"request"`
	Choice  string `json:"choice"`
	Outcome string `json:"outcome"`
	Error   string `json:"error"`
	RunID   string `json:"runId"`
}

// RestoreBatch is a restore of several entries, or the retry of the entries of
// one that failed.
type RestoreBatch struct {
	ID        string             `json:"id"`
	CreatedAt int64              `json:"createdAt"`
	RetryOf   string             `json:"retryOf"`
	Items     []RestoreBatchItem `json:"items"`
}

// Retryable returns the items a retry brings back: the failed and the
// cancelled ones.
func (b RestoreBatch) Retryable() []RestoreBatchItem {
	var out []RestoreBatchItem
	for _, it := range b.Items {
		if it.Outcome == RestoreFailed || it.Outcome == RestoreCancelled {
			out = append(out, it)
		}
	}
	return out
}

// CreateRestoreBatch records a restore of several and returns its id.
func (r *Repo) CreateRestoreBatch(retryOf string, items []RestoreBatchItem) (string, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return "", fmt.Errorf("CreateRestoreBatch: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // a failed rollback after a failed step has nothing more to report
	id := newID()
	if _, err := tx.Exec(`INSERT INTO restore_batches (id, created_at, retry_of) VALUES (?, ?, ?)`, id, time.Now().Unix(), retryOf); err != nil {
		return "", fmt.Errorf("CreateRestoreBatch: %w", err)
	}
	for i, it := range items {
		if _, err := tx.Exec(`INSERT INTO restore_batch_items (batch_id, idx, label, request, choice, outcome, error, run_id)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, i, it.Label, it.Request, it.Choice, it.Outcome, it.Error, it.RunID); err != nil {
			return "", fmt.Errorf("CreateRestoreBatch: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("CreateRestoreBatch: %w", err)
	}
	return id, nil
}

// SetRestoreBatchItem records how one item of a batch went.
func (r *Repo) SetRestoreBatchItem(batchID string, idx int, outcome, errText, runID string) error {
	res, err := r.db.Exec(`UPDATE restore_batch_items SET outcome = ?, error = ?, run_id = ? WHERE batch_id = ? AND idx = ?`,
		outcome, errText, runID, batchID, idx)
	if err != nil {
		return fmt.Errorf("SetRestoreBatchItem: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("SetRestoreBatchItem: %w", ErrRestoreBatchItem)
	}
	return nil
}

// GetRestoreBatch returns a batch with its items in order.
func (r *Repo) GetRestoreBatch(id string) (RestoreBatch, bool, error) {
	b := RestoreBatch{ID: id}
	err := r.db.QueryRow(`SELECT created_at, retry_of FROM restore_batches WHERE id = ?`, id).Scan(&b.CreatedAt, &b.RetryOf)
	if errors.Is(err, sql.ErrNoRows) {
		return RestoreBatch{}, false, nil
	}
	if err != nil {
		return RestoreBatch{}, false, fmt.Errorf("GetRestoreBatch: %w", err)
	}
	rows, err := r.db.Query(`SELECT idx, label, request, choice, outcome, error, run_id FROM restore_batch_items WHERE batch_id = ? ORDER BY idx`, id)
	if err != nil {
		return RestoreBatch{}, false, fmt.Errorf("GetRestoreBatch: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite
	for rows.Next() {
		var it RestoreBatchItem
		if err := rows.Scan(&it.Idx, &it.Label, &it.Request, &it.Choice, &it.Outcome, &it.Error, &it.RunID); err != nil {
			return RestoreBatch{}, false, fmt.Errorf("GetRestoreBatch: %w", err)
		}
		b.Items = append(b.Items, it)
	}
	return b, true, rows.Err()
}

// RestoreBatchOfRun returns the batch a run belongs to.
func (r *Repo) RestoreBatchOfRun(runID string) (RestoreBatch, bool, error) {
	var id string
	err := r.db.QueryRow(`SELECT batch_id FROM restore_batch_items WHERE run_id = ? LIMIT 1`, runID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return RestoreBatch{}, false, nil
	}
	if err != nil {
		return RestoreBatch{}, false, fmt.Errorf("RestoreBatchOfRun: %w", err)
	}
	return r.GetRestoreBatch(id)
}
