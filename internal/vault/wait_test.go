package vault

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestWaitReadyReturnsOnceTheServerAnswers(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	if err := waitReady(context.Background(), srv.URL, 5*time.Second, 10*time.Millisecond); err != nil {
		t.Fatalf("waitReady = %v, want nil", err)
	}
}

func TestWaitReadyGivesUpWhenNothingAnswers(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	start := time.Now()
	if err := waitReady(context.Background(), url, 200*time.Millisecond, 10*time.Millisecond); err == nil {
		t.Fatal("waitReady = nil, want an error")
	}
	if time.Since(start) > 3*time.Second {
		t.Errorf("waitReady took %v, want about the timeout", time.Since(start))
	}
}
