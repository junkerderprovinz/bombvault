package api

import (
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/dbdump"
	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/notify"
	"github.com/junkerderprovinz/bombvault/internal/paths"
	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/progress"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// dbDumpIdentityPrefix starts the identity tag of a dump snapshot, which gives
// a dump its own retention series next to the container's volume snapshots.
const dbDumpIdentityPrefix = "dbdump:"

func dbDumpIdentity(name string) string { return dbDumpIdentityPrefix + name }

// The describing tags of a dump snapshot. None of them is an identity: they say
// what was dumped and which backup run the dump belongs to.
const (
	dbDumpEngineTagPrefix  = "dbengine:"
	dbDumpImageTagPrefix   = "dbimage:"
	dbDumpVersionTagPrefix = "dbversion:"
	dbDumpNameTagPrefix    = "dbname:"
	dbDumpItemsTagPrefix   = "dbitems:"
	dbDumpRunTagPrefix     = "bvrun:"
)

// dbDumpStdinPath is the path the dump stream is stored under inside the
// snapshot. A restore reads the file back by exactly this name.
func dbDumpStdinPath(name string, e dbdump.Engine) string { return "/dbdump/" + name + e.FileExt() }

const (
	dbDumpDefaultMaxRuntime = 6 * time.Hour
	dbDumpMinMaxRuntime     = time.Hour
	dbDumpMaxMaxRuntime     = 48 * time.Hour
)

// dbDumpMaxRuntime is the time limit a dump gets inside its container,
// DB_DUMP_MAX_HOURS in hours. Read once per process so an invalid value warns
// at the first backup instead of every night.
var dbDumpMaxRuntime = sync.OnceValue(func() time.Duration {
	return dbDumpMaxRuntimeFrom(os.Getenv("DB_DUMP_MAX_HOURS"), backupHardCap())
})

// dbDumpMaxRuntimeFrom reads the configured limit and keeps it an hour below
// the whole backup's cap, or at half a cap too short for that, so a dump is cut
// by its own limit and reported as such rather than being killed with the
// backup around it.
func dbDumpMaxRuntimeFrom(raw string, backupCap time.Duration) time.Duration {
	limit := dbDumpDefaultMaxRuntime
	if raw = strings.TrimSpace(raw); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || time.Duration(n)*time.Hour < dbDumpMinMaxRuntime || time.Duration(n)*time.Hour > dbDumpMaxMaxRuntime {
			log.Printf("api: invalid DB_DUMP_MAX_HOURS=%q (want 1..48 hours), using %v", raw, limit) //nolint:gosec // G706: %q-quoted
		} else {
			limit = time.Duration(n) * time.Hour
		}
	}
	if backupCap > 0 && limit >= backupCap {
		limit = max(backupCap-time.Hour, backupCap/2)
		log.Printf("api: database dump limit shortened to %v so it stays below BACKUP_MAX_HOURS", limit)
	}
	return limit
}

// dbDumpPlanFor decides whether this backup dumps the container's database,
// and with which engine. It returns nil for everything that is not a
// recognised, running, dump-enabled database. A label naming the engine wins
// over the switch on the card, as the label switching the dump off does.
func (s *Service) dbDumpPlanFor(settings store.Settings, tg store.Target, name string, in model.Inspect) *backup.DBDumpPlan {
	if !settings.DBDumpsEnabled || !in.Running {
		return nil
	}
	image := in.Config.Image
	if image == "" {
		image = in.Image
	}
	chosen, _ := dbdump.ParseEngine(tg.DBDumpEngine)
	rec := dbdump.Resolve(image, envNames(in.Config.Env), in.Config.Labels, chosen)
	if !rec.Default || (tg.DBDumpOff && rec.Tier != dbdump.TierLabel) {
		return nil
	}
	return &backup.DBDumpPlan{
		Engine:     string(rec.Engine),
		Identity:   dbDumpIdentity(name),
		StdinPath:  dbDumpStdinPath(name, rec.Engine),
		Image:      dbDumpImageTagValue(name, in.Config.Image),
		MaxRuntime: dbDumpMaxRuntime(),
	}
}

// dumpEngineOf is the engine a container is dumped with, by the recipe its last
// backup kept, "" for one that is not a database.
func (s *Service) dumpEngineOf(targetID string) dbdump.Engine {
	tg, err := s.store.GetTargetByID(targetID)
	if err != nil {
		return ""
	}
	var def containerDefinition
	_ = json.Unmarshal([]byte(tg.Definition), &def)
	chosen, _ := dbdump.ParseEngine(tg.DBDumpEngine)
	config := def.Inspect.Config
	return dbdump.Resolve(config.Image, envNames(config.Env), config.Labels, chosen).Engine
}

// maxTagValue is how long a tag value may be before restic and the listings
// built on it become unwieldy.
const maxTagValue = 255

// dbDumpImageTagValue returns the image reference to tag the snapshot with, or
// "" when it could not be one.
func dbDumpImageTagValue(name, image string) string {
	if image == "" {
		return ""
	}
	if tagValueError(image) != nil || len(image) > maxTagValue {
		log.Printf("api: database dump of %q: image reference is not usable as a tag, leaving it off the snapshot", name) //nolint:gosec // G706: name is %q-quoted
		return ""
	}
	return image
}

// envNames returns the variable names of a container's environment, dropping
// every value: recognition reads names only and a value can be a password.
func envNames(env []string) []string {
	names := make([]string, 0, len(env))
	for _, e := range env {
		name, _, _ := strings.Cut(e, "=")
		if name != "" {
			names = append(names, name)
		}
	}
	return names
}

// The data coverage values say what a files backup of a database container is
// worth: a copy taken while the server was stopped, one taken while it was
// running, none at all, or a data directory that could not be located.
const (
	dbCoverageStopped = "stopped"
	dbCoverageLive    = "live"
	dbCoverageNone    = "none"
	dbCoverageUnknown = "unknown"
)

// dumpMounts is a container's mount table as the recognition reads it.
func dumpMounts(in model.Inspect) []dbdump.Mount {
	mounts := make([]dbdump.Mount, 0, len(in.Mounts))
	for _, m := range in.Mounts {
		mounts = append(mounts, dbdump.Mount{Source: m.Source, Destination: m.Destination})
	}
	return mounts
}

// dbDataCoverage locates the engine's data directory on the host and reports
// which of those a files backup makes of it. toContainer translates a host path
// into this process's view; stackDir, effective and folderSetPaths are already
// in it.
func dbDataCoverage(in model.Inspect, e dbdump.Engine, toContainer func(string) (string, bool), stackDir string, effective, folderSetPaths []string) string {
	data, found := dbdump.DataMount(e, in.Config.Env, dumpMounts(in))
	if !found {
		return dbCoverageUnknown
	}
	dir, reachable := toContainer(data.Source)
	if !reachable {
		return dbCoverageNone
	}
	if isUnderAny(dir, effective) {
		return dbCoverageStopped
	}
	// An empty stackDir would match every absolute path, so it never reaches
	// isUnderAny.
	if isUnderAny(dir, folderSetPaths) || (stackDir != "" && isUnderAny(dir, []string{stackDir})) {
		return dbCoverageLive
	}
	return dbCoverageNone
}

// dbDumpRow is one container's database picture as the Containers page reads
// it. It carries no value out of the container's environment: the variables are
// read for their names inside dbDumpRows and dropped there.
type dbDumpRow struct {
	Engine      string
	Suggested   string
	Tier        string
	LabelOff    bool
	Coverage    string
	HookOverlap bool
}

// dumpToolRe finds a dump tool in a stored pre-hook, so the card can say that
// this container would be dumped twice.
var dumpToolRe = regexp.MustCompile(`\b(pg_dump|pg_dumpall|mysqldump|mariadb-dump|mongodump)\b|\b(redis|valkey)-cli\b.*(--rdb\b|\b(BG)?SAVE\b)`)

