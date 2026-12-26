package store

import "testing"

func TestAnInstallFromBeforePasswordKeysGetsThemSwitchedOn(t *testing.T) {
	db := OpenMem(t)
	migrateThrough(t, db, passwordKeysMigration-1)
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	r := New(db)
	if s, err := r.GetSettings(); err != nil || !s.PasswordOpensBackups {
		t.Fatalf("the switch is at %v, %v", s.PasswordOpensBackups, err)
	}
	if err := r.SavePasswordKey(PasswordKey{Repo: "s3:box/files", State: PasswordKeyHeld}); err != nil {
		t.Fatal(err)
	}
	if err := r.SetShortPassword("m1"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM schema_migrations WHERE version = ?`, passwordKeysMigration); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatalf("a database that has the column already: %v", err)
	}
}
