package rescue_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/rescue"
)

const (
	cloneMiB = 1 << 20
	newDisk  = "virtio-NEW1"
	oldID    = "virtio-OLD1"
)

// cloneComputer is the fake computer with the old 16 MiB disk vdb and an
// empty disk vdc of the given size next to it.
func cloneComputer(t *testing.T, newSize int64) (sysRoot, []byte, *fakeRunner) {
	t.Helper()
	root := computer(t)
	img := oldDisk(t, root)
	root.disk(t, "vdc", "NEW1", "New disk", newSize)
	root.file(t, "dev/vdc", string(make([]byte, newSize)))
	r := &fakeRunner{do: map[string]func([]string){
		"partclone.extfs -D -s ": func(args []string) {
			domain := "# Domain logfile created by partclone\n0x00000000 +\n0x00000000 0x00010000 +\n0x00010000 0x00030000 ?\n0x00040000 0x00002000 +\n"
			if err := os.WriteFile(args[slices.Index(args, "-O")+1], []byte(domain), 0o600); err != nil {
				t.Error(err)
			}
		},
	}}
	return root, img, r
}

// diskFileTarget opens the file of a fake disk as the target of a clone and
// records the name it was asked to confirm.
func diskFileTarget(root sysRoot, typed *string) func(diskimage.BlockDevice, diskimage.Identity, string, int64) (diskimage.Target, error) {
	return func(dev diskimage.BlockDevice, want diskimage.Identity, name string, need int64) (diskimage.Target, error) {
		if err := diskimage.CheckTarget(dev, want, name, diskimage.Usage{}, need); err != nil {
			return nil, err
		}
		*typed = name
		return diskimage.CreateImageTarget(filepath.Join(string(root), "dev", dev.Name), dev.Identity)
	}
}

func waitForJob(t *testing.T, s *rescue.Service, j rescue.JobView, phases ...string) rescue.JobView {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if slices.Contains(phases, j.Phase) {
			return j
		}
		time.Sleep(10 * time.Millisecond)
		j, _ = s.Job(j.ID)
	}
	t.Fatalf("job %+v", j)
	return j
}

func TestAClonePlanNamesTheModelSerialAndSizeOfTheTarget(t *testing.T) {
	root, _, r := cloneComputer(t, 32*cloneMiB)
	s := newService(t, root, r, &fakeCatalog{}, nil, nil)
	r.replies["lsblk"] = oldLsblk
	p, err := s.PlanClone(context.Background(), rescue.CloneAsk{Source: oldID, Target: newDisk})
	if err != nil {
		t.Fatal(err)
	}
	if p.Target.Model != "New disk" || p.Target.Serial != "NEW1" || p.Target.Bytes != 32*cloneMiB {
		t.Errorf("target %+v", p.Target)
	}
	if len(p.Steps) != 2 || p.WriteBytes == 0 || p.Minutes < 1 {
		t.Errorf("plan %+v", p)
	}
}

func TestACloneRefusesTheStickTheSourceItselfAndADiskSomethingHolds(t *testing.T) {
	root, _, r := cloneComputer(t, 32*cloneMiB)
	root.file(t, "proc/self/mountinfo", "22 1 0:21 / /run/live/medium ro - iso9660 /dev/sda1 ro\n30 1 8:17 / /mnt/new rw - ext4 /dev/vdc rw\n")
	s := newService(t, root, r, &fakeCatalog{}, nil, nil)
	r.replies["lsblk"] = oldLsblk
	ctx := context.Background()
	for _, c := range []struct {
		name string
		ask  rescue.CloneAsk
		want error
	}{
		{"the stick as target", rescue.CloneAsk{Source: oldID, Target: "0408"}, rescue.ErrOnStick},
		{"the stick as source", rescue.CloneAsk{Source: "0408", Target: newDisk}, rescue.ErrOnStick},
		{"the source as target", rescue.CloneAsk{Source: oldID, Target: oldID}, diskimage.ErrCloneSameDisk},
		{"a disk that is mounted", rescue.CloneAsk{Source: oldID, Target: newDisk}, diskimage.ErrTargetBusy},
		{"a disk that is not there", rescue.CloneAsk{Source: oldID, Target: "virtio-GONE"}, rescue.ErrNoDisk},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := s.StartClone(ctx, c.ask); !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
		})
	}
}

func TestACloneRefusesATargetThatIsTooSmall(t *testing.T) {
	root, _, r := cloneComputer(t, 8*cloneMiB)
	s := newService(t, root, r, &fakeCatalog{}, nil, nil)
	r.replies["lsblk"] = oldLsblk
	if _, err := s.PlanClone(context.Background(), rescue.CloneAsk{Source: oldID, Target: newDisk}); !errors.Is(err, rescue.ErrTooSmall) {
		t.Fatalf("got %v, want the target refused as too small", err)
	}
}

