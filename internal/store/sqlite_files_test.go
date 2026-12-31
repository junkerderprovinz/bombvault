package store_test

import (
	"reflect"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestSQLiteFilesFollowTheNewestListing(t *testing.T) {
	r := newRepo(t)
	if err := r.ListedSQLiteFiles("sonarr", []string{"/data/sonarr.db", "/data/logs.db"}, store.SQLiteListing{At: 100, Selection: "all"}); err != nil {
		t.Fatal(err)
	}
	checked := store.SQLiteFile{
		TargetID: "sonarr", Path: "/data/sonarr.db", CheckedAt: 110, Content: "4096@1",
		RunID: "run-2", RunAt: 105, Problem: "page 3 is broken", BadRunID: "run-1", LastGoodRunID: "run-0", LastGoodAt: 50,
	}
	if err := r.SaveSQLiteFile(checked); err != nil {
		t.Fatal(err)
	}
	if err := r.ListedSQLiteFiles("sonarr", []string{"/data/sonarr.db", "/data/new.db"}, store.SQLiteListing{At: 200, Selection: "some"}); err != nil {
		t.Fatal(err)
	}

	got, listing, err := r.SQLiteFiles("sonarr")
	if err != nil {
		t.Fatal(err)
	}
	want := []store.SQLiteFile{{TargetID: "sonarr", Path: "/data/new.db"}, checked}
	if !reflect.DeepEqual(got, want) || listing != (store.SQLiteListing{At: 200, Selection: "some"}) {
		t.Errorf("files = %+v, listed %+v, want %+v", got, listing, want)
	}

	other, listing, err := r.SQLiteFiles("radarr")
	if err != nil || len(other) != 0 || listing != (store.SQLiteListing{}) {
		t.Errorf("another item has %+v, listed %+v (%v), want nothing", other, listing, err)
	}
}

func TestDeletingATargetForgetsItsSQLiteFiles(t *testing.T) {
	r := newRepo(t)
	tg, err := r.UpsertTarget(store.Target{ContainerName: "sonarr"})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.ListedSQLiteFiles(tg.ID, []string{"/data/sonarr.db"}, store.SQLiteListing{At: 100, Selection: "all"}); err != nil {
		t.Fatal(err)
	}
	if err := r.DeleteTarget("sonarr", nil); err != nil {
		t.Fatal(err)
	}
	if got, listing, err := r.SQLiteFiles(tg.ID); err != nil || len(got) != 0 || listing != (store.SQLiteListing{}) {
		t.Errorf("files = %+v, listed %+v (%v), want nothing left", got, listing, err)
	}
}
