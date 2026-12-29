package store_test

import (
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestAPhoneRunKeepsWhoStartedItAndWhatItDid(t *testing.T) {
	r := androidRepo(t)
	run, err := r.StartAndroidRun(store.AndroidRun{Kind: "backup", Plan: "Every night"})
	if err != nil || run.ID == "" || run.StartedAt == 0 || run.Status != "running" {
		t.Fatalf("start: %+v %v", run, err)
	}
	run.Status, run.Apps, run.Folders, run.Bytes = "success", 12, 2, 4096
	run.FilesNew, run.FilesChanged, run.FilesRemoved = 38, 112, 4
	run.Error, run.ErrorCode, run.ErrorItem, run.ErrorCount = "SMS: no room", "phone-full", "SMS", 512
	if err := r.FinishAndroidRun(run); err != nil {
		t.Fatal(err)
	}
	all, err := r.ListAndroidRuns(10)
	if err != nil || len(all) != 1 {
		t.Fatalf("list: %+v %v", all, err)
	}
	got := all[0]
	if got.FinishedAt < got.StartedAt || got.FinishedAt == 0 {
		t.Fatalf("a finished run needs its end: %+v", got)
	}
	run.FinishedAt = got.FinishedAt
	if got != run {
		t.Fatalf("got %+v, want %+v", got, run)
	}
}

func TestPhoneRunsAreListedNewestFirstUpToTheLimit(t *testing.T) {
	r := androidRepo(t)
	var last string
	for range 3 {
		run, err := r.StartAndroidRun(store.AndroidRun{Kind: "backup"})
		if err != nil {
			t.Fatal(err)
		}
		last = run.ID
	}
	all, err := r.ListAndroidRuns(2)
	if err != nil || len(all) != 2 || all[0].ID != last {
		t.Fatalf("list: %+v %v", all, err)
	}
}

func TestAPhoneRunCutOffByARestartCountsAsFailed(t *testing.T) {
	r := androidRepo(t)
	if _, err := r.StartAndroidRun(store.AndroidRun{Kind: "backup"}); err != nil {
		t.Fatal(err)
	}
	if n, err := r.ReapInterruptedRuns(); err != nil || n != 1 {
		t.Fatalf("reaped %d: %v", n, err)
	}
	all, _ := r.ListAndroidRuns(10)
	if all[0].Status != "failed" || all[0].Error != store.ReasonInterrupted || all[0].ErrorCode != "interrupted" || all[0].FinishedAt == 0 {
		t.Fatalf("got %+v", all[0])
	}
}

func TestTheFileCountOfTheLastGoodBackupIsKnown(t *testing.T) {
	r := androidRepo(t)
	if _, ok, err := r.LastSourceFiles("set"); ok || err != nil {
		t.Fatalf("nothing was backed up: %v %v", ok, err)
	}
	for _, files := range []int64{7, 9} {
		id, err := r.StartRun("set", "backup")
		if err != nil {
			t.Fatal(err)
		}
		if err := r.FinishRunMeasured(id, "success", "s", 1, "", &store.RunMetrics{SourceFiles: files}, ""); err != nil {
			t.Fatal(err)
		}
	}
	if n, ok, err := r.LastSourceFiles("set"); n != 9 || !ok || err != nil {
		t.Fatalf("got %d %v %v", n, ok, err)
	}
}
