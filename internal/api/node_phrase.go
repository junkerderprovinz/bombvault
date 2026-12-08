package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/group"
	"github.com/junkerderprovinz/bombvault/internal/keydeposit"
	"github.com/junkerderprovinz/bombvault/internal/nodelink"
	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/secret"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// Home adopts a node from the members of its group. The node makes the key
// their link derives from and hands home a copy over the group, sealed to
// home alone; home sends that copy to the member that replaces a lost node.

// The routes a member answers home's questions about becoming its node on.
const (
	nodeOfferPeerPath = "/api/group/peer/node"
	nodeJoinPeerPath  = "/api/group/peer/node/adopt"
)

// The states a member names when asked whether the asking instance can plan
// it: open to it, waiting for its owner's consent as a computer, planned by
// another home, planned by the asking one already, or running on its own.
const (
	nodeOfferOpen       = "open"
	nodeOfferConsent    = "consent"
	nodeOfferTaken      = "taken"
	nodeOfferYours      = "yours"
	nodeOfferStandalone = "standalone"
)

// codeNodeByPhrase refuses the compose values of a node adopted through the
// group, and codeNodeStillThere a replacement for a node that is online.
const (
	codeNodeByPhrase   = "node-paired-by-phrase"
	codeNodeStillThere = "node-still-there"
)

// nodeCandidateWait bounds the question to each member whether it can be a
// node, so a slow one does not hold up the list.
const nodeCandidateWait = 3 * time.Second

var (
	errNodeMember     = errors.New("choose the instance of the group that becomes the node")
	errNodeReleasing  = errors.New("this node is still being let go")
	errNodeStillThere = errors.New("the node is still online; shut it down before another instance takes its place")
	errNodeJoinKey    = errors.New("the node key is not 64 lowercase hex characters")
)

// nodeOffer is a member's answer whether the asking instance can plan it.
type nodeOffer struct {
	OK         bool   `json:"ok"`
	State      string `json:"state"`
	Deployment string `json:"deployment"`
}

// nodeJoinAsk is home asking a member to become its node: the relay their
// link uses and, for a member taking the place of a lost node, that node's
// key.
type nodeJoinAsk struct {
	peerProof
	Relay   group.Mode `json:"relay"`
	URL     string     `json:"url,omitempty"`
	NodeKey string     `json:"nodeKey,omitempty"`
}

func (a nodeJoinAsk) payload() []byte { return callPayload(string(a.Relay), a.URL, a.NodeKey) }

// nodeJoinAnswer is the member's answer: the node key, or the state that
// keeps it from being the asking instance's node.
type nodeJoinAnswer struct {
	OK    bool   `json:"ok"`
	Key   string `json:"key,omitempty"`
	Code  string `json:"code,omitempty"`
	Error string `json:"error,omitempty"`
}

// nodeRefusal is a member's word that it cannot be this instance's node, in
// the state it named.
type nodeRefusal struct{ state string }

func (e nodeRefusal) Error() string {
	switch e.state {
	case nodeOfferConsent:
		return "the owner of that computer has not let this server plan it yet"
	case nodeOfferTaken:
		return "another server plans that instance"
	case nodeOfferYours:
		return "that instance is a node of this server already"
	case nodeOfferStandalone:
		return "that instance runs on its own and is no node"
	}
	return "that instance cannot be a node of this server"
}

// nodeKey is the key this node's link and backups derive from: the one a home
// that adopted it through the group holds a copy of, else its APP_KEY.
func (s *Service) nodeKey() (string, error) {
	l, err := s.store.GetNodeLink()
	if err != nil {
		return "", err
	}
	return s.linkKey(l)
}

func (s *Service) linkKey(l store.NodeLink) (string, error) {
	if len(l.KeyEnc) == 0 {
		return s.cfg.AppKey, nil
	}
	key, err := secret.Decrypt(s.cfg.AppKey, l.KeyEnc)
	if err != nil {
		return "", fmt.Errorf("the node key does not open: %w", err)
	}
	return string(key), nil
}

