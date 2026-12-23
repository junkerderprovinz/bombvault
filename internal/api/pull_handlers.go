package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

// pullSourceView is a pull source as the SPA sees it. The stored restic
// password never goes back out.
type pullSourceView struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Repo            string `json:"repo"`
	CredsRef        string `json:"credsRef"`
	Domain          string `json:"domain"`
	Cadence         string `json:"cadence"`
	LimitDownload   int    `json:"limitDownload"`
	LimitUpload     int    `json:"limitUpload"`
	LastPullAt      int64  `json:"lastPullAt"`
	LastPullOK      *bool  `json:"lastPullOk"` // null = never pulled
	LastPullError   string `json:"lastPullError"`
	SnapshotsPulled int    `json:"snapshotsPulled"`
	Enabled         bool   `json:"enabled"`
	CreatedAt       int64  `json:"createdAt"`
	SortOrder       int    `json:"sortOrder"`
	MemberID        string `json:"memberId"`
	NeedsPairing    bool   `json:"needsPairing"`
}

// pullSourceInput is the create/update request body. MemberID names the source
// instance in the pairing group; on update an empty MemberID keeps the stored
// password.
// Enabled is a pointer so its absence is distinguishable from an explicit false.
type pullSourceInput struct {
	Name          string `json:"name"`
	Repo          string `json:"repo"`
	MemberID      string `json:"memberId"`
	CredsRef      string `json:"credsRef"`
	Domain        string `json:"domain"`
	Cadence       string `json:"cadence"`
	LimitDownload int    `json:"limitDownload"`
	LimitUpload   int    `json:"limitUpload"`
	Enabled       *bool  `json:"enabled"`
	SortOrder     *int   `json:"sortOrder"`
}

func pullSourceToView(ps store.PullSource) pullSourceView {
	v := pullSourceView{
		ID:              ps.ID,
		Name:            ps.Name,
		Repo:            scrubRepoLocation(ps.Repo),
		CredsRef:        ps.CredsRef,
		Domain:          ps.Domain,
		Cadence:         ps.Cadence,
		LimitDownload:   ps.LimitDownload,
		LimitUpload:     ps.LimitUpload,
		LastPullAt:      ps.LastPullAt,
		LastPullError:   ps.LastPullError,
		SnapshotsPulled: ps.SnapshotsPulled,
		Enabled:         ps.Enabled,
		CreatedAt:       ps.CreatedAt,
		SortOrder:       ps.SortOrder,
		MemberID:        ps.MemberID,
		NeedsPairing:    ps.NeedsPairing(),
	}
	if ps.LastPullOK.Valid {
		ok := ps.LastPullOK.Bool
		v.LastPullOK = &ok
	}
	return v
}

// errNothingFetched is a source that has not handed anything over yet.
var errNothingFetched = errors.New("nothing has been fetched from this source yet")

// OpenPulledCopy opens what was fetched from a source as a read-only session. A
// fetched copy is locked with this server's own key, whoever wrote its snapshots,
// and a fetch brings no definitions, so its containers and VMs come back as files.
func (s *Service) OpenPulledCopy(ctx context.Context, id string) (string, ForeignInventory, error) {
	ps, found, err := s.store.GetPullSource(id)
	if err != nil {
		return "", ForeignInventory{}, err
	}
	if !found {
		return "", ForeignInventory{}, errNothingFetched
	}
	settings, domainRepo, err := s.domainRepoSource(strings.TrimSpace(ps.Domain), "local")
	if err != nil {
		return "", ForeignInventory{}, err
	}
	repo := pulledRepo(domainRepo, ps.ID)
	if localRepoMissing(repo) {
		return "", ForeignInventory{}, errNothingFetched
	}
	key, err := s.backupKey()
	if err != nil {
		return "", ForeignInventory{}, err
	}
	mode := s.primaryModeFor(settings, ps.Domain, repo)
	mode.NoLock = true
	inv, err := s.foreignInventory(ctx, repo, mode)
	if err != nil {
		return "", ForeignInventory{}, err
	}
	session, err := s.openOwnRepoSession(repo, key, mode)
	if err != nil {
		return "", ForeignInventory{}, err
	}
	s.markForeignDefinitions(foreignSession{id: session, repo: repo, key: key, mode: mode}, &inv)
	return session, inv, nil
}

