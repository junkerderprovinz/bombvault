package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
)

// ChecksSchedule is when a new installation checks its local backups. At noon
// a computer is on, the nightly backups are done, and the delete protection
// test runs on another day.
const ChecksSchedule = "weekly Wed 12:00"

// Settings mirrors the single-row settings table.
type Settings struct {
	EncryptionEnabled bool
	ContainersEnabled bool
	VMsEnabled        bool
	FlashEnabled      bool
	ConfigEnabled     bool
	FilesEnabled      bool
	ZFSEnabled        bool
	ContainersPath    string
	VMsPath           string
	FlashPath         string
	ConfigPath        string
	FilesPath         string
	ZFSPath           string
	// RestoreFolder pre-fills the restore-to-folder picker. Like the backup
	// paths it is relative to the host mount.
	RestoreFolder string
	// RestoreFolderChosen records that somebody picked RestoreFolder. Until then
	// it moves beside the backups when they leave ServerSectionRoot.
	RestoreFolderChosen bool
	// RestoreFolderPerSection gives every section a subfolder of RestoreFolder
	// named after it.
	RestoreFolderPerSection bool
	// RestoreFolderOverrides is a JSON object of section name to the folder
	// that section restores into instead. It is a string so Settings stays
	// comparable; read and write it through OwnRestoreFolders and
	// SetOwnRestoreFolders.
	RestoreFolderOverrides string
	// Off-site repo per domain. When set, a successful local backup is
	// replicated there with `restic copy`; the local repo stays primary.
	ContainersOffsite string
	VMsOffsite        string
	FlashOffsite      string
	ConfigOffsite     string
	FilesOffsite      string
	ZFSOffsite        string
	// Off-site replication schedule per domain, in the backup-schedule grammar.
	// Empty replicates after every local backup; otherwise replication follows
	// this cadence alone.
	ContainersOffsiteSchedule string
	VMsOffsiteSchedule        string
	FlashOffsiteSchedule      string
	ConfigOffsiteSchedule     string
	FilesOffsiteSchedule      string
	ZFSOffsiteSchedule        string
	ContainersSchedule        string
	VMsSchedule               string
	FlashSchedule             string
	ConfigSchedule            string
	FilesSchedule             string
	ZFSSchedule               string
	// Flash ZIP export: after a successful flash backup the snapshot is also
	// written as a plain .zip to FlashZipExportPath for syncing off the server.
	// FlashZipExportKeep is how many timestamped zips to keep; 0 keeps a single
	// flash-latest.zip.
	FlashZipExportEnabled bool
	FlashZipExportPath    string
	FlashZipExportKeep    int
	DefaultLanguage       string
	// AuthPasswordHash is the login password as an Argon2id hash
	// (secret.HashPassword). secret.VerifyPassword also accepts a bare HMAC hex
	// string, which the login handler rehashes on the next sign-in. Empty
	// disables authentication.
	AuthPasswordHash string
	// TOTPSecret is the authenticator-app secret, encrypted with the APP_KEY and
	// hex-encoded. The server needs the plain secret to compute the expected
	// code, so it is encrypted rather than hashed.
	TOTPSecret string
	// TOTPEnabled is true only after the operator has proved the app works by
	// entering one correct code. A stored secret with this still false is an
	// abandoned enrolment and is ignored by the login.
	TOTPEnabled bool
	// TOTPRecovery is a JSON array of hashed single-use recovery codes. A spent
	// code is removed from the array, so its length is how many remain.
	TOTPRecovery string
	// SessionEpoch is mixed into every session token's HMAC. Rotating it
	// (POST /api/logout-all) is the only way to revoke the otherwise stateless
	// tokens. Empty is a valid epoch.
	SessionEpoch string
	// Retention policy, applied with `restic forget --prune` after each
	// successful backup. All zero keeps every snapshot. A domain listed in
	// RetentionOverrides ages by its own policy instead.
	RetentionKeepLast    int
	RetentionKeepDaily   int
	RetentionKeepWeekly  int
	RetentionKeepMonthly int
	RetentionKeepYearly  int
	// RetentionOverrides is a JSON object of domain name to RetentionKeep for
	// the domains with a local keep-policy of their own. It is a string so
	// Settings stays comparable; read and write it through OwnRetention
	// and SetOwnRetention.
	RetentionOverrides string
	// Off-site keep-policy a domain's primary off-site target starts with when
	// its off-site field creates one, and the one it ages by while it has no
	// target row. A domain listed in OffsiteRetentionOverrides starts from its
	// own policy instead.
	OffsiteRetentionKeepLast    int
	OffsiteRetentionKeepDaily   int
	OffsiteRetentionKeepWeekly  int
	OffsiteRetentionKeepMonthly int
	OffsiteRetentionKeepYearly  int
	// OffsiteRetentionOverrides is RetentionOverrides for the off-site
	// policy. Read and write it through OwnOffsiteRetention and
	// SetOwnOffsiteRetention.
	OffsiteRetentionOverrides string
	// Bandwidth caps in KiB/s for off-site replication and remote backups,
	// passed to restic as --limit-upload and --limit-download. 0 is unlimited.
	OffsiteLimitUpload   int
	OffsiteLimitDownload int
	// BackupCores caps the CPU threads each restic process may use, passed to
	// it as GOMAXPROCS. 0 uses every core, restic's own default.
	BackupCores int
	// BackupMemoryMB is the soft memory limit in MiB of each restic process,
	// passed to it as GOMEMLIMIT. 0 sets none.
	BackupMemoryMB int
	// DisplayPrefs holds the look of the interface as a JSON object, so it
	// follows the user across browsers. Only the frontend reads inside it, which
	// saves a migration per new option. When empty, the first load seeds it
	// from the browser.
	DisplayPrefs string
	// Compression is restic's --compression mode per repository this row
	// configures, as a JSON object keyed by domain name for its own repository
	// and "offsite:<domain>" for its primary off-site destination. A missing key
	// is restic's default. Read and write it through CompressionFor and
	// SetCompression, which keep it canonical so two equal settings compare
	// equal.
	Compression string
	// RcloneConf is the rclone configuration (INI) for off-site repos, stored
	// AES-256-GCM-encrypted at rest. Empty means no rclone backends configured.
	RcloneConf string
	// NotifyConf is the notification config (webhook / Matrix / Healthchecks) as
	// an AES-256-GCM-encrypted JSON blob (base64). Empty means notifications off.
	NotifyConf string
	// CloudConf is the shared cloud sign-in (S3 keys, restic-REST auth) of a
	// database from before sign-ins were one list, an AES-256-GCM-encrypted
	// JSON blob (base64). The first start or write after that moves it into
	// CloudCredSets as the default and empties it.
	CloudConf string
	// RegistryAuths holds private container-registry credentials for the
	// post-backup update pull, an AES-256-GCM-encrypted JSON array (base64) of
	// {host, username, token} entries. Empty means anonymous pulls.
	RegistryAuths string
	// MetricsEnabled serves the Prometheus /metrics endpoint. When off,
	// /metrics returns 404.
	MetricsEnabled bool
	// MetricsToken is an optional bearer token for /metrics. When set, a scrape
	// must send `Authorization: Bearer <token>`; empty means open (LAN trust
	// model, like /api/health). The endpoint exposes only non-sensitive metrics.
	MetricsToken string
	// WidgetToken authorizes the session-free dashboard widget (GET /widget and
	// GET /api/widget/data, via ?token= or X-Widget-Token). Empty disables the
	// widget and both endpoints answer 403; unlike MetricsToken there is no open
	// mode.
	WidgetToken string
	// InstanceName is this instance's display name, the name the other
	// members of its pairing group show it under.
	InstanceName string
	// DrillsEnabled turns on scheduled restore-verification drills. On in a new
	// installation; an older one is asked once (see ChecksDecided).
	DrillsEnabled bool
	// OffsiteDrillsEnabled gates the scheduled off-site DR drill. When off, the
	// scheduled local integrity check still runs and the off-site check can be
	// started by hand. Off in a new installation.
	OffsiteDrillsEnabled bool
	// DrillsSchedule is the cadence for scheduled drills, in the backup-schedule
	// grammar. ChecksSchedule in a new installation.
	DrillsSchedule string
	// DrillsSubsetPct is the percentage of pack data each drill reads back and
	// re-verifies (`restic check --read-data-subset`). Clamped 1..100; defaults to 5.
	DrillsSubsetPct int
	// RecoveryKitAck records that the user has downloaded and stored the
	// encryption-key recovery kit. Until then the dashboard shows a reminder
	// while encryption is on.
	RecoveryKitAck bool
	// ChecksDecided records that somebody turned the automatic checks on, left
	// them off or changed their plan. Until then the overview asks while they
	// are off.
	ChecksDecided bool
	// Per-domain flag that the off-site repo is append-only. The far side (for
	// example rest-server --append-only) enforces it; with the flag set BombVault
	// skips its own off-site retention prune and refuses off-site deletes.
	ContainersOffsiteImmutable bool
	VMsOffsiteImmutable        bool
	FlashOffsiteImmutable      bool
	ConfigOffsiteImmutable     bool
	FilesOffsiteImmutable      bool
	ZFSOffsiteImmutable        bool
	// OffsiteGrowthBudgetGB is the size at which an append-only off-site repo,
	// which can only grow, triggers a notification. It warns and blocks nothing.
	// 0 turns the alarm off.
	OffsiteGrowthBudgetGB int
	// TamperTestSchedule is the cadence for the scheduled off-site tamper test,
	// in the backup-schedule grammar. Defaults to "weekly Sun 04:30".
	TamperTestSchedule string
	// DRDrillTarget is the container the real-restore DR drill restores. Empty
	// picks the most recently backed-up container.
	DRDrillTarget string
	// DRDrillTargetVM is the VM the real-restore DR drill restores. Empty picks
	// the most recently backed-up VM.
	DRDrillTargetVM string
	// PruneImageAfterUpdate removes the superseded image after a post-backup
	// container update. Off by default, because the old image makes a rollback
	// cheap. Removal is best-effort and not forced, so a shared base image stays.
	PruneImageAfterUpdate bool
	// ResticCacheMaxMB caps restic's cache under /config, which survives
	// restarts and would otherwise grow without bound. Above it, scheduled runs
	// evict the least recently used per-repo cache directories. 0 means no
	// limit. Defaults to 4096.
	ResticCacheMaxMB int
	// DigestEnabled turns on the scheduled digest: one summary message (run
	// counts per kind, backup bytes, off-site currency, top failures) through
	// the usual notification channels. Off by default.
	DigestEnabled bool
	// DigestSchedule is the digest cadence, in the backup-schedule grammar.
	// Defaults to "weekly Mon 08:00".
	DigestSchedule string
	// CatchUpMissed runs a scheduled backup that was missed while the app was
	// down shortly after the next start, like anacron. Default on.
	CatchUpMissed bool
	// WatchdogEnabled turns on the daily overdue-backup watchdog, which notifies
	// once per episode when a domain is overdue by the dashboard's RPO rule.
	// Default on.
	WatchdogEnabled bool
	// ExportEncryptEnabled encrypts the plain exports (tar.gz, xml, zip) to
	// ExportAgeRecipients with age. Off by default. The restic repository is
	// encrypted regardless.
	ExportEncryptEnabled bool
	// ExportAgeRecipients is the whitespace-separated list of age recipients
	// (age1... or age1pq1...), stored as is because they are public. With
	// ExportEncryptEnabled on and no valid recipient, every export fails instead
	// of writing plaintext.
	ExportAgeRecipients string
	// ReceiverEnabled shows the read-only receiver dashboard, for a box that
	// receives immutable off-site copies and monitors them. Off by default.
	ReceiverEnabled bool
	// FleetEnabled shows the read-only Fleet view, which polls peer BombVault
	// instances for their protection status. Off by default.
	FleetEnabled bool
	// PullEnabled allows fetching snapshots out of another instance's repository
	// into this one. Off by default: unlike the receiver and fleet views, it
	// writes to this box's own repository.
	PullEnabled bool
	// DBDumpsEnabled is the global switch for the automatic database dumps, the
	// one place to stop the feature for every container at once. Default on.
	DBDumpsEnabled bool
	// RestartHealthWait makes the ordered restart after a backup wait until each
	// dependency is healthy, or running plus a short grace when it has no
	// healthcheck, before starting what depends on it. Default on.
	RestartHealthWait bool
	// RestartHealthTimeoutSec caps that wait per container. When it runs out
	// the restart logs a warning and starts the dependents anyway, so a backup
	// cannot hang on it. Default 120.
	RestartHealthTimeoutSec int
	// ReconcileUnraidUpdateStatus has Unraid recheck its cached "update
	// available" status after the post-backup update step recreates a
	// container; otherwise the Docker tab keeps a stale banner. The recheck runs
	// Unraid's own script over the host SSH link and is best-effort.
	ReconcileUnraidUpdateStatus bool
	// UpdateContainersAfterBackup runs the post-backup image update for every
	// container that has no choice of its own. Off by default.
	UpdateContainersAfterBackup bool
	// ContainerSnapshots holds a container on ZFS down only for the snapshot
	// instant and reads its backup from the snapshot. On by default; a
	// container that cannot be read that way is stopped as before.
	ContainerSnapshots bool
	// StacksTogether has a round stop every running container of a compose
	// stack at once, back up those it reaches and start the stack again in
	// dependency order. Off by default, since a large stack is down longer.
	StacksTogether bool
	// IncludeNewContainers puts a container BombVault has no entry for into the
	// schedule. Off by default.
	IncludeNewContainers bool
	// CloudCredSets holds the saved S3 and restic-REST sign-ins as an
	// AES-256-GCM-encrypted JSON array (base64). A target picks one with its
	// CredsRef; an empty CredsRef uses the one marked default.
	CloudCredSets string
	// EverythingSchedule is the cadence of the "Backup Everything" pass, which
	// runs every domain in sequence alongside the domain schedules. Default
	// 'off'.
	EverythingSchedule string
	// EverythingPreHook and EverythingPostHook are shell commands run in
	// BombVault's own container before and after the "Backup Everything" pass.
	// A failing pre-hook is logged and the pass goes on; the post-hook runs once
	// whatever the outcome, so it can feed a dead man's switch.
	EverythingPreHook  string
	EverythingPostHook string
	// AnomalyEnabled switches anomaly detection over the backup history on. Off
	// stops evaluation, its notifications and its retention hold; the findings
	// already recorded stay readable.
	AnomalyEnabled bool
	// AnomalySensitivity is the preset every item follows unless it carries its
	// own: strict, balanced or permissive.
	AnomalySensitivity string
	// AnomalyNotifyMin is the severity from which a finding is pushed:
	// info, warning, critical or off.
	AnomalyNotifyMin string
	// AnomalyRetentionHold pauses deleting old backups of a series whose source
	// collapsed, shrank sharply or was rewritten, until the finding is
	// acknowledged or marked as expected.
	AnomalyRetentionHold bool
	// StartTestEnabled adds a start test of one container to every scheduled
	// restore check: restored into an isolated copy, started and checked.
	StartTestEnabled bool
	// NoOffsiteByChoice says every backup stays on the premises on purpose,
	// so the overview stops counting the missing off-site copy against a
	// section. It counts only while no section copies off-site.
	NoOffsiteByChoice bool
	// ExportCredentials takes the stored credentials and the backup key into a
	// settings export that the password of the sign-in locks. On by default.
	ExportCredentials bool
	// Copies is the plan of the automatic copies of the settings.
	Copies CopyPlan
}

