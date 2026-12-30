// Command bombvault is the single static binary: it loads config, opens the
// SQLite store, wires the real adapters into the backup service, starts the
// per-domain scheduler, and serves the JSON API + embedded React SPA.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/boot"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/hostsnap"
	"github.com/junkerderprovinz/bombvault/internal/logring"
	"github.com/junkerderprovinz/bombvault/internal/nodelink"
	"github.com/junkerderprovinz/bombvault/internal/notify"
	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/progress"
	"github.com/junkerderprovinz/bombvault/internal/schedule"
	"github.com/junkerderprovinz/bombvault/internal/spike"
	"github.com/junkerderprovinz/bombvault/internal/sshconn"
	"github.com/junkerderprovinz/bombvault/internal/store"
	"github.com/junkerderprovinz/bombvault/internal/virshcli"
	"github.com/junkerderprovinz/bombvault/internal/zfs"
	web "github.com/junkerderprovinz/bombvault/web"
)

func main() {
	// Docker HEALTHCHECK entry (#60): `bombvault healthcheck` probes the local API
	// and exits 0/1 so auto-heal tools can restart a wedged container. Handled
	// before run() so it never touches the store, scheduler or server.
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	// The database dump helper restic starts for `backup --stdin-from-command`.
	// Handled here for the same reason as the healthcheck: it must touch no
	// config, no store and no log ring, and its stdout belongs to the dump.
	if len(os.Args) > 1 && os.Args[1] == "dbdump-stream" {
		os.Exit(runDBDumpStream(context.Background(), os.Args[2:], os.Stdout, os.Stderr, defaultDBDumpDeps()))
	}
	// The helper that streams a self-built image into its backup, started by
	// restic as well.
	if len(os.Args) > 1 && os.Args[1] == "image-stream" {
		os.Exit(runImageStream(context.Background(), os.Args[2:], os.Stdout, os.Stderr, defaultImageStreamDeps()))
	}
	// The port check of a start test runs this binary in a container on the
	// test's isolated network, so it needs no tool from the app's image.
	if len(os.Args) > 1 && os.Args[1] == "tcp-probe" {
		os.Exit(tcpProbe(os.Args[2:], time.Second))
	}
	ignoreHangup()
	if err := run(); err != nil {
		log.Printf("fatal: %v", err)
		os.Exit(1)
	}
}

// healthcheck is the Docker HEALTHCHECK probe. It asks the engine's own
// /api/health endpoint (open, LAN trust model) whether it is serving and
// returns 0 on HTTP 200, non-zero otherwise, so an auto-heal tool (e.g.
// Autoheal / willfarrell) can restart a container whose engine has wedged. It
// reuses this binary, so the image needs no shell or curl.
//
// It probes only the listener the server opens, as config.Load reads the same
// variables: plain HTTP on PORT with HTTP_ONLY, HTTPS on HTTPS_PORT otherwise.
// The TrueNAS app gives both ports one number, and a plain request to the TLS
// listener there would log a handshake error on every probe.
func healthcheck() int {
	host := healthcheckHost(os.Getenv("BIND_HOST"))
	if config.Truthy(os.Getenv("HTTP_ONLY")) {
		return healthcheckAt("http://" + net.JoinHostPort(host, envOr("PORT", "3000")) + "/api/health")
	}
	return healthcheckAt("https://" + net.JoinHostPort(host, envOr("HTTPS_PORT", "3443")) + "/api/health")
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// healthcheckHost is where the probe finds the WebUI: loopback when it listens on
// every interface, else the one address it is bound to.
func healthcheckHost(bind string) string {
	if bind == "" || net.ParseIP(bind).IsUnspecified() {
		return "127.0.0.1"
	}
	return bind
}

// healthcheckAt returns 0 when url answers 200. The local certificate is
// self-signed, so verification is skipped: this is a liveness probe on the
// container's own address, not a trust boundary.
func healthcheckAt(url string) int {
	client := &http.Client{
		Timeout: 4 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // G402: loopback self-signed cert; liveness probe, not a trust boundary
		},
	}
	resp, err := client.Get(url) //nolint:gosec // G107: the container's own listen address from its environment, not user input
	if err == nil {
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			return 0
		}
	}
	fmt.Fprintln(os.Stderr, "bombvault: healthcheck failed: /api/health did not answer 200")
	return 1
}

