package rescue

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/bootrepair"
	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// RestoreAsk is what a restore is planned from, as the screens send it.
type RestoreAsk struct {
	Image  string `json:"image"`
	Source string `json:"source"`
	Target string `json:"target"`
	Grow   bool   `json:"grow"`
	Quick  bool   `json:"quick"`
	NoTPM  bool   `json:"noTpm"`
	// Typed is the name of the target the person typed to start it.
	Typed string `json:"typed"`
}

// PlanStep is what a restore does with one partition.
type PlanStep struct {
	Partition  PartitionView `json:"partition"`
	Start      int64         `json:"start"`
	Bytes      int64         `json:"bytes"`
	Action     string        `json:"action"`
	WriteBytes int64         `json:"writeBytes"`
}

// Plan is a restore before anything is written, in the shape of the
// interface's RestorePlan.
type Plan struct {
	Image      ImageView  `json:"image"`
	Source     DiskView   `json:"source"`
	Target     DiskView   `json:"target"`
	Steps      []PlanStep `json:"steps"`
	WriteBytes int64      `json:"writeBytes"`
	QuickBytes int64      `json:"quickBytes,omitempty"`
	Minutes    int        `json:"minutes"`

	img    Image
	disk   int
	layout diskimage.Layout
	dev    diskimage.BlockDevice
	moves  []move
	grow   *diskimage.Partition
}

// move puts partition index at start, in bytes, after the write.
type move struct {
	index int
	start int64
	size  int64
	role  string
}

// The refusals of a plan.
var (
	ErrNoImage  = errors.New("that image is not among the ones found")
	ErrNoDisk   = errors.New("that disk is not in this computer")
	ErrOnStick  = errors.New("the computer runs from that disk")
	ErrTooSmall = errors.New("the image does not fit onto that disk")
)

// throughput is what a restore writes a second, roughly, for the minutes a
// plan names.
const throughput = 120 << 20

// align is where partitions moved to the end of a bigger disk start.
const align = 1 << 20

// Plan works out what restoring ask writes, without writing.
func (s *Service) Plan(ctx context.Context, ask RestoreAsk) (*Plan, error) {
	s.mu.Lock()
	img, ok := s.images[ask.Image]
	s.mu.Unlock()
	if !ok {
		return nil, ErrNoImage
	}
	disk := -1
	for i, l := range img.Disks {
		if layoutView(l).ID == ask.Source || len(img.Disks) == 1 && ask.Source == "" {
			disk = i
		}
	}
	if disk < 0 {
		return nil, ErrNoImage
	}
	disks, err := s.liveDisks(ctx)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(disks, func(d liveDisk) bool { return d.view.ID == ask.Target })
	if i < 0 {
		return nil, ErrNoDisk
	}
	target := disks[i]
	if target.view.System {
		return nil, ErrOnStick
	}
	layout := img.Disks[disk]
	if target.dev.Identity.Size < layout.Identity.Size {
		return nil, ErrTooSmall
	}
	p := &Plan{
		Image: imageView(img), Source: layoutView(layout), Target: target.view, Steps: []PlanStep{},
		img: img, disk: disk, layout: layout, dev: target.dev,
	}
	stored := layout.Identity.Size
	if disk < len(img.Stored) && img.Stored[disk] > 0 {
		stored = img.Stored[disk]
	}
	if ask.Grow && target.dev.Identity.Size > layout.Identity.Size {
		p.moves, p.grow = growLayout(layout, target.dev.Identity.Size)
	}
	for _, part := range layout.Partitions {
		step := PlanStep{Partition: layoutView(diskimage.Layout{Partitions: []diskimage.Partition{part}}).Partitions[0], Start: part.Start, Bytes: part.Size, Action: "write"}
		step.WriteBytes = part.Size * stored / max(layout.Identity.Size, 1)
		for _, m := range p.moves {
			if m.index == part.Index {
				step.Start, step.Action = m.start, "move"
			}
		}
		if p.grow != nil && p.grow.Index == part.Index {
			step.Bytes, step.Action = p.grow.Size, "grow"
		}
		p.Steps = append(p.Steps, step)
	}
	p.WriteBytes = stored
	if ask.Quick && target.dev.Identity.Serial == layout.Identity.Serial && target.dev.Identity.Serial != "" {
		p.QuickBytes = stored / 20
	}
	p.Minutes = int(max(1, (stored+throughput*60-1)/(throughput*60)))
	return p, nil
}

