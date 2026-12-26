package api

// "Backup Everything" runs containers, vms, flash, files, zfs and config in
// turn under one parent run row (target_id = store.EverythingTargetID), stamps
// every child run with that row's group (WithRunGroup), and fires the global
// pre and post hooks around the whole pass so a dead-man's switch can watch it.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/notify"
	"github.com/junkerderprovinz/bombvault/internal/progress"
	"github.com/junkerderprovinz/bombvault/internal/schedule"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// everythingBreakdownMaxLen bounds the per-domain breakdown stored as the
// parent run's error text, the same 500 characters truncateRunErr allows.
const everythingBreakdownMaxLen = 500

// EverythingSummary is the outcome of one "Backup Everything" pass. RunID is
// the parent run, which every child run of the pass carries as GroupID. Status
// and Error are what was written to the parent run; Domains holds the results
// the breakdown was built from.
type EverythingSummary struct {
	RunID   string
	Status  string // "success" or "failed"
	Error   string // the breakdown; empty on a clean pass
	Domains []EverythingDomainResult
}

// EverythingDomainResult is one domain's outcome within a pass, in the shape
// schedule.RunContainersJob and its siblings return. Flash and config always
// have Attempted 1. Attempted 0 with Failed 0 means nothing was eligible;
// Attempted 0 with Failed 1 means the domain failed before any item was tried,
// and Failures[0] carries the reason.
type EverythingDomainResult struct {
	Domain    string
	Attempted int
	Failed    int
	Failures  []schedule.ItemFailure
}

// everythingStep is one domain of a pass with the operator's switch for it,
// so the enabled check lives in one loop instead of five call sites.
type everythingStep struct {
	domain  string
	enabled bool
	cadence string
	run     func() EverythingDomainResult
}

// ErrEverythingInFlight is returned by BackupEverything while another pass is
// running. The HTTP handler answers the same case with 409.
var ErrEverythingInFlight = errors.New("a Backup Everything pass is already running")

// BackupEverything runs one "Backup Everything" pass and returns once every
// domain has been attempted. Domain and item failures go into the parent run's
// breakdown, not into the returned error, as with RunContainersJob and the
// other scheduled jobs. An error means the pass could not be recorded at all:
// reading Settings or starting the parent run failed, or a pass is already in
// flight.
//
// The single-flight guard is taken here and not only in StartBackupEverything
// because the scheduler calls this function directly. Otherwise a manual
// "Run now" during a nightly pass would start a second one, backing up every
// domain twice and firing the post-hook twice. cron's SkipIfStillRunning only
// keeps a scheduled pass from overlapping itself.
func (s *Service) BackupEverything(ctx context.Context) (_ EverythingSummary, retErr error) {
	if !s.everythingActive.CompareAndSwap(false, true) {
		return EverythingSummary{}, ErrEverythingInFlight
	}
	defer s.everythingActive.Store(false)
	// cron.Recover keeps the process alive after a panic in a domain step, but
	// nothing would close the parent run row, and the Activity Log would show
	// the pass as running until a restart.
	defer s.recoverOperation("backup everything: "+store.EverythingTargetID, &retErr, func(msg string) {
		s.failStuckRun(store.EverythingTargetID, msg)
	})
	return s.backupEverythingHoldingGuard(ctx)
}

