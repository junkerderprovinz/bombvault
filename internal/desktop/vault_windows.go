package desktop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/elevate"
	"github.com/junkerderprovinz/bombvault/internal/vault"
	"github.com/junkerderprovinz/bombvault/internal/winsvc"
	"golang.org/x/sys/windows"
)

// wireVault lets the instance offer the protected folder and set it up.
func wireVault(svc *api.Service) {
	svc.SetVaultSetup(newVaultSetup(installVaultFromApp, runWindowFromApp, latestVaultError))
}

// installVaultFromApp runs install-vault of the installed program as an
// administrator, after the UAC prompt.
func installVaultFromApp(ctx context.Context) error {
	exe, err := installedExe()
	if err != nil {
		return err
	}
	if err := elevate.Run(ctx, exe, "install-vault"); err != nil {
		if errors.Is(err, elevate.ErrRefused) {
			return api.ErrVaultRefused
		}
		return err
	}
	return nil
}

// runWindowFromApp runs vault-window of the installed program as an
// administrator, after the UAC prompt.
func runWindowFromApp(ctx context.Context, done string) error {
	exe, err := installedExe()
	if err != nil {
		return err
	}
	if err := elevate.Run(ctx, exe, "vault-window", done); err != nil {
		if errors.Is(err, elevate.ErrRefused) {
			return api.ErrVaultRefused
		}
		return err
	}
	return nil
}

// latestVaultError is the newest error the service wrote to the event log.
func latestVaultError(ctx context.Context) string {
	out, err := exec.CommandContext(ctx, "wevtutil", "qe", "Application", "/q:*[System[Provider[@Name='BombVault Vault'] and (Level=2)]]", "/c:1", "/rd:true", "/f:xml").Output()
	if err != nil {
		return ""
	}
	return eventMessage(out)
}

// vaultCommand runs the commands of the protected folder's service, and
// reports whether args named one.
func vaultCommand(args []string) (int, bool) {
	switch args[0] {
	case "install-vault":
		return installVault(os.Stdout), true
	case "vault-window":
		return holdWindow(args[1:]), true
	case "uninstall-vault":
		return uninstallVault(os.Stdout), true
	case "serve-vault":
		return serveVault(), true
	}
	return 0, false
}

func installVault(out io.Writer) int {
	exe, err := installedExe()
	if err == nil {
		err = winsvc.Vault.RegisterEvents()
	}
	if err == nil {
		err = winsvc.Vault.Install(exe, "serve-vault")
		if errors.Is(err, windows.ERROR_SERVICE_EXISTS) {
			err = nil
		}
	}
	if err == nil {
		err = winsvc.Vault.Start()
		if errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
			err = nil
		}
	}
	if err != nil {
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	if err := vault.WaitReady(context.Background(), vaultStartTimeout); err != nil {
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	_, _ = fmt.Fprintln(out, "the protected folder is set up")
	return 0
}

// uninstallVault removes the service and leaves the folder, which holds the
// backups.
func uninstallVault(out io.Writer) int {
	_ = winsvc.Vault.RemoveEvents()
	if err := winsvc.Vault.Uninstall(); err != nil {
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	return 0
}

// holdWindow runs as an administrator and opens the window until the file in
// args appears.
func holdWindow(args []string) int {
	if len(args) != 1 {
		return 2
	}
	if err := vault.HoldWindow(context.Background(), vault.Dir(), args[0], windowCap); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// serveVault runs as winsvc.Vault.
func serveVault() int {
	err := winsvc.Vault.Run(func(ctx context.Context, _ <-chan winsvc.Event) error {
		ln, err := vault.Listen()
		if err == nil {
			err = vault.Serve(ctx, vault.Dir(), ln)
		}
		if err != nil && !errors.Is(err, context.Canceled) {
			winsvc.Vault.ReportError(err)
		}
		return err
	})
	if err != nil {
		log.Printf("fatal: %v", err)
		return 1
	}
	return 0
}
