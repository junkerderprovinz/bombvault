package imager

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/stage"
)

// installScript runs as root through pkexec. It checks the staged copies
// of the app's programs against their SHA-256 sums, copies the helper
// into a root-owned place and hands over to that copy, so nothing it runs
// comes from a folder the user can write to. $1 is the helper, $2 the user's
// id, $3 restic, $4 rclone or empty, and $5 to $7 the sums of the three.
const installScript = `set -eu
check() {
	echo "$1  $2" | sha256sum -c --status - || { echo "the copy of $2 does not match" >&2; exit 1; }
}
check "$6" "$3"
[ -z "$4" ] || check "$7" "$4"
install -d -m 0755 -o root -g root ` + LibDir + `
install -m 0755 -o root -g root "$1" ` + Binary + `.new
check "$5" ` + Binary + `.new
mv -f ` + Binary + `.new ` + Binary + `
exec ` + Binary + ` setup --uid "$2" --restic "$3" --rclone "$4"
`

// From names the programs of the app an install copies.
type From struct {
	Imager, Restic, Rclone string
}

// Installed tells whether the helper is set up.
func Installed() bool {
	_, err := os.Stat(Binary)
	if err != nil {
		return false
	}
	_, err = os.Stat(SocketPath)
	return err == nil
}

// Install sets the helper up for the user running this, asking for an
// administrator's password once through pkexec, and fails when the helper
// does not come up afterwards.
func Install(ctx context.Context, from From) error {
	return install(ctx, from, runPkexec, checkHelper)
}

func runPkexec(ctx context.Context, args ...string) error {
	return pkexec(exec.CommandContext(ctx, "pkexec", args...)) //nolint:gosec // G204: a fixed script, the staged copies and their sums are its arguments
}

// install stages the programs where root can read them. Inside an AppImage
// they may lie in a FUSE mount that refuses every other user, root included.
func install(ctx context.Context, from From, run func(ctx context.Context, args ...string) error, up func(context.Context) error) error {
	progs := []struct{ name, path string }{{"bombvault-imager", from.Imager}, {"restic", from.Restic}, {"rclone", from.Rclone}}
	for _, p := range progs[:2] {
		if p.path == "" {
			return fmt.Errorf("the app is missing %s", p.name)
		}
		if _, err := os.Stat(p.path); err != nil {
			return fmt.Errorf("the app is missing %s: %w", p.name, err)
		}
	}
	dir, cleanup, err := stage.Dir()
	if err != nil {
		return err
	}
	defer cleanup()
	var paths, sums [3]string
	for i, p := range progs {
		if p.path == "" {
			continue
		}
		if _, err := os.Stat(p.path); err != nil {
			continue
		}
		if paths[i], sums[i], err = stage.Program(dir, p.path); err != nil {
			return fmt.Errorf("%s: %w", p.name, err)
		}
	}
	err = run(ctx, "/bin/sh", "-c", installScript, "sh",
		paths[0], strconv.Itoa(os.Getuid()), paths[1], paths[2], sums[0], sums[1], sums[2])
	if err != nil {
		return err
	}
	return up(ctx)
}

// helloTimeout is how long a helper may take to answer its first request.
var helloTimeout = 20 * time.Second

// checkHelper starts the helper through its socket and waits for its
// greeting, so a unit that cannot run shows up at setup. The reason is the
// last error the unit logged.
func checkHelper(ctx context.Context) error {
	c, err := Source{}.dial(ctx)
	if err == nil {
		return c.Close()
	}
	reason := ""
	if out, jerr := exec.CommandContext(ctx, "journalctl", "-u", Unit+".service", "-n", "3", "--no-pager", "-o", "cat").Output(); jerr == nil { //nolint:gosec // G204: fixed arguments
		reason = strings.TrimSpace(string(out))
	}
	if reason == "" {
		return fmt.Errorf("the disk image helper was set up but does not start: %w", err)
	}
	return fmt.Errorf("the disk image helper was set up but does not start: %w (%s)", err, reason)
}