// backupEverythingHoldingGuard is the pass itself. The caller holds
// everythingActive and releases it afterwards. StartBackupEverything takes it
// synchronously so the handler can answer 409 without waiting on a goroutine.
func (s *Service) backupEverythingHoldingGuard(ctx context.Context) (EverythingSummary, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return EverythingSummary{}, fmt.Errorf("backup everything: read settings: %w", err)
	}

	var pass *everythingPass
	// A failing step, even one that fails before any item, is recorded in its
	// own result and does not stop the others.
	//
	// A domain switched off in Settings is left out, as in rpoStatus, the
	// overdue watchdog and drillTasks, and the UI hides its tab. Otherwise a
	// host without an Unraid flash would fail the parent run on every pass, and
	// FlashEnabled=false on Unraid would still create a flash repository.
	all := []everythingStep{
		{"containers", settings.ContainersEnabled, settings.ContainersSchedule, func() EverythingDomainResult { return s.everythingRunContainers(ctx, pass, settings) }},
		{"vms", settings.VMsEnabled, settings.VMsSchedule, func() EverythingDomainResult { return s.everythingRunVMs(ctx, pass, settings) }},
		{"flash", settings.FlashEnabled, settings.FlashSchedule, func() EverythingDomainResult { return s.everythingRunFlash(ctx, pass) }},
		{"files", settings.FilesEnabled, settings.FilesSchedule, func() EverythingDomainResult { return s.everythingRunFiles(ctx, pass, settings) }},
		{zfsDomain, settings.ZFSEnabled, settings.ZFSSchedule, func() EverythingDomainResult { return s.everythingRunZFS(ctx, pass, settings) }},
		{"config", settings.ConfigEnabled, settings.ConfigSchedule, func() EverythingDomainResult { return s.everythingRunConfig(ctx, pass) }},
	}
	scheduled := scheduledPass(ctx)
	var steps []everythingStep
	ownPlan := 0
	for _, step := range all {
		switch {
		case !step.enabled:
			log.Printf("api: backup everything: %s skipped, the domain is switched off in Settings", step.domain)
		case scheduled && schedule.CadenceRuns(step.cadence):
			// A section with a plan of its own runs at its own time; the
			// scheduled pass would back it up a second time. A pass started by
			// hand takes it.
			log.Printf("api: backup everything: %s skipped, it runs on a plan of its own", step.domain)
			ownPlan++
		default:
			steps = append(steps, step)
		}
	}
	// Hooks and a run row for a pass with nothing to do would ping a
	// dead-man's switch and log an empty success every night.
	if len(steps) == 0 && ownPlan > 0 {
		log.Print("api: backup everything: every section that is switched on runs on a plan of its own, so the scheduled pass has nothing to do")
		return EverythingSummary{}, nil
	}

	// A failing or hanging pre-hook must not block the pass it gates.
	// HostShell.Run has its own timeout, so ctx is passed through as is.
	if settings.EverythingPreHook != "" {
		if err := s.hostShell.Run(ctx, settings.EverythingPreHook); err != nil {
			log.Printf("api: backup everything: pre-hook failed (best-effort, pass continues): %v", err)
		}
	}

	// Every child run of the domain steps below gets group_id = runID. If the
	// parent run cannot be recorded, return without the post-hook: a
	// dead-man's-switch ping for a pass that never ran would be a false "done".
	runID, err := s.startRun(ctx, store.EverythingTargetID, "backup")
	if err != nil {
		return EverythingSummary{}, fmt.Errorf("backup everything: start run: %w", err)
	}

	pass = s.beginEverythingPass(ctx, runID, settings, steps)
	defer pass.end()

	results := make([]EverythingDomainResult, 0, len(steps))
	for _, step := range steps {
		results = append(results, step.run())
	}
	// A copy over a slow link can take longer than a section's backup, so the
	// copies wait for every local backup instead of holding up the next
	// section. Plain ctx, see everythingRunCtx.
	for _, domain := range pass.offsite {
		s.ReplicateOffsiteAfterBulk(ctx, domain)
	}
	if len(results) == 0 {
		// Not an error, but a "Backup Everything" schedule with every domain off
		// looks like protection on the dashboard, so it gets logged.
		log.Print("api: backup everything: no domain is switched on, so the pass backed up nothing")
	}

	// The post-hook runs exactly once after every step, whatever the outcome;
	// the dead-man's switch relies on that. Its failure does not change the
	// recorded status.
	if settings.EverythingPostHook != "" {
		if err := s.hostShell.Run(ctx, settings.EverythingPostHook); err != nil {
			log.Printf("api: backup everything: post-hook failed (best-effort): %v", err)
		}
	}

	status := "success"
	for _, r := range results {
		if r.Failed > 0 {
			status = "failed"
			break
		}
	}
	var errMsg string
	if status == "failed" {
		errMsg = everythingBreakdown(results)
	}
	if err := s.store.FinishRun(runID, status, "", 0, errMsg); err != nil {
		// The pass has run, so there is nothing for a caller to retry.
		log.Printf("api: backup everything: finish run %s: %v", runID, err)
	}

	return EverythingSummary{RunID: runID, Status: status, Error: errMsg, Domains: results}, nil
}

