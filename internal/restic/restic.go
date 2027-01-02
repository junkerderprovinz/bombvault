// Package restic provides argv builders and execution helpers for the restic
// backup CLI.  All operations run restic as an external process; no cgo or
// native bindings are used.
package restic

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
	"github.com/junkerderprovinz/bombvault/internal/progress"
	"github.com/junkerderprovinz/bombvault/internal/redact"
	"sync/atomic"
)

// remoteSchemes are the location prefixes of restic's remote backends. rclone
// covers the cloud backends (B2/S3/Drive/…); the others are native. A local
// repo is a plain filesystem path with no scheme.
var remoteSchemes = []string{"rclone", "sftp", "rest", "s3", "b2", "azure", "gs", "swift"}

var remoteRepoRe = regexp.MustCompile(`^(` + strings.Join(remoteSchemes, "|") + `):`)

// RemoteSchemes lists the prefixes IsRemoteRepo recognizes, for callers that
// have to ask the question somewhere else than in Go, such as in SQL.
func RemoteSchemes() []string { return slices.Clone(remoteSchemes) }

// IsRemoteRepo reports whether loc is a restic remote-backend location (not a
// local filesystem path). Used to skip path-containment resolution and to inject
// the rclone config.
func IsRemoteRepo(loc string) bool { return remoteRepoRe.MatchString(loc) }

// schemeLikeRe matches a leading "word:" scheme. Used to spot a repo location
// that looks like a remote backend but lacks a recognized prefix — e.g. a user
// typing "BackBlaze:bucket" (an rclone remote name) instead of the required
// "rclone:BackBlaze:bucket".
var schemeLikeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)

// LooksLikeUnprefixedRemote reports whether loc has a scheme-like "word:" prefix
// but is NOT a recognized restic remote — the common mistake of omitting the
// rclone:/s3:/… prefix, which would otherwise be silently treated as a local
// path named after the string.
func LooksLikeUnprefixedRemote(loc string) bool {
	return !remoteRepoRe.MatchString(loc) && schemeLikeRe.MatchString(loc)
}

// Mode describes how the restic repository is secured.
type Mode struct {
	// Encrypted, when true, means the repo uses a password passed via the
	// RESTIC_PASSWORD environment variable (never in argv).
	Encrypted bool
	// Password is the restic repository password.  Only used when Encrypted is
	// true.  Must never appear in argv.
	Password string
	// Env is extra environment passed to the restic process ("KEY=VALUE"), used
	// for backend credentials (S3 AWS_*, REST RESTIC_REST_*). Never in argv.
	Env []string
	// NoLock, when true, adds --no-lock to the restore, ls, dump and check
	// builders below, so a read never writes a lock file into the repository.
	// A copy reads it from From instead, for its source. It is set only for
	// a foreign read-only session (open another instance's repo without
	// mutating it, #61); the settings-driven backup/restore paths leave it
	// false and lock normally, since a local restore coordinating with a
	// concurrent backup/prune is a real, intentional use of the lock. Cat
	// config is always lock-free regardless of this flag (CatConfigArgs
	// hard-codes --no-lock, see its own doc comment, #138), same as snapshot
	// listings (SnapshotsArgs), stats (StatsArgs) and diff (DiffArgs).
	NoLock bool
	// NoAmbientCreds, when true, withholds every credential this instance holds
	// AMBIENTLY — currently RCLONE_CONFIG — from the run, so only what the caller
	// put in Env reaches restic. Set for a foreign read-only session against a
	// remote repository (#185): the location comes from the user, and the whole
	// point of making them supply that repository's own credentials is that this
	// instance lends none of its own. RCLONE_CONFIG is exactly such lending —
	// rclone reads its stored remotes from that file and ignores Env entirely, so
	// without this flag a `rclone:` foreign location would authenticate to a
	// caller-chosen endpoint using OUR remotes' secrets. Local repos and the
	// settings-driven backup/restore paths leave it false and keep the config.
	NoAmbientCreds bool
	// StorageClass is the S3 storage class for restic writes to a NATIVE s3:
	// backend (empty = the provider default). It is emitted as
	// `-o s3.storage-class=<class>` only for s3: repos AND only for a whitelisted,
	// restore-readable class (see storageClassFlags / AllowedStorageClasses); it is
	// ignored for any other backend (rclone:, local, ...) where the class belongs in
	// rclone.conf, and for a non-whitelisted value. Not a secret (a class name), so
	// it may travel in argv unlike the credentials in Env.
	StorageClass string
	// Connections is how many connections restic opens to a network backend at
	// once. Zero leaves restic's default of five.
	Connections int
	// Limits caps restic's transfer bandwidth (KiB/s each way) for a backup,
	// forget or prune run against this repo. It travels on Mode, unlike CopyArgs'
	// lim parameter, because Mode already reaches every Backup call site through
	// the per-domain adapters. A zero Limits adds no flags.
	Limits Limits
	// ExcludeCaches, when true, adds --exclude-caches to BackupArgs, so restic
	// skips directories carrying a CACHEDIR.TAG from this item's snapshots
	// (RESTIC-01). It is the ITEM-LEVEL UNION of the per-root exclude-caches
	// toggles stored on the target (D-06): the service compiles "any root
	// enabled" into this single boolean at backup time, because restic's flag is
	// positional-source-wide, not per-path. It travels on Mode for the same
	// reason as Limits (above): Mode is already threaded through every Backup
	// call site via the per-domain adapters, and a new positional parameter would
	// widen the backup.Restic interface and every fake in internal/backup. The
	// flag itself is a constant — no user-controlled string reaches argv through
	// this knob — and the zero value is a no-op, so argv stays byte-identical
	// for every item with no root enabled.
	ExcludeCaches bool
	// ExcludeLargerThan, above zero, adds --exclude-larger-than to BackupArgs,
	// so restic leaves out every file of more than this many bytes. A bare
	// number is bytes to restic.
	ExcludeLargerThan int64
	// From carries the SOURCE repository's own credentials for `restic copy`.
	//
	// Nil means what every caller before the pull meant: the source is this
	// instance's own repository under another address, so it shares the
	// destination's password and encryption flag. Off-site replication is
	// exactly that shape, and nil keeps its argv and environment byte-identical.
	//
	// A CROSS-INSTANCE PULL IS THE CASE WHERE ALL OF THAT IS FALSE, and it is
	// the reason this field exists. Two BombVaults never share a password: each
	// derives its repository password from its OWN APP_KEY. Without a source
	// side, Copy hands restic the DESTINATION's password as
	// RESTIC_FROM_PASSWORD, restic answers with a decryption failure, and the
	// message it produces is the one both foreign.go and receiver.go already
	// print for a genuinely wrong key. So the failure does not look like a bug,
	// it looks like the operator mistyping a key they typed correctly, which is
	// the worst shape a defect can take on this surface.
	From *From
	// Compression is how restic compresses data it writes into this
	// repository; empty is restic's default. Only the commands that write
	// carry it.
	Compression Compression
	// Root is the directory restic runs chrooted into: the root of a view in
	// which a ZFS snapshot sits at the paths a container backup always reads.
	// Empty runs restic in this container's own filesystem.
	Root string
	// IgnoreInode adds --ignore-inode to a backup. A run that reads the data
	// through another view than its parent did sees other inode numbers for
	// the same files, and without it restic would read every file again.
	IgnoreInode bool
	// FSSnapshot has a backup on Windows read the files from a shadow copy of
	// their volume, so a file another program holds open is read whole.
	FSSnapshot bool
	// ExcludeCloudFiles has a backup on Windows leave out the placeholders of
	// files kept online only, such as OneDrive's, which the service would
	// otherwise download one by one or fail on.
	ExcludeCloudFiles bool
	// Host is the restic host a backup is written with, this server's own
	// (restickey.Host). Empty writes LegacyHost. In a shared repository it is
	// also the one host a listing or a keep policy there selects, so the owner
	// ages a member's snapshots under a mode carrying that member's host.
	Host string
	// Sharing says whether other servers write to the repository too.
	Sharing Sharing
	// Guests are the hosts whose snapshots lie in a repository of this server
	// alone for someone else, such as the copies of a node's backups. A
	// listing leaves them out, and a keep policy ages the other hosts only.
	Guests []string
	// selected are the hosts a keep policy in a repository with guests ages.
	selected []string
	// MaxUnused is the share of unused space in percent a prune may leave
	// behind instead of repacking it. Zero leaves restic's own limit.
	MaxUnused int
	// MaxRepack is how many bytes a prune may repack, which it writes anew
	// before it deletes the old packs. Zero sets no limit.
	MaxRepack int64
}

// BackupHost is the --host a backup under m carries.
func (m Mode) BackupHost() string {
	if m.Host == "" {
		return LegacyHost
	}
	return m.Host
}

// Compression is restic's --compression mode.
type Compression string

// The three modes restic 0.17 knows. Auto is its default.
const (
	CompressionAuto Compression = "auto"
	CompressionOff  Compression = "off"
	CompressionMax  Compression = "max"
)

// ParseCompression reads a stored or submitted mode. Empty is auto, so a row
// written before the setting existed keeps restic's default.
func ParseCompression(s string) (Compression, error) {
	switch c := Compression(strings.ToLower(strings.TrimSpace(s))); c {
	case "", CompressionAuto:
		return CompressionAuto, nil
	case CompressionOff, CompressionMax:
		return c, nil
	}
	return "", fmt.Errorf("compression must be off, auto or max, not %q", s)
}

// compressionFlags returns the global --compression flag. Auto is left out so
// the argv of a repository nobody configured stays as it was.
func compressionFlags(c Compression) []string {
	if c == CompressionOff || c == CompressionMax {
		return []string{"--compression", string(c)}
	}
	return nil
}

// From is the source half of a `restic copy`: which password opens the
// repository being copied FROM, as opposed to the one being copied INTO.
type From struct {
	// Encrypted mirrors Mode.Encrypted for the source. It is separate because
	// the two ends genuinely differ: a plain local repository can be pulled into
	// an encrypted one and the other way round.
	Encrypted bool
	// Password is the source repository's password. Passed as
	// RESTIC_FROM_PASSWORD, never in argv, exactly like Mode.Password.
	Password string
	// NoLock reads the source without a lock, for a repository this instance
	// may only read.
	NoLock bool
}

// fromSide returns the source's credentials, falling back to the destination's
// when no source side was given. One place decides the fallback, so a caller
// that predates the pull cannot accidentally get a different answer than it did
// before, and a caller that sets From cannot accidentally be ignored.
func (m Mode) fromSide() From {
	if m.From != nil {
		return *m.From
	}
	return From{Encrypted: m.Encrypted, Password: m.Password}
}

// AllowedStorageClasses is the whitelist of S3 storage classes BombVault will emit
// for restic writes. It is restricted to tiers restic can read back SYNCHRONOUSLY,
// so an archival class cuts cost without silently breaking restore/copy/check.
// GLACIER (Flexible Retrieval) and DEEP_ARCHIVE are deliberately excluded: they
// require an asynchronous thaw before the objects are readable, which breaks
// restic restore. Both the POST /api/cloud validation and storageClassFlags gate
// on this set, so an unknown or excluded value is never persisted nor emitted.
var AllowedStorageClasses = []string{
	"STANDARD",
	"STANDARD_IA",
	"ONEZONE_IA",
	"INTELLIGENT_TIERING",
	"GLACIER_IR",
}

// allowedStorageClassSet is AllowedStorageClasses as a lookup set.
var allowedStorageClassSet = func() map[string]bool {
	m := make(map[string]bool, len(AllowedStorageClasses))
	for _, c := range AllowedStorageClasses {
		m[c] = true
	}
	return m
}()

// StorageClassAllowed reports whether class is a whitelisted, restore-readable S3
// storage class (see AllowedStorageClasses). The empty string ("provider default")
// is NOT a member, so callers test it separately.
func StorageClassAllowed(class string) bool { return allowedStorageClassSet[class] }

// storageClassFlags returns restic's `-o s3.storage-class=<class>` option, but
// ONLY when class is a whitelisted, restore-readable class (StorageClassAllowed)
// AND repo uses restic's native s3: backend. For any other backend the class is
// configured in rclone.conf, so emitting it on the restic argv would be wrong;
// for an empty or non-whitelisted class it returns nil. This is a GLOBAL restic
// option (-o), so callers place it before the subcommand, right after the repo
// flag (same slot as retryLockFlags / limitFlags).
func storageClassFlags(repo, class string) []string {
	if class == "" || !StorageClassAllowed(class) {
		return nil
	}
	if !strings.HasPrefix(repo, "s3:") {
		return nil
	}
	return []string{"-o", "s3.storage-class=" + class}
}

// Summary holds the fields we extract from restic's --json backup summary line.
type Summary struct {
	SnapshotID      string  `json:"snapshot_id"`
	FilesNew        int     `json:"files_new"`
	FilesChanged    int     `json:"files_changed"`
	FilesUnmodified int     `json:"files_unmodified"`
	BytesAdded      float64 `json:"data_added"`
	// TotalBytesProcessed is what restic read, before deduplication. For a
	// backup taken from a command it is the size of the stream itself.
	TotalBytesProcessed uint64 `json:"total_bytes_processed"`
	TotalFilesProcessed uint64 `json:"total_files_processed"`
	// TotalDuration is a pointer because its presence is what marks the totals
	// above as measured: restic prints the three together, so a summary line
	// without them (an older binary, a truncated line) must not read as a
	// source that shrank to nothing.
	TotalDuration *float64 `json:"total_duration,omitempty"` // seconds
	// Elapsed is how long restic ran, from its start to its end. It is the span
	// a snapshot records as backup_start to backup_end, which is all a run read
	// back from the repository has. total_duration covers only a part of that
	// span, most of a second short on a small backup, so the two do not compare.
	Elapsed time.Duration `json:"-"`
	// Unreadable is restic's reason when it skipped files it could not read
	// (exit 3) and still saved the snapshot without them.
	Unreadable string `json:"-"`
	// Warning is what the run should tell the person about a backup that
	// succeeded in a lesser way, such as one read without its shadow copy.
	Warning string `json:"-"`
}

// SnapshotSummary is the counter set restic stores with a snapshot since 0.17.
type SnapshotSummary struct {
	TotalBytesProcessed uint64 `json:"total_bytes_processed"`
}

// SnapshotMetaSummary is the full counter set of a snapshot taken by restic
// 0.17 or later, read from the repository rather than from a running backup.
type SnapshotMetaSummary struct {
	BackupStart         time.Time `json:"backup_start"`
	BackupEnd           time.Time `json:"backup_end"`
	FilesNew            uint64    `json:"files_new"`
	DataAdded           uint64    `json:"data_added"`
	TotalFilesProcessed uint64    `json:"total_files_processed"`
	TotalBytesProcessed uint64    `json:"total_bytes_processed"`
}

// SnapshotMeta is one snapshot as the metric backfill needs it. It is a type
// of its own so that the snapshot lists the SPA receives (snapshot panels,
// retention preview, foreign inventory) keep the keys they have.
type SnapshotMeta struct {
	ID       string   `json:"id"`
	Tags     []string `json:"tags"`
	Hostname string   `json:"hostname"`
	Parent   string   `json:"parent,omitempty"`
	// Summary is absent on snapshots written by restic before 0.17.
	Summary *SnapshotMetaSummary `json:"summary,omitempty"`
}

// Snapshot holds a subset of the restic snapshot JSON. Original is the hex id
// of the snapshot this one was COPIED FROM (restic sets it once, on the first
// `restic copy`, and every further copy of that copy preserves the ORIGINAL
// value rather than chaining — see cmd/restic/cmd_copy.go's
// copySaveSnapshot); "" for a snapshot that was never copied (the normal case
// for a snapshot restic `backup` created directly). Used by PendingCopyIDs to
// tell whether a source snapshot already has a copy at a destination.
type Snapshot struct {
	ID       string   `json:"id"`
	Time     string   `json:"time"`
	Paths    []string `json:"paths"`
	Tags     []string `json:"tags"`
	Hostname string   `json:"hostname"`
	Original string   `json:"original,omitempty"`
	// Summary is absent on snapshots written by restic before 0.17.
	Summary *SnapshotSummary `json:"summary,omitempty"`
}

// Identity is the key a snapshot is known by across copies: the id it was first
// copied from, or its own id when it was never copied.
func Identity(s Snapshot) string {
	if s.Original != "" {
		return s.Original
	}
	return s.ID
}

// PendingCopyIDs returns the SOURCE snapshot ids (from src) that have no
// matching copy in dst yet, giving a caller an upfront candidate count ("N")
// for a `restic copy` run before actually running one (see
// api.copyToOffsiteTarget's "snapshot k of N" progress display — issue #159).
//
// It also scopes the real copy call for a SHARED named repository (#204), where
// the copy must carry only the snapshots of the domain being replicated.
//
// WHERE THE LIMIT IS, stated precisely because the next change will be built on
// it. This matches on identity ALONE (Original, else the id). restic's own
// cmd_copy does the same lookup and then ALSO requires similarSnapshots - time,
// hostname, tree, paths and TAGS - before it calls a snapshot already present.
// So this filter's "already there" set is a SUPERSET of restic's, which means it
// can under-supply where restic would have copied: a snapshot re-tagged after it
// was replicated keeps the same Original, matches the existing copy here, and is
// left out, so the destination's tags never catch up.
//
// Nothing is lost by it: the tree is identical, and the only tag writer is
// BombVault's own TagBackup. A caller still cannot assume the set only ever
// over-supplies. A source whose ids cannot be read is handed over whole.
//
// The domain's OWN repository is still copied with snapshotIDs nil: everything
// in it belongs to that domain, so there is nothing to narrow.
//
// The identity check mirrors restic's own: a destination snapshot represents
// the SAME snapshot as a source one when the destination's Original (or, for
// an uncopied destination snapshot, its own id) equals the source's own
// "effective identity" (its Original if it is itself a copy, else its own
// id) — exactly the key restic's collectAllSnapshots looks up dstSnapshotByOriginal
// with. A source snapshot with no match in dst is "pending".
func PendingCopyIDs(src, dst []Snapshot) []string {
	known := make(map[string]struct{}, len(dst)*2)
	for _, d := range dst {
		if d.Original != "" {
			known[d.Original] = struct{}{}
		}
		known[d.ID] = struct{}{}
	}
	var pending []string
	for _, s := range src {
		if _, ok := known[Identity(s)]; !ok {
			pending = append(pending, s.ID)
		}
	}
	return pending
}

// StatsResult holds the fields we extract from `restic stats --json`. Which
// fields restic populates depends on the --mode:
//   - mode "raw-data":     TotalSize = physical (deduplicated + compressed)
//     repository size; BlobCount = total stored blobs.
//   - mode "restore-size": TotalSize = logical restore size; FileCount = total
//     files that would be restored.
//
// A field not populated for the chosen mode stays zero.
type StatsResult struct {
	TotalSize int64 `json:"total_size"`
	BlobCount int64 `json:"total_blob_count"`
	FileCount int64 `json:"total_file_count"`
}

// DiffResult is the totals of a restic diff: files added, removed and changed,
// and the bytes of the data only one of the two snapshots holds.
type DiffResult struct {
	AddedFiles   int   `json:"addedFiles"`
	RemovedFiles int   `json:"removedFiles"`
	ChangedFiles int   `json:"changedFiles"`
	AddedBytes   int64 `json:"addedBytes"`
	RemovedBytes int64 `json:"removedBytes"`
}

// Restic is the adapter for calling the restic CLI.
type Restic struct {
	// Bin is the path (or name) of the restic binary.  Defaults to "restic".
	Bin string
	// Rclone is the path of the rclone program restic starts for rclone
	// repositories. Empty leaves restic to look rclone up on PATH.
	Rclone string
	// RcloneConfig is the path to the rclone config file. When set AND the file
	// exists, RCLONE_CONFIG is exported for every restic run so rclone-backed
	// (off-site) repos authenticate. Ignored for local repos.
	RcloneConfig string
	// RcloneEnv goes along with RCLONE_CONFIG, for the password of a config
	// that is encrypted.
	RcloneEnv []string
	// CacheDir, when set, is exported as RESTIC_CACHE_DIR so restic's index/pack
	// cache lives on persistent storage (/config) instead of restic's default
	// ($HOME/.cache/restic, which is ephemeral here — only /config is a volume, so
	// the cache is lost on every container restart/update). A warm cache is what
	// keeps incremental runs fast and, above all, keeps off-site replication to a
	// high-latency backend (e.g. Backblaze B2) from re-downloading the whole
	// destination index on every run (issue #95).
	CacheDir string
	// Processes, when set, counts every restic this Restic runs, so they can be
	// ended together.
	Processes *Processes
}

