package diskimage

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// A disk image snapshot holds every disk of a set in a folder of its own,
// named by the disk's key:
//
//	bombvault-disks.json
//	<key>/bombvault-disk.json
//	<key>/layout/head.bin, tail.bin, layout.json
//	<key>/layout/files/...
//	<key>/used.bin
//	<key>/hashes.bin
//	<key>/seg/NNN/NNNNNNNN
//
// Segments sit 256 to a folder, so a run that changes a few of them rewrites
// only the trees of the folders they are in.
const (
	// SetManifestName lists the disks at the snapshot's root.
	SetManifestName = "bombvault-disks.json"
	// ManifestName describes one disk inside its folder.
	ManifestName     = "bombvault-disk.json"
	tagPrefix        = "disk:"
	partialTagPrefix = "disk-partial:"
	filesTagPrefix   = "disk-files:"
	runTagPrefix     = "disk-run:"

	manifestVersion = 1
	segmentsPerDir  = 256
	maxSegments     = 65536
	minSegmentSize  = 8 << 20
)

// SetTag is the tag every snapshot of the disk set carries.
func SetTag(setID string) string { return tagPrefix + setID }

// PartialTag marks the intermediate snapshots of one run of the disk set.
func PartialTag(setID string) string { return partialTagPrefix + setID }

// FilesTag is the tag of the snapshots that hold the file sets of the disk
// set's file mode images.
func FilesTag(setID string) string { return filesTagPrefix + setID }

// RunTag ties the snapshots of one run together: the image and the file
// sets it keeps beside its blocks.
func RunTag(run string) string { return runTagPrefix + run }

// SegmentSize is the segment size for a disk of size bytes: 8 MiB, doubled
// until the disk needs no more than 65536 segments.
func SegmentSize(size int64) int64 {
	seg := int64(minSegmentSize)
	for size > seg*maxSegments {
		seg *= 2
	}
	return seg
}

// segmentFor is SegmentSize with a floor the tests lower to keep images small.
var segmentFor = SegmentSize

// SetManifest lists the disks of a snapshot in the order of the set.
type SetManifest struct {
	Version int      `json:"version"`
	Set     string   `json:"set"`
	Disks   []string `json:"disks"`
}

// Manifest describes one disk of a snapshot.
type Manifest struct {
	Version  int      `json:"version"`
	Key      string   `json:"key"`
	Identity Identity `json:"identity"`
	Size     int64    `json:"size"`
	Segment  int64    `json:"segment"`
	// Used is how many bytes of the disk held data.
	Used int64 `json:"used"`
}

// Count is the number of segments of the disk.
func (m Manifest) Count() int64 { return (m.Size + m.Segment - 1) / m.Segment }

// SegmentLen is the length of segment idx; only the last one can be short.
func (m Manifest) SegmentLen(idx int64) int64 { return min(m.Segment, m.Size-idx*m.Segment) }

// ParseManifest reads a disk manifest and checks that it is one this
// version can restore.
func ParseManifest(b []byte) (Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return Manifest{}, fmt.Errorf("disk manifest: %w", err)
	}
	if m.Version != manifestVersion {
		return Manifest{}, fmt.Errorf("disk manifest: unknown version %d", m.Version)
	}
	if !keyRe.MatchString(m.Key) || m.Size <= 0 || m.Segment <= 0 || m.Count() > maxSegments {
		return Manifest{}, errors.New("disk manifest: the entry is incomplete")
	}
	return m, nil
}

func parseSetManifest(b []byte) (SetManifest, error) {
	var m SetManifest
	if err := json.Unmarshal(b, &m); err != nil {
		return SetManifest{}, fmt.Errorf("disk set manifest: %w", err)
	}
	if m.Version != manifestVersion {
		return SetManifest{}, fmt.Errorf("disk set manifest: unknown version %d", m.Version)
	}
	for _, k := range m.Disks {
		if !keyRe.MatchString(k) {
			return SetManifest{}, fmt.Errorf("disk set manifest: bad disk key %q", k)
		}
	}
	return m, nil
}

var (
	keyRe      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	keyCleanRe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)
)

// diskKeys names the folder of each disk: its serial, else its GUID, else
// "disk", made safe for a path and unique within the set. The name follows
// the disk, so the next run finds its segments at the same path.
func diskKeys(ids []Identity) []string {
	keys := make([]string, len(ids))
	seen := map[string]bool{}
	for i, id := range ids {
		base := ""
		for _, s := range []string{id.Serial, id.GUID} {
			if base = strings.Trim(keyCleanRe.ReplaceAllString(strings.TrimSpace(s), "-"), "-._"); base != "" {
				break
			}
		}
		if base == "" {
			base = "disk"
		}
		if len(base) > 56 {
			base = base[:56]
		}
		k := base
		for n := 2; seen[strings.ToLower(k)]; n++ {
			k = fmt.Sprintf("%s-%d", base, n)
		}
		seen[strings.ToLower(k)] = true
		keys[i] = k
	}
	return keys
}

// Paths inside one disk's folder.
const (
	headName   = "layout/head.bin"
	tailName   = "layout/tail.bin"
	layoutName = "layout/layout.json"
	usedName   = "used.bin"
	hashesName = "hashes.bin"
	segDir     = "seg"
)

// recordsDir holds the records of a disk's layout, by their names.
const recordsDir = "layout/files"

