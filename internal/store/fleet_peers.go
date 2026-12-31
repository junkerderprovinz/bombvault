package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// FleetPeer is another BombVault instance whose protection status this one
// shows on the Fleet page. The LastPoll fields cache the peer's latest answer
// so the page renders without a live round trip.
type FleetPeer struct {
	ID string
	// MemberID is the peer's instance id in the pairing group. It is empty on
	// a row from before pairing, which has to be paired again to be polled.
	MemberID string
	Name     string
	// URL is where a peer from before pairing was polled. It is only shown.
	URL     string
	Enabled bool
	// LastPollAt is the Unix time of the last poll attempt (0 = never polled).
	LastPollAt int64
	// LastPollOK is the last poll's verdict. Valid=false means never polled.
	LastPollOK sql.NullBool
	// LastPollError is the last poll's scrubbed error ('' on success/never).
	LastPollError string
	// LastPollInstanceName is the name the peer reported about itself.
	LastPollInstanceName string
	// LastPollVersion is the peer's reported BombVault version.
	LastPollVersion string
	// LastPollDomainsJSON is the peer's DomainStatusEntry[] response as
	// received. The store treats it as an opaque string.
	LastPollDomainsJSON string
	CreatedAt           int64
	SortOrder           int
	// Kind is what the member said it is: empty for a BombVault instance,
	// "android" for the app, which has no scorecard to poll.
	Kind string
	// MemberURL is where the member last said it takes direct calls.
	MemberURL string
	// LastSeen is the Unix time the member was last in reach, kept to within
	// a minute; 0 on a row from before it was kept.
	LastSeen int64
}

// NeedsPairing reports whether the row predates pairing and has no member to
// poll.
func (p FleetPeer) NeedsPairing() bool { return p.MemberID == "" }

const fleetPeerCols = `id, member_id, name, url, enabled, last_poll_at, last_poll_ok, last_poll_error,
	last_poll_instance_name, last_poll_version, last_poll_domains_json, created_at, sort_order, kind, member_url, last_seen`

// seenStep is how far a member's last-seen time may lag behind before it is
// written again, so a page polling the group does not write on every call.
const seenStep = 60

// CreateFleetPeer inserts a new fleet peer and returns the stored row. An
// empty ID is assigned and a zero CreatedAt is set to now.
func (r *Repo) CreateFleetPeer(p FleetPeer) (FleetPeer, error) {
	if p.ID == "" {
		p.ID = newID()
	}
	if p.CreatedAt == 0 {
		p.CreatedAt = time.Now().Unix()
	}
	_, err := r.db.Exec(`
		INSERT INTO fleet_peers (`+fleetPeerCols+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.MemberID, p.Name, p.URL, boolInt(p.Enabled), p.LastPollAt, nullBool(p.LastPollOK), p.LastPollError,
		p.LastPollInstanceName, p.LastPollVersion, p.LastPollDomainsJSON, p.CreatedAt, p.SortOrder, p.Kind, p.MemberURL, p.LastSeen,
	)
	if err != nil {
		return FleetPeer{}, fmt.Errorf("CreateFleetPeer: %w", err)
	}
	return p, nil
}

// UpdateFleetPeer updates the editable columns of the fleet peer p.ID.
// Updating a missing id affects no rows and is not an error.
func (r *Repo) UpdateFleetPeer(p FleetPeer) error {
	_, err := r.db.Exec(`
		UPDATE fleet_peers SET
		  member_id  = ?,
		  name       = ?,
		  url        = ?,
		  enabled    = ?,
		  sort_order = ?,
		  kind       = ?
		WHERE id = ?`,
		p.MemberID, p.Name, p.URL, boolInt(p.Enabled), p.SortOrder, p.Kind, p.ID,
	)
	if err != nil {
		return fmt.Errorf("UpdateFleetPeer: %w", err)
	}
	return nil
}

// UpdateFleetPeerPollResult writes only the last-poll columns of the peer with
// the given id, so the scheduled poll and the poll-now endpoint can store a
// result without rewriting the whole row. Updating a missing id affects no
// rows and is not an error.
func (r *Repo) UpdateFleetPeerPollResult(id string, at int64, ok sql.NullBool, pollErr, instanceName, version, domainsJSON string) error {
	_, err := r.db.Exec(`
		UPDATE fleet_peers SET
		  last_poll_at            = ?,
		  last_poll_ok            = ?,
		  last_poll_error         = ?,
		  last_poll_instance_name = ?,
		  last_poll_version       = ?,
		  last_poll_domains_json  = ?
		WHERE id = ?`,
		at, nullBool(ok), pollErr, instanceName, version, domainsJSON, id,
	)
	if err != nil {
		return fmt.Errorf("UpdateFleetPeerPollResult: %w", err)
	}
	return nil
}

