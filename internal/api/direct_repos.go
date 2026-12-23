package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

var errNestedLocation = errors.New("this location lies inside another repository or target, or contains one")

// errCopyOnOwnFolder refuses a copy of a section at the place its own folder
// lies: it would copy every backup onto itself and fail on every run.
var errCopyOnOwnFolder = errors.New("the section keeps its own folder at this place, so a copy there would land on itself")

// errOwnFolderOnCopy refuses an own folder typed in at the place a copy of the
// section lies, for the same reason. Moving the own folder there from the
// storage page ends that copy instead.
var errOwnFolderOnCopy = errors.New("a copy of the section lies at this place, so its backups would be copied onto themselves; move the own folder there in the Own folders card of that storage location, which ends that copy")

// errOwnFolderOnTypedCopy is errOwnFolderOnCopy for a copy typed in by hand.
// Its storage location has no Own folders card, so the copy has to go first.
var errOwnFolderOnTypedCopy = errors.New("a copy of the section typed in by hand lies at this place, so its backups would be copied onto themselves; remove that storage location and keep its backups, then the own folder can go there")

// ownFolderOnCopy refuses an own folder at the place of the copy t, which
// follows a storage location or was typed in by hand.
func ownFolderOnCopy(t store.OffsiteTarget) error {
	if t.DestinationID == "" {
		return errOwnFolderOnTypedCopy
	}
	return errOwnFolderOnCopy
}

// errPlaceUnchecked is a place whose repository could not be read for the
// check before an own folder takes it from a switched-off copy.
var errPlaceUnchecked = errors.New("the repository at this place could not be checked, so nothing was changed")

// leftoverCheckTimeout bounds the look at a remote place a save waits for.
const leftoverCheckTimeout = 2 * time.Minute

// leftoverCopyOpens checks that the section's key opens what the switched-off
// copy t left at loc, with the copy's sign-in, before the own folder takes the
// place and the row goes. An empty place passes.
func (s *Service) leftoverCopyOpens(settings store.Settings, t store.OffsiteTarget, loc string) error {
	ctx, cancel := context.WithTimeout(context.Background(), leftoverCheckTimeout)
	defer cancel()
	mode := s.applyTargetCreds(s.ModeFor(settings), settings, t)
	if !restic.IsRemoteRepo(loc) && localRepoMissing(loc) {
		return nil
	}
	err := s.engine.RepoOpensErr(ctx, loc, mode)
	switch {
	case err == nil, isRepoUninitialized(err):
		return nil
	case isWrongKey(err):
		return errRepoWrongKey
	}
	return fmt.Errorf("%w: %w", errPlaceUnchecked, err)
}

// nestedLocationErr is errNestedLocation with the place in the way, so the
// refusal can show which one it is.
type nestedLocationErr struct {
	what string
	at   string
}

func (e *nestedLocationErr) Error() string { return errNestedLocation.Error() + ": " + e.what }

func (e *nestedLocationErr) Unwrap() error { return errNestedLocation }

var errMirroredField = errors.New("a direct repository takes this value from its target; change it there")

var errForeignDomain = errors.New("that direct repository belongs to a target of another domain")

var errTargetInUse = errors.New("this target's direct repository is still in use")

// errRestPathTooDeep refuses a rest-server location more than two path levels
// down, or deeper than its target where a reverse proxy adds a path prefix:
// rest-server creates a repository at /repo/ or /user/repo/ and answers 404
// below that, so the test would call the place empty and the create fail.
var errRestPathTooDeep = errors.New("a rest-server creates repositories at most two folders deep")

// errDirectAccessDenied marks a direct-repository probe that reached the
// backend but was turned away: the key does not cover this particular place,
// most often because it is scoped to the target's own folder rather than the
// one above it.
var errDirectAccessDenied = errors.New("the key cannot read this place")

// restStatus403 matches 403 as a status code rather than as three digits
// inside a longer number, the same way restStatus401 does.
var restStatus403 = regexp.MustCompile(`(^|[^0-9])403([^0-9]|$)`)

// isAccessDenied reports whether a direct-repository probe's error means the
// backend was reached and refused the key, rather than being unreachable or
// simply empty. S3 and B2 answer "Access Denied"; a rest-server answers 401
// or 403.
func isAccessDenied(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	noSpace := strings.ReplaceAll(msg, " ", "")
	return strings.Contains(noSpace, "accessdenied") || strings.Contains(msg, "forbidden") ||
		isAuthRefusal(msg) || restStatus403.MatchString(msg)
}

// targetUseView is the JSON shape of the store.TargetUse a refused off-site
// target delete carries back, so the SPA can point at what is still using the
// direct repository.
func targetUseView(u store.TargetUse) map[string]any {
	domains := u.DefaultDomains
	if domains == nil {
		domains = []string{}
	}
	return map[string]any{"directRepoId": u.CompanionID, "items": u.Items, "defaultDomains": domains}
}

// repoLocationsOverlap reports whether two locations are the same place or one
// lies inside the other, path element by path element.
func repoLocationsOverlap(a, b string) bool {
	storeA, pathA := locationParts(a)
	storeB, pathB := locationParts(b)
	if storeA != storeB {
		return false
	}
	if len(pathA) > len(pathB) {
		pathA, pathB = pathB, pathA
	}
	return slices.Equal(pathA, pathB[:len(pathA)])
}