type everythingSkipKey struct{}

// WithEverythingSkips names the items a following "Backup Everything" pass
// leaves out. The MCP retention guard is what fills it; the pass itself has no
// opinion on which of the operator's items it may back up.
func WithEverythingSkips(ctx context.Context, targetIDs []string) context.Context {
	if len(targetIDs) == 0 {
		return ctx
	}
	skip := make(map[string]bool, len(targetIDs))
	for _, id := range targetIDs {
		skip[id] = true
	}
	return context.WithValue(ctx, everythingSkipKey{}, skip)
}

func everythingSkips(ctx context.Context) map[string]bool {
	skip, _ := ctx.Value(everythingSkipKey{}).(map[string]bool)
	return skip
}

// StartBackupEverything starts a "Backup Everything" pass in the background and
// returns at once, like StartBackupAll. A call while a pass is running returns
// (false, nil). The pass is detached from the request's cancellation and needs
// no deadline of its own, since every domain step applies its own hold and
// hard cap.
//
// Unlike StartBackupAll there is no busy check up front: each step takes its
// domain lock like any other caller and waits while the domain is busy.
func (s *Service) StartBackupEverything(ctx context.Context) (bool, error) {
	if !s.everythingActive.CompareAndSwap(false, true) {
		return false, nil
	}
	bctx := context.WithoutCancel(ctx)
	go func() {
		// A panic in the pass would otherwise take the process down and leave
		// the parent run row "running", because the pass's FinishRun was
		// skipped. Child runs are closed by their own domain code.
		defer s.recoverOperation("backup everything: "+store.EverythingTargetID, nil, func(msg string) {
			s.failStuckRun(store.EverythingTargetID, msg)
		})
		defer s.everythingActive.Store(false)
		// The guard is already held, so BackupEverything would refuse.
		if _, err := s.backupEverythingHoldingGuard(bctx); err != nil {
			log.Printf("api: backup everything: pass failed to start: %v", err)
		}
	}()
	return true, nil
}

// EverythingInProgress reports whether a "Backup Everything" pass is running.
// Tests poll it to wait for StartBackupEverything's goroutine.
func (s *Service) EverythingInProgress() bool { return s.everythingActive.Load() }

// everythingPass counts the items of a pass for its progress entry. The total
// is planned before the first domain runs. A domain that finds another number
// of items when its turn comes, because some are held back or the list
// changed meanwhile, corrects it.
type everythingPass struct {
	svc       *Service
	runID     string
	startedAt int64
	planned   map[string]int
	done      int
	total     int
	offsite   []string // domains whose batched off-site copy waits for the end of the pass
}

// beginEverythingPass counts what the steps would back up right now and
// publishes the pass with that total.
func (s *Service) beginEverythingPass(ctx context.Context, runID string, settings store.Settings, steps []everythingStep) *everythingPass {
	p := &everythingPass{svc: s, runID: runID, startedAt: time.Now().Unix(), planned: map[string]int{}}
	skip := everythingSkips(ctx)
	runs := map[string]bool{}
	for _, step := range steps {
		runs[step.domain] = true
	}
	if runs["containers"] {
		targets, _ := s.everythingContainers(ctx, settings)
		p.planned["containers"] = len(targets)
	}
	if runs["vms"] {
		vms, _ := s.everythingVMs(ctx, settings)
		p.planned["vms"] = len(vms)
	}
	if runs["flash"] && !skip[store.FlashTargetID] {
		p.planned["flash"] = 1
	}
	if runs["files"] {
		sets, _ := s.everythingFileSets(ctx, settings)
		p.planned["files"] = len(sets)
	}
	if runs[zfsDomain] {
		items, _ := s.everythingZFSItems(ctx, settings)
		p.planned[zfsDomain] = len(items)
	}
	if runs["config"] && !skip[store.ConfigTargetID] {
		p.planned["config"] = 1
	}
	for _, n := range p.planned {
		p.total += n
	}
	p.publish(true)
	return p
}

// settle replaces what was planned for a domain with the number of items its
// step is about to back up.
func (p *everythingPass) settle(domain string, items int) {
	if items == p.planned[domain] {
		return
	}
	p.total += items - p.planned[domain]
	p.planned[domain] = items
	p.publish(true)
}

