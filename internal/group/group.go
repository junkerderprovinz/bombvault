// Package group connects the BombVault instances that share one pairing
// phrase, and the phones paired with them, through the parleyport kit.
//
// The kit addresses every member by an id made from its member key. BombVault
// keeps the ids its members had before, in its tables and in what they sign,
// so this package translates: a member's key is pinned under its BombVault id
// in the Directory, and a key pinned nowhere yet is asked for its id once.
package group

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/parleyport/kit/fortress"
	kitgroup "github.com/junkerderprovinz/parleyport/kit/group"
	"github.com/junkerderprovinz/parleyport/kit/keys"
	"github.com/junkerderprovinz/parleyport/kit/lan"
	"github.com/junkerderprovinz/parleyport/kit/member"
	"github.com/junkerderprovinz/parleyport/kit/relay"
)

// Domain is what every key of a BombVault group is derived under.
const Domain keys.Domain = "bombvault"

// Multicast is where BombVault instances on one network announce themselves.
var Multicast = netip.MustParseAddrPort("239.255.77.51:8751")

// Ports are where BombVault answers direct calls unless told otherwise, HTTPS
// and plain HTTP.
var Ports = []int{3443, 3000}

// Kinds are the members a group takes besides instances: the phone app.
var Kinds = []member.Kind{member.KindMobile}

// DirectPath is the route a member answers direct calls on.
const DirectPath = kitgroup.DirectPath

// MaxCallBytes caps what one call to a member carries.
const MaxCallBytes = kitgroup.MaxCallBytes

// MaxAnswerBytes caps a direct answer, which can carry a whole scorecard.
const MaxAnswerBytes = 8 << 20

// Mode is which relay an instance uses for members it cannot reach directly.
// A group needs one to find members on other networks, so there is no mode
// without a relay.
type Mode string

// The relay modes.
const (
	ModeProject Mode = "project"
	ModeOwn     Mode = "own"
)

// ValidMode reports whether m is one of the relay modes.
func ValidMode(m Mode) bool {
	return m == ModeProject || m == ModeOwn
}

// KindPhone is what a phone of the group goes by in BombVault.
const KindPhone = "android"

// PhoneID is the id a phone that joined on the kit goes by in BombVault: the
// start of its key's hash, short enough for every place an id goes, and one
// the phone works out the same way.
func PhoneID(key []byte) string {
	sum := sha256.Sum256(key)
	return hex.EncodeToString(sum[:16])
}

// PhoneIDOf is the PhoneID of the phone that is kitID in the group, empty for a
// member of another kind. Both are made from the hash of its key.
func PhoneIDOf(kitID string) string {
	hash, ok := strings.CutPrefix(kitID, "phone-")
	if !ok || len(hash) < 32 {
		return ""
	}
	return hash[:32]
}

// ProbePath is where a member says which id it goes by in BombVault.
const ProbePath = "/api/group/peer/hello"

// Hello is what a member answers at ProbePath.
type Hello struct {
	OK         bool   `json:"ok"`
	InstanceID string `json:"instanceId"`
	Name       string `json:"name"`
	Version    string `json:"version"`
	// DirectURL is where the instance's pages are, for a phone at home.
	DirectURL string `json:"directUrl,omitempty"`
	// ExpectsJoin says the instance shows its words to add one instance.
	ExpectsJoin bool `json:"expectsJoin,omitempty"`
	// ServedRelay is the relay the instance serves its group, for a phone,
	// which hears of it nowhere else.
	ServedRelay string `json:"servedRelay,omitempty"`
}

// Directory keeps each member's key under the id BombVault knows it by.
type Directory interface {
	MemberByKey(key []byte) (id string, found bool, err error)
	MemberKey(id string) (key []byte, found bool, err error)
	PinMemberKey(id string, key []byte) error
}

