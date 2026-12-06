package platform

import "context"

// Desktop implements Platform for a node that runs straight on a Windows or
// Linux computer, where everything it backs up or restores lies under the
// host mount root.
type Desktop struct{}

var _ Platform = Desktop{}

func (Desktop) Kind() Kind { return KindDesktop }

// AppdataFallback returns "", as a computer runs no containers.
func (Desktop) AppdataFallback(_, _ string) string { return "" }

// ForeignContainerDestBase returns the host mount root itself.
func (Desktop) ForeignContainerDestBase(hostMountRoot string) string { return hostMountRoot }

// ForeignVMDestBase returns the host mount root itself.
func (Desktop) ForeignVMDestBase(hostMountRoot string) string { return hostMountRoot }

// ReconcileContainerUpdateStatus does nothing; there is no container UI.
func (Desktop) ReconcileContainerUpdateStatus(context.Context, SSHRunner, string) error {
	return nil
}
