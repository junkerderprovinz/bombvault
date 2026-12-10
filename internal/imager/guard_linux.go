package imager

import (
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// packageManagerBusy names the package manager that is changing the system
// right now, or returns "". File mode reads the system live, and a backup
// in the middle of an upgrade would keep half of it.
func packageManagerBusy() string {
	for _, l := range []struct{ name, path string }{
		{"apt", "/var/lib/dpkg/lock-frontend"},
		{"dpkg", "/var/lib/dpkg/lock"},
		{"rpm", "/var/lib/rpm/.rpm.lock"},
	} {
		if locked(l.path) {
			return l.name
		}
	}
	if _, err := os.Stat("/var/lib/pacman/db.lck"); err == nil {
		return "pacman"
	}
	for _, p := range []struct{ name, path string }{
		{"zypper", "/run/zypp.pid"},
		{"dnf", "/var/run/dnf.pid"},
	} {
		if pidAlive(p.path) {
			return p.name
		}
	}
	return ""
}

// locked tells whether another process holds a write lock on path, as dpkg
// and rpm take one while they work.
func locked(path string) bool {
	f, err := os.Open(path) //nolint:gosec // G304: fixed lock files
	if err != nil {
		return false
	}
	defer f.Close() //nolint:errcheck // read only
	lk := unix.Flock_t{Type: unix.F_WRLCK, Whence: 0}
	if err := unix.FcntlFlock(f.Fd(), unix.F_GETLK, &lk); err != nil {
		return false
	}
	return lk.Type != unix.F_UNLCK
}

func pidAlive(path string) bool {
	b, err := os.ReadFile(path) //nolint:gosec // G304: fixed pid files
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 {
		return false
	}
	return unix.Kill(pid, 0) == nil
}
