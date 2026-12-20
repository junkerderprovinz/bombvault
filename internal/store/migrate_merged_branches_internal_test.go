package store

import (
	"maps"
	"testing"
)

// The phone's tables start at androidMigrationBase, above the numbers the
// servers count up from, so either kind of database can reach this build
// without the other's migrations.
func TestDatabasesOfEitherBranchAndOfTheLastReleaseReachTheSameSchema(t *testing.T) {
	for _, tc := range []struct {
		from  string
		knows func(version int) bool
	}{
		{"v10.9.4", func(v int) bool { return v <= restoreBatchesMigration }},
		{"the phone app", func(v int) bool { return v != relayServeURLMigration }},
		{"the served relay", func(v int) bool { return v <= relayServeURLMigration }},
	} {
		t.Run(tc.from, func(t *testing.T) {
			db := OpenMem(t)
			all := migrations
			var known []migration
			for _, m := range all {
				if tc.knows(m.version) {
					known = append(known, m)
				}
			}
			migrations = known
			err := Migrate(db)
			migrations = all
			if err != nil {
				t.Fatalf("build the database of %s: %v", tc.from, err)
			}
			if _, err := db.Exec(`UPDATE group_state SET instance_id = 'bv-1', relay_mode = 'own', relay_url = 'https://relay.example' WHERE id = 1`); err != nil {
				t.Fatal(err)
			}

			if err := Migrate(db); err != nil {
				t.Fatalf("open it with this build: %v", err)
			}

			fresh := OpenMem(t)
			if err := Migrate(fresh); err != nil {
				t.Fatal(err)
			}
			if got, want := appliedVersions(t, db), appliedVersions(t, fresh); !maps.Equal(got, want) {
				t.Errorf("migrations = %v, want %v", got, want)
			}
			if got, want := schemaFingerprint(t, db), schemaFingerprint(t, fresh); got != want {
				t.Errorf("schema = %v, want %v", got, want)
			}
			r := New(db)
			if err := r.SetGroupServeURL("https://home.example"); err != nil {
				t.Fatal(err)
			}
			g, err := r.GetGroupState()
			if err != nil {
				t.Fatal(err)
			}
			if g.InstanceID != "bv-1" || g.RelayURL != "https://relay.example" || g.RelayServeURL != "https://home.example" {
				t.Errorf("group = %+v, want what it had before", g)
			}
			if _, err := r.AndroidAppVersions("a.b"); err != nil {
				t.Errorf("read the phone's backups: %v", err)
			}
		})
	}
}
