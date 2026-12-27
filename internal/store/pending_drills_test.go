package store_test

import (
	"reflect"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

func pendingNames(t *testing.T, r *store.Repo) []string {
	t.Helper()
	left, err := r.PendingDrills()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, d := range left {
		out = append(out, d.Domain+"/"+d.Source+"/"+d.Kind)
	}
	return out
}

func TestPendingDrillsKeepTheirOrder(t *testing.T) {
	r := newRepo(t)
	if err := r.QueueDrills([]store.PendingDrill{
		{Domain: "vms", Source: "local", Kind: "subset", Scheduled: true},
		{Domain: "files", Source: "offsite", Kind: "dr", Scheduled: true},
		{Domain: "containers", Source: "offsite", Kind: "dr", Scheduled: true},
	}); err != nil {
		t.Fatal(err)
	}
	want := []string{"vms/local/subset", "files/offsite/dr", "containers/offsite/dr"}
	if got := pendingNames(t, r); !reflect.DeepEqual(got, want) {
		t.Fatalf("pending = %v, want %v", got, want)
	}
	if err := r.DropPendingDrill(store.PendingDrill{Domain: "vms", Source: "local", Kind: "subset"}); err != nil {
		t.Fatal(err)
	}
	if got := pendingNames(t, r); !reflect.DeepEqual(got, want[1:]) {
		t.Fatalf("pending = %v, want %v", got, want[1:])
	}
}

func TestACheckQueuedTwiceWaitsOnce(t *testing.T) {
	r := newRepo(t)
	d := store.PendingDrill{Domain: "files", Source: "offsite", Kind: "dr"}
	for _, scheduled := range []bool{false, true, false} {
		d.Scheduled = scheduled
		if err := r.QueueDrills([]store.PendingDrill{d}); err != nil {
			t.Fatal(err)
		}
	}
	left, err := r.PendingDrills()
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 1 || !left[0].Scheduled {
		t.Fatalf("pending = %+v, want one that still belongs to the schedule", left)
	}
}

func TestPendingDrillsCountTheirStarts(t *testing.T) {
	r := newRepo(t)
	d := store.PendingDrill{Domain: "files", Source: "offsite", Kind: "dr", Scheduled: true}
	if err := r.QueueDrills([]store.PendingDrill{d}); err != nil {
		t.Fatal(err)
	}
	starts := func() int {
		left, err := r.PendingDrills()
		if err != nil || len(left) != 1 {
			t.Fatalf("pending = %+v, %v", left, err)
		}
		return left[0].Starts
	}
	for range 2 {
		if err := r.CountDrillStart(d); err != nil {
			t.Fatal(err)
		}
	}
	if n := starts(); n != 2 {
		t.Fatalf("starts = %d, want 2", n)
	}
	if err := r.ResetDrillStarts(d); err != nil {
		t.Fatal(err)
	}
	if n := starts(); n != 0 {
		t.Fatalf("starts = %d after a reset, want 0", n)
	}
}
