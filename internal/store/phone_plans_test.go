package store_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

func phonePlanStore(t *testing.T) *store.Repo {
	t.Helper()
	db := store.OpenMem(t)
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	return store.New(db)
}

func keepPhonePlan(t *testing.T, r *store.Repo, id string) {
	t.Helper()
	if err := r.MutatePhonePlan(id, func(p *store.PhonePlan) error {
		p.Report = `{"state":"a"}`
		p.ReportedAt = 100
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestAPhonePlanIsKeptPerPhone(t *testing.T) {
	r := phonePlanStore(t)
	if _, found, err := r.PhonePlan("pixel"); err != nil || found {
		t.Fatalf("before the first report: found %v, %v", found, err)
	}
	keepPhonePlan(t, r, "pixel")
	if err := r.MutatePhonePlan("pixel", func(p *store.PhonePlan) error {
		p.Wanted = `{"id":"w"}`
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	got, found, err := r.PhonePlan("pixel")
	if err != nil || !found {
		t.Fatalf("found %v, %v", found, err)
	}
	want := store.PhonePlan{MemberID: "pixel", Report: `{"state":"a"}`, ReportedAt: 100, Wanted: `{"id":"w"}`}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if _, found, err := r.PhonePlan("other"); err != nil || found {
		t.Fatalf("another phone: found %v, %v", found, err)
	}
}

func TestAFailedChangeOfAPhonePlanLeavesItAsItWas(t *testing.T) {
	r := phonePlanStore(t)
	keepPhonePlan(t, r, "pixel")
	no := errors.New("no")
	if err := r.MutatePhonePlan("pixel", func(p *store.PhonePlan) error {
		p.Report = "gone"
		return no
	}); !errors.Is(err, no) {
		t.Fatalf("err = %v", err)
	}
	if got, _, err := r.PhonePlan("pixel"); err != nil || got.Report != `{"state":"a"}` {
		t.Fatalf("report = %q, %v", got.Report, err)
	}
}

func TestAPhonePlanGoesWithItsPhone(t *testing.T) {
	r := phonePlanStore(t)
	phones := []string{"pixel", "tablet", "fairphone"}
	for _, id := range phones {
		keepPhonePlan(t, r, id)
	}
	left := func() (out []string) {
		for _, id := range phones {
			_, found, err := r.PhonePlan(id)
			if err != nil {
				t.Fatal(err)
			}
			if found {
				out = append(out, id)
			}
		}
		return out
	}
	if err := r.DropPhonePlan("pixel"); err != nil {
		t.Fatal(err)
	}
	if err := r.DropMemberFleetPeers("tablet"); err != nil {
		t.Fatal(err)
	}
	if got := left(); !slices.Equal(got, []string{"fairphone"}) {
		t.Fatalf("left = %v", got)
	}
	if err := r.DropMemberFleetPeers(""); err != nil {
		t.Fatal(err)
	}
	if got := left(); len(got) != 0 {
		t.Fatalf("after leaving the group: %v", got)
	}
}
