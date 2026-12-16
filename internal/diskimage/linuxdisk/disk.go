package linuxdisk

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// swapHeader is what a block image keeps of swap: the page with its UUID
// and label, rounded up for large pages.
const swapHeader = 64 << 10

// Views are what a disk image reads from. Disk is the whole disk as it is;
// Snapshots and Raw show parts of it as they stood when the run began.
type Views struct {
	Disk io.ReaderAt
	// Snapshots holds the snapshot of each busy logical volume by device name.
	Snapshots map[string]io.ReaderAt
	// Raw holds the checked copy of each mounted boot partition.
	Raw map[string]io.ReaderAt
	// Map lists the used ranges of an unmounted file system that only
	// partclone understands; nil reads such file systems whole.
	Map func(ctx context.Context, device, fstype string) ([]Range, error)
	// Close releases the views.
	Close func() error
}

// Disk is one disk of a Linux disk set at the moment of its plan.
type Disk struct {
	stack    Stack
	plan     Plan
	dev      Device
	views    Views
	overlays []overlay
	layout   diskimage.Layout
}

type overlay struct {
	off, len int64
	r        io.ReaderAt
	at       int64
}

// NewDisk opens the disk called name of stack s for reading by plan p.
func NewDisk(s Stack, p Plan, name string, v Views) (*Disk, error) {
	dev, ok := s.Device(name)
	if !ok || dev.Kind != KindDisk {
		return nil, fmt.Errorf("%s is not a disk of the set", name)
	}
	d := &Disk{stack: s, plan: p, dev: dev, views: v}
	for _, part := range s.Children(name) {
		if r, ok := v.Raw[part.Name]; ok {
			d.overlays = append(d.overlays, overlay{off: part.Start, len: part.Size, r: r})
		}
	}
	for lvDev, r := range v.Snapshots {
		lv, g, ok := s.volume(lvDev)
		if !ok {
			continue
		}
		for _, seg := range lv.Segments {
			if start, ok := d.pvStart(g, seg.PV); ok {
				d.overlays = append(d.overlays, overlay{off: start + seg.PVOff, len: seg.Len, r: r, at: seg.LVOff})
			}
		}
	}
	slices.SortFunc(d.overlays, func(a, b overlay) int { return int(a.off - b.off) })
	layout, err := d.buildLayout()
	if err != nil {
		return nil, err
	}
	d.layout = layout
	return d, nil
}

// pvStart is where the physical volume device of group g begins on this
// disk, when it lies on it.
func (d *Disk) pvStart(g VolumeGroup, pv string) (int64, bool) {
	if pv == d.dev.Name {
		return 0, true
	}
	for _, part := range d.stack.Children(d.dev.Name) {
		if part.Name == pv && part.Kind == KindPart {
			return part.Start, true
		}
	}
	return 0, false
}

// volume finds the logical volume with the device name dev.
func (s *Stack) volume(dev string) (LogicalVolume, VolumeGroup, bool) {
	for _, g := range s.Groups {
		for _, lv := range g.LVs {
			if lv.Device == dev {
				return lv, g, true
			}
		}
	}
	return LogicalVolume{}, VolumeGroup{}, false
}

// ReadAt reads the disk, taking each part from the view that shows it as it
// stood.
func (d *Disk) ReadAt(p []byte, off int64) (int, error) {
	n := 0
	for n < len(p) {
		cur := off + int64(n)
		want := p[n:]
		src := d.views.Disk
		srcOff := cur
		for _, o := range d.overlays {
			switch {
			case cur >= o.off && cur < o.off+o.len:
				src, srcOff = o.r, o.at+cur-o.off
				want = want[:min(int64(len(want)), o.off+o.len-cur)]
			case o.off > cur && o.off < cur+int64(len(want)):
				want = want[:o.off-cur]
			}
		}
		m, err := src.ReadAt(want, srcOff)
		n += m
		if err != nil && (!errors.Is(err, io.EOF) || m != len(want)) {
			return n, err
		}
	}
	return n, nil
}

// SetFiles sets the records the disk's layout carries.
func (d *Disk) SetFiles(files map[string][]byte) { d.layout.Files = files }

// Layout returns the table and the records of the disk.
func (d *Disk) Layout() diskimage.Layout { return d.layout }

// Close releases the views the disk reads from.
func (d *Disk) Close() error {
	if d.views.Close != nil {
		return d.views.Close()
	}
	return nil
}

