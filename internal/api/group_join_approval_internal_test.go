package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	kitmember "github.com/junkerderprovinz/parleyport/kit/member"
	"github.com/junkerderprovinz/parleyport/kit/relay"
)

// onOneRelay points every instance at a relay of the test's own.
func onOneRelay(t *testing.T, ins ...*instance) {
	t.Helper()
	rs := httptest.NewServer(relay.New())
	t.Cleanup(rs.Close)
	t.Cleanup(rs.CloseClientConnections)
	for _, in := range ins {
		if code, out := in.do(t, http.MethodPut, "/api/group/relay", map[string]any{"mode": "own", "url": rs.URL}); code != http.StatusOK || out["ok"] != true {
			t.Fatalf("set relay: %d %v", code, out)
		}
	}
}

// newGroupOn makes home a group of its own and returns its words: the way
// the Pairing page does, or with kind the way the window that adds an
// instance of kind does on a home outside a group.
func newGroupOn(t *testing.T, home *instance, kind string) string {
	t.Helper()
	code, out := home.do(t, http.MethodPost, "/api/group/phrase", map[string]any{"for": kind})
	words, _ := out["phrase"].(string)
	if code != http.StatusOK || len(strings.Fields(words)) != 12 {
		t.Fatalf("create phrase: %d %v", code, out)
	}
	return words
}

// showWordsFor shows home's words in the window that adds an instance of
// kind, as Add and Connect again do.
func showWordsFor(t *testing.T, home *instance, kind string) {
	t.Helper()
	if code, out := home.do(t, http.MethodPost, "/api/group/phrase/show", map[string]any{"password": testPassword, "for": kind}); code != http.StatusOK || out["ok"] != true {
		t.Fatalf("show: %d %v", code, out)
	}
}

func joinWith(t *testing.T, in *instance, words string) {
	t.Helper()
	if code, out := in.do(t, http.MethodPost, "/api/group/join", map[string]any{"phrase": words}); code != http.StatusOK || out["active"] != true {
		t.Fatalf("join: %d %v", code, out)
	}
}

func kitIDOf(t *testing.T, in *instance) string {
	t.Helper()
	return kitmember.ID(kitmember.KindInstance, in.memberKey(t))
}

// openCandidate reports whether home lists in as an instance it could plan.
func openCandidate(t *testing.T, home, in *instance) bool {
	t.Helper()
	_, out := home.do(t, http.MethodGet, "/api/nodes/candidates", nil)
	list, _ := out["candidates"].([]any)
	for _, c := range list {
		if m, _ := c.(map[string]any); m["memberId"] == in.id(t) && m["state"] == nodeOfferOpen {
			return true
		}
	}
	return false
}

func TestAServerThatJoinsWhileHomeShowsTheWordsToAddItBecomesACandidateWithoutApprovals(t *testing.T) {
	home := newInstance(t, "home", strings.Repeat("a1", 32))
	server := newInstance(t, "vps", strings.Repeat("c3", 32))
	server.svc.ServeNodeAPI(server.router)
	t.Cleanup(server.svc.CloseHomeLink)
	t.Cleanup(home.svc.CloseNodeLinks)
	onOneRelay(t, home, server)
	words := newGroupOn(t, home, "")
	showWordsFor(t, home, "server")

	joinWith(t, server, words)

	waitLong(t, "home to list the server as a candidate", func() bool { return openCandidate(t, home, server) })
	adoptMember(t, home, server)
}

func TestAnInstanceThatJoinsWhileNoWindowShowsTheWordsWaitsForApprovalOnBothSides(t *testing.T) {
	home := newInstance(t, "home", strings.Repeat("a1", 32))
	server := newInstance(t, "vps", strings.Repeat("c3", 32))
	onOneRelay(t, home, server)
	words := newGroupOn(t, home, "")

	joinWith(t, server, words)

	waitLong(t, "home to list the server as waiting", func() bool { return waitsOn(home, kitIDOf(t, server)) })
	waitLong(t, "the server to list home as waiting", func() bool { return waitsOn(server, kitIDOf(t, home)) })
	time.Sleep(3 * time.Second)
	if !waitsOn(home, kitIDOf(t, server)) || !waitsOn(server, kitIDOf(t, home)) {
		t.Error("an instance that joined with no window open was let in without anybody approving it")
	}
}

