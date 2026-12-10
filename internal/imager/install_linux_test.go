package imager

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSetupWritesTheUnitsAndCopiesRestic(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(t.TempDir(), "restic")
	if err := os.WriteFile(src, []byte("restic"), 0o700); err != nil { //nolint:gosec // G306: a program
		t.Fatal(err)
	}
	var calls []string
	err := Setup(SetupOptions{UID: 1000, Restic: src, Rclone: filepath.Join(root, "missing"), Root: root, Systemctl: func(args ...string) error {
		calls = append(calls, strings.Join(args, " "))
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(filepath.Join(root, Restic))
	if err != nil || fi.Mode().Perm() != 0o755 {
		t.Fatalf("restic copy: %v %v", fi, err)
	}
	b, err := os.ReadFile(filepath.Join(root, SocketPath)) //nolint:gosec // G304: under the test's own root
	if err != nil || !strings.Contains(string(b), "SocketUser=1000") {
		t.Fatalf("socket unit: %s %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(root, PolicyPath)); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(calls, "enable --now "+Unit+".socket") {
		t.Fatalf("systemctl calls %q", calls)
	}
}

func TestSetupRefusesWithoutAUser(t *testing.T) {
	if err := Setup(SetupOptions{Root: t.TempDir()}); err == nil {
		t.Fatal("setup without a user passed")
	}
}

func TestRemoveTakesEverythingAway(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(t.TempDir(), "restic")
	_ = os.WriteFile(src, []byte("x"), 0o700) //nolint:gosec // G306: a program
	noop := func(...string) error { return nil }
	if err := Setup(SetupOptions{UID: 1000, Restic: src, Root: root, Systemctl: noop}); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(root, Binary), []byte("x"), 0o755) //nolint:gosec // G306: a program
	if err := Remove(root, noop); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{ServicePath, SocketPath, PolicyPath, Restic, Binary, LibDir} {
		if _, err := os.Stat(filepath.Join(root, p)); err == nil {
			t.Errorf("%s is still there", p)
		}
	}
}

func TestInstallScriptRunsOnlyTheRootOwnedCopy(t *testing.T) {
	if !strings.Contains(installScript, "exec "+Binary+" setup") {
		t.Fatalf("script hands over to something else:\n%s", installScript)
	}
	for _, line := range strings.Split(installScript, "\n") {
		if strings.Contains(line, `"$1"`) && !strings.HasPrefix(line, "install ") {
			t.Fatalf("the app's copy is used for more than copying: %q", line)
		}
	}
}
