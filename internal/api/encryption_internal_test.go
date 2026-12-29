package api

import (
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // what authenticator apps use
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/lockbox"
	"github.com/junkerderprovinz/bombvault/internal/secret"
	"github.com/junkerderprovinz/parleyport/kit/sealedkey"
	"github.com/junkerderprovinz/parleyport/kit/signin"
)

// The locks of a test cost next to nothing.
func init() { exportLockWork = 4 }

// boxInstance is an instance that holds its key in a box of its own, on a
// machine called "board".
func boxInstance(t *testing.T, appKey string) *instance { return boxInstanceNamed(t, "attic", appKey) }

func boxInstanceNamed(t *testing.T, name, appKey string) *instance {
	t.Helper()
	in := newInstance(t, name, appKey)
	dir := in.h.cfg.DataDir
	box, err := lockbox.Open(dir, lockbox.Options{EnvKey: appKey, Machine: func() []string { return []string{"board"} }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(box.Wait)
	in.useBox(box)
	in.session = signInWith(t, in.router, testPassword)
	return in
}

// useBox starts the instance again with its key in box.
func (in *instance) useBox(box *lockbox.Box) {
	cfg := in.h.cfg
	cfg.Box, in.svc.cfg.Box = box, box
	in.h = NewHandler(cfg, in.st, nil, in.svc, nil, nil)
	in.router = in.h.Router()
}

// authenticatorCode is what an authenticator app shows for a secret of the
// sign-in.
func authenticatorCode(t *testing.T, secret string, at time.Time) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha1.New, key)
	_ = binary.Write(mac, binary.BigEndian, at.Unix()/30)
	sum := mac.Sum(nil)
	from := sum[len(sum)-1] & 0xf
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(sum[from:from+4])&0x7fffffff%1_000_000)
}

// turnOnTwoFactor asks the owner for the code of an authenticator app from now
// on and returns the recovery codes that came with it.
func (in *instance) turnOnTwoFactor(t *testing.T) []string {
	t.Helper()
	var made struct{ Secret string }
	if err := json.Unmarshal(kitRequest(t, in.router, http.MethodPost, "me/totp", in.session, map[string]any{}).Body.Bytes(), &made); err != nil {
		t.Fatal(err)
	}
	w := kitRequest(t, in.router, http.MethodPost, "me/totp/confirm", in.session, map[string]any{"code": authenticatorCode(t, made.Secret, time.Now())})
	var out struct{ Codes []string }
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != http.StatusOK {
		t.Fatalf("%d %s, %v", w.Code, w.Body, err)
	}
	in.session = sessionFrom(t, w)
	return out.Codes
}

