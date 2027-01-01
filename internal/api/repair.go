package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/errcode"
	"github.com/junkerderprovinz/bombvault/internal/hostfs"
	"github.com/junkerderprovinz/bombvault/internal/notify"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// The stages of a repair, in their order. The two that ask wait for a person,
// because what follows them deletes something.
const (
	repairIndex     = "index"
	repairRead      = "read"
	repairAskRemove = "ask-remove"
	repairRemove    = "remove"
	repairBackup    = "backup"
	repairPreview   = "preview"
	repairAskTrim   = "ask-trim"
	repairTrim      = "trim"
	repairCopy      = "copy"
	repairVerify    = "verify"
	// repairDone found nothing left, repairStuck still did after the last step,
	// and repairFailed could not finish a stage.
	repairDone   = "done"
	repairStuck  = "stuck"
	repairFailed = "failed"
)

// maxLostNamed is how many lost files a repair names.
const maxLostNamed = 200

// repairPoll is how often a repair looks whether the backup it started ended.
var repairPoll = 2 * time.Second

// repairEngine is what a repair needs of restic.
type repairEngine interface {
	CheckAllData(ctx context.Context, repo string, m restic.Mode) error
	RepairIndex(ctx context.Context, repo string, m restic.Mode) error
	RepairPacks(ctx context.Context, repo, dir string, packs []string, m restic.Mode) error
	ForgetUnreadable(ctx context.Context, repo string, snapshots []string, m restic.Mode) error
	TrimSnapshots(ctx context.Context, repo string, preview bool, m restic.Mode) (restic.Trim, error)
}

var (
	errRepairRunning  = errors.New("this section is being repaired already")
	errRepairNotAsked = errors.New("the repair does not wait for that answer")
	errNoRepair       = errors.New("there is no repair of this section")
	errRepairShared   = errors.New("other servers write to this storage location too. Repair it on the server that holds it")
	errStillDamaged   = errors.New("some backups are still damaged after the repair")
)

// repairTarget is one repository of a repair, opened the way its section does.
type repairTarget struct {
	ref  domainRepoRef
	mode restic.Mode
}

// repairTargets are the repositories of a section at a source that a repair
// changes.
func (s *Service) repairTargets(ctx context.Context, domain, source string) ([]repairTarget, error) {
	settings, repos, _, err := s.domainReposForOp(domain, source)
	if err != nil {
		return nil, err
	}
	targets, err := s.repairable(settings, domain, source, repos)
	if err != nil {
		return nil, err
	}
	repos, _, err = s.reposThatExist(ctx, settings, domain, source, repos, "no backups to repair yet")
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(targets, func(t repairTarget) bool {
		return !slices.ContainsFunc(repos, func(r domainRepoRef) bool { return r.Loc == t.ref.Loc })
	}), nil
}

// repairable refuses a repository that takes no deletes or belongs to other
// servers as well, and opens the others.
func (s *Service) repairable(settings store.Settings, domain, source string, repos []domainRepoRef) ([]repairTarget, error) {
	if isOffsiteSource(source) {
		immutable, err := s.offsiteSourceImmutable(settings, domain, source)
		if err != nil {
			return nil, err
		}
		if immutable {
			return nil, errAppendOnlyOffsiteTarget
		}
	}
	out := make([]repairTarget, 0, len(repos))
	for _, r := range repos {
		if f := s.refAppendOnly(domain, r); !isOffsiteSource(source) && f != appendOnlyNone {
			return nil, appendOnlyRefusal(f)
		}
		m := s.repoModeFor(settings, domain, source, r.Loc)
		if m.Sharing != restic.SharingNone {
			return nil, errRepairShared
		}
		out = append(out, repairTarget{ref: r, mode: m})
	}
	return out, nil
}

// repairDomains are the sections that write to the repositories under repair,
// in the order their locks are taken.
func (s *Service) repairDomains(domain, source string) ([]string, error) {
	if isOffsiteSource(source) {
		return []string{domain}, nil
	}
	settings, repos, _, err := s.domainReposForOp(domain, source)
	if err != nil {
		return nil, err
	}
	out := []string{domain}
	for _, other := range []string{"containers", "files", "vms", zfsDomain} {
		if other == domain {
			continue
		}
		theirs, _, err := s.domainReposInUse(settings, other)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(theirs, func(t domainRepoRef) bool {
			return slices.ContainsFunc(repos, func(r domainRepoRef) bool { return sameRepoLocation(t.Loc, r.Loc) })
		}) {
			out = append(out, other)
		}
	}
	slices.Sort(out)
	return out, nil
}

