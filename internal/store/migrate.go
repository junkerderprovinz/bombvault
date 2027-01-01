package store

import (
	"database/sql"
	"fmt"
	"log"
	"strings"
	"time"
)

type migration struct {
	version int
	name    string
	sql     string

	// newInstall, when set, runs after sql on a database this run creates. It
	// gives a new installation a default an existing one is only asked about.
	newInstall string

	// alreadySatisfied, when non-nil, is asked BEFORE the body runs whether this
	// database already has what the body would create. On true, Migrate skips the
	// body and records the version as applied anyway — the version's intent is
	// met, so it must never be retried.
	//
	// It exists for one specific hazard, and should not be reached for otherwise
	// (a normal new migration gets a fresh number and runs unconditionally): a
	// migration whose BODY has already shipped under a DIFFERENT version number.
	// Migrate keys off the number alone, so such a body will run a second time on
	// databases that took it under the old number, and SQLite has no idempotent
	// form of `ALTER TABLE ... ADD COLUMN` to protect it — the second run fails
	// with "duplicate column name" and, since cmd/bombvault's run() returns a
	// migration error, the container does not start. See the NUMBERING HAZARD
	// note above v90.
	alreadySatisfied func(*sql.Tx) (bool, error)

	// report, when non-nil, reads before the body what the body is about to
	// change and returns a line for each, logged once the version commits.
	report func(*sql.Tx) ([]string, error)
}

// columnPresent reports whether table already has column. It is the probe behind
// every alreadySatisfied guard on an ADD COLUMN migration: the column is exactly
// what the body would add, so its presence is the same fact as "this body has
// already been applied here, under some number". pragma_table_info returns no
// rows for a table that does not exist, which reads correctly as "not present".
func columnPresent(table, column string) func(*sql.Tx) (bool, error) {
	return func(tx *sql.Tx) (bool, error) {
		var n int
		err := tx.QueryRow(
			`SELECT count(*) FROM pragma_table_info(?) WHERE name = ?`, table, column,
		).Scan(&n)
		if err != nil {
			return false, fmt.Errorf("probe %s.%s: %w", table, column, err)
		}
		return n > 0, nil
	}
}

// columnPresentOnAll reports whether every one of tables already has column. It
// backs an alreadySatisfied guard whose body alters more than one table: the
// guard can only call the body's intent as met once none of those tables is
// still missing what the body would add.
func columnPresentOnAll(column string, tables ...string) func(*sql.Tx) (bool, error) {
	return func(tx *sql.Tx) (bool, error) {
		for _, table := range tables {
			ok, err := columnPresent(table, column)(tx)
			if err != nil || !ok {
				return ok, err
			}
		}
		return true, nil
	}
}

