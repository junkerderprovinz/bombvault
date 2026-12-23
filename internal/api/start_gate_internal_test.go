package api

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/lockbox"
)

const startPassword = "a long enough password"

// movedBox is the key of an install whose data folder moved to another
// machine, and one of its recovery codes.
func movedBox(t *testing.T, dir string) (*lockbox.Box, string) {
	t.Helper()
	here, err := lockbox.Open(dir, lockbox.Options{Machine: func() []string { return []string{"old board"} }})
	if err != nil {
		t.Fatal(err)
	}
	if err := here.SetPassword(ownerID, startPassword); err != nil {
		t.Fatal(err)
	}
	codes, err := here.NewCodes()
	if err != nil {
		t.Fatal(err)
	}
	here.Wait()
	there, err := lockbox.Open(dir, lockbox.Options{Machine: func() []string { return []string{"new board"} }})
	if err != nil {
		t.Fatal(err)
	}
	if !there.Locked() {
		t.Fatal("the key opened on another machine")
	}
	return there, codes[0]
}

func startPages() fstest.MapFS {
	return fstest.MapFS{"index.html": {Data: []byte(`<base href="/"><title>shell</title>`)}}
}

func askStart(h http.Handler, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	for pair := range slices.Chunk(headers, 2) {
		r.Header.Set(pair[0], pair[1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func codeIn(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var out struct{ Code string }
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("%q: %v", w.Body.String(), err)
	}
	return out.Code
}

func TestTheStartPageServesNothingButItself(t *testing.T) {
	box, _ := movedBox(t, t.TempDir())
	h := newStartGate(box, startPages(), func() {})

	if w := askStart(h, "GET", "/settings/security", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "shell") {
		t.Errorf("a page: %d %s", w.Code, w.Body)
	}
	if w := askStart(h, "GET", "/api/health", ""); w.Code != http.StatusOK {
		t.Errorf("the health check gets %d", w.Code)
	}
	var auth map[string]any
	w := askStart(h, "GET", "/api/auth", "")
	if err := json.Unmarshal(w.Body.Bytes(), &auth); err != nil || auth["waitsForKey"] != true {
		t.Errorf("the sign-in question: %s", w.Body)
	}
	for _, path := range []string{"/api/settings", "/api/signin/v1/options", "/metrics", "/widget", "/mcp"} {
		if w := askStart(h, "GET", path, ""); w.Code != http.StatusLocked || codeIn(t, w) != "startLocked" {
			t.Errorf("%s: %d %s", path, w.Code, w.Body)
		}
	}
}

func TestTheStartPageOpensWithThePasswordOrACode(t *testing.T) {
	defer func(d time.Duration) { startSecretPause = d }(startSecretPause)
	startSecretPause = 0
	for _, with := range []string{"password", "code"} {
		t.Run(with, func(t *testing.T) {
			box, code := movedBox(t, t.TempDir())
			opened := 0
			h := newStartGate(box, startPages(), func() { opened++ })

			w := askStart(h, "POST", "/api/start-secret", `{"secret":"not this one"}`)
			if w.Code != http.StatusForbidden || codeIn(t, w) != "startSecret" || !box.Locked() || opened != 0 {
				t.Fatalf("a wrong secret: %d %s", w.Code, w.Body)
			}
			secret := startPassword
			if with == "code" {
				secret = code
			}
			body, _ := json.Marshal(map[string]string{"secret": secret})
			for range 2 {
				if w := askStart(h, "POST", "/api/start-secret", string(body)); w.Code != http.StatusOK {
					t.Fatalf("the right secret: %d %s", w.Code, w.Body)
				}
			}
			if box.Locked() || opened != 1 {
				t.Fatalf("locked %t, told %d times", box.Locked(), opened)
			}
		})
	}
}

// guess sends secret to h under ctx and hands over the answer once it is there.
func guess(ctx context.Context, h http.Handler, secret string) <-chan *httptest.ResponseRecorder {
	answer := make(chan *httptest.ResponseRecorder, 1)
	r := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/start-secret", strings.NewReader(`{"secret":"`+secret+`"}`))
	r.Header.Set("Content-Type", "application/json")
	go func() {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		answer <- w
	}()
	return answer
}

func TestAFloodOfGuessesIsTurnedAwayAndDoesNotKeepTheOwnerOut(t *testing.T) {
	defer func(d time.Duration) { startSecretPause = d }(startSecretPause)
	startSecretPause = 300 * time.Millisecond
	box, _ := movedBox(t, t.TempDir())
	h := newStartGate(box, startPages(), func() {})

	const flood = 40
	var answers []<-chan *httptest.ResponseRecorder
	for range flood {
		answers = append(answers, guess(t.Context(), h, "a guess"))
	}
	refused := 0
	for _, answer := range answers {
		w := <-answer
		if w.Code == http.StatusTooManyRequests && codeIn(t, w) == "startBusy" && w.Header().Get("Retry-After") != "" {
			refused++
		} else if w.Code != http.StatusForbidden {
			t.Errorf("a guess got %d %s", w.Code, w.Body)
		}
	}
	if refused < flood-2*(startWaiters+1) {
		t.Errorf("%d of %d guesses were turned away", refused, flood)
	}
	if w := <-guess(t.Context(), h, startPassword); w.Code != http.StatusOK {
		t.Fatalf("the owner after the flood: %d %s", w.Code, w.Body)
	}
}

func TestAGuessNobodyWaitsForIsNotTried(t *testing.T) {
	defer func(d time.Duration) { startSecretPause = d }(startSecretPause)
	startSecretPause = 500 * time.Millisecond
	box, _ := movedBox(t, t.TempDir())
	h := newStartGate(box, startPages(), func() {})

	first := guess(t.Context(), h, "a guess")
	time.Sleep(50 * time.Millisecond)
	ctx, leave := context.WithCancel(t.Context())
	gone := guess(ctx, h, startPassword)
	leave()
	<-first
	<-gone
	if !box.Locked() {
		t.Fatal("a request whose sender left opened the key")
	}
}

func TestAnotherSiteCannotGuessTheStartSecret(t *testing.T) {
	box, _ := movedBox(t, t.TempDir())
	h := newStartGate(box, startPages(), func() {})
	body := `{"secret":"` + startPassword + `"}`
	if w := askStart(h, "POST", "/api/start-secret", body, "Sec-Fetch-Site", "cross-site"); w.Code < 400 || !box.Locked() {
		t.Fatalf("a request of another site: %d %s", w.Code, w.Body)
	}
	if w := askStart(h, "POST", "/api/start-secret", body, "Content-Type", "text/plain"); w.Code < 400 || !box.Locked() {
		t.Fatalf("a form post: %d %s", w.Code, w.Body)
	}
}

func TestTheServerWaitsUntilItsKeyOpens(t *testing.T) {
	dir := t.TempDir()
	box, _ := movedBox(t, dir)
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	_ = probe.Close()
	cfg := config.Config{DataDir: dir, HTTPOnly: true, BindHost: "127.0.0.1", Port: port, Box: box}

	done := make(chan error, 1)
	go func() { done <- WaitForKey(context.Background(), cfg, startPages()) }()

	url := "http://127.0.0.1:" + strconv.Itoa(port) + "/api/start-secret"
	var res *http.Response
	for until := time.Now().Add(10 * time.Second); time.Now().Before(until); time.Sleep(20 * time.Millisecond) {
		if res, err = http.Post(url, "application/json", strings.NewReader(`{"secret":"`+startPassword+`"}`)); err == nil { //nolint:gosec // the gate of this test
			break
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("%d %s", res.StatusCode, body)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if box.Locked() {
		t.Fatal("the wait is over with a locked key")
	}
	again, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		t.Fatalf("the port is still taken: %v", err)
	}
	_ = again.Close()
	if _, err := os.Stat(filepath.Join(dir, lockbox.KeyFile)); err != nil {
		t.Fatal(err)
	}
}

func TestAStopEndsTheWait(t *testing.T) {
	dir := t.TempDir()
	box, _ := movedBox(t, dir)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cfg := config.Config{DataDir: dir, HTTPOnly: true, BindHost: "127.0.0.1", Box: box}
	if err := WaitForKey(ctx, cfg, startPages()); err == nil {
		t.Fatal("the start goes on without a key")
	}
}
