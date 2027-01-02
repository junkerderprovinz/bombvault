package api

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/errcode"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// smallDisk is the files domain copied to a disk of 1000 GiB that holds the
// three oldest backups of A and keeps the last two.
type smallDisk struct {
	*placementFixture
	target store.OffsiteTarget
	loc    string
	free   atomic.Int64
	modes  []restic.Mode // of every prune
	// copying runs in place of the copy and hands over to the fixture's
	// engine when it returns nil.
	copying func(ctx context.Context, dest, src string) error
}

type smallDiskEngine struct {
	*placementEngine
	disk *smallDisk
}

func (e smallDiskEngine) Copy(ctx context.Context, dest, src string, ids []string, lim restic.Limits, mode restic.Mode) error {
	if e.disk.copying != nil {
		if err := e.disk.copying(ctx, dest, src); err != nil {
			return err
		}
	}
	return e.placementEngine.Copy(ctx, dest, src, ids, lim, mode)
}

func (e smallDiskEngine) Prune(ctx context.Context, repo string, mode restic.Mode) error {
	e.disk.modes = append(e.disk.modes, mode)
	return e.placementEngine.Prune(ctx, repo, mode)
}

func newSmallDisk(t *testing.T, freeGiB int64) *smallDisk {
	t.Helper()
	f := newPlacementFixture(t)
	d := &smallDisk{placementFixture: f, loc: f.root + "/usb"}
	d.target = keepLast(t, f, f.target("files", "USB", "usb"), 2)
	f.fileSet("A", "")
	f.replicated("files")
	f.hold(f.domainPath("files"), snap("a3", 300, "fileset:A"), snap("a4", 400, "fileset:A"), snap("a5", 500, "fileset:A"))
	f.hold(d.loc, copied("ca1", "a1", 100, "fileset:A"), copied("ca2", "a2", 200, "fileset:A"), copied("ca3", "a3", 300, "fileset:A"))
	d.free.Store(freeGiB * gib)
	f.svc.engine = smallDiskEngine{f.eng, d}
	f.svc.diskStat = func(string) (diskStatResult, error) {
		return diskStatResult{Free: uint64(d.free.Load()), Total: uint64(1000 * gib)}, nil //nolint:gosec // G115: a test's sizes are positive
	}
	every := localRoomEvery
	localRoomEvery = time.Millisecond
	t.Cleanup(func() { localRoomEvery = every })
	return d
}

// fillUp leaves 5 GiB and waits for the copy to be stopped.
func (d *smallDisk) fillUp(ctx context.Context) error {
	d.free.Store(5 * gib)
	select {
	case <-ctx.Done():
		return fmt.Errorf("restic copy cancelled: %w", context.Cause(ctx))
	case <-time.After(10 * time.Second):
		return errors.New("nothing stopped the copy")
	}
}

func (d *smallDisk) replicate() error {
	d.eng.copies, d.eng.forgets, d.eng.prunes, d.modes = nil, nil, nil, nil
	return d.svc.ReplicateOffsite(context.Background(), "files")
}

func (d *smallDisk) wantStopped(err error) {
	d.t.Helper()
	if !errors.Is(err, errTargetNearlyFull) || !strings.Contains(err.Error(), "USB") {
		d.t.Fatalf("ReplicateOffsite = %v, want the nearly full USB", err)
	}
	var reason string
	if qErr := d.db.QueryRow(`SELECT error FROM offsite_runs WHERE offsite_target_id = ? ORDER BY rowid DESC LIMIT 1`, d.target.ID).Scan(&reason); qErr != nil {
		d.t.Fatal(qErr)
	}
	if got := errcode.Classify(reason); got != errcode.NearlyFull {
		d.t.Fatalf("the run says %q, code %q, want %q", reason, got, errcode.NearlyFull)
	}
}

func TestACopyStopsWhileTheDiskHasRoomLeftAndTheKeepPolicyStillRuns(t *testing.T) {
	d := newSmallDisk(t, 100)
	d.copying = func(ctx context.Context, _, _ string) error { return d.fillUp(ctx) }

	d.wantStopped(d.replicate())
	if got := heldAt(t, d.placementFixture, d.loc); len(got) != 2 {
		t.Fatalf("the disk holds %d, want the 2 its keep-policy leaves", len(got))
	}
	if !slices.Equal(d.eng.prunes, []string{d.loc}) {
		t.Fatalf("prunes = %v, want one at the disk", d.eng.prunes)
	}
	if got, want := d.modes[0].MaxRepack, int64(5*gib/2); got != want {
		t.Fatalf("the prune may repack %d bytes, want %d, half of what is free", got, want)
	}
}

func TestWhatLandedBeforeTheStopCounts(t *testing.T) {
	d := newSmallDisk(t, 100)
	keepLast(t, d.placementFixture, d.target, 0)
	d.copying = func(ctx context.Context, dest, src string) error {
		if err := d.eng.Copy(ctx, dest, src, []string{"a4"}, restic.Limits{}, restic.Mode{}); err != nil {
			return err
		}
		return d.fillUp(ctx)
	}

	d.wantStopped(d.replicate())
	rows, err := d.st.ItemCopiesFor("files", "fileset:A")
	if err != nil || len(rows) != 1 || rows[0].LatestSnapshotAt != 400 {
		t.Fatalf("ItemCopiesFor = %+v, %v, want the backup of 400 as the newest", rows, err)
	}
}

