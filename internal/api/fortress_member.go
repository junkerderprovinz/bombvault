package api

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/hmac"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/parleyport/kit/fortress"
	"github.com/junkerderprovinz/parleyport/kit/fortressmcp"
	"github.com/junkerderprovinz/parleyport/kit/group"
	"github.com/junkerderprovinz/parleyport/kit/lan"
	kitmember "github.com/junkerderprovinz/parleyport/kit/member"
	"github.com/junkerderprovinz/parleyport/kit/phrase"
	"github.com/junkerderprovinz/parleyport/kit/status"

	"github.com/junkerderprovinz/bombvault/internal/secret"
)

// fortressLAN finds the members on this network as well as through the relay.
// The tests leave it off, so that none of them listens on the multicast group.
var fortressLAN = true

var (
	errInFortress = errors.New("BombVault is in a fortress already")
	errNoFortress = errors.New("BombVault is in no fortress")
	// errShutOut is a join the members turned away because one of them was
	// taken out and the phrase has not changed since.
	errShutOut = errors.New("the fortress takes no new member until its phrase changes")
)

// joinWait bounds how long a join waits to hear from the members whether
// they take BombVault, and joinSettle how long the relay has to list them
// once BombVault reaches it.
var (
	joinWait   = 5 * time.Second
	joinSettle = 1500 * time.Millisecond
)

// fortressPlace is this install's membership of a fortress, open while
// BombVault runs.
type fortressPlace struct {
	// door is held while the fortress opens, closes or changes its phrase,
	// which takes a while, so that mu stays quick for those who only read.
	door sync.Mutex

	mu  sync.Mutex
	f   *fortress.Fortress
	lan *lan.Service
	// device is the server the membership names this instance after.
	device string
	// relayKeys are what the members of f go by on a relay, on its phrase and
	// on the one before while that still counts.
	relayKeys []string
	src       status.Source
	offers    []fortress.Action
	// gen counts the fortresses opened, so that a removal arriving late does
	// not end a membership opened after it.
	gen int
	// changing is set while this instance changes the phrase itself, when the
	// keeper must not open the fortress again under it.
	changing bool
	// forget opens the fortress again once the secret of the phrase before
	// the last change is due to go.
	forget *time.Timer
	// out is set while this instance stepped out of the fortress. alone is
	// the pairing that goes on without it meanwhile, nil on the group's own
	// phrase, where the group is the pairing, and aloneDirect answers its
	// direct calls beside the group on the old phrase.
	out         bool
	alone       *group.Group
	aloneDirect http.Handler
	// direct answers the direct calls of f and the groups beside it. It
	// bounds the calls it reads for more than one group, so it is kept as
	// long as those groups stay the same.
	direct directRoute

	// logos are the marks the apps publish in their status, by app and
	// version, and logoAsked when each was last asked for.
	logos     map[string]string
	logoAsked map[string]time.Time

	// requests are the backups members asked for, by id, the oldest first in
	// order.
	requests map[string]*houseRequest
	order    []string
	// start begins a container backup, StartBackup outside tests, and retry
	// is how long a request waits before it tries again.
	start func(ctx context.Context, name string) (bool, error)
	retry time.Duration
}

// fortressDir holds the membership `fortress join -dir` wrote, and the state
// the fortress keeps next to it.
func (s *Service) fortressDir() string { return filepath.Join(s.cfg.DataDir, "fortress") }

