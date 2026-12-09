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

// managerRuns has systemctl --user find a user manager to talk to.
func managerRuns(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "systemd"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "systemd", "private"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_RUNTIME_DIR", dir)
}

func TestInstallUnitFromAnAppImageStartsTheAppImage(t *testing.T) {
	conf := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", conf)
	t.Setenv("APPIMAGE", "/home/anna/Apps/BombVault.AppImage")
	var out bytes.Buffer
	if code := CLI([]string{"install-unit"}, &out, &out, Tools{}, false); code != 0 {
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
	managerRuns(t)
	conf := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", conf)
	calls := fakeSystemctl(t, "0")
	var out bytes.Buffer
	if code := CLI([]string{"install-unit"}, &out, &out, Tools{}, false); code != 0 {
		t.Fatalf("install-unit = %d: %s", code, out.String())
	}
	if code := CLI([]string{"uninstall-unit"}, &out, &out, Tools{}, false); code != 0 {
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
	if code := CLI([]string{"uninstall-unit"}, &out, &out, Tools{}, false); code != 0 {
		t.Errorf("uninstall-unit = %d: %s", code, out.String())
	}
	if got := calls(); len(got) > 0 {
		t.Errorf("asked systemd about a unit that is not there: %q", got)
	}
}

func TestUninstallUnitKeepsTheUnitWhenSystemdCannotSwitchItOff(t *testing.T) {
	managerRuns(t)
	conf := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", conf)
	fakeSystemctl(t, "1")
	var out bytes.Buffer
	if code := CLI([]string{"install-unit"}, &out, &out, Tools{}, false); code != 0 {
		t.Fatalf("install-unit = %d: %s", code, out.String())
	}
	if code := CLI([]string{"uninstall-unit"}, &out, &out, Tools{}, false); code == 0 {
		t.Errorf("uninstall-unit = 0 although systemctl failed: %s", out.String())
	}
	if _, err := os.Stat(filepath.Join(conf, "systemd", "user", unitName)); err != nil {
		t.Errorf("the unit went although it may still be switched on: %v", err)
	}
}

func TestInstallUnitInTheAppStartsItInTheTrayAtLogin(t *testing.T) {
	conf := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", conf)
	t.Setenv("XDG_RUNTIME_DIR", "")
	t.Setenv("APPIMAGE", "/home/anna/Apps/BombVault.AppImage")
	var out bytes.Buffer
	if code := CLI([]string{"install-unit"}, &out, &out, Tools{}, true); code != 0 {
		t.Fatalf("install-unit = %d: %s", code, out.String())
	}
	entry, err := os.ReadFile(filepath.Join(conf, "autostart", autostartName)) //nolint:gosec // G304: a temp path of this test
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(entry), "Exec=/home/anna/Apps/BombVault.AppImage --tray\n") {
		t.Errorf("entry:\n%s", entry)
	}
	if _, err := os.Stat(filepath.Join(conf, "systemd", "user", unitName)); !os.IsNotExist(err) {
		t.Errorf("the app wrote a unit that runs without its window: %v", err)
	}
}

func TestInstallUnitInTheAppTakesAnEarlierUnitOff(t *testing.T) {
	conf := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", conf)
	t.Setenv("XDG_RUNTIME_DIR", "")
	var out bytes.Buffer
	if code := CLI([]string{"install-unit"}, &out, &out, Tools{}, false); code != 0 {
		t.Fatalf("install-unit = %d: %s", code, out.String())
	}
	if code := CLI([]string{"install-unit"}, &out, &out, Tools{}, true); code != 0 {
		t.Fatalf("install-unit in the app = %d: %s", code, out.String())
	}
	if _, err := os.Stat(filepath.Join(conf, "systemd", "user", unitName)); !os.IsNotExist(err) {
		t.Errorf("the unit would start a second instance beside the app: %v", err)
	}
}

func TestUninstallUnitRemovesTheAutostartEntry(t *testing.T) {
	conf := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", conf)
	t.Setenv("XDG_RUNTIME_DIR", "")
	var out bytes.Buffer
	if code := CLI([]string{"install-unit"}, &out, &out, Tools{}, true); code != 0 {
		t.Fatalf("install-unit = %d: %s", code, out.String())
	}
	if code := CLI([]string{"uninstall-unit"}, &out, &out, Tools{}, true); code != 0 {
		t.Fatalf("uninstall-unit = %d: %s", code, out.String())
	}
	if _, err := os.Stat(filepath.Join(conf, "autostart", autostartName)); !os.IsNotExist(err) {
		t.Errorf("the autostart entry is still there: %v", err)
	}
}

func TestUninstallUnitWithoutAUserManagerRemovesTheUnitAndItsLink(t *testing.T) {
	conf := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", conf)
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	calls := fakeSystemctl(t, "1")
	var out bytes.Buffer
	if code := CLI([]string{"install-unit"}, &out, &out, Tools{}, false); code != 0 {
		t.Fatalf("install-unit = %d: %s", code, out.String())
	}
	link := filepath.Join(conf, "systemd", "user", "default.target.wants", unitName)
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil { //nolint:gosec // G301: as systemd lays it out
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(conf, "systemd", "user", unitName), link); err != nil {
		t.Fatal(err)
	}
	if code := CLI([]string{"uninstall-unit"}, &out, &out, Tools{}, false); code != 0 {
		t.Fatalf("uninstall-unit = %d: %s", code, out.String())
	}
	for _, p := range []string{filepath.Join(conf, "systemd", "user", unitName), link} {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Errorf("%s is still there: %v", p, err)
		}
	}
	if got := calls(); len(got) > 0 {
		t.Errorf("asked a systemd that does not run: %q", got)
	}
}
