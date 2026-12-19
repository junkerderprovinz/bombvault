package store

import "testing"

func TestTheLastBackupsOfAnOlderDatabaseBecomeVersions(t *testing.T) {
	db, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	all := migrations
	var before []migration
	for _, m := range all {
		if m.version <= androidMigrationBase+1 {
			before = append(before, m)
		}
	}
	migrations = before
	err = Migrate(db)
	migrations = all
	if err != nil {
		t.Fatalf("migrate to the old shape: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO android_app_backups (package, part, repo, snapshot_id, at, bytes) VALUES ('a.b', 'apk', '', 's1', 100, 10), ('a.b', 'data', 'r1', 's2', 200, 20)`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	got, err := New(db).AndroidAppVersions("a.b")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].SnapshotID != "s2" || got[0].Repo != "r1" || got[1].SnapshotID != "s1" || got[1].Protected {
		t.Fatalf("old rows must be versions, newest first: %+v", got)
	}
}
