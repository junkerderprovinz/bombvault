package main

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

const streamedImage = "sha256:1111111111111111111111111111111111111111111111111111111111111111"

func imageArchive(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	layer := strings.Repeat("l", 3000)
	if err := w.WriteHeader(&tar.Header{Name: "layer.tar", Mode: 0o644, Size: int64(len(layer))}); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, layer); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func savesImage(archive string) imageStreamDeps {
	return imageStreamDeps{
		save: func(context.Context, string) (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader(archive)), nil
		},
		exit:    func(int) {},
		signals: func(context.CancelFunc) func() { return func() {} },
	}
}

func TestImageStreamWritesTheArchiveUnchanged(t *testing.T) {
	archive := imageArchive(t) + strings.Repeat("\x00", 5000)
	stdout := &recordedStdout{log: &eventLog{}}
	stderr := &recordedStderr{}
	if code := runImageStream(context.Background(), []string{"--image", streamedImage}, stdout, stderr, savesImage(archive)); code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%q", code, stderr.String())
	}
	if stdout.String() != archive {
		t.Errorf("stdout has %d bytes, want the %d bytes of the archive", len(stdout.String()), len(archive))
	}
	if got := stdout.log.events(); len(got) != 1 || got[0] != "stdout closed" {
		t.Errorf("events = %v, want stdout closed", got)
	}
}

func TestImageStreamFailsForAnArchiveThatIsNotWhole(t *testing.T) {
	whole := imageArchive(t)
	for name, archive := range map[string]string{
		"cut off":                  whole[:1500],
		"ends in the daemon error": whole[:3584] + `{"message":"no space left on device"}`,
		"only the daemon error":    `{"message":"no space left on device"}`,
		"empty":                    "",
	} {
		t.Run(name, func(t *testing.T) {
			stderr := &recordedStderr{}
			if code := runImageStream(context.Background(), []string{"--image", streamedImage}, &recordedStdout{}, stderr, savesImage(archive)); code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if stderr.String() == "" {
				t.Error("nothing on stderr says why")
			}
		})
	}
}

func TestImageStreamFailsWhenTheDaemonDoesNotSave(t *testing.T) {
	deps := savesImage("")
	deps.save = func(context.Context, string) (io.ReadCloser, error) { return nil, errors.New("no such image") }
	stderr := &recordedStderr{}
	if code := runImageStream(context.Background(), []string{"--image", streamedImage}, &recordedStdout{}, stderr, deps); code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "no such image") {
		t.Errorf("stderr = %q, want the daemon's reason", stderr.String())
	}
}

func TestImageStreamTakesOnlyAnImageID(t *testing.T) {
	for name, args := range map[string][]string{
		"no image":     nil,
		"a name":       {"--image", "web:latest"},
		"a short id":   {"--image", "sha256:1111"},
		"one too many": {"--image", streamedImage, "web"},
	} {
		t.Run(name, func(t *testing.T) {
			deps := savesImage("")
			deps.save = func(context.Context, string) (io.ReadCloser, error) {
				t.Error("a usage error must not reach the daemon")
				return nil, errors.New("unreachable")
			}
			if code := runImageStream(context.Background(), args, &recordedStdout{}, &recordedStderr{}, deps); code != 2 {
				t.Errorf("exit code = %d, want 2", code)
			}
		})
	}
}

func TestImageStreamGivesUpOnAReaderThatWentAway(t *testing.T) {
	shrinkWriteStall(t, 40*time.Millisecond)
	exited := make(chan int, 1)
	deps := savesImage(imageArchive(t))
	deps.exit = func(code int) { exited <- code }
	writer := &blockedWriter{release: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		defer close(done)
		runImageStream(context.Background(), []string{"--image", streamedImage}, writer, &recordedStderr{}, deps)
	}()
	select {
	case code := <-exited:
		if code != 1 {
			t.Errorf("exit code = %d, want 1", code)
		}
	case <-time.After(2 * time.Second):
		t.Error("the helper waited for the blocked writer instead of giving up")
	}
	close(writer.release)
	<-done
}
