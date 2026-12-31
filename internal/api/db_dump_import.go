package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/compose"
	"github.com/junkerderprovinz/bombvault/internal/dbdump"
	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// The reason ids a refused import carries to the dump list, which turns each
// one into its own sentence.
const (
	importRefusedBusy           = "busy"
	importRefusedNotRunning     = "notRunning"
	importRefusedEngineMismatch = "engineMismatch"
	importRefusedNoDataMount    = "noDataMount"
	importRefusedVersion        = "version"
	importRefusedDamaged        = "damaged"
	importRefusedNotADump       = "notADump"
	importRefusedNoAnswer       = "noAnswer"
	importRefusedReplicaSet     = "replicaSet"
)

const (
	// dbImportStopTimeout is the stop timeout a backup gives a container.
	dbImportStopTimeout = 30 * time.Second
	dbImportStderrTail  = 64 << 10
	dbImportStamp       = "20060102-150405"
	// dbImportKept follows the data folder's own name in the name of the
	// folder an import keeps the previous data in.
	dbImportKept = ".bombvault-before-import-"
)

var (
	errBadKeptStamp = errors.New("not the time stamp of a kept data folder")
	errKeptGone     = errors.New("this kept data folder is not there any more")
)

// dbImportReadyEvery and dbImportReadyFor bound the wait for the freshly
// initialised server. Without the cap the containers domain lock would be held
// by a server that never comes up. Variables so a test can give up in
// milliseconds.
var (
	dbImportReadyEvery = 2 * time.Second
	dbImportReadyFor   = 5 * time.Minute
)

// importRefusal is an import the server declines before it touches anything.
// The page picks the sentence from the id; a version mismatch fills it with the
// two major versions.
type importRefusal struct {
	code   string
	msg    string
	server int
	dump   int
}

func (e *importRefusal) Error() string { return e.msg }

func refuseImport(code, format string, a ...any) error {
	return &importRefusal{code: code, msg: fmt.Sprintf(format, a...)}
}

// importRefusalFor maps a dump that cannot be picked onto the id the page
// translates.
func importRefusalFor(err error) error {
	switch {
	case errors.Is(err, errDBDumpDamaged):
		return &importRefusal{code: importRefusedDamaged, msg: err.Error()}
	case errors.Is(err, errNotADBDump), errors.Is(err, errDBDumpPath), errors.Is(err, backup.ErrInvalidSnapshotID):
		return &importRefusal{code: importRefusedNotADump, msg: err.Error()}
	}
	return err
}

// errDBImportFolders tags an import outcome whose data folder paths are the
// actionable part of the message, like errRestoreDestination: they are the
// user's own folders and the message is worthless without them.
var errDBImportFolders = errors.New("database import outcome")

type dbImportErr struct {
	msg string
	// dataBack says the container runs on its previous data folder again.
	dataBack bool
}

func (e *dbImportErr) Error() string { return e.msg }

func (e *dbImportErr) Is(target error) bool { return target == errDBImportFolders }

// dbImportDetailMax caps the cause behind an import outcome. The run reason is
// not cut as a whole, because the folder paths ahead of the cause are the part
// the user needs.
const dbImportDetailMax = 300

func importDetail(s string) string {
	if len(s) <= dbImportDetailMax {
		return s
	}
	end := dbImportDetailMax
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end]
}

// importToolTail keeps the end of what the import tool wrote, where the line
// that made it exit is, and starts at a whole line where one fits.
func importToolTail(s string) string {
	s = strings.TrimRight(s, "\n")
	if len(s) <= dbImportDetailMax {
		return s
	}
	s = s[len(s)-dbImportDetailMax:]
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[i+1:]
	}
	for len(s) > 0 && !utf8.RuneStart(s[0]) {
		s = s[1:]
	}
	return s
}

func importPrepareFailure(cause error) error {
	return &dbImportErr{msg: store.ReasonDBImportPrepare + ": " + importDetail(cause.Error()), dataBack: true}
}

