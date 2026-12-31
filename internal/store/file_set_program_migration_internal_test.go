package store

import "testing"

func TestAFolderSetFromBeforeTheProgramsBelongsToNone(t *testing.T) {
	db := OpenMem(t)
	migrateThrough(t, db, androidChecksMigration+1)
	if _, err := db.Exec(`INSERT INTO file_sets (id, name, path, created_at) VALUES ('fs-videos', 'Videos', 'user/videos', 1000)`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	fs, err := New(db).GetFileSet("fs-videos")
	if err != nil || fs.Program != (SetProgram{}) {
		t.Fatalf("the set reads back with %+v (%v), want no program", fs.Program, err)
	}
	if _, err := db.Exec(`DELETE FROM schema_migrations WHERE name = 'file_sets_program'`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatalf("a database that has the column already: %v", err)
	}
}

func TestAFolderSetKeepsItsProgram(t *testing.T) {
	db := OpenMem(t)
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	r := New(db)
	want := SetProgram{ID: "snap:vlc", Name: "VLC Snap", Path: "home/a/snap/vlc"}
	set, err := r.CreateFileSet(FileSet{Name: "VLC", Path: want.Path, Program: want})
	if err != nil {
		t.Fatal(err)
	}
	set.Name = "Player"
	if err := r.UpdateFileSet(set); err != nil {
		t.Fatal(err)
	}
	if got, err := r.GetFileSet(set.ID); err != nil || got.Program != want {
		t.Errorf("a renamed set belongs to %+v (%v)", got.Program, err)
	}

	other := OpenMem(t)
	if err := Migrate(other); err != nil {
		t.Fatal(err)
	}
	tx, err := other.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := restoreFileSet(tx, set); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if got, err := New(other).ListFileSets(); err != nil || len(got) != 1 || got[0].Program != want {
		t.Errorf("another installation reads it as %+v (%v)", got, err)
	}
}
