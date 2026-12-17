package api_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"filippo.io/age"
	"filippo.io/age/armor"
	"github.com/junkerderprovinz/bombvault/internal/api"
)

// Distinctive values, so an assertion on the response body cannot pass by
// accident.
const (
	exportS3Secret  = "S3-SECRET-THAT-MUST-NEVER-LEAK"
	exportRESTPass  = "REST-PASSWORD-THAT-MUST-NEVER-LEAK"
	exportSMTPPass  = "SMTP-PASSWORD-THAT-MUST-NEVER-LEAK" //nolint:gosec // G101: a test fixture string, not a credential
	exportMatrixTok = "MATRIX-TOKEN-THAT-MUST-NEVER-LEAK"
	exportRclone    = "[remote]\ntype = s3\nsecret_access_key = RCLONE-SECRET-THAT-MUST-NEVER-LEAK\n"
)

// seedExportSecrets stores one secret of every kind the credentialed export
// hands out.
func seedExportSecrets(t *testing.T, svc *api.Service) {
	t.Helper()
	if err := svc.SetCloudCreds(api.CloudCreds{
		S3KeyID: "AKIAEXAMPLE", S3Secret: exportS3Secret,
		RESTUser: "bombvault", RESTPassword: exportRESTPass,
	}); err != nil {
		t.Fatalf("seed cloud creds: %v", err)
	}
	if err := svc.SetRcloneConf(exportRclone); err != nil {
		t.Fatalf("seed rclone conf: %v", err)
	}
	if err := svc.SetNotifyConfig(oldNotify(map[string]any{"on": "failure", "smtpEnabled": true, "smtpHost": "smtp.example", "smtpUsername": "bv", "smtpPassword": exportSMTPPass, "matrixEnabled": true, "matrixHomeserver": "https://matrix.example", "matrixRoom": "!r:example", "matrixToken": exportMatrixTok})); err != nil {
		t.Fatalf("seed notify config: %v", err)
	}
}

// allSeededSecrets is every value that must never appear in a response the
// caller was not authorized to receive.
func allSeededSecrets() []string {
	return []string{exportS3Secret, exportRESTPass, exportSMTPPass, exportMatrixTok, "RCLONE-SECRET-THAT-MUST-NEVER-LEAK"}
}

func getRaw(t *testing.T, h http.Handler, path string, c *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, path, nil)
	if c != nil {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

const exportFilePassword = "file password"

// getLockedExport asks for the credentialed export locked with a password and
// returns the file opened again.
func getLockedExport(t *testing.T, h http.Handler, query string, c *http.Cookie) (*httptest.ResponseRecorder, string) {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "/api/settings/export?includeCredentials="+query, nil)
	r.Header.Set("X-Settings-Password", exportFilePassword)
	if c != nil {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		return w, ""
	}
	identity, err := age.NewScryptIdentity(exportFilePassword)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := age.Decrypt(armor.NewReader(bytes.NewReader(w.Body.Bytes())), identity)
	if err != nil {
		t.Fatalf("the export does not open with its password: %v", err)
	}
	plain, err := io.ReadAll(opened)
	if err != nil {
		t.Fatal(err)
	}
	return w, string(plain)
}

// A login password is optional, so without one the recovery kit and the
// locked credentialed export come for the asking, like the rest of the API.
func TestCredentialedExportWorksWithoutALoginPassword(t *testing.T) {
	h, _, svc := newTestRouterSvc(t, &fakeServiceDocker{}, &fakeResticEngine{})
	seedExportSecrets(t, svc)

	if kit := getRaw(t, h, "/api/recovery-kit", nil); kit.Code != http.StatusOK {
		t.Fatalf("recovery kit status = %d, want 200 without a password: %s", kit.Code, kit.Body.String())
	}
	for _, q := range []string{"true", "1", "yes", "on", "TRUE", "On"} {
		w, body := getLockedExport(t, h, q, nil)
		if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Disposition"), "attachment") {
			t.Fatalf("includeCredentials=%s: status = %d, want the file: %s", q, w.Code, w.Body.String())
		}
		for _, secret := range allSeededSecrets() {
			if !strings.Contains(body, secret) {
				t.Fatalf("includeCredentials=%s: the export lacks a stored secret", q)
			}
		}
	}
}

// The plain export carries no credentials (tokens blanked, registry auths
// dropped, userinfo in repo URLs redacted by scrubRepoLocation), so it stays
// open without a login like the rest of the read API.
func TestPlainExportWorksWithoutAuth(t *testing.T) {
	h, _, svc := newTestRouterSvc(t, &fakeServiceDocker{}, &fakeResticEngine{})
	seedExportSecrets(t, svc)

	for _, q := range []string{"", "?includeCredentials=false", "?includeCredentials=0"} {
		w := getRaw(t, h, "/api/settings/export"+q, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("plain export%q: status = %d, want 200", q, w.Code)
		}
		if !strings.Contains(w.Header().Get("Content-Disposition"), "attachment") {
			t.Fatalf("plain export%q: expected the file to stream, got %s", q, w.Body.String())
		}
		body := w.Body.String()
		for _, secret := range allSeededSecrets() {
			if strings.Contains(body, secret) {
				t.Fatalf("plain export%q leaked a stored secret; it must not carry credentials at all", q)
			}
		}
	}
}

// With a login password and a valid session the credentialed export carries
// every secret.
func TestCredentialedExportWorksWhenAuthEnabled(t *testing.T) {
	h, _, svc := newTestRouterSvc(t, &fakeServiceDocker{}, &fakeResticEngine{})
	seedExportSecrets(t, svc)
	cookie := loginCookie(t, h, "correct horse battery staple")

	w, body := getLockedExport(t, h, "true", cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("expected the file to stream, got %s", w.Body.String())
	}
	for _, secret := range allSeededSecrets() {
		if !strings.Contains(body, secret) {
			t.Fatalf("the authorized credentialed export is missing a secret it is supposed to carry")
		}
	}

	// Without the session cookie authGate refuses it.
	if unauth := getRaw(t, h, "/api/settings/export?includeCredentials=true", nil); unauth.Code != http.StatusUnauthorized {
		t.Fatalf("no cookie with auth on: status = %d, want 401", unauth.Code)
	}
}
