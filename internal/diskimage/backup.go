package diskimage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path"
	"path/filepath"
	"slices"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/progress"
)

// Snapshot is a restic snapshot as the image core sees it.
type Snapshot struct {
	ID   string
	Time time.Time
	Tags []string
}

// Repo is the restic repository a disk set is backed up into.
type Repo interface {
	Snapshots(ctx context.Context, tag string) ([]Snapshot, error)
	// Files lists every file below dir of a snapshot, at any depth, with
	// Name holding the path relative to dir.
	Files(ctx context.Context, snapshotID, dir string) ([]backup.BlockNode, error)
	// Dump writes the content of a file of a snapshot, or a folder as a tar
	// stream.
	Dump(ctx context.Context, snapshotID, path string, w io.Writer) error
	// Backup backs up dir as the snapshot root on top of parent, taking over
	// from parent every file whose size and mtime match its node there.
	Backup(ctx context.Context, dir, parent string, tags []string) (backup.BlockBackup, error)
	Forget(ctx context.Context, ids []string) error
}

// DefaultBudget caps the segment data staged for one restic run.
const DefaultBudget = backup.DefaultBlocksBudget

// Modes and reasons Backup reports per disk.
const (
	ModeFull    = "full"
	ModeChanged = "changed"

	ReasonFirst       = "first"
	ReasonNew         = "new_disk"
	ReasonResized     = "resized"
	ReasonChainBroken = "chain_broken"
)

// BackupOptions is one run of a disk set.
type BackupOptions struct {
	SetID  string
	Source Source
	Disks  []Identity
	Repo   Repo
	// StageDir is a folder only this set's runs use. CacheDir keeps the
	// segment hashes of the last run so the next one need not fetch them.
	StageDir string
	CacheDir string
	Budget   int64
	Now      func() time.Time
	// Tags go onto the snapshot of the image beside the set's own.
	Tags []string
}

// DiskResult says how one disk was read.
type DiskResult struct {
	Key      string
	Identity Identity
	Mode     string
	Reason   string
	Segments int64
	Stored   int64
	Used     int64
}

// BackupResult is the snapshot a run made, with Bytes summed over its
// intermediate snapshots.
type BackupResult struct {
	Summary backup.Summary
	Disks   []DiskResult
}

// imgDisk is a disk open for reading during a run.
type imgDisk struct {
	key    string
	disk   Disk
	layout Layout
	man    Manifest
	used   []Range
	prev   []hash
	parent map[int64]time.Time
	stored []hash
	res    DiskResult
}

var errPlaceholderRead = errors.New("restic read a placeholder segment")

// Backup takes one image of every disk of the set. A disk the newest
// snapshot of the set already holds is hashed segment by segment and only
// the segments whose hash changed are handed to restic; the others become
// placeholders restic takes over from that snapshot.
func Backup(ctx context.Context, o BackupOptions) (BackupResult, error) {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Budget <= 0 {
		o.Budget = DefaultBudget
	}
	if len(o.Disks) == 0 {
		return BackupResult{}, errors.New("disk image: the set has no disks")
	}
	forgetPartials(ctx, o)

	opened, err := o.Source.Open(ctx, o.Disks)
	if err != nil {
		return BackupResult{}, fmt.Errorf("disk image: open disks: %w", err)
	}
	defer func() {
		for _, d := range opened {
			_ = d.Close()
		}
	}()
	if len(opened) < len(o.Disks) {
		return BackupResult{}, fmt.Errorf("disk image: the source opened %d of %d disks", len(opened), len(o.Disks))
	}
	ids := slices.Clone(o.Disks)
	for _, d := range opened[len(o.Disks):] {
		ids = append(ids, d.Layout().Identity)
	}
	keys := diskKeys(ids)
	disks := make([]*imgDisk, len(opened))
	for i, d := range opened {
		if disks[i], err = openDisk(ctx, keys[i], d); err != nil {
			return BackupResult{}, err
		}
	}

	parentID, floor := chain(ctx, o, disks)
	var todo []segRef
	for i, d := range disks {
		refs, err := d.changedSegments(ctx, i)
		if err != nil {
			return BackupResult{}, err
		}
		todo = append(todo, refs...)
	}

	sum, err := stageAndBackup(ctx, o, disks, parentID, floor, todo)
	if errors.Is(err, errPlaceholderRead) && parentID != "" {
		log.Printf("disk image: %s: restic read a placeholder of %s; reading every block", o.SetID, parentID)
		todo = todo[:0]
		for i, d := range disks {
			d.readAll(ReasonChainBroken)
			for idx := range d.man.Count() {
				todo = append(todo, segRef{disk: i, idx: idx})
			}
		}
		sum, err = stageAndBackup(ctx, o, disks, "", 0, todo)
	}
	if rmErr := os.RemoveAll(o.StageDir); rmErr != nil {
		log.Printf("disk image: %s: remove staging folder: %v", o.SetID, rmErr)
	}
	forgetPartials(context.WithoutCancel(ctx), o)
	if err != nil {
		return BackupResult{}, err
	}
	res := BackupResult{Summary: sum}
	for _, d := range disks {
		saveCache(o, d, sum.SnapshotID)
		res.Disks = append(res.Disks, d.res)
	}
	return res, nil
}

