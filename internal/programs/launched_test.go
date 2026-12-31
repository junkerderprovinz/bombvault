package programs

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fill puts a file into each of the folders below the home.
func (s system) fill(t *testing.T, folders ...string) {
	t.Helper()
	for _, folder := range folders {
		write(t, filepath.Join(s.home, filepath.FromSlash(folder), "settings"), "x")
	}
}

func TestALaunchedProgramIsFoundByItsFolder(t *testing.T) {
	for _, c := range []struct{ id, name, folder string }{
		{"obsidian", "Obsidian", ".config/obsidian"},
		{"signal-desktop", "Signal", ".config/Signal"},
		{"org.keepassxc.KeePassXC", "KeePassXC", ".config/keepassxc"},
		{"gimp", "GNU Image Manipulation Program", ".config/GIMP"},
		{"discord", "Discord", ".config/discord"},
		{"spotify", "Spotify", ".config/spotify"},
		{"steam", "Steam", ".local/share/Steam"},
		{"steam", "Steam Client", ".steam"},
		{"zoom", "Zoom Workplace", ".zoom"},
		{"mpv", "mpv Media Player", ".local/share/mpv"},
		{"org.telegram.desktop", "Telegram", ".local/share/TelegramDesktop"},
		{"org.gnome.Music", "Music", ".local/share/gnome-music"},
		{"com.acme.Draw", "Acme Draw", ".config/Acme/Draw"},
		{"com.acme.Draw", "Draw", ".config/com.acme.Draw"},
	} {
		s := desktop(t)
		s.launch(t, c.id, "Name="+c.name)
		s.fill(t, c.folder)
		if got, want := s.find(), filepath.Join(s.home, filepath.FromSlash(c.folder)); len(got) != 1 || got[0].Dir != want || got[0].Tried() {
			t.Errorf("%s: found %+v, want %s", c.id, got, want)
		}
	}
}

func TestALauncherDoesNotTakeAStrangersFolder(t *testing.T) {
	for _, c := range []struct{ id, name, folder string }{
		{"r", "R", ".config/R"},
		{"obs", "Studio", ".config/obs"},
		{"ssh", "SSH Askpass", ".ssh"},
		{"org.acme.Fonts", "Fonts", ".local/share/fonts"},
		{"org.acme.Icons", "Icons", ".icons"},
		{"org.acme.Desktop", "Acme", ".config/desktop"},
		{"notes", "Notes for Slack", ".config/Slack"},
		{"obsidian", "Obsidian", "Obsidian"},
		{"code-notes", "Code Notes", ".config/Code/User/snippets"},
	} {
		s := desktop(t)
		s.launch(t, c.id, "Name="+c.name)
		s.fill(t, c.folder)
		for _, p := range s.find() {
			if p.Name == c.name && p.Dir != "" {
				t.Errorf("%s takes %s", c.name, p.Dir)
			}
		}
	}
}

func TestALauncherNeverLeadsToALinkOrToBombVault(t *testing.T) {
	s := desktop(t)
	s.fill(t, "Documents", ".config/bombvault")
	link(t, filepath.Join(s.home, "Documents"), filepath.Join(s.config, "obsidian"))
	s.launch(t, "obsidian", "Name=Obsidian")
	s.launch(t, ownFlatpak, "Name=BombVault")
	if got := s.find(); len(got) != 1 || got[0].Name != "Obsidian" || got[0].Dir != "" {
		t.Errorf("found %+v, want Obsidian without a folder", got)
	}
}

func TestTheFolderALaunchedProgramIsInstalledInIsNotItsData(t *testing.T) {
	s := desktop(t)
	s.fill(t, ".local/share/toolbox", ".config/toolbox")
	s.launch(t, "toolbox", "Name=Toolbox", "Exec="+filepath.Join(s.share, "toolbox", "bin", "toolbox")+" %u")
	if got := s.find(); len(got) != 1 || got[0].Dir != filepath.Join(s.config, "toolbox") || len(got[0].Elsewhere()) > 0 {
		t.Errorf("found %+v, want .config/toolbox alone", got)
	}
}

