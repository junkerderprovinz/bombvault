package desktop

import (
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
