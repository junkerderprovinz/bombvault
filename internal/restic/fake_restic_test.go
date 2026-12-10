package restic

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/progress"
)

// fakeResticEnv turns a child copy of the test binary into a restic stand-in
// whatever arguments it gets, which a test needs for a command whose argv a
// builder makes.
const fakeResticEnv = "BOMBVAULT_FAKE_RESTIC"

// unreadableLines are what restic --json writes for two files it could not
// read: one error object each, then a plain warning.
const unreadableLines = `{"message_type":"error","error":{"message":"open /data/private/key.pem: permission denied"},"during":"archival","item":"/data/private/key.pem"}
{"message_type":"error","error":{"message":"open /data/private/db.sqlite: permission denied"},"during":"archival","item":"/data/private/db.sqlite"}`

func TestMain(m *testing.M) {
	switch os.Getenv(fakeResticEnv) {
	case "sleep":
		time.Sleep(30 * time.Second)
		os.Exit(1)
	case "snapshots-unreadable":
		// What restic 0.20 does with a snapshots folder it cannot read.
		fmt.Fprintln(os.Stderr, "open /repo/snapshots: permission denied")
		os.Exit(1)
	case "snapshot-damaged":
		// What restic 0.20 does when one snapshot file fails to decrypt.
		if slices.Contains(os.Args, "--json") {
			fmt.Fprintln(os.Stderr, `{"message_type":"exit_error","code":1,"message":"failed to load snapshot c54c84f7: LoadRaw(\u003csnapshot/c54c84f7cf\u003e): invalid data returned"}`)
		} else {
			fmt.Fprintln(os.Stderr, `failed to load snapshot c54c84f7: LoadRaw(<snapshot/c54c84f7cf>): invalid data returned`)
		}
		os.Exit(1)
	case "restore-unwritten", "restore-owner-only":
		fakeRestoreAnswer(os.Getenv(fakeResticEnv))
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
