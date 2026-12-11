package diskimage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/Microsoft/go-winio"
)

// edgeUsed is how much of the start and end of a disk is always read: the
// partition table, and whatever a boot loader keeps before the first
// partition.
const edgeUsed = 1 << 20

// NewSource returns the Windows source. It keeps its working files, the ID
// of a live shadow set and copies of partitions outside it, in dir.
func NewSource(dir string) Source { return &vssSource{dir: dir} }

type vssSource struct {
	dir string
	mu  sync.Mutex
}

func (s *vssSource) marker() string { return filepath.Join(s.dir, "shadow-set") }

func (s *vssSource) List(context.Context) ([]Identity, error) {
	disks, err := listDisks()
	if err != nil {
		return nil, err
	}
	out := make([]Identity, len(disks))
	for i, d := range disks {
		out[i] = d.identity
	}
	return out, nil
}

// Describe reads the layout of the disk id names as it is now, without a
// shadow set.
func (s *vssSource) Describe(_ context.Context, id Identity) (Layout, error) {
	all, err := listDisks()
	if err != nil {
		return Layout{}, err
	}
	info, err := findDisk(all, id)
	if err != nil {
		return Layout{}, err
	}
	d, err := openWinDisk(info)
	if err != nil {
		return Layout{}, err
	}
	defer d.closeHandles() //nolint:errcheck // opened for reading only
	vols, err := volumesOn(map[int]bool{info.number: true})
	if err != nil {
		return Layout{}, err
	}
	classifyAll([]*winDisk{d}, vols)
	return d.layout, nil
}

// partKind says where a partition's bytes come from during a run.
type partKind int

const (
	fromLive   partKind = iota // the disk itself, as it is while read
	fromShadow                 // the volume's shadow copy
	fromCopy                   // a copy taken right after the shadow set
)

type part struct {
	Partition
	kind partKind
	vol  *volume
	src  io.ReaderAt
	size int64
	root string
}

// session is the shadow set and the copies all disks of one Open share. The
// last disk closed ends it.
type session struct {
	set   *shadowSet
	open  int
	files []*os.File
	mu    sync.Mutex
}

func (s *session) release() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.open--
	if s.open != 0 {
		return nil
	}
	var errs []error
	for _, f := range s.files {
		errs = append(errs, f.Close(), os.Remove(f.Name()))
	}
	if s.set != nil {
		errs = append(errs, s.set.delete())
	}
	return errors.Join(errs...)
}

func (s *vssSource) Open(ctx context.Context, ids []Identity) (_ []Disk, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.dir, 0o700); err != nil { //nolint:gosec // G703: the service picks its own folder
		return nil, err
	}
	if err := sweepShadowSets(s.marker()); err != nil {
		return nil, err
	}
	// Backup rights open System Volume Information on the shadow copies. A
	// process without them fails at the shadow set with a clearer reason.
	_ = winio.EnableProcessPrivileges([]string{"SeBackupPrivilege"})
	all, err := listDisks()
	if err != nil {
		return nil, err
	}
	sess := &session{}
	var disks []*winDisk
	defer func() {
		if err == nil {
			return
		}
		for _, d := range disks {
			_ = d.closeHandles()
		}
		sess.open = 1
		err = errors.Join(err, sess.release())
	}()
	numbers := map[int]bool{}
	for _, id := range ids {
		info, err := findDisk(all, id)
		if err != nil {
			return nil, err
		}
		if numbers[info.number] {
			return nil, fmt.Errorf("the disk %s is in the set twice", describe(id))
		}
		numbers[info.number] = true
		d, err := openWinDisk(info)
		if err != nil {
			return nil, err
		}
		d.sess = sess
		disks = append(disks, d)
	}
	vols, err := volumesOn(numbers)
	if err != nil {
		return nil, err
	}
	classifyAll(disks, vols)
	var shadowed []volume
	for _, d := range disks {
		for _, p := range d.parts {
			if p.kind == fromShadow {
				shadowed = append(shadowed, *p.vol)
			}
		}
	}
	if len(shadowed) > 0 {
		if err := checkShadowStorage(shadowed); err != nil {
			return nil, err
		}
		if sess.set, err = createShadowSet(shadowed, s.marker()); err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, d := range disks {
		if err := d.attach(sess, s.dir); err != nil {
			return nil, err
		}
	}
	out := make([]Disk, len(disks))
	for i, d := range disks {
		out[i] = d
	}
	sess.open = len(disks)
	return out, nil
}

