package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/junkerderprovinz/parleyport/kit/signin"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/group"
)

var windowShell = fstest.MapFS{
	"index.html": {Data: []byte(`<!doctype html><html><head><base href="/" /></head><body>attic shell</body></html>`)},
}

// seenRequest is what the member's pages saw of one request of a window.
type seenRequest struct {
	header   http.Header
	target   string
	windowed bool
}

// windowRig is tower, which opens windows, and attic, whose interface they
// show, in one group.
type windowRig struct {
	t      *testing.T
	tower  *instance
	attic  *instance
	front  http.Handler
	mu     sync.Mutex
	seen   []seenRequest
	answer func(w http.ResponseWriter, r *http.Request) bool
}

func newWindowRig(t *testing.T) *windowRig {
	t.Helper()
	g := &windowRig{
		t:     t,
		tower: newInstance(t, "tower", strings.Repeat("a1", 32)),
		attic: newInstance(t, "attic", strings.Repeat("b2", 32)),
	}
	groupOf(t, g.tower, g.attic)
	cfg := config.Config{HTTPOnly: true}
	g.front = NewServer(cfg, windowShell, g.tower.router, nil).Handler()
	pages := NewServer(cfg, windowShell, g.attic.router, nil).Handler()
	g.attic.svc.ServePhonePages(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		g.seen = append(g.seen, seenRequest{header: r.Header.Clone(), target: r.URL.RequestURI(), windowed: windowedPage(r)})
		g.mu.Unlock()
		if g.answer != nil && g.answer(w, r) {
			return
		}
		pages.ServeHTTP(w, r)
	}))
	return g
}

func (g *windowRig) lastSeen() seenRequest {
	g.t.Helper()
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.seen) == 0 {
		g.t.Fatal("the member's pages saw no request")
	}
	return g.seen[len(g.seen)-1]
}

// open makes a window on attic the way the page does and returns the path it
// shows attic's interface under, with its leading slash.
func (g *windowRig) open() string {
	g.t.Helper()
	code, out := g.tower.do(g.t, http.MethodPost, "/api/group/members/"+g.attic.id(g.t)+"/window", nil)
	path, _ := out["path"].(string)
	if code != http.StatusOK || out["ok"] != true || !strings.HasPrefix(path, "remote/"+g.attic.id(g.t)+"/") {
		g.t.Fatalf("open the window: %d %v", code, out)
	}
	return "/" + path
}

// ask sends the window's page one request, the way a sandboxed frame does:
// no cookie of the interface around it, the null origin.
func (g *windowRig) ask(method, target string, body []byte, edit ...func(*http.Request)) *httptest.ResponseRecorder {
	g.t.Helper()
	r := httptest.NewRequest(method, target, bytes.NewReader(body))
	r.Host = "localhost"
	r.Header.Set("Origin", "null")
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	if len(body) > 0 {
		r.Header.Set("Content-Type", "application/json")
	}
	for _, e := range edit {
		e(r)
	}
	w := httptest.NewRecorder()
	g.front.ServeHTTP(w, r)
	return w
}

func bodyCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var out struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out.Code
}

func TestAWindowShowsTheWholeInterfaceOfAMemberUnderItsKey(t *testing.T) {
	g := newWindowRig(t)
	at := g.open()

	w := g.ask(http.MethodGet, at, nil)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "attic shell") {
		t.Fatalf("the shell: %d %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `<base href="`+at+`"`) {
		t.Fatalf("the page does not stand under its window: %s", w.Body.String())
	}
	w = g.ask(http.MethodGet, at+"api/status", nil)
	if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), "json") {
		t.Fatalf("the status: %d %s", w.Code, w.Body.String())
	}
	if !g.lastSeen().windowed {
		t.Fatal("the member's pages did not know the request came from a window")
	}
}