func TestASecondFolderOfALaunchedProgramIsNamed(t *testing.T) {
	s := desktop(t)
	s.fill(t, ".local/share/remmina", ".config/remmina", ".remmina")
	s.launch(t, "org.remmina.Remmina", "Name=Remmina")
	want := []string{filepath.Join(s.share, "remmina"), filepath.Join(s.home, ".remmina")}
	if got := s.find(); len(got) != 1 || got[0].Dir != filepath.Join(s.config, "remmina") || !slices.Equal(got[0].Elsewhere(), want) {
		t.Errorf("found %+v, want .config/remmina with %q elsewhere", got, want)
	}
}

func TestAFolderTwoLaunchersAnswerToGoesToTheOneItIsNamedAfter(t *testing.T) {
	s := desktop(t)
	s.fill(t, ".config/zoom", ".config/acme")
	s.launch(t, "org.plugin.zoom", "Name=Meeting Plugin")
	s.launch(t, "us.zoom.Client", "Name=Zoom")
	s.launch(t, "org.draw.acme", "Name=Draw")
	s.launch(t, "org.sketch.acme", "Name=Sketch")
	dirs := map[string]string{}
	for _, p := range s.find() {
		dirs[p.Name] = p.Dir
	}
	if len(dirs) != 4 || dirs["Zoom"] != filepath.Join(s.config, "zoom") || dirs["Meeting Plugin"]+dirs["Draw"]+dirs["Sketch"] != "" {
		t.Errorf("found %q, want a folder for Zoom alone", dirs)
	}
}

func TestADesktopsProgramThatLosesItsFolderIsNotOffered(t *testing.T) {
	s := desktop(t)
	s.fill(t, ".config/acme")
	s.launch(t, "acme", "Name=Acme")
	s.launch(t, "org.settings.acme", "Name=Acmes Helper", "Categories=GNOME;Utility;")
	if got := s.find(); len(got) != 1 || got[0].Name != "Acme" {
		t.Errorf("found %+v, want Acme alone", got)
	}
}

