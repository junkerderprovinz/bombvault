// Package backup orchestrates container backup and restore. It is the
// security-critical core and is dependency-injected: it imports ONLY the
// interfaces defined here (Docker, Restic, Templates, Runs) and never the
// concrete dockercli/restic packages, so it is fully unit-testable with fakes.
//
// Ported safeguards (SEC parity with the TypeScript implementation):
//   - Backup ALWAYS restarts the container, even if the backup fails.
//   - Restore is gated on an explicit confirmation flag.
//   - Restore validates the snapshot id against a strict hex pattern
//     (arg-injection guard; restic also gets a `--` end-of-options guard).
//   - Restore re-inspects the LIVE container by name and aborts on a name
//     mismatch before the destructive stop/remove (wrong-target guard).
//   - Restore targets "/" so backed-up absolute appdata paths land at origin.
//   - The recreated container preserves the original's security-relevant fields
//     (delegated to Docker.CreateAndStart, which maps them).
package backup

import (
	"context"
	"errors"
	"fmt"
	"log"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/compose"
	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/progress"
	"github.com/junkerderprovinz/bombvault/internal/redact"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// ---------------------------------------------------------------------------
// DI types & interfaces (the seam — no concrete adapters imported)
// ---------------------------------------------------------------------------

// Sentinel errors returned by the restore guards so the API layer can branch on
// them with errors.Is (e.g. to map to a 4xx) without string matching.
var (
	// ErrNotConfirmed is returned when a restore is attempted without the
	// explicit confirmation flag set.
	ErrNotConfirmed = errors.New("restore: not confirmed (confirm must be true)")
	// ErrInvalidSnapshotID is returned when the snapshot id fails the strict
	// hex validation (arg-injection guard).
	ErrInvalidSnapshotID = errors.New("restore: invalid snapshot id (must be 8 to 64 lowercase hex)")
	// ErrRestoreConflict is returned by the pre-flight check when the container's
	// static IP or a published host port is already held by another container.
	// It wraps a human-readable list of the conflicts; nothing destructive has
	// run yet, so the user can free the resources and retry.
	ErrRestoreConflict = errors.New("restore: ip/port conflict")
	// ErrListNetworks is returned when the network check cannot read the host's
	// networks from Docker.
	ErrListNetworks = errors.New("restore: list networks")
	// ErrVMNotInstalled is returned by a VM backup when the host no longer defines
	// the domain (deleted, or a template that was undefined). The scheduled job
	// treats it as a skip, not a failure, so a leftover schedule entry for a
	// removed VM doesn't error every night.
	ErrVMNotInstalled = errors.New("vm not installed on host (backups only); skipped")
	// ErrContainerNotInstalled is the container counterpart to ErrVMNotInstalled:
	// returned when the host no longer has the container (removed, but still a
	// scheduled backup target). The scheduled job treats it as a skip, not a
	// failure, so a leftover schedule entry for a removed container doesn't error
	// every night (#57).
	ErrContainerNotInstalled = errors.New("container not present on host (backups only); skipped")
)

// Summary is the result of a successful backup.
type Summary struct {
	SnapshotID string
	Bytes      int64
	// Measured is true when restic reported its totals for this backup. It is
	// false for a container with no appdata paths, where restic never ran, and
	// for a summary line without totals; the fields below are then recorded as
	// nothing rather than as zeros.
	Measured    bool
	SourceBytes int64
	SourceFiles int64
	FilesNew    int64
	// FilesChanged is how many files differ from the backup before.
	FilesChanged int64
	ResticMS     int64
	// HasParent is filled in by the service adapter when it had to ask whether
	// restic found a parent snapshot. Nil means unknown.
	HasParent *bool
	// SelectionFP fingerprints what the item was configured to back up, set by
	// the adapter that produced this summary. It travels with the numbers it
	// belongs to, so a dump and the container backup around it keep their own.
	SelectionFP string
	// Unreadable is restic's reason when it left out files it could not read,
	// empty when it read everything.
	Unreadable string
	// Missing names the selected folders this backup found gone or emptied,
	// comma-separated.
	Missing string
	// Emptied says it read no files at all where earlier backups held some.
	Emptied bool
}

// SawLess reports whether the backup holds less than it was meant to, so that
// it must not count against the good ones before it.
func (s Summary) SawLess() bool {
	return s.Unreadable != "" || s.Missing != "" || s.Emptied
}

// Plus adds o into s: the file disks of a VM plus each of its zvol disks. The
// snapshot id, the parent flag and the fingerprint stay s's, the first reason
// for unreadable files is kept, and the result
// counts as measured only when both sides are, so a partly unmeasured run
// records nothing instead of an undercount.
func (s Summary) Plus(o Summary) Summary {
	s.Bytes += o.Bytes
	s.SourceBytes += o.SourceBytes
	s.SourceFiles += o.SourceFiles
	s.FilesNew += o.FilesNew
	s.FilesChanged += o.FilesChanged
	s.ResticMS += o.ResticMS
	s.Measured = s.Measured && o.Measured
	if s.Unreadable == "" {
		s.Unreadable = o.Unreadable
	}
	return s
}

// Docker is the subset of host control the orchestrator needs. The rich
// container profile travels as model.Inspect so all security-relevant fields
// reach the real adapter on recreate (SEC §8). The orchestrator imports only
// the model types — never the concrete dockercli adapter (the DI seam).
type Docker interface {
	Stop(ctx context.Context, name string, timeout time.Duration) error
	Start(ctx context.Context, name string) error
	// WaitRunning blocks until the named container reports Running, or timeout.
	// A backed-up target must be running again before its network-namespace
	// dependents (network_mode: container:<target>) can restart.
	WaitRunning(ctx context.Context, name string, timeout time.Duration) error
	// Health returns the readiness snapshot of a container (Running, whether it
	// defines a Docker healthcheck, and whether that healthcheck is currently
	// healthy). The health-gated ordered restart polls this to wait for a
	// dependency to be ready before starting the containers that depend on it.
	Health(ctx context.Context, name string) (model.Health, error)
	Remove(ctx context.Context, name string) error
	Pull(ctx context.Context, image string) error
	CreateAndStart(ctx context.Context, in model.Inspect, start bool) error
	// InspectName returns the live container's name (the adapter normalizes it),
	// or "" when no such container exists.
	InspectName(ctx context.Context, name string) (string, error)
	// Allocations reports the static IP / published host ports every container
	// currently holds, for the restore pre-flight conflict check.
	Allocations(ctx context.Context) ([]model.Allocation, error)
	// Networks returns the names of the networks on this host.
	Networks(ctx context.Context) ([]string, error)
	// CreateNetwork creates a network as a backup recorded it. Docker
	// answering that it exists counts as made.
	CreateNetwork(ctx context.Context, spec model.NetworkSpec) error
	// Exec runs cmd inside the running container (pre/post-backup hooks).
	Exec(ctx context.Context, name string, cmd []string) error
}

// NamespaceRejoiner is the part of a Docker that brings the containers
// sharing a namespace of a recreated container onto the new one. Docker binds
// them to the old container's ID.
type NamespaceRejoiner interface {
	// ContainerID returns the ID of the container named name, or "".
	ContainerID(ctx context.Context, name string) (string, error)
	// RejoinNamespace recreates the containers sharing a namespace of the
	// container oldID so they share parent's, and names those it could not.
	RejoinNamespace(ctx context.Context, oldID, parent string) ([]string, error)
}

// Restic is the subset of the backup engine the orchestrator needs.
type Restic interface {
	// Backup snapshots paths into repo, tagging with tags. Optional excludes are
	// passed to restic --exclude (variadic so container/VM callers pass none); the
	// flash domain passes ".git" to match Unraid's own flash backup.
	Backup(ctx context.Context, repo string, paths, tags []string, excludes ...string) (Summary, error)
	// RestorePaths restores each backed-up path back to its own location as a
	// subtree, so restic never reconciles shared parent dirs (SEC §8 / DR).
	RestorePaths(ctx context.Context, repo, snapshotID string, paths []string) error
	// RestoreSubtreeTo restores the snapshot subtree at subtreePath INTO target
	// (target receives that subtree's contents directly, no absolute-path nesting).
	// Used to place a cross-instance VM restore's disks on a DIFFERENT pool than
	// the source server's paths (subtreePath = the source dir in the snapshot,
	// target = the chosen destination dir).
	RestoreSubtreeTo(ctx context.Context, repo, snapshotID, subtreePath, target string) error
	// VerifySnapshot confirms snapshotID resolves to a readable snapshot in repo.
	// It is the restore PRE-FLIGHT: a missing snapshot, wrong key, or unreachable
	// repo must abort BEFORE any destructive teardown (stop/remove a container,
	// destroy/undefine a VM), so a doomed restore never leaves the target gone.
	VerifySnapshot(ctx context.Context, repo, snapshotID string) error
}

// Templates reads and writes Unraid container templates. Read returns
// (xml, found, err): a genuine not-exist is (\"\", false, nil); a real I/O
// error (e.g. permission) is surfaced so the caller never silently treats it as
// "no template".
type Templates interface {
	Read(dir, name string) (string, bool, error)
	Write(dir, name, xml string) error
}

// Runs records the lifecycle of a backup/restore run.
type Runs interface {
	Start(targetID, kind string) (runID string, err error)
	// Finish records the outcome. sum carries the snapshot id, the new data and,
	// where the run was measured, restic's own totals; a failure passes an empty
	// summary.
	Finish(runID, status string, sum Summary, errMsg string) error
}

// ---------------------------------------------------------------------------
// BackupDeps / RestoreDeps
// ---------------------------------------------------------------------------

// StopContainer is an OTHER container stopped for the duration of a backup
// (e.g. a database). WasRunning is its run-state at backup time: a dependency
// that was already stopped is left exactly as it was — neither stopped nor
// restarted — so a backup never starts a container the user had off (#33).
type StopContainer struct {
	Name string
	// ID is the container the service found under Name. Stop and start go by
	// it, so a name that meanwhile belongs to nothing cannot reach another
	// container through Docker's id prefix match.
	ID         string
	WasRunning bool
	// Service and DependsOn carry the container's compose identity (the
	// com.docker.compose.service label and the service names it depends_on) so the
	// restart-after-backup phase can bring the stopped set back up in dependency
	// order — a dependency before the containers that depend on it — reusing the
	// same topological sort the stack restore uses. Both empty for a container that
	// is not part of a compose project; such containers keep a stable order among
	// themselves.
	Service   string
	DependsOn []string
	// BeforeTarget marks a container the backed-up target depends on in its
	// compose file, such as its database, which starts before the target.
	// The others start after it: the list may as well hold apps that need
	// the target, and some share its network and cannot start before it.
	BeforeTarget bool
	// Joins names the containers whose network, PID or IPC namespace this one
	// shares. Docker refuses to start it while they are stopped.
	Joins []string
	// Sharer marks a container that is stopped only because it shares a
	// namespace of another that goes down.
	Sharer bool
}

func (c StopContainer) ref() string {
	if c.ID != "" {
		return c.ID
	}
	return c.Name
}

// BackupDeps bundles everything BackupContainer needs.
type BackupDeps struct {
	// ContainerRef is the name/id used for stop/start and the `container:<ref>` tag.
	ContainerRef string
	// FormerNames are the entry's aliases. Each becomes a "formerly:<name>" tag,
	// so the link to a renamed entry's history survives in the repository even
	// when the local alias table is lost.
	FormerNames []string
	// ContainerName is the display name used for the template filename.
	ContainerName string
	// RepoPath is the local restic repository path.
	RepoPath string
	// AppdataPaths are the paths included in the backup.
	AppdataPaths []string
	// UnreachableData are host paths of the container's data folders that sit
	// outside the Host Data mount. They are not backed up, and the run says so.
	UnreachableData []string
	// MissingData are host paths of its data folders inside Host Data that are
	// not there right now.
	MissingData []string
	// StopTimeout is how long to wait for a graceful stop before SIGKILL.
	StopTimeout time.Duration
	// TargetID is the run-recording target id.
	TargetID string
	// SnapshotTemplatesDir is where per-snapshot template copies are written.
	SnapshotTemplatesDir string
	// FlashTemplatesDir is where the live Unraid templates are read from.
	FlashTemplatesDir string
	// WasRunning is the container's run state at backup time. When false the
	// container is already stopped, so the backup neither stops nor starts it
	// (and skips the hooks, which need a running container) — a stopped container
	// must stay stopped. When true it is stopped for a consistent backup and
	// restarted afterwards.
	WasRunning bool
	// PreHook / PostHook are optional shell commands run inside the container via
	// `sh -c`. PreHook runs while the container is still up (before stop), so a
	// step that needs a live container (flushing a cache) happens before the
	// snapshot; a PreHook failure aborts the backup (no inconsistent snapshot).
	// A database dump belongs in DBDump, not here. PostHook runs after the
	// container is back up; its failure is logged but never fails the backup.
	// Hooks only run when WasRunning (you cannot exec in a stopped container).
	PreHook  string
	PostHook string
	// Busy, when set, is asked before the pre-hook whether the app is in use.
	// A reason defers the backup: the run is recorded as deferred and the
	// error is a *DeferredError, as for a pre-hook that exits ExitTempFail.
	// Like the hooks it is only asked of a running container.
	Busy func(ctx context.Context) string
	// Regardless runs the backup when the app is busy: Busy is not asked and
	// a pre-hook exit of ExitTempFail lets the backup go on.
	Regardless bool
	// SaveImage stores the container's image, which no registry has, and is nil
	// for any other image. A failure becomes a note on the run.
	SaveImage func(ctx context.Context) error
	// DBDump, when non-nil, streams a logical dump of this container's database
	// into the repository as its own snapshot, after PreHook and before the stop,
	// while the server still runs. It is never fatal: its outcome is a run of its
	// own. Skipped when !WasRunning. A nil plan leaves argv, tags, exec calls and
	// run records exactly as they are without one.
	DBDump   *DBDumpPlan
	DBDumper DBDumper
	// OnDBDumpDone hands the dump's recorded outcome to the caller, which sends
	// the notification once the backup's own result is known.
	OnDBDumpDone func(DBDumpOutcome)
	// Committed is called once the backup has written what it keeps, before the
	// containers are started again. A cancel from there on could not undo the
	// backup, so the caller stops offering one.
	Committed func()
	// Step is called with progress.StepStop, StepRead and StepStart as a backup
	// that stops something reaches each of them.
	Step func(step string)
	// StopContainers are OTHER containers to stop for the duration of this
	// backup (e.g. a database) and restart afterwards. Each carries its own
	// WasRunning: a dependency that was already stopped is left untouched
	// (neither stopped nor restarted). Stop/start is best-effort: a failure is
	// logged but never fails the backup. On restart they are brought back up in
	// compose depends_on order (always applied — strictly safer than unordered).
	StopContainers []StopContainer
	// HealthWait, when true, makes the restart-after-backup phase wait for each
	// stopped dependency to become ready (its Docker healthcheck reports "healthy",
	// or — with no healthcheck — Running plus a short grace) BEFORE starting the
	// containers that depend on it, so a dependency is never beaten to a start by
	// the service that needs it (#119). The depends_on ordering itself is always
	// applied; only this wait is governed by the flag. Default-off in the zero
	// value; the service layer passes the user setting.
	HealthWait bool
	// HealthTimeout bounds the per-container health wait: after it elapses the
	// restart logs a warning and proceeds to the dependents anyway, so the backup
	// flow never hangs forever on a container that never turns healthy. <=0 uses
	// defaultHealthTimeout.
	HealthTimeout time.Duration
	// UpdateAfterBackup is the "update after successful backup" step. It looks
	// for a newer image and returns what recreates the container from it, or
	// nil when there is none. The recreate runs while the dependents are down,
	// or they break against the target while it is torn down (#119); after a
	// snapshot read they are stopped once more for it. Skipped when the backup
	// failed. Both functions own their errors and must not panic.
	UpdateAfterBackup func() (apply func() []string)
	// Snapshot, when set, holds the containers down only while it takes a ZFS
	// snapshot of their data, and the backup is read from that snapshot. Nil
	// stops them for the whole backup. Used only for a running container.
	Snapshot ContainerSnapshot
	// Stack, when set, stops and starts the containers instead of this backup,
	// once for every member of the compose stack backed up together.
	Stack Stack
	// OnWindow receives how long a backup read from a snapshot held the
	// containers down.
	OnWindow func(time.Duration)
	// Clock measures that window; nil is time.Now.
	Clock func() time.Time
	// Restarts remembers the containers the backup holds down, so a process
	// that dies before starting them again does it at its next start. Nil
	// remembers nothing.
	Restarts RestartMarker
	// CutOff names the containers that share a namespace of one that goes down
	// and are left running, so they end up on a network that is gone. The run
	// says so.
	CutOff []string
	// OnNotBack receives the containers that do not run again or are cut off,
	// once the run's outcome is known.
	OnNotBack func(names []string)
	// Excludes are restic --exclude patterns for this container's backup
	// (already resolved to the paths restic stores).
	Excludes []string

	Docker    Docker
	Restic    Restic
	Templates Templates
	Runs      Runs
}

// RestartMarker records which containers are down for a backup.
type RestartMarker interface {
	Mark(names []string) error
	Clear(names []string) error
}

// markDown records the containers about to go down. A failed record costs
// only the restart after a crash, not the backup.
func markDown(d BackupDeps, down []StopContainer) {
	if d.Restarts == nil || len(down) == 0 {
		return
	}
	names := make([]string, len(down))
	for i, c := range down {
		names[i] = c.Name
	}
	if err := d.Restarts.Mark(names); err != nil {
		log.Printf("backup: recording the containers about to stop failed: %v", err)
	}
}

// clearDown drops the record of every container in down once the backup has
// tried to start them again, and returns those that do not run. The record is
// only for a process that dies first: one that did not come back is the user's
// to look at, and starting it at some later boot would override whatever they
// decided in between.
func clearDown(ctx context.Context, d BackupDeps, down []StopContainer) (notRunning []string) {
	if len(down) == 0 {
		return nil
	}
	names := make([]string, len(down))
	for i, c := range down {
		names[i] = c.Name
		if h, err := d.Docker.Health(ctx, c.ref()); err == nil && !h.Running {
			log.Printf("backup: %q did not come back after the backup", c.Name)
			notRunning = append(notRunning, c.Name)
		}
	}
	if d.Restarts != nil {
		if err := d.Restarts.Clear(names); err != nil {
			log.Printf("backup: clearing the record of the restarted containers failed: %v", err)
		}
	}
	return notRunning
}

// leftDownNotes are the notes of a run that left containers down or cut off.
func leftDownNotes(notBack, cutOff []string) []string {
	var notes []string
	if len(notBack) > 0 {
		notes = append(notes, store.NoteContainersNotBack+": "+strings.Join(notBack, ", "))
	}
	if len(cutOff) > 0 {
		notes = append(notes, store.NoteNoNetworkUntilRestart+": "+strings.Join(cutOff, ", "))
	}
	return notes
}

// uniqueNames keeps the first of each name.
func uniqueNames(names []string) []string {
	seen := make(map[string]bool, len(names))
	return slices.DeleteFunc(slices.Clone(names), func(n string) bool {
		dup := seen[n]
		seen[n] = true
		return dup
	})
}

// failureNote is the reason of a failed run with the notes it still has to
// give. The notes survive the length limit of the reason: they name what is
// down now, while the error is about what already went wrong.
func failureNote(err error, notes []string) string {
	reason := truncateErr(err)
	if len(notes) == 0 {
		return reason
	}
	tail := "; " + strings.Join(notes, "; ")
	if room := maxRunReason - len(tail); len(reason) > room {
		reason = reason[:max(room, 0)]
	}
	return reason + tail
}

// splitAroundTarget parts the stopped containers into those the target
// depends on, which start before it, and the rest.
func splitAroundTarget(deps []StopContainer) (before, after []StopContainer) {
	for _, dep := range deps {
		if dep.BeforeTarget {
			before = append(before, dep)
		} else {
			after = append(after, dep)
		}
	}
	return before, after
}

// startBeforeTarget starts the containers the target depends on and, with the
// health wait on, waits until each is ready. It returns those that did not
// start.
func startBeforeTarget(ctx context.Context, d BackupDeps, deps []StopContainer) []string {
	failed := RestartInOrder(ctx, d.Docker, deps, d.HealthWait, d.HealthTimeout)
	if !d.HealthWait {
		return failed
	}
	timeout := d.HealthTimeout
	if timeout <= 0 {
		timeout = defaultHealthTimeout
	}
	for _, dep := range deps {
		if !slices.Contains(failed, dep.Name) {
			waitHealthy(ctx, d.Docker, dep.ref(), timeout)
		}
	}
	return failed
}

// refreshIDs looks the containers up again by name. Recreating the target
// recreates those that share its namespace, under new IDs.
func refreshIDs(ctx context.Context, docker Docker, deps []StopContainer) {
	r, ok := docker.(NamespaceRejoiner)
	if !ok {
		return
	}
	for i := range deps {
		if id, err := r.ContainerID(ctx, deps[i].Name); err == nil && id != "" {
			deps[i].ID = id
		}
	}
}

// goingDown lists the containers a backup stops: the target when it runs,
// then every running dependency.
func goingDown(d BackupDeps) []StopContainer {
	var down []StopContainer
	if d.WasRunning {
		down = append(down, StopContainer{Name: d.ContainerName, ID: d.ContainerRef})
	}
	for _, dep := range d.StopContainers {
		if dep.WasRunning {
			down = append(down, dep)
		}
	}
	return down
}

// ContainerSnapshot takes the snapshot a container backup reads instead of the
// live data.
type ContainerSnapshot interface {
	// Take snapshots the data while the containers are down and returns what
	// reads that snapshot at the container's own paths.
	Take(ctx context.Context) (SnapshotRead, error)
}

// SnapshotRead backs up from a snapshot exactly as Restic.Backup backs up the
// live paths, so both land in the repository under the same paths and tags.
type SnapshotRead interface {
	Backup(ctx context.Context, repo string, paths, tags []string, excludes ...string) (Summary, error)
	// Release removes the snapshot and whatever showed it. It is called once,
	// on a context nothing cancels.
	Release(ctx context.Context)
}

// RestoreDeps bundles everything RestoreContainer needs.
// RestoreDir is one "restore this source subtree's CONTENTS into this target dir"
// instruction — the seam a remapped (cross-instance / cross-pool) restore uses to
// redirect writes off the source path. Identical shape to VMRestoreDir, aliased so
// container and VM restores share one type.
type RestoreDir = VMRestoreDir

type RestoreDeps struct {
	// Confirmed MUST be true — guard against an accidental destructive restore.
	Confirmed bool
	// RecreateOnly restores a container that has no restic snapshot (a
	// definition-only backup of a stateless container): it is recreated from the
	// captured definition + template, with no snapshot id and no appdata restore.
	RecreateOnly bool
	// ContainerRef is the name/id to stop/remove and re-inspect.
	ContainerRef string
	// ContainerName is the expected live name (wrong-target guard) and the
	// template filename.
	ContainerName string
	// RepoPath is the local restic repository path.
	RepoPath string
	// SnapshotID is the snapshot to restore (validated hex).
	SnapshotID string
	// AppdataPaths are the backed-up absolute paths; each is restored as its own
	// subtree back to origin (restic restore <id>:<path> --target <path>), so
	// restic never tries to reconcile (and fail on) the shared appdata parent.
	AppdataPaths []string
	// RestoreDirs, when non-empty, drives a REMAPPED restore (cross-instance,
	// cross-pool): each entry restores a source subtree's CONTENTS into a chosen
	// destination dir on THIS host, instead of restoring AppdataPaths in place.
	// Empty = the historical in-place restore via AppdataPaths.
	RestoreDirs []RestoreDir
	// SkippedPaths carries the stored paths that had NO mapping in the chosen
	// snapshot (RESTORE-01): they are not restored, and when non-empty the
	// success run record gains a bounded, scrubbed note about them instead of a
	// mid-restore abort (mapping and failure resolution happen in the service's
	// synchronous prepare phase, before the destructive Stop/Remove). The zero
	// value changes nothing.
	SkippedPaths []string
	// Notes go onto the record of a successful run as they are.
	Notes []string
	// TemplateXML is the captured template flashed back on restore.
	TemplateXML string
	// FlashTemplatesDir is where the live Unraid templates live.
	FlashTemplatesDir string
	// Inspect is the captured definition used to recreate the container. The
	// full profile (incl. security fields) flows through CreateAndStart.
	Inspect model.Inspect
	// LeaveStopped, when true, recreates the container but does NOT start it, even
	// if it was running when backed up. Lets a restore rebuild a stack member by
	// member without prematurely starting containers that depend on each other.
	LeaveStopped bool
	// WithoutRuntime recreates the container without its GPU request and with
	// the daemon's default runtime, for a host that lacks them.
	WithoutRuntime bool
	// TargetID is the run-recording target id.
	TargetID string

	Docker Docker
	Images Images
	// LoadImage loads the image id from the repository the restore reads and
	// returns the id it has on this host, "" when the repository does not hold
	// it. Optional.
	LoadImage func(ctx context.Context, id string) (string, error)
	Restic    Restic
	Templates Templates
	Runs      Runs
	// Removals keeps the container the restore removed until it exists again,
	// so the next boot creates it when the process dies in between. Optional.
	Removals RemovalMarker
	// OnNotBack receives the containers that do not run again after the restore.
	OnNotBack func(names []string)
	// Volumes are the Docker volumes outside Host Data that the snapshot
	// holds. VolumeViews creates the missing ones before the container is
	// touched and fills them after its other data.
	Volumes     []VolumeRestore
	VolumeViews VolumeRestorer
}

// VolumeRestore is a Docker volume a restore fills from the snapshot subtree
// Subtree. Volume is what it is created from when it is gone.
type VolumeRestore struct {
	Volume  model.Volume
	Subtree string
}

// VolumeRestorer reaches the Docker volumes Host Data does not.
type VolumeRestorer interface {
	// CreateMissing creates each volume that does not exist.
	CreateMissing(ctx context.Context, vols []VolumeRestore) error
	// Restore writes each volume's subtree of the snapshot into it.
	Restore(ctx context.Context, repo, snapshotID string, vols []VolumeRestore) error
}

// RemovalMarker records a container a restore removed, with the definition
// and the old ID it is created again from.
type RemovalMarker interface {
	Mark(name string, in model.Inspect, oldID string) error
	Clear(name string) error
}

// Images reads and moves the local image tags a restored container is created
// from.
type Images interface {
	// ImageID returns the local image ID ref resolves to, or "" when ref is not
	// on the host.
	ImageID(ctx context.Context, ref string) (string, error)
	// ImageTag points ref at the local image id.
	ImageTag(ctx context.Context, id, ref string) error
}

// ---------------------------------------------------------------------------
// constants & validation
// ---------------------------------------------------------------------------

const (
	kindBackup  = "backup"
	kindRestore = "restore"

	statusSuccess = "success"
	statusFailed  = "failed"
	// statusCancelled records a restore stopped by an intentional user cancel
	// (context.Canceled), distinct from a real failure so it fires no failure
	// alert and the UI can render it neutrally. Free-text runs.status, no migration.
	statusCancelled = "cancelled"

	defaultStopTimeout = 30 * time.Second
	// maxRunReason is the bound of what a run records as its reason.
	maxRunReason = 500
	// recreateAfterFailureTimeout bounds putting a container back after its
	// restore stopped partway, which runs after the restore's own context may
	// have ended.
	recreateAfterFailureTimeout = 2 * time.Minute
	// runningWaitTimeout bounds how long we wait for a just-restarted backup target
	// to report Running before restarting its dependents (netns peers need it live).
	runningWaitTimeout = 60 * time.Second
	// defaultHealthTimeout is the per-container cap for the health-gated ordered
	// restart when BackupDeps.HealthTimeout is unset (<=0). After it elapses the
	// restart logs a warning and proceeds to the dependents, so the flow never hangs.
	defaultHealthTimeout = 120 * time.Second
)

// healthPollInterval (how often the health wait re-inspects a container) and
// healthNoCheckGrace (the settle grace for a container with no Docker healthcheck
// once it reports Running) are vars, not consts, ONLY so the tests can shrink them
// to exercise the wait loop without real-time delays. They are never mutated in
// production.
var (
	healthPollInterval = 2 * time.Second
	healthNoCheckGrace = 4 * time.Second
)

// snapshotIDRe matches a restic short or full snapshot id (8–64 lowercase hex).
var snapshotIDRe = regexp.MustCompile(`^[0-9a-f]{8,64}$`)

// ValidSnapshotID reports whether id is a well-formed restic snapshot id
// (8–64 lowercase hex). Exported so the service layer reuses the same guard for
// file-level restore before shelling out to restic.
func ValidSnapshotID(id string) bool { return snapshotIDRe.MatchString(id) }

// normalizeName strips a single leading slash from a docker container name.
func normalizeName(n string) string {
	return strings.TrimPrefix(n, "/")
}

// pullRef returns the registry reference to pull when recreating a container.
// The inspect's top-level Image is the image ID (sha256:…) which cannot be
// pulled from a registry; the human reference lives in Config.Image. The
// top-level Image is used only as a fallback when Config.Image is empty.
func pullRef(in model.Inspect) string {
	if in.Config.Image != "" {
		return in.Config.Image
	}
	return in.Image
}

// ---------------------------------------------------------------------------
// BackupContainer
// ---------------------------------------------------------------------------

// BackupContainer orchestrates a container backup:
//
//	recordRunStart
//	→ pre-hook → self-built image → database dump → stop → restic backup → capture+persist template
//	→ FINALLY always start (even on error)
//	→ recordRunFinish(success|failed)
//	→ re-throw on failure
//
// The container is GUARANTEED to restart even if the backup throws.
func BackupContainer(ctx context.Context, d BackupDeps) (Summary, error) {
	runID, err := d.Runs.Start(d.TargetID, kindBackup)
	if err != nil {
		return Summary{}, fmt.Errorf("backup: record run start: %w", err)
	}

	deferRun := func(e *DeferredError) (Summary, error) {
		_ = d.Runs.Finish(runID, StatusDeferred, Summary{}, truncateErr(errors.New(e.Reason)))
		return Summary{}, e
	}
	if d.WasRunning && d.Busy != nil && !d.Regardless {
		if reason := d.Busy(ctx); reason != "" {
			return deferRun(&DeferredError{Reason: reason})
		}
	}

	// Pre-backup hook runs while the container is still UP (before stop), so what
	// it writes lands in appdata and is included below. A failure aborts the
	// backup — we never store a snapshot the hook was meant to make consistent.
	// Skipped when the container is already stopped (cannot exec in it).
	if d.WasRunning && d.PreHook != "" {
		if hookErr := d.Docker.Exec(ctx, d.ContainerRef, []string{"sh", "-c", d.PreHook}); hookErr != nil {
			reason, busy := hookDeferral(hookErr)
			switch {
			case busy && !d.Regardless:
				return deferRun(&DeferredError{Reason: reason})
			case busy:
				log.Printf("backup: %s: %s, backing up anyway", d.ContainerName, reason) //nolint:gosec // G706: container names from Docker
			default:
				e := fmt.Errorf("backup: pre-hook: %w", hookErr)
				_ = d.Runs.Finish(runID, statusFailed, Summary{}, truncateErr(e))
				return Summary{}, e
			}
		}
	}

	if d.Stack != nil {
		if wait := d.Stack.Ready(); wait != nil {
			if d.WasRunning {
				runPostHook(ctx, d)
			}
			return deferRun(wait)
		}
	}

	imageSaved := true
	if d.SaveImage != nil {
		err := d.SaveImage(ctx)
		if ctx.Err() != nil {
			e := fmt.Errorf("backup: stopped while saving the image: %w", ctx.Err())
			_ = d.Runs.Finish(runID, statusFailed, Summary{}, truncateErr(e))
			return Summary{}, e
		}
		if err != nil {
			log.Printf("backup: the self-built image of %q could not be saved: %v", d.ContainerName, err) //nolint:gosec // G706: container names from Docker
			imageSaved = false
		}
	}

	// The dump runs against the live database, so it has to happen before the
	// stop. A cancel or a deadline during it ends the backup here, while nothing
	// is stopped yet: there is nothing to restart and no post-hook to run.
	var dumpNote string
	if d.WasRunning && d.DBDump != nil && d.DBDumper != nil {
		dumpNote = runDBDump(ctx, d, runID)
		if ctxErr := ctx.Err(); ctxErr != nil {
			e := fmt.Errorf("backup: stopped after database dump: %w", ctxErr)
			_ = d.Runs.Finish(runID, statusFailed, Summary{}, truncateErr(e))
			return Summary{}, e
		}
	}

	stopTimeout := d.StopTimeout
	if stopTimeout <= 0 {
		stopTimeout = defaultStopTimeout
	}
	// One tag per alias, so a reader matches the snapshot on any of them.
	// restic splits a tag value on commas; the names go unescaped because the
	// takeover only stores names that pass the Docker name check.
	tags := withFormerNames([]string{"container:" + d.ContainerRef, "p1"}, d.FormerNames)

	var (
		summary     Summary
		backupErr   error
		summarySeen bool
		notBack     []string
		cutOff      = slices.Clone(d.CutOff)
	)

	readLive := func() {
		// stoppedDeps tracks the dependency containers we actually stopped, so the
		// restart unwind only starts those (and never spuriously starts a dep when
		// we bailed before stopping them). The full StopContainer is kept (not just
		// the name) so the restart phase has each dep's compose identity for the
		// depends_on ordering.
		var stoppedDeps []StopContainer

		// The restart runs on a context the run's cancellation does not reach.
		// Cancel, BACKUP_MAX_HOURS and shutdown all end ctx, and the Docker SDK
		// refuses a request on a done context at once, so a restart on ctx left
		// every container stopped for its backup stopped for good: cancelling a
		// backup took the app down. Each step below is bounded on its own
		// (runningWaitTimeout, the per-container health timeout).
		restartCtx := context.WithoutCancel(ctx)

		// The containers the target depends on start before it. Whichever
		// defer runs first starts them, so a panic in the one below cannot
		// leave them stopped.
		beforeStarted := false
		startBefore := func() {
			if beforeStarted {
				return
			}
			beforeStarted = true
			before, _ := splitAroundTarget(stoppedDeps)
			notBack = append(notBack, startBeforeTarget(restartCtx, d, before)...)
		}

		// The restart is split across TWO defers so a dependency is NEVER left
		// stopped. This one is registered FIRST, so it runs LAST on unwind: it always
		// brings the stopped dependents back (in compose depends_on order, optionally
		// health-gated, see RestartInOrder), even if the target-restart/hook
		// defer below fails or panics. It is the "never leave a dep stopped" guard.
		defer func() {
			startBefore()
			_, after := splitAroundTarget(stoppedDeps)
			notBack = append(notBack, RestartInOrder(restartCtx, d.Docker, after, d.HealthWait, d.HealthTimeout)...)
			notBack = append(notBack, clearDown(restartCtx, d, goingDown(d))...)
		}()

		// Registered SECOND, so it runs FIRST on unwind. Order matters: bring the
		// backed-up TARGET back and wait until it is actually Running BEFORE the
		// dependents are restarted (by the defer above). Some dependents share the
		// target's network namespace (network_mode: container:<target>) and cannot
		// start until the target is live — restarting them first failed with "cannot
		// join network namespace of a non running container". A target that was not
		// running is left stopped; its dependents are still restarted (best-effort).
		//
		// On a clean backup, the optional WhileDependentsStopped hook then runs while
		// the dependents are STILL down — it may RECREATE the target (the update-after-
		// backup flow), so we re-wait for the target to be Running afterwards so the
		// netns dependents don't start against a torn-down target (bostafari, #119).
		defer func() {
			if d.WasRunning || len(stoppedDeps) > 0 {
				atStep(d.Step, progress.StepStart)
			}
			startBefore()
			targetUp := false
			if d.WasRunning {
				if startErr := d.Docker.Start(restartCtx, d.ContainerRef); startErr != nil {
					if backupErr == nil {
						backupErr = fmt.Errorf("backup: restart container: %w", startErr)
					}
				} else if waitErr := d.Docker.WaitRunning(restartCtx, d.ContainerRef, runningWaitTimeout); waitErr != nil {
					if backupErr == nil {
						backupErr = fmt.Errorf("backup: wait container running: %w", waitErr)
					}
				} else {
					targetUp = true
				}
			}
			if backupErr == nil && d.UpdateAfterBackup != nil {
				if apply := d.UpdateAfterBackup(); apply != nil {
					left := apply()
					notBack = append(notBack, left...)
					refreshIDs(restartCtx, d.Docker, stoppedDeps)
					refreshIDs(restartCtx, d.Docker, d.StopContainers)
					// The target was recreated; it has to be Running before its netns
					// dependents are restarted.
					if targetUp {
						notBack = append(notBack, waitAfterUpdate(restartCtx, d, left)...)
					}
				}
			}
		}()

		// Stop the target for its own backup (consistent appdata) when it was
		// running. A stopped container is backed up in place and left as-is.
		// The stops run on restartCtx: a cancel only aborts the request, the
		// daemon still finishes the stop, and a restart issued before that
		// finds the container running and leaves it to go down for good.
		stops := d.WasRunning || slices.ContainsFunc(d.StopContainers, func(c StopContainer) bool { return c.WasRunning })
		if stops {
			atStep(d.Step, progress.StepStop)
			markDown(d, goingDown(d))
		}
		if d.WasRunning {
			if backupErr = d.Docker.Stop(restartCtx, d.ContainerRef, stopTimeout); backupErr != nil {
				backupErr = fmt.Errorf("backup: stop container: %w", backupErr)
				return
			}
			if ctxErr := ctx.Err(); ctxErr != nil {
				backupErr = fmt.Errorf("backup: cancelled while stopping the container: %w", ctxErr)
				return
			}
		}

		// Stop dependency containers (e.g. a database, or netns peers) for the
		// duration of the backup so their on-disk data is consistent. Best-effort:
		// a stop failure is logged and that dep is left out of the restart set. They
		// are restarted by the defer above, AFTER the target is confirmed running.
		for _, dep := range d.StopContainers {
			if !dep.WasRunning {
				continue // already stopped: leave it exactly as it was (#33)
			}
			if stopErr := d.Docker.Stop(restartCtx, dep.ref(), stopTimeout); stopErr != nil {
				log.Printf("backup: stop dependency %q failed (continuing): %v", dep.Name, stopErr)
				if dep.Sharer {
					cutOff = append(cutOff, dep.Name)
				}
				continue
			}
			stoppedDeps = append(stoppedDeps, dep)
			if ctxErr := ctx.Err(); ctxErr != nil {
				backupErr = fmt.Errorf("backup: cancelled while stopping its dependencies: %w", ctxErr)
				return
			}
		}

		// A container with no existing source paths (a stateless app, or appdata
		// that simply isn't present yet) is still "backed up": its definition +
		// template are captured (here and in the service layer) so it can be
		// recreated on restore. We just skip restic — handing it zero/absent paths
		// fails with "Fatal: all source directories do not exist".
		if len(d.AppdataPaths) > 0 {
			if stops {
				atStep(d.Step, progress.StepRead)
			}
			summary, backupErr = d.Restic.Backup(ctx, d.RepoPath, d.AppdataPaths, tags, d.Excludes...)
			if backupErr != nil {
				return
			}
			summarySeen = true
			if backupErr = keepTemplate(d, summary.SnapshotID); backupErr != nil {
				return
			}
		}
		if d.Committed != nil {
			d.Committed()
		}
	}

	fromSnapshot := d.Snapshot != nil && d.WasRunning
	switch {
	case d.Stack != nil:
		summary, summarySeen, notBack, backupErr = backupInStack(ctx, d, tags, stopTimeout, &cutOff)
	case fromSnapshot:
		summary, summarySeen, notBack, backupErr = backupFromSnapshot(ctx, d, tags, stopTimeout, &cutOff)
	default:
		readLive()
	}

	notBack, cutOff = uniqueNames(notBack), uniqueNames(cutOff)
	if d.OnNotBack != nil && len(notBack)+len(cutOff) > 0 {
		defer d.OnNotBack(uniqueNames(append(slices.Clone(notBack), cutOff...)))
	}
	leftDown := leftDownNotes(notBack, cutOff)
	if backupErr != nil {
		_ = d.Runs.Finish(runID, statusFailed, Summary{}, failureNote(backupErr, leftDown))
		return Summary{}, backupErr
	}

	// Post-backup hook runs with the container back up. Best-effort: a failure is
	// logged but never fails a backup that already succeeded. Skipped when the
	// container was not running (nothing to exec into), and after a snapshot
	// read, which ran it as soon as the container was back.
	if d.WasRunning && !fromSnapshot {
		runPostHook(ctx, d)
	}

	// A container with no appdata paths never ran restic, so its run carries no
	// snapshot and no measurement rather than a row of zeros.
	recorded := Summary{}
	if summarySeen {
		recorded = summary
	}
	notes := []string{}
	if dumpNote != "" {
		notes = append(notes, dumpNote)
	}
	if len(d.UnreachableData) > 0 {
		notes = append(notes, store.NoteDataOutsideHost+": "+strings.Join(d.UnreachableData, ", "))
	}
	if len(d.MissingData) > 0 {
		notes = append(notes, store.NoteDataMissing+": "+strings.Join(d.MissingData, ", "))
	}
	if !imageSaved {
		notes = append(notes, store.NoteImageNotSaved)
	}
	notes = append(notes, leftDown...)
	if err := d.Runs.Finish(runID, statusSuccess, recorded, strings.Join(notes, "; ")); err != nil {
		return summary, fmt.Errorf("backup: record run finish: %w", err)
	}
	return summary, nil
}

// runPostHook runs the post-hook in the container, which is up again.
func runPostHook(ctx context.Context, d BackupDeps) {
	if d.PostHook == "" {
		return
	}
	if err := d.Docker.Exec(ctx, d.ContainerRef, []string{"sh", "-c", d.PostHook}); err != nil {
		log.Printf("backup: post-hook failed (backup is still valid): %v", err)
	}
}

// keepTemplate stores the live Unraid template next to the snapshot it was
// backed up with. Templates.Write prepends "my-", so the copy lands at
// "my-<snapshotID>-<ContainerName>.xml". A container without a template is
// fine; one whose template cannot be read keeps a valid backup and says so in
// the log.
func keepTemplate(d BackupDeps, snapshotID string) error {
	xml, ok, readErr := d.Templates.Read(d.FlashTemplatesDir, d.ContainerName)
	switch {
	case readErr != nil:
		log.Printf("backup: capture template for %q failed (snapshot still valid): %v", d.ContainerName, readErr)
	case ok:
		if err := d.Templates.Write(d.SnapshotTemplatesDir, snapshotID+"-"+d.ContainerName, xml); err != nil {
			return fmt.Errorf("backup: persist template: %w", err)
		}
	}
	return nil
}

// backupFromSnapshot is the middle of a backup that reads a snapshot: the
// containers are down only while it is taken, the post-hook runs as soon as
// they are back, and restic reads the snapshot at the container's own paths
// afterwards. Whatever happens, the containers that were stopped are started
// again, and the snapshot is released.
func backupFromSnapshot(ctx context.Context, d BackupDeps, tags []string, stopTimeout time.Duration, cutOff *[]string) (summary Summary, seen bool, notBack []string, err error) {
	clock := d.Clock
	if clock == nil {
		clock = time.Now
	}
	restartCtx := context.WithoutCancel(ctx)
	keep := func(e error) {
		if err == nil {
			err = e
		}
	}

	var stoppedDeps []StopContainer
	var downSince time.Time
	targetUp, restarted := false, false
	restart := func() {
		if restarted {
			return
		}
		restarted = true
		atStep(d.Step, progress.StepStart)
		before, after := splitAroundTarget(stoppedDeps)
		notBack = startBeforeTarget(restartCtx, d, before)
		if startErr := d.Docker.Start(restartCtx, d.ContainerRef); startErr != nil {
			keep(fmt.Errorf("backup: restart container: %w", startErr))
		} else if waitErr := d.Docker.WaitRunning(restartCtx, d.ContainerRef, runningWaitTimeout); waitErr != nil {
			keep(fmt.Errorf("backup: wait container running: %w", waitErr))
		} else {
			targetUp = true
		}
		notBack = append(notBack, RestartInOrder(restartCtx, d.Docker, after, d.HealthWait, d.HealthTimeout)...)
		if d.OnWindow != nil {
			d.OnWindow(clock().Sub(downSince))
		}
		notBack = append(notBack, clearDown(restartCtx, d, goingDown(d))...)
	}
	defer restart()

	atStep(d.Step, progress.StepStop)
	markDown(d, goingDown(d))
	downSince = clock()
	if stopErr := d.Docker.Stop(restartCtx, d.ContainerRef, stopTimeout); stopErr != nil {
		return Summary{}, false, notBack, fmt.Errorf("backup: stop container: %w", stopErr)
	}
	for _, dep := range d.StopContainers {
		if !dep.WasRunning {
			continue
		}
		if stopErr := d.Docker.Stop(restartCtx, dep.ref(), stopTimeout); stopErr != nil {
			log.Printf("backup: stop dependency %q failed (continuing): %v", dep.Name, stopErr)
			if dep.Sharer {
				*cutOff = append(*cutOff, dep.Name)
			}
			continue
		}
		stoppedDeps = append(stoppedDeps, dep)
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return Summary{}, false, notBack, fmt.Errorf("backup: cancelled while stopping the containers: %w", ctxErr)
	}

	read, takeErr := d.Snapshot.Take(ctx)
	restart()
	if takeErr != nil {
		keep(fmt.Errorf("backup: snapshot: %w", takeErr))
		return Summary{}, false, notBack, err
	}
	release := sync.OnceFunc(func() { read.Release(restartCtx) })
	defer release()

	if targetUp {
		runPostHook(ctx, d)
	}

	if len(d.AppdataPaths) > 0 {
		atStep(d.Step, progress.StepRead)
		var readErr error
		if summary, readErr = read.Backup(ctx, d.RepoPath, d.AppdataPaths, tags, d.Excludes...); readErr != nil {
			return Summary{}, false, notBack, readErr
		}
		if tplErr := keepTemplate(d, summary.SnapshotID); tplErr != nil {
			return Summary{}, false, notBack, tplErr
		}
		seen = true
	}
	release()
	if d.Committed != nil {
		d.Committed()
	}
	if err == nil {
		notBack = append(notBack, updateOnceBack(restartCtx, d, stoppedDeps, stopTimeout)...)
	}
	return summary, seen, notBack, err
}

// updateOnceBack runs the update step of a backup whose containers are running
// again by then, as after a snapshot read or in a stack. Those that need the
// target go down a second time, but only when there is an image to update to.
// It returns the containers that do not run again.
func updateOnceBack(ctx context.Context, d BackupDeps, deps []StopContainer, stopTimeout time.Duration) (notBack []string) {
	if d.UpdateAfterBackup == nil {
		return nil
	}
	apply := d.UpdateAfterBackup()
	if apply == nil {
		return nil
	}
	_, deps = splitAroundTarget(deps)
	markDown(d, deps)
	var stopped []StopContainer
	for _, dep := range deps {
		if err := d.Docker.Stop(ctx, dep.ref(), stopTimeout); err != nil {
			log.Printf("backup: stop dependency %q for the update failed (continuing): %v", dep.Name, err)
			continue
		}
		stopped = append(stopped, dep)
	}
	defer func() {
		notBack = append(notBack, RestartInOrder(ctx, d.Docker, stopped, d.HealthWait, d.HealthTimeout)...)
		notBack = append(notBack, clearDown(ctx, d, deps)...)
	}()
	left := apply()
	refreshIDs(ctx, d.Docker, stopped)
	refreshIDs(ctx, d.Docker, deps)
	return append(left, waitAfterUpdate(ctx, d, left)...)
}

// waitAfterUpdate waits for the target an update recreated, unless the update
// already named it as down in left, in which case nothing will bring it up
// and the wait would only hold the run and its lock. It returns the target
// when it did not come up.
func waitAfterUpdate(ctx context.Context, d BackupDeps, left []string) []string {
	if slices.Contains(left, d.ContainerName) {
		return nil
	}
	if err := d.Docker.WaitRunning(ctx, d.ContainerRef, runningWaitTimeout); err != nil {
		log.Printf("backup: wait container %q running after post-backup step: %v", d.ContainerRef, err)
		return []string{d.ContainerName}
	}
	return nil
}

// atStep tells the caller of a backup which step it has reached.
func atStep(report func(string), step string) {
	if report != nil {
		report(step)
	}
}

// DockerHealth is the part of Docker an ordered restart needs, so a caller
// outside a container backup can reuse it without building a BackupDeps.
type DockerHealth interface {
	Start(ctx context.Context, name string) error
	Health(ctx context.Context, name string) (model.Health, error)
}

// RestartInOrder brings the containers a backup stopped back up in compose
// depends_on order (a dependency before the containers that depend on it),
// reusing the same topological sort the stack restore uses. It is fully
// best-effort: every failure is logged, never returned, so the restart of one
// container can never abort the restart of the others or the flow around it.
//
// With healthWait set, it also waits for each dependency to become ready (its
// Docker healthcheck reports "healthy", or, with no healthcheck, Running plus a
// short grace) before it starts the containers that depend on it, bounded by a
// per-container timeout after which it warns and proceeds so nothing hangs. That
// is what keeps a service (Authelia/Nextcloud) from coming back before the
// dependency it needs (Pi-hole) and staying broken (#119).
//
// Containers not in a compose project (no service label, no depends_on) have no
// edges, so they keep a stable order among themselves and are simply started.
// It returns the names of the containers that did not start.
func RestartInOrder(ctx context.Context, d DockerHealth, deps []StopContainer, healthWait bool, healthTimeout time.Duration) []string {
	if len(deps) == 0 {
		return nil
	}
	services, dependsOn := composeIdentity(deps)
	order := compose.StartOrder(services, dependsOn)
	graph := compose.DepGraph(services, dependsOn)

	timeout := healthTimeout
	if timeout <= 0 {
		timeout = defaultHealthTimeout
	}

	// resolved[i] means dep i no longer blocks its dependents: it is healthy, its
	// wait timed out (we proceed anyway), or it failed to start (a dependent must
	// not wait forever on a container that never came up — these were RUNNING
	// before the backup and we restart them best-effort regardless).
	resolved := make([]bool, len(deps))
	var failed []string
	for _, i := range order {
		// Before starting dep i, make sure every in-set dependency it needs is
		// resolved (ready or given up on). Processing in topological order means
		// those dependencies were started in an earlier iteration; here we wait for
		// them lazily, exactly when a dependent needs them.
		if healthWait {
			for _, j := range graph[i] {
				if !resolved[j] {
					waitHealthy(ctx, d, deps[j].ref(), timeout)
					resolved[j] = true
				}
			}
		}
		if startErr := d.Start(ctx, deps[i].ref()); startErr != nil {
			log.Printf("backup: restart dependency %q failed: %v", deps[i].Name, startErr)
			resolved[i] = true // never let a dependent block on a container that failed to start
			failed = append(failed, deps[i].Name)
		}
	}
	return failed
}

// StopLevels groups deps into the levels a stop walks through: level 0 holds the
// containers nothing else in the set depends on, so the containers of one level
// can be stopped in parallel and a dependency is only stopped once everything
// that needs it is down.
func StopLevels(deps []StopContainer) [][]int {
	if len(deps) == 0 {
		return nil
	}
	services, dependsOn := composeIdentity(deps)
	graph := compose.DepGraph(services, dependsOn)
	dependents := make([][]int, len(deps))
	for i, needs := range graph {
		for _, j := range needs {
			dependents[j] = append(dependents[j], i)
		}
	}

	// A container's dependents come after it in the start order, so walking that
	// order backwards has every dependent's level ready when its turn comes.
	level := make([]int, len(deps))
	order := compose.StartOrder(services, dependsOn)
	for k := len(order) - 1; k >= 0; k-- {
		i := order[k]
		for _, dependent := range dependents[i] {
			if level[dependent]+1 > level[i] {
				level[i] = level[dependent] + 1
			}
		}
	}

	levels := make([][]int, 0, len(deps))
	for i, l := range level {
		for len(levels) <= l {
			levels = append(levels, nil)
		}
		levels[l] = append(levels[l], i)
	}
	return levels
}

func composeIdentity(deps []StopContainer) (services []string, dependsOn [][]string) {
	services = make([]string, len(deps))
	dependsOn = make([][]string, len(deps))
	for i, dep := range deps {
		services[i] = dep.Service
		dependsOn[i] = dep.DependsOn
	}
	for i, dep := range deps {
		for _, owner := range dep.Joins {
			j := slices.IndexFunc(deps, func(c StopContainer) bool { return c.Name == owner })
			if j < 0 {
				continue
			}
			// Unraid templates and plain docker run have no compose service to
			// point an edge at, so the owner gets a stand-in.
			if services[j] == "" {
				services[j] = "container:" + owner
			}
			dependsOn[i] = append(slices.Clip(dependsOn[i]), services[j])
		}
	}
	return services, dependsOn
}

// waitHealthy polls a container until it is ready or timeout elapses. Readiness
// is: its Docker healthcheck reports "healthy"; or, for a container with no
// healthcheck, it reports Running and then a short grace passes. On timeout it
// logs a warning and returns (the caller proceeds — the flow must never hang).
//
// It degrades gracefully on every edge the restart can hit: an inspect error
// (e.g. the container was removed mid-wait, or docker is briefly unreachable)
// stops the wait and returns rather than blocking, and a cancelled context
// returns immediately. It never returns an error — the restart is best-effort.
func waitHealthy(ctx context.Context, d DockerHealth, name string, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for {
		h, err := d.Health(ctx, name)
		if err != nil {
			// Cannot see the container (removed mid-wait, transient docker error):
			// do not block the whole restart on it — log and move on.
			log.Printf("backup: health check for dependency %q failed, proceeding: %v", name, err)
			return
		}
		switch {
		case h.HasHealthcheck:
			if h.Healthy {
				return
			}
		case h.Running:
			// No healthcheck to wait on: Running plus a short settle grace is our
			// readiness signal for the containers that depend on it.
			select {
			case <-ctx.Done():
			case <-time.After(healthNoCheckGrace):
			}
			return
		}
		if time.Now().After(deadline) {
			log.Printf("backup: dependency %q not healthy after %s, proceeding anyway", name, timeout)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(healthPollInterval):
		}
	}
}

// ---------------------------------------------------------------------------
// RestoreContainer
// ---------------------------------------------------------------------------

// RestoreContainer orchestrates a container restore:
//
//	guard Confirmed==true → validate snapshot id
//	→ recordRunStart
//	→ InspectName live re-check (abort on name mismatch, wrong-target guard)
//	→ image of the backup (pull only when missing) → stop (ignore absent)
//	→ remove (ignore absent) → restic restore → write template → CreateAndStart
//	→ recordRunFinish(success|failed)
//
// A restore that stops after the remove creates the container again, stopped.
//
// Returns an error WITHOUT recording a run when not confirmed or the snapshot
// id is invalid (nothing destructive has happened yet).
//
// A database dump is never replayed here: the restored snapshot was taken with
// the container stopped and is the authoritative state.
func RestoreContainer(ctx context.Context, d RestoreDeps) error {
	if !d.Confirmed {
		return ErrNotConfirmed
	}
	// A normal restore requires a valid snapshot id (arg-injection guard); a
	// recreate-only restore (definition-only backup) has no snapshot.
	if !d.RecreateOnly && !snapshotIDRe.MatchString(d.SnapshotID) {
		return ErrInvalidSnapshotID
	}

	runID, err := d.Runs.Start(d.TargetID, kindRestore)
	if err != nil {
		return fmt.Errorf("restore: record run start: %w", err)
	}

	var unlinked []string
	d.Inspect.HostConfig.Links, unlinked = usableLinks(ctx, d.Docker, d.Inspect.HostConfig.Links, d.Inspect.Running && !d.LeaveStopped)
	notBack, restoreErr := runRestore(ctx, d)
	if d.OnNotBack != nil && len(notBack) > 0 {
		defer d.OnNotBack(notBack)
	}
	if restoreErr != nil {
		_ = d.Runs.Finish(runID, restoreOutcome(restoreErr), Summary{}, failureNote(restoreErr, leftDownNotes(notBack, nil)))
		return restoreErr
	}

	// A recreate-only restore has no real snapshot — record an empty id, not the
	// "latest"/"" placeholder that was passed in.
	recordedSnap := d.SnapshotID
	if d.RecreateOnly {
		recordedSnap = ""
	}
	// A partial-mapping restore (RESTORE-01) still records success — the run
	// itself completed — but the note channel says what was left out, so a DR
	// audit never mistakes "success" for "everything came back".
	if err := d.Runs.Finish(runID, statusSuccess, Summary{SnapshotID: recordedSnap}, restoreNote(d, unlinked, notBack)); err != nil {
		return fmt.Errorf("restore: record run finish: %w", err)
	}
	return nil
}

// restoreOutcome maps a restore error to its terminal run status: a user cancel
// (context.Canceled) records "cancelled" — an intentional, non-failure outcome
// that fires no failure alert; anything else is "failed". Shared by the container
// and VM restore orchestrators.
func restoreOutcome(err error) string {
	if errors.Is(err, context.Canceled) {
		return statusCancelled
	}
	return statusFailed
}

// runRestore performs the destructive restore sequence after the guards pass.
func runRestore(ctx context.Context, d RestoreDeps) ([]string, error) {
	// SEC: every appdata path must be absolute and traversal-free. Each is
	// restored as its own subtree back to origin (restore <id>:<path> --target
	// <path>), so restic never reconciles the shared appdata parent directory
	// (which fails on a populated dir: "failed to remove stale item ... is a
	// directory"). This replaces the old single "--target /" restore (SEC-102).
	// A recreate-only restore (definition-only backup) has no paths to restore;
	// otherwise every appdata path must be absolute and traversal-free.
	if !d.RecreateOnly && len(d.AppdataPaths) == 0 && len(d.Volumes) == 0 {
		return nil, errors.New("restore: no appdata paths to restore")
	}
	for _, p := range d.AppdataPaths {
		if !strings.HasPrefix(p, "/") || strings.Contains(p, "..") {
			return nil, fmt.Errorf("restore: unsafe appdata path %q (SEC)", p)
		}
	}

	// Wrong-target guard: re-verify the LIVE container matches the target before
	// the destructive stop/remove. A missing container ("") is fine — a fresh
	// restore recreates it. Any other mismatch aborts.
	liveName, err := d.Docker.InspectName(ctx, d.ContainerRef)
	if err != nil {
		return nil, fmt.Errorf("restore: inspect live container: %w", err)
	}
	if liveName != "" && normalizeName(liveName) != normalizeName(d.ContainerName) {
		return nil, fmt.Errorf(
			"restore aborted: live container %q does not match target %q",
			normalizeName(liveName), normalizeName(d.ContainerName),
		)
	}

	// Pre-flight: refuse to start a destructive restore that we already know will
	// fail because the container's static IP or a published host port is held by
	// ANOTHER running container. Reported BEFORE pull/stop/remove so nothing is
	// changed — the user frees the resource and retries.
	if err := CheckRestoreConflicts(ctx, d.Docker, d.ContainerName, d.Inspect); err != nil {
		return nil, err
	}
	if err := CheckRestoreNetwork(ctx, d.Docker, d.Inspect); err != nil {
		return nil, err
	}
	if err := checkVolumesFrom(ctx, d.Docker, d.Inspect); err != nil {
		return nil, err
	}

	// PRE-FLIGHT: when restoring data, confirm the snapshot is readable BEFORE the
	// destructive stop/remove, so a missing snapshot or an unreadable repo never
	// leaves the container torn down with nothing restored. Skipped for a
	// recreate-only restore (no snapshot, just the definition).
	if len(d.AppdataPaths) > 0 || len(d.Volumes) > 0 {
		if err := d.Restic.VerifySnapshot(ctx, d.RepoPath, d.SnapshotID); err != nil {
			return nil, fmt.Errorf("restore: snapshot preflight: %w", err)
		}
	}
	if err := CreateNetworks(ctx, d.Docker, d.Inspect); err != nil {
		return nil, err
	}

	// The image and the volumes are settled before the running container is
	// touched, so a host that cannot provide either keeps it as it is.
	if err := restoreImage(ctx, d); err != nil {
		return nil, err
	}
	if len(d.Volumes) > 0 {
		if err := d.VolumeViews.CreateMissing(ctx, d.Volumes); err != nil {
			return nil, fmt.Errorf("restore: create volumes: %w", err)
		}
	}

	// The containers sharing this one's namespaces are bound to its ID, so
	// its current ID is what finds them once it is recreated.
	var oldID string
	if rejoiner, ok := d.Docker.(NamespaceRejoiner); ok {
		if oldID, err = rejoiner.ContainerID(ctx, d.ContainerRef); err != nil {
			return nil, fmt.Errorf("restore: inspect live container: %w", err)
		}
	}

	in := d.Inspect
	if d.WithoutRuntime {
		in.HostConfig.Runtime = ""
		in.HostConfig.DeviceRequests = nil
	}
	name := normalizeName(d.ContainerName)
	if d.Removals != nil {
		if err := d.Removals.Mark(name, in, oldID); err != nil {
			return nil, fmt.Errorf("restore: record the container about to be removed: %w", err)
		}
	}

	// The stop and the remove run on a context a cancel does not reach: the
	// daemon finishes a stop its client gave up on, and a remove on the dead
	// context would then leave the container down with nothing to bring it back.
	teardownCtx := context.WithoutCancel(ctx)
	wasRunning := false
	if h, err := d.Docker.Health(teardownCtx, d.ContainerRef); err == nil {
		wasRunning = h.Running
	}

	// An absent or already stopped container fails the stop harmlessly, and one
	// that still runs surfaces as a Remove failure below.
	_ = d.Docker.Stop(teardownCtx, d.ContainerRef, defaultStopTimeout)
	if err := ctx.Err(); err != nil {
		clearRemoval(d, name)
		return startAgain(teardownCtx, d, wasRunning, oldID), fmt.Errorf("restore: cancelled while stopping the container: %w", err)
	}
	if err := d.Docker.Remove(teardownCtx, d.ContainerRef); err != nil {
		// Docker.Remove returns nil when the container is already gone, so a real
		// error here means it still exists and could not be removed (e.g. Stop
		// timed out and it is still running). The restore ends before restic
		// overwrites the appdata, since that would corrupt a live container's data.
		clearRemoval(d, name)
		return startAgain(teardownCtx, d, wasRunning, oldID), fmt.Errorf("restore: remove existing container: %w", err)
	}

	if err := restoreData(ctx, d); err != nil {
		return nil, putBack(ctx, d, in, oldID, err)
	}
	// Start only if it was running when backed up AND the restore didn't ask to
	// leave it stopped.
	if err := d.Docker.CreateAndStart(ctx, in, in.Running && !d.LeaveStopped); err != nil {
		var missing *model.MissingRuntimeError
		if errors.As(err, &missing) {
			clearRemoval(d, name)
			return nil, &runtimeRefusal{missing}
		}
		err = fmt.Errorf("restore: recreate container: %w", err)
		if live, _ := d.Docker.InspectName(context.WithoutCancel(ctx), d.ContainerRef); live == "" {
			return nil, putBack(ctx, d, in, oldID, err)
		}
		clearRemoval(d, name)
		return rejoinShared(context.WithoutCancel(ctx), d, oldID), err
	}
	clearRemoval(d, name)
	return rejoinShared(ctx, d, oldID), nil
}

// startAgain brings back a container whose restore gave up before removing it,
// so nothing was restored and its data is as it was. The stop took the network
// from under the containers sharing it, so they move to the new one. It returns
// the containers that do not run again.
func startAgain(ctx context.Context, d RestoreDeps, wasRunning bool, oldID string) []string {
	if !wasRunning {
		return nil
	}
	if err := d.Docker.Start(ctx, d.ContainerRef); err != nil {
		log.Printf("restore: starting %q again failed: %v", d.ContainerName, err) //nolint:gosec // G706: names from Docker
		return []string{normalizeName(d.ContainerName)}
	}
	return rejoinShared(ctx, d, oldID)
}

// checkVolumesFrom refuses a recreate Docker would refuse, while the container
// is still untouched: --volumes-from needs the other container to exist.
func checkVolumesFrom(ctx context.Context, docker Docker, in model.Inspect) error {
	for _, ref := range in.HostConfig.VolumesFrom {
		name, _, _ := strings.Cut(ref, ":")
		live, err := docker.InspectName(ctx, name)
		if err != nil {
			return fmt.Errorf("restore: inspect %q: %w", name, err)
		}
		if live == "" {
			return fmt.Errorf("restore: the container takes its volumes from %q, which does not exist; restore that one first", name)
		}
	}
	return nil
}

// putBack creates the container again, stopped, after its restore stopped
// with the container removed, and moves the containers sharing its namespaces
// onto it. While it cannot be created, the record of the removal stays for
// the next boot.
func putBack(ctx context.Context, d RestoreDeps, in model.Inspect, oldID string, cause error) error {
	err := recreateStopped(ctx, d.Docker, in, cause)
	var half *halfRestored
	if !errors.As(err, &half) {
		return err
	}
	clearRemoval(d, normalizeName(d.ContainerName))
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recreateAfterFailureTimeout)
	defer cancel()
	rejoinShared(cctx, d, oldID)
	return err
}

