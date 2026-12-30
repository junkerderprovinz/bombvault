//go:build !windows

package programs

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// locked reports whether a running program uses the profile. It holds an
// fcntl lock on .parentlock, which stays behind when it ends.
func locked(profile string) bool {
	f, err := os.Open(filepath.Join(profile, ".parentlock")) //nolint:gosec // G304: a file of the user's own profile
	if err == nil {
		defer func() { _ = f.Close() }()
		lock := syscall.Flock_t{Type: syscall.F_WRLCK}
		if syscall.FcntlFlock(f.Fd(), syscall.F_GETLK, &lock) == nil && lock.Type != syscall.F_UNLCK {
			return true
		}
	}
	return linkLocked(filepath.Join(profile, "lock"))
}

// linkLocked reads the link <address>:<pid> a program leaves on a file system
// without fcntl locks. A plus before the pid says the program holds the fcntl
// lock as well, and then only that one counts.
func linkLocked(link string) bool {
	target, err := os.Readlink(link)
	if err != nil {
		return false
	}
	_, pid, _ := strings.Cut(target, ":")
	n, err := strconv.Atoi(pid)
	if err != nil || n <= 0 || strings.HasPrefix(pid, "+") {
		return false
	}
	err = syscall.Kill(n, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
