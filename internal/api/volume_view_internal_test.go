package api

import (
	"context"
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// volumeViewDocker starts volume views the way snapViewDocker starts snapshot
// views, each volume a folder in the view's root, and keeps the volumes of a
// fake host.
type volumeViewDocker struct {
	*snapViewDocker
	vmu      sync.Mutex
	volumes  map[string]model.Volume
	created  []model.Volume
	writable []bool
	shown    [][]string
	// rootTaken refuses every view, as for a BombVault with a mount at /volumes.
	rootTaken bool
}

func (d *volumeViewDocker) StartVolumeView(ctx context.Context, name, instance string, volumes []string, writable bool) error {
	if d.rootTaken {
		return dockercli.ErrVolumeRootTaken
	}
	d.vmu.Lock()
	d.writable = append(d.writable, writable)
	d.shown = append(d.shown, volumes)
	d.vmu.Unlock()
	binds := make([]dockercli.SnapViewBind, len(volumes))
	for i, v := range volumes {
		binds[i] = dockercli.SnapViewBind{Target: dockercli.VolumeViewPath(v)}
	}
	return d.StartSnapView(ctx, name, instance, binds)
}

func (d *volumeViewDocker) Volume(_ context.Context, name string) (model.Volume, bool, error) {
	d.vmu.Lock()
	defer d.vmu.Unlock()
	v, ok := d.volumes[name]
	return v, ok, nil
}

func (d *volumeViewDocker) CreateVolume(_ context.Context, v model.Volume) error {
	d.vmu.Lock()
	defer d.vmu.Unlock()
	d.created = append(d.created, v)
	if d.volumes == nil {
		d.volumes = map[string]model.Volume{}
	}
	d.volumes[v.Name] = v
	return nil
}

// SnapViewLeftovers names every view still there, as the label lookup does
// after a crash.
func (d *volumeViewDocker) SnapViewLeftovers(context.Context, string) ([]string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []string
	for _, v := range d.started {
		if !slices.Contains(d.removed, v) {
			out = append(out, v)
		}
	}
	return out, nil
}

func newVolumeViewService(t *testing.T) (*Service, *volumeViewDocker) {
	t.Helper()
	proc := t.TempDir()
	docker := &volumeViewDocker{snapViewDocker: &snapViewDocker{proc: proc}}
	s := &Service{
		store:  newTestStore(t),
		docker: docker,
		cfg:    config.Config{HostMountRoot: "/host/user", HostSourceRoot: "/mnt", DataDir: t.TempDir()},
		repoMu: map[string]*sync.Mutex{"containers": {}},
	}
	previousProc, previousWait, previousEnter := procDir, viewPIDWait, snapViewEnter
	t.Cleanup(func() { procDir, viewPIDWait, snapViewEnter = previousProc, previousWait, previousEnter })
	procDir, viewPIDWait = proc, 50*time.Millisecond
	snapViewEnter = func(string) error { return nil }
	return s, docker
}

func volumeMount(name, dest string) model.Mount {
	return model.Mount{Type: "volume", Name: name, Source: "/var/lib/docker/volumes/" + name + "/_data", Destination: dest}
}

const anonymousVolume = "3f9c2a7e1b4d6058a9e7c3b1f2d4e6a8b0c2d4e6f8a0b2c4d6e8f0a2b4c6d8e0"

func TestOnlyNamedVolumesOutsideHostDataGoThroughAView(t *testing.T) {
	s, _ := newVolumeViewService(t)
	in := model.Inspect{Mounts: []model.Mount{
		{Type: "bind", Source: "/mnt/user/appdata/immich", Destination: "/config"},
		{Type: "bind", Source: "/opt/immich", Destination: "/opt"},
		{Type: "volume", Name: "reached", Source: "/mnt/user/system/docker/volumes/reached/_data", Destination: "/reached"},
		volumeMount(anonymousVolume, "/scratch"),
		volumeMount("model-cache", "/cache"),
		volumeMount("pgdata", "/var/lib/postgresql/data"),
		volumeMount("pgdata", "/backup"),
		volumeMount("thumbs", "/thumbs"),
	}}

	got := s.volumesOutsideHostData(in, []string{"/thumbs"})

	var names []string
	for _, m := range got {
		names = append(names, m.Name)
	}
	if !slices.Equal(names, []string{"model-cache", "pgdata"}) {
		t.Fatalf("volumes = %v, want the named ones outside Host Data, each once and none excluded", names)
	}
}

// fakeRead is the restic a backup runs inside a view.
type fakeRead struct {
	backup.Restic
	root  string
	paths []string
	err   error
	wait  bool
}

func (r *fakeRead) Backup(ctx context.Context, _ string, paths, _ []string, _ ...string) (backup.Summary, error) {
	r.paths = paths
	if r.wait {
		<-ctx.Done()
		return backup.Summary{}, ctx.Err()
	}
	return backup.Summary{SnapshotID: "abcd1234"}, r.err
}

func viewRead(s *Service, read *fakeRead) *volumeViewRead {
	return &volumeViewRead{svc: s, volumes: []string{"pgdata"}, read: func(root string) backup.Restic {
		read.root = root
		return read
	}}
}

func TestAVolumeViewComesAndGoesWithTheBackupThatReadsIt(t *testing.T) {
	s, docker := newVolumeViewService(t)
	read := &fakeRead{}

	sum, err := viewRead(s, read).Backup(t.Context(), "/repo", []string{"/host/user/user/appdata/immich", "/volumes/pgdata"}, nil)

	if err != nil || sum.SnapshotID != "abcd1234" {
		t.Fatalf("sum %+v, err %v", sum, err)
	}
	if len(docker.started) != 1 || !slices.Equal(docker.removed, docker.started) {
		t.Fatalf("started %v, removed %v", docker.started, docker.removed)
	}
	if !strings.HasPrefix(docker.started[0], dockercli.SnapViewPrefix) {
		t.Errorf("view %q: the boot sweep finds views by that prefix", docker.started[0])
	}
	if !slices.Equal(docker.writable, []bool{false}) || !slices.Equal(docker.shown[0], []string{"pgdata"}) {
		t.Errorf("writable %v, volumes %v; a backup reads its volumes read-only", docker.writable, docker.shown)
	}
	if want := filepath.Join(docker.proc, "101", "root"); filepath.Clean(read.root) != want {
		t.Errorf("restic ran in %q, want the view's root %q", read.root, want)
	}
}

func TestAVolumeViewIsRemovedWhenTheBackupFails(t *testing.T) {
	s, docker := newVolumeViewService(t)
	boom := errors.New("repository locked")

	_, err := viewRead(s, &fakeRead{err: boom}).Backup(t.Context(), "/repo", []string{"/volumes/pgdata"}, nil)

	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if len(docker.started) != 1 || !slices.Equal(docker.removed, docker.started) {
		t.Fatalf("started %v, removed %v", docker.started, docker.removed)
	}
}

func TestAVolumeViewIsRemovedWhenTheBackupIsCancelled(t *testing.T) {
	s, docker := newVolumeViewService(t)
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(50*time.Millisecond, cancel)

	_, err := viewRead(s, &fakeRead{wait: true}).Backup(ctx, "/repo", []string{"/volumes/pgdata"}, nil)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if len(docker.started) != 1 || !slices.Equal(docker.removed, docker.started) {
		t.Fatalf("started %v, removed %v; a cancel must not leave the view behind", docker.started, docker.removed)
	}
}

func TestAVolumeViewThatDoesNotShowItsVolumeIsRemovedAgain(t *testing.T) {
	s, docker := newVolumeViewService(t)
	docker.empty = true
	read := &fakeRead{}

	_, err := viewRead(s, read).Backup(t.Context(), "/repo", []string{"/volumes/pgdata"}, nil)

	if err == nil || read.paths != nil {
		t.Fatalf("err %v, restic read %v; restic must not run in a view without the volume", err, read.paths)
	}
	if !slices.Equal(docker.removed, docker.started) {
		t.Fatalf("started %v, removed %v", docker.started, docker.removed)
	}
}

func TestTheBootSweepRemovesAVolumeViewAnInterruptedRunLeft(t *testing.T) {
	s, docker := newVolumeViewService(t)
	name, _, err := s.openVolumeView(t.Context(), []string{"pgdata"}, true)
	if err != nil {
		t.Fatal(err)
	}

	s.sweepContainerSnapshots(t.Context())

	if !slices.Equal(docker.removed, []string{name}) {
		t.Fatalf("removed %v, want the leftover %s", docker.removed, name)
	}
}

func TestAHostThatRefusesTheChrootKeepsVolumesOutOfAView(t *testing.T) {
	s, docker := newVolumeViewService(t)
	snapViewEnter = func(string) error { return syscall.EPERM }
	in := model.Inspect{Mounts: []model.Mount{volumeMount("pgdata", "/data")}}

	for range 2 {
		if got := s.volumesThroughView(t.Context(), in, nil); got != nil {
			t.Fatalf("volumes %v on a host without SYS_CHROOT", got)
		}
	}
	if len(docker.started) != 1 {
		t.Errorf("views started %v; a refusal that cannot change is asked once", docker.started)
	}
}

func TestABombVaultWithAMountAtTheVolumeRootKeepsVolumesOutOfAView(t *testing.T) {
	s, docker := newVolumeViewService(t)
	docker.rootTaken = true
	in := model.Inspect{Mounts: []model.Mount{volumeMount("pgdata", "/data")}}

	if got := s.volumesThroughView(t.Context(), in, nil); got != nil {
		t.Fatalf("volumes %v", got)
	}
}

func TestOnlyTheContainersOwnVolumesAreRestoredIntoAView(t *testing.T) {
	s, _ := newVolumeViewService(t)
	def := containerDefinition{
		Inspect: model.Inspect{Mounts: []model.Mount{
			{Type: "bind", Source: "/mnt/user/appdata/immich", Destination: "/config"},
			volumeMount("pgdata", "/var/lib/postgresql/data"),
			volumeMount(anonymousVolume, "/scratch"),
		}},
		Volumes: []model.Volume{{Name: "pgdata", Driver: "local", Labels: map[string]string{"com.docker.compose.project": "immich"}}},
	}
	recorded := []string{
		"/host/user/user/appdata/immich",
		"/volumes/pgdata",
		"/volumes/other",
		"/volumes/pgdata/sub",
		"/volumes/" + anonymousVolume,
		"/volumes/../etc",
		"/volumes",
	}

	vols, rest := s.volumeRoots(def, recorded)

	if len(vols) != 1 || vols[0].Subtree != "/volumes/pgdata" || vols[0].Volume.Name != "pgdata" || vols[0].Volume.Driver != "local" ||
		!maps.Equal(vols[0].Volume.Labels, def.Volumes[0].Labels) {
		t.Fatalf("volumes = %+v, want pgdata with its recorded driver and labels", vols)
	}
	want := slices.DeleteFunc(slices.Clone(recorded), func(p string) bool { return p == "/volumes/pgdata" })
	if !slices.Equal(rest, want) {
		t.Fatalf("rest = %v, want %v: nothing else may reach a view", rest, want)
	}
}

func TestAVolumeWithoutARecordIsCreatedWithDockersDefaults(t *testing.T) {
	s, _ := newVolumeViewService(t)
	def := containerDefinition{Inspect: model.Inspect{Mounts: []model.Mount{volumeMount("pgdata", "/data")}}}

	vols, _ := s.volumeRoots(def, []string{"/volumes/pgdata"})

	if len(vols) != 1 || vols[0].Volume.Name != "pgdata" || vols[0].Volume.Driver != "" {
		t.Fatalf("volumes = %+v", vols)
	}
}

func TestAnOldSnapshotOfAVolumeGoesIntoTheViewOnceHostDataNoLongerReachesIt(t *testing.T) {
	s, _ := newVolumeViewService(t)
	def := containerDefinition{Inspect: model.Inspect{Mounts: []model.Mount{volumeMount("pgdata", "/data")}}}
	old := "/host/user/var/lib/docker/volumes/pgdata/_data"

	vols, rest := s.volumeRoots(def, []string{old, "/host/user/user/appdata/immich"})
	if len(vols) != 1 || vols[0].Subtree != old || vols[0].Volume.Name != "pgdata" {
		t.Fatalf("volumes = %+v, want the old path restored into pgdata", vols)
	}
	if !slices.Equal(rest, []string{"/host/user/user/appdata/immich"}) {
		t.Fatalf("rest = %v", rest)
	}

	// A Host Data mount of Docker's data root left the volume folder alone.
	vols, _ = s.volumeRoots(def, []string{"/host/user/volumes/pgdata/_data"})
	if len(vols) != 1 || vols[0].Subtree != "/host/user/volumes/pgdata/_data" {
		t.Fatalf("volumes = %+v", vols)
	}

	// A folder that only ends the same way is not the volume.
	if vols, _ := s.volumeRoots(def, []string{"/host/user/user/_data"}); len(vols) != 0 {
		t.Fatalf("volumes = %+v", vols)
	}

	s.cfg.HostSourceRoot = "/"
	if vols, rest := s.volumeRoots(def, []string{old}); len(vols) != 0 || !slices.Equal(rest, []string{old}) {
		t.Fatalf("volumes %+v, rest %v: while Host Data reaches the volume it is restored in place", vols, rest)
	}
}

// viewEngine records the restores that run inside a view.
type viewEngine struct {
	ResticEngine
	mu       sync.Mutex
	restores []string
	roots    []string
	err      error
}

func (e *viewEngine) RestoreSubtreeTo(_ context.Context, _, snapshotID, subtree, target string, m restic.Mode) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.restores = append(e.restores, snapshotID+":"+subtree+"->"+target)
	e.roots = append(e.roots, m.Root)
	return e.err
}

