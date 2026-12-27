// Package desktop runs BombVault installed on a computer: an instance of its
// own that backs up the folders of the people who use it, to its own storage
// locations, on its own schedule, and serves its interface to this computer
// alone. The command bombvault-desktop and the desktop app both run it.
package desktop

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/boot"
	"github.com/junkerderprovinz/bombvault/internal/conditions"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/flatpak"
	"github.com/junkerderprovinz/bombvault/internal/rescuemedia"
	"github.com/junkerderprovinz/bombvault/internal/schedule"
	"github.com/junkerderprovinz/bombvault/internal/store"
	web "github.com/junkerderprovinz/bombvault/web"
)

const usage = `usage: bombvault-desktop <command>

  run [--port N] [--restic PATH] [--rclone PATH]
                  serve this computer's backups and their interface
  status          say whether the instance runs and where
` + unitUsage + imagerUsage + winfspUsage

// TrayFlag starts the desktop app with its window closed and only the tray
// icon showing, as it starts when the user signs in.
const TrayFlag = "--tray"

// CLI runs the command args name and returns the exit code. The programs in
// packed are the defaults of run, and where packed has none, those next to
// this program. app says the desktop app runs the command, which install-unit
// has start in the tray.
func CLI(args []string, stdout, stderr io.Writer, packed Tools, app bool) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	paths, err := config.DefaultNativePaths()
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	switch args[0] {
	case "run":
		return run(paths, args[1:], stderr, packed)
	case "status":
		return status(paths, stdout)
	case "install-unit":
		return installUnit(args[1:], stdout, app)
	case "uninstall-unit":
		return uninstallUnit(stdout)
	case "install-imager":
		return installImager(packed, stdout)
	case "uninstall-imager":
		return uninstallImager(stdout)
	case "install-winfsp":
		return installWinFsp(stdout, stderr)
	default:
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
}

// Tools are the programs the instance hands its backups to, "" for the ones
// on PATH.
type Tools struct {
	Restic string
	Rclone string
	// Imager is the root helper for whole-disk images, on Linux only.
	Imager string
}

