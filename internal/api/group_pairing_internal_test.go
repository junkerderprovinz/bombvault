package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/group"
	"github.com/junkerderprovinz/bombvault/internal/keydeposit"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/restickey"
	"github.com/junkerderprovinz/bombvault/internal/secret"
	"github.com/junkerderprovinz/bombvault/internal/store"
	kitgroup "github.com/junkerderprovinz/parleyport/kit/group"
	kitmember "github.com/junkerderprovinz/parleyport/kit/member"
	"github.com/junkerderprovinz/parleyport/kit/punch"
	"github.com/junkerderprovinz/parleyport/kit/relay"
)

// passwordEngine opens a repository only with one restic password and
// records every password it was asked to try. Nothing else of the engine is
// used on the paths these tests take.
type passwordEngine struct {
	ResticEngine
	want string

	mu    sync.Mutex
	tried []string
}

func (e *passwordEngine) RepoOpensErr(_ context.Context, _ string, m restic.Mode) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.tried = append(e.tried, m.Password)
	if m.Encrypted && m.Password == e.want {
		return nil
	}
	return fmt.Errorf("Fatal: %w", restic.ErrWrongPassword)
}

// testPassword is the login password every instance in these tests has,
// since pairing needs one.
const testPassword = "hunter2"

// instance is one BombVault in a pairing test: its own store, APP_KEY,
// router and a session on it.
type instance struct {
	appKey  string
	session string
	db      *sql.DB
	st      *store.Repo
	svc     *Service
	h       *Handler
	router  http.Handler
	engine  *passwordEngine
}

