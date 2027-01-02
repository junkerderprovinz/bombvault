package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/progress"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// errTargetsUncertain stops a pass of a domain with copy rules while only the
// settings field's target could be read: a rule names a target by its id, and
// that target has none.
var errTargetsUncertain = errors.New("the off-site targets could not be read by id, so nothing is copied while copy rules exist")

// errNoTargetVisited is copyToOffsite's failure when pauseOnFirstListing left
// every target of a pass pending: none of them could be listed, so the pass
// reached nothing.
var errNoTargetVisited = errors.New("no off-site target could be visited this pass")

// failPass records a failed run at every target a pass would have visited and
// returns cause, so the history shows the replication that did not happen.
func (s *Service) failPass(domain string, targets []store.OffsiteTarget, cause error) error {
	reason := truncateRunErr(cause)
	if errors.Is(cause, errPlacementUnreadable) {
		reason = store.ReasonCopyRulesUnreadable
	}
	now := time.Now().Unix()
	for _, t := range targets {
		id, err := s.store.RecordOffsiteRunForTarget(domain, t.ID, now)
		if err == nil {
			err = s.store.FinishOffsiteRun(id, false, reason)
		}
		if err != nil {
			log.Printf("api: offsite %s: could not record the failed run: %v", domain, err) //nolint:gosec // G706: domain is a fixed literal
		}
	}
	return cause
}

// copyChunkSize is how many snapshot ids one restic copy carries. They go on the
// command line, and a long history once crossed its limit.
const copyChunkSize = 500

// replicationPass is what one copyToOffsite call reads once and shares across
// its targets.
type replicationPass struct {
	p      placementRead
	owners ownerContext
	listed map[string]store.TargetObservation // by target id; a target missing here was never listed
	items  []placedItem                       // read while the domain has rules
	copies []store.ItemCopies                 // read while the domain has rules
}

// newPass reads what applying the rules needs. Without it no rule can be
// applied, so any failed read is an unreadable placement.
func (s *Service) newPass(settings store.Settings, p placementRead) (replicationPass, error) {
	r := replicationPass{p: p}
	unreadable := func(err error) (replicationPass, error) {
		return replicationPass{}, fmt.Errorf("%w: %v", errPlacementUnreadable, err)
	}
	var err error
	if r.owners, err = s.ownerContextFor(p.Domain); err != nil {
		return unreadable(err)
	}
	if !validPlacementDomain(p.Domain) {
		return r, nil
	}
	if r.listed, err = s.store.TargetObservationsForDomain(p.Domain); err != nil {
		return unreadable(err)
	}
	if !p.State.HasRules() {
		return r, nil
	}
	if r.items, err = s.placedItems(settings, p.Domain); err != nil {
		return unreadable(err)
	}
	if r.copies, err = s.store.ItemCopiesForDomain(p.Domain); err != nil {
		return unreadable(err)
	}
	return r, nil
}

// targetVisit is what a pass does at one target.
type targetVisit struct {
	p           placementRead
	owners      ownerContext
	targetID    string
	filtered    bool // a name is left out here, so every id restic gets is chosen by the rules
	observe     bool // the target has a row, so what it holds is recorded
	agingOnly   bool // no item is copied here; the visit lists and ages what the target holds
	aged        bool // it was aged under this state of the rules and nothing landed since
	wasAged     bool // an aging mark exists
	unreachable bool // a source could not be reached, so the keep-policy does not run after this pass
}

// visit decides what the pass does at one target, and whether it opens it at
// all: a target nothing is copied to that held nothing of the domain at its
// last listing stays closed.
func (r replicationPass) visit(t store.OffsiteTarget) (targetVisit, bool) {
	v := targetVisit{p: r.p, owners: r.owners, targetID: t.ID, filtered: r.p.leavesOutAny(t.ID), observe: t.ID != ""}
	if t.ID == "" {
		return v, true
	}
	o, listed := r.listed[t.ID]
	v.wasAged = listed && o.AgedAt > 0
	v.aged = v.wasAged && o.RulesRev == r.p.rulesRev(t)
	if !r.p.State.HasRules() {
		return v, true
	}
	v.agingOnly = !r.itemsCopiedTo(t.ID)
	return v, r.p.anyCopiesTo(t.ID) || !listed || r.holds(t.ID)
}

// itemsCopiedTo reports whether an item row is copied to the target.
func (r replicationPass) itemsCopiedTo(targetID string) bool {
	return slices.ContainsFunc(r.items, func(it placedItem) bool {
		return slices.ContainsFunc(r.p.copyTargets(it),
			func(t store.OffsiteTarget) bool { return t.ID == targetID })
	})
}