// locationParts splits a location into the store it lives in (scheme with host,
// bucket or remote, empty for a local path) and the path elements below it.
// Credentials in a URL do not name a different place.
func locationParts(loc string) (string, []string) {
	loc = strings.TrimSpace(loc)
	if !restic.IsRemoteRepo(loc) {
		return "", pathElements(filepath.ToSlash(filepath.Clean(loc)))
	}
	scheme, rest, _ := strings.Cut(loc, ":")
	switch scheme {
	case "rest", "s3":
		host, path, _ := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(rest, "https://"), "http://"), "/")
		return scheme + ":" + hostOnly(host), pathElements(path)
	case "sftp":
		if url, ok := strings.CutPrefix(rest, "//"); ok {
			host, path, _ := strings.Cut(url, "/")
			return scheme + ":" + hostOnly(host), pathElements(path)
		}
		host, path, _ := strings.Cut(rest, ":")
		return scheme + ":" + hostOnly(host), pathElements(path)
	}
	name, path, _ := strings.Cut(rest, ":")
	return scheme + ":" + name, pathElements(path)
}

func hostOnly(host string) string {
	if i := strings.LastIndexByte(host, '@'); i >= 0 {
		host = host[i+1:]
	}
	return strings.ToLower(host)
}

func pathElements(p string) []string {
	var out []string
	for _, e := range strings.Split(p, "/") {
		if e != "" && e != "." {
			out = append(out, e)
		}
	}
	return out
}

// locationSelf is what the location being checked already stands for, so
// locationClash does not hold a place against itself: rows by id, the domain
// whose own repository or off-site field it is, and whether it is a target.
type locationSelf struct {
	ids    []string
	own    string
	field  string
	target bool
}

// shared reports whether this is a place other rows may name as well: a
// domain's own repository, a domain's off-site destination or an off-site
// target. A named repository owns its place alone, so that every question
// asked about that place has one answer.
func (s locationSelf) shared() bool { return s.own != "" || s.field != "" || s.target }

// clashCandidate resolves one place locationClash holds a location against.
// A place that does not resolve is left out of the check and said out loud: a
// clash nobody finds is a second row over one place.
func (s *Service) clashCandidate(kind, name, location string) (string, bool) {
	loc, err := s.resolveRepo(location)
	if err != nil {
		log.Printf("api: location check: the %s %q does not resolve, so this location was not held against it: %v", kind, name, err) //nolint:gosec // G706: the kind is fixed text and the name is %q-quoted
		return "", false
	}
	return loc, true
}

// locationClash refuses a location that holds or lies inside a domain
// repository, an off-site field, an off-site target or a named repository, and
// a second row over a named repository's place. A target the storage page does
// not list is left out, since nobody could see or remove what stands in the
// way.
func (s *Service) locationClash(settings store.Settings, loc string, self locationSelf) error {
	// Two domains on one destination is a setup people run today, so only
	// nesting is refused between places that may be shared.
	clashes := func(other string) bool {
		return repoLocationsOverlap(other, loc) && (!self.shared() || !sameRepoLocation(other, loc))
	}
	for _, d := range offsiteConfigDomains {
		own, oErr := s.repoFor(settings, d, "local")
		switch {
		case errors.Is(oErr, ErrNoLocation):
		case oErr != nil:
			log.Printf("api: location check: the %s domain's own repository does not resolve, so this location was not held against it: %v", d, oErr) //nolint:gosec // G706: the domain is a fixed literal
		case d == self.field && sameRepoLocation(own, loc):
			return errCopyOnOwnFolder
		case d != self.own && clashes(own):
			return &nestedLocationErr{what: "the " + d + " domain's own repository", at: own}
		}
		if off := offsiteRepoFromSettings(d, settings); off != "" && d != self.field {
			offLoc, ok := s.clashCandidate("off-site destination of the domain", d, off)
			switch {
			case !ok:
			case d == self.own && sameRepoLocation(offLoc, loc):
				field, _, err := s.store.FieldOffsiteTarget(d)
				if err != nil {
					return fmt.Errorf("read the off-site field of the %s domain: %w", d, err)
				}
				return ownFolderOnCopy(field)
			case clashes(offLoc):
				return &nestedLocationErr{what: "the " + d + " domain's off-site destination", at: offLoc}
			}
		}
	}
	targets, err := s.store.ListOffsiteTargets()
	if err != nil {
		return fmt.Errorf("read the off-site targets to check this location: %w", err)
	}
	destinations, err := s.store.ListDestinations()
	if err != nil {
		return fmt.Errorf("read the destinations to check this location: %w", err)
	}
	ids := destinationIDs(destinations)
	for _, t := range targets {
		if slices.Contains(self.ids, t.ID) {
			continue
		}
		// A copy of the section itself counts even where the page lists it
		// nowhere, since it still lands on the own folder. One switched off
		// with its off-site field copies nothing, and the save that puts the
		// own folder there takes it away; its backups stay as the own
		// folder's, so the section's key has to open them.
		hidden := hiddenTarget(t, settings, ids)
		tLoc, ok := s.clashCandidate("off-site destination", t.Name, t.Repo)
		switch {
		case !ok:
		case t.Domain == self.own && sameRepoLocation(tLoc, loc) && hidden && t.DestinationID == "":
			if err := s.leftoverCopyOpens(settings, t, tLoc); err != nil {
				return err
			}
		case t.Domain == self.own && sameRepoLocation(tLoc, loc):
			return ownFolderOnCopy(t)
		case !hidden && clashes(tLoc):
			return &nestedLocationErr{what: fmt.Sprintf("the off-site destination %q", t.Name), at: tLoc}
		}
	}
	named, err := s.store.ListNamedRepos()
	if err != nil {
		return fmt.Errorf("read the repositories to check this location: %w", err)
	}
	for _, r := range named {
		if slices.Contains(self.ids, r.ID) {
			continue
		}
		if other, ok := s.clashCandidate("repository", s.repoName(r), r.Repo); ok && repoLocationsOverlap(other, loc) {
			return &nestedLocationErr{what: "another repository", at: other}
		}
	}
	return nil
}