// bin returns the binary to invoke, defaulting to "restic".
func (r Restic) bin() string {
	if r.Bin != "" {
		return r.Bin
	}
	return "restic"
}

// withRclone puts the rclone path in front of args. restic would otherwise
// look rclone up by name, and on Android that lookup is killed by seccomp.
func (r Restic) withRclone(args []string) []string {
	if r.Rclone == "" {
		return args
	}
	return append([]string{"--option=rclone.program=" + r.Rclone}, args...)
}

// ---- argv builders ---------------------------------------------------------

// insecureFlag is the restic flag for password-less repos (requires restic ≥0.17).
const insecureFlag = "--insecure-no-password"

// keepHoles has a restore leave runs of zeros as holes, so a sparse file such
// as a thin disk image takes no more room than it did. restic applies it to
// the files it creates, not to one it replaces.
const keepHoles = "--sparse"

// LegacyHost is the host every server wrote before each got its own. restic
// would otherwise take the container's hostname, which changes whenever the
// container is recreated. In a repository only one server writes to, it names
// that server.
const LegacyHost = "bombvault"

// repoFlag returns the common leading args for every restic subcommand: the
// repository and how many connections restic may open to it.
func repoFlag(repo string, m Mode) []string {
	return append([]string{"-r", hostfs.Native(repo)}, connectionFlags(repo, m.Connections)...)
}

// MaxConnections is the most connections a storage location can be given.
// Past it a backend tends to throttle rather than go faster.
const MaxConnections = 32

// connectionBackends are the restic backends whose connections option counts
// network connections. The local backend has one too, but it counts disk
// operations, which a folder on this host gains nothing from raising.
var connectionBackends = []string{"s3", "rest", "b2", "azure", "gs", "swift", "rclone", "sftp"}

// CheckConnections refuses a count outside 1 to MaxConnections. Zero is
// restic's default.
func CheckConnections(n int) error {
	if n < 0 || n > MaxConnections {
		return fmt.Errorf("connections must be between 1 and %d, or empty for restic's default", MaxConnections)
	}
	return nil
}

// TakesConnections reports whether repo lies on a backend whose number of
// connections can be set.
func TakesConnections(repo string) bool {
	scheme, _, _ := strings.Cut(repo, ":")
	return slices.Contains(connectionBackends, scheme)
}

// connectionFlags returns restic's -o <backend>.connections=<n> for the
// backend repo is on, nothing for zero or a local repository.
func connectionFlags(repo string, n int) []string {
	if n <= 0 || !TakesConnections(repo) {
		return nil
	}
	scheme, _, _ := strings.Cut(repo, ":")
	return []string{"-o", scheme + ".connections=" + strconv.Itoa(n)}
}

// Limits caps restic's transfer bandwidth in KiB/s. A zero value omits that cap
// (restic's default = unlimited). Used for off-site replication so backups don't
// saturate the WAN.
type Limits struct {
	UploadKBps   int
	DownloadKBps int
}

// limitFlags returns restic's global --limit-upload / --limit-download flags for
// the non-zero caps in l (KiB/s). These are GLOBAL flags, so they must be placed
// before the subcommand (right after the repo flag). A zero cap is omitted; an
// all-zero Limits yields no flags (unlimited, the default).
func limitFlags(l Limits) []string {
	var args []string
	if l.UploadKBps > 0 {
		args = append(args, "--limit-upload", strconv.Itoa(l.UploadKBps))
	}
	if l.DownloadKBps > 0 {
		args = append(args, "--limit-download", strconv.Itoa(l.DownloadKBps))
	}
	return args
}

// resticRetryLock bounds how long a lock-taking restic op waits for a transient
// repo lock (held by another process/instance) before failing, instead of restic
// 0.17's fail-fast default of 0. The in-process domain mutex already prevents
// same-process overlap; this covers cross-process/cross-domain-same-repo locks.
const resticRetryLock = "5m"

// retryLockFlags returns restic's global --retry-lock flag (see resticRetryLock).
// This is a GLOBAL flag, so it must be placed before the subcommand, right after
// the repo flag — same placement rule as limitFlags.
func retryLockFlags() []string { return []string{"--retry-lock", resticRetryLock} }

// InitArgs returns the argv slice (without the binary name) for `restic init`.
func InitArgs(repo string, m Mode) []string {
	args := repoFlag(repo, m)
	args = append(args, storageClassFlags(repo, m.StorageClass)...)
	args = append(args, "init")
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	return args
}

// CatConfigArgs returns the argv slice for `restic cat config`. Reading the
// config is the minimal operation that opens AND decrypts a repository, so it is
// the cheapest probe for both "does this repo exist?" and "does mode m open it?"
// (a wrong encryption mode / password fails to decrypt the config).
//
// Always carries --no-lock, unconditionally (not gated on m.NoLock, unlike the
// Restore* builders below): the config object is written once at repo creation
// and never mutated afterward, so reading it is strictly read-only in the same
// sense SnapshotsArgs/StatsArgs/DiffArgs already are, and for the same reasons
// those take --no-lock unconditionally. Before this, only the #61 foreign
// (cross-instance) probe skipped the lock; the far more common case — testing
// your OWN configured off-site repo (Settings' "Test connection", EnsureRepo's
// mode probe) — tried to write a lock file for a read that never needed one.
// On an off-site mount whose CIFS/SMB client enforces its own restrictive
// permission model (independent of the real filesystem permissions on the far
// side, #138), that lock-file write failed with a raw "unable to create lock in
// backend: ... permission denied", even though the actual config read would
// have succeeded fine. Removing the write entirely removes the failure mode.
func CatConfigArgs(repo string, m Mode) []string {
	args := repoFlag(repo, m)
	args = append(args, "cat", "config")
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	args = append(args, "--no-lock") // strictly read-only probe, never writes a lock (see doc comment above)
	return args
}

// BackupArgs returns the argv slice for `restic backup`.
// Tags are added with --tag; each exclude is added with --exclude (restic matches
// a bare name like ".git" by basename at any depth); paths are placed after --
// (arg-injection guard).
func BackupArgs(repo string, paths []string, tags []string, m Mode, excludes ...string) []string {
	return backupArgs(repo, tags, m, "", excludes, paths)
}

// BackupDirArgs returns the argv for a backup run inside a directory on the
// positional ".". --group-by host,tags makes restic look for the parent among
// the snapshots carrying the same tags, so it finds the previous run although
// the absolute working directory names a different ZFS snapshot every night.
// Exactly one identity tag belongs here: a second tag puts the run into a group
// of its own, and every night would read every file again.
func BackupDirArgs(repo string, tags []string, m Mode, excludes ...string) []string {
	return backupArgs(repo, tags, m, "host,tags", excludes, []string{"."})
}

// ImportedTag marks a snapshot made from another tool's backup. A keep policy
// never forgets one: it is older than the item's own backups, so the next pass
// would take it, and nothing makes it again.
const ImportedTag = "imported"

// ImportDirArgs is BackupDirArgs for a backup that did not happen now: --time
// dates the snapshot at the moment the imported copy was made.
func ImportDirArgs(repo string, tags []string, at time.Time, m Mode) []string {
	args := BackupDirArgs(repo, append(slices.Clone(tags), ImportedTag), m)
	sep := slices.Index(args, "--")
	out := append([]string(nil), args[:sep]...)
	out = append(out, "--time", at.Local().Format("2006-01-02 15:04:05"))
	return append(out, args[sep:]...)
}

func backupArgs(repo string, tags []string, m Mode, groupBy string, excludes, positionals []string) []string {
	args := repoFlag(repo, m)
	args = append(args, storageClassFlags(repo, m.StorageClass)...)
	args = append(args, retryLockFlags()...)
	args = append(args, limitFlags(m.Limits)...)
	args = append(args, compressionFlags(m.Compression)...)
	args = append(args, "backup")
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	args = append(args, "--json")
	args = append(args, "--host", m.BackupHost())
	if groupBy != "" {
		args = append(args, "--group-by", groupBy)
	}
	for _, tag := range tags {
		args = append(args, "--tag", tag)
	}
	// --exclude-caches is a backup-SUBCOMMAND flag: it must stay right of the
	// verb and left of the -- separator (restic rejects subcommand flags placed
	// in the global slot before the verb — argv discipline, Phase 3 research
	// Pitfall 4). Emitted as the bare constant for the item-level union of the
	// per-root CACHEDIR.TAG toggles (RESTIC-01, D-06); no user-controlled string
	// reaches argv here, and the zero value emits nothing.
	if m.ExcludeCaches {
		args = append(args, "--exclude-caches")
	}
	if m.ExcludeLargerThan > 0 {
		args = append(args, "--exclude-larger-than", strconv.FormatInt(m.ExcludeLargerThan, 10))
	}
	if m.IgnoreInode {
		args = append(args, "--ignore-inode")
	}
	args = append(args, windowsBackupFlags(m)...)
	for _, ex := range excludes {
		args = append(args, "--exclude", ex)
	}
	args = append(args, "--")
	args = append(args, positionals...)
	return args
}

// DumpZipArgs returns the argv slice for streaming a snapshot subtree as a zip to
// stdout: `restic dump -a zip <snapshot>:<subfolder> /`. Rooting the archive at
// subfolder puts that folder's CONTENTS at the zip root (so a flash zip has
// bzimage/, config/ … at top level, ready for the Unraid USB creator). The
// snapshot selector + path go after -- (arg-injection guard); callers also
// validate the id against the repo's snapshot list.
func DumpZipArgs(repo, snapshotID, subfolder string, m Mode) []string {
	return dumpArchiveArgs(repo, "zip", snapshotID, subfolder, m)
}

// DumpTarArgs is DumpZipArgs for a tar, which keeps owners, modes, links and
// extended attributes where a zip keeps names, times and contents.
func DumpTarArgs(repo, snapshotID, subfolder string, m Mode) []string {
	return dumpArchiveArgs(repo, "tar", snapshotID, subfolder, m)
}

func dumpArchiveArgs(repo, format, snapshotID, subfolder string, m Mode) []string {
	args := repoFlag(repo, m)
	args = append(args, "dump", "-a", format)
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	if m.NoLock {
		args = append(args, "--no-lock")
	}
	args = append(args, "--", snapshotID+":"+subfolder, "/")
	return args
}

// BackupStdinArgs returns the argv slice for `restic backup --stdin
// --stdin-filename <path>`, which reads the ENTIRE backup content from
// stdin instead of local files and records it in the snapshot under path
// (verified against restic 0.17.3: an ABSOLUTE --stdin-filename is stored
// VERBATIM as the snapshot's recorded path — there is no extra "/stdin/"
// prefix restic adds; the same string must be passed to DumpRawArgs to
// retrieve it later). Mirrors BackupArgs' flag ordering/host-pinning/tag
// handling exactly; the only difference is --stdin[-filename] replacing the
// "-- <paths>" positional list, since stdin content has no path of its own.
//
// It is for content with no file to hand restic, such as the raw image of a
// zvol. path is only recorded as the file's name in the snapshot, never read.
func BackupStdinArgs(repo, path string, tags []string, m Mode) []string {
	args := repoFlag(repo, m)
	args = append(args, storageClassFlags(repo, m.StorageClass)...)
	args = append(args, retryLockFlags()...)
	args = append(args, limitFlags(m.Limits)...)
	args = append(args, compressionFlags(m.Compression)...)
	args = append(args, "backup")
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	args = append(args, "--json")
	args = append(args, "--host", m.BackupHost())
	for _, tag := range tags {
		args = append(args, "--tag", tag)
	}
	args = append(args, "--stdin", "--stdin-filename", path)
	return args
}

// BackupCommandArgs returns the argv slice for `restic backup
// --stdin-from-command`, which has restic start the command itself and store
// its stdout under stdinPath. restic checks the command's exit code and saves
// no snapshot at all when it is non-zero (verified against restic 0.17.3), so a
// dump that dies halfway leaves nothing behind that looks like a backup.
//
// The command takes the positional slot BackupArgs uses for paths. A dump walks
// no filesystem, so there is no --exclude-caches.
func BackupCommandArgs(repo, stdinPath string, tags []string, m Mode, command []string) []string {
	args := repoFlag(repo, m)
	args = append(args, storageClassFlags(repo, m.StorageClass)...)
	args = append(args, retryLockFlags()...)
	args = append(args, limitFlags(m.Limits)...)
	args = append(args, compressionFlags(m.Compression)...)
	args = append(args, "backup")
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	args = append(args, "--json")
	args = append(args, "--host", m.BackupHost())
	for _, tag := range tags {
		args = append(args, "--tag", tag)
	}
	args = append(args, "--stdin-filename", stdinPath, "--stdin-from-command", "--")
	return append(args, command...)
}

// DumpRawArgs returns the argv slice for `restic dump <snapshotID> <path>` —
// no -a/--archive flag, which streams a single MATCHED file's raw bytes to
// stdout unmodified (restic's dump only wraps output in a tar/zip archive
// when the target is a folder; a single-file match streams raw — verified
// against restic 0.17.3). This is the exact restore-side counterpart of
// BackupStdinArgs: path must be the same string a BackupStdin call used as
// --stdin-filename, so the bytes streamed back are byte-identical to what was
// piped in (see the zvol VM-disk restore path). The snapshot id + path go
// after -- (arg-injection guard); callers validate the id as hex.
func DumpRawArgs(repo, snapshotID, path string, m Mode) []string {
	args := repoFlag(repo, m)
	if !m.NoLock {
		args = append(args, retryLockFlags()...)
	}
	args = append(args, "dump")
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	if m.NoLock {
		args = append(args, "--no-lock")
	}
	args = append(args, "--", snapshotID, path)
	return args
}

// CopyArgs returns the argv for replicating snapshots from srcRepo into destRepo:
// `restic -r <dest> copy --from-repo <src>`. With no ids it copies every source
// snapshot not already in dest (idempotent — restic skips ones already copied).
// For an unencrypted pair both ends use --insecure-no-password / --from-…. Any
// snapshot ids go after -- (arg-injection guard). lim caps the transfer rate via
// restic's global --limit-upload / --limit-download (zero = unlimited), placed
// before the subcommand as restic requires for global flags.
func CopyArgs(destRepo, srcRepo string, snapshotIDs []string, lim Limits, m Mode) []string {
	args := repoFlag(destRepo, m)
	args = append(args, storageClassFlags(destRepo, m.StorageClass)...)
	args = append(args, retryLockFlags()...)
	args = append(args, limitFlags(lim)...)
	args = append(args, compressionFlags(m.Compression)...)
	// restic copy applies --no-lock to the source only; it always locks the
	// destination it writes.
	if m.fromSide().NoLock {
		args = append(args, "--no-lock")
	}
	args = append(args, "copy", "--from-repo", hostfs.Native(srcRepo))
	// The two ends answer separately. `--insecure-no-password` is about the
	// DESTINATION and `--from-insecure-no-password` about the SOURCE, and a pull
	// is precisely the case where they differ: an unencrypted local repository
	// can be filled from an encrypted foreign one, or the other way round.
	// Before the pull both were decided by m.Encrypted alone, which was correct
	// only because every caller copied between two repositories of this same
	// instance.
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	if !m.fromSide().Encrypted {
		args = append(args, "--from-insecure-no-password")
	}
	if len(snapshotIDs) > 0 {
		args = append(args, "--")
		args = append(args, snapshotIDs...)
	}
	return args
}

// RestoreSubtreeToArgs returns the argv slice for restoring the subtree at
// subtreePath out of a snapshot INTO target:
// `restic restore <id>:<subtreePath> --target <target>`. The `<id>:<subtreePath>`
// selector roots the restore at subtreePath, so that subtree's CONTENTS land
// directly in target — restic does NOT recreate subtreePath's absolute path
// components under target. (A bare `restore <id> --target X --include /` DOES nest
// the whole absolute /host/user/… path under X, which is issue #62.) subtreePath
// must be a node that EXISTS in the snapshot's tree. That is not the same as
// "one of its recorded Paths", and the difference matters: the selector reaches
// any directory inside the snapshot, above or below a recorded root
// (TestRestoreSubtreeBelowRecordedPath and TestRestoreCommonAncestorOfRecordedRoots
// measure both against the real engine). What it cannot do is reach a path that
// is not in the tree, and a recorded ANCESTOR is no proof of that - a --exclude
// at backup time leaves holes. Callers therefore take the selector from the
// SNAPSHOT (never a recomputed value, so it cannot miss after a HostMountRoot
// change) and check anything they DERIVED before handing it over; see
// pathsPresentInSnapshot. The selector goes after -- (arg-injection guard); callers
// also validate the id.
func RestoreSubtreeToArgs(repo, snapshotID, subtreePath, target string, m Mode) []string {
	args := repoFlag(repo, m)
	args = append(args, "restore", keepHoles)
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	if m.NoLock {
		args = append(args, "--no-lock") // a foreign restore only reads the source repo
	}
	args = append(args, "--json")
	args = append(args, "--target", target)
	args = append(args, "--", snapshotID+":"+subtreePath)
	return args
}

// RestorePathArgs returns the argv slice for restoring a single path back to its
// own location as a subtree: `restic restore <id>:<path> --target <path>`. This
// restores the path's contents to origin WITHOUT restic walking/reconciling the
// shared parent directories (which fails on a populated appdata share). It is the
// RestoreSubtreeToArgs special case where the target IS the subtree path.
func RestorePathArgs(repo, snapshotID, p string, m Mode) []string {
	return RestoreSubtreeToArgs(repo, snapshotID, p, p, m)
}

// FileEntry is one node from `restic ls` (a file or directory in a snapshot).
// Uid/Gid/Mode are the node's ORIGINAL owner and mode as recorded in the
// snapshot — Mode is the full os.FileMode bit pattern restic emits (the type
// bits, e.g. the directory bit, are set alongside the permission bits), so a
// caller that wants a plain chmod-able permission value must mask it with
// os.FileMode(e.Mode).Perm().
type FileEntry struct {
	Path string `json:"path"`
	Type string `json:"type"` // "file" | "dir" | ...
	Size int64  `json:"size"`
	Uid  int    `json:"uid"`
	Gid  int    `json:"gid"`
	Mode uint32 `json:"mode"`
}

// LsArgs returns the argv slice for `restic ls --json <snapshotID>` (snapshot id
// after -- as an arg-injection guard; callers also validate it as hex).
func LsArgs(repo, snapshotID string, m Mode) []string {
	args := repoFlag(repo, m)
	args = append(args, "ls", "--json")
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	if m.NoLock {
		args = append(args, "--no-lock")
	}
	args = append(args, "--", snapshotID)
	return args
}

// LsPathArgs returns the argv slice for `restic ls --json <snapshotID> <dirPath>`,
// scoping the listing to one directory (its own node plus its direct children,
// not the whole snapshot). Both the snapshot id and dirPath go after -- as an
// arg-injection guard; dirPath must be an absolute, already-validated path (the
// same shape RestoreSubtreeToArgs's subtreePath requires) — restic itself
// rejects a non-absolute directory argument.
func LsPathArgs(repo, snapshotID, dirPath string, m Mode) []string {
	args := repoFlag(repo, m)
	args = append(args, "ls", "--json")
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	if m.NoLock {
		args = append(args, "--no-lock")
	}
	args = append(args, "--", snapshotID, dirPath)
	return args
}

// RestoreIncludeArgs returns the argv for restoring ONLY includePath out of a
// snapshot, to target. With target "/" the file is written back to its original
// absolute location (in-place file-level restore). The snapshot id is the
// arg-injection-guarded positional.
func RestoreIncludeArgs(repo, snapshotID, includePath, target string, m Mode) []string {
	args := repoFlag(repo, m)
	args = append(args, "restore", keepHoles)
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	if m.NoLock {
		args = append(args, "--no-lock") // a foreign restore only READS the source repo
	}
	args = append(args, "--json", "--target", target, "--include", includePath, "--", snapshotID)
	return args
}