// StartRepair begins the repair of a section at a source. It fails at once
// while something else uses the section.
func (s *Service) StartRepair(ctx context.Context, domain, source string) error {
	if _, ok := engineAs[repairEngine](s.engine); !ok {
		return errors.New("this build of restic cannot repair")
	}
	targets, err := s.repairTargets(ctx, domain, source)
	if err != nil {
		return err
	}
	if old, ok, err := s.store.Repair(domain, source); err != nil {
		return err
	} else if ok && old.Stage != repairDone && old.Stage != repairStuck {
		return errRepairRunning
	}
	if op, busy := s.busyForUser(domain); busy {
		return domainBusyError{op: op, domain: domain}
	}
	rep := store.Repair{Domain: domain, Source: source, Stage: repairIndex, StartedAt: time.Now().Unix()}
	for _, t := range targets {
		rep.State.Places = append(rep.State.Places, store.RepairPlace{Loc: t.ref.Loc})
	}
	return s.runRepair(rep)
}

// AnswerRepair goes on with a repair: with the stage after the one that asks,
// or for "again" with the stage a failure or a restart broke off. "backup"
// backs everything up once more before anything is removed for good.
func (s *Service) AnswerRepair(domain, source, answer string) error {
	rep, ok, err := s.store.Repair(domain, source)
	if err != nil {
		return err
	}
	if !ok {
		return errNoRepair
	}
	switch {
	case answer == repairRemove && rep.Stage == repairAskRemove,
		answer == repairTrim && rep.Stage == repairAskTrim,
		answer == repairBackup && rep.Stage == repairAskTrim:
		rep.Stage = answer
	case answer == "again" && rep.Stage == repairFailed:
		rep.Stage = rep.State.FailedAt
	case answer == "again" && !repairWaits(rep.Stage):
	default:
		return errRepairNotAsked
	}
	rep.State.Error, rep.State.FailedAt = "", ""
	return s.runRepair(rep)
}

// StopRepair ends a repair where it stands and forgets it. What restic did so
// far stays, and every stage can be done again.
func (s *Service) StopRepair(domain, source string) error {
	s.repairMu.Lock()
	run := s.repairs[repairKey(domain, source)]
	s.repairMu.Unlock()
	if run != nil {
		run.stop()
		<-run.ended
	}
	s.dropPackCopies(domain, source)
	return s.store.DropRepair(domain, source)
}

// repairWaits reports whether a stage is no work but a question or an end.
func repairWaits(stage string) bool {
	switch stage {
	case repairAskRemove, repairAskTrim, repairDone, repairStuck, repairFailed:
		return true
	}
	return false
}

func repairKey(domain, source string) string { return domain + "@" + source }

// repairRun is a repair at work.
type repairRun struct {
	stop  context.CancelFunc
	ended chan struct{}
}

func (s *Service) runRepair(rep store.Repair) error {
	ctx, stop := context.WithCancel(s.StopContext())
	run := &repairRun{stop: stop, ended: make(chan struct{})}
	key := repairKey(rep.Domain, rep.Source)
	s.repairMu.Lock()
	if s.repairs[key] != nil {
		s.repairMu.Unlock()
		stop()
		return errRepairRunning
	}
	if s.repairs == nil {
		s.repairs = map[string]*repairRun{}
	}
	s.repairs[key] = run
	s.repairMu.Unlock()
	end := func() {
		stop()
		s.repairMu.Lock()
		delete(s.repairs, key)
		s.repairMu.Unlock()
		close(run.ended)
	}
	if err := s.store.SaveRepair(rep); err != nil {
		end()
		return err
	}
	go func() {
		defer end()
		defer s.recoverOperation("repair "+rep.Domain, nil, func(msg string) {
			s.failRepair(ctx, rep, errors.New(msg))
		})
		s.repairOn(ctx, rep)
	}()
	return nil
}

