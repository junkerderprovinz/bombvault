//go:build rescuee2e

package rescue

import (
	"context"
	"os"
	"path"
	"slices"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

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
	res, err := ResticCatalog{Restic: r, Work: t.TempDir()}.Backup(ctx, Repo{Location: repo, Mode: mode}, "e2e", src, ids)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("backed up %+v", res)
	snaps, err := r.Snapshots(ctx, repo, mode)
	if err != nil || !slices.ContainsFunc(snaps, func(s restic.Snapshot) bool { return slices.Contains(s.Tags, "disk:e2e") }) {
		t.Fatalf("no finished image in %s: %v", path.Base(repo), err)
	}
}
