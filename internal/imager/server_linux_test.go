package imager

import (
	"context"
	"errors"
	"log"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
)

func TestProcStartSkipsSpacesInTheName(t *testing.T) {
	stat := "4242 (my (odd) prog) S 1 4242 4242 0 -1 4194560 100 0 0 0 1 2 0 0 20 0 1 0 987654 1000 200"
	got, err := procStart(stat)
	if err != nil || got != "987654" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "diskimage", "linuxdisk", "testdata", name)) //nolint:gosec // G304: a fixture
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// startServer runs a helper on a socket in a temporary folder with
// programs answered from the fixtures, and dials it.
func startServer(t *testing.T, uid int) *Client {
	t.Helper()
	path := serveFixtures(t, uid)
	c, err := Dial(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// socketPath returns a free socket address. The folder of t.TempDir carries the
// test's name, and an address holds only 107 characters.
func socketPath(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "bv")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return filepath.Join(dir, "s")
}

// serveFixtures runs the helper of startServer and returns its socket.
func serveFixtures(t *testing.T, uid int) string {
	t.Helper()
	dir := t.TempDir()
	path := socketPath(t)
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	run := func(_ context.Context, name string, args ...string) ([]byte, error) {
		switch name {
		case "lsblk":
			return fixture(t, "stack577-lsblk.json"), nil
		case "pvs", "vgs", "lvs":
			if len(args) > 0 && args[0] == "--noheadings" {
				return nil, nil
			}
			return fixture(t, "stack577-"+name+".json"), nil
		case "cryptsetup":
			return fixture(t, "luks2-dump.json"), nil
		case "findmnt":
			return []byte(`{"filesystems":[]}`), nil
		case "btrfs":
			return nil, nil
		}
		return nil, errors.New("not in this test: " + name + " " + strings.Join(args, " "))
	}
	srv := &Server{
		UID: uid, Version: "test", Loops: true, Run: run,
		Root:    fstest.MapFS{"etc/os-release": {Data: []byte("ID=arch\n")}},
		WorkDir: dir, StateDir: dir,
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx, ln) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("the helper did not stop")
		}
	})
	return path
}

func TestHelperGreetsAndProbesOverTheSocket(t *testing.T) {
	c := startServer(t, os.Getuid())
	ctx := context.Background()
	h, err := c.Hello(ctx)
	if err != nil || h.Protocol != Protocol || h.Version != "test" {
		t.Fatalf("hello = %+v, %v", h, err)
	}
	st, err := c.Probe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := st.Device("labroot"); !ok || len(st.Groups) != 1 {
		t.Fatalf("stack = %+v", st)
	}
}

func TestHelperTurnsAwayAnotherUser(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root is always let in")
	}
	c := startServer(t, os.Getuid()+1)
	_, err := c.Hello(context.Background())
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeDenied {
		t.Fatalf("err = %v, want a denial", err)
	}
}

func TestClientReadsADenialSentBeforeItsRequest(t *testing.T) {
	path := socketPath(t)
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close() //nolint:errcheck // test listener
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		c, err := ln.AcceptUnix()
		if err != nil {
			return
		}
		_ = conn{c: c}.send(Response{Error: "not allowed", Code: CodeDenied}, nil)
		_ = c.Close()
	}()
	c, err := Dial(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close() //nolint:errcheck // test client
	<-closed
	_, err = c.Hello(context.Background())
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeDenied {
		t.Fatalf("err = %v, want a denial", err)
	}
}

func TestHelperRefusesDisksItDoesNotHave(t *testing.T) {
	c := startServer(t, os.Getuid())
	_, _, err := c.Open(context.Background(), []string{"sdz"}, "")
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeInvalid {
		t.Fatalf("err = %v", err)
	}
}

func TestHelperMapsOnlyDevicesOfAnOpenSet(t *testing.T) {
	c := startServer(t, os.Getuid())
	_, err := c.Map(context.Background(), "../../etc/shadow", "ext4")
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeInvalid {
		t.Fatalf("err = %v", err)
	}
}

func TestHelperBacksUpOnlyAFileSetOfAnOpenSet(t *testing.T) {
	c := startServer(t, os.Getuid())
	_, err := c.Backup(context.Background(), BackupRequest{Set: 0, Repo: "/tmp/r"}, nil)
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeInvalid {
		t.Fatalf("err = %v", err)
	}
}

