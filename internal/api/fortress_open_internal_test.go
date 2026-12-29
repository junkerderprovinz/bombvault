package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/junkerderprovinz/parleyport/kit/fortress"
	"github.com/junkerderprovinz/parleyport/kit/relay"
	"github.com/junkerderprovinz/parleyport/kit/signin"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/secret"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

var openedShell = fstest.MapFS{
	"index.html": {Data: []byte(`<!doctype html><html><head><base href="/" /></head><body>shell</body></html>`)},
}

// servePages serves in's whole interface from openedShell, the way main does.
func servePages(in *instance) http.Handler {
	h := NewServer(config.Config{HTTPOnly: true}, openedShell, in.router, in.h.FortressTabs()).Handler()
	in.svc.ServePhonePages(h)
	return h
}

// openedRequest is a request as the kit hands it to the pages it opens: from
// far away, without a host, a cookie or anything the browser said about
// where it came from.
func openedRequest(method, target string) *http.Request {
	r := httptest.NewRequest(method, target, strings.NewReader("{}"))
	r.RemoteAddr, r.Host = "192.0.2.1:0", ""
	r.Header = http.Header{"Content-Type": {"application/json"}}
	return r
}

func throughFortress(in *instance, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	in.svc.serveOpened(w, r)
	return w
}

func codeOf(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var out struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out.Code
}

func TestBombVaultOffersItsPagesAndOpensTheOtherApps(t *testing.T) {
	in := fortressInstance(t)
	cfg := in.svc.fortressConfig(fortress.Config{}, nil)
	if cfg.UI == nil || cfg.UI.Handler == nil || !slices.Contains(cfg.Uses, fortress.OpenAction) {
		t.Fatalf("ui %+v, uses %v", cfg.UI, cfg.Uses)
	}
}

