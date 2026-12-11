package ipc

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

func TestTheSecurityDescriptorNamesSystemAdministratorsAndTheOwner(t *testing.T) {
	got, err := securityDescriptor("S-1-5-21-1-2-3-1001")
	if err != nil {
		t.Fatal(err)
	}
	if want := "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GA;;;S-1-5-21-1-2-3-1001)"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestAnOwnerThatIsNoSIDIsRefused(t *testing.T) {
	for _, owner := range []string{"jdp", "S-1-5-21-1-2-3-1001)(A;;GA;;;WD"} {
		if sddl, err := securityDescriptor(owner); err == nil {
			t.Errorf("owner %q gave %s", owner, sddl)
		}
	}
}

func TestTheAdminsDescriptorLetsSignedInUsersConnectButNotServe(t *testing.T) {
	if got, want := adminsDescriptor, "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;0x12019b;;;AU)"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestMembershipOfTheAdministratorsCountsTheDenyOnlyForm(t *testing.T) {
	admins, _ := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	users, _ := windows.CreateWellKnownSid(windows.WinBuiltinUsersSid)
	for _, c := range []struct {
		name   string
		groups []windows.SIDAndAttributes
		want   bool
	}{
		{"elevated", []windows.SIDAndAttributes{{Sid: users, Attributes: windows.SE_GROUP_ENABLED}, {Sid: admins, Attributes: windows.SE_GROUP_ENABLED | windows.SE_GROUP_OWNER}}, true},
		{"filtered by UAC", []windows.SIDAndAttributes{{Sid: users, Attributes: windows.SE_GROUP_ENABLED}, {Sid: admins, Attributes: windows.SE_GROUP_USE_FOR_DENY_ONLY}}, true},
		{"standard user", []windows.SIDAndAttributes{{Sid: users, Attributes: windows.SE_GROUP_ENABLED}}, false},
		{"no groups", nil, false},
	} {
		if got := adminIn(c.groups); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// filteredToken is this process's token with the Administrators group made
// deny-only, as UAC leaves it for an administrator who has not elevated.
func filteredToken(t *testing.T) windows.Token {
	t.Helper()
	if !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("needs an elevated administrator to filter")
	}
	var self windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ALL_ACCESS, &self); err != nil {
		t.Fatal(err)
	}
	defer self.Close() //nolint:errcheck // the handle only
	admins, _ := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	disable := windows.SIDAndAttributes{Sid: admins}
	var restricted windows.Token
	r, _, err := procCreateRestrictedToken.Call(uintptr(self), 0, 1, uintptr(unsafe.Pointer(&disable)), 0, 0, 0, 0, uintptr(unsafe.Pointer(&restricted))) //nolint:gosec // G103: CreateRestrictedToken takes pointers
	if r == 0 {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = restricted.Close() })
	return restricted
}

var procCreateRestrictedToken = windows.NewLazySystemDLL("advapi32.dll").NewProc("CreateRestrictedToken")

func TestAnAdministratorWhoHasNotElevatedPasses(t *testing.T) {
	ok, err := tokenIsAdmin(filteredToken(t))
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("a filtered administrator token was refused")
	}
}

// admitOnce listens on a pipe of its own with Admins and judges the first
// client by ClientIsAdmin once that client has written a byte.
func admitOnce(t *testing.T) (string, <-chan error) {
	t.Helper()
	addr := fmt.Sprintf(`\\.\pipe\bombvault-test-%d-%d`, os.Getpid(), time.Now().UnixNano())
	l, err := Listen(At(addr), Admins())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	admitted := make(chan error, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			admitted <- err
			return
		}
		defer c.Close() //nolint:errcheck // test connection
		if _, err := c.Read(make([]byte, 1)); err != nil {
			admitted <- err
			return
		}
		err = ClientIsAdmin(c)
		_, _ = c.Write([]byte{0})
		admitted <- err
	}()
	return addr, admitted
}

// talk writes a byte to c and waits for the answer, so the server judges the
// client while it is still connected.
func talk(c net.Conn) error {
	defer c.Close() //nolint:errcheck // test connection
	if _, err := c.Write([]byte{1}); err != nil {
		return err
	}
	_, err := c.Read(make([]byte, 1))
	return err
}

func TestAnAdministratorWhoHasNotElevatedOpensTheAdminsPipe(t *testing.T) {
	tok := filteredToken(t)
	var imp windows.Token
	if err := windows.DuplicateTokenEx(tok, windows.TOKEN_IMPERSONATE|windows.TOKEN_QUERY, nil, windows.SecurityImpersonation, windows.TokenImpersonation, &imp); err != nil {
		t.Fatal(err)
	}
	defer imp.Close() //nolint:errcheck // the handle only
	addr, admitted := admitOnce(t)

	dialed := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if err := windows.SetThreadToken(nil, imp); err != nil {
			dialed <- err
			return
		}
		defer windows.RevertToSelf() //nolint:errcheck // the thread ends locked
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		c, err := Dial(ctx, At(addr))
		if err == nil {
			err = talk(c)
		}
		dialed <- err
	}()
	if err := <-dialed; err != nil {
		t.Fatalf("the filtered administrator could not open the pipe: %v", err)
	}
	if err := <-admitted; err != nil {
		t.Fatal(err)
	}
}

func TestAClientThatHidesWhoItIsIsRefused(t *testing.T) {
	addr, admitted := admitOnce(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := winio.DialPipeAccessImpLevel(ctx, addr, windows.GENERIC_READ|windows.GENERIC_WRITE, winio.PipeImpLevelAnonymous)
	if err != nil {
		t.Fatal(err)
	}
	if err := talk(c); err != nil {
		t.Fatal(err)
	}
	if err := <-admitted; !errors.Is(err, ErrNotAdmin) {
		t.Fatalf("an anonymous client got %v, want %v", err, ErrNotAdmin)
	}
}
