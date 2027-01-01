package remotes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/nowindow"
)

// Timeout bounds one call to a remote, so a dead backend answers in the form
// instead of holding the request.
const Timeout = 30 * time.Second

// DraftName is the remote a draft is reachable under, for one call only.
const DraftName = "BVDRAFT"

// NameRe is what a remote name may look like. rclone addresses a remote as
// name:path, so a colon or a slash makes the location unparseable, and a space
// or a bracket breaks the section header.
var NameRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// Rclone runs the rclone binary against BombVault's own config file.
type Rclone struct {
	// Bin is the binary to run, "rclone" when empty.
	Bin    string
	Config string
	// Env is what rclone needs besides Config, such as the password of an
	// encrypted one.
	Env []string
	// CertDir is the folder of certificates to trust beside the system's.
	CertDir string

	mu       sync.Mutex
	backends map[string]Backend
}

// Draft is a remote described by a form and not saved yet. Stored holds
// settings as the config keeps them, passwords obscured already, which the
// form's settings are laid over: a saved remote whose secrets the form does
// not show.
type Draft struct {
	Backend  string
	Settings map[string]string
	Stored   map[string]string
	// Learned is what rclone wrote into the remote while it reached it: a
	// refreshed token, the session a sign-in opened, or what its own setup
	// found. The path FindPath added to the address is kept with it.
	Learned map[string]string
	// Asks says that whoever sent the draft can be asked for a typed answer
	// while it is set up, and Paused where its setup waits for one.
	Asks   bool
	Paused Pause
}

func (r *Rclone) command(ctx context.Context, env []string, args ...string) *exec.Cmd {
	bin := r.Bin
	if bin == "" {
		bin = "rclone"
	}
	cmd := exec.CommandContext(ctx, bin, args...) //nolint:gosec // G204: fixed subcommands; secrets travel in the environment or on stdin, except a login token rclone's setup uses up at once
	cmd.Env = slices.Concat(os.Environ(), []string{"RCLONE_CONFIG=" + r.Config}, r.Env, env)
	nowindow.Hide(cmd)
	return cmd
}

func (r *Rclone) run(ctx context.Context, env []string, stdin string, args ...string) ([]byte, error) {
	cmd := r.command(ctx, env, args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out, errBuf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errBuf
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, errors.New("the remote did not answer in time")
		}
		return nil, errors.New(explain(lastError(errBuf.String(), err)))
	}
	return out.Bytes(), nil
}

// callPrefixRe is what rclone puts in front of a failure: the remote, which
// for a draft is a name nobody chose, and the call inside rclone that failed.
var callPrefixRe = regexp.MustCompile(`^(?:Failed to create file system for "[^"]*": |NewFs: |error in ListJSON: )`)

// hints say what to do about the failures people meet setting a remote up,
// which rclone words for someone who edits rclone.conf by hand. Without keep
// rclone's sentence is left out, because it points at commands BombVault
// does not have.
var hints = []struct {
	match, hint string
	keep        bool
}{
	{"unable to authenticate", "the server did not accept BombVault's SSH key. Add the public key the form shows to the authorized keys of this user on the server, then test again", true},
	{"Non-anonymous sessions must use encryption", "the server only takes encrypted logins. Set Encryption to Explicit TLS, or to Implicit TLS for a server that expects FTPS on port 990", true},
	{"the remote url looks incorrect", "BombVault found no Nextcloud files under this address. Enter the server address alone, such as https://cloud.example.com, or with http:// if the server has no HTTPS. If Nextcloud runs in a folder of that server, enter https://cloud.example.com/FOLDER/remote.php/dav/files/USER/ with your own folder and user name", false},
	{"AuthorizationHeaderMalformed", "the server signs for another region than the form names, and an empty region means us-east-1. Fill in the region the server is set up with: for Garage it is s3_region in garage.toml, garage unless it was changed", true},
}

// explain takes rclone's prefixes off a failure and puts a hint in front of
// one the form can be changed to get past.
func explain(msg string) string {
	for next := callPrefixRe.ReplaceAllString(msg, ""); next != msg; next = callPrefixRe.ReplaceAllString(msg, "") {
		msg = next
	}
	for _, h := range hints {
		if !strings.Contains(msg, h.match) {
			continue
		}
		if !h.keep {
			return h.hint
		}
		return h.hint + " (" + msg + ")"
	}
	return msg
}

// logPrefix is the time and level rclone puts in front of each line.
var logPrefix = regexp.MustCompile(`^\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2} [A-Z]+\s*:\s*`)