// settingsQuerier is satisfied by both *sql.DB and *sql.Tx, so a read inside a
// write sees the row the write replaces.
type settingsQuerier interface {
	QueryRow(query string, args ...any) *sql.Row
}

// GetSettings returns the current app settings. To change a field, use
// MutateSettings rather than pairing this with UpdateSettings.
func (r *Repo) GetSettings() (Settings, error) {
	return getSettings(r.db)
}

func getSettings(q settingsQuerier) (Settings, error) {
	row := q.QueryRow(`
		SELECT encryption_enabled, containers_enabled, vms_enabled, flash_enabled, config_enabled, files_enabled, zfs_enabled,
		       containers_path, vms_path, flash_path, config_path, files_path, zfs_path, restore_folder,
		       containers_offsite, vms_offsite, flash_offsite, config_offsite, files_offsite, zfs_offsite,
		       containers_offsite_schedule, vms_offsite_schedule, flash_offsite_schedule, config_offsite_schedule, files_offsite_schedule, zfs_offsite_schedule,
		       containers_schedule, vms_schedule, flash_schedule, config_schedule, files_schedule, zfs_schedule,
		       default_language, auth_password_hash,
		       retention_keep_last, retention_keep_daily, retention_keep_weekly, retention_keep_monthly,
		       offsite_retention_keep_last, offsite_retention_keep_daily, offsite_retention_keep_weekly, offsite_retention_keep_monthly,
		       offsite_limit_upload, offsite_limit_download,
		       rclone_conf, notify_conf, cloud_conf, registry_auths,
		       metrics_enabled, metrics_token, widget_token,
		       drills_enabled, drills_schedule, drills_subset_pct, offsite_drills_enabled,
		       recovery_kit_ack, checks_decided,
		       containers_offsite_immutable, vms_offsite_immutable, flash_offsite_immutable, config_offsite_immutable, files_offsite_immutable, zfs_offsite_immutable,
		       offsite_growth_budget_gb, tamper_test_schedule, dr_drill_target, dr_drill_target_vm,
		       flash_zip_export_enabled, flash_zip_export_path, flash_zip_export_keep,
		       prune_image_after_update, session_epoch, restic_cache_max_mb,
		       digest_enabled, digest_schedule,
		       catch_up_missed, watchdog_enabled,
		       export_encrypt_enabled, export_age_recipients,
		       receiver_enabled,
		       restart_health_wait, restart_health_timeout_sec,
		       reconcile_unraid_update_status, update_containers_after_backup, container_snapshots,
		       cloud_cred_sets,
		       fleet_enabled, pull_enabled, db_dumps_enabled, instance_name,
		       everything_schedule, everything_pre_hook, everything_post_hook,
		       backup_cores, backup_memory_mb, display_prefs,
		       totp_secret, totp_enabled, totp_recovery,
		       anomaly_enabled, anomaly_sensitivity, anomaly_notify_min, anomaly_retention_hold,
		       retention_keep_yearly, offsite_retention_keep_yearly,
		       repo_compression, start_test_enabled, retention_overrides,
		       offsite_retention_overrides,
		       restore_folder_per_section, restore_folder_overrides,
		       no_offsite_by_choice, export_credentials,
		       copies_on, copies_every_days, copies_at, copies_keep, copies_folder,
		       stacks_together, include_new_containers, restore_folder_chosen
		FROM settings WHERE id = 1`)

	var s Settings
	var encEnabled, contEnabled, vmsEnabled, flashEnabled, configEnabled, filesEnabled, zfsEnabled, metricsEnabled, drillsEnabled, offsiteDrillsEnabled, recoveryKitAck int
	var contImmutable, vmsImmutable, flashImmutable, configImmutable, filesImmutable, zfsImmutable int
	var flashZipExportEnabled, pruneImageAfterUpdate, digestEnabled int
	var catchUpMissed, watchdogEnabled, exportEncryptEnabled, receiverEnabled int
	var restartHealthWait, reconcileUnraidUpdateStatus, updateContainersAfterBackup, containerSnapshots int
	var fleetEnabled, pullEnabled, dbDumpsEnabled, totpEnabled int
	var anomalyEnabled, anomalyRetentionHold, startTestEnabled, restorePerSection, noOffsiteByChoice, exportCredentials int
	err := row.Scan(
		&encEnabled, &contEnabled, &vmsEnabled, &flashEnabled, &configEnabled, &filesEnabled, &zfsEnabled,
		&s.ContainersPath, &s.VMsPath, &s.FlashPath, &s.ConfigPath, &s.FilesPath, &s.ZFSPath, &s.RestoreFolder,
		&s.ContainersOffsite, &s.VMsOffsite, &s.FlashOffsite, &s.ConfigOffsite, &s.FilesOffsite, &s.ZFSOffsite,
		&s.ContainersOffsiteSchedule, &s.VMsOffsiteSchedule, &s.FlashOffsiteSchedule, &s.ConfigOffsiteSchedule, &s.FilesOffsiteSchedule, &s.ZFSOffsiteSchedule,
		&s.ContainersSchedule, &s.VMsSchedule, &s.FlashSchedule, &s.ConfigSchedule, &s.FilesSchedule, &s.ZFSSchedule,
		&s.DefaultLanguage, &s.AuthPasswordHash,
		&s.RetentionKeepLast, &s.RetentionKeepDaily, &s.RetentionKeepWeekly, &s.RetentionKeepMonthly,
		&s.OffsiteRetentionKeepLast, &s.OffsiteRetentionKeepDaily, &s.OffsiteRetentionKeepWeekly, &s.OffsiteRetentionKeepMonthly,
		&s.OffsiteLimitUpload, &s.OffsiteLimitDownload,
		&s.RcloneConf, &s.NotifyConf, &s.CloudConf, &s.RegistryAuths,
		&metricsEnabled, &s.MetricsToken, &s.WidgetToken,
		&drillsEnabled, &s.DrillsSchedule, &s.DrillsSubsetPct, &offsiteDrillsEnabled,
		&recoveryKitAck, &s.ChecksDecided,
		&contImmutable, &vmsImmutable, &flashImmutable, &configImmutable, &filesImmutable, &zfsImmutable,
		&s.OffsiteGrowthBudgetGB, &s.TamperTestSchedule, &s.DRDrillTarget, &s.DRDrillTargetVM,
		&flashZipExportEnabled, &s.FlashZipExportPath, &s.FlashZipExportKeep,
		&pruneImageAfterUpdate, &s.SessionEpoch, &s.ResticCacheMaxMB,
		&digestEnabled, &s.DigestSchedule,
		&catchUpMissed, &watchdogEnabled,
		&exportEncryptEnabled, &s.ExportAgeRecipients,
		&receiverEnabled,
		&restartHealthWait, &s.RestartHealthTimeoutSec,
		&reconcileUnraidUpdateStatus, &updateContainersAfterBackup, &containerSnapshots,
		&s.CloudCredSets,
		&fleetEnabled, &pullEnabled, &dbDumpsEnabled, &s.InstanceName,
		&s.EverythingSchedule, &s.EverythingPreHook, &s.EverythingPostHook,
		&s.BackupCores, &s.BackupMemoryMB, &s.DisplayPrefs,
		&s.TOTPSecret, &totpEnabled, &s.TOTPRecovery,
		&anomalyEnabled, &s.AnomalySensitivity, &s.AnomalyNotifyMin, &anomalyRetentionHold,
		&s.RetentionKeepYearly, &s.OffsiteRetentionKeepYearly,
		&s.Compression,
		&startTestEnabled,
		&s.RetentionOverrides,
		&s.OffsiteRetentionOverrides,
		&restorePerSection, &s.RestoreFolderOverrides,
		&noOffsiteByChoice, &exportCredentials,
		&s.Copies.On, &s.Copies.EveryDays, &s.Copies.At, &s.Copies.Keep, &s.Copies.Folder,
		&s.StacksTogether, &s.IncludeNewContainers, &s.RestoreFolderChosen,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Settings{}, fmt.Errorf("settings row missing: run Migrate first")
	}
	if err != nil {
		return Settings{}, fmt.Errorf("GetSettings: %w", err)
	}
	s.EncryptionEnabled = encEnabled != 0
	s.ContainersEnabled = contEnabled != 0
	s.VMsEnabled = vmsEnabled != 0
	s.FlashEnabled = flashEnabled != 0
	s.ConfigEnabled = configEnabled != 0
	s.FilesEnabled = filesEnabled != 0
	s.ZFSEnabled = zfsEnabled != 0
	s.MetricsEnabled = metricsEnabled != 0
	s.DrillsEnabled = drillsEnabled != 0
	s.OffsiteDrillsEnabled = offsiteDrillsEnabled != 0
	s.RecoveryKitAck = recoveryKitAck != 0
	s.TOTPEnabled = totpEnabled != 0
	s.ContainersOffsiteImmutable = contImmutable != 0
	s.VMsOffsiteImmutable = vmsImmutable != 0
	s.FlashOffsiteImmutable = flashImmutable != 0
	s.ConfigOffsiteImmutable = configImmutable != 0
	s.FilesOffsiteImmutable = filesImmutable != 0
	s.ZFSOffsiteImmutable = zfsImmutable != 0
	s.FlashZipExportEnabled = flashZipExportEnabled != 0
	s.PruneImageAfterUpdate = pruneImageAfterUpdate != 0
	s.DigestEnabled = digestEnabled != 0
	s.CatchUpMissed = catchUpMissed != 0
	s.WatchdogEnabled = watchdogEnabled != 0
	s.ExportEncryptEnabled = exportEncryptEnabled != 0
	s.ReceiverEnabled = receiverEnabled != 0
	s.RestartHealthWait = restartHealthWait != 0
	s.ReconcileUnraidUpdateStatus = reconcileUnraidUpdateStatus != 0
	s.UpdateContainersAfterBackup = updateContainersAfterBackup != 0
	s.ContainerSnapshots = containerSnapshots != 0
	s.FleetEnabled = fleetEnabled != 0
	s.PullEnabled = pullEnabled != 0
	s.DBDumpsEnabled = dbDumpsEnabled != 0
	s.RestoreFolderPerSection = restorePerSection != 0
	s.AnomalyEnabled = anomalyEnabled != 0
	s.AnomalyRetentionHold = anomalyRetentionHold != 0
	s.StartTestEnabled = startTestEnabled != 0
	s.NoOffsiteByChoice = noOffsiteByChoice != 0
	s.ExportCredentials = exportCredentials != 0
	return s, nil
}

