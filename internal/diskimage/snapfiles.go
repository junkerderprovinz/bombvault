package diskimage

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"
)

// SnapshotFiles is a folder of a snapshot read as a FileSystem: a file
// system an image keeps as files rather than blocks. It lists the snapshot
// once, on first use.
type SnapshotFiles struct {
	ctx  context.Context
	repo Repo
	// ID is the snapshot and Root the folder in it the files lie in.
	ID, Root string

	once    sync.Once
	entries []Entry
	sizes   map[string]int64
	err     error
}

// OpenSnapshotFiles reads the files below root of snapshot id in repo. The
// files are fetched under ctx, which must outlive every read.
func OpenSnapshotFiles(ctx context.Context, repo Repo, id, root string) *SnapshotFiles {
	return &SnapshotFiles{ctx: ctx, repo: repo, ID: id, Root: root}
}

func (f *SnapshotFiles) load() error {
	f.once.Do(func() {
		nodes, err := f.repo.Files(f.ctx, f.ID, f.Root)
		if err != nil {
			f.err = err
			return
		}
		f.sizes = make(map[string]int64, len(nodes))
		dirs := map[string]bool{}
		for _, n := range nodes {
			p := path.Clean(n.Name)
			f.sizes[p] = n.Size
			f.entries = append(f.entries, Entry{Path: p, Size: n.Size})
			for d := path.Dir(p); d != "." && !dirs[d]; d = path.Dir(d) {
				dirs[d] = true
				f.entries = append(f.entries, Entry{Path: d, Dir: true})
			}
		}
		// A folder sorts before what it holds, as its path is a prefix of theirs.
		slices.SortFunc(f.entries, func(a, b Entry) int { return strings.Compare(a.Path, b.Path) })
	})
	return f.err
}

// List returns at most limit of the files and folders directly in dir.
func (f *SnapshotFiles) List(dir, after string, limit int) ([]Entry, bool, error) {
	if err := f.load(); err != nil {
		return nil, false, err
	}
	dir = relPath(dir)
	var out []Entry
	found := dir == "."
	for _, e := range f.entries {
		switch {
		case e.Path == dir && e.Dir:
			found = true
		case path.Dir(e.Path) == dir:
			out = append(out, e)
		}
	}
	if !found {
		return nil, false, fmt.Errorf("%s: %w", dir, fs.ErrNotExist)
	}
	out, more := page(out, after, limit)
	return out, more, nil
}

// Walk calls fn for every file and folder, each folder before what it holds.
func (f *SnapshotFiles) Walk(fn func(Entry) error) error {
	if err := f.load(); err != nil {
		return err
	}
	for _, e := range f.entries {
		if err := fn(e); err != nil {
			return err
		}
	}
	return nil
}

// Names lists the names in the folder at p.
func (f *SnapshotFiles) Names(p string) ([]string, error) {
	entries, _, err := f.List(p, "", len(f.entries))
	if err != nil {
		return nil, err
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = path.Base(e.Path)
	}
	return names, nil
}

// Open streams the file at p out of the repository. The reader is an
// io.ReadCloser, and closing it early stops the fetch.
func (f *SnapshotFiles) Open(p string) (io.Reader, int64, error) {
	if err := f.load(); err != nil {
		return nil, 0, err
	}
	p = relPath(p)
	size, ok := f.sizes[p]
	if !ok {
		return nil, 0, fmt.Errorf("%s: %w", p, fs.ErrNotExist)
	}
	r, w := io.Pipe()
	go func() {
		_ = w.CloseWithError(f.repo.Dump(f.ctx, f.ID, path.Join(f.Root, p), w))
	}()
	return r, size, nil
}

// Files returns the files the snapshot holds, by path.
func (f *SnapshotFiles) Files() ([]Entry, error) {
	if err := f.load(); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(slices.Clone(f.entries), func(e Entry) bool { return e.Dir }), nil
}

// relPath is p relative to the root, "." for the root itself.
func relPath(p string) string {
	if p = strings.Trim(p, "/"); p == "" {
		return "."
	}
	return path.Clean(p)
}
