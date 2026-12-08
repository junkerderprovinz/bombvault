package api

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestBackupSummaryFromNeedsTheDuration(t *testing.T) {
	secs := func(v float64) *float64 { return &v }

	t.Run("a line without the duration stays unmeasured", func(t *testing.T) {
		got := backupSummaryFrom(restic.Summary{
			SnapshotID:          "abc",
			BytesAdded:          1024,
			TotalBytesProcessed: 40 << 30,
			TotalFilesProcessed: 900,
		})
		if got.Measured {
			t.Fatal("a summary line without total_duration read as measured")
		}
		if got.SourceBytes != 0 || got.SourceFiles != 0 || got.ResticMS != 0 {
			t.Fatalf("an unmeasured line carried figures: %+v", got)
		}
		if got.SnapshotID != "abc" || got.Bytes != 1024 {
			t.Fatalf("the snapshot and the new data were dropped: %+v", got)
		}
	})

	// The backfill has only a snapshot's backup_start and backup_end, which span
	// the whole restic run. total_duration leaves most of a second out, so a
	// series mixing the two would jump at the upgrade.
	t.Run("a live run and a backfilled one measure the same span", func(t *testing.T) {
		start := time.Date(2026, 9, 24, 18, 38, 2, 995_000_000, time.UTC)
		live := backupSummaryFrom(restic.Summary{
			SnapshotID: "31047c9a", TotalDuration: secs(0.067), Elapsed: 774 * time.Millisecond,
		})
		if !live.Measured {
			t.Fatal("a line with total_duration did not read as measured")
		}
		snap := restic.SnapshotMeta{ID: "31047c9a", Summary: &restic.SnapshotMetaSummary{
			BackupStart: start, BackupEnd: start.Add(774 * time.Millisecond),
		}}
		matched, _ := matchSnapshotSummaries([]store.UnmeasuredRun{{ID: "r1", SnapshotID: "31047c9a"}}, []restic.SnapshotMeta{snap})
		backfilled := matched["r1"].ResticMS
		if live.ResticMS != 774 || live.ResticMS != backfilled {
			t.Fatalf("live restic_ms = %d, backfilled %d, want both 774", live.ResticMS, backfilled)
		}
	})

	t.Run("a measured source of nothing is a measurement", func(t *testing.T) {
		got := backupSummaryFrom(restic.Summary{SnapshotID: "abc", TotalDuration: secs(0.4)})
		if !got.Measured || got.SourceBytes != 0 {
			t.Fatalf("an emptied source did not record a measured zero: %+v", got)
		}
	})
}

func TestAdapterAsksForTheParentOnlyWhenEveryFileIsNew(t *testing.T) {
	secs := func(v float64) *float64 { return &v }
	measured := func(filesNew int, totalFiles uint64) restic.Summary {
		return restic.Summary{
			SnapshotID:          "deadbeef12345678",
			FilesNew:            filesNew,
			TotalFilesProcessed: totalFiles,
			TotalDuration:       secs(1),
		}
	}

	t.Run("a normal backup is never asked about", func(t *testing.T) {
		eng := &parentProbeEngine{summary: measured(3, 900)}
		sum := backupOnce(t, eng)
		if eng.parentCalls != 0 {
			t.Fatalf("the parent was read %d times for a backup that changed three files", eng.parentCalls)
		}
		if sum.HasParent != nil {
			t.Fatalf("HasParent = %v, want unknown", *sum.HasParent)
		}
	})

	t.Run("every file new and a parent found", func(t *testing.T) {
		eng := &parentProbeEngine{summary: measured(900, 900), parent: "c0ffee"}
		sum := backupOnce(t, eng)
		if eng.parentCalls != 1 {
			t.Fatalf("the parent was read %d times, want once", eng.parentCalls)
		}
		if sum.HasParent == nil || !*sum.HasParent {
			t.Fatal("restic rewrote every file under a parent and the run does not say so")
		}
	})

	t.Run("every file new and no parent", func(t *testing.T) {
		eng := &parentProbeEngine{summary: measured(900, 900)}
		sum := backupOnce(t, eng)
		if sum.HasParent == nil || *sum.HasParent {
			t.Fatal("a first backup into an empty repository was not recorded as parentless")
		}
	})

	t.Run("an unreadable parent stays unknown", func(t *testing.T) {
		eng := &parentProbeEngine{summary: measured(900, 900), parentErr: errors.New("repository is locked")}
		sum := backupOnce(t, eng)
		if sum.HasParent != nil {
			t.Fatalf("HasParent = %v after the probe failed, want unknown", *sum.HasParent)
		}
	})

	t.Run("an empty source is not asked about", func(t *testing.T) {
		eng := &parentProbeEngine{summary: measured(0, 0)}
		backupOnce(t, eng)
		if eng.parentCalls != 0 {
			t.Fatal("a backup that saw no files at all asked for a parent")
		}
	})
}

