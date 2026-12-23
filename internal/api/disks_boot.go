package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/bootdrill"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// The calls a node makes to home for a start test of one of its image sets:
// whether home can run it, to run it, and how it went.
const (
	nodeBootCanPath   = "/node/boot/can"
	nodeBootPath      = "/node/boot"
	nodeBootStatePath = "/node/boot/state"
)

// Why a start test cannot run. A refusal home gives back is passed on with
// "server-" in front.
const (
	bootWhyNoServer = "no-server"
	bootWhyOffline  = "server-offline"
	bootWhyOld      = "server-old"
	bootWhyLocation = "location"
	bootWhyBusy     = "busy"
	bootWhyNoRepo   = "no-repo"
	bootWhyNoImage  = "no-image"
	bootWhyLost     = "lost"
	// A file mode image needs the disk image helper to bring its files
	// back into the machine's disks, which home and a computer without the
	// helper lack.
	bootWhyFiles = "files"
)

// bootRefusal is why a start test cannot run, as a code the page explains.
type bootRefusal struct{ code string }

func (r bootRefusal) Error() string { return "the start test cannot run here: " + r.code }

var (
	errHomeOffline = errors.New("this computer cannot reach its server right now")
	errHomeTooOld  = errors.New("the server does not know this call")
)

// bootWhy is the code of a runner's refusal.
func bootWhy(err error) string {
	switch {
	case errors.Is(err, bootdrill.ErrNotLinux):
		return "not-linux"
	case errors.Is(err, bootdrill.ErrNoKVM):
		return "no-kvm"
	case errors.Is(err, bootdrill.ErrNoQEMU):
		return "no-qemu"
	case errors.Is(err, bootdrill.ErrNoFirmware):
		return "no-firmware"
	}
	return "no-libvirt"
}

// homeBootWait bounds a start test on home, from the ask to the result.
const homeBootWait = 40 * time.Minute

// homeBootPoll is how often a node asks home how its start test goes.
const homeBootPoll = 5 * time.Second

// nodeBootAsk is a node's word about a start test of one of its sets.
type nodeBootAsk struct {
	Set      string `json:"set"`
	Snapshot string `json:"snapshot,omitempty"`
}

// nodeBootAnswer is home's answer: a refusal code, or how the test goes.
type nodeBootAnswer struct {
	Code       string           `json:"code,omitempty"`
	Running    bool             `json:"running,omitempty"`
	Done       bool             `json:"done,omitempty"`
	Result     bootdrill.Result `json:"result"`
	Screenshot []byte           `json:"screenshot,omitempty"`
	Error      string           `json:"error,omitempty"`
	Server     string           `json:"server,omitempty"`
}

// nodeBoot is a start test home runs for a node.
type nodeBoot struct {
	done   bool
	result bootdrill.Result
	err    string
}

// bootHere returns how this instance starts images itself: through libvirt
// on a server, with QEMU on a Linux computer with KVM. dir is where the disk
// file goes.
func (s *Service) bootHere(ctx context.Context) (r bootdrill.Runner, dir string, err error) {
	if f := s.disks.bootHere; f != nil {
		return f(ctx)
	}
	var libvirtErr error
	if s.platformFn().Kind() != platform.KindDesktop {
		libvirtErr = bootdrill.ErrNoLibvirt
		if v, ok := s.virsh.(bootdrill.Virsh); ok {
			lv, err := bootdrill.NewLibvirt(ctx, v, func(p string) (string, error) { return s.toHostPath(p), nil })
			if err == nil {
				base, err := s.foreignVMDestBase("")
				if err != nil {
					return nil, "", err
				}
				return lv, base, os.MkdirAll(base, 0o750)
			}
			libvirtErr = err
		}
	}
	q, err := bootdrill.Local()
	if err != nil {
		return nil, "", cmp.Or(libvirtErr, err)
	}
	dir = filepath.Join(s.cfg.DataDir, "boot-drill")
	return q, dir, os.MkdirAll(dir, 0o700)
}

// bootPlace is where a start test of a set runs: here with runner, or on
// home.
type bootPlace struct {
	runner bootdrill.Runner
	dir    string
}