// directSuggestion is the location a target's direct repository is created at.
type directSuggestion struct {
	Location string `json:"location"`
}

// directLocationFor derives where a target's direct repository goes: beside
// the target. A target at the root of its bucket, its remote or a rest-server
// has nothing beside it the same key may reach, since a rest-server running
// --private-repos gives a user only the tree under its own name, so there the
// direct repository takes a folder inside the target, which restic leaves
// alone.
func directLocationFor(target store.OffsiteTarget) directSuggestion {
	loc := strings.TrimRight(strings.TrimSpace(target.Repo), "/:")
	if !atStoreRoot(loc) {
		return directSuggestion{Location: loc + "-direct"}
	}
	place, _ := locationParts(loc)
	scheme, _, _ := strings.Cut(place, ":")
	name := target.Domain + "-direct"
	switch {
	case scheme == "rest", scheme == "s3", strings.HasPrefix(loc, "sftp://"):
		return directSuggestion{Location: loc + "/" + name}
	case scheme == "gs", scheme == "azure", scheme == "swift":
		return directSuggestion{Location: loc + ":/" + name}
	}
	return directSuggestion{Location: loc + ":" + name}
}

// atStoreRoot reports whether a remote location is the root of its bucket,
// remote or rest-server, or a rest-server user's root.
func atStoreRoot(loc string) bool {
	place, elems := locationParts(loc)
	scheme, _, _ := strings.Cut(place, ":")
	switch scheme {
	case "rest", "s3":
		return len(elems) < 2
	case "sftp", "rclone", "b2", "gs", "azure", "swift":
		return len(elems) == 0
	}
	return false
}

// insideOwnTarget reports whether loc is the folder inside target that
// directLocationFor gives a target at the root of its store.
func insideOwnTarget(target store.OffsiteTarget, loc string) bool {
	tLoc := strings.TrimRight(strings.TrimSpace(target.Repo), "/:")
	return atStoreRoot(tLoc) && sameRepoLocation(directLocationFor(target).Location, loc)
}

// directLocation checks a direct repository location the way the Repositories
// card checks any named one, plus the overlap rule, and returns it resolved.
func (s *Service) directLocation(settings store.Settings, target store.OffsiteTarget, location string) (string, error) {
	if _, _, onCard := cardFolder(s.cfg.AndroidStorage, location); !onCard {
		if err := staticNamedRepoRefusals(location, s.cfg.HostMountRoot, s.cfg.HostSourceRoot); err != nil {
			return "", err
		}
	}
	loc, err := s.resolveRepo(strings.TrimSpace(location))
	if err != nil {
		return "", err
	}
	if place, elems := locationParts(loc); strings.HasPrefix(place, "rest:") && len(elems) > restDepth(target) {
		return "", errRestPathTooDeep
	}
	self := locationSelf{}
	if insideOwnTarget(target, loc) {
		if self, err = s.targetSelf(target.ID, target); err != nil {
			return "", err
		}
		self.target = false
	}
	if err := s.locationClash(settings, loc, self); err != nil {
		return "", err
	}
	return loc, nil
}

// targetSelf is what a target's own location stands for: the target, the
// direct repository it may hold inside it, and the domain's off-site field
// when the target is the one that field describes. id is "" for a target not
// saved yet.
func (s *Service) targetSelf(id string, target store.OffsiteTarget) (locationSelf, error) {
	self := locationSelf{target: true}
	if id == "" {
		return self, nil
	}
	self.ids = []string{id}
	field, ok, err := s.store.FieldOffsiteTarget(target.Domain)
	if err != nil {
		return self, err
	}
	if ok && field.ID == id {
		self.field = target.Domain
	}
	direct, found, err := s.store.CompanionFor(id)
	if err != nil {
		return self, err
	}
	if found && insideOwnTarget(target, direct.Repo) {
		self.ids = append(self.ids, direct.ID)
	}
	return self, nil
}

// restDepth is how many path levels a direct repository beside target may
// have on a rest-server: two, or the target's own depth behind a path prefix.
func restDepth(target store.OffsiteTarget) int {
	place, elems := locationParts(target.Repo)
	if strings.HasPrefix(place, "rest:") {
		return max(2, len(elems))
	}
	return 2
}