// repairOn works through the stages until one needs an answer or the repair
// ends, and records that stretch as a run.
func (s *Service) repairOn(ctx context.Context, rep store.Repair) {
	runID, err := s.startRun(ctx, domainRunTargetID(rep.Domain), "repair")
	if err != nil {
		log.Printf("api: repair %s: could not start run record (continuing): %v", rep.Domain, err) //nolint:gosec // G706: domain is a fixed literal
	}
	status, why := "cancelled", ""
	defer func() {
		if runID == "" {
			return
		}
		if fErr := s.store.FinishRun(runID, status, "", 0, why); fErr != nil {
			log.Printf("api: repair %s: could not finish run record: %v", rep.Domain, fErr) //nolint:gosec // G706: domain is a fixed literal
		}
	}()
	for !repairWaits(rep.Stage) {
		next, err := s.repairStage(ctx, &rep)
		if ctx.Err() != nil {
			// Stopped by hand or by a restart: the stage stays, to be done again.
			if s.stopping() {
				why = store.ReasonShutdown
			}
			return
		}
		if err != nil {
			status, why = "failed", truncateRunErr(err)
			s.failRepair(ctx, rep, err)
			return
		}
		rep.Stage = next
		if err := s.store.SaveRepair(rep); err != nil {
			status, why = "failed", truncateRunErr(err)
			log.Printf("api: repair %s: %v", rep.Domain, err) //nolint:gosec // G706: domain is a fixed literal
			return
		}
	}
	status = "success"
	if rep.Stage == repairStuck {
		status, why = "failed", errStillDamaged.Error()
	}
	s.notifyRepair(ctx, rep)
}

func (s *Service) failRepair(ctx context.Context, rep store.Repair, err error) {
	log.Printf("api: repair %s: %s: %v", rep.Domain, rep.Stage, err) //nolint:gosec // G706: domain and stage are fixed literals
	rep.State.Error, rep.State.FailedAt, rep.Stage = truncateRunErr(err), rep.Stage, repairFailed
	if sErr := s.store.SaveRepair(rep); sErr != nil {
		log.Printf("api: repair %s: %v", rep.Domain, sErr) //nolint:gosec // G706: domain is a fixed literal
		return
	}
	s.notifyRepair(ctx, rep)
}

// repairStage does the work of the current stage and returns the next one.
func (s *Service) repairStage(ctx context.Context, rep *store.Repair) (string, error) {
	switch rep.Stage {
	case repairBackup:
		return repairPreview, s.repairBackupAll(ctx, rep)
	case repairCopy:
		// The copy waits for the section without an end, so it only begins once
		// the section is free and a stop is heard until then.
		unlock, err := s.lockForRepair(ctx, rep.Domain)
		if err != nil {
			return "", err
		}
		unlock()
		return repairVerify, s.ReplicateOffsite(ctx, rep.Domain)
	}
	next := ""
	err := s.holdingRepair(ctx, rep, func(ctx context.Context, eng repairEngine, targets []repairTarget) (err error) {
		next, err = s.repairRepos(ctx, rep, eng, targets)
		return err
	})
	return next, err
}

// repairRepos does a stage that works on the repositories themselves.
func (s *Service) repairRepos(ctx context.Context, rep *store.Repair, eng repairEngine, targets []repairTarget) (string, error) {
	offsite := isOffsiteSource(rep.Source)
	places := rep.State.Places
	switch rep.Stage {
	case repairIndex:
		for _, t := range targets {
			if err := eng.RepairIndex(ctx, t.ref.Loc, t.mode); err != nil {
				return "", err
			}
		}
		return repairRead, nil

	case repairRead, repairVerify:
		broken, err := s.readRepaired(ctx, places, eng, targets)
		switch {
		case err != nil:
			return "", err
		case !broken:
			s.repairedDrill(rep)
			s.dropPackCopies(rep.Domain, rep.Source)
			return repairDone, nil
		case rep.Stage == repairVerify:
			return repairStuck, nil
		case slices.ContainsFunc(places, func(p store.RepairPlace) bool { return len(p.Packs)+len(p.Snapshots) > 0 }):
			return repairAskRemove, nil
		case offsite:
			return repairPreview, nil
		}
		return repairBackup, nil

	case repairRemove:
		dir := s.packCopies(rep.Domain, rep.Source)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", err
		}
		for i, t := range targets {
			if err := eng.ForgetUnreadable(ctx, t.ref.Loc, places[i].Snapshots, t.mode); err != nil {
				return "", err
			}
			places[i].Snapshots = nil
			if err := eng.RepairPacks(ctx, t.ref.Loc, dir, places[i].Packs, t.mode); err != nil {
				return "", err
			}
			places[i].Packs = nil
		}
		if offsite {
			return repairPreview, nil
		}
		return repairBackup, nil

	case repairPreview:
		if _, err := previewTrim(ctx, places, eng, targets); err != nil {
			return "", err
		}
		switch {
		case slices.ContainsFunc(places, func(p store.RepairPlace) bool { return p.Shortened+p.Gone > 0 }):
			return repairAskTrim, nil
		case offsite:
			return repairCopy, nil
		}
		return repairVerify, nil

	case repairTrim:
		// Since the question more may have gone, or the storage may be out of
		// reach, and restic takes out whatever it cannot read.
		if worse, err := previewTrim(ctx, places, eng, targets); err != nil {
			return "", err
		} else if worse {
			return repairAskTrim, nil
		}
		for _, t := range targets {
			if _, err := eng.TrimSnapshots(ctx, t.ref.Loc, false, t.mode); err != nil {
				return "", err
			}
		}
		if offsite {
			return repairCopy, nil
		}
		return repairVerify, nil
	}
	return "", fmt.Errorf("unknown stage %q", rep.Stage)
}

