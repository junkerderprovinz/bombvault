package desktop

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestInstallUnitStartsBombVaultInTheTrayWhenTheUserSignsIn(t *testing.T) {
	runKey = `Software\BombVaultTestRun`
	t.Cleanup(func() { _ = registry.DeleteKey(registry.CURRENT_USER, runKey) })
	t.Setenv("APPDATA", t.TempDir())

	var out bytes.Buffer
	if code := CLI([]string{"install-unit"}, &out, &out, Tools{}, true); code != 0 {
		t.Fatalf("install-unit = %d: %s", code, out.String())
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		t.Fatalf("no Run key after install-unit: %v (it said %q)", err, out.String())
	}
	defer func() { _ = k.Close() }()
	cmd, _, err := k.GetStringValue(runValue)
	exe, _ := os.Executable()
	if want := `"` + exe + `" ` + TrayFlag; err != nil || cmd != want {
		t.Errorf("Run value = %q, %v, want %q", cmd, err, want)
	}
	if strings.Contains(out.String(), "systemctl") {
		t.Errorf("install-unit speaks of systemd on Windows: %q", out.String())
	}
}

func TestInstallUnitTakesNoRunFlagsOnWindows(t *testing.T) {
	runKey = `Software\BombVaultTestRun`
	t.Cleanup(func() { _ = registry.DeleteKey(registry.CURRENT_USER, runKey) })
	t.Setenv("APPDATA", t.TempDir())
	var out bytes.Buffer
	if code := CLI([]string{"install-unit", "--port", "8765"}, &out, &out, Tools{}, true); code != 2 {
		t.Errorf("install-unit with run flags = %d: %s", code, out.String())
	}
}

func TestUninstallUnitTakesBombVaultOutOfTheSignIn(t *testing.T) {
	runKey = `Software\BombVaultTestRun`
	t.Cleanup(func() { _ = registry.DeleteKey(registry.CURRENT_USER, runKey) })
	t.Setenv("APPDATA", t.TempDir())
	var out bytes.Buffer
	if code := CLI([]string{"install-unit"}, &out, &out, Tools{}, true); code != 0 {
		t.Fatalf("install-unit = %d: %s", code, out.String())
	}
	for range 2 {
		if code := CLI([]string{"uninstall-unit"}, &out, &out, Tools{}, true); code != 0 {
			t.Fatalf("uninstall-unit = %d: %s", code, out.String())
		}
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = k.Close() }()
	if _, _, err := k.GetStringValue(runValue); !errors.Is(err, registry.ErrNotExist) {
		t.Errorf("the Run value is still there: %v", err)
	}
}

func TestUninstallUnitWithoutARunKeySucceeds(t *testing.T) {
	runKey = `Software\BombVaultTestRunMissing`
	t.Setenv("APPDATA", t.TempDir())
	var out bytes.Buffer
	if code := CLI([]string{"uninstall-unit"}, &out, &out, Tools{}, true); code != 0 {
		t.Errorf("uninstall-unit = %d: %s", code, out.String())
	}
}