// catchUpStartupDelay is how long after boot the anacron-style catch-up for
// missed scheduled backups waits before checking. Two minutes is enough for the
// Unraid array, Docker and any late-mounting backup shares to come up (backing
// up into a not-yet-mounted share would mis-fire), yet short enough that a
// missed overnight backup lands promptly. Fixed on purpose — a knob would
// mostly invite foot-guns; revisit only if real setups need longer.
const catchUpStartupDelay = 2 * time.Minute

// zfsStartupSweepBudget caps the boot-time hunt for snapshots an interrupted run
// left behind. Every call in it goes over SSH, so an unreachable host would
// otherwise keep the ZFS domain locked for the rest of the process's life.
const zfsStartupSweepBudget = 2 * time.Minute

// platformFor maps a detected/overridden platform.Kind to a concrete
// platform.Platform adapter. Every Kind BombVault knows about (Unraid,
// TrueNAS, generic) has a real implementation; only a genuinely unrecognized
// Kind (which platform.Detect should already have turned into KindGeneric —
// this default case exists as a defense-in-depth backstop, not an expected
// path) falls back to platform.Generic{} with a logged warning.
func platformFor(kind platform.Kind) platform.Platform {
	switch kind {
	case platform.KindUnraid:
		return platform.Unraid{}
	case platform.KindTrueNAS:
		return platform.TrueNAS{}
	case platform.KindGeneric:
		return platform.Generic{}
	case platform.KindAndroid:
		return platform.Android{}
	default:
		log.Printf("platform: unknown Kind %q — falling back to generic", kind) //nolint:gosec // G706: kind is %q-quoted
		return platform.Generic{}
	}
}

// logSchedulerTimezone records, once per start, which timezone every schedule is
// interpreted in. Without it the most common silent misconfiguration in a
// containerised deployment leaves no trace at all: with TZ unset, Go's
// time.Local is UTC, so a schedule the operator typed as "02:30" fires at 02:30
// UTC — 04:30 on a Central European summer wall clock. Nothing in the UI shows
// the difference, and a backup quietly running two hours late looks exactly like
// one running on time, which is why this belongs in the boot log rather than in
// a settings tooltip. The image ships tzdata, so any IANA zone name resolves.
//
// A TZ that does NOT resolve is reported separately and loudly: Go silently
// falls back to UTC for an unknown zone name, so "TZ=Europe/Berln" would
// otherwise look identical to not setting TZ at all.
func logSchedulerTimezone() {
	now := time.Now()
	name, _ := now.Zone()
	offset := now.Format("-07:00")
	tz := os.Getenv("TZ")
	switch {
	case tz == "":
		log.Print("scheduler: planning in UTC - TZ is NOT set, so a schedule entered as 02:30 fires at 02:30 UTC, not 02:30 on your wall clock. Set TZ (for example Europe/Berlin) if you want wall-clock times. On Unraid the system passes its own TZ into every container, so an empty one there means this container predates that and only needs recreating - do not add a TZ variable to the template, that would be a second one.")
	case name == "UTC" && tz != "UTC" && tz != "Etc/UTC":
		log.Printf("scheduler: TZ=%q did NOT resolve to a known zone, so planning fell back to UTC. Check the spelling against the IANA zone list (for example Europe/Berlin).", tz) //nolint:gosec // G706: tz is %q-quoted
	default:
		log.Printf("scheduler: planning in %s (TZ=%q, UTC%s) - a schedule entered as 02:30 fires at 02:30 on that clock", name, tz, offset) //nolint:gosec // G706: name/tz are %q- or zone-name values
	}
}

// roundItemErr is an item's error as a scheduled round counts it: a backup the
// user cancelled is no failure of the round, and its own run says cancelled. An
// entry with nowhere to back up to is one: nothing was backed up, and a monitor
// that hears success stays green for a server with no backups.
func roundItemErr(err error) error {
	if api.IsBackupCancelled(err) {
		return nil
	}
	return err
}

