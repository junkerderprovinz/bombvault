package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/errcode"
)

// Run represents a single backup or restore operation.
type Run struct {
	ID         string `json:"id"`
	TargetID   string `json:"targetId"`
	Kind       string `json:"kind"`
	Status     string `json:"status"`
	StartedAt  int64  `json:"startedAt"`
	FinishedAt *int64 `json:"finishedAt"`
	SnapshotID string `json:"snapshotId"`
	Bytes      int64  `json:"bytes"`
	// SourceBytes is how much restic read, nil for a run that measured nothing.
	SourceBytes *int64 `json:"sourceBytes"`
	Error       string `json:"error"`
	// ErrorCode names the kind of a failed run's error, empty for any other
	// run and for an error nobody has classified.
	ErrorCode string `json:"errorCode,omitempty"`
	// Acknowledged is set once the user dismisses this failed run from the
	// dashboard error panel, which takes it out of the failure badge.
	Acknowledged bool `json:"acknowledged"`
	// GroupID is the id of the parent run of a multi-domain pass such as
	// "Backup Everything", or empty for a run outside one.
	GroupID string `json:"groupId"`
	// StartedVia names what asked for this run when the audit trail has a name
	// for it: "mcp" for the MCP endpoint, "api" for an API token, "mqtt" for a
	// Home Assistant button, empty for the web interface and the scheduler.
	StartedVia string `json:"startedVia"`
	// StartedViaKey is the mcp_keys.id of the MCP key or API token behind the
	// run, so the Activity log can name it even after it is revoked.
	StartedViaKey string `json:"startedViaKey"`
	// Subject names what a run on a whole domain worked on, such as the
	// container a DR drill restored. Empty for every other run.
	Subject string `json:"subject"`
	// Load is how busy the host was during the run, as the api package
	// writes it. Empty for a run that was not measured.
	Load string `json:"-"`
	// SnapshotWindowMS is how long a container backup that read a ZFS snapshot
	// held the container down, nil for a run that read the live data.
	SnapshotWindowMS *int64 `json:"snapshotWindowMs"`
	// SnapshotFallback says why a container that could have been read from a
	// snapshot was stopped for the whole backup instead: a reason code, a colon
	// and what it was about.
	SnapshotFallback string `json:"snapshotFallback"`
	// RetryAt is when the backup of a deferred run is tried again, nil for
	// every other run.
	RetryAt *int64 `json:"retryAt"`
	// Copied is how many snapshots an off-site replication copied, nil when
	// that is not known and for every other run.
	Copied *int64 `json:"copied"`
}

// runCols is the column list of every full run query, in the order scanRun
// reads them.
const runCols = `id, target_id, kind, status, started_at, finished_at, snapshot_id, bytes, error, acknowledged, group_id, started_via, started_via_key, load_summary, source_bytes, subject, snapshot_window_ms, snapshot_fallback, retry_at, copied`

// RunMeta is what a caller knows about a run beyond its target and kind: the
// pass it belongs to and who asked for it.
type RunMeta struct {
	GroupID       string
	StartedVia    string
	StartedViaKey string
	Subject       string
}

// StartRunWith records the beginning of a run with its group and origin and
// returns its ID. Both travel in the INSERT that creates the row, so no run can
// exist without the audit trail that explains it.
func (r *Repo) StartRunWith(targetID, kind string, meta RunMeta) (string, error) {
	id := newID()
	_, err := r.db.Exec(`
		INSERT INTO runs (id, target_id, kind, status, started_at, group_id, started_via, started_via_key, subject)
		VALUES (?, ?, ?, 'running', ?, ?, ?, ?, ?)`,
		id, targetID, kind, time.Now().Unix(), meta.GroupID, meta.StartedVia, meta.StartedViaKey, meta.Subject,
	)
	if err != nil {
		return "", fmt.Errorf("StartRunWith: %w", err)
	}
	r.hooksMu.RLock()
	fn := r.runStarted
	r.hooksMu.RUnlock()
	if fn != nil {
		fn(RunStarted{RunID: id, TargetID: targetID, Kind: kind})
	}
	return id, nil
}

// StartRun records the beginning of a run the web interface or the scheduler
// asked for.
func (r *Repo) StartRun(targetID, kind string) (string, error) {
	return r.StartRunWith(targetID, kind, RunMeta{})
}

// RunMetrics are the source figures restic reports for a run, in the units the
// runs table stores them in.
type RunMetrics struct {
	SourceBytes, SourceFiles, FilesNew, ResticMS int64
	HasParent                                    *bool
}

// RunFinished names what a finish touched. A finish by id sets RunID, and
// FailRunningRun, which has no id to give, sets TargetID.
type RunFinished struct{ RunID, TargetID string }

// AddRunFinishedHook adds fn, called after every finish that changed a row.
// fn must not block and must not call back into the store: it runs on the
// goroutine that finished the run, which holds the database's single connection.
func (r *Repo) AddRunFinishedHook(fn func(RunFinished)) {
	r.hooksMu.Lock()
	defer r.hooksMu.Unlock()
	r.runFinished = append(r.runFinished, fn)
}

func (r *Repo) notifyRunFinished(f RunFinished) {
	r.hooksMu.RLock()
	fns := r.runFinished
	r.hooksMu.RUnlock()
	for _, fn := range fns {
		fn(f)
	}
}

// RunStarted names a run that was just recorded.
type RunStarted struct{ RunID, TargetID, Kind string }

// SetRunStartedHook installs fn, called after every run is recorded, under the
// same rules as a finish hook.
func (r *Repo) SetRunStartedHook(fn func(RunStarted)) {
	r.hooksMu.Lock()
	defer r.hooksMu.Unlock()
	r.runStarted = fn
}

// FinishRun records a run's final status, snapshot ID, bytes and optional
// error. It is the only writer of runs.completed, which lets LastEverythingPass
// tell a pass that reached its end from one whose process died.
func (r *Repo) FinishRun(id, status, snapshotID string, bytes int64, errMsg string) error {
	return r.finishRun(id, status, snapshotID, bytes, errMsg, nil, "")
}

// ForgetBackupHistory removes an entry's runs and the anomalies they raised,
// once none of its backups exist anymore. The entry and its settings stay.
func (r *Repo) ForgetBackupHistory(targetID string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("ForgetBackupHistory begin: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	for _, table := range []string{"runs", "anomalies", "anomaly_expectations"} {
		//nolint:gosec // G202: the table names are literals from this list.
		if _, err := tx.Exec(`DELETE FROM `+table+` WHERE target_id = ?`, targetID); err != nil {
			return fmt.Errorf("ForgetBackupHistory %s: %w", table, err)
		}
	}
	return tx.Commit()
}

// NoteSectionPlan records what a section's plan is now, and the time when that
// differs from the last look. The first look at a section knows no time, so a
// plan older than this record reads 0.
func (r *Repo) NoteSectionPlan(domain, signature string, now int64) error {
	_, err := r.db.Exec(`
		INSERT INTO section_plans (domain, signature, changed_at) VALUES (?1, ?2, 0)
		ON CONFLICT (domain) DO UPDATE SET signature = ?2, changed_at = ?3 WHERE signature <> ?2`,
		domain, signature, now)
	if err != nil {
		return fmt.Errorf("NoteSectionPlan: %w", err)
	}
	return nil
}

// SectionPlanChangedAt is when a section's plan last changed, 0 when unknown.
func (r *Repo) SectionPlanChangedAt(domain string) (int64, error) {
	var at int64
	err := r.db.QueryRow(`SELECT changed_at FROM section_plans WHERE domain = ?`, domain).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("SectionPlanChangedAt: %w", err)
	}
	return at, nil
}

// DeleteRun removes a run that turned out to be no run at all.
func (r *Repo) DeleteRun(id string) error {
	if _, err := r.db.Exec(`DELETE FROM runs WHERE id = ?`, id); err != nil {
		return fmt.Errorf("DeleteRun: %w", err)
	}
	return nil
}

// SetRunCopied notes on an off-site replication how many snapshots it copied.
func (r *Repo) SetRunCopied(id string, n int) error {
	if _, err := r.db.Exec(`UPDATE runs SET copied = ? WHERE id = ?`, n, id); err != nil {
		return fmt.Errorf("SetRunCopied: %w", err)
	}
	return nil
}

// FinishRunMeasured is FinishRun plus what restic read and the fingerprint of
// the selection the run covered. Nil metrics and an empty fingerprint leave
// those columns NULL, which is what tells an unmeasured run from one that
// measured a source of nothing.
func (r *Repo) FinishRunMeasured(id, status, snapshotID string, bytes int64, errMsg string, m *RunMetrics, fp string) error {
	return r.finishRun(id, status, snapshotID, bytes, errMsg, m, fp)
}

