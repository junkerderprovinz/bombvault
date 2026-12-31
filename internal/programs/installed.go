package programs

import (
	"cmp"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// uninstallEntry is what a program told Windows about itself when it was
// installed.
type uninstallEntry struct {
	name, publisher string
	// location is a folder. icon and uninstall are files with more behind them.
	location, icon, uninstall string
	// part is set for one Windows does not list itself, such as an update.
	part bool
}

var (
	inBrackets   = regexp.MustCompile(`\([^)]*\)|\[[^]]*]`)
	architecture = regexp.MustCompile(`(?i)\b(x64|x86|x86_64|amd64|arm64|win32|win64|(64|32)[- ]?bit)\b`)
	// numbers are a version with what is attached to it.
	numbers  = regexp.MustCompile(`(?i)(^|[\s_-])(version\s+|v\.?\s*|go)?\d+(\.\d+)+\S*`)
	language = regexp.MustCompile(`\s[a-z]{2}-[A-Z]{2}$`)
	// noProgram is what comes along with a program or with the computer.
	noProgram = regexp.MustCompile(`(?i)\b(redistributable|runtimes?|run time|sdk|development kit|hotfix|security update|webview2|language pack|maintenance service)\b|\S\s+(device\s+)?drivers?\b|\bKB\d{6,}\b`)
)

// plainName is a name without version, architecture and language.
func plainName(name string) string {
	name = shown(name)
	for _, noise := range []*regexp.Regexp{inBrackets, architecture, numbers, language} {
		name = noise.ReplaceAllString(name, " ")
	}
	return strings.Trim(strings.Join(strings.Fields(name), " "), " -_,")
}

// editions stand behind the name of a tried browser and keep its folder.
var editions = []string{"browser", "web", "mail", "stable", "esr", "developer", "edition", "nightly"}

// triedName reports whether the name is that of a tried program. Those have
// their places, and one without a folder was never started.
func (s system) triedName(name string) bool {
	own := words(name)
	if len(own) > 1 && own[0] == "mozilla" {
		own = own[1:]
	}
	for len(own) > 1 && slices.Contains(editions, own[len(own)-1]) {
		own = own[:len(own)-1]
	}
	joined := strings.Join(own, "")
	return slices.ContainsFunc(s.places(), func(p Program) bool { return p.ID == joined || fold(p.Name) == joined })
}

// common are folded names too many programs answer to. A folder called so
// belongs to no particular one.
var common = []string{
	"adobe", "agent", "amd", "app", "apple", "applecomputer", "applicationdata", "apps", "audio", "backup", "bin", "browser", "cache",
	"calendar", "center", "client", "cloud", "common", "config", "connect", "control", "crashdumps", "data", "default", "desktop",
	"document", "documents", "download", "downloads", "drive", "editor", "file", "files", "free", "game", "games", "google", "helper",
	"history", "home", "identities", "install", "installer", "intel", "java", "jetbrains", "launcher", "local", "logs", "mail", "main",
	"manager", "media", "microsoft", "monitor", "mozilla", "music", "net", "node", "notes", "npm", "nvidia", "office", "oracle",
	"packages", "photo", "photos", "player", "plugins", "print", "pro", "profile", "profiles", "programs", "publishers", "python",
	"reader", "remote", "roaming", "scan", "server", "service", "settings", "setup", "software", "start", "studio", "sun", "support",
	"sync", "system", "temp", "terminal", "tools", "uninstall", "unins000", "update", "updater", "user", "users", "video", "viewer",
	"virtualstore", "web", "windows", "writer",
}

// candidate is an installed program and the folded names its folder may have.
type candidate struct {
	uninstallEntry
	// plain is the name a person knows it by, and full the same folded.
	plain, full string
	// short is full without the maker in front, empty where none is.
	short string
	// hints are the other names it goes by, such as that of its .exe.
	hints   []string
	picture IconFile
	// quiet is set for a program only worth showing with a folder.
	quiet bool
}

func candidateOf(e uninstallEntry) candidate {
	c := candidate{uninstallEntry: e, plain: plainName(e.name)}
	c.full = fold(c.plain)
	own := words(c.plain)
	if maker := words(e.publisher); len(maker) > 0 && len(own) > 1 && own[0] == maker[0] {
		c.short = strings.Join(own[1:], "")
	}
	for _, file := range []string{exeOf(e.icon), exeOf(e.uninstall)} {
		c.hint(own, strings.TrimSuffix(windowsBase(file), filepath.Ext(file)))
	}
	c.hint(own, windowsBase(unquoted(e.location)))
	return c
}

// hint takes name for the program when it is one or more whole words of what
// the program is called. Two signs have to agree, since an .exe may well be
// called "launcher".
func (c *candidate) hint(own []string, name string) {
	name = fold(name)
	if len([]rune(name)) < 3 || slices.Contains(common, name) || slices.Contains(c.hints, name) {
		return
	}
	for from := range own {
		for to := from + 1; to <= len(own); to++ {
			if strings.Join(own[from:to], "") == name {
				c.hints = append(c.hints, name)
				return
			}
		}
	}
}

// answersTo reports whether a folder of that name is the program's, and sure
// whether by its full name. A full name of up to three letters needs a hint.
func (c candidate) answersTo(folder string) (yes, sure bool) {
	name := fold(folder)
	if name == "" || slices.Contains(common, name) {
		return false, false
	}
	if name == c.full && len([]rune(name)) > 3 {
		return true, true
	}
	return slices.Contains(c.hints, name), false
}

func unquoted(p string) string { return strings.Trim(strings.TrimSpace(p), `"`) }

// windowsBase is the last part of a Windows path on any system.
func windowsBase(p string) string {
	p = strings.TrimRight(p, `\/`)
	return p[strings.LastIndexAny(p, `\/`)+1:]
}

// exeOf is the file a DisplayIcon or an UninstallString starts with, without
// its quotes, the number of an icon or arguments.
func exeOf(line string) string {
	line = strings.TrimSpace(line)
	if rest, ok := strings.CutPrefix(line, `"`); ok {
		line, _, _ = strings.Cut(rest, `"`)
		return line
	}
	for _, ext := range []string{".exe", ".ico", ".dll"} {
		if at := strings.Index(strings.ToLower(line), ext); at >= 0 {
			return line[:at+len(ext)]
		}
	}
	return line
}

// onDrive reports whether p is on a drive of this computer. Reading a file on
// a share would sign in at whatever server the entry names.
func onDrive(p string) bool {
	return len(p) > 3 && p[1] == ':' && (p[2] == '\\' || p[2] == '/') && !strings.Contains(p[3:], ":")
}

// entryIcon is the icon a DisplayIcon names: a file, often with a comma and
// the number of the icon in it.
func entryIcon(line string) IconFile {
	file := exeOf(line)
	if !onDrive(file) {
		return IconFile{}
	}
	icon := existing(file)
	if at := strings.LastIndex(line, ","); at >= 0 && icon.Path != "" {
		icon.Index, _ = strconv.Atoi(strings.TrimSpace(line[at+1:]))
	}
	return icon
}

// holds reports whether the program itself is installed in dir. Moving that
// away would take the program with it.
func (s system) holds(dir string, c candidate) bool {
	return s.within(dir, unquoted(c.location)) || s.within(dir, exeOf(c.icon)) || s.within(dir, exeOf(c.uninstall))
}

// searched is a place where programs keep their folders, with the names of
// those that count.
type searched struct {
	root  string
	names []string
}

// match is a folder a program answers to.
type match struct {
	dir  string
	sure bool
}

// matches are the program's folders, at most one in each place.
func (s system) matches(c candidate, places []searched) []match {
	var out []match
	for _, in := range places {
		var here []match
		for _, name := range in.names {
			yes, sure := c.answersTo(name)
			rel := name
			if !yes {
				rel, sure = s.belowMaker(in.root, name, c)
				yes = sure
			}
			if !yes {
				continue
			}
			if dir, ok := s.ownFolder(in.root, rel); ok && !s.holds(dir, c) {
				here = append(here, match{dir, sure})
			}
		}
		at := max(slices.IndexFunc(here, func(m match) bool { return m.sure }), 0)
		if len(here) > 0 {
			out = append(out, here[at])
		}
	}
	return out
}

// belowMaker is the program's folder in the one of its publisher.
func (s system) belowMaker(root, name string, c candidate) (string, bool) {
	if own := fold(name); len(own) < 3 || !strings.HasPrefix(fold(c.publisher), own) {
		return "", false
	}
	for _, below := range folderNames(filepath.Join(root, name)) {
		own := fold(below)
		if own != "" && !slices.Contains(common, own) && (own == c.full || own == c.short || slices.Contains(c.hints, own)) {
			return filepath.Join(name, below), true
		}
	}
	return "", false
}

// installed are the programs in the list of Windows that people start or that
// have a folder.
func (s system) installed() []Program {
	if s.uninstall == nil {
		return nil
	}
	var programs []candidate
	for _, e := range s.uninstall() {
		c := candidateOf(e)
		if e.part || noProgram.MatchString(e.name) || s.triedName(c.plain) {
			continue
		}
		c.picture = entryIcon(e.icon)
		programs = append(programs, c)
	}
	menu := s.menuNames()
	places := []searched{{s.config, folderNames(s.config)}, {s.local, folderNames(s.local)}}
	return s.withFolders(programs, places, func(c candidate) bool { return c.inMenu(menu) })
}

// withFolders gives each program the folders that belong to it. One without
// stays when alone says so, and of two with one name the first.
func (s system) withFolders(programs []candidate, places []searched, alone func(candidate) bool) []Program {
	type hit struct {
		candidate
		folders []match
	}
	var hits []hit
	claims := map[string][]match{}
	seen := map[string]bool{"": true, "bombvault": true}
	for _, c := range programs {
		if seen[c.full] {
			continue
		}
		folders := s.matches(c, places)
		if len(folders) == 0 && !alone(c) {
			continue
		}
		seen[c.full] = true
		for _, m := range folders {
			claims[m.dir] = append(claims[m.dir], m)
		}
		hits = append(hits, hit{c, folders})
	}
	var out []Program
	for _, h := range hits {
		p := Program{ID: "app:" + h.full, Name: h.plain, IconFile: h.picture}
		for _, m := range h.folders {
			if !belongs(m, claims[m.dir]) {
				continue
			}
			if p.Dir == "" {
				p.Dir = m.dir
			} else {
				p.also = append(p.also, m.dir)
			}
		}
		if p.Dir != "" || alone(h.candidate) {
			out = append(out, p)
		}
	}
	return out
}

// belongs decides between programs that answer to one folder. It goes to the
// only one it is named after, or to none.
func belongs(m match, claims []match) bool {
	if len(claims) == 1 {
		return true
	}
	sure := 0
	for _, c := range claims {
		if c.sure {
			sure++
		}
	}
	return m.sure && sure == 1
}

// inMenu reports whether the Start menu has the program: under one of its
// names, without its maker in front, or with more behind it, as in
// "LibreOffice Writer".
func (c candidate) inMenu(menu []string) bool {
	return slices.ContainsFunc(menu, func(item string) bool {
		return item == c.full || item == cmp.Or(c.short, c.full) || slices.Contains(c.hints, item) ||
			(len([]rune(c.full)) > 3 && strings.HasPrefix(item, c.full)) ||
			(len([]rune(item)) > 3 && strings.HasSuffix(c.full, item))
	})
}

// menuNames are the folded names of the shortcuts and folders in the Start
// menus.
func (s system) menuNames() []string {
	var names []string
	for _, menu := range s.menus {
		_ = filepath.WalkDir(menu, func(p string, d fs.DirEntry, err error) error {
			if err != nil || p == menu {
				return nil
			}
			name := d.Name()
			if !d.IsDir() {
				if !strings.EqualFold(filepath.Ext(name), ".lnk") {
					return nil
				}
				name = name[:len(name)-len(".lnk")]
			}
			if own := fold(plainName(name)); own != "" {
				names = append(names, own)
			}
			return nil
		})
	}
	return names
}
