package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"database/sql"

	"github.com/junkerderprovinz/bombvault/internal/errcode"
	"github.com/junkerderprovinz/bombvault/internal/notify"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/schedule"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// Pulling fetches snapshots from another instance's repository into this one.
// It is off-site replication with the ends swapped, the same restic copy, so a
// box can fetch a neighbour's backups without the neighbour configuring
// anything or even being awake.
//
// The source belongs to somebody else and is only read: RepoOpens and Copy's
// source argument are the only engine calls that reach it, never EnsureRepo,
// Unlock, Forget or Prune. A lock on it usually means its owner is backing up.
//
// The two ends have different passwords, because each instance derives its own
// from its APP_KEY, and restic.Mode.From carries the source's. The source's
// password arrives over the pairing group; its APP_KEY never does.

// pullOpen resolves a pull source's location and opens it read-only, returning
// the location and the mode to read it with. It follows receiverOpen and adds
// what the foreign-restore path has on top: no ambient credentials and no
// rclone location.
func (s *Service) pullOpen(ctx context.Context, ps store.PullSource, settings store.Settings) (string, restic.Mode, error) {
	loc := strings.TrimSpace(ps.Repo)
	if loc == "" {
		return "", restic.Mode{}, errors.New("missing repository location")
	}
	if isRcloneLocation(loc) {
		// rclone reads its remotes from this instance's config file, so an
		// operator-supplied rclone location would authenticate with our secrets.
		return "", restic.Mode{}, errors.New("an rclone: location cannot be a pull source, because rclone would use THIS instance's remotes to reach it. Use the repository's own address (rest:, s3:, sftp: or b2:) with its own credentials")
	}
	// As in receiverOpen: an absolute path inside the host mount is used as is,
	// anything else goes through resolveRepo, whose error suggests the relative
	// path to type instead.
	var repo string
	mountRoot := path.Clean(filepath.ToSlash(s.cfg.HostMountRoot))
	inMount := mountRoot != "." && mountRoot != "/" &&
		strings.HasPrefix(path.Clean(filepath.ToSlash(loc)), mountRoot+"/")
	if !restic.IsRemoteRepo(loc) && inMount {
		repo = loc
	} else {
		resolved, err := s.resolveRepo(loc)
		if err != nil {
			return "", restic.Mode{}, err
		}
		repo = resolved
	}

	password, err := s.openResticPassword(ps.ResticPasswordEnc)
	if err != nil {
		return "", restic.Mode{}, err
	}

	// The source's own backend credentials, never this box's. Without a
	// credential set Env stays empty; unlike an off-site target, which is ours,
	// a source does not borrow the shared ones, not even when its own is gone.
	var env []string
	if ref := strings.TrimSpace(ps.CredsRef); ref != "" {
		c, err := s.savedSignIn(settings, ref)
		if errors.Is(err, errUnknownSignIn) {
			return "", restic.Mode{}, errors.New("the saved sign-in this source used is gone, pick another one for it")
		}
		if err != nil {
			return "", restic.Mode{}, err
		}
		env = cloudEnv(c)
	}

	base := restic.Mode{NoLock: true, NoAmbientCreds: true, Env: env}
	encMode := base
	encMode.Encrypted = true
	encMode.Password = password
	mode, err := s.openOthersRepo(ctx, repo, encMode, base, "pull source")
	if err != nil {
		return "", restic.Mode{}, err
	}
	return repo, mode, nil
}

// pulledRepo is the repository a source's snapshots land first: one of its own
// inside the domain's location. restic copy keeps each snapshot's host and
// tags, so in the domain's own repository a neighbour's container:plex or flash
// would be the same item as this box's: retention would age the two as one and
// a restore could pick the neighbour's.
func pulledRepo(domainRepo, sourceID string) string {
	if restic.IsRemoteRepo(domainRepo) {
		return strings.TrimRight(domainRepo, "/") + "/pulled/" + sourceID
	}
	return filepath.Join(domainRepo, "pulled", sourceID)
}

