package linuxdisk

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// ErrNeedsRecovery reports an ext4 file system whose journal still holds
// transactions, so its bitmaps on disk may miss blocks in use.
var ErrNeedsRecovery = errors.New("the ext4 journal needs recovery")

const (
	ext4Magic = 0xEF53

	ext4CompatSparseSuper2 = 0x200
	ext4IncompatRecover    = 0x4
	ext4IncompatJournalDev = 0x8
	ext4IncompatMetaBG     = 0x10
	ext4Incompat64Bit      = 0x80
	ext4RoCompatSparse     = 0x1
	ext4RoCompatBigalloc   = 0x200

	ext4BlockUninit = 0x2
	ext4JournalIno  = 8
)

type ext4Super struct {
	blocks          uint64
	firstDataBlock  uint64
	blockSize       uint64
	clusterSize     uint64
	blocksPerGroup  uint64
	clusterPerGroup uint64
	inodesPerGroup  uint64
	inodeSize       uint64
	compat          uint32
	incompat        uint32
	roCompat        uint32
	reservedGDT     uint64
	descSize        uint64
	firstMetaBG     uint64
	journalInum     uint32
	backupBGs       [2]uint32
}

type ext4Group struct {
	blockBitmap uint64
	inodeBitmap uint64
	inodeTable  uint64
	flags       uint16
}

// Ext4Used lists the byte ranges of the ext4 file system in r that hold
// data, relative to its start, from the block group bitmaps. Metadata counts
// as data, and so does a group whose bitmap was never written beyond its
// metadata. A journal that still holds transactions gives ErrNeedsRecovery.
func Ext4Used(r io.ReaderAt) ([]Range, error) {
	sb, err := readExt4Super(r)
	if err != nil {
		return nil, err
	}
	groups := (sb.blocks - sb.firstDataBlock + sb.blocksPerGroup - 1) / sb.blocksPerGroup
	gds, err := readExt4Groups(r, sb, groups)
	if err != nil {
		return nil, err
	}
	if sb.incompat&ext4IncompatRecover != 0 {
		if err := checkExt4Journal(r, sb, gds); err != nil {
			return nil, err
		}
	}
	bs := int64(sb.blockSize) //nolint:gosec // G115: readExt4Super caps the block size at 64 KiB
	var used []Range
	block := func(b, n uint64) {
		used = append(used, Range{Off: int64(b) * bs, Len: int64(n) * bs}) //nolint:gosec // G115: block numbers have 48 bits
	}
	// Everything up to the end of the primary descriptors and the room kept
	// to grow them.
	block(0, sb.firstDataBlock+1+descBlocks(sb, groups)+sb.reservedGDT)
	itable := (sb.inodesPerGroup*sb.inodeSize + sb.blockSize - 1) / sb.blockSize
	for g := range groups {
		if hasExt4Super(sb, g) {
			block(sb.firstDataBlock+g*sb.blocksPerGroup, 1+descBlocks(sb, groups)+sb.reservedGDT)
		}
		gd := gds[g]
		block(gd.blockBitmap, 1)
		block(gd.inodeBitmap, 1)
		block(gd.inodeTable, itable)
	}
	if sb.incompat&ext4IncompatMetaBG != 0 {
		for i := sb.firstMetaBG; i < descBlocks(sb, groups); i++ {
			block(metaBGDescBlock(sb, i), 1)
		}
	}
	bitmap := make([]byte, sb.blockSize)
	perCluster := sb.clusterSize / sb.blockSize
	for g := range groups {
		gd := gds[g]
		if gd.flags&ext4BlockUninit != 0 {
			continue
		}
		if _, err := r.ReadAt(bitmap, int64(gd.blockBitmap)*bs); err != nil { //nolint:gosec // G115: block numbers have 48 bits
			return nil, fmt.Errorf("block bitmap of group %d: %w", g, err)
		}
		first := sb.firstDataBlock + g*sb.blocksPerGroup
		run := int64(-1)
		flush := func(end uint64) {
			if run >= 0 {
				block(first+uint64(run)*perCluster, (end-uint64(run))*perCluster)
				run = -1
			}
		}
		n := min(sb.clusterPerGroup, uint64(len(bitmap))*8)
		for c := range n {
			if first+c*perCluster >= sb.blocks {
				flush(c)
				break
			}
			if bitmap[c/8]&(1<<(c%8)) != 0 {
				if run < 0 {
					run = int64(c)
				}
			} else {
				flush(c)
			}
		}
		flush(n)
	}
	return clip(merge(used), int64(sb.blocks)*bs), nil //nolint:gosec // G115: block counts have 48 bits
}