// probeDirectLocation is the create dialog's connection test. It opens location
// with the target's credentials and writes nothing; a local path that does not
// exist yet, or is empty, counts as reachable and empty.
func (s *Service) probeDirectLocation(ctx context.Context, target store.OffsiteTarget, location string) (reachable, initialized bool, err error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return false, false, fmt.Errorf("read settings: %w", err)
	}
	if location, err = unhideLocation(location, target.Repo); err != nil {
		return false, false, err
	}
	loc, err := s.directLocation(settings, target, location)
	if err != nil {
		return false, false, err
	}
	if !restic.IsRemoteRepo(loc) {
		entries, rErr := os.ReadDir(loc)
		if errors.Is(rErr, fs.ErrNotExist) || (rErr == nil && len(entries) == 0) {
			return true, false, nil
		}
	}
	reachable, initialized, err = s.probeOffsiteRepo(ctx, loc, s.offsiteModeForTarget(settings, target))
	var pathUser *restPathUserErr
	if err != nil && !errors.As(err, &pathUser) && isAccessDenied(err) {
		err = fmt.Errorf("%w: %s", errDirectAccessDenied, err.Error())
	}
	return reachable, initialized, err
}

// offsiteTargetParam reads {id} as an off-site target of a domain that can
// have a direct repository, and writes the refusal itself when there is none.
// The domain is checked here rather than only on the create, so the dialog
// cannot suggest and probe a location for a target that can never take one.
func (h *Handler) offsiteTargetParam(w http.ResponseWriter, r *http.Request) (store.OffsiteTarget, bool) {
	target, ok, err := h.store.GetOffsiteTarget(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return store.OffsiteTarget{}, false
	}
	if !ok || !validPlacementDomain(target.Domain) {
		placementFail(w, errUnknownOffsiteTarget, nil)
		return store.OffsiteTarget{}, false
	}
	return target, true
}

// handleGetDirectRepo serves GET /api/offsite/targets/{id}/direct: the target's
// direct repository, null while there is none, and where the dialog starts.
func (h *Handler) handleGetDirectRepo(w http.ResponseWriter, r *http.Request) {
	target, ok := h.offsiteTargetParam(w, r)
	if !ok {
		return
	}
	direct, found, err := h.store.CompanionFor(target.ID)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	var repo any
	if found {
		repo = h.namedRepoViews([]store.OffsiteTarget{direct})[0]
	}
	suggestion := directLocationFor(target)
	suggestion.Location = scrubRepoLocation(suggestion.Location)
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"repo": repo, "suggestion": suggestion}))
}

