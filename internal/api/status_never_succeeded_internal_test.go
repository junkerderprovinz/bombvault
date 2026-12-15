package api

import (
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestASoleScheduledEntryThatNeverRanReadsOverdueOncePastItsFirstRun(t *testing.T) {
	s, st, db := statusFixture(t, func(*store.Settings) {})
	container(t, st, db, "plex", "", 0)

	got := statusOf(t, s, "containers")
	if got.Status != "overdue" || got.StaleEntry != "plex" || got.LastSuccess != 0 {
		t.Fatalf("status %q, stale %q, last success %d, want overdue for plex with no success", got.Status, got.StaleEntry, got.LastSuccess)
	}
}

func TestAnEntryWhoseRunsAllFailedReadsOverdueAndFailedRunsDoNotResetTheClock(t *testing.T) {
	s, st, db := statusFixture(t, func(*store.Settings) {})
	container(t, st, db, "plex", "failed", time.Hour)
	container(t, st, db, "plex2", "failed", 2*24*time.Hour)

	got := statusOf(t, s, "containers")
	if got.Status != "overdue" {
		t.Fatalf("status %q, stale %q, want overdue when no run ever succeeded", got.Status, got.StaleEntry)
	}
	if got.LastSuccess != 0 {
		t.Fatalf("last success %d, want none", got.LastSuccess)
	}
}

func TestAFilesSectionWithOnlyFailedRunsReadsOverdue(t *testing.T) {
	s, st, db := statusFixture(t, func(set *store.Settings) { set.FilesSchedule = "daily 03:00" })
	fs, err := st.CreateFileSet(store.FileSet{Name: "docs", Path: "docs", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE file_sets SET created_at = ? WHERE id = ?`, time.Now().Add(-5*24*time.Hour).Unix(), fs.ID); err != nil {
		t.Fatal(err)
	}
	id, err := st.StartRun(fs.ID, "backup")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.FinishRun(id, "failed", "", 0, "no space"); err != nil {
		t.Fatal(err)
	}
	if got := statusOf(t, s, "files"); got.Status != "overdue" {
		t.Fatalf("status %q, stale %q, want overdue", got.Status, got.StaleEntry)
	}
}
