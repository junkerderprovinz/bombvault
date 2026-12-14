package rescue

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/bootrepair"
	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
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
	// Keys are the passphrases of the encrypted volumes of a file mode
	// image, by the ID of each secret its plan asks for.
	Keys map[string]string `json:"keys,omitempty"`
	// Others are the further disks of an image that spans several, each
	// with the disk it goes onto.
	Others []DiskPair `json:"others,omitempty"`
}

// DiskPair is a disk of an image and the disk of this computer it goes onto.
type DiskPair struct {
	Source string `json:"source"`
	Target string `json:"target"`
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
	// Secrets are the passphrases a file mode image asks for before it
	// comes back.
	Secrets []linuxdisk.Secret `json:"secrets,omitempty"`
	// Others are the further disks of an image that spans several.
	Others []OtherDisk `json:"others,omitempty"`

	img    Image
	layout diskimage.Layout
	dev    diskimage.BlockDevice
	core   *diskimage.Plan
	stored int64
	twoWay bool
	// targets names the disk of this computer each disk of a file mode
	// image goes onto, by the image's name for it.
	targets map[string]string
	// files is what a file mode image keeps beside its blocks, and blocks
	// the share of the restore its blocks make up.
	files  *linuxdisk.Image
	blocks float64
	keys   map[string][]byte
}

// OtherDisk is what a restore writes onto the disk a further disk of the
// image goes onto.
type OtherDisk struct {
	Source     DiskView   `json:"source"`
	Target     DiskView   `json:"target"`
	Steps      []PlanStep `json:"steps"`
	WriteBytes int64      `json:"writeBytes"`

	layout diskimage.Layout
	dev    diskimage.BlockDevice
	core   *diskimage.Plan
}

// The refusals of a plan.
var (
	ErrNoImage  = errors.New("that image is not among the ones found")
	ErrNoDisk   = errors.New("that disk is not in this computer")
	ErrOnStick  = errors.New("the computer runs from that disk")
	ErrTooSmall = errors.New("the image does not fit onto that disk")
	ErrTwice    = errors.New("one disk can take only one disk of the image")
)

// throughput is what a restore writes a second, roughly, for the minutes a
// plan names.
const throughput = 120 << 20

// Plan works out what restoring ask writes, without writing.
func (s *Service) Plan(ctx context.Context, ask RestoreAsk) (*Plan, error) {
	s.mu.Lock()
	img, ok := s.images[ask.Image]
	s.mu.Unlock()
	if !ok {
		return nil, ErrNoImage
	}
	disk := imageDisk(img, ask.Source)
	if disk < 0 {
		return nil, ErrNoImage
	}
	disks, err := s.liveDisks(ctx)
	if err != nil {
		return nil, err
	}
	layout := img.Disks[disk]
	target, err := pickTarget(disks, ask.Target, layout)
	if err != nil {
		return nil, err
	}
	var files *linuxdisk.Image
	if layout.System["linux.mode"] == linuxdisk.ModeFiles {
		if files, err = s.fileImage(ctx, img); err != nil {
			return nil, err
		}
	}
	grow := diskimage.GrowNone
	// A file mode image rebuilds its file systems at the size they had.
	if ask.Grow && files == nil && target.dev.Identity.Size > layout.Identity.Size {
		grow = diskimage.GrowSystem
	}
	core, steps, stored, err := s.planDisk(ctx, img, disk, target, grow)
	if err != nil {
		return nil, err
	}
	p := &Plan{
		Image: imageView(img), Source: layoutView(layout), Target: target.view, Steps: steps,
		img: img, layout: layout, dev: target.dev, core: core, stored: stored, files: files, blocks: 1,
	}
	p.WriteBytes = stored
	taken, onto := map[int]bool{disk: true}, map[string]bool{target.view.ID: true}
	for _, o := range ask.Others {
		d := imageDisk(img, o.Source)
		if d < 0 || taken[d] {
			return nil, ErrNoImage
		}
		if onto[o.Target] {
			return nil, ErrTwice
		}
		t, err := pickTarget(disks, o.Target, img.Disks[d])
		if err != nil {
			return nil, err
		}
		core, steps, stored, err := s.planDisk(ctx, img, d, t, diskimage.GrowNone)
		if err != nil {
			return nil, err
		}
		taken[d], onto[o.Target] = true, true
		p.Others = append(p.Others, OtherDisk{
			Source: layoutView(img.Disks[d]), Target: t.view, Steps: steps, WriteBytes: stored,
			layout: img.Disks[d], dev: t.dev, core: core,
		})
		p.WriteBytes += stored
	}
	if files != nil {
		if p.targets, err = fileTargets(files, p); err != nil {
			return nil, err
		}
		if p.Secrets, err = files.Secrets(); err != nil {
			return nil, err
		}
		for _, f := range files.Files {
			p.WriteBytes += f.Bytes
		}
		p.blocks = float64(p.WriteBytes-fileBytes(files)) / float64(max(p.WriteBytes, 1))
	}
	// The file systems of a file mode image are made anew, so nothing of
	// what the disk holds can stay.
	if ask.Quick && files == nil && len(p.Others) == 0 && core.SameDisk && !core.Moves() {
		p.twoWay = true
		p.QuickBytes = stored / 20
	}
	p.Minutes = int(max(1, (p.WriteBytes+throughput*60-1)/(throughput*60)))
	return p, nil
}

