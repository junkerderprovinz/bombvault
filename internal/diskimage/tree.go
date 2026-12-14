package diskimage

import (
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"
)

// NamedFileSystem is a file system of an image under the folder name it
// shows up with.
type NamedFileSystem struct {
	Name string
	FS   FileSystem
}

// Tree is the file systems of an image as one read-only tree with a folder
// per file system, the shape a mounted drive shows. Paths are slash-separated
// and start at the tree's root.
type Tree struct {
	// The NTFS parser and the readers' caches keep state that two callers
	// must not share.
	mu   sync.Mutex
	vols []NamedFileSystem
	// listed keeps the newest folder listings, since a file manager asks
	// about every file of a folder one by one. An image never changes, so
	// they stay good.
	folders map[string][]Entry
}

// NewTree joins the file systems of an image into one tree.
func NewTree(vols []NamedFileSystem) *Tree { return &Tree{vols: vols} }

// treePage is how many entries one listing of a folder asks for.
const treePage = 1000

// split names the file system a tree path lies in and the path below it.
func (t *Tree) split(p string) (vol FileSystem, rel string, err error) {
	p = strings.Trim(path.Clean("/"+p), "/")
	name, rel, _ := strings.Cut(p, "/")
	i := slices.IndexFunc(t.vols, func(v NamedFileSystem) bool { return v.Name == name })
	if i < 0 {
		return nil, "", fmt.Errorf("%s: %w", p, fs.ErrNotExist)
	}
	return t.vols[i].FS, rel, nil
}

func isRoot(p string) bool { return strings.Trim(path.Clean("/"+p), "/") == "" }

// ReadDir lists every file and folder directly in the folder at p. The paths
// of the entries are below the file system they lie in.
func (t *Tree) ReadDir(p string) ([]Entry, error) {
	if isRoot(p) {
		out := make([]Entry, len(t.vols))
		for i, v := range t.vols {
			out[i] = Entry{Path: v.Name, Dir: true}
		}
		return out, nil
	}
	vol, rel, err := t.split(p)
	if err != nil {
		return nil, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.folder(p, vol, rel)
}

// listedFolders is how many folder listings a Tree keeps.
const listedFolders = 16

// folder lists the folder at rel of vol, from the listings kept when it is
// among them. The caller holds t.mu.
func (t *Tree) folder(p string, vol FileSystem, rel string) ([]Entry, error) {
	key := strings.Trim(path.Clean("/"+p), "/")
	if out, ok := t.folders[key]; ok {
		return out, nil
	}
	out, err := listAll(vol, rel)
	if err != nil {
		return nil, err
	}
	if t.folders == nil || len(t.folders) >= listedFolders {
		t.folders = map[string][]Entry{}
	}
	t.folders[key] = out
	return out, nil
}

func listAll(vol FileSystem, rel string) ([]Entry, error) {
	var out []Entry
	for after := ""; ; {
		page, more, err := vol.List(rel, after, treePage)
		if err != nil {
			return nil, err
		}
		out = append(out, page...)
		if !more || len(page) == 0 {
			return out, nil
		}
		after = path.Base(page[len(page)-1].Path)
	}
}

// Stat describes the file or folder at p.
func (t *Tree) Stat(p string) (Entry, error) {
	if isRoot(p) {
		return Entry{Dir: true}, nil
	}
	vol, rel, err := t.split(p)
	if err != nil {
		return Entry{}, err
	}
	if rel == "" {
		return Entry{Path: strings.Trim(path.Clean("/"+p), "/"), Dir: true}, nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	entries, err := t.folder(path.Dir(strings.Trim(path.Clean("/"+p), "/")), vol, path.Dir(rel))
	if err != nil {
		return Entry{}, err
	}
	if i := slices.IndexFunc(entries, func(e Entry) bool { return path.Base(e.Path) == path.Base(rel) }); i >= 0 {
		return entries[i], nil
	}
	return Entry{}, fmt.Errorf("%s: %w", p, fs.ErrNotExist)
}

// TreeFile is a file of a Tree that can be read at any offset. The file
// systems stream a file front to back, so a read before the current position
// starts the file over.
type TreeFile struct {
	tree *Tree
	vol  FileSystem
	rel  string
	size int64

	mu  sync.Mutex
	r   io.Reader
	pos int64
}

// Open opens the file at p for reading.
func (t *Tree) Open(p string) (*TreeFile, error) {
	e, err := t.Stat(p)
	if err != nil {
		return nil, err
	}
	if e.Dir {
		return nil, fmt.Errorf("%s is a folder", p)
	}
	vol, rel, err := t.split(p)
	if err != nil {
		return nil, err
	}
	return &TreeFile{tree: t, vol: vol, rel: rel, size: e.Size}, nil
}

// Size is the length of the file.
func (f *TreeFile) Size() int64 { return f.size }

// ReadAt reads from the file at off, as io.ReaderAt does.
func (f *TreeFile) ReadAt(b []byte, off int64) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if off >= f.size {
		return 0, io.EOF
	}
	if f.r == nil || off < f.pos {
		if err := f.restart(); err != nil {
			return 0, err
		}
	}
	f.tree.mu.Lock()
	defer f.tree.mu.Unlock()
	if skip := off - f.pos; skip > 0 {
		n, err := io.CopyN(io.Discard, f.r, skip)
		f.pos += n
		if err != nil {
			return 0, err
		}
	}
	n, err := io.ReadFull(f.r, b[:min(int64(len(b)), f.size-off)])
	f.pos += int64(n)
	if err == io.ErrUnexpectedEOF {
		err = io.EOF
	}
	if err == nil && n < len(b) {
		err = io.EOF
	}
	return n, err
}

// restart opens the file from its start.
func (f *TreeFile) restart() error {
	if err := f.Close(); err != nil {
		return err
	}
	f.tree.mu.Lock()
	defer f.tree.mu.Unlock()
	r, _, err := f.vol.Open(f.rel)
	if err != nil {
		return err
	}
	f.r, f.pos = r, 0
	return nil
}

// Close lets go of the file.
func (f *TreeFile) Close() error {
	r := f.r
	f.r, f.pos = nil, 0
	if c, ok := r.(io.Closer); ok {
		return c.Close()
	}
	return nil
}
