package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// Drill kinds of a disk set: a check of the newest image, and a start test
// of it in a virtual machine.
const (
	diskDrillImage = "image"
	diskDrillBoot  = "boot"
)

// diskDrillSample is how many segments of each disk, and files of each file
// set, a check of an image reads back.
const diskDrillSample = 32

var (
	errDiskNoImage      = errors.New("this set has no image to check yet")
	errDiskImageDamaged = errors.New("the newest image didn't read back the way it was written, so take a fresh one soon")
)

// RunDiskDrill checks the newest image of a set and records what it found.
// A start test goes through StartDiskBootDrill, as it takes minutes.
func (s *Service) RunDiskDrill(ctx context.Context, setID, kind string) (store.RestoreDrill, error) {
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
	r := s.diskRepo(eng, repo, mode)
	res, cErr := diskimage.CheckWith(ctx, r, newest.ID, diskimage.CheckOptions{
		Sample: diskDrillSample,
		Files: func(ctx context.Context, d diskimage.SnapshotDisk) ([]diskimage.FileRoot, error) {
			return imageFileRoots(ctx, r, newest.ID, d)
		},
	})
	d.OK = cErr == nil
	d.Detail = imageDrillDetail(res, cErr)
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

// diskDrillFound is what a check of an image read: how many segments
// matched their hash, and what it found that a start needs.
type diskDrillFound struct {
	Sample     int    `json:"sample"`
	FileTables int    `json:"fileTables,omitempty"`
	Registry   bool   `json:"registry,omitempty"`
	Boot       bool   `json:"boot,omitempty"`
	Mounts     int    `json:"mounts,omitempty"`
	Kernel     string `json:"kernel,omitempty"`
	FileSets   int    `json:"fileSets,omitempty"`
	Files      int    `json:"files,omitempty"`
}

// imageDrillDetail is the detail a check of an image keeps: what it found
// after "found\t" when it passed, the problem and its subject before the
// message, tab-separated, when it found one, and the message otherwise.
func imageDrillDetail(res []diskimage.CheckResult, err error) string {
	var f *diskimage.CheckFailure
	switch {
	case errors.As(err, &f):
		return f.Problem + "\t" + f.Subject + "\t" + truncateRunError(err)
	case err != nil:
		return truncateRunError(err)
	}
	var found diskDrillFound
	for _, r := range res {
		found.Sample += r.Checked
		found.FileTables += r.FileTables
		found.Registry = found.Registry || r.Registry
		found.Boot = found.Boot || r.Boot
		found.Mounts += r.Mounts
		found.Kernel = cmp.Or(found.Kernel, r.Kernel)
		found.FileSets += r.FileSets
		found.Files += r.Files
	}
	b, _ := json.Marshal(found)
	return "found\t" + string(b)
}

// newDiskDrillView shows a drill of a set with what an image check kept in
// its detail.
func newDiskDrillView(d store.RestoreDrill) diskDrillView {
	v := diskDrillView{At: d.At, OK: d.OK, Server: d.Item}
	if d.Kind != diskDrillImage {
		return v
	}
	parts := strings.SplitN(d.Detail, "\t", 3)
	switch {
	case len(parts) == 2 && parts[0] == "found":
		var found diskDrillFound
		if json.Unmarshal([]byte(parts[1]), &found) == nil {
			v.Found = &found
		}
	case len(parts) == 3:
		v.Problem, v.Subject = parts[0], parts[1]
	}
	return v
}

// imageDrillMessage is the message in the detail of a failed image check.
func imageDrillMessage(detail string) string {
	if parts := strings.SplitN(detail, "\t", 3); len(parts) == 3 {
		return parts[2]
	}
	return detail
}
