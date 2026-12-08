package api_test

import (
	"net/http"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/platform"
)

func TestTheFirstStartOfADesktopStaysDoneOnceFinished(t *testing.T) {
	h, _, _ := desktopRouter(t, platform.Desktop{})
	if _, m := doJSON(t, h, http.MethodGet, "/api/desktop/start", ""); m["done"] != false {
		t.Fatalf("a fresh desktop says done = %v", m["done"])
	}
	if w, m := doJSON(t, h, http.MethodPost, "/api/desktop/start", "{}"); w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("finish: %d %v", w.Code, m)
	}
	if _, m := doJSON(t, h, http.MethodGet, "/api/desktop/start", ""); m["done"] != true {
		t.Errorf("after the finish done = %v", m["done"])
	}
}

func TestAServerHasNoFirstStartToShow(t *testing.T) {
	h, _, _ := desktopRouter(t, platform.Generic{})
	if _, m := doJSON(t, h, http.MethodGet, "/api/desktop/start", ""); m["done"] != true {
		t.Errorf("a server says done = %v", m["done"])
	}
}

func TestADesktopNamesItsSystemInTheHealth(t *testing.T) {
	h, _, _ := desktopRouter(t, platform.Desktop{})
	if _, m := doJSON(t, h, http.MethodGet, "/api/health", ""); m["os"] == "" || m["os"] == nil {
		t.Errorf("health = %v, want an os", m)
	}
	server, _, _ := desktopRouter(t, platform.Generic{})
	if _, m := doJSON(t, server, http.MethodGet, "/api/health", ""); m["os"] != nil {
		t.Errorf("a server names its os: %v", m["os"])
	}
}
