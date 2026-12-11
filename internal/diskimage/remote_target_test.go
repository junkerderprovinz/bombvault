package diskimage_test

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// targetSource is a source that also opens image files as restore targets,
// which grow file systems by answering with grow.
type targetSource struct {
	diskimage.ImageSource
	dir     string
	grow    error
	boot    []diskimage.BootOptions
	opened  atomic.Int32
	closed  atomic.Int32
	targets []*diskimage.ImageTarget
}

func (s *targetSource) OpenTarget(_ context.Context, id diskimage.Identity) (diskimage.Target, error) {
	s.opened.Add(1)
	t, err := diskimage.CreateImageTarget(filepath.Join(s.dir, id.Serial+".img"), id)
	if err != nil {
		return nil, err
	}
	s.targets = append(s.targets, t)
	return &growingImage{ImageTarget: t, src: s}, nil
}

type growingImage struct {
	*diskimage.ImageTarget
	src *targetSource
}

func (g *growingImage) GrowFileSystem(context.Context, diskimage.Partition) error { return g.src.grow }

func (g *growingImage) PrepareBoot(_ context.Context, o diskimage.BootOptions) (diskimage.BootResult, error) {
	g.src.boot = append(g.src.boot, o)
	return diskimage.BootResult{Prepared: true}, nil
}

func (g *growingImage) Close() error {
	g.src.closed.Add(1)
	return g.ImageTarget.Close()
}

