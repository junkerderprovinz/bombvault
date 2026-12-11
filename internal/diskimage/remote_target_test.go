package diskimage_test

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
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
