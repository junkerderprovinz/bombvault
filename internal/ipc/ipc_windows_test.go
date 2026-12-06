package ipc

import (
	"testing"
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