func (r *Repo) finishRun(id, status, snapshotID string, bytes int64, errMsg string, m *RunMetrics, fp string) error {
	now := time.Now().Unix()
	var snap, errCol any
	if snapshotID != "" {
		snap = snapshotID
	}
	if errMsg != "" {
		errCol = errMsg
	}
	var sourceBytes, sourceFiles, filesNew, resticMS, hasParent, selectionFP any
	if m != nil {
		sourceBytes, sourceFiles = m.SourceBytes, m.SourceFiles
		filesNew, resticMS = m.FilesNew, m.ResticMS
		if m.HasParent != nil {
			hasParent = boolToInt(*m.HasParent)
		}
	}
	if fp != "" {
		selectionFP = fp
	}
	res, err := r.db.Exec(`
		UPDATE runs
		SET status = ?, finished_at = ?, snapshot_id = ?, bytes = ?, error = ?, completed = 1,
		    source_bytes = ?, source_files = ?, files_new = ?, restic_ms = ?, has_parent = ?, selection_fp = ?
		WHERE id = ?`,
		status, now, snap, bytes, errCol,
		sourceBytes, sourceFiles, filesNew, resticMS, hasParent, selectionFP, id,
	)
	if err != nil {
		return fmt.Errorf("FinishRun: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("FinishRun: run %s not found", id)
	}
	if status == "success" {
		if _, err := r.db.Exec(acceptBackupOfRun, id); err != nil {
			return fmt.Errorf("FinishRun: %w", err)
		}
	}
	r.notifyRunFinished(RunFinished{RunID: id})
	return nil
}

func boolToInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// FailRunningRun marks targetID's running run, if any, as failed and returns
// how many rows it changed. api.Service's panic recovery needs it because the
// goroutine that would have called FinishRun is the one that panicked.
//
// It assumes one running operation per target, which batchActive or a domain
// lock guarantees except for api.Service.DownloadFlashZip: a panicking flash
// backup could mark the download's "restore" run failed until the download's
// own FinishRun overwrites it.
func (r *Repo) FailRunningRun(targetID, errMsg string) (int64, error) {
	res, err := r.db.Exec(`
		UPDATE runs SET status = 'failed', finished_at = ?, error = ?
		WHERE target_id = ? AND status = 'running'`,
		time.Now().Unix(), errMsg, targetID,
	)
	if err != nil {
		return 0, fmt.Errorf("FailRunningRun: %w", err)
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		r.notifyRunFinished(RunFinished{TargetID: targetID})
	}
	return n, nil
}

// AppendRunError adds to the reason of a finished run something that went wrong
// after it ended.
func (r *Repo) AppendRunError(runID, errMsg string) error {
	res, err := r.db.Exec(`
		UPDATE runs
		SET error = CASE WHEN COALESCE(error, '') = '' THEN ? ELSE error || '; ' || ? END
		WHERE id = ?`, errMsg, errMsg, runID)
	if err != nil {
		return fmt.Errorf("AppendRunError: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("AppendRunError: run %s not found", runID)
	}
	return nil
}

// SetRunLoad stores how busy the host was during a finished run.
func (r *Repo) SetRunLoad(runID, load string) error {
	if _, err := r.db.Exec(`UPDATE runs SET load_summary = ? WHERE id = ?`, load, runID); err != nil {
		return fmt.Errorf("SetRunLoad: %w", err)
	}
	return nil
}

// SetRunGroup ties runID to the parent run of a multi-domain pass such as
// "Backup Everything". An unknown runID is not an error, because this
// bookkeeping must not fail a backup.
func (r *Repo) SetRunGroup(runID, groupID string) error {
	_, err := r.db.Exec(`UPDATE runs SET group_id = ? WHERE id = ?`, groupID, runID)
	if err != nil {
		return fmt.Errorf("SetRunGroup: %w", err)
	}
	return nil
}

// Reasons BombVault itself writes into runs.error; the rest of that column
// comes from restic, rclone or Docker. They are English sentences rather than
// codes because people read the column in `docker logs` and support pastes,
// and web/src/lib/runReason.ts translates them by exact match, which
// TestRunReasonsMatchTheFrontend keeps in step.
const (
	// ReasonInterrupted is written by the startup sweep for runs of a previous
	// process, which can no longer say why it stopped.
	ReasonInterrupted = "interrupted (BombVault restarted mid-run)"

	// ReasonShutdown is written by a process that is shutting down, which tells
	// a stopped container apart from a crash.
	ReasonShutdown = "aborted: BombVault was shut down"

	// ReasonContainerGone marks a definition whose container is no longer on the
	// host. Not a failure: BombVault chose not to run.
	ReasonContainerGone = "container no longer exists on the host"

	// ReasonCancelled is written when the user cancels a running backup, so the
	// row does not read like a failure.
	ReasonCancelled = "cancelled by the user"

	// ReasonStalled begins the reason of a backup the stall guard cancelled.
	// StalledReason writes the whole sentence.
	ReasonStalled = "stopped by the stall guard"

	// ReasonOwnData is written for a restore refused because it would write
	// into BombVault's own data folder or a folder that holds it.
	ReasonOwnData = "this would write into BombVault's own data folder or a folder that holds it; choose another folder"

	// ReasonSetFolderGoneDesktop and ReasonRepoGoneDesktop are what the desktop
	// app records for a set's folder or a local repository that is not there,
	// where a server's reason speaks of the host mount.
	ReasonSetFolderGoneDesktop = "the folder of this set is not on this computer"
	ReasonRepoGoneDesktop      = "the storage location is not on this computer"

	// ReasonDeferralGaveUp is the failed backup of a container whose app was
	// still busy when its wait ended, set to give up then.
	ReasonDeferralGaveUp = "the app was still busy when the wait for it ended"

	// ReasonDeferralUnscheduled and ReasonDeferralSectionOff end the wait of
	// a deferred backup that has no schedule left to belong to.
	ReasonDeferralUnscheduled = "the wait for the app ended because the container left the schedule"
	ReasonDeferralSectionOff  = "the wait for the app ended because the containers were switched off"

	// ReasonDeferredHook defers a backup whose pre-backup command exited with
	// 75. What the command wrote follows after ": ".
	ReasonDeferredHook = "the pre-backup command says the app is busy"
)

// The reasons below defer a backup and carry a name or a number, which the
// page reads back by their pattern in web/src/lib/runReason.ts.

// DeferredSessions is a media server with n sessions that keep it busy.
func DeferredSessions(server string, n int) string {
	if n == 1 {
		return server + " has 1 active session"
	}
	return fmt.Sprintf("%s has %d active sessions", server, n)
}

// DeferredNoAnswer is a media server that could not be asked.
func DeferredNoAnswer(server string) string { return server + " did not answer" }

// DeferredNoKey is a Jellyfin or Emby without its API key.
func DeferredNoKey(server string) string { return server + " has no API key set" }

// DeferredSending is a container that sent kib KB/s or more within the last
// minutes.
func DeferredSending(kib, minutes int) string {
	return fmt.Sprintf("the container sent %d KB/s or more within the last %s", kib, minutesText(minutes))
}

// DeferredMeasuring is a container BombVault has watched for less than the
// minutes its traffic check looks back.
func DeferredMeasuring(minutes int) string {
	return "BombVault has watched the container's traffic for less than " + minutesText(minutes)
}

func minutesText(n int) string {
	if n == 1 {
		return "1 minute"
	}
	return fmt.Sprintf("%d minutes", n)
}

// StalledReason is the reason of a backup the stall guard cancelled after
// going without progress for after, naming the ZFS dataset it was reading when
// there is one. runReason.ts reads the hours and the dataset back out of it.
func StalledReason(after time.Duration, dataset string) string {
	hours := int(after / time.Hour)
	unit := "hours"
	if hours == 1 {
		unit = "hour"
	}
	reason := fmt.Sprintf("%s after %d %s without progress", ReasonStalled, hours, unit)
	if dataset != "" {
		reason += " while reading " + dataset
	}
	return reason
}

// Why a database dump did not produce a snapshot. Each of these may carry a
// detail after a ": " separator, the scrubbed tail of the tool's own output;
// the frontend translates the head by prefix and shows the detail verbatim.
// None of them may begin another one, or a detail could not be told from a
// longer reason (TestRunReasonsAreDistinct).
const (
	ReasonDBDumpAuth          = "database dump failed: the database refused the login"
	ReasonDBDumpPrivileges    = "database dump failed: the database user lacks a privilege the dump needs"
	ReasonDBDumpUnreachable   = "database dump failed: the database server did not accept a connection"
	ReasonDBDumpNoClient      = "database dump failed: no dump tool found in the container"
	ReasonDBDumpSecret        = "database dump failed: a password file could not be read"
	ReasonDBDumpNoCredentials = "database dump failed: no usable credentials in the container settings"
	ReasonDBDumpRedisLogin    = "database dump failed: Redis asks for a login that is not in the container settings"
	ReasonDBDumpValkeyLogin   = "database dump failed: Valkey asks for a login that is not in the container settings"
	ReasonDBDumpMongoDBLogin  = "database dump failed: MongoDB asks for a login that is not in the container settings"
	ReasonDBDumpNotRunning    = "database dump failed: the container is paused or restarting"
	ReasonDBDumpNeedsUpgrade  = "database dump failed: the database's system tables need an upgrade"
	ReasonDBDumpTimeout       = "database dump failed: time limit reached"
	ReasonDBDumpBackupCap     = "database dump failed: the backup's own time limit was reached"
	ReasonDBDumpStalled       = "database dump failed: no progress"
	ReasonDBDumpEmpty         = "database dump failed: the dump was empty"
	ReasonDBDumpIncomplete    = "database dump failed: the dump ended before its completion marker"
	ReasonDBDumpTool          = "database dump failed: the dump tool reported an error"
	ReasonDBDumpDocker        = "database dump failed: Docker refused the command"
	ReasonDBDumpRepository    = "database dump failed: the repository did not accept it"
	ReasonDBDumpHelper        = "database dump failed: the dump helper gave no result"
	ReasonDBDumpMismatch      = "database dump failed: the stored size does not match what was dumped"

	// ReasonDBDumpLeftover is the one dump failure whose run carries a
	// snapshot_id: restic wrote a snapshot that could not be removed again, and
	// the dump list marks that one as damaged. Its detail is the short id.
	ReasonDBDumpLeftover = "database dump failed: a damaged dump snapshot could not be removed"
)

// ReasonRestoreNoRuntime begins the reason of a container restore that Docker
// refused because this host lacks the container's runtime or GPU driver. The
// detail is Docker's refusal, and the restore panel offers a restore without
// them, whose run carries NoteRestoredWithoutRuntime.
const ReasonRestoreNoRuntime = "restore failed: the container used a GPU or runtime this host does not have"

// ReasonRestoreHalfDone begins the reason of a container restore that stopped
// after the container was removed, failed or cancelled. The container was
// created again but left stopped, and the detail says why the restore stopped.
const ReasonRestoreHalfDone = "restore did not finish: the container was created again, stopped, on partly restored data"

// ReasonRestoreFilesNotWritten begins the reason of a restore that only reported
// ownership errors while files of the backup did not arrive, followed by how
// many. restic.ReasonFilesNotWritten writes it.
const ReasonRestoreFilesNotWritten = "restore failed: some files could not be written"

// ReasonRestoreFilesHalfDone begins the reason of a restore of picked files into
// a container's folders that stopped partway, with the detail saying why. The
// container stays stopped, since a file it reads may be partly written.
const ReasonRestoreFilesHalfDone = "restore did not finish: the container was left stopped, because the picked files may be partly written"

// ReasonFlashZipKept is the export run of a flash backup that held less than it
// should. The ZIP from the last complete backup stays in place.
const ReasonFlashZipKept = "the flash backup held less than it should, so the last ZIP was kept"

// ReasonVMRestoreHalfDone begins the reason of a VM restore that stopped after
// it began writing the disks, and the detail says why. The VM stays defined and
// off, since its disks may be partly restored.
const ReasonVMRestoreHalfDone = "restore did not finish: the VM was left off on partly restored disks"

// Notes on a successful run, shown in a warning tone: the work was done, but
// not as completely as the user would expect.
const (
	// NoteRestoredWithoutRuntime is the note of a restore told to leave the
	// GPU and runtime out. A restore joins its notes with "; ".
	NoteRestoredWithoutRuntime = "restored without the GPU or runtime the container used"

	// NoteRestoredWithoutLinks names the containers after ": ", which Docker
	// would not have linked because they were missing or stopped.
	NoteRestoredWithoutLinks = "restored without links to containers that are not running"

	// NoteContainersNotBack names after ": " the containers a backup, an
	// update or a restore took down or recreated and that do not run again.
	NoteContainersNotBack = "some containers did not start again"

	// NoteRestoreLeftOut names after ": " the folders a backup holds and a restore
	// did not write, since they hold files now and are no longer in the selection.
	NoteRestoreLeftOut = "folders in this backup were left out, because they hold files now and are no longer selected"

	// NoteStackFolderFailed is on the restore run of every member, with restic's
	// reason after ": ", when the project folder of its stack did not come back.
	// The members stay stopped, since the folder may be half written.
	NoteStackFolderFailed = "the project folder of this stack did not come back, so the container was left stopped"

	// NoteRestoredWithoutData is a stack member with database dumps and no files
	// backup, recreated without its data and left stopped.
	NoteRestoredWithoutData = "restored without its data, because only database dumps of it exist: start it and import a dump"

	// NoteStackNotStarted says after ": " why a restored stack member stays
	// stopped although it ran when it was backed up.
	NoteStackNotStarted = "restored and left stopped"

	// NoteNoNetworkUntilRestart names after ": " the containers left running on
	// the network of a container a backup stopped and started, which is gone.
	NoteNoNetworkUntilRestart = "some containers have no network until they are restarted"

	// NoteDBDumpOneDatabase says the credentials in the container reach one
	// database rather than the whole server.
	NoteDBDumpOneDatabase = "database dump covers one database only"

	// NoteDBDumpNotRecorded sits on the backup run, because it is written
	// exactly when the dump's own run could not be started.
	NoteDBDumpNotRecorded = "database dump skipped: its run could not be recorded"

	// NoteDataOutsideHost names after ": " the data folders of a container that
	// BombVault cannot reach through Host Data, so its backup holds the
	// definition only.
	NoteDataOutsideHost = "data folders outside Host Data were not backed up"

	// NoteDataMissing names after ": " the data folders of a container that lie
	// inside Host Data and are not there right now.
	NoteDataMissing = "data folders that could not be found were not backed up"

	// NoteImageNotSaved is a container whose image no registry has and whose
	// backup went on without it.
	NoteImageNotSaved = "the self-built image could not be backed up"

	// NoteFilesUnreadable is followed by ": " and restic's reason, which names
	// a file it could not read.
	NoteFilesUnreadable = "some files could not be read and are missing from this backup"

	// NoteFilesInUse names after ": " the files a backup left out because
	// another program held them open.
	NoteFilesInUse = "some files were open in another program and are missing from this backup"

	// NoteFoldersMissing names after ": " the selected folders a backup found
	// gone or emptied.
	NoteFoldersMissing = "selected folders are missing from this backup"

	// NoteBackupEmpty is a backup that read no files where earlier ones held some.
	NoteBackupEmpty = "this backup holds no files, while earlier backups held some"

	// NoteOlderBackupsKept follows any of the notes above. It is what holds the
	// item's old backups back from every aging pass until a complete backup.
	NoteOlderBackupsKept = "older backups were kept"

	// NoteStackFolderEmpty names after ": " the project folder of a stack, on the
	// run of a member, since a stack's folder has no run of its own.
	NoteStackFolderEmpty = "the project folder of this stack holds no files and was not backed up"

	// NoteVMTPMLeftOut says a VM's backup does not hold the state of its TPM,
	// which has no path BombVault can read, as with an emulated TPM.
	NoteVMTPMLeftOut = "the state of the VM's TPM is not in this backup"

	// NoteVMDisksLeftOut names after ": " the disks of a VM that its backup does
	// not read, each with its kind.
	NoteVMDisksLeftOut = "some disks of the VM are not in this backup"

	// NoteRepoLeftOut names after ": " the repository a folder set's backup
	// left out because it lies inside the set's folder.
	NoteRepoLeftOut = "the storage location of the backups lies inside this folder and was left out"

	NoteDBImportKeptOld = "database imported; the previous data folder was kept"
	NoteDBImportErrors  = "database imported with errors"
)

// What an import appends to its note or reason, after "; " and before ": " and
// the names of the apps it stopped for the import.
const (
	ImportTailAppsDown    = "could not start these apps again"
	ImportTailAppsStopped = "these apps stay stopped until the data folder is sorted out"
)

// Why importing a dump back into a container did not finish. The detail says
// which folder holds the data that is still there.
const (
	ReasonDBImportPrepare  = "database import failed before it started, the old data is back in place"
	ReasonDBImportRollback = "database import failed and the old data could not be put back"
	ReasonDBImportFailed   = "database import failed: the import tool reported an error"
)

// ReapInterruptedRuns marks every run still in 'running' as failed and returns
// how many it changed. It runs once at startup: BombVault is a single process,
// so such a run was orphaned by a crash or an update. The finished_at it
// writes is the restart time, not the end of the work. A ZFS replica run's
// reason ends in the reason code its card reads.
//
// An off-site copy left open goes the same way. Every reader of offsite_runs
// skips an open row, so a copy cut off by a kill would otherwise show
// neither as running nor as failed.
func (r *Repo) ReapInterruptedRuns() (int64, error) {
	now := time.Now().Unix()
	var n int64
	err := r.inTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`
			UPDATE runs
			SET status = 'failed', finished_at = ?,
				error = CASE WHEN kind = ? THEN ? ELSE ? END
			WHERE status = 'running'`, now,
			ZFSReplicaRunKind, ReasonInterrupted+" [interrupted]", ReasonInterrupted)
		if err != nil {
			return err
		}
		runs, _ := res.RowsAffected()
		res, err = tx.Exec(`UPDATE offsite_runs SET finished_at = ?, ok = 0, error = ? WHERE finished_at IS NULL`,
			now, ReasonInterrupted)
		if err != nil {
			return err
		}
		copies, _ := res.RowsAffected()
		res, err = tx.Exec(`UPDATE android_runs SET status = 'failed', finished_at = ?, error = ?, error_code = 'interrupted' WHERE status = 'running'`,
			now, ReasonInterrupted)
		if err != nil {
			return err
		}
		phone, _ := res.RowsAffected()
		n = runs + copies + phone
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("ReapInterruptedRuns: %w", err)
	}
	return n, nil
}