// pullLanding is the repository a source's snapshots land in and the mode to
// reach it. Once it has one, that stays when the domain's own folder moves, or
// the next pull would copy everything again. It follows the folder only when
// the old one is gone for certain.
func (s *Service) pullLanding(ctx context.Context, ps store.PullSource, settings store.Settings, domain, domainRepo string) (string, restic.Mode) {
	here := pulledRepo(domainRepo, ps.ID)
	if ps.Landing == "" || ps.Landing == here {
		return here, s.primaryModeFor(settings, domain, here)
	}
	mode := s.primaryModeFor(settings, domain, ps.Landing)
	if restic.IsRemoteRepo(ps.Landing) {
		mode = s.formerLandingMode(settings, domain, ps.Landing, mode)
	}
	if err := s.engine.RepoOpensErr(ctx, ps.Landing, mode); err != nil && isRepoDefinitelyAbsent(err) {
		return here, s.primaryModeFor(settings, domain, here)
	}
	return ps.Landing, mode
}

// formerLandingMode signs in with what the former own folder a landing lies in
// used, since the section's sign-in belongs to the folder it has now.
func (s *Service) formerLandingMode(settings store.Settings, domain, landing string, fallback restic.Mode) restic.Mode {
	former, err := s.store.FormerOwnFolders(domain)
	if err != nil {
		return fallback
	}
	for _, f := range former {
		if strings.HasPrefix(landing, strings.TrimRight(f.Repo, "/")+"/pulled/") {
			return s.formerOwnFolderMode(settings, domain, f)
		}
	}
	return fallback
}

// errPullBusy refuses a second pull of a source while one runs. Both would
// copy the same snapshots, and each takes the other's locks on dest for stale.
var errPullBusy = errors.New("this source is being pulled already")

func (s *Service) claimPull(id string) bool {
	s.pullMu.Lock()
	defer s.pullMu.Unlock()
	if s.pulling[id] {
		return false
	}
	if s.pulling == nil {
		s.pulling = map[string]bool{}
	}
	s.pulling[id] = true
	return true
}

func (s *Service) releasePull(id string) {
	s.pullMu.Lock()
	delete(s.pulling, id)
	s.pullMu.Unlock()
}

// PullFromSource runs one pull and records its verdict. It returns how many
// snapshots the copy was asked to carry. A pull refused because another one
// runs records nothing.
func (s *Service) PullFromSource(ctx context.Context, ps store.PullSource) (int, error) {
	if !s.claimPull(ps.ID) {
		return 0, errPullBusy
	}
	defer s.releasePull(ps.ID)
	n, err := s.pullFromSource(ctx, ps)
	// A pull a stop cut off says nothing about the source, and as a failure it
	// would mute the alert of the next real one.
	if err != nil && ctx.Err() != nil {
		return n, err
	}
	ok := sql.NullBool{Bool: err == nil, Valid: true}
	msg := ""
	if err != nil {
		msg = scrubError(err)
	}
	if rErr := s.store.UpdatePullSourceResult(ps.ID, time.Now().Unix(), ok, msg, n); rErr != nil {
		log.Printf("api: pull source %s: could not record the result: %v", ps.ID, rErr) //nolint:gosec // G706: ps.ID is an opaque store-generated id
	}
	if err != nil {
		s.reportPullFailure(ctx, ps, err, msg)
	}
	return n, err
}

// reportPullFailure puts a failed pull in the activity log and alerts once when
// a source goes from working to failing. A source that is not there before its
// first pull is the normal setup order: the other instance has not made its
// first copy yet, and the source's card says so.
func (s *Service) reportPullFailure(ctx context.Context, ps store.PullSource, err error, msg string) {
	everWorked := ps.LastPullOK.Valid && ps.LastPullOK.Bool
	if !everWorked && errors.As(err, new(notThereYetError)) {
		return
	}
	s.recordDomainRunOf(strings.TrimSpace(ps.Domain), "pull", false, msg, ps.Name, "")
	if ps.LastPullOK.Valid && !ps.LastPullOK.Bool {
		return
	}
	c, cErr := s.NotifyConfig()
	if cErr != nil {
		log.Printf("api: pull source %s: read notify config: %v", ps.ID, cErr) //nolint:gosec // G706: ps.ID is an opaque store-generated id
		return
	}
	if !c.Active() {
		return
	}
	text := fmt.Sprintf("Pull from %s failed: %s", ps.Name, errcode.Explain(msg))
	notify.Send(notify.WithHealthchecksSuppressed(ctx), c, "pull", notify.Event{Title: "BombVault: pull failed", Message: text})
}

