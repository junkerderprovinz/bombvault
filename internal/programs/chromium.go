package programs

import (
	"os"
	"path"
	"path/filepath"
)

// sideProfiles is the folder in which Opera GX runs more profiles, each as a
// browser of its own.
const sideProfiles = "_side_profiles"

// chromiumLocks say who runs the browser. One of them brought back would make
// it think another computer still does.
var chromiumLocks = []string{"SingletonLock", "SingletonCookie", "SingletonSocket", "lockfile"}

// chromiumShared is what the browser makes again for all its profiles.
var chromiumShared = []string{
	"ShaderCache", "GrShaderCache", "GraphiteDawnCache", "GPUPersistentCache",
	"component_crx_cache", "extensions_crx_cache",
	"OptGuideOnDeviceModel", "optimization_guide_model_store",
	"Crashpad", "BrowserMetrics",
}

// chromiumProfile is what it makes again for each one.
var chromiumProfile = []string{
	"Cache", "Media Cache", "Code Cache", "Shared Dictionary",
	"GPUCache", "DawnWebGPUCache", "DawnGraphiteCache",
}

func chromiumExcludes(base string) []string {
	// Its LevelDB stores each have an empty LOCK, which nobody can read on
	// Windows while the browser runs.
	lines := []string{path.Join(base, "**", "LOCK")}
	for _, name := range append(append([]string{}, chromiumLocks...), chromiumShared...) {
		lines = append(lines, path.Join(base, name))
	}
	// Older Opera folders are a profile themselves, and an extension with a
	// store of its own has the caches again.
	for _, profile := range []string{"", "*", "*/Storage/ext/*/*"} {
		for _, name := range chromiumProfile {
			lines = append(lines, path.Join(base, profile, name))
		}
	}
	return lines
}

func (p Program) chromiumOpen() bool {
	if chromiumHeld(p.Dir, p.sandboxed) {
		return true
	}
	side := filepath.Join(p.Dir, sideProfiles)
	entries, err := os.ReadDir(side)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if chromiumHeld(filepath.Join(side, e.Name()), p.sandboxed) {
			return true
		}
	}
	return false
}
