package diskimage_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// countingSource is an ImageSource that can describe a disk and counts the
// calls to Open and how many of the disks it opened were closed.
type countingSource struct {
	diskimage.ImageSource
	opened atomic.Int32
	closed atomic.Int32
}

func (s *countingSource) Describe(_ context.Context, id diskimage.Identity) (diskimage.Layout, error) {
	for _, img := range s.Images {
		if img.Identity.Serial == id.Serial {
			d, err := diskimage.OpenImage(img)
			if err != nil {
				return diskimage.Layout{}, err
			}
			defer d.Close() //nolint:errcheck // read only
			return d.Layout(), nil
		}
	}
	return diskimage.Layout{}, errors.New("no such disk")
}

func (s *countingSource) Open(ctx context.Context, ids []diskimage.Identity) ([]diskimage.Disk, error) {
	s.opened.Add(1)
	disks, err := s.ImageSource.Open(ctx, ids)
	for i, d := range disks {
		disks[i] = countedDisk{Disk: d, closed: &s.closed}
	}
	return disks, err
}

type countedDisk struct {
	diskimage.Disk
	closed *atomic.Int32
}

func (d countedDisk) Close() error {
	d.closed.Add(1)
	return d.Disk.Close()
}

// serveRemote serves src on a loopback port and returns a Remote for it.
func serveRemote(t *testing.T, src diskimage.Source) diskimage.Source {
	t.Helper()
	return serveRemoteAdmitting(t, src, nil)
}

func serveRemoteAdmitting(t *testing.T, src diskimage.Source, admit func(net.Conn) error) diskimage.Source {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- diskimage.Serve(ctx, ln, src, admit) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("serve ended with %v", err)
		}
	})
	var d net.Dialer
	return diskimage.Remote(func(ctx context.Context) (net.Conn, error) {
		return d.DialContext(ctx, "tcp", ln.Addr().String())
	})
}

func twoDisks(t *testing.T) (*countingSource, []*testDisk) {
	t.Helper()
	dir := t.TempDir()
	a := newTestDisk(t, dir, "SNA", 4<<20)
	b := newRecoveryDisk(t, dir, "SNB", 3<<20)
	return &countingSource{ImageSource: diskimage.ImageSource{Images: []diskimage.ImageFile{a.image(), b.image()}}}, []*testDisk{a, b}
}

func TestARemoteSourceShowsTheDisksOfTheSourceItServes(t *testing.T) {
	defer diskimage.SetRemoteForTest(100_000, time.Minute)()
	src, disks := twoDisks(t)
	remote := serveRemote(t, src)
	ctx := context.Background()

	want, _ := src.List(ctx)
	got, err := remote.List(ctx)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("list %+v, %v; want %+v", got, err, want)
	}
	opened, err := remote.Open(ctx, got)
	if err != nil {
		t.Fatal(err)
	}
	direct, _ := src.Open(ctx, got)
	for i, d := range opened {
		if !reflect.DeepEqual(d.Layout(), direct[i].Layout()) {
			t.Fatalf("disk %d: layout %+v, want %+v", i, d.Layout(), direct[i].Layout())
		}
		wantUsed, _ := direct[i].Used(ctx)
		used, err := d.Used(ctx)
		if err != nil || !reflect.DeepEqual(used, wantUsed) {
			t.Fatalf("disk %d: used %v, %v; want %v", i, used, err, wantUsed)
		}
		data := disks[i].data
		buf := make([]byte, len(data))
		if n, err := d.ReadAt(buf, 0); n != len(data) || err != nil || !bytes.Equal(buf, data) {
			t.Fatalf("disk %d: read %d bytes, %v, equal %v", i, n, err, bytes.Equal(buf, data))
		}
		tail := make([]byte, 4096)
		n, err := d.ReadAt(tail, int64(len(data)-1000))
		if n != 1000 || !errors.Is(err, io.EOF) || !bytes.Equal(tail[:n], data[len(data)-1000:]) {
			t.Fatalf("disk %d: a read past the end gave %d bytes and %v", i, n, err)
		}
		_ = direct[i].Close()
	}
	for _, d := range opened {
		_ = d.Close()
	}
}

func TestARemoteSourceDescribesADiskWithoutOpeningIt(t *testing.T) {
	src, disks := twoDisks(t)
	remote := serveRemote(t, src).(interface {
		Describe(context.Context, diskimage.Identity) (diskimage.Layout, error)
	})
	l, err := remote.Describe(context.Background(), disks[1].id)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Partitions) != 3 || !bytes.Equal(l.Head, disks[1].data[:len(l.Head)]) || len(l.Tail) != 33*512 {
		t.Fatalf("layout %+v", l)
	}
	if src.closed.Load() != 0 {
		t.Fatal("describing opened a disk session")
	}
}

func TestClosingTheLastRemoteDiskReleasesTheSnapshotOnTheServer(t *testing.T) {
	src, _ := twoDisks(t)
	remote := serveRemote(t, src)
	ctx := context.Background()
	ids, _ := remote.List(ctx)
	opened, err := remote.Open(ctx, ids)
	if err != nil {
		t.Fatal(err)
	}
	_ = opened[0].Close()
	_ = opened[0].Close()
	if n := src.closed.Load(); n != 0 {
		t.Fatalf("%d disks closed on the server while one is still open here", n)
	}
	if err := opened[1].Close(); err != nil {
		t.Fatal(err)
	}
	if n := src.closed.Load(); n != 2 {
		t.Fatalf("%d disks closed on the server after both closed here", n)
	}
}

func TestAnIdleRemoteSessionIsReleased(t *testing.T) {
	defer diskimage.SetRemoteForTest(16<<20, 50*time.Millisecond)()
	src, _ := twoDisks(t)
	remote := serveRemote(t, src)
	ctx := context.Background()
	ids, _ := remote.List(ctx)
	opened, err := remote.Open(ctx, ids)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for src.closed.Load() != 2 {
		if time.Now().After(deadline) {
			t.Fatal("the idle session is still open")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := opened[0].ReadAt(make([]byte, 512), 0); err == nil || !strings.Contains(err.Error(), "no such disk") {
		t.Fatalf("a read after the session ended gave %v", err)
	}
}

func TestABackupThroughARemoteSourceStoresTheUsedBlocks(t *testing.T) {
	r := newRun(t, 4<<20)
	r.opts.Source = serveRemote(t, r.opts.Source)
	r.backup()
	_, snap := r.repo.Latest()
	d := r.disks[0]
	if got := segments(t, snap, "SNA", len(d.data)); !bytes.Equal(got, d.view()) {
		t.Fatal("the segments do not hold the used blocks with zeros elsewhere")
	}
}

func TestARemoteSourceTheServerRefusesOpensNoDisk(t *testing.T) {
	src, _ := twoDisks(t)
	remote := serveRemoteAdmitting(t, src, func(net.Conn) error { return errors.New("not this one") })
	ctx := context.Background()
	if _, err := remote.List(ctx); !errors.Is(err, diskimage.ErrNotAllowed) {
		t.Fatalf("List gave %v, want ErrNotAllowed", err)
	}
	ids := []diskimage.Identity{src.Images[0].Identity}
	if _, err := remote.Open(ctx, ids); !errors.Is(err, diskimage.ErrNotAllowed) {
		t.Fatalf("Open gave %v, want ErrNotAllowed", err)
	}
	if n := src.opened.Load(); n != 0 {
		t.Fatalf("the server opened disks %d times for a refused client", n)
	}
}
