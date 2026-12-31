package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/group"
	"github.com/junkerderprovinz/bombvault/internal/keydeposit"
	"github.com/junkerderprovinz/bombvault/internal/mdns"
	"github.com/junkerderprovinz/bombvault/internal/restickey"
	"github.com/junkerderprovinz/bombvault/internal/secret"
	"github.com/junkerderprovinz/bombvault/internal/store"
	kitgroup "github.com/junkerderprovinz/parleyport/kit/group"
	"github.com/junkerderprovinz/parleyport/kit/lan"
	kitmember "github.com/junkerderprovinz/parleyport/kit/member"
	"github.com/junkerderprovinz/parleyport/kit/phrase"
	"github.com/junkerderprovinz/parleyport/kit/punch"
	"github.com/junkerderprovinz/parleyport/kit/relay"
)

// relayConnectPath is where an instance serving a relay answers, on the
// address it already has.
const relayConnectPath = "/relay/connect"

// relayBridgePath is where that relay joins two members for a stream or an
// upload it alone connects them for.
const relayBridgePath = "/relay/bridge"

// relayYggPath is where the members' Yggdrasil nodes link to the relay's node
// for their group.
const relayYggPath = "/relay/ygg"

func (s *Service) buildGroup() {
	s.groupOnce.Do(func() {
		s.groupMgr = group.NewManager(http.HandlerFunc(s.servePeer), s.store, s.cfg.HTTPOnly)
		s.relaySrv = relay.New()
		s.relaySrv.Admit = func(key string) bool {
			return s.relayServe.Load() && (s.groupMgr.AdmitsRelayKey(key) || s.fortressRelayKey(key))
		}
		// Behind a trusted reverse proxy the relay counts failed handshakes
		// per client, as the login throttle does, not per proxy.
		proxies := trustedPrefixes(s.cfg.TrustedProxies)
		s.relaySrv.TrustedProxies = func() []netip.Prefix { return proxies }
	})
}

// trustedPrefixes is nets as the relay takes them.
func trustedPrefixes(nets []net.IPNet) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(nets))
	for _, n := range nets {
		addr, ok := netip.AddrFromSlice(n.IP)
		if !ok {
			continue
		}
		bits, _ := n.Mask.Size()
		if addr.Is4In6() && bits >= 96 {
			bits -= 96
		}
		out = append(out, netip.PrefixFrom(addr.Unmap(), bits))
	}
	return out
}

// pairing returns the Manager of this instance's pairing group.
func (s *Service) pairing() *group.Manager {
	s.buildGroup()
	return s.groupMgr
}

// relayServer returns the relay this instance serves when the switch is on.
func (s *Service) relayServer() *relay.Server {
	s.buildGroup()
	return s.relaySrv
}

// StartGroup applies the stored group and starts listening for members on the
// local network. It runs once at boot.
func (s *Service) StartGroup() {
	s.pairing().Start()
	s.applyGroup()
	go s.renewDepositsLoop()
	go s.locateReceiver()
	go s.settleAllEarlierPulls(context.Background())
}

// StopGroup closes the relay connection, the discovery service and the
// relay this instance serves.
func (s *Service) StopGroup() {
	s.pairing().Close()
	s.serveSTUN(false)
	s.relayServer().Close()
}

// serveSTUN opens or closes the STUN responder of the relay this instance
// serves. Members ask it on the port of the relay's address, so it listens on
// the UDP twin of the web UI's port, where the router forwards that port.
func (s *Service) serveSTUN(on bool) {
	s.stunMu.Lock()
	defer s.stunMu.Unlock()
	if !on {
		if s.stun != nil {
			_ = s.stun.Close()
			s.stun = nil
		}
		return
	}
	if s.stun != nil {
		return
	}
	port := s.cfg.HTTPSPort
	if s.cfg.HTTPOnly {
		port = s.cfg.Port
	}
	addr := net.JoinHostPort(s.cfg.BindHost, strconv.Itoa(port))
	c, err := net.ListenPacket("udp", addr)
	if err != nil {
		log.Printf("relay: no STUN on UDP %s, members link through the relay alone: %v", addr, err)
		return
	}
	s.stun = c
	go func() { _ = punch.ServeSTUN(c) }()
}

// stunPort is the UDP port the STUN responder listens on, 0 while it is off.
func (s *Service) stunPort() uint16 {
	s.stunMu.Lock()
	defer s.stunMu.Unlock()
	if s.stun == nil {
		return 0
	}
	return s.stun.LocalAddr().(*net.UDPAddr).AddrPort().Port()
}

// groupSecret returns the stored group secret, or nil outside a group.
func (s *Service) groupSecret(g store.GroupState) ([]byte, error) {
	if len(g.SecretEnc) == 0 {
		return nil, nil
	}
	plain, err := secret.Decrypt(s.cfg.AppKey, g.SecretEnc)
	if err != nil {
		return nil, fmt.Errorf("the stored pairing secret could not be opened: %w", err)
	}
	if len(plain) != phrase.SecretLen {
		return nil, errors.New("the stored pairing secret has the wrong length")
	}
	return plain, nil
}

// applyGroup hands the stored group to the Manager. It runs at boot and after
// every change to the group, the relay settings or the instance name.
func (s *Service) applyGroup() {
	g, ok := s.applyGroupConfig()
	if !ok {
		return
	}
	// Connections admitted under the old key or before the switch went off
	// would otherwise stay open until they drop.
	s.relayServe.Store(g.RelayServe)
	s.relayServer().Revoke()
	s.serveSTUN(g.RelayServe && s.pairing().Active())
	s.groupApplied.Store(time.Now().UnixNano())
}

// applyGroupConfig hands the group what it runs on from the store and returns
// the state it read.
func (s *Service) applyGroupConfig() (store.GroupState, bool) {
	g, err := s.store.GetGroupState()
	if err != nil {
		log.Printf("group: %v", err)
		return g, false
	}
	sec, err := s.groupSecret(g)
	if err != nil {
		// Logged, because the instance looks paired while reaching nobody.
		log.Printf("group: %v; pairing is off until the phrase is entered again", err)
	}
	var seed []byte
	if sec != nil {
		if seed, err = s.depositSeed(); err != nil {
			log.Printf("group: the member key: %v", err)
			sec = nil
		}
	}
	s.pairing().Apply(group.Config{
		Secret:      sec,
		Seed:        seed,
		InstanceID:  g.InstanceID,
		Name:        s.pairName(),
		Deployment:  s.groupKind(),
		DirectURL:   s.directURL(g),
		Mode:        group.Mode(g.RelayMode),
		RelayURL:    g.RelayURL,
		ServedRelay: s.servedRelayURL(g),
		Store:       kitStore{s},
		Former:      s.formerRoster,
		OnRemoved:   s.removedFromGroup,
		OnRemove:    s.phoneTakenOut,
		Keeper:      moveKeeper{s},
		Fortress:    s.fortressNow,
	})
	return g, true
}

