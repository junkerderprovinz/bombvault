package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
	"github.com/junkerderprovinz/bombvault/internal/hostfs"
	"github.com/junkerderprovinz/bombvault/internal/paths"
	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// androidHost is what the app backups of a phone keep in memory: the seams
// tests replace and the one run that goes at a time.
type androidHost struct {
	mu     sync.Mutex
	runner androidapps.Runner
	exists func(string) bool
	open   func(ctx context.Context, repoID string) (androidapps.Repo, error)
	job    androidJob
	// cleanup is the clean-up that deletes chosen backups.
	cleanup androidCleanup
	// check reads part of the backups to see whether they are whole.
	check androidCheck
	// move is the move from an old phone.
	move androidMove
	// profiles is what was last written beside the backups, by repository.
	profiles map[string][]byte
	// cancel ends the run that goes now after the app it is on.
	cancel context.CancelFunc
	// wifiStores replaces where the saved Wi-Fi networks are read from.
	wifiStores []string
	// ssaidFile replaces the system's file of per-app device IDs.
	ssaidFile string
	// restartDelay is how long a run that restored device IDs waits for the
	// page to show it has ended before the phone restarts.
	restartDelay time.Duration
	// restored are the engines whose device IDs wait for the restart.
	restored []*androidapps.Engine
	// restarting is whether that restart is on its way.
	restarting bool
}

// androidRestartDelay is how long the page has to show the end of a run that
// restored device IDs before the phone restarts.
const androidRestartDelay = 3 * time.Second

// androidJob is the run the Apps page shows progress of. Errors keeps what
// went wrong per app, the run goes on with the next one.
type androidJob struct {
	Running  bool     `json:"running"`
	Kind     string   `json:"kind,omitempty"`
	Template string   `json:"template,omitempty"`
	Total    int      `json:"total"`
	Done     int      `json:"done"`
	Current  string   `json:"current,omitempty"`
	Fresh    int      `json:"fresh"`
	Errors   []string `json:"errors"`
	// Failures are Errors with their codes, for the phone app to word.
	Failures []androidFailure `json:"failures,omitempty"`
	// Notes are what a run left out without failing, such as a permission the
	// installed app does not declare.
	Notes []string `json:"notes"`
	// Cancelled says the run was stopped before it got through every app.
	Cancelled bool  `json:"cancelled,omitempty"`
	EndedAt   int64 `json:"endedAt,omitempty"`
	// Installs counts the apps whose APKs wait for the Android app to install them.
	Installs int `json:"installs"`
}

// SetAndroidRunner replaces the commands the engine runs, for tests.
func (s *Service) SetAndroidRunner(r androidapps.Runner) {
	s.android.mu.Lock()
	s.android.runner = r
	s.android.mu.Unlock()
}

// SetAndroidRepoOpener replaces how a repository is opened, for tests.
func (s *Service) SetAndroidRepoOpener(open func(ctx context.Context, repoID string) (androidapps.Repo, error)) {
	s.android.mu.Lock()
	s.android.open = open
	s.android.mu.Unlock()
}

// SetAndroidWifiStores replaces where the saved Wi-Fi networks are read from,
// for tests.
func (s *Service) SetAndroidWifiStores(paths []string) {
	s.android.mu.Lock()
	s.android.wifiStores = paths
	s.android.mu.Unlock()
}

// SetAndroidSSAIDFile replaces the system's file of per-app device IDs and
// the wait before the restart, for tests.
func (s *Service) SetAndroidSSAIDFile(path string, delay time.Duration) {
	s.android.mu.Lock()
	s.android.ssaidFile = path
	s.android.restartDelay = delay
	s.android.mu.Unlock()
}

// SetAndroidFileCheck replaces how the engine asks whether a path is there,
// for tests.
func (s *Service) SetAndroidFileCheck(exists func(string) bool) {
	s.android.mu.Lock()
	s.android.exists = exists
	s.android.mu.Unlock()
}

func (s *Service) onAndroid() bool { return s.platformFn().Kind() == platform.KindAndroid }

// androidRoot is whether the engine is root, which data backups need.
func (s *Service) androidRoot() bool { return s.cfg.AndroidRoot }

// androidShizuku is whether the Android app said recently that Shizuku is
// running and allowed it, which lets a phone without root grant permissions.
func (s *Service) androidShizuku() bool {
	st := s.androidDeviceState()
	return st != nil && st.Shizuku && st.Fresh(time.Now())
}

// androidStorageAccess is whether the shared storage can be read. Without
// the storage permission the folder lists empty or not at all.
func (s *Service) androidStorageAccess() bool {
	entries, err := os.ReadDir(s.cfg.AndroidStorage)
	return err == nil && len(entries) > 0
}

func (s *Service) androidJobNow() androidJob {
	s.android.mu.Lock()
	defer s.android.mu.Unlock()
	j := s.android.job
	j.Errors = slices.Clone(j.Errors)
	if j.Errors == nil {
		j.Errors = []string{}
	}
	j.Failures = slices.Clone(j.Failures)
	j.Notes = slices.Clone(j.Notes)
	if j.Notes == nil {
		j.Notes = []string{}
	}
	return j
}

// resticAppRepo is the repository an app backup writes to, over the restic
// engine.
type resticAppRepo struct {
	engine ResticEngine
	repo   string
	mode   restic.Mode

	once  sync.Once
	snaps []restic.Snapshot
	err   error
}

func (r *resticAppRepo) Backup(ctx context.Context, paths, tags, excludes []string) (androidapps.Result, error) {
	sum, err := r.engine.Backup(ctx, r.repo, paths, tags, r.mode, excludes...)
	if err != nil {
		return androidapps.Result{}, err
	}
	res := androidapps.Result{SnapshotID: sum.SnapshotID, Bytes: sum.TotalBytesProcessed}
	if m := backupSummaryFrom(sum); m.Measured {
		res.Files = &androidapps.FileCounts{Total: m.SourceFiles, New: m.FilesNew, Changed: m.FilesChanged}
	}
	return res, nil
}

func (r *resticAppRepo) Latest(ctx context.Context, tags []string) (string, error) {
	r.once.Do(func() { r.snaps, r.err = r.engine.Snapshots(ctx, r.repo, r.mode) })
	if r.err != nil {
		return "", r.err
	}
	var best restic.Snapshot
	var bestAt time.Time
	for _, sn := range r.snaps {
		if !hasAllTags(sn.Tags, tags) {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, sn.Time)
		if err != nil {
			continue
		}
		if best.ID == "" || at.After(bestAt) {
			best, bestAt = sn, at
		}
	}
	return best.ID, nil
}

