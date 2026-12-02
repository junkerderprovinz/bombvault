package dockercli

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/volume"
	"github.com/moby/moby/client"

	"github.com/junkerderprovinz/bombvault/internal/model"
)

// VolumeViewRoot is where a volume view shows its volumes, each in a folder
// named after it. Nothing BombVault mounts lies there, so Docker creates the
// folders in the view's own layer and never on a host path.
const VolumeViewRoot = "/volumes"

// VolumeViewPath is where a volume view shows the volume name.
func VolumeViewPath(name string) string { return VolumeViewRoot + "/" + name }

// volumeNameRe is the name Docker gives a volume, which is one path element.
var volumeNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]+$`)

// ValidVolumeName reports whether name is a name Docker allows a volume.
func ValidVolumeName(name string) bool { return volumeNameRe.MatchString(name) }

// ErrVolumeRootTaken is a volume view refused because this container has a
// mount at or below VolumeViewRoot.
var ErrVolumeRootTaken = errors.New("this container has a mount at " + VolumeViewRoot)

// VolumeViewHost is what reading and writing Docker volumes that Host Data
// does not reach needs from Docker. Its views are snapshot views as far as
// labels, names and the sweep go.
type VolumeViewHost interface {
	SnapViewHost
	StartVolumeView(ctx context.Context, name, instance string, volumes []string, writable bool) error
	// Volume returns the named volume, and false when there is none.
	Volume(ctx context.Context, name string) (model.Volume, bool, error)
	CreateVolume(ctx context.Context, v model.Volume) error
}

var _ VolumeViewHost = (*Client)(nil)

// StartVolumeView starts a view like StartSnapView that shows each of volumes
// at VolumeViewPath, read-only unless writable.
func (c *Client) StartVolumeView(ctx context.Context, name, instance string, volumes []string, writable bool) error {
	return c.startView(ctx, name, func(self container.InspectResponse) (*container.Config, *container.HostConfig, error) {
		return volumeViewConfig(self, name, instance, volumes, writable)
	})
}

// volumeViewConfig is snapViewConfig with the volumes mounted below
// VolumeViewRoot. Docker would otherwise copy what the view's image holds at
// a mountpoint into an empty volume, which NoCopy keeps it from.
func volumeViewConfig(self container.InspectResponse, name, instance string, volumes []string, writable bool) (*container.Config, *container.HostConfig, error) {
	for _, m := range self.Mounts {
		if d := path.Clean(m.Destination); d == VolumeViewRoot || strings.HasPrefix(d, VolumeViewRoot+"/") {
			return nil, nil, fmt.Errorf("dockercli: volume view: %w (%s)", ErrVolumeRootTaken, d)
		}
	}
	cfg, hostCfg := snapViewConfig(self, name, instance, nil)
	for _, v := range volumes {
		if !ValidVolumeName(v) {
			return nil, nil, fmt.Errorf("dockercli: volume view: %q is not a volume name", v)
		}
		hostCfg.Mounts = append(hostCfg.Mounts, mount.Mount{
			Type: mount.TypeVolume, Source: v, Target: VolumeViewPath(v), ReadOnly: !writable,
			VolumeOptions: &mount.VolumeOptions{NoCopy: true},
		})
	}
	return cfg, hostCfg, nil
}

// Volume returns the named volume as a restore would create it again.
func (c *Client) Volume(ctx context.Context, name string) (model.Volume, bool, error) {
	res, err := c.api.VolumeInspect(ctx, name, client.VolumeInspectOptions{})
	if err != nil {
		if cerrdefs.IsNotFound(err) {
			return model.Volume{}, false, nil
		}
		return model.Volume{}, false, fmt.Errorf("dockercli: volume inspect: %w", err)
	}
	return modelVolume(res.Volume), true, nil
}

func modelVolume(v volume.Volume) model.Volume {
	return model.Volume{Name: v.Name, Driver: v.Driver, DriverOpts: v.Options, Labels: v.Labels}
}

// CreateVolume creates v with its driver, options and labels.
func (c *Client) CreateVolume(ctx context.Context, v model.Volume) error {
	if !ValidVolumeName(v.Name) {
		return fmt.Errorf("dockercli: create volume: %q is not a volume name", v.Name)
	}
	if _, err := c.api.VolumeCreate(ctx, volumeCreateOptions(v)); err != nil {
		return fmt.Errorf("dockercli: create volume %s: %w", v.Name, err)
	}
	return nil
}

// RemoveVolume removes the named volume with the data Docker keeps in it.
func (c *Client) RemoveVolume(ctx context.Context, name string) error {
	if _, err := c.api.VolumeRemove(ctx, name, client.VolumeRemoveOptions{}); err != nil {
		return fmt.Errorf("dockercli: remove volume %s: %w", name, err)
	}
	return nil
}

func volumeCreateOptions(v model.Volume) client.VolumeCreateOptions {
	return client.VolumeCreateOptions{Name: v.Name, Driver: v.Driver, DriverOpts: v.DriverOpts, Labels: v.Labels}
}
