// Package errcode maps the raw error of a failed backup, copy, check or
// restore to a short stable code. The web interface and the phone app turn the
// code into a plain sentence and a next step, and keep the raw text apart.
package errcode

import (
	"errors"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/dbdump"
	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/sshconn"
	"github.com/junkerderprovinz/bombvault/internal/virshcli"
)

// The codes are part of the API and of every client's translation tables, so a
// value never changes once released.
const (
	RepoLocked          = "repo-locked"
	WrongPassword       = "wrong-password"
	RepoMissing         = "repo-missing"
	DiskFull            = "disk-full"
	NearlyFull          = "nearly-full"
	PermissionDenied    = "permission-denied"
	DNSFailed           = "dns-failed"
	NetworkFailed       = "network-failed"
	Timeout             = "timeout"
	BucketMissing       = "bucket-missing"
	StorageAccess       = "storage-access"
	SSHAuth             = "ssh-auth"
	SSHHostKey          = "ssh-host-key"
	ContainerMissing    = "container-missing"
	ContainerNotRunning = "container-not-running"
	DockerUnreachable   = "docker-unreachable"
	PortInUse           = "port-in-use"
	VMUnreachable       = "vm-unreachable"
	VMMissing           = "vm-missing"
	DBDumpLogin         = "db-dump-login"
	DBDumpFailed        = "db-dump-failed"
	SnapshotDamaged     = "snapshot-damaged"
	RepoDamaged         = "repo-damaged"
	SourceUnreachable   = "source-unreachable"
	StorageGone         = "storage-gone"
	Interrupted         = "interrupted"
	CloudSignIn         = "cloud-sign-in"
	Certificate         = "certificate"
)

// rule is one fragment family. A message takes the code of the first rule any
// of whose fragments it contains, so the order below is the priority: a named
// cause outranks the transport or file error it travels in.
type rule struct {
	code      string
	fragments []string
}

var rules = []rule{
	{Interrupted, []string{"interrupted (bombvault restarted", "aborted: bombvault was shut down"}},
	{WrongPassword, []string{"wrong password or no key found", "wrong password"}},
	{RepoLocked, []string{"repository is already locked", "unable to create lock in backend", "repository is locked"}},
	{RepoDamaged, []string{"repository contains errors", "config or key"}},
	{SnapshotDamaged, []string{"failed to load snapshot", "a snapshot in the repository is damaged", "ciphertext verification failed"}},
	{BucketMissing, []string{"specified bucket does not exist", "nosuchbucket", "bucket does not exist"}},
	{StorageGone, []string{"the storage location went away", "the storage location disappeared", "the storage location is not on this computer"}},
	{SourceUnreachable, []string{"backup folders are not reachable right now", "data folders that could not be found"}},
	{DBDumpLogin, []string{"database dump failed: the database refused the login", "database dump failed: the database user lacks a privilege", "database dump failed: no usable credentials", "asks for a login that is not in the container settings", "database dump failed: a password file could not be read"}},
	{DBDumpFailed, []string{"database dump failed"}},
	{NearlyFull, []string{"because this storage location is almost full"}},
	{DiskFull, []string{"no space left on device", "disk quota exceeded", "not enough space on the disk", "storagequotaexceeded", "quotalimitreached", "insufficient_space", "insufficient storage"}},
	{SSHHostKey, []string{"host key verification failed", "remote host identification has changed", "host key differs from the one pinned"}},
	{SSHAuth, []string{"permission denied (publickey", "ssh: unable to authenticate", "server refused the password", "no supported methods remain"}},
	{CloudSignIn, []string{"invalid_grant", "couldn't fetch token", "token has been expired or revoked", "the provider refused the sign-in"}},
	{Certificate, []string{"x509:", "failed to verify certificate"}},
	{VMMissing, []string{"failed to get domain", "domain not found"}},
	{VMUnreachable, []string{"libvirt over ssh not reachable", "virt-ssh-helper", "failed to connect socket", "failed to connect to the hypervisor", "there is no libvirt on this computer"}},
	{DockerUnreachable, []string{"cannot connect to the docker daemon", "no docker is connected to bombvault"}},
	{PortInUse, []string{"port is already allocated", "address already in use", "failed to set up container networking"}},
	{ContainerMissing, []string{"no such container", "container no longer exists on the host"}},
	{ContainerNotRunning, []string{"container is paused, restarting or stopped", "is not running"}},
	{StorageAccess, []string{"access denied", "accessdenied", "invalidaccesskeyid", "signaturedoesnotmatch", "403 forbidden", "401 unauthorized", "status code: 403"}},
	{DNSFailed, []string{"no such host", "server misbehaving", "temporary failure in name resolution", "name resolution"}},
	{NetworkFailed, []string{"connection refused", "no route to host", "network is unreachable", "connection reset", "i/o timeout", "broken pipe", "unexpected eof", "the server cannot be reached"}},
	{Timeout, []string{"context deadline exceeded", "timed out", "time limit reached", "timeout"}},
	{PermissionDenied, []string{"permission denied", "operation not permitted", "read-only file system"}},
	{RepoMissing, []string{"repository does not exist", "unable to open config file", "is there a repository at the following location"}},
}

// Classify returns the code for a raw error text, or "" when the text is not
// one of the known kinds.
func Classify(msg string) string {
	text := strings.ToLower(msg)
	if text == "" {
		return ""
	}
	for _, r := range rules {
		for _, f := range r.fragments {
			if strings.Contains(text, f) {
				return r.code
			}
		}
	}
	return ""
}

// typed lists the errors a layer names itself, so a reworded message in a
// later tool version cannot change what the person reads.
var typed = []struct {
	target error
	code   string
}{
	{restic.ErrWrongPassword, WrongPassword},
	{restic.ErrRepoLocked, RepoLocked},
	{restic.ErrBucketMissing, BucketMissing},
	{restic.ErrSnapshotDamaged, SnapshotDamaged},
	{restic.ErrRepoDamaged, RepoDamaged},
	{restic.ErrRepositoryNotExist, RepoMissing},
	{sshconn.ErrHostKeyChanged, SSHHostKey},
	{sshconn.ErrPasswordRefused, SSHAuth},
	{sshconn.ErrUnreachable, NetworkFailed},
	{dockercli.ErrNoDocker, DockerUnreachable},
	{virshcli.ErrNoLibvirt, VMUnreachable},
	{dbdump.ErrNotRunning, ContainerNotRunning},
}

// ClassifyError returns the code for an error, preferring the typed errors the
// packages define over the wording of the message.
func ClassifyError(err error) string {
	if err == nil {
		return ""
	}
	for _, t := range typed {
		if errors.Is(err, t.target) {
			return t.code
		}
	}
	return Classify(err.Error())
}