// Uninstall removes the helper, asking for an administrator's password
// once. Without a helper it does nothing.
func Uninstall(ctx context.Context) error {
	if _, err := os.Stat(Binary); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return pkexec(exec.CommandContext(ctx, "pkexec", Binary, "remove"))
}

// ErrRefused is a setup the person turned down at the administrator prompt.
var ErrRefused = errors.New("no administrator password was entered, so whole-disk backups stay off")

// pkexec runs cmd and explains the exit codes pkexec gives when nobody
// signed in as an administrator.
func pkexec(cmd *exec.Cmd) error {
	out, err := cmd.CombinedOutput()
	var ee *exec.ExitError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &ee) && (ee.ExitCode() == 126 || ee.ExitCode() == 127):
		return ErrRefused
	case errors.Is(err, exec.ErrNotFound):
		return errors.New("pkexec is missing. Install polkit to turn on whole-disk backups")
	}
	return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
}

// SetupOptions are what setup gets from the install script.
type SetupOptions struct {
	UID            int
	Restic, Rclone string
	// Root prefixes every path, for tests.
	Root string
	// Systemctl runs systemctl; nil runs the real one.
	Systemctl func(args ...string) error
}

// Setup installs the units, the polkit action and root-owned copies of
// restic and rclone, then starts the socket. It runs as root.
func Setup(o SetupOptions) error {
	if o.UID <= 0 {
		return fmt.Errorf("setup needs the user's id, not %d", o.UID)
	}
	at := func(p string) string { return filepath.Join(o.Root, p) }
	if err := copyProgram(o.Restic, at(Restic)); err != nil {
		return fmt.Errorf("restic: %w", err)
	}
	if o.Rclone != "" {
		if _, err := os.Stat(o.Rclone); err == nil {
			if err := copyProgram(o.Rclone, at(Rclone)); err != nil {
				return fmt.Errorf("rclone: %w", err)
			}
		}
	}
	for path, body := range map[string]string{
		ServicePath: ServiceUnit(o.UID),
		SocketPath:  SocketUnit(o.UID),
		PolicyPath:  Policy,
	} {
		if err := os.MkdirAll(filepath.Dir(at(path)), 0o755); err != nil { //nolint:gosec // G301: system folders
			return err
		}
		if err := os.WriteFile(at(path), []byte(body), 0o644); err != nil { //nolint:gosec // G306: units and policies are world-readable
			return err
		}
	}
	sc := o.Systemctl
	if sc == nil {
		sc = systemctl
	}
	for _, args := range [][]string{
		{"daemon-reload"},
		{"enable", "--now", Unit + ".socket"},
		{"try-restart", Unit + ".service"},
	} {
		if err := sc(args...); err != nil {
			return err
		}
	}
	return nil
}

// Remove undoes Setup and deletes the helper itself. It runs as root.
func Remove(root string, sc func(args ...string) error) error {
	if sc == nil {
		sc = systemctl
	}
	at := func(p string) string { return filepath.Join(root, p) }
	_ = sc("disable", "--now", Unit+".socket")
	_ = sc("stop", Unit+".service")
	for _, p := range []string{ServicePath, SocketPath, PolicyPath, Restic, Rclone, Binary} {
		if err := os.Remove(at(p)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	_ = os.Remove(at(LibDir))
	return sc("daemon-reload")
}

func systemctl(args ...string) error {
	out, err := exec.Command("systemctl", args...).CombinedOutput() //nolint:gosec // G204: fixed verbs on the helper's own units
	if err != nil {
		return fmt.Errorf("systemctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// copyProgram copies src to dst as a root-owned program, through a
// temporary file so a running copy is never half overwritten.
func copyProgram(src, dst string) error {
	in, err := os.Open(src) //nolint:gosec // G304: the app's own program, named by the install
	if err != nil {
		return err
	}
	defer in.Close()                                              //nolint:errcheck // read only
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil { //nolint:gosec // G301: programs are world-readable
		return err
	}
	tmp := dst + ".new"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755) //nolint:gosec // G302: a program
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, 0o755); err != nil { //nolint:gosec // G302: a program
		return err
	}
	return os.Rename(tmp, dst)
}