// SetProtected adds or removes the protected tag. restic writes a tagged
// snapshot anew and keeps the id of the very first one in original, so each
// snapshot is found afterwards by that first id.
func (r *resticAppRepo) SetProtected(ctx context.Context, snapshots []string, on bool) (map[string]string, error) {
	snaps, err := r.engine.Snapshots(ctx, r.repo, r.mode)
	if err != nil {
		return nil, err
	}
	first := map[string]string{}
	for _, id := range snapshots {
		first[id] = id
		for _, sn := range snaps {
			if sameSnapshot(sn.ID, id) {
				first[id] = restic.Identity(sn)
			}
		}
	}
	var add, remove []string
	if on {
		add = []string{restic.ProtectedTag}
	} else {
		remove = []string{restic.ProtectedTag}
	}
	if err := r.engine.Tag(ctx, r.repo, snapshots, add, remove, r.mode); err != nil {
		return nil, err
	}
	if snaps, err = r.engine.Snapshots(ctx, r.repo, r.mode); err != nil {
		return nil, err
	}
	after := map[string]string{}
	for _, id := range snapshots {
		i := slices.IndexFunc(snaps, func(sn restic.Snapshot) bool {
			return sameSnapshot(sn.Original, first[id]) && slices.Contains(sn.Tags, restic.ProtectedTag) == on
		})
		if i < 0 {
			return nil, fmt.Errorf("snapshot %s is not in the repository after the tag change", id)
		}
		after[id] = snaps[i].ID
	}
	return after, nil
}

// sameSnapshot compares ids that may be given in full or as a prefix.
func sameSnapshot(a, b string) bool {
	return a != "" && b != "" && (strings.HasPrefix(a, b) || strings.HasPrefix(b, a))
}

func hasAllTags(have, want []string) bool {
	for _, t := range want {
		if !slices.Contains(have, t) {
			return false
		}
	}
	return true
}

// Restore puts a snapshot back where it came from one backed up path at a
// time, so the own-data guard judges where each path lands and not the root
// that holds BombVault's data folder too.
func (r *resticAppRepo) Restore(ctx context.Context, snapshot, target string) error {
	if target != "/" {
		return r.engine.RestoreAll(ctx, r.repo, snapshot, target, r.mode)
	}
	return r.inPlace(ctx, snapshot, r.engine.RestoreInclude)
}

func (r *resticAppRepo) Replace(ctx context.Context, snapshot string) error {
	return r.inPlace(ctx, snapshot, r.engine.RestoreExact)
}

func (r *resticAppRepo) Drop(ctx context.Context, snapshot string) error {
	return r.engine.Forget(ctx, r.repo, []string{snapshot}, false, r.mode)
}

func (r *resticAppRepo) inPlace(ctx context.Context, snapshot string, restore func(ctx context.Context, repo, snapshotID, includePath, target string, m restic.Mode) error) error {
	r.once.Do(func() { r.snaps, r.err = r.engine.Snapshots(ctx, r.repo, r.mode) })
	if r.err != nil {
		return r.err
	}
	i := slices.IndexFunc(r.snaps, func(sn restic.Snapshot) bool { return sn.ID == snapshot })
	if i < 0 {
		return fmt.Errorf("snapshot %s is not in the repository", snapshot)
	}
	for _, p := range r.snaps[i].Paths {
		if err := restore(ctx, r.repo, snapshot, p, "/", r.mode); err != nil {
			return err
		}
	}
	return nil
}

func (r *resticAppRepo) Extract(ctx context.Context, snapshot, dir string) error {
	r.once.Do(func() { r.snaps, r.err = r.engine.Snapshots(ctx, r.repo, r.mode) })
	if r.err != nil {
		return r.err
	}
	root := snapshotRestoreRoot(r.snaps, snapshot)
	if root == "" {
		return fmt.Errorf("snapshot %s names no folder to restore", snapshot)
	}
	file, err := r.engine.HoldsFile(ctx, r.repo, snapshot, root, r.mode)
	if err != nil {
		return err
	}
	if err := paths.EnsureDirReadable(hostfs.Native(dir)); err != nil {
		return err
	}
	if file {
		dir = path.Join(dir, path.Base(root))
	}
	return r.engine.RestoreSubtreeTo(ctx, r.repo, snapshot, root, hostfs.Native(dir), r.mode)
}

// openAndroidRepo opens the repository of a template: the storage location it
// names, or the one the folders back up to.
func (s *Service) openAndroidRepo(ctx context.Context, repoID string) (androidapps.Repo, error) {
	s.android.mu.Lock()
	open := s.android.open
	s.android.mu.Unlock()
	if open != nil {
		return open(ctx, repoID)
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, err
	}
	repo, err := s.androidRepoPlace(settings, repoID)
	if err != nil {
		return nil, err
	}
	if repoID == "" {
		if err := s.refuseOwnFolderOff(settings, "files"); err != nil {
			return nil, err
		}
	}
	mode := s.primaryModeFor(settings, "files", repo)
	if err := s.EnsureRepo(ctx, repo, mode); err != nil {
		return nil, err
	}
	return &resticAppRepo{engine: s.engine, repo: repo, mode: mode}, nil
}

// androidScratch holds what a backup or restore of apps has on the phone only
// while it runs, such as the messages of a restore in the clear.
func (s *Service) androidScratch() string { return filepath.Join(s.cfg.DataDir, "android", "scratch") }

// SweepAndroidScratch removes what a run left behind that Android ended halfway.
func (s *Service) SweepAndroidScratch() {
	if err := os.RemoveAll(s.androidScratch()); err != nil {
		log.Printf("android: removing what an earlier run left: %v", err)
	}
}

func (s *Service) androidEngine(ctx context.Context, repoID string) (*androidapps.Engine, androidapps.Repo, error) {
	repo, err := s.openAndroidRepo(ctx, repoID)
	if err != nil {
		return nil, nil, err
	}
	s.android.mu.Lock()
	runner, exists, wifiStores, ssaidFile := s.android.runner, s.android.exists, s.android.wifiStores, s.android.ssaidFile
	s.android.mu.Unlock()
	if runner == nil {
		runner = androidapps.ExecRunner{}
	}
	scratch := s.androidScratch()
	if err := os.MkdirAll(scratch, 0o700); err != nil {
		return nil, nil, err
	}
	eng := &androidapps.Engine{Runner: runner, Repo: repo, Storage: s.cfg.AndroidStorage, Scratch: scratch, Exists: exists, WifiStores: wifiStores, SSAIDFile: ssaidFile, APK: s.cfg.AndroidAPK}
	eng.Note = func(line string) {
		s.setAndroidJob(func(j *androidJob) {
			if len(j.Notes) < maxAndroidNotes {
				j.Notes = append(j.Notes, line)
			}
		})
	}
	if s.cfg.AndroidRoot {
		eng.RawStorage = androidapps.RawStorage(s.cfg.AndroidStorage)
	} else {
		eng.InstallDir = androidapps.InstallDir(s.cfg.DataDir)
		eng.RecordsSocket = s.cfg.AndroidRecords
		eng.Shizuku = s.androidShizuku()
		eng.Handed = func() { s.setAndroidJob(func(j *androidJob) { j.Installs++ }) }
	}
	return eng, repo, nil
}

