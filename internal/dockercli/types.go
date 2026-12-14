package dockercli

import (
	"context"
	"io"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/model"
)

// MountPoint is a bind mount on a container.
type MountPoint struct {
	Source      string
	Destination string
}

// ContainerInfo is a summary of a container as returned by List.
type ContainerInfo struct {
	ID     string
	Name   string // normalized (no leading slash)
	Image  string
	State  string
	Status string
	// IP is the first non-empty IP address found in the container's network
	// settings. Empty when the container has no network (e.g. host networking
	// configured without an explicit IP, or a stopped container whose network
	// state is not stored in the list summary).
	IP string
	// Stack is the compose project (com.docker.compose.project label), "" if none.
	Stack string
	// ImageID is the local image ID (sha256:...).
	ImageID string
	// Created is the creation time in Unix seconds.
	Created int64
	Labels  map[string]string
	// Mounts are the bind mounts only; see mapContainerSummary.
	Mounts []MountPoint
	// NetworkMode is "host" for a container on the host network, whose traffic
	// Docker cannot count on its own.
	NetworkMode string
}

// Docker is the host-control surface consumed by the backup orchestrator.
// It is deliberately small and interface-shaped so the orchestrator can be
// unit-tested with fakes (the DI seam) without a real docker.sock.
//
// The rich container profile flows through this surface as model.Inspect so the
// security-relevant fields (User, Cap*, Privileged, SecurityOpt, ReadonlyRootfs,
// NetworkMode, Devices, …) are preserved end to end on restore (SEC §8).
type Docker interface {
	List(ctx context.Context) ([]ContainerInfo, error)
	Inspect(ctx context.Context, name string) (model.Inspect, error)
	// Allocations reports the static IP / published host ports every container
	// currently holds, for the restore pre-flight conflict check.
	Allocations(ctx context.Context) ([]model.Allocation, error)
	// Networks returns the names of the networks on this host, sorted.
	Networks(ctx context.Context) ([]string, error)
	// CreateNetwork creates a network as a backup recorded it, unless the
	// host has one by its name.
	CreateNetwork(ctx context.Context, spec model.NetworkSpec) error
	Stop(ctx context.Context, name string, timeout time.Duration) error
	Start(ctx context.Context, name string) error
	// Restart asks the daemon to restart the named container (stop then start).
	// The daemon performs both halves even if THIS process is killed during the
	// stop, so it is the robust way for BombVault to relaunch its OWN container
	// after staging a config restore (no dependency on a --restart policy).
	Restart(ctx context.Context, name string, timeout time.Duration) error
	// WaitRunning blocks until the named container reports Running, or until
	// timeout. Used after restarting a backed-up container so its network-namespace
	// dependents (network_mode: container:<ref>) can attach to a live target.
	WaitRunning(ctx context.Context, name string, timeout time.Duration) error
	// Health returns the readiness snapshot of a container (Running, whether it
	// defines a Docker healthcheck, and whether that healthcheck is currently
	// healthy). Used by the health-gated ordered restart after a backup to wait
	// for a dependency to be ready before starting the containers that depend on it.
	Health(ctx context.Context, name string) (model.Health, error)
	Remove(ctx context.Context, name string) error
	Pull(ctx context.Context, image string) error
	// PullWithAuth is Pull with an optional registry credential: registryAuth is
	// the base64url JSON blob the Docker Engine API expects in
	// image.PullOptions.RegistryAuth (see EncodeRegistryAuth), "" = anonymous
	// (identical to Pull). Used by the post-backup update pull for images in
	// private/sponsor-gated registries (#106).
	PullWithAuth(ctx context.Context, image, registryAuth string) error
	// ImageID returns the local image ID (sha256:…) currently resolved for a
	// registry reference (e.g. "plexinc/pms-docker:latest"), or "" when the
	// reference is not present locally. Used after a Pull to decide whether a
	// newer image actually arrived before recreating a container (#52).
	ImageID(ctx context.Context, ref string) (string, error)
	// ImageTag points ref at the local image id. A restore uses it to bring
	// back the image a container ran when it was backed up.
	ImageTag(ctx context.Context, id, ref string) error
	// FromNewImage returns the definition to recreate a container from once its
	// tag has moved to a newer image, without what it took over from the old one.
	FromNewImage(ctx context.Context, in model.Inspect) model.Inspect
	// ImageRemove removes a local image by ID (sha256:…) with force=false, so the
	// daemon refuses if another container still references it. Used to prune the
	// superseded image after an update-after-backup when the user opts in (#56).
	ImageRemove(ctx context.Context, id string) error
	// CreateAndStart recreates the container from the captured inspect and starts
	// it only when start is true (the caller decides, e.g. from the captured
	// run-state and a "leave stopped" restore option).
	CreateAndStart(ctx context.Context, in model.Inspect, start bool) error
	// InspectName returns the live container's name (normalized, no leading
	// slash) or "" when no such container exists. Used as the restore
	// wrong-target guard.
	InspectName(ctx context.Context, name string) (string, error)
	// Self returns the name of the container this process runs in, or "" when
	// it cannot be found. A backup must never stop its own container.
	Self(ctx context.Context) (string, error)
	// Exec runs cmd inside the (running) container and returns an error when the
	// command exits non-zero. Used for pre/post-backup hooks.
	Exec(ctx context.Context, name string, cmd []string) error
	// ExecOutput runs a short command and returns the first max bytes of its
	// stdout and the command's exit code. Used for the dump probe and for the
	// readiness check an import waits on.
	ExecOutput(ctx context.Context, name string, cmd []string, max int) (string, int, error)
	// ExecStdin runs cmd with stdin attached, returns the last tailMax bytes of
	// its stderr and the exit code. Used to feed a dump back into a database.
	ExecStdin(ctx context.Context, name string, cmd []string, stdin io.Reader, tailMax int) (string, int, error)
}

// Signaler sends a signal to a container's main process, which is how a
// server is told to reread its configuration.
type Signaler interface {
	Signal(ctx context.Context, name, signal string) error
}

var _ Signaler = (*Client)(nil)

// normalizeName strips a single leading slash from a docker container name.
func normalizeName(name string) string {
	if len(name) > 0 && name[0] == '/' {
		return name[1:]
	}
	return name
}

// containerName picks the container's own name from a list entry. Docker also
// reports the aliases other containers reach it by through legacy links, such
// as "/web/db", and those contain a second slash.
func containerName(names []string) string {
	for _, n := range names {
		if !strings.Contains(strings.TrimPrefix(n, "/"), "/") {
			return normalizeName(n)
		}
	}
	if len(names) > 0 {
		return normalizeName(names[0])
	}
	return ""
}
