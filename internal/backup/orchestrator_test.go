package backup_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// ---------------------------------------------------------------------------
// Fakes (DI seam — no real docker.sock, restic binary, or DB)
// ---------------------------------------------------------------------------

type fakeDocker struct {
	log []string

	stopErr        error
	startErr       error
	waitRunningErr error
	pullErr        error
	createErr      error
	removeErr      error

	// liveName is what InspectName returns; "" means absent (no such container).
	liveName string
	// absent names the other containers InspectName reports as missing.
	absent      map[string]bool
	inspectErr  error
	started     bool
	createdName string
	// createdInspect captures the full profile passed to CreateAndStart so tests
	// can assert the security-relevant fields flow through the DI seam unchanged.
	createdInspect model.Inspect
	// createdStart records the start decision passed to CreateAndStart so tests
	// can assert run-state / leave-stopped handling.
	createdStart bool

	// networks is what Networks returns.
	networks []string
	// createNetworkErr fails CreateNetwork, and createdNetworks records the
	// networks it made.
	createNetworkErr error
	createdNetworks  []model.NetworkSpec

	// allocations is what Allocations returns (restore pre-flight conflict check).
	allocations []model.Allocation
	allocErr    error

	// execErr, when set, fails the NEXT Exec (for hook tests).
	execErr error

	// healthSeq scripts Health responses per container name (consumed one per call,
	// last entry sticks) so a wait test can make a dep become healthy after N polls.
	healthSeq map[string][]model.Health
	// healthErr scripts a Health inspect error per name (graceful-degradation test).
	healthErr map[string]error

	// startCtxErrs and waitCtxErrs record ctx.Err() at every Start / WaitRunning,
	// so a test can prove the restart after a cancelled backup did not inherit
	// the cancellation (the real SDK fails at once on a done context).
	startCtxErrs []error
	waitCtxErrs  []error

	// onStop runs inside Stop before it answers, e.g. to cancel the run while
	// Docker is still stopping the container. stopCtxErrs records ctx.Err()
	// after it: the client gives up on a stop whose context ended, and the
	// daemon carries that stop through anyway.
	onStop      func()
	stopCtxErrs []error
	// onRemove runs inside Remove, for a test that cancels the run once the
	// container is gone.
	onRemove func()

	// images maps a reference or image id to the local image id it resolves
	// to; one missing from it is not on the host.
	images map[string]string
	// createCtxErrs records ctx.Err() at every CreateAndStart.
	createCtxErrs []error
}

func (d *fakeDocker) ImageID(_ context.Context, ref string) (string, error) {
	return d.images[ref], nil
}

func (d *fakeDocker) ImageTag(_ context.Context, id, ref string) error {
	d.log = append(d.log, "tag:"+id+"->"+ref)
	if d.images == nil {
		d.images = map[string]string{}
	}
	d.images[ref] = id
	return nil
}

func (d *fakeDocker) Stop(ctx context.Context, name string, _ time.Duration) error {
	d.log = append(d.log, "stop:"+name)
	if d.onStop != nil {
		d.onStop()
	}
	d.stopCtxErrs = append(d.stopCtxErrs, ctx.Err())
	return d.stopErr
}

func (d *fakeDocker) Start(ctx context.Context, name string) error {
	d.log = append(d.log, "start:"+name)
	d.startCtxErrs = append(d.startCtxErrs, ctx.Err())
	d.started = true
	return d.startErr
}

func (d *fakeDocker) WaitRunning(ctx context.Context, name string, _ time.Duration) error {
	d.log = append(d.log, "waitRunning:"+name)
	d.waitCtxErrs = append(d.waitCtxErrs, ctx.Err())
	return d.waitRunningErr
}

// Health returns a scripted readiness snapshot for name. The wait tests advance a
// container's readiness by mutating d.health between/over polls: healthSeq gives a
// per-name queue of snapshots consumed one per Health call (the last one sticks),
// so a test can make a container become healthy only after N polls. A name with no
// scripted entry reports Running and no healthcheck (ready after the grace). When
// healthErr[name] is set, the call returns that error (inspect-error degradation).
func (d *fakeDocker) Health(_ context.Context, name string) (model.Health, error) {
	d.log = append(d.log, "health:"+name)
	if d.healthErr != nil {
		if err, ok := d.healthErr[name]; ok {
			return model.Health{}, err
		}
	}
	if d.healthSeq != nil {
		if seq, ok := d.healthSeq[name]; ok && len(seq) > 0 {
			h := seq[0]
			if len(seq) > 1 {
				d.healthSeq[name] = seq[1:]
			}
			return h, nil
		}
	}
	return model.Health{Running: true}, nil
}

func (d *fakeDocker) Remove(_ context.Context, name string) error {
	d.log = append(d.log, "remove:"+name)
	if d.onRemove != nil {
		d.onRemove()
	}
	return d.removeErr
}

func (d *fakeDocker) Pull(_ context.Context, image string) error {
	d.log = append(d.log, "pull:"+image)
	return d.pullErr
}

func (d *fakeDocker) CreateAndStart(ctx context.Context, in model.Inspect, start bool) error {
	d.log = append(d.log, "createAndStart:"+in.Name)
	d.createCtxErrs = append(d.createCtxErrs, ctx.Err())
	d.createdName = in.Name
	d.createdInspect = in
	d.createdStart = start
	return d.createErr
}

func (d *fakeDocker) InspectName(_ context.Context, name string) (string, error) {
	d.log = append(d.log, "inspectName:"+name)
	if d.absent[name] {
		return "", d.inspectErr
	}
	return d.liveName, d.inspectErr
}

func (d *fakeDocker) Allocations(_ context.Context) ([]model.Allocation, error) {
	d.log = append(d.log, "allocations")
	return d.allocations, d.allocErr
}

func (d *fakeDocker) Networks(_ context.Context) ([]string, error) {
	d.log = append(d.log, "networks")
	return d.networks, nil
}

func (d *fakeDocker) CreateNetwork(_ context.Context, spec model.NetworkSpec) error {
	d.log = append(d.log, "createNetwork:"+spec.Name)
	if d.createNetworkErr != nil {
		return d.createNetworkErr
	}
	d.createdNetworks = append(d.createdNetworks, spec)
	d.networks = append(d.networks, spec.Name)
	return nil
}

func (d *fakeDocker) Exec(_ context.Context, name string, cmd []string) error {
	d.log = append(d.log, "exec:"+name+":"+strings.Join(cmd, " "))
	return d.execErr
}

type fakeRestic struct {
	log []string

	backupErr        error
	restoreErr       error
	verifyErr        error // non-nil => VerifySnapshot fails (missing snapshot / unreadable repo)
	summary          backup.Summary
	capturedPaths    []string
	capturedExcludes []string // --exclude args passed to the last Backup call
	capturedTags     []string // tags passed to the last Backup call
	// onBackup runs inside Backup, e.g. to cancel the run's context mid-backup.
	onBackup func()
}

func (r *fakeRestic) VerifySnapshot(_ context.Context, repo, snapshotID string) error {
	r.log = append(r.log, "verify:"+repo+":"+snapshotID)
	return r.verifyErr
}

func (r *fakeRestic) Backup(_ context.Context, repo string, paths, tags []string, excludes ...string) (backup.Summary, error) {
	r.log = append(r.log, "backup:"+repo+":"+strings.Join(paths, ",")+":"+strings.Join(tags, ","))
	r.capturedExcludes = excludes
	r.capturedTags = tags
	if r.onBackup != nil {
		r.onBackup()
	}
	if r.backupErr != nil {
		return backup.Summary{}, r.backupErr
	}
	return r.summary, nil
}

func (r *fakeRestic) RestorePaths(_ context.Context, repo, snapshotID string, paths []string) error {
	r.log = append(r.log, "restore:"+repo+":"+snapshotID+":"+strings.Join(paths, ","))
	r.capturedPaths = paths
	return r.restoreErr
}

func (r *fakeRestic) RestoreSubtreeTo(_ context.Context, repo, snapshotID, subtreePath, target string) error {
	r.log = append(r.log, "restoreSubtree:"+repo+":"+snapshotID+":"+subtreePath+"->"+target)
	r.capturedPaths = append(r.capturedPaths, subtreePath+"->"+target)
	return r.restoreErr
}

type fakeTemplates struct {
	log      []string
	readXML  string
	readOK   bool
	readErr  error
	writeErr error
}

func (t *fakeTemplates) Read(dir, name string) (string, bool, error) {
	t.log = append(t.log, "readTemplate:"+dir+":"+name)
	return t.readXML, t.readOK, t.readErr
}

func (t *fakeTemplates) Write(dir, name, xml string) error {
	t.log = append(t.log, "writeTemplate:"+dir+":"+name)
	return t.writeErr
}

