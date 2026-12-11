package diskimage

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
)

// Ext4 is an ext2, ext3 or ext4 file system inside a partition of an image,
// read far enough to find files and folders by their path.
type Ext4 struct {
	r         io.ReaderAt
	off       int64
	block     int64
	inodeSize int64
	perGroup  int64
	groups    int64
	descSize  int64
	descAt    int64
	uuid      [16]byte
	label     string
}

// ext4Inode is the part of an inode a lookup needs.
type ext4Inode struct {
	mode  uint16
	size  int64
	flags uint32
	block [60]byte
}

const (
	ext4ModeDir  = 0x4000
	ext4ModeLink = 0xA000
	ext4ModeMask = 0xF000

	ext4FlagExtents = 0x80000
	ext4FlagInline  = 0x10000000

	ext4Incompat64Bit = 0x80

	// ext4MaxFolder caps what a folder listing reads, and ext4MaxLinks how
	// many symbolic links a lookup follows before it gives up on a loop.
	ext4MaxFolder = 16 << 20
	ext4MaxLinks  = 8
)

var errBadExt4 = errors.New("the ext4 file system is damaged")

// OpenExt4 opens the file system in the size bytes at off of r.
func OpenExt4(r io.ReaderAt, off, size int64) (*Ext4, error) {
	sb := make([]byte, 1024)
	if _, err := r.ReadAt(sb, off+1024); err != nil {
		return nil, err
	}
	if binary.LittleEndian.Uint16(sb[0x38:]) != 0xEF53 {
		return nil, ErrNoFileSystem
	}
	logBlock := binary.LittleEndian.Uint32(sb[0x18:])
	if logBlock > 6 {
		return nil, errBadExt4
	}
	v := &Ext4{r: r, off: off, block: 1024 << logBlock, inodeSize: 128, descSize: 32}
	blocks := int64(binary.LittleEndian.Uint32(sb[0x04:]))
	incompat := binary.LittleEndian.Uint32(sb[0x60:])
	if incompat&ext4Incompat64Bit != 0 {
		blocks |= int64(binary.LittleEndian.Uint32(sb[0x150:])) << 32
		v.descSize = max(int64(binary.LittleEndian.Uint16(sb[0xFE:])), 32)
	}
	if binary.LittleEndian.Uint32(sb[0x4C:]) >= 1 {
		v.inodeSize = int64(binary.LittleEndian.Uint16(sb[0x58:]))
	}
	firstData := int64(binary.LittleEndian.Uint32(sb[0x14:]))
	blocksPerGroup := int64(binary.LittleEndian.Uint32(sb[0x20:]))
	v.perGroup = int64(binary.LittleEndian.Uint32(sb[0x28:]))
	if blocksPerGroup == 0 || v.perGroup == 0 || v.inodeSize < 128 || v.inodeSize > v.block ||
		blocks <= firstData || blocks > size/v.block {
		return nil, errBadExt4
	}
	v.groups = (blocks - firstData + blocksPerGroup - 1) / blocksPerGroup
	v.descAt = (firstData + 1) * v.block
	copy(v.uuid[:], sb[0x68:0x78])
	v.label = cString(sb[0x78:0x88])
	return v, nil
}

// UUID is the file system's UUID the way fstab writes it.
func (v *Ext4) UUID() string { return formatUUID(v.uuid[:]) }

// Label is the file system's label.
func (v *Ext4) Label() string { return v.label }

// ReadFile returns the contents of the file at p, up to limit bytes.
func (v *Ext4) ReadFile(p string, limit int64) ([]byte, error) {
	in, err := v.lookup(p, true)
	if err != nil {
		return nil, err
	}
	if in.mode&ext4ModeMask == ext4ModeDir {
		return nil, fmt.Errorf("%s is a folder", p)
	}
	return v.read(in, limit)
}

// Names returns the names in the folder at p, links included.
func (v *Ext4) Names(p string) ([]string, error) {
	in, err := v.lookup(p, true)
	if err != nil {
		return nil, err
	}
	entries, err := v.folder(in)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.name != "." && e.name != ".." {
			names = append(names, e.name)
		}
	}
	return names, nil
}