// handleOpenPulledCopy serves POST /api/pull/sources/{id}/open.
func (h *Handler) handleOpenPulledCopy(w http.ResponseWriter, r *http.Request) {
	if !crossOriginGuard(w, r) {
		return
	}
	session, inv, err := h.svc.OpenPulledCopy(r.Context(), r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"session": session, "inventory": inv}))
}

// pullDomains is where a pulled snapshot may land. It is the same set the
// backup side knows, and a source must name exactly one: a sender replicates per
// domain into separate repositories, so a source repository holds one domain.
var pullDomains = map[string]bool{"containers": true, "vms": true, "files": true, "flash": true, "config": true, "zfs": true}

// buildPullSource validates in and folds it onto existing (the zero value on
// create), returning the row to persist or a user-facing message.
func (h *Handler) buildPullSource(ctx context.Context, in pullSourceInput, existing store.PullSource, isCreate bool) (store.PullSource, []pairableRepo, string) {
	repo := strings.TrimSpace(in.Repo)
	if repo == "" {
		return store.PullSource{}, nil, "the repository location must not be empty"
	}
	repo, err := unhideLocation(repo, existing.Repo)
	if err != nil {
		return store.PullSource{}, nil, err.Error()
	}
	if isRcloneLocation(repo) {
		return store.PullSource{}, nil, "an rclone: location cannot be a pull source, because rclone would reach it with THIS instance's remotes. Use the repository's own address (rest:, s3:, sftp: or b2:) and its own credentials"
	}
	domain := strings.TrimSpace(in.Domain)
	if !pullDomains[domain] {
		return store.PullSource{}, nil, "choose which kind of backup this source holds (containers, vms, files, zfs, flash or config)"
	}

	ps := existing
	ps.Name = strings.TrimSpace(in.Name)
	ps.Repo = repo
	ps.Domain = domain
	ps.CredsRef = strings.TrimSpace(in.CredsRef)

	// Naming a member pairs the source with it: the member's restic password
	// is fetched over the group now. An edit that names none keeps the
	// password already stored.
	var offered []pairableRepo
	switch memberID := strings.TrimSpace(in.MemberID); {
	case memberID == "" && isCreate:
		return store.PullSource{}, nil, "choose the instance whose backups this box pulls"
	case memberID != "":
		enc, repos, err := h.svc.pairedPassword(ctx, memberID, store.RoleFetcher)
		if err != nil {
			return store.PullSource{}, nil, scrubError(err)
		}
		ps.MemberID, ps.ResticPasswordEnc, offered = memberID, enc, repos
	}

	cadence, msg := validateReceiverCadence(in.Cadence)
	if msg != "" {
		return store.PullSource{}, nil, msg
	}
	ps.Cadence = cadence
	ps.LimitDownload = max(0, in.LimitDownload)
	ps.LimitUpload = max(0, in.LimitUpload)
	if in.Enabled != nil {
		ps.Enabled = *in.Enabled
	} else if isCreate {
		ps.Enabled = true
	}
	if in.SortOrder != nil {
		ps.SortOrder = *in.SortOrder
	}
	return ps, offered, ""
}

// handleListPullSources returns every configured source. GET /api/pull/sources.
func (h *Handler) handleListPullSources(w http.ResponseWriter, _ *http.Request) {
	sources, err := h.store.ListPullSources()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	out := make([]pullSourceView, 0, len(sources))
	for _, ps := range sources {
		out = append(out, pullSourceToView(ps))
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"sources": out}))
}

