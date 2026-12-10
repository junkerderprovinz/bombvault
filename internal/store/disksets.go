package store

import (
	"encoding/json"
	"fmt"
	"time"
)

// DisksDomain is the section whole-disk images belong to.
const DisksDomain = "disks"

// How a disk set images a disk with Linux on it.
const (
	DiskModeFiles = "files"
	DiskModeBlock = "block"
)

// DiskRef is one disk of a set, known by its serial and its partition table's
// GUID; Model and Size help a person tell it apart.
type DiskRef struct {
	ID     string `json:"id"`
	Serial string `json:"serial"`
	GUID   string `json:"guid"`
	Model  string `json:"model"`
	Size   int64  `json:"size"`
}

// DiskSet is a named set of whole disks backed up as images together.
type DiskSet struct {
	ID    string
	Name  string
	Disks []DiskRef
	// Mode is DiskModeFiles or DiskModeBlock for the disks with Linux.
	Mode string
	// Target is the storage location the images go to.
	Target string
	// Keep holds how many images stay: the newest, then per day, week, month
	// and year, as restic's forget counts them.
	Keep [5]int
	// Schedule is a cadence in the schedule grammar; "off" takes the set out.
	Schedule string
	// NoTPM prepares a restored Windows to start on a computer without TPM 2.0.
	NoTPM bool
	// DrillDays is how many days pass between checks of the newest image;
	// zero leaves them to a person.
	DrillDays int
	Enabled   bool
	CreatedAt int64
}

const diskSetColumns = `id, name, disks, mode, target, keep, schedule, no_tpm, drill_days, enabled, created_at`

// CreateDiskSet stores a new disk set and returns it with its ID and creation
// time. Names are unique.
func (r *Repo) CreateDiskSet(d DiskSet) (DiskSet, error) {
	if d.ID == "" {
		d.ID = newID()
	}
	if d.CreatedAt == 0 {
		d.CreatedAt = time.Now().Unix()
	}
	if d.Disks == nil {
		d.Disks = []DiskRef{}
	}
	disks, keep, err := diskSetJSON(d)
	if err != nil {
		return DiskSet{}, fmt.Errorf("CreateDiskSet: %w", err)
	}
	_, err = r.db.Exec(`INSERT INTO disk_sets (`+diskSetColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		d.ID, d.Name, disks, d.Mode, d.Target, keep, d.Schedule, boolInt(d.NoTPM), d.DrillDays, boolInt(d.Enabled), d.CreatedAt)
	if err != nil {
		return DiskSet{}, fmt.Errorf("CreateDiskSet: %w", err)
	}
	return d, nil
}

// UpdateDiskSet writes every field of the set with d.ID but its creation time.
func (r *Repo) UpdateDiskSet(d DiskSet) error {
	if d.Disks == nil {
		d.Disks = []DiskRef{}
	}
	disks, keep, err := diskSetJSON(d)
	if err != nil {
		return fmt.Errorf("UpdateDiskSet: %w", err)
	}
	res, err := r.db.Exec(`UPDATE disk_sets SET name = ?, disks = ?, mode = ?, target = ?, keep = ?, schedule = ?, no_tpm = ?, drill_days = ?, enabled = ?
		WHERE id = ?`, d.Name, disks, d.Mode, d.Target, keep, d.Schedule, boolInt(d.NoTPM), d.DrillDays, boolInt(d.Enabled), d.ID)
	if err != nil {
		return fmt.Errorf("UpdateDiskSet: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("UpdateDiskSet: disk set %q not found", d.ID)
	}
	return nil
}

// ListDiskSets returns every disk set by name.
func (r *Repo) ListDiskSets() ([]DiskSet, error) {
	rows, err := r.db.Query(`SELECT ` + diskSetColumns + ` FROM disk_sets ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("ListDiskSets: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite
	var out []DiskSet
	for rows.Next() {
		d, err := scanDiskSet(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// GetDiskSet returns the disk set with id.
func (r *Repo) GetDiskSet(id string) (DiskSet, error) {
	return scanDiskSet(r.db.QueryRow(`SELECT `+diskSetColumns+` FROM disk_sets WHERE id = ?`, id))
}

// DeleteDiskSet removes a disk set with its runs and drills. The images stay
// in the repository.
func (r *Repo) DeleteDiskSet(id string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("DeleteDiskSet: %w", err)
	}
	for _, q := range []string{
		`DELETE FROM runs WHERE target_id = ?`,
		`DELETE FROM restore_drills WHERE domain = '` + DisksDomain + `' AND source = ?`,
		`DELETE FROM disk_sets WHERE id = ?`,
	} {
		if _, err := tx.Exec(q, id); err != nil {
			tx.Rollback() //nolint:errcheck,gosec // the first error is the one to report
			return fmt.Errorf("DeleteDiskSet: %w", err)
		}
	}
	return tx.Commit()
}

func diskSetJSON(d DiskSet) (string, string, error) {
	disks, err := json.Marshal(d.Disks)
	if err != nil {
		return "", "", err
	}
	keep, err := json.Marshal(d.Keep)
	if err != nil {
		return "", "", err
	}
	return string(disks), string(keep), nil
}

func scanDiskSet(s scanner) (DiskSet, error) {
	var d DiskSet
	var disks, keep string
	var noTPM, enabled int
	if err := s.Scan(&d.ID, &d.Name, &disks, &d.Mode, &d.Target, &keep, &d.Schedule, &noTPM, &d.DrillDays, &enabled, &d.CreatedAt); err != nil {
		return DiskSet{}, fmt.Errorf("scanDiskSet: %w", err)
	}
	if err := json.Unmarshal([]byte(disks), &d.Disks); err != nil {
		return DiskSet{}, fmt.Errorf("scanDiskSet disks: %w", err)
	}
	if err := json.Unmarshal([]byte(keep), &d.Keep); err != nil {
		return DiskSet{}, fmt.Errorf("scanDiskSet keep: %w", err)
	}
	d.NoTPM, d.Enabled = noTPM != 0, enabled != 0
	return d, nil
}
