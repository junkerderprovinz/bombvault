package diskimage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"math/rand/v2"
	"path"
)

// CheckResult is what a check found for one disk of an image.
type CheckResult struct {
	Key      string
	Segments int64
	// Checked is how many segments were read back and matched their hash.
	Checked int
}

// Check reads every disk of a snapshot back the way a restore would start:
// the manifest, the layout and the used ranges, and then up to sample
// segments that hold data, each compared with its hash.
func Check(ctx context.Context, repo Repo, snapshotID string, sample int) ([]CheckResult, error) {
	disks, err := SnapshotDisks(ctx, repo, snapshotID)
	if err != nil {
		return nil, err
	}
	var out []CheckResult
	for _, d := range disks {
		m := d.Manifest
		if _, err := PlanRestore(ctx, repo, snapshotID, m.Key, m.Identity, GrowNone); err != nil {
			return nil, fmt.Errorf("disk %s: %w", m.Key, err)
		}
		var buf bytes.Buffer
		if err := repo.Dump(ctx, snapshotID, path.Join("/", m.Key, hashesName), &buf); err != nil {
			return nil, fmt.Errorf("disk %s: read segment hashes: %w", m.Key, err)
		}
		hashes, err := decodeHashes(buf.Bytes(), m.Segment, m.Count())
		if err != nil {
			return nil, fmt.Errorf("disk %s: %w", m.Key, err)
		}
		res := CheckResult{Key: m.Key, Segments: m.Count()}
		for _, idx := range sampleSegments(hashes, m, sample) {
			h := sha256.New()
			p := path.Join("/", m.Key, segmentPath(idx))
			if err := repo.Dump(ctx, snapshotID, p, h); err != nil {
				return nil, fmt.Errorf("disk %s: read segment %d: %w", m.Key, idx, err)
			}
			var got hash
			h.Sum(got[:0])
			if got != hashes[idx] {
				return nil, fmt.Errorf("disk %s: segment %d does not match its hash", m.Key, idx)
			}
			res.Checked++
		}
		out = append(out, res)
	}
	return out, nil
}

// sampleSegments picks up to n segments that hold data, at random, so checks
// that follow one another cover different parts of the disk.
func sampleSegments(hashes []hash, m Manifest, n int) []int64 {
	h := newSegmentHasher()
	var used []int64
	for idx := range m.Count() {
		empty, _ := h.sum(context.Background(), nil, nil, 0, m.SegmentLen(idx))
		if hashes[idx] != empty {
			used = append(used, idx)
		}
	}
	rand.Shuffle(len(used), func(i, j int) { used[i], used[j] = used[j], used[i] }) //nolint:gosec // G404: which segments a check samples needs no secrecy
	return used[:min(n, len(used))]
}