func TestRunsAdapterFinishWritesMetricsOnlyOnSuccess(t *testing.T) {
	sum := backup.Summary{
		SnapshotID:  "deadbeef12345678",
		Bytes:       2048,
		Measured:    true,
		SourceBytes: 40 << 30,
		SourceFiles: 900,
		FilesNew:    3,
		ResticMS:    2000,
		SelectionFP: "1234567890abcdef",
	}

	t.Run("a measured success records what restic read", func(t *testing.T) {
		st := newTestStore(t)
		runID, err := st.StartRun("tg1", "backup")
		if err != nil {
			t.Fatal(err)
		}
		a := runsAdapter{st: st, ctx: context.Background()}
		if err := a.Finish(runID, "success", sum, ""); err != nil {
			t.Fatal(err)
		}
		got := onlyRun(t, st, "tg1")
		if got.SourceBytes == nil || *got.SourceBytes != 40<<30 {
			t.Fatalf("source_bytes = %v", got.SourceBytes)
		}
		if got.SourceFiles == nil || *got.SourceFiles != 900 {
			t.Fatalf("source_files = %v", got.SourceFiles)
		}
		if got.FilesNew == nil || *got.FilesNew != 3 {
			t.Fatalf("files_new = %v", got.FilesNew)
		}
		if got.ResticMS == nil || *got.ResticMS != 2000 {
			t.Fatalf("restic_ms = %v", got.ResticMS)
		}
		if got.SelectionFP == nil || *got.SelectionFP != "1234567890abcdef" {
			t.Fatalf("selection_fp = %v", got.SelectionFP)
		}
	})

	t.Run("a failed run records nothing", func(t *testing.T) {
		st := newTestStore(t)
		runID, err := st.StartRun("tg2", "backup")
		if err != nil {
			t.Fatal(err)
		}
		a := runsAdapter{st: st, ctx: context.Background()}
		if err := a.Finish(runID, "failed", backup.Summary{}, "restic exploded"); err != nil {
			t.Fatal(err)
		}
		got := onlyRun(t, st, "tg2")
		if got.SourceBytes != nil || got.SelectionFP != nil {
			t.Fatalf("a failed run carries metrics: %+v", got)
		}
	})

	t.Run("a cancelled backup never reaches the history", func(t *testing.T) {
		st := newTestStore(t)
		s := &Service{store: st}
		_ = s.registerBackupCancel(context.Background(), "files:set9", func() {})
		s.CancelBackupRun("files:set9", "")
		runID, err := st.StartRun("tg3", "backup")
		if err != nil {
			t.Fatal(err)
		}
		a := runsAdapter{st: st, ctx: context.Background(), svc: s, cancelKey: "files:set9"}
		if err := a.Finish(runID, "failed", backup.Summary{}, "context canceled"); err != nil {
			t.Fatal(err)
		}
		runs, err := st.ListRuns(10)
		if err != nil {
			t.Fatal(err)
		}
		if runs[0].Status != "cancelled" {
			t.Fatalf("status = %q, want cancelled", runs[0].Status)
		}
		series, err := st.ItemSeries("tg3", "backup", 1<<62, 10)
		if err != nil {
			t.Fatal(err)
		}
		if len(series) != 0 {
			t.Fatalf("a backup the user cancelled entered the series as %+v", series[0])
		}
	})

	t.Run("the vm adapter writes them too", func(t *testing.T) {
		st := newTestStore(t)
		runID, err := st.StartRun("tg4", "backup")
		if err != nil {
			t.Fatal(err)
		}
		a := startedRunsAdapter{st: st, runID: runID}
		if err := a.Finish(runID, "success", sum, ""); err != nil {
			t.Fatal(err)
		}
		got := onlyRun(t, st, "tg4")
		if got.SourceBytes == nil || got.SelectionFP == nil {
			t.Fatalf("a measured VM run carries no metrics: %+v", got)
		}
	})
}