// imageDisk is the index of the disk of img that id names, or of its only
// disk when id is empty, and -1 for none.
func imageDisk(img Image, id string) int {
	for i, l := range img.Disks {
		if layoutView(l).ID == id || len(img.Disks) == 1 && id == "" {
			return i
		}
	}
	return -1
}

// pickTarget is the disk of this computer id names, once it can take the
// disk of the image l describes.
func pickTarget(disks []liveDisk, id string, l diskimage.Layout) (liveDisk, error) {
	i := slices.IndexFunc(disks, func(d liveDisk) bool { return d.view.ID == id })
	switch {
	case i < 0:
		return liveDisk{}, ErrNoDisk
	case disks[i].view.System:
		return liveDisk{}, ErrOnStick
	case disks[i].dev.Identity.Size < l.Identity.Size:
		return liveDisk{}, ErrTooSmall
	}
	return disks[i], nil
}

// planDisk plans the blocks of one disk of img onto target, with the steps
// the screens show and about how much it writes.
func (s *Service) planDisk(ctx context.Context, img Image, disk int, target liveDisk, grow string) (*diskimage.Plan, []PlanStep, int64, error) {
	layout := img.Disks[disk]
	core, err := s.Catalog.Plan(ctx, img, disk, target.dev.Identity, grow)
	if errors.Is(err, diskimage.ErrTargetTooSmall) {
		return nil, nil, 0, ErrTooSmall
	}
	if err != nil {
		return nil, nil, 0, err
	}
	stored := layout.Identity.Size
	if disk < len(img.Stored) && img.Stored[disk] > 0 {
		stored = img.Stored[disk]
	}
	steps := []PlanStep{}
	for _, pp := range core.Partitions {
		step := PlanStep{
			Partition: layoutView(diskimage.Layout{Partitions: []diskimage.Partition{pp.Partition}}).Partitions[0],
			Start:     pp.NewStart, Bytes: pp.NewSize, Action: "write",
			WriteBytes: pp.Size * stored / max(layout.Identity.Size, 1),
		}
		switch {
		case pp.NewSize > pp.Size:
			step.Action = "grow"
		case pp.NewStart != pp.Start:
			step.Action = "move"
		}
		steps = append(steps, step)
	}
	return core, steps, stored, nil
}

// fileTargets names the disk of this computer each disk of the file mode
// image p restores goes onto, and refuses a plan that leaves one out.
func fileTargets(im *linuxdisk.Image, p *Plan) (map[string]string, error) {
	out := map[string]string{}
	add := func(l diskimage.Layout, dev diskimage.BlockDevice) error {
		name, ok := im.Stack.DiskFor(l.Identity)
		if !ok && len(im.Stack.Disks()) == 1 {
			name, ok = im.Stack.Disks()[0].Name, true
		}
		if !ok {
			return fmt.Errorf("the image's record of the disk set doesn't name the disk %s", l.Identity.Serial)
		}
		out[name] = dev.Name
		return nil
	}
	if err := add(p.layout, p.dev); err != nil {
		return nil, err
	}
	for _, o := range p.Others {
		if err := add(o.layout, o.dev); err != nil {
			return nil, err
		}
	}
	if n := len(im.Stack.Disks()); n > len(out) {
		return nil, fmt.Errorf("this image spans %d disks, so each of them needs a disk to go onto", n)
	}
	return out, nil
}

func fileBytes(im *linuxdisk.Image) int64 {
	var n int64
	for _, f := range im.Files {
		n += f.Bytes
	}
	return n
}

