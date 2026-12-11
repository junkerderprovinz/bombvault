package diskimage

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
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
	// FileTables is how many NTFS volumes had their file table read.
	FileTables int
	// Registry is set when a Windows on the disk had its system registry
	// opened, and Boot when its ESP has the files Windows starts from.
	Registry, Boot bool
	// Mounts is how many fstab entries of a Linux on the disk named a file
	// system of the image, and Kernel the version of the kernel it starts.
	Mounts int
	Kernel string
}

// windowsBootFiles are what the ESP of a disk with Windows needs to start it.
var windowsBootFiles = []string{"EFI/Microsoft/Boot/bootmgfw.efi", "EFI/Microsoft/Boot/BCD"}

// Check reads every disk of a snapshot back the way a restore would start:
// the manifest, the layout and the used ranges, then up to sample segments
// that hold data, each compared with its hash. Then it looks for what a
// start needs: readable NTFS file tables, the registry and boot files of a
// Windows, and for a Linux the file systems of its fstab and a kernel with
// its initramfs. A problem there is a *CheckFailure.
func Check(ctx context.Context, repo Repo, snapshotID string, sample int) ([]CheckResult, error) {
	disks, err := SnapshotDisks(ctx, repo, snapshotID)
	if err != nil {
		return nil, err
	}
	var out []CheckResult
	var ids []fsID
	var roots []linuxRoot
	readers := map[string]io.ReaderAt{}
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
				return nil, checkFailure(ProblemDamaged, m.Key, "disk %s: segment %d does not match its hash", m.Key, idx)
			}
			res.Checked++
		}
		rd, err := OpenReader(ctx, repo, snapshotID, m.Key, 4)
		if err != nil {
			return nil, err
		}
		readers[m.Key] = rd
		var vols []fsID
		for _, p := range d.Layout.Partitions {
			id := identify(rd, p)
			id.disk = m.Key
			vols = append(vols, id)
			if id.kind != "ext4" {
				continue
			}
			v, err := OpenExt4(rd, p.Start, p.Size)
			if err != nil {
				continue
			}
			if fstab, err := v.ReadFile("/etc/fstab", fstabLimit); err == nil {
				roots = append(roots, linuxRoot{disk: len(out), vol: v, fstab: fstab})
			}
		}
		ids = append(ids, vols...)
		if res.FileTables, res.Registry, err = checkWindows(rd, vols); err != nil {
			return nil, err
		}
		if res.FileTables > 0 {
			if res.Boot, err = checkWindowsBoot(rd, d.Layout); err != nil {
				return nil, err
			}
		}
		out = append(out, res)
	}
	open := func(disk string) (io.ReaderAt, error) { return readers[disk], nil }
	for _, root := range roots {
		mounts, kernel, err := checkLinux(root, ids, open)
		if err != nil {
			return nil, err
		}
		res := &out[root.disk]
		res.Mounts += mounts
		res.Kernel = cmp.Or(res.Kernel, kernel)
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
// with Windows, and reports whether it found an ESP to look on.
func checkWindowsBoot(r io.ReaderAt, l Layout) (bool, error) {
	i := slices.IndexFunc(l.Partitions, func(p Partition) bool { return p.Role == RoleESP })
	if i < 0 {
		return false, nil
	}
	esp := l.Partitions[i]
	subject := fmt.Sprintf("p%d", esp.Index)
	v, err := openFAT(r, esp.Start, esp.Size)
	if err != nil {
		return false, checkFailure(ProblemBootFiles, subject, "the EFI system partition: %v", err)
	}
	for _, f := range windowsBootFiles {
		ok, err := v.exists(f)
		if err != nil {
			return false, checkFailure(ProblemBootFiles, subject, "the EFI system partition: %v", err)
		}
		if !ok {
			return false, checkFailure(ProblemBootFiles, f, "the EFI system partition has no %s, so Windows would not start from this disk", f)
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