func (v *Ext4) inode(n uint32) (ext4Inode, error) {
	idx := int64(n) - 1
	group := idx / v.perGroup
	if n == 0 || group >= v.groups {
		return ext4Inode{}, errBadExt4
	}
	d := make([]byte, v.descSize)
	if _, err := v.r.ReadAt(d, v.off+v.descAt+group*v.descSize); err != nil {
		return ext4Inode{}, err
	}
	table := int64(binary.LittleEndian.Uint32(d[8:]))
	if v.descSize >= 64 {
		table |= int64(binary.LittleEndian.Uint32(d[0x28:])) << 32
	}
	b := make([]byte, 128)
	if _, err := v.r.ReadAt(b, v.off+table*v.block+idx%v.perGroup*v.inodeSize); err != nil {
		return ext4Inode{}, err
	}
	in := ext4Inode{
		mode:  binary.LittleEndian.Uint16(b[0:]),
		size:  int64(binary.LittleEndian.Uint32(b[4:])) | int64(binary.LittleEndian.Uint32(b[0x6C:]))<<32,
		flags: binary.LittleEndian.Uint32(b[0x20:]),
	}
	copy(in.block[:], b[0x28:0x64])
	return in, nil
}

// lookup finds the inode at the slash-separated path p, following symbolic
// links on the way and, when follow is set, at its end.
func (v *Ext4) lookup(p string, follow bool) (ext4Inode, error) {
	dirs := []uint32{2}
	todo := strings.Split(p, "/")
	for links := 0; len(todo) > 0; {
		name := todo[0]
		todo = todo[1:]
		switch name {
		case "", ".":
			continue
		case "..":
			if len(dirs) > 1 {
				dirs = dirs[:len(dirs)-1]
			}
			continue
		}
		dir, err := v.inode(dirs[len(dirs)-1])
		if err != nil {
			return ext4Inode{}, err
		}
		if dir.mode&ext4ModeMask != ext4ModeDir {
			return ext4Inode{}, fmt.Errorf("%s: %w", p, fs.ErrNotExist)
		}
		entries, err := v.folder(dir)
		if err != nil {
			return ext4Inode{}, err
		}
		var n uint32
		for _, e := range entries {
			if e.name == name {
				n = e.inode
				break
			}
		}
		if n == 0 {
			return ext4Inode{}, fmt.Errorf("%s: %w", p, fs.ErrNotExist)
		}
		in, err := v.inode(n)
		if err != nil {
			return ext4Inode{}, err
		}
		if in.mode&ext4ModeMask == ext4ModeLink && (len(todo) > 0 || follow) {
			if links++; links > ext4MaxLinks {
				return ext4Inode{}, fmt.Errorf("%s: too many symbolic links", p)
			}
			target, err := v.linkTarget(in)
			if err != nil {
				return ext4Inode{}, err
			}
			if path.IsAbs(target) {
				dirs = dirs[:1]
			}
			todo = append(strings.Split(target, "/"), todo...)
			continue
		}
		dirs = append(dirs, n)
	}
	return v.inode(dirs[len(dirs)-1])
}

// linkTarget is where a symbolic link points. A short target lives in the
// inode itself.
func (v *Ext4) linkTarget(in ext4Inode) (string, error) {
	if in.size < 60 && in.flags&(ext4FlagExtents|ext4FlagInline) == 0 {
		return string(in.block[:in.size]), nil
	}
	b, err := v.read(in, 4096)
	return string(b), err
}

type ext4Entry struct {
	inode uint32
	name  string
}

// folder reads the entries of a folder. Hashed folders keep their entries
// in the same linear blocks, so one pass over the data finds them all.
func (v *Ext4) folder(in ext4Inode) ([]ext4Entry, error) {
	b, err := v.read(in, ext4MaxFolder)
	if err != nil {
		return nil, err
	}
	var out []ext4Entry
	for pos := 0; pos+8 <= len(b); {
		n := binary.LittleEndian.Uint32(b[pos:])
		rec := int(binary.LittleEndian.Uint16(b[pos+4:]))
		nameLen := int(b[pos+6])
		if rec < 8 || pos+rec > len(b) || 8+nameLen > rec {
			return nil, errBadExt4
		}
		if n != 0 && nameLen > 0 {
			out = append(out, ext4Entry{inode: n, name: string(b[pos+8 : pos+8+nameLen])})
		}
		pos += rec
	}
	return out, nil
}