// holds reports whether the target's last listing counted anything of the domain.
func (r replicationPass) holds(targetID string) bool {
	return slices.ContainsFunc(r.copies, func(c store.ItemCopies) bool {
		return c.TargetID == targetID && c.SnapshotCount > 0
	})
}

// leavesOutAny reports whether the default or a rule keeps something from the target.
func (p placementRead) leavesOutAny(targetID string) bool {
	if skipsTarget(p.defaultSkip(), targetID) {
		return true
	}
	for _, r := range p.State.Rules {
		if skipsTarget(r.Skip, targetID) {
			return true
		}
	}
	return false
}

// sends keeps the snapshots the target gets: all but those every possible owner
// leaves out.
func (v targetVisit) sends(snaps []restic.Snapshot) []restic.Snapshot {
	owners := v.owners.owners(snaps)
	out := []restic.Snapshot{}
	for _, sn := range snaps {
		if v.p.copiesTo(v.targetID, owners[sn.ID].Possible) {
			out = append(out, sn)
		}
	}
	return out
}

// copyOutcome is what copying every source left at one target.
type copyOutcome struct {
	errs          []error
	copied        int // sources copied without an error
	accounted     int // sources that answered for the domain: copied, or already held there
	destIsASource bool
	landed        []restic.Snapshot // source snapshots this pass put at the target
	uncertain     bool              // a copy sent something landed does not cover
	deferred      bool              // the owner of the shared repository there prunes it, so nothing was tried
	nearlyFull    bool              // the copy was stopped to leave room at the target, and the sources after it were not tried
}

// sourceCopy is one source planned for one target.
type sourceCopy struct {
	src        domainRepoRef
	loc        string            // where restic reads the source, see sourceAccess
	mode       restic.Mode       // the destination's mode with what reading the source needs
	whole      bool              // hand restic no ids; the unfiltered domain path, where restic decides
	send       []restic.Snapshot // what goes; with whole, what restic is expected to take
	answers    bool              // the source holds snapshots of the domain
	unmeasured bool              // whole, and its own listing failed; send is not a real estimate
	left       []restic.Snapshot // taken out of send because the keep-policy forgets it right after
	failed     bool
}