// bootPlaceFor works out where a start test of set can run, or why it
// cannot. Home runs it for a node when the set's images lie in the
// repository home placed this node's folders in, which home opens itself.
func (s *Service) bootPlaceFor(ctx context.Context, set store.DiskSet) (bootPlace, error) {
	r, dir, hereErr := s.bootHere(ctx)
	if hereErr == nil {
		return bootPlace{runner: r, dir: dir}, nil
	}
	if !s.backsUpAsNode() {
		if s.platformFn().Kind() == platform.KindDesktop {
			return bootPlace{}, bootRefusal{bootWhyNoServer}
		}
		return bootPlace{}, bootRefusal{bootWhy(hereErr)}
	}
	if set.Target != "" {
		return bootPlace{}, bootRefusal{bootWhyLocation}
	}
	if _, ok, err := s.placedSection("files"); err != nil || !ok {
		return bootPlace{}, cmp.Or(err, error(bootRefusal{bootWhyLocation}))
	}
	var can nodeBootAnswer
	if err := s.callHome(ctx, nodeBootCanPath, nodeBootAsk{Set: set.ID}, &can); err != nil {
		return bootPlace{}, homeRefusal(err)
	}
	if can.Code != "" {
		return bootPlace{}, serverRefusal(can.Code)
	}
	return bootPlace{}, nil
}

func homeRefusal(err error) error {
	switch {
	case errors.Is(err, errHomeOffline):
		return bootRefusal{bootWhyOffline}
	case errors.Is(err, errHomeTooOld):
		return bootRefusal{bootWhyOld}
	}
	return err
}

// serverRefusal passes on a refusal of home's. That home lacks a copy of the
// set's images means the images lie where only this computer reaches.
func serverRefusal(code string) error {
	switch code {
	case bootWhyNoRepo:
		return bootRefusal{bootWhyLocation}
	case bootWhyBusy, bootWhyNoImage:
		return bootRefusal{code}
	}
	return bootRefusal{"server-" + code}
}

// callHome sends in to home over this node's link and reads the answer into
// out.
func (s *Service) callHome(ctx context.Context, path string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	call := s.disks.callHome
	if call == nil {
		s.nodeMu.Lock()
		link := s.homeLink
		s.nodeMu.Unlock()
		if link == nil || !link.Online() {
			return errHomeOffline
		}
		call = link.Call
	}
	cctx, cancel := context.WithTimeout(ctx, nodeCallTimeout)
	defer cancel()
	status, answer, err := call(cctx, path, body)
	switch {
	case err != nil:
		return err
	case status == http.StatusNotFound:
		return errHomeTooOld
	case status != http.StatusOK:
		return fmt.Errorf("the server refused the call with HTTP %d", status)
	case json.Unmarshal(answer, out) != nil:
		return errors.New("the server's answer could not be read")
	}
	return nil
}

// newestDiskImage is the newest image of a set, with the repository it lies
// in.
func (s *Service) newestDiskImage(ctx context.Context, set store.DiskSet) (diskimage.Repo, string, error) {
	repo, mode, eng, err := s.diskHome(ctx, set)
	if err != nil {
		return nil, "", err
	}
	snaps := s.refreshDiskStats(ctx, set.ID, repo, mode)
	if len(snaps) == 0 {
		return nil, "", errDiskNoImage
	}
	newest := slices.MaxFunc(snaps, func(a, b restic.Snapshot) int { return strings.Compare(a.Time, b.Time) })
	return s.diskRepo(eng, repo, mode), newest.ID, nil
}

// StartDiskBootDrill starts the newest image of a set in a virtual machine,
// here or on home, and records how it went once it is over.
func (s *Service) StartDiskBootDrill(ctx context.Context, setID string) error {
	set, err := s.store.GetDiskSet(setID)
	if err != nil {
		return err
	}
	repo, snap, err := s.newestDiskImage(ctx, set)
	if err != nil {
		return err
	}
	disks, err := diskimage.SnapshotDisks(ctx, repo, snap)
	if err != nil {
		return err
	}
	var files func(context.Context, []diskimage.SnapshotDisk, []string) error
	if slices.ContainsFunc(disks, inFiles) {
		if files, err = s.bootFiles(ctx, set, repo, snap); err != nil {
			return err
		}
	}
	place, err := s.bootPlaceFor(ctx, set)
	if err != nil {
		return err
	}
	if files != nil && place.runner == nil {
		return bootRefusal{bootWhyFiles}
	}
	s.disks.mu.Lock()
	if s.disks.boots[set.ID] {
		s.disks.mu.Unlock()
		return bootRefusal{bootWhyBusy}
	}
	if s.disks.boots == nil {
		s.disks.boots = map[string]bool{}
	}
	s.disks.boots[set.ID] = true
	s.disks.mu.Unlock()
	if place.runner != nil && !s.disks.bootSlot.TryLock() {
		s.endBoot(set.ID)
		return bootRefusal{bootWhyBusy}
	}
	go func() {
		defer s.endBoot(set.ID)
		bctx, cancel := context.WithTimeout(s.StopContext(), homeBootWait)
		defer cancel()
		var (
			res    bootdrill.Result
			server string
			err    error
		)
		if place.runner != nil {
			defer s.disks.bootSlot.Unlock()
			res, err = bootdrill.Run(bctx, bootdrill.Options{Repo: repo, Snapshot: snap, Dir: place.dir, Runner: place.runner, Watch: s.disks.bootWatch, Files: files})
			server = s.pairName()
		} else {
			res, server, err = s.bootOnHome(bctx, set.ID, snap)
		}
		if err := s.recordBootDrill(set.ID, snap, res, server, err); err != nil {
			log.Printf("disks: %s: record the start test: %v", set.Name, err)
		}
	}()
	return nil
}