// itemDone counts one item as attempted, whatever came of it.
func (p *everythingPass) itemDone() {
	p.done++
	p.publish(true)
}

func (p *everythingPass) end() { p.publish(false) }

func (p *everythingPass) publish(active bool) {
	if p.svc.progress == nil {
		return
	}
	percent := 100.0
	if active {
		percent = 0
		if p.total > 0 {
			percent = float64(p.done) / float64(p.total) * 100
		}
	}
	p.svc.progress.Publish(progress.Event{
		Key: progress.EverythingKey, Phase: "backup", Active: active, StartedAt: p.startedAt,
		Percent: percent, Done: int64(p.done), Total: int64(p.total), Unit: "items",
	})
}

// everythingContainers lists the containers a pass backs up: those in the
// schedule without a schedule of their own that the caller did not ask to
// leave out.
func (s *Service) everythingContainers(ctx context.Context, settings store.Settings) ([]store.Target, error) {
	s.IncludeNewContainers(ctx)
	targets, err := s.store.ListTargetsScheduleOrder()
	if err != nil {
		return nil, err
	}
	skip := everythingSkips(ctx)
	targets = schedule.DomainRunTargets(targets)
	return slices.DeleteFunc(targets, func(t store.Target) bool { return skip[t.ID] || !t.IncludeInSchedule }), nil
}

// everythingVMs is everythingContainers for VMs.
func (s *Service) everythingVMs(ctx context.Context, settings store.Settings) ([]store.VMTarget, error) {
	vms, err := s.store.ListVMTargets()
	if err != nil {
		return nil, err
	}
	store.SortVMTargetsForRun(vms)
	skip := everythingSkips(ctx)
	vms = schedule.DomainRunVMTargets(vms)
	return slices.DeleteFunc(vms, func(v store.VMTarget) bool { return skip[v.ID] || !v.IncludeInSchedule }), nil
}

// everythingFileSets is everythingContainers for file sets, which are in a
// pass while they are enabled.
func (s *Service) everythingFileSets(ctx context.Context, settings store.Settings) ([]store.FileSet, error) {
	sets, err := s.store.ListFileSets()
	if err != nil {
		return nil, err
	}
	skip := everythingSkips(ctx)
	sets = schedule.DomainRunFileSets(sets)
	return slices.DeleteFunc(sets, func(fs store.FileSet) bool { return skip[fs.ID] || !fs.Enabled }), nil
}

// everythingZFSItems is everythingFileSets for ZFS items.
func (s *Service) everythingZFSItems(ctx context.Context, settings store.Settings) ([]store.ZFSDataset, error) {
	items, err := s.store.ListZFSDatasets()
	if err != nil {
		return nil, err
	}
	skip := everythingSkips(ctx)
	items = schedule.DomainRunZFSDatasets(items)
	return slices.DeleteFunc(items, func(d store.ZFSDataset) bool { return skip[d.ID] || !d.Enabled }), nil
}

// everythingRunCtx is the context the multi-item steps pass to each item's
// backup: stamped with runID, and with inline off-site replication and
// per-item Healthchecks and message notifications suppressed, as in main.go's
// scheduled closures. The step then sends one aggregate ping and prunes once,
// and the pass runs one batched replication per domain after the last step.
//
// PruneAfterBulk and ReplicateOffsiteAfterBulk get the plain ctx, as main.go's
// pruneAfterBulkFn and replicateAfterBulkFn do, so a failed batched
// replication still notifies. Flash and config only need WithRunGroup, like
// SetFlashJob and SetConfigJob, and so copy inline: the bulk flag would also
// hold back their prune and their size sample, which the pass has no batched
// step for.
func everythingRunCtx(ctx context.Context, runID string) context.Context {
	return WithRunGroup(
		WithBulkReplicateSuppressed(notify.WithMessagesSuppressed(notify.WithHealthchecksSuppressed(ctx))),
		runID,
	)
}

