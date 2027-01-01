package remotes

import (
	"context"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// davServer answers a PROPFIND with the status it has for the path and with
// 405 elsewhere, as a web interface does. Behind a 207 it wants the login anna
// with the password pw.
type davServer struct {
	statuses map[string]int

	mu    sync.Mutex
	asked []string
	auths []string
}

func (d *davServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.EscapedPath()
	d.mu.Lock()
	d.asked = append(d.asked, path)
	d.auths = append(d.auths, r.Header.Get("Authorization"))
	d.mu.Unlock()
	status, ok := d.statuses[path]
	if r.Method != "PROPFIND" || !ok {
		status = http.StatusMethodNotAllowed
	}
	if user, pass, _ := r.BasicAuth(); status == http.StatusMultiStatus && (user != "anna" || pass != "pw") {
		status = http.StatusUnauthorized
	}
	w.WriteHeader(status)
}

func (d *davServer) requests() (paths, auths []string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.asked), slices.Clone(d.auths)
}

func serveDAV(t *testing.T, statuses map[string]int) (*davServer, string) {
	t.Helper()
	d := &davServer{statuses: statuses}
	srv := httptest.NewServer(d)
	t.Cleanup(srv.Close)
	return d, srv.URL
}

func davDraft(url, vendor string) *Draft {
	return &Draft{Backend: "webdav", Settings: map[string]string{"url": url, "vendor": vendor, "user": "anna", "pass": "pw"}}
}

func findPath(d *Draft) string {
	(&Rclone{}).FindPath(context.Background(), d)
	return d.Settings["url"]
}

// trusting is a folder of certificates that holds the one srv shows.
func trusting(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	dir := t.TempDir()
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	if err := os.WriteFile(filepath.Join(dir, "nas.pem"), cert, 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestAServerAddressGetsThePathItsWebDAVAnswersAt(t *testing.T) {
	for _, c := range []struct{ vendor, path string }{
		{"", "/remote.php/webdav/"},
		{"other", "/webdav/"},
		{"other", "/dav/"},
		{"other", "/seafdav/"},
		{"owncloud", "/remote.php/webdav/"},
		{"infinitescale", "/remote.php/webdav/"},
		{"nextcloud", "/remote.php/dav/files/anna/"},
	} {
		_, server := serveDAV(t, map[string]int{c.path: 207})
		for _, typed := range []string{server, server + "/", " " + server + " "} {
			d := davDraft(typed, c.vendor)
			if got := findPath(d); got != server+c.path || d.Learned["url"] != got {
				t.Errorf("%q with vendor %q = %q, remembered as %q, want the path %s", typed, c.vendor, got, d.Learned["url"], c.path)
			}
			if d.Settings["nextcloud_chunk_size"] != "" {
				t.Errorf("vendor %q lost its chunked uploads", c.vendor)
			}
		}
	}
}

func TestANextcloudThatKnowsTheUserByAnotherNameGoesWithoutChunks(t *testing.T) {
	_, server := serveDAV(t, map[string]int{"/remote.php/dav/files/anna/": 404, "/remote.php/webdav/": 207})
	d := davDraft(server, "nextcloud")

	if got := findPath(d); got != server+"/remote.php/webdav/" || d.Settings["nextcloud_chunk_size"] != "0" {
		t.Fatalf("settings = %v, want the path without a user and no chunks, which rclone refuses there", d.Settings)
	}
}

func TestANextcloudUserNameIsEscapedInThePath(t *testing.T) {
	if got := DAVPaths("nextcloud", " anna b/c ")[0]; got != "remote.php/dav/files/anna%20b%2Fc/" {
		t.Errorf("path = %q", got)
	}
	if got := DAVPaths("nextcloud", ""); !slices.Equal(got, []string{"remote.php/webdav/"}) {
		t.Errorf("paths without a user = %q", got)
	}
}

func TestAnAddressStaysAsTypedWhereNoPathIsMissing(t *testing.T) {
	dav, server := serveDAV(t, map[string]int{"/remote.php/webdav/": 207, "/remote.php/dav/files/anna/": 207, "/webdav/": 207})
	socket := davDraft(server, "other")
	socket.Settings["unix_socket"] = "/run/dav.sock"
	for name, d := range map[string]*Draft{
		"a path":          davDraft(server+"/cloud", "nextcloud"),
		"no address":      davDraft("", "other"),
		"a SharePoint":    davDraft(server, "sharepoint"),
		"a socket":        socket,
		"another backend": {Backend: "seafile", Settings: map[string]string{"url": server}},
		"a stored path":   {Backend: "webdav", Settings: map[string]string{"pass": "pw"}, Stored: map[string]string{"url": server + "/dav"}},
	} {
		typed := d.Settings["url"]
		if got := findPath(d); got != typed || len(d.Learned) != 0 {
			t.Errorf("%s: %q became %q", name, typed, got)
		}
	}
	if asked, _ := dav.requests(); len(asked) != 0 {
		t.Errorf("the server was asked for %q", asked)
	}
}

func TestAServerThatAnswersAtItsAddressKeepsIt(t *testing.T) {
	for _, status := range []int{207, 401, 403} {
		_, server := serveDAV(t, map[string]int{"/": status, "/webdav/": 207})
		if got := findPath(davDraft(server+"/", "other")); got != server+"/" {
			t.Errorf("status %d: url = %q", status, got)
		}
	}
}

func TestARefusedLoginDoesNotHideThePath(t *testing.T) {
	// Nextcloud answers every page with 401 once the login is wrong.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _, sent := r.BasicAuth()
		if sent || strings.HasPrefix(r.URL.Path, "/remote.php/") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusMethodNotAllowed)
	}))
	defer srv.Close()

	if got := findPath(davDraft(srv.URL, "nextcloud")); got != srv.URL+"/remote.php/dav/files/anna/" {
		t.Errorf("url = %q, want the path, so the test names the login", got)
	}
}