// Config is what the Manager runs on. A nil Secret means this instance is in
// no group.
type Config struct {
	Secret []byte
	// Seed is the seed of this instance's member key, the key it signs its
	// calls with.
	Seed []byte
	// InstanceID is the id this instance goes by in BombVault.
	InstanceID string
	Name       string
	// Deployment is how this instance runs: "container", "desktop" or
	// "server".
	Deployment string
	// DirectURL is where this instance answers, as a browser reached it.
	DirectURL string
	Mode      Mode
	// RelayURL is the own relay's address, used in ModeOwn only.
	RelayURL string
	// ServedRelay is the address of the relay this instance serves its group,
	// which the approved members then call over first. Empty for none.
	ServedRelay string
	Store       kitgroup.Store
	// Former is what this instance knew of its group before the kit kept it,
	// taken in once, the first time the group opens with an empty Store.
	Former func() (kitgroup.Roster, error)
	// OnRemoved runs when another instance took this one out of the group.
	OnRemoved func()
	// OnRemove runs for every member taken out of the group, here or on
	// another instance, with its id in the group.
	OnRemove func(kitID string)
	// Keeper takes the fortress secret a member hands over as the group
	// moves into a fortress; nil takes none.
	Keeper fortress.Keeper
	// Fortress is the fortress the group moved into, nil before. The phones
	// of the group fetch the keys of its pairing over the group; nil hands
	// out none.
	Fortress func() *fortress.Fortress
}

// Member is another member of the group that is reachable now, under the id
// BombVault knows it by.
type Member struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
	// Direct is true when the member is reachable on this network.
	Direct bool `json:"direct"`
	// Relay is true when the member is connected to the same relay.
	Relay bool `json:"relay"`
	// Linked is true while a link punched past the relay carries the
	// member's calls over Yggdrasil.
	Linked bool `json:"linked"`
	// Address is where the member's pages are, when it said.
	Address string `json:"address"`
	// Kind is KindPhone for a phone, empty for an instance.
	Kind string `json:"kind,omitempty"`
	// Deployment is how an instance says it runs, empty for a phone.
	Deployment string `json:"deployment,omitempty"`
}

// Waiting is a member that asked to join and waits for a person here, or one
// this instance waits for there.
type Waiting struct {
	// ID is the member's id in the group, the one Approve and Remove take.
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind,omitempty"`
	// Deployment is how an instance says it runs, empty for a phone.
	Deployment string `json:"deployment,omitempty"`
	// Fingerprint is how its key reads to compare by eye.
	Fingerprint string `json:"fingerprint,omitempty"`
	Online      bool   `json:"online"`
	// There means this instance waits for its approval on that member.
	There bool `json:"there,omitempty"`
}

// Sender is the member a call into this instance came from.
type Sender struct {
	ID   string
	Kind string
	// Key is the member key the call is signed with.
	Key []byte
}

type senderKey struct{}

// WithSender returns ctx carrying s as the sender of a call.
func WithSender(ctx context.Context, s Sender) context.Context {
	return context.WithValue(ctx, senderKey{}, s)
}

// SenderOf returns the member a call came from.
func SenderOf(ctx context.Context) (Sender, bool) {
	s, ok := ctx.Value(senderKey{}).(Sender)
	return s, ok
}

// ErrNotMember is returned for a call to an instance that is not reachable
// in this group.
var ErrNotMember = errors.New("group: no such member is reachable")

// departGrace is how long a member that said it left stays off Members: long
// enough for its relay connection and its last announce to go.
const departGrace = time.Minute

// A member that did not say its id, such as one where this instance still
// waits for approval, is asked again after learnFirst, then after twice as
// long each time, up to learnMost.
const (
	learnFirst = time.Second
	learnMost  = time.Minute
)

// asking is when a member was last asked for its id and how long it is left
// alone after that.
type asking struct {
	at   time.Time
	wait time.Duration
}

// Manager keeps this instance's side of the group running.
type Manager struct {
	serve  http.Handler
	dir    Directory
	lanCfg lan.Config

	applyMu sync.Mutex
	mu      sync.Mutex
	// listen is set from Start to Close. Even then a socket opens only for
	// a group or a pairing, as an instance in neither has nobody to meet and
	// Windows asks its user to let a listening program through.
	listen bool
	// lan announces the group, and is nil outside one.
	lan *lan.Service
	// pairLAN is where the pairing in a fortress announces this instance,
	// nil until a pairing asks for it. A lan.Service announces one group,
	// and the group on the old phrase stays open beside the pairing until
	// every member followed.
	pairLAN *lan.Service
	cfg     Config
	g       *kitgroup.Group
	// opening is closed once the group Apply is opening is set, and nil
	// while Apply opens none. The group announces itself before Open
	// returns, and a member refused a call leaves this instance alone for
	// minutes.
	opening chan struct{}
	// followed is the pairing of the fortress once the group moved there,
	// under the relay key it is known by. g stays open on the old phrase as
	// long as members of it have not followed.
	followed    *kitgroup.Group
	followedKey string
	asked       map[string]asking
	// retrying is set while learnAll is due again.
	retrying bool
	// departed holds when a member said it left, by its BombVault id.
	departed map[string]time.Time
}