func TestASecondInstanceThatJoinsOnTheSameShowingWaitsForApproval(t *testing.T) {
	home := newInstance(t, "home", strings.Repeat("a1", 32))
	first := newInstance(t, "vps", strings.Repeat("c3", 32))
	second := newInstance(t, "stranger", strings.Repeat("d4", 32))
	onOneRelay(t, home, first, second)
	words := newGroupOn(t, home, "server")
	joinWith(t, first, words)
	waitLong(t, "home to let the first instance in", func() bool { return isMember(home, first.id(t)) })

	joinWith(t, second, words)

	waitLong(t, "home to list the second instance as waiting", func() bool { return waitsOn(home, kitIDOf(t, second)) })
	time.Sleep(3 * time.Second)
	if !waitsOn(home, kitIDOf(t, second)) {
		t.Error("home let in a second instance on words it showed to add one")
	}
	if !waitsOn(second, kitIDOf(t, home)) {
		t.Error("the second instance let home in, which never let it in")
	}
}

// pairedWith starts a group on home that other is an approved member of.
func pairedWith(t *testing.T, home, other *instance) string {
	t.Helper()
	words := newGroupOn(t, home, "")
	joinWith(t, other, words)
	approveEachOther(t, home, other)
	return words
}

func TestHomeLetsInItsInstanceAlthoughItsApprovalReachesTheOtherMembersToo(t *testing.T) {
	home := newInstance(t, "home", strings.Repeat("a1", 32))
	nas := newInstance(t, "nas", strings.Repeat("b2", 32))
	server := newInstance(t, "vps", strings.Repeat("c3", 32))
	server.svc.ServeNodeAPI(server.router)
	t.Cleanup(server.svc.CloseHomeLink)
	t.Cleanup(home.svc.CloseNodeLinks)
	onOneRelay(t, home, nas, server)
	words := pairedWith(t, home, nas)
	showWordsFor(t, home, "server")

	joinWith(t, server, words)

	waitLong(t, "home to list the server as a candidate", func() bool { return openCandidate(t, home, server) })
	adoptMember(t, home, server)
	if home.svc.expectingJoin() {
		t.Error("home still expects an instance after it adopted the one it showed the words to")
	}
}

func TestAnInstanceThatTwoMembersExpectLetsNeitherIn(t *testing.T) {
	home := newInstance(t, "home", strings.Repeat("a1", 32))
	nas := newInstance(t, "nas", strings.Repeat("b2", 32))
	server := newInstance(t, "vps", strings.Repeat("c3", 32))
	onOneRelay(t, home, nas, server)
	words := pairedWith(t, home, nas)
	showWordsFor(t, home, "server")
	showWordsFor(t, nas, "server")

	joinWith(t, server, words)

	waitLong(t, "both members to let the server in", func() bool {
		return waitsOn(server, kitIDOf(t, home)) && waitsOn(server, kitIDOf(t, nas))
	})
	time.Sleep(letInSettle + 3*time.Second)
	if !waitsOn(server, kitIDOf(t, home)) || !waitsOn(server, kitIDOf(t, nas)) {
		t.Error("an instance two members expected let one of them in without its owner")
	}
}

