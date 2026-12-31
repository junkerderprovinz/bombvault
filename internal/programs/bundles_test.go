package programs

import (
	"encoding/binary"
	"path/filepath"
	"slices"
	"testing"
	"unicode/utf16"
)

const infoPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
	<key>CFBundleDocumentTypes</key><array><dict><key>CFBundleIdentifier</key><string>inner</string></dict></array>
	<key>LSRequiresCarbon</key><true/>
	<key>CFBundleName</key><string>%NAME%</string>
	<key>CFBundleIdentifier</key><string>%ID%</string>
</dict></plist>`

// binaryPlist is a property list in Apple's binary form with these texts.
func binaryPlist(pairs ...string) []byte {
	out := []byte("bplist00")
	var at []byte
	add := func(object ...byte) {
		at = append(at, byte(len(out))) //nolint:gosec // G115: a file below 256 bytes
		out = append(out, object...)
	}
	dict := []byte{0xd0 | byte(len(pairs)/2)} //nolint:gosec // G115: a handful of pairs
	for half := range 2 {
		for i := half; i < len(pairs); i += 2 {
			dict = append(dict, byte(i+1))
		}
	}
	add(dict...)
	for i, text := range pairs {
		if i%2 == 0 {
			add(append([]byte{0x5f, 0x10, byte(len(text))}, text...)...) //nolint:gosec // G115: a short test string
			continue
		}
		wide := []byte{0x6f, 0x10, byte(len(text))} //nolint:gosec // G115: a short test string
		for _, unit := range utf16.Encode([]rune(text)) {
			wide = binary.BigEndian.AppendUint16(wide, unit)
		}
		add(wide...)
	}
	table := len(out)
	out = append(out, at...)
	out = append(out, 0, 0, 0, 0, 0, 0, 1, 1)
	out = binary.BigEndian.AppendUint64(out, uint64(len(pairs)+1))
	out = binary.BigEndian.AppendUint64(out, 0)
	return binary.BigEndian.AppendUint64(out, uint64(table))
}

func TestAnInfoPlistIsReadInBothForms(t *testing.T) {
	for _, raw := range []string{infoPlist, string(binaryPlist("CFBundleName", "%NAME%", "CFBundleIdentifier", "%ID%"))} {
		if got := plistTexts([]byte(raw)); got["CFBundleName"] != "%NAME%" || got["CFBundleIdentifier"] != "%ID%" {
			t.Errorf("read %q", got)
		}
	}
}

func TestABrokenInfoPlistSaysNothing(t *testing.T) {
	whole := binaryPlist("CFBundleIdentifier", "org.acme.Draw")
	for n := range whole {
		plistTexts(whole[:n])
		for _, wrong := range []byte{0, 0x0f, 0x7f, 0xff} {
			broken := slices.Clone(whole)
			broken[n] = wrong
			plistTexts(broken)
		}
	}
	for _, raw := range []string{"", "bplist00", "<plist><dict><key>a", "<html/>", "text"} {
		if got := plistTexts([]byte(raw)); len(got) > 0 {
			t.Errorf("%q says %q", raw, got)
		}
	}
}

type app struct{ name, id string }

// mac is a Mac with these apps.
func mac(t *testing.T, apps ...app) system {
	t.Helper()
	s := computer(t, "darwin")
	s.bundles = []string{filepath.Join(s.home, "Applications")}
	for _, a := range apps {
		write(t, filepath.Join(s.bundles[0], a.name+".app", "Contents", "Info.plist"), string(binaryPlist("CFBundleName", a.name, "CFBundleIdentifier", a.id)))
	}
	return s
}

func TestAnAppIsFoundByItsFolder(t *testing.T) {
	const support = "Library/Application Support/"
	for _, c := range []struct{ name, id, folder string }{
		{"Obsidian", "md.obsidian", support + "obsidian"},
		{"Sketch", "com.bohemiancoding.sketch3", support + "com.bohemiancoding.sketch3"},
		{"Signal", "org.whispersystems.signal-desktop", support + "Signal"},
		{"Microsoft Teams", "com.microsoft.teams2", support + "Microsoft/Teams"},
		{"Acme Draw", "org.acme.draw", "Library/Preferences/Acme Draw"},
		{"GarageBand", "com.apple.garageband10", support + "GarageBand"},
	} {
		s := mac(t, app{c.name, c.id})
		s.fill(t, c.folder)
		if got, want := s.find(), filepath.Join(s.home, filepath.FromSlash(c.folder)); len(got) != 1 || got[0].Dir != want || got[0].Name != c.name || got[0].Tried() {
			t.Errorf("%s: found %+v, want %s", c.name, got, want)
		}
	}
}

func TestAnAppWithoutAFolderIsOfferedUnlessNobodyWouldLookForIt(t *testing.T) {
	s := mac(t, app{"Paper", "org.acme.paper"}, app{"Safari", "com.apple.Safari"}, app{"Uninstall Paper", "org.acme.uninstaller"}, app{"Boxed", "org.acme.boxed"}, app{"Firefox", "org.mozilla.firefox"}, app{"BombVault", "io.github.junkerderprovinz.bombvault"})
	s.fill(t, "Library/Containers/org.acme.boxed/Data", "Library/Application Support/BombVault")
	if got := s.find(); len(got) != 1 || got[0].Name != "Paper" || got[0].Dir != "" {
		t.Errorf("found %+v, want Paper alone", got)
	}
}

func TestAnAppOfTheListIsShownOnce(t *testing.T) {
	s := mac(t, app{"VLC", "org.videolan.vlc"}, app{"OBS", "com.obsproject.obs-studio"})
	s.fill(t, "Library/Application Support/org.videolan.vlc", "Library/Application Support/obs-studio")
	if got, want := ids(s.find()), []string{"list:obs", "list:vlc"}; !slices.Equal(got, want) {
		t.Errorf("found %q, want %q", got, want)
	}
}

func TestAnAppWithoutAReadableInfoIsFoundByItsName(t *testing.T) {
	s := computer(t, "darwin")
	s.bundles = []string{filepath.Join(s.home, "Applications")}
	icon := filepath.Join(s.bundles[0], "Obsidian.app", "Contents", "Resources", "icon.icns")
	write(t, icon, "icns")
	s.fill(t, "Library/Application Support/obsidian")
	if got := s.find(); len(got) != 1 || got[0].Dir == "" || got[0].IconFile.Path != icon {
		t.Errorf("found %+v, want Obsidian with its icon", got)
	}
}
