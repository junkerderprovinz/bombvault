package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

// mcpRestoreDomains are the domains an assistant may ask a restore of. The
// others have no restore a person could not review in the same page.
var mcpRestoreDomains = []string{"containers", "vms", "files"}

// restorePointRe is the shape of a restic snapshot id, in full or shortened.
var restorePointRe = regexp.MustCompile(`^[0-9a-f]{8,64}$`)

const (
	mcpRestoreNotAllowedMessage = "this key may not request restores; allow it under Settings, Integrations, MCP server"
	mcpRestoreFollowUp          = "Nothing is restored yet. Tell the user to open the review page in BombVault and approve the request there. Call get_restore_request to follow it."
)

// restoreRequestView is a stored request as the web interface and the tools
// read it. State is pending, approved, declined, withdrawn or expired, and once an
// approved restore has run finished or failed.
type restoreRequestView struct {
	ID           string `json:"id"`
	State        string `json:"state"`
	Domain       string `json:"domain"`
	Item         string `json:"item"`
	ItemID       string `json:"itemId"`
	RestorePoint string `json:"restorePoint"`
	Target       string `json:"target"`
	BackupFirst  bool   `json:"backupFirst"`
	KeyID        string `json:"keyId"`
	KeyLabel     string `json:"keyLabel"`
	CreatedAt    int64  `json:"createdAt"`
	ExpiresAt    int64  `json:"expiresAt"`
	DecidedAt    int64  `json:"decidedAt,omitempty"`
	RunID        string `json:"runId,omitempty"`
	Error        string `json:"error,omitempty"`
	ReviewPath   string `json:"reviewPath"`
}

// restoreRequestViewOf reads where a request stands now. Expiry follows from the
// clock and the outcome of an approved restore from its run.
func (h *Handler) restoreRequestViewOf(q store.RestoreRequest) (restoreRequestView, error) {
	v := restoreRequestView{
		ID: q.ID, State: q.State, Domain: q.Domain, Item: q.ItemName, ItemID: q.ItemID,
		RestorePoint: q.SnapshotID, Target: q.Target, BackupFirst: q.BackupFirst,
		KeyID: q.KeyID, KeyLabel: q.KeyLabel, CreatedAt: q.CreatedAt, ExpiresAt: q.ExpiresAt, DecidedAt: q.DecidedAt,
		ReviewPath: "/restore?request=" + q.ID,
	}
	if q.State == store.RestoreRequestPending && h.mcp.now().Unix() >= q.ExpiresAt {
		v.State = "expired"
	}
	if q.State != store.RestoreRequestApproved {
		return v, nil
	}
	run, err := h.store.RestoreRunOf(q.ItemID, q.KeyID, q.DecidedAt)
	if err != nil || run == nil {
		return v, err
	}
	v.RunID = run.ID
	switch run.Status {
	case "success":
		v.State = "finished"
	case "failed", "cancelled":
		v.State = "failed"
		v.Error = mcpScrubText(run.Error)
	}
	return v, nil
}

type requestRestoreInput struct {
	Domain       string `json:"domain"`
	Item         string `json:"item"`
	RestorePoint string `json:"restorePoint"`
	Target       string `json:"target"`
	BackupFirst  *bool  `json:"backupFirst"`
}

