package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/keydeposit"
	"github.com/junkerderprovinz/bombvault/internal/nodelink"
	"github.com/junkerderprovinz/parleyport/kit/relay"
)

// homeWithRelay is an instance whose nodes use an in-process relay.
func homeWithRelay(t *testing.T) *instance {
	t.Helper()
	rs := httptest.NewServer(relay.New())
	t.Cleanup(rs.Close)
	t.Cleanup(rs.CloseClientConnections)
	home := newInstance(t, "home", strings.Repeat("a1", 32))
	t.Cleanup(home.svc.CloseNodeLinks)
	if err := home.st.SetGroupRelay("own", rs.URL, false); err != nil {
		t.Fatal(err)
	}
	return home
}

// addNode pairs a node with home the way it was done before nodes joined
// through the group: home makes the node's APP_KEY and hands out the values
// of its compose file.
func addNode(t *testing.T, home *instance, name string) map[string]string {
	t.Helper()
	appKey, err := nodelink.NewNodeKey()
	if err != nil {
		t.Fatal(err)
	}
	id, err := nodelink.NodeID(appKey)
	if err != nil {
		t.Fatal(err)
	}
	n, err := home.svc.newNode(id, name, appKey)
	if err != nil {
		t.Fatal(err)
	}
	compose, err := home.svc.nodeCompose(n)
	if err != nil {
		t.Fatal(err)
	}
	if err := home.st.AddNode(n); err != nil {
		t.Fatal(err)
	}
	link, err := home.svc.nodeLink(n)
	if err != nil {
		t.Fatal(err)
	}
	home.svc.keepNode(n, link)
	return compose
}

// startNode boots an instance as the node compose describes.
func startNode(t *testing.T, compose map[string]string) *instance {
	t.Helper()
	node := newInstance(t, compose["NODE_NAME"], compose["APP_KEY"])
	node.svc.cfg.Mode = config.ModeNode
	t.Cleanup(node.svc.CloseHomeLink)
	home, err := nodelink.DecodeHome(compose["APP_KEY"], compose["NODE_HOME"])
	if err != nil {
		t.Fatal(err)
	}
	if err := node.svc.OpenHomeLink(home, compose["NODE_NAME"]); err != nil {
		t.Fatal(err)
	}
	return node
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("never: %s", what)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestHomeKeepsANodePairedByComposeAndLetsItGo(t *testing.T) {
	home := homeWithRelay(t)
	compose := addNode(t, home, "vps")
	if compose["MODE"] != "node" || len(compose["APP_KEY"]) != 64 || !strings.HasPrefix(compose["NODE_HOME"], "bvhome1.") || compose["NODE_NAME"] != "vps" {
		t.Fatalf("compose = %v", compose)
	}
	id, err := nodelink.NodeID(compose["APP_KEY"])
	if err != nil {
		t.Fatal(err)
	}
	node := startNode(t, compose)

	eventually(t, "home to record the adoption", func() bool {
		n, err := home.st.GetNode(id)
		return err == nil && n.AdoptedAt != 0
	})
	link, err := node.st.GetNodeLink()
	if err != nil || link.HomeID != home.id(t) || link.AdoptedAt == 0 {
		t.Errorf("the node's link = %+v, %v", link, err)
	}
	code, out := home.do(t, http.MethodGet, "/api/nodes", nil)
	listed, _ := json.Marshal(out)
	if code != http.StatusOK || !bytes.Contains(listed, []byte(id)) || !bytes.Contains(listed, []byte(`"adoptedAt"`)) {
		t.Errorf("list = %d %s", code, listed)
	}
	if bytes.Contains(listed, []byte(compose["APP_KEY"])) {
		t.Error("the list shows the node's APP_KEY")
	}

	code, out = home.do(t, http.MethodDelete, "/api/nodes/"+id, nil)
	if code != http.StatusOK || out["ok"] != true || out["told"] != true {
		t.Fatalf("release = %d %v", code, out)
	}
	if link, _ := node.st.GetNodeLink(); link.ReleasedAt == 0 {
		t.Errorf("the node did not hear it was let go: %+v", link)
	}
	if nodes, _ := home.st.ListNodes(); len(nodes) != 0 {
		t.Errorf("home still keeps %+v", nodes)
	}
}

func signedForNode(t *testing.T, home *instance, action, id, name string) []byte {
	t.Helper()
	return signedBodyForNode(t, home, action, id, name, nil)
}

// signedBodyForNode is a call home signs for the node with id that says body.
func signedBodyForNode(t *testing.T, home *instance, action, id, name string, body any) []byte {
	t.Helper()
	call := nodeCall{Name: name}
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		call.Body = b
	}
	p, err := home.svc.signCall(action, id, call.payload())
	if err != nil {
		t.Fatal(err)
	}
	call.peerProof = p
	raw, err := json.Marshal(call)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func post(h http.Handler, path string, body []byte) int {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body)))
	return w.Code
}

