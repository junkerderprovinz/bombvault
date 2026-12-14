//go:build windows && !cgo

package desktop

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/winfsp/cgofuse/fuse"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/diskimagetest"
)

func newTreeFS(t *testing.T) *treeFS {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "etc"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "etc", "fstab"), []byte("fstab"), 0o600); err != nil {
		t.Fatal(err)
	}
	repo := diskimagetest.NewRepo()
	b, err := repo.Backup(context.Background(), dir, "", []string{"disk-files:1"})
	if err != nil {
		t.Fatal(err)
	}
	files := diskimage.OpenSnapshotFiles(context.Background(), repo, b.Summary.SnapshotID, "/")
	return &treeFS{tree: diskimage.NewTree([]diskimage.NamedFileSystem{{Name: "root", FS: files}}), ready: make(chan struct{})}
}

func TestAMountedTreeAnswersAsAReadOnlyFileSystem(t *testing.T) {
	f := newTreeFS(t)
	var st fuse.Stat_t
	if rc := f.Getattr("/root/etc", &st, 0); rc != 0 || st.Mode&fuse.S_IFDIR == 0 {
		t.Fatalf("a folder gives %d, mode %o", rc, st.Mode)
	}
	if rc := f.Getattr("/root/etc/fstab", &st, 0); rc != 0 || st.Size != 5 || st.Mode&0o222 != 0 {
		t.Fatalf("a file gives %d, size %d, mode %o", rc, st.Size, st.Mode)
	}
	if rc := f.Getattr("/root/nothing", &st, 0); rc != -fuse.ENOENT {
		t.Errorf("a missing file gives %d", rc)
	}

	var names []string
	rc := f.Readdir("/root/etc", func(name string, _ *fuse.Stat_t, _ int64) bool {
		names = append(names, name)
		return true
	}, 0, 0)
	if rc != 0 || len(names) != 3 || names[2] != "fstab" {
		t.Errorf("etc lists %v, %d", names, rc)
	}

	rc, fh := f.Open("/root/etc/fstab", fuse.O_RDONLY)
	if rc != 0 {
		t.Fatalf("open = %d", rc)
	}
	buf := make([]byte, 10)
	if n := f.Read("/root/etc/fstab", buf, 1, fh); n != 4 || string(buf[:n]) != "stab" {
		t.Errorf("read %d %q", n, buf[:max(n, 0)])
	}
	if f.Release("", fh) != 0 {
		t.Error("release failed")
	}
	if rc, _ := f.Open("/root/etc/fstab", fuse.O_RDWR); rc != -fuse.EROFS {
		t.Errorf("a write open gives %d", rc)
	}
}
