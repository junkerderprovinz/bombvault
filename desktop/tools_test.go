package main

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

func TestTheToolsAreUnpackedOnceAndReplacedByANewBuild(t *testing.T) {
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	packed := fstest.MapFS{
		"build/tools/restic" + ext + ".gz": {Data: gz(t, "restic one")},
		"build/tools/rclone" + ext + ".gz": {Data: gz(t, "rclone one")},
	}
	dir := t.TempDir()
	tools, err := unpackTools(packed, dir)
	if err != nil {
		t.Fatal(err)
	}
	if tools.Restic != filepath.Join(dir, "restic"+ext) || tools.Rclone != filepath.Join(dir, "rclone"+ext) {
		t.Fatalf("tools = %+v", tools)
	}
	if got, _ := os.ReadFile(tools.Restic); string(got) != "restic one" {
		t.Errorf("restic holds %q", got)
	}

	packed["build/tools/restic"+ext+".gz"] = &fstest.MapFile{Data: gz(t, "restic two")}
	if _, err := unpackTools(packed, dir); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(tools.Restic); string(got) != "restic two" {
		t.Errorf("after a new build restic holds %q", got)
	}
}
