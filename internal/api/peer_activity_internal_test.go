package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/keydeposit"
	"github.com/junkerderprovinz/bombvault/internal/progress"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestAMemberReadsWhatRunsHereOverTheGroup(t *testing.T) {
	h, _, _, _ := newMCPGateHandler(t)
	h.svc.peerActivity = h.activity
	h.progress = progress.NewStore()
	h.progress.Publish(progress.Event{Key: "container:nextcloud", Phase: "backup", Percent: 40, Active: true})

	status, body := h.svc.callPeer(context.Background(), peerCall{Method: http.MethodGet, Path: "/api/group/peer/activity"})
	if status != http.StatusOK {
		t.Fatalf("status %d: %s", status, body)
	}
	for _, want := range []string{`"runs":[]`, `"key":"container:nextcloud"`, `"next":[]`} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("answer %s lacks %s", body, want)
		}
	}
}

func TestAMemberReadsTheLookStoredHere(t *testing.T) {
	h, _, _, _ := newMCPGateHandler(t)
	if _, err := h.store.MutateSettings(func(s *store.Settings) error {
		s.DisplayPrefs = `{"bv-accent":"#ff7eb6","bv-theme":"light"}`
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	status, body := h.svc.callPeer(context.Background(), peerCall{Method: http.MethodGet, Path: "/api/group/peer/display-prefs"})
	if status != http.StatusOK {
		t.Fatalf("status %d: %s", status, body)
	}
	for _, want := range []string{`"bv-accent":"#ff7eb6"`, `"stored":true`} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("answer %s lacks %s", body, want)
		}
	}
}