// lastError picks the line of rclone's output that says what went wrong, and
// of a summary that counts errors, the last error it names.
func lastError(stderr string, err error) string {
	var last string
	for line := range strings.SplitSeq(strings.TrimSpace(stderr), "\n") {
		if line = strings.TrimSpace(logPrefix.ReplaceAllString(strings.TrimSpace(line), "")); line != "" {
			last = line
		}
	}
	if _, after, ok := strings.Cut(last, "last error was: "); ok {
		last = after
	}
	if last == "" {
		return err.Error()
	}
	return last
}

// Backends returns how rclone describes the backends the providers use. The
// first answer is kept, since the binary does not change underneath; a failed
// one is not, so the next caller asks again.
func (r *Rclone) Backends(ctx context.Context) (map[string]Backend, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.backends != nil {
		return r.backends, nil
	}
	// Detached from the caller: the page that asks first may be closed while
	// rclone answers, and the list serves every caller after it.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), Timeout)
	defer cancel()
	out, err := r.run(ctx, nil, "", "config", "providers")
	if err != nil {
		return nil, fmt.Errorf("rclone config providers: %w", err)
	}
	backends, err := ParseBackends(out)
	if err != nil {
		return nil, err
	}
	r.backends = backends
	return backends, nil
}

// Obscure turns a password into the form rclone reads. It asks rclone
// itself, since the format is rclone's and a wrong one fails to sign in
// while looking right. The password goes in on stdin, never as an argument.
func (r *Rclone) Obscure(ctx context.Context, plain string) (string, error) {
	if strings.TrimSpace(plain) == "" {
		return "", errors.New("the password is empty")
	}
	out, err := r.run(ctx, nil, plain, "obscure", "-")
	if err != nil {
		return "", fmt.Errorf("could not prepare the password with rclone: %w", err)
	}
	obscured := strings.TrimSpace(string(out))
	if obscured == "" {
		return "", errors.New("rclone returned an empty password")
	}
	return obscured, nil
}

// Settings returns a draft's settings as rclone stores them: every password
// obscured, empty values left out. A password keeps its spaces, which can
// belong to it; every other value is trimmed.
func (r *Rclone) Settings(ctx context.Context, d Draft) (map[string]string, error) {
	backends, err := r.Backends(ctx)
	if err != nil {
		return nil, err
	}
	b, ok := backends[d.Backend]
	if !ok {
		return nil, fmt.Errorf("rclone has no backend %q", d.Backend)
	}
	out := make(map[string]string, len(d.Stored)+len(d.Settings))
	maps.Copy(out, d.Stored)
	for k, v := range d.Settings {
		if strings.TrimSpace(v) == "" {
			continue
		}
		if !optionRe.MatchString(k) {
			return nil, fmt.Errorf("%q is no rclone option", k)
		}
		password := PasswordOption(b, k)
		if commandRe.MatchString(k) && v != d.Stored[k] || !password && InlineCommand(v) {
			return nil, fmt.Errorf("%s: %w", k, ErrCommand)
		}
		if password {
			if v, err = r.Obscure(ctx, v); err != nil {
				return nil, err
			}
		} else {
			v = strings.TrimSpace(v)
		}
		out[k] = v
	}
	return out, nil
}

// draftEnv defines the draft as the remote DraftName in the environment of
// one call.
func (r *Rclone) draftEnv(ctx context.Context, d Draft) ([]string, error) {
	settings, err := r.Settings(ctx, d)
	if err != nil {
		return nil, err
	}
	prefix := "RCLONE_CONFIG_" + DraftName + "_"
	env := []string{prefix + "TYPE=" + d.Backend}
	keys := make([]string, 0, len(settings))
	for k := range settings {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		env = append(env, prefix+strings.ToUpper(k)+"="+settings[k])
	}
	return env, nil
}

// Folders lists the folders in dir of a saved remote, or of a draft when d is
// not nil. At the root of a bucket store they are the buckets.
func (r *Rclone) Folders(ctx context.Context, remote string, d *Draft, dir string) ([]string, error) {
	return r.list(ctx, remote, d, strings.Trim(dir, "/"))
}

// Reach lists dir of a draft just as it is written, so a leading slash is the
// root of an SFTP server and not the home of its user.
func (r *Rclone) Reach(ctx context.Context, d *Draft, dir string) error {
	_, err := r.list(ctx, "", d, dir)
	return err
}