// androidItem is one app of a run, with its parts.
type androidItem struct {
	app    androidapps.App
	parts  []androidapps.Part
	repoID string
	// snaps are the backups a restore puts back, nil for the newest of parts.
	snaps map[androidapps.Part]string
}

// androidRun is one batch of app and folder backups, or of app restores.
type androidRun struct {
	kind     string
	template string
	// plan is the name of the template whose time started the run, empty for a
	// run a person started.
	plan  string
	items []androidItem
	// folders are the ids of the file sets a backup takes along after the apps.
	folders []string
	// keep is how many backups of each app and folder stay. Zero leaves
	// DefaultKeep to the apps and the keep rule of the settings to the folders.
	keep  int
	fresh int
	// ssaid makes a restore take the device IDs along, which needs root.
	ssaid bool
	// accounts are the records read from the accounts on the phone too.
	accounts []androidapps.Part
	// target is the folder a restore writes to instead of into the apps.
	target string
}

// startAndroidRun begins a run in the background. Only one runs at a time.
func (s *Service) startAndroidRun(run androidRun) error {
	ctx, err := s.claimAndroidRun(run)
	if err != nil {
		return err
	}
	go s.runAndroid(ctx, run)
	return nil
}

// claimAndroidRun marks run as the one that goes, for runAndroid to carry out
// under the returned context.
func (s *Service) claimAndroidRun(run androidRun) (context.Context, error) {
	needsRoot := func(p androidapps.Part) bool { return run.target == "" && !s.androidTakes(run.kind, p) }
	if slices.ContainsFunc(run.items, func(it androidItem) bool { return slices.ContainsFunc(it.parts, needsRoot) }) {
		return nil, androidapps.ErrNoRoot
	}
	if len(run.items)+len(run.folders) == 0 {
		return nil, errors.New("no app to back up")
	}
	if run.target == "" && slices.ContainsFunc(run.items, func(it androidItem) bool { return it.app.Package == s.cfg.AndroidPackage }) {
		return nil, errors.New("BombVault cannot put itself back while it runs, choose the other apps")
	}
	s.android.mu.Lock()
	if s.android.job.Running {
		s.android.mu.Unlock()
		return nil, errRunGoing
	}
	s.android.job = androidJob{Running: true, Kind: run.kind, Template: run.template, Total: len(run.items) + len(run.folders), Fresh: run.fresh, Errors: []string{}, Notes: []string{}}
	ctx, cancel := context.WithCancel(context.Background())
	s.android.cancel = cancel
	s.android.mu.Unlock()
	return ctx, nil
}

// androidTakes is whether a part can be part of a run on this phone.
func (s *Service) androidTakes(kind string, p androidapps.Part) bool {
	return s.androidRoot() || s.androidWithoutRoot(kind, p)
}

// androidWithoutRoot is whether a part can be part of a run on a phone without
// root: the app itself, the records the Android app hands over, and with
// Shizuku the permissions of a restore.
func (s *Service) androidWithoutRoot(kind string, p androidapps.Part) bool {
	return p == androidapps.PartAPK ||
		slices.Contains(androidapps.RecordParts, p) && s.cfg.AndroidRecords != "" ||
		kind == "restore" && p == androidapps.PartPermissions && s.androidShizuku()
}