// dbDumpRows describes the database containers among the listed rows, keyed by
// name. Only a row that can be a database at all is inspected: a host runs
// hundreds of containers and the page asks for all of them at once.
func (s *Service) dbDumpRows(ctx context.Context, infos []dockercli.ContainerInfo, byName map[string]store.Target) map[string]dbDumpRow {
	out := map[string]dbDumpRow{}
	folderSets := sync.OnceValue(s.folderSetPaths)

	for _, c := range infos {
		tg := byName[c.Name]
		if !mayHoldADatabase(c, tg) {
			continue
		}
		chosen, _ := dbdump.ParseEngine(tg.DBDumpEngine)
		row := dbDumpRow{HookOverlap: dumpToolRe.MatchString(tg.PreHook)}

		in, err := s.docker.Inspect(ctx, c.Name)
		if err != nil {
			log.Printf("api: list containers: inspecting %q for its database failed, its data coverage is unknown: %v", c.Name, err) //nolint:gosec // G706: name is %q-quoted
			rec := dbdump.Resolve(c.Image, nil, c.Labels, chosen)
			if rec.Tier == dbdump.TierNone {
				continue
			}
			row.Engine, row.Suggested, row.Tier = string(rec.Engine), string(rec.Suggested), string(rec.Tier)
			row.LabelOff, row.Coverage = rec.LabelOff, dbCoverageUnknown
			out[c.Name] = row
			continue
		}

		image := in.Config.Image
		if image == "" {
			image = in.Image
		}
		rec := dbdump.Resolve(image, envNames(in.Config.Env), in.Config.Labels, chosen)
		if rec.Tier == dbdump.TierNone {
			continue
		}
		// A container the user has not decided about yet is located by the
		// guessed engine: the coverage line is what tells them whether the dump
		// would be the only consistent copy.
		engine := rec.Engine
		if engine == dbdump.EngineNone {
			engine = rec.Suggested
		}
		effective, _, _ := s.effectiveBackupPathsWithSelection(c.Name, in)
		_, stackDir, _ := s.stackDirFor(ctx, in)

		row.Engine, row.Suggested, row.Tier = string(rec.Engine), string(rec.Suggested), string(rec.Tier)
		row.LabelOff = rec.LabelOff
		row.Coverage = dbDataCoverage(in, engine, s.toContainerPath, stackDir, effective, folderSets())
		out[c.Name] = row
	}
	return out
}

// dbDumpRepoWords are the words a repository path carries when an image might
// be a database server.
var dbDumpRepoWords = []string{"postgres", "mysql", "mariadb", "mongo", "redis", "valkey"}

// mayHoldADatabase decides from the list row alone whether a container is worth
// an inspect. An image that is a bare digest, which is what a container carries
// after its image was replaced, is inspected because the row says nothing at
// all about it.
func mayHoldADatabase(c dockercli.ContainerInfo, tg store.Target) bool {
	if tg.DBDumpEngine != "" || strings.HasPrefix(c.Image, "sha256:") {
		return true
	}
	if decision, _ := dbdump.LabelDecisionFor(c.Labels); decision != dbdump.LabelDefault {
		return true
	}
	if dbdump.EngineFor(c.Image) != dbdump.EngineNone {
		return true
	}
	repo := dbdump.CanonicalRepo(c.Image)
	for _, word := range dbDumpRepoWords {
		if strings.Contains(repo, word) {
			return true
		}
	}
	return false
}

// folderSetPaths are the folder sets' roots in this process's view, the second
// way a database's data directory ends up in a backup taken while the server
// runs.
func (s *Service) folderSetPaths() []string {
	sets, err := s.store.ListFileSets()
	if err != nil {
		log.Printf("api: database dumps: listing the folder sets failed, their paths do not count towards data coverage: %v", err)
		return nil
	}
	out := make([]string, 0, len(sets))
	for _, set := range sets {
		if resolved, rErr := paths.Resolve(s.cfg.HostMountRoot, set.Path); rErr == nil {
			out = append(out, resolved)
		}
	}
	return out
}

// SetStartTestOff leaves a container out of start tests, or puts it back in.
func (s *Service) SetStartTestOff(_ context.Context, name string, off bool) error {
	return s.store.SetStartTestOff(name, off)
}

// SetStartWith sets the other containers a start test starts beside this one.
// Blanks, repeats and the container itself are dropped, and BombVault's own
// container is refused.
func (s *Service) SetStartWith(ctx context.Context, name string, names []string) error {
	clean := []string{}
	self := s.selfContainerName(ctx)
	for _, c := range names {
		c = strings.TrimSpace(c)
		if c == "" || c == name || slices.Contains(clean, c) {
			continue
		}
		if c == self {
			return fmt.Errorf("%q is BombVault's own container, which a start test never copies", c)
		}
		clean = append(clean, c)
	}
	return s.store.SetStartWith(name, clean)
}

// SetDBDumpOff opts a container out of the automatic database dump, or back in.
func (s *Service) SetDBDumpOff(_ context.Context, name string, off bool) error {
	return s.store.SetDBDumpOff(name, off)
}

// errUnknownDBDumpEngine is the refusal the PATCH route answers with 400: an
// engine outside those the dump scripts speak is a client mistake, not a
// state this instance could reach.
var errUnknownDBDumpEngine = errors.New("unknown database engine")

// SetDBDumpEngine records the engine a container that only looks like a
// database is dumped with. An empty engine leaves it to the image again.
func (s *Service) SetDBDumpEngine(_ context.Context, name, engine string) error {
	if _, ok := dbdump.ParseEngine(engine); engine != "" && !ok {
		return fmt.Errorf("%w %q", errUnknownDBDumpEngine, engine)
	}
	return s.store.SetDBDumpEngine(name, engine)
}

// imageBinaryPath is where the binary sits in BombVault's own image, the
// answer when this process cannot say where it was started from.
const imageBinaryPath = "/usr/local/bin/bombvault"

// helperBinaryPath resolves this binary's own path, which restic runs again as
// the dump helper.
func helperBinaryPath() string {
	exe, err := os.Executable()
	if err != nil {
		return imageBinaryPath
	}
	if resolved, rErr := filepath.EvalSymlinks(exe); rErr == nil {
		return resolved
	}
	return exe
}

// dbDumpHelperArgv is the command restic runs to get the dump on its stdin.
func (s *Service) dbDumpHelperArgv(container string, p backup.DBDumpPlan) []string {
	return []string{
		s.dbDumpHelper, "dbdump-stream",
		"--container", container,
		"--engine", p.Engine,
		"--max-seconds", strconv.Itoa(int(p.MaxRuntime / time.Second)),
	}
}

const (
	// dbDumpContextGrace sits above the helper's own deadline: restic can spend
	// minutes waiting for a repository lock and loading the index before the
	// helper is even started.
	dbDumpContextGrace = 30 * time.Minute
	// dbDumpProbeTimeout bounds the read-only exec that reports the server
	// version and the database names.
	dbDumpProbeTimeout = 30 * time.Second
	// dbDumpOrphanStopTimeout bounds the exec that signals a dump left running
	// inside the container.
	dbDumpOrphanStopTimeout = 10 * time.Second
	// dbDumpForgetTimeout bounds removing a snapshot that must not exist. The
	// domain lock is already held, so this waits for nothing but restic.
	dbDumpForgetTimeout = 2 * time.Minute
	// dbDumpProgressEvery throttles the byte counter on its way to the card.
	dbDumpProgressEvery = time.Second
)

// dbDumpScopeOneDatabase is the scope the dump script reports when the
// credentials in the container reach a single database rather than the server.
const dbDumpScopeOneDatabase = "database"

