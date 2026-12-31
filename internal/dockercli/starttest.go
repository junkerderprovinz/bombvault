package dockercli

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"

	"github.com/junkerderprovinz/bombvault/internal/model"
)

// StartTestLabel marks every container and network a start test creates. The
// cleanup removes nothing that lacks it.
const StartTestLabel = "bombvault.starttest"

// StartTestPrefix starts the name of everything a start test creates.
const StartTestPrefix = "bombvault-test-"

// StartTestInstanceLabel names the BombVault instance that created a start
// test's container or network. Several instances can share one Docker host,
// and each clears only its own leftovers.
const StartTestInstanceLabel = "bombvault.starttest.instance"

// startTestOrphanAge is how old a running copy from a build that did not label
// its instance must be before it counts as left behind. A copy is created
// after its restore and lives for the health and port waits, well under this.
const startTestOrphanAge = time.Hour

// IsolatedSpec describes the copy a start test runs: From is the recipe a
// restore would create the container from, Binds are the bind mounts already
// pointed at the restored copy of its data.
type IsolatedSpec struct {
	Name string
	// Network is the test network to join, or empty for none at all.
	Network     string
	From        model.Inspect
	Binds       []string
	NanoCPUs    int64
	MemoryBytes int64
	PidsLimit   int64
	Labels      map[string]string
	// Aliases are the names the other copies in the network reach this one
	// by, such as the name the app has for its database.
	Aliases []string
	// Instance is the id of the BombVault instance running the test.
	Instance string
}

// IsolatedState is what a start test reads off its running copy.
type IsolatedState struct {
	Running   bool
	ExitCode  int
	OOMKilled bool
	// Health is empty without a healthcheck, else starting, healthy or
	// unhealthy.
	Health string
	// ExposedPorts are the ports the image and the recipe expose, such as
	// "8080/tcp".
	ExposedPorts []string
}

// ProberSpec is a short-lived container that runs one command inside a start
// test's network and reports its exit code.
type ProberSpec struct {
	Name       string
	Image      string
	Network    string
	Entrypoint []string
	Cmd        []string
	Timeout    time.Duration
	Instance   string
}

// StartTestHost is what a start test needs from Docker beyond the Docker
// interface. Everything it creates carries StartTestLabel and a name starting
// with StartTestPrefix, and it removes nothing else.
type StartTestHost interface {
	CreateTestNetwork(ctx context.Context, name, instance string) error
	RemoveTestNetwork(ctx context.Context, name string) error
	StartIsolated(ctx context.Context, spec IsolatedSpec) error
	IsolatedState(ctx context.Context, name string) (IsolatedState, error)
	RemoveTestContainer(ctx context.Context, name string) error
	RunProber(ctx context.Context, spec ProberSpec) (int, error)
	StartTestLeftovers(ctx context.Context, instance string) (containers, networks []string, err error)
}

var _ StartTestHost = (*Client)(nil)

// errNotStartTest refuses to remove something a start test did not create.
var errNotStartTest = errors.New("not created by a start test")

// CreateTestNetwork creates an internal bridge network: its containers reach
// each other and nothing else, and nothing outside reaches them.
func (c *Client) CreateTestNetwork(ctx context.Context, name, instance string) error {
	if !strings.HasPrefix(name, StartTestPrefix) {
		return fmt.Errorf("dockercli: test network %q: %w", name, errNotStartTest)
	}
	_, err := c.api.NetworkCreate(ctx, name, client.NetworkCreateOptions{
		Driver:   "bridge",
		Internal: true,
		Labels:   startTestLabels(instance),
	})
	if err != nil {
		return fmt.Errorf("dockercli: create test network: %w", err)
	}
	return nil
}

// RemoveTestNetwork removes a network a start test created. One that is gone
// already is fine.
func (c *Client) RemoveTestNetwork(ctx context.Context, name string) error {
	res, err := c.api.NetworkInspect(ctx, name, client.NetworkInspectOptions{})
	if err != nil {
		if isNotFoundErr(err) {
			return nil
		}
		return fmt.Errorf("dockercli: inspect test network: %w", err)
	}
	n := res.Network
	if n.Labels[StartTestLabel] != "1" || !strings.HasPrefix(n.Name, StartTestPrefix) {
		return fmt.Errorf("dockercli: network %q: %w", name, errNotStartTest)
	}
	if _, err := c.api.NetworkRemove(ctx, n.ID, client.NetworkRemoveOptions{}); err != nil && !isNotFoundErr(err) {
		return fmt.Errorf("dockercli: remove test network: %w", err)
	}
	return nil
}