// rejoinShared moves the containers that shared the namespaces of the
// removed container oldID onto the one created in its place, and names those
// it could not.
func rejoinShared(ctx context.Context, d RestoreDeps, oldID string) []string {
	rejoiner, ok := d.Docker.(NamespaceRejoiner)
	if !ok || oldID == "" {
		return nil
	}
	notBack, err := rejoiner.RejoinNamespace(ctx, oldID, normalizeName(d.ContainerName))
	if err != nil {
		log.Printf("restore: containers sharing a namespace with %q: %v", d.ContainerName, err)
	}
	return notBack
}

func clearRemoval(d RestoreDeps, name string) {
	if d.Removals == nil {
		return
	}
	if err := d.Removals.Clear(name); err != nil {
		log.Printf("restore: forget the removal of %q: %v", name, err)
	}
}

// restoreImage points the container's image reference back at the image it
// ran when it was backed up, which it loads from the backup when the host
// lacks it. Otherwise a restore after an update starts the restored data
// on the newer image, usually the one the user is rolling back from. Without
// that image the reference is used as it is and pulled only when it is missing
// too, so an offline host still restores.
func restoreImage(ctx context.Context, d RestoreDeps) error {
	ref := pullRef(d.Inspect)
	var loadErr error
	if backedUp := d.Inspect.Image; backedUp != "" && backedUp != ref && tagReference(ref) {
		id, err := d.Images.ImageID(ctx, backedUp)
		if err == nil && id == "" {
			if id, loadErr = loadImage(ctx, d.LoadImage, d.ContainerName, backedUp); ctx.Err() != nil {
				return fmt.Errorf("restore: cancelled while loading the image: %w", ctx.Err())
			}
		}
		if id != "" {
			if now, err := d.Images.ImageID(ctx, ref); err == nil && now == id {
				return nil
			}
			if err := d.Images.ImageTag(ctx, id, ref); err != nil {
				return fmt.Errorf("restore: point %s at the image of the backup: %w", ref, err)
			}
			return nil
		}
	}
	if id, err := d.Images.ImageID(ctx, ref); err == nil && id != "" {
		return nil
	}
	if err := d.Docker.Pull(ctx, ref); err != nil {
		return errors.Join(fmt.Errorf("restore: pull image: %w", err), loadErr)
	}
	return nil
}

