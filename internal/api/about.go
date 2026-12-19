package api

import (
	"net/http"
	"os"
	"strings"
)

// instanceAbout is what the cards of the other instances of a group show
// under this one's name.
type instanceAbout struct {
	OK      bool   `json:"ok,omitempty"`
	Kind    string `json:"kind"`
	System  string `json:"system"`
	Version string `json:"version"`
}

func (s *Service) about() instanceAbout {
	system := strings.TrimSpace(os.Getenv("HOST_OS"))
	if system == "" {
		system = s.groupSystem()
	}
	return instanceAbout{Kind: s.groupKind(), System: system, Version: Version}
}

// handleAbout serves GET /api/system/about.
func (h *Handler) handleAbout(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.svc.about())
}

func (s *Service) handlePeerAbout(w http.ResponseWriter, _ *http.Request) {
	about := s.about()
	about.OK = true
	writeJSON(w, http.StatusOK, about)
}

// handleMemberAbout asks a member what it says about itself, for its card.
// GET /api/group/members/{id}/about
func (h *Handler) handleMemberAbout(w http.ResponseWriter, r *http.Request) {
	var about instanceAbout
	if err := h.svc.callMember(r.Context(), r.PathValue("id"), http.MethodGet, "/api/group/peer/about", nil, &about); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"kind": about.Kind, "system": about.System, "version": about.Version}))
}