func openDisk(ctx context.Context, key string, d Disk) (*imgDisk, error) {
	l := d.Layout()
	size := l.Identity.Size
	if size <= 0 {
		return nil, fmt.Errorf("disk image: disk %s reports no size", key)
	}
	used, err := d.Used(ctx)
	if err != nil {
		return nil, fmt.Errorf("disk image: used blocks of %s: %w", key, err)
	}
	// The table regions go into every image whatever the source reports, so
	// the segments alone always rebuild a bootable disk.
	used = append(slices.Clone(used), Range{Off: 0, Len: int64(len(l.Head))}, Range{Off: size - int64(len(l.Tail)), Len: int64(len(l.Tail))})
	used = normalizeRanges(used, size)
	for name := range l.Files {
		if _, err := recordPath(name); err != nil {
			return nil, err
		}
	}
	m := Manifest{Version: manifestVersion, Key: key, Identity: l.Identity, Size: size, Segment: segmentFor(size)}
	for _, r := range used {
		m.Used += r.Len
	}
	l.Partitions = slices.Clone(l.Partitions)
	for i, p := range l.Partitions {
		if p.Used == 0 {
			for _, r := range rangesIn(used, p.Start, p.Size) {
				l.Partitions[i].Used += r.Len
			}
		}
	}
	id := &imgDisk{key: key, disk: d, layout: l, man: m, used: used}
	id.res = DiskResult{Key: key, Identity: l.Identity, Segments: m.Count(), Used: m.Used}
	id.readAll(ReasonFirst)
	return id, nil
}

// readAll makes the run store every segment of the disk.
func (d *imgDisk) readAll(reason string) {
	d.prev, d.parent = nil, map[int64]time.Time{}
	d.stored = make([]hash, d.man.Count())
	d.res.Mode, d.res.Reason, d.res.Stored = ModeFull, reason, 0
}

// chain finds the newest snapshot of the set and, for every disk it holds
// with the same size and segments, loads the segment hashes and the nodes
// the placeholders copy. It returns that snapshot and the mtime every file
// written now has to pass.
func chain(ctx context.Context, o BackupOptions, disks []*imgDisk) (string, int64) {
	snaps, err := o.Repo.Snapshots(ctx, SetTag(o.SetID))
	if err != nil {
		log.Printf("disk image: %s: list snapshots: %v", o.SetID, err)
		return "", 0
	}
	var latest *Snapshot
	for i := range snaps {
		s := &snaps[i]
		if slices.Contains(s.Tags, SetTag(o.SetID)) && !slices.Contains(s.Tags, PartialTag(o.SetID)) && (latest == nil || s.Time.After(latest.Time)) {
			latest = s
		}
	}
	if latest == nil {
		return "", 0
	}
	nodes, err := o.Repo.Files(ctx, latest.ID, "/")
	if err != nil {
		log.Printf("disk image: %s: list %s: %v", o.SetID, latest.ID, err)
		for _, d := range disks {
			d.res.Reason = ReasonChainBroken
		}
		return "", 0
	}
	byDisk := map[string]map[string]backup.BlockNode{}
	var floor int64
	for _, n := range nodes {
		dir, rest, ok := cutFirst(n.Name)
		if !ok {
			floor = max(floor, n.Mtime.Unix()+1)
			continue
		}
		if _, isSeg := segmentFromPath(rest); !isSeg {
			floor = max(floor, n.Mtime.Unix()+1)
		}
		if byDisk[dir] == nil {
			byDisk[dir] = map[string]backup.BlockNode{}
		}
		byDisk[dir][rest] = n
	}
	for _, d := range disks {
		d.res.Reason = ReasonNew
		files := byDisk[d.key]
		if files == nil {
			continue
		}
		if err := d.loadPrev(ctx, o, latest.ID, files); err != nil {
			log.Printf("disk image: %s: disk %s in %s: %v; reading every block", o.SetID, d.key, latest.ID, err)
			reason := ReasonChainBroken
			if errors.Is(err, errResized) {
				reason = ReasonResized
			}
			d.readAll(reason)
		}
	}
	return latest.ID, floor
}

