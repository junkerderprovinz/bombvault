// Package programs finds the programs on this computer whose data BombVault
// can back up and bring back as one folder. The browsers and mail programs in
// places were tried by hand. Every other one is found by its name or in a
// list, and nobody has tried to bring it back.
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

// family is the program a browser or mail program was built from. It decides
// how the folder is laid out.
type family int

const (
	mozilla family = iota
	chromium
	// electron is an app in a Chromium of its own.
	electron
	// untried is any program nobody has brought back by hand.
	untried
)

// marker is the file that proves the folder belongs to a program of the family.
func (f family) marker() string {
	switch f {
	case chromium:
		return "Local State"
	case electron:
		return "config.json"
	}
	return profilesFile
}

// The groups the programs are offered in.
const (
	Browser = "browser"
	Mail    = "mail"
	Other   = "other"
)

// Program is an installed program and the folder with all its data.
type Program struct {
	// ID is the program without the way it was installed, "firefox" for its
	// Flatpak too. One nobody tried starts with where it was found, such as
	// "snap:vlc".
	ID    string
	Name  string
	Group string
	// Dir is empty where the program is installed and its folder was not found.
	Dir string
	// IconFile is set for an untried program whose icon was found.
	IconFile IconFile

	goos   string
	family family
	// sandboxed is set where the program counts its processes on its own.
	sandboxed bool
	// also is what an untried program keeps outside its folder.
	also []string
}

// Untried is a program nobody has brought back by hand, with dir as its folder.
func Untried(id, name, dir string) Program {
	return Program{ID: id, Name: name, Group: Other, Dir: dir, goos: runtime.GOOS, family: untried}
}

// In reports whether the program's folder is dir.
func (p Program) In(dir string) bool { return system{goos: p.goos}.sameFolder(p.Dir, dir) }

// Find lists the programs of the signed-in user.
func Find() []Program {
	s, err := thisSystem()
	if err != nil {
		return nil
	}
	return s.find()
}

// At is the tried program that keeps its profiles in dir, whether the folder
// is there or not.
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
	// share is the XDG data folder on Linux.
	share string

	// data are the folders a Linux desktop reads its launchers and icons from.
	data []string
	// bundles are the folders a Mac keeps its apps in.
	bundles []string
	// menus are the Start menus on Windows.
	menus []string
	// uninstall and store read what Windows says is installed.
	uninstall func() []uninstallEntry
	store     func() []storePackage
}

func thisSystem() (system, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return system{}, err
	}
	s := system{goos: runtime.GOOS, home: home}
	if s.goos == "windows" {
		s.config, s.local = os.Getenv("APPDATA"), os.Getenv("LOCALAPPDATA")
		for _, dir := range []string{s.config, os.Getenv("ProgramData")} {
			if filepath.IsAbs(dir) {
				s.menus = append(s.menus, filepath.Join(dir, "Microsoft", "Windows", "Start Menu", "Programs"))
			}
		}
		s.uninstall, s.store = uninstallEntries, storePackages
		return s, nil
	}
	s.config = xdgHome("CONFIG", filepath.Join(home, ".config"))
	s.share = xdgHome("DATA", filepath.Join(home, ".local", "share"))
	s.data = launcherFolders(s.share)
	s.bundles = []string{"/Applications", "/Applications/Utilities", "/Applications/Setapp", filepath.Join(home, "Applications")}
	return s, nil
}

// xdgHome is the session's XDG folder of the kind. A Flatpak sees its own in
// the plain variable and the session's in the one with HOST in front.
func xdgHome(kind, fallback string) string {
	env := "XDG_" + kind + "_HOME"
	if flatpak.ID() != "" {
		env = "HOST_" + env
	}
	if dir := os.Getenv(env); filepath.IsAbs(dir) {
		return dir
	}
	return fallback
}

// brand is a program before it is known where it keeps its data.
type brand struct {
	id, name, group string
	family          family
}

var (
	firefox     = brand{"firefox", "Firefox", Browser, mozilla}
	librewolf   = brand{"librewolf", "LibreWolf", Browser, mozilla}
	waterfox    = brand{"waterfox", "Waterfox", Browser, mozilla}
	floorp      = brand{"floorp", "Floorp", Browser, mozilla}
	zen         = brand{"zen", "Zen", Browser, mozilla}
	thunderbird = brand{"thunderbird", "Thunderbird", Mail, mozilla}
	betterbird  = brand{"betterbird", "Betterbird", Mail, mozilla}
	mailspring  = brand{"mailspring", "Mailspring", Mail, electron}
	gchrome     = brand{"chrome", "Google Chrome", Browser, chromium}
	chromiumOwn = brand{"chromium", "Chromium", Browser, chromium}
	edge        = brand{"edge", "Microsoft Edge", Browser, chromium}
	brave       = brand{"brave", "Brave", Browser, chromium}
	vivaldi     = brand{"vivaldi", "Vivaldi", Browser, chromium}
	opera       = brand{"opera", "Opera", Browser, chromium}
	operaGX     = brand{"operagx", "Opera GX", Browser, chromium}
)