// NewManager returns a Manager that answers members' calls with serve, which
// finds each caller through SenderOf. It is in no group until Apply is called
// with a secret. plain says this instance answers over plain HTTP: a sweep
// dials its neighbours with the scheme of its own address, and plain HTTP at
// the HTTPS port would only fill the other instance's log.
func NewManager(serve http.Handler, dir Directory, plain bool) *Manager {
	sweep := []int{Ports[0]}
	if plain {
		sweep = []int{Ports[1]}
	}
	return &Manager{
		serve:    serve,
		dir:      dir,
		lanCfg:   lan.Config{Group: Multicast, Ports: sweep},
		asked:    map[string]asking{},
		departed: map[string]time.Time{},
	}
}

// Start lets the Manager listen for members on the local network while it
// is in a group or a pairing.
func (m *Manager) Start() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.listen = true
	for _, l := range []*lan.Service{m.lan, m.pairLAN} {
		if l != nil {
			l.Start()
		}
	}
}

// Listening reports whether the Manager has a socket open on the local
// network.
func (m *Manager) Listening() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.listen && (m.lan != nil || m.pairLAN != nil)
}

// newLANLocked returns a service for the local network, started when the
// Manager listens.
func (m *Manager) newLANLocked() *lan.Service {
	l := lan.New(m.lanCfg)
	if m.listen {
		l.Start()
	}
	return l
}

// Close leaves the group and the network.
func (m *Manager) Close() {
	m.mu.Lock()
	g, l, pl := m.g, m.lan, m.pairLAN
	m.g, m.lan, m.pairLAN = nil, nil, nil
	m.listen = false
	m.mu.Unlock()
	if g != nil {
		_ = g.Close()
	}
	for _, s := range []*lan.Service{l, pl} {
		if s != nil {
			_ = s.Close()
		}
	}
}

// Apply switches the Manager to cfg. A change the relay and the keys do not
// see, a new name or address, keeps the group open.
func (m *Manager) Apply(cfg Config) {
	m.applyMu.Lock()
	defer m.applyMu.Unlock()
	self := kitgroup.Self{Name: cfg.Name, Deployment: cfg.Deployment, Address: cfg.DirectURL, DirectURL: cfg.DirectURL, ServedRelay: cfg.ServedRelay}
	m.mu.Lock()
	prev, old := m.cfg, m.g
	m.cfg = cfg
	if old != nil && sameGroup(prev, cfg) {
		m.mu.Unlock()
		// SetSelf dials the relay again, which members see as this
		// instance leaving and coming back.
		if prev.Name != cfg.Name || prev.DirectURL != cfg.DirectURL || prev.ServedRelay != cfg.ServedRelay {
			old.SetSelf(self)
		}
		return
	}
	m.g = nil
	opened := make(chan struct{})
	m.opening = opened
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		m.opening = nil
		m.mu.Unlock()
		close(opened)
	}()
	// Close waits for the calls the group serves, which take m.mu.
	if old != nil {
		_ = old.Close()
	}
	m.mu.Lock()
	l := m.lan
	if len(cfg.Secret) == 0 {
		m.lan = nil
	} else if l == nil {
		m.lan = m.newLANLocked()
	}
	nearby := m.lan
	m.mu.Unlock()
	if len(cfg.Secret) == 0 {
		if l != nil {
			_ = l.Close()
		}
		return
	}
	if g := m.open(cfg, self, nearby); g != nil {
		m.mu.Lock()
		m.g = g
		m.mu.Unlock()
	}
}