func newInstance(t *testing.T, name, appKey string) *instance {
	t.Helper()
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	st := store.New(db)
	hash, err := secret.HashPassword(appKey, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.MutateSettings(func(s *store.Settings) error {
		s.InstanceName = name
		s.AuthPasswordHash = hash
		s.FleetEnabled = true
		s.PullEnabled = true
		s.ContainersOffsite = ""
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// The default is the project relay, and a test must not dial it; tests
	// that need a relay start their own.
	if err := st.SetGroupRelay("own", "", false); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{AppKey: appKey, DataDir: t.TempDir(), HostMountRoot: "/host/user", HTTPOnly: true}
	eng := &passwordEngine{}
	svc := NewService(cfg, st, nil, nil, eng)
	// An instance without a name would otherwise go by the name of whichever
	// machine runs the test.
	svc.hostName = func() (string, error) { return "", errors.New("no host name") }
	t.Cleanup(svc.passwordKeyWork.Wait)
	t.Cleanup(svc.StopGroup)
	t.Cleanup(svc.CloseFortress)
	h := NewHandler(cfg, st, nil, svc, nil, nil)
	router := h.Router()
	session := signInWith(t, router, testPassword)
	return &instance{appKey: appKey, session: session, db: db, st: st, svc: svc, h: h, router: router, engine: eng}
}

// do sends one JSON request through the instance's full router, gates
// included, with the instance's session, and decodes the answer.
func (in *instance) do(t *testing.T, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	r := httptest.NewRequest(method, path, rd)
	// httptest names example.com as the host, which the auth gate learns as
	// this instance's direct address. Members would then try every call over
	// the internet first, and a slow answer from there uses up the time the
	// relay call after it needs.
	r.Host = "localhost"
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	if in.session != "" {
		r.AddCookie(sessionCookieFor(in.session))
	}
	w := httptest.NewRecorder()
	in.router.ServeHTTP(w, r)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func (in *instance) id(t *testing.T) string {
	t.Helper()
	g, err := in.st.GetGroupState()
	if err != nil {
		t.Fatal(err)
	}
	return g.InstanceID
}

// pairThroughRelay points both instances at an in-process relay, starts a
// group on a and joins b with the phrase a shows, the way a person would.
func pairThroughRelay(t *testing.T, a, b *instance) {
	t.Helper()
	rs := httptest.NewServer(relay.New())
	t.Cleanup(rs.Close)
	for _, in := range []*instance{a, b} {
		if code, out := in.do(t, http.MethodPut, "/api/group/relay", map[string]any{"mode": "own", "url": rs.URL}); code != http.StatusOK || out["ok"] != true {
			t.Fatalf("set relay: %d %v", code, out)
		}
	}
	code, out := a.do(t, http.MethodPost, "/api/group/phrase", nil)
	phrase, _ := out["phrase"].(string)
	if code != http.StatusOK || len(strings.Fields(phrase)) != 12 {
		t.Fatalf("create phrase: %d %v", code, out)
	}
	if code, out := b.do(t, http.MethodPost, "/api/group/join", map[string]any{"phrase": phrase}); code != http.StatusOK || out["active"] != true {
		t.Fatalf("join: %d %v", code, out)
	}
	approveEachOther(t, a, b)
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if len(a.svc.pairing().Members()) == 1 && len(b.svc.pairing().Members()) == 1 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("the two instances never saw each other: a=%+v b=%+v", a.svc.pairing().Members(), b.svc.pairing().Members())
}

// approveEachOther lets a and b in on each other, as their owner would once
// each lists the other as waiting.
func approveEachOther(t *testing.T, a, b *instance) {
	t.Helper()
	approveOn(t, a, b)
	approveOn(t, b, a)
}

// approveOn lets there in on here once here lists it as waiting, unless
// another instance passed the approval on already.
func approveOn(t *testing.T, here, there *instance) {
	t.Helper()
	want := kitmember.ID(kitmember.KindInstance, there.memberKey(t))
	deadline := time.Now().Add(10 * time.Second)
	for !waitsOn(here, want) {
		if isMember(here, there.id(t)) || waitedOnThere(here, want) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s never listed %s as waiting: %+v", here.svc.selfDirectURL(), want, here.svc.pairing().Waiting())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if code, out := here.do(t, http.MethodPost, "/api/group/members/"+want+"/approve", nil); code != http.StatusOK || out["ok"] != true {
		t.Fatalf("approve: %d %v", code, out)
	}
}

// waitedOnThere reports whether in let id in already and waits for id to let
// it in as well.
func waitedOnThere(in *instance, id string) bool {
	for _, w := range in.svc.pairing().Waiting() {
		if w.ID == id && w.There {
			return true
		}
	}
	return false
}

func waitsOn(in *instance, id string) bool {
	for _, w := range in.svc.pairing().Waiting() {
		if w.ID == id && !w.There {
			return true
		}
	}
	return false
}

// memberKey is the public key in signs its calls with.
func (in *instance) memberKey(t *testing.T) []byte {
	t.Helper()
	seed, err := in.svc.depositSeed()
	if err != nil {
		t.Fatal(err)
	}
	return keydeposit.OwnerKey(seed)
}

func TestTwoInstancesPairedByPhraseSeeEachOtherThroughTheRelay(t *testing.T) {
	a := newInstance(t, "cellar", strings.Repeat("a1", 32))
	b := newInstance(t, "attic", strings.Repeat("b2", 32))
	pairThroughRelay(t, a, b)

	_, out := a.do(t, http.MethodGet, "/api/group", nil)
	members, _ := out["members"].([]any)
	if len(members) != 1 {
		t.Fatalf("members = %v, want one", out["members"])
	}
	m, _ := members[0].(map[string]any)
	if m["id"] != b.id(t) || m["name"] != "attic" || m["relay"] != true || m["direct"] != false {
		t.Fatalf("member = %v, want attic through the relay", m)
	}
	relayState, _ := out["relay"].(map[string]any)
	if relayState["connected"] != true || relayState["mode"] != "own" {
		t.Fatalf("relay = %v", relayState)
	}
}

func TestFleetStatusTravelsOverTheRelay(t *testing.T) {
	a := newInstance(t, "cellar", strings.Repeat("a1", 32))
	b := newInstance(t, "attic", strings.Repeat("b2", 32))
	pairThroughRelay(t, a, b)

	if err := a.svc.RunFleetPolls(context.Background()); err != nil {
		t.Fatal(err)
	}
	peers, err := a.st.ListFleetPeers()
	if err != nil || len(peers) != 1 {
		t.Fatalf("fleet peers = %+v, %v", peers, err)
	}
	p := peers[0]
	if p.MemberID != b.id(t) || !p.LastPollOK.Valid || !p.LastPollOK.Bool || p.LastPollInstanceName != "attic" {
		t.Fatalf("fleet peer after the poll = %+v, want attic's scorecard", p)
	}
}

func TestReceiverPairingDeliversTheResticPasswordAndNeverTheAppKey(t *testing.T) {
	receiver := newInstance(t, "cellar", strings.Repeat("a1", 32))
	sender := newInstance(t, "attic", strings.Repeat("b2", 32))
	pairThroughRelay(t, receiver, sender)
	runReceiver(t, receiver)
	allowRole(t, sender, receiver, store.RoleReceiver, "containers")
	want := restickey.Derive(sender.appKey)
	receiver.engine.want = want

	code, out := receiver.do(t, http.MethodPost, "/api/receiver/repos", map[string]any{
		"name": "from attic", "repo": "rest:http://192.168.1.9:8000/attic", "memberId": sender.id(t),
	})
	if code != http.StatusOK || out["ok"] != true {
		t.Fatalf("create receiver: %d %v", code, out)
	}
	repos, err := receiver.st.ListReceivedRepos()
	if err != nil || len(repos) != 1 {
		t.Fatalf("received repos = %+v, %v", repos, err)
	}
	rr := repos[0]
	if rr.MemberID != sender.id(t) || rr.NeedsPairing() {
		t.Fatalf("receiver row = %+v, want it paired with the sender", rr)
	}
	got, err := secret.Decrypt(receiver.appKey, rr.ResticPasswordEnc)
	if err != nil || string(got) != want {
		t.Fatalf("stored password = %q, %v; want the sender's restic password", got, err)
	}
	for _, pw := range receiver.engine.tried {
		if strings.Contains(pw, sender.appKey) {
			t.Fatal("the receiver opened the repository with the sender's APP_KEY")
		}
	}
}

func TestPullPairingDeliversTheResticPassword(t *testing.T) {
	puller := newInstance(t, "cellar", strings.Repeat("a1", 32))
	source := newInstance(t, "attic", strings.Repeat("b2", 32))
	pairThroughRelay(t, puller, source)
	allowRole(t, source, puller, store.RoleFetcher, "containers")
	puller.engine.want = restickey.Derive(source.appKey)

	code, out := puller.do(t, http.MethodPost, "/api/pull/sources", map[string]any{
		"name": "attic", "repo": "rest:http://192.168.1.9:8000/attic", "domain": "containers", "memberId": source.id(t),
	})
	if code != http.StatusOK || out["ok"] != true {
		t.Fatalf("create pull source: %d %v", code, out)
	}
	sources, err := puller.st.ListPullSources()
	if err != nil || len(sources) != 1 || sources[0].MemberID != source.id(t) {
		t.Fatalf("pull sources = %+v, %v", sources, err)
	}
}

func TestPairingWithAnInstanceWhoseBackupKeyIsLockedSaysSo(t *testing.T) {
	puller := newInstance(t, "cellar", strings.Repeat("a1", 32))
	source := newInstance(t, "attic", strings.Repeat("b2", 32))
	pairThroughRelay(t, puller, source)
	allowRole(t, source, puller, store.RoleFetcher, "containers")
	sealed, err := secret.Encrypt(strings.Repeat("e", 64), []byte(strings.Repeat("d", 64)))
	if err != nil {
		t.Fatal(err)
	}
	if err := source.st.SetAdoptedKey(sealed, store.KeyFromKit, true); err != nil {
		t.Fatal(err)
	}
	source.svc.forgetBackupKey()

	if _, _, err := puller.svc.pairedPassword(context.Background(), source.id(t), store.RoleFetcher); !errors.Is(err, errPasswordLocked) {
		t.Fatalf("pairing = %v, want errPasswordLocked rather than a request to ask again", err)
	}
}

// The pairing answer is the only place a member hands out anything of its
// keys. It carries the restic password and must never carry the APP_KEY, nor
// a credential inside a repository URL.
func TestPairingAnswerOnTheWireCarriesNoAppKey(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("b2", 32))
	if _, err := in.st.UpsertOffsiteTarget(store.OffsiteTarget{
		Domain: "containers", Name: "box", Repo: "rest:https://user:hunter2@box.example:8000/attic", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	const fetcher = "0123456789abcdef0123456789abcdef"
	if _, err := in.st.SaveSentRoleRequest(store.RoleRequest{MemberID: fetcher, Role: store.RoleFetcher, Sections: []string{"containers"}, State: store.RoleAllowed}); err != nil {
		t.Fatal(err)
	}
	seed, err := keydeposit.NewOwnerSeed()
	if err != nil {
		t.Fatal(err)
	}
	if err := in.st.PinMemberKey(fetcher, keydeposit.OwnerKey(seed)); err != nil {
		t.Fatal(err)
	}
	signed := signedAs(t, in, seed, fetcher, keydeposit.ProofPairing, time.Now().UnixMilli(), nil, map[string]any{})
	status, body := in.svc.callPeer(context.Background(), peerCall{Method: http.MethodGet, Path: "/api/group/peer/pairing", Body: signed, Sender: fetcher})
	if status != http.StatusOK {
		t.Fatalf("pairing answered %d: %s", status, body)
	}
	wire := string(body)
	if strings.Contains(wire, in.appKey) {
		t.Fatalf("the pairing answer carries the APP_KEY: %s", wire)
	}
	if strings.Contains(wire, "hunter2") {
		t.Fatalf("the pairing answer carries a password from a repository URL: %s", wire)
	}
	if !strings.Contains(wire, restickey.Derive(in.appKey)) {
		t.Fatalf("the pairing answer lacks the restic password: %s", wire)
	}
	if !strings.Contains(wire, "box.example:8000/attic") {
		t.Fatalf("the pairing answer lacks the off-site location: %s", wire)
	}
}

// A member holds the phrase and so reaches the peer routes, and nothing else:
// not the settings, not a secret, not the phrase.
func TestAMemberCannotReachSettingsOrSecrets(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("b2", 32))
	for _, call := range []peerCall{
		{Method: http.MethodGet, Path: "/api/settings"},
		{Method: http.MethodPut, Path: "/api/settings", Body: []byte(`{}`)},
		{Method: http.MethodGet, Path: "/api/settings/export?credentials=true"},
		{Method: http.MethodGet, Path: "/api/recovery-kit"},
		{Method: http.MethodGet, Path: "/api/backup-key"},
		{Method: http.MethodGet, Path: "/api/cloud"},
		{Method: http.MethodGet, Path: "/api/notify"},
		{Method: http.MethodGet, Path: "/api/diagnostics"},
		{Method: http.MethodGet, Path: "/api/group"},
		{Method: http.MethodPost, Path: "/api/group/phrase/show", Body: []byte(`{"password":""}`)},
		{Method: http.MethodPut, Path: "/api/group/relay", Body: []byte(`{"serve":true}`)},
		{Method: http.MethodPost, Path: "/api/group/join", Body: []byte(`{"phrase":""}`)},
		{Method: http.MethodPost, Path: "/api/containers/backup-all"},
		{Method: http.MethodGet, Path: "/api/group/peer/../../settings"},
		{Method: http.MethodPost, Path: "/api/group/peer/check/../../../settings"},
		{Method: http.MethodGet, Path: "/api/group/peer/status/extra"},
	} {
		status, body := in.svc.callPeer(context.Background(), call)
		if status < 300 || status == http.StatusInternalServerError || bytes.Contains(body, []byte(`"ok":true`)) {
			t.Errorf("%s %s answered a member with %d: %s", call.Method, call.Path, status, body)
		}
	}
	for _, call := range []peerCall{
		{Method: http.MethodGet, Path: "/api/group/peer/status"},
		{Method: http.MethodGet, Path: "/api/group/peer/pairing"},
	} {
		if status, body := in.svc.callPeer(context.Background(), call); status != http.StatusOK {
			t.Errorf("%s %s is a peer route but answered %d: %s", call.Method, call.Path, status, body)
		}
	}
}

func TestJoiningWithAMistypedWordNamesTheWordAndItsPlace(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("b2", 32))
	phrase := "abandon abandon abandon abandon abandon abandon recieve abandon abandon abandon abandon about"
	code, out := in.do(t, http.MethodPost, "/api/group/join", map[string]any{"phrase": phrase})
	if code != http.StatusOK || out["ok"] != false || out["reason"] != "unknown_word" || out["word"] != "recieve" || out["position"] != float64(7) {
		t.Fatalf("join with a typo = %d %v, want unknown_word recieve at 7", code, out)
	}
	code, out = in.do(t, http.MethodPost, "/api/group/join", map[string]any{"phrase": strings.Replace(phrase, "recieve", "zoo", 1)})
	if code != http.StatusOK || out["reason"] != "checksum" {
		t.Fatalf("join with a swapped word = %d %v, want checksum", code, out)
	}
	if in.svc.pairing().Active() {
		t.Fatal("a phrase that did not decode still paired the instance")
	}
}

func TestShowingThePhraseAgainWantsAFreshSignIn(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("b2", 32))
	_, created := in.do(t, http.MethodPost, "/api/group/phrase", nil)
	phrase, _ := created["phrase"].(string)
	if len(strings.Fields(phrase)) != 12 {
		t.Fatalf("create: %v", created)
	}
	if code, out := in.do(t, http.MethodPost, "/api/group/phrase/show", map[string]any{}); code != http.StatusOK || out["phrase"] != phrase {
		t.Fatalf("a sign-in from moments ago got %d %v", code, out)
	}
	in.session = staleSession(t, in)
	if code, out := in.do(t, http.MethodPost, "/api/group/phrase/show", map[string]any{}); code != http.StatusForbidden || out["error"] != "signInAgain" || out["phrase"] != nil {
		t.Fatalf("a sign-in from days ago got %d %v", code, out)
	}
}

// Pairing does not depend on a login password: the page warns about a missing
// one instead. The phrase then shows without asking for anything, since there
// is nothing to ask for.
func TestWithoutALoginPasswordThePhraseIsMadeShownAndTaken(t *testing.T) {
	noPassword := func(in *instance) {
		t.Helper()
		removePasswordOn(t, in.router, in.session, testPassword)
		in.session = ""
	}
	donor := newInstance(t, "cellar", strings.Repeat("a1", 32))
	noPassword(donor)
	code, created := donor.do(t, http.MethodPost, "/api/group/phrase", nil)
	phrase, _ := created["phrase"].(string)
	if code != http.StatusOK || phrase == "" {
		t.Fatalf("creating a phrase without a login password = %d %v, want the phrase", code, created)
	}
	if code, out := donor.do(t, http.MethodPost, "/api/group/phrase/show", map[string]any{}); code != http.StatusOK || out["phrase"] != phrase {
		t.Fatalf("showing the phrase without a login password = %d %v, want it shown", code, out)
	}

	in := newInstance(t, "attic", strings.Repeat("b2", 32))
	noPassword(in)
	if code, out := in.do(t, http.MethodPost, "/api/group/join", map[string]any{"phrase": phrase}); code != http.StatusOK || out["ok"] != true {
		t.Fatalf("joining without a login password = %d %v, want it joined", code, out)
	}
	if !in.svc.pairing().Active() {
		t.Fatal("an instance without a login password was not paired")
	}
}

func TestCreatingASecondGroupIsRefusedUntilTheFirstIsLeft(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("b2", 32))
	if code, _ := in.do(t, http.MethodPost, "/api/group/phrase", nil); code != http.StatusOK {
		t.Fatalf("first create: %d", code)
	}
	if code, out := in.do(t, http.MethodPost, "/api/group/phrase", nil); code != http.StatusOK || out["code"] != "groupExists" {
		t.Fatalf("second create: %d %v, want the groupExists refusal", code, out)
	}
	if code, out := in.do(t, http.MethodDelete, "/api/group", nil); code != http.StatusOK || out["active"] != false {
		t.Fatalf("leave: %d %v", code, out)
	}
	if code, _ := in.do(t, http.MethodPost, "/api/group/phrase", nil); code != http.StatusOK {
		t.Fatalf("create after leaving: %d", code)
	}
}

// backdateJoin moves the moment in stored as having entered its group.
func backdateJoin(t *testing.T, in *instance, by time.Duration) {
	t.Helper()
	g, err := in.st.GetGroupState()
	if err != nil {
		t.Fatal(err)
	}
	if err := in.st.SetGroupSecret(g.SecretEnc, time.Now().Add(-by)); err != nil {
		t.Fatal(err)
	}
}

func TestTheGroupSaysHowLongAgoItWasEnteredAndWhetherAnyoneCame(t *testing.T) {
	a := newInstance(t, "cellar", strings.Repeat("a1", 32))
	b := newInstance(t, "attic", strings.Repeat("b2", 32))
	if _, out := a.do(t, http.MethodGet, "/api/group", nil); out["joinedAgo"] != float64(0) || out["memberSeen"] != false {
		t.Fatalf("outside a group: %v %v, want 0 and false", out["joinedAgo"], out["memberSeen"])
	}

	if code, _ := a.do(t, http.MethodPost, "/api/group/phrase", nil); code != http.StatusOK {
		t.Fatalf("create: %d", code)
	}
	backdateJoin(t, a, 90*time.Second)
	_, out := a.do(t, http.MethodGet, "/api/group", nil)
	if ago, _ := out["joinedAgo"].(float64); ago < 90 || ago > 120 || out["memberSeen"] != false {
		t.Fatalf("alone for a while: joinedAgo %v, memberSeen %v; want about 90 and false", out["joinedAgo"], out["memberSeen"])
	}
	if code, _ := a.do(t, http.MethodDelete, "/api/group", nil); code != http.StatusOK {
		t.Fatalf("leave: %d", code)
	}

	pairThroughRelay(t, a, b)
	if _, out := a.do(t, http.MethodGet, "/api/group", nil); out["memberSeen"] != true {
		t.Fatalf("with attic in the group: memberSeen %v, want true", out["memberSeen"])
	}
	b.svc.StopGroup()
	deadline := time.Now().Add(10 * time.Second)
	for len(a.svc.pairing().Members()) > 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if _, out := a.do(t, http.MethodGet, "/api/group", nil); out["memberSeen"] != true || len(out["members"].([]any)) != 0 {
		t.Fatalf("with attic gone again: members %v, memberSeen %v; want none and still true", out["members"], out["memberSeen"])
	}
}

func TestTheRelaySocketExistsOnlyWhileServing(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("b2", 32))
	in.do(t, http.MethodPost, "/api/group/phrase", nil)
	if code, _ := in.do(t, http.MethodGet, relayConnectPath, nil); code != http.StatusNotFound {
		t.Fatalf("relay socket with the switch off answered %d, want 404", code)
	}
	in.do(t, http.MethodPut, "/api/group/relay", map[string]any{"serve": true})
	if code, _ := in.do(t, http.MethodGet, relayConnectPath, nil); code == http.StatusNotFound {
		t.Fatal("relay socket with the switch on answered 404")
	}
	g, err := in.st.GetGroupState()
	if err != nil {
		t.Fatal(err)
	}
	sec, err := in.svc.groupSecret(g)
	if err != nil {
		t.Fatal(err)
	}
	if !in.svc.relayServer().Admit(group.Domain.GroupKey(sec)) || in.svc.relayServer().Admit(group.Domain.GroupKey([]byte("fedcba9876543210"))) {
		t.Fatal("the served relay does not admit exactly this group's key")
	}
}

