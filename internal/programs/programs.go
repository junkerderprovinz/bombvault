// Package programs finds the programs on this computer whose data BombVault
// can back up and bring back as one folder: Firefox and Thunderbird.
package programs

import (
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/flatpak"
)

// profilesFile lists a program's profiles and stands in the folder that holds
// them. Without it the program does not find them again.
const profilesFile = "profiles.ini"

// Program is an installed program and the folder with all its profiles.
type Program struct {
	Name string
	Dir  string
}

// Find lists the programs that have profiles in the signed-in user's home.
func Find() []Program {
	s, err := thisSystem()
	if err != nil {
		return nil
	}
	return s.find()
}

// At is the program that keeps its profiles in dir, whether the folder is
// there or not.
func At(dir string) (Program, bool) {
	s, err := thisSystem()
	if err != nil {
		return Program{}, false
	}
	return s.at(dir)
}

// system says where the programs of one user keep their data.
type system struct {
	goos string
	home string
	// config is %APPDATA% on Windows and the XDG config folder on Linux.
	config string
	// local is %LOCALAPPDATA% on Windows.
	local string
}

func thisSystem() (system, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return system{}, err
	}
	s := system{goos: runtime.GOOS, home: home}
	if s.goos == "windows" {
		s.config, s.local = os.Getenv("APPDATA"), os.Getenv("LOCALAPPDATA")
		return s, nil
	}
	// A Flatpak sees its own folder in XDG_CONFIG_HOME and the session's here.
	env := "XDG_CONFIG_HOME"
	if flatpak.ID() != "" {
		env = "HOST_XDG_CONFIG_HOME"
	}
	s.config = os.Getenv(env)
	if !filepath.IsAbs(s.config) {
		s.config = filepath.Join(home, ".config")
	}
	return s, nil
}

// places are the folders the programs keep profiles.ini in. Where a program
// has two, the first is the one it reads when both are there.
func (s system) places() []Program {
	switch s.goos {
	case "windows":
		return []Program{
			{"Firefox", filepath.Join(s.config, "Mozilla", "Firefox")},
			{"Firefox Store", filepath.Join(s.local, "Packages", "Mozilla.Firefox_n80bbvh6b1yt2", "LocalCache", "Roaming", "Mozilla", "Firefox")},
			{"Thunderbird", filepath.Join(s.config, "Thunderbird")},
		}
	case "darwin":
		return []Program{
			{"Firefox", filepath.Join(s.home, "Library", "Application Support", "Firefox")},
			{"Thunderbird", filepath.Join(s.home, "Library", "Thunderbird")},
		}
	}
	snap := filepath.Join(s.home, "snap")
	flat := filepath.Join(s.home, ".var", "app")
	return []Program{
		{"Firefox", filepath.Join(s.home, ".mozilla", "firefox")},
		{"Firefox", filepath.Join(s.config, "mozilla", "firefox")},
		{"Firefox Snap", filepath.Join(snap, "firefox", "common", ".mozilla", "firefox")},
		{"Firefox Flatpak", filepath.Join(flat, "org.mozilla.firefox", ".mozilla", "firefox")},
		{"Firefox Flatpak", filepath.Join(flat, "org.mozilla.firefox", "config", "mozilla", "firefox")},
		{"Thunderbird", filepath.Join(s.home, ".thunderbird")},
		{"Thunderbird", filepath.Join(s.config, "thunderbird")},
		{"Thunderbird Snap", filepath.Join(snap, "thunderbird", "common", ".thunderbird")},
		{"Thunderbird Flatpak", filepath.Join(flat, "org.mozilla.Thunderbird", ".thunderbird")},
		{"Thunderbird Flatpak", filepath.Join(flat, "org.mozilla.thunderbird", ".thunderbird")},
	}
}