var errResized = errors.New("the disk changed its size")

func (d *imgDisk) loadPrev(ctx context.Context, o BackupOptions, snapID string, files map[string]backup.BlockNode) error {
	var buf bytes.Buffer
	if err := o.Repo.Dump(ctx, snapID, path.Join("/", d.key, ManifestName), &buf); err != nil {
		return err
	}
	pm, err := ParseManifest(buf.Bytes())
	if err != nil {
		return err
	}
	if pm.Size != d.man.Size || pm.Segment != d.man.Segment {
		return errResized
	}
	parent := make(map[int64]time.Time, d.man.Count())
	for rel, n := range files {
		idx, ok := segmentFromPath(rel)
		if !ok {
			continue
		}
		if idx >= d.man.Count() || n.Size != d.man.SegmentLen(idx) {
			return fmt.Errorf("segment %s does not fit the disk", rel)
		}
		parent[idx] = n.Mtime
	}
	if int64(len(parent)) != d.man.Count() {
		return fmt.Errorf("the snapshot holds %d of %d segments", len(parent), d.man.Count())
	}
	prev, err := loadHashes(ctx, o, d, snapID)
	if err != nil {
		return err
	}
	d.prev, d.parent, d.stored = prev, parent, slices.Clone(prev)
	d.res.Mode, d.res.Reason = ModeChanged, ""
	return nil
}

// loadHashes returns the segment hashes of the disk in snapshot snapID, from
// the local cache when it was written for that snapshot and from the
// snapshot's hashes file otherwise.
func loadHashes(ctx context.Context, o BackupOptions, d *imgDisk, snapID string) ([]hash, error) {
	if o.CacheDir != "" {
		b, err := os.ReadFile(cachePath(o, d)) //nolint:gosec // G304: a file in BombVault's own cache folder
		if err == nil && len(b) > len(snapID) && string(b[:len(snapID)]) == snapID {
			if hs, err := decodeHashes(b[len(snapID):], d.man.Segment, d.man.Count()); err == nil {
				return hs, nil
			}
		}
	}
	var buf bytes.Buffer
	if err := o.Repo.Dump(ctx, snapID, path.Join("/", d.key, hashesName), &buf); err != nil {
		return nil, fmt.Errorf("read segment hashes: %w", err)
	}
	return decodeHashes(buf.Bytes(), d.man.Segment, d.man.Count())
}

func cachePath(o BackupOptions, d *imgDisk) string {
	return filepath.Join(o.CacheDir, d.key+".hashes")
}

func saveCache(o BackupOptions, d *imgDisk, snapID string) {
	if o.CacheDir == "" {
		return
	}
	err := os.MkdirAll(o.CacheDir, 0o700)
	if err == nil {
		tmp := cachePath(o, d) + ".tmp"
		if err = os.WriteFile(tmp, append([]byte(snapID), encodeHashes(d.man.Segment, d.stored)...), 0o600); err == nil {
			err = os.Rename(tmp, cachePath(o, d))
		}
	}
	if err != nil {
		log.Printf("disk image: keep segment hashes of %s: %v", d.key, err)
	}
}

func cutFirst(p string) (string, string, bool) {
	for i := 0; i < len(p); i++ {
		if p[i] == '/' {
			return p[:i], p[i+1:], true
		}
	}
	return "", p, false
}

