package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"time"
)

// syncedFrame ends the replay of the bars in flight at the start of the
// progress stream.
var syncedFrame = []byte(`data: {"synced":true}`)

// streamCap bounds how long one answer of the progress stream waits for its
// replay to end.
const streamCap = 5 * time.Second

// reopenAfter is how soon the page opens the progress stream again.
const reopenAfter = "retry: 1000\n\n"

// oneShotEvents ends the progress stream of next after the replay at its
// start. The webview of the window takes a response only whole, so a stream
// that never ends would never arrive. The page opens the stream again after
// the retry the answer names, and each opening replays the bars in flight.
func oneShotEvents(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/progress" || r.URL.Query().Has("snapshot") {
			next.ServeHTTP(w, r)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), streamCap)
		defer cancel()
		buf := &eventBuffer{header: http.Header{}, replayed: cancel}
		next.ServeHTTP(buf, r.WithContext(ctx))

		for k, v := range buf.header {
			w.Header()[k] = v
		}
		code := buf.code
		if code == 0 {
			code = http.StatusOK
		}
		w.WriteHeader(code)
		if code == http.StatusOK {
			_, _ = io.WriteString(w, reopenAfter)
		}
		_, _ = w.Write(buf.body.Bytes())
	})
}

// eventBuffer keeps what a stream writes, and calls replayed once the replay
// at its start is written.
type eventBuffer struct {
	header   http.Header
	code     int
	body     bytes.Buffer
	replayed func()
}

func (b *eventBuffer) Header() http.Header { return b.header }

func (b *eventBuffer) WriteHeader(code int) {
	if b.code == 0 {
		b.code = code
	}
}

func (b *eventBuffer) Write(p []byte) (int, error) {
	b.WriteHeader(http.StatusOK)
	n, err := b.body.Write(p)
	if bytes.Contains(p, syncedFrame) {
		b.replayed()
	}
	return n, err
}

// Flush lets the stream's handler take this writer for one that streams.
func (b *eventBuffer) Flush() {}
