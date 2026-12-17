package api

import (
	"bytes"
	"encoding/json"
	"filippo.io/age"
	"filippo.io/age/armor"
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

func TestExportWithoutAPasswordCarriesNoCredentials(t *testing.T) {
	src, srcStore := newPortableHandler(t, appKeyA)
	seedSource(t, src, srcStore)

	for _, query := range []string{"", "?includeCredentials=true"} {
		rec := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/api/settings/export"+query, nil)
		if signedIn := sessionOf(src); signedIn != nil {
			r.Header = signedIn
		}
		src.handleExportSettings(rec, r)

		if rec.Code != http.StatusOK {
			t.Fatalf("export%q: status = %d, want 200", query, rec.Code)
		}
		var exp settingsExport
		if err := json.Unmarshal(rec.Body.Bytes(), &exp); err != nil {
			t.Fatalf("export%q is not plain JSON: %v", query, err)
		}
		if exp.Credentials != nil {
			t.Fatalf("export%q carries credentials", query)
		}
		for _, secret := range []string{"topsecret", "rclonesecret", "matrixsecret"} {
			if strings.Contains(rec.Body.String(), secret) {
				t.Fatalf("export%q carries %q", query, secret)
			}
		}
	}
}

func TestAPasswordAloneLocksTheCredentialsIn(t *testing.T) {
	src, srcStore := newPortableHandler(t, appKeyA)
	seedSource(t, src, srcStore)

	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/api/settings/export", nil)
	if signedIn := sessionOf(src); signedIn != nil {
		r.Header = signedIn
	}
	r.Header.Set(settingsPasswordHeader, "correct horse")
	src.handleExportSettings(rec, r)

	plain, err := unlockSettings(rec.Body.Bytes(), "correct horse")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	var exp settingsExport
	if err := json.Unmarshal(plain, &exp); err != nil {
		t.Fatal(err)
	}
	if exp.Credentials == nil || exp.Credentials.Cloud.S3Secret != "topsecret" {
		t.Fatalf("credentials = %+v", exp.Credentials)
	}
}

func TestLockedCredentialsOpenWithThePassword(t *testing.T) {
	src, srcStore := newPortableHandler(t, appKeyA)
	seedSource(t, src, srcStore)

	body := exportLocked(t, src, "correct horse")
	if bytes.Contains(body, []byte("topsecret")) {
		t.Fatal("the S3 secret stands in the clear")
	}
	plain, err := unlockSettings(body, "correct horse")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	var exp settingsExport
	if err := json.Unmarshal(plain, &exp); err != nil {
		t.Fatal(err)
	}
	if exp.Credentials == nil || exp.Credentials.Cloud.S3Secret != "topsecret" {
		t.Fatalf("credentials = %+v", exp.Credentials)
	}
}

func TestLockedExportUsesWorkFactorSixteen(t *testing.T) {
	src, srcStore := newPortableHandler(t, appKeyA)
	seedSource(t, src, srcStore)

	body := exportLocked(t, src, "correct horse")
	_, factor, err := scryptHeader(body)
	if err != nil {
		t.Fatal(err)
	}
	if factor != 16 {
		t.Fatalf("work factor = %d, want 16", factor)
	}
}

func lockWithFactor(t *testing.T, plain []byte, password string, factor int) []byte {
	t.Helper()
	recipient, err := age.NewScryptRecipient(password)
	if err != nil {
		t.Fatal(err)
	}
	recipient.SetWorkFactor(factor)
	var out bytes.Buffer
	aw := armor.NewWriter(&out)
	w, err := age.Encrypt(aw, recipient)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(plain); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := aw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestImportRefusesAnOversizedWorkFactor(t *testing.T) {
	src, srcStore := newPortableHandler(t, appKeyA)
	seedSource(t, src, srcStore)
	_, exp := doExport(t, src, "")
	plain, _ := json.Marshal(exp)

	dst, _ := newPortableHandler(t, appKeyB)
	env := importLocked(t, dst, lockWithFactor(t, plain, "correct horse", 19), "correct horse")
	if env["ok"] != false || env["code"] != "import-unreadable" {
		t.Fatalf("envelope = %v", env)
	}
	if ok := importLocked(t, dst, lockWithFactor(t, plain, "correct horse", 18), "correct horse"); ok["ok"] != true {
		t.Fatalf("a work factor of 18 is refused: %v", ok)
	}
}

func TestImportRefusesAScryptSaltOfTheWrongSize(t *testing.T) {
	file := []byte("age-encryption.org/v1\n-> scrypt AAAA 16\nAAAA\n--- AAAA\nxxxx")
	var armored bytes.Buffer
	aw := armor.NewWriter(&armored)
	_, _ = aw.Write(file)
	_ = aw.Close()

	if _, err := unlockSettings(armored.Bytes(), "correct horse"); err == nil || !strings.Contains(err.Error(), "salt") {
		t.Fatalf("err = %v, want a salt refusal", err)
	}
}

func TestImportStillReadsAnOldPlainCredentialFile(t *testing.T) {
	src, srcStore := newPortableHandler(t, appKeyA)
	seedSource(t, src, srcStore)
	body, _ := doExport(t, src, "?includeCredentials=true")
	if settingsLocked(body) {
		t.Fatal("the helper should hand back the plain envelope")
	}

	dst, dstStore := newPortableHandler(t, appKeyB)
	if env := importLocked(t, dst, body, ""); env["ok"] != true {
		t.Fatalf("import = %v", env)
	}
	got, _ := dstStore.GetSettings()
	if got.ContainersSchedule != "daily 02:00" {
		t.Fatalf("schedule = %q", got.ContainersSchedule)
	}
}
