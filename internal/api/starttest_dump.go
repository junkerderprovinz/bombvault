package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/dbdump"
	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// initScripts is where the official SQL and MongoDB images look for scripts
// that fill a new database.
const initScripts = "/docker-entrypoint-initdb.d"

// startTestDump is the dump a start test loads once the app's own copy came
// up, staged in sandbox. readErr is why the repository did not give it out.
type startTestDump struct {
	snap    dbDumpSnapshot
	engine  dbdump.Engine
	env     []string
	sandbox string
	readErr error
	// version and load come from the app's running copy.
	version string
	load    loadFile
}

func (d *startTestDump) file() string { return filepath.Join(d.sandbox, "dump") }

func (d *startTestDump) writeTo(w io.Writer) error {
	f, err := os.Open(d.file())
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	_, err = io.Copy(w, f)
	return err
}

// stageStartTestDump copies the newest usable dump of the app into sandbox, so
// the load does not need the repository. It returns nil when there is none.
func (s *Service) stageStartTestDump(ctx context.Context, settings store.Settings, app startTestCopy, engine dbdump.Engine, sandbox string) (*startTestDump, error) {
	name := app.target.ContainerName
	dumps, src, err := s.dbDumpsOf(ctx, settings, name, "local")
	if err != nil {
		return nil, startTestSetupError{fmt.Errorf("list the database dumps of %s: %w", name, err)}
	}
	i := slices.IndexFunc(dumps, func(d dbDumpSnapshot) bool { return !d.view.Damaged && d.view.Engine == string(engine) })
	if i < 0 {
		return nil, nil
	}
	d := &startTestDump{snap: dumps[i], engine: engine, env: serverEnvOf(engine, app.def.Inspect), sandbox: sandbox}
	// The database loaded from the dump takes about as much room again.
	want := 2 * d.snap.view.Bytes
	if free, err := s.diskFreeFn()(sandbox); err == nil && want > 0 && uint64(want) > free { //nolint:gosec // G115: want is positive here
		return nil, startTestSetupError{fmt.Errorf("not enough free space in the restore folder: loading the database dump of %s needs %d bytes, %d are free", name, want, free)}
	}
	rctx, cancel := context.WithTimeout(ctx, restoreTimeout)
	defer cancel()
	d.readErr = s.retryAfterUnlock(rctx, src.repo, src.mode, func() error {
		return writeFileFrom(d.file(), func(w io.Writer) error {
			return s.engine.DumpRaw(rctx, src.repo, d.snap.view.ID, d.snap.path(name), w, src.mode)
		})
	})
	return d, ctx.Err()
}

func writeFileFrom(name string, write func(io.Writer) error) error {
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600) //nolint:gosec // G304: a file in the start test's own sandbox
	if err != nil {
		return err
	}
	return errors.Join(write(f), f.Close())
}

// askRunningCopy reads from the app's running copy what loading a dump into a
// server without data needs to know. It reports false when the server does not
// say, because then a failed load would prove nothing about the dump.
func (s *Service) askRunningCopy(ctx context.Context, container string, d *startTestDump) bool {
	if d.engine.LoadsAtStart() {
		if err := s.waitDatabaseReady(ctx, d.engine, container, d.env, nil); err != nil {
			return false
		}
	} else if d.engine != dbdump.EngineMongoDB {
		return true
	}
	p := s.probeDatabase(ctx, container, container, d.engine, d.env)
	d.version = p.Version
	if d.engine.LoadsAtStart() {
		var ok bool
		d.load, ok = loadFileOf(d.engine, p.Settings)
		return ok && p.Items != nil
	}
	// The set's own member names lead nowhere without a network.
	if _, port, err := net.SplitHostPort(p.Settings["host"]); err == nil {
		d.env = append(d.env, dbdump.ReplicaHostEnv(net.JoinHostPort("127.0.0.1", port)))
		return true
	}
	return p.Items != nil
}

// loadStartTestDump starts the app's image once more, without data and without
// a network, loads the dump and looks whether it arrived. spec is the app's own
// copy and restored the sandbox with its files.
func (s *Service) loadStartTestDump(ctx context.Context, host dockercli.StartTestHost, spec dockercli.IsolatedSpec, def containerDefinition, restored string, d *startTestDump) error {
	if d.readErr != nil {
		return errors.New("it could not be read from the repository")
	}
	dest, err := s.emptyDataDir(spec.From.Config.Env, dumpMounts(spec.From), restored, d)
	if err != nil {
		return startTestSetupError{fmt.Errorf("prepare the empty database: %w", err)}
	}
	spec.Network, spec.Aliases = "", nil
	spec.Binds = append(s.startTestBinds(def, restored, dest, initScripts), s.toHostPath(path.Join(d.sandbox, "data"))+":"+dest)

	defer func() {
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), startTestCleanup)
		defer cancel()
		if err := host.RemoveTestContainer(cctx, spec.Name); err != nil {
			log.Printf("api: start test: remove copy %s: %v", spec.Name, err) //nolint:gosec // G706: a name of this start test
		}
	}()
	if err := host.StartIsolated(ctx, spec); err != nil {
		return fmt.Errorf("the empty database did not start: %w", err)
	}
	stopped := func(ctx context.Context) error {
		if st, err := host.IsolatedState(ctx, spec.Name); err == nil && !st.Running {
			return exitReason(st)
		}
		return nil
	}
	if err := s.waitDatabaseReady(ctx, d.engine, spec.Name, d.env, stopped); err != nil {
		return fmt.Errorf("the empty database did not come up: %w", err)
	}
	if !d.engine.LoadsAtStart() {
		if err := s.importStartTestDump(ctx, spec, d); err != nil {
			return err
		}
	}
	return dumpArrived(d, s.probeDatabase(ctx, spec.Name, spec.Name, d.engine, d.env))
}

