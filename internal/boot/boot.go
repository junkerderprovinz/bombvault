// Package boot opens what every BombVault process runs on, whatever host it
// serves: the data folder, the database, the restic engine and the backup
// service over them. The host's own adapters (Docker, libvirt, SSH) stay with
// the command that knows the host.
package boot

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/junkerderprovinz/parleyport/kit/sealeddb"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/lockbox"
	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/progress"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/selfrestore"
	"github.com/junkerderprovinz/bombvault/internal/store"
	"github.com/junkerderprovinz/bombvault/internal/trust"
	"github.com/junkerderprovinz/bombvault/internal/virshcli"
)

// OpenStore readies cfg.DataDir and opens the database in it, migrated and
// with the runs a previous process left running marked as failed. The caller
// closes the store's DB.
func OpenStore(cfg config.Config) (*store.Repo, error) {
	if err := ensureDataDirWritable(cfg.DataDir); err != nil {
		return nil, err
	}
	// Before the first TLS connection, which loads the system pool for good.
	if err := trust.Add(trust.Dir(cfg.DataDir)); err != nil {
		log.Printf("main: certs folder: %v", err)
	}

	// A staged config restore can only replace the database before it is
	// opened, since the running process holds it open (WAL). On an error the
	// boot goes on with the live database; ApplyPending has cleared the
	// staged restore by then.
	applied, err := selfrestore.ApplyPending(cfg.DataDir, lockbox.Bytes(cfg.AppKey))
	if err != nil {
		log.Printf("selfrestore: %v", err)
	} else if applied {
		log.Printf("selfrestore: applied a staged config restore; booting on the restored settings")
	}

	db, err := openDatabase(cfg)
	if err != nil {
		return nil, err
	}
	if err := store.Migrate(db.DB); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("BombVault %s cannot use this database: %w", api.Version, err)
	}
	st := store.NewKeyed(db)
	if err := st.RecordWriter(api.Version); err != nil {
		log.Printf("main: recording the version that opened the database: %v", err)
	}
	if filled, err := st.RepairSectionPaths(cmp.Or(cfg.SectionRoot, store.ServerSectionRoot)); err != nil {
		log.Printf("main: giving switched-on sections their default folder: %v", err)
	} else if len(filled) > 0 {
		log.Printf("main: %s had no storage location and now write to their default folder", strings.Join(filled, ", "))
	}
	if err := api.SettleRestoreFolder(st, cfg.HostMountRoot); err != nil {
		log.Printf("main: putting the restore folder beside the backups: %v", err)
	}

	if err := api.ResetSignInsAfterConfigRestore(st, cfg.DataDir, time.Now()); err != nil {
		_ = db.Close()
		return nil, err
	}

	// A crash or an update in the middle of a backup leaves its run in
	// 'running', which the dashboard would show for good.
	if n, err := st.ReapInterruptedRuns(); err != nil {
		log.Printf("reap interrupted runs: %v", err)
	} else if n > 0 {
		log.Printf("marked %d interrupted run(s) from a previous run as failed", n)
	}
	return st, nil
}

// openDatabase opens the database in the form the box asks for. One that cannot
// change its form, on a full disk for example, opens in the one it has.
func openDatabase(cfg config.Config) (*sealeddb.DB, error) {
	key, sealed := lockbox.Bytes(cfg.AppKey), cfg.Box.Sealed()
	db, err := store.OpenKeyed(cfg.DBPath, key, sealed)
	if err == nil {
		return db, nil
	}
	if as, openErr := store.OpenKeyed(cfg.DBPath, key, !sealed); openErr == nil {
		log.Printf("main: the database keeps its form until the next start: %v", err)
		return as, nil
	}
	return nil, err
}

// ensureDataDirWritable verifies the data dir exists and is writable before the
// store is opened, so a missing or read-only /config mount fails loudly instead
// of leaving the database on the container's ephemeral layer.
func ensureDataDirWritable(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("data dir %q is not creatable. Is the /config mount present? %w", dir, err)
	}
	probe := filepath.Join(dir, ".bombvault-write-test")
	if err := os.WriteFile(probe, []byte("ok"), 0o600); err != nil {
		return fmt.Errorf("data dir %q is not writable. Is the /config mount present and read-write? %w", dir, err)
	}
	_ = os.Remove(probe)
	return nil
}

// Core is the backup service of a process and what its host keeps using of
// it.
type Core struct {
	Store    *store.Repo
	Service  *api.Service
	Engine   *restic.Restic
	Progress *progress.Store
}

// Host is what a process runs on, as far as the service needs to know.
type Host struct {
	Docker dockercli.Docker
	Virsh  virshcli.Virsh
	// Platform is in place before Start brings the stored data up to date.
	// Nil leaves it to the caller to set later.
	Platform platform.Platform
	// Restic is the restic program, "" for the one on PATH.
	Restic string
}

