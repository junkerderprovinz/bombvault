package restic

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// fakeCallsEnv names the file the fake restic appends each argv to.
const fakeCallsEnv = "BOMBVAULT_FAKE_RESTIC_CALLS"

// fakeFSSnapshotBackup is restic failing to take a shadow copy whenever it is
// asked for one, and doing whatever mode says otherwise.
func fakeFSSnapshotBackup(mode string) {
	args := os.Args[1:]
	if f, err := os.OpenFile(os.Getenv(fakeCallsEnv), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil { //nolint:gosec // G703: a file the test named
		_, _ = fmt.Fprintln(f, strings.Join(args, " "))
		_ = f.Close()
	}
	switch {
	case mode == "vss-volume":
		fmt.Println(`{"message_type":"summary","snapshot_id":"5e1f","files_new":2}`)
		fmt.Fprintln(os.Stderr, `{"message_type":"error","error":{"message":"failed to create snapshot for [C:\]: VSS error: async operation pending (0x8004230c)"},"during":"scan","item":"C:\\"}`)
		os.Exit(3)
	case mode != "locked" && slices.Contains(args, "--use-fs-snapshot"):
		fmt.Fprintln(os.Stderr, `error: failed to create snapshot for [C:\]: VSS error: async operation pending (0x8004230c)`)
		os.Exit(1)
	case mode == "vss-fails":
		fmt.Println(`{"message_type":"summary","snapshot_id":"5e1f","files_new":2}`)
		os.Exit(0)
	default:
		fmt.Fprintln(os.Stderr, "Fatal: unable to create lock in backend: repository is already locked")
		os.Exit(1)
	}
}

func fakeBackupCalls(t *testing.T, mode string) func() []string {
	t.Helper()
	calls := filepath.Join(t.TempDir(), "calls")
	t.Setenv(fakeResticEnv, mode)
	t.Setenv(fakeCallsEnv, calls)
	return func() []string {
		data, err := os.ReadFile(calls) //nolint:gosec // G304: a file of the test
		if err != nil {
			t.Fatal(err)
		}
		return strings.Split(strings.TrimSpace(string(data)), "\n")
	}
}

func onWindowsHost(t *testing.T, on bool) {
	previous := windowsHost
	windowsHost = on
	t.Cleanup(func() { windowsHost = previous })
}

func TestAFailedShadowCopyIsRetriedOnceWithoutIt(t *testing.T) {
	onWindowsHost(t, true)
	calls := fakeBackupCalls(t, "vss-fails")
	r := Restic{Bin: os.Args[0]}

	sum, err := r.Backup(context.Background(), "/repo", []string{"/C/Users/x"}, nil, Mode{FSSnapshot: true, ExcludeCloudFiles: true})

	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	if sum.SnapshotID != "5e1f" {
		t.Errorf("snapshot = %q, want the one of the second run", sum.SnapshotID)
	}
	if !strings.Contains(sum.Warning, "without a shadow copy") || !strings.Contains(sum.Warning, "VSS error") {
		t.Errorf("warning = %q, want it to name the missing shadow copy and restic's reason", sum.Warning)
	}
	got := calls()
	if len(got) != 2 || !strings.Contains(got[0], "--use-fs-snapshot") || strings.Contains(got[1], "--use-fs-snapshot") {
		t.Fatalf("runs = %q, want one with the shadow copy and one without", got)
	}
	if !strings.Contains(got[1], "--exclude-cloud-files") {
		t.Errorf("the retry %q lost --exclude-cloud-files", got[1])
	}
}

func TestAVolumeReadWithoutItsShadowCopyWarns(t *testing.T) {
	onWindowsHost(t, true)
	calls := fakeBackupCalls(t, "vss-volume")
	r := Restic{Bin: os.Args[0]}

	sum, err := r.Backup(context.Background(), "/repo", []string{"/C/Users/x"}, nil, Mode{FSSnapshot: true})

	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	if !strings.Contains(sum.Warning, "without a shadow copy") {
		t.Errorf("warning = %q, want it to name the missing shadow copy", sum.Warning)
	}
	if n := len(calls()); n != 1 {
		t.Errorf("restic ran %d times, want 1 since the snapshot exists", n)
	}
}

func TestARetryThatFailsToo(t *testing.T) {
	onWindowsHost(t, true)
	calls := fakeBackupCalls(t, "vss-then-locked")
	r := Restic{Bin: os.Args[0]}

	_, err := r.Backup(context.Background(), "/repo", []string{"/C/Users/x"}, nil, Mode{FSSnapshot: true, ExcludeCloudFiles: true})

	if err == nil || !strings.Contains(err.Error(), "already locked") {
		t.Fatalf("err = %v, want the reason of the retry", err)
	}
	if n := len(calls()); n != 2 {
		t.Errorf("restic ran %d times, want 2", n)
	}
}

func TestAFailureUnrelatedToTheShadowCopyIsNotRetried(t *testing.T) {
	onWindowsHost(t, true)
	calls := fakeBackupCalls(t, "locked")
	r := Restic{Bin: os.Args[0]}

	_, err := r.Backup(context.Background(), "/repo", []string{"/C/Users/x"}, nil, Mode{FSSnapshot: true, ExcludeCloudFiles: true})

	if err == nil || errors.Is(err, ErrFSSnapshot) {
		t.Fatalf("err = %v, want a plain failure", err)
	}
	if n := len(calls()); n != 1 {
		t.Errorf("restic ran %d times, want 1", n)
	}
}

func TestWindowsBackupFlags(t *testing.T) {
	both := Mode{FSSnapshot: true, ExcludeCloudFiles: true}
	for _, tc := range []struct {
		windows bool
		m       Mode
		want    []string
	}{
		{false, both, nil},
		{true, Mode{}, nil},
		{true, Mode{ExcludeCloudFiles: true}, []string{"--exclude-cloud-files"}},
		{true, Mode{FSSnapshot: true}, []string{"--use-fs-snapshot"}},
		{true, both, []string{"--exclude-cloud-files", "--use-fs-snapshot"}},
	} {
		onWindowsHost(t, tc.windows)
		args := BackupArgs("/repo", []string{"/C/Users/x"}, nil, tc.m, "*.tmp")
		sep := slices.Index(args, "--")
		var got []string
		for _, a := range args[slices.Index(args, "backup"):sep] {
			if a == "--exclude-cloud-files" || a == "--use-fs-snapshot" {
				got = append(got, a)
			}
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("windows %v, %+v: flags %q, want %q", tc.windows, tc.m, got, tc.want)
		}
		if args[len(args)-1] != "/C/Users/x" {
			t.Errorf("the path %q is no longer the last argument", args)
		}
	}
}

func TestTheBundledResticLiesBesideTheProgram(t *testing.T) {
	bin, err := BundledBin()
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(bin) {
		t.Errorf("BundledBin() = %q, want an absolute path", bin)
	}
	exe, _ := os.Executable()
	if filepath.Dir(bin) != filepath.Dir(exe) {
		t.Errorf("BundledBin() = %q, want it beside %q", bin, exe)
	}
	want := "restic"
	if runtime.GOOS == "windows" {
		want = "restic.exe"
	}
	if filepath.Base(bin) != want {
		t.Errorf("BundledBin() = %q, want %s", bin, want)
	}
}