// fortressConfig fills in what BombVault is and does in the fortress a
// membership describes. offers are actions the web side brings, such as the
// MCP tools.
func (s *Service) fortressConfig(cfg fortress.Config, src status.Source, offers ...fortress.Action) fortress.Config {
	cfg.App = fortress.App{ID: "bombvault", Name: "BombVault", Version: Version, Icon: appIcon}
	cfg.Host = s.serverName()
	cfg.Self.Deployment = s.groupKind()
	if addr := s.selfDirectURL(); addr != "" {
		cfg.Self.Address, cfg.Self.DirectURL = addr, addr
	}
	cfg.Status = src
	cfg.Actions = []fortress.Action{
		{Name: actionBackupLast, Run: s.backupLast},
		{Name: actionBackupRequest, Run: s.backupRequest},
		{Name: actionSnapshotsBrowse, Run: s.browseSnapshots},
	}
	cfg.Actions = append(cfg.Actions, offers...)
	for _, use := range []string{fortress.ExportAction, fortress.ImportAction, actionUpdatesManaged, fortress.OpenAction, actionNotifyDeliver, fortressmcp.ActAction} {
		if !slices.Contains(cfg.Uses, use) {
			cfg.Uses = append(cfg.Uses, use)
		}
	}
	// Where a login password is set, the opened page signs in like any
	// browser.
	cfg.UI = &fortress.UI{Handler: http.HandlerFunc(s.serveOpened), Opened: s.openedFrom}
	return cfg
}

// OpenFortress opens the fortress this install has a membership of, and does
// nothing without one. offers join BombVault's own actions.
func (s *Service) OpenFortress(src status.Source, offers ...fortress.Action) error {
	s.house.door.Lock()
	defer s.house.door.Unlock()
	s.house.mu.Lock()
	s.house.src, s.house.offers = src, offers
	s.house.mu.Unlock()
	sec, err := s.groupSecretToAdopt()
	if err != nil || sec == nil {
		return errors.Join(err, s.openFortress())
	}
	return s.joinFortress(sec, false)
}

// AdoptGroupPhrase makes the group's phrase the fortress's as well, so that
// another app given the same words finds BombVault there. It does nothing
// while BombVault is in a fortress or in no group. Words entered here may
// belong to a fortress that takes nobody new, so with entered the members
// can turn BombVault away, which errShutOut reports.
func (s *Service) AdoptGroupPhrase(entered bool) error {
	s.house.door.Lock()
	defer s.house.door.Unlock()
	sec, err := s.groupSecretToAdopt()
	if err != nil || sec == nil {
		return err
	}
	return s.joinFortress(sec, entered)
}

// groupSecretToAdopt is the secret of the group's phrase while BombVault is
// in no fortress, and nil otherwise. A membership from the console counts as
// a fortress.
func (s *Service) groupSecretToAdopt() ([]byte, error) {
	m, err := s.store.FortressMembership()
	if err != nil || m.Joined() || s.fortressNow() != nil {
		return nil, err
	}
	if _, err := fortress.Load(s.fortressDir()); !errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	g, err := s.store.GetGroupState()
	if err != nil {
		return nil, err
	}
	return s.groupSecret(g)
}

// onGroupsPhrase reports whether the fortress BombVault is in runs on the
// group's own phrase, the fortress it adopted.
func (s *Service) onGroupsPhrase() bool {
	m, err := s.store.FortressMembership()
	if err != nil || !m.Joined() {
		return false
	}
	g, err := s.store.GetGroupState()
	if err != nil {
		return false
	}
	own, err := s.groupSecret(g)
	if err != nil || own == nil {
		return false
	}
	cur, err := secret.Decrypt(s.cfg.AppKey, m.SecretEnc)
	return err == nil && bytes.Equal(cur, own)
}

// openFortress opens the membership kept in the database, or else the one
// written by the console, with door held, and the pairing follows into it.
func (s *Service) openFortress() error {
	f, cfg, gen, err := s.startFortress(true)
	if err != nil || f == nil {
		return err
	}
	s.followPairing(f, cfg.Secret, gen)
	return nil
}