// in is the program with its data in the folder dir leads to.
func (b brand) in(dir ...string) Program {
	return Program{ID: b.id, Name: b.name, Group: b.group, Dir: filepath.Join(dir...), family: b.family}
}

func (p Program) from(store string) Program {
	p.Name += " " + store
	p.sandboxed = store == "Flatpak"
	return p
}

// places are the folders the programs keep their data in. Where a program has
// two, the first is the one it reads when both are there. The snaps that keep
// it in a folder of their revision are missing, since a backup would stay with
// the revision it was set up for.
func (s system) places() []Program {
	switch s.goos {
	case "windows":
		const user = "User Data"
		return []Program{
			firefox.in(s.config, "Mozilla", "Firefox"),
			firefox.in(s.local, "Packages", "Mozilla.Firefox_n80bbvh6b1yt2", "LocalCache", "Roaming", "Mozilla", "Firefox").from("Store"),
			librewolf.in(s.config, "librewolf"),
			waterfox.in(s.config, "Waterfox"),
			floorp.in(s.config, "Floorp"),
			zen.in(s.config, "zen"),
			thunderbird.in(s.config, "Thunderbird"),
			mailspring.in(s.config, "Mailspring"),
			gchrome.in(s.local, "Google", "Chrome", user),
			chromiumOwn.in(s.local, "Chromium", user),
			edge.in(s.local, "Microsoft", "Edge", user),
			brave.in(s.local, "BraveSoftware", "Brave-Browser", user),
			vivaldi.in(s.local, "Vivaldi", user),
			opera.in(s.config, "Opera Software", "Opera Stable"),
			operaGX.in(s.config, "Opera Software", "Opera GX Stable"),
		}
	case "darwin":
		support := filepath.Join(s.home, "Library", "Application Support")
		return []Program{
			firefox.in(support, "Firefox"),
			librewolf.in(support, "librewolf"),
			waterfox.in(support, "Waterfox"),
			floorp.in(support, "Floorp"),
			zen.in(support, "zen"),
			thunderbird.in(s.home, "Library", "Thunderbird"),
			mailspring.in(support, "Mailspring"),
			gchrome.in(support, "Google", "Chrome"),
			chromiumOwn.in(support, "Chromium"),
			edge.in(support, "Microsoft Edge"),
			brave.in(support, "BraveSoftware", "Brave-Browser"),
			vivaldi.in(support, "Vivaldi"),
			opera.in(support, "com.operasoftware.Opera"),
			operaGX.in(support, "com.operasoftware.OperaGX"),
		}
	}
	snap := filepath.Join(s.home, "snap")
	flat := filepath.Join(s.home, ".var", "app")
	return []Program{
		firefox.in(s.home, ".mozilla", "firefox"),
		firefox.in(s.config, "mozilla", "firefox"),
		firefox.in(snap, "firefox", "common", ".mozilla", "firefox").from("Snap"),
		firefox.in(flat, "org.mozilla.firefox", ".mozilla", "firefox").from("Flatpak"),
		firefox.in(flat, "org.mozilla.firefox", "config", "mozilla", "firefox").from("Flatpak"),
		librewolf.in(s.home, ".librewolf"),
		librewolf.in(s.config, "librewolf", "librewolf"),
		librewolf.in(flat, "io.gitlab.librewolf-community", ".librewolf").from("Flatpak"),
		librewolf.in(flat, "io.gitlab.librewolf-community", "config", "librewolf", "librewolf").from("Flatpak"),
		waterfox.in(s.home, ".waterfox"),
		waterfox.in(flat, "net.waterfox.waterfox", ".waterfox").from("Flatpak"),
		floorp.in(s.home, ".floorp"),
		floorp.in(s.config, "floorp"),
		floorp.in(flat, "one.ablaze.floorp", ".floorp").from("Flatpak"),
		zen.in(s.home, ".zen"),
		zen.in(s.config, "zen"),
		zen.in(flat, "app.zen_browser.zen", ".zen").from("Flatpak"),
		thunderbird.in(s.home, ".thunderbird"),
		thunderbird.in(s.config, "thunderbird"),
		thunderbird.in(snap, "thunderbird", "common", ".thunderbird").from("Snap"),
		thunderbird.in(flat, "org.mozilla.Thunderbird", ".thunderbird").from("Flatpak"),
		thunderbird.in(flat, "org.mozilla.thunderbird", ".thunderbird").from("Flatpak"),
		betterbird.in(flat, "eu.betterbird.Betterbird", ".thunderbird").from("Flatpak"),
		mailspring.in(s.config, "Mailspring"),
		mailspring.in(flat, "com.getmailspring.Mailspring", "config", "Mailspring").from("Flatpak"),
		gchrome.in(s.config, "google-chrome"),
		gchrome.in(flat, "com.google.Chrome", "config", "google-chrome").from("Flatpak"),
		chromiumOwn.in(s.config, "chromium"),
		chromiumOwn.in(snap, "chromium", "common", "chromium").from("Snap"),
		chromiumOwn.in(flat, "org.chromium.Chromium", "config", "chromium").from("Flatpak"),
		edge.in(s.config, "microsoft-edge"),
		edge.in(flat, "com.microsoft.Edge", "config", "microsoft-edge").from("Flatpak"),
		brave.in(s.config, "BraveSoftware", "Brave-Browser"),
		brave.in(flat, "com.brave.Browser", "config", "BraveSoftware", "Brave-Browser").from("Flatpak"),
		vivaldi.in(s.config, "vivaldi"),
		vivaldi.in(flat, "com.vivaldi.Vivaldi", "config", "vivaldi").from("Flatpak"),
		opera.in(s.config, "opera"),
		opera.in(flat, "com.opera.Opera", "config", "opera").from("Flatpak"),
	}
}