func importRollbackFailure(fresh, kept string, cause error) error {
	return &dbImportErr{msg: fmt.Sprintf("%s: the previous data folder is at %s and the fresh one at %s; %s",
		store.ReasonDBImportRollback, kept, fresh, importDetail(cause.Error()))}
}

func importSplitFailure(dir, kept string, cause error) error {
	return &dbImportErr{msg: fmt.Sprintf("%s: the previous data is split between %s and %s; %s",
		store.ReasonDBImportRollback, dir, kept, importDetail(cause.Error()))}
}

// importToolFailure takes a detail its caller has already bounded, because
// only the caller knows which end of it matters.
func importToolFailure(kept, detail string) error {
	return &dbImportErr{msg: fmt.Sprintf("%s: the previous data folder is kept at %s; %s",
		store.ReasonDBImportFailed, kept, detail)}
}

// dbImportPlan is what an import resolved while the request was still open: the
// container by name and by id, the dump, the engine, the data folder in this
// process's view and the role and database a PostgreSQL dump always recreates.
// env goes with every exec, and loadFile is only set for a server that reads
// its dump at start-up.
type dbImportPlan struct {
	name    string
	id      string
	src     dbDumpSource
	dump    dbDumpSnapshot
	engine  dbdump.Engine
	env     []string
	dataDir string
	load    loadFile
	pgUser  string
	pgDB    string
}

// StartImportDBDump imports one dump into a freshly initialised database. Every
// refusal is answered before the first container call; from then on the work
// runs detached under its own run kind, like a restore, and the container's
// previous data folder is set aside rather than deleted. It offers no cancel:
// from the moment that folder moves there is nothing safe to stop. For a paired
// phone the container is backed up first, and nothing is imported when that
// backup fails.
func (s *Service) StartImportDBDump(ctx context.Context, name, source, snapshotID string) (bool, error) {
	if !s.batchActive.CompareAndSwap(false, true) {
		return false, nil
	}
	plan, err := s.prepareImportDBDump(ctx, name, source, snapshotID)
	if err != nil {
		s.batchActive.Store(false)
		return false, err
	}
	bctx := context.WithoutCancel(ctx)
	rkey := "container:" + name
	backupFirst := pairedContext(ctx)
	go func() {
		var runID string
		// A panic skips the restart, so the reason has to name what is down.
		var stopped []importDependent
		defer s.recoverOperation("import database dump: "+name, nil, func(msg string) {
			s.finishDBImportRun(runID, "", "", errors.New(msg+appsStoppedTail(stopped)))
		})
		defer s.batchActive.Store(false)
		ictx, cancel := context.WithTimeout(bctx, restoreTimeout)
		defer cancel()
		runID = s.beginDBDumpRun(name, "dbimport", "import database dump")
		if backupFirst {
			if err := s.saveContainerState(WithBulkReplicateSuppressed(withBeforeRestore(ictx, plan.dump.view.ID)), name, nil); err != nil {
				s.finishDBImportRun(runID, "", "", fmt.Errorf("nothing was imported, because the backup of the current state failed: %w", err))
				return
			}
		}
		pctx, startedAt := s.progBeginStage(ictx, rkey, "restore", "dbimport")
		note, ierr := s.importDBDump(pctx, plan, rkey, startedAt, &stopped)
		s.progEndStage(rkey, "restore", "dbimport", ierr == nil, startedAt)
		s.finishDBImportRun(runID, plan.dump.view.ID, note, ierr)
		if ierr != nil {
			log.Printf("api: import database dump into %q failed: %s", name, shareableRunError("dbimport", ierr.Error())) //nolint:gosec // G706: name is %q-quoted
		}
	}()
	return true, nil
}

