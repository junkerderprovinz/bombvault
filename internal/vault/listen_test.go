package vault

import (
	"net"
	"strconv"
	"strings"
	"testing"
)

func TestThePortSitsOutsideTheEphemeralRanges(t *testing.T) {
	// Linux hands out 32768 and up to outgoing connections, Windows 49152 and
	// up, and Windows reserves blocks of its range for Hyper-V and WSL.
	if Port >= 32768 {
		t.Errorf("Port = %d, want one below 32768", Port)
	}
}

func TestListenNamesThePortWhenItIsTaken(t *testing.T) {
	held, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(Port)))
	if err != nil {
		t.Skipf("the port is not free on this computer: %v", err)
	}
	defer func() { _ = held.Close() }()
	_, err = Listen()
	if err == nil || !strings.Contains(err.Error(), strconv.Itoa(Port)) {
		t.Errorf("Listen on a taken port = %v, want an error naming the port", err)
	}
}
