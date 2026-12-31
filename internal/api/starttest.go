package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/compose"
	"github.com/junkerderprovinz/bombvault/internal/dbdump"
	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/notify"
	"github.com/junkerderprovinz/bombvault/internal/paths"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// The limits of each copy a start test runs. They are fixed, so a copy can
// never take more of the host than this.
const (
	startTestCPUs   = 1_000_000_000
	startTestMemory = 2 << 30
	startTestPids   = 512
)

// How long a start test waits for its copy: a healthcheck gets five minutes
// (start periods can be long), the port check two, and a container with
// neither has to stay up for twenty seconds.
const (
	startTestHealthWait = 5 * time.Minute
	startTestPortWait   = 2 * time.Minute
	startTestCleanup    = 2 * time.Minute
)

// startTestSettle and startTestPoll are variables so a test does not wait
// out the real ones.
var (
	startTestSettle = 20 * time.Second
	startTestPoll   = 2 * time.Second
)

// startTestSandboxPrefix names the folder a start test restores into.
const startTestSandboxPrefix = "bombvault-starttest"

// errStartTestNoDocker is the answer where BombVault's Docker client cannot
// create networks and containers of its own.
var errStartTestNoDocker = errors.New("start tests need BombVault's own Docker access, which this setup does not have")

// startTestBlocked is why a container cannot run in isolation. Code is what
// the web interface translates.
type startTestBlocked struct{ Code string }

func (e startTestBlocked) Error() string {
	return "this container cannot be started in isolation (" + e.Code + ")"
}

// startTestBlocker returns why a container cannot run in an isolated copy, or
// "" when it can. The copy would need the host itself or another container's
// namespace, or the owner left it out, so it is listed as not testable instead
// of being tried.
func startTestBlocker(tg store.Target, in model.Inspect) string {
	hc := in.HostConfig
	switch {
	case tg.StartTestOff:
		return "left-out"
	case hc.NetworkMode == "host":
		return "host-network"
	case hc.Privileged:
		return "privileged"
	case len(hc.Devices) > 0:
		return "devices"
	case hc.PidMode == "host" || hc.IpcMode == "host" || hc.UsernsMode == "host":
		return "host-namespace"
	case strings.HasPrefix(hc.NetworkMode, "container:"),
		strings.HasPrefix(hc.PidMode, "container:"),
		strings.HasPrefix(hc.IpcMode, "container:"):
		return "depends-on"
	}
	return ""
}

// startTestCopy is one container a start test restores and runs: the app or
// a companion it needs, reachable in the test network under its aliases.
type startTestCopy struct {
	target     store.Target
	def        containerDefinition
	snapshotID string
	aliases    []string
}

// startTestNeed is another container an app needs running beside it, and the
// names besides its own that the app reaches it by.
type startTestNeed struct {
	name    string
	aliases []string
}

// startTestNeeds lists the containers an app needs beside it: its legacy
// links, its Compose dependencies, its stop list and the ones its owner chose.
// A Compose service is looked up among targets by project and service label.
func startTestNeeds(tg store.Target, in model.Inspect, targets []store.Target) []startTestNeed {
	var out []startTestNeed
	add := func(name, alias string) {
		if name == "" || name == tg.ContainerName {
			return
		}
		i := slices.IndexFunc(out, func(n startTestNeed) bool { return n.name == name })
		if i < 0 {
			out = append(out, startTestNeed{name: name})
			i = len(out) - 1
		}
		if alias != "" && alias != name && !slices.Contains(out[i].aliases, alias) {
			out[i].aliases = append(out[i].aliases, alias)
		}
	}
	for _, l := range in.HostConfig.Links {
		target, alias, _ := strings.Cut(l, ":")
		add(strings.TrimPrefix(target, "/"), path.Base(alias))
	}
	if services := compose.ParseDependsOn(in.Config.Labels); len(services) > 0 {
		project := compose.Project(in.Config.Labels)
		for _, svc := range services {
			add(composeContainer(targets, project, svc), svc)
		}
	}
	for _, name := range tg.StopContainers {
		add(name, "")
	}
	for _, name := range tg.StartWith {
		add(name, "")
	}
	return out
}