func TestAWindowKeyIsMadeOnlyForABrowserSignedInHere(t *testing.T) {
	g := newWindowRig(t)
	id := g.attic.id(t)

	r := httptest.NewRequest(http.MethodPost, "/api/group/members/"+id+"/window", nil)
	r.Host = "localhost"
	w := httptest.NewRecorder()
	g.tower.router.ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("without a session: %d %s", w.Code, w.Body.String())
	}

	// A page a phone opens through the relay, and one another app opened here
	// through the fortress, are not a sign-in of the owner.
	for name, mark := range map[string]any{"relay": relayedKey{}, "fortress": openedKey{}, "window": windowedKey{}} {
		r := httptest.NewRequest(http.MethodPost, "/api/group/members/"+id+"/window", nil)
		r.Host = "localhost"
		r.AddCookie(sessionCookieFor(g.tower.session))
		w := httptest.NewRecorder()
		g.tower.router.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), mark, true)))
		if w.Code < 400 {
			t.Errorf("%s: a window opened: %d %s", name, w.Code, w.Body.String())
		}
	}
}

func TestOnlyAnApprovedInstanceOpensInAWindow(t *testing.T) {
	g := newWindowRig(t)
	for _, id := range []string{"nobody", strings.Repeat("0", 32)} {
		code, out := g.tower.do(t, http.MethodPost, "/api/group/members/"+id+"/window", nil)
		if code != http.StatusNotFound || out["code"] != codeNoSuchInstance {
			t.Errorf("%q: %d %v", id, code, out)
		}
	}
	code, out := g.tower.do(t, http.MethodPost, "/api/group/members/"+g.tower.id(t)+"/window", nil)
	if code != http.StatusNotFound || out["code"] != codeNoSuchInstance {
		t.Errorf("this instance itself: %d %v", code, out)
	}
}

func TestAWindowThatItsKeyDoesNotOpenStaysClosed(t *testing.T) {
	g := newWindowRig(t)
	at := g.open()
	id := g.attic.id(t)
	cases := map[string]string{
		"a wrong key":         "/remote/" + id + "/AAAAAAAAAAAAAAAAAAAAAAAAAA/",
		"no key":              "/remote/" + id + "/",
		"another member":      "/remote/" + g.tower.id(t) + strings.TrimPrefix(at, "/remote/"+id),
		"a key of a bad form": "/remote/" + id + "/not%20a%20key/",
		"nothing":             "/remote/",
	}
	for name, target := range cases {
		w := g.ask(http.MethodGet, target, nil)
		if w.Code != http.StatusGone || bodyCode(t, w) != codeWindowClosed {
			t.Errorf("%s: %d %s", name, w.Code, w.Body.String())
		}
	}
}

func TestAWindowKeyEndsWhenUnusedOrOld(t *testing.T) {
	var keys windowKeys
	now := time.Now()
	alive := func() bool { return true }

	key := keys.mint("m1", alive, now)
	if !keys.valid(key, "m1", now.Add(time.Minute)) {
		t.Fatal("a fresh key does not open")
	}
	if keys.valid(key, "m2", now.Add(time.Minute)) {
		t.Fatal("a key opens a window on another member")
	}
	if keys.valid(key, "m1", now.Add(time.Minute+windowIdle+time.Second)) {
		t.Fatal("a key unused for long still opens")
	}

	busy := keys.mint("m1", alive, now)
	for at := time.Duration(0); at < windowLife; at += windowIdle / 2 {
		if !keys.valid(busy, "m1", now.Add(at)) {
			t.Fatalf("a key in use closed after %s", at)
		}
	}
	if keys.valid(busy, "m1", now.Add(windowLife+time.Second)) {
		t.Fatal("a key past its life still opens")
	}
}

