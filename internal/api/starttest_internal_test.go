package api

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// startTestDocker plays the Docker daemon for start tests. Its embedded
// Docker is nil, so any call that could touch the original container (stop,
// remove, recreate) panics the test.
type startTestDocker struct {
	dockercli.Docker
	mu        sync.Mutex
	states    []dockercli.IsolatedState
	proberRC  int
	networks  []string
	started   []dockercli.IsolatedSpec
	removedC  []string
	removedN  []string
	probers   []dockercli.ProberSpec
	leftoverC []string
	leftoverN []string
	netOwners []string
	askedFor  string
	events    []string
	onState   func()
}

func (d *startTestDocker) Inspect(context.Context, string) (model.Inspect, error) {
	return model.Inspect{Image: "sha256:bombvault"}, nil
}

func (d *startTestDocker) CreateTestNetwork(_ context.Context, name, instance string) error {
	d.networks = append(d.networks, name)
	d.netOwners = append(d.netOwners, instance)
	return nil
}

func (d *startTestDocker) RemoveTestNetwork(_ context.Context, name string) error {
	d.removedN = append(d.removedN, name)
	return nil
}

func (d *startTestDocker) StartIsolated(_ context.Context, spec dockercli.IsolatedSpec) error {
	d.started = append(d.started, spec)
	d.events = append(d.events, "start "+spec.Name)
	return nil
}

func (d *startTestDocker) IsolatedState(_ context.Context, name string) (dockercli.IsolatedState, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.events = append(d.events, "state "+name)
	if d.onState != nil {
		d.onState()
	}
	st := d.states[0]
	if len(d.states) > 1 {
		d.states = d.states[1:]
	}
	return st, nil
}

func (d *startTestDocker) RemoveTestContainer(_ context.Context, name string) error {
	d.removedC = append(d.removedC, name)
	return nil
}

func (d *startTestDocker) RunProber(_ context.Context, spec dockercli.ProberSpec) (int, error) {
	d.probers = append(d.probers, spec)
	return d.proberRC, nil
}

func (d *startTestDocker) StartTestLeftovers(_ context.Context, instance string) ([]string, []string, error) {
	d.askedFor = instance
	return d.leftoverC, d.leftoverN, nil
}

// startTestEngine restores nothing but records where it was asked to.
type startTestEngine struct {
	ResticEngine
	restored []string
	err      error
	calls    []string
}

func (e *startTestEngine) Unlock(_ context.Context, _ string, removeAll bool, _ restic.Mode) error {
	if removeAll {
		e.calls = append(e.calls, "Unlock(all)")
	} else {
		e.calls = append(e.calls, "Unlock")
	}
	return nil
}

func (e *startTestEngine) Snapshot(_ context.Context, _, id string, _ restic.Mode) (restic.Snapshot, error) {
	return restic.Snapshot{ID: id}, nil
}

func (e *startTestEngine) StatsRestoreSize(context.Context, string, string, restic.Mode) (int, int64, error) {
	return 0, 0, nil
}

func (e *startTestEngine) RestoreAll(_ context.Context, _, snapshotID, target string, _ restic.Mode, _ ...string) error {
	e.restored = append(e.restored, snapshotID+"->"+target)
	e.calls = append(e.calls, "RestoreAll")
	return e.err
}

func init() {
	startTestPoll = time.Millisecond
	startTestSettle = time.Millisecond
}

func newStartTestService(t *testing.T, d *startTestDocker, in model.Inspect) (*Service, store.Target, *startTestEngine) {
	t.Helper()
	st := newTestStore(t)
	settings, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.ContainersPath = "backups/containers"
	settings.RestoreFolder = "restore"
	if err := st.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	mountRoot := t.TempDir()
	def, err := json.Marshal(containerDefinition{Inspect: in, AppdataPaths: []string{path.Clean(mountRoot) + "/appdata/whoami"}})
	if err != nil {
		t.Fatal(err)
	}
	tg, err := st.UpsertTarget(store.Target{ContainerName: "whoami", Definition: string(def)})
	if err != nil {
		t.Fatal(err)
	}
	recordBackup(t, st, tg.ID, "abcd1234")
	eng := &startTestEngine{}
	s := &Service{
		store: st, engine: eng, docker: d,
		cfg:          config.Config{HostMountRoot: mountRoot, HostSourceRoot: "/mnt"},
		repoMu:       map[string]*sync.Mutex{"containers": {}},
		selfName:     "BombVault",
		selfResolved: true,
	}
	return s, tg, eng
}

