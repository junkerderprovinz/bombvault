package imager

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
)

func TestASetCarriesEachZFSVolumeAfterItsDisks(t *testing.T) {
	p := filepath.Join(t.TempDir(), "vol")
	if err := os.WriteFile(p, make([]byte, 8192), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(p) //nolint:gosec // G304: a temp file of the test
	if err != nil {
		t.Fatal(err)
	}
	st := linuxdisk.Stack{Pools: []linuxdisk.Pool{{Name: "tank", Datasets: []linuxdisk.Dataset{
		{Name: "tank", Type: "filesystem"},
		{Name: "tank/vol", Type: "volume", VolSize: 8192},
	}}}}
	set := &Set{opened: Opened{Stack: st, Plan: linuxdisk.Plan{Mode: linuxdisk.ModeFiles, Volumes: []string{"tank/vol"}}}, files: map[string]*os.File{"zvol:tank/vol": f}}
	if err := set.build(nil); err != nil {
		t.Fatal(err)
	}
	if len(set.Disks()) != 1 || !slices.Equal(set.Names(), []string{"tank/vol"}) {
		t.Fatalf("disks %d, names %v", len(set.Disks()), set.Names())
	}
	if id := set.Disks()[0].Layout().Identity; id.Size != 8192 || id.Serial != "zvol-tank-vol" {
		t.Fatalf("identity %+v", id)
	}
	if set.open != 1 {
		t.Fatalf("the set waits for %d closes", set.open)
	}
}
