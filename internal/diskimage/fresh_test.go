package diskimage_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/diskimagetest"
)

// restoreFresh restores the newest snapshot of repo onto a new image of
// size bytes with fresh IDs and returns the image and the change.
func restoreFresh(t *testing.T, repo *diskimagetest.Repo, dir string, size int64, grow string) ([]byte, diskimage.IDChange, *diskimage.Plan) {
	t.Helper()
	ctx := context.Background()
	snap, _ := repo.Latest()
	target := diskimage.Identity{Serial: "COPY", Model: "Test Disk", Size: size, Sector: 512}
	plan, err := diskimage.PlanRestore(ctx, repo, snap, "", target, grow)
	if err != nil {
		t.Fatal(err)
	}
	change, err := plan.FreshIDs()
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "fresh.img")
	tgt, err := diskimage.CreateImageTarget(p, target)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := diskimage.Restore(ctx, diskimage.RestoreOptions{Repo: repo, Plan: plan, Target: tgt}); err != nil {
		t.Fatal(err)
	}
	_ = tgt.Close()
	out, err := os.ReadFile(p) //nolint:gosec // a temp file of the test
	if err != nil {
		t.Fatal(err)
	}
	return out, change, plan
}

func TestFreshIDsGiveTheCopyANewDiskGUIDAndPartitionGUIDs(t *testing.T) {
	for _, c := range []struct {
		name string
		size int64
		grow string
	}{
		{"same size", 4 << 20, diskimage.GrowNone},
		{"bigger", 8 << 20, diskimage.GrowLast},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRun(t, 4<<20)
			r.backup()
			orig, err := diskimage.ReadLayout(bytes.NewReader(r.disks[0].data), diskimage.Identity{Size: 4 << 20, Sector: 512})
			if err != nil {
				t.Fatal(err)
			}
			plain, _ := r.restoreTo(c.size, "PLAIN", c.grow)
			got, change, plan := restoreFresh(t, r.repo, r.dir, c.size, c.grow)

			l, err := diskimage.ReadLayout(bytes.NewReader(got), diskimage.Identity{Size: c.size, Sector: 512})
			if err != nil {
				t.Fatal(err)
			}
			if change.OldDisk != orig.Identity.GUID || change.NewDisk == change.OldDisk || l.Identity.GUID != change.NewDisk {
				t.Fatalf("disk %s, change %+v, original %s", l.Identity.GUID, change, orig.Identity.GUID)
			}
			if len(l.Partitions) != len(orig.Partitions) {
				t.Fatalf("partitions %+v", l.Partitions)
			}
			for i, p := range l.Partitions {
				old := orig.Partitions[i].GUID
				if p.GUID == old || change.Partitions[old] != p.GUID || plan.Partitions[i].GUID != p.GUID {
					t.Fatalf("partition %d: %s, was %s, change %+v, plan %s", p.Index, p.GUID, old, change.Partitions, plan.Partitions[i].GUID)
				}
			}
			last := got[len(got)-512:]
			if !bytes.Equal(last[56:72], got[512+56:512+72]) {
				t.Fatal("the backup header names another disk than the primary one")
			}
			head, tail := 34*512, 33*512
			if !bytes.Equal(got[head:len(got)-tail], plain[head:len(plain)-tail]) {
				t.Fatal("fresh IDs changed more than the partition table")
			}
		})
	}
}

func TestFreshIDsGiveAnMBRCopyANewSignature(t *testing.T) {
	dir := t.TempDir()
	d := newTestDisk(t, dir, "MBR", 4<<20)
	clear(d.data[:34*512])
	clear(d.data[len(d.data)-33*512:])
	binary.LittleEndian.PutUint32(d.data[440:], 0x1234ABCD)
	e := d.data[446:]
	e[4] = 0x07
	binary.LittleEndian.PutUint32(e[8:], 2048)
	binary.LittleEndian.PutUint32(e[12:], uint32(len(d.data)/512-2048-34)) //nolint:gosec // G115: a 4 MiB disk
	d.data[510], d.data[511] = 0x55, 0xAA
	d.save(t)
	r := newRun(t)
	r.opts.Source = diskimage.ImageSource{Images: []diskimage.ImageFile{d.image()}}
	r.opts.Disks = []diskimage.Identity{d.id}
	r.backup()

	got, change, _ := restoreFresh(t, r.repo, dir, 4<<20, diskimage.GrowNone)
	if change.OldDisk != "1234ABCD" || change.NewDisk == change.OldDisk || len(change.Partitions) != 0 {
		t.Fatalf("change %+v", change)
	}
	l, err := diskimage.ReadLayout(bytes.NewReader(got), diskimage.Identity{Size: 4 << 20, Sector: 512})
	if err != nil {
		t.Fatal(err)
	}
	if l.Scheme != diskimage.SchemeMBR || l.Identity.GUID != change.NewDisk || l.Partitions[0].Start != 2048*512 {
		t.Fatalf("layout %+v, change %+v", l, change)
	}
}