// StartIsolated creates and starts the isolated copy. An image that is not on
// the host any more is pulled once.
func (c *Client) StartIsolated(ctx context.Context, spec IsolatedSpec) error {
	if !strings.HasPrefix(spec.Name, StartTestPrefix) || (spec.Network != "" && !strings.HasPrefix(spec.Network, StartTestPrefix)) {
		return fmt.Errorf("dockercli: isolated copy %q: %w", spec.Name, errNotStartTest)
	}
	cfg, hostCfg, err := isolatedConfig(spec)
	if err != nil {
		return fmt.Errorf("dockercli: create isolated copy: %w", err)
	}
	create := client.ContainerCreateOptions{Config: cfg, HostConfig: hostCfg, NetworkingConfig: isolatedNetworking(spec), Name: spec.Name}
	_, err = c.createContainer(ctx, create)
	if err != nil && isNotFoundErr(err) && cfg.Image != "" {
		if pErr := c.Pull(ctx, cfg.Image); pErr != nil {
			return fmt.Errorf("dockercli: the image %s is not on this host and could not be pulled: %w", cfg.Image, pErr)
		}
		_, err = c.createContainer(ctx, create)
	}
	if err != nil {
		return fmt.Errorf("dockercli: create isolated copy: %w", err)
	}
	if _, err := c.api.ContainerStart(ctx, spec.Name, client.ContainerStartOptions{}); err != nil {
		return fmt.Errorf("dockercli: start isolated copy: %w", err)
	}
	return nil
}

// isolatedConfig turns a restore recipe into the copy a start test may run.
// It builds on what a restore would create and then takes away every way out:
// no published ports, no other network, no host namespaces or devices, no
// restart, and fixed limits. The caller checks the recipe before, and this
// holds even if it did not.
func isolatedConfig(spec IsolatedSpec) (*container.Config, *container.HostConfig, error) {
	cfg, hostCfg, err := buildCreateConfig(spec.From)
	if err != nil {
		return nil, nil, err
	}

	// None of the original's labels: Compose would count the copy as a member
	// of the project, Unraid as a managed app, and a reverse proxy or an
	// updater would route to it or act on it.
	labels := maps.Clone(spec.Labels)
	if labels == nil {
		labels = map[string]string{}
	}
	maps.Copy(labels, startTestLabels(spec.Instance))
	cfg.Labels = labels

	if len(hostCfg.PortBindings) > 0 {
		cfg.ExposedPorts = network.PortSet{}
		for port := range hostCfg.PortBindings {
			cfg.ExposedPorts[port] = struct{}{}
		}
	}

	hostCfg.Binds = spec.Binds
	// The long-form volumes reach the original's files as well; spec.Binds
	// holds their copies. Only scratch space stays.
	hostCfg.Mounts = slices.DeleteFunc(hostCfg.Mounts, func(m mount.Mount) bool { return m.Type != mount.TypeTmpfs })
	hostCfg.VolumesFrom = nil
	hostCfg.PortBindings = nil
	hostCfg.PublishAllPorts = false
	hostCfg.NetworkMode = "none"
	if spec.Network != "" {
		hostCfg.NetworkMode = container.NetworkMode(spec.Network)
	}
	hostCfg.RestartPolicy = container.RestartPolicy{Name: container.RestartPolicyDisabled}
	hostCfg.Privileged = false
	hostCfg.Devices = nil
	// No GPU and the daemon's own runtime: the original may be using the GPU,
	// and a host without the driver would fail the test for that alone.
	hostCfg.DeviceRequests = nil
	hostCfg.Runtime = ""
	hostCfg.PidMode = ""
	hostCfg.IpcMode = ""
	hostCfg.UsernsMode = ""
	hostCfg.UTSMode = ""
	hostCfg.CgroupnsMode = ""
	// Added capabilities, unconfined profiles, sysctls and another cgroup
	// parent would give the copy what the original was granted on the host. A
	// copy that cannot start without them fails its test.
	hostCfg.CapAdd = nil
	hostCfg.SecurityOpt = restrictingSecurityOpts(spec.From.HostConfig.SecurityOpt)
	hostCfg.Sysctls = nil
	hostCfg.CgroupParent = ""
	hostCfg.NanoCPUs = spec.NanoCPUs
	hostCfg.Memory = spec.MemoryBytes
	hostCfg.MemorySwap = spec.MemoryBytes
	pids := spec.PidsLimit
	hostCfg.PidsLimit = &pids
	// The copy runs under these limits alone. Docker refuses a CFS quota next
	// to NanoCPUs and a reservation above the memory limit, and the OOM
	// settings would shield the copy at the host's expense.
	hostCfg.CPUPeriod = 0
	hostCfg.CPUQuota = 0
	hostCfg.MemoryReservation = 0
	hostCfg.OomKillDisable = nil
	hostCfg.OomScoreAdj = 0
	hostCfg.BlkioWeight = 0
	hostCfg.BlkioWeightDevice = nil
	hostCfg.BlkioDeviceReadBps = nil
	hostCfg.BlkioDeviceWriteBps = nil
	hostCfg.BlkioDeviceReadIOps = nil
	hostCfg.BlkioDeviceWriteIOps = nil
	// A link names the original container, while the copies find each other
	// by their aliases. A storage option is the driver's to refuse and says
	// nothing about whether the app starts.
	hostCfg.Links = nil
	hostCfg.StorageOpt = nil
	// The original's log driver would ship the copy's output to wherever the
	// original's goes.
	hostCfg.LogConfig = container.LogConfig{}
	return cfg, hostCfg, nil
}