// servedRelayURL is where the members reach the relay this instance serves, ""
// while it serves none or nobody said where it is reached from outside.
func (s *Service) servedRelayURL(g store.GroupState) string {
	if !g.RelayServe || g.RelayServeURL == "" || !s.canServeRelay() {
		return ""
	}
	return strings.TrimSuffix(g.RelayServeURL, relayConnectPath) + relayConnectPath
}

// kitStore keeps the group's state as the kit writes it, sealed under the
// APP_KEY.
type kitStore struct{ s *Service }

func (k kitStore) Load() ([]byte, error) {
	enc, err := k.s.store.GroupKitState()
	if err != nil || len(enc) == 0 {
		return nil, err
	}
	return secret.Decrypt(k.s.cfg.AppKey, enc)
}

func (k kitStore) Save(raw []byte) error {
	enc, err := secret.Encrypt(k.s.cfg.AppKey, raw)
	if err != nil {
		return err
	}
	return k.s.store.SetGroupKitState(enc)
}

// formerRoster is every member whose key this instance pinned before the
// group ran on the kit, approved as it was: such a member had proven it holds
// the phrase, and its key is what it signs with now.
func (s *Service) formerRoster() (kitgroup.Roster, error) {
	pinned, err := s.store.MemberKeys()
	if err != nil {
		return kitgroup.Roster{}, err
	}
	peers, err := s.store.ListFleetPeers()
	if err != nil {
		return kitgroup.Roster{}, err
	}
	var r kitgroup.Roster
	for id, key := range pinned {
		kind, name := kitmember.KindInstance, ""
		var seen time.Time
		for _, p := range peers {
			if p.MemberID != id {
				continue
			}
			name, seen = p.Name, time.Unix(lastSeen(p), 0)
			if p.Kind != "" {
				kind = kitmember.KindMobile
			}
		}
		kid := kitmember.ID(kind, key)
		if kid == "" {
			continue
		}
		r.Members = append(r.Members, kitgroup.Member{ID: kid, Kind: kind, Key: key, State: kitgroup.StateApproved, Name: name, LastSeen: seen})
	}
	return r, nil
}

// removedFromGroup leaves the group after another instance took this one out
// of it.
func (s *Service) removedFromGroup() {
	log.Print("group: another instance took this one out of the group")
	if err := s.leaveGroup(); err != nil {
		log.Printf("group: leave: %v", err)
	}
}

// phoneTakenOut ends the receiver login and drops the plan of a phone that was
// refused or taken out of the group, which goes by kitID there.
func (s *Service) phoneTakenOut(kitID string) {
	id := group.PhoneIDOf(kitID)
	if id == "" {
		return
	}
	// A pinned phone keeps the id it was paired under, which need not come from its key.
	pinned, err := s.store.MemberKeys()
	if err != nil {
		log.Printf("group: %v", err)
	}
	for old, key := range pinned {
		if kitmember.ID(kitmember.KindMobile, key) == kitID {
			id = old
		}
	}
	if err := s.dropReceiverLogin(context.Background(), id); err != nil {
		log.Printf("receiver: end the login of phone %q: %v", id, err) //nolint:gosec // G706: the id is quoted
	}
	if err := s.store.DropPhonePlan(id); err != nil {
		log.Printf("group: drop the plan of phone %q: %v", id, err) //nolint:gosec // G706: the id is quoted
	}
}

// instanceDisplayName is the name other members show this instance under.
func instanceDisplayName(settings store.Settings) string {
	if name := strings.TrimSpace(settings.InstanceName); name != "" {
		return scrubRepoLocation(name)
	}
	return "BombVault"
}

// directURL is where this instance answers members on the local network: the
// address stored in g, learned from a browser or set by hand, or, when
// nothing better is known, its first LAN address on the port it listens on.
// The stored address is what a host or macvlan setup needs a reverse proxy
// hostname for and what a Docker bridge network needs at all, since the
// container's own address is never reachable from outside it.
func (s *Service) directURL(g store.GroupState) string {
	if addr := strings.TrimSpace(g.DirectURL); addr != "" {
		return addr
	}
	scheme, port := "https", s.cfg.HTTPSPort
	if s.cfg.HTTPOnly {
		scheme, port = "http", s.cfg.Port
	}
	// The desktop app listens on loopback alone and has no port here.
	ip := lan.LocalIPv4()
	if ip == "" || port == 0 {
		return ""
	}
	return scheme + "://" + ip + ":" + strconv.Itoa(port)
}

// directSettle is how long the stored direct address has to go unused by a
// signed-in browser before one on another host replaces it. A proxy hostname
// and the plain address can both be in use at once, and each swap between
// them drops the fortress's relay link.
var directSettle = 10 * time.Minute

// directUse is when a signed-in browser last reached this instance under its
// stored direct address. It is kept in memory only, so after a restart the
// first host seen may take over once.
type directUse struct {
	mu sync.Mutex
	at time.Time
}

// takes reports whether addr, the host a browser used just now, replaces
// stored as this instance's direct address.
func (d *directUse) takes(stored, addr string, now time.Time) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if addr != stored && stored != "" && now.Sub(d.at) < directSettle {
		return false
	}
	d.at = now
	return addr != stored
}

// learnDirectURL takes the scheme, host and port a browser used to reach
// this instance and stores it as the instance's own direct address, unless
// the stored one is still in use (see directSettle). localhost, a loopback
// or a link-local address is ignored: none of those mean anything to
// another instance on the network, and storing one would silence the real
// address underneath it. A new address goes into the announce at once, or
// members on the network keep the old one.
func (s *Service) learnDirectURL(r *http.Request) {
	addr := directAddressFromRequest(s.cfg.HTTPOnly, r)
	if addr == "" {
		return
	}
	g, err := s.store.GetGroupState()
	if err != nil || !s.directUse.takes(g.DirectURL, addr, time.Now()) {
		return
	}
	if err := s.store.LearnGroupDirectURL(addr); err != nil {
		log.Printf("group: learn this instance's direct address: %v", err)
		return
	}
	if g, ok := s.applyGroupConfig(); ok {
		s.announceInFortress(s.directURL(g))
	}
}

// directAddressFromRequest rebuilds scheme://host from a request the way
// originFor rebuilds an origin for WebAuthn, since both need what the
// browser's address bar actually shows rather than this container's own
// idea of its address.
func directAddressFromRequest(httpOnly bool, r *http.Request) string {
	host := strings.TrimSpace(r.Host)
	if host == "" || isLocalHost(host) {
		return ""
	}
	scheme := "https"
	if httpOnly {
		scheme = "http"
	}
	if fp := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")); fp != "" {
		if i := strings.IndexByte(fp, ','); i > 0 {
			fp = strings.TrimSpace(fp[:i])
		}
		if fp == "http" || fp == "https" {
			scheme = fp
		}
	}
	return scheme + "://" + host
}

