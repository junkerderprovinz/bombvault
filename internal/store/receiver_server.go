package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ReceiverServer is the append-only rest-server BombVault set up on this host
// for group members to copy their off-site backups to. There is at most one.
type ReceiverServer struct {
	ContainerName string
	// Folder is the data folder relative to the host data mount, as it was
	// picked; HostPath is the same folder as Docker on the host sees it.
	Folder   string
	HostPath string
	Port     int
	User     string
	// PasswordEnc is the server's login password sealed with this instance's
	// key (internal/secret). It is never logged or returned in the clear
	// outside the group.
	PasswordEnc []byte
	// Host is the address a person set for members to reach the server at,
	// empty when the check finds it.
	Host      string
	CreatedAt int64
	// Check is the last append-only check: "protected", "unprotected",
	// "inconclusive", or empty before the first one.
	Check       string
	CheckDetail string
	CheckedAt   int64
	// ReachedHost is the host the last check that reached the server found it
	// at, which members get while Host is empty.
	ReachedHost string
	// NodeURL is where nodes reach the server from outside, and NodeCAPEM
	// the certificate they trust it by, empty for one the system trusts.
	NodeURL   string
	NodeCAPEM string
}

const receiverServerCols = `container_name, folder, host_path, port, rest_user, password_enc, host, created_at, check_verdict, check_detail, checked_at, reached_host, node_url, node_ca_pem`

// GetReceiverServer returns the receiving server, and false when none is set
// up.
func (r *Repo) GetReceiverServer() (ReceiverServer, bool, error) {
	var s ReceiverServer
	err := r.db.QueryRow(`SELECT `+receiverServerCols+` FROM receiver_server WHERE id = 1`).Scan(
		&s.ContainerName, &s.Folder, &s.HostPath, &s.Port, &s.User, &s.PasswordEnc, &s.Host,
		&s.CreatedAt, &s.Check, &s.CheckDetail, &s.CheckedAt, &s.ReachedHost, &s.NodeURL, &s.NodeCAPEM,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return ReceiverServer{}, false, nil
	}
	if err != nil {
		return ReceiverServer{}, false, fmt.Errorf("GetReceiverServer: %w", err)
	}
	return s, true, nil
}

