package vault

import (
	"net"
	"os"
	"testing"
)

func squatter(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	return ln.Addr().(*net.TCPAddr).Port
}

func TestListenerPIDNamesTheProcessThatListens(t *testing.T) {
	pid, err := listenerPID(squatter(t))
	if err != nil || int(pid) != os.Getpid() {
		t.Fatalf("listenerPID = %d, %v, want this process %d", pid, err, os.Getpid())
	}
}

func TestCheckOwnerRefusesAListenerThatIsNotTheService(t *testing.T) {
	if err := checkOwner(squatter(t)); err == nil {
		t.Fatal("a listener of this account passed for the service")
	}
}