// composeContainer is the entry of a Compose service, or the service name
// itself when no entry carries its labels.
func composeContainer(targets []store.Target, project, service string) string {
	for _, t := range targets {
		var def containerDefinition
		if json.Unmarshal([]byte(t.Definition), &def) != nil {
			continue
		}
		labels := def.Inspect.Config.Labels
		if compose.Project(labels) == project && compose.Service(labels) == service {
			return t.ContainerName
		}
	}
	return service
}

// startTestScope is what planning a start test looks up: every entry and
// which of them have a backup.
type startTestScope struct {
	targets []store.Target
	backups map[string]store.BackupStamp
}

func loadStartTestScope(st *store.Repo) (startTestScope, error) {
	targets, err := st.ListTargets()
	if err != nil {
		return startTestScope{}, err
	}
	backups, err := st.LatestBackupsByTarget()
	if err != nil {
		return startTestScope{}, err
	}
	return startTestScope{targets: targets, backups: backups}, nil
}

// plan reads the recipes of a container and of the companions it needs, the
// companions in the order they start, and why it cannot be tested when it
// cannot.
func (sc startTestScope) plan(tg store.Target) (startTestCopy, []startTestCopy, string) {
	app, ok := readStartTestCopy(tg)
	if tg.StartTestOff {
		return app, nil, "left-out"
	}
	if !ok {
		return app, nil, "no-definition"
	}
	if blocked := startTestBlocker(tg, app.def.Inspect); blocked != "" {
		return app, nil, blocked
	}
	var companions []startTestCopy
	for _, need := range startTestNeeds(tg, app.def.Inspect, sc.targets) {
		i := slices.IndexFunc(sc.targets, func(t store.Target) bool { return t.ContainerName == need.name })
		if i < 0 || sc.backups[sc.targets[i].ID].LastSuccessAt == 0 {
			return app, nil, "companion-no-backup"
		}
		c, ok := readStartTestCopy(sc.targets[i])
		if !ok {
			return app, nil, "companion-no-backup"
		}
		for _, a := range need.aliases {
			if !slices.Contains(c.aliases, a) {
				c.aliases = append(c.aliases, a)
			}
		}
		companions = append(companions, c)
	}
	return app, inStartOrder(companions), ""
}

// readStartTestCopy reads the recipe a restore would create a container from.
// The copy answers to the container's name and to the aliases it had on its
// own network, where Compose puts the service name.
func readStartTestCopy(tg store.Target) (startTestCopy, bool) {
	c := startTestCopy{target: tg, aliases: []string{tg.ContainerName}}
	if tg.Definition == "" || json.Unmarshal([]byte(tg.Definition), &c.def) != nil || c.def.Inspect.Config.Image == "" {
		return c, false
	}
	for _, a := range c.def.Inspect.Network.Aliases {
		if a != "" && !slices.Contains(c.aliases, a) {
			c.aliases = append(c.aliases, a)
		}
	}
	return c, true
}

// inStartOrder puts companions that depend on each other in Compose's start
// order and leaves the rest as they came.
func inStartOrder(copies []startTestCopy) []startTestCopy {
	services := make([]string, len(copies))
	deps := make([][]string, len(copies))
	for i, c := range copies {
		services[i] = compose.Service(c.def.Inspect.Config.Labels)
		deps[i] = compose.ParseDependsOn(c.def.Inspect.Config.Labels)
	}
	out := make([]startTestCopy, 0, len(copies))
	for _, i := range compose.StartOrder(services, deps) {
		out = append(out, copies[i])
	}
	return out
}

// startTestPlan is plan plus the one thing only this host can lack: the
// copies' data is bound into the test containers by its host path, which a
// folder in BombVault's own storage does not have. Without the Host Data bind
// the test would start on empty data and could pass wrongly.
func (s *Service) startTestPlan(sc startTestScope, tg store.Target) (startTestCopy, []startTestCopy, string) {
	app, companions, blocked := sc.plan(tg)
	if blocked == "" && s.withoutHostData() {
		blocked = "no-host-data"
	}
	return app, companions, blocked
}

