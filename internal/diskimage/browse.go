package diskimage

import (
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"

	ntfs "www.velocidex.com/golang/go-ntfs/parser"
)

// ErrNoFileSystem means the partition holds no file system BombVault reads.
var ErrNoFileSystem = errors.New("BombVault can't read the file system of this partition")

// Entry is a file or folder of a volume, by its slash-separated path from
// the volume's root.
type Entry struct {
	Path string
	Dir  bool
	Size int64
}

// Volume is an NTFS file system inside a partition of an image.
type Volume struct {
	fs *ntfs.NTFSContext
}

// ntfsPage is the page size of the cache between NTFS and the image. Small
// pages suit the MFT records and index blocks a listing reads.
const ntfsPage = 4096

// OpenVolume opens the file system in the size bytes at off of r.
func OpenVolume(r io.ReaderAt, off, size int64) (_ *Volume, err error) {
	sr := io.NewSectionReader(r, off, size)
	boot := make([]byte, 11)
	if _, err := sr.ReadAt(boot, 0); err != nil {
		return nil, err
	}
	if string(boot[3:]) != "NTFS    " {
		return nil, ErrNoFileSystem
	}
	defer recoverAs(&err)
	paged, err := ntfs.NewPagedReader(sr, ntfsPage, 4096)
	if err != nil {
		return nil, err
	}
	fs, err := ntfs.GetNTFSContext(paged, 0)
	if err != nil {
		return nil, fmt.Errorf("read the NTFS volume: %w", err)
	}
	return &Volume{fs: fs}, nil
}

// recoverAs turns a panic of the NTFS parser over a damaged volume into an
// error.
func recoverAs(err *error) {
	if r := recover(); r != nil {
		*err = fmt.Errorf("the NTFS volume is damaged: %v", r)
	}
}

// Walk calls fn for every file and folder of the volume, each folder before
// what it holds. The files NTFS keeps for itself and alternate data streams
// are left out.
func (v *Volume) Walk(fn func(Entry) error) (err error) {
	defer recoverAs(&err)
	root, err := v.fs.GetMFT(5)
	if err != nil {
		return err
	}
	seen := map[int64]bool{5: true}
	var walk func(dir *ntfs.MFT_ENTRY, prefix string) error
	walk = func(dir *ntfs.MFT_ENTRY, prefix string) error {
		for _, info := range ntfs.ListDir(v.fs, dir) {
			if info.Name == "" || info.Name == "." || strings.Contains(info.Name, ":") || (prefix == "" && strings.HasPrefix(info.Name, "$")) {
				continue
			}
			p := path.Join(prefix, info.Name)
			if err := fn(Entry{Path: p, Dir: info.IsDir, Size: info.Size}); err != nil {
				return err
			}
			if !info.IsDir {
				continue
			}
			id, err := strconv.ParseInt(strings.SplitN(info.MFTId, "-", 2)[0], 10, 64)
			if err != nil || seen[id] {
				continue
			}
			seen[id] = true
			sub, err := v.fs.GetMFT(id)
			if err != nil {
				return fmt.Errorf("read folder %s: %w", p, err)
			}
			if err := walk(sub, p); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(root, "")
}

// Open returns the contents of the file at p and its size.
func (v *Volume) Open(p string) (_ io.Reader, _ int64, err error) {
	defer recoverAs(&err)
	if strings.Contains(p, ":") {
		return nil, 0, fmt.Errorf("%s names a stream, not a file", p)
	}
	root, err := v.fs.GetMFT(5)
	if err != nil {
		return nil, 0, err
	}
	entry, err := root.Open(v.fs, p)
	if err != nil {
		return nil, 0, fmt.Errorf("%s: %w", p, err)
	}
	var size int64 = -1
	for _, info := range ntfs.Stat(v.fs, entry) {
		if info.IsDir {
			return nil, 0, fmt.Errorf("%s is a folder", p)
		}
		if !strings.Contains(info.Name, ":") {
			size = info.Size
			break
		}
	}
	if size < 0 {
		return nil, 0, fmt.Errorf("%s has no contents", p)
	}
	data, err := ntfs.OpenStream(v.fs, entry, ntfs.ATTR_TYPE_DATA, ntfs.WILDCARD_STREAM_ID, "")
	if err != nil {
		return nil, 0, fmt.Errorf("%s: %w", p, err)
	}
	return io.NewSectionReader(data, 0, size), size, nil
}
