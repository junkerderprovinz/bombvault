package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/robfig/cron/v3"

	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/conditions"
	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/bootdrill"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/schedule"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// diskState is what the disks section keeps while the service runs.
type diskState struct {
	mu      sync.Mutex
	source  diskimage.Source
	imager  ImagerSetup
	running map[string]bool
	stats   map[string]diskSetStats
	jobs    map[string]*diskRestoreJob
	images  map[string]diskImageRef
	// browsing holds the images the Restore page has open, by snapshot.
	browsing map[string]*openImage
	// mounter shows an image as a drive or a folder, and mounts holds the
	// images it shows now, by snapshot.
	mounter ImageMounter
	mounts  map[string]MountedImage
	// openRepo turns a repository into what the image core writes through.
	// Tests put a repository of their own here.
	openRepo func(eng ResticEngine, repo string, mode restic.Mode) diskimage.Repo
	// boots are the sets whose start test runs, here or on home, and
	// nodeBoots the start tests home runs for its nodes.
	boots     map[string]bool
	nodeBoots map[string]*nodeBoot
	// bootSlot lets one virtual machine at a time start on this host.
	bootSlot sync.Mutex
	// Tests put runners, a watch, home's answers and a node's repository of
	// their own here.
	bootHere  func(ctx context.Context) (bootdrill.Runner, string, error)
	bootWatch bootdrill.Watch
	bootPoll  time.Duration
	callHome  func(ctx context.Context, path string, body []byte) (int, []byte, error)
	nodeRepo  func(ctx context.Context, nodeID string) (diskimage.Repo, error)
}

type diskSetStats struct {
	count  int
	stored int64
}

// Defaults of a new disk set: an image a week, the balanced keep rule of
// image sets, which starts at weeks, and a check of the newest image a month.
const (
	defaultDiskSchedule  = "weekly Sun 13:00"
	defaultDiskDrillDays = 30
	diskRunKind          = "backup"
	diskBackupKey        = "disks:"
	runSucceeded         = "success"
	runFailed            = "failed"
)

var defaultDiskKeep = [5]int{0, 0, 4, 6, 0}

// diskOffsiteDomain is the section whose off-site copy carries the images.
const diskOffsiteDomain = "files"

var (
	errNoDiskSource = errors.New("this computer cannot read whole disks")
	errDiskSetBusy  = errors.New("an image of this set is being taken already")
)

// SetDiskSource gives the service what reads the computer's disks. Without
// one the disks section lists nothing and refuses to take images.
func (s *Service) SetDiskSource(src diskimage.Source) {
	s.disks.mu.Lock()
	defer s.disks.mu.Unlock()
	s.disks.source = src
}

func (s *Service) diskSource() (diskimage.Source, error) {
	s.disks.mu.Lock()
	defer s.disks.mu.Unlock()
	if s.disks.source == nil {
		return nil, errNoDiskSource
	}
	return s.disks.source, nil
}

// diskID is how the page names a disk: its serial, else its GUID.
func diskID(id diskimage.Identity) string {
	if strings.TrimSpace(id.Serial) != "" {
		return strings.TrimSpace(id.Serial)
	}
	return id.GUID
}

// diskView is a disk as the page shows it.
type diskView struct {
	ID         string              `json:"id"`
	Model      string              `json:"model"`
	Serial     string              `json:"serial"`
	Bytes      int64               `json:"bytes"`
	Bus        string              `json:"bus"`
	System     bool                `json:"system,omitempty"`
	Removable  bool                `json:"removable,omitempty"`
	OS         string              `json:"os,omitempty"`
	Partitions []diskPartitionView `json:"partitions"`
}

type diskPartitionView struct {
	ID        string `json:"id"`
	Role      string `json:"role"`
	FS        string `json:"fs"`
	Label     string `json:"label,omitempty"`
	Bytes     int64  `json:"bytes"`
	BitLocker bool   `json:"bitlocker,omitempty"`
	LVM       bool   `json:"lvm,omitempty"`
	Mount     string `json:"mount,omitempty"`
	UsedBytes int64  `json:"usedBytes,omitempty"`
}

