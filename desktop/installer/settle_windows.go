package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"

	"golang.org/x/sys/windows/registry"

	"github.com/junkerderprovinz/bombvault/internal/autorun"
	"github.com/junkerderprovinz/bombvault/internal/firewall"
)

// settle matches what BombVault keeps outside its folder to what the run
// left: a firewall rule for the installed program after an install or
// update, and once it is uninstalled no rule and no sign-in entry for anyone
// signed in. An uninstall that was called off leaves both.
func settle() error {
	uninstall := slices.Contains(os.Args[1:], "--uninstall")
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `Software\Microsoft\Windows\CurrentVersion\Uninstall\BombVault`, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		if uninstall {
			return errors.Join(firewall.Close(), autorun.RemoveEverywhere())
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
