package dockercli

import (
	"encoding/json"
	"maps"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/blkiodev"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"

	"github.com/junkerderprovinz/bombvault/internal/model"
)

// TestHostConfigRoundTripPreservesIsolationFields pins SEC-parity for restore:
// the namespace / isolation and resource fields a container was created with must
// survive backup→recreate, so a restored container keeps its original security
// posture and limits (dropping e.g. PidMode=host silently changes isolation).
func TestHostConfigRoundTripPreservesIsolationFields(t *testing.T) {
	src := &container.HostConfig{
		PidMode:    "host",
		IpcMode:    "host",
		UsernsMode: "host",
		GroupAdd:   []string{"users", "audio"},
		ExtraHosts: []string{"db:10.0.0.5"},
		CapAdd:     []string{"NET_ADMIN"},
	}
	src.Sysctls = map[string]string{"net.ipv4.ip_forward": "1"}
	src.Tmpfs = map[string]string{"/run": "rw,noexec"}
	src.CgroupParent = "/bombvault"
	src.Ulimits = []*container.Ulimit{{Name: "nofile", Soft: 1024, Hard: 2048}}

	m := mapHostConfig(src)
	if m.PidMode != "host" || m.IpcMode != "host" || m.UsernsMode != "host" {
		t.Fatalf("namespace modes not captured: %+v", m)
	}
	if len(m.GroupAdd) != 2 || len(m.ExtraHosts) != 1 || m.Sysctls["net.ipv4.ip_forward"] != "1" ||
		m.Tmpfs["/run"] != "rw,noexec" || m.CgroupParent != "/bombvault" || len(m.Ulimits) != 1 {
		t.Fatalf("isolation/resource fields not captured: %+v", m)
	}

	_, hc := createConfig(t, model.Inspect{HostConfig: m})
	if string(hc.PidMode) != "host" || string(hc.IpcMode) != "host" || string(hc.UsernsMode) != "host" {
		t.Fatalf("namespace modes not reproduced on recreate: %+v", hc)
	}
	if len(hc.GroupAdd) != 2 || len(hc.ExtraHosts) != 1 || hc.Sysctls["net.ipv4.ip_forward"] != "1" ||
		hc.Tmpfs["/run"] != "rw,noexec" || hc.CgroupParent != "/bombvault" {
		t.Fatalf("isolation/resource fields not reproduced: %+v", hc)
	}
	if len(hc.Ulimits) != 1 || hc.Ulimits[0].Name != "nofile" || hc.Ulimits[0].Hard != 2048 {
		t.Fatalf("ulimit not reproduced: %+v", hc.Ulimits)
	}
}

// TestNetworkingConfigPreservesMACWithoutStaticIP pins the fix: a container with a
// pinned MAC but no static IPv4 (DHCP) must still have its MAC reproduced on
// recreate (previously the whole endpoint config was dropped when IPv4 was empty).
func TestNetworkingConfigPreservesMACWithoutStaticIP(t *testing.T) {
	in := model.Inspect{Network: model.NetworkEndpoint{
		Name:       "br0.20",
		MACAddress: "02:42:ac:11:00:02",
		Aliases:    []string{"plex"},
	}}
	cfg, err := buildNetworkingConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	if cfg == nil {
		t.Fatal("networking config dropped despite a pinned MAC")
	}
	ep := cfg.EndpointsConfig["br0.20"]
	if ep == nil || ep.MacAddress.String() != "02:42:ac:11:00:02" {
		t.Fatalf("MAC not preserved: %+v", ep)
	}
}

// TestNetworkingConfigNilWhenNothingToPreserve keeps the default-network case a
// no-op: no static IP and no MAC => let Docker attach normally.
func TestNetworkingConfigNilWhenNothingToPreserve(t *testing.T) {
	if cfg, err := buildNetworkingConfig(model.Inspect{Network: model.NetworkEndpoint{Name: "bridge"}}); cfg != nil || err != nil {
		t.Fatal("expected nil networking config when there is no static IP or MAC")
	}
}