// dbDumpAdapter takes one dump: it runs restic against the helper command,
// turns what comes back into exactly one run reason, and leaves neither a
// snapshot nor a dump process behind that the reason does not account for.
type dbDumpAdapter struct {
	svc         *Service
	engine      ResticEngine
	docker      dockercli.Docker
	mode        restic.Mode
	container   string
	containerID string
	progressKey string
	startedAt   int64
	// serverEnv is what dbdump.ServerEnv read from the container's command.
	serverEnv []string
	// extraTags go on the dump's snapshot after its own, as on the volume
	// backup it belongs to.
	extraTags []string
	// guard arms the dump-scoped stall guard; nil means armStallGuard. A field
	// so a test can trip it in milliseconds, where the real one counts hours.
	guard func(ctx context.Context, cancel context.CancelCauseFunc, label string) context.Context
}

var _ backup.DBDumper = (*dbDumpAdapter)(nil)

func (a *dbDumpAdapter) Dump(ctx context.Context, req backup.DBDumpRequest) (backup.DBDumpResult, error) {
	engine, _ := dbdump.ParseEngine(req.Plan.Engine)
	tags := withTags(append(req.Tags, a.probeTags(ctx, engine)...), a.extraTags)

	dumpCtx, cancel := context.WithTimeout(ctx, req.Plan.MaxRuntime+dbDumpContextGrace)
	defer cancel()
	dumpCtx, stop := context.WithCancelCause(dumpCtx)
	defer stop(nil)
	arm := a.guard
	if arm == nil {
		arm = armStallGuard
	}
	// The guard replaces the watcher the backup armed on ctx, so a stalled dump
	// cancels the dump and nothing else; the publisher chains after it.
	dumpCtx = arm(dumpCtx, stop, "database dump")
	dumpCtx = restic.WithAddedWatcher(dumpCtx, a.publishBytes())

	sum, lines, err := a.engine.BackupFromCommand(dumpCtx, req.Repo, req.Plan.StdinPath, tags,
		a.svc.dbDumpHelperArgv(a.container, req.Plan), a.mode)

	res, dumpErr := a.decide(ctx, dumpCtx, req, sum, lines, err)
	var fail *backup.DBDumpError
	if errors.As(dumpErr, &fail) && a.stopOrphan(ctx, lines) != nil {
		fail.Reason = withOrphanStopFailed(fail.Reason)
	}
	a.publishStage("", 0)
	return res, dumpErr
}

// decide names the one outcome of a finished dump call. The first match wins:
// a user's cancel must never be booked as a time limit, and a snapshot restic
// wrote is the truth about the dump unless the helper contradicts it.
func (a *dbDumpAdapter) decide(ctx, dumpCtx context.Context, req backup.DBDumpRequest, sum restic.Summary, lines []string, err error) (backup.DBDumpResult, error) {
	res, hasRes := dbdump.ParseResult(lines)
	engine, _ := dbdump.ParseEngine(req.Plan.Engine)
	fail := func(reason string) (backup.DBDumpResult, error) {
		return backup.DBDumpResult{}, &backup.DBDumpError{Reason: reason}
	}

	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return fail(store.ReasonCancelled)
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fail(store.ReasonDBDumpBackupCap)
	case errors.Is(dumpCtx.Err(), context.Canceled):
		return fail(store.ReasonDBDumpStalled)
	case errors.Is(dumpCtx.Err(), context.DeadlineExceeded):
		return fail(store.ReasonDBDumpTimeout)
	}

	var partial *restic.CommandSnapshotPartialError
	if errors.As(err, &partial) {
		return a.forget(ctx, req.Repo, partial.SnapshotID, store.ReasonDBDumpIncomplete)
	}
	if err == nil && sum.SnapshotID != "" {
		switch {
		case hasRes && !res.OK:
			return a.forget(ctx, req.Repo, sum.SnapshotID, dbDumpReasonText(engine, res.Reason, res.Detail))
		case hasRes && sum.TotalBytesProcessed != uint64(res.Bytes): //nolint:gosec // G115: ParseResult refuses a negative byte count
			return a.forget(ctx, req.Repo, sum.SnapshotID, store.ReasonDBDumpMismatch)
		}
		return a.success(req, sum, res, hasRes, lines), nil
	}

	switch {
	case hasRes && !res.OK:
		return fail(dbDumpReasonText(engine, res.Reason, res.Detail))
	case hasRes && res.OK:
		return fail(store.ReasonDBDumpRepository + ": " + scrubError(err))
	case err != nil:
		return fail(store.ReasonDBDumpHelper + ": " + scrubError(err))
	}
	return fail(store.ReasonDBDumpHelper)
}

// success reads the finished dump. restic's snapshot is authoritative: a
// missing result line costs the byte count the helper would have confirmed,
// not the dump.
func (a *dbDumpAdapter) success(req backup.DBDumpRequest, sum restic.Summary, res dbdump.Result, hasRes bool, lines []string) backup.DBDumpResult {
	// A dump run counts the stream, not what restic had to store of it: a dump
	// that deduplicates away is still a full dump.
	measured := backupSummaryFrom(sum)
	measured.Bytes = int64(sum.TotalBytesProcessed) //nolint:gosec // G115: a dump stream is gigabytes at most, nowhere near MaxInt64
	out := backup.DBDumpResult{Summary: measured}
	scope := dbdump.ParseScope(lines)
	if hasRes {
		out.Summary.Bytes = res.Bytes
		if res.Scope != "" {
			scope = res.Scope
		}
	} else {
		log.Printf("api: database dump of %q: restic wrote snapshot %s but the helper reported no result", a.container, shortID(sum.SnapshotID)) //nolint:gosec // G706: name is %q-quoted
	}
	// The dump is a series of its own, so it carries its own fingerprint: a
	// container that narrows to one database must re-base its dump history
	// without touching the history of the folders beside it.
	out.Summary.SelectionFP = selectionFingerprint(itemSelection{Kind: "dbdump", Engine: req.Plan.Engine, Scope: scope})
	if scope == dbDumpScopeOneDatabase {
		out.Note = store.NoteDBDumpOneDatabase
	}
	return out
}

// forget removes a snapshot that must not be trusted: an incomplete stream, a
// byte mismatch. A snapshot that cannot be removed becomes the leftover reason
// instead, so the dump list can mark exactly it.
func (a *dbDumpAdapter) forget(ctx context.Context, repo, snapshotID, reason string) (backup.DBDumpResult, error) {
	fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), dbDumpForgetTimeout)
	defer cancel()
	if err := a.engine.Forget(fctx, repo, []string{snapshotID}, false, a.mode); err != nil {
		log.Printf("api: database dump of %q: %s, and snapshot %s could not be removed: %v", a.container, shareableRunError("dbdump", reason), shortID(snapshotID), err) //nolint:gosec // G706: name is %q-quoted
		return backup.DBDumpResult{}, &backup.DBDumpError{
			Reason:     store.ReasonDBDumpLeftover + ": " + shortID(snapshotID),
			SnapshotID: snapshotID,
		}
	}
	return backup.DBDumpResult{}, &backup.DBDumpError{Reason: reason}
}

