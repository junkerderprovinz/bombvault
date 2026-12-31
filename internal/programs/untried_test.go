package programs

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// among is the found program of that ID.
func among(found []Program, id string) (Program, bool) {
	for _, p := range found {
		if p.ID == id {
			return p, true
		}
	}
	return Program{}, false
}

func ids(found []Program) []string {
	var out []string
	for _, p := range found {
		out = append(out, p.ID)
	}
	slices.Sort(out)
	return out
}

func link(t *testing.T, target, name string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, name); err != nil {
		t.Skipf("no links here: %v", err)
	}
}

// desktop is a Linux computer with a launcher folder of its own.
func desktop(t *testing.T) system {
	t.Helper()
	s := computer(t, "linux")
	s.data = []string{filepath.Join(s.home, "share")}
	return s
}

func (s system) launch(t *testing.T, id string, lines ...string) {
	t.Helper()
	write(t, filepath.Join(s.data[0], "applications", id+".desktop"),
		"[Desktop Entry]\nType=Application\n"+strings.Join(lines, "\n")+"\n\n[Desktop Action new]\nName=New window\nIcon=other\n")
}

func TestTheListOfMackupFindsTheFolderOfAProgram(t *testing.T) {
	for _, c := range []struct{ goos, file, id, dir string }{
		{"linux", ".config/kitty/kitty.conf", "list:kitty", ".config/kitty"},
		{"linux", ".emacs.d/init.el", "list:emacs", ".emacs.d"},
		{"linux", ".local/share/lollypop/lollypop.db", "list:lollypop", ".local/share/lollypop"},
		{"darwin", "Library/Application Support/obs-studio/global.ini", "list:obs", "Library/Application Support/obs-studio"},
		{"darwin", "Library/Application Support/JetBrains/CLion2023.2/a.xml", "list:clion", "Library/Application Support/JetBrains/CLion2023.2"},
		{"darwin", "Library/Preferences/calibre/global.py", "list:calibre", "Library/Preferences/calibre"},
	} {
		t.Run(c.id, func(t *testing.T) {
			s := computer(t, c.goos)
			write(t, filepath.Join(s.home, filepath.FromSlash(c.file)), "x")
			p, ok := among(s.find(), c.id)
			if want := filepath.Join(s.home, filepath.FromSlash(c.dir)); !ok || p.Dir != want {
				t.Fatalf("found %q in %q, want %s", ids(s.find()), p.Dir, want)
			}
			if p.Tried() || p.Group != Other || p.Bound() || p.CloseFirst() || p.Open() {
				t.Errorf("%+v passes for a program somebody tried", p)
			}
		})
	}
}

func TestNoFolderOthersNeedIsOfferedFromTheList(t *testing.T) {
	for _, file := range []string{
		".ssh/config", ".gnupg/gpg.conf", ".bashrc", ".zshrc", ".aws/credentials", ".azure/a", ".docker/config.json", ".kube/config",
		".cargo/config.toml", ".gradle/gradle.properties", ".m2/settings.xml", ".vim/colors/a.vim", ".fonts/a.ttf",
		".config/containers/podman-connections.json", ".config/deepin/dde-dock.conf", ".config/fontconfig/fonts.conf", ".config/starship.toml",
		"Library/Application Support/Adobe/CameraRaw/a", "Library/Application Support/Adobe/a", "Library/Preferences/com.googlecode.iterm2.plist",
		"Library/Containers/uk.co.menial.Base/Data/Library/Application Support/Base/a", "Library/Scripts/a", "Documents/NoSQLBooster/a", "vimwiki/index.md",
	} {
		for _, goos := range []string{"linux", "darwin"} {
			s := computer(t, goos)
			write(t, filepath.Join(s.home, filepath.FromSlash(file)), "x")
			if got := s.find(); len(got) > 0 {
				t.Errorf("%s: %s is offered as %q in %s", goos, file, got[0].Name, got[0].Dir)
			}
		}
	}
}

