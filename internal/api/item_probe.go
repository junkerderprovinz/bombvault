package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/errcode"
	"github.com/junkerderprovinz/bombvault/internal/hostfs"
	"github.com/junkerderprovinz/bombvault/internal/notify"
	"github.com/junkerderprovinz/bombvault/internal/paths"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// The restore probe reads back a sample of one snapshot, small enough to run
// after a backup without anyone waiting on it.
const (
	probeMaxFiles = 100
	probeMaxBytes = 256 << 20
	// probeDumpBytes is how much of the largest file is streamed back when it
	// is too big for the sample, as a VM disk image always is.
	probeDumpBytes = 64 << 20
	probeTimeout   = 30 * time.Minute
)

// probeLockPoll is how often a queued probe asks for its domain again.
var probeLockPoll = 15 * time.Second

// errProbeSnapshotElsewhere is a backup the item's repository does not hold
// because its own folder moved without the backups made before. The next backup
// lands where the probe reads.
var errProbeSnapshotElsewhere = errors.New("the newest backup of this item stayed in its old own folder, so the restore can be checked after the next backup")

// errProbeSnapshotGone is a backup the item's repository no longer holds though
// nothing moved: a keep rule forgets the first backup of a day once a second one
// lands, even while its probe still waits for the domain.
var errProbeSnapshotGone = errors.New("the newest backup recorded for this item has been pruned or deleted since, so the restore can be checked after the next backup")

// errProbeGaveWay is a probe stopped because somebody asked for its domain.
var errProbeGaveWay = errors.New("the restore probe gave way to an action on its section")

// probeItem is the item a probe reads: its target id, its domain and the key
// its repository is looked up by (a container or VM name, a folder set or
// dataset id, nothing for flash and config).
type probeItem struct {
	targetID string
	domain   string
	key      string
	name     string
}

// resolveProbeItem finds which domain a target id belongs to.
func (s *Service) resolveProbeItem(targetID string) (probeItem, error) {
	switch targetID {
	case store.FlashTargetID:
		return probeItem{targetID: targetID, domain: "flash", name: "Unraid flash"}, nil
	case store.ConfigTargetID:
		return probeItem{targetID: targetID, domain: "config", name: "App configuration"}, nil
	}
	if tg, err := s.store.GetTargetByID(targetID); err == nil {
		return probeItem{targetID: targetID, domain: "containers", key: tg.ContainerName, name: tg.ContainerName}, nil
	}
	if vm, err := s.store.GetVMTargetByID(targetID); err == nil {
		return probeItem{targetID: targetID, domain: "vms", key: vm.Name, name: vm.Name}, nil
	}
	if set, err := s.store.GetFileSet(targetID); err == nil {
		return probeItem{targetID: targetID, domain: "files", key: set.ID, name: set.Name}, nil
	}
	if d, err := s.store.GetZFSDataset(targetID); err == nil {
		return probeItem{targetID: targetID, domain: zfsDomain, key: d.ID, name: d.Dataset}, nil
	}
	return probeItem{}, fmt.Errorf("no item with id %q", targetID)
}

// itemPrimaryRepo is the primary repository an item's backups are written to.
func (s *Service) itemPrimaryRepo(settings store.Settings, it probeItem) (string, error) {
	switch it.domain {
	case "containers":
		return s.containerRepoForName(settings, it.key, "local")
	case "vms":
		return s.vmRepoForName(settings, it.key, "local")
	case "files":
		set, err := s.store.GetFileSet(it.key)
		if err != nil {
			return "", err
		}
		return s.fileSetRepoFor(settings, set, "local")
	case zfsDomain:
		d, err := s.store.GetZFSDataset(it.key)
		if err != nil {
			return "", err
		}
		return s.zfsDatasetRepoFor(settings, d, "local")
	}
	return s.repoFor(settings, it.domain, "local")
}

// EnableFirstProbes turns on the restore probe after an item's first backup.
// main calls it; a Service built for a test leaves it off, so no test backup
// starts a probe behind the test's back.
func (s *Service) EnableFirstProbes() { s.firstProbes.Store(true) }

