package api

import (
	"os"
	"path/filepath"
	"testing"

	"filippo.io/age"
)

func TestAnExportFileIsNotWrittenThroughALinkAtItsName(t *testing.T) {
	id, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	for name, recipients := range map[string][]age.Recipient{"plain": nil, "sealed": {id.Recipient()}} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			outside := filepath.Join(t.TempDir(), "not-yet")
			existing := filepath.Join(t.TempDir(), "existing")
			if err := os.WriteFile(existing, []byte("keep"), 0o600); err != nil {
				t.Fatal(err)
			}
			suffix := ""
			if recipients != nil {
				suffix = ".age"
			}
			if err := os.Symlink(outside, filepath.Join(dir, "a.xml"+suffix)); err != nil {
				t.Skipf("no symlinks here: %v", err)
			}
			if err := os.Symlink(existing, filepath.Join(dir, "b.xml"+suffix)); err != nil {
				t.Fatal(err)
			}
			for _, n := range []string{"a.xml", "b.xml"} {
				if _, err := writeExportFile(filepath.Join(dir, n), []byte("<domain/>"), recipients); err != nil {
					t.Fatalf("%s: %v", n, err)
				}
			}
			if _, err := os.Lstat(outside); err == nil {
				t.Error("the export was written through a link to a place that did not exist")
			}
			if got, _ := os.ReadFile(existing); string(got) != "keep" { //nolint:gosec // G304: a file the test made
				t.Errorf("the file behind the link now holds %q", got)
			}
		})
	}
}