// copySources copies every source to one target; dst is the target's listing
// before the copy. With rules and no listing nothing is copied, because handing
// restic every id would send what the rules leave out.
func (s *Service) copySources(ctx context.Context, settings store.Settings, domain, dest string, mode restic.Mode, target store.OffsiteTarget, v targetVisit,
	sources []domainRepoRef, dst []restic.Snapshot, dstErr error, startedAt int64, lastCopy *offsiteLastCopy) copyOutcome {
	var out copyOutcome
	release, ok := s.beginSharedCopy(target.Repo)
	if !ok {
		log.Printf("api: offsite %s: the owner of %s prunes it right now, so this copy waits for the next pass", domain, placementTargetName(target)) //nolint:gosec // G706: domain is a fixed literal, the name is the row's own
		out.deferred = true
		return out
	}
	defer release()
	if v.filtered && dstErr != nil {
		out.errs = append(out.errs, fmt.Errorf("listing %s: %w", placementTargetName(target), dstErr))
		return out
	}
	held := slices.Clone(dst)
	var plan []sourceCopy
	total := 0
	for _, src := range sources {
		// A named repository created on the location this domain replicates to: the
		// copy would do nothing, and the keep-policy would age the only copy.
		if sameRepoLocation(src.Loc, dest) {
			log.Printf("api: offsite %s: %s is this destination itself; not copying a repository onto itself, and not aging it either", domain, shortRepoName(src.Loc)) //nolint:gosec // G706: domain is a fixed literal, the name is shortened
			out.errs = append(out.errs, fmt.Errorf("%s is this off-site destination itself, so it has no second copy", shortRepoName(src.Loc)))
			out.destIsASource = true
			continue
		}
		// A direct repository lies at its own target already.
		if src.Named.CompanionOf != "" && src.Named.CompanionOf == target.ID {
			continue
		}
		loc, srcMode, err := s.sourceAccess(settings, domain, src, dest, mode)
		if err != nil {
			out.errs = append(out.errs, err)
			continue
		}
		c, err := s.planSource(ctx, domain, srcMode, v, src, loc, held, dstErr == nil)
		if err != nil {
			log.Printf("api: offsite %s: could not read %s, skipping it this pass: %v", domain, shortRepoName(src.Loc), scrubError(err)) //nolint:gosec // G706: domain is a fixed literal, the name is shortened and the error scrubbed here
			out.errs = append(out.errs, fmt.Errorf("reading %s: %w", shortRepoName(src.Loc), err))
			continue
		}
		// A whole source hands restic nil ids and lets its own dedup decide what
		// actually lands, so c.send here is only an estimate. Feeding an estimate
		// into held would let it silently suppress a later source's real, narrowed
		// send whenever the two happen to share an identity.
		if !c.whole {
			held = append(held, c.send...)
		}
		plan = append(plan, c)
	}
	// The keep-policy does not run after a pass with a failed or unreachable
	// source, so nothing is left out for it then.
	if dstErr == nil && len(out.errs) == 0 && !v.unreachable {
		s.leaveOutWhatTheTargetForgets(plan, dst, target)
	}
	for _, c := range plan {
		total += len(c.send)
	}
	if dstErr != nil {
		total = 0 // unknown; the progress shows no "of N"
	}
	copyCtx := s.progBeginCopySink(ctx, domain, startedAt, total, lastCopy)
	lim := targetOffsiteLimits(target)
	done := 0
	for i := range plan {
		c := &plan[i]
		if !c.whole && len(c.send) == 0 {
			if c.answers {
				out.accounted++
			}
			continue
		}
		if out.nearlyFull {
			if c.answers {
				out.accounted++
			}
			continue
		}
		var landed []restic.Snapshot
		run := func(ctx context.Context) (err error) {
			if !c.whole {
				landed, err = s.copyInChunks(ctx, domain, dest, c.loc, c.send, lim, c.mode, done)
				return err
			}
			if err = s.copyTo(withIndexOffset(ctx, done), domain, dest, c.loc, nil, lim, c.mode); err == nil {
				landed = c.send
				if c.unmeasured {
					out.uncertain = true
				}
			}
			return err
		}
		var err error
		if len(c.send) == 0 && !c.unmeasured {
			err = run(copyCtx)
		} else {
			err = s.leavingRoom(copyCtx, dest, run)
		}
		if errors.Is(err, errTargetNearlyFull) {
			log.Printf("api: offsite %s: stopped copying to %s to leave it some room: %v", domain, placementTargetName(target), scrubError(err)) //nolint:gosec // G706: domain is a fixed literal, the name is the row's own and the error scrubbed here
			out.nearlyFull = true
			out.errs = append(out.errs, fmt.Errorf("%s: %w", placementTargetName(target), err))
			landed, listed := s.landedOf(ctx, dest, mode, c.send, landed)
			out.landed = append(out.landed, landed...)
			out.uncertain = out.uncertain || !listed || c.unmeasured
			if c.answers {
				out.accounted++
			}
			continue
		}
		out.landed = append(out.landed, landed...)
		done += len(landed)
		if err != nil {
			log.Printf("api: offsite %s: copying %s failed (continuing with the other sources): %v", domain, shortRepoName(c.src.Loc), scrubError(err)) //nolint:gosec // G706: domain is a fixed literal, the name is shortened and the error scrubbed here
			out.errs = append(out.errs, fmt.Errorf("copying %s: %w", shortRepoName(c.src.Loc), err))
			c.failed = true
			continue
		}
		out.copied++
		out.accounted++
	}
	if len(out.errs) > 0 && !out.nearlyFull {
		s.copyWhatWasLeftOut(copyCtx, domain, dest, mode, lim, plan, done, &out)
	}
	return out
}

// landedOf lists dest after a stopped copy and returns which of send it holds,
// or known and false when it does not list.
func (s *Service) landedOf(ctx context.Context, dest string, mode restic.Mode, send, known []restic.Snapshot) ([]restic.Snapshot, bool) {
	held, err := s.listSnapshots(ctx, dest, mode)
	if err != nil {
		return known, false
	}
	pending := snapshotIDs(pendingSnapshots(send, held))
	return slices.DeleteFunc(slices.Clone(send), func(sn restic.Snapshot) bool { return slices.Contains(pending, sn.ID) }), true
}

// onlyNearlyFull reports whether the full target is all that went wrong, so
// every source is there and the keep-policy may make room.
func (o copyOutcome) onlyNearlyFull() bool {
	return o.nearlyFull && len(o.errs) == 1
}

// copyWhatWasLeftOut sends what the keep-policy was expected to forget after a
// copy failed, since the policy then does not run and the target would go
// without those snapshots for as long as the failure lasts.
func (s *Service) copyWhatWasLeftOut(ctx context.Context, domain, dest string, mode restic.Mode, lim restic.Limits, plan []sourceCopy, done int, out *copyOutcome) {
	for _, c := range plan {
		if c.failed || len(c.left) == 0 {
			continue
		}
		landed, err := s.copyInChunks(ctx, domain, dest, c.loc, c.left, lim, c.mode, done)
		out.landed = append(out.landed, landed...)
		done += len(landed)
		if err != nil {
			log.Printf("api: offsite %s: copying the rest of %s failed: %v", domain, shortRepoName(c.src.Loc), scrubError(err)) //nolint:gosec // G706: domain is a fixed literal, the name is shortened and the error scrubbed here
			out.errs = append(out.errs, fmt.Errorf("copying %s: %w", shortRepoName(c.src.Loc), err))
		}
	}
}