// ext4Extent maps length blocks of a file from logical on to physical.
type ext4Extent struct {
	logical, physical, length int64
}

// read returns up to limit bytes of an inode's data, with zeros for holes.
func (v *Ext4) read(in ext4Inode, limit int64) ([]byte, error) {
	if in.flags&ext4FlagInline != 0 {
		return nil, errors.New("the file keeps its data inline, which this reader does not handle")
	}
	n := min(in.size, limit)
	if n < 0 {
		return nil, errBadExt4
	}
	var extents []ext4Extent
	var err error
	if in.flags&ext4FlagExtents != 0 {
		extents, err = v.extents(in.block[:], 0)
	} else {
		extents, err = v.mapped(in.block[:], (n+v.block-1)/v.block)
	}
	if err != nil {
		return nil, err
	}
	out := make([]byte, n)
	for _, e := range extents {
		start := e.logical * v.block
		if start >= n {
			continue
		}
		end := min(start+e.length*v.block, n)
		if _, err := v.r.ReadAt(out[start:end], v.off+e.physical*v.block); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// extents walks an extent tree node, the one in the inode at depth 0.
func (v *Ext4) extents(node []byte, depth int) ([]ext4Extent, error) {
	if len(node) < 12 || binary.LittleEndian.Uint16(node) != 0xF30A || depth > 5 {
		return nil, errBadExt4
	}
	count := int(binary.LittleEndian.Uint16(node[2:]))
	leaf := binary.LittleEndian.Uint16(node[6:]) == 0
	if 12+count*12 > len(node) {
		return nil, errBadExt4
	}
	var out []ext4Extent
	for i := range count {
		e := node[12+i*12:]
		if leaf {
			length := int64(binary.LittleEndian.Uint16(e[4:]))
			if length > 32768 {
				continue // unwritten, so it reads as zeros
			}
			physical := int64(binary.LittleEndian.Uint16(e[6:]))<<32 | int64(binary.LittleEndian.Uint32(e[8:]))
			out = append(out, ext4Extent{logical: int64(binary.LittleEndian.Uint32(e)), physical: physical, length: length})
			continue
		}
		child := int64(binary.LittleEndian.Uint16(e[8:]))<<32 | int64(binary.LittleEndian.Uint32(e[4:]))
		b := make([]byte, v.block)
		if _, err := v.r.ReadAt(b, v.off+child*v.block); err != nil {
			return nil, err
		}
		sub, err := v.extents(b, depth+1)
		if err != nil {
			return nil, err
		}
		out = append(out, sub...)
	}
	return out, nil
}

// mapped reads the block map of an ext2 or ext3 inode for its first count
// blocks: twelve direct blocks, then one, two and three levels of indirect
// blocks.
func (v *Ext4) mapped(block []byte, count int64) ([]ext4Extent, error) {
	var out []ext4Extent
	var logical int64
	add := func(physical int64) {
		if physical != 0 {
			out = append(out, ext4Extent{logical: logical, physical: physical, length: 1})
		}
		logical++
	}
	var walk func(physical int64, level int) error
	walk = func(physical int64, level int) error {
		if level == 0 {
			add(physical)
			return nil
		}
		per := v.block / 4
		span := int64(1)
		for range level - 1 {
			span *= per
		}
		if physical == 0 {
			logical += per * span
			return nil
		}
		b := make([]byte, v.block)
		if _, err := v.r.ReadAt(b, v.off+physical*v.block); err != nil {
			return err
		}
		for i := int64(0); i < per && logical < count; i++ {
			if err := walk(int64(binary.LittleEndian.Uint32(b[i*4:])), level-1); err != nil {
				return err
			}
		}
		return nil
	}
	for i := range 15 {
		if logical >= count {
			break
		}
		level := max(i-11, 0)
		if err := walk(int64(binary.LittleEndian.Uint32(block[i*4:])), level); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// formatUUID writes 16 bytes as a lower-case UUID.
func formatUUID(b []byte) string {
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// cString is b up to its first zero byte.
func cString(b []byte) string {
	if i := strings.IndexByte(string(b), 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}
