package store_test

import (
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestRunCarriesTheCodeOfItsFailure(t *testing.T) {
	db := store.OpenMem(t)
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	r := store.New(db)
	tg, err := r.UpsertTarget(store.Target{ContainerName: "sonarr", AppdataPaths: []string{"/data"}})
	if err != nil {
		t.Fatal(err)
	}

	failed, _ := r.StartRun(tg.ID, "backup")
	if err := r.FinishRun(failed, "failed", "", 0, "restic backup failed: no space left on device"); err != nil {
		t.Fatal(err)
	}
	unknown, _ := r.StartRun(tg.ID, "backup")
	if err := r.FinishRun(unknown, "failed", "", 0, "something nobody has seen"); err != nil {
		t.Fatal(err)
	}
	noted, _ := r.StartRun(tg.ID, "backup")
	if err := r.FinishRun(noted, "success", "abc", 1, "some files could not be read: permission denied"); err != nil {
		t.Fatal(err)
	}

	want := map[string]string{failed: "disk-full", unknown: "", noted: ""}
	runs, err := r.ListRuns(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 3 {
		t.Fatalf("got %d runs, want 3", len(runs))
	}
	for _, run := range runs {
		if run.ErrorCode != want[run.ID] {
			t.Errorf("run %s (%s) has code %q, want %q", run.ID, run.Status, run.ErrorCode, want[run.ID])
		}
	}

}