// isLocalHost reports whether host, as found in a Host header (so possibly
// with a port and IPv6 brackets), names this machine to itself rather than
// an address another instance could dial.
func isLocalHost(host string) bool {
	h := host
	if hh, _, err := net.SplitHostPort(host); err == nil {
		h = hh
	}
	h = strings.Trim(h, "[]")
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && (ip.IsLoopback() || ip.IsLinkLocalUnicast())
}

// servePeer answers one call from a group member. Only the routes in
// peerRoutes exist here, so nothing else on this instance is reachable from
// the group however the main router grows.
func (s *Service) servePeer(w http.ResponseWriter, r *http.Request) {
	s.peerMux().ServeHTTP(w, r)
}

// peerRoute is one call a group member may make.
type peerRoute struct {
	pattern string
	handle  func(s *Service, w http.ResponseWriter, r *http.Request)
}

// peerRoutes is everything a group member can reach on this instance: the
// Fleet scorecard, a storage offer, the receiver this instance runs for the
// group and a login on it (also for a phone), what receiver and pull pairing need, the key this
// instance signs its calls with, who is in the group here and who is away,
// starting a check or one backup job, stopping a running backup, a request
// to replicate a ZFS item here, asking this instance to be Receiver or Fetcher with the
// answer and the withdrawal that go with it, a way into the shared
// repository this instance holds, what runs here and how it looks
// for the Android app, what a phone reports about its backups and the change of
// them that waits for it, a session for a phone of the group and the pages it
// opens away from home, the pages of this instance in a window of another one,
// the word that a member leaves the group, what the
// owner of a shared repository says about its upkeep, the keys a phone
// follows the group into a fortress with, whether this instance can be the
// asking one's node and the ask to become it, and the bare hello a blind
// probe gets.
// Settings, secrets and the phrase are not among them; a member holds the key
// to every backup already, so a session for its phone adds no reach the group
// did not have. A function rather than a variable, since the session route
// leads back here through the group it syncs.
func peerRoutes() []peerRoute {
	return []peerRoute{
		{"GET /api/group/peer/status", (*Service).handlePeerStatus},
		{"POST /api/group/peer/mesh-offer", (*Service).handlePeerMeshOffer},
		{"POST /api/group/peer/receiver", (*Service).handlePeerReceiver},
		{"POST /api/group/peer/phone-receiver", (*Service).handlePeerPhoneReceiver},
		{"POST /api/group/peer/phone-plan", (*Service).handlePeerPhonePlan},
		{"GET /api/group/peer/pairing", (*Service).handlePeerPairing},
		{"GET /api/group/peer/key", (*Service).handlePeerKey},
		{"GET /api/group/peer/members", (*Service).handlePeerMembers},
		{"POST /api/group/peer/check/{domain}", (*Service).handlePeerCheck},
		{"POST /api/group/peer/zfs-receive", (*Service).handlePeerZFSReceive},
		{"POST /api/group/peer/roles/ask", (*Service).handlePeerRoleAsk},
		{"POST /api/group/peer/roles/answer", (*Service).handlePeerRoleAnswer},
		{"POST /api/group/peer/roles/withdraw", (*Service).handlePeerRoleWithdraw},
		{"POST /api/group/peer/shared-repo/join", (*Service).handlePeerSharedJoin},
		{"POST /api/group/peer/shared-repo/joined", (*Service).handlePeerSharedJoined},
		{"POST /api/group/peer/shared-repo/leave", (*Service).handlePeerSharedLeave},
		{"POST /api/group/peer/shared-repo/answer", (*Service).handlePeerSharedAnswer},
		{"PUT /api/group/peer/deposit", (*Service).handlePeerDepositPut},
		{"DELETE /api/group/peer/deposit", (*Service).handlePeerDepositDelete},
		{"GET /api/group/peer/deposits", (*Service).handlePeerDeposits},
		{"POST /api/group/peer/deposit/release", (*Service).handlePeerDepositRelease},
		{"GET /api/group/peer/activity", (*Service).handlePeerActivity},
		{"POST /api/group/peer/run/{job}", (*Service).handlePeerRun},
		{"POST /api/group/peer/cancel", (*Service).handlePeerCancel},
		{"GET /api/group/peer/display-prefs", (*Service).handlePeerDisplayPrefs},
		{"GET /api/group/peer/about", (*Service).handlePeerAbout},
		{"POST /api/group/peer/session", (*Service).handlePeerSession},
		{"POST /api/group/peer/page", (*Service).handlePeerPage},
		{"POST " + windowPeerPath, (*Service).handlePeerWindow},
		{"POST /api/group/peer/leave", (*Service).handlePeerLeave},
		{"POST /api/group/peer/shared-upkeep", (*Service).handlePeerSharedUpkeep},
		{"POST /api/group/peer/shared-holder", (*Service).handlePeerSharedHolder},
		{"GET /api/group/peer/moved", (*Service).handleOldMoved},
		{"GET " + nodeOfferPeerPath, (*Service).handlePeerNodeOffer},
		{"POST " + nodeJoinPeerPath, (*Service).handlePeerNodeJoin},
		{"GET " + group.ProbePath, (*Service).handlePeerHello},
	}
}

func (s *Service) peerMux() http.Handler {
	s.peerMuxOnce.Do(func() {
		mux := http.NewServeMux()
		for _, pr := range peerRoutes() {
			handle := pr.handle
			mux.HandleFunc(pr.pattern, func(w http.ResponseWriter, r *http.Request) { handle(s, w, r) })
		}
		s.peerMuxHandler = mux
	})
	return s.peerMuxHandler
}

// The errors callMember returns. Whatever a member or a relay says about a
// failure stays in this instance's log: their text and status codes are not
// this instance's to show, and a member could otherwise learn through the
// page what an address it announced answers.
var (
	errMemberGone       = errors.New("that instance is not reachable in the group right now")
	errMemberSilent     = errors.New("that instance did not answer")
	errMemberUnreadable = errors.New("that instance sent an answer this one cannot read")
	errMemberRefused    = errors.New("that instance could not do this; its log says why")
)

// callMember asks a member one of the peerRoutes and decodes its JSON answer
// into out.
func (s *Service) callMember(ctx context.Context, memberID, method, path string, in, out any) error {
	var body []byte
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = b
	}
	status, raw, err := s.pairing().Call(ctx, memberID, method, path, body)
	if err != nil {
		return unanswered(method, path, memberID, err)
	}
	var env struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		log.Printf("group: %s %s to member %q answered HTTP %d without a readable body", method, path, memberID, status)
		return errMemberUnreadable
	}
	if !env.OK {
		log.Printf("group: %s %s to member %q answered HTTP %d: %q", method, path, memberID, status, env.Error)
		return errMemberRefused
	}
	if out != nil && json.Unmarshal(raw, out) != nil {
		return errMemberUnreadable
	}
	return nil
}

