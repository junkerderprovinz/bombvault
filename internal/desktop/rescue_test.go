package desktop

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/rescue"
	"github.com/junkerderprovinz/bombvault/internal/rescuemedia"
)

func openRescue(t *testing.T) *Rescue {
	t.Helper()
	r, err := OpenRescue(t.TempDir(), Tools{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	return r
}

func getJSON(t *testing.T, h http.Handler, path string, v any) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("%s: %v in %s", path, err, rec.Body)
	}
}

func TestTheRescueInstanceTellsThePagesItIsTheStick(t *testing.T) {
	h := openRescue(t).Handler(nil, "")
	var settings struct {
		Platform string `json:"platform"`
	}
	getJSON(t, h, "/api/settings", &settings)
	if settings.Platform != "rescue" {
		t.Errorf("platform %q", settings.Platform)
	}
	var status struct {
		OK      bool   `json:"ok"`
		Version string `json:"version"`
		LAN     bool   `json:"lan"`
	}
	getJSON(t, h, "/api/rescue/status", &status)
	if !status.OK || status.Version == "" || status.LAN {
		t.Errorf("status %+v", status)
	}
}

func TestTheRescueOnTheNetworkWantsThePIN(t *testing.T) {
	r := openRescue(t)
	var shown string
	lan := rescue.NewLAN(func(pin string) { shown = pin })
	h := r.Handler(lan, "https://192.0.2.7")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/rescue/status", nil))
	if rec.Code != http.StatusUnauthorized || shown == "" {
		t.Errorf("without the PIN: %d, PIN shown %q", rec.Code, shown)
	}
}

func TestTheRescueGroupHandsAPhraseToTheJoinOfTheInstance(t *testing.T) {
	r := openRescue(t)
	err := r.group.Join(context.Background(), "these are not the twelve words of any group at all here")
	if err == nil || !strings.Contains(err.Error(), "word") {
		t.Errorf("joining with words of no group: %v", err)
	}
}

func TestTheRescueReadsSecureBootFromTheFirmwareVariable(t *testing.T) {
	dir := t.TempDir()
	if secureBoot(dir) {
		t.Fatal("a computer without the variable reported Secure Boot on")
	}
	name := filepath.Join(dir, "SecureBoot-8be4df61-93ca-11d2-aa0d-00e098032b8c")
	for value, want := range map[byte]bool{0: false, 1: true} {
		if err := os.WriteFile(name, []byte{7, 0, 0, 0, value}, 0o600); err != nil {
			t.Fatal(err)
		}
		if got := secureBoot(dir); got != want {
			t.Errorf("variable %d: Secure Boot %v, want %v", value, got, want)
		}
	}
}

func TestATaggedAppWantsTheRescueISOOfItsRelease(t *testing.T) {
	was := api.Version
	t.Cleanup(func() { api.Version = was })
	api.Version = "v10.8.1"

	m := rescueMedia(t.TempDir())
	if m.Version != "10.8.1" {
		t.Fatalf("version = %q, want 10.8.1 as the ISO and the stick name it", m.Version)
	}
	if got := rescuemedia.ISOName(m.Version); got != "bombvault-rescue-10.8.1-amd64.iso" {
		t.Fatalf("ISO = %q", got)
	}
}
