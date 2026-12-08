//go:build !windows

package ipc_test

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/ipc"
)

func TestTheSocketIsTheOwnersAlone(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	l, err := ipc.Listen()
	if err != nil {
		t.Fatal(err)
	}
	serve(t, l)

	fi, err := os.Stat(filepath.Join(dir, "bombvault.sock"))
	if err != nil {
		t.Fatal(err)
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Fatalf("mode = %o, want 600", perm)
	}
	if got := get(t); got != "ok /api/status" {
		t.Fatalf("answer = %q", got)
	}
}

func TestASocketLeftByACrashedRunIsReplaced(t *testing.T) {
	addr := testAddress(t)
	stale, err := net.Listen("unix", addr)
	if err != nil {
		t.Fatal(err)
	}
	stale.(*net.UnixListener).SetUnlinkOnClose(false)
	_ = stale.Close()

	l, err := ipc.Listen(ipc.At(addr))
	if err != nil {
		t.Fatalf("Listen over a stale socket: %v", err)
	}
	serve(t, l)
	if got := get(t, ipc.At(addr)); got != "ok /api/status" {
		t.Fatalf("answer = %q", got)
	}
}

func TestWithoutARuntimeFolderListenFails(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "")
	if l, err := ipc.Listen(); err == nil {
		_ = l.Close()
		t.Fatal("Listen found a place without XDG_RUNTIME_DIR")
	}
}
