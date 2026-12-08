//go:build !windows

package desktop

import (
	"errors"
	"os"
	"syscall"
)

// lockFile holds f for this process alone, or answers ErrRunning when another
// process holds it. The kernel lets the lock go when the process ends, killed
// or not.
func lockFile(f *os.File) error {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) //nolint:gosec // G115: a file descriptor fits an int
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return ErrRunning
	}
	return err
}
