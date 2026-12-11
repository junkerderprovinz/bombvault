package rescue

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// BackupAsk names a disk of this computer and a found image whose
// repository takes the backup of the disk.
type BackupAsk struct {
	Image string `json:"image"`
	Disk  string `json:"disk"`
}

// ErrBackupBusy refuses a disk the stick runs from or that something holds,
// since its blocks could change while they are read.
var ErrBackupBusy = errors.New("the stick can't back up this disk while it is in use")

// StartBackup backs up the disk ask names into the repository of the found
// image, under the computer that image belongs to, in the background.
func (s *Service) StartBackup(ctx context.Context, ask BackupAsk) (JobView, error) {
	if s.running() {
		return JobView{}, ErrBusy
	}
	s.mu.Lock()
	img, ok := s.images[ask.Image]
	s.mu.Unlock()
	if !ok {
		return JobView{}, ErrNoImage
	}
	disks, err := s.liveDisks(ctx)
	if err != nil {
		return JobView{}, err
	}
	i := slices.IndexFunc(disks, func(d liveDisk) bool { return d.view.ID == ask.Disk })
	if i < 0 {
		return JobView{}, ErrNoDisk
	}
	dev := disks[i].dev
	if disks[i].view.System {
		return JobView{}, fmt.Errorf("%w: the computer runs from it", ErrBackupBusy)
	}
	if err := s.release(ctx, dev.Partitions); err != nil {
		return JobView{}, err
	}
	usage, err := diskimage.ReadUsage(s.Root)
	if err != nil {
		return JobView{}, err
	}
	if why := usage.Busy(dev.Name); why != "" {
		return JobView{}, fmt.Errorf("%w: %s", ErrBackupBusy, why)
	}
	fs, err := fileSystems(ctx, s.Run)
	if err != nil {
		return JobView{}, err
	}
	src := stickSource{root: s.Root, work: filepath.Join(s.Work, "domains"), run: s.Run, dev: dev, fs: fs}
	repo := img.Repo
	repo.Mode.Host = img.Host
	set := "rescue-" + cmp.Or(dev.Identity.Serial, dev.Name)

	id := make([]byte, 8)
	_, _ = rand.Read(id)
	j := &job{started: time.Now(), view: JobView{ID: "b" + hex.EncodeToString(id), Phase: "backup", TotalBytes: dev.Identity.Size}}
	s.mu.Lock()
	s.job = j
	s.mu.Unlock()
	go func() {
		res, err := s.Catalog.Backup(context.WithoutCancel(ctx), repo, set, src, []diskimage.Identity{dev.Identity})
		if err != nil {
			log.Printf("rescue: backup of %s: %v", dev.Name, err)
			j.set(func(v *JobView) { v.Phase, v.Error = "failed", err.Error() })
			return
		}
		var used int64
		for _, d := range res.Disks {
			used += d.Used
		}
		log.Printf("rescue: backed up %s, %d bytes in use", dev.Name, used)
		j.set(func(v *JobView) { v.Phase, v.Done, v.WrittenBytes = "done", 1, used })
	}()
	return j.snapshot(), nil
}

// release unmounts what the stick itself mounted of the partitions, which a
// backup reads unmounted.
func (s *Service) release(ctx context.Context, parts []string) error {
	for _, name := range parts {
		at := filepath.Join(s.media(), name)
		s.mu.Lock()
		i := slices.Index(s.mounts, at)
		s.mu.Unlock()
		if i < 0 {
			continue
		}
		if _, err := s.Run.Run(ctx, "umount", at); err != nil {
			return err
		}
		s.mu.Lock()
		s.mounts = slices.DeleteFunc(s.mounts, func(m string) bool { return m == at })
		delete(s.rw, name)
		s.mu.Unlock()
	}
	return nil
}

// fileSystems is the file system lsblk sees on each partition, by device
// name.
func fileSystems(ctx context.Context, r Runner) (map[string]string, error) {
	devs, err := lsblk(ctx, r)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, d := range devs {
		for _, c := range d.Children {
			out[c.Name] = strings.ToLower(c.FSType)
		}
	}
	return out, nil
}

// stickSource is one unmounted disk of the computer the stick started, read
// straight from its device.
type stickSource struct {
	root, work string
	run        Runner
	dev        diskimage.BlockDevice
	fs         map[string]string
}

func (src stickSource) List(context.Context) ([]diskimage.Identity, error) {
	return []diskimage.Identity{src.dev.Identity}, nil
}

func (src stickSource) Open(context.Context, []diskimage.Identity) ([]diskimage.Disk, error) {
	f, err := os.Open(filepath.Join(src.root, "dev", src.dev.Name))
	if err != nil {
		return nil, err
	}
	l, err := diskimage.ReadLayout(f, src.dev.Identity)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return []diskimage.Disk{&stickDisk{File: f, layout: l, src: src}}, nil
}

type stickDisk struct {
	*os.File
	layout diskimage.Layout
	src    stickSource
}

func (d *stickDisk) Layout() diskimage.Layout { return d.layout }

// Used asks partclone for the blocks each partition's file system holds.
func (d *stickDisk) Used(ctx context.Context) ([]diskimage.Range, error) {
	var out []diskimage.Range
	for _, p := range d.layout.Partitions {
		name := d.src.partition(p.Index)
		used, err := usedOf(ctx, d.src.run, d.src.work, filepath.Join(d.src.root, "dev", name), d.src.fs[name], p.Start, p.Size)
		if err != nil {
			return nil, err
		}
		out = append(out, used...)
	}
	return out, nil
}

// partition is the device name of the partition numbered index, "" when the
// kernel shows none.
func (src stickSource) partition(index int) string {
	for _, name := range src.dev.Partitions {
		b, err := os.ReadFile(filepath.Join(src.root, "sys", "block", src.dev.Name, name, "partition")) //nolint:gosec // G304: the kernel's partition number
		if err == nil && strings.TrimSpace(string(b)) == strconv.Itoa(index) {
			return name
		}
	}
	return ""
}
