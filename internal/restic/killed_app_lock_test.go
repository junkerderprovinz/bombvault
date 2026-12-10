package restic

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// killedAppEnv set to "1" turns a child copy of the test binary into a
// BombVault that backs up its stdin into the repository repo in its working
// folder.
const killedAppEnv = "BOMBVAULT_KILLED_APP"

func TestKilledAppHelper(t *testing.T) {
	if os.Getenv(killedAppEnv) != "1" {
		return
	}
	r := Restic{Bin: "restic", Processes: &Processes{}}
	_, _ = r.BackupStdin(context.Background(), "repo", os.Stdin, "held", nil, Mode{})
}

// killAppMidBackup runs a BombVault that backs up into repo, a folder named
// repo, kills it once its restic holds the lock and gives that restic time to
// end with it.
func killAppMidBackup(t *testing.T, repo string) {
	t.Helper()
	app := exec.Command(os.Args[0], "-test.run=^TestKilledAppHelper$") //nolint:gosec // G204: the test binary itself
	app.Dir = filepath.Dir(repo)
	app.Env = append(os.Environ(), killedAppEnv+"=1")
	stdin, err := app.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close() //nolint:errcheck // a pipe
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	waitForLocks(t, repo, 1)
	if err := app.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = app.Wait()
	// On Linux restic removes its lock once the SIGTERM from dieWithParent
	// reaches it; on Windows the lock stays for good.
	for i := 0; i < 30 && lockFiles(t, filepath.Join(repo, "locks")) > 0; i++ {
		time.Sleep(100 * time.Millisecond)
	}
}

func TestTheStartAfterAKilledAppLeavesNoLockBehind(t *testing.T) {
	needsRestic(t)
	repo := newRepo(t)
	killAppMidBackup(t, repo)
	if err := (Restic{Bin: "restic"}).UnlockDeadRuns(context.Background(), repo, Mode{}); err != nil {
		t.Fatal(err)
	}
	if n := lockFiles(t, filepath.Join(repo, "locks")); n != 0 {
		t.Fatalf("%d locks left after the start that followed a killed BombVault", n)
	}
}

func TestTheStartAfterAKilledAppLeavesTheLockOfARunningResticAlone(t *testing.T) {
	needsRestic(t)
	repo := newRepo(t)
	holdLock(t, repo)
	if err := (Restic{Bin: "restic"}).UnlockDeadRuns(context.Background(), repo, Mode{}); err != nil {
		t.Fatal(err)
	}
	if n := lockFiles(t, filepath.Join(repo, "locks")); n != 1 {
		t.Fatalf("%d locks left, want the one of the backup that still runs", n)
	}
}

func TestTheStartAfterAKilledAppLeavesSharedAndForeignRepositoriesAlone(t *testing.T) {
	needsRestic(t)
	repo := newRepo(t)
	killAppMidBackup(t, repo)
	want := lockFiles(t, filepath.Join(repo, "locks"))
	for _, m := range []Mode{{Sharing: SharingOwner}, {Sharing: SharingMember}, {NoLock: true}} {
		if err := (Restic{Bin: "restic"}).UnlockDeadRuns(context.Background(), repo, m); err != nil {
			t.Fatal(err)
		}
		if n := lockFiles(t, filepath.Join(repo, "locks")); n != want {
			t.Fatalf("mode %+v: %d locks left, want %d", m, n, want)
		}
	}
}
