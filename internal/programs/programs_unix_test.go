//go:build !windows

package programs

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
)

const holdEnv = "BV_TEST_HOLD_LOCK"

// TestMain also plays the running program: a process never sees its own
// fcntl locks, so the lock has to be held by another one.
func TestMain(m *testing.M) {
	if file := os.Getenv(holdEnv); file != "" {
		f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE, 0o600) //nolint:gosec // G304: the path the test handed over
		if err == nil {
			err = syscall.FcntlFlock(f.Fd(), syscall.F_SETLK, &syscall.Flock_t{Type: syscall.F_WRLCK})
		}
		fmt.Println(err)
		_, _ = bufio.NewReader(os.Stdin).ReadByte()
		return
	}
	os.Exit(m.Run())
}

func holdProfile(t *testing.T, profile string) (release func()) {
	t.Helper()
	cmd := exec.Command(os.Args[0]) //nolint:gosec // G204: this test binary
	cmd.Env = append(os.Environ(), holdEnv+"="+filepath.Join(profile, ".parentlock"))
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if said, err := bufio.NewReader(out).ReadString('\n'); err != nil || said != "<nil>\n" {
		t.Fatalf("hold %s: %q, %v", profile, said, err)
	}
	return func() {
		_ = in.Close()
		_ = cmd.Wait()
	}
}

func TestTheLockLinkCountsOnlyWhereTheFileLockIsMissing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "firefox")
	profile := filepath.Join(dir, "abc.default")
	if err := os.MkdirAll(profile, 0o700); err != nil {
		t.Fatal(err)
	}
	alive := strconv.Itoa(os.Getpid())
	for target, open := range map[string]bool{
		"127.0.1.1:" + alive:   true,
		"127.0.1.1:+" + alive:  false,
		"127.0.1.1:2147483646": false,
	} {
		link := filepath.Join(profile, "lock")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if got := (Program{Dir: dir}).Open(); got != open {
			t.Errorf("lock -> %s: open = %v, want %v", target, got, open)
		}
		if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
	}
}

func holdChromium(t *testing.T, dir string) (release func()) {
	t.Helper()
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "SingletonLock")
	if err := os.Symlink(host+"-"+strconv.Itoa(os.Getpid()), link); err != nil {
		t.Fatal(err)
	}
	return func() { _ = os.Remove(link) }
}

func TestAChromiumLockCountsUnlessItsProcessIsSurelyGone(t *testing.T) {
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	const gone = "2147483646"
	for name, c := range map[string]struct {
		target    string
		sandboxed bool
		open      bool
	}{
		"running":                 {host + "-" + strconv.Itoa(os.Getpid()), false, true},
		"left behind by a crash":  {host + "-" + gone, false, false},
		"held by another host":    {"far-away-" + gone, false, true},
		"numbered by its sandbox": {host + "-" + gone, true, true},
		"unreadable":              {"nonsense", false, true},
	} {
		t.Run(name, func(t *testing.T) {
			p := chrome(t)
			p.sandboxed = c.sandboxed
			if err := os.Symlink(c.target, filepath.Join(p.Dir, "SingletonLock")); err != nil {
				t.Fatal(err)
			}
			if got := p.Open(); got != c.open {
				t.Errorf("open = %v, want %v", got, c.open)
			}
		})
	}
}
