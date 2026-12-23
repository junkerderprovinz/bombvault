package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/parleyport/kit/relay"

	"github.com/junkerderprovinz/bombvault/internal/group"
)

// A person signed in here opens the whole interface of another instance of the
// group in a window. The browser asks this instance under /remote/<id>/<key>/
// and each request goes on to that member as one sealed call, which runs it
// through the member's own pages. The page runs sandboxed in an origin of its
// own and gets in only by the key in its path, which a signed-in browser asked
// for, so the member's page never acts with this interface's session.

const (
	windowPrefix = "/remote/"
	// windowSandbox is what a window's page may do. Without allow-same-origin
	// it reaches nothing of this interface: not its session, its other windows
	// or the page around it.
	windowSandbox = "allow-scripts allow-forms allow-downloads allow-popups"
	// windowIdle and windowLife are how long a window's key lives unused and
	// at most, and maxWindows how many keys stand at once.
	windowIdle = 30 * time.Minute
	windowLife = 12 * time.Hour
	maxWindows = 64
	// windowTimeout bounds one request of a window, which may be a slow one.
	windowTimeout = time.Minute
	// windowPerMember is how many requests of the windows go to one member at
	// once, so a page that asks for everything leaves the group its room.
	windowPerMember = 6
)

const (
	codeWindowClosed        = "window-closed"
	codeNoSuchInstance      = "no-such-instance"
	codeInstanceAway        = "instance-away"
	codeInstanceSilent      = "instance-silent"
	codeInstanceWaiting     = "instance-waiting"
	codeInstanceTooOld      = "instance-too-old"
	codeInstanceNeedsSignin = "instance-needs-signin"
	codeRequestTooLarge     = "request-too-large"
	codeBadWindowRequest    = "bad-window-request"
)

// windowHeadersIn are the request headers that reach the member. Cookies and
// credentials stay here: the member never sees this instance's session.
var windowHeadersIn = []string{
	"Accept", "Accept-Language", "Cache-Control", "Content-Type",
	"If-Match", "If-None-Match", "If-Modified-Since", "If-Unmodified-Since",
	"Pragma", "X-Requested-With",
}

// windowHeadersOut are the answer headers that reach the browser. A cookie the
// member sets stays with it, and so does its own security policy.
var windowHeadersOut = []string{"Content-Type", "Content-Encoding", "Cache-Control", "Location"}

var (
	windowIDPattern  = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	windowKeyPattern = regexp.MustCompile(`^[A-Z2-7]{26}$`)
)

// windowKeys are the keys the windows go by and the requests under way to each
// member.
type windowKeys struct {
	mu   sync.Mutex
	all  map[string]*windowEntry
	busy map[string]chan struct{}
}

// windowEntry is what a key opens: the member it shows, what keeps it open,
// and when it was made and last used.
type windowEntry struct {
	member     string
	lasts      func() bool
	made, used time.Time
}

func (e *windowEntry) stale(now time.Time) bool {
	return now.Sub(e.used) > windowIdle || now.Sub(e.made) > windowLife
}

// mint makes the key of a new window on member, which stays open while lasts
// reports true and the window is in use. The least used one goes once there
// are as many as may be.
func (k *windowKeys) mint(member string, lasts func() bool, now time.Time) string {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.all == nil {
		k.all = map[string]*windowEntry{}
	}
	for key, e := range k.all {
		if e.stale(now) {
			delete(k.all, key)
		}
	}
	for len(k.all) >= maxWindows {
		least := ""
		for key, e := range k.all {
			if least == "" || e.used.Before(k.all[least].used) {
				least = key
			}
		}
		delete(k.all, least)
	}
	key := rand.Text()
	k.all[key] = &windowEntry{member: member, lasts: lasts, made: now, used: now}
	return key
}

// valid reports whether key opens a window on member, and counts it as used.
func (k *windowKeys) valid(key, member string, now time.Time) bool {
	k.mu.Lock()
	e := k.all[key]
	if e != nil && e.stale(now) {
		delete(k.all, key)
		e = nil
	}
	if e == nil || e.member != member {
		k.mu.Unlock()
		return false
	}
	e.used = now
	k.mu.Unlock()
	// Asked outside the lock, since the sign-in may read its store for it.
	if !e.lasts() {
		k.close(key)
		return false
	}
	return true
}

func (k *windowKeys) close(key string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.all, key)
}

func (k *windowKeys) count() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.all)
}

// slot waits until one more request may go to member, and returns what frees
// it again. It fails once ctx ends first.
func (k *windowKeys) slot(ctx context.Context, member string) (func(), bool) {
	k.mu.Lock()
	if k.busy == nil {
		k.busy = map[string]chan struct{}{}
	}
	ch := k.busy[member]
	if ch == nil {
		ch = make(chan struct{}, windowPerMember)
		k.busy[member] = ch
	}
	k.mu.Unlock()
	select {
	case ch <- struct{}{}:
		return func() { <-ch }, true
	case <-ctx.Done():
		return nil, false
	}
}