func inFiles(d diskimage.SnapshotDisk) bool {
	return d.Layout.System["linux.mode"] == linuxdisk.ModeFiles
}

// imageAttacher puts the disk files of a start test behind loop devices of
// the helper, where the files of a file mode image can come back.
type imageAttacher interface {
	AttachImages(ctx context.Context, paths []string, ids []diskimage.Identity) ([]diskimage.Target, error)
	spanSource
}

// bootFiles is how a start test here brings back the files of the file mode
// image snap of set, once the blocks of its disks are in the machine's disk
// files.
func (s *Service) bootFiles(ctx context.Context, set store.DiskSet, repo diskimage.Repo, snap string) (func(context.Context, []diskimage.SnapshotDisk, []string) error, error) {
	src, err := s.diskSource()
	if err != nil {
		return nil, err
	}
	att, ok := src.(imageAttacher)
	if !ok {
		return nil, bootRefusal{bootWhyFiles}
	}
	home, mode, eng, err := s.diskHome(ctx, set)
	if err != nil {
		return nil, err
	}
	r, err := fileRepo(eng, home, mode)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, disks []diskimage.SnapshotDisk, paths []string) error {
		records := map[string][]byte{}
		ids := make([]diskimage.Identity, len(disks))
		for i, d := range disks {
			ids[i] = d.Manifest.Identity
			if !inFiles(d) {
				continue
			}
			recs, err := diskimage.ReadRecords(ctx, repo, snap, d.Manifest.Key)
			if err != nil {
				return err
			}
			maps.Copy(records, recs)
		}
		im, _, err := linuxdisk.ReadImage(records)
		if err != nil {
			return err
		}
		ts, err := att.AttachImages(ctx, paths, ids)
		if err != nil {
			return err
		}
		defer func() {
			for _, t := range ts {
				_ = t.Close()
			}
		}()
		onto := map[string]diskimage.Target{}
		for i, d := range disks {
			if !inFiles(d) {
				continue
			}
			name, err := imageDiskName(im, ids[i])
			if err != nil {
				return err
			}
			onto[name] = ts[i]
		}
		_, err = att.RestoreFiles(ctx, onto, records, nil, r, func(string, float64) {})
		return err
	}, nil
}

func (s *Service) endBoot(setID string) {
	s.disks.mu.Lock()
	delete(s.disks.boots, setID)
	s.disks.mu.Unlock()
}

func (s *Service) bootRunning(setID string) bool {
	s.disks.mu.Lock()
	defer s.disks.mu.Unlock()
	return s.disks.boots[setID]
}

// bootOnHome asks home to start an image and waits for the result. A few
// calls in a row may get lost on the relay before it gives up.
func (s *Service) bootOnHome(ctx context.Context, setID, snap string) (bootdrill.Result, string, error) {
	var a nodeBootAnswer
	if err := s.callHome(ctx, nodeBootPath, nodeBootAsk{Set: setID, Snapshot: snap}, &a); err != nil {
		return bootdrill.Result{}, "", homeRefusal(err)
	}
	if a.Code != "" {
		return bootdrill.Result{}, a.Server, serverRefusal(a.Code)
	}
	misses := 0
	for {
		t := time.NewTimer(cmp.Or(s.disks.bootPoll, homeBootPoll))
		select {
		case <-ctx.Done():
			t.Stop()
			return bootdrill.Result{}, a.Server, ctx.Err()
		case <-t.C:
		}
		var st nodeBootAnswer
		if err := s.callHome(ctx, nodeBootStatePath, nodeBootAsk{Set: setID}, &st); err != nil {
			if misses++; misses > 12 {
				return bootdrill.Result{}, a.Server, homeRefusal(err)
			}
			continue
		}
		misses = 0
		switch {
		case st.Code != "":
			return bootdrill.Result{}, st.Server, serverRefusal(st.Code)
		case !st.Done:
			continue
		case st.Error != "":
			return st.Result, st.Server, errors.New(st.Error)
		}
		st.Result.Screenshot = st.Screenshot
		return st.Result, st.Server, nil
	}
}

