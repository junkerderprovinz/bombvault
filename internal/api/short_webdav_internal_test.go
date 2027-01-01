package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

// nextcloudAt is a server whose WebDAV answers anna at paths and whose web
// interface takes no PROPFIND.
func nextcloudAt(t *testing.T, paths ...string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, _ := r.BasicAuth()
		switch {
		case r.Method != "PROPFIND" || !slices.Contains(paths, r.URL.Path):
			w.WriteHeader(http.StatusMethodNotAllowed)
		case user != "anna" || pass != "pw":
			w.WriteHeader(http.StatusUnauthorized)
		default:
			w.WriteHeader(http.StatusMultiStatus)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

const annasFiles = "/remote.php/dav/files/anna/"

func savedWebDAV(t *testing.T, svc *Service, provider, address string) (store.OffsiteTarget, map[string]string) {
	t.Helper()
	d, err := svc.SaveNewDestination(context.Background(), draftRequest{
		Provider: provider, Dir: "bv", Settings: map[string]string{"url": address, "user": "anna", "pass": "pw"},
	})
	if err != nil {
		t.Fatal(err)
	}
	remote, _ := storedRemote(t, svc, provider)
	return d, remote
}

func TestTheWizardKeepsThePathItFoundForAServerAddress(t *testing.T) {
	svc, _, _ := newConnectionSvc(t, nil)
	useFakeRclone(t, svc)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != annasFiles {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusMultiStatus)
	}))
	req := draftRequest{Provider: "nextcloud", Dir: "bv", Settings: map[string]string{"url": srv.URL, "user": "anna", "pass": "pw"}}
	if _, err := svc.CheckDraft(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	// What the test found is saved even when the server is gone by then.
	srv.Close()

	if _, err := svc.SaveNewDestination(context.Background(), req); err != nil {
		t.Fatal(err)
	}

	if remote, _ := storedRemote(t, svc, "nextcloud"); remote["url"] != srv.URL+annasFiles {
		t.Fatalf("remote = %v", remote)
	}
}

func TestADestinationSavedWithoutATestGetsItsPathToo(t *testing.T) {
	svc, _, _ := newConnectionSvc(t, nil)
	useFakeRclone(t, svc)
	server := nextcloudAt(t, "/webdav/")

	if _, remote := savedWebDAV(t, svc, "webdav", server); remote["url"] != server+"/webdav/" {
		t.Fatalf("remote = %v", remote)
	}
}

func TestADestinationIsSavedWhileItsServerIsOff(t *testing.T) {
	svc, _, _ := newConnectionSvc(t, nil)
	useFakeRclone(t, svc)
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()

	if _, remote := savedWebDAV(t, svc, "webdav", srv.URL); remote["url"] != srv.URL {
		t.Fatalf("remote = %v, want the address as typed", remote)
	}
}

func TestAnEditedAddressGetsItsPath(t *testing.T) {
	svc, _, _ := newConnectionSvc(t, nil)
	useFakeRclone(t, svc)
	d, _ := savedWebDAV(t, svc, "nextcloud", nextcloudAt(t, annasFiles))

	for name, settings := range map[string]map[string]string{
		"with the password":    {"pass": "pw"},
		"without the password": {},
	} {
		server := nextcloudAt(t, annasFiles)
		settings["url"] = server
		folders, _, err := svc.DraftFolders(context.Background(), draftRequest{Provider: "nextcloud", Destination: d.ID, Settings: settings})
		if err != nil || !slices.Contains(folders, "url="+server+annasFiles) {
			t.Errorf("%s: the folder walk saw %v, %v", name, folders, err)
		}
		if _, _, err := svc.EditDestinationConnection(context.Background(), d.ID, connectionEdit{Settings: settings}); err != nil {
			t.Fatal(err)
		}
		if remote, _ := storedRemote(t, svc, "nextcloud"); remote["url"] != server+annasFiles || remote["pass"] != "obscured-pw" {
			t.Errorf("%s: remote = %v", name, remote)
		}
	}
}

func TestTheRcloneFormTakesAServerAddress(t *testing.T) {
	svc, _, _ := newConnectionSvc(t, nil)
	useFakeRclone(t, svc)
	for _, c := range []struct{ vendor, path, chunks string }{
		{"nextcloud", annasFiles, ""},
		{"nextcloud", "/remote.php/webdav/", "0"},
		{"", "/dav/", ""},
	} {
		server := nextcloudAt(t, c.path)
		r := rcloneRemote{Name: "cloud", Type: rcloneTypeWebDAV, URL: server, Vendor: c.vendor, User: "anna"}
		if err := svc.AddRcloneRemote(context.Background(), r, "pw"); err != nil {
			t.Fatal(err)
		}
		remote, _ := storedRemote(t, svc, "cloud")
		if remote["url"] != server+c.path || remote["nextcloud_chunk_size"] != c.chunks || remote["pass"] != "obscured-pw" {
			t.Errorf("vendor %q: remote = %v, want the path %s", c.vendor, remote, c.path)
		}
	}
}

func TestAPhoneConnectsWithAServerAddress(t *testing.T) {
	svc, _, _ := newConnectionSvc(t, nil)
	useFakeRclone(t, svc)
	for provider, path := range map[string]string{"nextcloud": annasFiles, "owncloud": "/remote.php/webdav/", "webdav": "/webdav/"} {
		server := nextcloudAt(t, path)
		got := connectPhone(t, svc, connectRequest{Provider: provider, Name: provider, Settings: map[string]string{"url": server, "user": "anna", "pass": "pw"}})
		if remote, _ := storedRemote(t, svc, provider); !strings.HasPrefix(got.Location, "rclone:"+provider+":") || remote["url"] != server+path {
			t.Errorf("%s at %s: remote = %v", provider, got.Location, remote)
		}
	}
}