// startFortress opens the membership the way openFortress does, without
// following the pairing, and returns nil for none. Without paired the
// pairing stays closed, and cfg still holds it.
func (s *Service) startFortress(paired bool) (*fortress.Fortress, fortress.Config, int, error) {
	cfg, ok, err := s.fortressMembership()
	if err != nil || !ok {
		return nil, cfg, 0, err
	}
	pairing := cfg.Pairing
	if !paired {
		cfg.Pairing = nil
	}
	s.house.mu.Lock()
	src, offers := s.house.src, s.house.offers
	s.house.gen++
	gen := s.house.gen
	s.house.mu.Unlock()
	cfg = s.fortressConfig(cfg, src, offers...)
	cfg.OnRemoved = func() { s.removedFrom(gen) }
	if cfg.LAN != nil {
		cfg.LAN.Start()
	}
	f, err := fortress.Open(cfg)
	cfg.Pairing = pairing
	if err != nil {
		if cfg.LAN != nil {
			_ = cfg.LAN.Close()
		}
		if errors.Is(err, fortress.ErrSteppedOut) && paired {
			return nil, cfg, 0, s.stayOut(cfg)
		}
		return nil, cfg, 0, err
	}
	var forget *time.Timer
	if len(cfg.Previous) > 0 {
		m, err := s.store.FortressMembership()
		if err != nil {
			log.Printf("fortress: read when the phrase changed: %v", err)
		} else {
			forget = time.AfterFunc(time.Until(m.Changed.Add(previousKept)), s.reopenFortress)
		}
	}
	keys := []string{fortress.Domain.GroupKey(cfg.Secret)}
	if len(cfg.Previous) > 0 {
		keys = append(keys, fortress.Domain.GroupKey(cfg.Previous))
	}
	s.house.mu.Lock()
	s.house.f, s.house.lan, s.house.device, s.house.forget = f, cfg.LAN, cfg.Self.Name, forget
	s.house.relayKeys = keys
	s.house.mu.Unlock()
	s.announceServedRelay(f, cfg.Self)
	return f, cfg, gen, nil
}

// fortressRelayKey reports whether a member of the open fortress goes by key
// on a relay.
func (s *Service) fortressRelayKey(key string) bool {
	s.house.mu.Lock()
	defer s.house.mu.Unlock()
	return slices.ContainsFunc(s.house.relayKeys, func(k string) bool { return hmac.Equal([]byte(key), []byte(k)) })
}

// announceServedRelay names the relay this instance serves to the pairing in
// f, as self. The fortress itself hears nothing of it, so the other apps in it
// use that relay only where someone enters its address.
func (s *Service) announceServedRelay(f *fortress.Fortress, self group.Self) {
	if f.Pairing() == nil {
		return
	}
	g, err := s.store.GetGroupState()
	if err != nil {
		log.Printf("fortress: announce the served relay: %v", err)
		return
	}
	if self.ServedRelay = s.servedRelayURL(g); self.ServedRelay != "" {
		f.Pairing().SetSelf(self)
	}
}

// turnedAway waits until the members of f take this instance or turn it
// away because one of them was taken out and the phrase has not changed
// since. A fortress where nobody answers within joinWait takes it, and so
// does one it has no way to reach anybody in.
func turnedAway(f *fortress.Fortress, relayed, onLAN bool) bool {
	if !relayed && !onLAN {
		return false
	}
	deadline := time.Now().Add(joinWait)
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	var connected time.Time
	for {
		if f.ShutOut() {
			return true
		}
		now := time.Now()
		if relayed && connected.IsZero() && f.RelayConnected() {
			connected = now
		}
		online := false
		for _, m := range f.Members() {
			if m.Kind != kitmember.KindInstance || !m.Online() {
				continue
			}
			// A member tells what it runs only to one it takes.
			if m.State == group.StateApproved && m.App.ID != "" {
				return false
			}
			online = true
		}
		// On the network another member may still turn up after the relay
		// listed nobody.
		if !online && !onLAN && !connected.IsZero() && now.Sub(connected) >= joinSettle {
			return false
		}
		if now.After(deadline) {
			return false
		}
		<-tick.C
	}
}

