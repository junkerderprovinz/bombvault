package diskimage

import (
	"bytes"
	"container/list"
	"context"
	"fmt"
	"io"
	"path"
	"sync"
)

// Reader reads one disk of a snapshot like a raw image, for browsing its
// file systems without restoring it. It fetches a segment when a read first
// touches it and keeps the segments it read last.
type Reader struct {
	// ctx bounds every fetch, since ReadAt takes none of its own.
	ctx      context.Context
	repo     Repo
	snapshot string
	disk     storedDisk
	zeros    []byte

	mu     sync.Mutex
	max    int
	byIdx  map[int64]*list.Element
	recent *list.List
}

type cachedSegment struct {
	idx  int64
	data []byte
}

// OpenReader opens disk key of a snapshot, keeping up to segments segments
// in memory. An empty key picks the only disk of the snapshot.
func OpenReader(ctx context.Context, repo Repo, snapshotID, key string, segments int) (*Reader, error) {
	d, err := readDisk(ctx, repo, snapshotID, key)
	if err != nil {
		return nil, err
	}
	return &Reader{
		ctx: ctx, repo: repo, snapshot: snapshotID, disk: d,
		zeros: make([]byte, d.man.Segment),
		max:   max(segments, 1), byIdx: map[int64]*list.Element{}, recent: list.New(),
	}, nil
}

// Size is the size of the disk in bytes.
func (r *Reader) Size() int64 { return r.disk.man.Size }

// Layout is the partition table of the disk when the snapshot was taken.
func (r *Reader) Layout() Layout { return r.disk.layout }

// ReadAt reads the disk as the image stores it: what was in use, and zeros
// everywhere else.
func (r *Reader) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, fmt.Errorf("disk image: read at %d", off)
	}
	n := 0
	for n < len(p) && off < r.Size() {
		idx := off / r.disk.man.Segment
		seg, err := r.segment(idx)
		if err != nil {
			return n, err
		}
		k := copy(p[n:], seg[off-idx*r.disk.man.Segment:])
		n += k
		off += int64(k)
	}
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func (r *Reader) segment(idx int64) ([]byte, error) {
	size := r.disk.man.SegmentLen(idx)
	if len(rangesIn(r.disk.used, idx*r.disk.man.Segment, size)) == 0 {
		return r.zeros[:size], nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if e, ok := r.byIdx[idx]; ok {
		r.recent.MoveToFront(e)
		return e.Value.(*cachedSegment).data, nil
	}
	var buf bytes.Buffer
	buf.Grow(int(size))
	p := path.Join("/", r.disk.key, segmentPath(idx))
	if err := r.repo.Dump(r.ctx, r.snapshot, p, &buf); err != nil {
		return nil, fmt.Errorf("read segment %d of disk %s: %w", idx, r.disk.key, err)
	}
	if int64(buf.Len()) != size {
		return nil, fmt.Errorf("segment %d of disk %s holds %d bytes, want %d", idx, r.disk.key, buf.Len(), size)
	}
	r.byIdx[idx] = r.recent.PushFront(&cachedSegment{idx: idx, data: buf.Bytes()})
	for r.recent.Len() > r.max {
		last := r.recent.Back()
		r.recent.Remove(last)
		delete(r.byIdx, last.Value.(*cachedSegment).idx)
	}
	return buf.Bytes(), nil
}