func (s *Service) pullFromSource(ctx context.Context, ps store.PullSource) (int, error) {
	domain := strings.TrimSpace(ps.Domain)
	if domain == "" {
		return 0, errors.New("this pull source names no domain, so there is nowhere for its snapshots to land")
	}
	// Earlier pulls are moved first, so a source that is out of reach or no
	// longer lets this box fetch still has them taken out.
	s.settleEarlierPulls(ctx, ps, false)
	if err := s.fetcherRoleOpen(ps.MemberID, domain); err != nil {
		return 0, err
	}
	settings, domainRepo, err := s.domainRepoSource(domain, "local")
	if err != nil {
		return 0, fmt.Errorf("resolve the local %s repository: %w", domain, err)
	}
	src, srcMode, err := s.pullOpen(ctx, ps, settings)
	if err != nil {
		return 0, err
	}

	// From here on only dest is written. The source appears twice more: in the
	// listing, which is read-only by mode, and as Copy's source argument.
	dest, destMode := s.pullLanding(ctx, ps, settings, domain, domainRepo)
	if err := s.EnsureRepo(ctx, dest, destMode); err != nil {
		return 0, fmt.Errorf("ensure the local %s repository: %w", domain, err)
	}
	if dest != ps.Landing {
		if err := s.store.SetPullSourceLanding(ps.ID, dest); err != nil {
			return 0, fmt.Errorf("record where the source's snapshots lie: %w", err)
		}
	}
	// dest lies inside the domain's repository, whose own relax pass waits for
	// the domain's next backup.
	defer makeLocalRepoReadable(dest, s.cfg.DataDir)
	// This pull is the only writer of dest, so a lock left behind is stale.
	// listSnapshots leaves the source's locks alone because its mode sets NoLock.
	// A remote dest is unlocked only when a lock stops the copy, since every
	// call to it is billed.
	if !restic.IsRemoteRepo(dest) {
		s.unlockStale(ctx, dest, destMode)
	}

	srcSnaps, err := s.listSnapshots(ctx, src, srcMode)
	if err != nil {
		return 0, fmt.Errorf("list the source's snapshots: %w", err)
	}
	if len(srcSnaps) == 0 {
		return 0, nil
	}
	dstSnaps, err := s.listSnapshots(ctx, dest, destMode)
	if err != nil {
		return 0, fmt.Errorf("list what was pulled here before: %w", err)
	}
	pending := len(restic.PendingCopyIDs(srcSnaps, dstSnaps))
	if pending == 0 {
		// Nothing new is the ordinary outcome between two backups, not a failure.
		s.movePullLeftovers(ctx, ps, settings, domain, domainRepo, dest, destMode, srcSnaps, true)
		return 0, nil
	}

	// The copy carries the destination's mode with the source's credentials
	// attached. No snapshot ids are passed: restic compares full metadata and
	// decides what moves, so pending is only for display.
	copyDest, copySrc, env, err := copyAccess(dest, destMode.Env, src, srcMode.Env)
	if err != nil {
		return 0, err
	}
	copyMode := destMode
	copyMode.From = &restic.From{Encrypted: srcMode.Encrypted, Password: srcMode.Password, NoLock: true}
	copyMode.Env = env
	// Only a destination behind an rclone remote reads this box's rclone config.
	copyMode.NoAmbientCreds = repoScheme(dest) != "rclone"
	lim := restic.Limits{DownloadKBps: ps.LimitDownload, UploadKBps: ps.LimitUpload}
	if err := s.retryAfterUnlock(ctx, dest, destMode, func() error { return s.engine.Copy(ctx, copyDest, copySrc, nil, lim, copyMode) }); err != nil {
		return 0, fmt.Errorf("copy from the source: %w", err)
	}
	s.movePullLeftovers(ctx, ps, settings, domain, domainRepo, dest, destMode, srcSnaps, true)
	return pending, nil
}

