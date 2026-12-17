package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/secret"
)

func TestTheBackupKeyEndpointAnswersWithTheKeyThatOpensTheBackups(t *testing.T) {
	appKey := strings.Repeat("b2", 32)
	in := newInstance(t, "attic", appKey)
	code, out := in.do(t, http.MethodGet, "/api/backup-key", nil)
	if code != http.StatusOK || out["key"] != appKey {
		t.Fatalf("own key: %d %v", code, out)
	}

	adopted := strings.Repeat("c3", 32)
	enc, err := secret.Encrypt(appKey, []byte(adopted))
	if err != nil {
		t.Fatal(err)
	}
	if err := in.st.SetAdoptedKey(enc, "kit", false); err != nil {
		t.Fatal(err)
	}
	in.svc.forgetBackupKey()
	code, out = in.do(t, http.MethodGet, "/api/backup-key", nil)
	if code != http.StatusOK || out["key"] != adopted {
		t.Fatalf("adopted key: %d %v", code, out)
	}
}

func TestTheBackupKeyEndpointRefusesAPairedSession(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("b2", 32))
	req := httptest.NewRequest(http.MethodGet, "/api/backup-key", nil)
	req.AddCookie(pairedCookie(t, in))
	w := httptest.NewRecorder()
	in.router.ServeHTTP(w, req)
	if w.Code < 300 || strings.Contains(w.Body.String(), in.appKey) {
		t.Fatalf("a paired session got %d %.120s", w.Code, w.Body.String())
	}
}

func TestTheBackupKeyEndpointNeedsASignIn(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("b2", 32))
	req := httptest.NewRequest(http.MethodGet, "/api/backup-key", nil)
	w := httptest.NewRecorder()
	in.router.ServeHTTP(w, req)
	if w.Code < 300 || strings.Contains(w.Body.String(), in.appKey) {
		t.Fatalf("no session got %d %.120s", w.Code, w.Body.String())
	}
}

func TestAnEmergencyTakesAKeyTypedInBlocksWithSpaces(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("b2", 32))
	key := strings.Repeat("0123abcd", 8)
	blocks := make([]string, 0, 8)
	for i := 0; i < len(key); i += 8 {
		blocks = append(blocks, key[i:i+8])
	}
	typed := " " + strings.Join(blocks, " ") + "\n"
	if err := in.svc.ReadEmergency(t.Context(), emergencyRead{Key: typed}); err != nil {
		t.Fatalf("a key in blocks: %v", err)
	}
	if got := in.svc.emergency.backupKey; got != key {
		t.Errorf("session key %q, want %q", got, key)
	}
}
