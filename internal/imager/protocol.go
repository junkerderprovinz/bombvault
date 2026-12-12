// Package imager is the root helper that lets the desktop instance read
// whole Linux disks. The helper runs as a system unit from a root-owned
// binary and answers a few narrow requests on a socket only the user who
// turned it on can open; the instance never runs anything as root itself.
package imager

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
)

// Where the helper lives and listens.
const (
	LibDir   = "/usr/local/lib/bombvault"
	Binary   = LibDir + "/bombvault-imager"
	Restic   = LibDir + "/restic"
	Rclone   = LibDir + "/rclone"
	Socket   = "/run/bombvault-imager.sock"
	Action   = "com.junkerderprovinz.bombvault.imager"
	Unit     = "bombvault-imager"
	StateDir = "/run/bombvault-imager"
)

// Protocol is the version of the requests below; the instance refuses a
// helper that speaks another one and offers to set it up again.
const Protocol = 6

// Verbs the helper answers.
const (
	VerbHello   = "hello"
	VerbProbe   = "probe"
	VerbOpen    = "open"
	VerbMap     = "map"
	VerbBackup  = "backup"
	VerbRelease = "release"
	// VerbTarget opens the whole disk Device for a restore and hands over a
	// descriptor to write it through, VerbSync flushes it and has the
	// kernel read its new partition table.
	VerbTarget = "target"
	VerbSync   = "sync"
	// VerbRestore rebuilds what a file mode image keeps as files on the
	// disk its blocks went onto.
	VerbRestore = "restore"
	// VerbKeys tries the passphrases of a restore on the LUKS headers its
	// image kept, before anything is written.
	VerbKeys = "keys"
	// VerbWrite writes the image passed as the request's descriptor onto
	// the removable whole disk Device, for the rescue stick.
	VerbWrite = "write"
	// VerbAttach puts the image file passed as the request's descriptor
	// behind a loop device for the rest of the session, where a restore of
	// its files can go, for the start test of a file mode image.
	VerbAttach = "attach"
)

// Codes a refusal carries, so the instance can tell the person why.
const (
	CodeDenied  = "denied"
	CodeBusy    = "busy"
	CodeInvalid = "invalid"
	CodeFailed  = "failed"
	// CodeKey refuses a passphrase that is missing or doesn't open its
	// volume.
	CodeKey = "passphrase"
)

// Request is one request on the socket.
type Request struct {
	Verb  string   `json:"verb"`
	Disks []string `json:"disks,omitempty"`
	// Mode is how the disk set asks to be read, linuxdisk.ModeFiles or
	// ModeBlock. A set that can't be read in block mode is refused then.
	Mode    string          `json:"mode,omitempty"`
	Device  string          `json:"device,omitempty"`
	FSType  string          `json:"fstype,omitempty"`
	Backup  *BackupRequest  `json:"backup,omitempty"`
	Restore *RestoreRequest `json:"restore,omitempty"`
}

// BackupRequest asks for restic to back up one file set of the open
// session. Env carries the repository's password and credentials.
type BackupRequest struct {
	Set      int               `json:"set"`
	Repo     string            `json:"repo"`
	Env      map[string]string `json:"env,omitempty"`
	Tags     []string          `json:"tags,omitempty"`
	Host     string            `json:"host,omitempty"`
	Parent   string            `json:"parent,omitempty"`
	Excludes []string          `json:"excludes,omitempty"`
}

// RestoreRequest asks for the file sets of an image to come back onto the
// disks Devices names for each disk of the image, which hold the image's
// blocks already. Records are those of the image's disks, Repo and Env where
// its snapshots lie. Keys are the passphrases of its encrypted volumes, as
// linuxdisk.RestoreOptions takes them.
type RestoreRequest struct {
	Devices map[string]string `json:"devices"`
	Records map[string][]byte `json:"records"`
	Keys    map[string][]byte `json:"keys,omitempty"`
	Repo    string            `json:"repo"`
	Env     map[string]string `json:"env,omitempty"`
}

// RestoreEvent is how far a restore got, as linuxdisk.ImageRestore tells it.
type RestoreEvent struct {
	Phase string  `json:"phase"`
	Done  float64 `json:"done"`
}

