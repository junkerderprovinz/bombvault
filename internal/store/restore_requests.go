package store

import (
	"database/sql"
	"errors"
	"fmt"
)

// RestoreRequest is a restore an assistant asked for over MCP. It restores
// nothing: a signed-in person approves or declines it, and only an approval
// starts the normal restore. Expiry is not a state of its own, it follows from
// ExpiresAt.
type RestoreRequest struct {
	ID         string
	KeyID      string
	KeyLabel   string
	Domain     string
	ItemID     string
	ItemName   string
	SnapshotID string
	// Target is "replace" or "beside".
	Target      string
	BackupFirst bool
	State       string
	CreatedAt   int64
	ExpiresAt   int64
	DecidedAt   int64
	DecidedBy   string
}

// The states a stored request is in.
const (
	RestoreRequestPending  = "pending"
	RestoreRequestApproved = "approved"
	RestoreRequestDeclined = "declined"
	// RestoreRequestWithdrawn marks a request whose key lost the permission or
	// was revoked before anyone answered.
	RestoreRequestWithdrawn = "withdrawn"
)

const (
	// RestoreRequestTTL is how long a request waits for an answer, in seconds.
	RestoreRequestTTL = 24 * 3600
	// RestoreRequestsPerKey is how many unanswered requests one key may have.
	RestoreRequestsPerKey = 5
	// restoreRequestKeep is how long an answered or expired request stays
	// readable, in seconds.
	restoreRequestKeep = 30 * 24 * 3600
)

var (
	ErrRestoreRequestNotFound = errors.New("restore request not found")
	ErrRestoreRequestSettled  = errors.New("restore request was already answered")
	ErrRestoreRequestExpired  = errors.New("restore request expired")
	ErrRestoreRequestLimit    = errors.New("too many unanswered restore requests for this key")
)

const restoreRequestCols = `id, key_id, key_label, domain, item_id, item_name, snapshot_id, target, backup_first, state, created_at, expires_at, decided_at, decided_by`

func scanRestoreRequest(s scanner) (RestoreRequest, error) {
	var q RestoreRequest
	err := s.Scan(&q.ID, &q.KeyID, &q.KeyLabel, &q.Domain, &q.ItemID, &q.ItemName, &q.SnapshotID, &q.Target, &q.BackupFirst,
		&q.State, &q.CreatedAt, &q.ExpiresAt, &q.DecidedAt, &q.DecidedBy)
	return q, err
}

// CreateRestoreRequest stores a pending request that lapses ttl seconds after
// now. It refuses a key that already has RestoreRequestsPerKey unanswered ones
// and drops requests older than the keep time.
func (r *Repo) CreateRestoreRequest(q RestoreRequest, now, ttl int64) (RestoreRequest, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return RestoreRequest{}, fmt.Errorf("CreateRestoreRequest: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // rollback after a successful commit is a no-op

	if _, err := tx.Exec(`DELETE FROM mcp_restore_requests WHERE created_at < ?`, now-restoreRequestKeep); err != nil {
		return RestoreRequest{}, fmt.Errorf("CreateRestoreRequest prune: %w", err)
	}
	var open int
	if err := tx.QueryRow(`SELECT count(*) FROM mcp_restore_requests WHERE key_id = ? AND state = ? AND expires_at > ?`,
		q.KeyID, RestoreRequestPending, now).Scan(&open); err != nil {
		return RestoreRequest{}, fmt.Errorf("CreateRestoreRequest count: %w", err)
	}
	if open >= RestoreRequestsPerKey {
		return RestoreRequest{}, ErrRestoreRequestLimit
	}
	q.ID = newID()
	q.State = RestoreRequestPending
	q.CreatedAt = now
	q.ExpiresAt = now + ttl
	_, err = tx.Exec(`INSERT INTO mcp_restore_requests (`+restoreRequestCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, '')`,
		q.ID, q.KeyID, q.KeyLabel, q.Domain, q.ItemID, q.ItemName, q.SnapshotID, q.Target, q.BackupFirst,
		q.State, q.CreatedAt, q.ExpiresAt)
	if err != nil {
		return RestoreRequest{}, fmt.Errorf("CreateRestoreRequest: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return RestoreRequest{}, fmt.Errorf("CreateRestoreRequest commit: %w", err)
	}
	return q, nil
}

// GetRestoreRequest returns one request in whatever state it is in.
func (r *Repo) GetRestoreRequest(id string) (RestoreRequest, error) {
	q, err := scanRestoreRequest(r.db.QueryRow(`SELECT `+restoreRequestCols+` FROM mcp_restore_requests WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return RestoreRequest{}, ErrRestoreRequestNotFound
	}
	if err != nil {
		return RestoreRequest{}, fmt.Errorf("GetRestoreRequest: %w", err)
	}
	return q, nil
}

