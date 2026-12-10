package diskimage_test

import (
	"context"
	"maps"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// recordsSource hands out the disks of an image source with records in
// their layout, as the Linux source does.
type recordsSource struct {
	diskimage.Source
	files map[string][]byte
}

func (s recordsSource) Open(ctx context.Context, ids []diskimage.Identity) ([]diskimage.Disk, error) {
	ds, err := s.Source.Open(ctx, ids)
	for i, d := range ds {
		ds[i] = recordsDisk{Disk: d, files: s.files}
	}
	return ds, err
}

type recordsDisk struct {
	diskimage.Disk
	files map[string][]byte
}

func (d recordsDisk) Layout() diskimage.Layout {
	l := d.Disk.Layout()
	l.Files = d.files
	return l
}

func TestRecordsOfTheLayoutGoIntoTheImageAndComeBack(t *testing.T) {
	r := newRun(t, 4<<20)
	files := map[string][]byte{"sfdisk/sda.dump": []byte("label: gpt\n"), "lvm/vg.vg": []byte("vg {\n}\n")}
	r.opts.Source = recordsSource{Source: r.opts.Source, files: files}
	r.backup()
	r.backup()
	id, snap := r.repo.latest()
	if _, ok := snap.files["SNA/layout/files/lvm/vg.vg"]; !ok {
		t.Fatal("the record is not in the snapshot")
	}
	got, err := diskimage.ReadRecords(context.Background(), r.repo, id, "SNA")
	if err != nil {
		t.Fatal(err)
	}
	if !maps.EqualFunc(got, files, func(a, b []byte) bool { return string(a) == string(b) }) {
		t.Fatalf("records = %q", got)
	}
}

func TestRecordsWithAPathOutsideTheirFolderAreRefused(t *testing.T) {
	r := newRun(t, 4<<20)
	r.opts.Source = recordsSource{Source: r.opts.Source, files: map[string][]byte{"../seg/000/00000000": []byte("x")}}
	_, err := diskimage.Backup(context.Background(), r.opts)
	if err == nil || !strings.Contains(err.Error(), "record") {
		t.Fatalf("err = %v", err)
	}
}