// unanswered is what callMember says about a call that got no answer from
// the member's group, err being why.
func unanswered(method, path, memberID string, err error) error {
	if errors.Is(err, group.ErrNotMember) || errors.Is(err, kitgroup.ErrRemoved) || errors.Is(err, kitgroup.ErrStranger) {
		return errMemberGone
	}
	log.Printf("group: %s %s to member %q: %v", method, path, memberID, err)
	// A guard in front of the member's group turned the call away, so the
	// member is there and its log says why.
	if turned := (*kitgroup.StatusError)(nil); errors.As(err, &turned) {
		return errMemberRefused
	}
	return errMemberSilent
}

// handlePeerStatus is the protection summary a member's Fleet page shows.
// GET /api/group/peer/status
func (s *Service) handlePeerStatus(w http.ResponseWriter, _ *http.Request) {
	settings, err := s.store.GetSettings()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	domains, err := s.domainStatusFrom(settings)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, fleetStatusResponse{
		OK:           true,
		InstanceName: s.pairName(),
		Version:      Version,
		Domains:      domains,
		DirectURL:    s.selfDirectURL(),
		Capabilities: peerCapabilities,
	})
}

// selfDirectURL is this instance's own direct address, fetched fresh so it
// reflects whatever was last learned or set. It is what this instance tells
// a member calling it over the relay, the address exchange a poll or a
// pairing already makes.
func (s *Service) selfDirectURL() string {
	g, err := s.store.GetGroupState()
	if err != nil {
		return ""
	}
	return s.directURL(g)
}

// handlePeerHello says which id this instance goes by, to a member that does
// not know it yet, where its pages are, for a phone at home, and which relay
// it serves, for a phone to follow.
// GET /api/group/peer/hello
func (s *Service) handlePeerHello(w http.ResponseWriter, _ *http.Request) {
	g, err := s.store.GetGroupState()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, group.Hello{
		OK:          true,
		InstanceID:  g.InstanceID,
		Name:        s.pairName(),
		Version:     Version,
		DirectURL:   s.directURL(g),
		ExpectsJoin: s.expectingJoin(),
		ServedRelay: s.servedRelayURL(g),
	})
}

// peerMembersAnswer is the group as this instance sees it, for a member that
// reaches only some of it, such as a phone that met the group over the relay
// while an instance was shut down.
type peerMembersAnswer struct {
	OK       bool           `json:"ok"`
	Members  []group.Member `json:"members"`
	Away     []awayMember   `json:"away"`
	Settling bool           `json:"settling"`
	// Behind are the devices left behind when the group on the old phrase
	// closed, which none of the other lists carries.
	Behind []group.LeftBehind `json:"behind"`
}

// handlePeerMembers answers with the members in reach here and the ones that
// keep their row while they are away, the same lists GET /api/group gives the
// page. GET /api/group/peer/members
func (s *Service) handlePeerMembers(w http.ResponseWriter, _ *http.Request) {
	members, away, settling, err := s.groupRoster(time.Now())
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, peerMembersAnswer{OK: true, Members: members, Away: away, Settling: settling, Behind: s.behindMove()})
}

// peerPairing is what a member hands out so another member can watch or pull
// its repositories: where they are and, once the request between the two is
// allowed, the restic password that opens them. The APP_KEY never leaves the
// instance.
type peerPairing struct {
	OK             bool           `json:"ok"`
	InstanceName   string         `json:"instanceName"`
	ResticPassword string         `json:"resticPassword"`
	Repos          []pairableRepo `json:"repos"`
	DirectURL      string         `json:"directUrl,omitempty"`
	// KeyLocked says the password was granted but cannot be read there,
	// because that instance's backup key is locked.
	KeyLocked bool `json:"keyLocked,omitempty"`
}

// pairableRepo is one repository location a member offers, with any
// credential in the URL removed.
type pairableRepo struct {
	Domain   string `json:"domain"`
	Name     string `json:"name"`
	Location string `json:"location"`
}

// handlePeerPairing answers a member that pairs a receiver or a pull source
// with this instance. It names the repositories of the sections this instance
// asked the member to keep or to fetch, and adds the restic password once the
// member has allowed that request. GET /api/group/peer/pairing
func (s *Service) handlePeerPairing(w http.ResponseWriter, r *http.Request) {
	// A call without a body carries no proof and is refused below.
	var proof peerProof
	if err := json.NewDecoder(io.LimitReader(r.Body, peerRoleBodyMax)).Decode(&proof); err != nil && !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "malformed pairing request"})
		return
	}
	caller, ok := s.roleAsker(r)
	if ok {
		if err := s.verifyMember(r.Context(), caller, keydeposit.ProofPairing, nil, proof); err != nil {
			writeJSON(w, http.StatusForbidden, failEnvelope(err))
			return
		}
	}
	var grant pairingGrant
	if ok {
		var err error
		if grant, err = s.pairingGrantFor(caller); err != nil {
			writeJSON(w, http.StatusOK, failEnvelope(err))
			return
		}
	}
	if len(grant.sections) == 0 {
		writeJSON(w, http.StatusOK, failEnvelope(errPeerNotAsked))
		return
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	repos, err := s.pairableRepos(settings)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	repos = slices.DeleteFunc(repos, func(p pairableRepo) bool { return !slices.Contains(grant.sections, p.Domain) })
	ans := peerPairing{OK: true, InstanceName: s.pairName(), Repos: repos, DirectURL: s.selfDirectURL()}
	if grant.password {
		ans.ResticPassword = s.resticPassword()
		ans.KeyLocked = ans.ResticPassword == ""
	}
	writeJSON(w, http.StatusOK, ans)
}

// pairableRepos lists the locations another instance could reach: every
// off-site target and every domain whose own path is a remote repository.
// rclone locations are left out, since they only resolve with this
// instance's rclone configuration.
func (s *Service) pairableRepos(settings store.Settings) ([]pairableRepo, error) {
	out := []pairableRepo{}
	for _, domain := range []string{"containers", "vms", "files", "zfs", "flash", "config"} {
		if loc := strings.TrimSpace(domainPathRaw(domain, settings)); isRemoteLocation(loc) {
			out = append(out, pairableRepo{Domain: domain, Location: scrubRepoLocation(loc)})
		}
	}
	targets, err := s.store.ListOffsiteTargets()
	if err != nil {
		return nil, err
	}
	for _, t := range targets {
		if loc := strings.TrimSpace(t.Repo); loc != "" && !isRcloneLocation(loc) {
			out = append(out, pairableRepo{Domain: t.Domain, Name: scrubRepoLocation(t.Name), Location: scrubRepoLocation(loc)})
		}
	}
	return out, nil
}

func isRemoteLocation(loc string) bool {
	return loc != "" && !isRcloneLocation(loc) && strings.Contains(loc, ":")
}

