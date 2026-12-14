package diskimage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/junkerderprovinz/bombvault/internal/progress"
)

// ErrCloneSameDisk means the target is the disk being copied.
var ErrCloneSameDisk = errors.New("the target is the disk being copied")

// cloneChunk is how much of a used range a clone reads and writes at once.
var cloneChunk = 4 << 20

// CheckClone says whether a disk like target may take a copy of a disk like
// source. bootDisk is true for the disk the running system starts from.
func CheckClone(source, target Identity, bootDisk bool) error {
	switch {
	case bootDisk:
		return ErrTargetBoot
	case sameDiskIdentity(source, target):
		return ErrCloneSameDisk
	}
	return nil
}

// sameDiskIdentity says whether a and b can be one disk. A disk that names neither a
// serial nor a GUID could be any, so it counts as different.
func sameDiskIdentity(a, b Identity) bool {
	if a.Model != b.Model {
		return false
	}
	if a.Serial != "" || b.Serial != "" {
		return a.Serial == b.Serial
	}
	return a.GUID != "" && a.GUID == b.GUID
}

// PlanClone works out how the disk src goes onto a disk like target. The
// plan lays the partitions out the way PlanRestore does, so a bigger target
// can grow or move partitions the same way.
func PlanClone(ctx context.Context, src Disk, target Identity, grow string) (*Plan, error) {
	l := src.Layout()
	size := l.Identity.Size
	used, err := src.Used(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the blocks in use: %w", err)
	}
	used = append(slices.Clone(used), Range{Off: 0, Len: int64(len(l.Head))}, Range{Off: size - int64(len(l.Tail)), Len: int64(len(l.Tail))})
	used = normalizeRanges(used, size)
	m := Manifest{Version: manifestVersion, Identity: l.Identity, Size: size, Segment: segmentFor(size)}
	for _, r := range used {
		m.Used += r.Len
	}
	return planOnto(storedDisk{man: m, layout: l, used: used, head: slices.Clone(l.Head), tail: slices.Clone(l.Tail)}, "", target, grow)
}

// CloneOptions is one disk being copied onto another.
type CloneOptions struct {
	Source Disk
	Plan   *Plan
	Target Target
}

// CloneResult counts the bytes copied and says for each partition that got
// bigger whether its file system fills it.
type CloneResult struct {
	Copied int64
	Grown  []GrownPartition
}

// Clone copies the used blocks of the source onto the target the way the plan
// lays them out: the partition tables first, then the data, and syncs the
// target. Progress goes to the sink of ctx as a percentage.
func Clone(ctx context.Context, o CloneOptions) (CloneResult, error) {
	p := o.Plan
	if p == nil {
		return CloneResult{}, errors.New("clone without a plan")
	}
	if err := p.checkTarget(o.Target); err != nil {
		return CloneResult{}, err
	}
	if err := p.writeTables(o.Target); err != nil {
		return CloneResult{}, err
	}
	report := progress.SinkFrom(ctx)
	mw := &mapWriter{w: o.Target, regions: p.regions}
	buf := make([]byte, cloneChunk)
	var res CloneResult
	for _, r := range p.used {
		for off := r.Off; off < r.Off+r.Len; {
			if err := ctx.Err(); err != nil {
				return res, fmt.Errorf("clone stopped: %w", err)
			}
			b := buf[:min(int64(len(buf)), r.Off+r.Len-off)]
			if _, err := o.Source.ReadAt(b, off); err != nil && !errors.Is(err, io.EOF) {
				return res, fmt.Errorf("read the source at %d: %w", off, err)
			}
			if _, err := mw.WriteAt(b, off); err != nil {
				return res, fmt.Errorf("write the target for %d: %w", off, err)
			}
			off += int64(len(b))
			res.Copied += int64(len(b))
			if report != nil {
				report(float64(res.Copied) / float64(p.man.Used) * 100)
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return res, fmt.Errorf("clone stopped: %w", err)
	}
	if err := o.Target.Sync(); err != nil {
		return res, fmt.Errorf("flush the target disk: %w", err)
	}
	res.Grown = growFileSystems(ctx, o.Target, p.Partitions)
	return res, nil
}
