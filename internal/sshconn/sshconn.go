// Package sshconn manages BombVault's SSH access to the libvirt host (Unraid,
// TrueNAS Scale, or a generic Docker host running libvirtd), used for virsh
// over qemu+ssh:// and for copying NVRAM files. No libvirt path is
// bind-mounted, so the container cannot interfere with the host's own VM
// manager. A Conn from NewIsolated reaches any other host, such as the target
// of a ZFS replica, with a key of its own.
package sshconn

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Conn holds the SSH identity and target for reaching the host's libvirt.
type Conn struct {
	Host string // e.g. "host.docker.internal"
	User string // e.g. "root"
	Port string // SSH port on the host, e.g. "22" or "1004"
	dir  string // <dataDir>/ssh

	// explicitURI replaces the URI VirshURI would build; see VirshURI.
	explicitURI string
	isolated    bool   // set by NewIsolated
	knownHosts  string // set by NewIsolated; empty means dir/known_hosts
}

// New returns a Conn that keeps its key under dataDir/ssh. An empty port
// defaults to 22. A non-empty explicitURI (LIBVIRT_URI) replaces the URI
// VirshURI would build from host, user and port.
func New(host, user, port, dataDir, explicitURI string) *Conn {
	if port == "" {
		port = "22"
	}
	return &Conn{Host: host, User: user, Port: port, dir: filepath.Join(dataDir, "ssh"), explicitURI: explicitURI}
}

// NewIsolated returns a Conn to a host other than the libvirt one, with its
// own key in keyDir and the host keys it pinned in the file knownHosts.
// Several hosts can share one key that way and still pin each host apart. It
// reads no ssh config file, so the identity WriteSSHConfig sets up for every
// host never reaches it.
func NewIsolated(host, user, port, keyDir, knownHosts string) *Conn {
	if port == "" {
		port = "22"
	}
	return &Conn{Host: host, User: user, Port: port, dir: keyDir, isolated: true, knownHosts: knownHosts}
}

// KeyPath is where the private key lies.
func (c *Conn) KeyPath() string { return filepath.Join(c.dir, "id_ed25519") }

func (c *Conn) knownHostsPath() string {
	if c.knownHosts != "" {
		return c.knownHosts
	}
	return filepath.Join(c.dir, "known_hosts")
}

// keygen serialises key creation. Isolated Conns share a key directory, and
// two ssh-keygen runs into one path can leave a private key and a public key
// from different runs.
var keygen sync.Mutex