// LastSuccessfulBackup returns the most recent successful backup run for targetID, or nil.
func (r *Repo) LastSuccessfulBackup(targetID string) (*Run, error) {
	row := r.db.QueryRow(`
		SELECT `+runCols+`
		FROM runs
		WHERE target_id = ? AND kind = 'backup' AND status = 'success'
		ORDER BY started_at DESC, rowid DESC
		LIMIT 1`, targetID)
	run, err := scanRun(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("LastSuccessfulBackup: %w", err)
	}
	return &run, nil
}

// LastCompleteBackup returns the most recent successful backup run for targetID
// that saw all it should, or nil.
func (r *Repo) LastCompleteBackup(targetID string) (*Run, error) {
	row := r.db.QueryRow(`
		SELECT `+runCols+`
		FROM runs
		WHERE target_id = ? AND kind = 'backup' AND status = 'success' AND snapshot_id != ''
		  AND COALESCE(error, '') NOT LIKE '%' || ? || '%'
		ORDER BY started_at DESC, rowid DESC
		LIMIT 1`, targetID, NoteOlderBackupsKept)
	run, err := scanRun(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("LastCompleteBackup: %w", err)
	}
	return &run, nil
}

// TargetsWithOlderBackupsKept lists the targets whose newest successful backup
// holds less than it should. A failed run writes no snapshot and decides nothing.
func (r *Repo) TargetsWithOlderBackupsKept() (map[string]bool, error) {
	rows, err := r.db.Query(`
		SELECT target_id FROM runs AS newest
		WHERE kind = 'backup' AND status = 'success' AND error LIKE '%' || ? || '%'
		  AND NOT EXISTS (
			SELECT 1 FROM runs AS later
			WHERE later.target_id = newest.target_id AND later.kind = 'backup'
			  AND later.status = 'success'
			  AND (later.started_at > newest.started_at OR later.started_at = newest.started_at AND later.rowid > newest.rowid))`,
		NoteOlderBackupsKept)
	if err != nil {
		return nil, fmt.Errorf("TargetsWithOlderBackupsKept: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("TargetsWithOlderBackupsKept: %w", err)
		}
		out[id] = true
	}
	return out, rows.Err()
}

// AddRunNote puts a note in front of what a finished run already says.
func (r *Repo) AddRunNote(id, note string) error {
	_, err := r.db.Exec(`
		UPDATE runs SET error = CASE WHEN COALESCE(error, '') = '' THEN ? ELSE ? || '; ' || error END WHERE id = ?`, note, note, id)
	if err != nil {
		return fmt.Errorf("AddRunNote: %w", err)
	}
	return nil
}

// LastRestoreRun returns the most recent restore run for targetID, or nil.
func (r *Repo) LastRestoreRun(targetID string) (*Run, error) {
	row := r.db.QueryRow(`
		SELECT `+runCols+`
		FROM runs
		WHERE target_id = ? AND kind = 'restore'
		ORDER BY started_at DESC, rowid DESC
		LIMIT 1`, targetID)
	run, err := scanRun(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("LastRestoreRun: %w", err)
	}
	return &run, nil
}

// LastRunForTarget returns the most recent backup run for targetID whatever its
// status, or nil. It lets a "container missing" skip warn only on the first
// miss.
func (r *Repo) LastRunForTarget(targetID string) (*Run, error) {
	row := r.db.QueryRow(`
		SELECT `+runCols+`
		FROM runs
		WHERE target_id = ? AND kind = 'backup'
		ORDER BY started_at DESC, rowid DESC
		LIMIT 1`, targetID)
	run, err := scanRun(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("LastRunForTarget: %w", err)
	}
	return &run, nil
}