func TestAPhoneOnTheInstancesPageSignsInWithoutThePassword(t *testing.T) {
	h, router, _, _ := newMCPGateHandler(t)
	h.svc.peerSession = h.phoneSession
	setPasswordOn(t, router, "correct horse")
	if _, err := h.store.CreateFleetPeer(store.FleetPeer{MemberID: "phone", Name: "Phone", Kind: "android", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	seed := pinPhoneKey(t, h, "phone")

	ask := func(sender, id string) (int, peerSessionResponse) {
		status, body := h.svc.callPeer(context.Background(), peerCall{
			Method: http.MethodPost,
			Path:   "/api/group/peer/session",
			Body:   sessionAsk(t, h, seed, id),
			Sender: sender,
		})
		var resp peerSessionResponse
		_ = json.Unmarshal(body, &resp)
		return status, resp
	}

	status, resp := ask("phone", "phone")
	if status != http.StatusOK || !resp.Needed || resp.Name != h.sessionCookieNameFor() {
		t.Fatalf("status %d, answer %+v", status, resp)
	}
	if !h.phoneSessionValid("phone", resp.Value) {
		t.Fatal("the session the phone got does not sign in")
	}

	if status, _ := ask("another-instance", "another-instance"); status != http.StatusForbidden {
		t.Fatalf("a member that is not a listed phone got status %d", status)
	}
	for _, sender := range []string{"another-instance", ""} {
		if status, resp := ask(sender, "phone"); status != http.StatusForbidden || resp.Value != "" {
			t.Fatalf("a call from %q that names the phone got status %d", sender, status)
		}
	}
}

func TestAPhoneNeedsNoSessionWhereThereIsNoPassword(t *testing.T) {
	h, _, _, _ := newMCPGateHandler(t)
	h.svc.peerSession = h.phoneSession
	if _, err := h.store.CreateFleetPeer(store.FleetPeer{MemberID: "phone", Name: "Phone", Kind: "android", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	seed := pinPhoneKey(t, h, "phone")
	status, body := h.svc.callPeer(context.Background(), peerCall{Method: http.MethodPost, Path: "/api/group/peer/session", Body: sessionAsk(t, h, seed, "phone"), Sender: "phone"})
	if status != http.StatusOK || !strings.Contains(string(body), `"needed":false`) {
		t.Fatalf("status %d: %s", status, body)
	}
}

// pinPhoneKey gives phone a signing key and pins it on h's instance, as the
// first call the phone answers would.
func pinPhoneKey(t *testing.T, h *Handler, phone string) []byte {
	t.Helper()
	seed, err := keydeposit.NewOwnerSeed()
	if err != nil {
		t.Fatal(err)
	}
	if err := h.store.PinMemberKey(phone, keydeposit.OwnerKey(seed)); err != nil {
		t.Fatal(err)
	}
	return seed
}

// sessionAsk is a phone's signed ask for a session on h's instance.
func sessionAsk(t *testing.T, h *Handler, seed []byte, phone string) []byte {
	t.Helper()
	g, err := h.store.GetGroupState()
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now().UnixMilli()
	claim := keydeposit.Claim{Action: keydeposit.ProofSession, OwnerID: phone, KeeperID: g.InstanceID, Counter: at, Deposit: callPayload(phone)}
	b, err := json.Marshal(map[string]any{"instanceId": phone, "key": keydeposit.OwnerKey(seed), "counter": at, "proof": keydeposit.Prove(seed, claim)})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestAMemberCancelsTheBackupRunningHere(t *testing.T) {
	h, _, _, _ := newMCPGateHandler(t)
	cancelled := false
	h.svc.cancelMu.Lock()
	h.svc.backupCancels = map[string]context.CancelFunc{"container:nextcloud": func() { cancelled = true }}
	h.svc.backupCtxs = map[string]context.Context{"container:nextcloud": context.Background()}
	h.svc.cancelMu.Unlock()

	status, body := h.svc.callPeer(context.Background(), peerCall{Method: http.MethodPost, Path: "/api/group/peer/cancel", Body: []byte(`{"key":"container:nextcloud"}`)})
	if status != http.StatusOK || !strings.Contains(string(body), `"cancelled":true`) || !cancelled {
		t.Fatalf("status %d: %s, cancelled %v", status, body, cancelled)
	}
	status, body = h.svc.callPeer(context.Background(), peerCall{Method: http.MethodPost, Path: "/api/group/peer/cancel", Body: []byte(`{"key":"container:gone"}`)})
	if status != http.StatusOK || !strings.Contains(string(body), `"cancelled":false`) {
		t.Fatalf("status %d: %s", status, body)
	}
}

func TestAMemberStartsOnlyTheJobsItKnows(t *testing.T) {
	h, _, _, _ := newMCPGateHandler(t)
	status, body := h.svc.callPeer(context.Background(), peerCall{Method: http.MethodPost, Path: "/api/group/peer/run/shell"})
	if status != http.StatusBadRequest || !strings.Contains(string(body), "unknown job") {
		t.Fatalf("status %d: %s", status, body)
	}
}

func TestAMemberStartsAContainerOrVMOnlyByAValidName(t *testing.T) {
	h, _, _, _ := newMCPGateHandler(t)
	for _, c := range []struct{ job, body string }{
		{"container", `{"name":""}`},
		{"container", `{"name":"../etc"}`},
		{"vm", `{"name":""}`},
		{"vm", `{"name":"-x"}`},
	} {
		status, body := h.svc.callPeer(context.Background(), peerCall{Method: http.MethodPost, Path: "/api/group/peer/run/" + c.job, Body: []byte(c.body)})
		if status != http.StatusBadRequest || !strings.Contains(string(body), "invalid name") {
			t.Errorf("%s %q: status %d: %s", c.job, c.body, status, body)
		}
	}
}

func TestAMemberStartsAFolderJobOnlyByTheNameOfAFileSet(t *testing.T) {
	h, _, _, _ := newMCPGateHandler(t)
	for _, body := range []string{`{"name":""}`, `{"name":"missing"}`} {
		status, answer := h.svc.callPeer(context.Background(), peerCall{Method: http.MethodPost, Path: "/api/group/peer/run/files", Body: []byte(body)})
		if status != http.StatusNotFound || !strings.Contains(string(answer), "no such folder job") {
			t.Errorf("%s: status %d: %s", body, status, answer)
		}
	}
}
