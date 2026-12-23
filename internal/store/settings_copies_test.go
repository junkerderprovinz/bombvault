package store_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestSettingsCopiesAreOnFromTheStart(t *testing.T) {
	r := newMCPRepo(t)
	s, err := r.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if want := (store.CopyPlan{On: true, EveryDays: 1, At: "03:00", Keep: 7}); s.Copies != want {
		t.Fatalf("a fresh install plans %+v, want %+v", s.Copies, want)
	}

	own := store.CopyPlan{EveryDays: 14, At: "22:15", Keep: 30, Folder: "user/backups"}
	if _, err := r.MutateSettings(func(s *store.Settings) error {
		s.Copies = own
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if s, err = r.GetSettings(); err != nil || s.Copies != own {
		t.Fatalf("stored %+v (%v), want %+v", s.Copies, err, own)
	}
}

func TestSettingsCopiesAreListedNewestFirst(t *testing.T) {
	r := newMCPRepo(t)
	for _, c := range []store.SettingsCopy{{Name: "b", Print: "2"}, {Name: "c", Print: "3"}, {Name: "a", Print: "1"}} {
		if err := r.AddSettingsCopy(c); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.ForgetSettingsCopy("b"); err != nil {
		t.Fatal(err)
	}
	got, err := r.SettingsCopies()
	if want := []store.SettingsCopy{{Name: "c", Print: "3"}, {Name: "a", Print: "1"}}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("copies = %v (%v), want %v", got, err, want)
	}
}

func TestTheListOfSettingsCopiesStaysShort(t *testing.T) {
	r := newMCPRepo(t)
	for i := range 1100 {
		if err := r.AddSettingsCopy(store.SettingsCopy{Name: fmt.Sprintf("%05d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := r.SettingsCopies()
	if err != nil || len(got) != 1001 || got[0].Name != "01099" {
		t.Fatalf("%d copies are listed (%v)", len(got), err)
	}
}
