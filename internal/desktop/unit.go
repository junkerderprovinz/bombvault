package desktop

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// unitName is the systemd user unit that runs the instance.
const unitName = "bombvault-desktop.service"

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

// installUnit writes the user unit that runs this program with the run flags
// args, and says how to switch it on.
func installUnit(args []string, out io.Writer) int {
	exe, err := os.Executable()
	if err != nil {
		_, _ = fmt.Fprintf(out, "cannot tell where this program lies: %v\n", err)
		return 1
	}
	conf, err := os.UserConfigDir()
	if err != nil {
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	dir := filepath.Join(conf, "systemd", "user")
	if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // G301: systemd reads the unit folder as the user
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	path := filepath.Join(dir, unitName)
	if err := os.WriteFile(path, []byte(unitFile(exe, args)), 0o644); err != nil { //nolint:gosec // G306: a unit file holds no secret
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	_, _ = fmt.Fprintf(out, "wrote %s\nswitch it on with:\n  systemctl --user daemon-reload\n  systemctl --user enable --now bombvault-desktop\n", path)
	return 0
}
