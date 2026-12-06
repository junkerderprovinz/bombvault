package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/group"
	"github.com/junkerderprovinz/bombvault/internal/keydeposit"
	"github.com/junkerderprovinz/bombvault/internal/nodelink"
	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/parleyport/kit/relay"
)

// phraseNode is an instance in node mode that joined home's group with the
// phrase.
func phraseNode(t *testing.T, home *instance, name, appKey string) *instance {
	t.Helper()
	node := newInstance(t, name, appKey)
	node.svc.cfg.Mode = config.ModeNode
	t.Cleanup(node.svc.CloseHomeLink)
	pairThroughRelay(t, home, node)
	return node
}

// candidate is how home lists member id among the instances it could plan.
func candidate(t *testing.T, home *instance, id string) map[string]any {
	t.Helper()
	code, out := home.do(t, http.MethodGet, "/api/nodes/candidates", nil)
	if code != http.StatusOK || out["ok"] != true {
		t.Fatalf("candidates = %d %v", code, out)
	}
	list, _ := out["candidates"].([]any)
	for _, c := range list {
		if m, _ := c.(map[string]any); m["memberId"] == id {
			return m
		}
	}
	t.Fatalf("candidates %v do not list %s", list, id)
	return nil
}

// adoptMember has home plan member, as Add node does, and returns the id of
// the node.
func adoptMember(t *testing.T, home, member *instance) string {
	t.Helper()
	code, out := home.do(t, http.MethodPost, "/api/nodes", map[string]any{"memberId": member.id(t)})
	if code != http.StatusOK || out["ok"] != true {
		t.Fatalf("adopt = %d %v", code, out)
	}
	view, _ := out["node"].(map[string]any)
	id, _ := view["id"].(string)
	eventually(t, "home to take the node on over their link", func() bool {
		n, err := home.st.GetNode(id)
		return err == nil && n.AdoptedAt != 0
	})
	return id
}

func TestHomeAdoptsAMemberOfItsGroupAsANode(t *testing.T) {
	home := homeWithRelay(t)
	node := phraseNode(t, home, "vps", strings.Repeat("c3", 32))
	if c := candidate(t, home, node.id(t)); c["state"] != nodeOfferOpen || c["name"] != "vps" || c["deployment"] != "container" {
		t.Fatalf("candidate = %v", c)
	}

	id := adoptMember(t, home, node)

	link, err := node.st.GetNodeLink()
	if err != nil || link.HomeID != home.id(t) || link.AdoptedAt == 0 {
		t.Fatalf("the node's link = %+v, %v", link, err)
	}
	n, err := home.st.GetNode(id)
	if err != nil || n.MemberID != node.id(t) || n.Name != "vps" {
		t.Fatalf("home's node = %+v, %v", n, err)
	}
	kept, err := home.svc.nodeAppKey(n)
	if err != nil {
		t.Fatal(err)
	}
	own, err := node.svc.nodeKey()
	if err != nil || kept != own {
		t.Errorf("home keeps %q, the node goes by %q (%v)", kept, own, err)
	}
	if kept == node.appKey {
		t.Error("the node handed home its APP_KEY")
	}
	if got, _ := node.svc.backupKey(); got != own {
		t.Errorf("the node backs up under %q, want its node key", got)
	}
	if want, _ := nodelink.NodeID(own); want != id {
		t.Errorf("the node goes by %s on its link, home by %s", want, id)
	}

	_, out := home.do(t, http.MethodGet, "/api/nodes", nil)
	listed, _ := json.Marshal(out)
	if !bytes.Contains(listed, []byte(`"paired":"phrase"`)) || !bytes.Contains(listed, []byte(`"memberId":"`+node.id(t)+`"`)) {
		t.Errorf("list = %s", listed)
	}
	if code, out := home.do(t, http.MethodPost, "/api/nodes/"+id+"/compose", nil); code != http.StatusConflict || out["code"] != codeNodeByPhrase {
		t.Errorf("compose values of a node adopted through the group = %d %v", code, out)
	}
	if c := candidate(t, home, node.id(t)); c["state"] != nodeOfferYours {
		t.Errorf("candidate once adopted = %v", c)
	}

	if code, out := home.do(t, http.MethodDelete, "/api/nodes/"+id, nil); code != http.StatusOK || out["told"] != true {
		t.Fatalf("release = %d %v", code, out)
	}
	if link, _ := node.st.GetNodeLink(); link.ReleasedAt == 0 {
		t.Errorf("the node did not hear it was let go: %+v", link)
	}
	if c := candidate(t, home, node.id(t)); c["state"] != nodeOfferOpen {
		t.Errorf("candidate once let go = %v", c)
	}
}