type segRef struct {
	disk int
	idx  int64
}

// changedSegments hashes every segment of a disk that has an earlier image
// and lists those whose hash differs; a disk without one lists them all.
func (d *imgDisk) changedSegments(ctx context.Context, disk int) ([]segRef, error) {
	var out []segRef
	if d.prev == nil {
		for idx := range d.man.Count() {
			out = append(out, segRef{disk: disk, idx: idx})
		}
		return out, nil
	}
	h := newSegmentHasher()
	for idx := range d.man.Count() {
		sum, err := h.sum(ctx, d.disk, d.used, idx*d.man.Segment, d.man.SegmentLen(idx))
		if err != nil {
			return nil, fmt.Errorf("disk image: read disk %s: %w", d.key, err)
		}
		if sum != d.prev[idx] {
			out = append(out, segRef{disk: disk, idx: idx})
		}
	}
	return out, nil
}

const ioSize = 4 << 20

// segmentHasher hashes a stretch of a disk the way it is stored: the used
// ranges as read and everything else as zeros.
type segmentHasher struct {
	buf   []byte
	zeros []byte
	empty map[int64]hash
}

func newSegmentHasher() *segmentHasher {
	return &segmentHasher{buf: make([]byte, ioSize), zeros: make([]byte, ioSize), empty: map[int64]hash{}}
}

func (s *segmentHasher) sum(ctx context.Context, r io.ReaderAt, used []Range, off, n int64) (hash, error) {
	in := rangesIn(used, off, n)
	if len(in) == 0 {
		if h, ok := s.empty[n]; ok {
			return h, nil
		}
	}
	h := sha256.New()
	pos := off
	zero := func(to int64) {
		for pos < to {
			k := min(int64(len(s.zeros)), to-pos)
			h.Write(s.zeros[:k])
			pos += k
		}
	}
	for _, rg := range in {
		zero(rg.Off)
		for pos < rg.Off+rg.Len {
			if err := ctx.Err(); err != nil {
				return hash{}, err
			}
			b := s.buf[:min(int64(len(s.buf)), rg.Off+rg.Len-pos)]
			if _, err := r.ReadAt(b, pos); err != nil {
				return hash{}, fmt.Errorf("at %d: %w", pos, err)
			}
			h.Write(b)
			pos += int64(len(b))
		}
	}
	zero(off + n)
	var out hash
	h.Sum(out[:0])
	if len(in) == 0 {
		s.empty[n] = out
	}
	return out, nil
}

