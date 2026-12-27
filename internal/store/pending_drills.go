package store

import (
	"database/sql"
	"fmt"
)

// PendingDrill is a restore check that is still to do, kept so a restart in
// the middle of it does not lose it. A domain, source and kind wait only once.
type PendingDrill struct {
	Domain, Source, Kind string
	// Scheduled marks a check of the scheduled pass, apart from one started by
	// hand.
	Scheduled bool
	// Starts counts how often the check began without BombVault living to see
	// its end.
	Starts int
}

// QueueDrills adds checks behind the ones already waiting.
func (r *Repo) QueueDrills(drills []PendingDrill) error {
	err := r.inTx(func(tx *sql.Tx) error {
		for _, d := range drills {
			if _, err := tx.Exec(`
				INSERT INTO pending_drills (domain, source, kind, scheduled) VALUES (?, ?, ?, ?)
				ON CONFLICT (domain, source, kind) DO UPDATE SET scheduled = MAX(scheduled, excluded.scheduled)`,
				d.Domain, d.Source, d.Kind, boolInt(d.Scheduled)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("QueueDrills: %w", err)
	}
	return nil
}

// PendingDrills lists the checks that are still to do, in their order.
func (r *Repo) PendingDrills() ([]PendingDrill, error) {
	rows, err := r.db.Query(`SELECT domain, source, kind, scheduled, starts FROM pending_drills ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("PendingDrills: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite
	var out []PendingDrill
	for rows.Next() {
		var d PendingDrill
		if err := rows.Scan(&d.Domain, &d.Source, &d.Kind, &d.Scheduled, &d.Starts); err != nil {
			return nil, fmt.Errorf("PendingDrills: %w", err)
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("PendingDrills: %w", err)
	}
	return out, nil
}

// CountDrillStart notes that a waiting check begins.
func (r *Repo) CountDrillStart(d PendingDrill) error {
	return r.changePendingDrill("CountDrillStart", `UPDATE pending_drills SET starts = starts + 1`, d)
}

// ResetDrillStarts forgets the starts of a check BombVault was stopped in,
// which says nothing against the check.
func (r *Repo) ResetDrillStarts(d PendingDrill) error {
	return r.changePendingDrill("ResetDrillStarts", `UPDATE pending_drills SET starts = 0`, d)
}

// DropPendingDrill takes a check off the list.
func (r *Repo) DropPendingDrill(d PendingDrill) error {
	return r.changePendingDrill("DropPendingDrill", `DELETE FROM pending_drills`, d)
}

func (r *Repo) changePendingDrill(op, stmt string, d PendingDrill) error {
	if _, err := r.db.Exec(stmt+` WHERE domain = ? AND source = ? AND kind = ?`, d.Domain, d.Source, d.Kind); err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	return nil
}
