package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/schedule"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// A box that receives off-site copies registers the received repo here and
// monitors it read-only: inventory, an independent restic check, dead-man's
// switch and integrity alerts. All endpoints sit behind authGate. The sending
// instance's restic password is sealed at rest and never returned.

// receivedRepoView is a received repo's configuration and last-check status as
// the SPA sees it.
type receivedRepoView struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Repo              string `json:"repo"`
	CredsRef          string `json:"credsRef"`
	DeadManHours      int    `json:"deadManHours"`
	CheckCadence      string `json:"checkCadence"`
	ReadDataPercent   int    `json:"readDataPercent"`
	LastCheckAt       int64  `json:"lastCheckAt"`
	LastCheckOK       *bool  `json:"lastCheckOk"` // null = never checked
	LastCheckError    string `json:"lastCheckError"`
	LastCheckReadData bool   `json:"lastCheckReadData"`
	Enabled           bool   `json:"enabled"`
	CreatedAt         int64  `json:"createdAt"`
	SortOrder         int    `json:"sortOrder"`
	MemberID          string `json:"memberId"`
	// NodeID is the node of this instance that writes the repository.
	NodeID       string `json:"nodeId,omitempty"`
	NeedsPairing bool   `json:"needsPairing"`
}

// receivedRepoStatus adds the live status the list endpoint probes: the newest
// received snapshot time, the snapshot count, and whether the repo opened at
// all. An unreachable repo lists with reachable=false instead of failing the
// whole list.
type receivedRepoStatus struct {
	receivedRepoView
	LastReceived  string `json:"lastReceived"`
	SnapshotCount int    `json:"snapshotCount"`
	Reachable     bool   `json:"reachable"`
}

// receivedRepoInput is the create/update request body. MemberID names the
// sending instance in the pairing group; on update an empty MemberID keeps the
// stored password. Enabled is a pointer so its absence is distinguishable from
// an explicit false.
type receivedRepoInput struct {
	Name            string `json:"name"`
	Repo            string `json:"repo"`
	MemberID        string `json:"memberId"`
	CredsRef        string `json:"credsRef"`
	DeadManHours    int    `json:"deadManHours"`
	CheckCadence    string `json:"checkCadence"`
	ReadDataPercent int    `json:"readDataPercent"`
	Enabled         *bool  `json:"enabled"`
	SortOrder       int    `json:"sortOrder"`
}

func receivedRepoToView(rr store.ReceivedRepo) receivedRepoView {
	var ok *bool
	if rr.LastCheckOK.Valid {
		v := rr.LastCheckOK.Bool
		ok = &v
	}
	return receivedRepoView{
		ID:                rr.ID,
		Name:              rr.Name,
		Repo:              scrubRepoLocation(rr.Repo),
		CredsRef:          rr.CredsRef,
		DeadManHours:      rr.DeadManHours,
		CheckCadence:      rr.CheckCadence,
		ReadDataPercent:   rr.ReadDataPercent,
		LastCheckAt:       rr.LastCheckAt,
		LastCheckOK:       ok,
		LastCheckError:    rr.LastCheckError,
		LastCheckReadData: rr.LastCheckReadData,
		Enabled:           rr.Enabled,
		CreatedAt:         rr.CreatedAt,
		SortOrder:         rr.SortOrder,
		MemberID:          rr.MemberID,
		NodeID:            rr.NodeID,
		NeedsPairing:      rr.NeedsPairing(),
	}
}

// validateReceiverCadence normalizes a check cadence. Empty defaults to a daily
// check; "off" disables scheduled checks; any other value must parse as a schedule
// cadence. Returns (normalized, "") on success or ("", message) on an invalid one.
func validateReceiverCadence(c string) (string, string) {
	c = strings.TrimSpace(c)
	if c == "" {
		return "daily 04:00", ""
	}
	if strings.EqualFold(c, "off") {
		return "off", ""
	}
	if _, err := schedule.ParseCadence(c); err != nil {
		return "", "invalid check cadence: use off, daily HH:MM, weekly DOW HH:MM, everyN N HH:MM, or a 5-field cron"
	}
	return c, ""
}