// EnsureKey generates an ed25519 keypair on first use and reuses it
// thereafter. It also creates the directory known_hosts goes in, since ssh
// does not and would then pin nothing.
func (c *Conn) EnsureKey() error {
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return fmt.Errorf("sshconn: mkdir: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(c.knownHostsPath()), 0o700); err != nil {
		return fmt.Errorf("sshconn: mkdir: %w", err)
	}
	keygen.Lock()
	defer keygen.Unlock()
	if _, err := os.Stat(c.KeyPath()); err == nil {
		return nil
	}
	cmd := exec.Command("ssh-keygen", "-t", "ed25519", "-N", "", "-C", "bombvault", "-f", c.KeyPath()) //nolint:gosec // fixed args, no user input
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("sshconn: keygen: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

// PublicKey returns the authorized_keys line to add on the host.
func (c *Conn) PublicKey() (string, error) {
	b, err := os.ReadFile(c.KeyPath() + ".pub")
	if err != nil {
		return "", fmt.Errorf("sshconn: read pubkey: %w", err)
	}
	return strings.TrimSpace(string(b)), nil
}

// VirshURI is the libvirt connection URI for `virsh -c`. A configured
// explicitURI is returned as is: TrueNAS Scale runs libvirtd on
// /run/truenas_libvirt/libvirt-sock, which needs a ?socket= parameter the
// built form cannot express (see docs/vm-backup-ssh-setup.md).
//
// The key and known_hosts paths are container paths, so ToSlash only matters
// for tests on Windows. known_hosts_verify=auto pins the host key on first
// connect without a prompt; "normal" would hang the non-interactive virsh call.
func (c *Conn) VirshURI() string {
	if c.explicitURI != "" {
		return c.explicitURI
	}
	return fmt.Sprintf("qemu+ssh://%s@%s:%s/system?keyfile=%s&known_hosts=%s&known_hosts_verify=auto",
		c.User, c.Host, c.Port, filepath.ToSlash(c.KeyPath()), filepath.ToSlash(c.knownHostsPath()))
}

// StreamCiphers puts AES-GCM ahead of OpenSSH's default chacha20-poly1305.
// With AES-NI it encrypts several times faster, and a replica stream crosses
// up to four ssh processes, the slowest of which sets the pace. The rest of
// the default list follows for a host that offers no GCM.
const StreamCiphers = "aes128-gcm@openssh.com,aes256-gcm@openssh.com,chacha20-poly1305@openssh.com,aes128-ctr,aes192-ctr,aes256-ctr"

// sshArgs are the common ssh options (key, pinned known_hosts, no prompts).
// ConnectTimeout fails fast when the host is unreachable, for example from a
// macvlan/br0 container that cannot route to it.
func (c *Conn) sshArgs() []string {
	var args []string
	if c.isolated {
		// IdentitiesOnly keeps an agent's keys out as well. A replica stream
		// has no deadline, so a host that drops off mid-stream has to end it
		// within a minute rather than when TCP gives up hours later.
		args = []string{"-F", "none", "-o", "IdentitiesOnly=yes",
			"-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=4"}
	}
	return append(args,
		"-i", c.KeyPath(),
		"-p", c.Port,
		"-o", "Ciphers="+StreamCiphers,
		"-o", "BatchMode=yes",
		"-o", "StrictHostKeyChecking=accept-new",
		"-o", "ConnectTimeout=10",
		"-o", "UserKnownHostsFile="+c.knownHostsPath(),
		c.User+"@"+c.Host,
	)
}

// shellQuote single-quotes s for the remote shell. OpenSSH joins the remote
// arguments into one string that the remote shell splits again, so the NVRAM
// path of a VM named "Windows 11" would otherwise arrive as two arguments. An
// embedded ' is closed, escaped and reopened.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// RemoteCommand is the command line ssh sends to run args on a host, every
// token quoted for its shell.
func RemoteCommand(args ...string) string {
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = shellQuote(a)
	}
	return strings.Join(quoted, " ")
}

// sshExec builds the full ssh argv: the connection options, "--", then the
// remote command with every token shell-quoted.
func (c *Conn) sshExec(remote ...string) []string {
	full := append(c.sshArgs(), "--")
	for _, a := range remote {
		full = append(full, shellQuote(a))
	}
	return full
}

// sshConfigMark heads the file WriteSSHConfig writes, so a later start can
// tell its own file from a person's.
const sshConfigMark = "# Written by BombVault for libvirt's ssh transport.\n"

// ErrForeignSSHConfig is returned when ~/.ssh/config exists and was not
// written by BombVault.
var ErrForeignSSHConfig = errors.New("an ssh config BombVault did not write is in place, so it was left alone")

// WriteSSHConfig writes ~/.ssh/config for libvirt builds whose qemu+ssh
// transport runs the external ssh binary (Unraid among them). That binary
// ignores the URI's keyfile and known_hosts parameters, so without this file
// it falls back to the empty ~/.ssh defaults with strict checking and virsh
// fails with "Host key verification failed".
//
// The file is one Host * block, so it would redirect every ssh call of the
// account. In the container that account is BombVault's own, but run on a
// desktop it is a person's, which is why a file someone else wrote is never
// replaced. It stays Host * because restic's sftp backend and the SFTP free
// space probe start plain ssh too, and the docs tell users to authorize this
// key on their SFTP targets. A Conn to another host is built with NewIsolated
// instead, which reads no config at all.
func (c *Conn) WriteSSHConfig() error {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = "/root"
	}
	dir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("sshconn: mkdir %s: %w", dir, err)
	}
	path := filepath.Join(dir, "config")
	if old, err := os.ReadFile(path); err == nil && !c.ownsSSHConfig(string(old)) { //nolint:gosec // G304: the path is the account's own ~/.ssh/config
		return fmt.Errorf("sshconn: %s: %w", path, ErrForeignSSHConfig)
	}
	cfg := fmt.Sprintf("%sHost *\n  IdentityFile %s\n  UserKnownHostsFile %s\n  StrictHostKeyChecking accept-new\n  BatchMode yes\n  ConnectTimeout 10\n",
		sshConfigMark, filepath.ToSlash(c.KeyPath()), filepath.ToSlash(c.knownHostsPath()))
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		return fmt.Errorf("sshconn: write %s: %w", path, err)
	}
	return nil
}

// ownsSSHConfig reports whether cfg is a file WriteSSHConfig wrote: one with
// the mark, or one from a build before the mark that points at this key.
func (c *Conn) ownsSSHConfig(cfg string) bool {
	return strings.HasPrefix(cfg, sshConfigMark) ||
		strings.Contains(cfg, "IdentityFile "+filepath.ToSlash(c.KeyPath())+"\n")
}