// settleEarlierPulls moves what pulls of ps left in the domain's own
// repository before the source had one of its own. reach lets it read what
// the source holds, which is how most of them are told apart from this box's
// own; it is read only, and only while the source lets this box fetch.
func (s *Service) settleEarlierPulls(ctx context.Context, ps store.PullSource, reach bool) {
	if moved, err := s.store.PullLeftoversMoved(ps.ID); err != nil || moved {
		return
	}
	domain := strings.TrimSpace(ps.Domain)
	settings, domainRepo, err := s.domainRepoSource(domain, "local")
	if err != nil {
		log.Printf("api: pull %s: earlier pulls stay in the %s repository for now: %v", ps.ID, domain, err) //nolint:gosec // G706: ps.ID is an opaque store-generated id, domain comes from a fixed set
		return
	}
	dest, destMode := s.pullLanding(ctx, ps, settings, domain, domainRepo)
	if err := s.EnsureRepo(ctx, dest, destMode); err != nil {
		log.Printf("api: pull %s: earlier pulls stay in the %s repository for now: %v", ps.ID, domain, err) //nolint:gosec // G706: see above
		return
	}
	var held []restic.Snapshot
	final := false
	if reach {
		held, final = s.sourceListing(ctx, ps, settings)
	}
	s.movePullLeftovers(ctx, ps, settings, domain, domainRepo, dest, destMode, held, final)
}

// sourceListing is what the source holds now, and whether it could be read.
func (s *Service) sourceListing(ctx context.Context, ps store.PullSource, settings store.Settings) ([]restic.Snapshot, bool) {
	fail := func(err error) ([]restic.Snapshot, bool) {
		log.Printf("api: pull %s: earlier pulls are told apart without the source's listing for now: %v", ps.ID, err) //nolint:gosec // G706: ps.ID is an opaque store-generated id
		return nil, false
	}
	if err := s.fetcherRoleOpen(ps.MemberID, strings.TrimSpace(ps.Domain)); err != nil {
		return fail(err)
	}
	src, mode, err := s.pullOpen(ctx, ps, settings)
	if err != nil {
		return fail(err)
	}
	snaps, err := s.listSnapshots(ctx, src, mode)
	if err != nil {
		return fail(err)
	}
	return snaps, true
}

// pullReachEvery spaces the reads of a source for its earlier pulls outside a
// pull, so a source that does not answer does not slow every backup of its
// domain.
const pullReachEvery = 24 * time.Hour

// pullReachDue reports whether source id may be read for its earlier pulls
// now, and counts this as its read.
func (s *Service) pullReachDue(id string) bool {
	s.pullMu.Lock()
	defer s.pullMu.Unlock()
	if last, ok := s.pullReached[id]; ok && time.Since(last) < pullReachEvery {
		return false
	}
	if s.pullReached == nil {
		s.pullReached = map[string]time.Time{}
	}
	s.pullReached[id] = time.Now()
	return true
}

// settleAllEarlierPulls settles the earlier pulls of every source, also with
// Pull switched off, since they sit in this box's own repositories either way.
func (s *Service) settleAllEarlierPulls(ctx context.Context) {
	sources, err := s.store.ListPullSources()
	if err != nil {
		log.Printf("api: pull: earlier pulls stay where they are for now: %v", err)
		return
	}
	for _, ps := range sources {
		if s.claimPull(ps.ID) {
			s.settleEarlierPulls(ctx, ps, s.pullReachDue(ps.ID))
			s.releasePull(ps.ID)
		}
	}
}

// settlePullsBefore settles the earlier pulls of domain's sources when repo is
// the repository they landed in, so retention does not age the neighbour's
// snapshots together with this box's own.
func (s *Service) settlePullsBefore(ctx context.Context, domain, repo string) {
	sources, err := s.store.ListPullSources()
	if err != nil {
		return
	}
	landing := ""
	for _, ps := range sources {
		if strings.TrimSpace(ps.Domain) != domain {
			continue
		}
		if moved, err := s.store.PullLeftoversMoved(ps.ID); err != nil || moved {
			continue
		}
		if landing == "" {
			if _, landing, err = s.domainRepoSource(domain, "local"); err != nil {
				return
			}
		}
		if landing != repo || !s.claimPull(ps.ID) {
			continue
		}
		s.settleEarlierPulls(ctx, ps, s.pullReachDue(ps.ID))
		s.releasePull(ps.ID)
	}
}