// StartNodeGroup starts a node's side of its group and connects it to the
// home that adopted it there. A node keeps no deposits and pulls nothing, so
// nothing else of the group starts.
func (s *Service) StartNodeGroup() {
	s.pairing().Start()
	s.applyGroup()
	if err := s.OpenNodeHome(); err != nil {
		log.Printf("node: %v", err)
	}
}

// OpenNodeHome connects this node to the home that adopted it through the
// group. A node paired by compose or let go has none to reach.
func (s *Service) OpenNodeHome() error {
	l, err := s.store.GetNodeLink()
	if err != nil || len(l.KeyEnc) == 0 || l.ReleasedAt != 0 {
		return err
	}
	key, err := s.linkKey(l)
	if err != nil {
		return err
	}
	return s.openHome(nodelink.Home{ID: l.HomeID, Key: l.HomeKey, Relay: group.Mode(l.RelayMode), RelayURL: l.RelayURL}, key, s.pairName())
}

// nodeOfferTo is whether member caller can plan this instance, with the
// node's record of its home.
func (s *Service) nodeOfferTo(caller string) (string, store.NodeLink, error) {
	if s.cfg.Mode != config.ModeNode {
		return nodeOfferStandalone, store.NodeLink{}, nil
	}
	l, err := s.store.GetNodeLink()
	if err != nil {
		return "", l, err
	}
	if l.HomeID != "" && l.ReleasedAt == 0 && (l.AdoptedAt != 0 || len(l.KeyEnc) > 0) {
		if l.HomeID == caller {
			return nodeOfferYours, l, nil
		}
		return nodeOfferTaken, l, nil
	}
	if s.deployment() == string(platform.KindDesktop) && l.PlannerID != caller {
		return nodeOfferConsent, l, nil
	}
	return nodeOfferOpen, l, nil
}

// handlePeerNodeOffer tells a member whether it can plan this instance.
// GET /api/group/peer/node
func (s *Service) handlePeerNodeOffer(w http.ResponseWriter, r *http.Request) {
	caller, ok := s.roleAsker(r)
	if !ok {
		refuseUnnamedPeer(w)
		return
	}
	state, _, err := s.nodeOfferTo(caller)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, nodeOffer{OK: true, State: state, Deployment: s.deployment()})
}

// handlePeerNodeJoin makes this instance the node of the member asking, when
// it is open to that member, and answers with the node key.
// POST /api/group/peer/node/adopt
func (s *Service) handlePeerNodeJoin(w http.ResponseWriter, r *http.Request) {
	var ask nodeJoinAsk
	if json.NewDecoder(io.LimitReader(r.Body, peerRoleBodyMax)).Decode(&ask) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "malformed ask"})
		return
	}
	caller, ok := s.roleAsker(r)
	if !ok {
		refuseUnnamedPeer(w)
		return
	}
	if err := s.verifyMember(r.Context(), caller, keydeposit.ProofNodeJoin, ask.payload(), ask.peerProof); err != nil {
		writeJSON(w, http.StatusForbidden, failEnvelope(err))
		return
	}
	key, err := s.joinHome(caller, ask)
	var refused nodeRefusal
	switch {
	case errors.As(err, &refused):
		writeJSON(w, http.StatusOK, nodeJoinAnswer{Code: refused.state, Error: refused.Error()})
	case err != nil:
		writeJSON(w, http.StatusOK, failEnvelope(err))
	default:
		writeJSON(w, http.StatusOK, nodeJoinAnswer{OK: true, Key: key})
	}
}

