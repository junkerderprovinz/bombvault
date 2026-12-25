package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/group"
	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/parleyport/kit/fortress"
	kitgroup "github.com/junkerderprovinz/parleyport/kit/group"
	kitmember "github.com/junkerderprovinz/parleyport/kit/member"
	"github.com/junkerderprovinz/parleyport/kit/phrase"
)

// reachable puts in on an address of its own, where a relay it serves answers.
func reachable(t *testing.T, in *instance) string {
	t.Helper()
	srv := httptest.NewServer(in.router)
	t.Cleanup(srv.Close)
	return srv.URL
}

func saveRelay(t *testing.T, in *instance, change map[string]any) {
	t.Helper()
	if _, out := in.do(t, http.MethodPut, "/api/group/relay", change); out["ok"] != true {
		t.Fatalf("save %v: %v", change, out)
	}
}

func follows(t *testing.T, in *instance) string {
	t.Helper()
	name, _ := relayState(t, in)["follows"].(string)
	return name
}

// announcedBy is the relay there says it serves, as here heard it.
func announcedBy(t *testing.T, here, there *instance) string {
	t.Helper()
	g := here.svc.pairing().Own()
	if f := here.svc.fortressNow(); f != nil && f.Pairing() != nil {
		g = f.Pairing()
	}
	want := kitmember.ID(kitmember.KindInstance, there.memberKey(t))
	for _, m := range g.Members() {
		if m.ID == want {
			return m.ServedRelay
		}
	}
	return ""
}

func TestTheAddressFromOutsideIsSavedOnItsOwnAndChecked(t *testing.T) {
	in := newInstance(t, "cellar", strings.Repeat("a1", 32))
	saveRelay(t, in, map[string]any{"url": "https://relay.example.org", "serve": true})
	saveRelay(t, in, map[string]any{"serveUrl": " tower.example.org/ "})

	got := relayState(t, in)
	if got["serveUrl"] != "https://tower.example.org" || got["url"] != "https://relay.example.org" || got["serve"] != true {
		t.Fatalf("relay = %v, want the address beside what was saved before", got)
	}
	for _, bad := range []string{"ftp://tower.example.org", "https://me:pw@tower.example.org"} {
		if _, out := in.do(t, http.MethodPut, "/api/group/relay", map[string]any{"serveUrl": bad}); out["ok"] != false || out["error"] == "" {
			t.Errorf("%q = %v, want a refusal", bad, out)
		}
	}
	saveRelay(t, in, map[string]any{"serveUrl": ""})
	if got := relayState(t, in); got["serveUrl"] != "" || got["serve"] != true {
		t.Fatalf("relay = %v, want the address cleared and the rest kept", got)
	}
}

func TestTheRelayIsAnnouncedAtTheAddressFromOutsideWhileServing(t *testing.T) {
	in := newInstance(t, "cellar", strings.Repeat("a1", 32))
	for _, c := range []struct {
		serve     bool
		url, want string
	}{
		{true, "https://tower.example.org", "https://tower.example.org/relay/connect"},
		{true, "https://example.org/tower", "https://example.org/tower/relay/connect"},
		{true, "wss://tower.example.org/relay/connect", "wss://tower.example.org/relay/connect"},
		{true, "", ""},
		{false, "https://tower.example.org", ""},
	} {
		saveRelay(t, in, map[string]any{"serve": c.serve, "serveUrl": c.url})
		g, err := in.st.GetGroupState()
		if err != nil {
			t.Fatal(err)
		}
		if got := in.svc.servedRelayURL(g); got != c.want {
			t.Errorf("serving %t at %q announces %q, want %q", c.serve, c.url, got, c.want)
		}
	}
}