// growLayout lets the system partition fill a bigger disk: the partitions
// behind it move to the end, in their order, and it takes the room between.
func growLayout(l diskimage.Layout, size int64) ([]move, *diskimage.Partition) {
	sys := slices.IndexFunc(l.Partitions, func(p diskimage.Partition) bool { return p.Role == diskimage.RoleSystem })
	if sys < 0 {
		return nil, nil
	}
	sector := int64(max(l.Identity.Sector, 512))
	// The backup GPT takes the last 33 sectors.
	end := (size - 34*sector) / align * align
	var moves []move
	for _, p := range slices.Backward(l.Partitions) {
		if p.Start <= l.Partitions[sys].Start {
			continue
		}
		start := (end - p.Size) / align * align
		moves = append(moves, move{index: p.Index, start: start, size: p.Size, role: p.Role})
		end = start
	}
	grown := l.Partitions[sys]
	grown.Size = end - grown.Start
	return moves, &grown
}

// JobView is a restore while it runs, in the shape of the interface's
// RestoreJob.
type JobView struct {
	ID           string  `json:"id"`
	Phase        string  `json:"phase"`
	Done         float64 `json:"done"`
	WrittenBytes int64   `json:"writtenBytes"`
	TotalBytes   int64   `json:"totalBytes"`
	LeftSeconds  int64   `json:"leftSeconds"`
	BitLocker    bool    `json:"bitlocker"`
	NoTPM        bool    `json:"noTpm"`
	Error        string  `json:"error,omitempty"`
}

type job struct {
	mu      sync.Mutex
	view    JobView
	started time.Time
}

func (j *job) snapshot() JobView {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.view
}

func (j *job) set(f func(v *JobView)) {
	j.mu.Lock()
	defer j.mu.Unlock()
	f(&j.view)
}

// ErrBusy refuses a second restore while one runs.
var ErrBusy = errors.New("a restore is running already")

// Start plans ask again and, once the disk is the one planned for and the
// person typed its name, writes the image onto it in the background.
func (s *Service) Start(ctx context.Context, ask RestoreAsk) (JobView, error) {
	s.mu.Lock()
	if s.job != nil && s.job.snapshot().Phase != "done" && s.job.snapshot().Phase != "failed" {
		s.mu.Unlock()
		return JobView{}, ErrBusy
	}
	s.mu.Unlock()
	p, err := s.Plan(ctx, ask)
	if err != nil {
		return JobView{}, err
	}
	t, err := s.openTarget(p.dev, p.dev.Identity, ask.Typed, p.layout.Identity.Size)
	if err != nil {
		return JobView{}, err
	}
	id := make([]byte, 8)
	_, _ = rand.Read(id)
	j := &job{started: time.Now(), view: JobView{ID: "r" + hex.EncodeToString(id), Phase: "write", TotalBytes: p.WriteBytes, NoTPM: ask.NoTPM}}
	for _, part := range p.layout.Partitions {
		j.view.BitLocker = j.view.BitLocker || part.BitLocker
	}
	s.mu.Lock()
	s.job = j
	s.mu.Unlock()
	go s.restore(context.WithoutCancel(ctx), j, p, t, ask)
	return j.snapshot(), nil
}

// openTarget opens the disk for writing through every safety check.
func (s *Service) openTarget(dev diskimage.BlockDevice, want diskimage.Identity, typed string, need int64) (diskimage.Target, error) {
	if s.OpenTarget != nil {
		return s.OpenTarget(dev, want, typed, need)
	}
	return openDevice(s.Root, dev.Name, want, typed, need)
}

// Job is the restore id names.
func (s *Service) Job(id string) (JobView, bool) {
	s.mu.Lock()
	j := s.job
	s.mu.Unlock()
	if j == nil || j.snapshot().ID != id {
		return JobView{}, false
	}
	return j.snapshot(), true
}

