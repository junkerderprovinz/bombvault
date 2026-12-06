package virshcli

import (
	"context"
	"errors"
)

// ErrNoLibvirt is what every call on Absent returns.
var ErrNoLibvirt = errors.New("there is no libvirt on this computer")

// Absent is the libvirt of a node that runs straight on a computer: there is
// none, and every call says so.
type Absent struct{}

var _ Virsh = Absent{}

func (Absent) List(context.Context) ([]VMInfo, error)                  { return nil, ErrNoLibvirt }
func (Absent) State(context.Context, string) (string, error)           { return "", ErrNoLibvirt }
func (Absent) DumpXML(context.Context, string) (string, error)         { return "", ErrNoLibvirt }
func (Absent) DumpXMLInactive(context.Context, string) (string, error) { return "", ErrNoLibvirt }
func (Absent) Shutdown(context.Context, string) error                  { return ErrNoLibvirt }
func (Absent) Destroy(context.Context, string) error                   { return ErrNoLibvirt }
func (Absent) Start(context.Context, string) error                     { return ErrNoLibvirt }
func (Absent) Define(context.Context, string) error                    { return ErrNoLibvirt }
func (Absent) Undefine(context.Context, string) error                  { return ErrNoLibvirt }
func (Absent) Autostart(context.Context, string, bool) error           { return ErrNoLibvirt }
func (Absent) IsActive(context.Context, string) (bool, error)          { return false, ErrNoLibvirt }
func (Absent) SnapshotCreateDiskOnly(context.Context, string, string, bool, []string) error {
	return ErrNoLibvirt
}
func (Absent) BlockCommitActivePivot(context.Context, string, string) error { return ErrNoLibvirt }
func (Absent) GuestAgentPing(context.Context, string) bool                  { return false }
