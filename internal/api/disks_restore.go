package api

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
	"github.com/junkerderprovinz/bombvault/internal/progress"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// diskImageView is one image of a set as the page lists it.
type diskImageView struct {
	ID         string     `json:"id"`
	SetID      string     `json:"setId"`
	At         int64      `json:"at"`
	AddedBytes int64      `json:"addedBytes"`
	Disks      []diskView `json:"disks"`
	System     string     `json:"system,omitempty"`
	// Together says the disks come back only all at once, as those of a
	// Linux system kept as files do.
	Together bool `json:"together,omitempty"`
}

// diskImageRef is where an image lies, kept once the page listed it.
type diskImageRef struct {
	set   store.DiskSet
	disks []diskimage.SnapshotDisk
}

var (
	errDiskImageUnknown = errors.New("this image is not among the images of any set")
	errDiskNotInImage   = errors.New("the image holds no such disk")
	errDiskTargetGone   = errors.New("the target disk is not attached to this computer")
	errDiskTargetSystem = errors.New("the running system starts from this disk, so a restore cannot write to it; start the rescue stick for that")
	errDiskTypedName    = errors.New("the name typed does not match the target disk")
	errDiskNoTargets    = errors.New("this computer cannot write to its disks here; start the rescue stick to restore onto one")
)

// ListDiskImages lists the images of a set, newest first. The disks of the
// newest image are read from the repository; older images show them too,
// since a disk's layout rarely changes between images.
func (s *Service) ListDiskImages(ctx context.Context, setID string) ([]diskImageView, error) {
	set, err := s.store.GetDiskSet(setID)
	if err != nil {
		return nil, err
	}
	repo, mode, eng, err := s.diskHome(ctx, set)
	if err != nil {
		return nil, err
	}
	snaps := s.refreshDiskStats(ctx, set.ID, repo, mode)
	slices.SortFunc(snaps, func(a, b restic.Snapshot) int { return strings.Compare(b.Time, a.Time) })
	added := map[string]int64{}
	if runs, err := s.store.ListRunsFiltered(store.RunFilter{TargetIDs: []string{set.ID}, Kinds: []string{diskRunKind}}); err == nil {
		for _, r := range runs {
			added[r.SnapshotID] = r.Bytes
		}
	}
	var disks []diskView
	var system string
	var together bool
	out := make([]diskImageView, 0, len(snaps))
	for i, sn := range snaps {
		if i == 0 {
			ref, err := s.diskImage(ctx, set, eng, repo, mode, sn.ID)
			if err != nil {
				return nil, err
			}
			for _, d := range ref.disks {
				disks = append(disks, newDiskView(d.Manifest.Identity, d.Layout))
				system = cmp.Or(system, imageSystemName(d.Layout.System))
				together = together || len(ref.disks) > 1 && d.Layout.System["linux.mode"] == linuxdisk.ModeFiles
			}
		}
		out = append(out, diskImageView{ID: sn.ID, SetID: set.ID, At: parseSnapshotTime(sn.Time).Unix(), AddedBytes: added[sn.ID], Disks: disks, System: system, Together: together})
	}
	return out, nil
}

// diskImage reads the disks an image holds and remembers where it lies.
func (s *Service) diskImage(ctx context.Context, set store.DiskSet, eng ResticEngine, repo string, mode restic.Mode, snapID string) (diskImageRef, error) {
	s.disks.mu.Lock()
	ref, ok := s.disks.images[snapID]
	s.disks.mu.Unlock()
	if ok {
		return ref, nil
	}
	disks, err := diskimage.SnapshotDisks(ctx, s.diskRepo(eng, repo, mode), snapID)
	if err != nil {
		return diskImageRef{}, err
	}
	ref = diskImageRef{set: set, disks: disks}
	s.disks.mu.Lock()
	if s.disks.images == nil {
		s.disks.images = map[string]diskImageRef{}
	}
	s.disks.images[snapID] = ref
	s.disks.mu.Unlock()
	return ref, nil
}

