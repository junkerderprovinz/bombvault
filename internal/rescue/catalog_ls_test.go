//go:build !windows

package rescue

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/restic"
)

func TestTheRecordsOfAnImageAreListedAtEveryDepth(t *testing.T) {
	dir := t.TempDir()
	args := filepath.Join(dir, "args")
	// The fake restic answers a recursive listing with nested records and
	// a plain one with the folders alone, as restic does.
	script := `#!/bin/sh
echo "$@" > ` + args + `
echo '{"struct_type":"node","path":"/k/records","type":"dir"}'
echo '{"struct_type":"node","path":"/k/records/stack.json","type":"file","size":2}'
echo '{"struct_type":"node","path":"/k/records/sfdisk","type":"dir"}'
case "$*" in *--recursive*)
echo '{"struct_type":"node","path":"/k/records/sfdisk/vdb.dump","type":"file","size":9}'
echo '{"struct_type":"node","path":"/k/records/luks/c7a1.img","type":"file","size":6}'
;; esac
`
	bin := filepath.Join(dir, "restic")
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil { //nolint:gosec // G306: a script the test runs
		t.Fatal(err)
	}
	rr := readRepo{r: restic.Restic{Bin: bin}, repo: Repo{Location: "/srv/repo"}}
	nodes, err := rr.Files(context.Background(), "abcd1234", "/k/records")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, n := range nodes {
		names = append(names, n.Name)
	}
	slices.Sort(names)
	if want := []string{"luks/c7a1.img", "sfdisk/vdb.dump", "stack.json"}; !slices.Equal(names, want) {
		b, _ := os.ReadFile(args) //nolint:gosec // G304: the fake's trace
		t.Fatalf("files %v, want %v (restic %s)", names, want, strings.TrimSpace(string(b)))
	}
}