func TestTheRelayBridgeExistsOnlyWhileServing(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("b3", 32))
	in.do(t, http.MethodPost, "/api/group/phrase", nil)
	if code, _ := in.do(t, http.MethodGet, relayBridgePath, nil); code != http.StatusNotFound {
		t.Fatalf("relay bridge with the switch off answered %d, want 404", code)
	}
	in.do(t, http.MethodPut, "/api/group/relay", map[string]any{"serve": true})
	if code, _ := in.do(t, http.MethodGet, relayBridgePath, nil); code != http.StatusUpgradeRequired {
		t.Fatalf("relay bridge with the switch on answered %d, want it to ask for a WebSocket", code)
	}
}

func TestTheRelayYggdrasilLinkExistsOnlyWhileServing(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("b4", 32))
	in.do(t, http.MethodPost, "/api/group/phrase", nil)
	if code, _ := in.do(t, http.MethodGet, relayYggPath, nil); code != http.StatusNotFound {
		t.Fatalf("relay Yggdrasil link with the switch off answered %d, want 404", code)
	}
	in.do(t, http.MethodPut, "/api/group/relay", map[string]any{"serve": true})
	if code, _ := in.do(t, http.MethodGet, relayYggPath, nil); code != http.StatusNoContent {
		t.Fatalf("relay Yggdrasil link with the switch on answered %d, want the 204 a member asks for before it links", code)
	}
}

