package programs

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// windowsWith is a Windows computer with these programs in its list and these
// shortcuts in its Start menu.
func windowsWith(t *testing.T, menu string, entries ...uninstallEntry) system {
	t.Helper()
	s := computer(t, "windows")
	s.menus = []string{filepath.Join(s.home, "Start Menu")}
	for name := range strings.SplitSeq(menu, ";") {
		if name != "" {
			write(t, filepath.Join(s.menus[0], name+".lnk"), "")
		}
	}
	s.uninstall = func() []uninstallEntry { return entries }
	return s
}

func TestAnInstalledProgramIsFoundByItsName(t *testing.T) {
	const files = `D:\Program Files\`
	for _, c := range []struct {
		entry        uninstallEntry
		folder, name string
	}{
		{uninstallEntry{name: "Notepad++ (64-bit x64)"}, "Roaming/Notepad++", "Notepad++"},
		{uninstallEntry{name: "OBS Studio"}, "Roaming/obs-studio", "OBS Studio"},
		{uninstallEntry{name: "Audacity 3.4.2"}, "Roaming/audacity", "Audacity"},
		{uninstallEntry{name: "Element", icon: files + `Element\Element.exe,0`}, "Local/Element", "Element"},
		{uninstallEntry{name: "VLC media player", icon: files + `VideoLAN\VLC\vlc.exe`}, "Roaming/vlc", "VLC media player"},
		{uninstallEntry{name: "Microsoft Visual Studio Code (User)", icon: files + `Microsoft VS Code\Code.exe`}, "Roaming/Code", "Microsoft Visual Studio Code"},
		{uninstallEntry{name: "KeePass Password Safe 2.55", uninstall: `"D:\Program Files\KeePass\unins000.exe" /x`, location: `"D:\Program Files\KeePass"`}, "Roaming/KeePass", "KeePass Password Safe"},
		{uninstallEntry{name: "Blender", publisher: "Blender Foundation"}, "Roaming/Blender Foundation/Blender", "Blender"},
		{uninstallEntry{name: "Google Earth Pro", publisher: "Google LLC"}, "Roaming/Google/Earth Pro", "Google Earth Pro"},
		{uninstallEntry{name: "Git", location: files + "Git"}, "Local/Git", "Git"},
	} {
		s := windowsWith(t, "", c.entry)
		dir := filepath.Join(s.home, "AppData", filepath.FromSlash(c.folder))
		write(t, filepath.Join(dir, "settings"), "x")
		if got := s.find(); len(got) != 1 || got[0].Name != c.name || got[0].Dir != dir || got[0].Tried() {
			t.Errorf("%s: found %+v, want %q in %s", c.entry.name, got, c.name, dir)
		}
	}
}

func TestAStrangersFolderIsNotTakenForTheProgram(t *testing.T) {
	for _, c := range []struct {
		entry  uninstallEntry
		folder string
	}{
		{uninstallEntry{name: "R"}, "Roaming/R"},
		{uninstallEntry{name: "Go"}, "Roaming/go"},
		{uninstallEntry{name: "Zed"}, "Roaming/zed"},
		{uninstallEntry{name: "Data"}, "Roaming/Data"},
		{uninstallEntry{name: "Windows"}, "Roaming/Windows"},
		{uninstallEntry{name: "Foxit Reader", icon: `D:\Foxit\Reader.exe`}, "Roaming/Reader"},
		{uninstallEntry{name: "Space Game", icon: `D:\Space\Launcher.exe`}, "Roaming/Launcher"},
		{uninstallEntry{name: "Space Game", icon: `D:\Space\Tetris.exe`}, "Roaming/Tetris"},
		{uninstallEntry{name: "Google Earth", publisher: "Google LLC"}, "Roaming/Earth"},
		{uninstallEntry{name: "Google Earth", publisher: "Google LLC"}, "Local/Google/Chrome"},
		{uninstallEntry{name: "Google Earth", publisher: "Google LLC"}, "Roaming/Keyhole/Google Earth"},
		{uninstallEntry{name: "Notes for Slack"}, "Roaming/Slack"},
		{uninstallEntry{name: "Micro", publisher: "Tiny Tools"}, "Roaming/Microsoft/Windows"},
		{uninstallEntry{name: "Adobe Installer", publisher: "Adobe Inc."}, "Roaming/Adobe/Installer"},
	} {
		s := windowsWith(t, c.entry.name, c.entry)
		write(t, filepath.Join(s.home, "AppData", filepath.FromSlash(c.folder), "settings"), "x")
		if got := s.find(); len(got) != 1 || got[0].Dir != "" {
			t.Errorf("%s takes %s: %+v", c.entry.name, c.folder, got)
		}
	}
}

func TestTheFolderAProgramIsInstalledInIsNotItsData(t *testing.T) {
	s := windowsWith(t, "Discord")
	local, roaming := filepath.Join(s.local, "Discord"), filepath.Join(s.config, "discord")
	write(t, filepath.Join(local, "app-1.0", "Discord.exe"), "x")
	s.uninstall = func() []uninstallEntry {
		return []uninstallEntry{{name: "Discord", uninstall: filepath.Join(local, "Update.exe") + " --uninstall"}}
	}
	if got := s.find(); len(got) != 1 || got[0].Dir != "" {
		t.Errorf("found %+v, want Discord without a folder", got)
	}
	write(t, filepath.Join(roaming, "settings.json"), "{}")
	if got := s.find(); len(got) != 1 || got[0].Dir != roaming || len(got[0].Elsewhere()) > 0 {
		t.Errorf("found %+v, want Discord in %s alone", got, roaming)
	}
}

func TestAFolderInLocalIsNamedNextToTheOneInRoaming(t *testing.T) {
	s := windowsWith(t, "", uninstallEntry{name: "Audacity"})
	roaming, local := filepath.Join(s.config, "audacity"), filepath.Join(s.local, "Audacity")
	write(t, filepath.Join(roaming, "a"), "x")
	write(t, filepath.Join(local, "a"), "x")
	if got := s.find(); len(got) != 1 || got[0].Dir != roaming || !slices.Equal(got[0].Elsewhere(), []string{local}) {
		t.Errorf("found %+v, want %s with %s elsewhere", got, roaming, local)
	}
}

func TestAFolderTwoProgramsAnswerToGoesToTheOneItIsNamedAfter(t *testing.T) {
	s := windowsWith(t, "Zoom;Zoom Outlook Plugin;Acme Draw;Acme Paint",
		uninstallEntry{name: "Zoom Outlook Plugin", icon: `D:\Zoom\Zoom.exe`}, uninstallEntry{name: "Zoom"},
		uninstallEntry{name: "Acme Draw", icon: `D:\Acme\Acme.exe`}, uninstallEntry{name: "Acme Paint", icon: `D:\Acme\Acme.exe`})
	zoom := filepath.Join(s.config, "Zoom")
	write(t, filepath.Join(zoom, "a"), "x")
	write(t, filepath.Join(s.config, "Acme", "a"), "x")
	dirs := map[string]string{}
	for _, p := range s.find() {
		dirs[p.Name] = p.Dir
	}
	if len(dirs) != 4 || dirs["Zoom"] != zoom || dirs["Zoom Outlook Plugin"] != "" || dirs["Acme Draw"] != "" || dirs["Acme Paint"] != "" {
		t.Errorf("found %q, want a folder for Zoom alone", dirs)
	}
}

func TestOnlyProgramsPeopleLookForAreListed(t *testing.T) {
	s := windowsWith(t, "Paint.NET;LibreOffice Writer;Visual Studio Code;Microsoft Visual C++ 2015-2022 Redistributable;Firefox;Zen;BombVault",
		uninstallEntry{name: "Paint.NET"},
		uninstallEntry{name: "LibreOffice 24.2.0.3"},
		uninstallEntry{name: "Microsoft Visual Studio Code (User)"},
		uninstallEntry{name: "Paint.NET (x64)"},
		uninstallEntry{name: "Microsoft Visual C++ 2015-2022 Redistributable (x64) - 14.38.33130"},
		uninstallEntry{name: "NVIDIA Graphics Driver 551.23"},
		uninstallEntry{name: "Microsoft Edge WebView2-Laufzeit"},
		uninstallEntry{name: "Windows SDK AddOn"},
		uninstallEntry{name: "Universal CRT Headers Libraries and Sources"},
		uninstallEntry{name: "Paint.NET Update", part: true},
		uninstallEntry{name: "Mozilla Firefox (x64 de)"},
		uninstallEntry{name: "Zen Browser"},
		uninstallEntry{name: "Opera Stable 105.0.4970.21"},
		uninstallEntry{name: "BombVault"},
		uninstallEntry{name: ""},
	)
	if got, want := ids(s.find()), []string{"app:libreoffice", "app:microsoftvisualstudiocode", "app:paintnet"}; !slices.Equal(got, want) {
		t.Errorf("found %q, want %q", got, want)
	}
}

func TestANameFromTheRegistryIsShownWithoutHiddenCharacters(t *testing.T) {
	s := windowsWith(t, "Evil name", uninstallEntry{name: "Evil\u202e \x00name\n"})
	if got := s.find(); len(got) != 1 || got[0].Name != "Evil name" {
		t.Errorf("found %+v", got)
	}
}

const storeManifest = `<?xml version="1.0" encoding="utf-8"?>
<Package xmlns="http://schemas.microsoft.com/appx/manifest/foundation/windows10" xmlns:uap="http://schemas.microsoft.com/appx/manifest/uap/windows10">
  <Properties><DisplayName>ms-resource:AppName</DisplayName><Logo>Assets\StoreLogo.png</Logo></Properties>
  <Applications><Application Id="App"><uap:VisualElements %s Square44x44Logo="Assets\Tile.png"/></Application></Applications>
</Package>`

func TestAnAppFromTheStoreIsFoundByItsPackage(t *testing.T) {
	s := computer(t, "windows")
	if !onDrive(s.home) {
		t.Skip("a package lies on a drive")
	}
	root := func(name, attr string) string {
		dir := filepath.Join(s.home, "WindowsApps", name)
		write(t, filepath.Join(dir, "AppxManifest.xml"), strings.Replace(storeManifest, "%s", attr, 1))
		return dir
	}
	packages := []storePackage{
		{"Maker.Calculator_abc", "Calculator", root("calc", "")},
		{"Maker.Plain_abc", "", root("plain", "")},
		{"Maker.Hidden_abc", "Hidden", root("hidden", `AppListEntry="none"`)},
		{"Microsoft.WindowsStore_abc", "Store", root("store", "")},
		{"Maker.Never_abc", "Never started", root("never", "")},
		{"../Strangers_abc", "Up", root("up", "")},
	}
	for _, p := range packages {
		if p.name != "Never started" {
			write(t, filepath.Join(s.local, "Packages", p.family, "LocalState", "a"), "x")
		}
	}
	write(t, filepath.Join(s.home, "WindowsApps", "calc", "Assets", "Tile.scale-200.png"), "x")
	s.store = func() []storePackage { return packages }
	found := s.find()
	if got := ids(found); !slices.Equal(got, []string{"store:Maker.Calculator_abc", "store:Maker.Plain_abc"}) {
		t.Fatalf("found %q", got)
	}
	if p := found[0]; p.Name != "Calculator" || p.Dir != filepath.Join(s.local, "Packages", "Maker.Calculator_abc") || !p.HasIcon() {
		t.Errorf("found %+v", p)
	}
	if found[1].Name != "Plain" {
		t.Errorf("a package without a readable name is called %q", found[1].Name)
	}

	s.menus = []string{filepath.Join(s.home, "Start Menu")}
	write(t, filepath.Join(s.menus[0], "Calculator.lnk"), "")
	s.uninstall = func() []uninstallEntry { return []uninstallEntry{{name: "Calculator"}} }
	if p, _ := among(s.find(), "store:Maker.Calculator_abc"); p.Name != "Calculator Store" {
		t.Errorf("next to a program of the same name it is called %q", p.Name)
	}
}