func TestAMemberOpensABombVaultWithoutAPassword(t *testing.T) {
	a := newInstance(t, "cellar", strings.Repeat("a1", 32))
	b := newInstance(t, "attic", strings.Repeat("b2", 32))
	pagesA := servePages(a)
	servePages(b)
	id := inOneFortress(t, a, b)
	removePasswordOn(t, b.router, b.session, testPassword)

	_, out := a.do(t, http.MethodPost, "/api/fortress/open/"+id, nil)
	tab, _ := out["path"].(string)
	if out["ok"] != true || !strings.HasPrefix(tab, fortress.OpenPath) {
		t.Fatalf("open = %v", out)
	}
	get := func(path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.AddCookie(sessionCookieFor(a.session))
		w := httptest.NewRecorder()
		pagesA.ServeHTTP(w, r)
		return w
	}
	if w := get(tab + "/"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `<base href="`+tab+`/" />`) {
		t.Fatalf("the opened shell = %d %s", w.Code, w.Body.String())
	}
	if w := get(tab + "/api/auth"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"enabled":false`) {
		t.Fatalf("the opened app's auth = %d %s", w.Code, w.Body.String())
	}
	if w := get(tab + "/api/tokens"); w.Code != http.StatusForbidden {
		t.Fatalf("the tokens of the opened app = %d %s", w.Code, w.Body.String())
	}
}

func TestADotSegmentReachesNoRoute(t *testing.T) {
	in := fortressInstance(t)
	pages := servePages(in)
	for _, c := range []struct{ method, path string }{
		{http.MethodDelete, "/api/tokens/1%2F..%2F..%2Fhealth"},
		{http.MethodGet, "/api/mcp/keys/1%2f..%2f..%2f..%2fhealth/activity"},
		{http.MethodGet, "/api/tokens/%2e%2e/activity"},
		{http.MethodGet, "/api/tokens/%2E/activity"},
	} {
		opened := throughFortress(in, openedRequest(c.method, c.path))
		if opened.Code != http.StatusBadRequest && codeOf(t, opened) != codeOpenedRefused {
			t.Errorf("%s %s through the fortress = %d %s", c.method, c.path, opened.Code, opened.Body.String())
		}
		r := httptest.NewRequest(c.method, c.path, strings.NewReader("{}"))
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(sessionCookieFor(in.session))
		w := httptest.NewRecorder()
		pages.ServeHTTP(w, r)
		if w.Code != http.StatusBadRequest || w.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(w.Body.String(), "dot segment") {
			t.Errorf("%s %s = %d %s", c.method, c.path, w.Code, w.Body.String())
		}
	}
	for _, p := range []string{"/settings/..old", "/settings/a..b", "/settings/.hidden"} {
		w := httptest.NewRecorder()
		pages.ServeHTTP(w, httptest.NewRequest(http.MethodGet, p, nil))
		if w.Code != http.StatusOK {
			t.Errorf("GET %s = %d %s", p, w.Code, w.Body.String())
		}
	}
}

func TestAnOpenedPageFindsTheWaysInAndTheKeysClosed(t *testing.T) {
	in := fortressInstance(t)
	servePages(in)
	for _, c := range []struct{ method, path string }{
		{http.MethodPut, signin.APIPrefix + "me/password"},
		{http.MethodPost, signin.APIPrefix + "reset-code"},
		{http.MethodPost, signin.APIPrefix + "reset"},
		{http.MethodPost, signin.APIPrefix + "me/totp"},
		{http.MethodPost, signin.APIPrefix + "me/passkeys/options"},
		{http.MethodDelete, signin.APIPrefix + "me/passkeys/abc"},
		{http.MethodPost, signin.APIPrefix + "methods/oidc"},
		{http.MethodDelete, signin.APIPrefix + "accounts/abc"},
		{http.MethodGet, signin.BrowserPrefix + "oidc/abc"},
		{http.MethodPut, "/api/address"},
		{http.MethodPost, "/api/encryption/codes"},
		{http.MethodGet, "/api/tokens"},
		{http.MethodPost, "/api/tokens/abc/rotate"},
		{http.MethodGet, "/api/mcp/keys"},
		{http.MethodPost, "/mcp"},
		{http.MethodGet, "/oauth/authorize"},
		{http.MethodPost, "/oauth/token"},
		{http.MethodGet, "/.well-known/oauth-authorization-server"},
		{http.MethodGet, "/api/v1/status"},
		{http.MethodGet, "/metrics"},
		{http.MethodGet, "/widget"},
		{http.MethodGet, "/api/widget/data"},
		{http.MethodPost, "/api/fortress/open/abc"},
		{http.MethodGet, "/fortress/open/abc/"},
		{http.MethodGet, "/api//tokens"},
		{http.MethodGet, "/api/health/../tokens"},
	} {
		w := throughFortress(in, openedRequest(c.method, c.path))
		if w.Code != http.StatusForbidden || codeOf(t, w) != codeOpenedRefused {
			t.Errorf("%s %s through the fortress = %d %s", c.method, c.path, w.Code, w.Body.String())
		}
	}
	for _, p := range []string{"/api/health", "/api/auth", signin.APIPrefix + "options", "/settings/pairing"} {
		if w := throughFortress(in, openedRequest(http.MethodGet, p)); w.Code != http.StatusOK {
			t.Errorf("GET %s through the fortress = %d %s", p, w.Code, w.Body.String())
		}
	}
}

func TestAnOpenedPageSavesNoFile(t *testing.T) {
	in := fortressInstance(t)
	in.svc.ServePhonePages(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="kit.zip"`)
		_, _ = w.Write([]byte("the recovery kit"))
	}))
	w := throughFortress(in, openedRequest(http.MethodGet, "/api/recovery-kit"))
	if w.Code != http.StatusForbidden || codeOf(t, w) != codeOpenedRefused || strings.Contains(w.Body.String(), "recovery kit") || w.Header().Get("Content-Disposition") != "" {
		t.Fatalf("a download through the fortress = %d %v %s", w.Code, w.Header(), w.Body.String())
	}
}

func TestAnOpenedPageMayBeFramedOnlyWhereItWasOpened(t *testing.T) {
	in := fortressInstance(t)
	pages := servePages(in)
	w := throughFortress(in, openedRequest(http.MethodGet, "/"))
	if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'self'") || w.Header().Get("X-Frame-Options") != "" {
		t.Fatalf("an opened page: %v", w.Header())
	}
	direct := httptest.NewRecorder()
	pages.ServeHTTP(direct, httptest.NewRequest(http.MethodGet, "/", nil))
	if csp := direct.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'none'") || direct.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("the page at its own address: %v", direct.Header())
	}
}

