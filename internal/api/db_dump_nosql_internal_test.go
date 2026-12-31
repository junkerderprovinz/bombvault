package api

import (
	"context"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/dbdump"
	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestDumpFilesCarryTheirEnginesExtension(t *testing.T) {
	svc := serviceWithContainersRepo(t, &httpDumpEngine{})
	for image, want := range map[string]string{
		"postgres:17": "/dbdump/db.sql", "mongo:8": "/dbdump/db.archive",
		"redis:8": "/dbdump/db.rdb", "valkey/valkey:8": "/dbdump/db.rdb",
	} {
		plan := svc.dbDumpPlanFor(store.Settings{DBDumpsEnabled: true}, store.Target{}, "db",
			model.Inspect{Running: true, Config: model.Config{Image: image}})
		if plan == nil || plan.StdinPath != want {
			t.Errorf("plan of %s = %+v, want the path %s", image, plan, want)
		}
	}
	view := DBDumpView{ID: "3f9c2a1be0d4aaaa", Time: "2026-09-17T02:14:03Z", Engine: "redis"}
	if got, want := DBDumpDownloadName("cache", view, true), "cache-20260917-021403-3f9c2a1b.rdb.gz"; got != want {
		t.Errorf("download name = %q, want %q", got, want)
	}
}

// keyValueDocker answers like a Redis container: the probe answers in turn, and
// so does the readiness check. The last answer stays.
type keyValueDocker struct {
	*importFakeDocker
	probes []string
	ready  []int
	envs   map[string][]string
}

func (d *keyValueDocker) ExecOutput(ctx context.Context, name string, cmd []string, limit int) (string, int, error) {
	kind := cmd[len(cmd)-1]
	d.envs[kind] = dockercli.ExecEnv(ctx)
	if kind == "bombvault-dbdump-probe" && len(d.probes) > 0 {
		d.probeOut = d.probes[0]
		d.probes = d.probes[1:]
	}
	if kind == "bombvault-dbdump-ready" && len(d.ready) > 0 {
		d.readyExit = d.ready[0]
		d.ready = d.ready[1:]
	}
	return d.importFakeDocker.ExecOutput(ctx, name, cmd, limit)
}

func redisProbe(keys, aof string, extra ...string) string {
	return "bombvault-dbdump-version redis_version:8.0.1\nbombvault-dbdump-items " + keys +
		"\nbombvault-dbdump-set aof " + aof + "\nbombvault-dbdump-set dir /data\n" + strings.Join(extra, "\n") + "\n"
}

// redisRig turns the import rig into a Redis container with a password and a
// config file in its data folder.
func redisRig(t *testing.T) (*importRig, *keyValueDocker) {
	t.Helper()
	rig := newImportRig(t)
	rig.dock.inspect.Config = model.Config{Image: "redis:8", Cmd: []string{"redis-server", "/data/redis.conf", "--requirepass", "pw"}}
	rig.dock.inspect.Mounts = []model.Mount{{Source: "/data/pg", Destination: "/data"}}
	rig.eng.raw = []byte("REDIS0012 new")
	snap := dumpSnapshot(importDumpID, importDumpTime, 13, "dbengine:redis", "dbversion:8.0.1", "dbitems:3")
	snap.Paths = []string{"/dbdump/pg.rdb"}
	rig.eng.snaps = []restic.Snapshot{snap}
	for name, content := range map[string]string{"redis.conf": "save 60 1\n", "dump.rdb": "REDIS0012 old"} {
		if err := os.WriteFile(filepath.Join(rig.dataDir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dock := &keyValueDocker{importFakeDocker: rig.dock, envs: map[string][]string{}}
	rig.svc.docker = dock
	return rig, dock
}

func (r *importRig) importNow(t *testing.T) store.Run {
	t.Helper()
	started, err := r.svc.StartImportDBDump(context.Background(), "pg", "local", importDumpID)
	if err != nil || !started {
		t.Fatalf("started=%v err=%v", started, err)
	}
	waitForDetachedRun(t, r.svc)
	runs := runsOfKind(t, r.svc.store, "dbimport")
	if len(runs) != 1 {
		t.Fatalf("runs = %+v, want one import", runs)
	}
	return runs[0]
}

func TestRedisImportPutsTheFileWhereTheServerReadsIt(t *testing.T) {
	for _, tc := range []struct{ name, aof, file string }{
		{"snapshots only", "0", "dump.rdb"},
		{"with an append-only file, which wins at start-up", "1", "appendonly.aof"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rig, dock := redisRig(t)
			dock.probes = []string{redisProbe("9", tc.aof), redisProbe("3", tc.aof)}
			var atStart []string
			var loaded string
			dock.onStart = func() {
				atStart = entryNames(t, rig.dataDir)
				data, _ := os.ReadFile(filepath.Join(rig.dataDir, tc.file))
				loaded = string(data)
			}

			run := rig.importNow(t)
			if run.Status != "success" || !strings.HasPrefix(run.Error, store.NoteDBImportKeptOld+": ") {
				t.Fatalf("run = %+v, want a success that names the kept folder", run)
			}
			want := []string{tc.file, "redis.conf"}
			if !slices.Equal(atStart, want) {
				t.Errorf("at start the data folder held %v, want %v", atStart, want)
			}
			if loaded != "REDIS0012 new" {
				t.Errorf("%s held %q, want the dump", tc.file, loaded)
			}
			if strings.Contains(strings.Join(dock.calls, " "), "import:") {
				t.Errorf("calls = %q, want no client import", dock.calls)
			}
			if env := dock.envs["bombvault-dbdump-ready"]; !slices.Contains(env, "BV_SERVER_PASSWORD=pw") {
				t.Errorf("the readiness check ran with %q, want the server's password", env)
			}
		})
	}
}

func TestRedisImportWaitsWhileTheServerLoads(t *testing.T) {
	every, limit := dbImportReadyEvery, dbImportReadyFor
	dbImportReadyEvery, dbImportReadyFor = 20*time.Millisecond, 50*time.Millisecond
	t.Cleanup(func() { dbImportReadyEvery, dbImportReadyFor = every, limit })

	rig, dock := redisRig(t)
	dock.probes = []string{redisProbe("9", "0"), redisProbe("3", "0")}
	dock.ready = append(slices.Repeat([]int{75}, 10), 0)
	if run := rig.importNow(t); run.Status != "success" {
		t.Errorf("run = %+v, want the import to outwait the loading", run)
	}
}

func TestRedisImportGoesBackWhenNothingArrived(t *testing.T) {
	rig, dock := redisRig(t)
	dock.probes = []string{redisProbe("9", "0"), redisProbe("0", "0")}
	run := rig.importNow(t)
	if run.Status != "failed" || !strings.HasPrefix(run.Error, store.ReasonDBImportPrepare) {
		t.Fatalf("run = %+v, want a failure before the import", run)
	}
	if data, _ := os.ReadFile(filepath.Join(rig.dataDir, "dump.rdb")); string(data) != "REDIS0012 old" {
		t.Errorf("dump.rdb = %q, want the old data back", data)
	}
}

func TestRedisImportAcceptsADumpWhoseKeysAllExpired(t *testing.T) {
	rig, dock := redisRig(t)
	dock.probes = []string{redisProbe("9", "0"), redisProbe("0", "0", "bombvault-dbdump-set expired 3")}
	if run := rig.importNow(t); run.Status != "success" {
		t.Errorf("run = %+v, want a success", run)
	}
}

func TestImportRefusesWhatItCannotPutBack(t *testing.T) {
	mongo := func(rig *importRig, probe string) {
		rig.dock.inspect.Config = model.Config{Image: "mongo:8"}
		rig.dock.inspect.Mounts = []model.Mount{{Source: "/data/pg", Destination: "/data/db"}}
		rig.eng.snaps[0].Paths = []string{"/dbdump/pg.archive"}
		rig.eng.snaps[0].Tags = append(rig.eng.snaps[0].Tags[:2:2], "dbengine:mongodb", "dbversion:8.0.4")
		rig.dock.probeOut = "bombvault-dbdump-version db version v8.0.4\n" + probe
	}
	for _, tc := range []struct {
		name, want string
		prepare    func(rig *importRig)
	}{
		{"a server that does not answer", "noAnswer", func(rig *importRig) { rig.dock.probeOut = "" }},
		{"a data folder set to a place outside the mount", "noDataMount", func(rig *importRig) {
			rig.dock.probeOut = redisProbe("9", "0", "bombvault-dbdump-set dir /srv/redis")
		}},
		{"a replica set with other members", "replicaSet", func(rig *importRig) {
			mongo(rig, "bombvault-dbdump-items 4\nbombvault-dbdump-set members 3\n")
		}},
		{"a MongoDB that refuses the login", "noAnswer", func(rig *importRig) { mongo(rig, "") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rig, _ := redisRig(t)
			tc.prepare(rig)
			_, err := rig.svc.StartImportDBDump(context.Background(), "pg", "local", importDumpID)
			var refusal *importRefusal
			if !errors.As(err, &refusal) || refusal.code != tc.want {
				t.Errorf("err = %v, want a refusal with the id %q", err, tc.want)
			}
			if strings.Contains(strings.Join(rig.dock.calls, " "), "stop:") {
				t.Errorf("calls = %q, want the container untouched", rig.dock.calls)
			}
		})
	}
}

func TestMongoDBImportSetsAReplicaSetOfOneUpAgain(t *testing.T) {
	rig, dock := redisRig(t)
	rig.dock.inspect.Config = model.Config{Image: "mongo:8", Cmd: []string{"mongod", "--replSet", "rs0"}}
	rig.dock.inspect.Mounts = []model.Mount{{Source: "/data/pg", Destination: "/data/db"}}
	rig.eng.snaps[0].Paths = []string{"/dbdump/pg.archive"}
	rig.eng.snaps[0].Tags = append(rig.eng.snaps[0].Tags[:2:2], "dbengine:mongodb", "dbversion:8.0.4")
	rig.dock.probeOut = "bombvault-dbdump-version db version v8.0.4\nbombvault-dbdump-items 4\n" +
		"bombvault-dbdump-set members 1\nbombvault-dbdump-set host mongo:27017\n"
	rig.dock.tail = "4 document(s) restored successfully. 2 document(s) failed to restore.\n"

	run := rig.importNow(t)
	if run.Status != "success" || !strings.HasPrefix(run.Error, store.NoteDBImportErrors+": 2") {
		t.Errorf("run = %+v, want a success that counts the two documents", run)
	}
	if rig.dock.fed != "REDIS0012 new" {
		t.Errorf("the import was fed %q, want the dump", rig.dock.fed)
	}
	if env := dock.envs["bombvault-dbdump-ready"]; !slices.Contains(env, "BV_REPLICA_HOST=mongo:27017") {
		t.Errorf("the readiness check ran with %q, want the member the set had", env)
	}
}

func TestDumpDownloadNamesTheEnginesFile(t *testing.T) {
	rig, _ := redisRig(t)
	w := httptest.NewRecorder()
	dumpHandler(rig.svc).handleDownloadDBDump(w, dumpDownloadRequest("pg", importDumpID, ""))
	if got := w.Header().Get("Content-Disposition"); !strings.Contains(got, "-3f9c2a1b.rdb\"") {
		t.Errorf("Content-Disposition = %q, want an .rdb file", got)
	}
	if got := w.Header().Get("Content-Type"); got != "application/octet-stream" {
		t.Errorf("Content-Type = %q, want application/octet-stream", got)
	}
	if rig.eng.dumpedPath != "/dbdump/pg.rdb" {
		t.Errorf("read %q from the snapshot, want /dbdump/pg.rdb", rig.eng.dumpedPath)
	}
}

func TestDumpProbeTagsCountWhatTheServerHolds(t *testing.T) {
	dock := &dumpFakeDocker{probeOut: redisProbe("7", "0")}
	tags := dumpAdapter(&dumpFakeEngine{}, dock).probeTags(context.Background(), "redis")
	if !slices.Contains(tags, "dbitems:7") {
		t.Errorf("tags = %q, want dbitems:7", tags)
	}
}

func TestALoadFileStaysInTheDataFolder(t *testing.T) {
	for _, name := range []string{"../dump.rdb", "/etc/cron.d/dump", "sub/dump.rdb", "..", "."} {
		for _, settings := range []map[string]string{
			{"dir": "/data", "dbfilename": name},
			{"dir": "/data", "aof": "1", "appendfilename": name},
		} {
			if f, ok := loadFileOf(dbdump.EngineRedis, settings); ok {
				t.Errorf("settings %v: took %+v", settings, f)
			}
		}
	}
}
