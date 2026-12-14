package diskimage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"sort"

	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/progress"
)

// Ways a restore onto a bigger disk can use the extra room.
const (
	GrowNone = ""
	// GrowLast grows the partition that ends last.
	GrowLast = "last"
	// GrowSystem moves the partitions behind the system partition to the end
	// of the disk and grows the system partition into the room between.
	GrowSystem = "system"
)

// ErrTargetTooSmall means the target disk cannot hold the image.
var ErrTargetTooSmall = errors.New("the target disk is smaller than the disk in the image")

// PlannedPartition is a partition of the image with where it lands on the
// target.
type PlannedPartition struct {
	Partition
	NewStart int64 `json:"newStart"`
	NewSize  int64 `json:"newSize"`
}

// Plan is what a restore of one disk of a snapshot onto a target will do.
// It is worked out before anything is written.
type Plan struct {
	Snapshot   string             `json:"snapshot"`
	Key        string             `json:"key"`
	Source     Identity           `json:"source"`
	Target     Identity           `json:"target"`
	Scheme     string             `json:"scheme"`
	SameDisk   bool               `json:"sameDisk"`
	Bigger     bool               `json:"bigger"`
	Grow       string             `json:"grow"`
	Partitions []PlannedPartition `json:"partitions"`

	man     Manifest
	used    []Range
	head    []byte
	tail    []byte
	regions []region
}

// Moves reports whether any partition lands somewhere else on the target.
func (p *Plan) Moves() bool {
	for _, pp := range p.Partitions {
		if pp.NewStart != pp.Start {
			return true
		}
	}
	return false
}

// ReadRecords returns the records the layout of disk key carried when the
// snapshot was taken, by name.
func ReadRecords(ctx context.Context, repo Repo, snapshotID, key string) (map[string][]byte, error) {
	if !keyRe.MatchString(key) {
		return nil, fmt.Errorf("bad disk key %q", key)
	}
	dir := path.Join("/", key, recordsDir)
	nodes, err := repo.Files(ctx, snapshotID, dir)
	if err != nil {
		return nil, fmt.Errorf("list the records of disk %s: %w", key, err)
	}
	out := map[string][]byte{}
	for _, n := range nodes {
		if _, err := recordPath(n.Name); err != nil {
			return nil, err
		}
		var buf bytes.Buffer
		if err := repo.Dump(ctx, snapshotID, path.Join(dir, n.Name), &buf); err != nil {
			return nil, fmt.Errorf("read record %s of disk %s: %w", n.Name, key, err)
		}
		out[n.Name] = buf.Bytes()
	}
	return out, nil
}

// PlanRestore reads disk key of a snapshot and works out how it goes onto a
// disk like target. An empty key picks the only disk of the snapshot.
func PlanRestore(ctx context.Context, repo Repo, snapshotID, key string, target Identity, grow string) (*Plan, error) {
	d, err := readDisk(ctx, repo, snapshotID, key)
	if err != nil {
		return nil, err
	}
	return planOnto(d, snapshotID, target, grow)
}

// planOnto works out how a stored or live disk goes onto a disk like target.
func planOnto(d storedDisk, snapshotID string, target Identity, grow string) (*Plan, error) {
	m, l := d.man, d.layout
	p := &Plan{Snapshot: snapshotID, Key: d.key, Source: m.Identity, Target: target, Scheme: l.Scheme, Grow: grow, man: m, used: d.used, head: d.head, tail: d.tail}
	if target.Size < m.Size {
		return nil, fmt.Errorf("%w (%d bytes, the image needs %d)", ErrTargetTooSmall, target.Size, m.Size)
	}
	if target.Sector != 0 && m.Identity.Sector != 0 && target.Sector != m.Identity.Sector {
		return nil, fmt.Errorf("the target disk uses %d-byte sectors and the disk in the image %d-byte ones", target.Sector, m.Identity.Sector)
	}
	p.SameDisk = target.Serial != "" && target.Serial == m.Identity.Serial && target.Model == m.Identity.Model
	p.Bigger = target.Size > m.Size
	for _, part := range l.Partitions {
		p.Partitions = append(p.Partitions, PlannedPartition{Partition: part, NewStart: part.Start, NewSize: part.Size})
	}
	var err error
	switch {
	case p.Bigger && l.Scheme == SchemeGPT:
		err = p.planGPT(l)
	case grow != GrowNone && p.Bigger:
		err = errors.New("only a GPT disk can grow a partition")
	default:
		p.regions = []region{{off: 0, len: m.Size, write: true}}
		p.regions = paint(p.regions, region{off: 0, len: int64(len(p.head))})
		p.regions = paint(p.regions, region{off: m.Size - int64(len(p.tail)), len: int64(len(p.tail))})
	}
	if err != nil {
		return nil, err
	}
	return p, nil
}

