//go:build windows && !cgo

package desktop

// The WinFsp bindings load its library at run time, which needs no C
// compiler, so this file is built without cgo only.

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/winfsp/cgofuse/fuse"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// wireMounts lets the service show an image as a drive through WinFsp.
func wireMounts(svc *api.Service) { svc.SetImageMounter(winfspMounter{}) }

// winfspMounter mounts images as drives through WinFsp, which the person
// installs next to the app.
type winfspMounter struct{}

// winfspDLL is the file cgofuse loads, named for the processor.
func winfspDLL() string {
	switch runtime.GOARCH {
	case "arm64":
		return "winfsp-a64.dll"
	case "386":
		return "winfsp-x86.dll"
	}
	return "winfsp-x64.dll"
}

func (winfspMounter) Available() (bool, string) {
	// cgofuse panics when it cannot load WinFsp, so the install is looked up
	// the way it does.
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\WinFsp`, registry.QUERY_VALUE|registry.WOW64_32KEY)
	if err != nil {
		return false, "WinFsp"
	}
	defer k.Close() //nolint:errcheck // a key opened for reading
	dir, _, err := k.GetStringValue("InstallDir")
	if err != nil {
		return false, "WinFsp"
	}
	if _, err := os.Stat(filepath.Join(dir, "bin", winfspDLL())); err != nil {
		return false, "WinFsp"
	}
	return true, ""
}

// freeDrive returns the last drive letter nothing uses.
func freeDrive() (string, error) {
	used, err := windows.GetLogicalDrives()
	if err != nil {
		return "", err
	}
	for l := 'Z'; l >= 'D'; l-- {
		if used&(1<<(l-'A')) == 0 {
			return string(l) + ":", nil
		}
	}
	return "", errors.New("every drive letter is in use")
}

func (winfspMounter) Mount(label string, tree *diskimage.Tree) (api.MountedImage, error) {
	point, err := freeDrive()
	if err != nil {
		return nil, err
	}
	m, err := startMount(point, []string{"-o", "volname=" + label}, tree)
	if err != nil {
		return nil, err
	}
	// A drive that does not open in Explorer is still mounted.
	err = exec.Command("explorer.exe", point+`\`).Start() //nolint:gosec // G204: point is a drive letter chosen here
	if err != nil {
		log.Printf("desktop: open %s: %v", point, err)
	}
	return m, nil
}

// mountedFS is a mounted tree with the host that serves it.
type mountedFS struct {
	host  *fuse.FileSystemHost
	point string
	done  chan struct{}
}

func (m *mountedFS) Point() string { return m.point }

func (m *mountedFS) Unmount() error {
	if !m.host.Unmount() {
		return fmt.Errorf("unmount %s: still in use", m.point)
	}
	<-m.done
	return nil
}

// mountReady is how long a mount may take to come up.
const mountReady = 15 * time.Second

func startMount(point string, opts []string, tree *diskimage.Tree) (*mountedFS, error) {
	fsys := &treeFS{tree: tree, ready: make(chan struct{})}
	host := fuse.NewFileSystemHost(fsys)
	m := &mountedFS{host: host, point: point, done: make(chan struct{})}
	failed := make(chan struct{})
	go func() {
		defer close(m.done)
		if !host.Mount(point, opts) {
			close(failed)
		}
	}()
	deadline := time.After(mountReady)
	select {
	case <-fsys.ready:
	case <-failed:
		return nil, fmt.Errorf("could not mount the image at %s", point)
	case <-deadline:
		return nil, fmt.Errorf("mounting the image at %s took too long", point)
	}
	// The file system starts before WinFsp gives it the drive letter.
	for {
		if _, err := os.Stat(point + `\`); err == nil {
			return m, nil
		}
		select {
		case <-failed:
			return nil, fmt.Errorf("could not mount the image at %s", point)
		case <-deadline:
			return nil, fmt.Errorf("the drive %s did not show up", point)
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// treeFS serves a Tree read-only as a file system.
type treeFS struct {
	fuse.FileSystemBase
	tree  *diskimage.Tree
	ready chan struct{}
	once  sync.Once

	mu    sync.Mutex
	files map[uint64]*diskimage.TreeFile
	next  uint64
}

func (f *treeFS) Init() { f.once.Do(func() { close(f.ready) }) }

func errno(err error) int {
	if errors.Is(err, fs.ErrNotExist) {
		return -fuse.ENOENT
	}
	return -fuse.EIO
}

func (f *treeFS) Getattr(p string, st *fuse.Stat_t, _ uint64) int {
	e, err := f.tree.Stat(p)
	if err != nil {
		return errno(err)
	}
	if e.Dir {
		st.Mode, st.Nlink = fuse.S_IFDIR|0o555, 2
	} else {
		st.Mode, st.Nlink, st.Size = fuse.S_IFREG|0o444, 1, e.Size
	}
	return 0
}

func (f *treeFS) Readdir(p string, fill func(name string, stat *fuse.Stat_t, ofst int64) bool, _ int64, _ uint64) int {
	entries, err := f.tree.ReadDir(p)
	if err != nil {
		return errno(err)
	}
	fill(".", nil, 0)
	fill("..", nil, 0)
	for _, e := range entries {
		if !fill(path.Base(e.Path), nil, 0) {
			break
		}
	}
	return 0
}

func (f *treeFS) Open(p string, flags int) (int, uint64) {
	if flags&(fuse.O_WRONLY|fuse.O_RDWR) != 0 {
		return -fuse.EROFS, 0
	}
	file, err := f.tree.Open(p)
	if err != nil {
		return errno(err), 0
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.files == nil {
		f.files = map[uint64]*diskimage.TreeFile{}
	}
	f.next++
	f.files[f.next] = file
	return 0, f.next
}

func (f *treeFS) Read(_ string, buf []byte, ofst int64, fh uint64) int {
	f.mu.Lock()
	file := f.files[fh]
	f.mu.Unlock()
	if file == nil {
		return -fuse.EBADF
	}
	n, err := file.ReadAt(buf, ofst)
	if err != nil && !errors.Is(err, io.EOF) {
		return -fuse.EIO
	}
	return n
}

func (f *treeFS) Release(_ string, fh uint64) int {
	f.mu.Lock()
	file := f.files[fh]
	delete(f.files, fh)
	f.mu.Unlock()
	if file != nil {
		_ = file.Close()
	}
	return 0
}