// fortressTakes asks the fortress of sec whether its members take this
// instance, from a fortress opened beside the group and fortress it is in,
// which stay as they are. It returns errShutOut when they turn it away.
func (s *Service) fortressTakes(sec []byte) error {
	seed, err := s.depositSeed()
	if err != nil {
		return err
	}
	id, err := kitmember.FromSeed(kitmember.KindInstance, seed)
	if err != nil {
		return err
	}
	g, err := s.store.GetGroupState()
	if err != nil {
		return err
	}
	s.house.mu.Lock()
	src := s.house.src
	s.house.mu.Unlock()
	cfg := s.fortressConfig(fortress.Config{
		Secret:   sec,
		Identity: id,
		Self:     group.Self{Name: s.pairName()},
		Relay:    group.RelayMode(g.RelayMode),
		RelayURL: g.RelayURL,
		Store:    &askingStore{},
	}, src)
	if fortressLAN {
		cfg.LAN = lan.New(lan.Config{Group: fortress.Multicast})
		cfg.LAN.Start()
		defer func() { _ = cfg.LAN.Close() }()
	}
	f, err := fortress.Open(cfg)
	if err != nil {
		return err
	}
	away := turnedAway(f, cfg.Relay != group.RelayOff, cfg.LAN != nil)
	if err := f.Close(); err != nil {
		log.Printf("fortress: close after asking: %v", err)
	}
	if away {
		return errShutOut
	}
	return nil
}

// askingStore keeps what the kit writes while fortressTakes asks, and drops
// it after. The kit serializes the calls.
type askingStore struct{ raw []byte }

func (a *askingStore) Load() ([]byte, error) { return a.raw, nil }

func (a *askingStore) Save(raw []byte) error {
	a.raw = bytes.Clone(raw)
	return nil
}

// previousKept is how long the fortress is given the secret of the phrase
// before a change. The kit answers on that phrase meanwhile, so that the
// members that hold only keys, such as the Unraid plugins, fetch the new ones.
const previousKept = 30 * 24 * time.Hour

// fortressMembership is the Config of the membership this install keeps,
// and false for none.
func (s *Service) fortressMembership() (fortress.Config, bool, error) {
	m, err := s.store.FortressMembership()
	if err != nil {
		return fortress.Config{}, false, err
	}
	if !m.Joined() {
		cfg, err := fortress.Load(s.fortressDir())
		if errors.Is(err, fs.ErrNotExist) {
			return fortress.Config{}, false, nil
		}
		return cfg, err == nil, err
	}
	sec, err := secret.Decrypt(s.cfg.AppKey, m.SecretEnc)
	if err != nil {
		return fortress.Config{}, false, err
	}
	seed, err := secret.Decrypt(s.cfg.AppKey, m.SeedEnc)
	if err != nil {
		return fortress.Config{}, false, err
	}
	id, err := kitmember.FromSeed(kitmember.KindInstance, seed)
	if err != nil {
		return fortress.Config{}, false, err
	}
	var previous []byte
	switch {
	case len(m.PreviousEnc) == 0:
	case time.Since(m.Changed) >= previousKept:
		if err := s.store.ForgetFortressPrevious(); err != nil {
			return fortress.Config{}, false, err
		}
	default:
		if previous, err = secret.Decrypt(s.cfg.AppKey, m.PreviousEnc); err != nil {
			return fortress.Config{}, false, err
		}
	}
	// The fortress reaches the members on other networks the way the
	// pairing group does.
	g, err := s.store.GetGroupState()
	if err != nil {
		return fortress.Config{}, false, err
	}
	cfg := fortress.Config{
		Secret:   sec,
		Previous: previous,
		Identity: id,
		Self:     group.Self{Name: s.pairName()},
		Relay:    group.RelayMode(g.RelayMode),
		RelayURL: g.RelayURL,
		Store:    fortressStore{s},
		Keeper:   fortressKeeper{s},
	}
	if fortressLAN {
		cfg.LAN = lan.New(lan.Config{Group: fortress.Multicast})
	}
	cfg, err = s.withPairing(cfg, g)
	return cfg, err == nil, err
}

