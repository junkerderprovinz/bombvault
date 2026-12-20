package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/remotes"
)

func TestAKeyOfAServiceOpensIt(t *testing.T) {
	for id, settings := range map[string]map[string]string{
		"fichier":    {"api_key": "ab12"},
		"dosya":      {"api_key": "ab12"},
		"gofile":     {"access_token": "ab12"},
		"pixeldrain": {"api_key": "ab12"},
		"quatrix":    {"host": "acme.quatrix.it", "api_key": "ab12"},
		"filescom":   {"site": "acme", "api_key": "ab12"},
		"shade":      {"drive_id": "d1", "api_key": "ab12"},
	} {
		t.Run(id, func(t *testing.T) {
			svc := newDraftSvc(t)

			got := connectPhone(t, svc, connectRequest{Provider: id, Settings: settings})

			if got.Location != "rclone:"+id+":" {
				t.Fatalf("location = %q", got.Location)
			}
			remote, _ := storedRemote(t, svc, id)
			for k, v := range settings {
				if remote[k] != v {
					t.Errorf("%s = %q, want %q", k, remote[k], v)
				}
			}
		})
	}
}

func TestAnAddressFromTheBrowserIsTakenAsAHost(t *testing.T) {
	svc := newDraftSvc(t)

	connectPhone(t, svc, connectRequest{Provider: "quatrix", Settings: map[string]string{"host": " https://acme.quatrix.it/ ", "api_key": "ab12"}})

	if remote, _ := storedRemote(t, svc, "quatrix"); remote["host"] != "acme.quatrix.it" {
		t.Fatalf("remote = %v", remote)
	}
}

func TestICloudAsksForTheCodeItSentToTheOtherDevice(t *testing.T) {
	svc := newDraftSvc(t)
	login := map[string]string{"apple_id": "anna@example.org", "password": "pw"}

	asked := connectPhone(t, svc, connectRequest{Provider: "icloud", Settings: login})
	if asked.Question == nil || asked.Question.Name != "config_2fa" || len(asked.Question.Choices) != 0 {
		t.Fatalf("connection = %+v, want the code asked for", asked)
	}

	login["config_2fa"] = "000000"
	if _, err := svc.connectRemote(context.Background(), connectRequest{Provider: "icloud", Settings: login}); err == nil {
		t.Fatal("a wrong code was taken")
	}
	login["config_2fa"] = "123456"
	got := connectPhone(t, svc, connectRequest{Provider: "icloud", Settings: login})

	if got.Location != "rclone:icloud:" {
		t.Fatalf("connection = %+v", got)
	}
	remote, _ := storedRemote(t, svc, "icloud")
	if remote["trust_token"] != "trusted-by-session-1" || remote["cookies"] != "c=1" || remote["password"] != "obscured-pw" {
		t.Errorf("remote = %v, want the session the code opened", remote)
	}
	if _, kept := remote["_auth_session"]; kept {
		t.Error("the sign-in that is over was kept")
	}
}

func TestICloudSendsAnotherCodeWhenAskedAgain(t *testing.T) {
	svc := newDraftSvc(t)
	req := connectRequest{Provider: "icloud", Settings: map[string]string{"apple_id": "anna@example.org", "password": "pw"}}
	connectPhone(t, svc, req)

	if got := connectPhone(t, svc, req); got.Question == nil || got.Question.Name != "config_2fa" {
		t.Fatalf("connection = %+v, want a fresh code asked for", got)
	}
}

func TestInternxtAsksForACodeOnlyWhenTheAccountHasOne(t *testing.T) {
	svc := newDraftSvc(t)
	login := map[string]string{"email": "coded@example.org", "pass": "pw"}

	asked := connectPhone(t, svc, connectRequest{Provider: "internxt", Settings: login})
	if asked.Question == nil || asked.Question.Name != "config_2fa" {
		t.Fatalf("connection = %+v, want the code asked for", asked)
	}
	login["config_2fa"] = "123456"
	connectPhone(t, svc, connectRequest{Provider: "internxt", Settings: login})

	remote, _ := storedRemote(t, svc, "internxt")
	if remote["token"] != `{"access_token":"for-coded@example.org-code-123456"}` {
		t.Fatalf("remote = %v", remote)
	}
}