func TestAComputerIsPlannedOnlyByTheServerItsOwnerChose(t *testing.T) {
	home := homeWithRelay(t)
	node := phraseNode(t, home, "laptop", strings.Repeat("c3", 32))
	node.svc.SetPlatform(platform.Desktop{})
	if c := candidate(t, home, node.id(t)); c["state"] != nodeOfferConsent || c["deployment"] != "desktop" {
		t.Fatalf("candidate before the owner said yes = %v", c)
	}
	if _, out := home.do(t, http.MethodPost, "/api/nodes", map[string]any{"memberId": node.id(t)}); out["ok"] != false || out["code"] != nodeOfferConsent {
		t.Fatalf("adopt before the owner said yes = %v", out)
	}
	if nodes, _ := home.st.ListNodes(); len(nodes) != 0 {
		t.Fatalf("home keeps %+v", nodes)
	}

	if code, out := node.do(t, http.MethodPut, "/api/node/planner", map[string]any{"memberId": "nobody"}); code != http.StatusBadRequest {
		t.Errorf("a planner outside the group = %d %v", code, out)
	}
	if code, out := node.do(t, http.MethodPut, "/api/node/planner", map[string]any{"memberId": home.id(t)}); code != http.StatusOK || out["ok"] != true {
		t.Fatalf("let home plan = %d %v", code, out)
	}
	if _, out := node.do(t, http.MethodGet, "/api/node/home", nil); out["plannerId"] != home.id(t) || out["deployment"] != "desktop" || out["mode"] != "node" {
		t.Errorf("the node's view = %v", out)
	}
	if c := candidate(t, home, node.id(t)); c["state"] != nodeOfferOpen {
		t.Fatalf("candidate once the owner said yes = %v", c)
	}
	adoptMember(t, home, node)
	if _, out := node.do(t, http.MethodGet, "/api/node/home", nil); out["homeId"] != home.id(t) || out["paired"] != "phrase" || out["adoptedAt"] == float64(0) {
		t.Errorf("the node's view once adopted = %v", out)
	}
}

func TestAnInstanceThatRunsOnItsOwnIsNoNodeToAdopt(t *testing.T) {
	home := homeWithRelay(t)
	other := newInstance(t, "cellar", strings.Repeat("c3", 32))
	pairThroughRelay(t, home, other)
	if c := candidate(t, home, other.id(t)); c["state"] != nodeOfferStandalone {
		t.Fatalf("candidate = %v", c)
	}
	if _, out := home.do(t, http.MethodPost, "/api/nodes", map[string]any{"memberId": other.id(t)}); out["ok"] != false || out["code"] != nodeOfferStandalone {
		t.Fatalf("adopt = %v", out)
	}
	if link, _ := other.st.GetNodeLink(); link.HomeID != "" || len(link.KeyEnc) != 0 {
		t.Errorf("the instance took a home: %+v", link)
	}
}

func TestAdoptingANodeNeedsAMemberButNoLoginPassword(t *testing.T) {
	home := homeWithRelay(t)
	if code, out := home.do(t, http.MethodPost, "/api/nodes", map[string]any{"name": "vps"}); code != http.StatusBadRequest {
		t.Errorf("a node without a member = %d %v", code, out)
	}
	if code, out := home.do(t, http.MethodPost, "/api/nodes", map[string]any{"memberId": "m1", "name": "a\nb"}); code != http.StatusBadRequest {
		t.Errorf("a name over two lines = %d %v", code, out)
	}
	removePasswordOn(t, home.router, home.session, testPassword)
	home.session = ""
	if code, out := home.do(t, http.MethodPost, "/api/nodes", map[string]any{"memberId": "m1"}); code != http.StatusOK || out["ok"] != false || out["code"] != "member-gone" {
		t.Errorf("a member out of reach without a login password = %d %v", code, out)
	}
}