// EnsureKnownHost opens a throwaway SSH connection so the host key is in
// known_hosts before libvirt checks it. Some libvirt builds (e.g. Unraid 12.2)
// do not fill known_hosts even with known_hosts_verify=auto and then fail on
// the empty file. It also confirms that key authentication works.
func (c *Conn) EnsureKnownHost(ctx context.Context) error {
	if _, err := c.Run(ctx, "true"); err != nil {
		return fmt.Errorf("ssh to %s@%s:%s failed (key authorized? host reachable?): %w", c.User, c.Host, c.Port, err)
	}
	return nil
}

// Run executes a command on the host over SSH and returns trimmed stdout. The
// output is returned even when the command fails, so a caller can show it
// next to the error.
func (c *Conn) Run(ctx context.Context, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, "ssh", c.sshExec(args...)...).Output() //nolint:gosec // remote args shell-quoted; host/user from config
	if err != nil {
		return strings.TrimSpace(string(out)), fmt.Errorf("sshconn: run %q: %w", args[0], err)
	}
	return strings.TrimSpace(string(out)), nil
}

// sshBinary is a var so a test can put a stand-in in its place; the argv
// sshExec builds starts with -i, which a go test helper process would take for
// one of its own flags.
var sshBinary = "ssh"

const (
	captureStdoutLimit = 16 << 20
	captureStderrLimit = 64 << 10
)

// RunCapture executes a command on the host over SSH and returns its two
// streams apart. Run discards stderr, which leaves a remote "permission
// denied" as a bare exit status; the ZFS domain reads its reason codes out of
// that text.
func (c *Conn) RunCapture(ctx context.Context, args ...string) (string, string, error) {
	cmd := exec.CommandContext(ctx, sshBinary, c.sshExec(args...)...) //nolint:gosec // remote args shell-quoted; host/user from config
	stdout := &cappedBuffer{max: captureStdoutLimit}
	stderr := &cappedBuffer{max: captureStderrLimit}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	err := cmd.Run()
	out, errOut := strings.TrimSpace(stdout.buf.String()), strings.TrimSpace(stderr.buf.String())
	if err != nil {
		return out, errOut, fmt.Errorf("sshconn: run %q: %w", args[0], err)
	}
	if stdout.cut {
		return out, errOut, fmt.Errorf("sshconn: run %q: %w", args[0], ErrStdoutCut)
	}
	return out, errOut, nil
}

// ErrStdoutCut is what RunCapture returns when stdout ran past its limit. The
// trimmed output cannot show a cut that fell on a line boundary, so a caller
// parsing a listing has to hear it from here.
var ErrStdoutCut = errors.New("the output is larger than the 16 MiB capture limit")

// cappedBuffer keeps the first max bytes and reports the rest as written, so a
// remote command that floods a stream neither fills the container's memory nor
// dies of a broken pipe.
type cappedBuffer struct {
	buf bytes.Buffer
	max int
	cut bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	room := b.max - b.buf.Len()
	if n > room {
		b.cut = true
		p = p[:max(room, 0)]
	}
	b.buf.Write(p) //nolint:errcheck // bytes.Buffer.Write never fails
	return n, nil
}

// ReadFile returns the bytes of a file on the host (used for NVRAM).
func (c *Conn) ReadFile(ctx context.Context, path string) ([]byte, error) {
	out, err := exec.CommandContext(ctx, "ssh", c.sshExec("cat", path)...).Output() //nolint:gosec // remote args shell-quoted
	if err != nil {
		return nil, fmt.Errorf("sshconn: read %q: %w", filepath.Base(path), err)
	}
	return out, nil
}

// WriteFile writes data to a file on the host (used to restore NVRAM) by
// piping it to `tee <path>` over SSH. libvirt owns the nvram directory, so it
// already exists.
func (c *Conn) WriteFile(ctx context.Context, path string, data []byte) error {
	cmd := exec.CommandContext(ctx, "ssh", c.sshExec("tee", path)...) //nolint:gosec // remote args shell-quoted
	cmd.Stdin = bytes.NewReader(data)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil { // stdout (tee's echo) is discarded
		return fmt.Errorf("sshconn: write %q: %s", filepath.Base(path), strings.TrimSpace(stderr.String()))
	}
	return nil
}