// stopAndroidCancel releases the context of a run that has ended.
func (s *Service) stopAndroidCancel() {
	s.android.mu.Lock()
	cancel := s.android.cancel
	s.android.cancel = nil
	s.android.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// CancelAndroidRun stops the run that goes now, which ends after the app it is
// on, or in the middle of a folder. It says whether one was going.
func (s *Service) CancelAndroidRun() bool {
	s.android.mu.Lock()
	cancel := s.android.cancel
	s.android.mu.Unlock()
	if cancel == nil {
		return false
	}
	cancel()
	return true
}

func (s *Service) setAndroidJob(f func(*androidJob)) {
	s.android.mu.Lock()
	f(&s.android.job)
	s.android.mu.Unlock()
}

func (s *Service) runAndroid(ctx context.Context, run androidRun) {
	defer s.stopAndroidCancel()
	// The restart runs last, after the run has been marked as ended and the
	// domain is free, so the page shows the result before the phone goes away.
	var restored []*androidapps.Engine
	defer func() { s.planAndroidRestart(restored) }()
	defer s.setAndroidJob(func(j *androidJob) { j.Running, j.Current, j.EndedAt = false, "", time.Now().Unix() })
	rec := s.noteAndroidRun(run)
	defer func() {
		s.finishAndroidRun(rec)
		if run.kind == "backup" && rec.Failed == 0 && rec.Status != androidRunCancelled {
			s.samples.Go(func() { s.checkAfterBackup(s.placesOf(run)) })
		}
	}()
	if len(run.items) > 0 {
		restored = s.runAndroidItems(ctx, run, &rec)
	}
	if len(run.folders) > 0 {
		s.backupAndroidFolders(ctx, run.folders, run.keep, &rec)
	}
}

// androidPlace is an opened repository of a run, or why it did not open.
type androidPlace struct {
	eng  *androidapps.Engine
	repo androidapps.Repo
	err  error
}

// runAndroidItems goes through the apps of a run and returns the engines that
// restored device IDs, which only hold after a restart.
func (s *Service) runAndroidItems(ctx context.Context, run androidRun, rec *store.AndroidRun) []*androidapps.Engine {
	defer s.lockDomain("files")()
	places := map[string]*androidPlace{}
	for _, it := range run.items {
		if ctx.Err() != nil {
			s.cancelledAndroidRun(rec)
			break
		}
		s.setAndroidJob(func(j *androidJob) { j.Current = cmp.Or(it.app.Label, it.app.Package) })
		place, opened := places[it.repoID]
		if !opened {
			place = &androidPlace{}
			places[it.repoID] = place
			if place.eng, place.repo, place.err = s.androidEngine(ctx, it.repoID); place.err != nil {
				s.failAndroidItem(rec, "", "", place.err)
			} else {
				place.eng.RestoreSSAID = run.ssaid && s.androidRoot()
				place.eng.Accounts = run.accounts
			}
		}
		if place.err != nil {
			s.setAndroidJob(func(j *androidJob) { j.Done++ })
			continue
		}
		var err error
		switch {
		case run.kind != "restore":
			err = s.backupAndroidApp(ctx, *place, it, cmp.Or(run.keep, androidapps.DefaultKeep), rec)
		case run.target != "":
			err = place.eng.ExtractApp(ctx, it.app, it.snaps, run.target)
		case it.snaps != nil:
			err = place.eng.RestoreAppFrom(ctx, it.app, it.snaps)
		default:
			err = place.eng.RestoreApp(ctx, it.app, it.parts)
		}
		if err != nil {
			s.failAndroidItem(rec, androidItemName(it.app), cmp.Or(it.app.Label, it.app.Package), err)
		} else if !androidapps.OfPhone(it.app.Package) {
			rec.Apps++
		}
		s.setAndroidJob(func(j *androidJob) { j.Done++ })
	}
	var restored []*androidapps.Engine
	for _, place := range places {
		if place.err != nil {
			continue
		}
		if run.kind == "restore" {
			if s.writeAndroidSSAID(ctx, place.eng) {
				restored = append(restored, place.eng)
			}
		} else if r, ok := place.repo.(*resticAppRepo); ok {
			s.keepPhoneProfile(ctx, r)
		}
	}
	return restored
}

// writeAndroidSSAID writes the device IDs the restores of a run queued and
// says whether there were any.
func (s *Service) writeAndroidSSAID(ctx context.Context, eng *androidapps.Engine) bool {
	n, err := eng.WriteSSAID(ctx)
	if err != nil {
		s.setAndroidJob(func(j *androidJob) { j.Errors = append(j.Errors, scrubError(err)) })
		return false
	}
	if n > 0 {
		s.setAndroidJob(func(j *androidJob) {
			j.Notes = append(j.Notes, "Device IDs restored, the phone restarts once everything is done")
		})
	}
	return n > 0
}

// planAndroidRestart has the phone restart for the device IDs of restored. One
// that is on its way already takes them along.
func (s *Service) planAndroidRestart(restored []*androidapps.Engine) {
	if len(restored) == 0 {
		return
	}
	s.android.mu.Lock()
	s.android.restored = append(s.android.restored, restored...)
	planned := s.android.restarting
	s.android.restarting = true
	s.android.mu.Unlock()
	if !planned {
		go s.restartWithDeviceIDs()
	}
}

// restartWithDeviceIDs restarts the phone once nothing has run for the restart
// delay, because the restart would cut off whatever goes on.
func (s *Service) restartWithDeviceIDs() {
	s.android.mu.Lock()
	delay := cmp.Or(s.android.restartDelay, androidRestartDelay)
	s.android.mu.Unlock()
	for quiet := time.Duration(0); quiet < delay; quiet += delay / 10 {
		time.Sleep(delay / 10)
		if s.runningJobs() > 0 {
			quiet = 0
		}
	}
	// A restore writes device IDs of its own under this lock.
	defer s.lockDomainFor("files", "restore")()
	s.android.mu.Lock()
	restored := slices.Clone(s.android.restored)
	s.android.mu.Unlock()
	ctx := context.Background()
	for _, eng := range restored {
		if _, err := eng.WriteSSAID(ctx); err != nil {
			log.Printf("android: %v", err)
		}
	}
	if err := restored[0].RestartPhone(ctx); err != nil {
		log.Printf("android: %v", err)
		s.android.mu.Lock()
		s.android.restarting = false
		s.android.mu.Unlock()
	}
}

func (s *Service) backupAndroidApp(ctx context.Context, place androidPlace, it androidItem, keep int, rec *store.AndroidRun) error {
	before, err := s.store.AndroidAppVersions(it.app.Package)
	if err != nil {
		return err
	}
	rep, err := place.eng.BackupApp(ctx, it.app, it.parts)
	now := time.Now().Unix()
	for _, p := range rep.Parts {
		if p.Skipped {
			continue
		}
		row := store.AndroidAppBackup{
			Package: it.app.Package, Part: string(p.Part), Repo: it.repoID, SnapshotID: p.Snapshot, At: now, Bytes: clampToInt64(p.Bytes),
			Label: it.app.Label, VersionName: it.app.VersionName, VersionCode: it.app.VersionCode,
			MinSDK: p.Facts.MinSDK, ABIs: joinABIs(p.Facts.ABIs), Installer: p.Facts.Installer,
		}
		if p.Files != nil {
			row.Files = &p.Files.Total
			had := int64(0)
			if i := slices.IndexFunc(before, func(v store.AndroidAppVersion) bool { return v.Part == row.Part && v.Repo == row.Repo }); i >= 0 && before[i].Files != nil {
				had = *before[i].Files
			}
			countFiles(rec, *p.Files, had)
		}
		rec.Bytes += row.Bytes
		if p.Unread > 0 {
			s.noteMissingAttachments(rec, it.app, p.Unread)
		}
		if rErr := s.store.RecordAndroidAppBackup(row); rErr != nil {
			err = errors.Join(err, rErr)
		}
		s.keepAndroidBackups(ctx, place.repo, it.repoID, it.app.Package, p.Part, keep)
	}
	return err
}

// androidKeepPolicy keeps the newest backups of a part and every protected one.
// It also counts by day, so a schedule that a server makes run all the time
// cannot push out the backups of the days before.
func androidKeepPolicy(keep int) restic.RetentionPolicy {
	return restic.RetentionPolicy{KeepLast: keep, KeepDaily: keep, KeepProtected: true}
}

// keepAndroidBackups forgets the oldest backups of a part beyond keep, sparing
// the protected ones, and drops the versions that are gone. The space comes
// back with the next prune of the repository.
func (s *Service) keepAndroidBackups(ctx context.Context, repo androidapps.Repo, repoID, pkg string, part androidapps.Part, keep int) {
	r, ok := repo.(*resticAppRepo)
	if !ok {
		return
	}
	tag := androidapps.Tags(pkg, part)[1]
	if err := s.forgetWithLockHeal(ctx, r.repo, androidKeepPolicy(keep), r.mode, []string{tag}, false); err != nil {
		log.Printf("android: keeping %d backups of %s: %v", keep, tag, err)
		return
	}
	snaps, err := s.engine.Snapshots(ctx, r.repo, r.mode)
	if err != nil {
		log.Printf("android: listing the backups of %s: %v", tag, err)
		return
	}
	versions, err := s.store.AndroidAppVersions(pkg)
	if err != nil {
		return
	}
	var live []string
	for _, v := range versions {
		if v.Part != string(part) || v.Repo != repoID {
			continue
		}
		if slices.ContainsFunc(snaps, func(sn restic.Snapshot) bool {
			return hasAllTags(sn.Tags, []string{tag}) && sameSnapshot(sn.ID, v.SnapshotID)
		}) {
			live = append(live, v.SnapshotID)
		}
	}
	if err := s.store.KeepAndroidAppVersions(pkg, string(part), repoID, live); err != nil {
		log.Printf("android: dropping the forgotten versions of %s: %v", tag, err)
	}
}

// androidTemplates lists the ready templates and the stored ones.
func (s *Service) androidTemplates() ([]androidapps.Template, error) {
	all := androidapps.ReadyTemplates()
	rows, err := s.store.ListAndroidTemplates()
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		t, err := decodeAndroidTemplate(row)
		if err != nil {
			continue
		}
		all = append(all, t)
	}
	return all, nil
}