// windowFailure is why a window could not be opened or a request of it not
// answered.
type windowFailure struct {
	status int
	code   string
	msg    string
}

func (f *windowFailure) write(w http.ResponseWriter) {
	writeJSON(w, f.status, map[string]any{"ok": false, "code": f.code, "error": f.msg})
}

func closedWindow() *windowFailure {
	return &windowFailure{http.StatusGone, codeWindowClosed, "this window is closed, open the instance again"}
}

// windowBase is the path the browser sees member id's interface under.
func windowBase(r *http.Request, id, key string) string {
	return forwardedPrefix(r) + strings.TrimPrefix(windowPrefix, "/") + id + "/" + key + "/"
}

// windowMember reports why id is no instance to open in a window: only an
// approved instance of the group, not a phone, reachable now, opens.
func (s *Service) windowMember(id string) *windowFailure {
	for _, m := range s.pairing().Members() {
		if m.ID == id && m.Kind == "" {
			return nil
		}
	}
	return &windowFailure{http.StatusNotFound, codeNoSuchInstance, "no instance of the group goes by that name, or it is not reachable right now"}
}

// windowLasts is what keeps a window r opens open: the sign-in session r
// carries, or, where nobody needs to sign in, that this stays so.
func (h *Handler) windowLasts(r *http.Request) (func() bool, bool) {
	if h.everyoneIsOwner() {
		return h.everyoneIsOwner, true
	}
	v, ok := visitor(r)
	if !ok || v.Session() == "" {
		return nil, false
	}
	session := v.Session()
	return func() bool { return h.auth.Alive(context.Background(), session) }, true
}

// handleWindowOpen makes a window on member {id} for the browser signed in
// here and answers the path it shows the member's interface under. The member
// is asked for its sign-in state first, so an instance that cannot be opened says why
// here rather than in the window.
// POST /api/group/members/{id}/window
func (h *Handler) handleWindowOpen(w http.ResponseWriter, r *http.Request) {
	if openedPage(r) || relayedPage(r) || windowedPage(r) {
		refuseWindowOpening(w)
		return
	}
	if !h.requireSignIn(w, r, "opening another instance") {
		return
	}
	lasts, ok := h.windowLasts(r)
	if !ok {
		refuseWindowOpening(w)
		return
	}
	id := r.PathValue("id")
	if fail := h.svc.windowMember(id); fail != nil {
		fail.write(w)
		return
	}
	key := h.windows.mint(id, lasts, time.Now())
	probe := windowAsk{
		peerPageAsk: peerPageAsk{Method: http.MethodGet, Path: "/api/auth", Header: map[string]string{"Accept": "application/json"}},
		Prefix:      windowBase(r, id, key),
		Guarded:     !h.everyoneIsOwner(),
	}
	answer, fail := h.askWindow(r.Context(), id, probe)
	if fail == nil && answer.Status != http.StatusOK {
		fail = windowProbeFailure(answer, id)
	}
	if fail != nil {
		h.windows.close(key)
		fail.write(w)
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"path": strings.TrimPrefix(windowBase(r, id, key), forwardedPrefix(r))}))
}

// refuseWindowOpening answers a request that is no sign-in of the owner, such
// as a phone's page, with the code that tells the page to sign in at this
// instance's own address.
func refuseWindowOpening(w http.ResponseWriter) {
	writeJSON(w, http.StatusForbidden, map[string]any{
		"ok":    false,
		"error": "sign in at this instance's own web interface to open another instance",
		"code":  codeOwnLoginNeeded,
	})
}

// windowProbeFailure is why the member's answer to the first request of a
// window is not the sign-in state it should be.
func windowProbeFailure(answer peerPageAnswer, id string) *windowFailure {
	body := answer.Body
	if answer.Header["Content-Encoding"] == "gzip" {
		body, _ = gunzipAnswer(body)
	}
	var refusal struct {
		Code string `json:"code"`
	}
	if json.Unmarshal(body, &refusal) == nil && refusal.Code == codeInstanceNeedsSignin {
		return windowRefused(http.StatusForbidden, refusal.Code, id, body)
	}
	return &windowFailure{http.StatusBadGateway, codeInstanceSilent, "that instance did not show its interface"}
}

