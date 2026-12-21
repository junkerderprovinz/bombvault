package api

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/schedule"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// diagReachTimeout bounds the look at one backup location.
var diagReachTimeout = 3 * time.Second

// diagTools is tools.json.
type diagTools struct {
	Restic *string `json:"restic"`
	Rclone *string `json:"rclone"`
	// Libraries are the kit's libraries as name@build, the fork's own
	// version where BombVault links one.
	Libraries []string   `json:"libraries"`
	Docker    diagDocker `json:"docker"`
}

type diagDocker struct {
	Reachable  bool   `json:"reachable"`
	Containers int    `json:"containers,omitempty"`
	Error      string `json:"error,omitempty"`
}

func (h *Handler) toolsDiagnostics(ctx context.Context) diagTools {
	v := toolVersions(h.cfg.ResticBinary, h.cfg.RcloneBinary)
	out := diagTools{Restic: v.Restic, Rclone: v.Rclone, Libraries: []string{}}
	for _, lib := range linkedLibraries() {
		out.Libraries = append(out.Libraries, lib.Name+"@"+lib.Build)
	}
	dctx, cancel := context.WithTimeout(ctx, dockerAskTimeout)
	defer cancel()
	infos, err := h.docker.List(dctx)
	if err != nil {
		out.Docker.Error = scrubSecrets(err.Error())
		return out
	}
	out.Docker = diagDocker{Reachable: true, Containers: len(infos)}
	return out
}

// diagState is state.json: how the parts that run on their own stand.
type diagState struct {
	MDNS      diagMDNS          `json:"mdns"`
	Group     diagGroup         `json:"group"`
	Fortress  diagFortress      `json:"fortress"`
	Schedules map[string]string `json:"schedules"`
	Jobs      diagJobs          `json:"jobs"`
	Locations []diagLocation    `json:"locations"`
}

type diagMDNS struct {
	Enabled  bool   `json:"enabled"`
	Running  bool   `json:"running"`
	HostOnly bool   `json:"hostOnly"`
	Error    string `json:"error,omitempty"`
}

// diagGroup counts the group's members and says how the relay stands. The
// members' names and keys stay out, and so does the relay's address, which
// for a relay of one's own can carry a token.
type diagGroup struct {
	Active          bool   `json:"active"`
	Error           string `json:"error,omitempty"`
	RelayMode       string `json:"relayMode,omitempty"`
	RelayConnected  bool   `json:"relayConnected"`
	RelayServed     bool   `json:"relayServed"`
	RelayClients    int    `json:"relayClients"`
	Members         int    `json:"members"`
	InReach         int    `json:"inReach"`
	Away            int    `json:"away"`
	Waiting         int    `json:"waiting"`
	Older           int    `json:"older"`
	MovedToFortress bool   `json:"movedToFortress"`
}

type diagFortress struct {
	Joined        bool   `json:"joined"`
	Error         string `json:"error,omitempty"`
	Members       int    `json:"members"`
	Online        int    `json:"online"`
	PhraseChanged bool   `json:"phraseChanged"`
	RemovedHere   bool   `json:"removedHere"`
}

type diagJobs struct {
	// Running are the runs without an end, Live the keys of the progress bars
	// the page shows.
	Running int      `json:"running"`
	Live    []string `json:"live"`
}

// diagLocation is one place backups go, with a quick look whether it answers.
type diagLocation struct {
	Backend string  `json:"backend"`
	Enabled bool    `json:"enabled"`
	Repos   []reach `json:"repos"`
}

func (h *Handler) stateDiagnostics(ctx context.Context, settings store.Settings, runs []store.Run) diagState {
	out := diagState{Schedules: scheduleDiagnostics(settings), Locations: []diagLocation{}}

	mdns := h.mdnsView()
	out.MDNS.Enabled, _ = mdns["enabled"].(bool)
	out.MDNS.Running, _ = mdns["running"].(bool)
	out.MDNS.HostOnly, _ = mdns["hostOnly"].(bool)
	if e, _ := mdns["error"].(string); e != "" {
		out.MDNS.Error = scrubSecrets(e)
	}

	if g, err := h.groupViewNow(); err != nil {
		out.Group.Error = scrubSecrets(err.Error())
	} else {
		out.Group = diagGroup{
			Active: g.Active, RelayMode: g.Relay.Mode, RelayConnected: g.Relay.Connected,
			RelayServed: g.Relay.Serve, RelayClients: g.Relay.ServeClients,
			Members: len(g.Members), Away: len(g.Away), Waiting: len(g.Waiting), Older: len(g.Older),
			MovedToFortress: g.Fortress,
		}
		for _, m := range g.Members {
			if m.Direct || m.Relay {
				out.Group.InReach++
			}
		}
	}

	if f, err := h.fortressViewNow(); err != nil {
		out.Fortress.Error = scrubSecrets(err.Error())
	} else {
		out.Fortress = diagFortress{Joined: f.Joined, Members: len(f.Members), PhraseChanged: f.PhraseChanged, RemovedHere: f.RemovedHere}
		for _, m := range f.Members {
			if m.Online {
				out.Fortress.Online++
			}
		}
	}

	out.Jobs.Live = []string{}
	for _, r := range runs {
		if r.Status == "running" {
			out.Jobs.Running++
		}
	}
	if h.svc.progress != nil {
		for _, e := range h.svc.progress.Snapshot() {
			out.Jobs.Live = append(out.Jobs.Live, e.Key)
		}
	}

	if locs, err := h.svc.StorageLocations(); err == nil {
		out.Locations = reachDiagnostics(ctx, locs)
	}
	return out
}