// announceInFortress hands the open fortress addr as this instance's
// address, which the members would otherwise learn only at the next open.
func (s *Service) announceInFortress(addr string) {
	s.house.mu.Lock()
	f, device := s.house.f, s.house.device
	s.house.mu.Unlock()
	if f == nil || addr == "" {
		return
	}
	self := group.Self{Name: device, Deployment: s.groupKind(), Address: addr, DirectURL: addr}
	f.SetSelf(self)
	s.announceServedRelay(f, self)
}

// CloseFortress closes the fortress for this run and keeps the membership
// for the next.
func (s *Service) CloseFortress() {
	s.house.door.Lock()
	defer s.house.door.Unlock()
	s.closeFortress()
}

func (s *Service) closeFortress() {
	if err := s.shutFortress((*fortress.Fortress).Close); err != nil {
		log.Printf("fortress: close: %v", err)
	}
}

// shutFortress ends the open fortress with end, or the pairing that goes on
// alone while this instance stepped out, with door held.
func (s *Service) shutFortress(end func(*fortress.Fortress) error) error {
	s.house.mu.Lock()
	f, l, alone := s.house.f, s.house.lan, s.house.alone
	if s.house.forget != nil {
		s.house.forget.Stop()
	}
	s.house.f, s.house.lan, s.house.forget, s.house.relayKeys = nil, nil, nil, nil
	s.house.out, s.house.alone, s.house.aloneDirect = false, nil, nil
	s.house.mu.Unlock()
	if f != nil || alone != nil {
		s.pairing().Follow(nil, "")
	}
	var err error
	if f != nil {
		err = end(f)
	}
	if alone != nil {
		err = errors.Join(err, alone.Close())
	}
	if l != nil {
		_ = l.Close()
	}
	return err
}

// reopenFortress closes the fortress and opens it on what the membership keeps.
func (s *Service) reopenFortress() {
	s.house.door.Lock()
	defer s.house.door.Unlock()
	s.closeFortress()
	if err := s.openFortress(); err != nil {
		log.Printf("fortress: open again: %v", err)
	}
}

// JoinFortress joins the fortress of words under a new member key. A phrase
// that does not decode comes back as the *phrase.DecodeError.
func (s *Service) JoinFortress(words string) error {
	sec, err := phrase.Decode(words)
	if err != nil {
		return err
	}
	defer clear(sec)
	s.house.door.Lock()
	defer s.house.door.Unlock()
	return s.joinFortress(sec, true)
}

// joinFortress joins the fortress of sec with door held. It signs with the
// key the pairing group knows this instance by, so the pairing can move
// into the fortress without anybody approving it again. The fortress on the
// group's own phrase gives way to it, and the group moves along. With wait
// the pairing moves only once the members did not turn this instance away,
// and a join they turn away leaves everything as it was before.
func (s *Service) joinFortress(sec []byte, wait bool) error {
	before, err := s.store.FortressMembership()
	if err != nil {
		return err
	}
	replaced, out := false, s.steppedOut()
	if s.fortressNow() != nil || out {
		if !s.onGroupsPhrase() {
			return errInFortress
		}
		if err := s.forgetFortress(); err != nil {
			return err
		}
		replaced = true
	}
	own, err := s.depositSeed()
	if err != nil {
		return err
	}
	sealed, err := s.sealFortress(sec)
	if err != nil {
		return err
	}
	seed, err := s.sealFortress(own)
	if err != nil {
		return err
	}
	if err := s.store.JoinFortress(sealed, seed); err != nil {
		return err
	}
	// Following the group is no reason to come back into a fortress, so an
	// instance that stepped out arrives in the new one stepped out as well.
	if out && !wait {
		if err := fortress.MarkOut(fortressStore{s}); err != nil {
			return errors.Join(err, s.store.LeaveFortress())
		}
	}
	f, cfg, gen, err := s.startFortress(!wait)
	if err != nil {
		return errors.Join(err, s.store.LeaveFortress())
	}
	if !wait {
		if f != nil {
			s.followPairing(f, cfg.Secret, gen)
		}
		return nil
	}
	if turnedAway(f, cfg.Relay != group.RelayOff, cfg.LAN != nil) {
		s.closeFortress()
		undo := s.store.RestoreFortress(before)
		if undo == nil && replaced {
			undo = s.openFortress()
		}
		return errors.Join(errShutOut, undo)
	}
	// The pairing asks the app's members to approve this instance, so it
	// opens only once the fortress took it.
	if cfg.Pairing == nil {
		return nil
	}
	s.closeFortress()
	if err := s.openFortress(); err != nil {
		return errors.Join(err, s.store.LeaveFortress())
	}
	return nil
}

