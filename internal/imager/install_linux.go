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
)

// installScript runs as root through pkexec. It only copies the helper out
// of the app into a root-owned place and hands over to that copy; nothing
// it runs comes from a folder the user can write to.
const installScript = `set -eu
install -d -m 0755 -o root -g root ` + LibDir + `
install -m 0755 -o root -g root "$1" ` + Binary + `.new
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
// administrator's password once through pkexec.
func Install(ctx context.Context, from From) error {
	for _, prog := range [][2]string{{"bombvault-imager", from.Imager}, {"restic", from.Restic}} {
		name, p := prog[0], prog[1]
		if p == "" {
			return fmt.Errorf("the app is missing %s", name)
		}
		if _, err := os.Stat(p); err != nil {
			return fmt.Errorf("the app is missing %s: %w", name, err)
		}
	}
	cmd := exec.CommandContext(ctx, "pkexec", "/bin/sh", "-c", installScript, "sh", //nolint:gosec // G204: a fixed script, the paths are its arguments
		from.Imager, strconv.Itoa(os.Getuid()), from.Restic, from.Rclone)
	return pkexec(cmd)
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