// probeTags reads the server version and the database names right before the
// dump. Everything about the probe is optional: it only adds tags.
func (a *dbDumpAdapter) probeTags(ctx context.Context, engine dbdump.Engine) []string {
	argv, err := dbdump.ProbeArgv(engine)
	if err != nil {
		log.Printf("api: database dump of %q: %v", a.container, err) //nolint:gosec // G706: name is %q-quoted
		return nil
	}
	probeCtx, cancel := context.WithTimeout(dockercli.WithExecEnv(ctx, a.serverEnv), dbDumpProbeTimeout)
	defer cancel()
	out, _, err := a.docker.ExecOutput(probeCtx, a.container, argv, 16<<10)
	if err != nil {
		log.Printf("api: database dump of %q: the probe did not answer, dumping without a version or database tags: %v", a.container, err) //nolint:gosec // G706: name is %q-quoted
		return nil
	}
	p := dbdump.ParseProbe(out)
	if p.Dropped > 0 {
		log.Printf("api: database dump of %q: %d database names are not on the snapshot", a.container, p.Dropped) //nolint:gosec // G706: name is %q-quoted
	}
	var tags []string
	if p.Version != "" {
		tags = append(tags, dbDumpVersionTagPrefix+p.Version)
	}
	for _, db := range p.Databases {
		tags = append(tags, dbDumpNameTagPrefix+db)
	}
	if p.Items != nil {
		tags = append(tags, dbDumpItemsTagPrefix+strconv.FormatInt(*p.Items, 10))
	}
	return tags
}

// stopOrphan signals a dump still running inside the container after restic
// left without a snapshot. Docker keeps an exec alive when its attach closes,
// so nothing else ends that transaction. It fails only when a dump may still
// be running.
func (a *dbDumpAdapter) stopOrphan(ctx context.Context, lines []string) error {
	pid, ok := dbdump.ParsePID(lines)
	if !ok {
		return nil
	}
	argv, err := dbdump.OrphanStopArgv(pid)
	if err != nil {
		return nil
	}
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), dbDumpOrphanStopTimeout)
	defer cancel()
	if err := a.docker.Exec(stopCtx, a.container, argv); err != nil {
		if a.containerGone(ctx) {
			return nil
		}
		log.Printf("api: database dump of %q: the dump inside the container could not be stopped and may run until its time limit: %v", a.container, err) //nolint:gosec // G706: name is %q-quoted
		return err
	}
	log.Printf("api: database dump of %q: stopped the dump left running inside the container (pid %d)", a.container, pid) //nolint:gosec // G706: name is %q-quoted
	return nil
}

// containerGone reports whether the container the dump ran in has stopped or
// been replaced since, which ended every process the dump left in it. A paused
// container still counts as running, and so does its frozen dump.
func (a *dbDumpAdapter) containerGone(ctx context.Context) bool {
	ictx, cancel := context.WithTimeout(context.WithoutCancel(ctx), dbDumpOrphanStopTimeout)
	defer cancel()
	in, err := a.docker.Inspect(ictx, a.container)
	if err != nil {
		return dockercli.IsNotFound(err)
	}
	return !in.Running || in.ID != a.containerID
}

// withOrphanStopFailed adds to a dump's reason that its process may still be
// running inside the container, after the reason's own detail if it has one.
func withOrphanStopFailed(reason string) string {
	if dbDumpReasonHead(reason) == reason {
		return reason + ": " + dbDumpOrphanNote
	}
	return reason + "; " + dbDumpOrphanNote
}

// dbDumpOrphanNote ends the reason of a dump whose process may still be
// running inside the container. The page translates it by this exact text.
const dbDumpOrphanNote = "orphan stop failed"

func dbDumpLeftRunning(reason string) bool {
	return strings.HasSuffix(reason, ": "+dbDumpOrphanNote) || strings.HasSuffix(reason, "; "+dbDumpOrphanNote)
}

// publishBytes sends the stream's byte counter to the container's card,
// throttled, so the bar moves while a dump runs.
func (a *dbDumpAdapter) publishBytes() restic.ProgressWatcher {
	var last time.Time
	return func(p restic.Progress) {
		if now := time.Now(); now.Sub(last) >= dbDumpProgressEvery {
			last = now
			a.publishStage("dbdump", int64(p.BytesDone)) //nolint:gosec // G115: restic's byte counter of one dump, nowhere near MaxInt64
		}
	}
}

// publishStage goes straight to the progress store rather than through the
// context's sink, which carries the surrounding backup's percentage.
func (a *dbDumpAdapter) publishStage(stage string, bytes int64) {
	a.svc.publishDBDumpStage(a.progressKey, "backup", stage, a.startedAt, bytes)
}

// publishDBDumpStage marks a container's progress entry with the dump step that
// is running and how many bytes of the stream have moved.
func (s *Service) publishDBDumpStage(key, phase, stage string, startedAt, bytes int64) {
	if s.progress == nil {
		return
	}
	s.progress.Publish(progress.Event{
		Key:       key,
		Phase:     phase,
		Stage:     stage,
		Bytes:     bytes,
		Active:    true,
		StartedAt: startedAt,
	})
}

// dbDumpReasonText maps a helper reason id to the one run reason it stands
// for, with the tool's own message behind it when there is one.
func dbDumpReasonText(engine dbdump.Engine, reasonID, detail string) string {
	reason := store.ReasonDBDumpHelper
	switch reasonID {
	case dbdump.ReasonAuth:
		reason = store.ReasonDBDumpAuth
	case dbdump.ReasonPrivileges:
		reason = store.ReasonDBDumpPrivileges
	case dbdump.ReasonUnreachable:
		reason = store.ReasonDBDumpUnreachable
	case dbdump.ReasonNoClient:
		reason = store.ReasonDBDumpNoClient
	case dbdump.ReasonSecret:
		reason = store.ReasonDBDumpSecret
	case dbdump.ReasonNoCredentials:
		reason = missingLoginReason(engine)
	case dbdump.ReasonNotRunning:
		reason = store.ReasonDBDumpNotRunning
	case dbdump.ReasonNeedsUpgrade:
		reason = store.ReasonDBDumpNeedsUpgrade
	case dbdump.ReasonTimeout:
		reason = store.ReasonDBDumpTimeout
	case dbdump.ReasonEmpty:
		reason = store.ReasonDBDumpEmpty
	case dbdump.ReasonIncomplete:
		reason = store.ReasonDBDumpIncomplete
	case dbdump.ReasonTool:
		reason = store.ReasonDBDumpTool
	case dbdump.ReasonDocker:
		reason = store.ReasonDBDumpDocker
	case dbdump.ReasonWrite:
		reason = store.ReasonDBDumpRepository
	case dbdump.ReasonCancelled:
		reason = store.ReasonCancelled
	}
	if detail != "" {
		return reason + ": " + detail
	}
	return reason
}

// missingLoginReason names the database where the remedy depends on it: each of
// these takes its login from variables of its own.
func missingLoginReason(engine dbdump.Engine) string {
	switch engine {
	case dbdump.EngineRedis:
		return store.ReasonDBDumpRedisLogin
	case dbdump.EngineValkey:
		return store.ReasonDBDumpValkeyLogin
	case dbdump.EngineMongoDB:
		return store.ReasonDBDumpMongoDBLogin
	}
	return store.ReasonDBDumpNoCredentials
}

// forgetDBDumpSeries applies the retention policy to a container's dumps as
// their own series and without pruning: the container's own pass right after
// it reclaims the space of both in one go. A renamed container's dumps age
// with it, by the same alias rule that decides which volume snapshots it owns.
func (s *Service) forgetDBDumpSeries(ctx context.Context, repo string, settings store.Settings, mode restic.Mode, name, targetID string) {
	p := s.retentionPolicyForRef(settings, "containers", s.refFor(settings, "containers", repo))
	if !p.Any() || s.primaryIsImmutable("containers", repo) || isBeforeRestore(ctx) {
		return
	}
	hold := anomalyScope{Kind: anomalyScopeDump, ID: targetID}
	held, why, hErr := s.anomalies.RetentionHeld(ctx, hold)
	if hErr != nil {
		log.Printf("api: retention of the database dumps of %q skipped: the anomaly check failed: %v", name, hErr) //nolint:gosec // G706: name is %q-quoted
		s.notifyRetentionFailed(ctx, "containers", dbDumpIdentityPrefix+name,
			"the anomaly check could not run, so nothing was deleted: "+scrubError(hErr))
		return
	}
	if held {
		log.Printf("api: retention of the database dumps of %q paused: %s", name, why) //nolint:gosec // G706: name is %q-quoted
		return
	}
	tags, ok := s.retentionTagsFor(ctx, repo, mode, s.containerDumpIdentity(name))
	if !ok {
		return
	}
	if err := s.forgetWithLockHeal(ctx, repo, p, mode, tags, false); err != nil {
		log.Printf("api: retention of the database dumps of %q failed (the backup is safe): %v", name, err) //nolint:gosec // G706: name is %q-quoted
	}
}

