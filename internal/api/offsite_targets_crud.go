package api

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// offsiteTargetView is an off-site target as the SPA sees it; store.OffsiteTarget
// has no json tags. CredsRef only names a credential set, and Repo can hold a
// password, which shownTarget hides from an answer.
type offsiteTargetView struct {
	ID                   string `json:"id"`
	Domain               string `json:"domain"`
	Name                 string `json:"name"`
	Repo                 string `json:"repo"`
	CredsRef             string `json:"credsRef"`
	StorageClass         string `json:"storageClass"`
	Connections          int    `json:"connections"`
	Immutable            bool   `json:"immutable"`
	Schedule             string `json:"schedule"`
	RetentionKeepLast    int    `json:"retentionKeepLast"`
	RetentionKeepDaily   int    `json:"retentionKeepDaily"`
	RetentionKeepWeekly  int    `json:"retentionKeepWeekly"`
	RetentionKeepMonthly int    `json:"retentionKeepMonthly"`
	RetentionKeepYearly  int    `json:"retentionKeepYearly"`
	Compression          string `json:"compression"`
	LimitUpload          int    `json:"limitUpload"`
	LimitDownload        int    `json:"limitDownload"`
	GrowthBudgetGB       int    `json:"growthBudgetGb"`
	Enabled              bool   `json:"enabled"`
	CreatedAt            int64  `json:"createdAt"`
	SortOrder            int    `json:"sortOrder"`
	// CompanionOf is set only on a NamedRepos row: the off-site target this
	// repository is the direct repository of, "" for a plain one. Read-only,
	// since toStoreTarget never maps it back: an import can read a companion
	// link the file already describes, never create or change one.
	CompanionOf string `json:"companionOf,omitempty"`
	// OffPremises is set on a named repository and on a destination. A
	// domain's target has no value of its own for it, so the field is left off
	// there rather than sent with a value that means nothing.
	OffPremises *bool `json:"offPremises,omitempty"`
	// DestinationID and Provider are set on a target derived from a
	// destination. Read-only, like CompanionOf.
	DestinationID string `json:"destinationId,omitempty"`
	Provider      string `json:"provider,omitempty"`
	// Own names the settings a derived target holds itself instead of taking
	// them from its destination: retention, compression, limits, enabled. Only
	// the settings import reads it; a save of the target keeps what is stored
	// and gives settings back through Follow.
	Own []string `json:"own,omitempty"`
	// DeleteRiskAccepted travels in the settings file. A save of the target
	// ignores it, since the storage location page sets it through a route of
	// its own.
	DeleteRiskAccepted bool `json:"deleteRiskAccepted"`
}

// ownSettingNames spells the followed settings the way the API does.
var ownSettingNames = map[store.OwnSettings]string{
	store.OwnRetention: "retention", store.OwnCompression: "compression",
	store.OwnLimits: "limits", store.OwnEnabled: "enabled",
}

// keptSettings names the followed settings t holds itself.
func keptSettings(t store.OffsiteTarget) []string {
	out := []string{}
	for _, setting := range store.FollowedSettings {
		if t.Keeps(setting) {
			out = append(out, ownSettingNames[setting])
		}
	}
	return out
}

// parseOwnSettings reads a list of setting names as the API spells them.
func parseOwnSettings(names []string) (store.OwnSettings, error) {
	var out store.OwnSettings
	for _, name := range names {
		i := slices.IndexFunc(store.FollowedSettings, func(s store.OwnSettings) bool { return ownSettingNames[s] == name })
		if i < 0 {
			return 0, fmt.Errorf("%q is not a setting a target takes from its destination", name)
		}
		out |= store.FollowedSettings[i]
	}
	return out, nil
}