func (h *Handler) toolRequestRestore(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	const tool = "request_restore"
	caller, ok := mcpCallerFrom(ctx)
	if !ok {
		return mcpNoCaller(), nil
	}
	var in requestRestoreInput
	if err := decodeMCPArgs(req.Params.Arguments, &in); err != nil {
		h.logMCPCall(ctx, tool, "invalid_argument")
		return mcpToolError("invalid_argument", err.Error(), nil), nil
	}
	if !caller.CanRequestRestores {
		h.logMCPCall(ctx, tool, "not_permitted")
		return mcpToolError("not_permitted", mcpRestoreNotAllowedMessage, nil), nil
	}
	refuse := func(msg string) (*mcp.CallToolResult, error) {
		h.logMCPCall(ctx, tool, "invalid_argument")
		return mcpToolError("invalid_argument", msg, nil), nil
	}
	target := in.Target
	if target == "" {
		target = "replace"
	}
	switch {
	case !slices.Contains(mcpRestoreDomains, in.Domain):
		return refuse("domain must be one of " + strings.Join(mcpRestoreDomains, ", ") + "; other restores are only possible in the BombVault web interface")
	case !restorePointRe.MatchString(in.RestorePoint):
		return refuse("restorePoint must be a restore point id as list_restore_points reports it")
	case target != "replace" && target != "beside":
		return refuse("target must be replace or beside")
	}
	item, bad := h.resolveMCPItem(in.Domain, in.Item)
	if bad != nil {
		h.logMCPCall(ctx, tool, mcpErrorCodeOf(bad))
		return bad, nil
	}
	backupFirst := in.BackupFirst == nil || *in.BackupFirst

	release, free := h.mcp.acquireList()
	if !free {
		h.logMCPCall(ctx, tool, "busy")
		return mcpToolError("busy", "another restore point listing or check is still running; try again in a moment", nil), nil
	}
	defer release()
	cctx, cancel := h.mcpToolContext(ctx, mcpResticTimeout)
	defer cancel()
	check, err := h.svc.CheckRestore(cctx, restoreCheckRequestOf(in.Domain, item, in.RestorePoint, target, backupFirst))
	if err != nil {
		return h.mcpFailure(ctx, tool, err), nil
	}
	if !check.Ready {
		h.logMCPCall(ctx, tool, "not_restorable")
		return mcpToolError("not_restorable", mcpScrubText(failedCheckText(check)), nil), nil
	}

	q, err := h.store.CreateRestoreRequest(store.RestoreRequest{
		KeyID: caller.KeyID, KeyLabel: caller.Label, Domain: in.Domain, ItemID: item.ID, ItemName: item.Name,
		SnapshotID: in.RestorePoint, Target: target, BackupFirst: backupFirst,
	}, h.mcp.now().Unix(), store.RestoreRequestTTL)
	if errors.Is(err, store.ErrRestoreRequestLimit) {
		h.logMCPCall(ctx, tool, "too_many")
		return mcpToolError("too_many", "this key already has "+strconv.Itoa(store.RestoreRequestsPerKey)+" restore requests waiting for an answer", nil), nil
	}
	if err != nil {
		return h.mcpFailure(ctx, tool, err), nil
	}
	v, err := h.restoreRequestViewOf(q)
	if err != nil {
		return h.mcpFailure(ctx, tool, err), nil
	}
	h.logMCPCall(ctx, tool, "ok")
	log.Printf("api: mcp: restore request %s for %s %q waits for approval", q.ID, q.Domain, q.ItemName) //nolint:gosec // G706: the name is %q-quoted
	return mcpOK(map[string]any{"request": v, "followUp": mcpRestoreFollowUp}), nil
}

type getRestoreRequestInput struct {
	ID string `json:"id"`
}

func (h *Handler) toolGetRestoreRequest(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	const tool = "get_restore_request"
	caller, ok := mcpCallerFrom(ctx)
	if !ok {
		return mcpNoCaller(), nil
	}
	var in getRestoreRequestInput
	if err := decodeMCPArgs(req.Params.Arguments, &in); err != nil {
		h.logMCPCall(ctx, tool, "invalid_argument")
		return mcpToolError("invalid_argument", err.Error(), nil), nil
	}
	if !validRunID(in.ID) {
		h.logMCPCall(ctx, tool, "invalid_argument")
		return mcpToolError("invalid_argument", "id must be a request id as request_restore reports it", nil), nil
	}
	q, err := h.store.GetRestoreRequest(in.ID)
	if errors.Is(err, store.ErrRestoreRequestNotFound) || (err == nil && q.KeyID != caller.KeyID) {
		h.logMCPCall(ctx, tool, "not_found")
		return mcpToolError("not_found", "this key has no restore request with this id", nil), nil
	}
	if err != nil {
		return h.mcpFailure(ctx, tool, err), nil
	}
	v, err := h.restoreRequestViewOf(q)
	if err != nil {
		return h.mcpFailure(ctx, tool, err), nil
	}
	h.logMCPRunCall(ctx, tool, "ok", v.RunID)
	return mcpOK(map[string]any{"request": v}), nil
}

// restoreCheckRequestOf is the pre-flight request the web interface would send
// for the same restore.
func restoreCheckRequestOf(domain string, item mcpItem, snapshotID, target string, backupFirst bool) RestoreCheckRequest {
	req := RestoreCheckRequest{Name: item.Name, SnapshotID: snapshotID, Source: "local", BackupFirst: backupFirst}
	switch domain {
	case "containers":
		req.Kind = checkContainer
	case "vms":
		req.Kind = checkVM
	default:
		req.Kind, req.Name = checkFileSet, item.ID
	}
	if target == "beside" {
		req.Target = targetBeside
		req.BackupFirst = false
	}
	return req
}

