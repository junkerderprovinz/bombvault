package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/config"
)

func putBackupPassword(t *testing.T, h *Handler, password string) map[string]any {
	t.Helper()
	rec := httptest.NewRecorder()
	body, _ := json.Marshal(map[string]string{"password": password})
	h.handlePutBackupPassword(rec, jsonReq(http.MethodPut, "/api/settings/backup-password", strings.NewReader(string(body))))
	return envelopeOf(t, rec)
}

func getBackupPassword(t *testing.T, h *Handler) map[string]any {
	t.Helper()
	rec := httptest.NewRecorder()
	h.handleGetBackupPassword(rec, httptest.NewRequest(http.MethodGet, "/api/settings/backup-password", nil))
	return envelopeOf(t, rec)
}

func envelopeOf(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("decode: %v (body=%s)", err, rec.Body.String())
	}
	return m
}

func exportWithout(t *testing.T, h *Handler) []byte {
	t.Helper()
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/api/settings/export", nil)
	h.handleExportSettings(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("export status = %d", rec.Code)
	}
	return rec.Body.Bytes()
}

func TestTheBackupPasswordIsLockedOnceItIsSet(t *testing.T) {
	h, _ := newPortableHandler(t, appKeyA)
	if got := getBackupPassword(t, h); got["ok"] != true || got["locked"] != false {
		t.Fatalf("fresh install = %v", got)
	}
	if got := putBackupPassword(t, h, "stored words"); got["ok"] != true || got["locked"] != true {
		t.Fatalf("after set = %v", got)
	}
	if got := getBackupPassword(t, h); got["locked"] != true {
		t.Fatalf("read back = %v", got)
	}
	if got := putBackupPassword(t, h, ""); got["locked"] != false {
		t.Fatalf("after remove = %v", got)
	}
}

func TestTheBackupPasswordNeverLeavesTheServer(t *testing.T) {
	h, _ := newPortableHandler(t, appKeyA)
	putBackupPassword(t, h, "stored words")

	for _, body := range [][]byte{
		[]byte(mustJSON(t, getBackupPassword(t, h))),
		[]byte(mustJSON(t, putBackupPassword(t, h, "stored words"))),
	} {
		if strings.Contains(string(body), "stored words") {
			t.Fatalf("the password is in an answer: %s", body)
		}
	}
	raw, err := os.ReadFile(filepath.Join(h.cfg.DataDir, backupPasswordFile))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "stored words") {
		t.Fatal("the password lies in the clear beside the config")
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAnEmptyPasswordSealsWithTheStoredOne(t *testing.T) {
	src, srcStore := newPortableHandler(t, appKeyA)
	seedSource(t, src, srcStore)
	putBackupPassword(t, src, "stored words")

	body := exportWithout(t, src)
	if !settingsLocked(body) {
		t.Fatalf("the export is not sealed: %.60s", body)
	}
	plain, err := unlockSettings(body, "stored words")
	if err != nil {
		t.Fatalf("the stored password does not open it: %v", err)
	}
	var exp settingsExport
	if err := json.Unmarshal(plain, &exp); err != nil {
		t.Fatal(err)
	}
	if exp.Credentials == nil || exp.Credentials.Cloud.S3Secret != "topsecret" {
		t.Fatalf("credentials = %+v", exp.Credentials)
	}
	if exp.BackupKey == "" {
		t.Fatal("the file carries no backup key")
	}
	if strings.Contains(string(plain), "stored words") {
		t.Fatal("the stored password is inside its own export")
	}
}

func TestATypedPasswordWinsOverTheStoredOne(t *testing.T) {
	src, srcStore := newPortableHandler(t, appKeyA)
	seedSource(t, src, srcStore)
	putBackupPassword(t, src, "stored words")

	body := exportLocked(t, src, "typed words")
	if _, err := unlockSettings(body, "stored words"); err == nil {
		t.Fatal("the stored password opens a file sealed with a typed one")
	}
	if _, err := unlockSettings(body, "typed words"); err != nil {
		t.Fatalf("the typed password does not open it: %v", err)
	}
}

func TestWithNothingStoredAnEmptyPasswordGivesSettingsOnly(t *testing.T) {
	src, srcStore := newPortableHandler(t, appKeyA)
	seedSource(t, src, srcStore)

	body := exportWithout(t, src)
	if settingsLocked(body) {
		t.Fatal("a file with no password is sealed")
	}
	if strings.Contains(string(body), "topsecret") {
		t.Fatal("the plain file carries a credential")
	}
}

func TestANodeLeavesTheKeyOutOfAFileSealedWithTheStoredPassword(t *testing.T) {
	src, srcStore := newPortableHandler(t, appKeyA)
	seedSource(t, src, srcStore)
	src.cfg.Mode = config.ModeNode
	putBackupPassword(t, src, "stored words")

	plain, err := unlockSettings(exportWithout(t, src), "stored words")
	if err != nil {
		t.Fatal(err)
	}
	var exp settingsExport
	if err := json.Unmarshal(plain, &exp); err != nil {
		t.Fatal(err)
	}
	if exp.BackupKey != "" {
		t.Fatal("a node hands out its key")
	}
}

func TestAStoredPasswordThatDoesNotOpenStopsTheExport(t *testing.T) {
	src, srcStore := newPortableHandler(t, appKeyA)
	seedSource(t, src, srcStore)
	putBackupPassword(t, src, "stored words")
	src.cfg.AppKey = appKeyB

	rec := httptest.NewRecorder()
	src.handleExportSettings(rec, httptest.NewRequest(http.MethodGet, "/api/settings/export", nil))
	if got := envelopeOf(t, rec); got["ok"] != false {
		t.Fatalf("answer = %v", got)
	}
}