// LeaveFortress takes BombVault out of its fortress and forgets the
// membership. The members in reach drop it at once, the others when they hear
// it from them, and the phrase brings it back.
func (s *Service) LeaveFortress() error {
	s.house.door.Lock()
	defer s.house.door.Unlock()
	m, err := s.store.FortressMembership()
	if err != nil {
		return err
	}
	f := s.fortressNow()
	if f == nil && !m.Joined() {
		return errNoFortress
	}
	if f != nil {
		f.Leave()
	}
	return s.forgetFortress()
}

// forgetFortress closes the fortress and drops what the install keeps of it,
// with door held.
func (s *Service) forgetFortress() error {
	s.closeFortress()
	return errors.Join(s.store.LeaveFortress(), os.RemoveAll(s.fortressDir()))
}

// removedFrom forgets the membership once another member took this instance
// out, so that it does not come back on the next start. The kit calls it on
// a goroutine of the fortress, which closing waits for, so the work runs on
// one of its own.
func (s *Service) removedFrom(gen int) {
	go func() {
		s.house.door.Lock()
		defer s.house.door.Unlock()
		s.house.mu.Lock()
		current := s.house.gen == gen && (s.house.f != nil || s.house.alone != nil)
		s.house.mu.Unlock()
		if !current {
			return
		}
		log.Printf("fortress: another member took this instance out of the fortress")
		if err := s.forgetFortress(); err != nil {
			log.Printf("fortress: forget the membership: %v", err)
		}
		if err := s.store.SetFortressRemovedHere(true); err != nil {
			log.Printf("fortress: keep that another member took this instance out: %v", err)
		}
	}()
}

// fortressLeft is a member still on the phrase before a change, by its app
// where the fortress knows it and its device.
type fortressLeft struct {
	App    string `json:"app,omitempty"`
	Name   string `json:"name,omitempty"`
	Device string `json:"device"`
}

// ChangeFortressPhrase gives the fortress a new phrase and opens it on that.
// It returns the new words and the members that were out of reach, which
// still hold the old ones, one entry each.
func (s *Service) ChangeFortressPhrase(ctx context.Context) (string, []fortressLeft, error) {
	s.house.door.Lock()
	defer s.house.door.Unlock()
	f := s.fortressNow()
	if f == nil {
		return "", nil, errNoFortress
	}
	s.house.mu.Lock()
	s.house.changing = true
	s.house.mu.Unlock()
	took, err := f.ChangePhrase(ctx)
	s.house.mu.Lock()
	s.house.changing = false
	s.house.mu.Unlock()
	if err != nil {
		return "", nil, err
	}
	members, behind := f.Members(), f.Behind()
	var paired []group.Member
	if p := f.Pairing(); p != nil {
		paired = p.Members()
	}
	left := leftOnOldPhrase(took, members, paired, behind)
	s.closeFortress()
	if err := s.openFortress(); err != nil {
		return "", nil, err
	}
	words, err := s.fortressPhrase()
	return words, left, err
}