// handlePeerCheck starts an integrity check of one domain for a member's
// Fleet page and answers at once, since a check outlasts any call timeout.
// POST /api/group/peer/check/{domain}
func (s *Service) handlePeerCheck(w http.ResponseWriter, r *http.Request) {
	domain := r.PathValue("domain")
	if !checkableDomain(domain) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "unknown domain"})
		return
	}
	go func() {
		if err := s.CheckDomain(s.StopContext(), domain, "local"); err != nil {
			log.Printf("group: check of %s asked for by a member: %v", domain, scrubError(err)) //nolint:gosec // G706: domain comes from a fixed set
		}
	}()
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"started": true}))
}

// groupView is what GET /api/group answers with. It never carries the
// phrase, which has its own route behind the password.
type groupView struct {
	OK          bool           `json:"ok"`
	Active      bool           `json:"active"`
	InstanceID  string         `json:"instanceId"`
	Name        string         `json:"name"`
	PasswordSet bool           `json:"passwordSet"`
	Members     []group.Member `json:"members"`
	// Away is every member with a row here that is not in reach now, and
	// Settling whether the group may still be coming back after a restart,
	// in which case one that is away is not known to be gone.
	Away     []awayMember `json:"away"`
	Settling bool         `json:"settling"`
	Relay    relayView    `json:"relay"`
	// JoinedAgo is how many seconds ago this instance created or joined its
	// group, and MemberSeen whether another member has shown up since. The
	// page tells a group waiting for its second instance from one that never
	// forms by them, on the server's clock rather than the browser's.
	JoinedAgo  int64 `json:"joinedAgo"`
	MemberSeen bool  `json:"memberSeen"`
	// CreatedHere says the group's phrase was made here rather than entered.
	CreatedHere bool `json:"createdHere"`
	// Waiting are the members that wait for a person here to let them in,
	// and the ones this instance waits for there.
	Waiting []group.Waiting `json:"waiting"`
	// Older names the devices that hold the phrase but still run a version
	// from before the group ran on the kit, which no member reaches.
	Older []string `json:"older"`
	// Fortress says the group moved into the fortress and runs on its
	// phrase, and OldPhrase names the members that have not followed yet.
	Fortress  bool     `json:"fortress"`
	OldPhrase []string `json:"oldPhrase"`
	// Behind are the devices that had not followed when the group on the
	// old phrase closed, 30 days after the move at the latest. They are not
	// among the ones Away lists.
	Behind []group.LeftBehind `json:"behind"`
	// Fingerprint is this instance's key as another instance shows it while
	// this one waits there, empty outside a group.
	Fingerprint string `json:"fingerprint,omitempty"`
	// PlannedBy is what the members call the home that plans this
	// instance's backups, empty while it plans them itself.
	PlannedBy string `json:"plannedBy,omitempty"`
	// SelfAddress is this instance's own address on the local network, as
	// announced to other members: learned from a browser or, failing that,
	// this host's own LAN address.
	SelfAddress string `json:"selfAddress"`
	// OwnAddresses are the addresses this instance found for itself: its
	// IPv4 addresses on the local network, then the host name it announces
	// over mDNS while it does.
	OwnAddresses []string `json:"ownAddresses"`
}

type relayView struct {
	Mode       string `json:"mode"`
	URL        string `json:"url"`
	ProjectURL string `json:"projectUrl"`
	Connected  bool   `json:"connected"`
	// Fortress says the fortress dials the relay, so Connected is its link
	// and not the pairing's.
	Fortress bool `json:"fortress"`
	Serve    bool `json:"serve"`
	// ServeURL is where the others reach the relay served here. Without it
	// they hear of none and stay on theirs.
	ServeURL string `json:"serveUrl"`
	CanServe bool   `json:"canServe"`
	// ServeClients is how many instances use this one as their relay now.
	ServeClients int `json:"serveClients"`
	// Usage is what the relay carried for the group today, nil while the
	// relay has said nothing.
	Usage *relayUsage `json:"usage,omitempty"`
	// Follows names the instance of the group whose served relay this one is
	// connected to and calls over first.
	Follows string `json:"follows,omitempty"`
}

// relayUsage counts in bytes. Daily is 0 for a relay without a limit.
type relayUsage struct {
	Used  int64 `json:"used"`
	Daily int64 `json:"daily"`
}

func (h *Handler) groupViewNow() (groupView, error) {
	g, err := h.store.GetGroupState()
	if err != nil {
		return groupView{}, err
	}
	clients := 0
	if g.RelayServe {
		clients = h.svc.relayServer().Len()
	}
	now := time.Now()
	members, away, settling, err := h.svc.groupRoster(now)
	if err != nil {
		return groupView{}, err
	}
	if len(members) > 0 && g.MemberSeenAt.IsZero() {
		if err := h.store.MarkGroupMemberSeen(now); err != nil {
			return groupView{}, err
		}
		g.MemberSeenAt = now
	}
	var joinedAgo int64
	if !g.JoinedAt.IsZero() {
		joinedAgo = max(int64(now.Sub(g.JoinedAt).Seconds()), 0)
	}
	fingerprint := ""
	if h.svc.pairing().Active() {
		if seed, err := h.svc.depositSeed(); err == nil {
			fingerprint = kitmember.Fingerprint(keydeposit.OwnerKey(seed))
		}
	}
	connected := h.svc.pairing().RelayConnected()
	f := h.svc.fortressNow()
	if f != nil {
		connected = f.RelayConnected()
	}
	var usage *relayUsage
	if use, ok := h.svc.pairing().RelayUsage(); ok {
		usage = &relayUsage{Used: use.Used, Daily: use.Daily}
	}
	canServe := h.svc.canServeRelay()
	serve := g.RelayServe && canServe
	follows := ""
	if !serve {
		follows = h.svc.pairing().RelayFollowed()
	}
	return groupView{
		OK:          true,
		Fingerprint: fingerprint,
		Active:      h.svc.pairing().Active(),
		InstanceID:  g.InstanceID,
		Name:        h.svc.pairName(),
		PasswordSet: !h.signInOpen(),
		Members:     members,
		Away:        away,
		Settling:    settling,
		Waiting:     h.svc.pairing().Waiting(),
		Older:       h.svc.pairing().Older(),
		Relay: relayView{
			Mode:         g.RelayMode,
			URL:          g.RelayURL,
			ProjectURL:   relay.DefaultURL,
			Connected:    connected,
			Fortress:     f != nil,
			Serve:        serve,
			ServeURL:     g.RelayServeURL,
			CanServe:     canServe,
			ServeClients: clients,
			Usage:        usage,
			Follows:      follows,
		},
		JoinedAgo:    joinedAgo,
		MemberSeen:   !g.MemberSeenAt.IsZero(),
		CreatedHere:  h.svc.madeHereNow(g),
		Fortress:     h.svc.pairing().Following(),
		OldPhrase:    h.svc.onOldPhrase(),
		Behind:       h.svc.behindMove(),
		PlannedBy:    h.svc.plannerName(members, away),
		SelfAddress:  h.svc.directURL(g),
		OwnAddresses: h.ownAddresses(),
	}, nil
}

