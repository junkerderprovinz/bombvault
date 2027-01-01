import { withinBase } from "./base";
import { busySentence } from "./busySentence";
import { translate } from "./i18n";
import { currentNode, nodeRoutes, nodeTarget } from "./nodeScope";
import { askPassword, signIn, wantsPassword } from "./signInKit";
import { ZFS_CODE_KEY, zfsCodeSentence } from "./zfsCodes";

// ---------------------------------------------------------------------------
// API types — match the Go JSON shapes exactly
// ---------------------------------------------------------------------------

/** The `{ok,error}` envelope returned by every mutating endpoint. */
export interface OkEnvelope {
  ok: boolean;
  error?: string;
  /** Machine-readable refusal kind on coded failures (handlers.go
   *  codedFailEnvelope), e.g. "empty-selection" when the tree selector's
   *  PATCH is refused because it would empty the selection. Absent on
   *  success and on plain uncoded failures. */
  code?: string;
  /** The kind of failure behind `error` when the server recognises it, the key
   *  of the explanation the page shows in its place. */
  errorCode?: string;
}

/** A container row from GET /api/containers */
export interface Container {
  name: string;
  image: string;
  state: string;
  status: string;
  /** First non-empty IP from the container's network settings. Empty string when none. */
  ip: string;
  /** False for "orphan" rows: not installed on the host, but has backups. */
  installed: boolean;
  includeInSchedule: boolean;
  lastBackup: number | null;
  lastBackupStarted: number | null;
  preHook: string;
  postHook: string;
  /** Whether a command is stored, also where its text is left out because
   *  nobody has signed in. */
  preHookSet?: boolean;
  postHookSet?: boolean;
  /** Other container names to stop during this container's backup. */
  stopContainers: string[];
  /** restic --exclude patterns for this container's backup, one per line. */
  excludes: string[];
  /** Whether the post-backup update (#52) runs for this container: after a
   *  successful backup, pull the image and recreate the container if a newer
   *  image is available. updateAfterBackupOwn says whether that is the
   *  container's own choice rather than Settings' updateContainersAfterBackup. */
  updateAfterBackup?: boolean;
  updateAfterBackupOwn?: boolean;
  /** ShipLog on this server updates the container instead. */
  updatesByShipLog?: boolean;
  /** Whether a container on ZFS is held down only for a snapshot of its data
   *  and backed up from it. zfsSnapshotOwn says whether that is its own choice
   *  rather than Settings' containerSnapshots. */
  zfsSnapshot?: boolean;
  zfsSnapshotOwn?: boolean;
  /** How long a scheduled backup waits at most for the app to be idle, in
   *  hours; 0 when it does not wait. */
  idleWaitHours?: number;
  /** How the backup waits while the app is busy. */
  deferral?: DeferralPolicy;
  /** When the post-backup update check last completed (unix seconds, 0 = never)
   *  and its outcome ('' | 'up-to-date' | 'updated' | 'failed' | 'held'), so
   *  "checked, up to date" reads apart from "never reached". */
  lastUpdateCheck: number;
  lastUpdateResult: string;
  /** Compose project (com.docker.compose.project label) this container belongs to,
   *  "" if none. Drives the "restore whole stack" panel. */
  stack: string;
  /** True for BombVault's own container: it can't be backed up (it would stop
   *  itself), so the UI hides its backup action and excludes it from "select all". */
  self?: boolean;
  /** Optional per-item schedule override (#121): a cadence string that overrides
   *  the containers domain schedule for this container. "" means it follows the
   *  domain schedule. */
  scheduleCadence?: string;
  /** Where the backups go and where they are copied, as the card shows it. */
  placement: PlacementView;
  /** The not-installed entry a live container with no backups looks like it
   *  was renamed from, or "". */
  renameFrom?: string;
  /** Why it looks that way: "docker-id", "appdata-bind", "compose-service" or
   *  "template-lineage". */
  renameReason?: string;
  /** The names this entry had before, oldest link first. */
  aliases?: string[];
  /** The former names of this entry that a live container carries again, sorted. */
  aliasConflicts?: string[];
  /** The engine BombVault would dump, empty when this is not a database. */
  dbEngine: DbEngine;
  /** The guess for a container that only looks like a database (tier 2). */
  dbSuggestedEngine: DbEngine;
  /** How the container was recognised: "" (not a database), "curated" (a known
   *  image), "lookalike" (looks like one) or "label" (switched on by label). */
  dbTier: "" | "curated" | "lookalike" | "label";
  dbDumpOff: boolean;
  /** The entry's own choice to stay out of start tests. */
  startTestOff?: boolean;
  /** The containers a start test starts beside this one. */
  startWith?: string[];
  /** The engine a lookalike was confirmed as; "" means the dump is off. */
  dbDumpEngine: DbEngine;
  /** The bombvault.dbdump=false label, which wins over the toggle. */
  dbDumpLabelOff: boolean;
  /** The Settings switch for every container. Each container carries it, so
   *  a list of containers needs no settings. */
  dbDumpsGlobalOff: boolean;
  dbDataCoverage: DbDataCoverage;
  /** The container's pre-backup hook already runs a dump tool. */
  dbDumpHookOverlap: boolean;
  lastDbDump?: LastDBDump;
  /** The repositories hold dumps of this container and no files backup, so
   *  restoring it alone brings back an empty database. */
  dumpOnly: boolean;
  /** How the container differs from its last good backup. Absent when it
   *  was not recreated since. */
  changedSinceBackup?: ContainerChange[];
}

/** One way a container differs from its last good backup: added is in the
 *  backup only, removed there now only, updated an image pulled again under
 *  the same name. A variable carries its name, never its value. */
export interface ContainerChange {
  field: "image" | "port" | "env" | "volume";
  name?: string;
  change: "added" | "changed" | "removed" | "updated";
  backup?: string;
  now?: string;
}

/** The engines BombVault can dump; "" for a container that is not a database. */
export type DbEngine = "" | "postgres" | "mysql" | "mariadb" | "mongodb" | "redis" | "valkey";

/** What the files backup of a database container is worth: taken while it was
 *  stopped, copied while the server ran, not taken at all, or undetermined. */
export type DbDataCoverage = "" | "stopped" | "live" | "none" | "unknown";

/** One database dump from GET /api/containers/{name}/dbdumps */
export interface DBDumpView {
  id: string;
  time: string;
  engine: DbEngine;
  image: string;
  version: string;
  databases: string[];
  bytes: number;
  /** Left behind by a failed dump: it can be deleted and nothing else. */
  damaged: boolean;
  /** The volume snapshot taken in the same backup, matched against a
   *  snapshot's `original` before its `id` so off-site copies pair too. */
  pairedSnapshotId?: string;
}

/** The container's most recent dump attempt, as its card shows it. `error`
 *  carries the recorded run reason, which may be a success note. */
export interface LastDBDump {
  at: number;
  status: "success" | "failed" | "cancelled";
  bytes: number;
  error: string;
}

export interface ListContainersResponse {
  ok: boolean;
  containers: Container[];
}

/**
 * Response from the single-backup start endpoints (container/VM/flash). The
 * backup is now ASYNC: the server fires it in the background and answers
 * immediately, so the response only acknowledges acceptance — it carries NO
 * synchronous snapshot id. `started` is true once the job is running; on a
 * conflict it is `{ok:false, error:"a backup is already running"}`. The button
 * watches SSE progress + the recorded run for the real outcome.
 */
export interface BackupResponse extends OkEnvelope {
  started?: boolean;
}

/** A restic snapshot from GET /api/containers/{name}/snapshots */
export interface Snapshot {
  id: string;
  time: string;
  paths: string[];
  tags: string[];
  hostname: string;
  /** On an off-site source, the id this snapshot was copied from. A copy gets a
   *  new id, so anything that refers to a local snapshot matches this first. */
  original?: string;
}

export interface ListSnapshotsResponse {
  ok: boolean;
  snapshots: Snapshot[];
  error?: string;
}

/** A file/dir node inside a snapshot, from GET /api/containers/{name}/files */
export interface FileEntry {
  path: string;
  type: string;
  size: number;
}

export interface ListFilesResponse {
  ok: boolean;
  files: FileEntry[];
  /** The folder every pick has to lie in, from a folder set's listing. Empty
   *  or missing where any path may be picked. */
  root?: string;
  /** Present on {ok:false} (HTTP 200): the server's own scrubbed reason (a
   *  stale repo lock, an unmounted backup path, an expired foreign session,
   *  etc). Populated by every list-files endpoint, local and foreign alike —
   *  callers should show it instead of a generic message (#129). */
  error?: string;
  code?: string;
}

/** Settings from GET /api/settings (nested under "settings") */
export interface Settings {
  encryptionEnabled: boolean;
  containersEnabled: boolean;
  vmsEnabled: boolean;
  flashEnabled: boolean;
  configEnabled: boolean;
  filesEnabled: boolean;
  /** ZFS datasets: a dataset and the datasets below it are backed up together
   *  from one recursive snapshot, over the same SSH link the VM domain uses. */
  zfsEnabled: boolean;
  /** Receiver dashboard (read-only monitoring of an append-only off-site repo
   *  that another BombVault pushes to). Gates the Receiver tab like the other
   *  domain enables. Default false. */
  receiverEnabled: boolean;
  /** Fleet view (read-only monitoring of peer BombVault instances' protection
   *  status). Gates the Fleet tab like the other domain enables. Default false. */
  fleetEnabled: boolean;
  /** Fetching another instance's backups into this box's own repository (#227). */
  pullEnabled: boolean;
  /** Dumping recognised database containers before their backup, for every
   *  container at once. A container can still be switched off on its card. */
  dbDumpsEnabled: boolean;
  /** Every backup stays on the premises on purpose. It counts only while no
   *  section copies off-site. */
  noOffsiteByChoice: boolean;
  /** Anomaly detection over the backup history, the preset every item follows
   *  unless it carries its own, the severity from which a finding is pushed,
   *  and whether a finding that means data was lost pauses the deletion of old
   *  backups of that item. */
  anomalyEnabled: boolean;
  anomalySensitivity: string;
  anomalyNotifyMin: string;
  anomalyRetentionHold: boolean;
  containersPath: string;
  vmsPath: string;
  flashPath: string;
  configPath: string;
  filesPath: string;
  zfsPath: string;
  restoreFolder: string;
  /** Gives every section a subfolder of restoreFolder named after it. Left out
   *  of a save, the stored switch stays. */
  restoreFolderPerSection?: boolean;
  /** The sections that restore into a folder of their own. An empty folder
   *  puts its section back on the shared one. */
  restoreFolderOverrides?: Partial<Record<OffsiteDomain, string>>;
  /** Where a restore of each section into the restore folder lands, worked
   *  out by the server from the three fields above. A save ignores it. */
  restoreFolders?: Partial<Record<OffsiteDomain, string>>;
  // Flash zip export (#28): after each flash backup, also write the snapshot out
  // as a plain .zip to this folder for off-server sync. Keep=0 → a single
  // flash-latest.zip that's overwritten; Keep=N → keep the newest N timestamped
  // flash-<date>.zip files.
  flashZipExportEnabled: boolean;
  flashZipExportPath: string;
  flashZipExportKeep: number;
  /** Whether a settings export carries the stored credentials. They only go in
   *  while a password locks the file. */
  exportCredentials: boolean;
  /** The plan of the automatic copies of the settings. A blank folder is the
   *  one in the config directory. */
  copiesOn: boolean;
  copiesEveryDays: number;
  copiesAt: string;
  copiesKeep: number;
  copiesFolder: string;
  /** Age keys of the operator's own that container, VM and flash exports and
   *  the recovery kit are sealed for, one public key per line. The interface
   *  only offers to remove them. With no valid key, every export fails rather
   *  than writing plaintext. */
  exportEncryptEnabled: boolean;
  exportAgeRecipients: string;
  containersOffsite: string;
  vmsOffsite: string;
  flashOffsite: string;
  configOffsite: string;
  filesOffsite: string;
  zfsOffsite: string;
  containersOffsiteSchedule: string;
  vmsOffsiteSchedule: string;
  flashOffsiteSchedule: string;
  configOffsiteSchedule: string;
  filesOffsiteSchedule: string;
  zfsOffsiteSchedule: string;
  containersSchedule: string;
  vmsSchedule: string;
  flashSchedule: string;
  configSchedule: string;
  filesSchedule: string;
  zfsSchedule: string;
  /** "Backup Everything" pass: a 6th, independent cadence that runs
   *  every domain in sequence (containers, VMs, flash, folders, self-backup),
   *  then fires everythingPostHook exactly once — a dead-man's-switch ping
   *  point. 'off' by default; does NOT gate or replace the five domain
   *  schedules above, so a user with both on will double-back-up (the
   *  Settings UI carries a static warning about this). */
  everythingSchedule: string;
  /** Shell commands (sh -c) run on BombVault's OWN server (not inside a
   *  container — there is no single target for a whole-pass hook) around the
   *  "Backup Everything" sequence. Pre is best-effort and never blocks the
   *  pass; post always fires exactly once after every domain was attempted,
   *  success or failure. */
  /*  The GET never echoes a hook: the useful ones carry a secret in their URL
   *  (a healthchecks.io ping is a UUID), and with no login password set the
   *  API is open to the LAN by design. They arrive blank with the ...Set flags
   *  reporting presence, a blank field on save keeps the stored command, and
   *  the write-only ...Clear flags are the one way to remove one. */
  everythingPreHook: string;
  everythingPostHook: string;
  everythingPreHookSet: boolean;
  everythingPostHookSet: boolean;
  everythingPreHookClear?: boolean;
  everythingPostHookClear?: boolean;
  defaultLanguage: string;
  retentionKeepLast: number;
  retentionKeepDaily: number;
  retentionKeepWeekly: number;
  retentionKeepMonthly: number;
  retentionKeepYearly: number;
  /** The domains with a local keep-policy of their own instead of the shared
   *  one above, keyed by domain name. A domain missing here uses the shared
   *  one. */
  ownRetention: Partial<Record<OffsiteDomain, RetentionKeep>>;
  /** restic's --compression per repository: a domain name for its own
   *  repository, "offsite:<domain>" for its primary off-site destination. The
   *  server sends every key. */
  compression: Record<string, Compression>;
  offsiteRetentionKeepLast: number;
  offsiteRetentionKeepDaily: number;
  offsiteRetentionKeepWeekly: number;
  offsiteRetentionKeepMonthly: number;
  offsiteRetentionKeepYearly: number;
  /** The domains whose built-in off-site repository keeps by a policy of its
   *  own instead of the off-site one above. Additional off-site targets keep
   *  their own rules either way. */
  ownOffsiteRetention: Partial<Record<OffsiteDomain, RetentionKeep>>;
  offsiteLimitUpload: number;
  /** CPU threads each restic child may use, as GOMAXPROCS. 0 = every core,
   *  restic's own default ([558], issue #189). */
  backupCores: number;
  /** Soft memory limit in MiB of each restic child, as GOMEMLIMIT. 0 = none. */
  backupMemoryMB: number;
  offsiteLimitDownload: number;
  metricsEnabled: boolean;
  /** Write-only secret: GET always returns "" (blank-on-save keeps the stored
   *  token); metricsTokenSet reports whether one is stored. */
  metricsToken: string;
  metricsTokenSet: boolean;
  /** Embeddable dashboard-widget token (GET /widget). Same write-only contract
   *  as metricsToken: GET always returns "" and a blank save keeps the stored
   *  one; widgetTokenSet reports presence. Managed via generateWidgetToken /
   *  disableWidgetToken (the Settings card), not via this field. */
  widgetToken: string;
  widgetTokenSet: boolean;
  drillsEnabled: boolean;
  /** The off-site trial restore that runs with the weekly check. When off, it
   *  runs by hand and the check of the local backups still runs. */
  offsiteDrillsEnabled: boolean;
  /** Adds a container start test to every scheduled restore check. */
  startTestEnabled: boolean;
  drillsSchedule: string;
  drillsSubsetPct: number;
  /** Somebody has turned the weekly check on or chosen to leave it off. */
  checksDecided: boolean;
  /** True once the user has downloaded + safely stored the encryption recovery
   *  kit, which dismisses the dashboard nag. */
  recoveryKitAck: boolean;
  // Ransomware protection (v4): per-domain "off-site repo is append-only
  // (immutable)" flags — BombVault then skips its own off-site prune and refuses
  // off-site deletes; the far side (rest-server --append-only) enforces it.
  containersOffsiteImmutable: boolean;
  vmsOffsiteImmutable: boolean;
  flashOffsiteImmutable: boolean;
  configOffsiteImmutable: boolean;
  filesOffsiteImmutable: boolean;
  zfsOffsiteImmutable: boolean;
  /** Off-site growth budget in GB (0 = alarm off). */
  offsiteGrowthBudgetGB: number;
  /** Cadence for the scheduled off-site tamper test (default "weekly Sun 04:30"). */
  tamperTestSchedule: string;
  /** DR-drill target container ("" = auto: the most recently backed-up container). */
  drDrillTarget: string;
  /** DR-drill target VM ("" = auto: the most recently backed-up VM). */
  drDrillTargetVm: string;
  /** The name the other members of this instance's pairing group show it
   *  under. Not a secret. */
  instanceName: string;
  /** #56: after a post-backup container update, remove the superseded old image.
   *  Opt-in (default off) — keeping the old image makes a snapshot rollback cheap. */
  pruneImageAfterUpdate: boolean;
  /** Size cap (MB) for restic's persistent cache under /config; least-recently-
   *  used per-repo caches are evicted after scheduled runs. 0 = no limit
   *  (default 4096). */
  resticCacheMaxMB: number;
  /** Weekly digest notification: one summary message per cadence fire through
   *  the existing notify channels. Off by default. */
  digestEnabled: boolean;
  /** Digest cadence (shared schedule grammar; default "weekly Mon 08:00"). */
  digestSchedule: string;
  /** Anacron-style catch-up: a scheduled backup the server slept through (it
   *  was off across the fire) runs ~2 minutes after the next start. Default on. */
  catchUpMissed: boolean;
  /** Daily overdue-backup watchdog: one push notification per overdue episode
   *  through the configured notify channels. Default on. */
  watchdogEnabled: boolean;
  /** Private container-registry credentials for the post-backup update pull
   *  (#106). The submitted list REPLACES the stored one (a removed entry is
   *  deleted); per entry the token follows the metricsToken contract: GET
   *  returns it blank with tokenSet reporting presence, and a blank token on
   *  save keeps the stored one for that host. */
  registryAuths: RegistryAuthEntry[];
  /** Health-gated ordered restart (#119): after a backup that stopped other
   *  containers ("Stop other containers during backup"), restart them in compose
   *  depends_on order and wait for each to report healthy/running before the ones
   *  that depend on it start (this also holds through the post-backup update).
   *  Default true. */
  restartHealthWait: boolean;
  /** Per-container cap (seconds) for that health wait before dependents start
   *  anyway. Clamped server-side to 5..3600 (default 120). */
  restartHealthTimeoutSec: number;
  /** #116: after a post-backup container update, ask Unraid to refresh its OWN
   *  cached "update available" status over the host SSH link so the Docker tab's
   *  stale update banner clears. Best-effort and non-fatal. Default true. */
  reconcileUnraidUpdateStatus: boolean;
  /** The post-backup update for every container without a choice of its own.
   *  Off by default. */
  updateContainersAfterBackup: boolean;
  /** Reads every container on ZFS without a choice of its own from a snapshot,
   *  so it is down only while the snapshot is taken. On by default. */
  containerSnapshots: boolean;
  /** Stops the running containers of a compose stack together, backs them up
   *  one after another and starts them in dependency order. Off by default. */
  stacksTogether: boolean;
  /** Puts every container without an entry on the schedule. Off by default. */
  includeNewContainers: boolean;
}

/** One private container-registry credential (#106), e.g. ghcr.io. */
export interface RegistryAuthEntry {
  host: string;
  username: string;
  /** Write-only secret: GET always returns "" (blank-on-save keeps the stored
   *  token); tokenSet reports whether one is stored. */
  token: string;
  tokenSet: boolean;
  /** The registry product the entry was added as, an id of REGISTRY_KINDS,
   *  or "" for one added by its address alone. */
  kind: string;
}

export type ScheduleZone = { name: string; offsetSeconds: number };

export interface GetSettingsResponse {
  ok: boolean;
  settings: Settings;
  /** The resolved host mount root (e.g. "/host/user"), sourced from cfg.HostMountRoot. */
  hostMountRoot: string;
  /** What the host calls the folder mounted there (e.g. "/mnt"). */
  hostSourceRoot?: string;
  /** The detected/overridden platform BombVault is running on ("unraid" |
   *  "generic" | "truenas"), sourced from internal/platform's Platform.Kind().
   *  Read-only host-environment info, not a setting the UI can change — used
   *  e.g. to gate a new folder set's "Host system config" preset (offered only
   *  off Unraid, which already has the dedicated flash domain for this). */
  platform: string;
  /** True when the PLATFORM override chose the platform instead of detection. */
  platformSet?: boolean;
  /** True in the Flatpak of the desktop app, whose sandbox reaches folders but
   *  no disks and sets up nothing that runs as root. */
  sandboxed?: boolean;
  /** The clock the server reads every schedule on, and its offset from UTC. */
  scheduleZone?: ScheduleZone;
  /** Names this state of the settings for putSettings. */
  revision?: string;
  /** Present only on the graceful failure envelope ({ok:false} at HTTP 200). */
  error?: string;
}

/**
 * Preview/apply summary from POST /api/settings/import — what an apply would (or
 * did) change. Descriptive only: `offsiteTargets` is the count of off-site
 * destination rows the file carries, `credentials` reports which secret kinds are
 * present (never the values), and `settingsGroups` names the setting areas the
 * file populates (machine ids: "domains","schedules","retention","offsite",
 * "drills","digest","monitoring","language","exportEncryption","anomalies",
 * "streaming","idle","homeAssistant","network").
 */
export interface ImportSettingsSummary {
  schemaVersion: number;
  exportedAt: string;
  appVersion: string;
  offsiteTargets: number;
  /** How many named repositories (#204) the file carries. Applying it replaces
   *  the ones this instance has - EXCEPT a repository still in use here and
   *  absent from the file, which is kept, and a location that would move an
   *  in-use repository, which is declined. The server logs both. */
  namedRepos: number;
  /** null when the file lacks the block and the destinations stay as they are. */
  destinations: number | null;
  /** null when the file lacks the block and the table stays as it is. */
  placementDefaults: number | null;
  copyRules: number | null;
  /** Targets the file adds, with what each would receive at its first run. */
  newTargets: NewTargetPreview[];
  /** The file's links to targets and repositories that are gone, which the
   *  import leaves out. A default whose repository is gone goes back to its
   *  section's own folder. */
  leftOut?: { domain: PlacementDomain; kind: "copy" | "home"; id: string }[];
  credentials: {
    present: boolean;
    cloud: boolean;
    rclone: boolean;
    notify: boolean;
    mqtt: boolean;
  };
  /** Set when a locked file brings a backup key: the same one this server uses, or one that replaces it. */
  backupKey?: "same" | "replace";
  settingsGroups: string[];
}

/**
 * Response from POST /api/settings/import. `preview` is true for the validate-only
 * pass (apply=false), `applied` is true after a write (apply=true); `summary` is
 * present on both. On rejection the server answers {ok:false, error} at HTTP 200.
 */
export interface ImportSettingsResponse extends OkEnvelope {
  preview?: boolean;
  applied?: boolean;
  summary?: ImportSettingsSummary;
}

/** A run record from GET /api/runs — camelCase matches store.Run JSON tags */
export interface Run {
  id: string;
  targetId: string;
  kind: string;
  status: string;
  startedAt: number;
  finishedAt: number | null;
  snapshotId: string;
  bytes: number;
  /** What restic read during the run, null when the run measured nothing. */
  sourceBytes?: number | null;
  error: string;
  /** The kind of a failed run's error, when the server knows it. */
  errorCode?: string;
  acknowledged: boolean; // true once dismissed from the dashboard error panel (#126)
  /** The parent run of the "back up everything" pass this run belongs to, ""
   *  outside one. */
  groupId?: string;
  target: string; // human target name (container/VM/file-set name, or "Unraid flash")
  // "container" | "vm" | "flash" | "config" | "files" | "zfs" | "everything" | "".
  // "everything" is the Backup Everything pass's PARENT run (see
  // store.EverythingTargetID). main's own follow-up commit updated the Go-side
  // runView.Domain value comment for it and missed this, its TS counterpart.
  domain: string;
  /** What asked for the run: "" for the web interface and the scheduler,
   *  "mcp" for an assistant, "api" for an API token, "mqtt" for a Home
   *  Assistant button, "fortress" for another app of the fortress. */
  startedVia?: "" | "mcp" | "api" | "mqtt" | "fortress";
  startedViaKey?: string;
  /** The operator's name for the MCP key or API token behind the run, "" once
   *  it is purged from the list. */
  startedViaLabel?: string;
  startedViaRevoked?: boolean;
  /** What a run on a whole domain worked on, such as the container a DR
   *  drill restored. */
  subject?: string;
  /** What held a slow backup back, when one thing clearly did. */
  bottleneck?: Bottleneck;
  /** How long a container backup read from a ZFS snapshot held the container
   *  down, in milliseconds; null for a backup that read the live data. */
  snapshotWindowMs?: number | null;
  /** Why a container with data on ZFS was stopped for its whole backup: a
   *  reason code, a colon and what it is about. */
  snapshotFallback?: string;
  /** When the backup of a deferred run is tried again, null for any other run. */
  retryAt?: number | null;
  /** How many snapshots an off-site replication copied, null when it is not
   *  known or for any other run. */
  copied?: number | null;
  /** The entry's newest backup, while its off-site copy waits for the person
   *  to take backups found from before this database as this server's own. */
  copyWaits?: boolean;
}

/** The one resource a slow backup waited on. share is how busy it was, or
 *  for an upload the share of its limit it used. */
export interface Bottleneck {
  kind: "disk" | "cpu" | "cpulimit" | "upload";
  name?: string;
  role?: "source" | "target" | "both";
  share: number;
}

export interface ListRunsResponse {
  ok: boolean;
  runs: Run[];
}

/** Per-domain RPO (protection) status from GET /api/status. */
export interface DomainStatus {
  domain: string; // "containers" | "vms" | "flash"
  enabled: boolean;
  schedule: string; // the domain's OWN cadence; "off"/"" when it has none
  // coveredBy is the "Backup Everything" cadence when that pass is the only
  // thing backing this domain up, "" whenever the domain has a schedule of its
  // own. A domain can be protected without a cadence of its own, and reading
  // `schedule` alone reported exactly that case as unprotected (#177).
  coveredBy: string;
  lastSuccess: number; // unix seconds; 0 = never
  /** The entry that decides an overdue status, when that is not the section's
   *  newest backup. */
  staleEntry?: string;
  periodSeconds: number; // expected RPO window; 0 = no expectation
  status: string; // "off" | "never" | "overdue" | "warn" | "ok"
  lastVerified: number; // unix seconds of the last restore-verification drill; 0 = never
  lastVerifiedOK: boolean; // whether that last drill passed
  verifiedDetail: string; // scrubbed reason of the last LOCAL subset drill; "" on success
  verifiedCode?: string; // the kind of failure behind verifiedDetail when the server knows it
  drillDetail: string; // scrubbed reason of the last OFF-SITE DR drill; "" on success
  /** The newest start test of any container, on the containers row only. */
  lastStartTest?: StartTest;
  // Ransomware-protection scorecard facts (v4). Protection is the red/amber/green
  // aggregate; "" for a disabled domain (the dashboard card renders nothing for it).
  offsiteConfigured: boolean; // an off-site repo is configured for this domain
  offPremisesCovered: boolean; // every item lives somewhere that is a site of its own
  offsiteImmutable: boolean; // the off-site repo is flagged append-only (immutable)
  lastTamperAt: number; // unix seconds of the last off-site tamper test; 0 = never
  lastTamperOK: boolean; // whether that test proved append-only protection
  lastReplicationAt: number; // unix seconds of the last off-site replication; 0 = never
  lastReplicationOK: boolean; // whether that replication succeeded
  lastDrDrillAt: number; // unix seconds of the last off-site DR drill; 0 = never
  lastDrDrillOK: boolean; // whether that DR drill passed
  lastDrDrillItem?: string; // what that DR drill restored, "" where the domain has no items
  lastDrDrillSnapshot?: string; // the short id of the snapshot it restored
  // Latest OFF-SITE SUBSET drill (integrity check against the off-site repo) —
  // the only off-site drill VMs can run. Drives the "off-site verified" badge (#63).
  lastOffsiteSubsetAt: number; // unix seconds; 0 = never
  lastOffsiteSubsetOK: boolean; // whether that check passed
  // Whether the scheduled off-site DR drill is active (DrillsEnabled &&
  // OffsiteDrillsEnabled && offsiteConfigured). When false but offsiteConfigured,
  // the dashboard shows a neutral "manual only" pill instead of a red failure.
  offsiteDrillScheduled: boolean;
  protection: string; // "" (disabled) | "red" | "amber" | "green"
  // Per-check states derived server-side from the SAME inputs as `protection`, so
  // the dashboard card renders each row as a pure function of the backend and can
  // never contradict the chip. encryptionOn/pruneStrategySet are the two config
  // facts the card also renders (no separate /api/settings round-trip needed).
  tamperState: string; // "" | "never" | "failed" | "stale" | "ok"
  /** The scheduled check of delete protection is switched off. */
  tamperOff?: boolean;
  /** Every copy without delete protection goes to a storage location where
   *  that was accepted. */
  deleteRiskAccepted?: boolean;
  /** There is no copy off the premises because the user keeps every backup
   *  here, and no section copies off-site. */
  noOffsiteByChoice?: boolean;
  replicationState: string; // "" | "never" | "overdue" | "ok" | "paused"
  drillState: string; // "" | "never" | "failed" | "overdue" | "ok"
  encryptionOn: boolean; // repo encryption is enabled
  pruneStrategySet: boolean; // a prune rule applies, off-site or to the own folder
  /** How the ZFS replicas stand: "" with none, "failed" when the last run of
   *  one failed, "stale" when one is not current, "ok" otherwise. */
  replicaState?: string;
  /** ZFS: every enabled item replicates, so the replicas are the whole copy
   *  away from here. */
  replicasEveryItem?: boolean;
  /** The section runs on its entries' own schedules, with no cadence of its
   *  own or from the full backup. */
  entrySchedules?: boolean;
}

/** A recorded restore-verification "drill" from POST/GET /api/verify. */
export interface RestoreDrill {
  domain: string;
  source: string;
  at: number; // unix seconds the drill ran
  ok: boolean; // true when the checked data was intact
  detail: string; // short scrubbed reason on failure; empty on success
  // Drill flavour: "subset" (restic check --read-data-subset) or "dr" (a real
  // off-site sandbox restore). Distinguishes an off-site DR check from a local
  // subset integrity check (which can also run against the off-site repo).
  kind: string;
  /** What a DR drill restored: the item, "" where the domain has none, and
   *  the short id of its snapshot. */
  item?: string;
  snapshotId?: string;
}

/** The "Backup Everything" pass used to ride along here as its own
 *  `everythingSchedule`, for the dashboard's "next backup" cell to rank against
 *  the five domain cadences (#186). That cell reads GET /api/schedule/next now,
 *  where the pass is one entry among the rest (#187), so the field is gone from
 *  both this payload and the Fleet scorecard. Each DomainStatus still reports
 *  whether the pass is what covers it, via `coveredBy`. */
export interface StatusResponse {
  ok: boolean;
  domains?: DomainStatus[];
  /** The key the backups are under: this install's own, one adopted from
   *  another install, or "locked" for an adopted key that APP_KEY stopped
   *  opening. While it is locked every backup is refused with the code
   *  "backup-key-locked" until the key is adopted again. */
  backupKey?: "own" | "adopted" | "locked";
  error?: string;
}

/** Per-domain backup outcome counts for a single calendar day. */
export interface DayStat {
  ok: number;
  failed: number;
}

/** One calendar day's backup outcomes split by domain, from GET /api/history. */
export interface HistoryDay {
  date: string; // local YYYY-MM-DD
  containers: DayStat;
  vms: DayStat;
  flash: DayStat;
  config: DayStat;
  files: DayStat;
  zfs: DayStat;
}

export interface HistoryResponse {
  ok: boolean;
  days?: HistoryDay[];
  error?: string;
}

/** A spike check from POST /api/spike */
export interface SpikeCheck {
  Name: string;
  OK: boolean;
  Detail: string;
  BestEffort: boolean;
}

export interface SpikeResponse {
  ok: boolean;
  allOk: boolean;
  checks: SpikeCheck[];
}

/** A single subdirectory entry from GET /api/browse */
export interface BrowseDirEntry {
  name: string;
  /** Relative path from HostMountRoot, e.g. "appdata/plex" */
  path: string;
}

/** Response from GET /api/browse?path=<subpath> */
export interface BrowseResponse {
  ok: boolean;
  /** The server's HostMountRoot (absolute path inside the container). */
  root?: string;
  /** The subpath that was listed (mirrors the ?path= query parameter). */
  path?: string;
  dirs?: BrowseDirEntry[];
  error?: string;
  /** Error KIND, not a message (handlers.go classifyReadDirError): "ok" on
   *  success; "restricted" (fs.ErrPermission), "missing" (ErrNotExist) or
   *  "error" (opaque bucket — an os.Root escape rejection deliberately lands
   *  here so an escape attempt never announces itself on the wire). */
  status?: "ok" | "restricted" | "missing" | "error";
  /** True when the listing hit the server-side cap (maxBrowseEntries = 500):
   *  the first lexical page was returned, the rest exist but are not shown. */
  truncated?: boolean;
}

/** Response from GET /api/auth */
export interface AuthStatusResponse {
  ok: boolean;
  /** Whether anybody can sign in. Without a password or a sign-in service the instance is open. */
  enabled: boolean;
  /** Whether this request comes from somebody signed in. */
  authed: boolean;
  /** The page came through the relay, where nobody signs in or out. */
  relayed?: boolean;
  /** The session is a paired phone's, through the relay or not, which some
   *  routes refuse. */
  paired?: boolean;
  /** Nobody signed in: the switch that asks for a sign-in is off, which keeps keys and stored passwords closed. */
  signInOff?: boolean;
  /** The server cannot start before somebody opens its settings, and answers nothing else. */
  waitsForKey?: boolean;
}

// ---------------------------------------------------------------------------
// fetchJSON — base wrapper
// ---------------------------------------------------------------------------

export class ApiError extends Error {
  constructor(
    public readonly status: number,
    message: string,
    /** The code the server refused the call with, when it named one. */
    public readonly code?: string,
    /** What the server said, where the message is a general sentence in its place. */
    public readonly detail?: string
  ) {
    super(message);
    this.name = "ApiError";
  }
}

let throughRelay = false;
let pairedSession = false;
let switchedOff = false;

/** Whether this page was opened through the relay, as GET /api/auth said. */
export function openedThroughRelay(): boolean {
  return throughRelay;
}

/** Whether this page runs on a paired phone's session, as GET /api/auth said. */
export function openedAsPairedPhone(): boolean {
  return pairedSession;
}

/** Whether this page is open to anyone because the sign-in is turned off, as GET /api/auth said. */
export function openedWithoutSignIn(): boolean {
  return switchedOff;
}

/** The sentence of a failure this client can explain: a code it knows, a
 *  session that ended, a relay that cannot carry the call, a proxy or gateway
 *  in the way, an answer that did not come in time. Status 0 is a call that
 *  never reached the server. */
function knownSentence(status: number, code: string | undefined, busy?: Busy): string | undefined {
  switch (code) {
    case undefined:
      break;
    case "own-login-needed":
      return translate(throughRelay ? "auth.relayLoginNeeded" : "auth.ownLoginNeeded");
    case "sign-in-off":
      return translate("auth.signInOff");
    case "session-ended":
      return translate("apiError.sessionEnded");
    // An instance of the group on an older BombVault still has the switch.
    case "phone-pairing-off":
      return translate("apiError.phonePairingOff");
    case "no-place":
      return translate("apiError.noPlace");
    case "no-location":
      return translate("apiError.noLocation");
    case "domain-busy":
      return (busy && busySentence(translate, busy)) ?? translate("apiError.domainBusy");
    case "offsite-busy":
      return translate("apiError.offsiteBusy");
    case "replica-busy":
      return translate("apiError.replicaBusy");
    case "check-busy":
      return translate("apiError.checkBusy");
    case "batch-busy":
      return translate("containers.batchAlreadyRunning");
    case "relay-refused":
      return translate(status === 413 ? "apiError.relayTooLarge" : "apiError.relayRefused");
    case "opened-refused":
      return translate("apiError.openedRefused");
    case "node-away":
      return translate("nodes.away");
    case "node-not-adopted":
      return translate("nodes.notAdopted");
    default:
      return undefined;
  }
  switch (status) {
    case 0:
      return translate("apiError.offline");
    case 401:
      return translate("apiError.signedOut");
    case 404:
      return translate("apiError.notFound");
    case 408:
    case 504:
      return translate("apiError.timeout");
    case 502:
      return translate("apiError.gateway");
    case 503:
      return translate("apiError.unavailable");
    default:
      return undefined;
  }
}

/** failureOf is what a person reads for a call that failed, always in their
 *  language. A failure this client cannot explain gets a general sentence,
 *  and what the server said stays apart as its detail. */
export function failureOf(status: number, code?: string, said?: string, busy?: Busy): { message: string; detail?: string } {
  const asksAgain = said === "signInAgain" && code === undefined;
  const known = asksAgain ? translate("signin.errors.confirmOff") : knownSentence(status, code, busy);
  if (known) return { message: known };
  // Below 400 the call went through and failed on the server all the same.
  const general = status >= 400 && status < 500 ? "apiError.refused" : "apiError.serverFailed";
  return { message: translate(general), detail: said || undefined };
}

/** explainedError is the sentence of a failure this client can explain, for
 *  a caller that otherwise shows a fixed text. */
export function explainedError(err: unknown): string | undefined {
  return err instanceof ApiError && knownSentence(err.status, err.code) !== undefined ? err.message : undefined;
}

/** answerLost reports a call whose answer never came back: the connection
 *  dropped, or a proxy or the relay in front of BombVault gave up waiting. A
 *  check, trial restore, unlock or prune keeps running on the server then. */
export function answerLost(err: unknown): boolean {
  return err instanceof ApiError && (err.status === 0 || err.status === 408 || err.status === 502 || err.status === 504);
}

/** The section a busy refusal is about, and what holds it. */
type Busy = { domain?: string; busyWith?: string };

type Refusal = ({ code?: string; error?: string } & Busy) | null;

async function readRefusal(res: Response): Promise<Refusal> {
  return (await res.json().catch(() => null)) as Refusal;
}

function apiError(res: Response, body: Refusal): ApiError {
  const { message, detail } = failureOf(res.status, body?.code, body?.error, body ?? undefined);
  return new ApiError(res.status, message, body?.code, detail);
}

// A call that never reached the server fails as one that did, with a sentence
// of its own. One the caller stopped stays the AbortError it expects.
// A change that wants a fresh sign-in is answered with signInAgain. The page asks for the password once and sends
// the change again.
async function send(path: string, options?: RequestInit): Promise<Response> {
  const res = await sendOnce(path, options);
  if (res.status !== 403) return res;
  const body: unknown = await res
    .clone()
    .json()
    .catch(() => null);
  if (!wantsPassword(res.status, body) || !(await askPassword())) return res;
  return sendOnce(path, options);
}

async function sendOnce(path: string, options?: RequestInit): Promise<Response> {
  const node = currentNode();
  try {
    const target = node === null ? path : (nodeTarget(await nodeRoutes(), node, options?.method ?? "GET", path) ?? path);
    // The caller's headers go after the default, so passing one of its own
    // cannot drop the Content-Type the server refuses a body without.
    return await fetch(withinBase(target), {
      ...options,
      headers: {
        "Content-Type": "application/json",
        ...(options?.headers ?? {}),
      },
    });
  } catch (err) {
    if (err instanceof Error && err.name === "AbortError") throw err;
    throw new ApiError(0, failureOf(0).message, undefined, err instanceof Error ? err.message : undefined);
  }
}

async function fetchJSON<T>(
  path: string,
  options?: RequestInit
): Promise<T> {
  const res = await send(path, options);
  if (!res.ok) {
    throw apiError(res, await readRefusal(res));
  }
  return res.json() as Promise<T>;
}

/** What a route that makes or hands out key material, or deletes backups for
 *  good, answers a 403 with where a password is set: the session is the one a
 *  paired phone got for the group's words. After it, signing in at this
 *  instance (login) and sending the same request again goes through. */
export type SecretsRefusal = "own-login-needed";

/** fetchJSON for the routes that can answer with a SecretsRefusal: that 403
 *  comes back as the answer, with its code, and every other failure throws. */
async function fetchKeyJSON<T>(path: string, options?: RequestInit): Promise<T> {
  const res = await send(path, options);
  if (res.status === 403) {
    const body = await readRefusal(res);
    if (body?.code === "own-login-needed") {
      return body as T;
    }
    throw apiError(res, body);
  }
  if (!res.ok) {
    throw apiError(res, await readRefusal(res));
  }
  return res.json() as Promise<T>;
}

// ---------------------------------------------------------------------------
// API functions
// ---------------------------------------------------------------------------

export function getHealth(): Promise<{ ok: boolean; version?: string; os?: string }> {
  return fetchJSON("/api/health");
}

/** A library the server links, as the ParleyPort kit describes one. */
export type LinkedLibrary = {
  name: string;
  version: string;
  build: string;
  repoUrl: string;
  fork?: string;
  license: string;
  licenseUrl: string;
  hint: Record<string, string>;
};

/** The versions the Info page lists. A bundled tool is null when its version
 *  could not be read. */
export type ComponentVersions = {
  bombvault: string;
  restic: string | null;
  rclone: string | null;
  libraries?: LinkedLibrary[];
  /** The PommelPorter release of the installer the desktop app comes in. */
  installer?: string;
  /** The WinFsp release the Windows installer carries. */
  winfsp?: string;
};

/** GET /api/versions */
export function getVersions(): Promise<OkEnvelope & { versions: ComponentVersions }> {
  return fetchJSON("/api/versions");
}

export type UpdateCheck = {
  current: string;
  latest: string;
  updateAvailable: boolean;
  releaseUrl: string;
};

/** Why an update check could not run, the `code` of its refusal. A dev build
 *  has no version to compare and asks nobody. */
export type UpdateCheckRefusal = "dev-build" | "offline" | "rate-limited" | "bad-response";

/**
 * POST /api/update-check asks GitHub for the newest BombVault release. The
 * server makes that call for this request and at no other time, so the page
 * sends it only when the person presses the button.
 */
export function checkForUpdate(): Promise<
  Omit<OkEnvelope, "code"> & { code?: UpdateCheckRefusal; update?: UpdateCheck }
> {
  return fetchJSON("/api/update-check", { method: "POST" });
}

/**
 * Poll the lightest endpoint (GET /api/health) until BombVault is reachable
 * again after it restarts itself to apply a config restore (Recovery tab). It
 * resolves `true` once health answers 200 — by default only AFTER it has first
 * been seen unreachable, so a poll that starts before the old process dies
 * doesn't return prematurely — and `false` once `timeoutMs` elapses. Pure and
 * testable: all timing knobs are parameters, and it uses raw `fetch` (not
 * getHealth) so a failing request is caught rather than thrown.
 */
export async function waitForAppBack(opts?: {
  timeoutMs?: number;
  intervalMs?: number;
  requireDownFirst?: boolean;
}): Promise<boolean> {
  const timeoutMs = opts?.timeoutMs ?? 180000;
  const intervalMs = opts?.intervalMs ?? 2000;
  const requireDownFirst = opts?.requireDownFirst ?? true;
  const deadline = Date.now() + timeoutMs;
  // When requireDownFirst is false, treat the app as already "seen down" so the
  // first successful probe resolves immediately.
  let sawDown = !requireDownFirst;
  while (Date.now() < deadline) {
    try {
      const res = await fetch(withinBase("/api/health"), { cache: "no-store" });
      if (res.ok) {
        if (sawDown) return true;
        // Reachable but we never saw it go down yet — still the pre-restart
        // process; keep polling until it drops, then comes back.
      } else {
        sawDown = true; // a non-2xx (e.g. 502 from the proxy) means it's cycling
      }
    } catch {
      sawDown = true; // network error → the container is down/restarting
    }
    await new Promise((r) => setTimeout(r, intervalMs));
  }
  return false;
}

export function listContainers(): Promise<ListContainersResponse> {
  return fetchJSON("/api/containers");
}

/** GET /api/containers/{name}: the row listContainers has for one container.
 *  While Docker does not answer, a container with an entry is still served
 *  from what BombVault keeps of it, with `hostAnswered` false and an empty
 *  state. One nobody knows rejects with an ApiError of status 404. */
export function getContainer(name: string): Promise<OkEnvelope & { container?: Container; hostAnswered?: boolean }> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}`);
}

/**
 * Start a single container backup. ASYNC: returns as soon as the server has
 * fired the job ({ok:true, started:true}); the backup runs detached on the
 * server (surviving this connection dying), so the caller must WATCH SSE
 * progress + the recorded run for the outcome instead of awaiting completion.
 */
export function backupNow(name: string): Promise<BackupResponse> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}/backup`, {
    method: "POST",
  });
}

/**
 * Start a SERVER-SIDE batch backup of the given containers. The work runs on the
 * server independently of this request, so closing the browser (even stopping
 * the container the UI runs in) won't interrupt it; watch progress over SSE
 * ("batch:containers" + per-container keys). Throws ApiError(409) if a batch is
 * already running.
 */
export function backupAll(names: string[]): Promise<OkEnvelope & { started?: number }> {
  return fetchJSON("/api/containers/backup-all", {
    method: "POST",
    body: JSON.stringify({ names }),
  });
}

const NAMED_SOURCE = /^(offsite|folder)$|^(offsite|repo):/;

/**
 * Query suffix selecting the repo a source names (local needs no param).
 * Accepts the forms the backend parses (normalizeSource in
 * internal/api/handlers.go): bare "offsite" = the domain's primary target,
 * "offsite:<id>" = one specific target, and an entry's earlier place,
 * "folder" or "repo:<id>". Anything else is the local repo.
 *
 * The `offsite:` form used to be dropped here, which silently downgraded a
 * per-target restore to the LOCAL repo — so the picker could not be wired up at
 * all (issue #138).
 */
export function srcParam(source?: string, sep: "?" | "&" = "?"): string {
  if (!source || !NAMED_SOURCE.test(source)) return "";
  return `${sep}source=${encodeURIComponent(source)}`;
}

export function listSnapshots(name: string, source?: string): Promise<ListSnapshotsResponse> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}/snapshots${srcParam(source)}`);
}

/** The snapshot id that recreates a container from its stored definition and
 *  restores none of its data. "latest" refuses a container whose data this
 *  place does not hold, so a recreate has to ask for it by name. */
export const DEFINITION_ONLY = "definition";

/**
 * Start an in-place container restore. ASYNC (like backupNow): validation runs
 * synchronously (a bad request still answers ok:false right away), then the
 * server returns {ok:true, started:true} and the restore runs detached — it
 * survives this connection dying, so a multi-hour restore can't be killed by
 * the browser/proxy dropping the request. Watch the "container:<name>" SSE
 * progress key + the recorded run (kind "restore") for the outcome.
 * withoutRuntime recreates the container without its GPU request and runtime,
 * the retry after this host refused them. With target "beside" the original is
 * left alone: the snapshot goes into new folders next to its appdata and a
 * second, stopped container is created on them, as the check's plan describes.
 */
export function restore(
  name: string,
  snapshotId: string,
  confirm: boolean,
  source?: string,
  leaveStopped?: boolean,
  withoutRuntime?: boolean,
  opts?: RestoreOptions
): Promise<OkEnvelope & { started?: boolean }> {
  return fetchKeyJSON(`/api/containers/${encodeURIComponent(name)}/restore${srcParam(source)}`, {
    method: "POST",
    body: JSON.stringify({ snapshotId, confirm, leaveStopped, withoutRuntime, ...opts }),
  });
}

/**
 * POST /api/restore/cancel {key} — cancel an in-flight restore by its progress
 * key ("container:<name>" / "vm:<name>" / "stack:<project>"). Cancelling an
 * unknown or already-finished key is a no-op success ({ok:true,cancelled:false}).
 * A user-cancelled restore records the run as "cancelled" (distinct from
 * "failed") and fires no failure alert.
 */
export function cancelRestore(key: string): Promise<{ ok: boolean; cancelled: boolean }> {
  return fetchJSON("/api/restore/cancel", {
    method: "POST",
    body: JSON.stringify({ key }),
  });
}

/** Where a container, VM or folder set restore puts what it restores, when
 *  that is not the original's place: "beside" creates a copy next to the
 *  original and changes nothing that is there. */
export type RestoreTarget = "beside";

/** The choices the restore of a container, a VM or a folder set takes beyond
 *  its snapshot. */
export interface RestoreOptions {
  target?: RestoreTarget;
  /** Back up the current state before a restore replaces it, so the replace
   *  can be undone. The backup is an ordinary one whose snapshot carries the
   *  tag BEFORE_RESTORE_TAG. When it fails the restore does not start, and the
   *  recorded restore run says why. Ignored by a restore that replaces
   *  nothing. */
  backupFirst?: boolean;
}

/** The tag of a backup that a restore took of the state it was about to
 *  replace. The short id of the restored snapshot follows after a colon. */
export const BEFORE_RESTORE_TAG = "bv:before-restore";

/** The restore a check describes, with what that restore's own endpoint takes. */
export interface RestoreCheckRequest {
  kind:
    | "container"
    | "containerFiles"
    | "containerTo"
    | "vm"
    | "fileSet"
    | "fileSetFiles"
    | "zfs"
    | "foreign"
    | "flash"
    | "config"
    | "dbImport"
    | "stack";
  /** The container, the VM, the file set id, the ZFS item id, the compose
   *  project of a stack or the foreign item. */
  name?: string;
  snapshotId?: string;
  source?: string;
  paths?: string[];
  targetPath?: string;
  /** Where a stack's project folder comes from, when not from source. */
  stackDirSource?: string;
  zfs?: ZFSRestoreRequest;
  session?: string;
  domain?: string;
  overwrite?: boolean;
  zvolPool?: string;
  wholeTree?: boolean;
  /** The network a foreign container goes onto when this host lacks its own. */
  network?: string;
  /** Kinds "container", "vm" and "fileSet" only. */
  target?: RestoreTarget;
  /** Kinds "container", "vm" and "fileSet": see RestoreOptions. */
  backupFirst?: boolean;
  /** Kind "foreign": a container's or VM's files restored into targetPath
   *  instead of the item recreated. */
  toFolder?: boolean;
}

export type CheckLineId = "repository" | "key" | "snapshot" | "space" | "network" | "program";

/** One line of the pre-flight checklist. need and free are bytes. */
export interface CheckLine {
  id: CheckLineId;
  status: "ok" | "fail" | "skip";
  reason?: string;
  detail?: string;
  need?: number;
  free?: number;
}

export type PlanChange = "added" | "changed" | "removed" | "extra";

export interface DefinitionChange {
  field: "image" | "port" | "env" | "volume" | "memory" | "vcpus" | "disk" | "network";
  name?: string;
  change: PlanChange;
  backup?: string;
  now?: string;
}

/** What a restore would do compared with what is there now. */
export interface RestorePlan {
  inPlace: boolean;
  added: number;
  changed: number;
  unchanged: number;
  extra: number;
  files: { path: string; change: PlanChange }[];
  listCapped: boolean;
  partial: boolean;
  error?: string;
  missing: boolean;
  definition: DefinitionChange[];
  shared: { path: string; containers: string[] }[];
  /** Set for a restore with target "beside". */
  beside?: BesidePlan;
  /** Set when the check asked for a backup first and the restore replaces
   *  the original. */
  backupFirst?: BackupFirstPlan;
  /** The VM disks on ZFS volumes, which the restore writes whole. */
  zvols?: PlanZvol[];
  /** A stack member that comes back without its data, since only database dumps
   *  of it exist. */
  dumpOnly?: boolean;
  /** Folders the backup holds that the restore does not write. */
  leftOut?: string[];
  /** Networks the server lacks that the restore creates as the backup
   *  recorded them. */
  networks?: string[];
  /** Where the folder of a program such as Firefox moves before the restore
   *  writes a new one. */
  setAside?: string;
}

/** A zvol a VM restore writes whole. change is "changed" for one it
 *  replaces, "added" for one it creates and "" when the host could not be
 *  read. safety starts the name of the snapshot taken before a replaced zvol
 *  is written. */
export interface PlanZvol {
  dataset: string;
  size: number;
  change: "" | "added" | "changed";
  safety?: string;
  free: number;
  noPool?: boolean;
}

/** What becomes of the backup before a restore: "ok" when it will be taken,
 *  "skip" with reason "gone" when the entry is not on the host or "empty"
 *  when it has no data a backup could take, "fail" with the server's words
 *  in detail when it cannot be taken, which also makes the check not ready.
 *  seconds and bytes are what the entry's last backup took and added, 0 when
 *  there is none. */
export interface BackupFirstPlan {
  status: "ok" | "skip" | "fail";
  reason?: "gone" | "empty";
  detail?: string;
  seconds: number;
  bytes: number;
}

/** Where a restore next to the original puts its copy. Paths are host paths. */
export interface BesidePlan {
  /** The container the restore creates, or else its first new folder. */
  name: string;
  folders: { original: string; copy: string }[];
  /** Set when the restore also creates a stopped container. */
  container?: BesideContainer;
}

/** How the container a restore creates differs from the original, apart from
 *  its name and folders. */
export interface BesideContainer {
  /** copy is "" when Docker picks the host port once the copy starts. */
  ports: { container: string; original: string; copy: string }[];
  /** Writable volumes the copy mounts together with the original, because the
   *  backup holds nothing of them. */
  shared: string[];
  /** The address the original keeps. The copy gets none. */
  fixedIp?: string;
  /** The original's restart policy. The copy has none, so Docker never starts
   *  it by itself. */
  restart?: string;
  hostNetwork?: boolean;
}

/** The check of one container of a stack restore. */
export interface StackMemberCheck {
  name: string;
  ready: boolean;
  checks: CheckLine[];
  plan?: RestorePlan | null;
}

export interface RestoreCheckResponse extends OkEnvelope {
  ready?: boolean;
  checks?: CheckLine[] | null;
  plan?: RestorePlan | null;
  /** A stack answers per member instead of with checks of its own. */
  members?: StackMemberCheck[] | null;
}

/**
 * POST /api/restore/check: the pre-flight checks of a restore and its plan.
 * Read-only on the server, so it may run while a backup does.
 */
export function checkRestore(req: RestoreCheckRequest, signal?: AbortSignal): Promise<RestoreCheckResponse> {
  return fetchJSON("/api/restore/check", {
    method: "POST",
    body: JSON.stringify(req),
    signal,
  });
}

/**
 * POST /api/backup/cancel {key} — stop a backup that is running, by its progress
 * key ("files:<name>" / "container:<name>" / "vm:<name>" / "flash" / "config").
 * A key that is not running answers {ok:true,cancelled:false} and changes
 * nothing, so a stale button cannot produce an error. The reason says whether
 * nothing was running or the backup already wrote its restore point and is
 * only starting its containers again.
 *
 * Safe in a way the restore counterpart is not: restic writes its snapshot last,
 * so an aborted backup leaves unreferenced data and no snapshot, collected by
 * the next prune, and nothing on the host is touched. The run is recorded as
 * "cancelled" rather than "failed" and fires no failure alert.
 */
export function cancelBackup(
  key: string
): Promise<{ ok: boolean; cancelled: boolean; reason?: "committed" | "not_running" }> {
  return fetchJSON("/api/backup/cancel", {
    method: "POST",
    body: JSON.stringify({ key }),
  });
}

/**
 * POST /api/stacks/{project}/restore — restore every backed-up container in a
 * compose stack from its latest backup, left stopped; when startAfter is true they
 * are then started in dependency order.
 *
 * ASYNC (see restore): validation + member enumeration run synchronously (a bad
 * request — including an empty stack — still answers ok:false right away), then
 * the server returns {ok:true, started:true} and the per-member loops run
 * detached. The ack carries NO member results; each member's restore records a
 * kind "restore" run, so outcomes live in the run history.
 *
 * stackDirSource takes the project folder from another source, "local" when
 * the chosen one lacks it.
 */
export function restoreStack(
  project: string,
  startAfter: boolean,
  confirm: boolean,
  source?: string,
  stackDirSource?: string
): Promise<OkEnvelope & { started?: boolean }> {
  return fetchJSON(`/api/stacks/${encodeURIComponent(project)}/restore${srcParam(source)}`, {
    method: "POST",
    body: JSON.stringify(stackDirSource ? { startAfter, confirm, stackDirSource } : { startAfter, confirm }),
  });
}

/** GET /api/containers/{name}/files?snapshot=<id> — list files in a snapshot. */
export function listSnapshotFiles(
  name: string,
  snapshot: string,
  source?: string
): Promise<ListFilesResponse> {
  return fetchJSON(
    `/api/containers/${encodeURIComponent(name)}/files?snapshot=${encodeURIComponent(snapshot)}${srcParam(source, "&")}`
  );
}

/** One backup that holds a found file. `at` is the index of the place in
 *  FileSearchResponse.places it was read at, `row` the key of its timeline row. */
export interface FoundVersion {
  at: number;
  row: string;
  time: string;
  place: string;
  snapshot: string;
  size: number;
  modified: string;
}

/** A file or folder of one entry and every backup holding it, newest first.
 *  `dataset` names the ZFS dataset whose backup holds the path. */
export interface FoundFile {
  domain: TimelineDomain;
  key: string;
  dataset?: string;
  path: string;
  type: string;
  versions: FoundVersion[];
}

/** A repository the search read, or why it did not. An empty label stands
 *  for the folder of the section in `domain`. */
export interface SearchedPlace {
  label: string;
  directOf?: string;
  domain: TimelineDomain;
  remote: boolean;
  state: "searched" | "covered" | "notAsked" | "failed";
  backups: number;
  error?: string;
}

export interface FileSearchResponse extends OkEnvelope {
  files?: FoundFile[];
  places?: SearchedPlace[];
  /** More files matched than the answer lists. */
  more?: boolean;
}

/** GET /api/search/files: the files and folders whose name matches `name` in
 *  every backup of the entries the Restore page lists. Remote places are read
 *  only with `offsite`. Aborting the signal stops the search on the server. */
export function searchFiles(name: string, offsite: boolean, signal: AbortSignal): Promise<FileSearchResponse> {
  return fetchJSON(`/api/search/files?q=${encodeURIComponent(name)}${offsite ? "&offsite=1" : ""}`, { signal });
}

/** Response from POST /api/containers/{name}/restore-files */
export interface RestoreFilesResponse extends OkEnvelope {
  /** True once the server accepted the job and is running it detached. */
  started?: boolean;
  /** Alternate-folder restore: the resolved target folder; "" for an in-place restore. */
  target?: string;
}

/**
 * POST /api/containers/{name}/restore-files — restore selected files/dirs from a
 * snapshot. An empty targetPath restores them in place (original locations); a
 * relative subpath extracts the selection into that folder under the host mount
 * (non-destructive: the running container is never touched).
 *
 * ASYNC (see restore): the ack carries the resolved target; the restic work runs
 * detached — watch SSE progress + the recorded run for the outcome.
 */
export function restoreContainerFiles(
  name: string,
  snapshotId: string,
  paths: string[],
  targetPath: string,
  confirm: boolean,
  source?: string,
  backupFirst?: boolean
): Promise<RestoreFilesResponse> {
  return fetchKeyJSON(`/api/containers/${encodeURIComponent(name)}/restore-files${srcParam(source)}`, {
    method: "POST",
    body: JSON.stringify(backupFirst ? { snapshotId, paths, targetPath, confirm, backupFirst } : { snapshotId, paths, targetPath, confirm }),
  });
}

/** Response from POST /api/containers/{name}/restore-to */
export interface RestoreToResponse extends OkEnvelope {
  /** True once the server accepted the job and is running it detached. */
  started?: boolean;
  /** The resolved target folder the snapshot is extracted into. */
  target?: string;
}

/**
 * POST /api/containers/{name}/restore-to — extract a whole snapshot into an
 * ALTERNATE folder under the host mount (non-destructive: the running container
 * is never touched). targetPath is a relative subpath under the host mount.
 *
 * ASYNC (see restore — this is THE flow that died on multi-hour extractions):
 * the ack carries the resolved target; the restic work runs detached — watch
 * SSE progress + the recorded run for the outcome.
 */
export function restoreContainerToPath(
  name: string,
  snapshotId: string,
  targetPath: string,
  source?: string
): Promise<RestoreToResponse> {
  return fetchKeyJSON(`/api/containers/${encodeURIComponent(name)}/restore-to${srcParam(source)}`, {
    method: "POST",
    body: JSON.stringify({ snapshotId, targetPath }),
  });
}

/** The counts of what changed between two backups. */
export interface SnapshotDiff {
  addedFiles: number;
  removedFiles: number;
  changedFiles: number;
  addedBytes: number;
  removedBytes: number;
}

/** PATCH /api/containers/{name} — set pre/post-backup hook commands. */
export function setContainerHooks(
  name: string,
  preHook: string,
  postHook: string
): Promise<OkEnvelope> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}`, {
    method: "PATCH",
    body: JSON.stringify({ preHook, postHook }),
  });
}

/** One bind mount of a container, annotated for the backup-folder selector. */
export interface MountInfo {
  source: string; // host path (shown to the user)
  dest: string; // in-container mount point
  selected: boolean; // currently included in the backup
  isAppdata: boolean; // auto-detected appdata default
  reachable: boolean; // reachable under the host mount (backable)
  anonymous?: boolean; // an anonymous Docker volume, which the backup does not warn about
  viaView?: boolean; // a volume outside the host mount that the backup reads through a helper container
}

/** A selected backup folder with no matching current mount (manual/phantom path). */
export interface CustomPath {
  path: string; // host path (shown to the user)
  exists: boolean; // still present under the host mount
}

export interface ContainerMountsResponse extends OkEnvelope {
  mounts?: MountInfo[];
  custom?: CustomPath[];
  /** Stored exclusion branches ("!" entries of selected_paths, prefix
   *  stripped) in HOST path form — served since Phase 1 so the tree can
   *  reconstruct its (includes, exclusions) mirror without loading children. */
  excluded?: string[];
  /** Per-root CACHEDIR.TAG toggles (RESTIC-01, plan 03-01) in HOST path form.
   *  The Go handler ALWAYS serves an object, never null (empty = nothing
   *  skipped); optional in the type only because the field postdates older
   *  fixtures, so callers default it to {}. */
  excludeCaches?: Record<string, boolean>;
  hostMountRoot?: string;
  hostSourceRoot?: string;
}

/** GET /api/containers/{name}/mounts — list bind mounts + the current selection. */
export function getContainerMounts(name: string): Promise<ContainerMountsResponse> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}/mounts`);
}

/** The composed PATCH body the FoldersEditor queue serializes (plan 03 Task 2,
 *  T-03-07): one request carrying ONLY the classes the drain owes.
 *  `backupPaths` replaces the stored selection wholesale; when present with a
 *  non-empty list, `selectionSource` tags the writer ("tree" = the selection
 *  tree) — the server gates its empty-selection refusal on that literal and
 *  keeps legacy sources byte-compatible, and the reset deliberately sends
 *  backupPaths WITHOUT a source (the one sanctioned pass to auto-detection)
 *  together with `excludeCaches: {}` (review WR-04: the reset clears the
 *  per-root CACHEDIR map too, so a toggle keyed by a root the reset removes
 *  cannot survive as an orphaned --exclude-caches with no switch to turn it
 *  off). `excludeCaches` replaces the whole per-root CACHEDIR.TAG map; the
 *  server treats a nil map as untouched, so omitting the class leaves it
 *  alone. */
export interface ContainerTargetsBody {
  backupPaths?: string[];
  selectionSource?: string;
  excludeCaches?: Record<string, boolean>;
}

/** PATCH /api/containers/{name} — the editor's ONE save entry point: paths
 *  saves, the reset, and CACHEDIR flips all serialize through here so no two
 *  container PATCHes from the panel are ever concurrent. */
export function setContainerTargets(name: string, body: ContainerTargetsBody): Promise<OkEnvelope> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}`, {
    method: "PATCH",
    body: JSON.stringify(body),
  });
}

/** The services a notification channel can deliver to. */
export type NotifyKind =
  | "webhook"
  | "discord"
  | "slack"
  | "gotify"
  | "ntfy"
  | "matrix"
  | "smtp"
  | "apprise"
  | "healthchecks"
  | "unraid";

/** Which news a channel carries. An empty value means "failure". */
export type NotifyOn = "never" | "failure" | "always";

/** What the server sends in place of a stored secret. Sent back unchanged, it
 *  keeps the secret, as long as the channel still points where it did. */
export const REDACTED = "********";

/** One stored notification channel. Only the block named by kind is read, and
 *  an Unraid channel has none. */
export interface NotifyChannel {
  id: string;
  kind: NotifyKind;
  name?: string;
  enabled: boolean;
  on?: NotifyOn | "";
  events?: string[];
  attempts?: number;
  timeoutSeconds?: number;
  webhook?: { url: string; method?: string; headers?: Record<string, string>; body?: string };
  discord?: { url: string };
  slack?: { url: string };
  gotify?: { url: string; token?: string; priorityFailure?: number; prioritySuccess?: number };
  ntfy?: { url: string; token?: string };
  matrix?: { homeserver: string; room: string; token: string };
  smtp?: {
    host: string;
    port?: number;
    username?: string;
    password?: string;
    from: string;
    to: string;
    tls?: string;
  };
  apprise?: { url: string; urls?: string[]; tags?: string };
  // byKey gives a section ("container", "VM", "flash", ...) a check of its own.
  healthchecks?: { url?: string; byKey?: Record<string, string> };
}

/** The notification settings: the channels and the switches that decide what
 *  BombVault sends. */
export interface NotifyConfig {
  channels: NotifyChannel[];
  // One summary per scheduled run instead of a message per item.
  scheduledSummary: boolean;
  // A message for each container the update after a backup replaced.
  notifyOnUpdate: boolean;
}

/** One reason the server refused a channel. index points into the channels
 *  that were sent, field is the path inside that channel, such as "gotify.url". */
export interface NotifyProblem {
  index: number;
  channel?: string;
  field?: string;
  code: string;
}

export interface GetNotifyResponse extends OkEnvelope {
  notify?: NotifyConfig;
}

export interface NotifyAnswer extends OkEnvelope {
  problems?: NotifyProblem[];
  status?: number;
}

/** GET /api/notify — the current (decrypted) notification config. */
export function getNotify(): Promise<GetNotifyResponse> {
  return fetchJSON("/api/notify");
}

/** POST /api/notify — store the notification config (encrypted at rest). */
export function setNotify(cfg: NotifyConfig): Promise<NotifyAnswer> {
  return fetchJSON("/api/notify", { method: "POST", body: JSON.stringify(cfg) });
}

/** GET /api/cloud — cloud-backend credential summary (no secrets returned). */
export interface CloudInfo extends OkEnvelope {
  s3KeyId?: string;
  s3Region?: string;
  restUser?: string;
  s3SecretSet?: boolean;
  restPasswordSet?: boolean;
  /** Off-site S3 storage class for native s3: repos ("" = provider default).
   *  Not a secret, so unlike the credentials it IS returned by the GET. */
  s3StorageClass?: string;
}
export function getCloud(): Promise<CloudInfo> {
  return fetchJSON("/api/cloud");
}

/** POST /api/cloud — store cloud-backend credentials (encrypted). Blank secret = keep. */
export interface CloudCreds {
  s3KeyId: string;
  s3Secret: string;
  s3Region: string;
  restUser: string;
  restPassword: string;
  /** S3 storage class for native s3: off-site writes ("" = provider default).
   *  Restricted server-side to restore-readable tiers (STANDARD, STANDARD_IA,
   *  ONEZONE_IA, INTELLIGENT_TIERING, GLACIER_IR). */
  s3StorageClass: string;
}
export function setCloud(c: CloudCreds): Promise<OkEnvelope & { warnings?: SaveWarning[] }> {
  return fetchJSON("/api/cloud", { method: "POST", body: JSON.stringify(c) });
}

/** One saved sign-in: CloudCreds with an id and a name, which a storage
 *  location picks. The default one serves every place that names none. */
export interface CloudCredSet {
  id: string;
  name: string;
  s3KeyId: string;
  s3Secret: string;
  s3Region: string;
  restUser: string;
  restPassword: string;
  s3StorageClass: string;
  default?: boolean;
}

/** A storage location that signs in with a saved sign-in. */
export interface SignInUser {
  id: string;
  name: string;
}

/** What turning the shared cloud credentials into a saved sign-in did, until
 *  somebody dismisses it. `setName` is the default it became, empty when there
 *  was none; `linked` are the sections whose typed own folder follows a
 *  storage location. */
export interface SignInsNote {
  setName: string;
  merged: boolean;
  duplicates: number;
  linked: OffsiteDomain[];
}
/** GET response shape: secrets replaced with is-set flags, same contract as CloudInfo. */
export interface CloudCredSetInfo {
  id: string;
  name: string;
  s3KeyId: string;
  s3Region: string;
  restUser: string;
  s3StorageClass: string;
  s3SecretSet: boolean;
  restPasswordSet: boolean;
  /** The direct repository this set keeps the old values for, when a save
   *  changed them to ones that do not open it. */
  keptFor?: string;
  /** The target the repository it was kept for goes by, when it has no name of its own. */
  directOf?: string;
  default?: boolean;
  /** The storage locations that sign in with it. */
  usedBy?: SignInUser[];
}

/** GET /api/cloud/creds-sets: the saved sign-ins without their secrets, and
 *  the note on what the shared credentials became while it shows. */
export function getCloudCredSets(): Promise<OkEnvelope & { sets?: CloudCredSetInfo[]; note?: SignInsNote | null }> {
  return fetchJSON("/api/cloud/creds-sets");
}

/** POST /api/cloud/creds-sets/{id}/default: makes one saved sign-in the
 *  default, taking the mark from the one that had it. */
export function makeDefaultSignIn(id: string): Promise<OkEnvelope & { warnings?: SaveWarning[] }> {
  return fetchJSON(`/api/cloud/creds-sets/${encodeURIComponent(id)}/default`, { method: "POST" });
}

/** What a test of an edited sign-in found at one storage location. */
export interface SignInCheck {
  id: string;
  name: string;
  reachable: boolean;
  initialized: boolean;
  error?: string;
}

/** POST /api/cloud/creds-sets/{id}/test: signs in with the edited values to
 *  every storage location that uses the saved sign-in, without saving them. A
 *  blank secret is the stored one. */
export function testSignIn(set: CloudCredSet): Promise<OkEnvelope & { locations?: SignInCheck[] }> {
  return fetchJSON(`/api/cloud/creds-sets/${encodeURIComponent(set.id)}/test`, { method: "POST", body: JSON.stringify(set) });
}

/** DELETE /api/cloud/creds-sets/{id}: removes a saved sign-in nothing uses.
 *  The default goes only as the last one. */
export function removeSignIn(id: string): Promise<OkEnvelope & { warnings?: SaveWarning[] }> {
  return fetchJSON(`/api/cloud/creds-sets/${encodeURIComponent(id)}`, { method: "DELETE" });
}

/** DELETE /api/cloud/creds-sets/note: stops showing the note. */
export function dismissSignInsNote(): Promise<OkEnvelope> {
  return fetchJSON("/api/cloud/creds-sets/note", { method: "DELETE" });
}

/** POST /api/cloud/creds-sets — replace the whole list. A blank secret on a
 *  set matched by id (against the previously stored set) keeps the stored one. */
export function setCloudCredSets(sets: CloudCredSet[]): Promise<OkEnvelope & { warnings?: SaveWarning[] }> {
  return fetchJSON("/api/cloud/creds-sets", { method: "POST", body: JSON.stringify({ sets }) });
}

/** POST /api/notify/test sends a test message through one channel, saved or
 *  not. */
export function testNotify(channel: NotifyChannel): Promise<NotifyAnswer> {
  return fetchJSON("/api/notify/test", { method: "POST", body: JSON.stringify({ channel }) });
}

/** POST /api/containers/{name}/export — write a plain tar+xml export, returns the folder. */
export interface ExportResponse extends OkEnvelope {
  path?: string;
}
export function exportContainer(name: string): Promise<ExportResponse> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}/export`, { method: "POST" });
}

/** POST /api/vms/{name}/export — write a plain tar+xml export of a VM, returns the folder. */
export function exportVM(name: string): Promise<ExportResponse> {
  return fetchJSON(`/api/vms/${encodeURIComponent(name)}/export`, { method: "POST" });
}

/** PATCH /api/containers/{name} — set the other containers to stop during backup. */
export function setStopContainers(name: string, stopContainers: string[]): Promise<OkEnvelope> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}`, {
    method: "PATCH",
    body: JSON.stringify({ stopContainers }),
  });
}

/** PATCH /api/containers/{name}: the container's own choice about the
 *  post-backup image update (#52). */
export function setUpdateAfterBackup(name: string, updateAfterBackup: boolean): Promise<OkEnvelope> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}`, {
    method: "PATCH",
    body: JSON.stringify({ updateAfterBackup }),
  });
}

/** PATCH /api/containers/{name}: drops the container's own choice, so it
 *  follows updateContainersAfterBackup again. */
export function followUpdateAfterBackup(name: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}`, {
    method: "PATCH",
    body: JSON.stringify({ updateAfterBackupDefault: true }),
  });
}

/** PATCH /api/containers/{name}: the container's own choice about being read
 *  from a ZFS snapshot. */
export function setZFSSnapshot(name: string, zfsSnapshot: boolean): Promise<OkEnvelope> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}`, {
    method: "PATCH",
    body: JSON.stringify({ zfsSnapshot }),
  });
}

/** PATCH /api/containers/{name}: drops that choice, so the container follows
 *  containerSnapshots again. */
export function followZFSSnapshot(name: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}`, {
    method: "PATCH",
    body: JSON.stringify({ zfsSnapshotDefault: true }),
  });
}

/** The media servers BombVault asks whether anybody is watching. */
export type ActivityPreset = "" | "plex" | "jellyfin" | "emby";

/** What a deferred backup does once its wait has ended. */
export type AtDeadline = "give-up" | "back-up";

/** How a container's backup waits while its app is busy, as GET
 *  /api/containers shows it. The API key never comes back; apiKeySet says
 *  whether one is stored. */
export interface DeferralPolicy {
  retryMin: number;
  /** The window the tries keep to, as HH:MM in the server's time zone, both
   *  "" for any time. */
  windowFrom: string;
  windowTo: string;
  maxHours: number;
  atDeadline: AtDeadline;
  preset: ActivityPreset;
  apiKeySet: boolean;
  /** A session paused this many minutes stops counting, 0 counts all. */
  pausedMin: number;
  failOpen: boolean;
  /** The backup waits while the container sent this much within netMin
   *  minutes; 0 switches it off. */
  netKiB: number;
  netMin: number;
}

/** What the card saves: the whole policy, a new API key or the removal of
 *  the stored one. */
export type DeferralPatch = Omit<DeferralPolicy, "apiKeySet"> & { apiKey?: string; apiKeyClear?: boolean };

/** A container backup that waits while its app is busy. */
export interface DeferredBackup {
  domain: string;
  name: string;
  reason: string;
  since: number;
  nextTry: number;
  deadline: number;
  atDeadline: AtDeadline;
  tries: number;
  /** The container of its stack this backup waits for. */
  leader?: string;
}

/** PATCH /api/containers/{name}: how the backup waits while the app is busy. */
export function setDeferral(name: string, deferral: DeferralPatch): Promise<OkEnvelope> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}`, {
    method: "PATCH",
    body: JSON.stringify({ deferral }),
  });
}

/** PATCH /api/containers/{name}: how long a scheduled backup waits at most for
 *  the app to be idle; 0 switches the wait off. */
export function setIdleWait(name: string, idleWaitHours: number): Promise<OkEnvelope> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}`, {
    method: "PATCH",
    body: JSON.stringify({ idleWaitHours }),
  });
}

/** PATCH /api/containers/{name}: leave the container out of start tests, or put it back in. */
export function setStartTestOff(name: string, off: boolean): Promise<OkEnvelope> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}`, {
    method: "PATCH",
    body: JSON.stringify({ startTestOff: off }),
  });
}

/** PATCH /api/containers/{name}: the containers a start test starts beside this one. */
export function setStartWith(name: string, names: string[]): Promise<OkEnvelope> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}`, {
    method: "PATCH",
    body: JSON.stringify({ startWith: names }),
  });
}

/** PATCH /api/containers/{name}: switch the database dump off or back on. */
export function setDbDumpOff(name: string, off: boolean): Promise<OkEnvelope> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}`, {
    method: "PATCH",
    body: JSON.stringify({ dbDumpOff: off }),
  });
}

/** PATCH /api/containers/{name}: confirm what a lookalike container runs, or ""
 *  to leave it undumped. Confirming an engine switches the dump on, so it also
 *  lifts an opt-out the row kept from a time the container was recognised by
 *  its image or label. */
export function setDbDumpEngine(name: string, engine: DbEngine): Promise<OkEnvelope> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}`, {
    method: "PATCH",
    body: JSON.stringify(engine ? { dbDumpEngine: engine, dbDumpOff: false } : { dbDumpEngine: "" }),
  });
}

/** GET /api/containers/{name}/dbdumps: the container's database dumps. */
export function listDbDumps(
  name: string,
  source?: string
): Promise<OkEnvelope & { dumps?: DBDumpView[] }> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}/dbdumps${srcParam(source)}`);
}

/**
 * GET /api/containers/{name}/dbdumps/{id}/download streams one dump to the
 * browser. Used as a plain <a> link, like the flash download: the GET carries
 * the session cookie, and the server's Content-Disposition names the file, so a
 * sealed dump arrives with .age behind its name.
 */
export function dbDumpDownloadURL(name: string, id: string, source?: string, gz?: boolean): string {
  const path = `/api/containers/${encodeURIComponent(name)}/dbdumps/${encodeURIComponent(id)}/download`;
  return withinBase(withQuery(path, source, gz ? "gz=1" : ""));
}

/**
 * The same endpoint with check=1, which answers the envelope without streaming.
 * A refusal can then be shown as a message instead of a failed download.
 */
export function checkDbDumpDownload(name: string, id: string, source?: string): Promise<OkEnvelope> {
  const path = `/api/containers/${encodeURIComponent(name)}/dbdumps/${encodeURIComponent(id)}/download`;
  return fetchJSON(withQuery(path, source, "check=1"));
}

/** withQuery adds the source and the other parameters to path. The item's own
 *  location adds no source, so the first parameter may be any of them. */
function withQuery(path: string, source: string | undefined, ...params: string[]): string {
  const query = [srcParam(source).slice(1), ...params].filter(Boolean).join("&");
  return query ? `${path}?${query}` : path;
}

function appExportPath(name: string, id: string): string {
  return `/api/containers/${encodeURIComponent(name)}/appexports/${encodeURIComponent(id)}/download`;
}

/**
 * GET /api/containers/{name}/appexports/{id}/download streams the own backup an
 * app in the container handed over, as a plain link like a dump.
 */
export function appExportDownloadURL(name: string, id: string, source?: string): string {
  return withinBase(withQuery(appExportPath(name, id), source));
}

/** The same endpoint with check=1. It also answers the refusal of a server
 *  without a login password or of a paired phone, which the download is not
 *  for. */
export function checkAppExportDownload(
  name: string,
  id: string,
  source?: string
): Promise<OkEnvelope & { code?: string }> {
  return fetchKeyJSON(withQuery(appExportPath(name, id), source, "check=1"));
}

/**
 * POST /api/containers/{name}/appexports/{id}/import gives the app in the
 * container its own backup back. A refusal carries the code the page words it
 * by, the login's refusals among them.
 */
export function importAppExport(name: string, id: string, source?: string): Promise<OkEnvelope & { code?: string }> {
  const path = `/api/containers/${encodeURIComponent(name)}/appexports/${encodeURIComponent(id)}/import`;
  return fetchKeyJSON(withQuery(path, source), { method: "POST", body: "{}" });
}

/**
 * POST /api/containers/{name}/dbdumps/{id}/save writes a dump as a file into a
 * folder on the server. ASYNC, like the other restore-to jobs: the ack carries
 * the resolved folder and the work runs detached.
 */
export function saveDbDumpTo(
  name: string,
  id: string,
  targetPath: string,
  gz: boolean,
  source?: string
): Promise<RestoreToResponse> {
  const path = `/api/containers/${encodeURIComponent(name)}/dbdumps/${encodeURIComponent(id)}/save`;
  return fetchJSON(`${path}${srcParam(source)}`, {
    method: "POST",
    body: JSON.stringify({ targetPath, gz }),
  });
}

/**
 * POST /api/containers/{name}/dbdumps/{id}/import imports a dump into a freshly
 * started, empty database. ASYNC. A refusal answers `code` with the reason id
 * the page turns into a sentence, and a version mismatch the two versions.
 */
export function importDbDump(
  name: string,
  id: string,
  source?: string
): Promise<OkEnvelope & { started?: boolean; server?: string; dump?: string }> {
  const path = `/api/containers/${encodeURIComponent(name)}/dbdumps/${encodeURIComponent(id)}/import`;
  return fetchJSON(`${path}${srcParam(source)}`, { method: "POST" });
}

/** DELETE /api/containers/{name}/dbimport-kept/{stamp}: remove the data folder
 *  an import kept, named by the time stamp at the end of its name. */
export function removeKeptDataDir(name: string, stamp: string): Promise<OkEnvelope & { removed?: string }> {
  const path = `/api/containers/${encodeURIComponent(name)}/dbimport-kept/${encodeURIComponent(stamp)}`;
  return fetchJSON(path, { method: "DELETE" });
}

/** PATCH /api/containers/{name} — set this container's restic --exclude patterns. */
export function setContainerExcludes(name: string, excludes: string[]): Promise<OkEnvelope> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}`, {
    method: "PATCH",
    body: JSON.stringify({ excludes }),
  });
}

/**
 * POST /api/containers/{name}/excludes/preview — resolve candidate exclude lines
 * against the container's live mounts WITHOUT saving them. Each preview entry
 * reports the resolved `--exclude` pattern, how it was derived (`status`:
 * "basename" | "translated" | "passthrough" | "outside" | "everything" | "root"),
 * and whether it would exclude anything in this container's backup (`matches`)
 * so the UI can warn on a line that matches nothing. "outside" is a line that
 * covers a folder outside Host Data and turns off the backup's warning about
 * it; "everything" is a line that would exclude the whole backup and "root"
 * one that would leave out a whole backed-up folder, both ignored by the
 * backup.
 */
export function previewContainerExcludes(
  name: string,
  patterns: string[]
): Promise<{ ok: boolean; preview: { raw: string; resolved: string; status: string; matches: boolean; missing?: boolean }[] }> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}/excludes/preview`, {
    method: "POST",
    body: JSON.stringify({ patterns }),
  });
}

/** One exclusion-assistant scan candidate: a directory in this container's
 *  backup worth excluding. `path` is relative to the backed-up folder (display),
 *  `line` is the ready-to-store exclude line (container path when a mount covers
 *  it), `reason` says why it surfaced.
 *
 *  `complete` says whether `sizeBytes` is the folder's real total or only a
 *  LOWER BOUND: false means the scan stopped inside this folder. A false flag
 *  must never be rendered as a plain size (#175 — a folder that backs up 55 GB
 *  was shown as a flat "5.7 GB"). Always true on the snapshot source. */
export interface ExcludeSuggestion {
  path: string;
  line: string;
  sizeBytes: number;
  reason: "known-cache" | "large";
  complete: boolean;
}

export interface ExcludePresetEntry {
  line: string;
  kind: string;
  /** Starts unticked: the folder can also hold something the app cannot fetch again. */
  optional: boolean;
}

export interface ExcludePreset {
  app: string;
  entries: ExcludePresetEntry[];
}

/**
 * GET /api/containers/{name}/excludes/suggest — the exclusion assistant's scan.
 * Returns exclude candidates (well-known junk dirs like cache/tmp/logs by name,
 * plus any directory over the size threshold), biggest first, capped.
 *
 * By default the sizes come from the container's newest local backup
 * (`source: "snapshot"`, exact but as of `snapshotTime`); a container with no
 * backup yet falls through to a live folder scan (`source: "live"`), which is
 * time-bounded — `truncated` then means the budget ran out inside `stoppedAt`
 * and the folders after it were never examined. `indexFailed` means the backup
 * index could not be read; pass `source: "live"` to scan the folders instead.
 * Read-only — picked lines are stored via setContainerExcludes.
 *
 * `source: "live"` is ALSO the standing "what is on disk right now" question,
 * which a snapshot cannot answer: a folder created since the last backup is not
 * in the index at all, so it has no row and no warning. The panel exposes it as
 * its own action, not only as an error recovery.
 *
 * The remaining fields all answer "why is this list short", which the panel must
 * never leave to the user's imagination:
 *   `liveReason` — why the live walk ran. One of "no-snapshot" (never backed up
 *     / off-site-only repo), "requested" (the caller asked) or "not-in-snapshot"
 *     (the last backup does not cover the folders selected now). The panel's
 *     source sentence is picked from this; a single sentence for all three told
 *     users with backups that they had none.
 *   `unexaminedRoots` — backup folders the walk never opened (budget spent).
 *   `unreadableRoots` — backup folders the walk could not read at all. Nothing
 *     below them produced a row, so no per-row flag can speak for them.
 *   `pathsUnavailable` — folders are configured but none is reachable (an
 *     unmounted array or share) and there was no backup to answer from either.
 */
export function suggestContainerExcludes(
  name: string,
  source?: "live"
): Promise<{
  ok: boolean;
  error?: string;
  suggestions: ExcludeSuggestion[];
  truncated: boolean;
  source?: "snapshot" | "live";
  liveReason?: "no-snapshot" | "requested" | "not-in-snapshot";
  snapshotTime?: string;
  stoppedAt?: string;
  unexaminedRoots?: string[] | null;
  unreadableRoots?: string[] | null;
  pathsUnavailable?: boolean;
  indexFailed?: boolean;
  /** Caveats about the CONTAINER rather than about any one suggested line:
   *  things a folder scan cannot see, such as an application keeping its
   *  metadata in a database that runs in another container. IDs, not prose, so
   *  the text stays translatable and an unknown id from a newer server renders
   *  nothing. Optional, so an older server still typechecks. */
  advisories?: string[] | null;
  /** Folders a recognised app fills again by itself. Offered, never applied. */
  preset?: ExcludePreset | null;
}> {
  const q = source ? `?source=${source}` : "";
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}/excludes/suggest${q}`);
}

/**
 * The answer shape all three domain discovers share.
 *
 * `skipped` names the repositories the pass could NOT search: a named repository
 * (#204) that is switched off, whose location does not resolve, or that was a
 * working repository and is now unreachable. Without it "3 found" and "0 found"
 * look the same whether everything was read or half the domain was never opened,
 * which is precisely the answer somebody rebuilding a lost /config must not get.
 * The server has emitted it since the named-repository work; declaring it here is
 * what lets the UI say so.
 *
 * `skippedNeedsAction` is the other half, and the two are deliberately separate:
 * `skipped` is what to SAY, this is what to FLAG. A repository switched off on
 * purpose is a first-class state, so it belongs in the sentence and must not
 * hold a readability pill amber forever - which is exactly what one list did,
 * because nothing downstream could tell a deliberate exclusion from a share that
 * failed to mount.
 */
export type DiscoverEnvelope = OkEnvelope & {
  discovered?: number;
  repo?: string;
  skipped?: string[];
  skippedNeedsAction?: boolean;
  paused?: boolean;
  leftOpen?: string[];
  directRepos?: DirectRepoFinding[];
};

/**
 * Rebuild the target list from the backup storage (disaster recovery after a fresh
 * install). `probe` makes it READ-ONLY: it opens + decrypts the repo to prove it is
 * readable with the current APP_KEY and returns the same count, but writes no
 * targets — used by the Recovery readiness check so merely testing readability
 * never resurrects orphan entries (#44). The default rebuilds the targets.
 */
export function discover(probe = false): Promise<DiscoverEnvelope> {
  return fetchJSON(`/api/discover${probe ? "?probe=true" : ""}`, { method: "POST" });
}

/** Rebuild the VM target list from backup storage. `probe` = read-only readiness check (see discover, #44). */
export function discoverVMs(probe = false): Promise<DiscoverEnvelope> {
  return fetchJSON(`/api/vms/discover${probe ? "?probe=true" : ""}`, { method: "POST" });
}

/**
 * Runs every domain discover (rebuild containers + VMs from the encrypted
 * backup defs, file sets from their fileset: snapshot tags and ZFS items from
 * their zfs: tags) and returns the counts. The caller then re-fetches
 * listContainers()/listVMs()/listFileSets()/listZFSDatasets() to show the
 * reconstructed targets.
 *
 * handleDiscover answers HTTP 200 with an {ok:false, error} envelope on a real
 * failure (e.g. a wrong APP_KEY), so a naive `discovered ?? 0` would silently
 * report "0 found" and hide the actual error. To avoid that, if ANY discover
 * fails, its (scrubbed) message is surfaced as `error` — the caller shows the
 * real failure instead of a misleading "nothing to recover".
 */
export async function discoverAll(): Promise<{
  containers: number;
  vms: number;
  files: number;
  zfs: number;
  error?: string;
  skipped: string[];
  skippedNeedsAction: boolean;
  paused: PlacementDomain[];
  leftOpen: string[];
  directRepos: DirectRepoFinding[];
}> {
  const results = await Promise.all([discover(), discoverVMs(), discoverFiles(), discoverZFS()]);
  const [c, v, f, z] = results;
  const failed = results.find((r) => !r.ok);
  // De-duplicated: the same named repository is searched by every domain, so
  // one unmounted share would otherwise be named several times in one sentence.
  const skipped = [...new Set(results.flatMap((r) => r.skipped ?? []))];
  const answers: [PlacementDomain, DiscoverEnvelope][] = [["containers", c], ["vms", v], ["files", f]];
  return {
    containers: c.discovered ?? 0,
    vms: v.discovered ?? 0,
    files: f.discovered ?? 0,
    zfs: z.discovered ?? 0,
    ...(failed ? { error: failed.error ?? "discover failed" } : {}),
    skipped,
    // Any domain that hit something actionable. The sentence lists every
    // domain's skips together, so the flag has to be the union too.
    skippedNeedsAction: results.some((r) => r.skippedNeedsAction === true),
    paused: answers.filter(([, r]) => r.paused === true).map(([d]) => d),
    leftOpen: [...new Set(answers.flatMap(([, r]) => r.leftOpen ?? []))],
    directRepos: mergeDirectFindings(answers.flatMap(([, r]) => r.directRepos ?? [])),
  };
}

// mergeDirectFindings keeps one entry per repository, with the targets every
// domain offered for it.
function mergeDirectFindings(found: DirectRepoFinding[]): DirectRepoFinding[] {
  const byRepo = new Map<string, DirectRepoFinding>();
  for (const f of found) {
    const seen = byRepo.get(f.repoId);
    if (!seen) {
      byRepo.set(f.repoId, { ...f, targets: [...f.targets] });
      continue;
    }
    for (const target of f.targets) {
      if (!seen.targets.some((x) => x.id === target.id)) seen.targets.push(target);
    }
  }
  return [...byRepo.values()];
}

/** Delete every backup of a container from the selected source. Local also
 *  forgets the container; off-site keeps it. */
export function deleteBackups(name: string, source?: string): Promise<OkEnvelope> {
  return fetchKeyJSON(`/api/containers/${encodeURIComponent(name)}/backups${srcParam(source)}`, {
    method: "DELETE",
  });
}

/** Clear a stale container entry (its target row) without touching any repo,
 *  the container twin of forgetVM (#232). */
export function forgetContainer(name: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}`, {
    method: "DELETE",
  });
}

/** Move a not-installed entry (`from`) onto `name`, the name its container was
 *  renamed to: it keeps its history and settings, and `from` lives on as an
 *  alias. Refused when `name` isn't installed, `from` is installed again,
 *  `from` has no entry, or `name` already has backups of its own. */
export function takeOverContainer(name: string, from: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}/takeover`, {
    method: "POST",
    body: JSON.stringify({ from }),
  });
}

/** Undo a takeover: the entry goes back to living under `old`, and the alias
 *  is removed. */
export function unlinkContainerAlias(name: string, old: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}/alias/${encodeURIComponent(old)}`, {
    method: "DELETE",
  });
}

/**
 * Delete every backup of a VM from the selected source (local or off-site) in one
 * go and prune the freed space. On the local source the VM is also forgotten from
 * the store; on off-site the target is kept (still restorable from local).
 */
export function deleteBackupsVM(name: string, source?: string): Promise<OkEnvelope> {
  return fetchKeyJSON(`/api/vms/${encodeURIComponent(name)}/backups${srcParam(source)}`, {
    method: "DELETE",
  });
}

/** Clear a stale VM entry (its target row) without touching any repo, for a
 *  VM that is gone and has no backups left to delete. */
export function forgetVM(name: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/vms/${encodeURIComponent(name)}`, {
    method: "DELETE",
  });
}

/** takeOverContainer for a VM. Both names are libvirt names. */
export function takeOverVM(name: string, from: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/vms/${encodeURIComponent(name)}/takeover`, {
    method: "POST",
    body: JSON.stringify({ from }),
  });
}

/** unlinkContainerAlias for a VM. Both names are libvirt names. */
export function unlinkVMAlias(name: string, old: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/vms/${encodeURIComponent(name)}/alias/${encodeURIComponent(old)}`, {
    method: "DELETE",
  });
}

/**
 * PATCH /api/containers/{name} — set (or clear) this container's per-item schedule
 * override (#121). Pass a cadence string ("daily HH:MM", "weekly DOW HH:MM", a cron
 * expression, or "off"); an empty string clears the override so the container falls
 * back to the containers domain schedule. The server refuses everyN, since no
 * last run is kept per item.
 */
export function setScheduleCadence(
  name: string,
  scheduleCadence: string
): Promise<OkEnvelope> {
  return fetchJSON(`/api/containers/${encodeURIComponent(name)}`, {
    method: "PATCH",
    body: JSON.stringify({ scheduleCadence }),
  });
}

/**
 * POST /api/containers/schedule-include takes every installed container into
 * the schedule, or all of them out. Taking them out also takes the entries of
 * containers that are gone off the schedule (#232).
 */
export function setIncludeAll(include: boolean): Promise<OkEnvelope> {
  return fetchJSON("/api/containers/schedule-include", {
    method: "POST",
    body: JSON.stringify({ include }),
  });
}

/** One container's explicit manual backup position (#119). */
export interface ContainerOrder {
  container: string;
  order: number;
}

/**
 * GET /api/containers/backup-order — the current manual backup ordering (#119):
 * the containers with an explicit order, sorted by order ascending. Containers
 * with no explicit order are omitted (they run afterwards, most overdue first).
 */
export function getBackupOrder(): Promise<OkEnvelope & { order?: ContainerOrder[] }> {
  return fetchJSON("/api/containers/backup-order");
}

/**
 * PUT /api/containers/backup-order — replace the manual backup ordering from an
 * ordered list of container names (first name runs earliest). The list is
 * authoritative: any omitted container returns to the most-overdue-first
 * tiebreak, and an empty list clears every explicit order.
 */
export function setBackupOrder(order: string[]): Promise<OkEnvelope> {
  return fetchJSON("/api/containers/backup-order", {
    method: "PUT",
    body: JSON.stringify({ order }),
  });
}

/** A VM name paired with its explicit backup order (#119, VMs). */
export interface VmOrder {
  vm: string;
  order: number;
}

/**
 * GET /api/vms/backup-order — the current VM backup ordering (#119, VMs): the VMs
 * with an explicit order, sorted ascending. VMs with no explicit order are omitted
 * (they run afterwards, in name order).
 */
export function getVmBackupOrder(): Promise<OkEnvelope & { order?: VmOrder[] }> {
  return fetchJSON("/api/vms/backup-order");
}

/**
 * PUT /api/vms/backup-order — replace the VM backup ordering from an ordered list
 * of VM names (first name runs earliest in a scheduled VM run). The list is
 * authoritative: any omitted VM returns to the name-order tiebreak, and an empty
 * list clears every explicit order.
 */
export function setVmBackupOrder(order: string[]): Promise<OkEnvelope> {
  return fetchJSON("/api/vms/backup-order", {
    method: "PUT",
    body: JSON.stringify({ order }),
  });
}

export function getSettings(): Promise<GetSettingsResponse> {
  return fetchJSON("/api/settings");
}

export type PutSettingsResponse = OkEnvelope & { applied?: Partial<Settings>; warnings?: SaveWarning[]; notes?: string[]; revision?: string };

/**
 * PUT /api/settings: persist the settings object. `warnings` says what the
 * save means for used direct repositories, `notes` carries non-fatal advisories.
 * With the revision the object was read at, the server refuses it with the
 * code "settings-stale" once the settings changed since, and `revision` names
 * the state a save left.
 */
export function putSettings(settings: Settings, revision?: string): Promise<PutSettingsResponse> {
  return fetchJSON("/api/settings", {
    method: "PUT",
    body: JSON.stringify(settings),
    headers: revision ? { "X-Settings-Revision": revision } : undefined,
  });
}

/** What the server keeps beside its database, by the names GET /api/encryption uses. */
export type OwnFile = "settings" | "signIns" | "templates" | "checkpoints" | "startTests" | "sshKey";

export interface EncryptionState extends OkEnvelope {
  /** Whether the key can lie sealed here. A phone and the desktop leave it to the system's key store. */
  offered?: boolean;
  /** A password opens the key on another machine, so this server's own files are to be encrypted. */
  recoverable?: boolean;
  /** Whether every one of them is. */
  encrypted?: boolean;
  /** What is still in its other form because converting it failed. */
  unconverted?: OwnFile[];
  /** Files are being converted at the moment. */
  changing?: boolean;
  /** The key lies open in the data folder: there is no password, or nothing identifies the machine. */
  readable?: boolean;
  /** How many recovery codes are left. */
  codes?: number;
  /** An export nobody types a password for is locked with the one of the sign-in. */
  exportLocked?: boolean;
  /** The storage locations that take the password at the next sign-in. A node has none. */
  passwordWaits?: string[];
}

/** GET /api/encryption: how this server keeps its own files. */
export function getEncryption(): Promise<EncryptionState> {
  return fetchJSON("/api/encryption");
}

/**
 * POST /api/encryption/codes: replaces the recovery codes, which this answer shows once. The password goes along where
 * the sign-in is off. Null means the question for the password was closed.
 */
export async function newEncryptionCodes(password?: string): Promise<string[] | "wrongPassword" | "throttled" | null> {
  const res = await send("/api/encryption/codes", { method: "POST", body: password === undefined ? undefined : JSON.stringify({ password }) });
  const body = (await res.json().catch(() => null)) as (OkEnvelope & { codes?: string[]; code?: string }) | null;
  if (body?.error === "wrongPassword" || body?.error === "throttled") return body.error;
  if (wantsPassword(res.status, body)) return null;
  if (!body?.codes) throw apiError(res, body);
  return body.codes;
}

/** The automatic copies of the settings, newest first. */
export interface SettingsCopies extends OkEnvelope {
  /** Where copies go while no folder is set. */
  folder: string;
  files: { name: string; made: string }[];
  /** Why the last copy could not be written. */
  failed?: string;
}

/** GET /api/settings/copies: the automatic copies of the settings. */
export function getSettingsCopies(): Promise<SettingsCopies> {
  return fetchJSON("/api/settings/copies");
}

/**
 * GET /api/settings/export — fetch the portable settings file and trigger a
 * browser download of bombvault-settings-<date>.json. Returns null on success, or
 * the backend's error text on failure.
 *
 * The password of the sign-in locks the file, which carries the credentials
 * unless `exportCredentials` is off. Without a password it holds the settings only.
 *
 * Both success AND the graceful failure envelope answer HTTP 200 with a JSON
 * body, so the two can't be told apart by status or content-type; only the
 * success path sets a Content-Disposition attachment header. We key off that (and
 * read the filename from it), mirroring downloadRecoveryKit's fetch-then-blob
 * pattern via globalThis so a broken DOM-lib resolution can't flag the globals.
 */
export async function exportSettings(): Promise<string | null> {
  const g = globalThis as unknown as {
    fetch(url: string): Promise<{
      ok: boolean;
      status: number;
      headers: { get(name: string): string | null };
      json(): Promise<unknown>;
      clone(): { json(): Promise<unknown> };
      blob(): Promise<unknown>;
    }>;
    document: {
      createElement(tag: string): {
        href: string;
        download: string;
        click(): void;
        remove(): void;
      };
      body: { appendChild(node: unknown): void };
    };
    URL: {
      createObjectURL(blob: unknown): string;
      revokeObjectURL(url: string): void;
    };
  };
  try {
    let res = await g.fetch(withinBase("/api/settings/export"));
    // The password of the sign-in locks the file only after a sign-in from moments ago.
    if (res.status === 403) {
      const refusal = await res.clone().json().catch(() => null);
      if (wantsPassword(res.status, refusal) && (await askPassword())) {
        res = await g.fetch(withinBase("/api/settings/export"));
      }
    }
    const disposition = res.headers.get("content-disposition") ?? "";
    // A failure answers a plain JSON envelope with no attachment header; only the
    // real file streams as an attachment.
    if (!res.ok || !disposition.includes("attachment")) {
      try {
        const body = (await res.json()) as { code?: string; error?: string };
        return failureOf(res.status, body.code, body.error).message;
      } catch {
        return failureOf(res.status).message;
      }
    }
    const match = /filename="?([^"]+)"?/.exec(disposition);
    const filename = match?.[1] ?? "bombvault-settings.json";
    const blob = await res.blob();
    const url = g.URL.createObjectURL(blob);
    const a = g.document.createElement("a");
    a.href = url;
    a.download = filename;
    g.document.body.appendChild(a);
    a.click();
    a.remove();
    g.URL.revokeObjectURL(url);
    return null;
  } catch (e) {
    return e instanceof Error ? e.message : String(e);
  }
}

/**
 * POST /api/settings/import — validate a previously exported settings file WITHOUT
 * writing anything, returning a summary of what an apply would change. `fileText`
 * is the raw JSON text read from the picked file, sent through as the request body.
 */
export function importSettingsPreview(fileText: string, password = ""): Promise<ImportSettingsResponse> {
  return fetchJSON("/api/settings/import", {
    method: "POST",
    body: fileText,
    headers: password ? { [SETTINGS_PASSWORD_HEADER]: password } : undefined,
  });
}

/**
 * POST /api/settings/import?apply=true — write a validated settings file: it
 * replaces the current settings + off-site targets and re-encrypts any credentials
 * with this instance's key. Backups, snapshots and history are untouched. A file
 * locked with a password needs it, and is refused with "import-password" without.
 */
export function importSettingsApply(fileText: string, password = ""): Promise<ImportSettingsResponse> {
  return fetchJSON("/api/settings/import?apply=true", {
    method: "POST",
    body: fileText,
    headers: password ? { [SETTINGS_PASSWORD_HEADER]: password } : undefined,
  });
}

/** The header that carries a settings file's password, so it stays out of the URL. */
const SETTINGS_PASSWORD_HEADER = "X-Settings-Password";

/** exportSettingsFile fetches every setting as the file to save, with the
 *  credentials and locked with `password` unless it is empty. It rejects with
 *  the failure in words. */
export async function exportSettingsFile(password: string): Promise<Blob> {
  const res = await send(
    "/api/settings/export",
    password ? { headers: { [SETTINGS_PASSWORD_HEADER]: password } } : undefined
  );
  // A refusal answers a JSON envelope at 200 too, and only the file comes as an attachment.
  if (!res.ok || !(res.headers.get("content-disposition") ?? "").includes("attachment")) {
    const body = (await res.json().catch(() => ({}))) as { code?: string; error?: string };
    throw new Error(failureOf(res.status, body.code, body.error).message);
  }
  return res.blob();
}

/**
 * POST /api/widget/token — generate (or rotate) the embeddable dashboard-widget
 * token. The server stores it and returns it ONCE; it is never echoed again
 * (settings GET only reports widgetTokenSet), so the widget URL can only be
 * shown right after this call. Rotating revokes the previous token.
 */
export function generateWidgetToken(): Promise<OkEnvelope & { token?: string }> {
  return fetchJSON("/api/widget/token", { method: "POST" });
}

/**
 * DELETE /api/widget/token — clear the widget token. Both widget endpoints
 * (/widget + /api/widget/data) immediately fail closed with 403 again.
 */
export function disableWidgetToken(): Promise<OkEnvelope> {
  return fetchJSON("/api/widget/token", { method: "DELETE" });
}

/**
 * GET /api/recovery-kit — URL that streams the encryption-key recovery kit as a
 * download (bombvault-recovery-kit.md). Used as a plain <a href> with download:
 * the GET carries the session cookie, so the browser saves the file. The kit
 * contains the master APP_KEY + the derived restic password — store it offline.
 */
export function recoveryKitUrl(): string {
  return withinBase("/api/recovery-kit");
}

/**
 * Fetch the recovery kit and trigger a browser download of
 * bombvault-recovery-kit.md. Returns null on success, or the backend's error
 * text on failure — notably the 403 refusal when no login password is set (the
 * kit is the master secret, so the export fails closed while auth is off). A
 * plain <a href> can't surface that refusal (the browser would just save the
 * JSON error body as a .md file), which is why this goes through fetch.
 *
 * The browser globals are reached via globalThis with minimal structural
 * types: runtime-identical to bare fetch/document/URL (as the flash ZIP
 * download uses them), but immune to a toolchain whose DOM lib resolution is broken and
 * would spuriously flag the bare global names.
 */
/**
 * Pulls the filename out of a Content-Disposition header.
 *
 * The server decides what a download is called, because only the server knows
 * what it produced: a recovery kit is .md when it is plaintext and .md.age when
 * export encryption sealed it. Returns null when the header is absent or
 * carries no filename, so the caller can fall back to its own default.
 */
export function filenameFromDisposition(header: string | null): string | null {
  if (!header) return null;
  const match = /filename="?([^";]+)"?/i.exec(header);
  return match ? match[1] : null;
}

export async function downloadRecoveryKit(): Promise<string | null> {
  const g = globalThis as unknown as {
    fetch(url: string): Promise<{
      ok: boolean;
      status: number;
      headers: { get(name: string): string | null };
      json(): Promise<unknown>;
      blob(): Promise<unknown>;
    }>;
    document: {
      createElement(tag: string): {
        href: string;
        download: string;
        click(): void;
        remove(): void;
      };
      body: { appendChild(node: unknown): void };
    };
    URL: {
      createObjectURL(blob: unknown): string;
      revokeObjectURL(url: string): void;
    };
  };
  try {
    const res = await g.fetch(recoveryKitUrl());
    const ct = res.headers.get("content-type") ?? "";
    // Every failure path (403 auth-off refusal, 200 fail envelope on a build
    // error) answers JSON; only the kit itself streams as text/markdown.
    if (!res.ok || ct.includes("application/json")) {
      try {
        const body = (await res.json()) as { code?: string; error?: string };
        return failureOf(res.status, body.code, body.error).message;
      } catch {
        return failureOf(res.status).message;
      }
    }
    const blob = await res.blob();
    const url = g.URL.createObjectURL(blob);
    const a = g.document.createElement("a");
    a.href = url;
    // The name comes from the SERVER, not from here. With export encryption on
    // the kit is age-sealed and arrives as bombvault-recovery-kit.md.age;
    // saving that under a hard-coded .md would hand the user a file whose name
    // lies about its contents, and an editor would open a wall of ciphertext.
    a.download =
      filenameFromDisposition(res.headers.get("content-disposition")) ??
      "bombvault-recovery-kit.md";
    g.document.body.appendChild(a);
    a.click();
    a.remove();
    g.URL.revokeObjectURL(url);
    return null;
  } catch (e) {
    return e instanceof Error ? e.message : String(e);
  }
}

/**
 * POST /api/recovery-kit/ack — record that the kit has been stored, dismissing
 * the dashboard nag. Flips only that one flag server-side, so it can't clobber
 * unrelated settings changes (unlike resubmitting the whole settings object).
 */
export function ackRecoveryKit(): Promise<OkEnvelope> {
  return fetchJSON("/api/recovery-kit/ack", { method: "POST" });
}

/**
 * POST /api/checks/decision: answers whether the backups are checked once a
 * week. Either answer settles the question for good.
 */
export function decideChecks(on: boolean): Promise<OkEnvelope> {
  return fetchJSON("/api/checks/decision", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ on }),
  });
}

/** POST /api/check/{domain} — verify a domain's restic repo integrity. */
export function checkDomain(
  domain: "containers" | "vms" | "flash" | "files" | "zfs",
  source?: string
): Promise<OkEnvelope> {
  return fetchJSON(`/api/check/${domain}${srcParam(source)}`, { method: "POST" });
}

/**
 * POST /api/verify/{domain}?source=&kind= — run a restore-verification drill and
 * record the result. `kind` selects what runs:
 *   - "subset" (default): a `restic check --read-data-subset` integrity check on
 *     the selected `source` repo — reads back real pack data to prove the backup
 *     is intact. Works for all domains + both sources.
 *   - "dr": a REAL off-site sandbox restore (containers + flash only; VMs are
 *     refused server-side). It always runs against the off-site repo, so the
 *     `source` argument is ignored for this kind.
 * The drill can take a while (a DR restore downloads real data).
 */
export function runDrill(
  domain: string,
  source?: string,
  kind: "subset" | "dr" = "subset"
): Promise<{ ok: boolean; drill?: RestoreDrill; error?: string }> {
  const params = new URLSearchParams();
  // Both off-site forms pass through (see srcParam): bare "offsite" = primary,
  // "offsite:<id>" = one specific target.
  if (source === "offsite" || source?.startsWith("offsite:")) params.set("source", source);
  if (kind === "dr") params.set("kind", "dr");
  const qs = params.toString();
  return fetchJSON(
    `/api/verify/${encodeURIComponent(domain)}${qs ? `?${qs}` : ""}`,
    { method: "POST" }
  );
}

/** One restore probe of one item: a sample of its backup restored into a
 *  sandbox and compared with what the backup recorded. */
export interface ItemProbe {
  targetId: string;
  domain: string;
  at: number;
  ok: boolean;
  detail: string;
  snapshotId: string;
  files: number;
  bytes: number;
  /** "first" after the item's first backup, "manual" when somebody asked. */
  trigger: "first" | "manual";
}

/** One start test of one container: its backup restored into an isolated
 *  copy, started and checked. */
export interface StartTest {
  targetId: string;
  container: string;
  at: number;
  ok: boolean;
  detail: string;
  /** How the copy was judged: its healthcheck, its port, or staying up. */
  method: "health" | "tcp" | "running" | "";
  durationMs: number;
  trigger: "schedule" | "manual";
  /** The database dump the test loaded as well, empty when it loaded none. */
  dumpId: string;
}

/** Why a container cannot be start-tested. */
export type StartTestBlocked =
  | "host-network"
  | "privileged"
  | "devices"
  | "host-namespace"
  | "depends-on"
  | "companion-no-backup"
  | "left-out"
  | "no-definition"
  | "no-host-data";

/** What the item cards show about the checks of one item. `domain` and `name`
 *  are the ones the anomaly list uses. */
export interface ItemChecks {
  targetId: string;
  domain: string;
  name: string;
  probe?: ItemProbe;
  startTest?: StartTest;
  startTestBlocked?: StartTestBlocked;
}

/** GET /api/checks/items: the newest check results of every item. */
export function getItemChecks(): Promise<{ ok: boolean; items?: ItemChecks[]; error?: string }> {
  return fetchJSON("/api/checks/items");
}

/** POST /api/checks/starttest/{id}: a start test of the container, run now. */
/** A check that did not run because its section was busy says which section
 *  and what held it. */
interface CheckBusy {
  code?: string;
  domain?: string;
  busyWith?: string;
}

export function runStartTest(
  targetId: string
): Promise<{ ok: boolean; startTest?: StartTest; blocked?: StartTestBlocked; error?: string } & CheckBusy> {
  return fetchJSON(`/api/checks/starttest/${encodeURIComponent(targetId)}`, { method: "POST" });
}

/** POST /api/checks/probe/{id}: a restore probe of the item's newest backup. */
export function probeItem(targetId: string): Promise<{ ok: boolean; probe?: ItemProbe; error?: string } & CheckBusy> {
  return fetchJSON(`/api/checks/probe/${encodeURIComponent(targetId)}`, { method: "POST" });
}

/**
 * GET /api/verify?domain=&source=&limit= — the recorded restore-verification
 * drills for a domain + source (newest first), plus the latest one for the badge.
 */
export function getDrills(
  domain: string,
  source?: string,
  limit?: number
): Promise<{ ok: boolean; drills?: RestoreDrill[]; latest?: RestoreDrill | null; error?: string }> {
  const lim = limit ? `&limit=${limit}` : "";
  return fetchJSON(
    `/api/verify?domain=${encodeURIComponent(domain)}${srcParam(source, "&")}${lim}`
  );
}

/**
 * POST /api/unlock/{domain} — clear stale repository locks (restic unlock).
 *
 * `skipped` names the repositories that got something less than the full clear,
 * and it comes back on the success path too. A repository shared with another
 * domain can only have its STALE locks removed - forcing there would yank the
 * lock out from under that domain's running backup - so the button can honestly
 * succeed and still have left a live lock in place. That is the one case this
 * button exists for, so it has to be said out loud rather than inferred from a
 * green tick.
 */
export function unlockDomain(
  domain: "containers" | "vms" | "flash" | "files" | "zfs",
  source?: string
): Promise<OkEnvelope & { skipped?: string[] }> {
  return fetchJSON(`/api/unlock/${domain}${srcParam(source)}`, { method: "POST" });
}

/**
 * POST /api/prune/{domain} reclaims space from forgotten snapshots (restic
 * prune). `paused` names the items a finding is holding: their snapshots were
 * kept on purpose, which is not the same as nothing to do.
 */
export function pruneDomain(
  domain: "containers" | "vms" | "flash" | "config" | "files" | "zfs",
  source?: string
): Promise<OkEnvelope & { paused?: string[] }> {
  return fetchKeyJSON(`/api/prune/${domain}${srcParam(source)}`, { method: "POST" });
}

/** A section at a source whose last check found damage a repair can work on.
 *  `name` is the off-site target's, empty for the section's own storage. */
export interface DamagedPlace {
  domain: string;
  source: string;
  name: string;
}

export type RepairStage =
  | "index"
  | "read"
  | "ask-remove"
  | "remove"
  | "backup"
  | "preview"
  | "ask-trim"
  | "trim"
  | "copy"
  | "verify"
  | "done"
  | "stuck"
  | "failed";

/** What a repair that waits is told: to remove what it asked about, to back
 *  everything up once more first, or to go on where it broke off. */
export type RepairAnswer = "remove" | "backup" | "trim" | "again";

/** The repair of a section at a source. */
export interface Repair {
  domain: string;
  source: string;
  /** The off-site target's name, empty for the section's own storage. */
  place: string;
  stage: RepairStage;
  /** False for a stage of work that a restart broke off. */
  running: boolean;
  /** How many damaged files and unreadable backups the next step removes. */
  packs: number;
  snapshots: number;
  /** What old backups lose: how many become shorter, how many go, and the
   *  files, with a count of those not listed. */
  shortened: number;
  gone: number;
  lost: string[];
  lostMore: number;
  /** The entries the new backup failed for. */
  notBackedUp: string[];
  error?: string;
  errorCode?: string;
  failedAt?: RepairStage;
}

/** GET /api/repair lists the repairs and the places one can be started for. */
export function listRepairs(): Promise<OkEnvelope & { repairs?: Repair[]; damaged?: DamagedPlace[] }> {
  return fetchJSON("/api/repair");
}

/** POST /api/repair/{domain} starts a repair, or answers the one that waits. */
export function startRepair(domain: string, source: string, answer: RepairAnswer | "" = ""): Promise<OkEnvelope> {
  return fetchKeyJSON(`/api/repair/${domain}${srcParam(source)}`, { method: "POST", body: JSON.stringify({ answer }) });
}

/** DELETE /api/repair/{domain} ends a repair, or puts a finished one away. */
export function stopRepair(domain: string, source: string): Promise<OkEnvelope> {
  return fetchKeyJSON(`/api/repair/${domain}${srcParam(source)}`, { method: "DELETE" });
}

/** One snapshot in a retention preview, as restic reports it. */
export type RetentionPreviewSnapshot = {
  id: string;
  time: string;
  paths?: string[] | null;
  tags?: string[] | null;
  hostname?: string;
};

/** One item's verdict: what the policy keeps, and what the next run removes. */
export type RetentionPreviewItem = {
  tag: string;
  keep?: RetentionPreviewSnapshot[] | null;
  remove?: RetentionPreviewSnapshot[] | null;
  /** A finding is holding this item, so the empty removal list is a decision. */
  paused?: boolean;
};

/**
 * One repository's part of the answer. A domain can write to several
 * repositories (#204), so the preview is reported per repository, and an
 * append-only one is named as such rather than shown with an empty list, which
 * would read as "nothing to do" instead of "retention never runs here".
 */
export type RetentionPreviewRepo = {
  name: string;
  appendOnly: boolean;
  items: RetentionPreviewItem[];
  error?: string;
};

/** A keep-policy as restic's five counts. All zero keeps everything. */
export type RetentionKeep = {
  keepLast: number;
  keepDaily: number;
  keepWeekly: number;
  keepMonthly: number;
  keepYearly: number;
};

/** What the next retention run would remove, without removing anything. */
export type RetentionPreview = {
  /** The policy the answer was worked out with. `own` marks the domain's own
   *  keep-policy, local or off-site, rather than the shared one. */
  policy: RetentionKeep & { on: boolean; own: boolean };
  repos: RetentionPreviewRepo[];
  skipped?: string[] | null;
};

/**
 * GET /api/retention/preview/{domain}: what the next retention run WOULD
 * remove. Read-only: it takes no repository lock and answers while a backup is
 * running, which is exactly when someone wants to know what tonight will delete.
 */
export function previewRetention(
  domain: "containers" | "vms" | "flash" | "config" | "files" | "zfs",
  source?: string
): Promise<OkEnvelope & { preview: RetentionPreview }> {
  return fetchJSON(`/api/retention/preview/${domain}${srcParam(source)}`);
}

/**
 * The domains that can carry an off-site destination, a remote primary
 * path, or both. Defined here because api.ts is the layer everything else
 * imports, so this is the one place a domain can be added without leaving a
 * stale copy behind.
 *
 * It used to be re-declared per file, and four of those copies had dropped
 * "config" (self-backup). That is why self-backup alone had no wizard, no
 * connection test and no per-destination credentials, even though its backend
 * supported all three the whole time (#176, kramttocs).
 */
export type OffsiteDomain = "containers" | "vms" | "flash" | "config" | "files" | "zfs";

/** POST /api/offsite/{domain} — replicate a domain's local repo to its off-site repo now. */
export function replicateOffsite(
  domain: OffsiteDomain
): Promise<OkEnvelope> {
  return fetchJSON(`/api/offsite/${domain}`, { method: "POST" });
}

/**
 * POST /api/offsite/{domain}/test — probe the domain's PRIMARY off-site repo
 * without modifying it: whether it is reachable and whether it is an initialised
 * restic repository. It says nothing about a domain's ADDITIONAL targets — use
 * testOffsiteTarget for those (issue #138).
 */
export function testOffsite(
  domain: OffsiteDomain
): Promise<OkEnvelope & { reachable?: boolean; initialized?: boolean }> {
  return fetchJSON(`/api/offsite/${domain}/test`, { method: "POST" });
}

/**
 * POST /api/offsite/targets/{id}/test — the same probe as testOffsite, against
 * ONE off-site target. An unknown id answers {ok:false} rather than falling back
 * to the primary, so a green verdict always belongs to the target you clicked.
 */
export function testOffsiteTarget(
  id: string
): Promise<OkEnvelope & { reachable?: boolean; initialized?: boolean }> {
  return fetchJSON(`/api/offsite/targets/${encodeURIComponent(id)}/test`, { method: "POST" });
}

/**
 * A one-time rest-server deployment recipe for a domain's append-only off-site
 * repo. The plaintext `password` is shown ONCE and never persisted server-side;
 * `htpasswd` is its bcrypt line for the far-side .htpasswd file. `dockerRun` and
 * `compose` are ready-to-paste recipes (with the echo pre-step + repo-URL hint).
 */
export interface DeploySnippetData {
  user: string;
  password: string;
  htpasswd: string;
  dockerRun: string;
  compose: string;
  /** The same recipe as an Unraid container template (XML), so the far side is
   *  something the Docker tab can EDIT rather than an orphan container ([601]). */
  unraid: string;
}

/**
 * GET /api/offsite/{domain}/deploy-snippet — generate a fresh rest-server
 * deployment recipe (docker run + compose + generated htpasswd credentials).
 * Nothing is stored server-side; the plaintext password lives only in this
 * response, so it must be saved by the user right away.
 */
export function deploySnippet(
  domain: OffsiteDomain
): Promise<OkEnvelope & { snippet?: DeploySnippetData }> {
  return fetchJSON(`/api/offsite/${domain}/deploy-snippet`);
}

/**
 * POST /api/offsite/{domain}/tamper-test — actively PROVE the far side refuses
 * deletes: side-effect-free authenticated DELETEs against provably non-existent
 * object IDs. `testable` is false for non-REST repos (rclone/S3/local can't be
 * probed this way); `protected` is true only when every probe was refused;
 * `detail` carries the scrubbed reason when not protected.
 */
export function tamperTest(
  domain: OffsiteDomain
): Promise<OkEnvelope & { testable?: boolean; protected?: boolean; detail?: string }> {
  return fetchJSON(`/api/offsite/${domain}/tamper-test`, { method: "POST" });
}

/** POST /api/offsite/targets/{id}/tamper-test: the same probe as tamperTest
 *  against one off-site target. The verdict is stored for that target and
 *  comes back as lastTamper on its storage location. An unknown id is a 404. */
export function tamperTestOffsiteTarget(
  id: string
): Promise<OkEnvelope & { testable?: boolean; protected?: boolean; detail?: string }> {
  return fetchJSON(`/api/offsite/targets/${encodeURIComponent(id)}/tamper-test`, { method: "POST" });
}

/** What moving a section's copy to another destination copies. `backups` is
 *  what the old place holds of the section, `pending` how many of them the new
 *  place lacks. `key` is the progress key the run reports under and is
 *  cancelled by. */
export interface SectionMove {
  domain: OffsiteDomain;
  targetId: string;
  from: string;
  to: string;
  backups: number;
  pending: number;
  key: string;
}

/** Why a move cannot be done: the section is there already, the destination
 *  has the section from before, entries back up straight to the old place,
 *  or a move of the section is running. */
export type SectionMoveRefusal = "move-same-place" | "move-section-there" | "move-direct-repo" | "move-running";

type SectionMoveAnswer = Omit<OkEnvelope, "code"> & { code?: SectionMoveRefusal; move?: SectionMove };

/** GET /api/offsite/targets/{id}/move?to=: what moving the section's copy to
 *  the destination `to` would copy. It lists both places. An unknown target or
 *  destination is a 404. */
export function previewSectionMove(targetId: string, to: string): Promise<SectionMoveAnswer> {
  return fetchJSON(`/api/offsite/targets/${encodeURIComponent(targetId)}/move?to=${encodeURIComponent(to)}`);
}

/** Where the own folders of some sections go: a storage location by its id,
 *  or a typed folder or address with the saved sign-in a remote one uses.
 *  copyOver copies the backups already made before the switch. */
export interface OwnFolderRequest {
  domains: OffsiteDomain[];
  location?: string;
  address?: string;
  credsRef?: string;
  copyOver: boolean;
  /** The sections that hold on to their current keep rule as their own. */
  keepRules?: OffsiteDomain[];
}

/** What moving one section's own folder does. `same` means it is there
 *  already. `copyAt` is the copy at the new place, which becomes the own
 *  folder. `backups` is what the old place holds, `pending` what of it the
 *  new place lacks. `key` is the progress key of a copy before the switch.
 *  `widerKeep` says the copy keeps backups the section's own rule would
 *  forget, so the section keeps by both from then on. `switchesOn` says the
 *  section's own folder is off and goes on, since its backups went straight
 *  to that copy. */
export interface OwnFolderStep {
  domain: OffsiteDomain;
  from: string;
  to: string;
  same: boolean;
  copyAt?: string;
  copies: string[] | null;
  backups: number;
  pending: number;
  key: string;
  widerKeep?: boolean;
  /** The rule the section ages by today, and the one from the switch on. */
  keep: RetentionKeep;
  keepThere: RetentionKeep;
  switchesOn?: boolean;
  /** The new place, no copy of the section, holds every backup already, and a
   *  move that copies them checks it before the switch. */
  verify?: boolean;
  /** The copy whose direct repository the section's default backs up to, past
   *  the own folder. The switch makes the own folder the home again. */
  writesTo?: string;
}

type OwnFolderAnswer = OkEnvelope & { steps?: OwnFolderStep[] };

/** POST /api/storage/own-folders/preview: what a move of own folders would do.
 *  It lists the old and the new places and writes nothing. */
export function previewOwnFolders(req: OwnFolderRequest): Promise<OwnFolderAnswer> {
  return fetchJSON("/api/storage/own-folders/preview", { method: "POST", body: JSON.stringify(req) });
}

/** POST /api/storage/own-folders: switches each section at once, or copies
 *  its backups first in the background when copyOver asks for it. */
export function moveOwnFolders(req: OwnFolderRequest): Promise<OwnFolderAnswer> {
  return fetchJSON("/api/storage/own-folders", { method: "POST", body: JSON.stringify(req) });
}

/** POST /api/offsite/targets/{id}/move: copies the section's backups to the
 *  destination `to` in the background and points the section there once the
 *  new place holds them all and passes its check. The old place is only read.
 *  A move started again goes on with what is missing. */
export function moveSection(targetId: string, to: string): Promise<SectionMoveAnswer & { started?: boolean }> {
  return fetchJSON(`/api/offsite/targets/${encodeURIComponent(targetId)}/move`, {
    method: "POST",
    body: JSON.stringify({ to }),
  });
}

// ---------------------------------------------------------------------------
// Remote primary repositories (issue #152)
//
// A domain's primary Backup Path (Settings.*Path, edited on the Storage tab
// via FolderBrowser) already accepts a raw restic remote URL and backs up to
// it directly — the mode switch next to each path field is purely a UI framing
// (Local shows the folder browser; Remote shows a URL field + this safety
// dialog) over the SAME `*Path` setting. What lives here is ONLY the safety
// settings a replication destination already gets (bandwidth limits, append-
// only/tamper-test protection, a growth-budget alarm), for when that path
// happens to be remote. Matches primaryRemoteView in
// internal/api/primary_remote.go exactly.
// ---------------------------------------------------------------------------

/** Domains whose primary backup path can be a remote repository. Identical to
 *  OffsiteDomain by definition: the same five domains carry both roles, and
 *  keeping them as two independent literal lists is exactly how "config" ended
 *  up missing from some copies and present in others (#176/#182). */
export type PrimaryRemoteDomain = OffsiteDomain;

export interface PrimaryRemoteConfig {
  /** Whether safety settings have ever been saved for this domain — false is
   *  the common/default case (a local primary, or a remote one nobody has
   *  opened the dialog for yet), not an error. */
  configured: boolean;
  /** The backup path AT THE TIME the settings were last saved (informational
   *  only — the live value is always Settings.*Path, never this field). */
  repo: string;
  immutable: boolean;
  limitUpload: number;
  limitDownload: number;
  growthBudgetGb: number;
  /** Which named credential set this path uses; "" means the shared ones.
   *  #182: an S3 primary path with its own keys had no way to say so, and
   *  primaryModeFor applies this to real backups, not only to the test. */
  credsRef: string;
}

/** The slowest and the fastest send rate, in KiB/s, the server measures a media
 *  server and an idle app against. */
export const MIN_TRAFFIC_KIB = 122;
export const MAX_TRAFFIC_KIB = 1220703;

/** The "Streaming first" card. Saved with mediaServersAuto, the media
 *  servers go back to being picked by image name. */
export interface StreamingSettings {
  enabled: boolean;
  mediaServers: string[];
  mediaServersAuto: boolean;
  thresholdKiB: number;
  limitKiB: number;
  holdMin: number;
}

/** A container the card offers as a media server. hostNetwork marks one whose
 *  traffic Docker cannot count. */
export interface MediaCandidate {
  name: string;
  image: string;
  hostNetwork: boolean;
}

/** GET /api/settings/streaming. `streaming` names the media server whose
 *  stream slows off-site copies right now, "" for none. */
export function getStreaming(): Promise<
  OkEnvelope & { settings?: StreamingSettings; candidates?: MediaCandidate[]; streaming?: string }
> {
  return fetchJSON("/api/settings/streaming");
}

/** PUT /api/settings/streaming */
export function setStreaming(v: StreamingSettings): Promise<OkEnvelope> {
  return fetchJSON("/api/settings/streaming", { method: "PUT", body: JSON.stringify(v) });
}

/** GET /api/settings/primary-remote/{domain} */
export function getPrimaryRemote(
  domain: PrimaryRemoteDomain
): Promise<OkEnvelope & { config?: PrimaryRemoteConfig }> {
  return fetchJSON(`/api/settings/primary-remote/${domain}`);
}

/**
 * PUT /api/settings/primary-remote/{domain} — save a domain's remote-primary
 * safety settings. Rejected (ok:false, with a reason) when the domain's
 * CURRENT backup path is not actually a remote repository — set the path
 * field to a remote URL first.
 */
export function setPrimaryRemote(
  domain: PrimaryRemoteDomain,
  patch: { immutable: boolean; limitUpload: number; limitDownload: number; growthBudgetGb: number; credsRef: string }
): Promise<OkEnvelope & { config?: PrimaryRemoteConfig }> {
  return fetchJSON(`/api/settings/primary-remote/${domain}`, {
    method: "PUT",
    body: JSON.stringify(patch),
  });
}

/** DELETE /api/settings/primary-remote/{domain} — clear the saved safety settings. */
export function deletePrimaryRemote(domain: PrimaryRemoteDomain): Promise<OkEnvelope> {
  return fetchJSON(`/api/settings/primary-remote/${domain}`, { method: "DELETE" });
}

/**
 * POST /api/settings/primary-remote/{domain}/test — probe the domain's
 * CURRENT (live) backup path: reachable / initialised, exactly like
 * testOffsite but for the primary path instead of an off-site destination.
 */
export function testPrimaryRemote(
  domain: PrimaryRemoteDomain
): Promise<OkEnvelope & { reachable?: boolean; initialized?: boolean }> {
  return fetchJSON(`/api/settings/primary-remote/${domain}/test`, { method: "POST" });
}

/**
 * POST /api/settings/primary-remote/{domain}/tamper-test — the same active
 * append-only probe tamperTest runs for an off-site destination, against a
 * domain's remote primary instead. Requires the safety settings to have been
 * saved first (with append-only on) — an unsaved config answers ok:false with
 * a "save first" reason rather than probing under a synthetic id.
 */
export function primaryRemoteTamperTest(
  domain: PrimaryRemoteDomain
): Promise<OkEnvelope & { testable?: boolean; protected?: boolean; detail?: string }> {
  return fetchJSON(`/api/settings/primary-remote/${domain}/tamper-test`, { method: "POST" });
}

/**
 * An off-site replication target row from the offsite_targets table (multi-off-site).
 * Matches OffsiteTargetView in internal/api/offsite_targets_crud.go exactly. Carries
 * NO secret fields: `credsRef` selects a stored credential set and `storageClass` is
 * an S3 class name. The PRIMARY target of a domain (sortOrder 0, synced from the
 * Settings off-site config) is edited through the existing single off-site editor;
 * ADDITIONAL targets (sortOrder > 0) are managed through the CRUD below.
 */
export interface OffsiteTarget {
  id: string;
  domain: string;
  name: string;
  repo: string;
  credsRef: string;
  /** S3 storage class ("" = provider default); one of the restore-readable tiers. */
  storageClass: string;
  /** Connections restic opens to it at once, 0 for restic's default. */
  connections: number;
  /** Append-only (immutable): BombVault never prunes/deletes this repo. */
  immutable: boolean;
  /** Per-target schedule is NOT exposed in the UI: every target of a domain
   *  replicates on that domain's off-site schedule. Round-tripped as-is. */
  schedule: string;
  retentionKeepLast: number;
  retentionKeepDaily: number;
  retentionKeepWeekly: number;
  retentionKeepMonthly: number;
  retentionKeepYearly: number;
  compression: Compression;
  limitUpload: number;
  limitDownload: number;
  growthBudgetGb: number;
  enabled: boolean;
  createdAt: number;
  /** Ordering within a domain; the primary is 0, additional targets are > 0. */
  sortOrder: number;
  /** The destination this target sits under, when it was derived from one. */
  destinationId?: string;
  provider?: string;
  /** The settings a derived target holds itself instead of taking them from
   *  its destination. Read-only: a save keeps what is stored, and
   *  updateOffsiteTarget's follow gives settings back. */
  own?: FollowedSetting[];
}

/** A setting a target derived from a destination takes from it unless it
 *  holds a value of its own. */
export type FollowedSetting = "retention" | "compression" | "limits" | "enabled";

/** A named repository (#204): a location written down once in Settings and then
 *  PICKED by individual containers, VMs and folder sets, instead of typed into
 *  each of them.
 *
 *  `repo` is the location AS STORED, never resolved - a resolved path can carry
 *  host detail the browser has no business knowing, and the picker only needs to
 *  identify the place. `inUse` is how many items point here; the interface uses
 *  it to explain why a repository cannot be deleted BEFORE the attempt. */
export interface NamedRepo {
  id: string;
  name: string;
  repo: string;
  credsRef: string;
  storageClass: string;
  connections: number;
  limitUpload: number;
  limitDownload: number;
  /** Append-only: nothing on this box may delete from it, so prune and snapshot
   *  delete refuse rather than repack it. */
  immutable: boolean;
  enabled: boolean;
  /** Counts as a site of its own for sites and 3-2-1 on the cards. Changes no
   *  copy. Always false on a direct repository. */
  offPremises: boolean;
  inUse: number;
  compression: Compression;
  /** The off-site target this is the direct repository of, "" for a plain one. */
  companionOf: string;
  /** The target a direct repository without a name of its own goes by. */
  directOf?: string;
  /** An import deleted its target, which leaves it a plain repository. */
  companionLost: boolean;
  /** The sections whose default backs up here, null when unknown. */
  defaultFor?: PlacementDomain[] | null;
}

/** restic's --compression mode. "auto" is restic's own default. */
export type Compression = "off" | "auto" | "max";

/** GET /api/repos — every named repository, in picker order. */
export function listRepos(): Promise<OkEnvelope & { repos?: NamedRepo[] }> {
  return fetchJSON("/api/repos");
}

/** POST /api/repos — create one (the id is minted server-side). */
export function createRepo(
  body: Partial<Omit<NamedRepo, "id" | "inUse" | "companionLost" | "defaultFor">>
): Promise<OkEnvelope & { repo?: NamedRepo }> {
  return fetchJSON("/api/repos", { method: "POST", body: JSON.stringify(body) });
}

/** PATCH /api/repos/{id} — change one. Only the fields sent are applied.
 *
 *  The LOCATION of a repository that is in use is refused: the backups already
 *  written stay where they are, so the next one would succeed into an empty
 *  repository, which looks exactly like a working backup. Name, limits and the
 *  on/off switch stay editable, because none of those move any data. The
 *  refusal carries the same `items`/`defaultDomains` the delete refusal below
 *  does, so the caller can name what is still pointed at this repository. */
export function updateRepo(
  id: string,
  body: Partial<Omit<NamedRepo, "id" | "inUse" | "companionOf" | "companionLost" | "defaultFor">>
): Promise<OkEnvelope & { repo?: NamedRepo; items?: number; defaultDomains?: PlacementDomain[] }> {
  return fetchJSON(`/api/repos/${encodeURIComponent(id)}`, {
    method: "PATCH",
    body: JSON.stringify(body),
  });
}

/** DELETE /api/repos/{id}: refused while anything still points here. */
export function deleteRepo(
  id: string
): Promise<OkEnvelope & { items?: number; defaultDomains?: PlacementDomain[]; target?: RefusalTarget }> {
  return fetchJSON(`/api/repos/${encodeURIComponent(id)}`, { method: "DELETE" });
}

/*
 * GET /api/offsite/targets?domain=<d> — the off-site targets for one domain in a
 * stable order (sortOrder, then createdAt). Omit `domain` to list every target.
 * An unknown domain answers HTTP 400.
 */
export function listOffsiteTargets(
  domain?: "containers" | "vms" | "flash" | "config" | "files" | "zfs"
): Promise<OkEnvelope & { targets?: OffsiteTarget[] }> {
  const qs = domain ? `?domain=${encodeURIComponent(domain)}` : "";
  return fetchJSON(`/api/offsite/targets${qs}`);
}

/** POST /api/offsite/targets: create a target. `alsoExclude` is the answer to
 *  the new-target question and goes along only when there is one. */
export function createOffsiteTarget(
  target: Omit<OffsiteTarget, "id" | "createdAt">,
  alsoExclude?: NewTargetExclusion
): Promise<OkEnvelope & { target?: OffsiteTarget }> {
  return fetchJSON("/api/offsite/targets", {
    method: "POST",
    body: JSON.stringify(alsoExclude ? { ...target, alsoExclude } : target),
  });
}

/** PUT /api/offsite/targets/{id} — replace a target (createdAt is preserved; unknown id → 404). */
export function updateOffsiteTarget(
  id: string,
  target: OffsiteTarget,
  alsoExclude?: NewTargetExclusion,
  /** Followed settings a derived target takes from its destination again,
   *  whatever the target carries for them. Without it the target keeps every
   *  one it is saved with another value for than the destination's. */
  follow?: FollowedSetting[]
): Promise<OkEnvelope & { target?: OffsiteTarget; warnings?: SaveWarning[] }> {
  return fetchJSON(`/api/offsite/targets/${encodeURIComponent(id)}`, {
    method: "PUT",
    body: JSON.stringify({ ...target, ...(alsoExclude ? { alsoExclude } : {}), ...(follow ? { follow } : {}) }),
  });
}

/** DELETE /api/offsite/targets/{id}: refused while its direct repository is in use. */
export function deleteOffsiteTarget(id: string): Promise<OkEnvelope & { use?: TargetUse }> {
  return fetchJSON(`/api/offsite/targets/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
}

/** Placement: which domains have it, and what the direct repository routes answer. */
export type PlacementDomain = "containers" | "vms" | "files";

export interface SaveWarning {
  code: "direct-retention-lowered" | "direct-append-only-off" | "direct-creds-kept";
  targetId: string;
  targetName: string;
  items: number;
}

export interface TargetUse {
  directRepoId: string;
  items: number;
  defaultDomains: PlacementDomain[];
}

export const PLACEMENT_DOMAINS: readonly PlacementDomain[] = ["containers", "vms", "files"];

export type SegmentId = "local" | "local-offsite" | "offsite-only";
export type HomeKind = "domain" | "domain-remote" | "local" | "remote" | "direct" | "missing" | "none";
export type SegmentLockReason = "no-target" | "own-credentials" | "at-target" | "home-fixed";
export type SegmentLocks = Partial<Record<SegmentId, SegmentLockReason>>;

export interface ItemRef {
  domain: PlacementDomain;
  /** The container name, the VM's libvirtName, or the file set's id. */
  key: string;
}

export type HomeChoice = { follow: true } | { repo: string };
export type CopiesChoice = { follow: true } | { skip: string[] };

export interface PlacementChange {
  home?: HomeChoice;
  copies?: CopiesChoice;
}

export interface DroppedTarget {
  targetId: string;
  name: string;
  /** Copies that stay at the target; null while its first listing runs. */
  copies: number | null;
  appendOnly: boolean;
}

export interface UploadEstimate {
  targetId: string;
  name: string;
  snapshots: number;
  uncheckable: string[];
}

export type PlanKind =
  | "home"
  | "stays-domain"
  | "default-home"
  | "decides-at-first-backup"
  | "paused"
  | "not-backed-up";

/** The result line's plan half: where an item's backups go and why. */
export interface PlacementPlan {
  kind: PlanKind;
  home: string;
  /** The target a direct home without a name of its own goes by. */
  homeDirectOf?: string;
  targets: string[];
  warn: boolean;
  reason: "" | "default-off" | "default-missing" | "default-none";
  noCopy: boolean;
}

export interface ObservedPlace {
  place: string;
  label: string;
  /** null for a home the list did not read. */
  count: number | null;
  latest: number;
  seenAt: number;
  stale: boolean;
  state: "counts" | "unreachable" | "unknown" | "old-copy" | "no-copy" | "off";
  since: number;
  counts: boolean;
}

export interface OlderCopies {
  targetId: string;
  name: string;
  count: number;
  seenAt: number;
  appendOnly: boolean;
}

/** The result line's observed half: where an item's backups actually are. */
export interface PlacementObserved {
  noBackup: boolean;
  places: ObservedPlace[];
  sites: number;
  tone: "ok" | "warn" | "unconfirmed";
  rule321: "met" | "one-copy" | "on-premises" | "unconfirmed";
  older: OlderCopies[];
}

/** Names the project folder when its copies differ from a member's own. */
export interface StackNote {
  project: string;
  home: string;
  targets: string[];
}

export interface PlacementView {
  segment: SegmentId | "";
  repo: string;
  repoLabel: string;
  /** The target a direct repository without a name of its own goes by. */
  repoDirectOf?: string;
  repoKind: HomeKind | "";
  /** The target a direct home is the direct repository of. */
  repoTarget?: string;
  repoOff: boolean;
  homeFollows: boolean;
  copiesFollow: boolean;
  skip: string[];
  locked: boolean;
  lockReason: "first-backup" | "";
  segmentLocks: SegmentLocks;
  paused: boolean;
  unreadable: boolean;
  plan?: PlacementPlan;
  observed?: PlacementObserved;
  stackNote?: StackNote;
}

export type PlacementPatchResponse = OkEnvelope & {
  dropped?: DroppedTarget[];
  placement?: PlacementView;
};

function itemPath(item: ItemRef): string {
  const key = encodeURIComponent(item.key);
  switch (item.domain) {
    case "containers":
      return `/api/containers/${key}`;
    case "vms":
      return `/api/vms/${key}`;
    case "files":
      return `/api/files/sets/${key}`;
  }
}

/** Writes an item's home and copies; the answer carries its new card view. */
export function setItemPlacement(item: ItemRef, change: PlacementChange): Promise<PlacementPatchResponse> {
  return fetchJSON(itemPath(item), { method: "PATCH", body: JSON.stringify(change) });
}

/** What a change would upload and leave behind, without writing it. */
export function previewItemPlacement(
  item: ItemRef,
  change: PlacementChange
): Promise<OkEnvelope & { added?: UploadEstimate[]; dropped?: DroppedTarget[] }> {
  return fetchJSON(
    `/api/items/${encodeURIComponent(item.domain)}/${encodeURIComponent(item.key)}/placement/preview`,
    { method: "POST", body: JSON.stringify(change) }
  );
}

export interface RemovalPreview {
  target: { id: string; name: string; appendOnly: boolean };
  /** The name the delete compares the typed text with: a VM's libvirt name, not its display name. */
  name: string;
  count: number;
  onlyThere: { id: string; time: string }[];
  homeUnreadable: boolean;
  homeLabel: string;
  /** The target a direct home without a name of its own goes by. */
  homeDirectOf?: string;
}

function removalPath(item: ItemRef, targetId: string): string {
  return `/api/items/${encodeURIComponent(item.domain)}/${encodeURIComponent(item.key)}/offsite/${encodeURIComponent(targetId)}/removal`;
}

/** What deleting one item's copies at one target would remove. */
export function getOffsiteRemoval(
  item: ItemRef,
  targetId: string
): Promise<OkEnvelope & Partial<RemovalPreview>> {
  return fetchJSON(removalPath(item, targetId));
}

/** Deletes them. `onlyThere` are the snapshots the preview listed as existing
 *  nowhere else; `typedName` is the preview's `name`, or "" when that list was
 *  empty. */
export function deleteAtTarget(
  item: ItemRef,
  targetId: string,
  onlyThere: string[],
  typedName: string
): Promise<OkEnvelope & { deleted?: number; preview?: RemovalPreview }> {
  return fetchKeyJSON(removalPath(item, targetId), {
    method: "DELETE",
    body: JSON.stringify({ onlyThere, typedName }),
  });
}

/** One place that holds backups of an item: its home ("local") or an off-site target. */
export interface PlaceOfItem {
  place: string;
  /** The target's name, or the home's repository name; "" for the section's own folder. */
  label: string;
  /** null where the place could not be read. */
  count: number | null;
  appendOnly: boolean;
  unreadable: boolean;
}

export interface EverywhereRemoval {
  /** The name the delete compares the typed text with. */
  name: string;
  places: PlaceOfItem[];
}

export interface PlaceResult {
  place: string;
  label: string;
  deleted: number;
  kept?: "append-only";
  error?: string;
}

function everywherePath(item: ItemRef): string {
  return `/api/items/${encodeURIComponent(item.domain)}/${encodeURIComponent(item.key)}/removal`;
}

/** Every place that holds backups of the item, with how many. */
export function getEverywhereRemoval(item: ItemRef): Promise<OkEnvelope & Partial<EverywhereRemoval>> {
  return fetchJSON(everywherePath(item));
}

/** Deletes the item's backups at every place in `places`, the list the window
 *  showed. A place it did not show refuses the whole removal with a fresh list. */
export function deleteEverywhere(
  item: ItemRef,
  typedName: string,
  places: string[]
): Promise<OkEnvelope & { results?: PlaceResult[]; preview?: EverywhereRemoval }> {
  return fetchKeyJSON(everywherePath(item), {
    method: "DELETE",
    body: JSON.stringify({ typedName, places }),
  });
}

export interface DefaultCounts {
  follow: number;
  own: number;
  open: number;
  chosenNoRun: number;
}

export interface DefaultRow {
  domain: PlacementDomain;
  exists: boolean;
  home: string;
  homeKind: HomeKind;
  /** The target a direct home is the direct repository of. */
  homeTarget?: string;
  homeOff: boolean;
  skip: string[];
  paused: boolean;
  confirmedAt: number;
  counts: DefaultCounts;
  unreadable: boolean;
}

export interface TargetImpact {
  targetId: string;
  name: string;
  items: number;
  snapshots: number;
  unknown: boolean;
  uncheckable: string[];
}

export interface DefaultImpact {
  dropped: TargetImpact[];
  added: TargetImpact[];
  openTakeHome: number;
  /** Entries kept at the old home that move along with a new one. */
  follow: number;
  /** The home and skip this impact was computed against, so a stale PUT can
   *  be told from one whose numbers just happen to match. */
  home: string;
  skip: string[];
}

export interface DefaultChange {
  home?: string;
  skip?: string[];
}

function defaultPath(domain: PlacementDomain, rest = ""): string {
  return `/api/placement/default/${encodeURIComponent(domain)}${rest}`;
}

export function listPlacementDefaults(): Promise<OkEnvelope & { defaults?: DefaultRow[] }> {
  return fetchJSON("/api/placement/defaults");
}

export function previewPlacementDefault(
  domain: PlacementDomain,
  change: DefaultChange
): Promise<OkEnvelope & { impact?: DefaultImpact }> {
  return fetchJSON(defaultPath(domain, "/preview"), { method: "POST", body: JSON.stringify(change) });
}

/** Writes a default. `expect` is the impact the question showed; code "stale"
 *  answers with the new one. Without it the server writes only a change that
 *  touches no storage location. */
export function putPlacementDefault(
  domain: PlacementDomain,
  change: DefaultChange,
  expect: DefaultImpact | undefined
): Promise<OkEnvelope & { default?: DefaultRow; impact?: DefaultImpact }> {
  return fetchJSON(defaultPath(domain), { method: "PUT", body: JSON.stringify({ ...change, expect }) });
}

export interface ApplyCandidate {
  key: string;
  label: string;
  losesHome: boolean;
  losesRule: boolean;
  uploads: UploadEstimate[];
}

export interface KeptItem {
  key: string;
  label: string;
  reason: "has-backups" | "unreadable" | "changed";
}

export function getApplyDefaultPreview(
  domain: PlacementDomain
): Promise<OkEnvelope & { reset?: ApplyCandidate[]; kept?: KeptItem[] }> {
  return fetchJSON(defaultPath(domain, "/apply"));
}

export function applyPlacementDefault(
  domain: PlacementDomain,
  keys: string[]
): Promise<OkEnvelope & { reset?: string[]; kept?: KeptItem[] }> {
  return fetchJSON(defaultPath(domain, "/apply"), { method: "POST", body: JSON.stringify({ keys }) });
}

export interface ExcludedItem {
  identity: string;
  skip: string[];
}

export interface TargetPreview {
  items: number;
  formerlyExcluded: ExcludedItem[];
  defaultExcludes: boolean;
  snapshots: number;
  /** An upper bound from the last measurement; null when a source has none. */
  bytes: number | null;
  unreadable: string[];
  /** How many of snapshots a moved target's new location holds already; null
   *  when the target is not moving or the location could not be listed. */
  held: number | null;
}

export interface TargetPreviewRow {
  targetId: string;
  name: string;
  preview: TargetPreview;
}

export interface UnmatchedName {
  identity: string;
  snapshots: number;
}

export function getConfirmPreview(
  domain: PlacementDomain
): Promise<OkEnvelope & { paused?: boolean; targets?: TargetPreviewRow[]; unmatched?: UnmatchedName[] }> {
  return fetchJSON(defaultPath(domain, "/confirm"));
}

export function confirmPlacementDefault(domain: PlacementDomain, exclude: string[]): Promise<OkEnvelope> {
  return fetchJSON(defaultPath(domain, "/confirm"), { method: "POST", body: JSON.stringify({ exclude }) });
}

export interface HomeOption {
  id: string;
  name: string;
  location: string;
  kind: "domain" | "domain-remote" | "local";
  scheme: string;
}

export interface TargetOption {
  id: string;
  name: string;
  enabled: boolean;
  primary: boolean;
  appendOnly: boolean;
  hint: "" | "creds-differ";
}

export interface SendToOption {
  kind: "direct" | "remote";
  /** "" while the direct repository does not exist yet. */
  repoId: string;
  targetId: string;
  name: string;
  location: string;
}

export interface PlacementOptions {
  domain: PlacementDomain;
  unreadable: boolean;
  paused: boolean;
  homes: HomeOption[];
  targets: TargetOption[];
  sendTo: SendToOption[];
  segmentLocks: SegmentLocks;
  default: DefaultRow;
}

export function getPlacementOptions(domain: PlacementDomain): Promise<OkEnvelope & { options?: PlacementOptions }> {
  return fetchJSON(`/api/placement/options?domain=${encodeURIComponent(domain)}`);
}

/** What a location becomes once the question about it is answered: the
 *  domain's off-site field or a target. The preview then refuses, with
 *  saveRefused, what that save would refuse. */
export type NewLocationKind = "field" | "target";

export function getNewTargetPreview(
  domain: PlacementDomain,
  repo: string,
  targetId?: string,
  as?: NewLocationKind
): Promise<OkEnvelope & { preview?: TargetPreview; saveRefused?: boolean; at?: string }> {
  const target = targetId ? `&target=${encodeURIComponent(targetId)}` : "";
  const kind = as ? `&as=${as}` : "";
  return fetchJSON(
    `/api/placement/new-target-preview?domain=${encodeURIComponent(domain)}&repo=${encodeURIComponent(repo)}${target}${kind}`
  );
}

export interface NewTargetExclusion {
  identities: string[];
  default: boolean;
}

/** Either targetId or field, never both: field means the row the off-site field edits. */
export interface PlacementExcludeBody {
  domain: PlacementDomain;
  targetId?: string;
  field?: boolean;
  identities: string[];
  default: boolean;
}

export function excludeFromTarget(body: PlacementExcludeBody): Promise<OkEnvelope> {
  return fetchJSON("/api/placement/exclude", { method: "POST", body: JSON.stringify(body) });
}

export interface NewTargetPreview {
  id: string;
  domain: PlacementDomain;
  name: string;
  preview: TargetPreview;
}

export interface DirectSuggestion {
  location: string;
}

export interface DirectRepoFinding {
  repoId: string;
  name: string;
  targets: { id: string; name: string }[];
}

export function getDirectRepo(
  targetId: string
): Promise<OkEnvelope & { repo?: NamedRepo | null; suggestion?: DirectSuggestion }> {
  return fetchJSON(`/api/offsite/targets/${encodeURIComponent(targetId)}/direct`);
}

/** Probes a place for a direct repository with the target's credentials; creates nothing. */
export function testDirectLocation(
  targetId: string,
  location: string
): Promise<OkEnvelope & { reachable?: boolean; initialized?: boolean }> {
  return fetchJSON(`/api/offsite/targets/${encodeURIComponent(targetId)}/direct/test`, {
    method: "POST",
    body: JSON.stringify({ location }),
  });
}

/** An empty name leaves the naming to the server, which calls it "<target> direct". */
export function createDirectRepo(
  targetId: string,
  name: string,
  location: string
): Promise<OkEnvelope & { repo?: NamedRepo }> {
  return fetchJSON("/api/repos", {
    method: "POST",
    body: JSON.stringify({ name, repo: location, companionOf: targetId }),
  });
}

export function connectRepo(repoId: string, targetId: string): Promise<OkEnvelope & { repo?: NamedRepo }> {
  return fetchJSON(`/api/repos/${encodeURIComponent(repoId)}/connect`, {
    method: "POST",
    body: JSON.stringify({ targetId }),
  });
}

/** The off-site target a refusal sends the operator to. */
export interface RefusalTarget {
  id: string;
  name: string;
}

/** The kinds of entry with a timeline. key is a container or VM name, the id
 *  of a folder set or ZFS entry, and the domain itself for flash and config. A
 *  ZFS row is one run: its key is the run's stamp and each mark lists the
 *  snapshots of every dataset the run wrote. */
export type TimelineDomain = PlacementDomain | "flash" | "config" | "zfs";

export interface TimelinePlace {
  place: string;
  label: string;
  /** The target a direct home without a name of its own goes by. */
  directOf?: string;
  kind: "home" | "target" | "earlier";
  remote: boolean;
  enabled: boolean;
  appendOnly: boolean;
  state: "read" | "unchecked" | "unreadable";
  error?: string;
  /** "snapshot-damaged" when one damaged snapshot keeps the place from being listed. */
  code?: string;
  /** The damaged snapshot, with that code. */
  snapshotId?: string;
}

export interface TimelineMark {
  place: string;
  snapshotIds: string[];
  tags: string[];
  incomplete?: boolean;
}

export interface TimelineRow {
  key: string;
  time: string;
  /** Bytes restic read for the backup, before deduplication and compression:
   *  what its run measured, else what restic 0.17 or later recorded on the
   *  snapshots. Absent where neither exists, and for a VM or ZFS run of which
   *  no place read holds every disk or dataset. */
  size?: number;
  places: TimelineMark[];
  /** The app whose own backup the row is. It goes back to the app as a file
   *  rather than through a restore of the container, once the app allows
   *  that, which giveBack says. */
  appExport?: { app: string; name: string; giveBack?: boolean };
}

export interface PlaceDelete {
  place: string;
  label: string;
  directOf?: string;
  snapshotIds: string[];
}

export interface OtherPlace {
  place: string;
  label: string;
  directOf?: string;
  state: "holds" | "missing" | "unreadable" | "append-only";
}

function timelinePath(domain: TimelineDomain, key: string): string {
  return `/api/items/${encodeURIComponent(domain)}/${encodeURIComponent(key)}/timeline`;
}

/** An item's backups over all its places; remote places come back unchecked. */
export function getTimeline(
  domain: TimelineDomain,
  key: string
): Promise<OkEnvelope & { places?: TimelinePlace[]; rows?: TimelineRow[] }> {
  return fetchJSON(timelinePath(domain, key));
}

/** Reads one place; its rows carry only that place's marks. */
export function getTimelinePlace(
  domain: TimelineDomain,
  key: string,
  place: string
): Promise<OkEnvelope & { place?: TimelinePlace; rows?: TimelineRow[] }> {
  return fetchJSON(`${timelinePath(domain, key)}?place=${encodeURIComponent(place)}`);
}

/** What deleting a backup at these places takes, with every other place listed
 *  live. No places means every place of the row. */
export function getTimelineDeletePreview(
  domain: TimelineDomain,
  key: string,
  rowKey: string,
  places?: string[]
): Promise<OkEnvelope & { delete?: PlaceDelete[]; others?: OtherPlace[] }> {
  const query = (places ?? []).map((p) => `place=${encodeURIComponent(p)}`).join("&");
  return fetchJSON(`${timelinePath(domain, key)}/${encodeURIComponent(rowKey)}/delete${query ? `?${query}` : ""}`);
}

export function deleteTimelineRow(
  domain: TimelineDomain,
  key: string,
  rowKey: string,
  places: PlaceDelete[]
): Promise<OkEnvelope & { deleted?: PlaceDelete[]; skipped?: OtherPlace[] }> {
  return fetchKeyJSON(`${timelinePath(domain, key)}/${encodeURIComponent(rowKey)}`, {
    method: "DELETE",
    body: JSON.stringify({ places }),
  });
}

function backupPath(domain: TimelineDomain, key: string): string {
  return `/api/items/${encodeURIComponent(domain)}/${encodeURIComponent(key)}`;
}

/** Adds tags to one backup of an entry and removes others in the same step.
 *  restic writes the backup anew under another id; the key of its timeline row
 *  stays. A ZFS run is tagged on every dataset it wrote. */
export function tagBackup(
  domain: TimelineDomain,
  key: string,
  snapshotId: string,
  tags: string[],
  remove: string[] = [],
  source?: string
): Promise<OkEnvelope> {
  return fetchJSON(`${backupPath(domain, key)}/tag${srcParam(source)}`, {
    method: "POST",
    body: JSON.stringify({ snapshotId, tags, remove }),
  });
}

/** One path that differs between two backups. part names the dataset of a ZFS
 *  run or the zvol disk of a VM it lies in. modifier is "+" for added, "-" for
 *  removed, and a combination of "M", "T" and "U" for a path in both. */
export interface BackupChange {
  part?: string;
  path: string;
  modifier: string;
}

/** What changed from one backup of an entry to a later one. changes holds at
 *  most 500 paths and truncated says more exist; the totals count all of them.
 *  onlyBefore and onlyAfter name datasets or disks one of the two backups lacks.
 *  disks marks a VM: the paths are disk images, a changed-block backup counts
 *  segments where others count files, and only the bytes say how much of the
 *  disks differs. */
export interface BackupDiff extends SnapshotDiff {
  changes: BackupChange[];
  truncated?: boolean;
  onlyBefore?: string[];
  onlyAfter?: string[];
  disks?: boolean;
}

/** Compares two backups of an entry. from and to are snapshot ids of the same
 *  source; for a ZFS run any of its datasets' ids names the run. */
export function diffBackups(
  domain: TimelineDomain,
  key: string,
  from: string,
  to: string,
  source?: string
): Promise<OkEnvelope & { diff?: BackupDiff }> {
  const qs = `?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}${srcParam(source, "&")}`;
  return fetchJSON(`${backupPath(domain, key)}/diff${qs}`);
}

/** What to export of an entry's stored backups. tar and zip write the backup
 *  snapshotId names as archives; repository copies it, or with no snapshotId
 *  every backup of the entry, into a restic repository of its own. folder lies
 *  below the host mount; empty is the export folder beside the repositories. */
export interface ExportRequest {
  form: "tar" | "zip" | "repository";
  snapshotId?: string;
  folder?: string;
}

/** The folder on the host and the files an export writes. A ZFS run gives one
 *  archive per dataset and a VM run one more file per zvol disk; the repository
 *  form names its folder, which has to be absent or empty. */
export interface ExportPreview {
  folder: string;
  files: string[];
  /** Files of the same name the export overwrites. */
  replaces: string[];
  /** How many backups the repository form copies. */
  backups?: number;
  /** What the archives hold before compression, absent when not known. */
  bytes?: number;
  /** "age": archives sealed for the export recipients of the settings.
   *  "signin": archives locked with the password of the sign-in, with the key
   *  file for it beside them. "password": a repository that opens with this
   *  instance's restic password, which the recovery kit shows. "none": plain
   *  archives, or a repository without a password because encryption is off. */
  encryption: "age" | "signin" | "password" | "none";
  /** The archive of a changed-block VM backup: each disk as numbered segment
   *  files, which give the image when joined in order, beside their manifest. */
  segments?: boolean;
  /** The progress key of the running export, also what cancels it. */
  key: string;
}

/** Names the folder and the files an export would write, and writes nothing. */
export function previewBackupExport(
  domain: TimelineDomain,
  key: string,
  request: ExportRequest,
  source?: string
): Promise<OkEnvelope & { export?: ExportPreview }> {
  return fetchJSON(`${backupPath(domain, key)}/export/preview${srcParam(source)}`, {
    method: "POST",
    body: JSON.stringify(request),
  });
}

/** Starts an export on the server. It runs as a run of kind "export" on the
 *  entry and reports progress under the preview's key: a percentage for a tar
 *  and a repository, bytes for a zip. */
export function exportBackup(
  domain: TimelineDomain,
  key: string,
  request: ExportRequest,
  source?: string
): Promise<OkEnvelope & { started?: boolean; export?: ExportPreview }> {
  return fetchJSON(`${backupPath(domain, key)}/export${srcParam(source)}`, {
    method: "POST",
    body: JSON.stringify(request),
  });
}

/** Whether a compose project's folder has a snapshot at a source. */
export function getStackDir(project: string, source: string): Promise<OkEnvelope & { found?: boolean; time?: string }> {
  return fetchJSON(`/api/stacks/${encodeURIComponent(project)}/dir${srcParam(source)}`);
}

/** DELETE /api/snapshots/{domain}/{id} — forget a single snapshot. */
export function deleteSnapshot(
  domain: "containers" | "vms" | "flash" | "config" | "files" | "zfs",
  id: string,
  source?: string
): Promise<OkEnvelope> {
  return fetchKeyJSON(`/api/snapshots/${domain}/${encodeURIComponent(id)}${srcParam(source)}`, { method: "DELETE" });
}

/** GET /api/rclone: the names of the configured rclone remotes and what uses
 *  each of them. */
export function getRclone(): Promise<OkEnvelope & { remotes?: string[]; usedBy?: Record<string, { id: string; name: string }[]> }> {
  return fetchJSON("/api/rclone");
}

/** DELETE /api/rclone/{name}: deletes a remote nothing uses. */
export function removeRcloneRemote(name: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/rclone/${encodeURIComponent(name)}`, { method: "DELETE" });
}

/** One setting of an rclone remote. `hidden` means the config holds a value
 *  the server keeps to itself: a secret, or a setting it cannot tell from one. */
export interface RcloneOption {
  name: string;
  value?: string;
  hidden?: boolean;
}

/** One remote of the rclone config: its section without the secrets. */
export interface RcloneSection {
  name: string;
  type: string;
  options: RcloneOption[];
}

/** GET /api/rclone, read for the sections of the config. A location at
 *  "rclone:<name>:<path>" uses the section called <name>. */
export function getRcloneSections(): Promise<OkEnvelope & { sections?: RcloneSection[] }> {
  return fetchJSON("/api/rclone");
}

/** POST /api/rclone — store the rclone config (encrypted). Empty conf clears it. */
export function setRclone(conf: string): Promise<OkEnvelope> {
  return fetchJSON("/api/rclone", {
    method: "POST",
    body: JSON.stringify({ conf }),
  });
}

/** Re-run the host-integration probes fresh (the "Host Integration Check" button). */
export function runSpike(): Promise<SpikeResponse> {
  return fetchJSON("/api/spike", { method: "POST" });
}

/** Return the cached host-integration result (warmed at container startup) for an instant view. */
export function getSpike(): Promise<SpikeResponse> {
  return fetchJSON("/api/spike");
}

/** The newest runs. `run` adds that one run when it is older than the rest. */
/** One row of a folder in a size breakdown. open marks a folder that can
 *  be opened in turn. */
export interface BreakdownEntry {
  name: string;
  dir?: boolean;
  size: number;
  files: number;
  added: number;
  open?: boolean;
}

/** One folder of an item's newest backup. size is what its files take before
 *  deduplication and compression, added what the latest backup brought in
 *  new or changed; first means there was no earlier backup. */
export interface SizeBreakdown {
  state: "ready" | "running" | "failed" | "none";
  error?: string;
  snapshot?: string;
  time?: string;
  first?: boolean;
  partial?: boolean;
  root?: string;
  path: string;
  size: number;
  files: number;
  added: number;
  children: BreakdownEntry[];
  other?: { count: number; size: number; files: number; added: number };
}

export type BreakdownDomain = "containers" | "vms" | "files" | "flash" | "config" | "zfs";

/** GET /api/breakdown: the size by folder of an item's newest backup. item is
 *  a container or VM name, the id of a folder set or ZFS entry, and empty for
 *  flash and config. A ZFS breakdown is one tree over every dataset of the
 *  newest run, and its snapshot is the run's stamp. The first call starts the
 *  work and answers with state "running". */
export function getSizeBreakdown(
  domain: BreakdownDomain,
  item: string,
  path: string,
  retry = false
): Promise<{ ok: boolean; error?: string; breakdown?: SizeBreakdown }> {
  const q = new URLSearchParams({ domain, item, path });
  if (retry) q.set("retry", "1");
  return fetchJSON(`/api/breakdown?${q.toString()}`);
}

export function listRuns(run?: string): Promise<ListRunsResponse> {
  return fetchJSON(run ? `/api/runs?run=${encodeURIComponent(run)}` : "/api/runs");
}

/** The kinds of GET /api/items. `Run.domain` names a run's item by the same
 *  words. */
export type BackupItemKind = "container" | "vm" | "files" | "zfs" | "flash" | "config";

/** One run in the strip of a BackupItem. */
export interface BackupItemRun {
  id: string;
  /** What ran: "backup", "import" or "restore". */
  kind: string;
  status: string;
  startedAt: number;
  /** What a successful run recorded beside its success. */
  note?: string;
}

/** A row from GET /api/items: a container, a VM, a folder set, a ZFS item, or
 *  the single flash or configuration backup. */
export interface BackupItem {
  kind: BackupItemKind;
  /** What the routes of the kind take: the container name, the libvirt name,
   *  the id of a folder set or ZFS item, "flash" or "config". */
  key: string;
  /** The name to show. Flash and config carry their key here and the page
   *  words them. */
  name: string;
  /** False once the item is taken out of the schedule. */
  included: boolean;
  /** True while the item's own schedule is "off". */
  paused: boolean;
  effectiveSchedule: EffectiveSchedule;
  /** Unix seconds of the last successful backup, 0 for none. */
  lastBackup: number;
  /** Folder sets in the desktop app without a backup from this computer: the
   *  newest one a storage location holds, in Unix seconds, and which second
   *  location that is. Without a place it lies in a repository on this computer. */
  heldBackup?: { at: number; place?: string };
  /** Status of the last finished backup, "" for none. */
  lastRunStatus: string;
  /** Why that backup failed, as its run recorded it. Absent unless it did. */
  lastRunError?: string;
  /** The kind of that failure, when the server knows it. */
  lastRunErrorCode?: string;
  /** What the newest measured backup read, null before the first. */
  sourceBytes: number | null;
  /** Containers and VMs: what Docker or libvirt reports. Absent when the host
   *  was not asked or did not answer. */
  state?: string;
  /** Containers and VMs: false for an entry whose container or VM is gone
   *  from the host. Absent like `state`. */
  installed?: boolean;
  /** True for BombVault's own container, which cannot back itself up. */
  self?: boolean;
  /** Containers: the container this one is a copy of, when a restore created
   *  it next to that one. Such a copy is no open task until it has an entry. */
  restoredFrom?: string;
  /** True while the kind is switched off in the settings. Flash and config
   *  are not listed at all then. */
  kindDisabled?: boolean;
  /** Folder sets in the desktop app: the program whose folder it is, such as
   *  "firefox". Absent for any other folder. */
  program?: string;
  /** Containers: the address, the image and the compose project. A container
   *  that is gone has no address and names the image and project of its
   *  stored definition. */
  ip?: string;
  image?: string;
  stack?: string;
  /** Live containers recognised as a database server, as on a Container. */
  dbTier?: Container["dbTier"];
  dbDumpOff?: boolean;
  dbDumpLabelOff?: boolean;
  dbDumpsGlobalOff?: boolean;
  dbDataCoverage?: DbDataCoverage;
  /** What GET /api/coverage holds against a database whose dumps are
   *  missing: its last dump failed, or dumps are off while nothing else
   *  copies it consistently. */
  dbDumpGap?: "db-dump-failing" | "db-dump-only-copy-off";
  /** ZFS items: the datasets of the tree the last run could not read, which
   *  GET /api/coverage lists as unprotected. */
  zfsMembersSkipped?: string[];
  /** Containers and VMs: the names the entry had before, oldest link first. */
  formerNames?: string[];
  /** Live containers: how they differ from their last good backup. */
  changedSinceBackup?: ContainerChange[];
  /** Live containers and VMs without a backup of their own: the not-installed
   *  entry they look renamed from, and the code of what gave it away. */
  renameFrom?: string;
  renameReason?: string;
  /** True while the person does not want the item backed up and no schedule
   *  reaches it. Such an item is not something that needs the person. */
  backupDeclined?: boolean;
  /** True while the item's next backup goes where its section sends new
   *  backups and the section has every storage location switched off. */
  noPlace?: boolean;
  /** ZFS items that replicate: when the replica last succeeded and what its
   *  newest run did ("success", "failed", "running", "cancelled", "" before
   *  the first). `code` is the reason a failed one gave. `only` is set while
   *  the replica is all the item gets, because its section has no place for
   *  a backup. */
  replica?: { lastAt: number; lastStatus: string; code?: string; only?: boolean };
  /** Containers: the backup that waits while the app is busy. */
  deferral?: DeferredBackup;
  /** Containers: the newest backup gave up because the app stayed busy for
   *  its whole wait, which GET /api/coverage lists as unprotected. */
  deferralGaveUp?: boolean;
  /** The newest fourteen backups, imports and restores, newest first. */
  runs: BackupItemRun[];
}

export interface ListItemsResponse {
  ok: boolean;
  items: BackupItem[];
  /** Kinds whose host did not answer. Their rows are the stored entries
   *  alone, so a container or VM BombVault has no entry for is missing. */
  unlisted: BackupItemKind[];
  error?: string;
}

/** GET /api/items: every item of every kind in one list. */
export function listItems(): Promise<ListItemsResponse> {
  return fetchJSON("/api/items");
}

export interface BackupItemResponse {
  ok: boolean;
  item?: BackupItem;
  error?: string;
}

/** GET /api/items/{kind}/{key}: the row listItems has for one item. An item
 *  nobody knows rejects with an ApiError of status 404; a load that failed
 *  resolves with `ok: false`. */
export function getBackupItem(kind: BackupItemKind, key: string): Promise<BackupItemResponse> {
  return fetchJSON(`/api/items/${encodeURIComponent(kind)}/${encodeURIComponent(key)}`);
}

/** PUT /api/items/{kind}/{key}/declined: says not to back an item up, or takes
 *  that back. Only an item no schedule reaches can be declined, anything else
 *  is refused with the code "scheduled". A schedule or a successful backup
 *  ends it. Resolves with the item's row. */
export function setBackupDeclined(
  kind: BackupItemKind,
  key: string,
  declined: boolean
): Promise<BackupItemResponse & { code?: "scheduled" }> {
  return fetchJSON(`/api/items/${encodeURIComponent(kind)}/${encodeURIComponent(key)}/declined`, {
    method: "PUT",
    body: JSON.stringify({ declined }),
  });
}

/** PUT /api/items/{kind}/{key}/included: takes an item into the schedule or
 *  out of it and changes nothing else of it, which a paired phone may do too.
 *  Resolves with the item's row. */
export function setEntryIncluded(kind: BackupItemKind, key: string, included: boolean): Promise<BackupItemResponse> {
  return fetchJSON(`/api/items/${encodeURIComponent(kind)}/${encodeURIComponent(key)}/included`, {
    method: "PUT",
    body: JSON.stringify({ included }),
  });
}

/** GET /api/runs for one item of GET /api/items: its runs of every kind,
 *  newest first, at most `limit` of them (500 without one). */
export function listItemRuns(kind: BackupItemKind, key: string, limit?: number): Promise<ListRunsResponse> {
  const q = new URLSearchParams({ itemKind: kind, itemKey: key });
  if (limit !== undefined) q.set("limit", String(limit));
  return fetchJSON(`/api/runs?${q.toString()}`);
}

/**
 * POST /api/runs/ack — mark failed runs as acknowledged so they drop out of the
 * dashboard error count (#126). Pass `all: true` to acknowledge every
 * unacknowledged failed run, or `ids` for a specific group. Returns the number
 * of runs actually acknowledged.
 */
export function ackRuns(body: { ids?: string[]; all?: boolean }): Promise<{ ok: boolean; count?: number }> {
  return fetchJSON("/api/runs/ack", { method: "POST", body: JSON.stringify(body) });
}

/** POST /api/runs/ack for failed off-site copies, named by the target they
 *  failed at (`targetId` of a location's section). A copy that fails
 *  afterwards counts again. Returns how many failed copies it acknowledged. */
export function ackFailedCopies(targetIds: string[]): Promise<{ ok: boolean; count?: number }> {
  return fetchJSON("/api/runs/ack", { method: "POST", body: JSON.stringify({ copyTargets: targetIds }) });
}

/** GET /api/status — per-domain RPO (protection) status for the dashboard. */
export function getStatus(): Promise<StatusResponse> {
  return fetchJSON("/api/status");
}

/** GET /api/history?days=N — per-day backup outcomes for the health heatmap. */
export function getHistory(days?: number): Promise<HistoryResponse> {
  const qs = days ? `?days=${days}` : "";
  return fetchJSON(`/api/history${qs}`);
}

/** One upcoming scheduled fire, from GET /api/schedule/next. */
export interface ScheduleNext {
  job: string;
  domain: string;
  next: string; // RFC3339
}

/**
 * GET /api/schedule/next — the next fire time for every currently registered
 * schedule entry, soonest first — the dashboard activity log's "up next" line.
 * Like every other GET endpoint the response is wrapped in the standard
 * `{ok,...}` envelope (here under `runs`); this unwraps it and hands back a
 * plain array, since callers here just want the list. A graceful `ok:false`
 * (not expected for this read-only endpoint) resolves to an empty array
 * rather than throwing.
 */
export async function getScheduleNext(): Promise<ScheduleNext[]> {
  const res = await fetchJSON<{ ok: boolean; runs?: ScheduleNext[]; error?: string }>(
    "/api/schedule/next"
  );
  return res.ok ? (res.runs ?? []) : [];
}

/** Why an app counts as busy: the traffic.Busy constants of the backend. */
export type IdleReason = "streaming" | "cpu" | "network" | "measuring";

/** A scheduled backup held back until its app is idle. since and deadline are
 *  Unix seconds; the backup starts at the deadline if the app is still busy. */
export interface IdleWait {
  domain: string;
  name: string;
  /** The compose project whose members wait together; absent for a container
   *  that waits alone. busy names the member whose app holds the wait. */
  stack?: string;
  busy: string;
  reason: IdleReason;
  since: number;
  deadline: number;
}

/** GET /api/schedule/waiting */
export async function getScheduleWaiting(): Promise<IdleWait[]> {
  const res = await fetchJSON<{ ok: boolean; waiting?: IdleWait[] }>("/api/schedule/waiting");
  return res.ok ? (res.waiting ?? []) : [];
}

/** When an app that is no media server counts as idle: CPU below cpuPct
 *  percent of a core and traffic below netKiB, for quietMin minutes. */
export interface IdleSettings {
  cpuPct: number;
  netKiB: number;
  quietMin: number;
}

/** GET /api/settings/idle */
export function getIdle(): Promise<OkEnvelope & { settings?: IdleSettings }> {
  return fetchJSON("/api/settings/idle");
}

/** PUT /api/settings/idle */
export function setIdle(v: IdleSettings): Promise<OkEnvelope> {
  return fetchJSON("/api/settings/idle", { method: "PUT", body: JSON.stringify(v) });
}

/**
 * One repository-size sample for a domain at a point in time.
 * `rawSize` is the physical (deduplicated + compressed) repo size, `restoreSize`
 * the logical bytes those snapshots would restore to, `snapshots` the count.
 */
export interface RepoStat {
  domain: string;
  source: string;
  at: number; // unix seconds
  rawSize: number;
  restoreSize: number;
  snapshots: number;
}

/**
 * Storage forecast riding the /api/stats response (backend contract:
 * internal/api/forecast.go). Every field is optional — absent means "unknown":
 * `growthBytesPerWeek` is the repo's growth slope over the trailing ~4 weeks of
 * size samples (negative when the repo shrank), `freeBytes` the free space on
 * the volume the LOCAL repo lives on, and `weeksToFull` (one decimal) is only
 * present when growth is known AND positive AND freeBytes is known — a flat or
 * shrinking repo never "fills" the disk. The whole object is null/absent when
 * nothing could be determined.
 */
export interface StorageForecast {
  growthBytesPerWeek?: number;
  freeBytes?: number;
  weeksToFull?: number;
  /** What measured freeBytes: statfs, smb, nfs, rclone or sftp. */
  capacitySource?: string;
  /** The backend cannot report its free space at all (S3, B2, REST). */
  capacityUnsupported?: boolean;
}

export interface StatsResponse {
  ok: boolean;
  stats?: RepoStat[];
  latest?: RepoStat | null;
  /** Growth + time-to-full projection for the storage card; null when unknown. */
  forecast?: StorageForecast | null;
  error?: string;
}

/** GET /api/stats?domain=&source=&limit= — repo-size history for the storage card. */
export function getStats(
  domain: string,
  source = "local",
  limit = 90
): Promise<StatsResponse> {
  const qs = `?domain=${encodeURIComponent(domain)}&source=${encodeURIComponent(source)}&limit=${limit}`;
  return fetchJSON(`/api/stats${qs}`);
}

/**
 * Lists the immediate subdirectories of <HostMountRoot>/<path>.
 * Pass an empty string (or omit) to list the mount root itself.
 */
export function browse(path: string = "", hidden: boolean = false): Promise<BrowseResponse> {
  const params = new URLSearchParams();
  if (path) params.set("path", path);
  // The server's additive opt-in (BROWSE-04): only the literal "1" turns hidden
  // entries on, and the parameter is left off entirely otherwise so the request
  // shape for every existing caller is unchanged.
  if (hidden) params.set("hidden", "1");
  const qs = params.toString();
  return fetchJSON(`/api/browse${qs ? `?${qs}` : ""}`);
}

/** Response from POST /api/browse/mkdir. */
export interface MkdirResponse {
  ok: boolean;
  /** The new folder's relative path from HostMountRoot, e.g. "appdata/plex". */
  path?: string;
  name?: string;
  error?: string;
}

/**
 * Create a new folder <name> inside the browsed directory <path> (both relative
 * to HostMountRoot). Returns the new folder's relative path so the picker can
 * navigate into it.
 */
export function createFolder(path: string, name: string): Promise<MkdirResponse> {
  return fetchJSON(`/api/browse/mkdir`, {
    method: "POST",
    body: JSON.stringify({ path, name }),
  });
}

// ---------------------------------------------------------------------------
// VM API types — match VMView in internal/api/service.go exactly
// ---------------------------------------------------------------------------

/** A VM row from GET /api/vms */
export interface VM {
  /** DISPLAY-ONLY. On TrueNAS this is the resolved friendly name, not the raw
   *  libvirt domain name — never send this back on an action call (backup,
   *  restore, snapshots, forget, method, include, scheduleCadence,
   *  backup-order, DR-drill-target). Use libvirtName for all of those. */
  name: string;
  /** The raw libvirt domain name — the ONLY identifier every /api/vms/{name}/...
   *  route accepts (see vmNameParam, internal/api/handlers.go: it takes the
   *  path segment literally, with zero resolution). Equal to `name` on every
   *  platform except TrueNAS, where `name` is instead a display-only friendly
   *  name. Every action call site must use this field, never `name`. */
  libvirtName: string;
  state: string;
  /** Backup method — currently always "graceful". */
  method: string;
  includeInSchedule: boolean;
  lastBackup: number | null;
  lastBackupStarted: number | null;
  /** Optional per-item schedule override (#121): a cadence string that overrides
   *  the VMs domain schedule for this VM. "" means it follows the domain schedule. */
  scheduleCadence?: string;
  /** Where the backups go and where they are copied, as the card shows it. */
  placement: PlacementView;
  /** The libvirt name of the not-installed entry this VM looks like it was
   *  renamed from, or "". */
  renameFrom?: string;
  /** Why it looks that way: "libvirt-uuid". */
  renameReason?: string;
  /** The libvirt names this entry had before, oldest link first. */
  aliases?: string[];
  /** The former names of this entry that a live VM carries again, sorted. */
  aliasConflicts?: string[];
  /** Whether backups read only the blocks changed since the last one. */
  blockBackup?: boolean;
  /** How the last backup read the disks while blockBackup is on: "changed",
   *  "full" or "classic"; "" before the first run. */
  blockMode?: string;
  /** Why the last run was "full" or "classic", as a reason code. */
  blockReason?: string;
}

export interface ListVMsResponse {
  ok: boolean;
  vms: VM[];
}

// ---------------------------------------------------------------------------
// VM API functions
// ---------------------------------------------------------------------------

export function listVMs(): Promise<ListVMsResponse> {
  return fetchJSON("/api/vms");
}

/** GET /api/vms/{name}: getContainer for a VM, by its libvirt name. */
export function getVM(libvirtName: string): Promise<OkEnvelope & { vm?: VM; hostAnswered?: boolean }> {
  return fetchJSON(`/api/vms/${encodeURIComponent(libvirtName)}`);
}

/** Start a single VM backup. ASYNC — see backupNow. */
export function backupVMNow(name: string): Promise<BackupResponse> {
  return fetchJSON(`/api/vms/${encodeURIComponent(name)}/backup`, {
    method: "POST",
  });
}

/** POST /api/vms/backup-all: a batch backup of the named VMs that runs on the
 *  server, like backupAll. `names` are libvirt names. */
export function backupVMsAll(names: string[]): Promise<OkEnvelope & { started?: number }> {
  return fetchJSON("/api/vms/backup-all", {
    method: "POST",
    body: JSON.stringify({ names }),
  });
}

export function listVMSnapshots(name: string, source?: string): Promise<ListSnapshotsResponse> {
  return fetchJSON(`/api/vms/${encodeURIComponent(name)}/snapshots${srcParam(source)}`);
}

/** Start a VM restore, detached like restore; watch "vm:<name>" over SSE. With
 *  target "beside" the disks go into new folders next to the ones they live
 *  in, and libvirt is asked nothing. */
export function restoreVM(
  name: string,
  snapshotId: string,
  confirm: boolean,
  source?: string,
  leaveStopped?: boolean,
  opts?: RestoreOptions
): Promise<OkEnvelope & { started?: boolean }> {
  return fetchKeyJSON(`/api/vms/${encodeURIComponent(name)}/restore${srcParam(source)}`, {
    method: "POST",
    body: JSON.stringify({ snapshotId, confirm, leaveStopped, ...opts }),
  });
}

/**
 * PATCH /api/vms/{name} — set (or clear) this VM's per-item schedule override
 * (#121). Same grammar and semantics as setScheduleCadence: an empty string clears
 * the override so the VM falls back to the VMs domain schedule.
 */
export function setVMScheduleCadence(
  name: string,
  scheduleCadence: string
): Promise<OkEnvelope> {
  return fetchJSON(`/api/vms/${encodeURIComponent(name)}`, {
    method: "PATCH",
    body: JSON.stringify({ scheduleCadence }),
  });
}

/** setIncludeAll for the VMs: POST /api/vms/schedule-include. */
export function setVMIncludeAll(include: boolean): Promise<OkEnvelope> {
  return fetchJSON("/api/vms/schedule-include", {
    method: "POST",
    body: JSON.stringify({ include }),
  });
}

/** PATCH /api/vms/{name} — set the backup method ("graceful" | "live"). */
export function setVMMethod(name: string, method: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/vms/${encodeURIComponent(name)}`, {
    method: "PATCH",
    body: JSON.stringify({ method }),
  });
}

/** PATCH /api/vms/{name}: turns changed-block backups on or off. */
export function setVMBlockBackup(name: string, blockBackup: boolean): Promise<OkEnvelope> {
  return fetchJSON(`/api/vms/${encodeURIComponent(name)}`, {
    method: "PATCH",
    body: JSON.stringify({ blockBackup }),
  });
}

/** GET /api/vm/ssh — the libvirt SSH host + BombVault's public key to authorize. */
export function getVMSSH(): Promise<
  OkEnvelope & { host?: string; publicKey?: string }
> {
  return fetchJSON("/api/vm/ssh");
}

/** POST /api/vm/ssh/test: checks the host SSH link. ok with libvirt false
 *  means SSH works and only VM backups are blocked. */
export function testVMSSH(): Promise<OkEnvelope & { libvirt?: boolean; libvirtError?: string }> {
  return fetchJSON("/api/vm/ssh/test", { method: "POST" });
}

// ---------------------------------------------------------------------------
// Flash API (singleton domain — the Unraid USB)
// ---------------------------------------------------------------------------

/**
 * POST /api/flash/backup — start a backup of the whole Unraid flash (/boot).
 * ASYNC — see backupNow.
 */
export function backupFlashNow(): Promise<BackupResponse> {
  return fetchJSON("/api/flash/backup", { method: "POST" });
}

/**
 * GET /api/flash/download — URL that streams a flash snapshot as a zip download
 * (restic dump). Used as a plain <a> link: the GET carries the session cookie,
 * so the browser downloads flash-<id>.zip. Non-destructive; the live /boot is
 * never touched, and a zip drops straight into the Unraid USB creator.
 */
export function flashDownloadURL(snapshotId: string, source?: string): string {
  return withinBase(`/api/flash/download?snapshot=${encodeURIComponent(snapshotId)}${srcParam(source, "&")}`);
}

export interface FlashPlugin {
  name: string;
  version: string;
  size: number;
  /** Package files outside the plugin folder, as paths below /boot. */
  packages: string[];
}

/** GET /api/flash/plugins: the plugins one flash backup holds. */
export function listFlashPlugins(snapshotId: string, source?: string): Promise<OkEnvelope & { plugins?: FlashPlugin[] }> {
  return fetchJSON(`/api/flash/plugins?snapshot=${encodeURIComponent(snapshotId)}${srcParam(source, "&")}`);
}

export interface AppdataBackupArchive {
  folder: string;
  container: string;
  file: string;
  size: number;
  /** When the plugin made the backup, in seconds. */
  time: number;
  status: "new" | "imported" | "no-container" | "not-backed-up" | "repo-unavailable";
}

/** POST /api/import/appdata-backup/scan: what an Appdata.Backup folder holds. */
export function scanAppdataBackup(path: string): Promise<OkEnvelope & { archives?: AppdataBackupArchive[] }> {
  return fetchJSON("/api/import/appdata-backup/scan", { method: "POST", body: JSON.stringify({ path }) });
}

/** POST /api/import/appdata-backup: imports every new archive in the background. */
export function importAppdataBackup(path: string): Promise<OkEnvelope & { started?: boolean; archives?: number }> {
  return fetchJSON("/api/import/appdata-backup", { method: "POST", body: JSON.stringify({ path }) });
}

/** Where the settings of another backup tool come from: Duplicati or Vorta
 *  exports read in the browser, or a Duplicacy or borgmatic folder under the
 *  host mount. */
export type ToolImportInput =
  | { tool: "duplicati" | "vorta"; files: { name: string; text: string }[] }
  | { tool: "duplicacy" | "borgmatic"; path: string };

export interface ToolImportNote {
  code: string;
  detail?: string;
}

export interface ToolImportSet {
  key: string;
  name: string;
  /** The folder as the other tool named it. */
  source: string;
  /** Where it lies under the host mount, empty when it was not found. */
  path: string;
  /** A folder set that backs the same folder up already. */
  taken?: string;
  excludes: string[];
  /** The job's size limit in bytes, 0 for none. */
  maxFileSize?: number;
}

export interface ToolImportJob {
  key: string;
  tool: "duplicati" | "duplicacy" | "duplicacy-web" | "borgmatic" | "vorta";
  name: string;
  enabled: boolean;
  sets: ToolImportSet[];
  /** A BombVault cadence, empty when the sets follow the Folders schedule. */
  schedule: string;
  dest: {
    kind: "" | "local" | "s3" | "b2" | "sftp" | "rclone";
    location: string;
    b2Path?: string;
    signIn: "carried" | "needed" | "none";
    existing?: string;
  };
  notes: ToolImportNote[];
}

export interface ToolImportChoice {
  key: string;
  sets: { key: string; path?: string }[];
  /** Replaces the proposed location; the empty string leaves it out. */
  location?: string;
  keyId?: string;
  secret?: string;
}

export interface ToolImportResult {
  key: string;
  sets: string[];
  location: string;
  error?: string;
}

/** POST /api/import/tools/preview: what an import would make of each job. */
export function previewToolImport(input: ToolImportInput): Promise<OkEnvelope & { jobs?: ToolImportJob[] }> {
  return fetchJSON("/api/import/tools/preview", { method: "POST", body: JSON.stringify(input) });
}

/** POST /api/import/tools: creates the chosen sets, locations and sign-ins. */
export function applyToolImport(
  input: ToolImportInput,
  jobs: ToolImportChoice[]
): Promise<OkEnvelope & { jobs?: ToolImportResult[] }> {
  return fetchJSON("/api/import/tools", { method: "POST", body: JSON.stringify({ ...input, jobs }) });
}

/** POST /api/flash/plugins/restore: writes one plugin back into the live flash. */
export function restoreFlashPlugin(
  snapshot: string,
  name: string,
  source?: string
): Promise<OkEnvelope & { started?: boolean }> {
  return fetchJSON("/api/flash/plugins/restore", {
    method: "POST",
    body: JSON.stringify({ snapshot, name, source, confirm: true }),
  });
}

// ---------------------------------------------------------------------------
// Config API (singleton domain — BombVault's OWN settings self-backup)
// ---------------------------------------------------------------------------

/**
 * POST /api/config/backup — start a backup of BombVault's own /config (settings
 * DB + rclone.conf + ssh keypair) so a rebuilt server can restore itself.
 * ASYNC — mirrors backupFlashNow: the server fires the job detached and answers
 * immediately; watch the "config" progress key + the recorded run for the outcome.
 */
export function backupConfigNow(): Promise<BackupResponse> {
  return fetchJSON("/api/config/backup", { method: "POST" });
}

// ---------------------------------------------------------------------------
// Backup Everything (a 6th, pseudo-domain sequential pass over the five
// domains above — see everythingSchedule/everythingPreHook/everythingPostHook
// on Settings)
// ---------------------------------------------------------------------------

/**
 * POST /api/backup-everything — start a "Backup Everything" pass: containers,
 * VMs, flash, folders and the self-backup run in sequence, bracketed by the
 * global pre/post hooks. ASYNC — mirrors backupAll: the server fires it
 * detached and answers immediately ({ok:true, started:true}); throws
 * ApiError(409) if a pass is already running (scheduled or manual). Watch the
 * recorded run (target "Backup Everything", domain "everything") for the
 * outcome — there is no dedicated SSE progress key for the pass as a whole.
 */
export function backupEverythingNow(): Promise<OkEnvelope & { started?: boolean }> {
  return fetchJSON("/api/backup-everything", { method: "POST" });
}

/** One kind's share of a selection to back up, in the order the kinds run. */
export interface SelectionPart {
  kind: string;
  keys: string[];
}

/** A kind POST /api/backup/selection left out before the start, with the code
 *  of the refusal when it has one. */
export interface SelectionRefused {
  kind: string;
  code?: string;
  error: string;
}

/** POST /api/backup/selection: back up entries of several kinds one kind
 *  after the other on the server, which goes on when the page is left.
 *  Answers once the first kind has started, with the kinds refused before
 *  the start; the selection reports on the "backup-selection" progress key.
 *  Throws ApiError(409) while another backup runs. */
export function backupSelection(parts: SelectionPart[]): Promise<OkEnvelope & { refused?: SelectionRefused[] }> {
  return fetchJSON("/api/backup/selection", { method: "POST", body: JSON.stringify({ parts }) });
}

/**
 * POST /api/config/restore — STAGE a restore of BombVault's own settings and
 * trigger the self-restart that applies it (the live SQLite DB can't be swapped
 * in-process). `staged` confirms the snapshot was written to the staging area;
 * `autoRestart` is true when a container restart was scheduled, false when Docker
 * was unreachable and the user must restart the container manually. On a restore
 * error the 200 body carries {ok:false, error} (an APP_KEY / encryption mismatch
 * surfaces as a scrubbed message). `emergency` is the id of the emergency
 * the restore belongs to: only with it are settings of the old install taken
 * over, and a stale id is refused with code "emergency-ended".
 */
export function restoreConfig(
  snapshot: string,
  source?: string,
  emergency?: string
): Promise<Omit<OkEnvelope, "code"> & { code?: EmergencyRefusal; staged?: boolean; autoRestart?: boolean; lost?: SealedLoss }> {
  return fetchJSON("/api/config/restore", {
    method: "POST",
    body: JSON.stringify({ snapshot, source, emergency: emergency ?? "" }),
  });
}

// ---------------------------------------------------------------------------
// Files API (file-set backup domain, #62) — matches FileSetView in
// internal/api/service.go exactly
// ---------------------------------------------------------------------------

/** A file-set row from GET /api/files. */
export interface FileSetView {
  id: string;
  name: string;
  /** Relative subpath under the host mount root (FolderBrowser convention).
   *  "" for a set rebuilt by Discover from tags alone (no path known). */
  path: string;
  /** restic --exclude patterns for this set's backup, one per line. */
  excludes: string[];
  /** Files above this many bytes stay out of the set's backups. 0 is no
   *  limit, and a node on an older version sends none. */
  maxFileSize?: number;
  /** In the desktop app: the program whose folder it is. */
  program?: string;
  /** Included in scheduled backups + "back up all". */
  enabled: boolean;
  /** Unix seconds of the last successful backup; 0 = never. */
  lastBackup: number;
  /** This set's per-item schedule override (#199); "" follows the Folders
   *  domain schedule. */
  scheduleCadence?: string;
  /** This set's OWN repository (#204); "" means it follows the Folders domain
   *  repository. Either a relative subpath under the host mount root or a raw
   *  restic remote ("b2:...", "s3:...", "sftp:...", "rest:...", "rclone:..."). */
  repo?: string;
  /** Where this set's backups actually land, already resolved on the server:
   *  the override if there is one, otherwise the domain path. Read-only - the
   *  interface never computes this itself, so a card can never disagree with
   *  the backup about where a set goes. */
  repoEffective?: string;
  /** What actually happens to this set, resolved on the server from the same
   *  four settings the scheduler reads (#199). The interface only formats it,
   *  so the sentence it shows cannot disagree with the job that runs. */
  effectiveSchedule?: EffectiveSchedule;
  /** Whether the resolved source path currently exists on disk. */
  pathExists: boolean;
  /** The set's tree selection (Phase 4, D-03): the same flat encoding as the
   *  containers' backupPaths (bare entries are included roots, "!"-prefixed
   *  are deselected branches), in mount-root absolute space. Absent = the set
   *  was never touched by the tree (the NULL legacy switch: the backup still
   *  compiles to the single whole-folder positional), deliberately
   *  distinguishable from a written selection. */
  selectedPaths?: string[];
  /** Where the backups go and where they are copied, as the card shows it. */
  placement: PlacementView;
}

/** The resolved outcome for one folder set (schedule.EffectiveFileSetSchedule).
 *  - "none":       nothing backs it up automatically
 *  - "own":        its own per-item entry, on `spec`
 *  - "domain":     the Folders schedule, on `spec`
 *  - "everything": only the full backup, on `spec` */
export interface EffectiveSchedule {
  kind: "none" | "own" | "domain" | "everything";
  spec: string;
  /** Why nothing runs, for "none". Every reason but "schedule-invalid" is a
   *  setting someone chose. */
  reason?: "domain-off" | "excluded" | "override-off" | "schedule-off" | "schedule-invalid";
}

export interface ListFileSetsResponse {
  ok: boolean;
  fileSets: FileSetView[];
  error?: string;
}

/** GET /api/files — list all configured file sets. */
export function listFileSets(): Promise<ListFileSetsResponse> {
  return fetchJSON("/api/files");
}

/**
 * Suggested "Host system config" file set for the current platform — the
 * files domain's practical analogue of Unraid's flash-USB backup on generic
 * Docker hosts and TrueNAS Scale, which have no boot device to capture.
 * `offered` is false on Unraid, which already has the dedicated flash domain
 * for this purpose. Read-only: this is a reviewable STARTING POINT for the
 * existing Add-set dialog, not a discovery result or a claim of completeness
 * — `path` is relative to hostMountRoot like every other file set's path.
 */
export interface FileSetPresetResponse {
  ok: boolean;
  offered: boolean;
  name: string;
  path: string;
  excludes: string[];
  /** The system junk lines a folder set is offered, every one ticked. */
  junk?: ExcludePreset;
  /** The programs the desktop app found, none on a server. */
  programs?: ProgramFolder[];
  error?: string;
}

export type ProgramGroup = "browser" | "mail" | "other";

/** A program whose data lies in one folder. It has no path where BombVault did
 *  not find the folder. */
export interface ProgramFolder {
  /** Which program it is, however it was installed. */
  id: string;
  name: string;
  group: ProgramGroup;
  path: string;
  excludes: string[];
  /** Profiles and files outside the folder, which a backup of it misses. */
  elsewhere: string[];
  /** Whether somebody brought it back from a backup by hand. */
  tried: boolean;
  /** Whether the server has an icon for it. */
  icon: boolean;
  /** Whether it encrypts saved passwords with a key of this computer. */
  bound: boolean;
  /** Whether a backup made while it is open misses something. */
  closeFirst: boolean;
}

/** GET /api/files/sets/preset */
export function getFileSetPreset(): Promise<FileSetPresetResponse> {
  return fetchJSON("/api/files/sets/preset");
}

/** POST /api/files/sets: create a file set. The path is required and checked on the server. */
export function createFileSet(set: {
  name: string;
  path: string;
  excludes: string[];
  /** In bytes. Absent or 0 backs up files of any size. */
  maxFileSize?: number;
  enabled?: boolean;
  /** Absent leaves the set open, so it takes the default's location at its
   *  first backup; present, "" included, chooses that repository. */
  repo?: string;
  /** Absent follows the default's copies. */
  copies?: CopiesChoice;
  /** The id of the program the set is for, when nobody tried that one. */
  program?: string;
}): Promise<OkEnvelope & { id?: string }> {
  return fetchJSON("/api/files/sets", {
    method: "POST",
    body: JSON.stringify(set),
  });
}

/** PATCH /api/files/sets/{id} — partial update; omitted fields keep their value. */
export function patchFileSet(
  id: string,
  patch: {
    name?: string;
    path?: string;
    excludes?: string[];
    /** In bytes. 0 drops the limit. */
    maxFileSize?: number;
    enabled?: boolean;
    /** #199. Sent alone by the cadence editor, so an edit there cannot disturb
     *  the rest of the set. An empty string clears the override. */
    scheduleCadence?: string;
    /** The tree selection, sent as the FULL list by the tree editor (a save
     *  overwrites the column). Omit the key entirely for an ordinary edit —
     *  absent = untouched, never a clear. An empty list is refused by the
     *  server with code "empty-selection" (a set cannot mean "back up
     *  nothing"; remove the set instead), and the stored selection is kept. */
    selectedPaths?: string[];
  }
): Promise<OkEnvelope> {
  return fetchJSON(`/api/files/sets/${encodeURIComponent(id)}`, {
    method: "PATCH",
    body: JSON.stringify(patch),
  });
}

/** DELETE /api/files/sets/{id} — remove the set entry (+ run history); its
 *  backups stay in the repo and can be resurfaced via discoverFiles. */
export function deleteFileSet(id: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/files/sets/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
}

/** DELETE /api/files/sets/{id}/backups: every backup of a file set from the
 *  selected source. Local also forgets the set; off-site keeps it. */
export function deleteFileSetBackups(id: string, source?: string): Promise<OkEnvelope> {
  return fetchKeyJSON(`/api/files/sets/${encodeURIComponent(id)}/backups${srcParam(source)}`, {
    method: "DELETE",
  });
}

/** POST /api/files/sets/{id}/backup — start a single file-set backup.
 *  ASYNC — see backupNow; watch "files:<name>" over SSE + the recorded run. */
export function backupFileSet(id: string): Promise<BackupResponse> {
  return fetchJSON(`/api/files/sets/${encodeURIComponent(id)}/backup`, {
    method: "POST",
  });
}

/** POST /api/files/backup-all — SERVER-SIDE batch backup of the given file sets
 *  (see backupAll; watch "batch:files" + per-set keys over SSE). */
export function backupFilesAll(ids: string[]): Promise<OkEnvelope & { started?: number }> {
  return fetchJSON("/api/files/backup-all", {
    method: "POST",
    body: JSON.stringify({ ids }),
  });
}

/** GET /api/files/sets/{id}/snapshots — list one file set's snapshots (tag-filtered). */
export function fileSetSnapshots(id: string, source?: string): Promise<ListSnapshotsResponse> {
  return fetchJSON(`/api/files/sets/${encodeURIComponent(id)}/snapshots${srcParam(source)}`);
}

/**
 * POST /api/files/sets/{id}/restore — restore a file-set snapshot. An EMPTY
 * targetPath restores IN PLACE over the set's source folder (requires confirm;
 * refused for path-less discovered sets); a non-empty targetPath extracts the
 * snapshot into that folder under the host mount (non-destructive, FolderBrowser
 * convention). ASYNC (see restore): the ack carries the resolved target; watch
 * the "files:<name>" SSE key + the recorded run (kind "restore") for the outcome.
 * With target "beside" and an empty targetPath the snapshot goes into a new
 * folder next to the set's own, which the ack names. `aside` is where the
 * folder that was there before is kept, when the restore moves it.
 */
export function restoreFileSet(
  id: string,
  snapshotId: string,
  confirm: boolean,
  targetPath = "",
  source?: string,
  opts?: RestoreOptions
): Promise<OkEnvelope & { started?: boolean; target?: string; aside?: string }> {
  return fetchKeyJSON(`/api/files/sets/${encodeURIComponent(id)}/restore${srcParam(source)}`, {
    method: "POST",
    body: JSON.stringify({ snapshotId, targetPath, confirm, ...opts }),
  });
}

/** GET /api/files/sets/{id}/files?snapshot=<id> — list files in a file-set
 *  snapshot for the selective ("restore these files") flow (#65). */
export function listSnapshotFilesFileSet(
  id: string,
  snapshot: string,
  source?: string
): Promise<ListFilesResponse> {
  return fetchJSON(
    `/api/files/sets/${encodeURIComponent(id)}/files?snapshot=${encodeURIComponent(snapshot)}${srcParam(source, "&")}`
  );
}

/**
 * POST /api/files/sets/{id}/restore-files — restore SELECTED files/dirs from a
 * file-set snapshot (#65). An empty targetPath restores them in place (original
 * locations, confirm-gated); a relative subpath extracts the selection into that
 * folder under the host mount (non-destructive). ASYNC (see restoreFileSet): the
 * ack carries the resolved target; watch the "files:<name>" SSE key + the
 * recorded run (kind "restore") for the outcome.
 */
export function restoreFileSetFiles(
  id: string,
  snapshotId: string,
  paths: string[],
  targetPath: string,
  confirm: boolean,
  source?: string,
  opts?: RestoreOptions
): Promise<OkEnvelope & { started?: boolean; target?: string }> {
  return fetchKeyJSON(`/api/files/sets/${encodeURIComponent(id)}/restore-files${srcParam(source)}`, {
    method: "POST",
    body: JSON.stringify({ snapshotId, paths, targetPath, confirm, ...opts }),
  });
}

/** Rebuild the file-set list from the fileset: tags in backup storage. `probe` =
 *  read-only readiness check (see discover, #44). Discovered sets arrive DISABLED
 *  with an empty path (tags alone don't carry it) — set a folder before backing up. */
export function discoverFiles(probe = false): Promise<DiscoverEnvelope> {
  return fetchJSON(`/api/files/discover${probe ? "?probe=true" : ""}`, { method: "POST" });
}

/*
 * ZFS API (the zfs backup domain). The shapes match internal/api/zfs_views.go,
 * zfs_probe.go, zfs_crud.go and zfs_restore.go.
 *
 * Every refusal that has a reason code answers {ok:false, code, error}. The
 * page turns the code into a sentence (lib/zfsCodes.ts); `error` carries the
 * raw host text and belongs in a details block, not in the sentence.
 */

/** A refusal that names the reason the page translates. */
export type ZFSCodedEnvelope = OkEnvelope & { code?: string };

/** One dataset of an item's tree, as the last check or run found it. */
export interface ZFSMemberView {
  dataset: string;
  /** Path below the item's root, "" for the root itself. */
  relPath: string;
  hostMountpoint: string;
  /** A member outcome (zfs.MemberOutcomes) or a reason code. */
  outcome: string;
  /** First seen after the item was created, so a run can name what it picked up. */
  isNew: boolean;
  usedByDataset: number;
  lastBackupAt: number;
  /** True once the dataset has a copy on the replica target. */
  replicated?: boolean;
}

/** One ZFS item from GET /api/zfs. */
export interface ZFSDatasetView {
  id: string;
  /** The root dataset; the item covers it and everything below it. */
  dataset: string;
  enabled: boolean;
  excludes: string[];
  scheduleCadence: string;
  repo: string;
  repoEffective: string;
  stopContainers: string[];
  /** Containers a failed run left stopped. */
  restartPending: string[];
  excludedChildren: string[];
  hookContainer: string;
  preSnapshot: string;
  postSnapshot: string;
  /** Whether a command is stored, also where its text is left out because
   *  nobody has signed in. */
  preSnapshotSet?: boolean;
  postSnapshotSet?: boolean;
  hostMountpoint: string;
  lastBackup: number;
  lastRunStatus: string;
  /** "" when the item has never been checked; "ok" when nothing is wrong. */
  lastCheckCode: string;
  lastCheckDetail: string;
  lastCheckAt: number;
  /** Snapshot stamps an interrupted run left on the tree. */
  leftoverCount: number;
  safetyCount: number;
  safetyOldestAt: number;
  members: ZFSMemberView[];
  effectiveSchedule: EffectiveSchedule;
  /** The 3-2-1 verdict PlacementObserved gives the other domains, with a
   *  current replica counted as a copy off the premises. */
  sites: number;
  rule321: PlacementObserved["rule321"];
}

export interface ListZFSDatasetsResponse extends OkEnvelope {
  datasets?: ZFSDatasetView[];
}

/** What one look at a dataset tree found. */
export interface ZFSCheck {
  dataset: string;
  code: string;
  detail: string;
  hostMountpoint: string;
  containerPath: string;
  /** Set with the "too many datasets" code: the limit and the first names over it. */
  max?: number;
  names?: string[];
  members: ZFSMemberView[];
}

/** What stands between the domain and a working backup. */
export interface ZFSConnectionResult extends OkEnvelope {
  code: string;
  target: string;
  /** The target LIBVIRT_URI names, for the mismatch sentence. */
  uriTarget: string;
  version: string;
  detail: string;
  zfsBinary: string;
  propagation: string;
  /** Mounts that do not reach the container, named in the propagation fix. */
  unpropagated: string[];
}

/** One dataset of the host listing, with what it may become. */
export interface ZFSHostDataset {
  dataset: string;
  /** "filesystem" or "volume". */
  type: string;
  hostMountpoint: string;
  referenced: number;
  used: number;
  usedByDataset: number;
  mounted: boolean;
  encrypted: boolean;
  keyLoaded: boolean;
  visible: boolean;
  writable: boolean;
  /** The outcome this dataset would have as a member, "" when it backs up. */
  memberCode: string;
  /** The item this dataset already is. */
  managedId: string;
  /** The item this dataset already sits inside. */
  coveredBy: string;
  vmDisk: boolean;
  system: boolean;
  /** A volume a VM references, so the VM domain already carries it. */
  vmVolume: boolean;
  /** Why this dataset cannot become an item of its own. */
  blockers: string[];
}

/** The host listing plus the counts the page states. */
export interface ZFSHostResult extends OkEnvelope {
  available: boolean;
  code: string;
  target: string;
  datasets: ZFSHostDataset[];
  hiddenLegacy: number;
  unusedZvols: number;
  notInItem: number;
  truncated: boolean;
  /** The longest root name an item accepts, for the name-too-long sentence. */
  maxNameLength: number;
}

/** One item the add dialog asks for. */
export interface ZFSCreateItem {
  dataset: string;
  excludedChildren?: string[];
  excludes?: string[];
  stopContainers?: string[];
  repo?: string;
  enabled?: boolean;
}

/** What became of one requested item. An empty code means it was created. */
export interface ZFSCreateResult {
  dataset: string;
  id: string;
  code: string;
  detail: string;
}

/** The fields one item's inline settings can change. */
export interface ZFSDatasetPatch {
  enabled?: boolean;
  excludes?: string[];
  excludedChildren?: string[];
  scheduleCadence?: string;
  repo?: string;
  stopContainers?: string[];
  hookContainer?: string;
  preSnapshot?: string;
  postSnapshot?: string;
}

/** What a delete left on the pool. */
export interface ZFSDeleteResult extends OkEnvelope {
  leftoversRemaining?: number;
  safetyRemaining?: number;
  replicaKept?: boolean;
}

/** One dataset of the tree as a restore point left it. A member with no
 *  snapshot id was skipped, empty or excluded at the time. */
export interface ZFSRestorePointItem {
  dataset: string;
  relPath: string;
  snapshotId: string;
  outcome: string;
  /** The dataset's locally set ZFS properties when it was backed up. Absent
   *  for a backup from before they were recorded. */
  properties?: Record<string, string>;
}

/** One run instant: the member snapshots that share one host snapshot stamp. */
export interface ZFSRestorePoint {
  stamp: string;
  time: number;
  members: ZFSRestorePointItem[];
}

/** One restore the panel asks for. An empty targetPath restores in place. */
export interface ZFSRestoreRequest {
  stamp: string;
  dataset: string;
  wholeTree?: boolean;
  /** Absolute inside the member's own tree; empty restores all of it. */
  paths?: string[];
  targetPath?: string;
  /** A dataset that does not exist yet, created with the stored properties. */
  newDataset?: string;
  /** Set the stored properties on the dataset before writing into it. */
  applyProperties?: boolean;
  confirm: boolean;
  safetySnapshot?: boolean;
  safetyOffConfirm?: boolean;
  stopContainers?: boolean;
}

/** What the caller learns the moment a restore starts. */
export interface ZFSRestoreAck extends ZFSCodedEnvelope {
  started?: boolean;
  target?: string;
  safetySnapshot?: string;
  /** The dataset the restore created. It stays even if the restore fails. */
  created?: string;
}

/** What one run did to one dataset of the tree. */
export interface ZFSRunMember {
  dataset: string;
  outcome: string;
  resticSnapshot: string;
  isNew: boolean;
  bytesAdded: number;
  filesNew: number;
  filesChanged: number;
  filesUnmodified: number;
  durationMs: number;
}

/** One run's detail beyond what the runs list holds. */
export interface ZFSRunDetail extends OkEnvelope {
  members?: ZFSRunMember[];
  /** How long the applications were held, -1 when the item stops nothing. */
  windowSeconds?: number;
  hookDetail?: string;
}

/** A snapshot an in-place restore kept, until the user deletes it. */
export interface ZFSSafetySnapshot {
  dataset: string;
  name: string;
  createdAt: number;
  usedBytes: number;
}

/** What one exclude line would leave out of the next backup. */
export interface ZFSExcludePreviewRow {
  pattern: string;
  matches: number;
  sample: string[];
  /** The line would exclude the whole tree, so the backup ignores it. */
  everything?: boolean;
  /** The line would leave a whole dataset out, so the backup ignores it. */
  root?: boolean;
}

/** GET /api/zfs. Served from the database alone, so the list still renders
 *  while the host is off. */
export function listZFSDatasets(): Promise<ListZFSDatasetsResponse> {
  return fetchJSON("/api/zfs");
}

/** GET /api/zfs/connection, the connection card's whole answer. */
export function zfsConnection(): Promise<ZFSConnectionResult> {
  return fetchJSON("/api/zfs/connection");
}

/** GET /api/zfs/host, the pools as the host has them, for the add dialog. */
export function zfsHostDatasets(): Promise<ZFSHostResult> {
  return fetchJSON("/api/zfs/host");
}

/** POST /api/zfs/check: what a tree the dialog offers would back up. */
export function checkZFSDataset(
  dataset: string,
  excludedChildren: string[] = []
): Promise<ZFSCodedEnvelope & { check?: ZFSCheck }> {
  return fetchJSON("/api/zfs/check", {
    method: "POST",
    body: JSON.stringify({ dataset, excludedChildren }),
  });
}

/** POST /api/zfs/datasets, adding the ticked trees. The batch answers item by
 *  item, so one refused root does not lose the rest. */
export function createZFSDatasets(
  items: ZFSCreateItem[]
): Promise<OkEnvelope & { results?: ZFSCreateResult[] }> {
  return fetchJSON("/api/zfs/datasets", {
    method: "POST",
    body: JSON.stringify({ items }),
  });
}

/** PATCH /api/zfs/datasets/{id}. A field left out keeps its stored value, so a
 *  form that does not know a field cannot clear it. */
export function patchZFSDataset(id: string, patch: ZFSDatasetPatch): Promise<ZFSCodedEnvelope> {
  return fetchJSON(`/api/zfs/datasets/${encodeURIComponent(id)}`, {
    method: "PATCH",
    body: JSON.stringify(patch),
  });
}

/** DELETE /api/zfs/datasets/{id}, keeping its backups. `safety` also destroys
 *  the safety snapshots earlier restores kept. */
export function deleteZFSDataset(id: string, safety = false): Promise<ZFSDeleteResult> {
  return fetchKeyJSON(`/api/zfs/datasets/${encodeURIComponent(id)}?safety=${safety}`, {
    method: "DELETE",
  });
}

/** DELETE /api/zfs/datasets/{id}/backups: forget every member's snapshots,
 *  then the item. */
export function deleteBackupsZFSDataset(id: string): Promise<ZFSCodedEnvelope> {
  return fetchKeyJSON(`/api/zfs/datasets/${encodeURIComponent(id)}/backups`, { method: "DELETE" });
}

/** POST /api/zfs/datasets/{id}/backup. Answers before the run ends (see
 *  BackupResponse): watch the "zfs:<root>" SSE key and the recorded run for the
 *  outcome. */
export function backupZFSDataset(id: string): Promise<BackupResponse> {
  return startZFS(`/api/zfs/datasets/${encodeURIComponent(id)}/backup`, { method: "POST" });
}

/** startZFS is fetchJSON for a ZFS start, whose refusal may carry a ZFS
 *  reason code, such as a replica target that is switched off. */
async function startZFS<T>(path: string, options: RequestInit): Promise<T> {
  try {
    return await fetchJSON<T>(path, options);
  } catch (err) {
    if (err instanceof ApiError && err.code && err.code in ZFS_CODE_KEY) {
      throw new ApiError(err.status, zfsCodeSentence(translate, err.code), err.code, err.detail);
    }
    throw err;
  }
}

/** POST /api/zfs/backup-all, one detached batch over the given items, watched
 *  through the "batch:zfs" progress key. */
export function backupZFSAll(ids: string[]): Promise<OkEnvelope & { started?: number }> {
  return startZFS("/api/zfs/backup-all", {
    method: "POST",
    body: JSON.stringify({ ids }),
  });
}

/** POST /api/zfs/datasets/{id}/probe: take a real snapshot, prove the container
 *  can read it, remove it again. */
export function probeZFSDataset(id: string): Promise<OkEnvelope & { check?: ZFSCheck }> {
  return fetchJSON(`/api/zfs/datasets/${encodeURIComponent(id)}/probe`, { method: "POST" });
}

/** POST /api/zfs/datasets/{id}/sweep, removing the snapshot stamps earlier runs
 *  left behind. `remaining` counts the ones that would not go. */
export function sweepZFSDataset(id: string): Promise<ZFSCodedEnvelope & { remaining?: number }> {
  return fetchJSON(`/api/zfs/datasets/${encodeURIComponent(id)}/sweep`, { method: "POST" });
}

/** GET /api/zfs/datasets/{id}/restore-points, newest first. */
export function zfsRestorePoints(
  id: string,
  source?: string
): Promise<ZFSCodedEnvelope & { points?: ZFSRestorePoint[] }> {
  return fetchJSON(`/api/zfs/datasets/${encodeURIComponent(id)}/restore-points${srcParam(source)}`);
}

/** GET /api/zfs/datasets/{id}/files: one member snapshot's files, for the
 *  selective restore. */
export function listSnapshotFilesZFS(
  id: string,
  snapshot: string,
  source?: string
): Promise<ListFilesResponse> {
  return fetchJSON(
    `/api/zfs/datasets/${encodeURIComponent(id)}/files?snapshot=${encodeURIComponent(snapshot)}${srcParam(source, "&")}`
  );
}

/** POST /api/zfs/datasets/{id}/restore. Answers before the restore ends: the
 *  ack carries the resolved target and the safety snapshot's name; watch the
 *  "zfs:<root>" SSE key. */
export function restoreZFS(
  id: string,
  req: ZFSRestoreRequest,
  source?: string
): Promise<ZFSRestoreAck> {
  return fetchKeyJSON(`/api/zfs/datasets/${encodeURIComponent(id)}/restore${srcParam(source)}`, {
    method: "POST",
    body: JSON.stringify(req),
  });
}

/** POST /api/zfs/discover, rebuilding the item list from the zfs: tags in
 *  storage. `probe` = read-only readiness check (see discover). Rebuilt items
 *  arrive switched off, and `rootsToCheck` counts the ones whose root was inferred
 *  from tags alone and wants a look. */
export function discoverZFS(probe = false): Promise<DiscoverEnvelope & { rootsToCheck?: number }> {
  return fetchJSON(`/api/zfs/discover${probe ? "?probe=true" : ""}`, { method: "POST" });
}

/** GET /api/zfs/runs/{runId}/members, one run's per-dataset detail. */
export function zfsRunMembers(runId: string): Promise<ZFSRunDetail> {
  return fetchJSON(`/api/zfs/runs/${encodeURIComponent(runId)}/members`);
}

/** GET /api/zfs/datasets/{id}/safety-snapshots, reconciled against the pool. */
export function listZFSSafetySnapshots(
  id: string
): Promise<ZFSCodedEnvelope & { snapshots?: ZFSSafetySnapshot[] }> {
  return fetchJSON(`/api/zfs/datasets/${encodeURIComponent(id)}/safety-snapshots`);
}

/** DELETE /api/zfs/datasets/{id}/safety-snapshots, destroying one of them. */
export function deleteZFSSafetySnapshot(
  id: string,
  dataset: string,
  name: string
): Promise<ZFSCodedEnvelope> {
  const qs = new URLSearchParams({ dataset, name }).toString();
  return fetchKeyJSON(`/api/zfs/datasets/${encodeURIComponent(id)}/safety-snapshots?${qs}`, {
    method: "DELETE",
  });
}

/** POST /api/zfs/excludes/preview: what each exclude line would leave out. */
export function previewZFSExcludes(
  id: string,
  excludes: string[]
): Promise<OkEnvelope & { rows?: ZFSExcludePreviewRow[] }> {
  return fetchJSON("/api/zfs/excludes/preview", {
    method: "POST",
    body: JSON.stringify({ id, excludes }),
  });
}

/*
 * ZFS replica: a block-exact copy of a ZFS item's datasets on a second ZFS
 * host, kept current with incremental zfs send and receive. Times are RFC 3339
 * strings and sizes are bytes. A refusal answers {ok:false, code} with a code
 * from lib/zfsCodes.ts, as everywhere else in the ZFS API.
 */

/** A ZFS server a replica can go to. */
export interface ZFSReplicaServer {
  id: string;
  name: string;
  host: string;
  user: string;
  port: number;
  pool: string;
  /** The dataset below which every source server gets a folder of its own. */
  root: string;
  enabled: boolean;
  /** The copies on the server are mounted read only after each run. */
  mountReadOnly: boolean;
  freeBytes: number;
  sizeBytes: number;
  /** The ZFS items that replicate here, by id. */
  usedBy: string[];
  /** The folder below root this instance's items land in. */
  folder: string;
  /** The server answered when this list was read. */
  reachable: boolean;
}

export interface ZFSReplicaServerInput {
  name: string;
  host: string;
  user: string;
  port: number;
  pool: string;
  root: string;
  mountReadOnly?: boolean;
}

export type ZFSReplicaServerPatch = Partial<ZFSReplicaServerInput> & { enabled?: boolean };

/** One pool a ZFS server reports. */
export interface ZFSReplicaPool {
  name: string;
  sizeBytes: number;
  freeBytes: number;
}

export interface ZFSReplicaTestResult extends OkEnvelope {
  code: string;
  pools: ZFSReplicaPool[];
}

/** Where a replica goes: a ZFS server BombVault sends to, or a paired
 *  instance that receives into a pool of its own. */
export interface ZFSReplicaTarget {
  kind: "server" | "peer" | "none";
  id: string;
}

export type ZFSReplicaKeepPreset = "short" | "balanced" | "long" | "own";

/** How many snapshots stay: the latest ones, then one per day, week, month
 *  and year. */
export type ZFSReplicaKeepCounts = [latest: number, daily: number, weekly: number, monthly: number, yearly: number];

export interface ZFSReplicaKeep {
  preset: ZFSReplicaKeepPreset;
  own: ZFSReplicaKeepCounts;
}

export type ZFSReplicaState = "never" | "running" | "ok" | "failed" | "waiting";

/** A snapshot kept on the target. */
export interface ZFSReplicaSnapshot {
  name: string;
  created: string;
}

/** One dataset or volume of the item and where its copy lives. */
export interface ZFSReplicaMember {
  dataset: string;
  volume: boolean;
  targetPath: string;
  state: ZFSReplicaState;
  code: string;
  lastBytes: number;
  /** How mounting the copy went: mounted, locked, no-mountpoint or failed.
   *  Empty when the server is not asked to mount. */
  mount: "" | "mounted" | "locked" | "no-mountpoint" | "failed";
  /** The snapshot to roll the copy back to after the target held newer ones:
   *  the full path on a ZFS server, the snapshot alone on a paired instance. */
  rollbackTo?: string;
}

/** Where a request to receive a replica stands on the receiving instance. */
export type ZFSReceiveState = "asked" | "allowed" | "refused" | "revoked";

/** What a source learned of its request: the slot's state, or "off" while the
 *  receiving instance has its Receiver module switched off. */
export type ZFSPeerState = ZFSReceiveState | "off";

/** One ZFS item's replica. */
export interface ZFSReplica {
  target: ZFSReplicaTarget;
  afterBackup: boolean;
  cadence: string;
  keep: ZFSReplicaKeep;
  /** How many replica snapshots stay on this server; below 2 only the latest. */
  keepOnSource: number;
  state: ZFSReplicaState;
  code: string;
  lastRun: string;
  lastBytes: number;
  lastSeconds: number;
  /** Newest first. */
  snapshots: ZFSReplicaSnapshot[];
  members: ZFSReplicaMember[];
  /** What the paired instance answered; empty for any other target. */
  peerState: ZFSPeerState | "";
  /** True while the item has no place for a backup, so its backup run only
   *  sends the replica. */
  only?: boolean;
  /** The switch that turns the ZFS section's backups off. An item with a
   *  repository of its own is not held to it. */
  sectionOnly?: boolean;
}

export interface ZFSReplicaPatch {
  target?: ZFSReplicaTarget;
  afterBackup?: boolean;
  cadence?: string;
  keep?: ZFSReplicaKeep;
  keepOnSource?: number;
}

/** GET /api/zfs/replica/servers. */
export function listZFSReplicaServers(): Promise<ZFSReplicaServer[]> {
  return fetchJSON("/api/zfs/replica/servers");
}

/** POST /api/zfs/replica/servers, answering with the stored server. */
export function createZFSReplicaServer(
  server: ZFSReplicaServerInput
): Promise<ZFSCodedEnvelope & Partial<ZFSReplicaServer>> {
  return fetchJSON("/api/zfs/replica/servers", {
    method: "POST",
    body: JSON.stringify(server),
  });
}

/** PATCH /api/zfs/replica/servers/{id}. A field left out keeps its value. */
export function patchZFSReplicaServer(id: string, patch: ZFSReplicaServerPatch): Promise<ZFSCodedEnvelope> {
  return fetchJSON(`/api/zfs/replica/servers/${encodeURIComponent(id)}`, {
    method: "PATCH",
    body: JSON.stringify(patch),
  });
}

/** DELETE /api/zfs/replica/servers/{id}. It is refused with "in-use" while an
 *  item replicates there, unless `detach` points those items at no target. */
export function deleteZFSReplicaServer(id: string, detach = false): Promise<ZFSCodedEnvelope> {
  return fetchJSON(`/api/zfs/replica/servers/${encodeURIComponent(id)}${detach ? "?detach=1" : ""}`, {
    method: "DELETE",
  });
}

/** GET /api/zfs/replica/key, the public key a ZFS server has to accept. */
export function getZFSReplicaKey(): Promise<{ publicKey: string }> {
  return fetchJSON("/api/zfs/replica/key");
}

/** POST /api/zfs/replica/servers/test: connect to a server that is not stored
 *  yet and list its pools. */
export function testZFSReplicaConnection(host: string, user: string, port: number): Promise<ZFSReplicaTestResult> {
  return fetchJSON("/api/zfs/replica/servers/test", {
    method: "POST",
    body: JSON.stringify({ host, user, port }),
  });
}

/** POST /api/zfs/replica/servers/{id}/test, the same for a stored server. */
export function testZFSReplicaServer(id: string): Promise<ZFSReplicaTestResult> {
  return fetchJSON(`/api/zfs/replica/servers/${encodeURIComponent(id)}/test`, { method: "POST" });
}

/** POST /api/zfs/replica/servers/{id}/forget-host-key: drop the host key
 *  pinned for a server, so the next connection pins the one it presents. */
export function forgetZFSReplicaHostKey(id: string): Promise<ZFSCodedEnvelope> {
  return fetchJSON(`/api/zfs/replica/servers/${encodeURIComponent(id)}/forget-host-key`, { method: "POST" });
}

/** GET /api/zfs/datasets/{id}/replica. */
export function getZFSReplica(id: string): Promise<ZFSReplica> {
  return fetchJSON(`/api/zfs/datasets/${encodeURIComponent(id)}/replica`);
}

/** PATCH /api/zfs/datasets/{id}/replica. A field left out keeps its value. */
export function patchZFSReplica(id: string, patch: ZFSReplicaPatch): Promise<ZFSCodedEnvelope> {
  return fetchJSON(`/api/zfs/datasets/${encodeURIComponent(id)}/replica`, {
    method: "PATCH",
    body: JSON.stringify(patch),
  });
}

/** POST /api/zfs/datasets/{id}/replica/run. Answers at once; the run reports
 *  on the "zfs-replica:<id>" progress key. */
export function runZFSReplica(id: string): Promise<ZFSCodedEnvelope & { runId?: string }> {
  return fetchJSON(`/api/zfs/datasets/${encodeURIComponent(id)}/replica/run`, { method: "POST" });
}

/** PUT /api/zfs/replica/only: switches the ZFS section's backups off, so its
 *  entries only send their replicas, or on again. The own folder and the
 *  off-site targets keep their own switches. */
export function setZFSReplicaOnly(on: boolean): Promise<OkEnvelope> {
  return fetchJSON("/api/zfs/replica/only", { method: "PUT", body: JSON.stringify({ on }) });
}

/** POST /api/zfs/datasets/{id}/replica/take-over: marks the entry's folder on
 *  its ZFS server as this instance's, for a folder an earlier install of this
 *  BombVault made under an instance id a fresh database no longer has. */
export function takeOverZFSReplicaFolder(id: string): Promise<ZFSCodedEnvelope> {
  return fetchJSON(`/api/zfs/datasets/${encodeURIComponent(id)}/replica/take-over`, { method: "POST" });
}

/** An entry Replicate all now left out, with the reason code of the refusal. */
export interface ZFSReplicaRefused {
  id: string;
  code?: string;
  error: string;
}

/** POST /api/zfs/replica/run-all: replicate the entries one after the other
 *  on the server, which goes on when the page is left. Answers at once with
 *  the entries refused before the start; the batch reports on the
 *  "zfs-replica-all" progress key, busy says another batch is running. */
export function runZFSReplicaAll(
  ids: string[]
): Promise<OkEnvelope & { started?: number; refused?: ZFSReplicaRefused[]; busy?: boolean }> {
  return fetchJSON("/api/zfs/replica/run-all", { method: "POST", body: JSON.stringify({ ids }) });
}

/** POST /api/zfs/datasets/{id}/replica/restore: send a snapshot back into a
 *  new dataset next to the item's root, never over it, reporting on the
 *  "zfs-replica-restore:<id>" progress key. keyNeeded says the copy arrives
 *  encrypted and stays unmounted until its key is loaded. */
export function restoreZFSReplica(
  id: string,
  snapshot: string
): Promise<ZFSCodedEnvelope & { runId?: string; dataset?: string; keyNeeded?: boolean }> {
  return fetchJSON(`/api/zfs/datasets/${encodeURIComponent(id)}/replica/restore`, {
    method: "POST",
    body: JSON.stringify({ snapshot }),
  });
}

/** A paired instance's request to send a replica here, and the slot it gets
 *  once allowed. */
export interface ZFSReceiveRequest {
  id: string;
  /** The sending instance's id in the pairing group. */
  peer: string;
  peerName: string;
  /** The folder name below the root, fixed at the first transfer. */
  sourceServer: string;
  /** The sending instance's ZFS item, by its root dataset. */
  item: string;
  members: string[];
  proposedKeep: ZFSReplicaKeep;
  state: ZFSReceiveState;
  pool: string;
  root: string;
  keep: ZFSReplicaKeep;
  askedAt: string;
  decidedAt: string;
  lastReceived: string;
  bytes: number;
}

/** An allow names the item and members exactly as the request it answers
 *  showed them, and is refused with "request-changed" when the source has
 *  asked for others since. */
export type ZFSReceiveDecision =
  | { decision: "allow"; pool: string; root: string; keep: ZFSReplicaKeep; item: string; members: string[] }
  | { decision: "refuse" }
  | { decision: "revoke" };

/** GET /api/zfs/receive/requests. */
export function listZFSReceiveRequests(): Promise<ZFSReceiveRequest[]> {
  return fetchJSON("/api/zfs/receive/requests");
}

/** POST /api/zfs/receive/requests/{id}. */
export function decideZFSReceiveRequest(id: string, decision: ZFSReceiveDecision): Promise<ZFSCodedEnvelope> {
  return fetchJSON(`/api/zfs/receive/requests/${encodeURIComponent(id)}`, {
    method: "POST",
    body: JSON.stringify(decision),
  });
}

/** PATCH /api/zfs/receive/requests/{id}: what an allowed slot keeps. */
export function patchZFSReceiveRequest(id: string, keep: ZFSReplicaKeep): Promise<ZFSCodedEnvelope> {
  return fetchJSON(`/api/zfs/receive/requests/${encodeURIComponent(id)}`, {
    method: "PATCH",
    body: JSON.stringify({ keep }),
  });
}

/** GET /api/zfs/replica/local-pools, the pools of this server. */
export function listZFSLocalPools(): Promise<ZFSReplicaPool[]> {
  return fetchJSON("/api/zfs/replica/local-pools");
}

// A foreign-repo session reads another install's repository and persists
// nothing: it lives in the server's memory for 30 minutes, and the foreign key
// and location never reach the settings. The page closes it with foreignClose
// when it unmounts, so the key does not outlive the visit.

/** One restorable item (container, VM or file set) in a foreign repository,
 *  with all of its snapshots (oldest-first, as restic reports them). */
export interface ForeignItem {
  name: string;
  snapshots: Snapshot[];
  /** A container or VM the session has no readable definition of, as in a
   *  remote repository or an off-site copy. It cannot be recreated from here. */
  noDefinition?: boolean;
}

/** The foreign repository's contents grouped by domain, as ForeignInventory in
 *  internal/api/foreign.go sends them; the arrays are never null. */
export interface ForeignInventory {
  containers: ForeignItem[];
  vms: ForeignItem[];
  fileSets: ForeignItem[];
  /** Database dumps. They are not restored from here: the recovery kit says
   *  how to get one out with the restic CLI. */
  dbDumps: ForeignItem[];
  /** One entry per dataset tree, carrying the snapshots of every dataset
   *  below its root. */
  zfs: ForeignItem[];
}

export interface ForeignOpenResponse extends OkEnvelope {
  /** Opaque in-memory session id, needed by foreignRestore/foreignClose. */
  session?: string;
  inventory?: ForeignInventory;
}

/** POST /api/foreign/open: opens another instance's repository read-only
 *  with that instance's login password or APP_KEY. `location` is a path under
 *  the host mount root or a restic remote URL. A remote needs `creds`, the
 *  repository's own sign-in, since lending this instance's stored one to a
 *  typed URL would hand it to whoever runs that server. */
export function foreignOpen(
  location: string,
  key: string,
  creds?: CloudCreds,
): Promise<ForeignOpenResponse> {
  return fetchJSON("/api/foreign/open", {
    method: "POST",
    body: JSON.stringify({ location, key, creds: creds ?? null }),
  });
}

/** One repository a recovery kit names. `folder` is a local location below
 *  the host mount of the instance that wrote the kit, the form `foreignOpen`
 *  takes one in; a remote location has none. */
export interface RecoveryKitLocation {
  /** The section it belongs to. A named repository has none. */
  domain?: string;
  kind: "local" | "offsite" | "named" | "destination" | "shared";
  /** What a named repository or a destination was called, and the server
   *  that holds a shared repository. */
  name?: string;
  location: string;
  folder?: string;
  /** The server that wrote the kit held this shared repository. */
  held?: boolean;
}

/** What an uploaded recovery kit says. Its key stays on the server. `hasKey`
 *  is false for the kit an instance without encryption wrote before kits
 *  named the key in that case: its repositories can be read, its containers
 *  and VMs cannot be recreated from them. */
export interface RecoveryKitFacts {
  encrypted: boolean;
  hasKey: boolean;
  locations: RecoveryKitLocation[];
  /** The name of the server that wrote the kit. A kit of an older version
   *  names none. */
  server?: string;
  /** When the kit was written, in Unix seconds. */
  writtenAt?: number;
}

/** Why a kit cannot be used: it is sealed with age and came without the
 *  identity that opens it, it is another file, its key does not give the
 *  password printed beside it, it names no key, it names a key or a section
 *  twice, what was pasted is no age identity, or the identity is not the one
 *  the kit was sealed for. */
export type RecoveryKitRefusal =
  | "kit-sealed"
  | "not-a-kit"
  | "kit-key-broken"
  | "kit-no-key"
  | "kit-ambiguous"
  | "kit-identity"
  | "kit-not-for-identity";

type RecoveryKitAnswer<T> = Omit<OkEnvelope, "code"> & { code?: RecoveryKitRefusal } & T;

/** POST /api/recovery-kit/read: reads the text of a recovery kit and names
 *  the repositories in it. Nothing is stored. A kit sealed with age needs
 *  `identity`, the pasted line that starts with AGE-SECRET-KEY-1 or
 *  AGE-SECRET-KEY-PQ-1; the server uses it for this one request. */
export function readRecoveryKit(
  kit: string,
  identity?: string,
): Promise<RecoveryKitAnswer<{ kit?: RecoveryKitFacts }>> {
  return fetchJSON("/api/recovery-kit/read", { method: "POST", body: JSON.stringify({ kit, identity: identity ?? "" }) });
}

/** foreignOpen with the other instance's recovery kit in place of its typed
 *  APP_KEY. The key lives in the session as a typed one does. */
export function foreignOpenWithKit(
  location: string,
  kit: string,
  creds?: CloudCreds,
  identity?: string,
): Promise<RecoveryKitAnswer<ForeignOpenResponse>> {
  return fetchJSON("/api/foreign/open", {
    method: "POST",
    body: JSON.stringify({ location, kit, identity: identity ?? "", creds: creds ?? null }),
  });
}

/** One place an emergency tried its key on. "sign-in" is a remote place the
 *  emergency has no sign-in for; that comes back with the settings backup. */
export interface EmergencyPlace extends RecoveryKitLocation {
  state: "readable" | "missing" | "wrong-key" | "unreachable" | "sign-in";
}

/** Why a step of an emergency was refused: its 30 minutes are over, this
 *  server has backups of its own, it already uses that key, the key opened
 *  none of the places, backups were written under the key that was taken
 *  over, no password was typed, or the backup key is locked. */
export type EmergencyRefusal =
  | "emergency-ended"
  | "adopt-own-backups"
  | "adopt-same-key"
  | "adopt-nothing-readable"
  | "adopt-in-use"
  | "emergency-key"
  | "password-no-key"
  | "backup-key-locked"
  | "adopt-busy"
  | "sign-ins-exist"
  | SecretsRefusal
  | RecoveryKitRefusal;

/** The emergency in progress. It lives in the server's memory for 30 minutes
 *  and ends on finish, on cancel and with a restart. */
export interface EmergencySession {
  /** Names this emergency. Every request that acts on it carries it, and one
   *  that names an emergency another read replaced gets "emergency-ended". */
  id: string;
  source: "kit" | "typed" | "group";
  /** Whose kit the emergency reads and how old it is, to show before
   *  anything is taken over. Empty for a typed key. `ownerId` is set for a
   *  deposit, whose `server` and `writtenAt` were sealed into it by that
   *  install. `newerWith` names a member that lists a newer deposit of the
   *  same install than the one that was opened. */
  kit: { ownerId?: string; server?: string; writtenAt?: number; newerWith?: string };
  encrypted: boolean;
  places: EmergencyPlace[];
  /** Unix seconds. */
  expiresAt: number;
  /** The kit carries the shared sign-in of its remote places, which
   *  storeEmergencySignIns saves. */
  cloudSignIn: boolean;
  rcloneConfig: boolean;
  /** Which of this server's own sign-ins storing the kit's would replace.
   *  With either true, storeEmergencySignIns needs `replace`. */
  replaces: { cloudSignIn: boolean; rcloneConfig: boolean };
  /** This server had backups or settings of its own before the emergency,
   *  which going on would replace. */
  setUp: boolean;
  /** What adopting would be refused with, absent when it would go through. */
  refusal?: EmergencyRefusal;
}

/** What the old install had stored sealed that a settings restore during an
 *  emergency could not bring over, by kind. The person enters those again.
 *  "peers" are the passwords, logins and tokens of paired instances. */
export interface SealedLoss {
  count: number;
  kinds: Partial<
    Record<"cloud" | "rclone" | "registry" | "notifications" | "home-assistant" | "group" | "peers" | "other", number>
  >;
}

/** The key the backups are under and the emergency in progress. `undoable`
 *  says a key was taken over and no backup was written under it yet; undoing
 *  also puts the encryption setting back to what it was. `lost` stays until
 *  finishEmergency, also across the restart a settings restore ends in, and
 *  restoreConfig answers with the same list. */
export interface EmergencyState {
  backupKey: "own" | "adopted" | "locked";
  source?: "kit" | "typed" | "group";
  adoptedAt?: number;
  undoable: boolean;
  lost?: SealedLoss;
  session?: EmergencySession;
}

type EmergencyAnswer = Omit<OkEnvelope, "code"> & { code?: EmergencyRefusal; emergency?: EmergencyState };

/** GET /api/emergency. */
export function getEmergency(): Promise<EmergencyAnswer> {
  return fetchJSON("/api/emergency");
}

/** The newest snapshot (unix seconds) each entry has in its section's
 *  off-site copy: containers and file sets by name, VMs by libvirt name.
 *  `unread` names a section whose copy could not be listed, with the reason. */
export interface OffsiteEntries {
  containers: Record<string, number>;
  vms: Record<string, number>;
  fileSets: Record<string, number>;
  /** The source that reads each entry's newest snapshot. */
  from: {
    containers: Record<string, string>;
    vms: Record<string, string>;
    fileSets: Record<string, string>;
  };
  unread?: Record<string, string>;
}

/** POST /api/emergency/offsite-entries: what the off-site copies hold, for an
 *  emergency whose local backups went down with the old server. Each folder set
 *  in the answer has a row afterwards, which its restore goes by. */
export function emergencyOffsiteEntries(): Promise<OkEnvelope & { entries?: OffsiteEntries }> {
  return fetchJSON("/api/emergency/offsite-entries", { method: "POST", body: "{}" });
}

/** POST /api/emergency/offsite-open: opens one off-site copy of this server as
 *  a read-only session, for files that cannot be recreated from it. */
export function openOffsiteCopy(domain: "containers" | "vms", source: string): Promise<OkEnvelope & { session?: string }> {
  return fetchJSON("/api/emergency/offsite-open", { method: "POST", body: JSON.stringify({ domain, source }) });
}

/** POST /api/emergency/read with a recovery kit: starts an emergency and
 *  tries the kit's key on every place it names. Nothing is stored. */
export function readEmergencyKit(kit: string, identity?: string): Promise<EmergencyAnswer> {
  return fetchJSON("/api/emergency/read", { method: "POST", body: JSON.stringify({ kit, identity: identity ?? "" }) });
}

/** POST /api/emergency/read with the old server's login password, or its
 *  64-character key, and the one place its backups are at: a folder below the
 *  host mount or a restic address, with its sign-in. The answer's places are
 *  the sections found there, or the place itself when there are none. */
export function readEmergencyKey(key: string, place: string, creds?: CloudCreds): Promise<EmergencyAnswer> {
  return fetchJSON("/api/emergency/read", {
    method: "POST",
    body: JSON.stringify({ key, place, creds: creds ?? null }),
  });
}

/** POST /api/emergency/adopt: makes the key of the emergency the key of this
 *  server's backups and sets whether repositories carry a password. A paired
 *  phone's session gets "own-login-needed". */
export function adoptEmergencyKey(session: string): Promise<EmergencyAnswer> {
  return fetchKeyJSON("/api/emergency/adopt", { method: "POST", body: JSON.stringify({ session }) });
}

/** POST /api/emergency/sign-ins: saves the shared cloud sign-in and the
 *  rclone config the kit carries and answers with the places looked into
 *  again. Over sign-ins this server has of its own it answers
 *  "sign-ins-exist" unless `replace` is set; undoEmergency puts them back. */
export function storeEmergencySignIns(session: string, replace = false): Promise<EmergencyAnswer> {
  return fetchKeyJSON("/api/emergency/sign-ins", { method: "POST", body: JSON.stringify({ session, replace }) });
}

/** POST /api/emergency/try-again: looks into the places of the emergency again
 *  after a sign-in was entered by hand on this server. */
export function tryEmergencyPlacesAgain(session: string): Promise<EmergencyAnswer> {
  return fetchKeyJSON("/api/emergency/try-again", { method: "POST", body: JSON.stringify({ session }) });
}

/** POST /api/emergency/attach: gives this server the off-site targets of the
 *  places the kit names, each with the sign-in it opens with. */
export function attachEmergencyPlaces(session: string): Promise<EmergencyAnswer> {
  return fetchKeyJSON("/api/emergency/attach", { method: "POST", body: JSON.stringify({ session }) });
}

/** POST /api/emergency/finish: ends the emergency and keeps what it took
 *  over. After the restart a settings restore ends in, no emergency is left
 *  and the call only clears `lost`; the session it names is then ignored. */
export function finishEmergency(session: string): Promise<EmergencyAnswer> {
  return fetchJSON("/api/emergency/finish", { method: "POST", body: JSON.stringify({ session }) });
}

/** DELETE /api/emergency?session=: cancels the emergency before anything is
 *  taken over. It stores and undoes nothing. */
export function cancelEmergency(session: string): Promise<EmergencyAnswer> {
  return fetchJSON(`/api/emergency?session=${encodeURIComponent(session)}`, { method: "DELETE" });
}

/** POST /api/emergency/undo: puts the server back under its own key and its
 *  own sign-ins and ends any emergency, refused with "adopt-in-use" once
 *  backups were written and "adopt-busy" while one runs. */
export function undoEmergency(): Promise<EmergencyAnswer> {
  return fetchKeyJSON("/api/emergency/undo", { method: "POST" });
}

/** POST /api/foreign/close — drop the session immediately (call on
 *  leave/unmount). Closing an unknown/expired session is a harmless no-op. */
export function foreignClose(session: string): Promise<OkEnvelope> {
  return fetchJSON("/api/foreign/close", {
    method: "POST",
    body: JSON.stringify({ session }),
  });
}

/**
 * POST /api/foreign/restore — restore ONE item from an open foreign session.
 * ASYNC (see restore): the ack only confirms the detached job started; watch
 * the "container:/vm:/files:<item>" SSE key + the recorded run (kind
 * "restore") for the outcome. `snapshot` accepts "latest"; `target` (relative
 * subpath under the host mount) is REQUIRED for the files domain and, for the
 * vms domain, names the destination base the VM disks are remapped into
 * (<target>/<vm-name>/). An empty vms `target` lets the backend fall back to
 * the configured restore folder, then the local VM domains path.
 *
 * For the files domain, a non-empty `paths` selection restores ONLY those
 * subfolders/files of the set (the #123 case: pull one stack out of a
 * whole-appdata set) — `target` is then REQUIRED (foreign restores never write
 * in place). Omit `paths` (or pass an empty array) to restore the whole set.
 *
 * Unlike most endpoints this one answers validation failures with HTTP 400
 * and a held single-flight guard with HTTP 409 — both still carry the
 * {ok:false, error} envelope, so this parses the body on EVERY status instead
 * of using fetchJSON (which throws away the body text for non-2xx). An
 * expired session surfaces here as its clear backend message.
 */
export async function foreignRestore(req: {
  session: string;
  domain: "containers" | "vms" | "files" | "zfs";
  item: string;
  snapshot: string;
  confirm: boolean;
  target?: string;
  paths?: string[];
  /** containers domain: confirm overwriting a non-empty destination that may
   *  belong to a different container (#125). Default off; the backend refuses
   *  without it. */
  overwrite?: boolean;
  /** zfs domain: restore every dataset of the snapshot's run, each into its
   *  own subfolder of `target`. */
  wholeTree?: boolean;
  /** containers domain: the network to create the container on when this
   *  host lacks its own. The backend refuses without it in that case. */
  network?: string;
  /** vms domain: the pool the VM's zvols go into when this host lacks their
   *  own. The backend refuses a pool that is not on this host. */
  zvolPool?: string;
  /** containers and vms: restore the item's files into `target` instead of
   *  recreating it, for an item the session has no definition of. */
  toFolder?: boolean;
}): Promise<OkEnvelope & { started?: boolean }> {
  const res = await fetch(withinBase("/api/foreign/restore"), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(req),
  });
  try {
    return (await res.json()) as OkEnvelope & { started?: boolean };
  } catch {
    throw new ApiError(res.status, failureOf(res.status).message);
  }
}

/** POST /api/foreign/files: list the files of one file set's or one dataset's
 *  snapshot in an open foreign session, so the Recovery card can offer a
 *  subfolder/file picker before a selective foreign restore (#123). Read-only;
 *  `snapshot` accepts "latest". The foreign, session-scoped twin of
 *  listSnapshotFilesFileSet. */
export function listForeignFiles(
  session: string,
  item: string,
  snapshot: string,
  domain: "files" | "zfs" = "files"
): Promise<ListFilesResponse> {
  return fetchJSON("/api/foreign/files", {
    method: "POST",
    body: JSON.stringify({ session, domain, item, snapshot }),
  });
}

/** One non-appdata bind of a foreign container whose source pool is not mounted
 *  on this host (#125): after a cross-pool restore the recreated container's bind
 *  would land on empty/missing storage. Appdata binds are remapped automatically
 *  and never appear here. */
export interface ForeignBindWarning {
  host: string;
  container: string;
}

/** POST /api/foreign/container-warnings — the foreign container's non-appdata
 *  binds that point at a pool this host lacks, so the Recovery card can warn the
 *  operator to fix them in the template after a cross-pool restore. Read-only. */
export function foreignContainerWarnings(
  session: string,
  item: string
): Promise<
  OkEnvelope & {
    warnings?: ForeignBindWarning[];
    /** The container's network when this host lacks it, else "". */
    missingNetwork?: string;
    /** The networks it can be restored onto instead. */
    networks?: string[];
  }
> {
  return fetchJSON("/api/foreign/container-warnings", {
    method: "POST",
    body: JSON.stringify({ session, item }),
  });
}

/** POST /api/foreign/vm-pools: the ZFS pool a foreign VM's disks sat in when
 *  this host lacks it, else "", and the pools they can go into instead. */
export function foreignVMPools(
  session: string,
  item: string
): Promise<OkEnvelope & { missingPool?: string; pools?: ZFSReplicaPool[] }> {
  return fetchJSON("/api/foreign/vm-pools", {
    method: "POST",
    body: JSON.stringify({ session, item }),
  });
}

// ---------------------------------------------------------------------------
// Receiver dashboard API — READ-ONLY monitoring of an append-only off-site repo
// that ANOTHER BombVault instance pushes to. Matches internal/api/receiver_*.go.
// Repos are opened read-only with the sending instance's restic password,
// which arrives over the pairing group; it is sealed at rest and never
// returned.
// ---------------------------------------------------------------------------

/** The stored config + last-check verdict of a received repo (never the
 *  password). */
export interface ReceivedRepoView {
  id: string;
  name: string;
  /** restic location verbatim (rest:/s3:/rclone:/local path). */
  repo: string;
  /** Dead-mans-switch window in hours; a source with no newer snapshot inside
   *  this window raises the "no backup received" alert. */
  deadManHours: number;
  /** Integrity-check cadence ("" server-defaults to "daily 04:00"; "off"
   *  disables scheduled checks; else the shared schedule grammar). */
  checkCadence: string;
  /** restic check --read-data-subset percent, 0..100; 0 = structural only. */
  readDataPercent: number;
  /** Unix seconds of the last integrity check; 0 = never. */
  lastCheckAt: number;
  /** null = never checked, else whether the last check passed. */
  lastCheckOk: boolean | null;
  lastCheckError: string;
  lastCheckReadData: boolean;
  enabled: boolean;
  createdAt: number;
  sortOrder: number;
  /** The saved sign-in for the storage the repository lies on, "" for none. */
  credsRef: string;
  /** The sending instance in the pairing group. */
  memberId: string;
  /** Set up before pairing existed: pair it with its instance again. */
  needsPairing: boolean;
}

/** A received repo PLUS the live read-only status attached by the list endpoint. */
export interface ReceivedRepoStatus extends ReceivedRepoView {
  /** Newest snapshot time (RFC3339 as restic reports); "" if none/unreachable. */
  lastReceived: string;
  snapshotCount: number;
  /** False when the repo could not be opened read-only. */
  reachable: boolean;
}

/** The create/update request body. Naming a member pairs the repo with it; on
 *  PUT an empty memberId keeps the stored password. */
export interface ReceivedRepoInput {
  name: string;
  repo: string;
  memberId: string;
  credsRef: string;
  deadManHours: number;
  checkCadence: string;
  readDataPercent: number;
  enabled: boolean;
  sortOrder: number;
}

/** One backup source (host + item) received into the repo. */
export interface ReceiverSource {
  host: string;
  item: string;
  snapshotCount: number;
  /** Newest snapshot time for this source (RFC3339 as restic reports). */
  lastReceived: string;
  totalSize: number;
}

/** The received repo's contents grouped by source, plus repo-wide totals. */
export interface ReceiverInventory {
  sources: ReceiverSource[];
  snapshotCount: number;
  lastReceived: string;
  totalSize: number;
}

/** The verdict of an independent restic check on the receiving hardware. */
export interface ReceiverCheckResult {
  ok: boolean;
  error: string;
  ranReadData: boolean;
  at: number;
}

/* ---------------------------------------------------------------------------
 * Pull sources (#227): repositories belonging to OTHER instances that this box
 * fetches snapshots out of. The mirror image of off-site replication.
 * ------------------------------------------------------------------------- */

/** A configured pull source. The stored restic password is never returned. */
export interface PullSourceView {
  id: string;
  name: string;
  repo: string;
  credsRef: string;
  /** Which local repository the pulled snapshots land in. */
  domain: string;
  cadence: string;
  limitDownload: number;
  limitUpload: number;
  lastPullAt: number;
  /** null = never pulled. */
  lastPullOk: boolean | null;
  lastPullError: string;
  snapshotsPulled: number;
  enabled: boolean;
  createdAt: number;
  sortOrder: number;
  /** The source instance in the pairing group. */
  memberId: string;
  /** Set up before pairing existed: pair it with its instance again. */
  needsPairing: boolean;
}

/** The create/update request body. Naming a member pairs the source with it;
 *  on PUT an empty memberId keeps the stored password. */
export interface PullSourceInput {
  name: string;
  repo: string;
  memberId: string;
  credsRef: string;
  domain: string;
  cadence: string;
  limitDownload: number;
  limitUpload: number;
  enabled: boolean;
  sortOrder: number;
}

/** GET /api/pull/sources: every configured source. */
export function listPullSources(): Promise<OkEnvelope & { sources?: PullSourceView[] }> {
  return fetchJSON("/api/pull/sources");
}

/** POST /api/pull/sources: register a source. The server opens it read-only
 *  before it saves anything, so a mistyped location is refused here
 *  rather than at four in the morning. */
export function createPullSource(in_: PullSourceInput): Promise<OkEnvelope & { source?: PullSourceView }> {
  return fetchJSON("/api/pull/sources", {
    method: "POST",
    body: JSON.stringify(in_),
  });
}

/** PUT /api/pull/sources/{id} - update a source (an empty memberId keeps the
 *  stored password). */
export function updatePullSource(
  id: string,
  in_: PullSourceInput
): Promise<OkEnvelope & { source?: PullSourceView }> {
  return fetchJSON(`/api/pull/sources/${encodeURIComponent(id)}`, {
    method: "PUT",
    body: JSON.stringify(in_),
  });
}

/** DELETE /api/pull/sources/{id}: drop the row only. Neither repository is
 *  touched: the source belongs to somebody else, and what was already pulled
 *  belongs to this box and stays. */
export function deletePullSource(id: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/pull/sources/${encodeURIComponent(id)}`, { method: "DELETE" });
}

/** POST /api/pull/sources/{id}/test: open the source read-only and report
 *  whether it answers, without pulling anything. */
export function testPullSource(id: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/pull/sources/${encodeURIComponent(id)}/test`, { method: "POST" });
}

/** POST /api/pull/sources/{id}/run: pull now. Answers with how many snapshots
 *  the copy was asked to carry. */
/** POST /api/pull/sources/{id}/open: opens what was fetched from a source as a
 *  read-only session under this server's own key. */
export function openPulledCopy(id: string): Promise<ForeignOpenResponse> {
  return fetchJSON(`/api/pull/sources/${encodeURIComponent(id)}/open`, { method: "POST", body: "{}" });
}

/** Another server's part of a shared repository: the host its backups carry
 *  there, how many entries it has and when the newest backup was written.
 *  `name` is missing for a host no member this server knows writes under,
 *  and `error` says why the repository could not be read. */
export interface SharedOtherServer {
  repo: string;
  host: string;
  name?: string;
  entries: number;
  newest?: number;
  error?: string;
}

/** GET /api/shared-repo/others: the other servers whose backups lie in the
 *  shared repositories this server takes part in. */
export function listSharedOthers(): Promise<OkEnvelope & { servers?: SharedOtherServer[] }> {
  return fetchJSON("/api/shared-repo/others");
}

/** POST /api/shared-repo/others/open: opens the backups host wrote into the
 *  shared repository as a read-only session under this server's own key. */
export function openSharedOther(repo: string, host: string): Promise<ForeignOpenResponse> {
  return fetchJSON("/api/shared-repo/others/open", { method: "POST", body: JSON.stringify({ repo, host }) });
}

export function runPullSource(id: string): Promise<OkEnvelope & { snapshots?: number }> {
  return fetchJSON(`/api/pull/sources/${encodeURIComponent(id)}/run`, { method: "POST" });
}

/** GET /api/receiver/repos — every registered received repo with live status. */
export function listReceivedRepos(): Promise<OkEnvelope & { repos?: ReceivedRepoStatus[] }> {
  return fetchJSON("/api/receiver/repos");
}

/** POST /api/receiver/repos: register a received repo. The server fetches the
 *  sending member's restic password over the group and probes the repo
 *  read-only before saving; an unopenable repo is rejected and nothing is
 *  persisted. */
export function createReceivedRepo(
  input: ReceivedRepoInput
): Promise<OkEnvelope & { repo?: ReceivedRepoView }> {
  return fetchJSON("/api/receiver/repos", {
    method: "POST",
    body: JSON.stringify(input),
  });
}

/** PUT /api/receiver/repos/{id}: update a received repo (an empty memberId
 *  keeps the stored password). Unknown id answers 404 {ok:false}. */
export function updateReceivedRepo(
  id: string,
  input: ReceivedRepoInput
): Promise<OkEnvelope & { repo?: ReceivedRepoView }> {
  return fetchJSON(`/api/receiver/repos/${encodeURIComponent(id)}`, {
    method: "PUT",
    body: JSON.stringify(input),
  });
}

/** DELETE /api/receiver/repos/{id} — drop the DB row + its alert state only; the
 *  received repo on disk is never touched. */
export function deleteReceivedRepo(id: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/receiver/repos/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
}

/** GET /api/receiver/repos/{id}/inventory — the snapshot inventory grouped by
 *  source (read-only). Unknown id answers 404 {ok:false}. */
export function receiverInventory(
  id: string
): Promise<OkEnvelope & { inventory?: ReceiverInventory }> {
  return fetchJSON(`/api/receiver/repos/${encodeURIComponent(id)}/inventory`);
}

/** POST /api/receiver/repos/{id}/check[?readData=true] — run an independent
 *  restic check on the receiving hardware now and persist the verdict. It does
 *  NOT itself fire an integrity alert (the scheduled run drives alerting). */
export function checkReceivedRepo(
  id: string,
  readData = false
): Promise<OkEnvelope & { result?: ReceiverCheckResult }> {
  const qs = readData ? "?readData=true" : "";
  return fetchJSON(`/api/receiver/repos/${encodeURIComponent(id)}/check${qs}`, {
    method: "POST",
  });
}

/** The append-only rest-server this instance runs for its group. */
export interface ReceiverServer {
  containerName: string;
  /** Relative to the host data mount, as it was picked. */
  folder: string;
  hostPath: string;
  port: number;
  /** The login for someone outside the group. */
  user: string;
  /** The address set for members to reach it at, empty to leave it to the check. */
  host: string;
  /** The server's address without a login, empty while needsHost. */
  url: string;
  /** Where nodes reach the server, empty while none is set. */
  nodeUrl?: string;
  /** Whether nodes are given a certificate to trust it by. */
  nodeCa?: boolean;
  /** No check found the server at an IP address members can be given, so the
   *  address has to be set. */
  needsHost?: boolean;
  createdAt: number;
  /** False once the container is gone from Docker. */
  present: boolean;
  check: "" | "protected" | "unprotected" | "inconclusive";
  checkDetail: string;
  checkedAt: number;
  /** The group members that fetched a login of their own. */
  logins: ReceiverLogin[];
}

export interface ReceiverLogin {
  memberId: string;
  name: string;
  user: string;
  createdAt: number;
}

export interface ReceiverServerInput {
  folder: string;
  port: number;
  host: string;
}

export function getReceiverServer(): Promise<
  OkEnvelope & { server?: ReceiverServer | null; defaultPort?: number; hostMountRoot?: string }
> {
  return fetchJSON("/api/receiver/server");
}

/** POST /api/receiver/server creates and starts the server. The password comes
 *  back this once; template says whether the Unraid template is on the flash
 *  drive ("written"), has to be downloaded ("download"), or does not apply. */
export function setUpReceiverServer(
  input: ReceiverServerInput
): Promise<OkEnvelope & { server?: ReceiverServer; password?: string; template?: "written" | "download" | "none" }> {
  return fetchJSON("/api/receiver/server", { method: "POST", body: JSON.stringify(input) });
}

export function checkReceiverServer(): Promise<OkEnvelope & { server?: ReceiverServer }> {
  return fetchJSON("/api/receiver/server/check", { method: "POST" });
}

/** Sets the address members reach the server at, empty to leave it to the
 *  check, and checks the server again. */
export function setReceiverServerHost(host: string): Promise<OkEnvelope & { server?: ReceiverServer }> {
  return fetchJSON("/api/receiver/server/host", { method: "PUT", body: JSON.stringify({ host }) });
}

/** Stops offering the server to the group. The container and its data stay. */
export function forgetReceiverServer(): Promise<OkEnvelope> {
  return fetchJSON("/api/receiver/server", { method: "DELETE" });
}

/** Takes a member's login off the server. What it copied stays in the folder. */
export function revokeReceiverLogin(memberId: string): Promise<OkEnvelope & { server?: ReceiverServer }> {
  return fetchJSON(`/api/receiver/server/logins/${encodeURIComponent(memberId)}`, { method: "DELETE" });
}

export const RECEIVER_TEMPLATE_URL = withinBase("/api/receiver/server/template");

/** Sets where nodes reach the receiving server, and the certificate they
 *  trust it by, both empty to take nodes off it. An http:// address is
 *  refused unless it is a private one, such as a VPN's. */
export function setReceiverNodeAddress(url: string, caPem: string): Promise<OkEnvelope & { nodeUrl?: string }> {
  return fetchJSON("/api/receiver/node-address", { method: "PUT", body: JSON.stringify({ url, caPem }) });
}

/** A node from GET /api/nodes: a BombVault without a web interface, on a VPS
 *  for example, that this instance backs up through. */
export interface NodeView {
  id: string;
  name: string;
  createdAt: number;
  /** When the node first answered and took this instance as its home, 0 until then. */
  adoptedAt: number;
  /** "releasing" while the node has not heard yet that it was let go. */
  state?: "releasing";
  /** Where its backups go: the receiving server, a storage location or the
   *  node itself. */
  placement?: NodePlaceKind;
  /** The receiving server's address for nodes, the storage location's name, or
   *  the address of a node that keeps its own backups. */
  placementTarget?: string;
  online: boolean;
  lastSeen?: number;
  version?: string;
  /** When this instance starts the backups of each section, "off" or empty for never. */
  containersCadence: string;
  filesCadence: string;
  /** When the newest backup this instance knows of finished on the node. */
  lastBackup?: number;
  /** Entries whose backups fail, and repositories the receiver watch is worried about. */
  failures: number;
  /** Critical and warning anomalies the node had open when last asked. */
  anomalies: number;
  /** Whether this instance copies the node's backups to its own storage
   *  locations, and their names. */
  copyOnward?: boolean;
  copiesTo?: string[];
  /** "computer" for a desktop or laptop with the desktop app, which backs up
   *  folders only, and "server" for any other. */
  kind?: NodeKind;
  /** The system the node runs on as it names itself, such as "Debian 12"
   *  or "Windows 11". */
  os?: string;
  /** Why the node holds back a backup that is due, absent while nothing
   *  stops it. */
  waiting?: NodeWaiting;
  /** False for an instance that joined with the phrase and still plans its
   *  own backups. This instance plans it once someone here allows it. */
  planned?: boolean;
  /** "phrase" for an instance adopted from the group, "compose" for a node
   *  paired by its compose file. */
  paired?: "phrase" | "compose";
}

export type NodeKind = "server" | "computer";

/** What keeps a node from starting a backup: a computer runs on battery, is
 *  on a metered network, was paused by the person at it, or cannot reach the
 *  place its backups go from the network it is on. An instance that took a
 *  lost node's place waits until this server may plan it. */
export type NodeWaiting = "battery" | "metered" | "paused" | "unreachable" | "plan";

export type NodePlaceKind = "receiver" | "location" | "node";

/** The sections of a node, each with its own schedule. */
export type NodeSection = "containers" | "files";

/** Whether the node reached the repository of one section where it was sent. */
export interface NodeReach {
  domain: string;
  reached: boolean;
  detail?: string;
}

/** Where a node's backups go. At a storage location the node signs in with
 *  a saved sign-in of its own, never the one this instance writes with, and a
 *  node that keeps them itself is fetched from at address. */
export type NodePlacement = { kind: "receiver" } | { kind: "location"; location: string; signIn: string } | { kind: "node"; address: string };

export function listNodes(): Promise<OkEnvelope & { nodes?: NodeView[] }> {
  return fetchJSON("/api/nodes");
}

/** An instance of the group and whether this one can plan it: open to it, a
 *  node of another server or of this one already, or a server with nodes of
 *  its own. deployment is "desktop" on a computer. */
export interface NodeCandidate {
  memberId: string;
  name: string;
  deployment: string;
  state: "open" | "taken" | "yours" | "standalone";
  /** True for an instance this one let go, which it can add again. */
  released?: boolean;
}

export function listNodeCandidates(): Promise<OkEnvelope & { candidates?: NodeCandidate[] }> {
  return fetchJSON("/api/nodes/candidates");
}

/** Adopts an instance of the group as a node. One that runs on its own goes
 *  on with its own plan until setNodePlanned lets this instance plan it. */
export function adoptMember(memberId: string): Promise<OkEnvelope & { node?: NodeView }> {
  return fetchJSON("/api/nodes", { method: "POST", body: JSON.stringify({ memberId }) });
}

/** POST /api/nodes/{id}/replace has the instance of the group under memberId
 *  take the place of node id, set up anew, with that node's key. */
export function replaceNode(id: string, memberId: string): Promise<OkEnvelope & { node?: NodeView }> {
  return fetchJSON(`/api/nodes/${encodeURIComponent(id)}/replace`, { method: "POST", body: JSON.stringify({ memberId }) });
}

/** Lets this instance plan the backups of an instance that joined with the
 *  phrase, or hands them back to the instance itself. */
export function setNodePlanned(id: string, planned: boolean): Promise<OkEnvelope> {
  return fetchJSON(`/api/nodes/${encodeURIComponent(id)}/planned`, { method: "PUT", body: JSON.stringify({ planned }) });
}

/** Lets a node go. told is false while it is away; it hears once it is back. */
export function releaseNode(id: string): Promise<OkEnvelope & { told?: boolean }> {
  return fetchJSON(`/api/nodes/${encodeURIComponent(id)}`, { method: "DELETE" });
}

/** Sets when this instance starts the backups of a node's sections. A section
 *  left out keeps its schedule. */
export function setNodeSchedule(id: string, schedule: Partial<Record<NodeSection, string>>): Promise<OkEnvelope> {
  return fetchJSON(`/api/nodes/${encodeURIComponent(id)}/schedule`, { method: "PUT", body: JSON.stringify(schedule) });
}

/** The answer to a placement. A placement this instance could not reach the
 *  node's rest-server for names its address and port, and how long it tried. */
export type NodePlaceResult = OkEnvelope & { reach?: NodeReach[]; warning?: string; address?: string; port?: string; seconds?: number };

/** Switches whether this instance copies a node's backups to its own storage
 *  locations along with its own. */
export function setNodeCopyOnward(id: string, on: boolean): Promise<OkEnvelope> {
  return fetchJSON(`/api/nodes/${encodeURIComponent(id)}/copy-onward`, { method: "PUT", body: JSON.stringify({ on }) });
}

export function placeNode(id: string, placement: NodePlacement): Promise<NodePlaceResult> {
  return fetchJSON(`/api/nodes/${encodeURIComponent(id)}/placement`, { method: "POST", body: JSON.stringify(placement) });
}

/** A server that copies into a shared repository. */
export interface SharedMember {
  memberId: string;
  name: string;
  /** The restic host its snapshots carry. */
  host: string;
  /** Its keys in the repository, on the owner only. */
  keys?: string[];
  /** Unix seconds, on the owner only. */
  lastSnapshotAt?: number;
  /** The owner itself, which copies its own backups in. */
  self?: boolean;
}

/** A member's ask to join, open or allowed until the member added its own key. */
export interface SharedJoinAsk {
  memberId: string;
  name: string;
  host: string;
  state: "asked" | "allowed";
  askedAt: number;
  /** When an allowed join loses its one-time key and login, in Unix seconds. */
  expiresAt?: number;
}

/** The shared repository this instance holds for its group, beside its
 *  receiving server. Only this instance prunes it. */
export interface SharedServer {
  containerName: string;
  folder: string;
  hostPath: string;
  port: number;
  user: string;
  repo: string;
  /** Where members reach the repository, empty while needsHost. */
  url: string;
  needsHost: boolean;
  createdAt: number;
  present: boolean;
  check: "" | "protected" | "unprotected" | "inconclusive";
  checkDetail: string;
  checkedAt: number;
  members: SharedMember[];
  joins: SharedJoinAsk[];
  /** This instance copies its own backups in as well. */
  copiesIn: boolean;
  /** Names the repository in the routes of its upkeep. */
  id: string;
  /** The servers that left, whose backups are still there. */
  former: SharedFormer[];
}

/** A server that left a shared repository, with what it left there as far
 *  as restic answered. */
export interface SharedFormer {
  host: string;
  name: string;
  leftAt: number;
  snapshots: number;
  forgetError?: string;
  /** Its backups are being forgotten right now. */
  forgetting: boolean;
}

export type SharedMembershipState = "asked" | "allowed" | "refused" | "expired" | "joined" | "removed";

/** A shared repository of another member this instance copies into or asked to join. */
export interface SharedMembership {
  ownerId: string;
  ownerName: string;
  state: SharedMembershipState;
  repo?: string;
  askedAt: number;
  joinedAt?: number;
  /** The other members, without this instance. */
  together: SharedMember[];
  /** When the last copy there that went through began, and when a later one
   *  began that waited while the owner tidied up, in Unix seconds. */
  lastCopyAt?: number;
  deferredAt?: number;
  /** What the owner last measured, and when it said it tidies up next. */
  space?: SharedSpace;
  nextWindow?: number;
  /** A new address the server that took the repository over named, which
   *  this instance has not followed yet, and why. */
  move?: SharedMove;
}

export interface SharedMove {
  holder: string;
  /** The new address without the login, empty when none was usable. */
  repo: string;
  reason: string;
  at: number;
}

/** A member's shared repository as the destination wizard offers it. */
export interface SharedOffer extends GroupReceiver {
  /** How far this instance got with joining it. */
  state?: SharedMembershipState;
}

/** This server's part as a holder in a shared repository: the server that
 *  said it took the repository over, and the servers that have still to hear
 *  that this one holds it. */
export interface SharedHolding {
  repo: string;
  takenBy?: string;
  takenAt?: number;
  stillToTell?: string[];
  /** Keys of checks of other servers left in a repository this server holds. */
  proofKeys?: number;
}

export function getSharedRepo(): Promise<
  OkEnvelope & { server?: SharedServer | null; defaultPort?: number; memberships?: SharedMembership[]; holdings?: SharedHolding[] }
> {
  return fetchJSON("/api/shared-repo");
}

/** POST /api/shared-repos/{id}/take-back: holds the shared repository again
 *  after another server said it took it over, and tells the others. */
export function takeBackSharedRepo(id: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/shared-repos/${encodeURIComponent(id)}/take-back`, { method: "POST" });
}

export function setUpSharedRepo(input: { folder: string; port: number }): Promise<OkEnvelope & { server?: SharedServer }> {
  return fetchJSON("/api/shared-repo", { method: "POST", body: JSON.stringify(input) });
}

/** Ends the shared repository this server holds and leaves its files; `untold`
 *  names the servers that could not be told yet. */
export function giveUpSharedRepo(): Promise<OkEnvelope & { untold?: string[] }> {
  return fetchJSON("/api/shared-repo", { method: "DELETE" });
}

export function checkSharedRepo(): Promise<OkEnvelope & { server?: SharedServer }> {
  return fetchJSON("/api/shared-repo/check", { method: "POST" });
}

/** told says whether the member heard the answer now; one that did not hears
 *  it when it asks next. */
export function decideSharedJoin(
  memberId: string,
  decision: "allow" | "refuse"
): Promise<OkEnvelope & { server?: SharedServer; told?: boolean }> {
  return fetchJSON(`/api/shared-repo/joins/${encodeURIComponent(memberId)}/${decision}`, { method: "POST" });
}

/** Takes the member's key and login away. Its snapshots stay. */
export function removeSharedMember(memberId: string): Promise<OkEnvelope & { server?: SharedServer; told?: boolean }> {
  return fetchJSON(`/api/shared-repo/members/${encodeURIComponent(memberId)}`, { method: "DELETE" });
}

/** Lets this instance copy its own backups into the shared repository it
 *  holds, from the folder and without a login. */
export function copyIntoOwnSharedRepo(): Promise<OkEnvelope & { server?: SharedServer }> {
  return fetchJSON("/api/shared-repo/own-copies", { method: "POST" });
}

/** Starts forgetting every backup a server that left has in the shared
 *  repository. name is its name as the person typed it. */
export function forgetSharedFormer(id: string, host: string, name: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/shared-repos/${encodeURIComponent(id)}/former/${encodeURIComponent(host)}/forget`, {
    method: "POST",
    body: JSON.stringify({ name }),
  });
}

export function listSharedOffers(): Promise<OkEnvelope & { offers?: SharedOffer[] }> {
  return fetchJSON("/api/shared-repo/offers");
}

/** Asks the owner to let this instance in. An owner that allowed it already
 *  answers "joined". */
export function joinSharedRepo(ownerId: string): Promise<OkEnvelope & { state?: SharedMembershipState }> {
  return fetchJSON(`/api/shared-repo/offers/${encodeURIComponent(ownerId)}/join`, { method: "POST" });
}

export function leaveSharedRepo(ownerId: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/shared-repo/offers/${encodeURIComponent(ownerId)}/leave`, { method: "POST" });
}

/** The rules the owner of a shared repository keeps it by. Until keepSet,
 *  each section ages by the owner's own off-site rules. */
export interface SharedUpkeepRules {
  keep: RetentionKeep;
  keepSet: boolean;
  pruneCadence: string;
  pruneHours: number;
  maxUnused: number;
  checkSubset: number;
}

/** What a shared repository holds and what each server's backups use of it. */
export interface SharedSpace {
  at: number;
  total: number;
  hosts: { host: string; name: string; bytes: number }[];
  /** When the owner's next prune window opens, as it last said. */
  nextWindow?: number;
}

/** A shared repository this server is in, with its upkeep. A member sees the
 *  space alone; the owner sees its rules and last passes as well. */
export interface SharedUpkeep {
  id: string;
  location: string;
  role: "owner" | "member";
  members: { host: string; name: string }[];
  rules?: SharedUpkeepRules;
  forget?: { at: number; forgotten: number; skipped?: string[]; unknown?: string[]; error?: string };
  prune?: { at: number; seconds: number; postponed?: string[]; error?: string; checked: boolean; checkError?: string };
  space?: SharedSpace;
  /** When the next tidy-up window opens, in Unix seconds. */
  nextWindow?: number;
  running: boolean;
}

export function getSharedUpkeep(): Promise<OkEnvelope & { repos?: SharedUpkeep[] }> {
  return fetchJSON("/api/shared-repos/upkeep");
}

export function setSharedUpkeepRules(id: string, rules: SharedUpkeepRules): Promise<OkEnvelope> {
  return fetchJSON(`/api/shared-repos/${encodeURIComponent(id)}/upkeep`, { method: "PUT", body: JSON.stringify(rules) });
}

/** Starts a tidy-up of the shared repository at once. It runs on in the
 *  background, and the listing says while it does. */
export function runSharedUpkeep(id: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/shared-repos/${encodeURIComponent(id)}/upkeep/run`, { method: "POST" });
}

// Pairing group API. Instances that share a twelve-word phrase form a group;
// members on one network talk directly, the others over a relay, and every
// call between them is sealed under a key derived from the phrase.

/** Another instance in the group that is reachable now. */
export interface GroupMember {
  id: string;
  name: string;
  version: string;
  /** Its calls travel over a Yggdrasil link past the relay. */
  linked?: boolean;
  /** Announced itself on this network, so calls go to it directly. */
  direct: boolean;
  /** Connected to the same relay. */
  relay: boolean;
  /** Where it takes direct calls; "" when none is known. */
  address: string;
  /** "android" for the app; absent for an instance. */
  kind?: string;
  /** How an instance last said it runs: "container", "desktop" or "server". */
  deployment?: string;
  /** The system it runs on as it names itself, such as "Unraid 7.2". */
  os?: string;
}

/** A device that asked to join the group, or an instance this one waits
 *  for, by its id in the group. */
export interface WaitingMember {
  id: string;
  name: string;
  /** "android" for the app; absent for an instance. */
  kind?: string;
  /** How an instance last said it runs: "container", "desktop" or "server". */
  deployment?: string;
  /** Its key's fingerprint, to compare with what the device shows. */
  fingerprint?: string;
  online: boolean;
  /** This instance waits for that one to let it in. */
  there?: boolean;
}

/** A member of the group that is not in reach now, as it last said who it is. */
export interface AwayMember {
  id: string;
  name: string;
  /** "android" for the app; absent for an instance. */
  kind?: string;
  /** How an instance last said it runs: "container", "desktop" or "server". */
  deployment?: string;
  /** Where it took direct calls; "" when none is known. */
  address: string;
  /** Unix seconds. */
  lastSeen: number;
}

/** A device the pairing let in before the fortress that did not follow it
 *  there. It carries no address, since the owner finds it by its name. */
export interface LeftBehindMember {
  id: string;
  name: string;
  /** "android" for a phone, absent for an instance. */
  kind?: string;
  /** How an instance last said it runs: "container", "desktop" or "server". */
  deployment?: string;
}

export type RelayMode = "project" | "own";

export interface RelayState {
  mode: RelayMode;
  /** The own relay's address, kept while another mode is picked. */
  url: string;
  /** The project relay's address, for the page to show. */
  projectUrl: string;
  connected: boolean;
  /** The fortress dials the relay, so `connected` is its link and not the pairing's. */
  fortress: boolean;
  /** This instance serves a relay under /relay/connect. */
  serve: boolean;
  /** Where the others reach the relay served here. Without it they hear of
   *  none and stay on theirs. */
  serveUrl: string;
  /** The others can reach this instance at all, which the desktop app's cannot. */
  canServe: boolean;
  /** How many instances use this one as their relay right now. */
  serveClients: number;
  /** What the relay carried for the group today, in bytes, and the most it
   *  lets through a day, 0 for no limit. Absent while the relay has said nothing. */
  usage?: { used: number; daily: number };
  /** The instance of the group whose served relay this one is connected to
   *  and calls over first. Absent while it follows none. */
  follows?: string;
}

export interface GroupState extends OkEnvelope {
  active: boolean;
  instanceId: string;
  name: string;
  /** A login password is set. Without one the phrase can be neither made,
   *  shown nor entered. */
  passwordSet: boolean;
  members: GroupMember[];
  /** The members that were in reach once and are not now, kept until they
   *  are removed. */
  away: AwayMember[];
  /** The group may still be coming back after a restart, so a member that is
   *  away is not known to be gone yet. */
  settling: boolean;
  relay: RelayState;
  /** Seconds since this instance created or joined its group, by the
   *  server's clock; 0 outside a group. */
  joinedAgo: number;
  /** Another member has shown up since this instance entered the group. */
  memberSeen: boolean;
  /** The group's phrase was made here rather than entered. */
  createdHere: boolean;
  /** The devices that wait for somebody here to let them in, and the
   *  instances this one waits for. */
  waiting: WaitingMember[];
  /** The group moved into the fortress and runs on its phrase. */
  fortress?: boolean;
  /** The members that have not followed it there yet. */
  oldPhrase?: string[];
  /** The devices that had not followed when the old phrase closed, 30 days
   *  after the move at the latest. None of them is among the away ones. */
  behind?: LeftBehindMember[];
  /** This instance's key as another one shows it while it waits there. */
  fingerprint?: string;
  /** The member that plans this instance's backups, absent while it plans
   *  its own. */
  plannedBy?: string;
  /** The devices that hold the phrase but still run an older version, which
   *  no member reaches until they are updated. */
  older?: string[];
  /** This instance's own address on the local network, as announced to
   *  members: learned from the browser, or a last-resort LAN guess. */
  selfAddress: string;
  /** The addresses this instance found for itself, read-only: its IPv4
   *  addresses on the local network (no loopback, no link-local, no
   *  container bridges), then its mDNS host name ("bombvault.local") while
   *  it announces itself. */
  ownAddresses: string[];
}

/** Why a phrase did not decode, with the word at fault. */
export interface PhraseRefusal extends OkEnvelope {
  reason?: "word_count" | "unknown_word" | "checksum";
  word?: string;
  position?: number;
  count?: number;
}

/** A repository location a member offers for receiver and pull pairing. */
export interface MemberRepo {
  domain: string;
  name: string;
  location: string;
}

/** GET /api/group: whether this instance is paired, its members and relay. */
export function getGroup(): Promise<GroupState> {
  return fetchJSON("/api/group");
}

/** POST /api/group/phrase: start a group. The answer carries the phrase, the
 *  only time it comes without entering the password again. */
export function createPhrase(forKind?: NodeKind): Promise<OkEnvelope & { phrase?: string; group?: GroupState }> {
  return fetchJSON("/api/group/phrase", { method: "POST", body: JSON.stringify(forKind ? { for: forKind } : {}) });
}

/** POST /api/group/phrase/show: the phrase again, after a fresh sign-in.
 *  forKind names the kind of instance it is shown to add, for the log. */
export function showPhrase(forKind?: NodeKind): Promise<OkEnvelope & { phrase?: string }> {
  return fetchJSON("/api/group/phrase/show", { method: "POST", body: JSON.stringify(forKind ? { for: forKind } : {}) });
}

/** DELETE /api/group/phrase/show: the window that showed the phrase to add
 *  an instance closed, so the server expects none any more. */
export function hidePhrase(): Promise<OkEnvelope> {
  return fetchJSON("/api/group/phrase/show", { method: "DELETE" });
}

/** POST /api/group/join: join the group a phrase belongs to. */
export function joinGroup(phrase: string): Promise<GroupState & PhraseRefusal> {
  return fetchJSON("/api/group/join", { method: "POST", body: JSON.stringify({ phrase }) });
}

/** GET /api/desktop/start: whether the desktop app's first start is behind
 *  this computer. */
export function getDesktopStart(): Promise<OkEnvelope & { done: boolean }> {
  return fetchJSON("/api/desktop/start");
}

/** POST /api/desktop/start: puts the first start behind this computer, set
 *  up or skipped. */
export function finishDesktopStart(): Promise<OkEnvelope> {
  return fetchJSON("/api/desktop/start", { method: "POST", body: "{}" });
}

/** DELETE /api/group: leave the group. */
export function leaveGroup(): Promise<GroupState> {
  return fetchJSON("/api/group", { method: "DELETE" });
}

export interface RelayChange {
  mode?: RelayMode;
  url?: string;
  serve?: boolean;
  serveUrl?: string;
}

/** PUT /api/group/relay - change the relay route, the own relay's address, the
 *  serve switch or the address it is served at; fields left out keep their
 *  value. */
export function setRelay(patch: RelayChange): Promise<GroupState> {
  return fetchJSON("/api/group/relay", { method: "PUT", body: JSON.stringify(patch) });
}

/** Another instance of the fortress. `app` is empty for one this instance
 *  knows only from the other members. */
export interface FortressMember {
  id: string;
  app: string;
  name: string;
  version: string;
  device: string;
  deployment: string;
  /** The server it says it runs on, when it says. */
  host?: string;
  kind: string;
  online: boolean;
  /** It offers its pages to open through the fortress. */
  opens: boolean;
  /** Reached through the relay alone. */
  relay: boolean;
  /** Unix seconds, absent while it was never seen. */
  lastSeen?: number;
  /** It was last seen before the phrase changed, so it still holds the old one. */
  oldPhrase?: boolean;
  /** The app's mark as a data URI, once its status was read. Shown only as an image. */
  logo?: string;
}

/** Whether the app `from` may run `action` at the app `to`. */
export interface FortressPermissionState {
  from: string;
  to: string;
  action: string;
  on: boolean;
}

/** GET /api/fortress. It never carries the phrase. */
export interface FortressState extends OkEnvelope {
  joined: boolean;
  /** BombVault stepped out of the fortress it is a member of, which keeps
   *  its place there until it joins again. */
  steppedOut: boolean;
  /** BombVault keeps the phrase to show and change it, which a membership
   *  from the console does not. */
  phrase: boolean;
  /** The name this instance goes by without one of its own. */
  defaultDevice: string;
  passwordSet: boolean;
  members: FortressMember[];
  permissions: FortressPermissionState[];
  /** The devices of the group this instance is paired with, which come
   *  along on joining and part with it on leaving. */
  pairedWith: string[];
  /** The members taken out here since the phrase last changed, which the
   *  phrase still lets back in. */
  removed: FortressRemoved[];
  /** Another member took this instance out. */
  removedHere: boolean;
  /** A member said the fortress moved on to a new phrase, which this
   *  instance needs entered to follow. */
  phraseChanged: boolean;
}

/** A member still on the phrase before a change, by its app where the
 *  fortress knows it, and its device. */
export interface FortressLeft {
  app?: string;
  name?: string;
  device: string;
}

/** A member taken out of the fortress, by its app and device. */
export interface FortressRemoved {
  app: string;
  name: string;
  device: string;
}

export function getFortress(): Promise<FortressState> {
  return fetchJSON("/api/fortress");
}

/** POST /api/fortress/join: join the fortress of a phrase. */
export function joinFortress(phrase: string): Promise<FortressState & PhraseRefusal> {
  return fetchJSON("/api/fortress/join", { method: "POST", body: JSON.stringify({ phrase }) });
}

/** POST /api/fortress/phrase/show: the phrase again, after a fresh sign-in. */
export function showFortressPhrase(forKind?: NodeKind): Promise<OkEnvelope & { phrase?: string }> {
  return fetchJSON("/api/fortress/phrase/show", { method: "POST", body: JSON.stringify(forKind ? { for: forKind } : {}) });
}

/** POST /api/fortress/phrase: a new phrase, after a fresh sign-in, and the
 *  devices that still hold the old one. */
export function changeFortressPhrase(): Promise<OkEnvelope & { phrase?: string; left?: FortressLeft[] }> {
  return fetchJSON("/api/fortress/phrase", { method: "POST", body: "{}" });
}

export function setFortressPermission(p: FortressPermissionState): Promise<OkEnvelope> {
  return fetchJSON("/api/fortress/permissions", { method: "PUT", body: JSON.stringify(p) });
}

/** DELETE /api/fortress/members/{id}: take another member out of the fortress. */
export function removeFortressMember(id: string): Promise<FortressState> {
  return fetchJSON(`/api/fortress/members/${encodeURIComponent(id)}`, { method: "DELETE" });
}

/** POST /api/fortress/open/{id}: open another member's pages in a tab of
 *  their own. The answer carries the tab's path, or the code of why it did not
 *  open: a code of the kit's, or a session that is not one somebody signed in
 *  for. */
export function openFortressMember(id: string): Promise<OkEnvelope & { path?: string }> {
  return fetchKeyJSON(`/api/fortress/open/${encodeURIComponent(id)}`, { method: "POST" });
}

/** What GET /api/fortress/members/{id}/status reads of a member without pages
 *  of its own: its status in the page's language and the end of its log, the
 *  newest line first. Times are Unix seconds. */
export interface FortressMemberStatus extends OkEnvelope {
  report?: {
    state: string;
    needsYou: { severity: string; text: string }[];
    work: { title: string; progress?: number }[];
    next: { title: string; at: number }[];
  };
  log?: { at: number; level: string; text: string }[];
}

export function fortressMemberStatus(id: string, lang: string): Promise<FortressMemberStatus> {
  return fetchJSON(`/api/fortress/members/${encodeURIComponent(id)}/status?lang=${encodeURIComponent(lang)}`);
}

/** DELETE /api/fortress: leave the fortress, and the group on the same phrase with it. */
export function leaveFortress(): Promise<FortressState> {
  return fetchJSON("/api/fortress", { method: "DELETE" });
}

/** POST /api/fortress/rejoin: come back into the fortress stepped out of, on the phrase kept. */
export function rejoinFortress(): Promise<FortressState> {
  return fetchJSON("/api/fortress/rejoin", { method: "POST" });
}

/** POST /api/group/members/{id}/approve: let in a device that waits, by
 *  its id in the group. */
export function approveMember(id: string): Promise<GroupState> {
  return fetchJSON(`/api/group/members/${encodeURIComponent(id)}/approve`, { method: "POST" });
}

/** POST /api/group/members/{id}/refuse: turn away a device that waits, for
 *  good. */
export function refuseMember(id: string): Promise<GroupState> {
  return fetchJSON(`/api/group/members/${encodeURIComponent(id)}/refuse`, { method: "POST" });
}

/** GET /api/system/about: what this instance runs on, as its members hear it. */
export function selfAbout(): Promise<{ kind: string; system: string; version: string }> {
  return fetchJSON("/api/system/about");
}

/** GET /api/group/members/{id}/about: what a member says about itself. */
export function memberAbout(id: string): Promise<OkEnvelope & { kind?: string; system?: string; version?: string }> {
  return fetchJSON(`/api/group/members/${encodeURIComponent(id)}/about`);
}

/** When a phone of the group backs up and what goes in, as far as this
 *  instance may ask for a change. A record is "sms", "calls", "contacts" or
 *  "calendar", and `accounts` names those taken from accounts too. */
export interface PhonePlanSettings {
  on: boolean;
  cadence: string;
  onlyWifi: boolean;
  onlyCharging: boolean;
  minBattery: number;
  /** The packages left out. Every other app goes in. */
  excluded?: string[];
  folders?: string[];
  records?: string[];
  accounts?: string[];
  wifi: boolean;
  /** The phone's further plans, which run under the same conditions. */
  plans?: { id: string; cadence: string }[];
}

export interface PhonePlan {
  /** Names the settings the phone reported, which a change has to be made from. */
  state: string;
  settings: PhonePlanSettings;
  choices: {
    apps?: { package: string; label: string }[];
    folders?: string[];
    records?: string[];
    accounts?: string[];
    wifi: boolean;
    plans?: { id: string; name: string }[];
  };
  /** What is switched on but waits for a permission on the phone: a record, or
   *  "files" for folders. */
  needs?: string[];
  reportedAt: number;
  /** The change the phone has not fetched yet. */
  wanted: { at: number; settings: PhonePlanSettings } | null;
  /** What became of the last change. */
  outcome: { result: "taken" | "refused"; reason?: string; at: number } | null;
}

/** GET /api/group/members/{id}/phone-plan. The plan is null while the phone
 *  lets nobody change it from here. */
export function getPhonePlan(id: string): Promise<OkEnvelope & { plan?: PhonePlan | null }> {
  return fetchJSON(`/api/group/members/${encodeURIComponent(id)}/phone-plan`);
}

/** The code of a change made from settings the phone has moved on from. */
export const PHONE_PLAN_MOVED = "phone-plan-moved";

/** PUT /api/group/members/{id}/phone-plan: keep a change for the phone to fetch. */
export function wantPhonePlan(id: string, state: string, settings: PhonePlanSettings): Promise<OkEnvelope> {
  return fetchJSON(`/api/group/members/${encodeURIComponent(id)}/phone-plan`, { method: "PUT", body: JSON.stringify({ state, settings }) });
}

/** DELETE /api/group/members/{id}/phone-plan: take back a change the phone has not fetched. */
export function withdrawPhonePlan(id: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/group/members/${encodeURIComponent(id)}/phone-plan`, { method: "DELETE" });
}

/** GET /api/group/members/{id}/repos: the locations a member offers. */
export function memberRepos(id: string): Promise<OkEnvelope & { instanceName?: string; repos?: MemberRepo[] }> {
  return fetchJSON(`/api/group/members/${encodeURIComponent(id)}/repos`);
}

// Roles between paired instances: one asks another to be its Receiver or
// Fetcher, and a person on the asked instance answers.

/** The roles that go through a request. The ZFS server role has its own,
 *  one per ZFS item. */
export type RequestedRole = "receiver" | "fetcher";

export type RoleRequestState = "asked" | "allowed" | "refused" | "revoked";

/** The backup sections a role covers: what is sent to a Receiver, or what a
 *  Fetcher may fetch. */
export type RoleSection = "config" | "containers" | "files" | "flash" | "vms" | "zfs";

/** Where a Receiver keeps the copies: its append-only rest-server or a
 *  share. */
export type RoleStore = "rest" | "share";

export interface RoleRequest {
  id: string;
  state: RoleRequestState;
  sections: RoleSection[];
  /** Empty for a Fetcher, and for a Receiver carried over from a watched
   *  repository at the upgrade. */
  store: RoleStore | "";
  askedAt: string;
  /** Empty while the request waits. */
  decidedAt: string;
  /** Who settled it: a person on the asked instance ("person"), the other
   *  instance ("member"), the upgrade that carried over an existing login or
   *  pairing ("upgrade"), or nobody, for a member too old to answer
   *  ("automatic"). */
  decidedBy: "" | "person" | "member" | "upgrade" | "automatic";
}

/** One ZFS item's replica request. `id` is the item for a request this
 *  instance sent and the receive request for one it got. Only a request this
 *  instance sent can be "off". */
export interface ZFSRoleItem {
  id: string;
  dataset: string;
  state: ZFSPeerState;
}

/** The ZFS server role between two instances. Every item asks on its own;
 *  `state` sums them up: waiting while any item waits, else allowed while
 *  any is. */
export interface ZFSRole {
  state: ZFSPeerState;
  items: ZFSRoleItem[];
}

/** The three roles in one direction. A role nobody asked for is null. */
export interface RoleSide {
  receiver: RoleRequest | null;
  fetcher: RoleRequest | null;
  zfs: ZFSRole | null;
  /** The key deposit. The server always sends it, null for none. */
  keeper?: KeeperRole | null;
}

export interface MemberRoles {
  memberId: string;
  name: string;
  reachable: boolean;
  /** False for a member out of reach. The server always sends it. */
  canKeep?: boolean;
  /** Whether the member can keep this instance's deposit. */
  keep: "yes" | "unreachable";
  /** What the member does for this instance. */
  byMember: RoleSide;
  /** What this instance does for the member. */
  forMember: RoleSide;
  /** How many of the member's requests wait for an answer here. */
  asks: number;
  /** Addresses on the member's receiving server that this instance's storage
   *  locations were seen to use, known while the member is out of reach. */
  receiverLocations?: string[];
}

export interface RoleHolder {
  memberId: string;
  name: string;
}

/** For whom this instance is Receiver, Fetcher and ZFS server. */
export interface SelfRoles {
  receiver: RoleHolder[];
  fetcher: RoleHolder[];
  zfs: RoleHolder[];
  /** The members whose key deposit this instance keeps. */
  keeper?: RoleHolder[];
}

/** GET /api/group/roles: every member's roles in both directions. */
export function listRoles(): Promise<OkEnvelope & { members?: MemberRoles[]; self?: SelfRoles }> {
  return fetchJSON("/api/group/roles");
}

/** PUT /api/group/members/{id}/roles/{role} - ask a member for a role, or
 *  change the sections of a request already sent. */
export function askRole(
  memberId: string,
  role: RequestedRole,
  ask: { sections: RoleSection[]; store?: RoleStore }
): Promise<OkEnvelope & { request?: RoleRequest }> {
  return fetchJSON(`/api/group/members/${encodeURIComponent(memberId)}/roles/${role}`, {
    method: "PUT",
    body: JSON.stringify(ask),
  });
}

/** DELETE /api/group/members/{id}/roles/{role}: take back a request this
 *  instance sent. `told` is false when the member could not be reached; the
 *  request is gone here either way, and the server tells the member once it
 *  is back. */
/** Withdrawing a Receiver switches off the storage locations the server knows
 *  to lie on its receiving server, and names them in locationsOff. */
export function withdrawRole(
  memberId: string,
  role: RequestedRole,
): Promise<OkEnvelope & { told?: boolean; locationsOff?: { id: string; name: string }[] }> {
  return fetchJSON(`/api/group/members/${encodeURIComponent(memberId)}/roles/${role}`, { method: "DELETE" });
}

/** An allow names the sections exactly as the request it answers showed
 *  them, and is refused with "request-changed" when the member has asked for
 *  others since. Allowing a Receiver on an instance without a receiver is
 *  refused with "no-receiver". */
export type RoleDecision =
  | { decision: "allow"; sections: RoleSection[] }
  | { decision: "refuse" }
  | { decision: "revoke" };

/** POST /api/group/roles/requests/{id}: answer a member's request. `told`
 *  is false when the member could not be reached; it learns the answer the
 *  next time it asks. */
export function decideRole(
  id: string,
  decision: RoleDecision
): Promise<OkEnvelope & { request?: RoleRequest; told?: boolean }> {
  return fetchJSON(`/api/group/roles/requests/${encodeURIComponent(id)}`, {
    method: "POST",
    body: JSON.stringify(decision),
  });
}

/** Where a key deposit stands. "held": the keeper has the current one.
 *  "stale": the keeper has an older one, because the kit says something else
 *  since or the recovery codes are others; the next renewal sends the fresh
 *  one. "changed" (on this instance's own deposits only): the keeper holds,
 *  under this instance's id, something this instance did not send. Either a
 *  fresh deposit is on its way, or somebody else made the one there and the
 *  keeper takes none from this instance until a person on the keeper deletes
 *  it. "declined": the keeper deleted it and takes a new one only when a
 *  person asks again. */
export type DepositState = "held" | "stale" | "changed" | "declined";

/** The keeper role in one direction. Under `byMember` it is this instance's
 *  deposit with the member and `at` when it was last sent. Under `forMember`
 *  it is the member's deposit kept here, `at` when it last arrived, and
 *  `asks` how many requests to hand it out wait for an answer. */
export interface KeeperRole {
  state: DepositState;
  at: string;
  asks?: number;
  /** Under `byMember`: when the member was last found holding something this
   *  instance did not send, or nothing. Absent for never. The deposit is sent
   *  again at once, so `state` says what became of it: "held" when the member
   *  took it, "changed" while it has not. */
  changedAt?: string;
}

/** A request to hand a deposit out, as the keeper answers it. "released"
 *  means the deposit went to the instance that asked. "expired" is a request
 *  nobody answered within a day, or one allowed and not collected within 30
 *  minutes. */
export type ReleaseState = "asked" | "allowed" | "declined" | "released" | "expired";

/** What the keeper's person sees of a request: who asks, for whose deposit,
 *  since when this instance has had the asking instance in its group ("" for
 *  never listed), and how often it asked. `ownerName` is the name the
 *  deposit had when it was asked for, kept after the deposit is deleted. */
export interface DepositRelease {
  id: string;
  ownerId: string;
  ownerName: string;
  requesterId: string;
  requesterName: string;
  state: ReleaseState;
  askedAt: string;
  decidedAt: string;
  releasedAt: string;
  knownSince: string;
  requests: number;
  requestsLastHour: number;
}

/** Both sides of the key deposits. */
export interface Deposits {
  /** How many of this instance's recovery codes, which open its deposits, are unused. */
  codes: number;
  /** None is left for the deposits already sent, so they are not renewed until there are new ones. */
  codesNeeded: boolean;
  /** When the single code was made that some deposits still open with, "" without one. */
  codeSince: string;
  /** `changedAt` as in KeeperRole, "" for never. Only the single code opens a deposit with `singleCode`. */
  sent: { memberId: string; name: string; state: DepositState; sentAt: string; changedAt: string; singleCode: boolean }[];
  kept: { ownerId: string; ownerName: string; state: DepositState; createdAt: string; updatedAt: string }[];
  /** Newest first, answered ones included. */
  releases: DepositRelease[];
}

/** What a refused run of the key events (kinds "key...") carries as its
 *  error: one of these codes, to be shown in the reader's language. Runs
 *  written before carry an English sentence instead, which is shown as it
 *  is. */
export type KeyRunRefusal = EmergencyRefusal | DepositRefusal | RecoveryKitRefusal | "deposit-changed" | "settings-other-key";

/** Why a deposit call was refused: the member is too old to keep one, it
 *  keeps none of that server, the keeper's person declined, this server asked
 *  more than three times in an hour or all instances together more than six
 *  times, the member keeps as many deposits as it takes ("keeper-full"), what
 *  the code opened says another install sealed it ("deposit-owner") or is no
 *  deposit ("deposit-unreadable"), too many codes are being tried at once
 *  ("deposit-busy", try again shortly), the deposit is of a newer version, the
 *  code is not twenty characters, the code does not open the deposit, the
 *  member is out of reach or did not answer, the backup key is locked, the
 *  request was answered before, or this server has no unused recovery code
 *  ("deposit-codes-needed"). */
export type DepositRefusal =
  | "keeper-too-old"
  | "deposit-none"
  | "release-declined"
  | "release-limit"
  | "deposit-version"
  | "deposit-code-shape"
  | "deposit-code"
  | "member-gone"
  | "member-silent"
  | "backup-key-locked"
  | "release-decided"
  | "keeper-full"
  | "deposit-owner"
  | "deposit-unreadable"
  | "deposit-busy"
  | "deposit-codes-needed"
  | SecretsRefusal;

type DepositAnswer<T> = Omit<OkEnvelope, "code"> & { code?: DepositRefusal } & T;

/** GET /api/group/deposits. */
export function listDeposits(): Promise<DepositAnswer<{ deposits?: Deposits }>> {
  return fetchJSON("/api/group/deposits");
}

/** PUT /api/group/members/{id}/roles/keeper: gives the member this instance's
 *  deposit, which each of its recovery codes opens. Answers a SecretsRefusal
 *  for a paired phone's session. */
export function askKeeper(memberId: string): Promise<DepositAnswer<{ keeper?: KeeperRole }>> {
  return fetchKeyJSON(`/api/group/members/${encodeURIComponent(memberId)}/roles/keeper`, { method: "PUT" });
}

/** DELETE /api/group/members/{id}/roles/keeper: takes the deposit back.
 *  `told` is false when the member could not be reached. */
export function withdrawKeeper(memberId: string): Promise<DepositAnswer<{ told?: boolean }>> {
  return fetchKeyJSON(`/api/group/members/${encodeURIComponent(memberId)}/roles/keeper`, { method: "DELETE" });
}

/** POST /api/group/deposit/renew: sends the keepers a fresh deposit where the
 *  content changed. The server also does this by itself every 15 minutes. */
export function renewDeposits(): Promise<DepositAnswer<{ deposits?: Deposits }>> {
  return fetchJSON("/api/group/deposit/renew", { method: "POST" });
}

/** POST /api/group/deposits/releases/{id}: the keeper's person allows or
 *  refuses a request. An unknown id is a 404. Allowing answers a
 *  SecretsRefusal like askKeeper; refusing answers "own-login-needed" to a
 *  paired phone's session and goes through without a login password. */
export function decideRelease(
  id: string,
  decision: "allow" | "refuse",
): Promise<DepositAnswer<{ state?: ReleaseState }>> {
  return fetchKeyJSON(`/api/group/deposits/releases/${encodeURIComponent(id)}`, {
    method: "POST",
    body: JSON.stringify({ decision }),
  });
}

/** DELETE /api/group/deposits/{ownerId}: the keeper deletes a member's
 *  deposit. The member sees it as declined at its next renewal. */
export function dropKeptDeposit(ownerId: string): Promise<DepositAnswer<object>> {
  return fetchJSON(`/api/group/deposits/${encodeURIComponent(ownerId)}`, { method: "DELETE" });
}

/** A deposit a member of the group keeps, as a new install chooses from. */
export interface OfferedDeposit {
  memberId: string;
  memberName: string;
  ownerId: string;
  ownerName: string;
  updatedAt: string;
  /** False when another member lists a newer deposit of the same install. */
  newest: boolean;
}

/** GET /api/emergency/deposits: asks every member in reach which deposits it
 *  keeps. `silent` names the members that did not answer, older ones among
 *  them. */
export function listOfferedDeposits(): Promise<OkEnvelope & { deposits?: OfferedDeposit[]; silent?: string[] }> {
  return fetchJSON("/api/emergency/deposits");
}

/** POST /api/emergency/group: the group way into an emergency. `ask` true is
 *  the person pressing the button and opens a request on the keeper; `ask`
 *  false looks where the request stands and is what to poll with. `release`
 *  "asked" waits for the keeper's person, "allowed" comes with the started
 *  emergency, and "unasked", "expired" or "released" need a new ask. The code
 *  is used on this server and is not sent to the keeper. A wrong code answers
 *  "deposit-code" and can be typed again without a new request. */
export function emergencyFromGroup(
  memberId: string,
  ownerId: string,
  code: string,
  ask: boolean,
): Promise<
  Omit<OkEnvelope, "code"> & {
    code?: DepositRefusal | EmergencyRefusal;
    release?: ReleaseState | "unasked";
    emergency?: EmergencyState;
  }
> {
  return fetchJSON("/api/emergency/group", {
    method: "POST",
    body: JSON.stringify({ memberId, ownerId, code, ask }),
  });
}

// Fleet view API: the protection status of the other members of the group.

export interface FleetPeer {
  id: string;
  /** The member this row follows; "" on a row from before pairing. */
  memberId: string;
  name: string;
  /** Where a row from before pairing was polled. Only shown. */
  url: string;
  enabled: boolean;
  /** Set up before pairing existed: pair the instance again. */
  needsPairing: boolean;
  direct: boolean;
  relay: boolean;
  /** Unix seconds of the last poll attempt; 0 = never. */
  lastPollAt: number;
  /** null = never polled, else whether the last poll succeeded. */
  lastPollOk: boolean | null;
  lastPollError: string;
  /** "android" for the app, which has no scorecard; absent for an instance. */
  kind?: string;
  /** The name/version the peer reported about itself on the last successful poll. */
  lastPollInstanceName: string;
  lastPollVersion: string;
  /** The system the peer runs on, such as "Unraid 7.2", from the same poll. */
  lastPollOs?: string;
  /** The peer's cached protection scorecard from the last successful poll,
   *  the same shape as StatusResponse.domains. */
  lastPollDomains: DomainStatus[];
  createdAt: number;
  sortOrder: number;
}

/** GET /api/fleet/peers: every member with its cached status. */
export function listFleetPeers(): Promise<OkEnvelope & { peers?: FleetPeer[] }> {
  return fetchJSON("/api/fleet/peers");
}

/** PUT /api/fleet/peers/{id} - switch polling on or off. */
export function updateFleetPeer(
  id: string,
  input: { enabled?: boolean; sortOrder?: number }
): Promise<OkEnvelope & { peer?: FleetPeer }> {
  return fetchJSON(`/api/fleet/peers/${encodeURIComponent(id)}`, {
    method: "PUT",
    body: JSON.stringify(input),
  });
}

/** DELETE /api/fleet/peers/{id}: drop the row; the member is not contacted
 *  and comes back while it is in the group. */
export function deleteFleetPeer(id: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/fleet/peers/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
}

/** DELETE /api/group/members/{id}/key drops the signing key pinned for a
 *  member, which names it again on its next signed call. */
export function forgetMemberKey(memberId: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/group/members/${encodeURIComponent(memberId)}/key`, { method: "DELETE" });
}

/** DELETE /api/group/members/{id} drops a member's row and its pinned key,
 *  so one that is away leaves the lists until it is in reach again. */
export function removeMember(memberId: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/group/members/${encodeURIComponent(memberId)}`, { method: "DELETE" });
}

/** POST /api/fleet/peers/{id}/poll: poll this member now. */
export function pollFleetPeer(id: string): Promise<OkEnvelope & { peer?: FleetPeer }> {
  return fetchJSON(`/api/fleet/peers/${encodeURIComponent(id)}/poll`, {
    method: "POST",
  });
}

/** POST /api/fleet/peers/{id}/check/{domain}: ask the member to check one
 *  domain's repository now. */
export function checkFleetPeer(id: string, domain: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/fleet/peers/${encodeURIComponent(id)}/check/${encodeURIComponent(domain)}`, {
    method: "POST",
  });
}

// Mesh off-site API — a fleet peer OFFERING its own off-site storage (a
// rest-server it deploys itself), so the two admins don't have to exchange a
// URL and password out of band. BombVault never hosts storage itself; accept
// only ever creates a normal named credential set + off-site target, both
// pre-existing mechanisms.
// ---------------------------------------------------------------------------

export interface MeshOffer {
  id: string;
  /** The offering peer's self-reported instance name. */
  from: string;
  /** The offering peer's own guess at which domain this storage suits (informational only). */
  suggestedDomain: string;
  /** The restic repo location, already built from the peer's own base URL. */
  repo: string;
  restUser: string;
  /** "pending" | "accepted" | "declined". */
  status: string;
  receivedAt: number;
}

/** GET /api/fleet/mesh-offers — every offer received from a peer (any status). */
export function listMeshOffers(): Promise<OkEnvelope & { offers?: MeshOffer[] }> {
  return fetchJSON("/api/fleet/mesh-offers");
}

/**
 * POST /api/fleet/mesh-offers/{id}/accept — turns a pending offer into a real
 * off-site target for the given domain (a new named credential set holding
 * the peer's REST credentials, plus an off-site target pointing at the
 * offer's repo). Neither is probed for reachability before creation — use
 * the existing Test button on the created target for that.
 */
export function acceptMeshOffer(
  id: string,
  domain: string,
  alsoExclude?: NewTargetExclusion
): Promise<OkEnvelope & { target?: OffsiteTarget }> {
  return fetchJSON(`/api/fleet/mesh-offers/${encodeURIComponent(id)}/accept`, {
    method: "POST",
    body: JSON.stringify(alsoExclude ? { domain, alsoExclude } : { domain }),
  });
}

/** POST /api/fleet/mesh-offers/{id}/decline — marks an offer declined. */
export function declineMeshOffer(id: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/fleet/mesh-offers/${encodeURIComponent(id)}/decline`, {
    method: "POST",
  });
}

/**
 * POST /api/fleet/peers/{id}/mesh-offer — sends this instance's own off-site
 * storage offer to one fleet peer. Generates a fresh one-time rest-server
 * credential scoped to baseUrl (e.g. "http://192.168.1.50:8000" — wherever
 * this instance's admin will actually deploy the rest-server; BombVault
 * cannot know this on its own) and returns the same deploy recipe the
 * existing deploy-snippet feature would show, plus the exact repo URL that
 * was just sent to the peer. Nothing here deploys anything.
 */
export function proposeMeshOffer(
  peerId: string,
  domain: string,
  baseUrl: string
): Promise<OkEnvelope & { snippet?: DeploySnippetData & { repo: string } }> {
  return fetchJSON(`/api/fleet/peers/${encodeURIComponent(peerId)}/mesh-offer`, {
    method: "POST",
    body: JSON.stringify({ domain, baseUrl }),
  });
}

// ---------------------------------------------------------------------------
// Auth API
// ---------------------------------------------------------------------------

/** GET /api/auth: the current auth state, and whether the page came through
 *  the relay, which openedThroughRelay tells from then on. */
export async function getAuth(): Promise<AuthStatusResponse> {
  const res = await fetchJSON<AuthStatusResponse>("/api/auth");
  throughRelay = res.relayed === true;
  pairedSession = res.paired === true;
  switchedOff = res.signInOff === true;
  return res;
}

/** POST /api/start-secret: opens the settings of a server that waits for its password or a recovery code. */
export async function openStart(secret: string): Promise<OkEnvelope & { code?: string; retry?: number }> {
  const res = await send("/api/start-secret", { method: "POST", body: JSON.stringify({ secret }) });
  return (await res.json()) as OkEnvelope & { code?: string; retry?: number };
}

/** POST /api/logout: signs a paired phone out on this instance. A browser
 *  signs out through the kit. */
export function logout(): Promise<OkEnvelope> {
  return fetchJSON("/api/logout", { method: "POST" });
}

/** signOut ends this browser's session with the kit and drops a paired phone's
 *  session cookie, whichever the browser has. */
export async function signOut(): Promise<void> {
  await Promise.allSettled([signIn.logout(), logout()]);
}

/** GET /api/address: where people reach this instance. */
export function getPublicAddress(): Promise<OkEnvelope & { address?: string }> {
  return fetchJSON("/api/address");
}

/** PUT /api/address: stores where people reach this instance. Empty forgets it. */
export function setPublicAddress(address: string): Promise<OkEnvelope & { address?: string; code?: string }> {
  return fetchJSON("/api/address", { method: "PUT", body: JSON.stringify({ address }) });
}

/**
 * GET /api/diagnostics: download the redacted support bundle.
 *
 * Modelled on downloadRecoveryKit, and for the same reason: every failure path
 * (the 403 refusal when no login password is set, a 200 fail envelope while
 * building) answers JSON, while the bundle itself streams as application/zip.
 * Detecting that difference is what stops an error body being saved to disk as
 * a .zip the user then tries to open.
 *
 * Returns null on success, or the server's own message to show.
 */
export async function downloadDiagnostics(): Promise<string | null> {
  const g = globalThis as unknown as {
    fetch(url: string): Promise<{
      ok: boolean;
      status: number;
      headers: { get(name: string): string | null };
      json(): Promise<unknown>;
      blob(): Promise<unknown>;
    }>;
    document: {
      createElement(tag: string): {
        href: string;
        download: string;
        click(): void;
        remove(): void;
      };
      body: { appendChild(node: unknown): void };
    };
    URL: {
      createObjectURL(blob: unknown): string;
      revokeObjectURL(url: string): void;
    };
  };
  try {
    const res = await g.fetch(withinBase("/api/diagnostics"));
    const ct = res.headers.get("content-type") ?? "";
    if (!res.ok || ct.includes("application/json")) {
      try {
        const body = (await res.json()) as { code?: string; error?: string };
        return failureOf(res.status, body.code, body.error).message;
      } catch {
        return failureOf(res.status).message;
      }
    }
    const blob = await res.blob();
    const url = g.URL.createObjectURL(blob);
    const a = g.document.createElement("a");
    a.href = url;
    const stamp = new Date().toISOString().slice(0, 10);
    a.download = `bombvault-diagnostics-${stamp}.zip`;
    g.document.body.appendChild(a);
    a.click();
    a.remove();
    g.URL.revokeObjectURL(url);
    return null;
  } catch (e) {
    return e instanceof Error ? e.message : String(e);
  }
}

/** One item nothing backs up automatically. */
export type CoverageItem = {
  name: string;
  /** "not-set-up" | "not-included" | "override-off" | "no-schedule" |
   *  "zfs-member-skipped" | "no-place" | "deferral-gave-up" and the
   *  database-dump reasons */
  reason: string;
  /** With "zfs-member-skipped": the member outcome that left the dataset out. */
  code?: string;
  neverBackedUp: boolean;
};

/** One domain's part of the coverage answer. */
export type CoverageDomain = {
  domain: "containers" | "vms" | "files" | "zfs";
  /** A switched-off domain reports neither protected nor unprotected items: it
   *  is a decision, not a gap. */
  enabled: boolean;
  total: number;
  protected: number;
  unprotected: CoverageItem[];
  /** How many items the person said not to back up. They are in neither
   *  `total` nor `unprotected`. */
  declined: number;
};

/** What on this server is not backed up by anything. */
export type CoverageReport = {
  domains: CoverageDomain[];
  total: number;
  protected: number;
  /** `declined` over the switched-on domains. */
  declined: number;
};

/**
 * GET /api/coverage: the items nothing backs up.
 *
 * Distinct from getStatus(), which is per domain: it reports whether the items
 * that ARE scheduled ran on time and cannot see the container nobody ever
 * added.
 */
export function getCoverage(): Promise<OkEnvelope & { coverage: CoverageReport }> {
  return fetchJSON("/api/coverage");
}

/** An SMB or WebDAV destination as the form describes it. */
export type RcloneRemoteForm = {
  name: string;
  type: "smb" | "webdav";
  host?: string;
  share?: string;
  url?: string;
  vendor?: string;
  user: string;
  password: string;
};

/**
 * POST /api/offsite/rclone-remote: store an SMB or WebDAV destination.
 *
 * The password is obscured server-side by rclone itself and never stored in
 * the clear. On success the answer carries the finished repository location to
 * paste into a backup path, because "name:share/path" is the shape that goes
 * wrong quietly.
 */
export function addRcloneRemote(
  form: RcloneRemoteForm
): Promise<OkEnvelope & { location?: string }> {
  return fetchJSON("/api/offsite/rclone-remote", {
    method: "POST",
    body: JSON.stringify(form),
  });
}

export type ProviderGroup = "storage" | "selfs3" | "server" | "cloud";
export type ProviderRoute = "s3" | "rest" | "rclone" | "path";
export type ProviderAuth = "apppassword" | "token" | "logintoken" | "apikey" | "accesskey" | "login" | "sshkey" | "trusttoken";

/** A storage product the off-site wizard offers, from internal/remotes. */
export interface Provider {
  id: string;
  name: string;
  backend: string;
  group: ProviderGroup;
  route: ProviderRoute;
  preset?: Record<string, string>;
  /** What the form starts with where the product differs from rclone. */
  defaults?: Record<string, string>;
  mark?: string;
  urlHint?: string;
  auth?: ProviderAuth;
  /** Can keep old versions from someone holding the credentials. */
  lock?: boolean;
  selfHosted?: boolean;
  /** The S3 storage classes the service takes; none offers no choice. */
  storageClasses?: string[];
  /** Options the form leaves out, since they would replace BombVault's key. */
  unasked?: string[];
  /** The top of the remote lists the server's shares, which only the server
   *  makes. */
  shares?: boolean;
}

export interface BackendOption {
  name: string;
  help: string;
  required: boolean;
  secret: boolean;
  password: boolean;
  advanced: boolean;
  essential: boolean;
  /** rclone's kind of value, such as "string" or "bool". */
  type?: string;
  default: string;
  examples?: { value: string; help: string; provider?: string }[];
  /** The S3 providers the option applies to; absent means every one. */
  providers?: string[];
}

export interface Backend {
  name: string;
  description: string;
  options: BackendOption[];
}

/** GET /api/offsite/providers. backendsError says why rclone could not be asked. */
export function getProviders(): Promise<
  OkEnvelope & { providers?: Provider[]; backends?: Record<string, Backend>; backendsError?: string }
> {
  return fetchJSON("/api/offsite/providers");
}

/** A destination as the wizard has it before it is saved. */
export interface DestinationDraft {
  provider: string;
  settings: Record<string, string>;
  dir?: string;
  folder?: string;
  name?: string;
  storageClass?: string;
  immutable?: boolean;
  /** A saved sign-in an S3 service or a rest-server signs in with instead
   *  of keys typed into the form. */
  credsRef?: string;
  /** The saved destination whose connection the form edits: a folder walk
   *  fills in what the form does not show from its stored remote. */
  destination?: string;
}

/** A choice rclone's own setup leaves to the person setting a destination
 *  up, such as which of several drives a sign-in opens. The answer goes back
 *  as the setting `name`. */
export interface DraftQuestion {
  name: string;
  choices: { value: string; help: string }[];
}

/** The key an SFTP server proved itself with at the test. pin is what the
 *  remote is pinned to, fingerprint what a provider publishes. */
export interface HostKey {
  pin: string;
  fingerprint: string;
}

export function checkDraft(
  d: DestinationDraft
): Promise<OkEnvelope & { reachable?: boolean; initialized?: boolean; question?: DraftQuestion; hostKey?: HostKey }> {
  return fetchJSON("/api/offsite/drafts/check", { method: "POST", body: JSON.stringify(d) });
}

/** free is the destination's free space in bytes, sent for the top level
 *  when the backend reports it. */
export function draftFolders(d: DestinationDraft): Promise<OkEnvelope & { folders?: string[]; free?: number }> {
  return fetchJSON("/api/offsite/drafts/folders", { method: "POST", body: JSON.stringify(d) });
}

export function draftMakeFolder(d: DestinationDraft): Promise<OkEnvelope & { dir?: string }> {
  return fetchJSON("/api/offsite/drafts/mkdir", { method: "POST", body: JSON.stringify(d) });
}

/** The server of a destination that signs in with BombVault's SSH key, and
 *  the account's password, which the server uses for this one sign-in. */
export interface KeyInstallDraft {
  provider: string;
  settings: Record<string, string>;
  password: string;
}

/** Signs in once with the password and adds BombVault's public key on the
 *  server. A failure the wizard explains comes with its code. */
export function installDraftKey(d: KeyInstallDraft): Promise<OkEnvelope> {
  return fetchJSON("/api/offsite/drafts/install-key", { method: "POST", body: JSON.stringify(d) });
}

/** A destination set up once and offered to every domain. */
export interface Destination {
  id: string;
  name: string;
  provider: string;
  mark?: string;
  repo: string;
  credsRef: string;
  storageClass: string;
  /** Connections restic opens to it at once, 0 for restic's default. */
  connections: number;
  /** The storage classes its provider takes. */
  storageClasses?: string[];
  immutable: boolean;
  createdAt: number;
  /** The domains with a target under it. */
  domains: string[];
  /** Targets typed in by hand whose repositories lie under it. */
  adoptable?: AdoptableTarget[];
  /** The keep-policy, compression, limits and switch its domain targets take
   *  unless they hold their own. */
  retention: RetentionKeep;
  compression: Compression;
  limitUpload: number;
  limitDownload: number;
  enabled: boolean;
  /** Counts as a site of its own. */
  offPremises: boolean;
}

/** What can change on a saved destination. A setting that is left out stays
 *  as it is. */
export interface DestinationEdit {
  name: string;
  storageClass: string;
  immutable: boolean;
  retention?: RetentionKeep;
  compression?: Compression;
  limitUpload?: number;
  limitDownload?: number;
  connections?: number;
  enabled?: boolean;
  offPremises?: boolean;
}

export interface AdoptableTarget {
  id: string;
  domain: string;
  name: string;
  repo: string;
  /** The target the domain's off-site field edits. */
  primary: boolean;
}

export function listDestinations(): Promise<OkEnvelope & { destinations?: Destination[] }> {
  return fetchJSON("/api/offsite/destinations");
}

export function createDestination(d: DestinationDraft): Promise<OkEnvelope & { destination?: Destination }> {
  return fetchJSON("/api/offsite/destinations", { method: "POST", body: JSON.stringify(d) });
}

/** PUT /api/offsite/destinations/{id}. warnings say what the change means for
 *  the direct repositories of its domain targets. */
export function updateDestination(
  id: string,
  edit: DestinationEdit
): Promise<OkEnvelope & { destination?: Destination; warnings?: SaveWarning[] }> {
  return fetchJSON(`/api/offsite/destinations/${encodeURIComponent(id)}`, { method: "PUT", body: JSON.stringify(edit) });
}

/** A change to how a saved destination is reached. `settings` holds the
 *  wizard's fields and is a patch: a field left out stays as stored, and an
 *  empty one is removed unless the server does not show its value (a password,
 *  a key), which only a new value replaces. `dir` is the bucket or folder. */
export interface DestinationConnectionEdit {
  settings?: Record<string, string>;
  dir?: string;
}

/** PUT /api/offsite/destinations/{id}/connection. The server tests the changed
 *  connection before it saves. A destination that holds backups keeps its
 *  address, bucket and folder (code "destination-holds-backups"), and every
 *  repository it holds has to open through the change ("backups-not-there"). */
export function updateDestinationConnection(
  id: string,
  edit: DestinationConnectionEdit
): Promise<OkEnvelope & { destination?: Destination; warnings?: SaveWarning[] }> {
  return fetchJSON(`/api/offsite/destinations/${encodeURIComponent(id)}/connection`, {
    method: "PUT",
    body: JSON.stringify(edit),
  });
}

export function deleteDestination(id: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/offsite/destinations/${encodeURIComponent(id)}`, { method: "DELETE" });
}

/** A target's direct repository in a removal. `kept` means an entry or a
 *  default still backs up to it, so it stays as a repository of its own. */
export interface RemovalDirect {
  repoId: string;
  name: string;
  items: number;
  defaultDomains: string[];
  kept: boolean;
}

/** One section's part of a storage location that is about to be removed.
 *  `use` is what the section loses there: a copy, its own folder (`home`), or
 *  the named repository its entries or its default back up to (`repo`).
 *  `entries` and `backups` are what the last listing of its repository there
 *  found, at `listedAt` (0 for never). `primary` is the section's built-in
 *  off-site copy, whose settings field is cleared with it. */
export interface RemovalSection {
  domain: OffsiteDomain;
  use: "copy" | "home" | "repo";
  /** "" for a home and for a named repository. */
  targetId: string;
  repo: string;
  primary: boolean;
  appendOnly: boolean;
  entries: number;
  backups: number;
  listedAt: number;
  lastCopyAt: number;
  direct?: RemovalDirect;
  /** For a named repository: the section's entries that back up there, and
   *  whether the section's default points there. */
  items?: number;
  default?: boolean;
  /** For a home: the last segment of the section's folder, which it keeps
   *  under the new folder. */
  folder?: string;
}

/** What removing a storage location detaches. The backups there stay as they
 *  are. */
export interface LocationRemoval {
  sections: RemovalSection[];
  /** Set on the removal an erasure preview carries: a digest of what deleting
   *  the backups there takes, which the request sends back unchanged. */
  erasure?: string;
  /** For a folder: the new folder to offer first. */
  suggest?: string;
}

/** PUT /api/storage/locations/{id}/name: names a folder the domain paths share,
 *  which has no record of its own. An empty name gives back the folder's. */
export function renameStorageLocation(id: string, name: string): Promise<OkEnvelope & { location?: StorageLocation }> {
  return fetchJSON(`/api/storage/locations/${encodeURIComponent(id)}/name`, { method: "PUT", body: JSON.stringify({ name }) });
}

/** PUT /api/storage/locations/{id}/keep: saves the How long to keep card of a
 *  folder the domain paths share, for that folder alone. */
export function saveFolderCard(id: string, keep: RetentionKeep): Promise<OkEnvelope & { location?: StorageLocation }> {
  return fetchJSON(`/api/storage/locations/${encodeURIComponent(id)}/keep`, { method: "PUT", body: JSON.stringify(keep) });
}

/** One section's part of what applying a location's keep rule now removes. */
export type LocationKeepSection = {
  domain: OffsiteDomain;
  use: "home" | "copy";
  preview: RetentionPreview;
  /** The section has no backups at this location yet. */
  empty?: boolean;
  error?: string;
};

export type LocationKeepPreview = {
  sections: LocationKeepSection[];
  /** No section has backups at this location yet. */
  empty?: boolean;
};

/** GET /api/storage/locations/{id}/keep/preview: what applying the location's
 *  keep rule now would remove, without removing anything. */
export function previewLocationKeep(id: string): Promise<OkEnvelope & { preview?: LocationKeepPreview }> {
  return fetchKeyJSON(`/api/storage/locations/${encodeURIComponent(id)}/keep/preview`);
}

/** POST /api/storage/locations/{id}/keep/apply: applies the location's keep
 *  rule to every section there now instead of after the next backup. `paused`
 *  names the entries whose old backups an unusual backup holds. */
export function applyLocationKeep(id: string): Promise<OkEnvelope & { paused?: string[]; empty?: boolean }> {
  return fetchKeyJSON(`/api/storage/locations/${encodeURIComponent(id)}/keep/apply`, { method: "POST" });
}

/** PUT /api/storage/locations/{id}/risk-accepted: accepts that a location
 *  copies go to cannot refuse a delete, or takes that back. Only how the
 *  overview words the gap changes. */
export function acceptDeleteRisk(id: string, accepted: boolean): Promise<OkEnvelope & { location?: StorageLocation }> {
  return fetchJSON(`/api/storage/locations/${encodeURIComponent(id)}/risk-accepted`, { method: "PUT", body: JSON.stringify({ accepted }) });
}

/** GET /api/storage/locations/{id}/removal, where `id` is the location's whole
 *  id, such as `repo:4f2a`. */
export function previewLocationRemoval(id: string): Promise<OkEnvelope & { removal?: LocationRemoval }> {
  return fetchJSON(`/api/storage/locations/${encodeURIComponent(id)}/removal`);
}

/** POST /api/storage/locations/{id}/removal: removes a storage location that
 *  sections still use and leaves the data there. `expect` is the preview that
 *  was shown; when the sections changed since, the answer has code "stale" and
 *  carries them as they are, or nothing when they have to be read again. A
 *  folder needs `home`, the folder its sections move to: without one the code
 *  is "home-needed", with the folder they are in "home-same", and a folder a
 *  settings save would refuse comes back with that save's error. A section
 *  that stays busy for a while is "domain-busy" with that section's `domain`
 *  and, in `busyWith`, what holds it. */
export function removeLocation(
  id: string,
  expect: LocationRemoval,
  home?: string
): Promise<OkEnvelope & { removal?: LocationRemoval; domain?: OffsiteDomain; busyWith?: string }> {
  return fetchJSON(`/api/storage/locations/${encodeURIComponent(id)}/removal`, {
    method: "POST",
    body: JSON.stringify({ expect, home }),
  });
}

/** One repository at a storage location whose backups are to be deleted: the
 *  copy of a section, the direct repository of its target when `repoId` is
 *  set, or the section's home or named repository as `use` says. An empty
 *  `targetId` on a copy is what a section left behind when its copy moved to
 *  another destination. `kept` says why its backups stay: BombVault may only
 *  add to it, entries still back up to it, another section or destination
 *  keeps its copies at the same place, or it could not be listed. */
export interface ErasureSection {
  domain: OffsiteDomain;
  /** Absent for a copy and for a direct repository. */
  use?: "home" | "repo";
  targetId: string;
  repoId?: string;
  repo: string;
  backups: number;
  entries: number;
  kept?: "append-only" | "in-use" | "shared" | "unreadable";
}

/** An entry by the identity its backups carry, such as "container:plex". */
export interface ErasureEntry {
  domain: OffsiteDomain;
  identity: string;
  backups: number;
}

/** What deleting the backups at a storage location takes away before the
 *  location is removed. The totals cover the sections that are emptied. */
export interface LocationErasure {
  /** What removing the location detaches, sent back with the request. */
  removal: LocationRemoval;
  sections: ErasureSection[];
  backups: number;
  entries: number;
  /** The backups among them that no other place BombVault could read holds. */
  backupsOnlyThere: number;
  /** The entries left without any backup. The request has to name each. */
  lastCopies: ErasureEntry[];
  /** The progress key the run reports under and is cancelled by. */
  key: string;
}

/** GET /api/storage/locations/{id}/erasure. It lists every repository at the
 *  location and the other places of its sections, so it takes as long as they
 *  take to answer. Without a login password, or with the session of a paired
 *  phone, it answers with a SecretsRefusal code. */
export function previewLocationErasure(id: string): Promise<OkEnvelope & { erasure?: LocationErasure }> {
  return fetchKeyJSON(`/api/storage/locations/${encodeURIComponent(id)}/erasure`);
}

/** POST /api/storage/locations/{id}/erasure: deletes the backups at a storage
 *  location in the background and removes it once they are gone. `expect` is
 *  `erasure.removal` as it was shown and `lastCopies` the identities of the
 *  entries that may lose their only backup. A refusal carries the code "stale"
 *  with `removal`, `erasure` or neither, or "last-copies" or
 *  "nothing-to-erase" with `erasure`, each as it stands, "domain-busy" with
 *  the section's `domain` and `busyWith` while it is busy, "move-running"
 *  while a section moves to or from here, a SecretsRefusal code like the
 *  preview, or one of the refusals removeLocation gives a folder's `home`. */
export function eraseLocation(
  id: string,
  expect: LocationRemoval,
  lastCopies: string[],
  home?: string
): Promise<OkEnvelope & { started?: boolean; removal?: LocationRemoval; erasure?: LocationErasure; domain?: OffsiteDomain; busyWith?: string }> {
  return fetchKeyJSON(`/api/storage/locations/${encodeURIComponent(id)}/erasure`, {
    method: "POST",
    body: JSON.stringify({ expect, lastCopies, home }),
  });
}

/** Hangs a target typed in by hand on the destination its repository lies
 *  under, keeping the repository. */
export function adoptIntoDestination(id: string, targetId: string): Promise<OkEnvelope & { destination?: Destination }> {
  return fetchJSON(`/api/offsite/destinations/${encodeURIComponent(id)}/adopt/${encodeURIComponent(targetId)}`, { method: "POST" });
}

/** A receiver another member of the group runs, as the destination wizard
 *  offers it. */
export interface GroupReceiver {
  memberId: string;
  name: string;
  /** The server's address without a login, absent when this instance reaches
   *  the member only through the relay. */
  url?: string;
  needsAddress: boolean;
  /** The member has to set the address of its receiving server first. */
  needsHost?: boolean;
}

export function listGroupReceivers(): Promise<OkEnvelope & { receivers?: GroupReceiver[] }> {
  return fetchJSON("/api/offsite/group-receivers");
}

export function groupReceiverLogin(
  memberId: string
): Promise<OkEnvelope & { login?: { name: string; url: string; user: string; password: string } }> {
  return fetchJSON(`/api/offsite/group-receivers/${encodeURIComponent(memberId)}/login`, { method: "POST" });
}

/** The domain's target under a destination, created unticked the first time. */
export function destinationForDomain(
  id: string,
  domain: OffsiteDomain
): Promise<OkEnvelope & { target?: OffsiteTarget; created?: boolean }> {
  return fetchJSON(`/api/offsite/destinations/${encodeURIComponent(id)}/domains/${domain}`, { method: "POST" });
}

/** Puts the domain's primary off-site copy into the destination's folder for
 *  it. location and immutable are the domain's off-site field and append-only
 *  flag as the settings now hold them. */
export function primaryFromDestination(
  id: string,
  domain: OffsiteDomain
): Promise<OkEnvelope & { target?: OffsiteTarget; location?: string; immutable?: boolean }> {
  return fetchJSON(`/api/offsite/destinations/${encodeURIComponent(id)}/primary/${domain}`, { method: "POST" });
}

/** The folder a destination keeps for a domain, as the server names it. The
 *  self-backup's folder is selfbackup, because config at the root of a
 *  rest-server is that server's own config file. */
export function destinationFolder(d: Pick<Destination, "repo">, domain: OffsiteDomain): string {
  const base = d.repo.trim().replace(/\/+$/, "");
  const folder = domain === "config" ? "selfbackup" : domain;
  return base.endsWith(":") ? base + folder : `${base}/${folder}`;
}

/** Which kind of object a storage location is read from. It leads the id. */
export type StorageLocationObject = "path" | "repo" | "destination" | "target";

/** One domain's use of a storage location: the home its backups are written
 *  to, or a copy of them. */
export interface StorageLocationSection {
  domain: OffsiteDomain;
  use: "home" | "copy";
  /** The off-site target behind a copy, and behind a home that is a target's
   *  direct repository. */
  targetId?: string;
  /** The named repository behind a home, absent for the domain path. */
  repoId?: string;
  where: string;
  /** The target's switch for a copy, the repository's for a home in one, the
   *  domain's own for its path. */
  enabled: boolean;
  /** An own folder that takes no new backups: they go to the section's
   *  targets directly, or to the direct repository its default writes to. */
  off?: boolean;
  /** The copy the domain's off-site settings describe. */
  primary?: boolean;
  immutable: boolean;
  retention: RetentionKeep;
  compression: Compression;
  limitUpload: number;
  limitDownload: number;
  /** The settings the section holds itself instead of taking the location's. */
  own: FollowedSetting[];
  /** `at` is when the last copy that succeeded began, 0 when none has.
   *  `acknowledged` means every copy that failed since was dismissed. */
  lastCopy?: { at: number; ok: boolean; failingSince?: number; acknowledged?: boolean };
  lastTamper?: { domain: string; at: number; protected: boolean; detail: string };
  /** The copy waits for the person to take backups found from before this
   *  database as this server's own. */
  awaitsDecision?: boolean;
}

/** The room on the volume a location sits on. A figure nobody measured is
 *  absent. */
export interface StorageLocationCapacity {
  at?: number;
  freeBytes?: number;
  usedBytes?: number;
  totalBytes?: number;
  /** What measured it: statfs, smb, nfs, rclone or sftp. */
  source?: string;
  /** The backend reports no room at all (S3, B2, REST). */
  unsupported?: boolean;
  /** What the repositories here held at their last size sample. */
  storedBytes?: number;
  growthBytesPerWeek?: number;
  weeksToFull?: number;
}

/** One place backups are kept: the folder the domain repositories sit in, a
 *  named repository, a destination with its per-domain targets, or an
 *  off-site target set up for one domain. */
export interface StorageLocation {
  /** The kind of object and its id, such as `destination:4f2a`. */
  id: string;
  object: StorageLocationObject;
  kind: "local" | "offsite";
  /** The provider a destination was set up with, "" when typed in. */
  provider: string;
  mark?: string;
  /** What restic talks to: local, or the scheme of the address. */
  backend: string;
  name: string;
  /** A folder of domain paths carries a name it was given. */
  renamed?: boolean;
  /** Path or address, without credentials. */
  where: string;
  credsRef?: string;
  enabled: boolean;
  offPremises: boolean;
  sections: StorageLocationSection[];
  /** What the location carries itself; absent where it has no value. */
  retention?: RetentionKeep;
  compression?: Compression;
  limitUpload?: number;
  limitDownload?: number;
  /** Connections restic opens to it at once, 0 for restic's default.
   *  Absent where its backend has no such setting. */
  connections?: number;
  protection: {
    immutable: boolean;
    /** The tamper test can probe it, which it can for a rest-server only. */
    testable: boolean;
    /** The oldest of the sections' last tests, protected only when all were. */
    lastTamper?: { at: number; protected: boolean };
    /** The user accepted that the location cannot refuse a delete. It counts
     *  only while immutable is off. */
    riskAccepted?: boolean;
  };
  capacity: StorageLocationCapacity;
  /** A remote repository here that held backups was found empty, and nothing
   *  is written there until the user starts over. */
  gone?: boolean;
  /** The code of the refusal the last copy here ended on, while there is
   *  something to put right: a missing bucket or a key that does not fit. */
  refused?: string;
  /** How the location answered its last check, absent before the first. */
  state?: LocationState;
}

/** The outcome of one check of a storage location. */
export interface LocationState {
  state: "ok" | "unreachable" | "auth" | "full" | "unknown";
  /** The error code of a failure, where the server has one. */
  code?: string;
  reason?: string;
  /** When the check ran, in Unix seconds. */
  at: number;
}

/** POST /api/storage/locations/{id}/check: checks one storage location now. */
export function checkStorageLocation(id: string): Promise<OkEnvelope & { state?: LocationState }> {
  return fetchJSON(`/api/storage/locations/${encodeURIComponent(id)}/check`, { method: "POST" });
}

/**
 * POST /api/storage/locations/{id}/start-over: lets the next run create a new
 * repository in each repository of the location that was found gone.
 */
export function startOverAtLocation(id: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/storage/locations/${encodeURIComponent(id)}/start-over`, { method: "POST" });
}

/** GET /api/storage/locations: every storage location with the room last
 *  measured for it. Remotes are not asked here. */
export function listStorageLocations(): Promise<OkEnvelope & { locations?: StorageLocation[] }> {
  return fetchJSON("/api/storage/locations");
}

/** The sections without placement, whose own folder can be switched off. */
export const LOCAL_SWITCH_DOMAINS = ["flash", "config", "zfs"] as const;

export type LocalSwitchDomain = (typeof LOCAL_SWITCH_DOMAINS)[number];

/** PUT /api/storage/sections/{domain}/local: switches a section's own folder
 *  on or off for new backups. What it holds stays there. */
export function setSectionLocal(domain: LocalSwitchDomain, on: boolean): Promise<OkEnvelope> {
  return fetchJSON(`/api/storage/sections/${domain}/local`, { method: "PUT", body: JSON.stringify({ on }) });
}

/** GET /api/storage/locations/{id}. With refreshCapacity the location's remote
 *  is asked for its room first; a probe that fails leaves the last reading in
 *  place and comes back in capacityError. */
export function getStorageLocation(
  id: string,
  refreshCapacity = false
): Promise<OkEnvelope & { location?: StorageLocation; capacityError?: string }> {
  return fetchJSON(`/api/storage/locations/${encodeURIComponent(id)}${refreshCapacity ? "?refresh=capacity" : ""}`);
}

export type AnomalySeverity = "critical" | "warning" | "info";
export type AnomalyState = "open" | "resolved" | "acknowledged" | "expected";
export type AnomalyDetector =
  | "new_data"
  | "source"
  | "duration"
  | "reliability"
  | "integrity"
  | "capacity";
export type AnomalyScopeKind = "item" | "dump" | "zfsds" | "domain" | "volume";

/** The backup a finding about lost data says to restore from. */
export type RestorePointRef = {
  runId: string;
  snapshotId: string;
  at: number;
};

/**
 * One finding. The backend sends ids and numbers only: the sentence a reader
 * sees is built in lib/anomalies.ts, and `name` is empty wherever the label is
 * a translated one (flash, config, a whole domain, the storage volume).
 */
export type AnomalyView = {
  id: string;
  detector: AnomalyDetector;
  metric: string;
  severity: AnomalySeverity;
  state: AnomalyState;
  scopeKind: AnomalyScopeKind;
  scopeId: string;
  targetId: string;
  domain: string;
  /** ZFS dataset for a zfsds row, "" otherwise. */
  part: string;
  /** The named off-site target of a restore-check row, "" otherwise. */
  targetName: string;
  name: string;
  runId: string;
  lastRunId: string;
  lastRunAt: number;
  /** When the backup the finding began on started. firstSeenAt is when
   *  BombVault noticed, which after an upgrade can be days later. */
  firstRunAt?: number;
  /** Only on the findings that mean data was lost. */
  lastGood?: RestorePointRef;
  /** The backups such a finding was raised and last seen on. */
  flaggedSnapshots?: string[];
  observed: number;
  expected: number;
  threshold: number;
  samples: number;
  sensitivity: string;
  details: Record<string, number | boolean | string>;
  occurrences: number;
  firstSeenAt: number;
  lastSeenAt: number;
  recoveredAt: number;
  resolvedAt: number;
  ackedAt: number;
  clearedAt: number;
  ackNote: string;
  notifiedAt: number;
  /** Whether this condition can be marked as expected. */
  expectable: boolean;
  /** Whether this finding is pausing the deletion of old backups. */
  retentionHeld: boolean;
  /** A settled row whose condition has not cleared. */
  stillPresent: boolean;
};

/** The figures the sidebar, the dashboard card and the Settings card poll. */
export type AnomalySummary = {
  enabled: boolean;
  /** False until the first full pass of this process has run. */
  ready: boolean;
  /** Grows with every pass and every user action; the hooks refetch on it. */
  generation: number;
  open: Record<AnomalySeverity, number>;
  recoveredCritical: number;
  learningItems: number;
  retentionHeld: number;
  evalErrors: number;
  /** No channel or an explicit "never": nothing is pushed. */
  notifyMuted: boolean;
  backfill: {
    slots: number;
    done: number;
    failed: number;
    filled: number;
    withoutSummary: number;
  };
  /** Repositories whose backend answers no free-space question, by name. */
  unmeasuredVolumes: string[];
};

/** A series that belongs to an item: its database dumps, or one ZFS dataset. */
export type AnomalySeriesInfo = {
  part: string;
  learning: { samples: number; needed: number };
  typical: { sourceBytes: number | null; resticMs: number | null };
  open: Record<AnomalySeverity, number>;
  retentionHeld: boolean;
};

/** One watched item on the Items tab. */
export type AnomalyItem = {
  targetId: string;
  domain: string;
  name: string;
  /** Included in the schedule, in an enabled domain. */
  scheduled: boolean;
  /** The item's own override, "" when it follows the global setting. */
  sensitivity: string;
  effective: string;
  notifyMin: string;
  effectiveNotifyMin: string;
  learning: {
    samples: number;
    needed: number;
    newData: number;
    source: number;
    duration: number;
    noData: boolean;
  };
  /** Null per field while the rule behind it is still learning. */
  typical: {
    sourceBytes: number | null;
    newDataBytes: number | null;
    resticMs: number | null;
  };
  dump: AnomalySeriesInfo | null;
  datasets: AnomalySeriesInfo[];
  open: Record<AnomalySeverity, number>;
  retentionHeld: boolean;
  /** When the selection was last re-based, 0 when it never was. */
  selectionSince: number;
  expectations: {
    scopeKind: string;
    part: string;
    family: string;
    sinceAt: number;
    ceiling: number;
    updatedAt: number;
  }[];
};

/**
 * The listing's query. `state` takes "open", "closed", "all" or a comma list;
 * `scope` is "item:<targetId>", "domain:<domain>:<source>" or "volume:<key>".
 * An unknown value is refused with code "bad-filter" rather than quietly
 * answering an empty page.
 */
export type AnomalyFilter = {
  state?: string;
  severity?: string;
  detector?: string;
  domain?: string;
  scope?: string;
  since?: number;
  limit?: number;
  cursor?: string;
};

/** GET /api/anomalies */
export function getAnomalies(
  f: AnomalyFilter = {}
): Promise<OkEnvelope & { anomalies: AnomalyView[]; nextCursor: string }> {
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(f)) {
    if (value !== undefined && value !== "") query.set(key, String(value));
  }
  const suffix = query.toString();
  return fetchJSON(`/api/anomalies${suffix ? `?${suffix}` : ""}`);
}

/**
 * GET /api/anomalies/summary is served from memory and polled by the layout.
 * Go sends an empty list as null unless every path that builds it allocates
 * one, and every reader takes the list's length.
 */
export async function getAnomalySummary(): Promise<
  OkEnvelope & { summary: AnomalySummary }
> {
  const res = await fetchJSON<OkEnvelope & { summary: AnomalySummary }>("/api/anomalies/summary");
  if (!res.ok || !res.summary) return res;
  return { ...res, summary: { ...res.summary, unmeasuredVolumes: res.summary.unmeasuredVolumes ?? [] } };
}

/** GET /api/anomalies/{id} */
export function getAnomaly(
  id: string
): Promise<OkEnvelope & { anomaly: AnomalyView }> {
  return fetchJSON(`/api/anomalies/${encodeURIComponent(id)}`);
}

/** What changed under one folder between two backups. Changed files are in
 *  both and differ; their bytes are the new size. */
export type ChangeFolder = {
  path: string;
  removedBytes: number;
  removedFiles: number;
  addedBytes: number;
  addedFiles: number;
  changedBytes: number;
  changedFiles: number;
};

/** A finding's last good backup compared with the first affected one. */
export type AnomalyChanges = {
  state: "running" | "ready" | "failed" | "apart";
  error?: string;
  fromAt?: number;
  toAt?: number;
  root?: string;
  summary?: {
    total: ChangeFolder;
    folders: ChangeFolder[];
    other?: ChangeFolder;
    /** The deepest folder holding nearly all of the churn. */
    focus?: string;
    /** focus looks like data an app rebuilds by itself. */
    regenerable?: boolean;
    partial?: boolean;
  };
};

export function getAnomalyChanges(
  id: string,
  retry = false
): Promise<{ ok: boolean; error?: string; changes?: AnomalyChanges }> {
  return fetchJSON(`/api/anomalies/${encodeURIComponent(id)}/changes${retry ? "?retry=1" : ""}`);
}

export type AnomalyActionResult = OkEnvelope & {
  changed: number;
  skipped: number;
  /** How many retention holds this call ended. */
  released: number;
  /** How many holds the findings keep, which a paired phone's settling leaves
   *  in place until someone signs in with the password and ends them. */
  kept?: number;
};

/**
 * POST /api/anomalies/acknowledge settles what the user has seen. This
 * releases the hold on deleting old backups of those series, so it is the one
 * anomaly action with a consequence beyond the page. A paired phone's leaves
 * the hold in place.
 */
export function acknowledgeAnomalies(
  ids: string[],
  note?: string
): Promise<AnomalyActionResult> {
  return fetchJSON("/api/anomalies/acknowledge", {
    method: "POST",
    body: JSON.stringify({ ids, note: note ?? "" }),
  });
}

/** POST /api/anomalies/expected settles and records the new level as normal. */
export function markAnomaliesExpected(
  ids: string[],
  note?: string
): Promise<AnomalyActionResult> {
  return fetchJSON("/api/anomalies/expected", {
    method: "POST",
    body: JSON.stringify({ ids, note: note ?? "" }),
  });
}

/** POST /api/anomalies/release ends the holds of findings settled on a paired
 *  phone, which a phone is refused. */
export function releaseAnomalyHolds(ids: string[]): Promise<OkEnvelope & { released?: number }> {
  return fetchJSON("/api/anomalies/release", { method: "POST", body: JSON.stringify({ ids }) });
}

/** GET /api/anomalies/items */
export function getAnomalyItems(): Promise<
  OkEnvelope & { items: AnomalyItem[] }
> {
  return fetchJSON("/api/anomalies/items");
}

/**
 * PUT /api/anomalies/items/{targetId}/prefs carries one item's overrides. A key
 * that is left out keeps its stored value, an empty one follows the global setting,
 * so the two controls can save on their own.
 */
export function setItemAnomalyPrefs(
  targetId: string,
  prefs: { sensitivity?: string; notifyMin?: string }
): Promise<OkEnvelope> {
  return fetchJSON(
    `/api/anomalies/items/${encodeURIComponent(targetId)}/prefs`,
    { method: "PUT", body: JSON.stringify(prefs) }
  );
}

/** PUT /api/anomalies/items/{targetId}/sensitivity sets the one override a
 *  paired phone may change. An empty value follows the global setting. */
export function setItemAnomalySensitivity(targetId: string, sensitivity: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/anomalies/items/${encodeURIComponent(targetId)}/sensitivity`, {
    method: "PUT",
    body: JSON.stringify({ sensitivity }),
  });
}

/** DELETE one expectation, so its rule watches the series again. */
export function forgetAnomalyExpectation(
  targetId: string,
  family: string,
  scope = "item",
  part = ""
): Promise<OkEnvelope> {
  const query = new URLSearchParams({ scope });
  if (part) query.set("part", part);
  return fetchJSON(
    `/api/anomalies/items/${encodeURIComponent(targetId)}/expectations/` +
      `${encodeURIComponent(family)}?${query.toString()}`,
    { method: "DELETE" }
  );
}

/** One edge of a usual range, in the figures a finding raised on it carries.
 *  `metric` is the finding that edge raises. */
export type AnomalyLimit = {
  metric: string;
  expected: number;
  threshold: number;
  samples: number;
};

/** One measured quantity of a series over time, oldest first. */
export type AnomalyQuantity = {
  quantity: "sourceBytes" | "sourceFiles" | "newDataBytes" | "resticMs";
  /** `at` is when the backup was taken, the time the backup list shows. */
  points: { runId: string; at: number; value: number }[];
  learning: boolean;
  samples: number;
  needed: number;
  /** Null while the rules are learning, unless an open finding already holds
   *  the quantity to the level it started from. A side is null where no rule
   *  watches that direction. */
  band: { low: AnomalyLimit | null; high: AnomalyLimit | null } | null;
};

/** The measured history of one series of an item: its own backups, its
 *  database dumps, or one dataset of its ZFS tree, which `part` then names. A
 *  ZFS item's own series has no quantities, because its datasets carry them. */
export type AnomalySeries = {
  scopeKind: "item" | "dump" | "zfsds";
  part: string;
  quantities: AnomalyQuantity[];
  /** Runs that failed and so left no measurement. */
  failed: { runId: string; at: number }[];
};

/** GET /api/anomalies/items/{targetId}/series. An item detection does not
 *  know is refused with code "not-found". */
export function getAnomalyItemSeries(
  targetId: string
): Promise<OkEnvelope & { series: AnomalySeries[] }> {
  return fetchJSON(`/api/anomalies/items/${encodeURIComponent(targetId)}/series`);
}

/** One MCP key as the settings card sees it. The key itself is handed out once
 *  at creation and never again; `hint` is what tells two of them apart. */
export interface McpKeyView {
  id: string;
  /** A client that signed in through OAuth rather than a key. It has no key to
   *  replace and no hint. */
  viaOAuth: boolean;
  label: string;
  /** The id in the card's client list of the client the key was made for,
   *  "" for none. */
  client: string;
  hint: string;
  canStartBackups: boolean;
  /** May ask for restores, which a person still approves here. */
  canRequestRestores: boolean;
  createdAt: number;
  rotatedAt: number;
  lastUsedAt: number;
  /** Address of the last request that used the key, "" when it has not been used. */
  lastUsedFrom: string;
  revokedAt: number;
  revokedReason:
    | ""
    | "user"
    | "config-restore"
    | "replaced"
    | "expired"
    | "refresh-reuse"
    | "code-replay"
    | "client"
    | "oauth-off"
    | "oauth-moved"
    | "password-reset";
  /** The run history still names this key, so purging it would orphan those rows. */
  inUse: boolean;
  unusable: "" | "app-key-changed";
  /** Tool calls since the midnight listMcpKeys sent. */
  callsToday: number;
}

/** The certificate the web interface serves, from GET /api/mcp/keys. */
export interface McpCertificateInfo {
  selfIssued: boolean;
  names: string[];
  fingerprint: string;
}

export interface McpKeysResponse extends OkEnvelope {
  endpointPath: string;
  limit: number;
  authEnabled: boolean;
  startsPerHour: number;
  cooldownMinutes: number;
  itemStartsPerDay: number;
  certificate: McpCertificateInfo | null;
  keys: McpKeyView[];
  revoked: McpKeyView[];
  oauth: McpOAuthView;
}

/** Sign-in through OAuth for clients that cannot take a key. `active` is what
 *  the server offers: the switch, a public address and a login password. */
export interface McpOAuthView {
  enabled: boolean;
  issuer: string;
  active: boolean;
  grantLimit: number;
  connectorPath: string;
}

export function setMcpOAuth(enabled: boolean, issuer: string): Promise<OkEnvelope & { oauth?: McpOAuthView }> {
  return fetchJSON("/api/mcp/oauth", {
    method: "PUT",
    body: JSON.stringify({ enabled, issuer }),
  });
}

/** What the consent page shows about the client asking to sign in. `known`
 *  is the id of a client the card has a mark for, decided by where the client
 *  returns to. */
export interface OAuthConsentClient {
  id: string;
  name: string;
  known: string;
  redirectHost: string;
  loopback: boolean;
}

export interface OAuthConsentInfo extends OkEnvelope {
  client?: OAuthConsentClient;
  ticket?: string;
  limitReached?: boolean;
  grantLimit?: number;
}

/** GET /api/oauth/authorize with the query the client sent to /oauth/authorize. */
export function getOAuthConsent(search: string): Promise<OAuthConsentInfo> {
  return fetchJSON(`/api/oauth/authorize${search}`);
}

export function answerOAuthConsent(
  ticket: string,
  allow: boolean,
  canStartBackups: boolean
): Promise<OkEnvelope & { redirect?: string }> {
  return fetchJSON("/api/oauth/authorize", {
    method: "POST",
    body: JSON.stringify({ ticket, allow, canStartBackups }),
  });
}

/** The answer to creating or replacing a key: the secret, shown once. To the
 *  session of a paired phone the code is "own-login-needed". */
export interface McpKeySecretResponse extends OkEnvelope {
  key?: string;
  item?: McpKeyView;
}

export const MCP_CERTIFICATE_URL = withinBase("/api/mcp/certificate");

export function listMcpKeys(): Promise<McpKeysResponse> {
  // The server counts a key's calls today from this browser's midnight, which
  // is the day the operator reading the card means.
  const midnight = new Date();
  midnight.setHours(0, 0, 0, 0);
  return fetchJSON(`/api/mcp/keys?since=${Math.floor(midnight.getTime() / 1000)}`);
}

/** One entry of a key's log: a tool call, or a request the endpoint refused
 *  before any tool ran, which leaves `tool` empty. `outcome` is "ok" or the
 *  refusal code; `runId` names the run a cancel was about. */
export interface McpKeyEvent {
  at: number;
  tool: string;
  outcome: string;
  runId: string;
}

/** GET /api/mcp/keys/{id}/activity: what the key did, newest first, and the
 *  newest backups it started. */
export interface McpKeyActivity extends OkEnvelope {
  events: McpKeyEvent[];
  runs: Run[];
}

export function getMcpKeyActivity(id: string): Promise<McpKeyActivity> {
  return fetchJSON(`/api/mcp/keys/${encodeURIComponent(id)}/activity`);
}

export function createMcpKey(
  label: string,
  canStartBackups: boolean,
  client: string
): Promise<McpKeySecretResponse> {
  return fetchKeyJSON("/api/mcp/keys", {
    method: "POST",
    body: JSON.stringify({ label, canStartBackups, client }),
  });
}

export function updateMcpKey(
  id: string,
  patch: { label?: string; canStartBackups?: boolean; canRequestRestores?: boolean }
): Promise<OkEnvelope & { item?: McpKeyView }> {
  return fetchJSON(`/api/mcp/keys/${encodeURIComponent(id)}`, {
    method: "PATCH",
    body: JSON.stringify(patch),
  });
}

export function rotateMcpKey(id: string): Promise<McpKeySecretResponse> {
  return fetchKeyJSON(`/api/mcp/keys/${encodeURIComponent(id)}/rotate`, { method: "POST" });
}

export function revokeMcpKey(id: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/mcp/keys/${encodeURIComponent(id)}/revoke`, { method: "POST" });
}

export function purgeMcpKey(id: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/mcp/keys/${encodeURIComponent(id)}`, { method: "DELETE" });
}

/** A restore an assistant asked for over MCP. It restores nothing until it is
 *  approved here. `state` is pending, approved, declined or expired, and once an
 *  approved restore has run finished or failed. */
export interface RestoreRequestView {
  id: string;
  state: "pending" | "approved" | "declined" | "withdrawn" | "expired" | "finished" | "failed";
  domain: "containers" | "vms" | "files";
  item: string;
  /** The container or VM name, or the folder set id. */
  itemId: string;
  restorePoint: string;
  target: "replace" | "beside";
  backupFirst: boolean;
  keyLabel: string;
  createdAt: number;
  expiresAt: number;
  decidedAt?: number;
  runId?: string;
  error?: string;
}

/** GET /api/mcp/restore-requests: the requests still waiting for an answer. */
export function listRestoreRequests(): Promise<OkEnvelope & { requests: RestoreRequestView[] }> {
  return fetchJSON("/api/mcp/restore-requests");
}

/** POST /api/mcp/restore-requests/{id}/approve starts the restore. A request
 *  that was answered or ran out comes back as a refusal with its code. */
export function approveRestoreRequest(id: string): Promise<OkEnvelope & { request?: RestoreRequestView }> {
  return fetchJSON(`/api/mcp/restore-requests/${encodeURIComponent(id)}/approve`, { method: "POST" });
}

export function declineRestoreRequest(id: string): Promise<OkEnvelope & { request?: RestoreRequestView }> {
  return fetchJSON(`/api/mcp/restore-requests/${encodeURIComponent(id)}/decline`, { method: "POST" });
}

/** GET /api/tokens: the API tokens for their settings card. A token is an MCP
 *  key of another kind, with the same tile and log, that opens /api/v1. */
export interface ApiTokensResponse extends OkEnvelope {
  basePath: string;
  openapiPath: string;
  limit: number;
  authEnabled: boolean;
  startsPerHour: number;
  cooldownMinutes: number;
  itemStartsPerDay: number;
  tokens: McpKeyView[];
  revoked: McpKeyView[];
}

export function listApiTokens(): Promise<ApiTokensResponse> {
  const midnight = new Date();
  midnight.setHours(0, 0, 0, 0);
  return fetchJSON(`/api/tokens?since=${Math.floor(midnight.getTime() / 1000)}`);
}

export function createApiToken(label: string, canStartBackups: boolean): Promise<McpKeySecretResponse> {
  return fetchKeyJSON("/api/tokens", {
    method: "POST",
    body: JSON.stringify({ label, canStartBackups }),
  });
}

export function updateApiToken(
  id: string,
  patch: { label?: string; canStartBackups?: boolean }
): Promise<OkEnvelope & { item?: McpKeyView }> {
  return fetchJSON(`/api/tokens/${encodeURIComponent(id)}`, {
    method: "PATCH",
    body: JSON.stringify(patch),
  });
}

export function rotateApiToken(id: string): Promise<McpKeySecretResponse> {
  return fetchKeyJSON(`/api/tokens/${encodeURIComponent(id)}/rotate`, { method: "POST" });
}

export function revokeApiToken(id: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/tokens/${encodeURIComponent(id)}/revoke`, { method: "POST" });
}

export function purgeApiToken(id: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/tokens/${encodeURIComponent(id)}`, { method: "DELETE" });
}

export function getApiTokenActivity(id: string): Promise<McpKeyActivity> {
  return fetchJSON(`/api/tokens/${encodeURIComponent(id)}/activity`);
}

/** The Home Assistant link over MQTT. The password never comes back;
 *  passwordSet says whether one is stored. */
export interface HomeAssistantSettings {
  enabled: boolean;
  host: string;
  port: number;
  username: string;
  passwordSet: boolean;
  tls: boolean;
  prefix: string;
  buttons: boolean;
  nodeId: string;
  status: { connected: boolean; error: string };
}

export function getHomeAssistant(): Promise<
  OkEnvelope & { settings?: HomeAssistantSettings; cooldownMinutes?: number; itemStartsPerDay?: number }
> {
  return fetchJSON("/api/homeassistant");
}

/** Saves and reconnects. An empty password keeps the stored one. */
export function setHomeAssistant(body: {
  enabled: boolean;
  host: string;
  port: number;
  username: string;
  password: string;
  tls: boolean;
  prefix: string;
  buttons: boolean;
}): Promise<OkEnvelope & { settings?: HomeAssistantSettings; warning?: string }> {
  return fetchJSON("/api/homeassistant", { method: "PUT", body: JSON.stringify(body) });
}

/** The mDNS announcement: whether it is switched on, whether it runs, and
 *  the address it announces. hostOnly is set on a Docker bridge network,
 *  where the announcement never reaches the LAN and url stays empty. */
export interface MdnsState extends OkEnvelope {
  enabled: boolean;
  running: boolean;
  hostOnly: boolean;
  url: string;
  instance: string;
  error: string;
}

export function getMdns(): Promise<MdnsState> {
  return fetchJSON("/api/mdns");
}

export function setMdns(enabled: boolean): Promise<MdnsState> {
  return fetchJSON("/api/mdns", { method: "PUT", body: JSON.stringify({ enabled }) });
}

/** Reissues BombVault's own certificate with `host` among its names, so a
 *  client reaching it at that address trusts it. */
export function addMcpCertificateName(
  host: string
): Promise<OkEnvelope & { certificate?: McpCertificateInfo }> {
  return fetchJSON("/api/mcp/certificate/names", {
    method: "POST",
    body: JSON.stringify({ host }),
  });
}

/** The system that keeps one of the server's own snapshots. */
export type HostSnapKind = "zfs" | "btrfs" | "vm";

/** Names one of the server's snapshots. For btrfs, name is the snapshot's
 *  path below the filesystem's top level and fs is that top level. */
export interface HostSnapRef {
  kind: HostSnapKind;
  fs?: string;
  source: string;
  name: string;
}

export interface HostSnapshot extends HostSnapRef {
  label: string;
  createdAt: number;
  /** -1 where the system does not report it. */
  usedBytes: number;
  referencedBytes: number;
  newSinceBytes: number;
  holds: string[];
  clones: string[];
  /** "plan", "backup", "replica", "safety" or "". */
  owner: string;
  planId?: string;
  readOnly: boolean;
  managedBy?: string;
  caps: { rename: boolean; hold: boolean; delete: boolean; estimate: boolean };
}

export interface HostSnapSource {
  kind: HostSnapKind;
  fs?: string;
  source: string;
  group: string;
  usedBytes: number;
  newSinceLatestBytes: number;
  canRecursive: boolean;
  canCreate: boolean;
  /** Why canCreate is off, such as "needs-qcow2" for a VM with raw disks. */
  reason?: string;
}

export interface HostSnapPool {
  kind: HostSnapKind;
  name: string;
  state: "awake" | "asleep" | "unknown";
  read: boolean;
  woke: boolean;
}

export interface HostSnapPlan {
  id: string;
  kind: HostSnapKind;
  fs: string;
  source: string;
  cadence: string;
  keep: number;
  recursive: boolean;
  skipAsleep: boolean;
  enabled: boolean;
  createdAt: number;
  lastRunAt: number;
  lastCode: string;
  lastDetail: string;
}

export type HostSnapPlanInput = Pick<
  HostSnapPlan,
  "kind" | "fs" | "source" | "cadence" | "keep" | "recursive" | "skipAsleep" | "enabled"
>;

export interface HostSnapshotList extends OkEnvelope {
  kinds?: Partial<Record<HostSnapKind, { code: string; detail?: string }>>;
  pools?: HostSnapPool[];
  sources?: HostSnapSource[];
  snapshots?: HostSnapshot[];
  hiddenSystem?: number;
  plans?: HostSnapPlan[];
}

export interface HostSnapMount {
  pid: number;
  path: string;
  host: boolean;
  containerId?: string;
  container?: string;
  code?: string;
  detail?: string;
}

export interface HostSnapResult {
  ref: HostSnapRef;
  code: string;
  detail?: string;
}

/** GET /api/host-snapshots. Pools whose disks sleep are read only with wake. */
export function listHostSnapshots(wake = false): Promise<HostSnapshotList> {
  return fetchJSON(`/api/host-snapshots${wake ? "?wake=1" : ""}`);
}

// hostSnapRef is the name of a snapshot alone, since the server refuses a body
// with fields it does not know and the page holds whole snapshots.
function hostSnapRef(r: HostSnapRef): HostSnapRef {
  const out: HostSnapRef = { kind: r.kind, source: r.source, name: r.name };
  if (r.fs !== undefined) out.fs = r.fs;
  return out;
}

function postHostSnap<T>(path: string, body: unknown): Promise<T> {
  return fetchKeyJSON(`/api/host-snapshots/${path}`, { method: "POST", body: JSON.stringify(body) });
}

export function createHostSnapshot(src: {
  kind: HostSnapKind;
  fs?: string;
  source: string;
  name: string;
  recursive: boolean;
}): Promise<OkEnvelope> {
  return postHostSnap("create", src);
}

export function renameHostSnapshot(ref: HostSnapRef, name: string): Promise<OkEnvelope> {
  return postHostSnap("rename", { ref: hostSnapRef(ref), name });
}

export function holdHostSnapshot(ref: HostSnapRef, hold: boolean): Promise<OkEnvelope> {
  return postHostSnap("hold", { ref: hostSnapRef(ref), hold });
}

/** What deleting the ZFS snapshots among refs frees, as ZFS works it out. */
export function estimateHostSnapshots(refs: HostSnapRef[]): Promise<OkEnvelope & { zfsBytes?: number }> {
  return postHostSnap("estimate", { refs: refs.map(hostSnapRef) });
}

export function deleteHostSnapshots(refs: HostSnapRef[]): Promise<OkEnvelope & { results?: HostSnapResult[] }> {
  return postHostSnap("delete", { refs: refs.map(hostSnapRef) });
}

export function whereHostSnapshot(ref: HostSnapRef): Promise<OkEnvelope & { mounts?: HostSnapMount[] }> {
  return postHostSnap("where", { ref: hostSnapRef(ref) });
}

/** Unmounts a busy ZFS snapshot wherever it hangs, then deletes it. */
export function freeHostSnapshot(ref: HostSnapRef): Promise<OkEnvelope & { mounts?: HostSnapMount[] }> {
  return postHostSnap("free", { ref: hostSnapRef(ref) });
}

export function addHostSnapshotPlan(plan: HostSnapPlanInput): Promise<OkEnvelope & { plan?: HostSnapPlan }> {
  return postHostSnap("plans", plan);
}

export function updateHostSnapshotPlan(
  id: string,
  plan: HostSnapPlanInput
): Promise<OkEnvelope & { plan?: HostSnapPlan }> {
  return fetchKeyJSON(`/api/host-snapshots/plans/${encodeURIComponent(id)}`, {
    method: "PUT",
    body: JSON.stringify(plan),
  });
}

export function deleteHostSnapshotPlan(id: string): Promise<OkEnvelope> {
  return fetchKeyJSON(`/api/host-snapshots/plans/${encodeURIComponent(id)}`, { method: "DELETE" });
}

export function runHostSnapshotPlan(
  id: string
): Promise<OkEnvelope & { result?: { code: string; created?: string; removed: string[]; detail?: string } }> {
  return postHostSnap(`plans/${encodeURIComponent(id)}/run`, {});
}

/** GET /api/host-snapshots/plans, the schedules without a read of the host. */
export function listHostSnapshotPlans(): Promise<OkEnvelope & { plans?: HostSnapPlan[] }> {
  return fetchJSON("/api/host-snapshots/plans");
}

/** How one entry of a restore of several went. */
export type RestoreOutcomeName = "waiting" | "running" | "done" | "failed" | "cancelled" | "skipped";

export interface RestoreBatchItem {
  idx: number;
  label: string;
  /** What the window needs to start this restore again, as JSON. */
  choice: string;
  outcome: RestoreOutcomeName;
  error: string;
  runId: string;
}

/** A restore of several entries, or the retry of the failed ones of one. */
export interface RestoreBatch {
  id: string;
  createdAt: number;
  retryOf: string;
  items: RestoreBatchItem[];
}

export interface RestoreBatchItemInput {
  label: string;
  request: unknown;
  choice: unknown;
  outcome: RestoreOutcomeName;
}

/** An entry a retry cannot restore, with the server's words for why. */
export interface RetryMissing {
  idx: number;
  label: string;
  error: string;
}

/** POST /api/restore/batches: records a restore of several entries. */
export function createRestoreBatch(items: RestoreBatchItemInput[], retryOf = ""): Promise<OkEnvelope & { id?: string }> {
  return fetchJSON("/api/restore/batches", { method: "POST", body: JSON.stringify({ retryOf, items }) });
}

/** PUT /api/restore/batches/{id}/items/{idx}: records how one entry went. */
export function setRestoreBatchItem(id: string, idx: number, outcome: RestoreOutcomeName, error = "", runId = ""): Promise<OkEnvelope> {
  return fetchJSON(`/api/restore/batches/${encodeURIComponent(id)}/items/${idx}`, {
    method: "PUT",
    body: JSON.stringify({ outcome, error, runId }),
  });
}

export type RestoreBatchAnswer = OkEnvelope & { batch?: RestoreBatch; retryable?: number };

/** GET /api/restore/batches/for-run/{runId}: the restore of several a run was
 *  part of. A run of a single restore has none. */
export function getRestoreBatchForRun(runId: string): Promise<RestoreBatchAnswer> {
  return fetchJSON(`/api/restore/batches/for-run/${encodeURIComponent(runId)}`);
}

/** POST /api/restore/batches/{id}/retry: records a new restore of the failed
 *  and cancelled entries, or says which restore points are gone. */
export function retryRestoreBatch(id: string): Promise<RestoreBatchAnswer & { missing?: RetryMissing[] }> {
  return fetchJSON(`/api/restore/batches/${encodeURIComponent(id)}/retry`, { method: "POST", body: "{}" });
}

/** A part of an app that is backed up on its own. */
export type AppPart = "apk" | "data" | "devdata" | "extdata" | "media" | "perms";

export interface AndroidRun {
  running: boolean;
  kind?: "backup" | "restore";
  template?: string;
  total: number;
  done: number;
  current?: string;
  fresh: number;
  errors: string[];
  endedAt?: number;
  /** Apps whose APKs wait for the Android installer, which asks the person. */
  installs?: number;
  /** What the run left out without failing. */
  notes?: string[];
}

/** AndroidWifi is what the Wi-Fi card shows. It never carries a passphrase. */
export interface AndroidWifi extends OkEnvelope {
  root: boolean;
  saved: number;
  /** Unix seconds of the newest backup, 0 for none. */
  lastBackup: number;
}

export interface AndroidStatus extends OkEnvelope {
  /** Whether the engine runs as root, which the data of apps needs. */
  root: boolean;
  /** Whether messages, calls, contacts and calendars can be backed up. */
  records?: boolean;
  /** Whether Shizuku runs and the app may use it, so a phone without root can grant permissions. */
  shizuku?: boolean;
  /** Whether the shared storage can be read. */
  storageAccess: boolean;
  storage: string;
  /** The folders of the shared storage the folder window offers first. */
  shortcuts: string[];
  run: AndroidRun;
}

export interface AndroidApp {
  package: string;
  label: string;
  versionName: string;
  system: boolean;
  icon?: string;
  lastBackup: number;
  bytes: number;
  parts: AppPart[];
  labels?: string[];
  /** When the phone installed or last updated the app, Unix milliseconds. */
  updatedAt?: number;
}

/** AppVersion is one backup of one part of an app. */
export interface AppVersion {
  id: number;
  package: string;
  part: AppPart;
  repo: string;
  snapshot: string;
  at: number;
  bytes: number;
  note: string;
  protected: boolean;
}

export interface AppSelector {
  user?: boolean;
  system?: boolean;
  packages?: string[];
  nameContains?: string;
  tags?: string[];
  updatedWithinDays?: number;
  exclude?: string[];
}

/** AppConditions hold a due scheduled run back until the phone meets them. */
export interface AppConditions {
  charging?: boolean;
  unmeteredWifi?: boolean;
  /** Battery percentage, 0 or missing for no limit. */
  minBattery?: number;
  idle?: boolean;
}

export interface AppTemplate {
  id: string;
  name: string;
  builtin?: boolean;
  select: AppSelector;
  parts: AppPart[];
  repo?: string;
  cadence?: string;
  conditions?: AppConditions;
  keep?: number;
  lastRunAt?: number;
  matches?: number;
  new?: number;
}

/** GET /api/android/status: root, storage access and the run in progress. */
export function getAndroidStatus(): Promise<AndroidStatus> {
  return fetchJSON("/api/android/status");
}

/** GET /api/android/apps: the apps of the phone with their last backup. */
export function getAndroidApps(): Promise<OkEnvelope & { apps?: AndroidApp[] }> {
  return fetchJSON("/api/android/apps");
}

/** POST /api/android/apps/backup and /restore: start a run over some apps. */
export function runAndroidApps(kind: "backup" | "restore", packages: string[], parts: AppPart[], ssaid = false): Promise<OkEnvelope> {
  return fetchJSON(`/api/android/apps/${kind}`, { method: "POST", body: JSON.stringify({ packages, parts, ssaid }) });
}

/** GET /api/android/wifi: how many networks the phone has saved and when they were last backed up. */
export function getAndroidWifi(): Promise<AndroidWifi> {
  return fetchJSON("/api/android/wifi");
}

/** POST /api/android/wifi/backup: back up the saved Wi-Fi networks. */
export function backUpAndroidWifi(): Promise<OkEnvelope> {
  return fetchJSON("/api/android/wifi/backup", { method: "POST", body: "{}" });
}

/** POST /api/android/wifi/restore: add the backed up networks the phone does not know. */
export function restoreAndroidWifi(): Promise<OkEnvelope> {
  return fetchJSON("/api/android/wifi/restore", { method: "POST", body: "{}" });
}

/** GET /api/android/templates: the ready templates and the saved ones. */
export function getAndroidTemplates(): Promise<OkEnvelope & { templates?: AppTemplate[] }> {
  return fetchJSON("/api/android/templates");
}

/** POST or PUT /api/android/templates: save a template, new when it has no id. */
export function saveAndroidTemplate(t: AppTemplate): Promise<OkEnvelope & { template?: AppTemplate }> {
  const { matches: _m, new: _n, ...body } = t;
  return fetchJSON(t.id ? `/api/android/templates/${encodeURIComponent(t.id)}` : "/api/android/templates", {
    method: t.id ? "PUT" : "POST",
    body: JSON.stringify(body),
  });
}

/** DELETE /api/android/templates/{id} */
export function deleteAndroidTemplate(id: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/android/templates/${encodeURIComponent(id)}`, { method: "DELETE" });
}

/** POST /api/android/templates/{id}/run: back up what the template covers now. */
export function runAndroidTemplate(id: string): Promise<OkEnvelope> {
  return fetchJSON(`/api/android/templates/${encodeURIComponent(id)}/run`, { method: "POST", body: "{}" });
}

/** GET /api/android/apps/{pkg}/versions: every backup of the app, newest first. */
export function getAndroidVersions(pkg: string): Promise<OkEnvelope & { versions?: AppVersion[] }> {
  return fetchJSON(`/api/android/apps/${encodeURIComponent(pkg)}/versions`);
}

/** PATCH /api/android/versions/{id}: the note and the protect flag of a version. */
export function patchAndroidVersion(id: number, change: { note?: string; protected?: boolean }): Promise<OkEnvelope & { version?: AppVersion }> {
  return fetchJSON(`/api/android/versions/${id}`, { method: "PATCH", body: JSON.stringify(change) });
}

/** POST /api/android/versions/{id}/restore: put this version back. */
export function restoreAndroidVersion(id: number): Promise<OkEnvelope> {
  return fetchJSON(`/api/android/versions/${id}/restore`, { method: "POST", body: "{}" });
}

/** PUT /api/android/apps/{pkg}/labels: replace the labels of an app. */
export function setAndroidLabels(pkg: string, labels: string[]): Promise<OkEnvelope> {
  return fetchJSON(`/api/android/apps/${encodeURIComponent(pkg)}/labels`, { method: "PUT", body: JSON.stringify({ labels }) });
}

/** GET /api/android/labels: every label in use. */
export function getAndroidLabels(): Promise<OkEnvelope & { labels?: string[] }> {
  return fetchJSON("/api/android/labels");
}

/** POST /api/android/templates/preview: the installed apps a rule takes. */
export function previewAndroidTemplate(select: AppSelector): Promise<OkEnvelope & { apps?: { package: string; label: string; system: boolean }[] }> {
  return fetchJSON("/api/android/templates/preview", { method: "POST", body: JSON.stringify({ select }) });
}

/** openMemberWindow asks for the one-time address of a paired instance's
 *  remote control window. */
export async function openMemberWindow(id: string): Promise<string> {
  const res = await fetchJSON<OkEnvelope & { path: string }>(`/api/group/members/${encodeURIComponent(id)}/window`, {
    method: "POST",
  });
  return withinBase("/" + res.path);
}