// everythingRunContainers backs up every container with IncludeInSchedule, with
// the semantics of schedule.RunContainersJob: items on their own per-item
// schedule are left out, ErrContainerNotInstalled is a skip, and any other
// error is recorded while the loop goes on.
func (s *Service) everythingRunContainers(ctx context.Context, pass *everythingPass, settings store.Settings) EverythingDomainResult {
	const domain = "containers"
	targets, err := s.everythingContainers(ctx, settings)
	if err != nil {
		pass.settle(domain, 0)
		log.Printf("api: backup everything: containers: list targets: %v", err)
		return everythingDomainFault(domain, err)
	}
	targets = s.holdEverythingContainers(ctx, targets)
	pass.settle(domain, len(targets))
	if !schedule.DomainRunHasWork(targets) {
		return everythingDomainIdle(domain)
	}

	// The items and the summary below share one tally, so a dump that failed
	// or a backup that missed files in summary mode is named in the one
	// message the round sends.
	ctx = withRoundTally(ctx)
	runCtx := everythingRunCtx(ctx, pass.runID)

	s.ScheduledHealthchecksStart(ctx, domain)
	var attempted, failed int
	var failures []schedule.ItemFailure
	names := make([]string, 0, len(targets))
	for _, t := range targets {
		names = append(names, t.ContainerName)
	}
	s.BackupContainers(runCtx, names, func(name string, err error) {
		attempted++
		pass.itemDone()
		if err == nil || errors.Is(err, backup.ErrContainerNotInstalled) || IsBackupCancelled(err) {
			return // a removed container is a skip and already recorded; a cancel is no failure
		}
		if _, deferred := backup.IsDeferred(err); deferred {
			return // tried again on its own once its app is free
		}
		failed++
		failures = append(failures, schedule.ItemFailure{Name: name, Reason: truncateRunErr(err), Err: err})
		log.Printf("api: backup everything: containers: backup %q failed: %v", name, err) //nolint:gosec // G706: name is %q-quoted
	})
	s.ScheduledHealthchecksResult(ctx, domain, attempted, failed)
	s.ScheduledNotifyResult(ctx, domain, attempted, failed, failures)
	// The members skip their compose project folders under the bulk flag, so
	// the round backs each folder up once, before the prune that covers it.
	if err := s.BackupStacksAfterBulk(ctx, names); err != nil {
		failed++
		failures = append(failures, schedule.ItemFailure{Name: "Compose stacks", Reason: truncateRunErr(err), Err: err})
	}
	// Pruning first leaves fewer snapshots to copy. Plain ctx, see
	// everythingRunCtx.
	s.PruneAfterBulk(ctx, domain)
	pass.offsite = append(pass.offsite, domain)

	return EverythingDomainResult{Domain: domain, Attempted: attempted, Failed: failed, Failures: failures}
}

// everythingRunVMs is everythingRunContainers for VMs, with the semantics of
// schedule.RunVMsJob (ErrVMNotInstalled is a skip).
func (s *Service) everythingRunVMs(ctx context.Context, pass *everythingPass, settings store.Settings) EverythingDomainResult {
	const domain = "vms"
	vms, err := s.everythingVMs(ctx, settings)
	pass.settle(domain, len(vms))
	if err != nil {
		log.Printf("api: backup everything: vms: list vm targets: %v", err)
		return everythingDomainFault(domain, err)
	}
	if !schedule.DomainRunHasVMWork(vms) {
		return everythingDomainIdle(domain)
	}

	ctx = withRoundTally(ctx)
	runCtx := everythingRunCtx(ctx, pass.runID)

	s.ScheduledHealthchecksStart(ctx, domain)
	var attempted, failed int
	var failures []schedule.ItemFailure
	for _, v := range vms {
		attempted++
		_, err := s.BackupVM(runCtx, v.Name)
		pass.itemDone()
		if err != nil {
			if errors.Is(err, backup.ErrVMNotInstalled) || IsBackupCancelled(err) {
				continue // a VM gone from the host is a skip and already logged; a cancel or a section with no place is no failure
			}
			failed++
			failures = append(failures, schedule.ItemFailure{Name: v.Name, Reason: truncateRunErr(err), Err: err})
			log.Printf("api: backup everything: vms: backup %q failed: %v", v.Name, err) //nolint:gosec // G706: name is %q-quoted
		}
	}
	s.ScheduledHealthchecksResult(ctx, domain, attempted, failed)
	s.ScheduledNotifyResult(ctx, domain, attempted, failed, failures)
	s.PruneAfterBulk(ctx, domain)
	pass.offsite = append(pass.offsite, domain)

	return EverythingDomainResult{Domain: domain, Attempted: attempted, Failed: failed, Failures: failures}
}

