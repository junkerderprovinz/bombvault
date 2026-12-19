package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/platform"
)

func TestAnInstanceSaysWhatItIs(t *testing.T) {
	t.Setenv("HOST_OS", "Unraid 7.2")
	s := &Service{}
	s.SetPlatform(platform.Generic{})
	want := instanceAbout{Kind: "container", System: "Unraid 7.2", Version: Version}
	if got := s.about(); got != want {
		t.Errorf("about = %+v, want %+v", got, want)
	}
}

func TestTheSystemFallsBackToTheHostWhenNoneIsNamed(t *testing.T) {
	t.Setenv("HOST_OS", "")
	s := &Service{}
	s.SetPlatform(platform.Unraid{})
	if got := s.about().System; got != "Unraid" {
		t.Errorf("system = %q, want Unraid", got)
	}
}

func TestAboutIsServedToTheOwnerAndToAMember(t *testing.T) {
	t.Setenv("HOST_OS", "Unraid")
	h := &Handler{svc: &Service{}}
	h.svc.SetPlatform(platform.Generic{})
	rec := httptest.NewRecorder()
	h.handleAbout(rec, httptest.NewRequest(http.MethodGet, "/api/system/about", nil))
	if rec.Code != http.StatusOK || !containsAll(rec.Body.String(), `"kind":"container"`, `"system":"Unraid"`, `"version":`) {
		t.Fatalf("owner: %d %s", rec.Code, rec.Body)
	}
	status, body := h.svc.callPeer(context.Background(), peerCall{Method: http.MethodGet, Path: "/api/group/peer/about"})
	if status != http.StatusOK || !containsAll(string(body), `"kind":"container"`, `"system":"Unraid"`) {
		t.Fatalf("peer: %d %s", status, body)
	}
}

func TestACardReadsWhatAMemberSaysAboutItself(t *testing.T) {
	t.Setenv("HOST_OS", "Unraid")
	g := newWindowRig(t)
	code, out := g.tower.do(t, http.MethodGet, "/api/group/members/"+g.attic.id(t)+"/about", nil)
	if code != http.StatusOK || out["ok"] != true || out["system"] != "Unraid" || out["kind"] == "" || out["version"] == "" {
		t.Fatalf("member about: %d %v", code, out)
	}
}

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		if !strings.Contains(s, p) {
			return false
		}
	}
	return true
}