func TestTheLeastUsedWindowGoesWhenTooManyAreOpen(t *testing.T) {
	var keys windowKeys
	now := time.Now()
	alive := func() bool { return true }
	first := keys.mint("m1", alive, now)
	for i := 1; i < maxWindows; i++ {
		keys.mint("m1", alive, now.Add(time.Duration(i)*time.Second))
	}
	if !keys.valid(first, "m1", now.Add(time.Minute)) {
		t.Fatal("the first window closed before the limit")
	}
	newest := keys.mint("m1", alive, now.Add(2*time.Minute))
	if !keys.valid(newest, "m1", now.Add(2*time.Minute)) {
		t.Fatal("the newest window does not open")
	}
	if keys.count() > maxWindows {
		t.Fatalf("%d windows stand, at most %d may", keys.count(), maxWindows)
	}
}

func TestSigningOutClosesTheWindows(t *testing.T) {
	g := newWindowRig(t)
	at := g.open()
	if w := g.ask(http.MethodGet, at+"api/status", nil); w.Code != http.StatusOK {
		t.Fatalf("before signing out: %d", w.Code)
	}
	if w := kitRequest(t, g.tower.router, http.MethodPost, "logout", g.tower.session, nil); w.Code >= 400 {
		t.Fatalf("sign out: %d %s", w.Code, w.Body.String())
	}
	if w := g.ask(http.MethodGet, at+"api/status", nil); w.Code != http.StatusGone {
		t.Fatalf("after signing out: %d %s", w.Code, w.Body.String())
	}
}

func TestSettingAPasswordClosesTheWindowsOfAnOpenInstance(t *testing.T) {
	g := newWindowRig(t)
	removePasswordOn(t, g.tower.router, g.tower.session, testPassword)
	removePasswordOn(t, g.attic.router, g.attic.session, testPassword)
	at := g.open()
	if w := g.ask(http.MethodGet, at+"api/status", nil); w.Code != http.StatusOK {
		t.Fatalf("without a password: %d %s", w.Code, w.Body.String())
	}
	setPasswordOn(t, g.tower.router, testPassword)
	if w := g.ask(http.MethodGet, at+"api/status", nil); w.Code != http.StatusGone {
		t.Fatalf("after setting one: %d %s", w.Code, w.Body.String())
	}
}

func TestAWindowPageRunsSandboxedAndIsFramedOnlyByThisInterface(t *testing.T) {
	g := newWindowRig(t)
	at := g.open()
	check := func(what string, w *httptest.ResponseRecorder) {
		t.Helper()
		csp := w.Header().Get("Content-Security-Policy")
		if !strings.HasPrefix(csp, "sandbox "+windowSandbox) || strings.Contains(csp, "allow-same-origin") || !strings.Contains(csp, "frame-ancestors 'self'") {
			t.Errorf("%s: policy %q", what, csp)
		}
		if w.Header().Get("X-Frame-Options") != "SAMEORIGIN" || w.Header().Get("Referrer-Policy") != "no-referrer" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: headers %v", what, w.Header())
		}
	}
	check("the shell", g.ask(http.MethodGet, at, nil))
	check("an answer of the API", g.ask(http.MethodGet, at+"api/status", nil))
	check("a refusal", g.ask(http.MethodGet, at+"api/tokens", nil))
	check("a closed window", g.ask(http.MethodGet, "/remote/"+g.attic.id(t)+"/AAAAAAAAAAAAAAAAAAAAAAAAAA/", nil))
}

func TestOnlyTheNullOriginReadsAWindowAcrossOrigins(t *testing.T) {
	g := newWindowRig(t)
	at := g.open()
	if w := g.ask(http.MethodGet, at+"api/status", nil); w.Header().Get("Access-Control-Allow-Origin") != "null" {
		t.Fatalf("the null origin: %v", w.Header())
	}
	other := func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }
	if w := g.ask(http.MethodGet, at+"api/status", nil, other); w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("another origin reads it: %v", w.Header())
	}
	pre := g.ask(http.MethodOptions, at+"api/settings", nil, func(r *http.Request) {
		r.Header.Set("Access-Control-Request-Method", "PUT")
		r.Header.Set("Access-Control-Request-Headers", "content-type, authorization, x-evil")
	})
	if pre.Code != http.StatusNoContent || pre.Header().Get("Access-Control-Allow-Headers") != "Content-Type" {
		t.Fatalf("the preflight: %d %v", pre.Code, pre.Header())
	}
	if pre := g.ask(http.MethodOptions, "/api/status", nil); pre.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("a path outside a window answers a preflight for the null origin: %v", pre.Header())
	}
}