func newDiskView(id diskimage.Identity, l diskimage.Layout) diskView {
	v := diskView{
		ID: diskID(id), Model: id.Model, Serial: id.Serial, Bytes: id.Size, Bus: id.Bus,
		System: l.System[diskimage.SystemRunning] == "true", Removable: strings.EqualFold(id.Bus, "usb"),
		OS: l.System[diskimage.SystemOS], Partitions: []diskPartitionView{},
	}
	for _, p := range l.Partitions {
		pv := diskPartitionView{ID: fmt.Sprintf("p%d", p.Index), FS: strings.ToUpper(p.FS), Label: cmp.Or(p.Label, p.Name), Bytes: p.Size, BitLocker: p.BitLocker, LVM: p.FS == "lvm", Mount: p.Mount, UsedBytes: p.Used}
		switch p.Role {
		case diskimage.RoleSystem:
			pv.Role = "linux-root"
			if strings.EqualFold(p.FS, "ntfs") {
				pv.Role = "windows"
			}
		case diskimage.RoleBIOSBoot:
			pv.Role = "linux-boot"
		case diskimage.RoleESP, diskimage.RoleMSR, diskimage.RoleRecovery, diskimage.RoleSwap:
			pv.Role = p.Role
		default:
			pv.Role = "data"
		}
		if v.OS == "" && p.Role == diskimage.RoleSystem {
			v.OS = map[string]string{"windows": "windows", "linux-root": "linux"}[pv.Role]
		}
		v.Partitions = append(v.Partitions, pv)
	}
	return v
}

// imageSystemName names the system a disk holds the way its source recorded it,
// such as "Windows 11 Pro 24H2" or the distribution's own name.
func imageSystemName(sys map[string]string) string {
	if p := sys[diskimage.SystemWindowsProduct]; p != "" {
		return strings.TrimSpace(p + " " + sys[diskimage.SystemWindowsRelease])
	}
	return sys[diskimage.SystemLinuxDistro]
}

// ListDisks lists the disks of the computer with their partitions, where
// the source can read them without taking an image.
func (s *Service) ListDisks(ctx context.Context) ([]diskView, error) {
	src, err := s.diskSource()
	if err != nil {
		return nil, err
	}
	ids, err := src.List(ctx)
	if err != nil {
		return nil, err
	}
	desc, _ := src.(diskimage.Describer)
	out := make([]diskView, 0, len(ids))
	for _, id := range ids {
		var l diskimage.Layout
		if desc != nil {
			if l, err = desc.Describe(ctx, id); err != nil {
				log.Printf("api: disks: read the layout of %s: %v", diskID(id), err) //nolint:gosec // G706: a disk serial from the system
			}
		}
		out = append(out, newDiskView(id, l))
	}
	return out, nil
}

// diskSetView is a disk set as the page reads and saves it.
type diskSetView struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Disks       []string `json:"disks"`
	LinuxMode   string   `json:"linuxMode"`
	Schedule    string   `json:"schedule"`
	Keep        [5]int   `json:"keep"`
	Target      string   `json:"target"`
	NoTPM       bool     `json:"noTpm"`
	DrillDays   int      `json:"drillDays"`
	LastImage   int64    `json:"lastImage"`
	LastOK      bool     `json:"lastOk"`
	StoredBytes int64    `json:"storedBytes"`
	ImageCount  int      `json:"imageCount"`
	Drills      struct {
		Image diskDrillView `json:"image"`
		Boot  diskDrillView `json:"boot"`
	} `json:"drills"`
}

