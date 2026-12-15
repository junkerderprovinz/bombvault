package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

var errNothingToRetry = errors.New("nothing failed in this restore")

// retryMissing is an item of a retry whose restore point is gone.
type retryMissing struct {
	Idx   int    `json:"idx"`
	Label string `json:"label"`
	Error string `json:"error"`
}

// planRetry picks the failed and cancelled items of a batch for a new one and
// asks check about each one's restore point: it returns "" for one that is
// still there and the reason for one that is not. An item that is gone
// stops the whole retry, so every one is reported at once.
func planRetry(b store.RestoreBatch, check func(RestoreCheckRequest) string) ([]store.RestoreBatchItem, []retryMissing, error) {
	picked := b.Retryable()
	if len(picked) == 0 {
		return nil, nil, errNothingToRetry
	}
	var missing []retryMissing
	items := make([]store.RestoreBatchItem, 0, len(picked))
	for _, it := range picked {
		var req RestoreCheckRequest
		if err := json.Unmarshal([]byte(it.Request), &req); err != nil {
			missing = append(missing, retryMissing{Idx: it.Idx, Label: it.Label, Error: "its restore was not recorded"})
			continue
		}
		if why := check(req); why != "" {
			missing = append(missing, retryMissing{Idx: it.Idx, Label: it.Label, Error: why})
			continue
		}
		it.Outcome, it.Error, it.RunID = store.RestoreWaiting, "", ""
		items = append(items, it)
	}
	if len(missing) > 0 {
		return nil, missing, nil
	}
	return items, nil, nil
}

// snapshotGone returns why the restore point of a restore cannot be read, or
// "" when it can. A repository that does not open leaves the restore point
// unconfirmed, and its own words say why.
func (s *Service) snapshotGone(ctx context.Context, req RestoreCheckRequest) string {
	res, err := s.CheckRestore(ctx, req)
	if err != nil {
		return scrubError(err)
	}
	var snapshot, failing *CheckLine
	for i, line := range res.Checks {
		switch {
		case line.ID == lineSnapshot:
			snapshot = &res.Checks[i]
		case line.Status == lineFail && failing == nil:
			failing = &res.Checks[i]
		}
	}
	switch {
	case snapshot == nil || snapshot.Status == lineOK:
		return ""
	case snapshot.Status == lineFail && snapshot.Detail != "":
		return snapshot.Detail
	case snapshot.Status == lineFail:
		return "its restore point is gone"
	case failing != nil && failing.Detail != "":
		return failing.Detail
	}
	return "its restore point could not be read"
}

// RetryRestoreBatch records a new batch of the failed and cancelled items of a
// finished one and returns it. The restores themselves start through their own
// routes, one after another, so every lock and permission of a restore holds.
func (s *Service) RetryRestoreBatch(ctx context.Context, id string) (store.RestoreBatch, []retryMissing, error) {
	b, ok, err := s.store.GetRestoreBatch(id)
	if err != nil {
		return store.RestoreBatch{}, nil, err
	}
	if !ok {
		return store.RestoreBatch{}, nil, errors.New("no such restore")
	}
	if len(b.Retryable()) == 0 {
		return store.RestoreBatch{}, nil, errNothingToRetry
	}
	if s.BackupInProgress() {
		return store.RestoreBatch{}, nil, errors.New("a backup or restore is already running")
	}
	items, missing, err := planRetry(b, func(req RestoreCheckRequest) string { return s.snapshotGone(ctx, req) })
	if err != nil || len(missing) > 0 {
		return store.RestoreBatch{}, missing, err
	}
	newID, err := s.store.CreateRestoreBatch(b.ID, items)
	if err != nil {
		return store.RestoreBatch{}, nil, err
	}
	next, _, err := s.store.GetRestoreBatch(newID)
	return next, nil, err
}

type restoreBatchItemBody struct {
	Label   string          `json:"label"`
	Request json.RawMessage `json:"request"`
	Choice  json.RawMessage `json:"choice"`
	Outcome string          `json:"outcome"`
}

func validRestoreOutcome(o string) bool {
	switch o {
	case store.RestoreWaiting, store.RestoreRunning, store.RestoreDone, store.RestoreFailed, store.RestoreCancelled, store.RestoreSkipped:
		return true
	}
	return false
}

// handleRestoreBatchCreate records a restore of several entries.
// POST /api/restore/batches
func (h *Handler) handleRestoreBatchCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RetryOf string                 `json:"retryOf"`
		Items   []restoreBatchItemBody `json:"items"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if len(body.Items) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "a restore needs at least one entry"})
		return
	}
	items := make([]store.RestoreBatchItem, 0, len(body.Items))
	for _, it := range body.Items {
		if !validRestoreOutcome(it.Outcome) {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "unknown outcome " + strconv.Quote(it.Outcome)})
			return
		}
		items = append(items, store.RestoreBatchItem{Label: it.Label, Request: string(it.Request), Choice: string(it.Choice), Outcome: it.Outcome})
	}
	id, err := h.store.CreateRestoreBatch(body.RetryOf, items)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"id": id}))
}

// handleRestoreBatchItem records how one entry of a restore went.
// PUT /api/restore/batches/{id}/items/{idx}
func (h *Handler) handleRestoreBatchItem(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Outcome string `json:"outcome"`
		Error   string `json:"error"`
		RunID   string `json:"runId"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	idx, err := strconv.Atoi(r.PathValue("idx"))
	if err != nil || !validRestoreOutcome(body.Outcome) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "invalid request body"})
		return
	}
	if err := h.store.SetRestoreBatchItem(r.PathValue("id"), idx, body.Outcome, body.Error, body.RunID); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}

func restoreBatchAnswer(b store.RestoreBatch) map[string]any {
	return okEnvelope(map[string]any{"batch": b, "retryable": len(b.Retryable())})
}

// handleRestoreBatchGet returns a restore of several entries.
// GET /api/restore/batches/{id}
func (h *Handler) handleRestoreBatchGet(w http.ResponseWriter, r *http.Request) {
	b, ok, err := h.store.GetRestoreBatch(r.PathValue("id"))
	switch {
	case err != nil:
		writeJSON(w, http.StatusOK, failEnvelope(err))
	case !ok:
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "no such restore"})
	default:
		writeJSON(w, http.StatusOK, restoreBatchAnswer(b))
	}
}

// handleRestoreBatchForRun returns the restore of several entries a run was
// part of. A run of a single restore has none.
// GET /api/restore/batches/for-run/{runId}
func (h *Handler) handleRestoreBatchForRun(w http.ResponseWriter, r *http.Request) {
	b, ok, err := h.store.RestoreBatchOfRun(r.PathValue("runId"))
	switch {
	case err != nil:
		writeJSON(w, http.StatusOK, failEnvelope(err))
	case !ok:
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "no such restore"})
	default:
		writeJSON(w, http.StatusOK, restoreBatchAnswer(b))
	}
}

// handleRestoreBatchRetry records the retry of a restore's failed and
// cancelled entries and returns the new restore.
// POST /api/restore/batches/{id}/retry
func (h *Handler) handleRestoreBatchRetry(w http.ResponseWriter, r *http.Request) {
	next, missing, err := h.svc.RetryRestoreBatch(r.Context(), r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if len(missing) > 0 {
		labels := make([]string, len(missing))
		for i, m := range missing {
			labels[i] = m.Label
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      false,
			"error":   fmt.Sprintf("the restore point is gone for %s", strings.Join(labels, ", ")),
			"missing": missing,
		})
		return
	}
	writeJSON(w, http.StatusOK, restoreBatchAnswer(next))
}
