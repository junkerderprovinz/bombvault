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

func TestAFolderUnderTheMarkersNameDoesNotOpenTheWindow(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, windowName), 0o700); err != nil {
		t.Fatal(err)
	}
	if windowOpen(dir) {
		t.Fatal("a folder counts as the marker")
	}
}

func TestASymlinkUnderTheMarkersNameDoesNotOpenTheWindow(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, windowName)); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	if windowOpen(dir) {
		t.Fatal("a symlink counts as the marker")
	}
}

func TestCreatingARepositoryUnderTheMarkersNameDoesNotOpenTheWindow(t *testing.T) {
	srv, _ := serve(t)
	snap := makeRepo(t, srv.URL)
	if code := do(t, http.MethodPost, snap, "x"); code != http.StatusOK {
		t.Fatalf("add a snapshot: HTTP %d", code)
	}
	do(t, http.MethodPost, srv.URL+"/"+windowName+"/?create=true", "")
	if code := do(t, http.MethodDelete, snap, ""); code != http.StatusForbidden {
		t.Fatalf("delete after creating a repository named like the marker: HTTP %d, want 403", code)
	}
}

func TestNothingOverHTTPTouchesTheMarker(t *testing.T) {
	srv, dir := serve(t)
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodDelete} {
		for _, path := range []string{"/" + windowName, "/" + windowName + "/", "/" + windowName + "/config", "/" + windowName + "/?create=true", "/.BombVault-Window/?create=true", "/" + canaryName + "/?create=true"} {
			if code := do(t, method, srv.URL+path, ""); code != http.StatusForbidden {
				t.Errorf("%s %s: HTTP %d, want 403", method, path, code)
			}
		}
	}
	if _, err := os.Lstat(filepath.Join(dir, windowName)); err == nil {
		t.Error("a request left something under the marker's name")
	}
}

func TestAnAdministratorsMarkerOpensTheWindow(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, windowName), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if !windowOpen(dir) {
		t.Fatal("a regular marker file does not open the window")
	}
}