func whoamiRecipe() model.Inspect {
	return model.Inspect{
		Name:   "/whoami",
		Config: model.Config{Image: "traefik/whoami"},
		HostConfig: model.HostConfig{
			Binds:        []string{"/mnt/appdata/whoami:/data:rw", "/mnt/media:/media", "cache:/cache"},
			PortBindings: map[string][]model.PortBinding{"80/tcp": {{HostPort: "8080"}}},
			NetworkMode:  "bridge",
		},
	}
}

func TestStartTestBlockerNamesWhatCannotRunInIsolation(t *testing.T) {
	cases := map[string]model.Inspect{
		"host-network":   {HostConfig: model.HostConfig{NetworkMode: "host"}},
		"privileged":     {HostConfig: model.HostConfig{Privileged: true}},
		"devices":        {HostConfig: model.HostConfig{Devices: []model.DeviceMapping{{PathOnHost: "/dev/dri"}}}},
		"host-namespace": {HostConfig: model.HostConfig{PidMode: "host"}},
		"depends-on":     {HostConfig: model.HostConfig{NetworkMode: "container:vpn"}},
		"":               {HostConfig: model.HostConfig{NetworkMode: "br0.20"}},
	}
	for want, in := range cases {
		if got := startTestBlocker(store.Target{}, in); got != want {
			t.Errorf("blocker = %q, want %q for %+v", got, want, in.HostConfig)
		}
	}
}

// targetWith is a stored entry with a recipe, for the start test plans.
func targetWith(t *testing.T, name string, in model.Inspect, tg store.Target) store.Target {
	t.Helper()
	def, err := json.Marshal(containerDefinition{Inspect: in})
	if err != nil {
		t.Fatal(err)
	}
	tg.ID = "id-" + name
	tg.ContainerName = name
	tg.Definition = string(def)
	return tg
}

func composeRecipe(project, service string, dependsOn string) model.Inspect {
	in := model.Inspect{Config: model.Config{Image: "example/" + service, Labels: map[string]string{
		"com.docker.compose.project": project,
		"com.docker.compose.service": service,
	}}}
	if dependsOn != "" {
		in.Config.Labels["com.docker.compose.depends_on"] = dependsOn
	}
	return in
}

func stampsOf(targets ...store.Target) map[string]store.BackupStamp {
	out := map[string]store.BackupStamp{}
	for _, tg := range targets {
		out[tg.ID] = store.BackupStamp{LastSuccessAt: 100}
	}
	return out
}

