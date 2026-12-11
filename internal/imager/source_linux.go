package imager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
)

// ErrNoHelper is a call to a helper that isn't set up or not running.
var ErrNoHelper = errors.New("the disk image helper is not running")

// Source reads Linux disk sets through the helper.
type Source struct {
	// Socket is the helper's socket, Socket when empty.
	Socket string
}

var _ diskimage.Source = Source{}

func (s Source) dial(ctx context.Context) (*Client, error) {
	path := s.Socket
	if path == "" {
		path = Socket
	}
	c, err := Dial(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoHelper, err)
	}
	h, err := c.Hello(ctx)
	if err != nil {
		_ = c.Close()
		return nil, err
	}
	if h.Protocol != Protocol {
		_ = c.Close()
		return nil, fmt.Errorf("the disk image helper does not match this BombVault (protocol %d, app %d). Turn whole-disk backups on again to update it", h.Protocol, Protocol)
	}
	return c, nil
}

// List names every disk of the machine.
func (s Source) List(ctx context.Context) ([]diskimage.Identity, error) {
	c, err := s.dial(ctx)
	if err != nil {
		return nil, err
	}
	defer c.Close() //nolint:errcheck // nothing open
	st, err := c.Probe(ctx)
	if err != nil {
		return nil, err
	}
	var out []diskimage.Identity
	for _, d := range st.Disks() {
		out = append(out, identity(d))
	}
	return out, nil
}

func identity(d linuxdisk.Device) diskimage.Identity {
	return diskimage.Identity{
		Serial: d.Serial, Model: d.Model, Bus: d.Tran, GUID: d.PTUUID,
		Size: d.Size, Sector: d.LogSec, PhysSector: d.PhySec,
	}
}

// matchDisk finds the disk of st that id names: by serial and size, or by
// the partition table's GUID when the device has no serial.
func matchDisk(st linuxdisk.Stack, id diskimage.Identity) (string, bool) {
	for _, d := range st.Disks() {
		if id.Serial != "" && d.Serial == id.Serial && d.Size == id.Size {
			return d.Name, true
		}
	}
	for _, d := range st.Disks() {
		if id.Serial == "" && id.GUID != "" && strings.EqualFold(d.PTUUID, id.GUID) {
			return d.Name, true
		}
	}
	return "", false
}

// Open freezes the disks and returns one Disk for each.
func (s Source) Open(ctx context.Context, disks []diskimage.Identity) ([]diskimage.Disk, error) {
	set, err := s.OpenSet(ctx, disks)
	if err != nil {
		return nil, err
	}
	return set.Disks(), nil
}

// Set is an open Linux disk set: its disks for the block part of the image
// and, in file mode, the file systems restic backs up beside them.
type Set struct {
	c      *Client
	names  []string
	opened Opened
	files  map[string]*os.File
	disks  []diskimage.Disk
	mu     sync.Mutex
	open   int
	once   sync.Once
}

// OpenSet freezes the disks through the helper.
func (s Source) OpenSet(ctx context.Context, ids []diskimage.Identity) (*Set, error) {
	c, err := s.dial(ctx)
	if err != nil {
		return nil, err
	}
	st, err := c.Probe(ctx)
	if err != nil {
		_ = c.Close()
		return nil, err
	}
	var names []string
	for _, id := range ids {
		name, ok := matchDisk(st, id)
		if !ok {
			_ = c.Close()
			return nil, fmt.Errorf("the disk %s %s (%s) is not attached", id.Model, id.Serial, id.GUID)
		}
		names = append(names, name)
	}
	opened, files, err := c.Open(ctx, names)
	if err != nil {
		_ = c.Close()
		return nil, err
	}
	set := &Set{c: c, names: names, opened: opened, files: files}
	if err := set.build(names); err != nil {
		set.release()
		return nil, err
	}
	return set, nil
}

