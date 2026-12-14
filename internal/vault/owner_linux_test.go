package vault

import (
	"net"
	"os"
	"testing"
)

func TestCheckOwnerRefusesAListenerOfTheUser(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("a listener of root is the service's own kind")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close() //nolint:errcheck // test
	if err := checkOwner(ln.Addr().(*net.TCPAddr).Port); err == nil {
		t.Fatal("a listener of this user passed for the service")
	}
}