func offsiteTargetToView(t store.OffsiteTarget) offsiteTargetView {
	v := offsiteTargetView{
		ID:                   t.ID,
		Domain:               t.Domain,
		Name:                 t.Name,
		Repo:                 t.Repo,
		CredsRef:             t.CredsRef,
		StorageClass:         t.StorageClass,
		Connections:          t.Connections,
		Immutable:            t.Immutable,
		Schedule:             t.Schedule,
		RetentionKeepLast:    t.RetentionKeepLast,
		RetentionKeepDaily:   t.RetentionKeepDaily,
		RetentionKeepWeekly:  t.RetentionKeepWeekly,
		RetentionKeepMonthly: t.RetentionKeepMonthly,
		RetentionKeepYearly:  t.RetentionKeepYearly,
		Compression:          normalizedCompression(t.Compression),
		LimitUpload:          t.LimitUpload,
		LimitDownload:        t.LimitDownload,
		GrowthBudgetGB:       t.GrowthBudgetGB,
		Enabled:              t.Enabled,
		CreatedAt:            t.CreatedAt,
		SortOrder:            t.SortOrder,
		CompanionOf:          t.CompanionOf,
		DestinationID:        t.DestinationID,
		Provider:             t.Provider,
		DeleteRiskAccepted:   t.DeleteRiskAccepted,
	}
	if t.Role == store.RoleRepo || t.Role == store.RoleDestination {
		v.OffPremises = &t.OffPremises
	}
	if t.DestinationID != "" {
		v.Own = keptSettings(t)
	}
	return v
}

func offsiteTargetsToViews(ts []store.OffsiteTarget) []offsiteTargetView {
	out := make([]offsiteTargetView, 0, len(ts))
	for _, t := range ts {
		out = append(out, offsiteTargetToView(t))
	}
	return out
}

// offsiteTargetBody is a target as the Off-site tab sends it. The answer to the
// new-target question rides here rather than on offsiteTargetView, which the
// settings file uses too.
type offsiteTargetBody struct {
	offsiteTargetView
	// SortOrder shadows the view's so a missing one can be told apart from 0.
	SortOrder   *int                `json:"sortOrder"`
	AlsoExclude *newTargetExclusion `json:"alsoExclude"`
	// Follow names settings a derived target takes from its destination again,
	// whatever the body carries for them.
	Follow []string `json:"follow"`
}

// toStoreTarget floors the numeric fields at zero, trims the repo and
// upper-cases the storage class. ID and CreatedAt are left to the handlers.
func (v offsiteTargetView) toStoreTarget() store.OffsiteTarget {
	t := store.OffsiteTarget{
		Domain:               v.Domain,
		Name:                 v.Name,
		Repo:                 strings.TrimSpace(v.Repo),
		CredsRef:             v.CredsRef,
		StorageClass:         strings.ToUpper(strings.TrimSpace(v.StorageClass)),
		Connections:          v.Connections,
		Immutable:            v.Immutable,
		Schedule:             v.Schedule,
		RetentionKeepLast:    max(0, v.RetentionKeepLast),
		RetentionKeepDaily:   max(0, v.RetentionKeepDaily),
		RetentionKeepWeekly:  max(0, v.RetentionKeepWeekly),
		RetentionKeepMonthly: max(0, v.RetentionKeepMonthly),
		RetentionKeepYearly:  max(0, v.RetentionKeepYearly),
		Compression:          strings.ToLower(strings.TrimSpace(v.Compression)),
		LimitUpload:          max(0, v.LimitUpload),
		LimitDownload:        max(0, v.LimitDownload),
		GrowthBudgetGB:       max(0, v.GrowthBudgetGB),
		Enabled:              v.Enabled,
		SortOrder:            v.SortOrder,
	}
	if v.OffPremises != nil {
		t.OffPremises = *v.OffPremises
	}
	return t
}

// validateOffsiteTargetInput returns a user-facing error, or "" when t is
// valid. t must come from toStoreTarget.
func validateOffsiteTargetInput(t store.OffsiteTarget) string {
	if !validOffsiteDomain(t.Domain) {
		return invalidOffsiteDomain
	}
	if t.Repo == "" {
		return "repo must not be empty"
	}
	if t.StorageClass != "" && !restic.StorageClassAllowed(t.StorageClass) {
		return "unsupported storage class " + t.StorageClass + " (allowed: " + strings.Join(restic.AllowedStorageClasses, ", ") + ")"
	}
	if _, err := restic.ParseCompression(t.Compression); err != nil {
		return err.Error()
	}
	if err := restic.CheckConnections(t.Connections); err != nil {
		return err.Error()
	}
	return ""
}