func (s *Service) prepareImportDBDump(ctx context.Context, name, source, snapshotID string) (dbImportPlan, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return dbImportPlan{}, fmt.Errorf("read settings: %w", err)
	}
	dump, src, err := s.dbDumpFor(ctx, settings, name, source, snapshotID)
	if err != nil {
		return dbImportPlan{}, importRefusalFor(err)
	}
	in, err := s.inspectNamed(ctx, name)
	if err != nil {
		return dbImportPlan{}, err
	}
	if !in.Running {
		return dbImportPlan{}, refuseImport(importRefusedNotRunning, "container %q is not running", name)
	}

	engine, err := s.importEngineFor(name, in)
	if err != nil {
		return dbImportPlan{}, err
	}
	if engine == dbdump.EngineNone || string(engine) != dump.view.Engine {
		return dbImportPlan{}, refuseImport(importRefusedEngineMismatch,
			"this container runs %q and the dump comes from %q", engine, dump.view.Engine)
	}
	dataDir, ok := s.databaseDataDir(in, engine)
	if !ok {
		return dbImportPlan{}, refuseImport(importRefusedNoDataMount,
			"the data folder of %q cannot be reached under the host mount", name)
	}
	env := serverEnvOf(engine, in)
	probe := s.probeDatabase(ctx, name, in.ID, engine, env)
	load, env, err := importSetup(name, engine, probe, env)
	if err != nil {
		return dbImportPlan{}, err
	}
	server := probe.Version
	if !dbdump.VersionMajorOK(engine, dump.view.Version, server) {
		return dbImportPlan{}, &importRefusal{
			code:   importRefusedVersion,
			msg:    fmt.Sprintf("the server runs version %s and the dump comes from version %s", server, dump.view.Version),
			server: versionMajor(server),
			dump:   versionMajor(dump.view.Version),
		}
	}
	if err := checkDataDirAside(dataDir); err != nil {
		return dbImportPlan{}, err
	}
	return dbImportPlan{
		name:    name,
		id:      in.ID,
		src:     src,
		dump:    dump,
		engine:  engine,
		env:     env,
		dataDir: dataDir,
		load:    load,
		pgUser:  postgresRole(in.Config.Env),
		pgDB:    postgresDatabase(in.Config.Env),
	}, nil
}

// importEngineFor is the engine an import speaks to: the recognised one, else
// the guess, because asking for an import is the user's word that this
// container is a database.
func (s *Service) importEngineFor(name string, in model.Inspect) (dbdump.Engine, error) {
	tg, err := s.store.GetTargetByContainer(name)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return dbdump.EngineNone, fmt.Errorf("read this container's settings: %w", err)
	}
	chosen, _ := dbdump.ParseEngine(tg.DBDumpEngine)
	image := in.Config.Image
	if image == "" {
		image = in.Image
	}
	rec := dbdump.Resolve(image, envNames(in.Config.Env), in.Config.Labels, chosen)
	if rec.Engine != dbdump.EngineNone {
		return rec.Engine, nil
	}
	return rec.Suggested, nil
}

// databaseDataDir locates the engine's data directory in this process's view.
func (s *Service) databaseDataDir(in model.Inspect, e dbdump.Engine) (string, bool) {
	data, found := dbdump.DataMount(e, in.Config.Env, dumpMounts(in))
	if !found {
		return "", false
	}
	return s.toContainerPath(data.Source)
}

// serverEnvOf reads how the container starts its database server.
func serverEnvOf(e dbdump.Engine, in model.Inspect) []string {
	return dbdump.ServerEnv(e, slices.Concat(in.Config.Entrypoint, in.Config.Cmd), in.Config.Env)
}

