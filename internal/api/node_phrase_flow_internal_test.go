package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/keydeposit"
	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/secret"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// memberOfHome is a BombVault that runs on its own, on a server or with
// desktop on a computer, and joined home's group with the phrase home showed.
func memberOfHome(t *testing.T, home *instance, name string, desktop bool) *instance {
	t.Helper()
	in := newInstance(t, name, strings.Repeat("c3", 32))
	if desktop {
		in.svc.SetPlatform(platform.Desktop{})
	}
	in.svc.ServeNodeAPI(in.router)
	t.Cleanup(in.svc.CloseHomeLink)
	pairThroughRelay(t, home, in)
	return in
}

// listedNode is node id as GET /api/nodes on home lists it.
func listedNode(t *testing.T, home *instance, id string) map[string]any {
	t.Helper()
	code, out := home.do(t, http.MethodGet, "/api/nodes", nil)
	if code != http.StatusOK || out["ok"] != true {
		t.Fatalf("list = %d %v", code, out)
	}
	list, _ := out["nodes"].([]any)
	for _, n := range list {
		if m, _ := n.(map[string]any); m["id"] == id {
			return m
		}
	}
	t.Fatalf("nodes %v do not list %s", list, id)
	return nil
}

// setPlanned flips Let this server plan it for node id on home.
func setPlanned(t *testing.T, home *instance, id string, on bool) {
	t.Helper()
	if code, out := home.do(t, http.MethodPut, "/api/nodes/"+id+"/planned", map[string]any{"planned": on}); code != http.StatusOK || out["ok"] != true {
		t.Fatalf("planned %v = %d %v", on, code, out)
	}
}

// plannedBy is who the instance says plans its backups, "" for itself.
func plannedBy(t *testing.T, in *instance) string {
	t.Helper()
	code, out := in.do(t, http.MethodGet, "/api/group", nil)
	if code != http.StatusOK || out["ok"] != true {
		t.Fatalf("group = %d %v", code, out)
	}
	by, _ := out["plannedBy"].(string)
	return by
}

func TestAComputerJoinsWithThePhraseAndHomePlansItOnceSwitchedOn(t *testing.T) {
	home := homeWithRelay(t)
	pc := memberOfHome(t, home, "laptop", true)
	pc.svc.SetHeldWaits(func() []IdleWait { return []IdleWait{{Domain: "files", Name: "Documents", Reason: "battery"}} })
	if c := candidate(t, home, pc.id(t)); c["state"] != nodeOfferOpen || c["deployment"] != "desktop" {
		t.Fatalf("candidate = %v", c)
	}

	id := adoptMember(t, home, pc)

	n := listedNode(t, home, id)
	if n["kind"] != "computer" || n["planned"] != false || n["paired"] != "phrase" || n["containersCadence"] != "off" {
		t.Errorf("listed before planning = %v", n)
	}
	if n["os"] == nil || n["os"] == "" || n["waiting"] != "battery" {
		t.Errorf("an online computer names neither its system nor why it waits: %v", n)
	}
	if by := plannedBy(t, pc); by != "" {
		t.Errorf("the computer says %q plans it before anyone switched planning on", by)
	}

	setPlanned(t, home, id, true)
	if n := listedNode(t, home, id); n["planned"] != true {
		t.Errorf("listed once planned = %v", n)
	}
	if by := plannedBy(t, pc); by != "home" {
		t.Errorf("the computer says %q plans it, want home", by)
	}

	setPlanned(t, home, id, false)
	if n := listedNode(t, home, id); n["planned"] != false {
		t.Errorf("listed once planning is off again = %v", n)
	}
	if by := plannedBy(t, pc); by != "" {
		t.Errorf("the computer still says %q plans it", by)
	}
}