// findDiskImage finds the set an image belongs to: the one the page listed it
// for, else the first set whose repository holds it.
func (s *Service) findDiskImage(ctx context.Context, snapID string) (diskImageRef, error) {
	s.disks.mu.Lock()
	ref, ok := s.disks.images[snapID]
	s.disks.mu.Unlock()
	if ok {
		return ref, nil
	}
	sets, err := s.store.ListDiskSets()
	if err != nil {
		return diskImageRef{}, err
	}
	for _, set := range sets {
		repo, mode, eng, err := s.diskHome(ctx, set)
		if err != nil {
			continue
		}
		snaps, err := s.engine.Snapshots(ctx, repo, mode)
		if err != nil {
			continue
		}
		if slices.ContainsFunc(snaps, func(sn restic.Snapshot) bool {
			return sn.ID == snapID && slices.Contains(sn.Tags, diskimage.SetTag(set.ID))
		}) {
			return s.diskImage(ctx, set, eng, repo, mode, snapID)
		}
	}
	return diskImageRef{}, errDiskImageUnknown
}

// diskRestoreAsk is what a restore is planned from.
type diskRestoreAsk struct {
	Image  string `json:"image"`
	Source string `json:"source"`
	Target string `json:"target"`
	Grow   bool   `json:"grow"`
	Quick  bool   `json:"quick"`
	NoTPM  bool   `json:"noTpm"`
	// NewIDs gives the copy disk and partition IDs of its own, for a copy
	// that stays next to the disk it was imaged from.
	NewIDs bool `json:"newIds"`
	// Keys are the passphrases of the encrypted volumes of a file mode
	// image, by the ID of each secret its plan asks for.
	Keys map[string]string `json:"keys,omitempty"`
	// Others are the further disks of an image that spans several, each
	// with the disk it goes onto.
	Others []diskPair `json:"others,omitempty"`
}

// diskPair is a disk of an image and the disk of this computer it goes onto.
type diskPair struct {
	Source string `json:"source"`
	Target string `json:"target"`
}

type diskPlanStep struct {
	Partition  diskPartitionView `json:"partition"`
	Start      int64             `json:"start"`
	Bytes      int64             `json:"bytes"`
	Action     string            `json:"action"`
	WriteBytes int64             `json:"writeBytes"`
}

type diskRestorePlan struct {
	Image      diskImageView  `json:"image"`
	Source     diskView       `json:"source"`
	Target     diskView       `json:"target"`
	Steps      []diskPlanStep `json:"steps"`
	WriteBytes int64          `json:"writeBytes"`
	// QuickBytes is about what a quick return onto the disk the image came
	// from writes: what differs from the newest image, and what changed
	// since then by the measure of the newest image's own run.
	QuickBytes int64 `json:"quickBytes,omitempty"`
	Minutes    int64 `json:"minutes"`
	// SourceAttached says the disk the image was taken from is connected
	// too, so the copy keeps its IDs only by staying offline.
	SourceAttached bool `json:"sourceAttached,omitempty"`
	// Secrets are the passphrases a file mode image asks for before it
	// comes back.
	Secrets []linuxdisk.Secret `json:"secrets,omitempty"`
	// Others are the further disks of an image that spans several.
	Others []diskOtherPlan `json:"others,omitempty"`
}

// diskOtherPlan is what a restore writes onto the disk a further disk of
// the image goes onto.
type diskOtherPlan struct {
	Source     diskView       `json:"source"`
	Target     diskView       `json:"target"`
	Steps      []diskPlanStep `json:"steps"`
	WriteBytes int64          `json:"writeBytes"`
}

// restoreWriteRate is the rough rate a restore writes at, for the estimate.
const restoreWriteRate = 150 << 20

type plannedRestore struct {
	ref    diskImageRef
	plan   *diskimage.Plan
	target diskimage.Identity
	view   diskRestorePlan
	repo   diskimage.Repo
	// records are those of a file mode image, whose files come back after
	// the blocks from files.
	records map[string][]byte
	files   linuxdisk.FileRepo
	// others are the further disks of an image that spans several. names
	// holds the image's name for each disk of a file mode image, the first
	// disk's at 0.
	others []plannedDisk
	names  []string
}

// plannedDisk is a further disk of an image planned onto a disk of this
// computer.
type plannedDisk struct {
	plan   *diskimage.Plan
	target diskimage.Identity
}

// restoreSides is the disk of an image and the disk of this computer a
// restore goes between, with the repository the image lies in.
type restoreSides struct {
	ref          diskImageRef
	source       diskimage.SnapshotDisk
	target       diskimage.Identity
	targetLayout diskimage.Layout
	repo         diskimage.Repo
	// listed are all the disks of this computer, the target among them.
	listed []diskimage.Identity
	// files is where the helper's restic finds the repository.
	files func() (linuxdisk.FileRepo, error)
}