// importSetup reads from the probe what an import needs beyond the data
// folder. The SQL servers need nothing. The others have to answer first: only
// the running server knows where it reads its data from and who else is in its
// replica set, and once its folder is empty it is too late to ask.
func importSetup(name string, e dbdump.Engine, p dbdump.Probe, env []string) (loadFile, []string, error) {
	if e != dbdump.EngineMongoDB && !e.LoadsAtStart() {
		return loadFile{}, env, nil
	}
	if p.Items == nil {
		return loadFile{}, nil, refuseImport(importRefusedNoAnswer, "the database in %q did not answer or refused the login", name)
	}
	if e.LoadsAtStart() {
		f, ok := loadFileOf(e, p.Settings)
		if !ok {
			return loadFile{}, nil, refuseImport(importRefusedNoDataMount, "%q keeps its data in %s, outside its data folder", name, p.Settings["dir"])
		}
		return f, env, nil
	}
	if members, _ := strconv.Atoi(p.Settings["members"]); members > 1 {
		return loadFile{}, nil, refuseImport(importRefusedReplicaSet, "%q is in a replica set with %d members", name, members)
	}
	if host := p.Settings["host"]; host != "" {
		env = append(env, dbdump.ReplicaHostEnv(host))
	}
	return loadFile{}, env, nil
}

// probeDatabase asks the running server for its version and what it holds. An
// answer that does not come leaves the probe empty.
func (s *Service) probeDatabase(ctx context.Context, name, id string, e dbdump.Engine, env []string) dbdump.Probe {
	argv, err := dbdump.ProbeArgv(e)
	if err != nil {
		return dbdump.Probe{}
	}
	pctx, cancel := context.WithTimeout(dockercli.WithExecEnv(ctx, env), dbDumpProbeTimeout)
	defer cancel()
	out, _, err := s.docker.ExecOutput(pctx, id, argv, 16<<10)
	if err != nil {
		log.Printf("api: import database dump into %q: the probe did not answer: %v", name, err) //nolint:gosec // G706: name is %q-quoted
		return dbdump.Probe{}
	}
	return dbdump.ParseProbe(out)
}

func versionMajor(version string) int {
	head, _, _ := strings.Cut(version, ".")
	major, _ := strconv.Atoi(head)
	return major
}

// postgresRole is the role a PostgreSQL dump recreates, so the collision it
// always produces against a fresh cluster is not counted as an error.
func postgresRole(env []string) string {
	if user := envValue(env, "POSTGRES_USER"); user != "" {
		return user
	}
	return "postgres"
}

// postgresDatabase is the database the image's own entrypoint creates before
// the import runs, the second collision a dump meets on a fresh cluster. The
// official image names it after the role when POSTGRES_DB is unset.
func postgresDatabase(env []string) string {
	if db := envValue(env, "POSTGRES_DB"); db != "" {
		return db
	}
	return postgresRole(env)
}

func envValue(env []string, want string) string {
	for _, e := range env {
		if name, value, ok := strings.Cut(e, "="); ok && name == want {
			return value
		}
	}
	return ""
}

// importDBDump runs the import under the containers restore lock and returns
// the note its run row carries. It keeps stopped up to date with the apps that
// are down at any moment, so the caller can name them if this panics.
func (s *Service) importDBDump(ctx context.Context, plan dbImportPlan, key string, startedAt int64, stopped *[]importDependent) (string, error) {
	unlock := s.lockDomainFor("containers", "restore")
	defer unlock()
	s.publishDBDumpStage(key, "restore", "dbimport", startedAt, 0)

	*stopped = s.stopImportDependents(ctx, plan.name)
	var note string
	publish := func(n int64) { s.publishDBDumpStage(key, "restore", "dbimport", startedAt, n) }
	kept, err := s.freshDataDirFor(ctx, plan, publish)
	if kept != "" {
		// The database is new and its old folder sits beside it, whatever the
		// import itself does from here on.
		var also []store.AnomalyScopeKey
		if tg, tErr := s.store.GetTargetByContainer(plan.name); tErr == nil {
			also = []store.AnomalyScopeKey{{Kind: anomalyScopeItem, ID: tg.ID}, {Kind: anomalyScopeDump, ID: tg.ID}}
		}
		defer s.rebaseAnomaliesFor([]string{s.toHostPath(plan.dataDir), s.toHostPath(kept)}, also...)
	}
	switch {
	case err != nil:
	case plan.engine.LoadsAtStart():
		note = store.NoteDBImportKeptOld + ": " + s.toHostPath(kept)
	default:
		note, err = s.feedDBImport(ctx, plan, kept, publish)
	}
	var ierr *dbImportErr
	if errors.As(err, &ierr) && !ierr.dataBack {
		// An app started on a half-imported or empty database runs its
		// migrations there and takes writes that are lost once the kept folder
		// goes back.
		ierr.msg += appsStoppedTail(*stopped)
		return note, err
	}
	down := s.startImportDependents(context.WithoutCancel(ctx), *stopped)
	*stopped = down
	if len(down) > 0 {
		const suffix = "; " + store.ImportTailAppsDown + ": "
		if ierr != nil {
			ierr.msg += suffix + dependentNames(down)
		} else {
			note += suffix + dependentNames(down)
		}
	}
	return note, err
}

