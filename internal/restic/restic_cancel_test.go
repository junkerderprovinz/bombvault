package restic

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/progress"
)

// resticHelperEnv set to "1" turns a child copy of the test binary into a
// restic stand-in that blocks until it is killed.
const resticHelperEnv = "BOMBVAULT_RESTIC_SLEEPER"

// TestResticSleeper is a helper, not a test. In the child process run() spawns
// it blocks like a long restore until exec.CommandContext kills it; in a normal
// test run it returns at once.
func TestResticSleeper(t *testing.T) {
	if os.Getenv(resticHelperEnv) != "1" {
		return
	}
	time.Sleep(30 * time.Second) // bounded so a stray child can't wedge CI
}

// TestRunWrapsCancelAsContextCanceled cancels a real child mid-run. cmd.Wait
// reports the kill as an *ExitError, so run() has to check ctx.Err() and wrap
// context.Canceled itself, or every caller would record a user cancel as a
// failure.
func TestRunWrapsCancelAsContextCanceled(t *testing.T) {
	// authEnv passes the helper env on to the child. t.Setenv also rules out
	// t.Parallel, so TestResticSleeper never sees the env during another test.
	r := Restic{Bin: os.Args[0]}
	t.Setenv(resticHelperEnv, "1")

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(200 * time.Millisecond) // let the child start and block
		cancel()
	}()

	// -test.run limits the child to the sleeper and "--" ends the go test flags.
	// "restore" only feeds subcommand() for the error text; with no sink in ctx,
	// run() takes the buffered path.
	_, err := r.run(ctx, []string{"-test.run=^TestResticSleeper$", "--", "restore"}, Mode{})
	if err == nil {
		t.Fatal("run() must return an error when its context is cancelled mid-run")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("a cancelled run must unwrap to context.Canceled, got %v", err)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a plain cancel must not also look like a deadline, got %v", err)
	}
}

// TestRunKeepsDeadlineExceededDistinct checks that a deadline such as the 48h
// restore cap stays context.DeadlineExceeded. A restore that ran past its cap
// has failed; it was not cancelled.
func TestRunKeepsDeadlineExceededDistinct(t *testing.T) {
	r := Restic{Bin: os.Args[0]}
	t.Setenv(resticHelperEnv, "1")

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	_, err := r.run(ctx, []string{"-test.run=^TestResticSleeper$", "--", "restore"}, Mode{})
	if err == nil {
		t.Fatal("run() must return an error when its context deadline is exceeded")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a deadline-exceeded run must unwrap to context.DeadlineExceeded, got %v", err)
	}
	if errors.Is(err, context.Canceled) {
		t.Fatalf("a deadline must NOT be recorded as a user cancel, got %v", err)
	}
}

// resticTalkerEnv makes the child write the line restic writes when it is
// stopped mid-walk, then block ("sleep") or exit 1 ("fail").
const resticTalkerEnv = "BOMBVAULT_RESTIC_TALKER"

const talkerLine = "error walking snapshot: walking tree c2b4: context canceled"

// TestResticTalker is a helper, not a test.
func TestResticTalker(t *testing.T) {
	switch os.Getenv(resticTalkerEnv) {
	case "sleep":
		fmt.Fprintln(os.Stderr, talkerLine)
		time.Sleep(30 * time.Second)
	case "fail":
		fmt.Fprintln(os.Stderr, talkerLine)
		os.Exit(1)
	case "norepo":
		fmt.Fprintln(os.Stderr, noRepoLine)
		fmt.Fprintln(os.Stderr, "Is there a repository at the following location?")
		fmt.Fprintln(os.Stderr, "/host/user/user/bombvault/vms")
		os.Exit(10)
	case "wrongkey":
		fmt.Fprintln(os.Stderr, wrongKeyLine)
		os.Exit(12)
	case "locked":
		fmt.Fprintln(os.Stderr, "unable to create lock in backend: repository is already locked exclusively by PID 4711 on tower by root (UID 0, GID 0)")
		fmt.Fprintln(os.Stderr, "lock was created at 2026-12-09 03:00:12 (2m4s ago)")
		fmt.Fprintln(os.Stderr, "the `unlock` command can be used to remove stale locks")
		os.Exit(11)
	case "lockdenied":
		fmt.Fprintln(os.Stderr, "Fatal: unable to create lock in backend: open /repo/locks/1a2b: permission denied")
		os.Exit(1)
	case "nobucket":
		fmt.Fprintln(os.Stderr, bucketMissingLine)
		time.Sleep(30 * time.Second)
	case "serverdown":
		fmt.Fprintln(os.Stderr, serverDownLine)
		time.Sleep(3 * time.Second)
		os.Exit(1)
	case "signinrefused":
		fmt.Fprintln(os.Stderr, signInRefusedLine)
		fmt.Fprintln(os.Stderr, "Fatal: create repository at rclone:jottacloud:bv/container failed: error talking HTTP to rclone: exit status 1")
		os.Exit(1)
	}
}