// handleCreatePullSource registers a source. POST /api/pull/sources.
// The source has to open read-only before the row is saved, so a mistyped
// location is rejected on the form instead of failing every night. One the
// member offers is saved before its first copy is there.
func (h *Handler) handleCreatePullSource(w http.ResponseWriter, r *http.Request) {
	var in pullSourceInput
	if !decodeBody(w, r, &in) {
		return
	}
	if !h.copySourceStaysHome(w, r, copySource{repo: in.Repo, credsRef: in.CredsRef}) {
		return
	}
	settings, err := h.store.GetSettings()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if !settings.PullEnabled {
		writeJSON(w, http.StatusOK, failEnvelope(errRoleNeedsPull))
		return
	}
	ps, offered, msg := h.buildPullSource(r.Context(), in, store.PullSource{}, true)
	if msg != "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": msg})
		return
	}
	if err := probeRefuses(h.svc.pullProbe(r.Context(), ps), ps.Repo, offered, ""); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	stored, err := h.store.CreatePullSource(ps)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"source": pullSourceToView(stored)}))
}

// handleUpdatePullSource edits a source in place. PUT /api/pull/sources/{id}.
func (h *Handler) handleUpdatePullSource(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	existing, ok, err := h.store.GetPullSource(id)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "no such pull source"})
		return
	}
	var in pullSourceInput
	if !decodeBody(w, r, &in) {
		return
	}
	if !h.copySourceStaysHome(w, r, copySource{
		repo: in.Repo, credsRef: in.CredsRef, was: existing.Repo,
		keepsPassword: strings.TrimSpace(in.MemberID) == "" && len(existing.ResticPasswordEnc) > 0,
	}) {
		return
	}
	ps, offered, msg := h.buildPullSource(r.Context(), in, existing, false)
	if msg != "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": msg})
		return
	}
	if err := probeRefuses(h.svc.pullProbe(r.Context(), ps), ps.Repo, offered, existing.Repo); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if err := h.store.UpdatePullSource(ps); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	// A source that now holds another section lands in that section's folder.
	if ps.Domain != existing.Domain {
		if err := h.store.SetPullSourceLanding(ps.ID, ""); err != nil {
			writeJSON(w, http.StatusOK, failEnvelope(err))
			return
		}
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"source": pullSourceToView(ps)}))
}

// handleDeletePullSource removes a source. DELETE /api/pull/sources/{id}.
// It never touches either repository: the source is somebody else's, and what
// was already pulled belongs to this box and stays.
func (h *Handler) handleDeletePullSource(w http.ResponseWriter, r *http.Request) {
	if err := h.store.DeletePullSource(r.PathValue("id")); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}

// handleTestPullSource probes a source without pulling anything.
// POST /api/pull/sources/{id}/test.
func (h *Handler) handleTestPullSource(w http.ResponseWriter, r *http.Request) {
	ps, ok, err := h.store.GetPullSource(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "no such pull source"})
		return
	}
	if err := h.svc.pullProbe(r.Context(), ps); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}

// handleRunPullSource pulls one source now. POST /api/pull/sources/{id}/run.
func (h *Handler) handleRunPullSource(w http.ResponseWriter, r *http.Request) {
	ps, ok, err := h.store.GetPullSource(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "no such pull source"})
		return
	}
	type pulled struct {
		n   int
		err error
	}
	out, waited := runPastRequest(h.svc.StopContext(), r, func(ctx context.Context) pulled {
		n, err := h.svc.PullFromSource(ctx, ps)
		return pulled{n, err}
	})
	if !waited {
		return
	}
	if out.err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(out.err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"snapshots": out.n}))
}

// runPastRequest runs work on stop rather than on the request, so a closed tab
// or a proxy's read timeout does not kill a long restic run halfway, and waits
// for it while the caller is still there. waited is false when the caller left
// first; work then finishes and records its result on its own.
func runPastRequest[T any](stop context.Context, r *http.Request, work func(context.Context) T) (out T, waited bool) {
	done := make(chan T, 1)
	go func() { done <- work(stop) }()
	select {
	case out = <-done:
		return out, true
	case <-r.Context().Done():
		return out, false
	}
}
