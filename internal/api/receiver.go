package api

// A box that receives off-site copies from another BombVault registers the repo
// and monitors it read-only: receiverInventory groups the snapshots by source,
// and receiverCheck runs an independent restic check on the receiving hardware.
//
// The repo is opened with the sending instance's restic password, which
// arrives over the pairing group, through RepoOpens, never EnsureRepo, which
// would initialize a missing repo, and every probe sets NoLock. Nothing here
// writes to the received repo. The password is stored sealed, opened only here
// and never logged.

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// ReceiverSource is one backup source found in a received repository: a unique
// (hostname, BombVault item tag) pair.
type ReceiverSource struct {
	Host          string `json:"host"`
	Item          string `json:"item"` // the BombVault item tag, e.g. "container:web", "vm:db", "flash"
	SnapshotCount int    `json:"snapshotCount"`
	LastReceived  string `json:"lastReceived"` // newest snapshot time (RFC3339, as restic reports it); "" if none
	TotalSize     int64  `json:"totalSize"`    // restore size of the newest snapshot (bytes), best-effort
}

// ReceiverInventory is the read-only snapshot picture of a received repository:
// every source (grouped), plus repo-wide totals. Slices are non-nil so the JSON
// is always an array.
type ReceiverInventory struct {
	Sources       []ReceiverSource `json:"sources"`
	SnapshotCount int              `json:"snapshotCount"` // total snapshots across all sources
	LastReceived  string           `json:"lastReceived"`  // newest snapshot time across the whole repo; "" if empty
	TotalSize     int64            `json:"totalSize"`     // physical (deduplicated) repo size, best-effort
}

// ReceiverCheckResult is the outcome of an independent integrity check run on the
// receiving hardware. Error is a scrubbed message ("" on success). RanReadData is
// true when a deep --read-data-subset check ran (not just the structural check).
// Unread says the repository could not be opened, which is no verdict.
type ReceiverCheckResult struct {
	OK          bool   `json:"ok"`
	Error       string `json:"error"`
	RanReadData bool   `json:"ranReadData"`
	At          int64  `json:"at"` // Unix time the check finished
	Unread      bool   `json:"unread"`
}

// receiverOpen opens a received repository read-only and returns the resolved
// location and the mode to read it with. It never initializes a missing repo
// and logs nothing.
func (s *Service) receiverOpen(ctx context.Context, rr store.ReceivedRepo) (string, restic.Mode, error) {
	loc := strings.TrimSpace(rr.Repo)
	if loc == "" {
		return "", restic.Mode{}, errors.New("missing repository location")
	}
	if folder, ok := s.ownReceiverFolder(loc, rr.MemberID); ok {
		loc = folder
	}
	// resolveRepo passes remote backends through and resolves anything else, so
	// a host path such as /mnt/user/backups, which does not exist inside the
	// container, gets an error that suggests the relative path instead of one
	// that blames the key. An absolute path already inside the host mount is
	// accepted as is, because existing rows may have been stored that way.
	var repo string
	// A prefix check on slash-normalised copies rather than paths.Within, which
	// requires a leading "/" and never matches on Windows. restic still gets the
	// location as configured.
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
	password, err := s.openResticPassword(rr.ResticPasswordEnc)
	if err != nil {
		return "", restic.Mode{}, err
	}
	var env []string
	if ref := strings.TrimSpace(rr.CredsRef); ref != "" && restic.IsRemoteRepo(repo) {
		settings, err := s.store.GetSettings()
		if err != nil {
			return "", restic.Mode{}, fmt.Errorf("read settings: %w", err)
		}
		c, err := s.savedSignIn(settings, ref)
		if errors.Is(err, errUnknownSignIn) {
			return "", restic.Mode{}, errors.New("the saved sign-in this repository used is gone, pick another one for it")
		}
		if err != nil {
			return "", restic.Mode{}, err
		}
		env = cloudEnv(c)
	}
	// NoLock keeps the read-only probe from writing a lock file into the received
	// (append-only) repo. Try the encrypted mode a BombVault sender always uses,
	// then fall back to a plain repo.
	encMode := restic.Mode{Encrypted: true, Password: password, NoLock: true, Env: env}
	mode, err := s.openOthersRepo(ctx, repo, encMode, restic.Mode{NoLock: true, Env: env}, "received repository")
	if err != nil {
		if restAuthHint(err.Error()) != "" {
			return "", restic.Mode{}, errReceiverSignIn
		}
		return "", restic.Mode{}, err
	}
	return repo, mode, nil
}

