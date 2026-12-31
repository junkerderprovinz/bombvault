package programs

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// goesBy takes a name or an ID such as org.gnome.Music for the program: all
// of it, its last part, and the last two, as in "gnome-music". Its maker chose
// it for this one program, so only a short one needs a second sign.
func (c *candidate) goesBy(id string) {
	parts := strings.Split(id, ".")
	last := parts[len(parts)-1]
	names := []string{id, last}
	if len(parts) > 1 {
		names = append(names, parts[len(parts)-2]+last)
	}
	for _, name := range names {
		c.hint(words(c.plain), name)
		name = fold(name)
		if len([]rune(name)) > 3 && !slices.Contains(common, name) && !slices.Contains(c.hints, name) {
			c.hints = append(c.hints, name)
		}
	}
}

// candidateWith is a program known by its name and an ID, the middle of which
// is its maker.
func candidateWith(name, id string) candidate {
	e := uninstallEntry{name: name}
	if parts := strings.Split(id, "."); len(parts) > 2 {
		e.publisher = parts[1]
	}
	c := candidateOf(e)
	c.goesBy(id)
	return c
}

// ownPlaces are where a Linux or a Mac program keeps its folder. Directly in
// the home only a hidden one counts, since the others are the person's.
func (s system) ownPlaces() []searched {
	roots := []string{s.config, s.share, s.home}
	if s.goos == "darwin" {
		library := filepath.Join(s.home, "Library")
		roots = []string{filepath.Join(library, "Application Support"), filepath.Join(library, "Preferences")}
	}
	var out []searched
	for _, root := range roots {
		names := slices.DeleteFunc(folderNames(root), func(name string) bool {
			return slices.Contains(notAlone, strings.ToLower(name)) || (root == s.home && !strings.HasPrefix(name, "."))
		})
		out = append(out, searched{root, names})
	}
	return out
}

// beside are the programs the list does not have already. One without a folder
// is left out when it is a part of another, as "LibreOffice Writer" is.
func (s system) beside(listed []Program, programs []candidate) []Program {
	programs = slices.DeleteFunc(programs, func(c candidate) bool { return slices.ContainsFunc(listed, c.is) })
	found := s.withFolders(programs, s.ownPlaces(), func(c candidate) bool { return !c.quiet })
	all := slices.Concat(listed, found)
	return slices.DeleteFunc(found, func(p Program) bool {
		if p.Dir == "" {
			return slices.ContainsFunc(all, func(whole Program) bool {
				return strings.HasPrefix(strings.ToLower(p.Name), strings.ToLower(whole.Name)+" ")
			})
		}
		return slices.ContainsFunc(listed, func(l Program) bool {
			return slices.ContainsFunc(append([]string{l.Dir}, l.also...), func(dir string) bool {
				return s.within(dir, p.Dir) || s.within(p.Dir, dir)
			})
		})
	})
}

// is reports whether the listed program is this one, by its name, its ID in
// the list or its folder.
func (c candidate) is(p Program) bool {
	return slices.ContainsFunc([]string{p.Name, strings.TrimPrefix(p.ID, listID), filepath.Base(p.Dir)}, func(name string) bool {
		name = fold(name)
		return name == c.full || slices.Contains(c.hints, name)
	})
}

// The categories of a launcher that tell the tools of a desktop from the
// programs people work with.
var (
	// desktops are those of what is made for one desktop and mostly comes along
	// with it.
	desktops = []string{"GNOME", "KDE", "XFCE", "MATE", "LXQt", "LXDE", "Unity", "DDE", "X-XFCE", "X-MATE", "X-Cinnamon", "X-Pantheon"}
	upkeep   = []string{"Settings", "DesktopSettings", "PackageManager", "TerminalEmulator", "FileManager", "Documentation"}
	// work stands next to System in the likes of VirtualBox.
	work = []string{"AudioVideo", "Audio", "Video", "Development", "Education", "Emulator", "Game", "Graphics", "Network", "Office", "Science"}
)

func (l launcher) in(categories ...string) bool {
	return slices.ContainsFunc(l.categories, func(c string) bool { return slices.Contains(categories, c) })
}

// tool reports whether the launcher starts something that looks after the
// computer or its desktop.
func (l launcher) tool() bool {
	return l.terminal || l.oneDesktop || l.in(upkeep...) || (l.in("System") && !l.in(work...))
}

// handsOver matches the command of a launcher another program made for a game
// or a website it opens itself.
var handsOver = regexp.MustCompile(`\s"?(--app-id=|[a-z]+:(//|rungame))`)

// launched are the programs with a launcher, without those in a sandbox.
func (s system) launched(launchers []launcher) []candidate {
	var out []candidate
	for _, l := range launchers {
		if l.flatpak != "" || l.snap != "" || l.tool() || noProgram.MatchString(l.name) {
			continue
		}
		c := candidateWith(l.name, l.id)
		if s.triedName(c.plain) || s.triedName(l.id[strings.LastIndex(l.id, ".")+1:]) {
			continue
		}
		c.location, c.picture = l.exec, s.launcherIcon(l)
		c.quiet = l.in(desktops...) || handsOver.MatchString(l.exec)
		out = append(out, c)
	}
	return out
}

const maxInfo = 1 << 20

var uninstaller = regexp.MustCompile(`(?i)\buninstall`)

// apps are the apps on a Mac. Those of Apple come with it, and one with a
// container keeps its data in a folder macOS guards against other programs,
// so both are only offered with a folder outside of it.
func (s system) apps() []candidate {
	var out []candidate
	for _, dir := range s.bundles {
		for _, file := range folderNames(dir) {
			name, ok := strings.CutSuffix(file, ".app")
			if !ok || uninstaller.MatchString(name) || noProgram.MatchString(name) {
				continue
			}
			bundle := filepath.Join(dir, file)
			raw, _ := readRegular(filepath.Join(bundle, "Contents", "Info.plist"), maxInfo)
			info := plistTexts(raw)
			id := info["CFBundleIdentifier"]
			c := candidateWith(name, id)
			if s.triedName(c.plain) {
				continue
			}
			c.goesBy(info["CFBundleName"])
			c.location, c.picture = bundle, iconIn(bundle, name)
			c.quiet = strings.HasPrefix(id, "com.apple.") || s.contained(id)
			out = append(out, c)
		}
	}
	return out
}

func (s system) contained(id string) bool {
	if !oneName(id) {
		return false
	}
	_, err := os.Lstat(filepath.Join(s.home, "Library", "Containers", id))
	return err == nil
}