// loadImage loads the image id of a backup with load. A failure is logged as
// well as returned, since the restore may still find another image to run on.
func loadImage(ctx context.Context, load func(context.Context, string) (string, error), name, id string) (string, error) {
	if load == nil {
		return "", nil
	}
	loaded, err := load(ctx, id)
	if err != nil {
		log.Printf("restore: the image of %q could not be loaded from its backup: %v", name, err) //nolint:gosec // G706: container names from Docker
		return "", fmt.Errorf("restore: load the image of the backup: %w", err)
	}
	return loaded, nil
}

// tagReference reports whether ref names an image by tag, the only kind of
// reference Docker can point at another image.
func tagReference(ref string) bool {
	return ref != "" && !strings.Contains(ref, "@") && !strings.HasPrefix(ref, "sha256:")
}

// restoreData writes the snapshot back and the captured template with it. A
// remapped restore (RestoreDirs set, from another instance or pool) puts the
// contents of each source subtree into its destination folder on this host;
// otherwise each backed-up path goes back to where it came from. The volumes
// outside Host Data come after them. A recreate-only restore has none of it.
func restoreData(ctx context.Context, d RestoreDeps) error {
	if len(d.RestoreDirs) > 0 {
		for _, rd := range d.RestoreDirs {
			if err := d.Restic.RestoreSubtreeTo(ctx, d.RepoPath, d.SnapshotID, rd.Subtree, rd.Target); err != nil {
				return fmt.Errorf("restore: restic restore: %w", err)
			}
		}
	} else if len(d.AppdataPaths) > 0 {
		if err := d.Restic.RestorePaths(ctx, d.RepoPath, d.SnapshotID, d.AppdataPaths); err != nil {
			return fmt.Errorf("restore: restic restore: %w", err)
		}
	}
	if len(d.Volumes) > 0 {
		if err := d.VolumeViews.Restore(ctx, d.RepoPath, d.SnapshotID, d.Volumes); err != nil {
			return fmt.Errorf("restore: volumes: %w", err)
		}
	}
	// Only a captured template is written: an empty placeholder would make
	// Unraid treat the app as broken or third-party (e.g. for backups taken
	// before the flash templates dir was mounted).
	if d.TemplateXML != "" {
		if err := d.Templates.Write(d.FlashTemplatesDir, d.ContainerName, d.TemplateXML); err != nil {
			return fmt.Errorf("restore: write template: %w", err)
		}
	}
	return nil
}