// joinHome makes caller this node's home and returns the node key. A home
// that has this node already gets the key it holds again.
func (s *Service) joinHome(caller string, ask nodeJoinAsk) (string, error) {
	if ask.NodeKey != "" && !foreignKeyRe.MatchString(ask.NodeKey) {
		return "", errNodeJoinKey
	}
	s.nodeJoinMu.Lock()
	defer s.nodeJoinMu.Unlock()
	state, l, err := s.nodeOfferTo(caller)
	if err != nil {
		return "", err
	}
	switch state {
	case nodeOfferYours:
		key, err := s.linkKey(l)
		if err != nil {
			return "", err
		}
		if ask.NodeKey != "" && ask.NodeKey != key {
			return "", nodeRefusal{nodeOfferTaken}
		}
		s.nodeMu.Lock()
		linked := s.homeLink != nil
		s.nodeMu.Unlock()
		if !linked {
			err = s.OpenNodeHome()
		}
		return key, err
	case nodeOfferOpen:
	default:
		return "", nodeRefusal{state}
	}
	// verifyMember held the call to the key pinned for caller, the key home
	// signs its calls over the link with as well.
	home := nodelink.Home{ID: caller, Key: ask.Key, Relay: ask.Relay, RelayURL: strings.TrimSpace(ask.URL)}
	if err := home.Check(); err != nil {
		return "", err
	}
	key := ask.NodeKey
	if key == "" {
		if key, err = nodelink.NewNodeKey(); err != nil {
			return "", err
		}
	}
	enc, err := secret.Encrypt(s.cfg.AppKey, []byte(key))
	if err != nil {
		return "", err
	}
	if err := s.store.SetNodeLinkHome(store.NodeLink{HomeID: caller, KeyEnc: enc, HomeKey: home.Key, RelayMode: string(home.Relay), RelayURL: home.RelayURL}); err != nil {
		return "", err
	}
	if err := s.openHome(home, key, s.pairName()); err != nil {
		return "", err
	}
	log.Printf("node: member %s adopts this node through the group", caller)
	return key, nil
}

// nodeHomeView is a node's own view of its home, for the window on the
// computer. Paired is "phrase" for a home that adopted it through the group
// and "compose" for one it was paired with by its compose file.
type nodeHomeView struct {
	OK         bool   `json:"ok"`
	Mode       string `json:"mode"`
	Deployment string `json:"deployment"`
	HomeID     string `json:"homeId,omitempty"`
	Paired     string `json:"paired,omitempty"`
	AdoptedAt  int64  `json:"adoptedAt"`
	ReleasedAt int64  `json:"releasedAt"`
	Online     bool   `json:"online"`
	PlannerID  string `json:"plannerId,omitempty"`
}

func (s *Service) nodeHomeNow() (nodeHomeView, error) {
	l, err := s.store.GetNodeLink()
	if err != nil {
		return nodeHomeView{}, err
	}
	v := nodeHomeView{OK: true, Mode: "standalone", Deployment: s.deployment(), HomeID: l.HomeID, AdoptedAt: l.AdoptedAt, ReleasedAt: l.ReleasedAt, PlannerID: l.PlannerID}
	if s.cfg.Mode == config.ModeNode {
		v.Mode = "node"
	}
	switch {
	case len(l.KeyEnc) > 0:
		v.Paired = "phrase"
	case l.HomeID != "":
		v.Paired = "compose"
	}
	s.nodeMu.Lock()
	link := s.homeLink
	s.nodeMu.Unlock()
	v.Online = link != nil && link.Online()
	return v, nil
}

func (h *Handler) writeNodeHome(w http.ResponseWriter) {
	v, err := h.svc.nodeHomeNow()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// handleNodeHome says whom this instance belongs to as a node.
// GET /api/node/home
func (h *Handler) handleNodeHome(w http.ResponseWriter, _ *http.Request) {
	h.writeNodeHome(w)
}

// handleSetNodePlanner lets the server a member of the group runs plan this
// computer. PUT /api/node/planner
func (h *Handler) handleSetNodePlanner(w http.ResponseWriter, r *http.Request) {
	var body struct {
		MemberID string `json:"memberId"`
	}
	if !decodeBody(w, r, &body) || !h.requireSignIn(w, r, "letting a server plan this computer") {
		return
	}
	if _, ok := h.svc.groupInstance(body.MemberID); !ok {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "choose a server that is in reach in the group"})
		return
	}
	if err := h.store.SetNodePlanner(body.MemberID); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	h.writeNodeHome(w)
}

// handleClearNodePlanner takes back the leave to plan this computer from a
// server that has not adopted it yet. DELETE /api/node/planner
func (h *Handler) handleClearNodePlanner(w http.ResponseWriter, r *http.Request) {
	if !h.requireSignIn(w, r, "taking back a server's leave to plan this computer") {
		return
	}
	if err := h.store.SetNodePlanner(""); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	h.writeNodeHome(w)
}