func TestAPairedInstanceFollowsTheServedRelayUntilServingStops(t *testing.T) {
	a := newInstance(t, "cellar", strings.Repeat("a1", 32))
	b := newInstance(t, "attic", strings.Repeat("b2", 32))
	pairThroughRelay(t, a, b)
	at := reachable(t, a)

	saveRelay(t, a, map[string]any{"serve": true})
	time.Sleep(300 * time.Millisecond)
	if got := announcedBy(t, b, a); got != "" {
		t.Fatalf("without an address from outside attic heard of a relay at %q", got)
	}

	saveRelay(t, a, map[string]any{"serveUrl": at})
	waitLong(t, "attic to follow the relay cellar serves", func() bool { return follows(t, b) == "cellar" })
	if got := follows(t, a); got != "" {
		t.Errorf("cellar serves the relay and says it follows %q", got)
	}

	saveRelay(t, a, map[string]any{"serve": false})
	waitLong(t, "attic to go back to its own relay", func() bool { return follows(t, b) == "" && announcedBy(t, b, a) == "" })

	saveRelay(t, a, map[string]any{"serve": true})
	waitLong(t, "attic to follow again", func() bool { return follows(t, b) == "cellar" })
	saveRelay(t, a, map[string]any{"serveUrl": ""})
	waitLong(t, "attic to go back once the address is cleared", func() bool { return follows(t, b) == "" && announcedBy(t, b, a) == "" })
	waitLong(t, "both to see each other on their own relay", func() bool { return isMember(a, b.id(t)) && isMember(b, a.id(t)) })
}

// A phone that follows no served relay, like an app from before there was
// one, stays on the relay it knows.
func TestAMemberThatKnowsNothingOfServedRelaysStaysInReach(t *testing.T) {
	a, p, _ := phoneOnAGroup(t)
	saveRelay(t, a, map[string]any{"serve": true, "serveUrl": reachable(t, a)})
	waitLong(t, "cellar to be on the relay it serves", func() bool { return a.svc.relayServer().Len() > 0 })
	peerHello(t, p, a)
}

// peerHello is what in answers the phone at group.ProbePath. A saved relay
// makes the instance connect anew, so the first tries may not reach it.
func peerHello(t *testing.T, p *phone, in *instance) group.Hello {
	t.Helper()
	var h group.Hello
	waitLong(t, "the instance to answer the phone", func() bool {
		code, body := p.get(in, group.ProbePath)
		return code == http.StatusOK && json.Unmarshal(body, &h) == nil
	})
	return h
}

func TestThePhoneHearsWhichRelayTheInstanceServes(t *testing.T) {
	a, p, _ := phoneOnAGroup(t)
	at := reachable(t, a)
	if got := peerHello(t, p, a).ServedRelay; got != "" {
		t.Fatalf("before serving the hello names a relay at %q", got)
	}
	saveRelay(t, a, map[string]any{"serve": true, "serveUrl": at})
	if got, want := peerHello(t, p, a).ServedRelay, at+relayConnectPath; got != want {
		t.Fatalf("while serving the hello names %q, want %q", got, want)
	}
	saveRelay(t, a, map[string]any{"serve": false})
	if got := peerHello(t, p, a).ServedRelay; got != "" {
		t.Fatalf("after serving stopped the hello names %q", got)
	}
}

func TestAPhoneReachesTheInstanceOverTheRelayItServes(t *testing.T) {
	a, p, words := phoneOnAGroup(t)
	saveRelay(t, a, map[string]any{"serve": true, "serveUrl": reachable(t, a)})
	waitLong(t, "cellar to be on the relay it serves", func() bool { return a.svc.relayServer().Len() > 0 })
	sec, err := phrase.Decode(words)
	if err != nil {
		t.Fatal(err)
	}
	p.relayURL = peerHello(t, p, a).ServedRelay
	p.reconnect(group.Domain.GroupKey(sec), group.Domain.FrameKey(sec))
	waitLong(t, "the phone to reach cellar over the relay it serves", func() bool {
		code, _ := p.get(a, group.ProbePath)
		return code == http.StatusOK
	})
}

func TestTheDesktopAppServesNoRelay(t *testing.T) {
	in := newInstance(t, "laptop", strings.Repeat("a1", 32))
	saveRelay(t, in, map[string]any{"serve": true, "serveUrl": "https://laptop.example.org"})
	in.svc.SetPlatform(platform.Desktop{})

	if _, out := in.do(t, http.MethodPut, "/api/group/relay", map[string]any{"serve": true}); out["ok"] != false {
		t.Errorf("the desktop app took the switch: %v", out)
	}
	if got := relayState(t, in); got["serve"] != false || got["canServe"] != false {
		t.Errorf("relay = %v, want one that cannot serve", got)
	}
	g, _ := in.st.GetGroupState()
	if got := in.svc.servedRelayURL(g); got != "" {
		t.Errorf("the desktop app announces a relay at %q", got)
	}
}