func (d *Disk) buildLayout() (diskimage.Layout, error) {
	dev := d.dev
	sector := max(dev.LogSec, 512)
	l := diskimage.Layout{
		Identity: diskimage.Identity{
			Serial: dev.Serial, Model: dev.Model, Bus: dev.Tran, GUID: dev.PTUUID,
			Size: dev.Size, Sector: dev.LogSec, PhysSector: dev.PhySec,
		},
		Scheme: dev.PTType,
		System: map[string]string{},
	}
	maps.Copy(l.System, d.stack.System)
	l.System["linux.mode"] = d.plan.Mode
	head, tail := d.headTail(sector)
	if head.Len > 0 {
		l.Head = make([]byte, head.Len)
		if _, err := d.views.Disk.ReadAt(l.Head, head.Off); err != nil && !errors.Is(err, io.EOF) {
			return l, fmt.Errorf("start of %s: %w", dev.Name, err)
		}
	}
	if tail.Len > 0 {
		l.Tail = make([]byte, tail.Len)
		if _, err := d.views.Disk.ReadAt(l.Tail, tail.Off); err != nil && !errors.Is(err, io.EOF) {
			return l, fmt.Errorf("end of %s: %w", dev.Name, err)
		}
	}
	if l.Scheme == "dos" {
		l.Scheme = "mbr"
	}
	l.Partitions = d.stack.partitions(dev.Name)
	return l, nil
}

// partitions lists the partitions of the disk called name the way a layout
// records them.
func (s *Stack) partitions(name string) []diskimage.Partition {
	var out []diskimage.Partition
	for _, part := range s.Children(name) {
		if part.Kind != KindPart {
			continue
		}
		fs := part.FSType
		switch fs {
		case "crypto_LUKS":
			fs = "luks"
		case "LVM2_member":
			fs = "lvm"
		}
		out = append(out, diskimage.Partition{
			Index: part.PartN, Start: part.Start, Size: part.Size, Type: part.PartType,
			GUID: part.PartUUID, Name: part.PartLabel, FS: fs, FSUUID: part.UUID,
			Label: part.Label, Role: s.Role(part), Mount: s.MountOf(part.Name),
		})
	}
	return out
}

// Describe reads the layout of the disk called name from the stack alone,
// without opening the disk. It says whether the disk holds the running
// system, which is the one that has "/" mounted from it.
func (s *Stack) Describe(name string) (diskimage.Layout, bool) {
	dev, ok := s.Device(name)
	if !ok || dev.Kind != KindDisk {
		return diskimage.Layout{}, false
	}
	l := diskimage.Layout{
		Identity: diskimage.Identity{
			Serial: dev.Serial, Model: dev.Model, Bus: dev.Tran, GUID: dev.PTUUID,
			Size: dev.Size, Sector: dev.LogSec, PhysSector: dev.PhySec,
		},
		Scheme:     dev.PTType,
		Partitions: s.partitions(name),
		System:     map[string]string{},
	}
	if l.Scheme == "dos" {
		l.Scheme = "mbr"
	}
	if slices.Contains(s.rootDisks(), name) {
		maps.Copy(l.System, s.System)
		l.System[diskimage.SystemRunning] = "true"
		l.System[diskimage.SystemOS] = "linux"
		l.System[diskimage.SystemLinuxDistro] = s.System["linux.distro"]
	}
	return l, true
}

// rootDisks names the disks the file system mounted at "/" lies on.
func (s *Stack) rootDisks() []string {
	var out []string
	for _, d := range s.Devices {
		for _, m := range d.Mounts {
			if m.Target == "/" {
				out = append(out, s.DiskOf(d.Name)...)
			}
		}
	}
	for _, p := range s.Pools {
		for _, ds := range p.Datasets {
			if ds.Target != "/" {
				continue
			}
			for _, m := range p.Members() {
				out = append(out, s.DiskOf(m)...)
			}
		}
	}
	return out
}

// headTail are the regions that hold the partition table: the first 34
// sectors and the last 33 of a GPT disk, the first MiB of an MBR one.
func (d *Disk) headTail(sector int) (Range, Range) {
	size := d.dev.Size
	switch d.dev.PTType {
	case "gpt":
		return Range{Len: min(34*int64(sector), size)}, Range{Off: max(size-33*int64(sector), 0), Len: min(33*int64(sector), size)}
	case "dos":
		return Range{Len: min(1<<20, size)}, Range{}
	}
	return Range{}, Range{}
}

// Used lists the ranges of the disk that hold data under the plan.
func (d *Disk) Used(ctx context.Context) ([]Range, error) {
	head, tail := d.headTail(max(d.dev.LogSec, 512))
	used := []Range{head, tail}
	parts := d.stack.Children(d.dev.Name)
	if len(parts) == 0 || d.dev.FSType != "" {
		rs, err := d.content(ctx, d.dev, d, d.dev.Size)
		if err != nil {
			return nil, err
		}
		used = append(used, rs...)
	}
	for _, part := range parts {
		if part.Kind != KindPart {
			continue
		}
		r := io.NewSectionReader(d, part.Start, part.Size)
		rs, err := d.content(ctx, part, r, part.Size)
		if err != nil {
			return nil, err
		}
		used = append(used, shift(rs, part.Start, part.Size)...)
	}
	return clip(merge(used), d.dev.Size), nil
}

