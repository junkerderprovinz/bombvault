//go:build windows

package restic

import (
	"log"
	"os"
	"os/exec"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/junkerderprovinz/bombvault/internal/nowindow"
)

// resticWaitDelay bounds how long cmd.Wait blocks after ctx cancel before Go
// force-kills the process and returns.
const resticWaitDelay = 10 * time.Second

// killLeavesLock is true here: a cancelled restic ends by TerminateProcess,
// which gives it no chance to remove its lock.
const killLeavesLock = true

// configureProcGroup bounds the post-cancel Wait on Windows and keeps restic's
// console window away. Process groups are POSIX-only (see proc_unix.go), so
// exec.CommandContext's default cancel, which kills the child, stays in effect.
func configureProcGroup(cmd *exec.Cmd) {
	cmd.WaitDelay = resticWaitDelay
	nowindow.Hide(cmd)
}

// childJob is a job that ends every process in it once its last handle
// closes. BombVault never closes it, so that happens when BombVault ends,
// however it ends, and restic does not outlive it holding the repository's
// lock.
var childJob = sync.OnceValue(func() windows.Handle {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		log.Printf("restic: create a job for restic: %v", err)
		return 0
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE},
	}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil { //nolint:gosec // G103: the address and size the Windows call takes
		log.Printf("restic: set up the job for restic: %v", err)
		_ = windows.CloseHandle(job)
		return 0
	}
	return job
})

// tieToProcess puts restic into childJob. What restic starts from then on,
// such as rclone, joins the job with it.
func tieToProcess(p *os.Process) {
	job := childJob()
	if job == 0 {
		return
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(p.Pid)) //nolint:gosec // G115: a process id
	if err != nil {
		log.Printf("restic: open restic %d to tie it to BombVault: %v", p.Pid, err) //nolint:gosec // G706: a process id and a system error
		return
	}
	defer windows.CloseHandle(h) //nolint:errcheck // only used here
	if err := windows.AssignProcessToJobObject(job, h); err != nil {
		log.Printf("restic: tie restic %d to BombVault: %v", p.Pid, err) //nolint:gosec // G706: a process id and a system error
	}
}

// setRoot has nothing to do on Windows, where no snapshot view exists.
func setRoot(*exec.Cmd, string) {}