// askToAdopt sends node home's signed ask to become its node, as the group
// would deliver it, and returns the node's answer.
func askToAdopt(t *testing.T, home, node *instance, ask nodeJoinAsk) (int, map[string]any) {
	t.Helper()
	if err := node.st.PinMemberKey(home.id(t), home.memberKey(t)); err != nil {
		t.Fatal(err)
	}
	p, err := home.svc.signCall(keydeposit.ProofNodeJoin, node.id(t), ask.payload())
	if err != nil {
		t.Fatal(err)
	}
	ask.peerProof = p
	body, _ := json.Marshal(ask)
	r := httptest.NewRequest(http.MethodPost, nodeJoinPeerPath, bytes.NewReader(body))
	r = r.WithContext(group.WithSender(r.Context(), group.Sender{ID: home.id(t)}))
	w := httptest.NewRecorder()
	node.svc.servePeer(w, r)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestANodeHandsItsKeyToOneHomeAndTurnsAnotherAway(t *testing.T) {
	rs := httptest.NewServer(relay.New())
	t.Cleanup(rs.Close)
	a := newInstance(t, "cellar", strings.Repeat("a1", 32))
	b := newInstance(t, "attic", strings.Repeat("b2", 32))
	node := newInstance(t, "vps", strings.Repeat("c3", 32))
	node.svc.cfg.Mode = config.ModeNode
	t.Cleanup(node.svc.CloseHomeLink)
	ask := nodeJoinAsk{Relay: "own", URL: rs.URL}

	if _, out := askToAdopt(t, a, node, nodeJoinAsk{Relay: "off"}); out["ok"] != false {
		t.Errorf("a home without a relay = %v", out)
	}
	_, first := askToAdopt(t, a, node, ask)
	key, _ := first["key"].(string)
	if first["ok"] != true || len(key) != 64 || key == node.appKey {
		t.Fatalf("first home = %v", first)
	}
	if _, out := askToAdopt(t, b, node, ask); out["ok"] != false || out["code"] != nodeOfferTaken {
		t.Errorf("another home = %v", out)
	}
	if _, again := askToAdopt(t, a, node, ask); again["ok"] != true || again["key"] != key {
		t.Errorf("the same home again = %v, want the key it has", again)
	}
}

func TestHomeReplacesALostNodeWithAMemberThatTakesOverItsKey(t *testing.T) {
	p := locationPlaced(t)
	oldKey := p.compose["APP_KEY"]
	fresh := newInstance(t, "vps-new", strings.Repeat("c3", 32))
	fresh.svc.cfg.Mode = config.ModeNode
	fresh.svc.engine = p.repos
	removePasswordOn(t, fresh.router, fresh.session, testPassword)
	fresh.svc.ServeNodeAPI(NewHandler(fresh.svc.cfg, fresh.st, nil, fresh.svc, nil, nil).Router())
	t.Cleanup(fresh.svc.CloseHomeLink)
	pairThroughRelay(t, p.home, fresh)

	if _, out := p.home.do(t, http.MethodPost, "/api/nodes/"+p.id+"/replace", map[string]any{"memberId": fresh.id(t)}); out["ok"] != false || out["code"] != codeNodeStillThere {
		t.Fatalf("replace while the node is there = %v", out)
	}
	link, _ := p.home.svc.nodeLinkOf(p.id)
	p.node.svc.CloseHomeLink()
	eventually(t, "home to see the node away", func() bool { return !link.Online() })

	if code, out := p.home.do(t, http.MethodPost, "/api/nodes/"+p.id+"/replace", map[string]any{"memberId": fresh.id(t)}); code != http.StatusOK || out["ok"] != true {
		t.Fatalf("replace = %d %v", code, out)
	}
	eventually(t, "the member to be adopted and placed as the node", func() bool {
		n, err := p.home.st.GetNode(p.id)
		kept, _ := fresh.st.NodePlacements()
		return err == nil && !n.AdoptionDue && !n.PlacementDue && len(kept) == len(nodeDomains)
	})
	if got, _ := fresh.svc.backupKey(); got != oldKey {
		t.Errorf("the member backs up under %q, want the lost node's key", got)
	}
	if n, _ := p.home.st.GetNode(p.id); n.MemberID != fresh.id(t) {
		t.Errorf("home's node = %+v", n)
	}
	if code, out := p.home.do(t, http.MethodPost, "/api/nodes/"+p.id+"/compose", nil); code != http.StatusConflict {
		t.Errorf("compose values once replaced through the group = %d %v", code, out)
	}
}

func TestANodeAdoptedThroughTheGroupReachesHomeAgainAfterARestart(t *testing.T) {
	home := homeWithRelay(t)
	node := phraseNode(t, home, "vps", strings.Repeat("c3", 32))
	id := adoptMember(t, home, node)
	link, _ := home.svc.nodeLinkOf(id)
	node.svc.CloseHomeLink()
	eventually(t, "home to see the node away", func() bool { return !link.Online() })

	restarted := NewService(node.svc.cfg, node.st, nil, nil, node.engine)
	t.Cleanup(restarted.CloseHomeLink)
	// NODE_HOME from a compose file left in place names a home the node
	// does not follow once adopted through the group.
	other := nodelink.Home{ID: "other", Key: home.memberKey(t), Relay: group.ModeOwn, RelayURL: "http://127.0.0.1:1"}
	if err := restarted.OpenHomeLink(other, "vps"); err != nil {
		t.Fatal(err)
	}
	if err := restarted.OpenNodeHome(); err != nil {
		t.Fatal(err)
	}
	eventually(t, "home to see the node back", link.Online)
	ctx, cancel := context.WithTimeout(context.Background(), nodeCallTimeout)
	defer cancel()
	var hello nodeHello
	if err := postNode(ctx, link, nodeHelloPath, nil, &hello); err != nil || hello.ID != id || hello.AdoptedAt == 0 {
		t.Errorf("hello after the restart = %+v, %v", hello, err)
	}
}

func TestTheRecoveryKitNamesTheKeyOfANodeAdoptedFromTheGroup(t *testing.T) {
	home := homeWithRelay(t)
	node := phraseNode(t, home, "vps", strings.Repeat("c3", 32))
	adoptMember(t, home, node)
	key, err := node.svc.nodeKey()
	if err != nil {
		t.Fatal(err)
	}
	kit, err := home.svc.RecoveryKit()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(kit, "node key: "+key) || strings.Contains(kit, "APP_KEY: "+key) {
		t.Errorf("the kit does not name the node key as such:\n%s", kit)
	}
	if !strings.Contains(kit, "group's phrase") {
		t.Error("the kit does not say how a node is set up anew")
	}
}
