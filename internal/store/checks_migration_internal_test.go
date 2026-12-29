package store

import "testing"

type checkSettings struct {
	on       bool
	schedule string
	percent  int
	offsite  bool
	start    bool
	decided  bool
}

func readChecks(t *testing.T, st *Repo) checkSettings {
	t.Helper()
	s, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	return checkSettings{s.DrillsEnabled, s.DrillsSchedule, s.DrillsSubsetPct, s.OffsiteDrillsEnabled, s.StartTestEnabled, s.ChecksDecided}
}

func TestANewDatabaseChecksTheLocalBackupsOnceAWeek(t *testing.T) {
	db := OpenMem(t)
	if err := migrateSteps(db); err != nil {
		t.Fatal(err)
	}
	want := checkSettings{on: true, schedule: ChecksSchedule, percent: 5}
	if got := readChecks(t, New(db)); got != want {
		t.Fatalf("checks = %+v, want %+v", got, want)
	}
}

func TestAnUpgradedDatabaseKeepsTheChecksOff(t *testing.T) {
	db := OpenMem(t)
	bootAs(t, db, checksDecidedMigration-1)
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	want := checkSettings{schedule: "off", percent: 5, offsite: true}
	if got := readChecks(t, New(db)); got != want {
		t.Fatalf("checks = %+v, want %+v", got, want)
	}
}

func TestAnUpgradedDatabaseKeepsThePlanOfItsChecks(t *testing.T) {
	db := OpenMem(t)
	bootAs(t, db, checksDecidedMigration-1)
	if _, err := db.Exec(`UPDATE settings SET drills_enabled = 1, drills_schedule = 'weekly Mon 02:00', drills_subset_pct = 20, start_test_enabled = 1`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	want := checkSettings{on: true, schedule: "weekly Mon 02:00", percent: 20, offsite: true, start: true}
	if got := readChecks(t, New(db)); got != want {
		t.Fatalf("checks = %+v, want %+v", got, want)
	}
}
