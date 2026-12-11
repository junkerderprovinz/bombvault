//go:build !windows

package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/config"
)

func TestADataFolderOfTheUserIsClosedInPlaceWithItsFiles(t *testing.T) {
	home := t.TempDir()
	paths := config.NativePaths{
		DataDir: filepath.Join(home, "state", "bombvault-desktop"),
		KeyFile: filepath.Join(home, "config", "bombvault-desktop", "app.key"),
	}
	db := filepath.Join(paths.DataDir, "bombvault.sqlite")
	for _, dir := range []string{paths.DataDir, filepath.Dir(paths.KeyFile)} {
		if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // G301: the folders are meant to be too open
			t.Fatal(err)
		}
	}
	for p, body := range map[string]string{paths.KeyFile: "sealed", db: "rows"} {
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil { //nolint:gosec // G306: the files are meant to be too open
			t.Fatal(err)
		}
	}

	if err := PrepareFolders(paths); err != nil {
		t.Fatal(err)
	}

	for _, dir := range []string{paths.DataDir, filepath.Dir(paths.KeyFile)} {
		if fi, err := os.Stat(dir); err != nil || fi.Mode().Perm() != 0o700 {
			t.Errorf("%s has mode %v, %v, want 0700", dir, fi.Mode().Perm(), err)
		}
	}
	for p, want := range map[string]string{paths.KeyFile: "sealed", db: "rows"} {
		if got, err := os.ReadFile(p); err != nil || string(got) != want { //nolint:gosec // G304: the test's own file
			t.Errorf("%s holds %q, %v after the move, want %q", p, got, err, want)
		}
	}
}

func TestADataFolderHoldingAFileOfSomeoneElseIsRefused(t *testing.T) {
	data := filepath.Join(t.TempDir(), "bombvault-desktop")
	planted := filepath.Join(data, "bombvault.sqlite")
	if err := os.MkdirAll(data, 0o777); err != nil { //nolint:gosec // G301: the folder is meant to be too open
		t.Fatal(err)
	}
	if err := os.Chmod(data, 0o777); err != nil { //nolint:gosec // G302: the folder is meant to be too open
		t.Fatal(err)
	}
	if err := os.WriteFile(planted, []byte("theirs"), 0o600); err != nil {
		t.Fatal(err)
	}
	prev := ownedHere
	ownedHere = func(p string, fi os.FileInfo) bool { return p != planted && prev(p, fi) }
	t.Cleanup(func() { ownedHere = prev })

	err := PrepareFolders(config.NativePaths{DataDir: data, KeyFile: filepath.Join(data, "app.key")})
	if !errors.Is(err, errFolderShared) {
		t.Fatalf("PrepareFolders = %v, want the folder refused", err)
	}
}

func TestADataFolderOfAnotherUserIsRefused(t *testing.T) {
	data := filepath.Join(t.TempDir(), "bombvault-desktop")
	if err := os.Mkdir(data, 0o700); err != nil {
		t.Fatal(err)
	}
	prev := ownedHere
	ownedHere = func(p string, fi os.FileInfo) bool { return p != data && prev(p, fi) }
	t.Cleanup(func() { ownedHere = prev })

	err := PrepareFolders(config.NativePaths{DataDir: data, KeyFile: filepath.Join(data, "app.key")})
	if !errors.Is(err, errFolderShared) {
		t.Fatalf("PrepareFolders = %v, want the folder refused", err)
	}
}
