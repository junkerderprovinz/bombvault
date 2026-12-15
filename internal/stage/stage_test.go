package stage

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDirPrefersTheRuntimeFolder(t *testing.T) {
	run := t.TempDir()
	dir, cleanup, err := dirIn(run, func() (string, error) { t.Fatal("cache asked"); return "", nil })
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(dir) != run {
		t.Fatalf("dir %s is not below %s", dir, run)
	}
	if os.PathSeparator == '/' {
		fi, err := os.Stat(dir)
		if err != nil || fi.Mode().Perm() != 0o700 {
			t.Fatalf("mode of %s: %v %v", dir, fi, err)
		}
	}
	cleanup()
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("cleanup left the folder")
	}
}

func TestDirFallsBackToTheCacheFolderNeverToTemp(t *testing.T) {
	cache := t.TempDir()
	dir, cleanup, err := dirIn("", func() (string, error) { return cache, nil })
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if !strings.HasPrefix(dir, cache) {
		t.Fatalf("dir %s is not below the cache folder %s", dir, cache)
	}
	_, _, err = dirIn("relative", func() (string, error) { return "", errors.New("no home") })
	if err == nil {
		t.Fatal("staging went ahead without any folder to stage in")
	}
}

func TestProgramCopiesTheBytesAndReportsTheirHash(t *testing.T) {
	src := filepath.Join(t.TempDir(), "bombvault-desktop")
	if err := os.WriteFile(src, []byte("program"), 0o500); err != nil { //nolint:gosec // G306: a program
		t.Fatal(err)
	}
	dir := t.TempDir()
	path, sum, err := Program(dir, src)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path) //nolint:gosec // G304: the copy just made
	if err != nil || string(got) != "program" {
		t.Fatalf("copy: %q %v", got, err)
	}
	want := sha256.Sum256([]byte("program"))
	if sum != hex.EncodeToString(want[:]) {
		t.Fatalf("sum %s", sum)
	}
	if filepath.Dir(path) != dir {
		t.Fatalf("copy %s is outside %s", path, dir)
	}
}

func TestProgramRefusesAnEmptyOrUnreadableSource(t *testing.T) {
	if _, _, err := Program(t.TempDir(), ""); err == nil {
		t.Error("an empty path was staged")
	}
	if _, _, err := Program(t.TempDir(), filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("a missing program was staged")
	}
}
