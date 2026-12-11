package desktop

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"testing/fstest"
)

func gz(t *testing.T, s string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func exeName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func packedTools(t *testing.T, restic, rclone string) fstest.MapFS {
	t.Helper()
	return fstest.MapFS{
		exeName("restic") + ".gz": {Data: gz(t, restic)},
		exeName("rclone") + ".gz": {Data: gz(t, rclone)},
	}
}

func TestTheToolsAreUnpackedOnceAndReplacedByANewBuild(t *testing.T) {
	packed := packedTools(t, "restic one", "rclone one")
	dir := filepath.Join(t.TempDir(), "bin")
	tools, err := UnpackTools(packed, dir)
	if err != nil {
		t.Fatal(err)
	}
	if tools.Restic != filepath.Join(dir, exeName("restic")) || tools.Rclone != filepath.Join(dir, exeName("rclone")) {
		t.Fatalf("tools = %+v", tools)
	}
	if got, _ := os.ReadFile(tools.Restic); string(got) != "restic one" {
		t.Errorf("restic holds %q", got)
	}

	packed[exeName("restic")+".gz"] = &fstest.MapFile{Data: gz(t, "restic two")}
	if _, err := UnpackTools(packed, dir); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(tools.Restic); string(got) != "restic two" {
		t.Errorf("after a new build restic holds %q", got)
	}
}

// What lies at a program's place is read on every start, so a program
// swapped after the last start is put back, whatever stamp lies beside it.
func TestAProgramSwappedSinceTheLastStartIsPutBack(t *testing.T) {
	packed := packedTools(t, "restic", "rclone")
	dir := filepath.Join(t.TempDir(), "bin")
	tools, err := UnpackTools(packed, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{tools.Restic, tools.Rclone} {
		if err := os.WriteFile(p, []byte("planted"), 0o700); err != nil { //nolint:gosec // G306: a program has to be executable
			t.Fatal(err)
		}
	}

	if _, err := UnpackTools(packed, dir); err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]string{tools.Restic: "restic", tools.Rclone: "rclone"} {
		if got, _ := os.ReadFile(p); string(got) != want { //nolint:gosec // G304: a program the test unpacked
			t.Errorf("%s holds %q, want the bundled %q", p, got, want)
		}
	}
}

// A link at a program's place could lead to a file someone else may change,
// even while it holds the right bytes, so it gives way to a real file.
func TestALinkAtAProgramsPlaceGivesWayToTheProgram(t *testing.T) {
	packed := packedTools(t, "restic", "rclone")
	dir := filepath.Join(t.TempDir(), "bin")
	tools, err := UnpackTools(packed, dir)
	if err != nil {
		t.Fatal(err)
	}
	elsewhere := filepath.Join(t.TempDir(), "restic")
	if err := os.WriteFile(elsewhere, []byte("restic"), 0o700); err != nil { //nolint:gosec // G306: a program has to be executable
		t.Fatal(err)
	}
	if err := os.Remove(tools.Restic); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, tools.Restic); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}

	if _, err := UnpackTools(packed, dir); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(tools.Restic)
	if err != nil {
		t.Fatal(err)
	}
	if !fi.Mode().IsRegular() {
		t.Errorf("restic is %v, want a file of its own", fi.Mode())
	}
}

func TestTheDiskImageHelperIsUnpackedOnLinuxWhenPacked(t *testing.T) {
	packed := packedTools(t, "restic", "rclone")
	packed["bombvault-imager.gz"] = &fstest.MapFile{Data: gz(t, "imager")}
	tools, err := UnpackTools(packed, filepath.Join(t.TempDir(), "bin"))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" {
		if tools.Imager != "" {
			t.Fatalf("imager unpacked off Linux: %+v", tools)
		}
		return
	}
	if got, _ := os.ReadFile(tools.Imager); string(got) != "imager" {
		t.Fatalf("imager holds %q", got)
	}
	delete(packed, "bombvault-imager.gz")
	tools, err = UnpackTools(packed, filepath.Join(t.TempDir(), "bin"))
	if err != nil || tools.Imager != "" {
		t.Fatalf("without a packed helper: %+v, %v", tools, err)
	}
}