// isolatedNetworking attaches the copy to the test network under its aliases,
// or is nil when it has none.
func isolatedNetworking(spec IsolatedSpec) *network.NetworkingConfig {
	if len(spec.Aliases) == 0 {
		return nil
	}
	return &network.NetworkingConfig{
		EndpointsConfig: map[string]*network.EndpointSettings{spec.Network: {Aliases: spec.Aliases}},
	}
}

// restrictingSecurityOpts keeps only no-new-privileges, the one security
// option that takes something away.
func restrictingSecurityOpts(opts []string) []string {
	var out []string
	for _, o := range opts {
		if strings.HasPrefix(o, "no-new-privileges") {
			out = append(out, o)
		}
	}
	return out
}

// GrantedPrivileges names what a recipe adds to a container beyond Docker's
// defaults, which a start test's copy runs without.
func GrantedPrivileges(in model.Inspect) []string {
	hc := in.HostConfig
	var out []string
	if len(hc.CapAdd) > 0 {
		out = append(out, "capabilities "+strings.Join(hc.CapAdd, ", "))
	}
	for _, o := range hc.SecurityOpt {
		if !strings.HasPrefix(o, "no-new-privileges") {
			out = append(out, "security option "+o)
		}
	}
	if len(hc.Sysctls) > 0 {
		keys := slices.Sorted(maps.Keys(hc.Sysctls))
		out = append(out, "sysctls "+strings.Join(keys, ", "))
	}
	if hc.CgroupParent != "" {
		out = append(out, "cgroup parent "+hc.CgroupParent)
	}
	if hc.Runtime != "" && hc.Runtime != "runc" {
		out = append(out, "runtime "+hc.Runtime)
	}
	if len(hc.DeviceRequests) > 0 {
		out = append(out, "GPU")
	}
	return out
}

// IsolatedState reads the state of a start test's copy.
func (c *Client) IsolatedState(ctx context.Context, name string) (IsolatedState, error) {
	resp, err := c.inspect(ctx, name)
	if err != nil {
		return IsolatedState{}, fmt.Errorf("dockercli: inspect isolated copy: %w", err)
	}
	var st IsolatedState
	if resp.State != nil {
		st.Running = resp.State.Running
		st.ExitCode = resp.State.ExitCode
		st.OOMKilled = resp.State.OOMKilled
		if resp.State.Health != nil {
			st.Health = string(resp.State.Health.Status)
		}
	}
	if resp.Config != nil {
		for port := range resp.Config.ExposedPorts {
			st.ExposedPorts = append(st.ExposedPorts, port.String())
		}
	}
	return st, nil
}

