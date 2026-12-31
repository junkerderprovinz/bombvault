package store

import "testing"

func TestAPhoneFromBeforeTheShareKeepsItsSwitchAndReadsFivePercent(t *testing.T) {
	db := OpenMem(t)
	migrateThrough(t, db, androidChecksMigration+6)
	if _, err := db.Exec(`UPDATE android_settings SET auto_check = 0`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	r := New(db)
	if percent, err := r.AndroidCheckPercent(); err != nil || percent != 5 {
		t.Errorf("reads %d%% (%v), want 5", percent, err)
	}
	if on, err := r.AndroidAutoCheck(); err != nil || on {
		t.Errorf("checks by itself: %v (%v), want it off", on, err)
	}
	if _, err := db.Exec(`DELETE FROM schema_migrations WHERE name = 'android_check_percent'`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatalf("a database that has the column already: %v", err)
	}
}
