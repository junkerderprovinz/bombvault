package vault

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func serve(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	dir := t.TempDir()
	h, err := Handler(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv, dir
}

func do(t *testing.T, method, url, body string) int {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close() //nolint:errcheck // test
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

func TestHandlerRefusesToDeleteWhatItHolds(t *testing.T) {
	srv, _ := serve(t)
	if code := do(t, http.MethodPost, srv.URL+"/files/?create=true", ""); code != http.StatusOK {
		t.Fatalf("create repository: HTTP %d", code)
	}
	id := strings.Repeat("ab", 32)
	if code := do(t, http.MethodDelete, srv.URL+"/files/snapshots/"+id, ""); code != http.StatusForbidden {
		t.Fatalf("delete a snapshot: HTTP %d, want 403", code)
	}
}

func TestHandlerStillTakesNewObjects(t *testing.T) {
	srv, dir := serve(t)
	do(t, http.MethodPost, srv.URL+"/files/?create=true", "")
	if code := do(t, http.MethodPost, srv.URL+"/files/config", "x"); code != http.StatusOK {
		t.Fatalf("save the config: HTTP %d", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "files", "config")); err != nil {
		t.Fatalf("the config did not land in the folder: %v", err)
	}
}

func TestAddressNamesTheLoopback(t *testing.T) {
	if !strings.HasPrefix(Address(), "http://127.0.0.1:") {
		t.Fatalf("address %q does not stay on this computer", Address())
	}
}
