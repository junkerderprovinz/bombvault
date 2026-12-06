//go:build !windows

package hostfs_test

import (
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
)

func TestPathsAreTheirOwnNativeForm(t *testing.T) {
	for _, p := range []string{"/", "/host/user/x", "/C/Users/x", "rel/dir", ""} {
		if got := hostfs.Native(p); got != p {
			t.Errorf("Native(%q) = %q", p, got)
		}
		if got := hostfs.Virtual(p); got != p {
			t.Errorf("Virtual(%q) = %q", p, got)
		}
	}
}