func TestStartTestNeedsComeFromLinksComposeTheStopListAndTheOwnersChoice(t *testing.T) {
	in := whoamiRecipe()
	in.HostConfig.Links = []string{"/pg:/whoami/database"}
	in.Config.Labels = map[string]string{
		"com.docker.compose.project":    "demo",
		"com.docker.compose.depends_on": "cache:service_started:false",
	}
	cache := targetWith(t, "demo-cache-1", composeRecipe("demo", "cache", ""), store.Target{})
	tg := store.Target{ContainerName: "whoami", StopContainers: []string{"pg", "mail"}, StartWith: []string{"search", "whoami"}}
	got := startTestNeeds(tg, in, []store.Target{cache})
	want := []startTestNeed{
		{name: "pg", aliases: []string{"database"}},
		{name: "demo-cache-1", aliases: []string{"cache"}},
		{name: "mail"},
		{name: "search"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("needs = %+v, want %+v", got, want)
	}
}

func TestStartTestPlanSkipsAnEntryWhoseCompanionHasNoBackup(t *testing.T) {
	app := targetWith(t, "whoami", whoamiRecipe(), store.Target{StopContainers: []string{"postgres"}})
	pg := targetWith(t, "postgres", model.Inspect{Config: model.Config{Image: "postgres:16"}}, store.Target{})
	for name, sc := range map[string]startTestScope{
		"not backed up": {targets: []store.Target{app, pg}, backups: stampsOf(app)},
		"unknown":       {targets: []store.Target{app}, backups: stampsOf(app)},
	} {
		if _, _, blocked := sc.plan(app); blocked != "companion-no-backup" {
			t.Errorf("%s: blocked = %q, want companion-no-backup", name, blocked)
		}
	}
}

func TestStartTestPlanReachesACompanionByTheNamesTheAppUses(t *testing.T) {
	in := whoamiRecipe()
	in.HostConfig.Links = []string{"/postgres:/whoami/db"}
	app := targetWith(t, "whoami", in, store.Target{})
	pgRecipe := model.Inspect{Config: model.Config{Image: "postgres:16"}, Network: model.NetworkEndpoint{Name: "apps", Aliases: []string{"pg"}}}
	pg := targetWith(t, "postgres", pgRecipe, store.Target{})
	sc := startTestScope{targets: []store.Target{app, pg}, backups: stampsOf(app, pg)}
	got, companions, blocked := sc.plan(app)
	if blocked != "" {
		t.Fatalf("blocked = %q, want a test with its companion", blocked)
	}
	if got.target.ContainerName != "whoami" || !slices.Contains(got.aliases, "whoami") {
		t.Fatalf("app = %+v", got)
	}
	if len(companions) != 1 || companions[0].target.ContainerName != "postgres" {
		t.Fatalf("companions = %+v", companions)
	}
	if want := []string{"postgres", "pg", "db"}; !slices.Equal(companions[0].aliases, want) {
		t.Fatalf("aliases = %v, want %v", companions[0].aliases, want)
	}
}

func TestStartTestPlanStartsCompanionsInTheirOwnDependencyOrder(t *testing.T) {
	app := targetWith(t, "whoami", whoamiRecipe(), store.Target{StartWith: []string{"web", "db"}})
	web := targetWith(t, "web", composeRecipe("p", "web", "db:service_healthy:false"), store.Target{})
	db := targetWith(t, "db", composeRecipe("p", "db", ""), store.Target{})
	sc := startTestScope{targets: []store.Target{app, web, db}, backups: stampsOf(app, web, db)}
	_, companions, blocked := sc.plan(app)
	if blocked != "" || len(companions) != 2 {
		t.Fatalf("blocked = %q, companions = %+v", blocked, companions)
	}
	if companions[0].target.ContainerName != "db" || companions[1].target.ContainerName != "web" {
		t.Fatalf("order = %s, %s, want db before web", companions[0].target.ContainerName, companions[1].target.ContainerName)
	}
}

func TestStartTestPlanStillRefusesAnAppInAnotherContainersNetwork(t *testing.T) {
	in := whoamiRecipe()
	in.HostConfig.NetworkMode = "container:vpn"
	app := targetWith(t, "whoami", in, store.Target{})
	sc := startTestScope{targets: []store.Target{app}, backups: stampsOf(app)}
	if _, _, blocked := sc.plan(app); blocked != "depends-on" {
		t.Fatalf("blocked = %q, want depends-on", blocked)
	}
}

// withCompanion stores postgres as the app's companion, backed up.
func withCompanion(t *testing.T, s *Service) {
	t.Helper()
	def, err := json.Marshal(containerDefinition{
		Inspect:      model.Inspect{Name: "/postgres", Config: model.Config{Image: "postgres:16"}},
		AppdataPaths: []string{path.Clean(s.cfg.HostMountRoot) + "/appdata/postgres"},
	})
	if err != nil {
		t.Fatal(err)
	}
	pg, err := s.store.UpsertTarget(store.Target{ContainerName: "postgres", Definition: string(def)})
	if err != nil {
		t.Fatal(err)
	}
	recordBackup(t, s.store, pg.ID, "pg000001")
	if err := s.SetStartWith(context.Background(), "whoami", []string{"postgres"}); err != nil {
		t.Fatal(err)
	}
}

func TestStartTestRunsTheCompanionFirstAndRemovesEverything(t *testing.T) {
	d := &startTestDocker{states: []dockercli.IsolatedState{{Running: true}, {Running: true, Health: "healthy"}}}
	s, tg, eng := newStartTestService(t, d, whoamiRecipe())
	withCompanion(t, s)

	rec, err := s.RunStartTest(context.Background(), tg.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !rec.OK || rec.Method != "health" {
		t.Fatalf("start test = %+v, want a pass", rec)
	}
	if len(eng.restored) != 2 || !strings.HasPrefix(eng.restored[1], "pg000001->") {
		t.Fatalf("restores = %v, want the app's and the companion's backup", eng.restored)
	}
	if len(d.started) != 2 {
		t.Fatalf("started %d copies, want 2", len(d.started))
	}
	pg, app := d.started[0], d.started[1]
	if !strings.Contains(pg.Name, "postgres") || !slices.Contains(pg.Aliases, "postgres") {
		t.Fatalf("companion %q with aliases %v", pg.Name, pg.Aliases)
	}
	if pg.Network != app.Network || pg.NanoCPUs == 0 || pg.MemoryBytes == 0 {
		t.Fatalf("companion %+v, app on %q", pg, app.Network)
	}
	if len(pg.Binds) != 0 && strings.Contains(pg.Binds[0], "/appdata/whoami") {
		t.Fatalf("companion binds %v hold the app's data", pg.Binds)
	}
	if want := []string{"start " + pg.Name, "state " + pg.Name, "start " + app.Name}; !slices.Equal(d.events[:3], want) {
		t.Fatalf("events = %v, want the companion running before the app starts", d.events)
	}
	if !slices.Equal(d.removedC, []string{app.Name, pg.Name}) || !slices.Equal(d.removedN, []string{app.Network}) {
		t.Fatalf("removed containers %v networks %v", d.removedC, d.removedN)
	}
}

func TestStartTestRecordsACompanionThatDoesNotComeUp(t *testing.T) {
	d := &startTestDocker{states: []dockercli.IsolatedState{{Running: false, ExitCode: 1}}}
	s, tg, _ := newStartTestService(t, d, whoamiRecipe())
	withCompanion(t, s)

	rec, err := s.RunStartTest(context.Background(), tg.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rec.OK || !strings.Contains(rec.Detail, "postgres") || !strings.Contains(rec.Detail, "exit code 1") {
		t.Fatalf("start test = %+v, want a failure naming the companion", rec)
	}
	if len(d.started) != 1 {
		t.Fatalf("started %d copies, want only the companion", len(d.started))
	}
	if !slices.Contains(d.removedC, d.started[0].Name) || len(d.removedN) != 1 {
		t.Fatalf("removed containers %v networks %v", d.removedC, d.removedN)
	}
}

func TestStartTestRemovesEveryCopyWhenItIsCutShort(t *testing.T) {
	d := &startTestDocker{states: []dockercli.IsolatedState{{Running: true}, {Running: true, Health: "starting"}}}
	s, tg, _ := newStartTestService(t, d, whoamiRecipe())
	withCompanion(t, s)
	tg, err := s.store.GetTargetByID(tg.ID)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reads := 0
	d.onState = func() {
		if reads++; reads == 3 {
			cancel()
		}
	}

	rec, err := s.startTest(ctx, tg, "schedule")
	if err != nil {
		t.Fatal(err)
	}
	if rec.OK {
		t.Fatalf("start test = %+v, want a failure", rec)
	}
	if len(d.started) != 2 || len(d.removedC) != 2 || len(d.removedN) != 1 {
		t.Fatalf("started %d, removed containers %v networks %v", len(d.started), d.removedC, d.removedN)
	}
}

func TestSetStartWithDropsTheEntryItselfAndRefusesBombVault(t *testing.T) {
	s, _, _ := newStartTestService(t, &startTestDocker{}, whoamiRecipe())
	if err := s.SetStartWith(context.Background(), "whoami", []string{" postgres ", "whoami", "postgres", ""}); err != nil {
		t.Fatal(err)
	}
	tg, err := s.store.GetTargetByContainer("whoami")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tg.StartWith, []string{"postgres"}) {
		t.Fatalf("start with = %v", tg.StartWith)
	}
	if err := s.SetStartWith(context.Background(), "whoami", []string{"BombVault"}); err == nil {
		t.Fatal("BombVault's own container cannot be a companion")
	}
}

func TestStartTestBlockerHonoursTheLeaveOutSwitch(t *testing.T) {
	tg := store.Target{StartTestOff: true, StopContainers: []string{"postgres"}}
	if got := startTestBlocker(tg, whoamiRecipe()); got != "left-out" {
		t.Fatalf("blocker = %q, want left-out", got)
	}
}

func TestStartTestRefusesAnEntryLeftOutOfStartTests(t *testing.T) {
	d := &startTestDocker{}
	s, tg, _ := newStartTestService(t, d, whoamiRecipe())
	if err := s.store.SetStartTestOff(tg.ContainerName, true); err != nil {
		t.Fatal(err)
	}
	_, err := s.RunStartTest(context.Background(), tg.ID)
	var blocked startTestBlocked
	if !errors.As(err, &blocked) || blocked.Code != "left-out" {
		t.Fatalf("err = %v, want the left-out refusal", err)
	}
	if len(d.networks)+len(d.started) != 0 {
		t.Fatal("nothing may be created for an entry that is left out")
	}
}

func TestScheduledStartTestSkipsEntriesThatNeedAnotherContainer(t *testing.T) {
	d := &startTestDocker{states: []dockercli.IsolatedState{{Running: true, Health: "healthy"}}}
	s, needy, _ := newStartTestService(t, d, whoamiRecipe())
	if err := s.store.SetStopContainers(needy.ContainerName, []string{"postgres"}); err != nil {
		t.Fatal(err)
	}
	def, _ := json.Marshal(containerDefinition{Inspect: whoamiRecipe()})
	left, err := s.store.UpsertTarget(store.Target{ContainerName: "alpha", Definition: string(def)})
	if err != nil {
		t.Fatal(err)
	}
	recordBackup(t, s.store, left.ID, "aa000001")
	if err := s.store.SetStartTestOff("alpha", true); err != nil {
		t.Fatal(err)
	}
	free, err := s.store.UpsertTarget(store.Target{ContainerName: "zeta", Definition: string(def)})
	if err != nil {
		t.Fatal(err)
	}
	recordBackup(t, s.store, free.ID, "bb000002")
	if err := s.store.AddStartTest(store.StartTest{TargetID: free.ID, Container: "zeta", At: 100, OK: true}); err != nil {
		t.Fatal(err)
	}

	if err := s.runScheduledStartTest(context.Background()); err != nil {
		t.Fatal(err)
	}
	latest, _ := s.store.LatestStartTests()
	if _, ok := latest[needy.ID]; ok {
		t.Fatal("an entry with a stop list must not be picked")
	}
	if _, ok := latest[left.ID]; ok {
		t.Fatal("an entry that is left out must not be picked")
	}
	if latest[free.ID].Trigger != "schedule" {
		t.Fatalf("the testable entry must be picked, got %+v", latest)
	}
}

func TestStartTestBindsOnlyTheRestoredData(t *testing.T) {
	s := &Service{cfg: config.Config{HostMountRoot: "/host/user", HostSourceRoot: "/mnt"}}
	def := containerDefinition{Inspect: whoamiRecipe(), AppdataPaths: []string{"/host/user/appdata/whoami"}}
	def.Inspect.Mounts = []model.Mount{{Type: "bind", Source: "/mnt/appdata/whoami", Destination: "/data"}}
	got := s.startTestBinds(def, "/host/user/restore/bombvault-starttest-whoami-1")
	want := []string{"/mnt/restore/bombvault-starttest-whoami-1/host/user/appdata/whoami:/data:rw"}
	if !slices.Equal(got, want) {
		t.Fatalf("binds = %v, want %v", got, want)
	}
}

func TestStartTestMountsTheDataOfAMountThatIsNotInBinds(t *testing.T) {
	s := &Service{cfg: config.Config{HostMountRoot: "/host/user", HostSourceRoot: "/mnt"}}
	in := whoamiRecipe()
	in.HostConfig.Binds = nil
	in.Mounts = []model.Mount{
		{Type: "bind", Source: "/mnt/appdata/whoami", Destination: "/data"},
		{Type: "bind", Source: "/mnt/media", Destination: "/media"},
		{Type: "volume", Source: "/mnt/appdata/whoami-cache", Destination: "/cache"},
	}
	def := containerDefinition{Inspect: in, AppdataPaths: []string{"/host/user/appdata/whoami", "/host/user/appdata/whoami-cache"}}
	got := s.startTestBinds(def, "/host/user/restore/bombvault-starttest-whoami-1")
	want := []string{
		"/mnt/restore/bombvault-starttest-whoami-1/host/user/appdata/whoami:/data",
		"/mnt/restore/bombvault-starttest-whoami-1/host/user/appdata/whoami-cache:/cache",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("binds = %v, want %v", got, want)
	}
}

func TestStartTestDropsABindThatRunsThroughASymlink(t *testing.T) {
	root := filepath.ToSlash(t.TempDir())
	sandbox := root + "/restore/bombvault-starttest-whoami-1"
	outside := root + "/original"
	if err := os.MkdirAll(sandbox+"/host/user", 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside+"/whoami", 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, sandbox+"/host/user/appdata"); err != nil {
		t.Skipf("symbolic links are not available here: %v", err)
	}
	s := &Service{cfg: config.Config{HostMountRoot: "/host/user", HostSourceRoot: "/mnt"}}
	def := containerDefinition{Inspect: whoamiRecipe(), AppdataPaths: []string{"/host/user/appdata/whoami"}}
	if got := s.startTestBinds(def, sandbox); len(got) != 0 {
		t.Fatalf("binds = %v, want none through the restored link", got)
	}
}

func TestFirstTCPPortPicksTheLowestTCPPort(t *testing.T) {
	if got := firstTCPPort([]string{"8443/tcp", "53/udp", "443/tcp"}); got != "443" {
		t.Fatalf("port = %q", got)
	}
	if got := firstTCPPort([]string{"53/udp"}); got != "" {
		t.Fatalf("port = %q, want none", got)
	}
}

func TestStartTestPassesOnAHealthyCopyAndCleansUp(t *testing.T) {
	d := &startTestDocker{states: []dockercli.IsolatedState{
		{Running: true, Health: "starting"},
		{Running: true, Health: "healthy"},
	}}
	s, tg, eng := newStartTestService(t, d, whoamiRecipe())

	rec, err := s.RunStartTest(context.Background(), tg.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !rec.OK || rec.Method != "health" || rec.Trigger != "manual" {
		t.Fatalf("start test = %+v, want a pass by healthcheck", rec)
	}
	if len(eng.restored) != 1 || !strings.HasPrefix(eng.restored[0], "abcd1234->") {
		t.Fatalf("restores = %v", eng.restored)
	}
	spec := d.started[0]
	if !strings.HasPrefix(spec.Name, dockercli.StartTestPrefix) || spec.Network != d.networks[0] {
		t.Fatalf("copy %q on %q, networks %v", spec.Name, spec.Network, d.networks)
	}
	if spec.NanoCPUs == 0 || spec.MemoryBytes == 0 {
		t.Fatal("the copy must run with limits")
	}
	if len(spec.Binds) != 1 || strings.Contains(spec.Binds[0], "/mnt/appdata/whoami:") {
		t.Fatalf("binds = %v, want only the sandbox copy", spec.Binds)
	}
	if !slices.Equal(d.removedC, []string{spec.Name}) || !slices.Equal(d.removedN, []string{spec.Network}) {
		t.Fatalf("removed containers %v networks %v", d.removedC, d.removedN)
	}
	sandbox := strings.TrimPrefix(eng.restored[0], "abcd1234->")
	if _, err := os.Stat(sandbox); !os.IsNotExist(err) {
		t.Fatalf("the restored data must be gone, stat=%v", err)
	}
}

func TestStartTestRecordsACopyThatStops(t *testing.T) {
	d := &startTestDocker{states: []dockercli.IsolatedState{{Running: false, ExitCode: 3}}}
	s, tg, _ := newStartTestService(t, d, whoamiRecipe())
	rec, err := s.RunStartTest(context.Background(), tg.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rec.OK || !strings.Contains(rec.Detail, "exit code 3") {
		t.Fatalf("start test = %+v", rec)
	}
	if len(d.removedC) != 1 {
		t.Fatal("a failed copy is removed too")
	}
}

func TestStartTestNamesWhatTheCopyRanWithoutWhenItFails(t *testing.T) {
	d := &startTestDocker{states: []dockercli.IsolatedState{{Running: false, ExitCode: 1}}}
	in := whoamiRecipe()
	in.HostConfig.CapAdd = []string{"NET_ADMIN"}
	in.HostConfig.SecurityOpt = []string{"apparmor=unconfined"}
	s, tg, _ := newStartTestService(t, d, in)
	rec, err := s.RunStartTest(context.Background(), tg.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rec.OK || !strings.Contains(rec.Detail, "NET_ADMIN") || !strings.Contains(rec.Detail, "apparmor=unconfined") {
		t.Fatalf("start test = %+v, want a failure that names the privileges left out", rec)
	}
}

func TestStartTestChecksThePortWithoutAHealthcheck(t *testing.T) {
	d := &startTestDocker{states: []dockercli.IsolatedState{{Running: true, ExposedPorts: []string{"80/tcp"}}}}
	s, tg, _ := newStartTestService(t, d, whoamiRecipe())
	rec, err := s.RunStartTest(context.Background(), tg.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !rec.OK || rec.Method != "tcp" {
		t.Fatalf("start test = %+v", rec)
	}
	p := d.probers[0]
	if p.Network != d.networks[0] || p.Image != "sha256:bombvault" || p.Cmd[0] != "tcp-probe" || !strings.HasSuffix(p.Cmd[1], ":80") {
		t.Fatalf("prober = %+v", p)
	}

	d.states = []dockercli.IsolatedState{{Running: true, ExposedPorts: []string{"80/tcp"}}}
	d.proberRC = 1
	rec, _ = s.RunStartTest(context.Background(), tg.ID)
	if rec.OK || !strings.Contains(rec.Detail, "port 80") {
		t.Fatalf("start test = %+v, want a failure naming the port", rec)
	}
}

func TestStartTestRefusesAContainerThatCannotRunIsolated(t *testing.T) {
	in := whoamiRecipe()
	in.HostConfig.NetworkMode = "host"
	d := &startTestDocker{}
	s, tg, _ := newStartTestService(t, d, in)
	_, err := s.RunStartTest(context.Background(), tg.ID)
	var blocked startTestBlocked
	if !errors.As(err, &blocked) || blocked.Code != "host-network" {
		t.Fatalf("err = %v, want the host-network refusal", err)
	}
	if len(d.networks)+len(d.started) != 0 {
		t.Fatal("nothing may be created for a container that cannot be tested")
	}
}

func TestScheduledStartTestTakesTheLongestUntested(t *testing.T) {
	d := &startTestDocker{states: []dockercli.IsolatedState{{Running: true, Health: "healthy"}}}
	s, tested, _ := newStartTestService(t, d, whoamiRecipe())
	if err := s.store.AddStartTest(store.StartTest{TargetID: tested.ID, Container: "whoami", At: 100, OK: true}); err != nil {
		t.Fatal(err)
	}
	def, _ := json.Marshal(containerDefinition{Inspect: whoamiRecipe()})
	fresh, err := s.store.UpsertTarget(store.Target{ContainerName: "zeta", Definition: string(def)})
	if err != nil {
		t.Fatal(err)
	}
	recordBackup(t, s.store, fresh.ID, "ef567890")

	if err := s.runScheduledStartTest(context.Background()); err != nil {
		t.Fatal(err)
	}
	latest, _ := s.store.LatestStartTests()
	if latest[fresh.ID].Trigger != "schedule" {
		t.Fatalf("the never-tested container must go first, got %+v", latest)
	}
}

func TestCleanupRemovesOnlyStartTestLeftovers(t *testing.T) {
	d := &startTestDocker{leftoverC: []string{"bombvault-test-whoami-1"}, leftoverN: []string{"bombvault-test-net-1"}}
	s, _, _ := newStartTestService(t, d, whoamiRecipe())
	restore := filepath.Join(s.cfg.HostMountRoot, "restore")
	marked := filepath.Join(restore, "bombvault-starttest-whoami-1")
	unmarked := filepath.Join(restore, "bombvault-starttest-mine")
	for _, dir := range []string{marked, unmarked} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(marked, drillMarkerName), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// An older build's sandbox, abandoned long ago.
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(filepath.Join(marked, drillMarkerName), old, old); err != nil {
		t.Fatal(err)
	}

	s.CleanupStartTestLeftovers(context.Background())

	if !slices.Equal(d.removedC, d.leftoverC) || !slices.Equal(d.removedN, d.leftoverN) {
		t.Fatalf("removed %v %v", d.removedC, d.removedN)
	}
	if d.askedFor == "" || d.askedFor != instanceIDOf(t, s) {
		t.Fatalf("the cleanup asked for the leftovers of %q, want this instance's", d.askedFor)
	}
	if _, err := os.Stat(marked); !os.IsNotExist(err) {
		t.Fatal("a marked leftover sandbox must go")
	}
	if _, err := os.Stat(unmarked); err != nil {
		t.Fatal("a folder without the marker must stay")
	}
}

func TestStartTestClearsStaleLocksBeforeItRestores(t *testing.T) {
	d := &startTestDocker{states: []dockercli.IsolatedState{{Running: true, Health: "healthy"}}}
	s, tg, eng := newStartTestService(t, d, whoamiRecipe())
	if _, err := s.RunStartTest(context.Background(), tg.ID); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(eng.calls, []string{"Unlock", "RestoreAll"}) {
		t.Fatalf("calls = %v, want stale locks cleared before the restore", eng.calls)
	}
}

func instanceIDOf(t *testing.T, s *Service) string {
	t.Helper()
	g, err := s.store.GetGroupState()
	if err != nil || g.InstanceID == "" {
		t.Fatalf("no instance id: %v", err)
	}
	return g.InstanceID
}

// Several BombVault instances can share one Docker host, so everything a start
// test creates says which instance it belongs to.
func TestStartTestLabelsEverythingWithThisInstance(t *testing.T) {
	d := &startTestDocker{states: []dockercli.IsolatedState{{Running: true}}, proberRC: 0}
	s, tg, _ := newStartTestService(t, d, whoamiRecipe())
	if _, err := s.RunStartTest(context.Background(), tg.ID); err != nil {
		t.Fatal(err)
	}
	id := instanceIDOf(t, s)
	if len(d.netOwners) != 1 || d.netOwners[0] != id || d.started[0].Instance != id {
		t.Fatalf("network for %v, copy for %q, want %q", d.netOwners, d.started[0].Instance, id)
	}
	short := id[:8]
	if !strings.HasPrefix(d.started[0].Name, dockercli.StartTestPrefix+short+"-") || !strings.HasPrefix(d.networks[0], dockercli.StartTestPrefix+short+"-") {
		t.Fatalf("names %q and %q do not say which instance made them", d.started[0].Name, d.networks[0])
	}
	for _, p := range d.probers {
		if p.Instance != id || !strings.HasPrefix(p.Name, dockercli.StartTestPrefix+short+"-") {
			t.Fatalf("prober %+v", p)
		}
	}
}

// A sandbox from another instance that shares the restore folder stays, and
// so does one an older build left until it is clearly abandoned.
func TestCleanupLeavesSandboxesOfOtherInstancesAlone(t *testing.T) {
	d := &startTestDocker{}
	s, _, _ := newStartTestService(t, d, whoamiRecipe())
	restore := filepath.Join(s.cfg.HostMountRoot, "restore")
	settings, err := s.store.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	own, _, err := s.newDrillSandbox(settings, startTestSandboxPrefix+"-mine")
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(restore, "bombvault-starttest-theirs-1")
	fresh := filepath.Join(restore, "bombvault-starttest-older-1")
	stale := filepath.Join(restore, "bombvault-probe-older-2")
	for dir, marker := range map[string]string{
		other: "bombvault sandbox\ninstance 0123456789abcdef\n",
		fresh: "bombvault sandbox\n",
		stale: "bombvault sandbox\n",
	} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, drillMarkerName), []byte(marker), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(filepath.Join(stale, drillMarkerName), old, old); err != nil {
		t.Fatal(err)
	}

	s.CleanupStartTestLeftovers(context.Background())

	for dir, gone := range map[string]bool{own: true, other: false, fresh: false, stale: true} {
		_, err := os.Stat(dir)
		if gone != os.IsNotExist(err) {
			t.Fatalf("%s: gone=%v, want gone=%v", filepath.Base(dir), os.IsNotExist(err), gone)
		}
	}
}

func TestTheStartRemovesTheCopyAKilledRestoreCheckLeft(t *testing.T) {
	s, _, _ := newStartTestService(t, &startTestDocker{}, whoamiRecipe())
	settings, err := s.store.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	left, _, err := s.newDrillSandbox(settings, "bombvault-drill-files")
	if err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(filepath.Dir(left), "bombvault-drill-mine")
	if err := os.Mkdir(foreign, 0o700); err != nil {
		t.Fatal(err)
	}

	<-s.SweepDrillSandboxes()

	if _, err := os.Stat(left); !os.IsNotExist(err) {
		t.Fatalf("the restored copy is still there: %v", err)
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Fatalf("a folder without the marker was touched: %v", err)
	}
}
