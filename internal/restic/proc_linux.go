package restic

import "syscall"

// dieWithParent has the kernel stop restic when BombVault dies, even by
// SIGKILL, instead of leaving it to hold the repository's lock. The signal
// follows the thread that started restic, and Go ends a thread only when a
// goroutine locked to it returns, which nothing that starts restic does.
func dieWithParent(a *syscall.SysProcAttr) {
	a.Pdeathsig = syscall.SIGTERM
}