// signInWithRecovery signs in with the password and code, and returns the
// status of the second step.
func (in *instance) signInWithRecovery(t *testing.T, code string) int {
	t.Helper()
	step := kitRequest(t, in.router, http.MethodPost, "login", "", map[string]any{"password": testPassword}).Result().Cookies()
	r := httptest.NewRequest(http.MethodPost, signin.APIPrefix+"login/totp", strings.NewReader(`{"code":"`+code+`"}`))
	r.Host = "localhost"
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	for _, c := range step {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	in.router.ServeHTTP(w, r)
	return w.Code
}

func TestOneRecoveryCodeSignsInAndOpensTheKeyElsewhereOnlyOnce(t *testing.T) {
	in := boxInstance(t, strings.Repeat("d1", 32))
	codes := in.turnOnTwoFactor(t)
	if len(codes) != 5 || in.h.cfg.Box.State().Codes != 5 {
		t.Fatalf("two-factor gave %d codes, the key has %d", len(codes), in.h.cfg.Box.State().Codes)
	}
	if got := in.signInWithRecovery(t, codes[0]); got != http.StatusOK {
		t.Fatalf("the first sign-in with a code: %d", got)
	}
	if got := in.signInWithRecovery(t, codes[0]); got != http.StatusUnauthorized {
		t.Fatalf("the same code once more: %d", got)
	}
	if err := moved(t, in).Unlock(codes[0]); !errors.Is(err, sealedkey.ErrWrong) {
		t.Fatalf("a used code opens the key: %v", err)
	}
	if err := moved(t, in).Unlock(codes[1]); err != nil {
		t.Fatal(err)
	}
}

func TestTwoFactorKeepsTheRecoveryCodesThereAre(t *testing.T) {
	in := boxInstance(t, strings.Repeat("d2", 32))
	_, out := in.do(t, http.MethodPost, "/api/encryption/codes", map[string]any{})
	made, _ := out["codes"].([]any)
	if codes := in.turnOnTwoFactor(t); len(codes) != 0 {
		t.Fatalf("two-factor made %d more", len(codes))
	}
	if got := in.signInWithRecovery(t, made[0].(string)); got != http.StatusOK {
		t.Fatalf("a code from before two-factor: %d", got)
	}
}

func TestNewRecoveryCodesEndTheOldOnesOfTwoFactor(t *testing.T) {
	appKey := strings.Repeat("d3", 32)
	in := newInstance(t, "attic", appKey)
	old := in.turnOnTwoFactor(t)
	box, err := lockbox.Open(in.h.cfg.DataDir, lockbox.Options{EnvKey: appKey, Machine: func() []string { return []string{"board"} }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(box.Wait)
	in.useBox(box)
	if got := in.signInWithRecovery(t, old[0]); got != http.StatusOK {
		t.Fatalf("an old code before there are new ones: %d", got)
	}
	if code, out := in.do(t, http.MethodPost, "/api/encryption/codes", map[string]any{}); code != http.StatusOK {
		t.Fatalf("%d %v", code, out)
	}
	if got := in.signInWithRecovery(t, old[1]); got != http.StatusUnauthorized {
		t.Fatalf("an old code after there are new ones: %d", got)
	}
}

func TestWhereTheSystemKeepsTheKeyTwoFactorHasCodesOfItsOwn(t *testing.T) {
	in := newInstance(t, "desk", strings.Repeat("d4", 32))
	box, err := lockbox.Open(in.h.cfg.DataDir, lockbox.Options{EnvKey: in.appKey, EnvOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(box.Wait)
	in.useBox(box)
	if codes := in.turnOnTwoFactor(t); len(codes) != 10 {
		t.Fatalf("two-factor gave %d codes", len(codes))
	}
	if code, out := in.do(t, http.MethodPost, "/api/encryption/codes", map[string]any{}); code != http.StatusConflict {
		t.Fatalf("%d %v", code, out)
	}
}

// moved opens the data folder of in on another machine.
func moved(t *testing.T, in *instance) *lockbox.Box {
	t.Helper()
	in.h.cfg.Box.Wait()
	dir := t.TempDir()
	raw, err := os.ReadFile(filepath.Join(in.h.cfg.DataDir, lockbox.KeyFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, lockbox.KeyFile), raw, 0o600); err != nil { //nolint:gosec // test file
		t.Fatal(err)
	}
	box, err := lockbox.Open(dir, lockbox.Options{Machine: func() []string { return []string{"another board"} }})
	if err != nil {
		t.Fatal(err)
	}
	return box
}

func exportOf(t *testing.T, in *instance) []byte { return exportUnder(t, in, "") }

func exportUnder(t *testing.T, in *instance, password string) []byte {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "/api/settings/export", nil)
	r.Host = "localhost"
	if password != "" {
		r.Header.Set(settingsPasswordHeader, password)
	}
	if in.session != "" {
		r.AddCookie(sessionCookieFor(in.session))
	}
	w := httptest.NewRecorder()
	in.router.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("export: %d %s", w.Code, w.Body)
	}
	return w.Body.Bytes()
}

func exported(t *testing.T, plain []byte) settingsExport {
	t.Helper()
	var exp settingsExport
	if err := json.Unmarshal(plain, &exp); err != nil {
		t.Fatal(err)
	}
	return exp
}

func TestThePasswordOfTheSignInOpensTheKeyElsewhere(t *testing.T) {
	appKey := strings.Repeat("c3", 32)
	in := boxInstance(t, appKey)
	if _, out := in.do(t, http.MethodGet, "/api/encryption", nil); out["encrypted"] != true || out["offered"] != true || out["exportLocked"] != true {
		t.Fatalf("after a sign-in: %v", out)
	}

	there := moved(t, in)
	if !there.Locked() {
		t.Fatal("another machine opens the key by itself")
	}
	if err := there.Unlock(testPassword); err != nil {
		t.Fatal(err)
	}
	if got, err := there.AppKey(); err != nil || got != appKey {
		t.Fatalf("the key is %s, %v", got, err)
	}
}

func TestFilesThatKeptTheirFormAreNamed(t *testing.T) {
	in := boxInstance(t, strings.Repeat("e1", 32))
	broken := true
	in.h.cfg.Box.Follow("signIns", func(bool) error {
		if broken {
			return errors.New("no space left")
		}
		return nil
	})
	in.h.cfg.Box.Follow("settings", func(bool) error { return nil })
	_, out := in.do(t, http.MethodGet, "/api/encryption", nil)
	if out["encrypted"] != false || out["recoverable"] != true || out["changing"] != false || fmt.Sprint(out["unconverted"]) != "[signIns]" {
		t.Errorf("with a password: %v", out)
	}
	removePasswordOn(t, in.router, in.session, testPassword)
	in.h.cfg.Box.Wait()
	in.session = ""
	_, out = in.do(t, http.MethodGet, "/api/encryption", nil)
	if out["encrypted"] != false || out["recoverable"] != false || fmt.Sprint(out["unconverted"]) != "[signIns]" {
		t.Errorf("without one: %v", out)
	}
	broken = false
	in.session = setPasswordOn(t, in.router, testPassword)
	in.h.cfg.Box.Wait()
	if _, out = in.do(t, http.MethodGet, "/api/encryption", nil); out["encrypted"] != true || fmt.Sprint(out["unconverted"]) != "[]" {
		t.Errorf("once it works: %v", out)
	}
}

func TestAChangedPasswordTakesTheOldOnesPlaceAtTheKeyAndTheExport(t *testing.T) {
	in := boxInstance(t, strings.Repeat("c4", 32))
	next := "another long password"
	if w := kitRequest(t, in.router, http.MethodPut, "me/password", in.session, map[string]any{"current": testPassword, "next": next}); w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body)
	} else if s := w.Result().Cookies(); len(s) > 0 {
		in.session = sessionFrom(t, w)
	}
	there := moved(t, in)
	if there.Unlock(testPassword) == nil {
		t.Error("the old password still opens the key")
	}
	if err := there.Unlock(next); err != nil {
		t.Error(err)
	}
	file := exportOf(t, in)
	if _, err := unlockSettings(file, testPassword); err == nil {
		t.Error("the old password still opens the export")
	}
	if _, err := unlockSettings(file, next); err != nil {
		t.Error(err)
	}
}

func TestWithoutAPasswordEverythingIsOpenAgain(t *testing.T) {
	in := boxInstance(t, strings.Repeat("c5", 32))
	removePasswordOn(t, in.router, in.session, testPassword)
	in.session = ""
	if _, out := in.do(t, http.MethodGet, "/api/encryption", nil); out["encrypted"] != false || out["exportLocked"] != false {
		t.Fatalf("after the removal: %v", out)
	}
	if moved(t, in).Locked() {
		t.Error("another machine cannot open the key")
	}
	file := exportOf(t, in)
	if settingsLocked(file) {
		t.Error("the export is locked with a password that is gone")
	}
	if exported(t, file).Credentials != nil {
		t.Error("an open export carries the credentials")
	}
}

func TestRecoveryCodesWantAFreshSignInAndOpenTheKeyElsewhere(t *testing.T) {
	in := boxInstance(t, strings.Repeat("c6", 32))
	fresh := in.session
	in.session = staleSession(t, in)
	if code, out := in.do(t, http.MethodPost, "/api/encryption/codes", map[string]any{}); code != http.StatusForbidden || out["error"] != "signInAgain" {
		t.Fatalf("a sign-in from days ago got %d %v", code, out)
	}
	in.session = fresh
	code, out := in.do(t, http.MethodPost, "/api/encryption/codes", map[string]any{})
	codes, _ := out["codes"].([]any)
	if code != http.StatusOK || len(codes) != 5 {
		t.Fatalf("%d %v", code, out)
	}
	if err := moved(t, in).Unlock(codes[3].(string)); err != nil {
		t.Fatal(err)
	}
}

func TestRecoveryCodesNeedAPassword(t *testing.T) {
	in := boxInstance(t, strings.Repeat("c7", 32))
	removePasswordOn(t, in.router, in.session, testPassword)
	in.session = ""
	if code, out := in.do(t, http.MethodPost, "/api/encryption/codes", map[string]any{}); code != http.StatusConflict || out["code"] != "encryption-needs-password" {
		t.Fatalf("%d %v", code, out)
	}
}

func TestTheExportIsLockedWithThePasswordOfTheSignIn(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("c8", 32))
	file := exportOf(t, in)
	if !settingsLocked(file) {
		t.Fatalf("the export is open: %.60s", file)
	}
	plain, err := unlockSettings(file, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if exp := exported(t, plain); exp.Credentials == nil || exp.BackupKey == "" {
		t.Error("the locked file leaves the credentials or the backup key out")
	}
	for _, wrong := range []string{"", "not the password"} {
		if _, err := unlockSettings(file, wrong); err != errSettingsPassword {
			t.Errorf("%q: %v", wrong, err)
		}
	}
	if _, err := unlockSettings(file[:len(file)-80], testPassword); err == nil || err == errSettingsPassword {
		t.Errorf("a cut-off file: %v", err)
	}
}

func TestAnExportLockedWithTheSignInWantsAFreshOne(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("c9", 32))
	in.session = staleSession(t, in)
	if code, out := in.do(t, http.MethodGet, "/api/settings/export", nil); code != http.StatusForbidden || out["error"] != "signInAgain" {
		t.Fatalf("a sign-in from days ago got %d %v", code, out)
	}
}