// roundTally collects what one scheduled round has to name in its single
// summary although no item failed: the dumps that failed, the backups that
// could not read some files, and the ones that wait for their app.
type roundTally struct {
	mu         sync.Mutex
	failed     []string
	incomplete []string
	deferred   []string
}

type roundTallyKey struct{}

// withRoundTally marks ctx as one scheduled round. It belongs where the round
// suppresses the per-item messages, and the same ctx has to reach
// ScheduledNotifyResult.
func withRoundTally(ctx context.Context) context.Context {
	return context.WithValue(ctx, roundTallyKey{}, &roundTally{})
}

func roundTallyFrom(ctx context.Context) *roundTally {
	t, _ := ctx.Value(roundTallyKey{}).(*roundTally)
	return t
}

func (t *roundTally) add(name string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.failed = append(t.failed, name)
}

// addIncomplete records a backup that went through without some files, as
// the line the summary lists it with.
func (t *roundTally) addIncomplete(line string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.incomplete = append(t.incomplete, line)
}

// addDeferred records a backup that waits for its app, as the line the
// summary lists it with.
func (t *roundTally) addDeferred(line string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.deferred = append(t.deferred, line)
}

// take is what the round's summary appends, empty when every dump went
// through, every backup read all its files and none waits for its app. It
// empties the tally, so rounds that overlap and share it name each one once.
func (t *roundTally) take() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	dumps, incomplete, deferred := t.failed, t.incomplete, t.deferred
	t.failed, t.incomplete, t.deferred = nil, nil, nil
	var out []string
	if len(dumps) > 0 {
		names, tail := dumps, ""
		if len(names) > maxListedFailures {
			names, tail = names[:maxListedFailures], fmt.Sprintf(", +%d more", len(names)-maxListedFailures)
		}
		what := "database dumps failed"
		if len(dumps) == 1 {
			what = "database dump failed"
		}
		out = append(out, fmt.Sprintf("%d %s: %s%s", len(dumps), what, strings.Join(names, ", "), tail))
	}
	if len(incomplete) > 0 {
		what := "backups hold less than they should, and older backups were kept:"
		if len(incomplete) == 1 {
			what = "backup holds less than it should, and older backups were kept:"
		}
		out = append(out, fmt.Sprintf("%d %s", len(incomplete), what))
		for i, line := range incomplete {
			if i == maxListedFailures {
				out = append(out, fmt.Sprintf("+%d more", len(incomplete)-maxListedFailures))
				break
			}
			out = append(out, line)
		}
	}
	if len(deferred) > 0 {
		what := "backups wait for their app and are tried again on their own:"
		if len(deferred) == 1 {
			what = "backup waits for its app and is tried again on its own:"
		}
		out = append(out, fmt.Sprintf("%d %s", len(deferred), what))
		for i, line := range deferred {
			if i == maxListedFailures {
				out = append(out, fmt.Sprintf("+%d more", len(deferred)-maxListedFailures))
				break
			}
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// ScheduledRounds hands the scheduler's per-domain rounds the context their
// items and their summary share, which is where a failed dump is tallied in
// summary mode. Rounds of one domain that overlap, such as a per-item schedule
// firing during the domain run, share one tally.
type ScheduledRounds struct {
	mu   sync.Mutex
	open map[string]*scheduledRound
}

type scheduledRound struct {
	ctx  context.Context
	open int
}

func NewScheduledRounds() *ScheduledRounds {
	return &ScheduledRounds{open: map[string]*scheduledRound{}}
}

// Begin opens a round of domain.
func (r *ScheduledRounds) Begin(domain string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if round, ok := r.open[domain]; ok {
		round.open++
		return
	}
	r.open[domain] = &scheduledRound{ctx: withRoundTally(context.Background()), open: 1}
}

// Context is the base context for an item of domain's open round.
func (r *ScheduledRounds) Context(domain string) context.Context {
	r.mu.Lock()
	defer r.mu.Unlock()
	if round, ok := r.open[domain]; ok {
		return round.ctx
	}
	return context.Background()
}

// End closes a round of domain and returns the context its summary goes out
// with.
func (r *ScheduledRounds) End(domain string) context.Context {
	r.mu.Lock()
	defer r.mu.Unlock()
	round, ok := r.open[domain]
	if !ok {
		return context.Background()
	}
	if round.open--; round.open == 0 {
		delete(r.open, domain)
	}
	return round.ctx
}

// notifyDBDumpFailed reports a failed dump once the backup around it has its
// own result, so the message can say whether the files made it. A dump that
// keeps failing for the same reason is reported once; the run rows and the
// badge carry the repeats.
func (s *Service) notifyDBDumpFailed(ctx context.Context, targetID, name string, o backup.DBDumpOutcome, backupOK bool) {
	if o.Status != "failed" || dbDumpReasonHead(o.Reason) == store.ReasonCancelled {
		return
	}
	// The backup after the dump may have been cancelled, which ends ctx.
	ctx = context.WithoutCancel(ctx)
	c, err := s.NotifyConfig()
	if err != nil || !c.Active() {
		return
	}
	if s.dbDumpFailedBefore(targetID, o) {
		return
	}
	if tally := roundTallyFrom(ctx); tally != nil && c.ScheduledSummary && notify.MessagesSuppressed(ctx) {
		tally.add(name)
		return
	}

	outcome := "The files backup of the container succeeded."
	if !backupOK {
		outcome = "The files backup of the container failed as well; see its own message."
	}
	msg := fmt.Sprintf("Database dump of container %q failed: %s. %s", name, dbDumpFailureSentence(o.Reason), outcome)
	if dbDumpLeftRunning(o.Reason) {
		msg += " The dump may still be running inside the container until its time limit."
	}
	// The detail can quote row data, so it stays in the run row: a webhook, a
	// chat room and a mailbox are not where a database error belongs.
	notify.Send(notify.WithHealthchecksSuppressed(ctx), c, "containers",
		notify.Event{Title: "BombVault: database dump FAILED", Message: msg, OK: false, ItemResult: true})
}

// dbDumpFailedBefore reports whether the target's previous dump run already
// failed for the same reason.
func (s *Service) dbDumpFailedBefore(targetID string, o backup.DBDumpOutcome) bool {
	runs, err := s.store.RecentRunsOfKind(targetID, "dbdump", 2)
	if err != nil {
		log.Printf("api: database dump: read the previous run: %v", err)
		return false
	}
	for _, r := range runs {
		if r.ID == o.RunID {
			continue
		}
		return r.Status == "failed" && dbDumpReasonHead(r.Error) == dbDumpReasonHead(o.Reason)
	}
	return false
}

// dbDumpReasonConstants are the reasons a dump run can carry. A stored reason
// is one of them, optionally followed by the tool's message.
var dbDumpReasonConstants = []string{
	store.ReasonDBDumpAuth, store.ReasonDBDumpPrivileges, store.ReasonDBDumpUnreachable,
	store.ReasonDBDumpNoClient, store.ReasonDBDumpSecret, store.ReasonDBDumpNoCredentials,
	store.ReasonDBDumpRedisLogin, store.ReasonDBDumpValkeyLogin, store.ReasonDBDumpMongoDBLogin,
	store.ReasonDBDumpNotRunning, store.ReasonDBDumpNeedsUpgrade, store.ReasonDBDumpTimeout,
	store.ReasonDBDumpBackupCap, store.ReasonDBDumpStalled, store.ReasonDBDumpEmpty,
	store.ReasonDBDumpIncomplete, store.ReasonDBDumpTool, store.ReasonDBDumpDocker,
	store.ReasonDBDumpRepository, store.ReasonDBDumpHelper, store.ReasonDBDumpMismatch,
	store.ReasonDBDumpLeftover, store.ReasonCancelled,
}

// dbDumpReasonHead returns the constant a stored reason starts with, so two
// failures compare on what went wrong rather than on the tool's message.
func dbDumpReasonHead(reason string) string {
	for _, known := range dbDumpReasonConstants {
		if reason == known || strings.HasPrefix(reason, known+": ") {
			return known
		}
	}
	return reason
}

// dbImportFailedHead matches an import the tool refused up to the folder it
// kept; the tool's own stderr follows.
var dbImportFailedHead = regexp.MustCompile(`^` + regexp.QuoteMeta(store.ReasonDBImportFailed) + `: .*?\.bombvault-before-import-\d{8}-\d{6}`)

// shareableRunError is a run's error as it may leave the session gate, in the
// diagnostics bundle, the log, the widget feed and the weekly digest. What a
// database tool says itself can quote a row, so a dump or an import keeps only
// what BombVault wrote.
func shareableRunError(kind, text string) string {
	switch kind {
	case "dbdump":
		return dbDumpReasonHead(text)
	case "dbimport":
		if head := dbImportFailedHead.FindString(text); head != "" {
			return head
		}
	}
	return text
}

// dbDumpFailureSentence is the reason as a notification says it, without the
// head every dump failure shares and without the tool's own message.
func dbDumpFailureSentence(reason string) string {
	return strings.TrimPrefix(dbDumpReasonHead(reason), "database dump failed: ")
}

// DBDumpView is one database dump as the container's dump list shows it.
type DBDumpView struct {
	ID        string   `json:"id"`
	Time      string   `json:"time"`
	Engine    string   `json:"engine"`
	Image     string   `json:"image"`
	Version   string   `json:"version"`
	Databases []string `json:"databases"`
	Bytes     int64    `json:"bytes"`
	// Damaged marks a snapshot a failed dump left behind: it can be deleted and
	// nothing else.
	Damaged bool `json:"damaged"`
	// PairedSnapshotID is the local volume snapshot taken in the same backup.
	// The client matches it against a snapshot's original, else its id, so the
	// pairing also shows on an off-site source, where every snapshot was copied
	// under a new id.
	PairedSnapshotID string `json:"pairedSnapshotId,omitempty"`
}

// dbDumpSnapshot is a dump as the list shows it plus what only the download
// needs: the paths restic stored, which say whether the snapshot really holds
// this container's stream.
type dbDumpSnapshot struct {
	view  DBDumpView
	paths []string
	runID string
	// items is how many tables, collections or keys the server held when the
	// dump was taken, nil when it did not say.
	items *int64
}

// path is where the snapshot of a dump of name keeps the stream.
func (d dbDumpSnapshot) path(name string) string {
	return dbDumpStdinPath(name, dbdump.Engine(d.view.Engine))
}

// dbDumpSource is the repository a container's dumps were resolved to, carried
// along so a download does not resolve it a second time.
type dbDumpSource struct {
	repo string
	mode restic.Mode
}

// DBDumps lists a container's database dumps in the given source, newest first.
func (s *Service) DBDumps(ctx context.Context, name, source string) ([]DBDumpView, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, fmt.Errorf("read settings: %w", err)
	}
	dumps, _, err := s.dbDumpsOf(ctx, settings, name, source)
	if err != nil {
		return nil, err
	}
	out := make([]DBDumpView, 0, len(dumps))
	for _, d := range dumps {
		out = append(out, d.view)
	}
	return out, nil
}

func (s *Service) dbDumpsOf(ctx context.Context, settings store.Settings, name, source string) ([]dbDumpSnapshot, dbDumpSource, error) {
	if !validResourceName(name) {
		return nil, dbDumpSource{}, errors.New("invalid container name")
	}
	if !validItemSource(source) {
		return nil, dbDumpSource{}, errInvalidItemSource
	}
	repo, err := s.containerRepoForName(settings, name, source)
	if err != nil {
		return nil, dbDumpSource{}, err
	}
	src := dbDumpSource{repo: repo, mode: s.repoModeFor(settings, "containers", source, repo)}
	snaps, err := s.snapshotsOwnedBy(ctx, repo, src.mode, s.containerDumpIdentity(name))
	if err != nil {
		return nil, dbDumpSource{}, err
	}
	damaged, err := s.damagedDBDumpSnapshots(name)
	if err != nil {
		return nil, dbDumpSource{}, err
	}

	dumps := make([]dbDumpSnapshot, 0, len(snaps))
	runIDs := make([]string, 0, len(snaps))
	// restic reports oldest first and the list reads newest first.
	for i := len(snaps) - 1; i >= 0; i-- {
		sn := snaps[i]
		view, runID := dbDumpViewOf(sn)
		view.Damaged = damaged[sn.ID] || (sn.Original != "" && damaged[sn.Original])
		dumps = append(dumps, dbDumpSnapshot{view: view, paths: sn.Paths, runID: runID, items: dbDumpItemsOf(sn.Tags)})
		if runID != "" {
			runIDs = append(runIDs, runID)
		}
	}

	paired, err := s.store.BackupSnapshotsOfRuns(runIDs)
	if err != nil {
		return nil, dbDumpSource{}, err
	}
	for i := range dumps {
		dumps[i].view.PairedSnapshotID = paired[dumps[i].runID]
	}
	return dumps, src, nil
}

// dbDumpViewOf reads a dump snapshot's tags into its row and returns the id of
// the backup run the dump was taken for.
func dbDumpViewOf(sn restic.Snapshot) (DBDumpView, string) {
	v := DBDumpView{ID: sn.ID, Time: sn.Time, Databases: []string{}}
	if sn.Summary != nil {
		v.Bytes = int64(sn.Summary.TotalBytesProcessed) //nolint:gosec // G115: one dump stream, nowhere near MaxInt64
	}
	var runID string
	for _, t := range sn.Tags {
		switch {
		case strings.HasPrefix(t, dbDumpEngineTagPrefix):
			v.Engine = strings.TrimPrefix(t, dbDumpEngineTagPrefix)
		case strings.HasPrefix(t, dbDumpImageTagPrefix):
			v.Image = strings.TrimPrefix(t, dbDumpImageTagPrefix)
		case strings.HasPrefix(t, dbDumpVersionTagPrefix):
			v.Version = strings.TrimPrefix(t, dbDumpVersionTagPrefix)
		case strings.HasPrefix(t, dbDumpNameTagPrefix):
			v.Databases = append(v.Databases, strings.TrimPrefix(t, dbDumpNameTagPrefix))
		case strings.HasPrefix(t, dbDumpRunTagPrefix):
			runID = strings.TrimPrefix(t, dbDumpRunTagPrefix)
		}
	}
	return v, runID
}

// dbDumpItemsOf reads how much a dump holds from its snapshot's tags.
func dbDumpItemsOf(tags []string) *int64 {
	for _, t := range tags {
		if v, ok := strings.CutPrefix(t, dbDumpItemsTagPrefix); ok {
			if n, err := strconv.ParseInt(v, 10, 64); err == nil {
				return &n
			}
		}
	}
	return nil
}

// damagedDBDumpSnapshots are the snapshots this container's failed dumps left
// behind. A container without a target row has no runs and so no leftovers.
func (s *Service) damagedDBDumpSnapshots(name string) (map[string]bool, error) {
	tg, err := s.store.GetTargetByContainer(name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read this container's dump runs: %w", err)
	}
	return s.store.FailedDBDumpSnapshots(tg.ID)
}

// What a picked dump can be refused for, as sentinels so an import can name
// the reason the page translates.
var (
	errDBDumpDamaged = errors.New("damaged and can only be deleted")
	errNotADBDump    = errors.New("not a database dump of this container")
	errDBDumpPath    = errors.New("does not hold this container's dump")
)

// dbDumpFor picks one of a container's dumps and refuses what neither a
// download nor a save may touch: a snapshot that is not one of its dumps, one a
// failed dump left behind, one that does not hold this container's stream.
func (s *Service) dbDumpFor(ctx context.Context, settings store.Settings, name, source, snapshotID string) (dbDumpSnapshot, dbDumpSource, error) {
	if !backup.ValidSnapshotID(snapshotID) {
		return dbDumpSnapshot{}, dbDumpSource{}, backup.ErrInvalidSnapshotID
	}
	dumps, src, err := s.dbDumpsOf(ctx, settings, name, source)
	if err != nil {
		return dbDumpSnapshot{}, dbDumpSource{}, err
	}
	for _, d := range dumps {
		if d.view.ID != snapshotID {
			continue
		}
		switch {
		case d.view.Damaged:
			return dbDumpSnapshot{}, dbDumpSource{}, fmt.Errorf("snapshot %s is %w", shortID(snapshotID), errDBDumpDamaged)
		case !slices.Contains(d.paths, d.path(name)):
			return dbDumpSnapshot{}, dbDumpSource{}, fmt.Errorf("snapshot %s %w", shortID(snapshotID), errDBDumpPath)
		}
		return d, src, nil
	}
	return dbDumpSnapshot{}, dbDumpSource{}, fmt.Errorf("snapshot %s is %w", shortID(snapshotID), errNotADBDump)
}

// DBDumpDownloadName names a dump on its way out of BombVault, so two dumps of
// one container never collide in a download folder.
func DBDumpDownloadName(name string, v DBDumpView, gz bool) string {
	out := name
	if at, err := time.Parse(time.RFC3339, v.Time); err == nil {
		out += "-" + at.Format("20060102-150405")
	}
	out += "-" + shortID(v.ID) + dbdump.Engine(v.Engine).FileExt()
	if gz {
		out += ".gz"
	}
	return out
}

// codePhonePlainDump is the code of errPhonePlainDump, which the app words
// with the place where the password is set.
const codePhonePlainDump = "phone-plain-dump"

// errPhonePlainDump refuses a paired phone a dump that would leave the server
// unencrypted. The phone's words are all it takes to ask for one.
var errPhonePlainDump = errors.New("a paired phone downloads a dump only once a password locks it; set one in the web interface under Settings, Security")

// DownloadDBDump streams one dump to w, gzip-compressed in the stream when
// asked and sealed around that. A paired phone's words are all it takes to ask
// for one, so its copy is locked with the password. onResolved is called once
// every refusal has passed, so the handler can name the attachment before the
// first byte leaves. check runs the refusals and returns without streaming,
// which is what the browser asks before it starts a native download.
func (s *Service) DownloadDBDump(ctx context.Context, name, source, snapshotID string, gz, check bool, onResolved func(attachment, contentType string), w io.Writer) error {
	settings, err := s.store.GetSettings()
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}
	// Resolved before anything else: with sealing on but broken, a plaintext
	// stream must never start under a sealed name.
	sealFor := s.ownKeysSeal
	if pairedContext(ctx) {
		sealFor = s.exportSeal
	}
	seal, err := sealFor(settings)
	if err != nil {
		return err
	}
	if !seal.on() && pairedContext(ctx) {
		return errPhonePlainDump
	}
	dump, src, err := s.dbDumpFor(ctx, settings, name, source, snapshotID)
	if err != nil {
		return err
	}
	if check {
		return nil
	}
	file := DBDumpDownloadName(name, dump.view, gz)
	if onResolved != nil {
		contentType := "application/octet-stream"
		switch {
		case gz:
			contentType = "application/gzip"
		case dbdump.Engine(dump.view.Engine).FileExt() == ".sql":
			contentType = "application/sql"
		}
		onResolved(seal.attachment(file, contentType))
	}

	sealed := seal.stream(w, func() string { return file })
	var dst io.Writer = sealed
	var gzW *gzip.Writer
	if gz {
		gzW = gzip.NewWriter(sealed)
		dst = gzW
	}

	log.Printf("api: database dump of %q: streaming snapshot %s to a download", name, shortID(snapshotID)) //nolint:gosec // G706: name is %q-quoted
	if err := s.engine.DumpRaw(ctx, src.repo, snapshotID, dump.path(name), dst, src.mode); err != nil {
		return err
	}
	if gzW != nil {
		if err := gzW.Close(); err != nil {
			return err
		}
	}
	return sealed.Close()
}