// RunStartTest runs a start test of one container now. The result is on the
// screen of whoever asked, so it sends nothing.
func (s *Service) RunStartTest(ctx context.Context, targetID string) (store.StartTest, error) {
	tg, err := s.store.GetTargetByID(targetID)
	if err != nil {
		return store.StartTest{}, fmt.Errorf("no container with id %q", targetID)
	}
	return s.startTest(context.WithoutCancel(ctx), tg, "manual")
}

// runScheduledStartTest tests the container whose last start test is oldest,
// never-tested ones first, and notifies when it fails.
func (s *Service) runScheduledStartTest(ctx context.Context) error {
	sc, err := loadStartTestScope(s.store)
	if err != nil {
		return err
	}
	targets := sc.targets
	latest, err := s.store.LatestStartTests()
	if err != nil {
		return err
	}
	self := s.selfContainerName(ctx)
	var pick *store.Target
	for i := range targets {
		tg := targets[i]
		if tg.ContainerName == self {
			continue
		}
		if _, _, blocked := s.startTestPlan(sc, tg); blocked != "" {
			continue
		}
		run, rErr := s.store.LastSuccessfulBackup(tg.ID)
		if rErr != nil || run == nil {
			continue
		}
		if pick == nil || latest[tg.ID].At < latest[pick.ID].At ||
			(latest[tg.ID].At == latest[pick.ID].At && tg.ContainerName < pick.ContainerName) {
			pick = &targets[i]
		}
	}
	if pick == nil {
		return nil
	}
	rec, err := s.startTest(ctx, *pick, "schedule")
	if err == nil && !rec.OK {
		s.notifyStartTestFailure(ctx, rec)
	}
	return err
}

// startTest restores a container's newest backup into an isolated copy,
// starts it, checks it and removes everything again. An error means the test
// could not run at all; a copy that did not come up is a recorded failure.
func (s *Service) startTest(ctx context.Context, tg store.Target, trigger string) (store.StartTest, error) {
	host, ok := s.docker.(dockercli.StartTestHost)
	if !ok {
		return store.StartTest{}, errStartTestNoDocker
	}
	sc, err := loadStartTestScope(s.store)
	if err != nil {
		return store.StartTest{}, err
	}
	app, companions, blocked := s.startTestPlan(sc, tg)
	if blocked != "" {
		return store.StartTest{}, startTestBlocked{Code: blocked}
	}
	run, err := s.store.LastSuccessfulBackup(tg.ID)
	if err != nil {
		return store.StartTest{}, err
	}
	if run == nil {
		return store.StartTest{}, errors.New("this container has no backup yet")
	}
	app.snapshotID = run.SnapshotID
	for i := range companions {
		run, err := s.store.LastSuccessfulBackup(companions[i].target.ID)
		if err != nil {
			return store.StartTest{}, err
		}
		if run == nil {
			return store.StartTest{}, startTestBlocked{Code: "companion-no-backup"}
		}
		companions[i].snapshotID = run.SnapshotID
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return store.StartTest{}, fmt.Errorf("read settings: %w", err)
	}

	key := "starttest:" + tg.ContainerName
	_, progStarted := s.progBegin(ctx, key, "maintenance")
	started := time.Now()
	method, dumpID, testErr := s.runStartTestCopies(ctx, host, settings, app, companions, trigger)
	s.progEnd(key, "maintenance", testErr == nil, progStarted)
	if errors.Is(testErr, errDomainBusy) {
		return store.StartTest{}, testErr
	}
	var setupErr startTestSetupError
	if errors.As(testErr, &setupErr) {
		return store.StartTest{}, setupErr.err
	}

	if testErr != nil && s.stopping() {
		return store.StartTest{}, testErr
	}

	rec := store.StartTest{
		TargetID: tg.ID, Container: tg.ContainerName, At: time.Now().Unix(),
		OK: testErr == nil, Method: method, DurationMS: time.Since(started).Milliseconds(), Trigger: trigger,
		DumpID: dumpID,
	}
	if testErr != nil {
		rec.Detail = truncateDetail(scrubError(testErr))
	}
	if err := s.store.AddStartTest(rec); err != nil {
		return rec, fmt.Errorf("record start test: %w", err)
	}
	return rec, nil
}

