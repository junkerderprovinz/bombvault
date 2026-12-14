package diskimage_test

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"slices"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/diskimagetest"
)

func newTestTree(t *testing.T) *diskimage.Tree {
	t.Helper()
	repo := diskimagetest.NewRepo()
	id := backUpFiles(t, repo, map[string]string{"etc/fstab": "fstab", "etc/ssh/sshd_config": "ssh-config", "README": "hi"})
	files := diskimage.OpenSnapshotFiles(context.Background(), repo, id, "/")
	return diskimage.NewTree([]diskimage.NamedFileSystem{{Name: "root", FS: files}})
}

func TestATreeListsItsVolumesAtTheTop(t *testing.T) {
	tree := newTestTree(t)
	top, err := tree.ReadDir("/")
	if err != nil || len(top) != 1 || top[0].Path != "root" || !top[0].Dir {
		t.Fatalf("the top lists %v, %v", top, err)
	}
	root, err := tree.Stat("/root")
	if err != nil || !root.Dir {
		t.Errorf("the volume is %v, %v", root, err)
	}
}

func TestATreeListsAndStatsFoldersAndFilesBelowAVolume(t *testing.T) {
	tree := newTestTree(t)
	etc, err := tree.ReadDir("/root/etc")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range etc {
		names = append(names, e.Path)
	}
	if !slices.Equal(names, []string{"etc/fstab", "etc/ssh"}) {
		t.Errorf("etc lists %v", names)
	}
	f, err := tree.Stat("/root/etc/fstab")
	if err != nil || f.Dir || f.Size != 5 {
		t.Errorf("fstab is %v, %v", f, err)
	}
	if _, err := tree.Stat("/root/nothing"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing file gives %v", err)
	}
	if _, err := tree.Stat("/other"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing volume gives %v", err)
	}
}

func TestAFileOfATreeReadsAtAnyOffset(t *testing.T) {
	tree := newTestTree(t)
	f, err := tree.Open("/root/etc/ssh/sshd_config")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // a read-only test file
	buf := make([]byte, 3)
	for _, c := range []struct {
		off  int64
		want string
	}{{0, "ssh"}, {3, "-co"}, {1, "sh-"}, {7, "fig"}} {
		n, err := f.ReadAt(buf, c.off)
		if err != nil || string(buf[:n]) != c.want {
			t.Errorf("at %d read %q, %v, want %q", c.off, buf[:n], err, c.want)
		}
	}
	n, err := f.ReadAt(buf, 8)
	if !errors.Is(err, io.EOF) || string(buf[:n]) != "ig" {
		t.Errorf("a read past the end gives %q, %v", buf[:n], err)
	}
}

func TestAFolderOfATreeCannotBeOpenedAsAFile(t *testing.T) {
	tree := newTestTree(t)
	if _, err := tree.Open("/root/etc"); err == nil {
		t.Error("a folder opens as a file")
	}
}

// countingFS counts the listings a tree asks of its file system.
type countingFS struct {
	diskimage.FileSystem
	lists int
}

func (c *countingFS) List(dir, after string, limit int) ([]diskimage.Entry, bool, error) {
	c.lists++
	return c.FileSystem.List(dir, after, limit)
}

func TestATreeListsAFolderOnceForManyLookupsInIt(t *testing.T) {
	repo := diskimagetest.NewRepo()
	id := backUpFiles(t, repo, map[string]string{"etc/a": "1", "etc/b": "2", "etc/c": "3"})
	count := &countingFS{FileSystem: diskimage.OpenSnapshotFiles(context.Background(), repo, id, "/")}
	tree := diskimage.NewTree([]diskimage.NamedFileSystem{{Name: "root", FS: count}})
	for _, name := range []string{"a", "b", "c", "a"} {
		if _, err := tree.Stat("/root/etc/" + name); err != nil {
			t.Fatal(err)
		}
	}
	if count.lists != 1 {
		t.Errorf("the folder was listed %d times, want once", count.lists)
	}
}
