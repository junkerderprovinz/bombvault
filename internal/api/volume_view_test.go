package api_test

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// viewDocker is a Docker host on which BombVault can start views: each one
// shows up as a process below proc, with its folders in its root.
type viewDocker struct {
	*fakeServiceDocker
	proc     string
	mu       sync.Mutex
	pid      int
	roots    map[string]string
	started  []string
	removed  []string
	writable []bool
	shown    [][]string
	vols     map[string]model.Volume
	created  []model.Volume
}

func (d *viewDocker) start(name string, folders []string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.pid++
	dir := filepath.Join(d.proc, strconv.Itoa(100+d.pid))
	for _, f := range append([]string{""}, folders...) {
		if err := os.MkdirAll(filepath.Join(dir, "root", filepath.FromSlash(f)), 0o750); err != nil {
			return err
		}
	}
	cmdline := strings.Join([]string{"sh", "-c", "while :; do sleep 3600; done", name}, "\x00") + "\x00"
	if err := os.WriteFile(filepath.Join(dir, "cmdline"), []byte(cmdline), 0o600); err != nil {
		return err
	}
	if d.roots == nil {
		d.roots = map[string]string{}
	}
	d.roots[name] = filepath.Join(dir, "root")
	d.started = append(d.started, name)
	return nil
}

func (d *viewDocker) StartSnapView(_ context.Context, name, _ string, binds []dockercli.SnapViewBind) error {
	var folders []string
	for _, b := range binds {
		folders = append(folders, b.Target)
	}
	return d.start(name, folders)
}

func (d *viewDocker) StartVolumeView(_ context.Context, name, _ string, volumes []string, writable bool) error {
	d.mu.Lock()
	d.writable = append(d.writable, writable)
	d.shown = append(d.shown, volumes)
	d.mu.Unlock()
	folders := make([]string, len(volumes))
	for i, v := range volumes {
		folders[i] = dockercli.VolumeViewPath(v)
	}
	return d.start(name, folders)
}

func (d *viewDocker) RemoveSnapView(_ context.Context, name string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.removed = append(d.removed, name)
	return nil
}

func (d *viewDocker) SnapViewLeftovers(context.Context, string) ([]string, error) { return nil, nil }

func (d *viewDocker) Volume(_ context.Context, name string) (model.Volume, bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	v, ok := d.vols[name]
	return v, ok, nil
}

func (d *viewDocker) CreateVolume(_ context.Context, v model.Volume) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.created = append(d.created, v)
	return nil
}

// pgdataVolume is Immich's database volume, which Docker keeps below its
// own data root where a Host Data at /mnt does not reach.
var pgdataVolume = model.Volume{Name: "pgdata", Driver: "local", Labels: map[string]string{"com.docker.compose.project": "immich"}}

const pgdataSource = "/var/lib/docker/volumes/pgdata/_data"