// StreamCommand starts a command on the host over SSH and returns its stdout
// as a stream, for output too large for Run to buffer, such as the raw image
// of a zvol VM disk piped into restic. The caller must call wait exactly once
// after reading, whether reading succeeded or not, to reap ssh and get its
// exit status.
func (c *Conn) StreamCommand(ctx context.Context, args ...string) (io.ReadCloser, func() error, error) {
	cmd := exec.CommandContext(ctx, sshBinary, c.sshExec(args...)...) //nolint:gosec // remote args shell-quoted
	stderr := &cappedBuffer{max: captureStderrLimit}
	cmd.Stderr = stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, fmt.Errorf("sshconn: stdout pipe for %q: %w", args[0], err)
	}
	if err := cmd.Start(); err != nil {
		return nil, nil, fmt.Errorf("sshconn: start %q: %w", args[0], err)
	}
	wait := func() error {
		if err := cmd.Wait(); err != nil {
			return &RemoteError{Cmd: args[0], Stderr: strings.TrimSpace(stderr.buf.String()), Err: err}
		}
		return nil
	}
	return stdout, wait, nil
}

// stdinWaitDelay bounds how long RunWithStdin waits for its stdin copy once
// the remote command is gone. The copy can sit in a read of a stream that has
// stalled, and nothing reads what it would write anyway.
const stdinWaitDelay = 5 * time.Second

// RunWithStdin runs a command on the host over SSH with stdin streamed from rd,
// such as a restic dump written back onto a zvol. It is the restore-side
// counterpart of StreamCommand and blocks until the remote command exits.
func (c *Conn) RunWithStdin(ctx context.Context, rd io.Reader, args ...string) error {
	cmd := exec.CommandContext(ctx, sshBinary, c.sshExec(args...)...) //nolint:gosec // remote args shell-quoted
	cmd.Stdin = rd
	cmd.WaitDelay = stdinWaitDelay
	stderr := &cappedBuffer{max: captureStderrLimit}
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil { // stdout is discarded
		return &RemoteError{Cmd: args[0], Stderr: strings.TrimSpace(stderr.buf.String()), Err: err}
	}
	return nil
}

// RunStreams runs a command on the host over SSH with its three streams wired
// to the caller's and nothing kept back, for a command that reports on both
// outputs for as long as it runs. It blocks until the remote command exits.
func (c *Conn) RunStreams(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer, args ...string) error {
	cmd := exec.CommandContext(ctx, sshBinary, c.sshExec(args...)...) //nolint:gosec // remote args shell-quoted
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	cmd.WaitDelay = stdinWaitDelay
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("sshconn: run %q: %w", args[0], err)
	}
	return nil
}

// RemoteError is how a streamed command failed. Err keeps the exit status,
// which tells a failing remote command from ssh itself failing, and Stderr is
// what either of them said.
type RemoteError struct {
	Cmd    string
	Stderr string
	Err    error
}

func (e *RemoteError) Error() string { return fmt.Sprintf("sshconn: run %q: %s", e.Cmd, e.Stderr) }

func (e *RemoteError) Unwrap() error { return e.Err }

// Test verifies the SSH path reaches libvirt: runs `virsh -c <uri> list --all`.
func (c *Conn) Test(ctx context.Context) error {
	out, err := exec.CommandContext(ctx, "virsh", "-c", c.VirshURI(), "list", "--all").CombinedOutput() //nolint:gosec // uri from config
	if err != nil {
		return fmt.Errorf("libvirt over SSH not reachable: %s", lastLine(string(out)))
	}
	return nil
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			return l
		}
	}
	return "unknown error"
}

// ForwardUnix makes the Unix socket remote on the host reachable at local in
// the container, through an ssh -L stream forward that lives until stop is
// called. Unraid's sshd refuses TCP forwarding but allows socket forwarding,
// which is what libvirt's pull-mode backup socket needs.
func (c *Conn) ForwardUnix(ctx context.Context, local, remote string) (stop func(), err error) {
	_ = os.Remove(local)
	args := append([]string{
		"-N",
		"-o", "ExitOnForwardFailure=yes",
		"-o", "StreamLocalBindUnlink=yes",
		"-L", local + ":" + remote,
	}, c.sshArgs()...)
	cmd := exec.Command(sshBinary, args...) //nolint:gosec // socket paths are built by BombVault, host/user from config
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("sshconn: start socket forward: %w", err)
	}
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	stop = func() {
		_ = cmd.Process.Kill()
		<-exited
		_ = os.Remove(local)
	}

	deadline := time.NewTimer(20 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-exited:
			stop()
			return nil, fmt.Errorf("sshconn: socket forward ended: %s", lastLine(stderr.String()))
		case <-ctx.Done():
			stop()
			return nil, ctx.Err()
		case <-deadline.C:
			stop()
			return nil, errors.New("sshconn: socket forward did not come up")
		case <-tick.C:
			// ssh binds the socket once the session is up. A probe connection
			// would reach the NBD server and count as a client there.
			if fi, sErr := os.Stat(local); sErr == nil && fi.Mode()&os.ModeSocket != 0 {
				return stop, nil
			}
		}
	}
}
