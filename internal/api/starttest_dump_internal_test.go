package api

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// dumpLoadDocker runs the copies of a start test and answers for the database
// in them. The probes answer in turn and the last one stays.
type dumpLoadDocker struct {
	*startTestDocker
	probes    []string
	importRC  int
	importErr string
	fed       string
	execs     []string
	atStart   map[string]string
	// hostFolder is the folder of a bind as this process sees it.
	hostFolder func(bind string) string
}

func (d *dumpLoadDocker) StartIsolated(ctx context.Context, spec dockercli.IsolatedSpec) error {
	if spec.Network == "" {
		d.atStart = filesOf(d.hostFolder(spec.Binds[len(spec.Binds)-1]))
	}
	return d.startTestDocker.StartIsolated(ctx, spec)
}

func (d *dumpLoadDocker) ExecOutput(_ context.Context, name string, cmd []string, _ int) (string, int, error) {
	kind := strings.TrimPrefix(cmd[len(cmd)-1], "bombvault-dbdump-")
	d.execs = append(d.execs, kind+" "+name)
	if kind != "probe" {
		return "", 0, nil
	}
	out := d.probes[0]
	if len(d.probes) > 1 {
		d.probes = d.probes[1:]
	}
	return out, 0, nil
}

func (d *dumpLoadDocker) ExecStdin(_ context.Context, name string, _ []string, in io.Reader, _ int) (string, int, error) {
	data, err := io.ReadAll(in)
	d.execs = append(d.execs, "import "+name)
	d.fed = string(data)
	return d.importErr, d.importRC, err
}

func filesOf(dir string) map[string]string {
	out := map[string]string{}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		data, _ := os.ReadFile(filepath.Join(dir, e.Name())) //nolint:gosec // G304: a file of the test
		out[e.Name()] = string(data)
	}
	return out
}

type dumpLoadEngine struct {
	*startTestEngine
	snaps []restic.Snapshot
	raw   string
	files map[string]string
}

func (e *dumpLoadEngine) Snapshots(context.Context, string, restic.Mode) ([]restic.Snapshot, error) {
	return e.snaps, nil
}

func (e *dumpLoadEngine) DumpRaw(_ context.Context, _, id, path string, w io.Writer, _ restic.Mode) error {
	_, err := io.WriteString(w, e.raw+" "+id+" "+path)
	return err
}

func (e *dumpLoadEngine) RestoreAll(ctx context.Context, repo, id, target string, m restic.Mode, inc ...string) error {
	for name, content := range e.files {
		p := filepath.Join(target, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			return err
		}
	}
	return e.startTestEngine.RestoreAll(ctx, repo, id, target, m, inc...)
}

const pgProbe = "bombvault-dbdump-version pg_dumpall (PostgreSQL) 17.2\nbombvault-dbdump-db postgres\n"

func databaseRecipe(image, dataDir string, cmd ...string) model.Inspect {
	return model.Inspect{
		Name:   "/whoami",
		Config: model.Config{Image: image, Cmd: cmd},
		HostConfig: model.HostConfig{
			Binds:       []string{"/mnt/appdata/whoami/conf:/etc/db", "/mnt/appdata/whoami/data:" + dataDir, "/mnt/appdata/whoami/init:/docker-entrypoint-initdb.d"},
			NetworkMode: "bridge",
		},
		Mounts: []model.Mount{{Type: "bind", Source: "/mnt/appdata/whoami/data", Destination: dataDir}},
	}
}