// recordPath is where the record name goes inside the disk's folder. A
// name that would leave the records folder is refused.
func recordPath(name string) (string, error) {
	clean := path.Clean(name)
	if name == "" || clean != name || path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("disk image: record name %q", name)
	}
	return path.Join(recordsDir, clean), nil
}

// metaFiles are the files besides the segments every run writes per disk.
var metaFiles = []string{ManifestName, headName, tailName, layoutName, usedName, hashesName}

func segmentPath(idx int64) string {
	return fmt.Sprintf("%s/%03d/%08d", segDir, idx/segmentsPerDir, idx)
}

// segmentFromPath is the index of a segment file at p, relative to the
// disk's folder, when p is where that segment belongs.
func segmentFromPath(p string) (int64, bool) {
	dir, name := path.Split(p)
	if len(name) != 8 {
		return 0, false
	}
	var idx int64
	for _, c := range name {
		if c < '0' || c > '9' {
			return 0, false
		}
		idx = idx*10 + int64(c-'0')
	}
	return idx, dir == path.Dir(segmentPath(idx))+"/"
}

type hash = [sha256.Size]byte

var (
	hashesMagic = []byte("BVSH")
	usedMagic   = []byte("BVUR")
)

// encodeHashes writes the per-segment hashes behind a header with the
// segment size, so a file left from another layout is never mistaken.
func encodeHashes(seg int64, hs []hash) []byte {
	b := make([]byte, 0, 24+len(hs)*sha256.Size)
	b = append(b, hashesMagic...)
	b = binary.LittleEndian.AppendUint32(b, 1)
	b = put64(b, seg)
	b = put64(b, int64(len(hs)))
	for _, h := range hs {
		b = append(b, h[:]...)
	}
	return b
}

func decodeHashes(b []byte, seg, count int64) ([]hash, error) {
	if len(b) < 24 || !bytes.Equal(b[:4], hashesMagic) || binary.LittleEndian.Uint32(b[4:]) != 1 {
		return nil, errors.New("segment hashes: not a hashes file")
	}
	if get64(b[8:]) != seg || get64(b[16:]) != count {
		return nil, errors.New("segment hashes: made for another layout")
	}
	if int64(len(b)-24) != count*sha256.Size {
		return nil, errors.New("segment hashes: cut short")
	}
	hs := make([]hash, count)
	for i := range hs {
		copy(hs[i][:], b[24+i*sha256.Size:])
	}
	return hs, nil
}

// put64 and get64 store offsets, sizes and counts. A negative value read
// back fails the caller's range checks.
func put64(b []byte, v int64) []byte { return binary.LittleEndian.AppendUint64(b, uint64(v)) } //nolint:gosec // G115: offsets and counts are never negative

func get64(b []byte) int64 { return int64(binary.LittleEndian.Uint64(b)) } //nolint:gosec // G115: see put64

func set64(b []byte, v int64) { binary.LittleEndian.PutUint64(b, uint64(v)) } //nolint:gosec // G115: see put64

func encodeUsed(used []Range) []byte {
	b := make([]byte, 0, 16+len(used)*16)
	b = append(b, usedMagic...)
	b = binary.LittleEndian.AppendUint32(b, 1)
	b = put64(b, int64(len(used)))
	for _, r := range used {
		b = put64(b, r.Off)
		b = put64(b, r.Len)
	}
	return b
}

// normalizeRanges sorts rs, clips them to [0, size) and merges the ones that
// overlap or touch.
func normalizeRanges(rs []Range, size int64) []Range {
	var out []Range
	for _, r := range rs {
		lo, hi := max(r.Off, 0), min(r.Off+r.Len, size)
		if hi > lo {
			out = append(out, Range{Off: lo, Len: hi - lo})
		}
	}
	slices.SortFunc(out, func(a, b Range) int { return int(min(max(a.Off-b.Off, -1), 1)) })
	merged := out[:0]
	for _, r := range out {
		if n := len(merged); n > 0 && r.Off <= merged[n-1].Off+merged[n-1].Len {
			merged[n-1].Len = max(merged[n-1].Off+merged[n-1].Len, r.Off+r.Len) - merged[n-1].Off
			continue
		}
		merged = append(merged, r)
	}
	return merged
}

// rangesIn is the part of the sorted ranges that lies in [off, off+n).
func rangesIn(rs []Range, off, n int64) []Range {
	var out []Range
	i := sort.Search(len(rs), func(i int) bool { return rs[i].Off+rs[i].Len > off })
	for _, r := range rs[i:] {
		if r.Off >= off+n {
			break
		}
		lo, hi := max(r.Off, off), min(r.Off+r.Len, off+n)
		if hi > lo {
			out = append(out, Range{Off: lo, Len: hi - lo})
		}
	}
	return out
}

func decodeUsed(b []byte, size int64) ([]Range, error) {
	if len(b) < 16 || !bytes.Equal(b[:4], usedMagic) || binary.LittleEndian.Uint32(b[4:]) != 1 {
		return nil, errors.New("used ranges: not a ranges file")
	}
	n := get64(b[8:])
	if n < 0 || int64(len(b)-16) != n*16 {
		return nil, errors.New("used ranges: cut short")
	}
	out := make([]Range, n)
	var end int64
	for i := range out {
		r := Range{Off: get64(b[16+i*16:]), Len: get64(b[24+i*16:])}
		if r.Off < end || r.Len <= 0 || r.Off+r.Len > size {
			return nil, errors.New("used ranges: out of order or past the disk")
		}
		end = r.Off + r.Len
		out[i] = r
	}
	return out, nil
}
