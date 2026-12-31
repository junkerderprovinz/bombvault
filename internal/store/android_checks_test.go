package store_test

import (
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestEachPlaceKeepsItsLastCheck(t *testing.T) {
	r := androidRepo(t)
	if last, err := r.LastAndroidCheck("card"); err != nil || last != nil {
		t.Fatalf("a place without a check has %v, %v", last, err)
	}
	card := store.AndroidCheck{Repo: "card", At: 200, Damaged: true, Automatic: true}
	for _, c := range []store.AndroidCheck{{Repo: "card", At: 100}, {At: 150}, card} {
		if err := r.SaveAndroidCheck(c); err != nil {
			t.Fatal(err)
		}
	}
	if last, err := r.LastAndroidCheck("card"); err != nil || *last != card {
		t.Errorf("the card has %v, %v", last, err)
	}
	if last, err := r.LastAndroidCheck(""); err != nil || last.At != 150 || last.Damaged {
		t.Errorf("the usual place has %v, %v", last, err)
	}
}

func TestAPhoneChecksByItselfUntilThatIsTurnedOff(t *testing.T) {
	r := androidRepo(t)
	if on, err := r.AndroidAutoCheck(); err != nil || !on {
		t.Fatalf("a new phone: %v, %v", on, err)
	}
	if err := r.SetAndroidAutoCheck(false); err != nil {
		t.Fatal(err)
	}
	if on, err := r.AndroidAutoCheck(); err != nil || on {
		t.Fatalf("turned off: %v, %v", on, err)
	}
}

func TestAPhoneReadsFivePercentUntilAnotherShareIsSet(t *testing.T) {
	r := androidRepo(t)
	if percent, err := r.AndroidCheckPercent(); err != nil || percent != 5 {
		t.Fatalf("a new phone reads %d%% (%v)", percent, err)
	}
	if err := r.SetAndroidAutoCheck(false); err != nil {
		t.Fatal(err)
	}
	if err := r.SetAndroidCheckPercent(40); err != nil {
		t.Fatal(err)
	}
	if percent, err := r.AndroidCheckPercent(); err != nil || percent != 40 {
		t.Errorf("reads %d%% (%v), want 40", percent, err)
	}
	if on, err := r.AndroidAutoCheck(); err != nil || on {
		t.Errorf("the share turned the checks to %v (%v)", on, err)
	}
}
