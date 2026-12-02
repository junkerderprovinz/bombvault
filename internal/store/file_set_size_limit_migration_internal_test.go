package store

import "testing"

func TestAFolderSetFromBeforeTheSizeLimitBacksUpFilesOfAnySize(t *testing.T) {
	db := OpenMem(t)
	migrateThrough(t, db, fileSetSizeLimitMigration-1)
	if _, err := db.Exec(`INSERT INTO file_sets (id, name, path, created_at) VALUES ('fs-videos', 'Videos', 'user/videos', 1000)`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	fs, err := New(db).GetFileSet("fs-videos")
	if err != nil || fs.MaxFileSize != 0 {
		t.Fatalf("the set reads back with a limit of %d (%v), want none", fs.MaxFileSize, err)
	}
	if _, err := db.Exec(`DELETE FROM schema_migrations WHERE name = 'file_sets_max_file_size'`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatalf("a database that has the column already: %v", err)
	}
}