// shipped are the launchers Debian and Ubuntu install with GNOME and KDE, by
// id, name and categories, with what else decides behind them.
const shipped = `
com.raggesilver.BlackBox|Black Box|GNOME;GTK;System;TerminalEmulator;
debian-uxterm|UXTerm|System;TerminalEmulator;
debian-xterm|XTerm|System;TerminalEmulator;
gimp|GNU Image Manipulation Program|Graphics;2DGraphics;RasterGraphics;GTK;
gnome-language-selector|Language Support|GNOME;GTK;Settings;DesktopSettings;X-GNOME-Settings-Panel;
gnome-session-properties|Startup Applications|GTK;GNOME;Settings;X-GNOME-PersonalSettings;|OnlyShowIn=GNOME;Unity;
im-config|Input Method|Settings
kdesystemsettings|KDE System Settings|Qt;KDE;Settings;
konqbrowser|Konqueror|Qt;KDE;Network;WebBrowser;
libreoffice-calc|LibreOffice Calc|Office;Spreadsheet;
libreoffice-startcenter|LibreOffice|Office;X-Red-Hat-Base;X-SuSE-Core-Office;
libreoffice-writer|LibreOffice Writer|Office;WordProcessor;
nm-connection-editor|Advanced Network Configuration|GNOME;GTK;Settings;X-GNOME-NetworkSettings;
org.freedesktop.IBus.Setup|IBus Preferences|Settings;
org.freedesktop.MalcontentControl|Parental Controls|GTK;GNOME;System;
org.gnome.Calculator|Calculator|GNOME;GTK;Utility;Calculator;
org.gnome.Calendar|Calendar|GNOME;GTK;Office;Calendar;Core;
org.gnome.DejaDup|Backups|Utility;Archiving;GNOME;GTK;X-GNOME-Utilities;
org.gnome.DiskUtility|Disks|GNOME;GTK;Utility;X-GNOME-Utilities;
org.gnome.Evince|Document Viewer|GNOME;GTK;Office;Viewer;Graphics;2DGraphics;VectorGraphics;
org.gnome.Evolution|Evolution|GNOME;GTK;Office;Email;Calendar;ContactManagement;
org.gnome.FileRoller|File Roller|GTK;GNOME;Utility;Archiving;Compression;
org.gnome.Logs|Logs|GTK;GNOME;System;Monitor;Utility;X-GNOME-Utilities;
org.gnome.Nautilus|Files|GNOME;GTK;Utility;Core;FileManager;
org.gnome.Settings|Settings|GNOME;GTK;Settings;|OnlyShowIn=GNOME;
org.gnome.Software|Software|GNOME;GTK;System;PackageManager;
org.gnome.SystemMonitor|System Monitor|GNOME;GTK;System;Monitor;
org.gnome.Terminal|Terminal|GNOME;GTK;System;TerminalEmulator;Utility;|OnlyShowIn=GNOME;Unity;
org.gnome.Tour|Tour|GNOME;GTK;Documentation;Utility;|OnlyShowIn=GNOME;
org.gnome.baobab|Disk Usage Analyzer|GTK;GNOME;System;Filesystem;Utility;
org.gnome.font-viewer|Fonts|GTK;GNOME;Utility;
org.gnome.seahorse.Application|Passwords and Keys|GNOME;GTK;Security;Utility;DesktopSettings;
org.kde.discover|Discover|Qt;KDE;System;
org.kde.dolphin|Dolphin|Qt;KDE;System;FileTools;FileManager;
org.kde.kate|Kate|Qt;KDE;Utility;TextEditor;Development;
org.kde.kcalc|KCalc|Qt;KDE;Utility;Calculator;
org.kde.kdeconnect.app|KDE Connect|Qt;KDE;Network
org.kde.kdeconnect.sms|KDE Connect SMS|Qt;KDE;Network;InstantMessaging
org.kde.kinfocenter|Info Center|Qt;KDE;System;Documentation;|OnlyShowIn=KDE;
org.kde.konsole|Konsole|Qt;KDE;System;TerminalEmulator;
org.kde.kwalletmanager|KWalletManager|Qt;KDE;System;Security;
org.kde.okular|Okular|Qt;KDE;Graphics;Office;Viewer;
org.kde.partitionmanager|KDE Partition Manager|System;Filesystem;KDE;Qt;
org.kde.spectacle|Spectacle|Qt;KDE;Utility;
simple-scan|Document Scanner|GNOME;GTK;Graphics;Scanning;
software-properties-gtk|Software & Updates|GNOME;GTK;Settings;X-GNOME-SystemSettings;
systemsettings|System Settings|Qt;KDE;Settings;|OnlyShowIn=KDE;
transmission-gtk|Transmission|Network;FileTransfer;P2P;GTK;
update-manager|Software Updater|System;Settings;
usb-creator-gtk|Startup Disk Creator|System;Settings;GTK;HardwareSettings;
vim|Vim|Utility;TextEditor;|Terminal=true
yelp|Help|GNOME;GTK;Core;Documentation;Utility;|OnlyShowIn=GNOME;Unity;
`

func TestTheToolsOfADesktopStayOutOfThePicker(t *testing.T) {
	s := desktop(t)
	for line := range strings.Lines(strings.TrimSpace(shipped)) {
		parts := strings.Split(strings.TrimSpace(line), "|")
		s.launch(t, parts[0], append([]string{"Name=" + parts[1], "Categories=" + parts[2]}, parts[3:]...)...)
	}
	if got, want := ids(s.find()), []string{"app:gnuimagemanipulationprogram", "app:libreoffice", "app:transmission"}; !slices.Equal(got, want) {
		t.Errorf("on a new computer: found %q, want %q", got, want)
	}
	s.fill(t, ".config/evolution", ".config/kdeconnect", ".config/libreoffice", ".config/konsole", ".local/share/fonts",
		".local/share/kate", ".local/share/keyrings", ".local/share/org.gnome.Settings", ".local/share/dolphin")
	want := []string{"app:evolution", "app:gnuimagemanipulationprogram", "app:kate", "app:kdeconnect", "app:transmission", "list:libreoffice"}
	if got := ids(s.find()); !slices.Equal(got, want) {
		t.Errorf("in use: found %q, want %q", got, want)
	}
}