func TestAServerJoinsWithThePhraseAndHomeAdoptsItAsAServer(t *testing.T) {
	home := homeWithRelay(t)
	vps := memberOfHome(t, home, "vps", false)
	if c := candidate(t, home, vps.id(t)); c["state"] != nodeOfferOpen || c["deployment"] != "container" {
		t.Fatalf("candidate = %v", c)
	}

	id := adoptMember(t, home, vps)

	if n := listedNode(t, home, id); n["kind"] != "server" || n["planned"] != false || n["paired"] != "phrase" {
		t.Errorf("listed before planning = %v", n)
	}
	setPlanned(t, home, id, true)
	if n := listedNode(t, home, id); n["planned"] != true {
		t.Errorf("listed once planned = %v", n)
	}
	if by := plannedBy(t, vps); by != "home" {
		t.Errorf("the server says %q plans it, want home", by)
	}
}

func TestAMemberHomeDoesNotPlanTakesNoOrdersFromIt(t *testing.T) {
	home := homeWithRelay(t)
	pc := memberOfHome(t, home, "laptop", true)
	id := adoptMember(t, home, pc)
	link, ok := home.svc.nodeLinkOf(id)
	if !ok {
		t.Fatal("home holds no link to the computer")
	}
	run := func() error {
		var ans nodeRunAnswer
		return home.svc.callNode(context.Background(), link, keydeposit.ProofNodeRun, id, nodeRunPath, nodeRunCall{Domain: "files"}, &ans)
	}
	if err := run(); !errors.Is(err, errNodeNotPlanned) {
		t.Errorf("a backup started before planning = %v, want errNodeNotPlanned", err)
	}
	if code, out := home.do(t, http.MethodPost, "/api/nodes/"+id+"/placement", map[string]any{"kind": "receiver"}); out["ok"] != false {
		t.Errorf("a placement before planning = %d %v", code, out)
	}

	setPlanned(t, home, id, true)
	if err := run(); err != nil {
		t.Errorf("a backup started once planned = %v", err)
	}
}

func TestAPlannedComputerSendsItsFoldersWhereHomePlacedThem(t *testing.T) {
	home := homeWithRelay(t)
	repos := newRepoStore()
	home.svc.engine = repos
	if err := home.svc.SetCloudCredSets([]CloudCredSet{
		{ID: "own", Name: "home's", CloudCreds: CloudCreds{S3KeyID: "HOME", S3Secret: "home-secret"}},
		{ID: "laptop", Name: "the laptop's", CloudCreds: CloudCreds{S3KeyID: "PC", S3Secret: "pc-secret"}},
	}); err != nil {
		t.Fatal(err)
	}
	dest, err := home.st.SaveDestination(store.OffsiteTarget{Name: "Bucket", Repo: "s3:https://s3.example.org/bucket", CredsRef: "own"})
	if err != nil {
		t.Fatal(err)
	}
	pc := memberOfHome(t, home, "laptop", true)
	pc.svc.engine = repos
	id := adoptMember(t, home, pc)
	setPlanned(t, home, id, true)

	code, out := home.do(t, http.MethodPost, "/api/nodes/"+id+"/placement", map[string]any{"kind": "location", "location": dest.ID, "signIn": "laptop"})
	if code != http.StatusOK || out["ok"] != true {
		t.Fatalf("place = %d %v", code, out)
	}
	reach, _ := out["reach"].([]any)
	for _, r := range reach {
		if m, _ := r.(map[string]any); m["reached"] != true {
			t.Errorf("the computer did not open home's repository: %v", m)
		}
	}
	want := "s3:https://s3.example.org/bucket/bombvault-node-" + id[:12] + "-files"
	if got, err := pc.svc.sectionRepo("files", ""); err != nil || got != want {
		t.Errorf("the folders go to %q (%v), want %q", got, err, want)
	}

	setPlanned(t, home, id, false)
	if got, err := pc.svc.sectionRepo("files", ""); !errors.Is(err, ErrNoLocation) {
		t.Errorf("once home plans it no more the folders go to %q (%v), want their own location", got, err)
	}
}

