package store_test

import (
	"reflect"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestRepairsAreKeptPerSectionAndSource(t *testing.T) {
	r := newRepo(t)
	local := store.Repair{Domain: "files", Source: "local", Stage: "ask-remove", StartedAt: 20, State: store.RepairState{
		Places: []store.RepairPlace{{Loc: "backups/files", Packs: []string{"ab"}}},
	}}
	away := store.Repair{Domain: "files", Source: "offsite", Stage: "read", StartedAt: 10}
	for _, rep := range []store.Repair{local, away} {
		if err := r.SaveRepair(rep); err != nil {
			t.Fatal(err)
		}
	}
	local.Stage = "remove"
	if err := r.SaveRepair(local); err != nil {
		t.Fatal(err)
	}
	got, err := r.Repairs()
	if err != nil || !reflect.DeepEqual(got, []store.Repair{away, local}) {
		t.Errorf("Repairs = %+v, %v", got, err)
	}
	if err := r.DropRepair("files", "offsite"); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := r.Repair("files", "offsite"); err != nil || ok {
		t.Errorf("a dropped repair is still there: %v, %v", ok, err)
	}
	if rep, ok, err := r.Repair("files", "local"); err != nil || !ok || rep.Stage != "remove" {
		t.Errorf("Repair = %+v, %v, %v", rep, ok, err)
	}
}