// queueFirstProbe asks for the probe that follows an item's first backup. It
// returns at once; one worker takes the queue in order once the domain is free.
func (s *Service) queueFirstProbe(targetID string) {
	if !s.firstProbes.Load() {
		return
	}
	s.probeMu.Lock()
	defer s.probeMu.Unlock()
	if slices.Contains(s.probeQueue, targetID) {
		return
	}
	s.probeQueue = append(s.probeQueue, targetID)
	if s.probeWorking {
		return
	}
	s.probeWorking = true
	go s.drainProbeQueue()
}

func (s *Service) drainProbeQueue() {
	defer s.recoverOperation("restore probe", nil, nil)
	for {
		s.probeMu.Lock()
		if len(s.probeQueue) == 0 {
			s.probeWorking = false
			s.probeMu.Unlock()
			return
		}
		targetID := s.probeQueue[0]
		s.probeQueue = s.probeQueue[1:]
		s.probeMu.Unlock()
		s.firstProbe(context.Background(), targetID)
	}
}

// firstProbe runs the probe after an item's first backup, and nothing when the
// item already has one or was first backed up before probes existed. A probe
// that never got its turn leaves no row, so the next backup asks again.
func (s *Service) firstProbe(ctx context.Context, targetID string) {
	due, run, err := s.firstProbeDue(targetID)
	if err != nil {
		log.Printf("api: restore probe %s: %v", targetID, err) //nolint:gosec // G706: targetID is a stored id
		return
	}
	if !due {
		return
	}
	it, err := s.resolveProbeItem(targetID)
	if err != nil {
		log.Printf("api: restore probe: %v", err)
		return
	}
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	unlock, ok := s.waitProbeLock(it.domain, func() { stop(errProbeGaveWay) })
	if !ok {
		log.Printf("api: restore probe of %q skipped: %s stayed busy", it.name, it.domain) //nolint:gosec // G706: %q-quoted
		return
	}
	rec, err := s.probeAndRecord(ctx, it, run, "first")
	unlock()
	switch {
	case errors.Is(err, errNothingToDrill):
		return
	case errors.Is(err, errProbeGaveWay):
		log.Printf("api: restore probe of %q gave way to an action on %s and runs again after it", it.name, it.domain) //nolint:gosec // G706: %q-quoted
		s.queueFirstProbe(targetID)
		return
	case errors.Is(err, errProbeSnapshotElsewhere):
		log.Printf("api: restore probe of %q waits for the next backup: its first one stayed in the old own folder", it.name) //nolint:gosec // G706: %q-quoted
		return
	case errors.Is(err, errProbeSnapshotGone):
		log.Printf("api: restore probe of %q waits for the next backup: the one it was to read has been pruned or deleted since", it.name) //nolint:gosec // G706: %q-quoted
		return
	}
	if !rec.OK {
		s.notifyProbeFailure(ctx, it, rec.Detail)
	}
}

// firstProbeDue reports whether an item is owed its first-backup probe, and
// the run of that backup.
func (s *Service) firstProbeDue(targetID string) (bool, store.Run, error) {
	if _, found, err := s.store.LatestItemProbe(targetID); err != nil || found {
		return false, store.Run{}, err
	}
	since, err := s.store.FirstProbesSince()
	if err != nil {
		return false, store.Run{}, err
	}
	first, err := s.store.FirstSuccessfulBackupAt(targetID)
	if err != nil || first == 0 || first < since {
		return false, store.Run{}, err
	}
	run, err := s.store.LastSuccessfulBackup(targetID)
	if err != nil || run == nil || run.SnapshotID == "" {
		return false, store.Run{}, err
	}
	return true, *run, nil
}

// OpenScheduledRun marks a scheduled multi-item run of domain as open until
// the returned func is called. The scheduler brackets each such run with it.
func (s *Service) OpenScheduledRun(domain string) func() {
	s.runsOpenMu.Lock()
	defer s.runsOpenMu.Unlock()
	if s.runsOpen == nil {
		s.runsOpen = map[string]int{}
	}
	s.runsOpen[domain]++
	return func() {
		s.runsOpenMu.Lock()
		defer s.runsOpenMu.Unlock()
		s.runsOpen[domain]--
	}
}

func (s *Service) scheduledRunOpen(domain string) bool {
	s.runsOpenMu.Lock()
	defer s.runsOpenMu.Unlock()
	return s.runsOpen[domain] > 0
}

