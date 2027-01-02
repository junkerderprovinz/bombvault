package errcode_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/dbdump"
	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/errcode"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/sshconn"
	"github.com/junkerderprovinz/bombvault/internal/virshcli"
)

func TestClassifyMessage(t *testing.T) {
	cases := []struct {
		name string
		msg  string
		want string
	}{
		{"lock held by another process", "restic forget failed: unable to create lock in backend: repository is already locked by PID 12339 on b4a1179b760d by root (UID 0, GID 0)", errcode.RepoLocked},
		{"exclusive lock", "restic snapshots failed: unable to create lock in backend: repository is already locked exclusively by PID 1558 on b4a1179b760d by root (UID 0, GID 0)", errcode.RepoLocked},
		{"wrong password", "restic snapshots failed: Fatal: wrong password or no key found", errcode.WrongPassword},
		{"repository missing", "Fatal: repository does not exist: unable to open config file: stat /host/user/user/bombvault/vms/config: no such file or directory", errcode.RepoMissing},
		{"rclone repository missing", "restic snapshots failed: Fatal: repository does not exist: unable to open config file: <config/> does not exist", errcode.RepoMissing},
		{"disk full", "restic restore failed: no space left on device", errcode.DiskFull},
		{"copy stopped with room left", "USB: the copy stopped because this storage location is almost full", errcode.NearlyFull},
		{"copy that filled the disk", "USB: the copy stopped because this storage location is almost full: restic copy failed: no space left on device", errcode.NearlyFull},
		{"google drive full", "googleapi: Error 403: The user's Drive storage quota has been exceeded., storageQuotaExceeded", errcode.DiskFull},
		{"onedrive full", "quotaLimitReached: Insufficient Space Available: 507 Insufficient Storage", errcode.DiskFull},
		{"dropbox full", "upload failed: path/insufficient_space/..", errcode.DiskFull},
		{"quota", "write /mnt/user/bombvault/data/ab/abcdef: disk quota exceeded", errcode.DiskFull},
		{"permission denied on a path", "Fatal: unable to open config file: open /mnt/x/config: permission denied", errcode.PermissionDenied},
		{"permission outweighs absence wording", "Fatal: unable to open config file: open /mnt/remote/config: permission denied: no such file or directory", errcode.PermissionDenied},
		{"read only share", "open /mnt/disks/usb/bombvault/locks/abc: read-only file system", errcode.PermissionDenied},
		{"dns lookup fails", `Fatal: unable to open config file: Head "http://:***@xxxxxx.xx:8000/dxp6800/files/config": dial tcp: lookup xxxxxx.xx on 100.80.76.247:53: server misbehaving`, errcode.DNSFailed},
		{"no such host", "Fatal: unable to open config file: dial tcp: lookup backup.example: no such host", errcode.DNSFailed},
		{"connection refused", "Fatal: unable to open config file: dial tcp 10.0.0.5:8000: connect: connection refused", errcode.NetworkFailed},
		{"network timeout", "dial tcp 192.168.98.2:8000: i/o timeout\nIs there a repository at the following location?", errcode.NetworkFailed},
		{"request deadline", `Fatal: unable to open config file: Head "https://x/config": context deadline exceeded`, errcode.Timeout},
		{"bucket missing", "returned error, retrying after 720ms: The specified bucket does not exist", errcode.BucketMissing},
		{"s3 access denied", "Fatal: unable to open config file: Stat: Access Denied.", errcode.StorageAccess},
		{"s3 bad key", "The AWS Access Key Id you provided does not exist in our records. InvalidAccessKeyId", errcode.StorageAccess},
		{"ssh key refused", "ssh to root@192.168.10.5:22 failed (key authorized? host reachable?): exit status 255: root@192.168.10.5: Permission denied (publickey,password).", errcode.SSHAuth},
		{"host key changed", "WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED! Host key verification failed.", errcode.SSHHostKey},
		{"container gone", "inspect container: dockercli: inspect: Error response from daemon: No such container: Nexterm", errcode.ContainerMissing},
		{"container gone constant", "container no longer exists on the host", errcode.ContainerMissing},
		{"container stopped", "container is paused, restarting or stopped", errcode.ContainerNotRunning},
		{"docker unreachable", "inspect container: Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?", errcode.DockerUnreachable},
		{"port taken", "restore: recreate container: dockercli: create-start: Error response from daemon: failed to set up container networking: driver failed programming external connectivity on endpoint JDownloader2: Bind for 0.0.0.0:5800 failed: port is already allocated", errcode.PortInUse},
		{"libvirt over ssh", "libvirt over SSH not reachable: error: End of file while reading data: virt-ssh-helper: cannot connect to '[path]': Failed to connect socket to '[path]': No such file or directory: Input/output error", errcode.VMUnreachable},
		{"vm unknown", "virshcli: dumpxml: failed to get domain 'win11'", errcode.VMMissing},
		{"dump login", "database dump failed: the database refused the login", errcode.DBDumpLogin},
		{"dump of a Redis with an unknown password", "database dump failed: Redis asks for a login that is not in the container settings", errcode.DBDumpLogin},
		{"dump of a Valkey with an unknown password", "database dump failed: Valkey asks for a login that is not in the container settings", errcode.DBDumpLogin},
		{"dump of a MongoDB with an unknown login", "database dump failed: MongoDB asks for a login that is not in the container settings", errcode.DBDumpLogin},
		{"dump generic", "database dump failed: the dump tool reported an error: pg_dump: error: connection to server failed", errcode.DBDumpFailed},
		{"dump time limit", "database dump failed: time limit reached", errcode.DBDumpFailed},
		{"damaged snapshot", "restic snapshots failed: Fatal: failed to load snapshot 1a2b3c4d5e6f: ciphertext verification failed", errcode.SnapshotDamaged},
		{"damage a check found", "reading back containers: restic check failed: Fatal: repository contains errors (damaged packs: 1cd2b202534ba5d17a2f469825195d10580ed5e4c19bc38a99a51cd8dc451b7a)", errcode.RepoDamaged},
		{"damaged repository config", "restic check failed: Fatal: config or key 1a2b3c4d is damaged: ciphertext verification failed", errcode.RepoDamaged},
		{"check that found a damaged snapshot", "restic check failed: snapshot error 6b7b8b90fa1f: failed to load snapshot 6b7b8b90: LoadRaw(<snapshot/6b7b8b90fa>): invalid data returned", errcode.SnapshotDamaged},
		{"check that lost the server", "restic check failed: Load(<data/1cd2b20253>, 0, 0) failed: dial tcp 10.0.0.9:443: i/o timeout", errcode.NetworkFailed},
		{"check that lost the drive", "restic check failed: the storage location went away during the check", errcode.StorageGone},
		{"appdata not mounted", `backup "arr-gluetun-1": its backup folders are not reachable right now (is the appdata share mounted?). Refusing an empty backup that would look successful`, errcode.SourceUnreachable},
		{"storage went away", "backup failed: the storage location went away during the backup", errcode.StorageGone},
		{"restart mid run", "interrupted (BombVault restarted mid-run)", errcode.Interrupted},
		{"cloud sign-in expired", `couldn't fetch token: invalid_grant: "Token has been expired or revoked."`, errcode.CloudSignIn},
		{"untrusted certificate", `Get "https://nas.lan:9000/": tls: failed to verify certificate: x509: certificate signed by unknown authority`, errcode.Certificate},
		{"metadata only restore", "restore into sandbox: restic restore failed: Fatal: There were 1 errors: xattr.LSet [path] trusted.xfs:autofsck: operation not permitted", errcode.PermissionDenied},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := errcode.Classify(tc.msg); got != tc.want {
				t.Errorf("Classify(%q) = %q, want %q", tc.msg, got, tc.want)
			}
		})
	}
}