func TestTheServedRelayAnswersSTUNOnlyWhileServing(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("b5", 32))
	in.do(t, http.MethodPost, "/api/group/phrase", nil)
	if in.svc.stunPort() != 0 {
		t.Fatal("STUN answers with the switch off")
	}
	in.do(t, http.MethodPut, "/api/group/relay", map[string]any{"serve": true})
	port := in.svc.stunPort()
	if port == 0 {
		t.Fatal("no STUN with the switch on")
	}
	c, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close() //nolint:errcheck // a test socket
	got, err := punch.Reflect(c, netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), port), 2*time.Second)
	if err != nil {
		t.Fatalf("STUN gave no address: %v", err)
	}
	if want := c.LocalAddr().(*net.UDPAddr).AddrPort(); got != want {
		t.Fatalf("STUN reflected %v, want %v", got, want)
	}
	in.do(t, http.MethodPut, "/api/group/relay", map[string]any{"serve": false})
	if in.svc.stunPort() != 0 {
		t.Fatal("STUN still answers with the switch off again")
	}
}

func TestRelayAddressIsNormalised(t *testing.T) {
	for in, want := range map[string]string{
		"relay.example.org":                    "https://relay.example.org",
		"  wss://relay.example.org/  ":         "wss://relay.example.org",
		"https://bv.example.org/relay/connect": "https://bv.example.org/relay/connect",
		"":                                     "",
	} {
		got, msg := normalizeRelayURL(in)
		if msg != "" || got != want {
			t.Errorf("normalizeRelayURL(%q) = %q %q, want %q", in, got, msg, want)
		}
	}
	for _, bad := range []string{"ftp://relay.example.org", "https://user:pw@relay.example.org"} {
		if _, msg := normalizeRelayURL(bad); msg == "" {
			t.Errorf("normalizeRelayURL(%q) accepted it", bad)
		}
	}
}

