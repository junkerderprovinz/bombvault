package api

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"testing"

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
