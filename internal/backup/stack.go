package backup

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/progress"
)

// Stack is the compose stack a container is backed up in. Its members get
// ready one after another while they run, go down together, are read one after
// another and come up together. Each call waits for the other members to reach
// the same point.
type Stack interface {
	// Ready reports that the app is free and its pre-hook ran. When the app of
	// another member is busy it returns the wait of the whole stack.
	Ready() *DeferredError
	// Down stops the stack together with the containers in also, and fails when
	// the calling member itself could not be stopped.
	Down(also []StopContainer) error
	// Up reports that the member's data is read and starts the stack.
	Up() StackUp
}

// StackUp is how a stack came up again, as far as the calling member reports
// it.
type StackUp struct {
	// NotBack names the containers that do not run again, and CutOff those left
	// on a network that is gone.
	NotBack []string
	CutOff  []string
	// Window is how long the stack was down.
	Window time.Duration
}

// backupInStack is the middle of a backup whose containers its stack stops and
// starts. A member read from a snapshot takes it while the stack is down and is
// read once the stack runs again.
func backupInStack(ctx context.Context, d BackupDeps, tags []string, stopTimeout time.Duration, cutOff *[]string) (summary Summary, seen bool, notBack []string, err error) {
	restartCtx := context.WithoutCancel(ctx)
	fromSnapshot := d.Snapshot != nil && d.WasRunning
	up := sync.OnceFunc(func() {
		atStep(d.Step, progress.StepStart)
		back := d.Stack.Up()
		notBack = back.NotBack
		*cutOff = append(*cutOff, back.CutOff...)
		if fromSnapshot && d.OnWindow != nil {
			d.OnWindow(back.Window)
		}
	})
	defer up()

	atStep(d.Step, progress.StepStop)
	if err = d.Stack.Down(goingDown(d)); err != nil {
		return Summary{}, false, nil, fmt.Errorf("backup: stop container: %w", err)
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return Summary{}, false, nil, fmt.Errorf("backup: cancelled while its stack was stopped: %w", ctxErr)
	}

	read, release := d.Restic.Backup, func() {}
	if fromSnapshot {
		snapshot, takeErr := d.Snapshot.Take(ctx)
		if takeErr != nil {
			return Summary{}, false, nil, fmt.Errorf("backup: snapshot: %w", takeErr)
		}
		release = sync.OnceFunc(func() { snapshot.Release(restartCtx) })
		defer release()
		read = snapshot.Backup
		up()
		if !slices.Contains(notBack, d.ContainerName) {
			runPostHook(ctx, d)
		}
	}
	if len(d.AppdataPaths) > 0 {
		atStep(d.Step, progress.StepRead)
		if summary, err = read(ctx, d.RepoPath, d.AppdataPaths, tags, d.Excludes...); err != nil {
			return Summary{}, false, notBack, err
		}
		if err = keepTemplate(d, summary.SnapshotID); err != nil {
			return Summary{}, false, notBack, err
		}
		seen = true
	}
	release()
	if d.Committed != nil {
		d.Committed()
	}
	up()
	return summary, seen, append(notBack, updateOnceBack(restartCtx, d, runningBefore(d.StopContainers), stopTimeout)...), nil
}

// runningBefore keeps the containers that ran before the backup.
func runningBefore(deps []StopContainer) []StopContainer {
	var out []StopContainer
	for _, dep := range deps {
		if dep.WasRunning {
			out = append(out, dep)
		}
	}
	return out
}