// Response is one message back. A backup sends an Event for each line
// restic prints before the last message; every other request gets one.
// FDs names the descriptors passed with the message, in order.
type Response struct {
	Error  string            `json:"error,omitempty"`
	Code   string            `json:"code,omitempty"`
	Event  string            `json:"event,omitempty"`
	FDs    []string          `json:"fds,omitempty"`
	Hello  *Hello            `json:"hello,omitempty"`
	Stack  *linuxdisk.Stack  `json:"stack,omitempty"`
	Open   *Opened           `json:"open,omitempty"`
	Ranges []linuxdisk.Range `json:"ranges,omitempty"`
	Exit   *int              `json:"exit,omitempty"`
	Notes  []linuxdisk.Note  `json:"notes,omitempty"`
	// Device is the loop device an attach set up.
	Device string `json:"device,omitempty"`
}

// Hello tells the instance which helper it talks to.
type Hello struct {
	Protocol int    `json:"protocol"`
	Version  string `json:"version"`
}

// Opened describes a session's frozen view of a disk set. The descriptors
// arrive as "file:<name>" for each record, "disk:<name>" for each disk,
// "snapshot:<device>" for each snapshot and "raw:<device>" for each checked
// boot partition copy.
type Opened struct {
	Stack linuxdisk.Stack `json:"stack"`
	Plan  linuxdisk.Plan  `json:"plan"`
	// Paths are where each file set of the plan can be read, in order.
	Paths []string `json:"paths,omitempty"`
}

// Error is a refusal from the helper.
type Error struct {
	Code string
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

// envAllowed are the variables a backup may hand restic: its own, those of
// the storage backends it reaches, and where the user's cache and agent are.
var envAllowed = regexp.MustCompile(`^(RESTIC_[A-Z0-9_]+|AWS_[A-Z0-9_]+|B2_[A-Z0-9_]+|AZURE_[A-Z0-9_]+|GOOGLE_[A-Z0-9_]+|OS_[A-Z0-9_]+|ST_[A-Z0-9_]+|RCLONE_[A-Z0-9_]+|HOME|XDG_CACHE_HOME|TMPDIR|SSH_AUTH_SOCK|HTTPS?_PROXY|NO_PROXY|https?_proxy|no_proxy)$`)

// ResticArgs builds the restic command line for a backup of path. Every
// value goes in as the argument of its own flag, so nothing the instance
// sends can turn into a further option.
func ResticArgs(b BackupRequest, path string, rclone bool) ([]string, error) {
	if b.Repo == "" {
		return nil, fmt.Errorf("no repository")
	}
	args := []string{"backup", "--json", "--one-file-system", "--repo=" + b.Repo}
	if rclone {
		args = append(args, "--option=rclone.program="+Rclone)
	}
	if b.Host != "" {
		args = append(args, "--host="+b.Host)
	}
	if b.Parent != "" {
		if !snapshotID.MatchString(b.Parent) {
			return nil, fmt.Errorf("parent %q is no snapshot ID", b.Parent)
		}
		args = append(args, "--parent="+b.Parent)
	}
	for _, t := range b.Tags {
		if t == "" || strings.ContainsAny(t, ",\n") {
			return nil, fmt.Errorf("tag %q", t)
		}
		args = append(args, "--tag="+t)
	}
	for _, e := range b.Excludes {
		if e == "" || strings.Contains(e, "\n") {
			return nil, fmt.Errorf("exclude %q", e)
		}
		args = append(args, "--exclude="+e)
	}
	return append(args, "--", path), nil
}

// ResticRestoreArgs builds the restic command line that restores snap into
// target for a restore run by root, which leaves the user's cache alone.
func ResticRestoreArgs(r RestoreRequest, snap linuxdisk.FileSnapshot, target string, rclone bool) ([]string, error) {
	if r.Repo == "" {
		return nil, fmt.Errorf("no repository")
	}
	if !snapshotID.MatchString(snap.ID) {
		return nil, fmt.Errorf("%q is no snapshot ID", snap.ID)
	}
	if !strings.HasPrefix(snap.Path, "/") || strings.ContainsAny(snap.Path, "\n\x00") {
		return nil, fmt.Errorf("path %q", snap.Path)
	}
	args := []string{"restore", "--json", "--sparse", "--no-cache", "--repo=" + r.Repo}
	if rclone {
		args = append(args, "--option=rclone.program="+Rclone)
	}
	return append(args, "--target="+target, "--", snap.ID+":"+snap.Path), nil
}

var snapshotID = regexp.MustCompile(`^[0-9a-f]{8,64}$`)

// ResticEnv keeps the allowed variables of env, sorted, with a fixed PATH.
func ResticEnv(env map[string]string) []string {
	out := []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"}
	for k, v := range env {
		if envAllowed.MatchString(k) && !strings.ContainsRune(v, 0) {
			out = append(out, k+"="+v)
		}
	}
	slices.Sort(out[1:])
	return out
}
