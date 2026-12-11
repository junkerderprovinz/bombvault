package diskimage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

// growAnswer carries the outcome of GrowFileSystem over the wire, where the
// sentinel errors would otherwise turn into plain text.
type growAnswer struct {
	Why   string `json:"why,omitempty"`
	Error string `json:"error,omitempty"`
}

// lockAnswer says whether the server's target took the partition from its
// system. A target that can't is told apart from one that failed to.
type lockAnswer struct {
	Locked bool `json:"locked"`
}

func (s *server) targetRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /targets", func(w http.ResponseWriter, r *http.Request) {
		o, ok := s.src.(TargetOpener)
		if !ok {
			http.Error(w, "this source can't write to a disk", http.StatusNotImplemented)
			return
		}
		var id Identity
		if err := json.NewDecoder(r.Body).Decode(&id); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		t, err := o.OpenTarget(r.Context(), id)
		if err != nil {
			reply(w, nil, err)
			return
		}
		key := newSessionID()
		s.mu.Lock()
		s.targets[key] = &remoteTargetSession{t: t, last: time.Now()}
		s.mu.Unlock()
		reply(w, struct {
			ID       string   `json:"id"`
			Identity Identity `json:"identity"`
		}{key, t.Identity()}, nil)
	})
	mux.HandleFunc("PUT /targets/{id}/data", func(w http.ResponseWriter, r *http.Request) {
		t, ok := s.target(w, r)
		if !ok {
			return
		}
		off, err := strconv.ParseInt(r.URL.Query().Get("off"), 10, 64)
		if err != nil || off < 0 || r.ContentLength < 0 || r.ContentLength > int64(s.maxRead) {
			http.Error(w, "bad range", http.StatusBadRequest)
			return
		}
		buf := make([]byte, r.ContentLength)
		if _, err := io.ReadFull(r.Body, buf); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		_, err = t.WriteAt(buf, off)
		reply(w, nil, err)
	})
	mux.HandleFunc("GET /targets/{id}/data", func(w http.ResponseWriter, r *http.Request) {
		t, ok := s.target(w, r)
		if !ok {
			return
		}
		ra, ok := t.(io.ReaderAt)
		if !ok {
			http.Error(w, "this disk can't be read back", http.StatusNotImplemented)
			return
		}
		off, err1 := strconv.ParseInt(r.URL.Query().Get("off"), 10, 64)
		n, err2 := strconv.Atoi(r.URL.Query().Get("len"))
		if err1 != nil || err2 != nil || off < 0 || n < 0 || n > s.maxRead {
			http.Error(w, "bad range", http.StatusBadRequest)
			return
		}
		buf := make([]byte, n)
		got, err := ra.ReadAt(buf, off)
		if err != nil && !errors.Is(err, io.EOF) {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(got))
		_, _ = w.Write(buf[:got])
	})
	mux.HandleFunc("POST /targets/{id}/sync", func(w http.ResponseWriter, r *http.Request) {
		if t, ok := s.target(w, r); ok {
			reply(w, nil, t.Sync())
		}
	})
	mux.HandleFunc("POST /targets/{id}/grow", func(w http.ResponseWriter, r *http.Request) {
		t, ok := s.target(w, r)
		if !ok {
			return
		}
		var p Partition
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		g, ok := t.(FileSystemGrower)
		if !ok {
			reply(w, growAnswer{Why: WhyNotHere}, nil)
			return
		}
		var a growAnswer
		switch err := g.GrowFileSystem(r.Context(), p); {
		case err == nil:
		case errors.Is(err, ErrGrowUnsafe):
			a = growAnswer{Why: WhyUnsafe, Error: err.Error()}
		case errors.Is(err, ErrGrowNotHere):
			a = growAnswer{Why: WhyNotHere, Error: err.Error()}
		default:
			a.Error = err.Error()
		}
		reply(w, a, nil)
	})
	mux.HandleFunc("POST /targets/{id}/boot", func(w http.ResponseWriter, r *http.Request) {
		t, ok := s.target(w, r)
		if !ok {
			return
		}
		var o BootOptions
		if err := json.NewDecoder(r.Body).Decode(&o); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		b, ok := t.(BootPreparer)
		if !ok {
			http.Error(w, "this disk can't be readied for its start", http.StatusNotImplemented)
			return
		}
		res, err := b.PrepareBoot(r.Context(), o)
		reply(w, res, err)
	})
	mux.HandleFunc("POST /targets/{id}/lock", func(w http.ResponseWriter, r *http.Request) {
		t, ok := s.target(w, r)
		if !ok {
			return
		}
		var p Partition
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		l, ok := t.(PartitionLocker)
		if !ok {
			reply(w, lockAnswer{}, nil)
			return
		}
		unlock, err := l.LockPartition(r.Context(), p)
		if err != nil {
			reply(w, nil, err)
			return
		}
		s.mu.Lock()
		if ts := s.targets[r.PathValue("id")]; ts != nil {
			ts.unlock = unlock
		}
		s.mu.Unlock()
		reply(w, lockAnswer{Locked: true}, nil)
	})
	mux.HandleFunc("POST /targets/{id}/unlock", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		ts := s.targets[r.PathValue("id")]
		var unlock func() error
		if ts != nil {
			unlock, ts.unlock = ts.unlock, nil
		}
		s.mu.Unlock()
		if ts == nil {
			http.Error(w, "no such target", http.StatusNotFound)
			return
		}
		var err error
		if unlock != nil {
			err = unlock()
		}
		reply(w, nil, err)
	})
	mux.HandleFunc("DELETE /targets/{id}", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		ts := s.targets[r.PathValue("id")]
		delete(s.targets, r.PathValue("id"))
		s.mu.Unlock()
		if ts == nil {
			http.Error(w, "no such target", http.StatusNotFound)
			return
		}
		reply(w, nil, ts.close())
	})
}

