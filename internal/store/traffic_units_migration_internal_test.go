package store

import "testing"

func TestRatesStoredInMbitPerSecondAreConvertedToKiB(t *testing.T) {
	db := OpenMem(t)
	migrateThrough(t, db, trafficKiBMigration-1)
	if _, err := db.Exec(`INSERT INTO traffic_settings (id, stream_throttle, stream_mbit, stream_limit_kib, stream_hold_min, idle_cpu_pct, idle_net_mbit, idle_quiet_min)
		VALUES (1, 1, 8, 300, 9, 30, 1, 7)`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	got, err := New(db).TrafficSettings()
	if err != nil {
		t.Fatal(err)
	}
	if got.StreamThresholdKiB != 977 || got.IdleNetKiB != 122 {
		t.Fatalf("8 and 1 Mbit/s became %d and %d KiB/s, want 977 and 122", got.StreamThresholdKiB, got.IdleNetKiB)
	}
	if !got.StreamThrottle || got.StreamLimitKiB != 300 || got.StreamHoldMin != 9 || got.IdleCPUPct != 30 || got.IdleQuietMin != 7 {
		t.Fatalf("another setting changed: %+v", got)
	}
	if _, err := db.Exec(`DELETE FROM schema_migrations WHERE name = 'traffic_settings_kib'`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatalf("a database that has the columns already: %v", err)
	}
}