// failedCheckText names the first check a restore failed, in the server's own
// words where it has some.
func failedCheckText(c RestoreCheck) string {
	for _, l := range c.Checks {
		if l.Status != lineFail {
			continue
		}
		return "the restore check failed at " + l.ID + ": " + strings.TrimSpace(l.Reason+" "+l.Detail)
	}
	return "the restore check did not pass"
}

// startRestoreRequest starts the normal restore a request stands for, under
// the origin that lets the run history name the key behind it. A paired phone
// backs up what a restore replaces first, as it does for its own restores.
func (h *Handler) startRestoreRequest(ctx context.Context, q store.RestoreRequest, paired bool) (bool, error) {
	ctx = WithRunOrigin(ctx, RunOrigin{Via: viaMCP, KeyID: q.KeyID})
	opts := RestoreOptions{Beside: q.Target == "beside", BackupFirst: q.BackupFirst || paired}
	switch q.Domain {
	case "containers":
		return h.svc.StartRestore(ctx, q.ItemName, q.SnapshotID, "local", opts)
	case "vms":
		return h.svc.StartRestoreVM(ctx, q.ItemName, q.SnapshotID, "local", opts)
	case "files":
		_, started, err := h.svc.StartRestoreFileSet(ctx, q.ItemID, q.SnapshotID, "local", "", true, opts)
		return started, err
	}
	return false, errors.New("no restore for the " + q.Domain + " domain")
}

func restoreRequestIDParam(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.PathValue("id")
	if !validRunID(id) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid request id"})
		return "", false
	}
	return id, true
}

func writeRestoreRequestError(w http.ResponseWriter, err error) {
	for _, c := range []struct {
		err  error
		code string
	}{
		{store.ErrRestoreRequestNotFound, "restore-request-not-found"},
		{store.ErrRestoreRequestSettled, "restore-request-settled"},
		{store.ErrRestoreRequestExpired, "restore-request-expired"},
	} {
		if errors.Is(err, c.err) {
			writeJSON(w, http.StatusOK, codedFailEnvelope(err, c.code))
			return
		}
	}
	writeJSON(w, http.StatusOK, failEnvelope(err))
}

func (h *Handler) handleListRestoreRequests(w http.ResponseWriter, _ *http.Request) {
	rows, err := h.store.PendingRestoreRequests(h.mcp.now().Unix())
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	views := make([]restoreRequestView, 0, len(rows))
	for _, q := range rows {
		v, err := h.restoreRequestViewOf(q)
		if err != nil {
			writeJSON(w, http.StatusOK, failEnvelope(err))
			return
		}
		views = append(views, v)
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"requests": views}))
}

func (h *Handler) handleGetRestoreRequest(w http.ResponseWriter, r *http.Request) {
	id, ok := restoreRequestIDParam(w, r)
	if !ok {
		return
	}
	q, err := h.store.GetRestoreRequest(id)
	if err != nil {
		writeRestoreRequestError(w, err)
		return
	}
	v, err := h.restoreRequestViewOf(q)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"request": v}))
}

// handleApproveRestoreRequest is the only way a request becomes a restore. The
// store settles the answer in one statement, so a second click or a second
// browser cannot start a second restore.
func (h *Handler) handleApproveRestoreRequest(w http.ResponseWriter, r *http.Request) {
	id, ok := restoreRequestIDParam(w, r)
	if !ok {
		return
	}
	q, err := h.store.DecideRestoreRequest(id, store.RestoreRequestApproved, creator(r), h.mcp.now().Unix())
	if err != nil {
		writeRestoreRequestError(w, err)
		return
	}
	started, err := h.startRestoreRequest(r.Context(), q, isPaired(r))
	if err != nil || !started {
		if reopenErr := h.store.ReopenRestoreRequest(id); reopenErr != nil {
			log.Printf("api: mcp: restore request %s: reopen: %v", id, reopenErr)
		}
		if err != nil {
			restoreFail(w, "local", err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "a backup or restore is already running"})
		return
	}
	log.Printf("api: mcp: restore request %s approved, restore of %s %q started", q.ID, q.Domain, q.ItemName) //nolint:gosec // G706: the name is %q-quoted
	v, err := h.restoreRequestViewOf(q)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"request": v}))
}

func (h *Handler) handleDeclineRestoreRequest(w http.ResponseWriter, r *http.Request) {
	id, ok := restoreRequestIDParam(w, r)
	if !ok {
		return
	}
	q, err := h.store.DecideRestoreRequest(id, store.RestoreRequestDeclined, creator(r), h.mcp.now().Unix())
	if err != nil {
		writeRestoreRequestError(w, err)
		return
	}
	v, err := h.restoreRequestViewOf(q)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"request": v}))
}