func TestASystemToolPeopleWorkInIsFound(t *testing.T) {
	s := desktop(t)
	s.launch(t, "virtualbox", "Name=Oracle VirtualBox", "Categories=Emulator;System;")
	s.fill(t, ".config/VirtualBox")
	if got := s.find(); len(got) != 1 || got[0].Dir != filepath.Join(s.config, "VirtualBox") {
		t.Errorf("found %+v, want VirtualBox", got)
	}
}

func TestASandboxedSystemToolIsNotOffered(t *testing.T) {
	s := desktop(t)
	s.launch(t, "snap-store_snap-store", "Name=App Center", "Categories=System;PackageManager;", "X-SnapInstanceName=snap-store")
	s.fill(t, "snap/snap-store")
	if got := s.find(); len(got) > 0 {
		t.Errorf("found %+v", got)
	}
}

func TestAnEntryThatStartsAnotherProgramNeedsAFolder(t *testing.T) {
	s := desktop(t)
	s.launch(t, "Celeste", "Name=Celeste", "Exec=steam steam://rungameid/504230", "Categories=Game;")
	s.launch(t, "Hades", "Name=Hades", "Exec=steam steam://rungameid/1145360", "Categories=Game;")
	s.launch(t, "chrome-abc-Default", "Name=Web Notes", "Exec=/opt/google/chrome/google-chrome --profile-directory=Default --app-id=abc")
	s.fill(t, ".local/share/Celeste")
	if got := s.find(); len(got) != 1 || got[0].Name != "Celeste" {
		t.Errorf("found %+v, want Celeste alone", got)
	}
}

func TestATriedProgramIsNotFoundAgainByItsLauncher(t *testing.T) {
	s := desktop(t)
	for id, name := range map[string]string{
		"firefox": "Firefox Web Browser", "firefox-esr": "Firefox ESR", "google-chrome": "Google Chrome", "chromium-browser": "Chromium Web Browser",
		"brave-browser": "Brave Web Browser", "org.mozilla.Thunderbird": "Thunderbird Mail", "com.vivaldi.Vivaldi": "Vivaldi", "net.betterbird.Betterbird": "Betterbird",
	} {
		s.launch(t, id, "Name="+name)
	}
	if got := s.find(); len(got) > 0 {
		t.Errorf("found %q", ids(got))
	}
}

func TestAProgramOfTheListAndOfALauncherIsShownOnce(t *testing.T) {
	s := desktop(t)
	s.launch(t, "code", "Name=Visual Studio Code")
	s.launch(t, "filezilla", "Name=FileZilla")
	s.launch(t, "org.kde.kate", "Name=Kate")
	s.launch(t, "org.kde.kate.flatpak", "Name=Kate", "X-Flatpak=org.kde.kate")
	s.fill(t, ".config/Code/User/snippets", ".config/filezilla", ".local/share/kate", ".var/app/org.kde.kate")
	write(t, filepath.Join(s.config, "filezilla", "filezilla.xml"), "x")
	found := s.find()
	if got, want := ids(found), []string{"app:kate", "flatpak:org.kde.kate", "list:filezilla", "list:vscode"}; !slices.Equal(got, want) {
		t.Fatalf("found %q, want %q", got, want)
	}
	seen := map[string]bool{}
	for _, p := range found {
		if seen[p.Dir] {
			t.Errorf("%s is offered twice", p.Dir)
		}
		seen[p.Dir] = true
	}
}

func TestALaunchedProgramShowsItsIcon(t *testing.T) {
	s := desktop(t)
	s.launch(t, "obsidian", "Name=Obsidian", "Icon=obsidian")
	icon := filepath.Join(s.data[0], "icons", "hicolor", "scalable", "apps", "obsidian.svg")
	write(t, icon, "<svg/>")
	if got := s.find(); len(got) != 1 || got[0].IconFile.Path != icon {
		t.Errorf("found %+v, want the icon %s", got, icon)
	}
}
