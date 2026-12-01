package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
	"github.com/junkerderprovinz/bombvault/internal/zfs"
)

// volumeViewHost is the Docker side of a volume view, nil when the Docker
// adapter has none. A volume view shows restic the named volumes of a
// container that Host Data does not reach, so they go into the same snapshot
// as its other folders. To Docker, the probe and the sweep it is a snapshot
// view like any other.
func (s *Service) volumeViewHost() dockercli.VolumeViewHost {
	h, _ := s.docker.(dockercli.VolumeViewHost)
	return h
}

// volumesOutsideHostData returns the named volumes of in that Host Data does
// not reach and that no exclude line leaves out, each once. An anonymous
// volume stays out, as it does of the warning about such data.
func (s *Service) volumesOutsideHostData(in model.Inspect, excludes []string) []model.Mount {
	var out []model.Mount
	for _, m := range in.Mounts {
		if m.Type != "volume" || m.Source == "" || isAnonymousVolume(m) || !dockercli.ValidVolumeName(m.Name) {
			continue
		}
		if _, reached := s.toContainerPath(m.Source); reached || s.excludesMount(excludes, m) {
			continue
		}
		if !slices.ContainsFunc(out, func(o model.Mount) bool { return o.Name == m.Name }) {
			out = append(out, m)
		}
	}
	return out
}

// volumesThroughView is volumesOutsideHostData on a host that lets this
// container use a volume view, and nothing elsewhere, so the backup keeps
// warning about them there.
func (s *Service) volumesThroughView(ctx context.Context, in model.Inspect, excludes []string) []model.Mount {
	vols := s.volumesOutsideHostData(in, excludes)
	if len(vols) == 0 {
		return nil
	}
	if err := s.probeVolumeView(ctx); err != nil {
		log.Printf("api: volumes outside Host Data cannot be read through a view on this host: %v", err)
		return nil
	}
	return vols
}

// probeVolumeView is probeSnapView for a volume view. A refusal that holds
// for as long as this process runs is kept, so opening the folder card does
// not start a view each time.
func (s *Service) probeVolumeView(ctx context.Context) error {
	if refused := s.volumeViewRefusal.Load(); refused != nil {
		return *refused
	}
	host := s.volumeViewHost()
	if host == nil {
		return errors.New("the Docker adapter cannot start one")
	}
	err := s.probeView(ctx, &s.volumeViewOK, func(name string) error {
		return host.StartVolumeView(ctx, name, s.instanceID(), nil, false)
	})
	if errors.Is(err, errChrootRefused) || errors.Is(err, dockercli.ErrVolumeRootTaken) {
		s.volumeViewRefusal.Store(&err)
	}
	return err
}

// viewSeesRepo reports whether restic finds repo inside a view, which shares
// only what is mounted into this container.
func viewSeesRepo(repo string) bool {
	return restic.IsRemoteRepo(repo) || !zfs.InOwnLayer(zfsMountRecords(), zfsRealPath(repo))
}

// backupVolumes is volumesThroughView for the backup of the container name
// into repo, with the exclude lines stored for it. It has none when restic
// would not find repo inside a view.
func (s *Service) backupVolumes(ctx context.Context, name string, in model.Inspect, repo string) []model.Mount {
	stored, _ := s.store.GetTargetByContainer(name)
	if len(s.volumesOutsideHostData(in, stored.Excludes)) == 0 {
		return nil
	}
	if !viewSeesRepo(repo) {
		log.Printf("api: backup %q: the repository lies inside BombVault's own container, so a volume view cannot reach it", name) //nolint:gosec // G706: %q-quoted
		return nil
	}
	return s.volumesThroughView(ctx, in, stored.Excludes)
}

// restoreVolumes splits the volumes of tg that go back through a view off the
// paths a snapshot recorded. Where no view can write them, they stay with
// the other paths, and the restore names them as left out.
func (s *Service) restoreVolumes(ctx context.Context, repo string, tg store.Target, recorded []string) ([]backup.VolumeRestore, []string) {
	var def containerDefinition
	if tg.Definition == "" || json.Unmarshal([]byte(tg.Definition), &def) != nil {
		return nil, recorded
	}
	vols, rest := s.volumeRoots(def, recorded)
	if len(vols) == 0 {
		return nil, recorded
	}
	if !viewSeesRepo(repo) {
		log.Printf("api: restore: the repository lies inside BombVault's own container, so a volume view cannot reach it")
		return nil, recorded
	}
	if err := s.probeVolumeView(ctx); err != nil {
		log.Printf("api: restore: volumes outside Host Data cannot be written through a view on this host: %v", err)
		return nil, recorded
	}
	return vols, rest
}

