package diskimage

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
)

// FileSystem is a file system inside a partition of an image that the
// Restore page can browse and copy files out of. Paths are slash-separated
// and relative to its root.
type FileSystem interface {
	// List returns at most limit of the files and folders directly in dir,
	// by name and starting after the name after, and whether more follow.
	List(dir, after string, limit int) ([]Entry, bool, error)
	// Walk calls fn for every file and folder, each folder before what it
	// holds.
	Walk(fn func(Entry) error) error
	// Open returns the contents of the file at p and its size.
	Open(p string) (io.Reader, int64, error)
}

// OpenFileSystem opens the NTFS, ext2/3/4 or FAT file system in the size
// bytes at off of r, or fails with ErrNoFileSystem.
func OpenFileSystem(r io.ReaderAt, off, size int64) (FileSystem, error) {
	if v, err := OpenVolume(r, off, size); !errors.Is(err, ErrNoFileSystem) {
		return v, err
	}
	if v, err := OpenExt4(r, off, size); !errors.Is(err, ErrNoFileSystem) {
		return v, err
	}
	if v, err := openFAT(r, off, size); err == nil {
		return v, nil
	}
	return nil, ErrNoFileSystem
}

// page sorts the entries of a folder the way Explorer shows them and
// returns at most limit of those after the name after.
func page(entries []Entry, after string, limit int) ([]Entry, bool) {
	entries = slices.DeleteFunc(entries, func(e Entry) bool { return byName(path.Base(e.Path), after) <= 0 })
	slices.SortFunc(entries, func(a, b Entry) int { return byName(path.Base(a.Path), path.Base(b.Path)) })
	if len(entries) > limit {
		return entries[:limit], true
	}
	return entries, false
}

const ext4ModeFile = 0x8000

// entries lists the files and folders in the folder at dir with their sizes.
// Links and special files are left out, since a copy out of the image could
// only follow them somewhere it does not mean to go.
func (v *Ext4) entries(dir string) ([]Entry, []uint32, error) {
	in, err := v.lookup(dir, true)
	if err != nil {
		return nil, nil, err
	}
	if in.mode&ext4ModeMask != ext4ModeDir {
		return nil, nil, fmt.Errorf("%s is not a folder", dir)
	}
	list, err := v.folder(in)
	if err != nil {
		return nil, nil, err
	}
	var out []Entry
	var inodes []uint32
	for _, e := range list {
		if e.name == "." || e.name == ".." {
			continue
		}
		child, err := v.inode(e.inode)
		if err != nil {
			return nil, nil, err
		}
		switch child.mode & ext4ModeMask {
		case ext4ModeDir:
			out = append(out, Entry{Path: path.Join(dir, e.name), Dir: true})
		case ext4ModeFile:
			out = append(out, Entry{Path: path.Join(dir, e.name), Size: child.size})
		default:
			continue
		}
		inodes = append(inodes, e.inode)
	}
	return out, inodes, nil
}

// List returns at most limit of the files and folders directly in dir.
func (v *Ext4) List(dir, after string, limit int) ([]Entry, bool, error) {
	entries, _, err := v.entries(dir)
	if err != nil {
		return nil, false, err
	}
	out, more := page(entries, after, limit)
	return out, more, nil
}