func TestARestoreCreatesOnlyTheMissingVolumesFromWhatWasRecorded(t *testing.T) {
	s, docker := newVolumeViewService(t)
	docker.volumes = map[string]model.Volume{"model-cache": {Name: "model-cache", Driver: "local"}}
	pgdata := model.Volume{Name: "pgdata", Driver: "local", DriverOpts: map[string]string{"type": "nfs", "device": ":/pg"}, Labels: map[string]string{"com.docker.compose.project": "immich"}}
	vols := []backup.VolumeRestore{{Volume: model.Volume{Name: "model-cache"}, Subtree: "/volumes/model-cache"}, {Volume: pgdata, Subtree: "/volumes/pgdata"}}

	if err := (volumeRestorer{svc: s}).CreateMissing(t.Context(), vols); err != nil {
		t.Fatal(err)
	}

	if len(docker.created) != 1 || docker.created[0].Name != "pgdata" || docker.created[0].Driver != "local" ||
		!maps.Equal(docker.created[0].DriverOpts, pgdata.DriverOpts) || !maps.Equal(docker.created[0].Labels, pgdata.Labels) {
		t.Fatalf("created %+v, want pgdata alone, as recorded", docker.created)
	}
}

func TestARestoreFillsTheVolumesThroughAWritableViewAndRemovesIt(t *testing.T) {
	s, docker := newVolumeViewService(t)
	eng := &viewEngine{}
	s.engine = eng
	vols := []backup.VolumeRestore{
		{Volume: model.Volume{Name: "pgdata"}, Subtree: "/volumes/pgdata"},
		{Volume: model.Volume{Name: "model-cache"}, Subtree: "/host/user/var/lib/docker/volumes/model-cache/_data"},
	}

	if err := (volumeRestorer{svc: s}).Restore(t.Context(), "/repo", "abcd1234", vols); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(docker.writable, []bool{true}) || !slices.Equal(docker.shown[0], []string{"pgdata", "model-cache"}) {
		t.Fatalf("writable %v, volumes %v, want one writable view of both", docker.writable, docker.shown)
	}
	want := []string{
		"abcd1234:/volumes/pgdata->/volumes/pgdata",
		"abcd1234:/host/user/var/lib/docker/volumes/model-cache/_data->/volumes/model-cache",
	}
	if !slices.Equal(eng.restores, want) {
		t.Fatalf("restores = %v, want %v", eng.restores, want)
	}
	root := filepath.Join(docker.proc, "101", "root")
	for _, r := range eng.roots {
		if filepath.Clean(r) != root {
			t.Fatalf("restic ran in %q, want the view's root %q", r, root)
		}
	}
	if !slices.Equal(docker.removed, docker.started) {
		t.Fatalf("started %v, removed %v", docker.started, docker.removed)
	}
}