func TestANodeTakesEachSignedCallOnceAndOnlyFromItsHome(t *testing.T) {
	home := homeWithRelay(t)
	compose := addNode(t, home, "vps")
	id, _ := nodelink.NodeID(compose["APP_KEY"])
	node := newInstance(t, "vps", compose["APP_KEY"])
	h, err := nodelink.DecodeHome(compose["APP_KEY"], compose["NODE_HOME"])
	if err != nil {
		t.Fatal(err)
	}
	routes, err := node.svc.homeRoutes(h, node.svc.cfg.AppKey, "vps")
	if err != nil {
		t.Fatal(err)
	}

	stranger := newInstance(t, "stranger", strings.Repeat("c3", 32))
	if code := post(routes, nodeAdoptPath, signedForNode(t, stranger, keydeposit.ProofNodeAdopt, id, "stranger")); code != http.StatusForbidden {
		t.Errorf("an adoption signed by another instance = %d", code)
	}
	if code := post(routes, nodeAdoptPath, signedForNode(t, home, keydeposit.ProofNodeAdopt, "another-node", "home")); code != http.StatusForbidden {
		t.Errorf("an adoption signed for another node = %d", code)
	}
	if code := post(routes, nodeAdoptPath, signedForNode(t, home, keydeposit.ProofNodeRelease, id, "")); code != http.StatusForbidden {
		t.Errorf("a release passed off as an adoption = %d", code)
	}
	if code := post(routes, nodeReleasePath, signedForNode(t, home, keydeposit.ProofNodeRelease, id, "")); code != http.StatusConflict {
		t.Errorf("a release before the adoption = %d, want 409", code)
	}
	adopt := signedForNode(t, home, keydeposit.ProofNodeAdopt, id, "home")
	if code := post(routes, nodeAdoptPath, adopt); code != http.StatusOK {
		t.Fatalf("home's adoption = %d", code)
	}
	if code := post(routes, nodeAdoptPath, adopt); code != http.StatusForbidden {
		t.Errorf("the same adoption sent again = %d", code)
	}
	if code := post(routes, nodeReleasePath, signedForNode(t, home, keydeposit.ProofNodeRelease, id, "")); code != http.StatusOK {
		t.Fatalf("home's release = %d", code)
	}
	if code := post(routes, nodeAdoptPath, signedForNode(t, home, keydeposit.ProofNodeAdopt, id, "home")); code != http.StatusConflict {
		t.Errorf("an adoption after the release = %d, want 409", code)
	}
	if code := post(routes, "/node/elsewhere", nil); code != http.StatusNotFound {
		t.Errorf("an unknown call = %d", code)
	}
}

