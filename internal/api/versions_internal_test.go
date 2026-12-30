package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/parleyport/kit/components"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/lockbox"
)

func printing(outputs map[string]string) versionCommand {
	return func(_ context.Context, tool string) ([]byte, error) {
		out, ok := outputs[filepath.Base(tool)]
		if !ok {
			return nil, errors.New("exec: \"" + tool + "\": executable file not found in $PATH")
		}
		return []byte(out), nil
	}
}

func TestToolVersionsAreReadFromTheVersionCommands(t *testing.T) {
	got := probeToolVersions("restic", "rclone", printing(map[string]string{
		"restic": "restic 0.18.1 compiled with go1.25.1 on linux/amd64\n",
		"rclone": "rclone v1.71.1\n- os/version: alpine 3.22.1 (64 bit)\n- go/version: go1.25.1\n",
	}))
	if got.Restic == nil || *got.Restic != "0.18.1" {
		t.Fatalf("restic = %v, want 0.18.1", got.Restic)
	}
	if got.Rclone == nil || *got.Rclone != "1.71.1" {
		t.Fatalf("rclone = %v, want 1.71.1", got.Rclone)
	}
}

func TestToolWithAFailingProbeIsUnknown(t *testing.T) {
	got := probeToolVersions("restic", "rclone", printing(map[string]string{
		"restic": "restic 0.18.1 compiled with go1.25.1 on linux/amd64\n",
	}))
	if got.Rclone != nil {
		t.Fatalf("rclone = %q although its command failed", *got.Rclone)
	}
	if got.Restic == nil {
		t.Fatal("a missing rclone took restic's version with it")
	}

	got = probeToolVersions("restic", "rclone", printing(map[string]string{"restic": "usage: restic [command]\n", "rclone": ""}))
	if got.Restic != nil || got.Rclone != nil {
		t.Fatalf("output without a version number = %v / %v, want both unknown", got.Restic, got.Rclone)
	}
}

func TestVersionsPayload(t *testing.T) {
	probed, running, linked := toolVersions, Version, linkedLibraries
	t.Cleanup(func() { toolVersions, Version, linkedLibraries = probed, running, linked })
	Version = "v10.0.0"
	linkedLibraries = func() []components.Component { return nil }
	toolVersions = func(_, _ string) ComponentVersions {
		return probeToolVersions("restic", "rclone", printing(map[string]string{"restic": "restic 0.18.1 compiled with go1.25.1 on linux/amd64\n"}))
	}

	rec := httptest.NewRecorder()
	(&Handler{}).handleVersions(rec, httptest.NewRequest(http.MethodGet, "/api/versions", nil))

	want := `{"ok":true,"versions":{"bombvault":"v10.0.0","restic":"0.18.1","rclone":null}}`
	if got := strings.TrimSpace(rec.Body.String()); got != want {
		t.Fatalf("payload = %s\nwant      %s", got, want)
	}
}

