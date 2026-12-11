package diskimage

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// maxRemoteRead caps one read over the wire.
var maxRemoteRead = 16 << 20

// remoteIdle is how long a session no request touches lives on, so a run
// that died does not keep its snapshots for good.
var remoteIdle = 15 * time.Minute

// wireLayout carries a Layout with the raw table regions JSON leaves out.
type wireLayout struct {
	Layout
	Head []byte `json:"head"`
	Tail []byte `json:"tail"`
}

func toWire(l Layout) wireLayout    { return wireLayout{Layout: l, Head: l.Head, Tail: l.Tail} }
func (w wireLayout) layout() Layout { l := w.Layout; l.Head, l.Tail = w.Head, w.Tail; return l }

// ErrNotAllowed is the answer to a client the server does not lend its disks.
var ErrNotAllowed = errors.New("only an administrator of this computer can read its disks")

// Serve answers Remote on ln until ctx ends, reading disks through src. It
// is how a program with the rights to read disks lends them to one without.
// When src is a TargetOpener, its disks can be restored onto as well. A
// connection admit refuses gets ErrNotAllowed for every request; a nil
// admit lets every connection in.
func Serve(ctx context.Context, ln net.Listener, src Source, admit func(net.Conn) error) error {
	s := &server{src: src, sessions: map[string]*remoteSession{}, targets: map[string]*remoteTargetSession{}, idle: remoteIdle, maxRead: maxRemoteRead}
	srv := &http.Server{Handler: s.routes(), ReadHeaderTimeout: 10 * time.Second}
	if admit != nil {
		srv.ConnContext = func(ctx context.Context, c net.Conn) context.Context {
			return context.WithValue(ctx, admissionKey{}, &admission{conn: c, admit: admit})
		}
		srv.Handler = refuse(srv.Handler)
	}
	stop := make(chan struct{})
	go func() {
		t := time.NewTicker(min(time.Minute, s.idle/2))
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				_ = srv.Close()
				return
			case <-stop:
				return
			case <-t.C:
				s.reap(time.Now())
			}
		}
	}()
	err := srv.Serve(ln)
	close(stop)
	s.closeAll()
	if ctx.Err() != nil && errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

type admissionKey struct{}

// admission judges a connection once, at its first request: a pipe tells
// who the client is only after the server has read from it.
type admission struct {
	once  sync.Once
	conn  net.Conn
	admit func(net.Conn) error
	err   error
}

func (a *admission) check() error {
	a.once.Do(func() { a.err = a.admit(a.conn) })
	return a.err
}

// refuse answers a connection admit refused before h sees the request.
func refuse(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a, _ := r.Context().Value(admissionKey{}).(*admission); a == nil || a.check() != nil {
			http.Error(w, ErrNotAllowed.Error(), http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	})
}

type server struct {
	src      Source
	idle     time.Duration
	maxRead  int
	mu       sync.Mutex
	sessions map[string]*remoteSession
	targets  map[string]*remoteTargetSession
}

type remoteSession struct {
	disks []Disk
	last  time.Time
}

type remoteTargetSession struct {
	t    Target
	last time.Time
	// unlock gives back a partition the client locked and has not
	// unlocked yet.
	unlock func() error
}

