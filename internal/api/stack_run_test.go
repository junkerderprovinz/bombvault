package api_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// stackHost keeps one log of what a run stops, reads and starts.
type stackHost struct {
	*sharingDocker
	log []string
	// noStop names the containers that refuse to stop, noStart those that
	// stay down.
	noStop, noStart string
	// hooks answers a pre-hook per container.
	hooks map[string]error
	// afterStop runs once a container is down.
	afterStop func(name string)
}

func (h *stackHost) Stop(ctx context.Context, ref string, x time.Duration) error {
	name := h.byID[ref]
	if name == h.noStop {
		return errors.New("device busy")
	}
	h.log = append(h.log, "stop "+name)
	err := h.sharingDocker.Stop(ctx, ref, x)
	if h.afterStop != nil {
		h.afterStop(name)
	}
	return err
}

func (h *stackHost) Start(ctx context.Context, ref string) error {
	name := h.byID[ref]
	h.log = append(h.log, "start "+name)
	if name == h.noStart {
		return errors.New("port is taken")
	}
	return h.sharingDocker.Start(ctx, ref)
}

func (h *stackHost) Exec(_ context.Context, ref string, cmd []string) error {
	name := h.byID[ref]
	h.log = append(h.log, cmd[len(cmd)-1]+" "+name)
	return h.hooks[name]
}

type stackEngine struct {
	*fakeResticEngine
	host *stackHost
	// fail names the container whose read fails.
	fail string
}

func (e *stackEngine) Backup(ctx context.Context, repo string, paths, tags []string, m restic.Mode, excludes ...string) (restic.Summary, error) {
	name := strings.TrimPrefix(tags[0], "container:")
	e.host.log = append(e.host.log, "read "+name)
	if name == e.fail {
		return restic.Summary{}, errors.New("disk full")
	}
	if err := ctx.Err(); err != nil {
		return restic.Summary{}, err
	}
	return e.fakeResticEngine.Backup(ctx, repo, paths, tags, m, excludes...)
}

func stackMember(project, service, image string, running bool, needs ...string) model.Inspect {
	in := sharingContainer(project+"-"+service, "", running)
	in.Config.Image = image
	in.Config.Labels = map[string]string{
		"com.docker.compose.project":    project,
		"com.docker.compose.service":    service,
		"com.docker.compose.depends_on": strings.Join(needs, ","),
	}
	return in
}

// stackHostWith is a host whose containers are backed up with their stacks kept
// together. Every container has a folder to read.
func stackHostWith(t *testing.T, containers ...model.Inspect) (*api.Service, *store.Repo, *stackHost, *stackEngine) {
	t.Helper()
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	for i, in := range containers {
		name := strings.TrimPrefix(in.Name, "/")
		if err := os.MkdirAll(filepath.Join(dir, "appdata", name), 0o750); err != nil {
			t.Fatal(err)
		}
		containers[i].Mounts = []model.Mount{{Type: "bind", Source: "/mnt/appdata/" + name, Destination: "/config"}}
	}
	d := newSharingDocker(containers...)
	for i, in := range containers {
		d.listOut[i].Stack = in.Config.Labels["com.docker.compose.project"]
	}
	host := &stackHost{sharingDocker: d, hooks: map[string]error{}}
	eng := &stackEngine{fakeResticEngine: &fakeResticEngine{}, host: host}

	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root, HostSourceRoot: "/mnt", DataRootSegments: []string{"appdata"}}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.ContainersPath = "backups/containers"
	s.RestartHealthWait = false
	s.StacksTogether = true
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	svc := api.NewService(cfg, st, host, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	for _, in := range containers {
		if _, err := st.UpsertTarget(store.Target{ContainerName: strings.TrimPrefix(in.Name, "/"), IncludeInSchedule: true}); err != nil {
			t.Fatal(err)
		}
	}
	return svc, st, host, eng
}

// backUp runs the containers and returns what each ended with.
func backUp(ctx context.Context, svc *api.Service, names ...string) (order []string, errs map[string]error) {
	errs = map[string]error{}
	svc.BackupContainers(ctx, names, func(name string, err error) {
		order = append(order, name)
		errs[name] = err
	})
	return order, errs
}

func wantLog(t *testing.T, host *stackHost, want ...string) {
	t.Helper()
	if !slices.Equal(host.log, want) {
		t.Fatalf("log = %q\nwant  %q", host.log, want)
	}
}

func immich() []model.Inspect {
	return []model.Inspect{
		stackMember("immich", "server", "immich:1", true, "db", "cache"),
		stackMember("immich", "db", "postgres:16", true),
		stackMember("immich", "cache", "redis:7", true),
	}
}

