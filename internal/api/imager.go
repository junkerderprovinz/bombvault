package api

import (
	"context"
	"errors"
	"net/http"
	"runtime"
)

// ImagerState is how the helper that reads whole disks with full rights
// stands on this computer.
type ImagerState string

const (
	ImagerReady   ImagerState = "ready"
	ImagerMissing ImagerState = "missing"
	// ImagerAdminsOnly means the helper serves administrators only and this
	// account is none, so setting it up would not help.
	ImagerAdminsOnly  ImagerState = "admins-only"
	ImagerUnsupported ImagerState = "unsupported"
)

// ErrImagerRefused means the person turned the administrator prompt down.
var ErrImagerRefused = errors.New("the administrator prompt was turned down, so whole-disk images stay off")

// ImagerSetup tells whether the imager is set up and sets it up, asking for
// administrator rights once.
type ImagerSetup interface {
	ImagerState(ctx context.Context) ImagerState
	InstallImager(ctx context.Context) error
}

// SetImagerSetup gives the service what sets up the imager on this computer.
func (s *Service) SetImagerSetup(setup ImagerSetup) {
	s.disks.mu.Lock()
	defer s.disks.mu.Unlock()
	s.disks.imager = setup
}

// imagerState is how the imager stands. Without a setup it is ready when
// something reads the disks already, as on a server.
func (s *Service) imagerState(ctx context.Context) ImagerState {
	s.disks.mu.Lock()
	setup, source := s.disks.imager, s.disks.source
	s.disks.mu.Unlock()
	switch {
	case setup != nil:
		return setup.ImagerState(ctx)
	case source != nil:
		return ImagerReady
	}
	return ImagerUnsupported
}

func (h *Handler) handleImagerState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"state": h.svc.imagerState(r.Context()), "os": runtime.GOOS}))
}

func (h *Handler) handleInstallImager(w http.ResponseWriter, r *http.Request) {
	h.svc.disks.mu.Lock()
	setup := h.svc.disks.imager
	h.svc.disks.mu.Unlock()
	fail := func(reason string, err error) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "reason": reason, "error": err.Error()})
	}
	switch state := h.svc.imagerState(r.Context()); {
	case state == ImagerReady:
		writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"state": state}))
		return
	case state == ImagerAdminsOnly:
		fail("admins-only", errors.New("only an administrator can take whole-disk images on this computer"))
		return
	case setup == nil:
		fail("failed", errNoDiskSource)
		return
	}
	if err := setup.InstallImager(r.Context()); err != nil {
		if errors.Is(err, ErrImagerRefused) {
			fail("refused", err)
		} else {
			fail("failed", err)
		}
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"state": h.svc.imagerState(r.Context())}))
}
