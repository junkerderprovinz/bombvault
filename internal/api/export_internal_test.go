package api

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// SetDrillLockTimingsForTest shortens the scheduled drill's lock wait and poll
// interval so api_test tests can reach the timeout path quickly. It returns a
// function that restores the old values.
func SetDrillLockTimingsForTest(wait, poll time.Duration) (restore func()) {
	oldWait, oldPoll := drillLockWait, drillLockPoll
	drillLockWait, drillLockPoll = wait, poll
	return func() { drillLockWait, drillLockPoll = oldWait, oldPoll }
}

// SetSlowBackupStepForTest shortens how long a backup step runs before the log
// names it. It returns a function that restores the old value.
func SetSlowBackupStepForTest(d time.Duration) (restore func()) {
	old := slowBackupStep
	slowBackupStep = d
	return func() { slowBackupStep = old }
}

// CountRepoRelaxForTest counts the passes that make a repository readable, by
// repository, until restore runs.
func CountRepoRelaxForTest() (passes func(repo string) int, restore func()) {
	var mu sync.Mutex
	n := map[string]int{}
	old := relaxRepo
	relaxRepo = func(repo, stampDir string) {
		mu.Lock()
		n[filepath.Clean(repo)]++
		mu.Unlock()
		old(repo, stampDir)
	}
	passes = func(repo string) int {
		mu.Lock()
		defer mu.Unlock()
		return n[filepath.Clean(repo)]
	}
	return passes, func() { relaxRepo = old }
}

// WithBeforeRestoreForTest marks ctx as the backup taken right before a restore.
func WithBeforeRestoreForTest(ctx context.Context) context.Context {
	return withBeforeRestore(ctx, "")
}

func TestDedupPaths(t *testing.T) {
	in := []string{"/a/b", "/a/b", "/a/b/c", "/a/d", "/a/b/c/d"}
	got := dedupPaths(in)
	want := []string{filepath.Clean("/a/b"), filepath.Clean("/a/d")}
	if len(got) != len(want) {
		t.Fatalf("dedupPaths(%v) = %v, want %v", in, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("dedupPaths[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

// A source path outside the mount root is archived under its base name, never
// with a "../" prefix that would escape the target on extraction.
func TestAddToTarNeverEscapes(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "mount") // need not exist
	outside := filepath.Join(dir, "elsewhere", "secret")
	if err := os.MkdirAll(outside, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "f.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := addToTar(tw, root, outside); err != nil {
		t.Fatalf("addToTar: %v", err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}

	tr := tar.NewReader(&buf)
	var sawFile bool
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(hdr.Name, "..") || strings.Contains(hdr.Name, "/../") {
			t.Fatalf("tar entry escapes the tree: %q", hdr.Name)
		}
		if hdr.Name == "secret/f.txt" {
			sawFile = true
		}
	}
	if !sawFile {
		t.Fatal(`expected entry "secret/f.txt" (re-rooted at the source base)`)
	}
}

// PairedContextForTest marks ctx as the session of a paired phone, for the
// api_test tests that start work the way a phone does.
func PairedContextForTest(ctx context.Context) context.Context {
	return context.WithValue(ctx, pairedKey{}, true)
}