func TestAStackGoesDownAsAWholeAndComesUpInDependencyOrder(t *testing.T) {
	svc, st, host, _ := stackHostWith(t, append(immich(), sharingContainer("plex", "", true))...)
	order, errs := backUp(context.Background(), svc, "immich-server", "plex", "immich-db", "immich-cache")
	for name, err := range errs {
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	// The two dependencies stop side by side and start in the order they went down.
	slices.Sort(host.log[1:3])
	slices.Sort(host.log[6:8])
	wantLog(t, host,
		"stop immich-server", "stop immich-cache", "stop immich-db",
		"read immich-server", "read immich-db", "read immich-cache",
		"start immich-cache", "start immich-db", "start immich-server",
		"stop plex", "read plex", "start plex",
	)
	if !slices.Equal(order, []string{"immich-server", "immich-db", "immich-cache", "plex"}) {
		t.Fatalf("order = %v", order)
	}
	if run := lastBackupRun(t, st, "immich-db"); run.Status != "success" || run.Error != "" {
		t.Fatalf("run = %+v", run)
	}
	if left, err := st.ListContainersStopped(); err != nil || len(left) > 0 {
		t.Fatalf("recorded as down after the run: %v, %v", left, err)
	}
}

func TestADatabaseStopsLastAndStartsFirstWithoutDependsOn(t *testing.T) {
	svc, _, host, _ := stackHostWith(t,
		stackMember("blog", "web", "ghost:5", true),
		stackMember("blog", "sql", "mariadb:11", true),
	)
	backUp(context.Background(), svc, "blog-web", "blog-sql")
	wantLog(t, host, "stop blog-web", "stop blog-sql", "read blog-web", "read blog-sql", "start blog-sql", "start blog-web")
}

func TestStacksAreLeftAloneWithTheSwitchOff(t *testing.T) {
	svc, st, host, _ := stackHostWith(t, immich()...)
	s := mustSettings(t, st)
	s.StacksTogether = false
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	backUp(context.Background(), svc, "immich-server", "immich-db")
	wantLog(t, host, "stop immich-server", "read immich-server", "start immich-server", "stop immich-db", "read immich-db", "start immich-db")
}

func TestAStoppedMemberIsReadAndStaysStopped(t *testing.T) {
	members := immich()
	members[2].Running = false
	svc, _, host, _ := stackHostWith(t, members...)
	backUp(context.Background(), svc, "immich-server", "immich-db", "immich-cache")
	wantLog(t, host, "stop immich-server", "stop immich-db", "read immich-server", "read immich-db", "read immich-cache", "start immich-db", "start immich-server")
}

func TestARunningMemberThatIsNotBackedUpGoesDownWithItsStack(t *testing.T) {
	svc, _, host, _ := stackHostWith(t, immich()...)
	backUp(context.Background(), svc, "immich-db")
	slices.Sort(host.log[1:3])
	slices.Sort(host.log[4:6])
	wantLog(t, host, "stop immich-server", "stop immich-cache", "stop immich-db", "read immich-db", "start immich-cache", "start immich-db", "start immich-server")
}

func TestAStackWithOneRunningContainerIsBackedUpLikeAnyOther(t *testing.T) {
	members := immich()
	members[0].Running, members[2].Running = false, false
	svc, _, host, _ := stackHostWith(t, members...)
	backUp(context.Background(), svc, "immich-server", "immich-db")
	wantLog(t, host, "read immich-server", "stop immich-db", "read immich-db", "start immich-db")
}

func TestBombVaultStaysUpWhenItsOwnStackIsBackedUp(t *testing.T) {
	members := immich()
	svc, _, host, _ := stackHostWith(t, members...)
	host.selfName = "immich-server"
	backUp(context.Background(), svc, "immich-db", "immich-cache")
	if slices.Contains(host.log, "stop immich-server") || !slices.Contains(host.log, "stop immich-db") {
		t.Fatalf("log = %q", host.log)
	}
}

func TestAContainerDockerDeletesOnStopKeepsRunning(t *testing.T) {
	members := append(immich(), stackMember("immich", "job", "immich:1", true))
	members[3].HostConfig.AutoRemove = true
	svc, _, host, _ := stackHostWith(t, members...)
	backUp(context.Background(), svc, "immich-server", "immich-db")
	if !host.running["immich-job"] || slices.Contains(host.log, "stop immich-job") {
		t.Fatalf("log = %q", host.log)
	}
}

func TestAMemberThatFailsLeavesTheOthersTheirBackup(t *testing.T) {
	svc, st, host, eng := stackHostWith(t, immich()...)
	eng.fail = "immich-server"
	_, errs := backUp(context.Background(), svc, "immich-server", "immich-db", "immich-cache")
	if errs["immich-server"] == nil || errs["immich-db"] != nil || errs["immich-cache"] != nil {
		t.Fatalf("errs = %v", errs)
	}
	for name, up := range host.running {
		if !up {
			t.Fatalf("%s stayed down", name)
		}
	}
	if run := lastBackupRun(t, st, "immich-server"); run.Status != "failed" || !strings.Contains(run.Error, "disk full") {
		t.Fatalf("run = %+v", run)
	}
}

func TestAMemberThatDoesNotStopIsNotRead(t *testing.T) {
	svc, _, host, _ := stackHostWith(t, immich()...)
	host.noStop = "immich-db"
	_, errs := backUp(context.Background(), svc, "immich-server", "immich-db", "immich-cache")
	if errs["immich-db"] == nil || errs["immich-server"] != nil {
		t.Fatalf("errs = %v", errs)
	}
	if slices.Contains(host.log, "read immich-db") {
		t.Fatalf("a running database was read: %q", host.log)
	}
	if !host.running["immich-server"] || !host.running["immich-cache"] {
		t.Fatalf("running = %v", host.running)
	}
}

func TestAPanicInOneMemberStillBringsTheStackUp(t *testing.T) {
	svc, _, host, eng := stackHostWith(t, immich()...)
	eng.backupPanicTag = "container:immich-db"
	_, errs := backUp(context.Background(), svc, "immich-server", "immich-db", "immich-cache")
	if errs["immich-db"] == nil || errs["immich-cache"] != nil {
		t.Fatalf("errs = %v", errs)
	}
	for name, up := range host.running {
		if !up {
			t.Fatalf("%s stayed down", name)
		}
	}
}

func TestAContainerOfTheStackThatStaysDownIsNamedOnce(t *testing.T) {
	svc, st, host, _ := stackHostWith(t, immich()...)
	host.noStart = "immich-cache"
	backUp(context.Background(), svc, "immich-server", "immich-db")
	first, second := lastBackupRun(t, st, "immich-server"), lastBackupRun(t, st, "immich-db")
	if want := store.NoteContainersNotBack + ": immich-cache"; first.Error != want {
		t.Fatalf("note = %q, want %q", first.Error, want)
	}
	if second.Error != "" {
		t.Fatalf("the second member names it again: %q", second.Error)
	}
}

func TestABusyMemberMakesItsWholeStackWait(t *testing.T) {
	svc, st, host, _ := stackHostWith(t, immich()...)
	for _, name := range []string{"immich-server", "immich-db"} {
		if err := svc.SetContainerHooks(context.Background(), name, "pre", "post"); err != nil {
			t.Fatal(err)
		}
	}
	host.hooks["immich-db"] = &dockercli.ExitError{Code: 75, Reason: "a dump runs"}
	_, errs := backUp(scheduled(), svc, "immich-server", "immich-db", "immich-cache")
	for name, err := range errs {
		if _, deferred := backup.IsDeferred(err); !deferred {
			t.Fatalf("%s: %v, want a deferral", name, err)
		}
	}
	// The hook of the member that was ready is undone.
	wantLog(t, host, "pre immich-server", "pre immich-db", "post immich-server")
	run := lastBackupRun(t, st, "immich-cache")
	if run.Status != "deferred" || run.RetryAt == nil || !strings.HasPrefix(run.Error, "immich-db: ") {
		t.Fatalf("run = %+v", run)
	}
	leaders := map[string]string{}
	for _, d := range svc.DeferredBackups() {
		leaders[d.Name] = d.Leader
	}
	if leaders["immich-db"] != "" || leaders["immich-server"] != "immich-db" || leaders["immich-cache"] != "immich-db" {
		t.Fatalf("leaders = %v", leaders)
	}
}

func TestCancellingOneMemberKeepsTheOthersGoing(t *testing.T) {
	svc, _, host, _ := stackHostWith(t, immich()...)
	host.afterStop = func(name string) {
		if name == "immich-server" {
			svc.CancelBackupRun("container:immich-db", "")
		}
	}
	_, errs := backUp(context.Background(), svc, "immich-server", "immich-db", "immich-cache")
	if !api.IsBackupCancelled(errs["immich-db"]) || errs["immich-server"] != nil || errs["immich-cache"] != nil {
		t.Fatalf("errs = %v", errs)
	}
	if !host.running["immich-db"] || slices.Contains(host.log, "read immich-db") {
		t.Fatalf("log = %q", host.log)
	}
}