// everythingRunFiles is everythingRunContainers for file sets, with the
// semantics of schedule.RunFilesJob: only enabled sets run, and a set with a
// schedule of its own is left to it.
func (s *Service) everythingRunFiles(ctx context.Context, pass *everythingPass, settings store.Settings) EverythingDomainResult {
	const domain = "files"
	sets, err := s.everythingFileSets(ctx, settings)
	pass.settle(domain, len(sets))
	if err != nil {
		log.Printf("api: backup everything: files: list file sets: %v", err)
		return everythingDomainFault(domain, err)
	}
	if !schedule.DomainRunHasFileWork(sets) {
		return everythingDomainIdle(domain)
	}

	ctx = withRoundTally(ctx)
	runCtx := everythingRunCtx(ctx, pass.runID)

	s.ScheduledHealthchecksStart(ctx, domain)
	var attempted, failed int
	var failures []schedule.ItemFailure
	for _, fs := range sets {
		attempted++
		_, err := s.BackupFileSet(runCtx, fs.ID)
		pass.itemDone()
		if err != nil {
			if IsBackupCancelled(err) {
				continue
			}
			failed++
			failures = append(failures, schedule.ItemFailure{Name: fs.Name, Reason: truncateRunErr(err), Err: err})
			log.Printf("api: backup everything: files: backup %q failed: %v", fs.Name, err) //nolint:gosec // G706: name is %q-quoted
		}
	}
	s.ScheduledHealthchecksResult(ctx, domain, attempted, failed)
	s.ScheduledNotifyResult(ctx, domain, attempted, failed, failures)
	s.PruneAfterBulk(ctx, domain)
	pass.offsite = append(pass.offsite, domain)

	return EverythingDomainResult{Domain: domain, Attempted: attempted, Failed: failed, Failures: failures}
}

// everythingRunZFS runs the eligible ZFS items like everythingRunFiles does for
// file sets.
func (s *Service) everythingRunZFS(ctx context.Context, pass *everythingPass, settings store.Settings) EverythingDomainResult {
	items, err := s.everythingZFSItems(ctx, settings)
	pass.settle(zfsDomain, len(items))
	if err != nil {
		log.Printf("api: backup everything: zfs: list items: %v", err)
		return everythingDomainFault(zfsDomain, err)
	}
	if !schedule.DomainRunHasZFSWork(items) {
		return everythingDomainIdle(zfsDomain)
	}

	ctx = withRoundTally(ctx)
	runCtx := everythingRunCtx(ctx, pass.runID)

	s.ScheduledHealthchecksStart(ctx, zfsDomain)
	var attempted, failed int
	var failures []schedule.ItemFailure
	for _, d := range items {
		attempted++
		_, err := s.BackupZFSDataset(runCtx, d.ID)
		pass.itemDone()
		if err != nil {
			if IsBackupCancelled(err) {
				continue
			}
			failed++
			failures = append(failures, schedule.ItemFailure{Name: d.Dataset, Reason: truncateRunErr(err), Err: err})
			log.Printf("api: backup everything: zfs: backup %q failed: %v", d.Dataset, err) //nolint:gosec // G706: name is %q-quoted
		}
	}
	s.ScheduledHealthchecksResult(ctx, zfsDomain, attempted, failed)
	s.ScheduledNotifyResult(ctx, zfsDomain, attempted, failed, failures)
	s.PruneAfterBulk(ctx, zfsDomain)
	pass.offsite = append(pass.offsite, zfsDomain)

	return EverythingDomainResult{Domain: zfsDomain, Attempted: attempted, Failed: failed, Failures: failures}
}