func TestInAFortressThePairingAloneUsesTheServedRelay(t *testing.T) {
	a, b := pairedForAMove(t)
	words, sec := newPhrase(t)
	if _, out := a.do(t, http.MethodPost, "/api/fortress/join", map[string]any{"phrase": words}); out["ok"] != true {
		t.Fatalf("join = %v", out)
	}
	waitLong(t, "both to reach each other in the pairing of the fortress", func() bool {
		return inPairing(t, a, b) && inPairing(t, b, a)
	})

	saveRelay(t, a, map[string]any{"serve": true, "serveUrl": reachable(t, a)})
	waitLong(t, "attic to follow the relay cellar serves", func() bool { return follows(t, b) == "cellar" })
	if !a.svc.relayServer().Admit(fortress.Domain.GroupKey(sec)) {
		t.Error("the served relay turns the fortress away")
	}
	if _, other := newPhrase(t); a.svc.relayServer().Admit(fortress.Domain.GroupKey(other)) {
		t.Error("the served relay lets another fortress in")
	}
	if !a.svc.relayServer().Admit(group.Domain.GroupKey(sec)) {
		t.Error("the served relay turns its own pairing away")
	}

	learnHost(a.svc, "cellar.example.org")
	time.Sleep(300 * time.Millisecond)
	waitLong(t, "attic to follow after cellar's address changed", func() bool { return follows(t, b) == "cellar" })

	saveRelay(t, a, map[string]any{"serve": false})
	waitLong(t, "attic to go back to the relay of the fortress", func() bool { return follows(t, b) == "" && announcedBy(t, b, a) == "" })
	waitLong(t, "both to reach each other again", func() bool { return inPairing(t, a, b) && inPairing(t, b, a) })
}

// Under "own relay" the address of another instance may stand too. The
// fortress goes through that relay as the pairing does.
func TestAnInstanceMayUseAnotherOnesRelayForItsFortress(t *testing.T) {
	a, b := pairedForAMove(t)
	words, _ := newPhrase(t)
	at := reachable(t, a)
	saveRelay(t, a, map[string]any{"serve": true, "serveUrl": at})
	if _, out := a.do(t, http.MethodPost, "/api/fortress/join", map[string]any{"phrase": words}); out["ok"] != true {
		t.Fatalf("join = %v", out)
	}
	waitLong(t, "both to reach each other in the pairing of the fortress", func() bool {
		return inPairing(t, a, b) && inPairing(t, b, a)
	})

	saveRelay(t, b, map[string]any{"mode": "own", "url": at})
	waitLong(t, "the fortress of attic to be on the relay cellar serves", func() bool {
		f := b.svc.fortressNow()
		return f != nil && f.RelayConnected()
	})
}

// The kit decides whether a member follows. One whose owner switched its
// relay off must not be taken to another.
func TestAFortressMemberWithoutARelayFollowsNone(t *testing.T) {
	_, sec := newPhrase(t)
	id, err := kitmember.FromSeed(kitmember.KindInstance, []byte(strings.Repeat("s", 32)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := fortress.Open(fortress.Config{
		App: fortress.App{ID: "bombvault", Name: "BombVault", Version: "1"}, Secret: sec, Identity: id,
		Relay: kitgroup.RelayOff, Store: &memFortressStore{},
		Pairing: &fortress.Pairing{Group: kitgroup.Config{Store: &memFortressStore{}}, Serve: http.NotFoundHandler()},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	f.Pairing().SetSelf(kitgroup.Self{Name: "cellar", ServedRelay: "https://tower.example.org/relay/connect"})
	time.Sleep(300 * time.Millisecond)
	if got, _ := f.Pairing().Following(); got != "" {
		t.Errorf("a member without a relay follows %q", got)
	}
}