func (m *Manager) open(cfg Config, self kitgroup.Self, nearby *lan.Service) *kitgroup.Group {
	id, err := member.FromSeed(member.KindInstance, cfg.Seed)
	if err != nil {
		log.Printf("group: the member key does not open: %v", err)
		return nil
	}
	stored, err := cfg.Store.Load()
	if err != nil {
		log.Printf("group: %v", err)
		return nil
	}
	serve := http.Handler(http.HandlerFunc(m.serveMember))
	if cfg.Keeper != nil {
		serve = fortress.Moving(serve, cfg.Keeper)
	}
	if cfg.Fortress != nil {
		serve = fortress.Moved(serve, cfg.Fortress)
	}
	g, err := kitgroup.Open(kitgroup.Config{
		Domain:         Domain,
		Secret:         cfg.Secret,
		Identity:       id,
		Self:           self,
		Relay:          kitgroup.RelayMode(cfg.Mode),
		RelayURL:       strings.TrimSpace(cfg.RelayURL),
		LAN:            nearby,
		Store:          cfg.Store,
		Kinds:          Kinds,
		Ports:          Ports,
		MaxAnswerBytes: MaxAnswerBytes,
		OnRemoved:      cfg.OnRemoved,
		OnRemove:       cfg.OnRemove,
		OnChange:       func() { go m.learnAll() },
	}, serve)
	if err != nil {
		log.Printf("group: %v", err)
		return nil
	}
	if len(stored) == 0 && cfg.Former != nil {
		former, err := cfg.Former()
		if err == nil {
			err = g.Import(former)
		}
		if err != nil {
			log.Printf("group: take over the members known before: %v", err)
		}
	}
	return g
}

// sameGroup reports whether a and b open the same group the same way.
func sameGroup(a, b Config) bool {
	return hmac.Equal(a.Secret, b.Secret) && hmac.Equal(a.Seed, b.Seed) && a.Mode == b.Mode &&
		strings.TrimSpace(a.RelayURL) == strings.TrimSpace(b.RelayURL) && a.InstanceID == b.InstanceID
}

// group is the group members are reached in: the pairing of the fortress
// once the group moved there, else its own.
func (m *Manager) group() (*kitgroup.Group, Config) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.followed != nil {
		return m.followed, m.cfg
	}
	return m.g, m.cfg
}

// Handler answers the calls of the members of a pairing the Manager follows.
func (m *Manager) Handler() http.Handler { return http.HandlerFunc(m.serveMember) }

// LAN is where the members of the pairing in a fortress announce themselves,
// apart from the group's own.
func (m *Manager) LAN() *lan.Service {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pairLAN == nil {
		m.pairLAN = m.newLANLocked()
	}
	return m.pairLAN
}

// Follow makes g, the pairing of the fortress the group moved into, the group
// members are reached in, known on the relay by relayKey. The group's own
// stays open on the old phrase for the members that have not followed. nil
// goes back to the group's own.
func (m *Manager) Follow(g *kitgroup.Group, relayKey string) {
	m.mu.Lock()
	m.followed, m.followedKey = g, relayKey
	m.mu.Unlock()
	if g != nil {
		go m.learnAll()
	}
}

// Changed is the pairing's OnChange: the members that turned up are asked
// who they are.
func (m *Manager) Changed() { go m.learnAll() }

// Following reports whether the group moved into a fortress.
func (m *Manager) Following() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.followed != nil
}

// Former is the group on the old phrase while the Manager follows a pairing
// in a fortress, nil otherwise or once it closed.
func (m *Manager) Former() *kitgroup.Group {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.followed == nil {
		return nil
	}
	return m.g
}

// Own is the group on its own phrase, nil while it has none, whether or not
// the Manager follows a pairing in a fortress.
func (m *Manager) Own() *kitgroup.Group {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.g
}

// Active reports whether this instance is in a group.
func (m *Manager) Active() bool {
	g, _ := m.group()
	return g != nil
}

// RelayConnected reports whether the relay socket is up.
func (m *Manager) RelayConnected() bool {
	g, _ := m.group()
	return g != nil && g.RelayConnected()
}

// RelayUsage reports what the relay carried for this group today and its daily
// limit, 0 for none, false while the relay has said nothing.
func (m *Manager) RelayUsage() (relay.Usage, bool) {
	g, _ := m.group()
	if g == nil {
		return relay.Usage{}, false
	}
	return g.RelayUsage()
}