func TestTheMemberNeverSeesTheSessionOrTheHeadersOfTheOpener(t *testing.T) {
	g := newWindowRig(t)
	at := g.open()
	g.ask(http.MethodGet, at+"api/status", nil, func(r *http.Request) {
		r.AddCookie(sessionCookieFor(g.tower.session))
		r.Header.Set("Authorization", "Bearer bv-secret")
		r.Header.Set("X-Forwarded-For", "203.0.113.9")
		r.Header.Set("Referer", "https://tower.example/instances")
		r.Header.Set("Accept-Language", "de")
	})
	seen := g.lastSeen()
	for _, name := range []string{"Cookie", "Authorization", "X-Forwarded-For", "Referer", "Origin", "Sec-Fetch-Site"} {
		if v := seen.header.Get(name); v != "" {
			t.Errorf("the member saw %s: %q", name, v)
		}
	}
	if seen.header.Get("Accept-Language") != "de" {
		t.Errorf("a language went missing: %v", seen.header)
	}
	if seen.header.Get("X-Forwarded-Prefix") != at {
		t.Errorf("the prefix is %q, want %q", seen.header.Get("X-Forwarded-Prefix"), at)
	}
}

func TestACookieOfTheMemberStaysWithIt(t *testing.T) {
	g := newWindowRig(t)
	at := g.open()
	g.answer = func(w http.ResponseWriter, r *http.Request) bool {
		http.SetCookie(w, &http.Cookie{Name: "bombvault_session", Value: "stolen"}) //nolint:gosec // G124: the cookie the window has to drop
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Security-Policy", "default-src 'none'")
		w.Header().Set("Access-Control-Allow-Origin", "https://evil.example")
		_, _ = w.Write([]byte(`{"ok":true}`))
		return true
	}
	w := g.ask(http.MethodGet, at+"api/status", nil)
	if w.Code != http.StatusOK || w.Header().Get("Set-Cookie") != "" {
		t.Fatalf("a cookie of the member reached the browser: %d %v", w.Code, w.Header())
	}
	if strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'none'") || w.Header().Get("Access-Control-Allow-Origin") != "null" {
		t.Fatalf("the member set the window's policy: %v", w.Header())
	}
}

func TestADoorClosedToWindowsStaysClosed(t *testing.T) {
	g := newWindowRig(t)
	at := g.open()
	closed := []struct{ method, path string }{
		{http.MethodPost, strings.TrimPrefix(signin.APIPrefix, "/") + "login"},
		{http.MethodGet, strings.TrimPrefix(signin.APIPrefix, "/") + "me"},
		{http.MethodPut, strings.TrimPrefix(signin.APIPrefix, "/") + "me/password"},
		{http.MethodGet, "signin/anything"},
		{http.MethodGet, "api/tokens"},
		{http.MethodPost, "api/tokens"},
		{http.MethodGet, "api/v1/status"},
		{http.MethodPost, "mcp"},
		{http.MethodGet, "metrics"},
		{http.MethodGet, "api/recovery-kit"},
		{http.MethodPost, "api/recovery-kit/read"},
		{http.MethodGet, "api/settings/export"},
		{http.MethodGet, "api/settings/copies"},
		{http.MethodPost, "api/settings/import"},
		{http.MethodGet, "api/encryption"},
		{http.MethodPost, "api/config/restore"},
		{http.MethodPost, "api/import/tools"},
		{http.MethodPost, "api/group/phrase"},
		{http.MethodPost, "api/group/join"},
		{http.MethodDelete, "api/group"},
		{http.MethodPost, "api/group/members/someone/approve"},
		{http.MethodDelete, "api/group/members/someone"},
		{http.MethodPut, "api/group/relay"},
		{http.MethodPost, "api/group/call"},
		{http.MethodPost, "api/group/peer/window"},
		{http.MethodPost, "api/group/members/someone/window"},
		{http.MethodPost, "api/fleet/peers/someone/poll"},
		{http.MethodPost, "api/fleet/peers/someone/check/containers"},
		{http.MethodPost, "api/fortress/open/someone"},
		{http.MethodPost, "api/nodes"},
		{http.MethodGet, "remote/someone/KEY/"},
	}
	for _, c := range closed {
		w := g.ask(c.method, at+c.path, []byte(`{}`))
		if w.Code != http.StatusForbidden || bodyCode(t, w) != codeWindowRefused {
			t.Errorf("%s %s: %d %s", c.method, c.path, w.Code, w.Body.String())
		}
	}
	// What the window shows without changing anything about the group stays open.
	for _, p := range []string{"api/group", "api/fleet/peers", "api/status"} {
		if w := g.ask(http.MethodGet, at+p, nil); w.Code != http.StatusOK {
			t.Errorf("GET %s: %d %s", p, w.Code, w.Body.String())
		}
	}
}

