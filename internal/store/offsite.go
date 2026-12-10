package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// TamperTest is one off-site tamper-test verdict for a domain, from an active
// probe of the far side's delete path. A refused delete shows that append-only
// is enforced and not just configured.
type TamperTest struct {
	Domain    string `json:"domain"`
	At        int64  `json:"at"`        // unix seconds the test ran
	Protected bool   `json:"protected"` // true when the delete was refused
	Detail    string `json:"detail"`    // scrubbed status/error; empty when protected
}

// RecordTamperTest records a tamper-test verdict for a domain, stamped now.
func (r *Repo) RecordTamperTest(domain string, protected bool, detail string) error {
	_, err := r.db.Exec(`
		INSERT INTO tamper_tests (domain, at, protected, detail)
		VALUES (?, ?, ?, ?)`,
		domain, time.Now().Unix(), boolInt(protected), detail,
	)
	if err != nil {
		return fmt.Errorf("RecordTamperTest: %w", err)
	}
	return nil
}

// RecordTamperTestForTarget is RecordTamperTest attributed to one off-site
// target. An empty targetID, as for a single target synthesized from Settings,
// leaves offsite_target_id at its default.
func (r *Repo) RecordTamperTestForTarget(domain, targetID string, protected bool, detail string) error {
	if targetID == "" {
		return r.RecordTamperTest(domain, protected, detail)
	}
	_, err := r.db.Exec(`
		INSERT INTO tamper_tests (domain, at, protected, detail, offsite_target_id)
		VALUES (?, ?, ?, ?, ?)`,
		domain, time.Now().Unix(), boolInt(protected), detail, targetID,
	)
	if err != nil {
		return fmt.Errorf("RecordTamperTestForTarget: %w", err)
	}
	return nil
}

// LatestTamperTest returns the most recent tamper test for a domain, or false
// when none exists. Tests within the same second are ordered by insertion.
func (r *Repo) LatestTamperTest(domain string) (TamperTest, bool, error) {
	row := r.db.QueryRow(`
		SELECT domain, at, protected, detail
		FROM tamper_tests
		WHERE domain = ?
		ORDER BY at DESC, rowid DESC
		LIMIT 1`, domain)
	var tt TamperTest
	var protected int
	err := row.Scan(&tt.Domain, &tt.At, &protected, &tt.Detail)
	if errors.Is(err, sql.ErrNoRows) {
		return TamperTest{}, false, nil
	}
	if err != nil {
		return TamperTest{}, false, fmt.Errorf("LatestTamperTest: %w", err)
	}
	tt.Protected = protected != 0
	return tt, true, nil
}

// LatestTamperTestForTarget is LatestTamperTest scoped to one off-site target.
// An empty targetID falls back to LatestTamperTest, which suits a single-target
// install whose rows carry no target id.
func (r *Repo) LatestTamperTestForTarget(domain, targetID string) (TamperTest, bool, error) {
	if targetID == "" {
		return r.LatestTamperTest(domain)
	}
	row := r.db.QueryRow(`
		SELECT domain, at, protected, detail
		FROM tamper_tests
		WHERE domain = ? AND offsite_target_id = ?
		ORDER BY at DESC, rowid DESC
		LIMIT 1`, domain, targetID)
	var tt TamperTest
	var protected int
	err := row.Scan(&tt.Domain, &tt.At, &protected, &tt.Detail)
	if errors.Is(err, sql.ErrNoRows) {
		return TamperTest{}, false, nil
	}
	if err != nil {
		return TamperTest{}, false, fmt.Errorf("LatestTamperTestForTarget: %w", err)
	}
	tt.Protected = protected != 0
	return tt, true, nil
}

// OffsiteRun is one off-site replication run (restic copy) for a domain. Live
// progress goes out over SSE and is not stored.
type OffsiteRun struct {
	Domain     string `json:"domain"`
	StartedAt  int64  `json:"startedAt"`  // unix seconds
	FinishedAt int64  `json:"finishedAt"` // unix seconds; 0 while running
	OK         bool   `json:"ok"`
	Error      string `json:"error"` // scrubbed; empty on success
	// Deferred is a copy that waited for the owner of a shared repository
	// to finish its prune. It copied nothing and failed at nothing.
	Deferred bool `json:"deferred,omitempty"`
}