// everythingRunFlash runs the flash backup like SetFlashJob's closure. A single
// run has nothing to aggregate, so only WithRunGroup is applied.
func (s *Service) everythingRunFlash(ctx context.Context, pass *everythingPass) EverythingDomainResult {
	const domain = "flash"
	if everythingSkips(ctx)[store.FlashTargetID] {
		return everythingDomainIdle(domain)
	}
	_, err := s.BackupFlash(WithRunGroup(ctx, pass.runID))
	pass.itemDone()
	if err != nil {
		if IsBackupCancelled(err) {
			return everythingDomainIdle(domain)
		}
		log.Printf("api: backup everything: flash: backup failed: %v", err)
		return everythingSingletonFault(domain, err)
	}
	return EverythingDomainResult{Domain: domain, Attempted: 1}
}

// everythingRunConfig runs BombVault's own config backup like SetConfigJob's
// closure.
func (s *Service) everythingRunConfig(ctx context.Context, pass *everythingPass) EverythingDomainResult {
	const domain = "config"
	if everythingSkips(ctx)[store.ConfigTargetID] {
		return everythingDomainIdle(domain)
	}
	_, err := s.BackupConfig(WithRunGroup(ctx, pass.runID))
	pass.itemDone()
	if err != nil {
		if IsBackupCancelled(err) {
			return everythingDomainIdle(domain)
		}
		log.Printf("api: backup everything: config: backup failed: %v", err)
		return everythingSingletonFault(domain, err)
	}
	return EverythingDomainResult{Domain: domain, Attempted: 1}
}

// everythingDomainIdle is the result for a domain with nothing to back up.
// Returning it early skips the Healthchecks ping pair, the prune and the
// off-site copy, as the scheduler's DomainRunHasWork gate does. Otherwise
// a box without VMs would ping "0 of 0 items succeeded" to the dead-man's
// switch and turn a red check green.
func everythingDomainIdle(domain string) EverythingDomainResult {
	return EverythingDomainResult{Domain: domain}
}

// everythingDomainFault is the result for a domain that failed before any item
// was attempted, for example because its target list could not be read.
func everythingDomainFault(domain string, err error) EverythingDomainResult {
	return EverythingDomainResult{
		Domain:   domain,
		Failed:   1,
		Failures: []schedule.ItemFailure{{Name: domain, Reason: truncateRunErr(err), Err: err}},
	}
}

// everythingSingletonFault is the result for a failed flash or config backup.
func everythingSingletonFault(domain string, err error) EverythingDomainResult {
	return EverythingDomainResult{
		Domain:    domain,
		Attempted: 1,
		Failed:    1,
		Failures:  []schedule.ItemFailure{{Name: domain, Reason: truncateRunErr(err), Err: err}},
	}
}

// everythingBreakdown joins the domain lines into the parent run's error text,
// cut at everythingBreakdownMaxLen.
func everythingBreakdown(results []EverythingDomainResult) string {
	parts := make([]string, 0, len(results))
	for _, r := range results {
		parts = append(parts, formatEverythingDomain(r))
	}
	s := strings.Join(parts, "; ")
	if len(s) > everythingBreakdownMaxLen {
		s = s[:everythingBreakdownMaxLen]
	}
	return s
}

// formatEverythingDomain renders one domain's line of the breakdown:
//
//   - nothing attempted or failed: "<domain>: ok"
//   - failed before any item: "<domain>: failed (<reason>)"
//   - every item ok: "<domain>: N/N ok"
//   - otherwise: "<domain>: ok/attempted ok (<item>: <reason>, …)"
func formatEverythingDomain(r EverythingDomainResult) string {
	if r.Attempted == 0 {
		if r.Failed == 0 {
			return r.Domain + ": ok"
		}
		detail := "unknown error"
		if len(r.Failures) > 0 {
			detail = r.Failures[0].Reason
		}
		return fmt.Sprintf("%s: failed (%s)", r.Domain, detail)
	}
	ok := r.Attempted - r.Failed
	if r.Failed == 0 {
		return fmt.Sprintf("%s: %d/%d ok", r.Domain, ok, r.Attempted)
	}
	details := make([]string, 0, len(r.Failures))
	for _, f := range r.Failures {
		details = append(details, fmt.Sprintf("%s: %s", f.Name, f.Reason))
	}
	return fmt.Sprintf("%s: %d/%d ok (%s)", r.Domain, ok, r.Attempted, strings.Join(details, ", "))
}
