package vault

import "testing"

const procTCP = `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 0100007F:C243 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 11111 1 0000000000000000 100 0 0 10 0
   1: 0100007F:1F90 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 22222 1 0000000000000000 100 0 0 10 0
   2: 0100007F:C243 0100007F:9C40 01 00000000:00000000 00:00000000 00000000  1000        0 33333 1 0000000000000000 100 0 0 10 0
`

func TestListenerUIDReadsTheOwnerOfTheListeningSocket(t *testing.T) {
	uid, ok := listenerUID(procTCP, 0xC243)
	if !ok || uid != 0 {
		t.Fatalf("listenerUID(0xC243) = %d, %v, want 0, true", uid, ok)
	}
	if uid, ok := listenerUID(procTCP, 0x1F90); !ok || uid != 1000 {
		t.Fatalf("listenerUID(0x1F90) = %d, %v, want 1000, true", uid, ok)
	}
}

func TestListenerUIDIgnoresConnectionsAndOtherPorts(t *testing.T) {
	if _, ok := listenerUID(procTCP, 0x9C40); ok {
		t.Fatal("an established connection is no listener")
	}
	if _, ok := listenerUID(procTCP, 1); ok {
		t.Fatal("a port nobody listens on has no owner")
	}
}
