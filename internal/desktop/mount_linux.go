package desktop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"syscall"

	gofs "github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// wireMounts lets the service show an image as a folder through FUSE.
func wireMounts(svc *api.Service) { svc.SetImageMounter(fuseMounter{}) }

// fuseMounter mounts images as folders of the person's home through the
// fusermount the system ships.
type fuseMounter struct{}

func (fuseMounter) Available() (bool, string) {
	if _, err := os.Stat("/dev/fuse"); err != nil {
		return false, "FUSE"
	}
	for _, name := range []string{"fusermount3", "fusermount"} {
		if _, err := exec.LookPath(name); err == nil {
			return true, ""
		}
	}
	return false, "FUSE"
}

// mountsFolder is the folder the mounts of images show up in.
const mountsFolder = "BombVault images"

func (fuseMounter) Mount(label string, tree *diskimage.Tree) (api.MountedImage, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	base := filepath.Join(home, mountsFolder)
	if err := os.MkdirAll(base, 0o750); err != nil {
		return nil, err
	}
	point, err := os.MkdirTemp(base, "image-")
	if err != nil {
		return nil, err
	}
	server, err := gofs.Mount(point, &treeNode{tree: tree, dir: true}, &gofs.Options{
		MountOptions: fuse.MountOptions{FsName: label, Name: "bombvault", Options: []string{"ro"}},
	})
	if err != nil {
		_ = os.Remove(point)
		return nil, fmt.Errorf("mount the image at %s: %w", point, err)
	}
	// A folder that does not open in the file manager is still mounted.
	err = exec.Command("xdg-open", point).Start() //nolint:gosec // G204: point is a folder made here
	if err != nil {
		log.Printf("desktop: open %s: %v", point, err)
	}
	return &mountedFolder{server: server, point: point}, nil
}

type mountedFolder struct {
	server *fuse.Server
	point  string
}

func (m *mountedFolder) Point() string { return m.point }

func (m *mountedFolder) Unmount() error {
	if err := m.server.Unmount(); err != nil {
		return fmt.Errorf("unmount %s: %w", m.point, err)
	}
	m.server.Wait()
	return os.Remove(m.point)
}

// treeNode is a file or folder of a Tree.
type treeNode struct {
	gofs.Inode
	tree *diskimage.Tree
	path string
	dir  bool
	size int64
}

func errnoOf(err error) syscall.Errno {
	if errors.Is(err, fs.ErrNotExist) {
		return syscall.ENOENT
	}
	return syscall.EIO
}

func (n *treeNode) attr(out *fuse.Attr) {
	if n.dir {
		out.Mode = syscall.S_IFDIR | 0o555
		return
	}
	out.Mode, out.Size = syscall.S_IFREG|0o444, uint64(n.size) //nolint:gosec // G115: a file's size is not negative
}

func (n *treeNode) Getattr(_ context.Context, _ gofs.FileHandle, out *fuse.AttrOut) syscall.Errno {
	n.attr(&out.Attr)
	return 0
}

func (n *treeNode) Lookup(ctx context.Context, name string, out *fuse.EntryOut) (*gofs.Inode, syscall.Errno) {
	p := path.Join(n.path, name)
	e, err := n.tree.Stat(p)
	if err != nil {
		return nil, errnoOf(err)
	}
	child := &treeNode{tree: n.tree, path: p, dir: e.Dir, size: e.Size}
	mode := uint32(syscall.S_IFREG)
	if e.Dir {
		mode = syscall.S_IFDIR
	}
	child.attr(&out.Attr)
	return n.NewInode(ctx, child, gofs.StableAttr{Mode: mode}), 0
}

func (n *treeNode) Readdir(context.Context) (gofs.DirStream, syscall.Errno) {
	entries, err := n.tree.ReadDir(n.path)
	if err != nil {
		return nil, errnoOf(err)
	}
	out := make([]fuse.DirEntry, len(entries))
	for i, e := range entries {
		out[i] = fuse.DirEntry{Name: path.Base(e.Path), Mode: syscall.S_IFREG}
		if e.Dir {
			out[i].Mode = syscall.S_IFDIR
		}
	}
	return gofs.NewListDirStream(out), 0
}

func (n *treeNode) Open(_ context.Context, flags uint32) (gofs.FileHandle, uint32, syscall.Errno) {
	if flags&(syscall.O_WRONLY|syscall.O_RDWR) != 0 {
		return nil, 0, syscall.EROFS
	}
	file, err := n.tree.Open(n.path)
	if err != nil {
		return nil, 0, errnoOf(err)
	}
	return file, fuse.FOPEN_KEEP_CACHE, 0
}

func (n *treeNode) Read(_ context.Context, fh gofs.FileHandle, dest []byte, off int64) (fuse.ReadResult, syscall.Errno) {
	file, ok := fh.(*diskimage.TreeFile)
	if !ok {
		return nil, syscall.EBADF
	}
	got, err := file.ReadAt(dest, off)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, syscall.EIO
	}
	return fuse.ReadResultData(dest[:got]), 0
}

func (n *treeNode) Release(_ context.Context, fh gofs.FileHandle) syscall.Errno {
	if file, ok := fh.(*diskimage.TreeFile); ok {
		_ = file.Close()
	}
	return 0
}
