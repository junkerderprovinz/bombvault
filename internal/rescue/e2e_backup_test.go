//go:build rescuee2e

package rescue

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"slices"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// writeRepo is a restic repository the end-to-end test backs a disk image up
// into, as the desktop app does.
type writeRepo struct {
	readRepo
}

func (w writeRepo) Files(ctx context.Context, snap, dir string) ([]backup.BlockNode, error) {
	nodes, err := w.r.LsTimes(ctx, w.repo.Location, snap, dir, w.repo.Mode)
	if err != nil {
		return nil, err
	}
	var out []backup.BlockNode
	for _, n := range nodes {
		if n.Type == "file" {
			rel, _ := filepath.Rel(dir, n.Path)
			out = append(out, backup.BlockNode{Name: filepath.ToSlash(rel), Size: n.Size, Mtime: n.Mtime})
		}
	}
	return out, nil
}

func (w writeRepo) Backup(ctx context.Context, dir, parent string, tags []string) (backup.BlockBackup, error) {
	sum, err := w.r.BackupDirFrom(ctx, w.repo.Location, dir, parent, tags, w.repo.Mode)
	if err != nil {
		return backup.BlockBackup{}, err
	}
	return backup.BlockBackup{New: sum.FilesNew, Changed: sum.FilesChanged, Unmodified: sum.FilesUnmodified}, nil
}

func (w writeRepo) Forget(ctx context.Context, ids []string) error {
	return w.r.Forget(ctx, w.repo.Location, ids, false, w.repo.Mode)
}

// TestBackUpTheImageTheStickRestores backs up BV_E2E_IMAGE into the restic
// repository BV_E2E_REPO with the password BV_E2E_PASSWORD.
func TestBackUpTheImageTheStickRestores(t *testing.T) {
	img, repo, password := os.Getenv("BV_E2E_IMAGE"), os.Getenv("BV_E2E_REPO"), os.Getenv("BV_E2E_PASSWORD")
	if img == "" || repo == "" {
		t.Skip("BV_E2E_IMAGE and BV_E2E_REPO name the image and the repository")
	}
	ctx := context.Background()
	r := restic.Restic{Bin: "restic", CacheDir: t.TempDir()}
	mode := restic.Mode{Encrypted: true, Password: password}
	if err := r.Init(ctx, repo, mode); err != nil {
		t.Fatal(err)
	}
	src := diskimage.ImageSource{Images: []diskimage.ImageFile{{Path: img, Identity: diskimage.Identity{Serial: "E2ESOURCE", Model: "QEMU source disk", Bus: "virtio"}}}}
	ids, err := src.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	res, err := diskimage.Backup(ctx, diskimage.BackupOptions{
		SetID:    "e2e",
		Source:   src,
		Disks:    ids,
		Repo:     writeRepo{readRepo{r: r, repo: Repo{Location: repo, Mode: mode}}},
		StageDir: t.TempDir(),
		CacheDir: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("backed up %+v", res)
	snaps, err := r.Snapshots(ctx, repo, mode)
	if err != nil || !slices.ContainsFunc(snaps, func(s restic.Snapshot) bool { return slices.Contains(s.Tags, "disk:e2e") }) {
		t.Fatalf("no finished image in %s: %v", path.Base(repo), err)
	}
}