// handleTestDirectLocation serves POST /api/offsite/targets/{id}/direct/test.
func (h *Handler) handleTestDirectLocation(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Location string `json:"location"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	target, ok := h.offsiteTargetParam(w, r)
	if !ok {
		return
	}
	if !h.signInStaysHome(w, r, store.SignInPlace{Repo: body.Location, CredsRef: target.CredsRef}) {
		return
	}
	reachable, initialized, err := h.svc.probeDirectLocation(r.Context(), target, body.Location)
	if err != nil {
		placementFail(w, err, nil)
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"reachable": reachable, "initialized": initialized}))
}

// opensWith is one bounded RepoOpens, so a dead backend cannot hold a request.
func (s *Service) opensWith(ctx context.Context, loc string, mode restic.Mode) bool {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return s.engine.RepoOpens(ctx, loc, mode)
}

// createDirectRepo is "Create and use" in the create dialog. It sets up the
// restic repository with the target's credentials and only then writes the row,
// so a dialog that is cancelled leaves nothing in the bucket.
func (s *Service) createDirectRepo(ctx context.Context, targetID, name, location string) (store.OffsiteTarget, error) {
	target, ok, err := s.store.GetOffsiteTarget(targetID)
	if err != nil {
		return store.OffsiteTarget{}, err
	}
	if !ok || !validPlacementDomain(target.Domain) {
		return store.OffsiteTarget{}, errUnknownOffsiteTarget
	}
	_, taken, err := s.store.CompanionFor(targetID)
	if err != nil {
		return store.OffsiteTarget{}, err
	}
	if taken {
		return store.OffsiteTarget{}, store.ErrCompanionTaken
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return store.OffsiteTarget{}, fmt.Errorf("read settings: %w", err)
	}
	if location, err = unhideLocation(location, target.Repo); err != nil {
		return store.OffsiteTarget{}, err
	}
	loc, err := s.directLocation(settings, target, location)
	if err != nil {
		return store.OffsiteTarget{}, err
	}
	// Creating a repository here is the user's own say that one which was here
	// before is gone for good.
	if restic.IsRemoteRepo(loc) {
		if err := s.startOverAt(loc); err != nil {
			return store.OffsiteTarget{}, err
		}
	}
	opened, err := s.ensureRepo(ctx, loc, s.offsiteModeForTarget(settings, target))
	if err != nil {
		return store.OffsiteTarget{}, err
	}
	if !opened {
		return store.OffsiteTarget{}, errRepoUnopened
	}
	return s.store.CreateCompanionRepo(targetID, name, location)
}

// directOf is the target a direct repository without a name of its own goes by;
// the interface adds the word for "direct" in the reader's language. It is ""
// for every other repository.
func (s *Service) directOf(r store.OffsiteTarget) string {
	if r.Name != "" || r.CompanionOf == "" {
		return ""
	}
	t, ok, err := s.store.GetOffsiteTarget(r.CompanionOf)
	if err != nil || !ok {
		return scrubRepoLocation(r.Repo)
	}
	return placementTargetName(t)
}

// repoName names a named repository in a server message, which is English.
func (s *Service) repoName(r store.OffsiteTarget) string {
	if target := s.directOf(r); target != "" {
		return target + " direct"
	}
	return r.Name
}

// repoInUseErr is a repo-in-use refusal carrying what still points at the
// repository, so the answer can name it the way the delete route does.
type repoInUseErr struct{ use store.NamedRepoUse }

func (e *repoInUseErr) Error() string { return errRepoInUse.Error() }

func (e *repoInUseErr) Is(target error) bool { return target == errRepoInUse }

// namedRepoUse counts what points at a named repository: the same two
// questions the guarded writes ask inside their own transaction.
func (s *Service) namedRepoUse(repoID string) (store.NamedRepoUse, error) {
	items, err := s.store.ItemsUsingNamedRepo(repoID)
	if err != nil {
		return store.NamedRepoUse{}, err
	}
	defaults, err := s.store.ListPlacementDefaults()
	if err != nil {
		return store.NamedRepoUse{}, err
	}
	use := store.NamedRepoUse{Items: items, DefaultDomains: []string{}}
	for _, d := range defaults {
		if d.Home == repoID {
			use.DefaultDomains = append(use.DefaultDomains, d.Domain)
		}
	}
	slices.Sort(use.DefaultDomains)
	return use, nil
}

// connectDirectRepo is "Connect with <target>" after Discover found bv:direct
// snapshots in a plain named repository. The repository has to open with the
// target's credentials before it is linked.
//
// A repository an item or a default still uses is refused: linking it would
// age its whole history under the target's rules and stop its off-site copies,
// without anybody having chosen either.
func (s *Service) connectDirectRepo(ctx context.Context, repoID, targetID string) (store.OffsiteTarget, error) {
	repo, err := s.store.GetNamedRepo(repoID)
	if err != nil {
		return store.OffsiteTarget{}, errors.New("no such repository")
	}
	if repo.CompanionOf != "" && repo.CompanionOf != targetID {
		return store.OffsiteTarget{}, errors.New("this repository already belongs to another target")
	}
	target, ok, err := s.store.GetOffsiteTarget(targetID)
	if err != nil {
		return store.OffsiteTarget{}, err
	}
	if !ok || !validPlacementDomain(target.Domain) {
		return store.OffsiteTarget{}, errUnknownOffsiteTarget
	}
	use, err := s.namedRepoUse(repoID)
	if err != nil {
		return store.OffsiteTarget{}, err
	}
	if use.InUse() {
		return store.OffsiteTarget{}, &repoInUseErr{use: use}
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return store.OffsiteTarget{}, fmt.Errorf("read settings: %w", err)
	}
	loc, err := s.resolveRepo(repo.Repo)
	if err != nil {
		return store.OffsiteTarget{}, err
	}
	if !s.opensWith(ctx, loc, s.offsiteModeForTarget(settings, target)) {
		return store.OffsiteTarget{}, errors.New("the repository does not open with the target's credentials, so it was not connected")
	}
	if err := s.store.ConnectCompanion(repoID, targetID); err != nil {
		return store.OffsiteTarget{}, err
	}
	return s.store.GetNamedRepo(repoID)
}

// importedLink is the link a new row from a settings file gets: its target,
// when that target exists here and has no direct repository yet, otherwise
// none, with lost true when the file named a target that could not be used.
func (h *Handler) importedLink(companionOf string) (id string, lost bool, err error) {
	companionOf = strings.TrimSpace(companionOf)
	if companionOf == "" {
		return "", false, nil
	}
	_, isTarget, err := h.store.GetOffsiteTarget(companionOf)
	if err != nil {
		return "", false, err
	}
	_, taken, err := h.store.CompanionFor(companionOf)
	if err != nil {
		return "", false, err
	}
	if !isTarget || taken {
		return "", true, nil
	}
	return companionOf, false, nil
}

// handleCreateDirectRepo is POST /api/repos with companionOf. Everything but the
// name and the location comes from the target.
func (h *Handler) handleCreateDirectRepo(w http.ResponseWriter, r *http.Request, body namedRepoBody) {
	if fields := lockedFieldsSet(body); len(fields) > 0 {
		placementFail(w, errMirroredField, map[string]any{"fields": fields})
		return
	}
	var name, loc string
	if body.Name != nil {
		name = *body.Name
	}
	if body.Repo != nil {
		loc = *body.Repo
	}
	targetID := strings.TrimSpace(*body.CompanionOf)
	if !h.targetSignInStaysHome(w, r, targetID, func() (string, error) { return loc, nil }) {
		return
	}
	row, err := h.svc.createDirectRepo(r.Context(), targetID, name, loc)
	if err != nil {
		placementFail(w, err, nil)
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"repo": h.namedRepoViews([]store.OffsiteTarget{row})[0]}))
}

// targetSignInStaysHome is signInStaysHome for the sign-in of a target at the
// place of its direct repository.
func (h *Handler) targetSignInStaysHome(w http.ResponseWriter, r *http.Request, targetID string, repo func() (string, error)) bool {
	return h.staysHome(w, r, func() (bool, error) {
		target, _, err := h.store.GetOffsiteTarget(targetID)
		if err != nil {
			return false, err
		}
		loc, err := repo()
		if err != nil {
			return false, err
		}
		return h.svc.placeTravels(store.SignInPlace{Repo: loc, CredsRef: target.CredsRef})
	})
}

// lockedFieldsSet names the mirrored fields a direct repository's create body
// sets; only its name and location are the caller's to choose, everything
// else has to be set on the target instead.
func lockedFieldsSet(b namedRepoBody) []string {
	var fields []string
	add := func(name string, set bool) {
		if set {
			fields = append(fields, name)
		}
	}
	add("credsRef", b.CredsRef != nil)
	add("storageClass", b.StorageClass != nil)
	add("connections", b.Connections != nil)
	add("limitUpload", b.LimitUpload != nil)
	add("limitDownload", b.LimitDownload != nil)
	add("immutable", b.Immutable != nil)
	add("compression", b.Compression != nil)
	add("enabled", b.Enabled != nil)
	add("offPremises", b.OffPremises != nil)
	return fields
}

// mirroredFieldsChanged names the fields an edit to a direct repository sends
// that differ from the stored row: everything but its name and on/off switch,
// which come from the target rather than the edit.
func mirroredFieldsChanged(b namedRepoBody, row store.OffsiteTarget) []string {
	differs := func(p *string, stored string) bool { return p != nil && strings.TrimSpace(*p) != stored }
	var fields []string
	add := func(name string, changed bool) {
		if changed {
			fields = append(fields, name)
		}
	}
	add("repo", differs(b.Repo, row.Repo))
	add("credsRef", differs(b.CredsRef, row.CredsRef))
	add("storageClass", b.StorageClass != nil && !strings.EqualFold(strings.TrimSpace(*b.StorageClass), row.StorageClass))
	add("connections", b.Connections != nil && *b.Connections != row.Connections)
	add("limitUpload", b.LimitUpload != nil && *b.LimitUpload != row.LimitUpload)
	add("limitDownload", b.LimitDownload != nil && *b.LimitDownload != row.LimitDownload)
	add("immutable", b.Immutable != nil && *b.Immutable != row.Immutable)
	add("compression", b.Compression != nil && normalizedCompression(strings.ToLower(strings.TrimSpace(*b.Compression))) != normalizedCompression(row.Compression))
	add("offPremises", b.OffPremises != nil && *b.OffPremises != row.OffPremises)
	return fields
}

// directTags is DirectTag for a backup into a direct repository, so every
// retention that is not the row's own keeps the snapshot.
func (s *Service) directTags(settings store.Settings, domain, repo string) []string {
	if s.refFor(settings, domain, repo).Named.CompanionOf != "" {
		return []string{restic.DirectTag}
	}
	return nil
}

// withTags appends extra in a fresh slice; the orchestrators reuse theirs.
func withTags(tags, extra []string) []string {
	if len(extra) == 0 {
		return tags
	}
	return append(slices.Clone(tags), extra...)
}

// handleConnectRepo serves POST /api/repos/{id}/connect.
func (h *Handler) handleConnectRepo(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TargetID string `json:"targetId"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	repoID, targetID := strings.TrimSpace(r.PathValue("id")), strings.TrimSpace(body.TargetID)
	if !h.targetSignInStaysHome(w, r, targetID, func() (string, error) {
		repo, err := h.store.GetNamedRepo(repoID)
		return repo.Repo, err
	}) {
		return
	}
	row, err := h.svc.connectDirectRepo(r.Context(), repoID, targetID)
	var inUse *repoInUseErr
	if errors.As(err, &inUse) {
		placementFail(w, err, map[string]any{"items": inUse.use.Items, "defaultDomains": inUse.use.DefaultDomains})
		return
	}
	if err != nil {
		placementFail(w, err, nil)
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"repo": h.namedRepoViews([]store.OffsiteTarget{row})[0]}))
}