// stageAndBackup writes the segments in todo in batches that fit the budget
// and backs the staging folder up after each, every run on top of the last.
// Only the last run's snapshot carries the set's tags. Segments written now
// get an mtime past every one in the parent and past floor; the other files
// a later one per run, whole seconds apart, so no file system's timestamp
// precision can make two of them equal.
func stageAndBackup(ctx context.Context, o BackupOptions, disks []*imgDisk, parentID string, floor int64, todo []segRef) (backup.Summary, error) {
	if err := os.RemoveAll(o.StageDir); err != nil {
		return backup.Summary{}, fmt.Errorf("disk image: clear staging folder: %w", err)
	}
	stamp := max(o.Now().Unix(), floor)
	placeholders := 0
	for _, d := range disks {
		for idx, mt := range d.parent {
			stamp = max(stamp, mt.Unix()+1)
			if err := placeholder(stagePath(o, d, idx), d.man.SegmentLen(idx), mt); err != nil {
				return backup.Summary{}, err
			}
			placeholders++
		}
	}
	mtime := time.Unix(stamp, 0)

	var total int64
	costs := make([]int64, len(todo))
	for i, s := range todo {
		d := disks[s.disk]
		for _, r := range rangesIn(d.used, s.idx*d.man.Segment, d.man.SegmentLen(s.idx)) {
			costs[i] += r.Len
		}
		total += costs[i]
	}
	outer := progress.SinkFrom(ctx)
	var done int64
	report := func(pct float64, batch int64) {
		if outer != nil && total > 0 {
			outer((float64(done) + pct/100*float64(batch)) / float64(total) * 100)
		}
	}

	set := SetManifest{Version: manifestVersion, Set: o.SetID}
	for _, d := range disks {
		set.Disks = append(set.Disks, d.key)
	}
	written := 1 + len(metaFiles)*len(disks)
	for _, d := range disks {
		written += len(d.layout.Files)
	}
	tags := append([]string{SetTag(o.SetID), backup.BlocksTag}, o.Tags...)
	stager := newStager()
	var bytesAdded int64
	var final backup.Summary
	batchNo := 0
	for start := 0; start < len(todo) || batchNo == 0; batchNo++ {
		end, cost := start, int64(0)
		for end < len(todo) && (end == start || cost+costs[end] <= o.Budget) {
			cost += costs[end]
			end++
		}
		batch := todo[start:end]
		reused := placeholders
		for _, s := range batch {
			d := disks[s.disk]
			if _, ok := d.parent[s.idx]; ok {
				reused--
			}
			sum, err := stager.write(ctx, d, stagePath(o, d, s.idx), s.idx, mtime)
			if err != nil {
				return backup.Summary{}, err
			}
			d.stored[s.idx] = sum
		}
		metaTime := time.Unix(stamp+int64(batchNo)+1, 0)
		if err := writeMeta(o, set, disks, metaTime); err != nil {
			return backup.Summary{}, err
		}

		runTags := tags
		if end < len(todo) {
			runTags = []string{PartialTag(o.SetID)}
		}
		bctx := progress.WithSink(ctx, func(p float64) { report(p, cost) })
		bk, err := o.Repo.Backup(bctx, o.StageDir, parentID, runTags)
		if err != nil {
			return backup.Summary{}, fmt.Errorf("disk image: restic: %w", err)
		}
		if bk.Unmodified != reused || bk.New+bk.Changed != len(batch)+written {
			if fErr := o.Repo.Forget(context.WithoutCancel(ctx), []string{bk.Summary.SnapshotID}); fErr != nil {
				log.Printf("disk image: %s: forget snapshot %s: %v", o.SetID, bk.Summary.SnapshotID, fErr)
			}
			log.Printf("disk image: %s: expected %d unchanged and %d written files, restic reported %d unchanged, %d new, %d changed", o.SetID, reused, len(batch)+written, bk.Unmodified, bk.New, bk.Changed)
			return backup.Summary{}, errPlaceholderRead
		}
		bytesAdded += bk.Summary.Bytes
		final = bk.Summary
		parentID = bk.Summary.SnapshotID
		done += cost

		// The written segments become placeholders for the next batch, which
		// frees their room in the staging folder again.
		for _, s := range batch {
			d := disks[s.disk]
			if _, ok := d.parent[s.idx]; !ok {
				placeholders++
			}
			d.parent[s.idx] = mtime
			d.res.Stored++
			if err := placeholder(stagePath(o, d, s.idx), d.man.SegmentLen(s.idx), mtime); err != nil {
				return backup.Summary{}, err
			}
		}
		start = end
	}
	final.Bytes = bytesAdded
	return final, nil
}

func stagePath(o BackupOptions, d *imgDisk, idx int64) string {
	return filepath.Join(o.StageDir, d.key, filepath.FromSlash(segmentPath(idx)))
}