func TestARestoreThroughARemoteTargetWritesWhatALocalOneDoes(t *testing.T) {
	defer diskimage.SetRemoteForTest(100_000, time.Minute)()
	r := newRun(t, 4<<20)
	r.backup()
	snap, _ := r.repo.Latest()
	src := &targetSource{dir: t.TempDir()}
	remote := serveRemote(t, src)
	ctx := context.Background()
	big := diskimage.Identity{Serial: "BIG", Model: "Test Disk", Size: 8 << 20, Sector: 512}
	restore := func(tgt diskimage.Target, twoWay bool) diskimage.RestoreResult {
		t.Helper()
		plan, err := diskimage.PlanRestore(ctx, r.repo, snap, "", big, diskimage.GrowLast)
		if err != nil {
			t.Fatal(err)
		}
		res, err := diskimage.Restore(ctx, diskimage.RestoreOptions{Repo: r.repo, Plan: plan, Target: tgt, TwoWay: twoWay})
		if cerr := tgt.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	local, err := diskimage.CreateImageTarget(filepath.Join(t.TempDir(), "local.img"), big)
	if err != nil {
		t.Fatal(err)
	}
	restore(local, false)
	again, err := diskimage.CreateImageTarget(local.Name(), big)
	if err != nil {
		t.Fatal(err)
	}
	wantTwoWay := restore(again, true).Written
	far, err := remote.(diskimage.TargetOpener).OpenTarget(ctx, big)
	if err != nil {
		t.Fatal(err)
	}
	if far.Identity() != big {
		t.Fatalf("the remote target is %+v, want %+v", far.Identity(), big)
	}
	res := restore(far, false)
	if len(res.Grown) != 1 || !res.Grown[0].Filled {
		t.Fatalf("grown %+v, want the file system filled on the server", res.Grown)
	}
	want, _ := os.ReadFile(local.Name())
	got, _ := os.ReadFile(filepath.Join(src.dir, "BIG.img"))
	if !bytes.Equal(got, want) {
		t.Fatal("the disk written through the remote target differs from the one written locally")
	}
	if n := src.closed.Load(); n != 1 {
		t.Fatalf("the server closed %d targets, want 1", n)
	}

	for _, c := range []struct {
		grow error
		why  string
	}{
		{diskimage.ErrGrowNotHere, diskimage.WhyNotHere},
		{diskimage.ErrGrowUnsafe, diskimage.WhyUnsafe},
	} {
		src.grow = c.grow
		far, err := remote.(diskimage.TargetOpener).OpenTarget(ctx, big)
		if err != nil {
			t.Fatal(err)
		}
		res := restore(far, true)
		if res.Written != wantTwoWay {
			t.Fatalf("a two-way restore through the remote target wrote %d segments, a local one %d", res.Written, wantTwoWay)
		}
		if len(res.Grown) != 1 || res.Grown[0].Filled || res.Grown[0].Why != c.why {
			t.Fatalf("grown %+v, want why %s", res.Grown, c.why)
		}
	}
}

func TestARemoteTargetPassesTheBootOptionsToTheServer(t *testing.T) {
	src := &targetSource{dir: t.TempDir()}
	remote := serveRemote(t, src)
	ctx := context.Background()
	tgt, err := remote.(diskimage.TargetOpener).OpenTarget(ctx, diskimage.Identity{Serial: "BIG", Size: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	defer tgt.Close() //nolint:errcheck // test target
	want := diskimage.BootOptions{NoTPM: true, Drivers: true, IDs: &diskimage.IDChange{Scheme: diskimage.SchemeMBR, OldDisk: "1234ABCD", NewDisk: "CAFEBABE"}}
	res, err := tgt.(diskimage.BootPreparer).PrepareBoot(ctx, want)
	if err != nil || !res.Prepared {
		t.Fatalf("prepare gave %+v, %v", res, err)
	}
	if len(src.boot) != 1 || !reflect.DeepEqual(src.boot[0], want) {
		t.Fatalf("the server got %+v, want %+v", src.boot, want)
	}
}

func TestARemoteTargetTheServerRefusesIsNeverOpened(t *testing.T) {
	src := &targetSource{dir: t.TempDir()}
	remote := serveRemoteAdmitting(t, src, func(net.Conn) error { return errors.New("not this one") })
	_, err := remote.(diskimage.TargetOpener).OpenTarget(context.Background(), diskimage.Identity{Serial: "BIG", Size: 1 << 20})
	if !errors.Is(err, diskimage.ErrNotAllowed) {
		t.Fatalf("OpenTarget gave %v, want ErrNotAllowed", err)
	}
	if n := src.opened.Load(); n != 0 {
		t.Fatalf("the server opened %d targets for a refused client", n)
	}
}

// lockingSource opens the other disk as a target that records the
// partitions taken from its system, or one that can't take any.
type lockingSource struct {
	diskimage.ImageSource
	disk     *otherDisk
	canLock  bool
	locked   []int
	unlocked int
}

func (s *lockingSource) OpenTarget(_ context.Context, id diskimage.Identity) (diskimage.Target, error) {
	t, err := diskimage.CreateImageTarget(s.disk.path, id)
	if err != nil || !s.canLock {
		return t, err
	}
	return &lockingImage{ImageTarget: t, src: s}, nil
}

type lockingImage struct {
	*diskimage.ImageTarget
	src *lockingSource
}

func (l *lockingImage) LockPartition(_ context.Context, p diskimage.Partition) (func() error, error) {
	l.src.locked = append(l.src.locked, p.Index)
	return func() error { l.src.unlocked++; return nil }, nil
}

func TestAPartitionRestoreThroughARemoteTargetHasTheServerLockThePartition(t *testing.T) {
	r := newRun(t, 4<<20)
	r.backup()
	d := newOtherDisk(t, r.dir)
	d.parts[1].Mount = "E:"
	src := &lockingSource{disk: d, canLock: true}
	tgt, err := serveRemote(t, src).(diskimage.TargetOpener).OpenTarget(context.Background(), d.id)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := r.planPartition(2, d, 2)
	if err != nil {
		t.Fatal(err)
	}
	_, err = diskimage.RestorePartition(context.Background(), diskimage.PartitionRestoreOptions{Repo: r.repo, Plan: plan, Target: tgt})
	if cerr := tgt.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(src.locked, []int{d.parts[1].Index}) || src.unlocked != 1 {
		t.Errorf("locked %v and unlocked %d times, want partition %d once", src.locked, src.unlocked, d.parts[1].Index)
	}
	got, view := d.read(t), r.disks[0].view()
	for _, u := range r.disks[0].used[1:] {
		at := plan.Onto.Start + u.Off - plan.Partition.Start
		if !bytes.Equal(got[at:at+u.Len], view[u.Off:u.Off+u.Len]) {
			t.Fatalf("the used range at %d of the image is not at %d of the target", u.Off, at)
		}
	}
}

func TestAMountedPartitionIsRefusedWhenTheRemoteTargetCantLockIt(t *testing.T) {
	r := newRun(t, 4<<20)
	r.backup()
	d := newOtherDisk(t, r.dir)
	d.parts[1].Mount = "E:"
	tgt, err := serveRemote(t, &lockingSource{disk: d}).(diskimage.TargetOpener).OpenTarget(context.Background(), d.id)
	if err != nil {
		t.Fatal(err)
	}
	defer tgt.Close() //nolint:errcheck // nothing was written
	plan, err := r.planPartition(2, d, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := diskimage.RestorePartition(context.Background(), diskimage.PartitionRestoreOptions{Repo: r.repo, Plan: plan, Target: tgt}); !errors.Is(err, diskimage.ErrPartitionMounted) {
		t.Fatalf("restore gave %v, want the mounted partition refused", err)
	}
}
