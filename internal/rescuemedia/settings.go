package rescuemedia

import (
	"bufio"
	"bytes"
	"slices"
	"strings"
)

// SettingsSize is the size of bombvault-rescue.conf in the ISO: one sector,
// so the app can change it on the stick while it writes the ISO.
const SettingsSize = 2048

// settingsMarker starts the settings file, and finds its sector in the ISO.
const settingsMarker = "# BombVault Rescue settings\n"

// Keyboards are the layouts the stick offers, by their XKB names. Each one
// types the Latin letters the twelve words and addresses need.
var Keyboards = []string{
	"us", "gb", "de", "ch", "at", "fr", "be", "ca", "es", "latam", "it", "pt", "br", "nl",
	"se", "no", "dk", "fi", "is", "pl", "cz", "sk", "si", "hr", "hu", "ro", "tr", "ee", "lv", "lt", "jp", "kr",
}

// Settings are what the app that writes a stick hands it.
type Settings struct {
	Keyboard string
}

// Block is s as the settings file, padded to its sector.
func (s Settings) Block() []byte {
	b := make([]byte, 0, SettingsSize)
	b = append(b, settingsMarker...)
	if s.Keyboard != "" {
		b = append(b, "keyboard="+s.Keyboard+"\n"...)
	}
	return append(b, bytes.Repeat([]byte{'\n'}, SettingsSize-len(b))...)
}

// ParseSettings reads a settings file. A layout the stick does not offer is
// left out.
func ParseSettings(b []byte) Settings {
	var s Settings
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
		if ok && k == "keyboard" && slices.Contains(Keyboards, v) {
			s.Keyboard = v
		}
	}
	return s
}

// patchSettings puts settings in place of the settings sector in buf, which
// starts on a sector of the ISO.
func patchSettings(buf, settings []byte) {
	if settings == nil {
		return
	}
	for at := 0; at+SettingsSize <= len(buf); at += SettingsSize {
		if bytes.HasPrefix(buf[at:], []byte(settingsMarker)) {
			copy(buf[at:at+SettingsSize], settings)
		}
	}
}