// runAndroidTemplate starts what a template does. scheduled is whether its time
// had come, and not a person, that started it.
func (s *Service) runAndroidTemplate(t androidapps.Template, scheduled bool) error {
	plan := ""
	if scheduled {
		plan = t.Name
	}
	start := s.startAndroidBackupPlan
	if t.Task == androidapps.TaskCleanup {
		start = s.startAndroidCleanupPlan
	}
	if err := start(t, plan); err != nil || t.Builtin {
		return err
	}
	t.LastRunAt = time.Now().Unix()
	return s.saveAndroidTemplate(t)
}

// startAndroidBackupPlan backs up what a template covers on the phone now, so an
// app installed since the last run is in it.
func (s *Service) startAndroidBackupPlan(t androidapps.Template, plan string) error {
	run := androidRun{kind: "backup", template: t.Name, plan: plan, keep: t.Keep}
	err := s.addPlannedApps(&run, t)
	ofPhone, rErr := androidapps.ParseRecords(t.Records)
	if rErr != nil {
		return rErr
	}
	if run.accounts, rErr = androidapps.ParseAccounts(t.Accounts); rErr != nil {
		return rErr
	}
	if t.Phone {
		ofPhone = append(ofPhone, androidapps.PartWifi)
	}
	for _, part := range ofPhone {
		if s.androidTakes(run.kind, part) {
			run.items = append(run.items, phoneItem(part, t.Repo))
		} else {
			err = cmp.Or(err, androidapps.ErrNoRoot)
		}
	}
	if t.Folders {
		sets, lErr := s.store.ListFileSets()
		if lErr != nil {
			return lErr
		}
		for _, set := range sets {
			if set.Enabled {
				run.folders = append(run.folders, set.ID)
			}
		}
	}
	// What cannot be backed up does not keep the rest from it.
	if err != nil && len(run.items)+len(run.folders) == 0 {
		return err
	}
	return s.startAndroidRun(run)
}

// addPlannedApps puts the apps of a template into run, or says why there are
// none.
func (s *Service) addPlannedApps(run *androidRun, t androidapps.Template) error {
	if len(t.Parts) == 0 {
		return nil
	}
	apps, err := s.androidApps()
	if err != nil {
		return err
	}
	rows, err := s.store.AndroidAppBackups()
	if err != nil {
		return err
	}
	labels, err := s.store.AndroidLabels()
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, r := range rows {
		have[r.Package] = true
	}
	matched, fresh := t.Pick(apps, labels, time.Now(), have)
	if len(matched) == 0 {
		return errors.New("no installed app fits this template")
	}
	parts := t.Parts
	if !s.androidRoot() {
		parts = slices.DeleteFunc(slices.Clone(parts), func(p androidapps.Part) bool { return p != androidapps.PartAPK })
		if len(parts) == 0 {
			return androidapps.ErrNoRoot
		}
	}
	run.items, run.fresh = itemsOf(matched, parts, t.Repo, t.WithoutPermissions), len(fresh)
	return nil
}

// androidScheduleTick starts the template whose schedule came due.
func (s *Service) androidScheduleTick(now time.Time) {
	if s.androidJobNow().Running {
		return
	}
	all, err := s.androidTemplates()
	if err != nil {
		return
	}
	for _, t := range all {
		if t.Builtin || !t.Due(now) {
			continue
		}
		if t.Conditions.Any() && t.Conditions.Unmet(s.androidDeviceState(), now) != "" {
			continue
		}
		if s.androidPlaceGone(t.Repo) {
			continue
		}
		if err := s.runAndroidTemplate(t, true); err == nil {
			return
		}
	}
}

// androidPlaceGone is whether the place lies on a card or stick that is out of
// the phone. A plan for it stays due until the card is back.
func (s *Service) androidPlaceGone(repoID string) bool {
	settings, err := s.store.GetSettings()
	if err != nil {
		return false
	}
	_, err = s.androidRepoPlace(settings, repoID)
	return errors.Is(err, errCardMissing)
}

// androidDeviceState is what the app last wrote about the phone, nil when it
// wrote nothing or the file cannot be read.
func (s *Service) androidDeviceState() *androidapps.DeviceState {
	st, err := androidapps.LoadDeviceState(s.cfg.DataDir)
	if err != nil {
		return nil
	}
	return st
}

// StartAndroidSchedule runs the schedules of the templates until ctx ends.
func (s *Service) StartAndroidSchedule(ctx context.Context) {
	if !s.onAndroid() {
		return
	}
	go func() {
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-t.C:
				s.androidScheduleTick(now)
			}
		}
	}()
}

var androidIconRe = regexp.MustCompile(`^[A-Za-z0-9._-]+\.png$`)

// androidAppView is an app as the Apps page lists it.
type androidAppView struct {
	Package     string   `json:"package"`
	Label       string   `json:"label"`
	VersionName string   `json:"versionName"`
	VersionCode int64    `json:"versionCode"`
	System      bool     `json:"system"`
	Icon        string   `json:"icon,omitempty"`
	LastBackup  int64    `json:"lastBackup"`
	Bytes       int64    `json:"bytes"`
	Parts       []string `json:"parts"`
	Labels      []string `json:"labels"`
	UpdatedAt   int64    `json:"updatedAt"`
	// BackupVersionCode is the release of the newest installer backup, or 0
	// without one.
	BackupVersionCode int64 `json:"backupVersionCode"`
}

// androidApps lists the apps of the phone without BombVault, which would stop
// itself in the middle of a run.
func (s *Service) androidApps() ([]androidapps.App, error) {
	apps, err := androidapps.Load(s.cfg.DataDir)
	return slices.DeleteFunc(apps, func(a androidapps.App) bool { return a.Package == s.cfg.AndroidPackage }), err
}