// previewTrim notes what the last step would take out of each repository, and
// reports whether that is more than was noted before.
func previewTrim(ctx context.Context, places []store.RepairPlace, eng repairEngine, targets []repairTarget) (bool, error) {
	worse := false
	for i, t := range targets {
		trim, err := eng.TrimSnapshots(ctx, t.ref.Loc, true, t.mode)
		if err != nil {
			return false, err
		}
		p := &places[i]
		worse = worse || len(trim.Shortened) > p.Shortened || len(trim.Gone) > p.Gone || len(trim.Lost) > len(p.Lost)+p.LostMore
		p.Shortened, p.Gone = len(trim.Shortened), len(trim.Gone)
		p.Lost = trim.Lost[:min(len(trim.Lost), maxLostNamed)]
		p.LostMore = len(trim.Lost) - len(p.Lost)
	}
	return worse, nil
}

// readRepaired reads the repositories completely and notes what each has lost.
// It reports whether any is damaged.
func (s *Service) readRepaired(ctx context.Context, places []store.RepairPlace, eng repairEngine, targets []repairTarget) (bool, error) {
	broken := false
	for i, t := range targets {
		err := eng.CheckAllData(ctx, t.ref.Loc, t.mode)
		found := restic.DamageOf(err)
		places[i].Packs, places[i].Snapshots = found.Packs, found.Snapshots
		if err == nil {
			continue
		}
		if !restic.FoundDamage(err) {
			return false, err
		}
		broken = true
	}
	return broken, nil
}

// holdingRepair runs work with the sections that write to the repositories
// under repair held, and with the repair's progress on the page.
func (s *Service) holdingRepair(ctx context.Context, rep *store.Repair, work func(context.Context, repairEngine, []repairTarget) error) (err error) {
	eng, ok := engineAs[repairEngine](s.engine)
	if !ok {
		return errors.New("this build of restic cannot repair")
	}
	domains, err := s.repairDomains(rep.Domain, rep.Source)
	if err != nil {
		return err
	}
	for _, d := range domains {
		unlock, err := s.lockForRepair(ctx, d)
		if err != nil {
			return err
		}
		defer unlock()
	}
	targets, err := s.repairTargets(ctx, rep.Domain, rep.Source)
	if err != nil {
		return err
	}
	if !slices.EqualFunc(targets, rep.State.Places, func(t repairTarget, p store.RepairPlace) bool { return t.ref.Loc == p.Loc }) {
		return errors.New("the storage locations of this section have changed since the repair began. End it and start again")
	}
	key := "repair:" + rep.Domain
	_, startedAt := s.progBegin(ctx, key, "maintenance")
	defer func() { s.progEnd(key, "maintenance", err == nil, startedAt) }()
	ctx, stopCounting := s.progCounted(ctx, key, startedAt)
	defer stopCounting()
	for _, t := range targets {
		s.unlockStale(ctx, t.ref.Loc, t.mode)
	}
	defer func() {
		for _, t := range targets {
			makeLocalRepoReadable(t.ref.Loc, s.cfg.DataDir)
		}
	}()
	return work(ctx, eng, targets)
}