// classify fills in what the volume on a partition says about it and
// decides where its bytes come from.
func classify(p *part, sysVol string) {
	if p.vol != nil {
		if p.FS == "" {
			p.FS = p.vol.fs
		}
		p.Label = p.vol.label
		p.Mount = mountName(p.vol.mounts)
		if strings.EqualFold(p.vol.path, sysVol) {
			p.Role = RoleSystem
		}
	}
	switch {
	case p.Role == RoleESP || p.Role == RoleRecovery:
		// VSS takes no FAT system partition, and a recovery partition has
		// too little free space for the changes a shadow copy keeps; both
		// are small and rarely written, so a checked copy stands in.
		p.kind = fromCopy
	case p.vol != nil && (p.vol.fs == "ntfs" || p.vol.fs == "refs"):
		p.kind = fromShadow
	default:
		p.kind = fromLive
	}
}

// mountName is the drive letter of a volume, or its folder when it has none.
func mountName(mounts []string) string {
	if i := slices.IndexFunc(mounts, func(m string) bool { return len(m) == 3 }); i >= 0 {
		return mounts[i][:2]
	}
	if len(mounts) > 0 {
		return strings.TrimSuffix(mounts[0], `\`)
	}
	return ""
}

type winDisk struct {
	number int
	iface  string
	live   *sectorReader
	layout Layout
	parts  []part
	sess   *session

	usedOnce sync.Once
	used     []Range
	usedErr  error

	closeOnce sync.Once
	closeErr  error
}

// openWinDisk opens a disk for reading and reads its partition table.
func openWinDisk(info diskInfo) (*winDisk, error) {
	sector := max(info.identity.Sector, 512)
	live, err := openSectorReader(physicalDrive(info.number), sector)
	if err != nil {
		return nil, err
	}
	l, err := ReadLayout(live, info.identity)
	if err == nil && l.Scheme == SchemeRaw {
		err = errUnsupported("this disk has no partition table")
	}
	if err == nil {
		err = checkSupported(l.Partitions)
	}
	if err != nil {
		_ = live.Close()
		return nil, err
	}
	d := &winDisk{number: info.number, iface: info.iface, live: live, layout: l}
	for _, p := range l.Partitions {
		boot := make([]byte, 512)
		if _, err := live.ReadAt(boot, p.Start); err == nil {
			p.FS, p.FSUUID, p.BitLocker = bootSectorFS(boot)
		}
		d.parts = append(d.parts, part{Partition: p, size: p.Size})
	}
	return d, nil
}

// classifyAll matches the volumes to the partitions of disks and fills in
// what Windows knows about them.
func classifyAll(disks []*winDisk, vols []volume) {
	sysVol, _ := systemVolume()
	for _, d := range disks {
		d.layout.Partitions = d.layout.Partitions[:0]
		for i := range d.parts {
			p := &d.parts[i]
			for j := range vols {
				if vols[j].disk == d.number && vols[j].start == p.Start {
					p.vol = &vols[j]
				}
			}
			classify(p, sysVol)
			d.layout.Partitions = append(d.layout.Partitions, p.Partition)
		}
		if slices.ContainsFunc(d.layout.Partitions, func(p Partition) bool { return p.Role == RoleSystem }) {
			d.layout.System = systemFacts(d.layout.Partitions, d.iface)
		}
	}
}

// attach opens each partition's source once the shadow set exists and
// takes the copies.
func (d *winDisk) attach(sess *session, dir string) error {
	for i := range d.parts {
		p := &d.parts[i]
		switch p.kind {
		case fromShadow:
			dev := sess.set.devices[p.vol.path]
			r, err := openSectorReader(dev, d.layout.Identity.Sector)
			if err != nil {
				return fmt.Errorf("open the shadow copy of %s: %w", p.vol.name(), err)
			}
			p.src, p.size, p.root = r, min(r.size, p.Size), dev
		case fromCopy:
			f, err := os.CreateTemp(dir, "partition-*")
			if err != nil {
				return err
			}
			sess.files = append(sess.files, f)
			if err := copyPartition(d.live, p, f); err != nil {
				return fmt.Errorf("copy partition %d of %s: %w", p.Index, describe(d.layout.Identity), err)
			}
			p.src = f
		default:
			p.src = io.NewSectionReader(d.live, p.Start, p.Size)
		}
	}
	return nil
}

// copyPartition copies a partition outside the shadow set. Nothing else can
// write to a locked volume, so one pass does; a volume in use is copied until
// it holds still.
func copyPartition(live io.ReaderAt, p *part, dst io.WriterAt) error {
	if p.vol != nil {
		if unlock, err := lockVolume(p.vol.device()); err == nil {
			defer unlock()
			return copyRange(live, p.Start, p.Size, dst)
		}
	}
	return copyStable(live, p.Start, p.Size, dst)
}

func (d *winDisk) Layout() Layout { return d.layout }

func (d *winDisk) Used(ctx context.Context) ([]Range, error) {
	d.usedOnce.Do(func() { d.used, d.usedErr = d.scanUsed(ctx) })
	return slices.Clone(d.used), d.usedErr
}

func (d *winDisk) scanUsed(ctx context.Context) ([]Range, error) {
	size := d.layout.Identity.Size
	used := []Range{{Off: 0, Len: min(edgeUsed, size)}, {Off: max(size-edgeUsed, 0), Len: min(edgeUsed, size)}}
	for _, p := range d.parts {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if p.kind == fromShadow && p.vol.fs == "ntfs" {
			r, err := ntfsUsed(p.src.(*sectorReader), p.root, p.Start, p.Size)
			if err != nil {
				return nil, d.readErr(&p, fmt.Errorf("find the used space of %s: %w", p.vol.name(), err))
			}
			used = append(used, r...)
			continue
		}
		used = append(used, Range{Off: p.Start, Len: p.Size})
	}
	return clip(normalize(used), 0, size), nil
}

// readErr turns a failed read of a shadow copy into ShadowLostError when
// the snapshot is gone.
func (d *winDisk) readErr(p *part, err error) error {
	if p.kind == fromShadow && !d.sess.set.alive(p.vol.path) {
		return &ShadowLostError{Volume: p.vol.name()}
	}
	return err
}

// ReadAt reads the disk as it was when the shadow set was made: shadowed
// partitions from their shadow copies, copied ones from their copies, and
// the rest from the disk itself.
func (d *winDisk) ReadAt(b []byte, off int64) (int, error) {
	size := d.layout.Identity.Size
	done := 0
	for done < len(b) && off+int64(done) < size {
		pos := off + int64(done)
		p, next := d.partAt(pos)
		if p == nil {
			n, err := d.live.ReadAt(b[done:done+int(min(int64(len(b)-done), next-pos))], pos)
			done += n
			if err != nil {
				return done, err
			}
			continue
		}
		n, err := p.readAt(b[done:], pos-p.Start)
		done += n
		if err != nil {
			return done, d.readErr(p, err)
		}
	}
	if done < len(b) {
		return done, io.EOF
	}
	return done, nil
}

// readAt reads from offset rel of the partition up to its end. Bytes past
// the end of its source, where a volume is shorter than its partition, read
// as zeros.
func (p *part) readAt(b []byte, rel int64) (int, error) {
	b = b[:min(int64(len(b)), p.Size-rel)]
	n := 0
	if rel < p.size {
		var err error
		n, err = p.src.ReadAt(b[:min(int64(len(b)), p.size-rel)], rel)
		if err != nil && (!errors.Is(err, io.EOF) || n == 0) {
			return n, err
		}
	}
	clear(b[n:])
	return len(b), nil
}

// partAt returns the partition that holds pos, or nil and where the next
// partition starts.
func (d *winDisk) partAt(pos int64) (*part, int64) {
	next := d.layout.Identity.Size
	for i := range d.parts {
		p := &d.parts[i]
		if pos >= p.Start && pos < p.Start+p.Size {
			return p, 0
		}
		if p.Start > pos {
			next = min(next, p.Start)
		}
	}
	return nil, next
}

func (d *winDisk) Close() error {
	d.closeOnce.Do(func() { d.closeErr = errors.Join(d.closeHandles(), d.sess.release()) })
	return d.closeErr
}

// closeHandles closes what the disk opened itself; the copies belong to
// the session.
func (d *winDisk) closeHandles() error {
	errs := []error{d.live.Close()}
	for _, p := range d.parts {
		if r, ok := p.src.(*sectorReader); ok {
			errs = append(errs, r.Close())
		}
	}
	return errors.Join(errs...)
}