// emptyDataDir creates the data folder of the empty database with the owner and
// mode of the restored one, and returns where the server expects it. A server
// that reads its dump at start-up finds it there already.
func (s *Service) emptyDataDir(env []string, mounts []dbdump.Mount, restored string, d *startTestDump) (string, error) {
	dest := d.engine.DataDirs(env)[0]
	dir := path.Join(d.sandbox, "data")
	old := ""
	if m, ok := dbdump.DataMount(d.engine, env, mounts); ok {
		dest = m.Destination
		if cp, reachable := s.toContainerPath(m.Source); reachable && !throughSymlink(restored, path.Join(restored, cp)) {
			old = path.Join(restored, cp)
		}
	}
	if info, err := os.Stat(old); err == nil && info.IsDir() {
		if err := recreateDataDir(dir, info, s.dbDumpChownFn()); err != nil {
			return "", err
		}
	} else {
		old = ""
		if err := os.Mkdir(dir, 0o750); err != nil {
			return "", err
		}
		// Whatever account the image runs as has to be able to write here.
		if err := os.Chmod(dir, 0o777); err != nil { //nolint:gosec // G302: the sandbox around it is closed to everybody else
			return "", err
		}
	}
	if !d.engine.LoadsAtStart() {
		return dest, nil
	}
	if old != "" {
		if err := copyServerConfig(old, dir); err != nil {
			return "", err
		}
	}
	return dest, s.writeLoadFile(dir, d.load, d.writeTo)
}

// importStartTestDump feeds the staged dump to the import a restore would run.
// What the tool wrote stays out of the error, because it can quote rows.
func (s *Service) importStartTestDump(ctx context.Context, spec dockercli.IsolatedSpec, d *startTestDump) error {
	version := d.version
	if version == "" {
		version = s.probeDatabase(ctx, spec.Name, spec.Name, d.engine, d.env).Version
	}
	if !dbdump.VersionMajorOK(d.engine, d.snap.view.Version, version) {
		return fmt.Errorf("it comes from version %s, which version %s cannot read", d.snap.view.Version, version)
	}
	limit := dbDumpMaxRuntime()
	ictx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	res := s.runDBImport(ictx, spec.Name, d.engine, d.env, d.writeTo)
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case ictx.Err() != nil:
		return fmt.Errorf("the import did not finish within %s", limit)
	case res.execErr != nil:
		return errors.New("the import tool could not run")
	case res.exit != 0:
		return fmt.Errorf("the import tool ended with exit code %d", res.exit)
	case res.readErr != nil:
		return errors.New("the import ended before the whole dump was read")
	}
	// An image may set up more than a bare database, and what is there already
	// did not get lost.
	lines := slices.DeleteFunc(strings.Split(res.tail, "\n"), func(l string) bool { return strings.Contains(l, "already exists") })
	if n := dbdump.CountImportErrors(d.engine, strings.Join(lines, "\n"), "", ""); n == 1 {
		return errors.New("the import tool reported an error")
	} else if n > 1 {
		return fmt.Errorf("the import tool reported %d errors", n)
	}
	return nil
}

// dumpArrived compares what the loaded server holds with what the dump's tags
// say it was taken from.
func dumpArrived(d *startTestDump, got dbdump.Probe) error {
	if got.Items == nil && len(got.Databases) == 0 {
		return errors.New("the database did not answer afterwards")
	}
	var missing []string
	if !d.engine.LoadsAtStart() && got.Dropped == 0 {
		missing = slices.DeleteFunc(slices.Clone(d.snap.view.Databases), func(db string) bool { return slices.Contains(got.Databases, db) })
	}
	switch len(missing) {
	case 0:
	case 1:
		return fmt.Errorf("the database %s is missing", missing[0])
	default:
		return fmt.Errorf("the databases %s are missing", strings.Join(missing, ", "))
	}
	if d.snap.items == nil || *d.snap.items == 0 || got.Items == nil || keysArrived(got) {
		return nil
	}
	return fmt.Errorf("none of its %d %s arrived", *d.snap.items, itemWord(d.engine))
}

// itemWord is what the probe of an engine counts.
func itemWord(e dbdump.Engine) string {
	switch {
	case e.LoadsAtStart():
		return "keys"
	case e == dbdump.EngineMongoDB:
		return "collections"
	}
	return "tables"
}
