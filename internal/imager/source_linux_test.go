package imager

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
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

func TestSourceDescribesTheLayoutOfEachDisk(t *testing.T) {
	src := Source{Socket: serveFixtures(t, os.Getuid())}
	d, ok := any(src).(diskimage.Describer)
	if !ok {
		t.Fatal("the source cannot describe a disk, so the page lists every disk as empty")
	}
	ids, err := src.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	byGUID := map[string]diskimage.Layout{}
	for _, id := range ids {
		l, err := d.Describe(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		byGUID[id.GUID] = l
	}
	root := byGUID["edc36bab-8cba-452b-99e6-1adc3e809084"]
	if len(root.Partitions) != 3 || root.Scheme != "gpt" {
		t.Fatalf("root disk: scheme %q, %d partitions", root.Scheme, len(root.Partitions))
	}
	if root.System[diskimage.SystemRunning] != "true" || root.System[diskimage.SystemOS] != "linux" {
		t.Fatalf("root disk system = %v", root.System)
	}
	p := root.Partitions[slices.IndexFunc(root.Partitions, func(p diskimage.Partition) bool { return p.Index == 1 })]
	if p.FS != "ext4" || p.Mount != "/" || p.Role != diskimage.RoleSystem {
		t.Fatalf("root partition = %+v", p)
	}
	other := byGUID["61833330-406d-429f-98c6-1016df6d7a24"]
	if len(other.Partitions) != 3 || !slices.ContainsFunc(other.Partitions, func(p diskimage.Partition) bool { return p.FS == "lvm" }) {
		t.Fatalf("lvm disk = %+v", other.Partitions)
	}
	if other.System[diskimage.SystemRunning] == "true" {
		t.Fatal("a disk with a mounted loop image is not the running system")
	}
}

func TestAHelperFromAnotherReleaseIsTurnedAway(t *testing.T) {
	sock := serveFixtures(t, os.Getuid())
	ctx := context.Background()
	if err := (Source{Socket: sock, Version: "test"}).Check(ctx); err != nil {
		t.Fatalf("a helper of the same release: %v", err)
	}
	old := Source{Socket: sock, Version: "v10.9.4"}
	if err := old.Check(ctx); !errors.Is(err, ErrOldHelper) {
		t.Fatalf("check = %v, want ErrOldHelper", err)
	}
	if _, err := old.List(ctx); !errors.Is(err, ErrOldHelper) {
		t.Fatalf("list = %v, want ErrOldHelper", err)
	}
}