// RestoreExactArgs is RestoreIncludeArgs that also deletes what lies below
// includePath and is not in the snapshot. restic deletes only paths the include
// matches, so the rest of target stays.
func RestoreExactArgs(repo, snapshotID, includePath, target string, m Mode) []string {
	args := RestoreIncludeArgs(repo, snapshotID, includePath, target, m)
	return slices.Insert(args, slices.Index(args, "--json"), "--delete")
}

// EscapeGlob backslash-escapes restic's glob characters so a pattern derived
// from a path matches exactly that path. Unescaped, a folder name can miss
// itself ("[1080p]" is a character class), exclude its siblings ("Season [01]"
// matches "Season 0" and "Season 1"), or fail the whole backup as an invalid
// pattern ("Movies [2024"). TestDerivedExcludePatternsAreLiteral checks the
// escaped forms against the real engine.
//
// The backslash is escaped as well: "back\slash" would read "\s" as a literal
// "s" and miss the folder. Patterns the user writes in the exclusions editor
// are globs on purpose and never pass through here.
func EscapeGlob(p string) string {
	var b strings.Builder
	b.Grow(len(p))
	for _, r := range p {
		switch r {
		case '\\', '*', '?', '[', ']':
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// RestoreVerifyArgs returns the argv for restoring the given files of a
// snapshot into target and reading every restored file back against its
// content hashes (--verify). The paths are include patterns, so a caller must
// leave out any path with a glob character in it.
func RestoreVerifyArgs(repo, snapshotID string, files []string, target string, m Mode) []string {
	args := repoFlag(repo, m)
	args = append(args, "restore", keepHoles)
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	args = append(args, "--json", "--verify", "--target", target)
	for _, f := range files {
		args = append(args, "--include", f)
	}
	return append(args, "--", snapshotID)
}

// RestoreSubtreeIncludeArgs returns the argv for restoring ONLY includePath out
// of a snapshot's subtree INTO target:
// `restic restore <id>:<subtreePath> --target <target> --include <includePath>`.
// The `<id>:<subtreePath>` selector roots the restore at subtreePath, so
// includePath is matched RELATIVE to that subtree and the matched contents land
// directly under target — NOT nested under the absolute /host/user/… path (issue
// #62). This is the selective (pick-some-files) counterpart of RestoreSubtreeToArgs:
// it powers the files-domain "restore selected files into a folder" flow, where
// subtreePath is the SNAPSHOT's own backed-up root (Paths[0]) and includePath is a
// selected path made relative to it (so it always starts with "/"). subtreePath is
// the arg-injection-guarded positional (after --); includePath is a flag value.
func RestoreSubtreeIncludeArgs(repo, snapshotID, subtreePath, includePath, target string, m Mode) []string {
	args := repoFlag(repo, m)
	args = append(args, "restore", keepHoles)
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	if m.NoLock {
		args = append(args, "--no-lock") // a foreign restore only READS the source repo
	}
	args = append(args, "--json", "--target", target, "--include", includePath, "--", snapshotID+":"+subtreePath)
	return args
}

// RestoreAllArgs returns the argv for restoring a whole snapshot into target.
// A ZFS member's snapshot has the dataset root as its tree root, because the
// backup ran inside the snapshot directory on ".", so its files land directly
// in target without the absolute path of the run that stored them. excludes
// are patterns restic leaves out of the restore.
func RestoreAllArgs(repo, snapshotID, target string, m Mode, excludes ...string) []string {
	args := repoFlag(repo, m)
	args = append(args, "restore", keepHoles)
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	if m.NoLock {
		args = append(args, "--no-lock") // a foreign restore only READS the source repo
	}
	args = append(args, "--json", "--target", target)
	for _, p := range excludes {
		args = append(args, "--exclude", p)
	}
	return append(args, "--", snapshotID)
}

// CheckArgs returns the argv slice for `restic check` (verifies repository
// structure + metadata integrity). Under NoLock (the receiver's read-only
// integrity check on a received / append-only repo) the check is lock-free
// (--no-lock) so it never writes a lock into the received repo; otherwise it
// carries --retry-lock so the off-site DR check waits out a transient lock.
// A member of a shared repository checks it without a lock as well.
func CheckArgs(repo string, m Mode) []string {
	args := repoFlag(repo, m)
	if m.checkWithoutLock() {
		args = append(args, "--no-lock")
	} else {
		args = append(args, retryLockFlags()...)
	}
	args = append(args, "check")
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	return args
}

// CheckDataArgs returns the argv slice for a restore-readiness "drill":
// `restic check --read-data-subset=<sample>`. Unlike a plain CheckArgs (metadata
// only), this actually reads back part of the real pack data and re-verifies it,
// without needing a scratch disk to restore to. Under NoLock
// (the receiver's read-only deep check on a received / append-only repo) the
// check is lock-free (--no-lock) so it never writes a lock into the received
// repo; otherwise it carries --retry-lock (off-site DR path, unchanged).
func CheckDataArgs(repo string, sample Sample, m Mode) []string {
	args := repoFlag(repo, m)
	if m.checkWithoutLock() {
		args = append(args, "--no-lock")
	} else {
		args = append(args, retryLockFlags()...)
	}
	args = append(args, "check", "--read-data-subset="+sample.String())
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	return args
}

// SnapshotsArgs returns the argv slice for `restic snapshots --no-lock --json`.
// Listing snapshots is strictly read-only, so it takes --no-lock: it must never
// collide with the exclusive lock a concurrent backup/forget/prune holds (which
// would surface "repository is already locked exclusively" and make the
// latest-backup-times / restore listing read blank). Worst case is a marginally
// stale listing, never corruption, and the writer is never blocked (#57).
//
// In a shared repository it lists this server's snapshots alone, see ownHosts.
func SnapshotsArgs(repo string, m Mode) []string {
	return snapshotsArgs(repo, m, m.ownHosts())
}

func snapshotsArgs(repo string, m Mode, hosts []string) []string {
	args := repoFlag(repo, m)
	args = append(args, "snapshots")
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	args = append(args, hostFlags(hosts)...)
	args = append(args, "--no-lock", "--json")
	return args
}

// SnapshotArgs returns the argv slice for `restic snapshots --no-lock --json
// <snapshotID>`, the one-snapshot form of SnapshotsArgs and read-only for the
// same reason. The id is passed as a positional after the end-of-flags marker,
// like StatsRestoreSizeArgs does.
func SnapshotArgs(repo, snapshotID string, m Mode) []string {
	return append(SnapshotsArgs(repo, m), "--", snapshotID)
}

// StatsArgs returns the argv slice for `restic stats --no-lock --json --mode
// <mode>`. Like SnapshotsArgs, this is strictly read-only, so it takes
// --no-lock: it must never collide with the exclusive lock a concurrent
// backup/forget --prune holds (which surfaced as "repository is already
// locked by PID N" blocking retention, #94/#96). Worst case is a marginally
// stale number, never corruption, and the writer is never blocked. mode is
// restic's --mode value: "raw-data" reports the physical (deduplicated +
// compressed) repository size and blob count; "restore-size" reports the
// logical size and file count of the restored data. The mode is a fixed
// caller-chosen literal, never user input. In a shared repository it counts
// the snapshots of the mode's host alone, see ownHosts.
func StatsArgs(repo, mode string, m Mode) []string {
	return statsArgs(repo, mode, m, m.ownHosts())
}

func statsArgs(repo, mode string, m Mode, hosts []string) []string {
	args := repoFlag(repo, m)
	args = append(args, "stats", "--no-lock", "--json", "--mode", mode)
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	return append(args, hostFlags(hosts)...)
}

// StatsRestoreSizeArgs returns the argv for `restic stats --mode restore-size
// --no-lock --json <snapshotID>` — the logical restore size + file count of ONE
// snapshot (vs. StatsArgs, which is repo-wide). Like SnapshotsArgs, this is
// strictly read-only, so it takes --no-lock: it must never collide with the
// exclusive lock a concurrent backup/forget --prune holds (#94/#96) — worst
// case a marginally stale number, never corruption, never a blocked writer.
// The snapshot id goes after -- (arg-injection guard); callers validate it as
// hex + scope it to the target first. Used by the DR drill to compare restic's
// own accounting against an on-disk walk of the restored sandbox.
func StatsRestoreSizeArgs(repo, snapshotID string, m Mode) []string {
	args := repoFlag(repo, m)
	args = append(args, "stats", "--mode", "restore-size", "--no-lock", "--json")
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	args = append(args, "--", snapshotID)
	return args
}

// DiffArgs returns the argv slice for `restic diff --no-lock --json <snap1>
// <snap2>`. Like SnapshotsArgs, this is strictly read-only, so it takes
// --no-lock: it must never collide with the exclusive lock a concurrent
// backup/forget --prune holds (#94/#96) — worst case a marginally stale diff,
// never corruption, never a blocked writer. The two snapshot ids go after --
// (arg-injection guard); callers also validate them as hex AND confirm both
// belong to the target before invoking. restic diff streams one JSON object
// per line (many "change" lines then a final "statistics" object), parsed by
// Diff.
func DiffArgs(repo, snap1, snap2 string, m Mode) []string {
	args := repoFlag(repo, m)
	args = append(args, "diff", "--no-lock", "--json")
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	args = append(args, "--", snap1, snap2)
	return args
}

// TagArgs returns the argv for `restic tag`, adding and removing tags on the
// given snapshots in one rewrite. The ids follow the `--` separator, so none
// can be read as a flag. restic separates tags by commas, so the caller refuses
// a tag with one.
func TagArgs(repo string, snapIDs, add, remove []string, m Mode) []string {
	args := repoFlag(repo, m)
	args = append(args, "tag")
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	for _, tag := range add {
		args = append(args, "--add", tag)
	}
	for _, tag := range remove {
		args = append(args, "--remove", tag)
	}
	args = append(args, "--")
	return append(args, snapIDs...)
}

// ForgetArgs returns the argv slice for `restic forget` of specific snapshot IDs,
// optionally pruning the freed data. IDs are placed after -- (arg-injection guard).
func ForgetArgs(repo string, snapshotIDs []string, prune bool, m Mode) []string {
	args := repoFlag(repo, m)
	args = append(args, retryLockFlags()...)
	args = append(args, limitFlags(m.Limits)...)
	if prune {
		args = append(args, storageClassFlags(repo, m.StorageClass)...)
		args = append(args, compressionFlags(m.Compression)...)
	}
	args = append(args, "forget")
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	if prune {
		args = append(args, "--prune")
	}
	args = append(args, "--")
	args = append(args, snapshotIDs...)
	return args
}

// DirectTag marks a snapshot written into a target's direct repository. Every
// forget under other rules keeps it, so a direct repository that lost its
// link never ages by the local policy.
const DirectTag = "bv:direct"

// ProtectedTag marks a snapshot its owner wants to keep. A policy with
// KeepProtected set never forgets it.
const ProtectedTag = "protected"

// RetentionPolicy is a restic forget keep-policy. A count of 0 omits that
// dimension. When no dimension is set the policy is inert (Any reports false).
type RetentionPolicy struct {
	KeepLast    int
	KeepDaily   int
	KeepWeekly  int
	KeepMonthly int
	KeepYearly  int
	// KeepProtected makes every forget under the policy keep the snapshots
	// that carry ProtectedTag.
	KeepProtected bool
	// Direct marks the rules of a direct repository row; without it every
	// forget keeps DirectTag snapshots.
	Direct bool
}

// Any reports whether at least one keep dimension is set, i.e. retention is on.
func (p RetentionPolicy) Any() bool {
	return p.KeepLast > 0 || p.KeepDaily > 0 || p.KeepWeekly > 0 || p.KeepMonthly > 0 || p.KeepYearly > 0
}

// Forgets returns the ids restic forget removes from snaps under p when they
// form one group, by the rules of restic's ApplyPolicy. ok is false when that
// cannot be known: a time that does not parse, or two snapshots of the same
// instant, which restic orders by its own listing.
func (p RetentionPolicy) Forgets(snaps []Snapshot) (removed map[string]bool, ok bool) {
	type dated struct {
		Snapshot
		at time.Time
	}
	list := make([]dated, 0, len(snaps))
	for _, sn := range snaps {
		t, err := time.Parse(time.RFC3339Nano, sn.Time)
		if err != nil {
			return nil, false
		}
		list = append(list, dated{sn, t})
	}
	slices.SortFunc(list, func(a, b dated) int { return b.at.Compare(a.at) })
	for i := 1; i < len(list); i++ {
		if list[i].at.Equal(list[i-1].at) {
			return nil, false
		}
	}
	buckets := []struct {
		count  int
		bucket func(t time.Time, nr int) int
		last   int
	}{
		{p.KeepLast, func(_ time.Time, nr int) int { return nr }, -1},
		{p.KeepDaily, func(t time.Time, _ int) int { return t.Year()*10000 + int(t.Month())*100 + t.Day() }, -1},
		{p.KeepWeekly, func(t time.Time, _ int) int { y, w := t.ISOWeek(); return y*100 + w }, -1},
		{p.KeepMonthly, func(t time.Time, _ int) int { return t.Year()*100 + int(t.Month()) }, -1},
		{p.KeepYearly, func(t time.Time, _ int) int { return t.Year() }, -1},
	}
	removed = map[string]bool{}
	for nr, sn := range list {
		keep := slices.Contains(sn.Tags, ImportedTag) || !p.Direct && slices.Contains(sn.Tags, DirectTag) ||
			p.KeepProtected && slices.Contains(sn.Tags, ProtectedTag)
		for i := range buckets {
			b := &buckets[i]
			if b.count <= 0 {
				continue
			}
			// A bucket with counts left also keeps the oldest snapshot.
			if v := b.bucket(sn.at, nr); v != b.last || nr == len(list)-1 {
				keep, b.last = true, v
				b.count--
			}
		}
		if !keep {
			removed[sn.ID] = true
		}
	}
	return removed, true
}

// ForgetGroup is one entry of `restic forget --json`: the snapshots a keep
// policy would KEEP and those it would REMOVE, for one selection group. With
// the tag-scoped, ungrouped selection BombVault uses (see ForgetPolicyArgs)
// there is exactly one group per identity; the legacy paths-grouped pass can
// produce several.
//
// restic's forget JSON also carries a "reasons" array explaining WHY each kept
// snapshot survived. It is left unmodelled: nothing reads it yet, and
// an unknown field is simply ignored on unmarshal, so adding it later is not a
// breaking change.
type ForgetGroup struct {
	Tags   []string   `json:"tags"`
	Host   string     `json:"host"`
	Paths  []string   `json:"paths"`
	Keep   []Snapshot `json:"keep"`
	Remove []Snapshot `json:"remove"`
}

// parseForgetGroups reads `restic forget --json` output.
//
// Empty output is no error: restic 0.17.3 prints the JSON array only under
// `if gopts.JSON && len(jsonGroups) > 0`, so a policy that matches no group
// writes nothing at all to stdout. That is the ordinary "nothing would be
// removed" answer, and treating it as malformed would put a parse error in
// front of the user for the most common case of all.
func parseForgetGroups(out []byte) ([]ForgetGroup, error) {
	if len(bytes.TrimSpace(out)) == 0 {
		return nil, nil
	}
	var groups []ForgetGroup
	if err := json.Unmarshal(out, &groups); err != nil {
		return nil, fmt.Errorf("restic forget: parse JSON: %w", err)
	}
	return groups, nil
}

// keepFlags renders a policy's set dimensions as restic --keep-* flags, in a
// fixed order so the argv is stable and testable. An unset (zero) dimension is
// omitted rather than sent as 0, which restic would read as "keep none".
// --keep-tag ImportedTag keeps every imported snapshot and, unless p.Direct is
// set, --keep-tag DirectTag every snapshot written into a direct repository.
// Shared by the real pass (ForgetPolicyArgs) and the
// preview (ForgetPreviewArgs) so the two can never drift into answering
// different questions.
func keepFlags(p RetentionPolicy) []string {
	var args []string
	if p.KeepLast > 0 {
		args = append(args, "--keep-last", strconv.Itoa(p.KeepLast))
	}
	if p.KeepDaily > 0 {
		args = append(args, "--keep-daily", strconv.Itoa(p.KeepDaily))
	}
	if p.KeepWeekly > 0 {
		args = append(args, "--keep-weekly", strconv.Itoa(p.KeepWeekly))
	}
	if p.KeepMonthly > 0 {
		args = append(args, "--keep-monthly", strconv.Itoa(p.KeepMonthly))
	}
	if p.KeepYearly > 0 {
		args = append(args, "--keep-yearly", strconv.Itoa(p.KeepYearly))
	}
	args = append(args, "--keep-tag", ImportedTag)
	if !p.Direct {
		args = append(args, "--keep-tag", DirectTag)
	}
	if p.KeepProtected {
		args = append(args, "--keep-tag", ProtectedTag)
	}
	return args
}

// ForgetPolicyArgs returns the argv for `restic forget --keep-* [--prune]`.
// Only the set dimensions are emitted, see keepFlags.
//
// With tags (e.g. "container:plex"), the policy covers the snapshots carrying
// any of them as one group (--group-by ""), so an item's history stays one set
// when its paths or host change (#91): grouped by paths, a group that stops
// receiving snapshots is never emptied by restic's keep-*. Several tags are a
// renamed entry's old and new names. restic matches a snapshot carrying any of
// several --tag flags, whereas a comma inside one --tag would require all of
// them and match nothing. In a shared repository the group is also narrowed to
// the mode's host, so two servers' snapshots of one entry age apart.
//
// prune controls --prune: per-item passes over the same repo forget without
// prune and reclaim space once at the end (prune is the expensive part).
func ForgetPolicyArgs(repo string, p RetentionPolicy, m Mode, tags []string, prune bool) []string {
	args := repoFlag(repo, m)
	args = append(args, retryLockFlags()...)
	args = append(args, limitFlags(m.Limits)...)
	if prune {
		args = append(args, storageClassFlags(repo, m.StorageClass)...)
		args = append(args, compressionFlags(m.Compression)...)
	}
	args = append(args, "forget")
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	for _, t := range tags {
		args = append(args, "--tag", t)
	}
	args = append(args, hostFlags(m.ownHosts())...)
	if len(tags) > 0 {
		args = append(args, "--group-by", "")
	} else {
		// Repo-wide pass: group by paths only, not restic's default host+paths,
		// because hosts vary across container incarnations (#17).
		args = append(args, "--group-by", "paths")
	}
	args = append(args, keepFlags(p)...)
	if prune {
		// restic prints prune's counters only without --json.
		return append(args, "--prune")
	}
	return append(args, "--json")
}

// ForgetPreviewArgs returns the argv for the read-only twin of
// ForgetPolicyArgs: `restic forget --dry-run --no-lock --json --keep-*`, which
// reports what the policy WOULD remove without removing anything. Selection
// and keep dimensions are identical to ForgetPolicyArgs, so the preview models
// the pass that really runs (tag-scoped and ungrouped per identity, paths-
// grouped for the legacy repo-wide case) rather than a different question.
//
// --dry-run and --no-lock are only correct TOGETHER. restic 0.17.3 opens the
// repository with openWithExclusiveLock(ctx, gopts, opts.DryRun && gopts.NoLock):
// with --dry-run alone it still takes the EXCLUSIVE lock, so a "preview" would
// collide with a running backup and would write lock files into a remote
// repository merely to answer a question. --no-lock on its own is refused with
// "--no-lock is only applicable in combination with --dry-run for forget
// command". The same trade SnapshotsArgs (see above) already makes applies
// here: without a lock the answer can be marginally stale if a forget races it,
// never wrong in a way that destroys data, and a writer is never blocked.
//
// Left out on purpose: --prune (restic would run a full prune dry run, reading
// the whole index, which is expensive and goes over the network for a remote
// repo) and --retry-lock (there is no lock to wait for).
func ForgetPreviewArgs(repo string, p RetentionPolicy, m Mode, tags ...string) []string {
	args := repoFlag(repo, m)
	args = append(args, "forget")
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	args = append(args, "--dry-run", "--no-lock", "--json")
	selected := false
	for _, tag := range tags {
		if tag != "" {
			args = append(args, "--tag", tag)
			selected = true
		}
	}
	args = append(args, hostFlags(m.ownHosts())...)
	if selected {
		args = append(args, "--group-by", "")
	} else {
		args = append(args, "--group-by", "paths")
	}
	return append(args, keepFlags(p)...)
}

// UnlockArgs returns the argv slice for `restic unlock`. removeAll adds
// --remove-all, which clears ALL locks (not just stale ones) — safe because
// BombVault is the sole writer to its repos and serialises its operations.
func UnlockArgs(repo string, removeAll bool, m Mode) []string {
	args := repoFlag(repo, m)
	args = append(args, "unlock")
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	if removeAll {
		args = append(args, "--remove-all")
	}
	return args
}

// PruneArgs returns the argv slice for `restic prune` (reclaims space from
// forgotten snapshots). A prune repacks, downloading and uploading data, so it
// keeps to the repository's bandwidth caps as a backup does.
func PruneArgs(repo string, m Mode) []string {
	args := repoFlag(repo, m)
	args = append(args, storageClassFlags(repo, m.StorageClass)...)
	args = append(args, retryLockFlags()...)
	args = append(args, limitFlags(m.Limits)...)
	args = append(args, compressionFlags(m.Compression)...)
	args = append(args, "prune")
	if !m.Encrypted {
		args = append(args, insecureFlag)
	}
	args = append(args, maxUnusedFlags(m.MaxUnused)...)
	if m.MaxRepack > 0 {
		args = append(args, "--max-repack-size", strconv.FormatInt(m.MaxRepack, 10))
	}
	return args
}

// CacheCleanupArgs returns the argv slice for `restic cache --cleanup`, which
// removes per-repo cache directories restic considers old (not used for more
// than its --max-age default of 30 days). Unlike every other builder it takes
// NO repo and no Mode flags: `restic cache` never opens a repository — it
// operates on the local cache base directory, which restic resolves from the
// RESTIC_CACHE_DIR environment variable (exported by Env when CacheDir is
// set) or its platform default. Verified against restic 0.17.3
// (cmd/restic/cmd_cache.go: flags --cleanup/--max-age/--no-size, no repo open).
func CacheCleanupArgs() []string {
	return []string{"cache", "--cleanup"}
}

// ---- execution helper ------------------------------------------------------

// Env returns the process environment plus restic's auth and backend credentials
// for mode m: the repo password (or insecure-no-password), the rclone config when
// the file exists, and any backend creds (S3 AWS_*, REST RESTIC_REST_*) in m.Env.
// Credentials travel via env, never argv/logs. Shared by run() and DumpZip.
// maxProcs caps how many CPU threads each restic CHILD PROCESS uses, exported to
// it as GOMAXPROCS ([558], issue #189).
// ---------------------------------------------------------------------------
// restic is a Go program, so with no GOMAXPROCS it takes every core the host has
// for compression and encryption. Reported from a 12-thread i5-1235U that sat at
// 93-99% on every core and 100 °C for the length of a backup, summarised by its
// owner as "Makes backups slow." Nothing capped it: the only throttles this
// engine had were --limit-upload/--limit-download, which is bandwidth, not CPU.
//
// Zero means "every core", restic's own default, so an installation that never
// touches the setting behaves exactly as before.
//
// PACKAGE-LEVEL rather than a field on Restic, deliberately. Every method here
// takes a VALUE receiver, so an atomic inside the struct would be copied on
// every call — `go vet` rejects that outright (copylocks), and converting some
// thirty methods plus every construction site to pointers is a far larger change
// than this warrants. It is also the honest model: this is not state belonging
// to one repository handle, it is a policy about how much of THIS PROCESS's
// machine its children may use, and there is exactly one such process.
var maxProcs atomic.Int64

// SetMaxProcs caps the CPU threads each restic child may use (0 = every core).
// Safe to call while a backup is running: the next child picks it up, the one in
// flight keeps the value it started with.
func SetMaxProcs(n int) {
	if n < 0 {
		n = 0
	}
	maxProcs.Store(int64(n))
}

// MaxProcs reports the current cap (0 = every core).
func MaxProcs() int { return int(maxProcs.Load()) }

// memLimitMB is the soft memory limit in MiB handed to each restic child as
// GOMEMLIMIT. Zero sets none.
var memLimitMB atomic.Int64

// SetMemLimitMB sets the soft memory limit of the restic children started from
// now on. restic collects garbage harder as it nears the limit, and keeps
// running past it when it needs more.
func SetMemLimitMB(n int) {
	memLimitMB.Store(int64(max(n, 0)))
}

// MemLimitMB reports the current limit in MiB (0 = none).
func MemLimitMB() int { return int(memLimitMB.Load()) }

// Env is the environment restic runs in under m, with its password and the
// credentials of its storage among it.
func (r Restic) Env(m Mode) []string {
	env := os.Environ()
	if m.Encrypted {
		env = append(env, "RESTIC_PASSWORD="+m.Password)
	} else {
		env = append(env, "RESTIC_INSECURE_NO_PASSWORD=true")
	}
	// Withheld when the mode asks for no ambient credentials: this file holds THIS
	// instance's rclone remotes, and rclone would use them for whatever endpoint
	// the location names, regardless of Env. See Mode.NoAmbientCreds.
	if r.RcloneConfig != "" && !m.NoAmbientCreds {
		if _, statErr := os.Stat(r.RcloneConfig); statErr == nil {
			env = append(append(env, "RCLONE_CONFIG="+r.RcloneConfig), r.RcloneEnv...)
		}
	}
	if r.CacheDir != "" {
		env = append(env, "RESTIC_CACHE_DIR="+r.CacheDir)
	}
	// Proton Drive keeps an upload that broke off as a draft and refuses the
	// file name until the draft goes, so one failed upload would stop every
	// later copy. A pack's name is the hash of its content, so replacing the
	// draft loses nothing.
	env = append(env, "RCLONE_PROTONDRIVE_REPLACE_EXISTING_DRAFT=true")
	// GOMAXPROCS caps restic's own worker parallelism ([558]). Appended before
	// m.Env so a caller could still override it deliberately.
	if n := maxProcs.Load(); n > 0 {
		env = append(env, "GOMAXPROCS="+strconv.FormatInt(n, 10))
	}
	if n := memLimitMB.Load(); n > 0 {
		env = append(env, "GOMEMLIMIT="+strconv.FormatInt(n, 10)+"MiB")
	}
	env = append(env, m.Env...)
	return env
}

// run executes restic with the given args and mode.  The password is injected
// via env (RESTIC_PASSWORD or RESTIC_INSECURE_NO_PASSWORD=true), never via
// argv.  On failure, full stderr is logged server-side but only a scrubbed
// error is returned to the caller.
func (r Restic) run(ctx context.Context, args []string, m Mode) ([]byte, error) {
	return r.runIn(ctx, "", args, m)
}

// runIn is run with a working directory. restic resolves a relative target and
// the absolute paths it matches excludes against from its own cwd, and Go's
// os.Getwd prefers PWD over the resolved path, so a caller that runs inside a
// symlinked or automounted directory gets the path it asked for only when PWD
// says so. Go's exec fills PWD in by itself only when Env is nil, which it
// never is here.
func (r Restic) runIn(ctx context.Context, dir string, args []string, m Mode) (out []byte, err error) {
	if err := checkRepoArgs(args); err != nil {
		return nil, err
	}
	r.unlockLeft(ctx, args, m)
	if subcommand(args) == "backup" {
		left := watchRepo(args)
		defer func() {
			if lErr := left(); lErr != nil {
				out, err = nil, lErr
			}
		}()
	}
	ctx, cmd, done := r.command(ctx, m, args...)
	defer done()
	env := r.Env(m)
	if m.Root != "" {
		// The working directory is resolved inside the new root, where the
		// one this process has may not exist.
		chrootInto(cmd, m.Root)
		if dir == "" {
			dir = "/"
		}
	}
	if dir != "" {
		cmd.Dir = dir
		env = append(env, "PWD="+dir)
	}
	// When a progress sink is present (backup/restore), stream stdout so each
	// --json "status" line's percentage reaches the UI live; otherwise capture
	// the full output in one shot (the default for snapshots/ls/check/forget).
	if sink := progress.SinkFrom(ctx); sink != nil {
		// restic emits periodic --json "status" progress only when stdout is a
		// TTY or RESTIC_PROGRESS_FPS is set. Our stdout is a pipe, so without this
		// restic prints only the final summary and the bar would never fill.
		cmd.Env = append(env, "RESTIC_PROGRESS_FPS=3")
		// Of the commands that run with a sink, backup alone prints status
		// lines. A forget on the same context is no silence worth measuring.
		ended := func() {}
		if subcommand(args) == "backup" {
			ended = reporting(ctx)
		}
		out, err = runStreaming(cmd, args, sink, WatcherFrom(ctx))
		ended()
	} else {
		cmd.Env = env
		out, err = runBuffered(ctx, cmd, args)
	}
	return out, ctxCancelErr(ctx, args, err)
}

// ctxCancelErr re-wraps a command failure that was actually caused by ctx being
// cancelled or hitting its deadline. exec.CommandContext kills the child on
// cancel, which cmd.Run/Wait reports as a generic *ExitError ("signal: killed")
// with NO context error in its chain; runError would then scrub that into a
// plain "restic <sub> failed", and every finish site — which tells a user
// cancel from a real failure via errors.Is(err, context.Canceled) — would
// misrecord the cancel as "failed" (which is exactly what defeated the cancel
// feature in production). When ctx is done we therefore return an error WRAPPING
// ctx.Err() so errors.Is holds. A deadline stays context.DeadlineExceeded (NOT
// Canceled), so a restore wedged past its 48h cap is still recorded "failed" —
// correct. When ctx is not done the original (scrubbed) error is returned as-is.
// A cause the caller gave the cancel is what the error names.
func ctxCancelErr(ctx context.Context, args []string, err error) error {
	if err != nil && ctx.Err() != nil {
		return fmt.Errorf("restic %s cancelled: %w", subcommand(args), context.Cause(ctx))
	}
	return err
}

// runBuffered runs restic capturing all stdout into a buffer. When ctx stopped
// the run, stderr only holds restic's reaction to the signal ("signal
// terminated received", "context canceled" for every tree it was walking), so
// it stays out of the log and the caller reports the stop.
func runBuffered(ctx context.Context, cmd *exec.Cmd, args []string) ([]byte, error) {
	var stdout bytes.Buffer
	stderr := stderrWatch{stop: cmd.Cancel}
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := runTied(cmd); err != nil {
		if stderr.bucketMissing {
			return nil, fmt.Errorf("restic %s failed: %w", subcommand(args), ErrBucketMissing)
		}
		if werr := backupExit3Err(args, err, stderr.String()); werr != nil {
			return stdout.Bytes(), werr
		}
		if nerr := repoNotExistErrFor(args, err, stderr.String()); nerr != nil {
			return nil, nerr
		}
		if ctx.Err() != nil {
			return nil, stderrError(args, stderr.String())
		}
		return nil, runError(args, err, stderr.String())
	}
	if werr := backupPassedOverErr(args, stderr.String()); werr != nil {
		return stdout.Bytes(), werr
	}
	return stdout.Bytes(), nil
}

// runWithStdin runs restic with its stdin wired to rd (for `backup --stdin`,
// such as the raw image of a zvol), capturing stdout into a buffer.
// Mirrors runBuffered exactly, except the command's INPUT is a stream rather
// than local files reachable by path — there was no prior "stream INTO
// restic" execution helper in this file to reuse (runToWriter/DumpZip only
// stream OUT of restic); this is new plumbing modeled on runBuffered's
// buffered-stdout shape and Backup's exit-3 handling (see BackupStdin).
func runWithStdin(cmd *exec.Cmd, args []string, rd io.Reader) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	cmd.Stdin = rd
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := runTied(cmd); err != nil {
		if werr := backupExit3Err(args, err, stderr.String()); werr != nil {
			return stdout.Bytes(), werr
		}
		return nil, runError(args, err, stderr.String())
	}
	return stdout.Bytes(), nil
}

// runToWriter runs restic streaming stdout straight into w (for `dump` zip
// downloads), capturing stderr so a scrubbed reason is returned on failure.
func runToWriter(cmd *exec.Cmd, args []string, w io.Writer) error {
	var stderr bytes.Buffer
	cmd.Stdout = w
	cmd.Stderr = &stderr
	if err := runTied(cmd); err != nil {
		return runError(args, err, stderr.String())
	}
	return nil
}

// scanLines runs cmd with stdout piped, invoking onLine for every complete
// line written before the process exits, while still accumulating the full
// output so a trailing summary line can be parsed afterwards. Shared
// scaffolding for runStreaming (restic backup/restore's --json "status"
// lines) and runStreamingCopy (restic copy's plain-text progress line, which
// has no --json mode at all — see Restic.Copy's doc comment); the two differ
// only in what a line means, not in how it is read.
func scanLines(cmd *exec.Cmd, args []string, onLine func(line []byte)) ([]byte, error) {
	stderr := stderrWatch{stop: cmd.Cancel}
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("restic %s: stdout pipe: %w", subcommand(args), err)
	}
	if err := startTied(cmd); err != nil {
		return nil, runError(args, err, stderr.String())
	}

	out := scanStdout(stdout, args, onLine)
	if err := cmd.Wait(); err != nil {
		if stderr.bucketMissing {
			return nil, fmt.Errorf("restic %s failed: %w", subcommand(args), ErrBucketMissing)
		}
		if werr := backupExit3Err(args, err, stderr.String()); werr != nil {
			return out, werr
		}
		return nil, runError(args, err, stderr.String())
	}
	if werr := backupPassedOverErr(args, stderr.String()); werr != nil {
		return out, werr
	}
	return out, nil
}

// scanLinesStderr is scanLines for the one caller that needs restic's stderr as
// well: a backup taken from a command, whose child's own output arrives there
// prefixed with "subprocess ". Exit 3 stays a hard failure, because a snapshot
// restic wrote from a stream it could not read to the end must not be trusted.
func scanLinesStderr(cmd *exec.Cmd, args []string, onLine func(line []byte)) ([]byte, string, error) {
	stderr := &headTailBuffer{max: subprocessStderrCap}
	cmd.Stderr = stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, "", fmt.Errorf("restic %s: stdout pipe: %w", subcommand(args), err)
	}
	if err := startTied(cmd); err != nil {
		return nil, stderr.String(), commandRunError(args, err, stderr.String())
	}

	out := scanStdout(stdout, args, onLine)
	if err := cmd.Wait(); err != nil {
		return out, stderr.String(), commandRunError(args, err, stderr.String())
	}
	return out, stderr.String(), nil
}