// leftOnOldPhrase lists the instances of the fortress and the pairing that
// did not take the new phrase, but for those left behind, which are listed
// apart. The fortress may list a member before it learned its name and app,
// so what the pairing knows of it fills the gaps.
func leftOnOldPhrase(took []string, members []fortress.Member, paired, behind []group.Member) []fortressLeft {
	left := []fortressLeft{}
	at := map[string]int{}
	note := func(id string, l fortressLeft) {
		if slices.Contains(took, id) {
			return
		}
		i, ok := at[id]
		if !ok {
			at[id] = len(left)
			left = append(left, l)
			return
		}
		if left[i].App == "" {
			left[i].App, left[i].Name = l.App, l.Name
		}
		left[i].Device = cmp.Or(left[i].Device, l.Device)
	}
	for _, m := range members {
		if m.Kind == kitmember.KindInstance {
			l := fortressLeft{Device: m.Device}
			if m.App.ID != "" {
				l.App, l.Name = m.App.ID, appName(m.App)
			}
			note(m.ID, l)
		}
	}
	// Every instance the pairing let in counts, whether or not the fortress
	// met it: one still moving in may have taken the phrase from before
	// without arriving.
	gone := map[string]bool{}
	for _, m := range behind {
		gone[m.ID] = true
	}
	for _, m := range paired {
		if m.Kind == kitmember.KindInstance && m.State == group.StateApproved && !gone[m.ID] {
			note(m.ID, fortressLeft{App: "bombvault", Name: "BombVault", Device: cmp.Or(m.Name, m.ID)})
		}
	}
	slices.SortFunc(left, func(a, b fortressLeft) int {
		return cmp.Or(cmp.Compare(a.Device, b.Device), cmp.Compare(a.Name, b.Name))
	})
	return left
}

// renamed hands a new instance name to the group and to an open fortress,
// so that the members see it without a restart.
func (s *Service) renamed() {
	s.applyGroup()
	s.house.mu.Lock()
	device := s.house.device
	open := s.house.f != nil
	s.house.mu.Unlock()
	if open && device != s.pairName() {
		s.reopenFortress()
	}
}

// pairName is the one name this instance goes by, in its group and in
// the fortress: the instance's name, or else the server's.
func (s *Service) pairName() string {
	if settings, err := s.store.GetSettings(); err == nil && strings.TrimSpace(settings.InstanceName) != "" {
		return instanceDisplayName(settings)
	}
	return s.defaultPairName()
}

// defaultPairName is the name an instance without one of its own goes
// by: the Unraid server's, its host's, or BombVault.
func (s *Service) defaultPairName() string {
	return cmp.Or(s.serverName(), s.ownHostName(), "BombVault")
}

// dockerHostName is the name Docker gives a container that was given none,
// the first twelve characters of its id, which says nothing to a person.
var dockerHostName = regexp.MustCompile(`^[0-9a-f]{12}$`)

// ownHostName is the name of the computer or container this instance runs
// on, empty where it has none worth showing.
func (s *Service) ownHostName() string {
	read := s.hostName
	if read == nil {
		read = os.Hostname
	}
	name, err := read()
	if err != nil || dockerHostName.MatchString(name) {
		return ""
	}
	return strings.TrimSpace(name)
}

// serverName is the Unraid server's name, from the flash or else from what
// Unraid hands every container, and empty off Unraid. The apps of a fortress
// on one server find each other by it, whatever each calls itself.
func (s *Service) serverName() string {
	return cmp.Or(unraidServerName(s.cfg.FlashDir), strings.TrimSpace(os.Getenv("HOST_HOSTNAME")))
}

// unraidServerName reads the server's name from config/ident.cfg on the
// flash, empty where there is none.
func unraidServerName(flash string) string {
	if flash == "" {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(flash, "config", "ident.cfg")) //nolint:gosec // G304: the flash mount the operator names
	if err != nil {
		return ""
	}
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		if v, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "NAME="); ok {
			return strings.TrimSpace(strings.Trim(strings.TrimSpace(v), `"`))
		}
	}
	return ""
}

// fortressPhrase is the phrase of the fortress BombVault is in.
func (s *Service) fortressPhrase() (string, error) {
	m, err := s.store.FortressMembership()
	if err != nil {
		return "", err
	}
	if !m.Joined() {
		return "", errNoFortress
	}
	sec, err := secret.Decrypt(s.cfg.AppKey, m.SecretEnc)
	if err != nil {
		return "", err
	}
	return phrase.Encode(sec)
}

