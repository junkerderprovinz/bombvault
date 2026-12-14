package vault

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func makeRepo(t *testing.T, base string) string {
	t.Helper()
	if code := do(t, http.MethodPost, base+"/files/?create=true", ""); code != http.StatusOK {
		t.Fatalf("create repository: HTTP %d", code)
	}
	sum := sha256.Sum256([]byte("x"))
	return base + "/files/snapshots/" + hex.EncodeToString(sum[:])
}

func TestDeletesStayRefusedUntilAWindowIsOpen(t *testing.T) {
	srv, dir := serve(t)
	snap := makeRepo(t, srv.URL)
	if code := do(t, http.MethodPost, snap, "x"); code != http.StatusOK {
		t.Fatalf("add a snapshot: HTTP %d", code)
	}
	if code := do(t, http.MethodDelete, snap, ""); code != http.StatusForbidden {
		t.Fatalf("delete without a window: HTTP %d, want 403", code)
	}
	if err := os.WriteFile(filepath.Join(dir, windowName), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if code := do(t, http.MethodDelete, snap, ""); code != http.StatusOK {
		t.Fatalf("delete in a window: HTTP %d, want 200", code)
	}
	if err := os.Remove(filepath.Join(dir, windowName)); err != nil {
		t.Fatal(err)
	}
	if code := do(t, http.MethodPost, snap, "x"); code != http.StatusOK {
		t.Fatalf("add a snapshot again: HTTP %d", code)
	}
	if code := do(t, http.MethodDelete, snap, ""); code != http.StatusForbidden {
		t.Fatalf("delete after the window: HTTP %d, want 403", code)
	}
}

func TestAWindowThatRanOutIsClosed(t *testing.T) {
	srv, dir := serve(t)
	snap := makeRepo(t, srv.URL)
	if code := do(t, http.MethodPost, snap, "x"); code != http.StatusOK {
		t.Fatalf("add a snapshot: HTTP %d", code)
	}
	marker := filepath.Join(dir, windowName)
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * maxWindow)
	if err := os.Chtimes(marker, old, old); err != nil {
		t.Fatal(err)
	}
	if code := do(t, http.MethodDelete, snap, ""); code != http.StatusForbidden {
		t.Fatalf("delete in a stale window: HTTP %d, want 403", code)
	}
}

func TestHealthSaysWhetherAWindowIsOpen(t *testing.T) {
	srv, dir := serve(t)
	open := func() string {
		resp, err := http.Get(srv.URL + "/healthz")
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.Header.Get(WindowHeader)
	}
	if got := open(); got != "" {
		t.Errorf("header without a window = %q, want none", got)
	}
	if err := os.WriteFile(filepath.Join(dir, windowName), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := open(); got != "open" {
		t.Errorf("header in a window = %q, want open", got)
	}
}

func TestHoldWindowOpensUntilTheDoneFileAppears(t *testing.T) {
	dir := t.TempDir()
	done := filepath.Join(t.TempDir(), "done")
	ended := make(chan error, 1)
	go func() { ended <- HoldWindow(context.Background(), dir, done, time.Minute) }()

	deadline := time.Now().Add(5 * time.Second)
	for !windowOpen(dir) {
		if time.Now().After(deadline) {
			t.Fatal("the window did not open")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := os.WriteFile(done, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-ended:
		if err != nil {
			t.Fatalf("HoldWindow = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("HoldWindow did not return after the done file appeared")
	}
	if windowOpen(dir) {
		t.Error("the window stayed open")
	}
}

func TestHoldWindowClosesWhenTheTimeIsUp(t *testing.T) {
	dir := t.TempDir()
	if err := HoldWindow(context.Background(), dir, filepath.Join(t.TempDir(), "never"), 100*time.Millisecond); err != nil {
		t.Fatalf("HoldWindow = %v", err)
	}
	if windowOpen(dir) {
		t.Error("the window stayed open")
	}
}