// scanStdout hands every complete line of r to onLine and returns the whole
// output, so a trailing summary line can be parsed afterwards.
func scanStdout(r io.Reader, args []string, onLine func(line []byte)) []byte {
	var out bytes.Buffer
	sc := bufio.NewScanner(r)
	// Status/summary lines are normally small, but a status line embeds the
	// current file path, which can be very long. Allow up to 16 MiB so a giant
	// path can't overflow the scanner and make a successful backup look failed
	// (the trailing summary line would be lost after a token-too-long abort).
	sc.Buffer(make([]byte, 0, 64*1024), 16<<20)
	for sc.Scan() {
		line := sc.Bytes()
		out.Write(line)
		out.WriteByte('\n')
		onLine(line)
	}
	// A scanner error (e.g. an over-long line) is logged, not fatal: still wait
	// for the process and let the caller parse whatever output was captured.
	if scErr := sc.Err(); scErr != nil {
		log.Printf("restic %s: stdout scan: %v", subcommand(args), scErr)
		// Drain the rest of stdout so restic doesn't block writing to a full pipe,
		// which would hang the caller's cmd.Wait.
		_, _ = io.Copy(io.Discard, r)
	}
	return out.Bytes()
}

// subprocessStderrCap is how much of each end of restic's stderr a backup taken
// from a command keeps. The head holds the dump's pid line, which the orphan
// stop needs, the tail holds whatever explained a failure.
const subprocessStderrCap = 128 << 10

// headTailBuffer keeps the first and the last max bytes written to it. A
// newline is inserted where content was dropped, so a line from the head is
// never fused with one from the tail.
type headTailBuffer struct {
	max     int
	written int
	head    []byte
	tail    []byte
}

func (b *headTailBuffer) Write(p []byte) (int, error) {
	n := len(p)
	b.written += n
	if room := b.max - len(b.head); room > 0 {
		take := min(len(p), room)
		b.head = append(b.head, p[:take]...)
		p = p[take:]
	}
	if len(p) > b.max {
		p = p[len(p)-b.max:]
	}
	b.tail = append(b.tail, p...)
	if extra := len(b.tail) - b.max; extra > 0 {
		b.tail = b.tail[:copy(b.tail, b.tail[extra:])]
	}
	return n, nil
}

func (b *headTailBuffer) String() string { return b.join("") }

func (b *headTailBuffer) full() bool { return len(b.head) == b.max }

// join puts middle where content was dropped. The partial lines on both sides
// of the cut go as well, since half a line reads as an error of its own.
func (b *headTailBuffer) join(middle string) string {
	if len(b.head)+len(b.tail) == b.written {
		return string(b.head) + string(b.tail)
	}
	head, tail := string(b.head), string(b.tail)
	if i := strings.LastIndexByte(head, '\n'); i >= 0 {
		head = head[:i+1]
	} else {
		head += "\n"
	}
	if i := strings.IndexByte(tail, '\n'); i >= 0 {
		tail = tail[i+1:]
	}
	return head + middle + tail
}

// streamLines is scanLines without the accumulating buffer: it runs cmd with
// stdout piped and invokes onLine for every complete line, keeping NOTHING.
// scanLines' `out bytes.Buffer` exists so a trailing summary line can be parsed
// after the fact; a listing has no summary line and its output is unbounded, so
// retaining it is pure cost. See LsStream's doc comment for the measured
// numbers that made this its own helper rather than a scanLines call.
//
// A SCANNER ERROR IS FATAL HERE, unlike in scanLines. scanLines logs and
// swallows it on purpose: a backup's trailing summary line has to survive an
// over-long status line in the middle of the run. A LISTING has no such
// remainder to salvage — every line dropped is a node the caller never sees, so
// swallowing it would hand back a silently short stream that the process's own
// exit code 0 then certifies as complete. That is issue #175's defect on a
// different feeder: a fraction presented as a total. The process is still
// reaped (drain, then Wait) so nothing is left blocked on a full pipe, but the
// scan error wins over a clean exit.
func streamLines(cmd *exec.Cmd, args []string, onLine func(line []byte)) error {
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("restic %s: stdout pipe: %w", subcommand(args), err)
	}
	if err := startTied(cmd); err != nil {
		return runError(args, err, stderr.String())
	}
	sc := bufio.NewScanner(stdout)
	// One node object per line; a node embeds its full path, which can be very
	// long. Same 16 MiB ceiling scanLines uses, for the same reason.
	sc.Buffer(make([]byte, 0, 64*1024), 16<<20)
	for sc.Scan() {
		onLine(sc.Bytes())
	}
	scErr := sc.Err()
	if scErr != nil {
		log.Printf("restic %s: stdout scan: %v", subcommand(args), scErr)
		// Drain the rest of stdout so restic doesn't block writing to a full pipe,
		// which would hang cmd.Wait below.
		_, _ = io.Copy(io.Discard, stdout)
	}
	if err := cmd.Wait(); err != nil {
		return runError(args, err, stderr.String())
	}
	if scErr != nil {
		return fmt.Errorf("restic %s: stdout scan: %w", subcommand(args), scErr)
	}
	return nil
}