func run(paths config.NativePaths, args []string, stderr io.Writer, packed Tools) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	port := fs.Int("port", 0, "port on 127.0.0.1 to serve the interface on, 0 for any free one")
	var t Tools
	fs.StringVar(&t.Restic, "restic", cmp.Or(packed.Restic, bundled("restic")), "the restic program")
	fs.StringVar(&t.Rclone, "rclone", cmp.Or(packed.Rclone, bundled("rclone")), "the rclone program restic reaches cloud storage with")
	if fs.Parse(args) != nil {
		return 2
	}
	ln, err := loopbackListener(*port)
	if err != nil {
		log.Printf("fatal: %v", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := runInstance(ctx, paths, ln, t); err != nil {
		log.Printf("fatal: %v", err)
		return 1
	}
	return 0
}

// bundled is the program name shipped next to this one, or "" to look it up
// on PATH.
func bundled(name string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	p := filepath.Join(filepath.Dir(exe), name)
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return p
}

// loopbackListener listens on port of 127.0.0.1, so nothing but this
// computer reaches the interface. A local socket can take its place without
// the rest of the program noticing.
func loopbackListener(port int) (net.Listener, error) {
	return net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
}

// addressFile is where in the data folder a running instance leaves the
// address of its interface for status.
const addressFile = "address"

// conditionPoll is how often a held backup asks whether the computer is fit
// again.
const conditionPoll = time.Minute

// catchUpDelay is how long after the start the instance looks for a backup
// it missed while the computer was off, so a disk that mounts at login can
// show up first.
const catchUpDelay = 2 * time.Minute

// ErrRunning is the refusal of a second instance over a data folder that one
// already uses.
var ErrRunning = errors.New("BombVault is already running with this data folder")

// lockName is the file in the data folder whose lock marks the instance that
// uses the folder.
const lockName = "instance.lock"

// Instance is a running instance, whose interface Pages serves.
type Instance struct {
	Pages     http.Handler
	media     *rescuemedia.Media
	core      *boot.Core
	scheduler *schedule.Scheduler
	endWork   context.CancelFunc
	lock      *os.File
}

// Open starts the instance kept at paths: its database, its schedule and its
// pairing group. It answers ErrRunning while another instance uses the data
// folder.
func Open(paths config.NativePaths, t Tools) (*Instance, error) {
	if err := PrepareFolders(paths); err != nil {
		return nil, err
	}
	lock, err := holdDataDir(paths.DataDir)
	if err != nil {
		return nil, err
	}
	in, err := open(paths, t)
	if err != nil {
		_ = lock.Close()
		return nil, err
	}
	in.lock = lock
	return in, nil
}

// heldElsewhere reports whether another process holds the data folder at dir.
// The desktop app holds it without leaving an address, since its window
// reaches the instance without a port.
func heldElsewhere(dir string) bool {
	f, err := os.OpenFile(filepath.Join(dir, lockName), os.O_RDWR, 0) //nolint:gosec // G304: the instance's own data folder
	if err != nil {
		return false
	}
	defer f.Close() //nolint:errcheck // closing lets go of a lock this probe took
	return errors.Is(lockFile(f), ErrRunning)
}

// holdDataDir locks the data folder at dir for this process.
func holdDataDir(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, lockName), os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // G304: the instance's own data folder
	if err != nil {
		return nil, err
	}
	if err := lockFile(f); err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

func open(paths config.NativePaths, t Tools) (*Instance, error) {
	if t.Rclone != "" {
		if err := useRclone(t.Rclone); err != nil {
			return nil, err
		}
	}
	keys := appKeyStore(systemKeys, filepath.Join(paths.DataDir, "bombvault.sqlite"), log.Printf)
	cfg, err := config.LoadNative(paths, keys)
	if err != nil {
		return nil, err
	}
	core, err := boot.Native(cfg, t.Restic)
	if err != nil {
		return nil, err
	}
	svc, st := core.Service, core.Store

	work, endWork := context.WithCancel(context.Background())
	gate := conditions.NewGate(conditionPoll, conditions.Power{Dir: conditions.SysPowerSupply}.Reason)
	boot.HoldOnConditions(svc, st, gate)
	// A check or prune the schedule starts would refuse to run beside the
	// lock a killed earlier run left.
	core.UnlockDeadRuns(work)
	svc.SweepDrillSandboxes()
	scheduler := boot.FolderScheduler(work, svc, st, gate)
	scheduler.Start()
	go catchUp(work, st, scheduler)

	// The group is how this computer joins a server with the twelve words,
	// and the server that adopted it there reaches it over their link.
	svc.StartGroup()
	if err := svc.OpenNodeHome(); err != nil {
		log.Printf("node: %v", err)
	}
	// A Flatpak's sandbox shows the app no disks and lets it set up nothing
	// that runs as root.
	sandboxed := flatpak.ID() != ""
	svc.SetSandboxed(sandboxed)
	if !sandboxed {
		wireDisks(svc, t)
		wireMounts(svc)
		wireVault(svc)
	}
	svc.StartAnomalyEngine(work)
	svc.EnableFirstProbes()
	go svc.CollectStatsOnStartup()

	handler := api.NewHandler(cfg, st, dockercli.Absent{}, svc, scheduler, nil)
	if err := handler.OpenSignIn(); err != nil {
		endWork()
		scheduler.Stop()
		svc.CloseHomeLink()
		svc.StopGroup()
		_ = core.Close()
		return nil, fmt.Errorf("open the sign-in: %w", err)
	}
	svc.StartPasswordKeys()
	handler.SetProgress(core.Progress)
	media := rescueMedia(paths.DataDir)
	if !sandboxed {
		routes := media.Handler(http.NotFoundHandler())
		for _, p := range rescuemedia.Patterns {
			handler.Handle(p, routes)
		}
	}
	svc.ServeNodeAPI(handler.Router())
	pages := api.NewServer(cfg, web.DistFS(), handler.Router(), nil).Handler()
	return &Instance{Pages: pages, media: media, core: core, scheduler: scheduler, endWork: endWork}, nil
}

// rescueMedia is the rescue stick page, which keeps the ISO below dataDir. The
// app is built with the tag, v included, while the ISO and the version file on
// a stick name the bare number.
func rescueMedia(dataDir string) *rescuemedia.Media {
	return &rescuemedia.Media{
		Version: strings.TrimPrefix(api.Version, "v"),
		Dir:     filepath.Join(dataDir, "rescue"),
		BaseURL: rescuemedia.ReleaseURL,
		Client:  &http.Client{},
		Key:     rescuemedia.PublicKey,
		Sticks:  usbSticks,
		Write:   writeStick(dataDir),
		Save:    func(context.Context, string) (string, error) { return "", errNoSaveDialog },
	}
}

var errNoSaveDialog = errors.New("this instance has no window to ask where the ISO goes")

// SetSaveDialog lets the window ask where a copy of the rescue ISO goes.
func (in *Instance) SetSaveDialog(ask func(name string) (string, error)) {
	in.media.Save = func(_ context.Context, name string) (string, error) { return ask(name) }
}

// EndRequests ends the work an open request of the interface waits on, so
// the requests can end before the instance closes.
func (in *Instance) EndRequests() { in.core.Service.EndDetachedWork() }

// BackUpNow starts a backup of every folder set that is switched on, as the
// page's Back up all does, and reports whether one started.
func (in *Instance) BackUpNow() (bool, error) {
	sets, err := in.core.Store.ListFileSets()
	if err != nil {
		return false, err
	}
	var ids []string
	for _, set := range sets {
		if set.Enabled {
			ids = append(ids, set.ID)
		}
	}
	if len(ids) == 0 {
		return false, nil
	}
	return in.core.Service.StartBackupFilesAll(context.Background(), ids)
}

// BackingUp is whether a backup runs right now.
func (in *Instance) BackingUp() bool { return in.core.Service.BackupInProgress() }

// Close stops the schedule and the group and closes the database. With
// endBackups it cancels the backups still running first.
func (in *Instance) Close(endBackups bool) {
	// A held backup waits on work, so it ends before the scheduler is asked
	// to wait for its jobs.
	in.endWork()
	in.core.Service.UnmountImages()
	in.scheduler.Stop()
	in.core.Service.CloseHomeLink()
	in.core.Service.StopGroup()
	if endBackups {
		in.core.EndWork()
	}
	if err := in.core.Close(); err != nil {
		log.Printf("closing the database: %v", err)
	}
	_ = in.lock.Close()
}

// runInstance runs the instance kept at paths and serves its interface on ln
// until ctx ends.
func runInstance(ctx context.Context, paths config.NativePaths, ln net.Listener, t Tools) error {
	defer ln.Close() //nolint:errcheck // Serve closes it first, and a second close has nothing to report
	in, err := Open(paths, t)
	if err != nil {
		return err
	}
	addr := filepath.Join(paths.DataDir, addressFile)
	if err := os.WriteFile(addr, []byte("http://"+ln.Addr().String()+"\n"), 0o600); err != nil {
		in.Close(false)
		return err
	}
	defer os.Remove(addr) //nolint:errcheck // a stale file only makes status ask once in vain
	log.Printf("bombvault-desktop %s: the interface is at http://%s", api.Version, ln.Addr())

	serveErr := serve(ctx, ln, loopbackOnly(in.Pages), in.EndRequests)
	in.Close(ctx.Err() != nil)
	return serveErr
}

// catchUp runs, once and shortly after the start, the scheduled backups the
// computer missed while it was off or asleep, and then the restore checks it
// was stopped in.
func catchUp(ctx context.Context, st *store.Repo, scheduler *schedule.Scheduler) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(catchUpDelay):
	}
	settings, err := st.GetSettings()
	if err != nil {
		log.Printf("schedule: catch-up skipped, could not read settings: %v", err)
		return
	}
	if settings.CatchUpMissed {
		scheduler.CatchUpMissed(time.Now())
	}
	scheduler.ResumeDrills(settings)
}