func run() error {
	// Send the standard logger to stdout so all runtime logs share ONE stream
	// with the ASCII banner (printed via fmt to stdout). Otherwise Docker/Unraid
	// interleaves stderr (log default) above the stdout banner.
	//
	// Tee'd through the log ring so the diagnostics bundle can carry the recent
	// output. A TEE, not a replacement: stdout stays exactly what it was, so
	// `docker logs` is unaffected and the ring is an extra copy rather than a
	// redirection of the log everyone already knows how to reach.
	log.SetOutput(logring.Default.Tee(os.Stdout))

	cfg, err := config.LoadFromEnv()
	if err != nil {
		return err
	}
	if cfg.Box.Locked() {
		err := waitForKey(&cfg)
		if errors.Is(err, context.Canceled) {
			return nil
		}
		if err != nil {
			return err
		}
	}
	st, err := boot.OpenStore(cfg)
	if err != nil {
		return err
	}
	defer func() { _ = st.DB().Close() }()

	dc, closeDocker, err := openDocker()
	if err != nil {
		return err
	}
	defer closeDocker()

	// libvirt over SSH (qemu+ssh://) — NO filesystem mount, so the container can
	// never interfere with the host VM Manager. Generate the SSH key on first run;
	// the user authorizes the public key on the host (shown in Settings). virsh
	// then runs ON the host over SSH.
	sc := sshconn.New(cfg.LibvirtHost, cfg.LibvirtSSHUser, cfg.LibvirtSSHPort, cfg.DataDir, cfg.LibvirtURI)
	cfg.Box.Follow("sshKey", func(bool) error { return cfg.Box.Lend(sc.KeyPath()) })
	if err := sc.EnsureKey(); err != nil {
		log.Printf("sshconn: ensure key: %v", err) // non-fatal: VM backup stays unavailable until fixed
	}
	// Write ~/.ssh/config so libvirt's qemu+ssh (external ssh binary) uses our key
	// + known_hosts + accept-new — it ignores the URI's keyfile/known_hosts params.
	if err := sc.WriteSSHConfig(); err != nil {
		log.Printf("sshconn: write ssh config: %v", err)
	}
	vc := virshcli.New(sc.VirshURI())

	// Detect (or honor cfg.PlatformOverride, i.e. the PLATFORM env var) which
	// host BombVault is running on, and map it to a concrete Platform adapter
	// (internal/platform): the appdata-fallback convention, cross-instance
	// restore-destination defaults, and the Unraid update-status reconcile
	// step. Unraid, TrueNAS and generic all have real implementations; only a
	// genuinely unrecognized override value falls back to Generic{} with a
	// logged warning rather than silently misbehaving.
	detectedKind := platform.Detect(context.Background(), cfg.PlatformOverride, cfg.FlashDir)
	// Always log the resolved Kind, not just on an override typo (the
	// unrecognized-value branches above): auto-detection's only Unraid signal
	// is one filesystem marker under cfg.FlashDir (config/plugins/dockerMan),
	// which requires the container's /host/boot mount to be present and
	// correctly pointed at the real flash drive. A genuinely Unraid host
	// whose mount is missing/misconfigured silently resolves to "generic"
	// and every Unraid-only feature goes dark with no boot-log trace of why —
	// this line is that trace, for every start, on every platform.
	if cfg.PlatformOverride != "" {
		log.Printf("platform: detected %q (PLATFORM override)", detectedKind)
	} else {
		log.Printf("platform: detected %q (auto; marker checked: %s)", detectedKind, filepath.Join(cfg.FlashDir, "config/plugins/dockerMan"))
	}
	if detectedKind == platform.KindAndroid {
		if err := platform.UseTools(cfg.DataDir, cfg.RcloneBinary); err != nil {
			log.Printf("android: making rclone findable: %v", err)
		}
	}

	core := boot.Start(cfg, st, boot.Host{Docker: dc, Virsh: vc, Platform: platformFor(detectedKind), Restic: cfg.ResticBinary})
	svc, prog := core.Service, core.Progress
	if note := svc.LateMountNote(); note != "" {
		log.Printf("main: %s", note)
	}
	node := cfg.Mode == config.ModeNode
	logSchedulerTimezone()
	svc.SetPlatform(platformFor(detectedKind))
	svc.SetHostSSH(sc)                 // NVRAM transfer over SSH + the Settings key/test endpoints
	svc.SetZFSHost(zfs.NewSSHHost(sc)) // same connection: snapshots and dataset listings for the ZFS domain
	svc.SetHostSnapshots(hostsnap.New(sc, vc))
	scheduler := newScheduler(cfg.Mode, svc, st)
	// Containers a backup or a dataset snapshot left stopped, and those a cut-off
	// restore removed, come back before anything else: this is Docker only and
	// fast, and applications being down outranks the rest of the boot.
	svc.RecoverZFSRestarts(context.Background())
	svc.RecoverInterruptedRestores(context.Background())
	svc.RecoverContainerRestarts(context.Background())
	svc.RecoverVMRestarts(context.Background())
	// The sweep talks to the host over SSH, where one call can take half a
	// minute, so it runs in the background: the image health check would restart
	// the container in the middle of a boot that waits for it. Holding the domain
	// lock from here keeps a scheduled ZFS job behind the sweep all the same.
	unlockZFS := svc.LockDomainForStartupSweep()
	go func() {
		defer unlockZFS()
		sctx, cancel := context.WithTimeout(context.Background(), zfsStartupSweepBudget)
		defer cancel()
		svc.SweepZFSLeftoversOnStartup(sctx)
	}()
	// A changed-block VM backup that was running when BombVault stopped left
	// its backup job on the VM and its checkpoints on record. virsh goes over
	// SSH, so this runs in the background like the ZFS sweep.
	go func() {
		cctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		svc.SweepBlockBackupLeftovers(cctx)
	}()
	// A start test that was running when BombVault stopped left its copy,
	// network and restored data behind. They go before the scheduler and the
	// web interface start, so no new test can meet them and none of it is
	// removed from under one.
	func() {
		cctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		svc.CleanupStartTestLeftovers(cctx)
	}()
	svc.SweepDrillSandboxes()
	svc.SweepAppdataImportLeftovers()
	svc.SweepFlashZipScratch()
	svc.SweepAndroidScratch()
	if node {
		defer joinGroup(true, svc, nodeRouter(cfg, st, dc, svc, scheduler, prog))()
		return serveNode(cfg, core)
	}

	scheduler.Start()
	defer scheduler.Stop()

	// A server that was off overnight missed its scheduled fire, so shortly
	// after boot each enabled domain whose last success predates its last fire
	// runs the job it missed (Settings.CatchUpMissed, on by default). The delay
	// gives the array, Docker and the shares time to come up. It runs once, since
	// a later settings reload must not start surprise backups.
	go func() {
		time.Sleep(catchUpStartupDelay)
		settings, sErr := st.GetSettings()
		if sErr != nil {
			log.Printf("schedule: catch-up skipped, could not read settings: %v", sErr)
			return
		}
		if settings.CatchUpMissed {
			scheduler.CatchUpMissed(time.Now())
		}
		// The restore checks a restart cut short come after the backups, which
		// matter more.
		scheduler.ResumeDrills(settings)
	}()

	handler := api.NewHandler(cfg, st, dc, svc, scheduler, spike.DefaultProbes())
	if err := handler.OpenSignIn(); err != nil {
		return fmt.Errorf("open the sign-in: %w", err)
	}
	handler.SetProgress(prog)
	defer joinGroup(false, svc, handler.Router())()
	// The first visit to the overview shows the host check and the repository
	// sizes without waiting for a click or the next backup.
	go handler.WarmSpike()
	go svc.CollectStatsOnStartup()
	// A stop signal ends the backups with a run row that says so, rather than
	// leaving the next boot to call them interrupted. The way out is the reverse
	// of the way in: stop serving first, since a new request would only start
	// work about to be cancelled, then cancel the backups and wait for their
	// rows. SIGINT as well as SIGTERM, so a foreground `go run` behaves like the
	// container, and stop() restores the default handler, so a second Ctrl-C
	// kills at once.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// The anomaly worker evaluates the backup history after every run and stops
	// with the same context the server does.
	svc.StartAnomalyEngine(ctx)
	svc.EnableFirstProbes()
	// Template schedules of a phone's app backups.
	svc.StartAndroidSchedule(ctx)
	// Container load for slowing off-site uploads while a media server streams.
	svc.StartTrafficWatch(ctx)
	svc.StartIdleWaits()
	// Backups deferred while their app was busy, also those a restart cut
	// short, are tried again from here on.
	svc.StartDeferrals()
	// Snapshot plans take and prune the server's own snapshots on their cadence.
	svc.StartHostSnapshotPlans(ctx)
	// Each storage location is checked for whether it answers.
	svc.StartLocationChecks(ctx)
	// A place that was out of reach when the login password went gives up its
	// key once it answers.
	svc.StartPasswordKeys()

	server := api.NewServer(cfg, web.DistFS(), handler.Router(), handler.FortressTabs())
	svc.ServePhonePages(server.Handler())
	handler.StartIntegrations()
	handler.StartSettingsCopies(ctx)
	// An MCP listing of a repository that stopped answering holds its request
	// open until the stop context ends; without this the server would wait out
	// its grace for it and exit with an error.
	server.BeforeShutdown = svc.EndDetachedWork
	runErr := server.Run(ctx)
	handler.StopIntegrations()

	if ctx.Err() != nil {
		stop() // a second signal now kills, instead of waiting behind this
		core.EndWork()
	}
	return runErr
}

