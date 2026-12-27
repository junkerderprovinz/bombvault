package flatpak

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The Flatpak builds offline from the lists in flatpak/, so a dependency bumped
// without node flatpak/update-sources.mjs only fails once a release builds the
// Flatpak. These tests catch it on the commit that bumps it.

func repoFile(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(name)))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return raw
}

func sourceURLs(t *testing.T, lists ...string) map[string]bool {
	t.Helper()
	urls := map[string]bool{}
	for _, name := range lists {
		var sources []struct {
			URL string `json:"url"`
		}
		if err := json.Unmarshal(repoFile(t, "flatpak/"+name), &sources); err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, s := range sources {
			urls[s.URL] = true
		}
	}
	return urls
}

// escapeModule spells a module path as the module proxy does, with every
// upper-case letter as an exclamation mark and its lower-case form.
func escapeModule(path string) string {
	var b strings.Builder
	for _, r := range path {
		if r >= 'A' && r <= 'Z' {
			b.WriteByte('!')
			r += 'a' - 'A'
		}
		b.WriteRune(r)
	}
	return b.String()
}

var (
	requireLine = regexp.MustCompile(`^(?:require\s+)?([^\s()]+)\s+(v[^\s]+)(?:\s+// indirect)?$`)
	proxyFile   = regexp.MustCompile(`^https://proxy\.golang\.org/(.+)/@v/([^/]+)\.(?:mod|zip)$`)
)

// A module only Windows or macOS needs never reaches the Linux build, so only a
// module the sources hold at another version than go.mod asks for is stale.
func TestEveryModuleTheFlatpakFetchesIsAtTheVersionTheDesktopRequires(t *testing.T) {
	held := map[string]map[string]bool{}
	for url := range sourceURLs(t, "go-sources.json") {
		if m := proxyFile.FindStringSubmatch(url); m != nil {
			if held[m[1]] == nil {
				held[m[1]] = map[string]bool{}
			}
			held[m[1]][m[2]] = true
		}
	}
	inRequire := false
	for line := range strings.Lines(string(repoFile(t, "desktop/go.mod"))) {
		line = strings.TrimSpace(line)
		switch {
		case line == "require (":
			inRequire = true
			continue
		case line == ")":
			inRequire = false
			continue
		case !inRequire && !strings.HasPrefix(line, "require "):
			continue
		}
		m := requireLine.FindStringSubmatch(line)
		if m == nil || m[1] == "github.com/junkerderprovinz/bombvault" {
			continue
		}
		versions := held[escapeModule(m[1])]
		if versions != nil && !versions[m[2]] {
			t.Errorf("flatpak/go-sources.json holds %s at another version than %s; run node flatpak/update-sources.mjs", m[1], m[2])
		}
	}
}

func TestThePinnedToolsAreInTheFlatpakSources(t *testing.T) {
	urls := sourceURLs(t, "go-sources.json", "tool-sources.json", "node-sources.json")
	for _, tool := range []struct{ pinnedIn, pattern, url string }{
		{"Dockerfile", `ARG RESTIC_VERSION=(\S+)`, "https://proxy.golang.org/github.com/restic/restic/@v/v%s.zip"},
		{"Dockerfile", `ARG RCLONE_VERSION=(\S+)`, "https://proxy.golang.org/github.com/rclone/rclone/@v/v%s.zip"},
		{"scripts/fetch-tool.sh", `(?m)^xnet=v(\S+)`, "https://proxy.golang.org/golang.org/x/net/@v/v%s.zip"},
		{".github/workflows/desktop.yml", `@resvg/resvg-js@(\S+)`, "https://registry.npmjs.org/@resvg/resvg-js/-/resvg-js-%s.tgz"},
	} {
		m := regexp.MustCompile(tool.pattern).FindSubmatch(repoFile(t, tool.pinnedIn))
		if m == nil {
			t.Errorf("%s has nothing that matches %s", tool.pinnedIn, tool.pattern)
			continue
		}
		if url := fmt.Sprintf(tool.url, m[1]); !urls[url] {
			t.Errorf("%s, as %s pins it, is not in the Flatpak's sources; run node flatpak/update-sources.mjs", url, tool.pinnedIn)
		}
	}
}

func TestEveryPackageTheWebLocksIsInTheFlatpakSources(t *testing.T) {
	var lock struct {
		Packages map[string]struct {
			Resolved string `json:"resolved"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(repoFile(t, "web/package-lock.json"), &lock); err != nil {
		t.Fatalf("parse package-lock.json: %v", err)
	}
	urls := sourceURLs(t, "node-sources.json")
	for name, p := range lock.Packages {
		if strings.HasPrefix(p.Resolved, "https:") && !urls[p.Resolved] {
			t.Errorf("%s (%s) is not in flatpak/node-sources.json; run node flatpak/update-sources.mjs", name, p.Resolved)
		}
	}
}
