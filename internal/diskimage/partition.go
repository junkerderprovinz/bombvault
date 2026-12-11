package diskimage

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/junkerderprovinz/bombvault/internal/progress"
)

// ErrPartitionTooSmall means the target partition cannot hold the partition
// of the image.
var ErrPartitionTooSmall = errors.New("the target partition is smaller than the partition in the image")

// ErrPartitionMounted means the target partition is mounted and the target
// cannot take it from the system.
var ErrPartitionMounted = errors.New("the target partition is mounted, and this computer can't take it from the system for the restore")

// PartitionPlan is what a restore of one partition of a snapshot onto a
// partition of a target disk will do. The target's partition table and its
// other partitions stay as they are.
type PartitionPlan struct {
	Snapshot  string    `json:"snapshot"`
	Key       string    `json:"key"`
	Source    Identity  `json:"source"`
	Partition Partition `json:"partition"`
	Target    Identity  `json:"target"`
	Onto      Partition `json:"onto"`

	segs storedSegments
}

// Grows reports whether the target partition is bigger than the partition
// of the image.
func (p *PartitionPlan) Grows() bool { return p.Onto.Size > p.Partition.Size }

// Used is how many bytes of the partition held data.
func (p *PartitionPlan) Used() int64 {
	var sum int64
	for _, r := range rangesIn(p.segs.used, p.Partition.Start, p.Partition.Size) {
		sum += r.Len
	}
	return sum
}

// PlanPartitionRestore reads partition index of disk key of a snapshot and
// works out how it goes onto partition onto of a disk like target. An empty
// key picks the only disk of the snapshot.
func PlanPartitionRestore(ctx context.Context, repo Repo, snapshotID, key string, index int, target Identity, onto Partition) (*PartitionPlan, error) {
	d, err := readDisk(ctx, repo, snapshotID, key)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(d.layout.Partitions, func(p Partition) bool { return p.Index == index })
	if i < 0 {
		return nil, fmt.Errorf("the disk in the image has no partition %d", index)
	}
	part := d.layout.Partitions[i]
	if target.Sector != 0 && d.man.Identity.Sector != 0 && target.Sector != d.man.Identity.Sector {
		return nil, fmt.Errorf("the target disk uses %d-byte sectors and the disk in the image %d-byte ones", target.Sector, d.man.Identity.Sector)
	}
	if onto.Start <= 0 || onto.Start+onto.Size > target.Size {
		return nil, fmt.Errorf("partition %d does not lie inside the target disk", onto.Index)
	}
	if onto.Size < part.Size {
		return nil, fmt.Errorf("%w (%d bytes, the partition needs %d)", ErrPartitionTooSmall, onto.Size, part.Size)
	}
	return &PartitionPlan{
		Snapshot: snapshotID, Key: d.key, Source: d.man.Identity, Partition: part, Target: target, Onto: onto,
		segs: storedSegments{repo: repo, snapshot: snapshotID, key: d.key, man: d.man, used: d.used},
	}, nil
}

// PartitionRestoreOptions is one partition of a snapshot going onto a
// partition of a target.
type PartitionRestoreOptions struct {
	Repo   Repo
	Plan   *PartitionPlan
	Target Target
}

// RestorePartition writes the partition of a plan into the target partition
// and syncs the target, with the partition locked when the target asks for
// that, then lets the file system fill a bigger target partition.
func RestorePartition(ctx context.Context, o PartitionRestoreOptions) (RestoreResult, error) {
	p := o.Plan
	if p == nil {
		return RestoreResult{}, errors.New("restore without a plan")
	}
	if id := o.Target.Identity(); id.Size != p.Target.Size || id.Serial != p.Target.Serial {
		return RestoreResult{}, errors.New("the target disk is not the one the plan was made for")
	}
	segs := p.segs
	segs.repo = o.Repo
	first := p.Partition.Start / segs.man.Segment
	last := (p.Partition.Start + p.Partition.Size - 1) / segs.man.Segment
	only := make([]int64, 0, last-first+1)
	for idx := first; idx <= last; idx++ {
		only = append(only, idx)
	}
	mw := &mapWriter{w: o.Target, regions: paint([]region{{off: 0, len: segs.man.Size}}, region{
		off: p.Partition.Start, len: p.Partition.Size, delta: p.Onto.Start - p.Partition.Start, write: true,
	})}
	if outer := progress.SinkFrom(ctx); outer != nil {
		mw.done = func(off int64) { outer(float64(off-p.Partition.Start) / float64(p.Partition.Size) * 100) }
	}

	unlock := func() error { return nil }
	l, canLock := o.Target.(PartitionLocker)
	switch {
	case canLock:
		var err error
		if unlock, err = l.LockPartition(ctx, p.Onto); err != nil {
			return RestoreResult{}, fmt.Errorf("take the target partition from the system: %w", err)
		}
	case p.Onto.Mount != "":
		return RestoreResult{}, ErrPartitionMounted
	}
	err := segs.write(ctx, mw, only)
	if err == nil {
		if err = o.Target.Sync(); err != nil {
			err = fmt.Errorf("flush the target disk: %w", err)
		}
	}
	if uErr := unlock(); uErr != nil {
		err = errors.Join(err, fmt.Errorf("give the target partition back to the system: %w", uErr))
	}
	if err != nil {
		return RestoreResult{}, err
	}
	res := RestoreResult{Written: int64(len(only))}
	res.Grown = growFileSystems(ctx, o.Target, []PlannedPartition{{Partition: p.landed(), NewStart: p.Onto.Start, NewSize: p.Onto.Size}})
	return res, nil
}

// landed is the partition of the image as it lies in the target partition
// before it grows: its content with the place and table entry of the target.
func (p *PartitionPlan) landed() Partition {
	part := p.Partition
	part.Index, part.Start, part.GUID, part.Type, part.Name, part.Attrs, part.Mount = p.Onto.Index, p.Onto.Start, p.Onto.GUID, p.Onto.Type, p.Onto.Name, p.Onto.Attrs, p.Onto.Mount
	return part
}