// recreateStopped puts back a container whose restore stopped after it was
// removed, so the app and the containers sharing its network do not simply
// vanish from Docker. It stays stopped: its data is only partly restored.
func recreateStopped(ctx context.Context, docker Docker, in model.Inspect, cause error) error {
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recreateAfterFailureTimeout)
	defer cancel()
	if err := docker.CreateAndStart(cctx, in, false); err != nil {
		return fmt.Errorf("%w; the container could not be created again: %w", cause, err)
	}
	return &halfRestored{cause}
}

// halfRestored is a restore that stopped partway and left the container
// created again but stopped. Its run reason begins with
// store.ReasonRestoreHalfDone.
type halfRestored struct{ err error }

func (e *halfRestored) Error() string { return store.ReasonRestoreHalfDone + ": " + e.err.Error() }

func (e *halfRestored) Unwrap() error { return e.err }

// runtimeRefusal is a restore that failed because the host lacks the runtime
// or GPU driver of the container. Its run reason begins with
// store.ReasonRestoreNoRuntime, which the restore panel answers with a retry
// without them.
type runtimeRefusal struct{ err *model.MissingRuntimeError }

func (e *runtimeRefusal) Error() string { return store.ReasonRestoreNoRuntime + ": " + e.err.Error() }

func (e *runtimeRefusal) Unwrap() error { return e.err }

