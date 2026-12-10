package api

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// buildTestDumpZip builds a zip the way restic's `dump -a zip` writes it:
// files deflated, directories stored. A name ending in "/" becomes a directory
// entry and its content is ignored.
func buildTestDumpZip(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		hdr := &zip.FileHeader{Name: name, Method: zip.Deflate}
		if strings.HasSuffix(name, "/") {
			hdr.Method = zip.Store
			hdr.SetMode(os.ModeDir | 0o700)
			content = nil
		} else {
			hdr.SetMode(0o600)
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatalf("create header %s: %v", name, err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip writer: %v", err)
	}
	return buf.Bytes()
}

func TestFlashZipJunkEntry(t *testing.T) {
	cases := []struct {
		name string
		size uint64
		want bool
	}{
		{".git", 0, true},
		{".git/config", 475, true},
		{".git/objects/ab/cdef", 100, true},
		{".gitattributes", 180, true},
		{"System Volume Information", 0, true},
		{"System Volume Information/IndexerVolumeGuid", 76, true},
		{"FSCK0000.REC", 32768, true},
		{"FSCK123456.REC", 100, true},
		{"260325124039.BMP", 0, true},
		{"previous", 0, true},
		{"previous/bzimage", 9821184, true},
		{"previous/bzmodules", 771751936, true},
		{"config/plugins/gitkeep-note.txt", 12, false},
		{"notFSCK.REC", 10, false},
		{"syslinux/splash.bmp", 45678, false},
		{"bzfirmware", 323293184, false},
		{"EFI/boot/bootx64.efi", 199952, false},
		{"config/previous-attempt.log", 40, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := flashZipJunkEntry(tc.name, tc.size); got != tc.want {
				t.Errorf("flashZipJunkEntry(%q, %d) = %v, want %v", tc.name, tc.size, got, tc.want)
			}
		})
	}
}

// appendStoredSymlink rebuilds raw with one more entry, a symlink stored the
// way restic writes it.
func appendStoredSymlink(t *testing.T, raw []byte, name, target string) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range zr.File {
		if err := zw.Copy(f); err != nil {
			t.Fatal(err)
		}
	}
	hdr := &zip.FileHeader{Name: name, Method: zip.Store}
	hdr.SetMode(os.ModeSymlink | 0o777)
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(target)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestFilterFlashZipCopiesEachEntryAsResticWroteIt(t *testing.T) {
	content := bytes.Repeat([]byte("compressible-content-"), 500)
	raw := buildTestDumpZip(t, map[string][]byte{"bzfirmware": content, "EFI/": nil})
	raw = appendStoredSymlink(t, raw, "syslinux/menu.cfg", "syslinux.cfg")
	zrIn, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	in := map[string]*zip.File{}
	for _, f := range zrIn.File {
		in[f.Name] = f
	}

	var out bytes.Buffer
	if err := filterFlashZip(bytes.NewReader(raw), int64(len(raw)), &out); err != nil {
		t.Fatalf("filterFlashZip: %v", err)
	}
	zrOut, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatalf("output is not a valid zip: %v", err)
	}
	if len(zrOut.File) != 3 {
		t.Fatalf("output entry count = %d, want 3", len(zrOut.File))
	}
	for _, f := range zrOut.File {
		src := in[f.Name]
		if f.Method != src.Method || f.CRC32 != src.CRC32 || f.CompressedSize64 != src.CompressedSize64 {
			t.Errorf("%s: method %d, crc %x, %d bytes; restic wrote method %d, crc %x, %d bytes",
				f.Name, f.Method, f.CRC32, f.CompressedSize64, src.Method, src.CRC32, src.CompressedSize64)
		}
	}
	rc, err := zrOut.Open("bzfirmware")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rc.Close() }()
	got, err := io.ReadAll(rc)
	if err != nil || !bytes.Equal(got, content) {
		t.Fatalf("bzfirmware does not read back to its bytes (%v)", err)
	}
}