// RelayFollowed names the member whose served relay this instance is
// connected to and calls over first, "" while it follows none.
func (m *Manager) RelayFollowed() string {
	g, _ := m.group()
	if g == nil {
		return ""
	}
	addr, connected := g.Following()
	if !connected {
		return ""
	}
	for _, km := range g.Members() {
		if km.ServedRelay == addr {
			return km.Name
		}
	}
	return ""
}

// AdmitsRelayKey reports whether key is this group's relay key, the only key a
// relay served by this instance lets in.
func (m *Manager) AdmitsRelayKey(key string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.followed != nil && hmac.Equal([]byte(key), []byte(m.followedKey)) {
		return true
	}
	return m.g != nil && hmac.Equal([]byte(key), []byte(Domain.GroupKey(m.cfg.Secret)))
}

// Members lists the approved members reachable now, sorted by name.
func (m *Manager) Members() []Member {
	g, _ := m.group()
	if g == nil {
		return []Member{}
	}
	gone := m.departedNow()
	out := []Member{}
	for _, km := range g.Members() {
		if km.State != kitgroup.StateApproved || !km.Online() {
			continue
		}
		id, ok := m.known(km.ID, km.Kind, km.Key)
		if !ok || gone[id] {
			continue
		}
		out = append(out, Member{ID: id, Name: km.Name, Direct: km.Direct, Relay: km.Relay, Linked: km.Linked, Address: km.Address, Kind: kindOf(km.Kind), Deployment: deploymentOf(km)})
	}
	return out
}

// Deployments says how the approved instances run, as each last announced it,
// by BombVault id. An instance that is away is among them.
func (m *Manager) Deployments() map[string]string {
	out := map[string]string{}
	g, _ := m.group()
	if g == nil {
		return out
	}
	for _, km := range g.Members() {
		if id, ok := m.known(km.ID, km.Kind, km.Key); ok && km.State == kitgroup.StateApproved {
			out[id] = deploymentOf(km)
		}
	}
	return out
}

// LeftBehind is a device the group let in before it moved into a fortress
// that had not followed when the group on the old phrase closed. It goes by
// its BombVault id where one is known, and carries no address: the owner
// finds the device by its name.
type LeftBehind struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind,omitempty"`
	Deployment string `json:"deployment,omitempty"`
}

// Behind names ms, the members a fortress lists as left behind, the way the
// pairing the Manager follows knows them.
func (m *Manager) Behind(ms []kitgroup.Member) []LeftBehind {
	out := []LeftBehind{}
	if len(ms) == 0 {
		return out
	}
	keys := map[string][]byte{}
	if g, _ := m.group(); g != nil {
		for _, km := range g.Members() {
			keys[km.ID] = km.Key
		}
	}
	for _, km := range ms {
		id, ok := m.known(km.ID, km.Kind, keys[km.ID])
		if !ok {
			id = km.ID
		}
		out = append(out, LeftBehind{ID: id, Name: km.Name, Kind: kindOf(km.Kind), Deployment: deploymentOf(km)})
	}
	return out
}

// Forget keeps member id, by its BombVault id, off Members for departGrace.
// It is for a member that said it left: its key stays approved, so it comes
// back as it was when it joins again.
func (m *Manager) Forget(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.departed[id] = time.Now()
}

func (m *Manager) departedNow() map[string]bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]bool{}
	for id, at := range m.departed {
		if time.Since(at) < departGrace {
			out[id] = true
		} else {
			delete(m.departed, id)
		}
	}
	return out
}

// Older lists the names of the devices on the relay that hold the phrase but
// still run a BombVault or an app from before the group ran on the kit.
func (m *Manager) Older() []string {
	g, _ := m.group()
	if g == nil {
		return nil
	}
	return g.Older()
}

// Waiting lists the members that wait for approval here, and the ones this
// instance waits for there.
func (m *Manager) Waiting() []Waiting {
	g, _ := m.group()
	out := []Waiting{}
	if g == nil {
		return out
	}
	for _, km := range g.Members() {
		w := Waiting{ID: km.ID, Name: km.Name, Kind: kindOf(km.Kind), Deployment: deploymentOf(km), Online: km.Online()}
		if len(km.Key) > 0 {
			w.Fingerprint = member.Fingerprint(km.Key)
		}
		switch {
		case km.State == kitgroup.StatePending:
			out = append(out, w)
		case km.State == kitgroup.StateApproved && km.Awaiting:
			w.There = true
			out = append(out, w)
		}
	}
	return out
}