// appsStoppedTail is what a reason appends to name the apps it leaves stopped.
func appsStoppedTail(deps []importDependent) string {
	if len(deps) == 0 {
		return ""
	}
	return "; " + store.ImportTailAppsStopped + ": " + dependentNames(deps)
}

// importDependent is a container the import stopped. It is stopped and started
// by id, so a name that meanwhile belongs to nothing cannot reach another
// container.
type importDependent struct {
	name      string
	id        string
	service   string
	dependsOn []string
}

func dependentNames(deps []importDependent) string {
	names := make([]string, len(deps))
	for i, d := range deps {
		names[i] = d.name
	}
	return strings.Join(names, ", ")
}

// stopImportDependents stops the running containers the database's backup
// stops too, and the apps whose backup stops the database. An app left
// running reconnects to the fresh database and can create its own schema
// there before the dump arrives, and the dump then collides with it.
func (s *Service) stopImportDependents(ctx context.Context, name string) []importDependent {
	var stopped []importDependent
	for _, dep := range s.importDependentNames(name) {
		di, err := s.inspectNamed(ctx, dep)
		if err != nil {
			log.Printf("api: import database dump into %q: inspect %q: %v (leaving as-is)", name, dep, err) //nolint:gosec // G706: names are %q-quoted
			continue
		}
		if !di.Running {
			continue
		}
		if err := s.docker.Stop(ctx, di.ID, dbImportStopTimeout); err != nil {
			log.Printf("api: import database dump into %q: stop %q failed (continuing): %v", name, dep, err) //nolint:gosec // G706: names are %q-quoted
			continue
		}
		stopped = append(stopped, importDependent{
			name:      dep,
			id:        di.ID,
			service:   composeService(di.Config.Labels),
			dependsOn: parseDependsOn(di.Config.Labels),
		})
	}
	return stopped
}

