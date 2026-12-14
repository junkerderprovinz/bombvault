package desktop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/vault"
)

const vaultUnitPath = "/etc/systemd/system/bombvault-vault.service"

// vaultInstallScript runs as root through pkexec. It copies the app into a
// root-owned place and hands over to that copy, so nothing it runs comes from
// a folder the user can write to.
const vaultInstallScript = `set -eu
install -d -m 0755 -o root -g root /usr/lib/bombvault-vault
install -m 0755 -o root -g root "$1" ` + vaultProgram + `.new
mv -f ` + vaultProgram + `.new ` + vaultProgram + `
exec ` + vaultProgram + ` install-vault
`

// wireVault lets the instance offer the protected folder and set it up.
func wireVault(svc *api.Service) {
	svc.SetVaultSetup(newVaultSetup(installVaultFromApp))
}

// installVaultFromApp asks for an administrator's password once and sets the
// unit up as root.
func installVaultFromApp(ctx context.Context) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	out, err := exec.CommandContext(ctx, "pkexec", "/bin/sh", "-c", vaultInstallScript, "sh", exe).CombinedOutput() //nolint:gosec // G204: a fixed script, the app's own path is its argument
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

// vaultCommand runs the commands of the protected folder's service, and
// reports whether args named one.
func vaultCommand(args []string) (int, bool) {
	switch args[0] {
	case "install-vault":
		return installVault(os.Stdout), true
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

func serveVault() int {
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(vault.Port)))
	if err == nil {
		err = vault.Serve(context.Background(), vault.Dir(), ln)
	}
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