// waitProbeLock takes the domain once nothing else wants it: a batch, a
// Backup Everything pass or a scheduled run of the domain keeps going first,
// since a probe between two of its items would hold the next one up. The probe
// holds the domain as a follow-up, which stop ends when somebody asks for the
// domain.
func (s *Service) waitProbeLock(domain string, stop func()) (func(), bool) {
	return s.waitFollowUpLock(context.Background(), domain, "verify", probeLockPoll, stop)
}

// waitFollowUpLock is waitProbeLock for any follow-up, labelled reason, asking
// every poll. It stops waiting when ctx ends.
func (s *Service) waitFollowUpLock(ctx context.Context, domain, reason string, poll time.Duration, stop func()) (func(), bool) {
	deadline := time.Now().Add(drillLockWait)
	for {
		if !s.batchActive.Load() && !s.everythingActive.Load() && !s.scheduledRunOpen(domain) {
			if unlock, ok := s.tryLockFollowUp(domain, reason, stop); ok {
				return unlock, true
			}
		}
		if time.Now().After(deadline) {
			return nil, false
		}
		select {
		case <-ctx.Done():
			return nil, false
		case <-time.After(poll):
		}
	}
}

// ProbeItem runs a restore probe of an item's newest backup now and records
// it. The result is on the screen of whoever asked, so it sends nothing.
func (s *Service) ProbeItem(ctx context.Context, targetID string) (store.ItemProbe, error) {
	it, err := s.resolveProbeItem(targetID)
	if err != nil {
		return store.ItemProbe{}, err
	}
	run, err := s.store.LastSuccessfulBackup(targetID)
	if err != nil {
		return store.ItemProbe{}, err
	}
	if run == nil || run.SnapshotID == "" {
		return store.ItemProbe{}, errors.New("this item has no backup with data to check yet")
	}
	unlock, ok := s.tryLockDomainFor(it.domain, "verify")
	if !ok {
		return store.ItemProbe{}, s.busyErr(it.domain, errDomainBusy)
	}
	defer unlock()
	rec, err := s.probeAndRecord(context.WithoutCancel(ctx), it, *run, "manual")
	switch {
	case errors.Is(err, errNothingToDrill):
		return store.ItemProbe{}, errors.New("this backup holds no files, so there is nothing to check")
	case errors.Is(err, errProbeSnapshotElsewhere), errors.Is(err, errProbeSnapshotGone):
		return store.ItemProbe{}, err
	}
	return rec, nil
}

// probeAndRecord runs one probe of the backup run made, under the caller's
// domain lock, and stores its outcome. A snapshot without files records
// nothing, and neither does a probe that gave way.
func (s *Service) probeAndRecord(ctx context.Context, it probeItem, run store.Run, trigger string) (store.ItemProbe, error) {
	key := "probe:" + it.domain + ":" + it.name
	pctx, startedAt := s.progBegin(ctx, key, "maintenance")
	res, err := s.runItemProbe(pctx, it, run)
	if errors.Is(context.Cause(ctx), errProbeGaveWay) {
		err = errProbeGaveWay
	}
	s.progEnd(key, "maintenance", err == nil, startedAt)
	if errors.Is(err, errNothingToDrill) || errors.Is(err, errProbeSnapshotElsewhere) || errors.Is(err, errProbeSnapshotGone) || errors.Is(err, errProbeGaveWay) {
		return store.ItemProbe{}, err
	}
	rec := store.ItemProbe{
		TargetID: it.targetID, Domain: it.domain, At: time.Now().Unix(),
		OK: err == nil, SnapshotID: run.SnapshotID, Files: res.files, Bytes: res.bytes, Trigger: trigger,
	}
	if err != nil {
		rec.Detail = truncateDetail(scrubError(err))
	}
	if aErr := s.store.AddItemProbe(rec); aErr != nil {
		return rec, fmt.Errorf("record probe: %w", aErr)
	}
	return rec, nil
}

func truncateDetail(s string) string {
	if len(s) > 200 {
		return s[:200]
	}
	return s
}

type probeResult struct {
	files int
	bytes int64
}

