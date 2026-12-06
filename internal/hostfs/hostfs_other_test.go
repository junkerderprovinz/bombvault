//go:build !windows

package hostfs_test

import (
	"os"
	"slices"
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

func TestTheVirtualRootIsTheFilesystemRoot(t *testing.T) {
	want, err := os.ReadDir("/")
	if err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{"", "/"} {
		got, err := hostfs.ReadDir(root)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.EqualFunc(got, want, func(a, b os.DirEntry) bool { return a.Name() == b.Name() }) {
			t.Errorf("ReadDir(%q) differs from the entries of /", root)
		}
	}
}