// imageDisk finds disk source of an image.
func (s *Service) imageDisk(ctx context.Context, image, source string) (diskImageRef, diskimage.SnapshotDisk, error) {
	ref, err := s.findDiskImage(ctx, image)
	if err != nil {
		return diskImageRef{}, diskimage.SnapshotDisk{}, err
	}
	i := slices.IndexFunc(ref.disks, func(d diskimage.SnapshotDisk) bool { return diskID(d.Manifest.Identity) == source })
	if i < 0 {
		return diskImageRef{}, diskimage.SnapshotDisk{}, errDiskNotInImage
	}
	return ref, ref.disks[i], nil
}

func (s *Service) restoreSides(ctx context.Context, image, source, target string) (restoreSides, error) {
	ref, disk, err := s.imageDisk(ctx, image, source)
	if err != nil {
		return restoreSides{}, err
	}
	src, err := s.diskSource()
	if err != nil {
		return restoreSides{}, err
	}
	ids, err := src.List(ctx)
	if err != nil {
		return restoreSides{}, err
	}
	j := slices.IndexFunc(ids, func(id diskimage.Identity) bool { return diskID(id) == target })
	if j < 0 {
		return restoreSides{}, errDiskTargetGone
	}
	sides := restoreSides{ref: ref, source: disk, target: ids[j], listed: ids}
	if desc, ok := src.(diskimage.Describer); ok {
		sides.targetLayout, _ = desc.Describe(ctx, sides.target)
	}
	repoPath, mode, eng, err := s.diskHome(ctx, ref.set)
	if err != nil {
		return restoreSides{}, err
	}
	sides.repo = s.diskRepo(eng, repoPath, mode)
	sides.files = func() (linuxdisk.FileRepo, error) { return fileRepo(eng, repoPath, mode) }
	return sides, nil
}

// planDiskRestore works out a restore of one disk of an image onto a disk
// of this computer, without writing anything.
func (s *Service) planDiskRestore(ctx context.Context, ask diskRestoreAsk) (plannedRestore, error) {
	sides, err := s.restoreSides(ctx, ask.Image, ask.Source, ask.Target)
	if err != nil {
		return plannedRestore{}, err
	}
	ref, disk, target, repo := sides.ref, sides.source, sides.target, sides.repo
	records, im, filesMode, err := s.fileModeImage(ctx, repo, ask.Image, ref, disk)
	if err != nil {
		return plannedRestore{}, err
	}
	var secrets []linuxdisk.Secret
	if filesMode {
		if secrets, err = im.Secrets(); err != nil {
			return plannedRestore{}, err
		}
	}
	var files linuxdisk.FileRepo
	if records != nil {
		if files, err = sides.files(); err != nil {
			return plannedRestore{}, err
		}
		// The restore lays the partitions out again from the image's table
		// and fills every file system anew.
		ask.Grow, ask.Quick = false, false
	}
	grow := diskimage.GrowNone
	if ask.Grow && target.Size > disk.Manifest.Size {
		grow = diskimage.GrowSystem
	}
	plan, err := diskimage.PlanRestore(ctx, repo, ask.Image, disk.Manifest.Key, target, grow)
	if err != nil {
		return plannedRestore{}, err
	}
	v := diskRestorePlan{
		Source:     newDiskView(plan.Source, disk.Layout),
		Target:     newDiskView(target, sides.targetLayout),
		WriteBytes: plan.Used(),
		Secrets:    secrets,
	}
	v.Image = diskImageView{ID: ask.Image, SetID: ref.set.ID, Disks: []diskView{v.Source}}
	v.Steps = planSteps(plan, v.Source)
	pr := plannedRestore{ref: ref, plan: plan, target: target, repo: repo, records: records, files: files}
	taken, onto := map[string]bool{ask.Source: true}, map[string]bool{ask.Target: true}
	for _, o := range ask.Others {
		i := slices.IndexFunc(ref.disks, func(d diskimage.SnapshotDisk) bool { return diskID(d.Manifest.Identity) == o.Source })
		if i < 0 || taken[o.Source] {
			return plannedRestore{}, errDiskNotInImage
		}
		if onto[o.Target] {
			return plannedRestore{}, errDiskTwice
		}
		j := slices.IndexFunc(sides.listed, func(id diskimage.Identity) bool { return diskID(id) == o.Target })
		if j < 0 {
			return plannedRestore{}, errDiskTargetGone
		}
		taken[o.Source], onto[o.Target] = true, true
		other, err := diskimage.PlanRestore(ctx, repo, ask.Image, ref.disks[i].Manifest.Key, sides.listed[j], diskimage.GrowNone)
		if err != nil {
			return plannedRestore{}, err
		}
		var layout diskimage.Layout
		if src, err := s.diskSource(); err == nil {
			if desc, ok := src.(diskimage.Describer); ok {
				layout, _ = desc.Describe(ctx, sides.listed[j])
			}
		}
		ov := diskOtherPlan{Source: newDiskView(other.Source, ref.disks[i].Layout), Target: newDiskView(sides.listed[j], layout), WriteBytes: other.Used()}
		ov.Steps = planSteps(other, ov.Source)
		v.Others = append(v.Others, ov)
		v.WriteBytes += ov.WriteBytes
		pr.others = append(pr.others, plannedDisk{plan: other, target: sides.listed[j]})
	}
	if filesMode {
		for _, id := range append([]diskimage.Identity{disk.Manifest.Identity}, ownIdentities(pr.others)...) {
			name, err := imageDiskName(im, id)
			if err != nil {
				return plannedRestore{}, err
			}
			pr.names = append(pr.names, name)
		}
		if n := len(im.Stack.Disks()); n > len(pr.names) {
			return plannedRestore{}, fmt.Errorf("this image spans %d disks, so each of them needs a disk to go onto", n)
		}
	}
	if plan.SameDisk && records == nil && len(ask.Others) == 0 {
		v.QuickBytes = s.quickReturnBytes(ctx, ref.set, repo, ask.Image, disk.Manifest.Key, v.WriteBytes)
	}
	v.Minutes = restoreMinutes(v.WriteBytes)
	v.SourceAttached = plan.Source.GUID != "" && slices.ContainsFunc(sides.listed, func(id diskimage.Identity) bool {
		return diskID(id) != ask.Target && strings.EqualFold(id.GUID, plan.Source.GUID)
	})
	pr.view = v
	return pr, nil
}

