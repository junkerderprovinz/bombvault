package rescuemedia

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestTheSettingsOfAStickFillOneSectorAndReadBack(t *testing.T) {
	b := Settings{Keyboard: "de"}.Block()
	if len(b) != SettingsSize || !bytes.HasPrefix(b, []byte(settingsMarker)) {
		t.Fatalf("block of %d bytes: %q", len(b), b[:64])
	}
	if got := ParseSettings(b); got.Keyboard != "de" {
		t.Errorf("read back %+v", got)
	}
	if got := ParseSettings([]byte("keyboard=$(reboot)\n")); got.Keyboard != "" {
		t.Errorf("a layout that is none was kept: %+v", got)
	}
}

func TestCopyWritesTheChosenSettingsIntoTheirSector(t *testing.T) {
	data := bytes.Repeat([]byte{9}, 6<<20)
	at := 5<<20 + 3*2048
	copy(data[at:], Settings{Keyboard: "us"}.Block())
	// A marker that does not start a sector is the text of some file.
	copy(data[100:], settingsMarker)
	dev := stick(t)
	if err := Copy(context.Background(), isoFile(t, data), dev, Settings{Keyboard: "fr"}.Block(), func(string, float64) {}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(dev.Name())
	if s := ParseSettings(got[at : at+SettingsSize]); s.Keyboard != "fr" {
		t.Errorf("the stick says %+v", s)
	}
	if !bytes.Equal(got[100:100+len(settingsMarker)], []byte(settingsMarker)) {
		t.Error("text outside the settings sector was changed")
	}
	if !bytes.Equal(got[:at], data[:at]) || !bytes.Equal(got[at+SettingsSize:len(data)], data[at+SettingsSize:]) {
		t.Error("the rest of the ISO was changed")
	}
}

func TestAWriterThatTakesAWholeImageGetsTheISOWithTheChosenSettings(t *testing.T) {
	data := bytes.Repeat([]byte{7}, 3<<20)
	at := 2<<20 + 2048
	copy(data[at:], Settings{}.Block())
	iso := isoFile(t, data)
	var sent string
	var got []byte
	write := func(_ context.Context, img, dev string, report func(string, float64)) error {
		sent = dev
		got, _ = os.ReadFile(img) //nolint:gosec // G304: the copy under test
		report("write", 1)
		return nil
	}
	var phases []string
	err := WriteThrough(context.Background(), iso, Stick{Where: "/dev/sdb"}, Settings{Keyboard: "de"}, func(p string, _ float64) { phases = append(phases, p) }, write)
	if err != nil {
		t.Fatal(err)
	}
	if sent != "/dev/sdb" || len(phases) != 1 {
		t.Errorf("wrote onto %q with phases %q", sent, phases)
	}
	if s := ParseSettings(got[at : at+SettingsSize]); s.Keyboard != "de" {
		t.Errorf("the image says %+v", s)
	}
	if !bytes.Equal(got[:at], data[:at]) || !bytes.Equal(got[at+SettingsSize:len(data)], data[at+SettingsSize:]) {
		t.Error("bytes outside the settings sector changed")
	}
	left, _ := os.ReadDir(filepath.Dir(iso))
	if len(left) != 1 {
		t.Errorf("the copy stayed behind: %v", left)
	}

	refused := errors.New("no helper")
	if err := WriteThrough(context.Background(), iso, Stick{Where: "/dev/sdb"}, Settings{}, func(string, float64) {}, func(context.Context, string, string, func(string, float64)) error { return refused }); !errors.Is(err, refused) {
		t.Errorf("the writer's error became %v", err)
	}
}
