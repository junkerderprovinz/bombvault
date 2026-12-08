//go:build windows

package api

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// A repository is stored by its virtual path, /C/..., which Windows reads
// against the current drive.
func TestALocalRepoIsFoundByItsVirtualPathOnWindows(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "snapshots"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"config", filepath.Join("snapshots", "aa11")} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	repo := hostfs.Virtual(dir)
	if localRepoMissing(repo) {
		t.Errorf("localRepoMissing(%s) with a config in it", repo)
	}
	if err := (&Service{}).requireExistingRepo(repo, "not yet"); err != nil {
		t.Errorf("requireExistingRepo(%s) = %v", repo, err)
	}
	if names, err := snapshotFileNames(repo); err != nil || names != "aa11" {
		t.Errorf("snapshotFileNames(%s) = %q, %v", repo, names, err)
	}
}

type excludeRecorder struct {
	ResticEngine
	paths, excludes []string
}

func (r *excludeRecorder) Backup(_ context.Context, _ string, paths, _ []string, _ restic.Mode, excludes ...string) (restic.Summary, error) {
	r.paths, r.excludes = paths, excludes
	return restic.Summary{}, errors.New("stop here")
}

// restic on Windows matches an exclude against the path as Windows writes it,
// so a pattern in the virtual form would leave the folder in.
func TestABackupHandsResticItsExcludesInTheWindowsForm(t *testing.T) {
	rec := &excludeRecorder{}
	_, _ = (&resticAdapter{engine: rec}).Backup(context.Background(), `C:\repo`, []string{"/C/Users/x"}, nil, "/C/Users/x/Backups", "*.tmp")
	if want := []string{`C:\Users\x\Backups`, "*.tmp"}; !slices.Equal(rec.excludes, want) {
		t.Errorf("excludes = %q, want %q", rec.excludes, want)
	}
}