func (r *Rclone) list(ctx context.Context, remote string, d *Draft, dir string) ([]string, error) {
	env, remote, done, err := r.target(ctx, remote, d)
	if err != nil {
		return nil, err
	}
	defer done()
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	// One attempt: a form waits on the answer, and a wrong password does not
	// get righter by retrying.
	out, err := r.run(ctx, env, "", "lsjson", "--dirs-only", "--max-depth", "1",
		"--retries", "1", "--low-level-retries", "1", "--", remote+":"+dir)
	if err != nil {
		return nil, err
	}
	var entries []struct{ Name string }
	if err := json.Unmarshal(out, &entries); err != nil {
		return nil, fmt.Errorf("read rclone's listing: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name)
	}
	sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
	return names, nil
}

// MakeFolder creates child in dir and returns the new folder's path.
func (r *Rclone) MakeFolder(ctx context.Context, remote string, d *Draft, dir, child string) (string, error) {
	child = strings.Trim(strings.TrimSpace(child), "/")
	if child == "" || strings.ContainsAny(child, "/\\") || child == "." || child == ".." {
		return "", errors.New("a folder name may not be empty or contain a slash")
	}
	env, remote, done, err := r.target(ctx, remote, d)
	if err != nil {
		return "", err
	}
	defer done()
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	created := path.Join(dir, child)
	if _, err := r.run(ctx, env, "", "mkdir", "--", Join(remote, created)); err != nil {
		return "", err
	}
	return created, nil
}

// Check reaches a remote by listing its root.
func (r *Rclone) Check(ctx context.Context, remote string, d *Draft) error {
	_, err := r.Folders(ctx, remote, d, "")
	return err
}

// Free returns the free space of a remote in bytes. ok is false when the
// backend does not report it, which most object stores do not.
func (r *Rclone) Free(ctx context.Context, remote string, d *Draft) (free int64, ok bool) {
	env, remote, done, err := r.target(ctx, remote, d)
	if err != nil {
		return 0, false
	}
	defer done()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := r.run(ctx, env, "", "about", "--json", "--retries", "1", "--low-level-retries", "1", "--", Join(remote, ""))
	if err != nil {
		return 0, false
	}
	var about struct{ Free *int64 }
	if json.Unmarshal(out, &about) != nil || about.Free == nil {
		return 0, false
	}
	return *about.Free, true
}

// target is the remote one call reaches and the environment it needs. A
// draft gets a config file of its own for the call, so a token rclone
// refreshes or a session it opens stays with the draft: done hands that to
// d.Learned and removes the file.
func (r *Rclone) target(ctx context.Context, remote string, d *Draft) (env []string, name string, done func(), err error) {
	if d == nil {
		if !NameRe.MatchString(remote) {
			return nil, "", nil, errors.New("not a remote name")
		}
		return nil, remote, func() {}, nil
	}
	env, err = r.draftEnv(ctx, *d)
	if err != nil {
		return nil, "", nil, err
	}
	dir, err := os.MkdirTemp(filepath.Dir(r.Config), "rclone-draft-")
	if err != nil {
		return nil, "", nil, fmt.Errorf("make room for the draft's rclone config: %w", err)
	}
	conf := filepath.Join(dir, "rclone.conf")
	done = func() {
		d.learn(readFile(conf), nil)
		_ = os.RemoveAll(dir)
	}
	return append(env, "RCLONE_CONFIG="+conf), DraftName, done, nil
}

// learn takes into the draft what rclone wrote into its section of conf that
// is not what seed gave it, so the next call starts from there.
func (d *Draft) learn(conf string, seed map[string]string) {
	for k, v := range sectionValues(conf, DraftName) {
		if k != "type" && v != seed[k] {
			d.keep(k, v)
		}
	}
}

// keep puts a setting into the draft and remembers it.
func (d *Draft) keep(name, value string) {
	if d.Learned == nil {
		d.Learned = map[string]string{}
	}
	d.Learned[name] = value
	d.Settings[name] = value
}

// forget drops a setting from the draft and from what is remembered of it.
func (d *Draft) forget(name string) {
	if d.Settings[name] != "" {
		d.keep(name, "")
	}
}

func readFile(path string) string {
	raw, err := os.ReadFile(path) //nolint:gosec // G304: a file this package made
	if err != nil {
		return ""
	}
	return string(raw)
}

// sectionValues returns the settings of one remote of an rclone config, its
// type among them.
func sectionValues(conf, name string) map[string]string {
	var out map[string]string
	in := false
	for line := range strings.SplitSeq(conf, "\n") {
		line = strings.TrimSpace(line)
		if m := sectionHeaderRe.FindStringSubmatch(line); m != nil {
			in = strings.TrimSpace(m[1]) == name
			if in && out == nil {
				out = map[string]string{}
			}
			continue
		}
		if key, value, ok := strings.Cut(line, "="); in && ok {
			out[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	return out
}

// Join puts a remote and a path together the way rclone reads them.
func Join(remote, dir string) string {
	return remote + ":" + strings.Trim(dir, "/")
}