// saveWarning is a warning the answer of a save carries about a direct repository.
type saveWarning struct {
	Code       string `json:"code"` // "direct-retention-lowered" | "direct-append-only-off" | "direct-creds-kept"
	TargetID   string `json:"targetId"`
	TargetName string `json:"targetName"`
	Items      int    `json:"items"`
}

// retentionLowered reports whether after keeps fewer snapshots than before. All
// zero keeps everything, and the dimensions add up, so any one that shrinks
// keeps less.
func retentionLowered(before, after restic.RetentionPolicy) bool {
	if !after.Any() {
		return false
	}
	if !before.Any() {
		return true
	}
	return after.KeepLast < before.KeepLast || after.KeepDaily < before.KeepDaily ||
		after.KeepWeekly < before.KeepWeekly || after.KeepMonthly < before.KeepMonthly ||
		after.KeepYearly < before.KeepYearly
}

// directSaveWarnings compares a target before and after a save and reports what
// the change means for items whose only copy is in its direct repository.
func (s *Service) directSaveWarnings(before, after store.OffsiteTarget) ([]saveWarning, error) {
	out := []saveWarning{}
	lowered := retentionLowered(targetOffsiteRetentionPolicy(before), targetOffsiteRetentionPolicy(after))
	appendOnlyOff := before.Immutable && !after.Immutable
	if !lowered && !appendOnlyOff {
		return out, nil
	}
	direct, ok, err := s.store.CompanionFor(after.ID)
	if err != nil || !ok {
		return out, err
	}
	n, err := s.store.ItemsUsingNamedRepo(direct.ID)
	if err != nil || n == 0 {
		return out, err
	}
	w := saveWarning{TargetID: after.ID, TargetName: placementTargetName(after), Items: n}
	if lowered {
		w.Code = "direct-retention-lowered"
		out = append(out, w)
	}
	if appendOnlyOff {
		w.Code = "direct-append-only-off"
		out = append(out, w)
	}
	return out, nil
}

