//go:build !windows

package programs

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/junkerderprovinz/bombvault/internal/flatpak"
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
	return err == nil && n > 0 && !strings.HasPrefix(pid, "+") && alive(n)
}

func alive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// chromiumHeld reads the link <host>-<pid> a running browser leaves and takes
// away when it is closed. After a crash it stays, so a process of this
// computer that is gone lets the folder go. A sandbox has process numbers of
// its own, which say nothing out here.
func chromiumHeld(dir string, sandboxed bool) bool {
	target, err := os.Readlink(filepath.Join(dir, "SingletonLock"))
	if err != nil {
		return false
	}
	dash := strings.LastIndex(target, "-")
	pid, err := strconv.Atoi(target[dash+1:])
	host, hostErr := os.Hostname()
	if sandboxed || flatpak.ID() != "" || dash < 0 || err != nil || pid <= 0 || hostErr != nil || target[:dash] != host {
		return true
	}
	return alive(pid)
}
