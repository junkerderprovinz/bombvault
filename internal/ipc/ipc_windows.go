package ipc

import (
	"context"
	"errors"
	"fmt"
	"net"
	"runtime"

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

// Dial connects to the pipe Listen opened. It lets the server learn who is
// calling, which ClientIsAdmin needs, but not act as the caller.
func Dial(ctx context.Context, opts ...Option) (net.Conn, error) {
	return winio.DialPipeAccessImpLevel(ctx, address(collect(opts)), windows.GENERIC_READ|windows.GENERIC_WRITE, winio.PipeImpLevelIdentification)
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

// ClientIsAdmin says whether the client at the other end of c, a connection
// a Listen with Admins accepted, is a member of the Administrators, elevated
// or not. It judges the identity the client connected with, which Windows
// lets a server see only after it has read from the pipe.
func ClientIsAdmin(c net.Conn) error {
	f, ok := c.(interface{ Fd() uintptr })
	if !ok {
		return fmt.Errorf("ipc: %T is no pipe", c)
	}
	tok, err := clientToken(windows.Handle(f.Fd()))
	if errors.Is(err, windows.ERROR_CANT_OPEN_ANONYMOUS) {
		return ErrNotAdmin
	}
	if err != nil {
		return err
	}
	defer tok.Close() //nolint:errcheck // the handle only
	user, err := tok.GetTokenUser()
	if err != nil {
		return fmt.Errorf("ipc: the user of the client: %w", err)
	}
	if user.User.Sid.IsWellKnown(windows.WinAnonymousSid) {
		return ErrNotAdmin
	}
	admin, err := tokenIsAdmin(tok)
	if err != nil {
		return err
	}
	if !admin {
		return ErrNotAdmin
	}
	return nil
}

// clientToken takes the token the client connected with. The client's
// process ID would not do: the process may be gone and its number reused by
// someone else's while the connection lives on in another process.
func clientToken(pipe windows.Handle) (windows.Token, error) {
	runtime.LockOSThread()
	if r, _, err := procImpersonateNamedPipeClient.Call(uintptr(pipe)); r == 0 {
		runtime.UnlockOSThread()
		return 0, fmt.Errorf("ipc: take on the client's identity: %w", err)
	}
	var tok windows.Token
	err := windows.OpenThreadToken(windows.CurrentThread(), windows.TOKEN_QUERY, true, &tok)
	if rerr := windows.RevertToSelf(); rerr != nil {
		// The thread stays locked, so the runtime retires it with this
		// goroutine instead of running other code as the client.
		if err == nil {
			_ = tok.Close()
		}
		return 0, fmt.Errorf("ipc: drop the client's identity: %w", rerr)
	}
	runtime.UnlockOSThread()
	if err != nil {
		return 0, fmt.Errorf("ipc: the token of the client: %w", err)
	}
	return tok, nil
}

var procImpersonateNamedPipeClient = windows.NewLazySystemDLL("advapi32.dll").NewProc("ImpersonateNamedPipeClient")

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