// ListFleetPeers returns all fleet peers ordered by sort_order, then
// created_at.
func (r *Repo) ListFleetPeers() ([]FleetPeer, error) {
	rows, err := r.db.Query(`SELECT ` + fleetPeerCols + ` FROM fleet_peers ORDER BY sort_order, created_at`)
	if err != nil {
		return nil, fmt.Errorf("ListFleetPeers: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite

	var out []FleetPeer
	for rows.Next() {
		p, err := scanFleetPeer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetFleetPeer returns the fleet peer with the given id. The bool is false
// (with a zero FleetPeer) when no such row exists.
func (r *Repo) GetFleetPeer(id string) (FleetPeer, bool, error) {
	row := r.db.QueryRow(`SELECT `+fleetPeerCols+` FROM fleet_peers WHERE id = ?`, id)
	p, err := scanFleetPeer(row)
	if errors.Is(err, sql.ErrNoRows) {
		return FleetPeer{}, false, nil
	}
	if err != nil {
		return FleetPeer{}, false, err
	}
	return p, true, nil
}

// DeleteFleetPeer removes the fleet peer with the given id. It is a no-op (no
// error) if the row does not exist.
func (r *Repo) DeleteFleetPeer(id string) error {
	if _, err := r.db.Exec(`DELETE FROM fleet_peers WHERE id = ?`, id); err != nil {
		return fmt.Errorf("DeleteFleetPeer: %w", err)
	}
	return nil
}

// SetFleetPeerMemberURL keeps url as where the member last said it takes
// direct calls.
func (r *Repo) SetFleetPeerMemberURL(memberID, url string) error {
	if _, err := r.db.Exec(`UPDATE fleet_peers SET member_url = ? WHERE member_id = ? AND member_id != '' AND member_url != ?`, url, memberID, url); err != nil {
		return fmt.Errorf("SetFleetPeerMemberURL: %w", err)
	}
	return nil
}

// MarkFleetPeerSeen records at as when the member was last in reach, unless
// its row says so to within seenStep already.
func (r *Repo) MarkFleetPeerSeen(memberID string, at int64) error {
	if _, err := r.db.Exec(`UPDATE fleet_peers SET last_seen = ? WHERE member_id = ? AND member_id != '' AND last_seen <= ?`,
		at, memberID, at-seenStep); err != nil {
		return fmt.Errorf("MarkFleetPeerSeen: %w", err)
	}
	return nil
}

// DropMemberFleetPeers removes the rows of group members, the one of memberID
// or, with an empty memberID, every one. A row from before pairing that a
// member took over keeps its address and waits for pairing again, as it did
// before. Rows nobody paired are left alone.
func (r *Repo) DropMemberFleetPeers(memberID string) error {
	err := r.inTx(func(tx *sql.Tx) error {
		match := `member_id != '' AND (? = '' OR member_id = ?)`
		if _, err := tx.Exec(`UPDATE fleet_peers SET member_id = '', kind = '', member_url = '' WHERE url != '' AND `+match, memberID, memberID); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM phone_plans WHERE ? = '' OR member_id = ?`, memberID, memberID); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM fleet_peers WHERE `+match, memberID, memberID)
		return err
	})
	if err != nil {
		return fmt.Errorf("DropMemberFleetPeers: %w", err)
	}
	return nil
}

func scanFleetPeer(s scanner) (FleetPeer, error) {
	var p FleetPeer
	var enabled int
	err := s.Scan(
		&p.ID, &p.MemberID, &p.Name, &p.URL, &enabled, &p.LastPollAt, &p.LastPollOK, &p.LastPollError,
		&p.LastPollInstanceName, &p.LastPollVersion, &p.LastPollDomainsJSON, &p.CreatedAt, &p.SortOrder, &p.Kind, &p.MemberURL, &p.LastSeen,
	)
	if err != nil {
		return FleetPeer{}, fmt.Errorf("scanFleetPeer: %w", err)
	}
	p.Enabled = enabled != 0
	return p, nil
}