// close gives back a partition still locked and closes the target.
func (ts *remoteTargetSession) close() error {
	var err error
	if ts.unlock != nil {
		err = ts.unlock()
	}
	return errors.Join(err, ts.t.Close())
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /disks", func(w http.ResponseWriter, r *http.Request) {
		ids, err := s.src.List(r.Context())
		reply(w, ids, err)
	})
	mux.HandleFunc("POST /describe", func(w http.ResponseWriter, r *http.Request) {
		d, ok := s.src.(interface {
			Describe(context.Context, Identity) (Layout, error)
		})
		if !ok {
			http.Error(w, "this source can't describe a disk", http.StatusNotImplemented)
			return
		}
		var id Identity
		if err := json.NewDecoder(r.Body).Decode(&id); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		l, err := d.Describe(r.Context(), id)
		reply(w, toWire(l), err)
	})
	mux.HandleFunc("POST /sessions", func(w http.ResponseWriter, r *http.Request) {
		var ids []Identity
		if err := json.NewDecoder(r.Body).Decode(&ids); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		disks, err := s.src.Open(r.Context(), ids)
		if err != nil {
			reply(w, nil, err)
			return
		}
		id := newSessionID()
		s.mu.Lock()
		s.sessions[id] = &remoteSession{disks: disks, last: time.Now()}
		s.mu.Unlock()
		out := struct {
			ID      string       `json:"id"`
			Layouts []wireLayout `json:"layouts"`
		}{ID: id}
		for _, d := range disks {
			out.Layouts = append(out.Layouts, toWire(d.Layout()))
		}
		reply(w, out, nil)
	})
	mux.HandleFunc("GET /sessions/{id}/{n}/used", func(w http.ResponseWriter, r *http.Request) {
		d, ok := s.disk(w, r)
		if !ok {
			return
		}
		used, err := d.Used(r.Context())
		reply(w, used, err)
	})
	mux.HandleFunc("GET /sessions/{id}/{n}/data", func(w http.ResponseWriter, r *http.Request) {
		d, ok := s.disk(w, r)
		if !ok {
			return
		}
		off, err1 := strconv.ParseInt(r.URL.Query().Get("off"), 10, 64)
		n, err2 := strconv.Atoi(r.URL.Query().Get("len"))
		if err1 != nil || err2 != nil || off < 0 || n < 0 || n > s.maxRead {
			http.Error(w, "bad range", http.StatusBadRequest)
			return
		}
		buf := make([]byte, n)
		got, err := d.ReadAt(buf, off)
		if err != nil && !errors.Is(err, io.EOF) {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(got))
		_, _ = w.Write(buf[:got])
	})
	s.targetRoutes(mux)
	mux.HandleFunc("DELETE /sessions/{id}", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		sess := s.sessions[r.PathValue("id")]
		delete(s.sessions, r.PathValue("id"))
		s.mu.Unlock()
		if sess == nil {
			http.Error(w, "no such session", http.StatusNotFound)
			return
		}
		reply(w, nil, closeDisks(sess.disks))
	})
	return mux
}

func (s *server) disk(w http.ResponseWriter, r *http.Request) (Disk, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.sessions[r.PathValue("id")]
	n, err := strconv.Atoi(r.PathValue("n"))
	if sess == nil || err != nil || n < 0 || n >= len(sess.disks) {
		http.Error(w, "no such disk in this session", http.StatusNotFound)
		return nil, false
	}
	sess.last = time.Now()
	return sess.disks[n], true
}

// reap closes the sessions no request has touched for s.idle.
func (s *server) reap(now time.Time) {
	s.mu.Lock()
	var idle []*remoteSession
	for id, sess := range s.sessions {
		if now.Sub(sess.last) > s.idle {
			idle = append(idle, sess)
			delete(s.sessions, id)
		}
	}
	var idleTargets []*remoteTargetSession
	for id, ts := range s.targets {
		if now.Sub(ts.last) > s.idle {
			idleTargets = append(idleTargets, ts)
			delete(s.targets, id)
		}
	}
	s.mu.Unlock()
	for _, sess := range idle {
		_ = closeDisks(sess.disks)
	}
	for _, ts := range idleTargets {
		_ = ts.close()
	}
}

func (s *server) closeAll() {
	s.mu.Lock()
	all, targets := s.sessions, s.targets
	s.sessions, s.targets = map[string]*remoteSession{}, map[string]*remoteTargetSession{}
	s.mu.Unlock()
	for _, sess := range all {
		_ = closeDisks(sess.disks)
	}
	for _, ts := range targets {
		_ = ts.close()
	}
}

func closeDisks(disks []Disk) error {
	var errs []error
	for _, d := range disks {
		errs = append(errs, d.Close())
	}
	return errors.Join(errs...)
}