func TestStoredAppKeysAreConvertedToResticPasswords(t *testing.T) {
	in := newInstance(t, "cellar", strings.Repeat("a1", 32))
	theirs := strings.Repeat("c3", 32)
	enc, err := secret.Encrypt(in.appKey, []byte(theirs))
	if err != nil {
		t.Fatal(err)
	}
	rr, err := in.st.CreateReceivedRepo(store.ReceivedRepo{Name: "old", Repo: "/host/user/old", LegacyAppKeyEnc: enc})
	if err != nil {
		t.Fatal(err)
	}
	ps, err := in.st.CreatePullSource(store.PullSource{Name: "old", Repo: "rest:http://x/old", Domain: "containers", LegacyAppKeyEnc: enc})
	if err != nil {
		t.Fatal(err)
	}
	if err := in.svc.ConvertLegacyAppKeys(); err != nil {
		t.Fatal(err)
	}
	gotRR, _, _ := in.st.GetReceivedRepo(rr.ID)
	gotPS, _, _ := in.st.GetPullSource(ps.ID)
	for name, row := range map[string]struct{ legacy, pw []byte }{
		"received repo": {gotRR.LegacyAppKeyEnc, gotRR.ResticPasswordEnc},
		"pull source":   {gotPS.LegacyAppKeyEnc, gotPS.ResticPasswordEnc},
	} {
		if len(row.legacy) != 0 {
			t.Errorf("%s still stores the other instance's APP_KEY", name)
		}
		pw, err := secret.Decrypt(in.appKey, row.pw)
		if err != nil || string(pw) != restickey.Derive(theirs) {
			t.Errorf("%s password = %q, %v; want the one its APP_KEY derives", name, pw, err)
		}
	}
	if !gotRR.NeedsPairing() || !gotPS.NeedsPairing() {
		t.Fatal("converted rows must still ask to be paired")
	}
}