// runItemProbe restores a sample of the snapshot run made into a sandbox with
// restic's own read-back check, compares every restored size with the
// listing, and streams the start of the largest file when it was too big for
// the sample.
func (s *Service) runItemProbe(ctx context.Context, it probeItem, run store.Run) (probeResult, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	settings, err := s.store.GetSettings()
	if err != nil {
		return probeResult{}, fmt.Errorf("read settings: %w", err)
	}
	repo, err := s.itemPrimaryRepo(settings, it)
	if err != nil {
		return probeResult{}, err
	}
	mode := s.primaryModeFor(settings, it.domain, repo)
	// An interrupted run's lock would stop the restore below outright. A remote
	// repository is unlocked only when a lock is in the way, since every call
	// to it is billed.
	if !restic.IsRemoteRepo(repo) {
		s.unlockStale(ctx, repo, mode)
	}
	snapshotID, err := s.probeSnapshot(ctx, it, repo, mode, run)
	if err != nil {
		return probeResult{}, err
	}
	sampler := newProbeSampler(rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 0))) //nolint:gosec // G404: picks which files to read back, nothing secret
	layout := blockLayout{}
	if err := s.retryAfterUnlock(ctx, repo, mode, func() error {
		return s.engine.LsStream(ctx, repo, snapshotID, mode, func(e restic.FileEntry) {
			sampler.add(e)
			if it.domain == "vms" {
				layout.add(e)
			}
		})
	}); err != nil {
		if s.snapshotNotIn(ctx, repo, mode, snapshotID) {
			return probeResult{}, s.missingSnapshotErr(it, run)
		}
		return probeResult{}, fmt.Errorf("list the backup: %w", err)
	}
	// A changed-block snapshot is a set of segments per disk. The sample reads
	// some of them back; a missing or short one would only show when the disk
	// is put back together, so the listing is held against the manifest too.
	if layout.manifest {
		m, err := (&vmBlockRestic{engine: s.engine, mode: mode}).Manifest(ctx, repo, snapshotID)
		if err != nil {
			return probeResult{}, fmt.Errorf("read the disk list: %w", err)
		}
		for _, d := range m.Disks {
			if err := backup.CheckBlocksLayout(d, layout.segments["/"+d.Dev]); err != nil {
				return probeResult{}, err
			}
		}
	}
	files, bytes, big := sampler.pick()
	if len(files) == 0 && big == nil {
		return probeResult{}, errNothingToDrill
	}

	sandbox, cleanup, err := s.newDrillSandbox(settings, "bombvault-probe")
	if err != nil {
		return probeResult{}, err
	}
	defer cleanup()

	if len(files) > 0 {
		includes := make([]string, len(files))
		for i, f := range files {
			includes[i] = f.Path
		}
		if err := s.engine.RestoreVerify(ctx, repo, snapshotID, includes, sandbox, mode); err != nil && !errors.Is(err, restic.ErrRestoreMetadataOnly) {
			return probeResult{}, fmt.Errorf("restore the sample: %w", err)
		}
		for _, f := range files {
			info, sErr := os.Stat(filepath.Join(sandbox, filepath.FromSlash(f.Path))) //nolint:gosec // G703: sandbox is resolved under the host mount root, the path came from restic's listing of that snapshot
			if sErr != nil {
				return probeResult{}, fmt.Errorf("%s was not restored", f.Path)
			}
			if info.Size() != f.Size {
				return probeResult{}, fmt.Errorf("%s came back with %d bytes, the backup has %d", f.Path, info.Size(), f.Size)
			}
		}
	}
	res := probeResult{files: len(files), bytes: bytes}
	if big != nil {
		n, err := s.dumpHead(ctx, repo, snapshotID, big.Path, mode)
		if err != nil {
			return res, fmt.Errorf("read back %s: %w", big.Path, err)
		}
		res.files++
		res.bytes += n
	}
	return res, nil
}

// probeSnapshot is the id the probe reads the snapshot of run under in repo:
// its own, or that of the copy a move of the own folder brought along. A
// repository that may have lost the snapshot since is listed first, so restic
// is not sent after a backup that stayed in the old own folder.
func (s *Service) probeSnapshot(ctx context.Context, it probeItem, repo string, mode restic.Mode, run store.Run) (string, error) {
	if !s.snapshotMayBeGone(it, repo, run) {
		return run.SnapshotID, nil
	}
	snaps, err := s.listRepo(ctx, repo, mode)
	if err != nil {
		// The listing that follows says what is wrong with the repository.
		return run.SnapshotID, nil
	}
	if id, ok := heldAs(snaps, run.SnapshotID); ok {
		return id, nil
	}
	return "", s.missingSnapshotErr(it, run)
}