func TestTheVersionsNameTheLibrariesTheBuildLinks(t *testing.T) {
	probed := toolVersions
	t.Cleanup(func() { toolVersions = probed })
	toolVersions = func(_, _ string) ComponentVersions { return probeToolVersions("restic", "rclone", printing(nil)) }

	rec := httptest.NewRecorder()
	(&Handler{}).handleVersions(rec, httptest.NewRequest(http.MethodGet, "/api/versions", nil))

	var got struct {
		Versions struct {
			Libraries []struct {
				Name       string `json:"name"`
				Version    string `json:"version"`
				RepoURL    string `json:"repoUrl"`
				LicenseURL string `json:"licenseUrl"`
			} `json:"libraries"`
		} `json:"versions"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, l := range got.Versions.Libraries {
		names = append(names, l.Name)
		if !strings.HasPrefix(l.Version, "v") || l.RepoURL == "" || l.LicenseURL == "" {
			t.Errorf("%s = %+v, want a version from go.mod, a repository and a licence", l.Name, l)
		}
	}
	if strings.Join(names, ",") != "Yggdrasil,age,ParleyPort" {
		t.Fatalf("libraries = %v, want Yggdrasil, age and ParleyPort", names)
	}
}

func TestTheVersionsNameTheInstallerOnlyWhereTheAppComesInOne(t *testing.T) {
	probed, linked, installer := toolVersions, linkedLibraries, Installer
	t.Cleanup(func() { toolVersions, linkedLibraries, Installer = probed, linked, installer })
	toolVersions = func(_, _ string) ComponentVersions { return ComponentVersions{} }
	linkedLibraries = func() []components.Component { return nil }

	for version, want := range map[string]bool{"v1.3.5": true, "": false} {
		Installer = version
		rec := httptest.NewRecorder()
		(&Handler{}).handleVersions(rec, httptest.NewRequest(http.MethodGet, "/api/versions", nil))
		if got := strings.Contains(rec.Body.String(), `"installer"`); got != want {
			t.Errorf("installer %q: %s", version, rec.Body.String())
		}
	}
}

func TestTheVersionsNameWinFspOnlyWhereTheInstallerBringsIt(t *testing.T) {
	probed, linked, winfsp := toolVersions, linkedLibraries, WinFsp
	t.Cleanup(func() { toolVersions, linkedLibraries, WinFsp = probed, linked, winfsp })
	toolVersions = func(_, _ string) ComponentVersions { return ComponentVersions{} }
	linkedLibraries = func() []components.Component { return nil }

	for version, want := range map[string]bool{"2.2": true, "": false} {
		WinFsp = version
		rec := httptest.NewRecorder()
		(&Handler{}).handleVersions(rec, httptest.NewRequest(http.MethodGet, "/api/versions", nil))
		if got := strings.Contains(rec.Body.String(), `"winfsp"`); got != want {
			t.Errorf("WinFsp %q: %s", version, rec.Body.String())
		}
	}
}

func TestTheVersionsNameAdiantumWhereItEncryptsTheDatabase(t *testing.T) {
	probed, linked := toolVersions, linkedLibraries
	t.Cleanup(func() { toolVersions, linkedLibraries = probed, linked })
	toolVersions = func(_, _ string) ComponentVersions { return ComponentVersions{} }
	linkedLibraries = func() []components.Component { return nil }

	open := func(envOnly bool) *lockbox.Box {
		box, err := lockbox.Open(t.TempDir(), lockbox.Options{EnvKey: strings.Repeat("ab", 32), EnvOnly: envOnly})
		if err != nil {
			t.Fatal(err)
		}
		return box
	}
	for name, box := range map[string]*lockbox.Box{"server": open(false), "phone": open(true), "desktop": nil} {
		rec := httptest.NewRecorder()
		(&Handler{cfg: config.Config{Box: box}}).handleVersions(rec, httptest.NewRequest(http.MethodGet, "/api/versions", nil))
		if named := strings.Contains(rec.Body.String(), `"name":"Adiantum","version":"v`); named != (box != nil) {
			t.Errorf("%s: %s", name, rec.Body.String())
		}
	}
}

func TestToolVersionsAreAskedOfTheConfiguredPrograms(t *testing.T) {
	var started []string
	run := func(_ context.Context, tool string) ([]byte, error) {
		started = append(started, tool)
		return []byte("restic 0.18.1 compiled\nrclone v1.76.1\n"), nil
	}
	probeToolVersions("/lib/librestic.so", "/lib/librclone.so", run)
	if len(started) != 2 || started[0] != "/lib/librestic.so" || started[1] != "/lib/librclone.so" {
		t.Fatalf("started %v, want the two configured programs", started)
	}
}

func TestToolsWithoutAConfiguredPathAreAskedByName(t *testing.T) {
	var started []string
	run := func(_ context.Context, tool string) ([]byte, error) {
		started = append(started, tool)
		return nil, errors.New("not here")
	}
	probeToolVersions("", "", run)
	if len(started) != 2 || started[0] != "restic" || started[1] != "rclone" {
		t.Fatalf("started %v, want restic and rclone by name", started)
	}
}
