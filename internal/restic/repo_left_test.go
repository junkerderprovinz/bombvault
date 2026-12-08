package restic

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestABackupWhoseRepositoryLeftDuringTheRunFails(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "repo")
	if err := os.Mkdir(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := Restic{Bin: os.Args[0]}
	src := []string{t.TempDir()}

	t.Setenv(fakeResticEnv, "backup-summary")
	if _, err := r.Backup(context.Background(), repo, src, nil, Mode{}); err != nil {
		t.Fatalf("a backup into a repository that stayed put: %v", err)
	}

	t.Setenv(fakeResticEnv, "backup-swaps-repo")
	_, err := r.Backup(context.Background(), repo, src, nil, Mode{})
	if !errors.Is(err, ErrRepoLeft) {
		t.Fatalf("Backup = %v, want ErrRepoLeft", err)
	}
	if !strings.HasSuffix(err.Error(), ": "+repo) {
		t.Errorf("the failure %q does not name the folder the data may be in", err)
	}
}

func TestABackupWhoseRepositoryFolderWentAwaySaysOnlyThat(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "repo")
	if err := os.Mkdir(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeResticEnv, "backup-drops-repo")
	_, err := Restic{Bin: os.Args[0]}.Backup(context.Background(), repo, []string{t.TempDir()}, nil, Mode{})
	if !errors.Is(err, ErrRepoLeft) || err.Error() != ReasonRepoGone {
		t.Fatalf("Backup = %v, want %q", err, ReasonRepoGone)
	}
}

// restic of a backup whose drive was pulled cannot remove its lock, and the
// lock refuses restic check and prune once the drive is back.
func TestTheNextCommandOnARepositoryThatCameBackUnlocksItFirst(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "repo")
	if err := os.Mkdir(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := Restic{Bin: os.Args[0]}
	t.Setenv(fakeResticEnv, "backup-swaps-repo")
	if _, err := r.Backup(context.Background(), repo, []string{t.TempDir()}, nil, Mode{}); !errors.Is(err, ErrRepoLeft) {
		t.Fatalf("Backup = %v, want ErrRepoLeft", err)
	}

	calls := filepath.Join(t.TempDir(), "calls")
	t.Setenv(fakeResticEnv, "calls")
	t.Setenv(fakeCallsEnv, calls)
	commands := func() []string {
		data, _ := os.ReadFile(calls) //nolint:gosec // G304: a file of the test
		var subs []string
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			if line != "" {
				subs = append(subs, subcommand(strings.Fields(line)))
			}
		}
		return subs
	}
	if _, err := r.Snapshots(context.Background(), repo, Mode{}); err != nil {
		t.Fatal(err)
	}
	if got := commands(); slices.Contains(got, "unlock") {
		t.Fatalf("unlocked the empty folder the drive left: %q", got)
	}

	if os.Remove(repo) != nil || os.Rename(repo+".pulled", repo) != nil {
		t.Fatal("cannot put the drive back")
	}
	for range 2 {
		if _, err := r.Snapshots(context.Background(), repo, Mode{}); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := commands(), []string{"snapshots", "unlock", "snapshots", "snapshots"}; !slices.Equal(got, want) {
		t.Errorf("commands = %q, want %q", got, want)
	}
}