// planSource lists one source and decides what it sends to the target. held is
// what the target holds plus what earlier sources of this pass send it.
func (s *Service) planSource(ctx context.Context, domain string, mode restic.Mode, v targetVisit, src domainRepoRef, loc string, held []restic.Snapshot, heldKnown bool) (sourceCopy, error) {
	shared := mode.Sharing != restic.SharingNone
	c := sourceCopy{src: src, loc: loc, mode: mode, whole: !shared && !v.filtered && !src.CountOnly && (src.Own || len(domainTagPrefixes(domain)) == 0)}
	snaps, err := s.listSnapshots(ctx, loc, mode)
	if err != nil {
		if c.whole {
			// restic reads the source itself; the listing only fed the estimate, so
			// the copy still goes ahead, but what it takes cannot be counted.
			log.Printf("api: offsite %s: could not estimate pending snapshot count (continuing without it): %v", domain, err) //nolint:gosec // G706: domain is a fixed literal
			c.unmeasured = true
			return c, nil
		}
		return c, err
	}
	// restic copy cannot open a bucket the section never wrote to, and there
	// is nothing in it to copy.
	if len(snaps) == 0 && c.whole && s.remoteRepoAbsent(ctx, loc, mode) {
		if s.recordedEstablishment(src.Loc) != repoNeverEstablished {
			return c, errors.New("it was there before and holds no repository now")
		}
		c.whole = false
		return c, nil
	}
	if !src.Own {
		snaps = ofDomain(snaps, domain)
	}
	if shared {
		snaps = underHost(snaps, mode.Host)
	}
	c.answers = len(snaps) > 0
	switch {
	case src.CountOnly:
	case v.filtered:
		c.send = pendingSnapshots(v.sends(snaps), held)
	case heldKnown:
		c.send = pendingSnapshots(snaps, held)
	default:
		c.send = snaps // the target could not be read: every id, and restic skips what it holds
	}
	return c, nil
}

// leaveOutWhatTheTargetForgets drops from each send what the target's
// keep-policy removes right after the copy. A snapshot the target aged out is
// otherwise pending again at every pass, uploaded and forgotten once more. A
// whole source that loses a snapshot this way hands restic its ids instead.
func (s *Service) leaveOutWhatTheTargetForgets(plan []sourceCopy, dst []restic.Snapshot, target store.OffsiteTarget) {
	p := targetAgingPolicy(target)
	if !p.Any() || target.Immutable {
		return
	}
	after := slices.Clone(dst)
	seen := map[string]bool{}
	for _, sn := range dst {
		seen[restic.Identity(sn)] = true
	}
	for _, c := range plan {
		for _, sn := range c.send {
			if !seen[restic.Identity(sn)] {
				seen[restic.Identity(sn)] = true
				after = append(after, sn)
			}
		}
	}
	forgotten := s.forgottenByPolicy(after, s.targetAgingRule(target))
	if len(forgotten) == 0 {
		return
	}
	for i := range plan {
		c := &plan[i]
		var kept []restic.Snapshot
		for _, sn := range c.send {
			if forgotten[sn.ID] {
				c.left = append(c.left, sn)
			} else {
				kept = append(kept, sn)
			}
		}
		if len(c.left) > 0 {
			c.send, c.whole = kept, false
		}
	}
}

// forgottenByPolicy predicts the per-item forget ageTarget runs: the ids rule
// removes from snaps, grouped the way applyRetentionToTags groups them. A held
// group, and one sharing a snapshot with another group, whose outcome depends
// on the order the forgets run in, removes nothing here.
func (s *Service) forgottenByPolicy(snaps []restic.Snapshot, rule agingRule) map[string]bool {
	held, err := s.heldIdentityTags()
	if err != nil {
		return nil
	}
	groups, members, shared := s.policyGroups(snaps)
	out := map[string]bool{}
	for i, g := range groups {
		p, ages := rule(g)
		if !ages || shared[i] || held.holdsAny(g) {
			continue
		}
		if removed, ok := p.Forgets(members[i]); ok {
			maps.Copy(out, removed)
		}
	}
	addUnneededImages(out, snaps)
	return out
}

