//go:build !windows

package conditions

import (
	"log"
	"os/exec"
	"sync"
)

// KeepAwake keeps the computer from going to sleep until the returned
// function is called, through systemd's inhibitor where there is one.
func KeepAwake(why string) func() {
	bin, err := exec.LookPath("systemd-inhibit")
	if err != nil {
		return func() {}
	}
	cmd := exec.Command(bin, "--what=sleep:idle", "--who=BombVault", "--why="+why, "--mode=block", "sleep", "infinity") //nolint:gosec // G204: fixed arguments but the reason BombVault itself names
	if err := cmd.Start(); err != nil {
		log.Printf("conditions: keep the computer awake: %v", err)
		return func() {}
	}
	return sync.OnceFunc(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
}
