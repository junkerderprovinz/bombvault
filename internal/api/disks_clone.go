package api

import (
	"context"
	"errors"
	"slices"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

var (
	errCloneSame       = errors.New("the target is the disk being copied")
	errCloneSourceGone = errors.New("the disk to copy is not attached to this computer")
)

// diskCloneAsk names the disk to copy and the disk that takes the copy.
type diskCloneAsk struct {
	Source string `json:"source"`
	Target string `json:"target"`
	// Grow lets the system partition fill the room of a bigger target.
	Grow bool `json:"grow"`
}

// diskClonePlan is what a clone writes, shown before the person confirms.
type diskClonePlan struct {
	Source     diskView       `json:"source"`
	Target     diskView       `json:"target"`
	Steps      []diskPlanStep `json:"steps"`
	WriteBytes int64          `json:"writeBytes"`
	Minutes    int64          `json:"minutes"`
}

// plannedClone is a clone worked out with its source disk open.
type plannedClone struct {
	plan   *diskimage.Plan
	view   diskClonePlan
	source diskimage.Identity
	target diskimage.Identity
	disk   diskimage.Disk
	src    diskimage.Source
}

func (p plannedClone) close() { _ = p.disk.Close() }

// planDiskClone works out a copy of one disk onto another without writing.
// The caller closes the result.
func (s *Service) planDiskClone(ctx context.Context, ask diskCloneAsk) (plannedClone, error) {
	if ask.Source == ask.Target {
		return plannedClone{}, errCloneSame
	}
	src, err := s.diskSource()
	if err != nil {
		return plannedClone{}, err
	}
	ids, err := src.List(ctx)
	if err != nil {
		return plannedClone{}, err
	}
	i := slices.IndexFunc(ids, func(id diskimage.Identity) bool { return diskID(id) == ask.Source })
	j := slices.IndexFunc(ids, func(id diskimage.Identity) bool { return diskID(id) == ask.Target })
	switch {
	case i < 0:
		return plannedClone{}, errCloneSourceGone
	case j < 0:
		return plannedClone{}, errDiskTargetGone
	}
	source, target := ids[i], ids[j]
	var targetLayout diskimage.Layout
	if desc, ok := src.(diskimage.Describer); ok {
		targetLayout, _ = desc.Describe(ctx, target)
	}
	if targetLayout.System[diskimage.SystemRunning] == "true" {
		return plannedClone{}, errDiskTargetSystem
	}
	if err := diskimage.CheckClone(source, target, false); err != nil {
		return plannedClone{}, err
	}
	opened, err := src.Open(ctx, []diskimage.Identity{source})
	if err != nil {
		return plannedClone{}, err
	}
	disk := opened[0]
	grow := diskimage.GrowNone
	if ask.Grow && target.Size > source.Size {
		grow = diskimage.GrowSystem
	}
	plan, err := diskimage.PlanClone(ctx, disk, target, grow)
	if err != nil {
		_ = disk.Close()
		return plannedClone{}, err
	}
	srcView := newDiskView(plan.Source, disk.Layout())
	v := diskClonePlan{
		Source: srcView, Target: newDiskView(target, targetLayout),
		Steps: planSteps(plan, srcView), WriteBytes: plan.Used(), Minutes: restoreMinutes(plan.Used()),
	}
	return plannedClone{plan: plan, view: v, source: source, target: target, disk: disk, src: src}, nil
}

// StartDiskClone copies a disk onto another in the background and returns
// the job that follows it. The target is wiped, so the person has confirmed
// the plan that names its model, size and serial before this runs.
func (s *Service) StartDiskClone(ctx context.Context, ask diskCloneAsk) (diskRestoreJobView, error) {
	pc, err := s.planDiskClone(ctx, ask)
	if err != nil {
		return diskRestoreJobView{}, err
	}
	view := diskRestoreJobView{TotalBytes: pc.view.WriteBytes}
	job, err := s.startRestoreJob(ctx, []diskimage.Identity{pc.target}, view, pc.view.Source, func(ctx context.Context, ts []diskimage.Target, job *diskRestoreJob) (diskimage.RestoreResult, error) {
		defer pc.close()
		res, err := diskimage.Clone(ctx, diskimage.CloneOptions{Source: pc.disk, Plan: pc.plan, Target: ts[0]})
		if b, ok := ts[0].(diskimage.BootPreparer); ok && err == nil && pc.view.Source.OS == "windows" && movedRecovery(pc.plan) {
			job.setPhase("boot")
			job.setBoot(prepareBoot(ctx, b, diskimage.BootOptions{Drivers: true, MovedRecovery: true}))
		}
		return diskimage.RestoreResult{Grown: res.Grown}, err
	})
	if err != nil {
		pc.close()
	}
	return job, err
}

// CancelDiskJob asks the running copy or restore id names to stop. What it
// wrote stays on the target.
func (s *Service) CancelDiskJob(id string) bool {
	s.disks.mu.Lock()
	job, ok := s.disks.jobs[id]
	s.disks.mu.Unlock()
	if !ok {
		return false
	}
	job.mu.Lock()
	job.stopped = job.view.Phase == "write"
	cancel := job.cancel
	job.mu.Unlock()
	cancel()
	return true
}