// movePullLeftovers takes the snapshots that pulls wrote into the domain's own
// repository, before a source had one of its own, out of it. Only those it can
// tie to the source move: one whose copy is in the source's repository here is
// forgotten, one the source still holds (held) is copied there first. A copy
// whose original is gone everywhere looks the same as a backup of this box that
// was tagged or moved and whose runs went with its entry, so it stays. A
// failure is logged and tried again later. final says that nothing more can be
// learned about the source, so whatever could not be tied to it stays for
// good.
func (s *Service) movePullLeftovers(ctx context.Context, ps store.PullSource, settings store.Settings, domain, domainRepo, dest string, destMode restic.Mode, held []restic.Snapshot, final bool) {
	moved, err := s.store.PullLeftoversMoved(ps.ID)
	if err != nil || moved {
		return
	}
	fail := func(what string, err error) {
		log.Printf("api: pull %s: could not move earlier pulls out of the %s repository, %s: %v", ps.ID, domain, what, err) //nolint:gosec // G706: ps.ID is an opaque store-generated id, domain comes from a fixed set
	}
	own, err := s.store.RunSnapshotIDs()
	if err != nil {
		fail("reading this box's runs", err)
		return
	}
	primaryMode := s.primaryModeFor(settings, domain, domainRepo)
	primary, err := s.listSnapshots(ctx, domainRepo, primaryMode)
	if err != nil {
		fail("listing it", err)
		return
	}
	landed, err := s.listSnapshots(ctx, dest, destMode)
	if err != nil {
		fail("listing the source's repository here", err)
		return
	}
	forget, carry, unknown := pullLeftovers(primary, landed, held, own)
	if len(carry) > 0 {
		copyMode := destMode
		copyMode.From = &restic.From{Encrypted: primaryMode.Encrypted, Password: primaryMode.Password, NoLock: true}
		copyDest, copySrc, env, err := copyAccess(dest, destMode.Env, domainRepo, primaryMode.Env)
		if err != nil {
			fail("reaching both repositories", err)
			return
		}
		copyMode.Env = env
		copyMode.NoAmbientCreds = repoScheme(dest) != "rclone"
		err = s.retryAfterUnlock(ctx, dest, destMode, func() error {
			return s.engine.Copy(ctx, copyDest, copySrc, carry, restic.Limits{}, copyMode)
		})
		makeLocalRepoReadable(dest, s.cfg.DataDir)
		if err != nil {
			fail("copying them to the source's repository", err)
			return
		}
		forget = append(forget, carry...)
	}
	if len(forget) > 0 {
		if err := s.retryAfterUnlock(ctx, domainRepo, primaryMode, func() error {
			return s.engine.Forget(ctx, domainRepo, forget, false, primaryMode)
		}); err != nil {
			fail("forgetting them", err)
			return
		}
		log.Printf("api: pull %s: moved %d earlier pulled snapshots out of the %s repository", ps.ID, len(forget), domain) //nolint:gosec // G706: see above
	}
	if unknown > 0 {
		if !final {
			return
		}
		log.Printf("api: pull %s: %d copies in the %s repository could not be tied to the source and stay", ps.ID, unknown, domain) //nolint:gosec // G706: see above
	}
	if err := s.store.SetPullLeftoversMoved(ps.ID, true); err != nil {
		fail("recording it", err)
	}
}

// pullLeftovers sorts the copies (restic gives every copy an original) in the
// domain's own repository that this box never recorded making itself. forget
// are those the source's repository here holds by now, carry those the source
// itself holds, and unknown counts the rest. Mutual pulls can put a snapshot
// of this box into the source, and the run history keeps that one.
func pullLeftovers(primary, landed, held []restic.Snapshot, own map[string]bool) (forget, carry []string, unknown int) {
	here, there := identities(landed), identities(held)
	for _, sn := range primary {
		if sn.Original == "" || own[sn.ID] || own[sn.Original] {
			continue
		}
		switch id := restic.Identity(sn); {
		case here[id]:
			forget = append(forget, sn.ID)
		case there[id]:
			carry = append(carry, sn.ID)
		default:
			unknown++
		}
	}
	return forget, carry, unknown
}

func identities(snaps []restic.Snapshot) map[string]bool {
	out := make(map[string]bool, len(snaps))
	for _, sn := range snaps {
		out[restic.Identity(sn)] = true
	}
	return out
}