func TestNoCopyBeginsAtANearlyFullDisk(t *testing.T) {
	d := newSmallDisk(t, 5)

	d.wantStopped(d.replicate())
	if len(d.eng.copies) != 0 {
		t.Fatalf("copied %+v to a disk with 5 GiB left", d.eng.copies)
	}
	if got := heldAt(t, d.placementFixture, d.loc); len(got) != 2 {
		t.Fatalf("the disk holds %d, want the 2 its keep-policy leaves", len(got))
	}

	d.wantStopped(d.replicate())
	if len(d.eng.prunes) != 0 {
		t.Fatalf("prunes = %v although the keep-policy has nothing left to take", d.eng.prunes)
	}
}

func TestANearlyFullDiskIsNoFailureWhenNothingIsPending(t *testing.T) {
	d := newSmallDisk(t, 5)
	d.hold(d.domainPath("files"), snap("a2", 200, "fileset:A"), snap("a3", 300, "fileset:A"))

	if err := d.replicate(); err != nil {
		t.Fatalf("ReplicateOffsite = %v, want a green pass", err)
	}
}

func TestACopyThatFillsTheDiskBetweenTwoLooksStopsTheSameWay(t *testing.T) {
	d := newSmallDisk(t, 100)
	localRoomEvery = time.Hour
	d.copying = func(context.Context, string, string) error {
		d.free.Store(0)
		return errors.New("restic copy failed: write /usb/data/ab/abcdef: no space left on device")
	}

	d.wantStopped(d.replicate())
	if len(d.eng.prunes) != 1 {
		t.Fatalf("prunes = %v, want the disk cleaned up", d.eng.prunes)
	}
}

func TestADiskThatIsFullElsewhereDoesNotAgeTheTarget(t *testing.T) {
	d := newSmallDisk(t, 100)
	d.copying = func(context.Context, string, string) error {
		return errors.New("restic copy failed: write /config/cache/ab: no space left on device")
	}

	err := d.replicate()
	if err == nil || errors.Is(err, errTargetNearlyFull) {
		t.Fatalf("ReplicateOffsite = %v, want restic's own error", err)
	}
	if len(d.eng.forgets)+len(d.eng.prunes) != 0 {
		t.Fatalf("forgot %+v and pruned %v after a failed copy", d.eng.forgets, d.eng.prunes)
	}
}

func TestTheSourcesAfterTheStopAreNotTried(t *testing.T) {
	d := newSmallDisk(t, 100)
	nas := d.namedRepo("NAS", "nas")
	d.fileSet("C", nas.ID)
	d.hold(d.root+"/nas", snap("c1", 100, "fileset:C"))
	var tried int
	d.copying = func(ctx context.Context, _, _ string) error {
		tried++
		return d.fillUp(ctx)
	}

	d.wantStopped(d.replicate())
	if tried != 1 {
		t.Fatalf("%d copies were begun, want the one that was stopped", tried)
	}
}

func TestACopyReserve(t *testing.T) {
	for _, c := range []struct{ total, want int64 }{
		{0, gib},
		{10 * gib, gib / 5},
		{100 * gib, 2 * gib},
		{1000 * gib, 10 * gib},
		{20000 * gib, 10 * gib},
	} {
		if got := copyReserve(c.total); got != c.want {
			t.Errorf("copyReserve(%d GiB) = %d, want %d", c.total/gib, got, c.want)
		}
	}
}

func TestANodesCopyStopsAtANearlyFullCloudAndStillAges(t *testing.T) {
	f, _, repo := onwardScene(t)
	cloud := "rclone:cloud:containers"
	f.target("containers", "Cloud", cloud)
	var held []restic.Snapshot
	for _, id := range []string{"n1", "n2"} {
		sn := copied("c"+id, id, map[string]int64{"n1": 110, "n2": 210}[id], "container:plex")
		sn.Hostname = onwardHost
		held = append(held, sn)
	}
	f.hold(cloud, held...)
	total := int64(15 * gib)
	f.svc.rcloneAbout = func(context.Context, string) (aboutResult, error) {
		return aboutResult{Free: gib / 10, Total: &total}, nil
	}

	if err := f.svc.ReplicateOffsite(context.Background(), "containers"); !errors.Is(err, errTargetNearlyFull) {
		t.Fatalf("ReplicateOffsite = %v, want the nearly full cloud", err)
	}
	if slices.ContainsFunc(f.eng.copies, func(c copyCall) bool { return c.Src == repo && c.Dest == cloud }) {
		t.Errorf("copies = %+v, want none of the node's to the full cloud", f.eng.copies)
	}
	if got, want := whoHolds(f, cloud), []string{"node n2"}; !slices.Equal(got, want) {
		t.Errorf("the cloud holds %v, want %v, what the node's rule keeps", got, want)
	}
}