// ExpectedBy lists, by kit id, the instances that wait for approval here,
// let this instance in there and say they expect an instance to join.
func (m *Manager) ExpectedBy(ctx context.Context) map[string]Hello {
	g, _ := m.group()
	if g == nil {
		return nil
	}
	out := map[string]Hello{}
	for _, km := range g.Members() {
		if km.Kind != member.KindInstance || km.State != kitgroup.StatePending || !km.Online() {
			continue
		}
		// The answer is signed by km's key, so it counts although km is not
		// approved here.
		status, body, err := g.Call(ctx, km.ID, http.MethodGet, ProbePath, nil)
		var untrusted *relay.UntrustedAnswer
		if errors.As(err, &untrusted) {
			status, body, err = untrusted.Status, untrusted.Body, nil
		}
		var h Hello
		if err == nil && status >= 200 && status < 300 && json.Unmarshal(body, &h) == nil && h.ExpectsJoin && h.InstanceID != "" {
			out[km.ID] = h
		}
	}
	return out
}

// Approve lets in the member that waits under id.
func (m *Manager) Approve(id string) error {
	g, _ := m.group()
	if g == nil {
		return ErrNotMember
	}
	if err := g.Approve(id); err != nil {
		return err
	}
	go m.learnAll()
	return nil
}

// Remove takes a member out of the group on every instance in reach, under
// its id here or its id in the group. Its key stays shut out.
func (m *Manager) Remove(id string) error {
	g, _ := m.group()
	if g == nil {
		return ErrNotMember
	}
	kid := m.kitID(g, id)
	if kid == "" {
		return ErrNotMember
	}
	err := g.Remove(kid)
	// A member that has not followed into the fortress is still let in on
	// the old phrase.
	if former := m.Former(); err == nil && former != nil && m.listed(former, kid) {
		err = former.Remove(kid)
	}
	return err
}

// kitID is the id in g of the member id names, its id there or here.
func (m *Manager) kitID(g *kitgroup.Group, id string) string {
	if m.listed(g, id) {
		return id
	}
	key, found, err := m.dir.MemberKey(id)
	if err != nil || !found {
		return ""
	}
	for _, kind := range []member.Kind{member.KindInstance, member.KindMobile} {
		if kid := member.ID(kind, key); kid != "" && m.listed(g, kid) {
			return kid
		}
	}
	return ""
}

func (m *Manager) listed(g *kitgroup.Group, id string) bool {
	for _, km := range g.Members() {
		if km.ID == id {
			return true
		}
	}
	return false
}

// Call asks member id, under the id BombVault knows it by, and returns its
// answer. An error means no answer came from that member.
func (m *Manager) Call(ctx context.Context, id, method, path string, body []byte) (int, []byte, error) {
	g, _ := m.group()
	if g == nil {
		return 0, nil, ErrNotMember
	}
	key, found, err := m.dir.MemberKey(id)
	if err != nil {
		return 0, nil, err
	}
	target := id
	if found {
		target = member.ID(member.KindInstance, key)
	}
	if !relay.ValidInstanceID(target) {
		return 0, nil, ErrNotMember
	}
	status, out, err := g.Call(ctx, target, method, path, body)
	if errors.Is(err, kitgroup.ErrUnreachable) || errors.Is(err, kitgroup.ErrNoSuchMember) {
		return 0, nil, ErrNotMember
	}
	return status, out, err
}

// ServeDirect answers a member's direct call, or like an instance without
// the feature outside a group. A call that comes while a group opens waits
// for it.
func (m *Manager) ServeDirect(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	opening := m.opening
	m.mu.Unlock()
	if opening != nil {
		select {
		case <-opening:
		case <-r.Context().Done():
			return
		}
	}
	g, _ := m.group()
	if g == nil {
		http.NotFound(w, r)
		return
	}
	g.DirectHandler().ServeHTTP(w, r)
}