// RemoveTestContainer removes a container a start test created, with its
// anonymous volumes. One that is gone already is fine.
func (c *Client) RemoveTestContainer(ctx context.Context, name string) error {
	resp, err := c.inspect(ctx, name)
	if err != nil {
		if isNoSuchContainer(err) {
			return nil
		}
		return fmt.Errorf("dockercli: inspect test container: %w", err)
	}
	if resp.Config == nil || resp.Config.Labels[StartTestLabel] != "1" || !strings.HasPrefix(normalizeName(resp.Name), StartTestPrefix) {
		return fmt.Errorf("dockercli: container %q: %w", name, errNotStartTest)
	}
	_, err = c.api.ContainerRemove(ctx, resp.ID, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
	if err != nil && !isNoSuchContainer(err) {
		return fmt.Errorf("dockercli: remove test container: %w", err)
	}
	return nil
}

// RunProber runs one command in a small container on the test network and
// returns its exit code. The container is removed whatever happens.
func (c *Client) RunProber(ctx context.Context, spec ProberSpec) (int, error) {
	if !strings.HasPrefix(spec.Name, StartTestPrefix) || !strings.HasPrefix(spec.Network, StartTestPrefix) {
		return -1, fmt.Errorf("dockercli: prober %q: %w", spec.Name, errNotStartTest)
	}
	pids := int64(64)
	hostCfg := &container.HostConfig{
		NetworkMode:   container.NetworkMode(spec.Network),
		RestartPolicy: container.RestartPolicy{Name: container.RestartPolicyDisabled},
	}
	hostCfg.NanoCPUs = 250_000_000
	hostCfg.Memory = 64 << 20
	hostCfg.MemorySwap = 64 << 20
	hostCfg.PidsLimit = &pids
	cfg := &container.Config{
		Image:      spec.Image,
		Entrypoint: spec.Entrypoint,
		Cmd:        spec.Cmd,
		Labels:     startTestLabels(spec.Instance),
	}
	if _, err := c.createContainer(ctx, client.ContainerCreateOptions{Config: cfg, HostConfig: hostCfg, Name: spec.Name}); err != nil {
		return -1, fmt.Errorf("dockercli: create prober: %w", err)
	}
	defer func() {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		_ = c.RemoveTestContainer(rctx, spec.Name)
	}()
	wctx, cancel := context.WithTimeout(ctx, spec.Timeout)
	defer cancel()
	wait := c.api.ContainerWait(wctx, spec.Name, client.ContainerWaitOptions{Condition: container.WaitConditionNextExit})
	if _, err := c.api.ContainerStart(ctx, spec.Name, client.ContainerStartOptions{}); err != nil {
		return -1, fmt.Errorf("dockercli: start prober: %w", err)
	}
	select {
	case res := <-wait.Result:
		return int(res.StatusCode), nil
	case err := <-wait.Error:
		return -1, fmt.Errorf("dockercli: wait for prober: %w", err)
	}
}

// startTestLabels marks what a start test creates, and for whom.
func startTestLabels(instance string) map[string]string {
	labels := map[string]string{StartTestLabel: "1"}
	if instance != "" {
		labels[StartTestInstanceLabel] = instance
	}
	return labels
}

// StartTestLeftovers lists the containers and networks earlier start tests of
// this instance left behind, and those of builds that did not label their
// instance once nobody can be using them any more.
func (c *Client) StartTestLeftovers(ctx context.Context, instance string) ([]string, []string, error) {
	f := client.Filters{}.Add("label", StartTestLabel+"=1")
	cs, err := c.api.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: f})
	if err != nil {
		return nil, nil, fmt.Errorf("dockercli: list test containers: %w", err)
	}
	var containers []testContainer
	for _, s := range cs.Items {
		if len(s.Names) == 0 {
			continue
		}
		containers = append(containers, testContainer{
			name: normalizeName(s.Names[0]), labels: s.Labels, running: s.State == "running", created: time.Unix(s.Created, 0),
		})
	}
	ns, err := c.api.NetworkList(ctx, client.NetworkListOptions{Filters: f})
	if err != nil {
		cNames, _ := pickStartTestLeftovers(containers, nil, instance, time.Now())
		return cNames, nil, fmt.Errorf("dockercli: list test networks: %w", err)
	}
	var networks []testNetwork
	for _, n := range ns.Items {
		tn := testNetwork{name: n.Name, labels: n.Labels}
		if n.Labels[StartTestInstanceLabel] == "" {
			// The listing leaves out who is attached, and an unlabelled network
			// stays while anything is.
			full, iErr := c.api.NetworkInspect(ctx, n.ID, client.NetworkInspectOptions{})
			if iErr != nil {
				continue
			}
			tn.attached = len(full.Network.Containers)
		}
		networks = append(networks, tn)
	}
	cNames, nNames := pickStartTestLeftovers(containers, networks, instance, time.Now())
	return cNames, nNames, nil
}

type testContainer struct {
	name    string
	labels  map[string]string
	running bool
	created time.Time
}

type testNetwork struct {
	name     string
	labels   map[string]string
	attached int
}

// pickStartTestLeftovers chooses what a cleanup of instance may remove: what
// carries its id, and what carries none once it cannot belong to a test in
// progress, a copy that stopped or outlived any test and a network nothing is
// attached to. Anything labelled for another instance stays.
func pickStartTestLeftovers(cs []testContainer, ns []testNetwork, instance string, now time.Time) ([]string, []string) {
	var containers, networks []string
	for _, c := range cs {
		if !strings.HasPrefix(c.name, StartTestPrefix) || c.labels[StartTestLabel] != "1" {
			continue
		}
		owner := c.labels[StartTestInstanceLabel]
		if (owner != "" && owner == instance) || (owner == "" && (!c.running || now.Sub(c.created) > startTestOrphanAge)) {
			containers = append(containers, c.name)
		}
	}
	for _, n := range ns {
		if !strings.HasPrefix(n.name, StartTestPrefix) || n.labels[StartTestLabel] != "1" {
			continue
		}
		owner := n.labels[StartTestInstanceLabel]
		if (owner != "" && owner == instance) || (owner == "" && n.attached == 0) {
			networks = append(networks, n.name)
		}
	}
	return containers, networks
}

// isNotFoundErr reports the daemon's "no such" answer for any kind of object.
func isNotFoundErr(err error) bool { return cerrdefs.IsNotFound(err) }