// RecordOffsiteRun records the start of an off-site replication run and returns
// its rowid for FinishOffsiteRun. It leaves out offsite_target_id so it also
// works on a schema older than that column.
func (r *Repo) RecordOffsiteRun(domain string, startedAt int64) (int64, error) {
	res, err := r.db.Exec(`
		INSERT INTO offsite_runs (domain, started_at)
		VALUES (?, ?)`,
		domain, startedAt,
	)
	if err != nil {
		return 0, fmt.Errorf("RecordOffsiteRun: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("RecordOffsiteRun: rowid: %w", err)
	}
	return id, nil
}

// RecordOffsiteRunForTarget is RecordOffsiteRun attributed to one off-site
// target. An empty targetID, as for a single target synthesized from Settings,
// leaves offsite_target_id at its default.
func (r *Repo) RecordOffsiteRunForTarget(domain, targetID string, startedAt int64) (int64, error) {
	if targetID == "" {
		return r.RecordOffsiteRun(domain, startedAt)
	}
	res, err := r.db.Exec(`
		INSERT INTO offsite_runs (domain, started_at, offsite_target_id)
		VALUES (?, ?, ?)`,
		domain, startedAt, targetID,
	)
	if err != nil {
		return 0, fmt.Errorf("RecordOffsiteRun: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("RecordOffsiteRun: rowid: %w", err)
	}
	return id, nil
}

// FinishOffsiteRun stamps the finish time and outcome of a replication run.
// errText must already be scrubbed.
func (r *Repo) FinishOffsiteRun(id int64, ok bool, errText string) error {
	_, err := r.db.Exec(`
		UPDATE offsite_runs SET finished_at = ?, ok = ?, error = ?
		WHERE rowid = ?`,
		time.Now().Unix(), boolInt(ok), errText, id,
	)
	if err != nil {
		return fmt.Errorf("FinishOffsiteRun: %w", err)
	}
	return nil
}

// DeferOffsiteRun finishes a replication run that copied nothing because the
// owner of the shared repository it goes to was pruning there. Such a run
// counts neither as a copy that kept the target current nor as a failure.
func (r *Repo) DeferOffsiteRun(id int64, reason string) error {
	_, err := r.db.Exec(`
		UPDATE offsite_runs SET finished_at = ?, ok = 0, deferred = 1, error = ?
		WHERE rowid = ?`,
		time.Now().Unix(), reason, id,
	)
	if err != nil {
		return fmt.Errorf("DeferOffsiteRun: %w", err)
	}
	return nil
}

// ReasonCopyRulesUnreadable is the error of a run that copied nothing because the
// placement rules could not be read. It says nothing about the target.
const ReasonCopyRulesUnreadable = "copy rules could not be read"

// MarkOffsiteRunAgingOnly marks the newest run of a domain to a target that
// started at startedAt as one that only listed and aged it. The domain is
// part of the match because the settings-synthesized N=1 target shares the
// empty target id across every domain, and two of them can start in the
// same second.
func (r *Repo) MarkOffsiteRunAgingOnly(domain, targetID string, startedAt int64) error {
	res, err := r.db.Exec(`
		UPDATE offsite_runs SET aging_only = 1
		 WHERE rowid = (SELECT rowid FROM offsite_runs
		                 WHERE domain = ? AND offsite_target_id = ? AND started_at = ?
		                 ORDER BY rowid DESC LIMIT 1)`, domain, targetID, startedAt)
	if err != nil {
		return fmt.Errorf("MarkOffsiteRunAgingOnly: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("MarkOffsiteRunAgingOnly: no run to %s in %s started at %d", targetID, domain, startedAt)
	}
	return nil
}

// LatestOffsiteRun returns the most recently started replication run for a
// domain, running or not, or false when none exists.
func (r *Repo) LatestOffsiteRun(domain string) (OffsiteRun, bool, error) {
	return scanOffsiteRun(r.db.QueryRow(`
		SELECT domain, started_at, finished_at, ok, error, deferred
		FROM offsite_runs
		WHERE domain = ?
		ORDER BY started_at DESC, rowid DESC
		LIMIT 1`, domain))
}

// LatestOffsiteRunForTarget is LatestOffsiteRun scoped to one off-site target.
func (r *Repo) LatestOffsiteRunForTarget(domain, targetID string) (OffsiteRun, bool, error) {
	return scanOffsiteRun(r.db.QueryRow(`
		SELECT domain, started_at, finished_at, ok, error, deferred
		FROM offsite_runs
		WHERE domain = ? AND offsite_target_id = ?
		ORDER BY started_at DESC, rowid DESC
		LIMIT 1`, domain, targetID))
}

func scanOffsiteRun(row *sql.Row) (OffsiteRun, bool, error) {
	var run OffsiteRun
	var finished sql.NullInt64
	var ok int
	err := row.Scan(&run.Domain, &run.StartedAt, &finished, &ok, &run.Error, &run.Deferred)
	if errors.Is(err, sql.ErrNoRows) {
		return OffsiteRun{}, false, nil
	}
	if err != nil {
		return OffsiteRun{}, false, fmt.Errorf("LatestOffsiteRun: %w", err)
	}
	run.FinishedAt = finished.Int64
	run.OK = ok != 0
	return run, true, nil
}

// LatestSuccessfulOffsiteRun returns the most recently started successful
// replication run for a domain, or false when none has succeeded. Skipping
// newer failed runs lets the scorecard see a broken replication as stale.
func (r *Repo) LatestSuccessfulOffsiteRun(domain string) (OffsiteRun, bool, error) {
	row := r.db.QueryRow(`
		SELECT domain, started_at, finished_at, ok, error
		FROM offsite_runs
		WHERE domain = ? AND ok = 1 AND aging_only = 0
		ORDER BY started_at DESC, rowid DESC
		LIMIT 1`, domain)
	var run OffsiteRun
	var finished sql.NullInt64
	var ok int
	err := row.Scan(&run.Domain, &run.StartedAt, &finished, &ok, &run.Error)
	if errors.Is(err, sql.ErrNoRows) {
		return OffsiteRun{}, false, nil
	}
	if err != nil {
		return OffsiteRun{}, false, fmt.Errorf("LatestSuccessfulOffsiteRun: %w", err)
	}
	run.FinishedAt = finished.Int64
	run.OK = ok != 0
	return run, true, nil
}

// LatestSuccessfulOffsiteRunForTarget is LatestSuccessfulOffsiteRun scoped to
// one off-site target. An empty targetID falls back to the domain-wide query.
func (r *Repo) LatestSuccessfulOffsiteRunForTarget(domain, targetID string) (OffsiteRun, bool, error) {
	if targetID == "" {
		return r.LatestSuccessfulOffsiteRun(domain)
	}
	row := r.db.QueryRow(`
		SELECT domain, started_at, finished_at, ok, error
		FROM offsite_runs
		WHERE domain = ? AND ok = 1 AND aging_only = 0 AND offsite_target_id = ?
		ORDER BY started_at DESC, rowid DESC
		LIMIT 1`, domain, targetID)
	var run OffsiteRun
	var finished sql.NullInt64
	var ok int
	err := row.Scan(&run.Domain, &run.StartedAt, &finished, &ok, &run.Error)
	if errors.Is(err, sql.ErrNoRows) {
		return OffsiteRun{}, false, nil
	}
	if err != nil {
		return OffsiteRun{}, false, fmt.Errorf("LatestSuccessfulOffsiteRunForTarget: %w", err)
	}
	run.FinishedAt = finished.Int64
	run.OK = ok != 0
	return run, true, nil
}

// CopiesToTargets is when the last copy to any of the targets that kept it
// current began, and when the newest copy since then that waited began, 0 for
// none of either.
func (r *Repo) CopiesToTargets(targetIDs []string) (copied, deferred int64, err error) {
	if len(targetIDs) == 0 {
		return 0, 0, nil
	}
	args := make([]any, 0, 2*len(targetIDs))
	for range 2 {
		for _, id := range targetIDs {
			args = append(args, id)
		}
	}
	in := `(?` + strings.Repeat(", ?", len(targetIDs)-1) + `)`
	var c, d sql.NullInt64
	//nolint:gosec // G202: only "?" placeholders are concatenated; the ids travel as parameters.
	err = r.db.QueryRow(`
		SELECT ok.at, (SELECT MAX(started_at) FROM offsite_runs
		                WHERE deferred = 1 AND offsite_target_id IN `+in+` AND started_at > COALESCE(ok.at, 0))
		  FROM (SELECT MAX(started_at) AS at FROM offsite_runs
		         WHERE ok = 1 AND aging_only = 0 AND offsite_target_id IN `+in+`) ok`, args...).Scan(&c, &d)
	if err != nil {
		return 0, 0, fmt.Errorf("CopiesToTargets: %w", err)
	}
	return c.Int64, d.Int64, nil
}

// FirstOffsiteFailureAfter returns when the earliest finished, failed run to the
// target began after since and after its last successful run, or 0 when there is
// none. A run that failed because the copy rules could not be read says nothing
// about the target and is left out, and so is a deferred one.
func (r *Repo) FirstOffsiteFailureAfter(targetID string, since int64) (int64, error) {
	return r.firstOffsiteFailureAfter(targetID, since, "")
}

// FirstUnacknowledgedOffsiteFailureAfter is FirstOffsiteFailureAfter over the
// failed runs nobody has acknowledged.
func (r *Repo) FirstUnacknowledgedOffsiteFailureAfter(targetID string, since int64) (int64, error) {
	return r.firstOffsiteFailureAfter(targetID, since, " AND acknowledged = 0")
}

// LastOffsiteRunError is the error of the target's last finished run, "" when it
// worked or none ran.
func (r *Repo) LastOffsiteRunError(targetID string) (string, error) {
	var msg string
	err := r.db.QueryRow(`SELECT error FROM offsite_runs WHERE offsite_target_id = ? AND finished_at IS NOT NULL
		ORDER BY started_at DESC, rowid DESC LIMIT 1`, targetID).Scan(&msg)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("LastOffsiteRunError: %w", err)
	}
	return msg, nil
}

func (r *Repo) firstOffsiteFailureAfter(targetID string, since int64, also string) (int64, error) {
	var at sql.NullInt64
	//nolint:gosec // G202: also is one of the two fixed clauses above; every value travels as a parameter.
	err := r.db.QueryRow(`
		SELECT MIN(started_at) FROM offsite_runs
		 WHERE offsite_target_id = ? AND started_at > ?
		   AND started_at > (SELECT COALESCE(MAX(started_at), 0) FROM offsite_runs
		                      WHERE offsite_target_id = ? AND finished_at IS NOT NULL AND ok = 1)
		   AND finished_at IS NOT NULL AND ok = 0 AND deferred = 0 AND error <> ?`+also,
		targetID, since, targetID, ReasonCopyRulesUnreadable).Scan(&at)
	if err != nil {
		return 0, fmt.Errorf("FirstOffsiteFailureAfter: %w", err)
	}
	return at.Int64, nil
}

// AcknowledgeFailedCopies marks the failed copies to the given targets as
// acknowledged and returns how many runs that were. A copy that fails
// afterwards is a new run and counts again.
func (r *Repo) AcknowledgeFailedCopies(targetIDs []string) (int64, error) {
	if len(targetIDs) == 0 {
		return 0, nil
	}
	args := make([]any, len(targetIDs))
	for i, id := range targetIDs {
		args[i] = id
	}
	//nolint:gosec // G202: only "?" placeholders are concatenated; the ids travel as parameters.
	res, err := r.db.Exec(`UPDATE offsite_runs SET acknowledged = 1
		WHERE finished_at IS NOT NULL AND ok = 0 AND acknowledged = 0
		  AND offsite_target_id IN (?`+strings.Repeat(", ?", len(targetIDs)-1)+`)`, args...)
	if err != nil {
		return 0, fmt.Errorf("AcknowledgeFailedCopies: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// AcknowledgeAllFailedCopies acknowledges every failed copy not yet
// acknowledged and returns how many runs that were.
func (r *Repo) AcknowledgeAllFailedCopies() (int64, error) {
	res, err := r.db.Exec(`UPDATE offsite_runs SET acknowledged = 1
		WHERE finished_at IS NOT NULL AND ok = 0 AND acknowledged = 0`)
	if err != nil {
		return 0, fmt.Errorf("AcknowledgeAllFailedCopies: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}