func TestAnInstanceWithNodesOfItsOwnIsNoNodeToAdopt(t *testing.T) {
	home := homeWithRelay(t)
	other := newInstance(t, "cellar", strings.Repeat("c3", 32))
	if err := other.st.AddNode(store.Node{ID: "aabbccddeeff00", Name: "vps", AppKeyEnc: []byte{1}, RelayMode: "project", CreatedAt: 1}); err != nil {
		t.Fatal(err)
	}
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

func TestHomeStartsNoBackupsOnANodeItDoesNotPlan(t *testing.T) {
	home := newInstance(t, "home", strings.Repeat("a1", 32))
	n := store.Node{ID: "aabbccddeeff00", Name: "laptop", AppKeyEnc: []byte{1}, RelayMode: "project", CreatedAt: 1, AdoptedAt: 1,
		FilesCadence: "daily 03:00", Placement: nodePlaceReceiver, MemberID: "m1", OwnPlan: true}
	if err := home.st.AddNode(n); err != nil {
		t.Fatal(err)
	}
	if _, ok := home.svc.nodes.Next(time.Now()); ok {
		t.Error("home plans a backup on a node it does not plan")
	}
	if err := home.st.SetNodeOwnPlan(n.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, ok := home.svc.nodes.Next(time.Now()); !ok {
		t.Error("home plans nothing on a node it plans")
	}
}

func TestAnInstanceOnItsOwnPlanThatReplacesALostNodeWaitsToBePlannedAgain(t *testing.T) {
	p := locationPlaced(t)
	fresh := newInstance(t, "vps-new", strings.Repeat("c3", 32))
	fresh.svc.engine = p.repos
	t.Cleanup(fresh.svc.CloseHomeLink)
	pairThroughRelay(t, p.home, fresh)
	link, _ := p.home.svc.nodeLinkOf(p.id)
	p.node.svc.CloseHomeLink()
	eventually(t, "home to see the node away", func() bool { return !link.Online() })

	if code, out := p.home.do(t, http.MethodPost, "/api/nodes/"+p.id+"/replace", map[string]any{"memberId": fresh.id(t)}); code != http.StatusOK || out["ok"] != true {
		t.Fatalf("replace = %d %v", code, out)
	}
	eventually(t, "home to take the instance on", func() bool {
		l, err := fresh.st.GetNodeLink()
		return err == nil && l.AdoptedAt != 0
	})
	eventually(t, "home to stop trying to place the instance", func() bool { return homeDoneWith(p.home, p.id) })
	if n := listedNode(t, p.home, p.id); n["planned"] != false || n["waiting"] != nodeWaitPlan {
		t.Errorf("listed before planning = %v, want it waiting to be planned", n)
	}
	if got, err := fresh.svc.sectionRepo("containers", ""); !errors.Is(err, ErrNoLocation) {
		t.Errorf("the instance backs up to %q (%v) before anyone let home plan it", got, err)
	}

	setPlanned(t, p.home, p.id, true)
	eventually(t, "the instance to back up where the lost node did", func() bool {
		got, err := fresh.svc.sectionRepo("containers", "")
		return err == nil && got == p.placedAt
	})
	if n := listedNode(t, p.home, p.id); n["waiting"] == nodeWaitPlan {
		t.Errorf("listed once planned = %v, still waiting to be planned", n)
	}
}

// homeDoneWith reports whether home has nothing left to tell node id.
func homeDoneWith(home *instance, id string) bool {
	home.svc.nodeMu.Lock()
	hn := home.svc.nodeLinks[id]
	home.svc.nodeMu.Unlock()
	if hn == nil {
		return false
	}
	select {
	case <-hn.done:
		return true
	default:
		return false
	}
}

func TestAPlannedServerSealsTheContainerDefinitionsItBacksUpForHomeUnderTheNodeKey(t *testing.T) {
	home := homeWithRelay(t)
	vps := memberOfHome(t, home, "vps", false)
	id := adoptMember(t, home, vps)
	def := []byte(`{"inspect":{"Name":"/plex","Config":{"Image":"plexinc/pms-docker:latest"}}}`)
	before, err := vps.svc.sealDefinition(def)
	if err != nil {
		t.Fatal(err)
	}

	setPlanned(t, home, id, true)

	n, err := home.st.GetNode(id)
	if err != nil {
		t.Fatal(err)
	}
	nodeKey, err := secret.Decrypt(home.svc.cfg.AppKey, n.AppKeyEnc)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := vps.svc.sealDefinition(def)
	if err != nil {
		t.Fatal(err)
	}
	if plain, err := secret.Decrypt(string(nodeKey), sealed); err != nil || string(plain) != string(def) {
		t.Errorf("home cannot open a definition the planned server sealed: %v", err)
	}
	if plain, err := vps.svc.openDefinition(before); err != nil || string(plain) != string(def) {
		t.Errorf("a definition sealed on the own plan does not open once home plans the server: %v", err)
	}

	setPlanned(t, home, id, false)
	if plain, err := vps.svc.openDefinition(sealed); err != nil || string(plain) != string(def) {
		t.Errorf("a definition sealed for home does not open once the server plans itself: %v", err)
	}
}

func TestTheCardOfANodeThatIsAwayNamesTheSystemHomeLastHeard(t *testing.T) {
	home := homeWithRelay(t)
	pc := memberOfHome(t, home, "laptop", true)
	id := adoptMember(t, home, pc)
	heard, _ := listedNode(t, home, id)["os"].(string)
	if heard == "" {
		t.Fatal("the online computer names no system, so the test proves nothing")
	}
	link, _ := home.svc.nodeLinkOf(id)

	pc.svc.CloseHomeLink()
	eventually(t, "home to see the computer away", func() bool { return !link.Online() })

	if n := listedNode(t, home, id); n["online"] != false || n["os"] != heard {
		t.Errorf("listed while away = %v, want os %q", n, heard)
	}
}

func TestAServerHomeLetGoIsOfferedToItAgainAndAdoptedWithAdd(t *testing.T) {
	home := homeWithRelay(t)
	vps := phraseNode(t, home, "vps", strings.Repeat("c3", 32))
	if c := candidate(t, home, vps.id(t)); c["released"] == true {
		t.Fatalf("a member home never planned counts as let go: %v", c)
	}
	id := adoptMember(t, home, vps)
	if code, out := home.do(t, http.MethodDelete, "/api/nodes/"+id, nil); code != http.StatusOK || out["told"] != true {
		t.Fatalf("release = %d %v", code, out)
	}

	if c := candidate(t, home, vps.id(t)); c["state"] != nodeOfferOpen || c["released"] != true {
		t.Fatalf("candidate once let go = %v", c)
	}
	again := adoptMember(t, home, vps)
	if n := listedNode(t, home, again); n["paired"] != "phrase" {
		t.Errorf("listed once added again = %v", n)
	}
}

// offsiteSpy counts the off-site copies that reached their destination,
// which it makes unreachable so each one ends there.
type offsiteSpy struct {
	*repoStore
	listed int
}

func (o *offsiteSpy) Snapshots(context.Context, string, restic.Mode) ([]restic.Snapshot, error) {
	o.listed++
	return nil, errOffsiteUnreachable
}

func (o *offsiteSpy) RepoOpens(context.Context, string, restic.Mode) bool { return false }

func (o *offsiteSpy) RepoOpensErr(context.Context, string, restic.Mode) error {
	return errOffsiteUnreachable
}

var errOffsiteUnreachable = errors.New("dial tcp: connection refused")

// copiesOffSite reports whether a backup of in's folders, alone or as a
// round, goes on to in's own off-site target.
func copiesOffSite(t *testing.T, in *instance, repo string) bool {
	t.Helper()
	settings, err := in.st.MutateSettings(func(s *store.Settings) error {
		s.FilesOffsite = "s3:https://offsite.example.org/laptop"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	spy := &offsiteSpy{repoStore: newRepoStore()}
	in.svc.engine = spy
	in.svc.replicateOffsite(context.Background(), "files", settings, repo, "Documents")
	alone := spy.listed > 0
	spy.listed = 0
	in.svc.ReplicateOffsiteAfterBulk(context.Background(), "files")
	if round := spy.listed > 0; round != alone {
		t.Fatalf("a single backup copies off site %v, a round %v", alone, round)
	}
	return alone
}

func TestAPlannedComputerLeavesTheOffSiteCopyOfItsFoldersToHome(t *testing.T) {
	home := homeWithRelay(t)
	pc := memberOfHome(t, home, "laptop", true)
	id := adoptMember(t, home, pc)
	repo := filepath.Join(t.TempDir(), "files")
	if !copiesOffSite(t, pc, repo) {
		t.Fatal("a computer on its own plan copies nothing off site, so the test proves nothing")
	}

	setPlanned(t, home, id, true)
	if copiesOffSite(t, pc, repo) {
		t.Error("a computer home plans copied its folders to its own off-site target")
	}
}

func TestHomeSendsAComputerOnlyItsFoldersSinceAComputerHasNoContainers(t *testing.T) {
	home := homeWithRelay(t)
	repos := newRepoStore()
	home.svc.engine = repos
	if err := home.svc.SetCloudCredSets([]CloudCredSet{
		{ID: "own", Name: "home's", CloudCreds: CloudCreds{S3KeyID: "HOME", S3Secret: "home-secret"}},
		{ID: "laptop", Name: "the laptop's", CloudCreds: CloudCreds{S3KeyID: "NODE", S3Secret: "node-secret"}},
	}); err != nil {
		t.Fatal(err)
	}
	dest, err := home.st.SaveDestination(store.OffsiteTarget{Name: "Bucket", Repo: "s3:https://s3.example.org/bucket", CredsRef: "own"})
	if err != nil {
		t.Fatal(err)
	}
	pc := memberOfHome(t, home, "laptop", true)
	pc.svc.engine = repos
	id := adoptMember(t, home, pc)
	setPlanned(t, home, id, true)

	if code, out := home.do(t, http.MethodPost, "/api/nodes/"+id+"/placement", map[string]any{"kind": "location", "location": dest.ID, "signIn": "laptop"}); code != http.StatusOK || out["ok"] != true {
		t.Fatalf("place = %d %v", code, out)
	}
	if kept, err := pc.st.NodePlacements(); err != nil || len(kept) != 1 || kept[0].Domain != "files" {
		t.Errorf("the computer keeps %+v %v, want its folders alone", kept, err)
	}
	for repo := range repos.keys {
		if strings.HasSuffix(repo, "-containers") {
			t.Errorf("home made %s for a computer", repo)
		}
	}
	if watched, _ := home.st.ListReceivedRepos(); len(watched) != 1 {
		t.Errorf("home watches %+v, want the folders' repository alone", watched)
	}
}

// heldFolderSets are the names of the folder sets home keeps among the
// records of node id.
func heldFolderSets(t *testing.T, home *instance, id string) []string {
	t.Helper()
	held, err := home.svc.heldNodeRecords(id)
	if err != nil || len(held) == 0 {
		return nil
	}
	zr, err := gzip.NewReader(bytes.NewReader(held))
	if err != nil {
		t.Fatal(err)
	}
	var rec store.OwnRecords
	if err := json.NewDecoder(zr).Decode(&rec); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range rec.FileSets {
		out = append(out, f.Name)
	}
	return out
}

func TestANodeHandsHomeAFolderSetItAddedWithinMomentsSoAReplacementGetsIt(t *testing.T) {
	home := homeWithRelay(t)
	server := memberOfHome(t, home, "vps", false)
	id := adoptMember(t, home, server)

	if _, err := server.st.CreateFileSet(store.FileSet{Name: "invoices", Path: "invoices", Enabled: true}); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(45 * time.Second)
	for !slices.Contains(heldFolderSets(t, home, id), "invoices") {
		if time.Now().After(deadline) {
			t.Fatalf("home holds the folder sets %v, without the one the server added", heldFolderSets(t, home, id))
		}
		time.Sleep(100 * time.Millisecond)
	}
}