func TestContainerSummaryMappingCarriesMountsAndLabels(t *testing.T) {
	t.Run("running container with bind mount and named volume", func(t *testing.T) {
		summary := container.Summary{
			ID:      "abc123def456",
			Names:   []string{"/myapp"},
			Image:   "ubuntu:22.04",
			ImageID: "sha256:deadbeefcafe1234",
			State:   "running",
			Status:  "Up 2 hours",
			Created: 1609459200,
			Labels: map[string]string{
				"com.docker.compose.project": "myproject",
				"version":                    "1.0",
			},
			Mounts: []container.MountPoint{
				{
					Type:        mount.TypeBind,
					Source:      "/host/appdata",
					Destination: "/app/data",
				},
				{
					Type:        mount.TypeVolume,
					Name:        "myapp_cache",
					Source:      "/var/lib/docker/volumes/myapp_cache/_data",
					Destination: "/app/cache",
				},
			},
			NetworkSettings: &container.NetworkSettingsSummary{
				Networks: map[string]*network.EndpointSettings{
					"bridge": {IPAddress: netip.MustParseAddr("172.17.0.2")},
				},
			},
		}

		info := mapContainerSummary(summary)

		if info.ID != "abc123def456" {
			t.Errorf("ID = %q, want abc123def456", info.ID)
		}
		if info.Name != "myapp" {
			t.Errorf("Name = %q, want myapp", info.Name)
		}
		if info.Image != "ubuntu:22.04" {
			t.Errorf("Image = %q, want ubuntu:22.04", info.Image)
		}
		if info.ImageID != "sha256:deadbeefcafe1234" {
			t.Errorf("ImageID = %q, want sha256:deadbeefcafe1234", info.ImageID)
		}
		if info.Created != 1609459200 {
			t.Errorf("Created = %d, want 1609459200", info.Created)
		}
		if info.State != "running" {
			t.Errorf("State = %q, want running", info.State)
		}
		if info.IP != "172.17.0.2" {
			t.Errorf("IP = %q, want 172.17.0.2", info.IP)
		}
		if info.Stack != "myproject" {
			t.Errorf("Stack = %q, want myproject", info.Stack)
		}
		if info.Labels["version"] != "1.0" {
			t.Errorf("Labels[version] = %q, want 1.0", info.Labels["version"])
		}
		if info.Labels["com.docker.compose.project"] != "myproject" {
			t.Errorf("Labels[com.docker.compose.project] = %q, want myproject", info.Labels["com.docker.compose.project"])
		}
		if len(info.Mounts) != 1 {
			t.Fatalf("len(Mounts) = %d, want 1 (bind mount only, not named volume)", len(info.Mounts))
		}
		if info.Mounts[0].Source != "/host/appdata" {
			t.Errorf("Mounts[0].Source = %q, want /host/appdata", info.Mounts[0].Source)
		}
		if info.Mounts[0].Destination != "/app/data" {
			t.Errorf("Mounts[0].Destination = %q, want /app/data", info.Mounts[0].Destination)
		}
	})

	t.Run("stopped container carries all facts", func(t *testing.T) {
		summary := container.Summary{
			ID:      "stoppedabc123",
			Names:   []string{"/oldname"},
			Image:   "nginx:latest",
			ImageID: "sha256:stoppedimg99",
			State:   "exited",
			Status:  "Exited (0) 1 day ago",
			Created: 1609372800,
			Labels: map[string]string{
				"env": "test",
			},
			Mounts: []container.MountPoint{
				{
					Type:        mount.TypeBind,
					Source:      "/host/config",
					Destination: "/etc/nginx/conf.d",
				},
			},
			NetworkSettings: &container.NetworkSettingsSummary{
				Networks: map[string]*network.EndpointSettings{},
			},
		}

		info := mapContainerSummary(summary)

		if info.ID != "stoppedabc123" {
			t.Errorf("ID = %q, want stoppedabc123", info.ID)
		}
		if info.ImageID != "sha256:stoppedimg99" {
			t.Errorf("ImageID = %q, want sha256:stoppedimg99", info.ImageID)
		}
		if info.Created != 1609372800 {
			t.Errorf("Created = %d, want 1609372800", info.Created)
		}
		if info.State != "exited" {
			t.Errorf("State = %q, want exited", info.State)
		}
		if info.Labels["env"] != "test" {
			t.Errorf("Labels[env] = %q, want test", info.Labels["env"])
		}
		if info.IP != "" {
			t.Errorf("IP = %q, want empty for stopped container", info.IP)
		}
		if len(info.Mounts) != 1 {
			t.Fatalf("len(Mounts) = %d, want 1", len(info.Mounts))
		}
	})
}

