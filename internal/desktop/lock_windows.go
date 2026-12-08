package desktop

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// lockFile holds f for this process alone, or answers ErrRunning when another
// process holds it. Windows lets the lock go when the process ends, killed or
// not.
func lockFile(f *os.File) error {
	err := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, new(windows.Overlapped))
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return ErrRunning
	}
	return err
}
