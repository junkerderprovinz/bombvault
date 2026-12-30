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
	s := system{goos: goos, home: home, config: filepath.Join(home, ".config")}
	if goos == "windows" {
		s.config, s.local = filepath.Join(home, "AppData", "Roaming"), filepath.Join(home, "AppData", "Local")
	}
	return s
}

func TestEveryPlaceAProgramKeepsItsProfilesInIsFound(t *testing.T) {
	for goos, places := range map[string]map[string]string{
		"windows": {
			"AppData/Roaming/Mozilla/Firefox": "Firefox",
			"AppData/Roaming/Thunderbird":     "Thunderbird",
			"AppData/Local/Packages/Mozilla.Firefox_n80bbvh6b1yt2/LocalCache/Roaming/Mozilla/Firefox": "Firefox Store",
		},
		"darwin": {
			"Library/Application Support/Firefox": "Firefox",
			"Library/Thunderbird":                 "Thunderbird",
		},
		"linux": {
			".mozilla/firefox":                                    "Firefox",
			".config/mozilla/firefox":                             "Firefox",
			"snap/firefox/common/.mozilla/firefox":                "Firefox Snap",
			".var/app/org.mozilla.firefox/.mozilla/firefox":       "Firefox Flatpak",
			".var/app/org.mozilla.firefox/config/mozilla/firefox": "Firefox Flatpak",
			".thunderbird":                                        "Thunderbird",
			".config/thunderbird":                                 "Thunderbird",
			"snap/thunderbird/common/.thunderbird":                "Thunderbird Snap",
			".var/app/org.mozilla.Thunderbird/.thunderbird":       "Thunderbird Flatpak",
			".var/app/org.mozilla.thunderbird/.thunderbird":       "Thunderbird Flatpak",
		},
	} {
		for place, name := range places {
			t.Run(goos+"/"+place, func(t *testing.T) {
				s := computer(t, goos)
				dir := filepath.Join(s.home, filepath.FromSlash(place))
				write(t, filepath.Join(dir, "profiles.ini"), oneProfile)
				if got := s.find(); !slices.Equal(got, []Program{{Name: name, Dir: dir}}) {
					t.Errorf("found %v, want %s in %s", got, name, dir)
				}
			})
		}
	}
}

func TestAFolderWithoutProfilesIniIsNoProgram(t *testing.T) {
	for _, goos := range []string{"windows", "darwin", "linux"} {
		s := computer(t, goos)
		for _, p := range s.places() {
			write(t, filepath.Join(p.Dir, "installs.ini"), "")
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
