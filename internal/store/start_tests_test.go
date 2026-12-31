package store_test

import (
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestLatestStartTestNamesTheDumpItLoaded(t *testing.T) {
	r := newRepo(t)
	for _, st := range []store.StartTest{
		{TargetID: "pg", Container: "pg", At: 1, OK: true},
		{TargetID: "pg", Container: "pg", At: 2, OK: true, DumpID: "0123abcd"},
		{TargetID: "app", Container: "app", At: 2, OK: true},
	} {
		if err := r.AddStartTest(st); err != nil {
			t.Fatal(err)
		}
	}
	got, err := r.LatestStartTests()
	if err != nil {
		t.Fatal(err)
	}
	if got["pg"].DumpID != "0123abcd" || got["app"].DumpID != "" {
		t.Errorf("dumps = %q and %q, want the one pg loaded and none for app", got["pg"].DumpID, got["app"].DumpID)
	}
}