func TestHelperAttachesOnlyAnImageFileOpenForWriting(t *testing.T) {
	c := startServer(t, os.Getuid())
	file := filepath.Join(t.TempDir(), "disk.img")
	if err := os.WriteFile(file, make([]byte, 1<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	readOnly, err := os.Open(file) //nolint:gosec // G304: the test's own image file
	if err != nil {
		t.Fatal(err)
	}
	defer readOnly.Close() //nolint:errcheck // read only
	dir, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close() //nolint:errcheck // read only
	for _, f := range []*os.File{readOnly, dir} {
		_, err := c.Attach(context.Background(), f)
		var e *Error
		if !errors.As(err, &e) || e.Code != CodeDenied {
			t.Errorf("%s: err = %v, want a denial", f.Name(), err)
		}
	}
	_, _, err = c.call(context.Background(), Request{Verb: VerbAttach}, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "without an image") {
		t.Errorf("an attach without a file: %v", err)
	}
}

func TestHelperNamesAnUnknownRequest(t *testing.T) {
	c := startServer(t, os.Getuid())
	_, _, err := c.call(context.Background(), Request{Verb: "format"}, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "format") {
		t.Fatalf("err = %v", err)
	}
	if _, err := c.Hello(context.Background()); err != nil {
		t.Fatalf("the session ended after a refusal: %v", err)
	}
}

func TestHelperReadsADatasetFromARecursiveSnapshotOfItsPool(t *testing.T) {
	state := t.TempDir()
	var calls []string
	srv := &Server{StateDir: state, Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
		if name == "findmnt" {
			return []byte(`{"filesystems":[{"target":"/t","source":"tank"},{"target":"/t/.zfs/snapshot/` + zfsSnapName + `","source":"tank@` + zfsSnapName + `"},{"target":"/o","source":"other@` + zfsSnapName + `"}]}`), nil
		}
		calls = append(calls, name+" "+strings.Join(args, " "))
		return nil, nil
	}}
	x := &session{srv: srv}
	ctx := context.Background()
	var paths []string
	for _, ds := range []string{"tank", "tank/home"} {
		path, err := x.fileSetPath(ctx, linuxdisk.Stack{}, linuxdisk.FileSet{Device: ds, FSType: "zfs", Target: "/t", Via: linuxdisk.ViaZFS})
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	home := filepath.Join(state, "mnt", "tank_home")
	if paths[1] != home {
		t.Fatalf("paths = %q", paths)
	}
	want := []string{
		"zfs destroy -r tank@" + zfsSnapName,
		"zfs snapshot -r tank@" + zfsSnapName,
		"mount -t zfs -o ro tank@" + zfsSnapName + " " + paths[0],
		"mount -t zfs -o ro tank/home@" + zfsSnapName + " " + home,
	}
	if !slices.Equal(calls, want) {
		t.Fatalf("calls = %q\nwant one snapshot of the pool, each dataset mounted on its own: %q", calls, want)
	}
	calls = nil
	x.release(ctx)
	want = []string{"umount " + home, "umount " + paths[0], "umount /t/.zfs/snapshot/" + zfsSnapName, "zfs destroy -r tank@" + zfsSnapName}
	if !slices.Equal(calls, want) {
		t.Fatalf("release ran %q, want %q", calls, want)
	}
}

func TestHelperReadsAZFSVolumeThroughAReadOnlyCloneOfItsSnapshot(t *testing.T) {
	var calls []string
	srv := &Server{StateDir: t.TempDir(), Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
		if name == "findmnt" {
			return []byte(`{"filesystems":[]}`), nil
		}
		calls = append(calls, name+" "+strings.Join(args, " "))
		return nil, nil
	}}
	x := &session{srv: srv}
	ctx := context.Background()
	dev, err := x.volumePath(ctx, "tank/vm/disk0")
	if err != nil {
		t.Fatal(err)
	}
	clone := "tank/vm/disk0-" + zfsSnapName
	if dev != "/dev/zvol/"+clone {
		t.Fatalf("device %q", dev)
	}
	want := []string{
		"zfs destroy -r tank@" + zfsSnapName,
		"zfs snapshot -r tank@" + zfsSnapName,
		"zfs clone -o readonly=on -o volmode=dev tank/vm/disk0@" + zfsSnapName + " " + clone,
		"udevadm wait --settle --timeout=60 " + dev,
	}
	if !slices.Equal(calls, want) {
		t.Fatalf("calls = %q\nwant %q", calls, want)
	}
	calls = nil
	x.release(ctx)
	want = []string{"zfs destroy " + clone, "zfs destroy -r tank@" + zfsSnapName}
	if !slices.Equal(calls, want) {
		t.Fatalf("release ran %q, want %q", calls, want)
	}
}

func arrayStack() linuxdisk.Stack {
	return linuxdisk.Stack{
		Devices: []linuxdisk.Device{{Name: "md127", Kind: linuxdisk.KindRaid, Path: "/dev/md127"}},
		Arrays:  []linuxdisk.Array{{Device: "md127"}},
	}
}

func TestHelperHoldsAnArrayReadOnlyWhileItsDisksAreRead(t *testing.T) {
	var calls []string
	srv := &Server{Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
		calls = append(calls, name+" "+strings.Join(args, " "))
		return nil, nil
	}}
	x := &session{srv: srv}
	ctx := context.Background()
	if err := x.holdArrays(ctx, arrayStack()); err != nil {
		t.Fatal(err)
	}
	if want := []string{"mdadm --readonly /dev/md127"}; !slices.Equal(calls, want) {
		t.Fatalf("calls = %q, want %q", calls, want)
	}
	calls = nil
	x.release(ctx)
	if want := []string{"mdadm --readwrite /dev/md127"}; !slices.Equal(calls, want) {
		t.Fatalf("release ran %q, want %q", calls, want)
	}
}