// startTestSetupError is a failure before the copy existed, such as a busy
// domain or a restore folder that cannot be written. It says nothing about the
// container, so it is reported instead of recorded.
type startTestSetupError struct{ err error }

func (e startTestSetupError) Error() string { return e.err.Error() }

// runStartTestCopies runs one start test and returns how the app was judged and
// which database dump was loaded after it. Everything it creates is removed
// before it returns.
func (s *Service) runStartTestCopies(ctx context.Context, host dockercli.StartTestHost, settings store.Settings, app startTestCopy, companions []startTestCopy, trigger string) (method, dumpID string, err error) {
	copies := append([]startTestCopy{app}, companions...)
	sandboxes := make([]string, len(copies))
	for i, c := range copies {
		sandbox, cleanupSandbox, err := s.newDrillSandbox(settings, startTestSandboxPrefix+"-"+sanitizeName(c.target.ContainerName))
		if err != nil {
			return "", "", startTestSetupError{err}
		}
		defer cleanupSandbox()
		sandboxes[i] = sandbox
	}
	var dump *startTestDump
	stageDump := func() error { return nil }
	if engine := s.dumpEngineOf(app.target.ID); engine != dbdump.EngineNone {
		sandbox, cleanupSandbox, err := s.newDrillSandbox(settings, startTestSandboxPrefix+"-dump-"+sanitizeName(app.target.ContainerName))
		if err != nil {
			return "", "", startTestSetupError{err}
		}
		defer cleanupSandbox()
		stageDump = func() (err error) {
			dump, err = s.stageStartTestDump(ctx, settings, app, engine, sandbox)
			return err
		}
	}
	if err := s.restoreForStartTest(ctx, settings, copies, sandboxes, trigger, stageDump); err != nil {
		return "", "", err
	}

	instance := s.instanceID()
	if instance == "" {
		return "", "", startTestSetupError{errors.New("this instance has no id to mark its test copy with")}
	}
	suffix := randomSuffix()
	prefix := startTestNamePrefix(instance)
	specs := make([]dockercli.IsolatedSpec, len(copies))
	for i, c := range copies {
		specs[i] = dockercli.IsolatedSpec{
			Name:        prefix + truncateName(sanitizeName(c.target.ContainerName), 40) + "-" + suffix,
			Network:     prefix + "net-" + suffix,
			From:        c.def.Inspect,
			Binds:       s.startTestBinds(c.def, sandboxes[i]),
			NanoCPUs:    startTestCPUs,
			MemoryBytes: startTestMemory,
			PidsLimit:   startTestPids,
			Labels:      map[string]string{dockercli.StartTestLabel + ".of": app.target.ContainerName},
			Aliases:     c.aliases,
			Instance:    instance,
		}
	}
	method, err = s.judgeStartTestCopies(ctx, host, specs, copies, prefix+"probe-"+suffix, func(container string) {
		if dump != nil && dump.readErr == nil && !s.askRunningCopy(ctx, container, dump) {
			log.Printf("api: start test %q: the database in the copy did not say how to load a dump, so none was loaded", app.target.ContainerName) //nolint:gosec // G706: %q-quoted
			dump = nil
		}
	})
	if err != nil || dump == nil {
		return method, "", err
	}
	spec := specs[0]
	spec.Name = prefix + "dump-" + suffix
	if err := s.loadStartTestDump(ctx, host, spec, app.def, sandboxes[0], dump); err != nil {
		return method, dump.snap.view.ID, fmt.Errorf("its newest database dump did not load: %w", err)
	}
	return method, dump.snap.view.ID, nil
}

