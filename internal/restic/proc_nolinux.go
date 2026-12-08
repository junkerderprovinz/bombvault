//go:build !windows && !linux

package restic

import "syscall"

func dieWithParent(*syscall.SysProcAttr) {}
