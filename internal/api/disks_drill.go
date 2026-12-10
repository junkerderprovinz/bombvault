package api

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// Drill kinds of a disk set: a check of the newest image here, and a start
// test of it on a server.
const (
	diskDrillImage = "image"
	diskDrillBoot  = "boot"
)

// diskDrillSample is how many segments a check of an image reads back.
const diskDrillSample = 32

var (
	errDiskNoImage      = errors.New("this set has no image to check yet")
	errDiskBootDrill    = errors.New("start tests run on a BombVault server, and this computer can't send its images to one for that yet")
	errDiskImageDamaged = errors.New("the newest image didn't read back the way it was written, so take a fresh one soon")
)

// RunDiskDrill checks the newest image of a set and records what it found.
func (s *Service) RunDiskDrill(ctx context.Context, setID, kind string) (store.RestoreDrill, error) {
	if kind == diskDrillBoot {
		return store.RestoreDrill{}, errDiskBootDrill
	}
	if kind != diskDrillImage {
		return store.RestoreDrill{}, fmt.Errorf("unknown check %q", kind)
	}
	set, err := s.store.GetDiskSet(setID)
	if err != nil {
		return store.RestoreDrill{}, err
	}
	repo, mode, eng, err := s.diskHome(ctx, set)
	if err != nil {
		return store.RestoreDrill{}, err
	}
	snaps := s.refreshDiskStats(ctx, set.ID, repo, mode)
	if len(snaps) == 0 {
		return store.RestoreDrill{}, errDiskNoImage
	}
	newest := slices.MaxFunc(snaps, func(a, b restic.Snapshot) int { return strings.Compare(a.Time, b.Time) })
	d := store.RestoreDrill{Domain: store.DisksDomain, Source: set.ID, Kind: diskDrillImage, At: time.Now().Unix(), SnapshotID: shortID(newest.ID)}
	_, cErr := diskimage.Check(ctx, s.diskRepo(eng, repo, mode), newest.ID, diskDrillSample)
	d.OK = cErr == nil
	if cErr != nil {
		d.Detail = truncateRunError(cErr)
	}
	if err := s.store.AddRestoreDrill(d); err != nil {
		return d, err
	}
	return d, nil
}

// diskDrillDue reports whether a set's images are due for a check by its own
// interval.
func (s *Service) diskDrillDue(set store.DiskSet, now time.Time) bool {
	if set.DrillDays <= 0 {
		return false
	}
	last, ok, err := s.store.LatestRestoreDrillKind(store.DisksDomain, set.ID, diskDrillImage)
	if err != nil {
		return false
	}
	return !ok || now.Sub(time.Unix(last.At, 0)) >= time.Duration(set.DrillDays)*24*time.Hour
}