// UpdateSettings writes every column of the settings row from s. Use it only
// where s is the whole intended row: a read-modify-write through it reverts
// whatever another writer stored in between, which is what MutateSettings is
// for. settings_writers_test.go keeps production code off this method.
func (r *Repo) UpdateSettings(s Settings) error {
	r.settingsMu.Lock()
	defer r.settingsMu.Unlock()
	return r.inTx(func(tx *sql.Tx) error { return updateSettings(tx, s) })
}

// MutateSettings applies fn to the current settings row and writes the result
// back, all inside one serialized transaction, so fn sees the latest row and
// changes only what it sets. It returns the settings as stored. If fn changes
// nothing, no write is issued.
//
// fn must not touch the Repo or the database: the transaction holds the only
// pooled connection (Open sets MaxOpenConns(1)), so a nested call deadlocks.
func (r *Repo) MutateSettings(fn func(*Settings) error) (Settings, error) {
	if fn == nil {
		return Settings{}, fmt.Errorf("MutateSettings: nil mutation")
	}
	r.settingsMu.Lock()
	defer r.settingsMu.Unlock()

	tx, err := r.db.Begin()
	if err != nil {
		return Settings{}, fmt.Errorf("MutateSettings: begin: %w", err)
	}
	//nolint:errcheck // no-op once Commit succeeded; on every error path the
	// rollback error is not actionable and must not mask the original error.
	defer tx.Rollback()

	before, err := getSettings(tx)
	if err != nil {
		return Settings{}, err
	}
	after := before
	if err := fn(&after); err != nil {
		return Settings{}, err
	}
	if after != before {
		if err := updateSettings(tx, after); err != nil {
			return Settings{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Settings{}, fmt.Errorf("MutateSettings: commit: %w", err)
	}
	return after, nil
}

func updateSettings(tx *sql.Tx, s Settings) error {
	before, err := getSettings(tx)
	if err != nil {
		return fmt.Errorf("UpdateSettings: %w", err)
	}
	if err := keepLeftOwnFolders(tx, before, s); err != nil {
		return fmt.Errorf("UpdateSettings: %w", err)
	}
	_, err = tx.Exec(`
		UPDATE settings SET
		  encryption_enabled  = ?,
		  containers_enabled  = ?,
		  vms_enabled         = ?,
		  flash_enabled       = ?,
		  config_enabled      = ?,
		  files_enabled       = ?,
		  zfs_enabled         = ?,
		  containers_path     = ?,
		  vms_path            = ?,
		  flash_path          = ?,
		  config_path         = ?,
		  files_path          = ?,
		  zfs_path            = ?,
		  restore_folder      = ?,
		  containers_offsite  = ?,
		  vms_offsite         = ?,
		  flash_offsite       = ?,
		  config_offsite      = ?,
		  files_offsite       = ?,
		  zfs_offsite         = ?,
		  containers_offsite_schedule = ?,
		  vms_offsite_schedule        = ?,
		  flash_offsite_schedule      = ?,
		  config_offsite_schedule     = ?,
		  files_offsite_schedule      = ?,
		  zfs_offsite_schedule        = ?,
		  containers_schedule = ?,
		  vms_schedule        = ?,
		  flash_schedule      = ?,
		  config_schedule     = ?,
		  files_schedule      = ?,
		  zfs_schedule        = ?,
		  default_language    = ?,
		  auth_password_hash  = ?,
		  retention_keep_last    = ?,
		  retention_keep_daily   = ?,
		  retention_keep_weekly  = ?,
		  retention_keep_monthly = ?,
		  offsite_retention_keep_last    = ?,
		  offsite_retention_keep_daily   = ?,
		  offsite_retention_keep_weekly  = ?,
		  offsite_retention_keep_monthly = ?,
		  offsite_limit_upload   = ?,
		  offsite_limit_download = ?,
		  rclone_conf            = ?,
		  notify_conf            = ?,
		  cloud_conf             = ?,
		  registry_auths         = ?,
		  metrics_enabled        = ?,
		  metrics_token          = ?,
		  widget_token           = ?,
		  drills_enabled         = ?,
		  drills_schedule        = ?,
		  drills_subset_pct      = ?,
		  offsite_drills_enabled = ?,
		  recovery_kit_ack       = ?,
		  checks_decided         = ?,
		  containers_offsite_immutable = ?,
		  vms_offsite_immutable        = ?,
		  flash_offsite_immutable      = ?,
		  config_offsite_immutable     = ?,
		  files_offsite_immutable      = ?,
		  zfs_offsite_immutable        = ?,
		  offsite_growth_budget_gb     = ?,
		  tamper_test_schedule         = ?,
		  dr_drill_target              = ?,
		  dr_drill_target_vm           = ?,
		  flash_zip_export_enabled     = ?,
		  flash_zip_export_path        = ?,
		  flash_zip_export_keep        = ?,
		  prune_image_after_update     = ?,
		  session_epoch                = ?,
		  restic_cache_max_mb          = ?,
		  digest_enabled               = ?,
		  digest_schedule              = ?,
		  catch_up_missed              = ?,
		  watchdog_enabled             = ?,
		  export_encrypt_enabled       = ?,
		  export_age_recipients        = ?,
		  receiver_enabled             = ?,
		  restart_health_wait          = ?,
		  restart_health_timeout_sec   = ?,
		  reconcile_unraid_update_status = ?,
		  update_containers_after_backup = ?,
		  container_snapshots          = ?,
		  cloud_cred_sets              = ?,
		  fleet_enabled                = ?,
		  pull_enabled                 = ?,
		  db_dumps_enabled             = ?,
		  instance_name                = ?,
		  everything_schedule          = ?,
		  everything_pre_hook          = ?,
		  everything_post_hook         = ?,
		  backup_cores                 = ?,
		  backup_memory_mb             = ?,
		  display_prefs                = ?,
		  totp_secret                  = ?,
		  totp_enabled                 = ?,
		  totp_recovery                = ?,
		  anomaly_enabled              = ?,
		  anomaly_sensitivity          = ?,
		  anomaly_notify_min           = ?,
		  anomaly_retention_hold       = ?,
		  retention_keep_yearly        = ?,
		  offsite_retention_keep_yearly = ?,
		  repo_compression             = ?,
		  start_test_enabled           = ?,
		  retention_overrides          = ?,
		  offsite_retention_overrides  = ?,
		  restore_folder_per_section   = ?,
		  restore_folder_overrides     = ?,
		  no_offsite_by_choice         = ?,
		  export_credentials           = ?,
		  copies_on                    = ?,
		  copies_every_days            = ?,
		  copies_at                    = ?,
		  copies_keep                  = ?,
		  copies_folder                = ?,
		  stacks_together              = ?,
		  include_new_containers       = ?,
		  restore_folder_chosen        = ?
		WHERE id = 1`,
		boolInt(s.EncryptionEnabled),
		boolInt(s.ContainersEnabled),
		boolInt(s.VMsEnabled),
		boolInt(s.FlashEnabled),
		boolInt(s.ConfigEnabled),
		boolInt(s.FilesEnabled),
		boolInt(s.ZFSEnabled),
		s.ContainersPath, s.VMsPath, s.FlashPath, s.ConfigPath, s.FilesPath, s.ZFSPath, s.RestoreFolder,
		s.ContainersOffsite, s.VMsOffsite, s.FlashOffsite, s.ConfigOffsite, s.FilesOffsite, s.ZFSOffsite,
		s.ContainersOffsiteSchedule, s.VMsOffsiteSchedule, s.FlashOffsiteSchedule, s.ConfigOffsiteSchedule, s.FilesOffsiteSchedule, s.ZFSOffsiteSchedule,
		s.ContainersSchedule, s.VMsSchedule, s.FlashSchedule, s.ConfigSchedule, s.FilesSchedule, s.ZFSSchedule,
		s.DefaultLanguage, s.AuthPasswordHash,
		s.RetentionKeepLast, s.RetentionKeepDaily, s.RetentionKeepWeekly, s.RetentionKeepMonthly,
		s.OffsiteRetentionKeepLast, s.OffsiteRetentionKeepDaily, s.OffsiteRetentionKeepWeekly, s.OffsiteRetentionKeepMonthly,
		s.OffsiteLimitUpload, s.OffsiteLimitDownload,
		s.RcloneConf, s.NotifyConf, s.CloudConf, s.RegistryAuths,
		boolInt(s.MetricsEnabled), s.MetricsToken, s.WidgetToken,
		boolInt(s.DrillsEnabled), s.DrillsSchedule, s.DrillsSubsetPct, boolInt(s.OffsiteDrillsEnabled),
		boolInt(s.RecoveryKitAck), boolInt(s.ChecksDecided),
		boolInt(s.ContainersOffsiteImmutable), boolInt(s.VMsOffsiteImmutable), boolInt(s.FlashOffsiteImmutable), boolInt(s.ConfigOffsiteImmutable), boolInt(s.FilesOffsiteImmutable), boolInt(s.ZFSOffsiteImmutable),
		s.OffsiteGrowthBudgetGB, s.TamperTestSchedule, s.DRDrillTarget, s.DRDrillTargetVM,
		boolInt(s.FlashZipExportEnabled), s.FlashZipExportPath, s.FlashZipExportKeep,
		boolInt(s.PruneImageAfterUpdate), s.SessionEpoch, s.ResticCacheMaxMB,
		boolInt(s.DigestEnabled), s.DigestSchedule,
		boolInt(s.CatchUpMissed), boolInt(s.WatchdogEnabled),
		boolInt(s.ExportEncryptEnabled), s.ExportAgeRecipients,
		boolInt(s.ReceiverEnabled),
		boolInt(s.RestartHealthWait), s.RestartHealthTimeoutSec,
		boolInt(s.ReconcileUnraidUpdateStatus),
		boolInt(s.UpdateContainersAfterBackup),
		boolInt(s.ContainerSnapshots),
		s.CloudCredSets,
		boolInt(s.FleetEnabled),
		boolInt(s.PullEnabled),
		boolInt(s.DBDumpsEnabled),
		s.InstanceName,
		s.EverythingSchedule,
		s.EverythingPreHook,
		s.EverythingPostHook,
		s.BackupCores,
		s.BackupMemoryMB,
		s.DisplayPrefs,
		s.TOTPSecret,
		boolInt(s.TOTPEnabled),
		s.TOTPRecovery,
		boolInt(s.AnomalyEnabled),
		s.AnomalySensitivity,
		s.AnomalyNotifyMin,
		boolInt(s.AnomalyRetentionHold),
		s.RetentionKeepYearly,
		s.OffsiteRetentionKeepYearly,
		s.Compression,
		boolInt(s.StartTestEnabled),
		s.RetentionOverrides,
		s.OffsiteRetentionOverrides,
		boolInt(s.RestoreFolderPerSection),
		s.RestoreFolderOverrides,
		boolInt(s.NoOffsiteByChoice),
		boolInt(s.ExportCredentials),
		boolInt(s.Copies.On), s.Copies.EveryDays, s.Copies.At, s.Copies.Keep, s.Copies.Folder,
		boolInt(s.StacksTogether), boolInt(s.IncludeNewContainers), boolInt(s.RestoreFolderChosen),
	)
	if err != nil {
		return fmt.Errorf("UpdateSettings: %w", err)
	}
	return nil
}

// PlanChecks turns on the check a new installation starts with: 5% of the local
// backups once a week, without the off-site trial restore and the start test.
func (s *Settings) PlanChecks() {
	s.DrillsEnabled = true
	s.DrillsSchedule = ChecksSchedule
	s.DrillsSubsetPct = 5
	s.OffsiteDrillsEnabled = false
	s.StartTestEnabled = false
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// OwnRestoreFolders returns the sections that restore into a folder of their
// own. A value that does not decode reads as none, so a bad write falls back
// to the shared folder.
func (s Settings) OwnRestoreFolders() map[string]string {
	m := map[string]string{}
	if s.RestoreFolderOverrides != "" {
		if err := json.Unmarshal([]byte(s.RestoreFolderOverrides), &m); err != nil {
			return map[string]string{}
		}
	}
	return m
}

// SetOwnRestoreFolders stores m as the sections' own restore folders. An empty
// m puts every section back on the shared folder.
func (s *Settings) SetOwnRestoreFolders(m map[string]string) {
	if len(m) == 0 {
		s.RestoreFolderOverrides = ""
		return
	}
	b, _ := json.Marshal(m) // a map of strings always encodes
	s.RestoreFolderOverrides = string(b)
}

// RestoreFolderFor returns where a restore of section lands when it goes to
// the restore folder: the section's own folder, else its subfolder of
// RestoreFolder when RestoreFolderPerSection is on, else RestoreFolder. Like
// RestoreFolder it is relative to the host mount, and empty when none is set.
func (s Settings) RestoreFolderFor(section string) string {
	if own := s.OwnRestoreFolders()[section]; own != "" {
		return own
	}
	base := strings.TrimSpace(s.RestoreFolder)
	if base == "" || !s.RestoreFolderPerSection {
		return base
	}
	return path.Join(base, section)
}

// CompressionFor returns the stored mode for key, or "" when none is stored.
func (s Settings) CompressionFor(key string) string {
	return compressionMap(s.Compression)[key]
}

// SetCompression stores mode for key. An empty mode removes the key.
func (s *Settings) SetCompression(key, mode string) {
	m := compressionMap(s.Compression)
	if mode == "" {
		delete(m, key)
	} else {
		m[key] = mode
	}
	if len(m) == 0 {
		s.Compression = ""
		return
	}
	b, _ := json.Marshal(m) // a map of strings always encodes
	s.Compression = string(b)
}

// compressionMap decodes the stored object. A value that does not decode is
// treated as empty, so one bad write cannot stop every backup.
func compressionMap(raw string) map[string]string {
	m := map[string]string{}
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &m)
	}
	return m
}

// RetentionKeep is a keep-policy as restic's five counts. All zero keeps every
// snapshot.
type RetentionKeep struct {
	KeepLast    int `json:"keepLast"`
	KeepDaily   int `json:"keepDaily"`
	KeepWeekly  int `json:"keepWeekly"`
	KeepMonthly int `json:"keepMonthly"`
	KeepYearly  int `json:"keepYearly"`
}

// OwnRetention returns the domains with a local keep-policy of their own.
func (s Settings) OwnRetention() map[string]RetentionKeep {
	return keepMap(s.RetentionOverrides)
}

// SetOwnRetention stores m as the domains' own local keep-policies. An empty
// m clears the column, so every domain follows the shared policy again.
func (s *Settings) SetOwnRetention(m map[string]RetentionKeep) {
	s.RetentionOverrides = encodeKeepMap(m)
}

// OwnOffsiteRetention returns the domains whose built-in off-site repo ages by
// a keep-policy of their own.
func (s Settings) OwnOffsiteRetention() map[string]RetentionKeep {
	return keepMap(s.OffsiteRetentionOverrides)
}

// SetOwnOffsiteRetention stores m as the domains' own off-site keep-policies.
// An empty m puts every domain back on the shared off-site policy.
func (s *Settings) SetOwnOffsiteRetention(m map[string]RetentionKeep) {
	s.OffsiteRetentionOverrides = encodeKeepMap(m)
}

// keepMap decodes a stored set of keep-policies. A value that does not decode
// reads as none, so a bad write falls back to the shared policy instead of
// stopping retention.
func keepMap(raw string) map[string]RetentionKeep {
	m := map[string]RetentionKeep{}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			return map[string]RetentionKeep{}
		}
	}
	return m
}

func encodeKeepMap(m map[string]RetentionKeep) string {
	if len(m) == 0 {
		return ""
	}
	b, _ := json.Marshal(m) // a map of plain structs always encodes
	return string(b)
}