func TestAnOpenedPageTakesItsBaseFromThePrefix(t *testing.T) {
	in := fortressInstance(t)
	servePages(in)
	r := openedRequest(http.MethodGet, "/")
	r.Header.Set("X-Forwarded-Prefix", "/fortress/open/0123abcd/")
	if w := throughFortress(in, r); !strings.Contains(w.Body.String(), `<base href="/fortress/open/0123abcd/" />`) {
		t.Fatalf("the shell under the prefix: %s", w.Body.String())
	}
}

func TestAPhonesSessionOpensNoOtherApp(t *testing.T) {
	in := fortressInstance(t)
	if _, out := in.do(t, http.MethodPost, "/api/fortress/open/abc", nil); out["code"] != "noFortress" {
		t.Fatalf("outside a fortress = %v", out)
	}
	hash := mustSettings(t, in).AuthPasswordHash
	in.as(secret.NewPairedSessionToken(in.appKey, hash, "", wordsHolderID, time.Hour), func() {
		if code, out := in.do(t, http.MethodPost, "/api/fortress/open/abc", nil); code < 400 || out["path"] != nil {
			t.Fatalf("a phone's session = %d %v", code, out)
		}
	})
}

func TestWithoutALoginPasswordTheBrowserGetsASessionForTheTab(t *testing.T) {
	a := newInstance(t, "cellar", strings.Repeat("a1", 32))
	b := newInstance(t, "attic", strings.Repeat("b2", 32))
	pagesA := servePages(a)
	servePages(b)
	id := inOneFortress(t, a, b)
	removePasswordOn(t, a.router, a.session, testPassword)

	r := httptest.NewRequest(http.MethodPost, "/api/fortress/open/"+id, nil)
	r.Host = "localhost"
	w := httptest.NewRecorder()
	a.router.ServeHTTP(w, r)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	tab, _ := out["path"].(string)
	if out["ok"] != true || !strings.HasPrefix(tab, fortress.OpenPath) {
		t.Fatalf("open without a password = %d %v", w.Code, out)
	}
	var browser *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == sessionCookieNameHTTP {
			t.Fatalf("the answer signs the browser in: %v", c)
		}
		if c.Name == visitorCookieName && c.Value != "" && c.HttpOnly {
			browser = c
		}
	}
	if browser == nil {
		t.Fatal("the answer sets no visitor cookie for the browser")
	}
	get := func(cookie *http.Cookie) int {
		r := httptest.NewRequest(http.MethodGet, tab, nil)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		pagesA.ServeHTTP(w, r)
		return w.Code
	}
	if code := get(nil); code != http.StatusSeeOther {
		t.Fatalf("the tab in another browser = %d", code)
	}
	if code := get(browser); code != http.StatusOK {
		t.Fatalf("the tab in the browser that opened it = %d", code)
	}

	setPasswordOn(t, a.router, testPassword)
	if code := get(browser); code != http.StatusSeeOther {
		t.Fatalf("the tab once a password is set = %d", code)
	}
}

func mustSettings(t *testing.T, in *instance) store.Settings {
	t.Helper()
	s, err := in.st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAPhonesPageReachesNoTab(t *testing.T) {
	in, _ := joinedInstance(t)
	pages := servePages(in)
	r := httptest.NewRequest(http.MethodGet, "/fortress/open/0123/", nil)
	w := httptest.NewRecorder()
	pages.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), relayedKey{}, true)))
	if w.Code != http.StatusNotFound {
		t.Fatalf("a phone's page at a tab = %d %s", w.Code, w.Body.String())
	}
}

// joinedInstance is an instance in a fortress of its own, with the phrase.
func joinedInstance(t *testing.T) (*instance, string) {
	t.Helper()
	in := fortressInstance(t)
	words, _ := newPhrase(t)
	if _, out := in.do(t, http.MethodPost, "/api/fortress/join", map[string]any{"phrase": words}); out["ok"] != true {
		t.Fatalf("join = %v", out)
	}
	return in, words
}

