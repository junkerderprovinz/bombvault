package programs

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const oneProfile = "[Profile0]\nName=default\nIsRelative=1\nPath=abc.default\n"

func write(t *testing.T, file, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// computer is a system whose folders all lie below a temporary one.
func computer(t *testing.T, goos string) system {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := system{goos: goos, home: home, config: filepath.Join(home, ".config"), share: filepath.Join(home, ".local", "share")}
	if goos == "windows" {
		s.config, s.local = filepath.Join(home, "AppData", "Roaming"), filepath.Join(home, "AppData", "Local")
	}
	return s
}

func TestEveryPlaceAProgramKeepsItsDataInIsFound(t *testing.T) {
	const user = "User Data"
	for goos, places := range map[string]map[string]string{
		"windows": {
			"AppData/Roaming/Mozilla/Firefox": "Firefox",
			"AppData/Local/Packages/Mozilla.Firefox_n80bbvh6b1yt2/LocalCache/Roaming/Mozilla/Firefox": "Firefox Store",
			"AppData/Roaming/librewolf":                         "LibreWolf",
			"AppData/Roaming/Waterfox":                          "Waterfox",
			"AppData/Roaming/Floorp":                            "Floorp",
			"AppData/Roaming/zen":                               "Zen",
			"AppData/Roaming/Thunderbird":                       "Thunderbird",
			"AppData/Roaming/Mailspring":                        "Mailspring",
			"AppData/Local/Google/Chrome/" + user:               "Google Chrome",
			"AppData/Local/Chromium/" + user:                    "Chromium",
			"AppData/Local/Microsoft/Edge/" + user:              "Microsoft Edge",
			"AppData/Local/BraveSoftware/Brave-Browser/" + user: "Brave",
			"AppData/Local/Vivaldi/" + user:                     "Vivaldi",
			"AppData/Roaming/Opera Software/Opera Stable":       "Opera",
			"AppData/Roaming/Opera Software/Opera GX Stable":    "Opera GX",
		},
		"darwin": {
			"Library/Application Support/Firefox":                     "Firefox",
			"Library/Application Support/librewolf":                   "LibreWolf",
			"Library/Application Support/Waterfox":                    "Waterfox",
			"Library/Application Support/Floorp":                      "Floorp",
			"Library/Application Support/zen":                         "Zen",
			"Library/Thunderbird":                                     "Thunderbird",
			"Library/Application Support/Mailspring":                  "Mailspring",
			"Library/Application Support/Google/Chrome":               "Google Chrome",
			"Library/Application Support/Chromium":                    "Chromium",
			"Library/Application Support/Microsoft Edge":              "Microsoft Edge",
			"Library/Application Support/BraveSoftware/Brave-Browser": "Brave",
			"Library/Application Support/Vivaldi":                     "Vivaldi",
			"Library/Application Support/com.operasoftware.Opera":     "Opera",
			"Library/Application Support/com.operasoftware.OperaGX":   "Opera GX",
		},
		"linux": {
			".mozilla/firefox":                                    "Firefox",
			".config/mozilla/firefox":                             "Firefox",
			"snap/firefox/common/.mozilla/firefox":                "Firefox Snap",
			".var/app/org.mozilla.firefox/.mozilla/firefox":       "Firefox Flatpak",
			".var/app/org.mozilla.firefox/config/mozilla/firefox": "Firefox Flatpak",
			".librewolf":                  "LibreWolf",
			".config/librewolf/librewolf": "LibreWolf",
			".var/app/io.gitlab.librewolf-community/.librewolf":                 "LibreWolf Flatpak",
			".var/app/io.gitlab.librewolf-community/config/librewolf/librewolf": "LibreWolf Flatpak",
			".waterfox": "Waterfox",
			".var/app/net.waterfox.waterfox/.waterfox": "Waterfox Flatpak",
			".floorp":                              "Floorp",
			".config/floorp":                       "Floorp",
			".var/app/one.ablaze.floorp/.floorp":   "Floorp Flatpak",
			".zen":                                 "Zen",
			".config/zen":                          "Zen",
			".var/app/app.zen_browser.zen/.zen":    "Zen Flatpak",
			".thunderbird":                         "Thunderbird",
			".config/thunderbird":                  "Thunderbird",
			"snap/thunderbird/common/.thunderbird": "Thunderbird Snap",
			".var/app/org.mozilla.Thunderbird/.thunderbird":                 "Thunderbird Flatpak",
			".var/app/org.mozilla.thunderbird/.thunderbird":                 "Thunderbird Flatpak",
			".var/app/eu.betterbird.Betterbird/.thunderbird":                "Betterbird Flatpak",
			".config/Mailspring":                                            "Mailspring",
			".var/app/com.getmailspring.Mailspring/config/Mailspring":       "Mailspring Flatpak",
			".config/google-chrome":                                         "Google Chrome",
			".var/app/com.google.Chrome/config/google-chrome":               "Google Chrome Flatpak",
			".config/chromium":                                              "Chromium",
			"snap/chromium/common/chromium":                                 "Chromium Snap",
			".var/app/org.chromium.Chromium/config/chromium":                "Chromium Flatpak",
			".config/microsoft-edge":                                        "Microsoft Edge",
			".var/app/com.microsoft.Edge/config/microsoft-edge":             "Microsoft Edge Flatpak",
			".config/BraveSoftware/Brave-Browser":                           "Brave",
			".var/app/com.brave.Browser/config/BraveSoftware/Brave-Browser": "Brave Flatpak",
			".config/vivaldi":                                               "Vivaldi",
			".var/app/com.vivaldi.Vivaldi/config/vivaldi":                   "Vivaldi Flatpak",
			".config/opera":                                                 "Opera",
			".var/app/com.opera.Opera/config/opera":                         "Opera Flatpak",
		},
	} {
		if s := computer(t, goos); len(s.places()) != len(places) {
			t.Errorf("%s: %d places, %d of them tried", goos, len(s.places()), len(places))
		}
		for place, name := range places {
			t.Run(goos+"/"+place, func(t *testing.T) {
				s := computer(t, goos)
				dir := filepath.Join(s.home, filepath.FromSlash(place))
				write(t, filepath.Join(dir, "profiles.ini"), oneProfile)
				write(t, filepath.Join(dir, "Local State"), "{}")
				write(t, filepath.Join(dir, "config.json"), "{}")
				if got := s.find(); len(got) != 1 || got[0].Name != name || got[0].Dir != dir {
					t.Errorf("found %v, want %s in %s", got, name, dir)
				}
			})
		}
	}
}

func TestAFolderWithoutTheProgramsOwnFileIsNoProgram(t *testing.T) {
	for _, goos := range []string{"windows", "darwin", "linux"} {
		s := computer(t, goos)
		for _, p := range s.places() {
			for _, f := range []family{mozilla, chromium, electron} {
				if f != p.family {
					write(t, filepath.Join(p.Dir, f.marker()), "")
				}
			}
		}
		if got := s.find(); len(got) > 0 {
			t.Errorf("%s: found %v", goos, got)
		}
	}
}

func TestOfTwoFoldersOfOneProgramTheOneItReadsIsOffered(t *testing.T) {
	s := computer(t, "linux")
	old := filepath.Join(s.home, ".mozilla", "firefox")
	write(t, filepath.Join(old, "profiles.ini"), oneProfile)
	write(t, filepath.Join(s.config, "mozilla", "firefox", "profiles.ini"), oneProfile)
	if got := s.find(); len(got) != 1 || got[0].Dir != old {
		t.Errorf("found %v, want only %s", got, old)
	}
}

func TestAProgramIsKnownByItsFolderBeforeTheFolderIsThere(t *testing.T) {
	s := computer(t, "windows")
	dir := filepath.Join(s.config, "Mozilla", "Firefox")
	if p, ok := s.at(dir); !ok || p.Name != "Firefox" {
		t.Errorf("at %s = %v, %v", dir, p, ok)
	}
	for _, other := range []string{filepath.Dir(dir), filepath.Join(dir, "Profiles"), s.home} {
		if p, ok := s.at(other); ok {
			t.Errorf("%s passes for the folder of %v", other, p)
		}
	}
}

func TestProfilesOutsideTheFolderAreNamed(t *testing.T) {
	s := computer(t, "windows")
	dir := filepath.Join(s.config, "Mozilla", "Firefox")
	work := filepath.Join(s.home, "work profile")
	write(t, filepath.Join(dir, "profiles.ini"),
		"[Install308046B0AF4A39CB]\nDefault=Profiles/abc.default\n\n"+
			"[Profile1]\nName=work\nIsRelative=0\nPath="+work+"\n\n"+
			"[Profile2]\r\nName=moved\r\nIsRelative=0\r\nPath="+filepath.Join(dir, "Profiles", "moved")+"\r\n\r\n"+
			"[Profile3]\nName=alias\nIsRelative=0\nPath=AAAAAAFuAAIAAQ\n\n"+
			"[Profile0]\nName=default\nIsRelative=1\nPath=Profiles/abc.default\n")
	if got, want := (Program{Dir: dir}).Elsewhere(), []string{work, "alias"}; !slices.Equal(got, want) {
		t.Errorf("elsewhere = %q, want %q", got, want)
	}
}

func TestExcludesFollowWhereTheProfilesLie(t *testing.T) {
	for profile, want := range map[string]string{
		"abc.default":          "Firefox/*/parent.lock",
		"Profiles/abc.default": "Firefox/Profiles/*/parent.lock",
	} {
		dir := filepath.Join(t.TempDir(), "Firefox")
		write(t, filepath.Join(dir, "profiles.ini"), "[Profile0]\nName=default\nIsRelative=1\nPath="+profile+"\n")
		if got := (Program{Dir: dir}).Excludes(); !slices.Contains(got, want) {
			t.Errorf("%s: excludes = %q, want %s among them", profile, got, want)
		}
	}
}

func TestAProgramIsOpenWhileItHoldsAnyOfItsProfiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Firefox")
	outside := filepath.Join(t.TempDir(), "work")
	write(t, filepath.Join(dir, "profiles.ini"), "[Profile0]\nName=work\nIsRelative=0\nPath="+outside+"\n")
	p := Program{Name: "Firefox", Dir: dir}
	for _, profile := range []string{filepath.Join(dir, "Profiles", "abc.default"), filepath.Join(dir, "unlisted"), outside} {
		if err := os.MkdirAll(profile, 0o700); err != nil {
			t.Fatal(err)
		}
		release := holdProfile(t, profile)
		if !p.Open() {
			t.Errorf("%s is held and the program passes for closed", profile)
		}
		release()
		if p.Open() {
			t.Errorf("the program passes for open once %s is let go", profile)
		}
	}
}