// inFiles tells whether file mode backs up dev or something on top of it as
// files, so its blocks are not needed.
func (d *Disk) inFiles(dev Device) bool {
	if d.plan.Mode != ModeFiles {
		return false
	}
	if len(dev.Mounts) > 0 {
		return true
	}
	if _, ok := d.stack.PoolOf(dev.Name); ok {
		return true
	}
	for _, c := range d.stack.Children(dev.Name) {
		if (c.Kind == KindCrypt || c.Kind == KindRaid) && d.inFiles(c) {
			return true
		}
	}
	return false
}

// content lists the used ranges inside dev, read through r, relative to its
// start.
func (d *Disk) content(ctx context.Context, dev Device, r io.ReaderAt, size int64) ([]Range, error) {
	whole := []Range{{Len: size}}
	if dev.Kind == KindPart && rawRole(d.stack.Role(dev)) {
		return whole, nil
	}
	if d.inFiles(dev) || d.stack.RandomKey(dev) {
		return nil, nil
	}
	switch dev.FSType {
	case "swap":
		return []Range{{Len: min(swapHeader, size)}}, nil
	case "ext2", "ext3", "ext4":
		rs, err := Ext4Used(r)
		if err != nil {
			return whole, nil
		}
		return clip(rs, size), nil
	case "LVM2_member":
		return d.physicalVolume(ctx, dev, size)
	case "", "crypto_LUKS", "vfat", "zfs_member":
		return whole, nil
	}
	if d.views.Map != nil && PartcloneCan(dev.FSType) {
		if rs, err := d.views.Map(ctx, dev.Name, dev.FSType); err == nil {
			return clip(rs, size), nil
		}
	}
	return whole, nil
}

// physicalVolume lists its header and the used ranges of every logical
// volume segment on it. Free extents stay out.
func (d *Disk) physicalVolume(ctx context.Context, pv Device, size int64) ([]Range, error) {
	g, ok := d.stack.GroupOf(pv.Name)
	if !ok {
		return []Range{{Len: size}}, nil
	}
	var used []Range
	for _, p := range g.PVs {
		if p.Device == pv.Name {
			used = append(used, Range{Len: p.PEStart})
		}
	}
	base, _ := d.pvStart(g, pv.Name)
	for _, lv := range g.LVs {
		var inner []Range
		lvDev, active := d.stack.Device(lv.Device)
		mapped := len(lv.Segments) > 0
		for _, seg := range lv.Segments {
			if seg.PV == "" {
				mapped = false
			}
		}
		if active && mapped {
			var r io.ReaderAt = &volumeReader{disk: d, base: base, segs: lv.Segments, pv: pv.Name}
			rs, err := d.content(ctx, lvDev, r, lv.Size)
			if err != nil {
				return nil, err
			}
			inner = rs
		} else {
			inner = []Range{{Len: lv.Size}}
		}
		for _, seg := range lv.Segments {
			if seg.PV != pv.Name {
				if seg.PV == "" {
					return []Range{{Len: size}}, nil
				}
				continue
			}
			for _, r := range inner {
				start, end := max(r.Off, seg.LVOff), min(r.Off+r.Len, seg.LVOff+seg.Len)
				if end > start {
					used = append(used, Range{Off: seg.PVOff + start - seg.LVOff, Len: end - start})
				}
			}
		}
	}
	return clip(used, size), nil
}

// volumeReader reads a logical volume through its segments on this disk,
// which shows a busy volume through its snapshot.
type volumeReader struct {
	disk *Disk
	base int64
	pv   string
	segs []Segment
}

func (v *volumeReader) ReadAt(p []byte, off int64) (int, error) {
	n := 0
	for n < len(p) {
		cur := off + int64(n)
		i := slices.IndexFunc(v.segs, func(s Segment) bool { return cur >= s.LVOff && cur < s.LVOff+s.Len })
		if i < 0 || v.segs[i].PV != v.pv {
			return n, io.EOF
		}
		s := v.segs[i]
		chunk := p[n:min(int64(len(p)), int64(n)+s.LVOff+s.Len-cur)]
		m, err := v.disk.ReadAt(chunk, v.base+s.PVOff+cur-s.LVOff)
		n += m
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

// NewVolume is the ZFS volume ds read through r, imaged whole as a disk of
// its own beside the disks of its pool. closeFn releases r.
func NewVolume(ds Dataset, r io.ReaderAt, closeFn func() error) diskimage.Disk {
	return &zvol{ReaderAt: r, ds: ds, close: closeFn}
}

type zvol struct {
	io.ReaderAt
	ds    Dataset
	close func() error
}

func (v *zvol) Layout() diskimage.Layout {
	id := diskimage.Identity{Serial: "zvol-" + strings.ReplaceAll(v.ds.Name, "/", "-"), Model: "ZFS volume", Size: v.ds.VolSize}
	return diskimage.Layout{Identity: id, Scheme: diskimage.SchemeRaw}
}

func (v *zvol) Used(context.Context) ([]Range, error) {
	return []Range{{Off: 0, Len: v.ds.VolSize}}, nil
}

func (v *zvol) Close() error { return v.close() }