func TestASandboxedPageReachesItsTabWhileTheAPIRefusesItsWrites(t *testing.T) {
	in, _ := joinedInstance(t)
	pages := servePages(in)
	sandboxed := func(r *http.Request) *http.Request {
		r.Header.Set("Origin", "null")
		r.Header.Set("Sec-Fetch-Site", "cross-site")
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(sessionCookieFor(in.session))
		return r
	}
	tab := httptest.NewRecorder()
	pages.ServeHTTP(tab, sandboxed(httptest.NewRequest(http.MethodPost, "/fortress/open/0123/api/settings", strings.NewReader("{}"))))
	if tab.Code != http.StatusGone || !strings.Contains(tab.Body.String(), `"closed"`) {
		t.Fatalf("a tab that is not open = %d %s", tab.Code, tab.Body.String())
	}
	write := httptest.NewRecorder()
	pages.ServeHTTP(write, sandboxed(httptest.NewRequest(http.MethodPut, "/api/fortress/permissions", strings.NewReader(`{"from":"bombvault","to":"knightloader","action":"ui.open","on":false}`))))
	if write.Code != http.StatusForbidden || !strings.Contains(write.Body.String(), "cross-site") {
		t.Fatalf("a cross-site write = %d %s", write.Code, write.Body.String())
	}
}

// inOneFortress puts a and b into one fortress over an in-process relay and
// waits until a can open b.
func inOneFortress(t *testing.T, a, b *instance) string {
	t.Helper()
	rs := httptest.NewServer(relay.New())
	t.Cleanup(rs.Close)
	for _, in := range []*instance{a, b} {
		if _, out := in.do(t, http.MethodPut, "/api/group/relay", map[string]any{"mode": "own", "url": rs.URL}); out["ok"] != true {
			t.Fatalf("set relay: %v", out)
		}
	}
	words, _ := newPhrase(t)
	for _, in := range []*instance{a, b} {
		in.svc.house.mu.Lock()
		in.svc.house.src = fortressSource{in.h}
		in.svc.house.mu.Unlock()
		if _, out := in.do(t, http.MethodPost, "/api/fortress/join", map[string]any{"phrase": words}); out["ok"] != true {
			t.Fatalf("join = %v", out)
		}
	}
	var id string
	// b's join asks the members from a fortress it closes before its own
	// reaches the relay, and a may still list that one, so b has to see a too.
	waitLong(t, "a to see that b opens", func() bool {
		if !slices.ContainsFunc(fortressMembers(t, b), func(m fortressMemberView) bool { return m.Online && m.Device == "cellar" }) {
			return false
		}
		for _, m := range fortressMembers(t, a) {
			if m.Opens && m.Online && m.Device == "attic" {
				id = m.ID
				return true
			}
		}
		return false
	})
	return id
}

func fortressMembers(t *testing.T, in *instance) []fortressMemberView {
	t.Helper()
	v, err := in.h.fortressViewNow()
	if err != nil {
		t.Fatal(err)
	}
	return v.Members
}

func TestAMemberOpensAnotherThroughTheFortress(t *testing.T) {
	a := newInstance(t, "cellar", strings.Repeat("a1", 32))
	b := newInstance(t, "attic", strings.Repeat("b2", 32))
	pagesA := servePages(a)
	servePages(b)
	id := inOneFortress(t, a, b)

	_, out := a.do(t, http.MethodPost, "/api/fortress/open/"+id, nil)
	tab, _ := out["path"].(string)
	if out["ok"] != true || !strings.HasPrefix(tab, fortress.OpenPath) {
		t.Fatalf("open = %v", out)
	}
	get := func(path string, signedIn bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		if signedIn {
			r.AddCookie(sessionCookieFor(a.session))
		}
		w := httptest.NewRecorder()
		pagesA.ServeHTTP(w, r)
		return w
	}
	if w := get(tab, false); w.Code != http.StatusSeeOther {
		t.Fatalf("the tab without the sign-in = %d", w.Code)
	}
	if w := get(tab, true); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "<iframe") {
		t.Fatalf("the tab = %d %s", w.Code, w.Body.String())
	}
	w := get(tab+"/", false)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `<base href="`+tab+`/" />`) {
		t.Fatalf("the opened shell = %d %s", w.Code, w.Body.String())
	}
	if csp := strings.Join(w.Header().Values("Content-Security-Policy"), " | "); !strings.Contains(csp, "sandbox") || strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("the opened shell's policies: %s", csp)
	}
	if w := get(tab+"/api/tokens", false); w.Code != http.StatusForbidden {
		t.Fatalf("the tokens of the opened app = %d %s", w.Code, w.Body.String())
	}

	_, st := a.do(t, http.MethodGet, "/api/fortress/members/"+id+"/status?lang=de", nil)
	wire, _ := json.Marshal(st)
	if st["ok"] != true || st["report"] == nil || !strings.Contains(string(wire), "über die Festung geöffnet") {
		t.Fatalf("the status of the opened app = %s", wire)
	}

	runs, err := b.st.ListRuns(10)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(runs, func(r store.Run) bool { return r.TargetID == store.FortressTargetID && r.Kind == runKindOpened })
	if i < 0 || !strings.HasPrefix(runs[i].Subject, "BombVault · cellar · ") || runs[i].Status != "success" {
		t.Fatalf("the activity log of the opened app: %+v", runs)
	}
}

