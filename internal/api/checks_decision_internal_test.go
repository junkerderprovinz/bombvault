package api

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

// checksOff brings the settings to what a database from before the weekly check
// holds.
func checksOff(s *store.Settings) {
	s.DrillsEnabled, s.DrillsSchedule, s.OffsiteDrillsEnabled = false, "off", true
}

func (f *placementFixture) currentSettings() store.Settings {
	f.t.Helper()
	s, err := f.st.GetSettings()
	if err != nil {
		f.t.Fatal(err)
	}
	return s
}

func (f *placementFixture) plansDrills() bool {
	for _, run := range f.h.scheduler.NextRuns() {
		if run.Job == "drill" {
			return true
		}
	}
	return false
}

func TestTurningTheChecksOnPlansTheLocalOneAlone(t *testing.T) {
	f := newPlacementFixture(t)
	f.settings(func(s *store.Settings) {
		checksOff(s)
		s.ContainersEnabled = true
		s.StartTestEnabled = true
		s.DrillsSubsetPct = 40
	})
	f.h.scheduler.Start()
	t.Cleanup(f.h.scheduler.Stop)
	if res := f.do("POST", "/api/checks/decision", map[string]any{"on": true}); res["ok"] != true {
		t.Fatalf("POST: %v", res)
	}
	s := f.currentSettings()
	want := drillPlan{on: true, schedule: store.ChecksSchedule, percent: 5}
	if got := drillPlanOf(s); got != want {
		t.Errorf("plan = %+v, want %+v", got, want)
	}
	if !s.ChecksDecided {
		t.Error("the decision was not kept")
	}
	if !f.plansDrills() {
		t.Error("the scheduler does not plan the check")
	}
}

func TestLeavingTheChecksOffChangesNoPlan(t *testing.T) {
	f := newPlacementFixture(t)
	f.settings(checksOff)
	before := drillPlanOf(f.currentSettings())
	if res := f.do("POST", "/api/checks/decision", map[string]any{"on": false}); res["ok"] != true {
		t.Fatalf("POST: %v", res)
	}
	s := f.currentSettings()
	if got := drillPlanOf(s); got != before {
		t.Errorf("plan = %+v, want %+v", got, before)
	}
	if !s.ChecksDecided {
		t.Error("the decision was not kept")
	}
}

func TestALateAnswerKeepsAPlanMadeMeanwhile(t *testing.T) {
	f := newPlacementFixture(t)
	f.settings(func(s *store.Settings) {
		s.DrillsEnabled, s.DrillsSchedule, s.DrillsSubsetPct = true, "weekly Mon 02:00", 20
		s.OffsiteDrillsEnabled = true
	})
	before := drillPlanOf(f.currentSettings())
	if res := f.do("POST", "/api/checks/decision", map[string]any{"on": true}); res["ok"] != true {
		t.Fatalf("POST: %v", res)
	}
	if got := drillPlanOf(f.currentSettings()); got != before {
		t.Errorf("plan = %+v, want %+v", got, before)
	}
}

func TestChangingThePlanOfTheChecksByHandDecidesIt(t *testing.T) {
	f := newPlacementFixture(t)
	f.settings(checksOff)
	v := toView(f.currentSettings())
	v.CatchUpMissed = !v.CatchUpMissed
	if res := f.do("PUT", "/api/settings", v); res["ok"] != true {
		t.Fatalf("PUT: %v", res)
	}
	if f.currentSettings().ChecksDecided {
		t.Fatal("saving another setting decided it")
	}
	v.DrillsEnabled, v.DrillsSchedule = true, "weekly Mon 02:00"
	if res := f.do("PUT", "/api/settings", v); res["ok"] != true {
		t.Fatalf("PUT: %v", res)
	}
	if !f.currentSettings().ChecksDecided {
		t.Fatal("changing the plan did not decide it")
	}
	// A page loaded before the decision still sends it as open.
	v.DrillsEnabled = false
	if res := f.do("PUT", "/api/settings", v); res["ok"] != true {
		t.Fatalf("PUT: %v", res)
	}
	if !f.currentSettings().ChecksDecided {
		t.Fatal("a later save opened the decision again")
	}
}

func TestSettingsExportImportCarriesThePlanOfTheChecks(t *testing.T) {
	src, srcStore := newPortableHandler(t, appKeyA)
	seedSource(t, src, srcStore)
	if _, err := srcStore.MutateSettings(func(s *store.Settings) error {
		checksOff(s)
		s.ChecksDecided = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	body, _ := doExport(t, src, "")

	read := func(st *store.Repo) store.Settings {
		t.Helper()
		s, err := st.GetSettings()
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	dst, dstStore := newPortableHandler(t, appKeyB)
	if env := doImport(t, dst, body, "?apply=true"); env["ok"] != true {
		t.Fatalf("apply failed: %v", env)
	}
	if s := read(dstStore); s.DrillsEnabled || !s.OffsiteDrillsEnabled || !s.ChecksDecided {
		t.Fatalf("checks on %v, off-site %v, decided %v, want the file's own values", s.DrillsEnabled, s.OffsiteDrillsEnabled, s.ChecksDecided)
	}

	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatal(err)
	}
	delete(raw["settings"].(map[string]any), "checksDecided")
	older, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	open, openStore := newPortableHandler(t, appKeyB)
	if env := doImport(t, open, older, "?apply=true"); env["ok"] != true {
		t.Fatalf("apply of a file without the decision failed: %v", env)
	}
	if s := read(openStore); s.DrillsEnabled || s.ChecksDecided {
		t.Errorf("checks on %v, decided %v, want them off and the question open", s.DrillsEnabled, s.ChecksDecided)
	}
	if env := doImport(t, dst, older, "?apply=true"); env["ok"] != true {
		t.Fatalf("apply over a decision failed: %v", env)
	}
	if !read(dstStore).ChecksDecided {
		t.Error("a file without the decision opened it again")
	}
}

func TestTheWeeklyCheckMakesNoClaimAboutTheTrialRestore(t *testing.T) {
	f := newPlacementFixture(t)
	f.settings(func(s *store.Settings) {
		s.ContainersEnabled = true
		s.ContainersOffsite = "rest:http://192.168.1.2:8000/containers"
		s.ContainersOffsiteImmutable = true
	})
	if !f.currentSettings().DrillsEnabled {
		t.Fatal("a new database does not check")
	}
	// Proven delete protection leaves the trial restore as the only thing that
	// could colour the chip.
	if err := f.st.RecordTamperTest("containers", true, ""); err != nil {
		t.Fatal(err)
	}
	check := func(when string) {
		t.Helper()
		d := f.domainStatus("containers")
		if !d.OffsiteConfigured || d.OffsiteDrillScheduled || d.DrillState != "" || d.Protection != "green" {
			t.Errorf("%s: off-site %v, scheduled %v, drill %q, protection %q, want no claim and green",
				when, d.OffsiteConfigured, d.OffsiteDrillScheduled, d.DrillState, d.Protection)
		}
	}
	check("never run")
	if err := f.st.AddRestoreDrill(store.RestoreDrill{Domain: "containers", Source: "offsite", At: time.Now().Unix() - 365*86400, OK: true, Kind: "dr"}); err != nil {
		t.Fatal(err)
	}
	check("run by hand a year ago")
}