func (s *server) target(w http.ResponseWriter, r *http.Request) (Target, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ts := s.targets[r.PathValue("id")]
	if ts == nil {
		http.Error(w, "no such target", http.StatusNotFound)
		return nil, false
	}
	ts.last = time.Now()
	return ts.t, true
}

// OpenTarget opens a disk of the server for a restore. The server refuses
// the disks it can't write to, such as the one its system runs from.
func (c *remote) OpenTarget(ctx context.Context, id Identity) (Target, error) {
	var out struct {
		ID       string   `json:"id"`
		Identity Identity `json:"identity"`
	}
	if err := c.call(ctx, http.MethodPost, "/targets", id, &out); err != nil {
		return nil, err
	}
	return &remoteTarget{c: c, id: out.ID, ident: out.Identity}, nil
}

type remoteTarget struct {
	c     *remote
	id    string
	ident Identity
}

func (t *remoteTarget) Identity() Identity { return t.ident }

func (t *remoteTarget) WriteAt(p []byte, off int64) (int, error) {
	done := 0
	for done < len(p) {
		n := min(len(p)-done, t.c.maxRead)
		path := fmt.Sprintf("/targets/%s/data?off=%d", t.id, off+int64(done))
		resp, err := t.c.send(context.Background(), http.MethodPut, path, bytes.NewReader(p[done:done+n]))
		if err != nil {
			return done, err
		}
		_ = resp.Body.Close()
		done += n
	}
	return done, nil
}

// ReadAt reads the disk back for a two-way restore.
func (t *remoteTarget) ReadAt(p []byte, off int64) (int, error) {
	done := 0
	for done < len(p) {
		n := min(len(p)-done, t.c.maxRead)
		path := fmt.Sprintf("/targets/%s/data?off=%d&len=%d", t.id, off+int64(done), n)
		resp, err := t.c.send(context.Background(), http.MethodGet, path, nil)
		if err != nil {
			return done, err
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

func (t *remoteTarget) Sync() error {
	return t.c.call(context.Background(), http.MethodPost, "/targets/"+t.id+"/sync", nil, nil)
}

func (t *remoteTarget) GrowFileSystem(ctx context.Context, p Partition) error {
	var a growAnswer
	if err := t.c.call(ctx, http.MethodPost, "/targets/"+t.id+"/grow", p, &a); err != nil {
		return err
	}
	switch {
	case a.Why == WhyUnsafe:
		return fmt.Errorf("%w: %s", ErrGrowUnsafe, a.Error)
	case a.Why == WhyNotHere:
		return fmt.Errorf("%w: %s", ErrGrowNotHere, a.Error)
	case a.Error != "":
		return errors.New(a.Error)
	}
	return nil
}

func (t *remoteTarget) PrepareBoot(ctx context.Context, o BootOptions) (BootResult, error) {
	var res BootResult
	return res, t.c.call(ctx, http.MethodPost, "/targets/"+t.id+"/boot", o, &res)
}

// LockPartition has the server take p from its system. A server whose
// target can't leaves a mounted partition refused, as a local one would.
func (t *remoteTarget) LockPartition(ctx context.Context, p Partition) (func() error, error) {
	var a lockAnswer
	if err := t.c.call(ctx, http.MethodPost, "/targets/"+t.id+"/lock", p, &a); err != nil {
		return nil, err
	}
	if !a.Locked {
		if p.Mount != "" {
			return nil, ErrPartitionMounted
		}
		return func() error { return nil }, nil
	}
	return func() error {
		return t.c.call(context.Background(), http.MethodPost, "/targets/"+t.id+"/unlock", nil, nil)
	}, nil
}

func (t *remoteTarget) Close() error {
	return t.c.call(context.Background(), http.MethodDelete, "/targets/"+t.id, nil, nil)
}