// atAddress serves in at an address of its own and makes that its direct
// address, as a member on the network has one.
func atAddress(t *testing.T, in *instance) {
	t.Helper()
	srv := httptest.NewServer(in.router)
	t.Cleanup(srv.Close)
	if err := in.st.LearnGroupDirectURL(srv.URL); err != nil {
		t.Fatal(err)
	}
}

// atRefusingAddress announces an address of in that refuses every
// connection, as one does while its server restarts.
func atRefusingAddress(t *testing.T, in *instance) {
	t.Helper()
	srv := httptest.NewServer(in.router)
	srv.Close()
	if err := in.st.LearnGroupDirectURL(srv.URL); err != nil {
		t.Fatal(err)
	}
}

func TestAMemberOpensAnotherWhileItReconnects(t *testing.T) {
	for _, tc := range []struct {
		name     string
		ownGroup bool
		refusing bool
	}{{"alone", false, false}, {"beside its own group", true, false}, {"at an address that refuses", false, true}} {
		t.Run(tc.name, func(t *testing.T) {
			a := newInstance(t, "cellar", strings.Repeat("a1", 32))
			b := newInstance(t, "attic", strings.Repeat("b2", 32))
			for _, in := range []*instance{a, b} {
				servePages(in)
				if tc.refusing {
					atRefusingAddress(t, in)
				} else {
					atAddress(t, in)
				}
				if tc.ownGroup {
					if _, out := in.do(t, http.MethodPost, "/api/group/phrase", nil); out["ok"] != true {
						t.Fatalf("new phrase = %v", out)
					}
				}
			}
			id := inOneFortress(t, a, b)

			// b's join leaves the relay the same way between the fortress
			// that asks the members and its own.
			b.svc.closeFortress()
			back := make(chan error, 1)
			go func() {
				time.Sleep(500 * time.Millisecond)
				back <- b.svc.openFortress()
			}()
			_, out := a.do(t, http.MethodPost, "/api/fortress/open/"+id, nil)
			if err := <-back; err != nil {
				t.Fatal(err)
			}
			if tab, _ := out["path"].(string); out["ok"] != true || !strings.HasPrefix(tab, fortress.OpenPath) {
				t.Fatalf("open while b reconnects = %v", out)
			}
		})
	}
}

func TestADirectCallWhileTheFortressClosesFindsNoGroup(t *testing.T) {
	a := newInstance(t, "cellar", strings.Repeat("a1", 32))
	b := newInstance(t, "attic", strings.Repeat("b2", 32))
	for _, in := range []*instance{a, b} {
		servePages(in)
		atAddress(t, in)
		if _, out := in.do(t, http.MethodPost, "/api/group/phrase", nil); out["ok"] != true {
			t.Fatalf("new phrase = %v", out)
		}
	}
	inOneFortress(t, a, b)

	// closeFortress lets go of the fortress first, then the pairing stops
	// following it. A caller gives up on a group that refuses it and waits
	// out one that is not open.
	b.svc.house.mu.Lock()
	f := b.svc.house.f
	b.svc.house.f = nil
	b.svc.house.mu.Unlock()
	t.Cleanup(func() {
		b.svc.house.mu.Lock()
		b.svc.house.f = f
		b.svc.house.mu.Unlock()
	})
	if code, _ := b.do(t, http.MethodPost, "/api/group/call", map[string]any{}); code != http.StatusNotFound {
		t.Fatalf("direct call while the pairing still follows = %d, want %d", code, http.StatusNotFound)
	}
	b.svc.pairing().Follow(nil, "")
	if code, _ := b.do(t, http.MethodPost, "/api/group/call", map[string]any{}); code != http.StatusNotFound {
		t.Fatalf("direct call once the pairing let go = %d, want %d", code, http.StatusNotFound)
	}
}