// openDocker connects to Docker over its socket, or returns Absent when the
// socket is missing, since a container's mounts do not change while it runs.
func openDocker() (dockercli.Docker, func(), error) {
	if sock := dockercli.MissingSocket(); sock != "" {
		log.Printf("docker: no socket at %s, so BombVault runs without Docker and backs up no containers", sock)
		return dockercli.Absent{}, func() {}, nil
	}
	dc, err := dockercli.New()
	if err != nil {
		return nil, nil, err
	}
	return dc, func() { _ = dc.Close() }, nil
}

// groupMember is how a BombVault takes part in its group and answers the
// home that plans it.
type groupMember interface {
	StartNodeGroup()
	StartGroup()
	StopGroup()
	OpenNodeLinks()
	CloseNodeLinks()
	OpenNodeHome() error
	CloseHomeLink()
	ServeNodeAPI(http.Handler)
}

// joinGroup has svc run the requests of the home that plans it through
// routes and take part in its group, and returns what leaves the group. A
// node takes part only to be adopted and to reach its home, and keeps no
// deposits. Any other instance keeps its own nodes and can be the node of a
// home that adopted it through the group.
func joinGroup(node bool, svc groupMember, routes http.Handler) func() {
	svc.ServeNodeAPI(routes)
	if node {
		svc.StartNodeGroup()
		return svc.StopGroup
	}
	svc.StartGroup()
	svc.OpenNodeLinks()
	if err := svc.OpenNodeHome(); err != nil {
		log.Printf("node: %v", err)
	}
	return func() {
		svc.CloseHomeLink()
		svc.CloseNodeLinks()
		svc.StopGroup()
	}
}