func (s system) find() []Program {
	var found []Program
	for _, p := range s.places() {
		if slices.ContainsFunc(found, func(f Program) bool { return f.Name == p.Name }) {
			continue
		}
		if info, err := os.Stat(filepath.Join(p.Dir, p.family.marker())); err != nil || !info.Mode().IsRegular() {
			continue
		}
		// A restore refuses to write through a link, so the folder behind it is
		// the one to back up.
		dir, err := filepath.EvalSymlinks(p.Dir)
		if err != nil {
			continue
		}
		p.Dir, p.goos = dir, s.goos
		found = append(found, p)
	}
	return append(found, s.untried()...)
}

func (s system) at(dir string) (Program, bool) {
	for _, p := range s.places() {
		behind, err := filepath.EvalSymlinks(p.Dir)
		if s.sameFolder(dir, p.Dir) || (err == nil && s.sameFolder(dir, behind)) {
			p.Dir, p.goos = dir, s.goos
			return p, true
		}
	}
	return Program{}, false
}

func (s system) sameFolder(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	return a == b || (s.goos == "windows" && strings.EqualFold(a, b))
}

// Bound reports whether the program encrypts saved passwords and sign-ins with
// a key of this computer, so that another one cannot read them.
func (p Program) Bound() bool { return p.family == chromium || p.family == electron }

// CloseFirst reports whether a backup made while the program runs misses
// something: on Windows Chromium lets nobody read its cookies, which hold the
// sign-ins.
func (p Program) CloseFirst() bool { return p.Bound() && p.goos == "windows" }

// Tried reports whether somebody brought the program back by hand and
// BombVault can tell when it runs.
func (p Program) Tried() bool { return p.family != untried }

// Elsewhere names what lies outside the program's folder. For a Mozilla
// program these are profiles, by their folder or, where profiles.ini does not
// spell it out, by their name.
func (p Program) Elsewhere() []string {
	switch p.family {
	case mozilla:
		_, outside := p.profiles()
		return outside
	case untried:
		return p.also
	}
	return nil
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
	if p.family == untried {
		return cacheExcludes(p.Dir)
	}
	base := filepath.Base(p.Dir)
	if p.family != mozilla {
		return chromiumExcludes(base)
	}
	inside, _ := p.profiles()
	var parents []string
	for _, profile := range inside {
		if parent := path.Dir(profile); !slices.Contains(parents, parent) {
			parents = append(parents, parent)
		}
	}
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
// profile it uses. An untried program shows nothing and passes for closed.
func (p Program) Open() bool {
	switch p.family {
	case untried:
		return false
	case chromium, electron:
		return p.chromiumOpen()
	}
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