// errReceiverSignIn answers a server that wants a login this repository does
// not bring.
var errReceiverSignIn = errors.New("the storage this repository lies on refused the sign-in (401). Pick the saved sign-in that holds its login under Credentials. On a rest-server with private repositories, that login also has to be the first folder of the address")

// ownReceiverFolder maps an address on the receiving server this instance runs
// to the folder behind it. The login there is the sender's, and on macvlan or
// ipvlan this box cannot reach the published port at all. The member's login as
// the first folder names this server even at an address only the sender uses.
func (s *Service) ownReceiverFolder(loc, memberID string) (string, bool) {
	rest, isRest := strings.CutPrefix(loc, "rest:")
	if !isRest {
		return "", false
	}
	u, err := url.Parse(rest)
	if err != nil {
		return "", false
	}
	rs, ok, err := s.store.GetReceiverServer()
	if err != nil || !ok || u.Port() != strconv.Itoa(rs.Port) {
		return "", false
	}
	// Rooted, so Clean cannot climb out of the folder.
	rel := strings.TrimPrefix(path.Clean("/"+u.Path), "/")
	first, _, _ := strings.Cut(rel, "/")
	known := slices.ContainsFunc([]string{rs.Host, rs.ReachedHost, urlHost(s.selfDirectURL())}, func(h string) bool {
		return h != "" && strings.EqualFold(h, u.Hostname())
	})
	if !known && memberID != "" {
		l, ok, err := s.store.GetReceiverLogin(memberID)
		known = err == nil && ok && l.User == first
	}
	if !known || rel == "" {
		return "", false
	}
	return path.Join(rs.Folder, rel), true
}

// openOthersRepo opens a repository another instance writes, with that
// instance's password or, when the key is refused, as a plain one. Any other
// failure would only repeat with the plain mode and double the wait on a
// backend that does not answer, so it is reported as it is.
func (s *Service) openOthersRepo(ctx context.Context, repo string, enc, plain restic.Mode, what string) (restic.Mode, error) {
	// restic keeps retrying the config of a backend that does not answer for up
	// to 15 minutes, so each attempt gets the bound the other open probes have.
	open := func(m restic.Mode) error {
		pctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return s.engine.RepoOpensErr(pctx, repo, m)
	}
	err := open(enc)
	switch {
	case err == nil:
		return enc, nil
	case isWrongKey(err):
		if open(plain) == nil {
			return plain, nil
		}
		// No slash in "BombVault or restic": scrubError would redact "/restic" as
		// a path.
		return restic.Mode{}, fmt.Errorf("could not open the %s: wrong restic password, or the location is not a BombVault or restic repository", what)
	case isRepoDefinitelyAbsent(err):
		return restic.Mode{}, notThereYetError{what: what}
	default:
		return restic.Mode{}, fmt.Errorf("could not reach the %s: %w", what, err)
	}
}

// notThereYetError is another instance's repository that does not exist yet,
// before that instance made its first copy there.
type notThereYetError struct{ what string }

func (e notThereYetError) Error() string {
	return "the " + e.what + " does not exist yet: it appears with the other instance's first copy there, unless the location is mistyped"
}