// fileImage reads what a file mode image keeps beside its blocks and
// tells, before anything is written, whether the stick can bring it back.
// Every disk of the image carries records of its own, so they are read
// together.
func (s *Service) fileImage(ctx context.Context, img Image) (*linuxdisk.Image, error) {
	recs := map[string][]byte{}
	for i, l := range img.Disks {
		if l.System["linux.mode"] != linuxdisk.ModeFiles {
			continue
		}
		r, err := s.Catalog.Records(ctx, img, i)
		if err != nil {
			return nil, err
		}
		maps.Copy(recs, r)
	}
	im, ok, err := linuxdisk.ReadImage(recs)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, linuxdisk.ErrNoFiles
	}
	if _, err := im.Secrets(); err != nil {
		return nil, err
	}
	if err := linuxdisk.CheckZFS(ctx, im, s.runStep); err != nil {
		return nil, err
	}
	return &im, nil
}

// checkKeys tells whether the passphrases of ask open every encrypted volume
// of the file mode image p restores, before anything is written.
func (s *Service) checkKeys(ctx context.Context, p *Plan, ask RestoreAsk) error {
	p.keys = map[string][]byte{}
	for id, k := range ask.Keys {
		p.keys[id] = []byte(k)
	}
	return linuxdisk.CheckKeys(ctx, *p.files, p.keys, s.Work, s.runStep)
}

func (s *Service) runStep(ctx context.Context, stdin []byte, name string, args ...string) error {
	_, err := s.Run.RunInput(ctx, string(stdin), name, args...)
	return err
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
	// Notes are what the person should know about the restored system.
	Notes []linuxdisk.Note `json:"notes,omitempty"`
}

