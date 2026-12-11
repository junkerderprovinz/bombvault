package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/diskimagetest"
)

// liveImages is an image source whose disks look the way a running system
// describes them: one disk it starts from, and volumes mounted on some
// partitions, by serial and partition number.
type liveImages struct {
	writableImages
	running string
	mounts  map[string]map[int]string
}

func (s liveImages) Describe(ctx context.Context, id diskimage.Identity) (diskimage.Layout, error) {
	l, err := s.writableImages.Describe(ctx, id)
	if id.Serial == s.running {
		l.System = map[string]string{diskimage.SystemRunning: "true"}
	}
	for i := range l.Partitions {
		l.Partitions[i].Mount = s.mounts[id.Serial][l.Partitions[i].Index]
	}
	return l, err
}

type partitionFixture struct {
	diskFixture
	image string
	disks map[string][]byte
	paths map[string]string
}

// newPartitionFixture images disk P1, an ESP and a partition named Daten
// filled with noise, and attaches two disks of 8 MiB with older content: T1,
// the disk the running system starts from with its ESP, C:, a free
// partition and D:, and T2 with a small partition, a big one and a Linux
// root mounted at /.
func newPartitionFixture(t *testing.T) partitionFixture {
	t.Helper()
	f := partitionFixture{diskFixture: newDiskFixture(t), disks: map[string][]byte{}, paths: map[string]string{}}
	dir := t.TempDir()
	src := make([]byte, 4<<20)
	_, _ = rand.Read(src)
	clear(src[:1<<20])
	diskimagetest.WriteGPT(src, []diskimagetest.Part{
		{First: 2048, Last: 2303, Type: diskimagetest.TypeESP, Name: "EFI"},
		{First: 2304, Last: 8157, Type: diskimagetest.TypeBasicData, Name: "Daten"},
	})
	f.disks["P1"] = src
	for serial, parts := range map[string][]diskimagetest.Part{
		"T1": {
			{First: 2048, Last: 3071, Type: diskimagetest.TypeESP, Name: "EFI"},
			{First: 4096, Last: 6143, Type: diskimagetest.TypeBasicData, Name: "Windows"},
			{First: 6144, Last: 12287, Type: diskimagetest.TypeBasicData, Name: "Free"},
			{First: 12288, Last: 16348, Type: diskimagetest.TypeBasicData, Name: "Games"},
		},
		"T2": {
			{First: 2048, Last: 3071, Type: diskimagetest.TypeBasicData, Name: "Small"},
			{First: 4096, Last: 12287, Type: diskimagetest.TypeBasicData, Name: "Big"},
			{First: 12288, Last: 16348, Type: diskimagetest.TypeBasicData, Name: "Fedora"},
		},
	} {
		img := bytes.Repeat([]byte{0xCD}, 8<<20)
		diskimagetest.WriteGPT(img, parts)
		f.disks[serial] = img
	}
	var images []diskimage.ImageFile
	for _, serial := range []string{"P1", "T1", "T2"} {
		f.paths[serial] = filepath.Join(dir, serial+".img")
		if err := os.WriteFile(f.paths[serial], f.disks[serial], 0o600); err != nil {
			t.Fatal(err)
		}
		images = append(images, diskimage.ImageFile{Path: f.paths[serial], Identity: diskimage.Identity{Serial: serial, Model: "Disk " + serial}})
	}
	f.svc.SetDiskSource(liveImages{
		writableImages: writableImages{diskimage.ImageSource{Images: images}},
		running:        "T1",
		mounts:         map[string]map[int]string{"T1": {2: "C:", 4: "D:"}, "T2": {3: "/"}},
	})
	res := f.do(http.MethodPost, "/api/disks/sets", map[string]any{"name": "data", "disks": []string{"P1"}})
	id := res["set"].(map[string]any)["id"].(string)
	if _, err := f.svc.BackupDiskSet(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	f.image = f.do(http.MethodGet, "/api/disks/images?set="+id, nil)["images"].([]any)[0].(map[string]any)["id"].(string)
	return f
}

func (f partitionFixture) ask(target, onto string) map[string]any {
	return map[string]any{"image": f.image, "source": "P1", "partition": "p2", "target": target, "onto": onto}
}

func TestThePartitionTargetsSayWhichPartitionCanTakeTheChosenOneAndWhyNot(t *testing.T) {
	f := newPartitionFixture(t)
	res := f.do(http.MethodPost, "/api/disks/restore/partition/targets", f.ask("", ""))
	got := map[string]map[string]string{}
	for _, x := range res["targets"].([]any) {
		disk := x.(map[string]any)
		parts := map[string]string{}
		for _, y := range disk["partitions"].([]any) {
			p := y.(map[string]any)
			refusal, _ := p["refusal"].(string)
			parts[p["id"].(string)] = refusal
		}
		got[disk["disk"].(string)] = parts
	}
	want := map[string]map[string]string{
		"P1": {"p1": "partition-too-small", "p2": ""},
		"T1": {"p1": "partition-in-use", "p2": "partition-system", "p3": "partition-in-use", "p4": "partition-in-use"},
		"T2": {"p1": "partition-too-small", "p2": "", "p3": "partition-system"},
	}
	for disk, parts := range want {
		for id, refusal := range parts {
			if r, ok := got[disk][id]; !ok || r != refusal {
				t.Errorf("%s %s = %q (listed %v), want %q", disk, id, r, ok, refusal)
			}
		}
	}
}

func TestAPartitionTheRunningSystemUsesOrThatIsTooSmallIsRefused(t *testing.T) {
	f := newPartitionFixture(t)
	for _, c := range []struct{ target, onto, reason string }{
		{"T1", "p1", "partition-in-use"},
		{"T1", "p2", "partition-system"},
		{"T1", "p3", "partition-in-use"},
		{"T1", "p4", "partition-in-use"},
		{"T2", "p1", "partition-too-small"},
		{"T2", "p3", "partition-system"},
	} {
		if res := f.do(http.MethodPost, "/api/disks/restore/partition/plan", f.ask(c.target, c.onto)); res["reason"] != c.reason {
			t.Errorf("plan onto %s %s = %v, want %s", c.target, c.onto, res, c.reason)
		}
		ask := f.ask(c.target, c.onto)
		ask["typed"] = "Disk " + c.target
		if res := f.do(http.MethodPost, "/api/disks/restore/partition", ask); res["reason"] != c.reason {
			t.Errorf("restore onto %s %s = %v, want %s", c.target, c.onto, res, c.reason)
		}
	}
	if got, _ := os.ReadFile(f.paths["T1"]); !bytes.Equal(got, f.disks["T1"]) {
		t.Error("a refused restore wrote to the running disk")
	}
}

func TestAPartitionGoesOntoAPartitionOfAnotherDiskBehindTheTypedName(t *testing.T) {
	f := newPartitionFixture(t)
	res := f.do(http.MethodPost, "/api/disks/restore/partition/plan", f.ask("T2", "p2"))
	plan, _ := res["plan"].(map[string]any)
	if res["ok"] != true || plan == nil {
		t.Fatalf("plan = %v", res)
	}
	steps := plan["steps"].([]any)
	step := steps[0].(map[string]any)
	if len(steps) != 1 || step["action"] != "grow" || step["start"] != float64(4096*512) || plan["onto"].(map[string]any)["id"] != "p2" {
		t.Errorf("plan = %v, want one step that grows Daten into p2", plan)
	}
	if plan["writeBytes"] != float64(5854*512) {
		t.Errorf("plan writes %v bytes, want the partition's", plan["writeBytes"])
	}

	ask := f.ask("T2", "p2")
	ask["typed"] = "Disk P1"
	if res = f.do(http.MethodPost, "/api/disks/restore/partition", ask); res["reason"] != "typed-name" {
		t.Errorf("restore with the source's name = %v, want typed-name", res)
	}
	ask["typed"] = "Disk T2"
	res = f.do(http.MethodPost, "/api/disks/restore/partition", ask)
	job, _ := res["job"].(map[string]any)
	if res["ok"] != true || job == nil {
		t.Fatalf("restore = %v", res)
	}
	deadline := time.Now().Add(10 * time.Second)
	for job["phase"] == "write" && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		job = f.do(http.MethodGet, "/api/disks/restore/"+job["id"].(string), nil)["job"].(map[string]any)
	}
	unfilled, _ := job["unfilled"].([]any)
	if job["phase"] != "done" || len(unfilled) != 1 || unfilled[0].(map[string]any)["name"] != "Daten" {
		t.Fatalf("job = %v, want it done with Daten's file system at the old size", job)
	}

	got, _ := os.ReadFile(f.paths["T2"])
	old := f.disks["T2"]
	const from, onto, size = 2304 * 512, 4096 * 512, 5854 * 512
	if !bytes.Equal(got[onto:onto+size], f.disks["P1"][from:from+size]) {
		t.Error("the target partition does not hold the partition of the image")
	}
	if !bytes.Equal(got[:onto], old[:onto]) || !bytes.Equal(got[onto+size:], old[onto+size:]) {
		t.Error("the restore wrote outside the target partition")
	}
}
