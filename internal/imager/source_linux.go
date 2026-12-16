package imager

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
	"github.com/junkerderprovinz/bombvault/internal/progress"
)

// ErrNoHelper is a call to a helper that isn't set up or not running.
var ErrNoHelper = errors.New("the disk image helper is not running")

// Source reads Linux disk sets through the helper.
type Source struct {
	// Socket is the helper's socket, Socket when empty.
	Socket string
	// Version is the app's. A helper of another release is turned away,
	// since an update of the app leaves the copy it set up in place. Empty
	// takes any.
	Version string
}

// ErrOldHelper is a helper set up by another release of the app.
var ErrOldHelper = errors.New("the disk image helper comes from another release of BombVault. Turn whole-disk backups on again to update it")

// Check reaches the helper and greets it.
func (s Source) Check(ctx context.Context) error {
	c, err := s.dial(ctx)
	if err != nil {
		return err
	}
	return c.Close()
}

var (
	_ diskimage.Source    = Source{}
	_ diskimage.Describer = Source{}
)

func (s Source) dial(ctx context.Context) (*Client, error) {
	path := s.Socket
	if path == "" {
		path = Socket
	}
	c, err := Dial(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoHelper, err)
	}
	hctx, cancel := context.WithTimeout(ctx, helloTimeout)
	defer cancel()
	h, err := c.Hello(hctx)
	if err != nil {
		_ = c.Close()
		if hctx.Err() != nil && ctx.Err() == nil {
			return nil, fmt.Errorf("%w: it did not answer within %s", ErrNoHelper, helloTimeout)
		}
		return nil, err
	}
	if s.Version != "" && h.Version != s.Version {
		_ = c.Close()
		return nil, fmt.Errorf("%w (helper %s, app %s)", ErrOldHelper, h.Version, s.Version)
	}
	if h.Protocol != Protocol {
		_ = c.Close()
		return nil, fmt.Errorf("the disk image helper does not match this BombVault (protocol %d, app %d). Turn whole-disk backups on again to update it", h.Protocol, Protocol)
	}
	return c, nil
}