// LsStream lists a snapshot's nodes like Ls, but hands each FileEntry to
// onEntry as the line is read and retains none of them.
//
// Do NOT "simplify" this back onto Ls. Ls buffers restic's ENTIRE stdout and
// parseFileEntries then bytes.Splits that buffer into one slice header per
// node: measured on a 672k-node snapshot that is 1355 MiB retained heap and
// 1610 MiB of churn, inside a container that typically runs under a memory cap.
// This streaming form measured 1 to 3 MiB retained on the same snapshot.
// Nothing in the type system prevents the collapse, so the reason lives here.
//
// onEntry is called on the reading goroutine, in restic's own emission order
// (a depth-first walk of the snapshot tree). The leading snapshot-metadata
// line and any non-node line are skipped, exactly as parseFileEntries does.
func (r Restic) LsStream(ctx context.Context, repo, snapshotID string, m Mode, onEntry func(FileEntry)) error {
	args := LsArgs(repo, snapshotID, m)
	if err := checkRepoArgs(args); err != nil {
		return err
	}
	ctx, cmd, done := r.command(ctx, m, args...)
	defer done()
	cmd.Env = r.Env(m)
	err := streamLines(cmd, args, func(line []byte) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			return
		}
		var e FileEntry
		if uErr := json.Unmarshal(line, &e); uErr != nil {
			return // skip non-node lines (the snapshot-metadata header)
		}
		if e.Path == "" || e.Path == "/" {
			return
		}
		onEntry(e)
	})
	return ctxCancelErr(ctx, args, err)
}

// runStreaming runs restic and scans its --json stdout line by line, forwarding
// each "status" line's percent_done to the sink while still accumulating the
// full output so a trailing summary line can be parsed afterwards.
func runStreaming(cmd *exec.Cmd, args []string, sink progress.Sink, watch ProgressWatcher) ([]byte, error) {
	return scanLines(cmd, args, func(line []byte) {
		if pct, ok := statusPercent(line); ok {
			sink(pct)
		}
		// The second, optional reader: the full counter set, for callers that
		// need to know whether anything is still HAPPENING rather than how far
		// along it is. Parsed separately from statusPercent above rather than
		// folded into it, so the progress bar keeps working byte-for-byte as
		// before even if this ever changes.
		if watch != nil {
			if p, ok := ParseProgress(line); ok {
				watch(p)
			}
		}
	})
}

// copyStartedRe matches restic copy's per-snapshot section header — "  copy
// started, this may take a while..." (see cmd/restic/cmd_copy.go's
// copyTreeBatched) — which marks the point restic begins a NEW snapshot's own
// pack-copy counter (see copyStatusPercent). Anchored to the START of the
// line (past any leading whitespace — restic's own indent, verified against
// the real transcript in restic_copy_progress_internal_test.go), not a bare
// substring search anywhere in the line: a substring match would let a
// domain whose backed-up path literally contains the text "copy started"
// (e.g. "/mnt/user/copy started backups") fire a spurious extra
// snapshot-boundary if that path is ever echoed back on some OTHER line of
// copy's output, inflating the live "snapshot k of N" count. The trailing
// wording ("...this may take a while...") is still left unanchored so a
// future restic punctuation/wording tweak doesn't silently stop
// snapshot-boundary detection — worst case a boundary is missed and the
// count just undercounts for that run, never a crash.
var copyStartedRe = regexp.MustCompile(`(?i)^\s*copy started`)

// copyPercentRe matches the LEADING shape of restic copy's own plain-text
// progress line — there is no --json mode for `copy` at all (see Restic.Copy's
// doc comment) — e.g. "[0:13] 50.00%  2 / 4 packs copied" (built from
// internal/ui/progress/terminal.go's `"[%s] %s  %d / %d %s"` with
// ui.FormatPercent's `"%3.2f%%"`). Deliberately anchored only to the bracketed
// elapsed-time prefix and the percent itself, NOT the trailing " X / Y packs
// copied" wording, so a future restic release changing that trailing text
// still parses a real percentage instead of silently breaking.
var copyPercentRe = regexp.MustCompile(`^\[[0-9:]+\]\s+([0-9]+(?:\.[0-9]+)?)%`)

// copyStatusPercent extracts the 0..100 percentage from one line of restic
// copy's plain-text progress output. Returns ok=false for any other line —
// the snapshot header, "copy started", a summary, or (see
// internal/ui/progress/terminal.go's newProgressMax "max==0" branch) a line
// restic prints before it knows a pack total yet, which has no "%" at all.
// Never errors: an unrecognized line just carries no percentage this tick,
// exactly like statusPercent's JSON counterpart degrades on a line it does
// not understand — a future restic wording change fails to show a percentage
// for that run, not a crash.
func copyStatusPercent(line []byte) (float64, bool) {
	m := copyPercentRe.FindSubmatch(line)
	if m == nil {
		return 0, false
	}
	pct, err := strconv.ParseFloat(string(m[1]), 64)
	if err != nil {
		return 0, false
	}
	if pct < 0 {
		pct = 0
	} else if pct > 100 {
		pct = 100 // defensive: restic's own FormatPercent already clamps to 100, but never trust a text scrape past what it claims to guarantee
	}
	return pct, true
}

// runStreamingCopy runs restic copy, scanning its plain-text stdout (no
// --json mode exists for this subcommand — see Restic.Copy's doc comment)
// line by line: a "copy started" section header (copyStartedRe) advances a
// LOCAL 1-based snapshot index (restic itself never numbers these sections —
// this is purely runStreamingCopy's own count of how many boundaries it has
// seen), and a percentage line (copyStatusPercent) reports that snapshot's
// own live pack-copy percentage to sink. A percentage line seen before any
// recognized boundary (idx still 0) is defensively attributed to snapshot 1
// rather than 0, in case a future restic version reorders/renames the header.
func runStreamingCopy(cmd *exec.Cmd, args []string, sink progress.CopySink) ([]byte, error) {
	idx := 0
	return scanLines(cmd, args, func(line []byte) {
		if copyStartedRe.Match(line) {
			idx++
			return
		}
		if pct, ok := copyStatusPercent(line); ok {
			snap := idx
			if snap == 0 {
				snap = 1
			}
			sink(progress.CopyProgress{SnapshotIndex: snap, Percent: pct})
		}
	})
}

// ErrRestoreMetadataOnly tags a restore failure whose ONLY errors were per-file
// ownership/permission/metadata errors on the RESTORE TARGET: every file's data
// was extracted, but restic could not set its ownership/permissions/timestamps/
// xattrs. That is the norm on an Unraid /mnt/user (FUSE shfs) share, which refuses
// chown/xattr even for root — the same reason the flash domain streams a zip
// instead of restoring to disk (see DumpZip). The files restore treats it as
// success-with-warning (RestoreMetadataWarning) rather than a hard failure;
// genuine failures (missing snapshot, no space, unreachable repo, corruption)
// never carry it. Detect it with errors.Is(err, ErrRestoreMetadataOnly).
var ErrRestoreMetadataOnly = errors.New("restore completed but file ownership/metadata could not be set on the target")

// RestoreMetadataWarning is the user-facing reason recorded on a restore that
// finished success-with-warning because the target (an Unraid /mnt/user FUSE
// share) refused the ownership/metadata restore. All file data is present.
const RestoreMetadataWarning = "restored; could not set original ownership on the share, which is normal on /mnt/user"

// metadataOnlyRestoreErr wraps a restore failure as metadata-only. It keeps the
// ordinary scrubbed failure message (so callers that merely DISPLAY the error —
// e.g. the container to-path restore — behave exactly as before) while satisfying
// errors.Is(err, ErrRestoreMetadataOnly) for the files restore.
type metadataOnlyRestoreErr struct{ msg string }

func (e *metadataOnlyRestoreErr) Error() string { return e.msg }

func (e *metadataOnlyRestoreErr) Is(target error) bool { return target == ErrRestoreMetadataOnly }

// ErrBackupSourceUnreadable tags a BACKUP that exited with restic's code 3 ("at
// least one source file could not be read"): restic DID create the snapshot but
// skipped one or more source files it could not read. That is normal when backing
// up a live, actively-written directory (e.g. OpenCloud's NATS/metadata volume,
// whose stream files rotate mid-scan) and is not a real failure. Restic.Backup
// treats it as success (parses the summary, logs the skipped files); genuine
// failures (exit 1, unreachable/locked/corrupt repo, out of space) carry a
// different exit code and never this. Detect with errors.Is(err, ErrBackupSourceUnreadable).
var ErrBackupSourceUnreadable = errors.New("backup completed but at least one source file could not be read")

type backupUnreadableErr struct{ msg string }

func (e *backupUnreadableErr) Error() string { return e.msg }

func (e *backupUnreadableErr) Is(target error) bool { return target == ErrBackupSourceUnreadable }

// ErrRepositoryNotExist tags a run that restic ended with exit code 10: the
// location holds no repository yet. A section that was never backed up is in
// that state on every page load, so restic's stderr for it stays out of the
// log and the caller decides whether the absence matters.
var ErrRepositoryNotExist = errors.New("repository does not exist")

type repoNotExistErr struct{ msg string }

func (e *repoNotExistErr) Error() string { return e.msg }

func (e *repoNotExistErr) Is(target error) bool { return target == ErrRepositoryNotExist }

// resticExitNoRepository is the code restic exits with, from 0.17 on, when the
// repository does not exist.
const resticExitNoRepository = 10

func repoNotExistErrFor(args []string, err error, stderr string) error {
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != resticExitNoRepository {
		return nil
	}
	return &repoNotExistErr{msg: stderrError(args, stderr).Error()}
}

// ErrRepoLocked is restic's exit 11: another process holds a lock on the
// repository that keeps this command out.
var ErrRepoLocked = errors.New("repository is locked")

// ErrWrongPassword is restic's exit 12: no key of the repository opens with
// the password.
var ErrWrongPassword = errors.New("wrong password or no key found")

// exitSentinels are the failures restic names by exit code from 0.17 on.
var exitSentinels = map[int]error{
	resticExitNoRepository: ErrRepositoryNotExist,
	11:                     ErrRepoLocked,
	12:                     ErrWrongPassword,
}

// exitCodeErr keeps restic's own message and adds the sentinel its exit code
// names, so errors.Is finds either.
type exitCodeErr struct {
	err      error
	sentinel error
}

func (e *exitCodeErr) Error() string   { return e.err.Error() }
func (e *exitCodeErr) Unwrap() []error { return []error{e.err, e.sentinel} }

func withExitCode(runErr, err error) error {
	var ee *exec.ExitError
	if !errors.As(runErr, &ee) {
		return err
	}
	if sentinel, ok := exitSentinels[ee.ExitCode()]; ok {
		return &exitCodeErr{err: err, sentinel: sentinel}
	}
	return err
}

// ErrBucketMissing is the server's own answer that a repository's bucket does
// not exist.
var ErrBucketMissing = errors.New("the server says this bucket does not exist")

// bucketMissingRe matches restic's retry line for a missing bucket. A file with
// these words in its name gets no such line.
var bucketMissingRe = regexp.MustCompile(`(?i)returned error, retrying[^\n]*the specified bucket does not exist`)

// stderrWatch is restic's stderr, which stops the run once the server says the
// bucket is missing. restic retries that answer for 15 minutes per call, as it
// does a server that is down, and no wait brings a bucket back. Anything else
// stays with restic's retries, since a server can come back. The buffer is a
// field, as an embedded one would hand io.Copy its ReadFrom and pass Write by.
//
// Each line is matched once, as it is completed, and only both ends of the
// output are kept: a restore that cannot set the owner of any file writes a
// line per file, and restic waits on a full pipe for as long as this takes.
// From the dropped middle it keeps the first lines that are not such an
// ownership error, so a real one there still fails the restore.
type stderrWatch struct {
	buf           headTailBuffer
	line          []byte
	middle        []string
	stop          func() error
	bucketMissing bool
}

// maxMiddleLines bounds the lines kept from the dropped middle of stderr.
const maxMiddleLines = 20

func (w *stderrWatch) Write(p []byte) (int, error) {
	if w.buf.max == 0 {
		w.buf.max = subprocessStderrCap
	}
	n, err := w.buf.Write(p)
	if w.bucketMissing {
		return n, err
	}
	w.line = append(w.line, p...)
	for {
		end := bytes.IndexByte(w.line, '\n')
		if end < 0 {
			break
		}
		if w.stop != nil && bucketMissingRe.Match(w.line[:end]) {
			w.bucketMissing = true
			_ = w.stop()
			w.line = nil
			return n, err
		}
		if w.buf.full() {
			w.keepFromMiddle(w.line[:end])
		}
		w.line = w.line[end+1:]
	}
	// A line restic never ends is no retry line, and holding all of it would
	// bring the rescans back.
	if len(w.line) > maxStderrLine {
		w.line = w.line[len(w.line)-maxStderrLine:]
	}
	// A fresh copy, so the lines already matched do not stay behind it.
	w.line = slices.Clone(w.line)
	return n, err
}

// maxStderrLine is the longest unfinished stderr line kept for the match.
const maxStderrLine = 64 << 10

func (w *stderrWatch) keepFromMiddle(raw []byte) {
	if len(w.middle) == maxMiddleLines {
		return
	}
	line := strings.TrimSpace(string(raw))
	if line == "" || errorCountRe.MatchString(line) {
		return
	}
	if cause, ok := itemErrorCause(line); ok && isPermCause(cause) {
		return
	}
	w.middle = append(w.middle, line)
}

func (w *stderrWatch) String() string {
	if len(w.middle) == 0 {
		return w.buf.String()
	}
	return w.buf.join(strings.Join(w.middle, "\n") + "\n")
}

// backupExit3Err returns a backupUnreadableErr (success-with-warning) when a BACKUP
// command exited with restic's code 3 (source file unreadable), else nil. It is
// deliberately conservative: only exit code EXACTLY 3 on a "backup" subcommand
// qualifies, so any other failure (a different exit code, or a non-backup command)
// stays a hard error and is never masked as success.
func backupExit3Err(args []string, err error, stderr string) error {
	if subcommand(args) != "backup" {
		return nil
	}
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 3 {
		return nil
	}
	log.Printf("restic backup: exit 3 (at least one source file could not be read); snapshot created, some files skipped. stderr: %s", stderr)
	msg := "at least one source file could not be read"
	if skipped := unreadableItems(stderr); skipped != "" {
		msg = skipped
	} else if reason := lastReason(stderr); reason != "" {
		msg = reason
	}
	return &backupUnreadableErr{msg: msg}
}

// backupPassedOverErr is the exit 3 warning for a backup that exited 0 but
// named items it passed over. restic 0.20.0 on Windows does that for a name
// that ends in a dot or a space, which Windows cannot open.
func backupPassedOverErr(args []string, stderr string) error {
	if subcommand(args) != "backup" {
		return nil
	}
	skipped := unreadableItems(stderr)
	if skipped == "" {
		return nil
	}
	log.Printf("restic backup: exit 0 with items passed over; stderr: %s", stderr)
	return &backupUnreadableErr{msg: skipped}
}

// maxUnreadableItems bounds how many skipped files the reason of an exit 3
// names; the rest are counted.
const maxUnreadableItems = 5

// unreadableItems names the files a backup skipped, from the per-item error
// lines restic --json writes, each with restic's own message, which carries
// the path. They are what the person has to fix, so the paths stay in. A
// file the scan passed over is named by its item alone: on Windows the
// message drops the dot or space the name ends in, which is why the file
// could not be read. A file another program held open is named by its item
// and inUseSuffix, as the message is in the language of Windows.
func unreadableItems(stderr string) string {
	var named []string
	seen := map[string]bool{}
	more := 0
	for _, line := range strings.Split(stderr, "\n") {
		var e restoreJSONError
		if !strings.HasPrefix(strings.TrimSpace(line), "{") || json.Unmarshal([]byte(strings.TrimSpace(line)), &e) != nil || e.MessageType != "error" {
			continue
		}
		var msg string
		switch {
		case e.During == "scan" && e.Item != "":
			msg = cmp.Or(hostfs.Virtual(e.Item), e.Item)
		case e.Item != "" && heldOpen(e.Error.Message):
			msg = cmp.Or(hostfs.Virtual(e.Item), e.Item) + inUseSuffix
		default:
			msg = strings.Join(strings.Fields(cmp.Or(e.Error.Message, e.Item)), " ")
		}
		if msg == "" || seen[msg] {
			continue
		}
		seen[msg] = true
		if len(named) == maxUnreadableItems {
			more++
			continue
		}
		named = append(named, msg)
	}
	out := strings.Join(named, "; ")
	if more > 0 {
		out += fmt.Sprintf(" (+%d more)", more)
	}
	return out
}

// inUseSuffix follows the path of a skipped file that another program held
// open. Closing that program is all it takes, so the run names these files
// apart from the rest.
const inUseSuffix = " is open in another program"

var moreItemsRe = regexp.MustCompile(` \(\+\d+ more\)$`)

// FilesInUse splits the files another program held open off a backup's
// Summary.Unreadable. The count of files left unnamed stays with the rest.
func FilesInUse(unreadable string) (inUse []string, rest string) {
	items, more := unreadable, ""
	if loc := moreItemsRe.FindStringIndex(items); loc != nil {
		items, more = items[:loc[0]], items[loc[0]:]
	}
	var others []string
	for _, item := range strings.Split(items, "; ") {
		if path, ok := strings.CutSuffix(item, inUseSuffix); ok {
			inUse = append(inUse, path)
		} else if item != "" {
			others = append(others, item)
		}
	}
	return inUse, strings.TrimSpace(strings.Join(others, "; ") + more)
}

// runError logs the full stderr server-side and returns a concise, path-scrubbed
// reason to the caller so the UI shows why restic failed (e.g. "repository is
// already locked") instead of a generic message. runErr carries the exit code.
func runError(args []string, runErr error, stderr string) error {
	log.Printf("restic %s stderr: %s", subcommand(args), stderr)
	return withExitCode(runErr, stderrError(args, stderr))
}

// commandRunError is runError for a backup taken from a command. The lines
// restic forwarded from the command can quote a database row and the log ends
// up in the diagnostics bundle, so the log keeps restic's own lines only. The
// protocol lines the helper writes for BombVault are the last thing a killed
// dump leaves behind, so they are kept out of the reason as well.
func commandRunError(args []string, runErr error, stderr string) error {
	var own, reason []string
	left := 0
	for _, line := range strings.Split(stderr, "\n") {
		if strings.HasPrefix(line, subprocessLinePrefix) {
			left++
			if !strings.Contains(line, dumpProtocolPrefix) {
				reason = append(reason, line)
			}
			continue
		}
		own = append(own, line)
		reason = append(reason, line)
	}
	log.Printf("restic %s stderr (%d lines from the command left out): %s", subcommand(args), left, strings.Join(own, "\n"))
	return stderrError(args, strings.Join(reason, "\n"))
}

// stderrError is the concise, path-scrubbed error runError returns. That of a
// check carries what it found damaged.
func stderrError(args []string, stderr string) error {
	sub := subcommand(args)
	err := reasonError(sub, stderr)
	if sub != "check" {
		return err
	}
	if d := (Damage{Packs: damagedPacks(stderr), Snapshots: damagedSnapshots(stderr)}); len(d.Packs)+len(d.Snapshots) > 0 {
		return &damageErr{error: err, damage: d}
	}
	return err
}

func reasonError(sub, stderr string) error {
	reason := lastReason(stderr)
	if sub == "check" && strings.Contains(reason, damageTally) {
		reason = checkReason(reason, stderr)
	}
	msg := fmt.Sprintf("restic %s failed", sub)
	if reason != "" {
		msg = fmt.Sprintf("restic %s failed: %s", sub, reason)
	}
	// A restore whose only errors were ownership or metadata permission errors on
	// the target (all data extracted, normal on an Unraid /mnt/user FUSE share) is
	// tagged ErrRestoreMetadataOnly, so the files restore and the restore checks
	// can go on. The message text is unchanged, so a caller that does not look
	// for the tag (container to-path, config self-restore) records a failure.
	if sub == "restore" && isMetadataOnlyRestoreFailure(stderr) {
		return &metadataOnlyRestoreErr{msg: msg}
	}
	if signInRefused(stderr) {
		return &signInRefusedErr{msg: msg}
	}
	if sub == "backup" && fsSnapshotFailed(stderr) {
		return &fsSnapshotErr{msg: msg}
	}
	if m := snapshotDamagedRe.FindStringSubmatch(stderr); m != nil {
		return &SnapshotDamagedError{ID: m[1], msg: msg}
	}
	if sub == "check" && checkFoundDamage(stderr) {
		return &repoDamagedErr{msg: msg}
	}
	return errors.New(msg)
}