func TestMeshOfferReachesTheMemberOverTheGroup(t *testing.T) {
	a := newInstance(t, "cellar", strings.Repeat("a1", 32))
	b := newInstance(t, "attic", strings.Repeat("b2", 32))
	pairThroughRelay(t, a, b)
	peers, err := a.svc.syncFleetPeers()
	if err != nil || len(peers) != 1 {
		t.Fatalf("fleet rows = %+v, %v", peers, err)
	}
	code, out := a.do(t, http.MethodPost, "/api/fleet/peers/"+peers[0].ID+"/mesh-offer", map[string]any{
		"domain": "containers", "baseUrl": "http://192.168.1.9:8000",
	})
	if code != http.StatusOK || out["ok"] != true {
		t.Fatalf("propose: %d %v", code, out)
	}
	offers, err := b.st.ListMeshOffers()
	if err != nil || len(offers) != 1 {
		t.Fatalf("offers on the member = %+v, %v", offers, err)
	}
	if offers[0].From != "cellar" || !strings.HasSuffix(offers[0].Repo, "/"+offers[0].RESTUser+"/containers") || !strings.HasPrefix(offers[0].Repo, "rest:http://192.168.1.9:8000/bombvault-containers-") {
		t.Fatalf("offer = %+v", offers[0])
	}
}

func TestASelfBackupMeshOfferKeepsItsRepoOutOfRestServersConfigPath(t *testing.T) {
	a := newInstance(t, "cellar", strings.Repeat("a1", 32))
	b := newInstance(t, "attic", strings.Repeat("b2", 32))
	pairThroughRelay(t, a, b)
	peers, err := a.svc.syncFleetPeers()
	if err != nil || len(peers) != 1 {
		t.Fatalf("fleet rows = %+v, %v", peers, err)
	}
	code, out := a.do(t, http.MethodPost, "/api/fleet/peers/"+peers[0].ID+"/mesh-offer", map[string]any{
		"domain": "config", "baseUrl": "http://192.168.1.9:8000/",
	})
	if code != http.StatusOK || out["ok"] != true {
		t.Fatalf("propose: %d %v", code, out)
	}
	offers, err := b.st.ListMeshOffers()
	if err != nil || len(offers) != 1 {
		t.Fatalf("offers on the member = %+v, %v", offers, err)
	}
	if want := "rest:http://192.168.1.9:8000/" + offers[0].RESTUser + "/selfbackup"; offers[0].Repo != want {
		t.Fatalf("offered repo = %q, want %q", offers[0].Repo, want)
	}
}

func TestAnOldFleetRowIsTakenOverByTheMemberWithItsName(t *testing.T) {
	a := newInstance(t, "cellar", strings.Repeat("a1", 32))
	b := newInstance(t, "attic", strings.Repeat("b2", 32))
	old, err := a.st.CreateFleetPeer(store.FleetPeer{Name: "attic box", URL: "https://192.168.1.9:3443", Enabled: true, LastPollInstanceName: "attic"})
	if err != nil {
		t.Fatal(err)
	}
	pairThroughRelay(t, a, b)
	peers, err := a.svc.syncFleetPeers()
	if err != nil || len(peers) != 1 {
		t.Fatalf("fleet rows = %+v, %v; want the old row reused", peers, err)
	}
	if peers[0].ID != old.ID || peers[0].MemberID != b.id(t) || peers[0].NeedsPairing() {
		t.Fatalf("fleet row = %+v, want the old row paired with attic", peers[0])
	}
}

func TestTheLargestMeshOfferFitsACall(t *testing.T) {
	if meshOfferBodyMax > group.MaxCallBytes {
		t.Fatalf("an offer may be %d bytes, over the %d a call to a member carries", meshOfferBodyMax, group.MaxCallBytes)
	}
}

