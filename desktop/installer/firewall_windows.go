package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"

	"golang.org/x/sys/windows/registry"

	"github.com/junkerderprovinz/bombvault/internal/firewall"
)

// keepFirewall matches the firewall rule to what the run left: a rule for
// the installed program after an install or update, none once it is
// uninstalled. An uninstall that was called off leaves the rule.
func keepFirewall() error {
	uninstall := slices.Contains(os.Args[1:], "--uninstall")
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `Software\Microsoft\Windows\CurrentVersion\Uninstall\BombVault`, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		if uninstall {
			return firewall.Close()
		}
		return nil
	}
	if err != nil || uninstall {
		return err
	}
	defer k.Close() //nolint:errcheck // a key handle
	dir, _, err := k.GetStringValue("InstallLocation")
	if err != nil {
		return err
	}
	return firewall.Open(filepath.Join(dir, "BombVault.exe"))
}