// planGPT lays the GPT out for the bigger target: the backup table moves to
// the new end, partitions grow or move as asked. Only partition contents are
// written; everything else of the old disk outside them is left behind.
func (p *Plan) planGPT(l Layout) error {
	sector := int64(l.Identity.Sector)
	if sector == 0 {
		sector = 512
	}
	t, err := parseGPT(p.head, int(sector))
	if err != nil {
		return err
	}
	type span struct {
		entry       int
		first, last int64
	}
	var spans []span
	for i := range t.numEntries() {
		if t.used(i) {
			first, last := t.span(i)
			spans = append(spans, span{entry: i, first: first, last: last})
		}
	}
	sort.Slice(spans, func(a, b int) bool { return spans[a].first < spans[b].first })
	newLast := p.Target.Size/sector - 1
	lastUsable := newLast - t.entrySectors() - 1
	align := max(int64(1<<20)/sector, 1)
	alignedEnd := func(end int64) int64 {
		if e := (end+1)/align*align - 1; e > 0 {
			return e
		}
		return end
	}
	moved := map[int]int64{}
	switch p.Grow {
	case GrowNone:
	case GrowLast:
		if len(spans) == 0 {
			return errors.New("the disk in the image has no partition to grow")
		}
		last := slices.MaxFunc(spans, func(a, b span) int { return int(min(max(a.last-b.last, -1), 1)) })
		t.setSpan(last.entry, last.first, max(alignedEnd(lastUsable), last.last))
	case GrowSystem:
		sys := p.systemPartition(func(start int64) int {
			return slices.IndexFunc(spans, func(s span) bool { return s.first*sector == start })
		})
		if sys < 0 {
			return errors.New("the disk in the image has no system partition to grow")
		}
		end := alignedEnd(lastUsable)
		for i := len(spans) - 1; i > sys; i-- {
			s := spans[i]
			first := (end + 1 - (s.last - s.first + 1)) / align * align
			if first < s.first {
				first = s.first
			}
			t.setSpan(s.entry, first, first+s.last-s.first)
			moved[s.entry] = (first - s.first) * sector
			end = first - 1
		}
		t.setSpan(spans[sys].entry, spans[sys].first, max(end, spans[sys].last))
	default:
		return fmt.Errorf("unknown way to grow %q", p.Grow)
	}
	p.head, p.tail = t.render(p.head, p.Target.Size)

	p.regions = []region{{off: 0, len: p.man.Size}}
	for _, s := range spans {
		first, last := t.span(s.entry)
		p.regions = paint(p.regions, region{off: s.first * sector, len: (s.last - s.first + 1) * sector, delta: moved[s.entry], write: true})
		for i := range p.Partitions {
			if p.Partitions[i].Start == s.first*sector {
				p.Partitions[i].NewStart, p.Partitions[i].NewSize = first*sector, (last-first+1)*sector
			}
		}
	}
	p.regions = paint(p.regions, region{off: 0, len: int64(len(p.head))})
	return nil
}

// systemPartition finds the partition to grow among spans, given a lookup
// from a start offset to its span: the one marked as the system, else the
// biggest data partition.
func (p *Plan) systemPartition(find func(start int64) int) int {
	best, bestSize := -1, int64(0)
	for _, part := range p.Partitions {
		i := find(part.Start)
		if i < 0 {
			continue
		}
		if part.Role == RoleSystem {
			return i
		}
		if part.Role == RoleData && part.Size > bestSize {
			best, bestSize = i, part.Size
		}
	}
	return best
}

// region is a stretch of the image's disk offsets: written at off+delta on
// the target, or not at all.
type region struct {
	off, len, delta int64
	write           bool
}