// newDumpLoad sets up a container whose copy comes up healthy and that has one
// dump with the given tags.
func newDumpLoad(t *testing.T, in model.Inspect, file string, tags ...string) (*Service, store.Target, *dumpLoadDocker, *dumpLoadEngine) {
	t.Helper()
	d := &dumpLoadDocker{startTestDocker: &startTestDocker{states: []dockercli.IsolatedState{{Running: true, Health: "healthy"}}}}
	s, tg, eng := newStartTestService(t, d.startTestDocker, in)
	snap := dumpSnapshot(importDumpID, importDumpTime, 13)
	snap.Tags = append([]string{"dbdump:whoami"}, tags...)
	snap.Paths = []string{"/dbdump/whoami" + file}
	le := &dumpLoadEngine{startTestEngine: eng, snaps: []restic.Snapshot{snap}, raw: "dump"}
	s.docker, s.engine = d, le
	s.dbDumpChown = func(*os.File, int, int) error { return nil }
	repo := filepath.Join(s.cfg.HostMountRoot, "backups", "containers")
	if err := os.MkdirAll(repo, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	d.hostFolder = func(bind string) string {
		p, _ := s.toContainerPath(bind[:strings.LastIndex(bind, ":")])
		return p
	}
	return s, tg, d, le
}

func TestStartTestLoadsTheNewestDumpIntoAnEmptyDatabase(t *testing.T) {
	s, tg, d, _ := newDumpLoad(t, databaseRecipe("postgres:17", "/var/lib/postgresql/data"), ".sql",
		"dbengine:postgres", "dbversion:17.2", "dbname:postgres", "dbname:shop", "dbitems:3")
	d.probes = []string{pgProbe, pgProbe + "bombvault-dbdump-db shop\nbombvault-dbdump-items 3\n"}

	rec, err := s.RunStartTest(context.Background(), tg.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !rec.OK || rec.DumpID != importDumpID || rec.Method != "health" {
		t.Fatalf("start test = %+v, want a pass that names the dump", rec)
	}
	if len(d.started) != 2 {
		t.Fatalf("started %d copies, want the app and the empty database", len(d.started))
	}
	spec := d.started[1]
	if spec.Network != "" || spec.From.Config.Image != "postgres:17" || spec.MemoryBytes == 0 {
		t.Errorf("the database ran as %+v, want the same image without a network and with limits", spec)
	}
	if len(spec.Binds) != 2 || !strings.HasSuffix(spec.Binds[0], ":/etc/db") || !strings.HasSuffix(spec.Binds[1], ":/var/lib/postgresql/data") {
		t.Errorf("binds = %q, want the config and the data folder", spec.Binds)
	}
	if len(d.atStart) != 0 {
		t.Errorf("the database started on %v, want an empty folder", d.atStart)
	}
	if want := "dump " + importDumpID + " /dbdump/whoami.sql"; d.fed != want {
		t.Errorf("the import was fed %q, want %q", d.fed, want)
	}
	for _, c := range d.started {
		if !slices.Contains(d.removedC, c.Name) {
			t.Errorf("%s was not removed", c.Name)
		}
	}
	left, _ := os.ReadDir(filepath.Join(s.cfg.HostMountRoot, "restore"))
	if len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestStartTestSaysWhatADumpDidNotLoad(t *testing.T) {
	tags := []string{"dbengine:postgres", "dbversion:17.2", "dbname:postgres", "dbname:shop", "dbname:blog", "dbitems:3"}
	for _, tc := range []struct {
		name, after, stderr, want string
		exit                      int
	}{
		{"databases are missing", pgProbe + "bombvault-dbdump-items 3\n", "", "the databases shop, blog are missing", 0},
		{"no table arrived", pgProbe + "bombvault-dbdump-db shop\nbombvault-dbdump-db blog\nbombvault-dbdump-items 0\n", "", "none of its 3 tables arrived", 0},
		{"the import tool failed", pgProbe, "secret row", "the import tool ended with exit code 3", 3},
		{"the import reported errors", pgProbe + "bombvault-dbdump-db shop\nbombvault-dbdump-db blog\nbombvault-dbdump-items 3\n",
			"ERROR:  database \"template_postgis\" already exists\nERROR:  syntax error\nERROR:  secret row\n", "the import tool reported 2 errors", 0},
		{"another major version", "bombvault-dbdump-version pg_dumpall (PostgreSQL) 16.1\n", "", "it comes from version 17.2, which version 16.1 cannot read", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, tg, d, _ := newDumpLoad(t, databaseRecipe("postgres:17", "/var/lib/postgresql/data"), ".sql", tags...)
			d.probes = []string{pgProbe, tc.after}
			if strings.Contains(tc.name, "version") {
				d.probes = []string{tc.after}
			}
			d.importRC, d.importErr = tc.exit, tc.stderr
			rec, err := s.RunStartTest(context.Background(), tg.ID)
			if err != nil {
				t.Fatal(err)
			}
			if rec.OK || rec.DumpID != importDumpID {
				t.Fatalf("start test = %+v, want a failure that names the dump", rec)
			}
			if want := "its newest database dump did not load: " + tc.want; rec.Detail != want {
				t.Errorf("detail = %q, want %q", rec.Detail, want)
			}
		})
	}
}

func TestStartTestGivesRedisItsDumpAtStart(t *testing.T) {
	s, tg, d, eng := newDumpLoad(t, databaseRecipe("redis:8", "/data", "redis-server", "/data/redis.conf"), ".rdb",
		"dbengine:redis", "dbversion:8.0.1", "dbitems:3")
	eng.files = map[string]string{}
	base := strings.TrimPrefix(filepath.ToSlash(s.cfg.HostMountRoot), filepath.VolumeName(s.cfg.HostMountRoot))
	if base == filepath.ToSlash(s.cfg.HostMountRoot) {
		eng.files[base+"/appdata/whoami/data/redis.conf"] = "appendonly yes\n"
	}
	d.probes = []string{redisProbe("9", "1"), redisProbe("3", "1")}

	rec, err := s.RunStartTest(context.Background(), tg.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !rec.OK || rec.DumpID != importDumpID {
		t.Fatalf("start test = %+v, want a pass", rec)
	}
	if want := "dump " + importDumpID + " /dbdump/whoami.rdb"; d.atStart["appendonly.aof"] != want {
		t.Errorf("at start the data folder held %v, want the dump as the append-only file", d.atStart)
	}
	if len(eng.files) > 0 && d.atStart["redis.conf"] == "" {
		t.Errorf("at start the data folder held %v, want the config file too", d.atStart)
	}
	if want := "probe " + d.started[0].Name; !slices.Contains(d.execs, want) {
		t.Errorf("execs = %q, want the running copy asked where it reads its data", d.execs)
	}
}

func TestStartTestSkipsADumpItCannotUse(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(s *Service, tg store.Target, eng *dumpLoadEngine)
	}{
		{"there is none", func(_ *Service, _ store.Target, eng *dumpLoadEngine) { eng.snaps = nil }},
		{"it comes from another kind of database", func(_ *Service, _ store.Target, eng *dumpLoadEngine) {
			eng.snaps[0].Tags = slices.Concat(eng.snaps[0].Tags, []string{"dbengine:mysql"})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, tg, d, eng := newDumpLoad(t, databaseRecipe("postgres:17", "/var/lib/postgresql/data"), ".sql", "dbengine:postgres")
			tc.edit(s, tg, eng)
			rec, err := s.RunStartTest(context.Background(), tg.ID)
			if err != nil {
				t.Fatal(err)
			}
			if !rec.OK || rec.DumpID != "" || len(d.started) != 1 {
				t.Errorf("start test = %+v with %d copies, want the app alone", rec, len(d.started))
			}
		})
	}
}

func TestStartTestLoadsNoDumpOfAnAppThatDidNotComeUp(t *testing.T) {
	s, tg, d, _ := newDumpLoad(t, databaseRecipe("postgres:17", "/var/lib/postgresql/data"), ".sql", "dbengine:postgres")
	d.states = []dockercli.IsolatedState{{Running: false, ExitCode: 3}}
	rec, err := s.RunStartTest(context.Background(), tg.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rec.OK || rec.DumpID != "" || len(d.started) != 1 {
		t.Errorf("start test = %+v with %d copies, want only the app's own failure", rec, len(d.started))
	}
}

func TestStartTestReportsADatabaseThatStopsBeforeTheImport(t *testing.T) {
	every, limit := dbImportReadyEvery, dbImportReadyFor
	dbImportReadyEvery, dbImportReadyFor = time.Millisecond, 5*time.Millisecond
	t.Cleanup(func() { dbImportReadyEvery, dbImportReadyFor = every, limit })
	s, tg, d, _ := newDumpLoad(t, databaseRecipe("postgres:17", "/var/lib/postgresql/data"), ".sql", "dbengine:postgres")
	d.states = []dockercli.IsolatedState{{Running: true, Health: "healthy"}, {Running: false, ExitCode: 1}}
	s.docker = notReadyDocker{d}
	rec, err := s.RunStartTest(context.Background(), tg.ID)
	if err != nil {
		t.Fatal(err)
	}
	if want := "its newest database dump did not load: the empty database did not come up: it stopped with exit code 1"; rec.Detail != want {
		t.Errorf("detail = %q, want %q", rec.Detail, want)
	}
}

type notReadyDocker struct{ *dumpLoadDocker }

func (notReadyDocker) ExecOutput(context.Context, string, []string, int) (string, int, error) {
	return "", 1, nil
}

func TestTheStartTestNoticeSaysThatADumpDidNotLoad(t *testing.T) {
	dump := startTestFailureText(store.StartTest{Container: "pg", DumpID: importDumpID, Detail: "its newest database dump did not load: the database shop is missing"})
	if want := "The start test of pg failed: its newest database dump did not load: the database shop is missing."; dump != want {
		t.Errorf("text = %q, want %q", dump, want)
	}
	app := startTestFailureText(store.StartTest{Container: "pg", Detail: "it stopped with exit code 1"})
	if want := "The start test of pg failed: a copy restored from its backup did not come up (it stopped with exit code 1)."; app != want {
		t.Errorf("text = %q, want %q", app, want)
	}
}
