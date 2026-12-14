package rescue

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"slices"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/progress"
)

// CloneAsk names the disk to copy and the disk that takes the copy.
type CloneAsk struct {
	Source string `json:"source"`
	Target string `json:"target"`
	// Grow lets the system partition fill the room of a bigger target.
	Grow bool `json:"grow"`
}

// ClonePlan is what a clone writes, before anything is written.
type ClonePlan struct {
	Source     DiskView   `json:"source"`
	Target     DiskView   `json:"target"`
	Steps      []PlanStep `json:"steps"`
	WriteBytes int64      `json:"writeBytes"`
	Minutes    int        `json:"minutes"`

	core *diskimage.Plan
	dev  diskimage.BlockDevice
	disk diskimage.Disk
}

func (p *ClonePlan) close() { _ = p.disk.Close() }

// PlanClone works out what copying ask.Source onto ask.Target writes.
func (s *Service) PlanClone(ctx context.Context, ask CloneAsk) (*ClonePlan, error) {
	p, err := s.planClone(ctx, ask)
	if err != nil {
		return nil, err
	}
	p.close()
	return p, nil
}

// planClone checks the pair and reads the blocks of the source in use. The
// caller closes the plan.
func (s *Service) planClone(ctx context.Context, ask CloneAsk) (*ClonePlan, error) {
	disks, err := s.liveDisks(ctx)
	if err != nil {
		return nil, err
	}
	find := func(id string) (liveDisk, error) {
		i := slices.IndexFunc(disks, func(d liveDisk) bool { return d.view.ID == id })
		if i < 0 {
			return liveDisk{}, ErrNoDisk
		}
		return disks[i], nil
	}
	source, err := find(ask.Source)
	if err != nil {
		return nil, err
	}
	target, err := find(ask.Target)
	if err != nil {
		return nil, err
	}
	switch {
	case source.view.ID == target.view.ID:
		return nil, diskimage.ErrCloneSameDisk
	case source.view.System || target.view.System:
		return nil, ErrOnStick
	case target.dev.Identity.Size < source.dev.Identity.Size:
		return nil, ErrTooSmall
	}
	if err := diskimage.CheckClone(source.dev.Identity, target.dev.Identity, target.view.System); err != nil {
		return nil, err
	}
	if err := s.release(ctx, source.dev.Partitions); err != nil {
		return nil, err
	}
	usage, err := diskimage.ReadUsage(s.Root)
	if err != nil {
		return nil, err
	}
	if why := usage.Busy(target.dev.Name); why != "" {
		return nil, fmt.Errorf("%w: %s", diskimage.ErrTargetBusy, why)
	}
	if why := usage.Busy(source.dev.Name); why != "" {
		return nil, fmt.Errorf("%w: %s", ErrBackupBusy, why)
	}
	fs, err := fileSystems(ctx, s.Run)
	if err != nil {
		return nil, err
	}
	src := stickSource{root: s.Root, work: filepath.Join(s.Work, "domains"), run: s.Run, dev: source.dev, fs: fs}
	opened, err := src.Open(ctx, nil)
	if err != nil {
		return nil, err
	}
	grow := diskimage.GrowNone
	if ask.Grow && target.dev.Identity.Size > source.dev.Identity.Size {
		grow = diskimage.GrowSystem
	}
	core, err := diskimage.PlanClone(ctx, opened[0], target.dev.Identity, grow)
	if errors.Is(err, diskimage.ErrTargetTooSmall) {
		err = ErrTooSmall
	}
	if err != nil {
		_ = opened[0].Close()
		return nil, err
	}
	p := &ClonePlan{Source: source.view, Target: target.view, Steps: cloneSteps(core), WriteBytes: core.Used(), core: core, dev: target.dev, disk: opened[0]}
	p.Minutes = int(max(1, (p.WriteBytes+throughput*60-1)/(throughput*60)))
	return p, nil
}

