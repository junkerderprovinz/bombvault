package api

import (
	"bytes"
	"cmp"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/keydeposit"
	"github.com/junkerderprovinz/bombvault/internal/nodelink"
	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/restickey"
	"github.com/junkerderprovinz/bombvault/internal/secret"
	"github.com/junkerderprovinz/bombvault/internal/store"
	"github.com/junkerderprovinz/bombvault/internal/trust"
)

// The calls home makes over a node's link. A node asks home for its hello
// alone.
const (
	nodeHelloPath     = "/node/hello"
	nodeAdoptPath     = "/node/adopt"
	nodeReleasePath   = "/node/release"
	nodePlacementPath = "/node/placement"
)

// maxNodeCall caps what a call over a node's link may carry.
const maxNodeCall = 64 << 10

// nodeHello is what either end of a node's link says of itself. A node adds
// its system and why it holds back a backup that is due.
type nodeHello struct {
	OK        bool   `json:"ok"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	AdoptedAt int64  `json:"adoptedAt,omitempty"`
	OS        string `json:"os,omitempty"`
	Waiting   string `json:"waiting,omitempty"`
}

// nodeCall is a call home signs for a node. Name is home's and Body what
// the call says, and the signature covers both.
type nodeCall struct {
	peerProof
	Name string          `json:"name,omitempty"`
	Body json.RawMessage `json:"body,omitempty"`
}

// payload is what the signature of a call covers besides its claim.
func (c nodeCall) payload() []byte { return callPayload(c.Name, string(c.Body)) }

// codeNodeReleased refuses a call to a node home let go, and
// codeNodeNotAdopted one that needs an adoption first.
const (
	codeNodeReleased   = "node-released"
	codeNodeNotAdopted = "node-not-adopted"
)

// OpenHomeLink connects this node to the home NODE_HOME names and answers its
// calls there. It refuses a home other than the one that adopted this node,
// and leaves NODE_HOME aside on a node a home adopted through the group.
func (s *Service) OpenHomeLink(home nodelink.Home, name string) error {
	l, err := s.store.GetNodeLink()
	if err != nil {
		return err
	}
	if len(l.KeyEnc) > 0 {
		log.Print("node: a home adopted this node through the group, so NODE_HOME is left aside")
		return nil
	}
	return s.openHome(home, s.cfg.AppKey, cmp.Or(name, s.pairName()))
}

// openHome connects this node to home over the link nodeKey derives, in
// place of any link it had.
func (s *Service) openHome(home nodelink.Home, nodeKey, name string) error {
	routes, err := s.homeRoutes(home, nodeKey, name)
	if err != nil {
		return err
	}
	link, err := nodelink.Open(nodelink.Config{
		NodeKey: nodeKey, Home: home.Key, Name: name, Deployment: s.deployment(),
		Relay: home.Relay, RelayURL: home.RelayURL,
	})
	if err != nil {
		return err
	}
	link.Serve(routes)
	s.nodeMu.Lock()
	old := s.homeLink
	s.homeLink = link
	s.nodeMu.Unlock()
	if old != nil {
		_ = old.Close()
	}
	go s.tellHomeOfRecords(link)
	return nil
}

// deployment is how this process runs, as the other end of a node link sees
// it.
func (s *Service) deployment() string {
	switch kind := s.platformFn().Kind(); kind {
	case platform.KindDesktop, platform.KindRescue:
		return string(kind)
	case platform.KindAndroid:
		return string(platform.KindDesktop)
	}
	return "container"
}

// CloseHomeLink leaves the link to home.
func (s *Service) CloseHomeLink() {
	s.nodeMu.Lock()
	link := s.homeLink
	s.homeLink = nil
	s.nodeMu.Unlock()
	if link != nil {
		_ = link.Close()
	}
}

// homeRoutes pins home's key for its signed calls and returns what answers
// them. Before an adoption NODE_HOME may name another home or key, after one
// it may not.
func (s *Service) homeRoutes(home nodelink.Home, nodeKey, name string) (http.Handler, error) {
	id, err := nodelink.NodeID(nodeKey)
	if err != nil {
		return nil, err
	}
	link, err := s.store.GetNodeLink()
	if err != nil {
		return nil, err
	}
	adopted := link.AdoptedAt != 0 && link.ReleasedAt == 0
	if adopted && link.HomeID != home.ID {
		return nil, fmt.Errorf("this node belongs to the home %s and NODE_HOME names %s; release the node there first", link.HomeID, home.ID)
	}
	err = s.store.PinMemberKey(home.ID, home.Key)
	if errors.Is(err, store.ErrMemberKey) && !adopted {
		if err = s.store.ForgetMemberKey(home.ID); err == nil {
			err = s.store.PinMemberKey(home.ID, home.Key)
		}
	}
	if errors.Is(err, store.ErrMemberKey) {
		return nil, errors.New("NODE_HOME carries another key for home than the one this node was adopted with")
	}
	if err != nil {
		return nil, err
	}
	n := &nodeSide{s: s, home: home, id: id, name: name}
	return http.HandlerFunc(n.serve), nil
}

// nodeSide is a node as its home calls it.
type nodeSide struct {
	s    *Service
	home nodelink.Home
	// id is the id this node goes by on its link.
	id   string
	name string
}

func (n *nodeSide) serve(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case nodeHelloPath:
		n.hello(w)
	case nodeAdoptPath:
		n.adopt(w, r)
	case nodeReleasePath:
		n.release(w, r)
	case nodePlacementPath:
		n.placement(w, r)
	case nodePlanPath:
		n.plan(w, r)
	case nodeAPIPath:
		n.api(w, r)
	case nodeRunPath:
		n.run(w, r)
	case nodeKeepPath:
		n.keep(w, r)
	case nodePrunePath:
		n.prune(w, r)
	case nodeRecordsPath:
		n.records(w, r)
	case nodeRecordsBackPath:
		n.recordsBack(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (n *nodeSide) hello(w http.ResponseWriter) {
	link, err := n.s.store.GetNodeLink()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, failEnvelope(err))
		return
	}
	hello := nodeHello{OK: true, ID: n.id, Name: n.name, Version: Version, AdoptedAt: link.AdoptedAt, OS: systemName(runtime.GOOS)}
	if n.s.heldWaits != nil {
		if held := n.s.heldWaits(); len(held) > 0 {
			hello.Waiting = held[0].Reason
		}
	}
	writeJSON(w, http.StatusOK, hello)
}

// systemName is how a person calls the system goos names.
func systemName(goos string) string {
	switch goos {
	case "windows":
		return "Windows"
	case "darwin":
		return "macOS"
	case "linux":
		return "Linux"
	}
	return goos
}

func (n *nodeSide) adopt(w http.ResponseWriter, r *http.Request) {
	call, ok := n.signed(w, r, keydeposit.ProofNodeAdopt)
	if !ok {
		return
	}
	link, err := n.s.store.GetNodeLink()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, failEnvelope(err))
		return
	}
	if link.ReleasedAt != 0 {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok": false, "code": codeNodeReleased,
			"error": "home let this node go, and it takes a home again when one adopts it through the group",
		})
		return
	}
	if link.AdoptedAt == 0 {
		if err := n.s.store.SetNodeLinkAdopted(n.home.ID, time.Now().Unix()); err != nil {
			writeJSON(w, http.StatusInternalServerError, failEnvelope(err))
			return
		}
		log.Printf("node: %q took this node on", call.Name)
	}
	n.hello(w)
}

func (n *nodeSide) release(w http.ResponseWriter, r *http.Request) {
	if _, ok := n.signed(w, r, keydeposit.ProofNodeRelease); !ok || !n.adopted(w) {
		return
	}
	if err := n.s.store.SetNodeLinkReleased(time.Now().Unix()); err != nil {
		writeJSON(w, http.StatusInternalServerError, failEnvelope(err))
		return
	}
	log.Print("node: home let this node go")
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}

// adopted reports whether home adopted this node and has not let it go, and
// answers the call itself when not. Every call but the hello and the
// adoption needs it.
func (n *nodeSide) adopted(w http.ResponseWriter) bool {
	link, err := n.s.store.GetNodeLink()
	switch {
	case err != nil:
		writeJSON(w, http.StatusInternalServerError, failEnvelope(err))
	case link.ReleasedAt != 0:
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "code": codeNodeReleased, "error": "home let this node go"})
	case link.AdoptedAt == 0:
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "code": codeNodeNotAdopted, "error": "home has not adopted this node yet"})
	default:
		return true
	}
	return false
}

// signed reads a call home signed for action, and answers it itself when the
// signature does not hold or the call was taken before.
func (n *nodeSide) signed(w http.ResponseWriter, r *http.Request, action string) (nodeCall, bool) {
	return n.signedUpTo(w, r, action, maxNodeCall)
}

// signedUpTo is signed for a call that may carry up to limit bytes.
func (n *nodeSide) signedUpTo(w http.ResponseWriter, r *http.Request, action string, limit int64) (nodeCall, bool) {
	var call nodeCall
	if json.NewDecoder(io.LimitReader(r.Body, limit)).Decode(&call) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "the call could not be read"})
		return call, false
	}
	err := n.verify(action, call.payload(), call.peerProof)
	switch {
	case errors.Is(err, errUnsignedCall) || errors.Is(err, store.ErrMemberCounter):
		writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": err.Error()})
		return call, false
	case err != nil:
		writeJSON(w, http.StatusInternalServerError, failEnvelope(err))
		return call, false
	}
	return call, true
}

// verify checks that a call is signed with home's key for this node and
// carries a counter newer than every call before.
func (n *nodeSide) verify(action string, payload []byte, p peerProof) error {
	if len(p.Key) == 0 || p.Counter > time.Now().Add(maxCounterLead).UnixMilli() {
		return errUnsignedCall
	}
	key, found, err := n.s.store.MemberKey(n.home.ID)
	if err != nil {
		return err
	}
	claim := keydeposit.Claim{Action: action, OwnerID: n.home.ID, KeeperID: n.id, Counter: p.Counter, Deposit: payload}
	if !found || !bytes.Equal(key, p.Key) || !keydeposit.Proven(key, p.Proof, claim) {
		return errUnsignedCall
	}
	return n.s.store.AdvanceMemberCounter(n.home.ID, p.Counter)
}

// nodeDomains are the sections a node backs up.
var nodeDomains = []string{"containers", "files"}

// nodeSections are the sections node n backs up: a computer has no
// containers.
func nodeSections(n store.Node) []string {
	if n.Kind == store.NodeComputer {
		return []string{"files"}
	}
	return nodeDomains
}

// nodeReachWait bounds the test whether a node reaches a repository, which
// restic would otherwise retry for minutes.
const nodeReachWait = time.Minute

// nodePlacement is where home sends one section of a node's backups, with
// the sign-in the node uses there and the certificate it trusts the server
// by, empty for one the system trusts. Kept marks a repository behind the
// node's own rest-server, at the address home fetches it from.
type nodePlacement struct {
	Domain string     `json:"domain"`
	Repo   string     `json:"repo"`
	Creds  CloudCreds `json:"creds"`
	CAPEM  string     `json:"caPem,omitempty"`
	Kept   bool       `json:"kept,omitempty"`
}

// nodeReach is whether a node opened the repository of a section.
type nodeReach struct {
	Domain  string `json:"domain"`
	Reached bool   `json:"reached"`
	Detail  string `json:"detail,omitempty"`
}

// nodePlacementAnswer is a node's answer to its placements.
type nodePlacementAnswer struct {
	OK    bool        `json:"ok"`
	Reach []nodeReach `json:"reach"`
}

var errNodePlacement = errors.New("a placement names a section a node does not back up, a location on this host or a certificate that does not read")

// placement stores where each section's backups go and answers whether this
// node opens each repository there.
func (n *nodeSide) placement(w http.ResponseWriter, r *http.Request) {
	call, ok := n.signed(w, r, keydeposit.ProofNodePlacement)
	if !ok || !n.planned(w) {
		return
	}
	var ps []nodePlacement
	if json.Unmarshal(call.Body, &ps) != nil || checkPlacements(ps) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": errNodePlacement.Error()})
		return
	}
	ans := nodePlacementAnswer{OK: true, Reach: []nodeReach{}}
	for _, p := range ps {
		kept, err := n.s.keepPlacement(p)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, failEnvelope(err))
			return
		}
		ans.Reach = append(ans.Reach, n.s.reachPlacement(r.Context(), kept))
	}
	writeJSON(w, http.StatusOK, ans)
}

func checkPlacements(ps []nodePlacement) error {
	seen := map[string]bool{}
	for _, p := range ps {
		if !slices.Contains(nodeDomains, p.Domain) || seen[p.Domain] || !restic.IsRemoteRepo(p.Repo) || restic.CheckLocation(p.Repo) != nil {
			return errNodePlacement
		}
		seen[p.Domain] = true
		if p.CAPEM != "" && !certificatesIn(p.CAPEM) {
			return errNodePlacement
		}
	}
	return nil
}

// certificatesIn reports whether pemText holds certificates and nothing else.
func certificatesIn(pemText string) bool {
	rest, found := []byte(pemText), false
	for {
		block, more := pem.Decode(rest)
		if block == nil {
			return found && len(bytes.TrimSpace(more)) == 0
		}
		if block.Type != "CERTIFICATE" {
			return false
		}
		if _, err := x509.ParseCertificate(block.Bytes); err != nil {
			return false
		}
		rest, found = more, true
	}
}

// keepPlacement stores p with its sign-in sealed, puts its certificate where
// restic trusts it and returns it as stored.
func (s *Service) keepPlacement(p nodePlacement) (store.NodePlacement, error) {
	i := slices.Index(nodeDomains, p.Domain)
	if i < 0 {
		return store.NodePlacement{}, errNodePlacement
	}
	// The certificate's file is named from nodeDomains rather than the request,
	// so it stays in the certs folder.
	domain := nodeDomains[i]
	creds, err := json.Marshal(p.Creds)
	if err != nil {
		return store.NodePlacement{}, err
	}
	enc, err := secret.Encrypt(s.cfg.AppKey, creds)
	if err != nil {
		return store.NodePlacement{}, err
	}
	if err := writeTrusted(filepath.Join(trust.Dir(s.cfg.DataDir), "node-"+domain+".pem"), p.CAPEM); err != nil {
		return store.NodePlacement{}, err
	}
	kept := store.NodePlacement{Domain: domain, Repo: p.Repo, CredsEnc: enc, CAPEM: p.CAPEM, Kept: p.Kept, SetAt: time.Now().Unix()}
	return kept, s.store.SetNodePlacement(kept)
}

// writeTrusted puts pemText into file in the certs folder, where restic
// trusts it, or takes file away when pemText is empty.
func writeTrusted(file, pemText string) error {
	if pemText == "" {
		err := os.Remove(file)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(pemText), 0o600)
}

// reachPlacement opens the repository of p as this node's backups will,
// without a lock.
func (s *Service) reachPlacement(ctx context.Context, p store.NodePlacement) nodeReach {
	ctx, cancel := context.WithTimeout(ctx, nodeReachWait)
	defer cancel()
	mode := s.placedMode(p)
	mode.NoLock = true
	if err := s.engine.RepoOpensErr(ctx, s.placedRepo(p), mode); err != nil {
		return nodeReach{Domain: p.Domain, Detail: scrubError(err)}
	}
	return nodeReach{Domain: p.Domain, Reached: true}
}

// placedSection is where home placed section domain of this node, and false
// off a node and before home placed it.
func (s *Service) placedSection(domain string) (store.NodePlacement, bool, error) {
	if !s.backsUpAsNode() {
		return store.NodePlacement{}, false, nil
	}
	ps, err := s.store.NodePlacements()
	if err != nil {
		return store.NodePlacement{}, false, err
	}
	i := slices.IndexFunc(ps, func(p store.NodePlacement) bool { return p.Domain == domain })
	if i < 0 {
		return store.NodePlacement{}, false, nil
	}
	return ps[i], true, nil
}

// placedRepo is the repository of p as this node opens it. One behind its own
// rest-server it opens on its own disk: p names the address home fetches it
// at, which the node may not reach from inside.
func (s *Service) placedRepo(p store.NodePlacement) string {
	if p.Kept {
		return s.keptRepoDir(p.Domain)
	}
	return p.Repo
}

// placedMode opens the repository of p with the password of the node key home
// holds a copy of, and with no sign-in but the one home sent. On an instance
// that runs on its own, the node key stays apart from its own backup key.
func (s *Service) placedMode(p store.NodePlacement) restic.Mode {
	mode := restic.Mode{Encrypted: true, Password: lockedPassword}
	if key, err := s.nodeKey(); err == nil {
		mode.Password, mode.Host = restickey.Derive(key), restickey.Host(key)
	} else {
		log.Printf("node: %v", err)
	}
	if p.Kept {
		return mode
	}
	creds, err := s.placementCreds(p)
	if err != nil {
		log.Printf("node: the sign-in home sent for the %s does not open: %v", p.Domain, err) //nolint:gosec // G706: the domain is one of nodeDomains
	}
	mode.Env, mode.NoAmbientCreds = cloudEnv(creds), true
	return mode
}

// placementCreds opens the sign-in home sent for a placement.
func (s *Service) placementCreds(p store.NodePlacement) (CloudCreds, error) {
	raw, err := secret.Decrypt(s.cfg.AppKey, p.CredsEnc)
	if err != nil {
		return CloudCreds{}, err
	}
	var c CloudCreds
	return c, json.Unmarshal(raw, &c)
}