// lockForRepair waits for a section to be free, until the repair is stopped.
func (s *Service) lockForRepair(ctx context.Context, domain string) (func(), error) {
	defer s.wantDomain(domain)()
	s.stopFollowUp(domain)
	for {
		if unlock, ok := s.takeDomainLock(domain, "repair"); ok {
			return unlock, nil
		}
		if err := repairPause(ctx); err != nil {
			return nil, err
		}
	}
}

// repairBackupAll backs up every entry that has backups in the sections under
// repair, which stores the lost pieces again, and names those it failed for.
func (s *Service) repairBackupAll(ctx context.Context, rep *store.Repair) error {
	domains, err := s.repairDomains(rep.Domain, rep.Source)
	if err != nil {
		return err
	}
	var parts []selectionPart
	names := map[string]string{}
	for _, d := range domains {
		part, err := s.repairEntries(ctx, d, names)
		if err != nil {
			return err
		}
		if len(part.Keys) > 0 {
			parts = append(parts, part)
		}
	}
	rep.State.NotBackedUp = nil
	if len(parts) == 0 {
		return nil
	}
	since := time.Now().Unix()
	for {
		_, started, err := s.StartBackupSelection(ctx, parts)
		if err != nil && !refusedAsBusy(err) {
			return err
		}
		if started {
			break
		}
		if err := repairPause(ctx); err != nil {
			return err
		}
	}
	for s.selectionActive.Load() || s.batchActive.Load() {
		if err := repairPause(ctx); err != nil {
			return err
		}
	}
	for id, name := range names {
		run, err := s.store.LastSuccessfulBackup(id)
		if err != nil {
			return err
		}
		if run == nil || run.StartedAt < since {
			rep.State.NotBackedUp = append(rep.State.NotBackedUp, name)
		}
	}
	slices.Sort(rep.State.NotBackedUp)
	return nil
}

func repairPause(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(repairPoll):
		return nil
	}
}

// repairEntries are the entries of a section that were backed up before and
// still exist, with their name under the id their runs carry.
func (s *Service) repairEntries(ctx context.Context, domain string, names map[string]string) (selectionPart, error) {
	p := selectionPart{}
	add := func(id, key, name string) error {
		run, err := s.store.LastSuccessfulBackup(id)
		if err == nil && run != nil {
			p.Keys = append(p.Keys, key)
			names[id] = name
		}
		return err
	}
	switch domain {
	case "containers":
		p.Kind = "container"
		infos, err := s.docker.List(ctx)
		if err != nil {
			return p, err
		}
		live := map[string]bool{}
		for _, c := range infos {
			live[c.Name] = true
		}
		targets, err := s.store.ListTargets()
		if err != nil {
			return p, err
		}
		for _, t := range targets {
			if live[t.ContainerName] {
				if err := add(t.ID, t.ContainerName, t.ContainerName); err != nil {
					return p, err
				}
			}
		}
	case "vms":
		p.Kind = "vm"
		infos, err := s.virsh.List(ctx)
		if err != nil {
			return p, err
		}
		live := map[string]bool{}
		for _, v := range infos {
			live[v.Name] = true
		}
		vms, err := s.store.ListVMTargets()
		if err != nil {
			return p, err
		}
		for _, v := range vms {
			if live[v.Name] {
				if err := add(v.ID, v.Name, v.Name); err != nil {
					return p, err
				}
			}
		}
	case "files":
		p.Kind = "files"
		sets, err := s.store.ListFileSets()
		if err != nil {
			return p, err
		}
		for _, f := range sets {
			if err := add(f.ID, f.ID, f.Name); err != nil {
				return p, err
			}
		}
	case zfsDomain:
		p.Kind = "zfs"
		datasets, err := s.store.ListZFSDatasets()
		if err != nil {
			return p, err
		}
		for _, d := range datasets {
			if err := add(d.ID, d.ID, d.Dataset); err != nil {
				return p, err
			}
		}
	case "flash":
		p.Kind = "flash"
		return p, add(store.FlashTargetID, "flash", "flash")
	case "config":
		p.Kind = "config"
		return p, add(store.ConfigTargetID, "config", "config")
	}
	return p, nil
}

