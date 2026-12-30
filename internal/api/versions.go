package api

import (
	"cmp"
	"context"
	"log"
	"net/http"
	"os/exec"
	"regexp"
	"runtime/debug"
	"sync"
	"time"

	"github.com/junkerderprovinz/parleyport/kit/components"

	"github.com/junkerderprovinz/bombvault/internal/nowindow"
)

// ComponentVersions are the versions the Info page lists: BombVault's own, the
// two tools it ships with, the libraries it links, and on Windows its installer
// and WinFsp. A tool whose probe failed is null.
type ComponentVersions struct {
	BombVault string                 `json:"bombvault"`
	Restic    *string                `json:"restic"`
	Rclone    *string                `json:"rclone"`
	Libraries []components.Component `json:"libraries,omitempty"`
	Installer string                 `json:"installer,omitempty"`
	WinFsp    string                 `json:"winfsp,omitempty"`
}

// Installer is the PommelPorter release of the installer the app comes in,
// which desktop/build.mjs sets where there is one.
var Installer string

// WinFsp is the WinFsp release the Windows installer carries, which
// desktop/build.mjs sets where there is one.
var WinFsp string

// linkedLibraries names Yggdrasil, age and ParleyPort with the versions this
// build links.
var linkedLibraries = func() []components.Component {
	return append(components.List(), linkedModule("github.com/junkerderprovinz/parleyport", components.Component{
		Name:       "ParleyPort",
		RepoURL:    "https://github.com/junkerderprovinz/parleyport",
		License:    "AGPL-3.0",
		LicenseURL: "https://github.com/junkerderprovinz/parleyport/blob/main/LICENSE",
	})...)
}

// linkedAdiantum names the cipher of the database.
func linkedAdiantum() []components.Component {
	return linkedModule("lukechampine.com/adiantum", components.Component{
		Name:       "Adiantum",
		RepoURL:    "https://github.com/lukechampine/adiantum",
		License:    "MIT",
		LicenseURL: "https://github.com/lukechampine/adiantum/blob/master/LICENSE",
	})
}

// linkedModule is c with the version of the module at path, for one the kit's
// list leaves out. It is empty for a build without module information.
func linkedModule(path string, c components.Component) []components.Component {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return nil
	}
	for _, dep := range info.Deps {
		if dep.Path == path {
			c.Version, c.Build = dep.Version, dep.Version
			return []components.Component{c}
		}
	}
	return nil
}

// toolVersionTimeout bounds one version command, so a binary that hangs cannot
// hold the page.
const toolVersionTimeout = 5 * time.Second

var (
	resticVersionRe = regexp.MustCompile(`^restic (\d+(?:\.\d+)+\S*)`)
	rcloneVersionRe = regexp.MustCompile(`^rclone v(\d+(?:\.\d+)+\S*)`)
)

// versionCommand runs the version command of one program and returns what it
// printed.
type versionCommand func(ctx context.Context, program string) ([]byte, error)

func runVersionCommand(ctx context.Context, program string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, program, "version") //nolint:gosec // G204: the configured restic or rclone program
	nowindow.Hide(cmd)
	return cmd.Output()
}

var (
	toolVersionsOnce  sync.Once
	toolVersionsCache ComponentVersions
)

// toolVersions reads the versions of the restic and rclone programs once and
// keeps them: both ship with the app and cannot change under a running
// process. A program without a configured path is looked up by name.
var toolVersions = func(restic, rclone string) ComponentVersions {
	toolVersionsOnce.Do(func() {
		toolVersionsCache = probeToolVersions(restic, rclone, runVersionCommand)
	})
	return toolVersionsCache
}

func probeToolVersions(restic, rclone string, run versionCommand) ComponentVersions {
	return ComponentVersions{
		Restic: probeToolVersion(run, "restic", cmp.Or(restic, "restic"), resticVersionRe),
		Rclone: probeToolVersion(run, "rclone", cmp.Or(rclone, "rclone"), rcloneVersionRe),
	}
}

func probeToolVersion(run versionCommand, tool, program string, pattern *regexp.Regexp) *string {
	ctx, cancel := context.WithTimeout(context.Background(), toolVersionTimeout)
	defer cancel()
	out, err := run(ctx, program)
	if err != nil {
		log.Printf("versions: %s version: %v", tool, err)
		return nil
	}
	m := pattern.FindSubmatch(out)
	if m == nil {
		log.Printf("versions: %s version printed no version number", tool)
		return nil
	}
	version := string(m[1])
	return &version
}

func (h *Handler) handleVersions(w http.ResponseWriter, _ *http.Request) {
	versions := toolVersions(h.cfg.ResticBinary, h.cfg.RcloneBinary)
	versions.BombVault = Version
	versions.Libraries = linkedLibraries()
	versions.Installer = Installer
	versions.WinFsp = WinFsp
	// The desktop app links the cipher too, but keeps its database in the clear.
	if h.cfg.Box != nil {
		versions.Libraries = append(versions.Libraries, linkedAdiantum()...)
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"versions": versions}))
}