func TestAProgramWithoutAFolderIsClosed(t *testing.T) {
	if (Program{Dir: filepath.Join(t.TempDir(), "Firefox")}).Open() {
		t.Error("a program that was never started passes for open")
	}
}

func chrome(t *testing.T) Program {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "google-chrome")
	write(t, filepath.Join(dir, "Local State"), "{}")
	return Program{Name: "Google Chrome", Dir: dir, family: chromium}
}

func TestAChromiumBrowserLeavesOutItsLocksAndCachesAlone(t *testing.T) {
	got := chrome(t).Excludes()
	for _, want := range []string{
		"google-chrome/SingletonLock", "google-chrome/lockfile", "google-chrome/ShaderCache",
		"google-chrome/*/Cache", "google-chrome/*/Code Cache", "google-chrome/*/Storage/ext/*/*/GPUCache",
	} {
		if !slices.Contains(got, want) {
			t.Errorf("%s is not left out: %q", want, got)
		}
	}
	for _, line := range got {
		for _, kept := range []string{"Login Data", "Bookmarks", "Network", "CacheStorage", "ScriptCache", "Local State", "Extensions"} {
			if filepath.Base(line) == kept {
				t.Errorf("%s leaves out what only the backup has", line)
			}
		}
	}
}

func TestAChromiumBrowserIsOpenWhileItHoldsItsFolder(t *testing.T) {
	p := chrome(t)
	if p.Open() {
		t.Fatal("a browser nobody started passes for open")
	}
	side := filepath.Join(p.Dir, "_side_profiles", "a1")
	if err := os.MkdirAll(side, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{p.Dir, side} {
		release := holdChromium(t, dir)
		if !p.Open() {
			t.Errorf("%s is held and the browser passes for closed", dir)
		}
		release()
		if p.Open() {
			t.Errorf("the browser passes for open once %s is let go", dir)
		}
	}
}

func TestOnlyMozillaKeepsPasswordsReadableOnAnotherComputer(t *testing.T) {
	for _, p := range computer(t, "linux").places() {
		if p.Bound() != (p.family != mozilla) {
			t.Errorf("%s: bound = %v", p.Name, p.Bound())
		}
	}
}

func TestOnlyChromiumOnWindowsHasToBeClosedForItsBackup(t *testing.T) {
	for goos, want := range map[string]bool{"windows": true, "darwin": false, "linux": false} {
		s := computer(t, goos)
		for _, p := range s.places() {
			write(t, filepath.Join(p.Dir, p.family.marker()), oneProfile)
		}
		for _, p := range s.find() {
			if got := p.CloseFirst(); got != (want && p.family != mozilla) {
				t.Errorf("%s on %s: close first = %v", p.Name, goos, got)
			}
		}
	}
}