// repairedDrill records the clean read, which takes the red mark off the
// section.
func (s *Service) repairedDrill(rep *store.Repair) {
	rec := store.RestoreDrill{Domain: rep.Domain, Source: rep.Source, Kind: "subset", At: time.Now().Unix(), OK: true}
	if t, err := s.repairOffsiteTarget(rep); err == nil {
		rec.OffsiteTargetID = t
	}
	if err := s.recordDrill(rec); err != nil {
		log.Printf("api: repair %s: record the clean check: %v", rep.Domain, err) //nolint:gosec // G706: domain is a fixed literal
	}
}

func (s *Service) repairOffsiteTarget(rep *store.Repair) (string, error) {
	if !isOffsiteSource(rep.Source) {
		return "", nil
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return "", err
	}
	t, err := s.offsiteTargetForSource(settings, rep.Domain, rep.Source)
	return t.ID, err
}

// packCopies is where restic leaves a copy of each damaged pack it removes,
// until the repair ends well.
func (s *Service) packCopies(domain, source string) string {
	return filepath.Join(s.cfg.DataDir, "repair", domain+"-"+strings.NewReplacer(":", "-", "/", "-").Replace(source))
}

func (s *Service) dropPackCopies(domain, source string) {
	if err := os.RemoveAll(s.packCopies(domain, source)); err != nil {
		log.Printf("api: repair %s: remove the copies of the damaged files: %v", domain, err) //nolint:gosec // G706: domain is a fixed literal
	}
}

// notifyRepair tells that a repair needs an answer or has ended.
func (s *Service) notifyRepair(ctx context.Context, rep store.Repair) {
	c, err := s.NotifyConfig()
	if err != nil || !c.Active() || s.stopping() {
		return
	}
	title, msg := "BombVault: the repair needs your answer", ""
	switch rep.Stage {
	case repairAskRemove:
		msg = fmt.Sprintf("The repair of %s found damaged files. Open BombVault to see what it wants to remove.", rep.Domain)
	case repairAskTrim:
		msg = fmt.Sprintf("The repair of %s cannot bring some files back. Open BombVault to see which ones before they are removed from old backups.", rep.Domain)
	case repairDone:
		title, msg = "BombVault: repair finished", fmt.Sprintf("The backups of %s are whole again.", rep.Domain)
	case repairStuck:
		title, msg = "BombVault: repair finished with errors", fmt.Sprintf("The backups of %s still have damage. Set up a new storage location and back up there.", rep.Domain)
	default:
		title, msg = "BombVault: repair stopped", fmt.Sprintf("The repair of %s stopped: %s", rep.Domain, errcode.Explain(rep.State.Error))
	}
	notify.Send(ctx, c, rep.Domain, notify.Event{Title: title, Message: msg})
}

// repairView is a repair as the page shows it.
type repairView struct {
	Domain string `json:"domain"`
	Source string `json:"source"`
	// Place is the off-site target's name, empty for the section's own storage.
	Place string `json:"place"`
	Stage string `json:"stage"`
	// Running says that it works right now. A stage that is work and does not
	// run was broken off by a restart.
	Running   bool  `json:"running"`
	StartedAt int64 `json:"startedAt"`
	// Packs and Snapshots count what the next step removes.
	Packs     int `json:"packs"`
	Snapshots int `json:"snapshots"`
	// Shortened, Gone and Lost are what old backups lose for good.
	Shortened   int      `json:"shortened"`
	Gone        int      `json:"gone"`
	Lost        []string `json:"lost"`
	LostMore    int      `json:"lostMore"`
	NotBackedUp []string `json:"notBackedUp"`
	Error       string   `json:"error,omitempty"`
	ErrorCode   string   `json:"errorCode,omitempty"`
	FailedAt    string   `json:"failedAt,omitempty"`
}