func (h *Handler) ownAddresses() []string {
	out := append([]string{}, mdns.Addresses()...)
	if h.announcedOnHostOnly() {
		return out
	}
	h.mdns.mu.Lock()
	defer h.mdns.mu.Unlock()
	if h.mdns.responder != nil {
		out = append(out, h.mdns.responder.Service().Host+".local")
	}
	return out
}

func (h *Handler) writeGroupView(w http.ResponseWriter) {
	v, err := h.groupViewNow()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// handleGroup reports whether this instance is paired, its members and its
// relay settings. GET /api/group
func (h *Handler) handleGroup(w http.ResponseWriter, _ *http.Request) {
	h.writeGroupView(w)
}

// handleGroupCreate starts a group and answers with its phrase, the only time
// the phrase is handed out without the password being entered again. Pairing
// works without a login password too; the page then warns that anyone who can
// open it can read the words and, through the group, ask every member for its
// restic password. An instance already in a group has to leave it first, since
// a new secret would cut off every member of the old one.
// POST /api/group/phrase
func (h *Handler) handleGroupCreate(w http.ResponseWriter, r *http.Request) {
	if !h.staysHome(w, r, func() (bool, error) { return h.svc.trustsMember("") }) {
		return
	}
	if h.svc.pairing().Active() {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "code": "groupExists", "error": "this instance is already paired; leave the group first to start a new one"})
		return
	}
	sec, words, err := phrase.New()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if err := h.storeGroupSecret(sec); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	g, err := h.store.GetGroupState()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	h.svc.madeHere.Store(&g.SecretEnc)
	if err := h.svc.AdoptGroupPhrase(false); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	v, err := h.groupViewNow()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	h.svc.expectJoinIfAsked(r)
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"phrase": words, "group": v}))
}

func (h *Handler) storeGroupSecret(sec []byte) error {
	if err := h.keepGroupSecret(sec); err != nil {
		return err
	}
	h.svc.applyGroup()
	return nil
}

// keepGroupSecret stores sec as the group's secret without opening the
// group on it.
func (h *Handler) keepGroupSecret(sec []byte) error {
	var enc []byte
	if sec != nil {
		sealed, err := secret.Encrypt(h.cfg.AppKey, sec)
		if err != nil {
			return err
		}
		enc = sealed
	}
	return h.store.SetGroupSecret(enc, time.Now())
}

// madeHereNow reports whether g runs on the phrase this instance made.
func (s *Service) madeHereNow(g store.GroupState) bool {
	made := s.madeHere.Load()
	return made != nil && bytes.Equal(*made, g.SecretEnc)
}

// handleGroupHide tells this instance that the window which showed its words
// to add an instance closed, so it expects none any more.
// DELETE /api/group/phrase/show
func (h *Handler) handleGroupHide(w http.ResponseWriter, _ *http.Request) {
	h.svc.stopExpecting()
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}

// handleGroupShow shows the phrase again, to somebody who signed in moments
// ago or typed the password again: a session may be open on an unattended
// screen, and the phrase lets any instance into the group.
// POST /api/group/phrase/show
func (h *Handler) handleGroupShow(w http.ResponseWriter, r *http.Request) {
	if !crossOriginGuard(w, r) || !h.fresh(w, r, "showing the phrase") {
		return
	}
	g, err := h.store.GetGroupState()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	sec, err := h.svc.groupSecret(g)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if sec == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "this instance is not paired"})
		return
	}
	words, err := phrase.Encode(sec)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	h.svc.expectJoinIfAsked(r)
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"phrase": words}))
}

