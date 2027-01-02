package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/locstate"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// errTargetNearlyFull ends a copy that would use up the room its destination
// needs for the next clean-up. Its text is stored with the run and is what
// errcode recognises.
var errTargetNearlyFull = errors.New("the copy stopped because this storage location is almost full")

// How often a running copy looks at the room of its destination. Asking a
// remote place costs a call each time. They are variables so tests can shrink
// them.
var (
	localRoomEvery  = time.Second
	remoteRoomEvery = 30 * time.Second
)

// copyReserve is the room a copy leaves free at a place of the given size, 0
// for a place that does not report it.
func copyReserve(total int64) int64 {
	if total <= 0 {
		return 1 << 30
	}
	return min(total/50, 10<<30)
}

func nearlyFull(r locstate.Room) bool {
	return r.Free < copyReserve(r.Total)
}

// roomOf measures the room at a repository's location, an error where the
// place does not report it.
func (s *Service) roomOf(ctx context.Context, repo string) (locstate.Room, error) {
	loc := locstate.Location{Where: repo}
	switch {
	case !restic.IsRemoteRepo(repo):
		return s.localRoom(ctx, loc)
	case isRcloneLocation(repo):
		return s.rcloneRoom(ctx, loc)
	default:
		return s.sftpRoom(ctx, loc)
	}
}

// leavingRoom runs a copy into dest and stops it with errTargetNearlyFull once
// dest is nearly full. A place that does not report its room is copied to
// unwatched.
func (s *Service) leavingRoom(ctx context.Context, dest string, run func(context.Context) error) error {
	room, err := s.roomOf(ctx, dest)
	if err != nil {
		return run(ctx)
	}
	if nearlyFull(room) {
		return errTargetNearlyFull
	}
	every := localRoomEvery
	if restic.IsRemoteRepo(dest) {
		every = remoteRoomEvery
	}
	copyCtx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	go func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-copyCtx.Done():
				return
			case <-t.C:
				if room, err := s.roomOf(copyCtx, dest); err == nil && nearlyFull(room) {
					stop(errTargetNearlyFull)
					return
				}
			}
		}
	}()
	err = run(copyCtx)
	// A fast copy can fill the place between two looks, and not every server
	// says that this is why it refused.
	if err != nil && ctx.Err() == nil && !errors.Is(err, errTargetNearlyFull) {
		if room, rErr := s.roomOf(ctx, dest); rErr == nil && nearlyFull(room) {
			return fmt.Errorf("%w: %w", errTargetNearlyFull, err)
		}
	}
	return err
}

// pruneInRoomOf is mode for a prune at a nearly full dest: a prune writes what
// it repacks before it deletes the old packs, so it may use half of what is
// free.
func (s *Service) pruneInRoomOf(ctx context.Context, dest string, mode restic.Mode) restic.Mode {
	room, err := s.roomOf(ctx, dest)
	if err != nil {
		log.Printf("api: offsite: could not measure the room before the clean-up: %v", scrubError(err))
		return mode
	}
	mode.MaxRepack = max(1, room.Free/2)
	return mode
}