// judgeStartTestCopies starts the companions, each running before the next,
// and then the app in specs[0], and returns how the app was judged. whileUp
// runs once the app passed, before the copies are removed. The removal has a
// context of its own so a cancelled test still cleans up.
func (s *Service) judgeStartTestCopies(ctx context.Context, host dockercli.StartTestHost, specs []dockercli.IsolatedSpec, copies []startTestCopy, proberName string, whileUp func(container string)) (string, error) {
	app := copies[0]
	netName, instance := specs[0].Network, specs[0].Instance
	defer func() {
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), startTestCleanup)
		defer cancel()
		for _, spec := range specs {
			if err := host.RemoveTestContainer(cctx, spec.Name); err != nil {
				log.Printf("api: start test %q: remove copy %s: %v", app.target.ContainerName, spec.Name, err) //nolint:gosec // G706: %q-quoted
			}
		}
		if err := host.RemoveTestNetwork(cctx, netName); err != nil {
			log.Printf("api: start test %q: remove network: %v", app.target.ContainerName, err) //nolint:gosec // G706: %q-quoted
		}
	}()

	if err := host.CreateTestNetwork(ctx, netName, instance); err != nil {
		return "", startTestSetupError{err}
	}
	for i := 1; i < len(copies); i++ {
		c := copies[i]
		err := host.StartIsolated(ctx, specs[i])
		if err == nil {
			err = awaitCompanion(ctx, host, specs[i].Name)
		}
		if err != nil {
			return "", withoutPrivileges(fmt.Errorf("its companion %s did not come up: %w", c.target.ContainerName, err), c.def.Inspect)
		}
	}
	if err := host.StartIsolated(ctx, specs[0]); err != nil {
		return "", withoutPrivileges(fmt.Errorf("the copy did not start: %w", err), app.def.Inspect)
	}
	method, err := s.judgeStartTest(ctx, host, specs[0].Name, netName, proberName, instance)
	if err != nil {
		return method, withoutPrivileges(err, app.def.Inspect)
	}
	whileUp(specs[0].Name)
	return method, nil
}

// awaitCompanion waits until a companion runs, and is healthy when it has a
// healthcheck, so the app does not start against a database still on its way
// up.
func awaitCompanion(ctx context.Context, host dockercli.StartTestHost, name string) error {
	deadline := time.Now().Add(startTestHealthWait)
	for {
		st, err := host.IsolatedState(ctx, name)
		if err != nil {
			return err
		}
		switch {
		case !st.Running:
			return exitReason(st)
		case st.Health == "" || st.Health == "healthy":
			return nil
		case st.Health == "unhealthy":
			return errors.New("its healthcheck reported unhealthy")
		case time.Now().After(deadline):
			return fmt.Errorf("its healthcheck did not report healthy within %s", startTestHealthWait)
		}
		if err := sleepCtx(ctx, startTestPoll); err != nil {
			return err
		}
	}
}

// withoutPrivileges adds to a failed start test what the copy ran without,
// since an app that needs an added capability fails for that reason alone.
func withoutPrivileges(err error, in model.Inspect) error {
	granted := dockercli.GrantedPrivileges(in)
	if err == nil || len(granted) == 0 {
		return err
	}
	return fmt.Errorf("%w; the copy ran without what the original is granted: %s", err, strings.Join(granted, "; "))
}

// restoreForStartTest restores each copy's backup into its sandbox and stages
// the database dump under the domain lock, which is released again before the
// copies start.
func (s *Service) restoreForStartTest(ctx context.Context, settings store.Settings, copies []startTestCopy, sandboxes []string, trigger string, stageDump func() error) error {
	var unlock func()
	if trigger == "schedule" {
		u, ok := s.waitLockDomainFor("containers", "verify")
		if !ok {
			return errDomainBusy
		}
		unlock = u
	} else {
		u, ok := s.tryLockDomainFor("containers", "verify")
		if !ok {
			return s.busyErr("containers", errDomainBusy)
		}
		unlock = u
	}
	defer unlock()

	for i, c := range copies {
		if c.snapshotID == "" {
			continue
		}
		// A backup that ran while this waited may have aged the one picked
		// before, so the newest is read again under the lock.
		run, err := s.store.LastSuccessfulBackup(c.target.ID)
		if err != nil {
			return err
		}
		if run != nil {
			c.snapshotID = run.SnapshotID
		}
		if err := s.restoreStartTestCopy(ctx, settings, c, sandboxes[i]); err != nil {
			return err
		}
	}
	return stageDump()
}