// runFinish is one recorded Finish, so a flow with more than one run can be
// checked per run rather than by position in the status list.
type runFinish struct {
	runID  string
	status string
	sum    backup.Summary
	note   string
}

type fakeRuns struct {
	log       []string
	startErr  error
	finishErr error
	lastRunID string
	finishes  []string // recorded "status" values
	// numbered hands every run its own id; the zero value answers run-1 always.
	numbered bool
	// startErrKind, when set, narrows startErr to runs of that kind.
	startErrKind string
	started      int
	kinds        []string
	finishCalls  []runFinish
}

func (r *fakeRuns) Start(targetID, kind string) (string, error) {
	r.log = append(r.log, "runStart:"+targetID+":"+kind)
	r.kinds = append(r.kinds, kind)
	r.started++
	r.lastRunID = "run-1"
	if r.numbered {
		r.lastRunID = fmt.Sprintf("run-%d", r.started)
	}
	if r.startErrKind != "" && r.startErrKind != kind {
		return r.lastRunID, nil
	}
	return r.lastRunID, r.startErr
}

func (r *fakeRuns) Finish(runID, status string, sum backup.Summary, errMsg string) error {
	entry := "runFinish:" + runID + ":" + status
	if errMsg != "" {
		entry += ":" + errMsg
	}
	r.log = append(r.log, entry)
	r.finishes = append(r.finishes, status)
	r.finishCalls = append(r.finishCalls, runFinish{
		runID:  runID,
		status: status,
		sum:    sum,
		note:   errMsg,
	})
	return r.finishErr
}