func TestFilterFlashZipDropsJunkEntries(t *testing.T) {
	raw := buildTestDumpZip(t, map[string][]byte{
		"bzfirmware":                 []byte("real boot content"),
		"EFI/":                       nil,
		"EFI/boot/bootx64.efi":       []byte("real efi content"),
		".git/":                      nil,
		".git/config":                []byte("[core]"),
		".gitattributes":             []byte("* -text"),
		"System Volume Information/": nil,
		"System Volume Information/IndexerVolumeGuid": []byte("guid"),
		"FSCK0000.REC":       bytes.Repeat([]byte{0}, 100),
		"260325124039.BMP":   nil,
		"previous/":          nil,
		"previous/bzimage":   []byte("stale prior-version kernel"),
		"previous/bzmodules": []byte("stale prior-version modules"),
	})

	var out bytes.Buffer
	if err := filterFlashZip(bytes.NewReader(raw), int64(len(raw)), &out); err != nil {
		t.Fatalf("filterFlashZip: %v", err)
	}

	zrOut, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	survivors := map[string]bool{}
	for _, f := range zrOut.File {
		survivors[f.Name] = true
	}
	want := map[string]bool{"bzfirmware": true, "EFI/": true, "EFI/boot/bootx64.efi": true}
	if len(survivors) != len(want) {
		t.Fatalf("survivors = %v, want exactly %v", survivors, want)
	}
	for name := range want {
		if !survivors[name] {
			t.Errorf("%s should have survived, survivors = %v", name, survivors)
		}
	}
}

func TestFilterFlashZipPreservesNonEmptyBMP(t *testing.T) {
	raw := buildTestDumpZip(t, map[string][]byte{
		"syslinux/splash.bmp": bytes.Repeat([]byte{0x42, 0x4d}, 200),
	})

	var out bytes.Buffer
	if err := filterFlashZip(bytes.NewReader(raw), int64(len(raw)), &out); err != nil {
		t.Fatalf("filterFlashZip: %v", err)
	}
	zrOut, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if len(zrOut.File) != 1 || zrOut.File[0].Name != "syslinux/splash.bmp" {
		t.Fatalf("a non-empty .bmp must survive the filter, got %v", zrOut.File)
	}
}

func TestFilterFlashZipPreservesDirectoryEntries(t *testing.T) {
	raw := buildTestDumpZip(t, map[string][]byte{
		"EFI/":      nil,
		"EFI/boot/": nil,
	})

	var out bytes.Buffer
	if err := filterFlashZip(bytes.NewReader(raw), int64(len(raw)), &out); err != nil {
		t.Fatalf("filterFlashZip: %v", err)
	}
	zrOut, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if len(zrOut.File) != 2 {
		t.Fatalf("output entry count = %d, want 2", len(zrOut.File))
	}
	for _, f := range zrOut.File {
		if !f.FileInfo().IsDir() {
			t.Errorf("%s should still be a directory entry after the filter", f.Name)
		}
	}
}

func TestFilterFlashZipRejectsInvalidInput(t *testing.T) {
	garbage := []byte("not a zip file at all")
	var out bytes.Buffer
	if err := filterFlashZip(bytes.NewReader(garbage), int64(len(garbage)), &out); err == nil {
		t.Fatal("expected an error for non-zip input")
	}
}

// compatFakeEngine implements only DumpZip, the one engine method
// dumpFlashZip calls.
type compatFakeEngine struct {
	ResticEngine
	dumpBytes []byte
	dumpErr   error
}

func (f *compatFakeEngine) DumpZip(_ context.Context, _, _, _ string, w io.Writer, _ restic.Mode) error {
	if f.dumpErr != nil {
		return f.dumpErr
	}
	_, err := w.Write(f.dumpBytes)
	return err
}

func TestDumpFlashZipCompatFilters(t *testing.T) {
	raw := buildTestDumpZip(t, map[string][]byte{
		"bzfirmware":     bytes.Repeat([]byte("firmware-bytes-"), 100),
		".gitattributes": []byte("* -text"),
		".git/config":    []byte("[core]"),
	})
	dataDir := t.TempDir()
	svc := &Service{
		cfg:    config.Config{DataDir: dataDir},
		engine: &compatFakeEngine{dumpBytes: raw},
	}

	var out bytes.Buffer
	if err := svc.dumpFlashZip(context.Background(), "repo", "snap", "/host/boot", &out, restic.Mode{}); err != nil {
		t.Fatalf("dumpFlashZip: %v", err)
	}

	zr, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatalf("output is not a valid zip: %v", err)
	}
	if len(zr.File) != 1 || zr.File[0].Name != "bzfirmware" {
		t.Fatalf("output entries = %v, want only [bzfirmware]", zr.File)
	}
	if zr.File[0].Method != zip.Deflate {
		t.Fatalf("bzfirmware method = %v, want Deflate", zr.File[0].Method)
	}

	if left, _ := os.ReadDir(dataDir); len(left) != 0 {
		t.Fatalf("scratch file must be removed, data dir holds %v", left)
	}
}

