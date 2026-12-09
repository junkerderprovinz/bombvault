//go:build !windows

package desktop

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeSystemctl puts a systemctl first on PATH that notes its arguments and
// exits with code. The returned func reads the calls so far.
func fakeSystemctl(t *testing.T, code string) func() []string {
	t.Helper()
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	script := "#!/bin/sh\necho \"$*\" >> '" + calls + "'\nexit " + code + "\n"
	if err := os.WriteFile(filepath.Join(dir, "systemctl"), []byte(script), 0o755); err != nil { //nolint:gosec // G306: the fake has to be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() []string {
		data, _ := os.ReadFile(calls) //nolint:gosec // G304: a file of the test
		return strings.FieldsFunc(string(data), func(r rune) bool { return r == '\n' })
	}
}

func TestInstallUnitFromAnAppImageStartsTheAppImage(t *testing.T) {
	conf := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", conf)
	t.Setenv("APPIMAGE", "/home/anna/Apps/BombVault.AppImage")
	var out bytes.Buffer
	if code := CLI([]string{"install-unit"}, &out, &out, Tools{}); code != 0 {
		t.Fatalf("install-unit = %d: %s", code, out.String())
	}
	unit, err := os.ReadFile(filepath.Join(conf, "systemd", "user", unitName)) //nolint:gosec // G304: a temp path of this test
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(unit), "ExecStart=/home/anna/Apps/BombVault.AppImage run\n") {
		t.Errorf("unit:\n%s", unit)
	}
}

func TestUninstallUnitSwitchesTheUnitOffAndRemovesIt(t *testing.T) {
	conf := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", conf)
	calls := fakeSystemctl(t, "0")
	var out bytes.Buffer
	if code := CLI([]string{"install-unit"}, &out, &out, Tools{}); code != 0 {
		t.Fatalf("install-unit = %d: %s", code, out.String())
	}
	if code := CLI([]string{"uninstall-unit"}, &out, &out, Tools{}); code != 0 {
		t.Fatalf("uninstall-unit = %d: %s", code, out.String())
	}
	if _, err := os.Stat(filepath.Join(conf, "systemd", "user", unitName)); !os.IsNotExist(err) {
		t.Errorf("the unit is still there: %v", err)
	}
	want := []string{"--user disable --now " + unitName, "--user daemon-reload"}
	if got := calls(); !slices.Equal(got, want) {
		t.Errorf("systemctl calls = %q, want %q", got, want)
	}
}

func TestUninstallUnitWithoutAUnitSucceeds(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	calls := fakeSystemctl(t, "0")
	var out bytes.Buffer
	if code := CLI([]string{"uninstall-unit"}, &out, &out, Tools{}); code != 0 {
		t.Errorf("uninstall-unit = %d: %s", code, out.String())
	}
	if got := calls(); len(got) > 0 {
		t.Errorf("asked systemd about a unit that is not there: %q", got)
	}
}

func TestUninstallUnitKeepsTheUnitWhenSystemdCannotSwitchItOff(t *testing.T) {
	conf := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", conf)
	fakeSystemctl(t, "1")
	var out bytes.Buffer
	if code := CLI([]string{"install-unit"}, &out, &out, Tools{}); code != 0 {
		t.Fatalf("install-unit = %d: %s", code, out.String())
	}
	if code := CLI([]string{"uninstall-unit"}, &out, &out, Tools{}); code == 0 {
		t.Errorf("uninstall-unit = 0 although systemctl failed: %s", out.String())
	}
	if _, err := os.Stat(filepath.Join(conf, "systemd", "user", unitName)); err != nil {
		t.Errorf("the unit went although it may still be switched on: %v", err)
	}
}