// paint lays r over the sorted regions that cover the disk.
func paint(rs []region, r region) []region {
	if r.len <= 0 {
		return rs
	}
	var out []region
	for _, x := range rs {
		if x.off+x.len <= r.off || x.off >= r.off+r.len {
			out = append(out, x)
			continue
		}
		if x.off < r.off {
			out = append(out, region{off: x.off, len: r.off - x.off, delta: x.delta, write: x.write})
		}
		if x.off+x.len > r.off+r.len {
			out = append(out, region{off: r.off + r.len, len: x.off + x.len - r.off - r.len, delta: x.delta, write: x.write})
		}
	}
	out = append(out, r)
	sort.Slice(out, func(a, b int) bool { return out[a].off < out[b].off })
	return out
}

// mapWriter writes the image's disk offsets to where the plan puts them.
type mapWriter struct {
	w       io.WriterAt
	regions []region
	done    func(off int64)
}

func (m *mapWriter) WriteAt(p []byte, off int64) (int, error) {
	end := off + int64(len(p))
	i := sort.Search(len(m.regions), func(i int) bool { return m.regions[i].off+m.regions[i].len > off })
	for ; i < len(m.regions) && m.regions[i].off < end; i++ {
		r := m.regions[i]
		if !r.write {
			continue
		}
		lo, hi := max(r.off, off), min(r.off+r.len, end)
		if _, err := m.w.WriteAt(p[lo-off:hi-off], lo+r.delta); err != nil {
			return 0, err
		}
	}
	if m.done != nil {
		m.done(end)
	}
	return len(p), nil
}

// RestoreOptions is one disk of a snapshot going onto a target.
type RestoreOptions struct {
	Repo   Repo
	Plan   *Plan
	Target Target
	// TwoWay reads the target first and writes only the segments that
	// differ from the image. The target has to be readable and the plan must
	// leave every partition where it is.
	TwoWay bool
}

// RestoreResult counts the segments written and the ones a two-way restore
// found equal already, and says for each partition it made bigger whether
// the file system fills it.
type RestoreResult struct {
	Written int64
	Equal   int64
	Grown   []GrownPartition
}

// GrownPartition is a partition a restore made bigger. Why says what kept
// its file system at the old size: WhyNotHere, WhyUnsafe or the error.
type GrownPartition struct {
	Index  int    `json:"index"`
	FS     string `json:"fs"`
	Filled bool   `json:"filled"`
	Why    string `json:"why,omitempty"`
}

// Why a grown partition's file system kept its old size.
const (
	// WhyNotHere means the target has no way to grow a file system.
	WhyNotHere = "not-here"
	// WhyUnsafe means growing it could cost data, so it was left alone.
	WhyUnsafe = "unsafe"
)

// ErrGrowUnsafe means a file system was not grown because that could cost
// data or is not known to work for it.
var ErrGrowUnsafe = errors.New("growing this file system is not safe")

// ErrGrowNotHere means the target cannot grow this file system where it is,
// so the person grows it later on the computer the disk goes into.
var ErrGrowNotHere = errors.New("this file system can't be grown here")

// segmentDumpLimit is how many segments a restore fetches one by one before
// it streams the whole disk and skips the ones it does not need.
const segmentDumpLimit = 64

// Restore writes the disk of a plan onto the target: the partition table at
// both ends first, then the segments with their zeros inside used ranges and
// holes elsewhere skipped, and syncs the target.
func Restore(ctx context.Context, o RestoreOptions) (RestoreResult, error) {
	p := o.Plan
	if p == nil {
		return RestoreResult{}, errors.New("restore without a plan")
	}
	if err := p.checkTarget(o.Target); err != nil {
		return RestoreResult{}, err
	}
	count := p.man.Count()
	var res RestoreResult
	var differ []int64
	if o.TwoWay {
		r, ok := o.Target.(io.ReaderAt)
		if !ok {
			return res, errors.New("this target cannot be read, so a two-way restore is not possible")
		}
		if p.Moves() {
			return res, errors.New("a two-way restore keeps every partition in place, so it cannot move one")
		}
		var buf bytes.Buffer
		if err := o.Repo.Dump(ctx, p.Snapshot, path.Join("/", p.Key, hashesName), &buf); err != nil {
			return res, fmt.Errorf("read segment hashes: %w", err)
		}
		want, err := decodeHashes(buf.Bytes(), p.man.Segment, count)
		if err != nil {
			return res, err
		}
		h := newSegmentHasher()
		for idx := range count {
			got, err := h.sum(ctx, r, p.used, idx*p.man.Segment, p.man.SegmentLen(idx))
			if err != nil {
				return res, fmt.Errorf("read the target: %w", err)
			}
			if got != want[idx] {
				differ = append(differ, idx)
			}
		}
		res.Equal = count - int64(len(differ))
	}

	if err := p.writeTables(o.Target); err != nil {
		return res, err
	}

	outer := progress.SinkFrom(ctx)
	mw := &mapWriter{w: o.Target, regions: p.regions}
	if outer != nil {
		mw.done = func(off int64) { outer(float64(off) / float64(p.man.Size) * 100) }
	}
	stored := storedSegments{repo: o.Repo, snapshot: p.Snapshot, key: p.Key, man: p.man, used: p.used}
	var err error
	switch {
	case !o.TwoWay:
		err = stored.write(ctx, mw, nil)
	case len(differ) > 0:
		err = stored.write(ctx, mw, differ)
	}
	if err != nil {
		return res, err
	}
	res.Written = count - res.Equal
	if err := o.Target.Sync(); err != nil {
		return res, fmt.Errorf("flush the target disk: %w", err)
	}
	res.Grown = growFileSystems(ctx, o.Target, p.Partitions)
	return res, nil
}