// immichOnAView is an Immich container with its appdata under Host Data, one
// volume Host Data reaches, the database volume it does not and an anonymous
// one, on a host where BombVault enters views with enter's answer.
func immichOnAView(t *testing.T, enter error) (*api.Service, *store.Repo, *viewDocker, *fakeResticEngine, string) {
	t.Helper()
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{
		AppKey: strings.Repeat("a", 64), DataDir: dir,
		HostMountRoot: root, HostSourceRoot: root, DataRootSegments: []string{"appdata"},
	}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	appdata := root + "/appdata/immich"
	reached := root + "/system/docker/volumes/model-cache/_data"
	for _, folder := range []string{appdata, reached} {
		if err := os.MkdirAll(folder, 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, "data"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	repo := filepath.Join(dir, "backups", "containers")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := &viewDocker{
		fakeServiceDocker: &fakeServiceDocker{inspect: model.Inspect{
			Name: "/immich", Image: "ghcr.io/immich-app/immich-server:release", Running: true,
			Mounts: []model.Mount{
				{Type: "bind", Source: appdata, Destination: "/config"},
				{Type: "volume", Name: "model-cache", Source: reached, Destination: "/cache"},
				{Type: "volume", Name: "pgdata", Source: pgdataSource, Destination: "/var/lib/postgresql/data"},
				{Type: "volume", Name: anonVolume, Source: "/var/lib/docker/volumes/" + anonVolume + "/_data", Destination: "/scratch"},
			},
		}},
		proc: t.TempDir(),
		vols: map[string]model.Volume{"pgdata": pgdataVolume},
	}
	api.FakeViews(t, d.proc, enter, root)
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	return svc, st, d, eng, root
}

const anonVolume = "3f9c2a7e1b4d6058a9e7c3b1f2d4e6a8b0c2d4e6f8a0b2c4d6e8f0a2b4c6d8e0"

func lastBackupNote(t *testing.T, st *store.Repo, name string) string {
	t.Helper()
	tg, err := st.GetTargetByContainer(name)
	if err != nil {
		t.Fatal(err)
	}
	run, err := st.LastRunForTarget(tg.ID)
	if err != nil || run == nil || run.Status != "success" {
		t.Fatalf("run = %+v, %v, want a success", run, err)
	}
	return run.Error
}

func TestABackupReadsAVolumeOutsideHostDataThroughAView(t *testing.T) {
	svc, st, d, eng, root := immichOnAView(t, nil)
	if err := svc.SetExcludes(context.Background(), "immich", []string{"/var/lib/postgresql/data/pg_wal"}); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Backup(context.Background(), "immich"); err != nil {
		t.Fatal(err)
	}

	want := []string{root + "/appdata/immich", root + "/system/docker/volumes/model-cache/_data", "/volumes/pgdata"}
	if !slices.Equal(eng.lastPaths, want) {
		t.Fatalf("paths = %v, want %v: the volume Host Data reaches keeps its path, the other one joins through the view", eng.lastPaths, want)
	}
	view := d.started[len(d.started)-1]
	if filepath.Clean(eng.lastMode.Root) != d.roots[view] {
		t.Errorf("restic ran in %q, want the root of the view %s", eng.lastMode.Root, view)
	}
	if !slices.Equal(d.shown[len(d.shown)-1], []string{"pgdata"}) || d.writable[len(d.writable)-1] {
		t.Errorf("view of %v, writable %v; a backup reads its volumes read-only", d.shown, d.writable)
	}
	if !slices.Equal(d.removed, d.started) {
		t.Errorf("started %v, removed %v", d.started, d.removed)
	}
	if !slices.Contains(eng.lastExcludes, "/volumes/pgdata/pg_wal") {
		t.Errorf("excludes = %v, want the line inside the volume at its path in the view", eng.lastExcludes)
	}
	if note := lastBackupNote(t, st, "immich"); strings.Contains(note, store.NoteDataOutsideHost) {
		t.Errorf("note = %q; a volume that was backed up is not outside the backup", note)
	}

	tg, err := st.GetTargetByContainer("immich")
	if err != nil {
		t.Fatal(err)
	}
	var def struct {
		AppdataPaths []string       `json:"appdata_paths"`
		Volumes      []model.Volume `json:"volumes"`
	}
	if err := json.Unmarshal([]byte(tg.Definition), &def); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(def.AppdataPaths, "/volumes/pgdata") || slices.Contains(tg.AppdataPaths, "/volumes/pgdata") {
		t.Errorf("stored paths %v, %v; the selection stays under Host Data", def.AppdataPaths, tg.AppdataPaths)
	}
	i := slices.IndexFunc(def.Volumes, func(v model.Volume) bool { return v.Name == "pgdata" })
	if i < 0 || def.Volumes[i].Driver != "local" || !maps.Equal(def.Volumes[i].Labels, pgdataVolume.Labels) {
		t.Errorf("recorded volumes = %+v, want pgdata as Docker has it", def.Volumes)
	}
	if slices.ContainsFunc(def.Volumes, func(v model.Volume) bool { return v.Name == anonVolume }) {
		t.Errorf("recorded volumes = %+v; an anonymous volume is never created again", def.Volumes)
	}
}

func TestABackupOnAHostWithoutSysChrootKeepsTheWarningAboutAVolume(t *testing.T) {
	svc, st, _, eng, root := immichOnAView(t, syscall.EPERM)

	if _, err := svc.Backup(context.Background(), "immich"); err != nil {
		t.Fatal(err)
	}

	if want := []string{root + "/appdata/immich", root + "/system/docker/volumes/model-cache/_data"}; !slices.Equal(eng.lastPaths, want) {
		t.Fatalf("paths = %v, want %v", eng.lastPaths, want)
	}
	if eng.lastMode.Root != "" {
		t.Errorf("restic ran in %q", eng.lastMode.Root)
	}
	if got, want := lastBackupNote(t, st, "immich"), store.NoteDataOutsideHost+": "+pgdataSource; got != want {
		t.Errorf("note = %q, want %q", got, want)
	}
}

func TestTheFolderCardShowsAVolumeAViewReads(t *testing.T) {
	svc, _, _, _, _ := immichOnAView(t, nil)

	mounts, _, _, _, err := svc.ContainerMounts(context.Background(), "immich")
	if err != nil {
		t.Fatal(err)
	}
	viewed := api.MountInfo{Source: pgdataSource, Dest: "/var/lib/postgresql/data", Selected: true, ViaView: true}
	if !slices.Contains(mounts, viewed) {
		t.Fatalf("mounts = %+v, want %+v", mounts, viewed)
	}
	if i := slices.IndexFunc(mounts, func(m api.MountInfo) bool { return m.Anonymous }); i < 0 || mounts[i].ViaView {
		t.Fatalf("mounts = %+v; an anonymous volume is not read", mounts)
	}

	if err := svc.SetExcludes(context.Background(), "immich", []string{"/var/lib/postgresql/data"}); err != nil {
		t.Fatal(err)
	}
	mounts, _, _, _, err = svc.ContainerMounts(context.Background(), "immich")
	if err != nil {
		t.Fatal(err)
	}
	viewed.Selected = false
	if !slices.Contains(mounts, viewed) {
		t.Fatalf("mounts = %+v, want %+v once a line excludes it", mounts, viewed)
	}
}

func TestTheFolderCardOfAHostWithoutSysChrootShowsTheVolumeOutOfReach(t *testing.T) {
	svc, _, _, _, _ := immichOnAView(t, syscall.EPERM)

	mounts, _, _, _, err := svc.ContainerMounts(context.Background(), "immich")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(mounts, api.MountInfo{Source: pgdataSource, Dest: "/var/lib/postgresql/data"}) {
		t.Fatalf("mounts = %+v", mounts)
	}
}

func TestARestoreFillsTheContainersOwnVolumeAndLeavesAnyOtherOut(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("paths.Within only reads Linux paths")
	}
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir, HostSourceRoot: "/mnt", FlashTemplatesDir: filepath.Join(dir, "flash")}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.ContainersPath = "rest:http://127.0.0.1:8000/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	app := dir + "/appdata/immich"
	if err := os.MkdirAll(app, 0o750); err != nil {
		t.Fatal(err)
	}
	in := model.Inspect{Name: "/immich", Running: true, Config: model.Config{Image: "immich:1"}, Mounts: []model.Mount{
		{Type: "volume", Name: "pgdata", Source: pgdataSource, Destination: "/var/lib/postgresql/data"},
	}}
	def, err := json.Marshal(map[string]any{"inspect": in, "appdata_paths": []string{app}, "volumes": []model.Volume{pgdataVolume}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "immich", AppdataPaths: []string{app}, Definition: string(def)}); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111", Tags: []string{"container:immich"}, Paths: []string{app, "/volumes/pgdata", "/volumes/redis"}}}}
	d := &viewDocker{fakeServiceDocker: &fakeServiceDocker{}, proc: t.TempDir()}
	api.FakeViews(t, d.proc, nil)
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)

	if err := svc.Restore(context.Background(), "immich", "aaaa1111", true, "local", false); err != nil {
		t.Fatal(err)
	}

	if len(d.created) != 1 || d.created[0].Name != "pgdata" || !maps.Equal(d.created[0].Labels, pgdataVolume.Labels) {
		t.Errorf("created %+v, want the missing pgdata as it was recorded", d.created)
	}
	if !slices.ContainsFunc(eng.restored, func(r string) bool { return strings.HasSuffix(r, ":aaaa1111:/volumes/pgdata->/volumes/pgdata") }) {
		t.Errorf("restored %v, want pgdata through the view", eng.restored)
	}
	if slices.ContainsFunc(eng.restored, func(r string) bool { return strings.Contains(r, "redis") }) {
		t.Errorf("restored %v; a volume the container does not have stays out", eng.restored)
	}
	if !slices.Equal(d.removed, d.started) || !slices.Contains(d.writable, true) {
		t.Errorf("started %v, removed %v, writable %v", d.started, d.removed, d.writable)
	}
	if note := lastRestoreNote(t, st, "immich"); !strings.Contains(note, "/volumes/redis") {
		t.Errorf("note = %q, want the volume it left out named", note)
	}
}