// On Unraid a saved dump belongs to nobody:users like everything else on a
// share, so it opens over SMB without a detour through the console. Other
// hosts have no such convention and keep the owner of this process.
const (
	dbDumpFileUID  = 99
	dbDumpFileGID  = 100
	dbDumpFileMode = 0o640
)

// dbDumpDirMode lets every share user manage what a save puts into a folder
// BombVault created for it.
const dbDumpDirMode = 0o775

func (s *Service) dbDumpChownFn() func(*os.File, int, int) error {
	if s.dbDumpChown != nil {
		return s.dbDumpChown
	}
	return (*os.File).Chown
}

// openCreatedDir opens a directory this process has just created, refusing it
// when the name no longer leads to that directory. A share user can swap the
// entry for a link, and a mode or owner set by name would land on its target.
func openCreatedDir(dir string) (*os.File, error) {
	d, err := os.Open(dir) //nolint:gosec // G304: a directory this process created
	if err != nil {
		return nil, err
	}
	opened, err := d.Stat()
	if err == nil {
		var named os.FileInfo
		named, err = os.Lstat(dir)
		if err == nil && (!opened.IsDir() || !os.SameFile(opened, named)) {
			err = fmt.Errorf("%s was replaced while it was set up", dir)
		}
	}
	if err != nil {
		_ = d.Close()
		return nil, err
	}
	return d, nil
}