// checkTarget refuses a target that is not the disk the plan was made for.
func (p *Plan) checkTarget(t Target) error {
	if id := t.Identity(); id.Size != p.Target.Size || id.Serial != p.Target.Serial {
		return errors.New("the target disk is not the one the plan was made for")
	}
	return nil
}

// writeTables writes the partition table at both ends of the target.
func (p *Plan) writeTables(t Target) error {
	if _, err := t.WriteAt(p.head, 0); err != nil {
		return fmt.Errorf("write the partition table: %w", err)
	}
	if len(p.tail) > 0 {
		if _, err := t.WriteAt(p.tail, p.Target.Size-int64(len(p.tail))); err != nil {
			return fmt.Errorf("write the backup partition table: %w", err)
		}
	}
	return nil
}

// storedSegments are the segments of one disk of a snapshot.
type storedSegments struct {
	repo     Repo
	snapshot string
	key      string
	man      Manifest
	used     []Range
}

// write writes the segments named in only, or every segment when only is
// nil, onto w at their disk offsets. A few are fetched one by one; for more
// the whole disk is streamed and the others skipped, which costs restic
// less than one dump per segment.
func (s storedSegments) write(ctx context.Context, w io.WriterAt, only []int64) error {
	sink := backup.SegmentSink{W: w, Size: s.man.Size, Segment: s.man.Segment, Dense: s.used}
	if only != nil && len(only) <= segmentDumpLimit {
		for _, idx := range only {
			p := path.Join("/", s.key, segmentPath(idx))
			if err := pipeDump(ctx, s.repo, s.snapshot, p, func(r io.Reader) error { return sink.WriteSegment(ctx, idx, r) }); err != nil {
				return err
			}
		}
		return nil
	}
	if only != nil {
		want := make(map[int64]bool, len(only))
		for _, idx := range only {
			want[idx] = true
		}
		sink.Skip = func(idx int64) bool { return !want[idx] }
	}
	return pipeDump(ctx, s.repo, s.snapshot, path.Join("/", s.key, segDir), func(r io.Reader) error { return sink.WriteTar(ctx, r) })
}

// growFileSystems lets the target make the file system of every partition
// that got bigger fill it.
func growFileSystems(ctx context.Context, t Target, parts []PlannedPartition) []GrownPartition {
	var out []GrownPartition
	g, canGrow := t.(FileSystemGrower)
	for _, pp := range parts {
		if pp.NewSize <= pp.Size {
			continue
		}
		res := GrownPartition{Index: pp.Index, FS: pp.FS, Why: WhyNotHere}
		if canGrow {
			part := pp.Partition
			part.Start, part.Size = pp.NewStart, pp.NewSize
			switch err := g.GrowFileSystem(ctx, part); {
			case err == nil:
				res.Filled, res.Why = true, ""
			case errors.Is(err, ErrGrowUnsafe):
				res.Why = WhyUnsafe
			case errors.Is(err, ErrGrowNotHere):
				res.Why = WhyNotHere
			default:
				res.Why = err.Error()
			}
		}
		out = append(out, res)
	}
	return out
}

// pipeDump streams path p of a snapshot into write.
func pipeDump(ctx context.Context, repo Repo, snapshotID, p string, write func(io.Reader) error) error {
	pr, pw := io.Pipe()
	dumped := make(chan error, 1)
	go func() {
		err := repo.Dump(ctx, snapshotID, p, pw)
		_ = pw.CloseWithError(err)
		dumped <- err
	}()
	werr := write(pr)
	_ = pr.CloseWithError(werr)
	if dErr := <-dumped; dErr != nil && werr == nil {
		werr = fmt.Errorf("restic dump: %w", dErr)
	}
	return werr
}