// planSteps are what plan does with each partition of the image's disk src.
func planSteps(plan *diskimage.Plan, src diskView) []diskPlanStep {
	steps := []diskPlanStep{}
	for k, pp := range plan.Partitions {
		step := diskPlanStep{Partition: src.Partitions[k], Start: pp.NewStart, Bytes: pp.NewSize, Action: "write", WriteBytes: plan.UsedIn(pp.Start, pp.Size)}
		switch {
		case pp.NewStart != pp.Start:
			step.Action = "move"
		case pp.NewSize > pp.Size:
			step.Action = "grow"
		}
		steps = append(steps, step)
	}
	return steps
}

// ownIdentities are the image's own disks the further disks of a restore
// were imaged from.
func ownIdentities(others []plannedDisk) []diskimage.Identity {
	out := make([]diskimage.Identity, len(others))
	for i, o := range others {
		out[i] = o.plan.Source
	}
	return out
}

// restoreMinutes is about how long writing n bytes takes, at least a minute.
func restoreMinutes(n int64) int64 {
	return max(1, (n+restoreWriteRate*60-1)/(restoreWriteRate*60))
}

// quickReturnBytes estimates what a quick return of image writes, at most
// all, or zero when the images cannot tell.
func (s *Service) quickReturnBytes(ctx context.Context, set store.DiskSet, repo diskimage.Repo, image, key string, all int64) int64 {
	snaps, err := repo.Snapshots(ctx, diskimage.SetTag(set.ID))
	snaps = slices.DeleteFunc(snaps, func(sn diskimage.Snapshot) bool { return slices.Contains(sn.Tags, diskimage.PartialTag(set.ID)) })
	if err != nil || len(snaps) == 0 {
		return 0
	}
	newest := slices.MaxFunc(snaps, func(a, b diskimage.Snapshot) int { return a.Time.Compare(b.Time) })
	n, err := diskimage.DifferingBytes(ctx, repo, key, image, newest.ID)
	if err != nil {
		return 0
	}
	runs, err := s.store.ListRunsFiltered(store.RunFilter{TargetIDs: []string{set.ID}, Kinds: []string{diskRunKind}})
	if err == nil {
		for _, r := range runs {
			if r.SnapshotID == newest.ID {
				n += r.Bytes
			}
		}
	}
	return min(n, all)
}