// dialServedRelay connects to the relay an instance serves the way a member
// would and reports once the relay has registered the connection.
func dialServedRelay(t *testing.T, in *instance, url string) *websocket.Conn {
	t.Helper()
	g, err := in.st.GetGroupState()
	if err != nil {
		t.Fatal(err)
	}
	sec, err := in.svc.groupSecret(g)
	if err != nil || sec == nil {
		t.Fatalf("group secret: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(url, "http")+relayConnectPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ws.CloseNow() })
	const id = "0123456789abcdef0123456789abcdef01234567"
	ident, _ := relay.SealIdentity(group.Domain.FrameKey(sec), id, relay.Identity{Name: "member"})
	hello, _ := relay.Encode(relay.TypeHello, relay.Hello{Key: group.Domain.GroupKey(sec), Announce: relay.Announce{InstanceID: id, Sealed: ident}})
	if err := ws.Write(ctx, websocket.MessageText, hello); err != nil {
		t.Fatal(err)
	}
	waitForRelayClients(t, in, 1)
	return ws
}

func waitForRelayClients(t *testing.T, in *instance, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for in.svc.relayServer().Len() != want {
		if time.Now().After(deadline) {
			t.Fatalf("the served relay holds %d connections, want %d", in.svc.relayServer().Len(), want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestTheServedRelayDropsItsConnectionsWhenTheSwitchGoesOffOrTheGroupIsLeft(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("b2", 32))
	srv := httptest.NewServer(in.router)
	t.Cleanup(srv.Close)
	in.do(t, http.MethodPut, "/api/group/relay", map[string]any{"mode": "own", "serve": true})
	in.do(t, http.MethodPost, "/api/group/phrase", nil)

	dialServedRelay(t, in, srv.URL)
	in.do(t, http.MethodPut, "/api/group/relay", map[string]any{"serve": false})
	waitForRelayClients(t, in, 0)

	in.do(t, http.MethodPut, "/api/group/relay", map[string]any{"serve": true})
	dialServedRelay(t, in, srv.URL)
	in.do(t, http.MethodDelete, "/api/group", nil)
	waitForRelayClients(t, in, 0)
}

func TestAMembersRefusalReachesThePageAsAFixedMessage(t *testing.T) {
	a := newInstance(t, "cellar", strings.Repeat("a1", 32))
	b := newInstance(t, "attic", strings.Repeat("b2", 32))
	pairThroughRelay(t, a, b)
	err := a.svc.callMember(context.Background(), b.id(t), http.MethodPost, "/api/group/peer/check/bogus", nil, nil)
	if !errors.Is(err, errMemberRefused) {
		t.Fatalf("a refused call = %v, want %v", err, errMemberRefused)
	}
}

// The old ciphertext must leave the database files, not only the rows:
// SQLite keeps rewritten bytes in free space and the write-ahead log.
func TestConvertedAppKeysLeaveNoBytesInTheDatabaseFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bombvault.db")
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	st := store.New(db)
	appKey := strings.Repeat("a1", 32)
	enc, err := secret.Encrypt(appKey, []byte(strings.Repeat("c3", 32)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreatePullSource(store.PullSource{Name: "old", Repo: "rest:http://x/old", Domain: "containers", LegacyAppKeyEnc: enc}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateReceivedRepo(store.ReceivedRepo{Name: "old", Repo: "/host/user/old", LegacyAppKeyEnc: enc}); err != nil {
		t.Fatal(err)
	}
	svc := NewService(config.Config{AppKey: appKey, DataDir: t.TempDir()}, st, nil, nil, &passwordEngine{})
	if err := svc.ConvertLegacyAppKeys(); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{path, path + "-wal"} {
		raw, err := os.ReadFile(f) //nolint:gosec // G304: the database files under the test's own TempDir
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if bytes.Contains(raw, enc) {
			t.Errorf("%s still holds the converted APP_KEY's ciphertext", filepath.Base(f))
		}
	}
}

func TestTheGroupViewListsTheAddressesTheInstanceFoundForItself(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("b2", 32))
	_, out := in.do(t, http.MethodGet, "/api/group", nil)
	list, ok := out["ownAddresses"].([]any)
	if !ok {
		t.Fatalf("the group view has no list of its own addresses: %v", out["ownAddresses"])
	}
	for _, a := range list {
		if s, _ := a.(string); s == "" || strings.HasPrefix(s, "127.") || strings.HasPrefix(s, "169.254.") {
			t.Errorf("an address of its own: %v", a)
		}
	}
}

// The instances in these tests reach each other only through the relay the
// test started. A direct address learned from a test request would send every
// peer call to that host first.
func TestPairedTestInstancesHaveNoDirectAddressOutsideTheTest(t *testing.T) {
	a := newInstance(t, "cellar", strings.Repeat("a1", 32))
	b := newInstance(t, "attic", strings.Repeat("b2", 32))
	pairThroughRelay(t, a, b)
	askForRole(t, a, b, store.RoleFetcher, "containers")
	for _, in := range []*instance{a, b} {
		for _, m := range in.svc.pairing().Members() {
			if strings.Contains(m.Address, "example.com") {
				t.Fatalf("%s calls %s at %q first", in.svc.selfDirectURL(), m.Name, m.Address)
			}
		}
	}
}

func TestLeavingTheGroupTakesTheMembersOffBothInstancesLists(t *testing.T) {
	a := newInstance(t, "cellar", strings.Repeat("a1", 32))
	b := newInstance(t, "attic", strings.Repeat("b2", 32))
	pairThroughRelay(t, a, b)
	for _, in := range []*instance{a, b} {
		if _, err := in.st.CreateFleetPeer(store.FleetPeer{Name: "barn", URL: "https://192.168.1.10:3443", Enabled: true}); err != nil {
			t.Fatal(err)
		}
	}
	listed := func(in *instance) []string {
		t.Helper()
		_, out := in.do(t, http.MethodGet, "/api/fleet/peers", nil)
		peers, _ := out["peers"].([]any)
		var names []string
		for _, p := range peers {
			row, _ := p.(map[string]any)
			names = append(names, row["name"].(string))
		}
		slices.Sort(names)
		return names
	}
	if got := listed(a); !slices.Equal(got, []string{"attic", "barn"}) {
		t.Fatalf("a lists %v before anybody left", got)
	}
	if got := listed(b); !slices.Equal(got, []string{"barn", "cellar"}) {
		t.Fatalf("b lists %v before anybody left", got)
	}

	if code, out := b.do(t, http.MethodDelete, "/api/group", nil); code != http.StatusOK || out["active"] != false {
		t.Fatalf("leave: %d %v", code, out)
	}
	if got := listed(b); !slices.Equal(got, []string{"barn"}) {
		t.Fatalf("b lists %v after it left, want only the row nobody paired", got)
	}
	if got := listed(a); !slices.Equal(got, []string{"barn"}) {
		t.Fatalf("a lists %v right after b left, want b gone", got)
	}

	if code, _ := a.do(t, http.MethodDelete, "/api/group", nil); code != http.StatusOK {
		t.Fatalf("leave: %d", code)
	}
	if got := listed(a); !slices.Equal(got, []string{"barn"}) {
		t.Fatalf("a lists %v after both left", got)
	}
}

func TestOnlyTheMemberItselfCanSayThatItLeaves(t *testing.T) {
	a := newInstance(t, "cellar", strings.Repeat("a1", 32))
	b := newInstance(t, "attic", strings.Repeat("b2", 32))
	pairThroughRelay(t, a, b)
	if _, err := a.svc.syncFleetPeers(); err != nil {
		t.Fatal(err)
	}
	forged, err := b.svc.signCall(keydeposit.ProofLeave, a.id(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	// A third member that names b signs with its own key, not b's.
	forged.Key = keydeposit.OwnerKey(bytes.Repeat([]byte{7}, 32))
	if out := peerCallAs(t, a, b.id(t), "/api/group/peer/leave", forged); out["ok"] != false {
		t.Fatalf("a leave signed with another key was taken: %v", out)
	}
	peers, err := a.st.ListFleetPeers()
	if err != nil || len(peers) != 1 || len(a.svc.pairing().Members()) != 1 {
		t.Fatalf("after a forged leave a keeps rows %+v and members %+v, want b on both", peers, a.svc.pairing().Members())
	}
}

func TestAnInstanceThatCannotOpenItsPhraseLeavesTheGroupAlone(t *testing.T) {
	a := newInstance(t, "cellar", strings.Repeat("a1", 32))
	b := newInstance(t, "attic", strings.Repeat("b2", 32))
	pairThroughRelay(t, a, b)

	b.svc.cfg.AppKey = strings.Repeat("c3", 32)
	b.svc.applyGroup()
	if b.svc.pairing().Active() {
		t.Fatal("b still runs the group with a phrase it cannot open")
	}
}

func TestACallTurnedAwayAtTheMembersDoorReadsAsARefusal(t *testing.T) {
	for _, c := range []struct {
		err  error
		want error
	}{
		{group.ErrNotMember, errMemberGone},
		{kitgroup.ErrRemoved, errMemberGone},
		{fmt.Errorf("%w: refused with HTTP 403", kitgroup.ErrStranger), errMemberGone},
		{&kitgroup.StatusError{Address: "https://attic:8443", Status: http.StatusTooManyRequests}, errMemberRefused},
		{kitgroup.ErrUnreachable, errMemberSilent},
	} {
		if got := unanswered(http.MethodGet, "/api/group/peer/status", "m1", c.err); !errors.Is(got, c.want) {
			t.Errorf("%v reads as %v, want %v", c.err, got, c.want)
		}
	}
}

func TestAnInstanceWithoutANameGoesByItsHostNameOnItsOwnPairingCard(t *testing.T) {
	inst := newInstance(t, "", strings.Repeat("c3", 32))
	inst.svc.hostName = func() (string, error) { return "workbench", nil }

	if code, out := inst.do(t, http.MethodGet, "/api/group", nil); code != http.StatusOK || out["name"] != "workbench" {
		t.Fatalf("GET /api/group = %d name %v, want workbench: the other members show it under that name", code, out["name"])
	}
}

func TestAnInstanceWithoutAPortOfItsOwnOffersNoDirectAddress(t *testing.T) {
	inst := newInstance(t, "desk", strings.Repeat("c4", 32))
	inst.svc.cfg.Port, inst.svc.cfg.HTTPSPort = 0, 0

	if addr := inst.svc.directURL(store.GroupState{}); addr != "" {
		t.Fatalf("direct address %q, want none: nothing answers on port 0", addr)
	}
}

func TestAFreshInstanceOpensNothingOnTheNetwork(t *testing.T) {
	in := newInstance(t, "desk", strings.Repeat("d4", 32))
	in.svc.StartGroup()
	if in.svc.pairing().Listening() {
		t.Fatal("an instance in no group listens on the local network")
	}
}

func TestTheRelayCannotBeSwitchedOff(t *testing.T) {
	in := newInstance(t, "attic", strings.Repeat("b2", 32))
	_, body := in.do(t, http.MethodPut, "/api/group/relay", map[string]any{"mode": "off"})
	if body["ok"] != false {
		t.Fatalf("switching the relay off = %v, want a refusal", body)
	}
	_, body = in.do(t, http.MethodPut, "/api/group/relay", map[string]any{"mode": "own"})
	if body["ok"] != true {
		t.Fatalf("an own relay = %v, want it taken", body)
	}
}
