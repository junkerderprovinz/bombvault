package rescuemedia

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type fileDevice struct{ *os.File }

// flaky reads back something other than what was written.
type flaky struct{ fileDevice }

func (f flaky) ReadAt(p []byte, off int64) (int, error) {
	n, err := f.fileDevice.ReadAt(p, off)
	if n > 0 {
		p[0] ^= 0xff
	}
	return n, err
}

func isoFile(t *testing.T, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "rescue.iso")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func stick(t *testing.T) fileDevice {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), "stick.img"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return fileDevice{f}
}

func TestCopyWritesTheISOFromTheFirstByteAndReadsItBack(t *testing.T) {
	data := bytes.Repeat([]byte{1, 2, 3, 4, 5, 6, 7}, 1_000_003)
	dev := stick(t)
	var phases []string
	err := Copy(context.Background(), isoFile(t, data), dev, nil, func(phase string, done float64) {
		if len(phases) == 0 || phases[len(phases)-1] != phase {
			phases = append(phases, phase)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(dev.Name())
	if !bytes.Equal(got[:len(data)], data) || len(got)%block != 0 {
		t.Errorf("the stick holds %d bytes", len(got))
	}
	if len(phases) != 2 || phases[0] != "write" || phases[1] != "verify" {
		t.Errorf("phases %v", phases)
	}
}

func TestCopyNamesAStickThatReadsBackWrong(t *testing.T) {
	err := Copy(context.Background(), isoFile(t, []byte("rescue")), flaky{stick(t)}, nil, func(string, float64) {})
	if !errors.Is(err, ErrVerify) {
		t.Errorf("got %v", err)
	}
}

func TestVersionOnReadsTheApplicationOfTheISO(t *testing.T) {
	img := make([]byte, 18*2048)
	pvd := img[16*2048:]
	pvd[0] = 1
	copy(pvd[1:], "CD001")
	app := []byte("BombVault Rescue 10.8.1")
	copy(pvd[574:702], append(app, bytes.Repeat([]byte(" "), 128-len(app))...))
	if v := VersionOn(bytes.NewReader(img)); v != "10.8.1" {
		t.Errorf("version %q", v)
	}
	copy(pvd[574:702], bytes.Repeat([]byte(" "), 128))
	copy(pvd[574:], "DEBIAN LIVE")
	if v := VersionOn(bytes.NewReader(img)); v != "" {
		t.Errorf("another ISO gave %q", v)
	}
	if v := VersionOn(bytes.NewReader(make([]byte, 100))); v != "" {
		t.Errorf("an empty stick gave %q", v)
	}
}