// writeMeta writes the files besides the segments: the set manifest and per
// disk its manifest, layout, used ranges and the hashes of the segments the
// staging folder holds now.
func writeMeta(o BackupOptions, set SetManifest, disks []*imgDisk, mtime time.Time) error {
	setJSON, err := json.Marshal(set)
	if err != nil {
		return err
	}
	if err := writeFile(filepath.Join(o.StageDir, SetManifestName), setJSON, mtime); err != nil {
		return err
	}
	for _, d := range disks {
		manJSON, err := json.Marshal(d.man)
		if err != nil {
			return err
		}
		layoutJSON, err := json.Marshal(d.layout)
		if err != nil {
			return err
		}
		files := map[string][]byte{
			ManifestName: manJSON,
			headName:     d.layout.Head,
			tailName:     d.layout.Tail,
			layoutName:   layoutJSON,
			usedName:     encodeUsed(d.used),
			hashesName:   encodeHashes(d.man.Segment, d.stored),
		}
		for _, name := range metaFiles {
			if err := writeFile(filepath.Join(o.StageDir, d.key, filepath.FromSlash(name)), files[name], mtime); err != nil {
				return err
			}
		}
		for name, b := range d.layout.Files {
			rel, err := recordPath(name)
			if err != nil {
				return err
			}
			if err := writeFile(filepath.Join(o.StageDir, d.key, filepath.FromSlash(rel)), b, mtime); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeFile(p string, b []byte, mtime time.Time) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return fmt.Errorf("disk image: staging folder: %w", err)
	}
	if err := os.WriteFile(p, b, 0o600); err != nil {
		return fmt.Errorf("disk image: stage %s: %w", filepath.Base(p), err)
	}
	if err := os.Chtimes(p, mtime, mtime); err != nil {
		return fmt.Errorf("disk image: stage %s: %w", filepath.Base(p), err)
	}
	return nil
}

// placeholder makes path an empty sparse file of size bytes with mtime.
func placeholder(p string, size int64, mtime time.Time) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return fmt.Errorf("disk image: placeholder: %w", err)
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600) //nolint:gosec // G304: a path inside BombVault's own staging folder
	if err != nil {
		return fmt.Errorf("disk image: placeholder: %w", err)
	}
	err = f.Truncate(size)
	if cErr := f.Close(); err == nil {
		err = cErr
	}
	if err == nil {
		err = os.Chtimes(p, mtime, mtime)
	}
	if err != nil {
		return fmt.Errorf("disk image: placeholder: %w", err)
	}
	return nil
}

// stager copies segments into the staging folder.
type stager struct {
	buf   []byte
	zeros []byte
}

func newStager() *stager { return &stager{buf: make([]byte, ioSize), zeros: make([]byte, ioSize)} }

// write copies segment idx of the disk into p, reading only its used ranges
// and leaving zeros as holes, and returns the segment's hash.
func (s *stager) write(ctx context.Context, d *imgDisk, p string, idx int64, mtime time.Time) (hash, error) {
	off, n := idx*d.man.Segment, d.man.SegmentLen(idx)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return hash{}, fmt.Errorf("disk image: staging folder: %w", err)
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600) //nolint:gosec // G304: a path inside BombVault's own staging folder
	if err != nil {
		return hash{}, fmt.Errorf("disk image: stage segment: %w", err)
	}
	h := sha256.New()
	pos := off
	zero := func(to int64) {
		for pos < to {
			k := min(int64(len(s.zeros)), to-pos)
			h.Write(s.zeros[:k])
			pos += k
		}
	}
	werr := func() error {
		if err := f.Truncate(n); err != nil {
			return err
		}
		for _, r := range rangesIn(d.used, off, n) {
			zero(r.Off)
			for pos < r.Off+r.Len {
				if err := ctx.Err(); err != nil {
					return err
				}
				chunk := s.buf[:min(int64(len(s.buf)), r.Off+r.Len-pos)]
				if _, err := d.disk.ReadAt(chunk, pos); err != nil {
					return fmt.Errorf("read at %d: %w", pos, err)
				}
				h.Write(chunk)
				if err := backup.WriteSparse(f, chunk, pos-off); err != nil {
					return err
				}
				pos += int64(len(chunk))
			}
		}
		zero(off + n)
		return nil
	}()
	if cErr := f.Close(); werr == nil {
		werr = cErr
	}
	if werr == nil {
		werr = os.Chtimes(p, mtime, mtime)
	}
	if werr != nil {
		return hash{}, fmt.Errorf("disk image: stage segment %s/%s: %w", d.key, segmentPath(idx), werr)
	}
	var out hash
	h.Sum(out[:0])
	return out, nil
}

func forgetPartials(ctx context.Context, o BackupOptions) {
	snaps, err := o.Repo.Snapshots(ctx, PartialTag(o.SetID))
	if err != nil {
		log.Printf("disk image: %s: list intermediate snapshots: %v", o.SetID, err)
		return
	}
	var ids []string
	for _, s := range snaps {
		if slices.Contains(s.Tags, PartialTag(o.SetID)) {
			ids = append(ids, s.ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	if err := o.Repo.Forget(ctx, ids); err != nil {
		log.Printf("disk image: %s: forget intermediate snapshots: %v", o.SetID, err)
	}
}