func emptyFolders(t *testing.T, root string, vanish bool) {
	t.Helper()
	for _, folder := range []string{root + "/appdata/immich", root + "/system/docker/volumes/model-cache/_data"} {
		var err error
		if vanish {
			err = os.RemoveAll(folder)
		} else {
			err = os.Remove(filepath.Join(folder, "data"))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestAVolumeOutsideHostDataDoesNotHideThatTheAppdataVanished(t *testing.T) {
	svc, _, _, eng, root := immichOnAView(t, nil)
	if _, err := svc.Backup(context.Background(), "immich"); err != nil {
		t.Fatal(err)
	}
	emptyFolders(t, root, true)
	runs := len(eng.backedUp)

	if _, err := svc.Backup(context.Background(), "immich"); err == nil || !strings.Contains(err.Error(), "not reachable right now") {
		t.Fatalf("err = %v, want the refusal for folders that went away", err)
	}
	if len(eng.backedUp) != runs {
		t.Fatal("restic ran although the appdata is gone")
	}
}

func TestAVolumeOutsideHostDataDoesNotHideThatTheAppdataEmptied(t *testing.T) {
	svc, _, _, eng, root := immichOnAView(t, nil)
	emptyFolders(t, root, false)
	eng.snaps = []restic.Snapshot{{
		ID: "aaaa1111", Tags: []string{"container:immich"}, Paths: []string{root + "/appdata/immich"},
		Summary: &restic.SnapshotSummary{TotalBytesProcessed: 4096},
	}}

	if _, err := svc.Backup(context.Background(), "immich"); err == nil || !strings.Contains(err.Error(), "hold no files") {
		t.Fatalf("err = %v, want the refusal for folders that emptied", err)
	}
}

func TestAnEmptyFolderBesideAVolumeOutsideHostDataStillBacksUp(t *testing.T) {
	svc, _, _, eng, root := immichOnAView(t, nil)
	emptyFolders(t, root, false)
	eng.snaps = []restic.Snapshot{{
		ID: "aaaa1111", Tags: []string{"container:immich"},
		Paths:   []string{root + "/appdata/immich", root + "/system/docker/volumes/model-cache/_data", "/volumes/pgdata"},
		Summary: &restic.SnapshotSummary{TotalBytesProcessed: 4096},
	}}

	if _, err := svc.Backup(context.Background(), "immich"); err != nil {
		t.Fatalf("err = %v; the bytes of a backup with a volume say nothing about the folders beside it", err)
	}
}

func TestAContainerWhoseDataMovedIntoAViewKeepsBackingUp(t *testing.T) {
	svc, st, d, eng, root := immichOnAView(t, nil)
	d.inspect.Mounts = []model.Mount{{Type: "volume", Name: "pgdata", Source: pgdataSource, Destination: "/var/lib/postgresql/data"}}
	emptyFolders(t, root, true)
	// Host Data was / when the volume was last backed up, so the stored path
	// lies below the mount and is gone now that Host Data is narrower.
	if _, err := st.UpsertTarget(store.Target{ContainerName: "immich", AppdataPaths: []string{root + pgdataSource}}); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Backup(context.Background(), "immich"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(eng.lastPaths, []string{"/volumes/pgdata"}) {
		t.Fatalf("paths = %v", eng.lastPaths)
	}
}