// windowFront hands the paths of the windows to serveWindow, which checks the
// key in the path itself, in front of the gates that expect a session and a
// same-site request.
func (h *Handler) windowFront(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == strings.TrimSuffix(windowPrefix, "/") || strings.HasPrefix(r.URL.Path, windowPrefix) {
			h.serveWindow(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// splitWindowPath takes an escaped path under /remote/ apart into the member,
// the key and what the window asks for.
func splitWindowPath(escaped string) (id, key, rest string, ok bool) {
	id, rest, _ = strings.Cut(strings.TrimPrefix(escaped, windowPrefix), "/")
	key, rest, inside := strings.Cut(rest, "/")
	return id, key, rest, inside && windowIDPattern.MatchString(id) && windowKeyPattern.MatchString(key)
}

// serveWindow passes one request of a window on to the member it shows, once
// the key in its path opens a window on that member.
func (h *Handler) serveWindow(w http.ResponseWriter, r *http.Request) {
	// A window shows no other window.
	if windowedPage(r) {
		refuseWindowed(w, codeWindowRefused, "this is not done from another instance, open BombVault on its own address for it")
		return
	}
	hd := w.Header()
	// Only this interface frames a window, and the page inside runs in an
	// origin of its own, also when it is opened on its own.
	hd.Set("Content-Security-Policy", "sandbox "+windowSandbox+"; frame-ancestors 'self'")
	hd.Set("X-Frame-Options", "SAMEORIGIN")
	hd.Set("Referrer-Policy", "no-referrer")
	hd.Set("X-Content-Type-Options", "nosniff")
	if r.Header.Get("Origin") == "null" {
		hd.Set("Access-Control-Allow-Origin", "null")
	}
	hd.Add("Vary", "Origin")

	id, key, rest, ok := splitWindowPath(r.URL.EscapedPath())
	if !ok || !h.windows.valid(key, id, time.Now()) {
		closedWindow().write(w)
		return
	}
	if r.Method == http.MethodOptions {
		windowPreflight(w, r)
		return
	}
	if fail := h.svc.windowMember(id); fail != nil {
		fail.write(w)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, windowAskLimit+1))
	if err != nil || len(body) > windowAskLimit {
		(&windowFailure{http.StatusRequestEntityTooLarge, codeRequestTooLarge, "this is more than one request to another instance may carry"}).write(w)
		return
	}
	target := "/" + rest
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	if _, ok := windowTarget(target); !ok {
		(&windowFailure{http.StatusBadRequest, codeBadWindowRequest, "the request of the window does not read"}).write(w)
		return
	}
	header := map[string]string{}
	for _, name := range windowHeadersIn {
		if v := r.Header.Get(name); v != "" {
			header[name] = v
		}
	}
	prefix := windowBase(r, id, key)
	answer, fail := h.askWindow(r.Context(), id, windowAsk{
		peerPageAsk: peerPageAsk{Method: r.Method, Path: target, Header: header, Body: body},
		Prefix:      prefix,
		Guarded:     !h.everyoneIsOwner(),
	})
	if fail != nil {
		fail.write(w)
		return
	}
	for _, name := range windowHeadersOut {
		if v := answer.Header[name]; v != "" {
			hd.Set(name, v)
		}
	}
	// The member packs what it sends, which a browser takes as it is.
	if hd.Get("Content-Encoding") == "gzip" && !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		unpacked, err := gunzipAnswer(answer.Body)
		if err != nil {
			(&windowFailure{http.StatusBadGateway, codeInstanceSilent, "that instance sent an answer this one cannot read"}).write(w)
			return
		}
		answer.Body = unpacked
		hd.Del("Content-Encoding")
	}
	if loc := hd.Get("Location"); loc != "" {
		if inside, ok := windowLocation(loc, prefix); ok {
			hd.Set("Location", inside)
		} else {
			hd.Del("Location")
		}
	}
	w.WriteHeader(answer.Status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(answer.Body)
	}
}

func gunzipAnswer(packed []byte) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil, err
	}
	defer zr.Close() //nolint:errcheck // reading from memory
	return io.ReadAll(io.LimitReader(zr, pageLimit))
}

