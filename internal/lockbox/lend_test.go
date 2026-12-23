package lockbox_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// needSymlinks skips where the account may not make them, as on Windows.
func needSymlinks(t *testing.T) {
	t.Helper()
	if err := os.Symlink("nowhere", filepath.Join(t.TempDir(), "link")); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
}

func TestALentFileKeepsItsPathAndLeavesTheFolder(t *testing.T) {
	needSymlinks(t)
	dir, out := t.TempDir(), t.TempDir()
	path := filepath.Join(dir, "ssh", "id_ed25519")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	const secret = "PRIVATE KEY"
	if err := os.WriteFile(path, []byte(secret), 0o600); err != nil {
		t.Fatal(err)
	}
	b := sealedBox(t, dir)
	b.LendFrom(out)

	check := func(when string) {
		t.Helper()
		if got := onDisk(t, path); string(got) != secret {
			t.Fatalf("%s: the path reads %q", when, got)
		}
		if got := onDisk(t, path+".sealed"); strings.Contains(string(got), secret) {
			t.Fatalf("%s: the folder holds the content", when)
		}
		if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("%s: the folder holds the file itself (%v, %v)", when, info, err)
		}
	}
	if err := b.Lend(path); err != nil {
		t.Fatal(err)
	}
	check("lent")

	if err := os.RemoveAll(filepath.Join(out)); err != nil {
		t.Fatal(err)
	}
	if err := b.Lend(path); err != nil {
		t.Fatal(err)
	}
	check("after a restart of the machine")

	if err := b.RemovePassword("owner"); err != nil {
		t.Fatal(err)
	}
	if err := b.Lend(path); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() || string(onDisk(t, path)) != secret {
		t.Fatalf("without a password the file is not back: %v, %v", info, err)
	}
	if _, err := os.Stat(path + ".sealed"); !os.IsNotExist(err) {
		t.Fatalf("the sealed copy stayed: %v", err)
	}
}

func TestALentFileReplacedInTheFolderWins(t *testing.T) {
	needSymlinks(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "id_ed25519")
	b := sealedBox(t, dir)
	b.LendFrom(t.TempDir())
	for _, content := range []string{"first", "restored"} {
		_ = os.Remove(path)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := b.Lend(path); err != nil {
			t.Fatal(err)
		}
		if got := onDisk(t, path); string(got) != content {
			t.Fatalf("the path reads %q, want %q", got, content)
		}
	}
	if err := b.Lend(filepath.Join(dir, "missing")); err != nil {
		t.Fatal(err)
	}
}

func TestWhereNothingCanBeLentTheFileStays(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "id_ed25519")
	if err := os.WriteFile(path, []byte("PRIVATE KEY"), 0o600); err != nil {
		t.Fatal(err)
	}
	blocked := filepath.Join(dir, "blocked")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	b := sealedBox(t, dir)
	b.LendFrom(blocked)
	if err := b.Lend(path); err == nil {
		t.Fatal("no error")
	}
	if got := onDisk(t, path); string(got) != "PRIVATE KEY" {
		t.Fatalf("the path reads %q", got)
	}
}
