package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/junkerderprovinz/parleyport/kit/signin"

	"github.com/junkerderprovinz/bombvault/internal/group"
)

// The member's side of a window: each request of another instance's window
// runs through this instance's own pages, with no session but the approval the
// instance holds in the group, and with the doors of closedToWindow shut.

const (
	windowPeerPath = "/api/group/peer/window"
	// windowAskLimit is the most a request of a window may carry, which leaves
	// room in a call for its head once the body is encoded.
	windowAskLimit = 512 << 10
	// windowFarAway is where every request of a window comes from here, an
	// address nothing takes for its own machine or network.
	windowFarAway = "192.0.2.1:0"

	codeNotFromInstance = "not-from-instance"
	codeWindowRefused   = "window-refused"
)

type (
	windowedKey      struct{}
	windowGuardedKey struct{}
)

// windowedPage reports whether r is a request of a window another instance
// opened here.
func windowedPage(r *http.Request) bool {
	on, _ := r.Context().Value(windowedKey{}).(bool)
	return on
}

// windowGuarded reports whether the instance that opened the window asks for a
// sign-in of its own.
func windowGuarded(r *http.Request) bool {
	on, _ := r.Context().Value(windowGuardedKey{}).(bool)
	return on
}

// windowAsk is one request of a window as it travels to the member, or a
// request for the next part of an answer too large for one call. Prefix is the
// path the browser sees the member's interface under, and Guarded whether the
// opener needs a sign-in.
type windowAsk struct {
	peerPageAsk
	Prefix  string `json:"prefix,omitempty"`
	Guarded bool   `json:"guarded,omitempty"`
}

// windowClosed are the doors a window finds closed whatever the method: the
// sign-in, what hands out keys or settings, pages that gate themselves on a
// token, and anything about the group's own calls. A trailing slash closes
// what lies below the path, any other entry the path itself and what lies
// below.
var windowClosed = []string{
	signin.APIPrefix,
	"/api/recovery-kit", "/api/settings/export", "/api/settings/copies", "/api/settings/import", "/api/encryption",
	"/api/config/restore", "/api/import",
	"/api/group/peer", strings.TrimSuffix(windowPrefix, "/"),
}

// windowClosedToChanges are what a window may look at but not change: the
// group, the fortress and the other instances this one acts on.
var windowClosedToChanges = []string{
	"/api/group", "/api/fleet", "/api/fortress", "/api/nodes", "/api/node", "/api/shared-repo", "/api/shared-repos",
}

// closedToWindow reports whether a request of a window goes through a closed
// door.
func closedToWindow(method, p string) bool {
	p = path.Clean("/" + p)
	if closedToOpened(method, p) || behind(p, windowClosed) {
		return true
	}
	return method != http.MethodGet && method != http.MethodHead && behind(p, windowClosedToChanges)
}

func refuseWindowed(w http.ResponseWriter, code, msg string) {
	writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "code": code, "error": msg})
}

// serveWindowed lets a request of a window through to the routes behind it.
// The member shows no sign-in to it and trusts the instance that opened it,
// where that instance has a sign-in of its own.
func (h *Handler) serveWindowed(w http.ResponseWriter, r *http.Request, next http.Handler) {
	if !windowGuarded(r) && !h.everyoneIsOwner() {
		refuseWindowed(w, codeInstanceNeedsSignin, "this instance has a password, so it opens only on an instance with a sign-in of its own")
		return
	}
	if closedToWindow(r.Method, r.URL.Path) {
		refuseWindowed(w, codeWindowRefused, "this is not done from another instance, open BombVault on its own address for it")
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead && !crossOriginGuard(w, r) {
		return
	}
	next.ServeHTTP(w, r)
}

// windowTarget checks the path and query a window asks for: one leading slash,
// no scheme, host or backslash, and nothing a route could read as another
// place, such as dots, doubled slashes or an encoded slash.
func windowTarget(t string) (*url.URL, bool) {
	if !strings.HasPrefix(t, "/") || strings.HasPrefix(t, "//") || strings.Contains(t, `\`) {
		return nil, false
	}
	for i := range len(t) {
		if t[i] < 0x20 || t[i] == 0x7f {
			return nil, false
		}
	}
	lower := strings.ToLower(t)
	if strings.Contains(lower, "%2f") || strings.Contains(lower, "%5c") {
		return nil, false
	}
	u, err := url.ParseRequestURI(t)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil {
		return nil, false
	}
	p := u.Path
	if p != "/" {
		p = strings.TrimSuffix(p, "/")
	}
	for i := range len(u.Path) {
		if u.Path[i] < 0x20 || u.Path[i] == 0x7f {
			return nil, false
		}
	}
	return u, path.Clean(p) == p
}

// windowPrefixOK reports whether p is a clean path ending in a slash, which
// the page names as its base.
func windowPrefixOK(p string) bool {
	return p != "/" && prefixPattern.MatchString(p) && path.Clean(p)+"/" == p
}

// windowRequest turns a window's request into one for this instance's
// handler, marked as a window's so authGate holds it to what a window may.
func windowRequest(ctx context.Context, ask windowAsk) (*http.Request, error) {
	method := strings.ToUpper(ask.Method)
	u, ok := windowTarget(ask.Path)
	if !pageMethods[method] || !ok || !windowPrefixOK(ask.Prefix) {
		return nil, errWindowAsk
	}
	// The live stream never ends, and a call has to. The window asks again
	// for what runs now instead.
	if u.Path == "/api/progress" {
		q := u.Query()
		q.Set("snapshot", "1")
		u.RawQuery = q.Encode()
	}
	ctx = context.WithValue(context.WithValue(ctx, windowedKey{}, true), windowGuardedKey{}, ask.Guarded)
	req, err := http.NewRequestWithContext(ctx, method, u.RequestURI(), bytes.NewReader(ask.Body))
	if err != nil {
		return nil, errWindowAsk
	}
	req.RemoteAddr = windowFarAway
	for _, name := range windowHeadersIn {
		for k, v := range ask.Header {
			if strings.EqualFold(k, name) {
				req.Header.Set(name, v)
			}
		}
	}
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("X-Forwarded-Prefix", ask.Prefix)
	return req, nil
}

var errWindowAsk = errors.New("the request of the window does not read")

// handlePeerWindow answers one request of a window another instance of the
// group opened on this one.
// POST /api/group/peer/window
func (s *Service) handlePeerWindow(w http.ResponseWriter, r *http.Request) {
	sender, ok := group.SenderOf(r.Context())
	if !ok || sender.ID == "" || sender.Kind != "" {
		refuseWindowed(w, codeNotFromInstance, "only an approved instance opens this interface")
		return
	}
	var ask windowAsk
	if json.NewDecoder(io.LimitReader(r.Body, pageAskLimit)).Decode(&ask) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": errWindowAsk.Error()})
		return
	}
	if ask.Part != "" {
		s.writePagePart(w, sender.ID, ask.peerPageAsk)
		return
	}
	pages := s.pages.Load()
	if pages == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "no pages here"})
		return
	}
	req, err := windowRequest(r.Context(), ask)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	rec := &pageRecorder{header: http.Header{}}
	(*pages).ServeHTTP(rec, req)
	s.writePageAnswer(w, sender.ID, rec.answer())
}