// Repairs lists the repairs that are going on or ended without being put away.
func (s *Service) Repairs() ([]repairView, error) {
	reps, err := s.store.Repairs()
	if err != nil {
		return nil, err
	}
	out := make([]repairView, 0, len(reps))
	for _, rep := range reps {
		s.repairMu.Lock()
		running := s.repairs[repairKey(rep.Domain, rep.Source)] != nil
		s.repairMu.Unlock()
		v := repairView{
			Domain: rep.Domain, Source: rep.Source, Stage: rep.Stage, Running: running, StartedAt: rep.StartedAt,
			Place: s.placeName(rep.Domain, rep.Source), FailedAt: rep.State.FailedAt, Lost: []string{}, NotBackedUp: append([]string{}, rep.State.NotBackedUp...),
			Error: rep.State.Error, ErrorCode: errcode.Classify(rep.State.Error),
		}
		for _, p := range rep.State.Places {
			v.Packs += len(p.Packs)
			v.Snapshots += len(p.Snapshots)
			v.Shortened += p.Shortened
			v.Gone += p.Gone
			for _, file := range p.Lost {
				v.Lost = append(v.Lost, hostfs.Native(s.toHostPath(file)))
			}
			v.LostMore += p.LostMore
		}
		out = append(out, v)
	}
	return out, nil
}

// damagedPlace is a section at a source whose last check found damage that a
// repair can work on.
type damagedPlace struct {
	Domain string `json:"domain"`
	Source string `json:"source"`
	// Name is the off-site target's, empty for the section's own storage.
	Name string `json:"name"`
}

// placeName is the name of the off-site target a source addresses, or empty.
func (s *Service) placeName(domain, source string) string {
	settings, err := s.store.GetSettings()
	if err != nil {
		return ""
	}
	t, err := s.offsiteTargetForSource(settings, domain, source)
	if err != nil {
		return ""
	}
	return scrubSafeName(t.Name)
}

// Repairable lists the places a repair can be started for.
func (s *Service) Repairable() ([]damagedPlace, error) {
	keys, err := s.store.ListRestoreDrillKeys()
	if err != nil {
		return nil, err
	}
	out := []damagedPlace{}
	for _, k := range keys {
		p := damagedPlace{Domain: k.Domain, Source: k.Source, Name: s.placeName(k.Domain, k.Source)}
		if k.Kind != "subset" || slices.ContainsFunc(out, func(o damagedPlace) bool { return o.Domain == p.Domain && o.Source == p.Source }) {
			continue
		}
		last, ok, err := s.store.LatestRestoreDrillKind(k.Domain, k.Source, k.Kind)
		if err != nil {
			return nil, err
		}
		if !ok || last.OK || !slices.Contains([]string{errcode.RepoDamaged, errcode.SnapshotDamaged}, errcode.Classify(last.Detail)) {
			continue
		}
		settings, repos, _, err := s.domainReposForOp(k.Domain, k.Source)
		if err != nil {
			continue
		}
		if _, err := s.repairable(settings, k.Domain, k.Source, repos); err != nil {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

// handleRepairs lists the repairs and the places one can be started for.
// GET /api/repair
func (h *Handler) handleRepairs(w http.ResponseWriter, _ *http.Request) {
	reps, err := h.svc.Repairs()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	damaged, err := h.svc.Repairable()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"repairs": reps, "damaged": damaged}))
}

// handleStartRepair starts a repair, or answers the question one waits with.
// POST /api/repair/{domain}?source=  body {answer: "" | remove | backup | trim | again}
func (h *Handler) handleStartRepair(w http.ResponseWriter, r *http.Request) {
	domain, ok := h.repairDomainParam(w, r)
	if !ok {
		return
	}
	var body struct {
		Answer string `json:"answer"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	var err error
	if body.Answer == "" {
		err = h.svc.StartRepair(r.Context(), domain, sourceParam(r))
	} else {
		err = h.svc.AnswerRepair(domain, sourceParam(r), body.Answer)
	}
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}

// handleStopRepair ends a repair or puts a finished one away.
// DELETE /api/repair/{domain}?source=
func (h *Handler) handleStopRepair(w http.ResponseWriter, r *http.Request) {
	domain, ok := h.repairDomainParam(w, r)
	if !ok {
		return
	}
	if err := h.svc.StopRepair(domain, sourceParam(r)); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}

// repairDomainParam is the section of a request that changes a repair, which
// takes a sign-in because a repair deletes backups.
func (h *Handler) repairDomainParam(w http.ResponseWriter, r *http.Request) (string, bool) {
	domain := r.PathValue("domain")
	switch domain {
	case "containers", "vms", "flash", "files", zfsDomain, "config":
		return domain, h.requireSignIn(w, r, "repairing backups")
	}
	writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "unknown domain"})
	return "", false
}