func TestACloneCopiesEveryPartitionOntoABiggerDisk(t *testing.T) {
	root, img, r := cloneComputer(t, 32*cloneMiB)
	s := newService(t, root, r, &fakeCatalog{}, nil, nil)
	r.replies["lsblk"] = oldLsblk
	var typed string
	s.OpenTarget = diskFileTarget(root, &typed)
	h := s.Handler(http.NotFoundHandler(), nil, "", nil)

	var res struct {
		OK     bool
		Reason string
		Job    rescue.JobView
	}
	post(t, h, "/api/disks/clone", rescue.CloneAsk{Source: oldID, Target: newDisk}, &res)
	if !res.OK || res.Job.Phase != "write" {
		t.Fatalf("start: %+v", res)
	}
	job := waitForJob(t, s, res.Job, "done", "failed")
	if job.Phase != "done" {
		t.Fatalf("the clone ended as %+v", job)
	}
	if typed != "New disk" {
		t.Errorf("the target was opened with the name %q", typed)
	}
	got, err := os.ReadFile(filepath.Join(string(root), "dev", "vdc")) //nolint:gosec // G304: a temp file of the test
	if err != nil {
		t.Fatal(err)
	}
	l, err := diskimage.ReadLayout(bytes.NewReader(got), diskimage.Identity{Size: int64(len(got)), Sector: 512})
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Partitions) != 2 {
		t.Fatalf("the copy has %d partitions", len(l.Partitions))
	}
	for _, p := range l.Partitions {
		if sha256.Sum256(inUse(got, p)) != sha256.Sum256(inUse(img, p)) {
			t.Errorf("partition %d of the copy differs from the old disk", p.Index)
		}
	}
}

// inUse is what of a partition of the old disk the fake partclone reports as
// used: the first two blocks of the ext4 partition, all of the other.
func inUse(disk []byte, p diskimage.Partition) []byte {
	if p.Index == 1 {
		return append(slices.Clone(disk[p.Start:p.Start+0x10000]), disk[p.Start+0x40000:p.Start+0x42000]...)
	}
	return disk[p.Start : p.Start+p.Size]
}

// slowTarget holds the first write of data back until gate closes.
type slowTarget struct {
	diskimage.Target
	reached chan struct{}
	gate    chan struct{}
	once    sync.Once
	writes  int
}

func (s *slowTarget) WriteAt(p []byte, off int64) (int, error) {
	s.writes++
	if s.writes > 2 {
		s.once.Do(func() {
			close(s.reached)
			<-s.gate
		})
	}
	return s.Target.WriteAt(p, off)
}

func TestACloneCanBeCancelledWhileItWrites(t *testing.T) {
	root, _, r := cloneComputer(t, 32*cloneMiB)
	s := newService(t, root, r, &fakeCatalog{}, nil, nil)
	r.replies["lsblk"] = oldLsblk
	var typed string
	slow := &slowTarget{reached: make(chan struct{}), gate: make(chan struct{})}
	open := diskFileTarget(root, &typed)
	s.OpenTarget = func(dev diskimage.BlockDevice, want diskimage.Identity, name string, need int64) (diskimage.Target, error) {
		t, err := open(dev, want, name, need)
		slow.Target = t
		return slow, err
	}
	j, err := s.StartClone(context.Background(), rescue.CloneAsk{Source: oldID, Target: newDisk})
	if err != nil {
		t.Fatal(err)
	}
	<-slow.reached
	if !s.CancelJob(j.ID) {
		t.Fatal("the running clone was not found")
	}
	close(slow.gate)
	if j = waitForJob(t, s, j, "cancelled", "done", "failed"); j.Phase != "cancelled" {
		t.Fatalf("job %+v, want it cancelled", j)
	}
	if strings.Contains(j.Error, "context") {
		t.Errorf("a cancel shows as the error %q", j.Error)
	}
}

func TestACloneOntoABiggerDiskCanGrowThePartitionTheSystemLivesOn(t *testing.T) {
	root, img, r := cloneComputer(t, 64*cloneMiB)
	s := newService(t, root, r, &fakeCatalog{}, nil, nil)
	r.replies["lsblk"] = oldLsblk
	var typed string
	s.OpenTarget = diskFileTarget(root, &typed)
	p, err := s.PlanClone(context.Background(), rescue.CloneAsk{Source: oldID, Target: newDisk, Grow: true})
	if err != nil {
		t.Fatal(err)
	}
	var grows bool
	for _, st := range p.Steps {
		grows = grows || st.Action == "grow"
	}
	if !grows {
		t.Fatalf("no partition grows: %+v", p.Steps)
	}
	j, err := s.StartClone(context.Background(), rescue.CloneAsk{Source: oldID, Target: newDisk, Grow: true})
	if err != nil {
		t.Fatal(err)
	}
	if j = waitForJob(t, s, j, "done", "failed"); j.Phase != "done" {
		t.Fatalf("job %+v", j)
	}
	got, err := os.ReadFile(filepath.Join(string(root), "dev", "vdc")) //nolint:gosec // G304: a temp file of the test
	if err != nil {
		t.Fatal(err)
	}
	l, err := diskimage.ReadLayout(bytes.NewReader(got), diskimage.Identity{Size: int64(len(got)), Sector: 512})
	if err != nil {
		t.Fatal(err)
	}
	old := map[int]diskimage.Partition{}
	oldLayout, err := diskimage.ReadLayout(bytes.NewReader(img), diskimage.Identity{Size: int64(len(img)), Sector: 512})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range oldLayout.Partitions {
		old[p.Index] = p
	}
	for _, p := range l.Partitions {
		o := old[p.Index]
		moved := p
		moved.Size = o.Size
		if sha256.Sum256(inUse(got, moved)) != sha256.Sum256(inUse(img, o)) {
			t.Errorf("the data of partition %d differs from the old disk", p.Index)
		}
	}
	if !r.ranLike("partx --update /dev/vdc") {
		t.Errorf("the kernel was not told of the new table:\n%s", strings.Join(r.ran, "\n"))
	}
}