// mirrorDirectCreds opens a target's direct repository with the target's
// current credentials and mirrors them when it opens, which retires any set
// kept for it. When it does not, the row keeps its selector and the answer is
// a direct-creds-kept warning.
func (s *Service) mirrorDirectCreds(ctx context.Context, targetID string) (*saveWarning, error) {
	target, ok, err := s.store.GetOffsiteTarget(targetID)
	if err != nil || !ok {
		return nil, err
	}
	direct, ok, err := s.store.CompanionFor(targetID)
	if err != nil || !ok {
		return nil, err
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, fmt.Errorf("read settings: %w", err)
	}
	loc, err := s.resolveRepo(direct.Repo)
	if err != nil {
		return nil, err
	}
	if !s.opensWith(ctx, loc, s.offsiteModeForTarget(settings, target)) {
		n, err := s.store.ItemsUsingNamedRepo(direct.ID)
		if err != nil || n == 0 {
			return nil, err
		}
		return &saveWarning{Code: "direct-creds-kept", TargetID: target.ID, TargetName: placementTargetName(target), Items: n}, nil
	}
	if _, err := s.store.MirrorCompanionCreds(targetID); err != nil {
		return nil, err
	}
	s.dropKeptCreds(direct.ID)
	return nil, nil
}

// keepDirectCreds runs after a save of credential values that left a direct
// repository unable to open with its target's, and reports whether the
// repository still runs on the values from before, as the direct-creds-kept
// warning says. When the save changed its own values too and they fail, it
// moves to a set holding the old values, but only once those have opened it,
// so a server that was down during the save does not pin it to a key about to
// be revoked.
func (s *Service) keepDirectCreds(ctx context.Context, before store.Settings, direct, target store.OffsiteTarget) (bool, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return false, fmt.Errorf("read settings: %w", err)
	}
	old, err := s.decodeCloudFor(before, direct.CredsRef)
	if err != nil {
		return false, err
	}
	mode := s.offsiteModeForTarget(settings, direct)
	if slices.Equal(cloudEnv(old), mode.Env) {
		return true, nil
	}
	loc, err := s.resolveRepo(direct.Repo)
	if err != nil {
		return false, err
	}
	if !slices.Equal(mode.Env, s.offsiteModeForTarget(settings, target).Env) && s.opensWith(ctx, loc, mode) {
		return false, nil
	}
	mode.Env = cloudEnv(old)
	if !s.opensWith(ctx, loc, mode) {
		return false, nil
	}
	kept := CloudCredSet{ID: newCredSetID(), Name: cmp.Or(direct.Name, s.directOf(direct)), KeptFor: direct.ID, CloudCreds: old}
	if err := s.editCloudCredSets(func(sets []CloudCredSet) []CloudCredSet { return append(sets, kept) }); err != nil {
		return false, err
	}
	// The set is written first, so a direct repository never names one that is
	// not there. One the swap did not use is left to dropKeptCreds.
	swapped, err := s.store.SwapCompanionCreds(direct.ID, direct.CredsRef, kept.ID)
	s.dropKeptCreds(direct.ID)
	return swapped, err
}

// dropKeptCreds removes the sets kept for a direct repository that nothing
// names any more. A set the user made carries no marker and is never touched.
// A failure only leaves a set behind for the next call, so it is logged.
func (s *Service) dropKeptCreds(directID string) {
	inUse, err := s.store.CredsRefsInUse()
	if err == nil {
		err = s.editCloudCredSets(func(sets []CloudCredSet) []CloudCredSet {
			return slices.DeleteFunc(sets, func(c CloudCredSet) bool { return c.KeptFor == directID && !inUse[c.ID] })
		})
	}
	if err != nil {
		log.Printf("api: repository %s: could not remove the credential sets kept for it: %v", directID, err) //nolint:gosec // G706: the id is store-generated
	}
}