func newSessionID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func reply(w http.ResponseWriter, v any, err error) {
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// Remote is a Source that reads disks through a Serve that dial reaches.
func Remote(dial func(ctx context.Context) (net.Conn, error)) Source {
	return &remote{maxRead: maxRemoteRead, http: &http.Client{Transport: &http.Transport{
		DialContext:     func(ctx context.Context, _, _ string) (net.Conn, error) { return dial(ctx) },
		MaxIdleConns:    8,
		IdleConnTimeout: time.Minute,
	}}}
}

type remote struct {
	http    *http.Client
	maxRead int
}

func (c *remote) call(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	resp, err := c.send(ctx, method, path, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close() //nolint:errcheck // read to the end below
	if out == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// send makes one request and returns the response when it says OK.
func (c *remote) send(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, "http://disks"+path, body) //nolint:gosec // G704: every connection goes through dial, the host is a placeholder
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req) //nolint:gosec // G704: as above
	if err != nil {
		return nil, fmt.Errorf("can't reach the disk reader: %w", err)
	}
	if resp.StatusCode == http.StatusForbidden {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		return nil, ErrNotAllowed
	}
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		return nil, errors.New(string(bytes.TrimSpace(msg)))
	}
	return resp, nil
}

func (c *remote) List(ctx context.Context) ([]Identity, error) {
	var ids []Identity
	return ids, c.call(ctx, http.MethodGet, "/disks", nil, &ids)
}

// Describe reads a disk's layout without freezing it.
func (c *remote) Describe(ctx context.Context, id Identity) (Layout, error) {
	var w wireLayout
	if err := c.call(ctx, http.MethodPost, "/describe", id, &w); err != nil {
		return Layout{}, err
	}
	return w.layout(), nil
}

func (c *remote) Open(ctx context.Context, ids []Identity) ([]Disk, error) {
	var out struct {
		ID      string       `json:"id"`
		Layouts []wireLayout `json:"layouts"`
	}
	if err := c.call(ctx, http.MethodPost, "/sessions", ids, &out); err != nil {
		return nil, err
	}
	sess := &remoteRef{c: c, id: out.ID, open: len(out.Layouts)}
	disks := make([]Disk, len(out.Layouts))
	for i, l := range out.Layouts {
		disks[i] = &remoteDisk{sess: sess, n: i, layout: l.layout()}
	}
	return disks, nil
}

// remoteRef ends the session on the server when its last disk closes.
type remoteRef struct {
	c    *remote
	id   string
	mu   sync.Mutex
	open int
}

func (r *remoteRef) release() error {
	r.mu.Lock()
	r.open--
	last := r.open == 0
	r.mu.Unlock()
	if !last {
		return nil
	}
	return r.c.call(context.Background(), http.MethodDelete, "/sessions/"+r.id, nil, nil)
}

type remoteDisk struct {
	sess   *remoteRef
	n      int
	layout Layout
	once   sync.Once
	err    error
}

func (d *remoteDisk) path(what string) string {
	return fmt.Sprintf("/sessions/%s/%d/%s", d.sess.id, d.n, what)
}

func (d *remoteDisk) Layout() Layout { return d.layout }

func (d *remoteDisk) Used(ctx context.Context) ([]Range, error) {
	var used []Range
	return used, d.sess.c.call(ctx, http.MethodGet, d.path("used"), nil, &used)
}

func (d *remoteDisk) ReadAt(p []byte, off int64) (int, error) {
	done := 0
	for done < len(p) {
		n := min(len(p)-done, d.sess.c.maxRead)
		url := fmt.Sprintf("http://disks%s?off=%d&len=%d", d.path("data"), off+int64(done), n)
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil) //nolint:gosec // G704: as in call
		if err != nil {
			return done, err
		}
		resp, err := d.sess.c.http.Do(req) //nolint:gosec // G704: as in call
		if err != nil {
			return done, fmt.Errorf("can't reach the disk reader: %w", err)
		}
		if resp.StatusCode != http.StatusOK {
			msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
			return done, errors.New(string(bytes.TrimSpace(msg)))
		}
		got, err := io.ReadFull(resp.Body, p[done:done+n])
		_ = resp.Body.Close()
		done += got
		if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
			return done, io.EOF
		}
		if err != nil {
			return done, err
		}
	}
	return done, nil
}

func (d *remoteDisk) Close() error {
	d.once.Do(func() { d.err = d.sess.release() })
	return d.err
}