// missingSnapshotErr says why repo lacks the snapshot of run: it stayed behind
// when the item's place changed, or it is gone.
func (s *Service) missingSnapshotErr(it probeItem, run store.Run) error {
	if changed, err := s.store.PlaceChangedSince(it.domain, it.targetID, run.StartedAt); err == nil && changed {
		return errProbeSnapshotElsewhere
	}
	return errProbeSnapshotGone
}

// snapshotMayBeGone reports whether repo may not hold the snapshot of run. A
// folder on this host answers from its snapshot files. A remote one is asked
// only when the item's place changed since the run started, since every call
// to it is billed.
func (s *Service) snapshotMayBeGone(it probeItem, repo string, run store.Run) bool {
	if names, err := snapshotFileNames(repo); err == nil {
		return !slices.ContainsFunc(strings.Split(names, "\n"), func(name string) bool {
			return strings.HasPrefix(name, run.SnapshotID)
		})
	}
	changed, err := s.store.PlaceChangedSince(it.domain, it.targetID, run.StartedAt)
	return err != nil || changed
}

// heldAs finds the snapshot id, whole or short, in snaps, or the copy of it
// restic copy made, and returns the id it is listed under.
func heldAs(snaps []restic.Snapshot, id string) (string, bool) {
	for _, sn := range snaps {
		if strings.HasPrefix(sn.ID, id) || (sn.Original != "" && strings.HasPrefix(sn.Original, id)) {
			return sn.ID, true
		}
	}
	return "", false
}

// snapshotNotIn reports whether repo answers its listing without the snapshot.
// A listing that fails says nothing either way.
func (s *Service) snapshotNotIn(ctx context.Context, repo string, mode restic.Mode, snapshotID string) bool {
	snaps, err := s.listRepo(ctx, repo, mode)
	return err == nil && !listsSnapshot(snaps, snapshotID)
}

// listsSnapshot reports whether snaps holds the snapshot id, whole or short.
func listsSnapshot(snaps []restic.Snapshot, id string) bool {
	return slices.ContainsFunc(snaps, func(sn restic.Snapshot) bool { return strings.HasPrefix(sn.ID, id) })
}

// errHeadRead stops a dump once enough of the file came back.
var errHeadRead = errors.New("probe read enough")

type headWriter struct {
	n, limit int64
}

func (w *headWriter) Write(p []byte) (int, error) {
	take := min(int64(len(p)), w.limit-w.n)
	w.n += take
	if w.n >= w.limit {
		return int(take), errHeadRead
	}
	return len(p), nil
}

// dumpHead streams the first probeDumpBytes of one file out of the snapshot.
// Every block restic hands over has passed its hash check, so reading it is
// the proof; the rest of the file is left alone. restic dies on the closed
// pipe before it can remove a lock, so the read takes none.
func (s *Service) dumpHead(ctx context.Context, repo, snapshotID, file string, mode restic.Mode) (int64, error) {
	dctx, cancel := context.WithCancel(ctx)
	defer cancel()
	mode.NoLock = true
	w := &headWriter{limit: probeDumpBytes}
	err := s.engine.DumpRaw(dctx, repo, snapshotID, file, w, mode)
	if w.n >= w.limit {
		// restic fails on the pipe the writer closed, which is how this
		// dump is meant to end.
		return w.n, nil
	}
	return w.n, err
}

// blockLayout collects the segment files of a changed-block VM snapshot by
// disk folder, and whether the snapshot carries the manifest that names them.
type blockLayout struct {
	manifest bool
	segments map[string]map[string]int64
}

func (l *blockLayout) add(e restic.FileEntry) {
	if e.Type != "file" {
		return
	}
	if e.Path == "/"+backup.BlocksManifestName {
		l.manifest = true
		return
	}
	dir := path.Dir(e.Path)
	if path.Dir(dir) != "/" {
		return
	}
	if l.segments == nil {
		l.segments = map[string]map[string]int64{}
	}
	if l.segments[dir] == nil {
		l.segments[dir] = map[string]int64{}
	}
	l.segments[dir][path.Base(e.Path)] = e.Size
}

