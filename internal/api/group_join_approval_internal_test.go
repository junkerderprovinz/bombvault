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