// signInRefusedLine is what rclone prints through restic when the provider
// refuses the remote's refresh token.
const signInRefusedLine = `rclone: 2026/11/29 03:15:55 CRITICAL: Failed to create file system for "jottacloud:bv/container": couldn't get customer info: Get "https://api.jottacloud.com/account/v1/customer": couldn't fetch token: invalid_grant: maybe token expired? - try refreshing with "rclone config reconnect jottacloud:"`

func TestARefusedCloudSignInIsToldApartFromOtherFailures(t *testing.T) {
	r := Restic{Bin: os.Args[0]}
	for talker, refused := range map[string]bool{"signinrefused": true, "fail": false, "serverdown": false} {
		t.Run(talker, func(t *testing.T) {
			t.Setenv(resticTalkerEnv, talker)
			_, err := r.run(context.Background(), []string{"-test.run=^TestResticTalker$", "--", "init"}, Mode{})
			if err == nil {
				t.Fatal("a failing run must return an error")
			}
			if got := errors.Is(err, ErrSignInRefused); got != refused {
				t.Fatalf("errors.Is(%v, ErrSignInRefused) = %v, want %v", err, got, refused)
			}
		})
	}
}

const noRepoLine = "Fatal: repository does not exist: unable to open config file: stat /host/user/user/bombvault/vms/config: no such file or directory"

const wrongKeyLine = "Fatal: wrong password or no key found"

// A section that was never backed up has no repository, and every page load
// asks it for its config.
func TestMissingRepositoryKeepsResticsStderrOutOfTheLog(t *testing.T) {
	r := Restic{Bin: os.Args[0]}
	t.Setenv(resticTalkerEnv, "norepo")

	var err error
	out := capturedLog(func() {
		_, err = r.run(context.Background(), []string{"-test.run=^TestResticTalker$", "--", "cat", "config"}, Mode{})
	})
	if !errors.Is(err, ErrRepositoryNotExist) {
		t.Fatalf("want ErrRepositoryNotExist, got %v", err)
	}
	if !strings.Contains(err.Error(), "repository does not exist") {
		t.Fatalf("the error must still name the cause, got %q", err)
	}
	if out != "" {
		t.Fatalf("a missing repository put restic's stderr into the log:\n%s", out)
	}
}

func TestWrongPasswordStillLogsResticsStderr(t *testing.T) {
	r := Restic{Bin: os.Args[0]}
	t.Setenv(resticTalkerEnv, "wrongkey")

	var err error
	out := capturedLog(func() {
		_, err = r.run(context.Background(), []string{"-test.run=^TestResticTalker$", "--", "cat", "config"}, Mode{})
	})
	if err == nil || errors.Is(err, ErrRepositoryNotExist) {
		t.Fatalf("a wrong password is a failure of its own, got %v", err)
	}
	if !strings.Contains(out, wrongKeyLine) {
		t.Fatalf("a wrong password must log restic's stderr, got:\n%s", out)
	}
}

func capturedLog(fn func()) string {
	var buf bytes.Buffer
	prev, flags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	defer func() { log.SetOutput(prev); log.SetFlags(flags) }()
	fn()
	return buf.String()
}

