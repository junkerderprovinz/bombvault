package store

import (
	"database/sql"
	"errors"
	"fmt"
)

// PhonePlan is what a phone of the group last reported about its backups and
// the change of them that waits for it. Report, Wanted and Outcome are JSON,
// the last two empty while there is none.
type PhonePlan struct {
	MemberID   string
	Report     string
	ReportedAt int64
	Wanted     string
	Outcome    string
}

const phonePlanQuery = `SELECT member_id, report, reported_at, wanted, outcome FROM phone_plans WHERE member_id = ?`

func scanPhonePlan(row *sql.Row) (p PhonePlan, found bool, err error) {
	err = row.Scan(&p.MemberID, &p.Report, &p.ReportedAt, &p.Wanted, &p.Outcome)
	if errors.Is(err, sql.ErrNoRows) {
		return PhonePlan{}, false, nil
	}
	return p, err == nil, err
}

// PhonePlan returns the plan of the phone memberID.
func (r *Repo) PhonePlan(memberID string) (PhonePlan, bool, error) {
	p, found, err := scanPhonePlan(r.db.QueryRow(phonePlanQuery, memberID))
	if err != nil {
		return PhonePlan{}, false, fmt.Errorf("PhonePlan: %w", err)
	}
	return p, found, nil
}

// MutatePhonePlan changes the plan of the phone memberID, an empty one where
// it has none, and keeps it as it was when change fails.
func (r *Repo) MutatePhonePlan(memberID string, change func(*PhonePlan) error) error {
	err := r.inTx(func(tx *sql.Tx) error {
		p, _, err := scanPhonePlan(tx.QueryRow(phonePlanQuery, memberID))
		if err != nil {
			return err
		}
		if err := change(&p); err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO phone_plans (member_id, report, reported_at, wanted, outcome) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (member_id) DO UPDATE SET report = excluded.report, reported_at = excluded.reported_at,
				wanted = excluded.wanted, outcome = excluded.outcome`,
			memberID, p.Report, p.ReportedAt, p.Wanted, p.Outcome)
		return err
	})
	if err != nil {
		return fmt.Errorf("MutatePhonePlan: %w", err)
	}
	return nil
}

// DropPhonePlan forgets what the phone memberID reported and the change that
// waits for it.
func (r *Repo) DropPhonePlan(memberID string) error {
	if _, err := r.db.Exec(`DELETE FROM phone_plans WHERE member_id = ?`, memberID); err != nil {
		return fmt.Errorf("DropPhonePlan: %w", err)
	}
	return nil
}