// probeRefuses returns the probe failure that keeps a pull source or received
// repository from being saved. A repository the other instance has not made
// yet is saved when it is a location that instance offers or the one already
// saved, since only its first copy is missing; anything else could be a typo.
func probeRefuses(err error, loc string, offered []pairableRepo, saved string) error {
	if !errors.As(err, new(notThereYetError)) {
		return err
	}
	if saved != "" && sameRepoLocation(loc, saved) {
		return nil
	}
	if slices.ContainsFunc(offered, func(p pairableRepo) bool { return sameRepoLocation(scrubRepoLocation(loc), p.Location) }) {
		return nil
	}
	return err
}

// receiverInventory lists a received repo's snapshots once and groups them by
// source.
func (s *Service) receiverInventory(ctx context.Context, rr store.ReceivedRepo) (ReceiverInventory, error) {
	repo, mode, err := s.receiverOpen(ctx, rr)
	if err != nil {
		return ReceiverInventory{}, err
	}
	snaps, err := s.listSnapshots(ctx, repo, mode)
	if err != nil {
		return ReceiverInventory{}, err
	}
	snaps = foldLegacyHost(withoutImages(snaps))

	type agg struct {
		host, item string
		count      int
		newestSnap restic.Snapshot
		newest     time.Time
		newestRaw  string
	}
	groups := map[string]*agg{}
	var overallNewest time.Time
	var overallNewestRaw string
	for _, snap := range snaps {
		item := receiverItemTag(snap)
		key := snap.Hostname + "\x00" + item
		g := groups[key]
		if g == nil {
			g = &agg{host: snap.Hostname, item: item}
			groups[key] = g
		}
		g.count++
		when := parseSnapshotTime(snap.Time)
		if g.newestSnap.ID == "" || when.After(g.newest) {
			g.newest = when
			g.newestSnap = snap
			g.newestRaw = snap.Time
		}
		if overallNewestRaw == "" || when.After(overallNewest) {
			overallNewest = when
			overallNewestRaw = snap.Time
		}
	}

	sources := make([]ReceiverSource, 0, len(groups))
	for _, g := range groups {
		var size int64
		// A failed stats read leaves the size at 0 instead of failing the
		// inventory.
		if g.newestSnap.ID != "" {
			if bytes, sErr := s.snapshotSize(ctx, repo, g.newestSnap, mode); sErr == nil {
				size = bytes
			}
		}
		sources = append(sources, ReceiverSource{
			Host:          g.host,
			Item:          g.item,
			SnapshotCount: g.count,
			LastReceived:  g.newestRaw,
			TotalSize:     size,
		})
	}
	sort.Slice(sources, func(i, j int) bool {
		if sources[i].Host != sources[j].Host {
			return sources[i].Host < sources[j].Host
		}
		return sources[i].Item < sources[j].Item
	})

	inv := ReceiverInventory{
		Sources:       sources,
		SnapshotCount: len(snaps),
		LastReceived:  overallNewestRaw,
	}
	// Physical repo size after dedup and compression, best-effort as above.
	if st, sErr := s.engine.Stats(ctx, repo, "raw-data", mode); sErr == nil {
		inv.TotalSize = st.TotalSize
	}
	return inv, nil
}

// foldLegacyHost gives the snapshots under restic.LegacyHost the host of the
// newest snapshot under any other. A received repository holds one sender's
// backups, and an item it sent on both sides of the switch to its own host
// would otherwise show as two sources.
func foldLegacyHost(snaps []restic.Snapshot) []restic.Snapshot {
	var host string
	var newest time.Time
	for _, sn := range snaps {
		if when := parseSnapshotTime(sn.Time); sn.Hostname != restic.LegacyHost && (host == "" || when.After(newest)) {
			host, newest = sn.Hostname, when
		}
	}
	if host == "" {
		return snaps
	}
	out := slices.Clone(snaps)
	for i := range out {
		if out[i].Hostname == restic.LegacyHost {
			out[i].Hostname = host
		}
	}
	return out
}

// claimReceiverCheck takes the in-flight slot for one received repo and
// reports false when a check is already running on it (see receiverCheckMu).
func (s *Service) claimReceiverCheck(id string) bool {
	s.receiverCheckMu.Lock()
	defer s.receiverCheckMu.Unlock()
	if s.receiverChecking[id] {
		return false
	}
	if s.receiverChecking == nil {
		s.receiverChecking = map[string]bool{}
	}
	s.receiverChecking[id] = true
	return true
}