// Walk calls fn for every file and folder, each folder before what it holds.
func (v *Ext4) Walk(fn func(Entry) error) error {
	seen := map[uint32]bool{2: true}
	var walk func(dir string) error
	walk = func(dir string) error {
		entries, inodes, err := v.entries(dir)
		if err != nil {
			return err
		}
		for i, e := range entries {
			if err := fn(e); err != nil {
				return err
			}
			if e.Dir && !seen[inodes[i]] {
				seen[inodes[i]] = true
				if err := walk(e.Path); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk("")
}

// Open returns the contents of the file at p and its size.
func (v *Ext4) Open(p string) (io.Reader, int64, error) {
	in, err := v.lookup(p, false)
	if err != nil {
		return nil, 0, err
	}
	if in.mode&ext4ModeMask != ext4ModeFile {
		return nil, 0, fmt.Errorf("%s is not a file", p)
	}
	b, err := v.read(in, in.size)
	if err != nil {
		return nil, 0, err
	}
	return bytes.NewReader(b), in.size, nil
}

// folderAt finds the first cluster of the folder at p, 0 for the root.
func (v *fatVolume) folderAt(p string) (uint32, error) {
	var c uint32
	for _, name := range splitPath(p) {
		entries, err := v.entries(c)
		if err != nil {
			return 0, err
		}
		i := slices.IndexFunc(entries, func(e fatEntry) bool { return e.dir && e.is(name) })
		if i < 0 {
			return 0, fmt.Errorf("%s is not a folder of the volume", p)
		}
		c = entries[i].first
	}
	return c, nil
}

// List returns at most limit of the files and folders directly in dir.
func (v *fatVolume) List(dir, after string, limit int) ([]Entry, bool, error) {
	c, err := v.folderAt(dir)
	if err != nil {
		return nil, false, err
	}
	entries, err := v.entries(c)
	if err != nil {
		return nil, false, err
	}
	out, more := page(fatListed(entries, dir), after, limit)
	return out, more, nil
}

// Walk calls fn for every file and folder, each folder before what it holds.
func (v *fatVolume) Walk(fn func(Entry) error) error {
	var walk func(c uint32, dir string, depth int) error
	walk = func(c uint32, dir string, depth int) error {
		if depth > 64 {
			return fmt.Errorf("the folders under %s nest deeper than a FAT volume should", dir)
		}
		entries, err := v.entries(c)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if e.short == "." || e.short == ".." {
				continue
			}
			entry := Entry{Path: path.Join(dir, e.name()), Dir: e.dir, Size: e.size}
			if err := fn(entry); err != nil {
				return err
			}
			if e.dir {
				if err := walk(e.first, entry.Path, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(0, "", 0)
}

// Open returns the contents of the file at p and its size.
func (v *fatVolume) Open(p string) (io.Reader, int64, error) {
	c, err := v.folderAt(path.Dir(p))
	if err != nil {
		return nil, 0, err
	}
	entries, err := v.entries(c)
	if err != nil {
		return nil, 0, err
	}
	i := slices.IndexFunc(entries, func(e fatEntry) bool { return !e.dir && e.is(path.Base(p)) })
	if i < 0 {
		return nil, 0, fmt.Errorf("%s is not a file of the volume", p)
	}
	e := entries[i]
	b := make([]byte, 0, e.size)
	buf := make([]byte, v.cluster)
	for c, steps := e.first, uint32(0); c >= 2 && int64(len(b)) < e.size; steps++ {
		if c >= v.clusters+2 || steps > v.clusters {
			return nil, 0, errors.New("a FAT file runs off its volume")
		}
		if _, err := v.r.ReadAt(buf, v.data+int64(c-2)*v.cluster); err != nil {
			return nil, 0, err
		}
		b = append(b, buf[:min(int64(len(buf)), e.size-int64(len(b)))]...)
		if c, err = v.next(c); err != nil {
			return nil, 0, err
		}
	}
	if int64(len(b)) < e.size {
		return nil, 0, fmt.Errorf("%s is shorter on the volume than its size", p)
	}
	return bytes.NewReader(b), e.size, nil
}

func fatListed(entries []fatEntry, dir string) []Entry {
	var out []Entry
	for _, e := range entries {
		if e.short != "." && e.short != ".." {
			out = append(out, Entry{Path: path.Join(dir, e.name()), Dir: e.dir, Size: e.size})
		}
	}
	return out
}

func splitPath(p string) []string {
	return slices.DeleteFunc(strings.Split(p, "/"), func(s string) bool { return s == "" || s == "." })
}