func TestAFailedVolumeRestoreRemovesItsView(t *testing.T) {
	s, docker := newVolumeViewService(t)
	s.engine = &viewEngine{err: errors.New("no space left on device")}

	err := (volumeRestorer{svc: s}).Restore(t.Context(), "/repo", "abcd1234", []backup.VolumeRestore{{Volume: model.Volume{Name: "pgdata"}, Subtree: "/volumes/pgdata"}})

	if err == nil {
		t.Fatal("a failed restore reported success")
	}
	if len(docker.started) != 1 || !slices.Equal(docker.removed, docker.started) {
		t.Fatalf("started %v, removed %v", docker.started, docker.removed)
	}
}

func TestAnExcludeLineInsideAVolumeOutsideHostDataReachesItsPathInTheView(t *testing.T) {
	s, _ := newVolumeViewService(t)
	in := model.Inspect{Mounts: []model.Mount{volumeMount("pgdata", "/var/lib/postgresql/data")}}

	pattern, status := s.resolveExcludeLine("/var/lib/postgresql/data/pg_wal", in)

	if pattern != "/volumes/pgdata/pg_wal" || status != "translated" {
		t.Fatalf("pattern %q, status %q", pattern, status)
	}
}

func TestThePreviewCountsALineInsideAVolumeAViewReadsAsExcluding(t *testing.T) {
	s, in, effective := mountedExcludeSvc(t)
	in.Mounts = append(in.Mounts, model.Mount{Type: "volume", Name: "jellyfin_cache", Source: namedVolume, Destination: "/cache"})
	s.volumeViewOK.Store(true)

	got := s.previewExcludes(t.Context(), []string{"/cache/transcodes"}, in, effective)

	if len(got) != 1 || got[0].Status != "translated" || !got[0].Matches || got[0].Missing {
		t.Fatalf("preview = %+v; the editor cannot look into the volume, so it must not call the line useless", got)
	}
}