// importDependentNames lists the containers an import into the database name
// stops. The list under "Stop other containers" may sit on the database, or
// on the app with the database in it, as its hint suggests.
func (s *Service) importDependentNames(name string) []string {
	targets, err := s.store.ListTargets()
	if err != nil {
		log.Printf("api: import database dump into %q: read the containers to stop: %v", name, err) //nolint:gosec // G706: name is %q-quoted
		return nil
	}
	var own, apps []string
	for _, tg := range targets {
		switch {
		case tg.ContainerName == name:
			own = tg.StopContainers
		case slices.Contains(tg.StopContainers, name):
			apps = append(apps, tg.ContainerName)
		}
	}
	var out []string
	for _, n := range append(slices.Clone(own), apps...) {
		if n != name && n != "" && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// startImportDependents brings the stopped containers back in depends_on
// order and returns those that did not start.
func (s *Service) startImportDependents(ctx context.Context, deps []importDependent) []importDependent {
	services := make([]string, len(deps))
	dependsOn := make([][]string, len(deps))
	for i, dep := range deps {
		services[i], dependsOn[i] = dep.service, dep.dependsOn
	}
	var down []importDependent
	for _, i := range compose.StartOrder(services, dependsOn) {
		if err := s.docker.Start(ctx, deps[i].id); err != nil {
			log.Printf("api: import database dump: start %q again failed: %v", deps[i].name, err) //nolint:gosec // G706: name is %q-quoted
			down = append(down, deps[i])
		}
	}
	return down
}

// freshDataDirFor stops the container, sets its data folder aside and lets the
// image initialise an empty one in its place. A server that reads its dump at
// start-up finds it there. It returns the folder it kept.
func (s *Service) freshDataDirFor(ctx context.Context, plan dbImportPlan, publish func(int64)) (string, error) {
	if err := s.docker.Stop(ctx, plan.id, dbImportStopTimeout); err != nil {
		return "", importPrepareFailure(fmt.Errorf("stop the container: %w", err))
	}
	info, err := os.Stat(plan.dataDir)
	if err != nil {
		return "", s.rollbackImport(ctx, plan, "", fmt.Errorf("read the data folder: %w", err))
	}
	kept := plan.dataDir + dbImportKept + time.Now().Format(dbImportStamp)
	if err := setDataDirAside(plan.dataDir, kept, info, s.dbDumpChownFn()); err != nil {
		if errors.Is(err, errDataDirSplit) {
			return "", importSplitFailure(s.toHostPath(plan.dataDir), s.toHostPath(kept), err)
		}
		if _, serr := os.Lstat(kept); serr != nil {
			kept = ""
		}
		return "", s.rollbackImport(ctx, plan, kept, err)
	}
	log.Printf("api: import database dump into %q: the previous data folder is kept at %s", plan.name, kept) //nolint:gosec // G706: name is %q-quoted
	if plan.engine.LoadsAtStart() {
		if err := s.placeDump(ctx, plan, kept, publish); err != nil {
			return "", s.rollbackImport(ctx, plan, kept, err)
		}
	}
	if err := s.docker.Start(ctx, plan.id); err != nil {
		return "", s.rollbackImport(ctx, plan, kept, fmt.Errorf("start the container: %w", err))
	}
	if err := s.waitDatabaseReady(ctx, plan.engine, plan.id, plan.env, nil); err != nil {
		return "", s.rollbackImport(ctx, plan, kept, err)
	}
	if plan.engine.LoadsAtStart() {
		if err := s.checkLoaded(ctx, plan); err != nil {
			return "", s.rollbackImport(ctx, plan, kept, err)
		}
	}
	return kept, nil
}

// placeDump writes the dump into the fresh data folder, beside the config files
// the old one held.
func (s *Service) placeDump(ctx context.Context, plan dbImportPlan, kept string, publish func(int64)) error {
	if err := copyServerConfig(kept, plan.dataDir); err != nil {
		return fmt.Errorf("copy the server's config: %w", err)
	}
	return s.writeLoadFile(plan.dataDir, plan.load, func(w io.Writer) error {
		return s.engine.DumpRaw(ctx, plan.src.repo, plan.dump.view.ID, plan.dump.path(plan.name), &countingWriter{w: w, publish: publish}, plan.src.mode)
	})
}

// checkLoaded refuses a server that came up without the keys of the dump.
func (s *Service) checkLoaded(ctx context.Context, plan dbImportPlan) error {
	if plan.dump.items == nil || *plan.dump.items == 0 {
		return nil
	}
	if keysArrived(s.probeDatabase(ctx, plan.name, plan.id, plan.engine, plan.env)) {
		return nil
	}
	return errors.New("the server started without the keys of the dump")
}

// keysArrived reports whether a key-value server took a dump in. Keys that ran
// out since the dump was taken are dropped while it loads, and those count too.
func keysArrived(p dbdump.Probe) bool {
	expired, _ := strconv.ParseInt(p.Settings["expired"], 10, 64)
	return p.Items != nil && *p.Items+expired > 0
}

// recreateDataDir puts an empty directory where the old one was, with the
// permissions and the owner the server expects to find.
func recreateDataDir(dir string, old os.FileInfo, chown func(*os.File, int, int) error) error {
	mode := old.Mode().Perm()
	if err := os.Mkdir(dir, mode); err != nil {
		return err
	}
	d, err := openCreatedDir(dir)
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()
	// The umask of this process would otherwise narrow what the server gets.
	if err := d.Chmod(mode); err != nil {
		return err
	}
	uid, gid, ok := dirOwner(old)
	if !ok {
		return nil
	}
	return chown(d, uid, gid)
}

// RemoveKeptDataDir deletes the folder an import of name kept the previous
// data in, named by the time stamp at its end. It sits next to the data
// folder, so whatever backs up or replicates the folder above takes it along
// until it is gone. It returns the folder as the host names it.
func (s *Service) RemoveKeptDataDir(ctx context.Context, name, stamp string) (string, error) {
	if t, err := time.Parse(dbImportStamp, stamp); err != nil || t.Format(dbImportStamp) != stamp {
		return "", errBadKeptStamp
	}
	in, err := s.inspectNamed(ctx, name)
	if err != nil {
		return "", err
	}
	engine, err := s.importEngineFor(name, in)
	if err != nil {
		return "", err
	}
	dataDir, ok := s.databaseDataDir(in, engine)
	if !ok {
		return "", refuseImport(importRefusedNoDataMount, "the data folder of %q cannot be reached under the host mount", name)
	}
	// A running import may still need the folder to put the data back.
	unlock, ok := s.tryLockDomainFor("containers", "restore")
	if !ok {
		return "", s.busyErr("containers", errDomainBusy)
	}
	defer unlock()
	kept := dataDir + dbImportKept + stamp
	info, err := os.Lstat(kept)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return "", errKeptGone
	case err != nil:
		return "", err
	case !info.IsDir():
		return "", fmt.Errorf("%s is not a folder", s.toHostPath(kept))
	}
	if err := os.RemoveAll(kept); err != nil {
		return "", fmt.Errorf("remove the kept data folder: %w", err)
	}
	s.rebaseAnomaliesFor([]string{s.toHostPath(kept)})
	log.Printf("api: import database dump into %q: removed the kept data folder %s", name, kept) //nolint:gosec // G706: name is %q-quoted
	return s.toHostPath(kept), nil
}

// rollbackImport puts the container back the way it was after a step before the
// import itself failed. kept is the folder the data was moved to, empty when
// the move had not happened yet.
func (s *Service) rollbackImport(ctx context.Context, plan dbImportPlan, kept string, cause error) error {
	if kept != "" {
		// Moving the folders under a server that still runs would leave it
		// writing into the one set aside while the run claims the old data is back.
		if err := s.docker.Stop(ctx, plan.id, dbImportStopTimeout); err != nil {
			return importRollbackFailure(s.toHostPath(plan.dataDir), s.toHostPath(kept), fmt.Errorf("%w; the container could not be stopped for the rollback: %w", cause, err))
		}
		failed := plan.dataDir + ".bombvault-import-failed-" + time.Now().Format(dbImportStamp)
		if freshAt, err := putDataDirBack(plan.dataDir, kept, failed); err != nil {
			return importRollbackFailure(s.toHostPath(freshAt), s.toHostPath(kept), cause)
		}
	}
	if err := s.docker.Start(ctx, plan.id); err != nil {
		log.Printf("api: import database dump into %q: the container could not be started again: %v", plan.name, err) //nolint:gosec // G706: name is %q-quoted
	}
	return importPrepareFailure(cause)
}

// waitDatabaseReady polls the engine's own readiness check in the container
// until the freshly initialised server answers. While it says that it is still
// loading, the wait does not run out. stopped, when given, ends the wait early
// with the reason the container is gone.
func (s *Service) waitDatabaseReady(ctx context.Context, e dbdump.Engine, container string, env []string, stopped func(context.Context) error) error {
	argv, err := dbdump.ReadyArgv(e)
	if err != nil {
		return err
	}
	ctx = dockercli.WithExecEnv(ctx, env)
	deadline := time.Now().Add(dbImportReadyFor)
	for {
		switch s.databaseAnswers(ctx, container, argv) {
		case 0:
			return nil
		case dbdump.ExitLoading:
			deadline = time.Now().Add(dbImportReadyFor)
		}
		if stopped != nil {
			if err := stopped(ctx); err != nil {
				return err
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the database was not ready within %v", dbImportReadyFor)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(dbImportReadyEvery):
		}
	}
}

// databaseAnswers returns the exit code of the readiness check, and 1 when it
// could not run.
func (s *Service) databaseAnswers(ctx context.Context, name string, argv []string) int {
	rctx, cancel := context.WithTimeout(ctx, dbDumpProbeTimeout)
	defer cancel()
	_, exit, err := s.docker.ExecOutput(rctx, name, argv, 1<<10)
	if err != nil {
		return 1
	}
	return exit
}

// dbImportResult is how the engine's client took a dump: the end of its stderr,
// its exit code, and what kept it from running or from getting the whole dump.
type dbImportResult struct {
	tail    string
	exit    int
	execErr error
	readErr error
}

// runDBImport streams what read writes into the engine's client in container.
func (s *Service) runDBImport(ctx context.Context, container string, e dbdump.Engine, env []string, read func(io.Writer) error) dbImportResult {
	argv, err := dbdump.ImportArgv(e)
	if err != nil {
		return dbImportResult{execErr: err}
	}
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := read(pw)
		_ = pw.CloseWithError(err)
		done <- err
	}()
	var res dbImportResult
	res.tail, res.exit, res.execErr = s.docker.ExecStdin(dockercli.WithExecEnv(ctx, env), container, argv, pr, dbImportStderrTail)
	// Closing the read side releases the dump stream when the client gives up
	// before the last byte.
	_ = pr.Close()
	// A client handed a script that just stops can exit 0 on it, so a dump
	// that could not be read fails the import whatever the client said.
	res.readErr = <-done
	return res
}

// feedDBImport streams the dump into the engine's client and reads the outcome
// off its stderr.
func (s *Service) feedDBImport(ctx context.Context, plan dbImportPlan, keptHere string, publish func(int64)) (string, error) {
	// The user looks for the kept folder on the host, not in this process.
	kept := s.toHostPath(keptHere)
	res := s.runDBImport(ctx, plan.id, plan.engine, plan.env, func(w io.Writer) error {
		counted := &countingWriter{w: w, publish: publish}
		return s.engine.DumpRaw(ctx, plan.src.repo, plan.dump.view.ID, plan.dump.path(plan.name), counted, plan.src.mode)
	})
	switch {
	case res.execErr != nil:
		return "", importToolFailure(kept, importDetail(res.execErr.Error()))
	case res.exit != 0:
		return "", importToolFailure(kept, fmt.Sprintf("exit %d: %s", res.exit, importToolTail(res.tail)))
	case res.readErr != nil:
		return "", importToolFailure(kept, importDetail("read the dump: "+res.readErr.Error()))
	}
	if n := dbdump.CountImportErrors(plan.engine, res.tail, plan.pgUser, plan.pgDB); n > 0 {
		return fmt.Sprintf("%s: %d, the previous data folder is kept at %s", store.NoteDBImportErrors, n, kept), nil
	}
	return store.NoteDBImportKeptOld + ": " + kept, nil
}

// finishDBImportRun closes the import's run row: a success carries the note
// that names the kept data folder, a failure the reason it ended with.
func (s *Service) finishDBImportRun(runID, snapshotID, note string, ierr error) {
	if runID == "" {
		return
	}
	status, text := "success", note
	if ierr != nil {
		status, snapshotID, text = "failed", "", truncateRunErr(ierr)
	}
	if err := (runsAdapter{st: s.store, ctx: context.Background()}).Finish(runID, status, backup.Summary{SnapshotID: snapshotID}, text); err != nil {
		log.Printf("api: import database dump: record the run result failed: %v", err)
	}
}