// lastBackupAmongChunk bounds how many target ids go into one IN (...) clause,
// keeping each query under SQLite's parameter limit however long the list is.
const lastBackupAmongChunk = 400

// LastSuccessfulBackupAmong returns the most recent successful backup among
// ids, or the zero time when none of them has one. A domain's everyN due-gate
// passes only the items its scheduled pass covers (see schedule's
// ContainersDueGate), since overrides and exclusions move items out of it.
//
// An empty list reports the zero time, which the gate reads as due; reading it
// as not due would freeze a domain once its last item was excluded.
func (r *Repo) LastSuccessfulBackupAmong(ids []string) (time.Time, error) {
	var newest time.Time
	for start := 0; start < len(ids); start += lastBackupAmongChunk {
		end := min(start+lastBackupAmongChunk, len(ids))
		chunk := ids[start:end]

		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")
		args := make([]any, 0, len(chunk)+1)
		for _, id := range chunk {
			args = append(args, id)
		}
		args = append(args, saneStampCutoff())
		//nolint:gosec // G202: `placeholders` is a generated "?,?,…" list sized from
		// len(chunk), never user text; every id travels as a bound parameter in args.
		row := r.db.QueryRow(`
			SELECT finished_at
			FROM runs
			WHERE kind = 'backup' AND status = 'success' AND finished_at IS NOT NULL
			  AND target_id IN (`+placeholders+`)`+sanePastStamp+`
			ORDER BY finished_at DESC
			LIMIT 1`, args...) //nolint:gosec // G202: placeholders is a generated "?,?,…" list, never user text; every id is a bound parameter
		ts, err := scanLastBackupTime(row, "LastSuccessfulBackupAmong")
		if err != nil {
			return time.Time{}, err
		}
		if ts.After(newest) {
			newest = ts
		}
	}
	return newest, nil
}

// LastSuccessfulContainerBackup returns the time of the most recent successful
// backup of any container target, or the zero time. It feeds the dashboard's
// RPO chip and the overdue watchdog; the everyN due-gate uses
// LastSuccessfulBackupAmong, which counts only the items the pass runs.
func (r *Repo) LastSuccessfulContainerBackup() (time.Time, error) {
	row := r.db.QueryRow(`
		SELECT finished_at
		FROM runs
		WHERE kind = 'backup' AND status = 'success' AND finished_at IS NOT NULL
		  AND target_id IN (SELECT id FROM targets)`+sanePastStamp+`
		ORDER BY finished_at DESC
		LIMIT 1`, saneStampCutoff())
	return scanLastBackupTime(row, "LastSuccessfulContainerBackup")
}

// LastSuccessfulVMBackup is LastSuccessfulContainerBackup for VM targets.
func (r *Repo) LastSuccessfulVMBackup() (time.Time, error) {
	row := r.db.QueryRow(`
		SELECT finished_at
		FROM runs
		WHERE kind = 'backup' AND status = 'success' AND finished_at IS NOT NULL
		  AND target_id IN (SELECT id FROM vms)`+sanePastStamp+`
		ORDER BY finished_at DESC
		LIMIT 1`, saneStampCutoff())
	return scanLastBackupTime(row, "LastSuccessfulVMBackup")
}

// LastSuccessfulFilesBackup is LastSuccessfulContainerBackup for file sets.
func (r *Repo) LastSuccessfulFilesBackup() (time.Time, error) {
	row := r.db.QueryRow(`
		SELECT finished_at
		FROM runs
		WHERE kind = 'backup' AND status = 'success' AND finished_at IS NOT NULL
		  AND target_id IN (SELECT id FROM file_sets)`+sanePastStamp+`
		ORDER BY finished_at DESC
		LIMIT 1`, saneStampCutoff())
	return scanLastBackupTime(row, "LastSuccessfulFilesBackup")
}

// LastSuccessfulZFSBackup is LastSuccessfulContainerBackup for ZFS items.
func (r *Repo) LastSuccessfulZFSBackup() (time.Time, error) {
	row := r.db.QueryRow(`
		SELECT finished_at
		FROM runs
		WHERE kind = 'backup' AND status = 'success' AND finished_at IS NOT NULL
		  AND target_id IN (SELECT id FROM zfs_datasets)`+sanePastStamp+`
		ORDER BY finished_at DESC
		LIMIT 1`, saneStampCutoff())
	return scanLastBackupTime(row, "LastSuccessfulZFSBackup")
}

// backupTargetsOf is the SQL that picks the run targets of a domain.
var backupTargetsOf = map[string]string{
	"containers": `target_id IN (SELECT id FROM targets)`,
	"vms":        `target_id IN (SELECT id FROM vms)`,
	"files":      `target_id IN (SELECT id FROM file_sets)`,
	"zfs":        `target_id IN (SELECT id FROM zfs_datasets)`,
	"flash":      `target_id = '` + FlashTargetID + `'`,
	"config":     `target_id = '` + ConfigTargetID + `'`,
	"everything": `target_id = '` + EverythingTargetID + `'`,
}

// LastSuccessfulBackupRun returns the newest successful backup run of domain,
// one of BombVault's domains or "everything", and whether there is one.
func (r *Repo) LastSuccessfulBackupRun(domain string) (Run, bool, error) {
	targets, ok := backupTargetsOf[domain]
	if !ok {
		return Run{}, false, fmt.Errorf("LastSuccessfulBackupRun %s: %w", domain, ErrUnknownDomain)
	}
	row := r.db.QueryRow(`SELECT `+runCols+` FROM runs
		WHERE kind = 'backup' AND status = 'success' AND finished_at IS NOT NULL AND `+targets+sanePastStamp+`
		ORDER BY finished_at DESC
		LIMIT 1`, saneStampCutoff()) //nolint:gosec // G202: targets comes from backupTargetsOf, never from the caller
	run, err := scanRun(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Run{}, false, nil
	}
	if err != nil {
		return Run{}, false, fmt.Errorf("LastSuccessfulBackupRun: %w", err)
	}
	return run, true, nil
}

// FlashTargetID is the reserved runs.target_id for the singleton flash domain
// (the Unraid USB). Flash has no per-item table, so its runs carry this fixed
// id, which cannot collide with the hex ids of other targets.
const FlashTargetID = "flash"

// LastSuccessfulFlashBackup returns the time of the last successful flash
// backup, for the flash domain's everyN due-gate.
func (r *Repo) LastSuccessfulFlashBackup() (time.Time, error) {
	row := r.db.QueryRow(`
		SELECT finished_at
		FROM runs
		WHERE kind = 'backup' AND status = 'success' AND finished_at IS NOT NULL AND target_id = ?`+sanePastStamp+`
		ORDER BY finished_at DESC
		LIMIT 1`, FlashTargetID, saneStampCutoff())
	return scanLastBackupTime(row, "LastSuccessfulFlashBackup")
}

// FortressTargetID is the reserved runs.target_id of what other members of
// the fortress did here, such as opening this instance's pages.
const FortressTargetID = "fortress"

// ConfigTargetID is the reserved runs.target_id for the singleton config
// domain, the backup of BombVault's own /config.
const ConfigTargetID = "config"

// LastSuccessfulConfigBackup returns the time of the last successful config
// backup, for the config domain's everyN due-gate.
func (r *Repo) LastSuccessfulConfigBackup() (time.Time, error) {
	row := r.db.QueryRow(`
		SELECT finished_at
		FROM runs
		WHERE kind = 'backup' AND status = 'success' AND finished_at IS NOT NULL AND target_id = ?`+sanePastStamp+`
		ORDER BY finished_at DESC
		LIMIT 1`, ConfigTargetID, saneStampCutoff())
	return scanLastBackupTime(row, "LastSuccessfulConfigBackup")
}

// EverythingTargetID is the reserved runs.target_id for the singleton
// "Backup Everything" pass, which runs every domain in sequence.
const EverythingTargetID = "everything"

// LastEverythingPass returns when the "Backup Everything" pass last reached its
// own end, success or not, for its everyN due-gate.
//
// It reads runs.completed rather than finished_at, because ReapInterruptedRuns
// and FailRunningRun also stamp finished_at and a reboot during an hours-long
// pass is ordinary. Counting that stamp would close the gate, and the anacron
// catch-up with it, for a whole interval.
//
// The status is ignored because the parent run succeeds only when no item
// failed. One item that fails every night, such as a container whose volume is
// gone, would otherwise repeat the whole pass, prune and off-site replication
// included, every night instead of every N days. RecordScheduleJobRun follows
// the same rule for the drill and tamper passes.
func (r *Repo) LastEverythingPass() (time.Time, error) {
	row := r.db.QueryRow(`
		SELECT finished_at
		FROM runs
		WHERE kind = 'backup' AND completed = 1 AND finished_at IS NOT NULL AND target_id = ?`+sanePastStamp+`
		ORDER BY finished_at DESC
		LIMIT 1`, EverythingTargetID, saneStampCutoff())
	return scanLastBackupTime(row, "LastEverythingPass")
}

// scanLastBackupTime reads the nullable finished_at of a last-backup query.
// No rows, NULL and a future stamp (SanitizeRecordedTime) all give the zero
// time.
func scanLastBackupTime(row *sql.Row, label string) (time.Time, error) {
	var ts sql.NullInt64
	if err := row.Scan(&ts); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return time.Time{}, nil
		}
		return time.Time{}, fmt.Errorf("%s: %w", label, err)
	}
	if !ts.Valid {
		return time.Time{}, nil
	}
	return SanitizeRecordedTime(time.Unix(ts.Int64, 0), time.Now()), nil
}

// futureStampTolerance is how far ahead of the reading clock a recorded
// timestamp may be and still count. It absorbs ordinary skew (second rounding,
// an NTP slew mid-run) but not a wrong clock, which is off by days or years.
const futureStampTolerance = 5 * time.Minute

// sanePastStamp filters future stamps inside the query. The currency queries
// are `ORDER BY finished_at DESC LIMIT 1`, so a future row would win the
// ordering and hide every correctly stamped run after it. Pair it with
// saneStampCutoff() as the last bound parameter.
const sanePastStamp = ` AND finished_at <= ?`

// saneStampCutoff is sanePastStamp's bound parameter: the newest instant a
// recorded stamp may carry and still be a measurement of the past.
func saneStampCutoff() int64 { return time.Now().Add(futureStampTolerance).Unix() }