func TestATypedPasswordWinsOverTheOneOfTheSignIn(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("d1", 32))
	file := exportUnder(t, in, "typed words")
	if _, err := unlockSettings(file, testPassword); err == nil {
		t.Error("the password of the sign-in opens a file sealed with a typed one")
	}
	if _, err := unlockSettings(file, "typed words"); err != nil {
		t.Error(err)
	}
}

func TestANodeLeavesTheKeyOutOfALockedExport(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("d2", 32))
	in.h.cfg.Mode = config.ModeNode
	plain, err := unlockSettings(exportOf(t, in), testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if exported(t, plain).BackupKey != "" {
		t.Fatal("a node hands out its key")
	}
}

// keepOldBackupPassword stores the password the way older versions did.
func keepOldBackupPassword(t *testing.T, svc *Service, password string) {
	t.Helper()
	sealed, err := secret.Encrypt(svc.cfg.AppKey, []byte(password))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(svc.oldBackupPasswordPath(), sealed, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTheOldBackupPasswordLocksUntilTheFirstSignIn(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("d3", 32))
	if err := in.svc.unlockExportsOf(ownerID); err != nil {
		t.Fatal(err)
	}
	keepOldBackupPassword(t, in.svc, "stored words")
	if _, err := unlockSettings(exportOf(t, in), "stored words"); err != nil {
		t.Fatal(err)
	}

	in.session = signInWith(t, in.router, testPassword)
	if _, err := os.Stat(in.svc.oldBackupPasswordPath()); !os.IsNotExist(err) {
		t.Errorf("the old password is still there: %v", err)
	}
	if _, err := unlockSettings(exportOf(t, in), testPassword); err != nil {
		t.Fatal(err)
	}
}

func TestAnOldBackupPasswordThatDoesNotOpenStopsTheExport(t *testing.T) {
	h, _ := newPortableHandler(t, appKeyA)
	keepOldBackupPassword(t, h.svc, "stored words")
	h.svc.cfg.AppKey = appKeyB
	w := httptest.NewRecorder()
	h.handleExportSettings(w, httptest.NewRequest(http.MethodGet, "/api/settings/export", nil))
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || out["ok"] != false {
		t.Fatalf("%s %v", w.Body, err)
	}
}

func TestWithTheSignInOffEveryoneIsTheOwner(t *testing.T) {
	in := boxInstance(t, strings.Repeat("d4", 32))
	if w := kitRequest(t, in.router, http.MethodPatch, "settings", in.session, map[string]any{"signIn": false}); w.Code != http.StatusOK {
		t.Fatalf("turn it off: %d %s", w.Code, w.Body)
	}
	in.session = ""
	if code, out := in.do(t, http.MethodGet, "/api/auth", nil); code != http.StatusOK || out["authed"] != true {
		t.Errorf("the page asks for a sign-in: %d %v", code, out)
	}
	if code, out := in.do(t, http.MethodGet, "/api/settings", nil); code != http.StatusOK || out["ok"] != true {
		t.Errorf("the settings: %d %v", code, out)
	}
	for path, body := range map[string]any{"/api/encryption/codes": nil, "/api/tokens": map[string]string{"label": "x"}} {
		if code, out := in.do(t, http.MethodPost, path, body); code != http.StatusForbidden || out["error"] != "signInAgain" {
			t.Errorf("%s: %d %v", path, code, out)
		}
	}
	if _, out := in.do(t, http.MethodGet, "/api/encryption", nil); out["encrypted"] != true {
		t.Errorf("the files lie open without the sign-in: %v", out)
	}
	if !in.h.everyoneIsOwner() || in.h.signInOpen() {
		t.Error("the instance does not know the two apart")
	}
}

// keyRoutes hand out a key or a stored sign-in.
var keyRoutes = []string{
	"GET /api/recovery-kit",
	"GET /api/backup-key",
	"GET /api/settings/export",
	"GET /api/flash/download",
	"GET /api/containers/web/appexports/abc123/download",
	"POST /api/items/flash/flash/export",
	"POST /api/items/config/config/export",
	"POST /api/items/config/config/export/preview",
	"PUT /api/group/members/m1/roles/keeper",
	"POST /api/group/deposits/releases/r1",
	"POST /api/group/phrase/show",
	"POST /api/fortress/phrase/show",
	"POST /api/nodes/n1/compose",
	"POST /api/nodes/n1/placement",
	"POST /api/nodes/n1/replace",
	"POST /api/emergency/try-again",
	"POST /api/emergency/sign-ins",
	"POST /api/emergency/attach",
	"POST /api/emergency/undo",
	"POST /api/emergency/adopt",
	"PUT /api/group/members/m1/roles/receiver",
	"PUT /api/group/members/m1/roles/fetcher",
	"POST /api/shared-repo/joins/m1/allow",
	"POST /api/offsite/group-receivers/m1/login",
	"POST /api/encryption/codes",
}

func (in *instance) doRoute(t *testing.T, route string) (int, map[string]any) {
	t.Helper()
	method, path, _ := strings.Cut(route, " ")
	var body any
	if method != http.MethodGet {
		body = map[string]any{}
	}
	if strings.Contains(path, "/releases/") {
		body = map[string]any{"decision": "allow"}
	}
	return in.do(t, method, path, body)
}

func signInOff(t *testing.T, in *instance) {
	t.Helper()
	if w := kitRequest(t, in.router, http.MethodPatch, "settings", in.session, map[string]any{"signIn": false}); w.Code != http.StatusOK {
		t.Fatalf("turn it off: %d %s", w.Code, w.Body)
	}
}

func TestWithTheSignInOffNobodyGetsAKeyWithoutThePassword(t *testing.T) {
	in := boxInstance(t, strings.Repeat("d5", 32))
	signInOff(t, in)
	session := in.session
	in.session = ""
	for _, route := range keyRoutes {
		if code, out := in.doRoute(t, route); code != http.StatusForbidden || out["error"] != "signInAgain" || out["code"] != "sign-in-off" {
			t.Errorf("%s: %d %v", route, code, out)
		}
	}
	if _, out := in.do(t, http.MethodGet, "/api/auth", nil); out["signInOff"] != true {
		t.Errorf("the page does not hear of it: %v", out)
	}

	r := httptest.NewRequest(http.MethodGet, "/api/settings/export", nil)
	r.Host = "localhost"
	r.Header.Set(settingsPasswordHeader, "typed by a stranger")
	w := httptest.NewRecorder()
	in.router.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden || codeIn(t, w) != "sign-in-off" {
		t.Errorf("an export under a typed password: %d %.80s", w.Code, w.Body)
	}

	in.session = session
	for _, route := range []string{"GET /api/backup-key", "POST /api/encryption/codes"} {
		if code, out := in.doRoute(t, route); code != http.StatusOK || out["ok"] != true {
			t.Errorf("%s for somebody who signed in: %d %v", route, code, out)
		}
	}
}

func TestWithTheSignInOffThePasswordMakesNewRecoveryCodes(t *testing.T) {
	in := boxInstance(t, strings.Repeat("d8", 32))
	signInOff(t, in)
	in.session = ""

	code, out := in.do(t, http.MethodPost, "/api/encryption/codes", map[string]string{"password": testPassword})
	made, _ := out["codes"].([]any)
	if code != http.StatusOK || len(made) == 0 {
		t.Fatalf("with the password: %d %v", code, out)
	}
	if got := in.h.cfg.Box.State().Codes; got != len(made) {
		t.Errorf("the box counts %d codes, %d were shown", got, len(made))
	}
}

func TestWithTheSignInOffWrongPasswordsMakeNoRecoveryCodesAndSlowDown(t *testing.T) {
	in := boxInstance(t, strings.Repeat("d9", 32))
	signInOff(t, in)
	in.session = ""

	guess := map[string]string{"password": "a wrong guess"}
	code, out := in.do(t, http.MethodPost, "/api/encryption/codes", guess)
	if code != http.StatusUnauthorized || out["error"] != "wrongPassword" {
		t.Fatalf("the first guess: %d %v", code, out)
	}
	for range 20 {
		if code, out = in.do(t, http.MethodPost, "/api/encryption/codes", guess); code == http.StatusTooManyRequests {
			break
		}
	}
	if wait, _ := out["retryAfter"].(float64); out["error"] != "throttled" || wait <= 0 {
		t.Errorf("after many guesses: %d %v", code, out)
	}
	if got := in.h.cfg.Box.State().Codes; got != 0 {
		t.Errorf("guessing made %d codes", got)
	}
}

func TestATypedPasswordStandsInForNoSignInWhileItIsOn(t *testing.T) {
	in := boxInstance(t, strings.Repeat("da", 32))
	in.session = ""
	if code, out := in.do(t, http.MethodPost, "/api/encryption/codes", map[string]string{"password": testPassword}); code == http.StatusOK || out["codes"] != nil {
		t.Errorf("a stranger with the password: %d %v", code, out)
	}
}

func TestWithTheSignInOffBackupsStillRunAndGo(t *testing.T) {
	in := boxInstance(t, strings.Repeat("d6", 32))
	signInOff(t, in)
	in.session = ""
	for _, route := range []string{
		"DELETE /api/files/sets/none/backups",
		"DELETE /api/zfs/datasets/none/backups",
		"DELETE /api/host-snapshots/plans/none",
		"POST /api/files/sets/none/backup",
	} {
		if code, out := in.doRoute(t, route); code == http.StatusForbidden || code == http.StatusUnauthorized {
			t.Errorf("%s: %d %v", route, code, out)
		}
	}
}

func TestWithoutAPasswordTheKeysStayInReach(t *testing.T) {
	in := boxInstance(t, strings.Repeat("d7", 32))
	removePasswordOn(t, in.router, in.session, testPassword)
	in.session = ""
	for _, route := range []string{
		"GET /api/recovery-kit",
		"GET /api/backup-key",
		"GET /api/settings/export",
		"POST /api/group/phrase/show",
		"POST /api/nodes/none/compose",
	} {
		if code, out := in.doRoute(t, route); code == http.StatusForbidden || code == http.StatusUnauthorized {
			t.Errorf("%s: %d %v", route, code, out)
		}
	}
	if _, out := in.do(t, http.MethodGet, "/api/auth", nil); out["signInOff"] != false {
		t.Errorf("the page hears of a switch nobody turned: %v", out)
	}
}
