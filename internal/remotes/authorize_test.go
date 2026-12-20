package remotes

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// signInService plays the sign-in page of a storage service, which sends the
// browser straight back, and hands out a token for the code.
func signInService(t *testing.T, answer string) map[string]string {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/auth", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		http.Redirect(w, r, q.Get("redirect_uri")+"?"+answer+"&state="+q.Get("state"), http.StatusFound) //nolint:gosec // G710: rclone's own address
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"access_token":"from-the-service","refresh_token":"again","token_type":"bearer","expires_in":3600}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return map[string]string{"auth_url": srv.URL + "/auth", "token_url": srv.URL + "/token"}
}

func realRclone(t *testing.T) *Rclone {
	t.Helper()
	bin, err := exec.LookPath("rclone")
	if err != nil {
		t.Skip("rclone is not installed")
	}
	return &Rclone{Bin: bin, Config: filepath.Join(t.TempDir(), "rclone.conf")}
}

func browse(t *testing.T, address string) string {
	t.Helper()
	resp, err := http.Get(address) //nolint:gosec // G107: the address of the test's own server
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	page, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(page)
}

func waitFor(t *testing.T, in *SignIn) {
	t.Helper()
	select {
	case <-in.Done():
	case <-time.After(20 * time.Second):
		t.Fatal("the sign-in did not end")
	}
}

func TestABrowserSignInGivesATokenTheFormTakes(t *testing.T) {
	r := realRclone(t)
	settings := signInService(t, "code=abc")

	in, err := r.Authorize(context.Background(), "box", settings, AnswerPage("Connected {{.Code}} <b>", "That did not work"))
	if err != nil {
		t.Fatal(err)
	}
	page := browse(t, in.URL)
	waitFor(t, in)

	if !strings.Contains(page, "Connected &#123;&#123;.Code}} &lt;b&gt;") {
		t.Errorf("page = %s", page)
	}
	token, err := in.Token()
	if err != nil {
		t.Fatal(err)
	}
	form := map[string]string{"token": token}
	UnpackAuthorize(form)
	if !strings.Contains(form["token"], "from-the-service") {
		t.Errorf("form = %v", form)
	}
}

func TestARefusedSignInSaysSo(t *testing.T) {
	r := realRclone(t)
	settings := signInService(t, "error=access_denied")

	in, err := r.Authorize(context.Background(), "box", settings, AnswerPage("Connected", "That did not work"))
	if err != nil {
		t.Fatal(err)
	}
	page := browse(t, in.URL)
	waitFor(t, in)

	if !strings.Contains(page, "That did not work") {
		t.Errorf("page = %s", page)
	}
	if token, err := in.Token(); err == nil || !strings.Contains(err.Error(), "access_denied") {
		t.Errorf("token = %q, err = %v", token, err)
	}
}

func TestASecondSignInStartsOnceTheFirstIsCancelled(t *testing.T) {
	r := realRclone(t)
	for range 2 {
		in, err := r.Authorize(context.Background(), "dropbox", nil, AnswerPage("a", "b"))
		if err != nil {
			t.Fatal(err)
		}
		in.Cancel()
		if _, err := in.Token(); err == nil {
			t.Error("a cancelled sign-in has a token")
		}
	}
}

func TestABackendWithoutASignInPageIsRefused(t *testing.T) {
	r := realRclone(t)
	if _, err := r.Authorize(context.Background(), "mega", nil, AnswerPage("a", "b")); err == nil || !strings.Contains(err.Error(), "authorize") {
		t.Errorf("err = %v", err)
	}
}
