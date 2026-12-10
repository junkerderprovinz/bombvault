package store_test

import (
	"reflect"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

func newDiskStore(t *testing.T) *store.Repo {
	t.Helper()
	db := store.OpenMem(t)
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	return store.New(db)
}

func TestDiskSetRoundTrip(t *testing.T) {
	r := newDiskStore(t)
	in := store.DiskSet{
		Name:     "Windows",
		Disks:    []store.DiskRef{{ID: "S6Z1", Serial: "S6Z1", GUID: "A1B2", Model: "Samsung SSD 990 PRO 1TB", Size: 1 << 40}},
		Mode:     store.DiskModeFiles,
		Target:   "path:e0b4",
		Keep:     [5]int{0, 0, 4, 6, 0},
		Schedule: "weekly Sun 13:00",
		NoTPM:    true,
		Enabled:  true,
	}
	created, err := r.CreateDiskSet(in)
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.CreatedAt == 0 {
		t.Fatalf("created %+v", created)
	}
	got, err := r.GetDiskSet(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, created) {
		t.Fatalf("got %+v, want %+v", got, created)
	}

	got.Name, got.Schedule, got.Keep = "System", "off", [5]int{0, 0, 8, 12, 2}
	if err := r.UpdateDiskSet(got); err != nil {
		t.Fatal(err)
	}
	list, err := r.ListDiskSets()
	if err != nil || len(list) != 1 || list[0].Name != "System" || list[0].Keep[4] != 2 {
		t.Fatalf("list %+v, %v", list, err)
	}

	if err := r.DeleteDiskSet(got.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := r.ListDiskSets(); len(list) != 0 {
		t.Fatalf("set still listed after delete: %+v", list)
	}
}

func TestDiskSetNamesAreUnique(t *testing.T) {
	r := newDiskStore(t)
	if _, err := r.CreateDiskSet(store.DiskSet{Name: "Windows"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateDiskSet(store.DiskSet{Name: "Windows"}); err == nil {
		t.Fatal("a second set with the same name was stored")
	}
}

func TestDiskSetDrillsAreKeptPerKind(t *testing.T) {
	r := newDiskStore(t)
	set, err := r.CreateDiskSet(store.DiskSet{Name: "Windows"})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.AddRestoreDrill(store.RestoreDrill{Domain: store.DisksDomain, Source: set.ID, Kind: "image", At: 100, OK: true}); err != nil {
		t.Fatal(err)
	}
	d, ok, err := r.LatestRestoreDrillKind(store.DisksDomain, set.ID, "image")
	if err != nil || !ok || !d.OK || d.At != 100 {
		t.Fatalf("drill %+v %v %v", d, ok, err)
	}
}