// CheckRestoreConflicts runs the restore pre-flight: it refuses to proceed when
// the container's requested static IP or a published host port is already held
// by ANOTHER container (the container being restored is excluded — its own
// resources free up when it is removed). It returns ErrRestoreConflict wrapping
// a human-readable, actionable list. A container with no static IP and no
// published ports (DHCP / host networking / no ports) has nothing to conflict
// on and skips the Docker call entirely.
func CheckRestoreConflicts(ctx context.Context, docker Docker, name string, in model.Inspect) error {
	targetIP := in.Network.IPv4Address
	targetPorts := publishedHostPorts(in)
	if targetIP == "" && len(targetPorts) == 0 {
		return nil
	}

	allocs, err := docker.Allocations(ctx)
	if err != nil {
		return fmt.Errorf("restore: check ip/port conflicts: %w", err)
	}

	self := normalizeName(name)
	var conflicts []string
	for _, a := range allocs {
		if normalizeName(a.Name) == self {
			continue // the container being restored — its resources free on remove
		}
		if targetIP != "" && a.IPv4 == targetIP {
			conflicts = append(conflicts, fmt.Sprintf("IP %s is already used by container %q", targetIP, normalizeName(a.Name)))
		}
		for _, hp := range a.HostPorts {
			if targetPorts[hp] {
				conflicts = append(conflicts, fmt.Sprintf("host port %s is already used by container %q", hp, normalizeName(a.Name)))
			}
		}
	}
	if len(conflicts) > 0 {
		return fmt.Errorf("%w. Free these and retry: %s", ErrRestoreConflict, strings.Join(conflicts, "; "))
	}
	return nil
}