// SaveReceiverServer replaces the receiving server with s. A zero CreatedAt
// becomes now.
func (r *Repo) SaveReceiverServer(s ReceiverServer) error {
	if s.CreatedAt == 0 {
		s.CreatedAt = time.Now().Unix()
	}
	if s.PasswordEnc == nil {
		s.PasswordEnc = []byte{}
	}
	_, err := r.db.Exec(`INSERT OR REPLACE INTO receiver_server (id, `+receiverServerCols+`)
		VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.ContainerName, s.Folder, s.HostPath, s.Port, s.User, s.PasswordEnc, s.Host,
		s.CreatedAt, s.Check, s.CheckDetail, s.CheckedAt, s.ReachedHost, s.NodeURL, s.NodeCAPEM,
	)
	if err != nil {
		return fmt.Errorf("SaveReceiverServer: %w", err)
	}
	return nil
}

// RecordReceiverServerCheck stores the outcome of an append-only check and the
// host it reached the server at.
func (r *Repo) RecordReceiverServerCheck(verdict, detail, reachedHost string) error {
	_, err := r.db.Exec(`UPDATE receiver_server SET check_verdict = ?, check_detail = ?, checked_at = ?, reached_host = ? WHERE id = 1`,
		verdict, detail, time.Now().Unix(), reachedHost)
	if err != nil {
		return fmt.Errorf("RecordReceiverServerCheck: %w", err)
	}
	return nil
}

// SetReceiverServerHost stores the address members reach the server at, empty
// to leave that to the check.
func (r *Repo) SetReceiverServerHost(host string) error {
	if _, err := r.db.Exec(`UPDATE receiver_server SET host = ? WHERE id = 1`, host); err != nil {
		return fmt.Errorf("SetReceiverServerHost: %w", err)
	}
	return nil
}

// SetReceiverNodeAddress stores where nodes reach the server and the
// certificate they trust it by.
func (r *Repo) SetReceiverNodeAddress(url, caPEM string) error {
	if _, err := r.db.Exec(`UPDATE receiver_server SET node_url = ?, node_ca_pem = ? WHERE id = 1`, url, caPEM); err != nil {
		return fmt.Errorf("SetReceiverNodeAddress: %w", err)
	}
	return nil
}

// DeleteReceiverServer forgets the receiving server and takes back the logins
// it handed out. Its container and data are left alone.
func (r *Repo) DeleteReceiverServer() error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("DeleteReceiverServer: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	if _, err := tx.Exec(`DELETE FROM receiver_server WHERE id = 1`); err != nil {
		return fmt.Errorf("DeleteReceiverServer: %w", err)
	}
	if _, err := tx.Exec(`UPDATE receiver_logins SET password_enc = x'', revoked_at = ? WHERE revoked_at = 0`, time.Now().Unix()); err != nil {
		return fmt.Errorf("DeleteReceiverServer: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("DeleteReceiverServer: %w", err)
	}
	return nil
}

// ReceiverLogin is the login a group member, or a node of this instance, got
// on the receiving server.
type ReceiverLogin struct {
	// MemberID is the member's id, or the node's for a login ForNode.
	MemberID   string
	MemberName string
	User       string
	// PasswordEnc is sealed with this instance's key, like the server's own.
	PasswordEnc []byte
	CreatedAt   int64
	ForNode     bool
}

const receiverLoginCols = `member_id, member_name, rest_user, password_enc, created_at, for_node`

func scanReceiverLogin(row interface{ Scan(...any) error }) (ReceiverLogin, error) {
	var l ReceiverLogin
	var forNode int
	err := row.Scan(&l.MemberID, &l.MemberName, &l.User, &l.PasswordEnc, &l.CreatedAt, &forNode)
	l.ForNode = forNode != 0
	return l, err
}

// ListReceiverLogins returns every member's login, oldest first.
func (r *Repo) ListReceiverLogins() ([]ReceiverLogin, error) {
	rows, err := r.db.Query(`SELECT ` + receiverLoginCols + ` FROM receiver_logins WHERE revoked_at = 0 ORDER BY created_at, member_id`)
	if err != nil {
		return nil, fmt.Errorf("ListReceiverLogins: %w", err)
	}
	defer rows.Close() //nolint:errcheck // read-only rows
	var out []ReceiverLogin
	for rows.Next() {
		l, err := scanReceiverLogin(rows)
		if err != nil {
			return nil, fmt.Errorf("ListReceiverLogins: %w", err)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// GetReceiverLogin returns the login of memberID, and false when it has none.
func (r *Repo) GetReceiverLogin(memberID string) (ReceiverLogin, bool, error) {
	l, err := scanReceiverLogin(r.db.QueryRow(`SELECT `+receiverLoginCols+` FROM receiver_logins WHERE member_id = ? AND revoked_at = 0`, memberID))
	if errors.Is(err, sql.ErrNoRows) {
		return ReceiverLogin{}, false, nil
	}
	if err != nil {
		return ReceiverLogin{}, false, fmt.Errorf("GetReceiverLogin: %w", err)
	}
	return l, true, nil
}

// CreateReceiverLogin stores a new login, in place of one the member had
// before. A zero CreatedAt becomes now.
func (r *Repo) CreateReceiverLogin(l ReceiverLogin) error {
	if l.CreatedAt == 0 {
		l.CreatedAt = time.Now().Unix()
	}
	if l.PasswordEnc == nil {
		l.PasswordEnc = []byte{}
	}
	_, err := r.db.Exec(`INSERT INTO receiver_logins (`+receiverLoginCols+`) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (member_id) DO UPDATE SET member_name = excluded.member_name, rest_user = excluded.rest_user,
			password_enc = excluded.password_enc, created_at = excluded.created_at, for_node = excluded.for_node, revoked_at = 0`,
		l.MemberID, l.MemberName, l.User, l.PasswordEnc, l.CreatedAt, boolInt(l.ForNode))
	if err != nil {
		return fmt.Errorf("CreateReceiverLogin: %w", err)
	}
	return nil
}

// RenameReceiverLogin records a new name for the login of memberID.
func (r *Repo) RenameReceiverLogin(memberID, name string) error {
	if _, err := r.db.Exec(`UPDATE receiver_logins SET member_name = ? WHERE member_id = ?`, name, memberID); err != nil {
		return fmt.Errorf("RenameReceiverLogin: %w", err)
	}
	return nil
}

// RevokeReceiverLogin takes the login of memberID back. Its user stays
// reserved, because the member's backups are in the folder of that name.
func (r *Repo) RevokeReceiverLogin(memberID string) error {
	if _, err := r.db.Exec(`UPDATE receiver_logins SET password_enc = x'', revoked_at = ? WHERE member_id = ? AND revoked_at = 0`,
		time.Now().Unix(), memberID); err != nil {
		return fmt.Errorf("RevokeReceiverLogin: %w", err)
	}
	return nil
}

// ReceiverUsers maps the id of every member that ever got a login to its user.
func (r *Repo) ReceiverUsers() (map[string]string, error) {
	rows, err := r.db.Query(`SELECT member_id, rest_user FROM receiver_logins`)
	if err != nil {
		return nil, fmt.Errorf("ReceiverUsers: %w", err)
	}
	defer rows.Close() //nolint:errcheck // read-only rows
	out := map[string]string{}
	for rows.Next() {
		var id, user string
		if err := rows.Scan(&id, &user); err != nil {
			return nil, fmt.Errorf("ReceiverUsers: %w", err)
		}
		out[id] = user
	}
	return out, rows.Err()
}