// tablePresent reports whether a table exists. The CREATE TABLE bodies already
// carry IF NOT EXISTS, so this guard is not what keeps them safe to re-run; it
// is what lets such a migration be RECORDED as satisfied on a database that got
// the table under a different number, which is the same service columnPresent
// does for the ADD COLUMN bodies.
func tablePresent(table string) func(*sql.Tx) (bool, error) {
	return func(tx *sql.Tx) (bool, error) {
		var n int
		err := tx.QueryRow(
			`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table,
		).Scan(&n)
		if err != nil {
			return false, fmt.Errorf("probe table %s: %w", table, err)
		}
		return n > 0, nil
	}
}

// migrationRecorded reports whether a migration of this name was applied under
// any number, the guard for a body that changes rows rather than the schema.
func migrationRecorded(name string) func(*sql.Tx) (bool, error) {
	return func(tx *sql.Tx) (bool, error) {
		var n int
		err := tx.QueryRow(`SELECT count(*) FROM schema_migrations WHERE name = ?`, name).Scan(&n)
		if err != nil {
			return false, fmt.Errorf("probe migration %s: %w", name, err)
		}
		return n > 0, nil
	}
}

// ADDING A MIGRATION — and the one rule that got broken here:
//
// Take the next unused number, append at the end, never edit a body that has
// been in any image. "Shipped" does NOT mean "tagged": build.yml republishes
// ghcr.io/junkerderprovinz/bombvault:latest on EVERY push to main
// (type=raw,value=latest,enable={{is_default_branch}}) and the Unraid CA
// template installs :latest, so a migration is in users' databases the moment it
// lands on main — tag or no tag.
//
// It follows that when a merge finds the same number claimed by two branches,
// RENUMBERING IS NOT FREE. Migrate keys off the number, so moving a body to a
// different number means: on databases that recorded the old number, the body
// runs a SECOND time (fatal for ADD COLUMN), and whatever now owns the old
// number never runs at all. Give the newcomer a fresh number instead, and only
// where that is impossible — because both numberings are already in the field,
// which is exactly what happened at 89/90/91 — reach for alreadySatisfied plus a
// fresh-numbered idempotent recovery migration. See the NUMBERING HAZARD note
// above v90.
var migrations = []migration{
	{
		version: 1,
		name:    "initial_schema",
		sql: `
CREATE TABLE settings (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  encryption_enabled INTEGER NOT NULL DEFAULT 1,
  containers_enabled INTEGER NOT NULL DEFAULT 1,
  vms_enabled        INTEGER NOT NULL DEFAULT 0,
  flash_enabled      INTEGER NOT NULL DEFAULT 0,
  containers_path TEXT NOT NULL DEFAULT 'user/bombvault/container',
  vms_path        TEXT NOT NULL DEFAULT 'user/bombvault/vms',
  flash_path      TEXT NOT NULL DEFAULT 'user/bombvault/flash',
  containers_schedule TEXT NOT NULL DEFAULT 'off',
  vms_schedule        TEXT NOT NULL DEFAULT 'off',
  flash_schedule      TEXT NOT NULL DEFAULT 'off',
  default_language TEXT NOT NULL DEFAULT ''
);
INSERT INTO settings (id) VALUES (1);
CREATE TABLE targets (
  id TEXT PRIMARY KEY,
  container_name TEXT NOT NULL UNIQUE,
  appdata_paths TEXT NOT NULL,
  include_in_schedule INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL
);
CREATE TABLE runs (
  id TEXT PRIMARY KEY,
  target_id TEXT NOT NULL REFERENCES targets(id),
  kind TEXT NOT NULL,
  status TEXT NOT NULL,
  started_at INTEGER NOT NULL,
  finished_at INTEGER,
  snapshot_id TEXT,
  bytes INTEGER,
  error TEXT
);
CREATE INDEX idx_runs_target ON runs(target_id);
`,
	},
	{
		version: 2,
		name:    "target_definition",
		sql:     "ALTER TABLE targets ADD COLUMN definition TEXT NOT NULL DEFAULT '';",
	},
	{
		version: 3,
		name:    "auth_password",
		sql:     "ALTER TABLE settings ADD COLUMN auth_password_hash TEXT NOT NULL DEFAULT '';",
	},
	{
		version: 4,
		name:    "vms_table",
		sql: `CREATE TABLE vms (
  id                  TEXT    PRIMARY KEY,
  name                TEXT    NOT NULL UNIQUE,
  method              TEXT    NOT NULL DEFAULT 'graceful',
  include_in_schedule INTEGER NOT NULL DEFAULT 0,
  definition          TEXT    NOT NULL DEFAULT '',
  created_at          INTEGER NOT NULL
);`,
	},
	{
		// Relax the runs.target_id FK so VM targets can record runs in the same
		// table without a separate runs_vms table. SQLite cannot drop constraints
		// in place, so we recreate runs without the REFERENCES clause (data is
		// preserved via INSERT INTO ... SELECT). The idx_runs_target index is
		// recreated after the table swap.
		version: 5,
		name:    "runs_relax_fk",
		sql: `
PRAGMA foreign_keys=OFF;
CREATE TABLE runs_new (
  id          TEXT    PRIMARY KEY,
  target_id   TEXT    NOT NULL,
  kind        TEXT    NOT NULL,
  status      TEXT    NOT NULL,
  started_at  INTEGER NOT NULL,
  finished_at INTEGER,
  snapshot_id TEXT,
  bytes       INTEGER,
  error       TEXT
);
INSERT INTO runs_new SELECT id, target_id, kind, status, started_at, finished_at, snapshot_id, bytes, error FROM runs;
DROP TABLE runs;
ALTER TABLE runs_new RENAME TO runs;
CREATE INDEX IF NOT EXISTS idx_runs_target ON runs(target_id);
PRAGMA foreign_keys=ON;`,
	},
	{
		// Re-home the default backup paths under the user share:
		// host /mnt/user/bombvault/{container,vms,flash} (relative to the
		// /host/user mount). Only rows still holding the original v1 defaults are
		// updated, so any path a user already customised in Settings is preserved.
		version: 6,
		name:    "default_paths_user_share",
		sql: `
UPDATE settings SET containers_path = 'user/bombvault/container' WHERE containers_path = 'backups/bombvault/containers';
UPDATE settings SET vms_path        = 'user/bombvault/vms'       WHERE vms_path        = 'backups/bombvault/vms';
UPDATE settings SET flash_path      = 'user/bombvault/flash'     WHERE flash_path      = 'backups/bombvault/flash';`,
	},
	{
		// Retention keep-policy (all 0 = off) + the encrypted rclone config for
		// off-site repos.
		version: 7,
		name:    "retention_and_rclone",
		sql: `
ALTER TABLE settings ADD COLUMN retention_keep_last    INTEGER NOT NULL DEFAULT 0;
ALTER TABLE settings ADD COLUMN retention_keep_daily   INTEGER NOT NULL DEFAULT 0;
ALTER TABLE settings ADD COLUMN retention_keep_weekly  INTEGER NOT NULL DEFAULT 0;
ALTER TABLE settings ADD COLUMN retention_keep_monthly INTEGER NOT NULL DEFAULT 0;
ALTER TABLE settings ADD COLUMN rclone_conf            TEXT    NOT NULL DEFAULT '';`,
	},
	{
		// Per-container pre/post-backup hook commands.
		version: 8,
		name:    "target_hooks",
		sql: `
ALTER TABLE targets ADD COLUMN pre_hook  TEXT NOT NULL DEFAULT '';
ALTER TABLE targets ADD COLUMN post_hook TEXT NOT NULL DEFAULT '';`,
	},
	{
		// Per-container explicit backup-folder selection (container-translated
		// paths). Empty ('[]') means "use the automatic appdata detection".
		version: 9,
		name:    "target_selected_paths",
		sql:     "ALTER TABLE targets ADD COLUMN selected_paths TEXT NOT NULL DEFAULT '[]';",
	},
	{
		// Notification config (webhook / Matrix / Healthchecks), stored as an
		// AES-256-GCM-encrypted JSON blob (base64). Empty = notifications off.
		version: 10,
		name:    "settings_notify_conf",
		sql:     "ALTER TABLE settings ADD COLUMN notify_conf TEXT NOT NULL DEFAULT '';",
	},
	{
		// Other container names to stop for the duration of this container's backup
		// (e.g. a database), started again afterwards. JSON array; '[]' = none.
		version: 11,
		name:    "target_stop_containers",
		sql:     "ALTER TABLE targets ADD COLUMN stop_containers TEXT NOT NULL DEFAULT '[]';",
	},
	{
		// Cloud-backend credentials (S3 keys, restic-REST user/password) for
		// off-site repos, stored as an AES-256-GCM-encrypted JSON blob (base64),
		// like rclone_conf/notify_conf. Empty = none.
		version: 12,
		name:    "settings_cloud_conf",
		sql:     "ALTER TABLE settings ADD COLUMN cloud_conf TEXT NOT NULL DEFAULT '';",
	},
	{
		// Optional off-site repo per domain; a successful local backup is replicated
		// there with `restic copy`. Empty = no off-site copy. One column per domain
		// (SQLite ADD COLUMN is single-column), hence three migrations.
		version: 13,
		name:    "settings_containers_offsite",
		sql:     "ALTER TABLE settings ADD COLUMN containers_offsite TEXT NOT NULL DEFAULT '';",
	},
	{
		version: 14,
		name:    "settings_vms_offsite",
		sql:     "ALTER TABLE settings ADD COLUMN vms_offsite TEXT NOT NULL DEFAULT '';",
	},
	{
		version: 15,
		name:    "settings_flash_offsite",
		sql:     "ALTER TABLE settings ADD COLUMN flash_offsite TEXT NOT NULL DEFAULT '';",
	},
	{
		// Optional off-site replication schedule per domain. Empty = replicate
		// after every local backup; set = replicate only on this cadence.
		version: 16,
		name:    "settings_containers_offsite_schedule",
		sql:     "ALTER TABLE settings ADD COLUMN containers_offsite_schedule TEXT NOT NULL DEFAULT '';",
	},
	{
		version: 17,
		name:    "settings_vms_offsite_schedule",
		sql:     "ALTER TABLE settings ADD COLUMN vms_offsite_schedule TEXT NOT NULL DEFAULT '';",
	},
	{
		version: 18,
		name:    "settings_flash_offsite_schedule",
		sql:     "ALTER TABLE settings ADD COLUMN flash_offsite_schedule TEXT NOT NULL DEFAULT '';",
	},
	{
		version: 19,
		name:    "settings_offsite_retention_keep_last",
		sql:     "ALTER TABLE settings ADD COLUMN offsite_retention_keep_last INTEGER NOT NULL DEFAULT 0;",
	},
	{
		version: 20,
		name:    "settings_offsite_retention_keep_daily",
		sql:     "ALTER TABLE settings ADD COLUMN offsite_retention_keep_daily INTEGER NOT NULL DEFAULT 0;",
	},
	{
		version: 21,
		name:    "settings_offsite_retention_keep_weekly",
		sql:     "ALTER TABLE settings ADD COLUMN offsite_retention_keep_weekly INTEGER NOT NULL DEFAULT 0;",
	},
	{
		version: 22,
		name:    "settings_offsite_retention_keep_monthly",
		sql:     "ALTER TABLE settings ADD COLUMN offsite_retention_keep_monthly INTEGER NOT NULL DEFAULT 0;",
	},
	{
		// Repository-size history (per domain + source), sampled after a successful
		// backup. Drives the dashboard's size/dedup trend. raw_size = physical
		// (deduplicated + compressed) repo size; restore_size = logical size;
		// snapshots = snapshot count at sample time.
		version: 23,
		name:    "repo_stats",
		sql: `CREATE TABLE repo_stats (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  domain       TEXT    NOT NULL,
  source       TEXT    NOT NULL,
  at           INTEGER NOT NULL,
  raw_size     INTEGER NOT NULL,
  restore_size INTEGER NOT NULL,
  snapshots    INTEGER NOT NULL
);`,
	},
	{
		// Off-site transfer bandwidth caps (KiB/s) for restic's global
		// --limit-upload / --limit-download. 0 (the default) = unlimited, so the
		// WAN is never throttled until the user sets a cap.
		version: 24,
		name:    "settings_offsite_limit_upload",
		sql:     "ALTER TABLE settings ADD COLUMN offsite_limit_upload INTEGER NOT NULL DEFAULT 0;",
	},
	{
		version: 25,
		name:    "settings_offsite_limit_download",
		sql:     "ALTER TABLE settings ADD COLUMN offsite_limit_download INTEGER NOT NULL DEFAULT 0;",
	},
	{
		// Opt-in Prometheus /metrics endpoint for Grafana / Uptime Kuma scraping.
		// Default 0 (off): when disabled the endpoint returns 404 and is not served.
		version: 26,
		name:    "settings_metrics_enabled",
		sql:     "ALTER TABLE settings ADD COLUMN metrics_enabled INTEGER NOT NULL DEFAULT 0;",
	},
	{
		// Optional bearer token for /metrics. Empty (the default) = open (LAN trust
		// model, like /api/health); set = require Authorization: Bearer <token>.
		version: 27,
		name:    "settings_metrics_token",
		sql:     "ALTER TABLE settings ADD COLUMN metrics_token TEXT NOT NULL DEFAULT '';",
	},
	{
		// Restore-verification "drills": each row records one `restic check
		// --read-data-subset` run for a domain + source, proving the backup is
		// actually restorable. ok = 1 on success, 0 on failure; detail = a short
		// scrubbed reason (empty on success). Powers the "last verified restorable"
		// badge.
		version: 28,
		name:    "restore_drills",
		sql: `CREATE TABLE restore_drills (
  id     INTEGER PRIMARY KEY AUTOINCREMENT,
  domain TEXT    NOT NULL,
  source TEXT    NOT NULL,
  at     INTEGER NOT NULL,
  ok     INTEGER NOT NULL,
  detail TEXT    NOT NULL DEFAULT ''
);`,
	},
	{
		// Scheduled restore drills: enable flag, cadence (same grammar as the backup
		// schedules; 'off' = no scheduled drills), and the data subset percent each
		// drill reads back. Off by default (drills are expensive: they read real pack
		// data), so existing setups are unchanged until the user opts in.
		version: 29,
		name:    "settings_drills_enabled",
		sql:     "ALTER TABLE settings ADD COLUMN drills_enabled INTEGER NOT NULL DEFAULT 0;",
	},
	{
		version: 30,
		name:    "settings_drills_schedule",
		sql:     "ALTER TABLE settings ADD COLUMN drills_schedule TEXT NOT NULL DEFAULT 'off';",
	},
	{
		version: 31,
		name:    "settings_drills_subset_pct",
		sql:     "ALTER TABLE settings ADD COLUMN drills_subset_pct INTEGER NOT NULL DEFAULT 5;",
	},
	{
		// Acknowledgement that the user has downloaded + safely stored the
		// encryption-key recovery kit, so the dashboard nag can be dismissed.
		// Default 0 (the nag shows while encryption is on and this is unset).
		version: 32,
		name:    "settings_recovery_kit_ack",
		sql:     "ALTER TABLE settings ADD COLUMN recovery_kit_ack INTEGER NOT NULL DEFAULT 0;",
	},
	{
		// Default folder for "restore to a folder": a relative subpath under the
		// host mount that pre-fills the restore-to-folder picker (same style as the
		// backup-path settings). Extracts land under here unless the user picks
		// elsewhere.
		version: 33,
		name:    "settings_restore_folder",
		sql:     "ALTER TABLE settings ADD COLUMN restore_folder TEXT NOT NULL DEFAULT 'user/bombvault/restore';",
	},
	{
		// Per-domain "off-site repo is append-only (immutable)" flag: the far side
		// (e.g. rest-server --append-only) enforces it; BombVault then skips its own
		// off-site prune and refuses off-site deletes. One column per domain (SQLite
		// ADD COLUMN is single-column), hence three migrations.
		version: 34,
		name:    "settings_containers_offsite_immutable",
		sql:     "ALTER TABLE settings ADD COLUMN containers_offsite_immutable INTEGER NOT NULL DEFAULT 0;",
	},
	{
		version: 35,
		name:    "settings_vms_offsite_immutable",
		sql:     "ALTER TABLE settings ADD COLUMN vms_offsite_immutable INTEGER NOT NULL DEFAULT 0;",
	},
	{
		version: 36,
		name:    "settings_flash_offsite_immutable",
		sql:     "ALTER TABLE settings ADD COLUMN flash_offsite_immutable INTEGER NOT NULL DEFAULT 0;",
	},
	{
		// Off-site growth budget (GB): an append-only repo only ever grows, so this
		// caps how large it may get before a notification fires (detection, not
		// prevention). 0 = budget alarm off (the default).
		version: 37,
		name:    "settings_offsite_growth_budget_gb",
		sql:     "ALTER TABLE settings ADD COLUMN offsite_growth_budget_gb INTEGER NOT NULL DEFAULT 0;",
	},
	{
		// Cadence for the scheduled off-site tamper test (same grammar as the backup
		// schedules). Weekly by default so the "append-only is still enforced"
		// verdict never grows stale unnoticed.
		version: 38,
		name:    "settings_tamper_test_schedule",
		sql:     "ALTER TABLE settings ADD COLUMN tamper_test_schedule TEXT NOT NULL DEFAULT 'weekly Sun 04:30';",
	},
	{
		// Container the real-restore DR drill restores by default. Empty (the
		// default) = auto: the most recently successfully backed-up container.
		version: 39,
		name:    "settings_dr_drill_target",
		sql:     "ALTER TABLE settings ADD COLUMN dr_drill_target TEXT NOT NULL DEFAULT '';",
	},
	{
		// Off-site tamper-test history: each row is one active probe of the far
		// side's delete path. protected = 1 means the delete was refused (append-only
		// is actually enforced); detail carries the scrubbed status/error.
		version: 40,
		name:    "tamper_tests",
		sql: `CREATE TABLE IF NOT EXISTS tamper_tests (
  domain TEXT NOT NULL, at INTEGER NOT NULL,
  protected INTEGER NOT NULL,          -- 1 = delete was refused
  detail TEXT NOT NULL DEFAULT ''      -- scrubbed status/error
);`,
	},
	{
		// Off-site replication history: one row per `restic copy` run (begin/end,
		// outcome, scrubbed error). finished_at NULL = still running.
		version: 41,
		name:    "offsite_runs",
		sql: `CREATE TABLE IF NOT EXISTS offsite_runs (
  domain TEXT NOT NULL, started_at INTEGER NOT NULL, finished_at INTEGER,
  ok INTEGER NOT NULL DEFAULT 0, error TEXT NOT NULL DEFAULT ''
);`,
	},
	{
		// Drill kind: 'subset' = the existing `restic check --read-data-subset`
		// verification; 'dr' = a real sandbox restore from the off-site repo.
		version: 42,
		name:    "restore_drills_kind",
		sql:     "ALTER TABLE restore_drills ADD COLUMN kind TEXT NOT NULL DEFAULT 'subset';",
	},
	{
		// Covering indexes for the history tables' hot query shape: "latest row for
		// this domain" (tamper_tests, offsite_runs) and "latest drill for this
		// domain+source+kind" (restore_drills). Each lookup filters by domain (+source
		// +kind) and orders by the timestamp DESC, so these indexes let SQLite skip a
		// full-table scan as the history grows. IF NOT EXISTS keeps it idempotent.
		version: 43,
		name:    "history_indexes",
		sql: `CREATE INDEX IF NOT EXISTS idx_tamper_tests_domain_at ON tamper_tests(domain, at);
CREATE INDEX IF NOT EXISTS idx_offsite_runs_domain_started ON offsite_runs(domain, started_at);
CREATE INDEX IF NOT EXISTS idx_restore_drills_domain_source_kind_at ON restore_drills(domain, source, kind, at);`,
	},
	{
		// The `config` self-backup domain: BombVault backs up its own /config folder
		// (settings DB + rclone.conf + ssh keypair). Mirrors the flash domain's
		// settings columns. One ALTER per column (SQLite ADD COLUMN is single-column).
		version: 44, name: "settings_config_enabled",
		sql: "ALTER TABLE settings ADD COLUMN config_enabled INTEGER NOT NULL DEFAULT 0;",
	},
	{
		version: 45, name: "settings_config_path",
		sql: "ALTER TABLE settings ADD COLUMN config_path TEXT NOT NULL DEFAULT 'user/bombvault/config';",
	},
	{
		version: 46, name: "settings_config_schedule",
		sql: "ALTER TABLE settings ADD COLUMN config_schedule TEXT NOT NULL DEFAULT 'off';",
	},
	{
		version: 47, name: "settings_config_offsite",
		sql: "ALTER TABLE settings ADD COLUMN config_offsite TEXT NOT NULL DEFAULT '';",
	},
	{
		version: 48, name: "settings_config_offsite_schedule",
		sql: "ALTER TABLE settings ADD COLUMN config_offsite_schedule TEXT NOT NULL DEFAULT '';",
	},
	{
		version: 49, name: "settings_config_offsite_immutable",
		sql: "ALTER TABLE settings ADD COLUMN config_offsite_immutable INTEGER NOT NULL DEFAULT 0;",
	},
	{
		// Scheduled flash ZIP export (#28): after a successful flash backup, write
		// the snapshot out as a plain .zip to a user-chosen folder for off-server
		// sync. One ALTER per column (SQLite ADD COLUMN is single-column).
		version: 50, name: "settings_flash_zip_export_enabled",
		sql: "ALTER TABLE settings ADD COLUMN flash_zip_export_enabled INTEGER NOT NULL DEFAULT 0;",
	},
	{
		version: 51, name: "settings_flash_zip_export_path",
		sql: "ALTER TABLE settings ADD COLUMN flash_zip_export_path TEXT NOT NULL DEFAULT '';",
	},
	{
		version: 52, name: "settings_flash_zip_export_keep",
		sql: "ALTER TABLE settings ADD COLUMN flash_zip_export_keep INTEGER NOT NULL DEFAULT 0;",
	},
	{
		// Per-container restic --exclude patterns applied to this container's backup.
		// JSON array; '[]' = none. Owned by SetExcludes (never reset by Upsert).
		version: 53, name: "target_excludes",
		sql: "ALTER TABLE targets ADD COLUMN excludes TEXT NOT NULL DEFAULT '[]';",
	},
	{
		// Opt out of the scheduled off-site DR drill (#37). The DR drill re-downloads
		// the whole off-site snapshot each run (egress cost on metered clouds), so this
		// gates ONLY the scheduled off-site drill. DEFAULT 1 (ON) preserves current
		// behavior for upgraders + fresh installs.
		version: 54, name: "settings_offsite_drills_enabled",
		sql: "ALTER TABLE settings ADD COLUMN offsite_drills_enabled INTEGER NOT NULL DEFAULT 1;",
	},
	{
		// Per-container opt-in (#52): after a successful backup, pull the image and
		// recreate the container if a newer image exists. DEFAULT 0 (off) so
		// upgraders and fresh installs never auto-update unless the user enables it.
		version: 55, name: "target_update_after_backup",
		sql: "ALTER TABLE targets ADD COLUMN update_after_backup INTEGER NOT NULL DEFAULT 0;",
	},
	{
		// #55: remember which local repo destinations were successfully established,
		// so a repo that later fails to open (its backing store gone — e.g. a remote
		// share that mounts late at boot) is treated as "not mounted" instead of
		// re-initialised (which would write an empty repo shadowing the real one).
		// Lives in /config (always mounted), so it survives the unmounted window.
		version: 56, name: "established_repos",
		sql: "CREATE TABLE IF NOT EXISTS established_repos (repo TEXT PRIMARY KEY, created_at INTEGER NOT NULL DEFAULT 0);",
	},
	{
		// #56: after a post-backup container update, optionally remove the superseded
		// (old) image. DEFAULT 0 (off) — keeping the old image is what makes a
		// fresh-snapshot rollback cheap, so upgraders/fresh installs never prune unless
		// the user opts in.
		version: 57, name: "settings_prune_image_after_update",
		sql: "ALTER TABLE settings ADD COLUMN prune_image_after_update INTEGER NOT NULL DEFAULT 0;",
	},
	{
		// The `files` domain (#62): BombVault backs up arbitrary host folders as
		// named file sets. Mirrors the config domain's settings columns (v44–v49).
		// One ALTER per column (SQLite ADD COLUMN is single-column).
		version: 58, name: "settings_files_enabled",
		sql: "ALTER TABLE settings ADD COLUMN files_enabled INTEGER NOT NULL DEFAULT 0;",
	},
	{
		version: 59, name: "settings_files_path",
		sql: "ALTER TABLE settings ADD COLUMN files_path TEXT NOT NULL DEFAULT 'user/bombvault/files';",
	},
	{
		version: 60, name: "settings_files_schedule",
		sql: "ALTER TABLE settings ADD COLUMN files_schedule TEXT NOT NULL DEFAULT 'off';",
	},
	{
		version: 61, name: "settings_files_offsite",
		sql: "ALTER TABLE settings ADD COLUMN files_offsite TEXT NOT NULL DEFAULT '';",
	},
	{
		version: 62, name: "settings_files_offsite_schedule",
		sql: "ALTER TABLE settings ADD COLUMN files_offsite_schedule TEXT NOT NULL DEFAULT '';",
	},
	{
		version: 63, name: "settings_files_offsite_immutable",
		sql: "ALTER TABLE settings ADD COLUMN files_offsite_immutable INTEGER NOT NULL DEFAULT 0;",
	},
	{
		// The files domain's item table (#62): one row per named file set (a host
		// folder + optional restic --exclude patterns). `name` is the user-visible
		// label and the restic tag key (fileset:<Name>); `id` is stable so renames
		// never orphan run history (runs.target_id = file_sets.id).
		version: 64, name: "file_sets",
		sql: `CREATE TABLE file_sets (
  id         TEXT    PRIMARY KEY,
  name       TEXT    NOT NULL UNIQUE,
  path       TEXT    NOT NULL,
  excludes   TEXT    NOT NULL DEFAULT '[]',
  enabled    INTEGER NOT NULL DEFAULT 1,
  created_at INTEGER NOT NULL
);`,
	},
	{
		// Session-revocation epoch mixed into every session token's HMAC. Rotating
		// it (POST /api/logout-all) invalidates all outstanding session cookies at
		// once. '' (the default) is a valid legacy epoch, so existing sessions
		// survive the upgrade until the first rotation.
		version: 65, name: "settings_session_epoch",
		sql: "ALTER TABLE settings ADD COLUMN session_epoch TEXT NOT NULL DEFAULT '';",
	},
	{
		// Size cap (MB) for restic's persistent cache under /config (v6.7.0 pinned
		// RESTIC_CACHE_DIR there so the cache survives restarts — but it now grows
		// unbounded). 0 = no limit. The DEFAULT 4096 backfills existing rows AND
		// seeds fresh installs (a new DB replays this migration after the v1 seed
		// row), so both get the 4 GB cap without a separate defaults path.
		version: 66, name: "settings_restic_cache_max_mb",
		sql: "ALTER TABLE settings ADD COLUMN restic_cache_max_mb INTEGER NOT NULL DEFAULT 4096;",
	},
	{
		// "Checked, up to date" update signal per container (#52 follow-up): the
		// post-backup update check deliberately records NO run when nothing newer
		// exists (44 noise rows a night), which made "checked and current"
		// indistinguishable from "never reached". last_update_check stamps when the
		// check last completed; last_update_result carries its outcome
		// ('' = never, 'up-to-date', 'updated', 'failed'). Owned by SetUpdateCheck
		// (never reset by Upsert).
		version: 67, name: "targets_last_update_check",
		sql: `
ALTER TABLE targets ADD COLUMN last_update_check INTEGER NOT NULL DEFAULT 0;
ALTER TABLE targets ADD COLUMN last_update_result TEXT NOT NULL DEFAULT '';`,
	},
	{
		// Weekly digest notification: one summary message per week through the
		// existing notify fan-out (counts, backup bytes, off-site currency, top
		// failures). Off by default so existing setups are unchanged until the
		// user opts in; the schedule uses the shared cadence grammar.
		version: 68, name: "settings_digest",
		sql: `
ALTER TABLE settings ADD COLUMN digest_enabled INTEGER NOT NULL DEFAULT 0;
ALTER TABLE settings ADD COLUMN digest_schedule TEXT NOT NULL DEFAULT 'weekly Mon 08:00';`,
	},
	{
		// #106: private container-registry credentials for the post-backup update
		// pull (e.g. a sponsor-gated ghcr.io image). Stored like notify_conf /
		// cloud_conf: an AES-256-GCM-encrypted JSON array (base64) of
		// {host, username, token} entries. Empty = anonymous pulls only.
		version: 69, name: "settings_registry_auths",
		sql: "ALTER TABLE settings ADD COLUMN registry_auths TEXT NOT NULL DEFAULT '';",
	},
	{
		// Embeddable dashboard-widget token: the shared secret that authorizes
		// the session-free GET /widget page + GET /api/widget/data feed (the
		// iframe-embeddable mini activity log). Empty (the default) = the widget
		// feature is OFF and both endpoints fail closed with 403.
		version: 70, name: "settings_widget_token",
		sql: "ALTER TABLE settings ADD COLUMN widget_token TEXT NOT NULL DEFAULT '';",
	},
	{
		// Anacron-style catch-up for missed scheduled backups: when the server was
		// off across a scheduled fire (home boxes sleep at night), the missed
		// domain backup runs shortly after the next app start instead of silently
		// waiting a whole cadence period (RPO slowly going red). DEFAULT 1 (ON):
		// catching up is the behaviour a backup tool should have out of the box;
		// the toggle exists for setups where a boot-time backup is unwanted.
		version: 71, name: "settings_catch_up_missed",
		sql: "ALTER TABLE settings ADD COLUMN catch_up_missed INTEGER NOT NULL DEFAULT 1;",
	},
	{
		// Overdue-backup watchdog: a daily scheduled check that actively NOTIFIES
		// (via the existing notify fan-out) when a domain's backups are overdue —
		// today that state is only visible on the dashboard. DEFAULT 1 (ON): the
		// check is silent unless something is actually overdue AND notifications
		// are configured, so it is safe to enable for everyone.
		version: 72, name: "settings_watchdog_enabled",
		sql: "ALTER TABLE settings ADD COLUMN watchdog_enabled INTEGER NOT NULL DEFAULT 1;",
	},
	{
		// Watchdog once-per-episode memory: one row per domain the watchdog has
		// notified for, keyed by the last-success timestamp the overdue verdict was
		// based on. While that timestamp is unchanged the episode is the same and
		// no further notification fires; a new success changes it (or clears the
		// row via the recovery path), re-arming the watchdog for the next episode.
		version: 73, name: "watchdog_state",
		sql: `CREATE TABLE IF NOT EXISTS watchdog_state (
  domain          TEXT    PRIMARY KEY,
  notified_at     INTEGER NOT NULL,
  last_success_at INTEGER NOT NULL
);`,
	},
	{
		// Optional age public-key encryption for the plain export paths (tool-free
		// tar.gz / xml / zip exports; the restic repo is already encrypted). When
		// enabled, exports are sealed to the age recipients below and written with a
		// .age suffix. Recipients are PUBLIC keys (age1... or SSH), so they are not a
		// secret and are stored/returned as plain columns. Off by default so existing
		// setups produce byte-identical plaintext exports until the user opts in.
		version: 74, name: "settings_export_encrypt",
		sql: `
ALTER TABLE settings ADD COLUMN export_encrypt_enabled INTEGER NOT NULL DEFAULT 0;
ALTER TABLE settings ADD COLUMN export_age_recipients  TEXT    NOT NULL DEFAULT '';`,
	},
	{
		// Multi-off-site, stage 1 (data model only, behavior-preserving). Introduce
		// the off-site DESTINATION table `offsite_targets` (the plural successor to
		// the single-repo-per-domain Settings.*Offsite* columns, which are kept
		// intact for backward compatibility), add a target dimension to the off-site
		// history tables, and backfill exactly one 'Primary' target per domain that
		// currently has an off-site repo configured — stamping the existing history
		// rows with the new target's id so nothing is orphaned. Nothing consumes the
		// table in the live path yet; the engine/UI rewire lands in later stages.
		//
		// NAMING TRAP: `targets` already means backup SOURCES (containers). This is a
		// separate concept — off-site destinations — hence `offsite_targets` /
		// `offsite_target_id`, never a reuse of `targets`.
		//
		// storage_class is deliberately NOT backfilled: it lives inside the encrypted
		// cloud_conf blob, which this pure-SQL migration cannot decode (that needs the
		// app secret key). The row is created with storage_class='' and stage 2 copies
		// it once ModeFor becomes target-aware. All other values ARE backfilled.
		//
		// The ALTER TABLE ADD COLUMN steps run exactly once because the version gate
		// (schema_migrations) skips already-applied migrations, so no per-column
		// existence guard is needed (same as every other ADD COLUMN migration here).
		version: 75, name: "offsite_targets",
		sql: `
CREATE TABLE IF NOT EXISTS offsite_targets (
  id                     TEXT    PRIMARY KEY,
  domain                 TEXT    NOT NULL,
  name                   TEXT    NOT NULL DEFAULT '',
  repo                   TEXT    NOT NULL DEFAULT '',
  creds_ref              TEXT    NOT NULL DEFAULT '',
  storage_class          TEXT    NOT NULL DEFAULT '',
  immutable              INTEGER NOT NULL DEFAULT 0,
  schedule               TEXT    NOT NULL DEFAULT '',
  retention_keep_last    INTEGER NOT NULL DEFAULT 0,
  retention_keep_daily   INTEGER NOT NULL DEFAULT 0,
  retention_keep_weekly  INTEGER NOT NULL DEFAULT 0,
  retention_keep_monthly INTEGER NOT NULL DEFAULT 0,
  limit_upload           INTEGER NOT NULL DEFAULT 0,
  limit_download         INTEGER NOT NULL DEFAULT 0,
  growth_budget_gb       INTEGER NOT NULL DEFAULT 0,
  enabled                INTEGER NOT NULL DEFAULT 1,
  created_at             INTEGER NOT NULL DEFAULT 0,
  sort_order             INTEGER NOT NULL DEFAULT 0
);

ALTER TABLE offsite_runs   ADD COLUMN offsite_target_id TEXT NOT NULL DEFAULT '';
ALTER TABLE tamper_tests   ADD COLUMN offsite_target_id TEXT NOT NULL DEFAULT '';
ALTER TABLE restore_drills ADD COLUMN offsite_target_id TEXT NOT NULL DEFAULT '';
ALTER TABLE repo_stats     ADD COLUMN offsite_target_id TEXT NOT NULL DEFAULT '';

-- Backfill one 'Primary' target per domain with a non-empty off-site repo. Each
-- INSERT gets its own fresh 32-hex id (lower(hex(randomblob(16))) mirrors the
-- Go newID() format) and copies that domain's per-domain off-site repo/schedule/
-- immutable plus the GLOBAL retention/limits/growth-budget from the settings row.
INSERT INTO offsite_targets (id, domain, name, repo, creds_ref, storage_class, immutable, schedule,
  retention_keep_last, retention_keep_daily, retention_keep_weekly, retention_keep_monthly,
  limit_upload, limit_download, growth_budget_gb, enabled, created_at, sort_order)
SELECT lower(hex(randomblob(16))), 'containers', 'Primary', containers_offsite, '', '',
  containers_offsite_immutable, containers_offsite_schedule,
  offsite_retention_keep_last, offsite_retention_keep_daily, offsite_retention_keep_weekly, offsite_retention_keep_monthly,
  offsite_limit_upload, offsite_limit_download, offsite_growth_budget_gb, 1, strftime('%s','now'), 0
FROM settings WHERE id = 1 AND containers_offsite <> '';

INSERT INTO offsite_targets (id, domain, name, repo, creds_ref, storage_class, immutable, schedule,
  retention_keep_last, retention_keep_daily, retention_keep_weekly, retention_keep_monthly,
  limit_upload, limit_download, growth_budget_gb, enabled, created_at, sort_order)
SELECT lower(hex(randomblob(16))), 'vms', 'Primary', vms_offsite, '', '',
  vms_offsite_immutable, vms_offsite_schedule,
  offsite_retention_keep_last, offsite_retention_keep_daily, offsite_retention_keep_weekly, offsite_retention_keep_monthly,
  offsite_limit_upload, offsite_limit_download, offsite_growth_budget_gb, 1, strftime('%s','now'), 0
FROM settings WHERE id = 1 AND vms_offsite <> '';

INSERT INTO offsite_targets (id, domain, name, repo, creds_ref, storage_class, immutable, schedule,
  retention_keep_last, retention_keep_daily, retention_keep_weekly, retention_keep_monthly,
  limit_upload, limit_download, growth_budget_gb, enabled, created_at, sort_order)
SELECT lower(hex(randomblob(16))), 'flash', 'Primary', flash_offsite, '', '',
  flash_offsite_immutable, flash_offsite_schedule,
  offsite_retention_keep_last, offsite_retention_keep_daily, offsite_retention_keep_weekly, offsite_retention_keep_monthly,
  offsite_limit_upload, offsite_limit_download, offsite_growth_budget_gb, 1, strftime('%s','now'), 0
FROM settings WHERE id = 1 AND flash_offsite <> '';

INSERT INTO offsite_targets (id, domain, name, repo, creds_ref, storage_class, immutable, schedule,
  retention_keep_last, retention_keep_daily, retention_keep_weekly, retention_keep_monthly,
  limit_upload, limit_download, growth_budget_gb, enabled, created_at, sort_order)
SELECT lower(hex(randomblob(16))), 'config', 'Primary', config_offsite, '', '',
  config_offsite_immutable, config_offsite_schedule,
  offsite_retention_keep_last, offsite_retention_keep_daily, offsite_retention_keep_weekly, offsite_retention_keep_monthly,
  offsite_limit_upload, offsite_limit_download, offsite_growth_budget_gb, 1, strftime('%s','now'), 0
FROM settings WHERE id = 1 AND config_offsite <> '';

INSERT INTO offsite_targets (id, domain, name, repo, creds_ref, storage_class, immutable, schedule,
  retention_keep_last, retention_keep_daily, retention_keep_weekly, retention_keep_monthly,
  limit_upload, limit_download, growth_budget_gb, enabled, created_at, sort_order)
SELECT lower(hex(randomblob(16))), 'files', 'Primary', files_offsite, '', '',
  files_offsite_immutable, files_offsite_schedule,
  offsite_retention_keep_last, offsite_retention_keep_daily, offsite_retention_keep_weekly, offsite_retention_keep_monthly,
  offsite_limit_upload, offsite_limit_download, offsite_growth_budget_gb, 1, strftime('%s','now'), 0
FROM settings WHERE id = 1 AND files_offsite <> '';

-- Stamp the existing off-site history rows with their domain's new target id.
-- The EXISTS guard skips domains that got no target (empty repo), keeping the
-- NOT NULL column at its '' default there instead of writing a NULL.
UPDATE offsite_runs
   SET offsite_target_id = (SELECT ot.id FROM offsite_targets ot WHERE ot.domain = offsite_runs.domain)
 WHERE EXISTS (SELECT 1 FROM offsite_targets ot WHERE ot.domain = offsite_runs.domain);

UPDATE tamper_tests
   SET offsite_target_id = (SELECT ot.id FROM offsite_targets ot WHERE ot.domain = tamper_tests.domain)
 WHERE EXISTS (SELECT 1 FROM offsite_targets ot WHERE ot.domain = tamper_tests.domain);

UPDATE restore_drills
   SET offsite_target_id = (SELECT ot.id FROM offsite_targets ot WHERE ot.domain = restore_drills.domain)
 WHERE source = 'offsite'
   AND EXISTS (SELECT 1 FROM offsite_targets ot WHERE ot.domain = restore_drills.domain);

UPDATE repo_stats
   SET offsite_target_id = (SELECT ot.id FROM offsite_targets ot WHERE ot.domain = repo_stats.domain)
 WHERE source = 'offsite'
   AND EXISTS (SELECT 1 FROM offsite_targets ot WHERE ot.domain = repo_stats.domain);

-- Covering indexes on the new target dimension, parallel to the v43 domain
-- indexes (tamper_tests, offsite_runs, restore_drills), so target-scoped
-- "latest row" lookups skip a full scan once stage 2 queries per target.
CREATE INDEX IF NOT EXISTS idx_tamper_tests_target_at ON tamper_tests(offsite_target_id, at);
CREATE INDEX IF NOT EXISTS idx_offsite_runs_target_started ON offsite_runs(offsite_target_id, started_at);
CREATE INDEX IF NOT EXISTS idx_restore_drills_target_source_kind_at ON restore_drills(offsite_target_id, source, kind, at);`,
	},
	{
		// Receiver dashboard (read-only off-site RECEIVER monitoring). A box that
		// RECEIVES immutable off-site copies registers the received repo here and
		// monitors it READ-ONLY: snapshot inventory grouped by source, an independent
		// restic check on the receiving hardware, and dead-mans-switch alerting. The
		// SENDING instance's APP_KEY is stored ENCRYPTED at rest (internal/secret) in
		// app_key_enc and is only ever decrypted in-engine — never logged, never
		// returned in the clear. last_check_ok is nullable (NULL = never checked yet).
		//
		// receiver_enabled gates the whole feature (default 0 = off), exactly like the
		// files/vms domain toggles. It is added in the same migration so the settings
		// row and the table land together.
		version: 76, name: "received_repos",
		sql: `
CREATE TABLE IF NOT EXISTS received_repos (
  id                   TEXT    PRIMARY KEY,
  name                 TEXT    NOT NULL DEFAULT '',
  repo                 TEXT    NOT NULL DEFAULT '',
  app_key_enc          BLOB    NOT NULL DEFAULT x'',
  dead_man_hours       INTEGER NOT NULL DEFAULT 26,
  check_cadence        TEXT    NOT NULL DEFAULT 'off',
  read_data_percent    INTEGER NOT NULL DEFAULT 0,
  last_check_at        INTEGER NOT NULL DEFAULT 0,
  last_check_ok        INTEGER,                       -- nullable: NULL = never checked
  last_check_error     TEXT    NOT NULL DEFAULT '',
  last_check_read_data INTEGER NOT NULL DEFAULT 0,
  enabled              INTEGER NOT NULL DEFAULT 1,
  created_at           INTEGER NOT NULL DEFAULT 0,
  sort_order           INTEGER NOT NULL DEFAULT 0
);

ALTER TABLE settings ADD COLUMN receiver_enabled INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		// Receiver dead-mans-switch episode memory (one row per stale SOURCE on a
		// received repo), so the scheduled receiver check alerts ONCE per stale
		// episode instead of every tick — the exact once-per-episode discipline
		// watchdog_state gives the overdue-backup watchdog. based_on is the newest
		// snapshot time (unix) the stale verdict was taken against: while it is
		// unchanged the source is still in the SAME episode and the receiver stays
		// quiet; a newer snapshot (the source recovered) changes it or clears the row,
		// re-arming the alert. Keyed by (received_repo_id, source). Integrity alerts
		// need no state here — they debounce off received_repos.last_check_ok.
		version: 77, name: "received_alert_state",
		sql: `
CREATE TABLE IF NOT EXISTS received_alert_state (
  received_repo_id TEXT    NOT NULL,
  source           TEXT    NOT NULL,
  notified_at      INTEGER NOT NULL,
  based_on         INTEGER NOT NULL,
  PRIMARY KEY (received_repo_id, source)
);`,
	},
	{
		// Per-container manual backup order (#119): the explicit sequence a scheduled
		// or multi-select batch run processes containers in. 0 (the default) means
		// "unordered" — those containers keep the existing most-overdue-first order as
		// the tiebreak, so existing setups are byte-for-byte unchanged until the user
		// assigns explicit orders. Owned by SetBackupOrder (never reset by UpsertTarget).
		version: 78, name: "target_backup_order",
		sql: "ALTER TABLE targets ADD COLUMN backup_order INTEGER NOT NULL DEFAULT 0;",
	},
	{
		// Health-gated ordered restart of the "stop other containers during backup"
		// set (#119). restart_health_wait DEFAULT 1 (ON): after a backup the stopped
		// dependencies are brought back in compose depends_on order and, with this on,
		// the restart WAITS for each to become healthy (or Running plus a short grace
		// when it has no healthcheck) before starting the containers that depend on it,
		// so a dependency is never beaten to a start by the service that needs it. The
		// depends_on ordering itself is always applied, independent of this flag.
		// restart_health_timeout_sec DEFAULT 120 caps that per-container wait, after
		// which the restart warns and proceeds so the backup flow never hangs.
		version: 79, name: "settings_restart_health_wait",
		sql: `
ALTER TABLE settings ADD COLUMN restart_health_wait        INTEGER NOT NULL DEFAULT 1;
ALTER TABLE settings ADD COLUMN restart_health_timeout_sec INTEGER NOT NULL DEFAULT 120;`,
	},
	{
		// After BombVault recreates a container in the post-backup update step (#116),
		// Unraid's Docker tab still shows a stale "update available" banner because
		// Unraid did not perform the update and never refreshed its cached status file.
		// reconcile_unraid_update_status DEFAULT 1 (ON): BombVault asks Unraid to run
		// its OWN update-status recheck for that container over the existing host SSH
		// link, so Unraid rewrites the file itself (never a racing BombVault write).
		// Best-effort and non-fatal, so a reconcile failure never affects the backup.
		version: 80, name: "settings_reconcile_unraid_update_status",
		sql: "ALTER TABLE settings ADD COLUMN reconcile_unraid_update_status INTEGER NOT NULL DEFAULT 1;",
	},
	{
		// Per-item schedule overrides (#121). An OPT-IN feature: per_item_schedules
		// DEFAULT 0 (off) keeps the per-domain schedule authoritative for everyone, so
		// existing setups are byte-for-byte unchanged. schedule_cadence on targets/vms
		// is an OPTIONAL per-item cadence (same grammar as the domain schedules); '' (the
		// default) means "use the domain default exactly as today". Only consulted when
		// per_item_schedules is on. Owned by SetScheduleCadence/SetVMScheduleCadence
		// (never reset by UpsertTarget/UpsertVMTarget).
		version: 81, name: "per_item_schedules",
		sql: `
ALTER TABLE settings ADD COLUMN per_item_schedules INTEGER NOT NULL DEFAULT 0;
ALTER TABLE targets  ADD COLUMN schedule_cadence   TEXT    NOT NULL DEFAULT '';
ALTER TABLE vms      ADD COLUMN schedule_cadence   TEXT    NOT NULL DEFAULT '';`,
	},
	{
		// #119, VMs: give VMs the same explicit manual backup order that containers
		// have (targets.backup_order, v78). 0 (the default) means "unordered" — those
		// VMs keep the existing name-order tiebreak, so existing setups are unchanged
		// until the user assigns explicit orders. Owned by SetVMBackupOrders (never
		// reset by UpsertVMTarget).
		version: 82, name: "vm_backup_order",
		sql: "ALTER TABLE vms ADD COLUMN backup_order INTEGER NOT NULL DEFAULT 0;",
	},
	{
		// #126: acknowledged lets the dashboard's error panel dismiss a failed run
		// from the UI (per-group "Resolve" or "Mark all resolved") without editing
		// SQLite by hand. DEFAULT 0 (unacknowledged) keeps every existing failed run
		// counted until the user resolves it.
		version: 83, name: "runs_acknowledged",
		sql: "ALTER TABLE runs ADD COLUMN acknowledged INTEGER NOT NULL DEFAULT 0;",
	},
	{
		// v8.0.0, VM DR drills: the VM the real-restore DR drill restores, mirroring
		// dr_drill_target (v39) for containers. Empty (the default) = auto: the most
		// recently successfully backed-up VM.
		version: 84, name: "settings_dr_drill_target_vm",
		sql: "ALTER TABLE settings ADD COLUMN dr_drill_target_vm TEXT NOT NULL DEFAULT '';",
	},
	{
		// #141: named, per-off-site-target S3/restic-REST credential sets ("stage 2",
		// see offsite_targets.CredsRef's doc comment from v75/offsite_targets). Every
		// existing off-site target keeps working unchanged (CredsRef stays empty =
		// the shared/global cloud_conf creds, today's behavior) — this only adds the
		// STORAGE for additional named sets a target can opt into. cloud_cred_sets is
		// an AES-256-GCM-encrypted JSON array (base64), same at-rest treatment as
		// cloud_conf. Empty (the default) = no additional sets defined yet.
		version: 85, name: "settings_cloud_cred_sets",
		sql: "ALTER TABLE settings ADD COLUMN cloud_cred_sets TEXT NOT NULL DEFAULT '';",
	},
	{
		// v8.0.0, Fleet view: a registry of peer BombVault instances this instance
		// polls (read-only) for their protection status. Mirrors received_repos (v76)
		// in shape: a named row with a location + encrypted credential + last-poll-
		// verdict columns. token_enc holds the PEER's fleet_token (the credential this
		// instance presents when polling that peer), encrypted at rest like
		// received_repos.app_key_enc — never logged, never returned in the clear.
		// last_poll_domains_json caches the peer's most recent DomainStatusEntry[]
		// response verbatim, so the Fleet page can render a peer's scorecard without
		// a live round-trip on every page load.
		//
		// fleet_enabled gates the whole feature (default 0 = off), same as
		// receiver_enabled. instance_name is this instance's own display name,
		// reported to polling peers. fleet_token is this instance's own credential
		// that PEERS present to poll THIS instance — mirrors widget_token exactly
		// (empty = feature off, fails closed). All three land in this migration so
		// the table and the settings row arrive together.
		version: 86, name: "fleet_peers",
		sql: `
CREATE TABLE IF NOT EXISTS fleet_peers (
  id                      TEXT    PRIMARY KEY,
  name                    TEXT    NOT NULL DEFAULT '',
  url                     TEXT    NOT NULL DEFAULT '',
  token_enc               BLOB    NOT NULL DEFAULT x'',
  enabled                 INTEGER NOT NULL DEFAULT 1,
  last_poll_at            INTEGER NOT NULL DEFAULT 0,
  last_poll_ok            INTEGER,                       -- nullable: NULL = never polled
  last_poll_error         TEXT    NOT NULL DEFAULT '',
  last_poll_instance_name TEXT    NOT NULL DEFAULT '',
  last_poll_version       TEXT    NOT NULL DEFAULT '',
  last_poll_domains_json  TEXT    NOT NULL DEFAULT '',
  created_at              INTEGER NOT NULL DEFAULT 0,
  sort_order              INTEGER NOT NULL DEFAULT 0
);

ALTER TABLE settings ADD COLUMN fleet_enabled INTEGER NOT NULL DEFAULT 0;
ALTER TABLE settings ADD COLUMN instance_name TEXT NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN fleet_token TEXT NOT NULL DEFAULT '';`,
	},
	{
		// v8.0.0, Mesh off-site: a peer's OFFER of its own off-site storage (a
		// rest-server it is deploying), received over the same self-gated fleet
		// endpoint /api/fleet/status uses. BombVault still never hosts storage
		// itself (see the deploy-snippet feature) — this only carries the
		// connection details a peer proposes, for this instance's admin to review
		// and, on accept, turn into a normal named CloudCredSet + OffsiteTarget
		// (both already-existing mechanisms). rest_password_enc is the peer-
		// generated one-time rest-server password, encrypted at rest with THIS
		// instance's APP_KEY, exactly like fleet_peers.token_enc.
		version: 87, name: "mesh_offers",
		sql: `
CREATE TABLE IF NOT EXISTS mesh_offers (
  id                TEXT    PRIMARY KEY,
  from_name         TEXT    NOT NULL DEFAULT '',
  suggested_domain  TEXT    NOT NULL DEFAULT '',
  repo              TEXT    NOT NULL DEFAULT '',
  rest_user         TEXT    NOT NULL DEFAULT '',
  rest_password_enc BLOB    NOT NULL DEFAULT x'',
  status            TEXT    NOT NULL DEFAULT 'pending',
  received_at       INTEGER NOT NULL DEFAULT 0,
  sort_order        INTEGER NOT NULL DEFAULT 0
);`,
	},
	{
		// v8.1.0, issue #152: "use S3/restic (etc) as primary repo". A domain's
		// primary Backup Path (Settings.<Domain>Path) already accepts a raw restic
		// remote URL (s3:/rest:/sftp:/b2:/rclone:...) and restic backs up to it
		// directly — nothing about resolveRepo changes. What was missing is a place
		// to store the SAFETY settings (bandwidth limits, append-only/tamper-test
		// protection, growth-budget alarm) off-site destinations already get, for
		// when a domain's primary happens to be remote.
		//
		// Rather than a parallel table, this generalizes offsite_targets itself: a
		// new role column distinguishes a replication DESTINATION (role='offsite',
		// every existing row backfilled to it — the only role that existed before
		// this migration) from a domain's own remote-PRIMARY safety config
		// (role='primary', at most one row per domain, never a replication target).
		// See store.OffsiteTarget.Role's doc comment for the full contract and
		// internal/api's primaryRemoteTarget for how it is consumed.
		version: 88, name: "offsite_targets_role",
		sql: `ALTER TABLE offsite_targets ADD COLUMN role TEXT NOT NULL DEFAULT 'offsite';`,
	},
	{
		// #166, "every N days" for the drills / tamper-test / digest schedules.
		// The scheduler implements an everyN cadence as a DAILY cron trigger
		// wrapped in a due-gate that asks "when did this last run?" and returns
		// early when the interval has not elapsed. The five BACKUP domains answer
		// that from `runs` (LastSuccessful<Domain>Backup); these three had no
		// last-run fact at all, so everyN there degraded into firing every day —
		// which for the drill schedule means a real DR restore nightly. That is
		// why the API rejected everyN for them rather than shipping it.
		//
		// This table is that missing fact: one row per self-recording scheduled
		// job, holding the unix second its last pass ran. Deliberately NOT derived
		// from the adjacent per-result tables (restore_drills, tamper_tests): those
		// also collect MANUAL single-domain runs, so a user clicking "Verify now"
		// on one domain would suppress the scheduled pass across ALL domains — the
		// silent-skip failure this feature exists to avoid. Only the scheduled job
		// writes here, so the gate measures exactly what it claims to measure.
		//
		// A missing row reads as "this scheduled job has never run" (a definite
		// answer, not an unknown) and lets the first trigger after enabling
		// proceed, matching what the five backup domains already do for a
		// never-backed-up domain. A failing QUERY is the unknown, and the
		// scheduler's due-gate skips on it. See store.LastScheduleJobRun.
		version: 89, name: "schedule_job_runs",
		sql: `CREATE TABLE IF NOT EXISTS schedule_job_runs (
  job TEXT    PRIMARY KEY,
  at  INTEGER NOT NULL DEFAULT 0
);`,
	},
	{
		// NUMBERING HAZARD (corrects the merge commit daffac18 and the earlier
		// version of this note, both of which got the premise wrong):
		//
		// This migration and the one after it were authored on main as v89 and
		// v90 (commit 9ab1401b), at the same time as schedule_job_runs above took
		// v89 on the feature branch. The merge kept schedule_job_runs at 89 and
		// shifted this pair to 90/91, justified by "both lines were unreleased —
		// the newest tag, v7.12.1, tops out at v88 — so no shipped database
		// carries either 89".
		//
		// THAT JUSTIFICATION WAS FALSE. A release TAG is not what users run.
		// .github/workflows/build.yml publishes ghcr.io/.../bombvault:latest on
		// every push to main (`type=raw,value=latest,enable={{is_default_branch}}`)
		// and BombVault's own Unraid CA template installs :latest, so from the
		// moment 9ab1401b landed on main, ordinary users' databases carried
		// main's numbering: 89 = settings_everything, 90 = runs_group_id.
		//
		// Two distinct consequences follow, and both are handled here rather than
		// by renumbering again (renumbering is what caused this, and by now BOTH
		// numberings are in the field — no assignment of 89/90/91 can be correct
		// for every database):
		//
		//  1. A NUMBER THAT SHIPPED WITH A DIFFERENT BODY is skipped forever on
		//     the databases that recorded it. A :latest database has 89 recorded
		//     as settings_everything, so this build's v89 (schedule_job_runs) never
		//     runs there and the table would be missing for good. Recovered by
		//     v92 below, which carries a fresh number nobody has recorded and a
		//     body that is idempotent in plain SQL (CREATE ... IF NOT EXISTS).
		//
		//  2. A BODY THAT SHIPPED UNDER A DIFFERENT NUMBER runs a second time on
		//     the databases that already took it. `ALTER TABLE ... ADD COLUMN`
		//     has no idempotent form in SQLite, so the retry aborts Migrate with
		//     "duplicate column name" and cmd/bombvault's run() turns that into a
		//     failed boot. Handled by the alreadySatisfied guards on this
		//     migration and the next: they detect the column and record the
		//     version without re-running the body.
		//
		// Nothing here is unconditional-by-luck: every reachable database state is
		// constructed for real and driven through Migrate in
		// migrate_upgrade_internal_test.go.
		//
		// "Backup Everything": a 6th, independent pseudo-domain that runs
		// containers/vms/flash/files/config in sequence and fires a dead-man's-
		// switch-style post-hook exactly once when the pass completes. Its own
		// cadence column mirrors the five domains' own *_schedule columns (e.g.
		// config_schedule from v46); 'off' keeps it fully inert by default — it
		// does not replace or gate the five existing schedules. The pre/post-hook
		// columns are plain `sh -c` command strings, same mechanism as the
		// existing per-container targets.pre_hook/post_hook (v8), but run in
		// BombVault's OWN container (there is no single target container for a
		// whole-pass hook). Empty hooks (the default) = no hook configured.
		version: 90, name: "settings_everything",
		// Shipped as main's v89. A database that recorded 89 = settings_everything
		// and then stopped before main's v90 committed (the two are separate
		// transactions, so a power cut or a killed container between them leaves
		// exactly that state) reaches this migration with the three columns
		// already there; without the guard the ALTER aborts the boot.
		alreadySatisfied: columnPresent("settings", "everything_schedule"),
		sql: `
ALTER TABLE settings ADD COLUMN everything_schedule  TEXT NOT NULL DEFAULT 'off';
ALTER TABLE settings ADD COLUMN everything_pre_hook  TEXT NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN everything_post_hook TEXT NOT NULL DEFAULT '';`,
	},
	{
		// "Backup Everything" run grouping: group_id lets every child run a pass
		// produces (one per domain) be traced back to the parent "everything" run
		// that triggered it, stamped through the existing backup.Runs.Start choke
		// point every domain orchestrator already calls (runsAdapter/
		// startedRunsAdapter), via the new SetRunGroup. '' (the default) means "not
		// part of a group" — every run created before this feature, and every run
		// outside a Backup Everything pass, is byte-for-byte unaffected.
		// idx_runs_group supports the group-scoped lookup this and future
		// group_id-aware queries need.
		version: 91, name: "runs_group_id",
		// Shipped as main's v90, so every :latest database already has the column
		// and 91 is NOT recorded there — this body would run a second time. That
		// is the exact failure this branch shipped with: "migrate: apply v91
		// (runs_group_id): SQL logic error: duplicate column name: group_id (1)",
		// returned from run() in cmd/bombvault/main.go, i.e. the appliance does
		// not boot. The index is re-established unconditionally by v92, so
		// skipping this whole body loses nothing.
		alreadySatisfied: columnPresent("runs", "group_id"),
		sql: `
ALTER TABLE runs ADD COLUMN group_id TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_runs_group ON runs(group_id);`,
	},
	{
		// RENUMBERING RECOVERY for the contested 89/90 numbers (see the NUMBERING
		// HAZARD note above v90). A fresh number nobody in the field has recorded,
		// so it runs exactly once on every database that exists, whichever
		// numbering that database was born under — and a body that is idempotent
		// in plain SQL, so running it where the objects already exist is a no-op.
		//
		// It re-establishes the two schema objects that a contested number can
		// otherwise swallow:
		//
		//   schedule_job_runs — v89 on this line, but 89 is already recorded as
		//   settings_everything on any database that came through main's :latest,
		//   so v89 never runs there. Without this the table stays missing forever,
		//   LastScheduleJobRun errors, and the everyN due-gate silently skips
		//   every drills / tamper-test / digest pass (#166).
		//
		//   idx_runs_group — created by v91's body, which the guard above skips on
		//   databases that already have runs.group_id.
		//
		// Keep this migration idempotent and keep it LAST-of-its-kind: it is a
		// recovery step for a specific historical collision, not a general dumping
		// ground. New schema work gets its own new number and runs unconditionally.
		version: 92, name: "renumbering_recovery",
		sql: `
CREATE TABLE IF NOT EXISTS schedule_job_runs (
  job TEXT    PRIMARY KEY,
  at  INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_runs_group ON runs(group_id);`,
	},
	{
		// "This run reached its own conclusion", as a structural fact rather than
		// an inference. finished_at does not carry it: ReapInterruptedRuns (global,
		// unconditional, every startup) and FailRunningRun (the panic path) both
		// stamp finished_at on a run that NEVER completed, purely to close out a row
		// a dead process left 'running'.
		//
		// LastEverythingPass is where that bites. It deliberately does not filter on
		// status = 'success' (a whole-server pass with one persistently failing item
		// must still count, or it runs every night instead of every N days), so
		// without this column a reboot 40 minutes into a nightly pass leaves a
		// finished_at the everyN gate reads as "the pass ran" — and the anacron
		// catch-up reads the same way, since the stamp lies after the missed fire.
		// A whole interval of whole-server backups, skipped silently.
		//
		// Written by FinishRun alone, which is what makes it fail SAFE: a writer
		// that closes a row without concluding it — the two above, and any added
		// later — leaves the DEFAULT 0 and the gate opens, instead of every future
		// writer having to remember to mark itself.
		//
		// The backfill is the only place the reap marker string is matched, and only
		// because rows written before this column existed carry no structural signal
		// at all. It keeps the upgrade behaviour-preserving rather than granting
		// every installation one extra whole-server pass.
		version: 93, name: "runs_completed",
		sql: `
ALTER TABLE runs ADD COLUMN completed INTEGER NOT NULL DEFAULT 0;
UPDATE runs SET completed = 1
 WHERE finished_at IS NOT NULL
   AND (error IS NULL OR error <> 'interrupted (BombVault restarted mid-run)');`,
	},
	{
		// The OTHER half of the renumbering recovery. v92 restored what a
		// :latest-numbered database lost from THIS build's v89 (schedule_job_runs
		// and idx_runs_group), but not the mirror case: a database that recorded 90
		// with the other body skips this build's v90 — settings_everything — for
		// good, and v92 does not create those three columns. getSettings selects
		// them by name, so such a database fails to read its settings at all.
		//
		// A fresh number nobody has recorded, so it runs exactly once everywhere,
		// and the same columnPresent guard v90 carries makes it a no-op on the
		// databases that already have the columns. Same recovery shape as v92,
		// same rule: this is a repair for a specific historical collision, not a
		// place to put new schema work.
		version: 94, name: "renumbering_recovery_settings_everything",
		alreadySatisfied: columnPresent("settings", "everything_schedule"),
		sql: `
ALTER TABLE settings ADD COLUMN everything_schedule  TEXT NOT NULL DEFAULT 'off';
ALTER TABLE settings ADD COLUMN everything_pre_hook  TEXT NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN everything_post_hook TEXT NOT NULL DEFAULT '';`,
	},
	{
		// v93's backfill excluded ONE of the two writers that close a row without
		// concluding it. Its own comment names both — ReapInterruptedRuns and
		// FailRunningRun — but the WHERE clause only filtered the reap marker, so
		// every run closed by the panic path was backfilled as completed = 1.
		//
		// That is the exact signal LastEverythingPass reads. A whole-server pass
		// that died in a panic therefore counted as "the pass ran", and the everyN
		// gate skipped the next interval's worth of whole-server backups — the
		// failure mode v93 was written to prevent, reintroduced by its own
		// backfill.
		//
		// A correction rather than an edit to v93: that migration is recorded in
		// the field, so changing its body would fix nobody. Matching on the message
		// FailRunningRun writes is the same last-resort technique v93's own
		// backfill uses, and for the same reason — rows written before the column
		// existed carry no structural signal. Anchored with LIKE '...%' because the
		// panic value is appended to it.
		version: 95, name: "runs_completed_panic_correction",
		sql: `
UPDATE runs SET completed = 0
 WHERE completed = 1
   AND error LIKE 'internal error (recovered panic):%';`,
	},
	{
		// backup_cores caps the CPU threads each restic child may use ([558],
		// issue #189). 0 = every core, which is restic's own default, so every
		// existing installation keeps behaving exactly as it did.
		version: 96, name: "settings_backup_cores",
		alreadySatisfied: columnPresent("settings", "backup_cores"),
		sql:              "ALTER TABLE settings ADD COLUMN backup_cores INTEGER NOT NULL DEFAULT 0;",
	},
	{
		// display_prefs holds the look of the interface (theme, accent, palette,
		// motion, shape, the three label modes, language, advanced view) so it
		// survives a browser (issue #191). Reported by manilx, who clears
		// Firefox's site data to fix an unrelated VNC problem and had to rebuild
		// his view every time.
		//
		// ONE column holding a JSON object, not ten columns. These values are
		// only ever read and written as a set by one client, none of them is
		// queried, and the set grows whenever the interface gains an axis; ten
		// columns would mean a migration per axis for data the server never
		// looks inside. Empty string means "nothing stored yet", which is what
		// lets a first load seed the server from whatever the browser already
		// had instead of resetting the user to factory settings.
		version: 97, name: "settings_display_prefs",
		alreadySatisfied: columnPresent("settings", "display_prefs"),
		sql:              "ALTER TABLE settings ADD COLUMN display_prefs TEXT NOT NULL DEFAULT '';",
	},
	{
		// The second login factor: a time code from an authenticator app.
		//
		// totp_secret holds the shared secret ENCRYPTED with the APP_KEY (see
		// secret.Encrypt), hex-encoded, because unlike a password hash it has to
		// be recoverable to compute the expected code. A stolen database alone
		// therefore cannot generate codes.
		//
		// totp_enabled is separate from "a secret exists" on purpose: enrolment
		// writes the secret first and only flips this after the operator has
		// proved the app works by typing one correct code. A half-finished
		// enrolment must never be able to lock somebody out of their own backups.
		//
		// totp_recovery is a JSON array of HASHED single-use codes. Entries are
		// removed as they are spent, so its length is also "how many are left".
		version: 98, name: "settings_totp",
		alreadySatisfied: columnPresent("settings", "totp_secret"),
		sql: `
ALTER TABLE settings ADD COLUMN totp_secret   TEXT    NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN totp_enabled  INTEGER NOT NULL DEFAULT 0;
ALTER TABLE settings ADD COLUMN totp_recovery TEXT    NOT NULL DEFAULT '';`,
	},
	{
		// A per-item schedule for a folder set (#199), the same column containers
		// and VMs have carried since #121. Empty, the default, means the set
		// follows the Folders domain schedule, so every existing set keeps
		// behaving exactly as it did and the column changes nothing until
		// somebody sets a cadence AND turns the per-item-schedules toggle on.
		//
		// Requested by manilx, who backs everything up nightly through Backup
		// Everything and has one large folder set that only needs a weekly run:
		// without a cadence of its own the set was all in or all out, so the
		// only way to spare it was to exclude it and then back it up by hand.
		version: 99, name: "file_sets_schedule_cadence",
		alreadySatisfied: columnPresent("file_sets", "schedule_cadence"),
		sql:              "ALTER TABLE file_sets ADD COLUMN schedule_cadence TEXT NOT NULL DEFAULT '';",
	},
	{
		// Passkeys (WebAuthn). One row per registered credential; see the Passkey
		// type for what each column is and why the relying-party id is one of
		// them.
		//
		// credential_id is UNIQUE because it is the handle a login answer arrives
		// under: two rows for one authenticator would make "which key signed
		// this" ambiguous, and the clone detection would then compare the counter
		// against whichever row the lookup happened to find.
		//
		// No foreign key to anything: a passkey belongs to the instance, not to a
		// user record, because this application has exactly one operator.
		version: 100, name: "passkeys",
		alreadySatisfied: tablePresent("passkeys"),
		sql: `
CREATE TABLE IF NOT EXISTS passkeys (
	id            TEXT PRIMARY KEY,
	name          TEXT    NOT NULL DEFAULT '',
	credential_id BLOB    NOT NULL,
	public_key    BLOB    NOT NULL,
	aaguid        BLOB    NOT NULL DEFAULT x'',
	sign_count    INTEGER NOT NULL DEFAULT 0,
	transports    TEXT    NOT NULL DEFAULT '',
	rp_id         TEXT    NOT NULL DEFAULT '',
	backed_up     INTEGER NOT NULL DEFAULT 0,
	created_at    INTEGER NOT NULL DEFAULT 0,
	last_used_at  INTEGER NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_passkeys_credential ON passkeys(credential_id);
CREATE INDEX IF NOT EXISTS idx_passkeys_rp ON passkeys(rp_id);`,
	},
	{
		// Per-root CACHEDIR.TAG toggle (RESTIC-01, D-07): a JSON map of
		// backup-root host path → bool, the same JSON-column shape excludes uses.
		// '{}' = no root opted in. Owned by SetExcludeCaches (never reset by
		// Upsert). Only the boolean UNION of the values ever reaches restic argv
		// (the constant --exclude-caches flag) — the keys are UI state, never
		// emitted.
		version:          101,
		name:             "target_exclude_caches",
		alreadySatisfied: columnPresent("targets", "exclude_caches"),
		sql:              "ALTER TABLE targets ADD COLUMN exclude_caches TEXT NOT NULL DEFAULT '{}';",
	},
	{
		// The file set's tree selection (Phase 4 file-sets parity, D-03): the
		// same flat encoding as the containers' backupPaths set — bare entries
		// are included roots, "!"-prefixed entries are deselected branches —
		// stored as ONE JSON array in one nullable TEXT column.
		//
		// Nullable, deliberately with NO default and NO NOT NULL: NULL means
		// "never touched by the tree" and is the legacy switch — a NULL set
		// backs up exactly as it did before this column existed (the single
		// positional [resolved Path]), so every existing row reads NULL after
		// the ALTER and nothing about existing sets changes. A nullable ADD
		// COLUMN also accepts the existing CreateFileSet INSERT, which omits
		// the column, unchanged. '[]' is never stored for that state (a
		// non-nil empty slice would be a third, meaningless state); the
		// nil/NULL vs written distinction IS the compile-time switch
		// (internal/api service.go BackupFileSet is its only reader).
		//
		// Owned by SetFileSetSelectedPaths, never written by UpdateFileSet —
		// the same split as schedule_cadence above: an edit that does not know
		// about the selection must not be able to clear one by omitting it.
		// This package treats the column as an opaque TEXT blob; normalization
		// and compilation of the entries live in the API tier
		// (internal/api/selection.go), which owns the meaning of "!".
		version:          102,
		name:             "file_set_selected_paths",
		alreadySatisfied: columnPresent("file_sets", "selected_paths"),
		sql:              "ALTER TABLE file_sets ADD COLUMN selected_paths TEXT;",
	},
	{
		// A file set's OPTIONAL own repository (#204). Empty is the only value
		// every existing row can have and the only one that means anything by
		// default: "use the Folders domain repository", which is what every set
		// did before this column existed.
		//
		// NOT NULL DEFAULT '' rather than nullable, unlike selected_paths above.
		// The difference is what the two columns mean when unset. An unset
		// selection has to be distinguishable from a deliberately empty one, so
		// it needs NULL. An unset repository has exactly one reading - follow the
		// domain - so a plain empty string carries the whole meaning, and every
		// reader gets a string it can compare without a nil check.
		//
		// The column held a repository LOCATION when this migration was written -
		// the first cut of #204 - and holds a NAMED REPOSITORY'S ID today; see
		// migration 106, which converts the one into the other. The migration
		// itself is unchanged either way: it adds an empty TEXT column, and
		// "empty" means the same thing in both shapes ("use the Folders domain
		// repository").
		version: 103, name: "file_set_repo",
		alreadySatisfied: columnPresent("file_sets", "repo"),
		sql:              "ALTER TABLE file_sets ADD COLUMN repo TEXT NOT NULL DEFAULT '';",
	},
	{
		// The same per-item repository override for containers (#204, which asks
		// for "a VM or folder" and gets all three, because a container has the
		// same reason: one large, rarely-changing item that only wants an
		// off-site copy should not have to travel through the domain repository
		// first).
		//
		// The column holds a NAMED REPOSITORY'S ID, not a location. Locations are
		// written once in Settings and picked here, which is the difference
		// between configuring ten containers and typing a B2 bucket path ten
		// times. Empty means "use the Containers domain repository", exactly as
		// before.
		version:          104,
		name:             "target_repo",
		alreadySatisfied: columnPresent("targets", "repo"),
		sql:              "ALTER TABLE targets ADD COLUMN repo TEXT NOT NULL DEFAULT '';",
	},
	{
		// The VM half of the same override (#204's own wording: "a VM or folder").
		version:          105,
		name:             "vm_repo",
		alreadySatisfied: columnPresent("vms", "repo"),
		sql:              "ALTER TABLE vms ADD COLUMN repo TEXT NOT NULL DEFAULT '';",
	},
	{
		// file_sets.repo changed MEANING inside this feature. Migration 103 gave
		// it to the first cut of #204, which wrote a free-text LOCATION into it
		// ("backups/cold", "b2:bucket/docs") and resolved it directly. The shape
		// that shipped stores a named repository's ID instead.
		//
		// A left-over location is not merely stale, it is a trap with no way
		// out: the resolution looks the value up as an id, finds nothing, and
		// refuses - correctly, because a dangling override must never fall back
		// silently. So every backup, restore and snapshot listing for that set
		// fails; and the repair is refused too, because the set HAS backups and
		// the picker is frozen for exactly that reason. The set would need a
		// hand edit of the database.
		//
		// Clearing it puts the set back on the Folders repository, which is
		// where it was before anyone typed a location, and which is a state the
		// interface can explain and the user can change. Only values that are
		// not a known repository row are touched, so an id written by the
		// shipped shape survives untouched.
		//
		// Only a machine that ran a build of this branch can have such a value;
		// on every other database the statement matches nothing.
		version: 106,
		name:    "file_set_repo_is_an_id",
		sql: `UPDATE file_sets SET repo = ''
		      WHERE repo != ''
		        AND repo NOT IN (SELECT id FROM offsite_targets WHERE role = 'repo');`,
	},
	{
		// RENUMBERING RECOVERY for the contested 100 (see the NUMBERING HAZARD note
		// above v90; this is the same shape as v92, for the same reason, a second
		// time).
		//
		// The collision: main published `100 = passkeys` through :latest, while
		// this branch had independently taken `100 = target_exclude_caches`. The
		// branch's six are renumbered to 101..106 above, so a :latest database
		// takes all of them normally. The other direction is the one that needs
		// this step: a database born under a BUILD OF THIS BRANCH already has the
		// row `version = 100`, and Migrate skips a recorded version before it ever
		// asks alreadySatisfied - so on such a database the passkeys table would
		// never be created, and every passkey route would fail against a missing
		// table forever.
		//
		// A fresh number nobody has recorded, and a body that is idempotent in
		// plain SQL, so it runs exactly once on every database whichever numbering
		// it was born under and does nothing where the table already exists. No
		// alreadySatisfied guard on purpose: CREATE TABLE IF NOT EXISTS already
		// says it, and a guard would only hide whether this ever fired.
		//
		// Keep this idempotent, and keep it a recovery step rather than a place to
		// put new schema work: new work gets its own number and runs
		// unconditionally.
		version: 107,
		name:    "passkeys_renumbering_recovery",
		sql: `
CREATE TABLE IF NOT EXISTS passkeys (
	id            TEXT PRIMARY KEY,
	name          TEXT    NOT NULL DEFAULT '',
	credential_id BLOB    NOT NULL,
	public_key    BLOB    NOT NULL,
	aaguid        BLOB    NOT NULL DEFAULT x'',
	sign_count    INTEGER NOT NULL DEFAULT 0,
	transports    TEXT    NOT NULL DEFAULT '',
	rp_id         TEXT    NOT NULL DEFAULT '',
	backed_up     INTEGER NOT NULL DEFAULT 0,
	created_at    INTEGER NOT NULL DEFAULT 0,
	last_used_at  INTEGER NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_passkeys_credential ON passkeys(credential_id);
CREATE INDEX IF NOT EXISTS idx_passkeys_rp ON passkeys(rp_id);`,
	},
	{
		// Pull sources (#227): a repository belonging to ANOTHER BombVault that
		// this box fetches snapshots out of, into its own repository, on its own
		// schedule. The mirror image of off-site replication, which pushes.
		//
		// Shaped on received_repos (version 76) rather than on offsite_targets,
		// and the reason is the one column offsite_targets does not have: a
		// FOREIGN APP_KEY. A pull source is another instance's repository, so its
		// restic password is derived from THAT instance's key, which has to be
		// stored encrypted at rest exactly as the receiver stores the sending
		// side's. An off-site target is our own repository under another address
		// and needs no such field.
		//
		// domain says which of this box's repositories the snapshots land in.
		// Empty means every domain the source holds, which is the common case:
		// somebody pulling a neighbour's box usually wants all of it.
		version: 108,
		name:    "pull_sources",
		sql: `
CREATE TABLE IF NOT EXISTS pull_sources (
  id               TEXT    PRIMARY KEY,
  name             TEXT    NOT NULL DEFAULT '',
  repo             TEXT    NOT NULL DEFAULT '',
  app_key_enc      BLOB    NOT NULL DEFAULT x'',
  creds_ref        TEXT    NOT NULL DEFAULT '',
  domain           TEXT    NOT NULL DEFAULT '',
  cadence          TEXT    NOT NULL DEFAULT 'off',
  limit_download   INTEGER NOT NULL DEFAULT 0,
  limit_upload     INTEGER NOT NULL DEFAULT 0,
  last_pull_at     INTEGER NOT NULL DEFAULT 0,
  last_pull_ok     INTEGER,                       -- nullable: NULL = never pulled
  last_pull_error  TEXT    NOT NULL DEFAULT '',
  snapshots_pulled INTEGER NOT NULL DEFAULT 0,
  enabled          INTEGER NOT NULL DEFAULT 1,
  created_at       INTEGER NOT NULL DEFAULT 0,
  sort_order       INTEGER NOT NULL DEFAULT 0
);

ALTER TABLE settings ADD COLUMN pull_enabled INTEGER NOT NULL DEFAULT 0;`,
		// The column is exactly what this body adds, so its presence is the same
		// fact as "this body already ran here, under some number". That case is
		// real rather than theoretical: a database born under the branch
		// numbering carries rows for versions this body never wrote, and without
		// the guard the ALTER aborts the whole upgrade with "duplicate column
		// name". The CREATE above is already idempotent, and it cannot be true
		// that the column exists while the table does not, because one body
		// writes both.
		alreadySatisfied: columnPresent("settings", "pull_enabled"),
	},
	{
		// A domain's off-site field edits the target on sort_order 0, so that
		// slot holds one row: the oldest whose location is the field. Every other
		// row on 0, an accepted mesh offer included, moves behind the domain's
		// last target in the order the rows were created. With the field empty,
		// the oldest switched-off row already on 0 keeps it instead: that is the
		// row a cleared field leaves behind, and it must still be there for the
		// next fill to find. The ZFS domain is left alone: its field comes with a
		// later migration, and MoveTargetsOffPrimarySlot settles it at startup.
		// The body only changes data, so migrationRecorded is what keeps a
		// renumbered copy from running a second time.
		version: 109,
		name:    "offsite_targets_primary_slot",
		sql: `
CREATE TEMP TABLE slot_field AS
  SELECT 'containers' AS domain, containers_offsite AS field FROM settings WHERE id = 1
  UNION ALL SELECT 'vms',    vms_offsite    FROM settings WHERE id = 1
  UNION ALL SELECT 'flash',  flash_offsite  FROM settings WHERE id = 1
  UNION ALL SELECT 'config', config_offsite FROM settings WHERE id = 1
  UNION ALL SELECT 'files',  files_offsite  FROM settings WHERE id = 1;

CREATE TEMP TABLE slot_primary AS
  SELECT (SELECT ot.id FROM offsite_targets ot
           WHERE ot.role = 'offsite' AND ot.domain = f.domain AND ot.repo = f.field
           ORDER BY ot.created_at, ot.id LIMIT 1) AS id
    FROM slot_field f
   WHERE f.field <> ''
  UNION ALL
  SELECT (SELECT ot.id FROM offsite_targets ot
           WHERE ot.role = 'offsite' AND ot.domain = f.domain AND ot.sort_order = 0 AND ot.enabled = 0
           ORDER BY ot.created_at, ot.id LIMIT 1) AS id
    FROM slot_field f
   WHERE f.field = '';
DELETE FROM slot_primary WHERE id IS NULL;

CREATE TEMP TABLE slot_moves AS
  SELECT ot.id AS id,
         (SELECT MAX(o2.sort_order) FROM offsite_targets o2
           WHERE o2.role = 'offsite' AND o2.domain = ot.domain) + 1
         + (SELECT COUNT(*) FROM offsite_targets o3
             WHERE o3.role = 'offsite' AND o3.domain = ot.domain AND o3.sort_order = 0
               AND o3.id NOT IN (SELECT id FROM slot_primary)
               AND (o3.created_at < ot.created_at
                    OR (o3.created_at = ot.created_at AND o3.id < ot.id))) AS sort_order
    FROM offsite_targets ot
   WHERE ot.role = 'offsite' AND ot.sort_order = 0
     AND ot.domain IN (SELECT domain FROM slot_field)
     AND ot.id NOT IN (SELECT id FROM slot_primary);

UPDATE offsite_targets
   SET sort_order = (SELECT m.sort_order FROM slot_moves m WHERE m.id = offsite_targets.id)
 WHERE id IN (SELECT id FROM slot_moves);
UPDATE offsite_targets SET sort_order = 0 WHERE id IN (SELECT id FROM slot_primary);

DROP TABLE temp.slot_moves;
DROP TABLE temp.slot_primary;
DROP TABLE temp.slot_field;`,
		alreadySatisfied: migrationRecorded("offsite_targets_primary_slot"),
	},
	{
		// Copy rules hang on the snapshot name, not on an item row, so a rule
		// outlives the row of an item whose backups stay behind.
		version: 110,
		name:    "offsite_copy_rules",
		sql: `
CREATE TABLE IF NOT EXISTS offsite_copy_rules (
  domain     TEXT    NOT NULL,
  identity   TEXT    NOT NULL,
  skip       TEXT    NOT NULL DEFAULT '[]',
  updated_at INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (domain, identity)
);`,
		alreadySatisfied: tablePresent("offsite_copy_rules"),
	},
	{
		// A domain that already replicates gets a confirmed default that keeps it
		// as it is: domain path, every target. Each domain is judged on its own
		// history, a successful backup of one of its own items or a successful
		// off-site run of its own, not on whether anything anywhere has run, so an
		// install that only ever backed up containers does not grandfather vms and
		// files, which never replicated a thing. A fresh domain gets none.
		// confirmed_at has no default, so every writer has to say whether it
		// confirms or pauses.
		version: 111,
		name:    "placement_defaults",
		sql: `
CREATE TABLE IF NOT EXISTS placement_defaults (
  domain       TEXT    PRIMARY KEY,
  home         TEXT    NOT NULL DEFAULT '',
  skip         TEXT    NOT NULL DEFAULT '[]',
  confirmed_at INTEGER NOT NULL,
  updated_at   INTEGER NOT NULL DEFAULT 0
);

INSERT INTO placement_defaults (domain, home, skip, confirmed_at, updated_at)
SELECT 'containers', '', '[]', strftime('%s', 'now'), strftime('%s', 'now')
 WHERE EXISTS (SELECT 1 FROM runs WHERE kind = 'backup' AND status = 'success' AND target_id IN (SELECT id FROM targets))
    OR EXISTS (SELECT 1 FROM offsite_runs WHERE domain = 'containers' AND ok = 1);

INSERT INTO placement_defaults (domain, home, skip, confirmed_at, updated_at)
SELECT 'vms', '', '[]', strftime('%s', 'now'), strftime('%s', 'now')
 WHERE EXISTS (SELECT 1 FROM runs WHERE kind = 'backup' AND status = 'success' AND target_id IN (SELECT id FROM vms))
    OR EXISTS (SELECT 1 FROM offsite_runs WHERE domain = 'vms' AND ok = 1);

INSERT INTO placement_defaults (domain, home, skip, confirmed_at, updated_at)
SELECT 'files', '', '[]', strftime('%s', 'now'), strftime('%s', 'now')
 WHERE EXISTS (SELECT 1 FROM runs WHERE kind = 'backup' AND status = 'success' AND target_id IN (SELECT id FROM file_sets))
    OR EXISTS (SELECT 1 FROM offsite_runs WHERE domain = 'files' AND ok = 1);`,
		alreadySatisfied: tablePresent("placement_defaults"),
	},
	{
		// What a target held of each item at its last listing. The key starts with
		// domain and target because a listing replaces all rows of one target.
		version: 112,
		name:    "offsite_item_copies",
		sql: `
CREATE TABLE IF NOT EXISTS offsite_item_copies (
  domain             TEXT    NOT NULL,
  identity           TEXT    NOT NULL,
  target_id          TEXT    NOT NULL,
  snapshot_count     INTEGER NOT NULL DEFAULT 0,
  latest_snapshot_at INTEGER NOT NULL DEFAULT 0,
  observed_at        INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (domain, target_id, identity)
);
CREATE INDEX IF NOT EXISTS idx_offsite_item_copies_identity
  ON offsite_item_copies(domain, identity);`,
		alreadySatisfied: tablePresent("offsite_item_copies"),
	},
	{
		// One row per domain and target once the target was listed for the domain,
		// so a target never listed and a target listed empty stay apart.
		version: 113,
		name:    "offsite_observations",
		sql: `
CREATE TABLE IF NOT EXISTS offsite_observations (
  domain    TEXT    NOT NULL,
  target_id TEXT    NOT NULL,
  listed_at INTEGER NOT NULL,
  rules_rev TEXT    NOT NULL DEFAULT '',
  aged_at   INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (domain, target_id)
);`,
		alreadySatisfied: tablePresent("offsite_observations"),
	},
	{
		// A run that only listed and aged a target succeeds without saying anything
		// about how current the target is.
		version:          114,
		name:             "offsite_runs_aging_only",
		sql:              `ALTER TABLE offsite_runs ADD COLUMN aging_only INTEGER NOT NULL DEFAULT 0;`,
		alreadySatisfied: columnPresent("offsite_runs", "aging_only"),
	},
	{
		// Every row that exists here was set up before a default could name a
		// location, so each one counts as chosen. Rows created later start open and
		// take the default's location at their first backup.
		version:          115,
		name:             "items_repo_chosen",
		alreadySatisfied: columnPresentOnAll("repo_chosen", "targets", "vms", "file_sets"),
		sql: `
ALTER TABLE targets   ADD COLUMN repo_chosen INTEGER NOT NULL DEFAULT 0;
ALTER TABLE vms       ADD COLUMN repo_chosen INTEGER NOT NULL DEFAULT 0;
ALTER TABLE file_sets ADD COLUMN repo_chosen INTEGER NOT NULL DEFAULT 0;
UPDATE targets   SET repo_chosen = 1;
UPDATE vms       SET repo_chosen = 1;
UPDATE file_sets SET repo_chosen = 1;`,
	},
	{
		// Confirmed_at alone cannot tell an operator's confirmation from a default
		// PutPlacementDefault just saved, so an install already replicating before
		// this column existed is grandfathered here: its seeded defaults count as
		// confirmed, the same as if ConfirmPlacement had run.
		version:          116,
		name:             "placement_confirmed_manually",
		alreadySatisfied: columnPresent("placement_defaults", "confirmed_manually"),
		sql: `
ALTER TABLE placement_defaults ADD COLUMN confirmed_manually INTEGER NOT NULL DEFAULT 0;
UPDATE placement_defaults SET confirmed_manually = 1 WHERE confirmed_at <> 0;`,
	},
	{
		// A direct repository is a named repository written beside an off-site
		// target. companion_of ties it to that target so the row can take the
		// target's settings; companion_lost labels a row whose target an import
		// removed.
		version:          117,
		name:             "offsite_targets_companion",
		alreadySatisfied: columnPresent("offsite_targets", "companion_of"),
		sql: `
ALTER TABLE offsite_targets ADD COLUMN companion_of   TEXT    NOT NULL DEFAULT '';
ALTER TABLE offsite_targets ADD COLUMN companion_lost INTEGER NOT NULL DEFAULT 0;
CREATE UNIQUE INDEX IF NOT EXISTS idx_offsite_targets_companion
  ON offsite_targets(companion_of) WHERE companion_of <> '';`,
	},
	{
		// A named repository marked off the premises counts as a site of its own for
		// sites and 3-2-1 and never changes replication. Remote ones start marked,
		// with restic.IsRemoteRepo's scheme list; a direct repository counts with its
		// target instead.
		version:          118,
		name:             "offsite_targets_off_premises",
		alreadySatisfied: columnPresent("offsite_targets", "off_premises"),
		sql: `
ALTER TABLE offsite_targets ADD COLUMN off_premises INTEGER NOT NULL DEFAULT 0;
UPDATE offsite_targets SET off_premises = 1
 WHERE role = 'repo' AND companion_of = ''
   AND (` + remoteLocation("repo") + `);`,
	},
	{
		// Target renaming (#233). One durable row per detached alias: domain,
		// the container or VM's old name, which target absorbed it, and when the
		// link was made. A rename undone later still needs its own history, so
		// the alias survives the target it points at being edited or deleted
		// around it.
		//
		// A branch build recorded this body and the next two as 109 to 111,
		// numbers the placement migrations own (see misnumbered), so they sit
		// above those. The guard records this version without the body on a
		// database that already has the table.
		version: 120,
		name:    "target_aliases",
		sql: `CREATE TABLE IF NOT EXISTS target_aliases (
  id         TEXT    PRIMARY KEY,
  domain     TEXT    NOT NULL,
  old_name   TEXT    NOT NULL,
  target_id  TEXT    NOT NULL,
  linked_at  INTEGER NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_target_aliases_name ON target_aliases(domain, old_name);
CREATE INDEX IF NOT EXISTS idx_target_aliases_target ON target_aliases(domain, target_id);`,
		alreadySatisfied: tablePresent("target_aliases"),
	},
	{
		// Unraid keeps a VM's libvirt UUID across a rename, so a VM reappearing
		// under a new name with a known UUID is the same VM. Existing rows are
		// backfilled lazily by (*Service).vmUUID, since SQL cannot parse the
		// saved domain XML.
		//
		// Guarded for the same reason 120 is: a database can reach here already
		// carrying the column under some other number, and SQLite has no
		// idempotent form of `ALTER TABLE ... ADD COLUMN` to protect it.
		version:          121,
		name:             "vm_uuid",
		sql:              `ALTER TABLE vms ADD COLUMN uuid TEXT NOT NULL DEFAULT '';`,
		alreadySatisfied: columnPresent("vms", "uuid"),
	},
	{
		// A VM takeover stores the definition the entry had under its old name,
		// so an unlink puts back its own disk paths instead of the live VM's.
		//
		// Guarded like 121.
		version:          122,
		name:             "target_alias_prev_definition",
		sql:              `ALTER TABLE target_aliases ADD COLUMN prev_definition TEXT NOT NULL DEFAULT '';`,
		alreadySatisfied: columnPresent("target_aliases", "prev_definition"),
	},
	{
		// Per-container opt-out of the automatic database dump. Polarity "off" so
		// that the column default, and a container that has no target row yet,
		// both mean the dump is on, which is the product default for recognised
		// database images. Owned by SetDBDumpOff, never touched by UpsertTarget's
		// ON CONFLICT clause.
		version:          dbDumpMigrationBase,
		name:             "targets_db_dump_off",
		sql:              `ALTER TABLE targets ADD COLUMN db_dump_off INTEGER NOT NULL DEFAULT 0;`,
		alreadySatisfied: columnPresent("targets", "db_dump_off"),
	},
	{
		// Global switch for the automatic database dumps, one place to stop them
		// for every container at once. Default on.
		version:          dbDumpMigrationBase + 1,
		name:             "settings_db_dumps_enabled",
		sql:              `ALTER TABLE settings ADD COLUMN db_dumps_enabled INTEGER NOT NULL DEFAULT 1;`,
		alreadySatisfied: columnPresent("settings", "db_dumps_enabled"),
	},
	{
		// The engine a user chose for a container that only looks like a database
		// (image name and variable prefix, not the curated list). Empty means no
		// choice: curated images dump by default, lookalikes do not. Owned by
		// SetDBDumpEngine, never touched by UpsertTarget's ON CONFLICT clause.
		version:          dbDumpMigrationBase + 2,
		name:             "targets_db_dump_engine",
		sql:              `ALTER TABLE targets ADD COLUMN db_dump_engine TEXT NOT NULL DEFAULT '';`,
		alreadySatisfied: columnPresent("targets", "db_dump_engine"),
	},
	{
		// ZFS datasets are a domain of their own, so they carry the same six
		// settings every other domain has. Off on a database that predates them,
		// because the host may not even have a pool.
		version:          zfsMigrationBase,
		name:             "settings_zfs_enabled",
		sql:              `ALTER TABLE settings ADD COLUMN zfs_enabled INTEGER NOT NULL DEFAULT 0;`,
		alreadySatisfied: columnPresent("settings", "zfs_enabled"),
	},
	{
		version:          zfsMigrationBase + 1,
		name:             "settings_zfs_path",
		sql:              `ALTER TABLE settings ADD COLUMN zfs_path TEXT NOT NULL DEFAULT 'user/bombvault/zfs';`,
		alreadySatisfied: columnPresent("settings", "zfs_path"),
	},
	{
		version:          zfsMigrationBase + 2,
		name:             "settings_zfs_schedule",
		sql:              `ALTER TABLE settings ADD COLUMN zfs_schedule TEXT NOT NULL DEFAULT 'off';`,
		alreadySatisfied: columnPresent("settings", "zfs_schedule"),
	},
	{
		version:          zfsMigrationBase + 3,
		name:             "settings_zfs_offsite",
		sql:              `ALTER TABLE settings ADD COLUMN zfs_offsite TEXT NOT NULL DEFAULT '';`,
		alreadySatisfied: columnPresent("settings", "zfs_offsite"),
	},
	{
		version:          zfsMigrationBase + 4,
		name:             "settings_zfs_offsite_schedule",
		sql:              `ALTER TABLE settings ADD COLUMN zfs_offsite_schedule TEXT NOT NULL DEFAULT '';`,
		alreadySatisfied: columnPresent("settings", "zfs_offsite_schedule"),
	},
	{
		version:          zfsMigrationBase + 5,
		name:             "settings_zfs_offsite_immutable",
		sql:              `ALTER TABLE settings ADD COLUMN zfs_offsite_immutable INTEGER NOT NULL DEFAULT 0;`,
		alreadySatisfied: columnPresent("settings", "zfs_offsite_immutable"),
	},
	{
		// One row per item, keyed on the root dataset of the tree it protects.
		// The members are derived from the host on every run and live in
		// zfs_members, so nothing here has to be kept in step with the pool.
		// runs.target_id points at id, exactly as it does for a file set.
		version: zfsMigrationBase + 6,
		name:    "zfs_datasets",
		sql: `CREATE TABLE IF NOT EXISTS zfs_datasets (
  id                   TEXT    PRIMARY KEY,
  dataset              TEXT    NOT NULL UNIQUE,
  enabled              INTEGER NOT NULL DEFAULT 1,
  excludes             TEXT    NOT NULL DEFAULT '[]',
  excluded_children    TEXT    NOT NULL DEFAULT '[]',
  schedule_cadence     TEXT    NOT NULL DEFAULT '',
  repo                 TEXT    NOT NULL DEFAULT '',
  stop_containers      TEXT    NOT NULL DEFAULT '[]',
  restart_pending      TEXT    NOT NULL DEFAULT '[]',
  hook_container       TEXT    NOT NULL DEFAULT '',
  pre_snapshot         TEXT    NOT NULL DEFAULT '',
  post_snapshot        TEXT    NOT NULL DEFAULT '',
  last_check_code      TEXT    NOT NULL DEFAULT '',
  last_check_detail    TEXT    NOT NULL DEFAULT '',
  last_check_at        INTEGER NOT NULL DEFAULT 0,
  last_host_mountpoint TEXT    NOT NULL DEFAULT '',
  leftover_count       INTEGER NOT NULL DEFAULT 0,
  leftover_checked_at  INTEGER NOT NULL DEFAULT 0,
  created_at           INTEGER NOT NULL DEFAULT 0
);`,
		alreadySatisfied: tablePresent("zfs_datasets"),
	},
	{
		// The state of every dataset in an item's tree as the last preflight or
		// run found it. first_seen_at is what makes a child picked up later
		// visible as new, so a replace keeps it.
		version: zfsMigrationBase + 7,
		name:    "zfs_members",
		sql: `CREATE TABLE IF NOT EXISTS zfs_members (
  item_id          TEXT    NOT NULL,
  dataset          TEXT    NOT NULL,
  host_mountpoint  TEXT    NOT NULL DEFAULT '',
  outcome          TEXT    NOT NULL DEFAULT '',
  detail           TEXT    NOT NULL DEFAULT '',
  first_seen_at    INTEGER NOT NULL DEFAULT 0,
  last_backup_at   INTEGER NOT NULL DEFAULT 0,
  used_by_dataset  INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (item_id, dataset)
);`,
		alreadySatisfied: tablePresent("zfs_members"),
	},
	{
		// What a ZFS run has that the runs table has no column for: the stamp
		// that names the restore point, how long the apps were held, and a
		// post-snapshot command's complaint.
		version: zfsMigrationBase + 8,
		name:    "zfs_runs",
		sql: `CREATE TABLE IF NOT EXISTS zfs_runs (
  run_id           TEXT    PRIMARY KEY,
  item_id          TEXT    NOT NULL,
  snapshot_name    TEXT    NOT NULL DEFAULT '',
  window_seconds   INTEGER NOT NULL DEFAULT -1,
  hook_detail      TEXT    NOT NULL DEFAULT ''
);`,
		alreadySatisfied: tablePresent("zfs_runs"),
	},
	{
		// One row per member per run, written as each member finishes. The
		// per-dataset index serves the history of a single dataset, which is
		// read far more often than a whole run.
		version: zfsMigrationBase + 9,
		name:    "zfs_run_members",
		sql: `CREATE TABLE IF NOT EXISTS zfs_run_members (
  run_id            TEXT    NOT NULL,
  dataset           TEXT    NOT NULL,
  outcome           TEXT    NOT NULL,
  is_new            INTEGER NOT NULL DEFAULT 0,
  restic_snapshot   TEXT    NOT NULL DEFAULT '',
  bytes_added       INTEGER NOT NULL DEFAULT 0,
  files_new         INTEGER NOT NULL DEFAULT 0,
  files_changed     INTEGER NOT NULL DEFAULT 0,
  files_unmodified  INTEGER NOT NULL DEFAULT 0,
  duration_ms       INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (run_id, dataset)
);
CREATE INDEX IF NOT EXISTS idx_zfs_run_members_dataset ON zfs_run_members(dataset);`,
		alreadySatisfied: tablePresent("zfs_run_members"),
	},
	{
		// The snapshots taken before an in-place restore. They are kept until
		// the user deletes one, so they need a durable row: the sweeper that
		// removes leaked backup stamps must be able to tell them apart.
		version: zfsMigrationBase + 10,
		name:    "zfs_safety_snapshots",
		sql: `CREATE TABLE IF NOT EXISTS zfs_safety_snapshots (
  item_id          TEXT    NOT NULL,
  dataset          TEXT    NOT NULL,
  name             TEXT    NOT NULL,
  created_at       INTEGER NOT NULL,
  used_bytes       INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (dataset, name)
);`,
		alreadySatisfied: tablePresent("zfs_safety_snapshots"),
	},
	{
		// The Schedules tab treats the domain schedules as one while they are
		// equal. zfs_schedule arrived as "off", which would split a shared
		// schedule on upgrade, so it joins one that was in step. A switched-off
		// domain never runs its schedule, so this starts nothing on its own.
		// The guard is the name because an UPDATE leaves no column to probe,
		// and it must not run twice after a renumbering.
		version: zfsMigrationBase + 11,
		name:    "settings_zfs_schedule_joins_sync",
		sql: `UPDATE settings SET zfs_schedule = containers_schedule
WHERE zfs_schedule = 'off'
  AND containers_schedule NOT IN ('off', '')
  AND vms_schedule = containers_schedule
  AND flash_schedule = containers_schedule
  AND files_schedule = containers_schedule;`,
		alreadySatisfied: migrationRecorded("settings_zfs_schedule_joins_sync"),
	},
	{
		// What restic read during a run, next to the data it added, plus the
		// fingerprint of the selection the run covered. The unmeasured state is
		// NULL and not 0, because an emptied source measures a real 0 and is
		// exactly the signal anomaly detection looks for. The index carries the
		// per-item window over a table that holds every run of every item.
		version: anomalyMigrationBase,
		name:    "runs_source_metrics",
		sql: `ALTER TABLE runs ADD COLUMN source_bytes INTEGER;
ALTER TABLE runs ADD COLUMN source_files INTEGER;
ALTER TABLE runs ADD COLUMN files_new INTEGER;
ALTER TABLE runs ADD COLUMN restic_ms INTEGER;
ALTER TABLE runs ADD COLUMN has_parent INTEGER;
ALTER TABLE runs ADD COLUMN selection_fp TEXT;
CREATE INDEX IF NOT EXISTS idx_runs_target_kind_started ON runs(target_id, kind, started_at);`,
		alreadySatisfied: columnPresent("runs", "source_bytes"),
	},
	{
		// The findings anomaly detection keeps, the preferences and expectations a
		// user sets on them, the free-space samples the capacity rule reads, and
		// the state of the one-off backfill out of the repositories.
		//
		// A finding is an episode: one row lives from the first pass that saw the
		// condition to the pass that saw it gone, and the partial unique index is
		// what keeps a second open row of the same fingerprint out.
		//
		// A zfsds scope id is the dataset name, not the item id: a dataset's name
		// is the identity of its backups, so keying by item would restart every
		// dataset's history when a tree is re-rooted. target_id still carries the
		// item, for the cascades and for grouping.
		//
		// No alreadySatisfied guard, per the v107 rule: the body is CREATE-only and
		// idempotent, and a guard on the first table would skip creating the others
		// on a database that has only some of them.
		version: anomalyMigrationBase + 1,
		name:    "anomalies",
		sql: `
CREATE TABLE IF NOT EXISTS anomalies (
  id                TEXT    PRIMARY KEY,
  fingerprint       TEXT    NOT NULL,
  detector          TEXT    NOT NULL,
  metric            TEXT    NOT NULL,
  severity          TEXT    NOT NULL,
  state             TEXT    NOT NULL DEFAULT 'open',
  scope_kind        TEXT    NOT NULL,
  scope_id          TEXT    NOT NULL,
  target_id         TEXT    NOT NULL DEFAULT '',
  domain            TEXT    NOT NULL DEFAULT '',
  run_id            TEXT    NOT NULL DEFAULT '',
  last_run_id       TEXT    NOT NULL DEFAULT '',
  last_run_at       INTEGER NOT NULL DEFAULT 0,
  last_good_run_id  TEXT    NOT NULL DEFAULT '',
  cleared_at        INTEGER NOT NULL DEFAULT 0,
  observed          REAL    NOT NULL DEFAULT 0,
  expected          REAL    NOT NULL DEFAULT 0,
  threshold         REAL    NOT NULL DEFAULT 0,
  samples           INTEGER NOT NULL DEFAULT 0,
  sensitivity       TEXT    NOT NULL DEFAULT '',
  details           TEXT    NOT NULL DEFAULT '{}',
  occurrences       INTEGER NOT NULL DEFAULT 1,
  first_seen_at     INTEGER NOT NULL,
  last_seen_at      INTEGER NOT NULL,
  recovered_at      INTEGER NOT NULL DEFAULT 0,
  resolved_at       INTEGER NOT NULL DEFAULT 0,
  acked_at          INTEGER NOT NULL DEFAULT 0,
  ack_note          TEXT    NOT NULL DEFAULT '',
  notified_at       INTEGER NOT NULL DEFAULT 0,
  notified_severity TEXT    NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_anomalies_open_fingerprint ON anomalies(fingerprint) WHERE state = 'open';
CREATE INDEX IF NOT EXISTS idx_anomalies_state_seen ON anomalies(state, last_seen_at);
CREATE INDEX IF NOT EXISTS idx_anomalies_scope ON anomalies(scope_kind, scope_id);
CREATE INDEX IF NOT EXISTS idx_anomalies_fingerprint_seen ON anomalies(fingerprint, last_seen_at);
CREATE INDEX IF NOT EXISTS idx_anomalies_target ON anomalies(target_id);

CREATE TABLE IF NOT EXISTS anomaly_item_prefs (
  target_id   TEXT PRIMARY KEY,
  sensitivity TEXT NOT NULL DEFAULT '',
  notify_min  TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS anomaly_expectations (
  scope_kind TEXT    NOT NULL,
  scope_id   TEXT    NOT NULL,
  target_id  TEXT    NOT NULL,
  family     TEXT    NOT NULL,
  since_at   INTEGER NOT NULL DEFAULT 0,
  ceiling    REAL    NOT NULL DEFAULT 0,
  anomaly_id TEXT    NOT NULL DEFAULT '',
  updated_at INTEGER NOT NULL,
  PRIMARY KEY (scope_kind, scope_id, family)
);

CREATE TABLE IF NOT EXISTS volume_samples (
  volume      TEXT    NOT NULL,
  at          INTEGER NOT NULL,
  free_bytes  INTEGER NOT NULL,
  total_bytes INTEGER,
  domains     TEXT    NOT NULL DEFAULT '',
  source      TEXT    NOT NULL DEFAULT 'statfs',
  PRIMARY KEY (volume, at)
);

CREATE TABLE IF NOT EXISTS anomaly_backfill (
  slot            TEXT    PRIMARY KEY,
  attempted_at    INTEGER NOT NULL,
  done            INTEGER NOT NULL DEFAULT 0,
  filled          INTEGER NOT NULL DEFAULT 0,
  without_summary INTEGER NOT NULL DEFAULT 0,
  error           TEXT    NOT NULL DEFAULT ''
);`,
	},
	{
		// The feature switch, the preset every item follows unless it overrides it,
		// the severity from which a finding is pushed, and the guard that stops
		// retention from deleting good backups against a lost source. All four on,
		// because a user who never opens the tab is the one the guard is for.
		//
		// Guarded like every other ALTER body above.
		version: anomalyMigrationBase + 2,
		name:    "settings_anomaly",
		sql: `ALTER TABLE settings ADD COLUMN anomaly_enabled INTEGER NOT NULL DEFAULT 1;
ALTER TABLE settings ADD COLUMN anomaly_sensitivity TEXT NOT NULL DEFAULT 'balanced';
ALTER TABLE settings ADD COLUMN anomaly_notify_min TEXT NOT NULL DEFAULT 'critical';
ALTER TABLE settings ADD COLUMN anomaly_retention_hold INTEGER NOT NULL DEFAULT 1;`,
		alreadySatisfied: columnPresent("settings", "anomaly_enabled"),
	},
	{
		// Who started a run, for the Activity log and the audit trail. '' means
		// the web interface or the scheduler; 'mcp' marks a run started through
		// the MCP endpoint, and started_via_key holds the mcp_keys.id of the key.
		// Written in the same INSERT as the run (StartRunWith), never as a later
		// stamp that could fail on its own. The partial index serves the start
		// cooldown and stays empty until a key is used.
		version:          mcpMigrationBase,
		name:             "runs_started_via",
		alreadySatisfied: columnPresent("runs", "started_via"),
		sql: `
ALTER TABLE runs ADD COLUMN started_via     TEXT NOT NULL DEFAULT '';
ALTER TABLE runs ADD COLUMN started_via_key TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_runs_started_via ON runs(target_id, started_at) WHERE started_via != '';`,
	},
	{
		// A key is shown once and only its HMAC-SHA256 digest, peppered with the
		// APP_KEY, is stored, so nothing here authenticates anybody on its own.
		// key_check lets the card notice an APP_KEY change that silently broke
		// every digest. Revoking keeps the row with key_digest emptied, so the
		// Activity log can still name the key behind an old run, which is why the
		// label is unique among active rows only.
		version:          mcpMigrationBase + 1,
		name:             "mcp_keys",
		alreadySatisfied: tablePresent("mcp_keys"),
		sql: `
CREATE TABLE IF NOT EXISTS mcp_keys (
  id                TEXT    PRIMARY KEY,
  label             TEXT    NOT NULL DEFAULT '',
  key_digest        TEXT    NOT NULL DEFAULT '',
  key_hint          TEXT    NOT NULL DEFAULT '',
  key_check         TEXT    NOT NULL DEFAULT '',
  can_start_backups INTEGER NOT NULL DEFAULT 1,
  created_at        INTEGER NOT NULL DEFAULT 0,
  rotated_at        INTEGER NOT NULL DEFAULT 0,
  last_used_at      INTEGER NOT NULL DEFAULT 0,
  last_used_from    TEXT    NOT NULL DEFAULT '',
  revoked_at        INTEGER NOT NULL DEFAULT 0,
  revoked_reason    TEXT    NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_mcp_keys_digest ON mcp_keys(key_digest) WHERE key_digest != '';
CREATE UNIQUE INDEX IF NOT EXISTS idx_mcp_keys_active_label ON mcp_keys(lower(label)) WHERE revoked_at = 0;`,
	},
	{
		// What restic read for each dataset of a ZFS tree, next to what the
		// dataset added: a child emptied inside a large tree barely moves the
		// item's total. NULL is unmeasured, 0 a dataset that held nothing. The
		// index serves the backfill, which finds a member by the snapshot it
		// wrote.
		version: zfsMemberMetricsMigration,
		name:    "zfs_run_members_source_metrics",
		sql: `ALTER TABLE zfs_run_members ADD COLUMN source_bytes INTEGER;
ALTER TABLE zfs_run_members ADD COLUMN source_files INTEGER;
ALTER TABLE zfs_run_members ADD COLUMN has_parent INTEGER;
CREATE INDEX IF NOT EXISTS idx_zfs_run_members_snapshot ON zfs_run_members(restic_snapshot);`,
		alreadySatisfied: columnPresent("zfs_run_members", "source_bytes"),
	},
	{
		// The published anomaly branch build recorded its own migrations as
		// 136 to 138, so a database that ran it skips the two ZFS steps this
		// build numbers 136 and 137. This one and the next put them back; the
		// body is CREATE-only and needs no guard.
		version: zfsRecoveryMigration,
		name:    "zfs_safety_snapshots_recovery",
		sql: `CREATE TABLE IF NOT EXISTS zfs_safety_snapshots (
  item_id          TEXT    NOT NULL,
  dataset          TEXT    NOT NULL,
  name             TEXT    NOT NULL,
  created_at       INTEGER NOT NULL,
  used_bytes       INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (dataset, name)
);`,
	},
	{
		version: zfsRecoveryMigration + 1,
		name:    "settings_zfs_schedule_joins_sync_recovery",
		sql: `UPDATE settings SET zfs_schedule = containers_schedule
WHERE zfs_schedule = 'off'
  AND containers_schedule NOT IN ('off', '')
  AND vms_schedule = containers_schedule
  AND flash_schedule = containers_schedule
  AND files_schedule = containers_schedule;`,
		alreadySatisfied: migrationRecorded("settings_zfs_schedule_joins_sync"),
	},
	{
		// What each MCP key did, for its log on the settings card: the tool, the
		// outcome and the run a cancel named, never the arguments. mcp_key_calls
		// counts the calls per quarter hour, so a key's calls today stay exact
		// after its events have been capped. Both are pruned as they are written.
		version: mcpActivityMigration,
		name:    "mcp_key_activity",
		sql: `CREATE TABLE IF NOT EXISTS mcp_key_events (
  id      INTEGER PRIMARY KEY AUTOINCREMENT,
  key_id  TEXT    NOT NULL,
  at      INTEGER NOT NULL,
  tool    TEXT    NOT NULL DEFAULT '',
  outcome TEXT    NOT NULL DEFAULT '',
  run_id  TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_mcp_key_events_key ON mcp_key_events(key_id, id);
CREATE INDEX IF NOT EXISTS idx_mcp_key_events_at ON mcp_key_events(at);
CREATE TABLE IF NOT EXISTS mcp_key_calls (
  key_id TEXT    NOT NULL,
  slot   INTEGER NOT NULL,
  calls  INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (key_id, slot)
);`,
	},
	{
		// Every call but an action that went through gets a cap of its own, so
		// an assistant polling a running backup or retrying a refused call
		// cannot push the backup's start and cancel out of the key's log. The
		// rows already there are sorted by the tools that act.
		version:          mcpActivityMigration + 1,
		name:             "mcp_key_events_routine",
		alreadySatisfied: columnPresent("mcp_key_events", "routine"),
		sql: `ALTER TABLE mcp_key_events ADD COLUMN routine INTEGER NOT NULL DEFAULT 0;
UPDATE mcp_key_events SET routine = 1
WHERE tool <> ''
  AND (outcome <> 'ok' OR tool NOT IN ('start_backup', 'start_domain_backup', 'start_backup_everything', 'cancel_backup'));
CREATE INDEX IF NOT EXISTS idx_mcp_key_events_routine ON mcp_key_events(key_id, routine, id);`,
	},
	{
		// The client a key was created for, by its id in the card's client
		// list, so the key's tile can show that client's mark. '' is a key made
		// before the list existed or through Other client.
		version:          mcpActivityMigration + 2,
		name:             "mcp_keys_client",
		alreadySatisfied: columnPresent("mcp_keys", "client"),
		sql:              `ALTER TABLE mcp_keys ADD COLUMN client TEXT NOT NULL DEFAULT '';`,
	},
	{
		// The gate's own refusals name no tool, so mcp_key_events_routine left
		// them under the cap of the starts and cancels, which a looping client
		// then filled. They count as routine like every other refusal.
		version: mcpActivityMigration + 3,
		name:    "mcp_key_events_gate_refusals_routine",
		sql:     `UPDATE mcp_key_events SET routine = 1 WHERE tool = '' AND outcome <> 'ok';`,
	},
	{
		// A client that signed in through OAuth is a row of mcp_keys like a key,
		// so its tile, log, start switch and runs work the same way. It carries
		// no key digest; its tokens live in mcp_oauth_tokens. oauth_client names
		// the registered client and resource the audience its tokens are for.
		version:          mcpOAuthMigration,
		name:             "mcp_keys_oauth",
		alreadySatisfied: columnPresent("mcp_keys", "kind"),
		sql: `ALTER TABLE mcp_keys ADD COLUMN kind TEXT NOT NULL DEFAULT 'key';
ALTER TABLE mcp_keys ADD COLUMN oauth_client TEXT NOT NULL DEFAULT '';
ALTER TABLE mcp_keys ADD COLUMN resource TEXT NOT NULL DEFAULT '';`,
	},
	{
		// The authorization server behind the MCP endpoint: its one settings row,
		// the clients that registered themselves, and the tokens it issued. Only
		// HMAC digests of secrets are stored. A spent refresh token stays until it
		// expires, so presenting it again can be recognised as theft.
		version: mcpOAuthMigration + 1,
		name:    "mcp_oauth",
		sql: `CREATE TABLE IF NOT EXISTS mcp_oauth_settings (
  id         INTEGER PRIMARY KEY CHECK (id = 1),
  enabled    INTEGER NOT NULL DEFAULT 0,
  issuer     TEXT    NOT NULL DEFAULT '',
  updated_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS mcp_oauth_clients (
  id            TEXT    PRIMARY KEY,
  name          TEXT    NOT NULL DEFAULT '',
  redirect_uris TEXT    NOT NULL DEFAULT '[]',
  auth_method   TEXT    NOT NULL DEFAULT 'none',
  secret_digest TEXT    NOT NULL DEFAULT '',
  known         TEXT    NOT NULL DEFAULT '',
  created_at    INTEGER NOT NULL DEFAULT 0,
  created_from  TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_mcp_oauth_clients_created ON mcp_oauth_clients(created_at);
CREATE TABLE IF NOT EXISTS mcp_oauth_tokens (
  digest     TEXT    PRIMARY KEY,
  grant_id   TEXT    NOT NULL,
  kind       TEXT    NOT NULL,
  created_at INTEGER NOT NULL DEFAULT 0,
  expires_at INTEGER NOT NULL DEFAULT 0,
  spent_at   INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_mcp_oauth_tokens_grant ON mcp_oauth_tokens(grant_id, kind);
CREATE INDEX IF NOT EXISTS idx_mcp_oauth_tokens_expires ON mcp_oauth_tokens(expires_at);`,
	},
	{
		// A yearly rule next to daily, weekly and monthly, for the local policy,
		// the settings-level off-site policy and every off-site destination.
		// Zero keeps the policies exactly as they were.
		version:          retentionYearlyMigration,
		name:             "retention_keep_yearly",
		alreadySatisfied: columnPresent("offsite_targets", "retention_keep_yearly"),
		sql: `ALTER TABLE settings ADD COLUMN retention_keep_yearly INTEGER NOT NULL DEFAULT 0;
ALTER TABLE settings ADD COLUMN offsite_retention_keep_yearly INTEGER NOT NULL DEFAULT 0;
ALTER TABLE offsite_targets ADD COLUMN retention_keep_yearly INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		// restic's --compression per repository. Empty is restic's own default.
		version:          retentionYearlyMigration + 1,
		name:             "repo_compression",
		alreadySatisfied: columnPresent("offsite_targets", "compression"),
		sql: `ALTER TABLE settings ADD COLUMN repo_compression TEXT NOT NULL DEFAULT '';
ALTER TABLE offsite_targets ADD COLUMN compression TEXT NOT NULL DEFAULT '';`,
	},
	{
		// A local keep-policy per domain. Empty leaves every domain on the
		// shared one.
		version:          retentionYearlyMigration + 2,
		name:             "retention_overrides",
		alreadySatisfied: columnPresent("settings", "retention_overrides"),
		sql:              `ALTER TABLE settings ADD COLUMN retention_overrides TEXT NOT NULL DEFAULT '';`,
	},
	{
		// The same for the built-in off-site repo of each domain. Empty leaves
		// every domain on the shared off-site policy.
		version:          retentionYearlyMigration + 3,
		name:             "offsite_retention_overrides",
		alreadySatisfied: columnPresent("settings", "offsite_retention_overrides"),
		sql:              `ALTER TABLE settings ADD COLUMN offsite_retention_overrides TEXT NOT NULL DEFAULT '';`,
	},
	{
		// One restore probe of one item: the check after its first backup, or
		// one somebody asked for. The time this migration ran is when first
		// backups start counting, so items backed up before it are not all
		// probed at once after an update.
		version: verifyMigrationBase,
		name:    "item_probes",
		sql: `CREATE TABLE IF NOT EXISTS item_probes (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  target_id   TEXT    NOT NULL,
  domain      TEXT    NOT NULL,
  at          INTEGER NOT NULL,
  ok          INTEGER NOT NULL,
  detail      TEXT    NOT NULL DEFAULT '',
  snapshot_id TEXT    NOT NULL DEFAULT '',
  files       INTEGER NOT NULL DEFAULT 0,
  bytes       INTEGER NOT NULL DEFAULT 0,
  trigger     TEXT    NOT NULL DEFAULT 'first'
);
CREATE INDEX IF NOT EXISTS idx_item_probes_target ON item_probes(target_id, at);`,
	},
	{
		// One start test of one container: its backup restored into an
		// isolated copy, started and checked, then removed again.
		version: verifyMigrationBase + 1,
		name:    "start_tests",
		sql: `CREATE TABLE IF NOT EXISTS start_tests (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  target_id   TEXT    NOT NULL,
  container   TEXT    NOT NULL,
  at          INTEGER NOT NULL,
  ok          INTEGER NOT NULL,
  detail      TEXT    NOT NULL DEFAULT '',
  method      TEXT    NOT NULL DEFAULT '',
  duration_ms INTEGER NOT NULL DEFAULT 0,
  trigger     TEXT    NOT NULL DEFAULT 'manual'
);
CREATE INDEX IF NOT EXISTS idx_start_tests_target ON start_tests(target_id, at);`,
	},
	{
		// Off by default: a start test starts containers, which nobody should
		// find happening without having asked for it.
		version:          verifyMigrationBase + 2,
		name:             "settings_start_test_enabled",
		alreadySatisfied: columnPresent("settings", "start_test_enabled"),
		sql:              `ALTER TABLE settings ADD COLUMN start_test_enabled INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		// What a container looked like when its last backup succeeded, so the
		// card can say what changed since. The definition cannot serve: it is
		// written before restic runs, so a failed backup would replace it.
		version:          insightMigration,
		name:             "targets_backed_up_shape",
		alreadySatisfied: columnPresent("targets", "backed_up_shape"),
		sql:              `ALTER TABLE targets ADD COLUMN backed_up_shape TEXT NOT NULL DEFAULT '';`,
	},
	{
		// How busy the CPU, the disks and the network were during a backup, and
		// the one thing that held it back when it was slow. JSON, written by the
		// api package after the run.
		version:          insightMigration + 1,
		name:             "runs_load_summary",
		alreadySatisfied: columnPresent("runs", "load_summary"),
		sql:              `ALTER TABLE runs ADD COLUMN load_summary TEXT NOT NULL DEFAULT '';`,
	},
	{
		// The size of each folder in a backup and what the backup added, one
		// row per item and snapshot. Rows are built from the repository and
		// can be dropped at any time; the newest few per item are kept.
		version: insightMigration + 2,
		name:    "size_breakdowns",
		sql: `CREATE TABLE IF NOT EXISTS size_breakdowns (
  target_id   TEXT    NOT NULL,
  snapshot_id TEXT    NOT NULL,
  domain      TEXT    NOT NULL,
  parent_id   TEXT    NOT NULL DEFAULT '',
  created_at  INTEGER NOT NULL,
  partial     INTEGER NOT NULL DEFAULT 0,
  tree        TEXT    NOT NULL,
  PRIMARY KEY (target_id, snapshot_id)
);
CREATE INDEX IF NOT EXISTS idx_size_breakdowns_target ON size_breakdowns(target_id, created_at);`,
	},
	{
		// The locally set ZFS properties of each dataset a run backed up, as
		// JSON, so a restore can create a new dataset with them.
		version:          zfsPropertiesMigration,
		name:             "zfs_run_members_properties",
		alreadySatisfied: columnPresent("zfs_run_members", "properties"),
		sql:              `ALTER TABLE zfs_run_members ADD COLUMN properties TEXT NOT NULL DEFAULT '';`,
	},
	{
		// How BombVault tells a media server is streaming and how far it slows
		// its off-site uploads meanwhile. A NULL media_servers means nobody
		// picked any yet, so the image names decide.
		version: trafficMigration,
		name:    "traffic_settings",
		sql: `CREATE TABLE IF NOT EXISTS traffic_settings (
  id               INTEGER PRIMARY KEY CHECK (id = 1),
  stream_throttle  INTEGER NOT NULL DEFAULT 0,
  media_servers    TEXT,
  stream_mbit      INTEGER NOT NULL DEFAULT 2,
  stream_limit_kib INTEGER NOT NULL DEFAULT 512,
  stream_hold_min  INTEGER NOT NULL DEFAULT 5
);`,
	},
	{
		// When an app that is no media server counts as idle.
		version:          trafficMigration + 1,
		name:             "traffic_settings_idle",
		alreadySatisfied: columnPresent("traffic_settings", "idle_cpu_pct"),
		sql: `ALTER TABLE traffic_settings ADD COLUMN idle_cpu_pct INTEGER NOT NULL DEFAULT 10;
ALTER TABLE traffic_settings ADD COLUMN idle_net_mbit INTEGER NOT NULL DEFAULT 1;
ALTER TABLE traffic_settings ADD COLUMN idle_quiet_min INTEGER NOT NULL DEFAULT 3;`,
	},
	{
		// The containers whose scheduled backup waits for an idle app, keyed by
		// target id so a rename keeps the choice.
		version: trafficMigration + 2,
		name:    "item_idle_wait",
		sql: `CREATE TABLE IF NOT EXISTS item_idle_wait (
  target_id TEXT PRIMARY KEY,
  hours     INTEGER NOT NULL
);`,
	},
	{
		// The scheduled backups waiting for an idle app, so a restart resumes
		// them. members is a JSON list of container names.
		version: trafficMigration + 3,
		name:    "idle_wait_groups",
		sql: `CREATE TABLE IF NOT EXISTS idle_wait_groups (
  key      TEXT PRIMARY KEY,
  stack    TEXT NOT NULL DEFAULT '',
  members  TEXT NOT NULL,
  trigger  TEXT NOT NULL DEFAULT '',
  since    INTEGER NOT NULL,
  deadline INTEGER NOT NULL
);`,
	},
	{
		// Changed-block VM backups: the per-VM switch and how the last run
		// read the disks. Keyed by target id so a rename keeps it.
		version: vmBlocksMigration,
		name:    "vm_block_backup",
		sql: `CREATE TABLE IF NOT EXISTS vm_block_backup (
  target_id   TEXT    PRIMARY KEY,
  enabled     INTEGER NOT NULL DEFAULT 0,
  last_mode   TEXT    NOT NULL DEFAULT '',
  last_reason TEXT    NOT NULL DEFAULT '',
  last_at     INTEGER NOT NULL DEFAULT 0
);`,
	},
	{
		// API tokens are rows of mcp_keys with kind 'api'. Their names only have
		// to differ from each other, so a token and an MCP key can both be called
		// "Home Assistant".
		version: apiMigrationBase,
		name:    "mcp_keys_api_token_labels",
		sql: `DROP INDEX IF EXISTS idx_mcp_keys_active_label;
CREATE UNIQUE INDEX IF NOT EXISTS idx_mcp_keys_active_label ON mcp_keys(kind = 'api', lower(label)) WHERE revoked_at = 0;`,
	},
	{
		// The Home Assistant link: one row, written by the first save.
		version: apiMigrationBase + 1,
		name:    "mqtt_settings",
		sql: `CREATE TABLE IF NOT EXISTS mqtt_settings (
  id           INTEGER PRIMARY KEY CHECK (id = 1),
  enabled      INTEGER NOT NULL DEFAULT 0,
  host         TEXT    NOT NULL DEFAULT '',
  port         INTEGER NOT NULL DEFAULT 1883,
  username     TEXT    NOT NULL DEFAULT '',
  password_enc BLOB,
  tls          INTEGER NOT NULL DEFAULT 0,
  topic_prefix TEXT    NOT NULL DEFAULT 'bombvault',
  buttons      INTEGER NOT NULL DEFAULT 1,
  node_id      TEXT    NOT NULL DEFAULT ''
);`,
	},
	{
		// The switch for the mDNS announcement. No row means on.
		version: apiMigrationBase + 2,
		name:    "mdns_settings",
		sql: `CREATE TABLE IF NOT EXISTS mdns_settings (
  id      INTEGER PRIMARY KEY CHECK (id = 1),
  enabled INTEGER NOT NULL DEFAULT 1
);`,
	},
	{
		// The pairing group: this instance's id within it, the secret behind
		// the twelve words sealed under the APP_KEY, and the relay settings.
		version: pairingMigration,
		name:    "group_state",
		sql: `CREATE TABLE IF NOT EXISTS group_state (
  id          INTEGER PRIMARY KEY CHECK (id = 1),
  instance_id TEXT    NOT NULL DEFAULT '',
  secret_enc  BLOB    NOT NULL DEFAULT x'',
  relay_mode  TEXT    NOT NULL DEFAULT 'project',
  relay_url   TEXT    NOT NULL DEFAULT '',
  relay_serve INTEGER NOT NULL DEFAULT 0
);
INSERT OR IGNORE INTO group_state (id, instance_id) VALUES (1, lower(hex(randomblob(16))));`,
	},
	{
		// A fleet peer is a group member. Rows from before pairing keep their
		// cached status with an empty member_id, which the Fleet page shows as
		// "pair again".
		version:          pairingMigration + 1,
		name:             "fleet_peers_member",
		alreadySatisfied: columnPresent("fleet_peers", "member_id"),
		sql:              `ALTER TABLE fleet_peers ADD COLUMN member_id TEXT NOT NULL DEFAULT '';`,
	},
	{
		// Receivers and pull sources keep the other instance's restic
		// password instead of its APP_KEY. The stored APP_KEYs are converted
		// at boot, where the key that seals them is known; the empty
		// member_id marks the rows as needing to be paired again.
		version:          pairingMigration + 2,
		name:             "received_repos_member",
		alreadySatisfied: columnPresent("received_repos", "member_id"),
		sql: `ALTER TABLE received_repos ADD COLUMN member_id TEXT NOT NULL DEFAULT '';
ALTER TABLE received_repos ADD COLUMN restic_password_enc BLOB NOT NULL DEFAULT x'';`,
	},
	{
		version:          pairingMigration + 3,
		name:             "pull_sources_member",
		alreadySatisfied: columnPresent("pull_sources", "member_id"),
		sql: `ALTER TABLE pull_sources ADD COLUMN member_id TEXT NOT NULL DEFAULT '';
ALTER TABLE pull_sources ADD COLUMN restic_password_enc BLOB NOT NULL DEFAULT x'';`,
	},
	{
		// The fleet tokens are gone with pairing; nothing reads the columns,
		// and a credential nothing checks should not sit in the database.
		version: pairingMigration + 4,
		name:    "fleet_token_cleared",
		sql: `UPDATE settings SET fleet_token = '';
UPDATE fleet_peers SET token_enc = x'';`,
	},
	{
		// When this instance entered its group and when it first saw another
		// member there, so the Pairing tab can tell a group still waiting for
		// its second instance from one that never forms. A group that exists
		// already counts as entered at the upgrade, with nobody seen yet.
		version:          pairingMigration + 5,
		name:             "group_state_joined",
		alreadySatisfied: columnPresent("group_state", "joined_at"),
		sql: `ALTER TABLE group_state ADD COLUMN joined_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE group_state ADD COLUMN member_seen_at INTEGER NOT NULL DEFAULT 0;
UPDATE group_state SET joined_at = CAST(strftime('%s', 'now') AS INTEGER) WHERE length(secret_enc) > 0;`,
	},
	{
		// This instance's own address on the local network, learned from the
		// browser or set by hand, so it can be announced instead of a Docker
		// bridge network's unreachable container IP.
		version:          pairingMigration + 6,
		name:             "group_state_direct_url",
		alreadySatisfied: columnPresent("group_state", "direct_url"),
		sql: `ALTER TABLE group_state ADD COLUMN direct_url TEXT NOT NULL DEFAULT '';
ALTER TABLE group_state ADD COLUMN direct_url_manual INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		// A group member can be the Android app, whose Fleet card has no
		// scorecard. The kind is kept so the card still says so while the
		// phone is away.
		version:          appMemberMigration,
		name:             "fleet_peers_kind",
		alreadySatisfied: columnPresent("fleet_peers", "kind"),
		sql:              `ALTER TABLE fleet_peers ADD COLUMN kind TEXT NOT NULL DEFAULT '';`,
	},
	{
		// The provider a destination was set up with, so the screens can show
		// its mark and the wizard can reopen the right form.
		version:          destinationMigration,
		name:             "offsite_targets_provider",
		alreadySatisfied: columnPresent("offsite_targets", "provider"),
		sql:              `ALTER TABLE offsite_targets ADD COLUMN provider TEXT NOT NULL DEFAULT '';`,
	},
	{
		// The destination a domain's target was derived from. Empty on every
		// target set up for one domain only.
		version:          destinationMigration + 1,
		name:             "offsite_targets_destination_id",
		alreadySatisfied: columnPresent("offsite_targets", "destination_id"),
		sql: `ALTER TABLE offsite_targets ADD COLUMN destination_id TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS offsite_targets_destination ON offsite_targets(destination_id) WHERE destination_id <> '';`,
	},
	{
		// The rest-server BombVault set up on this host for group members:
		// one row, written when it is created.
		version: receiverServerMigration,
		name:    "receiver_server",
		sql: `CREATE TABLE IF NOT EXISTS receiver_server (
  id             INTEGER PRIMARY KEY CHECK (id = 1),
  container_name TEXT    NOT NULL DEFAULT '',
  folder         TEXT    NOT NULL DEFAULT '',
  host_path      TEXT    NOT NULL DEFAULT '',
  port           INTEGER NOT NULL DEFAULT 8000,
  rest_user      TEXT    NOT NULL DEFAULT '',
  password_enc   BLOB    NOT NULL DEFAULT x'',
  host           TEXT    NOT NULL DEFAULT '',
  created_at     INTEGER NOT NULL DEFAULT 0,
  check_verdict  TEXT    NOT NULL DEFAULT '',
  check_detail   TEXT    NOT NULL DEFAULT '',
  checked_at     INTEGER NOT NULL DEFAULT 0
);`,
	},
	{
		// The login each group member gets on the receiver, one per member id
		// so a renamed member keeps its own.
		version: receiverServerMigration + 1,
		name:    "receiver_logins",
		sql: `CREATE TABLE IF NOT EXISTS receiver_logins (
  member_id    TEXT    PRIMARY KEY,
  member_name  TEXT    NOT NULL DEFAULT '',
  rest_user    TEXT    NOT NULL UNIQUE,
  password_enc BLOB    NOT NULL DEFAULT x'',
  created_at   INTEGER NOT NULL DEFAULT 0
);`,
	},
	{
		// The ZFS hosts that items replicate to with zfs send and receive.
		// key_dir holds the connection's own key and known_hosts and belongs to
		// this instance, so the settings export leaves it out.
		version: zfsReplicaMigration,
		name:    "zfs_replica_servers",
		sql: `CREATE TABLE IF NOT EXISTS zfs_replica_servers (
  id         TEXT    PRIMARY KEY,
  name       TEXT    NOT NULL DEFAULT '',
  host       TEXT    NOT NULL DEFAULT '',
  ssh_user   TEXT    NOT NULL DEFAULT 'root',
  port       INTEGER NOT NULL DEFAULT 22,
  pool       TEXT    NOT NULL DEFAULT '',
  root       TEXT    NOT NULL DEFAULT '',
  enabled    INTEGER NOT NULL DEFAULT 1,
  key_dir    TEXT    NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL DEFAULT 0
);`,
	},
	{
		// How each ZFS item replicates. The keep default is DefaultZFSReplicaKeep.
		// The replica_peer_ columns hold what the receiving instance of a peer
		// target answered; its slot token is sealed with the APP_KEY.
		// replica_folder is kept apart from zfs_replica_state, which a new
		// target or a switch-off drops.
		version:          zfsReplicaMigration + 1,
		name:             "zfs_datasets_replica",
		alreadySatisfied: columnPresent("zfs_datasets", "replica_target_kind"),
		sql: `ALTER TABLE zfs_datasets ADD COLUMN replica_target_kind    TEXT    NOT NULL DEFAULT 'none';
ALTER TABLE zfs_datasets ADD COLUMN replica_target_id      TEXT    NOT NULL DEFAULT '';
ALTER TABLE zfs_datasets ADD COLUMN replica_after_backup   INTEGER NOT NULL DEFAULT 1;
ALTER TABLE zfs_datasets ADD COLUMN replica_cadence        TEXT    NOT NULL DEFAULT '';
ALTER TABLE zfs_datasets ADD COLUMN replica_keep           TEXT    NOT NULL DEFAULT '{"preset":"own","own":[0,7,3,0,0]}';
ALTER TABLE zfs_datasets ADD COLUMN replica_peer_state     TEXT    NOT NULL DEFAULT '';
ALTER TABLE zfs_datasets ADD COLUMN replica_peer_slot      TEXT    NOT NULL DEFAULT '';
ALTER TABLE zfs_datasets ADD COLUMN replica_peer_token_enc BLOB    NOT NULL DEFAULT x'';
ALTER TABLE zfs_datasets ADD COLUMN replica_peer_base      TEXT    NOT NULL DEFAULT '';
ALTER TABLE zfs_datasets ADD COLUMN replica_peer_url       TEXT    NOT NULL DEFAULT '';
ALTER TABLE zfs_datasets ADD COLUMN replica_peer_pin       TEXT    NOT NULL DEFAULT '';
ALTER TABLE zfs_datasets ADD COLUMN replica_folder         TEXT    NOT NULL DEFAULT '';`,
	},
	{
		// Where each member of a replicated item stands on its target. A ZFS
		// guid is an unsigned 64-bit number, more than an INTEGER column holds,
		// so the guids are text.
		version: zfsReplicaMigration + 2,
		name:    "zfs_replica_state",
		sql: `CREATE TABLE IF NOT EXISTS zfs_replica_state (
  item_id        TEXT    NOT NULL,
  dataset        TEXT    NOT NULL,
  target_path    TEXT    NOT NULL DEFAULT '',
  volume         INTEGER NOT NULL DEFAULT 0,
  source_base    TEXT    NOT NULL DEFAULT '',
  source_guid    TEXT    NOT NULL DEFAULT '',
  target_base    TEXT    NOT NULL DEFAULT '',
  target_guid    TEXT    NOT NULL DEFAULT '',
  created_parent INTEGER NOT NULL DEFAULT 0,
  updated_at     INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (item_id, dataset)
);`,
	},
	{
		// One row per member per replica run, next to the runs row of kind
		// replica.
		version: zfsReplicaMigration + 3,
		name:    "zfs_replica_runs",
		sql: `CREATE TABLE IF NOT EXISTS zfs_replica_runs (
  run_id      TEXT    NOT NULL,
  item_id     TEXT    NOT NULL,
  dataset     TEXT    NOT NULL,
  base        TEXT    NOT NULL DEFAULT '',
  snapshot    TEXT    NOT NULL DEFAULT '',
  bytes       INTEGER NOT NULL DEFAULT 0,
  seconds     INTEGER NOT NULL DEFAULT 0,
  resumed     INTEGER NOT NULL DEFAULT 0,
  code        TEXT    NOT NULL DEFAULT '',
  finished_at INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (run_id, dataset)
);
CREATE INDEX IF NOT EXISTS idx_zfs_replica_runs_item ON zfs_replica_runs(item_id);`,
	},
	{
		// The receive slots this instance keeps for the ZFS items of other
		// instances: what each one asked to replicate here, the answer, where
		// it lands and the slot's sealed token. item_id is the source's item,
		// so one source item has one slot here.
		version: zfsReplicaMigration + 4,
		name:    "zfs_receive_slots",
		sql: `CREATE TABLE IF NOT EXISTS zfs_receive_slots (
  id            TEXT    PRIMARY KEY,
  peer_id       TEXT    NOT NULL,
  peer_name     TEXT    NOT NULL DEFAULT '',
  item_id       TEXT    NOT NULL,
  dataset       TEXT    NOT NULL DEFAULT '',
  source_server TEXT    NOT NULL DEFAULT '',
  members       TEXT    NOT NULL DEFAULT '[]',
  proposed_keep TEXT    NOT NULL DEFAULT '{"preset":"own","own":[0,7,3,0,0]}',
  pool          TEXT    NOT NULL DEFAULT '',
  root          TEXT    NOT NULL DEFAULT '',
  keep          TEXT    NOT NULL DEFAULT '{"preset":"own","own":[0,7,3,0,0]}',
  token_enc     BLOB    NOT NULL DEFAULT x'',
  state         TEXT    NOT NULL DEFAULT 'asked',
  asked_at      INTEGER NOT NULL DEFAULT 0,
  decided_at    INTEGER NOT NULL DEFAULT 0,
  last_received INTEGER NOT NULL DEFAULT 0,
  bytes         INTEGER NOT NULL DEFAULT 0,
  last_snapshot TEXT    NOT NULL DEFAULT '',
  UNIQUE (peer_id, item_id)
);`,
	},
	{
		// Which settings a target derived from a destination keeps for itself:
		// at the upgrade every one it holds a different value for than its
		// destination's row, so each target goes on with the values it has.
		// The bits are OwnRetention, OwnCompression, OwnLimits and OwnEnabled.
		// A destination at a remote location counts as a site of its own, as
		// a named repository there does; a folder on the server does not.
		version:          locationMigration,
		name:             "offsite_targets_own_settings",
		alreadySatisfied: columnPresent("offsite_targets", "own_settings"),
		sql: `ALTER TABLE offsite_targets ADD COLUMN own_settings INTEGER NOT NULL DEFAULT 0;
UPDATE offsite_targets SET off_premises = 1 WHERE role = 'destination' AND (` + remoteLocation("repo") + `);
UPDATE offsite_targets AS t SET own_settings = (
  SELECT (t.retention_keep_last <> d.retention_keep_last OR t.retention_keep_daily <> d.retention_keep_daily
          OR t.retention_keep_weekly <> d.retention_keep_weekly OR t.retention_keep_monthly <> d.retention_keep_monthly
          OR t.retention_keep_yearly <> d.retention_keep_yearly)
       + 2 * (replace(lower(trim(t.compression)), 'auto', '') <> replace(lower(trim(d.compression)), 'auto', ''))
       + 4 * (t.limit_upload <> d.limit_upload OR t.limit_download <> d.limit_download)
       + 8 * (t.enabled <> d.enabled)
    FROM offsite_targets d WHERE d.id = t.destination_id AND d.role = 'destination')
 WHERE t.role = 'offsite'
   AND EXISTS (SELECT 1 FROM offsite_targets d WHERE d.id = t.destination_id AND d.role = 'destination');`,
	},
	{
		// One instance asking another to be its Receiver or Fetcher, kept on
		// both sides: direction 'in' is a member's request to this instance,
		// 'out' what this instance asked a member and was answered.
		version: roleRequestMigration,
		name:    "role_requests",
		sql: `CREATE TABLE IF NOT EXISTS role_requests (
  id          TEXT    PRIMARY KEY,
  direction   TEXT    NOT NULL,
  member_id   TEXT    NOT NULL,
  member_name TEXT    NOT NULL DEFAULT '',
  role        TEXT    NOT NULL,
  sections    TEXT    NOT NULL DEFAULT '[]',
  store       TEXT    NOT NULL DEFAULT '',
  state       TEXT    NOT NULL DEFAULT 'asked',
  asked_at    INTEGER NOT NULL DEFAULT 0,
  decided_at  INTEGER NOT NULL DEFAULT 0,
  decided_by  TEXT    NOT NULL DEFAULT '',
  UNIQUE (direction, member_id, role)
);`,
	},
	{
		// Every member that holds a receiver login, sends to a repository
		// watched here or is pulled from keeps what it has: each becomes a
		// request this instance allowed. A login or a watched repository says
		// nothing about sections, so those cover all of them; a pull source
		// names its own, and one without a domain pulls every section.
		version: roleRequestMigration + 1,
		name:    "role_requests_from_pairings",
		sql: `INSERT OR IGNORE INTO role_requests (id, direction, member_id, member_name, role, sections, store, state, asked_at, decided_at, decided_by)
SELECT lower(hex(randomblob(16))), 'in', l.member_id, l.member_name, 'receiver',
       '["config","containers","files","flash","vms","zfs"]', 'rest', 'allowed', l.created_at, l.created_at, 'upgrade'
  FROM receiver_logins l WHERE l.member_id <> '';
INSERT OR IGNORE INTO role_requests (id, direction, member_id, member_name, role, sections, store, state, asked_at, decided_at, decided_by)
SELECT lower(hex(randomblob(16))), 'in', rr.member_id,
       coalesce((SELECT f.name FROM fleet_peers f WHERE f.member_id = rr.member_id LIMIT 1), ''), 'receiver',
       '["config","containers","files","flash","vms","zfs"]', '', 'allowed', min(rr.created_at), min(rr.created_at), 'upgrade'
  FROM received_repos rr WHERE rr.member_id <> '' GROUP BY rr.member_id;
INSERT OR IGNORE INTO role_requests (id, direction, member_id, member_name, role, sections, store, state, asked_at, decided_at, decided_by)
SELECT lower(hex(randomblob(16))), 'in', ps.member_id,
       coalesce((SELECT f.name FROM fleet_peers f WHERE f.member_id = ps.member_id LIMIT 1), ''), 'fetcher',
       CASE WHEN sum(ps.domain = '') > 0 THEN '["config","containers","files","flash","vms","zfs"]'
            ELSE (SELECT json_group_array(d.domain) FROM (SELECT DISTINCT p.domain FROM pull_sources p
                   WHERE p.member_id = ps.member_id ORDER BY p.domain) d) END,
       '', 'allowed', min(ps.created_at), min(ps.created_at), 'upgrade'
  FROM pull_sources ps WHERE ps.member_id <> '' GROUP BY ps.member_id;`,
	},
	{
		// A subfolder of the restore folder per section. Off leaves every
		// restore in the one folder it went to before.
		version:          restoreFolderMigration,
		name:             "settings_restore_folder_per_section",
		alreadySatisfied: columnPresent("settings", "restore_folder_per_section"),
		sql:              `ALTER TABLE settings ADD COLUMN restore_folder_per_section INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		// A restore folder of its own per section. Empty leaves every section
		// on the shared one.
		version:          restoreFolderMigration + 1,
		name:             "settings_restore_folder_overrides",
		alreadySatisfied: columnPresent("settings", "restore_folder_overrides"),
		sql:              `ALTER TABLE settings ADD COLUMN restore_folder_overrides TEXT NOT NULL DEFAULT '';`,
	},
	{
		// A failed copy somebody has seen and dismissed, as runs carry it for
		// a failed backup.
		version:          restoreFolderMigration + 2,
		name:             "offsite_runs_acknowledged",
		alreadySatisfied: columnPresent("offsite_runs", "acknowledged"),
		sql:              `ALTER TABLE offsite_runs ADD COLUMN acknowledged INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		// The entries somebody said not to back up, by the kind and key the
		// backup list names them with. A container or VM can be on it without
		// a row of its own.
		version:          declinedMigration,
		name:             "declined_backups",
		alreadySatisfied: tablePresent("declined_backups"),
		sql: `CREATE TABLE IF NOT EXISTS declined_backups (
  kind TEXT NOT NULL,
  key  TEXT NOT NULL,
  PRIMARY KEY (kind, key)
) WITHOUT ROWID;`,
	},
	{
		// The recovery kit prints each name and location on a line of its
		// own, so one that spans lines would read back as another entry or
		// another key. The database refuses them whichever way they come in.
		version: oneLineMigration,
		name:    "one_line_names_and_locations",
		sql:     oneLineTriggers(),
	},
	{
		// The key an install proves its deposits with to the members that
		// keep them. It is made with the first deposit and stays for good.
		version:          depositProofMigration,
		name:             "key_deposit_signer",
		alreadySatisfied: tablePresent("key_deposit_signer"),
		sql: `CREATE TABLE IF NOT EXISTS key_deposit_signer (
  id         INTEGER PRIMARY KEY CHECK (id = 1),
  seed_enc   BLOB    NOT NULL,
  counter    INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL
);`,
	},
	{
		// What names the APP_KEY this database was last run with, by which a
		// settings restore tells whose settings it has in front of it.
		version:          depositProofMigration + 1,
		name:             "key_check",
		alreadySatisfied: tablePresent("key_check"),
		sql: `CREATE TABLE IF NOT EXISTS key_check (
  id    INTEGER PRIMARY KEY CHECK (id = 1),
  value TEXT    NOT NULL
);`,
	},
	{
		// The sign-ins this server had before an emergency stored those of a
		// recovery kit over them, so that an undo can put them back. A NULL
		// column is a sign-in the server did not have.
		version:          depositProofMigration + 2,
		name:             "replaced_sign_ins",
		alreadySatisfied: tablePresent("replaced_sign_ins"),
		sql: `CREATE TABLE IF NOT EXISTS replaced_sign_ins (
  id              INTEGER PRIMARY KEY CHECK (id = 1),
  cloud_conf_enc  BLOB,
  rclone_conf_enc BLOB,
  replaced_at     INTEGER NOT NULL
);`,
	},
	{
		// The version of BombVault that last opened this database, which an
		// older one that refuses the database names.
		version:          depositProofMigration + 3,
		name:             "schema_writer",
		alreadySatisfied: tablePresent("schema_writer"),
		sql: `CREATE TABLE IF NOT EXISTS schema_writer (
  id      INTEGER PRIMARY KEY CHECK (id = 1),
  version TEXT    NOT NULL,
  at      INTEGER NOT NULL
);`,
	},
	{
		// The key of another install's backups, sealed under this install's
		// own. Without a row the install backs up under its own key.
		version:          keyRolesMigration,
		name:             "backup_key",
		alreadySatisfied: tablePresent("backup_key"),
		sql:              backupKeyTable,
	},
	{
		// What this install keeps for members of its group: for each the
		// deposit that brings its backups back, sealed for a recovery code
		// this install never sees. A declined row has no deposit and says
		// that the one there was got deleted here.
		version:          keyRolesMigration + 1,
		name:             "key_deposits",
		alreadySatisfied: tablePresent("key_deposits"),
		sql: `CREATE TABLE IF NOT EXISTS key_deposits (
  owner_id   TEXT    PRIMARY KEY,
  owner_name TEXT    NOT NULL DEFAULT '',
  state      TEXT    NOT NULL,
  deposit    BLOB    NOT NULL DEFAULT x'',
  salt       BLOB    NOT NULL DEFAULT x'',
  version    INTEGER NOT NULL DEFAULT 1,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);`,
	},
	{
		// The requests to hand a deposit out, kept after they are answered:
		// they are the record of who asked and what a person here said, and
		// the count the rate limit goes by.
		version:          keyRolesMigration + 2,
		name:             "key_releases",
		alreadySatisfied: tablePresent("key_releases"),
		sql: `CREATE TABLE IF NOT EXISTS key_releases (
  id             TEXT    PRIMARY KEY,
  owner_id       TEXT    NOT NULL,
  requester_id   TEXT    NOT NULL,
  requester_name TEXT    NOT NULL DEFAULT '',
  state          TEXT    NOT NULL,
  asked_at       INTEGER NOT NULL,
  decided_at     INTEGER NOT NULL DEFAULT 0,
  released_at    INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_key_releases_requester ON key_releases(requester_id, asked_at);`,
	},
	{
		// This install's own side of its deposits: the public half of its
		// recovery code, and which member holds what was last sealed. Each
		// statement leaves a table that is there alone, and a probe for one
		// of the two would skip the other.
		version: keyRolesMigration + 3,
		name:    "key_deposits_sent",
		sql: `CREATE TABLE IF NOT EXISTS key_deposit_identity (
  id         INTEGER PRIMARY KEY CHECK (id = 1),
  recipient  BLOB    NOT NULL,
  salt       BLOB    NOT NULL,
  created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS key_deposits_sent (
  member_id   TEXT    PRIMARY KEY,
  member_name TEXT    NOT NULL DEFAULT '',
  state       TEXT    NOT NULL,
  digest      TEXT    NOT NULL DEFAULT '',
  sent_at     INTEGER NOT NULL DEFAULT 0
);`,
	},
	{
		version:          keyRolesMigration + 4,
		name:             "backup_key_notes",
		alreadySatisfied: columnPresent("backup_key", "lost"),
		sql:              backupKeyNotes,
	},
	{
		// The keeper's side of that proof, and what the install remembers of
		// the bytes its keeper took, to tell when the keeper holds others.
		version:          keyHardeningMigration,
		name:             "key_deposit_proofs",
		alreadySatisfied: columnPresent("key_deposits_sent", "changed_at"),
		sql: `ALTER TABLE key_deposits ADD COLUMN owner_key BLOB NOT NULL DEFAULT x'';
ALTER TABLE key_deposits ADD COLUMN counter INTEGER NOT NULL DEFAULT 0;
ALTER TABLE key_deposits_sent ADD COLUMN held_digest TEXT NOT NULL DEFAULT '';
ALTER TABLE key_deposits_sent ADD COLUMN changed_at INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		// The public half of the recovery code, sealed. Whoever reads it in
		// the clear can seal a deposit of their own making that the code
		// opens.
		version:          keyHardeningMigration + 1,
		name:             "key_deposit_recipient_enc",
		alreadySatisfied: columnPresent("key_deposit_identity", "recipient_enc"),
		sql:              `ALTER TABLE key_deposit_identity ADD COLUMN recipient_enc BLOB NOT NULL DEFAULT x'';`,
	},
	{
		// The name a deposit had when it was asked for, which the record of
		// the request keeps after the deposit is deleted.
		version:          keyHardeningMigration + 2,
		name:             "key_releases_owner_name",
		alreadySatisfied: columnPresent("key_releases", "owner_name"),
		sql:              `ALTER TABLE key_releases ADD COLUMN owner_name TEXT NOT NULL DEFAULT '';`,
	},
	{
		// The key each member signs its calls with, as this install first
		// learned it, and the newest counter a signed call carried.
		version:          keyHardeningMigration + 3,
		name:             "member_keys",
		alreadySatisfied: tablePresent("member_keys"),
		sql: `CREATE TABLE IF NOT EXISTS member_keys (
  member_id TEXT    PRIMARY KEY,
  key       BLOB    NOT NULL,
  counter   INTEGER NOT NULL DEFAULT 0,
  pinned_at INTEGER NOT NULL
);`,
	},
	{
		// Whether a phone of the group may pair, off after a password reset
		// until a person signed in switches it on again. Without a row it may.
		version:          keyHardeningMigration + 4,
		name:             "phone_pairing",
		alreadySatisfied: tablePresent("phone_pairing"),
		sql: `CREATE TABLE IF NOT EXISTS phone_pairing (
  id  INTEGER PRIMARY KEY CHECK (id = 1),
  off INTEGER NOT NULL
);`,
	},
	{
		// The switch for every container starts off, and a container that was
		// switched on keeps that as a choice of its own, so an existing
		// install updates exactly what it updated before.
		version:          updateEveryContainerMigration,
		name:             "update_containers_after_backup",
		alreadySatisfied: columnPresent("targets", "update_after_backup_own"),
		sql: `ALTER TABLE settings ADD COLUMN update_containers_after_backup INTEGER NOT NULL DEFAULT 0;
ALTER TABLE targets ADD COLUMN update_after_backup_own INTEGER NOT NULL DEFAULT 0;
UPDATE targets SET update_after_backup_own = 1 WHERE update_after_backup = 1;`,
	},
	{
		// The members this install knew when it first started with this
		// table, before members signed their calls. Only these may still call
		// unsigned, so a member that turns up later cannot pass for an old one
		// by saying so.
		version:          legacyMembersMigration,
		name:             "legacy_members",
		alreadySatisfied: tablePresent("legacy_members"),
		sql: `CREATE TABLE IF NOT EXISTS legacy_members (
  member_id TEXT PRIMARY KEY
);
INSERT OR IGNORE INTO legacy_members (member_id)
SELECT member_id FROM fleet_peers WHERE member_id <> '' AND kind = ''
UNION SELECT member_id FROM receiver_logins WHERE member_id <> ''
UNION SELECT member_id FROM received_repos WHERE member_id <> ''
UNION SELECT member_id FROM pull_sources WHERE member_id <> '';`,
	},
	{
		// A member with a pinned key signs, so it has no place on the list.
		version: legacyMembersMigration + 1,
		name:    "legacy_members_without_keys",
		sql:     `DELETE FROM legacy_members WHERE member_id IN (SELECT member_id FROM member_keys);`,
	},
	{
		version: oneLineUpsertMigration,
		name:    "one_line_upserts_keep_stored_values",
		sql:     oneLineInsertTriggers(),
	},
	{
		// A phone that opened this server before paired sessions existed holds
		// a full session, which the paired routes do not limit. A new epoch
		// ends it, along with every other session. Without a password there
		// are no sessions.
		version: endSessionsMigration,
		name:    "end_sessions_from_before_paired_ones",
		sql:     `UPDATE settings SET session_epoch = lower(hex(randomblob(16))) WHERE auth_password_hash <> '';`,
	},
	{
		// The places a section was switched off at by hand: the own folder of a
		// section without placement, and the target its off-site field
		// describes, at the location it had then. Without a row a place is
		// used, as on every install before.
		version:          placesOffMigration,
		name:             "places_off",
		alreadySatisfied: tablePresent("places_off"),
		sql: `CREATE TABLE IF NOT EXISTS places_off (
  domain     TEXT    NOT NULL,
  place      TEXT    NOT NULL,
  repo       TEXT    NOT NULL DEFAULT '',
  updated_at INTEGER NOT NULL,
  PRIMARY KEY (domain, place)
);`,
	},
	{
		// The places an item's backups were written to before it followed its
		// section somewhere else, so the backups there stay listed and
		// restorable. An install that never moves an item has no rows.
		version:          formerHomesMigration,
		name:             "former_homes",
		alreadySatisfied: tablePresent("former_homes"),
		sql: `CREATE TABLE IF NOT EXISTS former_homes (
  domain  TEXT    NOT NULL,
  item_id TEXT    NOT NULL,
  repo    TEXT    NOT NULL,
  left_at INTEGER NOT NULL,
  PRIMARY KEY (domain, item_id, repo)
);`,
	},
	{
		// Whether a ZFS server keeps the replicas it receives mounted read only,
		// and how mounting each member of a replica turned out, for the card to
		// say so. Both are off and empty until a run mounts something.
		version:          replicaMountMigration,
		name:             "zfs_replica_mount",
		alreadySatisfied: columnPresent("zfs_replica_servers", "mount_readonly"),
		sql: `ALTER TABLE zfs_replica_servers ADD COLUMN mount_readonly INTEGER NOT NULL DEFAULT 0;
ALTER TABLE zfs_replica_state ADD COLUMN mount TEXT NOT NULL DEFAULT '';`,
	},
	{
		// Where each member last said it takes direct calls, so an instance
		// that restarted can still ask a member that left the group meanwhile.
		version:          memberURLMigration,
		name:             "fleet_peers_member_url",
		alreadySatisfied: columnPresent("fleet_peers", "member_url"),
		sql:              `ALTER TABLE fleet_peers ADD COLUMN member_url TEXT NOT NULL DEFAULT '';`,
	},
	{
		// What a DR drill restored, on its own row and on the run row the
		// activity log shows. Earlier drills keep both empty.
		version:          drillSubjectMigration,
		name:             "drill_subject",
		alreadySatisfied: columnPresent("runs", "subject"),
		sql: `ALTER TABLE restore_drills ADD COLUMN item TEXT NOT NULL DEFAULT '';
ALTER TABLE restore_drills ADD COLUMN snapshot_id TEXT NOT NULL DEFAULT '';
ALTER TABLE runs ADD COLUMN subject TEXT NOT NULL DEFAULT '';`,
	},
	{
		version:          containerSnapshotMigration,
		name:             "settings_container_snapshots",
		sql:              `ALTER TABLE settings ADD COLUMN container_snapshots INTEGER NOT NULL DEFAULT 1;`,
		alreadySatisfied: columnPresent("settings", "container_snapshots"),
	},
	{
		// A container follows the switch in the settings until it has a choice
		// of its own, the way update_after_backup does.
		version:          containerSnapshotMigration + 1,
		name:             "targets_zfs_snapshot",
		alreadySatisfied: columnPresent("targets", "zfs_snapshot_own"),
		sql: `ALTER TABLE targets ADD COLUMN zfs_snapshot INTEGER NOT NULL DEFAULT 1;
ALTER TABLE targets ADD COLUMN zfs_snapshot_own INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		// snapshot_window_ms is NULL for a run that read the live data.
		version:          containerSnapshotMigration + 2,
		name:             "runs_snapshot_window",
		alreadySatisfied: columnPresent("runs", "snapshot_fallback"),
		sql: `ALTER TABLE runs ADD COLUMN snapshot_window_ms INTEGER;
ALTER TABLE runs ADD COLUMN snapshot_fallback TEXT NOT NULL DEFAULT '';`,
	},
	{
		// The datasets a container backup snapshotted, so a sweep finds what a
		// crash left on them although no ZFS item covers them.
		version: containerSnapshotMigration + 3,
		name:    "container_snapshot_datasets",
		sql: `CREATE TABLE IF NOT EXISTS container_snapshot_datasets (
  dataset  TEXT    PRIMARY KEY,
  added_at INTEGER NOT NULL
);`,
	},
	{
		// The containers a backup holds down, so a process that dies before
		// starting them again does it at boot.
		version: containerSnapshotMigration + 4,
		name:    "container_restart_pending",
		sql: `CREATE TABLE IF NOT EXISTS container_restart_pending (
  name     TEXT    PRIMARY KEY,
  added_at INTEGER NOT NULL
);`,
	},
	{
		// When BombVault itself last changed what a series backs up, such as
		// the data folder a database import kept and its removal.
		version: anomalyRebaseMigration,
		name:    "anomaly_rebases",
		sql: `CREATE TABLE IF NOT EXISTS anomaly_rebases (
  scope_kind TEXT    NOT NULL,
  scope_id   TEXT    NOT NULL,
  at         INTEGER NOT NULL,
  PRIMARY KEY (scope_kind, scope_id)
);`,
	},
	{
		// At the upgrade a domain's primary target follows its storage
		// location's keep-policy when it holds the same values and keeps its
		// own otherwise, so no copy ages differently than before.
		version: primaryKeepMigration,
		name:    "primary_target_keep_follows_location",
		sql: `UPDATE offsite_targets AS t SET own_settings = (t.own_settings & ~1) | (
  SELECT t.retention_keep_last <> d.retention_keep_last OR t.retention_keep_daily <> d.retention_keep_daily
      OR t.retention_keep_weekly <> d.retention_keep_weekly OR t.retention_keep_monthly <> d.retention_keep_monthly
      OR t.retention_keep_yearly <> d.retention_keep_yearly
    FROM offsite_targets d WHERE d.id = t.destination_id AND d.role = 'destination')
 WHERE t.role = 'offsite' AND t.sort_order = 0
   AND EXISTS (SELECT 1 FROM offsite_targets d WHERE d.id = t.destination_id AND d.role = 'destination');`,
	},
	{
		// Rows no storage page lists stand in the way of a location over the
		// same place. A cleared field's row goes only when nothing ever ran or
		// was listed against it, and a direct repository an entry or a default
		// backs up to keeps its row.
		version: leftoverTargetsMigration,
		name:    "drop_leftover_offsite_targets",
		sql:     leftoverTargetsSQL(),
	},
	{
		// The shared cloud sign-in becomes a saved sign-in at the next start.
		// It is sealed with APP_KEY, so the API does the conversion and this
		// row only says that it is due and, afterwards, what it did.
		version: signInsMigration,
		name:    "sign_ins_note",
		sql: `CREATE TABLE IF NOT EXISTS sign_ins_note (
  id         INTEGER PRIMARY KEY CHECK (id = 1),
  pending    INTEGER NOT NULL DEFAULT 1,
  dismissed  INTEGER NOT NULL DEFAULT 0,
  set_id     TEXT    NOT NULL DEFAULT '',
  merged     INTEGER NOT NULL DEFAULT 0,
  duplicates INTEGER NOT NULL DEFAULT 0,
  linked     TEXT    NOT NULL DEFAULT ''
);
INSERT OR IGNORE INTO sign_ins_note (id) VALUES (1);`,
	},
	{
		// 0 sets no memory limit, which is how every existing installation ran.
		version:          backupMemoryMigration,
		name:             "settings_backup_memory_mb",
		alreadySatisfied: columnPresent("settings", "backup_memory_mb"),
		sql:              "ALTER TABLE settings ADD COLUMN backup_memory_mb INTEGER NOT NULL DEFAULT 0;",
	},
	{
		// When each member was last in reach, so one that is closed or away
		// keeps its card with that time. Rows from before say nothing.
		version:          memberSeenMigration,
		name:             "fleet_peers_last_seen",
		alreadySatisfied: columnPresent("fleet_peers", "last_seen"),
		sql:              `ALTER TABLE fleet_peers ADD COLUMN last_seen INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		// A request this instance took back while the member was out of reach,
		// so the member is told once it is back.
		version: roleWithdrawalsMigration,
		name:    "role_withdrawals",
		sql: `CREATE TABLE IF NOT EXISTS role_withdrawals (
  member_id TEXT    NOT NULL,
  role      TEXT    NOT NULL,
  at        INTEGER NOT NULL,
  PRIMARY KEY (member_id, role)
);`,
	},
	{
		// The deposit on its way to a keeper, so one that arrived without
		// the answer coming back is not taken for somebody else's.
		version:          depositPendingMigration,
		name:             "key_deposits_sent_pending",
		alreadySatisfied: columnPresent("key_deposits_sent", "pending_held_digest"),
		sql: `ALTER TABLE key_deposits_sent ADD COLUMN pending_digest TEXT NOT NULL DEFAULT '';
ALTER TABLE key_deposits_sent ADD COLUMN pending_held_digest TEXT NOT NULL DEFAULT '';`,
	},
	{
		// The VMs a graceful backup shut down, so a process that dies before
		// starting them again does it at boot.
		version: vmRestartMigration,
		name:    "vm_restart_pending",
		sql: `CREATE TABLE IF NOT EXISTS vm_restart_pending (
  name     TEXT    PRIMARY KEY,
  added_at INTEGER NOT NULL
);`,
	},
	{
		// The replica runs started before it went to an earlier target. A row
		// from before keeps 0, so all its runs stay its own.
		version:          replicaTargetSinceMigration,
		name:             "zfs_datasets_replica_target_since",
		alreadySatisfied: columnPresent("zfs_datasets", "replica_target_since"),
		sql:              `ALTER TABLE zfs_datasets ADD COLUMN replica_target_since INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		// Whether a source's earlier pulls, which landed in the domain's own
		// repository, were moved out of it. A source added later never wrote
		// there, so the column defaults to done and only the existing rows wait.
		version:          pullLeftoversMigration,
		name:             "pull_sources_leftovers_moved",
		alreadySatisfied: columnPresent("pull_sources", "leftovers_moved"),
		sql: `ALTER TABLE pull_sources ADD COLUMN leftovers_moved INTEGER NOT NULL DEFAULT 1;
UPDATE pull_sources SET leftovers_moved = 0;`,
	},
	{
		// The addresses on a member's receiving server that this instance's
		// storage locations use, known without asking the member.
		version: receiverLocationsMigration,
		name:    "receiver_locations",
		sql: `CREATE TABLE IF NOT EXISTS receiver_locations (
  member_id TEXT    NOT NULL,
  url       TEXT    NOT NULL,
  at        INTEGER NOT NULL,
  PRIMARY KEY (member_id, url)
);`,
	},
	{
		// The key of the group this instance last left, so a member of it
		// that missed the leave is told on its next call.
		version:          formerPeerAuthMigration,
		name:             "group_state_former_peer_auth",
		alreadySatisfied: columnPresent("group_state", "former_peer_auth_enc"),
		sql:              `ALTER TABLE group_state ADD COLUMN former_peer_auth_enc BLOB NOT NULL DEFAULT x'';`,
	},
	{
		// The phones a person removed, which come back switched off while
		// they still hold the group's words.
		version: removedPhonesMigration,
		name:    "removed_phones",
		sql: `CREATE TABLE IF NOT EXISTS removed_phones (
  member_id TEXT    PRIMARY KEY,
  at        INTEGER NOT NULL
);`,
	},
	{
		// Whether a passkey checked its holder when it was registered. A key
		// from before is not known to have, which counts as not.
		version:          passkeyVerifiedMigration,
		name:             "passkeys_user_verified",
		alreadySatisfied: columnPresent("passkeys", "user_verified"),
		sql:              `ALTER TABLE passkeys ADD COLUMN user_verified INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		// Earlier versions kept the record of a container that did not start
		// after its backup for good, so every boot started it again. A record
		// a day old is no backup that died just now.
		version: staleRestartsMigration,
		name:    "container_restart_pending_stale",
		sql:     `DELETE FROM container_restart_pending WHERE added_at < CAST(strftime('%s', 'now') AS INTEGER) - 86400;`,
	},
	{
		// When a remote repository that was established was last found gone,
		// so its storage location can offer to start over there.
		version:          repoGoneMigration,
		name:             "established_repos_gone_at",
		alreadySatisfied: columnPresent("established_repos", "gone_at"),
		sql:              `ALTER TABLE established_repos ADD COLUMN gone_at INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		// The containers a restore removed and has not created again, with
		// what to create them from, so a restore cut off by a restart does not
		// leave the app missing from Docker.
		version: restoreRemovalsMigration,
		name:    "container_restore_removals",
		sql: `CREATE TABLE IF NOT EXISTS container_restore_removals (
  name       TEXT    PRIMARY KEY,
  definition TEXT    NOT NULL,
  old_id     TEXT    NOT NULL DEFAULT '',
  at         INTEGER NOT NULL
);`,
	},
	{
		// Drills of the bare off-site source read the domain's first
		// switched-on target, and count only while it stays first.
		version: bareDrillTargetMigration,
		name:    "bare_offsite_drill_target",
		sql: `UPDATE restore_drills
   SET offsite_target_id = COALESCE((SELECT ot.id FROM offsite_targets ot
       WHERE ot.domain = restore_drills.domain AND ot.role = 'offsite' AND ot.enabled = 1
       ORDER BY ot.sort_order, ot.created_at, ot.id LIMIT 1), '')
 WHERE source = 'offsite' AND offsite_target_id = '';`,
	},
	{
		// The image a restore took a container back from, which the update
		// after a backup does not bring back.
		version:          updateHoldMigration,
		name:             "targets_update_held_from",
		alreadySatisfied: columnPresent("targets", "update_held_from"),
		sql:              `ALTER TABLE targets ADD COLUMN update_held_from TEXT NOT NULL DEFAULT '';`,
	},
	{
		// The host the receiver's check last found its server at, which
		// members get when nobody set one.
		version:          receiverReachedMigration,
		name:             "receiver_server_reached_host",
		alreadySatisfied: columnPresent("receiver_server", "reached_host"),
		sql:              `ALTER TABLE receiver_server ADD COLUMN reached_host TEXT NOT NULL DEFAULT '';`,
	},
	{
		// How many replica snapshots a ZFS item keeps on this server. A row
		// from before keeps 0, so it goes on keeping only the newest.
		version:          replicaSourceKeepMigration,
		name:             "zfs_datasets_replica_keep_source",
		alreadySatisfied: columnPresent("zfs_datasets", "replica_keep_source"),
		sql:              `ALTER TABLE zfs_datasets ADD COLUMN replica_keep_source INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		// How a container's backup waits while its app is busy, keyed by
		// target id so a rename keeps it.
		version: deferralMigration,
		name:    "defer_policies",
		sql: `CREATE TABLE IF NOT EXISTS defer_policies (
  target_id   TEXT    PRIMARY KEY,
  retry_min   INTEGER NOT NULL DEFAULT 30,
  window_from TEXT    NOT NULL DEFAULT '',
  window_to   TEXT    NOT NULL DEFAULT '',
  max_hours   INTEGER NOT NULL DEFAULT 12,
  at_deadline TEXT    NOT NULL DEFAULT 'give-up',
  preset      TEXT    NOT NULL DEFAULT '',
  api_key_enc BLOB,
  paused_min  INTEGER NOT NULL DEFAULT 0,
  fail_open   INTEGER NOT NULL DEFAULT 1,
  net_kib     INTEGER NOT NULL DEFAULT 0,
  net_min     INTEGER NOT NULL DEFAULT 5
);`,
	},
	{
		// The container backups waiting for their app, so a restart tries
		// them again.
		version: deferralMigration + 1,
		name:    "deferred_backups",
		sql: `CREATE TABLE IF NOT EXISTS deferred_backups (
  target_id TEXT    PRIMARY KEY,
  container TEXT    NOT NULL,
  since     INTEGER NOT NULL,
  next_try  INTEGER NOT NULL,
  tries     INTEGER NOT NULL DEFAULT 1,
  reason    TEXT    NOT NULL DEFAULT ''
);`,
	},
	{
		// When a deferred run's backup is tried again, NULL on every other run.
		version:          deferralMigration + 2,
		name:             "runs_retry_at",
		alreadySatisfied: columnPresent("runs", "retry_at"),
		sql:              `ALTER TABLE runs ADD COLUMN retry_at INTEGER;`,
	},
	{
		// The names given to the folders the domain paths share, which have no
		// row of their own to carry one. Keyed by the location's key.
		version: locationNameMigration,
		name:    "location_names",
		sql: `CREATE TABLE IF NOT EXISTS location_names (
  location TEXT PRIMARY KEY,
  name     TEXT NOT NULL
);`,
	},
	{
		// How many snapshots an off-site replication copied, NULL on every
		// other run and on replications from before it was counted.
		version:          runCopiedMigration,
		name:             "runs_copied",
		alreadySatisfied: columnPresent("runs", "copied"),
		sql:              `ALTER TABLE runs ADD COLUMN copied INTEGER;`,
	},
	{
		// A direct repository has no settings of its own on any page, so one an
		// import or an older version left apart from its target takes the
		// target's again. Append-only stays on for both when either had it.
		version: directFollowsTargetMigration,
		name:    "direct_follows_target",
		sql: `
UPDATE offsite_targets SET immutable = 1
 WHERE role = 'offsite' AND immutable = 0
   AND EXISTS (SELECT 1 FROM offsite_targets r
                WHERE r.role = 'repo' AND r.companion_of = offsite_targets.id AND r.immutable = 1);
UPDATE offsite_targets SET
  (storage_class, immutable, retention_keep_last, retention_keep_daily, retention_keep_weekly,
   retention_keep_monthly, retention_keep_yearly, compression, limit_upload, limit_download, growth_budget_gb) =
  (SELECT t.storage_class, t.immutable, t.retention_keep_last, t.retention_keep_daily, t.retention_keep_weekly,
          t.retention_keep_monthly, t.retention_keep_yearly,
          CASE lower(trim(t.compression)) WHEN 'auto' THEN '' ELSE lower(trim(t.compression)) END,
          t.limit_upload, t.limit_download, t.growth_budget_gb
     FROM offsite_targets t WHERE t.role = 'offsite' AND t.id = offsite_targets.companion_of)
 WHERE role = 'repo' AND companion_of <> ''
   AND EXISTS (SELECT 1 FROM offsite_targets t WHERE t.role = 'offsite' AND t.id = offsite_targets.companion_of);`,
	},
	{
		// A skip list that names a removed target refuses every save of its
		// default and every import of a file that carries it, so such ids go.
		version: removedSkipsMigration,
		name:    "skips_without_removed_targets",
		sql:     droppedSkipSQL("placement_defaults") + droppedSkipSQL("offsite_copy_rules"),
		report:  droppedSkipLines,
	},
	{
		// The places each section's own folder lay before it moved, so the
		// backups left there can still be found. An install whose own folders
		// never moved has no rows.
		version:          formerOwnFoldersMigration,
		name:             "former_own_folders",
		alreadySatisfied: tablePresent("former_own_folders"),
		sql: `CREATE TABLE IF NOT EXISTS former_own_folders (
  domain         TEXT    NOT NULL,
  repo           TEXT    NOT NULL,
  creds_ref      TEXT    NOT NULL DEFAULT '',
  destination_id TEXT    NOT NULL DEFAULT '',
  left_at        INTEGER NOT NULL,
  PRIMARY KEY (domain, repo)
);`,
	},
	{
		// Whether the user accepted that a storage location cannot refuse a
		// delete. A row from before has not.
		version:          deleteRiskMigration,
		name:             "offsite_targets_delete_risk_accepted",
		alreadySatisfied: columnPresent("offsite_targets", "delete_risk_accepted"),
		sql:              `ALTER TABLE offsite_targets ADD COLUMN delete_risk_accepted INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		// An entry's own plan counts by itself. Where the switch that gated
		// plans was off, the stored ones did nothing, so they go before they
		// would start to count.
		version: ownPlansCountMigration,
		name:    "own_plans_count",
		report:  inertOwnPlanLines,
		sql: `UPDATE targets      SET schedule_cadence = '' WHERE (SELECT per_item_schedules FROM settings) = 0;
UPDATE vms          SET schedule_cadence = '' WHERE (SELECT per_item_schedules FROM settings) = 0;
UPDATE file_sets    SET schedule_cadence = '' WHERE (SELECT per_item_schedules FROM settings) = 0;
UPDATE zfs_datasets SET schedule_cadence = '' WHERE (SELECT per_item_schedules FROM settings) = 0;`,
	},
	{
		// An own folder in a storage location ages by that location's How long
		// to keep card. One that pruned by the shared rule before keeps that
		// rule as its own. One that kept everything starts to follow the card.
		version: ownFolderKeepMigration,
		name:    "own_folder_keep_follows_location",
		report:  ownFolderKeepLines,
		sql:     ownFolderKeepSQL,
	},
	{
		// Keeping one year holds only this year's newest backup, so the Balanced
		// preset keeps two. A place on its old counts would read as custom values
		// otherwise, and the rule only ever keeps more.
		version: balancedKeepMigration,
		name:    "balanced_keeps_two_years",
		report:  balancedKeepLines,
		sql:     balancedKeepSQL(),
	},
	{
		// Moving an own folder onto a copy whose card was 0 wrote an all-zero keep
		// rule the location's page did not show, and that rule outranks the card
		// set later. It goes where the card has values, so the section follows it.
		// A named repository would start to prune by the shared rule without it,
		// so a section with one keeps the rule and the log says so.
		version: hiddenZeroRuleMigration,
		name:    "own_folder_drops_hidden_zero_rule",
		report:  hiddenZeroRuleLines,
		sql:     hiddenZeroRuleSQL(),
	},
	{
		// The cards of the folders the domain paths share. A folder with none
		// ages by the shared local rule, as it did.
		version: locationKeepMigration,
		name:    "location_keep",
		sql: `CREATE TABLE IF NOT EXISTS location_keep (
  location     TEXT PRIMARY KEY,
  keep_last    INTEGER NOT NULL,
  keep_daily   INTEGER NOT NULL,
  keep_weekly  INTEGER NOT NULL,
  keep_monthly INTEGER NOT NULL,
  keep_yearly  INTEGER NOT NULL
);`,
	},
	{
		version:          removalByUpdateMigration,
		name:             "container_removal_by_update",
		alreadySatisfied: columnPresent("container_restore_removals", "by_update"),
		sql:              `ALTER TABLE container_restore_removals ADD COLUMN by_update INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		// What an emergency added beside what it replaced, for an undo: the
		// saved sign-ins of a recovery kit and the targets of its places.
		version:          emergencyAddedMigration,
		name:             "replaced_sign_ins_added",
		alreadySatisfied: columnPresent("replaced_sign_ins", "added"),
		sql:              `ALTER TABLE replaced_sign_ins ADD COLUMN added TEXT NOT NULL DEFAULT '';`,
	},
	{
		// What each section's plan was at the last look and when that last changed,
		// so a plan set today is not held to a database that is a month old.
		version: sectionPlansMigration,
		name:    "section_plans",
		sql: `CREATE TABLE IF NOT EXISTS section_plans (
  domain     TEXT PRIMARY KEY,
  signature  TEXT NOT NULL,
  changed_at INTEGER NOT NULL
);`,
	},
	{
		// A received repository on a server with a login needs that login, as a
		// pull source does.
		version:          receivedRepoSignInMigration,
		name:             "received_repo_sign_in",
		alreadySatisfied: columnPresent("received_repos", "creds_ref"),
		sql:              `ALTER TABLE received_repos ADD COLUMN creds_ref TEXT NOT NULL DEFAULT '';`,
	},
	{
		// Telling a repository that went from one that never came needs to know
		// it was read once.
		version:          receivedRepoReadMigration,
		name:             "received_repo_last_read",
		alreadySatisfied: columnPresent("received_repos", "last_read_at"),
		sql:              `ALTER TABLE received_repos ADD COLUMN last_read_at INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		// A repository that could not be opened was recorded as a failed integrity
		// check, which says nothing about its integrity, and held back the alert of
		// the next real failure.
		version: receivedRepoUnreadVerdictMigration,
		name:    "received_repo_drops_unread_verdicts",
		sql: `UPDATE received_repos SET last_check_ok = NULL, last_check_error = ''
WHERE last_check_ok = 0 AND (
  last_check_error LIKE 'the received repository does not exist yet%'
  OR last_check_error LIKE 'could not reach the received repository%'
  OR last_check_error LIKE 'could not open the received repository%'
  OR last_check_error LIKE 'the rest-server rejected these credentials%');`,
	},
	{
		// Where a source's snapshots lie, so moving the own folder does not copy
		// them all again.
		version:          pullLandingMigration,
		name:             "pull_source_landing",
		alreadySatisfied: columnPresent("pull_sources", "landing"),
		sql:              `ALTER TABLE pull_sources ADD COLUMN landing TEXT NOT NULL DEFAULT '';`,
	},
	{
		// A record older than its target, with no copy to that target that ever
		// worked, is about a location removed before the target was added, and it
		// keeps every copy from starting. A named repository has no such runs to
		// tell by, and keeps its record.
		version: staleEstablishedMigration,
		name:    "established_repos_forget_earlier_locations",
		sql: `DELETE FROM established_repos
 WHERE repo NOT LIKE '/%'
   AND EXISTS (SELECT 1 FROM offsite_targets t
                WHERE t.repo = established_repos.repo
                  AND t.role = 'offsite'
                  AND t.created_at > established_repos.created_at
                  AND NOT EXISTS (SELECT 1 FROM offsite_runs r WHERE r.offsite_target_id = t.id AND r.ok = 1));`,
	},
	{
		// How many connections restic opens to a storage location. Zero, which
		// every row from before holds, is restic's default.
		version:          connectionsMigration,
		name:             "offsite_targets_connections",
		alreadySatisfied: columnPresent("offsite_targets", "connections"),
		sql:              `ALTER TABLE offsite_targets ADD COLUMN connections INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		version: sharedReposMigration,
		name:    "shared_repos",
		sql: `CREATE TABLE IF NOT EXISTS shared_repos (
  id         TEXT PRIMARY KEY,
  repo       TEXT NOT NULL UNIQUE,
  owner      TEXT NOT NULL,
  created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS shared_repo_members (
  shared_repo_id TEXT NOT NULL REFERENCES shared_repos(id) ON DELETE CASCADE,
  host           TEXT NOT NULL,
  instance_id    TEXT NOT NULL,
  name           TEXT NOT NULL DEFAULT '',
  position       INTEGER NOT NULL,
  PRIMARY KEY (shared_repo_id, host)
);`,
	},
	{
		version: sharedJoinsMigration,
		name:    "shared_repo_joins",
		sql: `CREATE TABLE IF NOT EXISTS shared_repo_server (
  id             INTEGER PRIMARY KEY CHECK (id = 1),
  container_name TEXT NOT NULL,
  folder         TEXT NOT NULL,
  host_path      TEXT NOT NULL,
  port           INTEGER NOT NULL,
  user           TEXT NOT NULL,
  password_enc   BLOB NOT NULL,
  repo           TEXT NOT NULL,
  created_at     INTEGER NOT NULL,
  check_verdict  TEXT NOT NULL DEFAULT '',
  check_detail   TEXT NOT NULL DEFAULT '',
  checked_at     INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS shared_repo_joins (
  direction   TEXT NOT NULL,
  member_id   TEXT NOT NULL,
  member_name TEXT NOT NULL DEFAULT '',
  host        TEXT NOT NULL DEFAULT '',
  state       TEXT NOT NULL,
  repo        TEXT NOT NULL DEFAULT '',
  user        TEXT NOT NULL DEFAULT '',
  login_enc   BLOB NOT NULL,
  once_enc    BLOB NOT NULL,
  once_key    TEXT NOT NULL DEFAULT '',
  created_at  INTEGER NOT NULL,
  decided_at  INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (direction, member_id)
);`,
	},
	{
		version: sharedUpkeepMigration,
		name:    "shared_repo_upkeep",
		sql: `CREATE TABLE IF NOT EXISTS shared_repo_upkeep (
  shared_repo_id TEXT PRIMARY KEY REFERENCES shared_repos(id) ON DELETE CASCADE,
  keep_last      INTEGER NOT NULL DEFAULT 0,
  keep_daily     INTEGER NOT NULL DEFAULT 0,
  keep_weekly    INTEGER NOT NULL DEFAULT 0,
  keep_monthly   INTEGER NOT NULL DEFAULT 0,
  keep_yearly    INTEGER NOT NULL DEFAULT 0,
  keep_set       INTEGER NOT NULL DEFAULT 0,
  prune_cadence  TEXT    NOT NULL,
  prune_hours    INTEGER NOT NULL,
  max_unused     INTEGER NOT NULL,
  check_subset   INTEGER NOT NULL,
  pruned_window  INTEGER NOT NULL DEFAULT 0,
  forget_report  TEXT    NOT NULL DEFAULT '',
  prune_report   TEXT    NOT NULL DEFAULT '',
  space_report   TEXT    NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS shared_repo_space (
  owner TEXT PRIMARY KEY,
  space TEXT NOT NULL
);`,
	},
	{
		version: sharedHolderMigration,
		name:    "shared_repo_holder",
		sql: `CREATE TABLE IF NOT EXISTS shared_holder_notices (
  shared_repo_id TEXT NOT NULL REFERENCES shared_repos(id) ON DELETE CASCADE,
  instance_id    TEXT NOT NULL,
  PRIMARY KEY (shared_repo_id, instance_id)
);
CREATE TABLE IF NOT EXISTS shared_repo_taken_over (
  shared_repo_id TEXT PRIMARY KEY REFERENCES shared_repos(id) ON DELETE CASCADE,
  by_instance    TEXT NOT NULL,
  by_name        TEXT NOT NULL DEFAULT '',
  at             INTEGER NOT NULL
);`,
	},
	{
		// A copy the owner of a shared repository held off while it pruned
		// copied nothing, and its run says so instead of passing for a copy
		// that found the target current.
		version:          offsiteRunsDeferredMigration,
		name:             "offsite_runs_deferred",
		alreadySatisfied: columnPresent("offsite_runs", "deferred"),
		sql:              `ALTER TABLE offsite_runs ADD COLUMN deferred INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		version: sharedFormerMigration,
		name:    "shared_repo_former",
		sql: `CREATE TABLE IF NOT EXISTS shared_repo_former (
  shared_repo_id TEXT NOT NULL REFERENCES shared_repos(id) ON DELETE CASCADE,
  host           TEXT NOT NULL,
  instance_id    TEXT NOT NULL,
  name           TEXT NOT NULL,
  left_at        INTEGER NOT NULL,
  forget_error   TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (shared_repo_id, host)
);`,
	},
	{
		// The notification settings turn into a list of channels at the next
		// start. They are sealed with APP_KEY, so the API converts them and
		// this table keeps the config it converted from.
		version: notifyChannelsMigration,
		name:    "notify_before_channels",
		sql: `CREATE TABLE IF NOT EXISTS notify_before_channels (
  id           INTEGER PRIMARY KEY CHECK (id = 1),
  conf         TEXT    NOT NULL,
  converted_at INTEGER NOT NULL
);`,
	},
	{
		// The group runs on the parleyport kit, which keeps who is approved
		// and who was removed in one sealed blob. A member is found there by
		// its key, and nobody sets this instance's address by hand any more.
		version:          groupKitMigration,
		name:             "group_kit_state",
		alreadySatisfied: columnPresent("group_state", "kit_state_enc"),
		sql: `ALTER TABLE group_state ADD COLUMN kit_state_enc BLOB NOT NULL DEFAULT x'';
CREATE INDEX IF NOT EXISTS member_keys_by_key ON member_keys (key);
UPDATE group_state SET direct_url_manual = 0;`,
	},
	{
		// Every member of a group on the kit signs its calls, so the list of
		// members that may call unsigned goes.
		version: legacyMembersGoneMigration,
		name:    "legacy_members_gone",
		sql:     `DROP TABLE IF EXISTS legacy_members;`,
	},
	{
		// BombVault joins a fortress with its phrase and keeps the secret,
		// so that it can show the phrase again and take a new one. Everything
		// but the name of the server is sealed under the APP_KEY.
		version: fortressMembershipMigration,
		name:    "fortress_membership",
		sql: `CREATE TABLE IF NOT EXISTS fortress_membership (
  id           INTEGER PRIMARY KEY CHECK (id = 1),
  secret_enc   BLOB NOT NULL DEFAULT x'',
  previous_enc BLOB NOT NULL DEFAULT x'',
  seed_enc     BLOB NOT NULL DEFAULT x'',
  state_enc    BLOB NOT NULL DEFAULT x'',
  device       TEXT NOT NULL DEFAULT ''
);
INSERT OR IGNORE INTO fortress_membership (id) VALUES (1);`,
	},
	{
		// The group's pairing moves into the fortress with a store of its
		// own, so the group keeps its state on the old phrase for the
		// members that have not followed yet.
		version:          fortressPairingMigration,
		name:             "fortress_pairing",
		alreadySatisfied: columnPresent("fortress_membership", "pairing_enc"),
		sql:              `ALTER TABLE fortress_membership ADD COLUMN pairing_enc BLOB NOT NULL DEFAULT x'';`,
	},
	{
		// The secret of the phrase before a change is kept for a while after
		// it, so the change is dated.
		version:          fortressChangedMigration,
		name:             "fortress_changed_at",
		alreadySatisfied: columnPresent("fortress_membership", "changed_at"),
		sql:              `ALTER TABLE fortress_membership ADD COLUMN changed_at INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		// A removed member can come back with the phrase until it changes,
		// and the page says so across a restart.
		version:          fortressRemovedMigration,
		name:             "fortress_removed",
		alreadySatisfied: columnPresent("fortress_membership", "removed_here"),
		sql: `ALTER TABLE fortress_membership ADD COLUMN removed_enc BLOB NOT NULL DEFAULT x'';
ALTER TABLE fortress_membership ADD COLUMN removed_here INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		// Each app allows this itself in the fortress, so nothing reads the
		// column.
		version:          appImportMigration,
		name:             "settings_app_import_enabled",
		alreadySatisfied: columnPresent("settings", "app_import_enabled"),
		sql:              `ALTER TABLE settings ADD COLUMN app_import_enabled INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		// An instance whose data may not leave the premises says so once,
		// instead of reading a missing off-site copy in every section.
		version:          noOffsiteByChoiceMigration,
		name:             "settings_no_offsite_by_choice",
		alreadySatisfied: columnPresent("settings", "no_offsite_by_choice"),
		sql:              `ALTER TABLE settings ADD COLUMN no_offsite_by_choice INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		version: hostSnapshotPlansMigration,
		name:    "host_snapshot_plans",
		sql: `CREATE TABLE IF NOT EXISTS host_snapshot_plans (
	id          TEXT PRIMARY KEY,
	kind        TEXT NOT NULL,
	fs          TEXT NOT NULL DEFAULT '',
	source      TEXT NOT NULL,
	cadence     TEXT NOT NULL,
	keep        INTEGER NOT NULL,
	recursive   INTEGER NOT NULL DEFAULT 0,
	skip_asleep INTEGER NOT NULL DEFAULT 1,
	enabled     INTEGER NOT NULL DEFAULT 1,
	created_at  INTEGER NOT NULL,
	last_run_at INTEGER NOT NULL DEFAULT 0,
	last_code   TEXT NOT NULL DEFAULT '',
	last_detail TEXT NOT NULL DEFAULT ''
);`,
	},
	{
		// A node's APP_KEY is made here and kept sealed, since home derives
		// the link to the node and its restic password from it.
		version:          nodesMigration,
		name:             "nodes",
		alreadySatisfied: tablePresent("nodes"),
		sql: `CREATE TABLE IF NOT EXISTS nodes (
	id          TEXT PRIMARY KEY,
	name        TEXT NOT NULL,
	app_key_enc BLOB NOT NULL,
	relay_mode  TEXT NOT NULL,
	relay_url   TEXT NOT NULL DEFAULT '',
	created_at  INTEGER NOT NULL,
	adopted_at  INTEGER NOT NULL DEFAULT 0
);`,
	},
	{
		version:          nodeLinkMigration,
		name:             "node_link",
		alreadySatisfied: tablePresent("node_link"),
		sql: `CREATE TABLE IF NOT EXISTS node_link (
	id          INTEGER PRIMARY KEY CHECK (id = 1),
	home_id     TEXT NOT NULL DEFAULT '',
	adopted_at  INTEGER NOT NULL DEFAULT 0,
	released_at INTEGER NOT NULL DEFAULT 0
);
INSERT OR IGNORE INTO node_link (id) VALUES (1);`,
	},
	{
		// A node that missed its release stays until it hears it.
		version:          nodeStateMigration,
		name:             "nodes_state",
		alreadySatisfied: columnPresent("nodes", "state"),
		sql:              `ALTER TABLE nodes ADD COLUMN state TEXT NOT NULL DEFAULT '';`,
	},
	{
		version:          nodePlacementsMigration,
		name:             "node_placements",
		alreadySatisfied: tablePresent("node_placements"),
		sql: `CREATE TABLE IF NOT EXISTS node_placements (
	domain    TEXT PRIMARY KEY,
	repo      TEXT NOT NULL,
	creds_enc BLOB NOT NULL,
	ca_pem    TEXT NOT NULL DEFAULT '',
	set_at    INTEGER NOT NULL
);`,
	},
	{
		// home's receiver is where nodes write too, at an address of its own
		// that they reach from outside.
		version:          receiverNodeAddressMigration,
		name:             "receiver_server_node_address",
		alreadySatisfied: columnPresent("receiver_server", "node_url"),
		sql: `ALTER TABLE receiver_server ADD COLUMN node_url TEXT NOT NULL DEFAULT '';
ALTER TABLE receiver_server ADD COLUMN node_ca_pem TEXT NOT NULL DEFAULT '';`,
	},
	{
		// A node's login on the receiver comes with the node, not from a role
		// a member asked for.
		version:          receiverLoginForNodeMigration,
		name:             "receiver_logins_for_node",
		alreadySatisfied: columnPresent("receiver_logins", "for_node"),
		sql:              `ALTER TABLE receiver_logins ADD COLUMN for_node INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		version:          receivedRepoNodeMigration,
		name:             "received_repos_node_id",
		alreadySatisfied: columnPresent("received_repos", "node_id"),
		sql:              `ALTER TABLE received_repos ADD COLUMN node_id TEXT NOT NULL DEFAULT '';`,
	},
	{
		// Where a node's backups go, and whether it still has to hear a
		// change to it, such as a new address of the receiver.
		version:          nodePlacementKindMigration,
		name:             "nodes_placement",
		alreadySatisfied: columnPresent("nodes", "placement"),
		sql: `ALTER TABLE nodes ADD COLUMN placement TEXT NOT NULL DEFAULT '';
ALTER TABLE nodes ADD COLUMN placement_due INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		version:          nodePlacementTargetMigration,
		name:             "nodes_placement_target",
		alreadySatisfied: columnPresent("nodes", "placement_target"),
		sql:              `ALTER TABLE nodes ADD COLUMN placement_target TEXT NOT NULL DEFAULT '';`,
	},
	{
		// Home decides when a node backs up. A start it could not make
		// while the node was away is due until it can.
		version:          nodeScheduleMigration,
		name:             "nodes_schedule",
		alreadySatisfied: columnPresent("nodes", "containers_cadence"),
		sql: `ALTER TABLE nodes ADD COLUMN containers_cadence TEXT NOT NULL DEFAULT '';
ALTER TABLE nodes ADD COLUMN files_cadence TEXT NOT NULL DEFAULT '';
ALTER TABLE nodes ADD COLUMN containers_started_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE nodes ADD COLUMN files_started_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE nodes ADD COLUMN seen_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE nodes ADD COLUMN pruned_window INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		version:          nodeRunsMigration,
		name:             "node_runs",
		alreadySatisfied: tablePresent("node_runs"),
		sql: `CREATE TABLE IF NOT EXISTS node_runs (
	node_id     TEXT NOT NULL,
	id          TEXT NOT NULL,
	domain      TEXT NOT NULL,
	target      TEXT NOT NULL DEFAULT '',
	status      TEXT NOT NULL,
	started_at  INTEGER NOT NULL,
	finished_at INTEGER NOT NULL DEFAULT 0,
	error       TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (node_id, id)
);`,
	},
	{
		version:          nodeEpisodesMigration,
		name:             "node_episodes",
		alreadySatisfied: tablePresent("node_episodes"),
		sql: `CREATE TABLE IF NOT EXISTS node_episodes (
	node_id TEXT NOT NULL,
	episode TEXT NOT NULL,
	since   INTEGER NOT NULL,
	PRIMARY KEY (node_id, episode)
);`,
	},
	{
		// A node that keeps its own backups is a source home fetches from.
		version:          pullSourceNodeMigration,
		name:             "pull_sources_node_id",
		alreadySatisfied: columnPresent("pull_sources", "node_id"),
		sql:              `ALTER TABLE pull_sources ADD COLUMN node_id TEXT NOT NULL DEFAULT '';`,
	},
	{
		// A node reaches a repository it keeps itself on its own disk, not
		// through the address home fetches it at.
		version:          nodePlacementKeptMigration,
		name:             "node_placements_kept",
		alreadySatisfied: columnPresent("node_placements", "kept"),
		sql:              `ALTER TABLE node_placements ADD COLUMN kept INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		// A node set up anew is adopted and placed again, at a storage
		// location with the sign-in it was placed there with.
		version:          nodeAdoptAgainMigration,
		name:             "nodes_adopt_again",
		alreadySatisfied: columnPresent("nodes", "adoption_due"),
		sql: `ALTER TABLE nodes ADD COLUMN adoption_due INTEGER NOT NULL DEFAULT 0;
ALTER TABLE nodes ADD COLUMN placement_sign_in TEXT NOT NULL DEFAULT '';`,
	},
	{
		// Home keeps a node's containers, folder sets and runs sealed, so a
		// node set up anew gets them back.
		version:          nodeRecordsMigration,
		name:             "nodes_records",
		alreadySatisfied: columnPresent("nodes", "records_enc"),
		sql:              `ALTER TABLE nodes ADD COLUMN records_enc BLOB NOT NULL DEFAULT x'';`,
	},
	{
		// A node's backups can follow home's off-site copies. The hosts of
		// those copies outlive the node, since its copies stay where they went.
		version:          nodeCopyOnwardMigration,
		name:             "nodes_copy_onward",
		alreadySatisfied: tablePresent("onward_hosts"),
		sql: `ALTER TABLE nodes ADD COLUMN copy_onward INTEGER NOT NULL DEFAULT 0;
CREATE TABLE IF NOT EXISTS onward_hosts (
	host    TEXT PRIMARY KEY,
	node_id TEXT NOT NULL
);`,
	},
	{
		// The sign-in keeps its accounts, sessions and passkeys here, as
		// documents of the kit. The login columns of settings and the
		// passkeys table are what it imports from on its first start.
		version:          signInDocsMigration,
		name:             "signin_docs",
		alreadySatisfied: tablePresent(SignInTable),
		sql:              signInDocsTable,
	},
	{
		// Passkeys and sign-in services need the address people reach this
		// instance at, which the request's Host never decides.
		version:          publicAddressMigration,
		name:             "public_address",
		alreadySatisfied: tablePresent("public_address"),
		sql: `CREATE TABLE IF NOT EXISTS public_address (
	id  INTEGER PRIMARY KEY CHECK (id = 1),
	url TEXT NOT NULL
);`,
	},
	{
		// Keys, tokens, grants and phones answer to the account that made or
		// let them in, so they end with it. A row from before names nobody
		// and stays with the owner.
		version:          credentialAccountMigration,
		name:             "credential_accounts",
		alreadySatisfied: columnPresent("mcp_keys", "account"),
		sql: `ALTER TABLE mcp_keys ADD COLUMN account TEXT NOT NULL DEFAULT '';
CREATE TABLE IF NOT EXISTS phone_accounts (
	member_id TEXT PRIMARY KEY,
	account   TEXT NOT NULL,
	ended_at  INTEGER NOT NULL DEFAULT 0
);`,
	},
	{
		// A phone of the group always pairs, and the Instances page keeps one
		// out, so the switch for pairing phones goes.
		version: phonePairingGoneMigration,
		name:    "phone_pairing_gone",
		sql:     `DROP TABLE IF EXISTS phone_pairing;`,
	},
	{
		// A finding settled on a paired phone keeps its hold on the old
		// backups until a sign-in with the password ends it.
		version:          anomalyHoldKeptMigration,
		name:             "anomaly_hold_kept",
		alreadySatisfied: columnPresent("anomalies", "hold_kept"),
		sql:              `ALTER TABLE anomalies ADD COLUMN hold_kept INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		// A folder set can leave out every file above a size in bytes. Zero,
		// the default every existing set gets, backs up files of any size.
		version:          fileSetSizeLimitMigration,
		name:             "file_sets_max_file_size",
		alreadySatisfied: columnPresent("file_sets", "max_file_size"),
		sql:              `ALTER TABLE file_sets ADD COLUMN max_file_size INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		// Home adopts a member of its group as a node, and the node keeps the
		// key home holds a copy of along with what it needs to reach home
		// after a restart. A node paired by compose keeps its rows as they are.
		version:          nodePhraseMigration,
		name:             "node_phrase_pairing",
		alreadySatisfied: columnPresent("node_link", "planner_id"),
		sql: `ALTER TABLE nodes ADD COLUMN member_id TEXT NOT NULL DEFAULT '';
ALTER TABLE node_link ADD COLUMN key_enc BLOB NOT NULL DEFAULT x'';
ALTER TABLE node_link ADD COLUMN home_key BLOB NOT NULL DEFAULT x'';
ALTER TABLE node_link ADD COLUMN relay_mode TEXT NOT NULL DEFAULT '';
ALTER TABLE node_link ADD COLUMN relay_url TEXT NOT NULL DEFAULT '';
ALTER TABLE node_link ADD COLUMN planner_id TEXT NOT NULL DEFAULT '';`,
	},
	{
		// The defaults make every node paired by compose a server that home
		// plans.
		version:          nodeKindMigration,
		name:             "nodes_kind_own_plan",
		alreadySatisfied: columnPresent("nodes", "own_plan"),
		sql: `ALTER TABLE nodes ADD COLUMN kind TEXT NOT NULL DEFAULT '';
ALTER TABLE nodes ADD COLUMN own_plan INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		version:          nodeOSMigration,
		name:             "nodes_os",
		alreadySatisfied: columnPresent("nodes", "os"),
		sql:              `ALTER TABLE nodes ADD COLUMN os TEXT NOT NULL DEFAULT '';`,
	},
	{
		// A desktop backs up whole disks as images in sets of their own,
		// with their own schedule and keep rule.
		version:          diskSetsMigration,
		name:             "disk_sets",
		alreadySatisfied: tablePresent("disk_sets"),
		sql: `CREATE TABLE IF NOT EXISTS disk_sets (
  id         TEXT    PRIMARY KEY,
  name       TEXT    NOT NULL UNIQUE,
  disks      TEXT    NOT NULL DEFAULT '[]',
  mode       TEXT    NOT NULL DEFAULT '',
  target     TEXT    NOT NULL DEFAULT '',
  keep       TEXT    NOT NULL DEFAULT '[0,0,0,0,0]',
  schedule   TEXT    NOT NULL DEFAULT '',
  no_tpm     INTEGER NOT NULL DEFAULT 0,
  drill_days INTEGER NOT NULL DEFAULT 0,
  enabled    INTEGER NOT NULL DEFAULT 1,
  created_at INTEGER NOT NULL
);`,
	},
	{
		// An entry can be left out of start tests. Polarity "off" so existing
		// entries keep taking part.
		version:          startTestOffMigration,
		name:             "targets_start_test_off",
		alreadySatisfied: columnPresent("targets", "start_test_off"),
		sql:              `ALTER TABLE targets ADD COLUMN start_test_off INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		// The containers a start test starts beside an entry, such as its
		// database.
		version:          startWithMigration,
		name:             "targets_start_with",
		alreadySatisfied: columnPresent("targets", "start_with"),
		sql:              `ALTER TABLE targets ADD COLUMN start_with TEXT NOT NULL DEFAULT '[]';`,
	},
	{
		// A restore of several entries keeps what each entry was asked to do
		// and how it went, so the ones that failed can be restored again.
		version:          restoreBatchesMigration,
		name:             "restore_batches",
		alreadySatisfied: tablePresent("restore_batches"),
		sql: `CREATE TABLE IF NOT EXISTS restore_batches (
  id         TEXT    PRIMARY KEY,
  created_at INTEGER NOT NULL,
  retry_of   TEXT    NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS restore_batch_items (
  batch_id TEXT    NOT NULL REFERENCES restore_batches(id) ON DELETE CASCADE,
  idx      INTEGER NOT NULL,
  label    TEXT    NOT NULL DEFAULT '',
  request  TEXT    NOT NULL DEFAULT '',
  choice   TEXT    NOT NULL DEFAULT '',
  outcome  TEXT    NOT NULL DEFAULT 'waiting',
  error    TEXT    NOT NULL DEFAULT '',
  run_id   TEXT    NOT NULL DEFAULT '',
  PRIMARY KEY (batch_id, idx)
);
CREATE INDEX IF NOT EXISTS idx_restore_batch_items_run ON restore_batch_items(run_id);`,
	},
	{
		// A restore an assistant asked for over MCP. Nothing runs until a
		// signed-in person approves it; expiry is read from expires_at, so a
		// request nobody answered needs no sweep to stop being approvable.
		version:          restoreRequestMigration,
		name:             "mcp_restore_requests",
		alreadySatisfied: tablePresent("mcp_restore_requests"),
		sql: `CREATE TABLE IF NOT EXISTS mcp_restore_requests (
  id           TEXT    PRIMARY KEY,
  key_id       TEXT    NOT NULL,
  key_label    TEXT    NOT NULL DEFAULT '',
  domain       TEXT    NOT NULL,
  item_id      TEXT    NOT NULL DEFAULT '',
  item_name    TEXT    NOT NULL,
  snapshot_id  TEXT    NOT NULL DEFAULT '',
  target       TEXT    NOT NULL DEFAULT 'replace',
  backup_first INTEGER NOT NULL DEFAULT 1,
  state        TEXT    NOT NULL DEFAULT 'pending',
  created_at   INTEGER NOT NULL,
  expires_at   INTEGER NOT NULL,
  decided_at   INTEGER NOT NULL DEFAULT 0,
  decided_by   TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_mcp_restore_requests_state ON mcp_restore_requests(state, expires_at);
CREATE INDEX IF NOT EXISTS idx_mcp_restore_requests_key ON mcp_restore_requests(key_id, created_at);`,
	},
	{
		// Off by default: a key that may start backups is not thereby one that
		// may ask for restores.
		version:          restoreRequestMigration + 1,
		name:             "mcp_keys_can_request_restores",
		alreadySatisfied: columnPresent("mcp_keys", "can_request_restores"),
		sql:              `ALTER TABLE mcp_keys ADD COLUMN can_request_restores INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		version:          relayServeURLMigration,
		name:             "group_state_relay_serve_url",
		alreadySatisfied: columnPresent("group_state", "relay_serve_url"),
		sql:              `ALTER TABLE group_state ADD COLUMN relay_serve_url TEXT NOT NULL DEFAULT '';`,
	},
	{
		// The templates of an Android phone's app backups, one JSON body each.
		version: androidMigrationBase,
		name:    "android_templates",
		sql: `CREATE TABLE IF NOT EXISTS android_templates (
  id         TEXT    PRIMARY KEY,
  name       TEXT    NOT NULL UNIQUE,
  body       TEXT    NOT NULL,
  created_at INTEGER NOT NULL
);`,
	},
	{
		// The last backup of each part of each app, which the Apps page shows
		// without asking the repository.
		version: androidMigrationBase + 1,
		name:    "android_app_backups",
		sql: `CREATE TABLE IF NOT EXISTS android_app_backups (
  package     TEXT    NOT NULL,
  part        TEXT    NOT NULL,
  repo        TEXT    NOT NULL DEFAULT '',
  snapshot_id TEXT    NOT NULL,
  at          INTEGER NOT NULL,
  bytes       INTEGER NOT NULL,
  PRIMARY KEY (package, part)
);`,
	},
	{
		// Every backup of a part stays a version with a note of its own and a
		// protect flag, and an app keeps its labels when it is uninstalled.
		version: androidMigrationBase + 2,
		name:    "android_app_versions_and_labels",
		sql: `CREATE TABLE IF NOT EXISTS android_app_versions (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  package     TEXT    NOT NULL,
  part        TEXT    NOT NULL,
  repo        TEXT    NOT NULL DEFAULT '',
  snapshot_id TEXT    NOT NULL,
  at          INTEGER NOT NULL,
  bytes       INTEGER NOT NULL,
  note        TEXT    NOT NULL DEFAULT '',
  protected   INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_android_app_versions_package ON android_app_versions(package, part, at);
INSERT INTO android_app_versions (package, part, repo, snapshot_id, at, bytes)
  SELECT package, part, repo, snapshot_id, at, bytes FROM android_app_backups;
DROP TABLE android_app_backups;
CREATE TABLE IF NOT EXISTS android_app_labels (
  package TEXT NOT NULL,
  label   TEXT NOT NULL,
  PRIMARY KEY (package, label)
);`,
	},
	{
		// The runs of a phone over its apps and folders, for the history.
		version: androidMigrationBase + 3,
		name:    "android_runs",
		sql: `CREATE TABLE IF NOT EXISTS android_runs (
  id            TEXT    PRIMARY KEY,
  kind          TEXT    NOT NULL,
  plan          TEXT    NOT NULL DEFAULT '',
  subject       TEXT    NOT NULL DEFAULT '',
  status        TEXT    NOT NULL,
  started_at    INTEGER NOT NULL,
  finished_at   INTEGER NOT NULL DEFAULT 0,
  apps          INTEGER NOT NULL DEFAULT 0,
  folders       INTEGER NOT NULL DEFAULT 0,
  failed        INTEGER NOT NULL DEFAULT 0,
  bytes         INTEGER NOT NULL DEFAULT 0,
  files_new     INTEGER NOT NULL DEFAULT 0,
  files_changed INTEGER NOT NULL DEFAULT 0,
  files_removed INTEGER NOT NULL DEFAULT 0,
  error         TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_android_runs_started ON android_runs(started_at);`,
	},
	{
		// What a backup holds of an app, so an app that is gone from the phone
		// still has a name and a version, and one brought over from another
		// phone is known as such. files is NULL where nothing was counted.
		version:          androidMigrationBase + 4,
		name:             "android_app_versions_describe_the_app",
		alreadySatisfied: columnPresent("android_app_versions", "imported"),
		sql: `ALTER TABLE android_app_versions ADD COLUMN label TEXT NOT NULL DEFAULT '';
ALTER TABLE android_app_versions ADD COLUMN version_name TEXT NOT NULL DEFAULT '';
ALTER TABLE android_app_versions ADD COLUMN version_code INTEGER NOT NULL DEFAULT 0;
ALTER TABLE android_app_versions ADD COLUMN files INTEGER;
ALTER TABLE android_app_versions ADD COLUMN imported INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		// A member that is let in again gets its user back, and with it the
		// folder its backups are in.
		version:          androidMigrationBase + 5,
		name:             "receiver_logins_revoked_at",
		alreadySatisfied: columnPresent("receiver_logins", "revoked_at"),
		sql:              `ALTER TABLE receiver_logins ADD COLUMN revoked_at INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		version:          androidMigrationBase + 6,
		name:             "android_runs_note",
		alreadySatisfied: columnPresent("android_runs", "note"),
		sql:              `ALTER TABLE android_runs ADD COLUMN note TEXT NOT NULL DEFAULT '';`,
	},
	{
		// What a phone needs to run a backed up app, and the store it came from.
		version:          androidMigrationBase + 7,
		name:             "android_app_versions_needs",
		alreadySatisfied: columnPresent("android_app_versions", "installer"),
		sql: `ALTER TABLE android_app_versions ADD COLUMN min_sdk INTEGER NOT NULL DEFAULT 0;
ALTER TABLE android_app_versions ADD COLUMN abis TEXT NOT NULL DEFAULT '';
ALTER TABLE android_app_versions ADD COLUMN installer TEXT NOT NULL DEFAULT '';`,
	},
	{
		version:          androidMigrationBase + 8,
		name:             "settings_export_credentials",
		alreadySatisfied: columnPresent("settings", "export_credentials"),
		sql:              `ALTER TABLE settings ADD COLUMN export_credentials INTEGER NOT NULL DEFAULT 1;`,
	},
	{
		version:          androidMigrationBase + 9,
		name:             "settings_copies",
		alreadySatisfied: columnPresent("settings", "copies_on"),
		sql: `ALTER TABLE settings ADD COLUMN copies_on INTEGER NOT NULL DEFAULT 1;
ALTER TABLE settings ADD COLUMN copies_every_days INTEGER NOT NULL DEFAULT 1;
ALTER TABLE settings ADD COLUMN copies_at TEXT NOT NULL DEFAULT '03:00';
ALTER TABLE settings ADD COLUMN copies_keep INTEGER NOT NULL DEFAULT 7;
ALTER TABLE settings ADD COLUMN copies_folder TEXT NOT NULL DEFAULT '';
CREATE TABLE IF NOT EXISTS settings_copies (
  name  TEXT PRIMARY KEY,
  print TEXT NOT NULL
);`,
	},
	{
		// The two rates of traffic_settings in KiB/s, the unit of every other
		// limit. One Mbit/s is 125000 bytes a second.
		version:          trafficKiBMigration,
		name:             "traffic_settings_kib",
		alreadySatisfied: columnPresent("traffic_settings", "stream_threshold_kib"),
		sql: `ALTER TABLE traffic_settings ADD COLUMN stream_threshold_kib INTEGER NOT NULL DEFAULT 250;
ALTER TABLE traffic_settings ADD COLUMN idle_net_kib INTEGER NOT NULL DEFAULT 125;
UPDATE traffic_settings SET stream_threshold_kib = CAST(ROUND(stream_mbit * 125000 / 1024.0) AS INTEGER),
  idle_net_kib = CAST(ROUND(idle_net_mbit * 125000 / 1024.0) AS INTEGER);
ALTER TABLE traffic_settings DROP COLUMN stream_mbit;
ALTER TABLE traffic_settings DROP COLUMN idle_net_mbit;`,
	},
	{
		// leader is the container a stack's other members wait for, empty for a
		// container whose own app is busy.
		version:          androidMigrationBase + 11,
		name:             "stacks_together",
		alreadySatisfied: columnPresent("settings", "stacks_together"),
		sql: `ALTER TABLE settings ADD COLUMN stacks_together INTEGER NOT NULL DEFAULT 0;
ALTER TABLE settings ADD COLUMN include_new_containers INTEGER NOT NULL DEFAULT 0;
ALTER TABLE deferred_backups ADD COLUMN leader TEXT NOT NULL DEFAULT '';`,
	},
	{
		// The login password has a key of its own in the repositories. mark is
		// a hash of the stored password hash, so a changed password shows.
		version:          passwordKeysMigration,
		name:             "password_keys",
		alreadySatisfied: tablePresent("password_keys"),
		sql: `CREATE TABLE IF NOT EXISTS password_keys (
  repo   TEXT    PRIMARY KEY,
  key_id TEXT    NOT NULL DEFAULT '',
  state  TEXT    NOT NULL,
  mark   TEXT    NOT NULL DEFAULT '',
  at     INTEGER NOT NULL DEFAULT 0
);`,
	},
	{
		// The restore checks still to do, so a restart does not lose them.
		version:          passwordKeysMigration + 1,
		name:             "pending_drills",
		alreadySatisfied: tablePresent("pending_drills"),
		sql: `CREATE TABLE IF NOT EXISTS pending_drills (
  id        INTEGER PRIMARY KEY AUTOINCREMENT,
  domain    TEXT    NOT NULL,
  source    TEXT    NOT NULL,
  kind      TEXT    NOT NULL,
  scheduled INTEGER NOT NULL DEFAULT 0,
  starts    INTEGER NOT NULL DEFAULT 0,
  UNIQUE (domain, source, kind)
);`,
	},
	{
		// Reading a sample of the local backups costs nothing but time, so a
		// new installation does it. The off-site trial restore downloads whole
		// backups and waits for somebody to switch it on.
		version:          checksDecidedMigration,
		name:             "settings_checks_decided",
		alreadySatisfied: columnPresent("settings", "checks_decided"),
		sql:              `ALTER TABLE settings ADD COLUMN checks_decided INTEGER NOT NULL DEFAULT 0;`,
		newInstall:       `UPDATE settings SET drills_enabled = 1, drills_schedule = '` + ChecksSchedule + `', offsite_drills_enabled = 0;`,
	},
	{
		version:          androidChecksMigration,
		name:             "android_checks",
		alreadySatisfied: tablePresent("android_settings"),
		sql: `CREATE TABLE IF NOT EXISTS android_checks (
  repo      TEXT    PRIMARY KEY,
  at        INTEGER NOT NULL,
  damaged   INTEGER NOT NULL,
  automatic INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS android_settings (
  id         INTEGER PRIMARY KEY CHECK (id = 1),
  auto_check INTEGER NOT NULL DEFAULT 1
);
INSERT OR IGNORE INTO android_settings (id) VALUES (1);`,
	},
	{
		version:          androidChecksMigration + 1,
		name:             "android_runs_error_code",
		alreadySatisfied: columnPresent("android_runs", "error_code"),
		sql: `ALTER TABLE android_runs ADD COLUMN error_code TEXT NOT NULL DEFAULT '';
ALTER TABLE android_runs ADD COLUMN error_item TEXT NOT NULL DEFAULT '';
ALTER TABLE android_runs ADD COLUMN error_count INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		version:          startTestDumpMigration,
		name:             "start_tests_dump",
		alreadySatisfied: columnPresent("start_tests", "dump_id"),
		sql:              `ALTER TABLE start_tests ADD COLUMN dump_id TEXT NOT NULL DEFAULT '';`,
	},
	{
		version: sqliteFilesMigration,
		name:    "database_files",
		sql: `CREATE TABLE IF NOT EXISTS database_files (
  target_id TEXT NOT NULL, path TEXT NOT NULL,
  checked_at INTEGER NOT NULL DEFAULT 0, content TEXT NOT NULL DEFAULT '',
  run_id TEXT NOT NULL DEFAULT '', run_at INTEGER NOT NULL DEFAULT 0,
  problem TEXT NOT NULL DEFAULT '', bad_run_id TEXT NOT NULL DEFAULT '',
  last_good_run_id TEXT NOT NULL DEFAULT '', last_good_at INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (target_id, path)
);
CREATE TABLE IF NOT EXISTS database_listings (
  target_id TEXT PRIMARY KEY, listed_at INTEGER NOT NULL, selection TEXT NOT NULL
);`,
	},
	{
		version:          androidChecksMigration + 4,
		name:             "phone_plans",
		alreadySatisfied: tablePresent("phone_plans"),
		sql: `CREATE TABLE IF NOT EXISTS phone_plans (
  member_id   TEXT    PRIMARY KEY,
  report      TEXT    NOT NULL,
  reported_at INTEGER NOT NULL,
  wanted      TEXT    NOT NULL,
  outcome     TEXT    NOT NULL
);`,
	},
	{
		version:          androidChecksMigration + 5,
		name:             "file_sets_program",
		alreadySatisfied: columnPresent("file_sets", "program"),
		sql:              `ALTER TABLE file_sets ADD COLUMN program TEXT NOT NULL DEFAULT '';`,
	},
	{
		// Each number of parts has its own turn, because a repository can be
		// checked with more than one percentage at a time.
		version:          androidChecksMigration + 6,
		name:             "checked_parts",
		alreadySatisfied: tablePresent("checked_parts"),
		sql: `CREATE TABLE IF NOT EXISTS checked_parts (
  repo  TEXT    NOT NULL,
  parts INTEGER NOT NULL,
  part  INTEGER NOT NULL,
  PRIMARY KEY (repo, parts)
);`,
	},
	{
		version:          androidChecksMigration + 7,
		name:             "android_check_percent",
		alreadySatisfied: columnPresent("android_settings", "check_percent"),
		sql:              `ALTER TABLE android_settings ADD COLUMN check_percent INTEGER NOT NULL DEFAULT 5;`,
	},
	{
		version:          androidChecksMigration + 8,
		name:             "settings_restore_folder_chosen",
		alreadySatisfied: columnPresent("settings", "restore_folder_chosen"),
		sql:              `ALTER TABLE settings ADD COLUMN restore_folder_chosen INTEGER NOT NULL DEFAULT 0;`,
	},
	{
		version:          androidChecksMigration + 9,
		name:             "repairs",
		alreadySatisfied: tablePresent("repairs"),
		sql: `CREATE TABLE IF NOT EXISTS repairs (
  domain     TEXT    NOT NULL,
  source     TEXT    NOT NULL,
  stage      TEXT    NOT NULL,
  state      TEXT    NOT NULL,
  started_at INTEGER NOT NULL,
  PRIMARY KEY (domain, source)
);`,
	},
}

// hiddenZeroRuleRows are the sections with an all-zero own keep rule whose own
// folder lies in a location with values on its card, with that location's name
// and whether dropping the rule would start to prune a named repository.
func hiddenZeroRuleRows() string {
	var path strings.Builder
	path.WriteString("CASE p.domain")
	for _, d := range offsiteFieldDomains {
		fmt.Fprintf(&path, " WHEN '%[1]s' THEN s.%[1]s_path", d)
	}
	path.WriteString(" END")
	base := `rtrim(trim(d.repo), '/')`
	return `
SELECT p.domain AS domain, d.name AS name,
       s.retention_keep_last + s.retention_keep_daily + s.retention_keep_weekly + s.retention_keep_monthly + s.retention_keep_yearly > 0
       AND EXISTS (SELECT 1 FROM (
                     SELECT repo AS id, 'containers' AS domain FROM targets
                     UNION SELECT repo, 'vms' FROM vms
                     UNION SELECT repo, 'files' FROM file_sets
                     UNION SELECT repo, 'zfs' FROM zfs_datasets
                     UNION SELECT home, domain FROM placement_defaults) u
                     JOIN offsite_targets r ON r.id = u.id AND r.role = 'repo' AND r.companion_of = ''
                    WHERE u.domain = p.domain) AS held
  FROM offsite_targets p
  JOIN offsite_targets d ON d.id = p.destination_id AND d.role = 'destination'
  JOIN settings s ON s.id = 1
  JOIN json_each(CASE WHEN json_valid(s.retention_overrides) THEN s.retention_overrides ELSE '{}' END) rule ON rule.key = p.domain
 WHERE p.role = 'primary'
   AND COALESCE(json_extract(rule.value, '$.keepLast'), 0) = 0 AND COALESCE(json_extract(rule.value, '$.keepDaily'), 0) = 0
   AND COALESCE(json_extract(rule.value, '$.keepWeekly'), 0) = 0 AND COALESCE(json_extract(rule.value, '$.keepMonthly'), 0) = 0
   AND COALESCE(json_extract(rule.value, '$.keepYearly'), 0) = 0
   AND d.retention_keep_last + d.retention_keep_daily + d.retention_keep_weekly + d.retention_keep_monthly + d.retention_keep_yearly > 0
   AND rtrim(trim(` + path.String() + `), '/') = ` + base + ` || CASE WHEN ` + base + ` LIKE '%:' THEN '' ELSE '/' END
       || CASE p.domain WHEN 'config' THEN 'selfbackup' ELSE p.domain END`
}

// hiddenZeroRuleSQL drops the rules of hiddenZeroRuleRows that hold no named
// repository back.
func hiddenZeroRuleSQL() string {
	dropped := `SELECT domain FROM (` + hiddenZeroRuleRows() + `) WHERE NOT held`
	return `UPDATE settings SET retention_overrides = (
  SELECT json_group_object(key, json(value)) FROM json_each(settings.retention_overrides)
   WHERE key NOT IN (` + dropped + `))
 WHERE id = 1 AND EXISTS (` + dropped + `);`
}

// hiddenZeroRuleLines says for each section of hiddenZeroRuleRows what became of
// its rule.
func hiddenZeroRuleLines(tx *sql.Tx) ([]string, error) {
	rows, err := tx.Query(hiddenZeroRuleRows() + ` ORDER BY p.domain`)
	if err != nil {
		return nil, err
	}
	defer rows.Close() //nolint:errcheck // read-only
	var lines []string
	for rows.Next() {
		var domain, name string
		var held bool
		if err := rows.Scan(&domain, &name, &held); err != nil {
			return nil, err
		}
		if held {
			lines = append(lines, fmt.Sprintf("retention: %s keeps its all-zero keep rule, since a named repository of it would start to prune by the shared rule without it", domain))
			continue
		}
		lines = append(lines, fmt.Sprintf("retention: %s lost its all-zero keep rule, and its own folder in %s ages by that location's How long to keep card", domain, name))
	}
	return lines, rows.Err()
}

// oldBalancedColumns is the condition that the keep columns starting with prefix
// hold the old Balanced counts.
func oldBalancedColumns(prefix string) string {
	return prefix + `keep_last = 0 AND ` + prefix + `keep_daily = 7 AND ` + prefix + `keep_weekly = 4 AND ` +
		prefix + `keep_monthly = 6 AND ` + prefix + `keep_yearly = 1`
}

// oldBalancedRule is the condition that the rule in a json_each row's value
// holds the old Balanced counts.
const oldBalancedRule = `COALESCE(json_extract(value, '$.keepLast'), 0) = 0 AND json_extract(value, '$.keepDaily') = 7
  AND json_extract(value, '$.keepWeekly') = 4 AND json_extract(value, '$.keepMonthly') = 6 AND json_extract(value, '$.keepYearly') = 1`

// balancedKeepSQL moves every stored rule on the old Balanced counts to the new
// ones. A copy that follows its location moves with it, so it goes on following.
func balancedKeepSQL() string {
	rules := func(column string) string {
		return `UPDATE settings SET ` + column + ` = (
  SELECT json_group_object(key, json(CASE WHEN ` + oldBalancedRule + ` THEN json_set(value, '$.keepYearly', 2) ELSE value END))
    FROM json_each(settings.` + column + `))
 WHERE json_valid(` + column + `) AND EXISTS (SELECT 1 FROM json_each(settings.` + column + `) WHERE ` + oldBalancedRule + `);
`
	}
	return `UPDATE settings SET retention_keep_yearly = 2 WHERE ` + oldBalancedColumns("retention_") + `;
UPDATE settings SET offsite_retention_keep_yearly = 2 WHERE ` + oldBalancedColumns("offsite_retention_") + `;
UPDATE offsite_targets SET retention_keep_yearly = 2 WHERE ` + oldBalancedColumns("retention_") + `;
` + rules("retention_overrides") + rules("offsite_retention_overrides")
}

// balancedKeepLines names each place balancedKeepSQL moves.
func balancedKeepLines(tx *sql.Tx) ([]string, error) {
	overrides := func(column, label string) string {
		return `SELECT '` + label + ` ' || key FROM settings,
       json_each(CASE WHEN json_valid(settings.` + column + `) THEN settings.` + column + ` ELSE '{}' END)
 WHERE ` + oldBalancedRule
	}
	//nolint:gosec // G202: every fragment is a literal from this file.
	rows, err := tx.Query(`SELECT 'the shared local rule' FROM settings WHERE ` + oldBalancedColumns("retention_") + `
UNION ALL SELECT 'the shared off-site rule' FROM settings WHERE ` + oldBalancedColumns("offsite_retention_") + `
UNION ALL ` + overrides("retention_overrides", "the own rule of") + `
UNION ALL ` + overrides("offsite_retention_overrides", "the off-site rule of") + `
UNION ALL SELECT COALESCE(NULLIF(d.name, ''), NULLIF(t.name, ''), 'A location') || CASE WHEN t.domain <> '' THEN ' for ' || t.domain ELSE '' END
  FROM offsite_targets t LEFT JOIN offsite_targets d ON d.id = t.destination_id
 WHERE ` + oldBalancedColumns("t.retention_") + `
ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close() //nolint:errcheck // read-only
	var lines []string
	for rows.Next() {
		var place string
		if err := rows.Scan(&place); err != nil {
			return nil, err
		}
		lines = append(lines, "retention: "+place+" stays on Balanced and keeps 2 yearly instead of 1")
	}
	return lines, rows.Err()
}

// ownFolderKeepRows are the sections whose own folder was put into a storage
// location and that have no keep rule of their own, with the location's name,
// whether its card differs from the shared rule, and whether the shared rule
// prunes at all. A row whose path was typed over since then lies in no
// location and ages by the shared rule either way, so keeping that rule as its
// own changes nothing it does.
const ownFolderKeepRows = `
SELECT p.domain AS domain, d.name AS name,
       d.retention_keep_last <> s.retention_keep_last OR d.retention_keep_daily <> s.retention_keep_daily
         OR d.retention_keep_weekly <> s.retention_keep_weekly OR d.retention_keep_monthly <> s.retention_keep_monthly
         OR d.retention_keep_yearly <> s.retention_keep_yearly AS differs,
       s.retention_keep_last + s.retention_keep_daily + s.retention_keep_weekly + s.retention_keep_monthly + s.retention_keep_yearly > 0 AS prunes
  FROM offsite_targets p
  JOIN offsite_targets d ON d.id = p.destination_id AND d.role = 'destination'
  JOIN settings s ON s.id = 1
 WHERE p.role = 'primary'
   AND json_type(CASE WHEN json_valid(s.retention_overrides) THEN s.retention_overrides ELSE '{}' END, '$.' || p.domain) IS NULL`

// ownFolderKeepSQL gives each section of ownFolderKeepRows whose card differs
// from a shared rule that prunes that rule as its own.
const ownFolderKeepSQL = `UPDATE settings SET retention_overrides = (
  SELECT json_group_object(key, json(value)) FROM (
    SELECT key, value FROM json_each(CASE WHEN json_valid(settings.retention_overrides) THEN settings.retention_overrides ELSE '{}' END)
    UNION ALL
    SELECT k.domain, json_object('keepLast', settings.retention_keep_last, 'keepDaily', settings.retention_keep_daily,
             'keepWeekly', settings.retention_keep_weekly, 'keepMonthly', settings.retention_keep_monthly,
             'keepYearly', settings.retention_keep_yearly)
      FROM (` + ownFolderKeepRows + `) k
     WHERE k.differs AND k.prunes))
 WHERE id = 1 AND EXISTS (SELECT 1 FROM (` + ownFolderKeepRows + `) k WHERE k.differs AND k.prunes);`

// ownFolderKeepLines says for each section whether ownFolderKeepSQL keeps its
// rule or lets it follow its location's card.
func ownFolderKeepLines(tx *sql.Tx) ([]string, error) {
	rows, err := tx.Query(ownFolderKeepRows + ` ORDER BY p.domain`)
	if err != nil {
		return nil, err
	}
	defer rows.Close() //nolint:errcheck // read-only
	var lines []string
	for rows.Next() {
		var domain, name string
		var differs, prunes bool
		if err := rows.Scan(&domain, &name, &differs, &prunes); err != nil {
			return nil, err
		}
		switch {
		case !differs:
		case prunes:
			lines = append(lines, fmt.Sprintf("retention: %s keeps the shared keep rule as its own, since %s's How long to keep card says otherwise", domain, name))
		default:
			lines = append(lines, fmt.Sprintf("retention: the own folder of %s in %s kept every backup and from now on ages by that location's How long to keep card", domain, name))
		}
	}
	return lines, rows.Err()
}

// inertOwnPlanLines names each own plan the switch left unused, which the
// own_plans_count migration clears.
func inertOwnPlanLines(tx *sql.Tx) ([]string, error) {
	var on int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(per_item_schedules), 1) FROM settings`).Scan(&on); err != nil || on != 0 {
		return nil, err
	}
	rows, err := tx.Query(`SELECT 'container', container_name, schedule_cadence FROM targets WHERE schedule_cadence <> ''
UNION ALL SELECT 'VM', name, schedule_cadence FROM vms WHERE schedule_cadence <> ''
UNION ALL SELECT 'folder set', name, schedule_cadence FROM file_sets WHERE schedule_cadence <> ''
UNION ALL SELECT 'ZFS item', dataset, schedule_cadence FROM zfs_datasets WHERE schedule_cadence <> ''
ORDER BY 1 COLLATE NOCASE, 2`)
	if err != nil {
		return nil, err
	}
	defer rows.Close() //nolint:errcheck // read-only
	var lines []string
	for rows.Next() {
		var kind, name, cadence string
		if err := rows.Scan(&kind, &name, &cadence); err != nil {
			return nil, err
		}
		lines = append(lines, fmt.Sprintf("schedule: cleared the unused own plan %q of %s %s, so it keeps following its section", cadence, kind, name))
	}
	return lines, rows.Err()
}

// droppedSkipLines names each id droppedSkipSQL takes out, once per domain, in
// the words of the repair at start.
func droppedSkipLines(tx *sql.Tx) ([]string, error) {
	gone := func(table string) string {
		return `SELECT t.domain, j.value
  FROM ` + table + ` t, json_each(CASE WHEN json_valid(t.skip) THEN t.skip ELSE '[]' END) j
 WHERE j.value <> '*'
   AND j.value NOT IN (SELECT id FROM offsite_targets WHERE role = 'offsite' AND domain = t.domain)`
	}
	rows, err := tx.Query(gone("placement_defaults") + ` UNION ` + gone("offsite_copy_rules") + ` ORDER BY 1, 2`)
	if err != nil {
		return nil, err
	}
	defer rows.Close() //nolint:errcheck // read-only
	var lines []string
	for rows.Next() {
		var domain, id string
		if err := rows.Scan(&domain, &id); err != nil {
			return nil, err
		}
		lines = append(lines, fmt.Sprintf("placement: took %s out of the %s skip lists, since no copy of the section has that id", id, domain))
	}
	return lines, rows.Err()
}

// droppedSkipSQL takes out of table's skip lists every id that names no
// off-site target of the row's domain.
func droppedSkipSQL(table string) string {
	gone := `value <> '*' AND value NOT IN (SELECT id FROM offsite_targets WHERE role = 'offsite' AND domain = ` + table + `.domain)`
	return `UPDATE ` + table + ` SET skip = (
  SELECT json_group_array(value) FROM (
    SELECT value FROM json_each(` + table + `.skip) WHERE NOT (` + gone + `) ORDER BY value))
 WHERE json_valid(skip) AND EXISTS (SELECT 1 FROM json_each(` + table + `.skip) WHERE ` + gone + `);
`
}

// offsiteFieldDomains are the domains with an off-site field in the settings,
// named as the column names them.
var offsiteFieldDomains = []string{"containers", "vms", "flash", "config", "files", "zfs"}

// leftoverTargetsSQL clears destination ids that name no destination, deletes
// the switched-off primary rows of cleared off-site fields that hold no
// history together with their unused direct repositories, and clears every
// off-site field whose domain has no target row left.
func leftoverTargetsSQL() string {
	var field, clear strings.Builder
	field.WriteString("(SELECT CASE t.domain")
	for _, d := range offsiteFieldDomains {
		fmt.Fprintf(&field, " WHEN '%[1]s' THEN %[1]s_offsite", d)
		fmt.Fprintf(&clear, `UPDATE settings SET %[1]s_offsite = '', %[1]s_offsite_immutable = 0
 WHERE %[1]s_offsite <> '' AND NOT EXISTS (SELECT 1 FROM offsite_targets WHERE role = 'offsite' AND domain = '%[1]s');
`, d)
	}
	field.WriteString(" END FROM settings WHERE id = 1)")
	leftover := `t.role = 'offsite' AND t.sort_order = 0 AND t.enabled = 0 AND t.destination_id = ''
   AND ` + field.String() + ` = ''
   AND NOT EXISTS (SELECT 1 FROM offsite_runs WHERE offsite_target_id = t.id)
   AND NOT EXISTS (SELECT 1 FROM tamper_tests WHERE offsite_target_id = t.id)
   AND NOT EXISTS (SELECT 1 FROM restore_drills WHERE offsite_target_id = t.id)
   AND NOT EXISTS (SELECT 1 FROM offsite_item_copies WHERE target_id = t.id)
   AND NOT EXISTS (SELECT 1 FROM offsite_observations WHERE target_id = t.id)`
	return `UPDATE offsite_targets SET destination_id = '', own_settings = 0
 WHERE role = 'offsite' AND destination_id <> ''
   AND destination_id NOT IN (SELECT id FROM offsite_targets WHERE role = 'destination');
DELETE FROM offsite_targets AS r
 WHERE r.role = 'repo' AND r.companion_of <> ''
   AND EXISTS (SELECT 1 FROM offsite_targets t WHERE t.id = r.companion_of AND ` + leftover + `)
   AND NOT EXISTS (SELECT 1 FROM targets WHERE repo = r.id)
   AND NOT EXISTS (SELECT 1 FROM vms WHERE repo = r.id)
   AND NOT EXISTS (SELECT 1 FROM file_sets WHERE repo = r.id)
   AND NOT EXISTS (SELECT 1 FROM zfs_datasets WHERE repo = r.id)
   AND NOT EXISTS (SELECT 1 FROM placement_defaults WHERE home = r.id);
DELETE FROM offsite_targets AS t
 WHERE ` + leftover + `
   AND NOT EXISTS (SELECT 1 FROM offsite_targets r WHERE r.role = 'repo' AND r.companion_of = t.id);
` + clear.String()
}

// dbDumpMigrationBase numbers the three database-dump columns from one place,
// so they keep their order if the base has to move before release.
const dbDumpMigrationBase = 123

// zfsMigrationBase numbers the twelve steps of the ZFS domain from one place,
// so they keep their order if the base has to move before release.
const zfsMigrationBase = 126

// anomalyMigrationBase numbers the anomaly schema from one place, for the same
// reason dbDumpMigrationBase does.
const anomalyMigrationBase = 138

// mcpMigrationBase numbers the MCP server's migrations from one place, so they
// keep their order if the base has to move before release.
const mcpMigrationBase = 141

// zfsMemberMetricsMigration numbers the per-dataset source metrics. They extend
// a ZFS table for anomaly detection, so they need both schemas and come after
// every block above.
const zfsMemberMetricsMigration = mcpMigrationBase + 2

// zfsRecoveryMigration numbers the two steps that restore what the anomaly
// branch numbering hid. The next migration takes 148: the published MCP
// branch build recorded its two as 146 and 147, and a database that ran it
// would skip anything else numbered so.
const zfsRecoveryMigration = zfsMemberMetricsMigration + 1

// mcpActivityMigration numbers the per-key activity record. It skips the two
// numbers zfsRecoveryMigration explains.
const mcpActivityMigration = 148

// mcpOAuthMigration numbers the OAuth sign-in of the MCP endpoint.
const mcpOAuthMigration = mcpActivityMigration + 4

// retentionYearlyMigration starts the block of retention and destination
// settings, 160 to 169.
const retentionYearlyMigration = 160

// verifyMigrationBase numbers the restore probes and start tests from one
// place, for the same reason dbDumpMigrationBase does.
const verifyMigrationBase = 180

// insightMigration numbers the migrations behind the change notice, the load
// summary of a run and the size breakdown.
const insightMigration = 190

// zfsPropertiesMigration numbers the column that keeps each dataset's ZFS
// properties.
const zfsPropertiesMigration = 200

// trafficMigration numbers the streaming and idle settings.
const trafficMigration = 210

// vmBlocksMigration numbers the changed-block VM backup table. 220 to 229 are
// kept for it so branches built alongside it do not collide.
const vmBlocksMigration = 220

// apiMigrationBase numbers the public API, the Home Assistant link and the
// network announcement.
const apiMigrationBase = 230

// misnumbered holds records that branch builds wrote under numbers another
// migration holds. Migrate forgets them, so the owner of the number runs there
// too. The guards of target_aliases, vm_uuid and target_alias_prev_definition
// record those again under their own numbers, and notify_before_channels runs
// again to no effect, since its table is there already.
var misnumbered = []struct {
	version int
	name    string
}{
	{109, "target_aliases"},
	{110, "vm_uuid"},
	{111, "target_alias_prev_definition"},
	{109, "named_repo_already_offsite"},
	{850, "notify_before_channels"},
}

// pairingMigration numbers pairing by phrase. It starts at 250, above the
// numbers other branches have taken.
const pairingMigration = 250

// appMemberMigration numbers what the Android app as a group member needs,
// in a block of its own above pairing.
const appMemberMigration = 270

// destinationMigration numbers the destinations that are set up once and
// offered to every domain, 280 to 289.
const destinationMigration = 280

// receiverServerMigration numbers the rest-server a receiving instance sets
// up for its group, 290 to 299.
const receiverServerMigration = 290

// zfsReplicaMigration numbers the ZFS replica, 300 to 304.
const zfsReplicaMigration = 300

// locationMigration numbers what the storage locations add, 305 to 309.
const locationMigration = 305

// roleRequestMigration numbers the requests between paired instances for the
// roles Receiver and Fetcher, 310 to 314.
const roleRequestMigration = 310

// restoreFolderMigration numbers the restore folder per section, 325 and 326,
// and the acknowledgement of a failed copy, 327.
const restoreFolderMigration = 325

// declinedMigration numbers the entries nobody wants backed up, 335.
const declinedMigration = 335

// oneLineMigration numbers the guard against line breaks in what the recovery
// kit prints, 336.
const oneLineMigration = 336

// depositProofMigration numbers the key an install proves its deposits with,
// 337, the check value of the APP_KEY, 338, the sign-ins an emergency
// replaced, 339, and the version that last opened the database, 340.
const depositProofMigration = 337

// keyHardeningMigration numbers what was added to the tables of
// keyRolesMigration afterwards, from 350, the keys members sign with, 353,
// and the switch for pairing phones, 354.
const keyHardeningMigration = 350

// updateEveryContainerMigration numbers the switch that updates every
// container after its backup, 355.
const updateEveryContainerMigration = 355

// legacyMembersMigration numbers the members that may call unsigned, 356,
// and the removal of those that pinned a key, 357.
const legacyMembersMigration = 356

// oneLineUpsertMigration numbers the guard against line breaks for the
// saves that insert a row over itself, 358.
const oneLineUpsertMigration = 358

// endSessionsMigration numbers the sign-out of every session issued before
// sessions of paired phones were told apart, 359.
const endSessionsMigration = 359

// placesOffMigration numbers the places a section was switched off at by
// hand, 360.
const placesOffMigration = 360

// formerHomesMigration numbers the places an item left when it followed its
// section, 361.
const formerHomesMigration = 361

// replicaMountMigration numbers the mount setting of the replica servers.
const replicaMountMigration = 366

// memberURLMigration numbers the direct address kept with a member's Fleet row.
const memberURLMigration = 367

// drillSubjectMigration numbers the columns that name what a DR drill
// restored.
const drillSubjectMigration = 370

// containerSnapshotMigration numbers the snapshot read of containers on ZFS,
// 380 to 384.
const containerSnapshotMigration = 380

// anomalyRebaseMigration numbers the series whose source BombVault changed
// itself.
const anomalyRebaseMigration = 390

// primaryKeepMigration numbers the keep-policy a domain's primary off-site
// target takes from its storage location.
const primaryKeepMigration = 400

// leftoverTargetsMigration numbers the clean-up of off-site rows no storage
// page lists.
const leftoverTargetsMigration = 410

// signInsMigration numbers the record of the shared sign-in turning into a
// saved one, 420 to 424.
const signInsMigration = 420

// backupMemoryMigration numbers the memory limit of a restic process.
const backupMemoryMigration = 430

// memberSeenMigration numbers when a member was last in reach.
const memberSeenMigration = 440

// roleWithdrawalsMigration numbers the role requests withdrawn while their
// member was out of reach.
const roleWithdrawalsMigration = 450

// depositPendingMigration numbers the deposit a keeper may hold without
// having answered for it.
const depositPendingMigration = 451

// vmRestartMigration numbers the record of the VMs a backup shut down.
const vmRestartMigration = 460

// replicaTargetSinceMigration numbers when a ZFS item's replica got its
// current target.
const replicaTargetSinceMigration = 470

// pullLeftoversMigration numbers the move of earlier pulls out of the
// domain's own repository.
const pullLeftoversMigration = 480

// receiverLocationsMigration numbers the remembered addresses on members'
// receiving servers.
const receiverLocationsMigration = 490

// formerPeerAuthMigration numbers the key of the group this instance last
// left.
const formerPeerAuthMigration = 500

// removedPhonesMigration numbers the record of removed phones.
const removedPhonesMigration = 510

// passkeyVerifiedMigration numbers whether a passkey checked its holder at
// registration.
const passkeyVerifiedMigration = 520

// staleRestartsMigration numbers the clearing of old container restart
// records.
const staleRestartsMigration = 530

// repoGoneMigration numbers the record of remote repositories found gone.
const repoGoneMigration = 540

// restoreRemovalsMigration numbers the record of containers a restore removed.
const restoreRemovalsMigration = 550

// bareDrillTargetMigration numbers the stamping of bare off-site drills with
// the target they read.
const bareDrillTargetMigration = 560

// updateHoldMigration numbers the record of the image a restore went back
// from.
const updateHoldMigration = 570

// receiverReachedMigration numbers the host the receiver's check found.
const receiverReachedMigration = 580

// replicaSourceKeepMigration numbers how many replica snapshots a ZFS item
// keeps on this server.
const replicaSourceKeepMigration = 590

// deferralMigration numbers the backups that wait while their app is busy:
// the policies, the waiting backups and the retry time of a run.
const deferralMigration = 600

// locationNameMigration numbers the names of the folders the domain paths
// share.
const locationNameMigration = 610

// runCopiedMigration numbers how many snapshots an off-site replication
// copied.
const runCopiedMigration = 620

// directFollowsTargetMigration numbers the direct repositories taking every
// setting from their target again.
const directFollowsTargetMigration = 630

// removedSkipsMigration numbers the clean-up of skip lists that name removed
// targets.
const removedSkipsMigration = 640

// formerOwnFoldersMigration numbers the places own folders moved away from.
const formerOwnFoldersMigration = 650

// deleteRiskMigration numbers the storage locations accepted without delete
// protection.
const deleteRiskMigration = 660

// ownPlansCountMigration numbers the clean-up that lets an entry's own plan
// count without a switch.
const ownPlansCountMigration = 670

// ownFolderKeepMigration numbers the keep rule an own folder in a storage
// location takes from that location.
const ownFolderKeepMigration = 680

// balancedKeepMigration numbers the second year of the Balanced keep preset.
const balancedKeepMigration = 690

// hiddenZeroRuleMigration numbers the clean-up of all-zero keep rules a move into
// a storage location wrote where no page showed them.
const hiddenZeroRuleMigration = 700

// locationKeepMigration numbers the How long to keep cards of folders that have
// no row of their own.
const locationKeepMigration = 720

// removalByUpdateMigration tells a container an update removed from one a
// restore removed.
const removalByUpdateMigration = 760

// emergencyAddedMigration records what an emergency added beside what it
// replaced.
const emergencyAddedMigration = 770

// receivedRepoSignInMigration numbers the saved sign-in of a received repository.
const receivedRepoSignInMigration = 790

// receivedRepoReadMigration numbers when a received repository was last read.
const receivedRepoReadMigration = 791

// receivedRepoUnreadVerdictMigration numbers the clean-up of integrity verdicts
// on repositories that could not be opened.
const receivedRepoUnreadVerdictMigration = 792

// pullLandingMigration numbers the repository a pull source's snapshots lie in.
const pullLandingMigration = 793

// staleEstablishedMigration numbers the clean-up of records of repositories
// that were at a location's address before the location was added.
const staleEstablishedMigration = 800

// connectionsMigration numbers the connections a storage location allows.
const connectionsMigration = 830

// sharedReposMigration numbers the repositories several servers of a group
// back up into.
const sharedReposMigration = 840

// sharedJoinsMigration numbers the server of a shared repository and the way
// each member came into it.
const sharedJoinsMigration = 850

// sharedUpkeepMigration numbers how the owner keeps a shared repository and
// what a member last heard about the space there.
const sharedUpkeepMigration = 860

// sharedHolderMigration numbers the servers that have still to hear of a new
// holder of a shared repository, and who took one over from this server.
const sharedHolderMigration = 870

// offsiteRunsDeferredMigration numbers the mark of a copy that waited for the
// owner of a shared repository.
const offsiteRunsDeferredMigration = 880

// sharedFormerMigration numbers the servers that left a shared repository and
// whose snapshots are still there.
const sharedFormerMigration = 890

// sectionPlansMigration numbers the record of when a section's plan last changed.
const sectionPlansMigration = 780

// notifyChannelsMigration numbers the notification config kept from before
// channels.
const notifyChannelsMigration = 900

// groupKitMigration numbers the group's move onto the parleyport kit.
const groupKitMigration = 910

// legacyMembersGoneMigration numbers the end of members that call unsigned.
const legacyMembersGoneMigration = 920

// fortressMembershipMigration numbers this install's membership of a fortress.
const fortressMembershipMigration = 940

// fortressPairingMigration numbers the store of the pairing in the fortress.
const fortressPairingMigration = 941

// fortressChangedMigration numbers when the fortress phrase last changed.
const fortressChangedMigration = 942

// fortressRemovedMigration numbers the members this install took out of the
// fortress, and whether another member took it out.
const fortressRemovedMigration = 943

// appImportMigration numbers the switch that lets backups go back to the apps.
const appImportMigration = 950

// noOffsiteByChoiceMigration numbers the switch for keeping every backup on
// the premises.
const noOffsiteByChoiceMigration = 951

// hostSnapshotPlansMigration numbers the schedules of the server's own snapshots.
const hostSnapshotPlansMigration = 970

// nodesMigration numbers the servers home runs backups on.
const nodesMigration = 980

// nodeLinkMigration numbers a node's record of the home that adopted it.
const nodeLinkMigration = 981

// nodeStateMigration numbers whether home is still letting a node go.
const nodeStateMigration = 982

// nodePlacementsMigration numbers where a node sends each section's backups.
const nodePlacementsMigration = 983

// receiverNodeAddressMigration numbers the address nodes reach the receiver at.
const receiverNodeAddressMigration = 984

// receiverLoginForNodeMigration numbers the mark of a node's login.
const receiverLoginForNodeMigration = 985

// receivedRepoNodeMigration numbers the node a received repository is from.
const receivedRepoNodeMigration = 986

// nodePlacementKindMigration numbers where home sends a node's backups.
const nodePlacementKindMigration = 987

// nodePlacementTargetMigration numbers which receiver address or storage
// location a node's backups go to.
const nodePlacementTargetMigration = 988

// nodeScheduleMigration numbers when home backs up each section of a node.
const nodeScheduleMigration = 989

// nodeRunsMigration numbers what home learned of its nodes' runs.
const nodeRunsMigration = 990

// nodeEpisodesMigration numbers the alerts about a node that are still open.
const nodeEpisodesMigration = 991

// pullSourceNodeMigration numbers the node a pull source fetches from.
const pullSourceNodeMigration = 992

// nodePlacementKeptMigration numbers whether a node keeps a section's
// repository itself.
const nodePlacementKeptMigration = 993

// nodeAdoptAgainMigration numbers whether home has to adopt a node set up
// anew, and the sign-in its placement at a storage location uses.
const nodeAdoptAgainMigration = 994

// nodeRecordsMigration numbers the records home keeps of each node.
const nodeRecordsMigration = 995

// nodeCopyOnwardMigration numbers which nodes home copies onward and the
// hosts their copies carry.
const nodeCopyOnwardMigration = 996

// signInDocsMigration numbers the sign-in's documents.
const signInDocsMigration = 997

// publicAddressMigration numbers the address people reach this instance at.
const publicAddressMigration = 998

// credentialAccountMigration numbers the accounts keys and phones answer to.
const credentialAccountMigration = 999

// phonePairingGoneMigration numbers the end of the switch for pairing phones.
const phonePairingGoneMigration = 1000

// anomalyHoldKeptMigration numbers the holds findings keep after a phone
// settled them.
const anomalyHoldKeptMigration = 1001

// fileSetSizeLimitMigration numbers the size above which a folder set leaves
// files out.
const fileSetSizeLimitMigration = 1002

// nodePhraseMigration numbers the adoption of nodes through the group.
const nodePhraseMigration = 1003

// nodeKindMigration numbers a node's kind and whether it plans itself.
const nodeKindMigration = 1004

// nodeOSMigration numbers the system home last heard a node name.
const nodeOSMigration = 1005

// diskSetsMigration numbers the sets of whole disks a desktop images.
const diskSetsMigration = 1006

// startTestOffMigration numbers the per-entry switch that leaves an entry out
// of start tests.
const startTestOffMigration = 1007

// startWithMigration numbers the per-entry list of containers a start test
// starts beside it.
const startWithMigration = 1008

// restoreBatchesMigration numbers the record of a restore of several entries.
const restoreBatchesMigration = 1009

// restoreRequestMigration numbers the restores an assistant asks for over MCP
// and the key permission to ask, 1010 and 1011.
const restoreRequestMigration = restoreBatchesMigration + 1

// relayServeURLMigration numbers the address the others reach the relay of
// this instance at.
const relayServeURLMigration = 1012

// oneLineColumns are the names and locations the recovery kit prints.
var oneLineColumns = []struct {
	table string
	cols  []string
}{
	{"offsite_targets", []string{"name", "repo"}},
	{"mesh_offers", []string{"from_name", "suggested_domain", "repo", "rest_user"}},
	{"file_sets", []string{"name"}},
	{"settings", []string{
		"containers_path", "vms_path", "flash_path", "config_path", "files_path", "zfs_path",
		"containers_offsite", "vms_offsite", "flash_offsite", "config_offsite", "files_offsite", "zfs_offsite",
	}},
}

// ErrLineBreakText is what the database says when it refuses a name or a
// location that spans lines.
const ErrLineBreakText = "a name or a location must be on one line"

// oneLineTriggers refuses a line break in oneLineColumns on insert and on
// every update that changes the value. A value stored before the guard stays
// until somebody corrects it, so that saving something else still works.
func oneLineTriggers() string {
	var b strings.Builder
	for _, t := range oneLineColumns {
		var fresh, changed []string
		for _, c := range t.cols {
			broken := fmt.Sprintf("(instr(coalesce(NEW.%[1]s, ''), char(10)) + instr(coalesce(NEW.%[1]s, ''), char(13)) > 0)", c)
			fresh = append(fresh, broken)
			changed = append(changed, fmt.Sprintf("(NEW.%[1]s IS NOT OLD.%[1]s AND %[2]s)", c, broken))
		}
		fmt.Fprintf(&b, "CREATE TRIGGER IF NOT EXISTS one_line_%[1]s_insert BEFORE INSERT ON %[1]s WHEN %[2]s BEGIN SELECT RAISE(ABORT, '%[3]s'); END;\n",
			t.table, strings.Join(fresh, " OR "), ErrLineBreakText)
		fmt.Fprintf(&b, "CREATE TRIGGER IF NOT EXISTS one_line_%[1]s_update BEFORE UPDATE OF %[2]s ON %[1]s WHEN %[3]s BEGIN SELECT RAISE(ABORT, '%[4]s'); END;\n",
			t.table, strings.Join(t.cols, ", "), strings.Join(changed, " OR "), ErrLineBreakText)
	}
	return b.String()
}

// oneLineInsertTriggers rebuilds the insert guards of oneLineTriggers to pass a
// value the row already holds. SQLite fires the insert trigger of an upsert
// before it turns into an update, so a value stored before the guard would
// block every change to its row.
func oneLineInsertTriggers() string {
	var b strings.Builder
	for _, t := range oneLineColumns {
		var fresh []string
		for _, c := range t.cols {
			fresh = append(fresh, fmt.Sprintf("(instr(coalesce(NEW.%[1]s, ''), char(10)) + instr(coalesce(NEW.%[1]s, ''), char(13)) > 0 AND NOT EXISTS (SELECT 1 FROM %[2]s WHERE id = NEW.id AND %[1]s IS NEW.%[1]s))", c, t.table))
		}
		fmt.Fprintf(&b, "DROP TRIGGER IF EXISTS one_line_%[1]s_insert;\nCREATE TRIGGER one_line_%[1]s_insert BEFORE INSERT ON %[1]s WHEN %[2]s BEGIN SELECT RAISE(ABORT, '%[3]s'); END;\n",
			t.table, strings.Join(fresh, " OR "), ErrLineBreakText)
	}
	return b.String()
}

// keyRolesMigration numbers the adopted backup key, 345 and 349, and the key
// deposits a group member keeps, 346 to 348.
const keyRolesMigration = 345

// Migrate applies any pending forward-only migrations to db.
// It is idempotent: already-applied migrations are skipped.
//
// "Applied" is keyed on the version NUMBER — one schema_migrations row per
// version, skipped forever once the row exists. A migration may additionally
// declare alreadySatisfied to say "this database already has what my body would
// create"; the body is then skipped and the version recorded, which is how the
// contested 89/90/91 numbering survives contact with databases born under either
// numbering. See the NUMBERING HAZARD note above v90.
func Migrate(db *sql.DB) error {
	if reuseMigrations.Load() {
		if done, err := startFromImage(db); done || err != nil {
			return err
		}
	}
	return migrateSteps(db)
}

// migrateSteps runs the migrations themselves.
func migrateSteps(db *sql.DB) error {
	// Ensure the tracking table exists.
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version    INTEGER PRIMARY KEY,
		name       TEXT NOT NULL,
		applied_at INTEGER NOT NULL
	)`)
	if err != nil {
		return fmt.Errorf("migrate: create schema_migrations: %w", err)
	}
	if err := refuseNewerDatabase(db); err != nil {
		return err
	}
	for _, r := range misnumbered {
		if _, err := db.Exec(`DELETE FROM schema_migrations WHERE version = ? AND name = ?`, r.version, r.name); err != nil {
			return fmt.Errorf("migrate: forget v%d (%s): %w", r.version, r.name, err)
		}
	}

	var applied int
	if err := db.QueryRow(`SELECT count(*) FROM schema_migrations`).Scan(&applied); err != nil {
		return fmt.Errorf("migrate: count applied: %w", err)
	}
	fresh := applied == 0

	for _, m := range migrations {
		var count int
		row := db.QueryRow(`SELECT count(*) FROM schema_migrations WHERE version = ?`, m.version)
		if err := row.Scan(&count); err != nil {
			return fmt.Errorf("migrate: check v%d: %w", m.version, err)
		}
		if count > 0 {
			continue // already applied
		}

		tx, err := db.Begin()
		if err != nil {
			return fmt.Errorf("migrate: begin v%d: %w", m.version, err)
		}
		run := true
		if m.alreadySatisfied != nil {
			satisfied, perr := m.alreadySatisfied(tx)
			if perr != nil {
				tx.Rollback() //nolint:errcheck,gosec // best-effort rollback; original error takes priority
				return fmt.Errorf("migrate: probe v%d (%s): %w", m.version, m.name, perr)
			}
			run = !satisfied
			// On a database with a history this means it crosses the contested
			// 89/90/91 numbering, and the boot log is where that gets diagnosed.
			// A fresh one got the same columns from an earlier step of this run.
			if satisfied && !fresh {
				log.Printf(
					"migrate: v%d (%s) is already satisfied on this database: its effect shipped under a different migration number, so it is recorded as applied without running again",
					m.version, m.name,
				)
			}
		}
		var lines []string
		if run && m.report != nil {
			if lines, err = m.report(tx); err != nil {
				tx.Rollback() //nolint:errcheck,gosec // best-effort rollback; original error takes priority
				return fmt.Errorf("migrate: read v%d (%s): %w", m.version, m.name, err)
			}
		}
		if run {
			body := m.sql
			if fresh {
				body += m.newInstall
			}
			if _, err := tx.Exec(body); err != nil {
				tx.Rollback() //nolint:errcheck,gosec // best-effort rollback; original error takes priority
				return fmt.Errorf("migrate: apply v%d (%s): %w", m.version, m.name, err)
			}
		}
		_, err = tx.Exec(
			`INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?)`,
			m.version, m.name, time.Now().Unix(),
		)
		if err != nil {
			tx.Rollback() //nolint:errcheck,gosec // best-effort rollback; original error takes priority
			return fmt.Errorf("migrate: record v%d: %w", m.version, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("migrate: commit v%d: %w", m.version, err)
		}
		for _, line := range lines {
			log.Print(line)
		}
	}
	return nil
}

// NewerDatabaseError is a database a newer version of BombVault migrated. An
// older one would read and write it as if the newer tables and columns were
// not there: backups under the wrong key, settings that look lost.
type NewerDatabaseError struct {
	// Version and Name are the newest migration the database carries.
	Version int
	Name    string
	// Writer is the version of BombVault that last opened the database,
	// empty when it is from before that was recorded.
	Writer string
}

func (e *NewerDatabaseError) Error() string {
	if e.Writer == "" {
		return fmt.Sprintf("the database carries migration %d (%s), which this version does not know, so a newer version of BombVault wrote it. Start that version or a newer one with this data folder; nothing in the database was changed",
			e.Version, e.Name)
	}
	return fmt.Sprintf("the database was last opened by BombVault %s and carries migration %d (%s), which this version does not know. Start BombVault %s or newer with this data folder; nothing in the database was changed",
		e.Writer, e.Version, e.Name, e.Writer)
}

// refuseNewerDatabase returns a NewerDatabaseError for a database that carries
// a migration above the newest this build knows under a name it does not
// know. A known name under another number is a migration that was renumbered
// when its branch was merged, and stays allowed.
func refuseNewerDatabase(db *sql.DB) error {
	newest, known := 0, map[string]bool{}
	for _, m := range migrations {
		newest = max(newest, m.version)
		known[m.name] = true
	}
	rows, err := db.Query(`SELECT version, name FROM schema_migrations WHERE version > ? ORDER BY version DESC`, newest)
	if err != nil {
		return fmt.Errorf("migrate: check for a newer database: %w", err)
	}
	var e NewerDatabaseError
	for rows.Next() && e.Name == "" {
		var version int
		var name string
		if err := rows.Scan(&version, &name); err != nil {
			rows.Close() //nolint:errcheck,gosec // the scan error is the one to report
			return fmt.Errorf("migrate: check for a newer database: %w", err)
		}
		if !known[name] {
			e.Version, e.Name = version, name
		}
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("migrate: check for a newer database: %w", err)
	}
	if e.Name == "" {
		return nil
	}
	// A database that has no such table yet names no writer.
	_ = db.QueryRow(`SELECT version FROM schema_writer WHERE id = 1`).Scan(&e.Writer)
	return &e
}

// RecordWriter notes the version of BombVault that opened the database, so
// an older one that is started on it later can name it.
func (r *Repo) RecordWriter(version string) error {
	_, err := r.db.Exec(`INSERT INTO schema_writer (id, version, at) VALUES (1, ?, ?)
		ON CONFLICT (id) DO UPDATE SET version = excluded.version, at = excluded.at`, version, time.Now().Unix())
	if err != nil {
		return fmt.Errorf("RecordWriter: %w", err)
	}
	return nil
}

// DatabaseBornAt is when this database recorded its first migration. A snapshot
// older than that was written before this database existed.
func (r *Repo) DatabaseBornAt() (time.Time, error) {
	var at sql.NullInt64
	if err := r.db.QueryRow(`SELECT MIN(applied_at) FROM schema_migrations`).Scan(&at); err != nil {
		return time.Time{}, fmt.Errorf("DatabaseBornAt: %w", err)
	}
	return time.Unix(at.Int64, 0), nil
}

// androidMigrationBase numbers the tables of an Android phone's app backups.
// Every later migration counts on above them, because refuseNewerDatabase
// knows a newer database by its highest number.
const androidMigrationBase = 1100

// trafficKiBMigration moves the streaming and idle rates to KiB/s.
const trafficKiBMigration = androidMigrationBase + 10

// passwordKeysMigration is where the login password starts to open the backups.
const passwordKeysMigration = androidMigrationBase + 12

// checksDecidedMigration numbers the weekly check of a new installation and
// whether somebody decided about the checks of an existing one.
const checksDecidedMigration = passwordKeysMigration + 2

// androidChecksMigration remembers how the last check of each place ended.
const androidChecksMigration = passwordKeysMigration + 3

// startTestDumpMigration records which database dump a start test loaded.
const startTestDumpMigration = androidChecksMigration + 2

// sqliteFilesMigration keeps what the checks of the SQLite files in the backups
// found.
const sqliteFilesMigration = startTestDumpMigration + 1