// rejectOffsiteTargetOnNamedRepo refuses an off-site target on a location that
// is already a named repository, the counterpart of validateNamedRepo. Items
// backed up there would write their only copy where replication keeps the
// second: the copy moves nothing, the run reports success, and off-site
// retention then ages the only copy. It refuses when the store or the
// target's location cannot be read.
//
// It needs the store, so it stays out of validateOffsiteTargetInput, which the
// settings import runs on rows it has not resolved yet.
func (h *Handler) rejectOffsiteTargetOnNamedRepo(t store.OffsiteTarget) error {
	loc, err := h.svc.resolveRepo(t.Repo)
	if err != nil {
		return err
	}
	rows, err := h.store.ListNamedRepos()
	if err != nil {
		return fmt.Errorf("could not check this location against the named repositories: %w", err)
	}
	for _, r := range rows {
		other, oErr := h.svc.resolveRepo(r.Repo)
		if oErr != nil || !repoLocationsOverlap(other, loc) {
			continue
		}
		return errNamedRepoOverlap
	}
	return nil
}

// nestedTargetLocation refuses a target location that holds or lies inside a
// domain repository, an off-site field, another target or a named repository,
// and one that is a named repository's place; id is "" for a new target.
func (h *Handler) nestedTargetLocation(id string, t store.OffsiteTarget) error {
	settings, err := h.store.GetSettings()
	if err != nil {
		return fmt.Errorf("read settings to check this location: %w", err)
	}
	loc, err := h.svc.resolveRepo(t.Repo)
	if err != nil {
		return err
	}
	if own, err := h.svc.repoFor(settings, t.Domain, "local"); err == nil && sameRepoLocation(own, loc) {
		return errCopyOnOwnFolder
	}
	self, err := h.svc.targetSelf(id, t)
	if err != nil {
		return err
	}
	return h.svc.locationClash(settings, loc, self)
}

// removeHalfMadeTarget takes back a target whose exclusions could not be
// written and returns the error to answer with. Nothing on screen shows that
// target, so the next move is to press the button again, and
// CreateOffsiteTarget mints a fresh id every time.
func (h *Handler) removeHalfMadeTarget(id string, cause error) error {
	if err := h.store.DeleteOffsiteTarget(id); err != nil {
		return fmt.Errorf("%w; the target could not be taken back either: %v", cause, err)
	}
	return cause
}

// handleListOffsiteTargets lists all off-site targets, or those of one domain
// when ?domain is set.
func (h *Handler) handleListOffsiteTargets(w http.ResponseWriter, r *http.Request) {
	domain := strings.TrimSpace(r.URL.Query().Get("domain"))
	var (
		targets []store.OffsiteTarget
		err     error
	)
	if domain != "" {
		if !validOffsiteDomain(domain) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "unknown domain"})
			return
		}
		targets, err = h.store.OffsiteTargetsForDomain(domain)
	} else {
		targets, err = h.store.ListOffsiteTargets()
	}
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	views := make([]offsiteTargetView, 0, len(targets))
	for _, t := range targets {
		views = append(views, shownTarget(t))
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"targets": views}))
}

// handleCreateOffsiteTarget adds an additional off-site target. An id or
// createdAt in the body is ignored, and without a sortOrder the target goes
// after the domain's existing ones.
func (h *Handler) handleCreateOffsiteTarget(w http.ResponseWriter, r *http.Request) {
	var v offsiteTargetBody
	if !decodeBody(w, r, &v) {
		return
	}
	t := v.toStoreTarget()
	if !h.signInStaysHome(w, r, store.SignInPlace{Repo: t.Repo, CredsRef: t.CredsRef}) {
		return
	}
	if err := restic.CheckLocation(t.Repo); err != nil {
		placementFail(w, err, nil)
		return
	}
	if msg := validateOffsiteTargetInput(t); msg != "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": msg})
		return
	}
	// Sort order 0 is the primary. A row created there would be deleted or
	// rewritten by the next settings save.
	if v.SortOrder != nil && *v.SortOrder < 1 {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "sortOrder must be 1 or higher: 0 is the primary target, and the off-site setting in Settings manages it"})
		return
	}
	if err := h.rejectOffsiteTargetOnNamedRepo(t); err != nil {
		placementFail(w, err, nil)
		return
	}
	if err := h.nestedTargetLocation("", t); err != nil {
		placementFail(w, err, nil)
		return
	}
	if v.AlsoExclude != nil {
		if err := checkExclusion(t.Domain, *v.AlsoExclude); err != nil {
			placementFail(w, err, nil)
			return
		}
	}
	t.SortOrder = 0
	if v.SortOrder != nil {
		t.SortOrder = *v.SortOrder
	}
	stored, err := h.store.CreateOffsiteTarget(t)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	h.svc.locationAddedAt(stored.Repo)
	if v.AlsoExclude != nil {
		if err := h.svc.excludeFromTarget(stored.Domain, stored.ID, *v.AlsoExclude); err != nil {
			placementFail(w, h.removeHalfMadeTarget(stored.ID, err), nil)
			return
		}
	}
	h.replanAfterTargetChange()
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"target": shownTarget(stored)}))
}