func (s *Service) androidAppViews() ([]androidAppView, error) {
	apps, err := s.androidApps()
	if err != nil {
		return nil, err
	}
	rows, err := s.store.AndroidAppBackups()
	if err != nil {
		return nil, err
	}
	labels, err := s.store.AndroidLabels()
	if err != nil {
		return nil, err
	}
	byPkg := map[string][]store.AndroidAppBackup{}
	for _, r := range rows {
		byPkg[r.Package] = append(byPkg[r.Package], r)
	}
	out := make([]androidAppView, 0, len(apps))
	for _, a := range apps {
		v := androidAppView{Package: a.Package, Label: cmp.Or(a.Label, a.Package), VersionName: a.VersionName, VersionCode: a.VersionCode, System: a.System, Parts: []string{}, Labels: append([]string{}, labels[a.Package]...), UpdatedAt: a.UpdatedAt}
		if name := filepath.Base(a.Icon); androidIconRe.MatchString(name) {
			if _, err := os.Stat(filepath.Join(androidapps.IconDir(s.cfg.DataDir), name)); err == nil {
				v.Icon = "/api/android/icons/" + name
			}
		}
		for _, r := range byPkg[a.Package] {
			v.LastBackup = max(v.LastBackup, r.At)
			v.Bytes += r.Bytes
			v.Parts = append(v.Parts, r.Part)
			if r.Part == string(androidapps.PartAPK) {
				v.BackupVersionCode = r.VersionCode
			}
		}
		out = append(out, v)
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Label) < strings.ToLower(out[j].Label) })
	return out, nil
}

// onlyOnAndroid answers a route of the app backups on a host that is no phone.
func (h *Handler) onlyOnAndroid(w http.ResponseWriter) bool {
	if h.svc.onAndroid() {
		return true
	}
	writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "code": codeSectionNotOffered, "error": "only a phone backs up apps"})
	return false
}

// GET /api/android/status
func (h *Handler) handleAndroidStatus(w http.ResponseWriter, _ *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{
		"root": h.svc.androidRoot(), "records": h.svc.androidRoot() || h.svc.cfg.AndroidRecords != "",
		"shizuku": h.svc.androidShizuku(), "storageAccess": h.svc.androidStorageAccess(),
		"storage": h.svc.cfg.AndroidStorage, "shortcuts": platform.AndroidShortcuts(),
		"run": h.svc.androidJobNow(),
	}))
}

// GET /api/android/apps
func (h *Handler) handleAndroidApps(w http.ResponseWriter, _ *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	apps, err := h.svc.androidAppViews()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"apps": apps}))
}

// GET /api/android/icons/{name}
func (h *Handler) handleAndroidIcon(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	name := r.PathValue("name")
	if !androidIconRe.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeFile(w, r, filepath.Join(androidapps.IconDir(h.svc.cfg.DataDir), name))
}

type androidRunRequest struct {
	Packages []string `json:"packages"`
	Parts    []string `json:"parts"`
	Repo     string   `json:"repo"`
	SSAID    bool     `json:"ssaid"`
	// Folders are the ids of the file sets a backup takes along, Wifi the saved
	// networks of the phone and Records its messages, calls, contacts and
	// calendars.
	Folders []string `json:"folders"`
	Wifi    bool     `json:"wifi"`
	Records []string `json:"records"`
	// Accounts names the Records that are read from accounts too.
	Accounts []string `json:"accounts"`
	// WithoutPermissions lists the packages whose permissions stay out.
	WithoutPermissions []string `json:"withoutPermissions"`
	// Versions are the backups a restore puts back instead of the newest ones
	// of Packages.
	Versions []int64 `json:"versions"`
	// Target is the folder below the shared storage that takes the files of
	// Versions instead of the apps.
	Target string `json:"target"`
	// Keep is how many backups of each app and folder stay, zero for none chosen.
	Keep int `json:"keep"`
}

func (h *Handler) androidRunFrom(w http.ResponseWriter, r *http.Request, kind string) {
	if !h.onlyOnAndroid(w) {
		return
	}
	var req androidRunRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if err := androidapps.CheckKeep(req.Keep); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	run := androidRun{kind: kind, keep: req.Keep, ssaid: req.SSAID}
	if kind == "backup" {
		run.folders = req.Folders
		if req.Wifi {
			run.items = append(run.items, phoneItem(androidapps.PartWifi, req.Repo))
		}
		records, err := androidapps.ParseRecords(req.Records)
		if err != nil {
			writeJSON(w, http.StatusOK, failEnvelope(err))
			return
		}
		for _, part := range records {
			run.items = append(run.items, phoneItem(part, req.Repo))
		}
		if run.accounts, err = androidapps.ParseAccounts(req.Accounts); err != nil {
			writeJSON(w, http.StatusOK, failEnvelope(err))
			return
		}
	}
	if kind == "restore" && strings.TrimSpace(req.Target) != "" {
		target, err := h.svc.androidTarget(req)
		if err != nil {
			writeJSON(w, http.StatusOK, failEnvelope(err))
			return
		}
		run.target = target
	}
	if kind == "restore" && len(req.Versions) > 0 {
		items, err := h.svc.itemsOfVersions(req.Versions)
		if err != nil {
			writeJSON(w, http.StatusOK, failEnvelope(err))
			return
		}
		run.items = items
	} else if len(req.Packages) > 0 || len(run.items)+len(run.folders) == 0 {
		parts, err := androidapps.ParseParts(req.Parts)
		if err != nil {
			writeJSON(w, http.StatusOK, failEnvelope(err))
			return
		}
		apps, err := h.svc.androidApps()
		if err != nil {
			writeJSON(w, http.StatusOK, failEnvelope(err))
			return
		}
		picked := slices.DeleteFunc(apps, func(a androidapps.App) bool { return !slices.Contains(req.Packages, a.Package) })
		run.items = append(run.items, itemsOf(picked, parts, req.Repo, req.WithoutPermissions)...)
	}
	if err := h.svc.startAndroidRun(run); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"started": true}))
}

// androidTarget resolves the folder an app restore was pointed at.
func (s *Service) androidTarget(req androidRunRequest) (string, error) {
	if len(req.Versions) == 0 {
		return "", errors.New("choose the backups that go into the folder")
	}
	target, err := paths.ResolveForWrite(s.cfg.HostMountRoot, strings.TrimSpace(req.Target))
	if err != nil {
		return "", s.folderRefusal(req.Target, err, "the folder has to lie in the shared storage of the phone")
	}
	return target, s.guardRestoreFolder(target)
}

