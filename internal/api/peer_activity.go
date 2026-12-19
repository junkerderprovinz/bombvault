package api

import (
	"context"
	"net/http"

	"github.com/junkerderprovinz/bombvault/internal/progress"
	"github.com/junkerderprovinz/bombvault/internal/schedule"
)

// activityRuns is how many recent runs a member gets, enough for the tail of
// the activity log the Android app shows.
const activityRuns = 50

// peerActivityResponse is what GET /api/group/peer/activity answers: the
// three inputs of the dashboard's activity log, in the shapes of
// GET /api/runs, GET /api/progress and GET /api/schedule/next.
type peerActivityResponse struct {
	OK       bool               `json:"ok"`
	Runs     []runView          `json:"runs"`
	Progress []progress.Event   `json:"progress"`
	Next     []schedule.NextRun `json:"next"`
}

// activity reads what peerActivityResponse carries. Runs and the scheduler
// belong to the Handler, so the Service's peer route asks through this.
func (h *Handler) activity() (peerActivityResponse, error) {
	runs, err := h.store.ListRuns(activityRuns)
	if err != nil {
		return peerActivityResponse{}, err
	}
	resp := peerActivityResponse{OK: true, Runs: h.runViews(runs), Progress: []progress.Event{}, Next: []schedule.NextRun{}}
	if h.progress != nil {
		resp.Progress = h.progress.Snapshot()
	}
	if h.scheduler != nil {
		resp.Next = h.scheduler.NextRuns()
	}
	return resp, nil
}

func (s *Service) handlePeerActivity(w http.ResponseWriter, _ *http.Request) {
	if s.peerActivity == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "no activity here"})
		return
	}
	resp, err := s.peerActivity()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// handlePeerRun starts one backup job here for a member's server tab and
// answers at once. The whole-server jobs take no choice; a container or a VM
// is named in the body.
// POST /api/group/peer/run/{job}
func (s *Service) handlePeerRun(w http.ResponseWriter, r *http.Request) {
	var start func(context.Context) (bool, error)
	switch job := r.PathValue("job"); job {
	case "everything":
		start = s.StartBackupEverything
	case "flash":
		start = s.StartBackupFlash
	case "config":
		start = s.StartBackupConfig
	case "container", "vm":
		var body struct {
			Name string `json:"name"`
		}
		if !decodeBody(w, r, &body) {
			return
		}
		valid, begin := validResourceName, s.StartBackup
		if job == "vm" {
			valid, begin = validVMName, s.StartBackupVM
		}
		if !valid(body.Name) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid name"})
			return
		}
		start = func(ctx context.Context) (bool, error) { return begin(ctx, body.Name) }
	case "files":
		var body struct {
			Name string `json:"name"`
		}
		if !decodeBody(w, r, &body) {
			return
		}
		set, err := s.store.GetFileSetByName(body.Name)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "no such folder job"})
			return
		}
		start = func(ctx context.Context) (bool, error) { return s.StartBackupFileSet(ctx, set.ID) }
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "unknown job"})
		return
	}
	started, err := start(r.Context())
	if err != nil {
		writeJSON(w, http.StatusConflict, startRefusal(err))
		return
	}
	if !started {
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": "a backup is already running"})
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"started": true}))
}

// handlePeerCancel stops the backup running under a key a member read from
// the activity, the same way the web interface's cancel button does.
// POST /api/group/peer/cancel
func (s *Service) handlePeerCancel(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Key string `json:"key"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"cancelled": s.CancelBackupRun(body.Key, "")}))
}
