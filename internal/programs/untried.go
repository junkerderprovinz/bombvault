package programs

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// untried lists the programs found by their name or in a list. A program that
// has a place of its own above is left to that one.
func (s system) untried() []Program {
	var found []Program
	switch s.goos {
	case "windows":
		found = slices.Concat(s.installed(), s.storeApps())
	case "darwin":
		found = s.listed(nil)
		found = append(found, s.beside(found, s.apps())...)
	default:
		launchers := s.launchers()
		found = s.listed(launchers)
		found = slices.Concat(found, s.beside(found, s.launched(launchers)), s.flatpaks(launchers), s.snaps(launchers))
	}
	names := map[string]int{}
	for i := range found {
		found[i].Group, found[i].goos, found[i].family = Other, s.goos, untried
		names[found[i].Name]++
	}
	// Most of what comes from the Store comes from nowhere else, so only a
	// second program of the same name needs telling apart.
	for i, p := range found {
		if strings.HasPrefix(p.ID, storeID) && names[p.Name] > 1 {
			found[i].Name += " Store"
		}
	}
	return found
}

// ownFolder is the folder rel leads to below root, with the links on the way
// to root followed. A folder that is a link itself, or lies behind one, is
// none: a restore would move whatever it points to.
func (s system) ownFolder(root, rel string) (string, bool) {
	if !filepath.IsLocal(rel) || filepath.Clean(rel) != rel || rel == "." {
		return "", false
	}
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", false
	}
	dir := filepath.Join(root, rel)
	behind, err := filepath.EvalSymlinks(dir)
	if err != nil || !s.sameFolder(dir, behind) || !holdsSomething(dir) {
		return "", false
	}
	return behind, !s.tried(behind)
}

// oneName reports whether name is that of a single file or folder.
func oneName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, `/\:`)
}

func holdsSomething(dir string) bool {
	f, err := os.Open(dir) //nolint:gosec // G304: a folder of the user's own home
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	names, _ := f.Readdirnames(1)
	return len(names) > 0
}

// tried reports whether dir holds the folder of a tried program or lies in it.
func (s system) tried(dir string) bool {
	return slices.ContainsFunc(s.places(), func(p Program) bool {
		return s.within(dir, p.Dir) || s.within(p.Dir, dir)
	})
}

// within reports whether dir is parent or lies in it.
func (s system) within(parent, dir string) bool {
	if parent == "" || dir == "" {
		return false
	}
	parent, dir = filepath.Clean(parent), filepath.Clean(dir)
	if s.goos == "windows" {
		parent, dir = strings.ToLower(parent), strings.ToLower(dir)
	}
	rel, err := filepath.Rel(parent, dir)
	return err == nil && filepath.IsLocal(rel)
}

// fold is a name without what differs between its spellings, so "OBS Studio"
// and "obs-studio" are the same.
func fold(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, name)
}

// words are the folded words of a name.
func words(name string) []string {
	return strings.FieldsFunc(strings.ToLower(name), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// shown is a name from outside without the characters nobody can see, cut to
// what fits a tile.
func shown(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, strings.TrimSpace(name))
	if runes := []rune(name); len(runes) > 80 {
		name = string(runes[:80])
	}
	return name
}

// caches are the folders that hold a cache whichever program made them.
var caches = []string{"Cache", "cache", "Caches", ".cache"}

// chromiumCaches are those of a Chromium in the program, which has them again
// for each of its profiles.
var chromiumCaches = []string{"Cache", "Code Cache", "GPUCache", "DawnCache", "DawnGraphiteCache", "DawnWebGPUCache", "GrShaderCache", "ShaderCache"}

// cacheRoots are the places below a program's folder that hold a cache of
// their own. The deeper ones are where a sandbox puts the folders a program
// has directly in the home elsewhere.
var cacheRoots = []string{".", "config/*", "*/.config/*", "LocalCache/Roaming/*", "LocalCache/Local/*"}

// cacheExcludes leaves out caches and the locks of a Chromium alone, since
// nobody knows what else an untried program could make again.
func cacheExcludes(dir string) []string {
	base := filepath.Base(dir)
	// restic would read these as a pattern of its own.
	if dir == "" || strings.ContainsAny(base, `*?[\`) {
		return nil
	}
	var lines []string
	add := func(elem ...string) {
		if line := path.Join(append([]string{base}, elem...)...); !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	for _, name := range caches {
		add(name)
	}
	below := os.DirFS(dir)
	// A Snap has a cache per revision, and a Store app the one of its web view.
	for _, sandbox := range []string{"*/.cache", "AC/INetCache"} {
		if found, err := fs.Glob(below, sandbox); err == nil && len(found) > 0 {
			add(sandbox)
		}
	}
	for _, root := range cacheRoots {
		chromium := false
		for _, profile := range []string{"", "*", "Partitions/*"} {
			if !hasChromium(below, path.Join(root, profile)) {
				continue
			}
			chromium = true
			for _, name := range chromiumCaches {
				add(root, profile, name)
			}
		}
		if chromium {
			for _, name := range chromiumLocks {
				add(root, name)
			}
		}
	}
	return lines
}

func hasChromium(dir fs.FS, at string) bool {
	return slices.ContainsFunc([]string{"Code Cache", "GPUCache"}, func(name string) bool {
		found, err := fs.Glob(dir, path.Join(at, name))
		return err == nil && len(found) > 0
	})
}
