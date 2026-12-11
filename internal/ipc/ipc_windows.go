package ipc

import (
	"context"
	"errors"
	"fmt"
	"net"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// pipeName is the default address. The pipe accepts no remote clients, and
// only one listener can hold the name, so no other program can take it over
// while the service runs.
const pipeName = `\\.\pipe\BombVault`

// adminsDescriptor gives SYSTEM and the Administrators full access and every
// signed-in user what a client needs, without the right to open an instance
// of the pipe as its server.
const adminsDescriptor = "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;0x12019b;;;AU)"

// Listen opens the pipe for SYSTEM, the Administrators and the owner.
func Listen(opts ...Option) (net.Listener, error) {
	o := collect(opts)
	if o.admins {
		return winio.ListenPipe(address(o), &winio.PipeConfig{SecurityDescriptor: adminsDescriptor})
	}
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

// ErrNotAdmin is the refusal of a client that is no member of the
// Administrators.
var ErrNotAdmin = errors.New("ipc: the client is no administrator of this computer")

// ClientIsAdmin says whether the process at the other end of c, a connection
// a Listen with Admins accepted, runs as a member of the Administrators,
// elevated or not.
func ClientIsAdmin(c net.Conn) error {
	f, ok := c.(interface{ Fd() uintptr })
	if !ok {
		return fmt.Errorf("ipc: %T is no pipe", c)
	}
	var pid uint32
	if err := windows.GetNamedPipeClientProcessId(windows.Handle(f.Fd()), &pid); err != nil {
		return fmt.Errorf("ipc: the client process: %w", err)
	}
	proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return fmt.Errorf("ipc: open client process %d: %w", pid, err)
	}
	defer windows.CloseHandle(proc) //nolint:errcheck // the handle only
	var tok windows.Token
	if err := windows.OpenProcessToken(proc, windows.TOKEN_QUERY, &tok); err != nil {
		return fmt.Errorf("ipc: the token of client process %d: %w", pid, err)
	}
	defer tok.Close() //nolint:errcheck // the handle only
	admin, err := tokenIsAdmin(tok)
	if err != nil {
		return err
	}
	if !admin {
		return ErrNotAdmin
	}
	return nil
}

func tokenIsAdmin(tok windows.Token) (bool, error) {
	groups, err := tok.GetTokenGroups()
	if err != nil {
		return false, fmt.Errorf("ipc: the groups of the client: %w", err)
	}
	return adminIn(groups.AllGroups()), nil
}

// adminIn looks for the Administrators among groups whatever their
// attributes, so the deny-only entry of a filtered token counts as well.
func adminIn(groups []windows.SIDAndAttributes) bool {
	admins, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return false
	}
	for _, g := range groups {
		if g.Sid != nil && g.Sid.Equals(admins) {
			return true
		}
	}
	return false
}
