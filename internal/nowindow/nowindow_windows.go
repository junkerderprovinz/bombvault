package nowindow

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// Hide starts cmd without a console window. Hiding the window is not enough
// where Windows Terminal is the default terminal, since it opens its own.
func Hide(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_NO_WINDOW
}
