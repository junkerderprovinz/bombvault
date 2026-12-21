package api

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/group"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

func phoneReceiverCall(in *instance, sender, kind string) (int, []byte) {
	return in.svc.callPeer(context.Background(), peerCall{Method: http.MethodPost, Path: "/api/group/peer/phone-receiver", Body: []byte(`{}`), Sender: sender, Kind: kind})
}

func listPhone(t *testing.T, in *instance, id string, enabled bool) {
	t.Helper()
	if _, err := in.st.CreateFleetPeer(store.FleetPeer{MemberID: id, Name: "Pixel", Kind: "android", Enabled: enabled}); err != nil {
		t.Fatal(err)
	}
}

func TestAListedPhoneGetsALoginOnTheReceiver(t *testing.T) {
	attic := newInstance(t, "attic", strings.Repeat("b2", 32))
	runReceiver(t, attic)
	listPhone(t, attic, "phone", true)

	status, body := phoneReceiverCall(attic, "phone", group.KindPhone)
	var out struct {
		OK       bool   `json:"ok"`
		Host     string `json:"host"`
		Port     int    `json:"port"`
		User     string `json:"user"`
		Password string `json:"password"`
	}
	if err := json.Unmarshal(body, &out); err != nil || status != http.StatusOK || !out.OK {
		t.Fatalf("status %d: %s", status, body)
	}
	if out.Host != "192.168.1.20" || out.Port != 8001 || out.User == "" || out.Password == "" {
		t.Fatalf("login = %+v", out)
	}
	if _, ok, err := attic.st.GetReceiverLogin("phone"); err != nil || !ok {
		t.Fatalf("the receiver keeps no login for the phone: %v", err)
	}

	_, again := phoneReceiverCall(attic, "phone", group.KindPhone)
	if !bytes.Contains(again, []byte(out.Password)) {
		t.Fatalf("a second ask must return the same login: %s", again)
	}
}

func TestAPhoneNobodyListsGetsNoLogin(t *testing.T) {
	attic := newInstance(t, "attic", strings.Repeat("b2", 32))
	runReceiver(t, attic)
	listPhone(t, attic, "off", false)
	listPhone(t, attic, "phone", true)

	for _, c := range []struct{ sender, kind string }{
		{"stranger", group.KindPhone},
		{"off", group.KindPhone},
		{"phone", ""},
	} {
		status, body := phoneReceiverCall(attic, c.sender, c.kind)
		if status == http.StatusOK || bytes.Contains(body, []byte("password")) {
			t.Errorf("%+v: status %d: %s", c, status, body)
		}
	}
	if logins, err := attic.st.ListReceiverLogins(); err != nil || len(logins) != 0 {
		t.Fatalf("logins after refused asks = %v, %v", logins, err)
	}
}

