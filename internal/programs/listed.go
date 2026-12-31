package programs

import (
	_ "embed"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// The list is Mackup's (GPL-3.0). mackup/update.mjs refreshes it.
//
//go:embed mackup/list.json
var mackupList []byte

// listEntry is a program and the files it keeps its settings in, relative to
// the home folder and to the XDG config folder.
type listEntry struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Home   []string `json:"home"`
	Config []string `json:"config"`
}

var mackup = sync.OnceValue(func() []listEntry {
	var list struct {
		Programs []listEntry `json:"programs"`
	}
	if err := json.Unmarshal(mackupList, &list); err != nil {
		panic("programs: the list of Mackup does not parse: " + err.Error())
	}
	return list.Programs
})

// notAlone are the folders more than one program works with, or the system
// itself.
var notAlone = []string{
	".aws", ".azure", ".fonts", ".mackup", ".macosx", ".ssh", ".gnupg", ".config", ".local", ".cache", ".var",
	".dbus", ".docker", ".gnome", ".icons", ".java", ".kde", ".kube", ".pki", ".themes",
	"applications", "autostart", "backgrounds", "dconf", "flatpak", "fonts", "gnome", "icons", "kde", "keyrings", "mime", "pulse", "sounds",
	"systemd", "themes", "trash", "wallpapers",
	"containers", "deepin", "fontconfig", "cameraraw", "premiumsoft cybertech", "many tricks", "developer",
}

// listID starts the ID of a program of the list.
const listID = "list:"

// vendors are the folders a company keeps one folder per program in.
var vendors = []string{"adobe", "bravesoftware", "google", "jesseduffield", "jetbrains", "linotype", "microsoft", "mysql", "the omni group", "vandyke"}

// place is a folder of the list: rel below root.
type place struct{ root, rel string }

// folderOf is the folder that belongs to the program alone which holds the
// listed file. Below the config folders every program has one, so it counts
// even where the list names only files in it. A folder directly in the home
// counts only when the list names all of it, since the likes of ~/.ssh and
// ~/.cargo hold much more than a program's settings.
func (s system) folderOf(root, file string) (place, bool) {
	parts := strings.Split(path.Clean(file), "/")
	if !filepath.IsLocal(file) || strings.ContainsAny(file, `*?[\`) {
		return place{}, false
	}
	whole := false
	switch {
	case root == s.config:
	case s.goos == "darwin" && under(parts, "Library", "Application Support"):
		root, parts = filepath.Join(root, "Library", "Application Support"), parts[2:]
	case s.goos == "darwin" && under(parts, "Library", "Preferences"):
		root, parts, whole = filepath.Join(root, "Library", "Preferences"), parts[2:], true
	case under(parts, ".local", "share"):
		root, parts = s.share, parts[2:]
	case under(parts, ".config"):
		root, parts = s.config, parts[1:]
	case strings.HasPrefix(parts[0], "."):
		whole = true
	default:
		return place{}, false
	}
	depth := 1
	if slices.Contains(vendors, strings.ToLower(parts[0])) {
		depth = 2
	}
	if len(parts) < depth || (whole && len(parts) > depth) {
		return place{}, false
	}
	own := parts[:depth]
	if slices.ContainsFunc(own, func(name string) bool { return slices.Contains(notAlone, strings.ToLower(name)) }) {
		return place{}, false
	}
	return place{root, filepath.Join(own...)}, true
}

// under reports whether parts go on below the given folders.
func under(parts []string, folders ...string) bool {
	return len(parts) > len(folders) && slices.Equal(parts[:len(folders)], folders)
}

// claims are the folders of an entry, in the order of the list.
func (s system) claims(e listEntry) []place {
	var out []place
	add := func(root string, files []string) {
		for _, file := range files {
			if p, ok := s.folderOf(root, file); ok && !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	add(s.config, e.Config)
	add(s.home, e.Home)
	return out
}

// listed are the programs of the list that have a folder of their own here.
func (s system) listed(launchers []launcher) []Program { return s.fromList(mackup(), launchers) }

func (s system) fromList(list []listEntry, launchers []launcher) []Program {
	claimed := map[place][]listEntry{}
	for _, e := range list {
		for _, p := range s.claims(e) {
			claimed[p] = append(claimed[p], e)
		}
	}
	var found []Program
	for _, e := range list {
		var dirs []string
		for _, p := range s.claims(e) {
			if len(claimed[p]) > 1 && !named(e, p) {
				continue
			}
			if dir, ok := s.ownFolder(p.root, p.rel); ok {
				dirs = append(dirs, dir)
			}
		}
		if len(dirs) == 0 {
			continue
		}
		// The list goes from the older to the newer folder of a program.
		dir := dirs[len(dirs)-1]
		found = append(found, Program{
			ID: listID + e.ID, Name: shown(e.Name), Dir: dir,
			also:     s.listedElsewhere(e, dir),
			IconFile: s.listedIcon(e, filepath.Base(dir), launchers),
		})
	}
	return found
}

// named reports whether the folder is called like the entry, which decides
// between two that name it.
func named(e listEntry, p place) bool {
	base := filepath.Base(p.rel)
	return fold(base) == fold(e.Name) || fold(strings.TrimPrefix(path.Ext(base), ".")) == fold(e.Name)
}

// listedElsewhere are the files of the entry that exist outside dir.
func (s system) listedElsewhere(e listEntry, dir string) []string {
	var out []string
	add := func(root string, files []string) {
		for _, file := range files {
			if !filepath.IsLocal(file) || (s.goos != "darwin" && strings.HasPrefix(file, "Library/")) {
				continue
			}
			full := filepath.Join(root, filepath.FromSlash(file))
			behind, err := filepath.EvalSymlinks(full)
			if err != nil || s.within(dir, behind) || slices.Contains(out, full) {
				continue
			}
			if _, err := os.Lstat(full); err == nil {
				out = append(out, full)
			}
		}
	}
	add(s.config, e.Config)
	add(s.home, e.Home)
	return out
}

func (s system) listedIcon(e listEntry, folder string, launchers []launcher) IconFile {
	if s.goos == "darwin" {
		return s.bundleIcon(e.Name)
	}
	for _, name := range []string{e.Name, e.ID, folder} {
		for _, l := range launchers {
			if l.called(name) {
				return s.launcherIcon(l)
			}
		}
	}
	return IconFile{}
}