func TestRecreateKeepsTheContainersOwnHealthcheck(t *testing.T) {
	resp := container.InspectResponse{
		ID: "abc", Name: "/db",
		Config: &container.Config{
			Image:       "postgres:16",
			Healthcheck: &container.HealthConfig{Test: []string{"CMD-SHELL", "pg_isready"}, Retries: 5},
		},
	}
	in := mapInspect(resp)
	cfg, _ := createConfig(t, in)
	if cfg.Healthcheck == nil || cfg.Healthcheck.Test[1] != "pg_isready" || cfg.Healthcheck.Retries != 5 {
		t.Fatalf("healthcheck = %+v", cfg.Healthcheck)
	}

	resp.Config.Healthcheck = nil
	if cfg, _ := createConfig(t, mapInspect(resp)); cfg.Healthcheck != nil {
		t.Fatal("without a healthcheck of its own, the image's applies")
	}
}

func TestInspectKeepsTheVolumeName(t *testing.T) {
	resp := container.InspectResponse{
		ID: "abc", Name: "/jellyfin",
		Mounts: []container.MountPoint{
			{Type: mount.TypeVolume, Name: "jellyfin_cache", Source: "/var/lib/docker/volumes/jellyfin_cache/_data", Destination: "/cache"},
			{Type: mount.TypeBind, Source: "/mnt/user/appdata/jellyfin", Destination: "/config"},
		},
	}
	got := mapInspect(resp).Mounts
	want := []model.Mount{
		{Type: "volume", Name: "jellyfin_cache", Source: "/var/lib/docker/volumes/jellyfin_cache/_data", Destination: "/cache"},
		{Type: "bind", Source: "/mnt/user/appdata/jellyfin", Destination: "/config"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("mounts = %+v, want %+v", got, want)
	}
}

// createConfig is buildCreateConfig for a recipe that must build.
func createConfig(t *testing.T, in model.Inspect) (*container.Config, *container.HostConfig) {
	t.Helper()
	cfg, hc, err := buildCreateConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	return cfg, hc
}

// restoredHostConfig takes inspect data the way a backup stores it and a
// restore reads it back: through the definition's JSON.
func restoredHostConfig(t *testing.T, resp container.InspectResponse) *container.HostConfig {
	t.Helper()
	raw, err := json.Marshal(mapInspect(resp))
	if err != nil {
		t.Fatal(err)
	}
	var in model.Inspect
	if err := json.Unmarshal(raw, &in); err != nil {
		t.Fatal(err)
	}
	_, hc := createConfig(t, in)
	return hc
}

func TestRestoreKeepsResourceLimitsAndLogDriver(t *testing.T) {
	swappiness, pids, noOOMKill, withInit := int64(10), int64(200), true, true
	src := &container.HostConfig{
		LogConfig:   container.LogConfig{Type: "none"},
		ShmSize:     128 << 20,
		OomScoreAdj: 300,
		Init:        &withInit,
	}
	src.Memory = 16 << 20
	src.MemoryReservation = 8 << 20
	src.MemorySwap = 32 << 20
	src.MemorySwappiness = &swappiness
	src.NanoCPUs = 50_000_000
	src.CPUShares = 512
	src.CpusetCpus = "0-1"
	src.CpusetMems = "0"
	src.PidsLimit = &pids
	src.OomKillDisable = &noOOMKill
	hc := restoredHostConfig(t, container.InspectResponse{
		Name: "/tiny", HostConfig: src,
		Config: &container.Config{Image: "alpine"},
	})

	if hc.Memory != 16<<20 || hc.MemoryReservation != 8<<20 || hc.MemorySwap != 32<<20 {
		t.Fatalf("memory limits = %d/%d/%d", hc.Memory, hc.MemoryReservation, hc.MemorySwap)
	}
	if hc.MemorySwappiness == nil || *hc.MemorySwappiness != 10 {
		t.Fatalf("swappiness = %v", hc.MemorySwappiness)
	}
	if hc.NanoCPUs != 50_000_000 || hc.CPUShares != 512 || hc.CpusetCpus != "0-1" || hc.CpusetMems != "0" {
		t.Fatalf("cpu limits = %+v", hc.Resources)
	}
	if hc.PidsLimit == nil || *hc.PidsLimit != 200 {
		t.Fatalf("pids limit = %v", hc.PidsLimit)
	}
	if hc.OomKillDisable == nil || !*hc.OomKillDisable || hc.OomScoreAdj != 300 {
		t.Fatalf("oom settings = %v/%d", hc.OomKillDisable, hc.OomScoreAdj)
	}
	if hc.LogConfig.Type != "none" {
		t.Fatalf("log driver = %q", hc.LogConfig.Type)
	}
	if hc.ShmSize != 128<<20 || hc.Init == nil || !*hc.Init {
		t.Fatalf("shm size = %d, init = %v", hc.ShmSize, hc.Init)
	}
}

func TestRestoreKeepsDNSNamespacesLinksAndIOLimits(t *testing.T) {
	src := &container.HostConfig{
		DNS:          []netip.Addr{netip.MustParseAddr("192.168.20.2")},
		DNSSearch:    []string{"lan"},
		DNSOptions:   []string{"ndots:1"},
		UTSMode:      "host",
		CgroupnsMode: "private",
		Links:        []string{"/db:/app/db"},
		StorageOpt:   map[string]string{"size": "20G"},
	}
	src.BlkioWeight = 300
	src.BlkioWeightDevice = []*blkiodev.WeightDevice{{Path: "/dev/sda", Weight: 200}}
	src.BlkioDeviceReadBps = []*blkiodev.ThrottleDevice{{Path: "/dev/sda", Rate: 1 << 20}}
	src.BlkioDeviceWriteBps = []*blkiodev.ThrottleDevice{{Path: "/dev/sda", Rate: 2 << 20}}
	src.BlkioDeviceReadIOps = []*blkiodev.ThrottleDevice{{Path: "/dev/sda", Rate: 100}}
	src.BlkioDeviceWriteIOps = []*blkiodev.ThrottleDevice{{Path: "/dev/sda", Rate: 50}}
	hc := restoredHostConfig(t, container.InspectResponse{
		Name: "/app", HostConfig: src,
		Config: &container.Config{Image: "alpine"},
	})

	if !slices.Equal(hc.DNS, src.DNS) || !slices.Equal(hc.DNSSearch, src.DNSSearch) || !slices.Equal(hc.DNSOptions, src.DNSOptions) {
		t.Fatalf("dns = %v %v %v", hc.DNS, hc.DNSSearch, hc.DNSOptions)
	}
	if hc.UTSMode != "host" || hc.CgroupnsMode != "private" {
		t.Fatalf("uts = %q, cgroupns = %q", hc.UTSMode, hc.CgroupnsMode)
	}
	if !slices.Equal(hc.Links, src.Links) || hc.StorageOpt["size"] != "20G" {
		t.Fatalf("links = %v, storage = %v", hc.Links, hc.StorageOpt)
	}
	if hc.BlkioWeight != 300 || len(hc.BlkioWeightDevice) != 1 || hc.BlkioWeightDevice[0].Weight != 200 {
		t.Fatalf("blkio weight = %d %+v", hc.BlkioWeight, hc.BlkioWeightDevice)
	}
	throttles := [][]*blkiodev.ThrottleDevice{hc.BlkioDeviceReadBps, hc.BlkioDeviceWriteBps, hc.BlkioDeviceReadIOps, hc.BlkioDeviceWriteIOps}
	for i, want := range []uint64{1 << 20, 2 << 20, 100, 50} {
		if len(throttles[i]) != 1 || throttles[i][0].Path != "/dev/sda" || throttles[i][0].Rate != want {
			t.Fatalf("throttle %d = %+v, want %d", i, throttles[i], want)
		}
	}
}

func TestRestoreKeepsLogOptions(t *testing.T) {
	src := &container.HostConfig{LogConfig: container.LogConfig{Type: "json-file", Config: map[string]string{"max-size": "50m", "max-file": "1"}}}
	hc := restoredHostConfig(t, container.InspectResponse{
		Name: "/app", HostConfig: src,
		Config: &container.Config{Image: "alpine"},
	})
	if hc.LogConfig.Type != "json-file" || hc.LogConfig.Config["max-size"] != "50m" || hc.LogConfig.Config["max-file"] != "1" {
		t.Fatalf("log config = %+v", hc.LogConfig)
	}
}

// docker run --mount and compose's long volume syntax leave Binds empty and
// put the mounts in HostConfig.Mounts; the restored container gets them back.
func TestRestoreKeepsMountsMadeWithMount(t *testing.T) {
	src := &container.HostConfig{
		Binds: []string{"/mnt/user/appdata/app/logs:/logs"},
		Mounts: []mount.Mount{
			{Type: mount.TypeBind, Source: "/mnt/user/appdata/app", Target: "/config"},
			{Type: mount.TypeBind, Source: "/mnt/user/media", Target: "/media", ReadOnly: true, BindOptions: &mount.BindOptions{Propagation: mount.PropagationRSlave}},
			{Type: mount.TypeVolume, Source: "app-cache", Target: "/cache", VolumeOptions: &mount.VolumeOptions{NoCopy: true}},
			{Type: mount.TypeVolume, Target: "/scratch"},
			{Type: mount.TypeTmpfs, Target: "/tmp", TmpfsOptions: &mount.TmpfsOptions{SizeBytes: 65536, Mode: 0o1777}},
		},
	}
	hc := restoredHostConfig(t, container.InspectResponse{
		Name: "/app", HostConfig: src,
		Config: &container.Config{Image: "alpine"},
	})
	if !slices.Equal(hc.Binds, []string{"/mnt/user/appdata/app/logs:/logs"}) {
		t.Fatalf("binds = %q, want the -v bind alone", hc.Binds)
	}
	if len(hc.Mounts) != len(src.Mounts) {
		t.Fatalf("mounts = %+v, want every --mount entry back", hc.Mounts)
	}
	for i, m := range hc.Mounts {
		if m.Type != src.Mounts[i].Type || m.Source != src.Mounts[i].Source || m.Target != src.Mounts[i].Target || m.ReadOnly != src.Mounts[i].ReadOnly {
			t.Errorf("mount %d = %+v, want %+v", i, m, src.Mounts[i])
		}
	}
	if o := hc.Mounts[1].BindOptions; o == nil || o.Propagation != mount.PropagationRSlave {
		t.Errorf("media bind options = %+v", o)
	}
	if o := hc.Mounts[2].VolumeOptions; o == nil || !o.NoCopy {
		t.Errorf("cache volume options = %+v", o)
	}
	if o := hc.Mounts[4].TmpfsOptions; o == nil || o.SizeBytes != 65536 || o.Mode != 0o1777 {
		t.Errorf("tmpfs options = %+v", o)
	}
}

// A Nextcloud cron sidecar runs its own entrypoint without a command, and a
// compose stack hands volumes with options in the long form. Both, and the
// container's hostname, stop and terminal settings, come back on a recreate.
func TestRecreateKeepsEntrypointHostnameStopSettingsAndLongFormVolumes(t *testing.T) {
	stopAfter := 120
	src := &container.HostConfig{Mounts: []mount.Mount{
		{Type: mount.TypeBind, Source: "/mnt/user/appdata/nc", Target: "/var/www/html", BindOptions: &mount.BindOptions{Propagation: mount.PropagationRSlave}},
		{Type: mount.TypeVolume, Source: "nc_db", Target: "/var/lib/mysql", ReadOnly: true, VolumeOptions: &mount.VolumeOptions{NoCopy: true, Subpath: "data", DriverConfig: &mount.Driver{Name: "local", Options: map[string]string{"o": "bind"}}}},
		{Type: mount.TypeTmpfs, Target: "/tmp", TmpfsOptions: &mount.TmpfsOptions{SizeBytes: 64 << 20, Mode: 0o1777}},
	}}
	resp := container.InspectResponse{
		ID: strings.Repeat("c", 64), Name: "/nextcloud-cron", HostConfig: src,
		Config: &container.Config{
			Image: "nextcloud:29", Entrypoint: []string{"/cron.sh"}, Hostname: "cloud", Domainname: "lan",
			WorkingDir: "/var/www/html", StopSignal: "SIGINT", StopTimeout: &stopAfter, Tty: true, OpenStdin: true,
		},
	}
	raw, err := json.Marshal(mapInspect(resp))
	if err != nil {
		t.Fatal(err)
	}
	var in model.Inspect
	if err := json.Unmarshal(raw, &in); err != nil {
		t.Fatal(err)
	}
	cfg, hc := createConfig(t, in)

	if !slices.Equal(cfg.Entrypoint, []string{"/cron.sh"}) || cfg.Cmd != nil {
		t.Fatalf("entrypoint = %v, cmd = %v", cfg.Entrypoint, cfg.Cmd)
	}
	if cfg.Hostname != "cloud" || cfg.Domainname != "lan" || cfg.WorkingDir != "/var/www/html" {
		t.Fatalf("hostname, domain and workdir = %q %q %q", cfg.Hostname, cfg.Domainname, cfg.WorkingDir)
	}
	if cfg.StopSignal != "SIGINT" || cfg.StopTimeout == nil || *cfg.StopTimeout != 120 || !cfg.Tty || !cfg.OpenStdin {
		t.Fatalf("stop and terminal settings = %q %v %v %v", cfg.StopSignal, cfg.StopTimeout, cfg.Tty, cfg.OpenStdin)
	}
	if len(hc.Mounts) != 3 {
		t.Fatalf("mounts = %+v", hc.Mounts)
	}
	bind, vol, tmp := hc.Mounts[0], hc.Mounts[1], hc.Mounts[2]
	if bind.Source != "/mnt/user/appdata/nc" || bind.BindOptions == nil || bind.BindOptions.Propagation != mount.PropagationRSlave {
		t.Fatalf("bind = %+v", bind)
	}
	if vol.Source != "nc_db" || !vol.ReadOnly || vol.VolumeOptions == nil || !vol.VolumeOptions.NoCopy || vol.VolumeOptions.Subpath != "data" ||
		vol.VolumeOptions.DriverConfig == nil || vol.VolumeOptions.DriverConfig.Options["o"] != "bind" {
		t.Fatalf("volume = %+v %+v", vol, vol.VolumeOptions)
	}
	if tmp.Type != mount.TypeTmpfs || tmp.TmpfsOptions == nil || tmp.TmpfsOptions.SizeBytes != 64<<20 || tmp.TmpfsOptions.Mode != 0o1777 {
		t.Fatalf("tmpfs = %+v", tmp)
	}
}

// Docker fills in a hostname the container never asked for, and refuses one
// next to a shared network or UTS namespace.
func TestRecreateLeavesOutTheHostnameDockerChose(t *testing.T) {
	id := strings.Repeat("d", 64)
	cases := map[string]container.InspectResponse{
		"short ID": {
			ID: id, HostConfig: &container.HostConfig{NetworkMode: "bridge"},
			Config: &container.Config{Hostname: id[:12]},
		},
		"host network": {
			ID: id, HostConfig: &container.HostConfig{NetworkMode: "host"},
			Config: &container.Config{Hostname: "Tower"},
		},
		"shared network": {
			ID: id, HostConfig: &container.HostConfig{NetworkMode: "container:gluetun"},
			Config: &container.Config{Hostname: "gluetun", Domainname: "vpn"},
		},
	}
	for name, resp := range cases {
		if cfg, _ := createConfig(t, mapInspect(resp)); cfg.Hostname != "" || cfg.Domainname != "" {
			t.Errorf("%s: hostname = %q, domain = %q, want Docker to choose", name, cfg.Hostname, cfg.Domainname)
		}
	}
}

func TestRecreateLeavesTheImagesOwnDefaultsToTheImage(t *testing.T) {
	img := imageDefaults{Entrypoint: []string{"/init"}, Cmd: []string{"serve"}, WorkingDir: "/app", StopSignal: "SIGQUIT"}

	cfg := model.Config{Entrypoint: []string{"/init"}, Cmd: []string{"serve"}, WorkingDir: "/app", StopSignal: "SIGQUIT"}
	withoutImageDefaults(&cfg, img)
	if cfg.Entrypoint != nil || cfg.WorkingDir != "" || cfg.StopSignal != "" {
		t.Fatalf("the image's own values must be left to a newer image: %+v", cfg)
	}

	cfg = model.Config{Entrypoint: []string{"/init"}, WorkingDir: "/data", StopSignal: "SIGTERM"}
	withoutImageDefaults(&cfg, img)
	if !slices.Equal(cfg.Entrypoint, []string{"/init"}) || cfg.WorkingDir != "/data" || cfg.StopSignal != "SIGTERM" {
		t.Fatalf("the container's own values must stay, and an entrypoint that cleared the command too: %+v", cfg)
	}
}

func TestStopGraceTakesOnlyALongerLimitedOwnTimeout(t *testing.T) {
	longer, shorter, unlimited := 300, 5, -1
	for _, c := range []struct {
		own  *int
		want int
	}{{nil, 30}, {&longer, 300}, {&shorter, 30}, {&unlimited, 30}} {
		if got := stopGrace(30, c.own); got != c.want {
			t.Errorf("stopGrace(30, %v) = %d, want %d", c.own, got, c.want)
		}
	}
}

// A definition stored before limits were recorded must restore with Docker's
// defaults, not with a zero limit or an empty log driver.
func TestRestoreFromAnOlderDefinitionLeavesLimitsUnset(t *testing.T) {
	var in model.Inspect
	old := `{"Name":"/plex","Config":{"Image":"plexinc/pms-docker"},"HostConfig":{"Binds":["/mnt/user/appdata/plex:/config"],"RestartPolicy":{"Name":"unless-stopped"},"NetworkMode":"bridge"}}`
	if err := json.Unmarshal([]byte(old), &in); err != nil {
		t.Fatal(err)
	}
	_, hc := createConfig(t, in)
	if hc.Memory != 0 || hc.MemorySwap != 0 || hc.NanoCPUs != 0 || hc.CPUShares != 0 || hc.ShmSize != 0 {
		t.Fatalf("limits = %+v, want none", hc.Resources)
	}
	if hc.PidsLimit != nil || hc.MemorySwappiness != nil || hc.OomKillDisable != nil || hc.Init != nil {
		t.Fatalf("optional settings must stay unset: %+v", hc)
	}
	if hc.LogConfig.Type != "" || hc.LogConfig.Config != nil {
		t.Fatalf("log config = %+v, want the daemon's default", hc.LogConfig)
	}
	if hc.DNS != nil || hc.Links != nil || hc.StorageOpt != nil || hc.UTSMode != "" || hc.CgroupnsMode != "" || hc.BlkioWeight != 0 {
		t.Fatalf("dns, links, namespaces and io limits must stay unset: %+v", hc)
	}
}

func TestRecreateKeepsVolumesFrom(t *testing.T) {
	in := mapInspect(container.InspectResponse{
		HostConfig: &container.HostConfig{VolumesFrom: []string{"vfsrc", "other:ro"}},
	})
	_, hc := createConfig(t, in)
	if !slices.Equal(hc.VolumesFrom, []string{"vfsrc", "other:ro"}) {
		t.Fatalf("VolumesFrom = %v", hc.VolumesFrom)
	}
}

func TestFromNewImageLeavesOutWhatTheOldImageGave(t *testing.T) {
	img := imageDefaults{
		Env:         []string{"PATH=/opt/v1/bin", "APP_VERSION=1", "TZ=UTC"},
		Labels:      map[string]string{"org.probe.version": "1", "maintainer": "a"},
		Cmd:         []string{"run"},
		User:        "app",
		Healthcheck: &model.Healthcheck{Test: []string{"CMD", "true"}},
	}
	cfg := model.Config{
		Env:         []string{"PATH=/opt/v1/bin", "APP_VERSION=1", "TZ=Europe/Vienna", "PUID=99"},
		Labels:      map[string]string{"org.probe.version": "1", "maintainer": "me", "net.unraid.docker.icon": "x"},
		Cmd:         []string{"run"},
		User:        "app",
		Healthcheck: &model.Healthcheck{Test: []string{"CMD", "true"}},
	}
	withoutInherited(&cfg, img)
	if !slices.Equal(cfg.Env, []string{"TZ=Europe/Vienna", "PUID=99"}) {
		t.Errorf("Env = %v, want only what differs from the image", cfg.Env)
	}
	if !maps.Equal(cfg.Labels, map[string]string{"maintainer": "me", "net.unraid.docker.icon": "x"}) {
		t.Errorf("Labels = %v, want only what differs from the image", cfg.Labels)
	}
	if cfg.Cmd != nil || cfg.User != "" || cfg.Healthcheck != nil {
		t.Errorf("command, user and healthcheck of the image must follow the new one: %+v", cfg)
	}
}

func TestFromNewImageKeepsWhatTheUserSet(t *testing.T) {
	img := imageDefaults{Cmd: []string{"run"}, User: "app", Healthcheck: &model.Healthcheck{Test: []string{"CMD", "true"}}}
	cfg := model.Config{
		Cmd: []string{"serve", "--port=1"}, User: "99:100",
		Healthcheck: &model.Healthcheck{Test: []string{"CMD", "curl", "x"}},
	}
	withoutInherited(&cfg, img)
	if !slices.Equal(cfg.Cmd, []string{"serve", "--port=1"}) || cfg.User != "99:100" || cfg.Healthcheck == nil {
		t.Fatalf("the container's own values must stay: %+v", cfg)
	}
}

// An entrypoint the container set makes Docker ignore the image's command, so
// a command given next to it stays even when it reads the same.
func TestFromNewImageKeepsTheCommandNextToAnOwnEntrypoint(t *testing.T) {
	cfg := model.Config{Entrypoint: []string{"/custom"}, Cmd: []string{"run"}}
	withoutInherited(&cfg, imageDefaults{Entrypoint: []string{"/init"}, Cmd: []string{"run"}})
	if !slices.Equal(cfg.Cmd, []string{"run"}) {
		t.Fatalf("Cmd = %v", cfg.Cmd)
	}
}

func TestContainerSummaryUsesTheOwnNameOverLinkAliases(t *testing.T) {
	info := mapContainerSummary(container.Summary{
		ID:              "abc123def456",
		Names:           []string{"/demo-app/db", "/demo-db"},
		NetworkSettings: &container.NetworkSettingsSummary{},
	})
	if info.Name != "demo-db" {
		t.Fatalf("name = %q, want demo-db", info.Name)
	}
}