// diskRestoreJob is a restore running in the background.
type diskRestoreJob struct {
	mu     sync.Mutex
	view   diskRestoreJobView
	start  time.Time
	cancel context.CancelFunc
	// stopped says the person asked to cancel, as opposed to the service
	// shutting down.
	stopped bool
}

type diskRestoreJobView struct {
	ID           string  `json:"id"`
	Phase        string  `json:"phase"`
	Done         float64 `json:"done"`
	WrittenBytes int64   `json:"writtenBytes"`
	TotalBytes   int64   `json:"totalBytes"`
	LeftSeconds  int64   `json:"leftSeconds"`
	// BitLocker says the Windows volume, C: once the copy starts, comes
	// back unencrypted. A data volume gets no note, as C: would name the
	// wrong drive.
	BitLocker bool `json:"bitlocker"`
	NoTPM     bool `json:"noTpm"`
	// Boot says how readying Windows for its start went: "prepared",
	// diskimage.SkipTwin, diskimage.SkipNoWindows or "failed".
	Boot  string `json:"boot,omitempty"`
	Error string `json:"error,omitempty"`
	// Unfilled are the partitions the restore made bigger whose file system
	// still has its old size.
	Unfilled []diskUnfilled `json:"unfilled,omitempty"`
	// Notes are what the person should know about the restored system.
	Notes []linuxdisk.Note `json:"notes,omitempty"`
}

// diskUnfilled is a grown partition whose file system kept its old size.
// Why is "not-here", "unsafe" or "failed".
type diskUnfilled struct {
	Name string `json:"name"`
	Why  string `json:"why"`
}

func (j *diskRestoreJob) snapshot() diskRestoreJobView {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.view
}

func (j *diskRestoreJob) progress(pct float64) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.view.Done = min(pct/100, 1)
	j.view.WrittenBytes = int64(j.view.Done * float64(j.view.TotalBytes))
	if elapsed := time.Since(j.start).Seconds(); j.view.Done > 0.01 {
		j.view.LeftSeconds = int64(elapsed / j.view.Done * (1 - j.view.Done))
	}
}

func (j *diskRestoreJob) setPhase(phase string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.view.Phase, j.view.Done = phase, 0
}

func (j *diskRestoreJob) setBoot(boot string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.view.Boot = boot
}

// prepareBoot readies the restored Windows for its start. The disk holds
// the image either way, so a failure here is reported and not fatal.
func prepareBoot(ctx context.Context, b diskimage.BootPreparer, o diskimage.BootOptions) string {
	res, err := b.PrepareBoot(ctx, o)
	switch {
	case err != nil:
		log.Printf("api: disks: ready the restored Windows for its start: %v", scrubError(err)) //nolint:gosec // G706: an error of the disk reader
		return "failed"
	case res.Skipped != "":
		return res.Skipped
	}
	return "prepared"
}

// windowsBitLocker says whether p is a Windows volume BitLocker encrypted
// in the image.
func windowsBitLocker(p diskPartitionView) bool { return p.BitLocker && p.Role == "windows" }

// movedRecovery says whether the plan puts a recovery partition somewhere
// else than the image had it.
func movedRecovery(p *diskimage.Plan) bool {
	return slices.ContainsFunc(p.Partitions, func(pp diskimage.PlannedPartition) bool {
		return pp.Role == diskimage.RoleRecovery && pp.NewStart != pp.Start
	})
}

func (j *diskRestoreJob) finish(err error, unfilled []diskUnfilled) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.stopped && errors.Is(err, context.Canceled) {
		j.view.Phase = "cancelled"
		return
	}
	if err != nil {
		j.view.Phase, j.view.Error = "failed", scrubError(err)
		return
	}
	j.view.Phase, j.view.Done, j.view.WrittenBytes, j.view.LeftSeconds = "done", 1, j.view.TotalBytes, 0
	j.view.Unfilled = unfilled
}

