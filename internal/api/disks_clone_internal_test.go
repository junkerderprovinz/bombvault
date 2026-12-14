package api

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// runningImages marks one of its disks as the one the system runs from.
type runningImages struct {
	writableImages
	boot string
}

func (s runningImages) Describe(ctx context.Context, id diskimage.Identity) (diskimage.Layout, error) {
	l, err := s.ImageSource.Describe(ctx, id)
	if id.Serial == s.boot {
		l.System = map[string]string{diskimage.SystemRunning: "true"}
	}
	return l, err
}

// gatedImages holds the first read of a disk back until the test lets go.
type gatedImages struct {
	writableImages
	reading chan struct{}
	gate    chan struct{}
	once    *sync.Once
}

func (s gatedImages) Open(ctx context.Context, ids []diskimage.Identity) ([]diskimage.Disk, error) {
	disks, err := s.writableImages.Open(ctx, ids)
	for i := range disks {
		disks[i] = gatedDisk{Disk: disks[i], s: s}
	}
	return disks, err
}

type gatedDisk struct {
	diskimage.Disk
	s gatedImages
}

func (d gatedDisk) ReadAt(p []byte, off int64) (int, error) {
	d.s.once.Do(func() {
		close(d.s.reading)
		<-d.s.gate
	})
	return d.Disk.ReadAt(p, off)
}

func (f diskFixture) cloneJob(job map[string]any, until ...string) map[string]any {
	f.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		for _, p := range until {
			if job["phase"] == p {
				return job
			}
		}
		time.Sleep(20 * time.Millisecond)
		job = f.do(http.MethodGet, "/api/disks/clone/"+job["id"].(string), nil)["job"].(map[string]any)
	}
	f.t.Fatalf("clone job = %v", job)
	return nil
}

func TestACloneIsPlannedWithTheSourceAndTheTargetShown(t *testing.T) {
	f := newDiskFixture(t)
	res := f.do(http.MethodPost, "/api/disks/clone/plan", map[string]any{"source": "SRC1", "target": "DST1"})
	plan, _ := res["plan"].(map[string]any)
	if res["ok"] != true || plan == nil {
		t.Fatalf("plan = %v", res)
	}
	target, _ := plan["target"].(map[string]any)
	if target["model"] != "Disk B" || target["serial"] != "DST1" || target["bytes"] != float64(2<<20) {
		t.Errorf("target = %v, want its model, serial and size", target)
	}
	if plan["writeBytes"] != float64(1<<20) {
		t.Errorf("plan = %v, want the used bytes", plan)
	}
}

func TestACloneCopiesTheSourceOntoTheTargetAndReportsDone(t *testing.T) {
	f := newDiskFixture(t)
	res := f.do(http.MethodPost, "/api/disks/clone", map[string]any{"source": "SRC1", "target": "DST1"})
	job, _ := res["job"].(map[string]any)
	if res["ok"] != true || job == nil {
		t.Fatalf("clone = %v", res)
	}
	if job = f.cloneJob(job, "done", "failed"); job["phase"] != "done" {
		t.Fatalf("job = %v", job)
	}
	src, _ := os.ReadFile(f.src) //nolint:gosec // G304: the test's own image
	dst, _ := os.ReadFile(f.dst) //nolint:gosec // G304: the test's own image
	if !bytes.Equal(src, dst[:len(src)]) {
		t.Fatal("the target does not hold the source")
	}
}

func TestACloneRefusesTheSourceAsItsOwnTarget(t *testing.T) {
	f := newDiskFixture(t)
	res := f.do(http.MethodPost, "/api/disks/clone", map[string]any{"source": "SRC1", "target": "SRC1"})
	if res["ok"] == true || res["reason"] != "clone-same" {
		t.Fatalf("clone = %v, want clone-same", res)
	}
}

func TestACloneRefusesTheDiskTheSystemRunsFrom(t *testing.T) {
	f := newDiskFixture(t)
	f.svc.SetDiskSource(runningImages{writableImages: f.svc.disks.source.(writableImages), boot: "DST1"})
	res := f.do(http.MethodPost, "/api/disks/clone", map[string]any{"source": "SRC1", "target": "DST1"})
	if res["ok"] == true || res["reason"] != "target-system" {
		t.Fatalf("clone = %v, want target-system", res)
	}
	if b, _ := os.ReadFile(f.dst); !bytes.Equal(b, make([]byte, len(b))) { //nolint:gosec // G304: the test's own image
		t.Fatal("the refused target was written")
	}
}

func TestACloneRefusesATargetThatIsTooSmall(t *testing.T) {
	f := newDiskFixture(t)
	res := f.do(http.MethodPost, "/api/disks/clone", map[string]any{"source": "SRC1", "target": "SMALL1"})
	if res["ok"] == true || res["reason"] != "target-too-small" {
		t.Fatalf("clone = %v, want target-too-small", res)
	}
}

func TestACloneCanBeCancelledWhileItCopies(t *testing.T) {
	f := newDiskFixture(t)
	g := gatedImages{writableImages: f.svc.disks.source.(writableImages), reading: make(chan struct{}), gate: make(chan struct{}), once: new(sync.Once)}
	f.svc.SetDiskSource(g)
	res := f.do(http.MethodPost, "/api/disks/clone", map[string]any{"source": "SRC1", "target": "DST1"})
	job, _ := res["job"].(map[string]any)
	if job == nil {
		t.Fatalf("clone = %v", res)
	}
	<-g.reading
	if res = f.do(http.MethodPost, "/api/disks/clone/"+job["id"].(string)+"/cancel", nil); res["ok"] != true {
		t.Fatalf("cancel = %v", res)
	}
	close(g.gate)
	if job = f.cloneJob(job, "cancelled", "done", "failed"); job["phase"] != "cancelled" {
		t.Fatalf("job = %v, want it cancelled", job)
	}
}