func TestANodeRefusesAnotherHomeOnceAdopted(t *testing.T) {
	home := homeWithRelay(t)
	compose := addNode(t, home, "vps")
	node := newInstance(t, "vps", compose["APP_KEY"])
	h, err := nodelink.DecodeHome(compose["APP_KEY"], compose["NODE_HOME"])
	if err != nil {
		t.Fatal(err)
	}
	other := newInstance(t, "other", strings.Repeat("d4", 32))
	seed, err := other.svc.depositSeed()
	if err != nil {
		t.Fatal(err)
	}
	otherKey := keydeposit.OwnerKey(seed)

	// Before an adoption the home NODE_HOME names may change.
	if _, err := node.svc.homeRoutes(nodelink.Home{ID: h.ID, Key: otherKey, Relay: h.Relay, RelayURL: h.RelayURL}, node.svc.cfg.AppKey, "vps"); err != nil {
		t.Errorf("a new key for home before the adoption: %v", err)
	}
	if _, err := node.svc.homeRoutes(h, node.svc.cfg.AppKey, "vps"); err != nil {
		t.Fatalf("home's own key again: %v", err)
	}
	if err := node.st.SetNodeLinkAdopted(h.ID, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := node.svc.homeRoutes(nodelink.Home{ID: "other", Key: otherKey, Relay: h.Relay, RelayURL: h.RelayURL}, node.svc.cfg.AppKey, "vps"); err == nil {
		t.Error("an adopted node took another home")
	}
	if _, err := node.svc.homeRoutes(nodelink.Home{ID: h.ID, Key: otherKey, Relay: h.Relay, RelayURL: h.RelayURL}, node.svc.cfg.AppKey, "vps"); err == nil {
		t.Error("an adopted node took another key for its home")
	}
}

func TestHomeAnswersItsNodesNothingButHelloAndTheirWordOfNewRecords(t *testing.T) {
	home := homeWithRelay(t)
	routes := home.svc.answersForNode("")
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, httptest.NewRequest(http.MethodPost, nodeHelloPath, nil))
	var hello nodeHello
	if err := json.Unmarshal(w.Body.Bytes(), &hello); err != nil || w.Code != http.StatusOK || hello.ID != home.id(t) || hello.Name != "home" {
		t.Errorf("hello = %d %s", w.Code, w.Body)
	}
	if code := post(routes, nodeRecordsNewPath, nil); code != http.StatusNoContent {
		t.Errorf("%s = %d, want 204", nodeRecordsNewPath, code)
	}
	for _, path := range []string{nodeAdoptPath, nodeReleasePath, "/api/status"} {
		if code := post(routes, path, nil); code != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", path, code)
		}
	}
}

func TestANodeThatMissesItsReleaseHearsItWhenItComesBack(t *testing.T) {
	home := homeWithRelay(t)
	compose := addNode(t, home, "vps")
	id, _ := nodelink.NodeID(compose["APP_KEY"])
	node := startNode(t, compose)
	eventually(t, "the adoption", func() bool {
		n, err := home.st.GetNode(id)
		return err == nil && n.AdoptedAt != 0
	})
	node.svc.CloseHomeLink()

	code, out := home.do(t, http.MethodDelete, "/api/nodes/"+id, nil)
	if code != http.StatusOK || out["ok"] != true || out["told"] != false {
		t.Fatalf("release while the node is away = %d %v", code, out)
	}
	_, out = home.do(t, http.MethodGet, "/api/nodes", nil)
	if listed, _ := json.Marshal(out); !bytes.Contains(listed, []byte(`"state":"releasing"`)) {
		t.Errorf("list = %s, want the node there as being released", listed)
	}

	h, err := nodelink.DecodeHome(compose["APP_KEY"], compose["NODE_HOME"])
	if err != nil {
		t.Fatal(err)
	}
	if err := node.svc.OpenHomeLink(h, "vps"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "home to drop the node once it heard the release", func() bool {
		nodes, err := home.st.ListNodes()
		return err == nil && len(nodes) == 0
	})
	if link, _ := node.st.GetNodeLink(); link.ReleasedAt == 0 {
		t.Errorf("the node's link = %+v, want it released", link)
	}
}

func TestANodeThatNeverCameOnlineIsGoneOnceReleased(t *testing.T) {
	home := homeWithRelay(t)
	compose := addNode(t, home, "vps")
	id, _ := nodelink.NodeID(compose["APP_KEY"])

	code, out := home.do(t, http.MethodDelete, "/api/nodes/"+id, nil)
	if code != http.StatusOK || out["ok"] != true {
		t.Fatalf("release = %d %v", code, out)
	}
	nodes, err := home.st.ListNodes()
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 0 {
		t.Errorf("nodes = %+v, want none", nodes)
	}
}