// handleGroupJoin joins the group a phrase belongs to, leaving any group this
// instance was in. A phrase that does not decode is answered with the reason
// and the word at fault, so the page can point at it in the reader's
// language. POST /api/group/join
func (h *Handler) handleGroupJoin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Phrase string `json:"phrase"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	sec, err := phrase.Decode(body.Phrase)
	if err != nil {
		var de *phrase.DecodeError
		if errors.As(err, &de) {
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":       false,
				"error":    strings.TrimPrefix(de.Error(), "phrase: "),
				"reason":   de.Reason,
				"word":     de.Word,
				"position": de.Position,
				"count":    de.Count,
			})
			return
		}
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if !h.staysHome(w, r, func() (bool, error) { return h.svc.trustsMember("") }) {
		return
	}
	// Other words leave the ones this instance is on first. Their members
	// would otherwise stay away here for good, and keep this instance away
	// there. They hear of the leave at once, so the fortress of the new words
	// is asked first whether it takes this instance at all.
	cur := h.svc.phraseSecret()
	kept := false
	switch {
	case cur != nil && bytes.Equal(cur, sec):
	case cur != nil:
		err = h.svc.fortressTakes(sec)
		if err == nil {
			err = h.leavePairing(r.Context())
		}
		if err == nil {
			err, kept = h.keepGroupSecret(sec), true
		}
	default:
		err, kept = h.keepGroupSecret(sec), true
	}
	if err == nil {
		err = h.svc.AdoptGroupPhrase(true)
	}
	if errors.Is(err, errShutOut) {
		// The fortress's members turned this instance away, so it keeps no
		// part of their words.
		if kept {
			err = errors.Join(err, h.svc.leaveGroup())
		}
		writeFortressError(w, err)
		return
	}
	// The group asks the members to approve this instance, so it opens only
	// once the fortress took it.
	h.svc.applyGroup()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	h.svc.trustJoined()
	h.writeGroupView(w)
}

// handleGroupLeave tells the members in reach that this instance leaves,
// forgets the group secret and drops the members' Fleet rows. Receivers and
// pull sources stay, and pair again once this instance joins the group again.
// The phones lose their receiver logins.
// DELETE /api/group
func (h *Handler) handleGroupLeave(w http.ResponseWriter, r *http.Request) {
	if err := h.leavePairing(r.Context()); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	h.writeGroupView(w)
}

// phraseSecret is the secret of the one phrase this instance is on: the
// fortress's, or the group's outside one. A phrase this instance cannot
// open is none.
func (s *Service) phraseSecret() []byte {
	if m, err := s.store.FortressMembership(); err == nil && m.Joined() {
		if sec, err := secret.Decrypt(s.cfg.AppKey, m.SecretEnc); err == nil {
			return sec
		}
	}
	g, err := s.store.GetGroupState()
	if err != nil {
		return nil
	}
	sec, err := s.groupSecret(g)
	if err != nil {
		return nil
	}
	return sec
}

// leavePairing takes this instance out of its group and its fortress
// together, since both run on the one phrase: the members in reach hear it,
// and their keys and Fleet rows go.
func (h *Handler) leavePairing(ctx context.Context) error {
	h.svc.tellMembersLeaving(ctx)
	if err := h.svc.LeaveFortress(); err != nil && !errors.Is(err, errNoFortress) {
		return err
	}
	if err := h.svc.forgetGroup(); err != nil {
		return err
	}
	return h.storeGroupSecret(nil)
}

// leaveGroup leaves the group without telling anybody.
func (s *Service) leaveGroup() error {
	if err := s.forgetGroup(); err != nil {
		return err
	}
	if err := s.store.SetGroupSecret(nil, time.Now()); err != nil {
		return err
	}
	s.applyGroup()
	return nil
}

// forgetGroup drops what this instance keeps of its group's members.
func (s *Service) forgetGroup() error {
	if err := s.endPhoneLogins(context.Background()); err != nil {
		return err
	}
	if err := s.store.ForgetMemberKeys(); err != nil {
		return err
	}
	if err := s.store.SetGroupKitState(nil); err != nil {
		return err
	}
	return s.store.DropMemberFleetPeers("")
}

// endPhoneLogins takes back the receiver logins of the group's phones, so a
// lost phone cannot reach its folder after the group is left. Their users stay
// reserved and their backups stay, as after a removal.
func (s *Service) endPhoneLogins(ctx context.Context) error {
	rows, err := s.store.ListFleetPeers()
	if err != nil {
		return err
	}
	for _, p := range rows {
		if p.Kind != "android" || p.MemberID == "" {
			continue
		}
		if err := s.dropReceiverLogin(ctx, p.MemberID); err != nil {
			return err
		}
	}
	return nil
}

// leaveNoticeTimeout bounds telling the members about a leave, so a member out
// of reach holds the page up only briefly.
const leaveNoticeTimeout = 5 * time.Second

// tellMembersLeaving lets every instance in reach know that this one leaves
// the group, so each takes it off its list at once.
func (s *Service) tellMembersLeaving(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, leaveNoticeTimeout)
	defer cancel()
	var wg sync.WaitGroup
	for _, m := range s.pairing().Members() {
		if m.Kind != "" {
			continue
		}
		proof, err := s.signCall(keydeposit.ProofLeave, m.ID, nil)
		if err != nil {
			log.Printf("group: sign the leave for member %q: %v", m.ID, err)
			continue
		}
		wg.Go(func() {
			_ = s.callMember(ctx, m.ID, http.MethodPost, "/api/group/peer/leave", proof, nil) //nolint:errcheck // callMember logs what went wrong, and the leave goes ahead anyway
		})
	}
	wg.Wait()
}

// handlePeerLeave takes a member that leaves the group off this instance's
// lists: its Fleet row goes, and the group keeps it out of the members until
// its relay connection and announces are gone. Its key stays approved, so it
// comes back as it was when it joins again.
// POST /api/group/peer/leave
func (s *Service) handlePeerLeave(w http.ResponseWriter, r *http.Request) {
	var proof peerProof
	if err := json.NewDecoder(io.LimitReader(r.Body, peerRoleBodyMax)).Decode(&proof); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "malformed leave"})
		return
	}
	sender, ok := s.roleAsker(r)
	if !ok {
		refuseUnnamedPeer(w)
		return
	}
	if err := s.verifyMember(r.Context(), sender, keydeposit.ProofLeave, nil, proof); err != nil {
		writeJSON(w, http.StatusForbidden, failEnvelope(err))
		return
	}
	s.pairing().Forget(sender)
	if err := s.store.DropMemberFleetPeers(sender); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}

// handleGroupRelay changes how this instance reaches members elsewhere and
// whether it serves a relay itself. Each field is optional, so a control
// saves only what it changed. PUT /api/group/relay
func (h *Handler) handleGroupRelay(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mode     *string `json:"mode"`
		URL      *string `json:"url"`
		Serve    *bool   `json:"serve"`
		ServeURL *string `json:"serveUrl"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	g, err := h.store.GetGroupState()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if body.Mode != nil {
		if !group.ValidMode(group.Mode(*body.Mode)) {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "the relay mode must be project or own"})
			return
		}
		g.RelayMode = *body.Mode
	}
	if body.URL != nil {
		u, msg := normalizeRelayURL(*body.URL)
		if msg != "" {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": msg})
			return
		}
		g.RelayURL = u
	}
	if body.ServeURL != nil {
		u, msg := normalizeRelayURL(*body.ServeURL)
		if msg != "" {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": msg})
			return
		}
		g.RelayServeURL = u
	}
	if body.Serve != nil {
		if *body.Serve && !h.svc.canServeRelay() {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "the others cannot reach the desktop app, so it serves no relay"})
			return
		}
		g.RelayServe = *body.Serve
	}
	if err := h.store.SetGroupRelay(g.RelayMode, g.RelayURL, g.RelayServe); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if err := h.store.SetGroupServeURL(g.RelayServeURL); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	h.svc.applyGroup()
	// The fortress reaches its members through the same relay.
	if h.svc.fortressNow() != nil || h.svc.steppedOut() {
		h.svc.reopenFortress()
	}
	h.writeGroupView(w)
}

// normalizeRelayURL trims a pasted relay address and puts https:// in front
// of a bare host, since the domain given to a reverse proxy is what people
// type. https rather than http, because the insecure guess is the one that
// costs something.
func normalizeRelayURL(raw string) (string, string) {
	v := strings.TrimRight(strings.TrimSpace(raw), "/")
	if v == "" {
		return "", ""
	}
	if !strings.Contains(v, "://") {
		v = "https://" + v
	}
	u, err := url.Parse(v)
	if err != nil || u.Host == "" || !slices.Contains([]string{"http", "https", "ws", "wss"}, u.Scheme) {
		return "", "this is not a relay address; use wss://, https:// or a host name"
	}
	if u.User != nil {
		return "", "a relay address carries no user name or password"
	}
	return v, ""
}

// handleRelayConnect is the relay socket while this instance serves one. It
// admits this group's key only, and with the switch off it answers like a
// version without the feature. GET /relay/connect
func (h *Handler) handleRelayConnect(w http.ResponseWriter, r *http.Request) {
	g, err := h.store.GetGroupState()
	if err != nil || !g.RelayServe || !h.svc.pairing().Active() {
		http.NotFound(w, r)
		return
	}
	h.svc.relayServer().ServeHTTP(w, r)
}

// handleRelayBridge is the bridge of the relay this instance serves, under the
// same switch as its socket. GET /relay/bridge
func (h *Handler) handleRelayBridge(w http.ResponseWriter, r *http.Request) {
	g, err := h.store.GetGroupState()
	if err != nil || !g.RelayServe || !h.svc.pairing().Active() {
		http.NotFound(w, r)
		return
	}
	h.svc.relayServer().ServeBridge(w, r)
}

// handleRelayYggdrasil takes the links of the members' Yggdrasil nodes to the
// relay this instance serves, under the same switch as its socket.
// GET /relay/ygg
func (h *Handler) handleRelayYggdrasil(w http.ResponseWriter, r *http.Request) {
	g, err := h.store.GetGroupState()
	if err != nil || !g.RelayServe || !h.svc.pairing().Active() {
		http.NotFound(w, r)
		return
	}
	h.svc.relayServer().ServeYggdrasil(w, r)
}

