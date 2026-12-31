package programs

import (
	"cmp"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ownFlatpak is BombVault itself, whose folder a restore must not move away
// from under it.
const ownFlatpak = "io.github.junkerderprovinz.bombvault"

// maxLauncher is far above any launcher there is.
const maxLauncher = 256 << 10

// launcher is a .desktop file of a program people start.
type launcher struct {
	// id is the file's name without its extension.
	id, name, icon string
	// flatpak and snap name the program inside its sandbox.
	flatpak, snap string
	// exec is the command it starts.
	exec       string
	categories []string
	// terminal is set for what runs in a terminal, and oneDesktop for what is
	// only shown on some desktops.
	terminal, oneDesktop bool
}

// called reports whether the launcher starts the program of that name. The
// file is called like the program or, as in org.kde.kdenlive, ends in it.
func (l launcher) called(name string) bool {
	name = fold(name)
	return name != "" && l.flatpak == "" && l.snap == "" &&
		(fold(l.name) == name || fold(l.id) == name || fold(l.id[strings.LastIndex(l.id, ".")+1:]) == name)
}

// launcherFolders are the folders with applications and icons below them.
// Those of Flatpak and Snap are only in XDG_DATA_DIRS when the session was
// started after they were set up.
func launcherFolders(share string) []string {
	dirs := []string{
		share, filepath.Join(share, "flatpak", "exports", "share"),
		"/var/lib/flatpak/exports/share", "/var/lib/snapd/desktop",
	}
	for _, dir := range filepath.SplitList(cmp.Or(os.Getenv("XDG_DATA_DIRS"), "/usr/local/share:/usr/share")) {
		if filepath.IsAbs(dir) && !slices.Contains(dirs, filepath.Clean(dir)) {
			dirs = append(dirs, filepath.Clean(dir))
		}
	}
	return dirs
}

func (s system) launchers() []launcher {
	var out []launcher
	seen := map[string]bool{}
	for _, dir := range s.data {
		entries, err := os.ReadDir(filepath.Join(dir, "applications"))
		if err != nil {
			continue
		}
		for _, e := range entries {
			id, ok := strings.CutSuffix(e.Name(), ".desktop")
			if !ok || seen[id] {
				continue
			}
			seen[id] = true
			if l, ok := readLauncher(filepath.Join(dir, "applications", e.Name())); ok {
				l.id = id
				out = append(out, l)
			}
		}
	}
	return out
}

// readLauncher reads the first group of the file. One that is hidden or
// starts nothing is no launcher.
func readLauncher(file string) (launcher, bool) {
	raw, err := readRegular(file, maxLauncher)
	if err != nil {
		return launcher{}, false
	}
	var l launcher
	kind, inside := "", false
	for line := range strings.Lines(string(raw)) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			if inside {
				break
			}
			inside = line == "[Desktop Entry]"
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || !inside {
			continue
		}
		value = strings.TrimSpace(value)
		switch strings.TrimSpace(key) {
		case "Type":
			kind = value
		case "Name":
			l.name = shown(value)
		case "Icon":
			l.icon = value
		case "Exec":
			l.exec = value
		case "Categories":
			l.categories = strings.Split(value, ";")
		case "Terminal":
			l.terminal = value == "true"
		case "OnlyShowIn":
			l.oneDesktop = value != ""
		case "X-Flatpak":
			l.flatpak = value
		case "X-SnapInstanceName":
			l.snap = value
		case "NoDisplay", "Hidden":
			if value == "true" {
				return launcher{}, false
			}
		}
	}
	return l, kind == "Application" && l.name != ""
}

// readRegular reads a file of up to limit bytes and refuses a longer one, or
// anything that is no file, such as a pipe that would never end.
func readRegular(file string, limit int64) ([]byte, error) {
	info, err := os.Stat(file)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, os.ErrInvalid
	}
	f, err := os.Open(file) //nolint:gosec // G304: a file a launcher or an installed program names
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, limit))
}

// flatpaks are the installed Flatpaks, each with the folder that holds all of
// its data.
func (s system) flatpaks(launchers []launcher) []Program {
	return s.sandboxes(filepath.Join(".var", "app"), "flatpak", "Flatpak", launchers, func(l launcher) string { return l.flatpak })
}

// snaps are the installed Snaps.
func (s system) snaps(launchers []launcher) []Program {
	return s.sandboxes("snap", "snap", "Snap", launchers, func(l launcher) string { return l.snap })
}

// sandboxes are the folders below rel that a launcher belongs to. One without
// is left over from a program that is gone, or no program people start.
func (s system) sandboxes(rel, kind, suffix string, launchers []launcher, inside func(launcher) string) []Program {
	var found []Program
	seen := map[string]bool{}
	for _, l := range launchers {
		id := inside(l)
		if id == "" || seen[id] || id == ownFlatpak || !oneName(id) || l.tool() {
			continue
		}
		if dir, ok := s.ownFolder(s.home, filepath.Join(rel, id)); ok {
			seen[id] = true
			found = append(found, Program{ID: kind + ":" + id, Name: l.name + " " + suffix, Dir: dir, IconFile: s.launcherIcon(l)})
		}
	}
	return found
}