// serveMember hands a member's call to the app with the member's BombVault
// id. A member nobody here knows yet is asked for it first, and only told
// this instance's own at ProbePath until it says.
func (m *Manager) serveMember(w http.ResponseWriter, r *http.Request) {
	c, ok := kitgroup.CallerOf(r.Context())
	if !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id, known := m.known(c.ID, c.Kind, c.Key)
	if !known && r.URL.Path == ProbePath {
		// Saying who this instance is cannot wait for the caller to say the
		// same, which is what the caller asks this for.
		m.serve.ServeHTTP(w, r)
		return
	}
	if !known {
		// A member that calls has most likely let this instance in there, so
		// it is asked now rather than when its turn comes.
		id, known = m.learn(r.Context(), c.ID, c.Key, true)
	}
	if !known {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write(relay.RefusalBody("memberUnknown", "this instance could not learn which instance is calling; it asks again shortly"))
		return
	}
	m.serve.ServeHTTP(w, r.WithContext(WithSender(r.Context(), Sender{ID: id, Kind: kindOf(c.Kind), Key: c.Key})))
}

// known returns the BombVault id of the member with key: the one key is
// pinned under, else for a phone its PhoneID, which key is pinned under from
// then on.
func (m *Manager) known(kitID string, kind member.Kind, key []byte) (string, bool) {
	if len(key) == 0 {
		return "", false
	}
	id, found, err := m.dir.MemberByKey(key)
	if err != nil {
		log.Printf("group: %v", err)
		return "", false
	}
	if found {
		return id, true
	}
	if kind == member.KindMobile {
		id := PhoneID(key)
		if err := m.dir.PinMemberKey(id, key); err != nil {
			log.Printf("group: pin the key of phone %s: %v", kitID, err)
			return "", false
		}
		return id, true
	}
	return "", false
}

// learnAll asks every approved instance whose key is pinned nowhere which id
// it goes by, and again later while one has not said.
func (m *Manager) learnAll() {
	g, _ := m.group()
	if g == nil {
		return
	}
	open := false
	for _, km := range g.Members() {
		if km.Kind != member.KindInstance || km.State != kitgroup.StateApproved || !km.Online() {
			continue
		}
		if _, ok := m.known(km.ID, km.Kind, km.Key); ok {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		if _, ok := m.learn(ctx, km.ID, km.Key, false); !ok {
			open = true
		}
		cancel()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	active := m.g
	if m.followed != nil {
		active = m.followed
	}
	if open && !m.retrying && active == g {
		m.retrying = true
		time.AfterFunc(learnFirst, func() {
			m.mu.Lock()
			m.retrying = false
			m.mu.Unlock()
			m.learnAll()
		})
	}
}

// learn asks instance kitID, whose answers key signs, which id it goes by in
// BombVault, and pins key under it. An id pinned for another key, or this
// instance's own, is not taken. Unless now is set, a member that did not say
// is left alone for longer each time.
func (m *Manager) learn(ctx context.Context, kitID string, key []byte, now bool) (string, bool) {
	g, cfg := m.group()
	if g == nil || len(key) == 0 || member.ID(member.KindInstance, key) != kitID {
		return "", false
	}
	m.mu.Lock()
	last, ok := m.asked[kitID]
	wait := last.wait
	if now {
		wait = learnFirst
	}
	if ok && time.Since(last.at) < wait {
		m.mu.Unlock()
		return "", false
	}
	m.asked[kitID] = asking{at: time.Now(), wait: min(max(2*last.wait, learnFirst), learnMost)}
	m.mu.Unlock()

	status, body, err := g.Call(ctx, kitID, http.MethodGet, ProbePath, nil)
	if err != nil || status != http.StatusOK {
		return "", false
	}
	var h Hello
	if json.Unmarshal(body, &h) != nil || !h.OK || h.InstanceID == "" || len(h.InstanceID) > 64 || h.InstanceID == cfg.InstanceID {
		return "", false
	}
	if err := m.dir.PinMemberKey(h.InstanceID, key); err != nil {
		log.Printf("group: instance %s names the id %s, which another key is pinned for: %v", kitID, h.InstanceID, err)
		return "", false
	}
	m.mu.Lock()
	delete(m.asked, kitID)
	m.mu.Unlock()
	return h.InstanceID, true
}

func kindOf(k member.Kind) string {
	if k == member.KindMobile {
		return KindPhone
	}
	return ""
}

// deploymentOf is how the instance km runs. A phone announces its kind there.
func deploymentOf(km kitgroup.Member) string {
	if km.Kind == member.KindMobile {
		return ""
	}
	return km.Deployment
}