// replanAfterTargetChange reloads the schedule, which plans the tamper job
// from the append-only targets and the trial restores from the targets in
// use. The save stands either way.
func (h *Handler) replanAfterTargetChange() {
	if h.scheduler == nil {
		return
	}
	if err := h.reloadScheduler(); err != nil {
		log.Printf("api: off-site target saved, but the schedule could not be reloaded: %v", err)
	}
}

// handleUpdateOffsiteTarget replaces the target named in the path, keeping its
// id and creation time, and its sort order when the body has none.
func (h *Handler) handleUpdateOffsiteTarget(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	existing, ok, err := h.store.GetOffsiteTarget(id)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "no such off-site target"})
		return
	}
	var v offsiteTargetBody
	if !decodeBody(w, r, &v) {
		return
	}
	t := v.toStoreTarget()
	if t.Repo, err = unhideLocation(t.Repo, existing.Repo); err != nil {
		placementFail(w, err, nil)
		return
	}
	if err := restic.CheckLocation(t.Repo); err != nil {
		placementFail(w, err, nil)
		return
	}
	t.SortOrder = existing.SortOrder
	if v.SortOrder != nil {
		t.SortOrder = *v.SortOrder
	}
	if msg := validateOffsiteTargetInput(t); msg != "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": msg})
		return
	}
	// The primary keeps its 0; any other target moved there would leave two
	// rows at 0, and the settings sync could rewrite the wrong one.
	if t.SortOrder < 1 && t.SortOrder != existing.SortOrder {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "sortOrder must be 1 or higher: 0 is the primary target, and the off-site setting in Settings manages it"})
		return
	}
	// A target's copy rules and its direct repository belong to its domain.
	if t.Domain != existing.Domain {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "cannot move an off-site target to another domain"})
		return
	}
	// Checked only when the request moves the target, as in
	// rejectSettingsPathOnNamedRepo, so a row the settings import left on a
	// colliding location can still be edited rather than only deleted.
	moved := !sameRepoLocation(strings.TrimSpace(t.Repo), strings.TrimSpace(existing.Repo))
	// A target derived from a destination takes these from the destination,
	// whose next save would overwrite them anyway.
	if existing.DestinationID != "" {
		if moved {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "this target was made from a destination and its location holds the domain's repository, so it cannot move"})
			return
		}
		// The flag is the destination's, and taking it over silently would
		// answer ok with the protection still off. A body without the flag is
		// a partial one and keeps it.
		if t.Immutable && !existing.Immutable {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "this target takes append-only from its storage location, which has it off: switch on append-only for that location under Storage locations"})
			return
		}
		t.Name, t.CredsRef, t.StorageClass, t.Connections, t.Immutable = existing.Name, existing.CredsRef, existing.StorageClass, existing.Connections, existing.Immutable
		t.Own = existing.Own
	}
	if len(v.Follow) > 0 {
		if err := h.followDestination(&t, existing, v.Follow); err != nil {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
			return
		}
	}
	if !h.signInStaysHome(w, r, store.SignInPlace{Repo: t.Repo, CredsRef: t.CredsRef}) {
		return
	}
	if moved {
		if err := h.rejectOffsiteTargetOnNamedRepo(t); err != nil {
			placementFail(w, err, nil)
			return
		}
		if err := h.nestedTargetLocation(existing.ID, t); err != nil {
			placementFail(w, err, nil)
			return
		}
	}
	// The answer is kept whether or not this save moves the target: the client
	// asks as soon as the field changed, and two spellings of one location are
	// no reason to drop what the user chose to leave out.
	if v.AlsoExclude != nil {
		if err := checkExclusion(t.Domain, *v.AlsoExclude); err != nil {
			placementFail(w, err, nil)
			return
		}
	}
	t.ID = existing.ID
	t.CreatedAt = existing.CreatedAt
	save := h.store.UpsertOffsiteTarget
	if moved {
		save = h.store.MoveOffsiteTarget
	}
	stored, err := save(t)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if moved {
		h.svc.locationAddedAt(stored.Repo)
	}
	// The settings write every other value of the primary on each save, so
	// its switch is kept apart for that save to leave alone.
	if stored.SortOrder == 0 && stored.Enabled != existing.Enabled {
		if err := h.store.SetPrimaryOff(stored.Domain, stored.Repo, !stored.Enabled); err != nil {
			writeJSON(w, http.StatusOK, failEnvelope(err))
			return
		}
	}
	if v.AlsoExclude != nil {
		if err := h.svc.excludeFromTarget(stored.Domain, stored.ID, *v.AlsoExclude); err != nil {
			// The row keeps its id, so there is nothing to take back here; the
			// answer says which half of the save went through.
			placementFail(w, fmt.Errorf("%w: %w", errExclusionUnsaved, err), nil)
			return
		}
	}
	h.replanAfterTargetChange()
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{
		"target":   shownTarget(stored),
		"warnings": h.svc.targetSaveWarnings(r.Context(), existing, stored),
	}))
}