// policyWouldForget reports whether the per-item forget ageTarget runs could
// remove anything from snaps. A group whose outcome cannot be predicted counts
// as one that would; a held group is left alone by the forget as well.
func (s *Service) policyWouldForget(snaps []restic.Snapshot, rule agingRule) bool {
	held, err := s.heldIdentityTags()
	if err != nil {
		return true
	}
	groups, members, shared := s.policyGroups(snaps)
	for i, g := range groups {
		p, ages := rule(g)
		if !ages || held.holdsAny(g) {
			continue
		}
		removed, ok := p.Forgets(members[i])
		if shared[i] || !ok || len(removed) > 0 {
			return true
		}
	}
	return len(unneededImages(snaps)) > 0
}

// agingRule is the keep-policy one identity group ages by, false for a group
// that is left alone.
type agingRule func(group []string) (restic.RetentionPolicy, bool)

func sameRule(p restic.RetentionPolicy) agingRule {
	return func([]string) (restic.RetentionPolicy, bool) { return p, true }
}

// targetAgingRule ages what a target holds by its keep-policy, and the images
// of a disk set by the set's own keep rule, since no section's rules are
// theirs. The images of a set that is gone stay.
func (s *Service) targetAgingRule(target store.OffsiteTarget) agingRule {
	p := targetAgingPolicy(target)
	keep := map[string]restic.RetentionPolicy{}
	if sets, err := s.store.ListDiskSets(); err == nil {
		for _, set := range sets {
			keep[diskimage.SetTag(set.ID)] = diskKeepPolicy(set)
		}
	}
	return func(group []string) (restic.RetentionPolicy, bool) {
		if identityDomain(group[0]) != store.DisksDomain {
			return p, true
		}
		k, ok := keep[group[0]]
		return k, ok && k.Any()
	}
}

// policyGroups splits snaps into the identity groups applyRetentionToTags
// forgets one by one. shared marks a group with a snapshot that is in another
// group too.
func (s *Service) policyGroups(snaps []restic.Snapshot) (groups [][]string, members [][]restic.Snapshot, shared []bool) {
	groups, _ = s.foldAliasedIdentityTags(identityTags(snaps), snaps)
	groupOf := map[string]int{}
	for i, g := range groups {
		for _, tag := range g {
			groupOf[tag] = i
		}
	}
	members = make([][]restic.Snapshot, len(groups))
	shared = make([]bool, len(groups))
	for _, sn := range snaps {
		in := map[int]bool{}
		for _, tag := range sn.Tags {
			if i, ok := groupOf[tag]; ok {
				in[i] = true
			}
		}
		for i := range in {
			members[i] = append(members[i], sn)
			shared[i] = shared[i] || len(in) > 1
		}
	}
	return groups, members, shared
}

// copyTo is restic copy into dest under the domain's streaming limit, run once
// more when a stale lock at dest was in its way.
func (s *Service) copyTo(ctx context.Context, domain, dest, src string, ids []string, lim restic.Limits, mode restic.Mode) error {
	return s.retryAfterUnlock(ctx, dest, mode, func() error {
		stepLim, stepMode, release := s.throttleCopy(domain, dest, lim, mode)
		defer release()
		return s.engine.Copy(ctx, dest, src, ids, stepLim, stepMode)
	})
}

// copyInChunks hands restic the snapshots in blocks of copyChunkSize and returns
// those that landed before the first failure.
func (s *Service) copyInChunks(ctx context.Context, domain, dest, src string, send []restic.Snapshot, lim restic.Limits, mode restic.Mode, done int) ([]restic.Snapshot, error) {
	var landed []restic.Snapshot
	for chunk := range slices.Chunk(send, copyChunkSize) {
		if err := s.copyTo(withIndexOffset(ctx, done+len(landed)), domain, dest, src, snapshotIDs(chunk), lim, mode); err != nil {
			return landed, err
		}
		landed = append(landed, chunk...)
	}
	return landed, nil
}

// pendingSnapshots are the snapshots of src that held has no copy of, by the
// rule restic.PendingCopyIDs keeps.
func pendingSnapshots(src, held []restic.Snapshot) []restic.Snapshot {
	pending := map[string]bool{}
	for _, id := range restic.PendingCopyIDs(src, held) {
		pending[id] = true
	}
	out := make([]restic.Snapshot, 0, len(pending))
	for _, sn := range src {
		if pending[sn.ID] {
			out = append(out, sn)
		}
	}
	return out
}

// ofDomain keeps the snapshots carrying one of the domain's tag prefixes,
// and in the section whose copy carries the disk images, those images and
// their file sets. A named repository may hold other domains' snapshots too.
func ofDomain(snaps []restic.Snapshot, domain string) []restic.Snapshot {
	prefixes := domainTagPrefixes(domain)
	var out []restic.Snapshot
	for _, sn := range snaps {
		if snapshotInDomain(sn, prefixes) || domain == diskOffsiteDomain && diskSnapshot(sn) {
			out = append(out, sn)
		}
	}
	return out
}

