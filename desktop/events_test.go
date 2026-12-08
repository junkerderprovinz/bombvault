package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// stream writes a replay of one bar and then waits for its request to end,
// as the progress stream does.
func stream(w http.ResponseWriter, r *http.Request) {
	if _, ok := w.(http.Flusher); !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	_, _ = io.WriteString(w, "data: {\"key\":\"files:docs\"}\n\n")
	_, _ = io.WriteString(w, "data: {\"synced\":true}\n\n")
	<-r.Context().Done()
	_, _ = io.WriteString(w, "data: {\"key\":\"late\"}\n\n")
}

func TestTheProgressStreamEndsAfterItsReplay(t *testing.T) {
	h := oneShotEvents(http.HandlerFunc(stream))
	start := time.Now()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/progress", nil))
	if took := time.Since(start); took > time.Second {
		t.Errorf("the answer took %s", took)
	}
	body := w.Body.String()
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/event-stream" {
		t.Fatalf("%d %q", w.Code, w.Header().Get("Content-Type"))
	}
	if !strings.HasPrefix(body, reopenAfter) || !strings.Contains(body, "files:docs") || !strings.Contains(body, `"synced":true`) {
		t.Errorf("body:\n%s", body)
	}
}

func TestOtherRequestsPassUntouched(t *testing.T) {
	h := oneShotEvents(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "plain")
	}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if w.Body.String() != "plain" {
		t.Errorf("body %q", w.Body.String())
	}
}