func TestAMemberThatApprovesAJoiningInstanceFirstCannotAdoptIt(t *testing.T) {
	home := newInstance(t, "home", strings.Repeat("a1", 32))
	// Named to come before home in the joining instance's list of members.
	attic := newInstance(t, "attic", strings.Repeat("b2", 32))
	server := newInstance(t, "vps", strings.Repeat("c3", 32))
	server.svc.ServeNodeAPI(server.router)
	t.Cleanup(server.svc.CloseHomeLink)
	t.Cleanup(home.svc.CloseNodeLinks)
	t.Cleanup(attic.svc.CloseNodeLinks)
	onOneRelay(t, home, attic, server)
	words := pairedWith(t, home, attic)
	showWordsFor(t, home, "server")

	joinWith(t, server, words)
	approveOn(t, attic, server)

	// Once home is in, the server learns attic from home's roster, so the
	// member list says nothing about which member the server let in itself.
	waitLong(t, "the server to let a member in", func() bool { return server.svc.joinedThrough.Load() != nil })
	if through := *server.svc.joinedThrough.Load(); through != home.id(t) {
		t.Errorf("the server let in %s, the member that raced home to approve it", through)
	}
	if _, out := attic.do(t, http.MethodPost, "/api/nodes", map[string]any{"memberId": server.id(t)}); out["ok"] == true {
		t.Fatal("a member that raced home to approve the server adopted it")
	}
	waitLong(t, "home to list the server as a candidate", func() bool { return openCandidate(t, home, server) })
	adoptMember(t, home, server)
}

func TestHomeExpectsNoInstanceOnceTheWindowThatShowedTheWordsCloses(t *testing.T) {
	home := newInstance(t, "home", strings.Repeat("a1", 32))
	server := newInstance(t, "vps", strings.Repeat("c3", 32))
	onOneRelay(t, home, server)
	words := newGroupOn(t, home, "")
	showWordsFor(t, home, "server")
	if !home.svc.expectingJoin() {
		t.Fatal("home expects no instance while the window shows its words")
	}

	if code, out := home.do(t, http.MethodDelete, "/api/group/phrase/show", nil); code != http.StatusOK || out["ok"] != true {
		t.Fatalf("close: %d %v", code, out)
	}
	joinWith(t, server, words)

	waitLong(t, "home to list the server as waiting", func() bool { return waitsOn(home, kitIDOf(t, server)) })
	time.Sleep(3 * time.Second)
	if !waitsOn(home, kitIDOf(t, server)) {
		t.Error("home let in an instance after the window that showed the words closed")
	}
}

func TestTheFortressWordsExpectAnInstanceOnlyWhenShownToAddOne(t *testing.T) {
	in := fortressInstance(t)
	words, _ := newPhrase(t)
	in.do(t, http.MethodPost, "/api/fortress/join", map[string]any{"phrase": words})

	if _, out := in.do(t, http.MethodPost, "/api/fortress/phrase/show", map[string]any{}); out["phrase"] != words {
		t.Fatalf("show: %v", out)
	}
	if in.svc.expectingJoin() {
		t.Error("the fortress words shown on the Pairing page made the instance expect one to join")
	}
	in.do(t, http.MethodPost, "/api/fortress/phrase/show", map[string]any{"for": "computer"})
	if !in.svc.expectingJoin() {
		t.Error("the fortress words shown to add a computer expect none")
	}
}

func TestOnlyTheSideThatApprovedListsTheOtherAsWaitedOnThere(t *testing.T) {
	home := newInstance(t, "home", strings.Repeat("a1", 32))
	pc := newInstance(t, "laptop", strings.Repeat("c3", 32))
	onOneRelay(t, home, pc)
	words := newGroupOn(t, home, "")
	joinWith(t, pc, words)
	waitLong(t, "home to list the laptop as waiting", func() bool { return waitsOn(home, kitIDOf(t, pc)) })
	waitLong(t, "the laptop to list home as waiting", func() bool { return waitsOn(pc, kitIDOf(t, home)) })

	if code, out := home.do(t, http.MethodPost, "/api/group/members/"+kitIDOf(t, pc)+"/approve", nil); code != http.StatusOK || out["ok"] != true {
		t.Fatalf("approve: %d %v", code, out)
	}

	waitLong(t, "home to wait for the laptop to approve it back", func() bool { return waitedOnThere(home, kitIDOf(t, pc)) })
	if !waitsOn(pc, kitIDOf(t, home)) {
		t.Error("the laptop does not list home as a device it still has to decide on")
	}
	if waitedOnThere(pc, kitIDOf(t, home)) {
		t.Error("the laptop says it waits for home although it approved nobody")
	}
}
