package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// Repair is the repair of the repositories one section writes to at one
// source, kept so it can go on after a restart.
type Repair struct {
	Domain, Source string
	Stage          string
	StartedAt      int64
	State          RepairState
}

// RepairState is what the steps of a repair hand on to each other.
type RepairState struct {
	Places []RepairPlace `json:"places"`
	// NotBackedUp names the entries that backup failed for.
	NotBackedUp []string `json:"notBackedUp,omitempty"`
	// Error is why the stage failed, and FailedAt the stage it happened in.
	Error    string `json:"error,omitempty"`
	FailedAt string `json:"failedAt,omitempty"`
}

// RepairPlace is one repository under repair.
type RepairPlace struct {
	Loc string `json:"loc"`
	// Packs and Snapshots are what the check found beyond reading.
	Packs     []string `json:"packs,omitempty"`
	Snapshots []string `json:"snapshots,omitempty"`
	// Shortened, Gone and Lost are what the last step takes out for good.
	Shortened int      `json:"shortened,omitempty"`
	Gone      int      `json:"gone,omitempty"`
	Lost      []string `json:"lost,omitempty"`
	LostMore  int      `json:"lostMore,omitempty"`
}

// SaveRepair stores the repair under its section and source.
func (r *Repo) SaveRepair(rep Repair) error {
	state, err := json.Marshal(rep.State)
	if err != nil {
		return fmt.Errorf("SaveRepair: %w", err)
	}
	if _, err := r.db.Exec(`INSERT INTO repairs (domain, source, stage, state, started_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (domain, source) DO UPDATE SET stage = excluded.stage, state = excluded.state, started_at = excluded.started_at`,
		rep.Domain, rep.Source, rep.Stage, string(state), rep.StartedAt); err != nil {
		return fmt.Errorf("SaveRepair: %w", err)
	}
	return nil
}

// Repair returns the repair of a section at a source, and false without one.
func (r *Repo) Repair(domain, source string) (Repair, bool, error) {
	row := r.db.QueryRow(`SELECT domain, source, stage, state, started_at FROM repairs WHERE domain = ? AND source = ?`, domain, source)
	rep, err := scanRepair(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Repair{}, false, nil
	}
	if err != nil {
		return Repair{}, false, fmt.Errorf("Repair: %w", err)
	}
	return rep, true, nil
}

// Repairs lists every repair, the oldest first.
func (r *Repo) Repairs() ([]Repair, error) {
	rows, err := r.db.Query(`SELECT domain, source, stage, state, started_at FROM repairs ORDER BY started_at, domain, source`)
	if err != nil {
		return nil, fmt.Errorf("Repairs: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite
	var out []Repair
	for rows.Next() {
		rep, err := scanRepair(rows)
		if err != nil {
			return nil, fmt.Errorf("Repairs: %w", err)
		}
		out = append(out, rep)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("Repairs: %w", err)
	}
	return out, nil
}

// DropRepair forgets a repair.
func (r *Repo) DropRepair(domain, source string) error {
	if _, err := r.db.Exec(`DELETE FROM repairs WHERE domain = ? AND source = ?`, domain, source); err != nil {
		return fmt.Errorf("DropRepair: %w", err)
	}
	return nil
}

func scanRepair(row interface{ Scan(...any) error }) (Repair, error) {
	var rep Repair
	var state string
	if err := row.Scan(&rep.Domain, &rep.Source, &rep.Stage, &state, &rep.StartedAt); err != nil {
		return Repair{}, err
	}
	if err := json.Unmarshal([]byte(state), &rep.State); err != nil {
		return Repair{}, err
	}
	return rep, nil
}