// copyAccess fits the sign-ins of both ends of a restic copy into its one
// process. Each end brings only what its own backend reads. restic hands the
// S3 and rest-server variables to both repositories, so when both ends are S3
// or both are rest-servers and they do not share a sign-in, each signs in
// through its own address, and neither login reaches the other server.
func copyAccess(dest string, destEnv []string, src string, srcEnv []string) (copyDest, copySrc string, env []string, err error) {
	destEnv, srcEnv = ownBackendEnv(dest, destEnv), ownBackendEnv(src, srcEnv)
	if joined, ok := bothSignIns(dest, destEnv, src, srcEnv); ok {
		return dest, src, joined, nil
	}
	c := credsInEnv(srcEnv)
	if repoScheme(src) == "s3" {
		// An rclone remote without keys reads the bucket anonymously.
		var rcloneEnv []string
		if copySrc, rcloneEnv, err = s3ThroughRclone(src, c); err != nil {
			return "", "", nil, err
		}
		return dest, copySrc, append(destEnv, rcloneEnv...), nil
	}
	d := credsInEnv(destEnv)
	if copyDest, err = restWithLogin(dest, d.RESTUser, d.RESTPassword); err != nil {
		return "", "", nil, err
	}
	if copySrc, err = restWithLogin(src, c.RESTUser, c.RESTPassword); err != nil {
		return "", "", nil, err
	}
	env = slices.DeleteFunc(destEnv, func(kv string) bool { return strings.HasPrefix(kv, backendEnvPrefix["rest"]) })
	return copyDest, copySrc, env, nil
}

// pullDue reports whether a source has a pull to run at now. One that has not
// run yet waits for its first fire after it was saved.
func pullDue(ps store.PullSource, now time.Time) bool {
	cad, err := schedule.ParseCadence(ps.Cadence)
	if err != nil {
		return false
	}
	last := time.Unix(max(ps.LastPullAt, ps.CreatedAt), 0)
	if ps.LastPullOK.Valid && !ps.LastPullOK.Bool {
		return cad.RetryDue(last, now)
	}
	return cad.FireDue(last, now)
}

// NextPull is when the soonest enabled source comes up next.
func (s *Service) NextPull(now time.Time) (time.Time, bool) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return time.Time{}, false
	}
	sources, err := s.store.ListPullSources()
	if err != nil {
		return time.Time{}, false
	}
	var soonest time.Time
	for _, ps := range sources {
		cad, err := schedule.ParseCadence(ps.Cadence)
		if err != nil || !ps.Enabled || !pullsFrom(settings, ps) {
			continue
		}
		if next, ok := cad.NextDue(time.Unix(max(ps.LastPullAt, ps.CreatedAt), 0), now); ok && (soonest.IsZero() || next.Before(soonest)) {
			soonest = next
		}
	}
	return soonest, !soonest.IsZero()
}

// RunPulls is the scheduled sweep, at every tick: each enabled source with a
// fire due gets pulled once. A source that fails does not stop the others.
func (s *Service) RunPulls(ctx context.Context) error {
	return s.runPullsAt(ctx, time.Now())
}

// pullsFrom reports whether this box fetches from ps at all. Pull lets it
// fetch from the group, and a node's backups are fetched whenever home keeps
// them there.
func pullsFrom(settings store.Settings, ps store.PullSource) bool {
	return settings.PullEnabled || ps.NodeID != ""
}

// runPullsAt is RunPulls with an injectable now. One that is not pulled still
// has its earlier pulls moved, once a day since that reads both repositories.
func (s *Service) runPullsAt(ctx context.Context, now time.Time) error {
	settings, err := s.store.GetSettings()
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}
	sources, err := s.store.ListPullSources()
	if err != nil {
		return fmt.Errorf("list pull sources: %w", err)
	}
	for _, ps := range sources {
		if !pullsFrom(settings, ps) || !ps.Enabled || !pullDue(ps, now) {
			if moved, err := s.store.PullLeftoversMoved(ps.ID); err == nil && !moved && s.pullReachDue(ps.ID) && s.claimPull(ps.ID) {
				s.settleEarlierPulls(ctx, ps, true)
				s.releasePull(ps.ID)
			}
			continue
		}
		if _, pErr := s.PullFromSource(ctx, ps); pErr != nil && !errors.Is(pErr, errPullBusy) {
			log.Printf("api: pull source %s failed: %v", ps.ID, pErr) //nolint:gosec // G706: ps.ID is an opaque store-generated id
		}
	}
	return nil
}

// pullProbe opens a source read-only and discards the result. The Test button
// runs it, and create and update run it before saving, so a mistyped location
// is refused on the form.
func (s *Service) pullProbe(ctx context.Context, ps store.PullSource) error {
	settings, err := s.store.GetSettings()
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}
	_, _, err = s.pullOpen(ctx, ps, settings)
	return err
}