// NetworkGoneError refuses a restore whose primary user-defined network is
// gone from the host.
type NetworkGoneError struct{ Name string }

func (e *NetworkGoneError) Error() string {
	return fmt.Sprintf("restore: network %q does not exist on this host. "+
		"Set it up again first, in the Docker settings on Unraid or the network settings on TrueNAS. "+
		"If an app created it, such as a TrueNAS app, reinstall that app instead", e.Name)
}

// CheckRestoreNetwork refuses a restore of in whose primary user-defined
// network is gone from the host, before anything is stopped or removed,
// unless the backup recorded it as a bridge, which CreateNetworks makes
// again. Any other network is left to its owner: one made with guesses would
// clash with the tool that made it, and macvlan, ipvlan and overlay networks
// hang off the host's interfaces, which Unraid and TrueNAS manage in their
// own network settings.
func CheckRestoreNetwork(ctx context.Context, docker Docker, in model.Inspect) error {
	if err := checkNamespaceOwners(ctx, docker, in.HostConfig); err != nil {
		return err
	}
	name := userDefinedNetwork(in.HostConfig.NetworkMode)
	if name == "" {
		return nil
	}
	have, err := docker.Networks(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrListNetworks, err)
	}
	if NetworkGone(in, have, name) {
		return &NetworkGoneError{Name: name}
	}
	return nil
}