// ErrRepoDamaged marks a check that read the repository and found damage in it.
var ErrRepoDamaged = errors.New("the repository is damaged")

type repoDamagedErr struct{ msg string }

func (e *repoDamagedErr) Error() string        { return e.msg }
func (e *repoDamagedErr) Is(target error) bool { return target == ErrRepoDamaged }

// damageTally is how restic ends a check that met any error, a lost connection
// included.
const damageTally = "repository contains errors"

var damageMarkers = []string{damageTally, "config or key"}

// notReadMarkers are the traces of a file that did not arrive whole, which
// restic counts among the errors of the repository.
var notReadMarkers = []string{
	"download error", "check successful on second attempt", "dial tcp", "connection refused", "connection reset",
	"broken pipe", "unexpected eof", "i/o timeout", "no such host", "no route to host", "network is unreachable",
	"name resolution", "context deadline exceeded", "context canceled", "permission denied", "forbidden", "unauthorized",
}

func containsMarker(s string, markers []string) bool {
	lower := strings.ToLower(s)
	return slices.ContainsFunc(markers, func(m string) bool { return strings.Contains(lower, m) })
}

// checkFoundDamage reports whether a failed check says that the repository is
// damaged. A file it could not fetch leaves that open, unless it names a
// damaged pack as well.
func checkFoundDamage(stderr string) bool {
	return len(damagedPacks(stderr)) > 0 || containsMarker(stderr, damageMarkers) && !containsMarker(stderr, notReadMarkers)
}

// damagedPackRe finds the line restic check writes for a pack that is missing,
// cut short or has broken contents.
var damagedPackRe = regexp.MustCompile(`(?m)^pack ([0-9a-f]{64})(?:: | contains \d+ errors: ).*$`)

// damagedPacks are the packs a check found damaged, without those it only
// failed to fetch.
func damagedPacks(stderr string) []string {
	var ids []string
	for _, m := range damagedPackRe.FindAllStringSubmatch(stderr, -1) {
		if !containsMarker(m[0], notReadMarkers) && !slices.Contains(ids, m[1]) {
			ids = append(ids, m[1])
		}
	}
	return ids
}

// maxNamedPacks keeps the reason below the length a run record stores.
const maxNamedPacks = 3

// checkReason says what stands behind restic's closing tally: the damaged
// packs, or the first line that names a damaged snapshot or a file that did not
// arrive.
func checkReason(tally, stderr string) string {
	if ids := damagedPacks(stderr); len(ids) > 0 {
		named := ids[:min(len(ids), maxNamedPacks)]
		more := ""
		if rest := len(ids) - len(named); rest > 0 {
			more = fmt.Sprintf(", +%d more", rest)
		}
		return tally + " (damaged packs: " + strings.Join(named, ", ") + more + ")"
	}
	for line := range strings.Lines(stderr) {
		if strings.Contains(line, "retrying after") {
			continue
		}
		if snapshotDamagedRe.MatchString(line) || containsMarker(line, notReadMarkers) {
			return lastReason(line)
		}
	}
	return tally
}

// snapshotDamagedRe finds the snapshot restic names when it cannot load one,
// plain or inside the --json exit error.
var snapshotDamagedRe = regexp.MustCompile(`failed to load snapshot ([0-9a-f]{8,64})\b`)

// ErrSnapshotDamaged marks a run that stopped on a snapshot file restic could
// not read. From 0.20 on that one file fails every command that lists the
// repository's snapshots, while the others are still intact.
var ErrSnapshotDamaged = errors.New("a snapshot in the repository is damaged")

// SnapshotDamagedError names the snapshot that stopped the run, which
// `restic repair snapshots --forget <id>` removes.
type SnapshotDamagedError struct {
	ID  string
	msg string
}

func (e *SnapshotDamagedError) Error() string        { return e.msg }
func (e *SnapshotDamagedError) Is(target error) bool { return target == ErrSnapshotDamaged }

// signInRefusedErr keeps restic's own reason as the message, since rclone's
// line about the token sits earlier in stderr than the reason restic gives.
type signInRefusedErr struct{ msg string }

func (e *signInRefusedErr) Error() string        { return e.msg }
func (e *signInRefusedErr) Is(target error) bool { return target == ErrSignInRefused }

// signInRefusedMarkers are rclone's words for an OAuth token the provider
// refuses.
var signInRefusedMarkers = []string{"invalid_grant", "couldn't fetch token"}

// signInRefused reports whether rclone's output says the provider refused the
// remote's token.
func signInRefused(output string) bool {
	lower := strings.ToLower(output)
	for _, m := range signInRefusedMarkers {
		if strings.Contains(lower, m) {
			return true
		}
	}
	return false
}

// isMetadataOnlyRestoreFailure reports whether a failed restore's stderr shows
// ONLY per-file ownership/permission/metadata errors on the target — i.e. restic
// extracted every file's data but could not set its ownership/permissions on the
// share (the norm on an Unraid /mnt/user FUSE mount). It understands BOTH of
// restic's per-item error phrasings (see itemErrorCause). It is deliberately
// conservative: it requires at least one such per-file permission error and treats
// ANY other content — a Fatal that is not restic's error-count tally, a data/
// space/I-O/read-only/connection/repo error, restic's corruption trailer, or a
// per-file error that is NOT a permission error — as a genuine failure (returns
// false), so a real problem is never masked as success.
func isMetadataOnlyRestoreFailure(stderr string) bool {
	sawPermErr := false
	for _, raw := range strings.Split(plainExitErrors(stderr), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if cause, ok := itemErrorCause(line); ok {
			if !isPermCause(cause) {
				return false // a per-item error that is NOT a permission error
			}
			sawPermErr = true
			continue
		}
		if errorCountRe.MatchString(strings.ToLower(line)) {
			// restic's "There were N errors" tally (often prefixed "Fatal:") — the
			// expected companion to the per-file errors; it names no cause of its own.
			continue
		}
		return false // anything else means we cannot prove it was metadata-only
	}
	return sawPermErr
}

// isPermCause reports whether a per-item error cause is an ownership/permission/
// metadata error on the target (the shape restic emits when it cannot set a
// restored file's ownership/permissions/metadata — observed as thousands of
// "Lchown: operation not permitted" causes restoring onto /mnt/user).
func isPermCause(cause string) bool {
	low := strings.ToLower(cause)
	if strings.Contains(low, "operation not permitted") || strings.Contains(low, "permission denied") {
		return true
	}
	// Windows says "Access is denied" for a file it could not write as well, so
	// only the steps that set a folder's or file's metadata count here.
	return strings.Contains(low, "access is denied") &&
		(strings.Contains(low, "restore timestamp") || strings.Contains(low, "security descriptor") || strings.Contains(low, "attributes"))
}

// statusPercent extracts the 0..100 completion percentage from a restic --json
// "status" line. Returns ok=false for any other line (summary, errors, non-JSON).
func statusPercent(line []byte) (float64, bool) {
	var s struct {
		MessageType string  `json:"message_type"`
		PercentDone float64 `json:"percent_done"`
	}
	if json.Unmarshal(line, &s) != nil || s.MessageType != "status" {
		return 0, false
	}
	pct := s.PercentDone * 100
	if pct < 0 {
		pct = 0
	} else if pct > 100 {
		pct = 100 // restic can briefly report >100% when total_bytes is underestimated mid-scan
	}
	return pct, true
}

// reasonPathRe matches absolute-path-like tokens so they can be stripped from a
// surfaced restic error (defense-in-depth: repo/appdata paths must not leak).
// A path begins at a slash that opens a token, so a ZFS dataset such as
// "tank/vms/disk0" stays readable, and closing punctuation after a path stays
// in the sentence. Replace with "${1}[path]".
var reasonPathRe = regexp.MustCompile(`(^|[\s"'(\[=:,~])(?:/[^\s:"']*[^\s:"').,;\]])+`)

// credentialRe matches a "user:password@" URL-userinfo segment, e.g. the
// backupuser:Tr0ub4dor&3@ in "ftp://backupuser:Tr0ub4dor&3@host/x". The user
// name may be empty or all digits. The closing "@" keeps it off a plain
// "host:port", and the password runs to that "@" across any "/" in it, since
// a slash inside a word is not scrubbed as a path. internal/api and
// internal/virshcli apply the same scrub to their own errors.
//
// It also matches shapes that only look like userinfo, such as the image
// digest in "nginx:1.25@sha256:abc123", which scrubs to
// "[redacted]@sha256:abc123". A tighter pattern would risk letting a real
// password through.
var credentialRe = regexp.MustCompile(`[\w.+%-]*:[^\s@"']+@`)

// scrubSecrets strips absolute-path-like tokens and then URL-embedded
// "user:pass@" credentials from s, in that order.
//
// This order is NOT a correctness requirement — both orders fully redact the
// password — but running credentialRe FIRST produces a worse result: once it
// replaces "user:pass@" with "[redacted]@", the leftover
// "scheme://[redacted]@host" is exactly the path-like shape reasonPathRe
// matches next, so reasonPathRe's pass eats the HOSTNAME right along with it
// (verified: "rest:https://user:pass@storage.example.com:8000/repo" scrubs to
// "rest:https:[path]:8000[path]" — storage.example.com is gone, along with
// any hope of telling which off-site target failed). Running reasonPathRe
// FIRST consumes the bare scheme separator "//" before credentialRe ever
// runs, so the only "word:...@" shape left for credentialRe to match stops at
// the real "@" — producing "[redacted]@storage.example.com:8000[path]"
// instead, which hides the password exactly as well while keeping the
// hostname an operator with multiple off-site targets needs to diagnose a
// failure.
func scrubSecrets(s string) string {
	var b strings.Builder
	last := 0
	for _, m := range keptLocationRe.FindAllStringIndex(s, -1) {
		b.WriteString(scrubOutsideARepoLocation(s[last:m[0]]))
		b.WriteString(scrubKeptLocation(s[m[0]:m[1]]))
		last = m[1]
	}
	b.WriteString(scrubOutsideARepoLocation(s[last:]))
	return b.String()
}

// httpURLRe matches an http(s) URL inside a sentence, such as the one Go's
// HTTP client quotes in `Put "http://nas:8333/bucket/data/ab": EOF`. The path
// scrubber would leave "http:[path]:8333/bucket", which names no server.
var httpURLRe = regexp.MustCompile(`\bhttps?://[^\s"']*[^\s"').,;:]`)

// keptLocationRe finds the parts of a message that keep their host and port:
// remote repository locations and http(s) URLs.
var keptLocationRe = regexp.MustCompile(repoLocationRe.String() + `|` + httpURLRe.String())

var (
	urlQueryRe    = regexp.MustCompile(`[?#].*$`)
	urlUserinfoRe = regexp.MustCompile(`^(https?://)[^@/]*@`)
)

// scrubKeptLocation redacts the secrets inside a location that is otherwise
// shown as written. An http(s) URL loses its userinfo and its query string,
// where a presigned request carries its signature.
func scrubKeptLocation(loc string) string {
	if strings.HasPrefix(loc, "http://") || strings.HasPrefix(loc, "https://") {
		loc = urlUserinfoRe.ReplaceAllString(loc, "${1}[redacted]@")
		return urlQueryRe.ReplaceAllString(loc, "?[redacted]")
	}
	return redact.RcloneParams(repoUserinfoRe.ReplaceAllString(loc, "${1}:${2}[redacted]@"))
}

// scrubOutsideARepoLocation is the original scrubbing, applied to the parts of a
// message that are NOT a remote repository location: paths first, then
// URL-embedded credentials, for the reason the doc comment above gives.
func scrubOutsideARepoLocation(s string) string {
	s = reasonPathRe.ReplaceAllString(s, "${1}[path]")
	return credentialRe.ReplaceAllString(s, "[redacted]@")
}

// repoLocationRe matches a restic REMOTE repository location where it appears
// INSIDE a sentence, rather than as a whole configured value (remoteRepoRe, the
// anchored twin above, answers that question).
//
// It exists because the path scrubber was destroying the one thing a failure
// message about a repository has to carry: which repository. On
// "Fatal: create repository at s3:http://192.168.1.50:8333/bucket failed",
// reasonPathRe eats "//192.168.1.50" and then "/bucket" and leaves
// "s3:http:[path]:8333[path]" - reported as issue #206 by an operator whose S3
// host was rebooting, who accepted the failure and objected to not being able to
// tell WHICH repository it was about. With named repositories (#204) an install
// has several, so that stopped being cosmetic.
//
// A remote location is not a filesystem path. Its host, port and bucket are the
// operator's own storage layout, which errRepoPathGuidance in package api
// already argues is never a credential and never a secret. The credential in one
// is the userinfo, and that is scrubbed structurally below rather than as path
// noise.
var repoLocationRe = regexp.MustCompile(`\b(?:rclone|sftp|rest|s3|b2|azure|gs|swift):[^\s"']+`)

// repoUserinfoRe matches the "user:password@" of a remote repository location,
// anchored to the location's own structure instead of to generic word shapes.
//
// credentialRe cannot do this job here: it would take the scheme and the "//"
// along with the userinfo and leave "[redacted]@host", which hides what kind
// of repository failed. This one is bounded by the scheme on the
// left and by the "@" on the right, and its body excludes whitespace and
// quotes, so it can never cross out of the location it started in.
var repoUserinfoRe = regexp.MustCompile(`\b(rclone|sftp|rest|s3|b2|azure|gs|swift):((?:[A-Za-z0-9+.-]+:)?//)?[^@\s"']*@`)

// lastReason returns the most informative line of stderr, with absolute paths
// scrubbed and the length capped — a concise failure cause for the UI.
//
// restic often ends its output with a generic boilerplate trailer ("Corrupted
// blobs are either caused by hardware issues or software bugs. Please open an
// issue …"), which is useless to the user. We prefer a line that names the
// actual cause (a "Fatal:" line, "unable to save", "hash mismatch", etc.) and
// only fall back to the literal last line when nothing better is present.
func lastReason(stderr string) string {
	stderr = gluedFatalRe.ReplaceAllString(plainExitErrors(stderr), "$1\nFatal:")
	stderr = stackFrameRe.ReplaceAllString(stderr, "")
	var lines []string
	for _, line := range strings.Split(stderr, "\n") {
		if s := strings.TrimSpace(line); s != "" {
			lines = append(lines, s)
		}
	}
	if len(lines) == 0 {
		return ""
	}

	reason := lines[len(lines)-1] // default: the literal last line
	// Prefer a line that names the real cause (scan from the end).
	for i := len(lines) - 1; i >= 0; i-- {
		if isInformativeReason(lines[i]) {
			reason = lines[i]
			break
		}
	}
	// If we still landed on boilerplate, take the last non-boilerplate line.
	if isBoilerplateReason(reason) {
		for i := len(lines) - 1; i >= 0; i-- {
			if !isBoilerplateReason(lines[i]) {
				reason = lines[i]
				break
			}
		}
	}

	// A raw per-item error line (the --json object) is unreadable as-is — show
	// its decoded cause instead (only reachable when restic died before printing
	// its "There were N errors" tally).
	if cause, ok := itemErrorCause(reason); ok {
		reason = cause
	}

	// rclone answers restic with a bare 500 whatever went wrong behind it, and
	// names the cause only on an ERROR line of its own.
	if strings.Contains(reason, "unexpected HTTP response (500)") {
		if cause := lastRcloneError(lines); cause != "" {
			reason += " (rclone: " + cause + ")"
		}
	}

	// restic's restore summary "There were N errors" names a count but not a
	// cause. When that is all we have, append the concrete per-item causes (the
	// per-file errors restic printed during the run — issue #110: with --json
	// those are {"message_type":"error",…} lines, whose message was previously
	// lost) so the UI shows WHY a restore partially failed instead of just a
	// number.
	if errorCountRe.MatchString(reason) {
		if causes, more := itemErrorCauses(lines); len(causes) > 0 {
			reason += ": " + strings.Join(causes, "; ")
			if more > 0 {
				reason += fmt.Sprintf(" (+%d more)", more)
			}
		}
	}

	reason = scrubSecrets(reason)
	if len(reason) > maxReasonLen {
		reason = reason[:maxReasonLen]
	}
	return reason
}

// stackFrameRe matches one call of the stack restic prints below an error it
// did not expect.
var stackFrameRe = regexp.MustCompile(`(?m)^\S+\n\t\S+\.(?:go|s):\d+$`)

// gluedFatalRe finds a "Fatal:" that does not start its line: restic prints
// some warnings without a newline, and the fatal error lands behind them.
var gluedFatalRe = regexp.MustCompile(`([^\n])Fatal:`)

// exitErrorPrefix starts the object restic writes to stderr for the error it
// exits with when --json is set.
const exitErrorPrefix = `{"message_type":"exit_error"`

// plainExitErrors replaces each JSON exit error in stderr with its message, so
// a run with --json reads like one without. The object can be glued to the
// end of a warning, like a plain "Fatal:" line.
func plainExitErrors(stderr string) string {
	if !strings.Contains(stderr, exitErrorPrefix) {
		return stderr
	}
	lines := strings.Split(stderr, "\n")
	for i, line := range lines {
		at := strings.Index(line, exitErrorPrefix)
		if at < 0 {
			continue
		}
		var e struct {
			Message string `json:"message"`
		}
		if json.Unmarshal([]byte(line[at:]), &e) == nil {
			lines[i] = line[:at] + "\n" + strings.TrimRight(e.Message, "\n")
		}
	}
	return strings.Join(lines, "\n")
}

// rcloneErrorRe is an ERROR line rclone writes into restic's stderr while
// restic reaches a repository through it, after the date and time rclone puts
// in front.
var rcloneErrorRe = regexp.MustCompile(`^(?:\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2}(?:\.\d+)? )?ERROR : (.+)$`)

func lastRcloneError(lines []string) string {
	for i := len(lines) - 1; i >= 0; i-- {
		if m := rcloneErrorRe.FindStringSubmatch(lines[i]); m != nil {
			return m[1]
		}
	}
	return ""
}

// maxReasonLen caps the surfaced failure reason. It must hold the error-count
// tally plus up to maxReasonCauses per-item causes, and stay well under the
// runs.error column bound (truncateRunErr caps at 500).
const maxReasonLen = 300

// errorCountRe matches restic's count-only restore summary ("There were N
// errors"), which says how many items failed but not why.
var errorCountRe = regexp.MustCompile(`(?i)there were \d+ errors`)

// restoreJSONError mirrors one per-item error object of restic's --json output
// (internal/ui/restore/json.go errorUpdate, verified against restic 0.17.3):
// {"message_type":"error","error":{"message":…},"during":"restore","item":…}.
// These land on STDERR (termstatus routes Error() to the error writer when
// stdout is a pipe), one JSON object per line, followed by a plain-text
// "Fatal: There were N errors" tally.
type restoreJSONError struct {
	MessageType string `json:"message_type"`
	Error       struct {
		Message string `json:"message"`
	} `json:"error"`
	During string `json:"during"`
	Item   string `json:"item"`
}

// itemErrorCause extracts the cause out of ONE per-item error line of restic
// stderr, in either of restic's phrasings: the --json object (what every
// BombVault restore argv produces — see restoreJSONError) or the plain-text
// printer's "ignoring error for <path>: <cause>". Returns ok=false for any
// other line (tallies, warnings, boilerplate).
func itemErrorCause(line string) (string, bool) {
	if strings.HasPrefix(line, "{") {
		var e restoreJSONError
		if json.Unmarshal([]byte(line), &e) == nil && e.MessageType == "error" {
			cause := strings.TrimSpace(e.Error.Message)
			if cause == "" {
				cause = strings.TrimSpace(e.Item) // degenerate: at least name the item
			}
			return cause, cause != ""
		}
		return "", false
	}
	low := strings.ToLower(line)
	if idx := strings.Index(low, "ignoring error for "); idx >= 0 {
		cause := strings.TrimSpace(line[idx+len("ignoring error for "):])
		return cause, cause != ""
	}
	return "", false
}

