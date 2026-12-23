package store

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// ErrEmptyOffsiteRepo is returned by UpsertOffsiteTarget when the target has no
// repo location. An off-site DESTINATION with an empty repo is meaningless (it
// addresses nowhere) and would make offsiteRepoFor return "" for a domain that
// still has a target row, so it is rejected at the store boundary. The backfill
// migration only inserts rows for a non-empty off-site column, so it is unaffected.
var ErrEmptyOffsiteRepo = errors.New("off-site target repo must not be empty")

// OffsiteTarget is one off-site DESTINATION for a domain: a restic repo the
// domain's local backups are replicated to, plus that destination's own
// schedule/retention/limits/append-only settings. It is the plural successor to
// the single-repo-per-domain off-site columns on Settings.
//
// NOTE the naming trap: store.Target is a backup SOURCE (a container). This type
// (and its table offsite_targets / history column offsite_target_id) is the
// off-site DESTINATION and is unrelated to Target.
//
// Stage 1 is data-model-only: rows exist and are backfilled one-per-domain from
// the old Settings columns, but nothing in the live replication path consumes
// them yet (see primaryOffsiteTarget in internal/api). Do not rewire callers.
type OffsiteTarget struct {
	ID     string
	Domain string
	Name   string
	Repo   string
	// Role distinguishes what this row configures: "offsite" (the default — a
	// replication DESTINATION the domain's local backup is copied to) or
	// "primary" (issue #152: the domain's own primary backup path, resolved from
	// Settings.<Domain>Path, IS a remote restic repo — this row carries ONLY the
	// safety settings for it: LimitUpload/LimitDownload/Immutable/GrowthBudgetGB.
	// See internal/api's primaryRemoteTarget doc comment for the full contract).
	//
	// A "primary" row is NEVER a replication destination and is excluded from
	// every off-site-target query (OffsiteTargetsForDomain, ListOffsiteTargets)
	// so it can never be picked up by copyToOffsite / the multi-target replication
	// loop / the off-site CRUD UI — those all still see exactly the rows they saw
	// before this field existed. At most one "primary" row exists per domain.
	//
	// Reusing this struct/table (rather than a parallel schema) for the primary
	// case is deliberate: the shape needed — a repo location, bandwidth limits,
	// an append-only flag, a growth budget, a credential-set selector, an S3
	// storage class — is EXACTLY what OffsiteTarget already carries, and every
	// existing consumer of one of those fields (limitFlags, the tamper-test probe
	// in runTamperTestForTarget, offsiteModeForTarget's CredsRef/StorageClass
	// resolution) works on a "primary" row unmodified, for free. A "primary"
	// row's Repo field is a best-effort snapshot of the domain's path AT SAVE
	// TIME (for the tamper-test/deploy-snippet flows, which need SOME repo
	// string) — it is NEVER authoritative for backup path resolution, which
	// always reads Settings.<Domain>Path directly (unchanged).
	//
	// Normalized at the store boundary: an empty Role (every row inserted before
	// this field existed, and any caller that does not set it) is treated as
	// "offsite" on write, so no backfill/migration of existing rows is needed.
	Role string
	// CredsRef selects which credential set this destination uses. Empty means
	// the shared/global cloud creds (today's single-repo behavior). Reserved for
	// stage 2; backfill leaves it empty.
	CredsRef string
	// StorageClass is the S3 storage class for this destination. It lives in the
	// encrypted cloud_conf blob, which the pure-SQL backfill migration cannot
	// decode (it needs the app secret key), so the backfill leaves this empty and
	// stage 2 copies it once ModeFor is target-aware.
	StorageClass string
	// Connections is how many connections restic opens to the location at
	// once, 0 for restic's default. A derived target and a direct
	// repository carry their location's.
	Connections          int
	Immutable            bool
	Schedule             string
	RetentionKeepLast    int
	RetentionKeepDaily   int
	RetentionKeepWeekly  int
	RetentionKeepMonthly int
	RetentionKeepYearly  int
	// Compression is restic's --compression mode for this repository; empty is
	// restic's default.
	Compression    string
	LimitUpload    int
	LimitDownload  int
	GrowthBudgetGB int
	Enabled        bool
	CreatedAt      int64
	SortOrder      int
	// CompanionOf is the id of the off-site target this RoleRepo row is the
	// direct repository of.
	CompanionOf string
	// CompanionLost marks a row whose target an import deleted, which leaves
	// it a plain remote repository.
	CompanionLost bool
	OffPremises   bool // counts as a site of its own for sites and 3-2-1, never for replication
	// Provider is the id of the provider a destination was set up with.
	Provider string
	// DestinationID is the destination a domain's target was derived from.
	DestinationID string
	// Own names the settings a derived target keeps for itself.
	Own OwnSettings
	// DeleteRiskAccepted says the user accepted that this location cannot
	// refuse a delete. SetDeleteRiskAccepted writes it, and a save of the row
	// leaves it as it is unless the save switches delete protection on or
	// moves the row to another place, which clears it. A derived target
	// answers with its destination's.
	DeleteRiskAccepted bool
}

// OwnSettings names settings a target derived from a destination holds values
// of its own for. A save of the destination leaves those alone and carries
// the others into the target.
type OwnSettings uint8

// The numbers are stored and written by the migration that adds the column.
const (
	OwnRetention OwnSettings = 1 << iota
	OwnCompression
	OwnLimits
	OwnEnabled
)

// FollowedSettings lists every setting a derived target can take from its
// destination.
var FollowedSettings = []OwnSettings{OwnRetention, OwnCompression, OwnLimits, OwnEnabled}

// Keeps reports whether t holds setting itself instead of taking it from a
// destination. The target in a domain's primary slot keeps everything but its
// keep-policy, since the domain's off-site settings write the rest on every
// save.
func (t OffsiteTarget) Keeps(setting OwnSettings) bool {
	return t.DestinationID == "" || t.Own&setting != 0 || t.SortOrder == 0 && setting != OwnRetention
}

// TakeFrom gives t the value d has for each of settings.
func (t *OffsiteTarget) TakeFrom(d OffsiteTarget, settings OwnSettings) {
	if settings&OwnRetention != 0 {
		t.RetentionKeepLast, t.RetentionKeepDaily, t.RetentionKeepWeekly = d.RetentionKeepLast, d.RetentionKeepDaily, d.RetentionKeepWeekly
		t.RetentionKeepMonthly, t.RetentionKeepYearly = d.RetentionKeepMonthly, d.RetentionKeepYearly
	}
	if settings&OwnCompression != 0 {
		t.Compression = d.Compression
	}
	if settings&OwnLimits != 0 {
		t.LimitUpload, t.LimitDownload = d.LimitUpload, d.LimitDownload
	}
	if settings&OwnEnabled != 0 {
		t.Enabled = d.Enabled
	}
}

// differingFrom returns the settings t and d hold different values for.
func (t OffsiteTarget) differingFrom(d OffsiteTarget) OwnSettings {
	var out OwnSettings
	if t.RetentionKeepLast != d.RetentionKeepLast || t.RetentionKeepDaily != d.RetentionKeepDaily ||
		t.RetentionKeepWeekly != d.RetentionKeepWeekly || t.RetentionKeepMonthly != d.RetentionKeepMonthly ||
		t.RetentionKeepYearly != d.RetentionKeepYearly {
		out |= OwnRetention
	}
	if mirroredCompression(t.Compression) != mirroredCompression(d.Compression) {
		out |= OwnCompression
	}
	if t.LimitUpload != d.LimitUpload || t.LimitDownload != d.LimitDownload {
		out |= OwnLimits
	}
	if t.Enabled != d.Enabled {
		out |= OwnEnabled
	}
	return out
}