// scheduleDiagnostics names the cadence of every job that has one, empty for
// a job without a schedule.
func scheduleDiagnostics(s store.Settings) map[string]string {
	return map[string]string{
		"containers": s.ContainersSchedule, "vms": s.VMsSchedule, "flash": s.FlashSchedule,
		"config": s.ConfigSchedule, "files": s.FilesSchedule, "zfs": s.ZFSSchedule,
		"containersOffsite": s.ContainersOffsiteSchedule, "vmsOffsite": s.VMsOffsiteSchedule,
		"flashOffsite": s.FlashOffsiteSchedule, "configOffsite": s.ConfigOffsiteSchedule,
		"filesOffsite": s.FilesOffsiteSchedule, "zfsOffsite": s.ZFSOffsiteSchedule,
		"everything": s.EverythingSchedule, "drills": s.DrillsSchedule,
		"tamperTest": s.TamperTestSchedule, "digest": s.DigestSchedule,
		"watchdog": schedule.WatchdogCadence,
	}
}

// reachDiagnostics looks at every repository of locs at once, so the bundle
// waits for the slowest one alone.
func reachDiagnostics(ctx context.Context, locs []storageLocation) []diagLocation {
	out := make([]diagLocation, len(locs))
	var wg sync.WaitGroup
	for i, loc := range locs {
		out[i] = diagLocation{Backend: loc.Backend, Enabled: loc.Enabled, Repos: make([]reach, len(loc.repos))}
		for j, repo := range loc.repos {
			wg.Go(func() { out[i].Repos[j] = checkReach(ctx, repo) })
		}
	}
	wg.Wait()
	return out
}

// reach is how one repository answered: a folder that exists, a server that
// takes a connection. Checked is false where there is nothing to try without
// the tool itself, as for an rclone remote.
type reach struct {
	Location  string `json:"location"`
	Checked   bool   `json:"checked"`
	Reachable bool   `json:"reachable"`
	Millis    int64  `json:"ms,omitempty"`
	Error     string `json:"error,omitempty"`
}

func checkReach(ctx context.Context, repo string) reach {
	r := reach{Location: scrubRepoLocation(repo)}
	began := time.Now()
	var err error
	if !restic.IsRemoteRepo(repo) {
		r.Checked = true
		err = statFolder(repo)
	} else {
		addr := reachAddress(repo)
		if addr == "" {
			return r
		}
		r.Checked = true
		dctx, cancel := context.WithTimeout(ctx, diagReachTimeout)
		defer cancel()
		var c net.Conn
		if c, err = (&net.Dialer{}).DialContext(dctx, "tcp", addr); err == nil {
			_ = c.Close()
		}
	}
	r.Millis = time.Since(began).Milliseconds()
	if err != nil {
		r.Error = scrubSecrets(err.Error())
		return r
	}
	r.Reachable = true
	return r
}

// statFolder checks that a local repository's folder is there, within
// diagReachTimeout, since it may sit on a share whose server is gone.
func statFolder(path string) error {
	done := make(chan error, 1)
	go func() {
		info, err := os.Stat(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			err = errNoFolder
		case err == nil && !info.IsDir():
			err = errNotAFolder
		}
		done <- err
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(diagReachTimeout):
		return errMountSilent
	}
}

var (
	errNoFolder   = errors.New("the folder does not exist")
	errNotAFolder = errors.New("not a folder")
)

// reachAddress is the host and port a remote repository is served from, ""
// for a backend that names none: rclone remotes and the cloud services whose
// endpoint restic picks itself.
func reachAddress(repo string) string {
	scheme, rest, _ := strings.Cut(repo, ":")
	switch scheme {
	case "rest", "s3":
		if strings.Contains(rest, "://") {
			return urlAddress(rest)
		}
		host, _, _ := strings.Cut(rest, "/")
		return hostPort(host, "443")
	case "sftp":
		if strings.HasPrefix(rest, "//") {
			return urlAddress("sftp:" + rest)
		}
		if _, after, ok := strings.Cut(rest, "@"); ok {
			rest = after
		}
		host, _, _ := strings.Cut(rest, ":")
		return hostPort(host, "22")
	}
	return ""
}

func urlAddress(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	port := map[string]string{"http": "80", "https": "443", "sftp": "22"}[u.Scheme]
	if u.Port() != "" {
		port = u.Port()
	}
	return hostPort(u.Hostname(), port)
}

func hostPort(host, port string) string {
	if host == "" || port == "" {
		return ""
	}
	return net.JoinHostPort(host, port)
}
