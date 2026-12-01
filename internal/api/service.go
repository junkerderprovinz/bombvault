// Package api wires the real adapters (dockercli, restic, store, template,
// paths) into the dependency-injected backup orchestrator and exposes the
// JSON HTTP API plus the embedded SPA server.
//
// The DI seam is preserved: internal/backup imports only its own interfaces.
// All concrete-adapter wiring lives here in the service layer.
package api

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"maps"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	kitnotify "github.com/junkerderprovinz/parleyport/kit/notify"

	"github.com/junkerderprovinz/bombvault/internal/ageseal"
	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/group"
	"github.com/junkerderprovinz/bombvault/internal/hostload"
	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/nodelink"
	"github.com/junkerderprovinz/bombvault/internal/notify"
	"github.com/junkerderprovinz/bombvault/internal/paths"
	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/progress"
	"github.com/junkerderprovinz/bombvault/internal/remotes"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/restickey"
	"github.com/junkerderprovinz/bombvault/internal/schedule"
	"github.com/junkerderprovinz/bombvault/internal/secret"
	"github.com/junkerderprovinz/bombvault/internal/selfrestore"
	"github.com/junkerderprovinz/bombvault/internal/store"
	"github.com/junkerderprovinz/bombvault/internal/template"
	"github.com/junkerderprovinz/bombvault/internal/virshcli"
	"github.com/junkerderprovinz/bombvault/internal/zfs"
	"github.com/junkerderprovinz/parleyport/kit/relay"
)

// containerDefinition is the recreate recipe persisted at backup time so that
// restore works even after the container has been deleted from the host — and,
// when written (encrypted) to the backup storage, after BombVault's own /config
// is lost (full disaster recovery via Discover). It is self-contained: Inspect +
// the Unraid template + the appdata paths that were backed up.
type containerDefinition struct {
	Inspect      model.Inspect `json:"inspect"`
	TemplateXML  string        `json:"template_xml"`
	AppdataPaths []string      `json:"appdata_paths"`
	// PathMounts names, for the AppdataPaths that sat on a mount of their own
	// below Host Data when they were backed up, that mount's point.
	PathMounts map[string]string `json:"path_mounts,omitempty"`
	// MountedPaths is what a definition from before PathMounts recorded: the
	// paths on a mount of their own, not which one.
	MountedPaths []string `json:"mounted_paths,omitempty"`
	// Aliases are the links the mirror on the backup storage records, the
	// only ones Discover rebuilds. The alias rows are what everything else
	// reads.
	Aliases []definitionAlias `json:"aliases,omitempty"`
	// Volumes are the container's named volumes as a restore creates them
	// again.
	Volumes []model.Volume `json:"volumes,omitempty"`
}

// templateNameRe matches the template's <Name> element, the container's
// display name. A <Config Name="..."> attribute is a setting's label and does
// not match.
var templateNameRe = regexp.MustCompile(`<Name>[^<]*</Name>`)

// rewriteTemplateXMLName sets the template's <Name> element to newName. A
// template without one, including an empty template, is returned unchanged.
func rewriteTemplateXMLName(xml, newName string) string {
	if xml == "" {
		return xml
	}
	return templateNameRe.ReplaceAllString(xml, "<Name>"+newName+"</Name>")
}

// ResticEngine is the subset of *restic.Restic the service depends on. Defining
// it here (with the real restic.Mode/Summary/Snapshot types) lets the service be
// unit-tested with a fake engine without a real restic binary, while *restic.Restic
// satisfies it directly in production.
type ResticEngine interface {
	Init(ctx context.Context, repo string, mode restic.Mode) error
	// RepoOpens reports whether the repo can be opened (and decrypted) with mode —
	// a cheap existence + encryption-mode probe (`restic cat config`). Used by
	// EnsureRepo to reconcile the configured mode against the repo's actual mode.
	RepoOpens(ctx context.Context, repo string, mode restic.Mode) bool
	// RepoOpensErr is RepoOpens but returns the probe's actual failure instead of
	// discarding it, for TestOffsite, which needs to explain why a repo didn't open.
	RepoOpensErr(ctx context.Context, repo string, mode restic.Mode) error
	Backup(ctx context.Context, repo string, paths, tags []string, mode restic.Mode, excludes ...string) (restic.Summary, error)
	// BackupDir backs up the contents of dir as the snapshot's own tree root,
	// with restic running inside dir. A ZFS member is read this way, so its
	// tree root stays the dataset root although the directory it is read from
	// names a different snapshot every run.
	BackupDir(ctx context.Context, repo, dir string, tags []string, mode restic.Mode, excludes ...string) (restic.Summary, error)
	ImportDir(ctx context.Context, repo, dir string, tags []string, at time.Time, mode restic.Mode) (restic.Summary, error)
	// BackupStdin backs up all of rd as one file recorded under path, such as
	// the raw image of a zvol read over SSH.
	BackupStdin(ctx context.Context, repo string, rd io.Reader, path string, tags []string, mode restic.Mode) (restic.Summary, error)
	// BackupFromCommand backs up the stdout of command as the single file
	// stdinPath. It also returns what command wrote to stderr, which is where a
	// database dump reports its own verdict and the pid it runs under inside
	// the container.
	BackupFromCommand(ctx context.Context, repo, stdinPath string, tags, command []string, mode restic.Mode) (restic.Summary, []string, error)
	RestorePath(ctx context.Context, repo, snapshotID, path string, mode restic.Mode) error
	// RestoreAll restores a whole snapshot into target, without what the
	// exclude patterns match. A ZFS member's tree root is the dataset root, so
	// its files land directly in target.
	RestoreAll(ctx context.Context, repo, snapshotID, target string, mode restic.Mode, excludes ...string) error
	// RestoreVerify restores the given files of a snapshot into target and
	// reads each one back against its content hashes. The restore probe uses it.
	RestoreVerify(ctx context.Context, repo, snapshotID string, files []string, target string, mode restic.Mode) error
	// DumpRaw writes the file at path in snapshotID to w, the counterpart of
	// BackupStdin.
	DumpRaw(ctx context.Context, repo, snapshotID, path string, w io.Writer, mode restic.Mode) error
	// DumpZip streams a snapshot subtree (rooted at subfolder) as a zip into w
	// (flash restore — a non-destructive zip download; the live /boot is never
	// touched and no filesystem metadata is restored).
	DumpZip(ctx context.Context, repo, snapshotID, subfolder string, w io.Writer, mode restic.Mode) error
	// DumpTar streams the same subtree as a tar, which keeps owners, modes and
	// links. The export of a stored backup writes it into an archive file.
	DumpTar(ctx context.Context, repo, snapshotID, subfolder string, w io.Writer, mode restic.Mode) error
	Snapshots(ctx context.Context, repo string, mode restic.Mode) ([]restic.Snapshot, error)
	// SnapshotsOfEveryHost lists a shared repository across the snapshots of
	// every server in it, for its owner's upkeep.
	SnapshotsOfEveryHost(ctx context.Context, repo string, mode restic.Mode) ([]restic.Snapshot, error)
	// SnapshotsMeta lists the same snapshots with the counters restic stores on
	// them. It is separate from Snapshots so the listings the SPA receives keep
	// the keys they have.
	SnapshotsMeta(ctx context.Context, repo string, mode restic.Mode) ([]restic.SnapshotMeta, error)
	// SnapshotParent returns the snapshot restic based snapshotID on, empty when
	// it found none.
	SnapshotParent(ctx context.Context, repo, snapshotID string, mode restic.Mode) (string, error)
	Forget(ctx context.Context, repo string, snapshotIDs []string, prune bool, mode restic.Mode) error
	// ForgetPolicy applies a keep-policy (retention). Inert when the policy has
	// no dimension set. tags scopes the policy to one item's snapshots as a
	// single group, so a change of the item's paths or a rename does not leave
	// its older snapshots in a group that never ages out; empty tags fall back
	// to the repo-wide paths-grouped pass. prune reclaims freed space in the
	// same run; batch callers pass false and Prune once at the end.
	ForgetPolicy(ctx context.Context, repo string, p restic.RetentionPolicy, mode restic.Mode, tags []string, prune bool) error
	// ForgetPreview reports what ForgetPolicy WOULD remove for the same policy
	// and tag, without changing the repository and without taking a lock, so it
	// can answer while a backup is running. Inert when the policy has no
	// dimension set, for the same reason ForgetPolicy is.
	ForgetPreview(ctx context.Context, repo string, p restic.RetentionPolicy, mode restic.Mode, tags ...string) ([]restic.ForgetGroup, error)
	// Ls lists the files in a snapshot (for file-level restore).
	Ls(ctx context.Context, repo, snapshotID string, mode restic.Mode) ([]restic.FileEntry, error)
	// LsStream lists a snapshot's nodes like Ls but hands each entry to onEntry
	// as it is read, retaining none of them. The exclusion assistant's
	// snapshot-sized scan aggregates a whole appdata tree this way; Ls would
	// buffer the entire listing (measured 1.36 GiB on a 672k-node snapshot) —
	// see restic.LsStream's own doc comment.
	LsStream(ctx context.Context, repo, snapshotID string, mode restic.Mode, onEntry func(restic.FileEntry)) error
	// LsStreamNoLock is LsStream without a repository lock, and DiffStream
	// hands over the paths two snapshots differ in and returns the totals.
	// Neither takes a lock, so both run beside backups.
	LsStreamNoLock(ctx context.Context, repo, snapshotID string, mode restic.Mode, onEntry func(restic.FileEntry)) error
	DiffStream(ctx context.Context, repo, snap1, snap2 string, mode restic.Mode, onChange func(restic.DiffChange)) (restic.DiffResult, error)
	// Find searches the given snapshots for names matching a
	// restic.FileNamePattern and hands over each snapshot's matches.
	Find(ctx context.Context, repo string, snapshotIDs []string, pattern string, mode restic.Mode, onSnapshot func(snapshotID string, files []restic.FoundFile)) error
	// LsPath lists one directory's own node plus its direct children, scoped to
	// dirPath (a subtree root) — used to read back a restored directory's
	// original owner/mode after a remapped restore, since restic's restorer
	// never re-applies that metadata to the subtree root it creates.
	LsPath(ctx context.Context, repo, snapshotID, dirPath string, mode restic.Mode) ([]restic.FileEntry, error)
	// HoldsFile reports whether a snapshot holds p as a file rather than a
	// folder, which RestoreSubtreeTo makes target itself.
	HoldsFile(ctx context.Context, repo, snapshotID, p string, mode restic.Mode) (bool, error)
	// RestoreInclude restores a single path from a snapshot to target (file-level
	// restore; target "/" = in-place to its original location).
	RestoreInclude(ctx context.Context, repo, snapshotID, includePath, target string, mode restic.Mode) error
	// RestoreSubtreeTo restores the subtree at subtreePath from a snapshot INTO
	// target — target receives that subtree's contents directly, with NO
	// absolute-path nesting (issue #62). Used by the files to-folder restore;
	// subtreePath is the snapshot's own backed-up path.
	RestoreSubtreeTo(ctx context.Context, repo, snapshotID, subtreePath, target string, mode restic.Mode) error
	// RestoreSubtreeInclude restores ONLY includePath (relative to subtreePath)
	// from a snapshot's subtree INTO target — same subtree-rooting as
	// RestoreSubtreeTo (no /host/user/… nesting, issue #62) but with an --include
	// filter, so only the selected path is written under target. Powers the
	// files-domain selective ("restore these files into a folder") restore.
	RestoreSubtreeInclude(ctx context.Context, repo, snapshotID, subtreePath, includePath, target string, mode restic.Mode) error
	// Check verifies repository structure + metadata integrity (restic check).
	Check(ctx context.Context, repo string, mode restic.Mode) error
	// CheckData runs a restore-readiness drill: `restic check
	// --read-data-subset=<pct>%`, which reads back and re-verifies a random subset
	// of the real pack data (not just metadata), proving the backup is restorable.
	CheckData(ctx context.Context, repo string, subsetPercent int, mode restic.Mode) error
	// Unlock removes locks from the repo (restic unlock). removeAll clears ALL
	// locks, not just stale ones.
	Unlock(ctx context.Context, repo string, removeAll bool, mode restic.Mode) error
	// Prune reclaims space freed by forgotten snapshots (restic prune).
	Prune(ctx context.Context, repo string, mode restic.Mode) error
	// CacheCleanup removes old per-repo cache directories (`restic cache
	// --cleanup`). Opens no repository — it operates on the local cache base dir
	// (RESTIC_CACHE_DIR). Part of the persistent-cache size trim.
	CacheCleanup(ctx context.Context) error
	// Copy replicates snapshots from srcRepo into destRepo (restic copy) for
	// off-site backup. Empty ids copy everything not already in dest. lim caps the
	// transfer bandwidth (zero = unlimited) so replication doesn't saturate the WAN.
	Copy(ctx context.Context, destRepo, srcRepo string, snapshotIDs []string, lim restic.Limits, mode restic.Mode) error
	// Stats returns repository statistics for the chosen --mode ("raw-data" for
	// the physical/deduplicated size + blob count; "restore-size" for the logical
	// size + file count). Used to sample the repo-size trend.
	Stats(ctx context.Context, repo, mode string, m restic.Mode) (restic.StatsResult, error)
	// StatsOfEveryHost measures a shared repository as a whole, where Stats
	// counts the snapshots of the mode's host alone.
	StatsOfEveryHost(ctx context.Context, repo, mode string, m restic.Mode) (restic.StatsResult, error)
	// StatsRestoreSize returns the logical restore size and file count of one
	// snapshot (`restic stats --mode restore-size`). Restores use it to check free
	// space before they write.
	StatsRestoreSize(ctx context.Context, repo, snapshotID string, m restic.Mode) (files int, bytes int64, err error)
	// RestorePreview runs one restore step as a dry run and reports each
	// file it would write, replace, leave or find beyond the snapshot.
	RestorePreview(ctx context.Context, repo string, step restic.PreviewStep, m restic.Mode, onItem func(restic.PreviewItem)) error
	// Tag adds and removes tags on snapshots in one restic call. The caller
	// has refused any tag restic would split at a comma.
	Tag(ctx context.Context, repo string, snapIDs, add, remove []string, m restic.Mode) error
}

// compile-time check: the real adapter satisfies the seam.
var _ ResticEngine = (*restic.Restic)(nil)

// HostSSH is the subset of sshconn the service uses: NVRAM/TPM transfer for VM
// backup/restore plus the public key and reachability test for the UI. A nil
// HostSSH means VM-over-SSH features degrade gracefully (NVRAM/TPM capture is
// skipped; the UEFI restore falls back to EnsureNVRAMTemplate).
type HostSSH interface {
	ReadFile(ctx context.Context, path string) ([]byte, error)
	WriteFile(ctx context.Context, path string, data []byte) error
	PublicKey() (string, error)
	Test(ctx context.Context) error
	// Run executes a command on the host over SSH (args are shell-quoted). Used to
	// trigger Unraid's native notification script.
	Run(ctx context.Context, args ...string) (string, error)
	// EnsureKnownHost pins the host key (raw ssh accept-new) before libvirt's
	// qemu+ssh transport verifies it, so virsh doesn't fail on an empty
	// known_hosts. Also confirms key auth.
	EnsureKnownHost(ctx context.Context) error
	// StreamCommand starts a command on the host over SSH and streams its
	// stdout, such as the raw read of a zvol.
	StreamCommand(ctx context.Context, args ...string) (io.ReadCloser, func() error, error)
	// RunWithStdin runs a command on the host over SSH with its stdin fed from
	// rd, such as the write of a zvol's image back onto it.
	RunWithStdin(ctx context.Context, rd io.Reader, args ...string) error
}

// Service bridges the real adapters to the backup orchestrator's interfaces.
type Service struct {
	cfg      config.Config
	store    *store.Repo
	docker   dockercli.Docker
	virsh    virshcli.Virsh
	engine   ResticEngine
	ssh      HostSSH         // optional; nil = no SSH (VM NVRAM transfer skipped)
	progress *progress.Store // optional; nil = progress reporting disabled
	// zfs owns the pools the ZFS domain snapshots. Optional; nil refuses every
	// entry point of that domain with ssh-missing rather than skipping silently.
	zfs zfs.Host
	// zfsHostLast is the last host listing that worked, guarded by zfsHostMu.
	zfsHostMu   sync.Mutex
	zfsHostLast *zfsHostListing
	// hostSnap reaches the snapshots the server itself keeps.
	hostSnap hostSnaps
	// hubLooks remembers which TollRolls of the fortress send messages.
	hubLooks hubLooks
	replica  zfsReplicaRuntime
	// snapNames names the snapshots runs take, so no two runs pick the same
	// one and no sweep removes one that is still being read.
	snapNames snapNames
	// snapViewOK is set once a snapshot view has been entered on this host.
	snapViewOK atomic.Bool
	// volumeViewOK is set once a volume view has been entered on this host,
	// and volumeViewRefusal holds why none can be, once that is certain.
	volumeViewOK      atomic.Bool
	volumeViewRefusal atomic.Pointer[error]
	// rclone runs against the instance's own config file; rcloneConfMu keeps
	// two edits of that file from dropping each other's remote.
	rcloneOnce   sync.Once
	rclone       *remotes.Rclone
	rcloneConfMu sync.Mutex
	// restingSignIns holds the rclone remotes whose sign-in was refused.
	restingSignIns restingRemotes
	// drafts holds what rclone learned about a destination being set up.
	drafts draftMemory
	// receiverMu keeps two partners asking for a login at once from
	// rewriting the receiver's htpasswd file over each other.
	receiverMu sync.Mutex
	// sharedCopies keeps copies to shared repositories out of their owners'
	// prunes, and sharedUpkeep lets one upkeep of them run at a time.
	sharedCopies sharedCopies
	sharedUpkeep upkeepTurn
	// roleSendMu lets one call about this instance's own role requests go
	// out at a time, so a withdrawal cannot overtake the ask it takes back.
	roleSendMu sync.Mutex

	// house holds this install's place in a fortress while it is in one.
	house fortressPlace
	// directUse keeps the learned direct address from trading places with
	// another host that reaches this instance too.
	directUse directUse
	// sharedMu keeps a join, its completion and a member's removal in a shared
	// repository from running into each other.
	sharedMu sync.Mutex
	// sharedRefreshedAt is when this instance last asked the owners about its
	// unfinished joins, in Unix nanoseconds.
	sharedRefreshedAt atomic.Int64
	// sharedHolderToldAt is when this instance last told the others of a
	// shared repository it holds now.
	sharedHolderToldAt atomic.Int64
	// holderChecks holds, per shared repository and server that said it holds
	// the repository now, the key that server has to remove first.
	holderChecks sync.Map
	// sharedMoves holds, per shared repository, the new address a holder
	// named that this server did not follow, as a sharedMoveView.
	sharedMoves sync.Map
	// sharedProofsClearedAt is when this instance last removed keys of checks
	// that were left in the shared repositories it holds.
	sharedProofsClearedAt atomic.Int64
	// roleRefreshedAt is when this instance last asked its members where its
	// own role requests stand, in Unix nanoseconds.
	roleRefreshedAt atomic.Int64
	// zfsReceiveBusy holds the ids of the receive slots a stream is landing
	// through, so a second stream into the same slot waits its turn.
	zfsReceiveBusy sync.Map
	// hostShell runs the "Backup Everything" global pre/post hook commands in
	// BombVault's OWN container (see hostshell.go). Defaulted to the real
	// execHostShell adapter in NewService, so it is never nil in production;
	// SetHostShell overrides it for tests.
	hostShell HostShell
	// dbDumpHelper is the path of this binary, which restic runs as the
	// dbdump-stream subcommand to get a dump on its stdin. Resolved in
	// NewService; tests set it directly.
	dbDumpHelper string
	// dbDumpChown gives a saved dump or a folder BombVault created its owner
	// through the open file: nil uses (*os.File).Chown, tests inject a fake
	// because a developer machine refuses to hand a file to another user.
	// Accessed via dbDumpChownFn.
	dbDumpChown func(f *os.File, uid, gid int) error
	// platform is the detected/injected Platform adapter (Unraid/generic/…)
	// for the appdata-fallback convention, cross-instance restore-destination
	// defaults, and the Unraid update-status reconcile step. Optional; nil
	// defaults to platform.Unraid{} via platformFn() — this is what every
	// Service built as a bare &Service{...} literal (the vast majority of
	// this package's existing tests) gets, reproducing bombvault's original
	// Unraid-only behavior exactly rather than panicking on a nil interface.
	platform platform.Platform
	// platformMismatchOnce keeps the platform mismatch to one log line per
	// process, so a day of failed backups does not repeat it per message.
	platformMismatchOnce sync.Once
	// resticCacheDir is the on-disk location of restic's persistent cache — the
	// same path main.go exports to the engine as RESTIC_CACHE_DIR (set via
	// SetResticCacheDir). Empty means the cache lives at restic's default
	// (unmanaged) location, so the size-based trim is skipped. See TrimResticCache.
	resticCacheDir string
	// diskFree is the storage forecast's free-space probe seam: nil (the normal
	// case) uses the platform statfs implementation (diskFreeBytes); tests
	// inject a fake. Accessed via diskFreeFn.
	diskFree func(path string) (uint64, error)
	// diskStat and rcloneAbout are the capacity rule's probes, seams for the
	// same reason diskFree is one: nil uses the platform statfs and the rclone
	// binary. Accessed via diskStatFn and rcloneAboutFn.
	diskStat    func(path string) (diskStatResult, error)
	rcloneAbout func(ctx context.Context, remote string) (aboutResult, error)
	sftpAbout   func(ctx context.Context, repo string) (aboutResult, error)
	// probedVolumes holds what a capacity probe asked for by hand answered, by
	// volume key and guarded by probedMu. The samples table is not the place
	// for it: every volume in there is judged by the capacity rule.
	probedMu      sync.Mutex
	probedVolumes map[string]probedVolume
	// snapLists keeps the newest snapshot listing of each local repository
	// for the list pages, see cachedSnapshots.
	snapLists snapshotListCache
	// dirNonEmptyProbe is the container-restore overwrite guard's "does this
	// destination already hold data" seam: nil uses the real filesystem
	// (dirNonEmpty); tests inject a fake. Accessed via dirNonEmptyFn.
	dirNonEmptyProbe func(path string) bool
	// anomalies evaluates the backup history after every run. Nil on a Service
	// built as a bare literal, which most of this package's tests are; every
	// method of it survives that.
	anomalies *anomalyEngine
	// repoMu serialises operations per domain repo. A backup holds its domain's
	// lock for the whole run; maintenance (unlock/prune/delete) TryLocks and
	// reports "busy" instead, so a destructive `restic unlock --remove-all` /
	// prune can never run against a repo a backup is actively writing.
	repoMu map[string]*sync.Mutex

	// domainActivity names the operation currently holding each domain's repoMu
	// ("backup"|"restore"|"prune"|"verify"|"replicate"|"delete"|"unlock"|
	// "maintenance"), so backup starters can return a clear busy error instead of
	// launching a goroutine that then blocks silently on the mutex. Guarded by
	// activityMu; set when a lock is acquired, cleared (defer) on release.
	activityMu     sync.Mutex
	domainActivity map[string]string
	// domainWanted counts, per domain, the removals waiting for its lock,
	// which the restore probes queued behind a run let go first. Guarded by
	// activityMu.
	domainWanted map[string]int
	// domainFollowUp holds, per domain, how to stop the follow-up running in
	// the background that holds its lock. Guarded by activityMu.
	domainFollowUp map[string]func()

	// runCancels maps a running restore's progress key ("container:<name>" /
	// "vm:<name>" / "to:<path>" / "stack:<project>") to the CancelFunc of its
	// detached context, so POST /api/restore/cancel can stop an in-flight restore
	// by key. Registered on launch, deleted (defer) when the run finishes. Guarded
	// by cancelMu. Cancelling an unknown/finished key is a harmless no-op.
	cancelMu   sync.Mutex
	runCancels map[string]context.CancelFunc
	// moving holds the destinations a running section move leaves and goes to,
	// by its progress key. Guarded by cancelMu, so that a move and the deletion
	// of the backups at either of its places never start together.
	moving map[string][2]string

	// backupCancels is the SAME idea for backups, deliberately kept as a second
	// map rather than folded into runCancels ([375]). Shutdown must be able to
	// stop one kind and never the other, and that distinction is not cosmetic:
	//
	//   - Interrupting a BACKUP is safe. restic writes a snapshot as its last
	//     act, so an aborted run leaves unreferenced data and no snapshot; the
	//     next prune collects it. Nothing on the host was touched.
	//   - Interrupting a RESTORE is destructive. By then the container is gone
	//     and its appdata is half-written (see restoreTimeout's comment, which
	//     is generous for exactly this reason).
	//
	// So on SIGTERM we cancel backups and leave restores alone. One map with a
	// key prefix would work too, right up to the first caller that forgets the
	// prefix and quietly cancels a restore.
	backupCancels map[string]context.CancelFunc

	// backupCtxs is the context each cancel in backupCancels ends. Same guard,
	// same lifetime.
	backupCtxs map[string]context.Context

	// cancelledBackups marks the keys a USER cancelled (#200), so the run that
	// is about to fail with a context error can be recorded as "cancelled"
	// instead. Same guard, same lifetime as backupCancels: set by
	// CancelBackupRun, cleared by unregisterBackupCancel. It is a separate map
	// rather than a sentinel inside backupCancels because the cancel func must
	// stay callable by shutdown even after a user cancellation raced ahead of it.
	cancelledBackups map[string]bool

	// backupRuns is the run id each key in backupCancels writes, as far as it
	// is known yet. Same guard, same lifetime.
	backupRuns map[string]string

	// committedBackups marks the keys whose backup has written its restore
	// point (commitBackup), which CancelBackupRun then refuses. Same guard,
	// same lifetime.
	committedBackups map[string]bool

	// shuttingDown is set once, by BeginShutdown, and never cleared: the process
	// is on its way out. runsAdapter.Finish reads it to tell a run we ABORTED
	// from a run that FAILED, which is the difference between a red row nobody
	// can explain and an honest "the server went down".
	shuttingDown atomic.Bool

	// stopCtx is cancelled by BeginShutdown. Work that outlives the request
	// that asked for it, such as an MCP tool call on a detached handler
	// context, hangs off it so docker stop reaches it too.
	stopOnce   sync.Once
	stopCtx    context.Context
	stopCancel context.CancelFunc

	// deletePrunes counts the prunes still running after a delete of backups
	// has answered.
	deletePrunes sync.WaitGroup
	// samples counts the repository size samples and free-space readings still
	// running in the background, which write to the store when they end.
	samples sync.WaitGroup

	// self-container detection (resolved once, cached): the name of BombVault's
	// OWN container, so a backup never stops the process doing the backing up.
	selfMu       sync.Mutex
	selfName     string
	selfResolved bool
	// ownAddr is hasOwnAddress's answer once ownAddrKnown.
	ownAddrMu    sync.Mutex
	ownAddr      bool
	ownAddrKnown bool

	// batchActive is the shared single-flight guard for every server-side
	// backup AND restore starter (single, batch, VM, flash, restore-in-place,
	// restore-files, restore-to-folder): only one can be in flight at a time (a
	// second request is answered "already running" instead of overlapping —
	// they contend on repo locks and container stop/start).
	batchActive atomic.Bool

	// everythingActive is the single-flight guard for a "Backup Everything" pass
	// (internal/api/everything.go): only one pass — scheduled or manually
	// triggered via StartBackupEverything — can be in flight at a time. Separate
	// from batchActive on purpose: a pass drives the very same per-domain
	// starters batchActive already guards (s.Backup/s.BackupVM/…), so reusing
	// batchActive here would make a routine single-container backup refuse to
	// start merely because an unrelated "Backup Everything" pass is mid-flight,
	// and vice versa. Each domain step's own existing lock (s.lockDomain) still
	// governs contention between the two at the repo level — this guard only
	// stops a SECOND "Backup Everything" pass from overlapping the first
	// (design spec, decision 7).
	everythingActive atomic.Bool

	// selectionActive is the single-flight guard for a backup of a selection
	// that spans several kinds (StartBackupSelection). Each kind's batch still
	// takes batchActive while it runs.
	selectionActive atomic.Bool

	// suggestMu guards suggestCache, the exclusion assistant's snapshot-aggregate
	// cache: ONE entry per container, keyed inside on (repo, snapshot id, resolved
	// excludes), so a rescan is instant until the next backup writes a newer
	// snapshot. One entry per container means the map is bounded by the container
	// count — no eviction policy, no unbounded growth.
	// suggestFlights is the singleflight for that cache: one in-flight snapshot
	// aggregate per key, so a refresh, a second browser tab or two viewers do not
	// each spawn their own `restic ls` against the same repo inside a
	// memory-capped container. Guarded by suggestMu as well.
	suggestMu      sync.Mutex
	suggestCache   map[string]suggestCacheEntry
	suggestFlights map[string]*suggestFlight

	// runsOpen counts the scheduled multi-item runs open per domain; see
	// OpenScheduledRun.
	runsOpenMu sync.Mutex
	runsOpen   map[string]int
	// load measures the host while backups run, for the bottleneck line.
	load *hostload.Sampler

	breakdowns   breakdowns
	fileSearches fileSearches
	changes      changeComparisons
	// trafficSt watches media servers and busy apps; see traffic.go.
	trafficOnce sync.Once
	trafficSt   *trafficState
	// idleWaits holds the scheduled backups waiting for an idle app, and
	// heldRun backs up a container a scheduled "Backup Everything" pass held
	// back; see idle_wait.go.
	waitsOnce sync.Once
	idleWaits *idleWaits
	heldRun   func(names []string)
	// deferralSt tries the backups again whose app was busy; see deferral.go.
	deferralOnce sync.Once
	deferralSt   *deferrals

	// budgetMu guards offsiteOverBudget, the per-domain "off-site repo is over its
	// growth budget" latch. The alarm fires ONCE per false→true crossing (not on
	// every replication while over budget); the latch clears when growth drops
	// back under budget so a later breach re-alarms.
	budgetMu          sync.Mutex
	offsiteOverBudget map[string]bool

	// statsMu guards statsRunning, the in-flight set for repo-size sampling, keyed
	// "<domain>/<source>". The 20-hour throttle above every sampling path reads the
	// newest repo_stats row, and that row is only written when a sample FINISHES
	// (CollectStats' AddRepoStat, after `snapshots` + two `stats` runs). So while
	// one sample is walking a repo, the throttle still sees the old timestamp and
	// waves every other caller through. On a container round that is one detached
	// three-command probe per container, all against the repo the round is writing
	// to, all with --no-lock so nothing ever blocks and nothing appears in the log:
	// reported as a box pinned at 90-100% CPU for the whole round, with `ps` showing
	// nine concurrent restic processes (issue #189).
	//
	// Deliberately an in-flight SET and not a singleflight: no caller anywhere reads
	// a sample's return value (they read the row later), so there are no followers
	// to hand a result to, and therefore none of the shared-context trap that
	// excludes_suggest.go and encryption_detect.go each carry a paragraph about. A
	// loser simply skips. A finished sample writes its row and the ordinary throttle
	// takes over; a FAILED one writes nothing and releases, so the next backup
	// retries immediately, exactly as it does today.
	statsMu      sync.Mutex
	statsRunning map[string]bool

	// receiverCheckMu guards receiverChecking, the in-flight set of received-repo
	// integrity checks keyed by repo id. Same shape as statsRunning and the same
	// reason, one layer more dangerous: the work behind this gate is
	// `restic check`, optionally with --read-data-subset, which re-reads pack data.
	//
	// The scheduled sweep gates on ReceivedRepo.LastCheckAt, and that field is
	// stamped when the previous check FINISHED. Received repos are also outside
	// repoMu entirely (their location is none of the five domains), so nothing
	// else serialises them. The sweep does not race itself — it is sequential and
	// its `now` is fixed — but the manual POST /api/receiver/repos/{id}/check had
	// no gate at all, so a second click, a second tab, or a manual check landing
	// on the nightly sweep gave two full pack-data reads of the same repository at
	// once. Found while auditing for siblings of the repo-size fan-out (#189).
	receiverCheckMu  sync.Mutex
	receiverChecking map[string]bool
	receiverUnread   map[string]time.Time

	// pullMu guards pulling, the pull sources a pull runs for.
	pullMu  sync.Mutex
	pulling map[string]bool
	// pullReached is when each source was last read for its earlier pulls.
	pullReached map[string]time.Time

	// cacheTrimming is TrimResticCache's own one-at-a-time flag. See its comment:
	// the after-bulk hook it rides fires once per per-item cron entry, not once
	// per night.
	cacheTrimming atomic.Bool

	// tamperMu serialises RunTamperTest per domain so the read-prev → record →
	// notify sequence is atomic: two concurrent tamper tests can't both observe the
	// old verdict and double-fire (or interleave and drop) the protection-loss
	// alert. It is distinct from repoMu — a tamper test touches no repo state, only
	// the tamper history — and is created lazily (tamperMuGuard) so it works
	// regardless of how the Service was constructed.
	tamperMuGuard sync.Mutex
	tamperMu      map[string]*sync.Mutex

	// foreignMu guards foreignSessions: short-lived, in-memory READ-ONLY
	// sessions onto ANOTHER BombVault instance's repository (Recovery →
	// "restore from another repo", #61). Deliberately NEVER persisted — closing
	// or expiring a session forgets the foreign location and key entirely, and
	// Settings stays untouched (see foreign.go). Created lazily so it works
	// regardless of how the Service was constructed.
	//
	// foreignJanitor is the stop channel of the background sweeper started on the
	// first OpenForeign (nil = not running). Closing it stops the goroutine; it is
	// re-created on the next open. The sweeper drops expired sessions — and their
	// foreign APP_KEY — WITHOUT waiting for another API call (#61). foreignSweepEvery
	// overrides the sweep interval in tests (0 = the production default).
	foreignMu         sync.Mutex
	foreignSessions   map[string]foreignSession
	foreignJanitor    chan struct{}
	foreignSweepEvery time.Duration

	// emergencyMu guards the emergency in progress, which holds the keys the
	// person showed and exists in memory alone.
	emergencyMu sync.Mutex
	emergency   *emergencySession
	// takeoverLoss is what the last settings restore of another install could
	// not bring over, for the answer of the request that ran it.
	takeoverLoss *sealedLoss
	// collected is a deposit a keeper handed over that the recovery code has
	// not opened yet.
	collected *collectedDeposit

	// depositMu keeps two sends of this install's deposit apart, so the keeper
	// ends up with the one sealed last.
	depositMu sync.Mutex

	// backupKeyMu guards the backup key as currentBackupKey last read it.
	backupKeyMu   sync.Mutex
	backupKeyRead bool
	backupKeyNow  backupKeyState

	// detectMu guards detectFlight, the single in-flight encryption-detection
	// pass (internal/api/encryption_detect.go). The Recovery page fires
	// POST /api/encryption/detect on mount, and one pass can take minutes when a
	// configured off-site host is dead — so a second tab, or a reload, joins the
	// pass already running and gets its answer instead of forking a second set of
	// restic probes against the same repositories. nil = no pass running. Zero
	// value is ready to use, so it works regardless of how the Service was
	// constructed.
	detectMu     sync.Mutex
	detectFlight *encryptionDetectFlight

	// placementMu guards a domain's placement state across a read-then-write: two
	// callers pausing the same domain at once (a replication pass and a
	// background listing, say) do not both try to insert its row and only one
	// notification fires. confirmDefault, moveFileSetRule and an item PATCH's
	// writeItemPlacement each hold it for one read-then-write of their own, so a
	// PATCH's home and copies land as a single atomic step and another PATCH to
	// the same item never lands in between.
	placementMu sync.Mutex

	// listingMu guards listing, the (domain, target) pairs being listed in the
	// background, so a second request for the same pair does not list it twice.
	listingMu sync.Mutex
	listing   map[string]bool

	// groupOnce builds groupMgr, which connects this instance to the others
	// that share its pairing phrase, and relaySrv, the relay it serves when
	// that switch is on. Built on first use, so a Service literal works too.
	groupOnce sync.Once
	groupMgr  *group.Manager
	relaySrv  *relay.Server
	// relayServe mirrors the stored serve switch for relaySrv.Admit, which
	// runs on every relay handshake.
	relayServe atomic.Bool
	// groupApplied is when applyGroup last rebuilt the connections to the
	// group, in Unix nanoseconds.
	groupApplied atomic.Int64
	// madeHere is the sealed secret of the group whose phrase this instance
	// made. The page asks only in a group's first minute, so it need not
	// outlive the run.
	madeHere       atomic.Pointer[[]byte]
	fleetSyncMu    sync.Mutex
	peerMuxOnce    sync.Once
	peerMuxHandler http.Handler
	// peerActivity answers a member asking what runs here; NewHandler sets
	// it, since runs and the schedule are the Handler's to read.
	peerActivity func() (peerActivityResponse, error)
	// peerSession mints a session for the paired phone phoneID; NewHandler
	// sets it, since the session cookie is the Handler's.
	peerSession func(phoneID string) peerSessionResponse
	// pages is what a page over the relay runs through, and pageParts the
	// rest of the answers too large for one call.
	pages     atomic.Pointer[http.Handler]
	pageParts pageParts
	// pageSession turns the session phoneID names in a page call into the
	// cookie its request carries; NewHandler sets it. ok is false for a
	// session that is not this phone's or has ended.
	pageSession func(phoneID, token string) (cookie *http.Cookie, ok bool)
	phoneCalls  phoneCalls
	// probeQueue holds the items waiting for the restore probe after their
	// first backup, and probeWorking says whether its worker is running. Both
	// are guarded by probeMu.
	probeMu      sync.Mutex
	probeQueue   []string
	probeWorking bool
	firstProbes  atomic.Bool
	// nodeMu guards nodeLinks, home's links to its nodes by node id,
	// homeLink, a node's link to its home, keptPrunes, the prune a node
	// runs or ran last on each section it keeps itself, and restPull, the
	// node's download of rest-server's image.
	nodeMu     sync.Mutex
	nodeLinks  map[string]*homeNode
	homeLink   *nodelink.Link
	keptPrunes map[string]nodePrune
	restPull   *imagePull
	// nodeRestDial is how home dials the rest-server of a node that keeps its
	// own backups; nil dials it directly.
	nodeRestDial func(ctx context.Context, network, addr string) (net.Conn, error)
	// nodeAPI is the router a node runs the requests of its home through.
	nodeAPI atomic.Pointer[http.Handler]
	// nodes keeps the schedules home holds for its nodes.
	nodes *nodeWatch
}

// lockTamper blocks until it holds domain's tamper lock and returns the unlock
// func, lazily creating the per-domain mutex. Serialises RunTamperTest so the
// read-prev → record → notify sequence is atomic (see the tamperMu field).
func (s *Service) lockTamper(domain string) func() {
	s.tamperMuGuard.Lock()
	if s.tamperMu == nil {
		s.tamperMu = map[string]*sync.Mutex{}
	}
	mu := s.tamperMu[domain]
	if mu == nil {
		mu = &sync.Mutex{}
		s.tamperMu[domain] = mu
	}
	s.tamperMuGuard.Unlock()
	mu.Lock()
	return mu.Unlock
}

// NewService constructs the backup service.
func NewService(cfg config.Config, st *store.Repo, d dockercli.Docker, v virshcli.Virsh, eng ResticEngine) *Service {
	s := &Service{
		cfg: cfg, store: st, docker: d, virsh: v, engine: eng,
		hostShell:    execHostShell{},
		dbDumpHelper: helperBinaryPath(),
		repoMu: map[string]*sync.Mutex{
			"containers": {},
			"vms":        {},
			"flash":      {},
			"config":     {},
			"files":      {},
			"zfs":        {},
		},
		domainActivity:    map[string]string{},
		runCancels:        map[string]context.CancelFunc{},
		offsiteOverBudget: map[string]bool{},
		suggestCache:      map[string]suggestCacheEntry{},
		suggestFlights:    map[string]*suggestFlight{},
	}
	if eng != nil {
		s.engine = guardOwnData(eng, s)
	}
	s.anomalies = newAnomalyEngine(s, time.Now)
	s.nodes = newNodeWatch(st, s.callNodeByID, s.notifyNode, s.pruneNodeSection, s.fetchNodeSection, s.keepNodeRecords)
	s.load = hostload.NewSampler(procDir, cgroupDir, loadEvery)
	if st != nil {
		st.SetRunStartedHook(s.runStarted)
		st.AddRunFinishedHook(s.runEnded)
	}
	return s
}

// errDomainBusy is returned by an action refused because another operation
// holds the domain's lock, so it never disturbs that operation's repo.
var errDomainBusy = errors.New("another task is running on this section; try again when it finishes")

// setDomainActivity records the reason label for a currently-held domain lock.
func (s *Service) setDomainActivity(domain, reason string) {
	s.activityMu.Lock()
	if s.domainActivity == nil {
		s.domainActivity = map[string]string{}
	}
	s.domainActivity[domain] = reason
	s.activityMu.Unlock()
}

// clearDomainActivity drops the reason label when a domain lock is released.
func (s *Service) clearDomainActivity(domain string) {
	s.activityMu.Lock()
	delete(s.domainActivity, domain)
	s.activityMu.Unlock()
}

// sectionBusyErr is err for an action refused because something holds its
// section, naming the section and the operation that holds it.
type sectionBusyErr struct {
	domain, op string
	err        error
}

func (e *sectionBusyErr) Error() string {
	if e.err != errDomainBusy {
		return e.err.Error()
	}
	what := map[string]string{
		"backup":  "a backup",
		"copy":    "a copy",
		"restore": "a restore",
		"prune":   "a clean-up",
		"check":   "a check",
	}[busyKind(e.op)]
	if what == "" {
		what = "another task"
	}
	return what + " is running on " + e.domain + "; try again when it finishes"
}

func (e *sectionBusyErr) Unwrap() error { return e.err }

// busyErr is err naming domain and the operation that holds it now.
func (s *Service) busyErr(domain string, err error) error {
	op, _ := s.domainBusy(domain)
	return &sectionBusyErr{domain: domain, op: op, err: err}
}

// busyKind sorts the operation that holds a section into the kinds the page
// words.
func busyKind(op string) string {
	switch op {
	case "backup":
		return "backup"
	case offsiteLockReason, "replicate":
		return "copy"
	case "restore", "restore-plugin", "import":
		return "restore"
	case "prune":
		return "prune"
	case "verify", "unlock", "maintenance":
		return "check"
	}
	return "other"
}

// domainBusyError is a start refused because another operation holds the
// domain, which a caller answers as busy rather than as a failure.
type domainBusyError struct{ op, domain string }

func (e domainBusyError) Error() string { return e.op + " is running on " + e.domain }

// domainBusy reports the activity label of a domain whose repo lock is currently
// held, and whether it is held at all. It lets a backup starter refuse a busy
// domain up front instead of launching a goroutine that then blocks silently on
// the mutex (there is an inherent tiny race — a scheduler can grab the lock right
// after this check — that is acceptable UX; it shrinks the silent stall to a rare
// window).
func (s *Service) domainBusy(domain string) (string, bool) {
	s.activityMu.Lock()
	defer s.activityMu.Unlock()
	r, ok := s.domainActivity[domain]
	return r, ok
}

// wantDomain marks a domain as waited for until the returned func is called.
func (s *Service) wantDomain(domain string) func() {
	s.activityMu.Lock()
	defer s.activityMu.Unlock()
	if s.domainWanted == nil {
		s.domainWanted = map[string]int{}
	}
	s.domainWanted[domain]++
	return func() {
		s.activityMu.Lock()
		defer s.activityMu.Unlock()
		s.domainWanted[domain]--
	}
}

// domainIsWanted reports whether an action somebody asked for waits for the
// domain.
func (s *Service) domainIsWanted(domain string) bool {
	s.activityMu.Lock()
	defer s.activityMu.Unlock()
	return s.domainWanted[domain] > 0
}

// lockDomainFor is lockDomain plus an activity label recorded for the hold, so
// domainBusy can report what is running. The returned closure clears the label
// and unlocks. A nil/absent mutex (unknown domain) is a no-op.
func (s *Service) lockDomainFor(domain, reason string) func() {
	mu := s.repoMu[domain]
	if mu == nil {
		return func() {}
	}
	if !mu.TryLock() {
		done := s.wantDomain(domain)
		s.stopFollowUp(domain)
		mu.Lock()
		done()
	}
	s.setDomainActivity(domain, reason)
	return func() {
		s.clearDomainActivity(domain)
		mu.Unlock()
	}
}

// lockDomain blocks until it holds the domain's repo lock and returns the unlock
// func (used by backups). A nil/absent mutex (unknown domain) is a no-op. The
// hold is labelled "backup"; non-backup holders call lockDomainFor with their own
// label so domainBusy can name what is running.
func (s *Service) lockDomain(domain string) func() { return s.lockDomainFor(domain, "backup") }

// A follow-up a run leaves in the background, such as the restore probe after
// a first backup, gives way to an action somebody asked for. That action
// waits this long for the follow-up to stop and let go of the domain.
var (
	userLockWait = 30 * time.Second
	userLockPoll = 100 * time.Millisecond
)

// tryLockDomainFor takes the domain's repo lock for an action somebody asked
// for, recording the reason label, and returns the unlock func and true. When
// a follow-up holds the lock it is stopped, the queued ones keep back, and the
// action waits up to userLockWait for it; any other holder answers false at
// once.
func (s *Service) tryLockDomainFor(domain, reason string) (func(), bool) {
	if unlock, ok := s.takeDomainLock(domain, reason); ok {
		return unlock, true
	}
	defer s.wantDomain(domain)()
	if !s.stopFollowUp(domain) {
		return nil, false
	}
	deadline := time.Now().Add(userLockWait)
	for time.Now().Before(deadline) {
		time.Sleep(userLockPoll)
		if unlock, ok := s.takeDomainLock(domain, reason); ok {
			return unlock, true
		}
	}
	return nil, false
}

// tryLockFollowUp takes the domain's lock for a follow-up running in the
// background, unless an action somebody asked for waits for it. stop ends the
// follow-up early when one does.
func (s *Service) tryLockFollowUp(domain, reason string, stop func()) (func(), bool) {
	if s.domainIsWanted(domain) {
		return nil, false
	}
	unlock, ok := s.takeDomainLock(domain, reason)
	if !ok {
		return nil, false
	}
	s.activityMu.Lock()
	if s.domainFollowUp == nil {
		s.domainFollowUp = map[string]func(){}
	}
	s.domainFollowUp[domain] = stop
	s.activityMu.Unlock()
	return func() {
		s.activityMu.Lock()
		delete(s.domainFollowUp, domain)
		s.activityMu.Unlock()
		unlock()
	}, true
}

// stopFollowUp stops the follow-up that holds the domain's lock and reports
// whether there was one.
func (s *Service) stopFollowUp(domain string) bool {
	s.activityMu.Lock()
	stop := s.domainFollowUp[domain]
	s.activityMu.Unlock()
	if stop == nil {
		return false
	}
	stop()
	return true
}

// heldByFollowUp reports whether a follow-up that gives way holds the domain.
func (s *Service) heldByFollowUp(domain string) bool {
	s.activityMu.Lock()
	defer s.activityMu.Unlock()
	return s.domainFollowUp[domain] != nil
}

// busyForUser is domainBusy for an action somebody asked for: a follow-up
// that gives way holds nothing up.
func (s *Service) busyForUser(domain string) (string, bool) {
	if s.heldByFollowUp(domain) {
		return "", false
	}
	return s.domainBusy(domain)
}

// takeDomainLock takes the domain's repo lock if it is free.
func (s *Service) takeDomainLock(domain, reason string) (func(), bool) {
	mu := s.repoMu[domain]
	if mu == nil {
		return func() {}, true
	}
	if !mu.TryLock() {
		return nil, false
	}
	s.setDomainActivity(domain, reason)
	return func() {
		s.clearDomainActivity(domain)
		mu.Unlock()
	}, true
}

// tryLockDomain acquires the domain's repo lock without blocking. It returns the
// unlock func and true on success, or (nil, false) when a backup holds it (used
// by maintenance ops, which must not run against a repo being backed up). The
// hold is labelled "maintenance"; callers that want a precise label
// (prune/verify/delete/unlock) call tryLockDomainFor.
func (s *Service) tryLockDomain(domain string) (func(), bool) {
	return s.tryLockDomainFor(domain, "maintenance")
}

// offsiteLockReason labels a domain lock held while a backup is copied off
// site, the copy after a backup included.
const offsiteLockReason = "offsite"

// relabelDomain names another operation for a domain lock the caller holds
// and returns the call that names the old one again.
func (s *Service) relabelDomain(domain, reason string) func() {
	s.activityMu.Lock()
	defer s.activityMu.Unlock()
	prev, held := s.domainActivity[domain]
	if !held {
		return func() {}
	}
	s.domainActivity[domain] = reason
	return func() { s.setDomainActivity(domain, prev) }
}

// batchRefusal is the answer to a backup start that finds batchActive taken.
// A backup that has written its snapshot keeps the guard while it copies the
// snapshot off site, and the page that saw its bar end would otherwise be
// told a backup is still running.
func (s *Service) batchRefusal() error {
	s.activityMu.Lock()
	defer s.activityMu.Unlock()
	for domain, op := range s.domainActivity {
		if op == offsiteLockReason {
			return domainBusyError{op: op, domain: domain}
		}
	}
	return nil
}

// backupHardCap returns the maximum wall-clock time a single backup run may hold
// its domain lock before being force-cancelled — a guard so a wedged run cannot
// hold the lock forever. It is configurable via the BACKUP_MAX_HOURS env var:
//
//	unset/empty          -> 48h (generous default; very large or slow cloud
//	                        backups routinely need more than the original 12h,
//	                        which killed >1 TB runs at ~11h59m).
//	N (positive integer) -> N hours.
//	0                    -> no hard cap (returns 0; callers keep
//	                        context.WithoutCancel with no deadline — a wedged run
//	                        is still bounded by the scheduler overlap guard).
//	invalid              -> a warning is logged and the 48h default is used.
func backupHardCap() time.Duration {
	const def = 48 * time.Hour
	raw := strings.TrimSpace(os.Getenv("BACKUP_MAX_HOURS"))
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		log.Printf("api: invalid BACKUP_MAX_HOURS=%q (want a non-negative integer number of hours), using default %v", raw, def) //nolint:gosec // G706: %q-quoted; no raw user bytes reach the log formatter
		return def
	}
	if n == 0 {
		return 0 // unlimited
	}
	return time.Duration(n) * time.Hour
}

// withBackupCap bounds ctx by backupHardCap, or only makes it cancellable when
// the cap is off.
func withBackupCap(ctx context.Context) (context.Context, context.CancelFunc) {
	if cap := backupHardCap(); cap > 0 {
		return context.WithTimeout(ctx, cap)
	}
	return context.WithCancel(ctx)
}

// backupHoldCtx detaches ctx from the caller's cancellation (keeping its values)
// so a backup survives the triggering client disconnecting, and applies the
// configurable hard cap (backupHardCap). With an unlimited cap
// (BACKUP_MAX_HOURS=0) no deadline is set; the returned context is still
// cancelled by the deferred cancel func when the run returns.
// It is also where the stall guard is armed, because this function is the one
// gate every backup run passes and nothing else does. Arming it any further
// down (at progBegin, say) would have caught restores and maintenance runs too:
// a restore is not cancellable by design, and a prune emits no byte counters
// at all, so silence there means nothing and cancelling on it would be wrong.
func backupHoldCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	held, stop := context.WithCancelCause(context.WithoutCancel(ctx))
	cancel := func() { stop(nil) }
	if cap := backupHardCap(); cap > 0 {
		capped, release := context.WithTimeout(held, cap)
		held, cancel = capped, func() { release(); stop(nil) }
	}
	return armStallGuard(held, stop, "backup"), cancel
}

// drillLockWait is the most a SCHEDULED drill waits for the per-domain lock to
// free (matches the backup cap); drillLockPoll is how often it re-tries the lock
// while waiting. They are package-level vars (not consts) purely so tests can
// shrink them to sub-second values via a hook — production behaviour is fixed.
var (
	drillLockWait = drillWaitCap()   // max a scheduled drill waits for the domain to free (matches the backup cap)
	drillLockPoll = 15 * time.Second // how often it re-tries the domain lock while waiting
)

// drillWaitCap derives the scheduled-drill lock wait from the backup cap: a drill
// waiting for a domain to free should never give up sooner than a backup can run.
// When the backup cap is unlimited (BACKUP_MAX_HOURS=0) the drill wait is bounded
// at an effectively unbounded 100 years (safe for time.Time.Add, unlike a
// max-int sentinel which would overflow into the past).
func drillWaitCap() time.Duration {
	if cap := backupHardCap(); cap > 0 {
		return cap
	}
	return 100 * 365 * 24 * time.Hour
}

// waitLockDomainFor acquires the per-domain lock, waiting up to drillLockWait by
// polling tryLock (so a wedged lock-holder can't block a scheduled drill forever
// or pile up goroutines). Returns (unlock, true) on acquire, (nil, false) on timeout.
func (s *Service) waitLockDomainFor(domain, reason string) (func(), bool) {
	deadline := time.Now().Add(drillLockWait)
	for {
		if unlock, ok := s.tryLockDomainFor(domain, reason); ok {
			return unlock, true
		}
		if time.Now().After(deadline) {
			return nil, false
		}
		time.Sleep(drillLockPoll)
	}
}

// SetHostSSH wires the SSH connection used for VM NVRAM transfer + the UI's
// key/test endpoints. Called from main after the key is ensured.
func (s *Service) SetHostSSH(ssh HostSSH) { s.ssh = ssh }

// SetProgress wires the live-progress store that backup/restore operations
// publish to (and the SSE endpoint subscribes to). Called from main.
func (s *Service) SetProgress(p *progress.Store) { s.progress = p }

// SetHostShell overrides the "Backup Everything" global hook's shell-exec
// adapter (see hostshell.go). NewService already defaults it to the real
// execHostShell adapter, so production callers never need this; it exists for
// test injection of a fake HostShell.
func (s *Service) SetHostShell(h HostShell) { s.hostShell = h }

// SetPlatform wires the detected Platform adapter (platform.Detect + main's
// Kind->Platform mapping): the appdata-fallback convention, cross-instance
// restore-destination defaults, and the Unraid update-status reconcile step.
// Called from main after detection. Unset (nil) defaults to platform.Unraid{}
// via platformFn — bombvault's original, pre-Platform-seam behavior.
func (s *Service) SetPlatform(p platform.Platform) { s.platform = p }

// platformFn returns the configured Platform adapter, defaulting to
// platform.Unraid{} when unset (nil) — matching bombvault's historical
// Unraid-only behavior so every Service built without an explicit
// SetPlatform (including the many existing tests that construct a bare
// &Service{...}) keeps exercising exactly the literals it always has.
func (s *Service) platformFn() platform.Platform {
	if s.platform != nil {
		return s.platform
	}
	return platform.Unraid{}
}

// unraidGate reports whether an Unraid-only, best-effort host-SSH step should
// run: the caller wants it, SSH is set up, and the platform is Unraid. A
// setting copied from an Unraid box to another host would otherwise try the
// Unraid scripts there on every run and only fill the log. A mismatch is
// logged once with its likely fix, since a real Unraid host without the
// template's /boot mount is detected as generic.
func (s *Service) unraidGate(unraidWanted bool) bool {
	if !unraidWanted || s.ssh == nil {
		return false
	}
	if s.platformFn().Kind() == platform.KindUnraid {
		return true
	}
	s.warnUnraidPlatformMismatch()
	return false
}

// warnUnraidPlatformMismatch logs once per process that Unraid notifications
// are on but the platform is not Unraid, and names the most likely fix when
// the platform was detected.
func (s *Service) warnUnraidPlatformMismatch() {
	s.platformMismatchOnce.Do(func() {
		kind := s.platformFn().Kind()
		switch {
		case kind == platform.KindTrueNAS:
			log.Printf("platform: Unraid notifications are on but this host runs TrueNAS, so the Unraid-only host features stay disabled")
		case s.cfg.PlatformOverride != "":
			log.Printf("platform: Unraid notifications are on but PLATFORM sets this host to %q, so the Unraid-only host features stay disabled", kind)
		default:
			log.Printf("platform: Unraid notifications are on but BombVault detected platform=%q (not %q), so "+
				"Unraid-only host features (webGUI notifications, the update-status reconcile, the dashboard-tile "+
				"plugin) stay disabled. If this is an Unraid host, verify the host's /boot is bind-mounted to "+
				"/host/boot inside the container (see the BombVault Unraid template) and restart the container; "+
				"detection looks for %s.",
				kind, platform.KindUnraid, filepath.Join(s.cfg.FlashDir, "config/plugins/dockerMan"))
		}
	})
}

// unraidPlatformMismatchError builds the refusal for an Unraid-only action
// (the Unraid notification test, the dashboard plugin, the flash backup) on a
// host that did not resolve to Unraid. feature names what is refused.
//
// A detected generic host may be Unraid without the /boot mount, so its
// refusal says how to mount it. The message is a *platformMismatchErr so
// scrubError keeps /boot and /host/boot, which are BombVault's own documented
// mount points. A platform set with the PLATFORM override was not detected at
// all, so a mount would change nothing and the refusal leaves the advice out.
func (s *Service) unraidPlatformMismatchError(feature string) error {
	kind := s.platformFn().Kind()
	switch {
	case kind == platform.KindTrueNAS:
		return &platformMismatchErr{msg: feature + " is only available on Unraid hosts, and this one runs TrueNAS."}
	case s.cfg.PlatformOverride != "":
		return &platformMismatchErr{msg: fmt.Sprintf(
			"%s is only available on Unraid hosts, and PLATFORM sets this one to %q.", feature, kind)}
	}
	return &platformMismatchErr{msg: fmt.Sprintf(
		"%s is only available on Unraid hosts, and BombVault detected platform=%q. "+
			"If this is an Unraid host, bind-mount the host's /boot to /host/boot "+
			"inside the container as the BombVault Unraid template does, and restart the container.",
		feature, kind)}
}

// errUnraidPlatformMismatch is the scrubber-bypass sentinel unraidPlatformMismatchError's
// *platformMismatchErr satisfies via Is, matched by handlers.go's scrubError.
var errUnraidPlatformMismatch = errors.New("unraid platform mismatch")

// platformMismatchErr carries unraidPlatformMismatchError's ready-to-show
// message (see its doc comment) while still satisfying
// errors.Is(err, errUnraidPlatformMismatch) for the scrubber bypass.
type platformMismatchErr struct{ msg string }

func (e *platformMismatchErr) Error() string { return e.msg }

func (e *platformMismatchErr) Is(target error) bool { return target == errUnraidPlatformMismatch }

// errZvolRebaseFailed is the scrubber-bypass sentinel a rebase-failure error
// from prepareRestoreVMForTarget's cross-instance zvol rebase loop satisfies
// via Is, matched by handlers.go's scrubError. The dataset/pool names ARE
// the message, so it reaches the operator verbatim. Same bypass pattern as
// errRestoreDestination/errUnraidPlatformMismatch, for the identical reason.
var errZvolRebaseFailed = errors.New("zvol dataset rebase failed")

// zvolRebaseErr carries a zvol-rebase failure's ready-to-show message (see
// errZvolRebaseFailed) while still satisfying
// errors.Is(err, errZvolRebaseFailed) for the scrubber bypass.
type zvolRebaseErr struct{ msg string }

func (e *zvolRebaseErr) Error() string { return e.msg }

func (e *zvolRebaseErr) Is(target error) bool { return target == errZvolRebaseFailed }

// progBegin marks a backup/restore/replicate as started for key/phase and
// returns a context carrying a restic sink that republishes each percentage,
// plus the StartedAt (Unix seconds) it stamped on every event it publishes.
// Percent updates are throttled to whole-percent steps to avoid flooding
// subscribers. When no progress store is wired it is still a real timestamp
// (just unpublished) — the returned ctx is unchanged, but the second return
// value is always valid so a caller (e.g. copyToOffsite) can rely on it
// without a nil-store special case.
//
// Every published event — including the eventual progEnd terminal one, which
// the caller must pass this SAME startedAt to — is stamped with it, so a
// client can render a live elapsed duration for the whole run (issue #159).
// Returning it (rather than each caller capturing its own time.Now().Unix())
// is deliberate: two independent captures of "now" for what is meant to be
// ONE instant can straddle a second boundary, which is exactly what made
// copyToOffsite's heartbeat briefly disagree with progBegin's own timestamp
// before this fix.
func (s *Service) progBegin(ctx context.Context, key, phase string) (context.Context, int64) {
	return s.progBeginStage(ctx, key, phase, "")
}

// progBeginStage is progBegin for a run that is a stage of its phase from
// start to end, such as a database import, and names the stage on every event.
func (s *Service) progBeginStage(ctx context.Context, key, phase, stage string) (context.Context, int64) {
	startedAt := time.Now().Unix()
	if s.progress == nil {
		return ctx, startedAt
	}
	s.progress.Publish(progress.Event{Key: key, Phase: phase, Stage: stage, Percent: 0, Active: true, StartedAt: startedAt})
	last := -1.0
	return progress.WithSink(ctx, func(pct float64) {
		// A multi-path restore runs one restic process per path; each restarts at
		// ~0. A drop below the last value means a new process began — reset the
		// throttle so paths 2..N also report live progress.
		if pct < last {
			last = -1
		}
		if pct < 100 && pct-last < 1 {
			return // throttle: only forward ≥1% steps (always forward the final 100)
		}
		last = pct
		s.progress.Publish(progress.Event{Key: key, Phase: phase, Stage: stage, Percent: pct, Active: true, StartedAt: startedAt})
	}), startedAt
}

// countHeartbeat is how often a counted run repeats its last event while
// restic prints nothing, as it does while it loads indexes or lists packs.
// Without it a client takes a long silent step for a run that has died.
var countHeartbeat = 5 * time.Second

// progCounted returns a context that turns restic's counter lines into live
// "maintenance" events for key: done, total, unit, and the seconds left in the
// current step, estimated from how long its units have taken so far. A step is
// a run of counters with the same unit and total, since restic starts a fresh
// one for each part of a check or prune. The last event is repeated every
// countHeartbeat until stop, which the caller must run before its progEnd so no
// repeat lands after the terminal event.
func (s *Service) progCounted(ctx context.Context, key string, startedAt int64) (context.Context, func()) {
	if s.progress == nil {
		return ctx, func() {}
	}
	var mu sync.Mutex
	last := progress.Event{Key: key, Phase: "maintenance", Active: true, StartedAt: startedAt}
	var step progress.CountProgress
	var stepStart time.Time
	publish := func(ev progress.Event) {
		mu.Lock()
		defer mu.Unlock()
		last = ev
		s.progress.Publish(ev)
	}

	quit := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(countHeartbeat)
		defer t.Stop()
		for {
			select {
			case <-quit:
				return
			case <-t.C:
				mu.Lock()
				s.progress.Publish(last)
				mu.Unlock()
			}
		}
	}()
	var once sync.Once
	stop := func() {
		once.Do(func() {
			close(quit)
			<-done
		})
	}

	return progress.WithCountSink(ctx, func(c progress.CountProgress) {
		now := time.Now()
		if c.Unit != step.Unit || c.Total != step.Total || c.Done < step.Done {
			stepStart = now
		}
		step = c
		publish(progress.Event{
			Key: key, Phase: "maintenance", Active: true, StartedAt: startedAt,
			Percent: float64(c.Done) / float64(c.Total) * 100,
			Done:    c.Done, Total: c.Total, Unit: c.Unit,
			Remaining: remainingSeconds(now.Sub(stepStart), c.Done, c.Total),
		})
	}), stop
}

// maintenanceStall is how long a check or prune may stay silent before it
// counts as hung. How long one takes on a multi-terabyte remote repository has
// no bound worth guessing, but restic prints its counters every second while
// it works, even through a step that takes hours.
var maintenanceStall = 30 * time.Minute

// stallDeadline returns a context that ends once restic has printed no counter
// for limit: a long check or prune runs on while restic reports, and one that
// hangs silently still lets go of the domain lock. The counter sink already in
// ctx gets every line as before. The cause wraps context.DeadlineExceeded, so
// the run fails the way a timeout does and names the reason.
func stallDeadline(ctx context.Context, limit time.Duration) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancelCause(ctx)
	stalled := fmt.Errorf("restic reported nothing for %v: %w", limit, context.DeadlineExceeded)
	timer := time.AfterFunc(limit, func() { cancel(stalled) })
	next := progress.CountSinkFrom(ctx)
	ctx = progress.WithCountSink(ctx, func(c progress.CountProgress) {
		timer.Reset(limit)
		if next != nil {
			next(c)
		}
	})
	return ctx, func() {
		timer.Stop()
		cancel(context.Canceled)
	}
}

// remainingSeconds extrapolates the time left from the units done so far. It
// gives 0, meaning unknown, until the step has run five seconds and done one
// unit, because an estimate from less jumps around too much to read.
func remainingSeconds(elapsed time.Duration, done, total int64) int64 {
	if done <= 0 || done >= total || elapsed < 5*time.Second {
		return 0
	}
	left := elapsed.Seconds() / float64(done) * float64(total-done)
	return int64(left + 0.5)
}

// offsiteLastCopy holds the most recently PUBLISHED live restic-copy
// percentage for one "offsite:<domain>" replication (across however many
// sequential targets a multiTarget loop runs) — the one real signal
// copyToOffsite's heartbeat goroutine needs so its periodic "still alive"
// republish reflects the CURRENT state instead of a blank placeholder that
// stomps whatever progBeginCopySink's sink most recently reported.
//
// Two independent goroutines touch this: progBeginCopySink's sink callback
// runs synchronously on copyToOffsiteTarget's own goroutine (restic.Copy
// calls it inline as it scans stdout), while the heartbeat reads it from its
// own ticker goroutine — hence the mutex. A zero value is "no real update
// yet" (valid=false), which the heartbeat must tell apart from an actual
// Percent:0 update.
type offsiteLastCopy struct {
	mu    sync.Mutex
	valid bool
	cp    progress.CopyProgress
	total int
}

// set records the latest live update. A nil receiver is a no-op so callers
// that don't care about heartbeat continuity (direct copyToOffsiteTarget unit
// tests) can pass a nil *offsiteLastCopy.
func (l *offsiteLastCopy) set(cp progress.CopyProgress, total int) {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.valid, l.cp, l.total = true, cp, total
	l.mu.Unlock()
}

// get returns the latest recorded update, or ok=false if none was ever set
// (including when l is nil).
func (l *offsiteLastCopy) get() (cp progress.CopyProgress, total int, ok bool) {
	if l == nil {
		return progress.CopyProgress{}, 0, false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.cp, l.total, l.valid
}

// progBeginCopySink installs a progress.CopySink on ctx for a `restic copy`
// call, so its live per-snapshot pack-copy progress (see restic.Copy — issue
// #159's real percentage, not the fabrication the first cut of this feature
// assumed was unavoidable) reaches the SAME "offsite:<domain>" key and
// StartedAt every other event for this replication uses. estimatedTotal is
// the caller's best-effort "N" for a "snapshot k of N" display (see
// restic.PendingCopyIDs's doc comment for why it is only ever a display
// estimate); if the live SnapshotIndex ever exceeds a REAL estimate — the
// estimate undercounted — the published total is widened to match rather than
// claiming fewer snapshots than are visibly running.
//
// estimatedTotal 0 means "the caller could not estimate at all" (both snapshot
// listings failed, or restic's own stricter dedup found work PendingCopyIDs
// did not) and is published UNCHANGED as SnapshotTotal 0 — the documented
// "unknown" on the wire (see progress.Event). It is deliberately NOT widened
// to SnapshotIndex: that produced a fabricated "snapshot 7 of 7" that a
// consumer cannot tell apart from a genuine final snapshot, and the run-level
// percentage the frontend now derives from k/N (issue #159's follow-up — see
// web/src/lib/progress.ts's offsiteRunProgress) would have read a confident
// ~99% for the whole run on nothing but that fabrication. An honest 0 makes
// the frontend fall back to its duration-only text instead. Percent updates are
// throttled like progBegin's plain Sink (whole-percent steps), but a
// SnapshotIndex change always forwards immediately so "k of N" advances
// without waiting on the new snapshot's first live percentage. No-op
// returning ctx unchanged when no progress store is wired.
//
// last, when non-nil, is updated with every value actually published here —
// copyToOffsite's heartbeat goroutine reads it back so a heartbeat tick
// republishes the real, current percentage instead of overwriting it with a
// blank one (see offsiteLastCopy's doc comment).
func (s *Service) progBeginCopySink(ctx context.Context, domain string, startedAt int64, estimatedTotal int, last *offsiteLastCopy) context.Context {
	if s.progress == nil {
		return ctx
	}
	key := "offsite:" + domain
	lastIndex := -1
	lastPct := -1.0
	return progress.WithCopySink(ctx, func(cp progress.CopyProgress) {
		if cp.SnapshotIndex == lastIndex && cp.Percent < 100 && cp.Percent-lastPct < 1 {
			return // throttle: only forward ≥1% steps within the SAME snapshot
		}
		lastIndex, lastPct = cp.SnapshotIndex, cp.Percent
		// Widen an UNDERCOUNTING estimate, never invent one from nothing:
		// estimatedTotal 0 stays 0 ("unknown") — see the doc comment above.
		total := estimatedTotal
		if total > 0 && cp.SnapshotIndex > total {
			total = cp.SnapshotIndex
		}
		last.set(cp, total)
		s.progress.Publish(progress.Event{
			Key: key, Phase: "replicate", Active: true, StartedAt: startedAt,
			Percent: cp.Percent, SnapshotIndex: cp.SnapshotIndex, SnapshotTotal: total,
			Throttle: s.offsiteThrottle(domain),
		})
	})
}

// progEnd emits the terminal event for key/phase: 100% on success, 0% on
// failure (the UI hides the bar either way). startedAt must be the SAME value
// the matching progBegin returned, so the terminal event carries it too —
// before this fix it was omitted (zero), which made a client-rendered live
// elapsed duration visibly vanish during the ~0.8-2.5s the terminal event
// lingers in the frontend's progress map before the entry is dropped (see
// web/src/lib/progress.ts's COMPLETE_LINGER_MS / OffsiteIndicator's
// MIN_VISIBLE_MS). No-op without a progress store.
func (s *Service) progEnd(key, phase string, ok bool, startedAt int64) {
	s.progEndStage(key, phase, "", ok, startedAt)
}

// progEndStage ends a run that progBeginStage began.
func (s *Service) progEndStage(key, phase, stage string, ok bool, startedAt int64) {
	if s.progress == nil {
		return
	}
	pct := 100.0
	if !ok {
		pct = 0
	}
	s.progress.Publish(progress.Event{Key: key, Phase: phase, Stage: stage, Percent: pct, Active: false, StartedAt: startedAt})
}

// backupStep returns the hook a backup calls at each of its steps, which moves
// the progress entry under key there.
func (s *Service) backupStep(key string) func(string) {
	return func(step string) {
		if s.progress != nil {
			s.progress.SetStep(key, step)
		}
	}
}

// ModeFor builds the restic Mode from the encryption setting. Encryption ON
// derives the password from APP_KEY; OFF uses a password-less repo.
func (s *Service) ModeFor(settings store.Settings) restic.Mode {
	// Decode the cloud creds once for BOTH the backend-credential env vars and the
	// off-site S3 storage class (they ride the same encrypted blob). Best-effort: a
	// decode failure logs and yields a zero CloudCreds, so the restic op fails
	// clearly on auth rather than panicking.
	c, err := s.decodeCloud(settings)
	if err != nil {
		log.Printf("api: cloud creds decode failed (ignoring): %v", err)
	}
	m := restic.Mode{Env: cloudEnv(c), StorageClass: c.S3StorageClass, Host: s.resticHost()}
	if settings.EncryptionEnabled {
		m.Encrypted = true
		m.Password = s.backupPassword()
	}
	return m
}

// resolveRepo turns a configured repo location into the value passed to restic
// -r. A restic remote backend (rclone:…, s3:…, sftp:…, off-site) is used verbatim
// once restic.CheckLocation passes it; a local location is resolved as a relative
// subpath under the host mount root, rejecting traversal. A rejection comes back as operator-facing
// guidance naming the relative-path convention and the value to enter instead
// (see repoPathError) rather than the raw paths sentinel (issue #138).
func (s *Service) resolveRepo(loc string) (string, error) {
	if restic.IsRemoteRepo(loc) {
		if err := restic.CheckLocation(loc); err != nil {
			return "", err
		}
		return loc, nil
	}
	repo, err := paths.Resolve(s.cfg.HostMountRoot, loc)
	if err != nil {
		return "", repoPathError(s.cfg.HostSourceRoot, loc, err)
	}
	return repo, nil
}

// containersRepoPath resolves the restic repo for the containers domain.
// DiscoverSource reports which repository the discovery pass for a domain will
// actually read, so the Recovery wizard can say so instead of leaving the user
// to guess (#196).
//
// It exists because the wizard asks for an off-site repository in one step and
// then reads the domain's PRIMARY path in the next, and those are usually not
// the same place. In the situation the wizard is for — a fresh install with
// nothing local left — the answer it gives ("cannot read", or an empty result)
// is about a folder that was never going to hold anything, and nothing on
// screen said which folder it was. Naming it does not make the wizard read the
// off-site copy; it makes the answer interpretable, which is the difference
// between "my backups are gone" and "it looked in the wrong place".
func (s *Service) DiscoverSource(domain string) string {
	settings, err := s.store.GetSettings()
	if err != nil {
		return ""
	}
	var repo string
	switch domain {
	case "vms":
		repo, err = s.vmsRepoPath(settings)
	case "files":
		repo, err = s.filesRepoPath(settings)
	case zfsDomain:
		repo, err = s.zfsRepoPath(settings)
	default:
		repo, err = s.containersRepoPath(settings)
	}
	if err != nil {
		return ""
	}
	return repo
}

func (s *Service) containersRepoPath(settings store.Settings) (string, error) {
	return s.sectionRepo("containers", settings.ContainersPath)
}

// vmsRepoPath resolves the restic repo for the vms domain.
func (s *Service) vmsRepoPath(settings store.Settings) (string, error) {
	return s.sectionRepo("vms", settings.VMsPath)
}

// flashRepoPath resolves the restic repo for the flash domain.
func (s *Service) flashRepoPath(settings store.Settings) (string, error) {
	return s.sectionRepo("flash", settings.FlashPath)
}

// configRepoPath resolves the restic repo for the config self-backup domain.
func (s *Service) configRepoPath(settings store.Settings) (string, error) {
	return s.sectionRepo("config", settings.ConfigPath)
}

// filesRepoPath resolves the restic repo for the files domain.
func (s *Service) filesRepoPath(settings store.Settings) (string, error) {
	return s.sectionRepo("files", settings.FilesPath)
}

// fileSetRepoPath resolves the repository of one file set: its own named
// repository if it has one (#204), otherwise the Folders domain repository.
// Whole-domain prune and check reach the named one through domainReposForOp.
func (s *Service) fileSetRepoPath(settings store.Settings, set store.FileSet) (string, error) {
	return s.itemRepoPath(set.Repo, func() (string, error) { return s.filesRepoPath(settings) })
}

// itemRepoPath is the one place a per-item repository override (#204) turns into
// a location, shared by containers, VMs and folder sets.
//
// The stored value is a NAMED REPOSITORY'S ID, not a location. Locations are
// written down once in Settings and picked per item, which is the difference
// between configuring ten containers and typing the same bucket path ten times,
// and it also means a location can be corrected in ONE place afterwards instead
// of in every item that copied it.
//
// An id that no longer resolves is an ERROR, never a quiet fall back to the
// domain repository. Falling back would send the next backup somewhere else and
// look exactly like a working backup until somebody went looking for a snapshot
// that is in the other repo - the same reasoning that keeps the setters separate
// from the ordinary edit forms.
func (s *Service) itemRepoPath(repoID string, domainFallback func() (string, error)) (string, error) {
	id := strings.TrimSpace(repoID)
	if id == "" {
		return domainFallback()
	}
	named, err := s.store.GetNamedRepo(id)
	if err != nil {
		return "", fmt.Errorf("this item points at a repository that no longer exists; pick one again in Settings or clear the field")
	}
	if !named.Enabled {
		return "", fmt.Errorf("the repository %q is switched off, so nothing can be backed up to it", s.repoName(named))
	}
	return s.resolveRepo(named.Repo)
}

// containerRepoPath resolves a container's per-item repository override (#204),
// falling back to the Containers domain repository.
func (s *Service) containerRepoPath(settings store.Settings, tg store.Target) (string, error) {
	return s.itemRepoPath(tg.Repo, func() (string, error) { return s.containersRepoPath(settings) })
}

// validateItemRepoID refuses a per-item repository choice (#204) at the HTTP
// boundary instead of at the next backup, where it would surface as a restic
// error inside a run record nobody is watching. Empty is always valid: it means
// "use the domain repository".
//
// It checks the same two things itemRepoPath checks at use time - the repository
// exists and is switched on - so a choice that passes here is a choice that will
// still work when the backup runs, unless somebody deletes the repository in
// between, which is what DeleteNamedRepoIfUnused prevents - counting and
// deleting in one transaction, so there is no window between the two.
//
// A direct repository serves only the domain of its target.
func (s *Service) validateItemRepoID(domain, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	named, err := s.store.GetNamedRepo(id)
	if err != nil {
		return errors.New("no such repository; pick one from the list in Settings")
	}
	if !named.Enabled {
		return fmt.Errorf("the repository %q is switched off", s.repoName(named))
	}
	if named.CompanionOf != "" {
		target, _, err := s.store.GetOffsiteTarget(named.CompanionOf)
		if err != nil {
			return fmt.Errorf("read the target of %q: %w", s.repoName(named), err)
		}
		if target.Domain != domain {
			return errForeignDomain
		}
	}
	if _, err := s.resolveRepo(named.Repo); err != nil {
		return fmt.Errorf("the repository %q does not resolve to a usable location: %w", s.repoName(named), err)
	}
	return nil
}

// containerRepoForName is repoFor for one container: the same signature the call
// sites already have (a name and a source), so a per-item repository reaches them
// without each one growing a store read of its own.
//
// An off-site source still resolves to the DOMAIN's off-site target, mirroring
// fileSetRepoFor: an off-site copy is configured per domain, and where an item
// keeps its PRIMARY says nothing about where its replica should live.
//
// A container with NO STORED ROW yet has no override either, so it takes the
// domain repository - that is the first-backup case, not an error. Only that
// case: every other store error is returned.
//
// The difference is the whole point, and it was wrong here first. Treating any
// error as "no row" meant a locked database or a read that failed for any other
// reason quietly sent the backup to the DOMAIN repository while the item's real
// snapshots sat in its own - a green run, a success record, and a history split
// across two places with nothing on screen to say so. itemRepoPath's own doc
// calls that the one thing that must never happen, and this function sits in
// front of it, so the rule has to hold here too.
func (s *Service) containerRepoForName(settings store.Settings, name, source string) (string, error) {
	if isOffsiteSource(source) {
		return s.repoFor(settings, "containers", source)
	}
	tg, err := s.store.GetTargetByContainer(name)
	switch {
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		return "", fmt.Errorf("read this container's repository: %w", err)
	case isEarlierSource(source):
		return s.earlierRepo(settings, "containers", tg.ID, source)
	case err != nil:
		return s.containersRepoPath(settings)
	}
	return s.containerRepoPath(settings, tg)
}

// vmRepoForName is containerRepoForName's twin for the VMs domain, including the
// no-row-is-not-an-error rule.
func (s *Service) vmRepoForName(settings store.Settings, name, source string) (string, error) {
	if isOffsiteSource(source) {
		return s.repoFor(settings, "vms", source)
	}
	vm, err := s.store.GetVMTargetByName(name)
	switch {
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		return "", fmt.Errorf("read this VM's repository: %w", err)
	case isEarlierSource(source):
		return s.earlierRepo(settings, "vms", vm.ID, source)
	case err != nil:
		return s.vmsRepoPath(settings)
	}
	return s.vmRepoPath(settings, vm)
}

// vmRepoPath resolves a VM's per-item repository override (#204), falling back
// to the VMs domain repository.
func (s *Service) vmRepoPath(settings store.Settings, vm store.VMTarget) (string, error) {
	return s.itemRepoPath(vm.Repo, func() (string, error) { return s.vmsRepoPath(settings) })
}

// fileSetRepoFor is fileSetRepoPath with a source, mirroring repoFor: an
// off-site source still resolves to the DOMAIN's off-site target, because an
// off-site copy is configured per domain and a per-set override says nothing
// about where its replica lives. Only the primary is per set.
func (s *Service) fileSetRepoFor(settings store.Settings, set store.FileSet, source string) (string, error) {
	switch {
	case isOffsiteSource(source):
		return s.repoFor(settings, "files", source)
	case isEarlierSource(source):
		return s.earlierRepo(settings, "files", set.ID, source)
	}
	return s.fileSetRepoPath(settings, set)
}

// primaryRepoIsRemote reports whether an item's primary repository is a restic
// remote backend, which is what makes listing it cost time and traffic. item is
// what the domain's listing function takes: a container or VM name, a folder
// set's id, and nothing for flash and config. A location that does not resolve
// counts as not remote.
func (s *Service) primaryRepoIsRemote(settings store.Settings, domain, item string) bool {
	repo, err := s.primaryRepo(settings, domain, item)
	return err == nil && restic.IsRemoteRepo(repo)
}

// primaryRepo resolves the repository an item backs up to, item as for
// primaryRepoIsRemote.
func (s *Service) primaryRepo(settings store.Settings, domain, item string) (repo string, err error) {
	switch domain {
	case "containers":
		repo, err = s.containerRepoForName(settings, item, "local")
	case "vms":
		repo, err = s.vmRepoForName(settings, item, "local")
	case "files":
		var set store.FileSet
		if set, err = s.store.GetFileSet(item); err == nil {
			repo, err = s.fileSetRepoFor(settings, set, "local")
		}
	case zfsDomain:
		var d store.ZFSDataset
		if d, err = s.store.GetZFSDataset(item); err == nil {
			repo, err = s.zfsDatasetRepoFor(settings, d, "local")
		}
	default:
		repo, err = s.repoFor(settings, domain, "local")
	}
	return repo, err
}

// flashZipExportDir resolves the operator-configured output folder for the
// scheduled flash zip export. Unlike flashRepoPath (which, via resolveRepo, may
// hand a remote-backend string like "s3:…" straight to restic), this is always a
// plain LOCAL folder, so it applies only the containment half of resolveRepo:
// paths.Resolve(HostMountRoot, …), which rejects absolute paths and traversal.
func (s *Service) flashZipExportDir(settings store.Settings) (string, error) {
	dir, err := paths.ResolveForWrite(s.cfg.HostMountRoot, settings.FlashZipExportPath)
	if err != nil {
		return "", fmt.Errorf("flash zip export: resolve path: %w", err)
	}
	return dir, nil
}

// configSnapshotDir is the staging directory for the config self-backup — a
// consistent, restic-ready copy of BombVault's own /config state, rebuilt fresh
// before each config backup and removed afterwards. It lives under DataDir so it
// travels with the /config mount but is excluded from being its own live state.
func (s *Service) configSnapshotDir() string { return filepath.Join(s.cfg.DataDir, ".snapshot") }

// stageConfigSnapshot builds a consistent, restic-ready copy of BombVault's own
// /config state in a staging dir: a VACUUM-INTO snapshot of the live DB plus the
// rclone.conf and ssh/ keypair (copied as-is; they are static files). The live
// DB is never handed to restic directly (WAL mode can tear a raw file copy).
// Returns the staging dir; the caller removes it after the backup.
func (s *Service) stageConfigSnapshot() (string, error) {
	dir := s.configSnapshotDir()
	if err := os.RemoveAll(dir); err != nil {
		return "", fmt.Errorf("config snapshot: clear staging: %w", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("config snapshot: mkdir staging: %w", err)
	}
	// A partial staging holds sensitive plaintext (the settings DB, rclone.conf
	// creds, the ssh private key). On ANY error path below we return before the
	// caller (BackupConfig) has registered its `defer os.RemoveAll(stagingDir)`, so
	// clean up ourselves unless we reach the end with ok=true.
	ok := false
	defer func() {
		if !ok {
			_ = os.RemoveAll(dir) // never leave a partial snapshot (DB + creds + ssh key) on disk
		}
	}()
	stagedDB := filepath.Join(dir, "bombvault.sqlite")
	if err := s.store.VacuumInto(stagedDB); err != nil {
		return "", err
	}
	// The SQLite driver creates the VACUUM'd DB at its default mode (~0o644); tighten
	// it to 0o600 so the staged settings DB is never group/other-readable, matching
	// the rclone.conf + ssh copies below. Defense-in-depth: the staging dir is already
	// 0o700, but the DB should not rely on the dir mode alone.
	if err := os.Chmod(stagedDB, 0o600); err != nil {
		return "", fmt.Errorf("config snapshot: chmod db: %w", err)
	}
	// rclone.conf + ssh/ are static on disk; copy verbatim if present.
	if src := filepath.Join(s.cfg.DataDir, "rclone.conf"); fileExists(src) {
		if err := copyFile(src, filepath.Join(dir, "rclone.conf"), 0o600); err != nil {
			return "", fmt.Errorf("config snapshot: copy rclone.conf: %w", err)
		}
	}
	for _, name := range selfrestore.StagedDirs {
		if src := filepath.Join(s.cfg.DataDir, name); dirExists(src) {
			if err := copyTree(src, filepath.Join(dir, name)); err != nil {
				return "", fmt.Errorf("config snapshot: copy %s: %w", name, err)
			}
		}
	}
	ok = true
	return dir, nil
}

// dirExists reports whether p exists and is a directory.
func dirExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// copyFile copies src to dst with the given mode, truncating dst if it exists.
func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src) //nolint:gosec // G304: src is an internal DataDir path (rclone.conf / ssh key), not user-supplied
	if err != nil {
		return err
	}
	// in is read-only; a close error is not actionable.
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode) //nolint:gosec // G304: dst is under our staging dir
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close() //nolint:errcheck,gosec // cleanup on error path; original error takes priority
		return err
	}
	return out.Close()
}

// copyTree recursively copies the directory src to dst, preserving file modes.
func copyTree(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, 0o700); err != nil {
		return err
	}
	for _, e := range entries {
		sp := filepath.Join(src, e.Name())
		dp := filepath.Join(dst, e.Name())
		if e.IsDir() {
			if err := copyTree(sp, dp); err != nil {
				return err
			}
			continue
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		// Cap at 0o600: these are private keys/config; never widen perms on copy.
		mode := info.Mode().Perm()
		if mode > 0o600 {
			mode = 0o600
		}
		if err := copyFile(sp, dp, mode); err != nil {
			return err
		}
	}
	return nil
}

// toContainerPath maps a host path below HostSourceRoot to where the Host Data
// mount shows it below HostMountRoot, such as /mnt/appdata/x to
// /host/user/appdata/x. It reports false for a path the mount does not reach,
// such as VM NVRAM, which travels over SSH instead (see BackupVM and RestoreVM).
func (s *Service) toContainerPath(host string) (string, bool) {
	if rest, ok := below(path.Clean(host), path.Clean(s.cfg.HostSourceRoot)); ok {
		return path.Join(s.cfg.HostMountRoot, rest), true
	}
	return "", false
}

// ExcludePreview is one exclude line resolved against a container's live mounts:
// Resolved is the restic --exclude pattern that will actually be used, Status is
// how it was derived, Matches reports whether it would exclude anything in this
// container's backup (so the UI can warn on a line that matches nothing).
// Missing tells a line whose volume is backed up but holds nothing it matches
// apart from a line whose volume is not in the backup at all.
type ExcludePreview struct {
	Raw      string `json:"raw"`
	Resolved string `json:"resolved"`
	Status   string `json:"status"` // "basename" | "translated" | "passthrough" | "outside" | "everything" | "root"
	Matches  bool   `json:"matches"`
	Missing  bool   `json:"missing,omitempty"`
}

// resolveExcludeLine turns one raw user line into a restic --exclude pattern.
// No slash → verbatim (restic matches a bare name at any depth). A line under a
// container mount Destination → translated through that mount's Source +
// toContainerPath into the exact anchored path restic stored. Anything else →
// verbatim (advanced host/glob patterns), never silently dropped. A line that
// would exclude everything has status "everything" and never reaches restic.
// Neither does an "outside" line, the host path of a mount BombVault cannot
// reach: nothing in the backup lies under it.
func (s *Service) resolveExcludeLine(line string, in model.Inspect) (pattern, status string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return "", ""
	}
	if backup.ExcludesEverything(line) {
		return line, "everything"
	}
	if !strings.Contains(line, "/") {
		return line, "basename"
	}
	clean := path.Clean(line)
	var best model.Mount
	var bestDest string
	for _, m := range in.Mounts {
		d := path.Clean(m.Destination)
		if d == "" || d == "/" || m.Source == "" {
			continue
		}
		if clean == d || strings.HasPrefix(clean, d+"/") {
			if len(d) > len(bestDest) {
				bestDest, best = d, m
			}
		}
	}
	if bestDest != "" {
		host := path.Clean(best.Source + strings.TrimPrefix(clean, bestDest))
		if cp, ok := s.toContainerPath(host); ok {
			// Escape the MOUNT-DERIVED head, leave the user's tail as the glob
			// they meant it to be. This line is half typed and half machine: the
			// user wrote "/config/Cache", and everything in front of it comes
			// from the container's bind source, a folder name nobody wrote as a
			// pattern. A mount at ".../Plex [Media]" therefore produced an
			// --exclude that could not match its own folder, so the branch the
			// editor previews as excluded was backed up on every run - and an
			// unmatched bracket in a mount name failed the whole backup.
			//
			// Escaping the WHOLE resolved line would be wrong: it would take the
			// glob away from the half the user owns, where "*" and "?" are the
			// point.
			if cpHead, headOK := s.toContainerPath(path.Clean(best.Source)); headOK {
				return restic.EscapeGlob(cpHead) + strings.TrimPrefix(clean, bestDest), "translated"
			}
			return cp, "translated"
		}
		// A named volume outside Host Data is read through a view, where it
		// lies below the view root.
		if best.Type == "volume" && !isAnonymousVolume(best) && dockercli.ValidVolumeName(best.Name) {
			return dockercli.VolumeViewPath(best.Name) + strings.TrimPrefix(clean, bestDest), "translated"
		}
	}
	if slices.ContainsFunc(s.unreachableDataMounts(in), func(m model.Mount) bool { return s.excludeNamesHostSource(line, m.Source) }) {
		return clean, "outside"
	}
	return line, "passthrough"
}

// resolveExcludePatterns maps each raw user line through resolveExcludeLine and
// returns the resolved restic --exclude patterns, without blank lines, lines
// that would exclude everything or the whole of one of roots, and host paths
// outside Host Data. This is what feeds BackupDeps.Excludes for a container backup.
func (s *Service) resolveExcludePatterns(raw []string, in model.Inspect, roots []string) []string {
	var out []string
	for _, line := range raw {
		pattern, status := s.resolveExcludeLine(line, in)
		if status == "" || status == "everything" || status == "outside" || backup.ExcludesARoot(pattern, roots) {
			continue
		}
		out = append(out, pattern)
	}
	return out
}

// isUnderAny reports whether path p equals, or lives under, one of roots.
func isUnderAny(p string, roots []string) bool {
	for _, root := range roots {
		if _, ok := below(p, root); ok {
			return true
		}
	}
	return false
}

// previewExcludes resolves each non-empty raw line against the live inspect and
// reports, per line, the resolved --exclude pattern and whether it would match
// anything in this container's backup (effective = the volumes actually backed
// up). A basename matches when some file or folder in those volumes has that
// name; a translated path matches when it is under a backed-up volume and
// something there exists; a passthrough is reported as matching nothing. A line
// that excludes nothing but covers a data mount outside Host Data is "outside":
// it keeps that mount out of the backup's warning. A line that would leave a
// whole backed-up volume out is "root", and the backup ignores it. The user's
// original text round-trips in Raw.
func (s *Service) previewExcludes(ctx context.Context, raw []string, in model.Inspect, effective []string) []ExcludePreview {
	unreachable := s.unreachableDataMounts(in)
	ctx, cancel := context.WithTimeout(ctx, excludeSearchBudget)
	defer cancel()
	type resolved struct{ line, pattern, status string }
	var lines []resolved
	var names []string
	for _, line := range raw {
		if strings.TrimSpace(line) == "" {
			continue
		}
		pattern, status := s.resolveExcludeLine(line, in)
		if status != "everything" && status != "outside" && backup.ExcludesARoot(pattern, effective) {
			status = "root"
		}
		lines = append(lines, resolved{line, pattern, status})
		if status == "basename" {
			names = append(names, pattern)
		}
	}
	found := basenamesFound(ctx, names, effective)
	var out []ExcludePreview
	for _, l := range lines {
		p := ExcludePreview{Raw: l.line, Resolved: l.pattern, Status: l.status}
		switch l.status {
		case "basename":
			p.Matches = found[l.pattern]
			p.Missing = !p.Matches
		case "translated":
			switch root := globLiteralRoot(l.pattern); {
			case isUnderAny(root, effective):
				p.Matches = excludePathFound(ctx, l.pattern)
				p.Missing = !p.Matches
			case s.volumeViewOK.Load() && isUnderAny(root, []string{dockercli.VolumeViewRoot}):
				// A volume read through a view cannot be searched from here.
				p.Matches = true
			}
		}
		if !p.Matches && p.Status != "root" && slices.ContainsFunc(unreachable, func(m model.Mount) bool { return excludeCoversMount(l.line, m.Destination) }) {
			p.Status, p.Missing = "outside", false
		}
		out = append(out, p)
	}
	return out
}

// excludeSearchBudget bounds the searches behind one preview. An appdata
// folder can hold millions of files and the editor asks again after each edit.
// A line the search has not settled when the budget runs out counts as
// matching: the editor warns about a line that excludes nothing, and that
// warning must not rest on a search that stopped early.
const excludeSearchBudget = 2 * time.Second

// basenamesFound reports which of names, restic excludes without a slash,
// match the name of something in roots. restic tests such a pattern against
// every component of a path, so the components of the roots themselves count
// too.
func basenamesFound(ctx context.Context, names, roots []string) map[string]bool {
	found := make(map[string]bool, len(names))
	for _, n := range names {
		found[n] = false
	}
	left := len(found)
	check := func(component string) {
		for _, n := range names {
			if found[n] {
				continue
			}
			if ok, _ := path.Match(n, component); ok {
				found[n] = true
				left--
			}
		}
	}
	for _, root := range roots {
		for _, c := range strings.Split(filepath.ToSlash(root), "/") {
			if c != "" {
				check(c)
			}
		}
	}
	for _, root := range roots {
		if left == 0 {
			break
		}
		_ = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err == nil {
				check(d.Name())
			}
			if left == 0 {
				return fs.SkipAll
			}
			return nil
		})
	}
	if ctx.Err() != nil {
		for _, n := range names {
			found[n] = true
		}
	}
	return found
}

// excludePathFound reports whether something on disk matches pattern, an
// anchored restic exclude made of an escaped container path and the glob the
// user typed after it. The walk starts at the pattern's literal head, so a
// plain path costs one stat.
func excludePathFound(ctx context.Context, pattern string) bool {
	pat := strings.Split(pattern, "/")
	root := globLiteralRoot(pattern)
	if !slices.ContainsFunc(pat, hasGlobMeta) {
		_, err := os.Lstat(root)
		return err == nil
	}
	deep := slices.Contains(pat, "**")
	found := false
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return nil
		}
		parts := strings.Split(filepath.ToSlash(p), "/")
		if globPartsMatch(pat, parts) {
			found = true
			return fs.SkipAll
		}
		if d.IsDir() && !deep && len(parts) >= len(pat) {
			return fs.SkipDir
		}
		return nil
	})
	return found || ctx.Err() != nil
}

// globLiteralRoot is the leading part of an anchored pattern that holds no
// glob, with its escapes removed: the folder a search for the pattern starts in.
func globLiteralRoot(pattern string) string {
	pat := strings.Split(pattern, "/")
	n := 0
	for n < len(pat) && !hasGlobMeta(pat[n]) {
		n++
	}
	var b strings.Builder
	head := strings.Join(pat[:n], "/")
	for i := 0; i < len(head); i++ {
		if head[i] == '\\' && i+1 < len(head) {
			i++
		}
		b.WriteByte(head[i])
	}
	return b.String()
}

// hasGlobMeta reports whether a pattern component holds an unescaped glob
// character.
func hasGlobMeta(c string) bool {
	for i := 0; i < len(c); i++ {
		switch c[i] {
		case '\\':
			i++
		case '*', '?', '[':
			return true
		}
	}
	return false
}

// globPartsMatch matches path components against pattern components the way
// restic does, where "**" stands for any number of components.
func globPartsMatch(pat, parts []string) bool {
	if len(pat) == 0 {
		return len(parts) == 0
	}
	if pat[0] == "**" {
		for i := 0; i <= len(parts); i++ {
			if globPartsMatch(pat[1:], parts[i:]) {
				return true
			}
		}
		return false
	}
	if len(parts) == 0 {
		return false
	}
	ok, _ := path.Match(pat[0], parts[0])
	return ok && globPartsMatch(pat[1:], parts[1:])
}

// retentionPolicy is the keep-policy of a domain's own folder, the one localKeep
// names.
func (s *Service) retentionPolicy(settings store.Settings, domain string) restic.RetentionPolicy {
	return keepPolicy(s.localKeep(settings, domain))
}

// namedRepoKeep is what a named repository of the domain ages by, wherever the
// section's own folder lies: the domain's own local keep-policy when it has one,
// the shared local one otherwise.
func namedRepoKeep(settings store.Settings, domain string) store.RetentionKeep {
	if k, own := settings.OwnRetention()[domain]; own {
		return k
	}
	return sharedLocalKeep(settings)
}

// localKeep is what the domain's own folder ages by: the domain's own local
// keep-policy when it has one. Without one, an own folder put into a storage
// location ages by that location's How long to keep card, as a copy there does,
// and any other by the shared local policy.
func (s *Service) localKeep(settings store.Settings, domain string) store.RetentionKeep {
	if k, own := settings.OwnRetention()[domain]; own {
		return k
	}
	row, _, err := s.store.PrimaryRemoteTarget(domain)
	if err != nil {
		// The shared policy may keep less than the location's card, so an
		// unread link keeps everything until it can be read.
		log.Printf("api: %s: could not read where its own folder lies, so nothing is pruned this time: %v", domain, err) //nolint:gosec // G706: domain is a fixed literal
		return store.RetentionKeep{}
	}
	if d, linked := s.linkedLocation(settings, row); linked {
		return targetKeep(d)
	}
	return s.folderKeep(settings, domainPathRaw(domain, settings))
}

// folderKeep is what a typed own folder ages by: the card of the folder it lies
// in once that was saved, the shared local rule until then.
func (s *Service) folderKeep(settings store.Settings, raw string) store.RetentionKeep {
	if k := s.folderCard(raw); k != nil {
		return *k
	}
	return sharedLocalKeep(settings)
}

// folderCard reads the card saved for the folder a typed own folder lies in, nil
// when it has none. Without the answer nothing can say what may go, so a failed
// read keeps everything.
func (s *Service) folderCard(raw string) *store.RetentionKeep {
	cards, err := s.store.LocationKeeps()
	if err != nil {
		log.Printf("api: could not read the card of %s, so nothing is pruned there this time: %v", scrubRepoLocation(pathRoot(raw)), err) //nolint:gosec // G706: the location is scrubbed
		return &store.RetentionKeep{}
	}
	if k, ok := cards[repoLocationKey(scrubRepoLocation(pathRoot(raw)))]; ok {
		return &k
	}
	return nil
}

func sharedLocalKeep(settings store.Settings) store.RetentionKeep {
	return store.RetentionKeep{
		KeepLast:    settings.RetentionKeepLast,
		KeepDaily:   settings.RetentionKeepDaily,
		KeepWeekly:  settings.RetentionKeepWeekly,
		KeepMonthly: settings.RetentionKeepMonthly,
		KeepYearly:  settings.RetentionKeepYearly,
	}
}

func keepPolicy(k store.RetentionKeep) restic.RetentionPolicy {
	return restic.RetentionPolicy{
		KeepLast:    k.KeepLast,
		KeepDaily:   k.KeepDaily,
		KeepWeekly:  k.KeepWeekly,
		KeepMonthly: k.KeepMonthly,
		KeepYearly:  k.KeepYearly,
	}
}

// offsiteRetentionPolicy is the keep-policy of a domain's built-in off-site
// repo: its target's, set on the storage location's page, or the off-site
// settings' while the domain has no target row. All zero never prunes it.
func (s *Service) offsiteRetentionPolicy(settings store.Settings, domain string) restic.RetentionPolicy {
	if s.store != nil {
		if t, ok, err := s.store.FieldOffsiteTarget(domain); err == nil && ok {
			return targetOffsiteRetentionPolicy(t)
		}
	}
	return keepPolicy(offsiteKeep(settings, domain))
}

// offsiteKeep is the domain's own off-site keep-policy when it has one, the
// shared off-site one otherwise. It seeds the target a domain's off-site field
// creates.
func offsiteKeep(settings store.Settings, domain string) store.RetentionKeep {
	if k, own := settings.OwnOffsiteRetention()[domain]; own {
		return k
	}
	return sharedOffsiteKeep(settings)
}

func sharedOffsiteKeep(settings store.Settings) store.RetentionKeep {
	return store.RetentionKeep{
		KeepLast:    settings.OffsiteRetentionKeepLast,
		KeepDaily:   settings.OffsiteRetentionKeepDaily,
		KeepWeekly:  settings.OffsiteRetentionKeepWeekly,
		KeepMonthly: settings.OffsiteRetentionKeepMonthly,
		KeepYearly:  settings.OffsiteRetentionKeepYearly,
	}
}

// targetOffsiteRetentionPolicy is the keep-policy of one off-site target.
// All zero keeps everything.
func targetOffsiteRetentionPolicy(t store.OffsiteTarget) restic.RetentionPolicy {
	return restic.RetentionPolicy{
		KeepLast:    t.RetentionKeepLast,
		KeepDaily:   t.RetentionKeepDaily,
		KeepWeekly:  t.RetentionKeepWeekly,
		KeepMonthly: t.RetentionKeepMonthly,
		KeepYearly:  t.RetentionKeepYearly,
	}
}

// targetAgingPolicy is the keep-policy a target ages what it holds by. A
// target holds DirectTag snapshots only as copies from a direct repository, so
// they age by its rules like every other copy.
func targetAgingPolicy(t store.OffsiteTarget) restic.RetentionPolicy {
	p := targetOffsiteRetentionPolicy(t)
	p.Direct = true
	return p
}

// targetOffsiteLimits is the per-DESTINATION bandwidth cap (KiB/s). All-zero means
// unlimited. For a backfilled N=1 target these equal the global caps.
func targetOffsiteLimits(t store.OffsiteTarget) restic.Limits {
	return restic.Limits{
		UploadKBps:   t.LimitUpload,
		DownloadKBps: t.LimitDownload,
	}
}

// offsiteModeForTarget builds the restic mode for one off-site target: the
// default sign-in, or the credential set the target names. A target of its
// own with no storage class keeps the class of its sign-in. A destination's
// target takes the class of its destination, whose empty class means the
// provider's default. The copies of the nodes home copies onward are guests
// there, which home's own listings and keep rules leave alone.
func (s *Service) offsiteModeForTarget(settings store.Settings, target store.OffsiteTarget) restic.Mode {
	mode := s.withRowBackend(s.applyTargetCreds(s.ModeFor(settings), settings, target), target)
	mode.Sharing = s.sharingAt(target.Repo)
	if mode.Sharing == restic.SharingNone {
		mode.Guests = s.onwardHosts()
	}
	mode.Compression = storedCompression(target.Compression)
	// The keep-policy's prune at the target repacks over the same line the
	// copy is capped on.
	mode.Limits = targetOffsiteLimits(target)
	return mode
}

// withRowBackend puts a row's own storage class and connections on mode,
// after its credentials. A row that follows a storage location carries that
// location's class, where empty means the provider's default, so it beats the
// class of the sign-in and of the default sign-in. A direct repository follows
// the location its target follows.
func (s *Service) withRowBackend(mode restic.Mode, t store.OffsiteTarget) restic.Mode {
	mode.Connections = t.Connections
	if t.StorageClass != "" || t.DestinationID != "" || s.targetFollowsLocation(t.CompanionOf) {
		mode.StorageClass = t.StorageClass
	}
	return mode
}

// targetFollowsLocation reports whether the off-site target id was derived
// from a storage location. An empty id names no target.
func (s *Service) targetFollowsLocation(id string) bool {
	if id == "" {
		return false
	}
	t, ok, err := s.store.GetOffsiteTarget(id)
	if err != nil {
		log.Printf("api: target %s: %v", id, err) //nolint:gosec // G706: id is an opaque store-generated id
	}
	return ok && t.DestinationID != ""
}

// applyTargetCreds overrides mode's Env (and storage class) with the credential
// set a target NAMES, if it names one; a target with an empty CredsRef is
// returned untouched, which is every install that never picked a set.
//
// Deliberately shared between the off-site path (offsiteModeForTarget) and the
// primary path (primaryModeFor): both ask the same row type the same question,
// and a second copy of this resolution is exactly how the two would drift into
// answering it differently.
func (s *Service) applyTargetCreds(mode restic.Mode, settings store.Settings, target store.OffsiteTarget) restic.Mode {
	if strings.TrimSpace(target.CredsRef) == "" {
		return mode
	}
	c, err := s.decodeCloudFor(settings, target.CredsRef)
	if err != nil {
		log.Printf("api: target %s: cloud creds decode failed (ignoring, falling back to shared): %v", target.ID, err) //nolint:gosec // G706: target.ID is an opaque store-generated id
		return mode
	}
	mode.Env = cloudEnv(c)
	if c.S3StorageClass != "" {
		mode.StorageClass = c.S3StorageClass
	}
	return mode
}

// retentionPolicyForSource returns the keep-policy to apply for a given repo
// source: the domain's local policy, or the off-site target's own rule, which
// the copy pass ages the same repository by.
func (s *Service) retentionPolicyForSource(settings store.Settings, domain, source string) restic.RetentionPolicy {
	if !isOffsiteSource(source) {
		return s.retentionPolicy(settings, domain)
	}
	if t, err := s.offsiteTargetForSource(settings, domain, source); err == nil {
		return targetAgingPolicy(t)
	}
	// Without a target row the off-site settings decide, and copies from a
	// direct repository age like any other copy, as in targetAgingPolicy.
	p := s.offsiteRetentionPolicy(settings, domain)
	p.Direct = true
	return p
}

func isBuiltInOffsiteTarget(settings store.Settings, domain string, t store.OffsiteTarget) bool {
	return t.Repo == offsiteRepoFromSettings(domain, settings)
}

// applyRetention prunes the just-backed-up item to the configured keep-policy.
// id is the item's identity: container:<name>, vm:<name>, fileset:<name> or
// the fixed flash/config tag, plus a renamed container's or VM's aliases. The
// tags retentionTagsFor allows are forgotten as one group, so neither a path
// change nor a rename leaves older snapshots in a group that never ages out.
// Best-effort: a failure never fails the backup that just succeeded, but it is
// notified rather than only logged, because silently skipped retention lets
// the repo grow unseen for weeks.
//
// During a bulk run (the #95 bulk-suppress flag on ctx: scheduled multi-item
// loops and the manual "back up all" batches) the expensive --prune is
// deferred: each item's forget runs without prune, and PruneAfterBulk reclaims
// the space once after the whole loop instead of once per item, since the
// prune pass is the costly part and a 44-container night would otherwise pay
// for it 44 times over. Single and manual backups (and flash/config, which
// never set the flag) keep the immediate inline prune.
//
// domain identifies which domain repo belongs to, so this can check whether
// repo is a remote PRIMARY flagged append-only in its saved safety settings
// (issue #152, primaryIsImmutable) — when it is, retention is skipped
// entirely, exactly like copyToOffsiteTarget skips its off-site retention pass
// for an immutable off-site destination: an immutable repository has no separate
// off-site copy standing behind it, so this box's own credentials must not be
// able to prune its sole backup.
//
// "Immutable" is asked of the REPOSITORY, not of the domain. A named repository
// (#204) carries its own flag and may be a plain folder on a share, so this
// applies to a local path as readily as to a cloud bucket. Anything with no
// append-only flag anywhere is unaffected.
//
// hold names the series whose findings can pause this pass: an open critical
// finding that says the source lost its data keeps its own item's snapshots
// until the user has seen it. An empty hold is never held.
func (s *Service) applyRetention(ctx context.Context, repo string, settings store.Settings, mode restic.Mode, id entryIdentity, domain string, hold anomalyScope) {
	p := s.retentionPolicyForRef(settings, domain, s.refFor(settings, domain, repo))
	if !p.Any() {
		return
	}
	s.forgetAt(ctx, repo, p, s.primaryIsImmutable(domain, repo), mode, id, domain, hold)
}

// agePlace is applyRetention for one place a section without placement wrote
// to, by the keep-policy of that place.
func (s *Service) agePlace(ctx context.Context, settings store.Settings, domain string, pl sectionPlace, id entryIdentity, hold anomalyScope) {
	if p, appendOnly := s.keepAt(settings, domain, pl); p.Any() {
		s.forgetAt(ctx, pl.repo, p, appendOnly, pl.mode, id, domain, hold)
	}
}

// forgetAt ages id's snapshots in repo by p, unless the repository refuses
// deletes or a finding holds them.
func (s *Service) forgetAt(ctx context.Context, repo string, p restic.RetentionPolicy, appendOnly bool, mode restic.Mode, id entryIdentity, domain string, hold anomalyScope) {
	// The backup before a restore would count against the policy and could
	// age out the very snapshot that restore is about to read. The entry's
	// next backup applies the policy to both.
	if isBeforeRestore(ctx) {
		return
	}
	if appendOnly {
		// NAMED, so the operator can tell which repository was spared while the
		// rest of the domain pruned normally. It used to say "primary repo is
		// remote", which is two words wrong for a named repository on a local
		// share - the shape the toggle's own hint advertises - and named nothing.
		log.Printf("api: %s: retention skipped — %s is flagged append-only", domain, shortRepoName(repo)) //nolint:gosec // G706: domain is a fixed literal and the name is shortened
		return
	}
	// restic forget without a tag would select the whole repository.
	if id.tag == "" {
		log.Printf("api: %s: retention skipped: the item has no identity tag", domain) //nolint:gosec // G706: domain is a fixed literal
		return
	}
	if s.lastBackupSawLess(hold) {
		log.Printf("api: %s: retention paused for %s: its last backup held less than it should", domain, id.tag) //nolint:gosec // G706: domain is a fixed literal and tags are validated names
		return
	}
	held, why, err := s.anomalies.RetentionHeld(ctx, hold)
	if err != nil {
		log.Printf("api: %s: retention skipped for %s: the anomaly check failed: %v", domain, id.tag, err) //nolint:gosec // G706: domain is a fixed literal and tags are validated names
		s.notifyRetentionFailed(ctx, domain, id.tag, "the anomaly check could not run, so nothing was deleted: "+scrubError(err))
		return
	}
	if held {
		log.Printf("api: %s: retention paused for %s: %s", domain, id.tag, why) //nolint:gosec // G706: domain is a fixed literal and tags are validated names
		return
	}
	s.settlePullsBefore(ctx, domain, repo)
	prune := !bulkReplicateSuppressed(ctx) // bulk run: one batched prune after the loop
	tags, ok := s.retentionTagsFor(ctx, repo, mode, id)
	if !ok {
		return // paused, and said so: nothing is forgotten
	}
	if err := s.forgetWithLockHeal(ctx, repo, p, mode, tags, prune); err != nil {
		log.Printf("api: retention prune failed (backup is safe): %v", err)
		// The current name, the one an operator recognises after a rename.
		s.notifyRetentionFailed(ctx, domain, id.tag, truncateRunErr(err))
	}
}

// retentionTagsFor returns the tags restic forget may take for id, and false
// when the pass must not run at all. forget selects by tag and has no time
// bound, so:
//   - an alias tag joins only while every snapshot under it predates the
//     link. One that does not, or whose listing fails, is left out and its
//     pre-link snapshots are kept.
//   - an entry whose current name is another entry's alias pauses while that
//     entry's pre-link snapshots sit under the name, or when the listing
//     fails, because its forget would age them under its own policy.
//
// Either way the cost is storage, never another entry's snapshots.
func (s *Service) retentionTagsFor(ctx context.Context, repo string, mode restic.Mode, id entryIdentity) ([]string, bool) {
	if len(id.aliases) == 0 && id.ceded == nil {
		return id.listTags(), true
	}
	listed, err := s.snapshotsForTags(ctx, repo, mode, id.listTags())
	if err != nil {
		if id.ceded != nil {
			log.Printf("api: retention of %s paused: listing it failed, and it may hold another entry's snapshots: %v", id.tag, err) //nolint:gosec // G706: tags are validated names
			return nil, false
		}
		for _, a := range id.aliases {
			log.Printf("api: retention: listing %s failed, so %s is left out of its retention and its snapshots are kept: %v", id.tag, a.tag, err) //nolint:gosec // G706: tags are validated names
		}
		return []string{id.tag}, true
	}
	tags, withheld, paused := id.retentionTags(listed)
	if paused {
		owner := id.ceded.owner
		if owner == "" {
			owner = "another entry"
		}
		log.Printf("api: retention of %s paused: it still holds snapshots of %s from before that entry was renamed away from the name, and forget cannot tell them apart; they are kept", id.tag, owner) //nolint:gosec // G706: tags are validated names
		return nil, false
	}
	for _, a := range withheld {
		log.Printf("api: retention: %s has snapshots from after it was linked to %s (the name is in use again), so it is left out of that retention and its older snapshots are kept", a.tag, id.tag) //nolint:gosec // G706: tags are validated names
	}
	return tags, true
}

// forgetWithLockHeal runs a ForgetPolicy pass. forget needs an exclusive lock,
// so a single stale non-exclusive lock, which backups work around, would
// otherwise block every retention pass.
func (s *Service) forgetWithLockHeal(ctx context.Context, repo string, p restic.RetentionPolicy, mode restic.Mode, tags []string, prune bool) error {
	return s.retryAfterUnlock(ctx, repo, mode, func() error {
		return s.engine.ForgetPolicy(ctx, repo, p, mode, tags, prune)
	})
}

// retryAfterUnlock runs op, and once more after clearing stale locks when a
// lock was in its way. Clearing is a call to the repository, which a paid
// backend bills, so it is made only when a lock actually blocked op. unlockStale
// leaves the locks of this process's own restic runs alone, and op waits those
// out with --retry-lock.
func (s *Service) retryAfterUnlock(ctx context.Context, repo string, mode restic.Mode, op func() error) error {
	err := op()
	if !isLockErr(err) || mode.NoLock {
		return err
	}
	s.unlockStale(ctx, repo, mode)
	return op()
}

// listDestination lists what an off-site destination holds. A destination that
// lists is there and opens, so a run to it costs this one call; the probe, the
// init and their guards in EnsureRepo run only when it does not list. err is a
// destination that cannot be used, listErr one whose listing failed after all.
func (s *Service) listDestination(ctx context.Context, dest string, mode restic.Mode) (snaps []restic.Snapshot, listErr, err error) {
	err = s.retryAfterUnlock(ctx, dest, mode, func() error {
		var lErr error
		snaps, lErr = s.engine.Snapshots(ctx, dest, mode)
		return lErr
	})
	if err == nil {
		s.markRepoEstablished(dest)
		return snaps, nil, nil
	}
	if err := s.EnsureRepo(ctx, dest, mode); err != nil {
		return nil, nil, err
	}
	snaps, listErr = s.listSnapshots(ctx, dest, mode)
	return snaps, listErr, nil
}

// identityTags returns the distinct item-identity tags present in snaps:
// container:<name>, vm:<name>, fileset:<name>, stack:<name>, dbdump:<name>,
// appexport:<name>, zfs:<dataset>, and the fixed flash/config tags.
// Profile/marker tags (p1, p2, live) are not identities, and neither are the
// tags describing a dump (engine, image, version, database names, the run it
// belongs to) or an app's own backup (the app and its name).
func identityTags(snaps []restic.Snapshot) []string {
	seen := map[string]bool{}
	var out []string
	for _, sn := range snaps {
		for _, t := range sn.Tags {
			isIdentity := t == "flash" || t == "config" ||
				strings.HasPrefix(t, "container:") || strings.HasPrefix(t, "vm:") ||
				strings.HasPrefix(t, "fileset:") || strings.HasPrefix(t, "stack:") ||
				strings.HasPrefix(t, dbDumpIdentityPrefix) || strings.HasPrefix(t, appExportTagPrefix) ||
				strings.HasPrefix(t, "zfs:")
			if isIdentity && !seen[t] {
				seen[t] = true
				out = append(out, t)
			}
		}
	}
	return out
}

// identityDomain is the domain whose items carry the identity tag.
func identityDomain(tag string) string {
	switch {
	case tag == "flash", tag == "config":
		return tag
	case strings.HasPrefix(tag, "container:"), strings.HasPrefix(tag, dbDumpIdentityPrefix),
		strings.HasPrefix(tag, appExportTagPrefix), strings.HasPrefix(tag, "stack:"):
		return "containers"
	case strings.HasPrefix(tag, "vm:"):
		return "vms"
	case strings.HasPrefix(tag, "fileset:"):
		return "files"
	case strings.HasPrefix(tag, "zfs:"):
		return zfsDomain
	}
	return ""
}

// domainIdentityTags keeps the tags of the domain's items, or every tag when
// domain is empty. A named repository can hold items of several domains, and
// a domain's keep-policy is not theirs to apply.
func domainIdentityTags(tags []string, domain string) []string {
	if domain == "" {
		return tags
	}
	return slices.DeleteFunc(tags, func(t string) bool { return identityDomain(t) != domain })
}

// applyRetentionPerIdentity applies policy per identity, one tag-scoped forget
// per item, then prunes once. Used where no single item is in scope (manual
// prune, off-site retention). With a domain, only that domain's items are
// forgotten; the prune still reclaims the whole repository.
//
// A failed listing forgets nothing: the repo-wide paths-grouped pass ignores
// identities and aliases, so it would age a renamed entry's pre-link snapshots
// together with a later machine's under the same name. That pass runs only for
// a repository with no identity tag at all, one written before identity tags
// existed, so its retention does not silently stop.
//
// A named repository can hold several domains (#204), so it asks for the
// holds of the whole installation and returns every tag it left alone. The
// repo-wide pass cannot spare a held item, so it refuses while anything is
// held. The identities in spared are left as they are.
func (s *Service) applyRetentionPerIdentity(ctx context.Context, repo, domain string, p restic.RetentionPolicy, mode restic.Mode, spared ...string) ([]string, error) {
	if !p.Any() {
		return nil, nil
	}
	held, err := s.heldIdentityTags()
	if err != nil {
		return nil, fmt.Errorf("read which items are paused: %w", err)
	}
	s.settlePullsBefore(ctx, domain, repo)
	snaps, sErr := s.engine.Snapshots(ctx, repo, mode)
	tags := identityTags(snaps)
	if sErr != nil || len(tags) == 0 {
		var listErr error
		if sErr != nil {
			listErr = fmt.Errorf("list snapshots for retention: %w", sErr)
		}
		// Both reasons reach the run record: a destination that cannot be
		// listed is not something an acknowledge fixes.
		if len(held) > 0 {
			return held.names(), errors.Join(listErr, errRetentionPaused(len(held)))
		}
		if listErr != nil {
			return nil, listErr
		}
		return nil, s.forgetWithLockHeal(ctx, repo, p, mode, nil, true)
	}
	kept := slices.DeleteFunc(domainIdentityTags(tags, domain), func(t string) bool { return slices.Contains(spared, t) })
	return s.applyRetentionToTags(ctx, repo, p, mode, kept, snaps, held)
}

// applyRetentionToTags forgets per identity and prunes once, for a caller that
// already knows what the repository holds. snaps is what the tags were read
// from, which is what decides how an alias's old name folds. A group held
// is left alone and returned.
func (s *Service) applyRetentionToTags(ctx context.Context, repo string, p restic.RetentionPolicy, mode restic.Mode, tags []string, snaps []restic.Snapshot, held heldIdentityTags) ([]string, error) {
	groups, _ := s.foldAliasedIdentityTags(tags, snaps) // skipped tags are logged there and kept
	var paused []string
	var errs []error
	for _, group := range groups {
		if held.holdsAny(group) {
			paused = append(paused, group...)
			continue
		}
		if fErr := s.forgetWithLockHeal(ctx, repo, p, mode, group, false); fErr != nil {
			errs = append(errs, fmt.Errorf("%s: %w", strings.Join(group, ","), fErr))
		}
	}
	if pErr := s.retryAfterUnlock(ctx, repo, mode, func() error { return s.engine.Prune(ctx, repo, mode) }); pErr != nil {
		errs = append(errs, pErr)
	}
	return paused, errors.Join(errs...)
}

// foldAliasedIdentityTags groups the identity tags that belong to one entry,
// so applyRetentionPerIdentity forgets them together. A rename leaves the old
// tag on the snapshots already written; forgotten on its own, that tag never
// receives another snapshot and its "keep last N" set never shrinks.
//
// An old name can be taken up again by a different machine, and restic forget
// selects by tag, not by time. So for a tag that is an alias's old name, the
// alias's link time decides (aliasClaim):
//   - the tag holds snapshots the alias claims next to ones it does not: two
//     machines' history under one tag. It gets no group and is returned in
//     skipped, because its own pass would age the owner's pre-link snapshots
//     out. An alias lookup that fails skips the tag the same way.
//   - every snapshot under it is the alias's: it folds into the owner's
//     group, unless a row holds the name and may back up under it at any
//     time. Then it stays a group of its own, keyed apart from that row's.
//   - none is: the later machine's own group.
//
// A domain whose rows cannot be read does not fold at all, since an empty
// liveNames would switch off the reused-name check. A missed fold costs one
// extra pass; a wrong one merges two entries' retention for good.
func (s *Service) foldAliasedIdentityTags(tags []string, snaps []restic.Snapshot) (groups [][]string, skipped []string) {
	domains := s.aliasFoldDomains()
	byCanon := map[string][]string{}
	var order []string
	for _, tag := range tags {
		canon, skip := s.foldTag(tag, snaps, domains)
		if skip {
			skipped = append(skipped, tag)
			continue
		}
		if _, seen := byCanon[canon]; !seen {
			order = append(order, canon)
		}
		byCanon[canon] = append(byCanon[canon], tag)
	}
	groups = make([][]string, 0, len(order))
	for _, canon := range order {
		groups = append(groups, byCanon[canon])
	}
	return groups, skipped
}

// aliasFoldDomain is one domain's rows as foldAliasedIdentityTags needs them.
type aliasFoldDomain struct {
	domain, prefix string
	idToName       map[string]string
	liveNames      map[string]bool
	readable       bool
}

func (s *Service) aliasFoldDomains() []aliasFoldDomain {
	c := aliasFoldDomain{domain: "container", prefix: "container:", idToName: map[string]string{}, liveNames: map[string]bool{}}
	if targets, err := s.store.ListTargets(); err != nil {
		log.Printf("api: retention: listing targets for alias fold: %v; leaving every container tag as its own identity", err)
	} else {
		c.readable = true
		for _, t := range targets {
			c.idToName[t.ID] = t.ContainerName
			c.liveNames[t.ContainerName] = true
		}
	}
	v := aliasFoldDomain{domain: "vm", prefix: "vm:", idToName: map[string]string{}, liveNames: map[string]bool{}}
	if vms, err := s.store.ListVMTargets(); err != nil {
		log.Printf("api: retention: listing VMs for alias fold: %v; leaving every VM tag as its own identity", err)
	} else {
		v.readable = true
		for _, t := range vms {
			v.idToName[t.ID] = t.Name
			v.liveNames[t.Name] = true
		}
	}
	// The dumps and the apps' own backups carry the container's name under
	// their own prefix, so the same rows answer for them; each folds as a series
	// of its own because that is how they are forgotten.
	d := c
	d.prefix = dbDumpIdentityPrefix
	a := c
	a.prefix = appExportTagPrefix
	return []aliasFoldDomain{c, v, d, a}
}

// foldTag is foldAliasedIdentityTags's decision for one tag: the group it
// joins, or skip.
func (s *Service) foldTag(tag string, snaps []restic.Snapshot, domains []aliasFoldDomain) (canon string, skip bool) {
	for _, d := range domains {
		name, ok := strings.CutPrefix(tag, d.prefix)
		if !ok {
			continue
		}
		a, err := s.store.AliasByOldName(d.domain, name)
		if errors.Is(err, sql.ErrNoRows) {
			return tag, false
		}
		if err != nil {
			log.Printf("api: retention: %s left out: could not read whether it is a renamed entry's old name: %v", tag, err) //nolint:gosec // G706: tags are validated names
			return tag, true
		}
		claim := newAliasClaim(d.prefix, a)
		if claim.mixed(snaps) {
			log.Printf("api: retention: %s left out: it holds a renamed entry's snapshots from before the rename next to a later machine's, and a forget by that tag cannot keep them apart; they are kept", tag) //nolint:gosec // G706: tags are validated names
			return tag, true
		}
		if !claim.claimsEvery(snaps) {
			return tag, false
		}
		if cur := d.idToName[a.TargetID]; d.readable && !d.liveNames[name] && cur != "" {
			return d.prefix + cur, false
		}
		// Only the alias owner's snapshots, under a name a row may hold as its
		// current one. That row folds its own aliases under this tag, so this
		// group needs a key none of them can share.
		return "former:" + tag, false
	}
	return tag, false
}

// previewRetentionPerIdentity is the read-only twin of
// applyRetentionPerIdentity: it reports what that pass WOULD remove, asking the
// same question in the same shape: one tag-scoped preview per identity, a renamed
// entry's names as one, with the same repo-wide fallback when the listing fails or
// carries no identity tags, and what that pass leaves alone listed as kept. The
// mirroring is what makes it right. A single repo-wide dry run is
// cheaper and answers a DIFFERENT question: it would show removals that never
// happen and hide ones that do, because the per-identity pass is what actually
// runs.
//
// It stays away from forgetWithLockHeal. That helper's first act is
// unlockStale, which DELETES lock files, and a preview must never write to
// a repository, least of all one another process is holding.
//
// One failing identity does not blank the answer: the remaining tags are still
// previewed and the failures come back alongside the groups that succeeded, so
// an operator learns about the repositories that answered instead of seeing a
// bare error for all of them.
func (s *Service) previewRetentionPerIdentity(ctx context.Context, repo, domain string, p restic.RetentionPolicy, mode restic.Mode, spared ...string) ([]restic.ForgetGroup, []string, error) {
	if !p.Any() {
		return nil, nil, nil
	}
	held, hErr := s.heldIdentityTags()
	if hErr != nil {
		return nil, nil, fmt.Errorf("read which items are paused: %w", hErr)
	}
	snaps, err := s.engine.Snapshots(ctx, repo, mode)
	if err != nil {
		return nil, nil, fmt.Errorf("list snapshots for the preview: %w", err)
	}
	tags := identityTags(snaps)
	if len(tags) == 0 {
		if len(held) > 0 {
			return nil, held.names(), errRetentionPaused(len(held))
		}
		groups, pErr := s.engine.ForgetPreview(ctx, repo, p, mode)
		return groups, nil, pErr
	}
	var out []restic.ForgetGroup
	var paused []string
	var errs []error
	keepAll := func(tag string) {
		out = append(out, restic.ForgetGroup{Tags: []string{tag}, Keep: snapshotsTagged(snaps, tag)})
	}
	kept := slices.DeleteFunc(domainIdentityTags(tags, domain), func(t string) bool {
		if slices.Contains(spared, t) {
			keepAll(t)
			return true
		}
		return false
	})
	groups, skipped := s.foldAliasedIdentityTags(kept, snaps)
	for _, tag := range skipped {
		keepAll(tag)
	}
	for _, group := range groups {
		if held.holdsAny(group) {
			paused = append(paused, group...)
			for _, tag := range group {
				keepAll(tag)
			}
			continue
		}
		name := strings.Join(group, ", ")
		answer, pErr := s.engine.ForgetPreview(ctx, repo, p, mode, group...)
		if pErr != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, pErr))
			continue
		}
		for _, g := range answer {
			// restic reports an ungrouped forget's group with no tags of its own
			// (cmd_forget.go copies the grouping key, and --group-by "" has none),
			// so without this every item is labelled as the whole repository.
			if len(g.Tags) == 0 {
				g.Tags = []string{name}
			}
			out = append(out, g)
		}
	}
	return out, paused, errors.Join(errs...)
}

// snapshotsTagged is every snapshot carrying tag, the keep list of an item
// whose retention is paused.
func snapshotsTagged(snaps []restic.Snapshot, tag string) []restic.Snapshot {
	var out []restic.Snapshot
	for _, sn := range snaps {
		if slices.Contains(sn.Tags, tag) {
			out = append(out, sn)
		}
	}
	return out
}

// notifyRetentionFailed sends a best-effort alert when the post-backup
// retention prune of tag in domain fails. Mirrors notifyReplicationFailed's
// policy gate; a no-op when notifications are off.
func (s *Service) notifyRetentionFailed(ctx context.Context, domain, tag, detail string) {
	c, err := s.NotifyConfig()
	if err != nil || !c.Active() {
		return
	}
	subject := "Retention prune FAILED for " + tag
	msg := fmt.Sprintf("Applying the retention policy for %s failed, so old snapshots are not being pruned (the new backup itself is safe): %s", tag, detail)
	notify.Send(ctx, c, domain, notify.Event{Title: "BombVault: " + subject, Message: msg})
}

// notifyMCPKeyChange reports that a key was created, replaced, allowed to start
// backups, set to read only or revoked. A credential change is not a backup
// result, so it goes out whenever notifications are configured and not switched
// off, and never to Healthchecks, which tracks backups. The key is never in it.
//
// The settings are read before it returns and the sending happens in the
// background, so a change is judged by the configuration in force when it was
// made and the caller does not wait on a slow endpoint.
//
// A client that signed in through OAuth is reported the same way, by the name
// it has on its tile.
func (s *Service) notifyMCPKeyChange(ctx context.Context, event string, k store.MCPKey, addr string) {
	c, err := s.NotifyConfig()
	if err != nil || !c.Active() {
		return
	}
	title := "BombVault: MCP key " + event
	msg := fmt.Sprintf("The MCP key %q (ending in %s) was %s from %s. If this was not you, revoke it under Settings, Integrations, MCP server.",
		k.Label, k.Hint, event, addr)
	switch k.Kind {
	case store.MCPKindOAuth:
		title = "BombVault: MCP client " + event
		msg = fmt.Sprintf("The MCP client %q, signed in through OAuth, was %s from %s. If this was not you, revoke its access under Settings, Integrations, MCP server.",
			k.Label, event, addr)
	case store.MCPKindAPI:
		title = "BombVault: API token " + event
		msg = fmt.Sprintf("The API token %q (ending in %s) was %s from %s. If this was not you, revoke it under Settings, Integrations, API tokens.",
			k.Label, k.Hint, event, addr)
	}
	go func() {
		notify.Send(notify.WithHealthchecksSuppressed(ctx), c, "mcp", notify.Event{Title: title, Message: msg, OK: false})
	}()
}

// offsiteTargetsFor returns a domain's enabled off-site targets in store order.
// A missing store or a failed read yields none.
func (s *Service) offsiteTargetsFor(domain string) []store.OffsiteTarget {
	out, err := s.enabledOffsiteTargets(domain)
	if err != nil {
		log.Printf("api: offsite %s: list targets failed (falling back to settings): %v", domain, err) //nolint:gosec // G706: domain is a fixed literal
		return nil
	}
	return out
}

// enabledOffsiteTargets is offsiteTargetsFor with the store error returned,
// for a check that has to refuse when it cannot see every copy.
func (s *Service) enabledOffsiteTargets(domain string) ([]store.OffsiteTarget, error) {
	if s.store == nil {
		return nil, nil
	}
	targets, err := s.store.OffsiteTargetsForDomain(domain)
	if err != nil {
		return nil, err
	}
	var out []store.OffsiteTarget
	for _, t := range targets {
		if t.Enabled {
			out = append(out, t)
		}
	}
	return out, nil
}

// offsiteReplicationTargets is the domain's enabled off-site targets, or the
// one target its off-site setting describes while the domain has no target row
// at all.
func (s *Service) offsiteReplicationTargets(domain string, settings store.Settings) []store.OffsiteTarget {
	return s.orSettingsOffsiteTarget(s.offsiteTargetsFor(domain), domain, settings)
}

// orSettingsOffsiteTarget is targets, or when the domain has no target row at
// all, the one target its off-site setting describes. A switched-off row keeps
// the setting from counting: the setting stays filled while its target is off,
// and the copy (readPlacement) does not go there either.
func (s *Service) orSettingsOffsiteTarget(targets []store.OffsiteTarget, domain string, settings store.Settings) []store.OffsiteTarget {
	if len(targets) > 0 || s.hasOffsiteTargetRows(domain) {
		return targets
	}
	return legacyTargets(domain, settings)
}

// hasOffsiteTargetRows reports whether domain has a target row, switched on or
// off. A list that cannot be read answers no, which leaves the setting to
// count, as readPlacement does.
func (s *Service) hasOffsiteTargetRows(domain string) bool {
	if s.store == nil {
		return false
	}
	rows, err := s.store.OffsiteTargetsForDomain(domain)
	return err == nil && len(rows) > 0
}

// settingsOffsiteTarget synthesizes the one off-site target the stage-1 backfill
// would have produced from the legacy Settings.*Offsite* columns, so the target
// loop reproduces today's single-destination behavior for an un-backfilled
// install. StorageClass stays "" on purpose: the global S3 class lives in
// CloudCreds and is supplied by ModeFor, and the "" here preserves it (see the
// per-target mode in copyToOffsiteTarget).
func settingsOffsiteTarget(domain string, settings store.Settings, loc string) store.OffsiteTarget {
	keep := offsiteKeep(settings, domain)
	return store.OffsiteTarget{
		Domain:               domain,
		Name:                 "Primary",
		Repo:                 loc,
		StorageClass:         "",
		Immutable:            offsiteImmutableFor(domain, settings),
		Schedule:             offsiteScheduleFromSettings(domain, settings),
		RetentionKeepLast:    keep.KeepLast,
		RetentionKeepDaily:   keep.KeepDaily,
		RetentionKeepWeekly:  keep.KeepWeekly,
		RetentionKeepMonthly: keep.KeepMonthly,
		RetentionKeepYearly:  keep.KeepYearly,
		LimitUpload:          settings.OffsiteLimitUpload,
		LimitDownload:        settings.OffsiteLimitDownload,
		GrowthBudgetGB:       settings.OffsiteGrowthBudgetGB,
		Compression:          settings.CompressionFor(offsiteCompressionKey(domain)),
		Enabled:              true,
	}
}

// aggregateTamper folds the tamper verdicts of a domain's append-only targets
// worst-of for the ransomware scorecard: had is true only when every one has a
// recorded verdict, protected only when every one refused the delete, and at
// is the oldest verdict, so the least recently checked target drives the
// overdue judgement. A target synthesized from the settings has no id and
// reads the domain's latest verdict.
func (s *Service) aggregateTamper(domain string, claims []store.OffsiteTarget) (had, protected bool, at int64) {
	if len(claims) == 0 {
		return false, false, 0
	}
	protected = true
	for _, t := range claims {
		tt, found, err := s.store.LatestTamperTestForTarget(domain, t.ID)
		if err != nil || !found {
			return false, false, 0 // an untested destination → no protected claim
		}
		had = true
		if !tt.Protected {
			protected = false
		}
		if at == 0 || tt.At < at {
			at = tt.At
		}
	}
	return had, protected, at
}

// aggregateReplicationCurrency folds a domain's last-successful-replication
// currency worst-of across its off-site destinations: ok only when EVERY
// destination has landed a successful copy, and at is the OLDEST of those (the
// least-recently-replicated destination sets the domain's freshness). For a
// single-destination (N=1) domain it is EXACTLY LatestSuccessfulOffsiteRun(domain),
// byte-identical to the pre-aggregation read.
func (s *Service) aggregateReplicationCurrency(domain string) (at int64, ok bool) {
	targets := s.offsiteTargetsFor(domain)
	if len(targets) <= 1 {
		run, found, err := s.store.LatestSuccessfulOffsiteRun(domain)
		if err != nil || !found {
			return 0, false
		}
		return run.StartedAt, true
	}
	for _, t := range targets {
		run, found, err := s.store.LatestSuccessfulOffsiteRunForTarget(domain, t.ID)
		if err != nil || !found {
			return 0, false // a never-replicated destination → domain is not current
		}
		if at == 0 || run.StartedAt < at {
			at = run.StartedAt
		}
	}
	return at, true
}

// oldestUncopiedTarget is when the longest waiting of the domain's targets with
// no successful copy was set up, 0 when none waits.
func (s *Service) oldestUncopiedTarget(domain string) int64 {
	var since int64
	for _, t := range s.offsiteTargetsFor(domain) {
		if _, found, err := s.store.LatestSuccessfulOffsiteRunForTarget(domain, t.ID); err == nil && !found && (since == 0 || t.CreatedAt < since) {
			since = t.CreatedAt
		}
	}
	return since
}

// offsiteRepoFor returns the location of the domain's first off-site target
// in use, or "" when it has none.
func (s *Service) offsiteRepoFor(domain string, settings store.Settings) string {
	if ts := s.offsiteReplicationTargets(domain, settings); len(ts) > 0 {
		return ts[0].Repo
	}
	return ""
}

// OffsiteInUse reports whether domain has an off-site target to copy to, by
// the rule the copy itself goes by. Settings that cannot be read answer yes, so
// the job that asks runs and reports the error itself.
func (s *Service) OffsiteInUse(domain string) bool {
	settings, err := s.store.GetSettings()
	if err != nil {
		return true
	}
	return s.offsiteRepoFor(domain, settings) != ""
}

// noOffsiteRepoErr says why a domain has no off-site repo to copy to.
func (s *Service) noOffsiteRepoErr(domain string) error {
	if s.hasOffsiteTargetRows(domain) {
		return errOffsiteTargetsOff
	}
	return errNoOffsiteRepo
}

// offsiteRepoFromSettings reads the legacy single-repo off-site location straight
// off the Settings columns (the fallback source for offsiteRepoFor).
func offsiteRepoFromSettings(domain string, settings store.Settings) string {
	switch domain {
	case "containers":
		return settings.ContainersOffsite
	case "vms":
		return settings.VMsOffsite
	case "flash":
		return settings.FlashOffsite
	case "config":
		return settings.ConfigOffsite
	case "files":
		return settings.FilesOffsite
	case zfsDomain:
		return settings.ZFSOffsite
	}
	return ""
}

// setOffsiteRepoInSettings writes the domain's off-site field.
func setOffsiteRepoInSettings(settings *store.Settings, domain, repo string) {
	switch domain {
	case "containers":
		settings.ContainersOffsite = repo
	case "vms":
		settings.VMsOffsite = repo
	case "flash":
		settings.FlashOffsite = repo
	case "config":
		settings.ConfigOffsite = repo
	case "files":
		settings.FilesOffsite = repo
	case zfsDomain:
		settings.ZFSOffsite = repo
	}
}

// offsiteScheduleFor returns the per-domain off-site replication schedule. Empty
// means "replicate after every local backup"; a non-empty cadence means
// replication is driven by the scheduler instead (decoupled from backups).
//
// The cadence is read from the per-domain Settings column and NOTHING else. That
// column is the single source of truth: Settings › Schedules edits it, and the
// scheduler registers each "<domain>-offsite" cron entry from it (see the offsite()
// block in internal/schedule/schedule.go). Reading the cadence from anywhere else
// lets the two disagree, and one direction of that disagreement loses the off-site
// copy outright (issue #150): when some other source says "decoupled" while the Settings
// column is blank, the coupled after-backup copy stands down AND no cron entry was
// ever registered to replace it, so the domain silently stops replicating — no
// error, no log line, no run row, for as long as it takes someone to notice.
//
// Concretely: an off-site TARGET ROW can carry a schedule value (the CRUD API
// accepts the field, and a settings import restores whatever was exported), and
// this used to be preferred over the Settings column. Per-target schedules are
// deliberately not a feature — every target of a domain replicates on that domain's
// off-site schedule (see OffsiteTargetsSection, which exposes no such control) — so
// a stray row value is ignored here rather than allowed to silence a domain.
func (s *Service) offsiteScheduleFor(domain string, settings store.Settings) string {
	return offsiteScheduleFromSettings(domain, settings)
}

// offsiteScheduleFromSettings reads the legacy per-domain off-site schedule
// straight off the Settings columns (the fallback source for offsiteScheduleFor).
func offsiteScheduleFromSettings(domain string, settings store.Settings) string {
	switch domain {
	case "containers":
		return settings.ContainersOffsiteSchedule
	case "vms":
		return settings.VMsOffsiteSchedule
	case "flash":
		return settings.FlashOffsiteSchedule
	case "config":
		return settings.ConfigOffsiteSchedule
	case "files":
		return settings.FilesOffsiteSchedule
	case zfsDomain:
		return settings.ZFSOffsiteSchedule
	}
	return ""
}

// offsiteImmutableFor reports whether a domain's off-site repo is flagged
// append-only (immutable). The far side (e.g. rest-server --append-only)
// enforces it; the flag changes BombVault's OWN behaviour: replication skips
// the off-site retention prune, and off-site delete/prune are refused. Unlock
// stays allowed — rest-server permits lock removal in append-only mode, and
// clearing a stale lock is operationally required.
func offsiteImmutableFor(domain string, s store.Settings) bool {
	switch domain {
	case "containers":
		return s.ContainersOffsiteImmutable
	case "vms":
		return s.VMsOffsiteImmutable
	case "flash":
		return s.FlashOffsiteImmutable
	case "config":
		return s.ConfigOffsiteImmutable
	case "files":
		return s.FilesOffsiteImmutable
	case zfsDomain:
		return s.ZFSOffsiteImmutable
	}
	return false
}

func setOffsiteImmutableInSettings(s *store.Settings, domain string, immutable bool) {
	switch domain {
	case "containers":
		s.ContainersOffsiteImmutable = immutable
	case "vms":
		s.VMsOffsiteImmutable = immutable
	case "flash":
		s.FlashOffsiteImmutable = immutable
	case "config":
		s.ConfigOffsiteImmutable = immutable
	case "files":
		s.FilesOffsiteImmutable = immutable
	case zfsDomain:
		s.ZFSOffsiteImmutable = immutable
	}
}

// The refusals for a destructive operation against a repository flagged
// append-only: the whole point of the flag is that credentials on this box
// cannot delete history, so BombVault does not even try.
//
// FOUR sentences, because there are three different toggles and one way of not
// knowing, and each toggle lives on a different card. One sentence named the
// Repositories card for all of them, so an operator refused over an off-site
// destination or a remote primary went to a card whose list did not contain
// their repository at all. The wording names the way OUT, and deliberately does
// not say "far side": since a named repository (#204) answers for itself the
// flag now reaches a plain folder on a share, where there is no far side and no
// maintenance window to wait for.
//
// NO SLASH in any of them: every error leaving the API goes through scrubError,
// whose absolute-path regex redacts any slash-led token.
var (
	// A named repository (#204). Its toggle is on the Repositories card.
	errOffsiteAppendOnly = errors.New("this repository is append-only, so nothing here may delete from it. Turn Append-only off for it under Settings, Storage locations, Repositories, delete what you meant to delete, and switch it back on")
	// An off-site destination. Its toggle is on the off-site destinations card.
	errAppendOnlyOffsiteTarget = errors.New("this off-site destination is append-only, so nothing here may delete from it. Turn Append-only off for it under Settings, Storage locations, delete what you meant to delete, and switch it back on")
	// A domain's own remote primary. Its toggle is in the Remote safety dialog
	// beside that domain's backup path.
	errAppendOnlyPrimaryRemote = errors.New("this repository is append-only, so nothing here may delete from it. Turn Append-only off in the Remote safety settings beside this domain's backup path, delete what you meant to delete, and switch it back on")
	// Nobody's toggle: the store could not be read. primaryIsImmutable answers
	// YES on that, on purpose, and sending the operator to a card to switch off a
	// flag that may not exist anywhere wastes a diagnosis on a transient failure.
	errAppendOnlyUnknown = errors.New("whether this repository is append-only could not be read, so nothing here may delete from it. That is the safe answer rather than a flag anybody set. Try again in a moment, and check the BombVault log if it keeps happening")
)

// DomainStatusEntry is the per-domain RPO (protection) status: whether a
// domain's backups are current relative to its schedule. It drives the
// dashboard's green/amber/red "are my backups current?" indicator.
type DomainStatusEntry struct {
	Domain   string `json:"domain"`   // "containers" | "vms" | "flash" | "config" | "files"
	Enabled  bool   `json:"enabled"`  // domain switched on in Settings
	Schedule string `json:"schedule"` // the domain's OWN cadence string (e.g. "daily 02:30")
	// CoveredBy carries the "Backup Everything" cadence when that pass is the
	// ONLY thing backing this domain up — its own schedule is off, but the pass
	// includes it. Empty whenever the domain has a schedule of its own, so a
	// client can render "the domain's cadence" and "covered by the whole-server
	// pass" as the different statements they are. Without it the status read
	// "Not scheduled" for a domain backed up nightly (#177).
	CoveredBy   string `json:"coveredBy"`
	LastSuccess int64  `json:"lastSuccess"` // unix time of the last successful backup, 0 = none
	// StaleEntry names the entry that decides an overdue status, when that is not
	// the section's newest backup.
	StaleEntry    string `json:"staleEntry,omitempty"`
	PeriodSeconds int64  `json:"periodSeconds"` // expected RPO window in seconds, 0 = no expectation
	Status        string `json:"status"`        // "off" | "never" | "overdue" | "warn" | "ok"
	// LastVerified is the unix time of the last LOCAL restore-verification drill
	// (`restic check --read-data-subset`), 0 = never verified. LastVerifiedOK is
	// its outcome. These drive the dashboard's "last verified restorable" badge
	// without an extra round-trip.
	LastVerified   int64 `json:"lastVerified"`
	LastVerifiedOK bool  `json:"lastVerifiedOK"`
	// VerifiedDetail / DrillDetail carry the scrubbed failure reason of the last
	// LOCAL subset drill and the last OFF-SITE DR drill so the dashboard can show
	// WHY + WHICH check failed (#30). Both are "" on success (Detail is empty then),
	// so carrying them unconditionally is safe.
	VerifiedDetail string `json:"verifiedDetail"`
	DrillDetail    string `json:"drillDetail"`
	// LastStartTest is the newest start test of any container, only on the
	// containers row.
	LastStartTest *store.StartTest `json:"lastStartTest,omitempty"`

	// Ransomware-protection scorecard facts (Task 8): whether the domain has an
	// off-site copy, whether it is flagged append-only (immutable), and the
	// age-stamped outcomes of the three protection checks — the active tamper
	// test, the off-site replication, and the off-site DR drill. Protection is the
	// red/amber/green aggregate (see protectionLevel); it is "" for a disabled
	// domain (the dashboard then shows nothing for it). These extend /api/status so
	// the dashboard card needs no second round-trip.
	OffsiteConfigured bool `json:"offsiteConfigured"`
	// OffPremisesCovered: every item of the domain lives or is copied somewhere
	// that is a site of its own, the rule an item's 3-2-1 goes by, so the
	// dashboard does not claim there is no copy off the premises.
	OffPremisesCovered bool  `json:"offPremisesCovered"`
	OffsiteImmutable   bool  `json:"offsiteImmutable"`
	LastTamperAt       int64 `json:"lastTamperAt"`
	LastTamperOK       bool  `json:"lastTamperOK"`
	LastReplicationAt  int64 `json:"lastReplicationAt"`
	LastReplicationOK  bool  `json:"lastReplicationOK"`
	LastDRDrillAt      int64 `json:"lastDrDrillAt"`
	LastDRDrillOK      bool  `json:"lastDrDrillOK"`
	// LastDRDrillItem and LastDRDrillSnapshot name what that drill restored.
	LastDRDrillItem     string `json:"lastDrDrillItem"`
	LastDRDrillSnapshot string `json:"lastDrDrillSnapshot"`
	// LastOffsiteSubsetAt / LastOffsiteSubsetOK stamp the latest OFF-SITE SUBSET
	// drill (`restic check --read-data-subset` against the off-site repo) — the
	// cheaper integrity check every domain (including VMs, since v8.0.0) can run
	// alongside the real DR sandbox-restore drill. They drive the dashboard's
	// "off-site verified" badge (#63), independent of the DR fields above.
	LastOffsiteSubsetAt int64 `json:"lastOffsiteSubsetAt"`
	LastOffsiteSubsetOK bool  `json:"lastOffsiteSubsetOK"`
	// OffsiteDrillScheduled is true only when the scheduler actually runs an
	// off-site DR drill for this domain: drills and off-site drills on, a domain
	// the DR drill covers, and an off-site target in use. When false but the
	// domain has an off-site repo, the dashboard shows a muted "manual only" pill
	// instead of a red drFailed (#37).
	OffsiteDrillScheduled bool   `json:"offsiteDrillScheduled"`
	Protection            string `json:"protection"` // "" (disabled) | "red" | "amber" | "green"

	// Per-check states derived from the SAME inputs Protection aggregates (see
	// protectionChecks), so the dashboard card can render each checklist row as a
	// pure function of the backend and never contradict the chip. EncryptionOn and
	// PruneStrategySet are the two config-level facts the card also renders, moved
	// server-side so the card needs no separate /api/settings round-trip.
	TamperState      string `json:"tamperState"`      // "" | "never" | "failed" | "stale" | "ok"
	ReplicationState string `json:"replicationState"` // "" | "never" | "overdue" | "ok" | "paused"
	DrillState       string `json:"drillState"`       // "" | "never" | "failed" | "overdue" | "ok"
	EncryptionOn     bool   `json:"encryptionOn"`     // repo encryption is enabled
	PruneStrategySet bool   `json:"pruneStrategySet"` // a prune rule applies, off-site or to the own folder
	// TamperOff says the scheduled check of delete protection is switched
	// off, so an unproven claim stays unproven until it is tested by hand.
	TamperOff bool `json:"tamperOff,omitempty"`
	// DeleteRiskAccepted says every copy of the section that has no delete
	// protection goes to a storage location where the user accepted that. It
	// changes how the dashboard words the gap, never what is protected.
	DeleteRiskAccepted bool `json:"deleteRiskAccepted,omitempty"`
	// NoOffsiteByChoice says the section has no copy off the premises because
	// the user keeps every backup here and no section copies off-site.
	NoOffsiteByChoice bool `json:"noOffsiteByChoice,omitempty"`
	// ReplicaState is the ZFS replica line of the scorecard: "" with no item
	// replicating, "ok", "stale" or "failed".
	ReplicaState string `json:"replicaState,omitempty"`
	// ReplicasEveryItem says every enabled ZFS item replicates, so the
	// replicas are the whole of the domain's copy away from here.
	ReplicasEveryItem bool `json:"replicasEveryItem,omitempty"`
	// EntrySchedules says the section runs on its entries' own schedules,
	// with no cadence of its own or from the full backup.
	EntrySchedules bool `json:"entrySchedules,omitempty"`
}

// rpoStatus is the pure status decision from the inputs, so it can be unit-tested
// exhaustively without a store. scheduled is true when the domain is enabled AND
// has an RPO expectation (periodSeconds > 0):
//
//   - "off"     scheduled is false (disabled / no schedule / unparseable period)
//   - "never"   scheduled but no successful backup yet (lastSuccess == 0)
//   - "overdue" age > period*2
//   - "warn"    age > period   (and <= period*2)
//   - "ok"      otherwise
func rpoStatus(nowUnix, lastSuccess, periodSeconds int64, scheduled bool) string {
	if !scheduled || periodSeconds <= 0 {
		return "off"
	}
	if lastSuccess <= 0 {
		return "never"
	}
	age := nowUnix - lastSuccess
	switch {
	case age > periodSeconds*2:
		return "overdue"
	case age > periodSeconds:
		return "warn"
	default:
		return "ok"
	}
}

// cadencePeriodSeconds parses a cadence string to its expected period in seconds,
// returning 0 for an empty or unparseable cadence (i.e. "no expectation").
func cadencePeriodSeconds(cadence string) int64 {
	if strings.TrimSpace(cadence) == "" {
		return 0
	}
	cad, err := schedule.ParseCadence(cadence)
	if err != nil {
		return 0
	}
	return cad.PeriodSeconds()
}

// domainCoverage returns a domain's RPO window in seconds and, when the full
// backup covers it, that pass's cadence. A domain with a cadence of its own
// leaves the scheduled pass, so its own cadence is the window.
func domainCoverage(ownCadence, everythingCadence string) (period int64, coveredBy string) {
	if own := cadencePeriodSeconds(ownCadence); own > 0 {
		return own, ""
	}
	if every := cadencePeriodSeconds(everythingCadence); every > 0 {
		return every, strings.TrimSpace(everythingCadence)
	}
	return 0, ""
}

// sectionEntry is one entry of a section as its schedule sees it, with when the
// entry was set up.
type sectionEntry struct {
	id, name string
	schedule schedule.EffectiveSchedule
	since    int64
}

// sectionEntries reads the entries of a domain. The bool is false for flash and
// the self-backup, which have none, and when they cannot be read.
func (s *Service) sectionEntries(domain string, settings store.Settings) ([]sectionEntry, bool) {
	var entries []sectionEntry
	var err error
	switch domain {
	case "containers":
		var ts []store.Target
		ts, err = s.store.ListTargets()
		for _, t := range ts {
			entries = append(entries, sectionEntry{t.ID, t.ContainerName, schedule.EffectiveContainerSchedule(t, settings), t.CreatedAt})
		}
	case "vms":
		var vs []store.VMTarget
		vs, err = s.store.ListVMTargets()
		for _, v := range vs {
			entries = append(entries, sectionEntry{v.ID, v.Name, schedule.EffectiveVMSchedule(v, settings), v.CreatedAt})
		}
	case "files":
		var sets []store.FileSet
		sets, err = s.store.ListFileSets()
		for _, set := range sets {
			entries = append(entries, sectionEntry{set.ID, set.Name, schedule.EffectiveFileSetSchedule(set, settings), set.CreatedAt})
		}
	case zfsDomain:
		var ds []store.ZFSDataset
		ds, err = s.store.ListZFSDatasets()
		for _, d := range ds {
			entries = append(entries, sectionEntry{d.ID, d.Dataset, schedule.EffectiveZFSDatasetSchedule(d, settings), d.CreatedAt})
		}
	default:
		return nil, false
	}
	if err != nil {
		log.Printf("api: status %s: the entries could not be read, so only the section's cadence counts: %v", domain, err) //nolint:gosec // G706: domain is a fixed literal
		return nil, false
	}
	return entries, true
}

// domainWindow is domainCoverage for a domain whose entries may run on
// schedules of their own. Where every scheduled entry has its own plan, the
// shortest of those is the window, whatever cadence the section or the full
// backup has, since their runs find nothing to do there. A section backed up only
// by per-item schedules still turns overdue when its backups stop. A section
// without an entry that any schedule backs up has no window, since a scheduled
// run finds nothing to do there and no recovery point can fall behind.
func (s *Service) domainWindow(domain, ownCadence string, settings store.Settings) (period int64, coveredBy string) {
	entries, listed := s.sectionEntries(domain, settings)
	// An entry every run skips, since its container is gone, has nothing to fall
	// behind on.
	stamps, stampErr := s.store.LatestBackupsByTarget()
	if stampErr != nil {
		log.Printf("api: status %s: the entries' last backups could not be read: %v", domain, stampErr) //nolint:gosec // G706: domain is a fixed literal
	}
	scheduled := slices.ContainsFunc(entries, func(e sectionEntry) bool {
		return e.schedule.Kind != schedule.EffectiveNone && stamps[e.id].LastRunStatus != statusSkipped
	})
	if listed && !scheduled {
		return 0, ""
	}
	reached := !listed || slices.ContainsFunc(entries, func(e sectionEntry) bool {
		return e.schedule.Kind == schedule.EffectiveDomain || e.schedule.Kind == schedule.EffectiveEverything
	})
	if reached {
		if period, coveredBy = domainCoverage(ownCadence, settings.EverythingSchedule); period > 0 {
			return period, coveredBy
		}
	}
	for _, e := range entries {
		if p := cadencePeriodSeconds(e.schedule.Spec); e.schedule.Kind == schedule.EffectiveOwn && p > 0 && (period == 0 || p < period) {
			period = p
		}
	}
	return period, ""
}

// scheduledSince is when a section first had something to back up: its oldest
// entry on a schedule, or the start of this database for flash and the
// self-backup, and not before its plan last changed. It falls back to now, so a
// failed read never turns a section red.
func (s *Service) scheduledSince(domain string, settings store.Settings, now int64) int64 {
	changed, err := s.store.SectionPlanChangedAt(domain)
	if err != nil {
		log.Printf("api: status %s: when its plan changed could not be read: %v", domain, err) //nolint:gosec // G706: domain is a fixed literal
		return now
	}
	if entries, listed := s.sectionEntries(domain, settings); listed {
		since := now
		for _, e := range entries {
			if e.schedule.Kind != schedule.EffectiveNone && e.since < since {
				since = e.since
			}
		}
		return max(since, changed)
	}
	born, err := s.store.DatabaseBornAt()
	if err != nil {
		log.Printf("api: status %s: when this database started could not be read: %v", domain, err) //nolint:gosec // G706: domain is a fixed literal
		return now
	}
	return max(born.Unix(), changed)
}

// NoteSectionPlans records when each section's plan last changed. It runs at
// the start and after every save that can change one, so a plan set by any route
// has its first run to wait for.
func (s *Service) NoteSectionPlans() {
	settings, err := s.store.GetSettings()
	if err != nil {
		log.Printf("api: status: read settings to note the plans: %v", err)
		return
	}
	now := time.Now().Unix()
	for _, d := range s.statusDomains(settings) {
		if err := s.store.NoteSectionPlan(d.name, s.sectionPlanSignature(d, settings), now); err != nil {
			log.Printf("api: status %s: %v", d.name, err) //nolint:gosec // G706: domain is a fixed literal
		}
	}
}

// sectionPlanSignature is what a section's plan comes down to: the kinds of
// schedule that reach its entries. An entry added under a plan the section has
// already does not change it.
func (s *Service) sectionPlanSignature(d statusDomain, settings store.Settings) string {
	entries, listed := s.sectionEntries(d.name, settings)
	if !listed {
		period, _ := domainCoverage(d.schedule, settings.EverythingSchedule)
		if !d.enabled || period == 0 {
			return "off"
		}
		return strconv.FormatInt(period, 10)
	}
	var plans []string
	for _, e := range entries {
		if e.schedule.Kind != schedule.EffectiveNone {
			plans = append(plans, e.schedule.Kind+" "+e.schedule.Spec)
		}
	}
	slices.Sort(plans)
	return strings.Join(slices.Compact(plans), "; ")
}

// sectionVerdict is how a section's backups stand: the status, and the last
// success and the period behind it. Stale names the entry that decided it when
// that is not the section's newest backup.
type sectionVerdict struct {
	status       string
	last, period int64
	stale        string
}

// judgeSection decides the status of a section whose newest backup is newest. An
// entry that fell behind or never got its backup decides, so one that stopped is
// not hidden by a neighbour that runs. An entry whose container is gone is skipped
// by every run and has nothing to catch up on. ZFS keeps the section's figure:
// its items can be protected by a replica alone, which is no backup run.
func (s *Service) judgeSection(d statusDomain, settings store.Settings, now, newest, period int64) sectionVerdict {
	scheduled := d.enabled && period > 0
	v := sectionVerdict{last: newest, period: period}
	if d.name != zfsDomain && scheduled {
		if name, last, p, found := s.mostBehindEntry(d.name, settings, now); found {
			v.last, v.period, v.stale = last, p, name
		}
	}
	v.status = s.sectionStatus(d.name, settings, now, v.last, v.period, scheduled)
	return v
}

// mostBehindEntry is the scheduled entry furthest past its own period, if any is.
func (s *Service) mostBehindEntry(domain string, settings store.Settings, now int64) (name string, last, period int64, found bool) {
	entries, listed := s.sectionEntries(domain, settings)
	if !listed {
		return "", 0, 0, false
	}
	stamps, err := s.store.LatestBackupsByTarget()
	if err != nil {
		log.Printf("api: status %s: the entries' last backups could not be read, so the section's newest counts: %v", domain, err) //nolint:gosec // G706: domain is a fixed literal
		return "", 0, 0, false
	}
	changed, err := s.store.SectionPlanChangedAt(domain)
	if err != nil {
		log.Printf("api: status %s: when its plan changed could not be read: %v", domain, err) //nolint:gosec // G706: domain is a fixed literal
		return "", 0, 0, false
	}
	var worst float64
	for _, e := range entries {
		p := cadencePeriodSeconds(e.schedule.Spec)
		stamp := stamps[e.id]
		if e.schedule.Kind == schedule.EffectiveNone || p == 0 || stamp.LastRunStatus == statusSkipped {
			continue
		}
		base := stamp.LastSuccessAt
		if base == 0 {
			base = max(e.since, changed)
		}
		if behind := float64(now-base) / float64(p); behind > 1 && behind > worst {
			worst, name, last, period, found = behind, e.name, stamp.LastSuccessAt, p, true
		}
	}
	return name, last, period, found
}

// sectionStatus is rpoStatus for a section's backups. A section without one
// stays "never" until its first scheduled run has had its chance, which one
// period after it was set up it has, and then reads "overdue" like a section
// whose backups stopped. A first backup under way holds that back.
func (s *Service) sectionStatus(domain string, settings store.Settings, now, lastSuccess, period int64, scheduled bool) string {
	status := rpoStatus(now, lastSuccess, period, scheduled)
	if status != "never" || now <= s.scheduledSince(domain, settings, now)+period {
		return status
	}
	if _, busy := s.domainBusy(domain); busy {
		return status
	}
	return "overdue"
}

// protInputs carries the facts protectionLevel aggregates, so the decision is a
// pure function of its inputs (unit-testable without a store) and mirrors
// rpoStatus's shape.
type protInputs struct {
	enabled           bool
	offsiteConfigured bool
	offsiteImmutable  bool
	hadTamper         bool
	lastTamperOK      bool
	lastTamperAt      int64
	tamperPeriod      int64 // seconds; 0 = no/invalid tamper schedule
	lastReplicationAt int64 // last SUCCESSFUL replication (currency source)
	copySince         int64 // when the oldest target with no successful copy was set up; 0 = unknown
	copyFailed        bool  // the newest replication attempt failed
	offsitePeriod     int64 // seconds; 0 = replication coupled to each backup (no own schedule)
	lastBackupAt      int64 // last SUCCESSFUL backup (coupled-replication currency basis)
	backupPeriod      int64 // seconds; the domain's backup RPO period (coupled-grace basis)
	lastDRDrillAt     int64
	lastDRDrillOK     bool             // outcome of the latest DR drill (only meaningful when lastDRDrillAt != 0)
	drillPeriod       int64            // seconds; 0 = no drill schedule
	paused            bool             // replication waits for the placement default to be confirmed
	byTarget          bool             // copy rules decide per target; targets replaces the domain-wide pair above
	targets           []targetCurrency // the enabled targets items are copied to
	deleteGap         bool             // the off-site copy has no delete protection and nobody accepted that
	noOffsiteByChoice bool             // there is no off-site copy, and the user chose that
}

// replicationState decides the off-site replication currency (""/never/overdue/ok)
// from the SAME inputs protectionLevel and protectionChecks share, so the chip and
// the checklist row can never disagree.
//
//   - No off-site configured → "" (there is no replication to be current; the
//     missing-off-site case is handled as red by protectionLevel).
//   - Decoupled (offsitePeriod>0): the standard rpoStatus against the off-site's
//     own schedule, using the last SUCCESSFUL replication.
//   - Coupled (offsitePeriod==0, the default): replication rides each backup, so
//     the claim is "the last successful backup has a corresponding successful
//     off-site copy". It goes overdue only once the gap between the last backup and
//     the last successful replication exceeds a grace of 2× the backup period
//     (conservative: a backup replicating shortly after is fine). Amber, never red.
//   - A copy that never succeeded reads "never" while it has its first chance. It
//     reads "overdue" once its attempt failed, or the last backup or the target has
//     waited beyond the grace. The target counts because daily backups renew the
//     last backup's stamp and would keep the copy from ever falling behind.
//
// A paused domain reports "paused". With copy rules each enabled target is judged
// by the items copied there, and the worst of them counts; a target no item is
// copied to has no claim to make.
func replicationState(now int64, in protInputs) string {
	if !in.offsiteConfigured {
		return ""
	}
	if in.paused {
		return "paused"
	}
	if !in.byTarget {
		return targetReplicationState(now, in, in.lastBackupAt, in.lastReplicationAt, in.copySince)
	}
	worst := ""
	for _, t := range in.targets {
		if st := targetReplicationState(now, in, t.lastBackupAt, t.lastReplicationAt, t.since); replicationRank(st) > replicationRank(worst) {
			worst = st
		}
	}
	return worst
}

// targetReplicationState is the currency of one target, or of the domain as a
// whole, from the last successful backup, the last successful copy and when the
// target was set up (0 when that is not known).
func targetReplicationState(now int64, in protInputs, lastBackupAt, lastReplicationAt, since int64) string {
	neverCopied := func(grace int64) string {
		if in.copyFailed || (since > 0 && now-since > grace) || (lastBackupAt > 0 && now-lastBackupAt > grace) {
			return "overdue"
		}
		return "never"
	}
	if in.offsitePeriod > 0 {
		switch rpoStatus(now, lastReplicationAt, in.offsitePeriod, true) {
		case "overdue":
			return "overdue"
		case "never":
			return neverCopied(in.offsitePeriod * 2)
		default:
			return "ok"
		}
	}
	// Coupled path: only meaningful once a backup exists and there is an RPO basis.
	if lastBackupAt == 0 || in.backupPeriod <= 0 {
		return ""
	}
	grace := in.backupPeriod * 2
	if lastReplicationAt == 0 {
		return neverCopied(grace)
	}
	if lastReplicationAt < lastBackupAt && lastBackupAt-lastReplicationAt > grace {
		return "overdue"
	}
	return "ok"
}

// replicationRank orders the states from nothing to claim up to overdue.
func replicationRank(state string) int {
	switch state {
	case "overdue":
		return 3
	case "never":
		return 2
	case "ok":
		return 1
	}
	return 0
}

// protectionLevel aggregates a domain's ransomware-protection posture into a
// red/amber/green chip. The far side enforces immutability, so this NEVER goes
// green on configuration claims alone:
//
//   - ""    the domain is disabled — the dashboard shows nothing for it.
//   - red   the domain is enabled but has no off-site copy at all; OR the off-site
//     is flagged immutable yet the append-only guarantee is disproven or
//     unproven by a check that runs: the last tamper test failed, is stale
//     (older than 2× its schedule period), or never ran although it is
//     scheduled.
//   - amber protection exists but a scheduled time-check is overdue by the SAME
//     period-doubling rule backups use (rpoStatus "overdue"): the off-site
//     replication (only when a decoupled off-site schedule is set) or the
//     off-site DR drill (only when a drill schedule is set); OR the latest
//     scheduled DR drill FAILED — a failed restorability proof is a real posture
//     concern, so the chip can't read green over the red "failed" drill row, but
//     it stays amber (not full red) because other protections may still be fine.
//     Amber as well: the append-only claim was never tested while its check is
//     switched off, or the copy has no delete protection and nobody accepted it.
//   - green otherwise.
//
// The chip follows the dashboard's delete protection row: a copy the user
// accepted without delete protection counts like one that has it, so the
// remaining checks decide. It follows the off-site row the same way: a domain
// kept on the premises by choice is not red for the copy it lacks.
func protectionLevel(now int64, in protInputs) string {
	if !in.enabled {
		return "" // disabled domains carry no protection posture
	}
	if !in.offsiteConfigured && !in.noOffsiteByChoice {
		return "red" // enabled with no off-site copy and no choice to keep it here
	}
	if in.offsiteImmutable {
		tamperStale := in.tamperPeriod > 0 && now-in.lastTamperAt > in.tamperPeriod*2
		if (in.hadTamper && !in.lastTamperOK) || tamperStale || (!in.hadTamper && in.tamperPeriod > 0) {
			return "red" // an append-only claim we cannot currently PROVE
		}
	}
	// An append-only claim no check looks at, and a copy anyone can delete that
	// nobody accepted, are gaps the user can close, not proven losses.
	if (in.offsiteImmutable && !in.hadTamper) || in.deleteGap {
		return "amber"
	}
	// Replication currency: overdue is amber. Decoupled off-sites use their own
	// schedule; coupled (default) off-sites are checked against the last backup with
	// a conservative grace (see replicationState) so off-site health is no longer
	// invisible in the config most users run.
	// A paused replication copies nothing at all, which is amber as well.
	if st := replicationState(now, in); st == "overdue" || st == "paused" || (st == "never" && in.lastBackupAt > 0) {
		return "amber"
	}
	// A recorded DR drill that FAILED downgrades the chip to amber (never green over
	// a red row). This mirrors protectionChecks' "failed" branch EXACTLY (same guard:
	// a drill schedule is set AND the latest recorded drill failed), so the chip and
	// the scorecard row can never disagree on a failed drill.
	if in.drillPeriod > 0 && in.lastDRDrillAt != 0 && !in.lastDRDrillOK {
		return "amber"
	}
	if rpoStatus(now, in.lastDRDrillAt, in.drillPeriod, in.drillPeriod > 0) == "overdue" {
		return "amber"
	}
	return "green"
}

// protChecks is the per-check state the ransomware scorecard renders. Tamper and
// Replication are derived from the SAME protInputs protectionLevel aggregates, so
// those rows can never contradict the chip. Drill additionally honors the latest
// DR drill's OUTCOME (a failed drill reads "failed"/red) to agree with the
// dedicated off-site "proven restorable" pill; protectionLevel downgrades that
// same failed-drill case to amber, so a red "failed" Drill row coincides with an
// (at least) amber chip — never a green one. An empty state ("") means the check
// makes no claim (and so is rendered muted, not as a failure).
type protChecks struct {
	Tamper      string // "" | "never" | "failed" | "stale" | "ok"
	Replication string // "" | "never" | "overdue" | "ok" | "paused"
	Drill       string // "" | "never" | "failed" | "overdue" | "ok"
}

// protectionChecks mirrors protectionLevel for Tamper and Replication, and layers
// the DR-drill OUTCOME on top of currency for Drill:
//
//   - Tamper ∈ {never,failed,stale} is precisely the immutable branch that turns
//     the chip red, except "never" while the check is off, which is amber; a
//     non-immutable off-site makes no append-only claim → "".
//   - Replication "overdue" is precisely the amber branch (rpoStatus "overdue",
//     the same period-doubling rule). "never"/"ok" stay non-amber so they match a
//     green chip.
//   - Drill mirrors that currency (never/overdue/ok) for a PASSED drill, but a
//     recorded DR drill that FAILED reads "failed" (red) regardless of recency, so
//     the row agrees with the off-site "proven restorable" pill (lastDRDrillOK).
//     protectionLevel downgrades this same failed-drill case to amber, so the red
//     row coincides with an (at least) amber chip — never a green one.
//
// Replication still does NOT surface a red "replication failed": nothing else
// consumes lastReplicationOK, so only its currency is mirrored.
func protectionChecks(now int64, in protInputs) protChecks {
	var c protChecks

	// Tamper (append-only) — only an immutable off-site makes an append-only claim.
	switch {
	case !in.offsiteImmutable:
		c.Tamper = ""
	case !in.hadTamper:
		c.Tamper = "never"
	case !in.lastTamperOK:
		c.Tamper = "failed"
	case in.tamperPeriod > 0 && now-in.lastTamperAt > in.tamperPeriod*2:
		c.Tamper = "stale"
	default:
		c.Tamper = "ok"
	}

	// Replication currency — decoupled off-sites use their own schedule; coupled
	// (default) off-sites are checked against the last backup with a grace (see
	// replicationState). "" when there is nothing to claim yet.
	c.Replication = replicationState(now, in)

	// DR drill outcome + currency — only when a drill schedule is set. A recorded
	// DR drill that FAILED reads "failed" (a red row) regardless of recency, so the
	// row can't go green-by-currency while the off-site "proven restorable" pill
	// (lastDRDrillOK) reads red. "never" stays for no drill yet; a PASSED drill keeps
	// the overdue/ok currency logic.
	if in.drillPeriod > 0 {
		switch {
		case in.lastDRDrillAt != 0 && !in.lastDRDrillOK:
			c.Drill = "failed"
		default:
			switch rpoStatus(now, in.lastDRDrillAt, in.drillPeriod, true) {
			case "overdue":
				c.Drill = "overdue"
			case "never":
				c.Drill = "never"
			default:
				c.Drill = "ok"
			}
		}
	}

	return c
}

// DomainStatus returns the RPO (protection) status of each domain (containers,
// vms, flash, config, files): whether its backups are current relative to its
// schedule. The enabled flag + cadence come from Settings; the last successful
// backup time comes from the store's per-domain helpers.
func (s *Service) DomainStatus() ([]DomainStatusEntry, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, fmt.Errorf("read settings: %w", err)
	}
	return s.domainStatusFrom(settings)
}

// statusDomain is one domain of the dashboard's protection status, which the
// overdue watchdog judges from the same figures.
type statusDomain struct {
	name     string
	enabled  bool
	schedule string
	lastFn   func() (time.Time, error)
}

func (s *Service) statusDomains(settings store.Settings) []statusDomain {
	return []statusDomain{
		{"containers", settings.ContainersEnabled, settings.ContainersSchedule, s.store.LastSuccessfulContainerBackup},
		{"vms", settings.VMsEnabled, settings.VMsSchedule, s.store.LastSuccessfulVMBackup},
		{"flash", settings.FlashEnabled, settings.FlashSchedule, s.store.LastSuccessfulFlashBackup},
		{"config", settings.ConfigEnabled, settings.ConfigSchedule, s.store.LastSuccessfulConfigBackup},
		{"files", settings.FilesEnabled, settings.FilesSchedule, s.store.LastSuccessfulFilesBackup},
		{zfsDomain, settings.ZFSEnabled, settings.ZFSSchedule, s.lastZFSProtected},
	}
}

// lastDomainSuccess is when d last had a successful backup in unix seconds, 0
// for never.
func (s *Service) lastDomainSuccess(d statusDomain) (int64, error) {
	last, err := d.lastFn()
	if err != nil || last.IsZero() {
		return 0, err
	}
	return last.Unix(), nil
}

// domainStatusFrom is DomainStatus for a caller that already holds the settings
// row. Both status endpoints do: /api/status also serves the "Backup Everything"
// cadence from it, and /api/fleet/status has it from the token gate. Settings is
// an ~80-column row and nothing caches it, so handing it in saves each of them a
// second full read of the same row.
func (s *Service) domainStatusFrom(settings store.Settings) ([]DomainStatusEntry, error) {
	now := time.Now().Unix()
	domains := s.statusDomains(settings)

	startTests, err := s.store.LatestStartTests()
	if err != nil {
		return nil, fmt.Errorf("start tests: %w", err)
	}
	var lastStartTest *store.StartTest
	for _, t := range startTests {
		if lastStartTest == nil || t.At > lastStartTest.At {
			lastStartTest = &t
		}
	}

	// The choice to keep every backup on the premises ends with the first
	// section that copies off-site, which the settings page shows by hiding it.
	byChoice := settings.NoOffsiteByChoice && !slices.ContainsFunc(domains, func(d statusDomain) bool {
		return s.offsiteRepoFor(d.name, settings) != ""
	})

	out := make([]DomainStatusEntry, 0, len(domains))
	for _, d := range domains {
		lastUnix, lErr := s.lastDomainSuccess(d)
		if lErr != nil {
			return nil, fmt.Errorf("domain %s last-success: %w", d.name, lErr)
		}

		// A period is only meaningful for an enabled domain that something
		// backs up on a cadence: its own, the Backup Everything pass or its
		// entries' own schedules (see domainWindow). An unparseable cadence
		// collapses to period 0, which reads "off".
		period, coveredBy := s.domainWindow(d.name, d.schedule, settings)
		scheduled := d.enabled && period > 0
		verdict := s.judgeSection(d, settings, now, lastUnix, period)
		sectionPeriod, _ := domainCoverage(d.schedule, settings.EverythingSchedule)
		entrySchedules := scheduled && sectionPeriod == 0

		// The latest LOCAL restore-verification drill drives the "last verified
		// restorable" badge. Best-effort: a read error leaves the badge at "never"
		// (0 / false) rather than failing the whole status query.
		var lastVerified int64
		var lastVerifiedOK bool
		var verifiedDetail string
		if drill, found, dErr := s.store.LatestRestoreDrill(d.name, "local"); dErr == nil && found {
			lastVerified = drill.At
			lastVerifiedOK = drill.OK
			verifiedDetail = drill.Detail
		}

		// Ransomware-protection scorecard facts. All reads are best-effort: a store
		// error leaves the relevant fact at its zero value (a missing check), which
		// the aggregate then treats conservatively rather than failing the query.
		offsiteConfigured := s.offsiteRepoFor(d.name, settings) != ""
		var offPremisesCovered bool
		if validPlacementDomain(d.name) {
			copied, covered, cErr := s.placementCoverage(settings, d.name)
			if cErr != nil {
				log.Printf("api: status %s: placement could not be read, off-site stays as configured: %v", d.name, cErr) //nolint:gosec // G706: domain is a fixed literal
			} else {
				offsiteConfigured = offsiteConfigured && copied
				offPremisesCovered = covered
			}
		} else if offsiteConfigured {
			offPremisesCovered = s.copiesOffPremises(settings, d.name)
		}
		// The append-only claim and its proof come from the same targets: a
		// second copy that never claimed append-only has no verdict to give.
		claims := s.appendOnlyTargets(d.name, settings)
		offsiteImmutable := len(claims) > 0
		hadTamper, lastTamperOK, lastTamperAt := s.aggregateTamper(d.name, claims)
		// Currency uses the last SUCCESSFUL replication (mirrors backups' last-SUCCESS):
		// a perpetually-failing replication then reads as stale → overdue → amber,
		// rather than staying fresh off a failed attempt's timestamp. Aggregated
		// worst-of (the OLDEST successful copy across destinations); byte-identical to
		// LatestSuccessfulOffsiteRun(domain) for N=1.
		lastReplicationAt, lastReplicationOK := s.aggregateReplicationCurrency(d.name)
		var lastDRDrillAt int64
		var lastDRDrillOK bool
		var drDetail, drItem, drSnapshot string
		if dr, found, drErr := s.store.LatestRestoreDrillKind(d.name, "offsite", "dr"); drErr == nil && found {
			lastDRDrillAt = dr.At
			lastDRDrillOK = dr.OK
			drDetail, drItem, drSnapshot = dr.Detail, dr.Item, dr.SnapshotID
		}
		// The latest OFF-SITE SUBSET drill (integrity check against the off-site
		// repo) drives the dashboard's "off-site verified" badge (#63). It is the
		// only off-site drill available for VMs (DR restores are refused for them),
		// so it is read for every domain. Best-effort like the reads above.
		var lastOffsiteSubsetAt int64
		var lastOffsiteSubsetOK bool
		if sub, found, subErr := s.store.LatestRestoreDrillKind(d.name, "offsite", "subset"); subErr == nil && found {
			lastOffsiteSubsetAt = sub.At
			lastOffsiteSubsetOK = sub.OK
		}

		// The DR-drill currency only has a claim when the scheduler actually runs
		// off-site DR drills (DrillsEnabled AND OffsiteDrillsEnabled); otherwise a
		// stale lastDRDrillAt must not read overdue. Opting out of the scheduled
		// off-site DR drill (#37) thus reuses the proven global-drills-off neutral
		// path: drillPeriod stays 0, so DrillState is "" (muted) and protectionLevel
		// ignores DR (both its DR branches are drillPeriod>0-guarded).
		// The scheduler drills only a domain it covers that has an off-site
		// target in use, so config and a ZFS domain copied by replicas alone
		// keep the neutral path too.
		drScheduled := settings.DrillsEnabled && settings.OffsiteDrillsEnabled && d.enabled &&
			slices.Contains(schedule.DRDrillDomains, d.name) && s.offsiteRepoFor(d.name, settings) != ""
		var drillPeriod int64
		if drScheduled {
			drillPeriod = cadencePeriodSeconds(settings.DrillsSchedule)
		}

		in := protInputs{
			enabled:           d.enabled,
			offsiteConfigured: offsiteConfigured,
			offsiteImmutable:  offsiteImmutable,
			hadTamper:         hadTamper,
			lastTamperOK:      lastTamperOK,
			lastTamperAt:      lastTamperAt,
			tamperPeriod:      cadencePeriodSeconds(settings.TamperTestSchedule),
			lastReplicationAt: lastReplicationAt,
			copySince:         s.oldestUncopiedTarget(d.name),
			offsitePeriod:     cadencePeriodSeconds(s.offsiteScheduleFor(d.name, settings)),
			lastBackupAt:      lastUnix,
			backupPeriod:      period,
			lastDRDrillAt:     lastDRDrillAt,
			lastDRDrillOK:     lastDRDrillOK,
			drillPeriod:       drillPeriod,
		}
		if run, found, rErr := s.store.LatestOffsiteRun(d.name); rErr == nil && found {
			in.copyFailed = run.FinishedAt != 0 && !run.OK && !run.Deferred
		}
		in.paused, in.byTarget, in.targets = s.placementCurrency(settings, d.name)
		riskAccepted := s.deleteRiskAccepted(d.name, settings)
		in.deleteGap = offsiteConfigured && !offsiteImmutable && !riskAccepted
		// Without a restic off-site, current replicas of every ZFS item are the
		// domain's copy off the premises, and their age is its currency. They
		// are no restic repository, so OffsiteConfigured stays false: the off-site
		// check, unlock and trial restore have nothing to open there.
		var replicaState string
		var replicasEveryItem bool
		if d.name == zfsDomain {
			replicaState, replicasEveryItem = s.zfsReplicaDomainState(now, settings)
			if at, period, ok := s.zfsReplicaCoverage(now, settings); ok && !offsiteConfigured {
				offPremisesCovered = true
				lastReplicationAt, lastReplicationOK = at, true
				in.offsiteConfigured, in.lastReplicationAt, in.offsitePeriod = true, at, period
			}
		}
		in.noOffsiteByChoice = byChoice && !in.offsiteConfigured
		// protection (the chip) and checks (each row) are derived from the SAME
		// protInputs. Tamper/Replication rows mirror the chip's red/amber branches
		// exactly. The Drill row additionally honors the latest drill's OUTCOME (a
		// failed drill reads a red "failed"); to keep the chip from reading green over
		// that red row, protectionLevel downgrades a failed drill to amber under the
		// same guard — so no row can contradict the chip.
		protection := protectionLevel(now, in)
		checks := protectionChecks(now, in)
		// A backup that waits for its app is late by choice until its deadline.
		backupStatus := verdict.status
		if backupStatus == "overdue" && s.deferralHolds(d.name, verdict.stale, now) {
			backupStatus = "warn"
		}
		// The sentence on screen is about what fell behind, not its neighbour.
		shownSuccess := lastUnix
		if verdict.stale != "" {
			shownSuccess = verdict.last
		}

		// A prune rule is "set" when the far side prunes (immutable), a growth
		// budget is set, or a keep policy applies anywhere the section's backups
		// go: a copy, a direct repository or the own folder.
		pruneStrategySet := offsiteImmutableFor(d.name, settings) ||
			settings.OffsiteGrowthBudgetGB > 0 ||
			s.offsiteRetentionPolicy(settings, d.name).Any() ||
			s.retentionPolicy(settings, d.name).Any() ||
			s.domainHasRetention(settings, d.name) ||
			slices.ContainsFunc(s.offsiteReplicationTargets(d.name, settings), func(t store.OffsiteTarget) bool {
				return t.Immutable || targetOffsiteRetentionPolicy(t).Any()
			})

		out = append(out, DomainStatusEntry{
			Domain:                d.name,
			Enabled:               d.enabled,
			Schedule:              d.schedule,
			CoveredBy:             coveredBy,
			LastSuccess:           shownSuccess,
			PeriodSeconds:         period,
			Status:                backupStatus,
			StaleEntry:            verdict.stale,
			LastVerified:          lastVerified,
			LastVerifiedOK:        lastVerifiedOK,
			VerifiedDetail:        verifiedDetail,
			OffsiteConfigured:     offsiteConfigured,
			OffPremisesCovered:    offPremisesCovered,
			OffsiteImmutable:      offsiteImmutable,
			LastTamperAt:          lastTamperAt,
			LastTamperOK:          lastTamperOK,
			LastReplicationAt:     lastReplicationAt,
			LastReplicationOK:     lastReplicationOK,
			LastDRDrillAt:         lastDRDrillAt,
			LastDRDrillOK:         lastDRDrillOK,
			LastDRDrillItem:       drItem,
			LastDRDrillSnapshot:   drSnapshot,
			LastOffsiteSubsetAt:   lastOffsiteSubsetAt,
			LastOffsiteSubsetOK:   lastOffsiteSubsetOK,
			OffsiteDrillScheduled: drScheduled && offsiteConfigured,
			DrillDetail:           drDetail,
			Protection:            protection,
			TamperState:           checks.Tamper,
			TamperOff:             in.tamperPeriod == 0,
			DeleteRiskAccepted:    riskAccepted,
			NoOffsiteByChoice:     in.noOffsiteByChoice,
			ReplicationState:      checks.Replication,
			DrillState:            checks.Drill,
			EncryptionOn:          settings.EncryptionEnabled,
			PruneStrategySet:      pruneStrategySet,
			ReplicaState:          replicaState,
			ReplicasEveryItem:     replicasEveryItem,
			EntrySchedules:        entrySchedules,
		})
		if d.name == "containers" {
			out[len(out)-1].LastStartTest = lastStartTest
		}
	}
	return out, nil
}

// DayStat is the per-domain backup outcome count for a single calendar day.
type DayStat struct {
	OK     int `json:"ok"`
	Failed int `json:"failed"`
}

// HistoryDay is one calendar day's backup outcomes split by domain, for the
// dashboard's GitHub-contributions-style backup-health heatmap.
type HistoryDay struct {
	Date       string  `json:"date"` // local YYYY-MM-DD
	Containers DayStat `json:"containers"`
	VMs        DayStat `json:"vms"`
	Flash      DayStat `json:"flash"`
	Config     DayStat `json:"config"`
	Files      DayStat `json:"files"`
	ZFS        DayStat `json:"zfs"`
}

// runDomains is the target_id → domain map ("container" | "vm" | "flash" |
// "config" | "files" | "zfs") used to attribute each run to its domain. It
// mirrors the same mapping handleRuns uses: container targets, VM targets,
// file sets, ZFS items and the singleton flash/config ids. Best-effort: an
// unknown id (for example a deleted target) maps to "" and is ignored by the
// bucketer.
func (s *Service) runDomains() map[string]string {
	domain := map[string]string{store.FlashTargetID: "flash", store.ConfigTargetID: "config"}
	if cts, err := s.store.ListTargets(); err == nil {
		for _, t := range cts {
			domain[t.ID] = "container"
		}
	}
	if vts, err := s.store.ListVMTargets(); err == nil {
		for _, t := range vts {
			domain[t.ID] = "vm"
		}
	}
	if fss, err := s.store.ListFileSets(); err == nil {
		for _, fs := range fss {
			domain[fs.ID] = "files"
		}
	}
	if ds, err := s.store.ListZFSDatasets(); err == nil {
		for _, d := range ds {
			domain[d.ID] = zfsDomain
		}
	}
	return domain
}

// bucketRunsByDay is the pure heatmap-bucketing core: it produces one HistoryDay
// for EVERY local calendar day in [startUnix, endUnix] (ascending), tallying
// each backup run's success/failed outcome into its domain via the target_id →
// domain map. Days with no runs come back with zeros so the frontend gets a
// contiguous grid. Non-backup kinds and "running" runs are ignored, as are runs
// whose target maps to no known domain. Kept free of the store/clock so it can
// be unit-tested directly.
func bucketRunsByDay(runs []store.Run, domain map[string]string, startUnix, endUnix int64) []HistoryDay {
	// Map each local day to its index in the output grid. Indices stay valid even
	// as the slice grows (unlike pointers into a slice that append may reallocate).
	idx := map[string]int{}
	start := time.Unix(startUnix, 0).Local()
	end := time.Unix(endUnix, 0).Local()
	startDay := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, start.Location())
	endDay := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, end.Location())

	out := make([]HistoryDay, 0)
	for d := startDay; !d.After(endDay); d = d.AddDate(0, 0, 1) {
		date := d.Format("2006-01-02")
		idx[date] = len(out)
		out = append(out, HistoryDay{Date: date})
	}

	for _, run := range runs {
		if run.Kind != "backup" {
			continue
		}
		dom := domain[run.TargetID]
		if dom == "" {
			continue // unknown / deleted target
		}
		date := time.Unix(run.StartedAt, 0).Local().Format("2006-01-02")
		i, ok := idx[date]
		if !ok {
			continue // outside the window (defensive — query already bounds it)
		}
		var stat *DayStat
		switch dom {
		case "container":
			stat = &out[i].Containers
		case "vm":
			stat = &out[i].VMs
		case "flash":
			stat = &out[i].Flash
		case "config":
			stat = &out[i].Config
		case "files":
			stat = &out[i].Files
		case zfsDomain:
			stat = &out[i].ZFS
		default:
			continue
		}
		switch run.Status {
		case "success":
			stat.OK++
		case "failed":
			stat.Failed++
		}
	}
	return out
}

// BackupHistory returns one HistoryDay per calendar day in the last `days` days
// (ascending, including empty days with zeros) for the dashboard heatmap. days
// is capped at 366. Runs are bucketed by local calendar day and by domain.
func (s *Service) BackupHistory(days int) ([]HistoryDay, error) {
	if days < 1 {
		days = 1
	}
	if days > 366 {
		days = 366
	}
	now := time.Now()
	since := now.AddDate(0, 0, -(days - 1))
	// Widen the store query to the start of the earliest day so a run early on the
	// first day isn't missed by an intra-day cutoff; the bucketer bounds the grid.
	startUnix := time.Date(since.Year(), since.Month(), since.Day(), 0, 0, 0, 0, since.Location()).Unix()
	runs, err := s.store.RunsSince(startUnix)
	if err != nil {
		return nil, fmt.Errorf("read runs: %w", err)
	}
	return bucketRunsByDay(runs, s.runDomains(), startUnix, now.Unix()), nil
}

// repoStatsMinInterval is the minimum age of the latest sample before a backup
// re-collects repo stats. Stats (two restic stats passes over the whole repo)
// are expensive, so once a day is plenty for a size/dedup trend — a domain
// backed up many times an hour samples only once.
const repoStatsMinInterval = 20 * time.Hour

// CollectStats samples a domain's repository size for source ("local"/"offsite")
// and records it for the size/dedup trend. It is best-effort and idempotent: a
// missing or empty (zero-snapshot) repo records nothing and returns nil, so it
// never turns an otherwise-good backup into a failure. Any restic error IS
// returned so the (throttled) caller can log it.
func (s *Service) CollectStats(ctx context.Context, domain, source string) error {
	settings, repo, err := s.domainRepoSource(domain, source)
	if err != nil {
		return err
	}
	// No repo yet (local not initialised) → nothing to measure, not an error.
	if localRepoMissing(repo) {
		return nil
	}
	mode := s.repoModeFor(settings, domain, source, repo)
	snaps, err := s.engine.Snapshots(ctx, repo, mode)
	if err != nil {
		return err
	}
	if len(snaps) == 0 {
		return nil // empty repo — nothing to measure
	}
	raw, err := s.engine.Stats(ctx, repo, "raw-data", mode)
	if err != nil {
		return err
	}
	restoreSize, err := s.engine.Stats(ctx, repo, "restore-size", mode)
	if err != nil {
		return err
	}
	return s.store.AddRepoStat(store.RepoStat{
		Domain:      domain,
		Source:      source,
		At:          time.Now().Unix(),
		RawSize:     raw.TotalSize,
		RestoreSize: restoreSize.TotalSize,
		Snapshots:   int64(len(snaps)),
	})
}

// claimStatsRun takes the in-flight slot for domain+source, reporting false when
// someone else already holds it. See statsMu's own comment for why this is a set
// rather than a singleflight.
func (s *Service) claimStatsRun(key string) bool {
	s.statsMu.Lock()
	defer s.statsMu.Unlock()
	if s.statsRunning[key] {
		return false
	}
	if s.statsRunning == nil {
		s.statsRunning = map[string]bool{}
	}
	s.statsRunning[key] = true
	return true
}

// releaseStatsRun frees the slot. Deferred by every claimant, so a panic in a
// sampling goroutine cannot wedge sampling for the life of the process.
func (s *Service) releaseStatsRun(key string) {
	s.statsMu.Lock()
	delete(s.statsRunning, key)
	s.statsMu.Unlock()
}

// collectStatsGuarded runs one sample unless one is already running for this
// domain+source. The throttle is re-read AFTER the slot is taken, which is the
// half that is easy to leave out: a caller that missed the throttle, then waited
// on the mutex while the holder finished and wrote its row, would otherwise go on
// to re-measure a repo that had just been measured. Same lesson the exclusion
// assistant's singleflight learned the hard way.
func (s *Service) collectStatsGuarded(ctx context.Context, domain, source string) error {
	key := domain + "/" + source
	if !s.claimStatsRun(key) {
		return nil
	}
	defer s.releaseStatsRun(key)
	if s.statsSampledRecently(domain, source) {
		return nil
	}
	return s.CollectStats(ctx, domain, source)
}

// statsSampledRecently reports whether domain+source already has a sample younger
// than repoStatsMinInterval. A read error is NOT "recently sampled": sampling is
// best-effort and a broken read should not silently stop it forever.
func (s *Service) statsSampledRecently(domain, source string) bool {
	latest, found, err := s.store.LatestRepoStat(domain, source)
	if err != nil || !found {
		return false
	}
	return time.Since(time.Unix(latest.At, 0)) < repoStatsMinInterval
}

// RepoStats returns the recorded repo-size samples for a domain + source
// (ascending by time), a thin passthrough to the store.
func (s *Service) RepoStats(domain, source string, limit int) ([]store.RepoStat, error) {
	return s.store.ListRepoStats(domain, source, limit)
}

// maybeCollectStats samples a domain's local repo size after a successful
// backup, throttled to repoStatsMinInterval so frequent backups do not re-scan
// the repo each time. The sample runs in the background and its errors are only
// logged, so it never holds up or fails the backup. Call this on each domain's
// success path.
func (s *Service) maybeCollectStats(ctx context.Context, domain string) {
	if s.statsSampledRecently(domain, "local") {
		return // sampled recently enough
	}
	// Guarded inside, since the check above reads a row this work only writes
	// at the end and cannot see a sample in progress.
	s.sampleLater(ctx, domain, "local")
}

// sampleLater starts one guarded sample that outlives the request it came
// from, keeping its values. Only BombVault stopping ends it early, and
// WaitForSamples waits for it.
func (s *Service) sampleLater(ctx context.Context, domain, source string) {
	held, release := s.outlastRequest(ctx)
	s.samples.Go(func() {
		defer release()
		s.sampleInBackground(held, domain, source)
	})
}

// WaitForSamples returns once every sample started in the background has
// ended. They write to the store when they end, so the store has to stay open
// until then. BeginShutdown ends them early.
func (s *Service) WaitForSamples() {
	s.samples.Wait()
}

// statsLocalTimeout and statsRemoteTimeout bound one background size sample,
// so a wedged restic cannot leak a goroutine. Walking every snapshot across a
// network fetches the trees over that link, which takes far longer than on a
// local disk, and the walk takes no lock, so the longer bound holds up nothing.
var (
	statsLocalTimeout  = 5 * time.Minute
	statsRemoteTimeout = time.Hour
)

// statsTimeout is the bound for sampling domain+source: the remote one for an
// off-site copy and for a primary that lives on a remote backend.
func (s *Service) statsTimeout(domain, source string) time.Duration {
	if isOffsiteSource(source) {
		return statsRemoteTimeout
	}
	if _, repo, err := s.domainRepoSource(domain, source); err == nil && restic.IsRemoteRepo(repo) {
		return statsRemoteTimeout
	}
	return statsLocalTimeout
}

// sampleInBackground takes one guarded sample under its own bound, for callers
// that do not wait for it. A sample that runs out of time says nothing about
// the backups and nothing reads a missing sample as a fault, so it is logged as
// what happens next. One that BombVault stopping ends is not logged at all.
// Any other error is a failure.
func (s *Service) sampleInBackground(ctx context.Context, domain, source string) {
	limit := s.statsTimeout(domain, source)
	cctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	err := s.collectStatsGuarded(cctx, domain, source)
	switch {
	case err == nil:
	case ctx.Err() != nil:
	case errors.Is(err, context.DeadlineExceeded):
		log.Printf("api: stats: %s/%s: measuring the repository size took longer than %d minutes and was stopped; the next backup or off-site copy measures it again. Backups are not affected.", domain, source, int(limit.Minutes())) //nolint:gosec // G706: domain/source are fixed-whitelist values
	default:
		log.Printf("api: stats: %s/%s: collect failed (backups are not affected): %v", domain, source, err) //nolint:gosec // G706: domain/source are fixed-whitelist values
	}
}

// collectStatsAfterItem is the per-item success hook: it samples after a single
// backup, and does nothing when that backup is one item of a round.
//
// A round measures ONCE, at the end, next to the batched prune and the batched
// off-site copy — the same "part of a round" flag those two already key on, so
// there is one notion of it rather than a third. Measuring per item was both a
// pile of concurrent restic processes (see statsMu) and the wrong measurement:
// the size of a repo halfway through being written to, recorded N times a night
// into a series the Storage card plots as one point per day.
func (s *Service) collectStatsAfterItem(ctx context.Context, domain string) {
	if bulkReplicateSuppressed(ctx) {
		return
	}
	s.maybeCollectStats(ctx, domain)
}

// MaybeCollectStatsAfterBulk is the round's own sampling point, for the scheduler
// to call once a domain's loop is done. Exported for the same reason
// PruneAfterBulk and ReplicateOffsiteAfterBulk are: the after-bulk hooks are wired
// from main. Still throttled and still guarded, so a domain whose items run on
// their own per-item cadences cannot turn this into the per-item sampling it
// replaces.
func (s *Service) MaybeCollectStatsAfterBulk(ctx context.Context, domain string) {
	s.maybeCollectStats(ctx, domain)
}

// CollectStatsAsync samples a domain+source repo size in the background (detached,
// throttled to repoStatsMinInterval). Used to populate the Storage card for repos
// that already have backups but no sample yet (e.g. on upgrade, or before the next
// scheduled backup). Best-effort; errors are only logged. domain/source are always
// from a fixed whitelist (handler-validated or literal).
func (s *Service) CollectStatsAsync(domain, source string) {
	// A switched-off domain has no repository, and the Storage card asks for
	// every domain whether it is on or not.
	if settings, err := s.store.GetSettings(); err != nil || !domainEnabled(settings, domain) {
		return
	}
	source = collectStatsSource(source)
	if latest, found, err := s.store.LatestRepoStat(domain, source); err == nil && found &&
		time.Since(time.Unix(latest.At, 0)) < repoStatsMinInterval {
		return // sampled recently enough
	}
	// Guarded inside: this is the one sampling path a browser can drive without
	// bound. The Storage card asks for four domains on every mount, and the
	// throttle above cannot fire at all while a repo has no sample yet
	// (found=false), so without the guard every tab and every remount would
	// start another fan-out.
	s.sampleLater(context.Background(), domain, source)
}

// domainEnabled reports whether domain is switched on in s.
func domainEnabled(s store.Settings, domain string) bool {
	switch domain {
	case "containers":
		return s.ContainersEnabled
	case "vms":
		return s.VMsEnabled
	case "files":
		return s.FilesEnabled
	case zfsDomain:
		return s.ZFSEnabled
	case "flash":
		return s.FlashEnabled
	case "config":
		return s.ConfigEnabled
	}
	return false
}

// collectStatsSource normalises a stats source: any off-site source — bare
// "offsite" (primary target) OR the per-target "offsite:<id>" form — samples the
// off-site repo and passes through unchanged; everything else collapses to
// "local". Using isOffsiteSource (not a literal "offsite" compare) lets a
// per-target source thread through to repoFor's off-site resolution instead of
// being clobbered to "local" (stage-3 carry-over).
func collectStatsSource(source string) string {
	if isOffsiteSource(source) {
		return source
	}
	return "local"
}

// CollectStatsOnStartup samples each enabled domain's LOCAL repo shortly after boot
// so the Storage card shows data for repos that already have backups, instead of
// "no data" until the next backup runs. Best-effort + throttled.
func (s *Service) CollectStatsOnStartup() {
	settings, err := s.store.GetSettings()
	if err != nil {
		return
	}
	var domains []string
	for _, d := range []struct {
		name    string
		enabled bool
	}{
		{"containers", settings.ContainersEnabled},
		{"vms", settings.VMsEnabled},
		{"flash", settings.FlashEnabled},
		{"config", settings.ConfigEnabled},
		{"files", settings.FilesEnabled},
		{zfsDomain, settings.ZFSEnabled},
	} {
		if d.enabled {
			s.CollectStatsAsync(d.name, "local")
			domains = append(domains, d.name)
		}
	}
	// One reading per volume before the first backup of the day, so a disk that
	// is already filling has a trend to show rather than a single point.
	s.samples.Go(func() {
		ctx, cancel := context.WithTimeout(s.StopContext(), 5*time.Minute)
		defer cancel()
		for _, domain := range domains {
			s.sampleVolumesFor(ctx, domain)
		}
	})
}

const (
	// volumeSampleEvery and volumeSampleRemoteEvery throttle the free-space
	// readings. A statfs is free, so a busy night should not fill the table; an
	// rclone probe is an API call against somebody else's service.
	volumeSampleEvery       = int64(3600)
	volumeSampleRemoteEvery = int64(6 * 3600)
)

// sampleVolumesFor records how much room every repository of a domain still
// has. It runs on the way out of a backup attempt, successful or not: a backup
// that failed because the disk is full is exactly the reading the capacity rule
// needs, and the repository statistics are written only after a good one.
func (s *Service) sampleVolumesFor(ctx context.Context, domain string) {
	_, repos, _, err := s.domainReposForOp(domain, "local")
	if err != nil {
		log.Printf("api: capacity: %s: the repositories could not be resolved: %v", domain, err) //nolint:gosec // G706: domain is a fixed literal
		return
	}
	now := s.anomalies.nowUnix()
	recent, err := s.store.ListVolumeSamples(now - volumeSampleRemoteEvery)
	if err != nil {
		log.Printf("api: capacity: %s: the previous readings could not be read: %v", domain, err) //nolint:gosec // G706: domain is a fixed literal
		return
	}
	// The attempts count as well as the readings: a remote that timed out wrote
	// no sample, and asking it again on the next backup costs the same wait.
	seen := s.anomalies.lastVolumeProbes()
	for _, sample := range recent {
		seen[sample.Volume] = max(seen[sample.Volume], sample.At)
	}

	var unmeasured []string
	wrote := false
	for _, ref := range repos {
		volume, sample, err := s.probeVolume(ctx, ref, seen, now)
		switch {
		case errors.Is(err, errAboutUnsupported) || errors.Is(err, errVolumeUnmeasurable):
			unmeasured = append(unmeasured, s.refName(ref))
		case err != nil:
			log.Printf("api: capacity: %s: %s could not be measured: %v", domain, s.refName(ref), scrubError(err)) //nolint:gosec // G706: domain is a literal, the name is scrubbed
		case sample == nil && volume == "":
			continue
		case sample == nil:
			// Another section may have taken this hour's reading, and the disk
			// holds this one's backups all the same.
			noted, noteErr := s.store.NoteVolumeDomain(volume, domain)
			if noteErr != nil {
				log.Printf("api: capacity: %s: the reading could not be updated: %v", domain, noteErr) //nolint:gosec // G706: domain is a fixed literal
				continue
			}
			wrote = wrote || noted
		default:
			sample.Domains = []string{domain}
			if addErr := s.store.AddVolumeSample(*sample); addErr != nil {
				log.Printf("api: capacity: %s: the reading could not be stored: %v", domain, addErr) //nolint:gosec // G706: domain is a fixed literal
				continue
			}
			seen[sample.Volume] = sample.At
			wrote = true
		}
	}
	s.anomalies.noteUnmeasuredVolumes(domain, unmeasured)
	if wrote {
		s.anomalies.MarkVolumeDirty()
	}
}

// errVolumeUnmeasurable is a repository this box cannot ask about at all: S3,
// B2 and a REST server answer no capacity question.
var errVolumeUnmeasurable = errors.New("this backend reports no capacity")

// probeVolume measures one repository and names the volume it sits on. The
// sample is nil when that volume was read recently enough, and the volume is
// empty as well when a local repository is not there yet.
func (s *Service) probeVolume(ctx context.Context, ref domainRepoRef,
	seen map[string]int64, now int64) (string, *store.VolumeSample, error) {

	if !restic.IsRemoteRepo(ref.Loc) {
		if localRepoMissing(ref.Loc) {
			return "", nil, nil
		}
		res, err := s.diskStatFn()(ref.Loc)
		if err != nil {
			return "", nil, err
		}
		if now-seen[res.Volume] < volumeSampleEvery {
			return res.Volume, nil, nil
		}
		total := clampToInt64(res.Total)
		return res.Volume, &store.VolumeSample{
			Volume: res.Volume, At: now, Source: volumeSource(res.FSType),
			FreeBytes: clampToInt64(res.Free), TotalBytes: &total,
		}, nil
	}
	source := remoteVolumeSource(ref.Loc)
	if source == "" {
		return "", nil, errVolumeUnmeasurable
	}
	volume := remoteVolumeKey(ref.Loc)
	if now-seen[volume] < volumeSampleRemoteEvery {
		return volume, nil, nil
	}
	var probe func() (aboutResult, error)
	if source == "sftp" {
		probe = func() (aboutResult, error) { return s.sftpAboutFn()(ctx, ref.Loc) }
	} else {
		remote, err := rcloneRemoteOf(ref.Loc)
		if err != nil {
			return volume, nil, err
		}
		probe = func() (aboutResult, error) { return s.rcloneAboutFn()(ctx, remote) }
	}
	s.anomalies.noteVolumeProbe(volume, now)
	about, err := probe()
	if err != nil {
		return volume, nil, err
	}
	return volume, &store.VolumeSample{
		Volume: volume, At: now, Source: source,
		FreeBytes: about.Free, TotalBytes: about.Total,
	}, nil
}

// repoLocationKey names a remote repository's volume without writing the
// location itself into the table, which can carry a bucket and a user name.
func repoLocationKey(loc string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(loc)))
	return hex.EncodeToString(sum[:])[:16]
}

// copyToOffsite replicates a domain's local repo to its off-site DESTINATIONS with
// `restic copy` (the local repo stays primary). It resolves the domain's off-site
// targets (one per domain for a single-off-site install) and replicates to each in
// turn. It creates each off-site repo on first use and copies everything not
// already there (restic skips dupes, so the first run seeds history and later runs
// ship just the new snapshot). Returns the (scrubbed) error so on-demand/scheduled
// callers can surface it; it never logs an off-site location, which can embed
// credentials. Lock-free — the caller holds the domain lock.
//
// item is the snapshot name a post-backup hook replicates for; the pass then
// visits only that item's targets. "" is the whole domain.
//
// offsiteProgressHeartbeat is how often copyToOffsite re-publishes the
// indeterminate "replicating" progress event while a copy is in flight (#134).
// A package var (not a const) so tests can shrink it.
var offsiteProgressHeartbeat = 5 * time.Second

func (s *Service) copyToOffsite(ctx context.Context, domain string, settings store.Settings, item string, localRepos []domainRepoRef, skipped []repoSkip) (err error) {
	localRepos, nothing := s.skipOwnCopySource(domain, localRepos)
	if nothing {
		log.Printf("api: offsite %s: its own folder is switched off and its backups go to the targets directly, so there is nothing to copy", domain) //nolint:gosec // G706: domain is a fixed literal
		return nil
	}
	// One read of the rules, the default and the targets, before any restic call.
	p, perr := s.readPlacement(settings, domain)
	if perr == nil && p.State.Paused() {
		log.Printf("api: offsite %s: replication is paused until the placement default is confirmed", domain) //nolint:gosec // G706: domain is a fixed literal
		return nil
	}
	targets := p.enabledTargets()
	if perr == nil && item != "" {
		targets = p.effectiveTargets(item)
	}
	if len(targets) == 0 {
		if item != "" {
			return nil
		}
		return errNoOffsiteRepo
	}
	if perr == nil && p.TargetsUncertain && p.State.HasRules() {
		perr = errTargetsUncertain
	}
	var pass replicationPass
	if perr == nil {
		pass, perr = s.newPass(settings, p)
	}
	if perr == nil {
		localRepos, skipped = pass.placeSources(domain, localRepos, skipped)
	}
	if perr == nil && len(localRepos) == 0 {
		// nothingCoveredError, not skippedError: there are no sources at all, so
		// "covered only part of this domain" would be false.
		if sErr := nothingCoveredError(skipped); sErr != nil {
			return sErr
		}
		if len(skipped) > 0 {
			log.Printf("api: offsite %s: nothing to replicate: %s", domain, strings.Join(skipNames(skipped), ", ")) //nolint:gosec // G706: domain is a fixed literal and the names are the rows' own
			return nil
		}
		return errors.New("no repository to replicate")
	}
	// Additive kind="offsite" row in the SHARED runs table (StartRun/FinishRun on
	// the reserved domain target id, like prune/verify) so the replication shows
	// up in the dashboard Activity Log/Run History as persisted history. This stays
	// per-DOMAIN (one row per domain per call), and with a single target it is
	// identical to before. Best-effort. It starts before the first look at a
	// target, which at a dead address takes as long as restic keeps retrying.
	activityRunID, aErr := s.startRun(ctx, domainRunTargetID(domain), "offsite")
	if aErr != nil {
		log.Printf("api: offsite %s: could not start activity run (continuing): %v", domain, aErr) //nolint:gosec // G706: domain is a fixed literal
		activityRunID = ""
	}
	// ok is set true ONLY when every target succeeded, so an unwinding panic
	// (named-return err still nil) can't stamp a phantom successful run — the
	// deferred finish then records a failure, not a false success.
	var ok bool
	// sent counts the snapshots every target took, so a pass that found
	// nothing new says so. A copy that could not tell leaves it unknown.
	var sent int
	known := true
	// waits are the targets whose copy waited for the owner of a shared
	// repository. The pass then copied what it could, but is not current.
	var waits []error
	defer func() {
		if activityRunID == "" {
			return
		}
		status, why := "failed", err
		switch {
		case ok && len(waits) > 0:
			status, why = backup.StatusDeferred, errors.Join(waits...)
		case ok:
			status = "success"
		}
		if ok && known {
			if cErr := s.store.SetRunCopied(activityRunID, sent); cErr != nil {
				log.Printf("api: offsite %s: could not note what the run copied: %v", domain, cErr) //nolint:gosec // G706: domain is a fixed literal
			}
		}
		if fErr := s.store.FinishRun(activityRunID, status, "", 0, truncateRunErr(why)); fErr != nil {
			log.Printf("api: offsite %s: could not finish activity run: %v", domain, fErr) //nolint:gosec // G706: domain is a fixed literal
		}
	}()
	if perr == nil {
		var paused bool
		var pending map[string]error
		if paused, pending, perr = s.pauseOnFirstListing(ctx, settings, pass, targets, localRepos); paused && perr == nil {
			// A pass that stops here copied nothing and failed at nothing, like one
			// that finds the section paused from the start.
			if dErr := s.store.DeleteRun(activityRunID); dErr != nil {
				log.Printf("api: offsite %s: could not drop the activity run of a paused pass: %v", domain, dErr) //nolint:gosec // G706: domain is a fixed literal
			}
			activityRunID = ""
			return nil
		}
		if perr == nil && len(pending) > 0 {
			visited := slices.DeleteFunc(slices.Clone(targets), func(t store.OffsiteTarget) bool {
				_, left := pending[t.ID]
				return left
			})
			if len(visited) == 0 {
				// The target's own reason, or the run row would only say that none was visited.
				perr = errNoTargetVisited
				for _, t := range targets {
					perr = fmt.Errorf("%w: %w", perr, pending[t.ID])
				}
			}
			targets = visited
		}
	}
	if perr != nil {
		err = s.failPass(domain, targets, perr)
		return err
	}
	// Publish an active "off-site replication running" indicator for this domain so
	// the UI shows WHICH domain is replicating, alongside a REAL live percentage
	// once one becomes available (issue #159 — see restic.Copy's and
	// progBeginCopySink's doc comments for the whole story: restic copy DOES print
	// genuine, parseable progress once RESTIC_PROGRESS_FPS is wired up the same way
	// backup/restore already get it; a first cut of this feature concluded
	// otherwise and shipped a duration-only readout instead, which is corrected
	// here). Kept per-DOMAIN so the OffsiteIndicator + dashboard stay unchanged for
	// N=1; a target's own live percentage is threaded in from
	// copyToOffsiteTarget's progBeginCopySink call, keyed to this SAME
	// "offsite:"+domain event so multiple sequential targets (multiTarget) don't
	// need their own indicator.
	//
	// startedAt is progBegin's own single time.Now().Unix() capture, returned so
	// this function's heartbeat below publishes the EXACT same instant rather than
	// a second, independent capture that could straddle a second boundary.
	_, startedAt := s.progBegin(ctx, "offsite:"+domain, "replicate")
	defer func() { s.progEnd("offsite:"+domain, "replicate", err == nil, startedAt) }()
	// #134: between a snapshot's own live percentage updates (and especially
	// during the tree-walk restic does before it starts copying packs, which
	// prints no percentage at all), lastSeen would otherwise only ever be touched
	// at progBegin. The frontend's STALE_MS (15s, web/src/lib/progress.ts) then
	// hides the "running" dashboard line as soon as a quiet stretch passes that —
	// which a real off-site copy easily can — making the operation look like it
	// silently vanished, even though it is still actively running (confirmed by
	// the line reappearing correctly on a manual refresh, since the backend state
	// was fine all along). Re-publish an active event periodically so lastSeen
	// keeps advancing through any such gap.
	//
	// lastCopy carries the most recently PUBLISHED real per-snapshot percentage
	// (see offsiteLastCopy's doc comment): a heartbeat tick republishes THAT
	// (percent/snapshotIndex/snapshotTotal all included) rather than a blank
	// Percent:0 placeholder. Before this, every 5s tick unconditionally
	// overwrote whatever real percentage progBeginCopySink's sink had just
	// reported — on a slow transfer (whole-percent steps taking many seconds
	// each), the heartbeat "won" almost every render, making the new live
	// percentage feature (issue #159) nearly invisible on exactly the slow
	// connections it was built for. When no real update has landed yet (before
	// the first "copy started" line, or a genuinely quiet stretch with no
	// per-snapshot signal at all) lastCopy stays unset and the heartbeat falls
	// back to the original bare "still alive" event — the duration-only
	// keep-alive #134 introduced this heartbeat for is unchanged.
	//
	// Shutdown is a real done-channel HANDSHAKE, not a bare close: closing hbDone
	// only asks the goroutine to stop, but a `select` with both hbDone and the
	// ticker ready at once can still pick the ticker and Publish one more tick —
	// waiting on hbStopped blocks until that goroutine has actually returned
	// (any in-flight Publish included), so it can never land AFTER progEnd's
	// terminal Publish below and resurrect a stale Active:true (pre-existing
	// since #134's heartbeat was introduced; tightened as part of this review).
	// Stopped via defer registered AFTER progEnd's (so it unwinds FIRST) so a
	// heartbeat can never race past the terminal event.
	lastCopy := &offsiteLastCopy{}
	if s.progress != nil {
		hbDone := make(chan struct{})
		hbStopped := make(chan struct{})
		defer func() {
			close(hbDone)
			<-hbStopped
		}()
		go func() {
			defer close(hbStopped)
			t := time.NewTicker(offsiteProgressHeartbeat)
			defer t.Stop()
			for {
				select {
				case <-hbDone:
					return
				case <-t.C:
					e := progress.Event{Key: "offsite:" + domain, Phase: "replicate", Active: true, StartedAt: startedAt, Throttle: s.offsiteThrottle(domain)}
					if cp, total, ok := lastCopy.get(); ok {
						e.Percent, e.SnapshotIndex, e.SnapshotTotal = cp.Percent, cp.SnapshotIndex, total
					}
					s.progress.Publish(e)
				}
			}
		}()
	}

	// Replicate to each destination best-effort: one target's failure is recorded
	// and logged but must NOT abort the others (moot for N=1). The joined error
	// surfaces to on-demand/scheduled callers so a failure still reports/notifies.
	// multiTarget is false for a single-destination (N=1) domain: the budget then
	// samples under the domain source "offsite" with the latch keyed by domain.
	// Only with 2+ destinations does each carry its own size sample and latch.
	//
	// Counted over the domain's enabled targets, not the (possibly item-narrowed)
	// targets this pass visits: a hook pass narrowed to one target of a
	// multi-destination domain still has to sample and budget-check under that
	// target's own source, not the domain's bare "offsite" one, which resolves to
	// the first enabled target regardless of which one this pass reached.
	multiTarget := len(p.enabledTargets()) > 1
	var errs []error
	for _, t := range targets {
		visit, open := pass.visit(t)
		if !open {
			log.Printf("api: offsite %s: %s held nothing of this domain and gets nothing; not opened", domain, placementTargetName(t)) //nolint:gosec // G706: domain is a fixed literal, the name is the row's own
			continue
		}
		// The skip list travels WITH the sources. It names repositories this domain
		// uses that no source in localRepos could speak for this pass, and the
		// retention decision at the far end needs that as much as the error does:
		// aging a destination under the off-site keep-policy while one of the
		// repositories feeding it was never opened prunes the copy of exactly the
		// items whose other copy is the unreachable one. Reporting it only at the
		// end (skippedError, below) reaches the run row long after every target's
		// retention has already run.
		n, cerr := s.copyToOffsiteTarget(ctx, domain, settings, t, localRepos, skipped, multiTarget, startedAt, lastCopy, visit)
		if n < 0 {
			known = false
		}
		sent += max(n, 0)
		if errors.Is(cerr, errCopyDeferred) {
			waits = append(waits, cerr)
			continue
		}
		if cerr != nil {
			log.Printf("api: offsite %s: copy to a destination failed (continuing): %v", domain, cerr) //nolint:gosec // G706: domain is a fixed literal
			errs = append(errs, cerr)
		}
	}
	if sErr := skippedError("this replication", skipped); sErr != nil {
		errs = append(errs, sErr)
	}
	if len(errs) > 0 {
		// Joined BEFORE the deferred bookkeeping reads it. The skip list used to be
		// returned by the caller one level up, after this function had already
		// stamped its run row "success" - so the activity log said the replication
		// was fine while the same pass told the operator it had covered only part
		// of the domain.
		err = errors.Join(errs...)
		return err
	}
	ok = true
	return nil
}

// copyToOffsiteTarget replicates a domain's local repo to a SINGLE off-site
// destination and records that destination's own offsite_runs row (stamped with
// offsite_target_id). Per-target: destination repo, restic mode (S3 storage
// class), retention, bandwidth limits and append-only flag. Best-effort
// bookkeeping like the rest; returns how many snapshots it sent, -1 when a
// whole copy went ahead without knowing, and the (scrubbed) copy error.
// startedAt is copyToOffsite's single progBegin capture, threaded through so this
// target's live copy-progress events (see progBeginCopySink) carry the SAME
// StartedAt as the domain-level begin/heartbeat/terminal events. lastCopy is
// copyToOffsite's shared heartbeat state (see offsiteLastCopy) that
// progBeginCopySink updates with every real percentage this target reports;
// a nil lastCopy (as a direct unit test of this function may pass) simply
// means no heartbeat is watching, which offsiteLastCopy's nil-safe methods
// handle without a special case here.
//
// skipped is the caller's list of repositories this domain uses that never made
// it into localRepos at all. It is not this function's to report - the caller
// folds it into the returned error once for the whole pass - but the retention
// decision below has to see it, because a source that was dropped before the
// loop leaves no copyErr behind and would otherwise be indistinguishable from a
// destination that is fully in sync.
//
// visit is what the pass decided for this target: whether the rules choose the
// ids, and whether what the target holds is recorded.
func (s *Service) copyToOffsiteTarget(ctx context.Context, domain string, settings store.Settings, target store.OffsiteTarget, localRepos []domainRepoRef, skipped []repoSkip, multiTarget bool, startedAt int64, lastCopy *offsiteLastCopy, visit targetVisit) (sent int, err error) {
	// Persist this destination's replication attempt to the off-site run history
	// (begin now, close on the way out via defer with outcome + scrubbed error).
	// The offsite_runs row itself stays duration + outcome only (no percentage
	// column) — the live per-snapshot percentage this function now also feeds
	// into progBeginCopySink (issue #159) is a real-time SSE signal, not
	// persisted history; a completed run's own duration is exactly as
	// informative after the fact. Bookkeeping is best-effort: a store error is
	// logged, never fatal. offsite_target_id attributes the run to this
	// destination (empty for a settings-synthesized N=1 target, exactly as
	// before the backfill).
	runStarted := time.Now().Unix()
	runID, recErr := s.store.RecordOffsiteRunForTarget(domain, target.ID, runStarted)
	if recErr != nil {
		log.Printf("api: offsite %s: could not record replication run (continuing): %v", domain, recErr) //nolint:gosec // G706: domain is a fixed literal
		runID = 0
	}
	var ok, agingOnly bool
	defer func() {
		if runID == 0 {
			return
		}
		if errors.Is(err, errCopyDeferred) {
			if dErr := s.store.DeferOffsiteRun(runID, truncateRunErr(err)); dErr != nil {
				log.Printf("api: offsite %s: could not finish the deferred replication run: %v", domain, dErr) //nolint:gosec // G706: domain is a fixed literal
			}
			return
		}
		// Marked before the row turns green, so no reader sees a success that
		// counts for the currency and is none.
		if agingOnly {
			if mErr := s.store.MarkOffsiteRunAgingOnly(domain, target.ID, runStarted); mErr != nil {
				log.Printf("api: offsite %s: could not mark the run as aging only: %v", domain, mErr) //nolint:gosec // G706: domain is a fixed literal
			}
		}
		if ferr := s.store.FinishOffsiteRun(runID, ok, truncateRunErr(err)); ferr != nil {
			log.Printf("api: offsite %s: could not finish replication run: %v", domain, ferr) //nolint:gosec // G706: domain is a fixed literal
		}
	}()
	dest, rerr := s.resolveRepo(target.Repo)
	if rerr != nil {
		return 0, fmt.Errorf("resolve off-site repo: %w", rerr)
	}
	// Relax the DESTINATION repo tree the same way every local backup already
	// relaxes the primary repo (makeRepoReadable). restic, run as root, writes a
	// local repo 0700/0400, so an off-site copy that lands on a mounted share is
	// root-only on the FAR side too: the share's other clients see the repo
	// folders but nothing inside them. That is exactly what an NFS→SMB switch
	// exposes — an Unassigned-Devices NFS mount reads the share as uid 0 and sails
	// through the 0700 dirs, while a CIFS mount authenticates as an ordinary SMB
	// user whose access the far side denies (issue #138 follow-up). Deferred, so a
	// copy that fails half-way, or a retention prune that writes fresh index/pack
	// files after it, is covered too; makeLocalRepoReadable skips remote
	// destinations and a path that is not there yet.
	defer makeLocalRepoReadable(dest, s.cfg.DataDir)
	// Per-target restic mode carrying this destination's S3 storage class (see
	// offsiteModeForTarget: the global class is preserved for a backfilled N=1
	// target whose class is "").
	mode := s.offsiteModeForTarget(settings, target)
	// One listing of the destination serves the copy, the record of what it holds
	// and the names its keep-policy ages.
	dstSnaps, dstErr, err := s.listDestination(ctx, dest, mode)
	if err != nil {
		return 0, fmt.Errorf("ensure off-site repo: %w", err)
	}
	if dstErr != nil {
		log.Printf("api: offsite %s: could not list the destination before copying: %v", domain, scrubError(dstErr)) //nolint:gosec // G706: domain is a fixed literal, the error scrubbed here
	}
	visit.unreachable = len(unreachableSkips(skipped)) > 0
	out := s.copySources(ctx, settings, domain, dest, mode, target, visit, localRepos, dstSnaps, dstErr, startedAt, lastCopy)
	if out.deferred {
		err = fmt.Errorf("%s: %w", placementTargetName(target), errCopyDeferred)
		return 0, err
	}
	copied, accounted, destIsASource := out.copied, out.accounted, out.destIsASource
	sent = len(out.landed)
	if out.uncertain {
		sent = -1
	}
	// Carried past the maintenance below: whatever did arrive is aged, sampled and
	// measured against the budget, and the joined error still reaches the run row.
	copyErr := errors.Join(out.errs...)
	// Gated on copyErr too: a pass that errored out before the keep-policy ran
	// must not stamp the run aging-only, or its history claims a maintenance
	// pass that never happened.
	agingOnly = visit.agingOnly && copied == 0 && copyErr == nil
	if visit.observe && dstErr == nil && !out.uncertain {
		s.recordListing(domain, target, visit.owners, dstSnaps, out.landed)
	}
	// Nothing arrived at all: the maintenance below is about what DID arrive, so
	// running a forget and a prune over the destination after a completely failed
	// pass ages a replica no fresh snapshot reached.
	if copied == 0 {
		if copyErr != nil {
			err = copyErr
			return 0, err
		}
		// No error and nothing copied means nothing was pending anywhere. The
		// destination is still a real replica that has to be sampled, so fall
		// through - and the retention below decides for itself, on whether the
		// pass was error-free AND whether any source answered for this domain at
		// all. Those are not the same question, and `copied` alone cannot tell
		// them apart.
		log.Printf("api: offsite %s: nothing was pending, nothing copied", domain) //nolint:gosec // G706: domain is a fixed literal
	}
	// Apply the off-site retention policy (separate from local) after a successful
	// copy — only when one is set, so an off-site repo defaults to keep-everything
	// (archive) and existing setups are unchanged. Best-effort: a prune failure
	// must not fail the replication that already succeeded. An IMMUTABLE
	// (append-only) off-site repo is never pruned from here: the far side would
	// refuse the delete anyway, and retention is enforced far-side by design.
	settled := false
	switch {
	case destIsASource:
		// The destination holds a repository this domain BACKS UP TO. Whatever the
		// other sources managed, a forget plus prune here deletes snapshots whose
		// only copy is the thing being pruned. Refused, and said out loud, because
		// the run is otherwise reported as a partial success.
		log.Printf("api: offsite %s: not applying retention - this destination is itself one of the sources, so its snapshots have no second copy", domain) //nolint:gosec // G706: domain is a fixed literal
	case copyErr != nil:
		// ANY source that failed stops the retention, not only a pass where every
		// source failed. The destination is then missing exactly what the failed
		// source was carrying, and aging it under the keep-policy deletes history
		// against a replica nobody refreshed.
		//
		// The test is "the pass completed without error", not "something moved".
		// Those are different in both directions, and each direction was wrong
		// once: gating on movement meant an already-in-sync pass - which is the
		// STRONGEST evidence the far side is current - never applied the policy at
		// all on an all-named domain; gating on "every source failed" let one
		// failure out of two read as a partial success and age the destination.
		log.Printf("api: offsite %s: not applying retention - a source could not be copied this pass", domain) //nolint:gosec // G706: domain is a fixed literal
	case len(unreachableSkips(skipped)) > 0:
		// A source that never reached the loop. offsiteReplicationSources drops a
		// repository that was established and is now unreachable into the skip list
		// rather than into localRepos, so it produces no copyErr and the case above
		// cannot see it - yet the destination is missing exactly what that source
		// was carrying, which is the same situation the case above refuses on.
		//
		// UNREACHABLE, not "actionable". The question here is whether the
		// destination might be the last copy of something, and only a repository
		// this box could not open raises it. A repository the operator switched off
		// is a failure for an operation asked to cover the whole domain and is not
		// unreachable at all - it sits there with its data - so refusing on it
		// stopped the off-site retention of that domain for good, on installs
		// where the post-backup hook is the only replication there is.
		log.Printf("api: offsite %s: not applying retention - %s could not be reached this pass", domain, strings.Join(skipNames(unreachableSkips(skipped)), ", ")) //nolint:gosec // G706: domain is a fixed literal and the names are the rows' own
	case accounted == 0:
		// Nothing answered for this domain. Every source either holds none of it or
		// was dropped, so there is no evidence at all that what the destination
		// holds still exists anywhere else - and a tag-scoped forget plus prune
		// would be run against what may be the last copy.
		log.Printf("api: offsite %s: not applying retention - no source could account for this domain's snapshots this pass", domain) //nolint:gosec // G706: domain is a fixed literal
	case target.Immutable:
		log.Printf("api: offsite %s: retention is enforced far-side (append-only)", domain) //nolint:gosec // G706: domain is a fixed literal
	case visit.aged && len(out.landed) == 0 && !out.uncertain && dstErr == nil &&
		!s.policyWouldForget(dstSnaps, targetAgingPolicy(target)):
		// Nothing arrived since the target was aged under these rules, and
		// the listing shows nothing its keep-policy would forget, so a forget
		// and a prune would only bill the calls.
		log.Printf("api: offsite %s: %s was aged under these rules already and nothing arrived; listed only", domain, placementTargetName(target)) //nolint:gosec // G706: domain is a fixed literal, the name is the row's own
	default:
		// The built-in off-site repo ages by this domain's off-site rules, so
		// another domain that replicates there ages its own items on its own
		// pass. An additional target ages everything it holds by its own policy.
		scope := ""
		if isBuiltInOffsiteTarget(settings, domain, target) {
			scope = domain
		}
		settled = s.ageTarget(ctx, domain, scope, dest, mode, target, visit, dstSnaps, dstErr, out.landed)
	}
	s.noteAged(domain, target, visit, settled, len(out.landed) > 0)
	// Sample the off-site repo size and check the growth budget. With a budget the
	// sample is taken first, so the check sees this replication's size, the first
	// one included: for an append-only repo the budget is the only growth
	// backstop. Without one the sample runs in the background for the Storage
	// card. The budget is a detection aid, not a hard cap.
	//
	// The threshold is this target's own GrowthBudgetGB; the primary's is the
	// off-site wizard's value. With one target the size is sampled under the
	// domain source "offsite", which names that target, and the latch is keyed by
	// domain. With more, each target has its source "offsite:<id>" and its latch.
	if !multiTarget {
		if target.GrowthBudgetGB > 0 {
			if serr := s.CollectStats(ctx, domain, "offsite"); serr != nil {
				log.Printf("api: offsite %s: budget size sample failed (replica is safe): %v", domain, serr) //nolint:gosec // G706: domain is a fixed literal
			}
		} else {
			s.CollectStatsAsync(domain, "offsite")
		}
		s.checkOffsiteBudget(ctx, domain, target.GrowthBudgetGB)
		if copyErr != nil {
			err = copyErr
			return sent, err
		}
		ok = true
		return sent, nil
	}
	statSource := offsiteStatSource(target.ID)
	if target.GrowthBudgetGB > 0 {
		if serr := s.CollectStats(ctx, domain, statSource); serr != nil {
			log.Printf("api: offsite %s: budget size sample failed (replica is safe): %v", domain, serr) //nolint:gosec // G706: domain is a fixed literal
		}
	} else {
		s.CollectStatsAsync(domain, statSource)
	}
	s.checkOffsiteBudgetForTarget(ctx, domain, target)
	if copyErr != nil {
		err = copyErr
		return sent, err
	}
	ok = true
	return sent, nil
}

// offsiteStatSource maps an off-site destination id to the repo_stats source
// string used to sample THAT destination's size: bare "offsite" for a
// settings-synthesized target (empty id) so an un-backfilled N=1 install keeps
// sampling under "offsite", or "offsite:<id>" for a real per-target destination.
func offsiteStatSource(targetID string) string {
	if targetID == "" {
		return "offsite"
	}
	return offsiteSourcePrefix + targetID
}

// offsiteBudgetLatchKey keys the over-budget latch per (domain,targetID) so each
// destination alarms independently. The NUL separator keeps it unambiguous.
func offsiteBudgetLatchKey(domain, targetID string) string {
	return domain + "\x00" + targetID
}

// checkOffsiteBudgetForTarget is checkOffsiteBudget for ONE off-site destination:
// it compares that destination's latest sampled size (repo_stats source
// "offsite:<id>") against the target's OWN GrowthBudgetGB and fires a
// notification ONCE on each false→true crossing, latched per (domain,targetID).
// Used only for multi-destination domains; a single-destination domain stays on
// the byte-identical checkOffsiteBudget path.
func (s *Service) checkOffsiteBudgetForTarget(ctx context.Context, domain string, target store.OffsiteTarget) {
	s.checkGrowthBudget(ctx, domain, offsiteStatSource(target.ID), offsiteBudgetLatchKey(domain, target.ID), target.GrowthBudgetGB, "off-site")
}

// checkOffsiteBudget compares the latest sampled off-site repo size for a domain
// against the growth budget of its one target (budgetGB, 0 = off) and fires
// a notification ONCE on each false→true crossing. The latch (offsiteOverBudget)
// clears when growth drops back under budget so a later breach re-alarms. It reads
// the newest repo_stats row for domain+source="offsite"; if none exists yet (the
// async sample hasn't landed on the very first replication) it simply skips.
func (s *Service) checkOffsiteBudget(ctx context.Context, domain string, budgetGB int) {
	s.checkGrowthBudget(ctx, domain, "offsite", domain, budgetGB, "off-site")
}

// checkPrimaryRemoteBudget is checkOffsiteBudget's counterpart for a domain's
// remote PRIMARY (issue #152): when repo is remote and the domain has a saved
// primary-remote safety config (primaryRemoteTarget) with a growth budget set,
// it samples the LOCAL repo_stats source fresh (repo IS the local/primary
// path — there is no separate off-site copy to sample, unlike the off-site
// budget checks above, so "local" is the only meaningful source) and compares
// against that config's OWN GrowthBudgetGB, latched independently of the
// off-site budget (a "primary:"-prefixed key, so a domain that ALSO has an
// off-site budget alarms for each independently). A local primary, or a remote
// one with no saved safety config, is a silent no-op — exactly like every
// other primary-remote safety feature when unconfigured.
func (s *Service) checkPrimaryRemoteBudget(ctx context.Context, domain, repo string, settings store.Settings) {
	if !restic.IsRemoteRepo(repo) {
		return
	}
	// …and it has to BE the primary. Every call site passes the repository the
	// item it just backed up uses, which since #204 can be a named repository -
	// and everything below is about the domain's own: the budget comes from the
	// primary-remote row, the alarm names the primary and the latch is keyed
	// "primary:"+domain. Measuring a named repository and charging it to that
	// budget produced an alarm about a repository that is not the primary, and
	// with several items on different named repositories the latch flapped
	// between their sizes.
	own, oErr := s.repoFor(settings, domain, "local")
	if oErr != nil || !sameRepoLocation(own, repo) {
		return
	}
	t, ok := s.primaryRemoteTarget(domain)
	if !ok || !t.Enabled || t.GrowthBudgetGB <= 0 {
		return
	}
	// Measure synchronously, so the very first remote-primary backup after the
	// safety settings are saved is judged against a fresh size rather than a
	// stale or missing sample.
	//
	// ONE restic run, not the three a full sample costs. This used to call
	// CollectStats, which runs `snapshots`, `stats --mode raw-data` AND
	// `stats --mode restore-size`, then writes a repo_stats row — for a check that
	// reads exactly one number, RawSize. Two thirds of that was computed and
	// thrown away on every container of every round, against a REMOTE repo, each
	// run re-opening it and reloading its index, and `restore-size` (which walks
	// every snapshot tree) was the expensive one. The discarded row mattered too:
	// N rows a night landed in the series the Storage card plots as one point per
	// day, and they closed the 20-hour throttle on the real sample (issue #189).
	// The PRIMARY repository, so it is described by primaryModeFor: a named row
	// at that location carries its own credentials, storage class and caps, and
	// a size probe opened with the shared set answers about the wrong account.
	settingsMode := s.primaryModeFor(settings, domain, repo)
	raw, serr := s.engine.Stats(ctx, repo, "raw-data", settingsMode)
	if serr != nil {
		log.Printf("api: primary-remote %s: budget size measurement failed (backup is safe): %v", domain, serr) //nolint:gosec // G706: domain is a fixed literal
		return
	}
	// Compared straight through rather than round-tripped via the store, which is
	// also what makes the first-backup case work: there is no "no sample yet" to
	// fall through any more.
	s.applyGrowthBudget(ctx, domain, "primary:"+domain, t.GrowthBudgetGB, "primary", raw.TotalSize)
}

// checkGrowthBudget is the shared compare-latch-notify core behind
// checkOffsiteBudget, checkOffsiteBudgetForTarget and checkPrimaryRemoteBudget:
// it reads the newest repo_stats sample for domain+source, compares it against
// budgetGB (a <=0 budget is "off", a no-op), and fires notifyOverBudget exactly
// once per false→true crossing of the per-latchKey latch (offsiteOverBudget;
// the map is shared across all three callers, so each passes its own
// collision-free key — offsiteBudgetLatchKey for a multi-target off-site
// destination, the bare domain for the single-off-site-budget path, and a
// "primary:"-prefixed key for a remote primary — so a domain's off-site and
// primary budgets alarm independently). kind ("off-site" | "primary") only
// selects notifyOverBudget's wording; a missing sample (async collection has
// not landed yet, or the domain has never been backed up) is silently skipped.
func (s *Service) checkGrowthBudget(ctx context.Context, domain, source, latchKey string, budgetGB int, kind string) {
	if budgetGB <= 0 {
		return // budget disabled
	}
	stat, found, err := s.store.LatestRepoStat(domain, source)
	if err != nil {
		log.Printf("api: %s %s: budget check could not read latest sample: %v", kind, domain, err) //nolint:gosec // G706: kind/domain are fixed-whitelist values
		return
	}
	if !found {
		return // no sample yet — nothing to compare
	}
	s.applyGrowthBudget(ctx, domain, latchKey, budgetGB, kind, stat.RawSize)
}

// applyGrowthBudget is checkGrowthBudget's compare-latch-notify half, split out
// so a caller that has just MEASURED a size can use it without writing that size
// to repo_stats and reading it back (checkPrimaryRemoteBudget's path). The split
// is deliberate: the row is a user-visible series, not a scratch pad, and the
// budget check is the one caller that needs a number now rather than a sample.
func (s *Service) applyGrowthBudget(ctx context.Context, domain, latchKey string, budgetGB int, kind string, rawSize int64) {
	if budgetGB <= 0 {
		return // budget disabled
	}
	budgetBytes := int64(budgetGB) * 1024 * 1024 * 1024
	over := rawSize > budgetBytes

	// Latch the state under the mutex and detect the false→true crossing so the
	// alarm fires exactly once per breach (not on every backup/replication while
	// over).
	s.budgetMu.Lock()
	if s.offsiteOverBudget == nil {
		s.offsiteOverBudget = map[string]bool{}
	}
	prev := s.offsiteOverBudget[latchKey]
	s.offsiteOverBudget[latchKey] = over
	s.budgetMu.Unlock()

	if over && !prev && s.notifyOverBudget(ctx, domain, rawSize, budgetBytes, kind) {
		// Nobody heard of the crossing, so the next check reports it again.
		s.budgetMu.Lock()
		s.offsiteOverBudget[latchKey] = false
		s.budgetMu.Unlock()
	}
}

// notifyOverBudget sends a best-effort alert when a domain's off-site repo OR
// remote primary (kind: "off-site" | "primary") first crosses its growth
// budget. It mirrors notifyProtectionLost/notifyDrillFailure's policy gate; a
// no-op when notifications are off. It reports whether every
// channel that could carry the alert failed.
func (s *Service) notifyOverBudget(ctx context.Context, domain string, size, budget int64, kind string) (undelivered bool) {
	c, err := s.NotifyConfig()
	if err != nil || !c.Active() {
		return false
	}
	subject := strings.ToUpper(kind[:1]) + kind[1:] + " backup over budget for " + domain
	action := "Prune the far side or raise the budget."
	if kind == "primary" {
		action = "Adjust the retention policy, prune it, or raise the budget."
	}
	msg := fmt.Sprintf("The %s repository for %s has grown to %s, over the configured growth budget of %s. %s", kind, domain, humanBytes(size), humanBytes(budget), action)
	return !notify.Send(ctx, c, domain, notify.Event{Title: "BombVault: " + subject, Message: msg}) && c.TakesMessages()
}

// offsiteReplicatesOnOwnSchedule reports whether a domain's off-site copy is driven
// by its OWN cron entry (a real, ENABLED cadence) rather than coupled to the backup
// run. Both a blank schedule and the literal "off" parse to a disabled cadence and
// therefore mean "coupled" — the backup path owns replication. Using ParseCadence
// makes this decision IDENTICAL to the scheduler's registration logic (the separate
// off-site cron entry registers only for an enabled cadence, schedule.go), so a
// domain can never fall between the two gates and be silently never replicated: a
// user who sets the off-site schedule to "off" now gets coupled replication instead
// of a silently rotting off-site copy (#95 review). A cadence that fails to parse
// defaults to coupled (replicate) — the safe direction.
func (s *Service) offsiteReplicatesOnOwnSchedule(domain string, settings store.Settings) bool {
	cad, err := schedule.ParseCadence(s.offsiteScheduleFor(domain, settings))
	return err == nil && cad.Enabled
}

// bulkReplicateSuppressKey marks a context whose post-backup inline off-site
// replication is DEFERRED to a single batched pass after the whole scheduled
// domain loop (issue #95). A blank off-site schedule normally couples replication
// to each backup; during a scheduled multi-item run that couples a full off-site
// repo open + index reload to EVERY item (44 containers → 44 high-latency B2
// round-trips, turning a ~seconds job into ~hours). The scheduled multi-item
// closures (containers/VMs/files) set this flag so each item's inline replication
// is skipped and the scheduler runs ONE ReplicateOffsiteAfterBulk per domain
// instead. Manual "Back up now" does NOT set it, so a single-item backup still
// replicates immediately.
type bulkReplicateSuppressKey struct{}

// WithBulkReplicateSuppressed defers a context's inline off-site replication to a
// batched post-loop pass (see bulkReplicateSuppressKey). Set by the scheduled
// multi-item backup closures in main.go; read by replicateOffsite.
func WithBulkReplicateSuppressed(ctx context.Context) context.Context {
	return context.WithValue(ctx, bulkReplicateSuppressKey{}, true)
}

// bulkReplicateSuppressed reports whether inline off-site replication is deferred
// to a batched post-loop pass for this context.
func bulkReplicateSuppressed(ctx context.Context) bool {
	v, _ := ctx.Value(bulkReplicateSuppressKey{}).(bool)
	return v
}

// runGroupKey marks a context whose backup call is one CHILD step of a
// "Backup Everything" pass (a sequential run over every domain — containers,
// vms, flash, files, config — triggered as one unit, e.g. so a dead-man's-
// switch ping can fire only once everything is done). The value is the
// PARENT run's id; startRunWith reads it via runGroupFromContext and writes it
// into the CHILD run's INSERT, so that run is durably traceable back to the
// pass that produced it. A context without one records no group.
type runGroupKey struct{}

// WithRunGroup marks ctx as belonging to the "Backup Everything" pass whose
// parent run id is groupID (see runGroupKey). Set by BackupEverything around
// each domain's own backup entry point (s.Backup/s.BackupVM/s.BackupFlash/
// s.BackupFileSet/s.BackupConfig); read by startRunWith when it records that
// call's child run.
func WithRunGroup(ctx context.Context, groupID string) context.Context {
	return context.WithValue(ctx, runGroupKey{}, groupID)
}

// runGroupFromContext reports the parent run id this context's backup call
// belongs to, or "" when it isn't part of a "Backup Everything" pass. A nil ctx
// (a zero-value runsAdapter built without one) is treated the same as "no
// group", never a panic.
func runGroupFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	v, _ := ctx.Value(runGroupKey{}).(string)
	return v
}

// ReplicateOffsiteAfterBulk runs ONE off-site replication for a domain after a
// scheduled multi-item backup loop, replacing the per-item inline replication that
// the scheduled run suppressed (issue #95). It is a no-op when the domain has no
// off-site repo, or when the domain replicates on its OWN off-site schedule (that
// path fires from its own cron entry). Like ScheduledReplicateOffsite it takes the
// domain lock (so it serialises after the last item's backup releases it) and
// NOTIFIES on failure — a scheduled replication that silently failed would let the
// off-site copy rot unseen.
func (s *Service) ReplicateOffsiteAfterBulk(ctx context.Context, domain string) {
	settings, err := s.store.GetSettings()
	if err != nil {
		log.Printf("api: offsite %s: batched replicate: read settings: %v", domain, err) //nolint:gosec // G706: domain is a fixed literal
		return
	}
	if s.offsiteRepoFor(domain, settings) == "" {
		return // no off-site configured for this domain
	}
	if cadence := s.offsiteScheduleFor(domain, settings); s.offsiteReplicatesOnOwnSchedule(domain, settings) {
		// Replicated by the domain's OWN "<domain>-offsite" cron entry instead, which
		// the scheduler registers from this very cadence. Say so: a scheduled run that
		// backs up and prunes but never replicates looks identical to a broken one from
		// the activity log, and the whole point of this skip is that something ELSE is
		// doing the copy (issue #150).
		log.Printf("api: offsite %s: batched replicate skipped — this domain replicates on its own off-site schedule (%q)", domain, cadence) //nolint:gosec // G706: domain is a fixed literal, cadence is %q-quoted
		return
	}
	if err := s.ScheduledReplicateOffsite(ctx, domain); err != nil {
		log.Printf("api: offsite %s: batched replicate failed: %v", domain, err) //nolint:gosec // G706: domain is a fixed literal
	}
}

// replicateOffsite runs right after a successful local backup (caller holds the
// domain lock). It replicates ONLY when the domain has no separate off-site
// schedule — a blank schedule couples replication to each backup; a set schedule
// hands it to the scheduler instead. Best-effort: the local backup has already
// succeeded, so an off-site failure is logged, never propagated.
//
// localRepo is the repository the backup just WROTE, which since named
// repositories (#204) need not be the domain's own - and copying exactly that
// one is the point: this hook exists to get the fresh snapshot off the box, and
// the fresh snapshot is only in there. The manual and scheduled paths cover the
// whole domain (offsiteReplicationSources); together the two stop contradicting
// each other, which they did while this hook replicated an item's named
// repository and the scheduled pass replicated only the domain's.
//
// A REMOTE named repository is skipped for the same reason it is skipped there:
// it is already off site, and one restic process cannot hold two clouds'
// credentials at once.
//
// item is the snapshot name of what the backup just wrote; the hook copies only
// to that item's targets. Flash and config pass "".
func (s *Service) replicateOffsite(ctx context.Context, domain string, settings store.Settings, localRepo, item string) {
	if bulkReplicateSuppressed(ctx) {
		return // scheduled multi-item run: replicated once after the whole loop (#95)
	}
	if s.offsiteRepoFor(domain, settings) == "" {
		return
	}
	if s.offsiteReplicatesOnOwnSchedule(domain, settings) {
		return // replicated on its own schedule, not after every backup
	}
	// The reference, not the bare string. This hook is handed whatever repository
	// the item it just backed up uses, so it is the one caller most likely to be
	// holding a NAMED repository - and the copy has to know that to narrow it to
	// this domain's snapshots. Deciding it by position meant this path never
	// narrowed at all: a one-element slice is always "index 0".
	ref := s.refFor(settings, domain, localRepo)
	if alreadyOffSite(ref) {
		log.Printf("api: offsite %s: this item's repository is remote and is already off site; not copied again", domain) //nolint:gosec // G706: domain is a fixed literal
		return
	}
	// The local backup is written by now. A cancel, the stall guard or the hour
	// cap that ended its context during the retention must not cost the fresh
	// snapshot its copy, so the copy gets a hold of its own that only the
	// process stop ends early.
	if ctx.Err() != nil {
		if s.IsShuttingDown() {
			log.Printf("api: offsite %s: not copied, BombVault is shutting down; the next copy catches up", domain) //nolint:gosec // G706: domain is a fixed literal
			return
		}
		held, cancel := backupHoldCtx(ctx)
		defer cancel()
		defer context.AfterFunc(s.StopContext(), cancel)()
		ctx = held
	}
	// The skip list of the WHOLE domain, even though this hook copies exactly one
	// repository. It is not this hook's report - it never surfaces one, it only
	// logs - it is what the destination's retention needs.
	//
	// The retention at the far end is tag-scoped PER IDENTITY over whatever the
	// destination holds, so a pass that opened one source ages the off-site copies
	// of every item in the domain. That is harmless while the other sources are
	// merely not-copied-this-pass: they still exist, so the destination is not the
	// last copy of anything. It is not harmless when one of them is gone - then the
	// only copies of that item's history are being trimmed under the off-site
	// keep-policy with nothing left to restore them from. The whole-domain pass was
	// taught that in the eighth round and this hook, its sibling, was not; on an
	// install with no separate off-site schedule this hook IS the replication, so
	// leaving it out left the defect reachable by pressing "Back up now".
	//
	// Suppressing the retention here outright would be the other mistake: those
	// installs would then never age the destination at all.
	//
	// Narrowed to the UNREACHABLE ones, and that narrowing is not only about the
	// retention. This list would otherwise also become the pass's error, and a
	// pass that deliberately copies one repository has no business reporting that
	// it did not cover the other ones - it never set out to. Handing over the
	// whole list stamped the domain's off-site run row red after every single
	// backup of an install with one switched-off repository.
	_, allSkips := s.offsiteReplicationSources(settings, domain)
	skipped := unreachableSkips(allSkips)
	defer s.relabelDomain(domain, offsiteLockReason)()
	if err := s.copyToOffsite(ctx, domain, settings, item, []domainRepoRef{ref}, skipped); err != nil {
		// domain is a fixed literal; the error is already path-scrubbed by restic.
		log.Printf("api: offsite %s: copy failed (local backup is safe): %v", domain, err)
		// The hook reports nothing else, so a replication that stopped over the
		// rules would otherwise go unnoticed.
		if errors.Is(err, errPlacementUnreadable) || errors.Is(err, errTargetsUncertain) {
			s.notifyReplicationFailed(ctx, domain, truncateRunErr(err))
		}
	}
}

// ReplicateOffsite replicates a domain's local repo to its off-site repo on
// demand — the "Replicate now" button and the scheduled off-site job. Unlike the
// post-backup hook it surfaces the error (so the UI can report it) and takes the
// domain lock to serialise with backups.
//
// It copies EVERY repository the domain's items write to (#204), not just the
// domain's own: an item pointed at a local named repository is part of this
// domain, and a "Replicate now" that quietly left it out of the off-site copy
// would report success over a gap. See offsiteReplicationSources for which
// repositories qualify and why a remote named one does not.
func (s *Service) ReplicateOffsite(ctx context.Context, domain string) error {
	settings, err := s.store.GetSettings()
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}
	if s.offsiteRepoFor(domain, settings) == "" {
		return s.noOffsiteRepoErr(domain)
	}
	if err := s.requireOwnLocation(settings, domain); err != nil {
		return err
	}
	defer s.lockDomainFor(domain, offsiteLockReason)()
	// The skip list goes IN, so the run row this opens records it too rather than
	// being stamped a success the caller then contradicts.
	sources, skipped := s.offsiteReplicationSources(settings, domain)
	err = s.copyToOffsite(ctx, domain, settings, "", sources, skipped)
	// A node that follows home's copies goes after them, and its failure is
	// the node's own alert, not home's.
	s.copyNodesOnward(ctx, settings, domain)
	return err
}

// StartReplicateOffsite kicks off an on-demand off-site replication in the
// BACKGROUND and returns immediately (#93 follow-up). The "Replicate now"
// handler used to run the copy synchronously on the HTTP request context: a
// first replication of real data easily outlives browser/proxy timeouts, and
// when the client gave up (504) the request context was cancelled — killing the
// running restic copy after a gigabyte or two. The copy now runs detached with
// its own generous ceiling; the existing off-site indicator shows it running,
// the run is recorded like any other, and a failure notifies exactly like a
// scheduled replication. Configuration errors and a busy domain still surface
// synchronously so the UI can show them.
func (s *Service) StartReplicateOffsite(domain string) error {
	settings, err := s.store.GetSettings()
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}
	if s.offsiteRepoFor(domain, settings) == "" {
		return s.noOffsiteRepoErr(domain)
	}
	if _, err := s.ownRepoFor(settings, domain); err != nil {
		return err
	}
	unlock, ok := s.tryLockDomainFor(domain, offsiteLockReason)
	if !ok {
		return s.busyErr(domain, errDomainBusy)
	}
	if err := s.replicationWouldRun(settings, domain); err != nil {
		unlock()
		return err
	}
	go func() {
		defer s.recoverOperation("offsite replicate: "+domain, nil, func(msg string) {
			s.failStuckRun(domainRunTargetID(domain), msg)
		})
		defer unlock()
		// Detached from the HTTP request on purpose; the ceiling only guards
		// against a copy that hangs forever on a dead link.
		ctx, cancel := context.WithTimeout(context.Background(), 24*time.Hour)
		defer cancel()
		settings, err := s.store.GetSettings()
		if err != nil {
			log.Printf("api: offsite %s: replicate start: %v", domain, err) //nolint:gosec // G706: domain is a fixed literal
			return
		}
		sources, skipped := s.offsiteReplicationSources(settings, domain)
		err = s.copyToOffsite(ctx, domain, settings, "", sources, skipped)
		s.copyNodesOnward(ctx, settings, domain)
		if err != nil {
			log.Printf("api: offsite %s: manual replication failed: %v", domain, err) //nolint:gosec // G706: domain is a fixed literal
			s.notifyReplicationFailed(ctx, domain, truncateRunErr(err))
		}
	}()
	return nil
}

// errReplicationPaused and errNothingToCopy are the passes copyToOffsite ends
// without a run, which a replication somebody started says up front.
var (
	errReplicationPaused = errors.New("off-site copies of this section wait for your decision about backups from before this database, so nothing was started")
	errNothingToCopy     = errors.New("this section's own folder is switched off and its backups go straight to its storage locations, so there is nothing to copy")
)

// replicationWouldRun reports why a pass over the domain would end at once
// without copying or recording anything, nil when it would run.
func (s *Service) replicationWouldRun(settings store.Settings, domain string) error {
	sources, _ := s.offsiteReplicationSources(settings, domain)
	if _, nothing := s.skipOwnCopySource(domain, sources); nothing {
		return errNothingToCopy
	}
	if p, err := s.readPlacement(settings, domain); err == nil && p.State.Paused() {
		return errReplicationPaused
	}
	return nil
}

// ScheduledReplicateOffsite runs a scheduled off-site replication and, unlike the
// interactive ReplicateOffsite (whose error the UI surfaces directly), NOTIFIES on
// failure. A scheduled replication that silently failed would let the off-site
// copy rot unseen — the scorecard's currency check would only catch it later — so
// a scheduled failure alerts immediately. Best-effort notify; the error is still
// returned for the scheduler log.
func (s *Service) ScheduledReplicateOffsite(ctx context.Context, domain string) error {
	// Detached upper bound so a copy wedged on a dead link can't hold the domain
	// lock forever and block subsequent backups (mirrors the manual
	// StartReplicateOffsite ceiling). SkipIfStillRunning stops the NEXT run from
	// piling on; this stops the current one from hanging indefinitely.
	ctx, cancel := context.WithTimeout(ctx, 24*time.Hour)
	defer cancel()
	err := s.ReplicateOffsite(ctx, domain)
	if err != nil {
		s.notifyReplicationFailed(ctx, domain, truncateRunErr(err))
	}
	return err
}

// notifyReplicationFailed sends a best-effort alert when a SCHEDULED off-site
// replication fails (the off-site copy is not current). Mirrors
// notifyOverBudget/notifyProtectionLost's policy gate + Unraid fan-out; a no-op
// when notifications are off.
func (s *Service) notifyReplicationFailed(ctx context.Context, domain, detail string) {
	c, err := s.NotifyConfig()
	if err != nil || !c.Active() {
		return
	}
	subject := "Off-site replication FAILED for " + domain
	msg := fmt.Sprintf("The scheduled off-site replication for %s failed, so the off-site copy is not current: %s", domain, detail)
	notify.Send(ctx, c, domain, notify.Event{Title: "BombVault: " + subject, Message: msg})
}

// TestOffsite probes a domain's off-site repo without modifying it, so the UI can
// tell the user whether the configured location is a reachable, initialised restic
// repository BEFORE relying on it. It uses the SAME probe EnsureRepo uses to detect
// an existing repo — `restic cat config` (ResticEngine.RepoOpensErr) — trying both
// encryption modes, so a repo created under the opposite Encryption setting
// counts as reachable and initialised and comes with otherEncryptionErr.
//
// reachable reports the repo could be opened at all; initialized that it is a real
// restic repository. A REMOTE repo that is reachable but has never been replicated
// to yet fails `cat config` with restic's "repository does not exist" — the SAME
// signal isRepoUninitialized/listSnapshots already treat as "reachable, just empty"
// (issue #117) rather than a genuine failure, so TestOffsite applies the same check
// and reports reachable=true, initialized=false, err=nil for it (the UI's existing
// "uninitialized" warning state — BombVault creates the repo on the first
// replication, this is expected, not an error; issue #130). A local folder on
// mounted storage that holds no repository yet answers the same. Any OTHER probe failure
// (a bad rclone remote type, wrong credentials, a backend that refuses the
// connection, ...) is a genuine reachability failure: reported as neither reachable
// nor initialised, with err carrying the primary mode's probe failure instead of a
// bare false/false — the handler scrubs it before it reaches the client. An
// unconfigured off-site repo for the domain is also an error.
func (s *Service) TestOffsite(ctx context.Context, domain string) (reachable, initialized bool, err error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return false, false, fmt.Errorf("read settings: %w", err)
	}
	loc := s.offsiteRepoFor(domain, settings)
	if loc == "" {
		return false, false, s.noOffsiteRepoErr(domain)
	}
	repo, err := s.resolveRepo(loc)
	if err != nil {
		return false, false, err
	}
	mode := s.ModeFor(settings)
	field, ok, err := s.store.FieldOffsiteTarget(domain)
	if err != nil {
		return false, false, fmt.Errorf("read off-site target: %w", err)
	}
	if ok && field.Repo == loc {
		mode = s.offsiteModeForTarget(settings, field)
	}
	return s.probeOffsiteRepo(ctx, repo, mode)
}

// TestOffsiteTarget runs the SAME probe as TestOffsite against ONE off-site
// destination addressed by id, so every additional target can be verified on its
// own. TestOffsite only ever probes a domain's PRIMARY target, which let an
// extra destination stay silently broken behind a green "Test connection"
// (issue #138). The target's own S3 storage class is applied
// (offsiteModeForTarget) exactly as replication does.
//
// An unknown id is an error rather than a fallback to the primary: a test that
// silently probed something ELSE is precisely the failure mode being fixed here.
func (s *Service) TestOffsiteTarget(ctx context.Context, id string) (reachable, initialized bool, err error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return false, false, fmt.Errorf("read settings: %w", err)
	}
	target, ok, err := s.store.GetOffsiteTarget(id)
	if err != nil {
		return false, false, fmt.Errorf("read off-site target: %w", err)
	}
	if !ok {
		return false, false, errors.New("no such off-site target")
	}
	if target.Repo == "" {
		return false, false, errors.New("this off-site target has no repository configured")
	}
	repo, err := s.resolveRepo(target.Repo)
	if err != nil {
		return false, false, err
	}
	return s.probeOffsiteRepo(ctx, repo, s.offsiteModeForTarget(settings, target))
}

// probeOffsiteRepo is the shared reachable/initialised probe behind TestOffsite
// and TestOffsiteTarget: it opens an ALREADY-RESOLVED repo read-only in both
// encryption modes and classifies the outcome. See TestOffsite for the full
// contract of the three results.
func (s *Service) probeOffsiteRepo(ctx context.Context, repo string, mode restic.Mode) (reachable, initialized bool, err error) {
	// Bound each probe so a dead backend fails fast instead of hanging the
	// request (cat config over an unreachable REST server can otherwise stall).
	// PER attempt, not shared: a cold sftp connection over a VPN (Tailscale
	// tunnel + host-key pinning) can eat a shared budget on the first try and
	// leave the second probe zero time — reporting a reachable repo as
	// unreachable (#93).
	probe := func(m restic.Mode) error {
		pctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return s.engine.RepoOpensErr(pctx, repo, m)
	}
	primaryErr := probe(mode)
	if primaryErr == nil {
		return true, true, nil
	}
	// Opens only under the opposite encryption mode: the repo is there, but no
	// backup or copy can ever be written into it, so a test that answers green
	// here would be contradicted by every run.
	if probe(s.oppositeMode(mode)) == nil {
		return true, true, &otherEncryptionErr{encrypted: !mode.Encrypted}
	}
	if err := refusalOf(primaryErr); err != nil {
		return false, false, err
	}
	// A reachable REMOTE destination that simply has no repository yet (no
	// replication has run) is not a failure — same signal listSnapshots already
	// treats as "empty, not fatal" (#117). Report it as the UI's uninitialized
	// state instead of a fatal error (#130).
	// One that held a repository before is the exception, which no copy fills
	// until the user says so.
	if restic.IsRemoteRepo(repo) && isRepoUninitialized(primaryErr) {
		if s.recordedEstablishment(repo) == repoWasEstablished {
			return true, false, s.remoteRepoGone(repo)
		}
		return true, false, nil
	}
	// The same goes for a folder on mounted storage, unless it held a
	// repository that a share mounting late hides now.
	if localRepoMissing(repo) {
		if s.repoEstablished(repo) && !s.destinationMounted(repo) {
			return false, false, ErrBackupPathNotMounted
		}
		if s.restoreTargetMounted(repo) {
			return true, false, nil
		}
	}
	// Neither mode opened and it's not the uninitialized case — surface the primary
	// mode's failure (the user's actual configured encryption setting) instead of a
	// silent false/false, so the UI can show the real reason (issue: roachman,
	// off-site "not reachable" with no detail).
	//
	// This is the one place that holds the repository URL and the credentials it
	// was tried with at the same time, so a 401 whose cause is the two disagreeing
	// gets named here rather than guessed at downstream (#194).
	if named := restPathUserMismatch(primaryErr, repo, mode.Env); named != nil {
		return false, false, named
	}
	return false, false, primaryErr
}

// errRepoWrongKey marks a location that holds a restic repository this
// instance's key does not open: another instance's, or one made under a
// different APP_KEY. Initialising there would fail at best.
var errRepoWrongKey = errors.New("a restic repository already exists here and this instance's key does not open it; " +
	"choose an empty location, or the APP_KEY it was created with")

// otherEncryptionErr is a repository that opens only in the encryption mode
// this instance does not write. The Encryption setting changed since it was
// made, which setting it back undoes, or another instance made it, where that
// would only lock out every repository of this one.
type otherEncryptionErr struct{ encrypted bool }

func (e *otherEncryptionErr) Error() string {
	return fmt.Sprintf("this repository was created %s and this instance writes %s backups, so restic cannot use it. "+
		"Point this backup at a new, empty location. If the Encryption setting was changed since the repository "+
		"was made, setting it back to %s opens it again",
		encryptionWord(e.encrypted), encryptionWord(!e.encrypted), enabledWord(e.encrypted))
}

// errRemoteRepoGone marks a remote location that held a repository and holds
// none now, which BombVault does not fill with a new, empty one on its own.
var errRemoteRepoGone = errors.New("the repository that was at this location is gone, or the disk behind it is not mounted on the server, " +
	"so no new, empty one was created there. Mount it again, or start a new repository there from the storage location's page")

// errBucketMissing marks a location whose S3 server says its bucket does not
// exist. A new repository there would hide a bucket name typed wrong or a bucket
// that went missing, so the user is told instead.
var errBucketMissing = errors.New("this bucket does not exist on the server, so nothing was created or copied there. " +
	"Create the bucket on the server, or choose one that exists")

// errRepoUnopened marks a repository restic reported as created that still does
// not open, so nothing may be pointed at it.
var errRepoUnopened = errors.New("the repository was set up but does not open")

// isWrongKey reports whether a restic open failure means the repository is
// there and the password or key does not fit it.
func isWrongKey(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "wrong password or no key found")
}

// unreachableMarkers name failures to connect to a remote backend at all.
var unreachableMarkers = []string{
	"dial tcp", "no route to host", "connection refused", "network is unreachable",
	"no such host", "i/o timeout", "temporary failure in name resolution",
}

// refusalOf is the refusal a user can put right behind a restic failure, nil for
// any other failure.
func refusalOf(err error) error {
	switch {
	case errors.Is(err, restic.ErrBucketMissing):
		return errBucketMissing
	case isWrongKey(err):
		return errRepoWrongKey
	}
	return nil
}

// isUnreachable reports whether a restic open failure means the backend's host
// could not be reached, which says nothing about what the location holds.
func isUnreachable(err error) bool {
	return err != nil && containsAny(strings.ToLower(err.Error()), unreachableMarkers)
}

// EnsureRepo makes sure the restic repo at repo is ready to use with the
// configured encryption mode. It is idempotent and reconciles the mode:
//
//   - opens with mode                  → exists and consistent; nothing to do
//   - opens only with the opposite mode → otherEncryptionErr, a clear,
//     actionable error instead of every later restic call failing cryptically
//   - is there but refuses the key      → errRepoWrongKey, never an init over it
//   - opens with neither mode          → not initialised yet, so create it
//
// The probe is `restic cat config` (cheap, needs no lock). Telling a real mode
// mismatch apart from a not-yet-created repo is what stops a flipped Encryption
// setting from silently breaking backups (issue #14).
func (s *Service) EnsureRepo(ctx context.Context, repo string, mode restic.Mode) error {
	_, err := s.ensureRepo(ctx, repo, mode)
	return err
}

// ensureRepo is EnsureRepo, and also reports whether the repository opened at
// the end, which a caller about to save a pointer to it needs to know.
func (s *Service) ensureRepo(ctx context.Context, repo string, mode restic.Mode) (bool, error) {
	// Under a locked backup key the repository would be probed, and a missing
	// one created, with a password that is not its own.
	if _, err := s.backupKey(); err != nil {
		return false, err
	}
	if s.inHostMemory(repo) {
		return false, errRepoInHostMemory{}
	}
	remote := remoteOfRcloneRepo(repo)
	if remote != "" && s.restingSignIns.resting(remote, time.Now()) {
		return false, errSignInResting{remote: remote}
	}
	if s.engine.RepoOpens(ctx, repo, mode) {
		s.markRepoEstablished(repo) // remember it for the not-mounted guard (#55)
		return true, nil
	}
	// A repo that opens under the other encryption mode exists. Init would only
	// fail on it, and every later backup with it.
	if s.engine.RepoOpens(ctx, repo, s.oppositeMode(mode)) {
		return false, &otherEncryptionErr{encrypted: !mode.Encrypted}
	}
	// Only a location that fails to open is asked why, so the probe costs
	// nothing on the runs where the repository is there.
	openErr := s.engine.RepoOpensErr(ctx, repo, mode)
	if isWrongKey(openErr) {
		return false, errRepoWrongKey
	}
	// An init against a host that does not answer only fails again, with a
	// message that reads as if the location were empty.
	if isUnreachable(openErr) {
		return false, fmt.Errorf("could not reach the repository, so nothing was created there: %w", openErr)
	}
	if remote != "" && errors.Is(openErr, restic.ErrSignInRefused) {
		s.restingSignIns.rest(remote, time.Now())
		return false, errSignInResting{remote: remote, cause: openErr}
	}
	if errors.Is(openErr, restic.ErrBucketMissing) {
		return false, errBucketMissing
	}
	// A remote server answers for a folder whose disk did not mount as if it
	// were empty, and a new repository there would take the copies until the
	// disk is back and hides it again. Only the user can say it is gone for good.
	if restic.IsRemoteRepo(repo) && isRepoUninitialized(openErr) && s.recordedEstablishment(repo) == repoWasEstablished {
		return false, s.remoteRepoGone(repo)
	}
	// Opens with neither mode → not initialised (a brand-new location) OR its
	// backing store vanished. Local repos need their directory; remote backends do not.
	if !restic.IsRemoteRepo(repo) {
		// #55/#120: a repo was established here before but its `config` is now
		// missing. Two very different causes:
		//   - The backing store vanished (typically a remote share that mounts
		//     after the container started, so it is invisible right now). A
		//     re-init would write an empty repo that shadows the real backups
		//     once the share reappears, so it is refused as "not mounted" (#55).
		//   - The destination is present, writable, and mounted, but this repo is
		//     legitimately not there yet, e.g. a phantom marker from a pre-mount
		//     init on a UD disk that mounted over it later (#120). The marker is
		//     permanent, so the healthy disk has to be recognised and the repo
		//     established on it again.
		// destinationMounted (kernel mount table, not a stat/write probe) tells the
		// two apart: an unmounted mountpoint dir is often still writable.
		if localRepoMissing(repo) && s.repoEstablished(repo) {
			if !s.destinationMounted(repo) {
				return false, ErrBackupPathNotMounted
			}
			s.clearRepoEstablished(repo)
		}
		// The marker guard above keeps this from creating a directory over an
		// established repo that is only unmounted.
		if err := paths.EnsureDir(repo); err != nil {
			return false, fmt.Errorf("ensure repo dir: %w", err)
		}
	}
	if err := s.engine.Init(ctx, repo, mode); err != nil {
		// Another run may have created it in the meantime.
		if s.engine.RepoOpens(ctx, repo, mode) {
			s.markRepoEstablished(repo)
			return true, nil
		}
		return false, fmt.Errorf("init repo: %w", err)
	}
	// Mark established only when the repo verifiably opens now, so the
	// not-mounted guard can only trip on a location that held a repo.
	if !s.engine.RepoOpens(ctx, repo, mode) {
		return false, nil
	}
	s.markRepoEstablished(repo)
	return true, nil
}

// ErrBackupPathNotMounted is returned when a LOCAL backup repo BombVault
// previously established is now unreadable — typically a remote share (e.g. under
// /mnt/remotes) that mounts AFTER the container started, so it stays invisible to
// the running container until the mount is restored. BombVault refuses to
// re-initialise an empty repo over it (which would shadow the real backups) and
// surfaces this instead of a misleading "no backups" (#55).
var ErrBackupPathNotMounted = errors.New("backup path is not mounted yet: a remote backup share may mount late at boot; it recovers once the mount is available (restart BombVault if it persists)")

// markRepoEstablished records a repo that was created or opened. For a local
// one it tells a later open failure apart from a fresh location (#55); for
// every one it shows an undo of an adopted key that the key is in use.
func (s *Service) markRepoEstablished(repo string) {
	if err := s.store.MarkRepoEstablished(repo); err != nil {
		log.Printf("api: mark repo established: %v", err)
	}
}

// clearRepoEstablished removes the established marker for a LOCAL repo, used when
// the destination is confirmed mounted but the repo legitimately is not there yet
// (a stale/phantom pre-mount marker, #120). A remote one keeps its marker until
// the user starts over there (startOverAt). Best-effort.
func (s *Service) clearRepoEstablished(repo string) {
	if restic.IsRemoteRepo(repo) {
		return
	}
	if err := s.store.ClearRepoEstablished(repo); err != nil {
		log.Printf("api: clear repo established: %v", err)
	}
}

// repoEstablishment is the three-way answer to "was this LOCAL repository ever
// established?". The third value exists because the THREE callers that decide
// whether to REPORT a missing repository - reposThatExist,
// offsiteReplicationSources and discoverNamesAcrossRepos - need to tell "it was
// never created, so nothing is missing" apart from "the store could not say",
// and a bool cannot
// carry that: repoEstablished's false-on-error is the right default for
// EnsureRepo, where false means "go ahead and init", and the wrong one here,
// where it means "stay silent about a repository that may hold every backup".
type repoEstablishment int

const (
	repoNeverEstablished repoEstablishment = iota
	repoWasEstablished
	repoEstablishmentUnknown
)

// repoEstablishmentOf answers the question with its uncertainty intact. Remote
// repositories have no local backing store to vanish, so they are never tracked
// and answer "never".
func (s *Service) repoEstablishmentOf(repo string) repoEstablishment {
	if restic.IsRemoteRepo(repo) {
		return repoNeverEstablished
	}
	return s.recordedEstablishment(repo)
}

// recordedEstablishment is what the store remembers about a repository, remote
// ones included: a bucket restic finds empty but that held backups before is
// gone, not new.
func (s *Service) recordedEstablishment(repo string) repoEstablishment {
	ok, err := s.store.IsRepoEstablished(repo)
	if err != nil {
		// ONE retry before giving up. The failure this guards against is a local
		// SQLite read losing a race with a concurrent write, which the next
		// attempt almost always wins - and the cost of not retrying is a nightly
		// verify, prune, unlock and drill all reporting failure over a repository
		// that holds nothing and never did, because "could not tell" is reported
		// rather than swallowed. Reporting is the right default; making the
		// operator chase a share that is fine is not.
		if ok, err = s.store.IsRepoEstablished(repo); err != nil {
			log.Printf("api: is repo established (twice): %v", err)
			return repoEstablishmentUnknown
		}
	}
	if ok {
		return repoWasEstablished
	}
	return repoNeverEstablished
}

// repoEstablished reports whether a LOCAL repo destination was previously
// established. False for remote repos and on any store error (never blocks) —
// the permissive default EnsureRepo wants. A caller deciding whether to report
// a missing repository wants repoEstablishmentOf instead.
func (s *Service) repoEstablished(repo string) bool {
	return s.repoEstablishmentOf(repo) == repoWasEstablished
}

// oppositeMode returns mode with its encryption flag flipped, preserving backend
// credentials (Env). The encrypted variant carries the APP_KEY-derived repo
// password so a probe can actually open an encrypted repo; the unencrypted
// variant clears it.
func (s *Service) oppositeMode(mode restic.Mode) restic.Mode {
	o := mode
	o.Encrypted = !mode.Encrypted
	if o.Encrypted {
		o.Password = s.backupPassword()
	} else {
		o.Password = ""
	}
	return o
}

// enabledWord renders an Encryption setting state in the UI's wording.
func enabledWord(encrypted bool) string {
	if encrypted {
		return "enabled"
	}
	return "disabled"
}

// encryptionWord renders a repository's actual encryption mode.
func encryptionWord(encrypted bool) string {
	if encrypted {
		return "encrypted"
	}
	return "unencrypted"
}

// resolveAppdataPaths returns the CONTAINER-VISIBLE paths to back up for a
// container. Docker reports bind-mount sources as HOST paths (e.g.
// /mnt/user/appdata/<x>/data); BombVault reaches them only through the broad host
// mount (HostSourceRoot mounted at HostMountRoot — e.g. host /mnt → container
// /host/user, so host /mnt/user/appdata/x is reachable at /host/user/user/appdata/x).
// We TRANSLATE every matched bind source from the host root to the container
// mount root and back up the real, correctly cased path — not a guess. A bind is
// kept when its host source contains ANY of the configured data-root segments
// (s.cfg.DataRootSegments, default ["appdata"] — see config.DataRootSegments) as
// a full path segment, OR the container carries a truthy "bombvault.data" label
// (see bombvaultDataLabelTruthy), which forces EVERY bind mount in regardless of
// segment match — the documented escape hatch for a layout neither the segment
// filter nor the compose convention below catches (e.g. "/srv/plex/config" with
// no compose project). Media libraries, the flash, /etc/localtime and other
// non-matching shares are skipped.
//
// A named-volume mount (Type=="volume") is kept UNCONDITIONALLY, no segment
// filter — a named volume is persistent-by-construction, with no equivalent of
// a throwaway bind mount. Its resolved host path (Source, filled in by
// dockercli's Inspect from the daemon's own report or, failing that, a
// VolumeInspect fallback) goes through the SAME translate-and-check as a bind
// source, so an unreachable volume mountpoint is skipped exactly like an
// unreachable bind, and a volume that resolves to the same container path as an
// already-recorded bind is deduped. This fixes the majority case on non-Unraid
// hosts: a container using only Docker Compose named volumes previously
// produced zero discovered data paths.
//
// The standard Docker Compose "com.docker.compose.project.working_dir" label
// (see composeProjectDataDir), present on every container Compose creates, is
// added as an ADDITIONAL candidate independent of whether any bind matched —
// always-on, not behind a config flag, since it costs nothing when absent.
//
// Every candidate (segment-matched binds, the compose working dir, label-
// override binds, and volumes) is deduplicated against every other by cleaned
// absolute container path.
//
// Fallback (nothing matched above): the platform's conventional appdata path
// for <name> (Unraid: /mnt/user/appdata/<name>; generic: none), translated if
// reachable — see platform.Platform.AppdataFallback.
func (s *Service) resolveAppdataPaths(name string, in model.Inspect) []string {
	mountRoot := path.Clean(s.cfg.HostMountRoot) // its container path, e.g. /host/user

	segments := s.cfg.DataRootSegments
	labelOverride := bombvaultDataLabelTruthy(in.Config.Labels)

	var out []string
	seen := map[string]bool{}
	for _, m := range in.Mounts {
		if m.Type == "volume" {
			if m.Source == "" {
				continue // daemon (and the VolumeInspect fallback) couldn't resolve it
			}
			if container, ok := s.toContainerPath(m.Source); ok && !seen[container] {
				out = append(out, container)
				seen[container] = true
			}
			continue
		}
		if m.Source == "" {
			continue
		}
		if !matchesAnyDataRootSegment(path.Clean(m.Source), segments) && !labelOverride {
			continue // no configured data-root segment, and no per-container override
		}
		if container, ok := s.toContainerPath(m.Source); ok && !seen[container] {
			out = append(out, container)
			seen[container] = true
		}
	}

	// The Docker Compose project working directory is NOT here any more. It
	// belongs to the STACK, and is backed up once per project by backupStackDir
	// rather than once per member.
	// -------------------------------------------------------------------------
	// It used to be an always-on candidate on every member, which is correct
	// about what needs backing up and wrong about how often. restic deduplicates
	// the stored bytes, so a five-service stack cost one copy on disk and looked
	// free; what it did not deduplicate is the READING. Every member walked,
	// chunked and hashed the whole project directory on every run, so the CPU
	// cost scaled with the number of services while the stored size did not.
	// Measured on a two-service stack: the project folder appeared in both
	// members' snapshot paths, and the second member reported 0 new bytes after
	// spending the same time computing them.
	//
	// Reported as container backups getting slower and hotter after v8.0.0
	// (issue #189), which is exactly when the compose directory was added here.
	//
	// A member whose ONLY data was the project directory therefore ends up with
	// no paths of its own. That is honest rather than broken: the data is in the
	// stack's snapshot, and stackDirFor lets the UI and the restore path say so.

	if len(out) == 0 {
		// Last resort: the platform's conventional appdata dir for this
		// container — but ONLY if it actually exists. A container with no
		// appdata mount, no such folder, and no platform convention (empty
		// AppdataFallback, e.g. on generic) is stateless: default to an empty
		// selection (config-only backup) rather than a phantom folder that
		// shows as selected yet backs up nothing.
		if hostCand := s.platformFn().AppdataFallback(mountRoot, name); hostCand != "" {
			cand, ok := s.toContainerPath(hostCand)
			if !ok {
				cand = path.Join(mountRoot, "appdata", name)
			}
			if _, err := os.Stat(cand); err == nil { //nolint:gosec // G703: cand is HostMountRoot + "appdata" + a validated container name, not raw user input
				out = append(out, cand)
			}
		}
	}
	return out
}

// dataOutsideHostMount returns the host sources of the container's bind mounts
// that look like data but cannot be read through Host Data: the path is not under
// HostSourceRoot, or it is and the translated path does not exist here. Docker
// creates a missing bind source, so a path it reports that BombVault cannot see
// lies on storage the host mount does not carry, such as TrueNAS ixVolume data
// under /mnt/.ix-apps. System mounts (/etc/localtime, the Docker socket) are not
// data and stay out. A Compose project's own folder outside Host Data counts, as
// no stack backup reaches it. A Docker volume is data wherever it lives, and the
// daemon's own volumes under /var/lib/docker are out of reach of a Host Data
// at /mnt. An anonymous volume stays out, and so does a mount that one of the
// container's exclude lines covers by either of its paths: the user has said
// that folder need not be backed up.
func (s *Service) dataOutsideHostMount(ctx context.Context, in model.Inspect, excludes []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range s.unreachableDataMounts(in) {
		if isAnonymousVolume(m) || s.excludesMount(excludes, m) {
			continue
		}
		src := path.Clean(m.Source)
		if !seen[src] {
			seen[src] = true
			out = append(out, src)
		}
	}
	if folder, ok := s.projectFolder(ctx, in.Config.Labels); ok && !isSystemPath(folder) {
		_, inHostData := s.toContainerPath(folder)
		if !inHostData && !seen[folder] && !slices.ContainsFunc(excludes, func(line string) bool { return s.excludeNamesHostSource(line, folder) }) {
			out = append(out, folder)
		}
	}
	sort.Strings(out)
	return out
}

// partitionDataOutside splits what dataOutsideHostMount found into folders outside
// Host Data and folders inside it that are not there right now, which take
// different fixes.
func (s *Service) partitionDataOutside(unreachable []string) (outside, missing []string) {
	for _, src := range unreachable {
		if _, inHostData := s.toContainerPath(src); inHostData {
			missing = append(missing, src)
		} else {
			outside = append(outside, src)
		}
	}
	return outside, missing
}

// isSystemPath reports whether a bind source belongs to the operating system
// rather than to an app's data. The host root itself counts: monitoring apps
// mount it read-only to look at the disks.
func isSystemPath(src string) bool {
	if src == "/" {
		return true
	}
	for _, root := range []string{"/bin", "/boot", "/dev", "/etc", "/lib", "/lib64", "/proc", "/run", "/sbin", "/sys", "/tmp", "/usr", "/var"} {
		if src == root || strings.HasPrefix(src, root+"/") {
			return true
		}
	}
	return false
}

// underComposeProject reports whether a bind source lies in the container's
// Compose project folder, which holds that stack's data wherever it is.
func underComposeProject(src string, labels map[string]string) bool {
	project, ok := composeProjectDataDir(labels)
	if !ok {
		return false
	}
	return isUnderAny(src, []string{path.Clean(project)})
}

// unreachableDataMounts returns the mounts behind dataOutsideHostMount before
// any exclude line is applied.
func (s *Service) unreachableDataMounts(in model.Inspect) []model.Mount {
	labelOverride := bombvaultDataLabelTruthy(in.Config.Labels)
	var out []model.Mount
	for _, m := range in.Mounts {
		if (m.Type != "bind" && m.Type != "volume") || m.Source == "" {
			continue
		}
		src := path.Clean(m.Source)
		if m.Type == "bind" && !labelOverride && !matchesAnyDataRootSegment(src, s.cfg.DataRootSegments) && !strings.HasPrefix(src, "/mnt/") &&
			isSystemPath(src) && !underComposeProject(src, in.Config.Labels) {
			continue
		}
		if cp, ok := s.toContainerPath(src); ok {
			if _, err := os.Stat(cp); err == nil || !errors.Is(err, fs.ErrNotExist) { //nolint:gosec // G703: cp is a mount source translated under the host mount, not raw user input
				continue
			}
		}
		out = append(out, m)
	}
	return out
}

// excludesMount reports whether one of the exclude lines leaves the mount m
// out, by its path in the container or by its host path.
func (s *Service) excludesMount(excludes []string, m model.Mount) bool {
	return slices.ContainsFunc(excludes, func(line string) bool {
		return excludeCoversMount(line, m.Destination) || s.excludeNamesHostSource(line, m.Source)
	})
}

// excludeCoversMount reports whether an exclude line names the mount at dest,
// or a folder above it, as a path inside the container. A bare name or "/"
// would cover every mount there is, so neither counts.
func excludeCoversMount(line, dest string) bool {
	clean := path.Clean(strings.TrimSpace(line))
	if !strings.HasPrefix(clean, "/") || clean == "/" {
		return false
	}
	d := path.Clean(dest)
	return d == clean || strings.HasPrefix(d, clean+"/")
}

// excludeNamesHostSource reports whether an exclude line names src, the host
// path of a mount BombVault cannot reach, or a folder above it. The line must
// not reach anything restic could match: "/", a folder at or above Host Data
// or its mount point, a path inside the mount point, and a path under Host
// Data that exists here all name more than that mount.
func (s *Service) excludeNamesHostSource(line, src string) bool {
	clean := path.Clean(strings.TrimSpace(line))
	if !strings.HasPrefix(clean, "/") || clean == "/" || !isUnderAny(path.Clean(src), []string{clean}) {
		return false
	}
	mountRoot, srcRoot := path.Clean(s.cfg.HostMountRoot), path.Clean(s.cfg.HostSourceRoot)
	if isUnderAny(mountRoot, []string{clean}) || isUnderAny(srcRoot, []string{clean}) || isUnderAny(clean, []string{mountRoot}) {
		return false
	}
	if cp, ok := s.toContainerPath(clean); ok {
		if _, err := os.Stat(cp); !errors.Is(err, fs.ErrNotExist) { //nolint:gosec // G703: cp is the line translated under the host mount and only checked for existence
			return false
		}
	}
	return true
}

// isAnonymousVolume reports whether m is a volume Docker named itself, with
// the 64 hex digits it gives a folder the image declares and nothing mapped.
// Such a folder is the image's scratch space far more often than data someone
// keeps, so the backup does not warn about it.
func isAnonymousVolume(m model.Mount) bool {
	return m.Type == "volume" && len(m.Name) == 64 && strings.Trim(m.Name, "0123456789abcdef") == ""
}

// hasSegment reports whether slash-separated path p contains seg as a full path
// segment, ignoring case, so "/DATA/AppData/x" matches "appdata" but
// "/mnt/appdataX" does not.
func hasSegment(p, seg string) bool {
	for _, s := range strings.Split(p, "/") {
		if strings.EqualFold(s, seg) {
			return true
		}
	}
	return false
}

// matchesAnyDataRootSegment reports whether path p contains ANY of the given
// data-root segments as a full path segment (hasSegment applied once per
// configured candidate — see config.DataRootSegments).
func matchesAnyDataRootSegment(p string, segments []string) bool {
	for _, seg := range segments {
		if hasSegment(p, seg) {
			return true
		}
	}
	return false
}

// bombvaultDataLabelTruthy reports whether a container opted ALL of its bind
// mounts into resolveAppdataPaths via the "bombvault.data" label — the
// documented per-container escape hatch for a data layout neither the
// configured segment filter nor composeProjectDataDir catches (e.g.
// "/srv/plex/config" with no compose project). Truthy means the label is
// PRESENT and its trimmed value is neither empty nor "false"
// (case-insensitive) — so "true", "1", "yes", or any other non-empty,
// non-"false" value all opt in; an absent label, or an explicit "false"/""
// value, opts out. A container that never sets the label is unaffected either
// way, which is what keeps the Unraid-default behavior unchanged.
func bombvaultDataLabelTruthy(labels map[string]string) bool {
	v, ok := labels["bombvault.data"]
	if !ok {
		return false
	}
	v = strings.TrimSpace(v)
	return v != "" && !strings.EqualFold(v, "false")
}

// composeProjectDataDir reads the standard Docker Compose
// "com.docker.compose.project.working_dir" label — present on every container
// Compose creates — off a container's Config.Labels and returns it as an
// additional host-path candidate for resolveAppdataPaths (translated and
// containment-checked the same way as a bind source), independent of whether
// any bind mount matched the configured segments. Follows the discovery
// pattern used by Nautical Backup. Returns ("", false) when the label is
// absent or its value is empty after trimming.
func composeProjectDataDir(labels map[string]string) (string, bool) {
	dir := strings.TrimSpace(labels["com.docker.compose.project.working_dir"])
	if dir == "" {
		return "", false
	}
	return dir, true
}

// hostPathsIn writes the paths a message names below HostMountRoot as the
// host knows them.
func (s *Service) hostPathsIn(msg string) string {
	if s == nil {
		return msg
	}
	mountRoot, srcRoot := path.Clean(s.cfg.HostMountRoot), path.Clean(s.cfg.HostSourceRoot)
	if mountRoot == "." || mountRoot == "/" || mountRoot == srcRoot {
		return msg
	}
	return strings.ReplaceAll(msg, mountRoot+"/", strings.TrimSuffix(srcRoot, "/")+"/")
}

// toHostPath is the inverse of toContainerPath, so /host/user/appdata/x maps
// back to /mnt/appdata/x. A path outside HostMountRoot comes back unchanged.
func (s *Service) toHostPath(cp string) string {
	if rest, ok := below(path.Clean(cp), path.Clean(s.cfg.HostMountRoot)); ok {
		return path.Join(s.cfg.HostSourceRoot, rest)
	}
	return cp
}

// MountInfo describes one of a container's bind mounts, or a volume BombVault
// cannot reach, for the backup-folder selector in the UI.
type MountInfo struct {
	Source    string `json:"source"`              // host path (shown to the user)
	Dest      string `json:"dest"`                // in-container mount point
	Selected  bool   `json:"selected"`            // currently included in the backup
	IsAppdata bool   `json:"isAppdata"`           // auto-detected appdata default
	Reachable bool   `json:"reachable"`           // reachable under the host mount (backable)
	Anonymous bool   `json:"anonymous,omitempty"` // an anonymous Docker volume, which the backup does not warn about
	ViaView   bool   `json:"viaView,omitempty"`   // a volume outside the host mount that the backup reads through a view
}

// CustomPath is a selected backup folder that does not correspond to a current
// bind mount (a manually added path, or an appdata folder for a container whose
// mount is gone). Exists reports whether it is still present under the host mount,
// so the UI can flag a stored-but-missing path ("no data folder detected")
// instead of showing it as a selected folder that backs up nothing (issue #115).
type CustomPath struct {
	Path   string `json:"path"`   // host path (shown to the user)
	Exists bool   `json:"exists"` // still present under the host mount
}

// ContainerMounts returns the container's bind mounts and the volumes it cannot
// reach, annotated for the folder selector, the selected custom paths that
// match no mount with whether each still exists, the stored exclusions, and
// the per-root CACHEDIR.TAG toggles (nil when never set), all in host form.
// The selection is the stored explicit choice, or the automatic appdata
// default when none is configured.
func (s *Service) ContainerMounts(ctx context.Context, name string) ([]MountInfo, []CustomPath, []string, map[string]bool, error) {
	in, err := s.docker.Inspect(ctx, name)
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("inspect container: %w", err)
	}

	auto := s.resolveAppdataPaths(name, in)
	tg, _ := s.store.GetTargetByContainer(name) // absent target → zero value, no selection
	effective := tg.SelectedPaths
	if len(effective) == 0 {
		effective = auto
	}
	// Split the entry classes BEFORE anything consumes the list (01-RESEARCH.md
	// R4, Pitfall 3): includes drive Selected, the auto fallback above and the
	// custom loop below; a raw "!-prefixed entry fed to any of them would
	// render as a phantom custom path with Exists:false — toHostPath passes the
	// prefixed container path through unchanged, so the UI would show a stale
	// /host/... entry that backs up nothing. The split decodes via
	// SplitExclusion so the prefix semantics stay owned by selection.go (D-02).
	// The auto-detection fallback above deliberately stays keyed on the RAW
	// list: an exclusions-only selection is the explicit-none state (L4), not
	// a missing selection, so it must never fall back to auto.
	var includes, exclCPs []string
	for _, e := range effective {
		if bare, excluded := SplitExclusion(e); excluded {
			exclCPs = append(exclCPs, bare)
		} else {
			includes = append(includes, bare)
		}
	}
	selSet := sliceSet(includes)
	autoSet := sliceSet(auto)

	matched := map[string]bool{}
	var mounts []MountInfo
	unreachable := s.unreachableDataMounts(in)
	viewed := volumeNames(s.volumesThroughView(ctx, in, nil))
	for _, m := range in.Mounts {
		if m.Source == "" {
			continue
		}
		if m.Type == "volume" {
			// A volume Host Data cannot reach is listed so the user can see the
			// folder a warning names, or that a view reads it unless an exclude
			// line leaves it out. One it reaches is backed up like a custom path.
			if slices.Contains(unreachable, m) {
				mi := MountInfo{Source: m.Source, Dest: m.Destination, Anonymous: isAnonymousVolume(m)}
				if slices.Contains(viewed, m.Name) {
					mi.ViaView, mi.Selected = true, !s.excludesMount(tg.Excludes, m)
				}
				mounts = append(mounts, mi)
			}
			continue
		}
		if m.Type != "bind" {
			continue
		}
		cp, reachable := s.toContainerPath(m.Source)
		mi := MountInfo{Source: m.Source, Dest: m.Destination, Reachable: reachable}
		if reachable {
			mi.Selected = selSet[cp]
			mi.IsAppdata = autoSet[cp]
			matched[cp] = true
		}
		mounts = append(mounts, mi)
	}

	// Custom = selected paths with no matching current mount, shown in host form.
	// Flag each with whether it still exists under the host mount so the UI can
	// distinguish a real selected folder from a stale/phantom one (issue #115).
	// Includes only — exclusions are deliberate state, not stale entries, and
	// belong in the excluded return below.
	var custom []CustomPath
	for _, cp := range includes {
		if !matched[cp] {
			_, statErr := os.Stat(cp) //nolint:gosec // G703: cp is a stored container path already validated under the mount root on save, not raw user input
			custom = append(custom, CustomPath{Path: s.toHostPath(cp), Exists: statErr == nil})
		}
	}

	// Exclusions are first-class reviewable state (the read side of INTEG-04):
	// surface them separately, in host form — the form the caller submitted —
	// so the UI can show what was deliberately deselected after the fact.
	excluded := make([]string, 0, len(exclCPs))
	for _, cp := range exclCPs {
		excluded = append(excluded, s.toHostPath(cp))
	}
	return mounts, custom, excluded, tg.ExcludeCaches, nil
}

// errEmptySelection refuses a tree-sourced save that would deselect everything:
// an explicit empty selection silently re-enables automatic appdata detection,
// which is exactly the surprise the tree's deselect-all must never produce over
// a previously non-empty selection (threat T-01-13). Message-carrying and
// errors.Is-able so the PATCH boundary routes it to the coded
// {code:"empty-selection"} envelope instead of the plain failure one.
var errEmptySelection = errors.New("an explicit empty selection would re-enable automatic appdata detection")

// SetBackupPaths stores the user's explicit backup-folder selection for a
// container. The input paths are HOST paths (what the UI shows); each is
// translated to its container path and must be reachable under the host mount,
// otherwise the whole update is rejected. An entry prefixed with "!" (the tree
// selector's excluded branch — semantics owned by internal/api/selection.go)
// is translated and contained on its BARE path, then stored prefixed. An empty
// list clears the selection so backups fall back to automatic appdata
// detection — except when selectionSource is the literal "tree" and a
// non-empty selection is stored to protect: that is a deselect-everything, and
// it is refused with errEmptySelection (the coded envelope is the handler's
// job). selectionSource is a transient intent signal, never persisted; any
// value other than "tree" — including "" from legacy clients — is treated
// exactly as absent, so old clients keep today's clears-to-auto behavior
// byte-for-byte (CONTEXT INTEG-04 Q1; RESEARCH Open Question 2 — strictly
// source-gated, no payload sniffing).
func (s *Service) SetBackupPaths(_ context.Context, name string, hostPaths []string, selectionSource string) error {
	var cps []string
	seen := map[string]bool{}
	for _, hp := range hostPaths {
		hp = strings.TrimSpace(hp)
		if hp == "" {
			continue
		}
		// The exclusion prefix is parsed BEFORE translation: toContainerPath
		// does a strict TrimPrefix against the host source root, so a raw
		// "!/mnt/..." fails it and the WHOLE save would be rejected. Split,
		// translate the bare path, re-attach (01-RESEARCH.md Pitfall 1;
		// 01-CONTEXT.md encoding Q1).
		bare, excluded := SplitExclusion(hp)
		if bare == "" && excluded {
			return fmt.Errorf("empty excluded path %q", hp)
		}
		// toContainerPath path.Cleans the input first (resolving any ".."), then
		// requires the host-source-root prefix, so its result is guaranteed to sit
		// under the mount root — no separate containment check needed. Both
		// classes get the identical check on their bare path, so no unvalidated
		// string ever reaches the store (threat T-01-01).
		cp, ok := s.toContainerPath(bare)
		if !ok {
			return fmt.Errorf("path %q is not under the host mount and can't be backed up", hp)
		}
		if excluded {
			cp = ExclusionPrefix + cp
		}
		if !seen[cp] {
			cps = append(cps, cp)
			seen[cp] = true
		}
	}
	// Normalize before persisting: per-class maximal-root pruning + canonical
	// order, so equal selections store byte-identical sets regardless of the
	// order the client sent (01-CONTEXT.md encoding Q3/Q4). This is NOT stale-path
	// repair — dropping entries whose folder vanished stays the engine's job at
	// run time (onlyExistingPaths); normalization only removes REDUNDANT entries
	// and canonically orders what the user actually chose.
	normalized := NormalizeSelection(cps)
	// Empty-selection guard (D-09/D-10), strictly source-gated — no heuristic
	// sniffing of tree-shaped payloads. All three conditions must hold:
	//   - the save came from the tree source (only the literal "tree"; legacy
	//     and unknown sources keep today's clears byte-for-byte),
	//   - the normalized result is EMPTY (an exclusions-only result is
	//     non-empty and IS the explicitly-deselected state, D-03 — it passes),
	//   - a non-empty selection is stored to protect (a fresh container has
	//     nothing to lose, so the save is a no-op, not a destructive deselect).
	// The refusal returns BEFORE any store write, so the prior selection is
	// preserved untouched.
	if selectionSource == "tree" && len(normalized) == 0 {
		if prior, gErr := s.store.GetTargetByContainer(name); gErr == nil && len(prior.SelectedPaths) > 0 {
			return errEmptySelection
		}
	}
	return s.store.SetBackupPaths(name, normalized)
}

// sliceSet builds a set from a string slice.
func sliceSet(xs []string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}

// onlyExistingPaths returns the subset of paths that exist on disk. BombVault
// reaches every backup source through the host mount, so a missing path means
// there is genuinely nothing to back up there.
func onlyExistingPaths(paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			out = append(out, p)
		}
	}
	return out
}

// configuredBackupPaths returns the paths a container backup is CONFIGURED to
// use — the explicit folder selection if set, otherwise the automatic appdata
// detection — WITHOUT the on-disk filter effectiveBackupPaths applies.
//
// The distinction matters to any reader that can answer from the backup rather
// than from the filesystem (the exclusion assistant's snapshot feeder): an
// unmounted array makes every configured path fail its stat, and treating that
// as "this container has no folders" turns a temporarily unreachable share into
// a confident empty answer (#175 at root granularity). An empty list here means
// genuinely nothing is configured, which is the only case that IS "nothing".
//
// The explicit-vs-auto test stays on the RAW stored list, but the RETURN is the
// includes half only (SplitExclusion, internal/api/selection.go): keeping the
// test raw is what makes an exclusions-only selection count as explicit rather
// than auto-detect, while the includes-only return keeps deselected branches
// out of everything downstream (effectiveBackupPaths' positionals,
// SuggestExcludes' roots). Exclusions never become positionals and never
// derive --exclude flags — locked positions L1/L14.
func (s *Service) configuredBackupPaths(name string, in model.Inspect) []string {
	chosen := s.resolveAppdataPaths(name, in)
	if existing, gErr := s.store.GetTargetByContainer(name); gErr == nil && len(existing.SelectedPaths) > 0 {
		chosen = includesOnly(existing.SelectedPaths)
	}
	return chosen
}

// effectiveBackupPaths returns the paths a container backup/export actually uses:
// the explicit folder selection if set, otherwise the automatic appdata
// detection, filtered to those that exist on disk (a stateless container ends up
// with an empty list).
func (s *Service) effectiveBackupPaths(name string, in model.Inspect) []string {
	paths, _, _ := s.effectiveBackupPathsWithSelection(name, in)
	return paths
}

// effectiveBackupPathsWithSelection returns the same paths, the configured
// paths they were filtered from AND the stored selection both were derived
// from, out of ONE read of the target row.
//
// A backup needs both: the includes become the restic positionals, the
// exclusion branches become the --exclude tail. Reading them separately let a
// PATCH landing between the two reads pair OLD positionals with NEW exclusions,
// and that pairing is not merely stale, it is a shape the user never chose - a
// derived --exclude biting a positional from the previous selection. The
// snapshot then records a path whose content was filtered out of it, the run is
// recorded success, retention counts it as a full backup, and a later restore
// resolves that path to an empty directory and reports success. Nothing
// serialises the writer: the PATCH route takes no domain lock and is not gated
// on a running backup.
//
// One read cannot tear. It can still be overtaken by a save that lands just
// before it, which is ordinary staleness: the whole selection is then the new
// one, the next run uses it, and no snapshot is internally inconsistent.
func (s *Service) effectiveBackupPathsWithSelection(name string, in model.Inspect) (paths, configured, stored []string) {
	configured = s.resolveAppdataPaths(name, in)
	if existing, gErr := s.store.GetTargetByContainer(name); gErr == nil && len(existing.SelectedPaths) > 0 {
		stored = existing.SelectedPaths
		configured = includesOnly(stored)
	}
	return onlyExistingPaths(configured), configured, stored
}

// emptyBackupRefusal decides what an empty effective path list means for a
// container backup and returns the reason to refuse it, or nil.
//
// Several states produce an empty list and only one of them is a fault:
//
//   - Nothing configured and nothing ever stored: a stateless container, so
//     its definition alone is backed up.
//   - Nothing configured, while a previous backup captured data: the user has
//     deselected every folder since, and the container is stateless from now on.
//   - A selection whose every entry is an exclusion: explicit-none, even with
//     the deselected folder still on disk.
//   - The captured data is gone and the container no longer mounts the folders
//     it came from, as when another manager deploys a Compose stack again. The
//     data moved, and the run's outside-Host-Data warning says where to.
//   - The captured data is gone while the container still mounts it: the share
//     is not mounted or HOST_SOURCE_ROOT is wrong. Recording that would look
//     successful and overwrite the stored path list with nothing.
//
// The store cannot tell the deselect from the fault, since an emptied selection
// is stored like one never made, and the configured list cannot either, because
// the appdata fallback in resolveAppdataPaths is stat-gated and disappears with
// the folder. So storedDataIsGone checks the disk, and noLongerMounted tells a
// move from a missing share. A chosen folder whose data moved is still refused:
// the selection names only the old place, and the run would take nothing.
func (s *Service) emptyBackupRefusal(name string, in model.Inspect, effective []string) error {
	if len(effective) > 0 || !s.storedDataIsGone(name) {
		return nil
	}
	tg, err := s.store.GetTargetByContainer(name)
	if err != nil {
		return nil
	}
	gone := includesOnly(tg.SelectedPaths)
	if len(tg.SelectedPaths) == 0 {
		gone = tg.AppdataPaths
	}
	hostPaths := make([]string, len(gone))
	for i, p := range gone {
		hostPaths[i] = s.toHostPath(p)
	}
	switch {
	case !s.noLongerMounted(tg, in, gone):
		return &foldersGoneErr{fmt.Sprintf("backup %q: its backup folders are not reachable right now (%s; is the appdata share mounted?). Refusing an empty backup that would look successful", name, strings.Join(hostPaths, ", "))}
	case len(tg.SelectedPaths) > 0:
		return &foldersGoneErr{fmt.Sprintf("backup %q: the folders chosen for it are gone (%s) and it mounts other folders than at its last backup, so choose its backup folders again. Refusing an empty backup that would look successful", name, strings.Join(hostPaths, ", "))}
	}
	return nil
}

// errFoldersGone tags an empty-backup refusal. The folders it names are the
// container's own, which the folder selector shows anyway, and the refusal
// cannot be acted on without them, so they pass the path scrubber.
var errFoldersGone = errors.New("backup folders gone")

type foldersGoneErr struct{ msg string }

func (e *foldersGoneErr) Error() string { return e.msg }

func (e *foldersGoneErr) Is(target error) bool { return target == errFoldersGone }

// noLongerMounted reports whether each of gone came from a mount the container
// had at its last backup and has no more. A path no recorded mount gave, such
// as a folder added by hand, cannot tell a move from a missing share, and
// neither can a definition that does not parse.
func (s *Service) noLongerMounted(tg store.Target, in model.Inspect, gone []string) bool {
	var def containerDefinition
	if len(gone) == 0 || tg.Definition == "" || json.Unmarshal([]byte(tg.Definition), &def) != nil {
		return false
	}
	now := map[string]bool{}
	for _, m := range in.Mounts {
		if m.Source != "" {
			now[path.Clean(m.Source)] = true
		}
	}
	for _, p := range gone {
		gave := false
		for _, m := range def.Inspect.Mounts {
			if (m.Type != "bind" && m.Type != "volume") || m.Source == "" {
				continue
			}
			cp, ok := s.toContainerPath(m.Source)
			if !ok || !isUnderAny(p, []string{cp}) {
				continue
			}
			if now[path.Clean(m.Source)] {
				return false
			}
			gave = true
		}
		if !gave {
			return false
		}
	}
	return true
}

// storedDataIsGone reports whether the paths a previous backup actually captured
// have all disappeared from disk. That is precisely what the guard's message
// claims ("not reachable"), so it is what the guard measures.
//
// A container with no stored target, or one whose last run captured nothing, is
// a first or a genuinely stateless backup and is never refused. Neither is an
// exclusions-only selection: its raw list is non-empty but holds no includes,
// so measuring it would stat nothing and report the deliberate deselect as a
// vanished share — "gone" must mean the DATA is gone, not that the user said
// no (T-01-03).
func (s *Service) storedDataIsGone(name string) bool {
	existing, err := s.store.GetTargetByContainer(name)
	if err != nil {
		return false // no prior target — a first backup of a new/stateless container
	}
	// Explicit-none: a non-empty stored list with zero includes is a deselect,
	// not a disappearance. Checked before any stat, so the classification comes
	// from the selection's SHAPE (the user said no) rather than from the disk.
	if len(existing.SelectedPaths) > 0 && len(includesOnly(existing.SelectedPaths)) == 0 {
		return false
	}
	// SelectedPaths first: while a selection stands it is what a backup uses, so
	// it is the list whose disappearance means the share went away — stat the
	// INCLUDES half only, like every other reader of the stored list. The
	// "!"-prefixed entries are classes, not paths; statting them as literals
	// would measure nothing (they resolve against cwd and virtually never exist,
	// so they could only ever vote "gone"). Once the user clears it, what the
	// last run captured (AppdataPaths) is the only record of where the data was,
	// and it still tells us whether that data is still there.
	stored := includesOnly(existing.SelectedPaths)
	if len(existing.SelectedPaths) == 0 {
		stored = existing.AppdataPaths
	}
	return len(stored) > 0 && len(onlyExistingPaths(stored)) == 0
}

// ErrSelfBackup is returned when a backup targets BombVault's own container.
// Backing it up stops the container mid-run (stop → backup → start), which kills
// the very process doing the backup and takes the app down. Its configuration is
// recovered separately via the encrypted definition mirror (Discover), so there
// is nothing to gain and a crash to lose.
var ErrSelfBackup = errors.New("BombVault won't back up its own container (it would stop itself mid-backup); its configuration is recovered via Discover")

// selfContainerName returns BombVault's own container name, cached after the
// first success. BOMBVAULT_SELF_CONTAINER overrides the lookup. An empty result
// is not cached, so a call made before Docker is reachable is retried later.
func (s *Service) selfContainerName(ctx context.Context) string {
	s.selfMu.Lock()
	defer s.selfMu.Unlock()
	if s.selfResolved {
		return s.selfName
	}
	if v := strings.TrimSpace(os.Getenv("BOMBVAULT_SELF_CONTAINER")); v != "" {
		s.selfName, s.selfResolved = v, true
		return s.selfName
	}
	name, err := s.docker.Self(ctx)
	if err != nil || name == "" {
		return "" // Docker not reachable / not in a container yet — retry next time
	}
	s.selfName, s.selfResolved = name, true
	return s.selfName
}

// SelfContainerName exposes the detected own-container name to the HTTP layer so
// the container list can flag it (the UI hides its backup action / excludes it
// from "select all").
func (s *Service) SelfContainerName(ctx context.Context) string {
	return s.selfContainerName(ctx)
}

// selfRestartDelay is the brief pause before BombVault restarts its own container,
// so the HTTP response for the triggering request flushes to the client first.
// A package var (not a const) so tests can shrink it.
var selfRestartDelay = 1500 * time.Millisecond

// ScheduleSelfRestart restarts BombVault's own container over the Docker socket
// shortly after returning, so a staged config restore is applied on the reboot
// (the daemon completes the stop+start even though this process dies mid-stop).
// It returns whether an auto-restart was scheduled: false when the self container
// can't be resolved (Docker unreachable / not in a container), in which case the
// caller instructs the user to restart the container manually.
func (s *Service) ScheduleSelfRestart() bool {
	name := s.selfContainerName(context.Background())
	if name == "" {
		return false
	}
	go func() {
		time.Sleep(selfRestartDelay)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := s.docker.Restart(ctx, name, 10*time.Second); err != nil {
			log.Printf("api: self-restart of %q failed: %v (restart the container manually to apply)", name, err)
			s.batchActive.Store(false) // release the guard so operations can resume; user restarts manually
		}
	}()
	return true
}

// inspectNamed inspects the container called name and fails when none is. Docker
// falls back to an id prefix for a name no container has, so a removed "db"
// would otherwise resolve to whichever container's id starts with db. Callers
// act on the returned id, which a container recreated in the meantime does not
// share.
func (s *Service) inspectNamed(ctx context.Context, name string) (model.Inspect, error) {
	in, err := s.docker.Inspect(ctx, name)
	if err != nil {
		return model.Inspect{}, err
	}
	if strings.TrimPrefix(in.Name, "/") != name {
		return model.Inspect{}, fmt.Errorf("no container is named %q", name)
	}
	return in, nil
}

// Backup runs a full container backup: resolve repo + mode, ensure the repo,
// inspect the container, find-or-create its target, and drive the orchestrator.
func (s *Service) Backup(ctx context.Context, name string) (out backup.Summary, retErr error) {
	// A backup must survive the client that triggered it disconnecting — closing
	// the browser tab, or stopping the very container the BombVault UI runs in.
	// Detach from the request's cancellation (keeping its values) with a generous
	// hard cap so a wedged run can't hold the domain lock forever.
	ctx, cancel := backupHoldCtx(ctx)
	defer cancel()
	// Detached from the CALLER, reachable by SHUTDOWN ([375]). Those are not the
	// same thing, and the distinction is the whole point of the line above: a
	// closing browser tab must not stop a backup, while the process itself
	// leaving must — otherwise the run is killed anyway, just without anyone
	// writing down that it happened.
	s.registerBackupCancel(ctx, "container:"+name, cancel)
	defer s.endBackupCancel("container:"+name, &retErr)
	// Never back up our own container: stopping it mid-run is suicide.
	if self := s.selfContainerName(ctx); self != "" && name == self {
		return backup.Summary{}, ErrSelfBackup
	}
	defer s.lockDomain("containers")() // serialise per repo; blocks maintenance ops meanwhile
	// Whether this attempt succeeds or not: a backup that failed on a full disk
	// is the reading the capacity rule most needs.
	defer s.sampleVolumesFor(ctx, "containers")

	// #64: a domain-wide fault (repo mount lost, disk full, restic repo error) that
	// begins mid-batch trips one of the pre-flight early-returns below — settings,
	// repo path, EnsureRepo, inspect, empty-paths guard, upsert — for EVERY remaining
	// container. None of those reach backup.BackupContainer, which is the ONLY place a
	// failed RUN was recorded, so those failures were INVISIBLE: nothing on the
	// dashboard heatmap/history and only a bare "N failed" count in the notification
	// (the exact #64 report — 10 recorded, 35 missing). Resolve the target up front and,
	// via the named-return finisher below, record a FAILED run carrying the real reason
	// for any such early-return. Once BackupContainer takes over run bookkeeping we set
	// orchestrated=true so this never double-records; a NotFound target is likewise
	// excluded — it records its own "skipped" run (recordAndNotifyContainerSkip).
	var targetID string
	if tg, tErr := s.store.GetTargetByContainer(name); tErr == nil {
		targetID = tg.ID
	}
	orchestrated := false
	defer func() {
		if retErr != nil && !orchestrated && !errors.Is(retErr, backup.ErrContainerNotInstalled) && !errors.Is(retErr, ErrNoPlace) {
			s.recordPreflightFailure(ctx, "Backup", name, targetID, retErr)
		}
	}()
	// A backup that waited for its app ends its wait however it ends, unless
	// it was deferred once more.
	defer func() { s.settleDeferral(ctx, targetID, name, out, retErr) }()

	settings, err := s.store.GetSettings()
	if err != nil {
		return backup.Summary{}, fmt.Errorf("read settings: %w", err)
	}
	item := store.ItemRef{Domain: "containers", Key: name}
	step, err := s.prepareHome(ctx, settings, item)
	if err != nil {
		return backup.Summary{}, err
	}

	in, err := s.docker.Inspect(ctx, name)
	if err != nil {
		// The container is gone (removed) but is still a scheduled target. A
		// scheduled target can outlive its container, so skip it with a sentinel
		// instead of failing — the scheduler treats ErrContainerNotInstalled as a
		// skip, so the nightly job no longer errors or false-alarms Healthchecks
		// (#57). Record a "skipped" run (so the dashboard shows it and agrees with
		// the green aggregate ping) and warn the user once. Mirrors the VM path
		// (BackupVM → ErrVMNotInstalled). Returns before any real run is recorded.
		if dockercli.IsNotFound(err) {
			log.Printf("api: Backup: skipping %q — not present on host (not installed; backups only)", name) //nolint:gosec // G706: name is %q-quoted
			s.recordAndNotifyContainerSkip(ctx, name)
			return backup.Summary{}, backup.ErrContainerNotInstalled
		}
		return backup.Summary{}, fmt.Errorf("inspect container: %w", err)
	}
	// The paths actually backed up: the explicit folder selection if set, else the
	// automatic appdata detection, filtered to those that exist. A stateless
	// container ends up with an empty list → a definition-only backup (its
	// template/inspect is still captured so it can be recreated on restore).
	// Both halves of the selection out of ONE read: the includes below become
	// the positionals, and selection feeds the --exclude tail further down. Two
	// reads let a save landing between them pair old positionals with new
	// exclusions - see effectiveBackupPathsWithSelection.
	effective, configured, selection := s.effectiveBackupPathsWithSelection(name, in)
	if err := s.refuseLinkOutOfMount(effective); err != nil {
		s.notifyBackup(ctx, "container", name, "", false, backup.Summary{}, err)
		return backup.Summary{}, err
	}
	// The volumes Host Data does not reach are read through a view into the
	// same snapshot. The two guards that weigh an empty backup look at the
	// folders under Host Data alone, so they stand down when there are any.
	volumes := s.backupVolumes(ctx, name, in, step.repo)

	// Guard against a SILENT no-op: if a PREVIOUS backup captured data (or the user
	// selected folders) but every path now resolves away — e.g. the appdata share
	// isn't mounted right now, or HOST_SOURCE_ROOT is misconfigured — refuse instead
	// of recording an empty backup that looks successful and overwrites the stored
	// path list. A first backup of a new/stateless container is unaffected.
	//
	// GONE, not merely absent (#181, manilx): an empty result on its own does not
	// mean the data is unreachable. It also happens when the user has DESELECTED
	// every folder on purpose, which leaves the container correctly stateless and
	// makes a definition-only backup exactly the right outcome. Refusing that left
	// no way forward except re-selecting the folder the user had just deliberately
	// removed. The guard therefore measures what its own message claims: whether
	// the data a previous backup captured has disappeared from disk.
	if len(volumes) == 0 {
		if err := s.emptyBackupRefusal(name, in, effective); err != nil {
			s.notifyBackup(ctx, "container", name, "", false, backup.Summary{}, err)
			return backup.Summary{}, err
		}
	}
	mounted, mountsKnown := s.pathMounts(effective)
	if left := s.offTheirMount(name, effective, mounted, mountsKnown); len(left) > 0 {
		hostPaths := make([]string, len(left))
		for i, p := range left {
			hostPaths[i] = s.toHostPath(p)
		}
		err := fmt.Errorf("backup %q: %s sat on a disk of its own at the last backup and does not now (is that disk mounted?). "+
			"Refusing to back up what Docker left in its place", name, strings.Join(hostPaths, ", "))
		s.notifyBackup(ctx, "container", name, "", false, backup.Summary{}, err)
		return backup.Summary{}, err
	}

	if step, err = s.recordHome(ctx, settings, item, step); err != nil {
		return backup.Summary{}, err
	}
	repo, mode := step.repo, step.mode

	if len(volumes) == 0 {
		if err := s.refuseEmptiedAppdata(ctx, repo, mode, name, effective); err != nil {
			s.notifyBackup(ctx, "container", name, "", false, backup.Summary{}, err)
			return backup.Summary{}, err
		}
	}
	appExported := in.Running && s.storeAppExport(ctx, name, in.ID, repo, mode)

	// Persist the recreate recipe (self-contained: inspect + template + backup
	// paths) so restore works even after the container has been deleted.
	xml, _, _ := template.Read(s.cfg.FlashTemplatesDir, name)
	defBytes, _ := json.Marshal(containerDefinition{Inspect: in, TemplateXML: xml, AppdataPaths: effective, PathMounts: mounted, Volumes: s.volumeSpecs(ctx, in)})
	defJSON := string(defBytes)

	tg, err := s.store.UpsertTarget(store.Target{ContainerName: name, AppdataPaths: effective, Definition: defJSON})
	if err != nil {
		return backup.Summary{}, fmt.Errorf("upsert target: %w", err)
	}
	targetID = tg.ID

	// Only a first backup can meet this, so it is checked once the target row
	// exists and the refusal shows as a failed run instead of a card that waits.
	if hidden := s.mountedAfterStart(ctx, in, effective); len(hidden) > 0 {
		err := fmt.Errorf("backup %q: %s holds files for the app but looks empty here, so it was mounted after BombVault started. "+
			"Restart BombVault to see it, then back up again", name, strings.Join(hidden, ", "))
		s.notifyBackup(ctx, "container", name, "", false, backup.Summary{}, err)
		return backup.Summary{}, err
	}

	// Compile the per-root CACHEDIR.TAG toggles into the item-level union the
	// argv flag needs (RESTIC-01, D-06). tg comes from UpsertTarget's
	// authoritative re-read — the ON CONFLICT clause never touches
	// exclude_caches — so this is a FRESH read of the stored map on every
	// backup: a toggle saved between two backups affects exactly the later one.
	// Literal A1 reading (Phase 3 research): the union runs over the STORED map,
	// independent of whether that root is currently included in the selection —
	// restic's --exclude-caches is positional-source-wide, so per-root gating on
	// selection inclusion would be a lie either way.
	mode.ExcludeCaches = anyRootExcludeCaches(tg.ExcludeCaches)

	// The formerly: tags take the bare former names, and the mirrored definition
	// records each with its link time. A failed read costs this one backup
	// those tags and the mirror update, not the backup itself.
	aliases, aliasErr := s.store.TargetAliases("container", tg.ID)
	if aliasErr != nil {
		log.Printf("api: backup: aliases of %q: %v", name, aliasErr) //nolint:gosec // G706: %q-quoted
	}

	// Give each dependency its own run-state so the backup never starts a
	// container the user had already stopped (#33): inspect each by name and
	// carry WasRunning (mirroring the target's in.Running). A dependency we
	// cannot inspect (e.g. removed) is logged and left untouched.
	var deps []backup.StopContainer
	self := s.selfContainerName(ctx)
	for _, dep := range tg.StopContainers {
		if dep == self {
			log.Printf("api: backup: %q is BombVault itself, leaving it out of the stop list of %q", dep, name) //nolint:gosec // G706: %q-quoted
			continue
		}
		di, dErr := s.inspectNamed(ctx, dep)
		if dErr != nil {
			log.Printf("api: backup: inspect dependency %q: %v (leaving as-is)", dep, dErr) //nolint:gosec // G706: dep is %q-quoted
			continue
		}
		// Carry the dependency's compose identity so the restart-after-backup phase
		// can bring the stopped set back up in depends_on order (dependencies first)
		// and, when enabled, wait for each to be healthy before its dependents (#119).
		sc := stopContainerOf(dep, di)
		sc.WasRunning = di.Running
		sc.BeforeTarget = startsBefore(in, dep, di)
		deps = append(deps, sc)
	}
	deps, cutOff := s.withSharers(ctx, name, in, deps)
	settleAroundTarget(name, deps)

	// #119 follow-up: "update after successful backup" RECREATES the container
	// (stop/remove/create) after the backup. If the stopped dependents were already
	// brought back (Part B) by then, they break against the target while it is torn
	// down for the recreate (bostafari: a dependent fires against a down target,
	// connection refused). Hand the update to the orchestrator as its
	// UpdateAfterBackup step so the recreate happens while the dependents are
	// down. Only for a running, opted-in container; otherwise nil, so the
	// dependents restart right after the backup.
	var updateStep func() func() []string
	if tg.UpdatesAfterBackup(settings.UpdateContainersAfterBackup) && in.Running && !isBeforeRestore(ctx) {
		updateStep = func() func() []string {
			if s.shipLogContainers(ctx)[strings.ToLower(name)] {
				log.Printf("update: ShipLog updates %s itself, so BombVault leaves it alone", name) //nolint:gosec // G706: a container name from Docker, %s on a log line
				return nil
			}
			return s.checkUpdateAfterBackup(ctx, name, in, tg.ID)
		}
	}

	// A container on ZFS is held down only for a snapshot of its data. Without
	// a plan it is stopped for the whole backup, and fallback says why when its
	// data would otherwise have allowed the snapshot.
	plan, fallback := s.planContainerSnapshot(ctx, settings, tg, in, effective, repo)
	if plan != nil && len(volumes) > 0 {
		// A snapshot holds what lies under Host Data, and the volumes would be
		// read while the containers run again.
		plan, fallback = nil, snapFallbackVolume+": "+strings.Join(volumeNames(volumes), ", ")
	}
	readMode := mode
	readMode.IgnoreInode = s.readViewChanged(tg.ID, plan != nil)

	pkey := "container:" + name
	// Healthchecks /start ping: deferred to here, past every pre-flight early-return,
	// so the paired done/fail notifyBackup below always follows (no dangling /start).
	s.notifyBackupStart(ctx, "container")
	bctx, startedAt := s.progBegin(ctx, pkey, "backup")
	// BackupContainer now owns run bookkeeping (it records its own failed/success run),
	// so the pre-flight failure finisher above must stand down to avoid a double record.
	orchestrated = true
	dumpPlan := s.dbDumpPlanFor(settings, tg, name, in)
	var dumper backup.DBDumper
	var dumpOutcome backup.DBDumpOutcome
	if dumpPlan != nil {
		dumper = &dbDumpAdapter{
			svc: s, engine: step.engine, docker: s.docker, mode: mode,
			container: name, containerID: in.ID, progressKey: pkey, startedAt: startedAt,
			extraTags: withTags(s.directTags(settings, "containers", repo), beforeRestoreTags(ctx)),
		}
	}
	sources := slices.Concat(effective, volumePaths(volumes))
	excludes := append(s.resolveExcludePatterns(tg.Excludes, in, sources), excludedBranches(selection)...)
	// The fingerprint covers the configured folders, not the ones that resolved
	// on disk just now: an unmounted share must look like the selection it has
	// always been, so the detectors report the collapse instead of writing it
	// off as a change the user made.
	selectionFP := selectionFingerprint(itemSelection{
		Kind:     "container",
		Paths:    slices.Concat(configured, volumePaths(volumes)),
		Excludes: excludes,
		Caches:   enabledKeys(tg.ExcludeCaches),
	})
	readerTags := withTags(s.directTags(settings, "containers", repo), append(beforeRestoreTags(ctx), imageTags(in)...))
	reader := func(root string) backup.Restic {
		m := readMode
		m.Root = root
		return &resticAdapter{engine: step.engine, mode: m, selectionFP: selectionFP, extraTags: readerTags, missing: selectedFoldersGone(selection, configured, effective)}
	}
	var snapshot backup.ContainerSnapshot
	if plan != nil {
		snapshot = &containerSnapshot{svc: s, plan: plan, read: reader}
	}
	live := reader("")
	if len(volumes) > 0 {
		live = &volumeViewRead{Restic: live, svc: s, volumes: volumeNames(volumes), read: reader}
	}
	var window *time.Duration
	runs := &runIDRecorder{Runs: runsAdapter{st: s.store, ctx: ctx, svc: s, cancelKey: "container:" + name}}
	dataOutside, dataMissing := s.partitionDataOutside(s.dataOutsideHostMount(ctx, in, tg.Excludes))
	sum, err := backup.BackupContainer(bctx, backup.BackupDeps{
		ContainerRef:         name,
		FormerNames:          aliasOldNames(aliases),
		ContainerName:        name,
		RepoPath:             repo,
		AppdataPaths:         sources,
		UnreachableData:      withoutVolumeSources(dataOutside, volumes),
		MissingData:          dataMissing,
		StopTimeout:          backupStopTimeout,
		TargetID:             tg.ID,
		SnapshotTemplatesDir: filepath.Join(s.cfg.DataDir, "templates"),
		FlashTemplatesDir:    s.cfg.FlashTemplatesDir,
		WasRunning:           in.Running,
		PreHook:              tg.PreHook,
		PostHook:             tg.PostHook,
		Busy:                 s.busyCheck(tg, in),
		Regardless:           !waitsForApp(ctx) || isBeforeRestore(ctx) || backsUpRegardless(ctx),
		StopContainers:       deps,
		CutOff:               cutOff,
		OnNotBack: func(names []string) {
			s.notifyContainersNotBack(ctx, fmt.Sprintf("the backup of %q", name), names)
		},
		HealthWait:        settings.RestartHealthWait,
		HealthTimeout:     time.Duration(settings.RestartHealthTimeoutSec) * time.Second,
		UpdateAfterBackup: updateStep,
		Snapshot:          snapshot,
		OnWindow:          func(w time.Duration) { window = &w },
		Restarts:          containerRestarts{st: s.store},
		// User-owned exclude patterns stay first; the selection-derived tail
		// enforces the stored exclusion branches strictly below an included
		// root on the argv (review finding WR-01, gap closure per the
		// 2026-09-09 user decision) — the snapshot content must match what the
		// stored selection advertises. It comes from the SAME read as the
		// positionals above, never from UpsertTarget's later re-read: those
		// two reads could disagree, and a --exclude from one selection biting a
		// positional from another is a snapshot nobody asked for. Patterns
		// travel as typed builder arguments into BackupArgs (excludes before
		// --, positionals after) — never through a shell.
		Excludes:     excludes,
		Docker:       s.docker,
		Restic:       live,
		Templates:    templatesAdapter{},
		Runs:         runs,
		DBDump:       dumpPlan,
		DBDumper:     dumper,
		OnDBDumpDone: func(o backup.DBDumpOutcome) { dumpOutcome = o },
		Committed:    func() { s.commitBackup(pkey, startedAt) },
		Step:         s.backupStep(pkey),
	})
	s.recordSnapshotRead(runs.id, window, fallback)
	s.progEnd(pkey, "backup", err == nil, startedAt)
	if reason, deferred := backup.IsDeferred(err); deferred {
		s.deferBackup(ctx, tg, runs.id, reason, time.Now())
		return backup.Summary{}, err
	}
	// A backup that waited for its app gets the message of how its wait ended
	// instead of a plain success.
	if err != nil || !s.hasDeferral(tg.ID) {
		s.notifyBackup(ctx, "container", name, "container:"+name, err == nil, sum, err)
	}
	// After the backup's own outcome is known, so the dump's message can say
	// whether the files around it made it.
	s.notifyDBDumpFailed(ctx, tg.ID, name, dumpOutcome, err == nil)
	if err != nil {
		return backup.Summary{}, err
	}
	s.queueFirstProbe(tg.ID)
	s.recordBackedUpShape(tg.ID, name, in)

	// Mirror the definition (encrypted) onto the backup storage so a freshly
	// installed BombVault can rebuild its state via Discover after losing
	// /config. Best-effort: a write failure must never fail a good backup.
	// Without its aliases the mirror would lose its link records, so it keeps
	// what the last write left.
	if aliasErr != nil {
		log.Printf("api: backup: WARN the stored definition of %q stays as it was, since its aliases could not be read", name) //nolint:gosec // G706: name is %q-quoted
	} else if wErr := s.writeDefToStorage(settings, name, repo, defBytes, aliases); wErr != nil {
		log.Printf("api: backup: WARN could not persist definition for %q to storage: %v", name, wErr) //nolint:gosec // G706: name is %q-quoted
	}
	// #52: the optional post-backup image update already ran, if enabled, as the
	// orchestrator's UpdateAfterBackup step (above), with the dependents down,
	// so a recreate of the target completes before they are restarted (#119).
	// The fresh backup is its safety net; a failure there is logged and
	// recorded as a failed "update" run, but never fails the backup.
	// This container's compose stack, if it has one and if this is a SINGLE
	// backup rather than one item of a round.
	// -------------------------------------------------------------------------
	// The project directory no longer travels inside a member's own snapshot
	// (see resolveAppdataPaths), so backing up one member by hand would
	// otherwise leave the shared folder unprotected until the next full round.
	// A round suppresses this and does it once at the end instead, which is the
	// whole point of the change: the folder is walked once per project, not once
	// per service. Same flag the batched off-site replication already keys on,
	// so there is one notion of "part of a round" rather than two.
	if !bulkReplicateSuppressed(ctx) {
		// The stack's own retention forgets without pruning: the container's
		// applyRetention right below prunes once for both, the same repo either
		// way, instead of two separate prune passes for one manual backup.
		if err := s.BackupStacks(WithBulkReplicateSuppressed(ctx), []string{name}); err != nil {
			// Logged, never fatal: the container's own data is already safe.
			log.Printf("api: backup: %v", err)
		}
	}
	// The dumps are their own retention series, forgotten without a prune so
	// the container's pass below reclaims both at once.
	if dumpPlan != nil {
		s.forgetDBDumpSeries(ctx, repo, settings, mode, name, tg.ID)
	}
	// So are the apps' own backups, whenever this backup added one.
	if appExported {
		s.forgetAppExportSeries(ctx, repo, settings, mode, name, tg.ID)
	}
	// A renamed container's "keep last N" counts across the rename, as long as
	// no other machine has used the old name since.
	s.applyRetention(ctx, repo, settings, mode, s.containerIdentity(name), "containers", anomalyScope{Kind: anomalyScopeItem, ID: tg.ID})
	makeRepoReadable(repo, s.cfg.DataDir) // keep the local repo copyable off-box by a non-root user
	s.replicateOffsite(ctx, "containers", settings, repo, "container:"+name)
	s.collectStatsAfterItem(ctx, "containers")
	s.checkPrimaryRemoteBudget(ctx, "containers", repo, settings)
	return sum, nil
}

// checkUpdateAfterBackup is the first half of the per-container "update after
// backup" opt-in (#52): it pulls the container's image and, only if a newer
// image actually arrived, returns the step that recreates the container from
// its live inspect (which then resolves to the new image). The recreate is
// recorded as its own "update" run so it is visible in Run History.
// Best-effort: a failure here never fails the backup, and the fresh snapshot
// lets the user roll back a bad update.
func (s *Service) checkUpdateAfterBackup(ctx context.Context, name string, in model.Inspect, targetID string) func() []string {
	ref := in.Config.Image
	if ref == "" {
		ref = in.Image
	}
	// #106: images in a private/sponsor-gated registry need credentials — resolve
	// the ref's registry host against the stored registry credentials and pass
	// the match along ("" = no credential = the previous anonymous behavior).
	if err := s.docker.PullWithAuth(ctx, ref, s.registryAuthFor(ref)); err != nil {
		// Reached, but couldn't even CHECK for an update (registry rate-limit, auth,
		// network). Record a failed "update" run so "why wasn't this updated?" is
		// answerable from Run History / the Activity Log instead of vanishing into
		// the server log (#95). The backup itself already succeeded.
		log.Printf("api: update-after-backup: pull %q failed (backup is safe): %v", name, err) //nolint:gosec // G706: name is %q-quoted
		s.recordUpdateFailure(name, targetID, fmt.Errorf("pull image: %w", err))
		return nil
	}
	newID, err := s.docker.ImageID(ctx, ref)
	if err != nil {
		log.Printf("api: update-after-backup: resolve image id for %q failed: %v", name, err) //nolint:gosec // G706: name is %q-quoted
		s.recordUpdateFailure(name, targetID, fmt.Errorf("resolve image id: %w", err))
		return nil
	}
	// Nothing newer arrived → no recreate, and deliberately still NO run record
	// (44 "nothing happened" rows a night would drown Run History). The check DID
	// complete though — stamp it on the target so the UI can show "checked, up to
	// date" instead of leaving it indistinguishable from "never reached".
	if newID == "" || newID == in.Image {
		s.setUpdateCheck(name, "up-to-date")
		return nil
	}
	if held, hErr := s.store.UpdateHeldFrom(name); hErr != nil {
		log.Printf("api: update-after-backup: read the hold of %q: %v", name, hErr) //nolint:gosec // G706: name is %q-quoted
		return nil
	} else if held != "" {
		if newID == held {
			// The pull brought back the image a restore went away from. The
			// tag goes back to the image the container runs until a newer one
			// arrives.
			if tErr := s.docker.ImageTag(ctx, in.Image, ref); tErr != nil {
				log.Printf("api: update-after-backup: point %s back at the image of %q: %v", ref, name, tErr) //nolint:gosec // G706: name is %q-quoted
			}
			s.setUpdateCheck(name, "held")
			return nil
		}
		if err := s.store.SetUpdateHeldFrom(name, ""); err != nil {
			log.Printf("api: update-after-backup: lift the hold of %q: %v", name, err) //nolint:gosec // G706: name is %q-quoted
		}
	}
	return func() []string { return s.applyUpdateAfterBackup(ctx, name, in, targetID, ref) }
}

// applyUpdateAfterBackup recreates the container from the newer image the
// check pulled, as its own "update" run, and returns the containers that do not
// run afterwards.
func (s *Service) applyUpdateAfterBackup(ctx context.Context, name string, in model.Inspect, targetID, ref string) []string {
	// context.Background(), not ctx: an "update" run is a side effect of the
	// container backup, not one of the five domain steps a "Backup Everything"
	// pass groups (see runGroupKey's doc comment) — deliberately excluded here,
	// same as recordUpdateFailure's failure path, so whether an "update" run
	// gets grouped never depends on which of the two paths happens to fire.
	// Applies to all three runsAdapter sites below; ctx itself is still the live
	// context and stays in use above for the Docker calls.
	runID, rErr := runsAdapter{st: s.store, ctx: context.Background()}.Start(targetID, "update")
	if rErr != nil {
		log.Printf("api: update-after-backup: start run for %q: %v", name, rErr) //nolint:gosec // G706: name is %q-quoted
		return nil
	}
	// A cancel from here on would land between the remove and the create.
	ctx = context.WithoutCancel(ctx)
	notBack, err := s.recreateForUpdate(ctx, name, in, ref)
	if err != nil {
		reason := truncateRunErr(err)
		if len(notBack) > 0 {
			reason += "; " + store.NoteContainersNotBack + ": " + strings.Join(notBack, ", ")
		}
		_ = runsAdapter{st: s.store, ctx: context.Background()}.Finish(runID, "failed", backup.Summary{}, reason)
		s.setUpdateCheck(name, "failed")
		log.Printf("api: update-after-backup: recreate %q failed (backup is safe): %v", name, err) //nolint:gosec // G706: name is %q-quoted
		return notBack
	}
	note := ""
	if len(notBack) > 0 {
		note = store.NoteContainersNotBack + ": " + strings.Join(notBack, ", ")
	}
	_ = runsAdapter{st: s.store, ctx: context.Background()}.Finish(runID, "success", backup.Summary{}, note)
	s.setUpdateCheck(name, "updated")

	// #116: BombVault just recreated the container, so its image tag moved to the
	// new digest — but Unraid did not perform the update and still shows a stale
	// "update available" banner on the Docker tab, because its cached status file
	// was never refreshed. Ask Unraid to run its OWN update-status recheck over the
	// existing host SSH link so it rewrites that file itself. Only fires here (an
	// update actually happened), opt-out via the toggle, best-effort and non-fatal.
	if st, sErr := s.store.GetSettings(); sErr == nil && st.ReconcileUnraidUpdateStatus {
		s.reconcileUnraidUpdateStatus(ctx, ref)
	}

	// #56: optionally remove the now-superseded old image. Opt-in (default off) — the
	// old image is what makes a fresh-snapshot rollback cheap, so we never prune by
	// default. Best-effort with force=false, so the daemon refuses if another
	// container still references the image (a shared base image is never deleted).
	if st, sErr := s.store.GetSettings(); sErr == nil && st.PruneImageAfterUpdate && in.Image != "" {
		if rErr := s.docker.ImageRemove(ctx, in.Image); rErr != nil {
			log.Printf("api: update-after-backup: prune old image %s for %q: %v (kept)", shortID(in.Image), name, rErr) //nolint:gosec // G706: name is %q-quoted
		}
	}

	// #56: notify per updated container (opt-in), so the user can verify it still
	// works. Fires per container (updates are rare), NOT folded into the scheduled
	// summary. Healthchecks is suppressed so an update can't flip the domain monitor;
	// the message ctx carries no message-suppress flag, so it delivers in summary mode.
	if c, cErr := s.NotifyConfig(); cErr == nil && c.NotifyOnUpdate {
		msg := fmt.Sprintf("Updated container %q to a newer image. Please verify it still works.", name)
		notify.Send(notify.WithHealthchecksSuppressed(context.Background()), c, "containers",
			notify.Event{Title: "BombVault: container updated", Message: msg, OK: true})
	}
	return notBack
}

// recreateForUpdate stops, removes and recreates+starts the container from its
// captured inspect, which after the preceding Pull resolves to the newer image.
// Mirrors the restore recreate path minus the appdata restore (the data is
// already current). The containers that share this one's namespaces are
// recreated after it, since Docker binds them to its old ID. When the new image
// does not come up, the container goes back to the old one. It returns the
// containers that do not run afterwards.
func (s *Service) recreateForUpdate(ctx context.Context, name string, in model.Inspect, ref string) ([]string, error) {
	fresh := s.docker.FromNewImage(ctx, in)
	s.markUpdateRemoval(name, fresh, in.ID)
	if err := s.docker.Stop(ctx, name, 30*time.Second); err != nil {
		_ = err // absent/already-stopped is fine; a real problem surfaces at Remove
	}
	if err := s.docker.Remove(ctx, name); err != nil {
		s.forgetRestoreRemoval(name)
		err = fmt.Errorf("remove container: %w", err)
		if startErr := s.docker.Start(ctx, name); startErr != nil {
			log.Printf("api: update-after-backup: starting %q again: %v", name, startErr) //nolint:gosec // G706: name is %q-quoted
			return []string{name}, err
		}
		return nil, fmt.Errorf("%w; it runs its previous image again", err)
	}
	if err := s.docker.CreateAndStart(ctx, fresh, true); err != nil {
		return s.rollBackUpdate(ctx, name, in, ref, fmt.Errorf("recreate container: %w", err))
	}
	s.forgetRestoreRemoval(name)
	return s.rejoinAfterUpdate(ctx, name, in.ID), nil
}

// rollBackUpdate creates the container again on the image it ran, after the
// new one could not be created or started. A refused start leaves the new
// container behind, and the tag has to point at the old image before the
// container can be created from it. While the container is gone, the record of
// its removal stays for the next boot.
func (s *Service) rollBackUpdate(ctx context.Context, name string, in model.Inspect, ref string, cause error) ([]string, error) {
	if err := s.docker.Remove(ctx, name); err != nil {
		s.forgetRestoreRemoval(name)
		return []string{name}, fmt.Errorf("%w; the new container could not be removed: %w", cause, err)
	}
	if err := s.docker.ImageTag(ctx, in.Image, ref); err != nil {
		log.Printf("api: update-after-backup: point %s back at the image of %q: %v", ref, name, err) //nolint:gosec // G706: name is %q-quoted
	}
	if err := s.docker.CreateAndStart(ctx, in, true); err != nil {
		if live, lErr := s.docker.InspectName(ctx, name); lErr == nil && live != "" {
			s.forgetRestoreRemoval(name)
		}
		return []string{name}, fmt.Errorf("%w; the previous image did not start either: %w", cause, err)
	}
	s.forgetRestoreRemoval(name)
	return s.rejoinAfterUpdate(ctx, name, in.ID), fmt.Errorf("%w; it runs its previous image again", cause)
}

// rejoinAfterUpdate moves the containers bound to the old ID onto the recreated
// container and returns those it could not bring over.
func (s *Service) rejoinAfterUpdate(ctx context.Context, name, oldID string) []string {
	r, ok := s.docker.(backup.NamespaceRejoiner)
	if !ok {
		return nil
	}
	notBack, err := r.RejoinNamespace(ctx, oldID, name)
	if err != nil {
		log.Printf("api: update-after-backup: containers sharing a namespace with %q: %v", name, err) //nolint:gosec // G706: name is %q-quoted
	}
	return notBack
}

// markUpdateRemoval records the container an update is about to remove, so the
// next boot creates it when the process dies before the update has. Failing to
// record it costs only that.
func (s *Service) markUpdateRemoval(name string, in model.Inspect, oldID string) {
	def, err := json.Marshal(in)
	if err == nil {
		err = s.store.MarkRestoreRemoval(store.RestoreRemoval{Name: name, Definition: string(def), OldID: oldID, At: time.Now().Unix(), Update: true})
	}
	if err != nil {
		log.Printf("api: update-after-backup: record the removal of %q: %v", name, err) //nolint:gosec // G706: name is %q-quoted
	}
}

// reconcileUnraidUpdateStatus asks the platform to refresh its own cached
// update status for a container BombVault just recreated (#116), so (on
// Unraid) the Docker tab's stale "update available" banner clears. The actual
// host-side step lives behind s.platformFn() (see
// platform.Platform.ReconcileContainerUpdateStatus — Unraid's PHP-over-SSH
// recheck; a no-op on any platform without an equivalent). This wrapper is
// the non-fatal/best-effort boundary, unchanged from before the Platform
// seam: a nil SSH link, a non-Unraid platform, or a command error is only
// logged and never affects the backup or update outcome.
func (s *Service) reconcileUnraidUpdateStatus(ctx context.Context, ref string) {
	if err := s.platformFn().ReconcileContainerUpdateStatus(ctx, s.ssh, ref); err != nil {
		log.Printf("api: update-after-backup: unraid update-status reconcile for %q failed (harmless): %v", ref, err) //nolint:gosec // G706: ref is %q-quoted
	}
}

// setUpdateCheck stamps the outcome of a completed post-backup update check on
// the container's target row (last_update_check/last_update_result), so the
// Containers page can show "checked, up to date / updated / check failed"
// without a per-night run row. Best-effort: a store error is only logged.
func (s *Service) setUpdateCheck(name, result string) {
	if err := s.store.SetUpdateCheck(name, time.Now().Unix(), result); err != nil {
		log.Printf("api: update-after-backup: %q could not record update check: %v", name, err) //nolint:gosec // G706: name is %q-quoted
	}
}

// recordUpdateFailure records a FAILED "update" run so a reached-but-failed
// post-backup update — a registry check that failed before we could tell whether a
// newer image exists — is visible in Run History and the Activity Log rather than
// only the server log (#95). It also stamps the target's update-check outcome as
// 'failed'. Best-effort: the backup already succeeded, so a bookkeeping error
// here is only logged. (An update that WAS available but failed to apply is
// recorded separately by the recreate path.)
func (s *Service) recordUpdateFailure(name, targetID string, cause error) {
	s.setUpdateCheck(name, "failed")
	// No ctx reaches this function (recordUpdateFailure takes none) — this "update"
	// kind run is never part of a "Backup Everything" pass's group-stamped children
	// (see runGroupKey's doc comment), so context.Background() is a genuine no-op,
	// not a stand-in for a real context that was dropped.
	runID, rErr := runsAdapter{st: s.store, ctx: context.Background()}.Start(targetID, "update")
	if rErr != nil {
		log.Printf("api: update-after-backup: %q could not record update failure: %v (cause: %v)", name, rErr, cause) //nolint:gosec // G706: name is %q-quoted
		return
	}
	_ = runsAdapter{st: s.store, ctx: context.Background()}.Finish(runID, "failed", backup.Summary{}, truncateRunErr(cause))
}

// StartBackupAll launches a server-side batch backup of the named containers,
// running them sequentially in a background goroutine. This is the robust path
// for "back up all selected": it runs ON THE SERVER, so it survives the browser
// that started it going away (closing the tab, or — the case that bit a user —
// stopping the very container the BombVault UI is open in). Self and blank names
// are skipped, and a single container failing is logged and the batch continues.
//
// It returns (false, nil) if a batch is already running (the caller answers 409),
// or (false, err) if the containers domain is already busy with another op
// (scheduled backup/restore/prune/…) — a clear busy error the handler maps to a
// 409, instead of launching a goroutine that then blocks silently on the lock.
// Progress is published under "batch:containers" for an overall indicator, while
// each container still publishes its own "container:<name>" bar as it runs.
//
// Unlike a SCHEDULED domain run (which aggregates its Healthchecks pings into one
// per run, #49), this manual multi-select keeps the per-item Healthchecks ping: it
// backs up an arbitrary user-chosen SUBSET, not the whole domain, so pinging the
// domain check "success" here would reset the scheduled-cadence monitor and could
// mask a genuinely overdue scheduled backup. Each item therefore pings as normal.
func (s *Service) StartBackupAll(ctx context.Context, names []string) (bool, error) {
	if !s.batchActive.CompareAndSwap(false, true) {
		return false, s.batchRefusal()
	}
	if op, busy := s.busyForUser("containers"); busy {
		s.batchActive.Store(false)
		return false, domainBusyError{op: op, domain: "containers"}
	}
	// Detach immediately so the run — and the self-detection it depends on — is
	// independent of the request that started it (which is canceled the moment the
	// handler returns). Each per-container Backup applies its own hard timeout, so
	// the batch needs no deadline of its own; WithoutCancel keeps request values
	// without a cancel func to leak.
	// #95: suppress each container's inline off-site replication; the whole batch is
	// replicated ONCE after the loop (ReplicateOffsiteAfterBulk below), mirroring the
	// scheduled path instead of re-opening the off-site repo per container.
	bctx := WithBulkReplicateSuppressed(context.WithoutCancel(ctx))
	go func() {
		// Batch-level safety net: a panic OUTSIDE the per-item loop (ordering,
		// publishBatch, the post-loop prune/replicate) has no single container to
		// blame, so there is nothing for onPanic to close out — just contain it.
		// Each ITEM inside the loop gets its own, more precise recovery below
		// (backupOneForBatch), so one bad container can't abort the rest of the
		// batch — matching how a normal per-item error already only counts
		// against that one item.
		defer s.recoverOperation("backup-all", nil, nil)
		defer s.batchActive.Store(false)

		self := s.selfContainerName(bctx)
		queue := make([]string, 0, len(names))
		for _, n := range names {
			if n != "" && n != self {
				queue = append(queue, n)
			}
		}
		// #119: sequence the batch by the user's explicit manual backup order first,
		// then most-overdue-first as the tiebreak — the same ordering a scheduled run
		// uses. A store error here must never abort the batch (do not regress), so the
		// original selection order is kept as the fallback.
		if ordered, err := s.store.OrderContainerNamesForRun(queue); err != nil {
			log.Printf("api: backup-all: order containers: %v (using selection order)", err)
		} else {
			queue = ordered
		}
		total := len(queue)
		const key = "batch:containers"
		s.publishBatch(key, 0, true)
		ok, fail, skipped := 0, 0, 0
		for i, n := range queue {
			if err := s.backupOneForBatch(bctx, n); err != nil {
				if errors.Is(err, backup.ErrContainerNotInstalled) {
					skipped++                                                                   // removed container: a skip (already recorded), not a batch failure (#57)
					log.Printf("api: backup-all: %q skipped — not installed (backups only)", n) //nolint:gosec // G706: n is %q-quoted
				} else if _, deferred := backup.IsDeferred(err); deferred || errors.Is(err, ErrNoPlace) {
					skipped++
					log.Printf("api: backup-all: %q skipped: %v", n, err) //nolint:gosec // G706: n is %q-quoted
				} else {
					fail++
					log.Printf("api: backup-all: %q failed (continuing): %v", n, err) //nolint:gosec // G706: n is %q-quoted
				}
			} else {
				ok++
			}
			s.publishBatch(key, float64(i+1)/float64(total)*100, true)
		}
		s.publishBatch(key, 100, false)
		// Each compose stack's project directory, once for the whole batch rather
		// than once per member. Under bctx its retention forgets without --prune,
		// like every member's, so the one prune below reclaims the space for both.
		if err := s.BackupStacks(bctx, queue); err != nil {
			// Never fails the batch: the members are already safely backed up,
			// and a project folder that could not be read is its own problem to
			// report rather than a reason to call the whole round failed.
			log.Printf("api: backup-all: %v", err)
		}
		// Retention first: ONE local prune for the whole batch (each container's
		// forget ran WITHOUT --prune under the bulk flag), BEFORE the batched
		// off-site replication — fewer snapshots left to copy.
		s.PruneAfterBulk(bctx, "containers")
		// #95: one batched off-site replication after the whole manual batch (no-op
		// unless containers replicate on a blank/coupled schedule with an off-site
		// repo). The per-container inline copy was suppressed via the bulk flag on bctx.
		s.ReplicateOffsiteAfterBulk(bctx, "containers")
		// One repo-size sample for the whole round, here rather than after every
		// container (see collectStatsAfterItem). Last, so it measures the repo the
		// round actually left behind: after the prune reclaimed space and after the
		// off-site copy, not somewhere in the middle of both.
		s.maybeCollectStats(bctx, "containers")
		log.Printf("api: backup-all done: %d ok, %d skipped, %d failed (of %d requested %d)", ok, skipped, fail, total, len(names))
	}()
	return true, nil
}

// backupOneForBatch backs up a single queued container on behalf of
// StartBackupAll, containing any panic to just this item (recoverOperation)
// so one container's crash counts as that one item failing — exactly like a
// normal error already does — instead of aborting every container still
// queued behind it. On a recovered panic it also closes out the run
// StartRun'd deep inside backup.BackupContainer as failed (failStuckRun):
// that call is a plain sequential call, not deferred, so it would otherwise
// never be reached and the run would sit "running" forever.
func (s *Service) backupOneForBatch(ctx context.Context, name string) (err error) {
	// recoverOperation must be deferred DIRECTLY (not wrapped in a `defer
	// func(){...}()` closure) — see its doc comment: recover() only works when
	// called directly by a deferred function, so &err is how it hands the
	// panic back to this function's named return instead of a normal return
	// value.
	defer s.recoverOperation("backup-all: "+name, &err, func(msg string) {
		if tg, tErr := s.store.GetTargetByContainer(name); tErr == nil {
			s.failStuckRun(tg.ID, msg)
		}
	})
	_, err = s.Backup(ctx, name)
	return err
}

// StartBackup launches a single container backup in a background goroutine and
// returns immediately. Like StartBackupAll, this is the robust path: the work
// runs ON THE SERVER, so it survives the browser that started it going away —
// including the case that bit a user, where backing up the reverse-proxy
// container BombVault's UI runs through severs the request connection while the
// backup is still in flight. The per-container "container:<name>" progress bar
// keeps reporting over SSE so the SPA can watch completion.
//
// It shares batchActive with StartBackupAll so a single backup and a batch can
// never overlap (the same repo lock would otherwise serialise them anyway).
// Returns (false, nil) if a backup/batch is already running (the caller answers
// busy), or (false, err) if the containers domain is already busy with another op.
func (s *Service) StartBackup(ctx context.Context, name string) (bool, error) {
	if err := s.refuseNoPlace("containers", name); err != nil {
		return false, err
	}
	if !s.batchActive.CompareAndSwap(false, true) {
		return false, s.batchRefusal()
	}
	if op, busy := s.busyForUser("containers"); busy {
		s.batchActive.Store(false)
		return false, domainBusyError{op: op, domain: "containers"}
	}
	// Detach so the run is independent of the request that started it (canceled
	// the moment the handler returns); Backup applies its own hard timeout.
	bctx := context.WithoutCancel(ctx)
	go func() {
		defer s.recoverOperation("backup: "+name, nil, func(msg string) {
			if tg, tErr := s.store.GetTargetByContainer(name); tErr == nil {
				s.failStuckRun(tg.ID, msg)
			}
		})
		defer s.batchActive.Store(false)
		if _, err := s.Backup(bctx, name); err != nil {
			if errors.Is(err, backup.ErrContainerNotInstalled) {
				log.Printf("api: backup: %q skipped — not installed (backups only)", name) //nolint:gosec // G706: name is %q-quoted
			} else {
				log.Printf("api: backup: %q %s: %v", name, backupEnding(err), err) //nolint:gosec // G706: name is %q-quoted
			}
		}
	}()
	return true, nil
}

// StartBackupVM launches a single VM backup in a background goroutine and
// returns immediately, mirroring StartBackup for the VM domain. Progress is
// published under "vm:<name>". Shares batchActive (no overlap with any other
// backup); returns (false, nil) if one is already running, or (false, err) if the
// vms domain is already busy with another op.
func (s *Service) StartBackupVM(ctx context.Context, name string) (bool, error) {
	if err := s.refuseNoPlace("vms", name); err != nil {
		return false, err
	}
	if !s.batchActive.CompareAndSwap(false, true) {
		return false, s.batchRefusal()
	}
	if op, busy := s.busyForUser("vms"); busy {
		s.batchActive.Store(false)
		return false, domainBusyError{op: op, domain: "vms"}
	}
	bctx := context.WithoutCancel(ctx)
	go func() {
		defer s.recoverOperation("backup vm: "+name, nil, func(msg string) {
			if tg, tErr := s.store.GetVMTargetByName(name); tErr == nil {
				s.failStuckRun(tg.ID, msg)
			}
		})
		defer s.batchActive.Store(false)
		if _, err := s.BackupVM(bctx, name); err != nil {
			log.Printf("api: backup vm: %q %s: %v", name, backupEnding(err), err) //nolint:gosec // G706: name is %q-quoted
		}
	}()
	return true, nil
}

// StartBackupFlash launches the singleton flash backup in a background goroutine
// and returns immediately, mirroring StartBackup. Progress is published under
// "flash". Shares batchActive; returns (false, nil) if a backup is already
// running, or (false, err) if the flash domain is already busy with another op.
func (s *Service) StartBackupFlash(ctx context.Context) (bool, error) {
	if s.platformFn().Kind() != platform.KindUnraid {
		return false, s.unraidPlatformMismatchError("the flash backup")
	}
	if err := s.refuseNoPlace("flash", ""); err != nil {
		return false, err
	}
	if !s.batchActive.CompareAndSwap(false, true) {
		return false, s.batchRefusal()
	}
	if op, busy := s.busyForUser("flash"); busy {
		s.batchActive.Store(false)
		return false, domainBusyError{op: op, domain: "flash"}
	}
	bctx := context.WithoutCancel(ctx)
	go func() {
		defer s.recoverOperation("backup flash: "+store.FlashTargetID, nil, func(msg string) {
			s.failStuckRun(store.FlashTargetID, msg)
		})
		defer s.batchActive.Store(false)
		if _, err := s.BackupFlash(bctx); err != nil {
			log.Printf("api: backup flash %s: %v", backupEnding(err), err)
		}
	}()
	return true, nil
}

// StartBackupConfig launches the singleton config self-backup in a background
// goroutine and returns immediately, mirroring StartBackupFlash. Progress is
// published under "config". Shares batchActive; returns (false, nil) if a backup
// is already running, or (false, err) if the config domain is already busy with
// another op.
func (s *Service) StartBackupConfig(ctx context.Context) (bool, error) {
	if err := s.refuseNoPlace("config", ""); err != nil {
		return false, err
	}
	if !s.batchActive.CompareAndSwap(false, true) {
		return false, s.batchRefusal()
	}
	if op, busy := s.busyForUser("config"); busy {
		s.batchActive.Store(false)
		return false, domainBusyError{op: op, domain: "config"}
	}
	bctx := context.WithoutCancel(ctx)
	go func() {
		defer s.recoverOperation("backup config: "+store.ConfigTargetID, nil, func(msg string) {
			s.failStuckRun(store.ConfigTargetID, msg)
		})
		defer s.batchActive.Store(false)
		if _, err := s.BackupConfig(bctx); err != nil {
			log.Printf("api: backup config %s: %v", backupEnding(err), err)
		}
	}()
	return true, nil
}

// StartBackupFileSet launches a single file-set backup in a background
// goroutine and returns immediately, mirroring StartBackupVM for the files
// domain. id is the set's stable store id; progress is published under
// "files:<name>". Shares batchActive (no overlap with any other backup);
// returns (false, nil) if one is already running, or (false, err) if the files
// domain is already busy with another op.
func (s *Service) StartBackupFileSet(ctx context.Context, id string) (bool, error) {
	if _, err := s.store.GetFileSet(id); err != nil {
		return false, errFileSetNotFound
	}
	if err := s.refuseNoPlace("files", id); err != nil {
		return false, err
	}
	if !s.batchActive.CompareAndSwap(false, true) {
		return false, s.batchRefusal()
	}
	if op, busy := s.busyForUser("files"); busy {
		s.batchActive.Store(false)
		return false, domainBusyError{op: op, domain: "files"}
	}
	bctx := context.WithoutCancel(ctx)
	go func() {
		defer s.recoverOperation("backup file set: "+id, nil, func(msg string) {
			s.failStuckRun(id, msg) // id IS the runs.target_id for a file set — no lookup needed
		})
		defer s.batchActive.Store(false)
		if _, err := s.BackupFileSet(bctx, id); err != nil {
			log.Printf("api: backup file set: %q %s: %v", id, backupEnding(err), err) //nolint:gosec // G706: id is %q-quoted
		}
	}()
	return true, nil
}

// StartBackupFilesAll launches sequential backups for the given file-set ids in
// one background batch and returns immediately, mirroring StartBackupAll for
// the files domain. Unlike the containers batch there is no self-container to
// skip — every non-empty id is attempted, failures logged and counted without
// aborting the rest. Overall progress is published under "batch:files" while
// each set still publishes its own "files:<name>" bar as it runs. Shares
// batchActive; returns (false, nil) if a backup/batch is already running, or
// (false, err) if the files domain is already busy with another op.
func (s *Service) StartBackupFilesAll(ctx context.Context, ids []string) (bool, error) {
	if !s.batchActive.CompareAndSwap(false, true) {
		return false, s.batchRefusal()
	}
	if op, busy := s.busyForUser("files"); busy {
		s.batchActive.Store(false)
		return false, domainBusyError{op: op, domain: "files"}
	}
	// Detach immediately so the batch is independent of the request that started
	// it (canceled the moment the handler returns). Each per-set BackupFileSet
	// applies its own hard timeout, so the batch needs no deadline of its own.
	// #95: suppress each set's inline off-site replication; the whole batch is
	// replicated ONCE after the loop (ReplicateOffsiteAfterBulk below), mirroring
	// the containers batch instead of re-opening the off-site repo per set.
	bctx := WithBulkReplicateSuppressed(context.WithoutCancel(ctx))
	go func() {
		// See StartBackupAll's identical pair of defers for why: this one contains
		// a panic OUTSIDE the per-item loop, while each item inside the loop gets
		// its own more precise recovery (backupFileSetOneForBatch) so one bad set
		// can't abort the rest of the batch.
		defer s.recoverOperation("backup-files-all", nil, nil)
		defer s.batchActive.Store(false)

		queue := make([]string, 0, len(ids))
		for _, id := range ids {
			if id != "" {
				queue = append(queue, id)
			}
		}
		total := len(queue)
		const key = "batch:files"
		s.publishBatch(key, 0, true)
		ok, fail, skipped := 0, 0, 0
		for i, id := range queue {
			if err := s.backupFileSetOneForBatch(bctx, id); errors.Is(err, ErrNoPlace) {
				skipped++
				log.Printf("api: backup-files-all: %q skipped: %v", id, err) //nolint:gosec // G706: id is %q-quoted
			} else if err != nil {
				fail++
				log.Printf("api: backup-files-all: %q failed (continuing): %v", id, err) //nolint:gosec // G706: id is %q-quoted
			} else {
				ok++
			}
			s.publishBatch(key, float64(i+1)/float64(total)*100, true)
		}
		s.publishBatch(key, 100, false)
		// Retention first: ONE local prune for the whole batch (each set's forget
		// ran WITHOUT --prune under the bulk flag), BEFORE the batched off-site
		// replication — fewer snapshots left to copy.
		s.PruneAfterBulk(bctx, "files")
		// #95: one batched off-site replication after the whole manual batch (no-op
		// unless files replicate on a blank/coupled schedule with an off-site
		// repo). The per-set inline copy was suppressed via the bulk flag on bctx.
		s.ReplicateOffsiteAfterBulk(bctx, "files")
		// One sample for the whole round, exactly as the container batch does.
		s.maybeCollectStats(bctx, "files")
		log.Printf("api: backup-files-all done: %d ok, %d skipped, %d failed (of %d requested %d)", ok, skipped, fail, total, len(ids))
	}()
	return true, nil
}

// backupFileSetOneForBatch backs up a single queued file set on behalf of
// StartBackupFilesAll — see backupOneForBatch (the containers-batch
// counterpart) for why each item gets its own recovery instead of one shared
// at the batch level. id is already the runs.target_id (no lookup needed).
func (s *Service) backupFileSetOneForBatch(ctx context.Context, id string) (err error) {
	// See backupOneForBatch for why this must be a direct defer, not wrapped.
	defer s.recoverOperation("backup-files-all: "+id, &err, func(msg string) {
		s.failStuckRun(id, msg)
	})
	_, err = s.BackupFileSet(ctx, id)
	return err
}

// orderVMNamesForRun sequences a manual VM batch the way a scheduled VM run is
// sequenced: the operator's explicit backup order first, then the name order
// for the rest. A selected VM that has no stored row yet keeps its place in the
// selection instead of being dropped.
func (s *Service) orderVMNamesForRun(names []string) []string {
	stored, err := s.store.ListVMTargets()
	if err != nil {
		log.Printf("api: backup-vms-all: read vm targets: %v (using selection order)", err)
		return names
	}
	store.SortVMTargetsForRun(stored)
	requested := make(map[string]bool, len(names))
	for _, n := range names {
		requested[n] = true
	}
	seen := make(map[string]bool, len(names))
	out := make([]string, 0, len(names))
	for _, vm := range stored {
		if requested[vm.Name] && !seen[vm.Name] {
			out = append(out, vm.Name)
			seen[vm.Name] = true
		}
	}
	for _, n := range names {
		if !seen[n] {
			out = append(out, n)
			seen[n] = true
		}
	}
	return out
}

// StartBackupVMsAll launches sequential backups for the named VMs in one
// background batch and returns immediately, mirroring StartBackupFilesAll for
// the VM domain. Two rules come from the existing VM paths: the queue runs in
// the operator's backup order whatever order the caller passed, and a VM the
// host no longer defines is a skip rather than a batch failure. Overall progress
// is published under "batch:vms" while each VM still publishes its own
// "vm:<name>" bar as it runs. Shares batchActive; returns (false, nil) if a
// backup/batch is already running, or (false, err) if the vms domain is already
// busy with another op.
func (s *Service) StartBackupVMsAll(ctx context.Context, names []string) (bool, error) {
	if !s.batchActive.CompareAndSwap(false, true) {
		return false, s.batchRefusal()
	}
	if op, busy := s.busyForUser("vms"); busy {
		s.batchActive.Store(false)
		return false, domainBusyError{op: op, domain: "vms"}
	}
	// Detach immediately so the batch is independent of the request that started
	// it (canceled the moment the handler returns). Each per-VM BackupVM applies
	// its own hard timeout, so the batch needs no deadline of its own.
	// #95: the bulk flag suppresses each VM's inline off-site replication so the
	// whole batch is replicated once after the loop.
	bctx := WithBulkReplicateSuppressed(context.WithoutCancel(ctx))
	go func() {
		// See StartBackupAll's identical pair of defers. This one contains a panic
		// outside the per-item loop; inside it every VM has its own recovery in
		// backupVMOneForBatch, so one bad VM cannot abort the rest of the batch.
		defer s.recoverOperation("backup-vms-all", nil, nil)
		defer s.batchActive.Store(false)

		queue := make([]string, 0, len(names))
		for _, n := range names {
			if n != "" {
				queue = append(queue, n)
			}
		}
		queue = s.orderVMNamesForRun(queue)
		total := len(queue)
		const key = "batch:vms"
		s.publishBatch(key, 0, true)
		ok, fail, skipped := 0, 0, 0
		for i, n := range queue {
			if err := s.backupVMOneForBatch(bctx, n); err != nil {
				if errors.Is(err, backup.ErrVMNotInstalled) {
					skipped++
					log.Printf("api: backup-vms-all: %q skipped: not defined on the host", n) //nolint:gosec // G706: n is %q-quoted
				} else if errors.Is(err, ErrNoPlace) {
					skipped++
					log.Printf("api: backup-vms-all: %q skipped: %v", n, err) //nolint:gosec // G706: n is %q-quoted
				} else {
					fail++
					log.Printf("api: backup-vms-all: %q failed (continuing): %v", n, err) //nolint:gosec // G706: n is %q-quoted
				}
			} else {
				ok++
			}
			s.publishBatch(key, float64(i+1)/float64(total)*100, true)
		}
		s.publishBatch(key, 100, false)
		// Retention first, so the off-site copy below has fewer snapshots to
		// carry. Each VM's forget already ran inline without a prune under the
		// bulk flag, so this is a plain space reclaim for the whole batch.
		s.PruneAfterBulk(bctx, "vms")
		s.ReplicateOffsiteAfterBulk(bctx, "vms")
		// One repository sample for the whole round rather than one per VM.
		s.maybeCollectStats(bctx, "vms")
		log.Printf("api: backup-vms-all done: %d ok, %d skipped, %d failed (of %d requested %d)", ok, skipped, fail, total, len(names))
	}()
	return true, nil
}

// backupVMOneForBatch backs up a single queued VM on behalf of
// StartBackupVMsAll. See backupOneForBatch, the containers-batch counterpart,
// for why each item gets its own recovery instead of one shared at the batch
// level.
func (s *Service) backupVMOneForBatch(ctx context.Context, name string) (err error) {
	// See backupOneForBatch for why this must be a direct defer, not wrapped.
	defer s.recoverOperation("backup-vms-all: "+name, &err, func(msg string) {
		if tg, tErr := s.store.GetVMTargetByName(name); tErr == nil {
			s.failStuckRun(tg.ID, msg)
		}
	})
	_, err = s.BackupVM(ctx, name)
	return err
}

// BackupInProgress reports whether a single backup, a batch, or a restore is
// currently running (they share the same single-flight guard). It lets callers
// — and tests — observe when the detached goroutine has fully finished.
func (s *Service) BackupInProgress() bool { return s.batchActive.Load() }

// recoverOperation is deferred FIRST — i.e. before every other defer — in
// every backup/restore/replication goroutine below (defers run LIFO, so being
// registered first means it is the LAST one to run: every other cleanup defer
// in the same goroutine, like releasing batchActive or unregistering a cancel
// key, already fired normally before this one ever sees the panic). It
// contains a panic to the ONE operation that raised it — logged here with a
// stack trace — instead of letting it reach the top of the goroutine
// unrecovered, which crashes the ENTIRE process: the HTTP server, the SSE
// progress stream, and every OTHER domain's concurrently in-flight
// backup/restore/replication along with it. This mirrors
// internal/schedule.Scheduler's cron.Recover, which already gives the
// byte-identical CRON-triggered path (the same svc.Backup/BackupVM/etc, wired
// in cmd/bombvault/main.go) this exact protection — see Scheduler.New's doc
// comment for why that exists.
//
// onPanic, when non-nil, is called ONLY on a recovered panic, with a short
// message describing it. Callers use it to close out whatever run record this
// operation would otherwise leave stuck "running" forever: unlike a full
// process crash, there is no restart here to trigger
// store.Repo.ReapInterruptedRuns, so nothing else will ever do it. It is
// never called on the overwhelmingly common non-panic path, so it is safe for
// it to do a store lookup that a happy-path caller wouldn't want to pay for.
//
// errOut, when non-nil, receives the panic converted to an error — for a
// caller with its own error result (e.g. a per-item batch helper that must
// keep the surrounding loop's existing "one bad item doesn't abort the rest"
// behaviour) to propagate like any other failure. This is an OUT PARAMETER,
// not a return value, and that is deliberate: recover() only has any effect
// when called directly by a deferred function (a nested call to it from
// inside a plain function that a defer merely INVOKES does not count, and
// silently fails to recover anything — a genuine Go gotcha, not a style
// preference). recoverOperation must therefore always be the direct target of
// `defer` — `defer s.recoverOperation(...)`, never wrapped in a `defer
// func(){ ... s.recoverOperation(...) ... }()` closure — and a plain return
// value would be unreachable from such a call. A caller with nothing to
// propagate to (every single-target Start* goroutine below) passes nil.
func (s *Service) recoverOperation(op string, errOut *error, onPanic func(msg string)) {
	r := recover()
	if r == nil {
		return
	}
	const stackSize = 64 << 10 // matches robfig/cron's own Recover chain wrapper
	buf := make([]byte, stackSize)
	buf = buf[:runtime.Stack(buf, false)]
	log.Printf("api: %s: panic recovered (operation aborted, process unaffected): %v\n%s", op, r, buf) //nolint:gosec // G706: op is a fixed literal, sometimes suffixed with a target name/id/domain already boundary-validated (validResourceName, validVMName, or a fixed switch of domain literals) before this goroutine ever started — never raw, unvalidated request input
	msg := fmt.Sprintf("internal error (recovered panic): %v", r)
	if onPanic != nil {
		onPanic(msg)
	}
	if errOut != nil {
		*errOut = errors.New(msg)
	}
}

// failStuckRun marks targetID's still-"running" run row as failed after a
// recovered panic (store.Repo.FailRunningRun), for recoverOperation callers
// that only know the run's TARGET, not its specific run id — the deep
// orchestrator that called store.StartRun for it panicked before it could
// reach the matching store.FinishRun. Scoped to targetID so it can never
// disturb a different target's genuinely in-flight run (see
// FailRunningRun's own doc comment). msg is bounded through truncateRunErr —
// the same cap every other run-error path (finishRestoreRun, FinishRun
// callers) already applies — before being stored. Best-effort: a store error
// here is logged, never returned — the panic itself is already logged by the
// caller either way. A blank targetID (nothing resolved, or no target row
// exists yet) is a silent no-op — nothing was started, so nothing is stuck.
func (s *Service) failStuckRun(targetID, msg string) {
	if targetID == "" {
		return
	}
	if _, err := s.store.FailRunningRun(targetID, truncateRunErr(errors.New(msg))); err != nil {
		log.Printf("api: mark stuck run failed for target %q: %v", targetID, err) //nolint:gosec // G706: targetID is a store-generated id / fixed literal, %q-quoted
	}
}

// publishBatch emits an overall batch-progress event (no-op without a store).
func (s *Service) publishBatch(key string, percent float64, active bool) {
	if s.progress == nil {
		return
	}
	s.progress.Publish(progress.Event{Key: key, Phase: "backup", Percent: percent, Active: active})
}

// defsDir returns the directory INSIDE the containers repo (repo/def) where the
// encrypted container definitions are mirrored for disaster recovery. Keeping them
// inside the repo makes a copy of the repo folder self-contained — the DR
// definitions travel with it — and leaves the backup root uncluttered. "def" never
// collides with restic's own repo entries (config, data, index, keys, locks,
// snapshots), and restic ignores unknown subdirectories.
func (s *Service) defsDir(settings store.Settings) (string, error) {
	repo, err := s.containersRepoPath(settings)
	if err != nil {
		return "", err
	}
	return defsDirFor(repo), nil
}

// itemDefsDir picks where to look for a rediscovered item's definition mirror:
// beside its own snapshots when it was found in a named repository (#204), the
// domain's mirror otherwise. Empty when the named repository is remote or gone,
// which leaves the caller on the domain's mirror.
func (s *Service) itemDefsDir(repoID string, forVM bool) string {
	if strings.TrimSpace(repoID) == "" {
		return ""
	}
	named, err := s.store.GetNamedRepo(repoID)
	if err != nil {
		return ""
	}
	loc, rErr := s.resolveRepo(named.Repo)
	if rErr != nil || restic.IsRemoteRepo(loc) {
		return ""
	}
	if forVM {
		return vmDefsDirFor(loc)
	}
	return defsDirFor(loc)
}

// defsDirFor is defsDir for ONE repository, so an item on a named repository
// (#204) can have its definition mirrored beside its own snapshots.
//
// defsDir's whole argument is that a copy of the repository folder is
// self-contained: the definitions travel with it. That was false for exactly
// the items this feature created - their snapshots went to a named repository
// while their definitions stayed in the domain's, so discovery found their
// names there and had nothing to rebuild them from. A remote repository has no
// folder to write into and keeps the domain's location, which is the honest
// answer rather than a silent nothing.
func defsDirFor(repo string) string { return filepath.Join(repo, "def") }

// vmDefsDirFor is the same for VMs.
func vmDefsDirFor(repo string) string { return filepath.Join(repo, "vm-def") }

// legacyDefsDir is the pre-v5.4.1 container defs location (a sibling of the repo).
// Still read as a fallback and migrated away by migrateLegacyDefs.
func (s *Service) legacyDefsDir(settings store.Settings) (string, error) {
	repo, err := s.containersRepoPath(settings)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(repo), "bombvault-defs"), nil
}

// ensureDefsDir creates the disaster-recovery defs directory and makes sure it is
// world-traversable (0755). It lives on the operator's backup storage — typically
// a network share the operator also copies off-box for a second copy — so a
// non-root SMB user must be able to read it; the .def files inside are ALWAYS
// APP_KEY-encrypted, so the looser mode exposes nothing (the restic repo beside it
// is likewise readable). Chmod (not just MkdirAll) heals a directory an older
// version created at 0700, which locked SMB users out of the whole backup folder.
func ensureDefsDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // G301: backup share must be readable by the off-server sync tool; .def contents are encrypted
		return err
	}
	if err := os.Chmod(dir, 0o755); err != nil { //nolint:gosec // G302: see above — must be sync-readable; contents are encrypted
		return err
	}
	return nil
}

// writeDef writes an encrypted definition into the defs dir readable (0644) by the
// off-server sync tool that copies the backup share. os.WriteFile keeps the mode of
// an EXISTING file, so an explicit Chmod is required to heal a .def an older version
// wrote at 0600 (and to defeat a strict process umask); the contents are always
// APP_KEY-encrypted, so 0644 exposes nothing.
func writeDef(dir, fn string, enc []byte) error {
	final := filepath.Join(dir, fn)
	tmp := final + ".tmp"
	if err := os.WriteFile(tmp, enc, 0o644); err != nil { //nolint:gosec // G306: encrypted contents; backup share must be sync-readable. fn validated by defFileName; dir is operator-configured
		return err
	}
	// os.WriteFile keeps an EXISTING file's mode, so force 0644 (and defeat a strict
	// umask) to heal a leftover tmp and guarantee the sync tool can read it.
	if cErr := os.Chmod(tmp, 0o644); cErr != nil { //nolint:gosec // G302: see above
		_ = os.Remove(tmp) //nolint:gosec // G703: tmp = final+".tmp"; final = Join(dir, fn); fn validated by defFileName, dir operator-configured
		return cErr
	}
	// Atomic swap so a reader — or migrateLegacyDefs, which deletes the legacy source
	// once the destination exists — can never observe a half-written def as complete
	// (both paths sit on the same backup storage, so os.Rename is atomic).
	if rErr := os.Rename(tmp, final); rErr != nil { //nolint:gosec // G703: tmp/final derived from Join(dir, fn); fn validated by defFileName, dir operator-configured
		_ = os.Remove(tmp) //nolint:gosec // G703: see above
		return rErr
	}
	return nil
}

// makeRepoReadable relaxes a LOCAL restic repo tree so the operator can copy it
// off-box (e.g. a second drive over SMB) as a non-root user. restic, run as root,
// writes the repo 0700/0600, which locks a non-root sync tool out of the whole
// folder; the repo is encrypted, so adding group/other READ (and dir traverse)
// exposes nothing. Only entries actually missing the bits are chmod'd, so a repeat
// walk issues almost no chmod syscalls; the directory walk itself still runs after
// every backup, but its cost is negligible next to the backup it follows. It runs
// per-container backup (the single choke point for every code path) rather than
// once per batch, trading a redundant walk for simplicity and total coverage.
// Best-effort: a walk/chmod error must never fail a good backup, and a non-local
// repo path (an off-site rclone remote) simply yields a walk error and is skipped.
//
// MEASURED, and the "negligible" above was wrong ([5437]). Against a real 123 GB
// repository of 8119 entries spread over four array disks: the bare WalkDir costs
// 43 ms, the same walk with d.Info() costs 592 ms, and reading the same files
// directly instead of through /mnt/user costs 16 ms. So 93% of it is one lstat
// per entry, and shfs multiplies that by about 37. Cold and warm measured the
// same (94 ms against 74 ms on an untouched repository), so it is the steady
// state, not a first-run effect. Against that stood a run history of 859 real
// backups: median 2 s, and 261 of them under one second. This walk runs inside
// Backup() before it returns, so it was roughly a third of a median run and the
// larger part of the fastest third. It also grew with the REPOSITORY, which only
// ever gets bigger, rather than with the run.
//
// What the same measurement pointed at: of those 8119 entries exactly FOUR
// needed a chmod, and all four were files restic had just written (two packs,
// two index files). Adding a file always updates its directory's mtime, so a
// directory untouched since the last clean pass cannot contain an entry that
// pass did not already relax. Stat the 263 directories, skip the contents of the
// unchanged ones: same result, about 20 ms.
//
// MTIME DOES NOT PROPAGATE UPWARDS, and getting that wrong is the whole
// difficulty here. Writing data/bb/newpack updates bb's mtime and leaves data's
// mtime exactly as it was. So a walk that skips a directory wholesale the moment
// its own mtime looks old skips every subtree under it too, and data/ is old
// almost always - the first version of this did precisely that and relaxed
// nothing at all after the first pass. Directories are therefore ALWAYS
// descended into. What the shortcut saves is the per-FILE lstat inside a
// directory whose own entries have not changed, which is where the 8119 stats
// actually were: 263 directory stats instead of 8119 file stats.
//
// Two things keep that from becoming a coverage hole. The stamp only advances
// after a pass that saw NO errors, so a pass that failed halfway repeats in full
// rather than marking unseen directories as done. And a stamp older than
// fullSweepAfter is ignored outright, which repairs the one case the mtime
// shortcut genuinely cannot see: something outside BombVault chmod'ing a file
// restrictive without touching its directory.
func makeRepoReadable(repo, stampDir string) {
	// Without a data directory there is nowhere to keep a stamp, and a relative
	// one would land in the working directory, so every pass walks everything.
	if stampDir == "" {
		clean := true
		relaxTree(repo, time.Time{}, &clean)
		return
	}
	stamp := permStampPath(stampDir, repo)
	var cutoff time.Time
	if fi, err := os.Stat(stamp); err == nil && time.Since(fi.ModTime()) < fullSweepAfter {
		cutoff = fi.ModTime()
	}

	// Stamped with the time the pass STARTED, not the time it finished: a file
	// written while the pass was already past its directory leaves that
	// directory's mtime at or after this instant, so the next pass still sees it.
	started := time.Now()
	clean := true
	relaxTree(repo, cutoff, &clean)

	if clean {
		writePermStamp(stamp, started.Add(-stampBackdate))
	}
}

// stampBackdate is how far the stamp is set BEHIND the moment the pass began.
//
// A directory's mtime is not as precise as time.Now(). tmpfs and several other
// filesystems stamp a directory at the timer tick, not at the nanosecond, and
// measured on the test box two writes 1.5 ms apart left a directory's mtime
// identical to the nanosecond. Without a margin, a file written a fraction after
// the pass started could carry a directory mtime on a tick just BEFORE it, and
// the next pass would read that directory as unchanged and skip the file.
// Backdating costs a rescan of whatever changed in the last few seconds before a
// pass, which is nothing, and closes the window.
const stampBackdate = 5 * time.Second

// relaxTree relaxes one directory and recurses. `cutoff` is the start of the
// last clean pass, or the zero time to stat everything.
func relaxTree(dir string, cutoff time.Time, clean *bool) {
	di, err := os.Stat(dir)
	if err != nil || !di.IsDir() {
		*clean = false
		return
	}
	relaxPerm(dir, di, true)

	entries, err := os.ReadDir(dir)
	if err != nil {
		*clean = false
		return
	}
	// An unchanged directory cannot hold a file the last clean pass did not
	// already relax: creating one would have moved this mtime.
	statFiles := cutoff.IsZero() || !di.ModTime().Before(cutoff)

	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		if e.IsDir() {
			relaxTree(p, cutoff, clean)
			continue
		}
		if !statFiles {
			continue
		}
		info, ierr := e.Info()
		if ierr != nil {
			*clean = false
			continue
		}
		relaxPerm(p, info, false)
	}
}

// fullSweepAfter is how long a stamp is trusted. Beyond it the next pass walks
// everything again, so the one case a directory's mtime cannot reveal is still
// repaired within a day instead of never.
const fullSweepAfter = 24 * time.Hour

// relaxPerm adds group+other read (and traverse, on a directory) if they are
// missing, and nothing otherwise.
func relaxPerm(p string, info fs.FileInfo, isDir bool) {
	perm := info.Mode().Perm()
	want := perm | 0o044 // group+other read
	if isDir {
		want |= 0o011 // group+other traverse
	}
	if want == perm {
		return
	}
	// Perm() drops setuid/setgid/sticky; re-add them so a group-inheritance
	// (setgid) dir on a shared NAS keeps its special bit through the chmod.
	special := info.Mode() & (os.ModeSetuid | os.ModeSetgid | os.ModeSticky)
	_ = os.Chmod(p, want|special) //nolint:gosec // G302: encrypted repo; must be readable by the operator's off-box sync tool
}

// permStampPath is where the last clean pass over `repo` is recorded. Keyed by a
// hash of the path so two repositories never share a stamp, and kept in
// BombVault's own data directory rather than inside the repository: a restic
// repository is restic's to own, and an unexpected file at its root is something
// `restic check` would have to explain away.
func permStampPath(stampDir, repo string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(repo)))
	return filepath.Join(stampDir, "perms", hex.EncodeToString(sum[:16])+".stamp")
}

// writePermStamp records `at` as the moment of the last clean pass. Best-effort
// throughout: a stamp that cannot be written costs a full walk next time, which
// is exactly the old behaviour and never a wrong result.
func writePermStamp(path string, at time.Time) {
	if err := paths.EnsureDir(filepath.Dir(path)); err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // G304: path is derived from a hash under our own data dir
	if err != nil {
		return
	}
	_ = f.Close()
	_ = os.Chtimes(path, at, at)
}

// makeLocalRepoReadable is makeRepoReadable for a repository that may sit behind
// a remote backend: an off-site destination, or whatever repository a prune, a
// tag or a pull has just written to. A remote backend has no tree here to chmod
// and is skipped.
//
// restic derives its modes from the repository's data directory and otherwise
// writes 0700 directories and 0400 files, so a destination BombVault creates
// stays root-only, which on a mounted share locks out every other client.
// Verified against restic 0.17.3: `init` into a 0755 directory still creates
// data/ and keys/ at 0700, so the whole tree has to be walked. Once it has been,
// restic writes group-readable files but still not other-readable ones, so this
// has to run after every write to the repository, not only the first.
func makeLocalRepoReadable(repo, stampDir string) {
	if restic.IsRemoteRepo(repo) {
		return
	}
	makeRepoReadable(repo, stampDir)
}

// readStoredDef reads an encrypted definition, preferring the new in-repo location
// (repo/def) and falling back to the pre-v5.4.1 sibling location so a restore from
// a backup made before the move still finds its definitions.
func readStoredDef(newDir, legacyDir, fn string) ([]byte, error) {
	enc, err := os.ReadFile(filepath.Join(newDir, fn)) //nolint:gosec // G304: fn validated by defFileName; dirs are operator-configured
	if err == nil {
		return enc, nil
	}
	return os.ReadFile(filepath.Join(legacyDir, fn)) //nolint:gosec // G304: fn validated by defFileName; dirs are operator-configured
}

// migrateLegacyDefs best-effort moves any pre-v5.4.1 def files from the legacy
// sibling dir into the new in-repo dir, then removes the legacy dir once empty, so
// the backup root cleans itself up after the first backup following the upgrade.
// Never fails a backup; both dirs sit on the same backup storage so os.Rename works.
func migrateLegacyDefs(newDir, legacyDir string) {
	entries, err := os.ReadDir(legacyDir)
	if err != nil {
		return // no legacy dir (fresh install or already migrated)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".def") {
			continue
		}
		src := filepath.Join(legacyDir, e.Name())
		dst := filepath.Join(newDir, e.Name())
		if _, statErr := os.Stat(dst); statErr == nil {
			_ = os.Remove(src) // already present in the new location → drop the stale copy
			continue
		}
		if renErr := os.Rename(src, dst); renErr != nil {
			// cross-device or race: copy + remove as a fallback, never lose the def.
			if b, rErr := os.ReadFile(src); rErr == nil { //nolint:gosec // G304: legacy .def under an operator-configured dir
				if wErr := writeDef(newDir, e.Name(), b); wErr == nil {
					_ = os.Remove(src)
				}
			}
			continue
		}
		_ = os.Chmod(dst, 0o644) //nolint:gosec // G302: encrypted def; must be sync-readable (rename kept the old 0600)
	}
	_ = os.Remove(legacyDir) // succeeds only when the dir is now empty
}

// migrateLegacyDefsIfDomain runs the pre-v5.4.1 migration ONLY when the write
// that triggered it went to the domain's own defs folder.
//
// The legacy folder holds the WHOLE domain's definitions. Migrating it into an
// item's named repository (#204) because that one item happened to back up first
// moves every other item's definition somewhere Discover does not look, and then
// deletes the source folder. One backup of one item was enough to do it.
//
// A named function rather than an `if` at each call site, so the rule has one
// home and a test can reach it.
func migrateLegacyDefsIfDomain(dir, domainDir, legacyDir string) {
	if dir != domainDir {
		return
	}
	migrateLegacyDefs(dir, legacyDir)
}

// writeDefToStorage encrypts the definition with the APP_KEY-derived key and
// writes it to <defsDir>/<name>.def (0644 — readable by the off-server sync tool
// that copies the backup share; the contents are always encrypted). The env vars
// inside the definition are sensitive, so the file is always encrypted regardless
// of the restic encryption setting. aliases go in as the definition's link
// records.
func (s *Service) writeDefToStorage(settings store.Settings, name, itemRepo string, defJSON []byte, aliases []store.Alias) error {
	fn, err := defFileName(name)
	if err != nil {
		return err
	}
	defJSON, err = withAliasRecords(defJSON, aliases)
	if err != nil {
		return err
	}
	// Beside the snapshots, whichever repository those went to. A remote one has
	// no local folder, so the domain's mirror stays the fallback.
	domainDir, err := s.defsDir(settings)
	if err != nil {
		return err
	}
	dir := domainDir
	switch {
	case itemRepo != "" && !restic.IsRemoteRepo(itemRepo):
		dir = defsDirFor(itemRepo)
	case restic.IsRemoteRepo(itemRepo):
		// Said out loud, once per backup. A filesystem sidecar has nowhere to live
		// beside a bucket, so this item's recreate definition exists only on THIS
		// box. Somebody treating a cloud repository as their whole disaster-recovery
		// story loses it with the box, and nothing used to mention that. The
		// /config backup carries every definition and remains the real answer.
		log.Printf("api: %q is on a remote repository, so its recreate definition is mirrored only on this box; the /config backup is what carries it off site", name) //nolint:gosec // G706: name is %q-quoted
	}
	// A section whose own folder is remote has no folder to mirror into at all.
	if domainRepo, err := s.containersRepoPath(settings); err == nil && dir == domainDir && restic.IsRemoteRepo(domainRepo) {
		return nil
	}
	if err := ensureDefsDir(dir); err != nil {
		return fmt.Errorf("ensure defs dir: %w", err)
	}
	enc, err := s.sealDefinition(defJSON)
	if err != nil {
		return fmt.Errorf("encrypt definition: %w", err)
	}
	if err := writeDef(dir, fn, enc); err != nil {
		return fmt.Errorf("write definition: %w", err)
	}
	// Move any pre-v5.4.1 defs from the old sibling dir into the repo and remove
	// the old dir once empty (best-effort; a good backup never fails over this).
	//
	// ONLY when this write went to the domain's own defs dir. The legacy folder
	// holds the WHOLE domain's definitions, so migrating it into a named
	// repository because one item happens to live there moves every other item's
	// definition somewhere Discover does not look, and then deletes the source
	// folder. One backup of one item was enough to do it.
	if legacy, lErr := s.legacyDefsDir(settings); lErr == nil {
		migrateLegacyDefsIfDomain(dir, domainDir, legacy)
	}
	return nil
}

// defFileName returns the filesystem-safe definition filename for a container,
// rejecting any name with a path separator or "" so it can never escape the
// defs dir (defense-in-depth; docker names never contain a separator anyway).
func defFileName(name string) (string, error) {
	if name == "" || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return "", fmt.Errorf("unsafe container name %q", name)
	}
	return name + ".def", nil
}

// Discover rebuilds BombVault's target list from the backup storage — used after
// a fresh install / loss of /config. It lists the containers repo's snapshots
// (tagged container:<name>), reads + decrypts each container's mirrored
// definition, and upserts a target so the container can be restored. The result
// counts the containers discovered. Containers whose definition is missing or
// undecryptable are skipped (logged).
//
// dryRun makes it READ-ONLY: it opens the repo and decrypts the definitions
// (proving the repo is reachable and the APP_KEY is correct) and returns the
// same count, but writes NO targets. The Recovery tab's readability probe uses
// this so merely checking "is my backup readable?" never resurrects orphan
// entries; only the explicit "Discover backups" action rebuilds targets (#44).
func (s *Service) Discover(ctx context.Context, dryRun bool) (DiscoverResult, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return DiscoverResult{}, fmt.Errorf("read settings: %w", err)
	}
	// The distinct container names from the container:<name> and dbdump:<name>
	// tags, across every repository this domain writes to, each with the named
	// repository (#204) it was found in. A stack member whose data sits under
	// the compose working directory has no volume backup at all, so its dumps
	// are the only evidence that it exists. A not-yet-created repo yields
	// nothing. A read failure comes back as readErr together with whatever the
	// named repositories yielded, so an install whose domain repository is
	// unreadable is still rebuilt as far as it can be; the Recovery wizard
	// classifies on that error.
	names, formerNames, skipped, directRows, readErr := s.discoverNamesAcrossRepos(ctx, settings, "containers", "container:", dbDumpIdentityPrefix)
	findings, fErr := s.directFindings("containers", directRows)
	if fErr != nil {
		log.Printf("api: discover containers: could not match direct repositories to targets: %v", fErr)
	}

	dir, err := s.defsDir(settings)
	if err != nil {
		return DiscoverResult{Direct: findings}, err
	}
	legacyDir, err := s.legacyDefsDir(settings)
	if err != nil {
		return DiscoverResult{Direct: findings}, err
	}
	res := DiscoverResult{Skipped: skipped, LeftOpen: []string{}, Direct: findings}
	unlock, locked := s.discoverLock("containers", dryRun)
	defer unlock()
	// storedDef reads name's mirrored definition. The item's own mirror comes
	// first: a container on a named repository has its definition beside its
	// snapshots, and the domain's mirror never had it.
	storedDef := func(name, repoID string) ([]byte, containerDefinition, error) {
		fn, err := defFileName(name)
		if err != nil {
			return nil, containerDefinition{}, err
		}
		lookIn := dir
		if own := s.itemDefsDir(repoID, false); own != "" {
			lookIn = own
		}
		enc, err := readStoredDef(lookIn, legacyDir, fn)
		if err != nil && lookIn != dir {
			enc, err = readStoredDef(dir, legacyDir, fn) // older backups mirrored to the domain
		}
		if err != nil {
			return nil, containerDefinition{}, fmt.Errorf("no stored definition: %w", err)
		}
		plain, err := s.openDefinition(enc)
		if err != nil {
			return nil, containerDefinition{}, fmt.Errorf("the definition does not decrypt (wrong APP_KEY?): %w", err)
		}
		var def containerDefinition
		if err := json.Unmarshal(plain, &def); err != nil {
			return nil, containerDefinition{}, fmt.Errorf("the definition is corrupt: %w", err)
		}
		return plain, def, nil
	}
	// rebuildOne reports whether name's stored definition is present,
	// decryptable and parseable, whatever dryRun says; dryRun only gates the
	// write.
	rebuildOne := func(name, repoID string) bool {
		plain, def, err := storedDef(name, repoID)
		if err != nil {
			log.Printf("api: discover: skipping %q, which cannot be recreated: %v", name, err) //nolint:gosec // G706: %q-quoted
			return false
		}
		if !dryRun {
			// A row this call is about to create takes its home from the pass only
			// while the domain lock was taken; otherwise it starts open, the same
			// as an existing row the lock refused, so discoverHome below reports it
			// in LeftOpen instead of the insert setting it straight through.
			write := store.HomeWrite{Choice: store.RepoOpen}
			if locked {
				write = s.discoverWrite("containers", name, repoID, readErr)
			}
			if _, uErr := s.store.UpsertTarget(store.Target{
				ContainerName: name,
				AppdataPaths:  def.AppdataPaths,
				Definition:    string(plain),
				Repo:          write.Repo,
				RepoChosen:    write.Choice,
			}); uErr != nil {
				log.Printf("api: discover: could not upsert target %q: %v", name, uErr) //nolint:gosec // G706: %q-quoted
				return false
			}
			left, hErr := s.discoverHome(ctx, store.ItemRef{Domain: "containers", Key: name}, repoID, readErr, locked)
			if hErr != nil {
				log.Printf("api: discover: could not restore the repository of %q: %v", name, hErr) //nolint:gosec // G706: %q-quoted
			}
			if left {
				res.LeftOpen = append(res.LeftOpen, name)
			}
		}
		return true
	}
	// A name that a stored definition records as a former name is left to
	// foldFormerNames, which runs once every other name has been rebuilt.
	claims := recordedFormerNames(names, func(name, repoID string) []definitionAlias {
		_, def, _ := storedDef(name, repoID) // rebuildOne logs why one does not read
		return def.Aliases
	})
	for name, repoID := range names {
		if len(claims[name]) > 0 {
			continue
		}
		if rebuildOne(name, repoID) {
			res.Found++
		}
	}
	// A container with no data of its own, or with all of it in its stack's
	// folder, has no snapshot to name it. Only its mirrored definition does.
	res.Found += s.rebuildMirroredOnly([]string{dir, legacyDir}, names, storedDef, dryRun)
	// The fold runs once the loop above has rebuilt what it could, and never on
	// a dry run, which writes nothing.
	if !dryRun {
		logUnrecordedFormerNames("containers", formerNames, claims)
		res.Found += s.foldFormerNames(ctx, settings, "container", names, claims, rebuildOne,
			func(old, targetID string, record definitionAlias) error {
				_, err := s.store.AddAliasAt("container", old, targetID, record.LinkedAt)
				return err
			})
	}
	if !dryRun && res.Found > 0 {
		if err := s.pauseAfterDiscover(ctx, "containers", &res); err != nil {
			readErr = errors.Join(readErr, err)
		}
	}
	// The result first, the read failure last: a caller that branches on err
	// still sees it, and one that shows a partial rebuild has something to show.
	return res, readErr
}

// rebuildMirroredOnly makes a row for each definition in dirs that no snapshot
// names and no row holds yet, and returns how many it found. Its location stays
// open: nothing says where it was kept, and no backups of it lie anywhere. A
// name a mirrored definition records as a former name is that container's past.
func (s *Service) rebuildMirroredOnly(dirs []string, names map[string]string,
	stored func(name, repoID string) ([]byte, containerDefinition, error), dryRun bool) int {
	mirrored := map[string]bool{}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if name, ok := strings.CutSuffix(e.Name(), ".def"); ok && !e.IsDir() && validResourceName(name) {
				mirrored[name] = true
			}
		}
	}
	former := map[string]bool{}
	for name := range mirrored {
		if _, def, err := stored(name, ""); err == nil {
			for _, a := range def.Aliases {
				former[a.Name] = true
			}
		}
	}
	found := 0
	for _, name := range slices.Sorted(maps.Keys(mirrored)) {
		if _, tagged := names[name]; tagged || former[name] {
			continue
		}
		if _, err := s.store.GetTargetByContainer(name); err == nil {
			continue
		}
		plain, def, err := stored(name, "")
		if err != nil {
			log.Printf("api: discover: skipping the mirrored definition of %q, which cannot be recreated: %v", name, err) //nolint:gosec // G706: %q-quoted
			continue
		}
		if dryRun {
			found++
			continue
		}
		if _, err := s.store.UpsertTarget(store.Target{
			ContainerName: name, AppdataPaths: def.AppdataPaths, Definition: string(plain), RepoChosen: store.RepoOpen,
		}); err != nil {
			log.Printf("api: discover: could not upsert target %q: %v", name, err) //nolint:gosec // G706: %q-quoted
			continue
		}
		found++
	}
	return found
}

// foldFormerNames links each name a rebuilt name's stored definition records
// as a former name to the first claimant with a row, with that claimant's
// record, and returns how many of those names it rebuilt as rows of their own:
// a name no claimant could be rebuilt for, and a name another machine has been
// backed up under since the link, which keeps its own row beside the link.
// A copy rule on a name it links moves to the claimant, as a takeover moves
// it, unless a container or VM installed under that name follows it, or the
// installed ones cannot be listed. Names and claimants are taken in sorted
// order, so a repository always rebuilds the same way.
func (s *Service) foldFormerNames(ctx context.Context, settings store.Settings, domain string, names map[string]string, claims map[string][]formerNameClaim,
	rebuild func(name, repoID string) bool, link func(old, targetID string, record definitionAlias) error) int {
	settingsDomain, _, _ := aliasDomain(domain)
	if len(claims) == 0 {
		return 0
	}
	var installed map[string]bool
	var listErr error
	if domain == "vm" {
		installed, listErr = s.definedVMs(ctx)
	} else {
		installed, listErr = s.installedContainers(ctx)
	}
	if listErr != nil {
		log.Printf("api: discover %s: the installed %s could not be listed, so a copy rule on a former name stays there: %v", settingsDomain, settingsDomain, listErr)
	}
	rebuilt := 0
	for _, old := range slices.Sorted(maps.Keys(claims)) {
		byOwner := claims[old]
		slices.SortFunc(byOwner, func(a, b formerNameClaim) int { return strings.Compare(a.owner, b.owner) })
		var owner, targetID string
		var record definitionAlias
		for _, c := range byOwner {
			if id, err := s.entryIDByName(domain, c.owner); err == nil {
				owner, targetID, record = c.owner, id, c.record
				break
			}
		}
		if owner == "" {
			curs := make([]string, 0, len(byOwner))
			for _, c := range byOwner {
				curs = append(curs, c.owner)
			}
			log.Printf("api: discover %s: none of %q, which record %q as a former name, could be rebuilt, so it is rebuilt on its own", settingsDomain, curs, old) //nolint:gosec // G706: names %q-quoted, the domain a fixed literal
			if rebuild(old, names[old]) {
				rebuilt++
			}
			continue
		}
		linked := false
		if a, err := s.store.AliasByOldName(domain, old); err == nil {
			if a.TargetID != targetID {
				log.Printf("api: discover %s: %q is already linked to another entry; leaving it alone", settingsDomain, old) //nolint:gosec // G706: name %q-quoted, the domain a fixed literal
				continue
			}
		} else {
			if _, err := s.entryIDByName(domain, old); err == nil {
				log.Printf("api: discover %s: %q already has its own row, so it is not linked to %q", settingsDomain, old, owner) //nolint:gosec // G706: names %q-quoted, the domain a fixed literal
				continue
			}
			if !validFormerName(domain, old) {
				log.Printf("api: discover %s: %q is not linked to %q: it cannot be written as a backup tag", settingsDomain, old, owner) //nolint:gosec // G706: names %q-quoted, the domain a fixed literal
				continue
			}
			if err := link(old, targetID, record); err != nil {
				log.Printf("api: discover %s: could not link %q to %q: %v", settingsDomain, old, owner, err) //nolint:gosec // G706: names %q-quoted, the domain a fixed literal
				continue
			}
			linked = true
		}
		if s.formerNameReusedSince(ctx, settings, domain, old, names[old], record.LinkedAt) && rebuild(old, names[old]) {
			rebuilt++
		}
		// After the rebuild, so a reused name that got its row back keeps its rule.
		if linked && listErr == nil {
			s.placementMu.Lock()
			err := s.store.CarryFormerNameRule(domain, old, installed)
			s.placementMu.Unlock()
			if err != nil {
				log.Printf("api: discover %s: the copy rule of %q could not move to %q, so it stays on the former name: %v", settingsDomain, old, owner, err) //nolint:gosec // G706: names %q-quoted, the domain a fixed literal
			}
		}
	}
	return rebuilt
}

// formerNameReusedSince reports whether old's backups, in the repository
// Discover found them in, hold one that a link at linkedAt does not claim:
// another machine has been backed up under the name since. A listing that
// fails counts too, so such a machine's backups never lose their entry.
func (s *Service) formerNameReusedSince(ctx context.Context, settings store.Settings, domain, old, repoID string, linkedAt int64) bool {
	settingsDomain, prefix, _ := aliasDomain(domain)
	claim := newAliasClaim(prefix, store.Alias{OldName: old, LinkedAt: linkedAt})
	repo, err := s.itemRepoPath(repoID, func() (string, error) { return s.repoFor(settings, settingsDomain, "local") })
	var snaps []restic.Snapshot
	if err == nil {
		snaps, err = s.snapshotsForTag(ctx, repo, s.primaryModeFor(settings, settingsDomain, repo), claim.tag)
	}
	if err != nil {
		log.Printf("api: discover %s: the backups of %q could not be listed, so it is rebuilt as its own entry beside the link: %v", settingsDomain, old, scrubError(err)) //nolint:gosec // G706: name %q-quoted, the domain a fixed literal and the error scrubbed
		return true
	}
	return !claim.claimsEvery(snaps)
}

// validFormerName reports whether name may become an alias in domain. Every
// later backup writes it into a formerly: tag, and restic splits a tag at a
// comma.
func validFormerName(domain, name string) bool {
	if domain == "vm" {
		return validVMName(name) && !strings.Contains(name, ",")
	}
	return validResourceName(name)
}

// vmDefsDir returns the directory INSIDE the vms repo (repo/vm-def) where the
// encrypted VM definitions are mirrored for disaster recovery — a sibling-free
// layout so the backup root stays clean and a repo-folder copy is self-contained.
// The dir is "vm-def" (not "def") so that even if the operator points the
// containers and vms repos at the SAME folder, a same-named container and VM never
// collide (mirrors the old bombvault-defs / bombvault-vm-defs distinction).
func (s *Service) vmDefsDir(settings store.Settings) (string, error) {
	repo, err := s.vmsRepoPath(settings)
	if err != nil {
		return "", err
	}
	return vmDefsDirFor(repo), nil
}

// legacyVMDefsDir is the pre-v5.4.1 VM defs location (a sibling of the vms repo).
func (s *Service) legacyVMDefsDir(settings store.Settings) (string, error) {
	repo, err := s.vmsRepoPath(settings)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(repo), "bombvault-vm-defs"), nil
}

// writeVMDefToStorage mirrors a VM's definition (encrypted) to the backup storage
// so a freshly installed BombVault can rebuild it via DiscoverVMs after losing
// its database. The definition holds the domain XML + NVRAM, so it is always
// encrypted regardless of the restic encryption setting. aliases go in as the
// definition's link records.
func (s *Service) writeVMDefToStorage(settings store.Settings, name, itemRepo string, defJSON []byte, aliases []store.Alias) error {
	fn, err := defFileName(name)
	if err != nil {
		return err
	}
	defJSON, err = withAliasRecords(defJSON, aliases)
	if err != nil {
		return err
	}
	// Beside the snapshots - see writeDefToStorage.
	domainDir, err := s.vmDefsDir(settings)
	if err != nil {
		return err
	}
	dir := domainDir
	switch {
	case itemRepo != "" && !restic.IsRemoteRepo(itemRepo):
		dir = vmDefsDirFor(itemRepo)
	case restic.IsRemoteRepo(itemRepo):
		// See writeDefToStorage: a bucket has no folder to put the sidecar in, and
		// for a VM the definition is the domain XML and the NVRAM.
		log.Printf("api: vm %q is on a remote repository, so its recreate definition is mirrored only on this box; the /config backup is what carries it off site", name) //nolint:gosec // G706: name is %q-quoted
	}
	if domainRepo, err := s.vmsRepoPath(settings); err == nil && dir == domainDir && restic.IsRemoteRepo(domainRepo) {
		return nil
	}
	if err := ensureDefsDir(dir); err != nil {
		return fmt.Errorf("ensure vm defs dir: %w", err)
	}
	enc, err := s.sealDefinition(defJSON)
	if err != nil {
		return fmt.Errorf("encrypt vm definition: %w", err)
	}
	if err := writeDef(dir, fn, enc); err != nil {
		return fmt.Errorf("write vm definition: %w", err)
	}
	// Only from the domain's own dir - see writeDefToStorage for what the
	// unconditional version did to a whole domain's definitions.
	if legacy, lErr := s.legacyVMDefsDir(settings); lErr == nil {
		migrateLegacyDefsIfDomain(dir, domainDir, legacy)
	}
	return nil
}

// DiscoverVMs rebuilds the VM target list from backup storage — the VM
// counterpart of Discover, used after a fresh install / database loss so a VM
// that was deleted from the host (or whose target is gone) becomes restorable
// again. It lists the vms repo's snapshots (tagged vm:<name>), reads + decrypts
// each VM's mirrored definition, and upserts a target. VMs whose definition is
// missing (backed up before mirroring existed) or undecryptable are skipped.
// The result counts the VMs discovered. dryRun makes it read-only: it opens the
// repo and decrypts the definitions to prove readability and the APP_KEY, and
// returns the same count, but writes no targets. The Recovery readability probe
// uses this so it never resurrects orphan VM entries (#44).
// A name that another VM's stored definition records as a former name is
// linked to that VM, and rebuilt beside the link only when a later VM has been
// backed up under it; see foldFormerNames.
func (s *Service) DiscoverVMs(ctx context.Context, dryRun bool) (DiscoverResult, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return DiscoverResult{}, fmt.Errorf("read settings: %w", err)
	}
	// Every repository this domain writes to (#204), with the one each name was
	// found in; a not-yet-created repo yields nothing. A read failure comes back
	// as readErr together with whatever the named repositories yielded, so an
	// install whose domain repository is unreadable is still rebuilt as far as
	// it can be; the Recovery wizard classifies on that error.
	names, formerNames, skipped, directRows, readErr := s.discoverNamesAcrossRepos(ctx, settings, "vms", "vm:")
	findings, fErr := s.directFindings("vms", directRows)
	if fErr != nil {
		log.Printf("api: discover vms: could not match direct repositories to targets: %v", fErr)
	}

	dir, err := s.vmDefsDir(settings)
	if err != nil {
		return DiscoverResult{Direct: findings}, err
	}
	legacyDir, err := s.legacyVMDefsDir(settings)
	if err != nil {
		return DiscoverResult{Direct: findings}, err
	}
	res := DiscoverResult{Skipped: skipped, LeftOpen: []string{}, Direct: findings}
	unlock, locked := s.discoverLock("vms", dryRun)
	defer unlock()
	// storedDef reads name's definition file, from beside its own snapshots
	// first as in Discover.
	storedDef := func(name, repoID string) ([]byte, vmDefinition, error) {
		fn, err := defFileName(name)
		if err != nil {
			return nil, vmDefinition{}, err
		}
		lookIn := dir
		if own := s.itemDefsDir(repoID, true); own != "" {
			lookIn = own
		}
		enc, err := readStoredDef(lookIn, legacyDir, fn)
		if err != nil && lookIn != dir {
			enc, err = readStoredDef(dir, legacyDir, fn)
		}
		if err != nil {
			return nil, vmDefinition{}, fmt.Errorf("no stored definition: %w", err)
		}
		plain, err := s.openDefinition(enc)
		if err != nil {
			return nil, vmDefinition{}, fmt.Errorf("the definition does not decrypt (wrong APP_KEY?): %w", err)
		}
		var def vmDefinition
		if err := json.Unmarshal(plain, &def); err != nil {
			return nil, vmDefinition{}, fmt.Errorf("the definition is corrupt: %w", err)
		}
		return plain, def, nil
	}
	rebuildOne := func(name, repoID string) bool {
		plain, def, err := storedDef(name, repoID)
		if err != nil {
			log.Printf("api: discover vms: skipping %q, which cannot be recreated: %v", name, err) //nolint:gosec // G706: %q-quoted
			return false
		}
		method := def.Method
		if method == "" {
			method = "graceful"
		}
		if !dryRun {
			// See Discover: a row this call is about to create starts open unless
			// the domain lock was taken, so discoverHome reports it in LeftOpen
			// instead of the insert setting its home straight through.
			write := store.HomeWrite{Choice: store.RepoOpen}
			if locked {
				write = s.discoverWrite("vms", name, repoID, readErr)
			}
			if _, uErr := s.store.UpsertVMTarget(store.VMTarget{
				Name:       name,
				Method:     method,
				Definition: string(plain),
				Repo:       write.Repo,
				RepoChosen: write.Choice,
			}); uErr != nil {
				log.Printf("api: discover vms: could not upsert target %q: %v", name, uErr) //nolint:gosec // G706: %q-quoted
				return false
			}
			left, hErr := s.discoverHome(ctx, store.ItemRef{Domain: "vms", Key: name}, repoID, readErr, locked)
			if hErr != nil {
				log.Printf("api: discover vms: could not restore the repository of %q: %v", name, hErr) //nolint:gosec // G706: %q-quoted
			}
			if left {
				res.LeftOpen = append(res.LeftOpen, name)
			}
		}
		return true
	}
	// As in Discover, a recorded former name waits for the fold.
	claims := recordedFormerNames(names, func(name, repoID string) []definitionAlias {
		_, def, _ := storedDef(name, repoID) // rebuildOne logs why one does not read
		return def.Aliases
	})
	for name, repoID := range names {
		if len(claims[name]) > 0 {
			continue
		}
		if rebuildOne(name, repoID) {
			res.Found++
		}
	}
	// As in Discover, the fold runs after the loop and never on a dry run.
	if !dryRun {
		logUnrecordedFormerNames("vms", formerNames, claims)
		res.Found += s.foldFormerNames(ctx, settings, "vm", names, claims, rebuildOne,
			func(old, targetID string, record definitionAlias) error {
				if record.PrevDefinition == "" {
					log.Printf("api: discover vms: the link record of %q carries no definition, so it is linked without one and cannot be unlinked", old) //nolint:gosec // G706: %q-quoted
				}
				_, err := s.store.AddVMAliasAt(old, targetID, record.LinkedAt, record.PrevDefinition)
				return err
			})
	}
	if !dryRun && res.Found > 0 {
		if err := s.pauseAfterDiscover(ctx, "vms", &res); err != nil {
			readErr = errors.Join(readErr, err)
		}
	}
	// The result first, the read failure last: a caller that branches on err
	// still sees it, and one that shows a partial rebuild has something to show.
	return res, readErr
}

// definitionOnly is the snapshot a restore asks for when it recreates a
// container from its stored definition and restores no data.
const definitionOnly = "definition"

// containerRestorePlan carries everything prepareRestore validated and resolved
// so the long-running execution can run detached from the request that asked
// for it (StartRestore) while the sync Restore path keeps identical behaviour.
type containerRestorePlan struct {
	repo         string
	mode         restic.Mode
	targetID     string
	snapshotID   string
	recreateOnly bool
	appdataPaths []string            // restored per-path back to origin, in SNAPSHOT-path form (nil = recreate-only)
	restoreDirs  []backup.RestoreDir // cross-pool remap: Subtree->Target; empty = in-place via appdataPaths
	// skippedPaths carries stored paths that had no mapping in the chosen
	// snapshot (RESTORE-01): they are skipped individually — scrubbed log +
	// orchestrator run-record note — never a global abort.
	skippedPaths []string
	// leftOut are the host paths of folders the snapshot holds that the restore
	// does not write, see foldersBeyondSelection.
	leftOut []string
	// notes go onto the run of a restore that worked.
	notes          []string
	inspect        model.Inspect
	templateXML    string
	withoutRuntime bool
	// beside is set for a restore next to the original: restoreDirs then lead
	// into the copy's folders and inspect is the copy's definition.
	beside *containerBeside
	// volumes are the volumes outside Host Data restored through a view.
	volumes []backup.VolumeRestore
}

// Restore runs a full container restore. The recreate profile is taken from the
// persisted definition (stored at backup time) so restore works even after the
// container has been deleted. For old targets without a stored definition the
// live inspect is used as a fallback; if that also fails a clear error is
// returned prompting the user to run one backup first.
func (s *Service) Restore(ctx context.Context, name, snapshotID string, confirm bool, source string, leaveStopped bool) error {
	plan, err := s.prepareRestore(ctx, name, snapshotID, confirm, source)
	if err != nil {
		return err
	}
	return s.executeRestore(ctx, name, plan, leaveStopped)
}

// repoRef identifies an already-resolved restic repository together with the
// mode (encryption + backend credentials) needed to open it. The
// settings-driven paths build one via repoFor/ModeFor; a caller restoring from
// a repo that is NOT in Settings (e.g. another BombVault instance's repo) can
// build its own ref and reuse the same preparation logic.
type repoRef struct {
	repo string
	mode restic.Mode
}

// prepareRestore resolves the settings-configured containers repo (local or
// off-site) and delegates to prepareRestoreIn. The request guards run here
// FIRST — before the settings/repo resolution — so an unconfirmed or malformed
// request keeps failing with its own error (the sentinel, the name error, the
// snapshot-id error) rather than a resolution error; prepareRestoreIn
// re-validates them (defense-in-depth for non-settings callers).
func (s *Service) prepareRestore(ctx context.Context, name, snapshotID string, confirm bool, source string) (containerRestorePlan, error) {
	// Guard confirmation before touching the store/docker so an unconfirmed
	// restore surfaces the sentinel (and never errors on a missing target first).
	if !confirm {
		return containerRestorePlan{}, backup.ErrNotConfirmed
	}
	if !validResourceName(name) {
		return containerRestorePlan{}, errors.New("invalid container name")
	}
	if snapshotID != "latest" && snapshotID != "" && snapshotID != definitionOnly && !backup.ValidSnapshotID(snapshotID) {
		return containerRestorePlan{}, backup.ErrInvalidSnapshotID
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return containerRestorePlan{}, fmt.Errorf("read settings: %w", err)
	}
	repo, err := s.containerRepoForName(settings, name, source)
	if err != nil {
		return containerRestorePlan{}, err
	}
	return s.prepareRestoreIn(ctx, repoRef{repo: repo, mode: s.repoModeFor(settings, "containers", source, repo)}, name, snapshotID, confirm)
}

// prepareRestoreIn performs ALL of a container restore's validation and
// resolution synchronously against an explicit repository — confirmation,
// name/snapshot-id guards, snapshot ownership, path containment and the
// recreate-recipe lookup — so a bad request fails immediately with a clear
// error, BEFORE anything long-running (or destructive) starts. The returned
// plan is everything executeRestore needs.
func (s *Service) prepareRestoreIn(ctx context.Context, ref repoRef, name, snapshotID string, confirm bool) (containerRestorePlan, error) {
	if !confirm {
		return containerRestorePlan{}, backup.ErrNotConfirmed
	}
	// Re-validate the name at the service layer (defense-in-depth): the HTTP route
	// guards it via nameParam, but RestoreStack enumerates names from the store, so
	// the name-as-template-filename sink must be guarded here too, in case a
	// stored/imported name ever bypassed the boundary.
	if !validResourceName(name) {
		return containerRestorePlan{}, errors.New("invalid container name")
	}
	// An explicit snapshot id must be well-formed hex. The orchestrator re-checks
	// this, but guarding here makes a bad id fail synchronously (fail-fast for the
	// async StartRestore path). "latest"/"" and definitionOnly resolve below.
	explicitID := snapshotID != "latest" && snapshotID != "" && snapshotID != definitionOnly
	if explicitID && !backup.ValidSnapshotID(snapshotID) {
		return containerRestorePlan{}, backup.ErrInvalidSnapshotID
	}

	tg, err := s.store.GetTargetByContainer(name)
	if err != nil {
		log.Printf("api: restore: unknown target %q: %v", name, err) //nolint:gosec // G706: name is %q-quoted; no raw user bytes reach the log formatter
		return containerRestorePlan{}, errors.New("container has not been backed up yet")
	}
	// Same-instance restore: no destBase (in-place) and no overwrite prompt,
	// since the cross-pool remap is foreign-only. ref is this instance's own
	// repo, so the local alias history applies.
	return s.prepareRestoreForTarget(ctx, ref, name, snapshotID, tg, s.containerIdentity(name), "", false)
}

// prepareRestoreForTarget builds a container restore plan for an already
// resolved target tg against an explicit repo ref, without reading or writing
// the store. prepareRestoreIn passes the stored target; the foreign restore
// passes a target built from the decrypted foreign definition, so snapshot
// ownership and appdata containment are validated before that foreign recipe
// is persisted locally (prepareForeignRestore adopts it only once this returns
// a plan, never on a validation failure, which would clobber a same-named
// local target). The caller runs the confirm / name / explicit-snapshot-id-shape
// guards first.
//
// id is the identity the ownership check accepts. The caller decides it
// because it depends on where ref points: prepareRestoreIn passes the local
// containerIdentity, prepareForeignRestore only the literal container:<name>
// tag, since this instance's rename history says nothing about a foreign
// repository.
func (s *Service) prepareRestoreForTarget(ctx context.Context, ref repoRef, name, snapshotID string, tg store.Target, id entryIdentity, destBase string, overwrite bool) (containerRestorePlan, error) {
	explicitID := snapshotID != "latest" && snapshotID != "" && snapshotID != definitionOnly

	// "latest" (or empty) resolves to the container's newest snapshot, as the
	// bulk "restore selected" action needs; restic returns snapshots oldest
	// first. A definition-only backup (stateless container with no restic
	// snapshot) is recreated from the stored definition instead. A container
	// with backup paths and no snapshot here has its data in another place, and
	// recreating it would bring it up empty while the run says restored. An
	// explicit id must be one id owns, the same access check the file and
	// to-path restores make, listed against the caller's repo ref rather than
	// the settings repo.
	recreateOnly := snapshotID == definitionOnly
	var snaps []restic.Snapshot
	switch {
	case recreateOnly:
		if tg.Definition == "" {
			return containerRestorePlan{}, errors.New("no stored definition to recreate this container from: run a backup once, then recreate it")
		}
		snapshotID = ""
	default:
		var snapErr error
		snaps, snapErr = s.snapshotsOwnedBy(ctx, ref.repo, ref.mode, id)
		if snapErr != nil {
			return containerRestorePlan{}, snapErr
		}
	}
	switch {
	case recreateOnly:
	case explicitID:
		if !snapshotBelongs(snaps, snapshotID) {
			return containerRestorePlan{}, notInListing{snapshotID, "container"}
		}
	case len(snaps) > 0:
		snapshotID = newestToRestore(snaps).ID
	case tg.Definition != "" && len(tg.AppdataPaths) == 0:
		recreateOnly = true
	case tg.Definition != "":
		return containerRestorePlan{}, errors.New("this place holds no backup of this container's data: restore it from the place that has one")
	default:
		return containerRestorePlan{}, errors.New("no backups found for this container")
	}

	// Re-validate the stored appdata paths stay within the host mount root before
	// restoring (defense-in-depth in case the DB was tampered with). Skipped for a
	// recreate-only restore, which has no paths.
	var appdataForRestore []string
	var restoreDirs []backup.RestoreDir
	var bindRemap map[string]string
	var planSkipped, leftOut []string
	var snapshotImage string
	var volumes []backup.VolumeRestore
	if recreateOnly {
		appdataForRestore = nil
	} else {
		// The container's own volumes outside Host Data go back through a view.
		// They are taken out first, so every check below judges paths under
		// Host Data alone.
		chosen := chosenSnapshot(snaps, snapshotID)
		snapshotImage = taggedImage(chosen.Tags)
		var recorded []string
		volumes, recorded = s.restoreVolumes(ctx, ref.repo, tg, s.restoreRootsOf(*chosen))
		stored := withoutSubtrees(tg.AppdataPaths, volumes)
		if len(stored) == 0 && len(volumes) == 0 {
			return containerRestorePlan{}, errors.New("no backup paths recorded for this container: run a backup once, then restore")
		}
		for _, p := range stored {
			if !paths.Within(s.cfg.HostMountRoot, p) {
				log.Printf("api: restore: appdata path %q escapes mount root", p) //nolint:gosec // G706: %q-quoted
				return containerRestorePlan{}, errors.New("a stored backup path is outside the host mount, so refusing to restore")
			}
		}
		if err := s.refuseLinkOutOfMount(stored); err != nil {
			return containerRestorePlan{}, err
		}
		// RESTORE-01: map the stored selection onto THIS snapshot's recorded Paths
		// (longest-prefix) BEFORE anything destructive. The stored list is the
		// selection as of the LATEST backup; the chosen snapshot may be an older
		// one whose Paths hold a different shape. Replaying the stored list
		// verbatim used to fail the restore mid-loop at the adapter — AFTER this
		// function's caller had already stopped and removed the container. All
		// failure resolution happens here, in the synchronous prepare phase: the
		// orchestrator only ever receives a list it has checked.
		mapped, skipped, narrowed := mapRestorePaths(stored, recorded)
		// A pass-2 result is a stored path that only an ANCESTOR of it was
		// recorded for. That proves it lies under a backed-up root; it does NOT
		// prove it is in the snapshot. The branch may have been carved out by a
		// --exclude when the backup ran, or the folder may not have existed yet.
		// Either way the selector misses, and the miss would land after the
		// container was stopped and removed, which is the one thing this whole
		// mapping exists to prevent. So they are checked against the snapshot's
		// real tree, here, before anything destructive - and a path that is not
		// in it becomes an ordinary per-path skip, never a widening back to the
		// ancestor (that was the data-loss shape).
		if len(narrowed) > 0 {
			present, lsErr := s.pathsPresentInSnapshot(ctx, ref.repo, snapshotID, ref.mode, narrowed)
			if lsErr != nil {
				return containerRestorePlan{}, fmt.Errorf("read snapshot contents: %w", lsErr)
			}
			kept := mapped[:0]
			for _, q := range mapped {
				if present[q] {
					kept = append(kept, q)
					continue
				}
				skipped = append(skipped, q)
			}
			mapped = kept
		}
		if len(stored) > 0 && len(mapped) == 0 && len(volumes) == 0 {
			return containerRestorePlan{}, errors.New("nothing to restore for this item from this snapshot")
		}
		broughtBack, kept := s.foldersBeyondSelection(stored, recorded)
		mapped = append(mapped, broughtBack...)
		leftOut = kept
		if len(skipped) > 0 {
			// Per-path skip (D-14): an orphan stored path is never fatal. The
			// reason is scrubbed (paths → [path] FIRST, house order) and the
			// skips flow to the run record via RestoreDeps.SkippedPaths below.
			log.Printf("api: restore: %d stored path(s) absent from snapshot %s, skipping: %s", len(skipped), snapshotID, scrubSecrets(strings.Join(skipped, ", "))) //nolint:gosec // G706: paths scrubbed to [path] before the formatter sees them
		}
		// Same defense-in-depth as the stored list above, now over the mapped
		// selectors. Pass 1 still takes them from the snapshot's recorded Paths
		// (repo metadata), a different and lower-trust source than the DB row
		// the loop above validated (phase 01 code review, WR-01). Within cleans
		// both sides, so a raw uncleaned metadata string (or a ".."-bearing
		// crafted one) is judged on its cleaned form.
		//
		// It used to be the last line of defence against pass 2 as well, which
		// mapped a stored path to its recorded ANCESTOR and could therefore hand
		// back the mount root itself - refused here, fail-closed, so the restore
		// was refused outright rather than silently widened. Pass 2 now maps a
		// stored path to ITSELF, so it can no longer produce a selector above the
		// stored list and this loop never catches anything on that route. It
		// stays for pass 1 and for the crafted-metadata case, which are what it
		// was always about.
		for _, q := range mapped {
			if !paths.Within(s.cfg.HostMountRoot, q) {
				log.Printf("api: restore: mapped path %q escapes mount root", q) //nolint:gosec // G706: %q-quoted
				return containerRestorePlan{}, errors.New("a mapped restore path is outside the host mount, so refusing to restore")
			}
		}
		if err := s.refuseLinkOutOfMount(mapped); err != nil {
			return containerRestorePlan{}, err
		}
		appdataForRestore = mapped
		planSkipped = skipped
		// Cross-instance / cross-pool remap (destBase set: foreign restore, #123/#125).
		// A foreign recipe carries the SOURCE host's absolute appdata paths; if this
		// host lacks that pool the in-place write would land in an unmounted dir under
		// the host mount (the array/RAM rootfs), silently writing appdata to the wrong
		// place or bricking the host (#122 class for containers). Instead restore every
		// appdata path's CONTENTS into its container-relative place under destBase on
		// THIS host (containerAppdataRemap — a multi-bind container keeps the folder its
		// binds share), GUARD those destination dirs, and point the recreated binds +
		// template there. A standard container whose appdata already lives under
		// destBase remaps to the same path (a no-op). destBase == "" is the
		// same-instance in-place restore, unchanged.
		if destBase != "" {
			if !paths.Within(s.cfg.HostMountRoot, destBase) {
				return containerRestorePlan{}, errors.New("restore destination is outside the host mount")
			}
			restoreDirs, bindRemap = s.containerAppdataRemap(destBase, appdataForRestore)
			destDirs := make([]string, len(restoreDirs))
			for i, d := range restoreDirs {
				destDirs[i] = d.Target
			}
			if err := s.refuseLinkOutOfMount(destDirs); err != nil {
				return containerRestorePlan{}, err
			}
			// Host-brick guard on the DESTINATION dirs (not the source), BEFORE
			// executeRestore's destructive Stop/Remove: prove each target is on a real
			// mounted pool so a cross-pool restore can never fill the RAM rootfs.
			if err := s.guardContainerRestoreDestination(ctx, ref, snapshotID, destDirs); err != nil {
				return containerRestorePlan{}, err
			}
			// Overwrite guard: a target that is NOT this container's own source path and
			// already holds data is likely a DIFFERENT container's appdata — refuse
			// unless the caller explicitly confirmed the overwrite.
			if !overwrite {
				for _, d := range restoreDirs {
					if d.Target != d.Subtree && s.dirNonEmptyFn()(d.Target) {
						return containerRestorePlan{}, destinationRefusal("restore destination %q already contains data. It may belong to a different container; confirm overwrite to proceed", s.toHostPath(d.Target))
					}
				}
			}
		} else if err := s.guardInPlaceRestore(appdataForRestore); err != nil {
			return containerRestorePlan{}, err
		}
	}

	// Resolve recreate recipe: prefer the stored definition (works for deleted
	// containers), fall back to live inspect (for old targets without a stored
	// definition), fail with a clear message if both are unavailable.
	var in model.Inspect
	var xml string
	if tg.Definition != "" {
		var def containerDefinition
		if jsonErr := json.Unmarshal([]byte(tg.Definition), &def); jsonErr != nil {
			return containerRestorePlan{}, fmt.Errorf("restore: unmarshal stored definition: %w", jsonErr)
		}
		in = def.Inspect
		xml = def.TemplateXML
	} else {
		// Fallback: target was backed up before this feature; try live inspect.
		liveIn, liveErr := s.docker.Inspect(ctx, name)
		if liveErr != nil {
			return containerRestorePlan{}, errors.New("no stored definition for this container: run a backup once after upgrading, then restore is possible even after deletion")
		}
		in = liveIn
		xml, _, _ = template.Read(s.cfg.FlashTemplatesDir, name)
	}
	if snapshotImage != "" {
		in.Image = snapshotImage
	}
	in.HostConfig = s.namespacesByName(ctx, name, in.HostConfig)

	// Cross-pool remap: point the recreated container's binds + flashed template at
	// the appdata's new location. ONLY appdata binds are rewritten (exact host-path
	// match); docker.sock, /etc/localtime, /dev/dri and every non-appdata bind are
	// left verbatim (they carry no backed-up data). See #125.
	if len(bindRemap) > 0 {
		volumes := in.HostConfig.VolumeBinds()
		bindRemap = s.remapSourceBinds(volumes, restoreDirs, bindRemap)
		in.HostConfig = in.HostConfig.WithVolumeBinds(rewriteBinds(volumes, bindRemap))
		in.Mounts = rewriteMountSources(in.Mounts, bindRemap)
		xml = template.RewriteHostPaths(xml, bindRemap)
	}

	var notes []string
	if len(leftOut) > 0 {
		notes = append(notes, store.NoteRestoreLeftOut+": "+strings.Join(leftOut, ", "))
	}
	return containerRestorePlan{
		repo:         ref.repo,
		mode:         ref.mode,
		targetID:     tg.ID,
		snapshotID:   snapshotID,
		recreateOnly: recreateOnly,
		appdataPaths: appdataForRestore,
		restoreDirs:  restoreDirs,
		skippedPaths: planSkipped,
		leftOut:      leftOut,
		notes:        notes,
		inspect:      in,
		templateXML:  xml,
		volumes:      volumes,
	}, nil
}

// executeRestore drives the long-running (destructive) part of a container
// restore described by an already-validated plan, publishing "container:<name>"
// progress. The orchestrator records the run (kindRestore) itself.
func (s *Service) executeRestore(ctx context.Context, name string, plan containerRestorePlan, leaveStopped bool) error {
	// Hold the domain repo lock for the whole restic/docker phase, INCLUDING the
	// destination pre-create below. The scheduler calls Backup/BackupVM directly
	// and bypasses the batchActive single-flight guard BY DESIGN — the domain
	// lock is the one layer scheduled jobs do respect — so without it a
	// detached multi-hour restore could overlap a scheduled backup of the same
	// domain in both directions.
	unlock := s.lockDomainFor("containers", "restore")
	defer unlock()
	// Pre-create every remapped destination readable (0o755), same convention as
	// the file-set/to-path restores (see EnsureDirReadable). restic's own
	// restorer creates a fresh subtree TARGET at 0o700 and never revisits that
	// root directory's own metadata (only its restored CONTENTS get the
	// snapshot's ownership/mode) — on the cross-pool remap's brand-new
	// destination dirs that leaves them root:root/0700, unreadable to whatever
	// UID the container actually runs as. Pre-creating here means restic's own
	// MkdirAll finds the dir already present and leaves the mode alone. In-place
	// restores (empty RestoreDirs, or a Target that already existed before this
	// restore) are an inexpensive no-op: EnsureDirReadable only heals mode, never
	// touches ownership; the numeric owner:group is restored separately below,
	// after a successful restore, by healRestoreDirOwnership (see #125).
	for _, rd := range plan.restoreDirs {
		if err := paths.EnsureDirReadable(rd.Target); err != nil {
			return fmt.Errorf("restore: prepare destination %q: %w", s.toHostPath(rd.Target), err)
		}
	}
	rkey := "container:" + name
	rctx, startedAt := s.progBegin(ctx, rkey, "restore")
	docker := s.restoreDocker()
	leftImage := s.imageARestoreLeaves(rctx, plan.inspect)
	refused := new(atomic.Bool)
	rerr := backup.RestoreContainer(rctx, backup.RestoreDeps{
		Confirmed:         true, // prepareRestore rejected unconfirmed requests
		RecreateOnly:      plan.recreateOnly,
		ContainerRef:      name,
		ContainerName:     name,
		RepoPath:          plan.repo,
		SnapshotID:        plan.snapshotID,
		AppdataPaths:      plan.appdataPaths, // restored per-path back to origin, snapshot-path form (nil = recreate-only)
		RestoreDirs:       plan.restoreDirs,  // cross-pool remap (foreign restore); empty = in-place
		SkippedPaths:      plan.skippedPaths, // RESTORE-01: unmapped stored paths → run-record note, never an abort
		Notes:             plan.notes,
		TemplateXML:       plan.templateXML,
		FlashTemplatesDir: s.cfg.FlashTemplatesDir,
		Inspect:           plan.inspect,
		LeaveStopped:      leaveStopped,
		WithoutRuntime:    plan.withoutRuntime,
		TargetID:          plan.targetID,
		Docker:            docker,
		Images:            docker,
		Restic:            &resticAdapter{engine: s.engine, mode: plan.mode, refuseWrite: s.refuseLinkOutOfMount, metadataRefused: refused},
		Templates:         templatesAdapter{},
		Runs:              metadataNoteRuns{runsAdapter{st: s.store, ctx: ctx}, refused},
		Removals:          restoreRemovals{st: s.store},
		OnNotBack: func(names []string) {
			s.notifyContainersNotBack(ctx, fmt.Sprintf("the restore of %q", name), names)
		},
		Volumes:     plan.volumes,
		VolumeViews: volumeRestorer{svc: s, mode: plan.mode, refused: refused},
	})
	if rerr == nil {
		if leftImage != "" {
			if err := s.store.SetUpdateHeldFrom(name, leftImage); err != nil {
				log.Printf("api: restore: hold the update of %q: %v", name, err) //nolint:gosec // G706: name is %q-quoted
			}
		}
		s.healRestoreDirOwnership(rctx, plan.repo, plan.snapshotID, plan.mode, plan.restoreDirs)
		// The restored disks carry none of the bitmaps a kept checkpoint
		// points at.
		if tg, err := s.store.GetVMTargetByName(name); err == nil {
			s.blockCheckpointFile(tg.ID).clear()
		}
	}
	s.progEnd(rkey, "restore", rerr == nil, startedAt)
	return rerr
}

// imageARestoreLeaves is the image the container's tag points at now when the
// restore is about to take it back to the older one it was backed up with,
// empty when the restore keeps the image the tag names.
func (s *Service) imageARestoreLeaves(ctx context.Context, in model.Inspect) string {
	ref, backedUp := cmp.Or(in.Config.Image, in.Image), in.Image
	if backedUp == "" || backedUp == ref {
		return ""
	}
	if id, err := s.docker.ImageID(ctx, backedUp); err != nil || id == "" {
		return ""
	}
	now, err := s.docker.ImageID(ctx, ref)
	if err != nil || now == backedUp {
		return ""
	}
	return now
}

// healRestoreDirOwnership best-effort restores each remapped restore
// directory's own root to the owner and mode it had in the snapshot. restic's
// restorer creates a fresh subtree TARGET itself but never re-applies that
// root directory's own metadata (only its restored CONTENTS get the
// snapshot's ownership/mode — see the EnsureDirReadable call above, which only
// fixes readability, not ownership). Read-then-heal, never fatal: the restore
// already succeeded by the time this runs, so a failure here (repo busy, a
// stale snapshot layout, an unexpected filesystem) must not turn a completed
// restore into a reported failure — it is logged and the next dir is tried.
func (s *Service) healRestoreDirOwnership(ctx context.Context, repo, snapshotID string, mode restic.Mode, dirs []backup.RestoreDir) {
	for _, rd := range dirs {
		entries, err := s.engine.LsPath(ctx, repo, snapshotID, rd.Subtree, mode)
		if err != nil {
			log.Printf("api: restore: reading original owner for %q: %v", s.toHostPath(rd.Target), err)
			continue
		}
		var found *restic.FileEntry
		for i := range entries {
			if entries[i].Path == rd.Subtree {
				found = &entries[i]
				break
			}
		}
		if found == nil {
			log.Printf("api: restore: no snapshot entry for %q, leaving owner as restored", s.toHostPath(rd.Target))
			continue
		}
		// Owner before mode: on some systems chown() clears setuid/setgid as a
		// security measure, so applying it first means a later chmod restores
		// the snapshot's real bits rather than having them silently stripped.
		if err := os.Lchown(rd.Target, found.Uid, found.Gid); err != nil {
			log.Printf("api: restore: restoring owner on %q: %v", s.toHostPath(rd.Target), err)
			continue
		}
		if err := os.Chmod(rd.Target, os.FileMode(found.Mode).Perm()); err != nil {
			log.Printf("api: restore: restoring mode on %q: %v", s.toHostPath(rd.Target), err)
		}
	}
}

// restoreTimeout is the hard cap on every detached restore goroutine
// (StartRestore/StartRestoreVM/StartRestoreFiles/StartRestoreToPath/
// StartRestoreStack). Aborting a restore mid-flight is DESTRUCTIVE — the
// container has already been removed and the appdata is partially written — so
// unlike the configurable backup cap (backupHardCap, default 48h) this one is
// deliberately generous: it exists only so a truly wedged restic can't hold the
// single-flight guard (and the domain lock) forever, never to bound a
// legitimate huge restore.
const restoreTimeout = 48 * time.Hour

// registerCancel records the CancelFunc of a running restore under its progress
// key so POST /api/restore/cancel can stop it. Called on launch; paired with a
// deferred unregisterCancel.
func (s *Service) registerCancel(key string, cancel context.CancelFunc) {
	s.cancelMu.Lock()
	if s.runCancels == nil {
		s.runCancels = map[string]context.CancelFunc{}
	}
	s.runCancels[key] = cancel
	s.cancelMu.Unlock()
}

// unregisterCancel drops a restore's cancel entry once it has finished, so a
// later cancel of the same key is a harmless no-op.
func (s *Service) unregisterCancel(key string) {
	s.cancelMu.Lock()
	delete(s.runCancels, key)
	s.cancelMu.Unlock()
}

// CancelRun cancels a running restore by its progress key and reports whether one
// was registered. Cancelling an unknown/already-finished key returns false and is
// a no-op (idempotent), so the endpoint can be called safely at any time.
func (s *Service) CancelRun(key string) bool {
	s.cancelMu.Lock()
	cancel, ok := s.runCancels[key]
	s.cancelMu.Unlock()
	if ok {
		cancel()
	}
	return ok
}

// StartRestore launches an in-place container restore in a background goroutine
// and returns immediately, mirroring StartBackup. This is the robust path for
// long restores: the work runs ON THE SERVER, detached from the request, so a
// multi-hour restore can't be killed by the browser/proxy dropping the idle
// HTTP connection (which cancels the request context and aborted restic
// mid-restore). ALL validation runs synchronously first, so a bad request still
// fails immediately with a clear error and no goroutine is started.
//
// It shares batchActive with the backup starters so a restore can never run
// concurrently with a backup or another restore (they contend on repo locks and
// container stop/start). Returns (false, nil) when one is already running.
//
// opts.WithoutRuntime recreates the container without its GPU request and
// runtime, the retry the restore panel offers when this host lacks them.
// opts.Beside restores a stopped copy next to the original instead.
func (s *Service) StartRestore(ctx context.Context, name, snapshotID, source string, opts RestoreOptions) (bool, error) {
	if !s.batchActive.CompareAndSwap(false, true) {
		return false, nil
	}
	var plan containerRestorePlan
	var err error
	if opts.Beside {
		plan, err = s.prepareRestoreBeside(ctx, name, snapshotID, source)
	} else {
		plan, err = s.prepareRestore(ctx, name, snapshotID, true, source)
		if err == nil {
			err = s.guardRecreateOverRunning(ctx, name, plan)
		}
	}
	if err != nil {
		s.batchActive.Store(false)
		return false, err
	}
	plan.withoutRuntime = opts.WithoutRuntime
	// Detach so the run is independent of the request that started it (canceled
	// the moment the handler returns), capped by restoreTimeout (see its comment
	// for why the restore cap is far more generous than the backup one).
	bctx := context.WithoutCancel(ctx)
	key := "container:" + name // the exact progBegin key executeRestore publishes under
	go func() {
		defer s.recoverOperation("restore: "+name, nil, func(msg string) {
			s.failStuckRun(plan.targetID, msg)
		})
		defer s.batchActive.Store(false)
		tctx, tcancel := context.WithTimeout(bctx, restoreTimeout)
		defer tcancel()
		rctx, cancel := context.WithCancel(tctx)
		defer cancel()
		s.registerCancel(key, cancel)
		defer s.unregisterCancel(key)
		var rerr error
		switch {
		case plan.beside != nil:
			rerr = s.executeRestoreBeside(rctx, name, plan)
		case opts.BackupFirst:
			restored := plan.snapshotID
			if plan.recreateOnly {
				restored = ""
			}
			rerr = s.backupBeforeRestore(rctx, key, plan.targetID, restored, func(ctx context.Context) error {
				return s.saveContainerState(ctx, name, plan.appdataPaths)
			})
			if rerr == nil {
				rerr = s.executeRestore(rctx, name, plan, opts.LeaveStopped)
			}
		default:
			rerr = s.executeRestore(rctx, name, plan, opts.LeaveStopped)
		}
		if rerr != nil {
			log.Printf("api: restore: %q failed: %v", name, rerr) //nolint:gosec // G706: name is %q-quoted
		}
	}()
	return true, nil
}

// ContainerSnapshotTimes is what the repositories hold for one container: the
// unix time of its newest files snapshot and of its newest database dump.
type ContainerSnapshotTimes struct {
	Files int64
	Dump  int64
}

// Newest is the time of this container's most recent snapshot of either kind.
func (c ContainerSnapshotTimes) Newest() int64 {
	return max(c.Files, c.Dump)
}

// DumpOnly reports a container that exists in the repositories as database
// dumps alone. Restoring it brings back a container with an empty database, so
// a bulk restore has to leave it out and say so.
func (c ContainerSnapshotTimes) DumpOnly() bool {
	return c.Dump > 0 && c.Files == 0
}

// LatestContainerBackupTimes returns, per container name, the unix time of the
// newest backup that name owns, under each identity a container has: its files
// snapshots and its database dumps. A card's date is read from here rather
// than from the run history, so it agrees with the list of backups under it:
// an entry rebuilt by Discover has no run at all (#44), and a run stays with
// the entry while a backup stays with the name it was written under.
func (s *Service) LatestContainerBackupTimes(ctx context.Context) (map[string]ContainerSnapshotTimes, backupCounts, error) {
	// When the targets cannot be read nothing folds, and each old name keeps
	// its own date.
	idToName := map[string]string{}
	if targets, tErr := s.store.ListTargets(); tErr != nil {
		log.Printf("api: last-backup times: listing targets for alias fold: %v; leaving every tag as its own identity", tErr)
	} else {
		for _, t := range targets {
			idToName[t.ID] = t.ContainerName
		}
	}
	out := map[string]ContainerSnapshotTimes{}
	counts, err := s.eachBackupTime(ctx, "containers", "container", idToName, []string{"container:", dbDumpIdentityPrefix},
		func(prefix, name string, unix int64) {
			times := out[name]
			if prefix == dbDumpIdentityPrefix {
				times.Dump = max(times.Dump, unix)
			} else {
				times.Files = max(times.Files, unix)
			}
			out[name] = times
		})
	if err != nil {
		return nil, nil, err
	}
	return out, counts, nil
}

// LatestFileSetBackupTimes is LatestContainerBackupTimes for the folder sets.
// A set's name is fixed once it has backups, so no former name folds into it;
// backups left under a name no set carries any more come back as their own set
// through Discover.
func (s *Service) LatestFileSetBackupTimes(ctx context.Context) (map[string]int64, backupCounts, error) {
	return s.latestBackupTimes(ctx, "files", "fileset", "fileset:", nil)
}

// LatestVMBackupTimes is LatestContainerBackupTimes for the VMs domain.
func (s *Service) LatestVMBackupTimes(ctx context.Context) (map[string]int64, backupCounts, error) {
	idToName := map[string]string{}
	if targets, tErr := s.store.ListVMTargets(); tErr != nil {
		log.Printf("api: last-backup times: listing VM targets for alias fold: %v; leaving every tag as its own identity", tErr)
	} else {
		for _, t := range targets {
			idToName[t.ID] = t.Name
		}
	}
	return s.latestBackupTimes(ctx, "vms", "vm", "vm:", idToName)
}

// latestBackupTimes keeps, per name, the newest time under that name's tag, for
// a domain whose items have one identity each.
func (s *Service) latestBackupTimes(ctx context.Context, domain, aliasDomain, prefix string, idToName map[string]string) (map[string]int64, backupCounts, error) {
	out := map[string]int64{}
	counts, err := s.eachBackupTime(ctx, domain, aliasDomain, idToName, []string{prefix}, func(_, name string, unix int64) {
		out[name] = max(out[name], unix)
	})
	if err != nil {
		return nil, nil, err
	}
	return out, counts, nil
}

// backupCounts holds, per local repository that was listed, how many snapshots
// each name has there.
type backupCounts map[string]map[string]int

// at is how many snapshots name has in repo, nil when repo was not listed.
func (c backupCounts) at(repo, name string) *int {
	for loc, names := range c {
		if sameRepoLocation(loc, repo) {
			return new(names[name])
		}
	}
	return nil
}

// eachBackupTime reads one snapshot listing per local repository of domain and
// calls fn for every snapshot carrying one of prefixes, with the prefix, the
// name the tag folds to and the snapshot's unix time. idToName carries the
// current name of every entry, for the alias fold. The same calls are counted
// per repository it could list.
func (s *Service) eachBackupTime(ctx context.Context, domain, aliasDomain string, idToName map[string]string, prefixes []string, fn func(prefix, name string, unix int64)) (backupCounts, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, fmt.Errorf("read settings: %w", err)
	}
	// EVERY repository this domain's containers write to, not just the domain's
	// own (#204). A container pointed at a named repository keeps its snapshots
	// there, so reading only the domain repo would tell the dashboard it has
	// never been backed up - the most alarming thing a backup tool can say, and
	// wrong.
	// The skip list is deliberately ignored here: this is the read-only overview
	// the helper was written for, a repository it cannot open simply has no times
	// to contribute, and the loop below already logs one it cannot read. Every
	// caller that CHANGES something reports its skips; the two that do not are
	// this one and repoSharedWithAnotherDomain, which asks a yes/no question and
	// answers "shared" when it cannot tell.
	repos, _, err := s.domainReposInUse(settings, domain)
	if err != nil {
		return nil, err
	}
	counts := backupCounts{}
	for _, repo := range repos {
		// A list never opens a remote repository; its items are dated from their
		// runs instead.
		if localRepoMissing(repo.Loc) || restic.IsRemoteRepo(repo.Loc) {
			continue
		}
		// Per repository, like every other reader: a named repository has its own
		// mode.
		all, lErr := s.cachedSnapshots(ctx, repo.Loc, s.primaryModeFor(settings, domain, repo.Loc))
		if lErr != nil {
			// One unreachable repository must not blank the whole column: the
			// other entries' times are still true. The item whose repo this
			// is shows as never backed up, which is the honest answer when its
			// repository cannot be read.
			log.Printf("api: last-backup times: repository unreadable, skipping: %v", lErr)
			continue
		}
		names := map[string]int{}
		counts[repo.Loc] = names
		for _, snap := range all {
			ts, perr := time.Parse(time.RFC3339Nano, snap.Time)
			if perr != nil {
				continue
			}
			unix := ts.Unix()
			for _, tag := range snap.Tags {
				for _, prefix := range prefixes {
					name, ok := strings.CutPrefix(tag, prefix)
					if !ok || name == "" {
						continue
					}
					// A rename leaves the old tag on snapshots already written. One
					// from before the link is the renamed entry's and counts for its
					// current name, whoever holds the old name today; a later one
					// stays under the old name. A dump follows its container the
					// same way, under its own prefix.
					if a, aErr := s.store.AliasByOldName(aliasDomain, name); aErr == nil {
						if cur := idToName[a.TargetID]; cur != "" && newAliasClaim(prefix, a).claims(snap) {
							name = cur
						}
					}
					names[name]++
					fn(prefix, name, unix)
				}
			}
		}
	}
	return counts, nil
}

// domainReposForOp is domainRepoSource for an operation that has to reach ALL of
// a domain's data rather than one repository: check, unlock, prune, and finding
// the repository a given snapshot lives in.
//
// Before named repositories (#204) those were the same thing, and every one of
// these operations still resolved the domain's own repository alone. That turns
// each of them into its own kind of lie: a green integrity check over a
// repository the item's data is not in, an unlock that leaves the stuck lock
// where it is, a prune that never reclaims the space the retention freed, and a
// delete button that reports "no matching ID" for a snapshot the list beside it
// is showing.
//
// An OFF-SITE source keeps answering with exactly one repository: an off-site
// copy is configured per domain, and a per-item override says nothing about it.
//
// The third return value lists the repositories that belong to this domain and
// could NOT be included. A caller must report them (skippedError); covering
// three repositories out of four and calling it success is the failure this
// helper's callers were built to end, not one to reproduce.
func (s *Service) domainReposForOp(domain, source string) (store.Settings, []domainRepoRef, []repoSkip, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return store.Settings{}, nil, nil, fmt.Errorf("read settings: %w", err)
	}
	if isOffsiteSource(source) {
		repo, rErr := s.repoFor(settings, domain, source)
		if rErr != nil {
			return settings, nil, nil, rErr
		}
		// An off-site destination is neither the domain's own repository nor a
		// named one; the zero Own/Named is exactly right.
		return settings, []domainRepoRef{{Loc: repo}}, nil, nil
	}
	repos, skipped, err := s.domainReposInUse(settings, domain)
	if err != nil {
		return settings, nil, nil, err
	}
	return settings, repos, skipped, nil
}

// domainReposInUse returns every repository a domain's items actually write to:
// the domain's own when it has one, plus each distinct named repository (#204)
// one of its items points at. Order is deterministic - the domain repo first,
// then the named ones in the order Settings lists them - so a caller that stops
// at the first hit prefers the domain repo.
//
// A named repository that is switched off or no longer resolves is SKIPPED here
// rather than failing the call, but it is REPORTED: every skip comes back in the
// second return value, and an operation that covers less of a domain than the
// domain has must say so rather than report success over the remainder.
//
// That reporting is not decoration. This helper began as the backing for a
// read-only overview, where a quiet skip was harmless and its doc comment said
// so, pointing at itemRepoPath as the place a broken override gets noticed. Then
// it acquired callers that never reach itemRepoPath - verify, prune, unlock, the
// restorability drill, snapshot delete, discovery and off-site replication - and
// the quiet skip turned into five different ways of printing a green tick about
// a repository nobody opened. A switched-off repository is the ordinary case
// here: the interface invites exactly that when a share dies.
func (s *Service) domainReposInUse(settings store.Settings, domain string) ([]domainRepoRef, []repoSkip, error) {
	own, err := s.ownRepoFor(settings, domain)
	if err != nil {
		return nil, nil, err
	}
	var out []domainRepoRef
	if own != "" {
		out = append(out, ownRef(own))
	}
	var skipped []repoSkip
	ids := map[string]bool{}
	// A store read that fails is itself a skip: the answer is no longer "the
	// domain has one repository", it is "I could not find out", and those two
	// must not look the same to the caller.
	switch domain {
	case "containers":
		tgs, tErr := s.store.ListTargets()
		if tErr != nil {
			return out, []repoSkip{{Name: "this domain's items", Reason: "their list could not be read", Unreachable: true}}, nil //nolint:nilerr // reported as a skip instead
		}
		for _, t := range tgs {
			if id := strings.TrimSpace(t.Repo); id != "" {
				ids[id] = true
			}
		}
	case "vms":
		vms, vErr := s.store.ListVMTargets()
		if vErr != nil {
			return out, []repoSkip{{Name: "this domain's items", Reason: "their list could not be read", Unreachable: true}}, nil //nolint:nilerr // see above
		}
		for _, v := range vms {
			if id := strings.TrimSpace(v.Repo); id != "" {
				ids[id] = true
			}
		}
	case "files":
		sets, fErr := s.store.ListFileSets()
		if fErr != nil {
			return out, []repoSkip{{Name: "this domain's items", Reason: "their list could not be read", Unreachable: true}}, nil //nolint:nilerr // see above
		}
		for _, f := range sets {
			if id := strings.TrimSpace(f.Repo); id != "" {
				ids[id] = true
			}
		}
	case zfsDomain:
		datasets, dErr := s.store.ListZFSDatasets()
		if dErr != nil {
			return out, []repoSkip{{Name: "this domain's items", Reason: "their list could not be read", Unreachable: true}}, nil //nolint:nilerr // see above
		}
		for _, d := range datasets {
			if id := strings.TrimSpace(d.Repo); id != "" {
				ids[id] = true
			}
		}
	}
	named, err := s.store.ListNamedRepos()
	if err != nil {
		return out, []repoSkip{{Name: "the named repositories", Reason: "their list could not be read", Unreachable: true}}, nil //nolint:nilerr // see above
	}
	for _, n := range named {
		if !ids[n.ID] {
			continue // nothing in this domain points at it
		}
		if !n.Enabled {
			skipped = append(skipped, repoSkip{Name: scrubSafeName(n.Name), Reason: "switched off"})
			continue
		}
		loc, rErr := s.resolveRepo(n.Repo)
		if rErr != nil {
			skipped = append(skipped, repoSkip{Name: scrubSafeName(n.Name), Reason: "its location does not resolve", Unreachable: true})
			continue
		}
		if sameRepoLocation(loc, own) {
			continue // the same place as the domain's own, already in the list
		}
		out = append(out, namedRef(loc, n))
	}
	return out, skipped, nil
}

// domainTagPrefixes are the identity-tag prefixes a domain's snapshots carry.
// Containers have three: the volume backup, the database dump and the own
// backup of the app in it, each a snapshot of its own in the same repository.
// Empty for flash and config, which have no per-item repositories and
// therefore cannot share one.
func domainTagPrefixes(domain string) []string {
	switch domain {
	case "containers":
		return []string{"container:", dbDumpIdentityPrefix, appExportTagPrefix}
	case "vms":
		return []string{"vm:"}
	case "files":
		return []string{"fileset:"}
	case zfsDomain:
		return []string{"zfs:"}
	}
	return nil
}

// nameAfterAnyPrefix returns the item name a tag carries under one of prefixes,
// or "" when it carries none.
func nameAfterAnyPrefix(tag string, prefixes []string) string {
	for _, prefix := range prefixes {
		if rest, ok := strings.CutPrefix(tag, prefix); ok && rest != "" {
			return rest
		}
	}
	return ""
}

// snapshotInDomain reports whether sn carries one of the domain's identity
// prefixes.
func snapshotInDomain(sn restic.Snapshot, prefixes []string) bool {
	for _, tag := range sn.Tags {
		for _, prefix := range prefixes {
			if strings.HasPrefix(tag, prefix) {
				return true
			}
		}
	}
	return false
}

// domainRepoRef is ONE repository of a domain together with WHAT it is.
//
// It exists because the code it replaces answered that question by slice
// POSITION - "index 0 is the domain's own repository" - while callers reshaped
// the slice. A filter that dropped a never-created repository from the head
// therefore promoted a NAMED repository into the place that means "the domain's
// own", and the off-site copy stopped narrowing to this domain's snapshots. One
// fix broke another fix from the same commit, and neither line was wrong on its
// own; the coupling was.
//
// Carrying the identity removes the possibility. Reshaping a list can no longer
// change what an element means, so every "is this the domain's own" question is
// answered by the element itself and not by where it sits.
type domainRepoRef struct {
	// Loc is the RESOLVED location, the string restic is handed.
	Loc string
	// Own marks the domain's own repository (Settings.<Domain>Path).
	Own bool
	// Named is the named repository's row (#204). Zero value when Own.
	Named store.OffsiteTarget
	// CountOnly marks a source no item is copied from. It is listed, so a
	// target's keep-policy knows its items still exist here, and never copied.
	CountOnly bool
}

// ownRef and namedRef are the two ways a reference is created, so nobody has to
// remember which fields go together.
func ownRef(loc string) domainRepoRef { return domainRepoRef{Loc: loc, Own: true} }
func namedRef(loc string, row store.OffsiteTarget) domainRepoRef {
	return domainRepoRef{Loc: loc, Named: row}
}

// refFor builds a reference for a location whose identity the caller does not
// already know - the post-backup replication hook, which is handed whatever
// repository the item it just backed up happens to use.
func (s *Service) refFor(settings store.Settings, domain, loc string) domainRepoRef {
	if named, ok := s.namedRepoForLocation(loc); ok {
		return namedRef(loc, named)
	}
	// A domain repository that does not resolve leaves the location unidentified,
	// and an unidentified direct repository loses its tag and its exclusion from
	// the copies, so the failure is said rather than swallowed by the comparison.
	if own, err := s.repoFor(settings, domain, "local"); err != nil {
		log.Printf("api: %s: the domain repository does not resolve, so %s could not be identified: %v", domain, shortRepoName(loc), err) //nolint:gosec // G706: the domain is a fixed literal and the location is shortened
	} else if sameRepoLocation(own, loc) {
		return ownRef(loc)
	}
	// Neither the domain's own nor a known named row: an off-site destination or
	// a location resolved from a source string. Not Own, and no named row - which
	// is exactly what the consumers need to know.
	return domainRepoRef{Loc: loc}
}

// repoModeFor builds the restic mode for ONE repository, choosing the builder by
// SOURCE. Every operation that has already resolved WHICH repository it is about
// to open uses it: the maintenance ones (verify, unlock, prune, drill, snapshot
// delete) and the readers (snapshot lists, file listings, diffs, restore plans)
// alike.
//
// An OFF-SITE location is described by its own target row - its credential set,
// its storage class, its caps - and offsiteModeForTarget is the builder that
// reads it. primaryModeFor describes a domain's PRIMARY repository, so applying
// it to an off-site copy authenticates somebody else's bucket with the primary's
// keys and imposes the primary's bandwidth caps on a link they were never set
// for.
//
// The readers were the other half of the same mistake, in the other direction:
// they built the DOMAIN's mode after resolving an ITEM's named repository, so a
// named row's credentials, storage class and bandwidth caps were applied by the
// writer and by nothing that reads back. The archive was written and could not
// be opened again from the interface.
func (s *Service) repoModeFor(settings store.Settings, domain, source, repo string) restic.Mode {
	if isOffsiteSource(source) {
		if t, err := s.offsiteTargetForSource(settings, domain, source); err == nil {
			return s.offsiteModeForTarget(settings, t)
		}
		return s.ModeFor(settings)
	}
	return s.primaryModeFor(settings, domain, repo)
}

// repoSkip names one repository an operation could NOT cover, and why, so the
// operation can say it covered less than the whole domain instead of reporting
// success over what was left.
type repoSkip struct {
	Name   string
	Reason string
	// Note marks a skip the operator cannot act on: a deliberate, permanent
	// consequence of how the instance is configured rather than something that
	// went wrong. It is still REPORTED - skipNames carries it into the answer -
	// but skippedError leaves it out, so it never becomes the operation's error.
	//
	// The distinction exists because the error is the failure channel: it stamps
	// the run row red and fires a "FAILED" notification. A shared named
	// repository that can only ever get the stale-lock clear is true, worth
	// saying, and unchangeable, so delivering it that way condemned a supported
	// configuration to report failure every night and taught the operator to
	// ignore the one message that would have mattered.
	Note bool
	// Unreachable marks a skip where this box could not OPEN the repository at
	// all, so nothing here can say whether its contents still exist.
	//
	// A third field rather than a second use of Note, because "should this fail
	// the operation" and "could this repository's data be gone" are different
	// questions and the answers come apart. A repository the operator switched
	// off is a failure for an operation that was asked to cover the whole domain
	// (its items are not being backed up), and it is NOT unreachable: it sits
	// right there with its data intact.
	//
	// Exactly one consumer asks: the off-site retention gate, which must not age
	// a destination that may be the last copy of something. Keying that gate on
	// "did anything fail" instead condemned a domain with one switched-off
	// repository to never have its off-site destination aged again, on an install
	// where the post-backup hook is the only replication there is.
	Unreachable bool
	// Ref is the repository the skip is about, when there is one, so a pass that
	// reads the placement later can tell whether anything is copied from it.
	Ref domainRepoRef
}

// skipNames renders a skip list for a JSON response: the repository's own name
// and why it could not be covered, in one readable line each. Never a location -
// a path would be redacted on the way out and means nothing to a reader anyway.
func skipNames(skipped []repoSkip) []string {
	if len(skipped) == 0 {
		return nil
	}
	out := make([]string, 0, len(skipped))
	for _, s := range skipped {
		out = append(out, fmt.Sprintf("%s (%s)", s.Name, s.Reason))
	}
	return out
}

// actionableSkips drops the Notes and keeps the skips that say something went
// wrong - the ones an operator can do something about, and the only ones that
// may fail an operation, colour a pill or hold back a destructive maintenance
// step. Every consumer of a skip list that decides rather than displays goes
// through here, so "deliberate, permanent and correct" means the same thing in
// all of them.
func actionableSkips(skipped []repoSkip) []repoSkip {
	out := make([]repoSkip, 0, len(skipped))
	for _, s := range skipped {
		if s.Note {
			continue // reported, but not a failure - see repoSkip.Note
		}
		out = append(out, s)
	}
	return out
}

// unreachableSkips keeps the skips where this box could not OPEN the repository,
// so nothing it saw can say whether that repository's contents still exist.
//
// The off-site retention gate is the one consumer, and it needs this question
// rather than actionableSkips'. The two come apart on exactly the case that
// matters: a repository the operator switched off IS a failure for an operation
// asked to cover the whole domain, and is NOT unreachable - it is sitting there
// with its data, so aging the off-site destination cannot leave its items
// without a copy. Keying the gate on the wrong one of the two stopped a domain's
// off-site retention for good over a deliberate, first-class setting.
func unreachableSkips(skipped []repoSkip) []repoSkip {
	out := make([]repoSkip, 0, len(skipped))
	for _, s := range skipped {
		if s.Unreachable {
			out = append(out, s)
		}
	}
	return out
}

// skippedError turns a skip list into the error an operation returns AFTER doing
// what it could. The work is not abandoned - checking three repositories out of
// four is better than checking none - but the outcome is not a success either,
// and a run record that says "success" about a domain half of whose data was
// never opened is the exact failure this whole review round was about.
//
// `what` is a NOUN PHRASE naming the operation ("this prune", "this unlock"),
// because it is the subject of the sentence below.
func skippedError(what string, skipped []repoSkip) error {
	real := actionableSkips(skipped)
	if len(real) == 0 {
		return nil
	}
	parts := make([]string, 0, len(real))
	for _, s := range real {
		parts = append(parts, fmt.Sprintf("%s (%s)", s.Name, s.Reason))
	}
	return &skipListErr{msg: fmt.Sprintf("%s covered only part of this domain: %s", what, strings.Join(parts, ", "))}
}

// skipListErr is a skip list as an error. Every reason in it went through
// scrubError when the skip was made, so scrubbing the sentence again would only
// turn the mount folder a reason names into a placeholder.
type skipListErr struct{ msg string }

func (e *skipListErr) Error() string { return e.msg }

// retentionPausedNote is what a pass that left held items alone records and
// reports, in the same shape as skippedError: the work was done, except for
// the items whose old backups a finding is keeping. Empty when nothing was
// held, so a clean pass carries no note.
func retentionPausedNote(tags []string) string {
	if len(tags) == 0 {
		return ""
	}
	return "done, except: deleting old backups is paused for " + strings.Join(tags, ", ")
}

// nothingCoveredError is skippedError's counterpart for the case where the
// operation covered NOTHING: a separate sentence rather than the same one with a
// different subject, because "covered only part" is false there and the
// all-missing branch used to reach it with a whole sentence as its subject
// ("no backups to verify yet covered only part of this domain: …"). That is the
// message a single-repository domain whose repository went away is most likely
// to see, so it is the one worth getting right.
func nothingCoveredError(skipped []repoSkip) error {
	real := actionableSkips(skipped)
	if len(real) == 0 {
		return nil
	}
	parts := make([]string, 0, len(real))
	for _, s := range real {
		parts = append(parts, fmt.Sprintf("%s (%s)", s.Name, s.Reason))
	}
	return &skipListErr{msg: fmt.Sprintf("nothing in this domain could be opened: %s", strings.Join(parts, ", "))}
}

// discoverNamesAcrossRepos collects the item names a domain's snapshots carry
// (from any of tagPrefixes, e.g. "container:") across every repository the
// domain writes to, and remembers which repository each name was found in: the
// value is the named repository's id (#204), or "" for the domain's own. An
// item with more than one identity is one name, and the newest snapshot of any
// of them decides where it belongs.
//
// Discover is the path back from a lost /config: it rebuilds items out of the
// snapshots that still exist. Reading only the domain repository made an item
// pointed at a named repository unrecoverable - its backups were sitting there
// intact and nothing would ever look at them again. Carrying the id back is the
// other half: a rediscovered item put back on the domain repository would write
// its next backup somewhere else and show an empty history.
//
// A NAMED repository that cannot be listed is skipped rather than failing the
// whole discovery. The domain's OWN listing failure is returned as an error,
// and that asymmetry is deliberate: a wrong APP_KEY, an unmounted share or a
// corrupt repository all surface there, and the Recovery wizard classifies on
// exactly that error to decide between "nothing found" and "this box cannot
// open its own repository". Folding it into the skip list made the wizard show
// a yellow "not reachable" pill with no message on the one screen an operator
// reaches on their worst day.
//
// The repository list is built here rather than taken from domainReposInUse,
// and that is the whole point. domainReposInUse answers "which repositories do
// this domain's items point at", derived from the item rows - the very rows
// discovery exists to REBUILD. After the /config loss this function is for, the
// item tables are empty, so that answer is "only the domain's own" and every
// named repository drops out of the one pass that was supposed to find them.
// The same hole opens without any loss: remove the last item using a repository
// and it stops being searched, so the item can never be discovered back.
//
// So: every ENABLED named repository is searched, in use or not.
//
// Which repository a name is attributed to is decided by the NEWEST snapshot
// carrying it, not by "a named repository wins". That rule cost a data-loss
// finding: register a retired containers folder as a named repository so one
// item can still read it, and every container whose old snapshots are in there
// was re-homed onto it - whereupon its next backup's retention forgot and
// pruned the archive under the domain keep-policy, while its real history in
// the domain repository was orphaned. The newest snapshot is the only evidence
// available here about where an item is currently sent, and it is evidence
// rather than a preference.
//
// The named repositories are searched before the domain's own for that reason:
// if the domain's own repository failed first, the pass would abort before
// ever reaching the named repositories this function exists to search. Doing
// them first means an error on the domain's own only ends the pass after
// everything else has already been searched, and that error still reaches the
// caller who classifies on it.
//
// The second result maps a discovered name to the formerly: names on its own
// snapshots, so Discover can name each one no stored definition records as a
// link. Only container and VM backups write that tag. The fourth is every plain
// named repository holding bv:direct snapshots of the domain: a direct
// repository that lost its link.
func (s *Service) discoverNamesAcrossRepos(ctx context.Context, settings store.Settings, domain string, tagPrefixes ...string) (map[string]string, map[string][]string, []repoSkip, []store.OffsiteTarget, error) {
	own, err := s.repoFor(settings, domain, "local")
	if err != nil {
		return nil, nil, nil, nil, err
	}
	// Every enabled named repository that resolves somewhere else FIRST, then the
	// domain's own last: the domain's listing failure ends the pass, so putting it
	// last means the named repositories have already been searched when it does.
	var refs []domainRepoRef
	var skipped []repoSkip
	var direct []store.OffsiteTarget
	named, nErr := s.store.ListNamedRepos()
	if nErr != nil {
		skipped = append(skipped, repoSkip{Name: "the named repositories", Reason: "their list could not be read", Unreachable: true})
		log.Printf("api: discover %s: could not list the named repositories (searching the domain repository only): %v", domain, nErr) //nolint:gosec // G706: domain is a fixed literal
	}
	for _, n := range named {
		if !n.Enabled {
			// A Note: switching a repository off is a first-class, deliberate state,
			// not something that went wrong. It is still SAID - after a /config loss
			// the operator has every reason to know which repositories were left out
			// of the search - but it must not colour the readability pill or fail the
			// pass, or retiring one share leaves Recovery permanently amber and
			// swallows the confirmation toast behind it.
			skipped = append(skipped, repoSkip{Name: scrubSafeName(n.Name), Reason: "switched off", Note: true})
			continue
		}
		loc, rErr := s.resolveRepo(n.Repo)
		if rErr != nil {
			skipped = append(skipped, repoSkip{Name: scrubSafeName(n.Name), Reason: "its location does not resolve", Unreachable: true})
			continue
		}
		if sameRepoLocation(loc, own) {
			continue
		}
		refs = append(refs, namedRef(loc, n))
	}
	refs = append(refs, ownRef(own))
	// best[name] is the newest snapshot seen for that name so far, and the
	// repository id it was in.
	type candidate struct {
		id   string
		when int64
	}
	best := map[string]candidate{}
	// formerly[name] holds the former names on name's snapshots in every
	// repository, not only the one best settles on: a formerly: tag holds
	// wherever it was written.
	formerly := map[string]map[string]bool{}
	// id → display name, so the duplicate-name line below can actually name both
	// sides instead of only saying that two exist. "" is the domain's own.
	refNames := map[string]string{}
	for _, ref := range refs {
		id := ""
		if !ref.Own {
			id = ref.Named.ID
		}
		refNames[id] = s.refName(ref)
	}
	for _, ref := range refs {
		if localRepoMissing(ref.Loc) {
			// Same three-way split the other two repository loops make: a location
			// that was never a repository holds nothing and is dropped silently, one
			// that WAS a working repository and is now unreachable is the single most
			// important thing this pass can report, and "could not tell" goes to the
			// reported side.
			//
			// For the domain's OWN repository the first two are not a skip but the END
			// of the pass, exactly like the listing failure below. This branch fires
			// BEFORE listSnapshots, so it used to leave the caller with err == nil - and
			// the whole attribution gate in Discover keys on that error. "The listing
			// errored" and "the repository was never opened" are two different facts,
			// and only one of them produced the error; an unmounted share takes this
			// path, not the one below, so the newest-wins comparison was decided
			// without the repository most items are in and the result LATCHED.
			est := s.repoEstablishmentOf(ref.Loc)
			if ref.Own && (est == repoWasEstablished || est == repoEstablishmentUnknown) {
				reason := "it was there before and is not reachable now"
				if est == repoEstablishmentUnknown {
					reason = "it is not reachable now, and whether it ever held backups could not be read"
				}
				log.Printf("api: discover %s: the domain's own repository is not there (%s)", domain, reason) //nolint:gosec // G706: domain is a fixed literal and the reason a fixed string
				skipped = append(skipped, repoSkip{Name: s.refName(ref), Reason: reason, Unreachable: true})
				out := make(map[string]string, len(best))
				for name, c := range best {
					out[name] = c.id
				}
				return out, formerlyOut(formerly), skipped, direct, errors.New("the " + domain + " repository is not reachable: " + reason)
			}
			switch est {
			case repoWasEstablished:
				skipped = append(skipped, repoSkip{Name: s.refName(ref), Reason: "it was there before and is not reachable now", Unreachable: true})
			case repoEstablishmentUnknown:
				skipped = append(skipped, repoSkip{Name: s.refName(ref), Reason: "it is not reachable now, and whether it ever held backups could not be read", Unreachable: true})
			case repoNeverEstablished:
				// Never created. For a NAMED repository that is silence, as before.
				//
				// For the domain's OWN it is a NOTE, and deliberately not an error. The
				// install this feature exists for - every item on a named repository -
				// never creates the domain repository at all, so ending the pass here
				// would break exactly the configuration issue #204 added, and the sixth
				// round already paid for that mistake once in offsiteReplicationSources.
				//
				// The honest limit, stated because the next editor will ask: after a
				// /config loss the established marker is gone with the database, so a
				// repository that really does exist on an unmounted share answers
				// "never" here too. That one combination - configuration lost AND share
				// unmounted AND a named repository holding older snapshots of the same
				// item - is the residue this branch cannot separate. It is named rather
				// than silent for that reason, so the wizard shows it before anybody
				// trusts the result, and it is a Note rather than a skip because an
				// all-named install would otherwise report a permanent fault.
				if ref.Own {
					skipped = append(skipped, repoSkip{
						Name:   s.refName(ref),
						Reason: "it has not been created yet; if its share is simply not mounted, mount it and search again before trusting this result",
						Note:   true,
					})
				}
			}
			continue
		}
		mode := s.primaryModeFor(settings, domain, ref.Loc)
		snaps, sErr := s.listSnapshots(ctx, ref.Loc, mode)
		if sErr != nil {
			// The domain's OWN failure ends the pass. This is the error the Recovery
			// wizard classifies on - a wrong APP_KEY, an unmounted share, a corrupt
			// repository - and turning it into a skip nobody reads replaced a red
			// "the APP_KEY differs from when this repo was first created" panel with
			// a silent "0 found".
			//
			// It ends the pass WITH what the pass already has. The named
			// repositories are searched first and are already in `best` when this
			// fires, and throwing them away turns "rebuilt three of five items, and
			// here is why the rest are missing" into "rebuilt nothing". A caller
			// that only wants the error still gets it; a caller that can use a
			// partial rebuild now has the choice.
			if ref.Own {
				log.Printf("api: discover %s: could not read the domain's own repository: %v", domain, scrubError(sErr)) //nolint:gosec // G706: domain is a fixed literal and the error scrubbed
				skipped = append(skipped, repoSkip{Name: s.refName(ref), Reason: scrubError(sErr), Unreachable: true})
				out := make(map[string]string, len(best))
				for name, c := range best {
					out[name] = c.id
				}
				return out, formerlyOut(formerly), skipped, direct, sErr
			}
			skipped = append(skipped, repoSkip{Name: s.refName(ref), Reason: scrubError(sErr), Unreachable: true})
			log.Printf("api: discover %s: could not read %s (continuing): %v", domain, s.refName(ref), scrubError(sErr)) //nolint:gosec // G706: domain is a fixed literal, the name is the row's own and the error scrubbed
			continue
		}
		if !ref.Own && ref.Named.CompanionOf == "" && holdsDirect(snaps, tagPrefixes) {
			direct = append(direct, ref.Named)
		}
		id := ""
		if !ref.Own {
			id = ref.Named.ID
		}
		for _, snap := range snaps {
			when := int64(0)
			if ts, pErr := time.Parse(time.RFC3339Nano, snap.Time); pErr == nil {
				when = ts.Unix()
			}
			// A backup after a rename carries its identity tag and one formerly:
			// tag per former name, so each former name here belongs to the
			// identity tags on the same snapshot.
			var formerHere []string
			for _, tag := range snap.Tags {
				if old, ok := strings.CutPrefix(tag, "formerly:"); ok && old != "" {
					formerHere = append(formerHere, old)
				}
			}
			for _, tag := range snap.Tags {
				rest := nameAfterAnyPrefix(tag, tagPrefixes)
				if rest == "" {
					continue
				}
				if len(formerHere) > 0 {
					set, ok := formerly[rest]
					if !ok {
						set = map[string]bool{}
						formerly[rest] = set
					}
					for _, old := range formerHere {
						set[old] = true
					}
				}
				prev, seen := best[rest]
				if seen && prev.id != id && prev.when != 0 && when != 0 {
					// Logged at the DECISION, naming both repositories: "it is in two
					// places" without saying which two is not something anybody can act
					// on. It still fires once per pair of differing snapshots rather
					// than once per name, which is the honest bound - the decision is
					// re-made whenever a newer snapshot turns up in the other place.
					log.Printf("api: discover %s: %q has backups in both %s and %s; taking the one with the newest snapshot", domain, rest, refNames[prev.id], refNames[id]) //nolint:gosec // G706: domain is a fixed literal, the name is %q-quoted and the repository names are shortened
				}
				// Strictly newer WINS, and on a TIE the domain's own repository keeps
				// the name. The tie is real: a repository duplicated by `restic copy`
				// or a plain folder copy carries identical snapshot times, and the
				// paths differ so sameRepoLocation does not catch it.
				//
				// The domain's own is the safe answer there, and it used to be the
				// answer by accident - refs led with it, and the first ref seen kept
				// a name on an equal timestamp. Searching the named repositories
				// first (so the domain's own listing failure can end the pass without
				// costing their results) silently flipped that default to whichever
				// named repository happened to be listed first. Now it is stated.
				ownWinsTie := seen && when == prev.when && ref.Own && prev.id != ""
				if !seen || when > prev.when || ownWinsTie {
					best[rest] = candidate{id: id, when: when}
				}
			}
		}
	}
	out := make(map[string]string, len(best))
	for name, c := range best {
		out[name] = c.id
	}
	return out, formerlyOut(formerly), skipped, direct, nil
}

// formerlyOut flattens formerly into sorted lists, so Discover writes the same
// aliases on every run.
func formerlyOut(formerly map[string]map[string]bool) map[string][]string {
	if len(formerly) == 0 {
		return nil
	}
	out := make(map[string][]string, len(formerly))
	for name, set := range formerly {
		olds := make([]string, 0, len(set))
		for old := range set {
			olds = append(olds, old)
		}
		sort.Strings(olds)
		out[name] = olds
	}
	return out
}

// offsiteReplicationSources returns the repositories a domain's off-site
// replication copies FROM: the domain's own, whether it is local or remote,
// plus every LOCAL named repository (#204) its items point at.
//
// A REMOTE NAMED repository is deliberately left out, for two reasons that
// happen to agree:
//
//   - It is already off site. Pointing a VM straight at b2:bucket/cold is what
//     issue #204 asked for; copying that bucket into a second cloud is a
//     transfer bill nobody asked for.
//   - restic copy often cannot express it. One process carries ONE set of
//     backend credentials (restic.Mode.Env), used for the destination; only the
//     repository password has a --from- counterpart. A named repository can
//     carry its OWN credential set, so it may be a different account or
//     provider, and then one of the two would be authenticated wrongly.
//
// The domain's OWN remote repository is a different case and stays in. The
// difference is not that the credentials are guaranteed to match - they are not,
// and the comment here used to claim they were "by construction", which is
// false: primaryModeFor applies the primary-remote row's OWN CredsRef (#182) and
// offsiteModeForTarget the destination row's, and those are independent store
// fields. The difference is that this is the shape the feature is FOR, described
// in docs/offsite-recovery.md: an s3 primary replicated into a second bucket of
// the same account, which is the only way such an install gets a second copy at
// all. When the two rows do name different credential sets the copy is attempted
// and fails loudly with an authentication error, night after night, and nothing
// is written or deleted - a loud failure on a misconfiguration, not a silent
// exclusion of the only source there is.
//
// Excluding it emptied the source list for every domain with a remote primary
// and no local named repository - flash and config by construction, since they
// have no named repositories - so the nightly pass reported a failure without
// attempting anything.
//
// A LOCAL repository is the easy case: a share on the box is exactly as exposed
// as anything else on it, it needs the off-site copy just as much, and reading
// it needs no credentials at all.
//
// A source that does not EXIST is dropped here rather than attempted. The
// domain's own repository leads the list and, in the configuration this feature
// exists for - every item on a named repository - it is never created at all:
// each backup only ever EnsureRepo's the item's own resolved location. `restic
// copy` has to open its source to enumerate snapshots, so leading with a
// repository that is not there failed the whole pass and the named repositories
// behind it were never attempted.
func (s *Service) offsiteReplicationSources(settings store.Settings, domain string) ([]domainRepoRef, []repoSkip) {
	repos, skipped, err := s.domainReposInUse(settings, domain)
	if err != nil || len(repos) == 0 {
		own, oErr := s.repoFor(settings, domain, "local")
		if oErr != nil {
			// The domain's path does not resolve. Reporting that as a skip keeps
			// the actionable sentence ("invalid backup path: …") instead of the
			// caller's generic "no repository to replicate", which named nothing
			// anybody could act on.
			return nil, append(skipped, repoSkip{Name: "the " + domain + " repository", Reason: scrubError(oErr), Unreachable: true})
		}
		repos = []domainRepoRef{ownRef(own)}
	}
	// Whether a named repository was among the candidates at all, before any of
	// them is checked for presence: it decides what an all-missing pass means
	// below.
	namedCandidate := slices.ContainsFunc(repos, func(r domainRepoRef) bool { return !r.Own })
	out := make([]domainRepoRef, 0, len(repos))
	for _, r := range repos {
		// A remote NAMED repository is left out. The domain's own is NOT, however
		// remote it is, and the difference is not editorial.
		//
		// One restic process carries ONE set of backend credentials and copy
		// spends them on the DESTINATION; only the password has a --from-
		// counterpart. A NAMED repository can carry a credential set of its own
		// (CredsRef), and it is offered to every domain, so excluding it costs
		// nothing this domain was ever going to replicate anyway - it is already
		// off site. A domain's OWN remote primary is the configuration
		// docs/offsite-recovery.md describes, an s3 primary replicated to a second
		// bucket of the same account, and it is the only second copy such an
		// install can get; it can ALSO carry its own CredsRef, in which case the
		// copy fails to authenticate and says so every night. Attempted and loud
		// beats excluded and silent, which is what the alternative was.
		//
		// This was briefly widened to "any remote source", on the argument that
		// the reason belongs to the location rather than to whose repository it
		// is. The argument is wrong: the reason belongs to the CREDENTIALS, and
		// those follow ownership. The widening left a domain with a remote primary
		// and no local named repository with no sources at all, so every whole
		// domain replication returned an error without attempting a copy, nightly,
		// while the post-backup hook still copied the same repository - the two
		// halves answering one question differently, which is precisely what they
		// were made to share a helper to avoid.
		if alreadyOffSite(r) {
			// LOGGED, not skipped. A skip becomes the operation's error, and the
			// error becomes a red run row and a "replication FAILED" notification.
			// This exclusion is deliberate, permanent and correct: nothing the
			// operator can do makes b2: stop being remote, so reporting it as an
			// incomplete pass condemns a supported configuration to fail forever
			// over a repository that was never meant to be copied.
			log.Printf("api: offsite %s: named repository %s is remote and is already off site; not copied again", domain, scrubRepoLocation(r.Loc)) //nolint:gosec // G706: domain is a fixed literal, the location has any embedded credential redacted
			continue
		}
		out = append(out, r)
	}
	// A repository that was NEVER CREATED holds nothing and is dropped silently.
	// A repository that WAS created and is now gone is reported. Those are
	// different facts and this used to treat them as one, which produced the
	// worst kind of pair: in an all-named install the domain's own repository
	// does not exist at all (each backup only ever creates the item's own
	// location), so reporting it failed the nightly run forever; and an
	// unmounted share holding real backups was dropped without a word, so the
	// run reported success while those items had no off-site copy at all.
	//
	// markRepoEstablished/repoEstablished is the existing record of "this
	// location was a working repository once" - the same distinction issue #55
	// needed for the not-mounted guard.
	present := make([]domainRepoRef, 0, len(out))
	for _, r := range out {
		if !localRepoMissing(r.Loc) {
			present = append(present, r)
			continue
		}
		// Unknown is reported, not swallowed: a transient store error here would
		// otherwise stamp the run "off-site copy is current" for a repository that
		// got no copy at all. Same rule as reposThatExist.
		switch s.repoEstablishmentOf(r.Loc) {
		case repoWasEstablished:
			skipped = append(skipped, repoSkip{Name: s.refName(r), Reason: "it was there before and is not reachable now", Unreachable: true, Ref: r})
		case repoEstablishmentUnknown:
			skipped = append(skipped, repoSkip{Name: s.refName(r), Reason: "it is not reachable now, and whether it ever held backups could not be read", Unreachable: true, Ref: r})
		case repoNeverEstablished:
		}
	}
	if len(present) == 0 {
		if !namedCandidate {
			// A domain with only its own repository, never created, keeps it, so
			// the caller still gets restic's own error rather than a silent no-op
			// - what every caller expected before named repositories existed.
			return out, skipped
		}
		// A named repository was among the candidates and none of them is
		// present: that is a domain whose items are not copied, not a failure.
		return nil, append(skipped, nothingCopiedNote(domain))
	}
	return present, skipped
}

// refAppendOnly reports whether this repository is flagged append-only, and
// under WHICH toggle, asked of the REFERENCE.
//
// It answers the same question as primaryAppendOnly and must keep answering it
// the same way: the reference already carries the named row, so this saves the
// store read, and that is the only difference. When the two drifted apart - the
// reference consulted the row, primaryIsImmutable short-circuited on any local
// path - the toggle was honoured by exactly one of the six gates that read it,
// and the other five repacked a repository the screen promised was protected.
//
// The flag rather than a bool, because the refusal has to name the card the
// toggle actually lives on, and there are three different cards.
func (s *Service) refAppendOnly(domain string, r domainRepoRef) appendOnlyFlag {
	if !r.Own && r.Named.ID != "" {
		if r.Named.Enabled && r.Named.Immutable {
			return appendOnlyNamedRepo
		}
		return appendOnlyNone
	}
	return s.primaryAppendOnly(domain, r.Loc)
}

// repoSharedWithAnotherDomain reports whether this repository is also written to
// by a domain other than the given one. Only a NAMED repository can be: a
// domain's own belongs to it alone.
func (s *Service) repoSharedWithAnotherDomain(settings store.Settings, domain string, r domainRepoRef) bool {
	if r.Own || r.Named.ID == "" {
		return false
	}
	for _, d := range []string{"containers", "vms", "files", zfsDomain} {
		if d == domain {
			continue
		}
		others, _, err := s.domainReposInUse(settings, d)
		if err != nil {
			// Unknown counts as shared: the question is whether it is SAFE to force
			// a live lock away, and "I could not find out" is not a yes.
			return true
		}
		for _, o := range others {
			if !o.Own && o.Named.ID == r.Named.ID {
				return true
			}
		}
	}
	return false
}

// alreadyOffSite reports whether a source is one the off-site copy leaves out:
// a remote repository that is neither the domain's own nor a direct repository.
// A direct repository is copied to every target but its own, read with its own
// credentials (sourceAccess).
//
// ONE predicate, shared by the post-backup hook and the whole-domain pass, and
// it is shared because they drifted. The hook additionally required a non-empty
// Named.ID, which looks like the same question and is not: refFor's fallback
// yields Own=false with no named row when namedRepoForLocation's store read
// fails, so on a store failure the hook attempted a copy the whole-domain pass
// had excluded. That copy is harmless - it opens the source with the
// destination's credentials, fails, and reports the failure - but the two halves
// answering one question differently is the thing they were given a shared
// helper to prevent.
//
// The reason is the CREDENTIALS, not the location, and credentials follow
// ownership: see offsiteReplicationSources for why a domain's OWN remote primary
// stays in.
func alreadyOffSite(r domainRepoRef) bool {
	return r.Named.CompanionOf == "" && !r.Own && restic.IsRemoteRepo(r.Loc)
}

// refName names a repository for a message: a named repository by its NAME, the
// domain's own by a shortened location. A name is what the operator recognises,
// and unlike a path it survives the error scrubber.
func (s *Service) refName(r domainRepoRef) string {
	if !r.Own && strings.TrimSpace(r.Named.Name) != "" {
		return scrubSafeName(r.Named.Name)
	}
	return shortRepoName(r.Loc)
}

// scrubSafeName makes an operator's free-text repository name safe to show:
// a password the name holds is taken out, and a slash, which the error
// scrubber takes for a path when it opens a word, becomes a middle dot, so
// "NAS /cold" still reads as the name the operator typed.
func scrubSafeName(name string) string {
	name = scrubRepoLocation(strings.TrimSpace(name))
	if !strings.ContainsAny(name, `/\`) {
		return name
	}
	r := strings.NewReplacer("/", " · ", `\`, " · ")
	return strings.Join(strings.Fields(r.Replace(name)), " ")
}

// Snapshots lists the snapshots of a single container. The containers
// repository is shared, so the listing is filtered by the container:<name> tag
// the backup writes: otherwise the restore panel of one container would list,
// and could restore, another's snapshots.
func (s *Service) Snapshots(ctx context.Context, name, source string) ([]restic.Snapshot, error) {
	return s.containerSnapshotsOf(ctx, name, source, s.containerIdentity(name))
}

// containerSnapshotsOf is Snapshots for the identities the caller has already
// built, so a gate lists with the ones it checked.
func (s *Service) containerSnapshotsOf(ctx context.Context, name, source string, ids ...entryIdentity) ([]restic.Snapshot, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, fmt.Errorf("read settings: %w", err)
	}
	repo, err := s.containerRepoForName(settings, name, source)
	if err != nil {
		return nil, err
	}
	return s.snapshotsOwnedBy(ctx, repo, s.repoModeFor(settings, "containers", source, repo), ids...)
}

// containerIdentity is the container entry that answers to name, with every
// name it had before. A rename records an alias but never rewrites the
// snapshots under the old tag, so readers list the old tags too; which of
// those snapshots the entry owns is entryIdentity's rule. A name with no row
// has no aliases, and a name that is another entry's old name cedes that
// entry's pre-link snapshots (cededClaimOn).
func (s *Service) containerIdentity(name string) entryIdentity {
	ownID := ""
	tg, err := s.store.GetTargetByContainer(name)
	if err == nil {
		ownID = tg.ID
	}
	return withRowReadErr(s.aliasedIdentity("container", "container:", name, ownID), err)
}

// containerDumpIdentity is the same container entry under the tag its database
// dumps carry. A dump is a snapshot of its own beside the volume backups, and
// a rename moves both: the entry's aliases name the container, not one kind of
// snapshot. The two stay separate identities because each ages under its own
// retention series.
func (s *Service) containerDumpIdentity(name string) entryIdentity {
	ownID := ""
	tg, err := s.store.GetTargetByContainer(name)
	if err == nil {
		ownID = tg.ID
	}
	return withRowReadErr(s.aliasedIdentity("container", dbDumpIdentityPrefix, name, ownID), err)
}

// vmIdentity is containerIdentity for VMs. name is the libvirt name: on
// TrueNAS the display name is one virsh does not know, so it never appears in
// a tag.
func (s *Service) vmIdentity(name string) entryIdentity {
	ownID := ""
	tg, err := s.store.GetVMTargetByName(name)
	if err == nil {
		ownID = tg.ID
	}
	return withRowReadErr(s.aliasedIdentity("vm", "vm:", name, ownID), err)
}

// withRowReadErr marks id partial when reading its row failed for any reason
// other than there being no row, since the aliases were then never read.
func withRowReadErr(id entryIdentity, err error) entryIdentity {
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		id.readErr = errors.Join(id.readErr, err)
	}
	return id
}

// aliasedIdentity reads targetID's aliases with their link times ("" for a
// name with no row: no aliases). A failed read leaves the entry with its own
// tag alone: its pre-rename history is hidden until a read succeeds, nothing
// is claimed that is not provably its own, and readErr records the failure.
func (s *Service) aliasedIdentity(domain, prefix, name, targetID string) entryIdentity {
	id := tagIdentity(prefix + name)
	id.ceded, id.readErr = s.cededClaimOn(domain, prefix, name, targetID)
	if targetID == "" {
		return id
	}
	aliases, err := s.store.TargetAliases(domain, targetID)
	if err != nil {
		log.Printf("api: %s aliases for %q: %v", domain, name, err) //nolint:gosec // G706: domain is a fixed literal, name %q-quoted
		id.readErr = errors.Join(id.readErr, err)
		return id
	}
	for _, a := range aliases {
		id.aliases = append(id.aliases, newAliasClaim(prefix, a))
	}
	return id
}

// cededClaimOn returns the alias another entry holds on name, if any: a
// machine that took an old name up again must not own the renamed entry's
// snapshots from before the link. An alias on the entry's own current name
// cedes nothing. A failed read cannot rule another entry out, so it cedes the
// whole name until a read succeeds, and the error comes back with it.
func (s *Service) cededClaimOn(domain, prefix, name, targetID string) (*cededClaim, error) {
	a, err := s.store.AliasByOldName(domain, name)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, nil
	case err != nil:
		log.Printf("api: %s alias on %q: %v; none of its snapshots count as its own until this reads", domain, name, err) //nolint:gosec // G706: domain is a fixed literal, name %q-quoted
		return &cededClaim{aliasClaim: aliasClaim{tag: prefix + name}, unknown: true}, err
	case a.TargetID == targetID:
		return nil, nil
	}
	c := &cededClaim{aliasClaim: newAliasClaim(prefix, a)}
	if owner, oErr := s.entryNameByID(domain, a.TargetID); oErr == nil {
		c.owner = prefix + owner
	}
	return c, nil
}

// entryNameByID is the current name of the container or VM row id.
func (s *Service) entryNameByID(domain, id string) (string, error) {
	if domain == "vm" {
		tg, err := s.store.GetVMTargetByID(id)
		return tg.Name, err
	}
	tg, err := s.store.GetTargetByID(id)
	return tg.ContainerName, err
}

// entryIDByName is the id of the container or VM row on name.
func (s *Service) entryIDByName(domain, name string) (string, error) {
	if domain == "vm" {
		tg, err := s.store.GetVMTargetByName(name)
		return tg.ID, err
	}
	tg, err := s.store.GetTargetByContainer(name)
	return tg.ID, err
}

// snapshotsForTag lists an explicit repo (no settings resolution) and returns
// the snapshots carrying tag, oldest first. It reads one literal tag, not an
// entry's history: for the files and config domains, the zvol per-disk tags,
// and the checks that ask about one name's own snapshots. An entry's history
// is read through snapshotsOwnedBy.
func (s *Service) snapshotsForTag(ctx context.Context, repo string, mode restic.Mode, tag string) ([]restic.Snapshot, error) {
	return s.snapshotsForTags(ctx, repo, mode, []string{tag})
}

// snapshotsOwnedBy lists repo once and keeps the snapshots ids own: those
// under an identity's current tag that no other entry's alias claims, plus
// each alias's from before that alias was linked. Every reader of an entry's
// history goes through here, so neither a renamed entry nor a machine that
// took its old name up again can reach the other's snapshots. A container is
// passed both of its identities where its dumps count as its backups.
func (s *Service) snapshotsOwnedBy(ctx context.Context, repo string, mode restic.Mode, ids ...entryIdentity) ([]restic.Snapshot, error) {
	var tags []string
	for _, id := range ids {
		tags = append(tags, id.listTags()...)
	}
	listed, err := s.snapshotsForTags(ctx, repo, mode, tags)
	if err != nil {
		return nil, err
	}
	return ownedByAny(listed, ids...), nil
}

// snapshotsForTags is snapshotsForTag for several tags: a snapshot is included
// if it carries any of them. It applies no ownership rule; snapshotsOwnedBy
// narrows it to what an entry may claim, and retention reads it unfiltered. A
// missing local repo is "no snapshots yet", not an error, unless the repo was
// established before (share not mounted, #55). Remote repos skip that local
// check (see localRepoMissing).
func (s *Service) snapshotsForTags(ctx context.Context, repo string, mode restic.Mode, tags []string) ([]restic.Snapshot, error) {
	if localRepoMissing(repo) {
		// #55 vs #120: only surface "not mounted" when the backing store is truly
		// absent. If the destination IS mounted, this is a fresh/phantom repo on a
		// healthy disk, so report an empty list (EnsureRepo re-establishes on write).
		if s.repoEstablished(repo) && !s.destinationMounted(repo) {
			return nil, ErrBackupPathNotMounted // #55: backing store not mounted
		}
		return nil, nil
	}
	all, err := s.listSnapshots(ctx, repo, mode)
	if err != nil {
		return nil, err
	}
	wanted := make(map[string]bool, len(tags))
	for _, t := range tags {
		wanted[t] = true
	}
	out := make([]restic.Snapshot, 0, len(all))
	for _, snap := range all {
		for _, t := range snap.Tags {
			if wanted[t] {
				out = append(out, snap)
				break
			}
		}
	}
	return out, nil
}

// ListSnapshotFiles lists the files in a container snapshot, for file-level
// restore. snapshotID must be valid hex.
func (s *Service) ListSnapshotFiles(ctx context.Context, name, snapshotID, source string) ([]restic.FileEntry, error) {
	if !backup.ValidSnapshotID(snapshotID) {
		return nil, backup.ErrInvalidSnapshotID
	}
	// Scope to the named container: the snapshot must be one of ITS snapshots, so
	// one container's file tree can't be listed through another's route.
	snaps, err := s.Snapshots(ctx, name, source)
	if err != nil {
		return nil, err
	}
	found := false
	for _, sn := range snaps {
		if sn.ID == snapshotID || strings.HasPrefix(sn.ID, snapshotID) {
			found = true
			break
		}
	}
	if !found {
		return nil, notInListing{snapshotID, "container"}
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, fmt.Errorf("read settings: %w", err)
	}
	repo, err := s.containerRepoForName(settings, name, source)
	if err != nil {
		return nil, err
	}
	return s.lsSelfHeal(ctx, repo, snapshotID, s.repoModeFor(settings, "containers", source, repo))
}

// RestoreContainerFiles restores one or more files/dirs from a container
// snapshot. With targetSubPath empty the selected paths are written back to their
// ORIGINAL locations (in-place, restic target "/"); with a non-empty
// targetSubPath the selection is extracted into an ALTERNATE folder under the host
// mount (non-destructive, same containment as RestoreContainerToPath). It returns
// the resolved absolute target folder for the alternate-folder case, or "" for an
// in-place restore.
//
// SEC: confirm-gated; the snapshot id passes the strict hex guard
// (backup.ValidSnapshotID) and must belong to the named container (tag-scoped via
// Snapshots, like RestoreContainerToPath) so one container's data can't be
// extracted through another's route; every selected path is path.Cleaned and must
// sit within the host mount (paths.Within) — defense-in-depth so a restore can
// never read/write outside the backup mount; and the alternate target is resolved
// with paths.Resolve and created (EnsureDir) only after containment passes.
func (s *Service) RestoreContainerFiles(ctx context.Context, name, source, snapshotID string, filePaths []string, targetSubPath string, confirm bool) (string, error) {
	plan, err := s.prepareRestoreFiles(ctx, name, source, snapshotID, filePaths, targetSubPath, confirm)
	if err != nil {
		return "", err
	}
	if _, err := s.restoreFilesWithContainerDown(ctx, name, plan); err != nil {
		return "", err
	}
	return plan.resolved, nil
}

// filesRestorePlan carries everything prepareRestoreFiles validated and
// resolved so the restic loop can run detached from the request that asked for
// it (StartRestoreFiles) while the sync path keeps identical behaviour.
type filesRestorePlan struct {
	repo       string
	mode       restic.Mode
	snapshotID string
	paths      []string // cleaned selection, containment-validated for in-place
	target     string   // restic --target: "/" = in place, else the resolved folder
	resolved   string   // the resolved alternate folder ("" = in-place)
}

// prepareRestoreFiles performs ALL of a file-level restore's validation and
// resolution synchronously (see the SEC notes on RestoreContainerFiles) — so a
// bad request fails immediately with a clear error — and creates the alternate
// target folder once containment passes.
func (s *Service) prepareRestoreFiles(ctx context.Context, name, source, snapshotID string, filePaths []string, targetSubPath string, confirm bool) (filesRestorePlan, error) {
	if !confirm {
		return filesRestorePlan{}, backup.ErrNotConfirmed
	}
	if !validResourceName(name) {
		return filesRestorePlan{}, errors.New("invalid container name")
	}
	if !validItemSource(source) {
		return filesRestorePlan{}, errInvalidItemSource
	}
	if !backup.ValidSnapshotID(snapshotID) {
		return filesRestorePlan{}, backup.ErrInvalidSnapshotID
	}
	if len(filePaths) == 0 {
		return filesRestorePlan{}, errors.New("no files selected")
	}

	// Clean each selected path once, so the path we validate is the path we run.
	cleaned := make([]string, 0, len(filePaths))
	for _, p := range filePaths {
		cleaned = append(cleaned, path.Clean(p))
	}

	// Scope to the named container: the snapshot must be one of ITS snapshots
	// (same access-control check as RestoreContainerToPath).
	snaps, err := s.Snapshots(ctx, name, source)
	if err != nil {
		return filesRestorePlan{}, err
	}
	if !snapshotBelongs(snaps, snapshotID) {
		return filesRestorePlan{}, notInListing{snapshotID, "container"}
	}

	// Resolve the destination. Empty targetSubPath → in-place (restic target "/",
	// which writes each included path back to its absolute location). Otherwise
	// resolve the alternate folder under the host mount (shared containment helper)
	// and create it only after containment passes.
	target := "/"
	resolved := ""
	if sub := strings.TrimSpace(targetSubPath); sub != "" {
		t, err := paths.ResolveForWrite(s.cfg.HostMountRoot, sub)
		if err != nil {
			return filesRestorePlan{}, errors.New("invalid target folder: must be a relative subpath under the host mount")
		}
		if err := s.guardRestoreFolder(t); err != nil {
			return filesRestorePlan{}, err
		}
		if !isPlanOnly(ctx) {
			if err := makeRestoreFolder(ctx, t, paths.EnsureDir); err != nil {
				return filesRestorePlan{}, fmt.Errorf("create target folder: %w", err)
			}
		}
		target = t
		resolved = t
	} else {
		// In place writes each path back to its absolute location, so every path
		// must sit within the host mount (defense-in-depth). Validate all up front
		// so one bad entry fails the whole batch before anything is written. For an
		// alternate folder this is unnecessary: restic writes under --target, which
		// paths.Resolve already contained above.
		for _, c := range cleaned {
			if !paths.Within(s.cfg.HostMountRoot, c) {
				return filesRestorePlan{}, errors.New("restore file: path is outside the backup mount")
			}
		}
		if err := s.refuseLinkOutOfMount(cleaned); err != nil {
			return filesRestorePlan{}, err
		}
		if err := s.guardInPlaceRestore(cleaned); err != nil {
			return filesRestorePlan{}, err
		}
		if self := s.selfContainerName(ctx); self != "" && self == name {
			return filesRestorePlan{}, destinationRefusal("BombVault cannot stop itself to write into its own folders. Restore into a folder instead")
		}
	}

	settings, err := s.store.GetSettings()
	if err != nil {
		return filesRestorePlan{}, fmt.Errorf("read settings: %w", err)
	}
	repo, err := s.containerRepoForName(settings, name, source)
	if err != nil {
		return filesRestorePlan{}, err
	}
	return filesRestorePlan{
		repo:       repo,
		mode:       s.repoModeFor(settings, "containers", source, repo),
		snapshotID: snapshotID,
		paths:      cleaned,
		target:     target,
		resolved:   resolved,
	}, nil
}

// runRestoreFiles restores each selected path of an already-validated plan.
// This is intentionally not atomic — restic writes per path — so if one fails
// mid-batch, the error names how many already went through and which path
// stopped it, instead of a bare failure that hides that earlier paths were
// already restored.
func (s *Service) runRestoreFiles(ctx context.Context, plan filesRestorePlan) error {
	// Hold the domain repo lock for the restic work: scheduled backups bypass
	// batchActive by design and the domain lock is the layer they DO respect
	// (see executeRestore).
	unlock := s.lockDomainFor("containers", "restore")
	defer unlock()
	picked := pickedSteps(plan.paths, plan.resolved == "")
	for i, c := range plan.paths {
		if err := s.restorePicked(ctx, plan.repo, plan.snapshotID, picked[i], plan.target, plan.mode); err != nil {
			if len(plan.paths) > 1 {
				return fmt.Errorf("restored %d of %d files, then failed on %q: %w", i, len(plan.paths), c, err)
			}
			return err
		}
	}
	return nil
}

// StartRestoreFiles launches a file-level restore in a background goroutine and
// returns immediately (see StartRestore for why). ALL validation runs
// synchronously (a bad request fails right away, no goroutine); the resolved
// alternate target folder ("" for in-place) is returned in the ack so the UI
// can show it. The detached run publishes "container:<name>" progress (phase
// "restore") and records a run (kind "restore") so the outcome — including the
// real restic error text — lands in the run history.
//
// Shares batchActive with backups and the other restores; returns
// ("", false, nil) when one is already running.
func (s *Service) StartRestoreFiles(ctx context.Context, name, source, snapshotID string, filePaths []string, targetSubPath string, confirm bool, opts RestoreOptions) (string, bool, error) {
	if !s.batchActive.CompareAndSwap(false, true) {
		return "", false, nil
	}
	plan, err := s.prepareRestoreFiles(ctx, name, source, snapshotID, filePaths, targetSubPath, confirm)
	if err != nil {
		s.batchActive.Store(false)
		return "", false, err
	}
	bctx := context.WithoutCancel(ctx)
	rkey := "container:" + name // the exact progBegin key this restore publishes under
	go func() {
		// runID is declared here (before recoverOperation is deferred) rather than
		// with := at its assignment below, so the onPanic closure — which can only
		// run AFTER that assignment, since a panic before it means beginRestoreRun
		// never got called and no run needs closing — sees whatever value it holds
		// at panic time instead of failing to compile (runID would otherwise not
		// exist yet at this point in the function).
		var runID string
		defer s.recoverOperation("restore files: "+name, nil, func(msg string) {
			s.finishRestoreRun(runID, "", errors.New(msg))
		})
		defer s.batchActive.Store(false)
		tctx, tcancel := context.WithTimeout(bctx, restoreTimeout)
		defer tcancel()
		rctx, cancel := context.WithCancel(tctx)
		defer cancel()
		s.registerCancel(rkey, cancel)
		defer s.unregisterCancel(rkey)
		if opts.BackupFirst && plan.resolved == "" {
			if tg, tErr := s.store.GetTargetByContainer(name); tErr == nil {
				err := s.backupBeforeRestore(rctx, rkey, tg.ID, plan.snapshotID, func(ctx context.Context) error {
					return s.saveContainerState(ctx, name, plan.paths)
				})
				if err != nil {
					log.Printf("api: restore files: %q failed: %v", name, err) //nolint:gosec // G706: name is %q-quoted
					return
				}
			}
		}
		runID = s.beginRestoreRun(name)
		pctx, startedAt := s.progBegin(rctx, rkey, "restore")
		notBack, rerr := s.restoreFilesWithContainerDown(pctx, name, plan)
		s.progEnd(rkey, "restore", rerr == nil, startedAt)
		if notBack {
			s.finishRestoreRunWarn(runID, plan.snapshotID, store.NoteContainersNotBack+": "+name)
		} else {
			s.finishRestoreRun(runID, plan.snapshotID, rerr)
		}
		if rerr != nil {
			log.Printf("api: restore files: %q failed: %v", name, rerr) //nolint:gosec // G706: name is %q-quoted
		}
	}()
	return plan.resolved, true, nil
}

// restoreFilesWithContainerDown restores the picks of plan. In place a running
// container is stopped first, because restic writing into its folder corrupts
// what the app holds open, and started again afterwards. A restore that fails
// leaves it stopped on what may be partly written, as a whole restore does, and
// one that could not stop it has written nothing. notBack says the container did
// not start again after the files arrived.
func (s *Service) restoreFilesWithContainerDown(ctx context.Context, name string, plan filesRestorePlan) (notBack bool, err error) {
	if plan.resolved != "" {
		return false, s.runRestoreFiles(ctx, plan)
	}
	in, err := s.docker.Inspect(ctx, name)
	switch {
	case dockercli.IsNotFound(err):
		return false, s.runRestoreFiles(ctx, plan)
	case err != nil:
		return false, fmt.Errorf("inspect %s: %w", name, err)
	case !in.Running:
		return false, s.runRestoreFiles(ctx, plan)
	}
	if err := s.docker.Stop(ctx, name, restoreStopTimeout); err != nil {
		s.startStoppedAgain(ctx, []string{name})
		return false, fmt.Errorf("nothing was restored: stop %s: %w", name, err)
	}
	if err := s.runRestoreFiles(ctx, plan); err != nil {
		return false, fmt.Errorf("%s: %w", store.ReasonRestoreFilesHalfDone, err)
	}
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), restoreRestartTimeout)
	defer cancel()
	if err := s.docker.Start(cctx, name); err != nil {
		log.Printf("api: restore files: start %q again: %v", name, err) //nolint:gosec // G706: name is %q-quoted
		return true, nil
	}
	return false, nil
}

// beginRestoreRun best-effort records the start of a service-layer restore run
// (kind "restore") against the container's target row, so the outcome shows up
// in the run history like the orchestrated in-place restore does. Returns ""
// when recording is impossible (no target row / store error) — the restore
// itself must never be blocked by bookkeeping.
func (s *Service) beginRestoreRun(name string) string {
	tg, err := s.store.GetTargetByContainer(name)
	if err != nil {
		log.Printf("api: restore: no target row for %q — outcome won't appear in the run history: %v", name, err) //nolint:gosec // G706: name is %q-quoted
		return ""
	}
	return s.beginRestoreRunForTarget(tg.ID)
}

// beginRestoreRunForTarget is beginRestoreRun for an already-resolved
// runs.target_id (a container target's ID, or a file set's stable id — the
// files domain records its restores against file_sets.id directly), so every
// per-item domain shares one restore-bookkeeping path. Returns "" when
// recording fails (store error) — the restore itself must never be blocked by
// bookkeeping.
func (s *Service) beginRestoreRunForTarget(targetID string) string {
	// No ctx reaches this function — a restore run is never part of a
	// "Backup Everything" pass's group-stamped children (see runGroupKey's
	// doc comment), so context.Background() is a genuine no-op here.
	runID, err := runsAdapter{st: s.store, ctx: context.Background()}.Start(targetID, "restore")
	if err != nil {
		log.Printf("api: restore: record run start for target %q failed: %v", targetID, err) //nolint:gosec // G706: targetID is %q-quoted
		return ""
	}
	return runID
}

// finishRestoreRun closes a run opened by beginRestoreRun with the terminal
// status + the (truncated) error text. A "" runID (recording was skipped) is a
// no-op; a finish failure is logged, never surfaced (best-effort bookkeeping).
func (s *Service) finishRestoreRun(runID, snapshotID string, rerr error) {
	if runID == "" {
		return
	}
	// No ctx reaches this function — same as beginRestoreRunForTarget above, a
	// restore run is never part of a "Backup Everything" pass's group-stamped
	// children (see runGroupKey's doc comment), so context.Background() is a
	// genuine no-op in every branch below.
	var err error
	switch {
	case rerr == nil:
		err = runsAdapter{st: s.store, ctx: context.Background()}.Finish(runID, "success", backup.Summary{SnapshotID: snapshotID}, "")
	case errors.Is(rerr, context.Canceled):
		// A user cancel is an intentional, recorded outcome — NOT a failure: record
		// it as "cancelled" and fire no failure alert (restores have no failure
		// notifier today; the terminal progEnd already fired to clear the bar).
		reason := "cancelled by user"
		if strings.HasPrefix(rerr.Error(), store.ReasonRestoreFilesHalfDone) {
			reason = truncateRunErr(rerr)
		}
		err = runsAdapter{st: s.store, ctx: context.Background()}.Finish(runID, "cancelled", backup.Summary{}, reason)
	default:
		err = runsAdapter{st: s.store, ctx: context.Background()}.Finish(runID, "failed", backup.Summary{}, truncateRunErr(rerr))
	}
	if err != nil {
		log.Printf("api: restore: record run finish failed: %v", err)
	}
}

// finishRestoreRunWarn closes a restore run as SUCCESS but records warn in the
// run's error column — used when restic extracted all data yet could not set
// ownership/metadata on the target (see restic.ErrRestoreMetadataOnly). The run
// counts as a success everywhere (health, retention gates); the message just tells
// the operator the original ownership could not be reproduced on the share.
func (s *Service) finishRestoreRunWarn(runID, snapshotID, warn string) {
	if runID == "" {
		return
	}
	// No ctx reaches this function — same as beginRestoreRunForTarget above, a
	// restore run is never part of a "Backup Everything" pass's group-stamped
	// children (see runGroupKey's doc comment), so context.Background() is a
	// genuine no-op here.
	err := runsAdapter{st: s.store, ctx: context.Background()}.Finish(runID, "success", backup.Summary{SnapshotID: snapshotID}, warn)
	if err != nil {
		log.Printf("api: restore: record run finish (warning) failed: %v", err)
	}
}

// concludeFileSetRestore ends a file-set restore (settings-driven or foreign): it
// drives the terminal progress event AND the run record, DOWNGRADING a
// metadata-only restic failure (all data present, only ownership/metadata could
// not be set on a /mnt/user FUSE share — restic.ErrRestoreMetadataOnly) to a
// success-with-warning instead of a hard failure. Genuine failures (missing
// snapshot, no space, unreachable repo) and user cancels are recorded as-is. It
// returns the EFFECTIVE error (nil for the metadata-only case) so the caller can
// log/propagate only a real failure. startedAt must be the value the matching
// progBegin returned, so the terminal event it emits carries it too (see
// progEnd's doc comment).
func (s *Service) concludeFileSetRestore(runID, rkey, snapshotID string, rerr error, startedAt int64) error {
	if errors.Is(rerr, restic.ErrRestoreMetadataOnly) {
		s.progEnd(rkey, "restore", true, startedAt)
		s.finishRestoreRunWarn(runID, snapshotID, restic.RestoreMetadataWarning)
		return nil
	}
	s.progEnd(rkey, "restore", rerr == nil, startedAt)
	s.finishRestoreRun(runID, snapshotID, rerr)
	return rerr
}

// truncateRunErr scrubs and bounds an error message so it fits the
// runs.error column (mirrors the orchestrator's truncateErr).
//
// This applies scrubSecrets to every error EXCEPT the sentinel types
// scrubBypassMessage (handlers.go) already carves out for scrubError — those
// pass through completely unscrubbed instead, for the identical reason
// scrubError itself bypasses them: the path-shaped content in their message
// (a host:port conflict list, a ZFS dataset name, /boot vs /host/boot, …) IS
// the actionable content, not a leak. Every other error is scrubbed
// unconditionally, not just restic-originated ones. The restic adapter's own
// lastReason already scrubs before this ever sees the message, so for those
// callers scrubSecrets runs a harmless second time on already-clean text
// (scrubbing an already-scrubbed string is a no-op). But not every caller of
// this function goes through restic first: tamper.go's tamperProbe can
// surface a raw url.Parse error — url.Error's Error() embeds the full,
// UNPARSED input URL verbatim, credentials and all — when a repo's URL fails
// to parse into an *http.Request, and primary_remote.go's
// RunPrimaryTamperTest hits the exact same code path for a domain's remote
// PRIMARY. Truncating without scrubbing FIRST let that raw URL (with any
// embedded "user:pass@") reach runs.error verbatim, and from there the UI
// (handleRuns embeds store.Run directly), the weekly digest (digest.go reads
// run.Error and forwards it to every notification channel), and the widget
// feed (widget.go's truncateWidgetError only limits length) all displayed or
// forwarded it unscrubbed. Scrubbing HERE, at the one function that writes
// runs.error, protects all three downstream readers at once and doesn't rely
// on finding every current AND FUTURE non-restic call site individually.
//
// The sentinels scrubError lets through are checked first, so a message reads
// the same in the run history as in the response that refused it.
func truncateRunErr(err error) string {
	if err == nil {
		return ""
	}
	// The page translates the reason by its exact text, which a wrap would hide.
	if errors.Is(err, errOwnData) {
		return store.ReasonOwnData
	}
	msg := err.Error()
	if bypass, ok := scrubBypassMessage(err); ok {
		// An import bounds its own cause, and its folder paths must stay whole.
		if errors.Is(err, errDBImportFolders) {
			return bypass
		}
		msg = bypass
	} else {
		msg = scrubSecrets(msg)
	}
	const max = 500
	if len(msg) > max {
		return msg[:max]
	}
	return msg
}

// RestoreContainerToPath extracts a whole container snapshot into an ALTERNATE
// folder under the host mount (non-destructive — the live container is never
// touched). Unlike Restore, it stops/removes/recreates nothing: it is for
// inspecting, cloning or migrating a snapshot's data. It returns the resolved
// absolute target path (container-visible, under the host mount root); the
// handler scrubs it for the UI.
//
// SEC: the snapshot id is the strict hex guard (backup.ValidSnapshotID, the same
// guard the file/in-place restores use), the snapshot must belong to the named
// container (tag-scoped via Snapshots, like ListSnapshotFiles), and the target is
// resolved with paths.Resolve(HostMountRoot, targetSubPath) — the SAME
// containment helper SetBackupPaths/handleBrowse use, which path.Cleans and
// rejects absolute/`..` escapes. The directory is created (MkdirAll) only AFTER
// containment passes.
func (s *Service) RestoreContainerToPath(ctx context.Context, name, source, snapshotID, targetSubPath string) (string, error) {
	plan, err := s.prepareRestoreToPath(ctx, name, source, snapshotID, targetSubPath)
	if err != nil {
		return "", err
	}
	if err := s.runRestoreToPath(ctx, plan); err != nil {
		return "", err
	}
	return plan.target, nil
}

// toPathRestorePlan carries everything prepareRestoreToPath validated and
// resolved so the restic extraction can run detached from the request that
// asked for it (StartRestoreToPath) while the sync path keeps identical
// behaviour.
type toPathRestorePlan struct {
	repo       string
	mode       restic.Mode
	snapshotID string
	target     string // resolved absolute target folder (under the host mount)
}

// prepareRestoreToPath performs ALL of a to-folder restore's validation and
// resolution synchronously (see the SEC notes on RestoreContainerToPath) — so a
// bad request fails immediately with a clear error — and creates the target
// folder once containment passes.
func (s *Service) prepareRestoreToPath(ctx context.Context, name, source, snapshotID, targetSubPath string) (toPathRestorePlan, error) {
	if !validResourceName(name) {
		return toPathRestorePlan{}, errors.New("invalid container name")
	}
	if !validItemSource(source) {
		return toPathRestorePlan{}, errInvalidItemSource
	}
	if !backup.ValidSnapshotID(snapshotID) {
		return toPathRestorePlan{}, backup.ErrInvalidSnapshotID
	}

	// Resolve the target against the host mount root with the shared containment
	// helper: it path.Cleans the input and rejects an absolute path or any "../"
	// that would escape the mount. The result is guaranteed to sit under the mount.
	target, err := paths.ResolveForWrite(s.cfg.HostMountRoot, targetSubPath)
	if err != nil {
		// paths.Resolve returns ErrTraversal/ErrAbsoluteSub — neither leaks a host
		// path; keep the message generic (defense-in-depth, mirrors handleBrowse).
		return toPathRestorePlan{}, errors.New("invalid target folder: must be a relative subpath under the host mount")
	}
	if err := s.guardRestoreFolder(target); err != nil {
		return toPathRestorePlan{}, err
	}

	// Scope to the named container: the snapshot must be one of ITS snapshots, so
	// one container's data can't be extracted through another's route (same
	// access-control check as ListSnapshotFiles).
	snaps, err := s.Snapshots(ctx, name, source)
	if err != nil {
		return toPathRestorePlan{}, err
	}
	if !snapshotBelongs(snaps, snapshotID) {
		return toPathRestorePlan{}, notInListing{snapshotID, "container"}
	}

	settings, err := s.store.GetSettings()
	if err != nil {
		return toPathRestorePlan{}, fmt.Errorf("read settings: %w", err)
	}
	repo, err := s.containerRepoForName(settings, name, source)
	if err != nil {
		return toPathRestorePlan{}, err
	}

	// Create the target dir ONLY after containment passed.
	if !isPlanOnly(ctx) {
		if err := makeRestoreFolder(ctx, target, paths.EnsureDir); err != nil {
			return toPathRestorePlan{}, fmt.Errorf("create target folder: %w", err)
		}
	}
	return toPathRestorePlan{
		repo:       repo,
		mode:       s.repoModeFor(settings, "containers", source, repo),
		snapshotID: snapshotID,
		target:     target,
	}, nil
}

// runRestoreToPath restores the WHOLE snapshot tree of an already-validated
// plan into the target dir: restic restore --target <dir> --include /
// (everything). Reuses the existing restore-to-target engine method; "/"
// includes all paths in the snapshot.
func (s *Service) runRestoreToPath(ctx context.Context, plan toPathRestorePlan) error {
	// Hold the domain repo lock for the restic work: scheduled backups bypass
	// batchActive by design and the domain lock is the layer they DO respect
	// (see executeRestore).
	unlock := s.lockDomainFor("containers", "restore")
	defer unlock()
	return s.engine.RestoreInclude(ctx, plan.repo, plan.snapshotID, "/", plan.target, plan.mode)
}

// StartRestoreToPath launches a whole-snapshot extraction into an alternate
// folder in a background goroutine and returns immediately (see StartRestore
// for why — this is THE flow that died on multi-hour restores, issue #24). ALL
// validation runs synchronously (a bad request fails right away, no goroutine);
// the resolved target folder is returned in the ack so the UI can show it. The
// detached run publishes "container:<name>" progress (phase "restore") and
// records a run (kind "restore") so the outcome — including the real restic
// error text — lands in the run history.
//
// Shares batchActive with backups and the other restores; returns
// ("", false, nil) when one is already running.
func (s *Service) StartRestoreToPath(ctx context.Context, name, source, snapshotID, targetSubPath string) (string, bool, error) {
	if !s.batchActive.CompareAndSwap(false, true) {
		return "", false, nil
	}
	plan, err := s.prepareRestoreToPath(ctx, name, source, snapshotID, targetSubPath)
	if err != nil {
		s.batchActive.Store(false)
		return "", false, err
	}
	bctx := context.WithoutCancel(ctx)
	rkey := "container:" + name // the exact progBegin key this restore publishes under
	go func() {
		var runID string // see StartRestoreFiles's identical goroutine for why this is declared here
		defer s.recoverOperation("restore to path: "+name, nil, func(msg string) {
			s.finishRestoreRun(runID, "", errors.New(msg))
		})
		defer s.batchActive.Store(false)
		tctx, tcancel := context.WithTimeout(bctx, restoreTimeout)
		defer tcancel()
		rctx, cancel := context.WithCancel(tctx)
		defer cancel()
		s.registerCancel(rkey, cancel)
		defer s.unregisterCancel(rkey)
		runID = s.beginRestoreRun(name)
		pctx, startedAt := s.progBegin(rctx, rkey, "restore")
		rerr := s.runRestoreToPath(pctx, plan)
		s.progEnd(rkey, "restore", rerr == nil, startedAt)
		s.finishRestoreRun(runID, plan.snapshotID, rerr)
		if rerr != nil {
			log.Printf("api: restore to folder: %q failed: %v", name, rerr) //nolint:gosec // G706: name is %q-quoted
		}
	}()
	return plan.target, true, nil
}

// snapshotBelongs reports whether id (exact or unique prefix) is present in the
// already-tag-scoped snapshot list — the access-control check shared by the
// diff/tag/restore-to-path routes.
func snapshotBelongs(snaps []restic.Snapshot, id string) bool {
	for _, sn := range snaps {
		if sn.ID == id || strings.HasPrefix(sn.ID, id) {
			return true
		}
	}
	return false
}

// chosenSnapshot returns the snapshot in snaps matching id (exact or
// unambiguous prefix, like snapshotBelongs/snapshotSubtree), or nil when there
// is no match. It is how the RESTORE-01 mapping gets at the chosen snapshot's
// full recorded Paths — the mapping source of truth for which selectors are
// valid in THIS snapshot (a recompute from the stored list would miss after the
// selection changed).
func chosenSnapshot(snaps []restic.Snapshot, id string) *restic.Snapshot {
	for i := range snaps {
		if snaps[i].ID == id || strings.HasPrefix(snaps[i].ID, id) {
			return &snaps[i]
		}
	}
	return nil
}

// snapshotRestoreRoot returns the single tree node that covers EVERY path the
// snapshot in snaps (matched by id, exact or unambiguous prefix, like
// snapshotBelongs) recorded: their deepest common ancestor. It is the subtree a
// to-folder restore extracts (<id>:<subtree>) - read from the SNAPSHOT so it
// stays valid even when HostMountRoot changed since the backup (a recompute
// from the set's path would then miss). "" means there is no match, the
// snapshot recorded no path, or the paths share no ancestor below "/" - all
// three fall back to a whole-tree restore at the call site.
//
// This used to return Paths[0] and nothing else, which silently dropped every
// other recorded root of a multi-root snapshot: the restore reported success
// with half the data missing. Multi-root snapshots are the normal shape here
// since the file-set backup started compiling one positional per selected root
// (fileSetPositionals -> FileSetBackupDeps.SourcePaths).
//
// Restoring the common ancestor does NOT widen anything, and that is the whole
// reason it is safe: a snapshot tree contains only what was backed up, so the
// ancestor node holds exactly the recorded roots and nothing beside them.
// Measured against real restic (0.17, in the shipped image): a snapshot
// recording docs/keep-a and docs/keep-b, restored as <id>:docs, produced
// keep-a and keep-b and left the never-backed-up sibling docs/nie-gesichert
// absent. TestRestoreCommonAncestorOfRecordedRoots in internal/restic pins it.
//
// A ZFS member snapshot is the one shape this does not fit: it was taken inside
// a snapshot directory on ".", so the path it recorded names that run's
// snapshot and its tree root is the dataset root. The ZFS restore selects "/"
// and never asks here.
func snapshotRestoreRoot(snaps []restic.Snapshot, id string) string {
	for _, sn := range snaps {
		if sn.ID == id || strings.HasPrefix(sn.ID, id) {
			return commonAncestor(sn.Paths)
		}
	}
	return ""
}

// commonAncestor returns the deepest path that is at or above every one of
// paths, or "" when there is none below the filesystem root (an empty list, or
// roots on different top-level branches). Segment-aligned, so /a never counts
// as an ancestor of /ab - the same rule as isStrictDescendant and
// internal/paths.Resolve.
// It TRIMS the first path down rather than rebuilding one from segments: a
// recorded path is a selector that has to reach restic unchanged, and a rebuild
// normalises whatever the original looked like (the dev box's own snapshots
// carry a drive letter and mixed separators, and a rebuild prefixed them with a
// "/" that made every containment check miss).
func commonAncestor(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	if len(paths) == 1 {
		// The single-root case is every pre-existing snapshot shape: hand back
		// exactly what was recorded, byte for byte.
		return paths[0]
	}
	covers := func(a string) bool {
		for _, p := range paths {
			if q := path.Clean(p); q != a && !isStrictDescendant(q, a) {
				return false
			}
		}
		return true
	}
	cand := path.Clean(paths[0])
	for {
		if covers(cand) {
			return cand
		}
		parent := path.Dir(cand)
		// Reaching the filesystem root means the roots live on different
		// branches: there is no single node to extract, so the caller falls back
		// to a whole-tree restore rather than emitting a "<id>:/" selector.
		if parent == cand || parent == "." || parent == "/" {
			return ""
		}
		cand = parent
	}
}

// vmRunTag returns the "vmrun:<runID>" correlation tag (v8.0.0 VM
// service-layer integration, Task 1/2 — internal/backup/vm_orchestrator.go's
// VMBackupDeps.RunTag) carried by the snapshot in snaps matching id (exact or
// unambiguous prefix, like snapshotBelongs/snapshotSubtree above), or "" when
// there is no match, or the matching snapshot carries no such tag.
//
// A "" result is the PERMANENT restore fallback, not a transitional one:
// BackupVM only ever sets RunTag when the VM has zvol disks (a file-only VM's
// single snapshot is already unambiguously identified by its plain
// "vm:<name>" tag alone, so tagging it would just be permanent, purposeless
// noise — see BackupVM's own RunTag-setting comment, internal/api/service.go).
// So "" covers both a Run predating this tag's existence AND, forever
// afterwards, every file-only VM's backup — which is most VMs in production.
// Callers treat "" as "resolve via id alone", exactly how VM restore worked
// before Task 3 (v8.0.0 VM service-layer integration — restore resolution via
// the "vmrun:" tag group).
func vmRunTag(snaps []restic.Snapshot, id string) string {
	for _, sn := range snaps {
		if sn.ID != id && !strings.HasPrefix(sn.ID, id) {
			continue
		}
		for _, t := range sn.Tags {
			if strings.HasPrefix(t, "vmrun:") {
				return t
			}
		}
		return ""
	}
	return ""
}

// vmrunGroupSnapshot returns the snapshot in group (a vmRunTag-keyed
// snapshotsForTag listing) carrying tag EXACTLY — a zvol disk's own
// "vm:<name>:zvol:<dev>" identity tag (see VMBlockDisk.Dev's doc comment,
// internal/backup/vm_orchestrator.go) — or false when no member does.
func vmrunGroupSnapshot(group []restic.Snapshot, tag string) (restic.Snapshot, bool) {
	for _, sn := range group {
		for _, t := range sn.Tags {
			if t == tag {
				return sn, true
			}
		}
	}
	return restic.Snapshot{}, false
}

// reservedTagPrefixes are the prefixes BombVault writes itself. A hand-written
// tag carrying one would put the snapshot into an item's retention series, into
// a database dump listing, among the own backups of an app, or into the rename
// history that decides whose snapshots a name holds, which is why "add tag"
// refuses them.
var reservedTagPrefixes = []string{
	"container:", "vm:", "fileset:", "stack:", "vmrun:", "formerly:",
	dbDumpIdentityPrefix, "dbengine:", "dbimage:", "dbversion:", "dbname:", "bvrun:", "zfs:",
	appdataImportTagPrefix, "blocks-partial:", "bv:",
	appExportTagPrefix, appTagPrefix, appNameTagPrefix,
}

// reservedTags are the whole tags BombVault reads a meaning from: retention
// keeps an imported snapshot, and a VM restore reads the disk layout from the
// blocks tag. Setting or clearing one by hand would change what a snapshot is.
var reservedTags = []string{restic.ImportedTag, backup.BlocksTag, "live", "p1", "p2"}

// tagValueError reports why a string cannot be a restic tag. restic stores tags
// as a comma-separated list, so a comma would split one tag into two; control
// characters could corrupt argv or the snapshot metadata.
func tagValueError(tag string) error {
	if strings.ContainsRune(tag, ',') {
		return fmt.Errorf("invalid tag %q: tags cannot contain a comma", tag)
	}
	for _, r := range tag {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("invalid tag %q: tags cannot contain control characters", tag)
		}
	}
	return nil
}

// sanitizeTags trims each tag, drops empties, and rejects any tag restic cannot
// carry or BombVault reserves for itself. Returns an error naming the offending
// tag.
func sanitizeTags(in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	for _, raw := range in {
		tag := strings.TrimSpace(raw)
		if tag == "" {
			continue
		}
		if err := tagValueError(tag); err != nil {
			return nil, err
		}
		for _, prefix := range reservedTagPrefixes {
			if strings.HasPrefix(tag, prefix) {
				return nil, fmt.Errorf("invalid tag %q: this prefix is reserved for BombVault", tag)
			}
		}
		if slices.Contains(reservedTags, tag) {
			return nil, fmt.Errorf("invalid tag %q: this tag is reserved for BombVault", tag)
		}
		out = append(out, tag)
	}
	return out, nil
}

// DeleteBackups removes every backup of a container, its volume backups, its
// database dumps and the own backups of its apps alike. From the local source it also forgets the
// container's entry; from an off-site source it deletes at that target only and
// the entry stays.
//
// Forgetting the entry takes its aliases with it, so the pre-link part of an
// old name falls to whichever entry uses that name next. The user asked for
// these backups to go, so that is the answer they want.
func (s *Service) DeleteBackups(ctx context.Context, name, source string) error {
	if isEarlierSource(source) {
		return errEarlierDeleteAll
	}
	if isOffsiteSource(source) {
		if err := refuseDeleteWithPartialIdentity(name, s.containerIdentity(name)); err != nil {
			return err
		}
		_, err := s.forgetAtTarget(ctx, "containers", "container:"+name, source, taggedForItem, nil)
		return err
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}
	repo, err := s.containerRepoForName(settings, name, "local")
	if err != nil {
		return err
	}
	mode := s.repoModeFor(settings, "containers", "local", repo)

	// Serialize against a live backup on this repo: a container Backup holds the
	// domain lock for its whole run (potentially hours), so without this an
	// unlocked bulk delete could race a concurrent `restic forget --prune`
	// against the same repo files. Same guard DeleteBackupsVM/DeleteBackupsFileSet
	// already use. (No requireExistingRepo here, unlike those two: this must still
	// let a never-backed-up container's target row be cleaned up below.)
	// The append-only question, asked BEFORE the domain lock and before anything
	// at all is written. It cannot refuse outright - see below: a row with no
	// backups must stay clearable, which is why the refusal itself sits after the
	// listing - but everything on the way there used to run against a repository
	// the interface promises nothing on this box may delete from. The domain lock
	// (so a scheduled containers backup racing a call that can only be refused
	// got errDomainBusy), and a stale unlock, which REMOVES lock files and on a
	// local append-only folder actually succeeds. Lock files are not history, so
	// nothing was ever destroyed; a protected repository being written to on a
	// guaranteed-refused path is the defect.
	protection := s.primaryAppendOnly("containers", repo)
	if protection != appendOnlyNone {
		// A read, and it answers the only question left: is there anything in here
		// for the flag to protect? Both identities count, or a container that
		// exists only as dumps takes the lock and runs a forget that is refused
		// anyway.
		snaps, sErr := s.containerSnapshotsOf(ctx, name, "", s.containerIdentity(name), s.containerDumpIdentity(name), s.containerAppExportIdentity(name))
		if sErr != nil {
			return sErr
		}
		if len(snaps) > 0 {
			return appendOnlyRefusal(protection)
		}
	}

	unlock, ok := s.tryLockDomainFor("containers", "delete")
	if !ok {
		return s.busyErr("containers", errDomainBusy)
	}
	defer unlock()
	id := s.containerIdentity(name)
	dumps := s.containerDumpIdentity(name)
	apps := s.containerAppExportIdentity(name)
	if err := refuseDeleteWithPartialIdentity(name, id, dumps, apps); err != nil {
		return err
	}
	// The entry's former names keep its copy rule unless a container installed
	// under one follows its own.
	held, err := s.heldContainerNames(ctx)
	if err != nil {
		return fmt.Errorf("nothing was deleted: %w", err)
	}
	if protection == appendOnlyNone {
		s.unlockStale(ctx, repo, mode)
	}

	snaps, err := s.containerSnapshotsOf(ctx, name, "", id, dumps, apps)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(snaps))
	for _, snap := range snaps {
		ids = append(ids, snap.ID)
	}
	if len(ids) > 0 {
		// The append-only refusal, asked HERE rather than at the top because the
		// flag protects SNAPSHOTS and this function does two things: it forgets
		// them, and it removes the target row. With nothing to forget there is
		// nothing to protect, and refusing anyway left a container with no
		// backups at all stuck in the "not installed (backups only)" list, with
		// no way out but switching the whole repository's protection off - which
		// drops it for every other item sharing that repository.
		//
		// While an entry has backups, this is the only removal the not-installed
		// card offers (#232 added a row-only route, handleForgetContainer, for an
		// entry without any), which is what makes this the difference between an
		// inconvenience and a dead end.
		//
		// Asked AGAIN, not replayed. The check above runs outside the domain lock
		// and answers "is there anything to protect"; this one runs inside it and
		// answers "may this delete happen", and between the two an operator can
		// have turned the protection ON - which is exactly the moment they most
		// mean it. Reusing the earlier answer let that delete through, and a flag
		// that is honoured only if it was already set when the button was pressed
		// is not a protection.
		//
		// The reverse direction costs nothing: somebody who turns it OFF mid-flight
		// gets their delete refused once and presses again.
		if f := s.primaryAppendOnly("containers", repo); f != appendOnlyNone {
			return appendOnlyRefusal(f)
		}
		if err := s.engine.Forget(ctx, repo, ids, false, mode); err != nil {
			return fmt.Errorf("forget snapshots: %w", err)
		}
		s.pruneAfterDelete("containers", repo, mode)
	}

	// Remove the target row + its run history so the container disappears from
	// the "not installed" list once its backups are gone.
	if err := s.store.DeleteTarget(name, held); err != nil {
		return fmt.Errorf("delete target: %w", err)
	}
	return nil
}

// DeleteBackupsVM removes every backup of a VM. From the local source it also
// forgets the VM's entry; from an off-site source it deletes the snapshots the
// VM's backup list shows at that target and the entry stays. Its disk images
// live under their own tags and go through the window that shows them first.
// It is serialised against VM backups by the domain lock and clears stale locks
// first, so a leftover lock cannot fail it.
func (s *Service) DeleteBackupsVM(ctx context.Context, name, source string) error {
	if isEarlierSource(source) {
		return errEarlierDeleteAll
	}
	if isOffsiteSource(source) {
		if err := refuseDeleteWithPartialIdentity(name, s.vmIdentity(name)); err != nil {
			return err
		}
		_, err := s.forgetAtTarget(ctx, "vms", "vm:"+name, source, taggedForItem, nil)
		return err
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}
	// The VM's OWN repository (#204), not the domain's: deleting a VM's backups
	// has to reach the repository they were actually written to, or the call
	// succeeds against the domain repo and leaves the real snapshots behind.
	repo, err := s.vmRepoForName(settings, name, source)
	if err != nil {
		return err
	}
	// The same refusal applies when the local source is a remote primary flagged
	// append-only in its safety settings (#152). There is no separate off-site
	// copy in that shape, so this is the only thing between an on-box credential
	// and a Forget with prune against the sole backup.
	if f := s.primaryAppendOnly("vms", repo); f != appendOnlyNone {
		return appendOnlyRefusal(f)
	}
	if err := s.requireExistingRepo(repo, "no backups to delete yet"); err != nil {
		// A repository that was never created holds no backups, and nothing is
		// left to delete but the entry (#232). Refusing here left a not-installed
		// card whose one removal button could never succeed. snapshotsForTag tells
		// that case apart from an established repository whose share is not
		// mounted (#55), where every snapshot still exists and the entry is the
		// only thing pointing at them: that one is refused, the same answer
		// DeleteBackups gives for a container. And as this only removes the entry,
		// it keeps the entry of a VM still defined, like ForgetVMTarget.
		//
		// snapshotsForTag reads "could not tell whether it was established" as
		// "never", which is right for a list and wrong for a removal: the entry
		// could be all that points at a repository on an unmounted share. So that
		// answer is asked first and refused, the way reposThatExist words it.
		if s.repoEstablishmentOf(repo) == repoEstablishmentUnknown {
			return errors.New("this VM's repository is not reachable now, and whether it ever held backups could not be read, so its entry stays")
		}
		if _, sErr := s.snapshotsForTag(ctx, repo, s.repoModeFor(settings, "vms", source, repo), "vm:"+name); sErr != nil {
			return sErr
		}
		installed, lErr := s.installedVMs(ctx, settings)
		if lErr != nil {
			return fmt.Errorf("%q keeps its entry until the VMs on the host can be listed: %w", name, lErr)
		}
		if dErr := refuseDefinedVM(installed, name); dErr != nil {
			return dErr
		}
		unlock, ok := s.tryLockDomainFor("vms", "delete")
		if !ok {
			return s.busyErr("vms", errDomainBusy)
		}
		defer unlock()
		if err := refuseDeleteWithPartialIdentity(name, s.vmIdentity(name)); err != nil {
			return err
		}
		held, err := s.heldVMNames(ctx)
		if err != nil {
			return fmt.Errorf("%q keeps its entry: %w", name, err)
		}
		if err := s.store.DeleteVMTarget(name, held); err != nil {
			return fmt.Errorf("delete vm target: %w", err)
		}
		return nil
	}
	unlock, ok := s.tryLockDomainFor("vms", "delete")
	if !ok {
		return s.busyErr("vms", errDomainBusy)
	}
	defer unlock()
	mode := s.repoModeFor(settings, "vms", source, repo)
	s.unlockStale(ctx, repo, mode)

	id := s.vmIdentity(name)
	if err := refuseDeleteWithPartialIdentity(name, id); err != nil {
		return err
	}
	// The entry's former names keep its copy rule unless a VM defined under
	// one follows its own.
	held, err := s.heldVMNames(ctx)
	if err != nil {
		return fmt.Errorf("nothing was deleted: %w", err)
	}
	snaps, err := s.vmSnapshotsOf(ctx, name, source, id)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(snaps))
	for _, snap := range snaps {
		ids = append(ids, snap.ID)
	}
	if len(ids) > 0 {
		if err := s.engine.Forget(ctx, repo, ids, false, mode); err != nil {
			return fmt.Errorf("forget snapshots: %w", err)
		}
		s.pruneAfterDelete("vms", repo, mode)
	}

	s.dropBlockCheckpointsIfOn(ctx, name)
	if err := s.store.DeleteVMTarget(name, held); err != nil {
		return fmt.Errorf("delete vm target: %w", err)
	}
	return nil
}

// ForgetVMTarget removes a VM's target row + run history WITHOUT touching any
// repo — for clearing a stale "Not installed" entry that has no backups (which
// also stops the scheduler from retrying a deleted VM). Deleting actual backups
// is DeleteBackupsVM; this is just the bookkeeping cleanup.
//
// Refused for a VM that is defined on the host, asked the way ListVMs asks
// (libvirt only while VMs are enabled), so a card left open while the VM came
// back cannot wipe a live VM's settings and history. Serialised against VM
// backups and restores like DeleteBackupsVM: a restore of this entry writes
// the run row this would delete. Refused too while the entry owns a backup
// anywhere it replicates to (refuseRowRemovalWithBackups).
func (s *Service) ForgetVMTarget(ctx context.Context, name string) error {
	settings, err := s.store.GetSettings()
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}
	installed, err := s.installedVMs(ctx, settings)
	if err != nil {
		return fmt.Errorf("%q keeps its entry until the VMs on the host can be listed: %w", name, err)
	}
	if err := refuseDefinedVM(installed, name); err != nil {
		return err
	}
	unlock, ok := s.tryLockDomainFor("vms", "delete")
	if !ok {
		return s.busyErr("vms", errDomainBusy)
	}
	defer unlock()
	repo, err := s.vmRepoForName(settings, name, "")
	if err != nil {
		return fmt.Errorf("%q keeps its entry: its repository could not be resolved to check for backups: %w", name, err)
	}
	if err := s.refuseRowRemovalWithBackups(ctx, settings, "vms", name, repo, s.vmIdentity(name)); err != nil {
		return err
	}
	held, err := s.heldVMNames(ctx)
	if err != nil {
		return fmt.Errorf("%q keeps its entry: %w", name, err)
	}
	if err := s.store.DeleteVMTarget(name, held); err != nil {
		return fmt.Errorf("forget vm target: %w", err)
	}
	return nil
}

// refuseRowRemovalWithBackups refuses to remove the row of name while one of
// its identities ids owns a snapshot in repo or any off-site target of domain,
// or while one of them cannot be read. The row carries the aliases that make
// its older backups its own; without them those backups would fall to whichever
// entry takes the name next.
func (s *Service) refuseRowRemovalWithBackups(ctx context.Context, settings store.Settings, domain, name, repo string, ids ...entryIdentity) error {
	if readErr := partialIdentityErr(ids...); readErr != nil {
		return fmt.Errorf("%q keeps its entry: its backups could not be checked: %w", name, readErr)
	}
	places, err := s.backupPlaces(settings, domain, []string{repo})
	if err != nil {
		return fmt.Errorf("%q keeps its entry until its backups can be ruled out: %w", name, err)
	}
	for _, p := range places {
		owned, err := s.snapshotsOwnedBy(ctx, p.repo, p.mode, ids...)
		if err != nil {
			return fmt.Errorf("%q keeps its entry until its backups can be ruled out: %s could not be read: %w", name, p.name, err)
		}
		if len(owned) > 0 {
			return fmt.Errorf("%q still has backups in %s; delete its backups instead", name, p.name)
		}
	}
	return nil
}

// refuseDeleteWithPartialIdentity refuses delete-all while one of ids is
// partial, because it would forget only part of the entry's backups and then
// drop the aliases that make the rest its own.
func refuseDeleteWithPartialIdentity(name string, ids ...entryIdentity) error {
	readErr := partialIdentityErr(ids...)
	if readErr == nil {
		return nil
	}
	return fmt.Errorf("nothing was deleted: the backups of %q could not be checked: %w", name, readErr)
}

// refuseDefinedVM answers an error when name is among installed, for the routes
// that remove only a VM's entry, so none of them can drop the settings and
// history of a live VM.
func refuseDefinedVM(installed map[string]bool, name string) error {
	if installed[name] {
		return fmt.Errorf("VM %q is defined on the host, so its entry stays", name)
	}
	return nil
}

// installedContainers is the set of containers Docker lists, the ones the
// container list shows as installed.
func (s *Service) installedContainers(ctx context.Context) (map[string]bool, error) {
	infos, err := s.docker.List(ctx)
	if err != nil {
		return nil, err
	}
	installed := make(map[string]bool, len(infos))
	for _, c := range infos {
		installed[c.Name] = true
	}
	return installed, nil
}

// heldContainerNames is what the store is told Docker lists when it decides on
// the copy rule of a former container name. Docker is asked only while some
// container has a former name, so nothing else waits for it.
func (s *Service) heldContainerNames(ctx context.Context) (map[string]bool, error) {
	aliases, err := s.store.ListAliases("container")
	if err != nil {
		return nil, err
	}
	if len(aliases) == 0 {
		return nil, nil
	}
	installed, err := s.installedContainers(ctx)
	if err != nil {
		return nil, fmt.Errorf("the installed containers could not be listed: %w", err)
	}
	return installed, nil
}

// installedVMs is the set of VMs the VM list shows as installed: the ones
// libvirt defines while VMs are enabled, and none while they are off, when
// every entry is listed as not installed.
func (s *Service) installedVMs(ctx context.Context, settings store.Settings) (map[string]bool, error) {
	if !settings.VMsEnabled {
		return map[string]bool{}, nil
	}
	return s.definedVMs(ctx)
}

// definedVMs is the set of VMs libvirt defines, whatever the VMs setting says.
func (s *Service) definedVMs(ctx context.Context) (map[string]bool, error) {
	infos, err := s.virsh.List(ctx)
	if err != nil {
		return nil, err
	}
	defined := make(map[string]bool, len(infos))
	for _, vm := range infos {
		defined[vm.Name] = true
	}
	return defined, nil
}

// heldVMNames is what the store is told libvirt defines when it decides on the
// copy rule of a former VM name. libvirt is asked whatever the VMs setting says,
// since a rule written while VMs are off applies once they are on again, and
// when it cannot answer every former name counts as held.
func (s *Service) heldVMNames(ctx context.Context) (map[string]bool, error) {
	aliases, err := s.store.ListAliases("vm")
	if err != nil {
		return nil, err
	}
	if len(aliases) == 0 {
		return nil, nil
	}
	defined, err := s.definedVMs(ctx)
	if err == nil {
		return defined, nil
	}
	log.Printf("api: the VMs on the host could not be listed, so every former VM name keeps the copy rule it has: %v", err)
	held := make(map[string]bool, len(aliases))
	for _, a := range aliases {
		held[a.OldName] = true
	}
	return held, nil
}

// ForgetTarget removes a container's target row + run history WITHOUT touching
// any repo, the container twin of ForgetVMTarget (#232). It clears a "Not
// installed" entry that has no backups, which also takes it off the schedule.
// Deleting actual backups is DeleteBackups; this is only the bookkeeping. Before
// it existed, that button was the one way to remove such an entry, and on an
// entry that still had snapshots it deleted them too. Refused for an installed
// container and serialised like ForgetVMTarget, for the same reasons. Refused
// too while the entry owns a backup anywhere it replicates to
// (refuseRowRemovalWithBackups).
func (s *Service) ForgetTarget(ctx context.Context, name string) error {
	installed, err := s.installedContainers(ctx)
	if err != nil {
		return fmt.Errorf("list containers: %w", err)
	}
	if installed[name] {
		return fmt.Errorf("container %q is installed, so its entry stays", name)
	}
	unlock, ok := s.tryLockDomainFor("containers", "delete")
	if !ok {
		return s.busyErr("containers", errDomainBusy)
	}
	defer unlock()
	settings, err := s.store.GetSettings()
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}
	repo, err := s.containerRepoForName(settings, name, "")
	if err != nil {
		return fmt.Errorf("%q keeps its entry: its repository could not be resolved to check for backups: %w", name, err)
	}
	if err := s.refuseRowRemovalWithBackups(ctx, settings, "containers", name, repo, s.containerIdentity(name), s.containerDumpIdentity(name)); err != nil {
		return err
	}
	if err := s.store.DeleteTarget(name, installed); err != nil {
		return fmt.Errorf("forget target: %w", err)
	}
	return nil
}

// rewriteDefinitionJSON returns definition, a target's stored recreate recipe,
// with Inspect.Name and the template's <Name> set to name, so a restore before
// the next backup recreates the container under its new name. It does no
// store I/O because the takeover and the unlink write its result in the same
// transaction as the rename; a restore can then never pair the new name with
// the old definition. An empty definition (never backed up) is returned
// unchanged.
func rewriteDefinitionJSON(definition, name string) (string, error) {
	if definition == "" {
		return "", nil
	}
	var def containerDefinition
	if err := json.Unmarshal([]byte(definition), &def); err != nil {
		return "", fmt.Errorf("unmarshal: %w", err)
	}
	if strings.HasPrefix(def.Inspect.Name, "/") {
		def.Inspect.Name = "/" + name
	} else {
		def.Inspect.Name = name
	}
	def.TemplateXML = rewriteTemplateXMLName(def.TemplateXML, name)
	defBytes, err := json.Marshal(def)
	if err != nil {
		return "", fmt.Errorf("marshal: %w", err)
	}
	return string(defBytes), nil
}

// rewriteStopLists points every other entry's stop list from oldName to
// newName, so a container that stops the renamed one during its own backup
// keeps stopping it.
func (s *Service) rewriteStopLists(oldName, newName string) error {
	targets, err := s.store.ListTargets()
	if err != nil {
		return fmt.Errorf("rewrite stop lists: list targets: %w", err)
	}
	for _, t := range targets {
		if t.ContainerName == newName {
			continue
		}
		changed := false
		stop := make([]string, len(t.StopContainers))
		for i, n := range t.StopContainers {
			if n == oldName {
				n = newName
				changed = true
			}
			stop[i] = n
		}
		if !changed {
			continue
		}
		if err := s.store.SetStopContainers(t.ContainerName, stop); err != nil {
			return fmt.Errorf("rewrite stop lists: %q: %w", t.ContainerName, err)
		}
	}
	return nil
}

// configuredStateLabels lists the operator-set fields t carries, the ones a
// takeover may not discard just because the row has no backups yet.
func configuredStateLabels(t store.Target) []string {
	var labels []string
	if t.IncludeInSchedule {
		labels = append(labels, "scheduled")
	}
	if t.PreHook != "" || t.PostHook != "" {
		labels = append(labels, "hooks")
	}
	if len(t.Excludes) > 0 {
		labels = append(labels, "excludes")
	}
	if len(t.ExcludeCaches) > 0 {
		labels = append(labels, "exclude-caches")
	}
	if len(t.StopContainers) > 0 {
		labels = append(labels, "stop list")
	}
	if len(t.SelectedPaths) > 0 {
		labels = append(labels, "selected paths")
	}
	if t.Repo != "" {
		labels = append(labels, "repository override")
	}
	if t.ScheduleCadence != "" {
		labels = append(labels, "schedule cadence")
	}
	if t.BackupOrder != 0 {
		labels = append(labels, "backup order")
	}
	if t.UpdateAfterBackupOwn {
		labels = append(labels, "update-after-backup")
	}
	if t.ZFSSnapshotOwn {
		labels = append(labels, "zfs-snapshot")
	}
	return labels
}

// targetOccupyingNewNameIsEmpty reports whether t, the row already on a
// takeover's new name, may be deleted to make way for the entry on from: it has
// no backups, no operator-set configuration and no copy rule other than the
// entry's own. labels names what it found, so the refusal can say what would
// be lost.
func (s *Service) targetOccupyingNewNameIsEmpty(ctx context.Context, t store.Target, from string) (empty bool, labels []string, err error) {
	labels, err = s.withCopyRule(configuredStateLabels(t), "containers", "container:"+from, "container:"+t.ContainerName)
	if err != nil {
		return false, nil, err
	}
	if len(labels) > 0 {
		return false, labels, nil
	}
	hasBackups, err := s.containerHasBackups(ctx, t.ContainerName)
	if err != nil {
		return false, nil, err
	}
	return !hasBackups, nil, nil
}

// ownNamesFor returns the target's current name and every alias recorded for
// it.
func (s *Service) ownNamesFor(domain, targetID, currentName string) (map[string]bool, error) {
	own := map[string]bool{currentName: true}
	names, err := s.store.AliasNames(domain, targetID)
	if err != nil {
		return nil, fmt.Errorf("read alias names for %q: %w", currentName, err)
	}
	for _, n := range names {
		own[n] = true
	}
	return own, nil
}

// namesAFormerName reports whether snap carries a formerly: tag naming one of
// ownNames, which marks it as a backup of that entry made after a takeover.
func namesAFormerName(snap restic.Snapshot, ownNames map[string]bool) bool {
	for _, t := range snap.Tags {
		if n, ok := strings.CutPrefix(t, "formerly:"); ok && ownNames[n] {
			return true
		}
	}
	return false
}

// reposToCheckForTakeover returns the repositories an entry of domain
// ("container" or "vm") could read newName's snapshots from after a takeover:
// the one newName resolves to, and ownRepo, the entry's own, which the rename
// keeps. A stranger's history in either would become the entry's.
func (s *Service) reposToCheckForTakeover(settings store.Settings, domain, newName, ownRepo string) ([]string, error) {
	repoForName := s.containerRepoForName
	if domain == "vm" {
		repoForName = s.vmRepoForName
	}
	newRepo, err := repoForName(settings, newName, "")
	if err != nil {
		return nil, err
	}
	if ownRepo == newRepo {
		return []string{newRepo}, nil
	}
	return []string{newRepo, ownRepo}, nil
}

// refuseForeignBackups refuses to move entry targetID of domain from
// currentName onto newName while a backup under newName in repos or an
// off-site target is not the entry's, or while one of them cannot be read,
// since retention would then age a stranger's snapshots with the entry's. A
// backup naming one of the entry's names as a former name is its own, made
// before an unlink.
func (s *Service) refuseForeignBackups(ctx context.Context, settings store.Settings, domain, targetID, currentName, newName string, repos []string) error {
	settingsDomain, _, _ := aliasDomain(domain)
	own, err := s.ownNamesFor(domain, targetID, currentName)
	if err != nil {
		return fmt.Errorf("%q cannot be checked for backups: %w", newName, err)
	}
	places, err := s.backupPlaces(settings, settingsDomain, repos)
	if err != nil {
		return fmt.Errorf("%q cannot be checked for backups: %w", newName, err)
	}
	for _, p := range places {
		// The literal tags: an identity widened by aliases would pull in the
		// history of whatever row holds newName.
		snaps, err := s.snapshotsForTags(ctx, p.repo, p.mode, entryTags(domain, newName))
		if err != nil {
			return fmt.Errorf("%q cannot be checked for backups: %s could not be read: %w", newName, p.name, err)
		}
		for _, snap := range snaps {
			if namesAFormerName(snap, own) {
				continue
			}
			// Nothing on screen explains an orphaned backup, so the refusal says
			// whether an entry still owns the name.
			owner := "a different, unrelated entry"
			if _, err := s.entryIDByName(domain, newName); err == nil {
				owner = "its own entry"
			}
			return fmt.Errorf("%q already has backups in %s that belong to %s; delete them, then take over again", newName, p.name, owner)
		}
	}
	return nil
}

// moveDRDrillTargetTo repoints the DR drill from oldName to newName when it
// names oldName. The drill verifies by the literal container:<name> tag, so
// left alone it would keep checking an ever older snapshot under a name
// nothing answers to.
func (s *Service) moveDRDrillTargetTo(oldName, newName string) error {
	_, err := s.store.MutateSettings(func(cur *store.Settings) error {
		if cur.DRDrillTarget == oldName {
			cur.DRDrillTarget = newName
		}
		return nil
	})
	return err
}

// TakeOverContainer moves a not-installed entry onto the name its container was
// renamed to. Nothing in the repository is touched: the row keeps its id, so
// history and settings follow, and the old name becomes an alias the readers
// include. It is refused while the new name has backups that are not this
// entry's own, since adopting a stranger's history cannot be undone.
//
// Another entry's former name is refused on either side (takeoverAliasCheck).
// Onto the entry's own former name the takeover is a rename back: the store
// drops that alias and links the name the entry leaves, once the former name
// is shown to hold nothing from after its link (refuseTakeBackWhileNameReused).
//
// Both names are validated before anything is written, because the store does
// not validate them and the old name ends up in a formerly: tag on every later
// backup, which restic would split at a comma. The rewritten definition goes
// into the same transaction as the rename, so a corrupt stored definition
// fails the takeover before anything changes.
func (s *Service) TakeOverContainer(ctx context.Context, oldName, newName string) error {
	if oldName == newName {
		return errors.New("an entry cannot take over itself")
	}
	if !validResourceName(oldName) || !validResourceName(newName) {
		return errors.New("invalid container name")
	}
	// Locked before anything is checked: a backup or a restore finishing
	// between a lock-free check and the rename would slip past it.
	unlock, ok := s.tryLockDomainFor("containers", "takeover")
	if !ok {
		return s.busyErr("containers", errDomainBusy)
	}
	defer unlock()
	live, err := s.installedContainers(ctx)
	if err != nil {
		return fmt.Errorf("list containers: %w", err)
	}
	if !live[newName] {
		return fmt.Errorf("container %q is not installed", newName)
	}
	if live[oldName] {
		return fmt.Errorf("container %q is installed again, so nothing was taken over", oldName)
	}
	// A restore from the entry would stop BombVault halfway.
	if self := s.selfContainerName(ctx); self != "" && newName == self {
		return fmt.Errorf("%q is BombVault's own container, so no entry can move onto it", newName)
	}
	oldTg, err := s.store.GetTargetByContainer(oldName)
	if err != nil {
		return fmt.Errorf("%q has no entry to take over", oldName)
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}
	back, err := s.takeoverAliasCheck("container", oldTg.ID, oldName, newName)
	if err != nil {
		return err
	}
	ownRepo, err := s.containerRepoPath(settings, oldTg)
	if err != nil {
		return fmt.Errorf("resolve the entry's repository: %w", err)
	}
	repos, err := s.reposToCheckForTakeover(settings, "container", newName, ownRepo)
	if err != nil {
		return fmt.Errorf("%q cannot be checked for backups: %w", newName, err)
	}
	if back != nil {
		err = s.refuseTakeBackWhileNameReused(ctx, settings, *back, repos)
	} else {
		err = s.refuseForeignBackups(ctx, settings, "container", oldTg.ID, oldName, newName, repos)
	}
	if err != nil {
		return err
	}
	newDefinition, err := rewriteDefinitionJSON(oldTg.Definition, newName)
	if err != nil {
		return fmt.Errorf("rewrite definition for %q: %w", newName, err)
	}
	if existing, err := s.store.GetTargetByContainer(newName); err == nil {
		// RenameTargetWithAlias refuses an occupied name, so an empty row on it
		// is cleared first; one with backups or settings is kept.
		empty, labels, err := s.targetOccupyingNewNameIsEmpty(ctx, existing, oldName)
		if err != nil {
			return fmt.Errorf("check the existing entry of %q: %w", newName, err)
		}
		if !empty {
			if onlyACopyRule(labels) {
				return fmt.Errorf("%q: %w", newName, store.ErrCopyRuleTaken)
			}
			return fmt.Errorf("%q already has its own configured entry (%s), refusing to delete it; unlink or remove it yourself first", newName, strings.Join(labels, ", "))
		}
		if err := s.store.DeleteTarget(newName, live); err != nil {
			return fmt.Errorf("remove the empty entry of %q: %w", newName, err)
		}
	}
	// The store refuses such a rule too, but only after the mirrors below
	// have dropped their link records.
	if err := s.store.CheckCopyRuleMove("containers", "container:"+oldName, "container:"+newName); err != nil {
		return err
	}
	// Discover rebuilds a link only from the definition mirrors, so the name the
	// entry leaves stops recording links before the rename and the new name
	// records them after it.
	if err := s.dropLinkRecords("container", settings, oldName, ownRepo, oldTg.Definition); err != nil {
		return err
	}
	if err := s.store.RenameTargetWithAlias(oldName, newName, newDefinition); err != nil {
		return err
	}
	s.recordLinks("container", settings, oldTg.ID, newName, ownRepo, newDefinition)
	// Best-effort from here on: the rename, alias and definition are committed,
	// and other rows' stop lists and the DR drill in Settings cannot share that
	// transaction. A stop list still naming the old name stops nothing, which
	// is harmless.
	if err := s.rewriteStopLists(oldName, newName); err != nil {
		log.Printf("api: takeover %q -> %q succeeded, but rewriting sibling stop lists failed; some entries may still try to stop %q by its old name until fixed: %v", oldName, newName, oldName, err) //nolint:gosec // G706: both %q-quoted
	}
	if err := s.moveDRDrillTargetTo(oldName, newName); err != nil {
		log.Printf("api: takeover %q -> %q succeeded, but moving the DR-drill target failed; a drill may keep verifying the stale name %q until fixed: %v", oldName, newName, oldName, err) //nolint:gosec // G706: both %q-quoted
	}
	return nil
}

// takeoverAliasCheck refuses moving entry targetID from oldName to newName in
// domain ("container" or "vm") while either name is another entry's former
// name, because a former name and its older backups belong to one entry. When
// newName is the entry's own former name the move is a rename back, and that
// alias is returned.
func (s *Service) takeoverAliasCheck(domain, targetID, oldName, newName string) (*store.Alias, error) {
	_, _, kind := aliasDomain(domain)
	a, err := s.store.AliasByOldName(domain, oldName)
	switch {
	case err == nil:
		return nil, fmt.Errorf("%q is also a former name of %s, so its entry cannot move to %q; back up %q as a new entry instead", oldName, s.formerNameOwner(domain, a), newName, newName)
	case !errors.Is(err, sql.ErrNoRows):
		return nil, fmt.Errorf("read the former names: %w", err)
	}
	a, err = s.store.AliasByOldName(domain, newName)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read the former names: %w", err)
	case a.TargetID == targetID:
		return &a, nil
	}
	return nil, fmt.Errorf("%q is a former name of %s and still holds its older backups; give the %s a name of its own, then take over", newName, s.formerNameOwner(domain, a), kind)
}

// formerNameOwner is how a message names the entry that alias a belongs to.
func (s *Service) formerNameOwner(domain string, a store.Alias) string {
	if name, err := s.entryNameByID(domain, a.TargetID); err == nil {
		return fmt.Sprintf("%q", name)
	}
	return "another entry"
}

// refuseTakeBackWhileNameReused refuses to rename an entry back onto one of its
// former names, back.OldName, while that name holds a backup from the link on
// in repos or an off-site target. Dropping the alias lifts the name's time
// bound, so this is the check unlink makes.
func (s *Service) refuseTakeBackWhileNameReused(ctx context.Context, settings store.Settings, back store.Alias, repos []string) error {
	_, _, kind := aliasDomain(back.Domain)
	reused, err := s.oldNameReused(ctx, settings, back, repos)
	if err != nil {
		return fmt.Errorf("%q cannot be taken back until newer backups under it can be ruled out: %w", back.OldName, err)
	}
	if reused {
		return fmt.Errorf("%q cannot be taken back: another %s has been backed up under that name since this entry left it. Delete those backups, then take over again", back.OldName, kind)
	}
	return nil
}

// UnlinkContainerAlias reverses a takeover: the entry goes back to its old
// name, the alias is removed and the stored definition is rewritten back, all
// in one transaction as in TakeOverContainer. It is refused when oldName is no
// alias, so a stale or mistyped name changes nothing, while another container
// is installed under oldName next to the entry's own, since the entry would
// move onto it, and while oldName holds another machine's backups from after
// the link (refuseUnlinkWhileOldNameReused).
func (s *Service) UnlinkContainerAlias(ctx context.Context, oldName string) error {
	if !validResourceName(oldName) {
		return errors.New("invalid container name")
	}
	alias, err := s.store.AliasByOldName("container", oldName)
	if err != nil {
		return fmt.Errorf("%q is not a taken-over name", oldName)
	}
	tg, err := s.store.GetTargetByID(alias.TargetID)
	if err != nil {
		return fmt.Errorf("read the linked entry: %w", err)
	}
	currentName := tg.ContainerName
	newDefinition, err := rewriteDefinitionJSON(tg.Definition, oldName)
	if err != nil {
		return fmt.Errorf("rewrite definition for %q: %w", oldName, err)
	}
	unlock, ok := s.tryLockDomainFor("containers", "unlink")
	if !ok {
		return s.busyErr("containers", errDomainBusy)
	}
	defer unlock()
	// Under the lock, like the takeover gate: a backup of a machine under
	// oldName landing between these checks and the unlink would slip past them.
	live, err := s.installedContainers(ctx)
	if err != nil {
		return fmt.Errorf("%q stays linked until the installed containers can be listed: %w", oldName, err)
	}
	if live[oldName] && live[currentName] {
		return fmt.Errorf("%q stays linked: another container is installed under that name; rename that container first", oldName)
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}
	ownRepo, err := s.containerRepoPath(settings, tg)
	if err != nil {
		return fmt.Errorf("resolve the linked entry's repository: %w", err)
	}
	if err := s.refuseUnlinkWhileOldNameReused(ctx, settings, alias, ownRepo); err != nil {
		return err
	}
	// The rule check and the definition mirrors follow as in TakeOverContainer.
	if err := s.store.CheckCopyRuleMove("containers", "container:"+currentName, "container:"+oldName); err != nil {
		return err
	}
	if err := s.dropLinkRecords("container", settings, currentName, ownRepo, tg.Definition); err != nil {
		return err
	}
	if err := s.store.UnlinkAlias(oldName, newDefinition, live); err != nil {
		return err
	}
	s.relistAfterUnlink("containers", "container:"+currentName)
	s.recordLinks("container", settings, tg.ID, oldName, ownRepo, newDefinition)
	// Best-effort, as in TakeOverContainer.
	if err := s.rewriteStopLists(currentName, oldName); err != nil {
		log.Printf("api: unlink %q succeeded, but rewriting sibling stop lists failed; some entries may still try to stop %q by its former name until fixed: %v", oldName, currentName, err) //nolint:gosec // G706: both %q-quoted
	}
	if err := s.moveDRDrillTargetTo(currentName, oldName); err != nil {
		log.Printf("api: unlink %q succeeded, but moving the DR-drill target back failed; a drill may keep verifying the stale name %q until fixed: %v", oldName, currentName, err) //nolint:gosec // G706: both %q-quoted
	}
	return nil
}

// relistAfterUnlink lists again, in the background, each target that counted
// copies under identity, the name an entry has just left. Some of them are the
// entry's again and some stay with the name, and only a listing tells which.
func (s *Service) relistAfterUnlink(domain, identity string) {
	held, err := s.store.ItemCopiesFor(domain, identity)
	if err != nil {
		log.Printf("api: unlink: the copies counted under %q stay there until the next replication: %v", identity, err) //nolint:gosec // G706: identity is %q-quoted
		return
	}
	for _, c := range held {
		s.listTargetInBackground(domain, c.TargetID)
	}
}

// refuseUnlinkWhileOldNameReused refuses to unlink a while its old name holds
// a snapshot a does not claim in ownRepo or any off-site target, or while one
// of them cannot be read. Unlinking lifts the name's time bound, so a
// later machine's backups under it would become the entry's own; the way out
// is renaming that machine or deleting its backups.
func (s *Service) refuseUnlinkWhileOldNameReused(ctx context.Context, settings store.Settings, a store.Alias, ownRepo string) error {
	_, _, kind := aliasDomain(a.Domain)
	reused, err := s.oldNameReused(ctx, settings, a, []string{ownRepo})
	if err != nil {
		return fmt.Errorf("%q stays linked until newer backups under that name can be ruled out: %w", a.OldName, err)
	}
	if reused {
		return fmt.Errorf("%q stays linked: another %s has been backed up under that name since it was linked here, and unlinking would make those backups this entry's. Rename that %s, or delete its backups, then unlink", a.OldName, kind, kind)
	}
	return nil
}

// aliasDomain maps an alias domain ("container" or "vm") to its settings
// domain, its identity tag prefix and the word a message uses for it.
func aliasDomain(domain string) (settingsDomain, prefix, kind string) {
	if domain == "vm" {
		return "vms", "vm:", "VM"
	}
	return "containers", "container:", "container"
}

// entryTagPrefixes are the identity-tag prefixes an entry's snapshots carry in
// the alias domain, as domainTagPrefixes names them.
func entryTagPrefixes(domain string) []string {
	settingsDomain, _, _ := aliasDomain(domain)
	return domainTagPrefixes(settingsDomain)
}

// entryTags are those prefixes on one name.
func entryTags(domain, name string) []string {
	prefixes := entryTagPrefixes(domain)
	tags := make([]string, 0, len(prefixes))
	for _, prefix := range prefixes {
		tags = append(tags, prefix+name)
	}
	return tags
}

// oldNameReused reports whether a's old name holds a snapshot a does not
// claim, one taken at or after the link or at a time that does not parse, in
// repos or in any off-site target of the alias's domain. The error names the
// place that could not be read.
func (s *Service) oldNameReused(ctx context.Context, settings store.Settings, a store.Alias, repos []string) (bool, error) {
	domain, _, _ := aliasDomain(a.Domain)
	places, err := s.backupPlaces(settings, domain, repos)
	if err != nil {
		return false, err
	}
	// Both of a container's identities, since a dump under the old name is as
	// good a sign that the name is in use again as a files backup.
	var claims []aliasClaim
	var tags []string
	for _, prefix := range entryTagPrefixes(a.Domain) {
		claim := newAliasClaim(prefix, a)
		claims = append(claims, claim)
		tags = append(tags, claim.tag)
	}
	for _, p := range places {
		snaps, err := s.snapshotsForTags(ctx, p.repo, p.mode, tags)
		if err != nil {
			return false, fmt.Errorf("%s could not be read: %w", p.name, err)
		}
		for _, claim := range claims {
			if !claim.claimsEvery(snaps) {
				return true, nil
			}
		}
	}
	return false, nil
}

// backupPlace is a repository an entry's snapshots may sit in, with the name
// a message gives it.
type backupPlace struct {
	name string
	repo string
	mode restic.Mode
}

// backupPlaces is repos plus every off-site target domain replicates to. An
// off-site target list that cannot be read is an error, because a check that
// skips a copy it cannot see passes on nothing.
func (s *Service) backupPlaces(settings store.Settings, domain string, repos []string) ([]backupPlace, error) {
	places := make([]backupPlace, 0, len(repos)+1)
	for _, repo := range repos {
		places = append(places, backupPlace{"the repository (" + shortRepoName(repo) + ")", repo, s.repoModeFor(settings, domain, "", repo)})
	}
	targets, err := s.enabledOffsiteTargets(domain)
	if err != nil {
		return nil, fmt.Errorf("the off-site target list could not be read: %w", err)
	}
	for _, t := range s.orSettingsOffsiteTarget(targets, domain, settings) {
		repo, err := s.resolveRepo(t.Repo)
		if err != nil {
			return nil, fmt.Errorf("off-site target %q could not be resolved: %w", t.Name, err)
		}
		places = append(places, backupPlace{fmt.Sprintf("off-site target %q", t.Name), repo, s.offsiteModeForTarget(settings, t)})
	}
	return places, nil
}

// SetInclude sets the include_in_schedule flag for a container, creating the
// target row first if it does not exist yet (the first backup has not run).
// It inspects the container to resolve appdata paths exactly like Backup does,
// so the target is fully populated from the start. If docker inspect fails the
// operation is still completed: a placeholder target is upserted with a
// conventional appdata path so the toggle is never silently lost.
func (s *Service) SetInclude(ctx context.Context, name string, include bool) error {
	if _, err := s.store.GetTargetByContainer(name); err != nil {
		// Target does not exist yet — find-or-create it before calling SetInclude.
		var appdata []string
		if in, inspErr := s.docker.Inspect(ctx, name); inspErr == nil {
			appdata = s.resolveAppdataPaths(name, in)
		} else {
			log.Printf("api: SetInclude: inspect %q failed (checking fallback path): %v", name, inspErr) //nolint:gosec // G706: name is %q-quoted; no raw user bytes reach the log formatter
			// Fall back to the conventional appdata dir, but ONLY if it actually
			// exists on disk (same os.Stat guard as resolveAppdataPaths). Persisting
			// a phantom placeholder would show as a selected folder that backs up
			// nothing (issue #115); leave AppdataPaths empty (definition-only) until
			// the user points it at a real folder.
			cand := path.Join(s.cfg.HostMountRoot, "appdata", name)
			if _, statErr := os.Stat(cand); statErr == nil { //nolint:gosec // G703: cand is HostMountRoot + "appdata" + a validated container name, not raw user input
				appdata = []string{cand}
			}
		}
		if _, upsertErr := s.store.UpsertTarget(store.Target{
			ContainerName: name,
			AppdataPaths:  appdata,
		}); upsertErr != nil {
			return fmt.Errorf("ensure target: %w", upsertErr)
		}
	}
	return s.store.SetInclude(name, include)
}

// SetScheduleCadence sets a container's per-item schedule override (#121). It
// find-or-creates the target row (exactly like SetInclude) so an override can be
// set before the first backup. The cadence is validated with the same grammar the
// domain schedules use; an empty string clears the override (back to the domain
// default). everyN is rejected here because a per-item entry has no per-item
// last-run gate to enforce the interval — the same restriction the off-site/drills
// schedules carry.
func (s *Service) SetScheduleCadence(ctx context.Context, name, cadence string) error {
	cadence = strings.TrimSpace(cadence)
	if cadence != "" {
		cad, err := schedule.ParseCadence(cadence)
		if err != nil {
			return fmt.Errorf("invalid schedule: %w", err)
		}
		if cad.IntervalDays > 0 {
			return fmt.Errorf("per-item schedules do not support 'everyN': use 'off', 'daily HH:MM', 'weekly DOW HH:MM', or a cron expression")
		}
	}
	if _, err := s.store.GetTargetByContainer(name); err != nil {
		// Target does not exist yet — find-or-create it (same path as SetInclude).
		var appdata []string
		if in, inspErr := s.docker.Inspect(ctx, name); inspErr == nil {
			appdata = s.resolveAppdataPaths(name, in)
		}
		if _, upsertErr := s.store.UpsertTarget(store.Target{
			ContainerName: name,
			AppdataPaths:  appdata,
		}); upsertErr != nil {
			return fmt.Errorf("ensure target: %w", upsertErr)
		}
	}
	return s.store.SetScheduleCadence(name, cadence)
}

// SetIncludeAll sets the include_in_schedule flag for EVERY installed container
// in one call — the one-click "include all in schedule" / "exclude all" action.
// It iterates the same installed-container source the containers list uses
// (docker.List) and ensures a target row exists for each (exactly as SetInclude
// does, find-or-create) so the flag is never silently lost on a container that
// has not been backed up yet. BombVault's own container is skipped — it can
// never be backed up (ErrSelfBackup), so scheduling it would only add a failing
// job and make it show up as a schedule member. A single container's
// inspect/upsert failure aborts the batch with that error rather than leaving a
// partial, ambiguous result.
//
// Excluding also reaches every target whose container is gone from the host
// (#232). Such a row stays scheduled until somebody switches it off, and every
// run records a skip for it; "Exclude all" leaving those behind made it the one
// switch that could not end that. Including never reaches them: it would put
// every removed container straight back into the skip loop.
func (s *Service) SetIncludeAll(ctx context.Context, include bool) error {
	infos, err := s.docker.List(ctx)
	if err != nil {
		return fmt.Errorf("list containers: %w", err)
	}
	self := s.selfContainerName(ctx)
	live := make(map[string]bool, len(infos))
	for _, c := range infos {
		live[c.Name] = true
		if self != "" && c.Name == self {
			continue // never schedule BombVault's own container
		}
		if err := s.SetInclude(ctx, c.Name, include); err != nil {
			return err
		}
	}
	if include {
		return nil
	}
	targets, err := s.store.ListTargets()
	if err != nil {
		return fmt.Errorf("list targets: %w", err)
	}
	for _, t := range targets {
		if live[t.ContainerName] || !t.IncludeInSchedule {
			continue
		}
		if err := s.store.SetInclude(t.ContainerName, false); err != nil {
			return err
		}
	}
	return nil
}

// ContainerPath returns the resolved absolute containers backup path, used by
// the spike's path-writable probe. Returns "" if it cannot be resolved.
func (s *Service) ContainerPath() string {
	settings, err := s.store.GetSettings()
	if err != nil {
		return ""
	}
	repo, err := s.containersRepoPath(settings)
	if err != nil {
		return ""
	}
	return repo
}

// ---------------------------------------------------------------------------
// adapters across the DI seam
// ---------------------------------------------------------------------------

// resticAdapter wraps a ResticEngine + Mode to satisfy backup.Restic, converting
// the engine's float64 BytesAdded to the orchestrator's int64 Bytes.
type resticAdapter struct {
	engine ResticEngine
	mode   restic.Mode
	// extraTags go on every snapshot the adapter writes, after the
	// orchestrator's own.
	extraTags []string
	// selectionFP fingerprints what this item is configured to back up, empty
	// for the restore and maintenance constructions, which cover no selection.
	selectionFP string
	// refuseWrite, set on a restore over a container's data, looks at a target once
	// more right before restic writes there, since the plan was checked before the
	// container had stopped.
	refuseWrite func(targets []string) error
	// metadataRefused, set on the restore of a container or VM, is raised when
	// the target took the data and refused only the ownership.
	metadataRefused *atomic.Bool
	// missing and watchEmpty are for the backup of a selection: the folders the
	// run found gone or emptied, and whether a run that reads nothing is news.
	missing    string
	watchEmpty bool
}

var (
	_ backup.Restic    = (*resticAdapter)(nil)
	_ backup.ZFSRestic = (*resticAdapter)(nil)
)

// snapshotParentTimeout bounds the extra restic call a run pays for when every
// file it read was new. It reads one snapshot, so a repository that needs
// longer than this has stopped answering.
const snapshotParentTimeout = 30 * time.Second

func (a *resticAdapter) Backup(ctx context.Context, repo string, paths, tags []string, excludes ...string) (backup.Summary, error) {
	sum, err := a.engine.Backup(ctx, repo, paths, withTags(tags, a.extraTags), a.mode, excludes...)
	if err != nil {
		return backup.Summary{}, err
	}
	out := backupSummaryFrom(sum)
	out.SelectionFP = a.selectionFP
	out.HasParent = a.parentFlag(ctx, repo, out)
	out.Missing = a.missing
	out.Emptied = a.emptiedAfterData(ctx, repo, tags, out)
	return out, nil
}

// emptiedAfterData reports whether a backup that read no files follows one that
// held some. A first backup of an empty folder, and a folder that was always
// empty, are nothing to warn about. Restic before 0.17 recorded no counters, so
// a snapshot without them counts as one that held data, and so does a history
// that cannot be read.
func (a *resticAdapter) emptiedAfterData(ctx context.Context, repo string, tags []string, sum backup.Summary) bool {
	if !a.watchEmpty || !sum.Measured || sum.SourceFiles > 0 || len(tags) == 0 {
		return false
	}
	snaps, err := a.engine.Snapshots(ctx, repo, a.mode)
	if err != nil {
		log.Printf("api: backup: could not read whether earlier backups of %s held files: %v", tags[0], err) //nolint:gosec // G706: tags are validated names
		return true
	}
	return slices.ContainsFunc(snaps, func(sn restic.Snapshot) bool {
		return slices.Contains(sn.Tags, tags[0]) && heldData(sn)
	})
}

// heldData reports whether a snapshot read anything, as far as it recorded.
func heldData(sn restic.Snapshot) bool {
	return sn.Summary == nil || sn.Summary.TotalBytesProcessed > 0
}

// backupSummaryFrom converts what restic reported about a finished backup. A
// line without total_duration leaves the run unmeasured: restic prints the
// totals together, so a missing duration means the figures beside it are
// missing too, and recording them as zeros would read as a source that emptied
// itself.
func backupSummaryFrom(sum restic.Summary) backup.Summary {
	out := backup.Summary{SnapshotID: sum.SnapshotID, Bytes: int64(sum.BytesAdded), Unreadable: sum.Unreadable}
	if sum.TotalDuration == nil {
		return out
	}
	out.Measured = true
	out.SourceBytes = int64(sum.TotalBytesProcessed) //nolint:gosec // G115: restic cannot have read more than 8 EiB
	out.SourceFiles = int64(sum.TotalFilesProcessed) //nolint:gosec // G115: nor more than 2^63 files
	out.FilesNew = int64(sum.FilesNew)
	// The span the backfill reads from backup_start and backup_end, so a
	// series holds one measure on both sides of an upgrade.
	out.ResticMS = sum.Elapsed.Milliseconds()
	return out
}

// parentFlag answers whether restic had an earlier snapshot to compare
// against, and asks only when every file it read was new. A first backup into a
// fresh repository and a rewrite of every file read the same way, because
// restic counts a file as new when its path is missing from the parent tree,
// and appending a suffix to every file is what ransomware leaves behind. Only
// the parent separates the two, so an unreadable one stays unknown.
func (a *resticAdapter) parentFlag(ctx context.Context, repo string, sum backup.Summary) *bool {
	if !sum.Measured || sum.FilesNew == 0 || sum.FilesNew != sum.SourceFiles {
		return nil
	}
	pctx, cancel := context.WithTimeout(ctx, snapshotParentTimeout)
	defer cancel()
	parent, err := a.engine.SnapshotParent(pctx, repo, sum.SnapshotID, a.mode)
	if err != nil {
		log.Printf("api: backup: could not read whether snapshot %s was based on an earlier one: %v", shortID(sum.SnapshotID), err)
		return nil
	}
	has := parent != ""
	return &has
}

// metricsOf returns what a run recorded of restic's own figures, nil when
// restic did not report them.
func metricsOf(sum backup.Summary) *store.RunMetrics {
	if !sum.Measured {
		return nil
	}
	return &store.RunMetrics{
		SourceBytes: sum.SourceBytes,
		SourceFiles: sum.SourceFiles,
		FilesNew:    sum.FilesNew,
		ResticMS:    sum.ResticMS,
		HasParent:   sum.HasParent,
	}
}

// BackupDir carries restic's per-file counters through, which a ZFS run
// records per member and the domain's baselines read back, together with the
// totals anomaly detection watches every dataset by.
func (a *resticAdapter) BackupDir(ctx context.Context, repo, dir string, tags []string, excludes ...string) (backup.ZFSBackupSummary, error) {
	sum, err := a.engine.BackupDir(ctx, repo, dir, withTags(tags, a.extraTags), a.mode, excludes...)
	if err != nil {
		return backup.ZFSBackupSummary{}, err
	}
	measured := backupSummaryFrom(sum)
	return backup.ZFSBackupSummary{
		SnapshotID:      sum.SnapshotID,
		BytesAdded:      int64(sum.BytesAdded),
		FilesNew:        int64(sum.FilesNew),
		FilesChanged:    int64(sum.FilesChanged),
		FilesUnmodified: int64(sum.FilesUnmodified),
		Measured:        measured.Measured,
		SourceBytes:     measured.SourceBytes,
		SourceFiles:     measured.SourceFiles,
		ResticMS:        measured.ResticMS,
		HasParent:       a.parentFlag(ctx, repo, measured),
		Unreadable:      sum.Unreadable,
	}, nil
}

func (a *resticAdapter) RestorePaths(ctx context.Context, repo, snapshotID string, paths []string) error {
	if a.refuseWrite != nil {
		if err := a.refuseWrite(paths); err != nil {
			return err
		}
	}
	for _, p := range paths {
		if err := a.restored(a.engine.RestorePath(ctx, repo, snapshotID, p, a.mode)); err != nil {
			return err
		}
	}
	return nil
}

// restored is what the restore of a container or VM makes of restic's answer. A
// share that only refuses the owner or the mode has every file's data, so the
// restore goes on, as a folder set's does, and the run says so.
func (a *resticAdapter) restored(err error) error {
	if a.metadataRefused != nil && errors.Is(err, restic.ErrRestoreMetadataOnly) {
		a.metadataRefused.Store(true)
		return nil
	}
	return err
}

// metadataNoteRuns records on a successful restore that the target refused the
// ownership.
type metadataNoteRuns struct {
	runsAdapter
	refused *atomic.Bool
}

func (r metadataNoteRuns) Finish(runID, status string, sum backup.Summary, errMsg string) error {
	if status == "success" && r.refused.Load() {
		errMsg = strings.TrimPrefix(errMsg+"; "+restic.RestoreMetadataWarning, "; ")
	}
	return r.runsAdapter.Finish(runID, status, sum, errMsg)
}

func (a *resticAdapter) RestoreSubtreeTo(ctx context.Context, repo, snapshotID, subtreePath, target string) error {
	if a.refuseWrite != nil {
		if err := a.refuseWrite([]string{target}); err != nil {
			return err
		}
	}
	return a.restored(a.engine.RestoreSubtreeTo(ctx, repo, snapshotID, subtreePath, target, a.mode))
}

// VerifySnapshot lists the repo (which also proves it is reachable and the key
// is right) and confirms snapshotID is present, so a restore aborts before any
// destructive teardown if the snapshot is missing or the repo is unreadable.
func (a *resticAdapter) VerifySnapshot(ctx context.Context, repo, snapshotID string) error {
	snaps, err := a.engine.Snapshots(ctx, repo, a.mode)
	if err != nil {
		return fmt.Errorf("read repo: %w", err)
	}
	prefixMatches := 0
	for _, s := range snaps {
		if s.ID == snapshotID {
			return nil // exact id is unambiguous
		}
		if strings.HasPrefix(s.ID, snapshotID) {
			prefixMatches++
		}
	}
	switch prefixMatches {
	case 0:
		return fmt.Errorf("snapshot %s not found", snapshotID)
	case 1:
		return nil
	default:
		// An ambiguous short id would fail in restic AFTER the destructive teardown
		// — reject it now, before anything is stopped/destroyed.
		return fmt.Errorf("snapshot id %s is ambiguous (matches %d snapshots)", snapshotID, prefixMatches)
	}
}

// templatesAdapter satisfies backup.Templates over the template package funcs.
type templatesAdapter struct{}

var _ backup.Templates = templatesAdapter{}

func (templatesAdapter) Read(dir, name string) (string, bool, error) { return template.Read(dir, name) }
func (templatesAdapter) Write(dir, name, xml string) error           { return template.Write(dir, name, xml) }

// runsAdapter satisfies backup.Runs over *store.Repo (StartRun/FinishRun).
// ctx is captured at construction solely so Start can read the "Backup
// Everything" pass's parent run id (see runGroupKey's doc comment) and the run
// origin off it. A ctx carrying neither records a plain row.
type runsAdapter struct {
	st  *store.Repo
	ctx context.Context
	// svc is read ONLY to ask whether the process is shutting down ([375]) and,
	// since #200, whether a user cancelled this particular backup.
	// Optional on purpose: the bookkeeping-only call sites below pass nil, and a
	// nil here costs nothing but the shutdown relabel, which those sites do not
	// need because they are not the run a backup finishes on.
	svc *Service
	// cancelKey is this run's progress key ("files:<id>", "container:<name>",
	// "vm:<name>", "flash"), set only by the call sites that also register a
	// backup cancel func under it. Empty everywhere else, which is what makes
	// the user-cancellation relabel below reach exactly the runs a user can
	// actually cancel and no others.
	cancelKey string
}

var _ backup.Runs = runsAdapter{}

func (r runsAdapter) Start(targetID, kind string) (string, error) {
	// The package-level form, because the bookkeeping-only call sites build
	// this adapter without a Service.
	runID, err := startRunWith(r.ctx, r.st, targetID, kind)
	if err == nil && r.svc != nil && r.cancelKey != "" && kind == "backup" {
		r.svc.bindBackupRun(r.cancelKey, runID)
	}
	return runID, err
}

// shutdownStatus rewrites a failure that is really a shutdown ([375]).
//
// The orchestrator has no idea why its context died; it sees a cancelled
// context and reports "failed", which is right for every other cause. On the
// way out of the process it is wrong in the way that matters most: a red row
// with a context error is indistinguishable from a backup that genuinely broke,
// and the dashboard counts it, the notification fires for it, and somebody goes
// looking for a fault that was a `docker stop`.
//
// This is the one place with both facts in hand — that the run failed, and that
// we are leaving — so it is the one place that can tell the difference. The
// "cancelled" status already exists and already fires no failure alert; user
// cancellation has used it since the restore work.
//
// Deliberately narrow. It only ever downgrades a FAILED run, and only while
// shutting down, so a real failure that happens to land in the same second
// keeps its status. Errors are not inspected for cancellation: by the time
// BeginShutdown has cancelled the context, every failure from that run is
// downstream of it, and matching on error text would just be a second, weaker
// guess at something the flag already knows.
func (s *Service) shutdownStatus(status string) (string, string, bool) {
	if status != "failed" || !s.shuttingDown.Load() {
		return status, "", false
	}
	return "cancelled", store.ReasonShutdown, true
}

// stalledReason is the reason a backup the stall guard cancelled is recorded
// and reported with, and whether ctx was cancelled by it. A reason that already
// names the stall, as a ZFS run's does with its dataset, is kept.
func stalledReason(ctx context.Context, errMsg string) (string, bool) {
	stall := backup.StalledBy(ctx)
	switch {
	case stall == nil:
		return errMsg, false
	case strings.HasPrefix(errMsg, store.ReasonStalled):
		return errMsg, true
	}
	return stall.Error(), true
}

// withUnreadableNote adds what a successful backup left out to its notes. The
// snapshot exists, so the run succeeded, but a restore from it lacks those files,
// and its item's old backups stay until a complete one. It goes first because
// the run's tone is read from the first note.
func (s *Service) withUnreadableNote(status, note string, sum backup.Summary) string {
	if status != "success" || !sum.SawLess() {
		return note
	}
	notes := append(s.sawLessNotes(sum), store.NoteOlderBackupsKept)
	if note != "" {
		notes = append(notes, note)
	}
	return strings.Join(notes, "; ")
}

// sawLessNotes says what a backup left out, as its run lists it. A named folder
// already says what an empty backup would.
func (s *Service) sawLessNotes(sum backup.Summary) []string {
	var notes []string
	if sum.Missing != "" {
		notes = append(notes, store.NoteFoldersMissing+": "+s.hostPathsIn(sum.Missing))
	} else if sum.Emptied {
		notes = append(notes, store.NoteBackupEmpty)
	}
	if sum.Unreadable != "" {
		notes = append(notes, store.NoteFilesUnreadable+": "+s.hostPathsIn(sum.Unreadable))
	}
	return notes
}

func (r runsAdapter) Finish(runID, status string, sum backup.Summary, errMsg string) error {
	if r.svc != nil {
		stalled, isStall := stalledReason(r.ctx, errMsg)
		if newStatus, newMsg, changed := r.svc.shutdownStatus(status); changed {
			status, errMsg = newStatus, newMsg
		} else if status == "failed" && isStall {
			// The guard cancelled first; a cancel pressed while the run unwinds
			// came too late to be the reason.
			errMsg = stalled
		} else if status == "failed" && r.svc.backupWasCancelled(r.cancelKey) {
			// A user cancelled this backup (#200). The error in hand is the
			// context cancellation that followed, and recording it as a failure
			// would put a red row in Run History, count it on the dashboard and
			// fire an alert for something somebody asked for on purpose.
			//
			// As narrow as the shutdown relabel above, and for the same reason:
			// it only ever downgrades a FAILED run, and only one whose key was
			// actually marked. A real failure in a backup nobody cancelled keeps
			// its status. The error text is not consulted at all - by the time
			// the mark is set, every failure from that run is downstream of the
			// cancellation, and matching on text would be a weaker second guess
			// at something the mark already knows.
			status, errMsg = "cancelled", store.ReasonCancelled
		}
	}
	errMsg = r.svc.withUnreadableNote(status, errMsg, sum)
	return r.st.FinishRunMeasured(runID, status, sum.SnapshotID, sum.Bytes, errMsg, metricsOf(sum), sum.SelectionFP)
}

// startedRunsAdapter satisfies backup.Runs exactly like runsAdapter, except
// Start returns an ALREADY-obtained run id instead of starting a fresh run.
// Used by BackupVM (v8.0.0 VM service-layer integration, Task 2): the run id
// must be known BEFORE VMBackupDeps is built, to set RunTag =
// "vmrun:<runID>" (RunTag drives every restic tag the orchestrator builds —
// see VMBackupDeps.RunTag's doc comment — so it cannot be filled in only
// AFTER the orchestrator's own Runs.Start call, which is where the run id was
// generated before this adapter existed). BackupVM calls startRun itself up
// front and wraps the result in this adapter so the orchestrator's
// internal Start call is a no-op read rather than a second, orphaned run row;
// Finish still delegates to the real store, exactly like runsAdapter.
type startedRunsAdapter struct {
	st    *store.Repo
	runID string
	// svc: same role as runsAdapter.svc, and it has to be here too ([375]).
	// A VM backup is a backup, so a shutdown mid-run must read as an abort on
	// this path as well; the two adapters differ only in where the run id comes
	// from, never in what a finished run means.
	svc *Service
	// cancelKey: same role as runsAdapter.cancelKey (#200), and it has to be
	// here for the same reason the line above gives. A VM backup registers
	// "vm:<name>" like every other domain registers its own key, so a user who
	// cancels one must get the same "cancelled" row a cancelled folder backup
	// gets, not a red failure.
	cancelKey string
	// ctx is the backup's context, whose cause tells a stall apart.
	ctx context.Context
	// note joins the notes of a successful run.
	note string
}

var _ backup.Runs = startedRunsAdapter{}

func (r startedRunsAdapter) Start(string, string) (string, error) { return r.runID, nil }

func (r startedRunsAdapter) Finish(runID, status string, sum backup.Summary, errMsg string) error {
	// A VM left off stays on the row whatever else ended the backup.
	if r.svc != nil && !strings.HasPrefix(errMsg, backup.VMRestartFailed) {
		stalled, isStall := stalledReason(r.ctx, errMsg)
		if newStatus, newMsg, changed := r.svc.shutdownStatus(status); changed {
			status, errMsg = newStatus, newMsg
		} else if status == "failed" && isStall {
			errMsg = stalled
		} else if status == "failed" && r.svc.backupWasCancelled(r.cancelKey) {
			// See runsAdapter.Finish for the whole reasoning (#200). Repeated
			// rather than shared because these two adapters have deliberately
			// stayed separate types, and a helper taking (svc, status, key)
			// would read as indirection over three lines of condition.
			status, errMsg = "cancelled", store.ReasonCancelled
		}
	}
	errMsg = r.svc.withUnreadableNote(status, errMsg, sum)
	if status == "success" && r.note != "" {
		if errMsg == "" {
			errMsg = r.note
		} else {
			errMsg += "; " + r.note
		}
	}
	return r.st.FinishRunMeasured(runID, status, sum.SnapshotID, sum.Bytes, errMsg, metricsOf(sum), sum.SelectionFP)
}

// vmLeftOutNote says what a green backup of domain does not hold. Without it the
// run reads as if the whole VM could be brought back from it.
func vmLeftOutNote(domain virshcli.DomainInfo) string {
	var notes []string
	if domain.TPMLeftOut {
		notes = append(notes, store.NoteVMTPMLeftOut)
	}
	if len(domain.LeftOutDisks) > 0 {
		disks := make([]string, len(domain.LeftOutDisks))
		for i, d := range domain.LeftOutDisks {
			disks[i] = d.Dev + " (" + d.Kind + ")"
		}
		notes = append(notes, store.NoteVMDisksLeftOut+": "+strings.Join(disks, ", "))
	}
	return strings.Join(notes, "; ")
}

// sshZFSHost runs the zvol commands on the host over SSH, as virsh is run, so
// the container needs no zfs tools.
type sshZFSHost struct{ ssh HostSSH }

var _ backup.ZFSHost = sshZFSHost{}

// zvolDeviceWait bounds how long the /dev link of a new zvol may take to
// appear.
const zvolDeviceWait = 30 * time.Second

func (h sshZFSHost) SnapshotCreate(ctx context.Context, dataset, snapName string) error {
	_, err := h.ssh.Run(ctx, virshcli.ZFSSnapshotArgs(dataset, snapName)...)
	return err
}

func (h sshZFSHost) Snapshots(ctx context.Context, dataset string) ([]backup.ZFSSnapshot, error) {
	out, err := h.ssh.Run(ctx, virshcli.ZFSSnapshotClonesArgs(dataset)...)
	if err != nil {
		return nil, err
	}
	var snaps []backup.ZFSSnapshot
	for line := range strings.Lines(out) {
		name, clones, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if !ok {
			continue
		}
		snap := backup.ZFSSnapshot{Name: name}
		if clones != "-" && clones != "" {
			snap.Clones = strings.Split(clones, ",")
		}
		snaps = append(snaps, snap)
	}
	return snaps, nil
}

func (h sshZFSHost) Clone(ctx context.Context, snapshot, clone string) error {
	_, err := h.ssh.Run(ctx, virshcli.ZFSCloneArgs(snapshot, clone)...)
	return err
}

func (h sshZFSHost) Destroy(ctx context.Context, name string) error {
	_, err := h.ssh.Run(ctx, virshcli.ZFSDestroyArgs(name)...)
	return err
}

func (h sshZFSHost) VolSize(ctx context.Context, dataset string) (int64, bool, error) {
	pool, _, _ := strings.Cut(dataset, "/")
	out, err := h.ssh.Run(ctx, virshcli.ZFSListVolumesArgs(pool)...)
	if err != nil {
		return 0, false, err
	}
	for line := range strings.Lines(out) {
		name, size, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if !ok || name != dataset {
			continue
		}
		n, err := strconv.ParseInt(size, 10, 64)
		if err != nil {
			return 0, false, fmt.Errorf("size of %s: %w", dataset, err)
		}
		return n, true, nil
	}
	return 0, false, nil
}

// zfsSpace is how much room ZFS has for a dataset and whether it is a zvol.
type zfsSpace struct {
	volume    bool
	available int64
}

// Space reads every filesystem and zvol on the host by name.
func (h sshZFSHost) Space(ctx context.Context) (map[string]zfsSpace, error) {
	out, err := h.ssh.Run(ctx, virshcli.ZFSListSpaceArgs()...)
	if err != nil {
		return nil, err
	}
	space := map[string]zfsSpace{}
	for line := range strings.Lines(out) {
		f := strings.Split(strings.TrimSpace(line), "\t")
		if len(f) != 3 {
			continue
		}
		avail, err := strconv.ParseInt(f[2], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("available space of %s: %w", f[0], err)
		}
		space[f[0]] = zfsSpace{volume: f[1] == "volume", available: avail}
	}
	return space, nil
}

func (h sshZFSHost) CreateVolume(ctx context.Context, dataset string, size int64) error {
	_, err := h.ssh.Run(ctx, virshcli.ZFSCreateVolumeArgs(dataset, size)...)
	return err
}

func (h sshZFSHost) SetVolSize(ctx context.Context, dataset string, size int64) error {
	_, err := h.ssh.Run(ctx, virshcli.ZFSSetVolSizeArgs(dataset, size)...)
	return err
}

func (h sshZFSHost) ReadVolume(ctx context.Context, dataset string) (io.ReadCloser, func() error, error) {
	dev := virshcli.ZvolDevPath(dataset)
	if err := h.awaitDevice(ctx, dev); err != nil {
		return nil, nil, err
	}
	return h.ssh.StreamCommand(ctx, virshcli.ReadDeviceArgs(dev)...)
}

func (h sshZFSHost) WriteVolume(ctx context.Context, rd io.Reader, dataset string) error {
	dev := virshcli.ZvolDevPath(dataset)
	if err := h.awaitDevice(ctx, dev); err != nil {
		return err
	}
	return h.ssh.RunWithStdin(ctx, rd, virshcli.WriteDeviceArgs(dev)...)
}

// awaitDevice waits until udev is done with a zvol that may have just been
// created. Until then the /dev link can be missing, and a clone destroyed
// while udev still probes it fails with "dataset is busy". The settle is
// best effort, since the device check after it is what counts.
func (h sshZFSHost) awaitDevice(ctx context.Context, dev string) error {
	_, _ = h.ssh.Run(ctx, virshcli.UdevSettleArgs()...)
	deadline := time.Now().Add(zvolDeviceWait)
	for {
		if _, err := h.ssh.Run(ctx, virshcli.BlockDeviceExistsArgs(dev)...); err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%s did not appear on the host", dev)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// resticZvolAdapter wraps a ResticEngine + Mode to satisfy backup.ZvolRestic
// for the zvol stdin backup/restore path, mirroring resticAdapter's exact
// float64-BytesAdded -> int64-Bytes conversion. Kept as its own small type
// since backup.ZvolRestic is deliberately separate from backup.Restic (see
// its doc comment: file-backed disk backup/restore never needs stdin
// streaming) — v8.0.0 VM service-layer integration, Task 2.
type resticZvolAdapter struct {
	engine ResticEngine
	mode   restic.Mode
	// extraTags go on every snapshot the adapter writes, after the
	// orchestrator's own.
	extraTags []string
}

var _ backup.ZvolRestic = (*resticZvolAdapter)(nil)

func (a *resticZvolAdapter) BackupStdin(ctx context.Context, repo string, rd io.Reader, path string, tags []string) (backup.Summary, error) {
	sum, err := a.engine.BackupStdin(ctx, repo, rd, path, withTags(tags, a.extraTags), a.mode)
	if err != nil {
		return backup.Summary{}, err
	}
	return backupSummaryFrom(sum), nil
}

func (a *resticZvolAdapter) DumpTo(ctx context.Context, repo, snapshotID, path string, w io.Writer) error {
	return a.engine.DumpRaw(ctx, repo, snapshotID, path, w, a.mode)
}

// ---------------------------------------------------------------------------
// VM service methods
// ---------------------------------------------------------------------------

// vmDefinition is the recreate recipe persisted at VM backup time so restore
// works even after the VM has been deleted or BombVault's /config is lost
// (full DR). It carries container-visible paths so the restore orchestrator
// can pass them directly to restic.
type vmDefinition struct {
	DomainXML string   `json:"domain_xml"`
	DiskPaths []string `json:"disk_paths"` // container-visible absolute paths (under the Host Data mount)
	// Backing is the qcow2 backing chain of the disks that have one. Its
	// files go into the backup beside the disks, and a restore elsewhere
	// points each copy at the copy below it.
	Backing []vmBacking `json:"backing,omitempty"`
	// SnapshotDB is Unraid's record of the VM's snapshots, read over SSH as
	// NVRAM is, for a VM whose disks have a backing chain.
	SnapshotDB []byte `json:"snapshot_db,omitempty"`
	// NVRAM travels in the definition (read/written over SSH), NOT via a libvirt
	// mount. NVRAMHostPath is the host path from the domain XML; NVRAMBytes is the
	// captured var store (base64 in JSON). Empty for BIOS VMs or when SSH capture
	// failed — EnsureNVRAMTemplate then regenerates on restore.
	NVRAMHostPath string `json:"nvram_host_path"`
	NVRAMBytes    []byte `json:"nvram_bytes,omitempty"`
	// TPMBytes is the captured vTPM state, read/written over SSH the SAME way
	// as NVRAMBytes above (v8.0.0 VM service-layer integration, Task 2) — see
	// BackupVM's inline TPM read and prepareRestoreVMForTarget's PreDefine
	// write-back. Unlike NVRAM, the TPM's host path is NOT persisted here — it
	// is re-derived from DomainXML (virshcli.ParseDomain's TPMPath) at both
	// backup and restore time, since it is a stable property of the domain
	// definition itself, not something restore ever remaps (destBase's
	// cross-instance remap only rewrites file-disk sources and NVRAM — see
	// virshcli.RewriteDiskSources/RewriteNVRAM). Empty for a VM with no vTPM
	// (DomainInfo.TPMPath == "") or when SSH capture failed — a read failure
	// is non-fatal, exactly like NVRAM's.
	TPMBytes []byte `json:"tpm_bytes,omitempty"`
	Method   string `json:"method"`
	// WasAutostart is what versions that do not read Autostart restore. A
	// definition without Autostart holds true here whatever the flag was.
	WasAutostart bool `json:"was_autostart"`
	// Autostart is the VM's autostart flag at backup time, nil when it could
	// not be read or the backup is older.
	Autostart *bool `json:"autostart,omitempty"`
	// WasRunning is the VM's run state at backup time. A pointer so an OLD backup
	// (taken before this field existed) reads as nil = unknown, and restore then
	// falls back to booting the VM (the historical behaviour). A non-nil value is
	// honoured so restore mirrors the captured state, like containers do.
	WasRunning *bool `json:"was_running,omitempty"`
	// Aliases are the links the mirror records, as in containerDefinition.
	Aliases []definitionAlias `json:"aliases,omitempty"`
}

// VMView is the per-VM row returned by ListVMs.
type VMView struct {
	Name string `json:"name"`
	// LibvirtName is the raw libvirt domain name — vm.Name, NEVER
	// vm.FriendlyName — on every platform. It equals Name everywhere except
	// TrueNAS, where Name is instead the presentation-only friendly name (see
	// the isTrueNAS block in ListVMs). This is the ONLY field the frontend may
	// send back on a VM action call (backup/restore/snapshots/forget/method/
	// include/scheduleCadence/backup-order/DR-drill-target) — every such route
	// (see vmNameParam, internal/api/handlers.go) takes the path segment
	// literally and hands it straight to virsh, with zero resolution. Name is
	// display-only; sending it as an identifier is exactly the bug this field
	// fixes (a TrueNAS user's Backup Now / Restore / Forget / etc. silently
	// targeting a domain name virsh has never heard of).
	LibvirtName       string `json:"libvirtName"`
	State             string `json:"state"`
	Method            string `json:"method"`
	IncludeInSchedule bool   `json:"includeInSchedule"`
	LastBackup        *int64 `json:"lastBackup"`
	LastBackupStarted *int64 `json:"lastBackupStarted"`
	// ScheduleCadence is the VM's optional per-item schedule override (#121); ""
	// means it follows the VMs domain schedule.
	ScheduleCadence string        `json:"scheduleCadence"`
	Placement       placementView `json:"placement"`
	// RenameFrom and RenameReason suggest a rename: they are set on a live VM
	// with no backups of its own whose libvirt UUID matches a not-installed
	// entry's. They match containerView's fields so the frontend treats both
	// alike.
	RenameFrom   string `json:"renameFrom"`
	RenameReason string `json:"renameReason"`
	// AliasConflicts are the former names of this entry that are live domains
	// again, alphabetically, as in containerView.
	AliasConflicts []string `json:"aliasConflicts"`
	// Aliases are the libvirt names this entry had before, oldest link first.
	Aliases []string `json:"aliases"`
	// BlockBackup is the changed-block switch. BlockMode and BlockReason say
	// how the last backup read the disks while it is on: "changed", "full"
	// or "classic", with a reason code for the latter two.
	BlockBackup bool   `json:"blockBackup"`
	BlockMode   string `json:"blockMode"`
	BlockReason string `json:"blockReason"`
	// homeBackups is how many backups the listing found at the VM's home, nil
	// when the home was not listed.
	homeBackups *int
}

// vmUUID returns tg's libvirt UUID. An empty column is filled from the saved
// domain XML and stored, because the migration that added the column cannot
// parse XML. A definition that yields no UUID returns "" and writes nothing.
func (s *Service) vmUUID(tg store.VMTarget) string {
	if tg.UUID != "" {
		return tg.UUID
	}
	uuid := definitionUUID(tg.Definition)
	if uuid == "" {
		return ""
	}
	if err := s.store.SetVMUUID(tg.Name, uuid); err != nil {
		log.Printf("api: vmUUID: backfill %q: %v", tg.Name, err) //nolint:gosec // G706: %q-quoted
	}
	return uuid
}

// definitionUUID is the libvirt UUID in the domain XML of a stored VM
// definition, "" when it names none or does not parse.
func definitionUUID(definition string) string {
	var def vmDefinition
	if err := json.Unmarshal([]byte(definition), &def); err != nil {
		return ""
	}
	info, err := virshcli.ParseDomain(def.DomainXML)
	if err != nil {
		return ""
	}
	return info.UUID
}

// vmDisplayName is the name a VM is shown under: its libvirt name everywhere
// but on TrueNAS, where libvirt names are ids and FriendlyName resolves them.
func vmDisplayName(vm virshcli.VMInfo, trueNAS bool) string {
	if trueNAS {
		return vm.FriendlyName
	}
	return vm.Name
}

// ListVMs returns all known VMs (from virsh) merged with the DB targets.
// VMs with no virsh entry but with backup history appear as state="not-installed".
func (s *Service) ListVMs(ctx context.Context) ([]VMView, error) {
	views, _, err := s.listVMs(ctx, true)
	return views, err
}

// listVMs is ListVMs. Without needHost, libvirt not answering is no error:
// every stored entry then gets a row with an empty state, and answered is
// false.
func (s *Service) listVMs(ctx context.Context, needHost bool) (views []VMView, answered bool, err error) {
	// Only reach libvirt over SSH when the VMs domain is enabled. The dashboard
	// calls this on every GUI load; for users who don't back up VMs at all, an
	// unconditional virsh-over-SSH connect spams the container log with
	// "could not resolve hostname / connection reset" errors (forum: BJZwart).
	// Stored VM targets are still listed (as orphans) — only the live enumeration
	// is skipped.
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, false, fmt.Errorf("read settings: %w", err)
	}
	var infos []virshcli.VMInfo
	answered = true
	if settings.VMsEnabled {
		infos, err = s.virsh.List(ctx)
		if err != nil {
			if needHost {
				return nil, false, fmt.Errorf("list vms: virsh: %w", err)
			}
			log.Printf("api: list vms: the VM list is unavailable: %v", err)
			answered = false
		}
	}
	targets, _ := s.store.ListVMTargets()
	blockRows, bErr := s.store.ListVMBlockBackups()
	if bErr != nil {
		log.Printf("api: list vms: changed-block settings: %v", bErr)
	}
	withBlocks := func(v *VMView, targetID string) {
		if b := blockRows[targetID]; b.Enabled {
			v.BlockBackup, v.BlockMode, v.BlockReason = true, b.LastMode, b.LastReason
		}
	}
	byName := make(map[string]store.VMTarget, len(targets))
	for _, t := range targets {
		byName[t.Name] = t
	}

	// displayName is the raw libvirt name for every platform except TrueNAS,
	// where it is the presentation-only virshcli.VMInfo.FriendlyName
	// (resolves the bare UUID libvirt uses for domain names on TrueNAS 26 to
	// something readable). Gated explicitly on Kind() per the gotcha
	// documented on FriendlyName (internal/virshcli/types.go): the
	// classifier that populates it is shape-based, not platform-gated, so a
	// non-TrueNAS host must never trust it even when it happens to differ
	// from Name. vm.Name — never FriendlyName — is still used below for the
	// byName lookup and stays the identifier everywhere else in this file.
	isTrueNAS := s.platformFn().Kind() == platform.KindTrueNAS

	live := make(map[string]bool, len(infos))
	for _, vm := range infos {
		live[vm.Name] = true
	}

	// A failed alias read only drops the conflict warnings and aliases: a
	// missing warning does less harm than a VM list that does not load.
	var formerNames, aliasConflicts aliasIndex
	if aliases, aErr := s.store.ListAliases("vm"); aErr != nil {
		log.Printf("api: list vms: alias conflict check: %v", aErr)
	} else {
		formerNames = newAliasIndex(aliases)
		aliasConflicts = liveFormerNames(aliases, live)
	}

	var orphanTargets []store.VMTarget
	for _, t := range targets {
		if !live[t.Name] {
			orphanTargets = append(orphanTargets, t)
		}
	}

	// One listing dates every row and tells the rename pass whether a live VM
	// has backups under its own name; a failed read keeps that pass from
	// guessing, as on the container list. With no VM and no entry there is
	// nothing to date.
	var snapTimes map[string]int64
	var homeCounts backupCounts
	snapTimesFailed := false
	if len(infos) > 0 || len(targets) > 0 {
		if m, c, sErr := s.LatestVMBackupTimes(ctx); sErr != nil {
			log.Printf("api: list vms: latest backup times: %v", sErr)
			snapTimesFailed = true
		} else {
			snapTimes, homeCounts = m, c
		}
	}

	views = make([]VMView, 0, len(infos)+len(targets))
	viewIndex := make(map[string]int, len(infos)) // live rows only
	hasOwnBackup := make(map[string]bool, len(infos))
	for _, vm := range infos {
		v := VMView{Name: vmDisplayName(vm, isTrueNAS), LibvirtName: vm.Name, State: vm.State, Method: "graceful", AliasConflicts: []string{}, Aliases: []string{}}
		var run *store.Run
		if t, ok := byName[vm.Name]; ok {
			v.AliasConflicts = aliasConflicts.of(t.ID)
			v.Aliases = formerNames.of(t.ID)
			v.Method = t.Method
			v.IncludeInSchedule = t.IncludeInSchedule
			v.ScheduleCadence = t.ScheduleCadence
			withBlocks(&v, t.ID)
			run, _ = s.store.LastSuccessfulBackup(t.ID)
		}
		home, hErr := s.primaryRepo(settings, "vms", vm.Name)
		unlisted := snapTimesFailed || (hErr == nil && restic.IsRemoteRepo(home))
		v.LastBackup, v.LastBackupStarted = lastBackupDate(run, snapTimes[vm.Name], unlisted)
		v.homeBackups = homeCounts.at(home, vm.Name)
		hasOwnBackup[vm.Name] = v.LastBackup != nil
		viewIndex[vm.Name] = len(views)
		views = append(views, v)
	}

	if !snapTimesFailed {
		for liveName, cand := range s.vmRenameHints(ctx, infos, orphanTargets, hasOwnBackup) {
			if idx, ok := viewIndex[liveName]; ok {
				views[idx].RenameFrom = cand.OldName
				views[idx].RenameReason = cand.Reason
			}
		}
	}

	// Orphans: targets whose VM is not defined on the host.
	for _, t := range orphanTargets {
		v := VMView{Name: t.Name, LibvirtName: t.Name, State: "not-installed", Method: t.Method, IncludeInSchedule: t.IncludeInSchedule, ScheduleCadence: t.ScheduleCadence, AliasConflicts: aliasConflicts.of(t.ID), Aliases: formerNames.of(t.ID)}
		if !answered {
			v.State = ""
			withBlocks(&v, t.ID)
		}
		run, _ := s.store.LastSuccessfulBackup(t.ID)
		home, hErr := s.primaryRepo(settings, "vms", t.Name)
		unlisted := snapTimesFailed || (hErr == nil && restic.IsRemoteRepo(home))
		v.LastBackup, v.LastBackupStarted = lastBackupDate(run, snapTimes[t.Name], unlisted)
		v.homeBackups = homeCounts.at(home, t.Name)
		views = append(views, v)
	}
	return views, answered, nil
}

// BackupVM orchestrates a full VM backup: resolve repo + mode, ensure repo,
// dump XML, parse domain, translate paths, upsert VM target, run orchestrator.
// leftoverOverlayDevices returns the target devices of any writable disk whose
// source is a leftover BombVault live-snapshot overlay (a "*.bombvault-tmp" file)
// left by a previously interrupted live backup. Such an overlay blocks the next
// snapshot ("…already exists…") and, if left in place, would make a backup
// capture only the overlay and not its base disk. Matching on BombVault's own
// snapshot name is unambiguous — never a cdrom or a user's manual snapshot.
func leftoverOverlayDevices(d virshcli.DomainInfo) []string {
	// libvirt names a snapshot-create-as overlay "<base>.<snapname>", so our
	// leftover is exactly a "*.bombvault-tmp" file. Match the suffix (not a bare
	// substring) so a legit disk whose PATH merely contains the name is not hit.
	suffix := "." + backup.LiveSnapshotName
	var devs []string
	for _, disk := range d.Disks {
		if strings.HasSuffix(disk.Source, suffix) {
			devs = append(devs, disk.Dev)
		}
	}
	return devs
}

// recoverLeftoverOverlay commits a leftover BombVault snapshot overlay back into
// its base BEFORE a backup, so the VM is on a clean disk chain (live snapshots
// work again and the backup captures the real base, not just the overlay). It is
// safe: it only ever commits a disk whose source is our own "*.bombvault-tmp".
// Returns the refreshed domain XML + parsed info. A no-leftover domain is
// returned unchanged. The VM must be running to active-commit; a shut-off VM
// with a leftover is an error the user must resolve (we won't silently start it).
func (s *Service) recoverLeftoverOverlay(ctx context.Context, name, xmlStr string, domain virshcli.DomainInfo) (string, virshcli.DomainInfo, error) {
	devs := leftoverOverlayDevices(domain)
	if len(devs) == 0 {
		return xmlStr, domain, nil
	}
	// Must be running to active-commit. Do NOT swallow the check error: a flaky
	// host must not be misread as "shut off" (which would send a confusing message
	// and could otherwise mask a real fault).
	running, aerr := s.virsh.IsActive(ctx, name)
	if aerr != nil {
		return xmlStr, domain, fmt.Errorf("backup vm: check running state for overlay recovery: %w", aerr)
	}
	if !running {
		return xmlStr, domain, fmt.Errorf("backup vm: %q is shut off but left on a BombVault snapshot overlay from an interrupted live backup; start it briefly so the overlay can be merged, then retry", name)
	}
	log.Printf("api: BackupVM: %q is on a leftover BombVault snapshot overlay (%v); committing it back before backup", name, devs) //nolint:gosec // G706: %q-quoted name
	for _, dev := range devs {
		if cErr := s.virsh.BlockCommitActivePivot(ctx, name, dev); cErr != nil {
			return xmlStr, domain, fmt.Errorf("backup vm: recover leftover snapshot overlay (%s): %w", dev, cErr)
		}
	}
	// Re-read the now-clean domain so we back up the real base disk, not the overlay.
	fresh, err := s.virsh.DumpXML(ctx, name)
	if err != nil {
		return xmlStr, domain, fmt.Errorf("backup vm: re-dumpxml after overlay recovery: %w", err)
	}
	freshDomain, err := virshcli.ParseDomain(fresh)
	if err != nil {
		return xmlStr, domain, fmt.Errorf("backup vm: parse domain after overlay recovery: %w", err)
	}
	// Verify the commit actually cleared the overlay; if libvirt reported success
	// but the chain is still dirty, fail with a precise message rather than letting
	// the next snapshot fail with an opaque "already exists".
	if still := leftoverOverlayDevices(freshDomain); len(still) > 0 {
		return xmlStr, domain, fmt.Errorf("backup vm: overlay recovery did not clear the snapshot overlay on %v for %q; resolve it manually", still, name)
	}
	return fresh, freshDomain, nil
}

// removeStrayOverlays deletes leftover BombVault live-snapshot overlay files
// ("*.bombvault-tmp") next to the VM's base disks. blockcommit --active --pivot
// merges an overlay back into its base and switches the VM onto the base, but
// does NOT delete the now-orphaned overlay file — so without this, EVERY
// successful live backup leaves one behind and the NEXT snapshot fails with
// "external snapshot file ... already exists". The caller MUST ensure the VM is
// on its base disks first (post-recovery / post-commit) so these files are never
// in use. Best-effort: failures are logged, never fatal.
//
// Only the overlay libvirt names after one of these disks is a candidate, and
// one that any VM lists as a disk stays: VMs that keep their disks in one
// folder would otherwise lose the overlay another VM still runs on after its
// own live backup was interrupted.
func (s *Service) removeStrayOverlays(ctx context.Context, diskPaths []string) {
	var stray []string
	for _, dp := range diskPaths {
		p := liveOverlayPath(dp)
		if fi, err := os.Lstat(p); err == nil && fi.Mode().IsRegular() && !slices.Contains(stray, p) { //nolint:gosec // G703: p is derived from a translated VM disk path
			stray = append(stray, p)
		}
	}
	if len(stray) == 0 {
		return
	}
	inUse, err := s.vmDiskSources(ctx)
	if err != nil {
		log.Printf("api: BackupVM: leaving the live-snapshot overlays %v, the disks of the other VMs could not be read: %v", stray, err)
		return
	}
	for _, p := range stray {
		if inUse[p] {
			log.Printf("api: BackupVM: keeping the live-snapshot overlay %q, a VM runs on it", path.Base(p)) //nolint:gosec // G706: %q-quoted
			continue
		}
		if rmErr := os.Remove(p); rmErr != nil { //nolint:gosec // G304: derived from a translated VM disk path; name has our fixed suffix
			log.Printf("api: BackupVM: could not remove stray overlay %q: %v", path.Base(p), rmErr) //nolint:gosec // G706: %q-quoted
		} else {
			log.Printf("api: BackupVM: removed stray live-snapshot overlay %q", path.Base(p)) //nolint:gosec // G706: %q-quoted
		}
	}
}

// liveOverlayPath is the file libvirt creates for a disk-only snapshot of the
// disk base: the file name loses its extension and takes the snapshot's name,
// so vdisk1.img gets vdisk1.bombvault-tmp beside it.
func liveOverlayPath(base string) string {
	dir, file := path.Split(base)
	if i := strings.LastIndex(file, "."); i >= 0 {
		file = file[:i]
	}
	return dir + file + "." + backup.LiveSnapshotName
}

// vmDiskSources returns the file disks of every defined VM as container
// paths, as their current definitions name them.
func (s *Service) vmDiskSources(ctx context.Context) (map[string]bool, error) {
	vms, err := s.virsh.List(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, vm := range vms {
		xmlStr, err := s.virsh.DumpXML(ctx, vm.Name)
		if err != nil {
			return nil, fmt.Errorf("read the definition of %s: %w", vm.Name, err)
		}
		domain, err := virshcli.ParseDomain(xmlStr)
		if err != nil {
			return nil, fmt.Errorf("parse the definition of %s: %w", vm.Name, err)
		}
		for _, d := range domain.Disks {
			if cp, ok := s.toContainerPath(d.Source); ok {
				out[path.Clean(cp)] = true
			}
		}
	}
	return out, nil
}

// vmDiskContainerPaths is where restic reads the file disks of domain through
// the Host Data mount, the paths a VM definition stores. A domain with no disk
// at all, or with a file disk outside the mount, is an error: a snapshot of it
// would restore nothing. Zvol disks are backed up on their own path and need
// no entry here, so a domain with only those gets an empty list.
func (s *Service) vmDiskContainerPaths(name string, domain virshcli.DomainInfo) ([]string, error) {
	if len(domain.DiskPaths) == 0 && len(domain.BlockDisks) == 0 {
		return nil, fmt.Errorf("no disk paths found in domain XML for %q", name)
	}
	diskPaths := make([]string, 0, len(domain.DiskPaths))
	for _, hp := range domain.DiskPaths {
		cp, ok := s.toContainerPath(hp)
		if !ok {
			return nil, fmt.Errorf("disk %q is not under the host mount and can't be reached for backup. The VM disk must live under your Host Data mount (/mnt)", hp)
		}
		diskPaths = append(diskPaths, cp)
	}
	return diskPaths, nil
}

func (s *Service) BackupVM(ctx context.Context, name string) (_ backup.Summary, retErr error) {
	// Survive the client that triggered it disconnecting (see Backup): detach from
	// the request's cancellation with a generous hard cap.
	ctx, cancel := backupHoldCtx(ctx)
	defer cancel()
	s.registerBackupCancel(ctx, "vm:"+name, cancel) // reachable by shutdown ([375])
	defer s.endBackupCancel("vm:"+name, &retErr)
	defer s.lockDomain("vms")() // serialise per repo; blocks maintenance ops meanwhile
	// Whether this attempt succeeds or not: a backup that failed on a full disk
	// is the reading the capacity rule most needs.
	defer s.sampleVolumesFor(ctx, "vms")

	// Everything down to the orchestrator returns before any run is recorded,
	// so a failure there would leave the card that started this backup waiting
	// for one. Record it as Backup does; a VM that is not defined on the host
	// is a skip, not a failure, and so is one whose section was given no
	// place, which a press by hand is refused before it starts.
	var targetID string
	if tg, tErr := s.store.GetVMTargetByName(name); tErr == nil {
		targetID = tg.ID
	}
	orchestrated := false
	defer func() {
		if retErr != nil && !orchestrated && !errors.Is(retErr, backup.ErrVMNotInstalled) && !errors.Is(retErr, ErrNoPlace) {
			// A VM that fails on its first backup has no row yet, and without
			// one the failure would not show in the history.
			if targetID == "" {
				if tg, uErr := s.store.UpsertVMTarget(store.VMTarget{Name: name, Method: "graceful"}); uErr == nil {
					targetID = tg.ID
				}
			}
			s.recordPreflightFailure(ctx, "BackupVM", name, targetID, retErr)
		}
	}()
	settings, err := s.store.GetSettings()
	if err != nil {
		return backup.Summary{}, fmt.Errorf("read settings: %w", err)
	}
	item := store.ItemRef{Domain: "vms", Key: name}
	step, err := s.prepareHome(ctx, settings, item)
	if err != nil {
		return backup.Summary{}, err
	}

	// Pin the host key before any virsh-over-SSH call (libvirt's qemu+ssh won't
	// self-populate known_hosts). Best-effort: a failure here surfaces again on
	// the virsh call below with full context.
	if s.ssh != nil {
		if err := s.ssh.EnsureKnownHost(ctx); err != nil {
			return backup.Summary{}, fmt.Errorf("backup vm: ssh: %w", err)
		}
	}

	// Capture the domain XML and parse disk/NVRAM paths.
	xmlStr, err := s.virsh.DumpXML(ctx, name)
	if err != nil {
		// The host no longer defines this domain (deleted, or an undefined
		// template). A scheduled target can outlive the VM, so skip it with an
		// info log and a sentinel instead of failing — the scheduler treats
		// ErrVMNotInstalled as a skip, so the nightly job no longer errors/spams.
		// Returns before any run is recorded or failure notification is sent.
		if virshcli.IsNotFound(err) {
			log.Printf("api: BackupVM: skipping %q — not defined on the host (not installed; backups only)", name) //nolint:gosec // G706: name is %q-quoted
			return backup.Summary{}, backup.ErrVMNotInstalled
		}
		return backup.Summary{}, fmt.Errorf("backup vm: dumpxml: %w", err)
	}
	domain, err := virshcli.ParseDomain(xmlStr)
	if err != nil {
		return backup.Summary{}, fmt.Errorf("backup vm: parse domain: %w", err)
	}

	// If the VM is still on a leftover BombVault snapshot overlay from a previously
	// interrupted live backup, commit it back first so live snapshots work again
	// and we back up the real base disk (not just the overlay). No-op otherwise.
	xmlStr, domain, err = s.recoverLeftoverOverlay(ctx, name, xmlStr, domain)
	if err != nil {
		// A VM left on an overlay needs someone to act, so this failure is sent
		// as a message as well; BackupVM's finisher records the run.
		s.notifyBackup(ctx, "VM", name, "", false, backup.Summary{}, err)
		return backup.Summary{}, err
	}

	diskPaths, err := s.vmDiskContainerPaths(name, domain)
	if err != nil {
		return backup.Summary{}, fmt.Errorf("backup vm: %w", err)
	}
	backing, err := s.vmBackingChains(domain)
	if err != nil {
		return backup.Summary{}, fmt.Errorf("backup vm: %w", err)
	}

	// The VM is now guaranteed on its base disks (recoverLeftoverOverlay committed
	// any overlay). Delete stray "*.bombvault-tmp" overlay files left behind by a
	// previous live backup, otherwise the next snapshot-create fails "already
	// exists". This recovers a VM already stuck in that state.
	s.removeStrayOverlays(ctx, diskPaths)

	// NVRAM (UEFI var store) lives under /etc/libvirt on the host. Read it over
	// SSH and keep it IN the definition (no mount, no restic staging). On restore
	// it is written back over SSH; if it is missing, EnsureNVRAMTemplate
	// regenerates it from the OVMF master. A read failure is non-fatal.
	var nvramBytes []byte
	if domain.NVRAMPath != "" && s.ssh != nil {
		if b, rerr := s.ssh.ReadFile(ctx, domain.NVRAMPath); rerr == nil {
			nvramBytes = b
		} else {
			nvramBytes = s.storedVMDefinition(name).NVRAMBytes
			log.Printf("api: BackupVM: WARN NVRAM read over SSH failed for %q (%v). The disks are backed up, and a restore gets the UEFI variables of the last backup that could read them, or else regenerates them from the firmware template", name, rerr) //nolint:gosec // G706: name is %q-quoted
		}
	}

	// TPM (vTPM) state is captured the same way as NVRAM above: read over SSH
	// from domain.TPMPath and kept in the definition. It is skipped when TPMPath
	// is "", which vmLeftOutNote reports for a <tpm> element without a path.
	var tpmBytes []byte
	if domain.TPMPath != "" && s.ssh != nil {
		if b, rerr := s.ssh.ReadFile(ctx, domain.TPMPath); rerr == nil {
			tpmBytes = b
		} else {
			tpmBytes = s.storedVMDefinition(name).TPMBytes
			log.Printf("api: BackupVM: WARN TPM state read over SSH failed for %q (%v). The disks are backed up, and a restore gets the TPM state of the last backup that could read it, or else starts with an empty vTPM", name, rerr) //nolint:gosec // G706: name is %q-quoted
		}
	}

	// A chain built by hand has no record, so a failed read is no warning.
	var snapshotDB []byte
	if len(backing) > 0 && s.ssh != nil && s.platformFn().Kind() == platform.KindUnraid {
		if b, rerr := s.ssh.ReadFile(ctx, unraidSnapshotDB(name)); rerr == nil {
			snapshotDB = b
		} else {
			log.Printf("api: BackupVM: %q has a backing chain but no snapshot list of Unraid's could be read: %v", name, rerr) //nolint:gosec // G706: %q-quoted
		}
	}

	// Block-device-backed (zvol) disks go through a SEPARATE backup mechanism
	// (BackupZvolDisk, wired via deps.BlockDisks/ZFSHost/ZvolRestic below)
	// since restic cannot back up a raw block device by path. Each entry's ZFS
	// dataset is resolved from its /dev/zvol/<pool>/<dataset> source path —
	// exactly like the disk-outside-the-host-mount check above, a block
	// device this mechanism cannot reach fails the whole backup rather than
	// silently producing an incomplete one (v8.0.0 VM service-layer
	// integration, Task 2).
	var vmBlockDisks []backup.VMBlockDisk
	for _, bd := range domain.BlockDisks {
		dataset, ok := virshcli.ZvolDatasetFromDevPath(bd.Source)
		if !ok {
			return backup.Summary{}, fmt.Errorf("backup vm: block-device disk %q (%s) is not a recognizable ZFS zvol and can't be reached for backup", bd.Dev, bd.Source)
		}
		vmBlockDisks = append(vmBlockDisks, backup.VMBlockDisk{Dataset: dataset, Dev: bd.Dev})
	}
	if len(vmBlockDisks) > 0 && s.ssh == nil {
		return backup.Summary{}, fmt.Errorf("backup vm: %q has block-device (zvol) disks but no SSH host connection is configured, and zvol backup requires SSH", name)
	}

	var autostart *bool
	if r, ok := s.virsh.(interface {
		AutostartEnabled(ctx context.Context, name string) (bool, error)
	}); ok {
		if on, aErr := r.AutostartEnabled(ctx, name); aErr == nil {
			autostart = &on
		} else {
			log.Printf("api: BackupVM: read the autostart setting of %q: %v", name, aErr) //nolint:gosec // G706: %q-quoted
		}
	}

	// Get method from existing target (default graceful).
	method := "graceful"
	if existing, tErr := s.store.GetVMTargetByName(name); tErr == nil {
		method = existing.Method
	}

	// Store the PERSISTENT (inactive) definition for restore so a live-snapshot
	// restore does not re-pin transient/hot-plugged devices (e.g. a guest USB
	// manager's serial stick) that the guest re-adds itself on boot. Fall back to
	// the live XML if --inactive is unavailable.
	defXML := xmlStr
	if inactive, ierr := s.virsh.DumpXMLInactive(ctx, name); ierr == nil && strings.TrimSpace(inactive) != "" {
		defXML = inactive
	}
	// Capture the run-state so restore can mirror it (like containers). Best-effort:
	// a probe failure just leaves it unrecorded (nil) and restore falls back to
	// booting. The VM is still in its original state here (the backup stops/snapshots
	// it later, in the orchestrator).
	var wasRunning *bool
	if running, aerr := s.virsh.IsActive(ctx, name); aerr == nil {
		wasRunning = &running
	}
	def := vmDefinition{
		DomainXML:     defXML,
		DiskPaths:     diskPaths,
		Backing:       backing,
		SnapshotDB:    snapshotDB,
		NVRAMHostPath: domain.NVRAMPath,
		NVRAMBytes:    nvramBytes,
		TPMBytes:      tpmBytes,
		Method:        method,
		WasAutostart:  autostart == nil || *autostart,
		Autostart:     autostart,
		WasRunning:    wasRunning,
	}
	defBytes, _ := json.Marshal(def)

	if step, err = s.recordHome(ctx, settings, item, step); err != nil {
		return backup.Summary{}, err
	}
	repo, mode := step.repo, step.mode

	tg, err := s.store.UpsertVMTarget(store.VMTarget{
		Name: name, Method: method, Definition: string(defBytes), UUID: domain.UUID,
	})
	if err != nil {
		return backup.Summary{}, fmt.Errorf("upsert vm target: %w", err)
	}

	// Every writable disk gets an overlay in a live snapshot, so every one must be
	// committed back afterwards (not just the first).
	var commitDevs []string
	for _, disk := range domain.Disks {
		commitDevs = append(commitDevs, disk.Dev)
	}

	// As in Backup, an alias read failure costs this one backup its formerly:
	// tags and the mirror update, not the backup itself.
	aliases, aliasErr := s.store.TargetAliasesWithDefinitions("vm", tg.ID)
	if aliasErr != nil {
		log.Printf("api: backup vm: aliases of %q: %v", name, aliasErr) //nolint:gosec // G706: %q-quoted
	}

	// A zvol disk is part of what this VM covers just as much as a file-backed
	// one, so dropping either has to move the fingerprint.
	files := append(slices.Clone(diskPaths), backingFiles(backing, diskPaths)...)
	sources := slices.Clone(files)
	for _, bd := range vmBlockDisks {
		sources = append(sources, bd.Dataset)
	}
	selectionFP := selectionFingerprint(itemSelection{
		Kind:     "vm",
		Paths:    sources,
		Excludes: domain.SkipSnapshotDevs,
	})
	deps := backup.VMBackupDeps{
		Name:             name,
		FormerNames:      aliasOldNames(aliases),
		DiskPaths:        files,
		DiskDevice:       domain.DiskDevice,
		CommitDevs:       commitDevs,
		SkipSnapshotDevs: domain.SkipSnapshotDevs,
		RepoPath:         repo,
		TargetID:         tg.ID,
		DataDir:          s.cfg.DataDir,
		VM:               s.virsh,
		Restic:           &resticAdapter{engine: step.engine, mode: mode, selectionFP: selectionFP, extraTags: withTags(s.directTags(settings, "vms", repo), beforeRestoreTags(ctx))},
		BlockDisks:       vmBlockDisks,
		ZFSHost:          sshZFSHost{ssh: s.ssh},
		ZvolRestic:       &resticZvolAdapter{engine: step.engine, mode: mode, extraTags: withTags(s.directTags(settings, "vms", repo), beforeRestoreTags(ctx))},
		DomainXML:        defXML,
		Restarts:         vmRestarts{st: s.store},
	}
	// With changed-block backups on, a running VM with qcow2 disks is read
	// through the libvirt backup API instead; anything else keeps the method.
	blockCfg, bErr := s.store.GetVMBlockBackup(tg.ID)
	if bErr != nil {
		log.Printf("api: backup vm: read changed-block setting of %q: %v", name, bErr) //nolint:gosec // G706: %q-quoted
	}
	var blockPlan vmBlockPlan
	if blockCfg.Enabled {
		blockPlan = s.planBlockBackup(ctx, name, domain, diskPaths, len(vmBlockDisks))
	}

	live := false
	if method == "live" {
		// Live snapshot only works on a RUNNING VM (blockcommit --active --pivot
		// needs an active domain). A shut-off VM is backed up by graceful — which for
		// an already-off VM just backs up the disks and leaves it off (no shutdown).
		// Do NOT swallow the check error: a flaky host must never be misread as
		// "not running" and silently downgrade a live VM to a shutdown backup.
		running, aerr := s.virsh.IsActive(ctx, name)
		if aerr != nil {
			e := fmt.Errorf("backup vm: check running state: %w", aerr)
			s.notifyBackup(ctx, "VM", name, "", false, backup.Summary{}, e)
			return backup.Summary{}, e
		}
		if running {
			live = true
		} else {
			log.Printf("api: BackupVM: %q is not running; using graceful backup instead of live", name) //nolint:gosec // G706: %q-quoted
		}
	}

	// Start the run HERE (rather than let the orchestrator's own Runs.Start
	// call do it, as before) so the run id is known BEFORE the orchestrator
	// runs — RunTag must be set on deps before it is passed in (v8.0.0 VM
	// service-layer integration, Task 2; see startedRunsAdapter's doc
	// comment). Wrapping it in startedRunsAdapter means the orchestrator's own
	// Runs.Start call is a no-op read of this same id, not a second run row.
	runID, err := s.startRun(ctx, tg.ID, "backup")
	if err != nil {
		return backup.Summary{}, fmt.Errorf("backup vm: record run start: %w", err)
	}
	s.bindBackupRun("vm:"+name, runID)
	deps.Runs = startedRunsAdapter{st: s.store, runID: runID, svc: s, cancelKey: "vm:" + name, ctx: ctx, note: vmLeftOutNote(domain)}
	deps.LateShutdown = func() { go s.watchLateShutdown(name, runID) }
	// RunTag correlates every snapshot ONE backup invocation produces — only
	// meaningful (and only set) when this backup will actually produce MORE
	// than one restic snapshot (a file-only VM's single snapshot is already
	// unambiguously identified by its "vm:<name>" tag; adding a "vmrun:" tag
	// to it would just be permanent, purposeless noise on every VM snapshot
	// in the repo). Leaving it empty for a file-only VM also keeps that VM's
	// restic Backup call BYTE-IDENTICAL to before this task.
	if len(vmBlockDisks) > 0 {
		deps.RunTag = "vmrun:" + runID
	}

	vkey := "vm:" + name
	// Healthchecks /start ping: deferred to here, past every pre-flight early-return
	// (incl. the ErrVMNotInstalled skip), so the paired done/fail notifyBackup below
	// always follows (no dangling /start).
	s.notifyBackupStart(ctx, "VM")
	// The orchestrator records its own run from here on, so the finisher above
	// stands down.
	orchestrated = true
	bctx, startedAt := s.progBegin(ctx, vkey, "backup")
	deps.Step = s.backupStep(vkey)
	var sum backup.Summary
	classic := true
	if blockPlan.host != nil {
		var res backup.VMBlocksResult
		res, err = s.backupVMBlocks(bctx, name, tg, blockPlan, repo, mode, withTags(s.directTags(settings, "vms", repo), beforeRestoreTags(ctx)), deps.FormerNames, deps.Runs)
		var unavailable *backup.BlocksUnavailableError
		if errors.As(err, &unavailable) {
			log.Printf("api: backup vm: %q: %v; backing it up the classic way", name, err) //nolint:gosec // G706: %q-quoted
			blockPlan.reason = unavailable.Reason
		} else {
			classic = false
			sum = res.Summary
			if cfg, cErr := s.store.GetVMBlockBackup(tg.ID); cErr == nil && !cfg.Enabled {
				s.dropBlockCheckpoints(context.WithoutCancel(ctx), name)
			}
			if err == nil {
				s.recordBlockRun(tg.ID, res.Mode, res.Reason)
			}
		}
	}
	if classic {
		if live {
			sum, err = backup.BackupVMLive(bctx, deps)
		} else {
			sum, err = backup.BackupVMGraceful(bctx, deps)
		}
		if err == nil && blockCfg.Enabled {
			s.recordBlockRun(tg.ID, backup.BlocksModeClassic, blockPlan.reason)
		}
	}
	s.progEnd(vkey, "backup", err == nil, startedAt)
	s.notifyBackup(ctx, "VM", name, vkey, err == nil, sum, err)
	if err != nil {
		return backup.Summary{}, err
	}
	s.queueFirstProbe(tg.ID)
	// A successful live backup commits its overlay back into the base and pivots
	// the VM onto it, but leaves the orphaned overlay file behind — delete it so
	// the next snapshot doesn't fail "already exists". No-op after graceful.
	if live && classic {
		s.removeStrayOverlays(ctx, diskPaths)
	}
	// Mirror the definition (encrypted) onto the backup storage so a freshly
	// installed BombVault can rebuild this VM via DiscoverVMs after a database
	// loss — and so a VM deleted from the host stays restorable. Best-effort.
	// A failed alias read leaves it as it was, as in Backup.
	if aliasErr != nil {
		log.Printf("api: backup vm: WARN the stored definition of %q stays as it was, since its aliases could not be read", name) //nolint:gosec // G706: name is %q-quoted
	} else if wErr := s.writeVMDefToStorage(settings, name, repo, defBytes, aliases); wErr != nil {
		log.Printf("api: backup vm: WARN could not persist definition for %q to storage: %v", name, wErr) //nolint:gosec // G706: name is %q-quoted
	}
	// Retention runs once for the VM's identity, aliases included, and once per
	// zvol disk tag, so each disk's history ages as its own group. zvol tags
	// have no aliases: a VM with block disks is never offered a takeover.
	s.applyRetention(ctx, repo, settings, mode, s.vmIdentity(name), "vms", anomalyScope{Kind: anomalyScopeItem, ID: tg.ID})
	for _, bd := range vmBlockDisks {
		if bd.Dev == "" {
			continue // without a target dev it has no tag of its own and ages with "vm:<name>"
		}
		s.applyRetention(ctx, repo, settings, mode, tagIdentity("vm:"+name+":zvol:"+bd.Dev), "vms", anomalyScope{Kind: anomalyScopeItem, ID: tg.ID})
	}
	makeRepoReadable(repo, s.cfg.DataDir) // keep the local repo copyable off-box by a non-root user
	s.replicateOffsite(ctx, "vms", settings, repo, "vm:"+name)
	s.collectStatsAfterItem(ctx, "vms")
	s.checkPrimaryRemoteBudget(ctx, "vms", repo, settings)
	return sum, nil
}

// RestoreVM orchestrates a VM restore from a stored definition.
func (s *Service) RestoreVM(ctx context.Context, name, snapshotID string, confirm bool, source string, leaveStopped bool) error {
	plan, err := s.prepareRestoreVM(ctx, name, snapshotID, confirm, source)
	if err != nil {
		return err
	}
	return s.executeRestoreVM(ctx, name, plan, leaveStopped)
}

// vmRestorePlan carries everything prepareRestoreVM validated and resolved so
// the long-running execution can run detached from the request that asked for
// it (StartRestoreVM) while the sync RestoreVM path keeps identical behaviour.
type vmRestorePlan struct {
	repo         string
	mode         restic.Mode
	targetID     string
	snapshotID   string
	diskPaths    []string
	domainXML    string
	wasAutostart *bool
	// restoreDirs restores each snapshot subtree into a destination dir, for a
	// cross-instance restore or a snapshot from before a rename moved the disks.
	// Empty means each disk goes back to its own path.
	restoreDirs []backup.VMRestoreDir
	// wasRunning is the captured run state (nil = old backup with no recorded
	// state → boot after restore, the historical behaviour).
	wasRunning *bool
	preDefine  func(context.Context) error
	// blockDisks are the zvol disks, each with the image it is written from.
	blockDisks []backup.VMRestoreBlockDisk
	// images are the disks of a changed-block snapshot and where each goes.
	images []backup.VMRestoreImage
	// backing is the backing chain of the restored disks, as restored.
	backing []vmBacking
	// beside is set for a restore next to the original, which uses it in place
	// of the fields above that say where a disk goes.
	beside *vmBeside
}

// prepareRestoreVM performs ALL of a VM restore's validation and resolution
// synchronously — confirmation, snapshot-id guard + ownership, definition
// lookup, disk-path containment and the SSH host-key pin — so a bad request
// fails immediately with a clear error, BEFORE anything long-running starts.
// prepareRestoreVM resolves the settings-configured vms repo (local or
// off-site) and delegates to prepareRestoreVMIn. Request guards run here first
// so a bad request keeps failing with its own error before any resolution;
// prepareRestoreVMIn re-validates them (defense-in-depth for non-settings
// callers such as the foreign-repo session).
func (s *Service) prepareRestoreVM(ctx context.Context, name, snapshotID string, confirm bool, source string) (vmRestorePlan, error) {
	if !confirm {
		return vmRestorePlan{}, backup.ErrNotConfirmed
	}
	if snapshotID != "latest" && snapshotID != "" && !backup.ValidSnapshotID(snapshotID) {
		return vmRestorePlan{}, backup.ErrInvalidSnapshotID
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return vmRestorePlan{}, fmt.Errorf("read settings: %w", err)
	}
	repo, err := s.vmRepoForName(settings, name, source)
	if err != nil {
		return vmRestorePlan{}, err
	}
	return s.prepareRestoreVMIn(ctx, repoRef{repo: repo, mode: s.repoModeFor(settings, "vms", source, repo)}, name, snapshotID, confirm)
}

// prepareRestoreVMIn performs ALL of a VM restore's validation and resolution
// synchronously against an explicit repository, mirroring prepareRestoreIn.
func (s *Service) prepareRestoreVMIn(ctx context.Context, ref repoRef, name, snapshotID string, confirm bool) (vmRestorePlan, error) {
	if !confirm {
		return vmRestorePlan{}, backup.ErrNotConfirmed
	}
	// An explicit snapshot id must be well-formed hex. The orchestrator re-checks
	// this, but guarding here makes a bad id fail synchronously (fail-fast for the
	// async StartRestoreVM path). "latest"/"" resolve below.
	explicitID := snapshotID != "latest" && snapshotID != ""
	if explicitID && !backup.ValidSnapshotID(snapshotID) {
		return vmRestorePlan{}, backup.ErrInvalidSnapshotID
	}

	tg, err := s.store.GetVMTargetByName(name)
	if err != nil {
		return vmRestorePlan{}, errors.New("vm has not been backed up yet")
	}
	// Same-instance restore: no destination base and no destination zvol pool,
	// so each disk returns to the definition's path, from the old folder when a
	// rename moved it, and the domain XML is used verbatim. ref is this
	// instance's own repo, so the local alias history applies.
	return s.prepareRestoreVMForTarget(ctx, ref, name, snapshotID, tg, s.vmIdentity(name), "", "")
}

// prepareRestoreVMForTarget builds a VM restore plan for an already resolved VM
// target tg against an explicit repo ref, without reading or writing the store:
// the VM counterpart of prepareRestoreForTarget. The foreign restore passes a
// target built from the decrypted foreign definition so its disk-path
// containment is validated before that recipe is persisted locally
// (prepareForeignRestore adopts it only once this returns a plan, never on a
// validation failure). The caller runs the confirm / explicit-snapshot-id-shape
// guards first.
//
// id is the identity the ownership check accepts, decided by the caller as in
// prepareRestoreForTarget: the local vmIdentity for a same-instance restore,
// only the literal vm:<name> tag for a foreign one, so a local rename cannot
// widen what a foreign restore accepts.
//
// destBase, when non-empty, remaps every file-backed disk (and the NVRAM) to
// <destBase>/<name>/<basename>: the restic restore target, the domain XML
// <disk><source file> / <nvram> paths, and the SSH NVRAM write all point at the
// destination folder instead of the source server's paths. A remap also gates
// the restore behind guardVMRestoreDestination, so it can never write a
// multi-GB disk onto an unmounted path (the RAM rootfs) and brick the host
// (#122). An empty destBase restores each disk to the definition's path, from
// wherever the snapshot holds it.
//
// destZvolPool is where the zvol disks go on a cross-instance restore, since
// destBase is a folder and names no pool. Each zvol keeps its path below the
// pool and the domain XML is pointed at it. Such a restore without a pool is
// refused here, before anything is touched. A same-instance restore writes
// each zvol back onto itself and ignores it.
func (s *Service) prepareRestoreVMForTarget(ctx context.Context, ref repoRef, name, snapshotID string, tg store.VMTarget, id entryIdentity, destBase, destZvolPool string) (vmRestorePlan, error) {
	explicitID := snapshotID != "latest" && snapshotID != ""

	// "latest" (or empty) resolves to the VM's newest snapshot. An explicit id
	// must be one id owns, listed against the caller's repo ref, the same
	// access check the container restores make.
	snaps, snapErr := s.snapshotsOwnedBy(ctx, ref.repo, ref.mode, id)
	if snapErr != nil {
		return vmRestorePlan{}, snapErr
	}
	var snap *restic.Snapshot
	if explicitID {
		if snap = chosenSnapshot(snaps, snapshotID); snap == nil {
			return vmRestorePlan{}, notInListing{snapshotID, "vm"}
		}
	} else {
		if len(snaps) == 0 {
			return vmRestorePlan{}, errors.New("no backups found for this vm")
		}
		newest := newestToRestore(snaps)
		snap = &newest
		snapshotID = snap.ID
	}

	// Resolve this run's "vmrun:<runID>" group: every snapshot one backup
	// produced, the main file-backed one plus one per zvol disk (see
	// VMBackupDeps.RunTag). The tag is read off the snapshot resolved above,
	// so one more listing over the same repo ref finds the group.
	//
	// vmrunGroup stays nil when that snapshot carries no "vmrun:" tag (see
	// vmRunTag), and vmRestoreBlockDisks then leaves every entry's
	// SnapshotID/StdinPath at their zero values.
	var vmrunGroup []restic.Snapshot
	if runTag := vmRunTag(snaps, snapshotID); runTag != "" {
		group, gErr := s.snapshotsForTag(ctx, ref.repo, ref.mode, runTag)
		if gErr != nil {
			return vmRestorePlan{}, gErr
		}
		vmrunGroup = group
	}

	if tg.Definition == "" {
		return vmRestorePlan{}, errors.New("no stored definition for this vm: run a backup once first")
	}
	var def vmDefinition
	if err := json.Unmarshal([]byte(tg.Definition), &def); err != nil {
		return vmRestorePlan{}, fmt.Errorf("restore vm: unmarshal definition: %w", err)
	}

	// A changed-block snapshot holds each disk whole, so only a snapshot of
	// the files brings back the backing chains with the disks. It holds them as
	// segments, not as files at their paths, so its manifest says which it holds.
	blocks := slices.Contains(snap.Tags, backup.BlocksTag)
	var blockManifest *backup.BlocksManifest
	held := snapshotFiles(snap.Paths)
	if blocks {
		m, mErr := (&vmBlockRestic{engine: s.engine, mode: ref.mode}).Manifest(ctx, ref.repo, snapshotID)
		if mErr != nil {
			return vmRestorePlan{}, fmt.Errorf("restore vm: read the snapshot's disk list: %w", mErr)
		}
		blockManifest, held = &m, nil
		for _, d := range m.Disks {
			held = append(held, d.Path)
		}
	}
	def, err := s.definitionAsBackedUp(ctx, ref, snapshotID, def, held, blockManifest)
	if err != nil {
		return vmRestorePlan{}, err
	}
	diskPaths := def.DiskPaths
	if !blocks {
		diskPaths = append(slices.Clone(def.DiskPaths), heldBackingFiles(def, snap.Paths)...)
	}
	// Disks must live within the Host Data mount, which is how restic reaches
	// them. The backup refuses a VM with a disk outside it and refuses it whole,
	// so the restore refuses too: leaving the disk out and defining the VM from
	// an XML that still lists it hands back a machine with a missing or stale
	// disk and says nothing.
	for _, p := range diskPaths {
		if !paths.Within(s.cfg.HostMountRoot, p) {
			return vmRestorePlan{}, destinationRefusal("disk %s in this backup is not under your Host Data mount (%s) and cannot be restored. Move it under that mount, or restore this VM to another instance with a destination folder", p, s.cfg.HostSourceRoot)
		}
	}
	backedUp := diskPaths
	var blockDiskIdx []int
	sources := diskPaths
	if blocks {
		idx, iErr := blockRestoreImages(*blockManifest, diskPaths)
		if iErr != nil {
			return vmRestorePlan{}, iErr
		}
		blockDiskIdx = idx
	} else {
		var err error
		if sources, err = snapshotDiskSources(diskPaths, snap.Paths); err != nil {
			return vmRestorePlan{}, err
		}
	}

	domainXML := def.DomainXML
	nvramHostPath := def.NVRAMHostPath
	var restoreDirs []backup.VMRestoreDir

	// A snapshot from before a rename holds the disks in the old folder. Any
	// folder list replaces the in-place restore, so it names every disk's
	// folder, an unmoved one onto itself. A snapshot folder restored into two
	// folders would copy all of its disks into both, over any file of the same
	// name there.
	if destBase == "" && blockManifest == nil && !slices.Equal(sources, diskPaths) {
		targets := make(map[string]string, len(diskPaths))
		for i, cp := range diskPaths {
			src, dst := path.Dir(sources[i]), path.Dir(cp)
			switch t, seen := targets[src]; {
			case !seen:
				targets[src] = dst
				restoreDirs = append(restoreDirs, backup.VMRestoreDir{Subtree: src, Target: dst})
			case t != dst:
				return vmRestorePlan{}, destinationRefusal("the snapshot folder %s holds disks that now sit in %s and in %s, and restoring it into both would copy all of its disks into each; move those disks into one folder or pick another snapshot", s.toHostPath(src), s.toHostPath(t), s.toHostPath(dst))
			}
		}
	}

	// REMAP (cross-instance restore): place every disk under <destBase>/<name>/ on
	// the DESTINATION pool, rewrite the domain XML disk/nvram sources to match, and
	// GUARD the destination so the restore can never fill an unmounted path (the RAM
	// rootfs) and brick the host (#122). An empty destBase is the same-instance
	// restore and skips all of this (disks return to their own paths, XML verbatim).
	if destBase != "" {
		destDir := path.Join(path.Clean(destBase), name) // container path
		destHostDir := s.toHostPath(destDir)             // host path for the domain XML
		diskRemap := make(map[string]string, len(diskPaths))
		seenDir := map[string]bool{}
		remapped := make([]string, 0, len(diskPaths))
		// Every disk lands in one folder here, so two disks that share a file
		// name would land on each other. The same-instance path refuses the
		// mirror image of this a few lines up.
		takenBy := make(map[string]string, len(diskPaths))
		for i, cp := range diskPaths {
			base := path.Base(cp)
			if other, taken := takenBy[base]; taken {
				return vmRestorePlan{}, destinationRefusal("this VM has two disks called %s, %s and %s, and both would be restored into %s. Rename one of them in the VM, or restore to a destination that keeps their folders apart", base, s.toHostPath(other), s.toHostPath(cp), destHostDir)
			}
			takenBy[base] = cp
			remapped = append(remapped, destDir+"/"+base)
			diskRemap[s.toHostPath(cp)] = destHostDir + "/" + base
			if src := path.Dir(sources[i]); !seenDir[src] {
				seenDir[src] = true
				restoreDirs = append(restoreDirs, backup.VMRestoreDir{Subtree: src, Target: destDir})
			}
		}
		diskPaths = remapped
		domainXML = virshcli.RewriteDiskSources(domainXML, diskRemap)
		if nvramHostPath != "" {
			newNVRAM := destHostDir + "/" + path.Base(nvramHostPath)
			domainXML = virshcli.RewriteNVRAM(domainXML, newNVRAM)
			nvramHostPath = newNVRAM
		}
		// HOST-BRICK GUARD: prove the destination is on a real mounted pool with room
		// BEFORE any restic write. On failure nothing is written.
		if err := s.guardVMRestoreDestination(ctx, ref, snapshotID, destDir); err != nil {
			return vmRestorePlan{}, err
		}
	} else {
		dirs := make([]string, len(diskPaths))
		for i, p := range diskPaths {
			dirs[i] = path.Dir(p)
		}
		if err := s.guardInPlaceRestore(dirs); err != nil {
			return vmRestorePlan{}, err
		}
	}

	var backing []vmBacking
	if !blocks {
		restoredAt := make(map[string]string, len(backedUp))
		for i, p := range backedUp {
			restoredAt[p] = diskPaths[i]
		}
		backing = restoredBacking(def, restoredAt)
	}

	var images []backup.VMRestoreImage
	if blockManifest != nil {
		restoreDirs = nil
		for i, d := range blockManifest.Disks {
			images = append(images, backup.VMRestoreImage{Disk: d, Target: diskPaths[blockDiskIdx[i]]})
		}
	}

	// Make UEFI domains bootable even if the captured NVRAM is absent: add a
	// template= to <nvram> so libvirt regenerates it from the OVMF master. When
	// NVRAM bytes were captured, PreDefine writes them back over SSH first, so
	// libvirt uses the real var store (boot entries preserved).
	domainXML = virshcli.EnsureNVRAMTemplate(domainXML)

	// The TPM path and the zvol disks come from the domain XML, as they do at
	// backup time. Each zvol is written back from its own image in the run.
	var tpmPath string
	var vmRestoreBlockDisks []backup.VMRestoreBlockDisk
	if parsed, perr := virshcli.ParseDomain(domainXML); perr == nil {
		tpmPath = parsed.TPMPath
		for _, bd := range parsed.BlockDisks {
			dataset, ok := virshcli.ZvolDatasetFromDevPath(bd.Source)
			if !ok {
				log.Printf("api: RestoreVM: WARN block-device disk %q (%s) is not a recognizable ZFS zvol for %q, so it is not restored", bd.Dev, bd.Source, name) //nolint:gosec // G706: name is %q-quoted
				continue
			}
			disk, err := s.zvolRestoreDisk(ctx, ref, vmrunGroup, "vm:"+name+":zvol:"+bd.Dev, dataset)
			if err != nil {
				return vmRestorePlan{}, err
			}
			vmRestoreBlockDisks = append(vmRestoreBlockDisks, disk)
		}
	} else {
		log.Printf("api: RestoreVM: WARN could not re-parse domain xml for %q (%v), so TPM state and any zvol disks are not restored", name, perr) //nolint:gosec // G706: name is %q-quoted
	}
	if len(diskPaths) == 0 && len(vmRestoreBlockDisks) == 0 {
		return vmRestorePlan{}, errors.New("no restorable disk paths found in this backup")
	}

	// Without SSH the zvol commands would call a nil HostSSH inside the
	// restore goroutine and take the whole process down.
	if len(vmRestoreBlockDisks) > 0 && s.ssh == nil {
		return vmRestorePlan{}, fmt.Errorf("restore vm: %q has block-device (zvol) disks but no SSH host connection is configured, and zvol restore requires SSH", name)
	}

	// destBase carries no ZFS pool, so a restore onto another instance needs
	// the destination pool named. The zvols are written there and the domain
	// is pointed at them.
	if destBase != "" && len(vmRestoreBlockDisks) > 0 {
		if strings.TrimSpace(destZvolPool) == "" {
			// The web UI has no field for it yet, so the message names the API
			// call; docs/vm-backup-ssh-setup.md's TrueNAS section says the same.
			return vmRestorePlan{}, fmt.Errorf("restore vm: %q has %d TrueNAS zvol-backed disk(s) and this is a cross-instance restore, but no destination ZFS pool was specified, and the destination pool cannot be inferred from the chosen destination folder. There is no web UI field for this yet: call POST /api/foreign/restore directly with its zvolPool parameter set to the destination pool name (see docs/vm-backup-ssh-setup.md's TrueNAS section), or restore this VM on the instance it was backed up from", name, len(vmRestoreBlockDisks))
		}
		devRemap := make(map[string]string, len(vmRestoreBlockDisks))
		for i, bd := range vmRestoreBlockDisks {
			rebased, ok := virshcli.RebaseZvolDatasetPool(bd.Dataset, destZvolPool)
			if !ok {
				return vmRestorePlan{}, &zvolRebaseErr{msg: fmt.Sprintf("restore vm: %q: cannot rebase zvol dataset %q onto destination pool %q", name, bd.Dataset, destZvolPool)}
			}
			devRemap[virshcli.ZvolDevPath(bd.Dataset)] = virshcli.ZvolDevPath(rebased)
			vmRestoreBlockDisks[i].Dataset = rebased
		}
		domainXML = virshcli.RewriteBlockSources(domainXML, devRemap)
	}

	// preDefine writes the captured NVRAM/TPM state back to the host over SSH
	// AFTER the old domain is undefined (which removes its nvram) and BEFORE
	// `virsh define`, so the restored VM boots with its original UEFI
	// variables and vTPM state. It writes to the (possibly remapped)
	// destination nvram path plus the re-derived TPM path. No-op for either
	// when there is nothing to write or SSH is unavailable.
	//
	// Unraid's snapshot list names the files of the chain where they were
	// backed up, so it only goes back with a chain restored to that place.
	var snapshotDB []byte
	if !blocks && len(restoreDirs) == 0 {
		snapshotDB = def.SnapshotDB
	}
	var preDefine func(context.Context) error
	if s.ssh != nil && ((len(def.NVRAMBytes) > 0 && nvramHostPath != "") || (len(def.TPMBytes) > 0 && tpmPath != "") || len(snapshotDB) > 0) {
		writeNVRAMPath := nvramHostPath
		writeTPMPath := tpmPath
		preDefine = func(ctx context.Context) error {
			if len(snapshotDB) > 0 {
				s.writeSnapshotDB(ctx, name, snapshotDB)
			}
			if len(def.NVRAMBytes) > 0 && writeNVRAMPath != "" {
				if err := s.ssh.WriteFile(ctx, writeNVRAMPath, def.NVRAMBytes); err != nil {
					log.Printf("api: RestoreVM: WARN NVRAM write over SSH failed for %q (%v) — the VM is restored and will boot, but libvirt regenerates the UEFI variables from the firmware template, so boot entries may need to be re-added", name, err) //nolint:gosec // G706: name is %q-quoted
				}
			}
			if len(def.TPMBytes) > 0 && writeTPMPath != "" {
				if err := s.ssh.WriteFile(ctx, writeTPMPath, def.TPMBytes); err != nil {
					log.Printf("api: RestoreVM: WARN TPM state write over SSH failed for %q (%v) — the VM is restored and will boot, but the vTPM starts fresh/empty instead of restoring its captured state", name, err) //nolint:gosec // G706: name is %q-quoted
				}
			}
			return nil // never block the restore on NVRAM/TPM — the firmware-template fallback keeps the VM bootable
		}
	}

	// Pin the host key before the orchestrator's virsh-over-SSH calls.
	if s.ssh != nil && !isPlanOnly(ctx) {
		if err := s.ssh.EnsureKnownHost(ctx); err != nil {
			return vmRestorePlan{}, fmt.Errorf("restore vm: ssh: %w", err)
		}
	}

	return vmRestorePlan{
		repo:         ref.repo,
		mode:         ref.mode,
		targetID:     tg.ID,
		snapshotID:   snapshotID,
		diskPaths:    diskPaths,
		domainXML:    domainXML,
		wasAutostart: def.Autostart,
		restoreDirs:  restoreDirs,
		wasRunning:   def.WasRunning,
		preDefine:    preDefine,
		blockDisks:   vmRestoreBlockDisks,
		images:       images,
		backing:      backing,
	}, nil
}

// zvolRestoreDisk finds the image of one zvol disk in a run's group of
// snapshots. A restore refuses a run that lacks one before anything is
// touched, rather than taking the VM down and failing on that disk.
func (s *Service) zvolRestoreDisk(ctx context.Context, ref repoRef, group []restic.Snapshot, tag, dataset string) (backup.VMRestoreBlockDisk, error) {
	snap, ok := vmrunGroupSnapshot(group, tag)
	if !ok || len(snap.Paths) == 0 {
		return backup.VMRestoreBlockDisk{}, fmt.Errorf("this backup holds no image of the zvol disk %s, so it cannot be restored; pick another backup", dataset)
	}
	disk := backup.VMRestoreBlockDisk{Dataset: dataset, SnapshotID: snap.ID, StdinPath: snap.Paths[0]}
	if snap.Summary != nil {
		disk.Size = int64(snap.Summary.TotalBytesProcessed) //nolint:gosec // G115: a zvol is far below 8 EiB
	} else {
		// A snapshot written by restic before 0.17 carries no summary.
		_, size, err := s.engine.StatsRestoreSize(ctx, ref.repo, snap.ID, ref.mode)
		if err != nil {
			return backup.VMRestoreBlockDisk{}, fmt.Errorf("restore vm: size of the zvol disk %s: %w", dataset, err)
		}
		disk.Size = size
	}
	if disk.Size <= 0 {
		return backup.VMRestoreBlockDisk{}, fmt.Errorf("the image of the zvol disk %s in this backup is empty, so it cannot be restored; pick another backup", dataset)
	}
	return disk, nil
}

// snapshotDiskSources returns the path the snapshot holds each disk under: the
// disk's own path, or else the one file of the same name, which is where a
// snapshot from before a rename that moved the disk folder keeps it. A disk the
// snapshot lacks keeps its own path when another disk of its folder matched
// there, because the snapshot then predates the disk rather than a move.
func snapshotDiskSources(disks, snapshotPaths []string) ([]string, error) {
	byName := make(map[string][]string, len(snapshotPaths))
	for _, p := range snapshotPaths {
		byName[path.Base(p)] = append(byName[path.Base(p)], p)
	}
	diskNames := make(map[string]int, len(disks))
	inPlace := make(map[string]bool, len(disks))
	for _, d := range disks {
		diskNames[path.Base(d)]++
		if slices.Contains(snapshotPaths, d) {
			inPlace[path.Dir(d)] = true
		}
	}
	sources := make([]string, len(disks))
	for i, d := range disks {
		name := path.Base(d)
		held := byName[name]
		switch {
		case slices.Contains(held, d), len(held) == 0 && inPlace[path.Dir(d)]:
			sources[i] = d
		case len(held) == 0:
			return nil, fmt.Errorf("this snapshot has no disk named %s; pick a snapshot that includes it", name)
		case len(held) > 1 || diskNames[name] > 1:
			return nil, fmt.Errorf("the disk name %s is not unique, so this snapshot's copy of it cannot be matched; pick another snapshot or give the disks distinct names", name)
		default:
			sources[i] = held[0]
		}
	}
	return sources, nil
}

// guardVMRestoreDestination is the HOST-BRICK GUARD for a remapped (cross-instance)
// VM restore (#122): it proves the destination directory is safe to write a
// multi-GB disk image into BEFORE restic writes anything. Two checks:
//
//  1. destDir must sit on a REAL mounted pool/share — a mount point that is a
//     proper descendant of HostMountRoot (destinationMounted, shared with #120).
//     The failure this prevents: a source path like /mnt/zfs/domains maps to an
//     UNMOUNTED dir on the destination, so /mnt lives on the RAM rootfs and restic
//     writes the image into tmpfs → OOM kills emhttpd/nginx → the host is bricked.
//  2. There must be enough free space for the restore. The size comes from the
//     SOURCE snapshot's restore-size (a read of the source repo); the free-space
//     probe runs on the nearest existing ancestor of destDir. A probe error is
//     treated as "cannot prove insufficient" and does not block (the mount check
//     is the primary defence); only a proven shortfall aborts.
func (s *Service) guardVMRestoreDestination(ctx context.Context, ref repoRef, snapshotID, destDir string) error {
	if !s.restoreTargetMounted(destDir) {
		return destinationRefusal("restore destination %q is not on a mounted pool or share; a VM disk restored there would be written into the host's RAM and crash it. Choose a destination folder on real storage and retry", s.toHostPath(destDir))
	}
	_, wantBytes, err := s.engine.StatsRestoreSize(ctx, ref.repo, snapshotID, ref.mode)
	if err != nil {
		return fmt.Errorf("restore preflight: measure restore size: %w", err)
	}
	if wantBytes > 0 {
		if free, ferr := s.diskFreeFn()(nearestExistingDir(destDir)); ferr == nil && free < uint64(wantBytes) {
			return destinationRefusal("not enough free space to restore this VM: it needs %d bytes but the destination %q has only %d free. Free up space or choose another destination", wantBytes, s.toHostPath(destDir), free)
		}
	}
	return nil
}

// guardInPlaceRestore refuses a restore back to the folders a backup came
// from when one of them is not on mounted storage. On Unraid a folder of a
// pool or disk that failed or is not mounted yet lies in RAM, and a restore
// into it takes the host down. Elsewhere Host Data is the storage itself. A
// free-space check would count the data the restore writes over.
func (s *Service) guardInPlaceRestore(dirs []string) error {
	if s.platformFn().Kind() != platform.KindUnraid || !s.hostDataMounted() {
		return nil
	}
	for _, p := range dirs {
		if !s.restoreTargetMounted(p) {
			return destinationRefusal("%s is not on a mounted pool or share, so a restore there would be written into the host's memory. Mount the pool or disk it was backed up from, then restore again", s.toHostPath(p))
		}
	}
	return nil
}

// guardContainerRestoreDestination is the container counterpart of
// guardVMRestoreDestination, run ONLY for a cross-instance (foreign) container
// restore (issue #123 / the #122 class for containers). A foreign recipe carries
// the SOURCE host's absolute appdata paths; if the destination host lacks that
// pool (e.g. the source used /mnt/zfs but this box has no zfs share) restic would
// write appdata into an UNMOUNTED dir under the host mount — the array/RAM rootfs
// — silently landing the data in the wrong place (or bricking the host on a large
// restore). This proves every appdata target sits on a genuinely mounted
// pool/share BEFORE the caller reaches executeRestore's destructive Stop/Remove,
// turning that silent wrong-write into a clear, actionable refusal. The standard
// /mnt/user/appdata case always passes (shfs is a live mount below the host bind),
// so a normal cross-Unraid restore never regresses.
func (s *Service) guardContainerRestoreDestination(ctx context.Context, ref repoRef, snapshotID string, appdataPaths []string) error {
	for _, p := range appdataPaths {
		if !s.restoreTargetMounted(p) {
			return destinationRefusal("appdata destination %q is not on a mounted pool or share on this system. The source backed it up from a pool this host does not have, so restoring would write it to the wrong place. Create or mount that share here, then retry", s.toHostPath(p))
		}
	}
	// Free-space preflight ONLY when the whole restore lands in a SINGLE appdata
	// path: with several paths they may sit on different pools and the snapshot's
	// total restore-size can't be attributed per pool, which would falsely refuse a
	// legitimate split restore. Non-blocking either way — a probe error is "cannot
	// prove insufficient" and never blocks; only a PROVEN shortfall aborts (exactly
	// like guardVMRestoreDestination).
	if len(appdataPaths) == 1 {
		if _, wantBytes, err := s.engine.StatsRestoreSize(ctx, ref.repo, snapshotID, ref.mode); err == nil && wantBytes > 0 {
			if free, ferr := s.diskFreeFn()(nearestExistingDir(appdataPaths[0])); ferr == nil && free < uint64(wantBytes) {
				return destinationRefusal("not enough free space to restore this container's appdata: it needs %d bytes but %q has only %d free. Free up space and retry", wantBytes, s.toHostPath(appdataPaths[0]), free)
			}
		}
	}
	return nil
}

// appdataRelPath splits a backed-up container path at its first data-root
// segment into that root and the container-relative remainder, e.g.
// /host/user/user/appdata/SnapOtter/conf → ("/host/user/user/appdata",
// "SnapOtter/conf"). It matches segments the way resolveAppdataPaths selects
// binds, so ZimaOS's /DATA/AppData splits like Unraid's appdata and keeps its
// case. Splitting at the first occurrence keeps a nested folder called appdata
// (…/appdata/foo/appdata) under the real root. rel is "" for a path without a
// data-root segment or for a data root itself; callers then fall back to the
// basename.
func appdataRelPath(src string, segments []string) (root, rel string) {
	segs := strings.Split(src, "/")
	for i, seg := range segs {
		if i+1 < len(segs) && matchesAnyDataRootSegment(seg, segments) {
			return strings.Join(segs[:i+1], "/"), strings.Join(segs[i+1:], "/")
		}
	}
	return "", ""
}

// containerAppdataRemap builds the per-appdata-path remap for a cross-pool
// (foreign) container restore: each backed-up appdata path's CONTENTS are
// restored into <destBase>/<container-relative path> on the DESTINATION pool, and
// the recreated container's binds + template are pointed there. destBase is a
// container path under HostMountRoot. It returns (1) the restic restore dirs
// (Subtree = the source appdata path, i.e. one of the snapshot's own backed-up
// paths; Target = the dest path), and (2) a bindRemap of HOST source path -> HOST
// dest path for rewriting HostConfig.Binds + the flashed template.
//
// The destination keeps the path structure BELOW the source's appdata root, not
// just the final segment. resolveAppdataPaths records every appdata bind as its
// OWN entry without merging binds that share a folder, so a container with two
// binds — /mnt/user/appdata/SnapOtter/conf and …/SnapOtter/data — arrives here as
// two paths sharing the "SnapOtter" ancestor. Mapping each one by its BASENAME
// alone dropped that ancestor and scattered the container's data as "conf" and
// "data" directly in the destination appdata root, next to (and able to overwrite)
// other containers' folders. Keeping the relative path nests them back under
// <destBase>/SnapOtter/… The single-bind case is unchanged: the relative path of
// /mnt/user/appdata/nexterm IS "nexterm", so it still lands in <destBase>/nexterm.
//
// SAFETY: RestoreSubtreeTo dumps the subtree's CONTENTS directly into Target
// (no path nesting, issue #62), so two source paths mapping to the SAME Target
// would silently MERGE data. Uniqueness is therefore enforced on the destination
// ROOT folder: a residual name collision (the same container folder name coming
// from two different pools) gets a "-2"/"-3" suffix. The suffix is decided ONCE
// per SOURCE root directory and reused by every path below it, so a multi-bind
// container is never split across <destBase>/SnapOtter and <destBase>/SnapOtter-2.
// Distinct source roots always get distinct destination roots, and two paths under
// the same source root differ in their remainder, so every Target stays unique.
func (s *Service) containerAppdataRemap(destBase string, appdataPaths []string) ([]backup.RestoreDir, map[string]string) {
	base := path.Clean(destBase)
	dirs := make([]backup.RestoreDir, 0, len(appdataPaths))
	remap := make(map[string]string, len(appdataPaths))
	destRootFor := map[string]string{} // SOURCE root dir -> its assigned dest root name
	takenRoot := map[string]bool{}     // dest root names already handed out
	for _, cp := range appdataPaths {
		src := path.Clean(cp)
		root, rel := appdataRelPath(src, s.cfg.DataRootSegments)
		if rel == "" {
			root, rel = path.Dir(src), path.Base(src)
		}
		rootName, sub, _ := strings.Cut(rel, "/")
		srcRoot := path.Join(root, rootName)
		destRoot, ok := destRootFor[srcRoot]
		if !ok {
			destRoot = rootName
			for n := 2; takenRoot[destRoot]; n++ {
				destRoot = rootName + "-" + strconv.Itoa(n)
			}
			takenRoot[destRoot] = true
			destRootFor[srcRoot] = destRoot
		}
		dest := base + "/" + destRoot
		if sub != "" {
			dest += "/" + sub
		}
		dirs = append(dirs, backup.RestoreDir{Subtree: src, Target: dest})
		remap[s.toHostPath(src)] = s.toHostPath(dest)
		// The container's BIND points at the mount, not at the folder inside it
		// that the selection narrowed to, and rewriteBinds matches exactly. So
		// map the root level too, or a narrowed selection leaves the bind
		// pointing at the SOURCE host's path on this host: the restored data
		// sits under the destination and the recreated container starts against
		// something else entirely, with no warning (foreignBindWarnings stays
		// quiet because /mnt/user/appdata is mounted on every Unraid).
		//
		// Never overwrite a more specific entry: a selection that IS the root
		// already wrote the identical value, and setting it again would be a
		// no-op anyway.
		if rootKey := s.toHostPath(srcRoot); remap[rootKey] == "" {
			remap[rootKey] = s.toHostPath(base + "/" + destRoot)
		}
	}
	return dirs, remap
}

// remapSourceBinds adds the binds of a container backed up on a server with
// another host root to remap. remap is keyed by this server's host path for
// each appdata folder, which is the source's bind only when both servers map
// the same root, such as /mnt on two Unraid boxes. A bind it misses is matched
// by its path from the data-root folder down, such as appdata/web or
// AppData/web, when exactly one bind ends in it.
func (s *Service) remapSourceBinds(binds []string, dirs []backup.RestoreDir, remap map[string]string) map[string]string {
	hosts := make([]string, 0, len(binds))
	for _, b := range binds {
		if h, _, ok := strings.Cut(b, ":"); ok {
			hosts = append(hosts, path.Clean(h))
		}
	}
	out := maps.Clone(remap)
	add := func(rel, dest string) {
		var match []string
		for _, h := range hosts {
			if parent, ok := strings.CutSuffix(h, "/"+rel); ok && matchesAnyDataRootSegment(path.Base(parent), s.cfg.DataRootSegments) {
				match = append(match, h)
			}
		}
		if len(match) == 1 && out[match[0]] == "" {
			out[match[0]] = s.toHostPath(dest)
		}
	}
	for _, d := range dirs {
		_, rel := appdataRelPath(path.Clean(d.Subtree), s.cfg.DataRootSegments)
		if rel == "" {
			continue
		}
		add(rel, d.Target)
		// A bind on the container's own folder while the backup narrowed to a
		// folder inside it.
		if rootName, sub, ok := strings.Cut(rel, "/"); ok {
			add(rootName, strings.TrimSuffix(d.Target, "/"+sub))
		}
	}
	return out
}

// rewriteBinds points a recreated container's docker binds at the remapped appdata
// locations. Each bind is "HOSTPATH:CONTAINERPATH[:opts]"; only the HOST part is
// rewritten and ONLY on an EXACT match against a remap key, so appdata binds move
// to the destination while docker.sock, /etc/localtime, /dev/dri and every other
// non-appdata bind (which carry no backed-up data) are left byte-for-byte. The
// container path and option suffix (:ro,:z,…) are preserved.
func rewriteBinds(binds []string, remap map[string]string) []string {
	if len(binds) == 0 || len(remap) == 0 {
		return binds
	}
	out := make([]string, len(binds))
	for i, b := range binds {
		if host, rest, found := strings.Cut(b, ":"); found {
			// Canonicalize the bind host before the lookup: the remap keys are
			// path.Clean'd host paths, so a non-canonical bind (trailing/doubled
			// slash) must be cleaned the same way or it would be left pointing at the
			// source pool while the warning classifier (foreignBindWarnings, which
			// also cleans) silently treats it as remapped appdata.
			if nw, ok := remap[path.Clean(host)]; ok {
				out[i] = nw + ":" + rest
				continue
			}
		}
		out[i] = b
	}
	return out
}

// rewriteMountSources rewrites the Source of each captured Mount whose source is a
// remap key, for display fidelity in the recreated definition (the actual recreate
// volumes come from HostConfig via rewriteBinds). Exact match; empty remap is a
// no-op.
func rewriteMountSources(mounts []model.Mount, remap map[string]string) []model.Mount {
	if len(mounts) == 0 || len(remap) == 0 {
		return mounts
	}
	out := make([]model.Mount, len(mounts))
	for i, m := range mounts {
		if nw, ok := remap[path.Clean(m.Source)]; ok {
			m.Source = nw
		}
		out[i] = m
	}
	return out
}

// dirNonEmpty reports whether p exists and contains at least one entry — the
// overwrite guard's "there is already data here" check.
func dirNonEmpty(p string) bool {
	entries, err := os.ReadDir(p)
	return err == nil && len(entries) > 0
}

// dirNonEmptyFn returns the overwrite guard's dir probe: the injected test seam
// when set, else the real filesystem check.
func (s *Service) dirNonEmptyFn() func(string) bool {
	if s.dirNonEmptyProbe != nil {
		return s.dirNonEmptyProbe
	}
	return dirNonEmpty
}

// foreignVMDestBase resolves the folder, as a container path, that the disks
// of a VM from another instance are restored into: the request's target, else
// the restore folder of the VMs section, else the platform's place for VM
// disks under the host mount. It is never the pool the VM came from.
func (s *Service) foreignVMDestBase(target string) (string, error) {
	if sub := strings.TrimSpace(target); sub != "" {
		return paths.Resolve(s.cfg.HostMountRoot, sub)
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return "", fmt.Errorf("read settings: %w", err)
	}
	if sub := settings.RestoreFolderFor("vms"); sub != "" {
		return paths.Resolve(s.cfg.HostMountRoot, sub)
	}
	return s.platformFn().ForeignVMDestBase(path.Clean(s.cfg.HostMountRoot)), nil
}

// foreignContainerDestBase is foreignVMDestBase for the appdata of a container
// from another instance (#125).
func (s *Service) foreignContainerDestBase(target string) (string, error) {
	if sub := strings.TrimSpace(target); sub != "" {
		return paths.Resolve(s.cfg.HostMountRoot, sub)
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return "", fmt.Errorf("read settings: %w", err)
	}
	if sub := settings.RestoreFolderFor("containers"); sub != "" {
		return paths.Resolve(s.cfg.HostMountRoot, sub)
	}
	return s.platformFn().ForeignContainerDestBase(path.Clean(s.cfg.HostMountRoot)), nil
}

// nearestExistingDir walks up from p until it finds a directory that exists, so
// a free-space probe (statfs needs a real path) can run against the filesystem
// the restore will write into even before the leaf destination dir is created.
func nearestExistingDir(p string) string {
	for {
		if _, err := os.Stat(p); err == nil {
			return p
		}
		parent := path.Dir(p)
		if parent == p {
			return p
		}
		p = parent
	}
}

// executeRestoreVM drives the long-running (destructive) part of a VM restore
// described by an already-validated plan, publishing "vm:<name>" progress. The
// orchestrator records the run (kindRestore) itself.
func (s *Service) executeRestoreVM(ctx context.Context, name string, plan vmRestorePlan, leaveStopped bool) error {
	// Hold the domain repo lock for the whole restic/libvirt phase, INCLUDING
	// the destination pre-create below: the scheduler calls BackupVM directly
	// (bypassing batchActive by design) and the domain lock is the layer
	// scheduled jobs DO respect (see executeRestore).
	unlock := s.lockDomainFor("vms", "restore")
	defer unlock()
	// restic leaves a subtree target it creates root:root/0700, as in a container
	// restore (#125), whether the target is another pool or the folder a rename
	// moved the disks to. Pre-create each one readable; healRestoreDirOwnership
	// restores owner and mode after a successful restore.
	for _, rd := range plan.restoreDirs {
		if err := paths.EnsureDirReadable(rd.Target); err != nil {
			return fmt.Errorf("restore: prepare destination %q: %w", s.toHostPath(rd.Target), err)
		}
	}
	rkey := "vm:" + name
	rctx, startedAt := s.progBegin(ctx, rkey, "restore")
	refused := new(atomic.Bool)
	rerr := backup.RestoreVM(rctx, backup.VMRestoreDeps{
		Confirmed:    true, // prepareRestoreVM rejected unconfirmed requests
		Name:         name,
		SnapshotID:   plan.snapshotID,
		DiskPaths:    plan.diskPaths,
		RestoreDirs:  plan.restoreDirs,
		DomainXML:    plan.domainXML,
		WasAutostart: plan.wasAutostart,
		// Boot after restore iff the VM was running when backed up (nil = old backup
		// with no recorded state → boot, the historical behaviour) AND the restore
		// didn't ask to leave it stopped.
		StartAfter:  (plan.wasRunning == nil || *plan.wasRunning) && !leaveStopped,
		PreDefine:   plan.preDefine,
		RepoPath:    plan.repo,
		TargetID:    plan.targetID,
		DataDir:     s.cfg.DataDir,
		VM:          s.virsh,
		Restic:      &resticAdapter{engine: s.engine, mode: sparseMode(plan.mode), metadataRefused: refused},
		Runs:        metadataNoteRuns{runsAdapter{st: s.store, ctx: ctx}, refused},
		BlockDisks:  plan.blockDisks,
		ZFSHost:     sshZFSHost{ssh: s.ssh},
		ZvolRestic:  &resticZvolAdapter{engine: s.engine, mode: plan.mode},
		Images:      plan.images,
		ImageDumper: &vmBlockRestic{engine: s.engine, mode: plan.mode},
		Convert:     qemuImgConvert,
		Backing:     s.backingLinks(plan.backing),
		Sparsify:    digHoles,
	})
	if rerr == nil {
		s.healRestoreDirOwnership(rctx, plan.repo, plan.snapshotID, plan.mode, plan.restoreDirs)
		// The restored disks carry none of the bitmaps a kept checkpoint
		// points at.
		if tg, err := s.store.GetVMTargetByName(name); err == nil {
			s.blockCheckpointFile(tg.ID).clear()
		}
		// The restore decided how the VM stands, and a record left by a backup
		// would start it at the next start of BombVault.
		if err := s.store.ClearVMsStopped([]string{name}); err != nil {
			log.Printf("api: restore vm: clearing the shutdown record of %q failed: %v", name, err) //nolint:gosec // G706: %q-quoted
		}
	}
	s.progEnd(rkey, "restore", rerr == nil, startedAt)
	return rerr
}

// StartRestoreVM launches a VM restore in a background goroutine and returns
// immediately, mirroring StartRestore for the VM domain (a VM disk restore can
// run for hours — far past any browser/proxy idle timeout). ALL validation runs
// synchronously (a bad request fails right away, no goroutine); progress is
// published under "vm:<name>" and the orchestrator records the run.
//
// Shares batchActive with backups and the other restores; returns (false, nil)
// when one is already running. opts.Beside restores the disks into new folders
// next to the ones they live in and leaves the VM alone.
func (s *Service) StartRestoreVM(ctx context.Context, name, snapshotID, source string, opts RestoreOptions) (bool, error) {
	if !s.batchActive.CompareAndSwap(false, true) {
		return false, nil
	}
	var plan vmRestorePlan
	var err error
	if opts.Beside {
		plan, err = s.prepareRestoreVMBeside(ctx, name, snapshotID, source)
	} else {
		plan, err = s.prepareRestoreVM(ctx, name, snapshotID, true, source)
	}
	if err != nil {
		s.batchActive.Store(false)
		return false, err
	}
	bctx := context.WithoutCancel(ctx)
	key := "vm:" + name // the exact progBegin key executeRestoreVM publishes under
	go func() {
		defer s.recoverOperation("restore vm: "+name, nil, func(msg string) {
			s.failStuckRun(plan.targetID, msg)
		})
		defer s.batchActive.Store(false)
		tctx, tcancel := context.WithTimeout(bctx, restoreTimeout)
		defer tcancel()
		rctx, cancel := context.WithCancel(tctx)
		defer cancel()
		s.registerCancel(key, cancel)
		defer s.unregisterCancel(key)
		var rerr error
		switch {
		case plan.beside != nil:
			rerr = s.executeRestoreVMBeside(rctx, name, plan)
		case opts.BackupFirst:
			rerr = s.backupBeforeRestore(rctx, key, plan.targetID, plan.snapshotID, func(ctx context.Context) error {
				return s.saveVMState(ctx, name, vmScope(plan, name).written)
			})
			if rerr == nil {
				rerr = s.executeRestoreVM(rctx, name, plan, opts.LeaveStopped)
			}
		default:
			rerr = s.executeRestoreVM(rctx, name, plan, opts.LeaveStopped)
		}
		if rerr != nil {
			log.Printf("api: restore vm: %q failed: %v", name, rerr) //nolint:gosec // G706: name is %q-quoted
		}
	}()
	return true, nil
}

// VMSSHInfo returns the libvirt SSH host and BombVault's public key for the user
// to authorize on the Unraid host (Settings, Integrations, Host SSH). Errors when SSH is not
// wired (no key yet).
func (s *Service) VMSSHInfo() (host, publicKey string, err error) {
	if s.ssh == nil {
		return "", "", errors.New("host SSH is not configured")
	}
	pub, err := s.ssh.PublicKey()
	if err != nil {
		return "", "", err
	}
	return s.cfg.LibvirtHost, pub, nil
}

// HostSSHTest checks the SSH link VM backups, ZFS backups and Unraid
// notifications share. Only VM backups need libvirt, so a missing libvirt
// comes back as libvirtErr and leaves the link itself passing (#53). The
// timeout makes a host with no route fail fast instead of hanging.
func (s *Service) HostSSHTest(ctx context.Context) (libvirtErr, err error) {
	if s.ssh == nil {
		return nil, errors.New("host SSH is not configured")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	// Checked first because an SSH or auth failure explains more than the
	// libvirt error it would also cause.
	if err := s.ssh.EnsureKnownHost(ctx); err != nil {
		return nil, err
	}
	return s.ssh.Test(ctx), nil
}

// VMSSHTest is HostSSHTest for VM backups, which fail without libvirt.
func (s *Service) VMSSHTest(ctx context.Context) error {
	libvirtErr, err := s.HostSSHTest(ctx)
	if err != nil {
		return err
	}
	if libvirtErr != nil {
		return fmt.Errorf("%w. The SSH connection itself is working; libvirt is only needed for VM backups", libvirtErr)
	}
	return nil
}

// LibvirtReachable reports whether libvirt is reachable over SSH, for the
// host-integration spike's (best-effort) libvirt probe. Bounded by a timeout so
// a hung SSH attempt can't stall the spike.
func (s *Service) LibvirtReachable() error {
	if s.ssh == nil {
		return errors.New("host SSH is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	if err := s.ssh.EnsureKnownHost(ctx); err != nil {
		return err
	}
	return s.ssh.Test(ctx)
}

// SnapshotsVM lists the restic snapshots a VM's identity owns: those under its
// "vm:<name>" tag plus each alias's from before that alias was linked.
func (s *Service) SnapshotsVM(ctx context.Context, name, source string) ([]restic.Snapshot, error) {
	return s.vmSnapshotsOf(ctx, name, source, s.vmIdentity(name))
}

// vmSnapshotsOf is containerSnapshotsOf for VMs.
func (s *Service) vmSnapshotsOf(ctx context.Context, name, source string, id entryIdentity) ([]restic.Snapshot, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, fmt.Errorf("read settings: %w", err)
	}
	repo, err := s.vmRepoForName(settings, name, source)
	if err != nil {
		return nil, err
	}
	return s.snapshotsOwnedBy(ctx, repo, s.repoModeFor(settings, "vms", source, repo), id)
}

// resticAdapter also satisfies the flash domain's backup surface.
var _ backup.FlashRestic = (*resticAdapter)(nil)

// BackupFlash backs up the whole Unraid USB flash (the mounted /boot) to the
// flash repo via restic. Fails with a clear message if the flash directory is
// not mounted (the /boot → /host/boot mount is required for this domain).
func (s *Service) BackupFlash(ctx context.Context) (_ backup.Summary, retErr error) {
	// The schedule and the everything run call this without going through
	// StartBackupFlash, so the platform check has to live here as well.
	if s.platformFn().Kind() != platform.KindUnraid {
		return backup.Summary{}, s.unraidPlatformMismatchError("the flash backup")
	}
	// Survive the client that triggered it disconnecting (see Backup): detach from
	// the request's cancellation with a generous hard cap.
	ctx, cancel := backupHoldCtx(ctx)
	defer cancel()
	// [375]: this is one of the two runs jdp's 31.08. log shows cut off within
	// 30 seconds of the 04:00 schedule.
	s.registerBackupCancel(ctx, "flash", cancel)
	defer s.endBackupCancel("flash", &retErr)
	defer s.lockDomain("flash")() // serialise per repo; blocks maintenance ops meanwhile
	// Whether this attempt succeeds or not: a backup that failed on a full disk
	// is the reading the capacity rule most needs.
	defer s.sampleVolumesFor(ctx, "flash")
	orchestrated := false
	defer func() {
		if retErr != nil && !orchestrated && !errors.Is(retErr, ErrNoPlace) {
			s.failSingletonPreflight(ctx, "flash", store.FlashTargetID, retErr)
		}
	}()
	settings, err := s.store.GetSettings()
	if err != nil {
		return backup.Summary{}, fmt.Errorf("read settings: %w", err)
	}
	if _, statErr := os.Stat(s.cfg.FlashDir); errors.Is(statErr, fs.ErrNotExist) {
		return backup.Summary{}, fmt.Errorf("flash backup: the Unraid flash is not mounted. Add the /boot → %s mount to the container template", s.cfg.FlashDir)
	}
	repo, err := s.flashRepoPath(settings)
	if err != nil {
		return backup.Summary{}, err
	}
	// issue #152 (bandwidth caps) and #182 (this domain's own credential set)
	places, err := s.sectionPlaces(settings, "flash", repo)
	if err != nil {
		return backup.Summary{}, err
	}
	// Clears any stale lock an interrupted run left in the own folder, so it
	// can't block this backup (BombVault is the sole writer there).
	if err := s.readyPlaces(ctx, places); err != nil {
		return backup.Summary{}, err
	}
	repo, mode := places[0].repo, places[0].mode
	// Healthchecks /start ping: deferred to here, past the /boot-mounted + EnsureRepo
	// guards, so the paired done/fail notifyBackup below always follows (no dangling /start).
	s.notifyBackupStart(ctx, "flash")
	orchestrated = true
	fctx, startedAt := s.progBegin(ctx, "flash", "backup")
	sum, err := backup.BackupFlash(fctx, backup.FlashBackupDeps{
		SourceDir: s.cfg.FlashDir,
		Repo:      repo,
		TargetID:  store.FlashTargetID,
		Restic:    s.placesAdapter(settings, "flash", places, selectionFingerprint(itemSelection{Kind: "flash"})),
		Runs:      runsAdapter{st: s.store, ctx: ctx, svc: s, cancelKey: "flash"},
	})
	s.progEnd("flash", "backup", err == nil, startedAt)
	s.notifyBackup(ctx, "flash", "", "flash", err == nil, sum, err)
	if err != nil {
		return backup.Summary{}, err
	}
	s.queueFirstProbe(store.FlashTargetID)
	for _, pl := range places {
		s.agePlace(ctx, settings, "flash", pl, tagIdentity("flash"), anomalyScope{Kind: anomalyScopeItem, ID: store.FlashTargetID})
		makeLocalRepoReadable(pl.repo, s.cfg.DataDir) // a target on a mounted share as well as the own folder
	}
	if places[0].own() {
		s.replicateOffsite(ctx, "flash", settings, repo, "")
		s.checkPrimaryRemoteBudget(ctx, "flash", repo, settings)
	}
	s.collectStatsAfterItem(ctx, "flash")
	if sum.SawLess() {
		s.keepLastFlashZip(ctx, settings)
		return sum, nil
	}
	if err := s.exportFlashZip(ctx, settings, sum.SnapshotID, mode, repo); err != nil {
		log.Printf("flash zip export failed (backup is still valid): %v", err)
		s.notifyFlashExportFailed(ctx, err)
	}
	return sum, nil
}

// notifyFlashExportFailed tells that the ZIP meant to leave the server was not
// written. The backup is fine, so the health check stays out of it.
func (s *Service) notifyFlashExportFailed(ctx context.Context, cause error) {
	c, err := s.NotifyConfig()
	if err != nil || !c.Active() {
		return
	}
	msg := fmt.Sprintf("The flash ZIP was not written, the backup itself is safe: %s", scrubError(cause))
	notify.Send(notify.WithHealthchecksSuppressed(context.WithoutCancel(ctx)), c, "flash", notify.Event{Title: "BombVault: flash ZIP export FAILED", Message: msg})
}

// keepLastFlashZip leaves the ZIP of the last complete backup in place and says
// so on an export run: the ZIP is the copy meant to leave the server, and this
// backup holds less than it does.
func (s *Service) keepLastFlashZip(ctx context.Context, settings store.Settings) {
	if !settings.FlashZipExportEnabled || settings.FlashZipExportPath == "" {
		return
	}
	runID, err := s.startRun(ctx, store.FlashTargetID, "export")
	if err != nil {
		log.Printf("api: flash zip export: could not start run record: %v", err)
		return
	}
	if err := s.store.FinishRun(runID, "failed", "", 0, store.ReasonFlashZipKept); err != nil {
		log.Printf("api: flash zip export: could not finish run record: %v", err)
	}
}

// flashZipRe matches ONLY the timestamped export filenames pruneFlashZips is
// allowed to delete (flash-<YYYYMMDD>-<HHMMSS>.zip, or the .age-sealed variant
// when export encryption is on). flash-latest.zip(.age) and any unrelated file the
// operator drops in the folder never match, so they survive.
var flashZipRe = regexp.MustCompile(`^flash-\d{8}-\d{6}\.zip(\.age)?$`)

// exportFlashZip writes the just-backed-up flash snapshot to the configured
// folder as a plain .zip, for off-server sync (Syncthing etc.). It is non-fatal:
// any failure is returned to the caller (BackupFlash logs it) and never fails the
// backup itself. The write is atomic — a temp file is renamed into place — so a
// sync tool never sees a half-written zip. Each attempt is recorded as a
// kind="export" run on the flash target (bytes = the written zip size) so it
// shows in the dashboard Activity Log/Run History; a disabled export records
// nothing (nothing ran).
func (s *Service) exportFlashZip(ctx context.Context, settings store.Settings, snapshotID string, mode restic.Mode, repo string) (err error) {
	if !settings.FlashZipExportEnabled || settings.FlashZipExportPath == "" {
		return nil
	}
	// Publish a live "maintenance" progress pair keyed "export:flash" (mirroring
	// prune:/verify:/drill:) so a long zip export of a big flash shows on the
	// dashboard activity log WHILE it writes, not only after (#109). The terminal
	// event is deferred so any failure path above clears the live line. A disabled
	// export publishes nothing (nothing ran) — hence below the guard.
	_, startedAt := s.progBegin(ctx, "export:flash", "maintenance")
	defer func() { s.progEnd("export:flash", "maintenance", err == nil, startedAt) }()
	runID, rErr := s.startRun(ctx, store.FlashTargetID, "export")
	if rErr != nil {
		log.Printf("api: flash zip export: could not start run record (continuing): %v", rErr)
		runID = ""
	}
	var zipBytes int64
	defer func() {
		if runID == "" {
			return
		}
		status := "success"
		if err != nil {
			status = "failed"
		}
		if fErr := s.store.FinishRun(runID, status, "", zipBytes, truncateRunErr(err)); fErr != nil {
			log.Printf("api: flash zip export: could not finish run record: %v", fErr)
		}
	}()
	// Resolve age recipients before the temp zip is created: with export encryption
	// on but no valid recipient no plaintext artifact is ever produced, and the run
	// says why no ZIP came.
	recipients, _, err := s.exportRecipients(settings)
	if err != nil {
		return err
	}
	dir, err := s.flashZipExportDir(settings)
	if err != nil {
		return err
	}
	if s.inHostMemory(dir) {
		return errors.New("flash zip export: this folder is on no mounted pool or share, so the ZIP would be written into the host's memory. Mount the pool and back up again")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // G301: operator-configured sync folder must be readable by the off-server sync tool
		return fmt.Errorf("flash zip export: mkdir: %w", err)
	}
	tmp := filepath.Join(dir, ".flash-export.tmp.zip")
	f, err := os.Create(tmp) //nolint:gosec // G304: dir is an operator-configured path under the host mount root
	if err != nil {
		return fmt.Errorf("flash zip export: create temp: %w", err)
	}
	// The same zip the download gives: restic's own stores every entry, which
	// the Unraid USB Creator cannot extract (#136).
	dumpErr := s.dumpFlashZipCompat(ctx, repo, snapshotID, s.cfg.FlashDir, f, mode)
	closeErr := f.Close()
	if dumpErr != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("flash zip export: dump: %w", dumpErr)
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("flash zip export: close temp: %w", closeErr)
	}
	name := "flash-latest.zip"
	if settings.FlashZipExportKeep > 0 {
		name = "flash-" + time.Now().UTC().Format("20060102-150405") + ".zip"
	}
	// Publish the temp zip: plain rename, or age-encrypted to <name>.zip.age when
	// export encryption is on (the plaintext temp is removed by sealOrRename).
	final, err := sealOrRename(tmp, filepath.Join(dir, name), recipients)
	if err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("flash zip export: finalize: %w", err)
	}
	// Cheap size sample for the run record (bytes column) — best-effort only.
	if fi, statErr := os.Stat(final); statErr == nil {
		zipBytes = fi.Size()
	}
	removeOtherLatestZips(dir, final)
	// Prune in BOTH modes: in latest mode (Keep==0) the user opted out of history,
	// so this deletes any stale flash-<ts>.zip left over from a previous history
	// run; in history mode (Keep>0) it trims to the newest N. flash-latest.zip never
	// matches flashZipRe, so it is never touched.
	s.pruneFlashZips(dir, settings.FlashZipExportKeep)
	return nil
}

// removeOtherLatestZips takes away the flash-latest file this export did not
// write. After a switch of encryption or history it would stay beside the new
// export, never updated, and a plain one holds what the person now wants sealed.
func removeOtherLatestZips(dir, final string) {
	for _, name := range []string{"flash-latest.zip", "flash-latest.zip.age"} {
		p := filepath.Join(dir, name)
		if p == final {
			continue
		}
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			log.Printf("flash zip export: remove %q: %v", name, err)
		}
	}
}

// pruneFlashZips keeps the newest `keep` timestamped flash-*.zip files, deleting
// older ones. Best-effort; only files matching the exact flash-<ts>.zip pattern
// are ever touched (flash-latest.zip and unrelated files are left alone).
func (s *Service) pruneFlashZips(dir string, keep int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		log.Printf("flash zip export: prune: read dir: %v", err)
		return
	}
	var zips []string
	for _, e := range entries {
		if !e.IsDir() && flashZipRe.MatchString(e.Name()) {
			zips = append(zips, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(zips))) // timestamp names sort chronologically → newest first
	if keep >= len(zips) {
		return
	}
	for _, name := range zips[keep:] {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			log.Printf("flash zip export: prune: remove %q: %v", name, err)
		}
	}
}

// resticAdapter also satisfies the files domain's backup surface.
var _ backup.FilesRestic = (*resticAdapter)(nil)

// BackupFileSet backs up one file set (a named host folder under the /mnt
// mount, resolved like settings.ContainersPath) to the files repo via restic,
// tagged fileset:<Name>. It mirrors BackupFlash: no lifecycle, no defs — with
// retention, off-site replication, and stats identical to the other domains.
// A source folder that does not exist under the host mount fails with a clear
// error BEFORE any restic call, recording a failed run against the set's id so
// a scheduled backup of a vanished folder surfaces in Run History.
func (s *Service) BackupFileSet(ctx context.Context, id string) (_ backup.Summary, retErr error) {
	// Survive the client that triggered it disconnecting (see Backup): detach from
	// the request's cancellation with a generous hard cap.
	ctx, cancel := backupHoldCtx(ctx)
	defer cancel()
	defer s.lockDomain("files")() // serialise per repo; blocks maintenance ops meanwhile
	// Whether this attempt succeeds or not: a backup that failed on a full disk
	// is the reading the capacity rule most needs.
	defer s.sampleVolumesFor(ctx, "files")
	settings, err := s.store.GetSettings()
	if err != nil {
		return backup.Summary{}, fmt.Errorf("read settings: %w", err)
	}
	set, err := s.store.GetFileSet(id)
	if err != nil {
		return backup.Summary{}, fmt.Errorf("files backup: load file set: %w", err)
	}
	// Registered under the set's NAME, not its id, and registered here rather
	// than at the top of the function for that reason (#200).
	//
	// This is the key the progress stream already publishes under
	// ("files:"+set.Name, a few lines below), and the key containers and VMs
	// have always used for both purposes. Files was the one domain where the
	// two disagreed: progress said "files:<name>" while the cancel entry said
	// "files:<id>". Nothing noticed, because the only caller was shutdown and
	// it walks the whole map without looking at keys. The moment a user can
	// press Cancel, the interface has exactly one key in hand - the one it got
	// from the progress stream - and a mismatch here would mean a button that
	// answers "cancelled: false" and does nothing, forever, with no error
	// anywhere to explain it.
	//
	// Moving the registration down costs nothing: what now runs before it is a
	// settings read and a row lookup, neither of which can hang, and neither of
	// which is worth cancelling.
	s.registerBackupCancel(ctx, "files:"+set.Name, cancel)
	defer s.endBackupCancel("files:"+set.Name, &retErr)
	// Everything down to the orchestrator returns before it records a run, so
	// a failure there is recorded and sent here, as Backup does.
	orchestrated := false
	defer func() {
		if retErr != nil && !orchestrated && !errors.Is(retErr, ErrNoPlace) {
			s.recordPreflightFailure(ctx, "BackupFileSet", set.Name, set.ID, retErr)
			s.notifyBackup(ctx, "files", set.Name, "files:"+set.Name, false, backup.Summary{}, retErr)
		}
	}()
	// A set without a path cannot be backed up (Discover creates path-less,
	// disabled sets from fileset: tags alone) — say so instead of letting
	// paths.Resolve report a misleading traversal error for "".
	if strings.TrimSpace(set.Path) == "" {
		return backup.Summary{}, fmt.Errorf("files backup: file set %q has no source path configured. Set a path before backing up", set.Name)
	}
	src, err := paths.Resolve(s.cfg.HostMountRoot, set.Path)
	if err != nil {
		return backup.Summary{}, fmt.Errorf("files backup: resolve source path for %q: %w", set.Name, err)
	}
	if _, statErr := os.Stat(src); errors.Is(statErr, fs.ErrNotExist) {
		return backup.Summary{}, fmt.Errorf("files backup: source path not found for %q (%s does not exist under the host mount)", set.Name, src)
	}
	if err := s.refuseLinkOutOfMount(append([]string{src}, fileSetPositionals(set.SelectedPaths, src)...)); err != nil {
		return backup.Summary{}, fmt.Errorf("files backup: %q: %w", set.Name, err)
	}
	// restic stores a link as a link, which holds none of the folder behind it.
	if fi, lErr := os.Lstat(src); lErr == nil && fi.Mode()&os.ModeSymlink != 0 {
		if src, err = filepath.EvalSymlinks(src); err != nil {
			return backup.Summary{}, fmt.Errorf("files backup: resolve the link at the source path of %q: %w", set.Name, err)
		}
	}
	// The set's OWN repository if it has one (#204), otherwise the domain's.
	// Everything below takes `repo` as a parameter - EnsureRepo, the run record,
	// applyRetention, makeRepoReadable, checkPrimaryRemoteBudget - so a per-set
	// repository carries through the whole backup without a second decision
	// point. replicateOffsite is the deliberate exception and stays per domain:
	// an off-site copy is configured for the Folders domain, and a set's own
	// primary says nothing about where its replica should live.
	item := store.ItemRef{Domain: "files", Key: set.ID}
	step, err := s.prepareHome(ctx, settings, item)
	if err != nil {
		return backup.Summary{}, err
	}
	if step, err = s.recordHome(ctx, settings, item, step); err != nil {
		return backup.Summary{}, err
	}
	repo, mode := step.repo, step.mode
	// An empty or unreadable source still makes a successful restic snapshot,
	// and keep-N retention groups by tag alone, so each such snapshot would
	// age a real one of a set with history out. The walk stops at the first
	// file, so a populated folder never pays for the listing.
	if empty, eErr := fileSetSourceEmpty(src); eErr != nil || empty {
		hasHistory := true
		if snaps, hErr := s.snapshotsForTag(ctx, repo, mode, "fileset:"+set.Name); hErr == nil {
			hasHistory = len(snaps) > 0
		} else {
			log.Printf("api: files backup: %q: could not check existing history: %v", set.Name, hErr) //nolint:gosec // G706: name is %q-quoted
		}
		if hasHistory {
			reason := fmt.Sprintf("source folder for %q has no files (%s); check whether it moved", set.Name, src)
			if eErr != nil {
				reason = fmt.Sprintf("source folder for %q could not be read (%s): %v", set.Name, src, eErr)
			}
			return backup.Summary{}, fmt.Errorf("files backup: %s", reason)
		}
	}
	positionals := fileSetPositionals(set.SelectedPaths, src)
	present, missing := s.sortSelectedFolders(ctx, repo, mode, set, positionals, src)
	if len(present) == 0 {
		return backup.Summary{}, fmt.Errorf("files backup: none of the folders selected for %q exists (%s); check whether they moved", set.Name, strings.Join(positionals, ", "))
	}
	// Healthchecks /start ping: deferred to here, past the source-exists + EnsureRepo
	// guards, so the paired done/fail notifyBackup below always follows (no dangling /start).
	s.notifyBackupStart(ctx, "files")
	orchestrated = true
	key := "files:" + set.Name
	fctx, startedAt := s.progBegin(ctx, key, "backup")
	// The single compile site for the files domain (D-05): the set was read
	// fresh above (a selection saved between two backups affects exactly the
	// later one, and a concurrent edit can never tear a mid-run argv), and
	// fileSetPositionals re-anchors the stored entries against THIS run's
	// resolved root, so a Path edit can never hand restic a positional outside
	// the set's current scope (T-04-01). set.SelectedPaths == nil (the NULL
	// column) compiles to []string{src} byte-identically — the legacy argv the
	// untouched TestBackupFileSet pin holds. User-owned exclude patterns stay
	// first; the selection-derived tail enforces the stored exclusion branches
	// on the argv, mirroring the container compile line in the BackupDeps
	// literal (excludedBranches(nil) is empty, so the unconditional append is
	// legacy-safe). Patterns travel as typed builder arguments (excludes
	// before --, positionals after) — never through a shell.
	// The exclusion tail is derived against the SAME anchored view, never the
	// raw stored list. The two halves used to be built through different
	// lenses: positionals re-anchored against this run's resolved root, the
	// exclusions read straight off storage. After a Path edit that disagreement
	// bites - the includes fall out of scope, the positional falls back to src,
	// and an exclusion that sits ABOVE the new root is then emitted as a strict
	// descendant of the old one, so restic is asked to filter its own source
	// root. selection.go calls that exact pair a deliberately unemitted shape
	// and rests its safety on the tree UI being unable to construct it; the
	// fallback constructs it around the UI. Pairing the positionals with the
	// stored exclusions closes it: an exclusion equal to a positional is not a
	// strict descendant, so it is not emitted.
	var anchored []string
	anchored = append(anchored, positionals...)
	for _, e := range set.SelectedPaths {
		if bare, excluded := SplitExclusion(e); excluded && bare != "" {
			anchored = append(anchored, e)
		}
	}
	selectionFP := selectionFingerprint(itemSelection{
		Kind:     "files",
		Root:     set.Path,
		Paths:    set.SelectedPaths,
		Excludes: set.Excludes,
	})
	sum, err := backup.BackupFileSetDir(fctx, backup.FileSetBackupDeps{
		SourceDir:   src,
		SourcePaths: present,
		Repo:        repo,
		TargetID:    set.ID,
		SetName:     set.Name,
		Excludes:    s.fileSetExcludes(set.Excludes, anchored),
		Restic: &resticAdapter{
			engine: step.engine, mode: mode, selectionFP: selectionFP, extraTags: withTags(s.directTags(settings, "files", repo), beforeRestoreTags(ctx)),
			missing: strings.Join(missing, ", "), watchEmpty: true,
		},
		Runs: runsAdapter{st: s.store, ctx: ctx, svc: s, cancelKey: "files:" + set.Name},
	})
	s.progEnd(key, "backup", err == nil, startedAt)
	s.notifyBackup(ctx, "files", set.Name, "files:"+set.Name, err == nil, sum, err)
	if err != nil {
		return backup.Summary{}, err
	}
	s.queueFirstProbe(set.ID)
	s.applyRetention(ctx, repo, settings, mode, tagIdentity("fileset:"+set.Name), "files", anomalyScope{Kind: anomalyScopeItem, ID: set.ID})
	makeRepoReadable(repo, s.cfg.DataDir) // keep the local repo copyable off-box by a non-root user
	s.replicateOffsite(ctx, "files", settings, repo, "fileset:"+set.Name)
	s.collectStatsAfterItem(ctx, "files")
	s.checkPrimaryRemoteBudget(ctx, "files", repo, settings)
	return sum, nil
}

// selectedFoldersGone names the folders a container's stored selection holds
// and this backup found no trace of. Folders the backup finds by itself are no
// selection: one that went away was only ever a guess.
func selectedFoldersGone(selection, configured, effective []string) string {
	if len(selection) == 0 {
		return ""
	}
	gone := slices.DeleteFunc(slices.Clone(configured), func(p string) bool { return slices.Contains(effective, p) })
	return strings.Join(gone, ", ")
}

// sortSelectedFolders splits a set's selection into the folders restic gets and
// the ones this run misses: gone from disk, or without a file where the last
// complete backup held one. A folder that was always empty stays a normal part
// of the selection, and a set without a selection has only its root, which the
// guard above has already looked at.
func (s *Service) sortSelectedFolders(ctx context.Context, repo string, mode restic.Mode, set store.FileSet, positionals []string, src string) (present, missing []string) {
	var emptied []string
	for _, p := range positionals {
		if p == src {
			present = append(present, p)
			continue
		}
		if _, err := os.Stat(p); errors.Is(err, fs.ErrNotExist) {
			missing = append(missing, p)
			continue
		}
		present = append(present, p)
		if empty, err := fileSetSourceEmpty(p); err == nil && empty {
			emptied = append(emptied, p)
		}
	}
	if len(emptied) > 0 {
		missing = append(missing, s.foldersThatHeldFiles(ctx, repo, mode, set, emptied)...)
	}
	return present, missing
}

// foldersThatHeldFiles keeps the folders the last complete backup of a set held
// files in, or its newest backup when no run says which was complete. A backup
// that cannot be read says nothing, so every folder stays in.
func (s *Service) foldersThatHeldFiles(ctx context.Context, repo string, mode restic.Mode, set store.FileSet, folders []string) []string {
	snaps, err := s.snapshotsForTag(ctx, repo, mode, "fileset:"+set.Name)
	if err != nil {
		log.Printf("api: files backup: %q: could not read earlier backups: %v", set.Name, err) //nolint:gosec // G706: name is %q-quoted
		return folders
	}
	if len(snaps) == 0 {
		return nil
	}
	id := slices.MaxFunc(snaps, func(a, b restic.Snapshot) int { return strings.Compare(a.Time, b.Time) }).ID
	if run, rErr := s.store.LastCompleteBackup(set.ID); rErr == nil && run != nil {
		if held, ok := heldAs(snaps, run.SnapshotID); ok {
			id = held
		}
	}
	entries, err := s.lsSelfHeal(ctx, repo, id, mode)
	if err != nil {
		log.Printf("api: files backup: %q: could not read backup %s: %v", set.Name, shortID(id), err) //nolint:gosec // G706: name is %q-quoted
		return folders
	}
	return slices.DeleteFunc(slices.Clone(folders), func(folder string) bool {
		return !slices.ContainsFunc(entries, func(e restic.FileEntry) bool {
			return e.Type != "dir" && isStrictDescendant(e.Path, folder)
		})
	})
}

// walkFileSetSource is fileSetSourceEmpty's directory walk, replaceable in
// tests so a read failure can be forced.
var walkFileSetSource = filepath.WalkDir

// fileSetSourceEmpty reports whether src holds nothing but directories.
// Excludes play no part: a fully excluded folder is still the real folder. A
// set whose path is a file holds that file.
func fileSetSourceEmpty(src string) (bool, error) {
	empty := true
	err := walkFileSetSource(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || (p == src && !d.Type().IsRegular()) {
			return nil
		}
		empty = false
		return filepath.SkipAll
	})
	if err != nil {
		return false, err
	}
	return empty, nil
}

// excludesAsSeenHere writes the lines that name a host path the way restic sees
// that path through the host mount, or they would match nothing.
func (s *Service) excludesAsSeenHere(lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "/") {
			if here, ok := s.toContainerPath(trimmed); ok {
				line = here
			}
		}
		out = append(out, line)
	}
	return out
}

// fileSetExcludes are the patterns a folder set's backup leaves out: the set's
// own, the branches its selection drops and, on a node, the folder of the
// repositories the node keeps itself, which it must never back up.
func (s *Service) fileSetExcludes(own, anchored []string) []string {
	out := append(s.excludesAsSeenHere(own), excludedBranches(anchored)...)
	if s.cfg.Mode == config.ModeNode {
		out = append(out, path.Join(s.cfg.HostMountRoot, nodeRestFolder))
	}
	return out
}

// errFileSetNotFound is the user-safe error for an unknown file-set id (the
// raw store error would leak SQL wording through the API surface).
var errFileSetNotFound = errors.New("file set not found")

// errFileSetEmptySelection is D-06's refusal shape for the file-set boundary;
// the PATCH handler maps it (errors.Is) to the machine-routable
// "empty-selection" envelope code, exactly as the containers' boundary does
// for errEmptySelection. A file set cannot mean "back up nothing" — a set with
// zero included folders is either a mistake or a set the user no longer wants,
// so the message orients to removing the set rather than "select something".
var errFileSetEmptySelection = errors.New("a file set needs at least one folder selected; use Remove set if you no longer want this set")

// FileSetView is the per-set row returned by ListFileSetViews — the files
// domain's counterpart of VMView. LastBackup is the unix time of the last
// successful backup run (0 = never; runs-based, so listing never spawns a
// restic process per row). PathExists reports whether the set's resolved
// source folder currently exists under the host mount — false for a vanished
// folder AND for the path-less sets DiscoverFileSets creates, so the UI can
// flag "set path before backup".
type FileSetView struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Path       string   `json:"path"`
	Excludes   []string `json:"excludes"`
	Enabled    bool     `json:"enabled"`
	LastBackup int64    `json:"lastBackup"`
	PathExists bool     `json:"pathExists"`
	// SelectedPaths is the set's tree selection (Phase 4, D-03) served back for
	// the editor: the same flat encoding the containers' backupPaths uses
	// (bare entries are included roots, "!"-prefixed are deselected branches),
	// in mount-root absolute space. Omitempty keeps the NULL legacy switch
	// ("never touched by the tree") distinguishable on the wire from a written
	// selection — a never-edited set must not render a tree state it never had.
	SelectedPaths []string `json:"selectedPaths,omitempty"`
	// ScheduleCadence is the set's per-item schedule override (#199); empty means
	// it follows the Folders domain schedule. Always sent, so the interface can
	// show the cadence without a second request.
	ScheduleCadence string `json:"scheduleCadence"`
	// Repo is the set's OWN repository (#204); empty means it follows the
	// Folders domain repository. Always sent, so the card can show where a set
	// actually backs up without a second request - and so a set that HAS an
	// override says so, rather than looking like every other set while its
	// snapshots live somewhere else entirely.
	Repo string `json:"repo"`
	// RepoEffective is where this set's backups actually land, already resolved:
	// the override if there is one, otherwise the domain path. Computed here so
	// the sentence on the card comes from the same resolution the backup runs
	// through, not from a second copy in the interface that can drift.
	RepoEffective string `json:"repoEffective"`
	// EffectiveSchedule is what actually happens to this set: which schedule
	// backs it up, whether two of them do, or whether none does. Computed here
	// rather than in the interface so the sentence on the Folders card comes from
	// the same rules the scheduler runs, not from a second copy that can drift
	// (#199: three controls that all read like scheduling, and the combination
	// that looks most sensible silently protects nothing).
	EffectiveSchedule schedule.EffectiveSchedule `json:"effectiveSchedule"`
	Placement         placementView              `json:"placement"`
	// homeBackups is how many backups the listing found at the set's home, nil
	// when the home was not listed.
	homeBackups *int
}

// ListFileSetViews returns all configured file sets with their last-backup
// time and source-path existence.
func (s *Service) ListFileSetViews(ctx context.Context) ([]FileSetView, error) {
	sets, err := s.store.ListFileSets()
	if err != nil {
		return nil, fmt.Errorf("list file sets: %w", err)
	}
	// Read once for the whole list: the effective schedule depends on four
	// settings fields, and asking per set would issue N identical reads.
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, fmt.Errorf("read settings: %w", err)
	}
	// Dated from the backups a set owns, as on the container and VM lists.
	var snapTimes map[string]int64
	var homeCounts backupCounts
	snapTimesFailed := false
	if len(sets) > 0 {
		if m, c, sErr := s.LatestFileSetBackupTimes(ctx); sErr != nil {
			log.Printf("api: list file sets: latest backup times: %v", sErr)
			snapTimesFailed = true
		} else {
			snapTimes, homeCounts = m, c
		}
	}
	views := make([]FileSetView, 0, len(sets))
	for _, set := range sets {
		v := FileSetView{
			ID:                set.ID,
			Name:              set.Name,
			Path:              set.Path,
			Excludes:          set.Excludes,
			Enabled:           set.Enabled,
			ScheduleCadence:   set.ScheduleCadence,
			Repo:              set.Repo,
			EffectiveSchedule: schedule.EffectiveFileSetSchedule(set, settings),
		}
		// Resolved through the same helper the backup uses, so the card and the
		// run can never disagree about where this set goes. An unresolvable
		// override is shown as the raw stored value rather than swallowed: a
		// location that cannot resolve is exactly what the user has to see.
		if eff, rErr := s.fileSetRepoPath(settings, set); rErr == nil {
			v.RepoEffective = eff
		} else {
			v.RepoEffective = set.Repo
		}
		if v.Excludes == nil {
			v.Excludes = []string{}
		}
		// The stored form is served back verbatim — never re-normalized here:
		// the compile (fileSetPositionals) is what re-runs the shared
		// NormalizeSelection, and the view is a mirror of the column. nil stays
		// nil so omitempty drops the key (the NULL legacy switch).
		v.SelectedPaths = set.SelectedPaths
		run, _ := s.store.LastSuccessfulBackup(set.ID)
		unlisted := snapTimesFailed || restic.IsRemoteRepo(v.RepoEffective)
		if finished, _ := lastBackupDate(run, snapTimes[set.Name], unlisted); finished != nil {
			v.LastBackup = *finished
		}
		v.homeBackups = homeCounts.at(v.RepoEffective, set.Name)
		if resolved, rErr := paths.Resolve(s.cfg.HostMountRoot, set.Path); rErr == nil {
			if _, statErr := os.Stat(resolved); statErr == nil { //nolint:gosec // G703: resolved is containment-validated under the host mount root
				v.PathExists = true
			}
		}
		views = append(views, v)
	}
	return views, nil
}

// validateFileSet guards everything a file set feeds into: the name becomes a
// restic tag and a progress key, so it passes the same strict charset as
// container names; the path must be a relative subpath under the host mount,
// and, when checkPathExists is true, must also exist on disk. A patch checks
// the path only when it changes the path or enables the set, so a dead path
// does not block the rest of the set's settings. A path-less set is valid
// while it stays disabled, the shape DiscoverFileSets creates from fileset:
// tags alone.
func (s *Service) validateFileSet(fs store.FileSet, checkPathExists bool) error {
	if !validResourceName(fs.Name) {
		return errors.New("invalid file set name (letters, digits, . _ - only; must start with a letter or digit)")
	}
	if strings.TrimSpace(fs.Path) == "" {
		if fs.Enabled {
			return errors.New("file set has no source path: set a path before enabling it")
		}
		return nil
	}
	resolved, err := paths.Resolve(s.cfg.HostMountRoot, fs.Path)
	if err != nil {
		return errors.New("invalid path: must be a relative subpath under the host mount")
	}
	if checkPathExists {
		if _, statErr := os.Stat(resolved); statErr != nil { //nolint:gosec // G703: resolved is containment-validated under the host mount root
			return errors.New("source path not found under the host mount")
		}
	}
	return nil
}

// maxFileSetSelectedPaths caps one file-set selection: a tree save is a full
// overwrite of the column, so the cap bounds both the JSON blob and the
// normalize/compile work per save — the same ceiling SetExcludeCaches puts on
// the per-root exclusion map, matched so no editor surface can differ.
const maxFileSetSelectedPaths = 64

// SetFileSetSelectedPaths validates and stores a file set's tree selection —
// the file-set twin of SetBackupPaths (the containers' flat-set setter), and
// the only writer the tree editor reaches through (the PATCH handler's
// selectedPaths field lands here). Adapted, not copied, from SetBackupPaths:
// the anchor is the set's OWN resolved root (its Path under the host mount),
// not a mount translation, and entries live in mount-root absolute space (A2)
// — they are never container-translated.
//
// Per-entry validation runs BEFORE any store write (atomic whole-save
// rejection): a list whose 40th entry escapes the root must leave the prior
// selection untouched, not half-apply. Each entry is trimmed, split into its
// class (SplitExclusion — the "!" prefix is the excluded-branch carrier),
// cleaned, and must EQUAL the set's resolved root or lie strictly below it
// (isStrictDescendant — segment-aligned, so /data/doc can never pass for a
// root /data/docs; the same containment primitive fileSetPositionals
// re-anchors with at compile time, which stays layer 2 of RESEARCH Pitfall 2).
// The raw entry text goes back into the error so the log identifies the
// offender; the envelope scrubs it to [path] on the way out.
//
// The validated list is then normalized through the shared NormalizeSelection
// (dedupe, per-class maximal-root prune, canonical order — never a second
// pruning site), and only a list that still has at least one INCLUDE survives:
// zero includes is refused with errFileSetEmptySelection (D-06) before any
// write, so a refused deselect leaves the prior selection structurally
// untouched — the read-side stale-root re-anchor in fileSetPositionals remains
// the defense for anything already stored.
func (s *Service) SetFileSetSelectedPaths(_ context.Context, id string, entries []string) error {
	if len(entries) > maxFileSetSelectedPaths {
		return fmt.Errorf("too many selected paths (%d, max %d)", len(entries), maxFileSetSelectedPaths)
	}
	set, err := s.store.GetFileSet(id)
	if err != nil {
		return errFileSetNotFound
	}
	root, err := paths.Resolve(s.cfg.HostMountRoot, set.Path)
	if err != nil {
		return fmt.Errorf("file set %q has no valid source path to select folders under", set.Name)
	}
	cleaned := make([]string, 0, len(entries))
	for _, e := range entries {
		e = strings.TrimSpace(e)
		if e == "" {
			return errors.New("empty selected path")
		}
		bare, excluded := SplitExclusion(e)
		if bare == "" {
			return fmt.Errorf("empty excluded path %q", e)
		}
		bare = path.Clean(bare)
		if bare != root && !isStrictDescendant(bare, root) {
			return fmt.Errorf("selected path %q is not under the set's source folder", e)
		}
		if excluded {
			bare = ExclusionPrefix + bare
		}
		cleaned = append(cleaned, bare)
	}
	normalized := NormalizeSelection(cleaned)
	if len(includesOnly(normalized)) == 0 {
		return errFileSetEmptySelection
	}
	if err := s.store.SetFileSetSelectedPaths(id, normalized); err != nil {
		return fmt.Errorf("store file set selection: %w", err)
	}
	return nil
}

// errFileSetRepoUnreachable means fileSetHasBackups could not ask the set's
// repository: it is established but not mounted, or its established marker
// could not be read. The set then counts as having backups.
var errFileSetRepoUnreachable = errors.New("its repository could not be checked right now (not reachable)")

// fileSetHasBackups reports whether the file set id already has at least one
// recorded successful backup run, i.e. fileset:<Name>-tagged snapshots exist
// in the repo. handlePatchFileSet refuses a name change when this is true,
// since those snapshots stay tagged with the old name and are never
// re-tagged.
func (s *Service) fileSetHasBackups(ctx context.Context, id string) (bool, error) {
	run, err := s.store.LastSuccessfulBackup(id)
	if err != nil {
		return false, err
	}
	if run != nil {
		return true, nil
	}
	// The listing below reads a missing local repo directory as never
	// established, even when the marker could not be read, so that case is
	// caught here first.
	set, sErr := s.store.GetFileSet(id)
	if sErr != nil {
		return false, errFileSetNotFound
	}
	settings, gErr := s.store.GetSettings()
	if gErr != nil {
		return false, fmt.Errorf("read settings: %w", gErr)
	}
	if repo, rErr := s.fileSetRepoPath(settings, set); rErr == nil {
		if s.repoEstablishmentOf(repo) == repoEstablishmentUnknown {
			return true, errFileSetRepoUnreachable
		}
	}
	// A Discover-rebuilt set has real fileset:<Name> snapshots in the repo
	// but a fresh id with no run rows, so the runs table alone would miss it.
	snaps, err := s.SnapshotsFileSet(ctx, id, "local")
	if err != nil {
		if errors.Is(err, errFileSetNotFound) {
			return false, err
		}
		if errors.Is(err, ErrBackupPathNotMounted) {
			return true, errFileSetRepoUnreachable
		}
		return true, fmt.Errorf("%w: %v", errFileSetRepoUnreachable, err)
	}
	return len(snaps) > 0, nil
}

// fileSetNameAdoptable decides whether a create, or a repository or
// pre-backup name change, may land a file set on name: it refuses when
// fileset:<name> snapshots already exist in the repository this set will
// use, unless every one of them recorded a path at or below the resolved
// source, the same folder coming back. A listing failure refuses too, as in
// fileSetHasBackups.
func (s *Service) fileSetNameAdoptable(ctx context.Context, name, repoOverride, path string) error {
	settings, err := s.store.GetSettings()
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}
	repo, err := s.fileSetRepoPath(settings, store.FileSet{Name: name, Repo: repoOverride})
	if err != nil {
		return err
	}
	mode := s.repoModeFor(settings, "files", "local", repo)
	snaps, err := s.snapshotsForTag(ctx, repo, mode, "fileset:"+name)
	if err != nil {
		return fmt.Errorf("%q: leftover backups could not be checked: %w", name, err)
	}
	if len(snaps) == 0 {
		return nil
	}
	resolved, rErr := paths.Resolve(s.cfg.HostMountRoot, path)
	if rErr != nil {
		return fmt.Errorf("%q already has backups; set a valid path so its source can be compared, or bring the old set back with Discover, or delete its old snapshots first", name)
	}
	for _, snap := range snaps {
		if !snapshotPathsMatchRoot(snap.Paths, resolved) {
			return fmt.Errorf("%q already has backups from a different source folder; bring the old set back with Discover, or delete its old snapshots first", name)
		}
	}
	return nil
}

// snapshotPathsMatchRoot reports whether every one of a snapshot's recorded
// paths is the resolved root itself or lies strictly below it. A set with a
// tree selection records the selected subpaths, never the root, so this is
// what tells "the same folder coming back" from a recorded parent or a
// disjoint folder wearing the same name.
func snapshotPathsMatchRoot(recorded []string, resolved string) bool {
	if len(recorded) == 0 {
		return false
	}
	for _, p := range recorded {
		if p != resolved && !isStrictDescendant(p, resolved) {
			return false
		}
	}
	return true
}

// containerHasBackups / vmHasBackups are fileSetHasBackups for the other two
// domains. An item's snapshots stay in the repository they were written to,
// so re-pointing an item that already has some splits its history, and the
// old half stays invisible, never pruned and reachable only through restic by
// hand.
//
// The runs table alone is not enough: an item rebuilt by Discover after a
// /config loss has real snapshots but a fresh id with no run rows. The
// interface's lastBackup lock misses that case, so the server refuses.
func (s *Service) containerHasBackups(ctx context.Context, name string) (bool, error) {
	tg, err := s.store.GetTargetByContainer(name)
	if err == nil {
		if run, rErr := s.store.LastSuccessfulBackup(tg.ID); rErr == nil && run != nil {
			return true, nil
		}
	}
	id := s.containerIdentity(name)
	dumps := s.containerDumpIdentity(name)
	if readErr := partialIdentityErr(id, dumps); readErr != nil {
		return false, fmt.Errorf("its backups could not be checked: %w", readErr)
	}
	snaps, err := s.containerSnapshotsOf(ctx, name, "local", id, dumps)
	if err != nil {
		// Unreadable is not "empty": refusing conservatively is the safe way
		// round, because the cost of being wrong the other way is a split
		// history nobody can see.
		return true, nil //nolint:nilerr // deliberate: unknown counts as "has backups"
	}
	return len(snaps) > 0, nil
}

func (s *Service) vmHasBackups(ctx context.Context, name string) (bool, error) {
	vm, err := s.store.GetVMTargetByName(name)
	if err == nil {
		if run, rErr := s.store.LastSuccessfulBackup(vm.ID); rErr == nil && run != nil {
			return true, nil
		}
	}
	id := s.vmIdentity(name)
	if id.readErr != nil {
		return false, fmt.Errorf("its backups could not be checked: %w", id.readErr)
	}
	snaps, err := s.vmSnapshotsOf(ctx, name, "local", id)
	if err != nil {
		return true, nil //nolint:nilerr // see containerHasBackups
	}
	return len(snaps) > 0, nil
}

// SnapshotsFileSet lists restic snapshots for a single file set, filtered by
// the "fileset:<Name>" tag its backups write — the files counterpart of
// SnapshotsVM. id is the set's stable store id; source selects the local or
// off-site repo.
func (s *Service) SnapshotsFileSet(ctx context.Context, id, source string) ([]restic.Snapshot, error) {
	set, err := s.store.GetFileSet(id)
	if err != nil {
		return nil, errFileSetNotFound
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, fmt.Errorf("read settings: %w", err)
	}
	repo, err := s.fileSetRepoFor(settings, set, source)
	if err != nil {
		return nil, err
	}
	mode := s.repoModeFor(settings, "files", source, repo)
	// A listing before any backup has run is "no snapshots yet", not an error.
	if localRepoMissing(repo) {
		// #55 vs #120: only surface "not mounted" when the backing store is truly
		// absent. If the destination IS mounted, this is a fresh/phantom repo on a
		// healthy disk, so report an empty list (EnsureRepo re-establishes on write).
		if s.repoEstablished(repo) && !s.destinationMounted(repo) {
			return nil, ErrBackupPathNotMounted // #55: backing store not mounted
		}
		return nil, nil
	}
	all, err := s.listSnapshots(ctx, repo, mode)
	if err != nil {
		return nil, err
	}
	tag := "fileset:" + set.Name
	out := make([]restic.Snapshot, 0, len(all))
	for _, snap := range all {
		for _, t := range snap.Tags {
			if t == tag {
				out = append(out, snap)
				break
			}
		}
	}
	return out, nil
}

// ListSnapshotFilesFileSet lists the files of one of the set's own snapshots
// for a selective restore, and the folder a pick has to lie in. A snapshot of
// another set is refused, so no set's tree is listed through another's route.
func (s *Service) ListSnapshotFilesFileSet(ctx context.Context, id, snapshotID, source string) ([]restic.FileEntry, string, error) {
	if !backup.ValidSnapshotID(snapshotID) {
		return nil, "", backup.ErrInvalidSnapshotID
	}
	snaps, err := s.SnapshotsFileSet(ctx, id, source)
	if err != nil {
		return nil, "", err
	}
	if !snapshotBelongs(snaps, snapshotID) {
		return nil, "", notInListing{snapshotID, "file set"}
	}
	// Loaded for its repository override (#204): a set with its own repo is
	// listed FROM that repo, and reading the domain's would report "snapshot
	// not found" for a snapshot that exists.
	set, err := s.store.GetFileSet(id)
	if err != nil {
		return nil, "", errFileSetNotFound
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, "", fmt.Errorf("read settings: %w", err)
	}
	repo, err := s.fileSetRepoFor(settings, set, source)
	if err != nil {
		return nil, "", err
	}
	files, err := s.lsSelfHeal(ctx, repo, snapshotID, s.repoModeFor(settings, "files", source, repo))
	return files, fileSetPickRoot(snaps, snapshotID), err
}

// fileSetPickRoot is the folder every path picked from a set's snapshot has to
// lie in, the one buildFileSetFilesPlan holds a pick to. It is empty for a
// snapshot that records no root, where anything may be picked.
func fileSetPickRoot(snaps []restic.Snapshot, snapshotID string) string {
	root := path.Clean(snapshotRestoreRoot(snaps, snapshotID))
	if root == "." || root == "/" {
		return ""
	}
	return root
}

// fileSetRestorePlan carries everything prepareRestoreFileSet validated and
// resolved so the restic work can run detached from the request that asked for
// it (StartRestoreFileSet), mirroring toPathRestorePlan.
type fileSetRestorePlan struct {
	repo       string
	mode       restic.Mode
	snapshotID string
	setID      string // runs.target_id the detached run is recorded against
	setName    string // progress key suffix ("files:<name>")
	inPlace    string // in-place: the set's resolved source path (engine.RestorePath); "" = to-folder
	target     string // to-folder: the resolved alternate folder under the host mount ("" = in-place)
	subtree    string // to-folder: the SNAPSHOT's own tree node covering ALL its recorded paths - the <id>:<subtree> restore root ("" = path-less snapshot or roots with no shared ancestor -> whole-tree fallback)
	// file is set when subtree is a single file, which lands inside target
	// under its own name.
	file bool
	// beside is set for a restore next to the set's folder: target then lies
	// in the copy this names, which the restore creates.
	beside *besideRoot
}

// prepareRestoreFileSet performs ALL of a file-set restore's validation and
// resolution synchronously — so a bad request fails immediately with a clear
// error — and creates the alternate target folder once containment passes.
//
// SEC: the snapshot id passes the strict hex guard (backup.ValidSnapshotID)
// and must belong to THIS set (tag-scoped via SnapshotsFileSet +
// snapshotBelongs, like prepareRestoreToPath), so one set's data can't be
// extracted through another's route. An empty targetSubPath restores IN PLACE
// over the set's source folder — destructive, therefore confirm-gated (never
// silent); a non-empty targetSubPath is resolved with paths.Resolve under the
// host mount (rejects absolute/`..` escapes) and created only AFTER
// containment passes — non-destructive, so no confirm needed (same as
// RestoreContainerToPath).
func (s *Service) prepareRestoreFileSet(ctx context.Context, id, snapshotID, source, targetSubPath string, confirm bool) (fileSetRestorePlan, error) {
	set, err := s.store.GetFileSet(id)
	if err != nil {
		return fileSetRestorePlan{}, errFileSetNotFound
	}
	if !validItemSource(source) {
		return fileSetRestorePlan{}, errInvalidItemSource
	}
	if !backup.ValidSnapshotID(snapshotID) {
		return fileSetRestorePlan{}, backup.ErrInvalidSnapshotID
	}

	plan := fileSetRestorePlan{snapshotID: snapshotID, setID: set.ID, setName: set.Name}
	if sub := strings.TrimSpace(targetSubPath); sub != "" {
		// Alternate folder: shared containment helper (path.Cleans the input and
		// rejects an absolute path or any "../" that would escape the mount).
		t, rErr := paths.ResolveForWrite(s.cfg.HostMountRoot, sub)
		if rErr != nil {
			return fileSetRestorePlan{}, errors.New("invalid target folder: must be a relative subpath under the host mount")
		}
		if err := s.guardRestoreFolder(t); err != nil {
			return fileSetRestorePlan{}, err
		}
		plan.target = t
	} else {
		// In-place: writes over the set's source folder — require the explicit
		// confirmation (same sentinel discipline as prepareRestore).
		if !confirm {
			return fileSetRestorePlan{}, backup.ErrNotConfirmed
		}
		// A discovered, path-less set has no original location to restore to —
		// say so instead of letting paths.Resolve report a misleading traversal
		// error for "" (restore-to-folder works without a path).
		if strings.TrimSpace(set.Path) == "" {
			return fileSetRestorePlan{}, fmt.Errorf("file set %q has no source path configured: restore to a folder instead, or set a path first", set.Name)
		}
		src, rErr := paths.Resolve(s.cfg.HostMountRoot, set.Path)
		if rErr != nil {
			return fileSetRestorePlan{}, errors.New("invalid file set path: must be a relative subpath under the host mount")
		}
		if err := s.refuseLinkOutOfMount([]string{src}); err != nil {
			return fileSetRestorePlan{}, err
		}
		if err := s.guardInPlaceRestore([]string{src}); err != nil {
			return fileSetRestorePlan{}, err
		}
		plan.inPlace = src
	}

	// Scope to THIS set: the snapshot must be one of ITS snapshots.
	snaps, err := s.SnapshotsFileSet(ctx, id, source)
	if err != nil {
		return fileSetRestorePlan{}, err
	}
	if !snapshotBelongs(snaps, snapshotID) {
		return fileSetRestorePlan{}, notInListing{snapshotID, "file set"}
	}
	// Take the to-folder restore subtree from the SNAPSHOT itself, NOT a
	// recompute of set.Path: HostMountRoot may have changed since the backup, and
	// a recomputed <id>:<path> selector would then miss and fail. It is the node
	// covering EVERY path the snapshot recorded - a set whose selection is two
	// sub-folders records two roots, and taking only the first restored half the
	// set while reporting success. Empty (a path-less snapshot) falls back to a
	// whole-tree restore in runRestoreFileSet; it is unused for an in-place
	// restore.
	plan.subtree = snapshotRestoreRoot(snaps, snapshotID)

	// D-08 (Phase 4 file-sets parity): an in-place restore writes back over the
	// set's source folder, so before anything destructive the set's COMPILED
	// selection — the same fileSetPositionals the backup ran, so guard and
	// backup can never disagree about what the set selects — is mapped against
	// the chosen snapshot's recorded Paths (RESTORE-01: selectors come from the
	// snapshot, never replayed from storage). An empty intersection is refused
	// here, synchronously, the exact failure mode the container route's
	// mapRestorePaths guard prevents: a restore that would miss mid-loop AFTER
	// the folder was torn down.
	//
	// Scoped to the in-place route on purpose (plan Open Question 1): a
	// to-folder restore is non-destructive and its subtree comes from the
	// SNAPSHOT, so a selection that no longer matches it must not abort
	// (TestRestoreFileSetToFolder's cross-root snapshot keeps restoring).
	// Snapshots with no recorded Paths (pre-RESTORE-01 shapes) have nothing to
	// map against and keep restoring whole — the degenerate case the
	// pre-existing in-place pin covers.
	if plan.inPlace != "" {
		if chosen := chosenSnapshot(snaps, snapshotID); chosen != nil && len(chosen.Paths) > 0 {
			compiled := fileSetPositionals(set.SelectedPaths, plan.inPlace)
			// skipped is deliberately unreported: this guard's only job is the
			// empty-intersection abort (minimum D-08) — the restore itself
			// hands restic the whole-snapshot path, so there are no per-path
			// skips to surface on this route.
			// The third return is unused here on purpose: this guard only
			// answers "is the intersection empty", and the restore it guards
			// hands restic the set's own root (plan.inPlace), never one of these
			// mapped paths - so no unchecked selector can reach the engine.
			mapped, _, _ := mapRestorePaths(compiled, chosen.Paths)
			if len(mapped) == 0 {
				return fileSetRestorePlan{}, errors.New("nothing to restore for this set from this snapshot")
			}
		}
	}

	settings, err := s.store.GetSettings()
	if err != nil {
		return fileSetRestorePlan{}, fmt.Errorf("read settings: %w", err)
	}
	repo, err := s.fileSetRepoFor(settings, set, source)
	if err != nil {
		return fileSetRestorePlan{}, err
	}
	plan.repo = repo
	plan.mode = s.repoModeFor(settings, "files", source, repo)

	// Create the alternate target dir ONLY after every validation passed. Use the
	// readable (0o755) variant: the restore target lives on a user-visible / synced
	// share, so the operator's non-root SMB user must be able to read what root
	// restored there (see EnsureDirReadable).
	if plan.target != "" && !isPlanOnly(ctx) {
		if err := makeRestoreFolder(ctx, plan.target, paths.EnsureDirReadable); err != nil {
			return fileSetRestorePlan{}, fmt.Errorf("create target folder: %w", err)
		}
	}
	if err := s.markFileSubtree(ctx, &plan); err != nil {
		return fileSetRestorePlan{}, err
	}
	return plan, nil
}

// runRestoreFileSet restores an already-validated file-set plan: in place
// (restic restores the set's source path back to its own location) or the
// whole snapshot tree into the alternate target folder.
func (s *Service) runRestoreFileSet(ctx context.Context, plan fileSetRestorePlan) error {
	// Hold the domain repo lock for the restic work: scheduled backups bypass
	// batchActive by design and the domain lock is the layer they DO respect
	// (see executeRestore).
	unlock := s.lockDomainFor("files", "restore")
	defer unlock()
	if plan.inPlace != "" {
		if err := s.refuseLinkOutOfMount([]string{plan.inPlace}); err != nil {
			return err
		}
		return s.engine.RestorePath(ctx, plan.repo, plan.snapshotID, plan.inPlace, plan.mode)
	}
	if plan.subtree != "" {
		// Restore the snapshot's OWN subtree directly INTO the chosen folder, so its
		// contents land at <target>/… — not <target>/host/user/… (issue #62's nested
		// restore, which a bare RestoreInclude("/") produces).
		return s.engine.RestoreSubtreeTo(ctx, plan.repo, plan.snapshotID, plan.subtree, plan.subtreeTarget(), plan.mode)
	}
	// Degenerate fallback: a snapshot with no recorded path — restore the whole tree
	// rather than emit an invalid "<id>:" selector.
	return s.engine.RestoreInclude(ctx, plan.repo, plan.snapshotID, "/", plan.target, plan.mode)
}

// markFileSubtree finds out whether a to-folder plan's subtree is a single
// file. A folder's contents land in the target folder, which a file would
// take the place of.
func (s *Service) markFileSubtree(ctx context.Context, plan *fileSetRestorePlan) error {
	if plan.target == "" || plan.subtree == "" {
		return nil
	}
	file, err := s.engine.HoldsFile(ctx, plan.repo, plan.snapshotID, plan.subtree, plan.mode)
	if err != nil {
		return fmt.Errorf("read snapshot contents: %w", err)
	}
	plan.file = file
	return nil
}

// subtreeTarget is where a to-folder plan restores its subtree.
func (p fileSetRestorePlan) subtreeTarget() string {
	if p.file {
		return path.Join(p.target, path.Base(p.subtree))
	}
	return p.target
}

// StartRestoreFileSet launches a file-set restore in a background goroutine
// and returns immediately (see StartRestoreToPath for why). ALL validation
// runs synchronously (a bad request fails right away, no goroutine); the
// resolved alternate target folder ("" for an in-place restore) is returned in
// the ack so the UI can show it. The detached run publishes "files:<name>"
// progress (phase "restore"), registers a cancel key, and records a run (kind
// "restore") against the set's stable id so the outcome — including the real
// restic error text — lands in the run history.
//
// Shares batchActive with backups and the other restores; returns
// ("", false, nil) when one is already running. opts.Beside restores into a
// new folder next to the set's own, which the ack then names, and takes no
// targetSubPath.
func (s *Service) StartRestoreFileSet(ctx context.Context, id, snapshotID, source, targetSubPath string, confirm bool, opts RestoreOptions) (string, bool, error) {
	if opts.Beside && strings.TrimSpace(targetSubPath) != "" {
		return "", false, errors.New("a restore next to the original takes no target folder")
	}
	if !s.batchActive.CompareAndSwap(false, true) {
		return "", false, nil
	}
	var plan fileSetRestorePlan
	var err error
	if opts.Beside {
		plan, err = s.prepareRestoreFileSetBeside(ctx, id, snapshotID, source)
	} else {
		plan, err = s.prepareRestoreFileSet(ctx, id, snapshotID, source, targetSubPath, confirm)
	}
	if err != nil {
		s.batchActive.Store(false)
		return "", false, err
	}
	bctx := context.WithoutCancel(ctx)
	rkey := "files:" + plan.setName // the exact progBegin key this restore publishes under
	go func() {
		var runID string // see StartRestoreFiles's identical goroutine for why this is declared here
		defer s.recoverOperation("restore file set: "+id, nil, func(msg string) {
			// A panic is a genuine failure, never restic.ErrRestoreMetadataOnly, so
			// finishRestoreRun directly (bypassing concludeFileSetRestore's
			// metadata-only downgrade) is the correct, simpler call here.
			s.finishRestoreRun(runID, "", errors.New(msg))
		})
		defer s.batchActive.Store(false)
		tctx, tcancel := context.WithTimeout(bctx, restoreTimeout)
		defer tcancel()
		rctx, cancel := context.WithCancel(tctx)
		defer cancel()
		s.registerCancel(rkey, cancel)
		defer s.unregisterCancel(rkey)
		if opts.BackupFirst && plan.inPlace != "" {
			err := s.backupBeforeRestore(rctx, rkey, plan.setID, plan.snapshotID, func(ctx context.Context) error {
				return s.saveFileSetState(ctx, plan.setID)
			})
			if err != nil {
				log.Printf("api: restore file set: %q failed: %v", plan.setName, err) //nolint:gosec // G706: name is %q-quoted
				return
			}
		}
		runID = s.beginRestoreRunForTarget(plan.setID)
		pctx, startedAt := s.progBegin(rctx, rkey, "restore")
		undo := func() {}
		var rerr error
		if plan.beside != nil {
			undo, rerr = s.runRestoreFileSetBeside(pctx, plan)
		} else {
			rerr = s.runRestoreFileSet(pctx, plan)
		}
		if err := s.concludeFileSetRestore(runID, rkey, plan.snapshotID, rerr, startedAt); err != nil {
			undo()
			log.Printf("api: restore file set: %q failed: %v", plan.setName, err) //nolint:gosec // G706: name is %q-quoted
		}
	}()
	if plan.beside != nil {
		return plan.beside.copy, true, nil
	}
	return plan.target, true, nil
}

// fileSetFilesRestorePlan carries everything prepareRestoreFileSetFiles validated
// and resolved so the restic work can run detached from the request that asked
// for it (StartRestoreFileSetFiles) — the selective (pick-some-files) counterpart
// of fileSetRestorePlan.
type fileSetFilesRestorePlan struct {
	repo       string
	mode       restic.Mode
	snapshotID string
	setID      string   // runs.target_id the detached run is recorded against
	setName    string   // progress key suffix ("files:<name>")
	paths      []string // cleaned selection, containment-validated
	subtree    string   // the SNAPSHOT's own backed-up root (Paths[0]); "" = path-less snapshot
	target     string   // to-folder: the resolved alternate folder under the host mount ("" = in-place)
}

// prepareRestoreFileSetFiles performs ALL of a selective file-set restore's
// validation and resolution synchronously — so a bad request fails immediately
// with a clear error — and creates the alternate target folder once containment
// passes. It is the files-domain counterpart of prepareRestoreFiles (containers).
//
// SEC: confirm-gated (like the container file-level restore); the snapshot id
// passes the strict hex guard (backup.ValidSnapshotID) and must belong to THIS
// set (tag-scoped via SnapshotsFileSet + snapshotBelongs), so one set's data
// can't be extracted through another's route. Empty targetSubPath restores IN
// PLACE (each selected path back to its absolute location, restic target "/"),
// so every path is re-validated inside the host mount (paths.Within,
// defense-in-depth). A non-empty targetSubPath is resolved with paths.Resolve
// under the host mount (rejects absolute/`..` escapes) and, when the snapshot has
// a backed-up root, every selected path must sit within that subtree (a traversal
// guard: the selection feeds --include patterns). The target dir is created
// (EnsureDirReadable, 0o755) only AFTER all containment passes.
func (s *Service) prepareRestoreFileSetFiles(ctx context.Context, id, source, snapshotID string, filePaths []string, targetSubPath string, confirm bool) (fileSetFilesRestorePlan, error) {
	if !confirm {
		return fileSetFilesRestorePlan{}, backup.ErrNotConfirmed
	}
	set, err := s.store.GetFileSet(id)
	if err != nil {
		return fileSetFilesRestorePlan{}, errFileSetNotFound
	}
	if !validItemSource(source) {
		return fileSetFilesRestorePlan{}, errInvalidItemSource
	}
	// Cheap guards BEFORE the snapshot listing: a malformed id or an empty
	// selection must fail fast without a (possibly remote, slow) restic snapshots
	// call — the pre-refactor order. buildFileSetFilesPlan re-checks both, so the
	// shared path stays safe on its own.
	if !backup.ValidSnapshotID(snapshotID) {
		return fileSetFilesRestorePlan{}, backup.ErrInvalidSnapshotID
	}
	if len(filePaths) == 0 {
		return fileSetFilesRestorePlan{}, errors.New("no files selected")
	}
	// Scope to THIS set: the snapshot must be one of ITS snapshots.
	snaps, err := s.SnapshotsFileSet(ctx, id, source)
	if err != nil {
		return fileSetFilesRestorePlan{}, err
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return fileSetFilesRestorePlan{}, fmt.Errorf("read settings: %w", err)
	}
	repo, err := s.fileSetRepoFor(settings, set, source)
	if err != nil {
		return fileSetFilesRestorePlan{}, err
	}
	return s.buildFileSetFilesPlan(ctx, snaps, snapshotID, set.ID, set.Name, repo, s.repoModeFor(settings, "files", source, repo), filePaths, targetSubPath)
}

// buildFileSetFilesPlan builds a validated selective plan from ALREADY resolved
// snaps + repo/mode + the set identity. It is the shared core of both the local
// (settings-driven) prepareRestoreFileSetFiles and the foreign (session-driven)
// prepareForeignFileSetFilesRestore, so the containment/target guards are written
// once and both paths inherit them.
//
// SEC: the snapshot id passes the strict hex guard (backup.ValidSnapshotID) and
// must belong to the passed snaps (tag-scoped by the caller via SnapshotsFileSet
// or snapshotsForTag), so one set's data can't be extracted through another's
// route. Empty targetSubPath restores IN PLACE (each selected path back to its
// absolute location, restic target "/"), so every path is re-validated inside the
// host mount (paths.Within, defense-in-depth). A non-empty targetSubPath is
// resolved with paths.Resolve under the host mount (rejects absolute/`..` escapes)
// and, when the snapshot has a backed-up root, every selected path must sit within
// that subtree (a traversal guard: the selection feeds --include patterns). The
// target dir is created (EnsureDirReadable, 0o755) only AFTER all containment passes.
func (s *Service) buildFileSetFilesPlan(ctx context.Context, snaps []restic.Snapshot, snapshotID, setID, setName, repo string, mode restic.Mode, filePaths []string, targetSubPath string) (fileSetFilesRestorePlan, error) {
	if !backup.ValidSnapshotID(snapshotID) {
		return fileSetFilesRestorePlan{}, backup.ErrInvalidSnapshotID
	}
	if len(filePaths) == 0 {
		return fileSetFilesRestorePlan{}, errors.New("no files selected")
	}

	// Clean each selected path once, so the path we validate is the path we run.
	cleaned := make([]string, 0, len(filePaths))
	for _, p := range filePaths {
		cleaned = append(cleaned, path.Clean(p))
	}

	if !snapshotBelongs(snaps, snapshotID) {
		return fileSetFilesRestorePlan{}, notInListing{snapshotID, "file set"}
	}
	// The subtree comes from the SNAPSHOT itself (the node covering all of its
	// recorded paths - taking only the first made every file under a second
	// recorded root fail this guard, with no other non-destructive route to it), NOT a
	// recompute of set.Path — HostMountRoot may have changed since the backup. A
	// "." or "/" clean means a path-less snapshot (degenerate discovered set).
	subtree := fileSetPickRoot(snaps, snapshotID)

	plan := fileSetFilesRestorePlan{
		repo:       repo,
		mode:       mode,
		snapshotID: snapshotID,
		setID:      setID,
		setName:    setName,
		paths:      cleaned,
		subtree:    subtree,
	}

	if sub := strings.TrimSpace(targetSubPath); sub != "" {
		t, rErr := paths.ResolveForWrite(s.cfg.HostMountRoot, sub)
		if rErr != nil {
			return fileSetFilesRestorePlan{}, errors.New("invalid target folder: must be a relative subpath under the host mount")
		}
		if err := s.guardRestoreFolder(t); err != nil {
			return fileSetFilesRestorePlan{}, err
		}
		// When the snapshot has a backed-up root, every selection must sit within it
		// — the selection becomes an --include relative to that subtree, so a path
		// outside it would be a client trying to reach beyond the set (traversal
		// guard). A path-less snapshot has no root to scope against; the whole-path
		// include fallback in runRestoreFileSetFiles is contained by --target alone.
		if subtree != "" {
			for _, c := range cleaned {
				if c != subtree && !strings.HasPrefix(c, subtree+"/") {
					return fileSetFilesRestorePlan{}, errors.New("restore file: selected path is outside the file set snapshot")
				}
			}
		}
		plan.target = t
	} else {
		// In place writes each path back to its absolute location, so every path must
		// sit within the host mount (defense-in-depth), exactly like the container
		// in-place file restore.
		for _, c := range cleaned {
			if !paths.Within(s.cfg.HostMountRoot, c) {
				return fileSetFilesRestorePlan{}, errors.New("restore file: path is outside the backup mount")
			}
		}
		if err := s.refuseLinkOutOfMount(cleaned); err != nil {
			return fileSetFilesRestorePlan{}, err
		}
		if err := s.guardInPlaceRestore(cleaned); err != nil {
			return fileSetFilesRestorePlan{}, err
		}
	}

	// Create the alternate target dir ONLY after every validation passed — readable
	// (0o755) variant, so the operator's non-root SMB user can read what root
	// restored to the synced share (see EnsureDirReadable / the v6.0.0 files fix).
	if plan.target != "" && !isPlanOnly(ctx) {
		if err := makeRestoreFolder(ctx, plan.target, paths.EnsureDirReadable); err != nil {
			return fileSetFilesRestorePlan{}, fmt.Errorf("create target folder: %w", err)
		}
	}
	return plan, nil
}

// runRestoreFileSetFiles restores each selected path of an already-validated
// selective plan. Like runRestoreFiles (containers) it is intentionally not
// atomic — restic writes per path — so a mid-batch failure names how many
// already went through and which path stopped it.
func (s *Service) runRestoreFileSetFiles(ctx context.Context, plan fileSetFilesRestorePlan) error {
	// Hold the domain repo lock for the restic work (see runRestoreFileSet).
	unlock := s.lockDomainFor("files", "restore")
	defer unlock()
	target := plan.target
	if target == "" {
		target = "/"
	}
	picked := pickedSteps(plan.paths, plan.target == "")
	for i, c := range plan.paths {
		if err := s.restorePicked(ctx, plan.repo, plan.snapshotID, picked[i], target, plan.mode); err != nil {
			if len(plan.paths) > 1 {
				return fmt.Errorf("restored %d of %d files, then failed on %q: %w", i, len(plan.paths), c, err)
			}
			return err
		}
	}
	return nil
}

// StartRestoreFileSetFiles launches a selective file-set restore in a background
// goroutine and returns immediately (see StartRestoreFileSet). ALL validation
// runs synchronously (a bad request fails right away, no goroutine); the resolved
// alternate target folder ("" for an in-place restore) is returned in the ack so
// the UI can show it. The detached run publishes "files:<name>" progress (phase
// "restore"), registers a cancel key, and records a run (kind "restore") against
// the set's stable id — with the same metadata-error tolerance as the whole-set
// restore (concludeFileSetRestore).
//
// Shares batchActive with backups and the other restores; returns
// ("", false, nil) when one is already running.
func (s *Service) StartRestoreFileSetFiles(ctx context.Context, id, source, snapshotID string, filePaths []string, targetSubPath string, confirm bool) (string, bool, error) {
	if !s.batchActive.CompareAndSwap(false, true) {
		return "", false, nil
	}
	plan, err := s.prepareRestoreFileSetFiles(ctx, id, source, snapshotID, filePaths, targetSubPath, confirm)
	if err != nil {
		s.batchActive.Store(false)
		return "", false, err
	}
	bctx := context.WithoutCancel(ctx)
	rkey := "files:" + plan.setName // the exact progBegin key this restore publishes under
	go func() {
		var runID string // see StartRestoreFiles's identical goroutine for why this is declared here
		defer s.recoverOperation("restore file set files: "+id, nil, func(msg string) {
			s.finishRestoreRun(runID, "", errors.New(msg)) // see StartRestoreFileSet for why not concludeFileSetRestore
		})
		defer s.batchActive.Store(false)
		tctx, tcancel := context.WithTimeout(bctx, restoreTimeout)
		defer tcancel()
		rctx, cancel := context.WithCancel(tctx)
		defer cancel()
		s.registerCancel(rkey, cancel)
		defer s.unregisterCancel(rkey)
		runID = s.beginRestoreRunForTarget(plan.setID)
		pctx, startedAt := s.progBegin(rctx, rkey, "restore")
		rerr := s.runRestoreFileSetFiles(pctx, plan)
		if err := s.concludeFileSetRestore(runID, rkey, plan.snapshotID, rerr, startedAt); err != nil {
			log.Printf("api: restore file set files: %q failed: %v", plan.setName, err) //nolint:gosec // G706: name is %q-quoted
		}
	}()
	return plan.target, true, nil
}

// DeleteBackupsFileSet removes every backup of a file set. From the local source
// it also forgets the set; from an off-site source it deletes at that target only
// and the set stays.
func (s *Service) DeleteBackupsFileSet(ctx context.Context, id, source string) error {
	if isEarlierSource(source) {
		return errEarlierDeleteAll
	}
	// Loaded first for its repository override (#204): this deletes the
	// snapshots of ONE set, and they live wherever that set backs up. Reading
	// the domain repository would report "no backups to delete yet" for a set
	// whose snapshots sit in its own repo - a refusal that looks like success.
	set, err := s.store.GetFileSet(id)
	if err != nil {
		return errFileSetNotFound
	}
	if isOffsiteSource(source) {
		_, err := s.forgetAtTarget(ctx, "files", "fileset:"+set.Name, source, taggedForItem, nil)
		return err
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}
	repo, err := s.fileSetRepoPath(settings, set)
	if err != nil {
		return err
	}
	// Refused when this repo is a remote primary flagged append-only in its
	// safety settings (#152), the same gate pruneDomain and DeleteSnapshot use:
	// this path runs Forget with prune, which reclaims space irreversibly.
	if f := s.primaryAppendOnly("files", repo); f != appendOnlyNone {
		return appendOnlyRefusal(f)
	}
	if err := s.requireExistingRepo(repo, "no backups to delete yet"); err != nil {
		return err
	}
	unlock, ok := s.tryLockDomainFor("files", "delete")
	if !ok {
		return s.busyErr("files", errDomainBusy)
	}
	defer unlock()
	mode := s.repoModeFor(settings, "files", "local", repo)
	s.unlockStale(ctx, repo, mode)

	// Collect this set's snapshot IDs (tag-filtered fileset:<Name>) and
	// forget them; the prune follows once the delete has answered.
	snaps, err := s.SnapshotsFileSet(ctx, id, "local")
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(snaps))
	for _, snap := range snaps {
		ids = append(ids, snap.ID)
	}
	if len(ids) > 0 {
		if err := s.engine.Forget(ctx, repo, ids, false, mode); err != nil {
			return fmt.Errorf("forget snapshots: %w", err)
		}
		s.pruneAfterDelete("files", repo, mode)
	}

	// Drop the set row + its run history so the set disappears from the list
	// once its backups are gone.
	if err := s.store.DeleteFileSet(id); err != nil {
		return fmt.Errorf("delete file set: %w", err)
	}
	return nil
}

// DiscoverFileSets rebuilds the file-set list from backup storage — the files
// counterpart of Discover/DiscoverVMs, used after a fresh install / database
// loss. Unlike containers/VMs the files domain mirrors NO definitions to the
// repo (there is nothing to recreate beyond the folder's content), so
// discovery works from the fileset:<Name> snapshot tags alone: every unknown
// name is stored as a DISABLED, PATH-LESS set — the original source path is
// unknowable from tags, so the UI flags "set path before backup" while
// restore-to-folder already works.
//
// An existing set keeps its path, excludes and enabled state: those are the
// operator's own configuration. Its repository is the one exception, and only
// while it is still open or left unread by an earlier pass. Such a set with
// no backups where it is pointed now is put back on the repository its
// snapshots were actually found in, the same repair Discover and
// DiscoverVMs make and the file sets went without. The result counts the
// file sets found. dryRun makes it read-only: it lists and counts but writes
// nothing. The Recovery readability probe uses this so it never resurrects
// orphan entries (#44).
func (s *Service) DiscoverFileSets(ctx context.Context, dryRun bool) (DiscoverResult, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return DiscoverResult{}, fmt.Errorf("read settings: %w", err)
	}
	// Every repository this domain writes to (#204), with the one each name was
	// found in; a not-yet-created repo yields nothing. A read failure comes back
	// as readErr together with whatever the named repositories yielded, so an
	// install whose domain repository is unreadable is still rebuilt as far as
	// it can be; the Recovery wizard classifies on that error.
	names, _, skipped, directRows, readErr := s.discoverNamesAcrossRepos(ctx, settings, "files", "fileset:")
	findings, fErr := s.directFindings("files", directRows)
	if fErr != nil {
		log.Printf("api: discover files: could not match direct repositories to targets: %v", fErr)
	}

	res := DiscoverResult{Skipped: skipped, LeftOpen: []string{}, Direct: findings}
	unlock, locked := s.discoverLock("files", dryRun)
	defer unlock()
	for name, repoID := range names {
		// Defense-in-depth: only our own backups write fileset: tags, but a name
		// that fails the boundary charset (it feeds tags + progress keys) is
		// skipped rather than stored.
		if !validResourceName(name) {
			log.Printf("api: discover files: skipping unsafe file set name %q", name) //nolint:gosec // G706: %q-quoted
			continue
		}
		if dryRun {
			res.Found++ // probe: count what a real discover would surface, write nothing
			continue
		}
		// A set this pass is about to create starts open unless the domain lock
		// was taken, the same rule the existing-row branch below gets from
		// discoverHome, so a create under a running backup is reported in
		// LeftOpen instead of getting its home straight through the insert.
		write := store.HomeWrite{Choice: store.RepoOpen}
		if locked {
			write = s.discoverWrite("files", name, repoID, readErr)
		}
		existing, gErr := s.store.GetFileSetByName(name)
		switch {
		case errors.Is(gErr, sql.ErrNoRows):
			if _, cErr := s.store.CreateFileSet(store.FileSet{Name: name, Enabled: false, Repo: write.Repo, RepoChosen: write.Choice}); cErr != nil {
				log.Printf("api: discover files: could not create set %q: %v", name, cErr) //nolint:gosec // G706: %q-quoted
				continue
			}
			if !locked {
				res.LeftOpen = append(res.LeftOpen, name)
			}
		case gErr != nil:
			log.Printf("api: discover files: could not read set %q: %v", name, gErr) //nolint:gosec // G706: %q-quoted
			continue
		default:
			left, hErr := s.discoverHome(ctx, store.ItemRef{Domain: "files", Key: existing.ID}, repoID, readErr, locked)
			if hErr != nil {
				log.Printf("api: discover files: could not restore the repository of %q: %v", name, hErr) //nolint:gosec // G706: %q-quoted
			}
			if left {
				res.LeftOpen = append(res.LeftOpen, name)
			}
		}
		res.Found++
	}
	if !dryRun && res.Found > 0 {
		if err := s.pauseAfterDiscover(ctx, "files", &res); err != nil {
			readErr = errors.Join(readErr, err)
		}
	}
	return res, readErr
}

// resticAdapter also satisfies the config domain's backup surface.
var _ backup.ConfigRestic = (*resticAdapter)(nil)

// BackupConfig backs up BombVault's own /config folder (the settings DB +
// rclone.conf + ssh/ keypair) to the config repo via restic. Unlike flash it
// never hands restic the live folder: it first stages a consistent, restic-ready
// snapshot (VACUUM-INTO of the WAL-mode DB + verbatim static files) and always
// removes that snapshot afterwards, so a rebuilt Unraid box can recover BombVault
// itself with no container stop.
func (s *Service) BackupConfig(ctx context.Context) (_ backup.Summary, retErr error) {
	// Survive the client that triggered it disconnecting (see Backup): detach from
	// the request's cancellation with a generous hard cap.
	ctx, cancel := backupHoldCtx(ctx)
	defer cancel()
	s.registerBackupCancel(ctx, "config", cancel) // reachable by shutdown ([375])
	defer s.endBackupCancel("config", &retErr)
	defer s.lockDomain("config")() // serialise per repo; blocks maintenance ops meanwhile
	// Whether this attempt succeeds or not: a backup that failed on a full disk
	// is the reading the capacity rule most needs.
	defer s.sampleVolumesFor(ctx, "config")
	orchestrated := false
	defer func() {
		if retErr != nil && !orchestrated && !errors.Is(retErr, ErrNoPlace) {
			s.failSingletonPreflight(ctx, "config", store.ConfigTargetID, retErr)
		}
	}()
	settings, err := s.store.GetSettings()
	if err != nil {
		return backup.Summary{}, fmt.Errorf("read settings: %w", err)
	}
	// Build the consistent staging snapshot of /config; restic backs THIS up, never
	// the live WAL-mode DB. Always removed afterwards so the snapshot never lingers.
	stagingDir, err := s.stageConfigSnapshot()
	if err != nil {
		return backup.Summary{}, err
	}
	defer func() { _ = os.RemoveAll(stagingDir) }()
	repo, err := s.configRepoPath(settings)
	if err != nil {
		return backup.Summary{}, err
	}
	// issue #152 (bandwidth caps) and #182 (this domain's own credential set)
	places, err := s.sectionPlaces(settings, "config", repo)
	if err != nil {
		return backup.Summary{}, err
	}
	// Clears any stale lock an interrupted run left in the own folder, so it
	// can't block this backup (BombVault is the sole writer there).
	if err := s.readyPlaces(ctx, places); err != nil {
		return backup.Summary{}, err
	}
	repo = places[0].repo
	// Healthchecks /start ping: deferred to here, past staging + EnsureRepo guards,
	// so the paired done/fail notifyBackup below always follows (no dangling /start).
	s.notifyBackupStart(ctx, "config")
	orchestrated = true
	fctx, startedAt := s.progBegin(ctx, "config", "backup")
	sum, err := backup.BackupConfig(fctx, backup.ConfigBackupDeps{
		SourceDir: stagingDir,
		Repo:      repo,
		TargetID:  store.ConfigTargetID,
		Restic:    s.placesAdapter(settings, "config", places, selectionFingerprint(itemSelection{Kind: "config"})),
		Runs:      runsAdapter{st: s.store, ctx: ctx, svc: s, cancelKey: "config"},
	})
	s.progEnd("config", "backup", err == nil, startedAt)
	s.notifyBackup(ctx, "config", "", "config", err == nil, sum, err)
	if err != nil {
		return backup.Summary{}, err
	}
	s.queueFirstProbe(store.ConfigTargetID)
	for _, pl := range places {
		s.agePlace(ctx, settings, "config", pl, tagIdentity("config"), anomalyScope{Kind: anomalyScopeItem, ID: store.ConfigTargetID})
	}
	if places[0].own() {
		s.replicateOffsite(ctx, "config", settings, repo, "")
		s.checkPrimaryRemoteBudget(ctx, "config", repo, settings)
	}
	s.collectStatsAfterItem(ctx, "config")
	return sum, nil
}

// FlashDownloadName is the suggested filename for a flash zip download.
func FlashDownloadName(id string) string { return "flash-" + id + ".zip" }

// resolveFlashSnapshot maps a user-supplied selector ("" / "latest", a full id,
// or a short prefix) to the single matching full snapshot id. It errors when the
// selector matches none OR is an ambiguous prefix of more than one — so the
// caller rejects it BEFORE any download bytes/headers are committed, and restic
// always receives an unambiguous full id.
func resolveFlashSnapshot(snaps []restic.Snapshot, selector string) (string, error) {
	if len(snaps) == 0 {
		return "", errors.New("flash has not been backed up yet")
	}
	if selector == "" || selector == "latest" {
		return snaps[len(snaps)-1].ID, nil
	}
	var match string
	for _, s := range snaps {
		if s.ID == selector {
			return s.ID, nil // exact id wins outright
		}
		if strings.HasPrefix(s.ID, selector) {
			if match != "" {
				return "", errors.New("ambiguous snapshot id")
			}
			match = s.ID
		}
	}
	if match == "" {
		return "", notInListing{id: selector}
	}
	return match, nil
}

// DownloadFlashZip streams a flash snapshot to w as a zip (restic dump), the
// non-destructive replacement for the old extract-to-folder restore: the live
// /boot is never touched, no filesystem metadata is restored (so it can't hit
// the per-file permission errors a to-disk restore caused on /mnt/user), and —
// via dumpFlashZipCompat — the file drops straight into the Unraid USB creator
// (restic's own zip dump does not: bombvault#136).
//
// "latest"/"" resolves to the newest snapshot; an explicit id is validated
// against the repo. onResolved (optional) is called with the concrete id once it
// is known-good and BEFORE streaming begins, so the HTTP handler can set the
// download headers only on the happy path. A restore run is recorded for history.
func (s *Service) DownloadFlashZip(ctx context.Context, snapshotID, source string, onResolved func(id string), w io.Writer) error {
	settings, err := s.store.GetSettings()
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}
	// Resolve age recipients up front: with export encryption on but no valid
	// recipient the download fails BEFORE onResolved fires (no headers) and before
	// any bytes are streamed, so a plaintext zip is never sent.
	recipients, encOn, err := s.exportRecipients(settings)
	if err != nil {
		return err
	}
	repo, err := s.repoFor(settings, "flash", source)
	if err != nil {
		return err
	}
	mode := s.repoModeFor(settings, "flash", source, repo)
	snaps, err := s.engine.Snapshots(ctx, repo, mode)
	if err != nil {
		return err
	}
	id, err := resolveFlashSnapshot(snaps, snapshotID)
	if err != nil {
		return err
	}
	if onResolved != nil {
		onResolved(id)
	}
	runID, err := s.startRun(ctx, store.FlashTargetID, "restore")
	if err != nil {
		return fmt.Errorf("flash download: start run: %w", err)
	}
	// When encryption is on, wrap the response writer so the streamed zip is
	// age-sealed on the fly. The age writer MUST be closed to finalize the stream.
	dst := w
	var ageW io.WriteCloser
	if encOn {
		ageW, err = ageseal.WrapWriter(w, recipients)
		if err != nil {
			_ = s.store.FinishRun(runID, "failed", "", 0, err.Error())
			return err
		}
		dst = ageW
	}
	if derr := s.dumpFlashZipCompat(ctx, repo, id, s.cfg.FlashDir, dst, mode); derr != nil {
		// A client disconnect / user cancel of the download is context.Canceled —
		// record it as "cancelled", not a failure.
		status, msg := "failed", derr.Error()
		if errors.Is(derr, context.Canceled) {
			status, msg = "cancelled", "cancelled by user"
		}
		_ = s.store.FinishRun(runID, status, "", 0, msg)
		return derr
	}
	if ageW != nil {
		if cerr := ageW.Close(); cerr != nil { // flush + finalize the age stream
			_ = s.store.FinishRun(runID, "failed", "", 0, cerr.Error())
			return cerr
		}
	}
	_ = s.store.FinishRun(runID, "success", id, 0, "")
	return nil
}

// ExportEncryptionOn reports whether the plain-export age encryption is enabled
// (best-effort; a settings read error reports false). The flash-download handler
// uses it to append the ".age" suffix to the Content-Disposition filename before
// streaming begins.
func (s *Service) ExportEncryptionOn() bool {
	settings, err := s.store.GetSettings()
	if err != nil {
		return false
	}
	return settings.ExportEncryptEnabled
}

// SnapshotsFlash lists restic snapshots in the flash repo (the repo is dedicated
// to flash, so all of its snapshots are flash backups).
func (s *Service) SnapshotsFlash(ctx context.Context, source string) ([]restic.Snapshot, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, fmt.Errorf("read settings: %w", err)
	}
	repo, err := s.repoFor(settings, "flash", source)
	if err != nil {
		return nil, err
	}
	mode := s.repoModeFor(settings, "flash", source, repo)
	if localRepoMissing(repo) {
		// #55 vs #120: only surface "not mounted" when the backing store is truly
		// absent. If the destination IS mounted, this is a fresh/phantom repo on a
		// healthy disk, so report an empty list (EnsureRepo re-establishes on write).
		if s.repoEstablished(repo) && !s.destinationMounted(repo) {
			return nil, ErrBackupPathNotMounted // #55: backing store not mounted
		}
		return nil, nil // no backups yet
	}
	return s.listSnapshots(ctx, repo, mode)
}

// resolveConfigSnapshot maps a user-supplied selector ("" / "latest", a full id,
// or a short prefix) to the single matching full snapshot id in the config repo.
// It is resolveFlashSnapshot with a config-worded empty message: the config repo
// is dedicated to BombVault's own /config snapshots, so an empty repo means the
// app has never backed itself up yet.
func resolveConfigSnapshot(snaps []restic.Snapshot, selector string) (string, error) {
	if len(snaps) == 0 {
		return "", errors.New("BombVault's configuration has not been backed up yet")
	}
	if selector == "" || selector == "latest" {
		return snaps[len(snaps)-1].ID, nil
	}
	var match string
	for _, s := range snaps {
		if s.ID == selector {
			return s.ID, nil // exact id wins outright
		}
		if strings.HasPrefix(s.ID, selector) {
			if match != "" {
				return "", errors.New("ambiguous snapshot id")
			}
			match = s.ID
		}
	}
	if match == "" {
		return "", notInListing{id: selector}
	}
	return match, nil
}

// SnapshotsConfig lists restic snapshots in the config repo (the repo is
// dedicated to the config self-backup, so all of its snapshots are config
// backups). Mirrors SnapshotsFlash.
func (s *Service) SnapshotsConfig(ctx context.Context, source string) ([]restic.Snapshot, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, fmt.Errorf("read settings: %w", err)
	}
	repo, err := s.repoFor(settings, "config", source)
	if err != nil {
		return nil, err
	}
	mode := s.repoModeFor(settings, "config", source, repo)
	if localRepoMissing(repo) {
		// #55 vs #120: only surface "not mounted" when the backing store is truly
		// absent. If the destination IS mounted, this is a fresh/phantom repo on a
		// healthy disk, so report an empty list (EnsureRepo re-establishes on write).
		if s.repoEstablished(repo) && !s.destinationMounted(repo) {
			return nil, ErrBackupPathNotMounted // #55: backing store not mounted
		}
		return nil, nil // no backups yet
	}
	return s.listSnapshots(ctx, repo, mode)
}

// RestoreConfig STAGES a restore of BombVault's own /config: it cannot overwrite
// the live SQLite settings DB in place while this process holds it open (WAL), so
// it restic-restores the chosen snapshot into a staging root and writes a marker.
// The boot-time selfrestore.ApplyPending (called from main BEFORE store.Open on
// the next restart) performs the file-level staging→live swap. The restart is
// triggered separately (docker self-restart / manual), so this call only stages.
func (s *Service) RestoreConfig(ctx context.Context, snapshotID, source string) error {
	settings, err := s.store.GetSettings()
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}
	repo, err := s.repoFor(settings, "config", source)
	if err != nil {
		return err
	}
	mode := s.repoModeFor(settings, "config", source, repo)
	snaps, err := s.engine.Snapshots(ctx, repo, mode)
	if err != nil {
		return err
	}
	id, err := resolveConfigSnapshot(snaps, snapshotID)
	if err != nil {
		return err
	}
	root := selfrestore.StagingRoot(s.cfg.DataDir)
	if err := os.RemoveAll(root); err != nil {
		return fmt.Errorf("config restore: clear staging: %w", err)
	}
	// Also clear any stale <root>.bad left by a failed restore on a prior boot: it
	// contains a plaintext rclone.conf + ssh private key, so a fresh attempt should
	// not let it linger. Best-effort — a leftover .bad must never block a restore.
	_ = os.RemoveAll(root + ".bad")
	runID, err := s.startRun(ctx, store.ConfigTargetID, "restore")
	if err != nil {
		return fmt.Errorf("config restore: start run: %w", err)
	}
	// Only the config snapshot's subtree goes into the staging root, where restic
	// recreates its absolute path beneath --target. A self-backup holds the folder
	// it was read from, which is another one when it was made under another data
	// folder, so the tree moves to selfrestore.RestoredSnapshotDir(DataDir), the
	// path the boot swap reads. The swap applies it on the next restart.
	if rerr := s.stageConfigRestore(ctx, repo, id, snaps, root, mode); rerr != nil {
		_ = s.store.FinishRun(runID, "failed", "", 0, rerr.Error())
		return rerr
	}
	if terr := s.takeOverStagedSettings(ctx); terr != nil {
		_ = os.RemoveAll(root)
		_ = s.store.FinishRun(runID, "failed", "", 0, terr.Error())
		return terr
	}
	if merr := selfrestore.WriteMarker(s.cfg.DataDir); merr != nil {
		_ = s.store.FinishRun(runID, "failed", "", 0, merr.Error())
		return merr
	}
	_ = s.store.FinishRun(runID, "success", id, 0, "")
	return nil
}

// stageConfigRestore writes a self-backup's tree to where the boot swap reads it.
func (s *Service) stageConfigRestore(ctx context.Context, repo, id string, snaps []restic.Snapshot, root string, mode restic.Mode) error {
	from := s.configSnapshotDir()
	if held := snapshotRestoreRoot(snaps, id); held != "" {
		from = held
	}
	if err := s.engine.RestoreInclude(ctx, repo, id, from, root, mode); err != nil {
		return err
	}
	if from == s.configSnapshotDir() {
		return nil
	}
	to := selfrestore.RestoredSnapshotDir(s.cfg.DataDir)
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return fmt.Errorf("config restore: prepare staging: %w", err)
	}
	if err := os.Rename(filepath.Join(root, from), to); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("config restore: move the snapshot into place: %w", err)
	}
	return nil
}

// StartRestoreConfig stages a restore of BombVault's own /config and, on success,
// triggers the self-restart that applies it on the next boot. It takes the shared
// single-flight guard (batchActive) so it can never overlap another backup/restore
// — a config self-restart would otherwise kill the container mid-write of an
// in-flight data restore. Returns (started, autoRestart, err): started=false with a
// nil err means another operation is already running; autoRestart=false means the
// caller must ask the user to restart the container manually. When an auto-restart
// IS scheduled the guard is held until the container goes down (so nothing new can
// start in the restart window); if the restart later fails, ScheduleSelfRestart
// releases the guard so operations can resume.
//
// Unlike the other Start* restores in this file, this one does NOT hand the actual
// restore off to a detached background goroutine and return immediately: the
// caller (Recovery.tsx's restore-own-config step) needs the real staged/autoRestart
// outcome synchronously to decide whether to poll for the self-restart or show the
// manual-restart instructions, and a fire-and-forget response here would make the
// SPA wait on a restart that may never come if the (now invisible) background
// restore fails. Instead it borrows RunRestoreDrill's approach: RestoreConfig still
// runs on THIS goroutine, but against a context detached from ctx
// (context.WithoutCancel) and capped by restoreTimeout — so a browser tab close or
// reverse-proxy idle timeout on the HTTP request can no longer reach into restic
// and kill a still-in-flight restore mid-write. This does NOT mean a truncated
// restore corrupts the live config on the next boot's swap: selfrestore.ApplyPending
// is marker-gated and runs validSQLite (PRAGMA quick_check) on the staged DB BEFORE
// touching the live one, moving a bad/truncated staged DB to <root>.bad and leaving
// the live DB untouched — the swap was never blind. The real, narrower residual risk
// (pre-existing, not introduced by this fix) is that RestoreConfig clears the
// staging dir on entry but never clears a stale marker: a successful restore #1
// (autoRestart=false, so the marker sits pending until a manual restart) followed
// by a FAILED restore #2 can leave that old marker pointing at restore #2's partial
// staging. validSQLite still catches a truncated bombvault.sqlite, but not a
// complete DB sitting beside a truncated rclone.conf or a partial ssh/ directory —
// ApplyPending only checks fileExists/dirExists for those, not their content, so
// that combination would still get swapped in. This fix reduces how often that
// window is hit (fewer restores now get killed mid-write) but doesn't close it;
// closing it fully is out of scope here. Separately: on a client disconnect during
// a config restore, the restore now runs to completion and self-restarts
// server-side, but the SPA's fetch rejects into its error branch and reports a
// failure to the user anyway — a real but minor reporting gap (not a correctness
// bug), also out of scope: closing it would mean moving outcome reporting off the
// synchronous HTTP response (e.g. polling or SSE), a bigger refactor than detaching
// the context. A panic anywhere in this call graph is now recovered like every
// other manual op on this branch: since RestoreConfig's own run-record id is local
// to it (never returned here), the fallback is FailRunningRun keyed by
// store.ConfigTargetID — the same fallback StartBackupConfig's sibling goroutine
// already uses for this domain.
func (s *Service) StartRestoreConfig(ctx context.Context, snapshotID, source string) (started bool, autoRestart bool, err error) {
	if !s.batchActive.CompareAndSwap(false, true) {
		return false, false, nil
	}
	if op, busy := s.busyForUser("config"); busy {
		s.batchActive.Store(false)
		return false, false, domainBusyError{op: op, domain: "config"}
	}
	// On a recovered panic the guard must ALSO be released here: unlike the
	// success path below, nothing else is left running that would release it, and
	// every future backup/restore would otherwise refuse forever with "already
	// running".
	defer s.recoverOperation("restore config: "+store.ConfigTargetID, &err, func(msg string) {
		s.batchActive.Store(false)
		s.failStuckRun(store.ConfigTargetID, msg)
	})
	bctx := context.WithoutCancel(ctx)
	rctx, cancel := context.WithTimeout(bctx, restoreTimeout)
	defer cancel()
	if rerr := s.RestoreConfig(rctx, snapshotID, source); rerr != nil {
		s.batchActive.Store(false)
		return false, false, rerr
	}
	autoRestart = s.ScheduleSelfRestart()
	if !autoRestart {
		// No auto-restart scheduled (Docker self unreachable): let normal operations
		// resume. The staged restore applies on the next manual boot and does not
		// affect anything running now.
		s.batchActive.Store(false)
	}
	// autoRestart: keep the guard held; ScheduleSelfRestart's goroutine releases it
	// if the restart call fails.
	return true, autoRestart, nil
}

// SetVMMethod updates the backup method for a VM, creating the target if absent.
func (s *Service) SetVMMethod(_ context.Context, name, method string) error {
	if _, err := s.store.GetVMTargetByName(name); err != nil {
		if _, uErr := s.store.UpsertVMTarget(store.VMTarget{Name: name, Method: method}); uErr != nil {
			return fmt.Errorf("ensure vm target: %w", uErr)
		}
		return nil
	}
	return s.store.SetVMMethod(name, method)
}

// SetVMInclude updates the include_in_schedule flag for a VM, creating the
// target if absent.
func (s *Service) SetVMInclude(ctx context.Context, name string, include bool) error {
	if _, err := s.store.GetVMTargetByName(name); err != nil {
		if _, uErr := s.store.UpsertVMTarget(store.VMTarget{Name: name, Method: "graceful"}); uErr != nil {
			return fmt.Errorf("ensure vm target: %w", uErr)
		}
	}
	if err := s.store.SetVMInclude(name, include); err != nil {
		return err
	}
	// A VM taken out of the backups keeps no checkpoints of BombVault's.
	if !include {
		s.dropBlockCheckpointsIfOn(ctx, name)
	}
	return nil
}

// SetVMScheduleCadence sets a VM's per-item schedule override (#121), creating the
// target if absent. The cadence is validated with the domain-schedule grammar; an
// empty string clears the override. everyN is rejected (no per-item last-run gate),
// exactly like SetScheduleCadence.
// SetFileSetScheduleCadence writes a folder set's per-item schedule override
// (#199), validating it the same way the container and VM setters do.
//
// "everyN" is refused for the same reason it is refused there: classifyItemOverride
// maps an interval cadence back to the domain default rather than giving the item
// its own entry, so accepting one here would store a value that silently does
// nothing. Better to say so at the point of entry than to have somebody discover
// it from a backup that never ran.
func (s *Service) SetFileSetScheduleCadence(_ context.Context, id, cadence string) error {
	cadence = strings.TrimSpace(cadence)
	if cadence != "" {
		cad, err := schedule.ParseCadence(cadence)
		if err != nil {
			return fmt.Errorf("invalid schedule: %w", err)
		}
		if cad.IntervalDays > 0 {
			return fmt.Errorf("per-item schedules do not support 'everyN': use 'off', 'daily HH:MM', 'weekly DOW HH:MM', or a cron expression")
		}
	}
	return s.store.SetFileSetScheduleCadence(id, cadence)
}

func (s *Service) SetVMScheduleCadence(_ context.Context, name, cadence string) error {
	cadence = strings.TrimSpace(cadence)
	if cadence != "" {
		cad, err := schedule.ParseCadence(cadence)
		if err != nil {
			return fmt.Errorf("invalid schedule: %w", err)
		}
		if cad.IntervalDays > 0 {
			return fmt.Errorf("per-item schedules do not support 'everyN': use 'off', 'daily HH:MM', 'weekly DOW HH:MM', or a cron expression")
		}
	}
	if _, err := s.store.GetVMTargetByName(name); err != nil {
		if _, uErr := s.store.UpsertVMTarget(store.VMTarget{Name: name, Method: "graceful"}); uErr != nil {
			return fmt.Errorf("ensure vm target: %w", uErr)
		}
	}
	return s.store.SetVMScheduleCadence(name, cadence)
}

// SetVMIncludeAll sets the include_in_schedule flag for every VM on the host in
// one call — the VM counterpart to SetIncludeAll. It iterates the live VMs reported
// by virsh and ensures a target row exists for each (find-or-create, exactly as
// SetVMInclude does). Excluding then applies to every already-known VM target
// too, so an orphan VM that still has backups comes off the schedule.
// De-duplicated so a VM that is both live and a known target is only set once.
//
// Including stops at the live VMs (#232). It used to reach the orphans as well,
// so "Include all" put every deleted VM back on the schedule, where each run
// tries it again and logs a skip. Same rule as SetIncludeAll on containers.
func (s *Service) SetVMIncludeAll(ctx context.Context, include bool) error {
	infos, err := s.virsh.List(ctx)
	if err != nil {
		return fmt.Errorf("list vms: %w", err)
	}
	live := make(map[string]bool, len(infos))
	for _, vm := range infos {
		live[vm.Name] = true
		if err := s.SetVMInclude(ctx, vm.Name, include); err != nil {
			return err
		}
	}
	if include {
		return nil
	}
	// Known targets whose VM is no longer defined on the host (orphans with
	// backups) — the find-or-create in SetVMInclude already handles existing
	// rows, so a plain store update is enough here.
	targets, err := s.store.ListVMTargets()
	if err != nil {
		return fmt.Errorf("list vm targets: %w", err)
	}
	for _, t := range targets {
		if live[t.Name] || !t.IncludeInSchedule {
			continue
		}
		if err := s.store.SetVMInclude(t.Name, false); err != nil {
			return err
		}
	}
	return nil
}

// SetContainerHooks stores the pre/post-backup hook commands for a container.
func (s *Service) SetContainerHooks(_ context.Context, name, preHook, postHook string) error {
	return s.store.SetHooks(name, preHook, postHook)
}

// SetUpdateAfterBackup gives a container its own choice about the post-backup
// image update (#52).
func (s *Service) SetUpdateAfterBackup(_ context.Context, name string, updateAfterBackup bool) error {
	return s.store.SetUpdateAfterBackup(name, updateAfterBackup)
}

// SetStopContainers stores the other container names to stop during this
// container's backup. Names are trimmed + de-duplicated; blanks are dropped, and
// BombVault's own container is refused.
func (s *Service) SetStopContainers(ctx context.Context, name string, stop []string) error {
	var clean []string
	seen := map[string]bool{}
	self := s.selfContainerName(ctx)
	for _, c := range stop {
		c = strings.TrimSpace(c)
		if c == "" || c == name || seen[c] {
			continue // skip blanks, the target itself, and duplicates
		}
		if c == self {
			return fmt.Errorf("%q is BombVault's own container, which a backup never stops", c)
		}
		seen[c] = true
		clean = append(clean, c)
	}
	return s.store.SetStopContainers(name, clean)
}

// BackupOrders returns the current explicit manual backup ordering (#119): the
// containers with a positive order, sorted by order ascending.
func (s *Service) BackupOrders(_ context.Context) ([]store.ContainerOrder, error) {
	return s.store.BackupOrders()
}

// SetBackupOrders authoritatively replaces the manual backup ordering (#119) from
// an ordered list of container names: the first name gets order 1, the next 2, and
// so on, and every container not in the list is returned to unordered. Blanks and
// duplicates (first occurrence wins) are dropped so the positions stay dense.
func (s *Service) SetBackupOrders(_ context.Context, names []string) error {
	orders := make([]store.ContainerOrder, 0, len(names))
	seen := map[string]bool{}
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" || seen[n] {
			continue // skip blanks and duplicates
		}
		seen[n] = true
		orders = append(orders, store.ContainerOrder{Container: n, Order: len(orders) + 1})
	}
	return s.store.SetBackupOrders(orders)
}

// VMBackupOrders returns the current explicit VM backup ordering (#119, VMs): the
// VMs with a positive order, sorted by order ascending.
func (s *Service) VMBackupOrders(_ context.Context) ([]store.VMOrder, error) {
	return s.store.VMBackupOrders()
}

// SetVMBackupOrders authoritatively replaces the VM backup ordering (#119, VMs)
// from an ordered list of VM names: the first name gets order 1, the next 2, and so
// on, and every VM not in the list is returned to unordered. Blanks and duplicates
// (first occurrence wins) are dropped so the positions stay dense.
func (s *Service) SetVMBackupOrders(_ context.Context, names []string) error {
	orders := make([]store.VMOrder, 0, len(names))
	seen := map[string]bool{}
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" || seen[n] {
			continue // skip blanks and duplicates
		}
		seen[n] = true
		orders = append(orders, store.VMOrder{VM: n, Order: len(orders) + 1})
	}
	return s.store.SetVMBackupOrders(orders)
}

// SetExcludes stores the restic --exclude patterns for a container's backup.
// Lines are trimmed; blanks and exact duplicates are dropped (order preserved).
func (s *Service) SetExcludes(_ context.Context, name string, excludes []string) error {
	var clean []string
	seen := map[string]bool{}
	for _, e := range excludes {
		e = strings.TrimSpace(e)
		if e == "" || seen[e] {
			continue // skip blanks and duplicates
		}
		seen[e] = true
		clean = append(clean, e)
	}
	return s.store.SetExcludes(name, clean)
}

// maxExcludeCachesEntries caps the per-root CACHEDIR.TAG toggle map (RESTIC-01)
// as defense-in-depth on top of decodeBody's 1 MiB cap and the map[string]bool
// decode (which already fails non-boolean values): a mount list is bounded by
// the container's real bind mounts, so anything near this size is abuse, not
// intent (threat T-03-02).
const maxExcludeCachesEntries = 64

// SetExcludeCaches stores the per-root CACHEDIR.TAG toggles (RESTIC-01, D-07)
// for a container's backup. The map is a whole-map replace keyed by HOST path
// (what the UI shows); every key must translate under the host mount exactly
// like a SetBackupPaths entry, otherwise the WHOLE save is rejected BEFORE any
// store write (atomic — a bad key can never leave a partially-written map).
// An empty (or nil) map clears every toggle. The keys are validated UI state
// only: nothing but the boolean union of the values ever reaches restic.
func (s *Service) SetExcludeCaches(_ context.Context, name string, m map[string]bool) error {
	if len(m) > maxExcludeCachesEntries {
		return fmt.Errorf("too many exclude-caches entries (%d, max %d)", len(m), maxExcludeCachesEntries)
	}
	for hp := range m {
		// toContainerPath path.Cleans the key first (resolving any "..") and
		// then requires the host-source-root prefix, so its ok result is
		// guaranteed containment — the same discipline SetBackupPaths applies
		// to every user path (threat T-03-01).
		if _, ok := s.toContainerPath(hp); !ok {
			return fmt.Errorf("path %q is not under the host mount and can't be backed up", hp)
		}
	}
	return s.store.SetExcludeCaches(name, m)
}

// anyRootExcludeCaches reports whether any per-root CACHEDIR.TAG toggle is on:
// the item-level union restic's positional-source-wide --exclude-caches flag
// expresses (RESTIC-01, D-06). Deliberately independent of selection inclusion
// (A1 in the Phase 3 research): the stored map is the user's remembered intent
// per root, and restic cannot scope the flag per positional anyway.
func anyRootExcludeCaches(m map[string]bool) bool {
	for _, on := range m {
		if on {
			return true
		}
	}
	return false
}

// PreviewExcludes resolves candidate exclude lines against the container's live
// mounts and returns, per line, the resolved --exclude pattern and whether it
// would exclude anything in this container's backup, so the UI can warn on a
// line that matches nothing. Stateless: nothing is persisted.
func (s *Service) PreviewExcludes(ctx context.Context, name string, candidate []string) ([]ExcludePreview, error) {
	in, err := s.docker.Inspect(ctx, name)
	if err != nil {
		return nil, fmt.Errorf("inspect container: %w", err)
	}
	effective := s.effectiveBackupPaths(name, in)
	return s.previewExcludes(ctx, candidate, in, effective), nil
}

// CheckDomain verifies the integrity of a domain's restic repo (restic check).
// domain is "containers" | "vms" | "flash" | "files" | "zfs". Returns a friendly error
// when the repo has not been created yet. Bounded by a timeout so a huge repo
// can't hang the request forever.
func (s *Service) CheckDomain(ctx context.Context, domain, source string) (err error) {
	// EVERY repository this domain's items write to (#204), not just its own.
	// Verifying the domain repository while an item's data sits in a named one
	// produces the worst possible answer: a green tick about a repository the
	// data is not in.
	settings, repos, skipped, err := s.domainReposForOp(domain, source)
	if err != nil {
		return err
	}
	repos, missing, err := s.reposThatExist(ctx, settings, domain, source, repos, "no backups to verify yet")
	if err != nil {
		return err
	}
	skipped = append(skipped, missing...)
	// Hold the in-process domain lock for the whole verify so no other op of this
	// domain runs against the repo while it is checked, and report "busy" when one
	// already holds it. A named repository can also serve another domain, whose
	// ops this lock does not stop; their locks are waited out by --retry-lock, as
	// is a restic started by hand.
	unlock, ok := s.tryLockDomainFor(domain, "verify")
	if !ok {
		return s.busyErr(domain, errDomainBusy)
	}
	defer unlock()
	// Publish "maintenance" progress, with restic's pack counts while it reads,
	// and record a "verify" run, so a manual or scheduled verify shows up on the
	// dashboard activity log and run history instead of running invisibly.
	vkey := "verify:" + domain
	_, startedAt := s.progBegin(ctx, vkey, "maintenance")
	defer func() { s.progEnd(vkey, "maintenance", err == nil, startedAt) }()
	ctx, stopCounting := s.progCounted(ctx, vkey, startedAt)
	defer stopCounting()
	// A large remote repository takes as long as it takes; only a check that
	// goes silent is cut off.
	ctx, cancel := stallDeadline(ctx, maintenanceStall)
	defer cancel()
	runID, rErr := s.startRun(ctx, domainRunTargetID(domain), "verify")
	if rErr != nil {
		log.Printf("api: verify %s: could not start run record (continuing): %v", domain, rErr) //nolint:gosec // G706: domain is a fixed literal
		runID = ""
	}
	defer func() {
		if runID == "" {
			return
		}
		status := "success"
		if err != nil {
			status = "failed"
		}
		if fErr := s.store.FinishRun(runID, status, "", 0, truncateRunErr(err)); fErr != nil {
			log.Printf("api: verify %s: could not finish run record: %v", domain, fErr) //nolint:gosec // G706: domain is a fixed literal
		}
	}()

	// Clear an interrupted run's lock before `restic check` takes its own:
	// unlockStale removes locks restic calls stale and the ones an earlier run of
	// BombVault on this host left behind, on the assumption that BombVault is
	// the only writer of a local repository (see unlockStale). A lock under
	// another hostname waits for restic's 30-minute rule; --retry-lock waits
	// out a short one.
	//
	// Each repository in turn, under the one domain lock. The first failure is
	// the answer: a domain whose data is spread over a domain repository and one
	// or more named ones is only verified when every one of them is. The mode is
	// built PER REPOSITORY, because a named repository carries its own
	// credentials, storage class and bandwidth caps.
	for _, r := range repos {
		rMode := s.repoModeFor(settings, domain, source, r.Loc)
		s.unlockStale(ctx, r.Loc, rMode)
		if err = s.engine.Check(ctx, r.Loc, rMode); err != nil {
			err = fmt.Errorf("verifying %s: %w", s.refName(r), err)
			return err
		}
	}
	// Everything that WAS reachable verified clean. That is not a success while
	// part of the domain was never opened, so the run records what was missed
	// instead of a green tick over the remainder.
	err = skippedError("this verify", skipped)
	return err
}

// drillSubsetPct clamps the configured drill subset percentage into restic's
// valid 1..100 range, defaulting an unset/zero value to 5.
func drillSubsetPct(pct int) int {
	if pct <= 0 {
		return 5
	}
	if pct > 100 {
		return 100
	}
	return pct
}

// RunRestoreDrill runs a restore-verification drill of the requested kind and
// records the result so the UI can show a "last verified restorable" badge.
// kind "subset" (or "") is the classic in-place integrity check; kind "dr" is a
// real off-site sandbox restore (see runDRDrill). domain is
// {containers,vms,flash,config,files}; source is {local,offsite} (ignored for
// kind "dr", which is always off-site).
// wait selects the lock discipline for the underlying drill: a SCHEDULED drill
// passes wait=true so it BLOCKS for the per-domain lock and always records a
// result (a nightly backup/replication co-fire must not make it silently vanish
// → dashboard "never"); a MANUAL drill passes wait=false for immediate
// errDomainBusy feedback, recording nothing (#30).
func (s *Service) RunRestoreDrill(ctx context.Context, domain, source, kind string, wait bool) (store.RestoreDrill, error) {
	switch kind {
	case "", "subset":
		return s.runSubsetDrill(ctx, domain, source, wait)
	case "dr":
		return s.runDRDrill(ctx, domain, source, wait)
	case "start":
		// A start test records its own row, per container rather than per
		// domain, so there is no drill to hand back.
		return store.RestoreDrill{}, s.runScheduledStartTest(ctx)
	default:
		return store.RestoreDrill{}, fmt.Errorf("unknown drill kind %q", kind)
	}
}

// runSubsetDrill proves a domain's backup is actually restorable by running
// `restic check --read-data-subset` (it reads back + re-verifies a random subset
// of the real pack data, not just metadata — no scratch disk needed) and records
// the result. domain is {containers,vms,flash,config,files}; source is
// {local,offsite}.
//
// It takes the per-domain busy-guard like Prune/Unlock: if a backup is running it
// returns errDomainBusy and records nothing.
//
// A repository that was NEVER CREATED returns a clear "no backups to verify"
// error and records nothing: there is nothing to be red about. A repository that
// WAS there and is GONE records a FAILED row, because the alternative is the
// restorability badge keeping the green tick it earned last week over a share
// that stopped mounting.
//
// Both a passing and a failing drill ARE recorded. The NOTIFICATION is confined
// to the scheduled pass (wait), at all four sites: a manual press puts the
// answer on the screen of whoever pressed it, and notifyDrillFailure has no
// throttle, so four presses while somebody diagnoses an unmounted share sent
// four mails at the one moment they were already looking straight at it.
func (s *Service) runSubsetDrill(ctx context.Context, domain, source string, wait bool) (drill store.RestoreDrill, err error) {
	switch domain {
	case "containers", "vms", "flash", "config", "files", zfsDomain:
	default:
		return store.RestoreDrill{}, fmt.Errorf("unknown domain %q", domain)
	}
	switch {
	case source == "local", isOffsiteSource(source):
	default:
		return store.RestoreDrill{}, fmt.Errorf("unknown source %q", source)
	}

	// EVERY repository this domain's items write to (#204). A drill reads REAL
	// pack data back, which is the whole point of it; reading it out of the
	// domain repository while an item's data sits in a named one verifies the
	// wrong bytes and hands back a green badge for it.
	settings, repos, skipped, err := s.domainReposForOp(domain, source)
	if err != nil {
		return store.RestoreDrill{}, err
	}
	repos, missing, err := s.reposThatExist(ctx, settings, domain, source, repos, "no backups to verify yet")
	if err != nil {
		// The all-missing case gets the same treatment as the read-nothing case
		// below, and for the same reason: returning bare records no row, and the
		// restorability badge then keeps the green tick it earned last week while
		// the share it verified stopped mounting. The drilled==0 branch further
		// down was written for exactly this and covered only the half where at
		// least one repository survived the existence filter.
		//
		// "Never created yet" is not that case: reposThatExist reports it with an
		// empty skip list, and a domain that has never been backed up has nothing
		// to be red about.
		if len(missing) > 0 {
			rec := store.RestoreDrill{
				Domain: domain, Source: source, Kind: "subset",
				At: time.Now().Unix(), OK: false, Detail: truncateRunErr(err),
			}
			if aErr := s.store.AddRestoreDrill(rec); aErr != nil {
				log.Printf("api: drill: record unreachable-domain result for %q: %v", domain, aErr) //nolint:gosec // G706: domain is %q-quoted
			}
			s.recordDomainRun(domain, "drill", false, rec.Detail)
			// The NOTIFICATION only on the scheduled pass, like every other one in
			// this function. A manual press already puts the answer on the screen of
			// the person who pressed it, and notifyDrillFailure has no throttle: four
			// presses while somebody diagnoses an unmounted share sent four mails, at
			// the one moment they are already looking straight at the problem.
			if wait {
				s.notifyDrillFailure(ctx, domain, source, rec.Detail)
			}
			return rec, err
		}
		return store.RestoreDrill{}, err
	}
	skipped = append(skipped, missing...)

	// Serialise with backups (and other maintenance) so a drill never reads a repo a
	// backup is actively writing. A SCHEDULED drill (wait) BLOCKS for the domain so it
	// always records a result even when a nightly backup/replication co-fires; a
	// MANUAL drill fails fast with immediate busy feedback WITHOUT recording (#30).
	var unlock func()
	if wait {
		// Bounded wait: poll the lock up to drillLockWait, then LOG + skip (record
		// nothing, like the manual-busy path) so a wedged lock-holder can't block a
		// scheduled drill forever or pile up a goroutine each night.
		u, ok := s.waitLockDomainFor(domain, "verify")
		if !ok {
			log.Printf("api: drill: %q busy longer than %v, skipping this scheduled run", domain, drillLockWait) //nolint:gosec // G706: domain is %q-quoted and validated to a fixed allow-list above
			// Record the skip as a dated failed row (instead of silently returning) so
			// the dashboard shows WHY the check did not run rather than freezing the
			// previous red with no reason (#30).
			skip := store.RestoreDrill{
				Domain: domain,
				Source: source,
				Kind:   "subset",
				At:     time.Now().Unix(),
				OK:     false,
				Detail: "skipped: repository busy longer than " + drillLockWait.String() + " (a backup or off-site copy held it)",
			}
			if aErr := s.store.AddRestoreDrill(skip); aErr != nil {
				log.Printf("api: drill: record busy-skip for %q: %v", domain, aErr) //nolint:gosec // G706: domain is %q-quoted and validated above
			}
			s.recordDomainRun(domain, "drill", false, skip.Detail)
			s.notifyDrillFailure(ctx, domain, source, skip.Detail)
			return skip, errDomainBusy
		}
		unlock = u
	} else {
		u, ok := s.tryLockDomainFor(domain, "verify")
		if !ok {
			return store.RestoreDrill{}, s.busyErr(domain, errDomainBusy)
		}
		unlock = u
	}
	defer unlock()

	// Publish a live "maintenance" progress pair keyed "drill:<domain>" (mirroring
	// prune:/verify:) so a running restore-verification drill shows on the
	// dashboard activity log WHILE it reads back pack data, not only after it
	// finished (#109). The terminal event is deferred so an error/panic can never
	// leave a stuck live line.
	dkey := "drill:" + domain
	_, startedAt := s.progBegin(ctx, dkey, "maintenance")
	defer func() { s.progEnd(dkey, "maintenance", err == nil, startedAt) }()
	ctx, stopCounting := s.progCounted(ctx, dkey, startedAt)
	defer stopCounting()
	runID := s.startDomainRun(domain, "drill", "")

	// Reading back a subset of real pack data can be slow on a large repo; bound
	// the whole pass over the domain's repositories.
	//
	// ctx is REBOUND rather than a second name, the way CheckDomain, UnlockDomain
	// and pruneDomain all do it, so the snapshot listing and the stale-lock clear
	// inside the loop are under the ceiling too. They were not: a scheduled drill
	// enters on context.Background() holding the domain lock, so one unreachable
	// remote repository parked the listing forever and every backup, prune,
	// verify and replication for that domain answered "busy" from then on, with
	// the next night's drill naming a lock-holder nobody could see.
	//
	// outer is kept because the FAILURE NOTIFICATION must not travel on the
	// drill's own deadline. The one failure a drill most needs to announce is the
	// one where it ran out of time, and notifying on the expired context means
	// exactly that alert is the one that never goes out.
	outer := ctx
	ctx, cancel := context.WithTimeout(ctx, time.Duration(len(repos))*2*time.Hour)
	defer cancel()
	pct := drillSubsetPct(settings.DrillsSubsetPct)
	var checkErr error
	drilled := 0
	for _, r := range repos {
		rMode := s.repoModeFor(settings, domain, source, r.Loc)
		// An initialised-but-empty repo (no snapshots) has nothing to verify. Treat
		// it like a missing repo: skipped here, and a clear error below when NONE of
		// them had anything - no misleading failure recorded either way.
		snaps, sErr := s.listSnapshots(ctx, r.Loc, rMode)
		if sErr != nil {
			// One unreadable repository is a SKIP, not the end of the pass. It used
			// to return, which recorded nothing at all and left the badge frozen on
			// its previous verdict - so a repository that had gone away silenced the
			// drill for every other repository of the domain as well. restic's own
			// sentence is carried into the reason: "could not be listed" alone told
			// nobody whether the share was gone or the password wrong.
			skipped = append(skipped, repoSkip{Name: s.refName(r), Reason: scrubError(sErr), Unreachable: true})
			continue
		}
		if len(snaps) == 0 {
			continue
		}
		drilled++
		// Clear any stale lock a previously interrupted off-site op (replication copy /
		// integrity check) left behind before `restic check --read-data-subset` takes its
		// lock, so a drill can't fail "repository is already locked" — BombVault is the
		// sole writer, so an existing lock is always stale (mirrors CheckDomain; #29).
		s.unlockStale(ctx, r.Loc, rMode)
		if checkErr = s.engine.CheckData(ctx, r.Loc, pct, rMode); checkErr != nil {
			checkErr = fmt.Errorf("reading back %s: %w", s.refName(r), checkErr)
			break
		}
	}
	if drilled == 0 {
		// Nothing could be read back. If that is because something was UNREACHABLE
		// rather than empty, it is a failed drill and has to be recorded as one:
		// returning without a row leaves the restorability badge frozen on its
		// previous verdict, so a domain nobody can read any more keeps showing the
		// green tick it earned last week. The busy-skip branch above already
		// records its reason for exactly this purpose.
		if sErr := skippedError("this restorability check", skipped); sErr != nil {
			rec := store.RestoreDrill{
				Domain: domain, Source: source, Kind: "subset",
				At: time.Now().Unix(), OK: false, Detail: truncateRunErr(sErr),
			}
			if aErr := s.store.AddRestoreDrill(rec); aErr != nil {
				log.Printf("api: drill: record unreadable-domain result for %q: %v", domain, aErr) //nolint:gosec // G706: domain is %q-quoted
			}
			s.finishDomainRun(runID, domain, "drill", false, rec.Detail, "", 0)
			// Scheduled pass only, like the other three in this function - the
			// rationale is the same one, and it applies here most of all: this is
			// the unreadable-share branch, which is exactly the state somebody
			// presses the button at repeatedly while diagnosing it.
			if wait {
				s.notifyDrillFailure(outer, domain, source, rec.Detail)
			}
			return rec, sErr
		}
		s.dropDomainRun(runID)
		return store.RestoreDrill{}, errors.New("no backups to verify yet")
	}
	// A pass that read back everything it could reach, but could not reach all of
	// the domain, is not a passing drill: the badge would be green about data
	// nobody opened.
	if checkErr == nil {
		checkErr = skippedError("this restorability check", skipped)
	}

	drill = store.RestoreDrill{
		Domain: domain,
		Source: source,
		At:     time.Now().Unix(),
		OK:     checkErr == nil,
		Kind:   "subset",
	}
	if checkErr != nil {
		drill.Detail = scrubError(checkErr)
		if len(drill.Detail) > 200 {
			drill.Detail = drill.Detail[:200]
		}
	}
	// Mirror the drill outcome into the shared runs table so it shows in the
	// dashboard Activity Log/Run History (the restore_drills row below stays the
	// badge and scorecard source). restic check reports no byte count, so the
	// row carries none.
	s.finishDomainRun(runID, domain, "drill", drill.OK, drill.Detail, "", 0)
	if recErr := s.store.AddRestoreDrill(drill); recErr != nil {
		// Recording is the whole point of a drill; surface a record failure.
		return store.RestoreDrill{}, fmt.Errorf("record drill: %w", recErr)
	}
	// A failed restorability check is important — notify on failure (best-effort),
	// and on the scheduled pass only, like the other three in this function. A
	// manual press puts the same answer on the screen of whoever pressed it.
	if checkErr != nil && wait {
		s.notifyDrillFailure(outer, domain, source, drill.Detail)
	}
	return drill, checkErr
}

// drillMarkerName is the sentinel file written into a DR-drill sandbox at
// creation. Cleanup deletes a sandbox ONLY when this marker is present in that
// exact directory — a safety interlock so a drill can never os.RemoveAll a path
// that is not a marked drill sandbox we created.
const drillMarkerName = ".bombvault-drill"

// drillByteToleranceFloor is the slack a DR drill allows between the snapshot's
// listed file sizes and the restored sandbox. It is a fixed few KB rather than a
// percentage, because a percentage of a whole snapshot would wave through a
// large file restored short with the file count unchanged.
const drillByteToleranceFloor = 4096

// drillSnapshotTimeout bounds the DR-drill's off-site snapshot listing so a
// black-holed off-site (a `restic snapshots` that hangs on a dead network) can't
// hold the domain lock indefinitely and starve a concurrent scheduled backup. The
// restore itself is bounded separately (restoreTimeout), matching a real restore.
const drillSnapshotTimeout = 15 * time.Minute

// errNothingToDrill signals that the newest off-site snapshot has no restorable
// file data (0 files / 0 bytes — e.g. a definition-only / stateless container). A
// DR drill then records NOTHING: a green would be a false "verified restorable"
// and a red a false failure, so the scorecard must green/red neither.
var errNothingToDrill = errors.New("no restorable file data in the newest off-site snapshot: nothing to drill")

// errNoDRSnapshots is an off-site that holds nothing yet. The drill records no
// row for it: a domain that was never copied off site has nothing to be red
// about.
var errNoDRSnapshots = errors.New("no off-site backups to drill yet")

// errOffsiteEmptied is an off-site that holds nothing although a drill
// restored from it before: its bucket or repository was deleted or wiped, or
// its snapshots were forgotten.
var errOffsiteEmptied = errors.New("the off-site copy a drill restored from before holds no backups now: its bucket or repository may be gone")

// runDRDrill performs a real off-site disaster-recovery drill for a domain: it
// restores the newest off-site snapshot of the drill target into a marker-guarded
// sandbox under the restore folder, verifies the restored file count + bytes
// against restic's own accounting, deletes the sandbox (marker-guarded), and
// records a restore_drills(kind='dr', source='offsite') row. It takes the domain
// repo lock exactly like a real restore, so a scheduled backup can never fire
// mid-drill and vice-versa; busy → errDomainBusy, recording nothing. A failure
// records kind='dr' ok=false AND fires the drill-failure notification.
func (s *Service) runDRDrill(ctx context.Context, domain, source string, wait bool) (drill store.RestoreDrill, err error) {
	switch domain {
	case "containers", "vms", "flash", "files", zfsDomain:
	default:
		return store.RestoreDrill{}, fmt.Errorf("unknown domain %q", domain)
	}
	// A DR drill only ever restores from an off-site repo. A non-offsite source
	// (e.g. the scheduler's legacy call, or "local") normalises to the bare
	// "offsite" PRIMARY so behaviour is byte-identical to before; an "offsite:<id>"
	// source drills — and records under — that SPECIFIC destination.
	if !isOffsiteSource(source) {
		source = "offsite"
	}

	settings, err := s.store.GetSettings()
	if err != nil {
		return store.RestoreDrill{}, fmt.Errorf("read settings: %w", err)
	}
	target, err := s.offsiteTargetForSource(settings, domain, source)
	if err != nil {
		return store.RestoreDrill{}, err
	}
	repo, err := s.resolveRepo(target.Repo)
	if err != nil {
		return s.recordDRUnreachable(ctx, domain, source, wait, err), err
	}

	// Serialise with backups/restores on the domain repo — a scheduled backup must
	// never fire mid-drill and vice-versa. A SCHEDULED drill (wait) BLOCKS for the
	// domain so it always records a result even when a nightly op co-fires; a MANUAL
	// drill fails fast with immediate busy feedback WITHOUT recording (#30).
	var unlock func()
	if wait {
		// Bounded wait: poll the lock up to drillLockWait, then LOG + skip (record
		// nothing, like the manual-busy path) so a wedged lock-holder can't block a
		// scheduled drill forever or pile up a goroutine each night.
		u, ok := s.waitLockDomainFor(domain, "verify")
		if !ok {
			log.Printf("api: drill: %q busy longer than %v, skipping this scheduled run", domain, drillLockWait) //nolint:gosec // G706: domain is %q-quoted and validated to a fixed allow-list above
			// Record the skip as a dated failed row (instead of silently returning) so
			// the dashboard shows WHY the off-site DR check did not run rather than
			// freezing the red with no reason (#30).
			skip := store.RestoreDrill{
				Domain: domain,
				Source: source,
				Kind:   "dr",
				At:     time.Now().Unix(),
				OK:     false,
				Detail: "skipped: repository busy longer than " + drillLockWait.String() + " (a backup or off-site copy held it)",
			}
			if aErr := s.store.AddRestoreDrill(skip); aErr != nil {
				log.Printf("api: drill: record busy-skip for %q: %v", domain, aErr) //nolint:gosec // G706: domain is %q-quoted and validated above
			}
			s.recordDomainRun(domain, "drdrill", false, skip.Detail)
			s.notifyDrillFailure(ctx, domain, source, skip.Detail)
			return skip, errDomainBusy
		}
		unlock = u
	} else {
		u, ok := s.tryLockDomainFor(domain, "verify")
		if !ok {
			return store.RestoreDrill{}, s.busyErr(domain, errDomainBusy)
		}
		unlock = u
	}
	defer unlock()

	// Publish a live "maintenance" progress pair keyed "drdrill:<domain>"
	// (mirroring prune:/verify:) so a running DR drill shows on the dashboard
	// activity log WHILE it sandbox-restores, not only after it finished (#109).
	// The "drdrill" key/kind is deliberately distinct from the local subset
	// drill's "drill", so the log tells the off-site DR restore check apart from
	// the local read-back check. The terminal event is deferred so an error/panic
	// can never leave a stuck live line.
	dkey := "drdrill:" + domain
	progCtx, startedAt := s.progBegin(ctx, dkey, "maintenance")
	defer func() { s.progEnd(dkey, "maintenance", err == nil, startedAt) }()

	// Detach from the request/scheduler ctx for the whole drill: a real DR restore
	// can take hours over a slow off-site link, and a browser tab close (request
	// ctx) or a context.Background scheduler parent must not abort it. The snapshot
	// listing is then bounded (drillSnapshotTimeout) so a black-holed off-site can't
	// hold the domain lock forever; the restore is bounded by restoreTimeout inside
	// sandboxRestoreVerify.
	drillCtx := context.WithoutCancel(ctx)
	// The destination is described by the target ROW, which is already in hand
	// two dozen lines up. offsiteModeForTarget is the builder
	// copyToOffsiteTarget uses to WRITE this same repository; opening it for a
	// drill with the shared mode means a destination with its own credentials
	// can be written and never read back, so the drill could not pass.
	mode := s.offsiteModeForTarget(settings, target)
	// A local off-site folder that is missing has never been copied to, unless
	// it was and its disk is not mounted now.
	var snapID, item string
	if localRepoMissing(repo) {
		if s.repoEstablished(repo) && !s.destinationMounted(repo) {
			err = ErrBackupPathNotMounted
			return s.recordDRUnreachable(ctx, domain, source, wait, err), err
		}
		err = errNoDRSnapshots
	} else {
		listCtx, listCancel := context.WithTimeout(drillCtx, drillSnapshotTimeout)
		snapID, item, err = s.pickDRSnapshot(listCtx, domain, settings, repo, mode)
		listCancel()
	}
	if unread := (offsiteUnreadable{}); errors.As(err, &unread) {
		return s.recordDRUnreachable(ctx, domain, source, wait, unread.err), err
	}
	if errors.Is(err, errNoDRSnapshots) {
		if before, bErr := s.store.DrilledSnapshotBefore(domain, source); bErr == nil && before {
			err = errOffsiteEmptied
			return s.recordDRUnreachable(ctx, domain, source, wait, err), err
		}
	}
	if err != nil {
		return store.RestoreDrill{}, err
	}

	// Clear any stale lock a previously interrupted off-site op left behind before the
	// sandbox restore takes its lock, so a drill can't fail "repository is already
	// locked" — BombVault is the sole writer, so an existing lock is always stale
	// (mirrors CheckDomain; #29). drillCtx (detached) matches the restore below.
	s.unlockStale(drillCtx, repo, mode)
	// Restore into the sandbox, verify, and clean up (marker-guarded). The outcome
	// is recorded either way; a failure also notifies. An empty snapshot records
	// nothing, neither a false green nor a false red. The run row opens here so
	// that its duration is the restore's.
	runID := s.startDomainRun(domain, "drdrill", item)
	restored, drillErr := s.sandboxRestoreVerify(drillCtx, domain, settings, repo, snapID, mode, progress.SinkFrom(progCtx))
	if errors.Is(drillErr, errNothingToDrill) {
		s.dropDomainRun(runID)
		return store.RestoreDrill{}, drillErr
	}
	drill = store.RestoreDrill{
		Domain:     domain,
		Source:     source,
		At:         time.Now().Unix(),
		OK:         drillErr == nil,
		Kind:       "dr",
		Item:       item,
		SnapshotID: shortID(snapID),
	}
	if drillErr != nil {
		drill.Detail = scrubError(drillErr)
		if len(drill.Detail) > 200 {
			drill.Detail = drill.Detail[:200]
		}
	}
	// Mirror the drill outcome into the shared runs table so it shows in the
	// dashboard Activity Log/Run History (the restore_drills row below stays the
	// badge and scorecard source). Its kind "drdrill" differs from the local
	// subset drill's "drill", so the log names the off-site DR restore check.
	s.finishDomainRun(runID, domain, "drdrill", drill.OK, drill.Detail, drill.SnapshotID, restored)
	if recErr := s.store.AddRestoreDrill(drill); recErr != nil {
		return store.RestoreDrill{}, fmt.Errorf("record drill: %w", recErr)
	}
	if drillErr != nil {
		s.notifyDrillFailure(ctx, domain, source, drill.Detail)
	}
	return drill, drillErr
}

// offsiteUnreadable is a DR drill's off-site repository that could not be
// listed: gone, refusing its keys, or out of reach.
type offsiteUnreadable struct{ err error }

func (e offsiteUnreadable) Error() string { return e.err.Error() }
func (e offsiteUnreadable) Unwrap() error { return e.err }

// recordDRUnreachable records a failed DR drill for an off-site it could not
// read and, on the scheduled run, sends the alert. Without the row the badge
// keeps the last pass and says restorable over a bucket that is gone.
func (s *Service) recordDRUnreachable(ctx context.Context, domain, source string, wait bool, cause error) store.RestoreDrill {
	rec := store.RestoreDrill{Domain: domain, Source: source, Kind: "dr", At: time.Now().Unix(), OK: false, Detail: truncateRunErr(cause)}
	if err := s.store.AddRestoreDrill(rec); err != nil {
		log.Printf("api: drill: record unreachable off-site for %q: %v", domain, err) //nolint:gosec // G706: domain is %q-quoted and validated to a fixed allow-list
	}
	s.recordDomainRun(domain, "drdrill", false, rec.Detail)
	if wait {
		s.notifyDrillFailure(ctx, domain, source, rec.Detail)
	}
	return rec
}

// pickDRSnapshot resolves the newest off-site snapshot to drill for a domain,
// and the item it holds.
// containers: the DRDrillTarget container, scoped to its container:<name> tag,
// or to its database dumps when those are all it has. With no target pinned it
// takes the most recently backed-up container that has such a snapshot in this
// repo, since a successful run can write none, for example when every data
// folder of the container lies outside Host Data. vms: the same with
// DRDrillTargetVM and the vm:<name> tag. flash: the newest snapshot
// outright (flash is a single whole-USB image, no per-item scoping). files
// follows the flash path: the newest snapshot in the files repo outright, as a
// file-set restore is sandbox-cheap and any set proves the repo restorable. zfs
// takes the newest snapshot carrying a zfs: tag, because a member's tree root
// is its dataset root and any member proves the repo restorable. An empty repo
// or a target with no off-site snapshot yields a clear error.
func (s *Service) pickDRSnapshot(ctx context.Context, domain string, settings store.Settings, repo string, mode restic.Mode) (id, item string, err error) {
	all, err := s.listSnapshots(ctx, repo, mode)
	if err != nil {
		return "", "", offsiteUnreadable{err}
	}
	if len(all) == 0 {
		return "", "", errNoDRSnapshots
	}
	switch domain {
	case "flash", "files":
		newest := newestSnapshot(all)
		return newest.ID, taggedName(newest.Tags, "fileset:"), nil
	case zfsDomain:
		newest, err := newestZFSMemberSnapshot(all)
		if err != nil {
			return "", "", err
		}
		return newest.ID, taggedName(newest.Tags, "zfs:"), nil
	case "containers", "vms":
		pinned, tagPfx, noun := settings.DRDrillTarget, "container:", "container"
		newest := s.backedUpContainersNewestFirst
		if domain == "vms" {
			pinned, tagPfx, noun = settings.DRDrillTargetVM, "vm:", "VM"
			newest = s.backedUpVMsNewestFirst
		}
		candidates := []string{pinned}
		if pinned == "" {
			if candidates, err = newest(); err != nil {
				return "", "", err
			}
			if len(candidates) == 0 {
				return "", "", fmt.Errorf("no backed-up %s to drill", noun)
			}
		}
		for _, name := range candidates {
			scoped := snapshotsTagged(all, tagPfx+name)
			if len(scoped) == 0 && domain == "containers" {
				// A container without appdata paths leaves its database dumps and
				// nothing else.
				scoped = snapshotsTagged(all, dbDumpIdentity(name))
			}
			if len(scoped) > 0 {
				return newestSnapshot(scoped).ID, name, nil
			}
		}
		if pinned != "" {
			return "", "", fmt.Errorf("no off-site snapshot for drill target %q", pinned)
		}
		return "", "", fmt.Errorf("no backed-up %s has an off-site snapshot to drill", noun)
	default:
		return "", "", fmt.Errorf("unknown domain %q", domain)
	}
}

// taggedName is the value of the first tag that starts with prefix, or "".
func taggedName(tags []string, prefix string) string {
	for _, t := range tags {
		if rest, ok := strings.CutPrefix(t, prefix); ok && rest != "" {
			return rest
		}
	}
	return ""
}

// newestZFSMemberSnapshot picks the newest member snapshot of the ZFS domain.
// A repository shared with another domain also holds snapshots this drill must
// not restore, so the tag decides rather than the timestamp alone.
func newestZFSMemberSnapshot(all []restic.Snapshot) (restic.Snapshot, error) {
	var scoped []restic.Snapshot
	for _, snap := range all {
		if taggedName(snap.Tags, "zfs:") != "" {
			scoped = append(scoped, snap)
		}
	}
	if len(scoped) == 0 {
		return restic.Snapshot{}, errNothingToDrill
	}
	return newestSnapshot(scoped), nil
}

// newestSnapshot returns the snapshot with the latest Time (RFC3339 sorts
// chronologically as a string). snaps must be non-empty.
func newestSnapshot(snaps []restic.Snapshot) restic.Snapshot {
	best := snaps[0]
	for _, sn := range snaps[1:] {
		if sn.Time > best.Time {
			best = sn
		}
	}
	return best
}

// backedUpContainersNewestFirst returns the names of the containers with a
// successful backup run, the most recent first: the default DR-drill targets
// when none is pinned.
func (s *Service) backedUpContainersNewestFirst() ([]string, error) {
	targets, err := s.store.ListTargets()
	if err != nil {
		return nil, fmt.Errorf("list targets: %w", err)
	}
	items := make([]drillCandidate, len(targets))
	for i, t := range targets {
		items[i] = drillCandidate{id: t.ID, name: t.ContainerName}
	}
	return s.byNewestBackup(items)
}

// backedUpVMsNewestFirst is backedUpContainersNewestFirst for VMs, whose runs
// share the runs table (see migration 5 runs_relax_fk).
func (s *Service) backedUpVMsNewestFirst() ([]string, error) {
	targets, err := s.store.ListVMTargets()
	if err != nil {
		return nil, fmt.Errorf("list VM targets: %w", err)
	}
	items := make([]drillCandidate, len(targets))
	for i, t := range targets {
		items[i] = drillCandidate{id: t.ID, name: t.Name}
	}
	return s.byNewestBackup(items)
}

type drillCandidate struct {
	id, name string
	at       int64
}

// byNewestBackup returns the names of items ordered by their last successful
// backup, newest first, leaving out the ones that never had one.
func (s *Service) byNewestBackup(items []drillCandidate) ([]string, error) {
	backedUp := items[:0]
	for _, it := range items {
		run, err := s.store.LastSuccessfulBackup(it.id)
		if err != nil {
			return nil, err
		}
		if run == nil || run.FinishedAt == nil {
			continue
		}
		it.at = *run.FinishedAt
		backedUp = append(backedUp, it)
	}
	slices.SortStableFunc(backedUp, func(a, b drillCandidate) int { return cmp.Compare(b.at, a.at) })
	names := make([]string, len(backedUp))
	for i, it := range backedUp {
		names[i] = it.name
	}
	return names, nil
}

// sandboxRestoreVerify restores the whole snapshot tree into a fresh
// marker-guarded sandbox under the restore folder, verifies the restored files +
// bytes against the snapshot's listing, and (always) attempts marker-guarded
// cleanup. A mismatch or restore/verify error is returned; the sandbox is still
// removed. Reuses the SAME RestoreInclude machinery + paths.Resolve containment as
// a real restore-to-folder. It returns the bytes found in the sandbox, and
// report gets the restore's percentage as restic prints it.
func (s *Service) sandboxRestoreVerify(ctx context.Context, domain string, settings store.Settings, repo, snapID string, mode restic.Mode, report progress.Sink) (int64, error) {
	sandbox, cleanup, err := s.newDrillSandbox(settings, "bombvault-drill-"+domain)
	if err != nil {
		return 0, err
	}
	defer cleanup()

	// Bound the restore at restoreTimeout, matching a real restore — reading a whole
	// snapshot back over a slow off-site link can take many hours, far more than a
	// short drill-only deadline. ctx is already detached from the request by the
	// caller (runDRDrill), so a browser tab close can't abort a legitimate drill.
	dctx, cancel := context.WithTimeout(ctx, restoreTimeout)
	defer cancel()

	// A VM disk image (or any large snapshot) can be hundreds of GB; fail fast with a
	// clear error if the sandbox filesystem doesn't have room, rather than letting the
	// restore run the host out of disk mid-way. Same preflight idiom as
	// guardVMRestoreDestination/guardContainerRestoreDestination: a stats/probe error
	// (e.g. the unsupported-platform stub in diskfree_other.go) is "cannot prove
	// insufficient" and never blocks the drill — only a PROVEN shortfall aborts.
	if _, wantBytes, statErr := s.engine.StatsRestoreSize(dctx, repo, snapID, mode); statErr == nil && wantBytes > 0 {
		if free, fErr := s.diskFreeFn()(sandbox); fErr == nil && free < uint64(wantBytes) {
			return 0, fmt.Errorf("not enough free space to sandbox-restore: it needs %d bytes but %q has only %d free. Free up space and retry", wantBytes, settings.RestoreFolder, free)
		}
	}

	// A /mnt/user restore folder refuses ownership and trusted.* xattrs, yet every
	// file's data is there, so the count and byte check below decides (#379).
	// The sink goes on the restore alone: restic streams the output of any
	// command that runs with one, and the listings around it are read whole.
	if err := s.engine.RestoreInclude(progress.WithSink(dctx, report), repo, snapID, "/", sandbox, mode); err != nil && !errors.Is(err, restic.ErrRestoreMetadataOnly) {
		return 0, fmt.Errorf("restore into sandbox: %w", err)
	}

	// Compare restic ls with a walk of the sandbox; both count a hardlinked file
	// once per name.
	lsEntries, err := s.engine.Ls(dctx, repo, snapID, mode)
	if err != nil {
		return 0, fmt.Errorf("list snapshot: %w", err)
	}
	lsFiles, lsBytes := 0, int64(0)
	for _, e := range lsEntries {
		if e.Type == "file" {
			lsFiles++
			lsBytes += e.Size
		}
	}
	// A snapshot without files proves nothing about restoring, so the caller
	// records neither green nor red.
	if lsFiles == 0 {
		return 0, errNothingToDrill
	}
	gotFiles, gotBytes, err := walkDrillSandbox(sandbox)
	if err != nil {
		return 0, fmt.Errorf("walk sandbox: %w", err)
	}
	if !drillVerifyOK(lsFiles, gotFiles, lsBytes, gotBytes) {
		return gotBytes, fmt.Errorf("verification mismatch: snapshot %d files / %d bytes; restored sandbox %d files / %d bytes", lsFiles, lsBytes, gotFiles, gotBytes)
	}
	return gotBytes, nil
}

// walkDrillSandbox counts the regular files and their total bytes under a drill
// sandbox, excluding the .bombvault-drill marker at its root. Only regular files
// count, matching the file nodes of restic ls; every name of a hardlinked file
// counts, as it does there.
func walkDrillSandbox(sandbox string) (files int, bytes int64, err error) {
	marker := filepath.Join(sandbox, drillMarkerName)
	err = filepath.WalkDir(sandbox, func(p string, d fs.DirEntry, walkErr error) error { //nolint:gosec // G703: sandbox is resolved strictly under the host mount root by paths.Resolve (rejects absolute/traversal); read-only walk
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || p == marker {
			return nil
		}
		info, iErr := d.Info()
		if iErr != nil {
			return iErr
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		files++
		bytes += info.Size()
		return nil
	})
	return files, bytes, err
}

// drillVerifyOK reports whether a restored sandbox matches the snapshot as
// restic ls lists it. The file counts must be equal, and the bytes may differ
// only by drillByteToleranceFloor, not by a percentage, because a
// content-addressed restore reproduces the exact logical bytes.
//
// restic's `stats --mode restore-size` is not consulted. Its file count tallies
// nodes differently from ls (#30), and its byte total counts a hardlinked file
// once although the restore writes every name of it (#379).
func drillVerifyOK(lsFiles, gotFiles int, lsBytes, gotBytes int64) bool {
	if gotFiles != lsFiles {
		return false
	}
	diff := lsBytes - gotBytes
	if diff < 0 {
		diff = -diff
	}
	return diff <= drillByteToleranceFloor
}

// cleanupDrillSandbox removes a DR-drill sandbox, but ONLY after confirming the
// .bombvault-drill marker written at creation is present in that exact directory.
// This is a safety-critical interlock: os.RemoveAll is destructive, so a drill
// must never delete a path that is not a marked sandbox (e.g. a mis-resolved or
// operator-configured folder). A missing marker removes nothing and returns an
// error.
func cleanupDrillSandbox(sandbox string) error {
	if _, err := os.Stat(filepath.Join(sandbox, drillMarkerName)); err != nil { //nolint:gosec // G703: sandbox is resolved strictly under the host mount root by paths.Resolve; this stat is the marker interlock itself
		return fmt.Errorf("drill sandbox %q lacks the %s marker; refusing to delete", filepath.Base(sandbox), drillMarkerName)
	}
	return os.RemoveAll(sandbox) //nolint:gosec // G703: sandbox is under the host mount root (paths.Resolve) AND guarded above by the .bombvault-drill marker — never removes a non-drill path
}

// LatestDrill returns the most recent restore-verification drill for a domain +
// source (a thin passthrough to the store). found is false when none ran yet.
func (s *Service) LatestDrill(domain, source string) (store.RestoreDrill, bool, error) {
	return s.store.LatestRestoreDrill(domain, source)
}

// Drills returns the recorded restore-verification drills for a domain + source
// (newest first), a thin passthrough to the store.
func (s *Service) Drills(domain, source string, limit int) ([]store.RestoreDrill, error) {
	return s.store.ListRestoreDrills(domain, source, limit)
}

// notifyDrillFailure sends a best-effort notification when a restore-verification
// drill fails (the backup is NOT provably restorable). Mirrors notifyBackup's
// policy + Unraid fan-out; a no-op when notifications are off.
func (s *Service) notifyDrillFailure(ctx context.Context, domain, source, detail string) {
	c, err := s.NotifyConfig()
	if err != nil || !c.Active() {
		return
	}
	target := "Unraid flash"
	if domain != "flash" {
		target = domain
	}
	msg := fmt.Sprintf("Restore verification of %s (%s) FAILED, so the backup may not be restorable: %s", target, source, detail)
	notify.Send(ctx, c, domain, notify.Event{Title: "BombVault: restore verification FAILED", Message: msg})
}

// repoFor resolves the restic repo of a domain ("containers", "vms", "flash",
// "config" or "files") and source. An off-site source is the target
// offsiteTargetForSource resolves and fails where that refuses; anything else
// ("" or "local") is the domain's own repo.
func (s *Service) repoFor(settings store.Settings, domain, source string) (string, error) {
	if isOffsiteSource(source) {
		target, err := s.offsiteTargetForSource(settings, domain, source)
		if err != nil {
			return "", err
		}
		return s.resolveRepo(target.Repo)
	}
	switch domain {
	case "containers":
		return s.containersRepoPath(settings)
	case "vms":
		return s.vmsRepoPath(settings)
	case "flash":
		return s.flashRepoPath(settings)
	case "config":
		return s.configRepoPath(settings)
	case "files":
		return s.filesRepoPath(settings)
	case zfsDomain:
		return s.zfsRepoPath(settings)
	default:
		return "", fmt.Errorf("unknown domain %q", domain)
	}
}

// domainRepoSource resolves ONE repository for a domain and source
// ("local"|"offsite"), returning the settings alongside it so callers don't
// re-read. Its local-only wrapper domainRepo lost its last caller when the three
// Discover functions moved to discoverNamesAcrossRepos, and is gone.
//
// An operation that has to reach ALL of a domain's data wants domainReposForOp
// instead; this one is for the paths that genuinely address a single repository.
func (s *Service) domainRepoSource(domain, source string) (store.Settings, string, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return store.Settings{}, "", fmt.Errorf("read settings: %w", err)
	}
	repo, err := s.repoFor(settings, domain, source)
	return settings, repo, err
}

// domainRunTargetID maps a domain to the runs.target_id used for PruneDomain
// and CheckDomain's run records. Flash and config are singleton domains with
// no per-item table, so their maintenance runs reuse the same reserved ids
// their backup rows already use (store.FlashTargetID / store.ConfigTargetID).
// Containers/vms/files have no single target to attribute a whole-repo
// prune/verify to, so the domain name itself is used as a literal target_id.
// This is safe even though it is never a real hex/UUID target id: every query
// that derives a domain FROM target_id (LastSuccessful*, RunCounts, the everyN
// due-gate) filters `kind = 'backup'` first, so a 'prune'/'verify' row can
// never be picked up there and pollute another domain's numbers.
func domainRunTargetID(domain string) string {
	switch domain {
	case "flash":
		return store.FlashTargetID
	case "config":
		return store.ConfigTargetID
	default:
		return domain
	}
}

// recordDomainRun persists an ALREADY-COMPLETED domain-scoped check (restore
// drill / tamper test) as a runs row on the reserved domain target id, so it
// shows up in the dashboard Activity Log/Run History like prune/verify runs do.
// The operation has finished by the time this is called, so the row is opened
// and closed back-to-back (its own history table carries the full timing).
// detail is bounded to the same cap as truncateRunErr. Best-effort: a store
// error is logged and never fails the check that already ran.
func (s *Service) recordDomainRun(domain, kind string, ok bool, detail string) {
	s.recordDomainRunOf(domain, kind, ok, detail, "", "")
}

// recordDomainRunOf is recordDomainRun for a check that worked on one item of
// the domain and one snapshot of it, which the run row names.
func (s *Service) recordDomainRunOf(domain, kind string, ok bool, detail, subject, snapshotID string) {
	s.finishDomainRun(s.startDomainRun(domain, kind, subject), domain, kind, ok, detail, snapshotID, 0)
}

// startDomainRun opens a running row for a domain-scoped check of subject and
// returns its id, or "" when the store refused it.
func (s *Service) startDomainRun(domain, kind, subject string) string {
	// A drill or tamper row is never started through a tool, so the origin a
	// caller's context carries would put the wrong name in the audit trail.
	runID, err := s.startRun(withRunSubject(context.Background(), subject), domainRunTargetID(domain), kind)
	if err != nil {
		log.Printf("api: %s %s: could not start run record (continuing): %v", kind, domain, err) //nolint:gosec // G706: kind and domain are fixed literals
		return ""
	}
	return runID
}

// finishDomainRun closes a row startDomainRun opened with the check's outcome
// and the bytes it handled.
func (s *Service) finishDomainRun(runID, domain, kind string, ok bool, detail, snapshotID string, bytes int64) {
	if runID == "" {
		return
	}
	status := "success"
	if !ok {
		status = "failed"
	}
	const maxDetail = 500 // mirror truncateRunErr's cap for the runs.error column
	if len(detail) > maxDetail {
		detail = detail[:maxDetail]
	}
	if err := s.store.FinishRun(runID, status, snapshotID, bytes, detail); err != nil {
		log.Printf("api: %s %s: could not finish run record: %v", kind, domain, err) //nolint:gosec // G706: kind and domain are fixed literals
	}
}

// dropDomainRun removes a row startDomainRun opened for a check that found
// nothing to check.
func (s *Service) dropDomainRun(runID string) {
	if runID == "" {
		return
	}
	if err := s.store.DeleteRun(runID); err != nil {
		log.Printf("api: could not remove run record %s: %v", runID, err) //nolint:gosec // G706: runID is a generated id
	}
}

// localRepoMissing reports whether a LOCAL repo has not been initialised yet (no
// `config` marker). It is ALWAYS false for a remote repo (rest:/s3:/b2:/…),
// which has no local marker to stat — its emptiness is decided by actually
// listing it. This is why the off-site view (often a remote repo) must not use a
// local config check, or it would always look empty even when snapshots exist.
func localRepoMissing(repo string) bool {
	if restic.IsRemoteRepo(repo) {
		return false
	}
	_, statErr := os.Stat(filepath.Join(repo, "config")) //nolint:gosec // G703: repo is an operator-configured location validated under the mount root on save; source only selects which configured location
	return errors.Is(statErr, fs.ErrNotExist)
}

// requireExistingRepo returns a friendly error (notYet) when a local repo has not
// been initialised yet. Remote repos are assumed to exist (no cheap local check).
func (s *Service) requireExistingRepo(repo, notYet string) error {
	if restic.IsRemoteRepo(repo) {
		return nil
	}
	if _, statErr := os.Stat(filepath.Join(repo, "config")); errors.Is(statErr, fs.ErrNotExist) { //nolint:gosec // G703: repo is an operator-configured location (settings path or its off-site sibling), validated under the mount root on save; source only selects which configured location, never a raw path
		return errors.New(notYet)
	}
	return nil
}

// remoteRepoAbsent reports whether a remote location answers and holds no
// repository. A location that cannot be reached counts as present, so the
// operation reports the real failure.
func (s *Service) remoteRepoAbsent(ctx context.Context, repo string, mode restic.Mode) bool {
	return restic.IsRemoteRepo(repo) && isRepoDefinitelyAbsent(s.engine.RepoOpensErr(ctx, repo, mode))
}

// reposThatExist narrows a domain's repositories (domainReposForOp) to the ones
// that are actually there, and fails with the caller's "not yet" sentence only
// when NONE of them is.
//
// Before named repositories (#204) a domain had exactly one repository, so "the
// repository is missing" and "there is nothing to work on" were the same
// sentence. They are not any more: a domain whose items all sit on named
// repositories may have no domain repository on disk at all, and refusing the
// whole operation over that would leave those repositories unverified,
// unpruned and locked.
// A repository that is missing while OTHERS are present is reported as a skip,
// for the same reason a switched-off one is: "the share was not mounted when the
// nightly verify ran" and "this repository was never created" are different
// facts, and only the second one is harmless.
//
// A remote repository has no marker to stat, so restic is asked: an own folder
// moved to a bucket before its section ever wrote there holds nothing yet, and
// every restic command on it fails with "repository does not exist".
func (s *Service) reposThatExist(ctx context.Context, settings store.Settings, domain, source string, repos []domainRepoRef, notYet string) ([]domainRepoRef, []repoSkip, error) {
	out := make([]domainRepoRef, 0, len(repos))
	var skipped []repoSkip
	var first error
	for _, r := range repos {
		err := s.requireExistingRepo(r.Loc, notYet)
		if err == nil && s.remoteRepoAbsent(ctx, r.Loc, s.repoModeFor(settings, domain, source, r.Loc)) {
			err = errors.New(notYet)
		}
		if err != nil {
			if first == nil {
				first = err
			}
			// NEVER CREATED is silent; WAS THERE AND IS GONE is reported, and so is
			// DON'T KNOW.
			//
			// Treating "never created" as a skip made four nightly operations fail
			// forever on an ordinary install: point one container at a named
			// repository before the domain has ever been backed up, and the domain's
			// own repository is permanently "not present". Verify, prune, unlock and
			// the drill then reported an incomplete pass every night, over
			// repositories that were all fine. An empty folder holds no backups, so
			// nothing is missing and nobody needs telling.
			//
			// An UNKNOWN answer goes to the reported side, matching the other two
			// unknown rules in this file (an unreadable in-use count counts as in
			// use; an unreadable domain list counts as shared). Silence is the
			// answer that loses information, so it is not the one an error gets.
			switch s.recordedEstablishment(r.Loc) {
			case repoWasEstablished:
				skipped = append(skipped, repoSkip{Name: s.refName(r), Reason: "it was there before and is not reachable now", Unreachable: true})
			case repoEstablishmentUnknown:
				skipped = append(skipped, repoSkip{Name: s.refName(r), Reason: "it is not reachable now, and whether it ever held backups could not be read", Unreachable: true})
			case repoNeverEstablished:
			}
			continue
		}
		out = append(out, r)
	}
	if len(out) == 0 {
		if first == nil {
			first = errors.New(notYet)
		}
		// The skip list travels with the error: "nothing to verify yet" and "the
		// one repository this domain has went away" are different messages, and
		// only the second one asks somebody to act. Discarding it told an
		// all-named domain that it had no backups at all.
		//
		// nothingCoveredError, not skippedError: nothing was covered here, and
		// `notYet` is a whole sentence rather than a noun phrase, so the other
		// template produced "no backups to verify yet covered only part of this
		// domain: …" - in the case this reporting was built for.
		if sErr := nothingCoveredError(skipped); sErr != nil {
			return nil, skipped, sErr
		}
		return nil, skipped, first
	}
	return out, skipped, nil
}

// shortRepoName names a repository in a message without printing a full host
// path: the LAST segment, or the remote's scheme, is what a reader recognises,
// and the error scrubber would redact the whole path anyway.
func shortRepoName(repo string) string {
	if restic.IsRemoteRepo(repo) {
		if i := strings.IndexByte(repo, ':'); i > 0 {
			return repo[:i] + " remote"
		}
		return "a remote repository"
	}
	parts := strings.Split(strings.Trim(filepath.ToSlash(repo), "/"), "/")
	if n := len(parts); n > 0 && parts[n-1] != "" {
		return "folder " + parts[n-1]
	}
	return "a repository"
}

// isLockErr reports whether a restic error is a repository-lock conflict. It
// matches restic's specific lock-conflict phrasing ("unable to create lock" /
// "already locked") rather than the bare word "locked", so an unrelated error
// that merely mentions a lock doesn't trigger a needless unlock + retry.
func isLockErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unable to create lock") || strings.Contains(msg, "already locked")
}

// isRepoUninitialized reports whether a restic error means the backend was
// reached and holds no repository yet, which a remote off-site repo is until its
// first replication. restic says so as "repository does not exist". It prefixes
// "unable to open config file" onto every failure to reach the backend as well,
// a name that does not resolve or a 401 included, so that phrase alone counts
// only when the backend named a missing object, such as a bucket restic init
// will create, and no transport failure is named with it.
func isRepoUninitialized(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "repository does not exist") {
		return true
	}
	return strings.Contains(msg, "unable to open config file") &&
		containsAny(msg, repoAbsenceMarkers) && !containsAny(msg, transportFailureMarkers)
}

// unlockStale clears the locks no running restic relies on (see
// restic.Unlock). A lock that is still refreshed stays, so a second install
// writing to the same repository keeps its lock. Logged, never fatal.
func (s *Service) unlockStale(ctx context.Context, repo string, mode restic.Mode) {
	if err := s.engine.Unlock(ctx, repo, false, mode); err != nil {
		log.Printf("api: stale-unlock failed (continuing): %v", err)
	}
}

// listSnapshots lists snapshots, self-healing a stale-lock conflict: on a lock
// error it clears stale locks and retries once. This fixes "Failed to load
// backups" when an interrupted run left a lock behind.
//
// THE SELF-HEAL IS SKIPPED FOR A READ-ONLY CALLER, and that is not a detail.
// `restic unlock` WRITES: it deletes lock files in the repository. Mode.NoLock
// is how a caller declares "I never write to this repository", and the two
// surfaces that set it mean it about somebody ELSE's repository - the foreign
// restore session and the receiver dashboard, both of which say so in their own
// words on screen. Retrying through an unlock would break that promise at the
// one moment it matters, against a box whose owner never agreed to it, and it
// would do so only occasionally, which is how it stayed invisible: a lock error
// is rare, and the repair looks like the read succeeding.
//
// A lock error on a foreign repository is also not ours to repair. It usually
// means the far instance is running a backup right now, and the honest answer
// is to report that rather than to clear the marker it set.
func (s *Service) listSnapshots(ctx context.Context, repo string, mode restic.Mode) ([]restic.Snapshot, error) {
	snaps, err := s.engine.Snapshots(ctx, repo, mode)
	if isLockErr(err) && !mode.NoLock {
		s.unlockStale(ctx, repo, mode)
		snaps, err = s.engine.Snapshots(ctx, repo, mode)
	}
	// A REMOTE off-site repo that has not been replicated/initialised yet has no
	// snapshots — restic reports "repository does not exist", which must read as
	// "no backups yet", not a fatal (issue #117). Local repos are already
	// short-circuited upstream by localRepoMissing, so this only affects remotes;
	// genuine auth/connectivity errors do NOT match isRepoUninitialized and still
	// propagate.
	if err != nil && restic.IsRemoteRepo(repo) && isRepoUninitialized(err) {
		return nil, nil
	}
	return snaps, err
}

// lsSelfHeal lists a snapshot's files (restic ls), self-healing a stale-lock
// conflict exactly like listSnapshots: on a lock error it clears stale locks
// and retries once. `ls` only takes a SHARED lock, but a stale EXCLUSIVE lock
// left behind by an interrupted write elsewhere in the repo (an off-site
// replication or check that didn't finish cleanly, a killed backup, …) blocks
// it all the same — restic itself never notices staleness on its own, and
// nothing else touches this repo until the next scheduled backup runs its own
// unlockStale as a side effect (see #29). Until then, every "Select files"
// attempt failed with a bare "Failed to load files" (#129) even though the
// backups list right above it kept working fine, because THAT already had
// this self-heal and this sibling call never got it.
func (s *Service) lsSelfHeal(ctx context.Context, repo, snapshotID string, mode restic.Mode) ([]restic.FileEntry, error) {
	entries, err := s.engine.Ls(ctx, repo, snapshotID, mode)
	if isLockErr(err) {
		s.unlockStale(ctx, repo, mode)
		entries, err = s.engine.Ls(ctx, repo, snapshotID, mode)
	}
	return entries, err
}

// pathsPresentInSnapshot answers, for each candidate, whether that exact path is
// a node in the snapshot's tree. One `restic ls` for the whole set.
//
// It exists for mapRestorePaths' pass 2, which produces a selector out of a
// stored path whose ANCESTOR was recorded. An ancestor proves the path lies
// under a backed-up root and nothing more: a --exclude at backup time (derived
// from the selection's own exclusion branches) leaves a hole in that root, and a
// folder created after the snapshot was taken was never in it at all. Handing
// restic such a selector fails the restore, and on the container route that
// failure lands after the container has been stopped and removed.
//
// Called ONLY when pass 2 actually narrowed something, which is the uncommon
// case: a selection that still matches the chosen snapshot resolves entirely in
// pass 1 and never reaches here. That keeps a full listing off the normal path.
func (s *Service) pathsPresentInSnapshot(ctx context.Context, repo, snapshotID string, mode restic.Mode, candidates []string) (map[string]bool, error) {
	present := make(map[string]bool, len(candidates))
	if len(candidates) == 0 {
		return present, nil
	}
	entries, err := s.lsSelfHeal(ctx, repo, snapshotID, mode)
	if err != nil {
		return nil, err
	}
	want := make(map[string]bool, len(candidates))
	for _, c := range candidates {
		want[path.Clean(c)] = true
	}
	for _, e := range entries {
		if p := path.Clean(e.Path); want[p] {
			present[p] = true
		}
	}
	// Answer under the caller's own spelling too, so a candidate that was not
	// path.Clean to begin with still looks itself up.
	for _, c := range candidates {
		if present[path.Clean(c)] {
			present[c] = true
		}
	}
	return present, nil
}

// UnlockDomain removes the locks of a domain's repositories, the manual
// counterpart to the stale-lock cleanup before each backup. It asks for every
// lock to go, and restic.Unlock still keeps one that is being refreshed: the
// domain lock keeps this install's own runs out, but another install may write
// to the same repository.
//
// EVERY repository this domain's items write to (#204). The button exists for
// the case where something is stuck, and a lock left on an item's named
// repository is exactly as stuck as one on the domain's own; unlocking only the
// latter would report success and change nothing. Every repository is attempted
// even if one fails, so a single unreachable location cannot leave the others
// locked; the first failure is what the caller hears about.
//
// The skip list is RETURNED, not only folded into the error. A shared repository
// can only get the stale-lock clear, which is a deliberate, permanent and
// correct limitation - a Note, in repoSkip's terms, so it must not stamp the run
// red - but the operator still has to be told, because the one repository they
// pressed the button for may be exactly the one that kept its lock. Without a
// return the Note had no channel left at all and the button came back green
// having changed nothing.
//
// Rendered lines rather than the skips themselves: what the caller does with
// this is show it, the same lines the three discovery endpoints already send,
// and a repoSkip is this package's own bookkeeping.
func (s *Service) UnlockDomain(ctx context.Context, domain, source string) ([]string, error) {
	settings, repos, skipped, err := s.domainReposForOp(domain, source)
	if err != nil {
		return nil, err
	}
	repos, missing, err := s.reposThatExist(ctx, settings, domain, source, repos, "no repository to unlock yet")
	if err != nil {
		return nil, err
	}
	skipped = append(skipped, missing...)
	unlock, ok := s.tryLockDomainFor(domain, "unlock")
	if !ok {
		return nil, s.busyErr(domain, errDomainBusy)
	}
	defer unlock()
	// Per repository, so a domain with several gets the same time for each.
	ctx, cancel := context.WithTimeout(ctx, time.Duration(len(repos))*2*time.Minute)
	defer cancel()
	// The in-process serialisation is keyed by domain, and a named repository
	// can be shared between domains: nothing scopes one to a single domain and
	// the same picker offers it to all three. Another domain's running backup
	// holds a refreshed lock there, which is no error, so a shared repository
	// gets the stale clear every other site in this file uses.
	var firstErr error
	for _, r := range repos {
		rMode := s.repoModeFor(settings, domain, source, r.Loc)
		if s.repoSharedWithAnotherDomain(settings, domain, r) {
			log.Printf("api: unlock %s: %s is shared with another domain; clearing only stale locks there", domain, s.refName(r)) //nolint:gosec // G706: domain is a fixed literal, the name is the row's own
			// Reported, not silently downgraded. A stale clear keeps a lock that
			// still looks refreshed, and a lock left by a previous container
			// incarnation looks that way until it is old enough - so the button that
			// exists for exactly that case can come back green having changed
			// nothing. So the answer names the repository that got the weaker
			// treatment, and why.
			if uErr := s.engine.Unlock(ctx, r.Loc, false, rMode); uErr != nil && firstErr == nil {
				firstErr = fmt.Errorf("clearing stale locks on %s: %w", s.refName(r), uErr)
			}
			skipped = append(skipped, repoSkip{Name: s.refName(r), Reason: "another domain writes to it too, so only stale locks were cleared there", Note: true})
			continue
		}
		if uErr := s.engine.Unlock(ctx, r.Loc, true, rMode); uErr != nil && firstErr == nil {
			firstErr = fmt.Errorf("unlocking %s: %w", s.refName(r), uErr)
		}
	}
	if firstErr == nil {
		firstErr = skippedError("this unlock", skipped)
	}
	return skipNames(skipped), firstErr
}

// PruneDomain reclaims repository space freed by forgotten snapshots
// (restic prune). Bounded by the backup cap, since pruning a large repo is slow.
// Once the domain lock is held it publishes "maintenance" progress, with
// restic's counts for each step of the prune, and records a "prune" run, so a
// manual or scheduled prune shows up on the dashboard activity log and run
// history instead of running invisibly.
// The tags it returns are the items whose old backups it kept because an
// unusual backup is holding them.
func (s *Service) PruneDomain(ctx context.Context, domain, source string) ([]string, error) {
	return s.pruneDomain(ctx, domain, source, nil, false)
}

// noBackupsToPrune is what a prune of a domain says when no repository of it
// exists yet.
const noBackupsToPrune = "no backups to prune yet"

// PruneAfterBulk runs one local prune for a domain after a scheduled multi-item
// run, whose items forgot their old snapshots without --prune (#95), so space
// is reclaimed once per run. It records a prune run like a manual prune does,
// and waits for the domain like the off-site copy after it: whatever took the
// domain in the gap after the last item, the space still has to come back.
// Off-site retention stays in copyToOffsite. It does nothing when no repository
// of the domain ages by a keep-policy (its own, a named one, or a direct
// repository under its target's rules), and failures are logged only. While the
// section's own folder is off its items write straight to its targets, so those
// are what the round forgot at and what gets pruned.
func (s *Service) PruneAfterBulk(ctx context.Context, domain string) {
	settings, err := s.store.GetSettings()
	if err != nil {
		log.Printf("api: prune %s: batched prune: read settings: %v", domain, err) //nolint:gosec // G706: domain is a fixed literal
		return
	}
	s.pruneSectionTargetsAfterBulk(ctx, settings, domain)
	if !s.domainHasRetention(settings, domain) {
		return // no repository of this domain ages by a policy, so nothing was forgotten
	}
	// A folder that never held a backup is no failed prune.
	if _, err := s.pruneDomain(ctx, domain, "local", nil, true); err != nil && err.Error() != noBackupsToPrune {
		log.Printf("api: prune %s: batched prune failed: %v", domain, err) //nolint:gosec // G706: domain is a fixed literal
	}
}

// pruneSectionTargetsAfterBulk prunes each target a section with its own folder
// off wrote to, unless it ages by no rule or refuses deletes.
func (s *Service) pruneSectionTargetsAfterBulk(ctx context.Context, settings store.Settings, domain string) {
	off, err := s.localOff(domain)
	if err != nil || !off {
		return
	}
	places, err := s.sectionPlaces(settings, domain, "")
	if err != nil {
		return // no place, so nothing was written or forgotten
	}
	for _, pl := range places {
		if p, appendOnly := s.keepAt(settings, domain, pl); !p.Any() || appendOnly {
			continue
		}
		if _, err := s.pruneDomain(ctx, domain, pl.source(), nil, true); err != nil {
			log.Printf("api: prune %s: batched prune of %s failed: %v", domain, placementTargetName(*pl.target), err) //nolint:gosec // G706: domain is a fixed literal, the name passes through the safe namer
		}
	}
}

// pruneDomain is the shared core of PruneDomain, PruneAfterBulk and
// ApplyLocationKeep. A manual prune applies a configured retention policy
// (forget --keep-* per identity, then one prune) and refuses a busy domain. The
// pass after a bulk run (afterBulk) is a plain `restic prune`, since the items'
// forgets already ran, and waits for the domain. A pick narrows the pass to
// the repositories it takes, nil takes every one of the source.
func (s *Service) pruneDomain(ctx context.Context, domain, source string, pick repoPick, afterBulk bool) (paused []string, err error) {
	// EVERY repository this domain's items write to (#204). Prune is what turns a
	// forgotten snapshot back into free space, so pruning only the domain
	// repository means the space retention freed on a named one is never
	// reclaimed - and nothing says so.
	settings, repos, skipped, err := s.domainReposForOp(domain, source)
	if err != nil {
		return nil, err
	}
	if pick != nil {
		if repos, skipped = pick.from(repos), nil; len(repos) == 0 {
			return nil, errors.New(noBackupsToPrune)
		}
	}
	// An immutable repo is never pruned from this box (append-only is the point),
	// and that is now a decision PER repository rather than for the domain:
	// - off-site: the flag of the target the source names.
	// - issue #152: the same refusal when the "local" source IS a remote primary
	//   flagged append-only in its saved safety settings. There is no separate
	//   off-site copy in that shape, so refusing is the only thing standing
	//   between an on-box credential and deleting the sole backup. A named
	//   repository carries its own flag, so one append-only archive among an
	//   item's repositories is skipped instead of blocking the whole domain.
	prunable := make([]domainRepoRef, 0, len(repos))
	// …and WHY each one was left out, so the refusal below can name the card the
	// toggle lives on. With a mixed set the first reason is the one reported: a
	// sentence per repository would be worse than one that names a place to go,
	// and the operator who clears that one comes straight back here for the next.
	refusal := error(nil)
	for _, r := range repos {
		if isOffsiteSource(source) {
			immutable, iErr := s.offsiteSourceImmutable(settings, domain, source)
			if iErr != nil {
				return nil, iErr
			}
			if immutable {
				if refusal == nil {
					refusal = errAppendOnlyOffsiteTarget
				}
				continue
			}
		} else if f := s.refAppendOnly(domain, r); f != appendOnlyNone {
			if refusal == nil {
				refusal = appendOnlyRefusal(f)
			}
			continue
		}
		if off := s.pruneLocationOff(settings, domain, source, r); off != nil {
			if refusal == nil {
				refusal = off
			}
			skipped = append(skipped, repoSkip{Name: s.refName(r), Reason: off.Error(), Note: true})
			continue
		}
		prunable = append(prunable, r)
	}
	if len(prunable) == 0 {
		if refusal == nil {
			refusal = errOffsiteAppendOnly
		}
		// The skip list travels with this refusal too. Without it an operator whose
		// repositories are all append-only AND one of which was switched off or
		// unresolvable hears only "append-only", and never that a repository was
		// not considered at all.
		if sErr := skippedError("this prune", skipped); sErr != nil {
			return nil, errors.Join(refusal, sErr)
		}
		return nil, refusal
	}
	repos, missing, err := s.reposThatExist(ctx, settings, domain, source, prunable, noBackupsToPrune)
	if err != nil {
		return nil, err
	}
	skipped = append(skipped, missing...)
	lock := s.tryLockDomainFor
	if afterBulk {
		lock = s.waitLockDomainFor
	}
	unlock, ok := lock(domain, "prune")
	if !ok {
		return nil, errDomainBusy
	}
	defer unlock()
	// A prune that repacks a large repository over a slow uplink runs for
	// hours, and one cut off redoes the same work the next night, so it gets
	// the backup's own cap rather than a fixed allowance per repository.
	ctx, cancel := withBackupCap(ctx)
	defer cancel()

	pkey := "prune:" + domain
	_, startedAt := s.progBegin(ctx, pkey, "maintenance")
	defer func() { s.progEnd(pkey, "maintenance", err == nil, startedAt) }()
	ctx, stopCounting := s.progCounted(ctx, pkey, startedAt)
	defer stopCounting()
	// Repacking a large remote repository downloads and uploads packs for as
	// long as it needs; only a prune that goes silent is cut off.
	ctx, stopStall := stallDeadline(ctx, maintenanceStall)
	defer stopStall()
	runID, rErr := s.startRun(ctx, domainRunTargetID(domain), "prune")
	if rErr != nil {
		log.Printf("api: prune %s: could not start run record (continuing): %v", domain, rErr) //nolint:gosec // G706: domain is a fixed literal
		runID = ""
	}
	defer func() {
		if runID == "" {
			return
		}
		status, note := "success", retentionPausedNote(paused)
		if err != nil {
			status, note = "failed", truncateRunErr(err)
		}
		if fErr := s.store.FinishRun(runID, status, "", 0, note); fErr != nil {
			log.Printf("api: prune %s: could not finish run record: %v", domain, fErr) //nolint:gosec // G706: domain is a fixed literal
		}
	}()
	// The prune writes its new packs and indexes after every item's own relax
	// pass has run. Deferred, so a prune that fails half-way is covered too.
	defer func() {
		for _, r := range repos {
			makeLocalRepoReadable(r.Loc, s.cfg.DataDir)
		}
	}()

	// Clear any stale lock left by a previously interrupted run so it can't block
	// this prune — a manual prune (and forget --prune) takes restic's exclusive
	// lock, and an interrupted backup/prune leaves one behind. BombVault is the
	// sole writer, so an existing lock is always stale. Every other repo-mutating
	// path (backups, DeleteSnapshot) does this; PruneDomain was missing it, which
	// made a manual Prune fail with "repository is already locked".
	//
	// When a retention policy is configured, Prune APPLIES it (forget --keep-*
	// --prune): it collapses snapshots per the policy AND reclaims space — i.e. an
	// "apply retention now", which is what users expect from a manual prune.
	// Without a policy it stays a plain space-reclaim; running forget with no
	// keep-flags would delete every snapshot, so that path is guarded by p.Any().
	// The policy is per-source: pruning the off-site repo uses the off-site policy
	// (not the local one), so an archive off-site isn't trimmed to the local rules.
	// The batched post-bulk pass skips this: its per-item
	// forgets already ran inline, so re-running them would only cost 44 more
	// exclusive-lock round-trips for nothing.
	for _, r := range repos {
		rMode := s.repoModeFor(settings, domain, source, r.Loc)
		s.unlockStale(ctx, r.Loc, rMode)
		policy := restic.RetentionPolicy{}
		var spared []string
		switch {
		case afterBulk:
		case isOffsiteSource(source):
			policy = s.retentionPolicyForSource(settings, domain, source)
		default:
			policy = s.retentionPolicyForRef(settings, domain, r)
			if spared, err = s.leftBehind(settings, domain, r); err != nil {
				return paused, err
			}
		}
		if policy.Any() {
			// Per-identity: a tag-scoped, ungrouped forget per item of this
			// domain and one prune, which also drains the frozen path-groups a
			// grouped forget leaves behind (issue #91). Another domain's items in a shared
			// repository age by that domain's rules, on its own prune.
			var repoPaused []string
			repoPaused, err = s.applyRetentionPerIdentity(ctx, r.Loc, domain, policy, rMode, spared...)
			paused = append(paused, repoPaused...)
			if err != nil {
				err = fmt.Errorf("pruning %s: %w", s.refName(r), err)
				return paused, err
			}
			continue
		}
		if err = s.engine.Prune(ctx, r.Loc, rMode); err != nil {
			err = fmt.Errorf("pruning %s: %w", s.refName(r), err)
			return paused, err
		}
	}
	err = skippedError("this prune", skipped)
	return paused, err
}

// pruneLocationOff is the refusal for pruning a repository in a storage location
// that is switched off: a section's own folder there, or a copy there.
func (s *Service) pruneLocationOff(settings store.Settings, domain, source string, r domainRepoRef) error {
	if isOffsiteSource(source) {
		t, err := s.offsiteTargetForSource(settings, domain, source)
		if err != nil || t.Enabled {
			return nil //nolint:nilerr // the append-only check right after reports a target it cannot read
		}
		return locationOffErr{name: placementTargetName(t)}
	}
	if !r.Own {
		return nil
	}
	if err := s.refuseOwnFolderOff(settings, domain); err != nil {
		if off, ok := errors.AsType[locationOffErr](err); ok {
			return off
		}
		log.Printf("api: prune %s: could not read where its own folder lies: %v", domain, err) //nolint:gosec // G706: domain is a fixed literal
	}
	return nil
}

// DeleteSnapshot forgets a single snapshot by id from a domain's repo (restic
// forget without prune, which is fast). The space is reclaimed later by PruneDomain, so
// deleting several snapshots then pruning once is far cheaper than pruning per
// delete. The snapshot id is validated (arg-injection guard), and stale locks are
// cleared when one is in the way.
func (s *Service) DeleteSnapshot(ctx context.Context, domain, snapshotID, source string) error {
	if !backup.ValidSnapshotID(snapshotID) {
		return backup.ErrInvalidSnapshotID
	}
	// The snapshot is deleted from the repository it is IN, which since named
	// repositories (#204) need not be the domain's own. The id comes from a list
	// the interface built out of every one of them, so resolving the domain
	// repository alone answers "no matching ID" for a snapshot shown right beside
	// the button - and the snapshot stays.
	settings, repos, skipped, err := s.domainReposForOp(domain, source)
	if err != nil {
		return err
	}
	repos, missing, err := s.reposThatExist(ctx, settings, domain, source, repos, "no backups to delete yet")
	if err != nil {
		return err
	}
	skipped = append(skipped, missing...)
	unlock, ok := s.tryLockDomainFor(domain, "delete")
	if !ok {
		return s.busyErr(domain, errDomainBusy)
	}
	defer unlock()
	repo, mode, err := s.repoHoldingSnapshot(ctx, settings, domain, source, repos, snapshotID)
	if err != nil {
		// A snapshot that was not found while part of the domain was unreachable is
		// "I could not look everywhere", not "it is not there" - and the difference
		// decides whether somebody goes looking for it by hand.
		if sErr := skippedError("this delete", skipped); sErr != nil {
			return fmt.Errorf("%w; %w", err, sErr)
		}
		return err
	}
	// Deleting snapshots from an immutable repo is refused (same gate as
	// pruneDomain): append-only means credentials on this box cannot erase that
	// history. Asked of the repository the snapshot is actually in, so a named
	// append-only archive protects itself even though the domain's own repo is
	// maintainable. An off-site source asks the target it names.
	if isOffsiteSource(source) {
		immutable, err := s.offsiteSourceImmutable(settings, domain, source)
		if err != nil {
			return err
		}
		if immutable {
			return errAppendOnlyOffsiteTarget
		}
	}
	// Issue #152: the SAME refusal applies when the "local" source IS actually a
	// remote primary flagged append-only in its saved safety settings (same gate
	// as pruneDomain) — there is no separate off-site copy in that shape, so
	// refusing here is the only thing standing between an on-box credential and
	// deleting backup history.
	if f := s.primaryAppendOnly(domain, repo); !isOffsiteSource(source) && f != appendOnlyNone {
		return appendOnlyRefusal(f)
	}
	return s.retryAfterUnlock(ctx, repo, mode, func() error {
		return s.engine.Forget(ctx, repo, []string{snapshotID}, false, mode)
	})
}

// repoHoldingSnapshot finds which of a domain's repositories a snapshot id lives
// in, and returns it with the mode that repository needs.
//
// A short id is matched by PREFIX, because that is how restic itself prints ids
// and therefore what the interface passes back. A repository that cannot be
// listed is skipped rather than failing the search: one unreachable location
// must not stop a deletion from a reachable one.
//
// EVERY repository is searched even after a hit, and an id that matches in TWO
// of them is REFUSED rather than guessed. A short id is eight hex characters;
// two repositories of one domain hold snapshots written by the same BombVault,
// so a collision is likelier here than restic's own within-one-repository odds,
// and the cost of guessing is deleting the wrong backup.
//
// ONE repository short-circuits without listing. There is nothing to be
// ambiguous with, restic's own "no matching ID" is the better message for an id
// that is not there, and - the reason this matters - the caller's append-only
// refusal must be reachable without first READING a repository that may be
// remote, unreachable, or deliberately write-protected.
func (s *Service) repoHoldingSnapshot(ctx context.Context, settings store.Settings, domain, source string, repos []domainRepoRef, snapshotID string) (string, restic.Mode, error) {
	if len(repos) == 1 {
		return repos[0].Loc, s.repoModeFor(settings, domain, source, repos[0].Loc), nil
	}
	var (
		found     []domainRepoRef
		foundMode restic.Mode
		unread    []repoSkip
	)
	for _, r := range repos {
		mode := s.repoModeFor(settings, domain, source, r.Loc)
		snaps, err := s.listSnapshots(ctx, r.Loc, mode)
		if err != nil {
			// Remembered, not swallowed. A repository that could not be READ is not
			// a repository that does not hold the snapshot, and answering "no
			// repository of this domain holds it" for a share that is merely
			// unmounted sends somebody looking for a backup that is right there.
			unread = append(unread, repoSkip{Name: s.refName(r), Reason: scrubError(err), Unreachable: true})
			continue
		}
		for _, sn := range snaps {
			if strings.HasPrefix(sn.ID, snapshotID) {
				found = append(found, r)
				foundMode = mode
				break
			}
		}
	}
	switch len(found) {
	case 0:
		if sErr := skippedError("the search for this backup", unread); sErr != nil {
			return "", restic.Mode{}, fmt.Errorf("no repository of this domain that could be read holds the backup %s; %w", snapshotID, sErr)
		}
		return "", restic.Mode{}, fmt.Errorf("no repository of this domain holds the backup %s", snapshotID)
	case 1:
		return found[0].Loc, foundMode, nil
	default:
		names := make([]string, 0, len(found))
		for _, r := range found {
			names = append(names, s.refName(r))
		}
		return "", restic.Mode{}, fmt.Errorf("the backup id %s matches a snapshot in more than one repository of this domain (%s); use the full id",
			snapshotID, strings.Join(names, ", "))
	}
}

// ---------------------------------------------------------------------------
// Off-site (rclone) config
// ---------------------------------------------------------------------------

// rcloneConfPath is where the decrypted rclone config is written for restic→rclone.
func (s *Service) rcloneConfPath() string { return filepath.Join(s.cfg.DataDir, "rclone.conf") }

// remotes runs rclone against this instance's own config file.
func (s *Service) remotes() *remotes.Rclone {
	s.rcloneOnce.Do(func() { s.rclone = &remotes.Rclone{Config: s.rcloneConfPath()} })
	return s.rclone
}

// WriteRcloneConfFile (re)writes the on-disk rclone config from the encrypted
// value in settings, or removes it when empty. Called at startup so off-site
// repos work immediately after a restart. What rclone refreshed in the file
// before the restart is kept.
func (s *Service) WriteRcloneConfFile() error {
	s.rcloneConfMu.Lock()
	defer s.rcloneConfMu.Unlock()
	settings, err := s.store.GetSettings()
	if err != nil {
		return err
	}
	stored, err := s.decodeRcloneConf(settings)
	if err != nil {
		return err
	}
	if conf := withRcloneRefreshes(stored, s.rcloneFile()); conf != stored {
		return s.storeRcloneConf(conf)
	}
	return s.writeRcloneFile(settings.RcloneConf)
}

// writeRcloneFile writes the decrypted rclone config (from its base64+AES-GCM
// stored form) to a 0600 file, or removes the file when the stored value is empty.
func (s *Service) writeRcloneFile(encB64 string) error {
	p := s.rcloneConfPath()
	if strings.TrimSpace(encB64) == "" {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove rclone conf: %w", err)
		}
		return nil
	}
	enc, err := base64.StdEncoding.DecodeString(encB64)
	if err != nil {
		return fmt.Errorf("decode rclone conf: %w", err)
	}
	plain, err := secret.Decrypt(s.cfg.AppKey, enc)
	if err != nil {
		return fmt.Errorf("decrypt rclone conf: %w", err)
	}
	if err := os.WriteFile(p, plain, 0o600); err != nil {
		return fmt.Errorf("write rclone conf: %w", err)
	}
	// Guarantee 0600 even if the file pre-existed with looser perms (WriteFile
	// only applies the mode on creation) — it holds cleartext cloud credentials.
	if err := os.Chmod(p, 0o600); err != nil {
		return fmt.Errorf("chmod rclone conf: %w", err)
	}
	return nil
}

// SetRcloneConf replaces the stored rclone config as a whole, as a settings
// restore or a recovery does. An empty conf clears it.
func (s *Service) SetRcloneConf(conf string) error {
	s.rcloneConfMu.Lock()
	defer s.rcloneConfMu.Unlock()
	return s.storeRcloneConf(conf)
}

// storeRcloneConf stores the rclone config sealed with APP_KEY and rewrites the
// 0600 file in /config that rclone reads; an empty conf clears both. The caller
// holds rcloneConfMu.
func (s *Service) storeRcloneConf(conf string) error {
	if breaksKitFence(conf) {
		return errors.New("an rclone config must not contain a line that starts with three backticks")
	}
	stored := ""
	if strings.TrimSpace(conf) != "" {
		enc, encErr := secret.Encrypt(s.cfg.AppKey, []byte(conf))
		if encErr != nil {
			return fmt.Errorf("encrypt rclone conf: %w", encErr)
		}
		stored = base64.StdEncoding.EncodeToString(enc)
	}
	if _, err := s.store.MutateSettings(func(settings *store.Settings) error {
		settings.RcloneConf = stored
		return nil
	}); err != nil {
		return err
	}
	s.restingSignIns.wake()
	return s.writeRcloneFile(stored)
}

// RcloneRemotes returns the configured rclone remote names (the [name] sections)
// for display — never the secrets themselves.
func (s *Service) RcloneRemotes() ([]string, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(settings.RcloneConf) == "" {
		return nil, nil
	}
	enc, err := base64.StdEncoding.DecodeString(settings.RcloneConf)
	if err != nil {
		return nil, err
	}
	plain, err := secret.Decrypt(s.cfg.AppKey, enc)
	if err != nil {
		return nil, err
	}
	return parseRcloneRemotes(string(plain)), nil
}

// RcloneSections returns the remotes of the stored rclone config, each with
// its type and the options that hold no secret. Which options do is rclone's
// own description of its backends, so while that cannot be read every value
// stays hidden.
func (s *Service) RcloneSections(ctx context.Context) ([]remotes.Section, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, err
	}
	conf, err := s.decodeRcloneConf(settings)
	if err != nil {
		return nil, err
	}
	backends, err := s.remotes().Backends(ctx)
	if err != nil {
		log.Printf("api: rclone does not describe its backends, so the options of its remotes stay hidden: %v", err)
	}
	return remotes.Redact(conf, backends), nil
}

// decodeRcloneConf returns the decrypted rclone config text stored in settings
// (an empty/blank rclone_conf yields "", no error). Unlike RcloneRemotes it keeps
// the full contents: the recovery kit needs the remote secrets.
func (s *Service) decodeRcloneConf(settings store.Settings) (string, error) {
	if strings.TrimSpace(settings.RcloneConf) == "" {
		return "", nil
	}
	enc, err := base64.StdEncoding.DecodeString(settings.RcloneConf)
	if err != nil {
		return "", err
	}
	plain, err := secret.Decrypt(s.cfg.AppKey, enc)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// parseRcloneRemotes extracts the [name] section headers from an rclone config.
func parseRcloneRemotes(conf string) []string {
	var out []string
	for _, line := range strings.Split(conf, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			if name := strings.TrimSpace(line[1 : len(line)-1]); name != "" {
				out = append(out, name)
			}
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Notifications
// ---------------------------------------------------------------------------

// NotifyConfig returns the decrypted notification config, empty when none is
// set. Its Unraid channels reach the host when it is Unraid and has SSH.
func (s *Service) NotifyConfig() (notify.Config, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return notify.Config{}, err
	}
	var c notify.Config
	plain, err := s.openNotifyConf(settings.NotifyConf)
	if err != nil {
		return c, err
	}
	if plain != nil {
		if err := json.Unmarshal(plain, &c); err != nil {
			return c, err
		}
	}
	if c.WantsUnraid() && s.unraidGate(true) {
		c = c.WithUnraid(unraidRunner{s.ssh})
	}
	// A TollRoll sends for BombVault even where BombVault has no channel of
	// its own.
	if h := s.notifyHub(); h != nil {
		c = c.WithHub(h)
	}
	return c, nil
}

// SetNotifyConfig encrypts and stores the notification config. A config that
// says nothing beyond the defaults clears it.
func (s *Service) SetNotifyConfig(c notify.Config) error {
	stored, err := s.sealNotifyConf(c)
	if err != nil {
		return err
	}
	_, err = s.store.MutateSettings(func(settings *store.Settings) error {
		settings.NotifyConf = stored
		return nil
	})
	return err
}

// ConvertNotifyChannels turns a notification config stored before channels
// into the channel form. It runs at every start and does nothing once the
// stored config has channels. The config it converted from stays in the store.
func (s *Service) ConvertNotifyChannels() error {
	settings, err := s.store.GetSettings()
	if err != nil {
		return err
	}
	plain, err := s.openNotifyConf(settings.NotifyConf)
	if err != nil || !notify.Legacy(plain) {
		return err
	}
	var c notify.Config
	if err := json.Unmarshal(plain, &c); err != nil {
		return fmt.Errorf("read the notification config: %w", err)
	}
	next, err := s.sealNotifyConf(c)
	if err != nil {
		return err
	}
	return s.store.ConvertNotifyConf(settings.NotifyConf, next, time.Now().Unix())
}

// openNotifyConf decrypts the stored notification config, nil for none.
func (s *Service) openNotifyConf(stored string) ([]byte, error) {
	if strings.TrimSpace(stored) == "" {
		return nil, nil
	}
	enc, err := base64.StdEncoding.DecodeString(stored)
	if err != nil {
		return nil, err
	}
	return secret.Decrypt(s.cfg.AppKey, enc)
}

func (s *Service) sealNotifyConf(c notify.Config) (string, error) {
	if c.IsDefault() {
		return "", nil
	}
	blob, err := json.Marshal(c)
	if err != nil {
		return "", fmt.Errorf("marshal notify conf: %w", err)
	}
	enc, err := secret.Encrypt(s.cfg.AppKey, blob)
	if err != nil {
		return "", fmt.Errorf("encrypt notify conf: %w", err)
	}
	return base64.StdEncoding.EncodeToString(enc), nil
}

// ---------------------------------------------------------------------------
// Cloud-backend credentials (S3 / restic-REST) for off-site repos
// ---------------------------------------------------------------------------

// CloudCreds holds the backend credentials restic reads from the environment for
// remote repositories. A saved sign-in carries them, sealed with the rest of
// settings.cloud_cred_sets. The two secret fields (S3Secret, RESTPassword) are
// write-only over the API.
type CloudCreds struct {
	S3KeyID      string `json:"s3KeyId"`
	S3Secret     string `json:"s3Secret"`
	S3Region     string `json:"s3Region"`
	RESTUser     string `json:"restUser"`
	RESTPassword string `json:"restPassword"`
	// S3StorageClass is the S3 storage class for restic writes to a native s3:
	// off-site backend (empty = the provider default). Unlike the credential
	// fields it is NOT a secret (a class name), so handleGetCloud returns it. It
	// is validated against restic.AllowedStorageClasses on save, so only a
	// restore-readable tier is ever stored/emitted.
	S3StorageClass string `json:"s3StorageClass"`
}

// cloudEnv renders the credentials into the env vars restic expects (only the set
// ones), so they reach the restic process via Mode.Env and never via argv/logs.
func cloudEnv(c CloudCreds) []string {
	var env []string
	add := func(k, v string) {
		if v != "" {
			env = append(env, k+"="+v)
		}
	}
	add("AWS_ACCESS_KEY_ID", c.S3KeyID)
	add("AWS_SECRET_ACCESS_KEY", c.S3Secret)
	add("AWS_DEFAULT_REGION", c.S3Region)
	add("RESTIC_REST_USERNAME", c.RESTUser)
	add("RESTIC_REST_PASSWORD", c.RESTPassword)
	return env
}

// decodeCloud returns the default sign-in, which everything that names no
// sign-in uses. A database the conversion at start has not reached yet still
// holds it as the shared blob, which stands in until then.
func (s *Service) decodeCloud(settings store.Settings) (CloudCreds, error) {
	sets, err := s.decodeCloudCredSets(settings)
	if err != nil {
		return CloudCreds{}, err
	}
	if i := defaultSetIndex(sets); i >= 0 {
		return sets[i].CloudCreds, nil
	}
	return s.decodeSharedBlob(settings.CloudConf)
}

// decodeSharedBlob opens a sealed CloudCreds as cloud_conf held them. A blank
// one is no sign-in.
func (s *Service) decodeSharedBlob(blob string) (CloudCreds, error) {
	var c CloudCreds
	if strings.TrimSpace(blob) == "" {
		return c, nil
	}
	enc, err := base64.StdEncoding.DecodeString(blob)
	if err != nil {
		return c, err
	}
	plain, err := secret.Decrypt(s.cfg.AppKey, enc)
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(plain, &c); err != nil {
		return c, err
	}
	return c, nil
}

// sealSharedBlob is decodeSharedBlob the other way round.
func (s *Service) sealSharedBlob(c CloudCreds) (string, error) {
	if c == (CloudCreds{}) {
		return "", nil
	}
	blob, err := json.Marshal(c)
	if err != nil {
		return "", fmt.Errorf("marshal sign-in: %w", err)
	}
	enc, err := secret.Encrypt(s.cfg.AppKey, blob)
	if err != nil {
		return "", fmt.Errorf("encrypt sign-in: %w", err)
	}
	return base64.StdEncoding.EncodeToString(enc), nil
}

// CloudConfig returns the default sign-in. Callers that serve it to the UI
// must blank the secret fields, as handleGetCloud does.
func (s *Service) CloudConfig() (CloudCreds, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return CloudCreds{}, err
	}
	return s.decodeCloud(settings)
}

// validCloudCreds normalizes the storage class and refuses a class that would
// break restic restore, and any value that spans lines.
func validCloudCreds(c *CloudCreds) error {
	c.S3StorageClass = strings.ToUpper(strings.TrimSpace(c.S3StorageClass))
	if c.S3StorageClass != "" && !restic.StorageClassAllowed(c.S3StorageClass) {
		return fmt.Errorf("unsupported S3 storage class %q (allowed: %s)", c.S3StorageClass, strings.Join(restic.AllowedStorageClasses, ", "))
	}
	if spansLines(c.RESTUser, c.RESTPassword, c.S3KeyID, c.S3Secret, c.S3Region) {
		return errors.New("a user name, a key or a password must be on one line")
	}
	return nil
}

// SetCloudCreds writes c into the default sign-in, or saves it as a new one
// called Default sign-in when there is none. A blank secret field keeps the
// stored secret, so the other fields can be edited without typing it again.
// A c with nothing set removes the default sign-in.
func (s *Service) SetCloudCreds(c CloudCreds) error {
	if err := validCloudCreds(&c); err != nil {
		return err
	}
	return s.writeDefaultSignIn(c, true)
}

// errDefaultInUse refuses to remove a default sign-in a storage location
// names.
var errDefaultInUse = errors.New("a storage location signs in with the default sign-in, so it stays")

// writeDefaultSignIn stores c as the default sign-in's keys. keep fills blank
// secrets from the stored ones.
func (s *Service) writeDefaultSignIn(c CloudCreds, keep bool) error {
	// Read before the mutation, which must not touch the store itself.
	inUse, err := s.store.CredsRefsInUse()
	if err != nil {
		return err
	}
	var refused error
	err = s.editCloudCredSets(func(sets []CloudCredSet) []CloudCredSet {
		i := defaultSetIndex(sets)
		if c == (CloudCreds{}) {
			if i < 0 {
				return sets
			}
			if inUse[sets[i].ID] {
				refused = errDefaultInUse
				return sets
			}
			return slices.Delete(sets, i, i+1)
		}
		if i < 0 {
			return append(sets, CloudCredSet{ID: newCredSetID(), Name: freeSetName(sets, defaultSignInName), Default: true, CloudCreds: c})
		}
		if keep {
			if c.S3Secret == "" {
				c.S3Secret = sets[i].S3Secret
			}
			if c.RESTPassword == "" {
				c.RESTPassword = sets[i].RESTPassword
			}
		}
		sets[i].CloudCreds = c
		return sets
	})
	return cmp.Or(err, refused)
}

// CloudCredSet is one saved sign-in, the S3 and restic REST keys a storage
// location picks with its CredsRef. It embeds CloudCreds, so cloudEnv and the
// storage-class check work on it as on any other sign-in.
type CloudCredSet struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// KeptFor is the id of the direct repository this set holds the values
	// of, from before a save changed them to ones that do not open it.
	KeptFor string `json:"keptFor,omitempty"`
	// Default marks the sign-in used wherever nothing names one: an address
	// typed in by hand and a recovery on a fresh install.
	Default bool `json:"default,omitempty"`
	CloudCreds
}

// defaultSignInName is what the sign-in made from the shared credentials is
// called.
const defaultSignInName = "Default sign-in"

func defaultSetIndex(sets []CloudCredSet) int {
	return slices.IndexFunc(sets, func(c CloudCredSet) bool { return c.Default })
}

// freeSetName is name, or name with a number when a set has it already.
func freeSetName(sets []CloudCredSet, name string) string {
	taken := func(n string) bool {
		return slices.ContainsFunc(sets, func(c CloudCredSet) bool { return strings.EqualFold(c.Name, n) })
	}
	out := name
	for i := 2; taken(out); i++ {
		out = fmt.Sprintf("%s %d", name, i)
	}
	return out
}

// decodeCloudCredSets decrypts the saved sign-ins from the given settings (an
// empty/blank cloud_cred_sets yields nil, no error).
func (s *Service) decodeCloudCredSets(settings store.Settings) ([]CloudCredSet, error) {
	if strings.TrimSpace(settings.CloudCredSets) == "" {
		return nil, nil
	}
	enc, err := base64.StdEncoding.DecodeString(settings.CloudCredSets)
	if err != nil {
		return nil, err
	}
	plain, err := secret.Decrypt(s.cfg.AppKey, enc)
	if err != nil {
		return nil, err
	}
	var sets []CloudCredSet
	if err := json.Unmarshal(plain, &sets); err != nil {
		return nil, err
	}
	return sets, nil
}

// CloudCredSets returns the saved sign-ins with every secret field blanked,
// for serving the list to the UI. Building a restic environment goes through
// decodeCloudFor instead.
func (s *Service) CloudCredSets() ([]CloudCredSet, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, err
	}
	sets, err := s.decodeCloudCredSets(settings)
	if err != nil {
		return nil, err
	}
	out := make([]CloudCredSet, len(sets))
	for i, set := range sets {
		out[i] = set
		out[i].S3Secret = ""
		out[i].RESTPassword = ""
	}
	return out, nil
}

// SetCloudCredSets replaces the whole list of saved sign-ins. Each set's
// secret fields follow the keep-prior-if-blank rule of SetCloudCreds, matched
// by ID, so the UI can rename a set or edit its other fields without typing
// the keys again. KeptFor is carried over the same way, since the Settings
// page never sends it.
//
// A list that marks no default keeps the stored one, and the stored default
// stays even when the list leaves it out: it goes only once another sign-in
// takes its place. A set with a blank Name or a duplicate ID is rejected, as
// both would make CredsRef ambiguous or the set unreachable from the UI, and
// so is a list that leaves out a set some row still names.
func (s *Service) SetCloudCredSets(sets []CloudCredSet) error {
	// The caller's slice is copied rather than normalized in place, because
	// the merged one carries real secrets.
	next := make([]CloudCredSet, len(sets))
	copy(next, sets)
	defaults := 0
	seen := make(map[string]bool, len(next))
	for i := range next {
		next[i].Name = strings.TrimSpace(next[i].Name)
		if next[i].Name == "" {
			return fmt.Errorf("credential set name must not be empty")
		}
		if next[i].ID == "" {
			return fmt.Errorf("credential set %q: missing id", next[i].Name)
		}
		if seen[next[i].ID] {
			return fmt.Errorf("duplicate credential set id %q", next[i].ID)
		}
		seen[next[i].ID] = true
		if next[i].Default {
			defaults++
		}
		if err := validCloudCreds(&next[i].CloudCreds); err != nil {
			return fmt.Errorf("credential set %q: %w", next[i].Name, err)
		}
	}
	if defaults > 1 {
		return errors.New("only one sign-in can be the default")
	}
	// Read before the mutation, which must not touch the store itself. Hidden
	// rows count too: a row whose set is gone signs in with the default
	// without a word.
	inUse, err := s.store.CredsRefsInUse()
	if err != nil {
		return err
	}
	var dropped *CloudCredSet
	err = s.editCloudCredSets(func(prev []CloudCredSet) []CloudCredSet {
		prevByID := make(map[string]CloudCredSet, len(prev))
		for _, p := range prev {
			prevByID[p.ID] = p
		}
		for i := range next {
			old, ok := prevByID[next[i].ID]
			if !ok {
				continue
			}
			if next[i].S3Secret == "" {
				next[i].S3Secret = old.S3Secret
			}
			if next[i].RESTPassword == "" {
				next[i].RESTPassword = old.RESTPassword
			}
			if next[i].KeptFor == "" {
				next[i].KeptFor = old.KeptFor
			}
		}
		if d := defaultSetIndex(prev); defaults == 0 && d >= 0 {
			if i := slices.IndexFunc(next, func(c CloudCredSet) bool { return c.ID == prev[d].ID }); i >= 0 {
				next[i].Default = true
			} else {
				next = append(next, prev[d])
			}
		}
		for _, p := range prev {
			if inUse[p.ID] && !slices.ContainsFunc(next, func(c CloudCredSet) bool { return c.ID == p.ID }) {
				dropped = &p
				return prev
			}
		}
		return next
	})
	if err == nil && dropped != nil {
		return s.signInStillUsed(*dropped)
	}
	return err
}

// signInStillUsed is the refusal for removing a saved sign-in a row still
// names, with the storage locations and pull sources that use it where the
// lists show them.
func (s *Service) signInStillUsed(set CloudCredSet) error {
	var names []string
	if users, err := s.signInUsers(""); err == nil {
		for _, u := range users[set.ID] {
			names = append(names, u.Name)
		}
	}
	if sources, err := s.store.ListPullSources(); err == nil {
		for _, ps := range sources {
			if strings.TrimSpace(ps.CredsRef) == set.ID {
				names = append(names, "pull source "+ps.Name)
			}
		}
	}
	if len(names) > 0 {
		return fmt.Errorf("%s still signs in with %s", strings.Join(names, ", "), set.Name)
	}
	if left, err := s.store.FormerOwnFoldersSignedInWith(set.ID); err == nil && len(left) > 0 {
		for i, repo := range left {
			left[i] = scrubRepoLocation(repo)
		}
		return fmt.Errorf("old backups at %s open with %s only, so it stays", strings.Join(left, ", "), set.Name)
	}
	return fmt.Errorf("%s is still in use, so it stays", set.Name)
}

func (s *Service) encodeCloudCredSets(sets []CloudCredSet) (string, error) {
	if len(sets) == 0 {
		return "", nil
	}
	blob, err := json.Marshal(sets)
	if err != nil {
		return "", fmt.Errorf("marshal cloud cred sets: %w", err)
	}
	enc, err := secret.Encrypt(s.cfg.AppKey, blob)
	if err != nil {
		return "", fmt.Errorf("encrypt cloud cred sets: %w", err)
	}
	return base64.StdEncoding.EncodeToString(enc), nil
}

// editCloudCredSets applies edit to the saved sign-ins, secrets included,
// inside one settings mutation. A shared blob that is still stored is folded
// in first, so no write leaves the default in two places. A list that comes
// back unchanged is not written, since encrypting it again would still change
// the row.
func (s *Service) editCloudCredSets(edit func([]CloudCredSet) []CloudCredSet) error {
	_, err := s.store.MutateSettings(func(settings *store.Settings) error {
		sets, err := s.decodeCloudCredSets(*settings)
		if err != nil {
			return fmt.Errorf("read the credential sets: %w", err)
		}
		folded := slices.Clone(sets)
		if settings.CloudConf != "" {
			shared, err := s.decodeSharedBlob(settings.CloudConf)
			if err != nil {
				return fmt.Errorf("read the shared sign-in: %w", err)
			}
			folded, _, _ = foldShared(folded, shared)
			settings.CloudConf = ""
		}
		next := edit(folded)
		if slices.Equal(next, sets) {
			return nil
		}
		enc, err := s.encodeCloudCredSets(next)
		if err != nil {
			return err
		}
		settings.CloudCredSets = enc
		return nil
	})
	return err
}

// decodeCloudFor resolves the credentials an off-site target should use: the
// default sign-in when credsRef is empty, or the saved sign-in it names. A
// credsRef that no longer resolves falls back to the default rather than
// failing the caller outright; restic then fails loudly on auth if that is
// wrong for the target's endpoint, which is a clearer signal than an opaque
// config error.
func (s *Service) decodeCloudFor(settings store.Settings, credsRef string) (CloudCreds, error) {
	if strings.TrimSpace(credsRef) == "" {
		return s.decodeCloud(settings)
	}
	c, err := s.savedSignIn(settings, credsRef)
	if !errors.Is(err, errUnknownSignIn) {
		return c, err
	}
	log.Printf("api: off-site target references unknown credential set %q, falling back to the default sign-in", credsRef)
	return s.decodeCloud(settings)
}

// savedSignIn returns the credentials of the saved sign-in id, or
// errUnknownSignIn without the default in its place.
func (s *Service) savedSignIn(settings store.Settings, id string) (CloudCreds, error) {
	sets, err := s.decodeCloudCredSets(settings)
	if err != nil {
		return CloudCreds{}, err
	}
	for _, set := range sets {
		if set.ID == id {
			return set.CloudCreds, nil
		}
	}
	return CloudCreds{}, errUnknownSignIn
}

// ---------------------------------------------------------------------------
// Encryption-key recovery kit (disaster recovery without a running BombVault)
// ---------------------------------------------------------------------------

// namedRepoItemNames lists the containers, VMs, folder sets and ZFS items
// pointed at one named repository (#204), as a single comma-separated line for
// the recovery kit. Built from the item lists rather than a new store query, and
// tolerant of a read failure: the location is the part that must not be lost,
// the inventory is the help.
func (s *Service) namedRepoItemNames(id string) string {
	var out []string
	if tgs, err := s.store.ListTargets(); err == nil {
		for _, t := range tgs {
			if strings.TrimSpace(t.Repo) == id {
				out = append(out, "container "+t.ContainerName)
			}
		}
	}
	if vms, err := s.store.ListVMTargets(); err == nil {
		for _, v := range vms {
			if strings.TrimSpace(v.Repo) == id {
				out = append(out, "VM "+v.Name)
			}
		}
	}
	if sets, err := s.store.ListFileSets(); err == nil {
		for _, f := range sets {
			if strings.TrimSpace(f.Repo) == id {
				out = append(out, "folder set "+f.Name)
			}
		}
	}
	if ds, err := s.store.ListZFSDatasets(); err == nil {
		for _, d := range ds {
			if strings.TrimSpace(d.Repo) == id {
				out = append(out, "ZFS dataset "+d.Dataset)
			}
		}
	}
	return strings.Join(out, ", ")
}

// recoveryRepo is one domain's resolved repo locations for the recovery kit.
type recoveryRepo struct {
	Domain  string
	Local   string
	Offsite string // "" when none configured
}

// savedSignInsInKit lists the saved sign-ins some repository names, with those
// repositories. The default is left out: the kit prints it on its own, and
// whatever names no sign-in uses it.
func (s *Service) savedSignInsInKit(settings store.Settings) []kitSignIn {
	sets, err := s.decodeCloudCredSets(settings)
	if err != nil {
		log.Printf("api: recovery kit: the saved sign-ins could not be read: %v", err)
		return nil
	}
	users, err := s.store.ReposBySignIn()
	if err != nil {
		log.Printf("api: recovery kit: the repositories of the saved sign-ins could not be read: %v", err)
		return nil
	}
	var out []kitSignIn
	for _, set := range sets {
		if repos := users[set.ID]; len(repos) > 0 && !set.Default {
			out = append(out, kitSignIn{name: set.Name, repos: repos, creds: set.CloudCreds})
		}
	}
	return out
}

// RecoveryKit builds the plain-text/markdown recovery document the authenticated
// owner downloads to survive a loss of BombVault itself. With encryption ON it
// contains the master APP_KEY and the SAME APP_KEY-derived restic repository
// password the engine uses (restickey.Derive), the per-domain repo locations, and
// step-by-step manual `restic restore` instructions that need no BombVault
// container. With encryption OFF the repos use `--insecure-no-password`, so the
// kit's value is mainly the repo locations + the instructions.
//
// The document contains the master key, so it must never be logged and must be
// stored offline by the user (the handler streams it as an attachment only to the
// session-authenticated owner).
func (s *Service) RecoveryKit() (string, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return "", fmt.Errorf("read settings: %w", err)
	}
	key, err := s.backupKey()
	if err != nil {
		return "", err
	}
	adopted := key != s.cfg.AppKey

	// Resolve each domain's local + off-site repo locations from the configured
	// settings (the same resolution the engine uses), so the kit names the real
	// places the data lives. A resolution failure for one domain leaves that line
	// blank rather than failing the whole kit.
	repos := make([]recoveryRepo, 0, 5)
	for _, d := range []string{"containers", "vms", "flash", "files", zfsDomain} {
		rr := recoveryRepo{Domain: d}
		if loc, rErr := s.repoFor(settings, d, "local"); rErr == nil {
			rr.Local = loc
		}
		if off := s.offsiteRepoFor(d, settings); off != "" {
			if loc, rErr := s.resolveRepo(off); rErr == nil {
				rr.Offsite = loc
			} else {
				rr.Offsite = off
			}
		}
		repos = append(repos, rr)
	}

	// Every value has a line of its own, so one that spans lines could add a
	// section or a key to what the kit says when it is read back. broken
	// names the section the first such value turned up in.
	var b strings.Builder
	section, broken := "", ""
	w := func(format string, a ...any) {
		if heading, ok := strings.CutPrefix(format, "## "); ok {
			section = strings.TrimSpace(heading)
		}
		for _, v := range a {
			if value, ok := v.(string); ok && broken == "" && spansLines(value) {
				broken = section
			}
		}
		fmt.Fprintf(&b, format, a...)
	}

	w("# BombVault encryption-key recovery kit\n\n")
	w("Generated: %s\n", time.Now().Format(time.RFC1123))
	w("Server: %s\n\n", instanceDisplayName(settings))
	w("> WARNING: this file is the master secret for your encrypted backups.\n")
	w("> It contains your APP_KEY and the derived restic repository password.\n")
	w("> Store it OFFLINE and securely (a password manager or printed copy in a safe).\n")
	w("> Anyone with this file can read and restore your backups.\n\n")

	w("## Encryption\n\n")
	if settings.EncryptionEnabled && adopted {
		w("Status: ENABLED\n\n")
		w("Backup key (taken over from the server these backups were first made on; a new\n")
		w("BombVault reads it from this kit):\n\n")
		w("    %s\n\n", key)
		w("restic repository password (derived from the backup key; use this with plain restic):\n\n")
		w("    %s\n\n", restickey.Derive(key))
	} else if settings.EncryptionEnabled {
		password := restickey.Derive(key)
		w("Status: ENABLED\n\n")
		w("APP_KEY (the master key — recreate the BombVault container with this exact value):\n\n")
		w("    %s\n\n", key)
		w("restic repository password (derived from APP_KEY; use this with plain restic):\n\n")
		w("    %s\n\n", password)
	} else {
		w("Status: DISABLED\n\n")
		w("The repositories have no password (restic --insecure-no-password), so the\n")
		w("repository locations and the restore steps in this kit are all you need to get\n")
		w("files back. BombVault still seals the definitions it recreates containers and\n")
		w("VMs from. To recreate those on another server you need the key below.\n\n")
		if adopted {
			w("Backup key (seals the container and VM definitions):\n\n")
		} else {
			w("APP_KEY (seals the container and VM definitions):\n\n")
		}
		w("    %s\n\n", key)
	}
	if adopted {
		w("APP_KEY of this server (it seals the settings inside the settings backup; a new\n")
		w("BombVault needs it only to bring those settings back):\n\n")
		w("    %s\n\n", s.cfg.AppKey)
	}

	w("## Repository locations\n\n")
	w("Paths are inside the BombVault container, under the host data mount (%s).\n", s.cfg.HostMountRoot)
	w("On the host they live under your backup share; remote backends (rclone:/s3:/rest:/sftp:) are used as shown.\n\n")
	// A repository written with a compression mode other than restic's default
	// says so, because plain restic writing to it later would fall back to the
	// default without anybody noticing.
	compressed := false
	kitCompression := func(stored string) string {
		c := storedCompression(stored)
		if c == "" {
			return ""
		}
		compressed = true
		return " (compression: " + string(c) + ")"
	}
	for _, rr := range repos {
		w("- %s (local): %s%s\n", rr.Domain, orNone(rr.Local), kitCompression(settings.CompressionFor(rr.Domain)))
		if rr.Offsite != "" {
			w("- %s (off-site): %s%s\n", rr.Domain, rr.Offsite, kitCompression(settings.CompressionFor(offsiteCompressionKey(rr.Domain))))
		}
	}
	w("\n")
	w("Each line above is a SEPARATE restic repository. Point restic (or a tool like\n")
	w("backrest) at the specific per-domain path — the parent folder that holds them is\n")
	w("NOT itself a repository, and the off-site repo only has snapshots once off-site\n")
	w("replication has actually run. Add each domain repo on its own.\n\n")

	// Named repositories (#204): the locations individual containers, VMs and
	// folder sets were pointed at instead of their domain's own. Without this
	// section they are the one thing in BombVault that a lost /config makes
	// UNFINDABLE: the data is sitting there intact, and nothing left on the box
	// says where "there" is. The domain repositories above are in settings the
	// user configured and can re-derive; a named repository's location existed
	// only in the database. Each line names the items that were pointed at it, so
	// the kit answers both "where is it" and "what is in there".
	if named, nErr := s.store.ListNamedRepos(); nErr == nil && len(named) > 0 {
		w("## Named repositories (per-item)\n\n")
		w("These repositories hold the backups of individual containers, VMs, folder\n")
		w("sets or ZFS datasets that were pointed at them instead of their domain\n")
		w("repository above. They are ordinary restic repositories and use the SAME\n")
		w("password as the rest.\n\n")
		for _, n := range named {
			loc := n.Repo
			if resolved, rErr := s.resolveRepo(n.Repo); rErr == nil {
				loc = resolved
			}
			w("- %s: %s%s\n", n.Name, loc, kitCompression(n.Compression))
			if items := s.namedRepoItemNames(n.ID); items != "" {
				w("  holds: %s\n", items)
			}
			if !n.Enabled {
				w("  (switched off at the time this kit was written)\n")
			}
		}
		w("\n")
	}

	// A destination's domain repositories exist only in the database, like a
	// named repository's location.
	if dests, dErr := s.store.ListDestinations(); dErr == nil && len(dests) > 0 {
		w("## Destinations\n\n")
		w("Each domain that copies to a destination has its own restic repository under\n")
		w("it, with the SAME password as the rest. The sign-ins that reach them are in the\n")
		w("sections Repository credentials and Saved sign-ins below.\n\n")
		for _, d := range dests {
			w("- %s: %s\n", d.Name, d.Repo)
			derived, _ := s.store.DestinationTargets(d.ID)
			for _, t := range derived {
				w("  %s: %s\n", t.Domain, t.Repo)
			}
		}
		w("\n")
	}

	s.sharedKitSection(w, settings, key)
	s.nodesKitSection(w)

	// BombVault's own settings backup (the "config" self-backup domain). This repo is
	// the single bootstrap seed a rebuilt box needs: restore it FIRST to bring
	// BombVault's own configuration back, then the data domains above follow. It uses
	// the SAME APP_KEY-derived restic password already documented above, so no new
	// secret appears here. A resolution failure leaves the local line blank rather
	// than failing the kit; the off-site line prints only when one is configured.
	w("## BombVault settings backup (config domain)\n\n")
	w("This repository holds BombVault's OWN settings. On a rebuilt box, restore it\n")
	w("FIRST to bring BombVault's configuration back, then use the data repositories\n")
	w("above. It is the one location to write down so a fresh install can find itself.\n\n")
	configLocal := ""
	if loc, cErr := s.configRepoPath(settings); cErr == nil {
		configLocal = loc
	}
	w("- config (local): %s%s\n", orNone(configLocal), kitCompression(settings.CompressionFor("config")))
	if off := cmp.Or(s.offsiteRepoFor("config", settings), settings.ConfigOffsite); off != "" {
		w("- config (off-site): %s%s\n", off, kitCompression(settings.CompressionFor(offsiteCompressionKey("config"))))
	}
	w("\n")
	if compressed {
		w("A repository marked with a compression mode is written with restic's\n")
		w("--compression option. Pass the same mode whenever you write to it with restic\n")
		w("yourself, for example `restic -r <repo> --compression max backup <path>`.\n")
		w("Reading and restoring need nothing extra.\n\n")
	}
	if mcpShipped {
		w("Restoring this backup revokes every MCP key and every OAuth sign-in; create\n")
		w("new keys and let cloud assistants sign in again under\n")
		w("Settings, Integrations, MCP server afterwards.\n\n")
	}

	// Off-site/cloud credentials — the stored rest-server / S3 keys and rclone
	// config a user needs to reach a remote repository after losing BombVault.
	// These are secrets too, covered by the master-secret WARNING above; like the
	// APP_KEY they go ONLY into this downloaded kit and are never logged. Only the
	// fields that are actually set are printed (mirrors cloudEnv), so the section
	// never shows an empty label.
	creds, _ := s.decodeCloud(settings)
	rcloneConf, _ := s.currentRcloneConf()
	hasREST := creds.RESTUser != "" || creds.RESTPassword != ""
	hasS3 := creds.S3KeyID != "" || creds.S3Secret != "" || creds.S3Region != ""
	hasRclone := strings.TrimSpace(rcloneConf) != ""
	saved := s.savedSignInsInKit(settings)

	w("## Repository credentials\n\n")
	switch {
	case !hasREST && !hasS3 && !hasRclone && len(saved) == 0:
		w("No off-site/cloud credentials are stored in BombVault.\n\n")
	case !hasREST && !hasS3 && !hasRclone:
		w("There is no default sign-in. The storage locations sign in with the ones under\n")
		w("Saved sign-ins below.\n\n")
	default:
		w("These are the stored off-site backend credentials — the same secrets restic\n")
		w("reads from its environment (or the rclone config) to reach a remote repository.\n")
		w("They are as sensitive as the APP_KEY above; keep them just as safe.\n\n")

		if hasREST {
			w("rest-server (restic REST backend) — restic reads these from the environment:\n\n")
			if creds.RESTUser != "" {
				w("    RESTIC_REST_USERNAME=%s\n", creds.RESTUser)
			}
			if creds.RESTPassword != "" {
				w("    RESTIC_REST_PASSWORD=%s\n", creds.RESTPassword)
			}
			w("\n")
			w("Export these before running restic against a rest: repository. They can also\n")
			w("live inside the URL, e.g. rest:https://user:pass@host:8000/path.\n\n")
		}

		if hasS3 {
			w("S3-compatible backend — restic reads these from the environment:\n\n")
			if creds.S3KeyID != "" {
				w("    AWS_ACCESS_KEY_ID=%s\n", creds.S3KeyID)
			}
			if creds.S3Secret != "" {
				w("    AWS_SECRET_ACCESS_KEY=%s\n", creds.S3Secret)
			}
			if creds.S3Region != "" {
				w("    AWS_DEFAULT_REGION=%s\n", creds.S3Region)
			}
			w("\n")
			w("Export these before running restic against an s3: repository.\n\n")
		}

		if hasRclone {
			w("rclone config — holds each remote's own secrets. Save it verbatim as\n")
			w("~/.config/rclone/rclone.conf, then use the repo as rclone:<remote>:<path>:\n\n")
			if breaksKitFence(rcloneConf) && broken == "" {
				broken = section
			}
			b.WriteString(kitFence + "\n" + strings.TrimRight(rcloneConf, "\n") + "\n" + kitFence + "\n\n")
		}
	}

	if len(saved) > 0 {
		w("## " + kitSignInsSection + "\n\n")
		w("Each sign-in below opens the repositories listed under its name. A new BombVault\n")
		w("reads them from this kit, and restic takes them from the environment. They are as\n")
		w("sensitive as the APP_KEY above; keep them just as safe.\n\n")
		for _, in := range saved {
			w("### %s\n\n", in.name)
			for _, repo := range in.repos {
				w("- %s\n", repo)
			}
			w("\n")
			for _, kv := range cloudEnv(in.creds) {
				w("    %s\n", kv)
			}
			w("\n")
		}
	}

	w("## Manual restore without BombVault\n\n")
	w("You can restore directly with the restic CLI, no BombVault container required.\n\n")
	w("1. Install restic (https://restic.net) on any machine that can reach the repository.\n")
	if settings.EncryptionEnabled {
		w("2. Set the repository password from this kit:\n\n")
		w("       export RESTIC_PASSWORD='%s'\n\n", restickey.Derive(key))
	} else {
		w("2. The repositories have no password — pass --insecure-no-password to every\n")
		w("   restic command below (e.g. `restic -r <repo> --insecure-no-password snapshots`).\n\n")
	}
	hosts := kitHostFlags(key)
	w("3. List this server's snapshots in a repository (use a path or remote from the\n")
	w("   list above). This server writes its backups under the restic host %s.\n", restickey.Host(key))
	w("   Those it made before it had a host of its own carry %s. Naming both\n", restic.LegacyHost)
	w("   leaves out the backups of any other server that writes to the repository:\n\n")
	w("       restic -r <repo> snapshots %s\n\n", hosts)
	w("4. Restore a snapshot into a target directory (`restic restore`):\n\n")
	w("       restic -r <repo> restore <snapshot-id> --target <restore-dir>\n\n")
	w("   Pick the snapshot with care. Since restic 0.17, `restic snapshots` shows each\n")
	w("   snapshot's size. After data loss the newest snapshot can be the emptied one,\n")
	w("   so do not restore a snapshot that is far smaller than the ones before it.\n")
	w("   After ransomware it can be the encrypted one at the usual size. If BombVault\n")
	w("   still runs, check its Anomalies page first: it names the last good backup.\n\n")
	w("Notes:\n")
	w("- For a LOCAL repo, point <repo> at the backup folder on disk (the path above is the\n")
	w("  container view; on the host it is your backup share, e.g. /mnt/user/<...>).\n")
	w("- For an rclone remote, configure rclone (~/.config/rclone/rclone.conf) and use the\n")
	w("  repo verbatim, e.g. `restic -r rclone:remote:bucket/path snapshots`.\n")
	w("- For an S3/B2/REST/SFTP remote, export the backend credentials restic expects\n")
	w("  (AWS_ACCESS_KEY_ID / AWS_SECRET_ACCESS_KEY for S3, RESTIC_REST_USERNAME /\n")
	w("  RESTIC_REST_PASSWORD for a REST server) and use the repo verbatim.\n")

	zfsSection, oneLine := s.zfsKitSection(settings, hosts)
	if !oneLine && broken == "" {
		broken = "ZFS datasets"
	}
	if broken != "" {
		return "", fmt.Errorf("%w (section %q)", errKitLineBreak, broken)
	}
	b.WriteString(zfsSection)
	b.WriteString(strings.ReplaceAll(dbDumpKitSection, kitHosts, hosts))

	return b.String(), nil
}

// kitHosts stands in the kit's restic commands for the --host flags of
// kitHostFlags.
const kitHosts = "{hosts}"

// kitHostFlags selects the snapshots this server wrote under the backup key: its
// own host and the legacy one.
func kitHostFlags(key string) string {
	return "--host " + restickey.Host(key) + " --host " + restic.LegacyHost
}

// dbDumpKitSection explains how to get a database dump back with restic and the
// database's own client. It is written to be pasted into a terminal, so it uses
// plain quotes and no typographic dashes.
const dbDumpKitSection = `
## Database dumps without BombVault

Recognised database containers are dumped before each backup into the containers
repository as snapshots of their own, tagged dbdump:<container>. Each holds one
file, /dbdump/<container>.sql.

1. List the dumps of one container (the tags dbversion:<version> and
   dbname:<database> show the server version and the databases each dump holds):

       restic -r <repo> snapshots {hosts} --tag dbdump:<container>

2. Write the newest dump to a file (or replace "latest" with a snapshot id). A
   complete file ends with "-- PostgreSQL database cluster dump complete" or
   "-- Dump completed":

       restic -r <repo> dump {hosts} --tag dbdump:<container> latest /dbdump/<container>.sql > <container>.sql

   After data loss the newest dump can be the one taken of an emptied
   database. The list from step 1 shows each dump's size; skip one that is far
   smaller than those before it. If BombVault still runs, its Anomalies page
   names the last good dump.

3. Create the database container again with an empty data folder and the same or
   a newer version (PostgreSQL), or the same major version (MySQL, MariaDB). Let
   it start once so it initialises. The host has no database client; run the
   import through the container, with the container's own variables:

       PostgreSQL:
         docker exec -i <container> sh -c 'exec psql -X -U "${POSTGRES_USER:-postgres}" -d postgres' < <container>.sql
       MariaDB:
         docker exec -i <container> sh -c 'exec mariadb -uroot -p"$MARIADB_ROOT_PASSWORD"' < <container>.sql
       MySQL (and MariaDB images before 11):
         docker exec -i <container> sh -c 'exec mysql -uroot -p"$MYSQL_ROOT_PASSWORD"' < <container>.sql

   A dump taken with an app user instead of root (it holds one database) is
   imported the same way with that user and its password variable.

4. Only one database out of a full dump:

       MySQL/MariaDB: add --one-database <name> to the client command above; the
         client then skips every statement for other databases.
       PostgreSQL: the dump has one section per database, each starting with a
         line "\connect <name>". Copy the section for your database into its own
         file and import that file with -d <name> after creating the database.

Notes:
- A dump is never loaded back automatically. Restoring a container restores its
  files, which are newer than the dump when they were saved with the container
  stopped. Use a dump when those files cannot be used. BombVault's "Import into
  a fresh database" does step 3 for you and keeps the old data folder.
- PostgreSQL: "role ... already exists" for the user the container created is
  expected and harmless. Other errors are real.
- MySQL/MariaDB: a full (root) dump contains the mysql system database, users
  and their password hashes; importing it replaces the new server's users,
  including root's password, with the ones from the dump.
- A PostgreSQL dump from a server with the 2025 security update starts with
  \restrict; import it with a psql of the same or a newer patch release.
- The file contains every table and the password hashes of the database users.
  Keep it private.
`

// orNone returns s, or "(not resolved)" when s is empty, so a blank repo line in
// the recovery kit reads clearly instead of trailing off.
func orNone(s string) string {
	if s == "" {
		return "(not resolved)"
	}
	return s
}

// singletonItemName is the label of a domain that has no per-item name, and
// empty for one that has. Without it a "%s %q" label renders an empty quote
// (`config ""`), and the same item would be called different things depending
// on which message names it.
func singletonItemName(domain string) string {
	switch domain {
	case "flash":
		return "Unraid flash"
	case "config":
		return "BombVault configuration"
	}
	return ""
}

// notifyBackup sends a best-effort notification for a completed backup. It reads
// the stored config each call (cheap; backups are infrequent). With notifications
// off only a health check hears of it. cancelKey is the key the backup registered its cancel
// under, empty for a failure before it could be cancelled.
func (s *Service) notifyBackup(ctx context.Context, domain, name, cancelKey string, ok bool, sum backup.Summary, backupErr error) {
	stalled, isStall := stalledReason(ctx, scrubError(backupErr))
	// A cancelled or stalled run is reported on the context that just ended.
	ctx = context.WithoutCancel(ctx)
	c, err := s.NotifyConfig()
	if err != nil {
		return
	}
	target := singletonItemName(domain)
	if target == "" {
		target = fmt.Sprintf("%s %q", domain, name)
	}
	// A cancel is what somebody asked for, so like the run row it is no
	// failure, and only those who hear about every backup hear about it.
	// Healthchecks still gets the end of the run it saw start, since a start
	// left open turns the check red once its grace time is up.
	// A shutdown is labelled the same way, first, as runsAdapter.Finish does.
	interrupted := !ok && s.IsShuttingDown()
	cancelled := !ok && !interrupted && !isStall && s.backupWasCancelled(cancelKey)
	var msg string
	incomplete := ok && sum.SawLess()
	switch {
	case incomplete:
		left := strings.Join(s.sawLessNotes(sum), "; ")
		msg = fmt.Sprintf("Backup of %s finished (snapshot %s, %s), but: %s. Older backups were kept.",
			target, shortID(sum.SnapshotID), humanBytes(sum.Bytes), left)
		if sum.SnapshotID == "" {
			msg = fmt.Sprintf("Backup of %s was skipped: %s. Older backups were kept.", target, left)
		}
		// In summary mode this message is folded away, and the round counts
		// the item as a success, so the summary has to name it.
		if tally := roundTallyFrom(ctx); tally != nil && c.ScheduledSummary && notify.MessagesSuppressed(ctx) {
			tally.addIncomplete(fmt.Sprintf("- %s: %s", target, left))
		}
	case ok:
		msg = fmt.Sprintf("Backup of %s succeeded (snapshot %s, %s).", target, shortID(sum.SnapshotID), humanBytes(sum.Bytes))
	case interrupted:
		msg = fmt.Sprintf("Backup of %s was stopped because BombVault shut down.", target)
	case cancelled:
		msg = fmt.Sprintf("Backup of %s was cancelled.", target)
	case isStall:
		msg = fmt.Sprintf("Backup of %s FAILED: %s", target, stalled)
	default:
		msg = fmt.Sprintf("Backup of %s FAILED: %s", target, scrubError(backupErr))
	}
	if o := runOriginFromContext(ctx); o.Via != "" {
		msg += " " + s.originSentence(o)
	}
	title := "BombVault: backup OK"
	switch {
	case incomplete:
		title = "BombVault: backup incomplete"
	case interrupted:
		title = "BombVault: backup interrupted"
	case cancelled:
		title = "BombVault: backup cancelled"
	case !ok:
		title = "BombVault: backup FAILED"
	}
	ev := notify.Event{Title: title, Message: msg, OK: ok || cancelled || interrupted, ItemResult: true, Warning: incomplete, Key: domain + ":" + target}
	if ev.OK {
		ev.CheckHeld = s.healthcheckHold(c, domain)
	}
	notify.Send(ctx, c, domain, ev)
}

// originSentence names what started a backup for the notification about it. A
// key or token the store cannot name still gets the sentence: what the reader
// needs is that the backup came from neither the schedule nor the web
// interface.
func (s *Service) originSentence(o RunOrigin) string {
	if o.Via == viaMQTT {
		return "Started from Home Assistant."
	}
	channel, noun := "MCP", "key"
	if o.Via == viaAPI {
		channel, noun = "the API", "token"
	}
	key, err := s.store.GetMCPKey(o.KeyID)
	if err != nil || key.Label == "" {
		return "Started through " + channel + "."
	}
	return fmt.Sprintf("Started through %s with the %s %q.", channel, noun, key.Label)
}

// statusSkipped marks a run BombVault intentionally did NOT perform because the
// target's container no longer exists on the host (#57). runs.status is free-text,
// so this needs no schema migration (cf. the orchestrator's "cancelled" status).
const statusSkipped = "skipped"

// recordAndNotifyContainerSkip handles a scheduled target whose container is gone
// (#57): it records a "skipped" run so the dashboard reflects it — and agrees with
// the green aggregate Healthchecks ping instead of showing nothing — and warns the
// user, debounced to the FIRST miss so a permanently-removed container doesn't spam
// a notification every night. The warning never pings Healthchecks (a skip is not a
// backup failure), so it can never turn a green monitor red.
func (s *Service) recordAndNotifyContainerSkip(ctx context.Context, name string) {
	tg, err := s.store.GetTargetByContainer(name)
	if err != nil {
		log.Printf("api: Backup: skip %q: load target: %v", name, err) //nolint:gosec // G706: name is %q-quoted
		return
	}
	// Debounce: warn only when the previous run for this target wasn't already a skip.
	firstMiss := true
	if last, lErr := s.store.LastRunForTarget(tg.ID); lErr == nil && last != nil && last.Status == statusSkipped {
		firstMiss = false
	}
	// Always record the skip so Run History shows it every run (a cheap, honest audit
	// trail) rather than the removed target silently vanishing from the dashboard.
	if runID, sErr := s.startRun(ctx, tg.ID, "backup"); sErr != nil {
		log.Printf("api: Backup: skip %q: start skipped run: %v", name, sErr) //nolint:gosec // G706: name is %q-quoted
	} else if fErr := s.store.FinishRun(runID, statusSkipped, "", 0, store.ReasonContainerGone); fErr != nil {
		log.Printf("api: Backup: skip %q: finish skipped run: %v", name, fErr) //nolint:gosec // G706: name is %q-quoted
	}
	if !firstMiss {
		return
	}
	c, err := s.NotifyConfig()
	// Honour the notify policy on BOTH channels (message + Unraid): when muted
	// the skipped run row and the dashboard chip already surface it,
	// so no push should fire — otherwise a benign skip would be noisier than a real
	// backup failure (which notifyBackup stays silent about under the same policy).
	if err != nil || !c.Active() {
		return
	}
	// #111: the old wording ("…is still a scheduled backup target. It was skipped…")
	// read as "BombVault is still trying to back it up". Say the opposite loudly:
	// nothing is backed up anymore, the existing backups stay restorable, and how
	// to stop the reminder.
	msg := fmt.Sprintf("Container %q was removed from this host. BombVault is not backing it up anymore; the scheduled backup now skips it. Its existing backups are kept and remain restorable. To stop this reminder, exclude the container from the backup schedule or delete its backups in BombVault.", name)
	// Suppress the per-call Healthchecks ping unconditionally: a skip must never flip
	// the monitor to fail, and the scheduled run's aggregate ping already speaks for
	// the domain. Base the ctx on Background (not the scheduled ctx) so the message is
	// NOT swept up by scheduled-summary suppression — a "target no longer exists"
	// warning must reach the user even in summary mode (like the update notice).
	notify.Send(notify.WithHealthchecksSuppressed(context.Background()), c, "containers",
		notify.Event{Title: "BombVault: backup target skipped", Message: msg})
}

// recordPreflightFailure records a failed backup run for an entry that failed
// before the orchestrator could take over run bookkeeping, at one of the
// pre-flight early returns (settings, repo path, EnsureRepo, inspect, upsert).
// Without it a domain-wide fault that trips those for every entry leaves no red
// anywhere (#64), and the card that started a single backup waits for a run that
// never comes (#251). Best-effort: a bookkeeping error is logged, never returned,
// since the caller is already returning the real one. An entry with no target row
// yet has nothing to key a run to, so there the reason is only logged, and the
// scheduled summary still names it from the returned error.
func (s *Service) recordPreflightFailure(ctx context.Context, kind, name, targetID string, cause error) {
	if targetID == "" {
		log.Printf("api: %s: %q failed before a run could be recorded (no target row yet): %v", kind, name, cause) //nolint:gosec // G706: kind is a fixed literal, name is %q-quoted
		return
	}
	runID, err := s.startRun(ctx, targetID, "backup")
	if err != nil {
		log.Printf("api: %s: %q: start failed run: %v", kind, name, err) //nolint:gosec // G706: see above
		return
	}
	if err := s.store.FinishRun(runID, "failed", "", 0, truncateRunErr(cause)); err != nil {
		log.Printf("api: %s: %q: finish failed run: %v", kind, name, err) //nolint:gosec // G706: see above
	}
}

// failSingletonPreflight records and sends a flash or config backup that failed
// before its run started. Their schedules keep no aggregate result, so without
// the message a backup that cannot reach its repository fails every night
// unseen.
func (s *Service) failSingletonPreflight(ctx context.Context, domain, targetID string, cause error) {
	s.recordPreflightFailure(ctx, "Backup "+domain, domain, targetID, cause)
	s.notifyBackup(ctx, domain, "", domain, false, backup.Summary{}, cause)
}

// notifyBackupStart pings the Healthchecks /start endpoint at the beginning of a
// backup (best-effort; never affects the backup). The message channels have no
// "start" concept, so this is Healthchecks-only.
func (s *Service) notifyBackupStart(ctx context.Context, domain string) {
	c, err := s.NotifyConfig()
	if err != nil {
		return
	}
	notify.SendStart(ctx, c, domain)
}

// ScheduledHealthchecksStart pings the domain's Healthchecks check /start once at the
// beginning of a SCHEDULED per-domain run (containers/VMs). The scheduler runs each
// item with its own per-item /start suppressed (see main.go), so this single ping
// represents the whole domain job instead of one ping per container/VM (#49). It is
// best-effort and a no-op when the domain has no check configured or notifications are
// off. domain is the scheduler's spelling ("containers"|"vms"); notify normalises it.
func (s *Service) ScheduledHealthchecksStart(ctx context.Context, domain string) {
	c, err := s.NotifyConfig()
	if err != nil {
		return
	}
	notify.PingDomainStart(ctx, c, domain)
}

// ScheduledHealthchecksResult pings the domain's Healthchecks check once at the end of
// a SCHEDULED per-domain run: success when every item succeeded (failed == 0), else
// /fail with a short aggregate summary ("N of M items failed"). It is the aggregate
// counterpart to the per-item success/fail ping, which the run suppresses, so the check
// reflects the whole domain job (#49). Best-effort; a no-op when the domain has no
// check configured or notifications are off.
func (s *Service) ScheduledHealthchecksResult(ctx context.Context, domain string, attempted, failed int) {
	c, err := s.NotifyConfig()
	if err != nil {
		return
	}
	ok := failed == 0
	var summary string
	if ok {
		summary = fmt.Sprintf("%d of %d items succeeded", attempted, attempted)
		if held := s.healthcheckHold(c, domain); held != "" {
			ok, summary = false, summary+". "+held
		}
	} else {
		summary = fmt.Sprintf("%d of %d items failed", failed, attempted)
	}
	notify.PingDomainResult(ctx, c, domain, ok, summary)
}

// ScheduledNotifyResult sends one message per scheduled per-domain run in place
// of one per item, the counterpart to ScheduledHealthchecksResult. It does
// nothing unless ScheduledSummary is on, and a channel on failure leaves out a
// run without failures. domain is the scheduler's spelling ("containers",
// "vms"), and failures names each item that broke and why, so the message says
// what to fix.
func (s *Service) ScheduledNotifyResult(ctx context.Context, domain string, attempted, failed int, failures []schedule.ItemFailure) {
	c, err := s.NotifyConfig()
	if err != nil || !c.ScheduledSummary || attempted == 0 || !c.Active() {
		return
	}
	ok := failed == 0
	// "no failures" rather than "all succeeded": attempted counts every scheduled item
	// including any that were SKIPPED because their container is gone (#57) — a skip is
	// not a failure, but it isn't a success either, so don't overstate it. The skipped
	// target still gets its own per-item warning (recordAndNotifyContainerSkip).
	var summary string
	if ok {
		summary = fmt.Sprintf("Scheduled %s backup: %d items, no failures.", domain, attempted)
	} else {
		summary = fmt.Sprintf("Scheduled %s backup: %d of %d items failed.\n%s",
			domain, failed, attempted, formatItemFailures(failures))
	}
	// A dump fails without failing the backup around it, and a backup that
	// could not read some files still succeeds, so the round's balance says
	// nothing about them and the summary has to name them separately.
	if tally := roundTallyFrom(ctx); tally != nil {
		if line := tally.take(); line != "" {
			summary += "\n" + line
			ok = false
		}
	}
	// Reuse Send for the message channels with the Healthchecks ping suppressed
	// (ScheduledHealthchecksResult already sent the one aggregate HC ping). The summary
	// ctx carries no message-suppress flag, so Send delivers it, and a channel on
	// failure still leaves out an all-success summary.
	notify.Send(notify.WithHealthchecksSuppressed(ctx), c, domain,
		notify.Event{Title: "BombVault: scheduled " + domain + " backup", Message: summary, OK: ok})
}

// maxListedFailures caps how many failed items the scheduled summary enumerates
// individually before collapsing the rest into a "+N more" tail, so a night where
// 35 of 45 containers failed (the #64 report) stays readable in a chat/email.
const maxListedFailures = 10

// formatItemFailures renders a scheduled run's per-item failures as "- name: reason"
// lines for the summary notification, capping the list at maxListedFailures with a
// "+N more" tail (#64). Each reason is scrubbed of absolute host paths — the same
// treatment the per-item notifyBackup gives its error text — so the aggregated
// summary leaks nothing the suppressed per-item messages would not have.
func formatItemFailures(failures []schedule.ItemFailure) string {
	lines := make([]string, 0, len(failures))
	for i, f := range failures {
		if i == maxListedFailures {
			lines = append(lines, fmt.Sprintf("+%d more", len(failures)-maxListedFailures))
			break
		}
		lines = append(lines, fmt.Sprintf("- %s: %s", f.Name, scrubError(f.Err)))
	}
	return strings.Join(lines, "\n")
}

// unraidRunner runs Unraid's notify script on the host over SSH.
type unraidRunner struct{ ssh HostSSH }

func (r unraidRunner) Run(ctx context.Context, name string, args ...string) error {
	_, err := r.ssh.Run(ctx, append([]string{name}, args...)...)
	return err
}

// errUnraidNoSSH refuses an Unraid test without the host SSH connection the
// notification is sent through.
var errUnraidNoSSH = errors.New("no SSH connection for Unraid notifications (set it up in Settings, Integrations, Host SSH)")

// The codes of a refused Unraid test, next to the kit's result codes.
const (
	codeUnraidPlatform = "unraid-platform"
	codeUnraidSSH      = "unraid-ssh"
)

// TestNotify sends a test through one channel, saved or not, so the card's
// Test button reports what really happened. An Unraid channel is refused on a
// host that is not Unraid or has no SSH connection, since the attempt could
// only fail on the far end.
func (s *Service) TestNotify(ctx context.Context, ch kitnotify.Channel) kitnotify.Result {
	var runner kitnotify.Runner
	if ch.Kind == kitnotify.KindUnraid {
		switch {
		case s.platformFn().Kind() != platform.KindUnraid:
			return kitnotify.Result{Channel: ch.ID, Kind: ch.Kind, Code: codeUnraidPlatform,
				Err: fmt.Errorf("unraid: %w", s.unraidPlatformMismatchError("the Unraid notification channel"))}
		case s.ssh == nil:
			return kitnotify.Result{Channel: ch.ID, Kind: ch.Kind, Code: codeUnraidSSH, Err: errUnraidNoSSH}
		}
		runner = unraidRunner{s.ssh}
	}
	return notify.Test(ctx, ch, runner)
}

// shortID truncates a restic snapshot id to its short (8-char) form.
func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// humanBytes formats a byte count as a compact human-readable size.
func humanBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(b)/float64(div), "KMGTPE"[exp])
}