func TestTheCodeOfAMegaAccountIsNotKept(t *testing.T) {
	svc := newDraftSvc(t)

	connectPhone(t, svc, connectRequest{Provider: "mega", Settings: map[string]string{"user": "anna@example.org", "pass": "pw", "2fa": "123456"}})

	remote, _ := storedRemote(t, svc, "mega")
	if _, kept := remote["2fa"]; kept || remote["session_id"] == "" {
		t.Fatalf("remote = %v, want the session and no code", remote)
	}
}

func TestSugarSyncTradesTheLoginAndForgetsThePassword(t *testing.T) {
	svc := newDraftSvc(t)

	connectPhone(t, svc, connectRequest{Provider: "sugarsync", Settings: map[string]string{"username": "anna@example.org", "password": "pw"}})

	remote, _ := storedRemote(t, svc, "sugarsync")
	if remote["refresh_token"] != "for-anna@example.org-obscured-pw" {
		t.Errorf("remote = %v, want the token the login was traded for", remote)
	}
	if _, kept := remote["password"]; kept {
		t.Error("the password was kept")
	}
}

func kDrives(t *testing.T, answer string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer signed-in-at-kdrive" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(srv.Close)
	was := kDriveList
	t.Cleanup(func() { kDriveList = was })
	kDriveList = srv.URL
}

func TestTheOnlyKDriveOfAnAccountIsTaken(t *testing.T) {
	kDrives(t, `{"result":"success","data":{"drives":[{"id":654321,"name":"Anna"}]}}`)
	svc := newDraftSvc(t)
	if got := signInPhone(t, svc, "kdrive", "", nil); got != "done" {
		t.Fatalf("phase = %s", got)
	}

	connectPhone(t, svc, connectRequest{Provider: "kdrive", Settings: map[string]string{}})

	if remote, _ := storedRemote(t, svc, "kdrive"); remote["drive_id"] != "654321" {
		t.Fatalf("remote = %v", remote)
	}
}

func TestAnAccountWithSeveralKDrivesIsAskedWhichOne(t *testing.T) {
	kDrives(t, `{"result":"success","data":{"drives":[{"id":1,"name":"Anna"},{"id":2,"name":"Work"}]}}`)
	svc := newDraftSvc(t)
	signInPhone(t, svc, "kdrive", "", nil)

	got := connectPhone(t, svc, connectRequest{Provider: "kdrive", Settings: map[string]string{}})

	want := &remotes.Question{Name: "drive_id", Choices: []remotes.Example{{Value: "1", Help: "Anna"}, {Value: "2", Help: "Work"}}}
	if !reflect.DeepEqual(got.Question, want) {
		t.Fatalf("question = %+v", got.Question)
	}
	connectPhone(t, svc, connectRequest{Provider: "kdrive", Settings: map[string]string{"drive_id": "2"}})
	if remote, _ := storedRemote(t, svc, "kdrive"); remote["drive_id"] != "2" {
		t.Fatalf("remote = %v", remote)
	}
}

func TestAKDriveTheServiceDoesNotListIsAskedFor(t *testing.T) {
	kDrives(t, `{"result":"error"}`)
	svc := newDraftSvc(t)
	signInPhone(t, svc, "kdrive", "", nil)

	got := connectPhone(t, svc, connectRequest{Provider: "kdrive", Settings: map[string]string{}})

	if got.Question == nil || got.Question.Name != "drive_id" || len(got.Question.Choices) != 0 {
		t.Fatalf("connection = %+v, want the number asked for", got)
	}
}

func TestTheServersPickerDoesNotListWhatOnlyThePhoneOffers(t *testing.T) {
	for _, p := range remotes.Providers() {
		if strings.Contains("dosya gofile kdrive premiumize", p.ID) {
			t.Errorf("%s is in the picker", p.ID)
		}
	}
}
