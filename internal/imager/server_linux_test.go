package imager

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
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
	dir := t.TempDir()
	path := filepath.Join(dir, "s")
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
	c, err := Dial(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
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

func TestHelperRefusesDisksItDoesNotHave(t *testing.T) {
	c := startServer(t, os.Getuid())
	_, _, err := c.Open(context.Background(), []string{"sdz"})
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

func TestHelperNamesAnUnknownRequest(t *testing.T) {
	c := startServer(t, os.Getuid())
	_, _, err := c.call(context.Background(), Request{Verb: "format"}, nil)
	if err == nil || !strings.Contains(err.Error(), "format") {
		t.Fatalf("err = %v", err)
	}
	if _, err := c.Hello(context.Background()); err != nil {
		t.Fatalf("the session ended after a refusal: %v", err)
	}
}