func (s *Service) sealFortress(plain []byte) ([]byte, error) {
	return secret.Encrypt(s.cfg.AppKey, plain)
}

// fortressStore keeps what the kit writes about the fortress, sealed under
// the APP_KEY.
type fortressStore struct{ s *Service }

func (k fortressStore) Load() ([]byte, error) {
	m, err := k.s.store.FortressMembership()
	if err != nil || len(m.StateEnc) == 0 {
		return nil, err
	}
	return secret.Decrypt(k.s.cfg.AppKey, m.StateEnc)
}

func (k fortressStore) Save(raw []byte) error {
	enc, err := k.s.sealFortress(raw)
	if err != nil {
		return err
	}
	return k.s.store.SetFortressState(enc)
}

// fortressKeeper keeps a new phrase, whether this instance changed it or
// another member handed it over. Another member's arrives inside a call the
// fortress serves, so the fortress opens on it afterwards.
type fortressKeeper struct{ s *Service }

func (k fortressKeeper) Keep(sec []byte) error {
	m, err := k.s.store.FortressMembership()
	if err != nil {
		return err
	}
	sealed, err := k.s.sealFortress(sec)
	if err != nil {
		return err
	}
	if err := k.s.store.SetFortressSecret(sealed, m.SecretEnc, time.Now()); err != nil {
		return err
	}
	if err := k.s.store.SetFortressRemoved(nil); err != nil {
		return err
	}
	k.s.house.mu.Lock()
	own := k.s.house.changing
	k.s.house.mu.Unlock()
	if !own {
		go k.s.reopenFortress()
	}
	return nil
}

// directRoute is the direct handler of a fortress and the group on its own
// phrase beside it.
type directRoute struct {
	f   *fortress.Fortress
	own *group.Group
	h   http.Handler
}

// fortressDirect answers the direct calls that reach f, of the fortress, of
// its pairing and of the group on its own phrase, which all arrive at one
// path. That phrase is the fortress's or the one the group moves away from.
func (s *Service) fortressDirect(f *fortress.Fortress) http.Handler {
	own := s.pairing().Own()
	s.house.mu.Lock()
	defer s.house.mu.Unlock()
	if d := s.house.direct; d.h == nil || d.f != f || d.own != own {
		s.house.direct = directRoute{f: f, own: own, h: f.DirectHandler(own)}
	}
	return s.house.direct.h
}

// logoAgain is how long an app that showed no logo is left alone before it
// is asked again.
const logoAgain = 10 * time.Minute

// appLogo is the logo m names in the fortress, or else the one its app
// publishes in its status, once BombVault has read it. Until then it asks m
// in the background, and a new version of the app is asked again.
func (s *Service) appLogo(f *fortress.Fortress, m fortress.Member) string {
	if status.CheckIcon(m.App.Icon) == nil {
		return m.App.Icon
	}
	key := m.App.ID + " " + m.App.Version
	s.house.mu.Lock()
	defer s.house.mu.Unlock()
	if logo, ok := s.house.logos[key]; ok {
		return logo
	}
	if !m.Online() || time.Since(s.house.logoAsked[key]) < logoAgain {
		return ""
	}
	if s.house.logoAsked == nil {
		s.house.logoAsked = map[string]time.Time{}
	}
	s.house.logoAsked[key] = time.Now()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), moveTimeout)
		defer cancel()
		r, err := f.Status(ctx, m.ID, "en")
		if err != nil || status.CheckIcon(r.App.Icon) != nil {
			return
		}
		s.house.mu.Lock()
		defer s.house.mu.Unlock()
		if s.house.logos == nil {
			s.house.logos = map[string]string{}
		}
		s.house.logos[key] = r.App.Icon
	}()
	return ""
}

// fortressNow is the open fortress, or nil.
func (s *Service) fortressNow() *fortress.Fortress {
	s.house.mu.Lock()
	defer s.house.mu.Unlock()
	return s.house.f
}