// unfilledPartitions names the grown partitions whose file system kept its
// old size, the way the page names the partitions of the image.
func unfilledPartitions(grown []diskimage.GrownPartition, src diskView) []diskUnfilled {
	var out []diskUnfilled
	for _, g := range grown {
		if g.Filled {
			continue
		}
		name := fmt.Sprintf("Partition %d", g.Index)
		if i := slices.IndexFunc(src.Partitions, func(p diskPartitionView) bool { return p.ID == fmt.Sprintf("p%d", g.Index) }); i >= 0 {
			p := src.Partitions[i]
			name = cmp.Or(strings.TrimSpace(p.Mount+" "+p.Label), name)
		}
		why := g.Why
		if why != diskimage.WhyNotHere && why != diskimage.WhyUnsafe {
			log.Printf("api: disks: grow the file system of partition %d: %s", g.Index, why) //nolint:gosec // G706: an error of a tool BombVault ran
			why = "failed"
		}
		out = append(out, diskUnfilled{Name: name, Why: why})
	}
	return out
}

// StartDiskRestore starts a planned restore once typed matches the target
// disk's model, and returns the job that follows it.
func (s *Service) StartDiskRestore(ctx context.Context, ask diskRestoreAsk, typed string) (diskRestoreJobView, error) {
	pr, err := s.planDiskRestore(ctx, ask)
	if err != nil {
		return diskRestoreJobView{}, err
	}
	if !strings.EqualFold(strings.TrimSpace(typed), strings.TrimSpace(pr.target.Model)) {
		return diskRestoreJobView{}, errDiskTypedName
	}
	if pr.view.Target.System || slices.ContainsFunc(pr.view.Others, func(o diskOtherPlan) bool { return o.Target.System }) {
		return diskRestoreJobView{}, errDiskTargetSystem
	}
	var keys map[string][]byte
	if len(pr.view.Secrets) > 0 {
		keys = map[string][]byte{}
		for id, k := range ask.Keys {
			keys[id] = []byte(k)
		}
		if err := s.checkKeys(ctx, pr.records, keys); err != nil {
			return diskRestoreJobView{}, err
		}
	}
	view := diskRestoreJobView{
		TotalBytes: pr.view.WriteBytes, NoTPM: ask.NoTPM,
		BitLocker: slices.ContainsFunc(pr.view.Source.Partitions, windowsBitLocker),
	}
	var ids *diskimage.IDChange
	if ask.NewIDs && pr.view.SourceAttached {
		c, err := pr.plan.FreshIDs()
		if err != nil {
			return diskRestoreJobView{}, err
		}
		ids = &c
	}
	disks := []diskimage.Identity{pr.target}
	for _, o := range pr.others {
		disks = append(disks, o.target)
	}
	return s.startRestoreJob(ctx, disks, view, pr.view.Source, func(ctx context.Context, ts []diskimage.Target, job *diskRestoreJob) (diskimage.RestoreResult, error) {
		t := ts[0]
		if pr.records != nil {
			// The blocks of a file mode image are its layout and boot
			// partitions, a small part of what comes back.
			const blocks = 0.05
			outer := progress.SinkFrom(ctx)
			var res diskimage.RestoreResult
			plans := []*diskimage.Plan{pr.plan}
			for _, o := range pr.others {
				plans = append(plans, o.plan)
			}
			onto := map[string]diskimage.Target{}
			for i, plan := range plans {
				r, err := diskimage.Restore(progress.WithSink(ctx, func(p float64) {
					if outer != nil {
						outer((float64(i)*100 + p) / float64(len(plans)) * blocks)
					}
				}), diskimage.RestoreOptions{Repo: pr.repo, Plan: plan, Target: ts[i]})
				if err != nil {
					return r, err
				}
				if i == 0 {
					res = r
				}
				onto[pr.names[i]] = ts[i]
			}
			return res, s.restoreFiles(ctx, onto, pr.records, keys, pr.files, job, blocks)
		}
		res, err := diskimage.Restore(ctx, diskimage.RestoreOptions{Repo: pr.repo, Plan: pr.plan, Target: t, TwoWay: ask.Quick && pr.plan.SameDisk && len(pr.others) == 0})
		for i, o := range pr.others {
			if err != nil {
				break
			}
			_, err = diskimage.Restore(ctx, diskimage.RestoreOptions{Repo: pr.repo, Plan: o.plan, Target: ts[i+1]})
		}
		if b, ok := t.(diskimage.BootPreparer); ok && err == nil && pr.view.Source.OS == "windows" {
			job.setPhase("boot")
			job.setBoot(prepareBoot(ctx, b, diskimage.BootOptions{NoTPM: ask.NoTPM, Drivers: true, MovedRecovery: movedRecovery(pr.plan), IDs: ids}))
		}
		return res, err
	})
}