type job struct {
	mu      sync.Mutex
	view    JobView
	started time.Time
	cancel  context.CancelFunc
	// stopped says the person asked to cancel.
	stopped bool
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
	if s.running() {
		return JobView{}, ErrBusy
	}
	p, err := s.Plan(ctx, ask)
	if err != nil {
		return JobView{}, err
	}
	if p.files != nil && len(p.Secrets) > 0 {
		if err := s.checkKeys(ctx, p, ask); err != nil {
			return JobView{}, err
		}
	}
	t, err := s.openTarget(p.dev, p.dev.Identity, ask.Typed, p.layout.Identity.Size)
	if err != nil {
		return JobView{}, err
	}
	// The person typed the name of the first disk, and the plan they read
	// names the others.
	others := make([]diskimage.Target, 0, len(p.Others))
	for _, o := range p.Others {
		ot, err := s.openTarget(o.dev, o.dev.Identity, diskimage.DiskName(o.dev), o.layout.Identity.Size)
		if err != nil {
			_ = t.Close()
			for _, ot := range others {
				_ = ot.Close()
			}
			return JobView{}, err
		}
		others = append(others, ot)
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
	// The answer describes the start, which a fast target leaves behind
	// before the handler gets to read it.
	v := j.snapshot()
	go s.restore(context.WithoutCancel(ctx), j, p, append([]diskimage.Target{t}, others...), ask)
	return v, nil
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

func (s *Service) running() bool {
	s.mu.Lock()
	j := s.job
	s.mu.Unlock()
	if j == nil {
		return false
	}
	phase := j.snapshot().Phase
	return phase == "write" || phase == "boot" || phase == "backup"
}

// restore writes the blocks of each disk of p onto its target, the first
// disk's onto ts[0], then brings back the files of a file mode image or
// readies the system on the first disk for its start.
func (s *Service) restore(ctx context.Context, j *job, p *Plan, ts []diskimage.Target, ask RestoreAsk) {
	fail := func(err error) {
		log.Printf("rescue: restore of %s onto %s: %v", p.img.ID, p.dev.Name, err)
		j.set(func(v *JobView) { v.Phase, v.Error = "failed", err.Error() })
	}
	cores, sizes := []*diskimage.Plan{p.core}, []int64{p.stored}
	for _, o := range p.Others {
		cores, sizes = append(cores, o.core), append(sizes, o.WriteBytes)
	}
	var total, before int64
	for _, n := range sizes {
		total += n
	}
	var err error
	for i, t := range ts {
		if err == nil {
			err = s.Catalog.Restore(ctx, p.img, cores[i], t, p.twoWay, func(done float64) {
				all := (float64(before) + done*float64(sizes[i])) / float64(max(total, 1))
				j.set(func(v *JobView) {
					v.Done = all * p.blocks
					v.WrittenBytes = int64(v.Done * float64(v.TotalBytes))
					if el := time.Since(j.started).Seconds(); all > 0 && el > 1 {
						v.LeftSeconds = int64(el * (1 - all) / all)
					}
				})
			})
			before += sizes[i]
		}
		if cerr := t.Close(); err == nil {
			err = cerr
		}
	}
	if err != nil {
		fail(err)
		return
	}
	if p.files != nil {
		notes, err := s.restoreFiles(ctx, j, p)
		if err != nil {
			fail(err)
			return
		}
		j.set(func(v *JobView) { v.Phase, v.Done, v.Notes = "done", 1, notes })
		return
	}
	j.set(func(v *JobView) { v.Phase, v.Done, v.WrittenBytes, v.LeftSeconds = "boot", 0, v.TotalBytes, 0 })
	dev := filepath.ToSlash(filepath.Join("/dev", p.dev.Name))
	if err := s.growFileSystems(ctx, dev, p); err != nil {
		fail(fmt.Errorf("grow the file system: %w", err))
		return
	}
	if err := s.repairBoot(ctx, dev, p, ask); err != nil {
		fail(fmt.Errorf("boot repair: %w", err))
		return
	}
	j.set(func(v *JobView) { v.Phase, v.Done = "done", 1 })
}

// restoreFiles makes the file systems a file mode image keeps as files on
// the disk its blocks went onto, brings the files back and readies the
// system on it for its start.
func (s *Service) restoreFiles(ctx context.Context, j *job, p *Plan) ([]linuxdisk.Note, error) {
	root := os.DirFS(s.Root)
	live, err := linuxdisk.Probe(ctx, func(ctx context.Context, name string, args ...string) ([]byte, error) {
		out, err := s.Run.Run(ctx, name, args...)
		return []byte(out), err
	}, root, linuxdisk.ProbeOptions{})
	if err != nil {
		return nil, err
	}
	// The disk boots in this machine, so a UEFI start gets its entry here.
	_, uefi := os.Stat(filepath.Join(s.Root, "sys", "firmware", "efi"))
	return linuxdisk.RestoreImage(ctx, linuxdisk.ImageRestore{
		Image: *p.files, Targets: p.targets, Live: live, Keys: p.keys,
		Mount:         filepath.Join(s.Work, "files"),
		Machine:       linuxdisk.MachineID(root),
		FirmwareEntry: uefi == nil,
		Run:           s.runStep,
		Files: func(ctx context.Context, snap linuxdisk.FileSnapshot, target string, report func(float64)) error {
			return s.Catalog.RestoreFiles(ctx, p.img, snap, target, report)
		},
		Progress: func(phase string, done float64) {
			j.set(func(v *JobView) {
				if phase == "boot" {
					v.Phase, v.Done, v.WrittenBytes, v.LeftSeconds = "boot", done, v.TotalBytes, 0
					return
				}
				v.Done = p.blocks + (1-p.blocks)*done
				v.WrittenBytes = int64(v.Done * float64(v.TotalBytes))
			})
		},
	})
}

// growFileSystems lets the file system of a grown partition fill it, once
// the kernel read the new partition table.
func (s *Service) growFileSystems(ctx context.Context, dev string, p *Plan) error {
	var grown []diskimage.PlannedPartition
	for _, pp := range p.core.Partitions {
		if pp.NewSize > pp.Size {
			grown = append(grown, pp)
		}
	}
	if len(grown) == 0 {
		return nil
	}
	if _, err := s.Run.Run(ctx, "partx", "--update", dev); err != nil {
		return err
	}
	for _, pp := range grown {
		part := bootrepair.PartitionDevice(dev, pp.Index)
		switch pp.FS {
		case "ntfs":
			if _, err := s.Run.RunInput(ctx, "y\n", "ntfsresize", "--force", part); err != nil {
				return err
			}
		case "ext4", "ext3", "ext2":
			if _, err := s.Run.Run(ctx, "e2fsck", "-f", "-y", part); err != nil {
				return err
			}
			if _, err := s.Run.Run(ctx, "resize2fs", part); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) repairBoot(ctx context.Context, dev string, p *Plan, ask RestoreAsk) error {
	mnt := filepath.Join(s.Work, "target")
	if err := os.MkdirAll(mnt, 0o700); err != nil {
		return err
	}
	disk := bootrepair.Disk{Path: dev}
	moved := false
	for _, pp := range p.core.Partitions {
		part := pp.Partition
		part.Start, part.Size = pp.NewStart, pp.NewSize
		disk.Partitions = append(disk.Partitions, part)
		moved = moved || pp.Role == diskimage.RoleRecovery && pp.NewStart != pp.Start
	}
	if p.Source.OS == "windows" {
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
