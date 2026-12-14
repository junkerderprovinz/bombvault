package desktop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const winfspMSI = "winfsp.msi"

// winfspLibraryIn reports whether dir, the folder WinFsp registered as its
// install, holds the library named dll.
func winfspLibraryIn(dir, dll string) bool {
	_, err := os.Stat(filepath.Join(dir, "bin", dll))
	return err == nil
}

// ensureWinFsp installs the WinFsp package at msi through msiexec unless
// WinFsp is there already. Exit codes 1641 and 3010 mean the install worked
// and a restart finishes it.
func ensureWinFsp(installed bool, msi string, msiexec func(args ...string) (int, error)) error {
	if installed {
		return nil
	}
	if _, err := os.Stat(msi); err != nil {
		return errors.New("WinFsp is missing and its installer is not next to this program")
	}
	code, err := msiexec("/i", msi, "/qn", "/norestart")
	if err != nil {
		return err
	}
	if code != 0 && code != 1641 && code != 3010 {
		return fmt.Errorf("the WinFsp installer exited with code %d", code)
	}
	return nil
}