func TestClassifyLeavesUnknownErrorsWithoutCode(t *testing.T) {
	for _, msg := range []string{
		"",
		"something nobody has seen before",
		"cancelled by the user",
	} {
		if got := errcode.Classify(msg); got != "" {
			t.Errorf("Classify(%q) = %q, want no code", msg, got)
		}
	}
}

func TestClassifyErrorPrefersTypedErrors(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"locked sentinel", fmt.Errorf("restic prune: %w", restic.ErrRepoLocked), errcode.RepoLocked},
		{"wrong password sentinel", fmt.Errorf("check: %w", restic.ErrWrongPassword), errcode.WrongPassword},
		{"missing repository sentinel", fmt.Errorf("check: %w", restic.ErrRepositoryNotExist), errcode.RepoMissing},
		{"missing bucket sentinel", fmt.Errorf("init: %w", restic.ErrBucketMissing), errcode.BucketMissing},
		{"damaged repository sentinel", fmt.Errorf("check: %w", restic.ErrRepoDamaged), errcode.RepoDamaged},
		{"damaged snapshot sentinel", fmt.Errorf("list: %w", restic.ErrSnapshotDamaged), errcode.SnapshotDamaged},
		{"changed host key", fmt.Errorf("test: %w", sshconn.ErrHostKeyChanged), errcode.SSHHostKey},
		{"refused password", fmt.Errorf("test: %w", sshconn.ErrPasswordRefused), errcode.SSHAuth},
		{"unreachable server", fmt.Errorf("test: %w", sshconn.ErrUnreachable), errcode.NetworkFailed},
		{"no docker", fmt.Errorf("list: %w", dockercli.ErrNoDocker), errcode.DockerUnreachable},
		{"no libvirt", fmt.Errorf("list: %w", virshcli.ErrNoLibvirt), errcode.VMUnreachable},
		{"stopped container", fmt.Errorf("dump: %w", dbdump.ErrNotRunning), errcode.ContainerNotRunning},
		{"text fallback", errors.New("no space left on device"), errcode.DiskFull},
		{"unknown", errors.New("boom"), ""},
		{"nil", nil, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := errcode.ClassifyError(tc.err); got != tc.want {
				t.Errorf("ClassifyError(%v) = %q, want %q", tc.err, got, tc.want)
			}
		})
	}
}

func TestEveryRuleCodeHasAnExplanation(t *testing.T) {
	for _, code := range errcode.Codes() {
		if errcode.Plain(code) == "" {
			t.Errorf("code %q has no explanation", code)
		}
	}
	seen := map[string]bool{}
	for _, tc := range errcode.RuleCodes() {
		seen[tc] = true
		if errcode.Plain(tc) == "" {
			t.Errorf("rule code %q has no explanation", tc)
		}
	}
	if len(seen) != len(errcode.Codes()) {
		t.Errorf("%d codes in rules, %d explained", len(seen), len(errcode.Codes()))
	}
}

func TestExplainPutsTheSentenceBeforeTheRawText(t *testing.T) {
	raw := "restic snapshots failed: no space left on device"
	got := errcode.Explain(raw)
	want := errcode.Plain(errcode.DiskFull) + " Details: " + raw
	if got != want {
		t.Errorf("Explain = %q, want %q", got, want)
	}
	if got := errcode.Explain("boom"); got != "boom" {
		t.Errorf("unknown error changed: %q", got)
	}
}
