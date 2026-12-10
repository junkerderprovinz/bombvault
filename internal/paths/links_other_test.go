//go:build !windows

package paths

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Under the root of a desktop a link made by root, such as /home on some
// systems, or by the user the program runs as is followed. One that another
// user made in a folder they share stops the write.
func TestAWriteUnderTheFilesystemRootFollowsOnlyLinksOfRootOrItsUser(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(base, "outside")
	data := filepath.Join(base, "data")
	for _, dir := range []string{outside, data} {
		if err := os.Mkdir(dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(data, "link")); err != nil {
		t.Fatal(err)
	}
	sub := strings.TrimPrefix(filepath.Join(data, "link", "new"), "/")

	if _, err := ResolveForWrite("/", sub); err != nil {
		t.Fatalf("a link of this program's user: %v", err)
	}

	if os.Getuid() == 0 {
		t.Skip("every link made here belongs to root")
	}
	prev := processUID
	processUID = os.Getuid() + 1
	t.Cleanup(func() { processUID = prev })
	if _, err := ResolveForWrite("/", sub); !errors.Is(err, ErrLinkEscape) {
		t.Errorf("a link of another user: %v, want ErrLinkEscape", err)
	}
	err = CheckStoredPath("/", "/"+sub)
	if !errors.Is(err, ErrLinkEscape) {
		t.Errorf("CheckStoredPath of a path below another user's link: %v, want ErrLinkEscape", err)
	}
	var linkErr *LinkError
	if !errors.As(err, &linkErr) || linkErr.Link != filepath.Join(data, "link") || linkErr.Behind("/"+sub) != filepath.Join(outside, "new") {
		t.Errorf("CheckStoredPath of a path below another user's link: %#v, want the link and %s", err, filepath.Join(outside, "new"))
	}
}
