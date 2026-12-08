package ipc_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/ipc"
)

// serve answers every request over l with the path it asked for.
func serve(t *testing.T, l net.Listener) {
	t.Helper()
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, "ok "+r.URL.Path) //nolint:errcheck,gosec // test server
		}),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go srv.Serve(l) //nolint:errcheck // ends with Close
	t.Cleanup(func() { _ = srv.Close() })
}

func get(t *testing.T, opts ...ipc.Option) string {
	t.Helper()
	client := &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return ipc.Dial(ctx, opts...)
			},
		},
		Timeout: 10 * time.Second,
	}
	defer client.CloseIdleConnections()
	resp, err := client.Get("http://bombvault/api/status")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestTheAPIIsServedOverTheChannel(t *testing.T) {
	addr := testAddress(t)
	l, err := ipc.Listen(ipc.At(addr))
	if err != nil {
		t.Fatal(err)
	}
	serve(t, l)

	for range 2 {
		if got := get(t, ipc.At(addr)); got != "ok /api/status" {
			t.Fatalf("answer = %q", got)
		}
	}
}

func TestASecondListenerIsRefused(t *testing.T) {
	addr := testAddress(t)
	l, err := ipc.Listen(ipc.At(addr))
	if err != nil {
		t.Fatal(err)
	}
	serve(t, l)

	if second, err := ipc.Listen(ipc.At(addr)); err == nil {
		_ = second.Close()
		t.Fatal("a second listener took the address")
	}
}