// handleGroupCall answers a member's direct call on the local network, of the
// group or of the fortress. It is public like the relay socket: the call is
// signed and sealed with keys only members hold. POST /api/group/call
func (h *Handler) handleGroupCall(w http.ResponseWriter, r *http.Request) {
	if f := h.svc.fortressNow(); f != nil {
		h.svc.fortressDirect(f).ServeHTTP(w, r)
		return
	}
	if d := h.svc.directWhileOut(); d != nil {
		d.ServeHTTP(w, r)
		return
	}
	// While the fortress closes or opens again, the pairing it is leaving and
	// the group on the old phrase answer for a moment. They would refuse the
	// fortress's members as strangers, which they give up on, while a group
	// that is not open is waited out.
	if _, member, _ := h.svc.fortressMembership(); member {
		http.NotFound(w, r)
		return
	}
	h.svc.pairing().ServeDirect(w, r)
}

// handleApproveMember lets in a member that waits for approval, under its id
// in the group. POST /api/group/members/{id}/approve
func (h *Handler) handleApproveMember(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := h.svc.pairing().Approve(id); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	// A phone among them answers to whoever let it in.
	if err := h.store.SetPhoneAccount(id, creator(r)); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	h.writeGroupView(w)
}

// handleRefuseMember turns away a member that waits for approval, for good:
// its key stays shut out. POST /api/group/members/{id}/refuse
func (h *Handler) handleRefuseMember(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := h.svc.pairing().Remove(id); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	// The pairing inside a fortress has no OnRemove.
	h.svc.phoneTakenOut(id)
	h.writeGroupView(w)
}

// handleMemberRepos lists the repository locations a member offers, for the
// receiver and pull forms. The restic password stays on the server.
// GET /api/group/members/{id}/repos
func (h *Handler) handleMemberRepos(w http.ResponseWriter, r *http.Request) {
	var p peerPairing
	if err := h.svc.askPairing(r.Context(), r.PathValue("id"), &p); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"instanceName": p.InstanceName, "repos": p.Repos}))
}

// askPairing asks a member, in a signed call, where its repositories are and
// for the restic password that opens them.
func (s *Service) askPairing(ctx context.Context, memberID string, out *peerPairing) error {
	proof, err := s.signCall(keydeposit.ProofPairing, memberID, nil)
	if err != nil {
		return err
	}
	return s.callMember(ctx, memberID, http.MethodGet, "/api/group/peer/pairing", proof, out)
}

// pairedPassword asks a member for its restic password and returns it sealed
// under this instance's key, ready to store, with the locations the member
// offers. role is what this instance takes for the member, Receiver or
// Fetcher: the member gives its password only to an instance it asked for one
// of them.
func (s *Service) pairedPassword(ctx context.Context, memberID, role string) ([]byte, []pairableRepo, error) {
	if strings.TrimSpace(memberID) == "" {
		return nil, nil, errors.New("choose the instance this belongs to")
	}
	s.retellRoleAnswer(ctx, memberID, role)
	var p peerPairing
	if err := s.askPairing(ctx, memberID, &p); err != nil {
		// The member's own words stay in its log, but this box knows why.
		if errors.Is(err, errMemberRefused) && !s.memberAsked(memberID) {
			return nil, nil, errMemberNotAsked
		}
		return nil, nil, err
	}
	switch {
	case p.KeyLocked:
		return nil, nil, errPasswordLocked
	case p.ResticPassword == "":
		return nil, nil, errPasswordHeld
	}
	if !resticPasswordRe.MatchString(p.ResticPassword) {
		return nil, nil, errors.New("the other instance sent no usable restic password")
	}
	enc, err := secret.Encrypt(s.cfg.AppKey, []byte(p.ResticPassword))
	return enc, p.Repos, err
}

// openResticPassword returns a stored restic password in the clear.
func (s *Service) openResticPassword(enc []byte) (string, error) {
	if len(enc) == 0 {
		return "", errors.New("pair this entry with its instance again: it has no restic password yet")
	}
	plain, err := secret.Decrypt(s.cfg.AppKey, enc)
	if err != nil {
		return "", errors.New("the stored restic password could not be opened")
	}
	return string(plain), nil
}

// ConvertLegacyAppKeys replaces every APP_KEY a receiver or pull source
// stored before pairing existed with the restic password derived from it, so
// those entries keep working and no other instance's master key stays on
// disk. It runs at boot and does nothing once every row is converted. After a
// conversion it compacts the database, since SQLite keeps the old bytes in
// free pages and the write-ahead log.
func (s *Service) ConvertLegacyAppKeys() error {
	converted := 0
	convert := func(enc []byte) ([]byte, error) {
		plain, err := secret.Decrypt(s.cfg.AppKey, enc)
		if err != nil {
			return nil, err
		}
		key := string(plain)
		if !foreignKeyRe.MatchString(key) {
			return nil, errors.New("the stored APP_KEY is not 64 lowercase hex characters")
		}
		return secret.Encrypt(s.cfg.AppKey, []byte(resticPasswordFor(key)))
	}

	repos, err := s.store.ListReceivedRepos()
	if err != nil {
		return err
	}
	for _, rr := range repos {
		if len(rr.LegacyAppKeyEnc) == 0 {
			continue
		}
		enc, err := convert(rr.LegacyAppKeyEnc)
		if err != nil {
			log.Printf("group: received repository %s keeps no password and has to be paired again: %v", rr.ID, err) //nolint:gosec // G706: an opaque store id
		}
		rr.ResticPasswordEnc, rr.LegacyAppKeyEnc = enc, nil
		if err := s.store.UpdateReceivedRepo(rr); err != nil {
			return err
		}
		converted++
	}

	sources, err := s.store.ListPullSources()
	if err != nil {
		return err
	}
	for _, ps := range sources {
		if len(ps.LegacyAppKeyEnc) == 0 {
			continue
		}
		enc, err := convert(ps.LegacyAppKeyEnc)
		if err != nil {
			log.Printf("group: pull source %s keeps no password and has to be paired again: %v", ps.ID, err) //nolint:gosec // G706: an opaque store id
		}
		ps.ResticPasswordEnc, ps.LegacyAppKeyEnc = enc, nil
		if err := s.store.UpdatePullSource(ps); err != nil {
			return err
		}
		converted++
	}
	if converted == 0 {
		return nil
	}
	return s.store.Compact()
}

// resticPasswordRe is the shape restickey.Derive produces.
var resticPasswordRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

// resticPassword is this instance's own repository password, the one thing
// about its keys a member receives.
func (s *Service) resticPassword() string {
	key, err := s.backupKey()
	if err != nil {
		return ""
	}
	return resticPasswordFor(key)
}

func resticPasswordFor(appKey string) string { return restickey.Derive(appKey) }