// windowLocation keeps an address the member sends the browser to inside its
// window, or reports false for one that leads anywhere else.
func windowLocation(loc, prefix string) (string, bool) {
	u, err := url.Parse(loc)
	if err != nil || u.Scheme != "" || u.Host != "" || strings.HasPrefix(loc, "//") || strings.Contains(loc, `\`) {
		return "", false
	}
	if strings.HasPrefix(loc, "/") && !strings.HasPrefix(loc, prefix) {
		return prefix + strings.TrimPrefix(loc, "/"), true
	}
	return loc, true
}

// windowPreflight answers the browser's question before a window's page sends
// a change: the methods and headers that reach the member, nothing else.
func windowPreflight(w http.ResponseWriter, r *http.Request) {
	var allowed []string
	for _, name := range strings.Split(r.Header.Get("Access-Control-Request-Headers"), ",") {
		name = http.CanonicalHeaderKey(strings.TrimSpace(name))
		if slices.Contains(windowHeadersIn, name) {
			allowed = append(allowed, name)
		}
	}
	h := w.Header()
	h.Set("Access-Control-Allow-Methods", "GET, HEAD, POST, PUT, PATCH, DELETE")
	if len(allowed) > 0 {
		h.Set("Access-Control-Allow-Headers", strings.Join(allowed, ", "))
	}
	h.Set("Access-Control-Max-Age", "600")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

// askWindow sends one request of a window to member id and returns its whole
// answer, or why there is none.
func (h *Handler) askWindow(ctx context.Context, id string, ask windowAsk) (peerPageAnswer, *windowFailure) {
	release, ok := h.windows.slot(ctx, id)
	if !ok {
		return peerPageAnswer{}, &windowFailure{http.StatusServiceUnavailable, codeInstanceSilent, "that instance did not answer"}
	}
	defer release()
	ctx, cancel := context.WithTimeout(ctx, windowTimeout)
	defer cancel()
	answer, fail := h.svc.callWindow(ctx, id, ask)
	if fail != nil {
		return peerPageAnswer{}, fail
	}
	for len(answer.Body) < answer.Size {
		next, fail := h.svc.callWindow(ctx, id, windowAsk{peerPageAsk: peerPageAsk{Part: answer.Part, Offset: len(answer.Body)}})
		if fail != nil {
			return peerPageAnswer{}, fail
		}
		if len(next.Body) == 0 {
			return peerPageAnswer{}, &windowFailure{http.StatusBadGateway, codeInstanceSilent, "that instance sent an answer this one cannot read"}
		}
		answer.Body = append(answer.Body, next.Body...)
	}
	return answer, nil
}

// callWindow is one call to member id's window route.
func (s *Service) callWindow(ctx context.Context, id string, ask windowAsk) (peerPageAnswer, *windowFailure) {
	raw, err := json.Marshal(ask)
	if err != nil {
		return peerPageAnswer{}, &windowFailure{http.StatusBadRequest, codeRequestTooLarge, "the request could not be read"}
	}
	status, out, err := s.pairing().Call(ctx, id, http.MethodPost, windowPeerPath, raw)
	if err != nil {
		return peerPageAnswer{}, windowUnanswered(id, err)
	}
	if status != http.StatusOK {
		status, code := windowRefusal(status, out)
		return peerPageAnswer{}, windowRefused(status, code, id, out)
	}
	var answer peerPageAnswer
	if json.Unmarshal(out, &answer) != nil || !answer.OK || answer.Status == 0 && ask.Part == "" {
		return peerPageAnswer{}, &windowFailure{http.StatusBadGateway, codeInstanceSilent, "that instance sent an answer this one cannot read"}
	}
	return answer, nil
}

// windowUnanswered is the failure of a call that got no answer. Whatever the
// member or a relay says about it stays in this instance's log.
func windowUnanswered(id string, err error) *windowFailure {
	var untrusted *relay.UntrustedAnswer
	switch {
	case errors.As(err, &untrusted) && untrusted.Status == http.StatusForbidden && strings.Contains(string(untrusted.Body), `"memberPending"`):
		return &windowFailure{http.StatusForbidden, codeInstanceWaiting, "that instance has not approved this one yet"}
	case errors.Is(err, group.ErrNotMember):
		return &windowFailure{http.StatusBadGateway, codeInstanceAway, errMemberGone.Error()}
	}
	log.Printf("group: a window call to member %q: %v", id, err) //nolint:gosec // G706: a member id, %q on a log line
	return &windowFailure{http.StatusBadGateway, codeInstanceSilent, errMemberSilent.Error()}
}

// windowRefusal reads a refusal of the member's window route. A member without
// the route answers like any address its group does not know, with no code: it
// runs a release from before windows.
func windowRefusal(status int, body []byte) (int, string) {
	var out struct {
		Code string `json:"code"`
	}
	if json.Unmarshal(body, &out) != nil && status == http.StatusNotFound {
		return http.StatusNotImplemented, codeInstanceTooOld
	}
	return status, out.Code
}

func windowRefused(status int, code, id string, body []byte) *windowFailure {
	switch code {
	case codeInstanceTooOld:
		return &windowFailure{status, code, "that instance runs a release that opens in no window"}
	case codeInstanceNeedsSignin:
		return &windowFailure{status, code, "that instance has a password, so it opens only on an instance with a sign-in of its own"}
	}
	log.Printf("group: member %q refused a window call with HTTP %d %q: %.200q", id, status, code, body) //nolint:gosec // G706: a member id, %q on a log line
	return &windowFailure{http.StatusBadGateway, codeInstanceSilent, errMemberRefused.Error()}
}