// buildReceivedRepo validates in and folds it onto existing (the zero value on
// create), returning the row to persist or a user-facing error message.
// Identity and last-check columns come from existing, so an edit keeps them.
func (h *Handler) buildReceivedRepo(ctx context.Context, in receivedRepoInput, existing store.ReceivedRepo, isCreate bool) (store.ReceivedRepo, []pairableRepo, string) {
	repo := strings.TrimSpace(in.Repo)
	if repo == "" {
		return store.ReceivedRepo{}, nil, "repo must not be empty"
	}
	repo, err := unhideLocation(repo, existing.Repo)
	if err != nil {
		return store.ReceivedRepo{}, nil, err.Error()
	}

	rr := existing
	rr.Name = strings.TrimSpace(in.Name)
	rr.Repo = repo
	rr.CredsRef = strings.TrimSpace(in.CredsRef)

	// Naming a member pairs the row with it: the member's restic password is
	// fetched over the group now. An edit that names none keeps the password
	// already stored.
	var offered []pairableRepo
	switch memberID := strings.TrimSpace(in.MemberID); {
	case memberID == "" && isCreate:
		return store.ReceivedRepo{}, nil, "choose the instance that sends these copies"
	case memberID != "":
		enc, repos, err := h.svc.pairedPassword(ctx, memberID, store.RoleReceiver)
		if err != nil {
			return store.ReceivedRepo{}, nil, scrubError(err)
		}
		rr.MemberID, rr.ResticPasswordEnc, offered = memberID, enc, repos
	}

	cadence, msg := validateReceiverCadence(in.CheckCadence)
	if msg != "" {
		return store.ReceivedRepo{}, nil, msg
	}
	rr.CheckCadence = cadence

	rr.DeadManHours = in.DeadManHours
	if rr.DeadManHours <= 0 {
		rr.DeadManHours = 26 // the store column default
	}
	rr.ReadDataPercent = in.ReadDataPercent
	if rr.ReadDataPercent < 0 {
		rr.ReadDataPercent = 0
	}
	if rr.ReadDataPercent > 100 {
		rr.ReadDataPercent = 100
	}
	rr.SortOrder = in.SortOrder

	if in.Enabled != nil {
		rr.Enabled = *in.Enabled
	} else if isCreate {
		rr.Enabled = true
	}
	return rr, offered, ""
}

// handleListReceiverRepos lists every received repo with its last-check status
// and a live read-only probe of the newest snapshot. GET /api/receiver/repos.
func (h *Handler) handleListReceiverRepos(w http.ResponseWriter, r *http.Request) {
	repos, err := h.store.ListReceivedRepos()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	// Side by side and each within receiverProbeTimeout, so one slow or
	// unreachable backend costs the list one timeout rather than holding it
	// for as long as restic retries.
	out := make([]receivedRepoStatus, len(repos))
	var wg sync.WaitGroup
	for i, rr := range repos {
		out[i] = receivedRepoStatus{receivedRepoView: receivedRepoToView(rr)}
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(r.Context(), receiverProbeTimeout)
			defer cancel()
			if newest, count, pErr := h.svc.receiverNewest(ctx, rr); pErr == nil {
				out[i].LastReceived = newest
				out[i].SnapshotCount = count
				out[i].Reachable = true
			}
		})
	}
	wg.Wait()
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"repos": out}))
}

// receiverProbeTimeout bounds the live probe behind each row of the list. A
// variable so a test can shorten it.
var receiverProbeTimeout = 20 * time.Second

// handleCreateReceiverRepo registers a received repo. POST /api/receiver/repos.
// The repo has to open read-only before the row is saved, so a mistyped
// location never lands in the dashboard. One the sender offers is saved before
// its first copy is there.
func (h *Handler) handleCreateReceiverRepo(w http.ResponseWriter, r *http.Request) {
	var in receivedRepoInput
	if !decodeBody(w, r, &in) {
		return
	}
	if !h.copySourceStaysHome(w, r, copySource{repo: in.Repo, credsRef: in.CredsRef}) {
		return
	}
	rr, offered, msg := h.buildReceivedRepo(r.Context(), in, store.ReceivedRepo{}, true)
	if msg != "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": msg})
		return
	}
	if err := probeRefuses(h.svc.receiverProbe(r.Context(), rr), rr.Repo, offered, ""); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	stored, err := h.store.CreateReceivedRepo(rr)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"repo": receivedRepoToView(stored)}))
}