// cloneSteps are what the plan does with each partition of the source.
func cloneSteps(core *diskimage.Plan) []PlanStep {
	steps := make([]PlanStep, 0, len(core.Partitions))
	for _, pp := range core.Partitions {
		step := PlanStep{
			Partition: layoutView(diskimage.Layout{Partitions: []diskimage.Partition{pp.Partition}}).Partitions[0],
			Start:     pp.NewStart, Bytes: pp.NewSize, Action: "write", WriteBytes: core.UsedIn(pp.Start, pp.Size),
		}
		switch {
		case pp.NewSize > pp.Size:
			step.Action = "grow"
		case pp.NewStart != pp.Start:
			step.Action = "move"
		}
		steps = append(steps, step)
	}
	return steps
}

// StartClone copies the source onto the target in the background. The target
// is opened under its own name, since the person confirmed the plan that
// shows its model, size and serial.
func (s *Service) StartClone(ctx context.Context, ask CloneAsk) (JobView, error) {
	if s.running() {
		return JobView{}, ErrBusy
	}
	p, err := s.planClone(ctx, ask)
	if err != nil {
		return JobView{}, err
	}
	t, err := s.openTarget(p.dev, p.dev.Identity, diskimage.DiskName(p.dev), p.Source.Bytes)
	if err != nil {
		p.close()
		return JobView{}, err
	}
	id := make([]byte, 8)
	_, _ = rand.Read(id)
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	j := &job{started: time.Now(), cancel: cancel, view: JobView{ID: "c" + hex.EncodeToString(id), Phase: "write", TotalBytes: p.WriteBytes}}
	s.mu.Lock()
	s.job = j
	s.mu.Unlock()
	v := j.snapshot()
	go s.clone(runCtx, cancel, j, p, t)
	return v, nil
}

// CancelJob stops the running clone id names. What it wrote stays on the
// target.
func (s *Service) CancelJob(id string) bool {
	s.mu.Lock()
	j := s.job
	s.mu.Unlock()
	if j == nil || j.snapshot().ID != id || j.cancel == nil {
		return false
	}
	j.set(func(v *JobView) { j.stopped = v.Phase == "write" })
	j.cancel()
	return true
}

func (s *Service) clone(ctx context.Context, cancel context.CancelFunc, j *job, p *ClonePlan, t diskimage.Target) {
	defer cancel()
	defer p.close()
	fail := func(err error) {
		log.Printf("rescue: clone of %s onto %s: %v", p.Source.ID, p.dev.Name, err)
		j.set(func(v *JobView) { v.Phase, v.Error = "failed", err.Error() })
	}
	sink := func(pct float64) {
		j.set(func(v *JobView) {
			v.Done = min(pct/100, 1)
			v.WrittenBytes = int64(v.Done * float64(v.TotalBytes))
			if el := time.Since(j.started).Seconds(); v.Done > 0 && el > 1 {
				v.LeftSeconds = int64(el * (1 - v.Done) / v.Done)
			}
		})
	}
	_, err := diskimage.Clone(progress.WithSink(ctx, sink), diskimage.CloneOptions{Source: p.disk, Plan: p.core, Target: t})
	if cerr := t.Close(); err == nil {
		err = cerr
	}
	j.set(func(v *JobView) {
		if j.stopped && errors.Is(err, context.Canceled) {
			v.Phase = "cancelled"
		}
	})
	if err != nil {
		if j.snapshot().Phase != "cancelled" {
			fail(err)
		}
		return
	}
	j.set(func(v *JobView) { v.Phase, v.Done, v.WrittenBytes, v.LeftSeconds = "boot", 0, v.TotalBytes, 0 })
	dev := filepath.ToSlash(filepath.Join("/dev", p.dev.Name))
	restore := &Plan{core: p.core, Source: p.Source}
	if err := s.growFileSystems(ctx, dev, restore); err != nil {
		fail(fmt.Errorf("grow the file system: %w", err))
		return
	}
	// A clone keeps every partition and file system ID, so a start needs no
	// repair unless Windows has to learn where its recovery partition went.
	if p.core.Moves() && p.Source.OS == "windows" {
		if err := s.repairBoot(ctx, dev, restore, RestoreAsk{}); err != nil {
			fail(fmt.Errorf("boot repair: %w", err))
			return
		}
	}
	j.set(func(v *JobView) { v.Phase, v.Done = "done", 1 })
}
