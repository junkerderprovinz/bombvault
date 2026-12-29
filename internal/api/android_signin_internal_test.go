package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/remotes"
)

func signInPhone(t *testing.T, svc *Service, provider, answer string, settings map[string]string) string {
	t.Helper()
	address, err := svc.startSignIn(signInRequest{Provider: provider, Settings: settings, Done: "Connected", Failed: "No"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.cancelSignIn("") })
	if phase, _ := svc.signInState(); phase != "waiting" {
		t.Fatalf("phase = %s before anybody signed in", phase)
	}
	resp, err := http.Get(address + answer) //nolint:gosec // G107: the address of the test's own server
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if phase, reason := svc.signInState(); phase != "waiting" {
			return strings.TrimSpace(phase + " " + reason)
		}
	}
	t.Fatal("the sign-in did not end")
	return ""
}

func TestASignInConnectsTheStorageItWasFor(t *testing.T) {
	svc, _, _ := newConnectionSvc(t, nil)
	useFakeRclone(t, svc)

	if got := signInPhone(t, svc, "zoho", "", map[string]string{"region": "eu"}); got != "done" {
		t.Fatalf("phase = %s", got)
	}
	if _, err := svc.connectRemote(context.Background(), connectRequest{Provider: "sharefile", Settings: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	if other, _ := storedRemote(t, svc, "sharefile"); other["token"] != "" {
		t.Fatalf("another storage got the token: %v", other)
	}
	got := connectPhone(t, svc, connectRequest{Provider: "zoho", Settings: map[string]string{}})

	if got.Location != "rclone:zoho:" {
		t.Fatalf("location = %q", got.Location)
	}
	remote, _ := storedRemote(t, svc, "zoho")
	if !strings.Contains(remote["token"], "signed-in-at-zoho") || remote["region"] != "eu" || remote["root_folder_id"] != "only-workspace" {
		t.Fatalf("remote = %v", remote)
	}
	if phase, _ := svc.signInState(); phase != "none" {
		t.Fatalf("phase = %s, want the token gone once it is stored", phase)
	}
}

func TestAStorageWithSeveralDrivesAsksWhichOne(t *testing.T) {
	svc, _, _ := newConnectionSvc(t, nil)
	useFakeRclone(t, svc)
	if got := signInPhone(t, svc, "onedrive", "", nil); got != "done" {
		t.Fatalf("phase = %s", got)
	}

	first := connectPhone(t, svc, connectRequest{Provider: "onedrive", Settings: map[string]string{}})
	if first.Question == nil || len(first.Question.Choices) != 2 {
		t.Fatalf("connection = %+v, want the drives to choose from", first)
	}
	second := connectPhone(t, svc, connectRequest{Provider: "onedrive", Settings: map[string]string{first.Question.Name: "team-drive"}})

	remote, _ := storedRemote(t, svc, "onedrive")
	if second.Location != "rclone:onedrive:" || remote["drive_id"] != "team-drive" {
		t.Fatalf("location = %q, remote = %v", second.Location, remote)
	}
}

func TestADeniedSignInSaysWhy(t *testing.T) {
	svc, _, _ := newConnectionSvc(t, nil)
	useFakeRclone(t, svc)

	if got := signInPhone(t, svc, "dropbox", "&error=access_denied", nil); !strings.HasPrefix(got, "failed ") || !strings.Contains(got, "access_denied") {
		t.Fatalf("phase = %s", got)
	}
	if _, err := svc.connectRemote(context.Background(), connectRequest{Provider: "dropbox", Settings: map[string]string{}}); err == nil {
		t.Fatal("a storage nobody signed into was connected")
	}
}

func TestAStorageIsNotConnectedBeforeTheSignInEnds(t *testing.T) {
	svc, _, _ := newConnectionSvc(t, nil)
	useFakeRclone(t, svc)
	if _, err := svc.startSignIn(signInRequest{Provider: "box"}); err != nil {
		t.Fatal(err)
	}
	defer svc.cancelSignIn("")

	if _, err := svc.connectRemote(context.Background(), connectRequest{Provider: "box", Settings: map[string]string{}}); err == nil {
		t.Fatal("the storage was connected while the browser was still open")
	}
}

func TestAServiceWithoutASignInPageIsNotOpened(t *testing.T) {
	svc, _, _ := newConnectionSvc(t, nil)
	useFakeRclone(t, svc)
	if _, err := svc.startSignIn(signInRequest{Provider: "mega"}); err == nil {
		t.Fatal("MEGA has no sign-in page")
	}
}

func TestTheAccountNameComesFromTheService(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer abc" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, `{"owner":{"user":{"displayName":"Anna"}}}`)
	}))
	defer srv.Close()
	call := accountCalls["onedrive"]
	call.url = srv.URL

	if name, err := askAccount(context.Background(), srv.Client(), call, `{"access_token":"abc"}`); err != nil || name != "Anna" {
		t.Fatalf("name = %q, err = %v", name, err)
	}
	if name, err := askAccount(context.Background(), srv.Client(), call, `{"access_token":"old"}`); err == nil || name != "" {
		t.Fatalf("a refused token gave %q", name)
	}
}

func TestTheNameOfAPCloudAccountIsAskedOnlyAtPCloud(t *testing.T) {
	for host, want := range map[string]string{
		"":                  "https://api.pcloud.com/userinfo",
		"api.pcloud.com":    "https://api.pcloud.com/userinfo",
		"eapi.pcloud.com":   "https://eapi.pcloud.com/userinfo",
		"example.org":       "https://api.pcloud.com/userinfo",
		"example.org/?x=":   "https://api.pcloud.com/userinfo",
		"a@eapi.pcloud.com": "https://api.pcloud.com/userinfo",
	} {
		call, ok := accountCallOf(remotes.Draft{Backend: "pcloud", Settings: map[string]string{"hostname": host}})
		if !ok || call.url != want {
			t.Errorf("with the host %q the name is asked at %q, want %q", host, call.url, want)
		}
	}
}