func TestAPhoneReceiverLoginLeavesNoSecretInTheLog(t *testing.T) {
	attic := newInstance(t, "attic", strings.Repeat("b2", 32))
	runReceiver(t, attic)
	listPhone(t, attic, "phone", true)
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	_, body := phoneReceiverCall(attic, "phone", group.KindPhone)
	var out struct {
		Password string `json:"password"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.Password == "" {
		t.Fatalf("answer %s: %v", body, err)
	}
	if bytes.Contains(logged.Bytes(), []byte(out.Password)) {
		t.Fatalf("the log carries the password: %s", logged.String())
	}
}

func TestAPhoneGetsNoLoginWithoutAReceiver(t *testing.T) {
	attic := newInstance(t, "attic", strings.Repeat("b2", 32))
	listPhone(t, attic, "phone", true)
	status, body := phoneReceiverCall(attic, "phone", group.KindPhone)
	if status != http.StatusNotFound {
		t.Fatalf("status %d: %s", status, body)
	}
}

type phoneLogin struct {
	User     string `json:"user"`
	Password string `json:"password"`
}

func phoneLoginOn(t *testing.T, in *instance, id string) phoneLogin {
	t.Helper()
	status, body := phoneReceiverCall(in, id, group.KindPhone)
	var out phoneLogin
	if err := json.Unmarshal(body, &out); err != nil || status != http.StatusOK || out.User == "" || out.Password == "" {
		t.Fatalf("login of %s: status %d: %s", id, status, body)
	}
	return out
}

// receiverLetsIn reports whether the htpasswd file of the receiver in runs
// names user.
func receiverLetsIn(t *testing.T, in *instance, user string) bool {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(in.svc.cfg.HostMountRoot, "restic", htpasswdName))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Contains("\n"+string(raw), "\n"+user+":")
}

func TestARemovedPhoneLosesItsReceiverLoginAndKeepsItsBackups(t *testing.T) {
	for name, remove := range map[string]func(*testing.T, *instance) string{
		"its card": func(t *testing.T, in *instance) string {
			rows, err := in.st.ListFleetPeers()
			if err != nil {
				t.Fatal(err)
			}
			return "/api/fleet/peers/" + rows[0].ID
		},
		"the member": func(*testing.T, *instance) string { return "/api/group/members/phone" },
	} {
		t.Run(name, func(t *testing.T) {
			attic := newInstance(t, "attic", strings.Repeat("b2", 32))
			runReceiver(t, attic)
			listPhone(t, attic, "phone", true)
			login := phoneLoginOn(t, attic, "phone")
			backup := filepath.Join(attic.svc.cfg.HostMountRoot, "restic", login.User, "BombVault", "config")
			if err := os.MkdirAll(filepath.Dir(backup), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(backup, []byte("repository"), 0o600); err != nil {
				t.Fatal(err)
			}

			if code, out := attic.do(t, http.MethodDelete, remove(t, attic), nil); code != http.StatusOK || out["ok"] != true {
				t.Fatalf("remove: %d %v", code, out)
			}

			if receiverLetsIn(t, attic, login.User) {
				t.Error("the receiver still lets the phone in")
			}
			if logins, err := attic.st.ListReceiverLogins(); err != nil || len(logins) != 0 {
				t.Errorf("logins = %v, %v", logins, err)
			}
			if _, err := os.Stat(backup); err != nil {
				t.Errorf("the backups of the phone: %v", err)
			}
			if status, body := phoneReceiverCall(attic, "phone", group.KindPhone); status == http.StatusOK {
				t.Errorf("a removed phone got a login: %s", body)
			}
		})
	}
}

func TestAPhoneTakenOutOfTheGroupLosesItsReceiverLogin(t *testing.T) {
	tower := newInstance(t, "tower", strings.Repeat("a1", 32))
	attic := newInstance(t, "attic", strings.Repeat("b2", 32))
	runReceiver(t, attic)
	words, relayURL := groupOf(t, tower, attic)
	for name, by := range map[string]*instance{"attic": attic, "tower": tower} {
		ph := joinPhone(t, relayURL, words, attic)
		for deadline := time.Now().Add(10 * time.Second); !isMember(tower, ph.id); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("tower never saw the phone")
			}
		}
		status, body := ph.ask(attic.id(t), ph.id, "/api/group/peer/phone-receiver", []byte(`{}`))
		var login phoneLogin
		if err := json.Unmarshal(body, &login); err != nil || status != http.StatusOK || !receiverLetsIn(t, attic, login.User) {
			t.Fatalf("setup: %d %s %v", status, body, err)
		}

		if code, out := by.do(t, http.MethodPost, "/api/group/members/"+ph.ident.ID()+"/refuse", nil); code != http.StatusOK || out["ok"] != true {
			t.Fatalf("refuse: %d %v", code, out)
		}

		for deadline := time.Now().Add(10 * time.Second); receiverLetsIn(t, attic, login.User); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("%s is still let in after %s took the phone out", login.User, name)
			}
		}
	}
}

func TestLeavingTheGroupEndsTheReceiverLoginsOfItsPhones(t *testing.T) {
	attic := newInstance(t, "attic", strings.Repeat("b2", 32))
	runReceiver(t, attic)
	listPhone(t, attic, "phone", true)
	listPhone(t, attic, "drawer", true)
	phone, drawer := phoneLoginOn(t, attic, "phone"), phoneLoginOn(t, attic, "drawer")
	rows, err := attic.st.ListFleetPeers()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range rows {
		if p.MemberID == "drawer" {
			p.Enabled = false
			if err := attic.st.UpdateFleetPeer(p); err != nil {
				t.Fatal(err)
			}
		}
	}
	rs, _, err := attic.st.GetReceiverServer()
	if err != nil {
		t.Fatal(err)
	}
	tower, _, err := attic.svc.issueReceiverLogin(context.Background(), rs, "tower", "tower")
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(attic.svc.cfg.HostMountRoot, "restic", phone.User, "BombVault", "config")
	if err := os.MkdirAll(filepath.Dir(backup), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backup, []byte("repository"), 0o600); err != nil {
		t.Fatal(err)
	}

	if code, out := attic.do(t, http.MethodDelete, "/api/group", nil); code != http.StatusOK || out["ok"] == false {
		t.Fatalf("leave: %d %v", code, out)
	}

	for _, user := range []string{phone.User, drawer.User} {
		if receiverLetsIn(t, attic, user) {
			t.Errorf("the receiver still lets %s in", user)
		}
	}
	if !receiverLetsIn(t, attic, tower) {
		t.Error("the instance sending to the receiver lost its login")
	}
	if _, err := os.Stat(backup); err != nil {
		t.Errorf("the backups of the phone: %v", err)
	}
	users, err := attic.st.ReceiverUsers()
	if err != nil || users["phone"] != phone.User || users["drawer"] != drawer.User {
		t.Errorf("reserved users = %v, %v", users, err)
	}
}

func TestAPhoneLetInAgainGetsItsFolderBack(t *testing.T) {
	for name, end := range map[string]func(*testing.T, *instance){
		"revoked": func(t *testing.T, in *instance) {
			if err := in.svc.RevokeReceiverLogin(context.Background(), "phone"); err != nil {
				t.Fatal(err)
			}
		},
		"the receiver is set up anew": func(t *testing.T, in *instance) {
			if err := in.st.DeleteReceiverServer(); err != nil {
				t.Fatal(err)
			}
			if err := in.st.SaveReceiverServer(store.ReceiverServer{ContainerName: "rest-server", Folder: "restic", Port: 8001, User: "outsider", Host: "192.168.1.21"}); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			attic := newInstance(t, "attic", strings.Repeat("b2", 32))
			runReceiver(t, attic)
			listPhone(t, attic, "phone", true)
			first := phoneLoginOn(t, attic, "phone")

			end(t, attic)
			listPhone(t, attic, "another", true)
			other := phoneLoginOn(t, attic, "another")
			rows, err := attic.st.ListFleetPeers()
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range rows {
				if p.Name = "Pixel 9"; p.MemberID == "phone" {
					if err := attic.st.UpdateFleetPeer(p); err != nil {
						t.Fatal(err)
					}
				}
			}
			again := phoneLoginOn(t, attic, "phone")

			if again.User != first.User || again.Password == first.Password {
				t.Errorf("login = %+v after %+v, want the same user with a new password", again, first)
			}
			if other.User == first.User {
				t.Errorf("another phone got the folder of the first, %s", other.User)
			}
			if !receiverLetsIn(t, attic, again.User) {
				t.Error("the receiver does not know the new login")
			}
		})
	}
}