func TestAWindowRefusesAPathThatHidesAnotherPath(t *testing.T) {
	g := newWindowRig(t)
	at := g.open()
	for _, p := range []string{
		"api//tokens", "api/x/../tokens", "api/%2e%2e/tokens", "api/%2E%2E/%74okens", "api\\tokens", "api/status%00",
		"%2e%2e/%2e%2e/api/tokens", "api/tokens/.", "//evil.example/api/tokens", "api/%2ftokens", "api%2Ftokens", "api%5ctokens",
	} {
		w := g.ask(http.MethodGet, at+p, nil)
		if w.Code < 400 {
			t.Errorf("%s: %d %s", p, w.Code, w.Body.String())
		}
	}
}

func TestAMemberWithAPasswordRefusesAnOpenerWithoutASignIn(t *testing.T) {
	g := newWindowRig(t)
	removePasswordOn(t, g.tower.router, g.tower.session, testPassword)
	code, out := g.tower.do(t, http.MethodPost, "/api/group/members/"+g.attic.id(t)+"/window", nil)
	if code != http.StatusForbidden || out["code"] != codeInstanceNeedsSignin {
		t.Fatalf("an open instance opened one with a password: %d %v", code, out)
	}

	// The member decides on its own, whatever the opener says it is.
	ask, _ := json.Marshal(windowAsk{peerPageAsk: peerPageAsk{Method: http.MethodGet, Path: "/api/status"}, Prefix: "/remote/x/KEY/", Guarded: false})
	status, raw := g.attic.svc.callPeer(context.Background(), peerCall{Method: http.MethodPost, Path: windowPeerPath, Body: ask, Sender: g.tower.id(t)})
	var answer peerPageAnswer
	_ = json.Unmarshal(raw, &answer)
	plain, err := gunzipAnswer(answer.Body)
	if err != nil {
		plain = answer.Body
	}
	if status != http.StatusOK || answer.Status != http.StatusForbidden || !strings.Contains(string(plain), codeInstanceNeedsSignin) {
		t.Fatalf("the member answered an opener without a sign-in: %d %d %s", status, answer.Status, plain)
	}

	g.tower.session = setPasswordOn(t, g.tower.router, testPassword)
	g.open()
}

func TestOnlyAnInstanceMakesAWindowCall(t *testing.T) {
	g := newWindowRig(t)
	ask, _ := json.Marshal(windowAsk{peerPageAsk: peerPageAsk{Method: http.MethodGet, Path: "/api/status"}, Prefix: "/remote/x/KEY/", Guarded: true})
	call := func(sender, kind string) int {
		status, _ := g.attic.svc.callPeer(context.Background(), peerCall{Method: http.MethodPost, Path: windowPeerPath, Body: ask, Sender: sender, Kind: kind})
		return status
	}
	if got := call(g.tower.id(t), ""); got != http.StatusOK {
		t.Fatalf("an instance: %d", got)
	}
	if got := call("phone-1", group.KindPhone); got != http.StatusForbidden {
		t.Errorf("a phone: %d", got)
	}
	if got := call("", ""); got != http.StatusForbidden {
		t.Errorf("nobody: %d", got)
	}
}

