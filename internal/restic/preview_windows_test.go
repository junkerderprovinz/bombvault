package restic

import (
	"context"
	"os"
	"slices"
	"testing"
)

// A restore target is virtual, and restic compares it with the files on disk,
// so a virtual one would make every file of the backup look new.
func TestARestorePreviewComparesWithTheTargetOnDisk(t *testing.T) {
	args := RestorePreviewArgs("/C/repo", PreviewStep{SnapshotID: "abcd1234", Target: "/C/x"}, Mode{})
	if i := slices.Index(args, "--target"); i < 0 || args[i+1] != `C:\x` {
		t.Errorf("preview argv = %q, want --target %s", args, `C:\x`)
	}

	t.Setenv(fakeResticEnv, "preview-deleted")
	var items []PreviewItem
	err := Restic{Bin: os.Args[0]}.preview(context.Background(), "/C/repo", PreviewStep{SnapshotID: "abcd1234", Target: "/C/x"}, Mode{}, func(it PreviewItem) {
		items = append(items, it)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Item != `\old.txt` {
		t.Errorf("deleted items = %+v, want one at %s", items, `\old.txt`)
	}
}