func TestAListedPathStaysInsideTheHome(t *testing.T) {
	s := computer(t, "linux")
	write(t, filepath.Join(s.home, "a"), "x")
	write(t, filepath.Join(s.config, "app", "a"), "x")
	outside := filepath.Join(t.TempDir(), "outside")
	write(t, filepath.Join(outside, "a"), "x")
	for _, file := range []string{"..", ".", "../outside", "app/../..", "app/../../..", "/etc", outside, ".config", "ap*/a", "./", ""} {
		list := []listEntry{{ID: "bad", Name: "Bad", Home: []string{file}, Config: []string{file}}}
		if got := s.fromList(list, nil); len(got) > 0 {
			t.Errorf("%q leads to %s", file, got[0].Dir)
		}
	}
}

func TestALinkedFolderIsNotOffered(t *testing.T) {
	s := desktop(t)
	documents := filepath.Join(s.home, "Documents")
	write(t, filepath.Join(documents, "letter.txt"), "x")
	link(t, documents, filepath.Join(s.config, "kitty"))
	link(t, documents, filepath.Join(s.home, "snap", "vlc"))
	s.launch(t, "vlc_vlc", "Name=VLC", "X-SnapInstanceName=vlc")
	if got := s.find(); len(got) > 0 {
		t.Errorf("%s is offered for %s", got[0].Dir, got[0].Name)
	}
}