func snapshotIDs(snaps []restic.Snapshot) []string {
	out := make([]string, 0, len(snaps))
	for _, sn := range snaps {
		out = append(out, sn.ID)
	}
	return out
}

// withIndexOffset counts restic's snapshot index on from what earlier copy calls
// to the same target handed over, so "snapshot k of N" does not start again.
func withIndexOffset(ctx context.Context, offset int) context.Context {
	sink := progress.CopySinkFrom(ctx)
	if sink == nil || offset == 0 {
		return ctx
	}
	return progress.WithCopySink(ctx, func(cp progress.CopyProgress) {
		cp.SnapshotIndex += offset
		sink(cp)
	})
}

// recordListing writes what the target holds for the domain: its listing and
// what this pass copied there since.
func (s *Service) recordListing(domain string, target store.OffsiteTarget, owners ownerContext, held, landed []restic.Snapshot) {
	rows := owners.itemCopies(append(slices.Clone(held), landed...))
	if err := s.store.RecordTargetListing(domain, target.ID, time.Now().Unix(), rows); err != nil {
		log.Printf("api: offsite %s: could not record what %s holds: %v", domain, placementTargetName(target), err) //nolint:gosec // G706: domain is a fixed literal, the name is the row's own
	}
}

// itemCopies counts snapshots per owning item, apart from its saved images. A
// snapshot whose owner the run sibling does not settle counts for nobody.
func (c ownerContext) itemCopies(snaps []restic.Snapshot) []store.ItemCopies {
	owners := c.owners(snaps)
	byIdentity := map[string]*store.ItemCopies{}
	for _, sn := range withoutImages(snaps) {
		identity := owners[sn.ID].Owner
		if identity == "" {
			continue
		}
		row, ok := byIdentity[identity]
		if !ok {
			row = &store.ItemCopies{Identity: identity}
			byIdentity[identity] = row
		}
		row.SnapshotCount++
		if t := parseSnapshotTime(sn.Time); !t.IsZero() && t.Unix() > row.LatestSnapshotAt {
			row.LatestSnapshotAt = t.Unix()
		}
	}
	out := make([]store.ItemCopies, 0, len(byIdentity))
	for _, identity := range slices.Sorted(maps.Keys(byIdentity)) {
		out = append(out, *byIdentity[identity])
	}
	return out
}

// ageTarget runs the target's keep-policy over the names it holds and records
// what it holds afterwards. held is its listing before the copy and landed what
// the copy added; without a listing the policy lists by itself. With a scope,
// only that domain's names are aged.
func (s *Service) ageTarget(ctx context.Context, domain, scope, dest string, mode restic.Mode, target store.OffsiteTarget, v targetVisit, held []restic.Snapshot, heldErr error, landed []restic.Snapshot) bool {
	op := targetAgingPolicy(target)
	// A shared repository ages in its owner's upkeep, by rules that cover
	// every member.
	if !op.Any() || mode.Sharing != restic.SharingNone {
		return false
	}
	var snaps []restic.Snapshot
	var tags []string
	if heldErr == nil {
		snaps = append(slices.Clone(held), landed...)
		tags = identityTags(snaps)
	}
	var paused []string
	var err error
	if len(tags) == 0 {
		paused, err = s.applyRetentionPerIdentity(ctx, dest, scope, op, mode)
	} else {
		var held heldIdentityTags
		if held, err = s.heldIdentityTags(); err != nil {
			err = fmt.Errorf("read which items are paused: %w", err)
		} else {
			aged := domainIdentityTags(slices.Clone(tags), scope)
			if scope == "" || scope == diskOffsiteDomain {
				aged = append(aged, slices.DeleteFunc(tags, func(t string) bool { return identityDomain(t) != store.DisksDomain })...)
			}
			paused, err = s.applyRetentionByRule(ctx, dest, s.targetAgingRule(target), mode, aged, snaps, held)
		}
	}
	if err == nil && (scope == "" || scope == diskOffsiteDomain) && slices.ContainsFunc(snaps, diskSnapshot) {
		err = s.forgetLooseFilesAt(ctx, dest, mode)
	}
	if err != nil {
		log.Printf("api: offsite %s: retention prune failed (replica is safe): %v", domain, err) //nolint:gosec // G706: domain is a fixed literal
	}
	if len(paused) > 0 {
		log.Printf("api: offsite %s: %s", domain, retentionPausedNote(paused)) //nolint:gosec // G706: domain is a fixed literal and tags are validated names
	}
	if v.observe {
		after, lErr := s.listSnapshots(ctx, dest, mode)
		if lErr != nil {
			log.Printf("api: offsite %s: could not list %s after its keep-policy: %v", domain, placementTargetName(target), scrubError(lErr)) //nolint:gosec // G706: domain is a fixed literal, the name is the row's own and the error scrubbed here
		} else {
			s.recordListing(domain, target, v.owners, after, nil)
		}
	}
	return err == nil
}