// maxReasonCauses bounds how many DISTINCT per-item causes are joined into the
// surfaced reason; further distinct causes are folded into a "(+N more)" count.
const maxReasonCauses = 3

// maxCauseLen clips one per-item cause so a single giant message cannot crowd
// out the others (defense-in-depth; real causes are "syscall: errno" sized).
const maxCauseLen = 100

// itemErrorCauses collects the distinct per-item error causes from a failed
// run's stderr lines, path-scrubbed (same policy as the reason itself),
// clipped, and bounded to maxReasonCauses. more is the count of ADDITIONAL
// distinct causes that were folded away. Thousands of identical "Lchown:
// operation not permitted" lines therefore collapse into one cause, while a
// mixed failure shows up to three different causes.
func itemErrorCauses(lines []string) (causes []string, more int) {
	seen := make(map[string]bool)
	for _, l := range lines {
		cause, ok := itemErrorCause(l)
		if !ok {
			continue
		}
		cause = strings.Join(strings.Fields(cause), " ") // collapse newlines/runs of space
		cause = scrubSecrets(cause)
		if len(cause) > maxCauseLen {
			cause = cause[:maxCauseLen]
		}
		if seen[cause] {
			continue
		}
		seen[cause] = true
		if len(causes) < maxReasonCauses {
			causes = append(causes, cause)
		} else {
			more++
		}
	}
	return causes, more
}

// isInformativeReason reports whether a stderr line names an actual failure
// cause (worth surfacing over restic's generic trailer).
func isInformativeReason(line string) bool {
	l := strings.ToLower(line)
	return strings.HasPrefix(l, "fatal:") ||
		strings.HasPrefix(l, "error") ||
		strings.Contains(l, "unable to") ||
		strings.Contains(l, "data corruption") ||
		strings.Contains(l, "hash mismatch")
}

// isBoilerplateReason reports whether a stderr line is restic's generic
// "open an issue" trailer that carries no actionable detail.
func isBoilerplateReason(line string) bool {
	l := strings.ToLower(line)
	return strings.Contains(l, "please open an issue") ||
		strings.Contains(l, "corrupted blobs are either") ||
		strings.Contains(l, "for further troubleshooting")
}

// subcommandValueFlags are the global flags the builders place before the
// subcommand that take a value (repoFlag, retryLockFlags, limitFlags,
// compressionFlags, storageClassFlags). subcommand skips their values, or it
// would take "5m" or "max" for the subcommand.
var subcommandValueFlags = map[string]bool{
	"-r":               true,
	"--retry-lock":     true,
	"--limit-upload":   true,
	"--limit-download": true,
	"--compression":    true,
	"-o":               true, // storageClassFlags and connectionFlags
}

// resticCommands are the restic subcommands subcommand may name. Anything else
// comes back as "unknown", so an argument such as a repository URL with a
// password in it never reaches a log line.
var resticCommands = []string{
	"backup", "cache", "cat", "check", "copy", "diff", "dump", "features",
	"find", "forget", "generate", "help", "init", "key", "list", "ls",
	"migrate", "mount", "options", "prune", "recover", "repair", "restore",
	"rewrite", "self-update", "snapshots", "stats", "tag", "unlock", "version",
}

// subcommand names the restic subcommand in args for error messages: the
// first argument that is not a flag or the value of one in
// subcommandValueFlags.
func subcommand(args []string) string {
	skip := false
	for _, a := range args {
		if skip {
			skip = false
			continue
		}
		if subcommandValueFlags[a] {
			skip = true
			continue
		}
		if len(a) > 0 && a[0] != '-' {
			if i := slices.Index(resticCommands, a); i >= 0 {
				return resticCommands[i]
			}
			return "unknown"
		}
	}
	return "unknown"
}

// ---- high-level operations -------------------------------------------------

// Init initialises a new restic repository.
func (r Restic) Init(ctx context.Context, repo string, m Mode) error {
	_, err := r.run(ctx, InitArgs(repo, m), m)
	return err
}

// RepoOpens reports whether the repository at repo can be opened (and its config
// decrypted) using mode m. It runs `restic cat config` — the cheapest read that
// exercises the repo key — and treats any error (repo missing, wrong encryption
// mode/password, backend unreachable) as "does not open". It needs no lock, so a
// concurrently-locked repo still reports true. Used to reconcile the configured
// encryption mode against the mode the repo was actually created with.
func (r Restic) RepoOpens(ctx context.Context, repo string, m Mode) bool {
	return r.RepoOpensErr(ctx, repo, m) == nil
}

// RepoOpensErr is RepoOpens but returns the probe's actual failure instead of
// discarding it, for callers that need to explain WHY a repo did not open
// (a bad backend config, wrong credentials, an unreachable host) rather than
// just that it didn't.
func (r Restic) RepoOpensErr(ctx context.Context, repo string, m Mode) error {
	_, err := r.run(ctx, CatConfigArgs(repo, m), m)
	return err
}

// Backup backs up paths into the repo, tagging each snapshot with tags, and
// returns the parsed backup summary.
func (r Restic) Backup(ctx context.Context, repo string, paths []string, tags []string, m Mode, excludes ...string) (Summary, error) {
	sum, err := r.backupPaths(ctx, repo, paths, tags, m, excludes...)
	if !m.FSSnapshot {
		return sum, err
	}
	if err == nil && fsSnapshotFailed(sum.Unreadable) {
		// restic reads a volume it could not take a shadow copy of as it is.
		sum.Warning = fsSnapshotWarning(sum.Unreadable)
	}
	if !errors.Is(err, ErrFSSnapshot) {
		return sum, err
	}
	log.Printf("restic backup: %v; trying again without the shadow copy", err)
	m.FSSnapshot = false
	sum, retryErr := r.backupPaths(ctx, repo, paths, tags, m, excludes...)
	if retryErr == nil {
		sum.Warning = fsSnapshotWarning(err.Error())
	}
	return sum, retryErr
}

func (r Restic) backupPaths(ctx context.Context, repo string, paths []string, tags []string, m Mode, excludes ...string) (Summary, error) {
	args := withParent(BackupArgs(repo, paths, tags, m, excludes...), r.legacyParent(ctx, repo, m, nil, paths))
	start := time.Now()
	out, err := r.run(ctx, args, m)
	if err == nil || errors.Is(err, ErrBackupSourceUnreadable) {
		settleHost(repo, m, nil, paths)
	}
	if err != nil {
		// restic exit 3 (a source file could not be read) still created the snapshot,
		// so parse its summary and treat the backup as successful, with the reason in
		// Unreadable; the skipped files are logged in backupExit3Err. Un-parseable
		// output means it was not a clean exit-3, so fall through to the real error.
		if errors.Is(err, ErrBackupSourceUnreadable) {
			if sum, perr := summarySince(out, start); perr == nil {
				sum.Unreadable = err.Error()
				return sum, nil
			}
		}
		return Summary{}, err
	}
	return summarySince(out, start)
}

// BackupDir backs up the contents of dir as the snapshot's own tree root,
// running restic inside dir on the positional ".". Both dir and a local
// repository have to be absolute, because restic resolves a relative path
// against its working directory, which here is the snapshot being read.
func (r Restic) BackupDir(ctx context.Context, repo, dir string, tags []string, m Mode, excludes ...string) (Summary, error) {
	if !filepath.IsAbs(dir) {
		return Summary{}, fmt.Errorf("restic backup directory %q is not absolute", dir)
	}
	if !IsRemoteRepo(repo) && !filepath.IsAbs(hostfs.Native(repo)) {
		return Summary{}, fmt.Errorf("restic repository %q is not absolute", repo)
	}
	m = snapshotDirMode(m)
	args := withParent(BackupDirArgs(repo, tags, m, excludes...), r.legacyParent(ctx, repo, m, tags, nil))
	start := time.Now()
	out, err := r.runIn(ctx, dir, args, m)
	if err == nil || errors.Is(err, ErrBackupSourceUnreadable) {
		settleHost(repo, m, tags, nil)
	}
	if err != nil {
		// Exit 3 means a source file could not be read but the snapshot exists,
		// the same as in Backup.
		if errors.Is(err, ErrBackupSourceUnreadable) {
			if sum, perr := summarySince(out, start); perr == nil {
				sum.Unreadable = err.Error()
				return sum, nil
			}
		}
		return Summary{}, err
	}
	return summarySince(out, start)
}

// ImportDir backs up the contents of dir as the snapshot's own tree root, dated
// at. It serves copies made by another tool, laid out below dir the way the
// source paths looked.
func (r Restic) ImportDir(ctx context.Context, repo, dir string, tags []string, at time.Time, m Mode) (Summary, error) {
	if !filepath.IsAbs(dir) {
		return Summary{}, fmt.Errorf("restic import directory %q is not absolute", dir)
	}
	if !IsRemoteRepo(repo) && !filepath.IsAbs(hostfs.Native(repo)) {
		return Summary{}, fmt.Errorf("restic repository %q is not absolute", repo)
	}
	start := time.Now()
	out, err := r.runIn(ctx, dir, ImportDirArgs(repo, tags, at, m), m)
	if err != nil {
		if errors.Is(err, ErrBackupSourceUnreadable) {
			if sum, perr := summarySince(out, start); perr == nil {
				sum.Unreadable = err.Error()
				return sum, nil
			}
		}
		return Summary{}, err
	}
	return summarySince(out, start)
}

// snapshotDirMode keeps restic from storing each file's device number. Every
// mount of a ZFS snapshot gets a new one, so an unchanged run would otherwise
// write the whole metadata tree again. restic still stores it for hardlinks,
// where it tells two links apart.
func snapshotDirMode(m Mode) Mode {
	m.Env = append(slices.Clone(m.Env), "RESTIC_FEATURES=device-id-for-hardlinks")
	return m
}

// RestoreAll restores a whole snapshot into target, leaving out what the
// exclude patterns match.
func (r Restic) RestoreAll(ctx context.Context, repo, snapshotID, target string, m Mode, excludes ...string) error {
	return r.runRestore(ctx, RestoreAllArgs(repo, snapshotID, target, m, excludes...), target, m)
}

// RestoreVerify restores the given files of a snapshot into target and has
// restic read each one back against its content hashes.
func (r Restic) RestoreVerify(ctx context.Context, repo, snapshotID string, files []string, target string, m Mode) error {
	_, err := r.run(ctx, RestoreVerifyArgs(repo, snapshotID, files, target, m), m)
	return err
}

// DumpZip streams the snapshot subtree rooted at subfolder as a zip into w
// (restic dump -a zip). Used for flash restore: a zip carries no filesystem
// metadata, so it sidesteps the per-file ownership/permission errors a to-disk
// restore hits on an Unraid /mnt/user (FUSE) share, and the file drops straight
// into the Unraid USB creator.
func (r Restic) DumpZip(ctx context.Context, repo, snapshotID, subfolder string, w io.Writer, m Mode) error {
	return r.dumpArchive(ctx, DumpZipArgs(repo, snapshotID, subfolder, m), w, m)
}

// DumpTar streams the snapshot subtree rooted at subfolder as a tar into w.
// restic writes the archive as it reads the repository, so nothing is unpacked
// to disk on the way.
func (r Restic) DumpTar(ctx context.Context, repo, snapshotID, subfolder string, w io.Writer, m Mode) error {
	return r.dumpArchive(ctx, DumpTarArgs(repo, snapshotID, subfolder, m), w, m)
}

func (r Restic) dumpArchive(ctx context.Context, args []string, w io.Writer, m Mode) error {
	if err := checkRepoArgs(args); err != nil {
		return err
	}
	ctx, cmd, done := r.command(ctx, m, args...)
	defer done()
	cmd.Env = r.Env(m)
	// A client disconnect / user cancel of the download cancels ctx and kills the
	// child; re-wrap so DownloadFlashZip's errors.Is(err, context.Canceled) holds
	// and records "cancelled" instead of "failed" (same root cause as run()).
	return ctxCancelErr(ctx, args, runToWriter(cmd, args, w))
}

// BackupStdin runs `restic backup --stdin`, reading the ENTIRE backup content
// from rd instead of local files, and returns the parsed summary. Mirrors
// Backup's summary-parsing + exit-3 handling and DumpZip's direct-io-wiring
// style (cmd wired straight to a reader, no local staging file), but in the
// opposite direction of DumpZip (streams INTO restic, not out of it).
//
// The zvol disks of a VM go in this way, their raw image read over SSH with no
// staging file. TestBackupStdinRoundtrip checks that DumpRaw gives the bytes
// back unchanged.
func (r Restic) BackupStdin(ctx context.Context, repo string, rd io.Reader, path string, tags []string, m Mode) (Summary, error) {
	args := BackupStdinArgs(repo, path, tags, m)
	if err := checkRepoArgs(args); err != nil {
		return Summary{}, err
	}
	r.unlockLeft(ctx, args, m)
	ctx, cmd, done := r.command(ctx, m, args...)
	defer done()
	cmd.Env = r.Env(m)
	start := time.Now()
	left := watchRepo(args)
	out, err := runWithStdin(cmd, args, rd)
	if lErr := left(); lErr != nil {
		return Summary{}, lErr
	}
	err = ctxCancelErr(ctx, args, err)
	if err != nil {
		// A single stdin stream can still trip restic's exit-3 ("source could not
		// be read") path in principle (e.g. a mid-stream read error surfaced that
		// way) — handle it exactly like Backup does for consistency.
		if errors.Is(err, ErrBackupSourceUnreadable) {
			if sum, perr := summarySince(out, start); perr == nil {
				sum.Unreadable = err.Error()
				return sum, nil
			}
		}
		return Summary{}, err
	}
	return summarySince(out, start)
}

// CommandSnapshotPartialError reports a backup taken from a command that
// exited 3: restic saved a snapshot although it could not read the command's
// output to the end, so the snapshot holds a truncated dump.
type CommandSnapshotPartialError struct{ SnapshotID string }

func (e *CommandSnapshotPartialError) Error() string {
	if e.SnapshotID == "" {
		return "restic backup: the dump stream could not be read to the end"
	}
	return fmt.Sprintf("restic backup: the dump stream could not be read to the end; snapshot %s is incomplete", e.SnapshotID)
}

// subprocessLinePrefix is how restic labels a line its child wrote to stderr.
const subprocessLinePrefix = "subprocess "

// dumpProtocolPrefix marks the lines the dump script writes for BombVault
// rather than for the reader: the pid of the dump and its scope.
const dumpProtocolPrefix = "bombvault-dbdump-"

// BackupFromCommand backs up the stdout of command into repo under stdinPath
// and returns the lines restic forwarded from the command, on success as well
// as on failure: the dump reports its pid and its own verdict there, and the
// pid is what stops a dump left running inside the container.
//
// Exit 3 is a failure here rather than the success-with-warning Backup makes of
// it, wrapped in a CommandSnapshotPartialError that names the snapshot restic
// saved anyway. Status lines reach a watcher on ctx but never the progress
// sink: the sink carries the surrounding backup's own percentage, and a
// stage-less event from this call would wipe the card's dump stage.
func (r Restic) BackupFromCommand(ctx context.Context, repo, stdinPath string, tags, command []string, m Mode) (Summary, []string, error) {
	args := BackupCommandArgs(repo, stdinPath, tags, m, command)
	if err := checkRepoArgs(args); err != nil {
		return Summary{}, nil, err
	}
	r.unlockLeft(ctx, args, m)
	ctx, cmd, done := r.command(ctx, m, args...)
	defer done()
	// restic emits periodic --json status only to a TTY or with this set, and
	// the stall guard needs those lines to see a dump that stopped moving.
	cmd.Env = append(r.Env(m), "RESTIC_PROGRESS_FPS=3")

	start := time.Now()
	watch := WatcherFrom(ctx)
	defer reporting(ctx)()
	left := watchRepo(args)
	out, stderr, err := scanLinesStderr(cmd, args, func(line []byte) {
		if watch == nil {
			return
		}
		if p, ok := ParseProgress(line); ok {
			watch(p)
		}
	})
	lines := subprocessLines(stderr)
	if lErr := left(); lErr != nil {
		return Summary{}, lines, lErr
	}
	if err != nil {
		if cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 3 {
			sum, _ := ParseBackupSummary(out)
			err = &CommandSnapshotPartialError{SnapshotID: sum.SnapshotID}
		}
		return Summary{}, lines, ctxCancelErr(ctx, args, err)
	}
	sum, err := summarySince(out, start)
	return sum, lines, err
}

// subprocessLines picks out what restic forwarded from the command it ran.
func subprocessLines(stderr string) []string {
	var lines []string
	for _, line := range strings.Split(stderr, "\n") {
		if line = strings.TrimRight(line, "\r"); strings.HasPrefix(line, subprocessLinePrefix) {
			lines = append(lines, line)
		}
	}
	return lines
}

// DumpRaw streams a single backed-up path's raw bytes (no zip/tar wrapping)
// from a snapshot into w (`restic dump <snapshotID> <path>`, no -a flag) —
// DumpZip's shape (direct cmd→writer wiring, no local temp file) but for a
// single file whose content must come back byte-identical. This is the
// restore-side counterpart of BackupStdin; path must be exactly the same
// string BackupStdin was given as its stdin-filename.
func (r Restic) DumpRaw(ctx context.Context, repo, snapshotID, path string, w io.Writer, m Mode) error {
	args := DumpRawArgs(repo, snapshotID, path, m)
	if err := checkRepoArgs(args); err != nil {
		return err
	}
	ctx, cmd, done := r.command(ctx, m, args...)
	defer done()
	cmd.Env = r.Env(m)
	return ctxCancelErr(ctx, args, runToWriter(cmd, args, w))
}

// Copy replicates snapshots from srcRepo into destRepo (restic copy) for off-site
// backup. When encrypted both repos share the APP_KEY-derived password: the dest
// via RESTIC_PASSWORD (Env), the source via RESTIC_FROM_PASSWORD, never through argv.
// destRepo must already exist (the caller EnsureRepo's it first). lim caps the
// transfer bandwidth (zero = unlimited) so replication doesn't saturate the WAN.
//
// # Issue #159 ("a percentage counter on off-site upload progress")
//
// A first cut of this feature (see git history) concluded a percentage wasn't
// achievable, because Copy called runBuffered directly instead of going
// through r.run() — bypassing BOTH the progress.SinkFrom(ctx) check AND the
// RESTIC_PROGRESS_FPS=3 env var r.run() sets when a sink is present. Without
// that env var, restic copy — like every restic subcommand — only ever prints
// its periodic progress when stdout is a TTY or RESTIC_PROGRESS_FPS is set;
// our stdout is a pipe, so nothing showed. That was a BombVault wiring gap,
// not a restic limitation: verified against upstream cmd/restic/cmd_copy.go
// and internal/ui/progress/terminal.go, and hands-on against the installed
// restic 0.17.3 binary, restic copy DOES print real, parseable progress on
// stdout — repeatedly, over a pipe — once that env var is set, e.g.:
//
//	[0:13] 50.00%  2 / 4 packs copied
//
// It is plain TEXT, not --json (copy's printer is built with json hard-coded
// false in NewTerminalPrinter, regardless of the global --json flag — copy
// genuinely has no JSON mode, confirming half of the original investigation),
// so runStreamingCopy parses that line directly (see copyStatusPercent)
// instead of the JSON "status" messages runStreaming looks for.
//
// The other half of the original investigation was correct: restic copy
// prints this progress PER SOURCE SNAPSHOT (a fresh pack-copy counter,
// restarting at 0%, for each one — see cmd_copy.go's copyTreeBatched/copyTree)
// and never reports a whole-run total across a multi-snapshot batch. When a
// CopySink is present, runStreamingCopy tracks a LOCAL 1-based snapshot index
// from restic's own "copy started" section markers and reports it alongside
// each snapshot's own live percentage (progress.CopyProgress) — the caller
// (api.copyToOffsiteTarget) pairs that index with its own best-effort total
// estimate (restic.PendingCopyIDs) for a "snapshot k of N" display.
func (r Restic) Copy(ctx context.Context, destRepo, srcRepo string, snapshotIDs []string, lim Limits, m Mode) error {
	args := CopyArgs(destRepo, srcRepo, snapshotIDs, lim, m)
	if err := checkRepoArgs(args); err != nil {
		return err
	}
	ctx, cmd, done := r.command(ctx, m, args...)
	defer done()
	env := r.Env(m)
	// Env has already put the destination's password in RESTIC_PASSWORD.
	// This is the source's, and it is a different secret whenever the source is
	// another instance's repository. See Mode.From for what goes wrong silently
	// when the two are conflated.
	if from := m.fromSide(); from.Encrypted {
		env = append(env, "RESTIC_FROM_PASSWORD="+from.Password)
	}
	if sink := progress.CopySinkFrom(ctx); sink != nil {
		// Same reasoning as r.run(): restic only emits its periodic progress when
		// stdout is a TTY or RESTIC_PROGRESS_FPS is set, and ours is a pipe. Copy
		// does not go through r.run() (it authenticates the SOURCE repo too, via
		// RESTIC_FROM_PASSWORD, which no other command needs), so it must set this
		// itself.
		cmd.Env = append(env, "RESTIC_PROGRESS_FPS=3")
		_, err := runStreamingCopy(cmd, args, sink)
		return ctxCancelErr(ctx, args, err)
	}
	cmd.Env = env
	_, err := runBuffered(ctx, cmd, args)
	return ctxCancelErr(ctx, args, err)
}