// probeSampler draws the probe sample while restic lists the snapshot, so a
// listing of a million files is never held in memory.
type probeSampler struct {
	rng  *rand.Rand
	seen int
	pool []restic.FileEntry
	big  *restic.FileEntry
}

func newProbeSampler(rng *rand.Rand) *probeSampler {
	return &probeSampler{rng: rng}
}

func (p *probeSampler) add(e restic.FileEntry) {
	if e.Type != "file" {
		return
	}
	if e.Size > probeMaxBytes {
		if p.big == nil || e.Size > p.big.Size {
			big := e
			p.big = &big
		}
		return
	}
	// restic reads each include as a pattern, so a name with a glob character
	// could match something else or nothing.
	if strings.ContainsAny(e.Path, `*?[]\`) {
		return
	}
	p.seen++
	if len(p.pool) < probeMaxFiles {
		p.pool = append(p.pool, e)
		return
	}
	if j := p.rng.IntN(p.seen); j < probeMaxFiles {
		p.pool[j] = e
	}
}

// pick keeps the smallest files of the pool that fit the byte budget, and the
// largest file that was too big for it.
func (p *probeSampler) pick() ([]restic.FileEntry, int64, *restic.FileEntry) {
	pool := slices.Clone(p.pool)
	slices.SortFunc(pool, func(a, b restic.FileEntry) int {
		if a.Size != b.Size {
			if a.Size < b.Size {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Path, b.Path)
	})
	var out []restic.FileEntry
	var total int64
	for _, e := range pool {
		if total+e.Size > probeMaxBytes {
			break
		}
		total += e.Size
		out = append(out, e)
	}
	return out, total, p.big
}

// newDrillSandbox creates an empty directory under the restore folder and
// marks it as ours before anything is written into it. cleanup removes it only
// while the marker is there.
func (s *Service) newDrillSandbox(settings store.Settings, prefix string) (string, func(), error) {
	sub := path.Join(settings.RestoreFolder, fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano()))
	sandbox, err := paths.ResolveForWrite(s.cfg.HostMountRoot, sub)
	if err != nil {
		return "", nil, s.folderRefusal(settings.RestoreFolder, err, "invalid restore folder: must be a relative subpath under the host mount")
	}
	if err := s.guardDrillFolder(sandbox); err != nil {
		return "", nil, err
	}
	sandbox = hostfs.Native(sandbox)
	if err := paths.EnsureDir(filepath.Dir(sandbox)); err != nil {
		return "", nil, fmt.Errorf("create sandbox parent: %w", err)
	}
	// Mkdir rather than MkdirAll: it fails on a directory that is already
	// there, so a sandbox is always one this call created.
	if err := os.Mkdir(sandbox, 0o700); err != nil { //nolint:gosec // G703: sandbox is resolved strictly under the host mount root by paths.Resolve
		return "", nil, fmt.Errorf("create sandbox: %w", err)
	}
	if err := os.WriteFile(filepath.Join(sandbox, drillMarkerName), sandboxMarker(s.instanceID()), 0o600); err != nil { //nolint:gosec // G703: sandbox is resolved strictly under the host mount root by paths.Resolve
		if rmErr := os.Remove(sandbox); rmErr != nil { //nolint:gosec // G703: sandbox is resolved strictly under the host mount root and was just created empty
			log.Printf("api: sandbox: could not remove %s after the marker write failed: %v", sandbox, rmErr)
		}
		return "", nil, fmt.Errorf("write sandbox marker: %w", err)
	}
	cleanup := func() {
		if cErr := cleanupDrillSandbox(sandbox); cErr != nil {
			log.Printf("api: sandbox cleanup: %v", cErr)
		}
	}
	return sandbox, cleanup, nil
}

// notifyProbeFailure reports a failed first-backup probe the way a failed
// restore check is reported.
func (s *Service) notifyProbeFailure(ctx context.Context, it probeItem, detail string) {
	c, err := s.NotifyConfig()
	if err != nil || !c.Active() {
		return
	}
	msg := fmt.Sprintf("The restore check after the first backup of %s failed, so this backup may not be restorable: %s", it.name, errcode.Explain(detail))
	notify.Send(ctx, c, it.domain, notify.Event{Title: "BombVault: restore check failed", Message: msg})
}