// targetSaveWarnings is what a saved target means for its direct repository.
// The save stands either way, so a failed read is logged, not returned.
func (s *Service) targetSaveWarnings(ctx context.Context, before, after store.OffsiteTarget) []saveWarning {
	out, err := s.directSaveWarnings(before, after)
	if err != nil {
		log.Printf("api: target %s: could not check its direct repository after a save: %v", after.ID, err) //nolint:gosec // G706: the id is store-generated
		out = []saveWarning{}
	}
	direct, ok, err := s.store.CompanionFor(after.ID)
	if err != nil || !ok || direct.CredsRef == after.CredsRef {
		return out
	}
	w, err := s.mirrorDirectCreds(ctx, after.ID)
	if err != nil {
		log.Printf("api: target %s: could not probe its direct repository with the new credentials: %v", after.ID, err) //nolint:gosec // G706: the id is store-generated
		return out
	}
	if w != nil {
		out = append(out, *w)
	}
	return out
}

// directCredsWarnings runs mirrorDirectCreds for the direct repositories pick
// selects after a save of credential values, and keepDirectCreds for those it
// warns about. The warning stands only for a repository that still runs on the
// values from before. before is the settings row as it was ahead of the save.
func (s *Service) directCredsWarnings(ctx context.Context, before store.Settings, pick func(direct, target store.OffsiteTarget) bool) []saveWarning {
	out := []saveWarning{}
	repos, err := s.store.ListNamedRepos()
	if err != nil {
		log.Printf("api: could not read the direct repositories after a credential save: %v", err)
		return out
	}
	for _, d := range repos {
		if d.CompanionOf == "" {
			continue
		}
		target, ok, err := s.store.GetOffsiteTarget(d.CompanionOf)
		if err != nil {
			log.Printf("api: repository %s: could not read its target: %v", d.ID, err) //nolint:gosec // G706: the id is store-generated
			continue
		}
		if !ok || !pick(d, target) {
			continue
		}
		w, err := s.mirrorDirectCreds(ctx, target.ID)
		if err != nil {
			log.Printf("api: repository %s: could not probe it with the new credentials: %v", d.ID, err) //nolint:gosec // G706: the id is store-generated
			continue
		}
		if w == nil {
			continue
		}
		kept, err := s.keepDirectCreds(ctx, before, d, target)
		if err != nil {
			log.Printf("api: repository %s: could not keep the credentials it opened with: %v", d.ID, err) //nolint:gosec // G706: the id is store-generated
		}
		if kept {
			out = append(out, *w)
		}
	}
	return out
}

type directFinding struct {
	RepoID     string
	Name       string
	Candidates []store.OffsiteTarget // the domain's targets without a direct repository, <location>-direct first
}

// holdsDirect reports whether a listing has a snapshot of this domain that was
// written straight into a direct repository.
func holdsDirect(snaps []restic.Snapshot, tagPrefixes []string) bool {
	return slices.ContainsFunc(snaps, func(sn restic.Snapshot) bool {
		return slices.Contains(sn.Tags, restic.DirectTag) && snapshotInDomain(sn, tagPrefixes)
	})
}

// directFindings pairs each plain repository holding bv:direct snapshots of a
// domain with the domain's targets that could take it back, the one whose
// derived location it matches first.
func (s *Service) directFindings(domain string, rows []store.OffsiteTarget) ([]directFinding, error) {
	out := []directFinding{}
	if len(rows) == 0 {
		return out, nil
	}
	targets, err := s.store.OffsiteTargetsForDomain(domain)
	if err != nil {
		return out, err
	}
	var free []store.OffsiteTarget
	for _, t := range targets {
		_, taken, err := s.store.CompanionFor(t.ID)
		if err != nil {
			return out, err
		}
		if !taken {
			free = append(free, t)
		}
	}
	for _, r := range rows {
		var match, rest []store.OffsiteTarget
		for _, t := range free {
			if sameRepoLocation(directLocationFor(t).Location, r.Repo) {
				match = append(match, t)
			} else {
				rest = append(rest, t)
			}
		}
		out = append(out, directFinding{RepoID: r.ID, Name: r.Name, Candidates: append(match, rest...)})
	}
	return out, nil
}

type directTargetRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type directRepoView struct {
	RepoID  string            `json:"repoId"`
	Name    string            `json:"name"`
	Targets []directTargetRef `json:"targets"`
}

func directRepoViews(findings []directFinding) []directRepoView {
	out := make([]directRepoView, 0, len(findings))
	for _, f := range findings {
		v := directRepoView{RepoID: f.RepoID, Name: f.Name, Targets: make([]directTargetRef, 0, len(f.Candidates))}
		for _, t := range f.Candidates {
			v.Targets = append(v.Targets, directTargetRef{ID: t.ID, Name: placementTargetName(t)})
		}
		out = append(out, v)
	}
	return out
}

// fieldTargets reads the row each domain's off-site settings field edits.
func (s *Service) fieldTargets() map[string]store.OffsiteTarget {
	out := map[string]store.OffsiteTarget{}
	for _, d := range offsiteConfigDomains {
		t, ok, err := s.store.FieldOffsiteTarget(d)
		if err != nil {
			log.Printf("api: settings: could not read the %s field target: %v", d, err) //nolint:gosec // G706: domain is a fixed literal
			continue
		}
		if ok {
			out[d] = t
		}
	}
	return out
}
