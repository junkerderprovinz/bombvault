package dockercli

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/model"
)

// ErrNoDocker is what every call on Absent returns.
var ErrNoDocker = errors.New("no Docker is connected to BombVault")

// Absent is the Docker of a node that runs straight on a computer, or of a
// container without the Docker socket: there is none, and every call says so.
type Absent struct{}

var _ Docker = Absent{}

func (Absent) List(context.Context) ([]ContainerInfo, error) { return nil, ErrNoDocker }
func (Absent) Inspect(context.Context, string) (model.Inspect, error) {
	return model.Inspect{}, ErrNoDocker
}
func (Absent) Allocations(context.Context) ([]model.Allocation, error) { return nil, ErrNoDocker }
func (Absent) Networks(context.Context) ([]string, error)              { return nil, ErrNoDocker }
func (Absent) CreateNetwork(context.Context, model.NetworkSpec) error  { return ErrNoDocker }
func (Absent) Stop(context.Context, string, time.Duration) error       { return ErrNoDocker }
func (Absent) Start(context.Context, string) error                     { return ErrNoDocker }
func (Absent) Restart(context.Context, string, time.Duration) error    { return ErrNoDocker }
func (Absent) WaitRunning(context.Context, string, time.Duration) error {
	return ErrNoDocker
}
func (Absent) Health(context.Context, string) (model.Health, error) {
	return model.Health{}, ErrNoDocker
}
func (Absent) Remove(context.Context, string) error               { return ErrNoDocker }
func (Absent) Pull(context.Context, string) error                 { return ErrNoDocker }
func (Absent) PullWithAuth(context.Context, string, string) error { return ErrNoDocker }
func (Absent) ImageID(context.Context, string) (string, error)    { return "", ErrNoDocker }
func (Absent) ImageTag(context.Context, string, string) error     { return ErrNoDocker }
func (Absent) ImageRemove(context.Context, string) error          { return ErrNoDocker }
func (Absent) CreateAndStart(context.Context, model.Inspect, bool) error {
	return ErrNoDocker
}
func (Absent) InspectName(context.Context, string) (string, error) { return "", ErrNoDocker }
func (Absent) Self(context.Context) (string, error)                { return "", ErrNoDocker }
func (Absent) Exec(context.Context, string, []string) error        { return ErrNoDocker }

// FromNewImage returns in as it is, since no image can have moved here.
func (Absent) FromNewImage(_ context.Context, in model.Inspect) model.Inspect { return in }

func (Absent) ExecOutput(context.Context, string, []string, int) (string, int, error) {
	return "", 0, ErrNoDocker
}
func (Absent) ExecStdin(context.Context, string, []string, io.Reader, int) (string, int, error) {
	return "", 0, ErrNoDocker
}
