// Package diskimagetest holds a repository in memory for tests of code that
// takes disk images.
package diskimagetest

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// Repo keeps snapshots of a folder the way restic does: a file whose size
// and mtime match its node in the parent is taken over without being read.
type Repo struct {
	mu    sync.Mutex
	snaps map[string]*Snap
	order []string
	next  int
	clock time.Time
	// IgnoreParentOnce makes the next backup read every file, as restic does
	// when it cannot use the parent.
	IgnoreParentOnce bool
	// Dumps lists every path Dump was asked for.
	Dumps []string
}

// Snap is one snapshot.
type Snap struct {
	Time  time.Time
	Tags  []string
	Files map[string]File
}

// File is one file of a snapshot. Data is nil for an empty placeholder that
// was never read.
type File struct {
	Size  int64
	Mtime time.Time
	Data  []byte
}

// Content is what restic would give back for the file.
func (f File) Content() []byte {
	if int64(len(f.Data)) == f.Size {
		return f.Data
	}
	return make([]byte, f.Size)
}

// NewRepo returns an empty repository.
func NewRepo() *Repo {
	return &Repo{snaps: map[string]*Snap{}, clock: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
}

var _ diskimage.Repo = (*Repo)(nil)

// Backup snapshots dir on top of parent. Bytes counts the bytes read that are
// not trailing zeros, which is about what restic would add.
func (r *Repo) Backup(_ context.Context, dir, parent string, tags []string) (backup.BlockBackup, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var p *Snap
	if parent != "" {
		if p = r.snaps[parent]; p == nil {
			return backup.BlockBackup{}, errors.New("no parent")
		}
	}
	ignore := r.IgnoreParentOnce
	r.IgnoreParentOnce = false
	r.clock = r.clock.Add(time.Minute)
	snap := &Snap{Time: r.clock, Tags: slices.Clone(tags), Files: map[string]File{}}
	var out backup.BlockBackup
	err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		rel = filepath.ToSlash(rel)
		fi, err := e.Info()
		if err != nil {
			return err
		}
		var old File
		had := false
		if p != nil {
			old, had = p.Files[rel]
		}
		if had && !ignore && old.Size == fi.Size() && old.Mtime.Equal(fi.ModTime()) {
			snap.Files[rel] = old
			out.Unmodified++
			return nil
		}
		data, err := os.ReadFile(path) //nolint:gosec // a file of the folder under test
		if err != nil {
			return err
		}
		snap.Files[rel] = File{Size: fi.Size(), Mtime: fi.ModTime(), Data: data}
		out.Summary.Bytes += int64(len(bytes.TrimRight(data, "\x00")))
		if had {
			out.Changed++
		} else {
			out.New++
		}
		return nil
	})
	if err != nil {
		return backup.BlockBackup{}, err
	}
	r.next++
	id := fmt.Sprintf("%064x", r.next)
	r.snaps[id] = snap
	r.order = append(r.order, id)
	out.Summary.SnapshotID = id
	return out, nil
}

// Snapshots lists the snapshots carrying tag, oldest first.
func (r *Repo) Snapshots(_ context.Context, tag string) ([]diskimage.Snapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []diskimage.Snapshot
	for _, id := range r.order {
		s := r.snaps[id]
		if slices.Contains(s.Tags, tag) {
			out = append(out, diskimage.Snapshot{ID: id, Time: s.Time, Tags: slices.Clone(s.Tags)})
		}
	}
	return out, nil
}

// Files lists every file below dir.
func (r *Repo) Files(_ context.Context, id, dir string) ([]backup.BlockNode, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.snaps[id]
	if s == nil {
		return nil, errors.New("no snapshot")
	}
	prefix := strings.Trim(dir, "/")
	if prefix != "" {
		prefix += "/"
	}
	var out []backup.BlockNode
	for rel, f := range s.Files {
		if name, ok := strings.CutPrefix(rel, prefix); ok {
			out = append(out, backup.BlockNode{Name: name, Size: f.Size, Mtime: f.Mtime})
		}
	}
	return out, nil
}

// Dump writes a file raw, or a folder as a tar stream.
func (r *Repo) Dump(_ context.Context, id, p string, w io.Writer) error {
	r.mu.Lock()
	r.Dumps = append(r.Dumps, p)
	s := r.snaps[id]
	r.mu.Unlock()
	if s == nil {
		return errors.New("no snapshot")
	}
	rel := strings.TrimPrefix(p, "/")
	if f, ok := s.Files[rel]; ok {
		_, err := w.Write(f.Content())
		return err
	}
	var names []string
	for name := range s.Files {
		if strings.HasPrefix(name, rel+"/") {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return fmt.Errorf("%s: no such file or folder", p)
	}
	sort.Strings(names)
	tw := tar.NewWriter(w)
	for _, name := range names {
		f := s.Files[name]
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: f.Size, Typeflag: tar.TypeReg}); err != nil {
			return err
		}
		if _, err := tw.Write(f.Content()); err != nil {
			return err
		}
	}
	return tw.Close()
}

// Forget removes snapshots.
func (r *Repo) Forget(_ context.Context, ids []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, id := range ids {
		delete(r.snaps, id)
		r.order = slices.DeleteFunc(r.order, func(o string) bool { return o == id })
	}
	return nil
}

// Order lists the snapshot ids, oldest first.
func (r *Repo) Order() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.order)
}

// Latest returns the newest snapshot.
func (r *Repo) Latest() (string, *Snap) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.order) == 0 {
		return "", nil
	}
	id := r.order[len(r.order)-1]
	return id, r.snaps[id]
}