// handleUpdateReceiverRepo edits a received repo in place.
// PUT /api/receiver/repos/{id}. As with create, the repo has to open read-only
// before the edit is saved.
func (h *Handler) handleUpdateReceiverRepo(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	existing, ok, err := h.store.GetReceivedRepo(id)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "no such received repo"})
		return
	}
	var in receivedRepoInput
	if !decodeBody(w, r, &in) {
		return
	}
	if !h.copySourceStaysHome(w, r, copySource{
		repo: in.Repo, credsRef: in.CredsRef, was: existing.Repo,
		keepsPassword: strings.TrimSpace(in.MemberID) == "" && len(existing.ResticPasswordEnc) > 0,
	}) {
		return
	}
	rr, offered, msg := h.buildReceivedRepo(r.Context(), in, existing, false)
	if msg != "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": msg})
		return
	}
	if err := probeRefuses(h.svc.receiverProbe(r.Context(), rr), rr.Repo, offered, existing.Repo); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if err := h.store.UpdateReceivedRepo(rr); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"repo": receivedRepoToView(rr)}))
}

// handleDeleteReceiverRepo removes a received repo's row and its dead-man's
// switch state. DELETE /api/receiver/repos/{id}. The repository itself is left
// alone, since this box only reads it. A missing id is a no-op.
func (h *Handler) handleDeleteReceiverRepo(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := h.store.DeleteReceivedRepo(id); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if err := h.store.DeleteReceivedAlertStatesForRepo(id); err != nil {
		// The row is gone; a leftover episode row can at worst suppress one alert
		// for a repo that no longer exists.
		log.Printf("api: receiver: delete alert state for %s: %v", id, err)
	}
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}

// handleReceiverInventory returns the read-only snapshot inventory (grouped by
// source) of one received repo. GET /api/receiver/repos/{id}/inventory.
func (h *Handler) handleReceiverInventory(w http.ResponseWriter, r *http.Request) {
	rr, ok, err := h.store.GetReceivedRepo(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "no such received repo"})
		return
	}
	inv, err := h.svc.receiverInventory(r.Context(), rr)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"inventory": inv}))
}

// handleReceiverCheck runs an independent restic check on one received repo
// now, persists the verdict and returns it. POST /api/receiver/repos/{id}/check;
// ?readData=true adds --read-data-subset when a percent is configured. It fires
// no alert itself: the scheduled run alerts from the recorded verdict.
func (h *Handler) handleReceiverCheck(w http.ResponseWriter, r *http.Request) {
	rr, ok, err := h.store.GetReceivedRepo(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "no such received repo"})
		return
	}
	readData := r.URL.Query().Get("readData") == "true"
	type checked struct {
		res ReceiverCheckResult
		err error
	}
	// A deep check outlasts a proxy's read timeout, so it does not run on the
	// request: the verdict lands even when nobody waits for it.
	out, waited := runPastRequest(h.svc.StopContext(), r, func(ctx context.Context) checked {
		// Refused, not queued, while one is running. Received repos are outside
		// repoMu, and a second check with --read-data-subset reads the packs again.
		res, err := h.svc.receiverCheckExclusive(ctx, rr, readData)
		if err == nil && !res.Unread {
			err = h.store.UpdateReceivedRepoCheckResult(rr.ID, res.At, nullCheckOK(res.OK), res.Error, res.RanReadData)
		}
		return checked{res, err}
	})
	switch {
	case !waited:
	case errors.Is(out.err, errReceiverCheckBusy):
		writeJSON(w, http.StatusConflict, failEnvelope(out.err))
	case out.err != nil:
		writeJSON(w, http.StatusOK, failEnvelope(out.err))
	default:
		writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"result": out.res}))
	}
}

// receiverProbe opens a received repo read-only and discards the result. It
// guards create and update and never initializes a repository.
func (s *Service) receiverProbe(ctx context.Context, rr store.ReceivedRepo) error {
	_, _, err := s.receiverOpen(ctx, rr)
	return err
}

// receiverNewest opens a received repo read-only and returns the newest snapshot
// time as restic reports it and the snapshot count, saved images apart. It skips
// stats, so it is cheap enough to run per repo on every list call.
func (s *Service) receiverNewest(ctx context.Context, rr store.ReceivedRepo) (string, int, error) {
	repo, mode, err := s.receiverOpen(ctx, rr)
	if err != nil {
		return "", 0, err
	}
	snaps, err := s.listSnapshots(ctx, repo, mode)
	if err != nil {
		return "", 0, err
	}
	snaps = withoutImages(snaps)
	var newestRaw string
	var newestParsed time.Time
	for _, sn := range snaps {
		when := parseSnapshotTime(sn.Time)
		if newestRaw == "" || when.After(newestParsed) {
			newestParsed = when
			newestRaw = sn.Time
		}
	}
	return newestRaw, len(snaps), nil
}