// startRestoreJob opens the disks ids name as targets and runs restore on
// them in the background, behind a job the page follows. src names the
// partitions the result reports.
func (s *Service) startRestoreJob(ctx context.Context, ids []diskimage.Identity, view diskRestoreJobView, src diskView, restore func(context.Context, []diskimage.Target, *diskRestoreJob) (diskimage.RestoreResult, error)) (diskRestoreJobView, error) {
	targets, err := s.openTargets(ctx, ids)
	if err != nil {
		return diskRestoreJobView{}, err
	}
	idb := make([]byte, 8)
	_, _ = rand.Read(idb)
	view.ID, view.Phase = hex.EncodeToString(idb), "write"
	runCtx, cancel := context.WithCancel(s.StopContext())
	job := &diskRestoreJob{start: time.Now(), view: view, cancel: cancel}
	s.disks.mu.Lock()
	if s.disks.jobs == nil {
		s.disks.jobs = map[string]*diskRestoreJob{}
	}
	s.disks.jobs[job.view.ID] = job
	s.disks.mu.Unlock()

	go func() {
		defer cancel()
		res, err := restore(progress.WithSink(runCtx, job.progress), targets, job)
		for _, t := range targets {
			if cErr := t.Close(); err == nil {
				err = cErr
			}
		}
		if err != nil {
			log.Printf("api: disks: restore onto %s: %v", diskID(ids[0]), scrubError(err)) //nolint:gosec // G706: a disk serial from the system
		}
		job.finish(err, unfilledPartitions(res.Grown, src))
	}()
	return job.snapshot(), nil
}

// openTargets opens the disks ids name for a restore: one disk on its own,
// several in one session of the helper.
func (s *Service) openTargets(ctx context.Context, ids []diskimage.Identity) ([]diskimage.Target, error) {
	source, err := s.diskSource()
	if err != nil {
		return nil, err
	}
	if len(ids) > 1 {
		span, ok := source.(spanSource)
		if !ok {
			return nil, errDiskFilesNeedHelper
		}
		return span.OpenTargets(ctx, ids)
	}
	opener, ok := source.(diskimage.TargetOpener)
	if !ok {
		return nil, errDiskNoTargets
	}
	t, err := opener.OpenTarget(ctx, ids[0])
	if err != nil {
		return nil, err
	}
	return []diskimage.Target{t}, nil
}

// DiskRestoreJob returns the state of a restore started earlier.
func (s *Service) DiskRestoreJob(id string) (diskRestoreJobView, bool) {
	s.disks.mu.Lock()
	job, ok := s.disks.jobs[id]
	s.disks.mu.Unlock()
	if !ok {
		return diskRestoreJobView{}, false
	}
	return job.snapshot(), true
}

// diskReason is the code the page reads a refusal by.
func diskReason(err error) string {
	switch {
	case errors.Is(err, diskimage.ErrTargetTooSmall):
		return "target-too-small"
	case errors.Is(err, errCloneSame), errors.Is(err, diskimage.ErrCloneSameDisk):
		return "clone-same"
	case errors.Is(err, errCloneSourceGone):
		return "not-found"
	case errors.Is(err, errDiskTypedName):
		return "typed-name"
	case errors.Is(err, errDiskTargetSystem):
		return "target-system"
	case errors.Is(err, errDiskNoTargets), errors.Is(err, errNoDiskSource), errors.Is(err, errDiskFilesNeedHelper):
		return "needs-rescue"
	case errors.Is(err, errPartitionInFiles):
		return "partition-files"
	case errors.Is(err, diskimage.ErrPartitionTooSmall):
		return "partition-too-small"
	case errors.Is(err, errPartitionSystem):
		return "partition-system"
	case errors.Is(err, errPartitionInUse):
		return "partition-in-use"
	case errors.Is(err, errDiskTargetGone), errors.Is(err, errDiskNotInImage), errors.Is(err, errDiskImageUnknown),
		errors.Is(err, errPartitionGone), errors.Is(err, errPartitionNotInImage):
		return "not-found"
	case errors.Is(err, errDiskSetBusy):
		return "busy"
	case errors.Is(err, errDiskTwice):
		return "twice"
	case errors.Is(err, diskimage.ErrNotAllowed):
		return "admins-only"
	}
	if r := (bootRefusal{}); errors.As(err, &r) {
		return r.code
	}
	if errors.As(err, new(linuxdisk.PassphraseError)) {
		return "passphrase"
	}
	return ""
}