// SanitizeRecordedTime returns at, or the zero time when at lies in the future.
//
// A future stamp comes from a box whose clock was wrong and later corrected (a
// dead CMOS battery, early boot before NTP). Every consumer computes now minus
// last, and a negative result fails silently: the everyN gate and the anacron
// catch-up never fire again, the overdue watchdog never alerts and the RPO chip
// stays green.
func SanitizeRecordedTime(at, now time.Time) time.Time {
	if at.IsZero() || at.After(now.Add(futureStampTolerance)) {
		return time.Time{}
	}
	return at
}

// ListRuns returns up to limit recent runs across all targets, newest first.
func (r *Repo) ListRuns(limit int) ([]Run, error) {
	rows, err := r.db.Query(`
		SELECT `+runCols+`
		FROM runs
		ORDER BY started_at DESC, rowid DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("ListRuns: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite

	var out []Run
	for rows.Next() {
		run, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, run)
	}
	return out, rows.Err()
}

// RecentRunsOfKind returns up to limit finished runs of one kind for a target,
// newest first. A running row is left out: it has no outcome yet, and the
// callers ask for the last thing that happened. Ties on started_at keep their
// insertion order, so a dump and the backup that triggered it stay in sequence
// however coarse the clock is.
func (r *Repo) RecentRunsOfKind(targetID, kind string, limit int) ([]Run, error) {
	rows, err := r.db.Query(`
		SELECT `+runCols+`
		FROM runs
		WHERE target_id = ? AND kind = ? AND status <> 'running'
		ORDER BY started_at DESC, rowid DESC
		LIMIT ?`, targetID, kind, limit)
	if err != nil {
		return nil, fmt.Errorf("RecentRunsOfKind: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite

	var out []Run
	for rows.Next() {
		run, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, run)
	}
	return out, rows.Err()
}

// LastRunOfKind returns the most recent finished run of one kind for a target,
// or nil when there is none.
func (r *Repo) LastRunOfKind(targetID, kind string) (*Run, error) {
	runs, err := r.RecentRunsOfKind(targetID, kind, 1)
	if err != nil {
		return nil, err
	}
	if len(runs) == 0 {
		return nil, nil
	}
	return &runs[0], nil
}

// LastSuccessOfKind returns when a target last had a successful run of one
// kind, as unix seconds, or 0 when it never did.
func (r *Repo) LastSuccessOfKind(targetID, kind string) (int64, error) {
	row := r.db.QueryRow(`
		SELECT finished_at
		FROM runs
		WHERE target_id = ? AND kind = ? AND status = 'success' AND finished_at IS NOT NULL`+sanePastStamp+`
		ORDER BY finished_at DESC
		LIMIT 1`, targetID, kind, saneStampCutoff())
	var at sql.NullInt64
	err := row.Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("LastSuccessOfKind: %w", err)
	}
	return at.Int64, nil
}

// BackupSnapshotsOfRuns maps each of the given run ids to its snapshot, for the
// successful backup runs among them. It pairs a dump with the files backup it
// was taken for; ids of another kind and of failed runs are absent.
func (r *Repo) BackupSnapshotsOfRuns(ids []string) (map[string]string, error) {
	out := map[string]string{}
	for start := 0; start < len(ids); start += lastBackupAmongChunk {
		end := min(start+lastBackupAmongChunk, len(ids))
		if err := r.backupSnapshotsOfChunk(ids[start:end], out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// backupSnapshotsOfChunk collects one IN (...) clause worth of run ids into
// out, keeping each query under SQLite's parameter limit.
func (r *Repo) backupSnapshotsOfChunk(ids []string, out map[string]string) error {
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
	}
	//nolint:gosec // G202: `placeholders` is a generated "?,?,…" list sized from
	// len(ids), never user text; every id travels as a bound parameter in args.
	rows, err := r.db.Query(`
		SELECT id, snapshot_id
		FROM runs
		WHERE kind = 'backup' AND status = 'success' AND snapshot_id IS NOT NULL AND snapshot_id <> ''
		  AND id IN (`+placeholders+`)`, args...)
	if err != nil {
		return fmt.Errorf("BackupSnapshotsOfRuns: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite

	for rows.Next() {
		var id, snap string
		if sErr := rows.Scan(&id, &snap); sErr != nil {
			return fmt.Errorf("BackupSnapshotsOfRuns: %w", sErr)
		}
		out[id] = snap
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("BackupSnapshotsOfRuns: %w", err)
	}
	return nil
}

// RunSnapshotIDs returns every snapshot id a run of this instance recorded.
func (r *Repo) RunSnapshotIDs() (map[string]bool, error) {
	rows, err := r.db.Query(`SELECT DISTINCT snapshot_id FROM runs WHERE snapshot_id IS NOT NULL AND snapshot_id <> ''`)
	if err != nil {
		return nil, fmt.Errorf("RunSnapshotIDs: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("RunSnapshotIDs: %w", err)
		}
		out[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("RunSnapshotIDs: %w", err)
	}
	return out, nil
}

// FailedDBDumpSnapshots returns the snapshots a failed dump of this target left
// behind: restic wrote them and they could not be removed again, so the dump
// list marks exactly those as damaged.
func (r *Repo) FailedDBDumpSnapshots(targetID string) (map[string]bool, error) {
	rows, err := r.db.Query(`
		SELECT snapshot_id
		FROM runs
		WHERE target_id = ? AND kind = 'dbdump' AND status = 'failed'
		  AND snapshot_id IS NOT NULL AND snapshot_id <> ''`, targetID)
	if err != nil {
		return nil, fmt.Errorf("FailedDBDumpSnapshots: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite

	out := map[string]bool{}
	for rows.Next() {
		var snap string
		if sErr := rows.Scan(&snap); sErr != nil {
			return nil, fmt.Errorf("FailedDBDumpSnapshots: %w", sErr)
		}
		out[snap] = true
	}
	return out, rows.Err()
}

// RunsSince returns all runs started at or after since (unix seconds), newest
// first, for the dashboard's backup-health heatmap.
func (r *Repo) RunsSince(since int64) ([]Run, error) {
	rows, err := r.db.Query(`
		SELECT `+runCols+`
		FROM runs
		WHERE started_at >= ?
		ORDER BY started_at DESC, rowid DESC`, since)
	if err != nil {
		return nil, fmt.Errorf("RunsSince: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite

	var out []Run
	for rows.Next() {
		run, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, run)
	}
	return out, rows.Err()
}

// AcknowledgeRuns marks the given runs as acknowledged, removing them from the
// dashboard's failure count, and returns the number of rows affected. An empty
// list runs no query.
func (r *Repo) AcknowledgeRuns(ids []string) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	placeholders := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}
	//nolint:gosec // G202: only "?" placeholders are concatenated; the ids are passed as parameterized args below, never interpolated.
	q := "UPDATE runs SET acknowledged = 1 WHERE id IN (" + strings.Join(placeholders, ", ") + ")"
	res, err := r.db.Exec(q, args...)
	if err != nil {
		return 0, fmt.Errorf("AcknowledgeRuns: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// AcknowledgeAllFailed acknowledges every failed run not yet acknowledged,
// clearing the dashboard's error badge, and returns how many it changed.
func (r *Repo) AcknowledgeAllFailed() (int64, error) {
	res, err := r.db.Exec("UPDATE runs SET acknowledged = 1 WHERE status = 'failed' AND acknowledged = 0")
	if err != nil {
		return 0, fmt.Errorf("AcknowledgeAllFailed: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// RunCounts returns the number of finished backup runs keyed by domain and
// then by status ("success" or "failed"), for the Prometheus
// `bombvault_runs_total` counter. A missing entry means 0.
func (r *Repo) RunCounts() (map[string]map[string]int, error) {
	return r.RunCountsOfKind("backup")
}

// RunCountsOfKind is RunCounts for another kind of run, such as the database
// dumps, which get counters of their own.
func (r *Repo) RunCountsOfKind(kind string) (map[string]map[string]int, error) {
	rows, err := r.db.Query(`
		SELECT
		  CASE
		    WHEN target_id = ?                              THEN 'config'
		    WHEN target_id = ?                              THEN 'flash'
		    WHEN target_id IN (SELECT id FROM vms)          THEN 'vms'
		    WHEN target_id IN (SELECT id FROM file_sets)    THEN 'files'
		    WHEN target_id IN (SELECT id FROM zfs_datasets) THEN 'zfs'
		    WHEN target_id IN (SELECT id FROM targets)      THEN 'containers'
		    ELSE ''
		  END AS domain,
		  status,
		  count(*) AS n
		FROM runs
		WHERE kind = ? AND status IN ('success', 'failed')
		GROUP BY domain, status`, ConfigTargetID, FlashTargetID, kind)
	if err != nil {
		return nil, fmt.Errorf("RunCountsOfKind: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite

	out := map[string]map[string]int{}
	for rows.Next() {
		var domain, status string
		var n int
		if sErr := rows.Scan(&domain, &status, &n); sErr != nil {
			return nil, fmt.Errorf("RunCountsOfKind: %w", sErr)
		}
		if domain == "" {
			continue // deleted or unknown target
		}
		if out[domain] == nil {
			out[domain] = map[string]int{}
		}
		out[domain][status] = n
	}
	return out, rows.Err()
}

func scanRun(s scanner) (Run, error) {
	var run Run
	var finishedAt, bytes, sourceBytes, window, retryAt, copied sql.NullInt64
	var snapID, errCol sql.NullString
	err := s.Scan(
		&run.ID, &run.TargetID, &run.Kind, &run.Status,
		&run.StartedAt, &finishedAt, &snapID, &bytes, &errCol, &run.Acknowledged, &run.GroupID,
		&run.StartedVia, &run.StartedViaKey, &run.Load, &sourceBytes, &run.Subject,
		&window, &run.SnapshotFallback, &retryAt, &copied,
	)
	if err != nil {
		return Run{}, err
	}
	run.SnapshotWindowMS = nullableInt(window)
	run.RetryAt = nullableInt(retryAt)
	run.Copied = nullableInt(copied)
	if finishedAt.Valid {
		run.FinishedAt = &finishedAt.Int64
	}
	if bytes.Valid {
		run.Bytes = bytes.Int64
	}
	run.SourceBytes = nullableInt(sourceBytes)
	if snapID.Valid {
		run.SnapshotID = snapID.String
	}
	if errCol.Valid {
		run.Error = errCol.String
	}
	if run.Status == "failed" {
		run.ErrorCode = errcode.Classify(run.Error)
	}
	return run, nil
}

// SeriesRun is the narrow run row anomaly detection reads. It is separate from
// Run because Run is the shape /api/runs serves, and because a detector needs
// the metric columns to tell a missing value from a measured zero.
type SeriesRun struct {
	ID, Status, SnapshotID, Error string
	// Outcome is a ZFS member's own result within a run, empty for every other
	// series.
	Outcome                                                 string
	StartedAt                                               int64
	FinishedAt                                              int64
	Bytes                                                   int64
	SourceBytes, SourceFiles, FilesNew, ResticMS, HasParent *int64
	SelectionFP                                             *string
}

// RunTargetKind says which series a run belongs to.
type RunTargetKind struct{ TargetID, Kind string }

// UnmeasuredRun is a finished run whose source metrics the backfill can still
// read out of its snapshot. Dataset names the ZFS dataset when the snapshot is
// one member's of a ZFS run, and is empty for the run's own row.
type UnmeasuredRun struct {
	ID, TargetID, Kind, SnapshotID string
	StartedAt                      int64
	Dataset                        string
}

// BackfillMetrics are the figures one backfilled run gets. Bytes is set only
// for a VM run, whose data added is the sum over its file and zvol snapshots.
type BackfillMetrics struct {
	RunMetrics
	Bytes *int64
}

// eligibleRun is the condition for a run the detectors may learn from: it
// succeeded and left either a snapshot or a measurement behind. A success that
// records a decision instead of a backup, such as a container that was gone,
// carries neither and would otherwise read as a source that vanished.
const eligibleRun = `status = 'success'
	AND ((snapshot_id IS NOT NULL AND snapshot_id <> '') OR source_bytes IS NOT NULL)`

const seriesRunColumns = `id, status, snapshot_id, error, started_at, finished_at, bytes,
		source_bytes, source_files, files_new, restic_ms, has_parent, selection_fp`

// ItemSeries returns the newest limit runs of targetID and kind that reached an
// outcome on or before cutoff, newest first. Ties on started_at are broken by
// rowid of the runs table itself, so a dump and the backup that triggered it
// keep their order however coarse the clock is.
func (r *Repo) ItemSeries(targetID, kind string, cutoff int64, limit int) ([]SeriesRun, error) {
	rows, err := r.db.Query(`
		SELECT `+seriesRunColumns+`
		FROM runs
		WHERE target_id = ? AND kind = ? AND status IN ('success', 'failed') AND started_at <= ?
		ORDER BY started_at DESC, rowid DESC
		LIMIT ?`, targetID, kind, cutoff, limit)
	if err != nil {
		return nil, fmt.Errorf("ItemSeries: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite

	var out []SeriesRun
	for rows.Next() {
		run, err := scanSeriesRun(rows)
		if err != nil {
			return nil, fmt.Errorf("ItemSeries: %w", err)
		}
		out = append(out, run)
	}
	return out, rows.Err()
}

// NewDataWindow returns the eligible runs of targetID and kind started within
// [from, cutoff], newest first and at most limit of them. The rows carry what
// the new-data detector reads over a month of runs: the data added, the
// selection fingerprint, the source figures that tell a fresh upload and an
// unmeasured row apart from a measured one, and the snapshot a finding can
// name as the last good backup.
func (r *Repo) NewDataWindow(targetID, kind string, from, cutoff int64, limit int) ([]SeriesRun, error) {
	rows, err := r.db.Query(`
		SELECT id, COALESCE(snapshot_id, ''), started_at, bytes, source_bytes, source_files, files_new, has_parent, selection_fp
		FROM runs
		WHERE target_id = ? AND kind = ? AND started_at BETWEEN ? AND ?
			AND `+eligibleRun+`
		ORDER BY started_at DESC, rowid DESC
		LIMIT ?`, targetID, kind, from, cutoff, limit)
	if err != nil {
		return nil, fmt.Errorf("NewDataWindow: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite

	var out []SeriesRun
	for rows.Next() {
		var run SeriesRun
		var bytes, sourceBytes, sourceFiles, filesNew, hasParent sql.NullInt64
		var fp sql.NullString
		err := rows.Scan(&run.ID, &run.SnapshotID, &run.StartedAt, &bytes,
			&sourceBytes, &sourceFiles, &filesNew, &hasParent, &fp)
		if err != nil {
			return nil, fmt.Errorf("NewDataWindow: %w", err)
		}
		run.Bytes = bytes.Int64
		run.SourceBytes = nullableInt(sourceBytes)
		run.SourceFiles = nullableInt(sourceFiles)
		run.FilesNew = nullableInt(filesNew)
		run.HasParent = nullableInt(hasParent)
		if fp.Valid {
			run.SelectionFP = &fp.String
		}
		out = append(out, run)
	}
	return out, rows.Err()
}

// FirstEligibleRunID returns the id of the oldest eligible run of targetID and
// kind, or an empty string when the series has none. It is how a detector tells
// a quiet item from one whose history only starts here.
func (r *Repo) FirstEligibleRunID(targetID, kind string) (string, error) {
	var id string
	err := r.db.QueryRow(`
		SELECT id FROM runs
		WHERE target_id = ? AND kind = ? AND `+eligibleRun+`
		ORDER BY started_at ASC, rowid ASC
		LIMIT 1`, targetID, kind).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("FirstEligibleRunID: %w", err)
	}
	return id, nil
}

// RunTargets resolves run ids to the series they belong to. Ids with no row are
// left out of the result.
func (r *Repo) RunTargets(ids []string) (map[string]RunTargetKind, error) {
	out := make(map[string]RunTargetKind, len(ids))
	for start := 0; start < len(ids); start += lastBackupAmongChunk {
		end := min(start+lastBackupAmongChunk, len(ids))
		if err := r.runTargetsOfChunk(ids[start:end], out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// runTargetsOfChunk resolves one IN (...) clause worth of run ids into out,
// keeping each query under SQLite's parameter limit.
func (r *Repo) runTargetsOfChunk(ids []string, out map[string]RunTargetKind) error {
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
	}
	//nolint:gosec // G202: `placeholders` is a generated "?,?,…" list sized from
	// len(ids), never user text; every id travels as a bound parameter in args.
	rows, err := r.db.Query(
		`SELECT id, target_id, kind FROM runs WHERE id IN (`+placeholders+`)`, args...)
	if err != nil {
		return fmt.Errorf("RunTargets: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite

	for rows.Next() {
		var id string
		var tk RunTargetKind
		if sErr := rows.Scan(&id, &tk.TargetID, &tk.Kind); sErr != nil {
			return fmt.Errorf("RunTargets: %w", sErr)
		}
		out[id] = tk
	}
	return rows.Err()
}

// RestorePoint is the backup one run left behind: what to restore, and when it
// was taken.
type RestorePoint struct {
	RunID, SnapshotID string
	At                int64
}

// RestorePoints resolves run ids to the backups they left behind. A run that
// stored no snapshot, and an id no run has, is absent from the result.
func (r *Repo) RestorePoints(ids []string) (map[string]RestorePoint, error) {
	out := make(map[string]RestorePoint, len(ids))
	for start := 0; start < len(ids); start += lastBackupAmongChunk {
		end := min(start+lastBackupAmongChunk, len(ids))
		if err := r.restorePointsOfChunk(ids[start:end], out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (r *Repo) restorePointsOfChunk(ids []string, out map[string]RestorePoint) error {
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
	}
	//nolint:gosec // G202: `placeholders` is a generated "?,?,…" list sized from
	// len(ids), never user text; every id travels as a bound parameter in args.
	rows, err := r.db.Query(`
		SELECT id, snapshot_id, COALESCE(finished_at, started_at)
		FROM runs
		WHERE id IN (`+placeholders+`) AND snapshot_id IS NOT NULL AND snapshot_id <> ''`, args...)
	if err != nil {
		return fmt.Errorf("RestorePoints: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite

	for rows.Next() {
		var p RestorePoint
		if sErr := rows.Scan(&p.RunID, &p.SnapshotID, &p.At); sErr != nil {
			return fmt.Errorf("RestorePoints: %w", sErr)
		}
		out[p.RunID] = p
	}
	return rows.Err()
}

// RunStarts maps run ids to when each run started. An id no run has is absent.
func (r *Repo) RunStarts(ids []string) (map[string]int64, error) {
	out := make(map[string]int64, len(ids))
	for start := 0; start < len(ids); start += lastBackupAmongChunk {
		if err := r.runStartsOfChunk(ids[start:min(start+lastBackupAmongChunk, len(ids))], out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (r *Repo) runStartsOfChunk(ids []string, out map[string]int64) error {
	in, args := inClause("id", ids)
	//nolint:gosec // G202: inClause writes placeholders only; the ids travel as bound parameters.
	rows, err := r.db.Query(`SELECT id, started_at FROM runs WHERE `+in, args...)
	if err != nil {
		return fmt.Errorf("RunStarts: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite

	for rows.Next() {
		var id string
		var at int64
		if err := rows.Scan(&id, &at); err != nil {
			return fmt.Errorf("RunStarts: %w", err)
		}
		out[id] = at
	}
	return rows.Err()
}

// UnmeasuredSnapshotRuns lists the successful backup and dump runs that left a
// snapshot but no measurement, and the datasets of ZFS runs that did, oldest
// first. A ZFS run's own row is left out: its snapshot is only its root
// dataset's, and the datasets are measured one by one. Rows are drained before
// returning, because the backfill writes on the same connection.
func (r *Repo) UnmeasuredSnapshotRuns() ([]UnmeasuredRun, error) {
	rows, err := r.db.Query(`
		SELECT id, target_id, kind, snapshot_id, started_at, '' AS dataset, rowid
		FROM runs
		WHERE status = 'success' AND kind IN ('backup', 'dbdump')
			AND snapshot_id IS NOT NULL AND snapshot_id <> '' AND source_bytes IS NULL
			AND target_id NOT IN (SELECT id FROM zfs_datasets)
		UNION ALL
		SELECT r.id, r.target_id, r.kind, m.restic_snapshot, r.started_at, m.dataset, r.rowid
		FROM zfs_run_members m
		JOIN runs r ON r.id = m.run_id
		WHERE r.status IN ('success', 'failed') AND m.outcome = 'backed-up'
			AND m.restic_snapshot <> '' AND m.source_bytes IS NULL
		ORDER BY 5 ASC, 7 ASC, 6 ASC`)
	if err != nil {
		return nil, fmt.Errorf("UnmeasuredSnapshotRuns: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite

	var out []UnmeasuredRun
	for rows.Next() {
		var run UnmeasuredRun
		var rowid int64
		if err := rows.Scan(&run.ID, &run.TargetID, &run.Kind, &run.SnapshotID, &run.StartedAt,
			&run.Dataset, &rowid); err != nil {
			return nil, fmt.Errorf("UnmeasuredSnapshotRuns: %w", err)
		}
		out = append(out, run)
	}
	return out, rows.Err()
}

// SetRunMetrics fills in the metrics of runs that have none and returns how many
// rows it wrote. The guard on source_bytes keeps a backfill from a snapshot,
// which rounds through restic's summary, from replacing what the run itself
// measured.
func (r *Repo) SetRunMetrics(m map[string]BackfillMetrics) (int, error) {
	if len(m) == 0 {
		return 0, nil
	}
	tx, err := r.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("SetRunMetrics begin: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit

	set := 0
	for id, bm := range m {
		var hasParent any
		if bm.HasParent != nil {
			hasParent = boolToInt(*bm.HasParent)
		}
		res, err := tx.Exec(`
			UPDATE runs
			SET source_bytes = ?, source_files = ?, files_new = ?, restic_ms = ?, has_parent = ?,
			    bytes = COALESCE(?, bytes)
			WHERE id = ? AND source_bytes IS NULL`,
			bm.SourceBytes, bm.SourceFiles, bm.FilesNew, bm.ResticMS, hasParent, bm.Bytes, id,
		)
		if err != nil {
			return 0, fmt.Errorf("SetRunMetrics %s: %w", id, err)
		}
		n, _ := res.RowsAffected()
		set += int(n)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("SetRunMetrics commit: %w", err)
	}
	return set, nil
}

func scanSeriesRun(s scanner) (SeriesRun, error) {
	var run SeriesRun
	var snapID, errCol, fp sql.NullString
	var finishedAt, bytes sql.NullInt64
	var sourceBytes, sourceFiles, filesNew, resticMS, hasParent sql.NullInt64
	err := s.Scan(
		&run.ID, &run.Status, &snapID, &errCol, &run.StartedAt, &finishedAt, &bytes,
		&sourceBytes, &sourceFiles, &filesNew, &resticMS, &hasParent, &fp,
	)
	if err != nil {
		return SeriesRun{}, err
	}
	run.SnapshotID = snapID.String
	run.Error = errCol.String
	run.FinishedAt = finishedAt.Int64
	run.Bytes = bytes.Int64
	run.SourceBytes = nullableInt(sourceBytes)
	run.SourceFiles = nullableInt(sourceFiles)
	run.FilesNew = nullableInt(filesNew)
	run.ResticMS = nullableInt(resticMS)
	run.HasParent = nullableInt(hasParent)
	if fp.Valid {
		run.SelectionFP = &fp.String
	}
	return run, nil
}

func nullableInt(v sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	return &v.Int64
}

// ErrRunNotFound reports a run id that no row carries.
var ErrRunNotFound = errors.New("run not found")

// GetRun returns one run by its id.
func (r *Repo) GetRun(id string) (Run, error) {
	row := r.db.QueryRow(`SELECT `+runCols+` FROM runs WHERE id = ?`, id)
	run, err := scanRun(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Run{}, ErrRunNotFound
	}
	if err != nil {
		return Run{}, fmt.Errorf("GetRun: %w", err)
	}
	return run, nil
}

// RunFilter narrows ListRunsFiltered. An empty list means "any".
type RunFilter struct {
	TargetIDs []string
	Kinds     []string
	Statuses  []string
	// Since keeps runs started at or after this unix second when it is set.
	Since int64
	Limit int
}

// How far a caller may stretch one filtered query: enough ids for every item of
// an install and enough rows for the longest answer a tool returns, both well
// inside SQLite's parameter limit.
const (
	runFilterMaxTargets = 2000
	runFilterMaxRows    = 500
)

// ListRunsFiltered returns the runs matching f, newest first. Ties on
// started_at keep their insertion order, so a dump and the backup that
// triggered it stay in sequence however coarse the clock is.
func (r *Repo) ListRunsFiltered(f RunFilter) ([]Run, error) {
	var where []string
	var args []any
	in := func(column string, values []string) {
		if len(values) == 0 {
			return
		}
		where = append(where, column+" IN ("+placeholderList(len(values))+")")
		for _, v := range values {
			args = append(args, v)
		}
	}
	in("target_id", f.TargetIDs[:min(len(f.TargetIDs), runFilterMaxTargets)])
	in("kind", f.Kinds)
	in("status", f.Statuses)
	if f.Since > 0 {
		where = append(where, "started_at >= ?")
		args = append(args, f.Since)
	}
	limit := f.Limit
	if limit <= 0 || limit > runFilterMaxRows {
		limit = runFilterMaxRows
	}
	args = append(args, limit)

	q := `SELECT ` + runCols + ` FROM runs`
	if len(where) > 0 {
		//nolint:gosec // G202: the conditions are built above from column names and
		// generated "?,…" lists; every value travels as a bound parameter in args.
		q += ` WHERE ` + strings.Join(where, " AND ")
	}
	q += ` ORDER BY started_at DESC, rowid DESC LIMIT ?`
	rows, err := r.db.Query(q, args...)
	if err != nil {
		return nil, fmt.Errorf("ListRunsFiltered: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite

	var out []Run
	for rows.Next() {
		run, sErr := scanRun(rows)
		if sErr != nil {
			return nil, fmt.Errorf("ListRunsFiltered: %w", sErr)
		}
		out = append(out, run)
	}
	return out, rows.Err()
}

// placeholderList returns the "?,?,…" list for n bound parameters.
func placeholderList(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// LatestExternalStartAt returns the newest started_at among the finished runs
// of targetIDs that MCP, the API or Home Assistant started at or after since,
// or 0 when there is none. It answers the cooldown that keeps a caller from
// starting the same target again and again, whichever way it came in. A run
// still in flight is left out: the caller's own guard answers that one as busy,
// which says more than a waiting time.
func (r *Repo) LatestExternalStartAt(targetIDs []string, since int64) (int64, error) {
	var newest int64
	for start := 0; start < len(targetIDs); start += lastBackupAmongChunk {
		end := min(start+lastBackupAmongChunk, len(targetIDs))
		chunk := targetIDs[start:end]

		args := make([]any, 0, len(chunk)+1)
		args = append(args, since)
		for _, id := range chunk {
			args = append(args, id)
		}
		//nolint:gosec // G202: placeholderList generates "?,…" from len(chunk); every id is a bound parameter.
		row := r.db.QueryRow(`
			SELECT max(started_at)
			FROM runs
			WHERE started_via != '' AND status <> 'running' AND started_at >= ?
			  AND target_id IN (`+placeholderList(len(chunk))+`)`, args...)
		var at sql.NullInt64
		if err := row.Scan(&at); err != nil {
			return 0, fmt.Errorf("LatestExternalStartAt: %w", err)
		}
		if at.Valid && at.Int64 > newest {
			newest = at.Int64
		}
	}
	return newest, nil
}

// ExternalBackupsSince counts the backups MCP, the API or Home Assistant
// started for targetID at or after since and returns when the oldest of them
// began. It is the daily budget a single item has, and oldest says when the
// next slot frees up. Every attempt counts whatever became of it: the budget is
// about the downtime a start costs, and a backup that failed or was cancelled
// had stopped the container all the same.
func (r *Repo) ExternalBackupsSince(targetID string, since int64) (count int, oldest int64, err error) {
	var first sql.NullInt64
	err = r.db.QueryRow(`
		SELECT count(*), min(started_at)
		FROM runs
		WHERE target_id = ? AND kind = 'backup' AND started_via != ''
		  AND started_at >= ?`, targetID, since).Scan(&count, &first)
	if err != nil {
		return 0, 0, fmt.Errorf("ExternalBackupsSince: %w", err)
	}
	return count, first.Int64, nil
}

// NewestBackupOrigins looks at the newest n successful runs of kind on targetID
// and reports how many there are and how many MCP, the API or Home Assistant
// started. Under a count-only retention policy that is what says whether one
// more such backup would push the last operator-made one out of the repository.
func (r *Repo) NewestBackupOrigins(targetID, kind string, n int) (total, external int, err error) {
	if n <= 0 {
		return 0, 0, nil
	}
	rows, qErr := r.db.Query(`
		SELECT started_via
		FROM runs
		WHERE target_id = ? AND kind = ? AND status = 'success'
		ORDER BY started_at DESC, rowid DESC
		LIMIT ?`, targetID, kind, n)
	if qErr != nil {
		return 0, 0, fmt.Errorf("NewestBackupOrigins: %w", qErr)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite

	for rows.Next() {
		var via string
		if sErr := rows.Scan(&via); sErr != nil {
			return 0, 0, fmt.Errorf("NewestBackupOrigins: %w", sErr)
		}
		total++
		if via != "" {
			external++
		}
	}
	if rErr := rows.Err(); rErr != nil {
		return 0, 0, fmt.Errorf("NewestBackupOrigins: %w", rErr)
	}
	return total, external, nil
}

// BackupStamp is what a list of items says about a target's backup history
// without a query per item. LastRunError is the error of the newest finished
// backup, empty unless that one failed.
type BackupStamp struct {
	LastSuccessAt       int64
	LastDurationSeconds int64
	LastRunAt           int64
	LastRunStatus       string
	LastRunError        string
}

// The history queries of an item list read one series of targets: every target
// with a run, or the single one a caller asks for.
const (
	everyTarget     = `SELECT DISTINCT target_id FROM runs`
	everyTargetKind = `SELECT DISTINCT target_id, kind FROM runs WHERE kind IN ('backup', 'import', 'restore')`
)

// latestBackupsQuery seeks each target's newest finished backup and its newest
// successful one off idx_runs_target_kind_started. Grouping the table by target
// would read every run there is. Both seeks skip future stamps, which would
// otherwise hide every correctly stamped run behind them.
func latestBackupsQuery(series string) string {
	return `
	SELECT series.target_id, good.finished_at, good.started_at, last.started_at, last.status, last.error
	FROM (` + series + `) AS series
	JOIN runs AS last ON last.rowid = (
		SELECT rowid FROM runs
		WHERE target_id = series.target_id AND kind = 'backup'
		  AND finished_at IS NOT NULL AND finished_at <= ?1
		ORDER BY started_at DESC, rowid DESC
		LIMIT 1)
	LEFT JOIN runs AS good ON good.rowid = (
		SELECT rowid FROM runs
		WHERE target_id = series.target_id AND kind = 'backup' AND status = 'success'
		  AND finished_at IS NOT NULL AND finished_at <= ?1
		ORDER BY started_at DESC, rowid DESC
		LIMIT 1)`
}

var (
	latestBackupsByTargetQuery = latestBackupsQuery(everyTarget)
	latestBackupsOfTargetQuery = latestBackupsQuery(`SELECT ?2 AS target_id`)
)

// LatestBackupsByTarget returns every target's newest backup stamps. A target
// without a finished backup is absent.
func (r *Repo) LatestBackupsByTarget() (map[string]BackupStamp, error) {
	return r.backupStamps("LatestBackupsByTarget", latestBackupsByTargetQuery, saneStampCutoff())
}

// LatestBackupsOf is LatestBackupsByTarget for one target.
func (r *Repo) LatestBackupsOf(targetID string) (map[string]BackupStamp, error) {
	return r.backupStamps("LatestBackupsOf", latestBackupsOfTargetQuery, saneStampCutoff(), targetID)
}

func (r *Repo) backupStamps(op, query string, args ...any) (map[string]BackupStamp, error) {
	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite

	out := map[string]BackupStamp{}
	for rows.Next() {
		var target string
		var goodFinished, goodStarted sql.NullInt64
		var lastError sql.NullString
		var stamp BackupStamp
		if sErr := rows.Scan(&target, &goodFinished, &goodStarted, &stamp.LastRunAt, &stamp.LastRunStatus, &lastError); sErr != nil {
			return nil, fmt.Errorf("%s: %w", op, sErr)
		}
		if goodFinished.Valid {
			stamp.LastSuccessAt = goodFinished.Int64
			stamp.LastDurationSeconds = goodFinished.Int64 - goodStarted.Int64
		}
		if stamp.LastRunStatus == "failed" {
			stamp.LastRunError = lastError.String
		}
		out[target] = stamp
	}
	return out, rows.Err()
}

// LastRunsOfKind returns every target's newest finished run of one kind, so a
// list of items costs one query rather than one per item. A running row is left
// out and ties fall to the row written last, as LastRunOfKind has it.
func (r *Repo) LastRunsOfKind(kind string) (map[string]Run, error) {
	rows, err := r.db.Query(`
		SELECT `+runCols+`
		FROM (
			SELECT `+runCols+`,
			       row_number() OVER (PARTITION BY target_id ORDER BY started_at DESC, rowid DESC) AS rank
			FROM runs
			WHERE kind = ? AND status <> 'running'
		)
		WHERE rank = 1`, kind)
	if err != nil {
		return nil, fmt.Errorf("LastRunsOfKind: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite

	out := map[string]Run{}
	for rows.Next() {
		run, sErr := scanRun(rows)
		if sErr != nil {
			return nil, fmt.Errorf("LastRunsOfKind: %w", sErr)
		}
		out[run.TargetID] = run
	}
	return out, rows.Err()
}

// RunBrief is as much of a run as a list of items shows.
type RunBrief struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Status    string `json:"status"`
	StartedAt int64  `json:"startedAt"`
	// Note is what a successful run recorded beside its success, empty for
	// every other run.
	Note string `json:"note"`
}

// recentRunsQuery reads the newest runs of each target and kind off
// idx_runs_target_kind_started, and its window picks a target's newest among
// those. A window over the bare table would read every run there is.
func recentRunsQuery(series string) string {
	return `
	SELECT target_id, id, kind, status, started_at, note
	FROM (
		SELECT r.target_id, r.id, r.kind, r.status, r.started_at,
		       CASE WHEN r.status = 'success' THEN COALESCE(r.error, '') ELSE '' END AS note,
		       row_number() OVER (PARTITION BY r.target_id ORDER BY r.started_at DESC, r.rowid DESC) AS rank
		FROM (` + series + `) AS series
		JOIN runs AS r ON r.rowid IN (
			SELECT rowid FROM runs
			WHERE target_id = series.target_id AND kind = series.kind
			ORDER BY started_at DESC, rowid DESC
			LIMIT ?1)
	)
	WHERE rank <= ?1
	ORDER BY target_id, rank`
}

var (
	recentRunsByTargetQuery = recentRunsQuery(everyTargetKind)
	recentRunsOfTargetQuery = recentRunsQuery(everyTargetKind + ` AND target_id = ?2`)
)

// RecentRunsByTarget returns every target's newest perTarget runs that wrote a
// backup or restored one, newest first, so a list of items costs one query
// rather than one per item. Database dumps and maintenance runs are left out:
// they would crowd the backups out of a short list. Ties on started_at fall to
// the row written last.
func (r *Repo) RecentRunsByTarget(perTarget int) (map[string][]RunBrief, error) {
	return r.recentRuns("RecentRunsByTarget", recentRunsByTargetQuery, perTarget)
}

// RecentRunsOf is RecentRunsByTarget for one target.
func (r *Repo) RecentRunsOf(targetID string, perTarget int) (map[string][]RunBrief, error) {
	return r.recentRuns("RecentRunsOf", recentRunsOfTargetQuery, perTarget, targetID)
}

func (r *Repo) recentRuns(op, query string, args ...any) (map[string][]RunBrief, error) {
	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite

	out := map[string][]RunBrief{}
	for rows.Next() {
		var target string
		var run RunBrief
		if sErr := rows.Scan(&target, &run.ID, &run.Kind, &run.Status, &run.StartedAt, &run.Note); sErr != nil {
			return nil, fmt.Errorf("%s: %w", op, sErr)
		}
		out[target] = append(out[target], run)
	}
	return out, rows.Err()
}

func latestSourceBytesQuery(series string) string {
	return `
	SELECT target_id, source_bytes
	FROM (
		SELECT series.target_id, (
			SELECT source_bytes FROM runs
			WHERE target_id = series.target_id AND kind = 'backup'
			  AND status = 'success' AND source_bytes IS NOT NULL
			ORDER BY started_at DESC, rowid DESC
			LIMIT 1) AS source_bytes
		FROM (` + series + `) AS series
	)
	WHERE source_bytes IS NOT NULL`
}

var (
	latestSourceBytesByTargetQuery = latestSourceBytesQuery(everyTarget)
	latestSourceBytesOfTargetQuery = latestSourceBytesQuery(`SELECT ?1 AS target_id`)
)

// LatestSourceBytesByTarget returns how much each target's newest successful
// backup with a measurement read. A target without one is absent.
func (r *Repo) LatestSourceBytesByTarget() (map[string]int64, error) {
	return r.sourceBytes("LatestSourceBytesByTarget", latestSourceBytesByTargetQuery)
}

// LatestSourceBytesOf is LatestSourceBytesByTarget for one target.
func (r *Repo) LatestSourceBytesOf(targetID string) (map[string]int64, error) {
	return r.sourceBytes("LatestSourceBytesOf", latestSourceBytesOfTargetQuery, targetID)
}

func (r *Repo) sourceBytes(op, query string, args ...any) (map[string]int64, error) {
	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite

	out := map[string]int64{}
	for rows.Next() {
		var target string
		var bytes int64
		if sErr := rows.Scan(&target, &bytes); sErr != nil {
			return nil, fmt.Errorf("%s: %w", op, sErr)
		}
		out[target] = bytes
	}
	return out, rows.Err()
}

// BackupSizesBySnapshot returns what each measured backup or import of
// targetID read, by the id of the snapshot it wrote.
func (r *Repo) BackupSizesBySnapshot(targetID string) (map[string]int64, error) {
	rows, err := r.db.Query(`
		SELECT snapshot_id, source_bytes
		FROM runs
		WHERE target_id = ? AND kind IN ('backup', 'import')
			AND snapshot_id IS NOT NULL AND snapshot_id <> '' AND source_bytes IS NOT NULL`, targetID)
	if err != nil {
		return nil, fmt.Errorf("BackupSizesBySnapshot: %w", err)
	}
	return scanSizes(rows, "BackupSizesBySnapshot")
}

// ZFSBackupSizesByStamp returns what each run of a ZFS entry read over all the
// datasets it backed up, by the run's stamp. A run with a dataset that was not
// measured is absent, so a sum never undercounts.
func (r *Repo) ZFSBackupSizesByStamp(itemID string) (map[string]int64, error) {
	rows, err := r.db.Query(`
		SELECT z.snapshot_name, SUM(m.source_bytes)
		FROM zfs_runs z
		JOIN zfs_run_members m ON m.run_id = z.run_id
		WHERE z.item_id = ? AND m.restic_snapshot <> ''
		GROUP BY z.snapshot_name
		HAVING COUNT(*) = COUNT(m.source_bytes)`, itemID)
	if err != nil {
		return nil, fmt.Errorf("ZFSBackupSizesByStamp: %w", err)
	}
	return scanSizes(rows, "ZFSBackupSizesByStamp")
}

func scanSizes(rows *sql.Rows, label string) (map[string]int64, error) {
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite
	out := map[string]int64{}
	for rows.Next() {
		var key string
		var bytes int64
		if err := rows.Scan(&key, &bytes); err != nil {
			return nil, fmt.Errorf("%s: %w", label, err)
		}
		out[key] = bytes
	}
	return out, rows.Err()
}

// FinishedRunsAfter returns up to limit finished runs that ended after the run
// that finished at at with the given id, ordered by end and then id, so a
// reader can page through the history with the last run it got.
func (r *Repo) FinishedRunsAfter(at int64, id string, limit int) ([]Run, error) {
	rows, err := r.db.Query(`
		SELECT `+runCols+`
		FROM runs
		WHERE finished_at IS NOT NULL AND status != 'running'
		  AND (finished_at > ? OR (finished_at = ? AND id > ?))
		ORDER BY finished_at, id
		LIMIT ?`, at, at, id, limit)
	if err != nil {
		return nil, fmt.Errorf("FinishedRunsAfter: %w", err)
	}
	defer rows.Close() //nolint:errcheck // rows.Close on a completed query is always nil for SQLite

	var out []Run
	for rows.Next() {
		run, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, run)
	}
	return out, rows.Err()
}
