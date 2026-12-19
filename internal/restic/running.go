package restic

import (
	"bytes"
	"context"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
)

// Processes keeps count of the restic processes a Restic runs, so the server
// can end them before it exits. restic runs in a process group of its own,
// which the container's stop signal does not reach, and when the server exits
// first the container's end kills restic outright, with its lock left behind.
// The zero value is ready to use.
type Processes struct {
	mu      sync.Mutex
	ending  bool
	next    int
	cancels map[int]context.CancelFunc
	wg      sync.WaitGroup
}

// start returns the context one restic run goes under and the func that ends
// its count. Once End has begun the context comes back cancelled, so nothing
// new starts. A nil Processes counts nothing.
func (p *Processes) start(ctx context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	if p == nil {
		return ctx, cancel
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ending {
		cancel()
		return ctx, cancel
	}
	if p.cancels == nil {
		p.cancels = map[int]context.CancelFunc{}
	}
	id := p.next
	p.next++
	p.cancels[id] = cancel
	p.wg.Add(1)
	return ctx, func() {
		p.mu.Lock()
		delete(p.cancels, id)
		p.mu.Unlock()
		cancel()
		p.wg.Done()
	}
}

// End stops every restic run still going and waits up to grace for them to
// return. It reports whether they all did.
func (p *Processes) End(grace time.Duration) bool {
	p.mu.Lock()
	p.ending = true
	cancels := make([]context.CancelFunc, 0, len(p.cancels))
	for _, cancel := range p.cancels {
		cancels = append(cancels, cancel)
	}
	p.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}

	done := make(chan struct{})
	go func() {
		p.wg.Wait()
		close(done)
	}()
	timer := time.NewTimer(grace)
	defer timer.Stop()
	select {
	case <-done:
		return true
	case <-timer.C:
		return false
	}
}

// chrootInto makes a command run inside a view's root. A var so a test can
// tell which commands do without a kernel that lets it chroot.
var chrootInto = setRoot

// command prepares one restic run in its own process group. The run counts
// for End until the returned func is called, which the caller defers.
func (r Restic) command(ctx context.Context, m Mode, args ...string) (context.Context, *exec.Cmd, func()) {
	ctx, done := r.Processes.start(ctx)
	cmd := exec.CommandContext(ctx, r.bin(), r.withRclone(args)...) //nolint:gosec // G204: argv is constructed by typed builders in this package; no user input reaches here
	configureProcGroup(cmd)
	return ctx, cmd, func() {
		if killLeavesLock && ctx.Err() != nil && cmd.ProcessState != nil && !cmd.ProcessState.Success() {
			r.unlockAfterKill(ctx, cmd, args, m)
		}
		done()
	}
}

// unlockAfterKill removes the lock a killed restic left in the repository of
// args. restic unlock without --remove-all removes only the locks of this host
// whose process is gone, so the lock of a restic that still runs stays. It
// runs while the killed run still counts for End and under a context of its
// own, so a run that End stopped gets it too.
func (r Restic) unlockAfterKill(ctx context.Context, killed *exec.Cmd, args []string, m Mode) {
	i := slices.Index(args, "-r")
	if i < 0 || i+1 >= len(args) || !unlocksDeadRuns(m) || slices.Contains(args, "--no-lock") {
		return
	}
	if sub := subcommand(args); sub == "unlock" || sub == "init" {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), resticWaitDelay)
	defer cancel()
	unlockArgs := UnlockArgs(args[i+1], false, m)
	cmd := exec.CommandContext(ctx, r.bin(), r.withRclone(unlockArgs)...) //nolint:gosec // G204: argv from UnlockArgs
	configureProcGroup(cmd)
	cmd.Env = killed.Env
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := runTied(cmd); err != nil {
		log.Printf("restic unlock after a cancelled %s: %v", subcommand(args), stderrError(unlockArgs, stderr.String()))
	}
}

// unlocksDeadRuns reports whether restic unlock may run in a repository opened
// with m: one this instance reads without a lock is not its to clear, and in a
// shared one the owner's rules decide (see clearLocks).
func unlocksDeadRuns(m Mode) bool {
	return !m.NoLock && m.Sharing == SharingNone
}

// UnlockDeadRuns removes the locks restic runs of this host left in repo when
// the BombVault that started them was killed, and keeps the lock of any
// restic that still runs. On Windows the job ends such a restic by
// TerminateProcess. On Linux dieWithParent sends it SIGTERM, and one that gets
// it while it starts up still leaves its lock. A local repository without lock
// files costs no restic run.
func (r Restic) UnlockDeadRuns(ctx context.Context, repo string, m Mode) error {
	if !unlocksDeadRuns(m) || !IsRemoteRepo(repo) && !holdsLocks(repo) {
		return nil
	}
	_, err := r.run(ctx, UnlockArgs(repo, false, m), m)
	return err
}

// holdsLocks reports whether the local repository repo has a lock file.
func holdsLocks(repo string) bool {
	entries, err := os.ReadDir(filepath.Join(hostfs.Native(strings.TrimPrefix(repo, "local:")), "locks"))
	if err != nil {
		return false
	}
	return slices.ContainsFunc(entries, func(e os.DirEntry) bool { return lockIDRe.MatchString(e.Name()) })
}

// startTied starts cmd and ties restic to this process, so a BombVault that
// is killed takes it along.
func startTied(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	tieToProcess(cmd.Process)
	return nil
}

// runTied is cmd.Run with startTied.
func runTied(cmd *exec.Cmd) error {
	if err := startTied(cmd); err != nil {
		return err
	}
	return cmd.Wait()
}