func TestAnEmptyFolderIsNotOffered(t *testing.T) {
	s := computer(t, "linux")
	if err := os.MkdirAll(filepath.Join(s.config, "kitty"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := s.find(); len(got) > 0 {
		t.Errorf("%s is offered", got[0].Dir)
	}
}

func TestAFolderTwoListedProgramsNameGoesToTheOneItIsCalledAfter(t *testing.T) {
	s := computer(t, "linux")
	write(t, filepath.Join(s.config, "fish", "config.fish"), "x")
	write(t, filepath.Join(s.config, "shared", "a"), "x")
	list := []listEntry{
		{ID: "fish", Name: "Fish", Config: []string{"fish/config.fish"}}, {ID: "fisher", Name: "Fisher", Config: []string{"fish/fish_plugins"}},
		{ID: "one", Name: "One", Config: []string{"shared/a"}}, {ID: "two", Name: "Two", Config: []string{"shared/b"}},
	}
	if got := ids(s.fromList(list, nil)); !slices.Equal(got, []string{"list:fish"}) {
		t.Errorf("found %q, want Fish alone", got)
	}
}

func TestWhatAListedProgramKeepsElsewhereIsNamed(t *testing.T) {
	s := computer(t, "linux")
	settings, folder := filepath.Join(s.home, ".emacs"), filepath.Join(s.config, "emacs")
	write(t, settings, "x")
	write(t, filepath.Join(folder, "init.el"), "x")
	write(t, filepath.Join(s.home, ".emacs.d", "init.el"), "x")
	p, _ := among(s.find(), "list:emacs")
	if want := []string{folder, settings}; p.Dir != filepath.Join(s.home, ".emacs.d") || !slices.Equal(p.Elsewhere(), want) {
		t.Errorf("found %s and %q elsewhere, want .emacs.d and %q", p.Dir, p.Elsewhere(), want)
	}
}

func TestATriedBrowserIsNotOfferedASecondTime(t *testing.T) {
	s := desktop(t)
	write(t, filepath.Join(s.home, ".var", "app", "com.brave.Browser", "config", "BraveSoftware", "Brave-Browser", "Local State"), "{}")
	s.launch(t, "com.brave.Browser", "Name=Brave", "X-Flatpak=com.brave.Browser")
	if got := s.find(); len(got) != 1 || !got[0].Tried() {
		t.Errorf("found %q, want the tried Brave alone", ids(got))
	}
	mac := computer(t, "darwin")
	write(t, filepath.Join(mac.home, "Library", "Application Support", "com.operasoftware.Opera", "Local State"), "{}")
	if got := mac.find(); len(got) != 1 || !got[0].Tried() {
		t.Errorf("found %q, want the tried Opera alone", ids(got))
	}
}

func TestASandboxedProgramIsFoundWithoutAList(t *testing.T) {
	s := desktop(t)
	flat, snap := filepath.Join(s.home, ".var", "app", "org.gimp.GIMP"), filepath.Join(s.home, "snap", "vlc")
	write(t, filepath.Join(flat, "config", "GIMP", "gimprc"), "x")
	write(t, filepath.Join(snap, "common", "vlcrc"), "x")
	write(t, filepath.Join(s.home, ".var", "app", "org.gone.App", "a"), "x")
	write(t, filepath.Join(s.home, "snap", "helper", "a"), "x")
	write(t, filepath.Join(s.home, ".var", "app", ownFlatpak, "a"), "x")
	s.launch(t, "org.gimp.GIMP", "Name=GIMP", "X-Flatpak=org.gimp.GIMP")
	s.launch(t, "vlc_vlc", "Name=VLC", "X-SnapInstanceName=vlc")
	s.launch(t, "helper_helper", "Name=Helper", "X-SnapInstanceName=helper", "NoDisplay=true")
	s.launch(t, ownFlatpak, "Name=BombVault", "X-Flatpak="+ownFlatpak)
	s.launch(t, "up", "Name=Up", "X-Flatpak=..")
	s.launch(t, "here", "Name=Here", "X-Flatpak=.")
	s.launch(t, "home", "Name=Home", "X-SnapInstanceName=../..")
	s.launch(t, "below", "Name=Below", "X-Flatpak=org.gimp.GIMP/config")
	found := s.find()
	if got := ids(found); !slices.Equal(got, []string{"flatpak:org.gimp.GIMP", "snap:vlc"}) {
		t.Fatalf("found %q, want GIMP and VLC", got)
	}
	if p, _ := among(found, "flatpak:org.gimp.GIMP"); p.Name != "GIMP Flatpak" || p.Dir != flat {
		t.Errorf("GIMP is %q in %s", p.Name, p.Dir)
	}
	if p, _ := among(found, "snap:vlc"); p.Name != "VLC Snap" || p.Dir != snap {
		t.Errorf("VLC is %q in %s", p.Name, p.Dir)
	}
}

func TestALockOfAnUntriedProgramStaysOnItsComputer(t *testing.T) {
	for holds, want := range map[string]string{"GPUCache/a": "SingletonLock", "Default/GPUCache/a": "lockfile", "config/Slack/GPUCache/a": "config/*/SingletonLock"} {
		dir := filepath.Join(t.TempDir(), "app")
		write(t, filepath.Join(dir, filepath.FromSlash(holds)), "x")
		if got := cacheExcludes(dir); !slices.Contains(got, path.Join("app", want)) {
			t.Errorf("with %s: %q lacks %s", holds, got, want)
		}
	}
}

func TestAnUntriedProgramLeavesOutCachesAlone(t *testing.T) {
	plain := filepath.Join(t.TempDir(), "kitty")
	write(t, filepath.Join(plain, "logs", "a"), "x")
	if got, want := cacheExcludes(plain), []string{"kitty/Cache", "kitty/cache", "kitty/Caches", "kitty/.cache"}; !slices.Equal(got, want) {
		t.Errorf("excludes = %q, want %q", got, want)
	}
	for _, c := range []struct{ holds, want string }{
		{"Code Cache/a", "Code Cache"}, {"Default/GPUCache/a", "*/GPUCache"}, {"Partitions/x/Code Cache/a", "Partitions/*/Cache"},
		{"config/Slack/GPUCache/a", "config/*/Code Cache"}, {"101/.config/Slack/GPUCache/a", "*/.config/*/GPUCache"},
		{"LocalCache/Roaming/Slack/GPUCache/a", "LocalCache/Roaming/*/GPUCache"}, {"AC/INetCache/a", "AC/INetCache"}, {"common/.cache/a", "*/.cache"},
	} {
		dir := filepath.Join(t.TempDir(), "app")
		write(t, filepath.Join(dir, filepath.FromSlash(c.holds)), "x")
		got := cacheExcludes(dir)
		if !slices.Contains(got, path.Join("app", c.want)) {
			t.Errorf("with %s: %q lacks %s", c.holds, got, c.want)
		}
		for _, line := range got {
			if name := path.Base(line); !strings.Contains(strings.ToLower(name), "cache") && !slices.Contains(chromiumLocks, name) {
				t.Errorf("%s is neither a cache nor a lock", line)
			}
		}
	}
	if got := cacheExcludes(filepath.Join(t.TempDir(), "a[b]")); len(got) > 0 {
		t.Errorf("a folder with a pattern for a name leaves out %q", got)
	}
}
