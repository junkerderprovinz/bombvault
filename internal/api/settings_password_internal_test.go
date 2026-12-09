package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func exportLocked(t *testing.T, h *Handler, password string) []byte {
	t.Helper()
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/api/settings/export?includeCredentials=true", nil)
	if signedIn := sessionOf(h); signedIn != nil {
		r.Header = signedIn
	}
	r.Header.Set(settingsPasswordHeader, password)
	h.handleExportSettings(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("export status = %d", rec.Code)
	}
	return rec.Body.Bytes()
}

func importLocked(t *testing.T, h *Handler, body []byte, password string) map[string]any {
	t.Helper()
	rec := httptest.NewRecorder()
	r := jsonReq(http.MethodPost, "/api/settings/import?apply=true", bytes.NewReader(body))
	if password != "" {
		r.Header.Set(settingsPasswordHeader, password)
	}
	h.handleImportSettings(rec, r)
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("decode import envelope: %v (body=%s)", err, rec.Body.String())
	}
	return m
}

func TestExportWithAPasswordLocksTheWholeFile(t *testing.T) {
	src, srcStore := newPortableHandler(t, appKeyA)
	seedSource(t, src, srcStore)

	body := exportLocked(t, src, "correct horse")
	if !strings.HasPrefix(string(body), "-----BEGIN AGE ENCRYPTED FILE-----") {
		t.Fatalf("a locked export is not an age file: %.60s", body)
	}
	for _, secret := range []string{"topsecret", "rclonesecret", "matrixsecret", "schemaVersion"} {
		if bytes.Contains(body, []byte(secret)) {
			t.Fatalf("%q stands in the clear in a locked export", secret)
		}
	}
}

func TestImportOpensALockedFileWithItsPassword(t *testing.T) {
	src, srcStore := newPortableHandler(t, appKeyA)
	seedSource(t, src, srcStore)
	body := exportLocked(t, src, "correct horse")

	dst, dstStore := newPortableHandler(t, appKeyB)
	if env := importLocked(t, dst, body, "correct horse"); env["ok"] != true {
		t.Fatalf("import with the right password = %v", env)
	}
	want, _ := srcStore.GetSettings()
	got, _ := dstStore.GetSettings()
	if got.ContainersSchedule != want.ContainersSchedule {
		t.Fatalf("schedule = %q, want %q", got.ContainersSchedule, want.ContainersSchedule)
	}
}

func TestImportAsksForThePasswordOfALockedFile(t *testing.T) {
	src, srcStore := newPortableHandler(t, appKeyA)
	seedSource(t, src, srcStore)
	body := exportLocked(t, src, "correct horse")

	dst, dstStore := newPortableHandler(t, appKeyB)
	before, _ := dstStore.GetSettings()
	for _, password := range []string{"", "wrong"} {
		env := importLocked(t, dst, body, password)
		if env["ok"] != false || env["code"] != "import-password" {
			t.Fatalf("password %q: envelope = %v", password, env)
		}
	}
	after, _ := dstStore.GetSettings()
	if after.ContainersSchedule != before.ContainersSchedule {
		t.Fatal("a refused import wrote settings")
	}
}

func TestExportWithoutAPasswordStaysPlainJSON(t *testing.T) {
	src, srcStore := newPortableHandler(t, appKeyA)
	seedSource(t, src, srcStore)

	var exp settingsExport
	if err := json.Unmarshal(exportLocked(t, src, ""), &exp); err != nil {
		t.Fatalf("an export without a password is not JSON: %v", err)
	}
}
