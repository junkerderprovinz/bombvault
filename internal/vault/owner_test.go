//go:build linux || windows

package vault

import "testing"

func TestCheckOwnerWithoutAListenerSaysNobodyServes(t *testing.T) {
	if err := CheckOwner(1); err == nil {
		t.Fatal("nothing listens on port 1, so nothing can be the service")
	}
}