// storedInViews reports whether every path stored for the container name is
// where Host Data once showed one of vols, which a view reads now.
func (s *Service) storedInViews(name string, vols []model.Mount) bool {
	tg, err := s.store.GetTargetByContainer(name)
	if err != nil || len(vols) == 0 {
		return false
	}
	stored := includesOnly(tg.SelectedPaths)
	if len(tg.SelectedPaths) == 0 {
		stored = tg.AppdataPaths
	}
	own := make(map[string]model.Mount, len(vols))
	for _, m := range vols {
		own[m.Name] = m
	}
	return len(stored) > 0 && !slices.ContainsFunc(stored, func(p string) bool {
		_, held := s.volumeAt(p, own)
		return !held
	})
}

// holdsViewedVolume reports whether sn recorded a volume read through a view.
func holdsViewedVolume(sn restic.Snapshot) bool {
	return slices.ContainsFunc(sn.Paths, func(p string) bool { return strings.HasPrefix(p, dockercli.VolumeViewRoot+"/") })
}

// withoutSubtrees drops from stored the paths vols restore through a view.
func withoutSubtrees(stored []string, vols []backup.VolumeRestore) []string {
	return slices.DeleteFunc(slices.Clone(stored), func(p string) bool {
		return slices.ContainsFunc(vols, func(v backup.VolumeRestore) bool { return v.Subtree == p })
	})
}

func volumeNames(vols []model.Mount) []string {
	names := make([]string, len(vols))
	for i, m := range vols {
		names[i] = m.Name
	}
	return names
}

func volumePaths(vols []model.Mount) []string {
	paths := make([]string, len(vols))
	for i, m := range vols {
		paths[i] = dockercli.VolumeViewPath(m.Name)
	}
	return paths
}

// withoutVolumeSources drops the host paths of vols from outside, the folders
// the run would otherwise warn it left out.
func withoutVolumeSources(outside []string, vols []model.Mount) []string {
	return slices.DeleteFunc(slices.Clone(outside), func(src string) bool {
		return slices.ContainsFunc(vols, func(m model.Mount) bool { return path.Clean(m.Source) == src })
	})
}

// volumeSpecs records the named volumes of in as a restore creates them
// again. A volume that cannot be inspected keeps its name, which creates it
// with Docker's defaults.
func (s *Service) volumeSpecs(ctx context.Context, in model.Inspect) []model.Volume {
	host := s.volumeViewHost()
	var out []model.Volume
	for _, m := range in.Mounts {
		if m.Type != "volume" || isAnonymousVolume(m) || !dockercli.ValidVolumeName(m.Name) ||
			slices.ContainsFunc(out, func(v model.Volume) bool { return v.Name == m.Name }) {
			continue
		}
		v := model.Volume{Name: m.Name}
		if host != nil {
			if got, found, err := host.Volume(ctx, m.Name); err != nil {
				log.Printf("api: backup: inspect the volume %s: %v", m.Name, err)
			} else if found {
				v = got
			}
		}
		out = append(out, v)
	}
	return out
}

// volumeViewRead is the restic of a backup that reads some of its paths
// through a volume view. The view lives as long as the one read does.
type volumeViewRead struct {
	backup.Restic
	svc     *Service
	volumes []string
	read    func(root string) backup.Restic
}

func (v *volumeViewRead) Backup(ctx context.Context, repo string, paths, tags []string, excludes ...string) (backup.Summary, error) {
	name, root, err := v.svc.openVolumeView(ctx, v.volumes, false)
	if err != nil {
		return backup.Summary{}, err
	}
	defer v.svc.removeSnapView(ctx, name)
	return v.read(root).Backup(ctx, repo, paths, tags, excludes...)
}