// releaseReceiverCheck frees the slot. Deferred by every claimant, so a panic
// inside a check cannot wedge that repo's checking for the life of the process.
func (s *Service) releaseReceiverCheck(id string) {
	s.receiverCheckMu.Lock()
	delete(s.receiverChecking, id)
	s.receiverCheckMu.Unlock()
}

// errReceiverCheckBusy refuses a second check rather than queueing it: it
// would re-read the pack data the first one is reading.
var errReceiverCheckBusy = errors.New("a check is already running on this repository")

// receiverCheckExclusive is receiverCheck behind the in-flight slot. It
// returns errReceiverCheckBusy when another check holds the slot, and ctx's
// error when the check was cut off. Neither is a verdict: both callers persist
// what they get, and stored as a failed check a refusal would fire an
// integrity alert, while a check cut off would mute the next real one.
func (s *Service) receiverCheckExclusive(ctx context.Context, rr store.ReceivedRepo, readData bool) (ReceiverCheckResult, error) {
	if !s.claimReceiverCheck(rr.ID) {
		return ReceiverCheckResult{}, errReceiverCheckBusy
	}
	defer s.releaseReceiverCheck(rr.ID)
	res := s.receiverCheck(ctx, rr, readData)
	if err := ctx.Err(); err != nil && !res.OK {
		return ReceiverCheckResult{}, err
	}
	return res, nil
}

// receiverCheck runs an independent integrity check of the received repo on
// the receiving hardware: a structural restic check, or a deep
// --read-data-subset check when readData is set and the repo has a percent
// configured. A failed check comes back as a result rather than an error, so it
// is recorded as a verdict. Error is scrubbed.
func (s *Service) receiverCheck(ctx context.Context, rr store.ReceivedRepo, readData bool) ReceiverCheckResult {
	res := ReceiverCheckResult{At: time.Now().Unix()}
	repo, mode, err := s.receiverOpen(ctx, rr)
	if err != nil {
		res.Error, res.Unread = scrubError(err), true
		return res
	}
	deep := readData && rr.ReadDataPercent > 0
	if deep {
		err = s.engine.CheckData(ctx, repo, rr.ReadDataPercent, mode)
		res.RanReadData = true
	} else {
		err = s.engine.Check(ctx, repo, mode)
	}
	res.At = time.Now().Unix()
	if err != nil {
		res.Error = scrubError(err)
		return res
	}
	res.OK = true
	return res
}

// receiverItemTag returns the first recognized BombVault item tag of a
// snapshot: container:, vm:, fileset:, dbdump:, appexport: or zfs: with a
// name, or flash or config. Snapshots without one return "untagged" so they
// still show up.
func receiverItemTag(snap restic.Snapshot) string {
	for _, tag := range snap.Tags {
		switch {
		case strings.HasPrefix(tag, "container:") && len(tag) > len("container:"),
			strings.HasPrefix(tag, "vm:") && len(tag) > len("vm:"),
			strings.HasPrefix(tag, "fileset:") && len(tag) > len("fileset:"),
			strings.HasPrefix(tag, dbDumpIdentityPrefix) && len(tag) > len(dbDumpIdentityPrefix),
			strings.HasPrefix(tag, appExportTagPrefix) && len(tag) > len(appExportTagPrefix),
			strings.HasPrefix(tag, "zfs:") && len(tag) > len("zfs:"):
			return tag
		case tag == "flash", tag == "config":
			return tag
		}
	}
	return "untagged"
}

// parseSnapshotTime parses a restic snapshot Time string (RFC3339, usually with
// nanoseconds and a numeric zone). A parse failure yields the zero time, which
// sorts oldest, so a malformed timestamp never wins "newest".
func parseSnapshotTime(s string) time.Time {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}
