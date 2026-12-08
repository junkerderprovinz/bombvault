//go:build linux || windows

package restic

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// restic holds a lock on the repository while it runs, so one that outlives a
// killed BombVault blocks every backup after the restart until it ends.
func TestResticEndsWhenBombVaultIsKilled(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "restic.pid")
	parent := exec.Command(os.Args[0], "-test.run=^$") //nolint:gosec // G204: the test binary itself
	parent.Env = append(os.Environ(), fakeResticEnv+"=start-sleeper", fakePIDFileEnv+"="+pidFile)
	if err := parent.Start(); err != nil {
		t.Fatal(err)
	}
	var pid int
	for deadline := time.Now().Add(10 * time.Second); pid == 0; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			_ = parent.Process.Kill()
			t.Fatal("the restic stand-in did not start")
		}
		b, _ := os.ReadFile(pidFile) //nolint:gosec // G304: the file the stand-in wrote
		pid, _ = strconv.Atoi(string(b))
	}
	if err := parent.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = parent.Wait()
	for deadline := time.Now().Add(5 * time.Second); processRuns(t, pid); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("restic %d still runs after BombVault was killed", pid)
		}
	}
}
