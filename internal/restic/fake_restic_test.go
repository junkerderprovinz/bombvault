package restic

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/progress"
)

// fakeResticEnv turns a child copy of the test binary into a restic stand-in
// whatever arguments it gets, which a test needs for a command whose argv a
// builder makes.
const fakeResticEnv = "BOMBVAULT_FAKE_RESTIC"

// fakePIDFileEnv names the file a sleeping stand-in writes its process id to.
const fakePIDFileEnv = "BOMBVAULT_FAKE_PIDFILE"

// unreadableLines are what restic --json writes for two files it could not
// read: one error object each, then a plain warning.
const unreadableLines = `{"message_type":"error","error":{"message":"open /data/private/key.pem: permission denied"},"during":"archival","item":"/data/private/key.pem"}
{"message_type":"error","error":{"message":"open /data/private/db.sqlite: permission denied"},"during":"archival","item":"/data/private/db.sqlite"}`

func TestMain(m *testing.M) {
	switch os.Getenv(fakeResticEnv) {
	case "sleep":
		if p := os.Getenv(fakePIDFileEnv); p != "" {
			_ = os.WriteFile(p, []byte(strconv.Itoa(os.Getpid())), 0o600) //nolint:gosec // G703: the file the test named
		}
		time.Sleep(30 * time.Second)
		os.Exit(1)
	case "backup-swaps-repo", "backup-drops-repo", "backup-summary":
		// A drive pulled during the backup leaves its mount point behind as an
		// empty folder on Linux, and restic writes on into that. On Windows
		// the drive letter and every folder on it go.
		repo := os.Args[slices.Index(os.Args, "-r")+1]
		switch os.Getenv(fakeResticEnv) {
		case "backup-swaps-repo":
			if os.Rename(repo, repo+".pulled") != nil || os.Mkdir(repo, 0o700) != nil { //nolint:gosec // G703: the test's own repository
				os.Exit(2)
			}
		case "backup-drops-repo":
			if os.Rename(repo, repo+".pulled") != nil { //nolint:gosec // G703: the test's own repository
				os.Exit(2)
			}
		}
		fmt.Println(`{"message_type":"summary","snapshot_id":"5e1f","files_new":1}`)
		os.Exit(0)
	case "start-sleeper":
		// A BombVault that starts restic and is killed while it runs.
		m := Mode{Env: []string{fakeResticEnv + "=sleep"}}
		_, _ = Restic{Bin: os.Args[0]}.run(context.Background(), []string{"-r", "/repo", "snapshots"}, m)
		os.Exit(1)
	case "snapshots-unreadable":
		// What restic 0.20 does with a snapshots folder it cannot read.
		fmt.Fprintln(os.Stderr, "open /repo/snapshots: permission denied")
		os.Exit(1)
	case "snapshots-windows":
		fmt.Println(`[{"id":"aa11","time":"2026-11-05T07:16:14Z","paths":["C:\\Users\\x\\src","\\\\nas\\share"]}]`)
		os.Exit(0)
	case "preview-deleted":
		fmt.Println(`{"message_type":"verbose_status","action":"deleted","item":"C:\\x\\old.txt","size":0}`)
		os.Exit(0)
	case "snapshot-damaged":
		// What restic 0.20 does when one snapshot file fails to decrypt.
		if slices.Contains(os.Args, "--json") {
			fmt.Fprintln(os.Stderr, `{"message_type":"exit_error","code":1,"message":"failed to load snapshot c54c84f7: LoadRaw(\u003csnapshot/c54c84f7cf\u003e): invalid data returned"}`)
		} else {
			fmt.Fprintln(os.Stderr, `failed to load snapshot c54c84f7: LoadRaw(<snapshot/c54c84f7cf>): invalid data returned`)
		}
		os.Exit(1)
	case "pack-missing":
		fmt.Fprintln(os.Stderr, "pack "+strings.Repeat("a", 64)+": does not exist")
		fmt.Fprintln(os.Stderr, "Fatal: repository contains errors")
		os.Exit(1)
	case "restore-unwritten", "restore-owner-only":
		fakeRestoreAnswer(os.Getenv(fakeResticEnv))
	case "vss-fails", "vss-then-locked", "vss-volume", "locked":
		fakeFSSnapshotBackup(os.Getenv(fakeResticEnv))
	case "forget-removes":
		// What restic 0.20 prints for forget --json when it removed two snapshots.
		fmt.Println(`[{"tags":null,"host":"","paths":null,"keep":[{"id":"cc33"}],"remove":[{"id":"aa11"},{"id":"bb22"}],"reasons":[]}]`)
		os.Exit(0)
	case "forget-keeps":
		fmt.Println(`[{"tags":null,"host":"","paths":null,"keep":[{"id":"cc33"}],"remove":null,"reasons":[]}]`)
		os.Exit(0)
	case "exit3":
		fmt.Println(`{"message_type":"summary","snapshot_id":"5e1f","files_new":2}`)
		fmt.Fprintln(os.Stderr, unreadableLines)
		fmt.Fprintln(os.Stderr, "Warning: at least one source file could not be read")
		os.Exit(3)
	case "calls":
		if f, err := os.OpenFile(os.Getenv(fakeCallsEnv), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil { //nolint:gosec // G703: a file the test named
			_, _ = fmt.Fprintln(f, strings.Join(os.Args[1:], " "))
			_ = f.Close()
		}
		fmt.Println("[]")
		os.Exit(0)
	case "scan-errors":
		// restic 0.20.0 on Windows passes over a name that ends in a dot or a
		// space with an error line while scanning, and still exits 0.
		fmt.Println(`{"message_type":"summary","snapshot_id":"5e1f","files_new":2}`)
		fmt.Fprintln(os.Stderr, `{"message_type":"error","error":{"message":"GetFileAttributesEx \\\\?\\C:\\src\\ends with a dot: The system cannot find the file specified."},"during":"scan","item":"C:\\src\\ends with a dot."}`)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// fakeRestoreAnswer is restic 0.19.1 on a target that refuses chown: the restore
// fails on metadata errors alone. Its dry run then says whether the files arrived.
func fakeRestoreAnswer(mode string) {
	if !slices.Contains(os.Args, "--dry-run") {
		fmt.Fprintln(os.Stderr, `{"message_type":"error","error":{"message":"lchown /t/a.txt: operation not permitted"},"during":"restore","item":"/a.txt"}`)
		fmt.Fprintln(os.Stderr, `{"message_type":"exit_error","code":1,"message":"Fatal: There were 1 errors"}`)
		os.Exit(1)
	}
	if mode == "restore-unwritten" {
		fmt.Println(`{"message_type":"verbose_status","action":"updated","item":"/a.txt","size":4}`)
	} else {
		fmt.Println(`{"message_type":"verbose_status","action":"unchanged","item":"/a.txt","size":4}`)
	}
	// A directory that is there and a link that is there read "restored" in every
	// dry run.
	fmt.Println(`{"message_type":"verbose_status","action":"restored","item":"/","size":0}`)
	os.Exit(0)
}

func TestARestoreThatOnlyReportsOwnershipErrorsAndWroteNothingFails(t *testing.T) {
	r := Restic{Bin: os.Args[0]}
	t.Setenv(fakeResticEnv, "restore-unwritten")

	err := r.RestoreInclude(context.Background(), "/repo", "aa11", "/a.txt", t.TempDir(), Mode{})

	if errors.Is(err, ErrRestoreMetadataOnly) {
		t.Fatalf("err = %v, which reads as all data present", err)
	}
	if err == nil || !strings.HasPrefix(err.Error(), ReasonFilesNotWritten+": 1 ") {
		t.Fatalf("err = %v, want it to say one file did not arrive", err)
	}
}

func TestARestoreWhereOnlyOwnershipIsRefusedStaysAWarning(t *testing.T) {
	r := Restic{Bin: os.Args[0]}
	t.Setenv(fakeResticEnv, "restore-owner-only")

	err := r.RestoreInclude(context.Background(), "/repo", "aa11", "/a.txt", t.TempDir(), Mode{})

	if !errors.Is(err, ErrRestoreMetadataOnly) {
		t.Fatalf("err = %v, want the metadata-only warning", err)
	}
}

func TestTheCheckOfARestoreIntoAViewRunsInsideTheView(t *testing.T) {
	root := t.TempDir()
	written := filepath.Join(root, "volumes", "pgdata")
	if err := os.MkdirAll(written, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(written, "a.txt"), []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	var inView [][]string
	previous := chrootInto
	chrootInto = func(cmd *exec.Cmd, dir string) {
		if dir == root {
			inView = append(inView, cmd.Args)
		}
	}
	t.Cleanup(func() { chrootInto = previous })
	r := Restic{Bin: os.Args[0]}
	t.Setenv(fakeResticEnv, "restore-owner-only")

	err := r.RestoreInclude(context.Background(), "/repo", "aa11", "/a.txt", "/volumes/pgdata", Mode{Root: root})

	if !errors.Is(err, ErrRestoreMetadataOnly) {
		t.Fatalf("err = %v, want the metadata-only warning for a file that arrived in the view", err)
	}
	if !slices.ContainsFunc(inView, func(args []string) bool { return slices.Contains(args, "--dry-run") }) {
		t.Fatalf("commands run in the view: %q; the check has to see the target the restore wrote", inView)
	}
}

func TestACancelledCopyUnwrapsToContextCanceled(t *testing.T) {
	r := Restic{Bin: os.Args[0]}
	t.Setenv(fakeResticEnv, "sleep")

	for _, withSink := range []bool{false, true} {
		ctx, cancel := context.WithCancel(context.Background())
		if withSink {
			ctx = progress.WithCopySink(ctx, func(progress.CopyProgress) {})
		}
		time.AfterFunc(200*time.Millisecond, cancel)
		err := r.Copy(ctx, "/dest", "/src", nil, Limits{}, Mode{})
		cancel()
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("sink=%v: a cancelled copy returned %v, want context.Canceled", withSink, err)
		}
	}
}

func TestASnapshotListingThatFailedIsAnError(t *testing.T) {
	r := Restic{Bin: os.Args[0]}
	t.Setenv(fakeResticEnv, "snapshots-unreadable")
	for _, ctx := range []context.Context{context.Background(), progress.WithSink(context.Background(), func(float64) {})} {
		snaps, err := r.Snapshots(ctx, "/repo", Mode{})
		if err == nil || !strings.Contains(err.Error(), "permission denied") {
			t.Fatalf("listing = %v, %v, want the error restic printed", snaps, err)
		}
		if _, err := r.SnapshotsMeta(ctx, "/repo", Mode{}); err == nil {
			t.Fatal("the listing with counters reads a failure as no backups")
		}
	}
}

func TestADamagedSnapshotFailsTheListingAndNamesTheSnapshot(t *testing.T) {
	r := Restic{Bin: os.Args[0]}
	t.Setenv(fakeResticEnv, "snapshot-damaged")
	_, listErr := r.Snapshots(context.Background(), "/repo", Mode{})
	copyErr := r.Copy(context.Background(), "/dest", "/src", nil, Limits{}, Mode{})
	for name, err := range map[string]error{"snapshots --json": listErr, "copy": copyErr} {
		if !errors.Is(err, ErrSnapshotDamaged) {
			t.Fatalf("%s: err = %v, want ErrSnapshotDamaged", name, err)
		}
		damaged, ok := errors.AsType[*SnapshotDamagedError](err)
		if !ok || damaged.ID != "c54c84f7" {
			t.Fatalf("%s: err = %#v, want the damaged snapshot c54c84f7", name, err)
		}
	}
}

func TestACheckWhoseDriveWasPulledFindsNoDamage(t *testing.T) {
	r := Restic{Bin: os.Args[0]}
	t.Setenv(fakeResticEnv, "pack-missing")
	repo := t.TempDir()
	config := filepath.Join(repo, "config")
	if err := os.WriteFile(config, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := r.CheckData(context.Background(), repo, Sample{Percent: 5}, Mode{}); !errors.Is(err, ErrRepoDamaged) {
		t.Fatalf("err = %v, want ErrRepoDamaged", err)
	}
	if err := os.Remove(config); err != nil {
		t.Fatal(err)
	}
	for name, err := range map[string]error{
		"check":           r.Check(context.Background(), repo, Mode{}),
		"check with data": r.CheckData(context.Background(), repo, Sample{Percent: 5}, Mode{}),
	} {
		if err == nil || errors.Is(err, ErrRepoDamaged) || !strings.Contains(err.Error(), "the storage location went away") {
			t.Errorf("%s: err = %v, want the storage location gone", name, err)
		}
	}
}

func TestABackupThatPassedOverFilesWhileScanningSaysWhich(t *testing.T) {
	r := Restic{Bin: os.Args[0]}
	t.Setenv(fakeResticEnv, "scan-errors")
	for _, ctx := range []context.Context{context.Background(), progress.WithSink(context.Background(), func(float64) {})} {
		sum, err := r.Backup(ctx, "/repo", []string{"/src"}, nil, Mode{})
		if err != nil {
			t.Fatalf("a backup that exited 0 failed: %v", err)
		}
		if sum.SnapshotID != "5e1f" || !strings.Contains(sum.Unreadable, `ends with a dot`) {
			t.Fatalf("summary = %+v, want the snapshot and the file restic passed over", sum)
		}
	}
}

func TestABackupThatSkippedUnreadableFilesSaysWhich(t *testing.T) {
	r := Restic{Bin: os.Args[0]}
	t.Setenv(fakeResticEnv, "exit3")

	sum, err := r.Backup(context.Background(), "/repo", []string{"/data"}, nil, Mode{})
	if err != nil {
		t.Fatalf("an exit-3 backup with a snapshot failed: %v", err)
	}
	if sum.SnapshotID != "5e1f" || !strings.Contains(sum.Unreadable, "/data/private/key.pem") || !strings.Contains(sum.Unreadable, "/data/private/db.sqlite") {
		t.Fatalf("summary = %+v, want the snapshot and the files restic could not read", sum)
	}
}

func TestForgetPolicyCountsTheSnapshotsItRemoved(t *testing.T) {
	r := Restic{Bin: os.Args[0]}
	for answer, want := range map[string]int{"forget-removes": 2, "forget-keeps": 0} {
		t.Setenv(fakeResticEnv, answer)
		removed, err := r.ForgetPolicy(context.Background(), "/repo", RetentionPolicy{KeepLast: 1}, Mode{Encrypted: true}, []string{"container:a"}, false)
		if err != nil || removed != want {
			t.Errorf("%s: ForgetPolicy = %d, %v; want %d", answer, removed, err, want)
		}
	}
}