func (s *Service) restore(ctx context.Context, j *job, p *Plan, t diskimage.Target, ask RestoreAsk) {
	fail := func(err error) {
		log.Printf("rescue: restore of %s onto %s: %v", p.img.ID, p.dev.Name, err)
		j.set(func(v *JobView) { v.Phase, v.Error = "failed", err.Error() })
	}
	err := s.Catalog.Restore(ctx, p.img, p.disk, t, ask.Quick && p.QuickBytes > 0, func(done, total int64) {
		j.set(func(v *JobView) {
			v.WrittenBytes, v.TotalBytes = done, total
			if total > 0 {
				v.Done = float64(done) / float64(total)
			}
			if el := time.Since(j.started).Seconds(); done > 0 && el > 1 {
				v.LeftSeconds = int64(float64(total-done) / (float64(done) / el))
			}
		})
	})
	if err == nil {
		err = t.Sync()
	}
	if cerr := t.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		fail(err)
		return
	}
	j.set(func(v *JobView) { v.Phase, v.Done, v.LeftSeconds = "boot", 0, 0 })
	dev := filepath.ToSlash(filepath.Join("/dev", p.dev.Name))
	if err := s.fitLayout(ctx, dev, p); err != nil {
		fail(fmt.Errorf("fit the partitions to the disk: %w", err))
		return
	}
	if err := s.repairBoot(ctx, dev, p, ask); err != nil {
		fail(fmt.Errorf("boot repair: %w", err))
		return
	}
	j.set(func(v *JobView) { v.Phase, v.Done = "done", 1 })
}

// fitLayout moves the backup GPT to the end of a bigger disk and carries out
// the moves and the growth the plan made.
func (s *Service) fitLayout(ctx context.Context, dev string, p *Plan) error {
	if p.layout.Scheme != "gpt" || p.dev.Identity.Size == p.layout.Identity.Size {
		return nil
	}
	if _, err := s.Run.Run(ctx, "sgdisk", "--move-second-header", dev); err != nil {
		return err
	}
	sector := int64(max(p.layout.Identity.Sector, 512))
	for _, m := range p.moves {
		in := fmt.Sprintf("%d,%d\n", m.start/sector, m.size/sector)
		if _, err := s.Run.RunInput(ctx, in, "sfdisk", "--move-data", "--no-reread", "-N", fmt.Sprint(m.index), dev); err != nil {
			return err
		}
	}
	if p.grow == nil {
		return nil
	}
	if _, err := s.Run.RunInput(ctx, ", +\n", "sfdisk", "--no-reread", "-N", fmt.Sprint(p.grow.Index), dev); err != nil {
		return err
	}
	if _, err := s.Run.Run(ctx, "partx", "--update", dev); err != nil {
		return err
	}
	part := bootrepair.PartitionDevice(dev, p.grow.Index)
	switch p.grow.FS {
	case "ntfs":
		_, err := s.Run.RunInput(ctx, "y\n", "ntfsresize", "--force", part)
		return err
	case "ext4", "ext3", "ext2":
		if _, err := s.Run.Run(ctx, "e2fsck", "-f", "-y", part); err != nil {
			return err
		}
		_, err := s.Run.Run(ctx, "resize2fs", part)
		return err
	}
	return nil
}

func (s *Service) repairBoot(ctx context.Context, dev string, p *Plan, ask RestoreAsk) error {
	mnt := filepath.Join(s.Work, "target")
	if err := os.MkdirAll(mnt, 0o700); err != nil {
		return err
	}
	disk := bootrepair.Disk{Path: dev, Partitions: p.layout.Partitions}
	if p.Source.OS == "windows" {
		moved := slices.ContainsFunc(p.moves, func(m move) bool { return m.role == diskimage.RoleRecovery })
		_, err := bootrepair.Windows(ctx, s.Run, disk, mnt, bootrepair.Options{NoTPM: ask.NoTPM, MovedRecovery: moved})
		return err
	}
	_, err := bootrepair.Linux(ctx, s.Run, disk, mnt)
	// A disk that holds data alone has nothing to start.
	if errors.Is(err, bootrepair.ErrNoRoot) && p.Source.OS != "linux" {
		return nil
	}
	return err
}