// liveVolumeDocker is volumeViewDocker with one live container on it.
type liveVolumeDocker struct {
	*volumeViewDocker
	in model.Inspect
}

func (d *liveVolumeDocker) List(context.Context) ([]dockercli.ContainerInfo, error) {
	return []dockercli.ContainerInfo{{Name: strings.TrimPrefix(d.in.Name, "/")}}, nil
}

func (d *liveVolumeDocker) Inspect(context.Context, string) (model.Inspect, error) { return d.in, nil }

func TestARestoreSavesTheStateFirstWhenTheDataMovedIntoAView(t *testing.T) {
	s, docker := newVolumeViewService(t)
	s.docker = &liveVolumeDocker{volumeViewDocker: docker, in: model.Inspect{Name: "/immich", Mounts: []model.Mount{volumeMount("pgdata", "/data")}}}
	// Stored while Host Data was /, so the path lies below the mount and is
	// gone now that Host Data is /mnt.
	if _, err := s.store.UpsertTarget(store.Target{ContainerName: "immich", AppdataPaths: []string{"/host/user/var/lib/docker/volumes/pgdata/_data"}}); err != nil {
		t.Fatal(err)
	}

	why, err := s.containerNothingToSave(t.Context(), "immich")

	if err != nil || why != "" {
		t.Fatalf("why %q, err %v; the volume's state is there to be backed up through a view", why, err)
	}
}
