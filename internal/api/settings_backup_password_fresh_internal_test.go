package api

import (
	"net/http"
	"strings"
	"testing"
)

func backupPasswordInstance(t *testing.T) *instance {
	t.Helper()
	return newInstance(t, "attic", strings.Repeat("c3", 32))
}

func TestTheBackupPasswordChangesOnlyOnAFreshSignIn(t *testing.T) {
	in := backupPasswordInstance(t)
	fresh := in.session
	in.session = staleSession(t, in)
	if code, out := in.do(t, http.MethodPut, "/api/settings/backup-password", map[string]any{"password": "stored words"}); code != http.StatusForbidden || out["error"] != "signInAgain" {
		t.Fatalf("a sign-in from days ago got %d %v", code, out)
	}
	in.session = fresh
	if _, out := in.do(t, http.MethodGet, "/api/settings/backup-password", nil); out["locked"] != false {
		t.Fatalf("a refused change still set the password: %v", out)
	}
	if code, out := in.do(t, http.MethodPut, "/api/settings/backup-password", map[string]any{"password": "stored words"}); code != http.StatusOK || out["locked"] != true {
		t.Fatalf("a fresh sign-in got %d %v", code, out)
	}
}

func TestTheBackupPasswordIsRemovedOnlyOnAFreshSignIn(t *testing.T) {
	in := backupPasswordInstance(t)
	in.do(t, http.MethodPut, "/api/settings/backup-password", map[string]any{"password": "stored words"})
	fresh := in.session
	in.session = staleSession(t, in)
	if code, out := in.do(t, http.MethodPut, "/api/settings/backup-password", map[string]any{"password": ""}); code != http.StatusForbidden || out["error"] != "signInAgain" {
		t.Fatalf("a removal on a sign-in from days ago got %d %v", code, out)
	}
	in.session = fresh
	if _, out := in.do(t, http.MethodGet, "/api/settings/backup-password", nil); out["locked"] != true {
		t.Fatalf("a refused removal still removed it: %v", out)
	}
}

func TestAnExportWithTheStoredPasswordWantsAFreshSignIn(t *testing.T) {
	in := backupPasswordInstance(t)
	in.do(t, http.MethodPut, "/api/settings/backup-password", map[string]any{"password": "stored words"})
	if _, out := in.do(t, http.MethodGet, "/api/settings/export", nil); out["error"] != nil {
		t.Fatalf("a fresh sign-in was refused: %v", out)
	}
	in.session = staleSession(t, in)
	code, out := in.do(t, http.MethodGet, "/api/settings/export", nil)
	if code != http.StatusForbidden || out["error"] != "signInAgain" {
		t.Fatalf("a sign-in from days ago got %d %v", code, out)
	}
}

func TestAnExportWithoutAStoredPasswordNeedsNoFreshSignIn(t *testing.T) {
	in := backupPasswordInstance(t)
	in.session = staleSession(t, in)
	if code, out := in.do(t, http.MethodGet, "/api/settings/export", nil); code != http.StatusOK || out["error"] != nil {
		t.Fatalf("settings only got %d %v", code, out)
	}
}