func (s *Service) restoreStartTestCopy(ctx context.Context, settings store.Settings, c startTestCopy, sandbox string) error {
	repo, err := s.containerRepoPath(settings, c.target)
	if err != nil {
		return startTestSetupError{err}
	}
	mode := s.primaryModeFor(settings, "containers", repo)
	if !restic.IsRemoteRepo(repo) {
		s.unlockStale(ctx, repo, mode)
	}
	rctx, cancel := context.WithTimeout(ctx, restoreTimeout)
	defer cancel()
	if free, fErr := s.diskFreeFn()(sandbox); fErr == nil {
		if want, sErr := s.restoreOverflow(rctx, repo, []string{c.snapshotID}, mode, free); sErr == nil && want > 0 {
			return startTestSetupError{fmt.Errorf("not enough free space in the restore folder: the backup of %s needs %d bytes, %d are free", c.target.ContainerName, want, free)}
		}
	}
	restore := func() error { return s.engine.RestoreAll(rctx, repo, c.snapshotID, sandbox, mode) }
	if err := s.retryAfterUnlock(rctx, repo, mode, restore); err != nil && !errors.Is(err, restic.ErrRestoreMetadataOnly) {
		return fmt.Errorf("restore the backup of %s: %w", c.target.ContainerName, err)
	}
	return nil
}

// startTestBinds points the container's mounts at the restored copy of the
// data. A mount outside the backed-up folders is dropped rather than mounted,
// so the copy never sees the original's files. The mounts the container ran
// with are read next to the recipe's binds: a recipe captured by an older
// build holds a --mount bind only there, and a named volume has its host
// folder only there. Mounts at the without paths are left out.
func (s *Service) startTestBinds(def containerDefinition, sandbox string, without ...string) []string {
	var out []string
	mounted := map[string]bool{}
	add := func(src, dst, rest string) {
		mounted[path.Clean(dst)] = true
		if slices.Contains(without, path.Clean(dst)) {
			return
		}
		cp, reachable := s.toContainerPath(src)
		if !reachable || !slices.ContainsFunc(def.AppdataPaths, func(p string) bool { return cp == p || strings.HasPrefix(cp, p+"/") }) {
			return
		}
		copied := path.Join(sandbox, cp)
		if throughSymlink(sandbox, copied) {
			log.Printf("api: start test: leaving out the bind %s, a symbolic link in the restored data leads it elsewhere", cp) //nolint:gosec // G706: a path of the recipe
			return
		}
		out = append(out, s.toHostPath(copied)+":"+rest)
	}
	for _, b := range def.Inspect.HostConfig.VolumeBinds() {
		src, rest, ok := strings.Cut(b, ":")
		if !ok || !strings.HasPrefix(src, "/") {
			continue
		}
		dst, _, _ := strings.Cut(rest, ":")
		add(src, dst, rest)
	}
	for _, m := range def.Inspect.Mounts {
		if (m.Type != "bind" && m.Type != "volume") || !strings.HasPrefix(m.Source, "/") || mounted[path.Clean(m.Destination)] {
			continue
		}
		add(m.Source, m.Destination, m.Destination)
	}
	return out
}

// throughSymlink reports whether a part of p below sandbox is a symbolic
// link. Docker resolves a bind source on the host, so a link the backup
// brought along could point the copy at the original's files. Docker creates
// a part that does not exist yet as a plain folder.
func throughSymlink(sandbox, p string) bool {
	cur := sandbox
	for _, part := range strings.Split(strings.TrimPrefix(p, sandbox+"/"), "/") {
		cur = path.Join(cur, part)
		fi, err := os.Lstat(cur)
		if err != nil {
			return false
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return true
		}
	}
	return false
}

