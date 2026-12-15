package desktop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/stage"
	"github.com/junkerderprovinz/bombvault/internal/vault"
)

const vaultUnitPath = "/etc/systemd/system/bombvault-vault.service"

// vaultInstallScript runs as root through pkexec. It copies the staged app
// ($1, with its SHA-256 in $2) into a root-owned place and hands over to that
// copy, so nothing it runs comes from a folder the user can write to.
const vaultInstallScript = `set -eu
install -d -m 0755 -o root -g root /usr/lib/bombvault-vault
install -m 0755 -o root -g root "$1" ` + vaultProgram + `.new
echo "$2  ` + vaultProgram + `.new" | sha256sum -c --status - || { rm -f ` + vaultProgram + `.new; echo "the copy of the app does not match" >&2; exit 1; }
mv -f ` + vaultProgram + `.new ` + vaultProgram + `
exec ` + vaultProgram + ` install-vault
`

// wireVault lets the instance offer the protected folder and set it up.
func wireVault(svc *api.Service) {
	svc.SetVaultSetup(newVaultSetup(installVaultFromApp, runWindowFromApp, latestVaultError))
}

// installVaultFromApp asks for an administrator's password once and sets the
// unit up as root.
func installVaultFromApp(ctx context.Context) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return installVaultFrom(ctx, exe, runPkexec)
}

func runPkexec(ctx context.Context, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, "pkexec", args...).CombinedOutput() //nolint:gosec // G204: a fixed script, the staged copy and its hash are its arguments
}

// installVaultFrom stages exe where root can read it. Inside an AppImage exe
// lies in a FUSE mount that refuses every other user, root included.
func installVaultFrom(ctx context.Context, exe string, pkexec func(ctx context.Context, args ...string) ([]byte, error)) error {
	dir, cleanup, err := stage.Dir()
	if err != nil {
		return err
	}
	defer cleanup()
	staged, sum, err := stage.Program(dir, exe)
	if err != nil {
		return err
	}
	out, err := pkexec(ctx, "/bin/sh", "-c", vaultInstallScript, "sh", staged, sum)
	var ee *exec.ExitError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &ee) && (ee.ExitCode() == 126 || ee.ExitCode() == 127):
		return api.ErrVaultRefused
	case errors.Is(err, exec.ErrNotFound):
		return errors.New("pkexec is missing. Install polkit to set up the protected folder")
	}
	return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
}

// runWindowFromApp runs vault-window of the root-owned copy through pkexec.
func runWindowFromApp(ctx context.Context, done string) error {
	out, err := exec.CommandContext(ctx, "pkexec", vaultProgram, "vault-window", done).CombinedOutput() //nolint:gosec // G204: the root-owned copy, with the file to wait for
	var ee *exec.ExitError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &ee) && (ee.ExitCode() == 126 || ee.ExitCode() == 127):
		return api.ErrVaultRefused
	case errors.Is(err, exec.ErrNotFound):
		return errors.New("pkexec is missing. Install polkit to free up space in the protected folder")
	}
	return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
}

// latestVaultError is the newest error the unit logged. A person who may not
// read the system journal gets no reason.
func latestVaultError(ctx context.Context) string {
	out, err := exec.CommandContext(ctx, "journalctl", "-u", "bombvault-vault.service", "-p", "err", "-n", "1", "--no-pager", "-o", "cat").Output()
	if err != nil {
		return ""
	}
	return reasonText(string(out))
}

// vaultCommand runs the commands of the protected folder's service, and
// reports whether args named one.
func vaultCommand(args []string) (int, bool) {
	switch args[0] {
	case "install-vault":
		return installVault(os.Stdout), true
	case "vault-window":
		return holdWindow(args[1:]), true
	case "vault-install-script":
		_, _ = fmt.Print(vaultInstallScript)
		return 0, true
	case "serve-vault":
		return serveVault(), true
	}
	return 0, false
}

// installVault writes the unit and starts it. It runs as root.
func installVault(out io.Writer) int {
	if os.Geteuid() != 0 {
		_, _ = fmt.Fprintln(out, "the protected folder is set up by an administrator")
		return 1
	}
	if err := os.WriteFile(vaultUnitPath, []byte(vaultUnit()), 0o644); err != nil { //nolint:gosec // G306: units are world-readable
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	for _, args := range [][]string{{"daemon-reload"}, {"enable", "--now", "bombvault-vault.service"}} {
		if o, err := exec.Command("systemctl", args...).CombinedOutput(); err != nil { //nolint:gosec // G204: fixed verbs on the vault's own unit
			_, _ = fmt.Fprintf(out, "systemctl %s: %v: %s\n", strings.Join(args, " "), err, strings.TrimSpace(string(o)))
			return 1
		}
	}
	if err := vault.WaitReady(context.Background(), vaultStartTimeout); err != nil {
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	_, _ = fmt.Fprintln(out, "the protected folder is set up")
	return 0
}

// holdWindow runs as root and opens the window until the file in args appears.
func holdWindow(args []string) int {
	if len(args) != 1 || os.Geteuid() != 0 {
		return 2
	}
	if err := vault.HoldWindow(context.Background(), vault.Dir(), args[0], windowCap); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func serveVault() int {
	ln, err := vault.Listen()
	if err == nil {
		err = vault.Serve(context.Background(), vault.Dir(), ln)
	}
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