// noteAged keeps the aging mark, which says the target holds what its
// keep-policy leaves under the rules it was aged by: set after every pass that
// aged it, cleared when something landed that no aging followed. A new state
// of the rules needs no clearing, because its fingerprint differs. Only the
// domains with copy rules keep observations to hold the mark.
func (s *Service) noteAged(domain string, target store.OffsiteTarget, v targetVisit, settled, landed bool) {
	if !v.observe || !validPlacementDomain(domain) {
		return
	}
	var err error
	switch {
	case settled:
		err = s.store.MarkTargetAged(domain, target.ID, v.p.rulesRev(target), time.Now().Unix())
	case landed && v.wasAged:
		err = s.store.ResetTargetAged(domain, target.ID)
	}
	if err != nil {
		log.Printf("api: offsite %s: could not note the aging of %s: %v", domain, placementTargetName(target), err) //nolint:gosec // G706: domain is a fixed literal, the name is the row's own
	}
}

// nothingCopiedNote says a domain's pass had no source to copy from, which
// follows from where its items live and is no failure.
func nothingCopiedNote(domain string) repoSkip {
	return repoSkip{Name: domain, Reason: "nothing in it is copied off site", Note: true}
}

// placeSources applies the rules to the pass's sources: one nothing is copied
// from stays as a counted source while a target may still hold its items, and
// drops out once none does. An unreachable one becomes a note, since it cannot
// leave the pass incomplete, while the keep-policy still stops for it.
func (r replicationPass) placeSources(domain string, sources []domainRepoRef, skipped []repoSkip) ([]domainRepoRef, []repoSkip) {
	if !r.p.State.HasRules() {
		return sources, skipped
	}
	copying := r.copyingRepos()
	out := make([]domainRepoRef, 0, len(sources))
	for _, src := range sources {
		switch {
		case !src.Own && src.Named.ID == "":
			// Neither the domain path nor a known named repository: refFor's
			// answer for a location it does not recognise, which is the
			// post-backup hook's own source. It just received the write the
			// hook exists to copy, so the rules never get a say in reading it.
			out = append(out, src)
		case copying[repoKey(src)]:
			out = append(out, src)
		case r.stillHeld(src):
			src.CountOnly = true
			out = append(out, src)
		default:
			log.Printf("api: offsite %s: nothing of %s is copied and no target holds any of it; not reading it", domain, shortRepoName(src.Loc)) //nolint:gosec // G706: domain is a fixed literal, the name is shortened
		}
	}
	skipped = slices.Clone(skipped)
	for i, sk := range skipped {
		if sk.Ref.Loc != "" && !copying[repoKey(sk.Ref)] {
			skipped[i].Note = true
		}
	}
	if len(out) == 0 && len(sources) > 0 {
		skipped = append(skipped, nothingCopiedNote(domain))
	}
	return out, skipped
}

// repoKey names a source the way item rows name their home: "" for the domain
// path, the named repository's id otherwise.
func repoKey(ref domainRepoRef) string {
	if ref.Own {
		return ""
	}
	return ref.Named.ID
}

// copyingRepos are the sources, by repoKey, that at least one item is copied
// from. The containers domain path also copies while the default does, because
// project folders live there and follow it.
func (r replicationPass) copyingRepos() map[string]bool {
	out := map[string]bool{}
	for _, it := range r.items {
		if len(r.p.copyTargets(it)) > 0 {
			out[it.RepoID] = true
		}
	}
	if r.p.Domain == "containers" && len(r.p.targetsFor(r.p.defaultSkip())) > 0 {
		out[""] = true
	}
	return out
}