// handleTamperTestOffsiteTarget runs the append-only probe of
// handleTamperTest against one off-site target and answers in the same shape.
// POST /api/offsite/targets/{id}/tamper-test
func (h *Handler) handleTamperTestOffsiteTarget(w http.ResponseWriter, r *http.Request) {
	verdict, err := h.svc.RunTamperTestForTarget(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotOffsiteTarget) {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "no such off-site target"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{
		"testable":  verdict.Testable,
		"protected": verdict.Protected,
		"detail":    verdict.Detail,
	}))
}

// followDestination gives t its destination's values for the named settings
// and stops t keeping its own. The primary follows only for its keep-policy:
// the domain's off-site settings write its other values on every save.
func (h *Handler) followDestination(t *store.OffsiteTarget, existing store.OffsiteTarget, names []string) error {
	follow, err := parseOwnSettings(names)
	if err != nil {
		return err
	}
	d, ok, err := h.store.GetDestination(existing.DestinationID)
	switch {
	case err != nil:
		return err
	case !ok:
		return errors.New("this target follows no destination")
	case existing.SortOrder == 0 && follow&^store.OwnRetention != 0:
		return errors.New("the off-site settings of the domain decide these for its primary target")
	}
	t.TakeFrom(d, follow)
	t.Own &^= follow
	return nil
}

// handleDeleteOffsiteTarget removes an off-site target and its direct
// repository (a no-op, still ok, when the target does not exist), refused
// while an item or a default still uses that direct repository.
// DELETE /api/offsite/targets/{id}.
func (h *Handler) handleDeleteOffsiteTarget(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !h.staysHome(w, r, func() (bool, error) { return h.svc.fieldFallsToDefault(id) }) {
		return
	}
	use, err := h.store.DeleteOffsiteTargetIfUnused(id)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if use.InUse() {
		placementFail(w, errTargetInUse, map[string]any{"use": targetUseView(use)})
		return
	}
	h.replanAfterTargetChange()
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}

// handleTestOffsiteTarget reports whether one off-site target is reachable and
// initialised, in the same shape as handleTestOffsite, which only probes a
// domain's primary target. A switched-off target is probed as well, so it can
// be checked before it is switched on; the probe only reads.
func (h *Handler) handleTestOffsiteTarget(w http.ResponseWriter, r *http.Request) {
	reachable, initialized, err := h.svc.TestOffsiteTarget(r.Context(), r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{
		"reachable":   reachable,
		"initialized": initialized,
	}))
}