// NetworkGone reports whether a restore of in onto a host whose networks are
// have finds the network name missing: the host lacks it and the restore
// does not create it.
func NetworkGone(in model.Inspect, have []string, name string) bool {
	if slices.Contains(have, name) {
		return false
	}
	return !slices.ContainsFunc(NetworksToCreate(in, have), func(s model.NetworkSpec) bool { return s.Name == name })
}

// NetworksToCreate returns the networks of in that a restore creates: those
// the backup recorded as a bridge that are not among have, the host's
// networks.
func NetworksToCreate(in model.Inspect, have []string) []model.NetworkSpec {
	var out []model.NetworkSpec
	for _, spec := range in.NetworkSpecs {
		if spec.Driver == "bridge" && !slices.Contains(have, spec.Name) {
			out = append(out, spec)
		}
	}
	return out
}

// CreateNetworks creates the networks NetworksToCreate names for in. One that
// Docker refuses, over an overlapping subnet for example, stops the restore,
// since the container would come back without it.
func CreateNetworks(ctx context.Context, docker Docker, in model.Inspect) error {
	if len(in.NetworkSpecs) == 0 {
		return nil
	}
	have, err := docker.Networks(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrListNetworks, err)
	}
	for _, spec := range NetworksToCreate(in, have) {
		if err := docker.CreateNetwork(ctx, spec); err != nil {
			return fmt.Errorf("restore: the network %q is gone and could not be created again: %w", spec.Name, err)
		}
	}
	return nil
}

// NamespaceGoneError refuses a restore of a container that shares the network,
// PID or IPC namespace of a container that is not on the host. Docker would
// create it, but it could never start.
type NamespaceGoneError struct{ Container string }

func (e *NamespaceGoneError) Error() string {
	return fmt.Sprintf("restore: this container shares a namespace with the container %s, which is not on this host. "+
		"Restore or create that container first", e.Container)
}

// checkNamespaceOwners refuses a container whose shared namespaces name a
// container that does not exist.
func checkNamespaceOwners(ctx context.Context, docker Docker, hc model.HostConfig) error {
	for _, mode := range []string{hc.NetworkMode, hc.PidMode, hc.IpcMode} {
		owner, ok := strings.CutPrefix(mode, "container:")
		if !ok {
			continue
		}
		live, err := docker.InspectName(ctx, owner)
		if err != nil {
			return fmt.Errorf("restore: look for the container %s it shares a namespace with: %w", owner, err)
		}
		if live == "" {
			return &NamespaceGoneError{Container: owner}
		}
	}
	return nil
}

// userDefinedNetwork returns the network a container's network mode names, or
// "" for Docker's built-in modes and a shared namespace.
func userDefinedNetwork(mode string) string {
	switch {
	case mode == "", mode == "default", mode == "bridge", mode == "host", mode == "none",
		strings.HasPrefix(mode, "container:"):
		return ""
	}
	return mode
}

