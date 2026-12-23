package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// How much of the backups a check reads back. A remote place sends it over the
// phone's own connection.
const (
	checkedPercent       = 5
	checkedRemotePercent = 1
)

// androidCheck is the running check of a place, or the last one. Error is
// empty when everything it read was whole.
type androidCheck struct {
	Running bool   `json:"running"`
	Repo    string `json:"repo"`
	Error   string `json:"error"`
	EndedAt int64  `json:"endedAt,omitempty"`
}

func (s *Service) setAndroidCheck(c androidCheck) {
	s.android.mu.Lock()
	s.android.check = c
	s.android.mu.Unlock()
}

func (s *Service) androidCheckNow() androidCheck {
	s.android.mu.Lock()
	defer s.android.mu.Unlock()
	return s.android.check
}

// startAndroidCheck checks the index of the place repoID names and reads part
// of its backups in the background.
func (s *Service) startAndroidCheck(repoID string) error {
	repo, mode, err := s.androidRepoAndMode(repoID)
	if err != nil {
		return err
	}
	if localRepoMissing(repo) {
		return errors.New("there is no backup to check yet")
	}
	unlock, free := s.tryLockDomainFor("files", "check")
	if !free {
		return s.busyErr("files", errDomainBusy)
	}
	percent := checkedPercent
	if restic.IsRemoteRepo(repo) {
		percent = checkedRemotePercent
	}
	s.setAndroidCheck(androidCheck{Running: true, Repo: repoID})
	go func() {
		defer unlock()
		err := s.readAndroidBackups(s.StopContext(), repo, percent, mode)
		s.setAndroidCheck(androidCheck{Repo: repoID, Error: scrubError(err), EndedAt: time.Now().Unix()})
	}()
	return nil
}

func (s *Service) readAndroidBackups(ctx context.Context, repo string, percent int, mode restic.Mode) (err error) {
	defer s.recoverOperation("check", &err, nil)
	return s.retryAfterUnlock(ctx, repo, mode, func() error { return s.engine.CheckData(ctx, repo, percent, mode) })
}

// GET /api/android/check
func (h *Handler) handleAndroidCheck(w http.ResponseWriter, _ *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"check": h.svc.androidCheckNow()}))
}

// POST /api/android/check
func (h *Handler) handleStartAndroidCheck(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	var body struct {
		Repo string `json:"repo"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if err := h.svc.startAndroidCheck(body.Repo); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}