// waitForKey asks for the password of settings that came from another machine.
func waitForKey(cfg *config.Config) error {
	if cfg.Mode == config.ModeNode {
		return errors.New("the settings are encrypted, and this machine cannot open them. A node has no page to enter the password on, so start once with MODE=full and enter it there")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := api.WaitForKey(ctx, *cfg, web.DistFS()); err != nil {
		return err
	}
	return cfg.TakeKey()
}

// serveNode runs a node until a signal stops it. It keeps the anomaly engine
// and the deferred backups, answers its home over their link and serves
// nothing but its health on its own port.
func serveNode(cfg config.Config, core *boot.Core) error {
	svc := core.Service
	leave, err := joinHome(cfg, svc)
	if err != nil {
		return err
	}
	defer leave()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	svc.StartAnomalyEngine(ctx)
	svc.StartDeferrals()
	runErr := api.NewNodeServer(cfg, api.NodeRouter(nil)).Run(ctx)
	if ctx.Err() != nil {
		stop()
		core.EndWork()
	}
	return runErr
}

// nodeRouter is what the requests home passes on run through: the routes a
// browser would reach, of which the node lets through only those of its list.
func nodeRouter(cfg config.Config, st *store.Repo, dc dockercli.Docker, svc *api.Service, scheduler *schedule.Scheduler, prog *progress.Store) http.Handler {
	h := api.NewHandler(cfg, st, dc, svc, scheduler, spike.DefaultProbes())
	h.SetProgress(prog)
	return h.Router()
}

// joinHome opens the link to the home NODE_HOME names and returns what
// leaves it. Without NODE_HOME the node waits for nobody.
func joinHome(cfg config.Config, svc *api.Service) (func(), error) {
	if cfg.NodeHome == "" {
		log.Print("node mode: NODE_HOME is not set, so no home reaches this node")
		return func() {}, nil
	}
	home, err := nodelink.DecodeHome(cfg.AppKey, cfg.NodeHome)
	if err != nil {
		return nil, err
	}
	if err := svc.OpenHomeLink(home, cfg.NodeName); err != nil {
		return nil, err
	}
	log.Printf("node mode, waiting for home %q", home.ID)
	return svc.CloseHomeLink, nil
}

// newScheduler returns the scheduler with every job wired and the saved
// schedules loaded. A node gets one without jobs, since its home instance
// decides when it backs up.
func newScheduler(mode config.Mode, svc *api.Service, st *store.Repo) *schedule.Scheduler {
	if mode == config.ModeNode {
		return schedule.New(nil, st.ListTargetsScheduleOrder)
	}
	// One Healthchecks ping stands for a whole round (#49), so the backups in it
	// run with their own pings suppressed. SetHealthchecksAggregator below wires
	// the ping of the round.
	rounds := api.NewScheduledRounds()
	// Never or least recently backed up first, so a slow run can't starve the
	// same tail (#95).
	scheduler := schedule.New(nil, st.ListTargetsScheduleOrder)
	scheduler.SetContainersRun(func(names []string, done func(name string, err error)) {
		ctx := api.WithScheduledBackup(api.WithBulkReplicateSuppressed(notify.WithMessagesSuppressed(notify.WithHealthchecksSuppressed(rounds.Context("containers")))))
		svc.BackupContainers(ctx, names, func(name string, err error) {
			if errors.Is(err, backup.ErrContainerNotInstalled) {
				err = nil // container no longer on the host: a skip (already recorded), not a job failure (#57)
			}
			done(name, roundItemErr(err))
		})
	})
	scheduler.SetNewContainers(func() { svc.IncludeNewContainers(context.Background()) })
	scheduler.SetVMJob(
		func(name string) error {
			ctx := api.WithBulkReplicateSuppressed(notify.WithMessagesSuppressed(notify.WithHealthchecksSuppressed(rounds.Context("vms"))))
			_, bErr := svc.BackupVM(ctx, name)
			if errors.Is(bErr, backup.ErrVMNotInstalled) {
				return nil // VM no longer on the host: a skip (already logged), not a job failure
			}
			return roundItemErr(bErr)
		},
		st.ListVMTargets,
	)
	// Aggregate the per-domain Healthchecks lifecycle for scheduled multi-item runs:
	// one /start before the first item, one success/fail after the last (#49).
	scheduler.SetHealthchecksAggregator(
		func(domain string) {
			rounds.Begin(domain)
			svc.ScheduledHealthchecksStart(context.Background(), domain)
		},
		func(domain string, attempted, failed int, failures []schedule.ItemFailure) {
			ctx := rounds.End(domain)
			svc.ScheduledHealthchecksResult(ctx, domain, attempted, failed)
			svc.ScheduledNotifyResult(ctx, domain, attempted, failed, failures)
		},
	)
	scheduler.SetFlashJob(func() error {
		_, bErr := svc.BackupFlash(context.Background())
		return roundItemErr(bErr)
	})
	scheduler.SetConfigJob(func() error {
		_, bErr := svc.BackupConfig(context.Background())
		return roundItemErr(bErr)
	})
	// Files is a multi-item domain like containers/VMs: each scheduled file set
	// runs with its per-item Healthchecks/summary pings suppressed so the ONE
	// aggregate ping (SetHealthchecksAggregator above) represents the whole run.
	// The scheduler hands over the set's stable ID, not its name.
	scheduler.SetFilesJob(func(id string) error {
		ctx := api.WithBulkReplicateSuppressed(notify.WithMessagesSuppressed(notify.WithHealthchecksSuppressed(rounds.Context("files"))))
		_, bErr := svc.BackupFileSet(ctx, id)
		return roundItemErr(bErr)
	}, st.ListFileSets)
	// While a home plans this instance, it starts the folders and containers
	// itself, as it does on a node, and the rounds here send no ping.
	scheduler.SetPlannedByHome(svc.PlannedByHome)
	// ZFS datasets are scheduled like file sets: one item at a time, with the
	// per-item pings suppressed in favour of the aggregate one.
	scheduler.SetZFSJob(func(id string) error {
		ctx := api.WithBulkReplicateSuppressed(notify.WithMessagesSuppressed(notify.WithHealthchecksSuppressed(rounds.Context("zfs"))))
		_, bErr := svc.BackupZFSDataset(ctx, id)
		return roundItemErr(bErr)
	}, st.ListZFSDatasets)
	scheduler.SetZFSReplicaJob(func(id string) error {
		return svc.ReplicateZFSDataset(context.Background(), id)
	})
	// "Backup Everything": a 6th, independent pseudo-domain that loops over all
	// five domains internally (internal/api/everything.go's BackupEverything),
	// so — like SetFlashJob/SetConfigJob — the scheduled closure takes no
	// arguments and just discards the summary, returning only the error.
	//
	// A pass already in flight (the operator pressed "Run now" and the nightly
	// trigger arrived on top of it) is a SKIP, not a job failure: it is the same
	// answer cron's own SkipIfStillRunning gives when a run overruns its window,
	// and reporting it as an error would put a red line in the log for the guard
	// doing exactly its job.
	scheduler.SetEverythingJob(func() error {
		_, bErr := svc.BackupEverything(api.WithScheduledPass(context.Background()))
		if errors.Is(bErr, api.ErrEverythingInFlight) {
			log.Print("schedule: everything job skipped — a Backup Everything pass is already running")
			return nil
		}
		return bErr
	})
	scheduler.SetOffsiteJob(func(domain string) error {
		return svc.ScheduledReplicateOffsite(context.Background(), domain)
	})
	// Batched post-loop local prune for scheduled multi-item domains: each item's
	// post-backup retention runs forget WITHOUT --prune under the bulk flag, so the
	// expensive space-reclaim happens ONCE per run instead of once per item (a
	// 44-container night used to pay 44 full local prunes). The scheduler invokes
	// it just BEFORE the batched off-site replication — retention first means fewer
	// snapshots to copy. No-op for domains without a retention policy.
	scheduler.SetPruneAfterBulkJob(func(domain string) {
		svc.PruneAfterBulk(context.Background(), domain)
	})
	// Each Docker Compose project's working directory, once per scheduled
	// container round rather than once per member. The scheduler runs it before
	// the batched prune above, which reclaims what its retention forgets.
	scheduler.SetStacksAfterBulkJob(func(names []string) {
		// The stack's failure is on record and sent already, and it does not stop
		// the round's prune.
		_ = svc.BackupStacksAfterBulk(context.Background(), names)
	})
	// A scheduled container whose app is busy waits outside its run, and is
	// backed up on its own once the app is idle or the wait is over.
	scheduler.SetIdleHold(svc.HoldForIdle)
	// The restore probe after an item's first backup waits for the rest of
	// its scheduled run instead of taking the domain between two items.
	scheduler.SetRunBracket(svc.OpenScheduledRun)
	svc.SetHeldContainerRun(scheduler.RunContainersNow)
	// Waits a restart cut short are loaded here, so a scheduled run joins them,
	// and go on with their own deadline once the start below is done.
	svc.ResumeIdleWaits()
	// #95: batched off-site replication for scheduled multi-item domains. After the
	// whole backup loop the domain is replicated ONCE (the per-item inline copy is
	// suppressed via WithBulkReplicateSuppressed above), so a high-latency off-site
	// backend is opened + its index reloaded once per run instead of once per item.
	// No-op for domains with no off-site repo or a separate off-site schedule.
	scheduler.SetOffsiteAfterBulkJob(func(domain string) {
		svc.ReplicateOffsiteAfterBulk(context.Background(), domain)
		// End of the scheduled domain run: trim restic's persistent cache (its own
		// `cache --cleanup` janitor + the ResticCacheMaxMB LRU eviction). Riding the
		// existing after-bulk hook needs no new cron plumbing; best-effort and cheap.
		svc.TrimResticCache(context.Background())
		// One repo-size sample for the whole scheduled run, the counterpart to the
		// one StartBackupAll takes at the end of a manual batch. The per-item hook
		// declines while the bulk flag is set, so without this a scheduled night
		// would stop sampling entirely (issue #189).
		svc.MaybeCollectStatsAfterBulk(context.Background(), domain)
	})
	scheduler.SetDrillJob(func(domain, source, kind string) error {
		// Scheduled: wait for the domain lock so a nightly backup/replication co-fire
		// can't make the drill silently vanish (records nothing → dashboard "never").
		_, dErr := svc.RunRestoreDrill(context.Background(), domain, source, kind, true)
		return dErr
	})
	scheduler.SetTamperJob(func(domain string) error {
		_, tErr := svc.RunTamperTest(context.Background(), domain)
		return tErr
	})
	scheduler.SetAppendOnlyDomains(svc.AppendOnlyDomains)
	scheduler.SetOffsiteInUse(svc.OffsiteInUse)
	// Weekly digest: one summary message per fire through the notify fan-out.
	scheduler.SetDigestJob(func() error {
		return svc.SendDigest(context.Background())
	})
	// #166: the durable last-run record behind an "every N days" cadence on the
	// three schedules above (drills / tamper / digest). Without it those cadences
	// skip every fire — they can no longer degrade into firing daily — so this
	// must be wired before Reload, the same ordering rule as the SetXJob calls it
	// sits with.
	scheduler.SetJobRunStore(st)
	scheduler.SetDrillQueue(st)
	// Overdue-backup watchdog: a daily currency check (fixed cadence, gated on
	// WatchdogEnabled inside Reload) that notifies ONCE per overdue episode via
	// the same fan-out — the dashboard's red RPO state, pushed.
	scheduler.SetWatchdogJob(func() error {
		return svc.RunWatchdog(context.Background())
	})
	// Receiver watch: the daily dead-mans-switch for every enabled received
	// off-site repo, and the tick behind their integrity checks, notifying once
	// per episode through the same notify fan-out.
	scheduler.SetReceiverJob(func() error {
		return svc.RunReceiverWatch(context.Background())
	})
	scheduler.SetReceiverCheckJob(func() error {
		return svc.RunReceiverChecks(context.Background())
	}, svc.NextReceiverCheck)
	// The pull sweep (#227), a tick like the receiver's checks: each source
	// carries its own cadence.
	scheduler.SetPullJob(func() error {
		return svc.RunPulls(context.Background())
	}, svc.NextPull)
	// The upkeep of the shared repositories this server holds, a tick like the
	// pull sweep: each repository carries its own prune window.
	scheduler.SetSharedUpkeepJob(func() error {
		return svc.RunSharedUpkeep(context.Background())
	}, svc.NextSharedUpkeep)
	// Home owns the schedules of its nodes and starts their backups over the
	// link, a tick like the pull sweep.
	scheduler.SetNodeJob(svc.RunNodeSchedules, svc.NextNodeRun)
	// Fleet peer sweep: the daily poll of every enabled fleet peer's protection
	// status (read-only, no notifications — each peer's own instance already
	// alerts on its own overdue backups).
	scheduler.SetFleetJob(func() error {
		return svc.RunFleetPolls(context.Background())
	})
	// Per-domain LastRunFuncs: the everyN due-gate asks "has this domain's pass
	// waited out its interval?", so each one measures what that pass actually
	// covers. The three MULTI-ITEM domains go through schedule's own gate
	// builders, which exclude items the domain run does not touch (a per-item
	// cadence override, "off", not included / not enabled) — an item the pass
	// never runs must not answer for the pass. flash and config are singletons
	// with nothing to exclude, and Backup Everything measures its own last
	// COMPLETED pass rather than its all-or-nothing verdict.
	containersLastRun := schedule.ContainersDueGate(st)
	vmsLastRun := schedule.VMsDueGate(st)
	flashLastRun := schedule.LastRunFunc(st.LastSuccessfulFlashBackup)
	configLastRun := schedule.LastRunFunc(st.LastSuccessfulConfigBackup)
	filesLastRun := schedule.FilesDueGate(st)
	zfsLastRun := schedule.ZFSDueGate(st, svc.ZFSReplicaOnlySuccessAmong)
	everythingLastRun := schedule.LastRunFunc(st.LastEverythingPass)

	settings, err := st.GetSettings()
	if err != nil {
		log.Printf("scheduler: could not read settings: %v", err)
		return scheduler
	}
	gates := schedule.DueGates{
		Containers: containersLastRun, VMs: vmsLastRun, Flash: flashLastRun,
		Config: configLastRun, Files: filesLastRun, ZFS: zfsLastRun,
		Everything: everythingLastRun,
	}
	if err := scheduler.ReloadWithGates(settings, gates); err != nil {
		log.Printf("scheduler: initial reload failed: %v", err)
	}
	return scheduler
}