// shutdownGrace bounds the wait for the requests still open at the end.
const shutdownGrace = 3 * time.Second

// serve answers on ln with h until ctx ends. before runs first then, for
// work an open request waits on.
func serve(ctx context.Context, ln net.Listener, h http.Handler, before func()) error {
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 15 * time.Second}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ln) }()
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	before()
	sctx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil {
		return err
	}
	if err := <-errCh; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// loopbackOnly refuses a request that names a host other than this computer.
// A web page elsewhere can point a name of its own at 127.0.0.1, and the
// browser would then send it here with that name.
func loopbackOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if host != "localhost" && !isLoopbackIP(host) {
			http.Error(w, "this interface answers to 127.0.0.1 and localhost only", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isLoopbackIP(host string) bool {
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

// useRclone puts the folder of the rclone program at p first on PATH, where
// restic and BombVault's own space checks look for rclone.
func useRclone(p string) error {
	name := filepath.Base(p)
	if strings.TrimSuffix(name, ".exe") != "rclone" {
		return fmt.Errorf("%s: restic finds rclone by the name rclone alone", p)
	}
	abs, err := filepath.Abs(filepath.Dir(p))
	if err != nil {
		return err
	}
	return os.Setenv("PATH", abs+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// Address is where the interface of the instance run serves at paths is, ""
// when none runs.
func Address(paths config.NativePaths) string {
	raw, err := os.ReadFile(filepath.Join(paths.DataDir, addressFile))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

// status reports whether the instance at paths runs, and where its interface
// is.
func status(paths config.NativePaths, out io.Writer) int {
	raw, err := os.ReadFile(filepath.Join(paths.DataDir, addressFile))
	if err != nil && heldElsewhere(paths.DataDir) {
		_, _ = fmt.Fprintf(out, "bombvault-desktop is running in the desktop app\ndata folder: %s\n", paths.DataDir)
		return 0
	}
	if err != nil {
		_, _ = fmt.Fprintln(out, "bombvault-desktop is not running")
		return 3
	}
	base := strings.TrimSpace(string(raw))
	client := &http.Client{Timeout: 4 * time.Second}
	resp, err := client.Get(base + "/api/health")
	if err != nil {
		_, _ = fmt.Fprintf(out, "bombvault-desktop is not running (%s does not answer)\n", base)
		return 3
	}
	defer resp.Body.Close() //nolint:errcheck // read to the end below
	var health struct {
		Version string `json:"version"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&health) != nil {
		_, _ = fmt.Fprintf(out, "bombvault-desktop at %s answers, but not as it should (%s)\n", base, resp.Status)
		return 1
	}
	_, _ = fmt.Fprintf(out, "bombvault-desktop %s is running at %s\n", health.Version, base)
	_, _ = fmt.Fprintf(out, "data folder: %s\n", paths.DataDir)
	return 0
}