func (s system) find() []Program {
	var found []Program
	for _, p := range s.places() {
		if slices.ContainsFunc(found, func(f Program) bool { return f.Name == p.Name }) {
			continue
		}
		if info, err := os.Stat(filepath.Join(p.Dir, profilesFile)); err != nil || !info.Mode().IsRegular() {
			continue
		}
		// A restore refuses to write through a link, so the folder behind it is
		// the one to back up.
		dir, err := filepath.EvalSymlinks(p.Dir)
		if err != nil {
			continue
		}
		found = append(found, Program{p.Name, dir})
	}
	return found
}

func (s system) at(dir string) (Program, bool) {
	for _, p := range s.places() {
		behind, err := filepath.EvalSymlinks(p.Dir)
		if s.sameFolder(dir, p.Dir) || (err == nil && s.sameFolder(dir, behind)) {
			return Program{p.Name, dir}, true
		}
	}
	return Program{}, false
}

func (s system) sameFolder(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	return a == b || (s.goos == "windows" && strings.EqualFold(a, b))
}

// Elsewhere names the profiles that lie outside the program's folder, by
// their folder or, where profiles.ini does not spell it out, by their name.
func (p Program) Elsewhere() []string {
	_, outside := p.profiles()
	return outside
}

// profiles reads the folders out of profiles.ini, those below Dir relative
// to it.
func (p Program) profiles() (inside, outside []string) {
	raw, err := os.ReadFile(filepath.Join(p.Dir, profilesFile))
	if err != nil {
		return nil, nil
	}
	for section := range strings.SplitSeq("\n"+string(raw), "\n[") {
		values := map[string]string{}
		for line := range strings.Lines(section) {
			if key, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
				values[key] = value
			}
		}
		folder := values["Path"]
		switch {
		case folder == "":
			continue
		case values["IsRelative"] != "0":
			folder = filepath.Join(p.Dir, filepath.FromSlash(folder))
		case !filepath.IsAbs(folder):
			outside = append(outside, values["Name"])
			continue
		}
		if rel, err := filepath.Rel(p.Dir, folder); err == nil && filepath.IsLocal(rel) {
			inside = append(inside, filepath.ToSlash(rel))
		} else {
			outside = append(outside, folder)
		}
	}
	return inside, outside
}

// disposable is what a profile holds that the program makes again: its locks,
// which cannot be read while it runs, its caches and its crash reports.
var disposable = []string{
	"parent.lock", ".parentlock", "lock",
	"cache2", "OfflineCache", "startupCache", "shader-cache", "thumbnails",
	"crashes", "minidumps",
}

// Excludes are the restic patterns for the parts of the folder not worth
// backing up. Those with a plain name reach exactly one level into the
// profiles, since a mail folder may well be called "lock" or "crashes".
func (p Program) Excludes() []string {
	inside, _ := p.profiles()
	var parents []string
	for _, profile := range inside {
		if parent := path.Dir(profile); !slices.Contains(parents, parent) {
			parents = append(parents, parent)
		}
	}
	base := filepath.Base(p.Dir)
	// SQLite makes the -shm file of a database again. On Windows it cannot be
	// read while the program runs.
	lines := []string{path.Join(base, "Crash Reports"), path.Join(base, "**", "*.sqlite-shm"), path.Join(base, "**", "*.db-shm")}
	for _, parent := range parents {
		for _, name := range disposable {
			lines = append(lines, path.Join(base, parent, "*", name))
		}
	}
	return lines
}

// Open reports whether the program runs, which it shows by the lock on the
// profile it uses.
func (p Program) Open() bool {
	inside, folders := p.profiles()
	for _, profile := range inside {
		folders = append(folders, filepath.Join(p.Dir, filepath.FromSlash(profile)))
	}
	// Profiles made with the profile switcher are not in profiles.ini.
	for _, parent := range []string{p.Dir, filepath.Join(p.Dir, "Profiles")} {
		entries, err := os.ReadDir(parent)
		if err != nil {
			continue
		}
		for _, e := range entries {
			folders = append(folders, filepath.Join(parent, e.Name()))
		}
	}
	return slices.ContainsFunc(folders, locked)
}