// groupInstance is the instance of the group in reach under id.
func (s *Service) groupInstance(id string) (group.Member, bool) {
	for _, m := range s.pairing().Members() {
		if m.Kind == "" && m.ID == id {
			return m, true
		}
	}
	return group.Member{}, false
}

// NodeCandidate is a member of the group as home could plan it, in one of the
// nodeOffer states.
type NodeCandidate struct {
	MemberID   string `json:"memberId"`
	Name       string `json:"name"`
	Deployment string `json:"deployment"`
	State      string `json:"state"`
}

// NodeCandidates asks every instance of the group in reach whether this one
// can plan it. One that does not answer, such as a version from before
// nodes joined through the group, is left out.
func (s *Service) NodeCandidates(ctx context.Context) []NodeCandidate {
	var (
		mu  sync.Mutex
		out = []NodeCandidate{}
		wg  sync.WaitGroup
	)
	for _, m := range s.pairing().Members() {
		if m.Kind != "" {
			continue
		}
		wg.Go(func() {
			cctx, cancel := context.WithTimeout(ctx, nodeCandidateWait)
			defer cancel()
			var o nodeOffer
			if s.callMember(cctx, m.ID, http.MethodGet, nodeOfferPeerPath, nil, &o) != nil {
				return
			}
			mu.Lock()
			out = append(out, NodeCandidate{MemberID: m.ID, Name: m.Name, Deployment: o.Deployment, State: o.State})
			mu.Unlock()
		})
	}
	wg.Wait()
	slices.SortFunc(out, func(a, b NodeCandidate) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.MemberID, b.MemberID))
	})
	return out
}

// askToJoin asks member memberID to become this instance's node and returns
// the node key it answers with.
func (s *Service) askToJoin(ctx context.Context, memberID string, ask nodeJoinAsk) (string, error) {
	p, err := s.signCall(keydeposit.ProofNodeJoin, memberID, ask.payload())
	if err != nil {
		return "", err
	}
	ask.peerProof = p
	body, err := json.Marshal(ask)
	if err != nil {
		return "", err
	}
	status, raw, err := s.pairing().Call(ctx, memberID, http.MethodPost, nodeJoinPeerPath, body)
	if err != nil {
		return "", unanswered(http.MethodPost, nodeJoinPeerPath, memberID, err)
	}
	var ans nodeJoinAnswer
	if json.Unmarshal(raw, &ans) != nil {
		log.Printf("nodes: member %q answered the adoption with HTTP %d and nothing readable", memberID, status)
		return "", errMemberUnreadable
	}
	switch {
	case !ans.OK && ans.Code != "":
		return "", nodeRefusal{ans.Code}
	case !ans.OK:
		log.Printf("nodes: member %q refused the adoption with HTTP %d: %q", memberID, status, ans.Error)
		return "", errMemberRefused
	case !foreignKeyRe.MatchString(ans.Key):
		return "", errMemberUnreadable
	}
	return ans.Key, nil
}

// AdoptMember makes the instance of the group under memberID a node of this
// one, called name or else what the member calls itself.
func (s *Service) AdoptMember(ctx context.Context, memberID, name string) (NodeView, error) {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > 64 || strings.ContainsAny(name, "\r\n") {
		return NodeView{}, errNodeName
	}
	if strings.TrimSpace(memberID) == "" {
		return NodeView{}, errNodeMember
	}
	m, ok := s.groupInstance(memberID)
	if !ok {
		return NodeView{}, errMemberGone
	}
	g, err := s.store.GetGroupState()
	if err != nil {
		return NodeView{}, err
	}
	mode, url := nodeRelay(g)
	key, err := s.askToJoin(ctx, memberID, nodeJoinAsk{Relay: mode, URL: url})
	if err != nil {
		return NodeView{}, err
	}
	id, err := nodelink.NodeID(key)
	if err != nil {
		return NodeView{}, err
	}
	// A member that answers with the key of a node home keeps already is
	// that node, such as one paired by compose that joined the group since.
	if n, err := s.store.GetNode(id); err == nil {
		if n.State == store.NodeReleasing {
			return NodeView{}, errNodeReleasing
		}
		if err := s.store.SetNodeMember(id, memberID); err != nil {
			return NodeView{}, err
		}
		n.MemberID = memberID
		return nodeViewOf(n), nil
	}
	n, err := s.newNode(id, cmp.Or(name, m.Name), key)
	if err != nil {
		return NodeView{}, err
	}
	n.MemberID = memberID
	if err := s.store.AddNode(n); err != nil {
		return NodeView{}, err
	}
	link, err := s.nodeLink(n)
	if err != nil {
		_ = s.store.DeleteNode(id)
		return NodeView{}, err
	}
	s.keepNode(n, link)
	return nodeViewOf(n), nil
}