// POST /api/android/cancel
func (h *Handler) handleAndroidCancel(w http.ResponseWriter, _ *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"cancelled": h.svc.CancelAndroidRun()}))
}

// POST /api/android/apps/backup
func (h *Handler) handleAndroidBackup(w http.ResponseWriter, r *http.Request) {
	h.androidRunFrom(w, r, "backup")
}

// POST /api/android/apps/restore
func (h *Handler) handleAndroidRestore(w http.ResponseWriter, r *http.Request) {
	h.androidRunFrom(w, r, "restore")
}

// templateView adds what a template covers right now to the template.
type templateView struct {
	androidapps.Template
	Matches int `json:"matches"`
	New     int `json:"new"`
	// NextRunAt is zero for a template without a schedule.
	NextRunAt int64 `json:"nextRunAt"`
}

// GET /api/android/templates
func (h *Handler) handleAndroidTemplates(w http.ResponseWriter, _ *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	all, err := h.svc.androidTemplates()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	apps, _ := h.svc.androidApps()
	rows, _ := h.svc.store.AndroidAppBackups()
	labels, _ := h.svc.store.AndroidLabels()
	have := map[string]bool{}
	for _, row := range rows {
		have[row.Package] = true
	}
	now := time.Now()
	views := make([]templateView, 0, len(all))
	for _, t := range all {
		matched, fresh := t.Pick(apps, labels, now, have)
		v := templateView{Template: t, Matches: len(matched), New: len(fresh)}
		if next := t.Next(now); !next.IsZero() {
			v.NextRunAt = next.Unix()
		}
		views = append(views, v)
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"templates": views}))
}

// POST /api/android/templates, PUT /api/android/templates/{id}
func (h *Handler) handleSaveAndroidTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	var t androidapps.Template
	if !decodeBody(w, r, &t) {
		return
	}
	if id := r.PathValue("id"); id != "" {
		t.ID = id
	}
	if strings.HasPrefix(t.ID, "apps-") || t.ID == "everything" || t.Builtin {
		writeJSON(w, http.StatusOK, failEnvelope(errors.New("a ready template can only be copied")))
		return
	}
	t.Name = strings.TrimSpace(t.Name)
	if err := t.Validate(); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	before, err := h.svc.androidTemplates()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	// The client does not know when a plan ran, and without it the plan would run
	// right away.
	t.LastRunAt, t.ScheduledAt = 0, time.Now().Unix()
	if i := slices.IndexFunc(before, func(c androidapps.Template) bool { return t.ID != "" && c.ID == t.ID }); i >= 0 {
		t.LastRunAt = before[i].LastRunAt
		if before[i].Cadence == t.Cadence {
			t.ScheduledAt = before[i].ScheduledAt
		}
	}
	if err := h.svc.saveAndroidTemplate(t); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	all, err := h.svc.androidTemplates()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	saved := androidapps.Template{}
	for _, c := range all {
		if !c.Builtin && c.Name == t.Name {
			saved = c
		}
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"template": saved}))
}

// DELETE /api/android/templates/{id}
func (h *Handler) handleDeleteAndroidTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	if err := h.svc.store.DeleteAndroidTemplate(r.PathValue("id")); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}

// POST /api/android/templates/{id}/run
func (h *Handler) handleRunAndroidTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	id := r.PathValue("id")
	all, err := h.svc.androidTemplates()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	i := slices.IndexFunc(all, func(t androidapps.Template) bool { return t.ID == id })
	if i < 0 {
		writeJSON(w, http.StatusOK, failEnvelope(errors.New("no such template")))
		return
	}
	if err := h.svc.runAndroidTemplate(all[i], false); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"started": true}))
}

func decodeAndroidTemplate(row store.AndroidTemplate) (androidapps.Template, error) {
	var t androidapps.Template
	if err := json.Unmarshal([]byte(row.Body), &t); err != nil {
		return t, err
	}
	t.ID, t.Name, t.Builtin = row.ID, row.Name, false
	return t, nil
}

func (s *Service) saveAndroidTemplate(t androidapps.Template) error {
	body, err := json.Marshal(t)
	if err != nil {
		return err
	}
	_, err = s.store.PutAndroidTemplate(store.AndroidTemplate{ID: t.ID, Name: t.Name, Body: string(body)})
	return err
}

// runningJobs counts the backups, restores, app runs, clean-ups, moves and
// checks going now, which the phone's app reads to hold a wake lock.
func (s *Service) runningJobs() int {
	s.cancelMu.Lock()
	n := len(s.backupCancels) + len(s.runCancels)
	s.cancelMu.Unlock()
	if s.androidJobNow().Running {
		n++
	}
	if s.androidCleanupNow().Running {
		n++
	}
	if s.androidMoveNow().Running {
		n++
	}
	if s.androidCheckNow().Running {
		n++
	}
	// A job holds batchActive before it can be cancelled and between its items.
	if n == 0 && s.batchActive.Load() {
		n = 1
	}
	return n
}

const (
	maxAndroidLabels   = 30
	maxAndroidLabelLen = 40
	maxAndroidNoteLen  = 500
	maxAndroidNotes    = 50
)

// androidVersionView is a backup of a part as the Apps page lists it.
type androidVersionView struct {
	ID        int64  `json:"id"`
	Package   string `json:"package"`
	Part      string `json:"part"`
	Repo      string `json:"repo"`
	Snapshot  string `json:"snapshot"`
	At        int64  `json:"at"`
	Bytes     int64  `json:"bytes"`
	Note      string `json:"note"`
	Protected bool   `json:"protected"`
	// Label and the version are the app as it was then, empty when unknown.
	Label       string `json:"label"`
	VersionName string `json:"versionName"`
	VersionCode int64  `json:"versionCode"`
	// MinSDK and ABIs are what a phone needs to run the app, zero and empty
	// when the backup does not say or the app runs on any.
	MinSDK int      `json:"minSdk,omitempty"`
	ABIs   []string `json:"abis,omitempty"`
}

func joinABIs(abis []string) string { return strings.Join(abis, "+") }

func splitABIs(abis string) []string {
	return strings.FieldsFunc(abis, func(r rune) bool { return r == '+' })
}

func versionView(v store.AndroidAppVersion) androidVersionView {
	return androidVersionView{
		ID: v.ID, Package: v.Package, Part: v.Part, Repo: v.Repo, Snapshot: v.SnapshotID, At: v.At, Bytes: v.Bytes, Note: v.Note, Protected: v.Protected,
		Label: v.Label, VersionName: v.VersionName, VersionCode: v.VersionCode,
		MinSDK: v.MinSDK, ABIs: splitABIs(v.ABIs),
	}
}

