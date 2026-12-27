package desktop

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/godbus/dbus/v5"
)

type portalCall struct {
	on          bool
	commandline []string
}

// inFlatpak has the test run as the app would inside its sandbox. The
// Background portal is a stand-in that notes what it was asked and answers
// with granted and failure.
func inFlatpak(t *testing.T, granted bool, failure error) (home string, asked *[]portalCall) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("FLATPAK_ID", flatpakID)
	t.Setenv("HOME", home)
	// Where the sandbox points it, which the session never reads.
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".var", "app", flatpakID, "config"))
	t.Setenv("HOST_XDG_CONFIG_HOME", "")
	calls := []portalCall{}
	was := background
	background = func(on bool, commandline []string) (bool, error) {
		calls = append(calls, portalCall{on, commandline})
		if failure != nil {
			return false, fmt.Errorf("ask the Background portal: %w", failure)
		}
		return granted && on, nil
	}
	t.Cleanup(func() { background = was })
	return home, &calls
}

func cli(command string) (int, string) {
	var out bytes.Buffer
	code := CLI([]string{command}, &out, &out, Tools{}, true)
	return code, out.String()
}

// entriesBelow lists every autostart entry and unit below home.
func entriesBelow(t *testing.T, home string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(home, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			found = append(found, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

var noBackgroundInterface = dbus.Error{
	Name: "org.freedesktop.DBus.Error.UnknownInterface",
	Body: []any{"No such interface “org.freedesktop.portal.Background” on object at path /org/freedesktop/portal/desktop"},
}

func TestAFlatpakAsksThePortalToStartItInTheTray(t *testing.T) {
	home, asked := inFlatpak(t, true, nil)
	for _, command := range []string{"install-unit", "uninstall-unit"} {
		if code, out := cli(command); code != 0 {
			t.Fatalf("%s = %d: %s", command, code, out)
		}
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	want := []portalCall{{true, []string{filepath.Base(exe), TrayFlag}}, {false, nil}}
	if !slices.EqualFunc(*asked, want, func(a, b portalCall) bool {
		return a.on == b.on && slices.Equal(a.commandline, b.commandline)
	}) {
		t.Errorf("the portal was asked %+v, want %+v", *asked, want)
	}
	if found := entriesBelow(t, home); len(found) > 0 {
		t.Errorf("the app wrote %q beside the portal", found)
	}
}

func TestAFlatpakSaysSoWhenTheDesktopRefusesToStartIt(t *testing.T) {
	inFlatpak(t, false, nil)
	code, out := cli("install-unit")
	if code == 0 || !strings.Contains(out, "did not allow") {
		t.Errorf("install-unit = %d: %q", code, out)
	}
}

func TestWithoutABackgroundPortalAFlatpakWritesItsOwnEntry(t *testing.T) {
	elsewhere := t.TempDir()
	for name, hostConfig := range map[string]string{"in the home folder": "", "where the session keeps its settings": elsewhere} {
		t.Run(name, func(t *testing.T) {
			home, _ := inFlatpak(t, true, noBackgroundInterface)
			t.Setenv("HOST_XDG_CONFIG_HOME", hostConfig)
			dir := hostConfig
			if dir == "" {
				dir = filepath.Join(home, ".config")
			}
			path := filepath.Join(dir, "autostart", flatpakID+".desktop")

			if code, out := cli("install-unit"); code != 0 {
				t.Fatalf("install-unit = %d: %s", code, out)
			}
			entry, err := os.ReadFile(path) //nolint:gosec // G304: a temp path of this test
			if err != nil {
				t.Fatal(err)
			}
			for _, line := range []string{"Exec=flatpak run " + flatpakID + " --tray\n", "X-Flatpak=" + flatpakID + "\n"} {
				if !strings.Contains(string(entry), line) {
					t.Errorf("the entry lacks %q:\n%s", line, entry)
				}
			}
			if code, out := cli("uninstall-unit"); code != 0 {
				t.Fatalf("uninstall-unit = %d: %s", code, out)
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Errorf("the entry is still there: %v", err)
			}
		})
	}
}

func TestAPortalThatFailsLeavesNoEntry(t *testing.T) {
	home, _ := inFlatpak(t, true, dbus.Error{Name: "org.freedesktop.DBus.Error.AccessDenied"})
	if code, out := cli("install-unit"); code == 0 {
		t.Errorf("install-unit = 0 although the portal failed: %s", out)
	}
	if found := entriesBelow(t, home); len(found) > 0 {
		t.Errorf("the app wrote %q behind the portal's back", found)
	}
}

func TestAMissingPortalIsToldApartFromARefusal(t *testing.T) {
	for _, tc := range []struct {
		name    string
		err     error
		missing bool
	}{
		{"no Background interface", noBackgroundInterface, true},
		{"no Background interface on an older GLib", dbus.Error{Name: "org.freedesktop.DBus.Error.UnknownMethod"}, true},
		{"no portal on the bus", dbus.Error{Name: "org.freedesktop.DBus.Error.ServiceUnknown"}, true},
		{"no portal running", dbus.Error{Name: "org.freedesktop.DBus.Error.NameHasNoOwner"}, true},
		{"wrapped", fmt.Errorf("ask the Background portal: %w", noBackgroundInterface), true},
		{"access denied", dbus.Error{Name: "org.freedesktop.DBus.Error.AccessDenied"}, false},
		{"portal failure", dbus.Error{Name: "org.freedesktop.portal.Error.Failed"}, false},
		{"no answer in time", errors.New("the Background portal did not answer"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := portalMissing(tc.err); got != tc.missing {
				t.Errorf("portalMissing(%v) = %v, want %v", tc.err, got, tc.missing)
			}
		})
	}
}

func TestThePortalHearsTheWholeRequest(t *testing.T) {
	on := backgroundOptions(true, []string{"bombvault-desktop", TrayFlag}, "bombvault1")
	if v, ok := on["autostart"].Value().(bool); !ok || !v {
		t.Errorf("autostart = %v", on["autostart"])
	}
	if v, ok := on["commandline"].Value().([]string); !ok || !slices.Equal(v, []string{"bombvault-desktop", TrayFlag}) {
		t.Errorf("commandline = %v", on["commandline"])
	}
	if v, ok := on["handle_token"].Value().(string); !ok || v != "bombvault1" {
		t.Errorf("handle_token = %v", on["handle_token"])
	}

	off := backgroundOptions(false, nil, "bombvault2")
	if v, ok := off["autostart"].Value().(bool); !ok || v {
		t.Errorf("switching off sends autostart = %v", off["autostart"])
	}
	if _, ok := off["commandline"]; ok {
		t.Error("switching off sends a command line the portal has no use for")
	}
}

func TestAFlatpakPointsToTheAppImageForDiskImages(t *testing.T) {
	inFlatpak(t, true, nil)
	code, out := cli("install-imager")
	if code == 0 || !strings.Contains(out, "AppImage") {
		t.Errorf("install-imager = %d: %q", code, out)
	}
}