func readExt4Super(r io.ReaderAt) (ext4Super, error) {
	b := make([]byte, 1024)
	if _, err := r.ReadAt(b, 1024); err != nil {
		return ext4Super{}, fmt.Errorf("ext4 superblock: %w", err)
	}
	le := binary.LittleEndian
	if le.Uint16(b[56:]) != ext4Magic {
		return ext4Super{}, errors.New("no ext4 superblock")
	}
	sb := ext4Super{
		blocks:          uint64(le.Uint32(b[4:])),
		firstDataBlock:  uint64(le.Uint32(b[20:])),
		blockSize:       1024 << le.Uint32(b[24:]),
		clusterSize:     1024 << le.Uint32(b[28:]),
		blocksPerGroup:  uint64(le.Uint32(b[32:])),
		clusterPerGroup: uint64(le.Uint32(b[36:])),
		inodesPerGroup:  uint64(le.Uint32(b[40:])),
		inodeSize:       128,
		compat:          le.Uint32(b[92:]),
		incompat:        le.Uint32(b[96:]),
		roCompat:        le.Uint32(b[100:]),
		reservedGDT:     uint64(le.Uint16(b[206:])),
		journalInum:     le.Uint32(b[224:]),
		descSize:        32,
		firstMetaBG:     uint64(le.Uint32(b[260:])),
		backupBGs:       [2]uint32{le.Uint32(b[588:]), le.Uint32(b[592:])},
	}
	if le.Uint32(b[76:]) >= 1 {
		sb.inodeSize = uint64(le.Uint16(b[88:]))
	}
	if sb.incompat&ext4Incompat64Bit != 0 {
		sb.blocks |= uint64(le.Uint32(b[336:])) << 32
		if ds := uint64(le.Uint16(b[254:])); ds >= 64 {
			sb.descSize = ds
		}
	}
	if sb.roCompat&ext4RoCompatBigalloc == 0 {
		sb.clusterSize = sb.blockSize
		sb.clusterPerGroup = sb.blocksPerGroup
	}
	if sb.blockSize < 1024 || sb.blockSize > 64<<10 || sb.blocksPerGroup == 0 || sb.clusterSize < sb.blockSize || sb.inodeSize == 0 {
		return ext4Super{}, errors.New("ext4 superblock with impossible geometry")
	}
	if sb.incompat&ext4IncompatJournalDev != 0 {
		return ext4Super{}, errors.New("an ext4 journal device holds no files")
	}
	return sb, nil
}

func descBlocks(sb ext4Super, groups uint64) uint64 {
	per := sb.blockSize / sb.descSize
	return (groups + per - 1) / per
}

// metaBGDescBlock is where descriptor block i lies when the file system
// spreads them over its meta block groups: in the first group of each.
func metaBGDescBlock(sb ext4Super, i uint64) uint64 {
	g := i * (sb.blockSize / sb.descSize)
	b := sb.firstDataBlock + g*sb.blocksPerGroup
	if hasExt4Super(sb, g) {
		b++
	}
	return b
}

func descBlock(sb ext4Super, i uint64) uint64 {
	if sb.incompat&ext4IncompatMetaBG != 0 && i >= sb.firstMetaBG {
		return metaBGDescBlock(sb, i)
	}
	return sb.firstDataBlock + 1 + i
}

