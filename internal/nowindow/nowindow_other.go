//go:build !windows

package nowindow

import "os/exec"

// Hide does nothing outside Windows, where a program started from the app
// opens no window of its own.
func Hide(*exec.Cmd) {}