// ReplaceNode has the instance of the group under memberID take the place of
// node id, which is lost: home hands it the node's key, takes it on as that
// node and gives it back its placement and records.
func (s *Service) ReplaceNode(ctx context.Context, id, memberID string) (NodeView, error) {
	n, err := s.store.GetNode(id)
	if err != nil {
		return NodeView{}, err
	}
	if n.State == store.NodeReleasing {
		return NodeView{}, errNodeReleasing
	}
	if link, ok := s.nodeLinkOf(id); ok && link.Online() {
		return NodeView{}, errNodeStillThere
	}
	if _, ok := s.groupInstance(memberID); !ok {
		return NodeView{}, errMemberGone
	}
	key, err := s.nodeAppKey(n)
	if err != nil {
		return NodeView{}, err
	}
	got, err := s.askToJoin(ctx, memberID, nodeJoinAsk{Relay: group.Mode(n.RelayMode), URL: n.RelayURL, NodeKey: key})
	if err != nil {
		return NodeView{}, err
	}
	if got != key {
		return NodeView{}, nodeRefusal{nodeOfferTaken}
	}
	if err := s.store.SetNodeMember(id, memberID); err != nil {
		return NodeView{}, err
	}
	n.MemberID = memberID
	s.adoptAgain(id)
	return nodeViewOf(n), nil
}

// writeNodeAdoption answers a request that adopted or replaced a node.
func writeNodeAdoption(w http.ResponseWriter, node NodeView, err error) {
	var refused nodeRefusal
	switch {
	case errors.Is(err, errNodeName) || errors.Is(err, errNodeMember):
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
	case errors.Is(err, store.ErrNodeNotFound):
		writeJSON(w, http.StatusNotFound, codedFailEnvelope(err, "not-found"))
	case errors.As(err, &refused):
		writeJSON(w, http.StatusOK, codedFailEnvelope(err, refused.state))
	case errors.Is(err, errMemberGone):
		writeJSON(w, http.StatusOK, codedFailEnvelope(err, "member-gone"))
	case errors.Is(err, errNodeStillThere):
		writeJSON(w, http.StatusOK, codedFailEnvelope(err, codeNodeStillThere))
	case err != nil:
		writeJSON(w, http.StatusOK, failEnvelope(err))
	default:
		writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"node": node}))
	}
}

// handleNodeCandidates lists the instances of the group and whether this one
// can plan each. GET /api/nodes/candidates
func (h *Handler) handleNodeCandidates(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"candidates": h.svc.NodeCandidates(r.Context())}))
}

// handleAddNode adopts an instance of the group as a node.
// POST /api/nodes
func (h *Handler) handleAddNode(w http.ResponseWriter, r *http.Request) {
	var body struct {
		MemberID string `json:"memberId"`
		Name     string `json:"name"`
	}
	if !decodeBody(w, r, &body) || !h.requireSignIn(w, r, "adding a node") {
		return
	}
	node, err := h.svc.AdoptMember(r.Context(), body.MemberID, body.Name)
	writeNodeAdoption(w, node, err)
}

// handleReplaceNode has an instance of the group take the place of a lost
// node. POST /api/nodes/{id}/replace
func (h *Handler) handleReplaceNode(w http.ResponseWriter, r *http.Request) {
	var body struct {
		MemberID string `json:"memberId"`
	}
	if !decodeBody(w, r, &body) || !h.requireSignIn(w, r, "replacing a node") {
		return
	}
	node, err := h.svc.ReplaceNode(r.Context(), r.PathValue("id"), body.MemberID)
	writeNodeAdoption(w, node, err)
}
