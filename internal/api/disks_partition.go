package api

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
)

var (
	errPartitionNotInImage = errors.New("the disk in the image has no such partition")
	errPartitionGone       = errors.New("the target disk has no such partition")
	errPartitionSystem     = errors.New("the running system runs from this partition, so a restore cannot write to it; start the rescue stick for that")
	errPartitionInUse      = errors.New("the running system uses this partition, so a restore cannot write to it; start the rescue stick for that")
)

// diskPartitionAsk is what a restore of one partition onto a partition of a
// disk is planned from. Partitions go by the ids the page shows, such as p2.
type diskPartitionAsk struct {
	Image     string `json:"image"`
	Source    string `json:"source"`
	Partition string `json:"partition"`
	Target    string `json:"target"`
	Onto      string `json:"onto"`
}

// partitionFitView says whether a partition of a disk can take the chosen
// partition of the image; Refusal is the reason code when it cannot.
type partitionFitView struct {
	ID      string `json:"id"`
	Refusal string `json:"refusal,omitempty"`
}

type partitionTargetView struct {
	Disk       string             `json:"disk"`
	Partitions []partitionFitView `json:"partitions"`
}

// diskPartitionPlan is a restore plan with the one step of the partition
// and the partition of the target it goes onto.
type diskPartitionPlan struct {
	diskRestorePlan
	Onto diskPartitionView `json:"onto"`
}

type plannedPartitionRestore struct {
	plan   *diskimage.PartitionPlan
	target diskimage.Identity
	view   diskPartitionPlan
	repo   diskimage.Repo
}

// partitionOf finds the partition with the page's id in l.
func partitionOf(l diskimage.Layout, id string) (diskimage.Partition, bool) {
	i := slices.IndexFunc(l.Partitions, func(p diskimage.Partition) bool { return fmt.Sprintf("p%d", p.Index) == id })
	if i < 0 {
		return diskimage.Partition{}, false
	}
	return l.Partitions[i], true
}

// partitionRefusal says why partition p of a disk laid out as l cannot take
// a partition of need bytes, or nil when it can. A target refuses to open
// the disk the running system starts from, so every partition there is
// refused. A volume mounted on another disk is left to the target, which
// takes it from the system before the restore writes.
func partitionRefusal(l diskimage.Layout, p diskimage.Partition, need int64) error {
	running := l.System[diskimage.SystemRunning] == "true"
	mount := strings.TrimRight(strings.ToUpper(p.Mount), `\/`)
	switch {
	case p.Mount == "/" || mount == "C:" || running && p.Role == diskimage.RoleSystem:
		return errPartitionSystem
	case running:
		return errPartitionInUse
	case p.Size < need:
		return diskimage.ErrPartitionTooSmall
	}
	return nil
}