// CheckKeys has the helper try keys on the LUKS headers the file mode image
// of records kept.
func (s Source) CheckKeys(ctx context.Context, records, keys map[string][]byte) error {
	c, err := s.dial(ctx)
	if err != nil {
		return err
	}
	defer c.Close() //nolint:errcheck // nothing was written
	err = c.CheckKeys(ctx, RestoreRequest{Records: records, Keys: keys})
	if e := (*Error)(nil); errors.As(err, &e) && e.Code == CodeKey {
		return linuxdisk.PassphraseError(e.Msg)
	}
	return err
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

// Describe reads the partitions of the disk id names from the helper's probe,
// the same stack an image of it is planned from.
func (s Source) Describe(ctx context.Context, id diskimage.Identity) (diskimage.Layout, error) {
	c, err := s.dial(ctx)
	if err != nil {
		return diskimage.Layout{}, err
	}
	defer c.Close() //nolint:errcheck // nothing open
	st, err := c.Probe(ctx)
	if err != nil {
		return diskimage.Layout{}, err
	}
	name, ok := st.DiskFor(id)
	if !ok {
		return diskimage.Layout{}, fmt.Errorf("the disk %s %s (%s) is not attached", id.Model, id.Serial, id.GUID)
	}
	l, _ := st.Describe(name)
	return l, nil
}

func identity(d linuxdisk.Device) diskimage.Identity {
	return diskimage.Identity{
		Serial: d.Serial, Model: d.Model, Bus: d.Tran, GUID: d.PTUUID,
		Size: d.Size, Sector: d.LogSec, PhysSector: d.PhySec,
	}
}

// Open freezes the disks and returns one Disk for each.
func (s Source) Open(ctx context.Context, disks []diskimage.Identity) ([]diskimage.Disk, error) {
	set, err := s.OpenSet(ctx, disks)
	if err != nil {
		return nil, err
	}
	return set.Disks(), nil
}

// OpenFiles freezes the disks like Open, as mode asks. In file mode it backs
// each file set up into r and records the snapshots in the layout of every
// disk, and a file set that can't be backed up whole fails the call.
func (s Source) OpenFiles(ctx context.Context, ids []diskimage.Identity, mode string, r linuxdisk.FileRepo) ([]diskimage.Disk, error) {
	set, err := s.openSet(ctx, ids, mode)
	if err != nil {
		return nil, err
	}
	if set.Plan().Mode == linuxdisk.ModeFiles {
		if err := set.backupFiles(ctx, r); err != nil {
			set.release()
			return nil, err
		}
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
	// records are the records of each disk, which the layouts share.
	records []map[string][]byte
	mu      sync.Mutex
	open    int
	once    sync.Once
}

// OpenSet freezes the disks through the helper.
func (s Source) OpenSet(ctx context.Context, ids []diskimage.Identity) (*Set, error) {
	return s.openSet(ctx, ids, "")
}

func (s Source) openSet(ctx context.Context, ids []diskimage.Identity, mode string) (*Set, error) {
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
		name, ok := st.DiskFor(id)
		if !ok {
			_ = c.Close()
			return nil, fmt.Errorf("the disk %s %s (%s) is not attached", id.Model, id.Serial, id.GUID)
		}
		names = append(names, name)
	}
	opened, files, err := c.Open(ctx, names, mode)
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
		files[linuxdisk.RecordStack] = stackJSON
		files[linuxdisk.RecordPlan] = planJSON
		d.SetFiles(files)
		set.disks = append(set.disks, d)
		set.records = append(set.records, files)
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

// Backup has restic back up file set i of the plan, telling onEvent each
// JSON line it prints. A file restic could not read fails the run, unless
// it went away from the live file system, where it would be missing anyway.
func (set *Set) Backup(ctx context.Context, i int, b BackupRequest, onEvent func(string)) (linuxdisk.FileSnapshot, error) {
	b.Set = i
	var out backupOutcome
	code, err := set.c.Backup(ctx, b, func(line string) {
		out.read(line)
		if onEvent != nil {
			onEvent(line)
		}
	})
	return out.snapshot(set.Plan().Files[i].Target, set.Paths()[i], code, err)
}

// backupFiles backs every file set up into r and records the snapshots in
// the layout of each disk.
func (set *Set) backupFiles(ctx context.Context, r linuxdisk.FileRepo) error {
	env := envMap(r.Env)
	sink := progress.SinkFrom(ctx)
	n := len(set.Paths())
	snaps := make([]linuxdisk.FileSnapshot, 0, n)
	for i := range n {
		snap, err := set.Backup(ctx, i, BackupRequest{Repo: r.Location, Env: env, Tags: r.Tags, Host: r.Host}, func(line string) {
			var st struct {
				Type string  `json:"message_type"`
				Done float64 `json:"percent_done"`
			}
			if sink != nil && json.Unmarshal([]byte(line), &st) == nil && st.Type == "status" {
				sink((float64(i) + st.Done) / float64(n) * 100)
			}
		})
		if err != nil {
			return err
		}
		snaps = append(snaps, snap)
	}
	b, err := json.Marshal(snaps)
	if err != nil {
		return err
	}
	for _, recs := range set.records {
		recs[linuxdisk.RecordFiles] = b
	}
	return nil
}

// envMap turns KEY=value pairs into the map a request carries.
func envMap(env []string) map[string]string {
	out := map[string]string{}
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok {
			out[k] = v
		}
	}
	return out
}

// backupOutcome is what restic's JSON lines tell of one backup: the
// snapshot, how much it held, and the files it could not read, apart from
// those that were gone by the time it got to them.
type backupOutcome struct {
	id     string
	bytes  int64
	unread []string
	gone   int
}

// snapshot is the file set at path, mounted at target, once restic ended
// with code and err.
func (o backupOutcome) snapshot(target, path string, code int, err error) (linuxdisk.FileSnapshot, error) {
	switch {
	case len(o.unread) > 0:
		return linuxdisk.FileSnapshot{}, fmt.Errorf("restic couldn't read %d files of %s, %s for one, so the image would be missing them", len(o.unread), target, o.unread[0])
	case err != nil && code != 3:
		return linuxdisk.FileSnapshot{}, fmt.Errorf("back up the files of %s: %w", target, err)
	case o.id == "":
		return linuxdisk.FileSnapshot{}, fmt.Errorf("restic made no snapshot of the files of %s", target)
	}
	if o.gone > 0 {
		log.Printf("imager: %d files of %s went away while restic read them", o.gone, target)
	}
	return linuxdisk.FileSnapshot{ID: o.id, Path: path, Bytes: o.bytes}, nil
}

func (o *backupOutcome) read(line string) {
	var m struct {
		Type  string `json:"message_type"`
		ID    string `json:"snapshot_id"`
		Bytes int64  `json:"total_bytes_processed"`
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		Item string `json:"item"`
	}
	if json.Unmarshal([]byte(line), &m) != nil {
		return
	}
	switch m.Type {
	case "summary":
		o.id, o.bytes = m.ID, m.Bytes
	case "error":
		if strings.Contains(m.Error.Message, "no such file or directory") {
			o.gone++
			return
		}
		o.unread = append(o.unread, cmp.Or(m.Item, m.Error.Message))
	}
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

// OpenTarget opens the disk id names for a restore through the helper.
func (s Source) OpenTarget(ctx context.Context, id diskimage.Identity) (diskimage.Target, error) {
	ts, err := s.OpenTargets(ctx, []diskimage.Identity{id})
	if err != nil {
		return nil, err
	}
	return ts[0], nil
}

// OpenTargets opens the disks ids name for the restore of an image that
// spans them, all in one session of the helper, so the restore of its files
// can rebuild what lies across them.
func (s Source) OpenTargets(ctx context.Context, ids []diskimage.Identity) ([]diskimage.Target, error) {
	c, err := s.dial(ctx)
	if err != nil {
		return nil, err
	}
	st, err := c.Probe(ctx)
	if err != nil {
		_ = c.Close()
		return nil, err
	}
	g := &targetGroup{}
	var out []diskimage.Target
	fail := func(err error) ([]diskimage.Target, error) {
		for _, t := range out {
			_ = t.(*Target).f.Close()
		}
		_ = c.Close()
		return nil, err
	}
	for _, id := range ids {
		name, ok := st.DiskFor(id)
		if !ok {
			return fail(fmt.Errorf("the disk %s %s is not attached", id.Model, id.Serial))
		}
		d, _ := st.Device(name)
		f, err := c.Target(ctx, name)
		if err != nil {
			return fail(err)
		}
		out = append(out, &Target{c: c, f: f, name: name, id: identity(d), group: g})
	}
	g.open = len(out)
	return out, nil
}

// targetGroup counts the disks of one session of the helper still open for
// a restore. The session ends with the last of them.
type targetGroup struct {
	open int
}

// Target is a disk the helper opened for a restore. Its session stays open
// until Close, so the restore of a file mode image goes onto the very disks
// that took its blocks.
type Target struct {
	c     *Client
	f     *os.File
	name  string
	id    diskimage.Identity
	group *targetGroup
}

var _ diskimage.Target = (*Target)(nil)

func (t *Target) WriteAt(p []byte, off int64) (int, error) { return t.f.WriteAt(p, off) }

// ReadAt reads the disk, which lets a two-way restore skip what matches.
func (t *Target) ReadAt(p []byte, off int64) (int, error) { return t.f.ReadAt(p, off) }

func (t *Target) Identity() diskimage.Identity { return t.id }

// Sync flushes the disk and has the helper make the kernel read the
// partition table the image wrote.
func (t *Target) Sync() error {
	if err := t.f.Sync(); err != nil {
		return err
	}
	return t.c.Sync(context.Background(), t.name)
}

// RestoreFiles brings back what a file mode image of one disk keeps as
// files once its blocks are on the disk, from the records of the image and
// the repository r its snapshots lie in.
func (t *Target) RestoreFiles(ctx context.Context, records, keys map[string][]byte, r linuxdisk.FileRepo, progress func(phase string, done float64)) ([]linuxdisk.Note, error) {
	im, ok, err := linuxdisk.ReadImage(records)
	if err != nil {
		return nil, err
	}
	if !ok || len(im.Stack.Disks()) != 1 {
		return nil, errors.New("the records are not those of an image of one disk")
	}
	return restoreFiles(ctx, map[string]*Target{im.Stack.Disks()[0].Name: t}, records, keys, r, progress)
}

// RestoreFiles brings back what a file mode image keeps as files once its
// blocks are on targets, which name the disk each disk of the image went
// onto. The targets come from one OpenTargets.
func (Source) RestoreFiles(ctx context.Context, targets map[string]diskimage.Target, records, keys map[string][]byte, r linuxdisk.FileRepo, progress func(phase string, done float64)) ([]linuxdisk.Note, error) {
	own := map[string]*Target{}
	for disk, t := range targets {
		ht, ok := t.(*Target)
		if !ok {
			return nil, errors.New("a disk of the restore was not opened by the helper")
		}
		own[disk] = ht
	}
	return restoreFiles(ctx, own, records, keys, r, progress)
}

func restoreFiles(ctx context.Context, targets map[string]*Target, records, keys map[string][]byte, r linuxdisk.FileRepo, progress func(phase string, done float64)) ([]linuxdisk.Note, error) {
	var c *Client
	devices := map[string]string{}
	for disk, t := range targets {
		if c != nil && t.c != c {
			return nil, errors.New("the disks of a restore were opened in different sessions")
		}
		c = t.c
		devices[disk] = t.name
		if t.f != nil {
			if err := t.f.Close(); err != nil {
				return nil, err
			}
			t.f = nil
		}
	}
	if c == nil {
		return nil, errors.New("the restore names no disk")
	}
	return c.Restore(ctx, RestoreRequest{Devices: devices, Records: records, Keys: keys, Repo: r.Location, Env: envMap(r.Env)}, func(line string) {
		var ev RestoreEvent
		if progress != nil && json.Unmarshal([]byte(line), &ev) == nil {
			progress(ev.Phase, ev.Done)
		}
	})
}

func (t *Target) Close() error {
	var err error
	if t.f != nil {
		err = t.f.Close()
		t.f = nil
	}
	g := t.group
	if g == nil {
		return err
	}
	t.group = nil
	if g.open--; g.open > 0 {
		return err
	}
	if cErr := t.c.Close(); err == nil {
		err = cErr
	}
	return err
}