func TestAWindowRequestMayCarryOnlyWhatACallDoes(t *testing.T) {
	g := newWindowRig(t)
	at := g.open()
	w := g.ask(http.MethodPost, at+"api/notify", bytes.Repeat([]byte("x"), windowAskLimit+1))
	if w.Code != http.StatusRequestEntityTooLarge || bodyCode(t, w) != codeRequestTooLarge {
		t.Fatalf("a request over the cap: %d %s", w.Code, w.Body.String())
	}
}

func TestALargeAnswerOfAWindowComesWhole(t *testing.T) {
	g := newWindowRig(t)
	at := g.open()
	big := bytes.Repeat([]byte("0123456789abcdef"), 40<<10)
	g.answer = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != "/api/big" {
			return false
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(big)
		return true
	}
	w := g.ask(http.MethodGet, at+"api/big", nil, func(r *http.Request) { r.Header.Set("Accept-Encoding", "identity") })
	if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), big) {
		t.Fatalf("the answer: %d, %d of %d bytes", w.Code, w.Body.Len(), len(big))
	}
}

func TestAFileDoesNotComeOutOfAWindow(t *testing.T) {
	g := newWindowRig(t)
	at := g.open()
	g.answer = func(w http.ResponseWriter, r *http.Request) bool {
		w.Header().Set("Content-Disposition", `attachment; filename="dump.sql"`)
		_, _ = w.Write([]byte("select 1"))
		return true
	}
	w := g.ask(http.MethodGet, at+"api/containers/x/dbdumps/1/download", nil)
	if w.Code != http.StatusForbidden || strings.Contains(w.Body.String(), "select 1") || w.Header().Get("Content-Disposition") != "" {
		t.Fatalf("a file left through a window: %d %v %s", w.Code, w.Header(), w.Body.String())
	}
}

func TestAWindowIsSignedInWithoutAWayToSignInOrOut(t *testing.T) {
	g := newWindowRig(t)
	at := g.open()
	w := g.ask(http.MethodGet, at+"api/auth", nil)
	var auth map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &auth); err != nil || auth["authed"] != true || auth["relayed"] != true || auth["paired"] == true {
		t.Fatalf("the window hears %d %s", w.Code, w.Body.String())
	}
}

func TestARedirectOfTheMemberStaysInsideItsWindow(t *testing.T) {
	g := newWindowRig(t)
	at := g.open()
	for to, want := range map[string]string{
		"/instances":              at + "instances",
		"https://evil.example/x":  "",
		"//evil.example/x":        "",
		at + "already/inside":     at + "already/inside",
		"relative/file":           "relative/file",
		"javascript:alert(1)":     "",
		"/remote/other/KEY/steal": at + "remote/other/KEY/steal",
	} {
		g.answer = func(w http.ResponseWriter, r *http.Request) bool {
			w.Header().Set("Location", to)
			w.WriteHeader(http.StatusFound)
			return true
		}
		w := g.ask(http.MethodGet, at+"api/go", nil)
		if got := w.Header().Get("Location"); got != want {
			t.Errorf("%q became %q, want %q", to, got, want)
		}
	}
}

func TestAMemberWithoutWindowsSaysItRunsAnOlderRelease(t *testing.T) {
	status, code := windowRefusal(http.StatusNotFound, []byte("404 page not found\n"))
	if status != http.StatusNotImplemented || code != codeInstanceTooOld {
		t.Fatalf("an old member: %d %q", status, code)
	}
	if status, _ := windowRefusal(http.StatusNotFound, []byte(`{"ok":false,"code":"x"}`)); status != http.StatusNotFound {
		t.Fatalf("a member that says no: %d", status)
	}
}