// partitionTargets lists every partition of the computer's disks with
// whether it can take the asked partition of the image.
func (s *Service) partitionTargets(ctx context.Context, ask diskPartitionAsk) ([]partitionTargetView, error) {
	_, disk, err := s.imageDisk(ctx, ask.Image, ask.Source)
	if err != nil {
		return nil, err
	}
	part, ok := partitionOf(disk.Layout, ask.Partition)
	if !ok {
		return nil, errPartitionNotInImage
	}
	src, err := s.diskSource()
	if err != nil {
		return nil, err
	}
	ids, err := src.List(ctx)
	if err != nil {
		return nil, err
	}
	desc, _ := src.(diskimage.Describer)
	out := make([]partitionTargetView, 0, len(ids))
	for _, id := range ids {
		v := partitionTargetView{Disk: diskID(id), Partitions: []partitionFitView{}}
		if desc != nil {
			l, err := desc.Describe(ctx, id)
			if err != nil {
				continue
			}
			for _, p := range l.Partitions {
				v.Partitions = append(v.Partitions, partitionFitView{ID: fmt.Sprintf("p%d", p.Index), Refusal: diskReason(partitionRefusal(l, p, part.Size))})
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// planPartitionRestore works out a restore of one partition of an image onto
// a partition of a disk of this computer, without writing anything.
func (s *Service) planPartitionRestore(ctx context.Context, ask diskPartitionAsk) (plannedPartitionRestore, error) {
	sides, err := s.restoreSides(ctx, ask.Image, ask.Source, ask.Target)
	if err != nil {
		return plannedPartitionRestore{}, err
	}
	part, ok := partitionOf(sides.source.Layout, ask.Partition)
	if !ok {
		return plannedPartitionRestore{}, errPartitionNotInImage
	}
	if keptAsFiles(sides.source.Layout, part) {
		return plannedPartitionRestore{}, errPartitionInFiles
	}
	onto, ok := partitionOf(sides.targetLayout, ask.Onto)
	if !ok {
		return plannedPartitionRestore{}, errPartitionGone
	}
	if err := partitionRefusal(sides.targetLayout, onto, part.Size); err != nil {
		return plannedPartitionRestore{}, err
	}
	plan, err := diskimage.PlanPartitionRestore(ctx, sides.repo, ask.Image, sides.source.Manifest.Key, part.Index, sides.target, onto)
	if err != nil {
		return plannedPartitionRestore{}, err
	}
	source := newDiskView(plan.Source, sides.source.Layout)
	target := newDiskView(sides.target, sides.targetLayout)
	v := diskPartitionPlan{diskRestorePlan: diskRestorePlan{Source: source, Target: target, WriteBytes: plan.Used()}}
	v.Image = diskImageView{ID: ask.Image, SetID: sides.ref.set.ID, Disks: []diskView{source}}
	step := diskPlanStep{Start: onto.Start, Bytes: onto.Size, Action: "write", WriteBytes: v.WriteBytes}
	if plan.Grows() {
		step.Action = "grow"
	}
	for _, pv := range source.Partitions {
		if pv.ID == ask.Partition {
			step.Partition = pv
		}
	}
	for _, pv := range target.Partitions {
		if pv.ID == ask.Onto {
			v.Onto = pv
		}
	}
	v.Steps = []diskPlanStep{step}
	v.Minutes = restoreMinutes(v.WriteBytes)
	return plannedPartitionRestore{plan: plan, target: sides.target, view: v, repo: sides.repo}, nil
}

// StartPartitionRestore starts a planned partition restore once typed
// matches the target disk's model, and returns the job that follows it.
func (s *Service) StartPartitionRestore(ctx context.Context, ask diskPartitionAsk, typed string) (diskRestoreJobView, error) {
	pr, err := s.planPartitionRestore(ctx, ask)
	if err != nil {
		return diskRestoreJobView{}, err
	}
	if !strings.EqualFold(strings.TrimSpace(typed), strings.TrimSpace(pr.target.Model)) {
		return diskRestoreJobView{}, errDiskTypedName
	}
	step := pr.view.Steps[0]
	view := diskRestoreJobView{TotalBytes: pr.view.WriteBytes, BitLocker: windowsBitLocker(step.Partition)}
	// The result names a grown partition by where it lies on the target,
	// and what lies there is the partition of the image.
	named := step.Partition
	named.ID = pr.view.Onto.ID
	return s.startRestoreJob(ctx, []diskimage.Identity{pr.target}, view, diskView{Partitions: []diskPartitionView{named}}, func(ctx context.Context, ts []diskimage.Target, _ *diskRestoreJob) (diskimage.RestoreResult, error) {
		t := ts[0]
		return diskimage.RestorePartition(ctx, diskimage.PartitionRestoreOptions{Repo: pr.repo, Plan: pr.plan, Target: t})
	})
}

// keptAsFiles tells whether a file mode image holds the file system of p as
// files rather than blocks: one the running system had mounted, apart from
// the boot partitions.
func keptAsFiles(l diskimage.Layout, p diskimage.Partition) bool {
	if l.System["linux.mode"] != linuxdisk.ModeFiles {
		return false
	}
	switch p.Role {
	case diskimage.RoleESP, diskimage.RoleBIOSBoot, diskimage.RoleMSR:
		return false
	}
	return p.Mount != ""
}