// ensureSaveFolder creates what is missing of target for the share user. A
// folder that already exists is the user's own and keeps its mode and owner.
func (s *Service) ensureSaveFolder(target string) error {
	var missing []string
	for dir := target; ; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(dir); err == nil {
			break
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		missing = append(missing, dir)
	}
	if len(missing) == 0 {
		return nil
	}
	if err := os.MkdirAll(target, dbDumpDirMode); err != nil { //nolint:gosec // G301: share users manage the folder, see dbDumpDirMode
		return err
	}
	for _, dir := range missing {
		if err := s.giveToShareUser(dir); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) giveToShareUser(dir string) error {
	d, err := openCreatedDir(dir)
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()
	// The umask of this process would otherwise take the group's write away.
	if err := d.Chmod(dbDumpDirMode); err != nil {
		return err
	}
	if err := s.chownToShareUser(d); err != nil {
		log.Printf("api: save database dump: %s keeps this process's ownership: %v", dir, err) //nolint:gosec // G706: a folder under the host mount the user picked
	}
	return nil
}

// dbDumpSavePlan is everything StartSaveDBDumpToPath resolved while the request
// was still open, so the detached run only has to write.
type dbDumpSavePlan struct {
	src   dbDumpSource
	dump  DBDumpView
	path  string
	final string
	gz    bool
}

// StartSaveDBDumpToPath writes one dump into a folder on the server. It runs
// under its own run kind, so a failed save does not colour the container's
// backup history; validation happens before it returns and the writing runs
// detached, like a restore into a folder. It returns the file the dump will
// appear as.
func (s *Service) StartSaveDBDumpToPath(ctx context.Context, name, source, snapshotID, targetSubPath string, gz bool) (string, bool, error) {
	if !s.batchActive.CompareAndSwap(false, true) {
		return "", false, nil
	}
	plan, err := s.prepareSaveDBDump(ctx, name, source, snapshotID, targetSubPath, gz)
	if err != nil {
		s.batchActive.Store(false)
		return "", false, err
	}
	bctx := context.WithoutCancel(ctx)
	rkey := "container:" + name
	go func() {
		var runID string
		defer s.recoverOperation("save database dump: "+name, nil, func(msg string) {
			s.finishRestoreRun(runID, "", errors.New(msg))
		})
		defer s.batchActive.Store(false)
		tctx, tcancel := context.WithTimeout(bctx, restoreTimeout)
		defer tcancel()
		rctx, cancel := context.WithCancel(tctx)
		defer cancel()
		s.registerCancel(rkey, cancel)
		defer s.unregisterCancel(rkey)
		runID = s.beginDBDumpRun(name, "dbdumpsave", "save database dump")
		pctx, startedAt := s.progBeginStage(rctx, rkey, "restore", "dbdumpsave")
		written, serr := s.saveDBDump(pctx, plan, rkey, startedAt)
		s.progEndStage(rkey, "restore", "dbdumpsave", serr == nil, startedAt)
		s.finishSaveDBDumpRun(runID, plan.dump.ID, written, serr)
		if serr != nil {
			log.Printf("api: save database dump of %q failed: %v", name, serr) //nolint:gosec // G706: name is %q-quoted
		}
	}()
	return plan.final, true, nil
}

func (s *Service) prepareSaveDBDump(ctx context.Context, name, source, snapshotID, targetSubPath string, gz bool) (dbDumpSavePlan, error) {
	target, err := paths.ResolveForWrite(s.cfg.HostMountRoot, targetSubPath)
	if err != nil {
		return dbDumpSavePlan{}, s.folderRefusal(targetSubPath, err, "invalid target folder: must be a relative subpath under the host mount")
	}
	if err := s.guardRestoreFolder(target); err != nil {
		return dbDumpSavePlan{}, err
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return dbDumpSavePlan{}, fmt.Errorf("read settings: %w", err)
	}
	dump, src, err := s.dbDumpFor(ctx, settings, name, source, snapshotID)
	if err != nil {
		return dbDumpSavePlan{}, err
	}
	if pairedContext(ctx) && !paths.EmptyOrMissing(target) {
		return dbDumpSavePlan{}, errPairedFolderInUse
	}
	if err := s.ensureSaveFolder(target); err != nil {
		return dbDumpSavePlan{}, fmt.Errorf("create target folder: %w", err)
	}
	final := filepath.Join(target, DBDumpDownloadName(name, dump.view, gz))
	if _, err := os.Stat(final); err == nil {
		return dbDumpSavePlan{}, fmt.Errorf("%s already exists in that folder", filepath.Base(final))
	}
	return dbDumpSavePlan{src: src, dump: dump.view, path: dump.path(name), final: final, gz: gz}, nil
}

// saveDBDump writes the dump beside its final name and publishes it with a
// rename, so a half-written file is never mistaken for a dump. It answers with
// the size of the file it left behind.
func (s *Service) saveDBDump(ctx context.Context, plan dbDumpSavePlan, key string, startedAt int64) (int64, error) {
	unlock := s.lockDomainFor("containers", "restore")
	defer unlock()

	partial := plan.final + ".partial"
	// A partial file here is what a save killed with the process left behind:
	// batchActive admits no second save that could be writing it.
	if err := os.Remove(partial); err != nil && !errors.Is(err, os.ErrNotExist) {
		return 0, err
	}
	f, err := os.OpenFile(partial, os.O_CREATE|os.O_EXCL|os.O_WRONLY, dbDumpFileMode) //nolint:gosec // G304: a name built from the container and the snapshot, inside a folder paths.Resolve contained
	if err != nil {
		return 0, err
	}
	if cErr := s.chownToShareUser(f); cErr != nil {
		log.Printf("api: save database dump: %s keeps this process's ownership: %v", filepath.Base(partial), cErr) //nolint:gosec // G706: a name this process built
	}

	written, err := s.streamDBDumpInto(ctx, plan, f, key, startedAt)
	if cErr := f.Close(); err == nil {
		err = cErr
	}
	if err == nil {
		err = os.Rename(partial, plan.final)
	}
	if err != nil {
		if rErr := os.Remove(partial); rErr != nil && !errors.Is(rErr, os.ErrNotExist) {
			log.Printf("api: save database dump: the unfinished file could not be removed: %v", rErr)
		}
		return 0, err
	}
	return written, nil
}

func (s *Service) streamDBDumpInto(ctx context.Context, plan dbDumpSavePlan, f *os.File, key string, startedAt int64) (int64, error) {
	counted := &countingWriter{w: f, publish: func(n int64) {
		s.publishDBDumpStage(key, "restore", "dbdumpsave", startedAt, n)
	}}
	var dst io.Writer = counted
	var gzW *gzip.Writer
	if plan.gz {
		gzW = gzip.NewWriter(counted)
		dst = gzW
	}
	if err := s.engine.DumpRaw(ctx, plan.src.repo, plan.dump.ID, plan.path, dst, plan.src.mode); err != nil {
		return 0, err
	}
	if gzW != nil {
		if err := gzW.Close(); err != nil {
			return 0, err
		}
	}
	return counted.written, f.Sync()
}

// countingWriter reports how far a stream has come, throttled, so a save of a
// multi-gigabyte dump shows movement on the container's card.
type countingWriter struct {
	w       io.Writer
	publish func(bytes int64)
	written int64
	last    time.Time
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.written += int64(n)
	if now := time.Now(); now.Sub(c.last) >= dbDumpProgressEvery {
		c.last = now
		c.publish(c.written)
	}
	return n, err
}

// beginDBDumpRun opens a run row of its own kind for work on a dump, so the
// run history says a dump was saved or imported instead of counting it as a
// restore. what names the work in the log.
func (s *Service) beginDBDumpRun(name, kind, what string) string {
	tg, err := s.store.GetTargetByContainer(name)
	if err != nil {
		log.Printf("api: %s: no target row for %q, the outcome stays out of the run history: %v", what, name, err) //nolint:gosec // G706: name is %q-quoted
		return ""
	}
	runID, err := runsAdapter{st: s.store, ctx: context.Background()}.Start(tg.ID, kind)
	if err != nil {
		log.Printf("api: %s: record the run start for %q failed: %v", what, name, err) //nolint:gosec // G706: name is %q-quoted
		return ""
	}
	return runID
}

// finishSaveDBDumpRun closes a save run with the size of the file it wrote, the
// number the run history and the activity log put in the line. A save that
// failed or was cancelled ends like any other restore-side run.
func (s *Service) finishSaveDBDumpRun(runID, snapshotID string, written int64, serr error) {
	if serr != nil {
		s.finishRestoreRun(runID, "", serr)
		return
	}
	if runID == "" {
		return
	}
	if err := (runsAdapter{st: s.store, ctx: context.Background()}).Finish(runID, "success", backup.Summary{SnapshotID: snapshotID, Bytes: written}, ""); err != nil {
		log.Printf("api: save database dump: record the run result failed: %v", err)
	}
}

// chownToShareUser hands a file BombVault wrote to the Unraid share user. It
// does nothing elsewhere, where uid 99 is an arbitrary account.
func (s *Service) chownToShareUser(f *os.File) error {
	if s.platformFn().Kind() != platform.KindUnraid {
		return nil
	}
	return s.dbDumpChownFn()(f, dbDumpFileUID, dbDumpFileGID)
}
