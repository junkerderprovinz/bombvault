package imager

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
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

func TestATurnedDownPromptIsARefusal(t *testing.T) {
	for _, code := range []string{"126", "127"} {
		if err := pkexec(exec.Command("sh", "-c", "exit "+code)); !errors.Is(err, ErrRefused) { //nolint:gosec // G204: a fixed exit code
			t.Errorf("exit %s: %v", code, err)
		}
	}
	if err := pkexec(exec.Command("sh", "-c", "echo broken >&2; exit 1")); err == nil || errors.Is(err, ErrRefused) || !strings.Contains(err.Error(), "broken") {
		t.Errorf("exit 1: %v", err)
	}
}

func TestInstallHandsRootStagedCopiesOfTheProgramsOfTheApp(t *testing.T) {
	run := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", run)
	mount := t.TempDir()
	var from From
	for name, dst := range map[string]*string{"bombvault-imager": &from.Imager, "restic": &from.Restic, "rclone": &from.Rclone} {
		*dst = filepath.Join(mount, name)
		if err := os.WriteFile(*dst, []byte(name), 0o700); err != nil { //nolint:gosec // G306: a program
			t.Fatal(err)
		}
	}
	var seen []string
	pkexec := func(_ context.Context, args ...string) error {
		// sh -c script sh imager uid restic rclone and the three hashes
		seen = args[4:]
		if len(seen) != 7 {
			t.Fatalf("arguments: %q", seen)
		}
		for _, p := range []string{seen[0], seen[2], seen[3]} {
			if strings.HasPrefix(p, mount) || !strings.HasPrefix(p, run) {
				t.Errorf("root is told to read %s", p)
			}
			if _, err := os.Stat(p); err != nil {
				t.Errorf("%s is not there while root runs: %v", p, err)
			}
		}
		return nil
	}
	if err := install(context.Background(), from, pkexec, func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(seen[0]); err == nil {
		t.Error("the staged copies are still there")
	}
}

func TestInstallReportsAHelperThatDoesNotStart(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	var from From
	for name, dst := range map[string]*string{"bombvault-imager": &from.Imager, "restic": &from.Restic} {
		*dst = filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(*dst, []byte(name), 0o700); err != nil { //nolint:gosec // G306: a program
			t.Fatal(err)
		}
	}
	started := errors.New("the unit failed: exec format error")
	err := install(context.Background(), from, func(context.Context, ...string) error { return nil },
		func(context.Context) error { return started })
	if !errors.Is(err, started) {
		t.Fatalf("a helper that does not start was reported as %v", err)
	}
}

func TestAHelperThatNeverAnswersFailsTheHandshake(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "h.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close() //nolint:errcheck // test socket
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			defer c.Close() //nolint:errcheck // held open on purpose
		}
	}()
	old := helloTimeout
	helloTimeout = 200 * time.Millisecond
	defer func() { helloTimeout = old }()
	_, err = Source{Socket: sock}.dial(context.Background())
	if err == nil || !strings.Contains(err.Error(), "did not answer") {
		t.Fatalf("a silent helper gave %v", err)
	}
}
