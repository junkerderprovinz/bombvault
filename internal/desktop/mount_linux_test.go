package desktop

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/diskimagetest"
)

func TestAMountedImageReadsLikeAFolder(t *testing.T) {
	if ok, _ := (fuseMounter{}).Available(); !ok {
		t.Skip("FUSE is not set up here")
	}
	t.Setenv("HOME", t.TempDir())
	src := t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, "etc"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "etc", "fstab"), []byte("fstab"), 0o600); err != nil {
		t.Fatal(err)
	}
	repo := diskimagetest.NewRepo()
	b, err := repo.Backup(context.Background(), src, "", []string{"disk-files:1"})
	if err != nil {
		t.Fatal(err)
	}
	files := diskimage.OpenSnapshotFiles(context.Background(), repo, b.Summary.SnapshotID, "/")
	tree := diskimage.NewTree([]diskimage.NamedFileSystem{{Name: "root", FS: files}})

	m, err := fuseMounter{}.Mount("BombVault image", tree)
	if err != nil {
		t.Skipf("this system does not let the test mount: %v", err)
	}
	defer m.Unmount() //nolint:errcheck // a test mount that is let go of anyway
	got, err := os.ReadFile(filepath.Join(m.Point(), "root", "etc", "fstab"))
	if err != nil || string(got) != "fstab" {
		t.Fatalf("fstab reads %q, %v", got, err)
	}
	entries, err := os.ReadDir(filepath.Join(m.Point(), "root", "etc"))
	if err != nil || len(entries) != 1 {
		t.Errorf("etc lists %v, %v", entries, err)
	}
	if err := os.WriteFile(filepath.Join(m.Point(), "root", "new"), nil, 0o600); err == nil {
		t.Error("the mount accepts a write")
	}
}
