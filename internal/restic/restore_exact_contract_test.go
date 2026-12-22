package restic

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestARestoreToTheExactStateRemovesOnlyWhatCameLaterBelowThePath(t *testing.T) {
	r, repo, m := zfsdirRepo(t)
	ctx := context.Background()
	src := t.TempDir()
	zfsdirTree(t, src, "app/databases/notes.db", "app/files/a.txt")
	sum, err := r.Backup(ctx, repo, []string{filepath.Join(src, "app")}, nil, m)
	if err != nil {
		t.Fatal(err)
	}
	snaps, err := r.Snapshots(ctx, repo, m)
	if err != nil || len(snaps) != 1 {
		t.Fatalf("snapshots = %v, %v", snaps, err)
	}
	entries := zfsdirEntries(t, r, repo, sum.SnapshotID, m)
	target := t.TempDir()
	root := filepath.Dir(filepath.Dir(entries[0]))
	zfsdirTree(t, target, filepath.Join(root, "databases", "notes.db-wal"), filepath.Join(filepath.Dir(root), "other", "stays.txt"))
	if err := r.RestoreExact(ctx, repo, sum.SnapshotID, filepath.ToSlash(root), target, m); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{
		filepath.Join(root, "databases", "notes.db"):            true,
		filepath.Join(root, "databases", "notes.db-wal"):        false,
		filepath.Join(filepath.Dir(root), "other", "stays.txt"): true,
	} {
		_, err := os.Stat(filepath.Join(target, name))
		if (err == nil) != want {
			t.Errorf("%s: %v, want it there: %v", name, err, want)
		}
	}
}