// PendingRestoreRequests returns the requests still waiting for an answer at
// now, oldest first.
func (r *Repo) PendingRestoreRequests(now int64) ([]RestoreRequest, error) {
	rows, err := r.db.Query(`SELECT `+restoreRequestCols+` FROM mcp_restore_requests
		WHERE state = ? AND expires_at > ? ORDER BY created_at, id`, RestoreRequestPending, now)
	if err != nil {
		return nil, fmt.Errorf("PendingRestoreRequests: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite

	var out []RestoreRequest
	for rows.Next() {
		q, err := scanRestoreRequest(rows)
		if err != nil {
			return nil, fmt.Errorf("PendingRestoreRequests: %w", err)
		}
		out = append(out, q)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("PendingRestoreRequests: %w", err)
	}
	return out, nil
}

// DecideRestoreRequest moves a pending request that has not expired to state
// in one statement, so two answers at once cannot both win.
func (r *Repo) DecideRestoreRequest(id, state, by string, now int64) (RestoreRequest, error) {
	res, err := r.db.Exec(`UPDATE mcp_restore_requests SET state = ?, decided_at = ?, decided_by = ?
		WHERE id = ? AND state = ? AND expires_at > ?`, state, now, by, id, RestoreRequestPending, now)
	if err != nil {
		return RestoreRequest{}, fmt.Errorf("DecideRestoreRequest: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 1 {
		return r.GetRestoreRequest(id)
	}
	q, err := r.GetRestoreRequest(id)
	if err != nil {
		return RestoreRequest{}, err
	}
	if q.State != RestoreRequestPending {
		return RestoreRequest{}, ErrRestoreRequestSettled
	}
	return RestoreRequest{}, ErrRestoreRequestExpired
}

// withdrawPendingRequests withdraws the unanswered requests of the keys that
// match where, which is a condition on mcp_keys.id.
func withdrawPendingRequests(tx *sql.Tx, now int64, where string, args ...any) error {
	// where is a fixed condition written by the callers, values go in args.
	//nolint:gosec // G202
	_, err := tx.Exec(`UPDATE mcp_restore_requests SET state = ?, decided_at = ?
		WHERE state = ? AND key_id IN (SELECT id FROM mcp_keys WHERE `+where+`)`,
		append([]any{RestoreRequestWithdrawn, now, RestoreRequestPending}, args...)...)
	return err
}

// ReopenRestoreRequest puts an approved request back to pending, for an
// approval whose restore could not start.
func (r *Repo) ReopenRestoreRequest(id string) error {
	_, err := r.db.Exec(`UPDATE mcp_restore_requests SET state = ?, decided_at = 0, decided_by = ''
		WHERE id = ? AND state = ?`, RestoreRequestPending, id, RestoreRequestApproved)
	if err != nil {
		return fmt.Errorf("ReopenRestoreRequest: %w", err)
	}
	return nil
}

// RestoreRunOf returns the restore run a key started on a target at or after
// since, the first one if there are several, or nil when none has begun.
func (r *Repo) RestoreRunOf(targetID, keyID string, since int64) (*Run, error) {
	run, err := scanRun(r.db.QueryRow(`SELECT `+runCols+` FROM runs
		WHERE target_id = ? AND kind = 'restore' AND started_via_key = ? AND started_at >= ?
		ORDER BY started_at, rowid LIMIT 1`, targetID, keyID, since))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("RestoreRunOf: %w", err)
	}
	return &run, nil
}