func TestAnAddressWithoutASchemeIsTakenAsHTTPS(t *testing.T) {
	srv := httptest.NewTLSServer(&davServer{statuses: map[string]int{"/webdav/": 207}})
	defer srv.Close()
	r := &Rclone{CertDir: trusting(t, srv)}
	host := strings.TrimPrefix(srv.URL, "https://")
	for typed, want := range map[string]string{
		" " + host + " ": srv.URL + "/webdav/",
		host + "/cloud":  srv.URL + "/cloud",
	} {
		d := davDraft(typed, "other")
		r.FindPath(context.Background(), d)
		if got := d.Settings["url"]; got != want || d.Learned["url"] != want {
			t.Errorf("%q = %q, remembered as %q, want %q", typed, got, d.Learned["url"], want)
		}
	}
}

func TestAServerWithoutWebDAVKeepsItsAddress(t *testing.T) {
	_, server := serveDAV(t, nil)
	if got := findPath(davDraft(server, "other")); got != server {
		t.Errorf("url = %q", got)
	}
}

func TestAServerThatCannotBeReachedKeepsItsAddress(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	if got := findPath(davDraft(srv.URL, "other")); got != srv.URL {
		t.Errorf("url = %q", got)
	}
}

func TestAPathThatRefusesTheLoginIsTakenWhenNoneLetsItIn(t *testing.T) {
	_, server := serveDAV(t, map[string]int{"/remote.php/webdav/": 401, "/dav/": 207})
	if got := findPath(davDraft(server, "other")); got != server+"/dav/" {
		t.Errorf("url = %q, want the path that took the login", got)
	}

	typo := davDraft(server, "other")
	typo.Settings["pass"] = "typo"
	if got := findPath(typo); got != server+"/remote.php/webdav/" {
		t.Errorf("url = %q, want the first path that asks for a login", got)
	}
}

func TestAStoredSecretIsNotSentWhileThePathIsLookedFor(t *testing.T) {
	dav, server := serveDAV(t, map[string]int{"/remote.php/dav/files/anna/": 207})
	d := &Draft{
		Backend:  "webdav",
		Settings: map[string]string{"url": server},
		Stored:   map[string]string{"url": "https://old.example", "vendor": "nextcloud", "user": "anna", "pass": "obscured", "bearer_token": "secret"},
	}

	if got := findPath(d); got != server+"/remote.php/dav/files/anna/" {
		t.Errorf("url = %q", got)
	}
	_, auths := dav.requests()
	for _, auth := range auths {
		if auth != "" {
			t.Errorf("the server got %q", auth)
		}
	}
}

func TestATypedTokenSignsInWhileThePathIsLookedFor(t *testing.T) {
	dav, server := serveDAV(t, nil)
	findPath(&Draft{Backend: "webdav", Settings: map[string]string{"url": server, "bearer_token": "t0ken"}})

	_, auths := dav.requests()
	if len(auths) == 0 || slices.ContainsFunc(auths, func(a string) bool { return a != "Bearer t0ken" }) {
		t.Errorf("sent %q", auths)
	}
}

func TestTheLoginDoesNotFollowARedirect(t *testing.T) {
	elsewhere, other := serveDAV(t, map[string]int{"/": 207, "/webdav/": 207})
	redirect := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", other+r.URL.Path)
		w.WriteHeader(http.StatusTemporaryRedirect)
	})
	plain := httptest.NewServer(redirect)
	defer plain.Close()
	secure := httptest.NewTLSServer(redirect)
	defer secure.Close()

	r := &Rclone{CertDir: trusting(t, secure)}
	for _, from := range []string{plain.URL, secure.URL} {
		d := davDraft(from, "other")
		r.FindPath(context.Background(), d)
		if d.Settings["url"] != from {
			t.Errorf("url = %q, want %q", d.Settings["url"], from)
		}
	}
	if asked, _ := elsewhere.requests(); len(asked) != 0 {
		t.Errorf("the other server was asked for %q", asked)
	}
}

func TestTheSearchTrustsTheCertificatesInTheFolder(t *testing.T) {
	dav := &davServer{statuses: map[string]int{"/webdav/": 207}}
	srv := httptest.NewTLSServer(dav)
	defer srv.Close()

	untrusted := davDraft(srv.URL, "other")
	(&Rclone{CertDir: t.TempDir()}).FindPath(context.Background(), untrusted)
	if asked, _ := dav.requests(); untrusted.Settings["url"] != srv.URL || len(asked) != 0 {
		t.Errorf("url = %q after %d requests, want an untrusted server left alone", untrusted.Settings["url"], len(asked))
	}

	trusted := davDraft(srv.URL, "other")
	(&Rclone{CertDir: trusting(t, srv)}).FindPath(context.Background(), trusted)
	if trusted.Settings["url"] != srv.URL+"/webdav/" {
		t.Errorf("url = %q", trusted.Settings["url"])
	}
}

func TestASilentServerHoldsTheSearchOnlySoLong(t *testing.T) {
	defer func(was time.Duration) { findPathWithin = was }(findPathWithin)
	findPathWithin = 200 * time.Millisecond
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Trim(r.URL.Path, "/") == "" {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		<-release
	}))
	defer srv.Close()
	defer close(release)

	start := time.Now()
	got := findPath(davDraft(srv.URL, "other"))
	if took := time.Since(start); took > 5*time.Second || got != srv.URL {
		t.Errorf("url = %q after %v", got, took)
	}
}