// UsedIn is how many bytes of [off, off+n) of the image's disk held data.
func (p *Plan) UsedIn(off, n int64) int64 {
	var sum int64
	for _, r := range rangesIn(p.used, off, n) {
		sum += r.Len
	}
	return sum
}

// Used is how many bytes of the image's disk held data.
func (p *Plan) Used() int64 { return p.man.Used }

// SnapshotDisk is one disk of a snapshot with its partition table.
type SnapshotDisk struct {
	Manifest Manifest
	Layout   Layout
}

// SnapshotDisks reads the manifest and layout of every disk a snapshot
// holds, in the order of the set.
func SnapshotDisks(ctx context.Context, repo Repo, snapshotID string) ([]SnapshotDisk, error) {
	var buf bytes.Buffer
	if err := repo.Dump(ctx, snapshotID, "/"+SetManifestName, &buf); err != nil {
		return nil, fmt.Errorf("read the disks of the image: %w", err)
	}
	set, err := parseSetManifest(buf.Bytes())
	if err != nil {
		return nil, err
	}
	out := make([]SnapshotDisk, 0, len(set.Disks))
	for _, key := range set.Disks {
		var d SnapshotDisk
		buf.Reset()
		if err := repo.Dump(ctx, snapshotID, path.Join("/", key, ManifestName), &buf); err != nil {
			return nil, fmt.Errorf("read disk %s of the image: %w", key, err)
		}
		if d.Manifest, err = ParseManifest(buf.Bytes()); err != nil {
			return nil, err
		}
		buf.Reset()
		if err := repo.Dump(ctx, snapshotID, path.Join("/", key, layoutName), &buf); err != nil {
			return nil, fmt.Errorf("read the layout of disk %s: %w", key, err)
		}
		if err := json.Unmarshal(buf.Bytes(), &d.Layout); err != nil {
			return nil, fmt.Errorf("read the layout of disk %s: %w", key, err)
		}
		out = append(out, d)
	}
	return out, nil
}

// storedDisk is what a snapshot keeps of one disk besides its segments.
type storedDisk struct {
	key        string
	man        Manifest
	layout     Layout
	used       []Range
	head, tail []byte
}

// readDisk reads disk key of a snapshot. An empty key picks the only disk
// of the snapshot.
func readDisk(ctx context.Context, repo Repo, snapshotID, key string) (storedDisk, error) {
	if key == "" {
		var buf bytes.Buffer
		if err := repo.Dump(ctx, snapshotID, "/"+SetManifestName, &buf); err != nil {
			return storedDisk{}, fmt.Errorf("read the disks of the image: %w", err)
		}
		set, err := parseSetManifest(buf.Bytes())
		if err != nil {
			return storedDisk{}, err
		}
		if len(set.Disks) != 1 {
			return storedDisk{}, fmt.Errorf("the image holds %d disks, so pick the one to restore", len(set.Disks))
		}
		key = set.Disks[0]
	}
	if !keyRe.MatchString(key) {
		return storedDisk{}, fmt.Errorf("bad disk key %q", key)
	}
	read := func(name string) ([]byte, error) {
		var buf bytes.Buffer
		if err := repo.Dump(ctx, snapshotID, path.Join("/", key, name), &buf); err != nil {
			return nil, fmt.Errorf("read %s of disk %s: %w", name, key, err)
		}
		return buf.Bytes(), nil
	}
	b, err := read(ManifestName)
	if err != nil {
		return storedDisk{}, err
	}
	m, err := ParseManifest(b)
	if err != nil {
		return storedDisk{}, err
	}
	var l Layout
	if b, err = read(layoutName); err == nil {
		err = json.Unmarshal(b, &l)
	}
	if err != nil {
		return storedDisk{}, err
	}
	d := storedDisk{key: key, man: m, layout: l}
	if d.head, err = read(headName); err != nil {
		return storedDisk{}, err
	}
	if d.tail, err = read(tailName); err != nil {
		return storedDisk{}, err
	}
	if b, err = read(usedName); err != nil {
		return storedDisk{}, err
	}
	if d.used, err = decodeUsed(b, m.Size); err != nil {
		return storedDisk{}, err
	}
	return d, nil
}
