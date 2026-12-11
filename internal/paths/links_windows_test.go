package paths_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
	"github.com/junkerderprovinz/bombvault/internal/paths"
)

// junction makes link a junction to target, which Windows lets any user do in
// a folder they may change.
func junction(t *testing.T, link, target string) {
	t.Helper()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil { //nolint:gosec // G204: both paths are the test's own
		t.Fatalf("mklink /J %s: %v: %s", link, err, out)
	}
}

// The root of a desktop holds every drive, so a link there cannot lead out
// of it, and a write has to stop at any link another user could have put in
// its way.
func TestAWriteUnderTheFilesystemRootStopsAtALinkOrJunction(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(base, "outside")
	data := filepath.Join(base, "data")
	for _, dir := range []string{filepath.Join(outside, "config"), filepath.Join(data, "config")} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	junction(t, filepath.Join(data, "junction"), outside)
	links := []string{"junction"}
	if err := os.Symlink(outside, filepath.Join(data, "symlink")); err == nil {
		links = append(links, "symlink")
	} else {
		t.Logf("no symbolic links here, only the junction is tried: %v", err)
	}

	for _, link := range links {
		for _, below := range []string{"", "/config", "/config/new"} {
			stored := hostfs.Virtual(filepath.Join(data, link)) + below
			if _, err := paths.ResolveForWrite("/", strings.TrimPrefix(stored, "/")); !errors.Is(err, paths.ErrLinkEscape) {
				t.Errorf("ResolveForWrite(/, %s) = %v, want ErrLinkEscape", stored, err)
			}
			err := paths.CheckStoredPath("/", stored)
			if !errors.Is(err, paths.ErrLinkEscape) {
				t.Errorf("CheckStoredPath(/, %s) = %v, want ErrLinkEscape", stored, err)
			}
			var linkErr *paths.LinkError
			if !errors.As(err, &linkErr) {
				continue
			}
			if want := hostfs.Virtual(filepath.Join(data, link)); linkErr.Link != want {
				t.Errorf("CheckStoredPath(/, %s) names the link %s, want %s", stored, linkErr.Link, want)
			}
			if want := hostfs.Virtual(outside) + below; linkErr.Behind(stored) != want {
				t.Errorf("CheckStoredPath(/, %s) finds the real folder %s, want %s", stored, linkErr.Behind(stored), want)
			}
		}
	}
	for _, below := range []string{"config", "config/new", "fresh/folder"} {
		stored := hostfs.Virtual(data) + "/" + below
		if err := paths.CheckStoredPath("/", stored); err != nil {
			t.Errorf("CheckStoredPath(/, %s) = %v", stored, err)
		}
	}
}