func (set *Set) build(names []string) error {
	st, plan := set.opened.Stack, set.opened.Plan
	snaps := map[string]io.ReaderAt{}
	raw := map[string]io.ReaderAt{}
	for name, f := range set.files {
		kind, dev, _ := strings.Cut(name, ":")
		switch kind {
		case "snapshot":
			snaps[dev] = f
		case "raw":
			raw[dev] = f
		}
	}
	stackJSON, err := json.MarshalIndent(st, "", "\t")
	if err != nil {
		return err
	}
	planJSON, err := json.MarshalIndent(plan, "", "\t")
	if err != nil {
		return err
	}
	for _, name := range names {
		f, ok := set.files["disk:"+name]
		if !ok {
			return fmt.Errorf("the helper did not open %s", name)
		}
		d, err := linuxdisk.NewDisk(st, plan, name, linuxdisk.Views{
			Disk: f, Snapshots: snaps, Raw: raw,
			Map: func(ctx context.Context, device, fstype string) ([]linuxdisk.Range, error) {
				return set.c.Map(ctx, device, fstype)
			},
			Close: set.closeOne,
		})
		if err != nil {
			return err
		}
		files, err := set.recordsFor(name)
		if err != nil {
			return err
		}
		files["stack.json"] = stackJSON
		files["plan.json"] = planJSON
		d.SetFiles(files)
		set.disks = append(set.disks, d)
	}
	for _, name := range plan.Volumes {
		f, ok := set.files["zvol:"+name]
		ds, found := st.Dataset(name)
		if !ok || !found {
			return fmt.Errorf("the helper did not open the ZFS volume %s", name)
		}
		set.disks = append(set.disks, linuxdisk.NewVolume(ds, f, set.closeOne))
		set.names = append(set.names, name)
	}
	set.open = len(set.disks)
	return nil
}

// recordsFor picks the records that belong to the disk called name: its
// partition table, and the metadata and headers of what lies on it.
func (set *Set) recordsFor(name string) (map[string][]byte, error) {
	st := set.opened.Stack
	out := map[string][]byte{}
	for key, f := range set.files {
		rec, ok := strings.CutPrefix(key, "file:")
		if !ok {
			continue
		}
		on := false
		switch {
		case rec == "sfdisk/"+name+".dump":
			on = true
		case strings.HasPrefix(rec, "lvm/"):
			vg := strings.TrimSuffix(strings.TrimPrefix(rec, "lvm/"), ".vg")
			for _, g := range st.Groups {
				if g.Name == vg {
					for _, pv := range g.PVs {
						on = on || slices.Contains(st.DiskOf(pv.Device), name)
					}
				}
			}
		case strings.HasPrefix(rec, "luks/"):
			uuid := strings.TrimSuffix(strings.TrimPrefix(rec, "luks/"), ".img")
			for _, c := range st.Crypts {
				if c.UUID == uuid {
					on = slices.Contains(st.DiskOf(c.Device), name)
				}
			}
		}
		if !on {
			continue
		}
		b, err := io.ReadAll(io.NewSectionReader(f, 0, 1<<40))
		if err != nil {
			return nil, fmt.Errorf("record %s: %w", rec, err)
		}
		out[rec] = b
	}
	return out, nil
}

// Disks returns the disks of the set.
func (set *Set) Disks() []diskimage.Disk { return set.disks }

// Names are the device names of the disks, then the dataset names of the
// ZFS volumes, in the order of Disks.
func (set *Set) Names() []string { return set.names }

// Paths are where the helper shows each file set of the plan.
func (set *Set) Paths() []string { return set.opened.Paths }

// Plan tells how the set is read.
func (set *Set) Plan() linuxdisk.Plan { return set.opened.Plan }

// Stack is the stack of the set as it stood before any snapshot.
func (set *Set) Stack() linuxdisk.Stack { return set.opened.Stack }

// Backup has restic back up file set i of the plan.
func (set *Set) Backup(ctx context.Context, i int, b BackupRequest, onEvent func(string)) error {
	b.Set = i
	_, err := set.c.Backup(ctx, b, onEvent)
	return err
}

// Close releases the set at once, for a run that never hands its disks on.
func (set *Set) Close() error {
	set.release()
	return nil
}

// closeOne is each disk's Close; the last one releases the set.
func (set *Set) closeOne() error {
	set.mu.Lock()
	set.open--
	last := set.open == 0
	set.mu.Unlock()
	if last {
		set.release()
	}
	return nil
}

func (set *Set) release() {
	set.once.Do(func() {
		for _, f := range set.files {
			_ = f.Close()
		}
		_ = set.c.Release(context.Background())
		_ = set.c.Close()
	})
}