// openVolumeView starts a view of volumes and returns its name and the root
// restic runs in. A view that does not show every volume is removed again.
func (s *Service) openVolumeView(ctx context.Context, volumes []string, writable bool) (name, root string, err error) {
	host := s.volumeViewHost()
	name = snapViewName(s.instanceID(), "vol-"+strconv.FormatInt(time.Now().UnixNano(), 36))
	if err := host.StartVolumeView(ctx, name, s.instanceID(), volumes, writable); err != nil {
		return "", "", fmt.Errorf("volume view: %w", err)
	}
	pid, err := findViewPID(ctx, name)
	if err != nil {
		s.removeSnapView(ctx, name)
		return "", "", fmt.Errorf("volume view: %w", err)
	}
	root = viewRoot(pid)
	for _, v := range volumes {
		if _, err := os.Stat(root + dockercli.VolumeViewPath(v)); err != nil {
			s.removeSnapView(ctx, name)
			return "", "", fmt.Errorf("volume view: the volume %s is not in it: %w", v, err)
		}
	}
	return name, root, nil
}

// volumeRoots takes from the paths a snapshot recorded those that hold one of
// the container's own named volumes outside Host Data and returns them as the
// volumes to restore, with the paths left. A path below the view root counts
// only as exactly the folder of such a volume. A snapshot from when Host Data
// reached the volume recorded it below the mount, and that path is matched
// through the volume's name and source once Host Data no longer reaches it.
func (s *Service) volumeRoots(def containerDefinition, recorded []string) (vols []backup.VolumeRestore, rest []string) {
	own := map[string]model.Mount{}
	for _, m := range def.Inspect.Mounts {
		if m.Type == "volume" && !isAnonymousVolume(m) && dockercli.ValidVolumeName(m.Name) {
			own[m.Name] = m
		}
	}
	spec := func(name string) model.Volume {
		if i := slices.IndexFunc(def.Volumes, func(v model.Volume) bool { return v.Name == name }); i >= 0 {
			return def.Volumes[i]
		}
		return model.Volume{Name: name}
	}
	for _, p := range recorded {
		name, ok := s.volumeAt(p, own)
		if !ok || slices.ContainsFunc(vols, func(v backup.VolumeRestore) bool { return v.Volume.Name == name }) {
			rest = append(rest, p)
			continue
		}
		vols = append(vols, backup.VolumeRestore{Volume: spec(name), Subtree: p})
	}
	return vols, rest
}

// volumeAt names the volume of own that the recorded path p holds.
func (s *Service) volumeAt(p string, own map[string]model.Mount) (string, bool) {
	if name, ok := strings.CutPrefix(p, dockercli.VolumeViewRoot+"/"); ok {
		_, mine := own[name]
		return name, mine && p == dockercli.VolumeViewPath(name)
	}
	rel, ok := below(path.Clean(p), path.Clean(s.cfg.HostMountRoot))
	if !ok || rel == "" {
		return "", false
	}
	for name, m := range own {
		src := path.Clean(m.Source)
		if _, reached := s.toContainerPath(src); reached || !hasSegment(rel, name) {
			continue
		}
		if src == "/"+rel || strings.HasSuffix(src, "/"+rel) {
			return name, true
		}
	}
	return "", false
}

// volumeRestorer fills a restored container's volumes outside Host Data
// through a writable view.
type volumeRestorer struct {
	svc     *Service
	mode    restic.Mode
	refused *atomic.Bool
}

var _ backup.VolumeRestorer = volumeRestorer{}

func (v volumeRestorer) CreateMissing(ctx context.Context, vols []backup.VolumeRestore) error {
	host := v.svc.volumeViewHost()
	for _, vr := range vols {
		_, found, err := host.Volume(ctx, vr.Volume.Name)
		if err != nil {
			return err
		}
		if found {
			continue
		}
		log.Printf("api: restore: creating the volume %s", vr.Volume.Name)
		if err := host.CreateVolume(ctx, vr.Volume); err != nil {
			return err
		}
	}
	return nil
}

func (v volumeRestorer) Restore(ctx context.Context, repo, snapshotID string, vols []backup.VolumeRestore) error {
	names := make([]string, len(vols))
	for i, vr := range vols {
		names[i] = vr.Volume.Name
	}
	view, root, err := v.svc.openVolumeView(ctx, names, true)
	if err != nil {
		return err
	}
	defer v.svc.removeSnapView(ctx, view)
	m := v.mode
	m.Root = root
	r := &resticAdapter{engine: v.svc.engine, mode: m, metadataRefused: v.refused}
	for _, vr := range vols {
		if err := r.RestoreSubtreeTo(ctx, repo, snapshotID, vr.Subtree, dockercli.VolumeViewPath(vr.Volume.Name)); err != nil {
			return err
		}
	}
	return nil
}