// pauseOnFirstListing looks at what a domain that never replicated finds when a
// target is listed for it the first time. The domain's history already at the
// target, or in a source and older than this database, means the database was
// rebuilt and the rules that kept items away are gone, so the domain pauses
// until its default is confirmed. Once that default is confirmed, this check
// stays out of it for good: the confirmation is what ends the pause, and a
// target still unlisted after it must not start a new one.
//
// pending names the targets the check could not list, with what stopped each:
// left out of this pass entirely, with a failed run row of their own, so the
// check runs again at the next one instead of the normal copy loop listing the
// target itself and closing the check for good.
func (s *Service) pauseOnFirstListing(ctx context.Context, settings store.Settings, r replicationPass, targets []store.OffsiteTarget, sources []domainRepoRef) (paused bool, pending map[string]error, err error) {
	if !validPlacementDomain(r.p.Domain) {
		return false, nil, nil
	}
	if r.p.State.Confirmed() {
		return false, nil, nil
	}
	var first []store.OffsiteTarget
	for _, t := range targets {
		if _, listed := r.listed[t.ID]; t.ID != "" && !listed {
			first = append(first, t)
		}
	}
	if len(first) == 0 {
		return false, nil, nil
	}
	if never, err := s.neverReplicated(r.p.Domain); err != nil || !never {
		return false, nil, err
	}
	for _, t := range first {
		held, lErr := s.listTarget(ctx, settings, t)
		if lErr != nil {
			log.Printf("api: offsite %s: could not list %s for its first-listing check, trying again next pass: %v", r.p.Domain, placementTargetName(t), scrubError(lErr)) //nolint:gosec // G706: domain is a fixed literal, the name is the row's own and the error scrubbed here
			_ = s.failPass(r.p.Domain, []store.OffsiteTarget{t}, lErr)
			if pending == nil {
				pending = map[string]error{}
			}
			pending[t.ID] = lErr
			continue
		}
		s.recordListing(r.p.Domain, t, r.owners, held, nil)
		if r.owners.ownsAny(held) {
			paused, err = true, s.pausePlacement(ctx, r.p.Domain, reasonFoundHistory)
			return paused, nil, err
		}
	}
	paused, err = s.pauseOnOlderSources(ctx, settings, r, sources)
	return paused, pending, err
}

// neverReplicated reports whether the domain has no successful off-site run in
// this database.
func (s *Service) neverReplicated(domain string) (bool, error) {
	_, offsite, err := s.store.DomainHasHistory(domain)
	if err != nil {
		return false, fmt.Errorf("%w: %v", errPlacementUnreadable, err)
	}
	return !offsite, nil
}

// pauseOnOlderSources pauses the domain when a source holds a snapshot of it
// older than this database.
func (s *Service) pauseOnOlderSources(ctx context.Context, settings store.Settings, r replicationPass, sources []domainRepoRef) (bool, error) {
	born, err := s.store.DatabaseBornAt()
	if err != nil {
		return false, fmt.Errorf("%w: %v", errPlacementUnreadable, err)
	}
	for _, src := range sources {
		snaps, err := s.listSnapshots(ctx, src.Loc, s.primaryModeFor(settings, r.p.Domain, src.Loc))
		if err != nil {
			continue // an unreadable source is no finding; the copy reports it
		}
		owners := r.owners.owners(snaps)
		for _, sn := range snaps {
			at := parseSnapshotTime(sn.Time)
			if len(owners[sn.ID].Possible) > 0 && !at.IsZero() && at.Before(born) {
				return true, s.pausePlacement(ctx, r.p.Domain, reasonOlderSource)
			}
		}
	}
	return false, nil
}

// ownsAny reports whether one of the snapshots belongs to the domain.
func (c ownerContext) ownsAny(snaps []restic.Snapshot) bool {
	owners := c.owners(snaps)
	return slices.ContainsFunc(snaps, func(sn restic.Snapshot) bool { return len(owners[sn.ID].Possible) > 0 })
}

// listTarget lists one target with its own credentials. A local target not
// created yet holds nothing.
func (s *Service) listTarget(ctx context.Context, settings store.Settings, t store.OffsiteTarget) ([]restic.Snapshot, error) {
	dest, err := s.resolveRepo(t.Repo)
	if err != nil {
		return nil, err
	}
	if localRepoMissing(dest) {
		return nil, nil
	}
	mode := s.offsiteModeForTarget(settings, t)
	snaps, err := s.listSnapshots(ctx, dest, mode)
	if refusal := refusalOf(err); refusal != nil {
		if errors.Is(refusal, errRepoWrongKey) && s.engine.RepoOpens(ctx, dest, s.oppositeMode(mode)) {
			return nil, &otherEncryptionErr{encrypted: !mode.Encrypted}
		}
		return nil, refusal
	}
	return snaps, err
}

// stillHeld reports whether an enabled target may still hold items of the
// source: one never listed for the domain, or one whose listing counted copies
// of them.
func (r replicationPass) stillHeld(src domainRepoRef) bool {
	enabled := map[string]bool{}
	for _, t := range r.p.enabledTargets() {
		if _, listed := r.listed[t.ID]; !listed {
			return true
		}
		enabled[t.ID] = true
	}
	names := map[string]bool{}
	for _, it := range r.items {
		if it.RepoID == repoKey(src) {
			names[it.Identity] = true
		}
	}
	for _, c := range r.copies {
		ofSource := names[c.Identity] || (src.Own && strings.HasPrefix(c.Identity, "stack:"))
		if enabled[c.TargetID] && c.SnapshotCount > 0 && ofSource {
			return true
		}
	}
	return false
}
