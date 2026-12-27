package desktop

import (
	"encoding/xml"
	"strconv"
	"strings"
)

// unitFile is the systemd user unit that runs exe with the run flags args.
// The instance yields the processor and the disk to whatever the user does,
// and comes back after a crash.
func unitFile(exe string, args []string) string {
	cmd := []string{unitWord(exe), "run"}
	for _, a := range args {
		cmd = append(cmd, unitWord(a))
	}
	return `[Unit]
Description=BombVault backups of this computer

[Service]
ExecStart=` + strings.Join(cmd, " ") + `
Restart=on-failure
RestartSec=10
Nice=10
IOSchedulingClass=idle

[Install]
WantedBy=default.target
`
}

// unitWord is s as one word of a unit's command line: systemd expands % and
// splits at spaces.
func unitWord(s string) string {
	s = strings.ReplaceAll(s, "%", "%%")
	if strings.ContainsAny(s, " \t\"'\\") {
		return strconv.Quote(s)
	}
	return s
}

// autostartEntry is the desktop entry that has the session start the app at
// exe in the tray when the user signs in.
func autostartEntry(exe string) string {
	return trayEntry(execWord(exe))
}

func trayEntry(command string) string {
	return `[Desktop Entry]
Type=Application
Name=BombVault
Comment=Backups of this computer's folders
Exec=` + command + " " + TrayFlag + `
Terminal=false
X-GNOME-Autostart-enabled=true
`
}

// flatpakEntry is the desktop entry that has the session start the Flatpak id
// in the tray, as the Background portal writes it. X-Flatpak tells the desktop
// which app the entry belongs to.
func flatpakEntry(id string) string {
	return trayEntry("flatpak run "+id) + "X-Flatpak=" + id + "\n"
}

// execWord is s as one word of a desktop entry's Exec key. The spec quotes a
// word with a reserved character, escapes four characters inside the quotes,
// and then escapes every backslash once more as a string value.
func execWord(s string) string {
	s = strings.ReplaceAll(s, "%", "%%")
	if !strings.ContainsAny(s, " \t\n\"'\\><~|&;$*?#()`") {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune("\"`$\\", r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return `"` + strings.ReplaceAll(b.String(), `\`, `\\`) + `"`
}

// launchAgentLabel names the launchd agent that starts BombVault at login.
const launchAgentLabel = "com.junkerderprovinz.bombvault.desktop"

// launchAgent is the property list that has launchd start exe with args when
// the user signs in.
func launchAgent(exe string, args []string) string {
	var b strings.Builder
	for _, w := range append([]string{exe}, args...) {
		b.WriteString("\t\t<string>")
		_ = xml.EscapeText(&b, []byte(w))
		b.WriteString("</string>\n")
	}
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + launchAgentLabel + `</string>
	<key>ProgramArguments</key>
	<array>
` + b.String() + `	</array>
	<key>RunAtLoad</key>
	<true/>
</dict>
</plist>
`
}