func (s *Service) bootScreensDir() string {
	return filepath.Join(s.cfg.DataDir, "boot-drill", "screens")
}

func (s *Service) bootScreenPath(setID string) string {
	return filepath.Join(s.bootScreensDir(), setID+".png")
}

// recordBootDrill keeps how a start test went, and the last screen it saw
// for the card. A test without a screen takes the old one away, so the card
// never shows a screen from another test.
func (s *Service) recordBootDrill(setID, snap string, res bootdrill.Result, server string, err error) error {
	d := store.RestoreDrill{Domain: store.DisksDomain, Source: setID, Kind: diskDrillBoot, At: time.Now().Unix(), SnapshotID: shortID(snap), Item: server}
	d.OK = err == nil && res.OK()
	switch {
	case err != nil:
		d.Detail = truncateRunError(err)
	case res.Outcome == bootdrill.Loops:
		d.Detail = bootdrill.Loops
	case !d.OK:
		d.Detail = cmp.Or(res.Reason, bootdrill.Failed)
	}
	screen := s.bootScreenPath(setID)
	if len(res.Screenshot) > 0 {
		if err := s.cfg.Box.WriteFile(screen, res.Screenshot, 0o600); err != nil {
			return err
		}
	} else {
		_ = os.Remove(screen)
	}
	return s.store.AddRestoreDrill(d)
}

// bootDrillView is how the card shows a start test on record.
func (s *Service) bootDrillView(d store.RestoreDrill) diskDrillView {
	v := diskDrillView{At: d.At, OK: d.OK, Server: d.Item, Outcome: bootdrill.Started}
	if !d.OK {
		v.Outcome = bootdrill.Failed
		if d.Detail == bootdrill.Loops {
			v.Outcome = bootdrill.Loops
		} else {
			v.Reason = d.Detail
		}
	}
	if _, err := os.Stat(s.bootScreenPath(d.Source)); err == nil {
		v.Shot = true
	}
	return v
}

// diskBootView is what the start test card reads: whether a test runs, the
// last one on record, and why a test cannot run.
type diskBootView struct {
	Running bool          `json:"running"`
	Drill   diskDrillView `json:"drill"`
	Why     string        `json:"why,omitempty"`
	Where   string        `json:"where,omitempty"`
}

// DiskBootDrill says how the start test of a set stands.
func (s *Service) DiskBootDrill(ctx context.Context, setID string) (diskBootView, error) {
	set, err := s.store.GetDiskSet(setID)
	if err != nil {
		return diskBootView{}, err
	}
	v := diskBootView{Running: s.bootRunning(set.ID)}
	if d, ok, err := s.store.LatestRestoreDrillKind(store.DisksDomain, set.ID, diskDrillBoot); err == nil && ok {
		v.Drill = s.bootDrillView(d)
	}
	if v.Running {
		return v, nil
	}
	place, err := s.bootPlaceFor(ctx, set)
	var refusal bootRefusal
	switch {
	case errors.As(err, &refusal):
		v.Why = refusal.code
	case err != nil:
		return v, err
	case place.runner != nil:
		v.Where = "here"
	default:
		v.Where = "server"
	}
	return v, nil
}