func onlyRun(t *testing.T, st *store.Repo, targetID string) store.SeriesRun {
	t.Helper()
	runs, err := st.ItemSeries(targetID, "backup", 1<<62, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("got %d runs for %s, want 1", len(runs), targetID)
	}
	return runs[0]
}

func backupOnce(t *testing.T, eng ResticEngine) backup.Summary {
	t.Helper()
	a := &resticAdapter{engine: eng, mode: restic.Mode{}}
	sum, err := a.Backup(context.Background(), "/repo", []string{"/data"}, []string{"container:x"})
	if err != nil {
		t.Fatal(err)
	}
	return sum
}

// parentProbeEngine answers one backup and counts how often the run's parent
// was read back out of the repository.
type parentProbeEngine struct {
	ResticEngine
	summary     restic.Summary
	parent      string
	parentErr   error
	parentCalls int
}

func (e *parentProbeEngine) Backup(context.Context, string, []string, []string, restic.Mode, ...string) (restic.Summary, error) {
	return e.summary, nil
}

func (e *parentProbeEngine) SnapshotParent(context.Context, string, string, restic.Mode) (string, error) {
	e.parentCalls++
	return e.parent, e.parentErr
}

func TestTheUnreadableFilesOfARunAreNamedAsTheHostKnowsThem(t *testing.T) {
	s := &Service{cfg: config.Config{HostMountRoot: "/host/user", HostSourceRoot: "/mnt"}}
	got := s.withUnreadableNote("success", "", backup.Summary{Unreadable: "open /host/user/appdata/nc/key.pem: permission denied"})
	if want := store.NoteFilesUnreadable + ": open /mnt/appdata/nc/key.pem: permission denied; " + store.NoteOlderBackupsKept; got != want {
		t.Fatalf("note = %q, want %q", got, want)
	}
}

func TestABackupThatLeftOutUnreadableFilesSaysSoOnItsRun(t *testing.T) {
	const reason = "error: open /data/private/key.pem: permission denied"
	sum := backupSummaryFrom(restic.Summary{SnapshotID: "5e1f", Unreadable: reason})
	sum = sum.Plus(backup.Summary{Unreadable: "error: a later disk"})
	if sum.Unreadable != reason {
		t.Fatalf("summary = %+v, want restic's reason carried to the run", sum)
	}

	st := newTestStore(t)
	runID, err := st.StartRun("tg1", "backup")
	if err != nil {
		t.Fatal(err)
	}
	outside := store.NoteDataOutsideHost + ": /mnt/disks/cold"
	if err := (runsAdapter{st: st, ctx: context.Background()}).Finish(runID, "success", sum, outside); err != nil {
		t.Fatal(err)
	}
	got := onlyRun(t, st, "tg1")
	if want := store.NoteFilesUnreadable + ": " + reason + "; " + store.NoteOlderBackupsKept + "; " + outside; got.Status != "success" || got.Error != want {
		t.Fatalf("run = %s %q, want a success that names the unreadable files first", got.Status, got.Error)
	}
}