func TestHelperFreezesAnArrayInUseUntilItIsClean(t *testing.T) {
	var calls []string
	states := []string{"active", "clean, resyncing (PENDING)"}
	srv := &Server{Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
		call := name + " " + strings.Join(args, " ")
		calls = append(calls, call)
		switch call {
		case "mdadm --readonly /dev/md127":
			return nil, errors.New("mdadm: failed to set readonly for /dev/md127: Device or resource busy")
		case "mdadm --detail /dev/md127":
			s := states[0]
			states = states[1:]
			return []byte("/dev/md127:\n           Version : 1.2\n             State : " + s + "\n"), nil
		}
		return nil, nil
	}}
	x := &session{srv: srv}
	ctx := context.Background()
	if err := x.holdArrays(ctx, arrayStack()); err != nil {
		t.Fatal(err)
	}
	want := []string{"mdadm --readonly /dev/md127", "mdadm --action=frozen /dev/md127", "mdadm --detail /dev/md127", "mdadm --detail /dev/md127"}
	if !slices.Equal(calls, want) {
		t.Fatalf("calls = %q, want %q", calls, want)
	}
	calls = nil
	x.release(ctx)
	if want := []string{"mdadm --action=idle /dev/md127"}; !slices.Equal(calls, want) {
		t.Fatalf("release ran %q, want %q", calls, want)
	}
}

func TestHelperRefusesAnArrayThatKeepsWriting(t *testing.T) {
	defer func(d time.Duration) { arrayCalm = d }(arrayCalm)
	arrayCalm = 50 * time.Millisecond
	srv := &Server{Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
		switch strings.Join(args, " ") {
		case "--readonly /dev/md127":
			return nil, errors.New("busy")
		case "--detail /dev/md127":
			return []byte("             State : active\n"), nil
		}
		return nil, nil
	}}
	x := &session{srv: srv}
	err := x.holdArrays(context.Background(), arrayStack())
	if err == nil || !strings.Contains(err.Error(), "md127") {
		t.Fatalf("err = %v, want a refusal naming the array", err)
	}
}

type lockedLog struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

func TestHelperLogsEachRequestWithItsDuration(t *testing.T) {
	var out lockedLog
	log.SetOutput(&out)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	c := startServer(t, os.Getuid())
	if _, err := c.Probe(context.Background()); err != nil {
		t.Fatal(err)
	}
	// The helper logs its own line after the reply has gone out.
	deadline := time.Now().Add(5 * time.Second)
	for {
		got := out.String()
		if strings.Contains(got, "imager: probe start") && strings.Contains(got, "imager: probe done in ") &&
			strings.Contains(got, "imager client: probe answered in ") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("log = %q", got)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