// remoteLocation is the SQL that asks of a location column what
// restic.IsRemoteRepo asks in Go: does it name a remote backend. A remote
// repository stands off the premises, and the two places that decide that,
// here and in the off-premises migration, read the same scheme list.
func remoteLocation(col string) string {
	schemes := restic.RemoteSchemes()
	globs := make([]string, len(schemes))
	for i, scheme := range schemes {
		globs[i] = fmt.Sprintf("%s GLOB '%s:*'", col, scheme)
	}
	return strings.Join(globs, " OR ")
}

// Off-site target roles (see OffsiteTarget.Role's doc comment).
const (
	RoleOffsite = "offsite" // a replication destination (the default)
	RolePrimary = "primary" // safety settings for a domain's own remote primary
	// RoleRepo is a NAMED REPOSITORY (#204): a location written down once and
	// then PICKED by individual containers, VMs and folder sets, instead of
	// being typed into each of them.
	//
	// Same table for the same reason "primary" is here: the shape a named
	// repository needs is exactly what this struct already carries - a location,
	// a credential set, an S3 storage class, bandwidth limits, an enabled flag -
	// and every existing consumer of those fields works on such a row unchanged.
	// Every query in this file filters on an explicit role, so these rows are
	// invisible to the replication loop and the off-site CRUD by construction.
	//
	// Domain is deliberately EMPTY on a repo row. A location is a place; which
	// items send their backups there is the items' business, and scoping a
	// repository to one domain would mean writing the same B2 bucket down three
	// times to use it from a container, a VM and a folder set.
	RoleRepo = "repo"
)

// UpsertOffsiteTarget inserts t or updates the row with its id, keeping that
// row's companion link, and returns the row as stored. An
// empty ID gets a fresh one and an empty Role means RoleOffsite.
//
// Every read and write here is scoped to t's role, like the rest of this
// file: a stored row of the other role is left as it is. A settings file can
// carry one id in both of its blocks, and writing it through would turn a
// destination into a named repository, which stops replication, or move a
// direct repository to wherever the file's target points.
//
// A row that is already a direct repository (companion_of set) only takes
// name, repo, schedule and enabled from t; its mirrored fields come from its
// target instead. Saving a target mirrors its own fields, credentials aside,
// into that companion in the same transaction, and switches it on or off
// when the target's own switch changes.
//
// A target derived from a destination keeps every followed setting it is
// saved with a different value for, on top of those t.Own names.
func (r *Repo) UpsertOffsiteTarget(t OffsiteTarget) (OffsiteTarget, error) {
	return r.upsertOffsiteTarget(t, false)
}

// MoveOffsiteTarget is UpsertOffsiteTarget for a target whose location
// changes. What was recorded about the old place goes in the same
// transaction: its tamper tests and drills, the listing of what it holds and
// its aging mark. Its copies stay in the history without counting toward how
// current the target is.
func (r *Repo) MoveOffsiteTarget(t OffsiteTarget) (OffsiteTarget, error) {
	return r.upsertOffsiteTarget(t, true)
}

func (r *Repo) upsertOffsiteTarget(t OffsiteTarget, moved bool) (OffsiteTarget, error) {
	if strings.TrimSpace(t.Repo) == "" {
		return OffsiteTarget{}, ErrEmptyOffsiteRepo
	}
	if t.ID == "" {
		t.ID = newID()
	}
	if t.CreatedAt == 0 {
		t.CreatedAt = time.Now().Unix()
	}
	if t.Role == "" {
		t.Role = RoleOffsite
	}
	tx, err := r.db.Begin()
	if err != nil {
		return OffsiteTarget{}, fmt.Errorf("UpsertOffsiteTarget: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // rollback after a successful commit is a no-op
	var companionOf, destinationID string
	var wasEnabled int
	err = tx.QueryRow(`SELECT companion_of, destination_id, enabled FROM offsite_targets WHERE id = ? AND role = ?`,
		t.ID, t.Role).Scan(&companionOf, &destinationID, &wasEnabled)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return OffsiteTarget{}, fmt.Errorf("UpsertOffsiteTarget: %w", err)
	}
	switched := err == nil && wasEnabled != boolInt(t.Enabled)
	if t.DestinationID != "" {
		destinationID = t.DestinationID
	}
	if t.Role != RoleOffsite || destinationID == "" {
		t.Own = 0
	} else {
		d, err := destinationTx(tx, destinationID)
		switch {
		case err == nil:
			t.Own |= t.differingFrom(d)
			t.Connections = d.Connections
		case errors.Is(err, ErrNotDestination):
			t.Own = 0
		default:
			return OffsiteTarget{}, fmt.Errorf("UpsertOffsiteTarget: %w", err)
		}
	}
	if companionOf != "" {
		_, err = tx.Exec(`UPDATE offsite_targets SET name = ?, repo = ?, schedule = ?, enabled = ? WHERE id = ? AND role = ?`,
			t.Name, t.Repo, t.Schedule, boolInt(t.Enabled), t.ID, t.Role)
	} else {
		_, err = tx.Exec(`
			INSERT INTO offsite_targets (id, domain, name, repo, role, creds_ref, storage_class, immutable, schedule,
			  retention_keep_last, retention_keep_daily, retention_keep_weekly, retention_keep_monthly,
			  limit_upload, limit_download, growth_budget_gb, enabled, created_at, sort_order,
			  companion_of, companion_lost, off_premises, retention_keep_yearly, compression, destination_id, provider,
			  own_settings, connections)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
			  domain                 = excluded.domain,
			  name                   = excluded.name,
			  repo                   = excluded.repo,
			  creds_ref              = excluded.creds_ref,
			  storage_class          = excluded.storage_class,
			  immutable              = excluded.immutable,
			  delete_risk_accepted   = CASE WHEN excluded.immutable = 1 THEN 0 ELSE offsite_targets.delete_risk_accepted END,
			  schedule               = excluded.schedule,
			  retention_keep_last    = excluded.retention_keep_last,
			  retention_keep_daily   = excluded.retention_keep_daily,
			  retention_keep_weekly  = excluded.retention_keep_weekly,
			  retention_keep_monthly = excluded.retention_keep_monthly,
			  limit_upload           = excluded.limit_upload,
			  limit_download         = excluded.limit_download,
			  growth_budget_gb       = excluded.growth_budget_gb,
			  enabled                = excluded.enabled,
			  sort_order             = excluded.sort_order,
			  off_premises           = excluded.off_premises,
			  retention_keep_yearly  = excluded.retention_keep_yearly,
			  compression            = excluded.compression,
			  destination_id         = CASE excluded.destination_id WHEN '' THEN offsite_targets.destination_id ELSE excluded.destination_id END,
			  provider               = CASE excluded.provider WHEN '' THEN offsite_targets.provider ELSE excluded.provider END,
			  own_settings           = excluded.own_settings,
			  connections            = excluded.connections
			WHERE offsite_targets.role = excluded.role`,
			t.ID, t.Domain, t.Name, t.Repo, t.Role, t.CredsRef, t.StorageClass, boolInt(t.Immutable), t.Schedule,
			t.RetentionKeepLast, t.RetentionKeepDaily, t.RetentionKeepWeekly, t.RetentionKeepMonthly,
			t.LimitUpload, t.LimitDownload, t.GrowthBudgetGB, boolInt(t.Enabled), t.CreatedAt, t.SortOrder,
			t.CompanionOf, boolInt(t.CompanionLost), boolInt(t.Role == RoleRepo && t.CompanionOf == "" && t.OffPremises),
			t.RetentionKeepYearly, t.Compression, t.DestinationID, t.Provider, t.Own, t.Connections,
		)
	}
	if err != nil {
		return OffsiteTarget{}, fmt.Errorf("UpsertOffsiteTarget: %w", err)
	}
	if t.Role == RoleOffsite {
		if err := mirrorTx(tx, t, false); err != nil {
			return OffsiteTarget{}, fmt.Errorf("UpsertOffsiteTarget mirror: %w", err)
		}
		if switched {
			if err := followSwitchTx(tx, t); err != nil {
				return OffsiteTarget{}, fmt.Errorf("UpsertOffsiteTarget switch: %w", err)
			}
		}
	}
	if moved {
		if err := forgetTargetPlaceTx(tx, t.ID, t.Domain); err != nil {
			return OffsiteTarget{}, fmt.Errorf("MoveOffsiteTarget: %w", err)
		}
	}
	return commitStoredTargetTx(tx, t.ID)
}

// forgetPlaceVerdictsTx drops the tamper tests and off-site drills of the
// place target id points at before it moves, so the new place starts unproven
// instead of wearing the old one's results. The domain's drills under the bare
// "offsite" source belong to its first switched-on target.
func forgetPlaceVerdictsTx(tx *sql.Tx, id, domain string) error {
	if _, err := tx.Exec(`DELETE FROM tamper_tests WHERE offsite_target_id = ?`, id); err != nil {
		return err
	}
	var first string
	err := tx.QueryRow(`SELECT id FROM offsite_targets WHERE domain = ? AND role = ? AND enabled = 1
		ORDER BY sort_order, created_at, id LIMIT 1`, domain, RoleOffsite).Scan(&first)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	// The domain's bare off-site drills speak for its first switched-on
	// target. With none switched on they speak for whichever comes on next,
	// which may be this one.
	_, err = tx.Exec(`DELETE FROM restore_drills WHERE domain = ?
		AND (offsite_target_id = ? OR source = ? OR (source = 'offsite' AND ?))`,
		domain, id, "offsite:"+id, boolInt(first == id || first == ""))
	return err
}

// forgetDeletedTargetVerdictsTx drops what a target about to be deleted
// proved, so a target added in its place does not inherit it.
func forgetDeletedTargetVerdictsTx(tx *sql.Tx, id string) error {
	var domain string
	err := tx.QueryRow(`SELECT domain FROM offsite_targets WHERE id = ? AND role = ?`, id, RoleOffsite).Scan(&domain)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return forgetPlaceVerdictsTx(tx, id, domain)
}

// forgetTargetPlaceTx drops what a target's rows say about the place it held
// before a move. Its successful copies are kept as aging-only runs, so the
// domain still counts as replicated and no first-listing pause starts. A risk
// accepted for the old place was not accepted for the new one.
func forgetTargetPlaceTx(tx *sql.Tx, targetID, domain string) error {
	if err := forgetPlaceVerdictsTx(tx, targetID, domain); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE offsite_targets SET delete_risk_accepted = 0 WHERE id = ?`, targetID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE offsite_runs SET aging_only = 1 WHERE offsite_target_id = ? AND ok = 1`, targetID); err != nil {
		return err
	}
	return deleteTargetObservationsTx(tx, targetID)
}