// What restic writes on its way out of a run that BombVault stopped describes
// the stop, and the caller already logs that.
func TestStoppedRunKeepsResticsStderrOutOfTheLog(t *testing.T) {
	r := Restic{Bin: os.Args[0]}
	t.Setenv(resticTalkerEnv, "sleep")

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var err error
	out := capturedLog(func() {
		_, err = r.run(ctx, []string{"-test.run=^TestResticTalker$", "--", "stats"}, Mode{})
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want the deadline back, got %v", err)
	}
	if strings.Contains(out, talkerLine) {
		t.Fatalf("a stopped run put restic's stderr into the log:\n%s", out)
	}
}

func TestFailedRunLogsResticsStderr(t *testing.T) {
	r := Restic{Bin: os.Args[0]}
	t.Setenv(resticTalkerEnv, "fail")

	var err error
	out := capturedLog(func() {
		_, err = r.run(context.Background(), []string{"-test.run=^TestResticTalker$", "--", "stats"}, Mode{})
	})
	if err == nil {
		t.Fatal("a failing run must return an error")
	}
	if !strings.Contains(out, talkerLine) {
		t.Fatalf("a failed run must log restic's stderr, got:\n%s", out)
	}
}

const (
	bucketMissingLine = "Stat(<config/>) returned error, retrying after 1.46s: Stat: The specified bucket does not exist"
	serverDownLine    = "Stat(<config/>) returned error, retrying after 1.46s: dial tcp 192.0.2.1:9000: connect: connection refused"
)

// restic retries a missing bucket like a server that is down, for 15 minutes on
// each call, and a copy makes four calls before it says anything.
func TestMissingBucketStopsResticAtTheServersAnswer(t *testing.T) {
	r := Restic{Bin: os.Args[0]}
	t.Setenv(resticTalkerEnv, "nobucket")

	start := time.Now()
	_, err := r.run(context.Background(), []string{"-test.run=^TestResticTalker$", "--", "cat", "config"}, Mode{})
	if !errors.Is(err, ErrBucketMissing) {
		t.Fatalf("want ErrBucketMissing, got %v", err)
	}
	if took := time.Since(start); took > 15*time.Second {
		t.Fatalf("restic ran for %s after the server said the bucket is missing", took)
	}
}

func TestMissingBucketStopsARunWithProgress(t *testing.T) {
	r := Restic{Bin: os.Args[0]}
	t.Setenv(resticTalkerEnv, "nobucket")

	ctx := progress.WithSink(context.Background(), func(float64) {})
	_, err := r.run(ctx, []string{"-test.run=^TestResticTalker$", "--", "snapshots"}, Mode{})
	if !errors.Is(err, ErrBucketMissing) {
		t.Fatalf("want ErrBucketMissing, got %v", err)
	}
}

func TestAServerThatIsDownLeavesResticRetrying(t *testing.T) {
	r := Restic{Bin: os.Args[0]}
	t.Setenv(resticTalkerEnv, "serverdown")

	start := time.Now()
	_, err := r.run(context.Background(), []string{"-test.run=^TestResticTalker$", "--", "cat", "config"}, Mode{})
	if err == nil || errors.Is(err, ErrBucketMissing) {
		t.Fatalf("a server that is down is no missing bucket, got %v", err)
	}
	if took := time.Since(start); took < 2*time.Second {
		t.Fatalf("restic was stopped after %s, while it was waiting for the server", took)
	}
}

func TestAFileNamedLikeTheAnswerDoesNotStopABackup(t *testing.T) {
	stopped := false
	w := stderrWatch{stop: func() error { stopped = true; return nil }}
	if _, err := w.Write([]byte("error: open /data/the specified bucket does not exist: permission denied\n")); err != nil {
		t.Fatal(err)
	}
	if stopped {
		t.Fatal("a line about a file stopped the run")
	}
}

// perFileErrors is the stderr of a restore that cannot set the owner of any
// file it writes, n lines of it.
func perFileErrors(n int) []byte {
	var b bytes.Buffer
	for i := range n {
		fmt.Fprintf(&b, "ignoring error for /mnt/user/appdata/app/file%07d: lchown: operation not permitted\n", i)
	}
	return b.Bytes()
}

func TestAStderrFullOfPerFileErrorsDoesNotHoldResticUp(t *testing.T) {
	w := stderrWatch{stop: func() error { return nil }}
	out := perFileErrors(250_000)
	start := time.Now()
	for chunk := range slices.Chunk(out, 32<<10) {
		if _, err := w.Write(chunk); err != nil {
			t.Fatal(err)
		}
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("taking %d MB of stderr took %s", len(out)>>20, took)
	}
	if kept := len(w.String()); kept > 2*subprocessStderrCap+1 {
		t.Fatalf("%d bytes of stderr kept, want at most both ends", kept)
	}
}

func TestTheBucketAnswerIsSeenWhenItArrivesInPieces(t *testing.T) {
	stopped := false
	w := stderrWatch{stop: func() error { stopped = true; return nil }}
	line := []byte(bucketMissingLine + "\n")
	for _, part := range [][]byte{perFileErrors(3), line[:20], line[20:]} {
		if _, err := w.Write(part); err != nil {
			t.Fatal(err)
		}
	}
	if !stopped || !w.bucketMissing {
		t.Fatal("the missing bucket went unnoticed")
	}
}

// jsonPermErrors is the --json stderr of a restore that cannot set the owner
// of n files, with a long path, as restic writes it to /mnt/user.
func jsonPermErrors(from, n int) string {
	var b strings.Builder
	for i := from; i < from+n; i++ {
		fmt.Fprintf(&b, `{"message_type":"error","error":{"message":"Lchown: lchown /host/user/restore/appdata/app/data/file%07d.bin: operation not permitted"},"during":"restore","item":"/appdata/app/data/file%07d.bin"}`+"\n", i, i)
	}
	return b.String()
}

func restoreThroughWatch(t *testing.T, stderr string) error {
	t.Helper()
	w := stderrWatch{stop: func() error { return nil }}
	for chunk := range slices.Chunk([]byte(stderr), 4<<10) {
		if _, err := w.Write(chunk); err != nil {
			t.Fatal(err)
		}
	}
	return stderrError([]string{"-r", "/repo", "restore", "--target", "/t", "--", "abc:/p"}, w.String())
}

func TestAnOwnershipOnlyRestoreTooLongToKeepStaysMetadataOnly(t *testing.T) {
	err := restoreThroughWatch(t, jsonPermErrors(0, 20200)+"Fatal: There were 20200 errors\n")
	if !errors.Is(err, ErrRestoreMetadataOnly) {
		t.Fatalf("a restore with only ownership errors failed: %v", err)
	}
}

func TestARealErrorAmongDroppedOwnershipLinesFailsTheRestore(t *testing.T) {
	noSpace := `{"message_type":"error","error":{"message":"open /host/user/restore/big.bin: no space left on device"},"during":"restore","item":"/big.bin"}` + "\n"
	err := restoreThroughWatch(t, jsonPermErrors(0, 10000)+noSpace+jsonPermErrors(10000, 10200)+"Fatal: There were 20201 errors\n")
	if err == nil || errors.Is(err, ErrRestoreMetadataOnly) {
		t.Fatalf("a full disk in the middle of the output was taken for ownership errors: %v", err)
	}
}

func TestResticsExitCodeNamesALockedRepositoryAndAWrongPassword(t *testing.T) {
	r := Restic{Bin: os.Args[0]}
	args := []string{"-test.run=^TestResticTalker$", "--", "snapshots"}
	counted := progress.WithCountSink(context.Background(), func(progress.CountProgress) {})
	for talker, want := range map[string]error{"locked": ErrRepoLocked, "wrongkey": ErrWrongPassword} {
		t.Setenv(resticTalkerEnv, talker)
		if _, err := r.run(context.Background(), args, Mode{}); !errors.Is(err, want) {
			t.Errorf("%s: run = %v, want %v", talker, err, want)
		}
		if err := r.runCounted(counted, args, Mode{}); !errors.Is(err, want) {
			t.Errorf("%s: runCounted = %v, want %v", talker, err, want)
		}
	}
}

func TestALockThatCannotBeWrittenIsNoLockConflict(t *testing.T) {
	r := Restic{Bin: os.Args[0]}
	t.Setenv(resticTalkerEnv, "lockdenied")
	_, err := r.run(context.Background(), []string{"-test.run=^TestResticTalker$", "--", "snapshots"}, Mode{})
	if err == nil || errors.Is(err, ErrRepoLocked) {
		t.Fatalf("a lock file restic may not write is a failure of its own, got %v", err)
	}
}