func readExt4Groups(r io.ReaderAt, sb ext4Super, groups uint64) ([]ext4Group, error) {
	le := binary.LittleEndian
	per := sb.blockSize / sb.descSize
	buf := make([]byte, sb.blockSize)
	out := make([]ext4Group, groups)
	for i := range descBlocks(sb, groups) {
		if _, err := r.ReadAt(buf, int64(descBlock(sb, i)*sb.blockSize)); err != nil { //nolint:gosec // G115: block numbers have 48 bits
			return nil, fmt.Errorf("group descriptors: %w", err)
		}
		for j := range per {
			g := i*per + j
			if g >= groups {
				break
			}
			d := buf[j*sb.descSize:]
			gd := ext4Group{
				blockBitmap: uint64(le.Uint32(d[0:])),
				inodeBitmap: uint64(le.Uint32(d[4:])),
				inodeTable:  uint64(le.Uint32(d[8:])),
				flags:       le.Uint16(d[18:]),
			}
			if sb.descSize >= 64 {
				gd.blockBitmap |= uint64(le.Uint32(d[32:])) << 32
				gd.inodeBitmap |= uint64(le.Uint32(d[36:])) << 32
				gd.inodeTable |= uint64(le.Uint32(d[40:])) << 32
			}
			if gd.blockBitmap >= sb.blocks || gd.inodeBitmap >= sb.blocks || gd.inodeTable >= sb.blocks {
				return nil, fmt.Errorf("group %d points past the end of the file system", g)
			}
			out[g] = gd
		}
	}
	return out, nil
}

// hasExt4Super tells whether group g carries a copy of the superblock and
// the descriptors.
func hasExt4Super(sb ext4Super, g uint64) bool {
	if g == 0 {
		return true
	}
	if sb.compat&ext4CompatSparseSuper2 != 0 {
		return g == uint64(sb.backupBGs[0]) || g == uint64(sb.backupBGs[1])
	}
	if sb.roCompat&ext4RoCompatSparse == 0 || g == 1 {
		return true
	}
	for _, base := range []uint64{3, 5, 7} {
		n := base
		for n < g {
			n *= base
		}
		if n == g {
			return true
		}
	}
	return false
}

// checkExt4Journal reads the journal's superblock. A journal whose log
// starts at block 0 holds nothing to replay: the file system was frozen or
// cleanly unmounted with the flag still set, as on a snapshot of a mounted
// one.
func checkExt4Journal(r io.ReaderAt, sb ext4Super, gds []ext4Group) error {
	if sb.journalInum != ext4JournalIno {
		return ErrNeedsRecovery
	}
	idx := uint64(ext4JournalIno - 1)
	g := idx / sb.inodesPerGroup
	if g >= uint64(len(gds)) {
		return ErrNeedsRecovery
	}
	inode := make([]byte, sb.inodeSize)
	off := gds[g].inodeTable*sb.blockSize + (idx%sb.inodesPerGroup)*sb.inodeSize
	if _, err := r.ReadAt(inode, int64(off)); err != nil { //nolint:gosec // G115: block numbers have 48 bits
		return fmt.Errorf("journal inode: %w", err)
	}
	le := binary.LittleEndian
	const extents = 0x80000
	if le.Uint32(inode[32:])&extents == 0 {
		// Old block maps: the first direct block holds the journal superblock.
		return checkJournalSuper(r, sb, uint64(le.Uint32(inode[40:])))
	}
	hdr := inode[40:]
	if le.Uint16(hdr[0:]) != 0xF30A || le.Uint16(hdr[2:]) == 0 || le.Uint16(hdr[6:]) != 0 {
		return ErrNeedsRecovery
	}
	ext := hdr[12:]
	if le.Uint32(ext[0:]) != 0 {
		return ErrNeedsRecovery
	}
	start := uint64(le.Uint16(ext[6:]))<<32 | uint64(le.Uint32(ext[8:]))
	return checkJournalSuper(r, sb, start)
}

func checkJournalSuper(r io.ReaderAt, sb ext4Super, block uint64) error {
	if block == 0 || block >= sb.blocks {
		return ErrNeedsRecovery
	}
	b := make([]byte, 32)
	if _, err := r.ReadAt(b, int64(block*sb.blockSize)); err != nil { //nolint:gosec // G115: block numbers have 48 bits
		return fmt.Errorf("journal superblock: %w", err)
	}
	be := binary.BigEndian
	if be.Uint32(b[0:]) != 0xC03B3998 {
		return ErrNeedsRecovery
	}
	if be.Uint32(b[28:]) != 0 {
		return ErrNeedsRecovery
	}
	return nil
}
