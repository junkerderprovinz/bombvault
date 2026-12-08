package restic

import (
	"context"
	"errors"
	"os"
	"path/filepath"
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