// GET /api/android/versions, of every app, and GET /api/android/apps/{pkg}/versions
func (h *Handler) handleAndroidVersions(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	rows, err := h.svc.store.AndroidAppVersions(r.PathValue("pkg"))
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	out := make([]androidVersionView, 0, len(rows))
	for _, v := range rows {
		// Older releases backed BombVault itself up, which no restore takes.
		if v.Package != h.svc.cfg.AndroidPackage {
			out = append(out, versionView(v))
		}
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"versions": out}))
}

// setAndroidVersion saves the note of a version and, when the flag changes,
// marks or unmarks its snapshot in the repository.
func (s *Service) setAndroidVersion(ctx context.Context, id int64, note *string, protected *bool) error {
	v, err := s.store.AndroidAppVersion(id)
	if err != nil {
		return err
	}
	if note != nil {
		if v.Note, err = androidNote(*note); err != nil {
			return err
		}
	}
	if protected != nil && *protected != v.Protected {
		if err := s.protectAndroid(ctx, v.Repo, []store.AndroidAppVersion{v}, nil, *protected); err != nil {
			return err
		}
		v.Protected = *protected
	}
	return s.store.UpdateAndroidAppVersion(id, v.Note, v.Protected)
}

func androidNote(note string) (string, error) {
	note = strings.TrimSpace(note)
	if len([]rune(note)) > maxAndroidNoteLen {
		return "", fmt.Errorf("a note takes at most %d characters", maxAndroidNoteLen)
	}
	return note, nil
}

func versionID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil
}

// PATCH /api/android/versions/{id}
func (h *Handler) handleAndroidVersionPatch(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	var body struct {
		Note      *string `json:"note"`
		Protected *bool   `json:"protected"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	id, ok := versionID(r)
	if !ok {
		writeJSON(w, http.StatusOK, failEnvelope(store.ErrNoAndroidVersion))
		return
	}
	if err := h.svc.setAndroidVersion(r.Context(), id, body.Note, body.Protected); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	v, err := h.svc.store.AndroidAppVersion(id)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"version": versionView(v)}))
}

// POST /api/android/versions/{id}/restore
func (h *Handler) handleAndroidVersionRestore(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	var body struct {
		SSAID bool `json:"ssaid"`
	}
	if !decodeOptionalBody(w, r, &body) {
		return
	}
	id, ok := versionID(r)
	if !ok {
		writeJSON(w, http.StatusOK, failEnvelope(store.ErrNoAndroidVersion))
		return
	}
	items, err := h.svc.itemsOfVersions([]int64{id})
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	run := androidRun{kind: "restore", items: items, ssaid: body.SSAID}
	if err := h.svc.startAndroidRun(run); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"started": true}))
}

// cleanAndroidLabels trims the labels and refuses ones the chips cannot show.
func cleanAndroidLabels(in []string) ([]string, error) {
	var out []string
	for _, l := range in {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		if len([]rune(l)) > maxAndroidLabelLen || strings.ContainsAny(l, "\r\n\t") {
			return nil, fmt.Errorf("a label takes at most %d characters on one line", maxAndroidLabelLen)
		}
		out = append(out, l)
	}
	if len(out) > maxAndroidLabels {
		return nil, fmt.Errorf("an app takes at most %d labels", maxAndroidLabels)
	}
	return out, nil
}

// PUT /api/android/apps/{pkg}/labels
func (h *Handler) handleAndroidSetLabels(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	var body struct {
		Labels []string `json:"labels"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	labels, err := cleanAndroidLabels(body.Labels)
	if err == nil {
		err = h.svc.store.SetAndroidLabels(r.PathValue("pkg"), labels)
	}
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}

// GET /api/android/labels
func (h *Handler) handleAndroidLabels(w http.ResponseWriter, _ *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	byApp, err := h.svc.store.AndroidLabels()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	seen := map[string]string{}
	for _, list := range byApp {
		for _, l := range list {
			if _, ok := seen[strings.ToLower(l)]; !ok {
				seen[strings.ToLower(l)] = l
			}
		}
	}
	names := make([]string, 0, len(seen))
	for _, l := range seen {
		names = append(names, l)
	}
	sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"labels": names, "byApp": byApp}))
}

// POST /api/android/templates/preview
func (h *Handler) handleAndroidTemplatePreview(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	var body struct {
		Select androidapps.Selector `json:"select"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	apps, err := h.svc.androidApps()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	labels, err := h.svc.store.AndroidLabels()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	matched := androidapps.Template{Select: body.Select}.Matching(apps, labels, time.Now())
	out := make([]map[string]any, 0, len(matched))
	for _, a := range matched {
		out = append(out, map[string]any{"package": a.Package, "label": cmp.Or(a.Label, a.Package), "system": a.System})
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"apps": out}))
}

// GET /api/android/wifi
func (h *Handler) handleAndroidWifi(w http.ResponseWriter, _ *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	out := map[string]any{"root": h.svc.androidRoot(), "saved": 0, "lastBackup": int64(0)}
	if h.svc.androidRoot() {
		h.svc.android.mu.Lock()
		stores := h.svc.android.wifiStores
		h.svc.android.mu.Unlock()
		if nets, _, err := androidapps.ReadWifiNetworks(stores); err == nil {
			out["saved"] = len(nets)
		}
	}
	if versions, err := h.svc.store.AndroidAppVersions(androidapps.WifiPackage); err == nil && len(versions) > 0 {
		out["lastBackup"] = versions[0].At
	}
	writeJSON(w, http.StatusOK, okEnvelope(out))
}

// POST /api/android/wifi/backup
func (h *Handler) handleAndroidWifiBackup(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	var body struct {
		Repo string `json:"repo"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	run := androidRun{kind: "backup", items: []androidItem{phoneItem(androidapps.PartWifi, body.Repo)}}
	if err := h.svc.startAndroidRun(run); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"started": true}))
}

// POST /api/android/wifi/restore
func (h *Handler) handleAndroidWifiRestore(w http.ResponseWriter, _ *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	versions, err := h.svc.store.AndroidAppVersions(androidapps.WifiPackage)
	if err == nil && len(versions) == 0 {
		err = errors.New("no Wi-Fi backup yet")
	}
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	v := versions[0]
	item := phoneItem(androidapps.PartWifi, v.Repo)
	item.snaps = map[androidapps.Part]string{androidapps.PartWifi: v.SnapshotID}
	run := androidRun{kind: "restore", items: []androidItem{item}}
	if err := h.svc.startAndroidRun(run); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"started": true}))
}
