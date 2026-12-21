package locstate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
)

var (
	// ErrFull is a location with too little room left for the next backup.
	ErrFull = errors.New("there is almost no space left at this storage location")
	// ErrNoRoom is a place that does not report its free space. A probe
	// that gets it carries on without the room.
	ErrNoRoom = errors.New("this place does not report its free space")
	// ErrNoFolder is a folder that is not there, nor the folder it would be
	// created in.
	ErrNoFolder = errors.New("the folder is not there")
	// ErrNotMounted is a folder on no mounted pool or share.
	ErrNotMounted = errors.New("the folder is on no mounted pool or share")
)

// Room is the space of the volume a location lies on. Total is 0 where the
// place reports only what is left.
type Room struct{ Free, Total int64 }

// RoomFunc measures the volume of a location, ErrNoRoom where it cannot.
type RoomFunc func(ctx context.Context, loc Location) (Room, error)

// OpenFunc opens the repository at a location read-only and without a lock.
type OpenFunc func(ctx context.Context, loc Location) error

// full reports a volume with less than a gibibyte left, or less than a
// hundredth of a smaller one.
func full(r Room) bool {
	floor := int64(1) << 30
	if r.Total > 0 {
		floor = min(floor, r.Total/100)
	}
	return r.Free < floor
}

// fullOrNot measures the room and returns ErrFull for a full volume. A
// volume that cannot be measured is not held against the location.
func fullOrNot(ctx context.Context, room RoomFunc, loc Location) error {
	if room == nil {
		return nil
	}
	r, err := room(ctx, loc)
	if err != nil {
		return nil
	}
	if full(r) {
		return ErrFull
	}
	return nil
}

// Local probes a folder on this host: that it is there, lies on a mount,
// takes writes and has room. Nothing is written to it.
type Local struct {
	Room RoomFunc
	// Unmounted reports a folder on no mounted pool or share.
	Unmounted func(dir string) bool
}

func (p Local) Probe(ctx context.Context, loc Location) error {
	if p.Unmounted != nil && p.Unmounted(loc.Where) {
		return ErrNotMounted
	}
	dir, err := existingFolder(loc.Where)
	if err != nil {
		return err
	}
	if err := writable(dir); err != nil {
		return err
	}
	return fullOrNot(ctx, p.Room, loc)
}

// existingFolder is dir, or the folder the first backup creates it in.
func existingFolder(dir string) (string, error) {
	for _, d := range []string{dir, filepath.Dir(dir)} {
		fi, err := os.Stat(d)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if !fi.IsDir() {
			return "", ErrNoFolder
		}
		return d, nil
	}
	return "", ErrNoFolder
}

// Repo probes a restic backend by opening its repository, then measures its
// room where Room can.
type Repo struct {
	Open OpenFunc
	Room RoomFunc
}

func (p Repo) Probe(ctx context.Context, loc Location) error {
	if err := p.Open(ctx, loc); err != nil {
		return err
	}
	return fullOrNot(ctx, p.Room, loc)
}

// Rclone asks an rclone remote for its room, which reaches it and signs in,
// and opens the repository only on a remote that cannot say.
type Rclone struct {
	Room RoomFunc
	Open OpenFunc
}

func (p Rclone) Probe(ctx context.Context, loc Location) error {
	r, err := p.Room(ctx, loc)
	switch {
	case errors.Is(err, ErrNoRoom):
		return p.Open(ctx, loc)
	case err != nil:
		return err
	case full(r):
		return ErrFull
	}
	return nil
}