// RestorePath restores a single backed-up path (p) back to its own location as a
// subtree, so restic never reconciles the shared parent directory.
func (r Restic) RestorePath(ctx context.Context, repo, snapshotID, p string, m Mode) error {
	return r.RestoreSubtreeTo(ctx, repo, snapshotID, p, hostfs.Native(p), m)
}

// RestoreSubtreeTo restores the subtree at subtreePath from a snapshot into
// target, so target receives that subtree's contents directly, without the
// absolute path above it (see RestoreSubtreeToArgs). subtreePath must be a node
// of the snapshot's tree. When the snapshot holds it as a file, such as a
// database a container binds on its own, target becomes that file.
func (r Restic) RestoreSubtreeTo(ctx context.Context, repo, snapshotID, subtreePath, target string, m Mode) error {
	file, err := r.HoldsFile(ctx, repo, snapshotID, subtreePath, m)
	if err != nil {
		return err
	}
	if file {
		return r.restoreFileTo(ctx, repo, snapshotID, subtreePath, target, m)
	}
	return r.runRestore(ctx, RestoreSubtreeToArgs(repo, snapshotID, subtreePath, target, m), target, m)
}

// RestoreSubtreeInclude restores ONLY includePath (relative to subtreePath) from a
// snapshot INTO target, rooting the restore at the snapshot's subtree so the
// matched contents land directly under target with no absolute-path nesting (see
// RestoreSubtreeIncludeArgs). Used by the files-domain selective restore: each
// selected path becomes an includePath relative to the set's backed-up root.
func (r Restic) RestoreSubtreeInclude(ctx context.Context, repo, snapshotID, subtreePath, includePath, target string, m Mode) error {
	return r.runRestore(ctx, RestoreSubtreeIncludeArgs(repo, snapshotID, subtreePath, includePath, target, m), target, m)
}

// Snapshots lists snapshots in the repository and returns them as a slice.
func (r Restic) Snapshots(ctx context.Context, repo string, m Mode) ([]Snapshot, error) {
	return r.snapshots(ctx, SnapshotsArgs(repo, m), m)
}

func (r Restic) snapshots(ctx context.Context, args []string, m Mode) ([]Snapshot, error) {
	out, err := r.run(ctx, args, m)
	if err != nil {
		return nil, err
	}
	var snaps []Snapshot
	if err := json.Unmarshal(out, &snaps); err != nil {
		return nil, fmt.Errorf("restic snapshots: parse JSON: %w", err)
	}
	// restic records the paths as the system wrote them, and every path
	// BombVault compares them with is virtual. One without a virtual name,
	// such as a network share, stays as it is.
	for _, sn := range snaps {
		for i, p := range sn.Paths {
			if v := hostfs.Virtual(p); v != "" {
				sn.Paths[i] = v
			}
		}
	}
	return withoutGuests(snaps, m, func(sn Snapshot) string { return sn.Hostname }), nil
}

// Snapshot reads one snapshot by its id without listing the rest.
func (r Restic) Snapshot(ctx context.Context, repo, snapshotID string, m Mode) (Snapshot, error) {
	snaps, err := r.snapshots(ctx, SnapshotArgs(repo, snapshotID, m), m)
	if err != nil {
		return Snapshot{}, err
	}
	if len(snaps) == 0 {
		return Snapshot{}, fmt.Errorf("restic snapshots: snapshot %s not found", snapshotID)
	}
	return snaps[0], nil
}

// SnapshotsMeta lists the same snapshots as Snapshots and reads the counters
// and the parent link each one carries, for the metric backfill.
func (r Restic) SnapshotsMeta(ctx context.Context, repo string, m Mode) ([]SnapshotMeta, error) {
	out, err := r.run(ctx, SnapshotsArgs(repo, m), m)
	if err != nil {
		return nil, err
	}
	var metas []SnapshotMeta
	if err := json.Unmarshal(out, &metas); err != nil {
		return nil, fmt.Errorf("restic snapshots: parse JSON: %w", err)
	}
	return withoutGuests(metas, m, func(sn SnapshotMeta) string { return sn.Hostname }), nil
}

// SnapshotParent returns the snapshot one snapshot was based on, empty when it
// has none. A backup in which every file is new reads differently with a parent
// than without one, and only the repository says which of the two it was.
func (r Restic) SnapshotParent(ctx context.Context, repo, snapshotID string, m Mode) (string, error) {
	out, err := r.run(ctx, SnapshotArgs(repo, snapshotID, m), m)
	if err != nil {
		return "", err
	}
	return parseSnapshotParent(out)
}

func parseSnapshotParent(out []byte) (string, error) {
	var metas []SnapshotMeta
	if err := json.Unmarshal(out, &metas); err != nil {
		return "", fmt.Errorf("restic snapshots: parse JSON: %w", err)
	}
	if len(metas) == 0 {
		return "", fmt.Errorf("restic snapshots: snapshot not found")
	}
	return metas[0].Parent, nil
}

// Stats returns repository statistics for the chosen --mode (see StatsArgs).
// restic stats --json emits a single JSON object, so it is parsed in one shot
// (the buffered run, like Snapshots — not the streaming progress path).
func (r Restic) Stats(ctx context.Context, repo, mode string, m Mode) (StatsResult, error) {
	return r.stats(ctx, StatsArgs(repo, mode, m), m)
}

func (r Restic) stats(ctx context.Context, args []string, m Mode) (StatsResult, error) {
	out, err := r.run(ctx, args, m)
	if err != nil {
		return StatsResult{}, err
	}
	var res StatsResult
	if err := json.Unmarshal(out, &res); err != nil {
		return StatsResult{}, fmt.Errorf("restic stats: parse JSON: %w", err)
	}
	return res, nil
}

// StatsRestoreSize returns the logical restore size (total bytes) and file count
// of ONE snapshot via `restic stats --mode restore-size --json <snap>`. It is the
// per-snapshot counterpart of Stats (which is repo-wide): the DR drill compares
// these against an on-disk walk of the restored sandbox to prove the restore was
// complete. restic stats --json emits a single JSON object (buffered parse).
func (r Restic) StatsRestoreSize(ctx context.Context, repo, snapshotID string, m Mode) (int, int64, error) {
	out, err := r.run(ctx, StatsRestoreSizeArgs(repo, snapshotID, m), m)
	if err != nil {
		return 0, 0, err
	}
	var res StatsResult
	if err := json.Unmarshal(out, &res); err != nil {
		return 0, 0, fmt.Errorf("restic stats: parse JSON: %w", err)
	}
	return int(res.FileCount), res.TotalSize, nil
}

// Tag adds and removes tags on snapshots. restic writes each one anew under a
// different id and keeps the first id as its original.
func (r Restic) Tag(ctx context.Context, repo string, snapIDs, add, remove []string, m Mode) error {
	if len(add)+len(remove) == 0 {
		return nil
	}
	_, err := r.run(ctx, TagArgs(repo, snapIDs, add, remove, m), m)
	return err
}

// Ls lists the files/dirs in a snapshot. restic ls --json emits one JSON object
// per line: a leading snapshot-metadata object then one "node" per path. We keep
// only nodes that carry a path.
func (r Restic) Ls(ctx context.Context, repo, snapshotID string, m Mode) ([]FileEntry, error) {
	out, err := r.run(ctx, LsArgs(repo, snapshotID, m), m)
	if err != nil {
		return nil, err
	}
	return parseFileEntries(out), nil
}

// LsPath lists one directory's own node plus its direct children (restic ls
// scoped to dirPath, non-recursive) — the entry whose Path == dirPath is that
// directory's own recorded owner/mode, exactly as it was backed up. Verified
// live against restic 0.17.3: `restic ls --json <snap> <dir>` emits the
// directory's own node (uid/gid/mode included) as the first node line, ahead of
// its children.
func (r Restic) LsPath(ctx context.Context, repo, snapshotID, dirPath string, m Mode) ([]FileEntry, error) {
	out, err := r.run(ctx, LsPathArgs(repo, snapshotID, dirPath, m), m)
	if err != nil {
		return nil, err
	}
	return parseFileEntries(out), nil
}

// parseFileEntries extracts the FileEntry nodes from `restic ls --json` output:
// a leading snapshot-metadata line, then one "node" object per path. Lines that
// are not a path-carrying node (the metadata line, blank lines) are skipped.
func parseFileEntries(out []byte) []FileEntry {
	var entries []FileEntry
	for _, line := range bytes.Split(out, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var e FileEntry
		if err := json.Unmarshal(line, &e); err != nil {
			continue // skip non-node lines
		}
		if e.Path != "" && e.Path != "/" {
			entries = append(entries, e)
		}
	}
	return entries
}

// RestoreInclude restores ONLY includePath from a snapshot to target. With
// target "/" this writes the file back to its original absolute location.
func (r Restic) RestoreInclude(ctx context.Context, repo, snapshotID, includePath, target string, m Mode) error {
	return r.runRestore(ctx, RestoreIncludeArgs(repo, snapshotID, includePath, target, m), target, m)
}

// RestoreExact is RestoreInclude that leaves includePath as the snapshot has it,
// without the files that came later.
func (r Restic) RestoreExact(ctx context.Context, repo, snapshotID, includePath, target string, m Mode) error {
	return r.runRestore(ctx, RestoreExactArgs(repo, snapshotID, includePath, target, m), target, m)
}

// Forget removes the given snapshots from the repo, optionally pruning the freed
// data. A nil/empty ID list is a no-op (nothing to forget).
func (r Restic) Forget(ctx context.Context, repo string, snapshotIDs []string, prune bool, m Mode) error {
	if err := m.refuseMemberPrune(); err != nil {
		return err
	}
	if len(snapshotIDs) == 0 {
		return nil
	}
	_, err := r.run(ctx, ForgetArgs(repo, snapshotIDs, prune, m), m)
	return err
}

// Check verifies the repository's structure and metadata integrity
// (`restic check`). It returns nil when the repo is healthy, or a scrubbed error
// describing the problem.
func (r Restic) Check(ctx context.Context, repo string, m Mode) error {
	return r.runCheck(ctx, repo, CheckArgs(repo, m), m)
}

// CheckData runs a restore-readiness drill: `restic check
// --read-data-subset=<sample>`, which reads back and re-verifies that part of the
// real pack data (not just metadata). It returns nil when the checked data is
// intact, or a scrubbed error describing the corruption.
func (r Restic) CheckData(ctx context.Context, repo string, sample Sample, m Mode) error {
	return r.runCheck(ctx, repo, CheckDataArgs(repo, sample, m), m)
}

// runCheck tells a drive pulled during the check from damage. restic reads the
// empty folder it leaves behind as a repository that lost all its packs.
func (r Restic) runCheck(ctx context.Context, repo string, args []string, m Mode) error {
	err := r.runCounted(ctx, args, m)
	if errors.Is(err, ErrRepoDamaged) && !IsRemoteRepo(repo) {
		if _, statErr := os.Stat(filepath.Join(hostfs.Native(repo), "config")); errors.Is(statErr, fs.ErrNotExist) {
			return errors.New("restic check failed: the storage location went away during the check")
		}
	}
	return err
}

// ForgetPolicy applies a keep-policy to the repo. An inert policy (no keep
// dimension set) is a no-op, so retention stays off until the user configures
// it. tags scopes the policy to one item's snapshots as a single group, a
// renamed item's old and new names included. prune reclaims the freed space
// in the same run; per-item batch passes skip it and prune once afterwards,
// which is why only a pass without prune counts the snapshots it removed.
func (r Restic) ForgetPolicy(ctx context.Context, repo string, p RetentionPolicy, m Mode, tags []string, prune bool) (removed int, err error) {
	if !p.Any() {
		return 0, nil
	}
	if err := errors.Join(m.refuseMemberPrune(), m.refuseRepoWide(tags)); err != nil {
		return 0, err
	}
	m, ours, err := r.selectBesideGuests(ctx, repo, m, tags)
	if err != nil || !ours {
		return 0, err
	}
	args := ForgetPolicyArgs(repo, p, m, tags, prune)
	if prune {
		return 0, r.runCounted(ctx, args, m)
	}
	out, err := r.run(ctx, args, m)
	if err != nil {
		return 0, err
	}
	groups, err := parseForgetGroups(out)
	for _, g := range groups {
		removed += len(g.Remove)
	}
	return removed, err
}

// ForgetPreview reports what ForgetPolicy WOULD remove for the same policy and
// the same tag, without changing the repository (see ForgetPreviewArgs). It
// takes no lock, so a concurrent backup is never blocked and the answer can be
// marginally stale, the same trade Snapshots and Stats already make.
//
// An inert policy is a no-op, exactly as in ForgetPolicy: retention that is
// switched off removes nothing, and asking restic anyway would report the whole
// repository as about to be deleted (forget with no --keep-* flag keeps
// nothing).
func (r Restic) ForgetPreview(ctx context.Context, repo string, p RetentionPolicy, m Mode, tags ...string) ([]ForgetGroup, error) {
	if !p.Any() {
		return nil, nil
	}
	if err := m.refuseRepoWide(tags); err != nil {
		return nil, err
	}
	m, ours, err := r.selectBesideGuests(ctx, repo, m, tags)
	if err != nil || !ours {
		return nil, err
	}
	out, err := r.run(ctx, ForgetPreviewArgs(repo, p, m, tags...), m)
	if err != nil {
		return nil, err
	}
	return parseForgetGroups(out)
}

// Unlock removes the locks of repo that no running restic relies on: those
// that have gone 30 minutes without a refresh, and those an earlier run of
// BombVault on this host left behind (see orphanLock). A lock that is still
// refreshed stays, because another install may write to the same repository.
// removeAll reports such a lock with ErrLockHeld instead of passing over it.
// In a shared repository only the owner removes locks, and only by age.
func (r Restic) Unlock(ctx context.Context, repo string, removeAll bool, m Mode) error {
	return r.clearLocks(ctx, repo, removeAll, m, processStart, time.Now())
}

// Prune reclaims repository space freed by forgotten snapshots (`restic prune`).
func (r Restic) Prune(ctx context.Context, repo string, m Mode) error {
	if err := m.refuseMemberPrune(); err != nil {
		return err
	}
	return r.runCounted(ctx, PruneArgs(repo, m), m)
}

// runCounted runs a command whose only progress is restic's plain-text counter
// lines, "[0:12] 45.00%  12 / 30 packs", and hands each one to the count sink
// in ctx, since restic prints no JSON progress for check and prune. Without a
// sink it behaves like run.
func (r Restic) runCounted(ctx context.Context, args []string, m Mode) error {
	sink := progress.CountSinkFrom(ctx)
	if sink == nil {
		_, err := r.run(ctx, args, m)
		return err
	}
	if err := checkRepoArgs(args); err != nil {
		return err
	}
	r.unlockLeft(ctx, args, m)
	ctx, cmd, done := r.command(ctx, m, args...)
	defer done()
	// restic prints its counters on a pipe only when told how often to.
	cmd.Env = append(r.Env(m), "RESTIC_PROGRESS_FPS=1")
	_, err := scanLines(cmd, args, func(line []byte) {
		if c, ok := parseCounter(line); ok {
			sink(c)
		}
	})
	return ctxCancelErr(ctx, args, err)
}

var counterRe = regexp.MustCompile(`^\[[0-9:]+\]\s+[0-9.]+%\s+([0-9]+)\s*/\s*([0-9]+)\s+(\S.*?)\s*$`)

// parseCounter reads one of restic's counter lines. The unit is reduced to the
// few the interface has words for.
func parseCounter(line []byte) (progress.CountProgress, bool) {
	m := counterRe.FindSubmatch(line)
	if m == nil {
		return progress.CountProgress{}, false
	}
	done, dErr := strconv.ParseInt(string(m[1]), 10, 64)
	total, tErr := strconv.ParseInt(string(m[2]), 10, 64)
	if dErr != nil || tErr != nil || total <= 0 {
		return progress.CountProgress{}, false
	}
	desc := strings.ToLower(string(m[3]))
	unit := "items"
	switch {
	case strings.HasPrefix(desc, "packs"):
		unit = "packs"
	case strings.HasPrefix(desc, "snapshots"):
		unit = "snapshots"
	case strings.Contains(desc, "index"):
		unit = "indexes"
	case strings.HasPrefix(desc, "files"):
		unit = "files"
	}
	return progress.CountProgress{Done: done, Total: total, Unit: unit}, true
}

// CacheCleanup removes old per-repo cache directories (`restic cache --cleanup`).
// It opens no repository — restic operates on the cache base dir it resolves
// from RESTIC_CACHE_DIR (which Env exports for r.CacheDir), so a zero Mode
// is passed: the password/insecure env it injects is simply unused.
func (r Restic) CacheCleanup(ctx context.Context) error {
	_, err := r.run(ctx, CacheCleanupArgs(), Mode{})
	return err
}

// ---- JSON parsing ----------------------------------------------------------

// backupJSONLine is used to detect the summary line in restic --json backup
// output (which may also contain status lines with different message_type values).
type backupJSONLine struct {
	MessageType string `json:"message_type"`
	Summary
}

// diffStat mirrors restic's DiffStat object (the "added"/"removed" sub-objects
// of a diff statistics line). Field names match restic cmd/restic/cmd_diff.go
// exactly. We use only Files + Bytes; the rest are kept for completeness.
type diffStat struct {
	Files     int   `json:"files"`
	Dirs      int   `json:"dirs"`
	Others    int   `json:"others"`
	DataBlobs int   `json:"data_blobs"`
	TreeBlobs int   `json:"tree_blobs"`
	Bytes     int64 `json:"bytes"`
}

// diffStatistics mirrors restic's diff statistics JSON line
// (message_type == "statistics"), per restic cmd/restic/cmd_diff.go.
type diffStatistics struct {
	MessageType  string   `json:"message_type"`
	ChangedFiles int      `json:"changed_files"`
	Added        diffStat `json:"added"`
	Removed      diffStat `json:"removed"`
}

// summarySince parses a finished backup's summary and records how long restic
// ran since start.
func summarySince(out []byte, start time.Time) (Summary, error) {
	sum, err := ParseBackupSummary(out)
	sum.Elapsed = time.Since(start)
	return sum, err
}

// ParseBackupSummary scans lines of restic --json backup output for the
// summary line (message_type == "summary") and returns the parsed Summary.
func ParseBackupSummary(data []byte) (Summary, error) {
	for _, line := range bytes.Split(data, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var l backupJSONLine
		if err := json.Unmarshal(line, &l); err != nil {
			continue // skip non-JSON lines
		}
		if l.MessageType == "summary" {
			return l.Summary, nil
		}
	}
	return Summary{}, fmt.Errorf("restic backup: no summary line in output")
}

// ErrSignInRefused marks a run whose rclone remote the provider refused to
// sign in, which every retry only repeats.
var ErrSignInRefused = errors.New("the provider refused the sign-in")