// judgeStartTest waits for the copy to prove itself: healthy by its own
// healthcheck, else answering on its first exposed TCP port, else still
// running after a while. It returns the method it used.
func (s *Service) judgeStartTest(ctx context.Context, host dockercli.StartTestHost, name, netName, proberName, instance string) (string, error) {
	deadline := time.Now().Add(startTestHealthWait)
	var st dockercli.IsolatedState
	for {
		var err error
		st, err = host.IsolatedState(ctx, name)
		if err != nil {
			return "", err
		}
		if !st.Running {
			return methodFor(st), exitReason(st)
		}
		switch st.Health {
		case "":
		case "healthy":
			return "health", nil
		case "unhealthy":
			return "health", errors.New("its healthcheck reported unhealthy")
		default:
			if time.Now().After(deadline) {
				return "health", fmt.Errorf("its healthcheck did not report healthy within %s", startTestHealthWait)
			}
			if err := sleepCtx(ctx, startTestPoll); err != nil {
				return "health", err
			}
			continue
		}
		break
	}

	if port := firstTCPPort(st.ExposedPorts); port != "" {
		if image := s.proberImage(ctx); image != "" {
			code, err := host.RunProber(ctx, dockercli.ProberSpec{
				Name:       proberName,
				Image:      image,
				Network:    netName,
				Entrypoint: []string{imageBinaryPath},
				Cmd:        []string{"tcp-probe", name + ":" + port, strconv.Itoa(int(startTestPortWait.Seconds()))},
				Timeout:    startTestPortWait + 30*time.Second,
				Instance:   instance,
			})
			if err != nil {
				return "tcp", err
			}
			if code != 0 {
				if st, sErr := host.IsolatedState(ctx, name); sErr == nil && !st.Running {
					return "tcp", exitReason(st)
				}
				return "tcp", fmt.Errorf("nothing answered on port %s within %s", port, startTestPortWait)
			}
			return "tcp", nil
		}
	}

	if err := sleepCtx(ctx, startTestSettle); err != nil {
		return "running", err
	}
	st, err := host.IsolatedState(ctx, name)
	if err != nil {
		return "running", err
	}
	if !st.Running {
		return "running", exitReason(st)
	}
	return "running", nil
}

func methodFor(st dockercli.IsolatedState) string {
	if st.Health != "" {
		return "health"
	}
	return "running"
}

func exitReason(st dockercli.IsolatedState) error {
	if st.OOMKilled {
		return fmt.Errorf("it ran out of memory (the limit is %d MB)", startTestMemory>>20)
	}
	return fmt.Errorf("it stopped with exit code %d", st.ExitCode)
}

// firstTCPPort is the lowest exposed TCP port, as a number.
func firstTCPPort(exposed []string) string {
	best := 0
	for _, p := range exposed {
		num, proto, _ := strings.Cut(p, "/")
		if proto != "" && proto != "tcp" {
			continue
		}
		n, err := strconv.Atoi(num)
		if err != nil || n <= 0 {
			continue
		}
		if best == 0 || n < best {
			best = n
		}
	}
	if best == 0 {
		return ""
	}
	return strconv.Itoa(best)
}

// proberImage is the image BombVault itself runs from, which carries the
// tcp-probe command. Empty when BombVault does not run in a container.
func (s *Service) proberImage(ctx context.Context) string {
	self := s.selfContainerName(ctx)
	if self == "" {
		return ""
	}
	in, err := s.docker.Inspect(ctx, self)
	if err != nil {
		return ""
	}
	return in.Image
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func randomSuffix() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// sanitizeName keeps what Docker accepts in a name.
func sanitizeName(name string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '.', r == '-':
			return r
		}
		return '-'
	}, name)
}

func truncateName(name string, n int) string {
	if len(name) > n {
		return name[:n]
	}
	return name
}

// CleanupStartTestLeftovers removes what start tests left behind when
// BombVault stopped in the middle of one: the copies and networks by label and
// name, the restored data by its marker.
func (s *Service) CleanupStartTestLeftovers(ctx context.Context) {
	if host, ok := s.docker.(dockercli.StartTestHost); ok {
		containers, networks, err := host.StartTestLeftovers(ctx, s.instanceID())
		if err != nil {
			log.Printf("api: start test leftovers: %v", err)
		}
		for _, name := range containers {
			if err := host.RemoveTestContainer(ctx, name); err != nil {
				log.Printf("api: start test leftovers: %v", err)
			}
		}
		for _, name := range networks {
			if err := host.RemoveTestNetwork(ctx, name); err != nil {
				log.Printf("api: start test leftovers: %v", err)
			}
		}
		if n := len(containers) + len(networks); n > 0 {
			log.Printf("api: removed %d leftovers of an interrupted start test", n)
		}
	}
	for _, dir := range s.leftSandboxes(startTestSandboxPrefix+"-", sqliteSandboxPrefix+"-", "bombvault-probe-") {
		if err := cleanupDrillSandbox(dir); err != nil {
			log.Printf("api: start test leftovers: %v", err)
		}
	}
}

