package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/junkerderprovinz/parleyport/kit/fortress"
)

// ownFortressID is the id svc goes by in its fortress.
func ownFortressID(t *testing.T, svc *Service) string {
	t.Helper()
	cfg, ok, err := svc.fortressMembership()
	if err != nil || !ok {
		t.Fatalf("no membership: %v", err)
	}
	return cfg.Identity.ID()
}

func lists(f *fortress.Fortress, id string) bool {
	for _, m := range f.Members() {
		if m.ID == id {
			return true
		}
	}
	return false
}

func TestSteppingOutKeepsThePlaceAndRejoiningTakesIt(t *testing.T) {
	svc, url, sec := fortressOnRelay(t)
	id := ownFortressID(t, svc)
	p := joinPlugin(t, url, sec)
	p.open(t)
	waitLong(t, "the plugin to list BombVault", func() bool { return online(p.f, id) })

	if err := svc.StepOutOfFortress(); err != nil {
		t.Fatal(err)
	}
	if svc.fortressNow() != nil {
		t.Fatal("the fortress stayed open after stepping out")
	}
	if v := viewOf(t, svc); !v.Joined || !v.SteppedOut {
		t.Fatalf("after stepping out the view says joined %v, stepped out %v", v.Joined, v.SteppedOut)
	}
	waitLong(t, "the plugin to stop listing BombVault", func() bool { return !lists(p.f, id) })
	if !svc.pairing().Active() {
		t.Fatal("the pairing in the fortress ended with stepping out")
	}

	restartFortress(t, svc)
	if svc.fortressNow() != nil || !viewOf(t, svc).SteppedOut {
		t.Fatal("a restart took BombVault back into the fortress it stepped out of")
	}

	if err := svc.RejoinFortress(); err != nil {
		t.Fatal(err)
	}
	if svc.fortressNow() == nil || viewOf(t, svc).SteppedOut {
		t.Fatal("rejoining left BombVault out of the fortress")
	}
	if got := ownFortressID(t, svc); got != id {
		t.Fatalf("BombVault came back as %s, it was %s", got, id)
	}
	waitLong(t, "the plugin to list BombVault again", func() bool { return online(p.f, id) })
}

func TestTheFortressCardStepsOutAndBackOnTheGroupsPhrase(t *testing.T) {
	in := newInstance(t, "cellar", strings.Repeat("a1", 32))
	words := createGroupPhrase(t, in)

	code, out := in.do(t, http.MethodPost, "/api/fortress/step-out", nil)
	if code != http.StatusOK || out["ok"] != true || out["steppedOut"] != true || out["joined"] != true {
		t.Fatalf("step out: %d %v", code, out)
	}
	if !in.svc.pairing().Active() || groupSecretOf(t, in) == nil {
		t.Fatal("stepping out of the fortress left the group")
	}
	if got, err := in.svc.fortressPhrase(); err != nil || got != words {
		t.Fatalf("after stepping out the fortress phrase is %q, %v", got, err)
	}
	if _, out := in.do(t, http.MethodPost, "/api/fortress/step-out", nil); out["code"] != "noFortress" {
		t.Fatalf("stepping out twice: %v", out)
	}

	code, out = in.do(t, http.MethodPost, "/api/fortress/rejoin", nil)
	if code != http.StatusOK || out["ok"] != true || out["steppedOut"] != false || in.svc.fortressNow() == nil {
		t.Fatalf("rejoin: %d %v", code, out)
	}
	if _, out := in.do(t, http.MethodPost, "/api/fortress/rejoin", nil); out["code"] != "inFortress" {
		t.Fatalf("rejoining while in: %v", out)
	}
}

func TestThePairingAnswersItsDirectCallsWhileSteppedOut(t *testing.T) {
	in := newInstance(t, "cellar", strings.Repeat("a1", 32))
	createGroupPhrase(t, in)
	if err := in.svc.StepOutOfFortress(); err != nil {
		t.Fatal(err)
	}
	want := httptest.NewRecorder()
	in.svc.pairing().ServeDirect(want, httptest.NewRequest(http.MethodPost, "/api/group/call", nil))
	if want.Code == http.StatusNotFound {
		t.Fatal("the pairing does not answer a direct call at all")
	}
	code, _ := in.do(t, http.MethodPost, "/api/group/call", nil)
	if code != want.Code {
		t.Fatalf("a direct call while stepped out is answered %d, the pairing answers %d", code, want.Code)
	}
}

func TestAnInstanceThatSteppedOutStaysOutWhenItsGroupMovesIntoAFortress(t *testing.T) {
	in := newInstance(t, "cellar", strings.Repeat("a1", 32))
	createGroupPhrase(t, in)
	if err := in.svc.StepOutOfFortress(); err != nil {
		t.Fatal(err)
	}
	words, sec := newPhrase(t)
	if err := (moveKeeper{in.svc}).Keep(sec); err != nil {
		t.Fatal(err)
	}
	waitLong(t, "the fortress phrase to be kept", func() bool {
		got, err := in.svc.fortressPhrase()
		return err == nil && got == words
	})
	// The keeper holds the door until it is done.
	waitLong(t, "the keeper to be done", func() bool {
		if !in.svc.house.door.TryLock() {
			return false
		}
		in.svc.house.door.Unlock()
		return true
	})
	if in.svc.fortressNow() != nil || !viewOf(t, in.svc).SteppedOut {
		t.Fatal("following the group took BombVault into the fortress it stepped out of")
	}
	if !in.svc.pairing().Following() {
		t.Fatal("the group did not follow into the fortress")
	}
}
