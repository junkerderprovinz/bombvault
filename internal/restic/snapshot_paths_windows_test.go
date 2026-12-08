package restic

import (
	"context"
	"os"
	"slices"
	"testing"
)

// restic records the paths of a snapshot as Windows wrote them, and a set
// stores its folder by its virtual path, so the two only meet in one form.
func TestSnapshotPathsReadAsVirtualPaths(t *testing.T) {
	t.Setenv(fakeResticEnv, "snapshots-windows")
	snaps, err := Restic{Bin: os.Args[0]}.Snapshots(context.Background(), "/C/repo", Mode{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/C/Users/x/src", `\\nas\share`}
	if len(snaps) != 1 || !slices.Equal(snaps[0].Paths, want) {
		t.Fatalf("Snapshots = %+v, want paths %q", snaps, want)
	}
}