// Start builds the restic engine and the service over st and h, brings what
// the store holds up to date, and applies the saved restic caps.
func Start(cfg config.Config, st *store.Repo, h Host) *Core {
	// Under the data folder restic's cache survives a restart. Without it every
	// run after one downloads the repository index again, which off-site is
	// ruinous (#95).
	cacheDir := filepath.Join(cmp.Or(cfg.CacheDir, filepath.Join(cfg.DataDir, "cache")), "restic")
	if err := os.MkdirAll(cacheDir, 0o750); err != nil {
		log.Printf("main: could not create restic cache dir %s: %v (falling back to restic default)", cacheDir, err)
		cacheDir = ""
	}
	engine := &restic.Restic{Bin: cmp.Or(h.Restic, "restic"), Rclone: cfg.RcloneBinary, RcloneConfig: filepath.Join(cfg.DataDir, "rclone.conf"), RcloneEnv: []string{lockbox.RcloneEnv(cfg.AppKey)}, CacheDir: cacheDir, Processes: &restic.Processes{}}

	svc := api.NewService(cfg, st, h.Docker, h.Virsh, engine)
	if h.Platform != nil {
		svc.SetPlatform(h.Platform)
	}
	if err := svc.FitSections(); err != nil {
		log.Printf("main: switching off the sections this computer does not back up: %v", err)
	}
	if err := svc.ConvertLegacyAppKeys(); err != nil {
		log.Printf("group: converting stored APP_KEYs to restic passwords: %v", err)
	}
	if err := svc.RecordKeyCheck(); err != nil {
		log.Printf("main: recording the check value of APP_KEY: %v", err)
	}
	if err := svc.ConvertSharedSignIns(); err != nil {
		log.Printf("main: turning the shared cloud sign-in into a saved one (tried again at the next start): %v", err)
	}
	if err := svc.ConvertNotifyChannels(); err != nil {
		log.Printf("main: turning the notification settings into channels (tried again at the next start): %v", err)
	}
	svc.LinkTypedOwnFolders()
	svc.NoteSectionPlans()
	// Empty, after a failed mkdir above, turns off the size-based cache trim.
	svc.SetResticCacheDir(cacheDir)
	prog := progress.NewStore()
	svc.SetProgress(prog)
	if err := svc.WriteRcloneConfFile(); err != nil {
		log.Printf("rclone: write config: %v", err)
	}
	svc.FollowBox()
	if _, err := svc.RepairLocationModel(); err != nil {
		log.Printf("storage: repairing the storage locations: %v", err)
	}
	if n, err := svc.MoveTargetsOffPrimarySlot(); err != nil {
		log.Printf("offsite: move additional targets off sort order 0: %v", err)
	} else if n > 0 {
		log.Printf("offsite: moved %d additional target(s) off sort order 0 so a settings save keeps them", n)
	}
	// The saved caps apply before anything can start a restic child.
	if settings, err := st.GetSettings(); err == nil {
		restic.SetMaxProcs(settings.BackupCores)
		restic.SetMemLimitMB(settings.BackupMemoryMB)
	} else {
		log.Printf("main: could not read settings: %v", err)
	}
	return &Core{Store: st, Service: svc, Engine: engine, Progress: prog}
}

// Native opens the core of an instance installed on a computer, which backs
// up folders alone with the restic program resticBin ("" for the one on
// PATH). It has no Docker, no libvirt and no SSH to a host, which also leaves
// ~/.ssh as it is.
func Native(cfg config.Config, resticBin string) (*Core, error) {
	return native(cfg, resticBin, platform.Desktop{})
}

// Rescue opens the core of BombVault Rescue, which a computer starts from a
// stick to read its backups back.
func Rescue(cfg config.Config, resticBin string) (*Core, error) {
	return native(cfg, resticBin, platform.Rescue{})
}

func native(cfg config.Config, resticBin string, p platform.Platform) (*Core, error) {
	st, err := OpenStore(cfg)
	if err != nil {
		return nil, err
	}
	return Start(cfg, st, Host{Docker: dockercli.Absent{}, Virsh: virshcli.Absent{}, Platform: p, Restic: resticBin}), nil
}

// remoteUnlockLimit bounds the restic unlock of a remote repository at the
// start, which may be out of reach then.
const remoteUnlockLimit = time.Minute

// UnlockDeadRuns removes the locks the restic runs of a killed earlier process
// left in the repositories this one writes to (see restic.UnlockDeadRuns).
// The local ones are done when it returns. The remote ones go on under ctx
// while the instance starts, since restic unlock without --remove-all never
// removes the lock of a restic that runs.
func (c *Core) UnlockDeadRuns(ctx context.Context) {
	repos, err := c.Service.OwnRepos()
	if err != nil {
		log.Printf("main: listing the repositories to unlock after a killed run: %v", err)
	}
	unlock := func(ctx context.Context, r api.RepoMode) {
		if err := c.Engine.UnlockDeadRuns(ctx, r.Repo, r.Mode); err != nil {
			log.Printf("main: restic unlock after a killed run: %v", err)
		}
	}
	var remote []api.RepoMode
	for _, r := range repos {
		if restic.IsRemoteRepo(r.Repo) {
			remote = append(remote, r)
			continue
		}
		unlock(ctx, r)
	}
	if len(remote) == 0 {
		return
	}
	go func() {
		for _, r := range remote {
			rctx, cancel := context.WithTimeout(ctx, remoteUnlockLimit)
			unlock(rctx, r)
			cancel()
		}
	}()
}

// Close closes the database.
func (c *Core) Close() error { return c.Store.DB().Close() }

// resticEndGrace bounds the wait for the restic runs still going when the
// process stops. restic exits on SIGTERM at once, unless stuck in the kernel.
const resticEndGrace = 10 * time.Second

// EndWork cancels the backups still running once the process stopped on a
// signal, and waits for their rows to be written.
func (c *Core) EndWork() {
	log.Printf("shutdown: signal received, stopping")
	c.Service.BeginShutdown()
	// A restic left running would outlive this process, and the end of
	// the process kills it without a chance to drop its lock.
	if c.Engine.Processes.End(resticEndGrace) {
		// The samples write to the store as their restic runs return,
		// and the store closes once the process does.
		c.Service.WaitForSamples()
	} else {
		log.Printf("shutdown: restic still running after %s, leaving it", resticEndGrace)
	}
	log.Printf("shutdown: done")
}
