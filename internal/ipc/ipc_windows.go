package ipc

import (
	"context"
	"fmt"
	"net"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// pipeName is the default address. The pipe accepts no remote clients, and
// only one listener can hold the name, so no other program can take it over
// while the service runs.
const pipeName = `\\.\pipe\BombVault`

// Listen opens the pipe for SYSTEM, the Administrators and the owner.
func Listen(opts ...Option) (net.Listener, error) {
	o := collect(opts)
	owner := o.owner
	if owner == "" {
		user, err := windows.GetCurrentProcessToken().GetTokenUser()
		if err != nil {
			return nil, fmt.Errorf("ipc: the user of this process: %w", err)
		}
		owner = user.User.Sid.String()
	}
	sddl, err := securityDescriptor(owner)
	if err != nil {
		return nil, err
	}
	return winio.ListenPipe(address(o), &winio.PipeConfig{SecurityDescriptor: sddl})
}

// Dial connects to the pipe Listen opened.
func Dial(ctx context.Context, opts ...Option) (net.Conn, error) {
	return winio.DialPipeContext(ctx, address(collect(opts)))
}

func address(o options) string {
	if o.address != "" {
		return o.address
	}
	return pipeName
}

// securityDescriptor gives SYSTEM, the Administrators and owner full access
// and no one else any. P keeps inherited entries out.
func securityDescriptor(owner string) (string, error) {
	sid, err := windows.StringToSid(owner)
	if err != nil {
		return "", fmt.Errorf("ipc: owner %q: %w", owner, err)
	}
	return "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GA;;;" + sid.String() + ")", nil
}