func (r *fakeRuns) finishOf(t *testing.T, runID string) runFinish {
	t.Helper()
	for _, f := range r.finishCalls {
		if f.runID == runID {
			return f
		}
	}
	t.Fatalf("no finish recorded for %q: %v", runID, r.finishCalls)
	return runFinish{}
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

// sampleInspect returns a rich captured profile with a couple of
// security-relevant fields set, so restore tests can assert they flow through
// the DI seam (CreateAndStart) unchanged.
func sampleInspect() model.Inspect {
	return model.Inspect{
		Name: "/plex",
		// Top-level Image is the image ID (sha256:…), as real Docker reports it —
		// NOT pullable from a registry. The pullable reference is Config.Image.
		Image: "sha256:1111111111111111111111111111111111111111111111111111111111111111",
		Config: model.Config{
			Image: "lscr.io/linuxserver/plex:latest",
			User:  "1000:1000", // SEC: non-root process user
		},
		HostConfig: model.HostConfig{
			CapDrop:        []string{"ALL"},
			CapAdd:         []string{"NET_BIND_SERVICE"},
			Privileged:     false,
			SecurityOpt:    []string{"no-new-privileges:true"},
			ReadonlyRootfs: true,
			NetworkMode:    "bridge",
		},
	}
}

func combinedLog(d *fakeDocker, r *fakeRestic, tpl *fakeTemplates, runs *fakeRuns) []string {
	// Not order-preserving across fakes; callers use per-fake logs for ordering.
	var all []string
	all = append(all, runs.log...)
	all = append(all, d.log...)
	all = append(all, r.log...)
	all = append(all, tpl.log...)
	return all
}

func contains(log []string, prefix string) bool {
	for _, e := range log {
		if strings.HasPrefix(e, prefix) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// BackupContainer
// ---------------------------------------------------------------------------

func TestBackupHooksOrderingAndPreHookAbort(t *testing.T) {
	t.Run("pre-hook runs before stop, post-hook after start", func(t *testing.T) {
		d := &fakeDocker{}
		r := &fakeRestic{summary: backup.Summary{SnapshotID: "deadbeef12345678", Bytes: 1024}}
		_, err := backup.BackupContainer(t.Context(), backup.BackupDeps{
			ContainerRef: "plex", ContainerName: "Plex", RepoPath: "/repo",
			AppdataPaths: []string{"/host/user/appdata/plex"}, TargetID: "t1",
			WasRunning: true,
			PreHook:    "echo pre", PostHook: "echo post",
			Docker: d, Restic: r, Templates: &fakeTemplates{}, Runs: &fakeRuns{},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		// Expect: exec(pre) → stop → start → exec(post).
		idx := func(s string) int {
			for i, e := range d.log {
				if e == s {
					return i
				}
			}
			return -1
		}
		pre := idx("exec:plex:sh -c echo pre")
		stop := idx("stop:plex")
		start := idx("start:plex")
		post := idx("exec:plex:sh -c echo post")
		ordered := pre >= 0 && pre < stop && stop < start && start < post
		if !ordered {
			t.Fatalf("hook ordering wrong: pre=%d stop=%d start=%d post=%d log=%v", pre, stop, start, post, d.log)
		}
	})

	t.Run("pre-hook failure aborts the backup (no stop, no restic)", func(t *testing.T) {
		d := &fakeDocker{execErr: errors.New("dump failed")}
		r := &fakeRestic{}
		runs := &fakeRuns{}
		_, err := backup.BackupContainer(t.Context(), backup.BackupDeps{
			ContainerRef: "plex", ContainerName: "Plex", RepoPath: "/repo",
			AppdataPaths: []string{"/host/user/appdata/plex"}, TargetID: "t1",
			WasRunning: true,
			PreHook:    "false",
			Docker:     d, Restic: r, Templates: &fakeTemplates{}, Runs: runs,
		})
		if err == nil {
			t.Fatal("expected pre-hook failure to abort the backup")
		}
		if contains(d.log, "stop:plex") {
			t.Fatalf("container must NOT be stopped when pre-hook fails: %v", d.log)
		}
		if len(r.log) != 0 {
			t.Fatalf("restic must NOT run when pre-hook fails: %v", r.log)
		}
		if len(runs.finishes) != 1 || runs.finishes[0] != "failed" {
			t.Fatalf("run must be recorded failed: %v", runs.finishes)
		}
	})
}

func TestBackupStoppedContainerStaysStopped(t *testing.T) {
	d := &fakeDocker{}
	r := &fakeRestic{summary: backup.Summary{SnapshotID: "deadbeef12345678"}}
	_, err := backup.BackupContainer(t.Context(), backup.BackupDeps{
		ContainerRef: "plex", ContainerName: "Plex", RepoPath: "/repo",
		AppdataPaths: []string{"/host/user/appdata/plex"}, TargetID: "t1",
		WasRunning: false, // already stopped
		Docker:     d, Restic: r, Templates: &fakeTemplates{}, Runs: &fakeRuns{},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if contains(d.log, "stop:plex") {
		t.Fatalf("a stopped container must NOT be stopped: %v", d.log)
	}
	if d.started {
		t.Fatalf("a stopped container must NOT be started by a backup: %v", d.log)
	}
	if len(r.log) == 0 {
		t.Fatalf("backup must still run on a stopped container: %v", r.log)
	}
}

func TestBackupRunningContainerIsRestarted(t *testing.T) {
	d := &fakeDocker{}
	r := &fakeRestic{summary: backup.Summary{SnapshotID: "deadbeef12345678"}}
	_, err := backup.BackupContainer(t.Context(), backup.BackupDeps{
		ContainerRef: "plex", ContainerName: "Plex", RepoPath: "/repo",
		AppdataPaths: []string{"/p"}, TargetID: "t1",
		WasRunning: true,
		Docker:     d, Restic: r, Templates: &fakeTemplates{}, Runs: &fakeRuns{},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !contains(d.log, "stop:plex") || !d.started {
		t.Fatalf("a running container must be stopped then restarted: %v", d.log)
	}
}

func TestBackupHappyPath(t *testing.T) {
	d := &fakeDocker{}
	r := &fakeRestic{summary: backup.Summary{SnapshotID: "deadbeef12345678", Bytes: 1024}}
	tpl := &fakeTemplates{readXML: "<xml/>", readOK: true}
	runs := &fakeRuns{}

	sum, err := backup.BackupContainer(t.Context(), backup.BackupDeps{
		ContainerRef:         "plex",
		ContainerName:        "Plex",
		RepoPath:             "/repo",
		AppdataPaths:         []string{"/host/user/appdata/plex"},
		StopTimeout:          30 * time.Second,
		TargetID:             "target-1",
		WasRunning:           true,
		SnapshotTemplatesDir: "/data/templates",
		FlashTemplatesDir:    "/boot/templates",
		Docker:               d,
		Restic:               r,
		Templates:            tpl,
		Runs:                 runs,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sum.SnapshotID != "deadbeef12345678" {
		t.Fatalf("snapshot id = %q", sum.SnapshotID)
	}

	// Order within docker fake: stop precedes start.
	if d.log[0] != "stop:plex" {
		t.Fatalf("docker log[0] = %q, want stop:plex", d.log[0])
	}
	if !d.started {
		t.Fatalf("container must be started")
	}
	// restic backup tagged container:plex
	if !contains(r.log, "backup:/repo") || !strings.Contains(r.log[0], "container:plex") {
		t.Fatalf("restic backup tag missing: %v", r.log)
	}
	// template read + write
	if !contains(tpl.log, "readTemplate:") || !contains(tpl.log, "writeTemplate:") {
		t.Fatalf("template not captured: %v", tpl.log)
	}
	// run recorded success
	if len(runs.finishes) != 1 || runs.finishes[0] != "success" {
		t.Fatalf("run finishes = %v, want [success]", runs.finishes)
	}
}

func TestBackupContainerFinishCarriesMeasuredSummary(t *testing.T) {
	measured := backup.Summary{
		SnapshotID:  "deadbeef12345678",
		Bytes:       1024,
		Measured:    true,
		SourceBytes: 1048576,
		SourceFiles: 816,
		FilesNew:    3,
		ResticMS:    2431,
	}
	deps := func(r *fakeRestic, runs *fakeRuns, paths []string) backup.BackupDeps {
		return backup.BackupDeps{
			ContainerRef:         "plex",
			ContainerName:        "Plex",
			RepoPath:             "/repo",
			AppdataPaths:         paths,
			StopTimeout:          30 * time.Second,
			TargetID:             "target-1",
			WasRunning:           true,
			SnapshotTemplatesDir: "/data/templates",
			FlashTemplatesDir:    "/boot/templates",
			Docker:               &fakeDocker{},
			Restic:               r,
			Templates:            &fakeTemplates{},
			Runs:                 runs,
		}
	}

	t.Run("a successful backup records what restic measured", func(t *testing.T) {
		runs := &fakeRuns{}
		r := &fakeRestic{summary: measured}
		if _, err := backup.BackupContainer(t.Context(), deps(r, runs, []string{"/host/user/appdata/plex"})); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		got := runs.finishOf(t, "run-1")
		if got.status != "success" || got.sum != measured {
			t.Fatalf("finish = %+v, want the restic summary on a success", got)
		}
	})

	t.Run("a failed backup records no metrics", func(t *testing.T) {
		runs := &fakeRuns{}
		r := &fakeRestic{summary: measured, backupErr: errors.New("repository is locked")}
		if _, err := backup.BackupContainer(t.Context(), deps(r, runs, []string{"/host/user/appdata/plex"})); err == nil {
			t.Fatal("expected the restic failure to surface")
		}
		got := runs.finishOf(t, "run-1")
		if got.status != "failed" || got.sum != (backup.Summary{}) {
			t.Fatalf("finish = %+v, want an empty summary on a failure", got)
		}
	})

	t.Run("a container without appdata paths is not measured", func(t *testing.T) {
		runs := &fakeRuns{}
		r := &fakeRestic{summary: measured}
		if _, err := backup.BackupContainer(t.Context(), deps(r, runs, nil)); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		got := runs.finishOf(t, "run-1")
		if got.status != "success" {
			t.Fatalf("finish = %+v, want a success", got)
		}
		if got.sum.SnapshotID != "" || got.sum.Measured {
			t.Fatalf("summary = %+v, want no snapshot and no measurement where restic never ran", got.sum)
		}
	})

	t.Run("data outside Host Data is named in the note of a successful run", func(t *testing.T) {
		runs := &fakeRuns{}
		d := deps(&fakeRestic{summary: measured}, runs, nil)
		d.UnreachableData = []string{"/mnt/.ix-apps/app_mounts/nc/data", "/mnt/pool2/nc"}
		if _, err := backup.BackupContainer(t.Context(), d); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		got := runs.finishOf(t, "run-1")
		want := "data folders outside Host Data were not backed up: /mnt/.ix-apps/app_mounts/nc/data, /mnt/pool2/nc"
		if got.status != "success" || got.note != want {
			t.Fatalf("finish = %+v, want a success noting %q", got, want)
		}
	})
}

func TestBackupStopsAndRestartsDependencies(t *testing.T) {
	d := &fakeDocker{}
	r := &fakeRestic{summary: backup.Summary{SnapshotID: "deadbeef12345678", Bytes: 1024}}
	tpl := &fakeTemplates{readXML: "<xml/>", readOK: true}
	runs := &fakeRuns{}

	_, err := backup.BackupContainer(t.Context(), backup.BackupDeps{
		ContainerRef:  "app",
		ContainerName: "App",
		RepoPath:      "/repo",
		AppdataPaths:  []string{"/host/user/appdata/app"},
		StopTimeout:   30 * time.Second,
		TargetID:      "target-1",
		WasRunning:    true,
		StopContainers: []backup.StopContainer{
			{Name: "mariadb", WasRunning: true}, // running dep → stopped then restarted
			{Name: "redis", WasRunning: false},  // already stopped → never touched
		},
		SnapshotTemplatesDir: "/data/templates",
		FlashTemplatesDir:    "/boot/templates",
		Docker:               d,
		Restic:               r,
		Templates:            tpl,
		Runs:                 runs,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	idx := func(s string) int {
		for i, e := range d.log {
			if e == s {
				return i
			}
		}
		return -1
	}
	stopDep, startDep := idx("stop:mariadb"), idx("start:mariadb")
	if stopDep < 0 || startDep < 0 {
		t.Fatalf("dependency must be stopped AND restarted: %v", d.log)
	}
	if stopDep > startDep {
		t.Fatalf("dependency stop must precede its restart: %v", d.log)
	}
	// A dependency that was already stopped must be left exactly as it was —
	// neither stopped nor restarted (#33).
	if idx("stop:redis") >= 0 || idx("start:redis") >= 0 {
		t.Fatalf("an already-stopped dependency must not be stopped or started: %v", d.log)
	}
	// The backed-up TARGET must come back AND be confirmed running BEFORE its
	// dependents restart — some dependents share the target's network namespace
	// (network_mode: container:<target>) and cannot start until it is live. The
	// required order is: start:app -> waitRunning:app -> start:mariadb.
	startTarget, waitTarget := idx("start:app"), idx("waitRunning:app")
	if startTarget < 0 || waitTarget < 0 {
		t.Fatalf("target must be restarted and waited-for-running: %v", d.log)
	}
	if startTarget >= waitTarget || waitTarget >= startDep {
		t.Fatalf("order must be start:app -> waitRunning:app -> start:mariadb, got %v", d.log)
	}
}

// TestBackupForwardsExcludes pins that BackupDeps.Excludes reaches the restic
// Backup call as the --exclude variadic (the per-container exclude patterns from
// #36). Mirrors the flash argv test (flash_orchestrator_test.go): the fakeRestic
// captures the excludes and we assert the exact set is forwarded.
func TestBackupForwardsExcludes(t *testing.T) {
	d := &fakeDocker{}
	r := &fakeRestic{summary: backup.Summary{SnapshotID: "deadbeef12345678", Bytes: 1024}}
	tpl := &fakeTemplates{readXML: "<xml/>", readOK: true}
	runs := &fakeRuns{}

	excludes := []string{"/host/user/user/appdata/plex/Cache", ".git"}
	_, err := backup.BackupContainer(t.Context(), backup.BackupDeps{
		ContainerRef:         "plex",
		ContainerName:        "Plex",
		RepoPath:             "/repo",
		AppdataPaths:         []string{"/host/user/user/appdata/plex"},
		StopTimeout:          30 * time.Second,
		TargetID:             "target-1",
		WasRunning:           true,
		Excludes:             excludes,
		SnapshotTemplatesDir: "/data/templates",
		FlashTemplatesDir:    "/boot/templates",
		Docker:               d,
		Restic:               r,
		Templates:            tpl,
		Runs:                 runs,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !equalStrings(r.capturedExcludes, excludes) {
		t.Fatalf("restic excludes = %v, want %v", r.capturedExcludes, excludes)
	}
}

// TestBackupTagsCarryFormerNames: the repository keeps a renamed entry's link
// to its history even when the local alias table is lost.
func TestBackupTagsCarryFormerNames(t *testing.T) {
	d := &fakeDocker{}
	r := &fakeRestic{summary: backup.Summary{SnapshotID: "deadbeef12345678", Bytes: 1024}}
	tpl := &fakeTemplates{readXML: "<xml/>", readOK: true}
	runs := &fakeRuns{}

	_, err := backup.BackupContainer(t.Context(), backup.BackupDeps{
		ContainerRef:         "radarr",
		ContainerName:        "radarr",
		RepoPath:             "/repo",
		AppdataPaths:         []string{"/host/user/appdata/radarr"},
		TargetID:             "target-1",
		WasRunning:           true,
		FormerNames:          []string{"radarr-movies"},
		SnapshotTemplatesDir: "/data/templates",
		FlashTemplatesDir:    "/boot/templates",
		Docker:               d,
		Restic:               r,
		Templates:            tpl,
		Runs:                 runs,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"container:radarr", "p1", "formerly:radarr-movies"}
	if !equalStrings(r.capturedTags, want) {
		t.Fatalf("tags = %v, want %v", r.capturedTags, want)
	}
}

// TestBackupTagsOneFormerlyTagPerAlias: an entry renamed twice gets two tags
// rather than one combined value, so a reader matches the snapshot on either
// of its past names.
func TestBackupTagsOneFormerlyTagPerAlias(t *testing.T) {
	d := &fakeDocker{}
	r := &fakeRestic{summary: backup.Summary{SnapshotID: "deadbeef12345678", Bytes: 1024}}
	tpl := &fakeTemplates{readXML: "<xml/>", readOK: true}
	runs := &fakeRuns{}

	_, err := backup.BackupContainer(t.Context(), backup.BackupDeps{
		ContainerRef:  "radarr",
		ContainerName: "radarr",
		RepoPath:      "/repo",
		AppdataPaths:  []string{"/host/user/appdata/radarr"},
		TargetID:      "target-1",
		WasRunning:    true,
		FormerNames:   []string{"radarr-movies", "radarr-media"},
		Docker:        d,
		Restic:        r,
		Templates:     tpl,
		Runs:          runs,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"container:radarr", "p1", "formerly:radarr-movies", "formerly:radarr-media"}
	if !equalStrings(r.capturedTags, want) {
		t.Fatalf("tags = %v, want %v", r.capturedTags, want)
	}
}

func TestBackupWithoutFormerNamesAddsNoFormerlyTag(t *testing.T) {
	d := &fakeDocker{}
	r := &fakeRestic{summary: backup.Summary{SnapshotID: "deadbeef12345678", Bytes: 1024}}
	tpl := &fakeTemplates{readXML: "<xml/>", readOK: true}
	runs := &fakeRuns{}

	_, err := backup.BackupContainer(t.Context(), backup.BackupDeps{
		ContainerRef:  "plex",
		ContainerName: "Plex",
		RepoPath:      "/repo",
		AppdataPaths:  []string{"/host/user/appdata/plex"},
		TargetID:      "target-1",
		WasRunning:    true,
		Docker:        d,
		Restic:        r,
		Templates:     tpl,
		Runs:          runs,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"container:plex", "p1"}
	if !equalStrings(r.capturedTags, want) {
		t.Fatalf("tags = %v, want %v", r.capturedTags, want)
	}
}

// TestBackupDepsFollowRunStateWhenTargetWasStopped: a target that was already
// stopped is backed up in place and never started. Its dependencies follow
// their OWN run-state: a running dependency is stopped for the backup and
// restarted, while an already-stopped dependency is left exactly as it was —
// neither stopped nor started (#33).
func TestBackupDepsFollowRunStateWhenTargetWasStopped(t *testing.T) {
	d := &fakeDocker{}
	r := &fakeRestic{summary: backup.Summary{SnapshotID: "deadbeef12345678", Bytes: 1024}}
	tpl := &fakeTemplates{readXML: "<xml/>", readOK: true}
	runs := &fakeRuns{}

	_, err := backup.BackupContainer(t.Context(), backup.BackupDeps{
		ContainerRef:  "app",
		ContainerName: "App",
		RepoPath:      "/repo",
		AppdataPaths:  []string{"/host/user/appdata/app"},
		TargetID:      "target-1",
		WasRunning:    false, // already stopped → never started/waited
		StopContainers: []backup.StopContainer{
			{Name: "mariadb", WasRunning: true}, // running dep → stopped then restarted
			{Name: "redis", WasRunning: false},  // already stopped → left untouched
		},
		SnapshotTemplatesDir: "/data/templates",
		FlashTemplatesDir:    "/boot/templates",
		Docker:               d,
		Restic:               r,
		Templates:            tpl,
		Runs:                 runs,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	has := func(s string) bool {
		for _, e := range d.log {
			if e == s {
				return true
			}
		}
		return false
	}
	if has("stop:app") || has("start:app") || has("waitRunning:app") {
		t.Fatalf("a not-running target must not be stopped/started/waited: %v", d.log)
	}
	if !has("stop:mariadb") || !has("start:mariadb") {
		t.Fatalf("a running dependency must still be stopped and restarted: %v", d.log)
	}
	if has("stop:redis") || has("start:redis") {
		t.Fatalf("an already-stopped dependency must not be stopped or started: %v", d.log)
	}
}

func TestBackupAlwaysStarts(t *testing.T) {
	d := &fakeDocker{}
	r := &fakeRestic{backupErr: errors.New("boom")}
	tpl := &fakeTemplates{}
	runs := &fakeRuns{}

	_, err := backup.BackupContainer(t.Context(), backup.BackupDeps{
		ContainerRef:  "plex",
		ContainerName: "Plex",
		RepoPath:      "/repo",
		AppdataPaths:  []string{"/p"},
		TargetID:      "target-1",
		WasRunning:    true,
		Docker:        d,
		Restic:        r,
		Templates:     tpl,
		Runs:          runs,
	})
	if err == nil {
		t.Fatal("expected error to be re-thrown")
	}
	if !d.started {
		t.Fatal("container must be restarted even on backup failure")
	}
	if len(runs.finishes) != 1 || runs.finishes[0] != "failed" {
		t.Fatalf("run finishes = %v, want [failed]", runs.finishes)
	}
}

func TestBackupNoTemplateWriteWhenAbsent(t *testing.T) {
	d := &fakeDocker{}
	r := &fakeRestic{summary: backup.Summary{SnapshotID: "abcd1234", Bytes: 1}}
	tpl := &fakeTemplates{readOK: false} // template absent
	runs := &fakeRuns{}

	_, err := backup.BackupContainer(t.Context(), backup.BackupDeps{
		ContainerRef:  "plex",
		ContainerName: "Plex",
		RepoPath:      "/repo",
		AppdataPaths:  []string{"/p"},
		TargetID:      "t",
		WasRunning:    true,
		Docker:        d,
		Restic:        r,
		Templates:     tpl,
		Runs:          runs,
	})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if contains(tpl.log, "writeTemplate:") {
		t.Fatalf("writeTemplate must not be called when template absent: %v", tpl.log)
	}
}

// ---------------------------------------------------------------------------
// RestoreContainer
// ---------------------------------------------------------------------------

func restoreDeps(d *fakeDocker, r *fakeRestic, tpl *fakeTemplates, runs *fakeRuns) backup.RestoreDeps {
	return backup.RestoreDeps{
		Confirmed:         true,
		ContainerRef:      "plex",
		ContainerName:     "plex",
		RepoPath:          "/repo",
		SnapshotID:        "deadbeef12345678",
		AppdataPaths:      []string{"/host/user/user/appdata/plex"},
		TemplateXML:       "<xml>restored</xml>",
		FlashTemplatesDir: "/boot/templates",
		Inspect:           sampleInspect(),
		TargetID:          "target-1",
		Docker:            d,
		Images:            d,
		Restic:            r,
		Templates:         tpl,
		Runs:              runs,
	}
}

// TestRestoreContainerRemapUsesSubtreeTo pins the #125 cross-pool branch: with
// RestoreDirs set, RestoreContainer restores each source subtree INTO its chosen
// destination via RestoreSubtreeTo and does NOT fall back to the in-place
// RestorePaths.
func TestRestoreContainerRemapUsesSubtreeTo(t *testing.T) {
	d := &fakeDocker{liveName: "/plex"}
	r := &fakeRestic{}
	tpl := &fakeTemplates{}
	runs := &fakeRuns{}

	deps := restoreDeps(d, r, tpl, runs)
	deps.RestoreDirs = []backup.RestoreDir{
		{Subtree: "/host/user/zfs/appdata/plex", Target: "/host/user/user/appdata/plex"},
	}
	if err := backup.RestoreContainer(t.Context(), deps); err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if len(r.capturedPaths) != 1 || r.capturedPaths[0] != "/host/user/zfs/appdata/plex->/host/user/user/appdata/plex" {
		t.Fatalf("remap must use RestoreSubtreeTo subtree->target, got %v", r.capturedPaths)
	}
	for _, l := range r.log {
		if strings.HasPrefix(l, "restore:") {
			t.Fatalf("remap must NOT call in-place RestorePaths, got %v", r.log)
		}
	}
}

func TestRestoreAbortsWhenNotConfirmed(t *testing.T) {
	d := &fakeDocker{liveName: "/plex"}
	r := &fakeRestic{}
	tpl := &fakeTemplates{}
	runs := &fakeRuns{}

	deps := restoreDeps(d, r, tpl, runs)
	deps.Confirmed = false

	err := backup.RestoreContainer(t.Context(), deps)
	if err == nil || !strings.Contains(err.Error(), "confirm") {
		t.Fatalf("expected confirm error, got %v", err)
	}
	// No run started, nothing destructive happened.
	if contains(runs.log, "runStart:") {
		t.Fatal("runStart must NOT be called when not confirmed")
	}
	if contains(d.log, "stop:") || contains(d.log, "remove:") {
		t.Fatalf("no destructive op allowed when not confirmed: %v", d.log)
	}
}

func TestRestoreRejectsBadSnapshotID(t *testing.T) {
	d := &fakeDocker{liveName: "/plex"}
	r := &fakeRestic{}
	tpl := &fakeTemplates{}
	runs := &fakeRuns{}

	deps := restoreDeps(d, r, tpl, runs)
	deps.SnapshotID = "; rm -rf /" // not hex

	err := backup.RestoreContainer(t.Context(), deps)
	if err == nil || !strings.Contains(err.Error(), "snapshot") {
		t.Fatalf("expected snapshot-id validation error, got %v", err)
	}
	if contains(d.log, "stop:") || contains(d.log, "remove:") || contains(r.log, "restore:") {
		t.Fatalf("nothing destructive allowed for a bad snapshot id: docker=%v restic=%v", d.log, r.log)
	}
}

func TestRestoreAbortsOnLiveNameMismatch(t *testing.T) {
	d := &fakeDocker{liveName: "/some-other-container"}
	r := &fakeRestic{}
	tpl := &fakeTemplates{}
	runs := &fakeRuns{}

	err := backup.RestoreContainer(t.Context(), restoreDeps(d, r, tpl, runs))
	if err == nil || !strings.Contains(err.Error(), "does not match target") {
		t.Fatalf("expected wrong-target abort, got %v", err)
	}
	// destructive steps must NOT have run
	if contains(d.log, "stop:") || contains(d.log, "remove:") || contains(r.log, "restore:") {
		t.Fatalf("destructive op ran despite mismatch: docker=%v restic=%v", d.log, r.log)
	}
	// the run was recorded failed
	if len(runs.finishes) != 1 || runs.finishes[0] != "failed" {
		t.Fatalf("run finishes = %v, want [failed]", runs.finishes)
	}
}

// TestRestoreAbortsWhenSnapshotMissing pins the restore preflight: if the
// snapshot can't be read (missing / unreadable repo), restore must abort BEFORE
// any stop/remove so the live container is never torn down for a doomed restore.
func TestRestoreAbortsWhenSnapshotMissing(t *testing.T) {
	d := &fakeDocker{liveName: "/plex"}
	r := &fakeRestic{verifyErr: errors.New("snapshot not found")}
	tpl := &fakeTemplates{}
	runs := &fakeRuns{}

	err := backup.RestoreContainer(t.Context(), restoreDeps(d, r, tpl, runs))
	if err == nil || !strings.Contains(err.Error(), "preflight") {
		t.Fatalf("expected snapshot-preflight abort, got %v", err)
	}
	if contains(d.log, "stop:") || contains(d.log, "remove:") || contains(r.log, "restore:") {
		t.Fatalf("nothing destructive allowed when the preflight fails: docker=%v restic=%v", d.log, r.log)
	}
	if len(runs.finishes) != 1 || runs.finishes[0] != "failed" {
		t.Fatalf("run finishes = %v, want [failed]", runs.finishes)
	}
}

// TestRestoreAbortsWhenRemoveFails pins the data-integrity fix: if the existing
// container can't be removed (e.g. Stop timed out and it is still running),
// restore must abort BEFORE restic overwrites the appdata — overwriting a live
// container's data corrupts it.
func TestRestoreAbortsWhenRemoveFails(t *testing.T) {
	d := &fakeDocker{liveName: "/plex", removeErr: errors.New("container is still running")}
	r := &fakeRestic{}
	tpl := &fakeTemplates{}
	runs := &fakeRuns{}

	err := backup.RestoreContainer(t.Context(), restoreDeps(d, r, tpl, runs))
	if err == nil || !strings.Contains(err.Error(), "remove existing container") {
		t.Fatalf("expected remove-failure abort, got %v", err)
	}
	// restic restore must NOT have run (no overwrite of the live container's data).
	if contains(r.log, "restore:") {
		t.Fatalf("restic restore ran despite a failed remove: %v", r.log)
	}
	// run recorded failed.
	if len(runs.finishes) != 1 || runs.finishes[0] != "failed" {
		t.Fatalf("run finishes = %v, want [failed]", runs.finishes)
	}
}

// restoreDepsWithNet gives the restored container a static IP + a published
// host port so the pre-flight conflict check has something to compare.
func restoreDepsWithNet(d *fakeDocker, r *fakeRestic, tpl *fakeTemplates, runs *fakeRuns) backup.RestoreDeps {
	deps := restoreDeps(d, r, tpl, runs)
	in := deps.Inspect
	in.Network = model.NetworkEndpoint{Name: "br0.20", IPv4Address: "192.168.20.51"}
	in.HostConfig.PortBindings = map[string][]model.PortBinding{
		"80/tcp": {{HostIP: "0.0.0.0", HostPort: "8080"}},
	}
	deps.Inspect = in
	return deps
}

func TestRestoreAbortsOnIPConflict(t *testing.T) {
	d := &fakeDocker{liveName: "", allocations: []model.Allocation{
		{Name: "featherdrop", IPv4: "192.168.20.51"},
	}}
	r := &fakeRestic{}
	tpl := &fakeTemplates{}
	runs := &fakeRuns{}

	err := backup.RestoreContainer(t.Context(), restoreDepsWithNet(d, r, tpl, runs))
	if !errors.Is(err, backup.ErrRestoreConflict) {
		t.Fatalf("expected ErrRestoreConflict, got %v", err)
	}
	if !strings.Contains(err.Error(), "192.168.20.51") || !strings.Contains(err.Error(), "featherdrop") {
		t.Fatalf("error must name the IP and conflicting container: %v", err)
	}
	// Reported BEFORE anything is pulled or destroyed.
	if contains(d.log, "pull:") || contains(d.log, "stop:") || contains(d.log, "remove:") || contains(r.log, "restore:") {
		t.Fatalf("no pull/destructive op allowed on conflict: docker=%v restic=%v", d.log, r.log)
	}
	if len(runs.finishes) != 1 || runs.finishes[0] != "failed" {
		t.Fatalf("run finishes = %v, want [failed]", runs.finishes)
	}
}

func TestRestoreAbortsWhenItsNetworkIsGone(t *testing.T) {
	d := &fakeDocker{networks: []string{"bridge", "host", "none"}}
	r := &fakeRestic{}
	runs := &fakeRuns{}
	deps := restoreDeps(d, r, &fakeTemplates{}, runs)
	deps.Inspect.HostConfig.NetworkMode = "ix-nextcloud_default"

	err := backup.RestoreContainer(t.Context(), deps)
	if err == nil || !strings.Contains(err.Error(), `network "ix-nextcloud_default" does not exist`) || !strings.Contains(err.Error(), "reinstall") {
		t.Fatalf("error = %v, want a refusal that names the network and says to reinstall the app", err)
	}
	if contains(d.log, "pull:") || contains(d.log, "stop:") || contains(d.log, "remove:") || contains(d.log, "create:") || contains(r.log, "restore:") {
		t.Fatalf("nothing may run before the refusal: docker=%v restic=%v", d.log, r.log)
	}
	if len(runs.finishes) != 1 || runs.finishes[0] != "failed" {
		t.Fatalf("run finishes = %v, want [failed]", runs.finishes)
	}
}

func TestRestoreOnAnExistingUserNetworkProceeds(t *testing.T) {
	d := &fakeDocker{networks: []string{"bridge", "ix-nextcloud_default"}}
	deps := restoreDeps(d, &fakeRestic{}, &fakeTemplates{}, &fakeRuns{})
	deps.Inspect.HostConfig.NetworkMode = "ix-nextcloud_default"
	if err := backup.RestoreContainer(t.Context(), deps); err != nil {
		t.Fatalf("restore onto an existing network failed: %v", err)
	}
}

// proxyBridge is a compose bridge network as a backup recorded it.
func proxyBridge() model.NetworkSpec {
	return model.NetworkSpec{
		Name: "proxy", Driver: "bridge",
		IPAM:   []model.IPAMPool{{Subnet: "172.30.0.0/16", Gateway: "172.30.0.1"}},
		Labels: map[string]string{"com.docker.compose.network": "proxy", "com.docker.compose.project": "web"},
	}
}

// onRecordedNetwork puts the restored container on the network spec records.
func onRecordedNetwork(in *model.Inspect, spec model.NetworkSpec) {
	in.HostConfig.NetworkMode = spec.Name
	in.Network = model.NetworkEndpoint{Name: spec.Name}
	in.Networks = []model.NetworkEndpoint{in.Network}
	in.NetworkSpecs = []model.NetworkSpec{spec}
}

func TestRestoreCreatesTheBridgeNetworkTheHostLostBeforeTouchingTheContainer(t *testing.T) {
	d := &fakeDocker{liveName: "/plex", networks: []string{"bridge", "host", "none"}}
	deps := restoreDeps(d, &fakeRestic{}, &fakeTemplates{}, &fakeRuns{})
	onRecordedNetwork(&deps.Inspect, proxyBridge())

	if err := backup.RestoreContainer(t.Context(), deps); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if !reflect.DeepEqual(d.createdNetworks, []model.NetworkSpec{proxyBridge()}) {
		t.Fatalf("created networks = %+v, want proxy as the backup recorded it", d.createdNetworks)
	}
	if !before(d.log, "createNetwork:proxy", "stop:plex") || !before(d.log, "createNetwork:proxy", "createAndStart:/plex") {
		t.Fatalf("the network must exist before the container is stopped and created again: %v", d.log)
	}
}

func TestRestoreCreatesAMissingSecondaryBridgeNetwork(t *testing.T) {
	d := &fakeDocker{networks: []string{"bridge", "host", "none", "br0"}}
	deps := restoreDeps(d, &fakeRestic{}, &fakeTemplates{}, &fakeRuns{})
	onRecordedNetwork(&deps.Inspect, model.NetworkSpec{Name: "br0", Driver: "macvlan"})
	deps.Inspect.Networks = append(deps.Inspect.Networks, model.NetworkEndpoint{Name: "proxy"})
	deps.Inspect.NetworkSpecs = append(deps.Inspect.NetworkSpecs, proxyBridge())

	if err := backup.RestoreContainer(t.Context(), deps); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if !reflect.DeepEqual(d.createdNetworks, []model.NetworkSpec{proxyBridge()}) {
		t.Fatalf("created networks = %+v, want proxy alone, since br0 exists", d.createdNetworks)
	}
}

func TestRestoreThatCannotCreateItsNetworkStopsBeforeTouchingTheContainer(t *testing.T) {
	d := &fakeDocker{
		liveName: "/plex", networks: []string{"bridge", "host", "none"},
		createNetworkErr: errors.New("Pool overlaps with other one on this address space"),
	}
	r := &fakeRestic{}
	runs := &fakeRuns{}
	deps := restoreDeps(d, r, &fakeTemplates{}, runs)
	onRecordedNetwork(&deps.Inspect, proxyBridge())

	err := backup.RestoreContainer(t.Context(), deps)
	if err == nil || !strings.Contains(err.Error(), `"proxy"`) || !strings.Contains(err.Error(), "Pool overlaps") {
		t.Fatalf("err = %v, want the network named with Docker's refusal", err)
	}
	if contains(d.log, "pull:") || contains(d.log, "stop:") || contains(d.log, "remove:") || contains(d.log, "createAndStart:") || contains(r.log, "restore:") {
		t.Fatalf("nothing may run once the network cannot be made: docker=%v restic=%v", d.log, r.log)
	}
	if len(runs.finishes) != 1 || runs.finishes[0] != "failed" {
		t.Fatalf("run finishes = %v, want [failed]", runs.finishes)
	}
}

// Macvlan, ipvlan and overlay networks hang off the host's interfaces, which
// Unraid and TrueNAS manage in their own network settings.
func TestRestoreLeavesANetworkOnTheHostsInterfacesToTheHost(t *testing.T) {
	for _, driver := range []string{"macvlan", "ipvlan", "overlay"} {
		t.Run(driver, func(t *testing.T) {
			d := &fakeDocker{networks: []string{"bridge", "host", "none"}}
			deps := restoreDeps(d, &fakeRestic{}, &fakeTemplates{}, &fakeRuns{})
			onRecordedNetwork(&deps.Inspect, model.NetworkSpec{Name: "br0.20", Driver: driver, Options: map[string]string{"parent": "br0.20"}})

			err := backup.RestoreContainer(t.Context(), deps)

			var gone *backup.NetworkGoneError
			if !errors.As(err, &gone) || gone.Name != "br0.20" || !strings.Contains(err.Error(), "Docker settings on Unraid") {
				t.Fatalf("err = %v, want the refusal that names br0.20 and where to set it up again", err)
			}
			if contains(d.log, "createNetwork:") {
				t.Fatalf("a %s network was created: %v", driver, d.log)
			}
		})
	}
}

func TestRestoreAbortsOnPortConflict(t *testing.T) {
	d := &fakeDocker{liveName: "", allocations: []model.Allocation{
		{Name: "nginx", HostPorts: []string{"8080/tcp"}},
	}}
	r := &fakeRestic{}
	tpl := &fakeTemplates{}
	runs := &fakeRuns{}

	err := backup.RestoreContainer(t.Context(), restoreDepsWithNet(d, r, tpl, runs))
	if !errors.Is(err, backup.ErrRestoreConflict) {
		t.Fatalf("expected ErrRestoreConflict, got %v", err)
	}
	if !strings.Contains(err.Error(), "8080/tcp") || !strings.Contains(err.Error(), "nginx") {
		t.Fatalf("error must name the port and conflicting container: %v", err)
	}
	if contains(d.log, "pull:") || contains(d.log, "remove:") {
		t.Fatalf("no pull/destructive op allowed on conflict: %v", d.log)
	}
}

// The container being restored may still exist and hold its own IP/port — that
// is NOT a conflict (it frees up on remove), so the restore must proceed.
func TestRestoreIgnoresOwnAllocation(t *testing.T) {
	d := &fakeDocker{liveName: "/plex", allocations: []model.Allocation{
		{Name: "plex", IPv4: "192.168.20.51", HostPorts: []string{"8080/tcp"}},
	}}
	r := &fakeRestic{}
	tpl := &fakeTemplates{}
	runs := &fakeRuns{}

	err := backup.RestoreContainer(t.Context(), restoreDepsWithNet(d, r, tpl, runs))
	if err != nil {
		t.Fatalf("own allocation must not block restore: %v", err)
	}
	if !contains(d.log, "createAndStart:") {
		t.Fatalf("restore should complete through recreate: %v", d.log)
	}
}

// TestRestoreLeaveStopped pins the run-state decision passed to CreateAndStart:
// a container running at backup is started, unless the restore asked to leave it
// stopped; a container stopped at backup stays stopped either way.
func TestRestoreLeaveStopped(t *testing.T) {
	cases := []struct {
		name         string
		wasRunning   bool
		leaveStopped bool
		wantStart    bool
	}{
		{"running, start", true, false, true},
		{"running, leave stopped", true, true, false},
		{"stopped stays stopped", false, false, false},
		{"stopped, leave stopped", false, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := &fakeDocker{liveName: "/plex"}
			deps := restoreDeps(d, &fakeRestic{}, &fakeTemplates{}, &fakeRuns{})
			deps.Inspect.Running = tc.wasRunning
			deps.LeaveStopped = tc.leaveStopped
			if err := backup.RestoreContainer(t.Context(), deps); err != nil {
				t.Fatalf("restore: %v", err)
			}
			if !contains(d.log, "createAndStart:") {
				t.Fatalf("restore should always recreate: %v", d.log)
			}
			if d.createdStart != tc.wantStart {
				t.Fatalf("createStart = %v, want %v", d.createdStart, tc.wantStart)
			}
		})
	}
}

func TestRestoreHappyPathOrder(t *testing.T) {
	d := &fakeDocker{liveName: "/plex"}
	r := &fakeRestic{}
	tpl := &fakeTemplates{}
	runs := &fakeRuns{}

	err := backup.RestoreContainer(t.Context(), restoreDeps(d, r, tpl, runs))
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}

	// runStart first
	if runs.log[0] != "runStart:target-1:restore" {
		t.Fatalf("runs.log[0] = %q", runs.log[0])
	}
	// docker order: inspectName → pull → health → stop → remove → createAndStart
	want := []string{"inspectName:plex", "pull:lscr.io/linuxserver/plex:latest", "health:plex", "stop:plex", "remove:plex", "createAndStart:/plex"}
	if len(d.log) != len(want) {
		t.Fatalf("docker log = %v, want %v", d.log, want)
	}
	for i := range want {
		if d.log[i] != want[i] {
			t.Fatalf("docker log[%d] = %q, want %q (full %v)", i, d.log[i], want[i], d.log)
		}
	}
	// restic restored each appdata path back to its origin (per-path subtree).
	if len(r.capturedPaths) != 1 || r.capturedPaths[0] != "/host/user/user/appdata/plex" {
		t.Fatalf("restored paths = %v, want [/host/user/user/appdata/plex]", r.capturedPaths)
	}
	// template written to flash dir
	if !contains(tpl.log, "writeTemplate:/boot/templates:plex") {
		t.Fatalf("template not flashed: %v", tpl.log)
	}
	// success recorded
	if len(runs.finishes) != 1 || runs.finishes[0] != "success" {
		t.Fatalf("run finishes = %v, want [success]", runs.finishes)
	}

	// SEC §8 / C1: the FULL captured profile (incl. security-relevant fields)
	// must reach CreateAndStart unchanged — proving the DI seam no longer drops
	// User/Cap*/Privileged/SecurityOpt/ReadonlyRootfs/NetworkMode.
	sent := d.createdInspect
	orig := sampleInspect()
	if sent.Config.User != orig.Config.User {
		t.Fatalf("User dropped at seam: got %q want %q", sent.Config.User, orig.Config.User)
	}
	if !equalStrings(sent.HostConfig.CapDrop, orig.HostConfig.CapDrop) {
		t.Fatalf("CapDrop dropped at seam: got %v want %v", sent.HostConfig.CapDrop, orig.HostConfig.CapDrop)
	}
	if !equalStrings(sent.HostConfig.CapAdd, orig.HostConfig.CapAdd) {
		t.Fatalf("CapAdd dropped at seam: got %v want %v", sent.HostConfig.CapAdd, orig.HostConfig.CapAdd)
	}
	if !equalStrings(sent.HostConfig.SecurityOpt, orig.HostConfig.SecurityOpt) {
		t.Fatalf("SecurityOpt dropped at seam: got %v want %v", sent.HostConfig.SecurityOpt, orig.HostConfig.SecurityOpt)
	}
	if sent.HostConfig.Privileged != orig.HostConfig.Privileged {
		t.Fatalf("Privileged dropped at seam: got %v want %v", sent.HostConfig.Privileged, orig.HostConfig.Privileged)
	}
	if sent.HostConfig.ReadonlyRootfs != orig.HostConfig.ReadonlyRootfs {
		t.Fatalf("ReadonlyRootfs dropped at seam: got %v want %v", sent.HostConfig.ReadonlyRootfs, orig.HostConfig.ReadonlyRootfs)
	}
	if sent.HostConfig.NetworkMode != orig.HostConfig.NetworkMode {
		t.Fatalf("NetworkMode dropped at seam: got %q want %q", sent.HostConfig.NetworkMode, orig.HostConfig.NetworkMode)
	}
}

// equalStrings reports whether two string slices are element-wise equal.
func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestRestoreProceedsWhenLiveAbsent(t *testing.T) {
	d := &fakeDocker{liveName: ""} // absent
	r := &fakeRestic{}
	tpl := &fakeTemplates{}
	runs := &fakeRuns{}

	if err := backup.RestoreContainer(t.Context(), restoreDeps(d, r, tpl, runs)); err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if !contains(r.log, "restore:") {
		t.Fatalf("restore must proceed for a fresh restore: %v", r.log)
	}
}

func TestRestoreSkipsEmptyTemplate(t *testing.T) {
	d := &fakeDocker{liveName: "/plex"}
	r := &fakeRestic{}
	tpl := &fakeTemplates{}
	runs := &fakeRuns{}

	deps := restoreDeps(d, r, tpl, runs)
	deps.TemplateXML = "" // no template captured (e.g. backup before flash mount)

	if err := backup.RestoreContainer(t.Context(), deps); err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	// restore still proceeds, but no (empty) template is flashed.
	if !contains(r.log, "restore:") {
		t.Fatalf("restore must proceed: %v", r.log)
	}
	for _, e := range tpl.log {
		if strings.HasPrefix(e, "writeTemplate:") {
			t.Fatalf("must NOT write an empty template: %v", tpl.log)
		}
	}
}

func TestRestoreToleratesStopErrorAndAbsentRemove(t *testing.T) {
	// A Stop error on an already-stopped/absent container is ignored, and an
	// absent container makes Docker.Remove return nil (the real adapter swallows
	// not-found). Restore must still proceed. (A genuine, non-absent Remove
	// failure aborts instead — see TestRestoreAbortsWhenRemoveFails.)
	d := &fakeDocker{liveName: "/plex", stopErr: errors.New("no such container")}
	r := &fakeRestic{}
	tpl := &fakeTemplates{}
	runs := &fakeRuns{}

	if err := backup.RestoreContainer(t.Context(), restoreDeps(d, r, tpl, runs)); err != nil {
		t.Fatalf("stop error / absent remove must not block restore, got %v", err)
	}
	if !contains(r.log, "restore:") {
		t.Fatalf("restore must proceed: %v", r.log)
	}
}

func TestRestoreRecordsFailedWhenResticThrows(t *testing.T) {
	d := &fakeDocker{liveName: "/plex"}
	r := &fakeRestic{restoreErr: errors.New("restic restore failed")}
	tpl := &fakeTemplates{}
	runs := &fakeRuns{}

	err := backup.RestoreContainer(t.Context(), restoreDeps(d, r, tpl, runs))
	if err == nil {
		t.Fatal("expected error")
	}
	if len(runs.finishes) != 1 || runs.finishes[0] != "failed" {
		t.Fatalf("run finishes = %v, want [failed]", runs.finishes)
	}
	_ = combinedLog(d, r, tpl, runs) // touch helper
}

func TestRestoreThatFailsAfterTheRemoveCreatesTheContainerAgainStopped(t *testing.T) {
	d := &fakeDocker{liveName: "/plex"}
	r := &fakeRestic{restoreErr: errors.New("connection reset by peer")}
	runs := &fakeRuns{}
	deps := restoreDeps(d, r, &fakeTemplates{}, runs)
	deps.Inspect.Running = true

	err := backup.RestoreContainer(t.Context(), deps)
	if err == nil || !strings.HasPrefix(err.Error(), store.ReasonRestoreHalfDone+": ") {
		t.Fatalf("err = %v, want it to begin with %q", err, store.ReasonRestoreHalfDone)
	}
	if !contains(d.log, "createAndStart:/plex") || d.createdStart {
		t.Fatalf("the container must be created again and left stopped: log=%v start=%v", d.log, d.createdStart)
	}
	if got := runs.finishOf(t, "run-1"); got.status != "failed" || !strings.Contains(got.note, "connection reset by peer") {
		t.Fatalf("run = %+v, want failed with the restic error", got)
	}
}

func TestCancelledRestoreCreatesTheContainerAgainStopped(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	d := &fakeDocker{liveName: "/plex"}
	r := &fakeRestic{restoreErr: context.Canceled}
	tpl := &fakeTemplates{}
	runs := &fakeRuns{}
	d.onRemove = cancel

	err := backup.RestoreContainer(ctx, restoreDeps(d, r, tpl, runs))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want a cancellation", err)
	}
	if len(d.createCtxErrs) != 1 || d.createCtxErrs[0] != nil || d.createdStart {
		t.Fatalf("the container must be created again, stopped, on a live context: %v start=%v", d.createCtxErrs, d.createdStart)
	}
	if runs.finishes[0] != "cancelled" {
		t.Fatalf("run status = %v, want cancelled", runs.finishes)
	}
}

func TestRestoreBringsBackTheImageOfTheBackup(t *testing.T) {
	in := sampleInspect()
	d := &fakeDocker{liveName: "/plex", images: map[string]string{
		in.Image:        in.Image,
		in.Config.Image: "sha256:2222222222222222222222222222222222222222222222222222222222222222",
	}}
	if err := backup.RestoreContainer(t.Context(), restoreDeps(d, &fakeRestic{}, &fakeTemplates{}, &fakeRuns{})); err != nil {
		t.Fatal(err)
	}
	if !contains(d.log, "tag:"+in.Image+"->"+in.Config.Image) {
		t.Fatalf("the tag must point at the backed-up image again: %v", d.log)
	}
	if contains(d.log, "pull:") {
		t.Fatalf("a restore onto the image of the backup must not pull the newer one: %v", d.log)
	}
	if d.createdInspect.Config.Image != in.Config.Image {
		t.Fatalf("created from %q, want the tag %q", d.createdInspect.Config.Image, in.Config.Image)
	}
}

func TestRestoreUsesALocalImageWithoutPulling(t *testing.T) {
	in := sampleInspect()
	d := &fakeDocker{liveName: "/plex", pullErr: errors.New("pull access denied"), images: map[string]string{
		in.Config.Image: "sha256:2222222222222222222222222222222222222222222222222222222222222222",
	}}
	if err := backup.RestoreContainer(t.Context(), restoreDeps(d, &fakeRestic{}, &fakeTemplates{}, &fakeRuns{})); err != nil {
		t.Fatalf("a restore must not need the registry for an image on the host: %v", err)
	}
	if contains(d.log, "pull:") || contains(d.log, "tag:") {
		t.Fatalf("no pull and no retag for an image on the host: %v", d.log)
	}
}

func TestRestoreLeavesADigestReferenceAlone(t *testing.T) {
	in := sampleInspect()
	in.Config.Image = "lscr.io/linuxserver/plex@sha256:3333333333333333333333333333333333333333333333333333333333333333"
	d := &fakeDocker{liveName: "/plex", images: map[string]string{in.Image: in.Image}}
	deps := restoreDeps(d, &fakeRestic{}, &fakeTemplates{}, &fakeRuns{})
	deps.Inspect = in
	if err := backup.RestoreContainer(t.Context(), deps); err != nil {
		t.Fatal(err)
	}
	if contains(d.log, "tag:") || !contains(d.log, "pull:"+in.Config.Image) {
		t.Fatalf("a digest reference is pulled as it is, never retagged: %v", d.log)
	}
}

// I1 / SEC: an unsafe appdata path (traversal / non-absolute) must be rejected
// before any destructive step runs, and the run recorded failed.
func TestRestoreRejectsUnsafePath(t *testing.T) {
	d := &fakeDocker{liveName: "/plex"}
	r := &fakeRestic{}
	tpl := &fakeTemplates{}
	runs := &fakeRuns{}

	deps := restoreDeps(d, r, tpl, runs)
	deps.AppdataPaths = []string{"/host/user/user/appdata/../../etc"}

	err := backup.RestoreContainer(t.Context(), deps)
	if err == nil || !strings.Contains(err.Error(), "SEC") {
		t.Fatalf("expected unsafe-path rejection, got %v", err)
	}
	// nothing destructive may have run
	if contains(d.log, "stop:") || contains(d.log, "remove:") || contains(r.log, "restore:") || contains(d.log, "createAndStart:") {
		t.Fatalf("destructive op ran for a non-root target: docker=%v restic=%v", d.log, r.log)
	}
	// a run was started (guard is inside runRestore) and recorded failed
	if len(runs.finishes) != 1 || runs.finishes[0] != "failed" {
		t.Fatalf("run finishes = %v, want [failed]", runs.finishes)
	}
}

// I2: even when Stop fails, the container must still be Started and the error
// returned/recorded — Backup ALWAYS restarts the container.
func TestBackupAlwaysStartsOnStopFailure(t *testing.T) {
	d := &fakeDocker{stopErr: errors.New("stop boom")}
	r := &fakeRestic{}
	tpl := &fakeTemplates{}
	runs := &fakeRuns{}

	_, err := backup.BackupContainer(t.Context(), backup.BackupDeps{
		ContainerRef:  "plex",
		ContainerName: "Plex",
		RepoPath:      "/repo",
		AppdataPaths:  []string{"/p"},
		TargetID:      "target-1",
		WasRunning:    true,
		Docker:        d,
		Restic:        r,
		Templates:     tpl,
		Runs:          runs,
	})
	if err == nil || !strings.Contains(err.Error(), "stop container") {
		t.Fatalf("expected the stop error to be returned, got %v", err)
	}
	if !d.started {
		t.Fatal("container must be restarted even when Stop fails")
	}
	// restic backup must NOT have run after a failed stop
	if contains(r.log, "backup:") {
		t.Fatalf("backup must not run after a failed stop: %v", r.log)
	}
	if len(runs.finishes) != 1 || runs.finishes[0] != "failed" {
		t.Fatalf("run finishes = %v, want [failed]", runs.finishes)
	}
}

// I3: a real template-read error must NOT fail the backup (the snapshot is
// valid) but also must NOT be silently swallowed — the backup still succeeds,
// no template is persisted, and the run is recorded success.
func TestBackupSucceedsWhenTemplateReadErrors(t *testing.T) {
	d := &fakeDocker{}
	r := &fakeRestic{summary: backup.Summary{SnapshotID: "abcd1234", Bytes: 1}}
	tpl := &fakeTemplates{readErr: errors.New("permission denied")}
	runs := &fakeRuns{}

	sum, err := backup.BackupContainer(t.Context(), backup.BackupDeps{
		ContainerRef:  "plex",
		ContainerName: "Plex",
		RepoPath:      "/repo",
		AppdataPaths:  []string{"/p"},
		TargetID:      "target-1",
		Docker:        d,
		Restic:        r,
		Templates:     tpl,
		Runs:          runs,
	})
	if err != nil {
		t.Fatalf("template read error must not fail the backup: %v", err)
	}
	if sum.SnapshotID != "abcd1234" {
		t.Fatalf("snapshot id = %q", sum.SnapshotID)
	}
	// no template persisted when the read failed
	if contains(tpl.log, "writeTemplate:") {
		t.Fatalf("no template must be persisted on a read error: %v", tpl.log)
	}
	if len(runs.finishes) != 1 || runs.finishes[0] != "success" {
		t.Fatalf("run finishes = %v, want [success]", runs.finishes)
	}
}

// M2: the restore guards return sentinel errors the API layer can match with
// errors.Is.
func TestRestoreGuardSentinels(t *testing.T) {
	d := &fakeDocker{liveName: "/plex"}
	r := &fakeRestic{}
	tpl := &fakeTemplates{}
	runs := &fakeRuns{}

	notConfirmed := restoreDeps(d, r, tpl, runs)
	notConfirmed.Confirmed = false
	if err := backup.RestoreContainer(t.Context(), notConfirmed); !errors.Is(err, backup.ErrNotConfirmed) {
		t.Fatalf("expected ErrNotConfirmed, got %v", err)
	}

	badID := restoreDeps(d, r, tpl, runs)
	badID.SnapshotID = "; rm -rf /"
	if err := backup.RestoreContainer(t.Context(), badID); !errors.Is(err, backup.ErrInvalidSnapshotID) {
		t.Fatalf("expected ErrInvalidSnapshotID, got %v", err)
	}
}

// TestRestoreDepsSkippedPathsEmptyIsByteIdentical pins the RESTORE-01
// zero-value contract (same pattern as the TestRunTagEmptyIsByteIdentical
// family in vm_orchestrator_test.go): a restore whose SkippedPaths is empty —
// nil OR non-nil-empty, both "nothing was skipped" forms — records exactly the
// pre-feature run log, with NO note suffix on the success Finish. Every
// cleanly-mapping restore (the overwhelmingly common case) must stay
// byte-identical to before the field existed, and its runs.error column must
// remain untouched.
func TestRestoreDepsSkippedPathsEmptyIsByteIdentical(t *testing.T) {
	run := func(skipped []string) []string {
		d := &fakeDocker{liveName: "/plex"}
		r := &fakeRestic{}
		runs := &fakeRuns{}
		deps := restoreDeps(d, r, &fakeTemplates{}, runs)
		deps.SkippedPaths = skipped
		if err := backup.RestoreContainer(t.Context(), deps); err != nil {
			t.Fatalf("restore with SkippedPaths=%#v: %v", skipped, err)
		}
		return runs.log
	}
	nilLog := run(nil)
	emptyLog := run([]string{})
	if strings.Join(nilLog, "|") != strings.Join(emptyLog, "|") {
		t.Fatalf("nil vs empty SkippedPaths produce different run logs:\nnil:   %v\nempty: %v", nilLog, emptyLog)
	}
	want := "runFinish:run-1:success"
	if got := nilLog[len(nilLog)-1]; got != want {
		t.Fatalf("final run log entry = %q, want exactly %q (no note suffix — byte-identical to pre-SkippedPaths behavior)", got, want)
	}
}

// RestartInOrder is what the ZFS consistency window uses to bring the apps it
// stopped back up, so the order and the health gating it gives outside a
// container backup have to match what the backup itself does.
func TestRestartInOrderMatchesDependencyOrder(t *testing.T) {
	defer backup.SetHealthTimingForTest(time.Millisecond, time.Millisecond)()
	d := &fakeDocker{}
	deps := []backup.StopContainer{
		{Name: "web", WasRunning: true, Service: "web", DependsOn: []string{"app"}},
		{Name: "app", WasRunning: true, Service: "app", DependsOn: []string{"db"}},
		{Name: "db", WasRunning: true, Service: "db"},
	}
	backup.RestartInOrder(t.Context(), d, deps, true, time.Second)

	db, app, web := idxOf(d.log, "start:db"), idxOf(d.log, "start:app"), idxOf(d.log, "start:web")
	if db < 0 || app < 0 || web < 0 {
		t.Fatalf("every container must be started: %v", d.log)
	}
	if db >= app || app >= web {
		t.Fatalf("expected db before app before web: %v", d.log)
	}
	if h := idxOf(d.log, "health:db"); h < 0 || h >= app {
		t.Fatalf("app must wait for db to be healthy: %v", d.log)
	}
}

func TestStopLevelsIsReverseStartOrder(t *testing.T) {
	deps := []backup.StopContainer{
		{Name: "web", Service: "web", DependsOn: []string{"app"}},
		{Name: "api", Service: "api", DependsOn: []string{"app"}},
		{Name: "app", Service: "app", DependsOn: []string{"db"}},
		{Name: "db", Service: "db"},
	}
	got := backup.StopLevels(deps)
	want := [][]int{{0, 1}, {2}, {3}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("StopLevels = %v, want %v", got, want)
	}
}