type diskDrillView struct {
	At     int64  `json:"at"`
	OK     bool   `json:"ok"`
	Server string `json:"server,omitempty"`
	// Found is what a passed image check read, Problem and Subject what a
	// failed one found wrong and where.
	Found   *diskDrillFound `json:"found,omitempty"`
	Problem string          `json:"problem,omitempty"`
	Subject string          `json:"subject,omitempty"`
	// Outcome, Reason and Shot are a start test's: started, loops or
	// failed, why it failed, and whether its last screen is kept.
	Outcome string `json:"outcome,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Shot    bool   `json:"shot,omitempty"`
}

func (s *Service) diskSetView(set store.DiskSet) diskSetView {
	v := diskSetView{ID: set.ID, Name: set.Name, LinuxMode: set.Mode, Schedule: set.Schedule, Keep: set.Keep, Target: set.Target, NoTPM: set.NoTPM, DrillDays: set.DrillDays, Disks: []string{}}
	for _, d := range set.Disks {
		v.Disks = append(v.Disks, d.ID)
	}
	if run, err := s.store.LastRunOfKind(set.ID, diskRunKind); err == nil && run != nil && run.FinishedAt != nil {
		v.LastOK = run.Status == runSucceeded
	}
	if at, err := s.store.LastSuccessOfKind(set.ID, diskRunKind); err == nil {
		v.LastImage = at
	}
	s.disks.mu.Lock()
	st := s.disks.stats[set.ID]
	s.disks.mu.Unlock()
	v.ImageCount, v.StoredBytes = st.count, st.stored
	for kind, dst := range map[string]*diskDrillView{"image": &v.Drills.Image, "boot": &v.Drills.Boot} {
		if d, ok, err := s.store.LatestRestoreDrillKind(store.DisksDomain, set.ID, kind); err == nil && ok {
			*dst = newDiskDrillView(d)
			if kind == diskDrillBoot {
				*dst = s.bootDrillView(d)
			}
		}
	}
	return v
}

// ListDiskSets returns every disk set as the page shows it.
func (s *Service) ListDiskSets() ([]diskSetView, error) {
	sets, err := s.store.ListDiskSets()
	if err != nil {
		return nil, err
	}
	out := make([]diskSetView, 0, len(sets))
	for _, set := range sets {
		out = append(out, s.diskSetView(set))
	}
	return out, nil
}

var (
	errDiskSetName     = errors.New("give the image set a name")
	errDiskSetNoDisks  = errors.New("pick at least one disk for the image set")
	errDiskSetSchedule = errors.New("the schedule is not one BombVault understands")
	errDiskSetKeep     = errors.New("the keep rule cannot hold a negative count")
	errDiskUnknown     = errors.New("one of the picked disks is not attached to this computer")
)

// diskSetFrom checks a set the page sent and turns it into a row. Disks are
// looked up among the attached ones, and a disk the set already had stays
// while it is unplugged.
func (s *Service) diskSetFrom(ctx context.Context, v diskSetView, prev store.DiskSet) (store.DiskSet, error) {
	set := prev
	set.Name = strings.TrimSpace(v.Name)
	if set.Name == "" {
		return store.DiskSet{}, errDiskSetName
	}
	if len(v.Disks) == 0 {
		return store.DiskSet{}, errDiskSetNoDisks
	}
	set.Schedule = strings.TrimSpace(v.Schedule)
	if set.Schedule == "" {
		set.Schedule = defaultDiskSchedule
	}
	if _, err := schedule.ParseCadence(set.Schedule); err != nil {
		return store.DiskSet{}, errDiskSetSchedule
	}
	for _, n := range v.Keep {
		if n < 0 {
			return store.DiskSet{}, errDiskSetKeep
		}
	}
	set.Keep = v.Keep
	if set.Keep == [5]int{} && prev.ID == "" {
		set.Keep = defaultDiskKeep
	}
	set.Mode = store.DiskModeFiles
	if v.LinuxMode == store.DiskModeBlock {
		set.Mode = store.DiskModeBlock
	}
	set.Target, set.NoTPM = strings.TrimSpace(v.Target), v.NoTPM
	set.DrillDays = max(v.DrillDays, 0)
	if v.DrillDays == 0 && prev.ID == "" {
		set.DrillDays = defaultDiskDrillDays
	}

	var attached []diskimage.Identity
	if src, err := s.diskSource(); err == nil {
		if attached, err = src.List(ctx); err != nil {
			return store.DiskSet{}, err
		}
	}
	set.Disks = nil
	for _, id := range v.Disks {
		if i := slices.IndexFunc(attached, func(a diskimage.Identity) bool { return diskID(a) == id }); i >= 0 {
			a := attached[i]
			set.Disks = append(set.Disks, store.DiskRef{ID: id, Serial: a.Serial, GUID: a.GUID, Model: a.Model, Size: a.Size})
			continue
		}
		if i := slices.IndexFunc(prev.Disks, func(d store.DiskRef) bool { return d.ID == id }); i >= 0 {
			set.Disks = append(set.Disks, prev.Disks[i])
			continue
		}
		return store.DiskSet{}, errDiskUnknown
	}
	return set, nil
}

// CreateDiskSet stores a new disk set and refreshes what the group keeps to
// bring this computer back, which names the places its backups lie.
func (s *Service) CreateDiskSet(ctx context.Context, v diskSetView) (diskSetView, error) {
	set, err := s.diskSetFrom(ctx, v, store.DiskSet{Enabled: true})
	if err != nil {
		return diskSetView{}, err
	}
	if set, err = s.store.CreateDiskSet(set); err != nil {
		return diskSetView{}, err
	}
	go s.RenewDeposits(context.WithoutCancel(ctx))
	return s.diskSetView(set), nil
}

// UpdateDiskSet saves the page's changes to a disk set.
func (s *Service) UpdateDiskSet(ctx context.Context, id string, v diskSetView) (diskSetView, error) {
	prev, err := s.store.GetDiskSet(id)
	if err != nil {
		return diskSetView{}, err
	}
	set, err := s.diskSetFrom(ctx, v, prev)
	if err != nil {
		return diskSetView{}, err
	}
	if err := s.store.UpdateDiskSet(set); err != nil {
		return diskSetView{}, err
	}
	return s.diskSetView(set), nil
}

// DeleteDiskSet removes a disk set and the last screen of its start test.
// Its images stay where they are.
func (s *Service) DeleteDiskSet(id string) error {
	if err := s.store.DeleteDiskSet(id); err != nil {
		return err
	}
	_ = os.Remove(s.bootScreenPath(id))
	return nil
}

// diskHome is the repository a set's images go to: the storage location it
// names, or the folders' own repository when it names none or that one.
func (s *Service) diskHome(ctx context.Context, set store.DiskSet) (string, restic.Mode, ResticEngine, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return "", restic.Mode{}, nil, err
	}
	repo, err := s.repoFor(settings, "files", "local")
	if err != nil {
		return "", restic.Mode{}, nil, err
	}
	if set.Target != "" {
		loc, err := s.StorageLocation(set.Target)
		if err != nil {
			return "", restic.Mode{}, nil, fmt.Errorf("the storage location of %q: %w", set.Name, err)
		}
		home := slices.ContainsFunc(loc.Sections, func(sec locationSection) bool { return sec.Domain == "files" && sec.Use == useHome })
		if !home && len(loc.repos) > 0 {
			repo = loc.repos[0]
		}
	}
	mode := s.primaryModeFor(settings, "files", repo)
	if err := s.EnsureRepo(ctx, repo, mode); err != nil {
		return "", restic.Mode{}, nil, err
	}
	if restic.IsRemoteRepo(repo) {
		return repo, mode, unlockOnLockErr{ResticEngine: s.engine, s: s}, nil
	}
	s.unlockStale(ctx, repo, mode)
	return repo, mode, s.engine, nil
}

func (s *Service) diskRepo(eng ResticEngine, repo string, mode restic.Mode) diskimage.Repo {
	s.disks.mu.Lock()
	open := s.disks.openRepo
	s.disks.mu.Unlock()
	if open != nil {
		return open(eng, repo, mode)
	}
	return &resticDiskRepo{engine: eng, repo: repo, mode: mode, svc: s}
}

// BackupDiskSet takes an image of every disk of the set.
func (s *Service) BackupDiskSet(ctx context.Context, id string) (_ diskimage.BackupResult, retErr error) {
	set, err := s.store.GetDiskSet(id)
	if err != nil {
		return diskimage.BackupResult{}, err
	}
	s.disks.mu.Lock()
	if s.disks.running == nil {
		s.disks.running = map[string]bool{}
	}
	if s.disks.running[id] {
		s.disks.mu.Unlock()
		return diskimage.BackupResult{}, errDiskSetBusy
	}
	s.disks.running[id] = true
	s.disks.mu.Unlock()
	defer func() {
		s.disks.mu.Lock()
		delete(s.disks.running, id)
		s.disks.mu.Unlock()
	}()

	defer conditions.KeepAwake("Taking an image of " + set.Name)()
	ctx, cancel := backupHoldCtx(ctx)
	defer cancel()
	key := diskBackupKey + set.Name
	if err := s.registerBackupCancel(ctx, key, cancel); err != nil {
		return diskimage.BackupResult{}, err
	}
	defer s.endBackupCancel(key, &retErr)

	runs := runsAdapter{st: s.store, ctx: ctx, svc: s, cancelKey: key}
	runID, err := runs.Start(set.ID, diskRunKind)
	if err != nil {
		return diskimage.BackupResult{}, err
	}
	res, repo, mode, err := s.takeImages(ctx, set, key)
	if err != nil {
		_ = runs.Finish(runID, runFailed, backup.Summary{}, truncateRunError(err))
		return diskimage.BackupResult{}, err
	}
	if err := runs.Finish(runID, runSucceeded, res.Summary, ""); err != nil {
		log.Printf("api: disks: record the run of %q: %v", set.Name, err) //nolint:gosec // G706: the set's name is %q-quoted
	}
	s.keepDiskImages(ctx, set, repo, mode)
	if settings, err := s.store.GetSettings(); err == nil {
		s.replicateOffsite(ctx, diskOffsiteDomain, settings, repo, diskimage.SetTag(set.ID))
	}
	return res, nil
}

func truncateRunError(err error) string {
	msg := scrubError(err)
	if len(msg) > 2000 {
		msg = msg[:2000]
	}
	return msg
}

func (s *Service) takeImages(ctx context.Context, set store.DiskSet, key string) (diskimage.BackupResult, string, restic.Mode, error) {
	if len(set.Disks) == 0 {
		return diskimage.BackupResult{}, "", restic.Mode{}, errDiskSetNoDisks
	}
	src, err := s.diskSource()
	if err != nil {
		return diskimage.BackupResult{}, "", restic.Mode{}, err
	}
	repo, mode, eng, err := s.diskHome(ctx, set)
	if err != nil {
		return diskimage.BackupResult{}, "", restic.Mode{}, err
	}
	ids := make([]diskimage.Identity, len(set.Disks))
	for i, d := range set.Disks {
		ids[i] = diskimage.Identity{Serial: d.Serial, GUID: d.GUID, Model: d.Model, Size: d.Size}
	}
	run := newRunID()
	if fs, ok := src.(fileModeSource); ok {
		files, err := fileRepo(eng, repo, mode, diskimage.FilesTag(set.ID), diskimage.RunTag(run))
		if err != nil {
			return diskimage.BackupResult{}, "", restic.Mode{}, err
		}
		src = filesFirst{Source: src, open: func(ctx context.Context, ids []diskimage.Identity) ([]diskimage.Disk, error) {
			return fs.OpenFiles(ctx, ids, set.Mode, files)
		}}
	}
	r := s.diskRepo(eng, repo, mode)
	pctx, startedAt := s.progBegin(ctx, key, "backup")
	res, err := diskimage.Backup(pctx, diskimage.BackupOptions{
		SetID:    set.ID,
		Source:   src,
		Disks:    ids,
		Repo:     r,
		StageDir: filepath.Join(s.cfg.DataDir, "disk-stage", set.ID),
		CacheDir: filepath.Join(s.cfg.DataDir, "disk-hashes", set.ID),
		Tags:     []string{diskimage.RunTag(run)},
	})
	s.progEnd(key, "backup", err == nil, startedAt)
	if err != nil {
		s.forgetRun(context.WithoutCancel(ctx), r, run)
		return diskimage.BackupResult{}, "", restic.Mode{}, err
	}
	return res, repo, mode, nil
}

func diskKeepPolicy(set store.DiskSet) restic.RetentionPolicy {
	return restic.RetentionPolicy{KeepLast: set.Keep[0], KeepDaily: set.Keep[1], KeepWeekly: set.Keep[2], KeepMonthly: set.Keep[3], KeepYearly: set.Keep[4]}
}

// keepDiskImages applies the set's keep rule to its images and refreshes the
// count the page shows.
func (s *Service) keepDiskImages(ctx context.Context, set store.DiskSet, repo string, mode restic.Mode) {
	p := diskKeepPolicy(set)
	tag := diskimage.SetTag(set.ID)
	if p.Any() {
		unlock := s.lockDomainFor("files", "retention")
		snaps, err := s.engine.Snapshots(ctx, repo, mode)
		if err == nil {
			_, err = s.applyRetentionToTags(ctx, repo, p, mode, []string{tag}, snaps, nil)
		}
		unlock()
		if err != nil {
			log.Printf("api: disks: keep rule of %q: %v", set.Name, scrubError(err)) //nolint:gosec // G706: the set's name is %q-quoted
		}
	}
	s.forgetLooseFiles(ctx, set.ID, s.diskRepo(s.engine, repo, mode))
	s.refreshDiskStats(ctx, set.ID, repo, mode)
}

func (s *Service) refreshDiskStats(ctx context.Context, setID, repo string, mode restic.Mode) []restic.Snapshot {
	snaps, err := s.engine.Snapshots(ctx, repo, mode)
	if err != nil {
		return nil
	}
	tag := diskimage.SetTag(setID)
	var mine []restic.Snapshot
	var st diskSetStats
	for _, sn := range snaps {
		if slices.Contains(sn.Tags, tag) {
			mine = append(mine, sn)
			st.count++
		}
	}
	if runs, err := s.store.ListRunsFiltered(store.RunFilter{TargetIDs: []string{setID}, Kinds: []string{diskRunKind}}); err == nil {
		for _, r := range runs {
			if r.Status == runSucceeded && slices.ContainsFunc(mine, func(sn restic.Snapshot) bool { return sn.ID == r.SnapshotID }) {
				st.stored += r.Bytes
			}
		}
	}
	s.disks.mu.Lock()
	if s.disks.stats == nil {
		s.disks.stats = map[string]diskSetStats{}
	}
	s.disks.stats[setID] = st
	s.disks.mu.Unlock()
	return mine
}

// RunDueDiskSets takes an image of every switched-on set whose schedule came
// round since its last run, one after the other, and checks the images that
// are due for it. wait holds a set back while the computer should not start
// an image and fails once the run is to end.
func (s *Service) RunDueDiskSets(ctx context.Context, wait func(id string) error) error {
	sets, err := s.store.ListDiskSets()
	if err != nil {
		return err
	}
	now := time.Now()
	var errs []error
	for _, set := range sets {
		if !set.Enabled || !s.diskSetDue(set, now) {
			continue
		}
		if wait != nil && wait(set.ID) != nil {
			return nil
		}
		if _, err := s.BackupDiskSet(ctx, set.ID); err != nil && !IsBackupCancelled(err) {
			errs = append(errs, fmt.Errorf("%s: %w", set.Name, err))
		}
	}
	for _, set := range sets {
		if set.Enabled && s.diskDrillDue(set, now) {
			if _, err := s.RunDiskDrill(ctx, set.ID, diskDrillImage); err != nil && !errors.Is(err, errDiskNoImage) {
				errs = append(errs, fmt.Errorf("%s: check: %w", set.Name, err))
			}
		}
	}
	return errors.Join(errs...)
}

// NextDiskSetRun is when the soonest switched-on set is due next.
func (s *Service) NextDiskSetRun(now time.Time) (time.Time, bool) {
	sets, err := s.store.ListDiskSets()
	if err != nil {
		return time.Time{}, false
	}
	var soonest time.Time
	for _, set := range sets {
		if !set.Enabled {
			continue
		}
		next, ok := s.diskSetNext(set)
		if ok && (soonest.IsZero() || next.Before(soonest)) {
			soonest = next
		}
	}
	if soonest.IsZero() {
		return time.Time{}, false
	}
	if soonest.Before(now) {
		return now, true
	}
	return soonest, true
}

// diskSetNext is the first time the set's schedule comes round after its
// last run, or after it was created when it never ran.
func (s *Service) diskSetNext(set store.DiskSet) (time.Time, bool) {
	cad, err := schedule.ParseCadence(set.Schedule)
	if err != nil || !cad.Enabled {
		return time.Time{}, false
	}
	sched, err := cron.ParseStandard(cad.Spec)
	if err != nil {
		return time.Time{}, false
	}
	last := time.Unix(set.CreatedAt, 0)
	if run, err := s.store.LastRunOfKind(set.ID, diskRunKind); err == nil && run != nil {
		last = time.Unix(run.StartedAt, 0)
	}
	if cad.IntervalDays > 1 {
		last = last.AddDate(0, 0, cad.IntervalDays-1)
	}
	return sched.Next(last), true
}

func (s *Service) diskSetDue(set store.DiskSet, now time.Time) bool {
	next, ok := s.diskSetNext(set)
	return ok && !next.After(now)
}

// resticDiskRepo is diskimage.Repo over the restic engine.
type resticDiskRepo struct {
	engine ResticEngine
	repo   string
	mode   restic.Mode
	svc    *Service
}

// diskEngine is the part of the engine the image core needs beyond the rest.
type diskEngine interface {
	BackupDirFrom(ctx context.Context, repo, dir, parent string, tags []string, m restic.Mode) (restic.Summary, error)
	LsTreeTimes(ctx context.Context, repo, snapshotID, dirPath string, m restic.Mode) ([]restic.NodeTime, error)
}

var _ diskimage.Repo = (*resticDiskRepo)(nil)

func (r *resticDiskRepo) Snapshots(ctx context.Context, tag string) ([]diskimage.Snapshot, error) {
	snaps, err := r.engine.Snapshots(ctx, r.repo, r.mode)
	if err != nil {
		return nil, err
	}
	var out []diskimage.Snapshot
	for _, sn := range snaps {
		if slices.Contains(sn.Tags, tag) {
			out = append(out, diskimage.Snapshot{ID: sn.ID, Time: parseSnapshotTime(sn.Time), Tags: sn.Tags})
		}
	}
	return out, nil
}

func (r *resticDiskRepo) Files(ctx context.Context, snapshotID, dir string) ([]backup.BlockNode, error) {
	eng, ok := engineAs[diskEngine](r.engine)
	if !ok {
		return nil, errors.New("this restic engine cannot list a snapshot's tree")
	}
	nodes, err := eng.LsTreeTimes(ctx, r.repo, snapshotID, dir, r.mode)
	if err != nil {
		return nil, err
	}
	prefix := strings.TrimSuffix(dir, "/") + "/"
	var out []backup.BlockNode
	for _, n := range nodes {
		if rel, ok := strings.CutPrefix(n.Path, prefix); ok && n.Type == "file" {
			out = append(out, backup.BlockNode{Name: path.Clean(rel), Size: n.Size, Mtime: n.Mtime})
		}
	}
	return out, nil
}

func (r *resticDiskRepo) Dump(ctx context.Context, snapshotID, p string, w io.Writer) error {
	return r.engine.DumpRaw(ctx, r.repo, snapshotID, p, w, r.mode)
}

// RestoreFolder writes the folder rel below root of a snapshot into target,
// keeping its path below root. An empty rel is all of root.
func (r *resticDiskRepo) RestoreFolder(ctx context.Context, snapshotID, root, rel, target string) error {
	top := strings.Trim(root, "/") == ""
	switch {
	case rel == "" && top:
		return r.engine.RestoreAll(ctx, r.repo, snapshotID, target, r.mode)
	case rel == "":
		return r.engine.RestoreSubtreeTo(ctx, r.repo, snapshotID, root, target, r.mode)
	case top:
		return r.engine.RestoreInclude(ctx, r.repo, snapshotID, "/"+restic.EscapeGlob(rel), target, r.mode)
	}
	return r.engine.RestoreSubtreeInclude(ctx, r.repo, snapshotID, root, "/"+restic.EscapeGlob(rel), target, r.mode)
}

func (r *resticDiskRepo) Backup(ctx context.Context, dir, parent string, tags []string) (backup.BlockBackup, error) {
	eng, ok := engineAs[diskEngine](r.engine)
	if !ok {
		return backup.BlockBackup{}, errors.New("this restic engine cannot back up on top of a parent")
	}
	var sum restic.Summary
	err := r.svc.retryAfterUnlock(ctx, r.repo, r.mode, func() (err error) {
		sum, err = eng.BackupDirFrom(ctx, r.repo, dir, parent, tags, r.mode)
		return err
	})
	if err != nil {
		return backup.BlockBackup{}, err
	}
	return backup.BlockBackup{Summary: backupSummaryFrom(sum), New: sum.FilesNew, Changed: sum.FilesChanged, Unmodified: sum.FilesUnmodified}, nil
}

func (r *resticDiskRepo) Forget(ctx context.Context, ids []string) error {
	return r.svc.retryAfterUnlock(ctx, r.repo, r.mode, func() error { return r.engine.Forget(ctx, r.repo, ids, false, r.mode) })
}