// leftSandboxes lists the sandboxes under the restore folder an earlier
// process left there, among those whose name starts with one of prefixes.
func (s *Service) leftSandboxes(prefixes ...string) []string {
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil
	}
	dir, err := paths.Resolve(s.cfg.HostMountRoot, settings.RestoreFolder)
	if err != nil {
		return nil
	}
	entries, err := os.ReadDir(dir) //nolint:gosec // G703: dir is resolved strictly under the host mount root by paths.Resolve
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		sandbox := filepath.Join(dir, e.Name())
		ours := slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(e.Name(), p) })
		if e.IsDir() && ours && s.sandboxLeftBehind(sandbox) {
			out = append(out, sandbox)
		}
	}
	return out
}

// instanceID is this instance's stored id, "" when it cannot be read. It stays
// the same across restarts, unlike the hostname, which is bombvault in every
// install.
func (s *Service) instanceID() string {
	g, err := s.store.GetGroupState()
	if err != nil {
		return ""
	}
	return g.InstanceID
}

// startTestNamePrefix starts the names of what a start test of instance
// creates, so a person looking at the Docker host can tell whose it is.
func startTestNamePrefix(instance string) string {
	return dockercli.StartTestPrefix + truncateName(instance, 8) + "-"
}

// sandboxMarker is the marker file's content, naming the instance that made
// the sandbox.
func sandboxMarker(instance string) []byte {
	if instance == "" {
		return []byte("bombvault sandbox\n")
	}
	return []byte("bombvault sandbox\ninstance " + instance + "\n")
}

// legacySandboxAge is how long a sandbox whose marker names no instance is
// left alone. Such a sandbox may belong to an older build of another instance
// sharing the restore folder, whose start test restores a whole container
// before it runs.
const legacySandboxAge = 24 * time.Hour

// sandboxLeftBehind reports whether a marked sandbox is this instance's, or an
// unnamed one old enough that no test can still be using it.
func (s *Service) sandboxLeftBehind(sandbox string) bool {
	marker := filepath.Join(sandbox, drillMarkerName)
	raw, err := os.ReadFile(marker) //nolint:gosec // G304: the sandbox lies under the resolved restore folder
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if owner, ok := strings.CutPrefix(line, "instance "); ok {
			return owner != "" && owner == s.instanceID()
		}
	}
	fi, err := os.Stat(marker) //nolint:gosec // G703: as above
	return err == nil && time.Since(fi.ModTime()) > legacySandboxAge
}

// notifyStartTestFailure reports a failed scheduled start test.
func (s *Service) notifyStartTestFailure(ctx context.Context, rec store.StartTest) {
	c, err := s.NotifyConfig()
	if err != nil || !c.Active() {
		return
	}
	notify.Send(ctx, c, "containers", notify.Event{Title: "BombVault: start test failed", Message: startTestFailureText(rec)})
}

func startTestFailureText(rec store.StartTest) string {
	if rec.DumpID != "" {
		return fmt.Sprintf("The start test of %s failed: %s.", rec.Container, rec.Detail)
	}
	return fmt.Sprintf("The start test of %s failed: a copy restored from its backup did not come up (%s).", rec.Container, rec.Detail)
}

// SweepDrillSandboxes removes the restored copies a restore check left behind
// when BombVault was killed in it. The copies are listed before it returns, so
// a check that starts later keeps its own, and the channel closes once they
// are gone, which takes a while for many files.
func (s *Service) SweepDrillSandboxes() <-chan struct{} {
	done := make(chan struct{})
	left := s.leftSandboxes("bombvault-drill-")
	go func() {
		defer close(done)
		for _, dir := range left {
			if err := cleanupDrillSandbox(dir); err != nil {
				log.Printf("api: restore check leftovers: %v", err)
			}
		}
	}()
	return done
}
