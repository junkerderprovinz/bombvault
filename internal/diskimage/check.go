package diskimage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"math/rand/v2"
	"path"
	"slices"
)

// CheckResult is what a check found for one disk of an image.
type CheckResult struct {
	Key      string
	Segments int64
	// Checked is how many segments were read back and matched their hash.
	Checked int
	// Boot is set when the disk holds Windows and its ESP has the files
	// Windows starts from.
	Boot bool
}

// windowsBootFiles are what the ESP of a disk with Windows needs to start it.
var windowsBootFiles = []string{"EFI/Microsoft/Boot/bootmgfw.efi", "EFI/Microsoft/Boot/BCD"}

// Check reads every disk of a snapshot back the way a restore would start:
// the manifest, the layout and the used ranges, then up to sample segments
// that hold data, each compared with its hash. A disk with an ESP and an
// NTFS volume must have the Windows boot files on its ESP.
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
		if res.Boot, err = checkWindowsBoot(ctx, repo, snapshotID, d); err != nil {
			return nil, fmt.Errorf("disk %s: %w", m.Key, err)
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

// checkWindowsBoot looks for the Windows boot files on the ESP of a disk
// that also holds an NTFS volume, and reports whether it looked.
func checkWindowsBoot(ctx context.Context, repo Repo, snapshotID string, d SnapshotDisk) (bool, error) {
	i := slices.IndexFunc(d.Layout.Partitions, func(p Partition) bool { return p.Role == RoleESP })
	if i < 0 {
		return false, nil
	}
	rd, err := OpenReader(ctx, repo, snapshotID, d.Manifest.Key, 4)
	if err != nil {
		return false, err
	}
	windows := slices.ContainsFunc(d.Layout.Partitions, func(p Partition) bool {
		_, err := OpenVolume(rd, p.Start, p.Size)
		return p.Role != RoleESP && err == nil
	})
	if !windows {
		return false, nil
	}
	esp := d.Layout.Partitions[i]
	v, err := openFAT(rd, esp.Start, esp.Size)
	if err != nil {
		return false, fmt.Errorf("the EFI system partition: %w", err)
	}
	for _, f := range windowsBootFiles {
		ok, err := v.exists(f)
		if err != nil {
			return false, fmt.Errorf("the EFI system partition: %w", err)
		}
		if !ok {
			return false, fmt.Errorf("the EFI system partition has no %s, so Windows would not start from this disk", f)
		}
	}
	return true, nil
}

// DifferingBytes is how many bytes of the disk key differ between snapshots
// a and b, counted in whole segments. Two images of a disk that changed its
// size differ everywhere.
func DifferingBytes(ctx context.Context, repo Repo, key, a, b string) (int64, error) {
	read := func(snap string) (Manifest, []hash, error) {
		var buf bytes.Buffer
		if err := repo.Dump(ctx, snap, path.Join("/", key, ManifestName), &buf); err != nil {
			return Manifest{}, nil, fmt.Errorf("disk %s: read its manifest: %w", key, err)
		}
		m, err := ParseManifest(buf.Bytes())
		if err != nil {
			return Manifest{}, nil, err
		}
		buf.Reset()
		if err := repo.Dump(ctx, snap, path.Join("/", key, hashesName), &buf); err != nil {
			return Manifest{}, nil, fmt.Errorf("disk %s: read segment hashes: %w", key, err)
		}
		hs, err := decodeHashes(buf.Bytes(), m.Segment, m.Count())
		return m, hs, err
	}
	ma, ha, err := read(a)
	if err != nil {
		return 0, err
	}
	mb, hb, err := read(b)
	if err != nil {
		return 0, err
	}
	if ma.Size != mb.Size || ma.Segment != mb.Segment {
		return ma.Size, nil
	}
	var n int64
	for idx := range ma.Count() {
		if ha[idx] != hb[idx] {
			n += ma.SegmentLen(idx)
		}
	}
	return n, nil
}