// CreateOffsiteTarget inserts a replication destination at t.SortOrder, or
// behind the domain's last one when that is 0.
func (r *Repo) CreateOffsiteTarget(t OffsiteTarget) (OffsiteTarget, error) {
	if strings.TrimSpace(t.Repo) == "" {
		return OffsiteTarget{}, ErrEmptyOffsiteRepo
	}
	if t.ID == "" {
		t.ID = newID()
	}
	if t.CreatedAt == 0 {
		t.CreatedAt = time.Now().Unix()
	}
	tx, err := r.db.Begin()
	if err != nil {
		return OffsiteTarget{}, fmt.Errorf("CreateOffsiteTarget: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // rollback after a successful commit is a no-op
	_, err = tx.Exec(`
		INSERT INTO offsite_targets (id, domain, name, repo, role, creds_ref, storage_class, immutable, schedule,
		  retention_keep_last, retention_keep_daily, retention_keep_weekly, retention_keep_monthly,
		  limit_upload, limit_download, growth_budget_gb, enabled, created_at, sort_order, retention_keep_yearly, compression,
		  connections)
		SELECT ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
		  CASE WHEN ? > 0 THEN ? ELSE COALESCE(MAX(sort_order), 0) + 1 END, ?, ?, ?
		  FROM offsite_targets WHERE role = ? AND domain = ?`,
		t.ID, t.Domain, t.Name, t.Repo, RoleOffsite, t.CredsRef, t.StorageClass, boolInt(t.Immutable), t.Schedule,
		t.RetentionKeepLast, t.RetentionKeepDaily, t.RetentionKeepWeekly, t.RetentionKeepMonthly,
		t.LimitUpload, t.LimitDownload, t.GrowthBudgetGB, boolInt(t.Enabled), t.CreatedAt,
		t.SortOrder, t.SortOrder, t.RetentionKeepYearly, t.Compression, t.Connections, RoleOffsite, t.Domain,
	)
	if err != nil {
		return OffsiteTarget{}, fmt.Errorf("CreateOffsiteTarget: %w", err)
	}
	return commitStoredTargetTx(tx, t.ID)
}

// commitStoredTargetTx reads back the row a write in tx just made, then commits.
func commitStoredTargetTx(tx *sql.Tx, id string) (OffsiteTarget, error) {
	t, err := scanOffsiteTarget(tx.QueryRow(`SELECT `+offsiteTargetCols+` FROM offsite_targets WHERE id = ?`, id))
	if err != nil {
		return OffsiteTarget{}, err
	}
	if err := tx.Commit(); err != nil {
		return OffsiteTarget{}, fmt.Errorf("commit offsite target: %w", err)
	}
	return t, nil
}

// FieldOffsiteTarget returns the row the domain's off-site settings field edits:
// role offsite, sort_order 0, enabled or not.
func (r *Repo) FieldOffsiteTarget(domain string) (OffsiteTarget, bool, error) {
	row := r.db.QueryRow(`SELECT `+offsiteTargetCols+`
		FROM offsite_targets WHERE domain = ? AND role = ? AND sort_order = 0
		ORDER BY created_at, id LIMIT 1`, domain, RoleOffsite)
	t, err := scanOffsiteTarget(row)
	if errors.Is(err, sql.ErrNoRows) {
		return OffsiteTarget{}, false, nil
	}
	if err != nil {
		return OffsiteTarget{}, false, err
	}
	return t, true, nil
}

// NormalizeOffsiteSortOrder applies the rule of the offsite_targets_primary_slot
// migration to one domain: the oldest target whose location is field takes
// sort_order 0, and every other target on 0 moves behind the domain's last one,
// in the order they were created. With field empty, the oldest switched-off
// target already on sort_order 0 keeps it instead: that is the row a cleared
// field leaves behind, still holding its id and credentials for the next fill.
func (r *Repo) NormalizeOffsiteSortOrder(domain, field string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("NormalizeOffsiteSortOrder: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // rollback after a successful commit is a no-op
	slots, err := targetSlotsTx(tx, domain)
	if err != nil {
		return err
	}
	primary, last := "", 0
	for _, s := range slots {
		switch {
		case primary != "":
		case field != "" && s.repo == field:
			primary = s.id
		case field == "" && s.order == 0 && !s.enabled:
			primary = s.id
		}
		last = max(last, s.order)
	}
	next := last + 1
	for _, s := range slots {
		order := s.order
		switch {
		case s.id == primary:
			order = 0
		case s.order == 0:
			order = next
			next++
		}
		if order == s.order {
			continue
		}
		if _, err := tx.Exec(`UPDATE offsite_targets SET sort_order = ? WHERE id = ?`, order, s.id); err != nil {
			return fmt.Errorf("NormalizeOffsiteSortOrder: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("NormalizeOffsiteSortOrder commit: %w", err)
	}
	return nil
}

type targetSlot struct {
	id, repo string
	order    int
	enabled  bool
}

// targetSlotsTx lists a domain's replication destinations in creation order.
func targetSlotsTx(tx *sql.Tx, domain string) ([]targetSlot, error) {
	rows, err := tx.Query(`SELECT id, repo, sort_order, enabled FROM offsite_targets
		WHERE domain = ? AND role = ? ORDER BY created_at, id`, domain, RoleOffsite)
	if err != nil {
		return nil, fmt.Errorf("list target slots: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite
	var out []targetSlot
	for rows.Next() {
		var s targetSlot
		var enabled int
		if err := rows.Scan(&s.id, &s.repo, &s.order, &enabled); err != nil {
			return nil, fmt.Errorf("scan target slot: %w", err)
		}
		s.enabled = enabled != 0
		out = append(out, s)
	}
	return out, rows.Err()
}

const offsiteTargetCols = `id, domain, name, repo, role, creds_ref, storage_class, immutable, schedule,
	retention_keep_last, retention_keep_daily, retention_keep_weekly, retention_keep_monthly,
	limit_upload, limit_download, growth_budget_gb, enabled, created_at, sort_order,
	companion_of, companion_lost, off_premises, retention_keep_yearly, compression, provider, destination_id,
	own_settings, delete_risk_accepted, connections`

// ListOffsiteTargets returns all off-site REPLICATION DESTINATIONS (role =
// 'offsite'; a domain's "primary" safety-config row, if any, is never among
// them — see PrimaryRemoteTarget) ordered by domain, then sort_order, then
// created_at, then id (a stable per-domain display order, tie-broken all the
// way down so equal sort_order and created_at never leave the order to chance).
func (r *Repo) ListOffsiteTargets() ([]OffsiteTarget, error) {
	rows, err := r.db.Query(`
		SELECT `+offsiteTargetCols+`
		FROM offsite_targets WHERE role = ? ORDER BY domain, sort_order, created_at, id`, RoleOffsite)
	if err != nil {
		return nil, fmt.Errorf("ListOffsiteTargets: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite

	var out []OffsiteTarget
	for rows.Next() {
		t, err := scanOffsiteTarget(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// OffsiteTargetsForDomain returns the off-site REPLICATION DESTINATIONS (role =
// 'offsite') for a single domain, ordered by sort_order, then created_at, then
// id. A domain's "primary" row (issue #152 remote-primary safety settings, if any)
// is deliberately excluded — see PrimaryRemoteTarget — so it can never be
// picked up by the replication loop, the multi-target CRUD UI, or anything
// else that iterates a domain's off-site destinations.
func (r *Repo) OffsiteTargetsForDomain(domain string) ([]OffsiteTarget, error) {
	rows, err := r.db.Query(`
		SELECT `+offsiteTargetCols+`
		FROM offsite_targets WHERE domain = ? AND role = ? ORDER BY sort_order, created_at, id`, domain, RoleOffsite)
	if err != nil {
		return nil, fmt.Errorf("OffsiteTargetsForDomain: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite

	var out []OffsiteTarget
	for rows.Next() {
		t, err := scanOffsiteTarget(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ListNamedRepos returns the NAMED REPOSITORIES (role = RoleRepo), ordered the
// way the picker shows them. Never nil.
func (r *Repo) ListNamedRepos() ([]OffsiteTarget, error) {
	rows, err := r.db.Query(`SELECT `+offsiteTargetCols+`
		FROM offsite_targets WHERE role = ? ORDER BY sort_order, name, created_at`, RoleRepo)
	if err != nil {
		return nil, fmt.Errorf("ListNamedRepos: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite
	out := make([]OffsiteTarget, 0)
	for rows.Next() {
		t, err := scanOffsiteTarget(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// SetDeleteRiskAccepted records whether the user accepts that the off-site
// target or destination with the given id cannot refuse a delete.
func (r *Repo) SetDeleteRiskAccepted(id string, accepted bool) error {
	res, err := r.db.Exec(`UPDATE offsite_targets SET delete_risk_accepted = ? WHERE id = ? AND role IN (?, ?)`,
		boolInt(accepted), id, RoleOffsite, RoleDestination)
	if err != nil {
		return fmt.Errorf("SetDeleteRiskAccepted: %w", err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return ErrNotOffsiteTarget
	}
	return nil
}

// GetNamedRepo returns one named repository by id, or sql.ErrNoRows. Scoped to
// the role, so an off-site target's id can never be resolved through here.
func (r *Repo) GetNamedRepo(id string) (OffsiteTarget, error) {
	row := r.db.QueryRow(`SELECT `+offsiteTargetCols+`
		FROM offsite_targets WHERE id = ? AND role = ?`, id, RoleRepo)
	return scanOffsiteTarget(row)
}

var (
	ErrCompanionTaken   = errors.New("offsite target already has a direct repository")
	ErrNotOffsiteTarget = errors.New("no such offsite target")
	ErrDirectRepo       = errors.New("a direct repository goes with its off-site target; remove the target instead")
)

// mirroredCols are the columns a direct repository takes from its target, in
// the order mirroredValues returns them. creds_ref leads because a plain
// target save skips it: new credentials reach the direct repository only
// once they open it.
var mirroredCols = []string{
	"creds_ref", "storage_class", "connections", "immutable",
	"retention_keep_last", "retention_keep_daily", "retention_keep_weekly", "retention_keep_monthly",
	"retention_keep_yearly", "compression",
	"limit_upload", "limit_download", "growth_budget_gb",
}

func mirroredValues(t OffsiteTarget) []any {
	return []any{
		t.CredsRef, t.StorageClass, t.Connections, boolInt(t.Immutable),
		t.RetentionKeepLast, t.RetentionKeepDaily, t.RetentionKeepWeekly, t.RetentionKeepMonthly,
		t.RetentionKeepYearly, mirroredCompression(t.Compression),
		t.LimitUpload, t.LimitDownload, t.GrowthBudgetGB,
	}
}

// mirroredCompression writes restic's default as "", the way a row that never
// chose a mode stores it, so a target saved with "auto" and its direct
// repository saved without one count as the same.
func mirroredCompression(c string) string {
	c = strings.ToLower(strings.TrimSpace(c))
	if c == "auto" {
		return ""
	}
	return c
}

// MirroredEqual reports whether two rows agree on every field a direct
// repository takes from its target, credentials included.
func (t OffsiteTarget) MirroredEqual(o OffsiteTarget) bool {
	return slices.Equal(mirroredValues(t), mirroredValues(o))
}

// mirrorTx copies the target's mirrored fields onto its direct repository.
// The row is written only when a field differs, so a save that changes none
// of them leaves it as it was.
func mirrorTx(tx *sql.Tx, target OffsiteTarget, withCreds bool) error {
	cols, vals := mirroredCols, mirroredValues(target)
	if !withCreds {
		cols, vals = cols[1:], vals[1:]
	}
	set := make([]string, len(cols))
	differs := make([]string, len(cols))
	for i, c := range cols {
		set[i] = c + " = ?"
		differs[i] = c + " <> ?"
	}
	args := slices.Concat(vals, []any{RoleRepo, target.ID}, vals)
	//nolint:gosec // G202: set and differs are built from the fixed mirroredCols column names, never user text; every value travels in args.
	_, err := tx.Exec(`UPDATE offsite_targets SET `+strings.Join(set, ", ")+`
		WHERE role = ? AND companion_of = ? AND companion_of <> '' AND (`+strings.Join(differs, " OR ")+`)`, args...)
	return err
}

// followSwitchTx switches a target's direct repository on or off with the
// target. Only a change of the target's switch is passed on, so a direct
// repository switched off on its own stays off through every other save.
func followSwitchTx(tx *sql.Tx, target OffsiteTarget) error {
	_, err := tx.Exec(`UPDATE offsite_targets SET enabled = ? WHERE role = ? AND companion_of = ? AND companion_of <> ''`,
		boolInt(target.Enabled), RoleRepo, target.ID)
	return err
}

// offsiteTargetTx reads a replication destination inside a transaction.
func offsiteTargetTx(tx *sql.Tx, id string) (OffsiteTarget, error) {
	t, err := scanOffsiteTarget(tx.QueryRow(`SELECT `+offsiteTargetCols+`
		FROM offsite_targets WHERE id = ? AND role = ?`, id, RoleOffsite))
	if errors.Is(err, sql.ErrNoRows) {
		return OffsiteTarget{}, ErrNotOffsiteTarget
	}
	return t, err
}

// CompanionFor returns the direct repository of an off-site target.
func (r *Repo) CompanionFor(targetID string) (OffsiteTarget, bool, error) {
	t, err := scanOffsiteTarget(r.db.QueryRow(`SELECT `+offsiteTargetCols+`
		FROM offsite_targets WHERE role = ? AND companion_of = ? AND companion_of <> ''`, RoleRepo, targetID))
	if errors.Is(err, sql.ErrNoRows) {
		return OffsiteTarget{}, false, nil
	}
	if err != nil {
		return OffsiteTarget{}, false, err
	}
	return t, true, nil
}

// CreateCompanionRepo writes a target's direct repository: an enabled named
// repository at location, behind the other named repositories, carrying
// every mirrored field of the target, credentials included.
func (r *Repo) CreateCompanionRepo(targetID, name, location string) (OffsiteTarget, error) {
	location = strings.TrimSpace(location)
	if location == "" {
		return OffsiteTarget{}, ErrEmptyOffsiteRepo
	}
	tx, err := r.db.Begin()
	if err != nil {
		return OffsiteTarget{}, fmt.Errorf("CreateCompanionRepo: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // rollback after a successful commit is a no-op
	target, err := offsiteTargetTx(tx, targetID)
	if err != nil {
		return OffsiteTarget{}, err
	}
	var taken int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM offsite_targets WHERE companion_of = ?`, targetID).Scan(&taken); err != nil {
		return OffsiteTarget{}, fmt.Errorf("CreateCompanionRepo: %w", err)
	}
	if taken > 0 {
		return OffsiteTarget{}, ErrCompanionTaken
	}
	id := newID()
	if _, err := tx.Exec(`
		INSERT INTO offsite_targets (id, domain, name, repo, role, enabled, created_at, sort_order, companion_of)
		VALUES (?, '', ?, ?, ?, 1, ?,
		        (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM offsite_targets WHERE role = ?), ?)`,
		id, strings.TrimSpace(name), location, RoleRepo, time.Now().Unix(), RoleRepo, targetID); err != nil {
		return OffsiteTarget{}, fmt.Errorf("CreateCompanionRepo: %w", err)
	}
	if err := mirrorTx(tx, target, true); err != nil {
		return OffsiteTarget{}, fmt.Errorf("CreateCompanionRepo mirror: %w", err)
	}
	return commitStoredTargetTx(tx, id)
}

// MirrorCompanionCreds copies the target's credential selector onto its direct
// repository and reports whether the row changed. The caller has opened the
// repository with those credentials first.
func (r *Repo) MirrorCompanionCreds(targetID string) (bool, error) {
	res, err := r.db.Exec(`
		UPDATE offsite_targets
		   SET creds_ref = (SELECT t.creds_ref FROM offsite_targets t WHERE t.id = ? AND t.role = ?)
		 WHERE role = ? AND companion_of = ? AND companion_of <> ''
		   AND creds_ref <> (SELECT t.creds_ref FROM offsite_targets t WHERE t.id = ? AND t.role = ?)`,
		targetID, RoleOffsite, RoleRepo, targetID, targetID, RoleOffsite)
	if err != nil {
		return false, fmt.Errorf("MirrorCompanionCreds: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// SwapCompanionCreds moves a direct repository from one credential selector to
// another and reports whether it did. A row that no longer names from is left
// as it is.
func (r *Repo) SwapCompanionCreds(repoID, from, to string) (bool, error) {
	res, err := r.db.Exec(`UPDATE offsite_targets SET creds_ref = ?
		WHERE id = ? AND role = ? AND companion_of <> '' AND creds_ref = ?`, to, repoID, RoleRepo, from)
	if err != nil {
		return false, fmt.Errorf("SwapCompanionCreds: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// CredsRefsInUse returns the credential set ids that an off-site target, a
// named repository or a pull source names.
func (r *Repo) CredsRefsInUse() (map[string]bool, error) {
	rows, err := r.db.Query(`SELECT creds_ref FROM offsite_targets WHERE creds_ref <> ''
		UNION SELECT creds_ref FROM pull_sources WHERE creds_ref <> ''
		UNION SELECT creds_ref FROM received_repos WHERE creds_ref <> ''
		UNION SELECT creds_ref FROM former_own_folders WHERE creds_ref <> ''`)
	if err != nil {
		return nil, fmt.Errorf("CredsRefsInUse: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("CredsRefsInUse: %w", err)
		}
		out[id] = true
	}
	return out, rows.Err()
}

// ReposBySignIn lists, by credential set id, the repositories that sign in with
// it: storage locations and their sections, named repositories, own folders and
// the folders an own folder left.
func (r *Repo) ReposBySignIn() (map[string][]string, error) {
	rows, err := r.db.Query(`SELECT creds_ref, repo FROM offsite_targets WHERE creds_ref <> '' AND repo <> ''
		UNION SELECT creds_ref, repo FROM former_own_folders WHERE creds_ref <> '' AND repo <> ''
		ORDER BY 1, 2`)
	if err != nil {
		return nil, fmt.Errorf("ReposBySignIn: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite
	out := map[string][]string{}
	for rows.Next() {
		var id, repo string
		if err := rows.Scan(&id, &repo); err != nil {
			return nil, fmt.Errorf("ReposBySignIn: %w", err)
		}
		out[id] = append(out[id], repo)
	}
	return out, rows.Err()
}

// SignInPlace is a repository and the credential set it signs in with. A blank
// CredsRef is the default one.
type SignInPlace struct {
	Repo, CredsRef string
}

// SignInPlaces lists every repository of a stored row with its credential set.
// Pull sources and received repositories count only with a set of their own,
// since they never fall back to the default.
func (r *Repo) SignInPlaces() ([]SignInPlace, error) {
	rows, err := r.db.Query(`SELECT repo, creds_ref FROM offsite_targets WHERE repo <> ''
		UNION SELECT repo, creds_ref FROM former_own_folders WHERE repo <> ''
		UNION SELECT repo, creds_ref FROM pull_sources WHERE creds_ref <> '' AND repo <> ''
		UNION SELECT repo, creds_ref FROM received_repos WHERE creds_ref <> '' AND repo <> ''
		ORDER BY 1, 2`)
	if err != nil {
		return nil, fmt.Errorf("SignInPlaces: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite
	var out []SignInPlace
	for rows.Next() {
		var p SignInPlace
		if err := rows.Scan(&p.Repo, &p.CredsRef); err != nil {
			return nil, fmt.Errorf("SignInPlaces: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// CredsRefNamedBeyond reports whether a row other than the destination
// destID, its domain targets and their direct repositories, or a pull source or
// received repository, names the credential set ref.
func (r *Repo) CredsRefNamedBeyond(ref, destID string) (bool, error) {
	var named bool
	err := r.db.QueryRow(`SELECT EXISTS (
		SELECT 1 FROM offsite_targets
		WHERE creds_ref = ? AND id <> ? AND destination_id <> ?
		  AND (companion_of = '' OR companion_of NOT IN (SELECT id FROM offsite_targets WHERE destination_id = ?))
		UNION ALL SELECT 1 FROM pull_sources WHERE creds_ref = ?
		UNION ALL SELECT 1 FROM received_repos WHERE creds_ref = ?
		UNION ALL SELECT 1 FROM former_own_folders WHERE creds_ref = ?)`,
		ref, destID, destID, destID, ref, ref, ref).Scan(&named)
	if err != nil {
		return false, fmt.Errorf("CredsRefNamedBeyond: %w", err)
	}
	return named, nil
}

// ConnectCompanion makes a named repository the direct repository of a target:
// it sets the link, clears the lost label and mirrors every field, credentials
// included, in one transaction.
func (r *Repo) ConnectCompanion(repoID, targetID string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("ConnectCompanion: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // rollback after a successful commit is a no-op
	target, err := offsiteTargetTx(tx, targetID)
	if err != nil {
		return err
	}
	var taken int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM offsite_targets WHERE companion_of = ? AND id <> ?`, targetID, repoID).Scan(&taken); err != nil {
		return fmt.Errorf("ConnectCompanion: %w", err)
	}
	if taken > 0 {
		return ErrCompanionTaken
	}
	res, err := tx.Exec(`UPDATE offsite_targets SET companion_of = ?, companion_lost = 0, off_premises = 0
		WHERE id = ? AND role = ?`, targetID, repoID, RoleRepo)
	if err != nil {
		return fmt.Errorf("ConnectCompanion: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("ConnectCompanion: %w", err)
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	if err := mirrorTx(tx, target, true); err != nil {
		return fmt.Errorf("ConnectCompanion mirror: %w", err)
	}
	return tx.Commit()
}

// itemsUsingNamedRepoQ is the in-use count, written once and run against either
// the database or an open transaction, so the guarded writes below cannot drift
// from the count the interface shows.
const itemsUsingNamedRepoQ = `
		SELECT (SELECT COUNT(*) FROM targets      WHERE repo = ?)
		     + (SELECT COUNT(*) FROM vms          WHERE repo = ?)
		     + (SELECT COUNT(*) FROM file_sets    WHERE repo = ?)
		     + (SELECT COUNT(*) FROM zfs_datasets WHERE repo = ?)`

// NamedRepoUse is what still points at a named repository.
type NamedRepoUse struct {
	Items          int
	DefaultDomains []string // domains whose placement default has home = the repository, sorted
}

// InUse reports whether anything still points at the repository.
func (u NamedRepoUse) InUse() bool { return u.Items > 0 || len(u.DefaultDomains) > 0 }

// DeleteNamedRepoIfUnused deletes a named repository only while no item and no
// default points at it, counting and deleting in one transaction so nothing can
// start pointing at it in between. A direct repository is refused outright: it
// goes with its target, and removing the row alone would leave the snapshots in
// the bucket with nothing that names them.
func (r *Repo) DeleteNamedRepoIfUnused(id string) (NamedRepoUse, error) {
	var use NamedRepoUse
	tx, err := r.db.Begin()
	if err != nil {
		return use, fmt.Errorf("DeleteNamedRepoIfUnused: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // rollback after a successful commit is a no-op
	var companionOf string
	if err := tx.QueryRow(`SELECT companion_of FROM offsite_targets WHERE id = ? AND role = ?`,
		id, RoleRepo).Scan(&companionOf); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return use, fmt.Errorf("DeleteNamedRepoIfUnused companion: %w", err)
	}
	if companionOf != "" {
		return use, ErrDirectRepo
	}
	if err := tx.QueryRow(itemsUsingNamedRepoQ, id, id, id, id).Scan(&use.Items); err != nil {
		return use, fmt.Errorf("DeleteNamedRepoIfUnused count: %w", err)
	}
	if use.DefaultDomains, err = placementDomainsUsingRepoTx(tx, id); err != nil {
		return use, fmt.Errorf("DeleteNamedRepoIfUnused defaults: %w", err)
	}
	slices.Sort(use.DefaultDomains)
	if use.InUse() {
		return use, nil
	}
	if _, err := tx.Exec(`DELETE FROM offsite_targets WHERE id = ? AND role = ?`, id, RoleRepo); err != nil {
		return use, fmt.Errorf("DeleteNamedRepoIfUnused: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return use, fmt.Errorf("DeleteNamedRepoIfUnused commit: %w", err)
	}
	return use, nil
}

// DeleteUnusedDirectRepo deletes a direct repository that no entry and no
// default backs up to, and drops it from the entries' former homes, since
// nothing can read it once its row is gone. While something still uses it,
// it reports what and deletes nothing.
func (r *Repo) DeleteUnusedDirectRepo(id string) (NamedRepoUse, error) {
	var use NamedRepoUse
	err := r.inTx(func(tx *sql.Tx) error {
		if err := tx.QueryRow(itemsUsingNamedRepoQ, id, id, id, id).Scan(&use.Items); err != nil {
			return err
		}
		var err error
		if use.DefaultDomains, err = placementDomainsUsingRepoTx(tx, id); err != nil {
			return err
		}
		slices.Sort(use.DefaultDomains)
		if use.InUse() {
			return nil
		}
		if _, err := tx.Exec(`DELETE FROM former_homes WHERE repo = ?`, id); err != nil {
			return err
		}
		_, err = tx.Exec(`DELETE FROM offsite_targets WHERE id = ? AND role = ? AND companion_of <> ''`, id, RoleRepo)
		return err
	})
	if err != nil {
		return use, fmt.Errorf("DeleteUnusedDirectRepo: %w", err)
	}
	return use, nil
}

// repoItemTables are the item tables whose repo column can name a repository,
// by the domain they belong to.
var repoItemTables = []struct{ domain, table string }{
	{"containers", "targets"}, {"vms", "vms"}, {"files", "file_sets"}, {"zfs", "zfs_datasets"},
}

// NamedRepoItems counts the items of each domain that back up to a named
// repository. A domain without any is left out.
func (r *Repo) NamedRepoItems(id string) (map[string]int, error) {
	out := map[string]int{}
	for _, t := range repoItemTables {
		var n int
		//nolint:gosec // G202: the table name comes from repoItemTables, never from input.
		if err := r.db.QueryRow(`SELECT COUNT(*) FROM `+t.table+` WHERE repo = ?`, id).Scan(&n); err != nil {
			return nil, fmt.Errorf("NamedRepoItems: %w", err)
		}
		if n > 0 {
			out[t.domain] = n
		}
	}
	return out, nil
}

// RemoveNamedRepo deletes a named repository and sends everything that pointed
// at it back to its section: items take the section's place at their next
// backup, and a default that named it falls back to the section's own folder.
// The repository is dropped from the items' former homes too, since nothing
// can read it once its row is gone. A direct repository is refused, as in
// DeleteNamedRepoIfUnused.
func (r *Repo) RemoveNamedRepo(id string) error {
	err := r.inTx(func(tx *sql.Tx) error {
		var companionOf string
		if err := tx.QueryRow(`SELECT companion_of FROM offsite_targets WHERE id = ? AND role = ?`,
			id, RoleRepo).Scan(&companionOf); err != nil {
			return err
		}
		if companionOf != "" {
			return ErrDirectRepo
		}
		if err := sendBackFromRepoTx(tx, id); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM offsite_targets WHERE id = ? AND role = ?`, id, RoleRepo)
		return err
	})
	if err != nil {
		return fmt.Errorf("RemoveNamedRepo: %w", err)
	}
	return nil
}

// ForgetGoneRepo sends everything that still names the repository id back to
// its section, the way RemoveNamedRepo does, once no row of that id is left.
func (r *Repo) ForgetGoneRepo(id string) error {
	err := r.inTx(func(tx *sql.Tx) error {
		var held bool
		if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM offsite_targets WHERE id = ? AND role = ?)`,
			id, RoleRepo).Scan(&held); err != nil || held {
			return err
		}
		return sendBackFromRepoTx(tx, id)
	})
	if err != nil {
		return fmt.Errorf("ForgetGoneRepo: %w", err)
	}
	return nil
}

// sendBackFromRepoTx points every item and default that names the repository
// id at its section again and drops it from the items' former homes.
func sendBackFromRepoTx(tx *sql.Tx, id string) error {
	for _, t := range repoItemTables {
		set := `repo = '', repo_chosen = ?`
		args := []any{RepoOpen, id}
		if t.table == "zfs_datasets" {
			set, args = `repo = ''`, []any{id}
		}
		//nolint:gosec // G202: the table name comes from repoItemTables, never from input.
		if _, err := tx.Exec(`UPDATE `+t.table+` SET `+set+` WHERE repo = ?`, args...); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE placement_defaults SET home = '' WHERE home = ?`, id); err != nil {
		return err
	}
	_, err := tx.Exec(`DELETE FROM former_homes WHERE repo = ?`, id)
	return err
}

// SetNamedRepoLocationIfUnused moves a named repository's location ONLY while
// nothing points at it, in one transaction, for the same reason
// DeleteNamedRepoIfUnused does it that way: everything already written stays
// where it is, so a move under a live item, or under a default that homes open
// items on this repository, makes the next backup succeed into an empty
// repository.
//
// offPremises is written with the location, because it describes that location:
// a mark left behind goes on counting a repository moved onto the array as a
// site of its own, and every item there reads as having a copy off the premises.
func (r *Repo) SetNamedRepoLocationIfUnused(id, location string, offPremises bool) (NamedRepoUse, error) {
	var use NamedRepoUse
	tx, err := r.db.Begin()
	if err != nil {
		return use, fmt.Errorf("SetNamedRepoLocationIfUnused: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // rollback after a successful commit is a no-op
	if err := tx.QueryRow(itemsUsingNamedRepoQ, id, id, id, id).Scan(&use.Items); err != nil {
		return use, fmt.Errorf("SetNamedRepoLocationIfUnused count: %w", err)
	}
	if use.DefaultDomains, err = placementDomainsUsingRepoTx(tx, id); err != nil {
		return use, fmt.Errorf("SetNamedRepoLocationIfUnused defaults: %w", err)
	}
	slices.Sort(use.DefaultDomains)
	if use.InUse() {
		return use, nil
	}
	if _, err := tx.Exec(`UPDATE offsite_targets SET repo = ?, off_premises = ? WHERE id = ? AND role = ?`,
		location, boolInt(offPremises), id, RoleRepo); err != nil {
		return use, fmt.Errorf("SetNamedRepoLocationIfUnused: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return use, fmt.Errorf("SetNamedRepoLocationIfUnused commit: %w", err)
	}
	return use, nil
}

// MoveNamedRepos gives named repositories, by id, the location their backups are
// reached at with another login. The record of what a location held moves along.
func (r *Repo) MoveNamedRepos(to map[string]string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("MoveNamedRepos: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // rollback after a successful commit is a no-op
	for id, location := range to {
		if _, err := tx.Exec(`UPDATE OR REPLACE established_repos SET repo = ?
			WHERE repo = (SELECT repo FROM offsite_targets WHERE id = ? AND role = ?)`, location, id, RoleRepo); err != nil {
			return fmt.Errorf("MoveNamedRepos: %w", err)
		}
		if _, err := tx.Exec(`UPDATE offsite_targets SET repo = ? WHERE id = ? AND role = ?`, location, id, RoleRepo); err != nil {
			return fmt.Errorf("MoveNamedRepos: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("MoveNamedRepos commit: %w", err)
	}
	return nil
}

// ItemsUsingNamedRepo counts the containers, VMs, file sets and ZFS items that
// currently point at this named repository. Used for display (the "n in use"
// badge) and to explain a refusal before it happens; the refusals themselves
// are enforced by DeleteNamedRepoIfUnused / SetNamedRepoLocationIfUnused, which
// re-count inside their own transaction so the answer cannot go stale between
// the two calls.
func (r *Repo) ItemsUsingNamedRepo(id string) (int, error) {
	var n int
	err := r.db.QueryRow(itemsUsingNamedRepoQ, id, id, id, id).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("ItemsUsingNamedRepo: %w", err)
	}
	return n, nil
}

// NamedRepoDomains returns, by named repository id, the domains that keep
// backups there: one of their items points at it, or their default home is it.
func (r *Repo) NamedRepoDomains() (map[string][]string, error) {
	rows, err := r.db.Query(`
		SELECT repo, 'containers' FROM targets      WHERE repo <> ''
		UNION SELECT repo, 'vms'   FROM vms          WHERE repo <> ''
		UNION SELECT repo, 'files' FROM file_sets    WHERE repo <> ''
		UNION SELECT repo, 'zfs'   FROM zfs_datasets WHERE repo <> ''
		UNION SELECT home, domain  FROM placement_defaults WHERE home <> ''
		ORDER BY 1, 2`)
	if err != nil {
		return nil, fmt.Errorf("NamedRepoDomains: %w", err)
	}
	defer rows.Close() //nolint:errcheck // read-only rows
	out := map[string][]string{}
	for rows.Next() {
		var id, domain string
		if err := rows.Scan(&id, &domain); err != nil {
			return nil, fmt.Errorf("NamedRepoDomains: %w", err)
		}
		out[id] = append(out[id], domain)
	}
	return out, rows.Err()
}

// GetOffsiteTarget returns the off-site REPLICATION DESTINATION (role =
// 'offsite') with the given id. The bool is false (with a zero OffsiteTarget)
// when no such row exists — including when id names a "primary" row: the
// off-site CRUD/test/delete handlers that call this must never read, edit,
// probe or delete a domain's remote-primary safety-config row through the
// off-site-target id surface (that row is reached only via
// PrimaryRemoteTarget/UpsertPrimaryRemoteTarget, keyed by domain, never id).
func (r *Repo) GetOffsiteTarget(id string) (OffsiteTarget, bool, error) {
	row := r.db.QueryRow(`
		SELECT `+offsiteTargetCols+`
		FROM offsite_targets WHERE id = ? AND role = ?`, id, RoleOffsite)
	t, err := scanOffsiteTarget(row)
	if errors.Is(err, sql.ErrNoRows) {
		return OffsiteTarget{}, false, nil
	}
	if err != nil {
		return OffsiteTarget{}, false, err
	}
	return t, true, nil
}

// DeleteOffsiteTarget removes the off-site REPLICATION DESTINATION (role =
// 'offsite') with the given id. It is a no-op (no error) if the row does not
// exist, or if id names a "primary" row — the off-site delete handler must
// never be able to remove a domain's remote-primary safety-config row (that
// row is removed only via DeletePrimaryRemoteTarget, keyed by domain).
// It is the import's path: a direct repository beside the target stays as a
// plain named repository, labelled lost and, at a remote location, off the
// premises.
func (r *Repo) DeleteOffsiteTarget(id string) error {
	if err := r.inTx(func(tx *sql.Tx) error { return deleteTargetKeepingDirectTx(tx, id) }); err != nil {
		return fmt.Errorf("DeleteOffsiteTarget: %w", err)
	}
	return nil
}

// deleteTargetKeepingDirectTx removes a target and its observations and turns
// its direct repository into a named repository of its own.
func deleteTargetKeepingDirectTx(tx *sql.Tx, id string) error {
	if err := releaseDirectTx(tx, id); err != nil {
		return err
	}
	if err := forgetDeletedTargetVerdictsTx(tx, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM offsite_targets WHERE id = ? AND role = ?`, id, RoleOffsite); err != nil {
		return err
	}
	if err := forgetSkippedTargetTx(tx, id, ""); err != nil {
		return err
	}
	return deleteTargetObservationsTx(tx, id)
}

// releaseDirectTx turns the direct repository of the target with the id into
// a named repository of its own, labelled lost.
func releaseDirectTx(tx *sql.Tx, id string) error {
	// A direct repository without a name of its own went by its target, so
	// it keeps that name, or its location when the target had none.
	//nolint:gosec // G202: remoteLocation is built from restic's scheme list, never from user text; every value travels as a parameter.
	_, err := tx.Exec(`UPDATE offsite_targets SET companion_of = '', companion_lost = 1,
		  off_premises = (`+remoteLocation("repo")+`),
		  name = CASE WHEN name <> '' THEN name
		              ELSE COALESCE(NULLIF((SELECT t.name FROM offsite_targets t WHERE t.id = ? AND t.role = ?), ''), repo) END
		WHERE role = ? AND companion_of = ? AND companion_of <> ''`, id, RoleOffsite, RoleRepo, id)
	return err
}

// ReleaseDirectOfGoneTarget turns the direct repository of a target that is
// gone into a named repository of its own, as removing the target would have.
func (r *Repo) ReleaseDirectOfGoneTarget(targetID string) error {
	err := r.inTx(func(tx *sql.Tx) error {
		var held bool
		if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM offsite_targets WHERE id = ? AND role = ?)`,
			targetID, RoleOffsite).Scan(&held); err != nil || held {
			return err
		}
		return releaseDirectTx(tx, targetID)
	})
	if err != nil {
		return fmt.Errorf("ReleaseDirectOfGoneTarget: %w", err)
	}
	return nil
}

// TargetUse is what keeps an offsite target from being deleted in the Off-site tab.
type TargetUse struct {
	CompanionID    string
	Items          int
	DefaultDomains []string
}

// InUse reports whether an item or a placement default still points at the
// target's direct repository.
func (u TargetUse) InUse() bool { return u.Items > 0 || len(u.DefaultDomains) > 0 }

// DeleteOffsiteTargetIfUnused is the Off-site tab's delete: in one transaction
// it removes the target, its direct repository and the target's observations,
// and writes nothing while an item or a default uses that repository.
func (r *Repo) DeleteOffsiteTargetIfUnused(id string) (TargetUse, error) {
	var use TargetUse
	tx, err := r.db.Begin()
	if err != nil {
		return use, fmt.Errorf("DeleteOffsiteTargetIfUnused: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // rollback after a successful commit is a no-op
	err = tx.QueryRow(`SELECT id FROM offsite_targets WHERE role = ? AND companion_of = ? AND companion_of <> ''`,
		RoleRepo, id).Scan(&use.CompanionID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return use, fmt.Errorf("DeleteOffsiteTargetIfUnused: %w", err)
	}
	if c := use.CompanionID; c != "" {
		if err := tx.QueryRow(itemsUsingNamedRepoQ, c, c, c, c).Scan(&use.Items); err != nil {
			return use, fmt.Errorf("DeleteOffsiteTargetIfUnused count: %w", err)
		}
		if use.DefaultDomains, err = placementDomainsUsingRepoTx(tx, c); err != nil {
			return use, fmt.Errorf("DeleteOffsiteTargetIfUnused defaults: %w", err)
		}
		if use.InUse() {
			return use, nil
		}
		if _, err := tx.Exec(`DELETE FROM offsite_targets WHERE id = ? AND role = ?`, c, RoleRepo); err != nil {
			return use, fmt.Errorf("DeleteOffsiteTargetIfUnused: %w", err)
		}
	}
	if err := forgetDeletedTargetVerdictsTx(tx, id); err != nil {
		return use, fmt.Errorf("DeleteOffsiteTargetIfUnused: %w", err)
	}
	if _, err := tx.Exec(`DELETE FROM offsite_targets WHERE id = ? AND role = ?`, id, RoleOffsite); err != nil {
		return use, fmt.Errorf("DeleteOffsiteTargetIfUnused: %w", err)
	}
	if err := forgetSkippedTargetTx(tx, id, ""); err != nil {
		return use, fmt.Errorf("DeleteOffsiteTargetIfUnused: %w", err)
	}
	if err := deleteTargetObservationsTx(tx, id); err != nil {
		return use, fmt.Errorf("DeleteOffsiteTargetIfUnused: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return use, fmt.Errorf("DeleteOffsiteTargetIfUnused commit: %w", err)
	}
	return use, nil
}

// PrimaryRemoteTarget returns the domain's "primary" row (issue #152: the
// remote-primary safety settings — bandwidth limits, append-only, growth
// budget — for when Settings.<Domain>Path is itself a restic remote), if one
// has been saved. The bool is false (with a zero OffsiteTarget) when the
// domain has never had its remote-primary safety settings configured — that is
// the common case (a local primary, or a remote primary nobody has opened the
// safety dialog for yet), not an error. At most one such row exists per
// domain (UpsertPrimaryRemoteTarget enforces it); this returns the first if
// more than one somehow exists (defensive — should be unreachable).
func (r *Repo) PrimaryRemoteTarget(domain string) (OffsiteTarget, bool, error) {
	row := r.db.QueryRow(`
		SELECT `+offsiteTargetCols+`
		FROM offsite_targets WHERE domain = ? AND role = ? ORDER BY created_at LIMIT 1`, domain, RolePrimary)
	t, err := scanOffsiteTarget(row)
	if errors.Is(err, sql.ErrNoRows) {
		return OffsiteTarget{}, false, nil
	}
	if err != nil {
		return OffsiteTarget{}, false, err
	}
	return t, true, nil
}

// UpsertPrimaryRemoteTarget creates or updates the domain's "primary" row (see
// PrimaryRemoteTarget). t.Domain and t.Role are stamped by this method (a
// caller-supplied value in either field is ignored), so callers only need to
// fill in Repo/CredsRef/StorageClass/Immutable/LimitUpload/LimitDownload/
// GrowthBudgetGB/Enabled. When a row already exists for the domain, its
// id/created_at are preserved (an update in place, exactly like
// UpsertOffsiteTarget's id-keyed upsert) rather than creating a second row.
func (r *Repo) UpsertPrimaryRemoteTarget(domain string, t OffsiteTarget) (OffsiteTarget, error) {
	existing, ok, err := r.PrimaryRemoteTarget(domain)
	if err != nil {
		return OffsiteTarget{}, fmt.Errorf("UpsertPrimaryRemoteTarget: read existing: %w", err)
	}
	t.Domain = domain
	t.Role = RolePrimary
	if ok {
		t.ID = existing.ID
		t.CreatedAt = existing.CreatedAt
	} else {
		t.ID = ""
		t.CreatedAt = 0
	}
	if t.Name == "" {
		t.Name = "Primary (remote)"
	}
	return r.UpsertOffsiteTarget(t)
}

// DeletePrimaryRemoteTarget removes the domain's "primary" row, if any (a
// no-op, no error, when none exists) — used when the operator clears a
// domain's remote-primary safety settings (e.g. switching the path back to a
// local folder).
func (r *Repo) DeletePrimaryRemoteTarget(domain string) error {
	if _, err := r.db.Exec(`DELETE FROM offsite_targets WHERE domain = ? AND role = ?`, domain, RolePrimary); err != nil {
		return fmt.Errorf("DeletePrimaryRemoteTarget: %w", err)
	}
	return nil
}

func scanOffsiteTarget(s scanner) (OffsiteTarget, error) {
	var t OffsiteTarget
	var immutable, enabled, lost, offPremises, riskAccepted int
	err := s.Scan(
		&t.ID, &t.Domain, &t.Name, &t.Repo, &t.Role, &t.CredsRef, &t.StorageClass, &immutable, &t.Schedule,
		&t.RetentionKeepLast, &t.RetentionKeepDaily, &t.RetentionKeepWeekly, &t.RetentionKeepMonthly,
		&t.LimitUpload, &t.LimitDownload, &t.GrowthBudgetGB, &enabled, &t.CreatedAt, &t.SortOrder,
		&t.CompanionOf, &lost, &offPremises, &t.RetentionKeepYearly, &t.Compression, &t.Provider, &t.DestinationID,
		&t.Own, &riskAccepted, &t.Connections,
	)
	if err != nil {
		return OffsiteTarget{}, fmt.Errorf("scanOffsiteTarget: %w", err)
	}
	t.Immutable = immutable != 0
	t.Enabled = enabled != 0
	t.CompanionLost = lost != 0
	t.OffPremises = offPremises != 0
	t.DeleteRiskAccepted = riskAccepted != 0
	return t, nil
}