// answerNodeBoot answers a node's calls about a start test.
func (s *Service) answerNodeBoot(w http.ResponseWriter, r *http.Request, nodeID string) {
	var ask nodeBootAsk
	body, err := io.ReadAll(io.LimitReader(r.Body, maxNodeCall))
	if err != nil || json.Unmarshal(body, &ask) != nil || ask.Set == "" {
		writeJSON(w, http.StatusBadRequest, failEnvelope(errors.New("the call does not read")))
		return
	}
	key := nodeID + "/" + ask.Set
	switch r.URL.Path {
	case nodeBootCanPath:
		_, _, _, code := s.nodeBootReady(r.Context(), nodeID)
		writeJSON(w, http.StatusOK, nodeBootAnswer{Code: code, Server: s.pairName()})
	case nodeBootPath:
		writeJSON(w, http.StatusOK, s.startNodeBoot(r.Context(), nodeID, key, ask))
	default:
		s.disks.mu.Lock()
		b := s.disks.nodeBoots[key]
		var a nodeBootAnswer
		switch {
		case b == nil:
			a.Code = bootWhyLost
		case b.done:
			a = nodeBootAnswer{Done: true, Result: b.result, Screenshot: b.result.Screenshot, Error: b.err}
			delete(s.disks.nodeBoots, key)
		default:
			a.Running = true
		}
		s.disks.mu.Unlock()
		a.Server = s.pairName()
		writeJSON(w, http.StatusOK, a)
	}
}

// nodeBootReady finds how this home starts images and the repository it
// watches a node's folders in, or the code of why it cannot.
func (s *Service) nodeBootReady(ctx context.Context, nodeID string) (bootdrill.Runner, string, diskimage.Repo, string) {
	r, dir, err := s.bootHere(ctx)
	if err != nil {
		return nil, "", nil, bootWhy(err)
	}
	repo, err := s.nodeDiskRepo(ctx, nodeID)
	if err != nil {
		log.Printf("disks: the folders repository of node %s: %v", nodeID, err)
	}
	if repo == nil {
		return nil, "", nil, bootWhyNoRepo
	}
	return r, dir, repo, ""
}

// nodeDiskRepo opens the repository home watches a node's folders in, which
// holds the images of its sets that name no storage location. It reads
// without a lock, as everything home reads there.
func (s *Service) nodeDiskRepo(ctx context.Context, nodeID string) (diskimage.Repo, error) {
	if f := s.disks.nodeRepo; f != nil {
		return f(ctx, nodeID)
	}
	n, err := s.store.GetNode(nodeID)
	if err != nil {
		return nil, err
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, err
	}
	src, ok, err := s.onwardSourceOf(ctx, settings, n, "files")
	if err != nil || !ok {
		return nil, err
	}
	mode := src.mode
	mode.NoLock = true
	return s.diskRepo(s.engine, src.loc, mode), nil
}

func (s *Service) startNodeBoot(ctx context.Context, nodeID, key string, ask nodeBootAsk) nodeBootAnswer {
	no := func(code string) nodeBootAnswer { return nodeBootAnswer{Code: code, Server: s.pairName()} }
	runner, dir, repo, code := s.nodeBootReady(ctx, nodeID)
	if code != "" {
		return no(code)
	}
	snaps, err := repo.Snapshots(ctx, diskimage.SetTag(ask.Set))
	if err != nil || !slices.ContainsFunc(snaps, func(sn diskimage.Snapshot) bool { return sn.ID == ask.Snapshot }) {
		return no(bootWhyNoImage)
	}
	if !s.disks.bootSlot.TryLock() {
		return no(bootWhyBusy)
	}
	b := &nodeBoot{}
	s.disks.mu.Lock()
	if s.disks.nodeBoots == nil {
		s.disks.nodeBoots = map[string]*nodeBoot{}
	}
	s.disks.nodeBoots[key] = b
	s.disks.mu.Unlock()
	go func() {
		defer s.disks.bootSlot.Unlock()
		bctx, cancel := context.WithTimeout(s.StopContext(), homeBootWait)
		defer cancel()
		res, err := bootdrill.Run(bctx, bootdrill.Options{Repo: repo, Snapshot: ask.Snapshot, Dir: dir, Runner: runner, Watch: s.disks.bootWatch})
		s.disks.mu.Lock()
		b.done, b.result = true, res
		if err != nil {
			b.err = truncateRunError(err)
		}
		s.disks.mu.Unlock()
	}()
	return nodeBootAnswer{Running: true, Server: s.pairName()}
}

func (h *Handler) handleDiskBootDrill(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.DiskBootDrill(r.Context(), r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusOK, diskFail(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"boot": v}))
}

func (h *Handler) handleDiskBootScreen(w http.ResponseWriter, r *http.Request) {
	set, err := h.svc.store.GetDiskSet(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	b, err := h.cfg.Box.ReadFile(h.svc.bootScreenPath(set.ID))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(b)
}
