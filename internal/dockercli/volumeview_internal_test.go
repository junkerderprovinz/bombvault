package dockercli

import (
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/volume"

	"github.com/junkerderprovinz/bombvault/internal/model"
)

// bombvaultSelf is the inspect of a BombVault container with Host Data at
// /host/user and its config folder.
func bombvaultSelf() container.InspectResponse {
	return container.InspectResponse{
		ID: "abc123", Image: "sha256:img",
		HostConfig: &container.HostConfig{},
		Mounts: []container.MountPoint{
			{Type: mount.TypeBind, Source: "/mnt", Destination: "/host/user", RW: true, Propagation: mount.PropagationRSlave},
			{Type: mount.TypeBind, Source: "/mnt/user/appdata/bombvault", Destination: "/config", RW: true},
		},
	}
}

func volumeMounts(host *container.HostConfig) []mount.Mount {
	var out []mount.Mount
	for _, m := range host.Mounts {
		if m.Type == mount.TypeVolume {
			out = append(out, m)
		}
	}
	return out
}

func TestVolumeViewShowsEachVolumeReadOnlyBelowItsOwnRoot(t *testing.T) {
	cfg, host, err := volumeViewConfig(bombvaultSelf(), SnapViewPrefix+"vol1", "inst", []string{"immich_model-cache", "pgdata"}, false)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Image != "sha256:img" || !slices.Contains(cfg.Entrypoint, SnapViewPrefix+"vol1") {
		t.Errorf("image %q, entrypoint %q: a view runs this container's own image and carries its name", cfg.Image, cfg.Entrypoint)
	}
	if cfg.Labels[SnapViewLabel] != "1" || cfg.Labels[SnapViewInstanceLabel] != "inst" {
		t.Errorf("labels = %v; without the view labels the boot sweep cannot find a leftover", cfg.Labels)
	}
	if host.PidMode != "container:abc123" || host.NetworkMode != "container:abc123" {
		t.Errorf("pid %q, network %q: the view has to share this container's namespaces", host.PidMode, host.NetworkMode)
	}
	if !slices.Equal(host.CapDrop, []string{"ALL"}) || !slices.Contains(host.SecurityOpt, "no-new-privileges") {
		t.Errorf("cap drop %v, security %v", host.CapDrop, host.SecurityOpt)
	}
	if host.Memory != 32<<20 || host.PidsLimit == nil || *host.PidsLimit != 16 {
		t.Errorf("memory %d, pids %v", host.Memory, host.PidsLimit)
	}
	if !slices.ContainsFunc(host.Mounts, func(m mount.Mount) bool { return m.Target == "/host/user" && m.Source == "/mnt" }) {
		t.Errorf("mounts = %+v; restic reads the repository through this container's own mounts", host.Mounts)
	}

	got := volumeMounts(host)
	if len(got) != 2 {
		t.Fatalf("volume mounts = %+v", got)
	}
	for i, name := range []string{"immich_model-cache", "pgdata"} {
		m := got[i]
		if m.Source != name || m.Target != "/volumes/"+name || !m.ReadOnly {
			t.Errorf("mount %d = %+v, want %s read-only at /volumes/%s", i, m, name, name)
		}
		if m.VolumeOptions == nil || !m.VolumeOptions.NoCopy {
			t.Errorf("mount %d options = %+v; Docker must never fill a volume from the view's image", i, m.VolumeOptions)
		}
	}
}

func TestWritableVolumeViewMountsTheVolumesReadWrite(t *testing.T) {
	_, host, err := volumeViewConfig(bombvaultSelf(), SnapViewPrefix+"vol2", "inst", []string{"pgdata"}, true)
	if err != nil {
		t.Fatal(err)
	}
	got := volumeMounts(host)
	if len(got) != 1 || got[0].ReadOnly || got[0].Target != "/volumes/pgdata" {
		t.Fatalf("volume mounts = %+v, want pgdata writable at /volumes/pgdata", got)
	}
}

func TestVolumeViewRefusesAContainerWithAMountWhereTheVolumesGo(t *testing.T) {
	for _, dest := range []string{"/volumes", "/volumes/pgdata"} {
		self := bombvaultSelf()
		self.Mounts = append(self.Mounts, container.MountPoint{Type: mount.TypeBind, Source: "/var/lib/docker/volumes", Destination: dest})
		if _, _, err := volumeViewConfig(self, SnapViewPrefix+"vol3", "inst", []string{"pgdata"}, false); !errors.Is(err, ErrVolumeRootTaken) {
			t.Errorf("mount at %s: err = %v; Docker would create the mountpoints through that bind on the host", dest, err)
		}
	}
	self := bombvaultSelf()
	self.Mounts = append(self.Mounts, container.MountPoint{Type: mount.TypeBind, Source: "/srv", Destination: "/volumesextra"})
	if _, _, err := volumeViewConfig(self, SnapViewPrefix+"vol3", "inst", []string{"pgdata"}, false); err != nil {
		t.Errorf("a mount that only shares the prefix refused: %v", err)
	}
}

func TestVolumeViewRefusesANameDockerWouldNotGiveAVolume(t *testing.T) {
	for _, name := range []string{"", "a", "../etc", "a/b", ".hidden", "-x", "x y"} {
		if _, _, err := volumeViewConfig(bombvaultSelf(), SnapViewPrefix+"vol4", "inst", []string{name}, false); err == nil {
			t.Errorf("volume %q accepted", name)
		}
	}
}

func TestVolumeCreateCarriesTheRecordedDriverOptionsAndLabels(t *testing.T) {
	v := model.Volume{
		Name:       "media_nfs",
		Driver:     "local",
		DriverOpts: map[string]string{"type": "nfs", "o": "addr=10.0.0.5,rw", "device": ":/export/media"},
		Labels:     map[string]string{"com.docker.compose.project": "media", "com.docker.compose.volume": "nfs"},
	}
	got := volumeCreateOptions(v)
	if got.Name != v.Name || got.Driver != v.Driver || !maps.Equal(got.DriverOpts, v.DriverOpts) || !maps.Equal(got.Labels, v.Labels) {
		t.Fatalf("create options = %+v, want %+v", got, v)
	}
}

func TestVolumeInspectKeepsWhatARestoreCreatesItFrom(t *testing.T) {
	got := modelVolume(volume.Volume{
		Name: "pgdata", Driver: "local", Mountpoint: "/var/lib/docker/volumes/pgdata/_data", Scope: "local",
		Options: map[string]string{"type": "tmpfs"},
		Labels:  map[string]string{"com.docker.compose.project": "immich"},
	})
	want := model.Volume{
		Name: "pgdata", Driver: "local",
		DriverOpts: map[string]string{"type": "tmpfs"},
		Labels:     map[string]string{"com.docker.compose.project": "immich"},
	}
	if got.Name != want.Name || got.Driver != want.Driver || !maps.Equal(got.DriverOpts, want.DriverOpts) || !maps.Equal(got.Labels, want.Labels) {
		t.Fatalf("volume = %+v, want %+v", got, want)
	}
}