// publishedHostPorts returns the set of host ports the inspect publishes, keyed
// as "<hostPort>/<proto>" (e.g. "8080/tcp"). Bindings without a host port
// (container-internal only) are ignored — they never collide on the host.
func publishedHostPorts(in model.Inspect) map[string]bool {
	out := map[string]bool{}
	for portProto, binds := range in.HostConfig.PortBindings {
		proto := "tcp"
		if i := strings.LastIndex(portProto, "/"); i >= 0 && i+1 < len(portProto) {
			proto = portProto[i+1:]
		}
		for _, b := range binds {
			if b.HostPort != "" {
				out[b.HostPort+"/"+proto] = true
			}
		}
	}
	return out
}

// runErrPathRe and runErrCredentialRe are this package's own copy of the
// path/credential scrub applied by internal/restic/restic.go and
// internal/api/handlers.go; restic.go's doc comments give the reasoning
// behind their shape. Duplicated rather than imported: this package is
// dependency-injected and imports only the Docker/Restic/Templates/Runs
// interfaces defined here, never the concrete restic/dockercli adapters (see
// the package doc comment above), and a two-line regex is not worth breaking
// that for. runErrPathRe is replaced with "${1}[path]".
var (
	runErrPathRe       = regexp.MustCompile(`(^|[\s"'(\[=:,~])(?:/[^\s:"']*[^\s:"').,;\]])+`)
	runErrCredentialRe = regexp.MustCompile(`[\w.+%-]*:[^\s@"']+@`)
)

// scrubRunErr strips absolute-path-like tokens and then URL-embedded
// "user:pass@" credentials from s, in that order (path first — see
// restic.go's scrubSecrets doc comment for why credentials-first would
// destroy the hostname instead).

// repoLocationRe matches a restic REMOTE repository location where it appears
// INSIDE a sentence.
//
// It exists because the path scrubber was destroying the one thing a failure
// message about a repository has to carry: which repository. On
// "Fatal: create repository at s3:http://192.168.1.50:8333/bucket failed" the
// path regex eats "//192.168.1.50" and then "/bucket" and leaves
// "s3:http:[path]:8333[path]" - reported as issue #206 by an operator whose S3
// host was rebooting, who accepted the failure and objected to not being able to
// tell WHICH repository it was about. With named repositories (#204) an install
// has several, so that stopped being cosmetic.
//
// A remote location is not a filesystem path: its host, port and bucket are the
// operator's own storage layout, which errRepoPathGuidance already argues is
// never a credential and never a secret. The credential in one is the userinfo,
// scrubbed structurally by runErrRepoUserinfoRe rather than as path noise.
//
// See internal/restic/restic.go for the full reasoning; this package keeps its
// own copy for the same reason it keeps its own copy of the path and credential
// regexes.
var runErrRepoLocationRe = regexp.MustCompile(`\b(?:rclone|sftp|rest|s3|b2|azure|gs|swift):[^\s"']+`)

// runErrRepoUserinfoRe matches the "user:password@" of a remote repository location,
// anchored to the location's own structure rather than to generic word shapes.
//
// The generic credential regex cannot do this job, and the difference is a real
// leak rather than a nicety. Its password body excludes "/", because outside a
// repo location it has nothing to anchor on and a greedy body would swallow half
// a sentence. That was survivable only because the path regex ran FIRST and
// chewed the rest of such a password into path noise, leaving its front half
// exposed. Stop path-scrubbing inside the location and that same password would
// survive WHOLE - so the exemption brings its own scrubber, and this one can be
// greedy safely: it is bounded by the scheme on the left and the "@" on the
// right, and its body excludes whitespace and quotes, so it can never cross out
// of the location it started in.
var runErrRepoUserinfoRe = regexp.MustCompile(`\b(rclone|sftp|rest|s3|b2|azure|gs|swift):((?:[A-Za-z0-9+.-]+:)?//)?[^@\s"']*@`)

// runErrHTTPURLRe matches an http(s) URL inside a sentence, such as the one
// Go's HTTP client quotes in `Put "http://nas:8333/bucket/data/ab": EOF`,
// which the path scrubber would leave without its host.
var runErrHTTPURLRe = regexp.MustCompile(`\bhttps?://[^\s"']*[^\s"').,;:]`)

// runErrKeptRe finds the parts of a message that keep their host and port.
var runErrKeptRe = regexp.MustCompile(runErrRepoLocationRe.String() + `|` + runErrHTTPURLRe.String())

var (
	runErrURLQueryRe    = regexp.MustCompile(`[?#].*$`)
	runErrURLUserinfoRe = regexp.MustCompile(`^(https?://)[^@/]*@`)
)

func scrubRunErr(s string) string {
	var b strings.Builder
	last := 0
	for _, m := range runErrKeptRe.FindAllStringIndex(s, -1) {
		b.WriteString(scrubRunErrOutsideARepoLocation(s[last:m[0]]))
		b.WriteString(scrubRunErrKept(s[m[0]:m[1]]))
		last = m[1]
	}
	b.WriteString(scrubRunErrOutsideARepoLocation(s[last:]))
	return b.String()
}

// scrubRunErrKept redacts the secrets inside a location that is otherwise
// shown as written: the userinfo, the query string of an http(s) URL and the
// parameters of an rclone connection string.
func scrubRunErrKept(loc string) string {
	if strings.HasPrefix(loc, "http://") || strings.HasPrefix(loc, "https://") {
		loc = runErrURLUserinfoRe.ReplaceAllString(loc, "${1}[redacted]@")
		return runErrURLQueryRe.ReplaceAllString(loc, "?[redacted]")
	}
	return redact.RcloneParams(runErrRepoUserinfoRe.ReplaceAllString(loc, "${1}:${2}[redacted]@"))
}

// scrubRunErrOutsideARepoLocation is the original scrubbing, applied to the
// parts of a message that are NOT a remote repository location.
func scrubRunErrOutsideARepoLocation(s string) string {
	s = runErrPathRe.ReplaceAllString(s, "${1}[path]")
	return runErrCredentialRe.ReplaceAllString(s, "[redacted]@")
}

// bypassMessage reports whether err carries one of the sentinels whose message
// is already safe to show and has to reach the run row unscrubbed.
//
// CheckRestoreConflicts' message ("host port 8080/tcp is already used by
// container ...") holds IP addresses, host ports and container names, never a
// host filesystem path. A ZFSRefusal is built from validated dataset names and
// reason codes, with the host's own paths already taken out, and the run
// history has to say which dataset failed.
//
// This mirrors internal/api/handlers.go's scrubBypassMessage, which the api
// package's own copy of truncateRunErr consults for the identical reason.
// internal/api already imports this package, so the reverse import would cycle,
// and the package doc above rules that dependency out anyway; the duplication is
// the same trade as runErrPathRe/runErrCredentialRe above.
func bypassMessage(err error) (string, bool) {
	if errors.Is(err, ErrRestoreConflict) || errors.Is(err, ErrZFSRefusal) {
		return err.Error(), true
	}
	// A backup whose repository left its folder names that folder, the one
	// place to look for what it wrote.
	var reason interface{ RunReason() string }
	if errors.As(err, &reason) {
		return err.Error(), true
	}
	return "", false
}

// truncateErr scrubs and bounds an error message so it fits the DB's
// runs.error column.
//
// This scrubs every error except the ones bypassMessage lets through. Every
// other error is scrubbed unconditionally, not just for the restic/dockercli
// adapters whose errors already come pre-scrubbed through their own
// interfaces (scrubbing an already-clean string is a no-op, so that costs
// nothing). It's the same belt-and-suspenders reasoning as the api package's
// twin, truncateRunErr: this function is the one place that writes
// runs.error, so scrubbing HERE protects every current caller and
// every future one, instead of relying on every backupErr/restoreErr this
// package ever builds having been routed through a scrubbing adapter first.
func truncateErr(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if bypass, ok := bypassMessage(err); ok {
		msg = bypass
	} else {
		msg = scrubRunErr(msg)
	}
	if len(msg) > maxRunReason {
		return msg[:maxRunReason]
	}
	return msg
}

// skippedPathsNote renders the success-run note for a restore whose stored
// selection only partially mapped onto the chosen snapshot (RESTORE-01): the
// restore still completes — a per-path skip never aborts — but a bare
// "success" would read as "everything came back" to someone auditing a DR
// drill, so the Runs.Finish note (RESEARCH A5) records what was left out.
// Each path is scrubbed to [path] FIRST, using this package's deliberately
// duplicated scrub regexes (T-01-11: nothing raw reaches the run row the SPA
// renders), and the whole note is then length-capped through truncateErr to
// the runs.error column's bound — scrubbing twice is deliberate: per-path
// keeps the count exact, the final pass is the same belt-and-suspenders rule
// truncateErr applies to every other writer of that column. Empty input
// returns "", which keeps Finish's errMsg — and therefore every
// cleanly-mapping run row — byte-identical to the pre-feature shape
// (pinned by TestRestoreDepsSkippedPathsEmptyIsByteIdentical).
// restoreNote is what a successful container restore records: that it left
// out the GPU or runtime or links Docker would refuse, and which stored paths
// it skipped.
func restoreNote(d RestoreDeps, unlinked, notBack []string) string {
	var notes []string
	if d.WithoutRuntime && d.Inspect.HostConfig.UsesExtraRuntime() {
		notes = append(notes, store.NoteRestoredWithoutRuntime)
	}
	if len(unlinked) > 0 {
		notes = append(notes, store.NoteRestoredWithoutLinks+": "+strings.Join(unlinked, ", "))
	}
	if len(notBack) > 0 {
		notes = append(notes, store.NoteContainersNotBack+": "+strings.Join(notBack, ", "))
	}
	if skipped := skippedPathsNote(d.SkippedPaths); skipped != "" {
		notes = append(notes, skipped)
	}
	notes = append(notes, d.Notes...)
	return strings.Join(notes, "; ")
}

// usableLinks splits legacy links into the ones Docker accepts and the names
// of the containers it would refuse: a missing one on create, and a stopped
// one when the restored container starts. An inspect that fails keeps the
// link and leaves the verdict to Docker.
func usableLinks(ctx context.Context, docker Docker, links []string, start bool) (keep, refused []string) {
	for _, l := range links {
		name, _, _ := strings.Cut(strings.TrimPrefix(l, "/"), ":")
		if live, err := docker.InspectName(ctx, name); err == nil && live == "" {
			refused = append(refused, name)
			continue
		}
		if start {
			if h, err := docker.Health(ctx, name); err == nil && !h.Running {
				refused = append(refused, name)
				continue
			}
		}
		keep = append(keep, l)
	}
	return keep, refused
}

func skippedPathsNote(skipped []string) string {
	if len(skipped) == 0 {
		return ""
	}
	parts := make([]string, 0, len(skipped))
	for _, p := range skipped {
		parts = append(parts, scrubRunErr(p))
	}
	return truncateErr(fmt.Errorf(
		"completed; %d stored path(s) absent from the chosen snapshot were not restored: %s",
		len(skipped), strings.Join(parts, ", ")))
}
