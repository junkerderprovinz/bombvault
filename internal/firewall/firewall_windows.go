package firewall

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/junkerderprovinz/bombvault/internal/nowindow"
)

// ruleName is what the rule goes by in the firewall's list.
var ruleName = "BombVault local network"

// Open lets exe, which has to exist, take in UDP on the ports of groups and
// fortresses from the local network, on private networks only. A rule left
// by an earlier install goes first, so an update leaves exactly one.
func Open(exe string) error {
	if err := Close(); err != nil {
		return err
	}
	return netsh(fmt.Sprintf(`add rule name="%s" dir=in action=allow program="%s" protocol=UDP localport=%d,%d remoteip=localsubnet profile=private enable=yes`, ruleName, exe, GroupPort, FortressPort))
}

// Close removes the rule, and is fine with none there.
func Close() error {
	if netsh(fmt.Sprintf(`show rule name="%s"`, ruleName)) != nil {
		return nil
	}
	return netsh(fmt.Sprintf(`delete rule name="%s"`, ruleName))
}

// netsh runs one command of netsh advfirewall firewall. The command line is
// passed as written, since netsh reads name="..." itself and would not take
// the quoting Go gives an argument with spaces.
func netsh(args string) error {
	exe := filepath.Join(os.Getenv("SystemRoot"), "System32", "netsh.exe")
	cmd := exec.Command(exe) //nolint:gosec // G204: netsh from System32
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `netsh advfirewall firewall ` + args}
	nowindow.Hide(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("firewall: netsh %s: %w: %s", strings.Fields(args)[0], err, strings.TrimSpace(string(out)))
	}
	return nil
}