func TestTheScratchOfAFlashZipCutShortGoesAtTheNextStart(t *testing.T) {
	dataDir := t.TempDir()
	for _, name := range []string{".flash-download-123.zip", ".flash-download.tmp.zip", "bombvault.db"} {
		if err := os.WriteFile(filepath.Join(dataDir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	(&Service{cfg: config.Config{DataDir: dataDir}}).SweepFlashZipScratch()
	left, _ := os.ReadDir(dataDir)
	if len(left) != 1 || left[0].Name() != "bombvault.db" {
		t.Fatalf("data dir holds %v, want only bombvault.db", left)
	}
}

// gatedDumpEngine writes the first half of each dump, waits for the gate and
// writes the rest, so two dumps can be held in flight together.
type gatedDumpEngine struct {
	ResticEngine
	dumps   map[string][]byte
	started chan string
	gate    chan struct{}
}

func (e *gatedDumpEngine) DumpZip(_ context.Context, _, snapshotID, _ string, w io.Writer, _ restic.Mode) error {
	raw := e.dumps[snapshotID]
	half := len(raw) / 2
	if _, err := w.Write(raw[:half]); err != nil {
		return err
	}
	e.started <- snapshotID
	<-e.gate
	_, err := w.Write(raw[half:])
	return err
}

func TestTwoFlashDownloadsAtOnceEachGetTheirOwnSnapshot(t *testing.T) {
	type result struct {
		want []byte
		out  bytes.Buffer
		err  error
	}
	results := map[string]*result{
		"yesterday": {want: bytes.Repeat([]byte("yesterday "), 200)},
		"lastweek":  {want: bytes.Repeat([]byte("last week "), 300)},
	}
	eng := &gatedDumpEngine{dumps: map[string][]byte{}, started: make(chan string, 2), gate: make(chan struct{})}
	for snap, r := range results {
		eng.dumps[snap] = buildTestDumpZip(t, map[string][]byte{"config/ident.cfg": r.want})
	}
	svc := &Service{cfg: config.Config{DataDir: t.TempDir()}, engine: eng}

	var wg sync.WaitGroup
	for snap, r := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.err = svc.dumpFlashZip(context.Background(), "repo", snap, "/boot", &r.out, restic.Mode{})
		}()
	}
	<-eng.started
	<-eng.started
	close(eng.gate)
	wg.Wait()

	for snap, r := range results {
		if r.err != nil {
			t.Fatalf("%s: %v", snap, r.err)
		}
		zr, err := zip.NewReader(bytes.NewReader(r.out.Bytes()), int64(r.out.Len()))
		if err != nil {
			t.Fatalf("%s: not a zip: %v", snap, err)
		}
		f, err := zr.Open("config/ident.cfg")
		if err != nil {
			t.Fatalf("%s: %v", snap, err)
		}
		got, err := io.ReadAll(f)
		_ = f.Close()
		if err != nil || !bytes.Equal(got, r.want) {
			t.Fatalf("%s: ident.cfg = %d bytes (%v), want the %d bytes of its own snapshot", snap, len(got), err, len(r.want))
		}
	}
}

func TestDumpFlashZipCompatDumpErrorCleansUpTempFile(t *testing.T) {
	dataDir := t.TempDir()
	svc := &Service{
		cfg:    config.Config{DataDir: dataDir},
		engine: &compatFakeEngine{dumpErr: errors.New("boom")},
	}

	var out bytes.Buffer
	err := svc.dumpFlashZip(context.Background(), "repo", "snap", "/host/boot", &out, restic.Mode{})
	if err == nil {
		t.Fatal("expected an error when DumpZip fails")
	}
	if out.Len() != 0 {
		t.Fatal("no bytes may be written to dst when the dump fails")
	}
	if left, _ := os.ReadDir(dataDir); len(left) != 0 {
		t.Fatalf("scratch file must be removed even on dump error, data dir holds %v", left)
	}
}
