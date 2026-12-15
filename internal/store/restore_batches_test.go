package store_test

import (
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestRestoreBatchKeepsItsItemsInOrder(t *testing.T) {
	r := newJobRunRepo(t)
	id, err := r.CreateRestoreBatch("", []store.RestoreBatchItem{
		{Label: "plex", Request: `{"kind":"container"}`, Choice: `{"id":"plex"}`, Outcome: store.RestoreWaiting},
		{Label: "vm1", Request: `{"kind":"vm"}`, Choice: `{"id":"vm1"}`, Outcome: store.RestoreSkipped},
	})
	if err != nil {
		t.Fatal(err)
	}
	b, ok, err := r.GetRestoreBatch(id)
	if err != nil || !ok {
		t.Fatalf("get: %v %v", ok, err)
	}
	if len(b.Items) != 2 || b.Items[0].Label != "plex" || b.Items[1].Label != "vm1" || b.Items[1].Idx != 1 {
		t.Fatalf("items = %+v", b.Items)
	}
	if b.Items[0].Choice != `{"id":"plex"}` {
		t.Fatalf("choice = %q", b.Items[0].Choice)
	}
}

func TestRestoreBatchOutcomeIsKeptWithTheRun(t *testing.T) {
	r := newJobRunRepo(t)
	id, _ := r.CreateRestoreBatch("", []store.RestoreBatchItem{{Label: "plex", Outcome: store.RestoreWaiting}})
	if err := r.SetRestoreBatchItem(id, 0, store.RestoreFailed, "disk full", "run-1"); err != nil {
		t.Fatal(err)
	}
	b, _, _ := r.GetRestoreBatch(id)
	it := b.Items[0]
	if it.Outcome != store.RestoreFailed || it.Error != "disk full" || it.RunID != "run-1" {
		t.Fatalf("item = %+v", it)
	}
	found, ok, err := r.RestoreBatchOfRun("run-1")
	if err != nil || !ok || found.ID != id {
		t.Fatalf("by run: %+v %v %v", found, ok, err)
	}
	if _, ok, _ := r.RestoreBatchOfRun("other"); ok {
		t.Fatal("a run of no batch found one")
	}
}

func TestRestoreBatchCountsFailedAndCancelledItems(t *testing.T) {
	r := newJobRunRepo(t)
	id, _ := r.CreateRestoreBatch("", []store.RestoreBatchItem{
		{Label: "a", Outcome: store.RestoreDone},
		{Label: "b", Outcome: store.RestoreFailed},
		{Label: "c", Outcome: store.RestoreCancelled},
		{Label: "d", Outcome: store.RestoreSkipped},
	})
	b, _, _ := r.GetRestoreBatch(id)
	got := b.Retryable()
	if len(got) != 2 || got[0].Label != "b" || got[1].Label != "c" {
		t.Fatalf("retryable = %+v", got)
	}
}

func TestRestoreBatchOfARetryLinksBack(t *testing.T) {
	r := newJobRunRepo(t)
	first, _ := r.CreateRestoreBatch("", []store.RestoreBatchItem{{Label: "a", Outcome: store.RestoreFailed}})
	second, _ := r.CreateRestoreBatch(first, []store.RestoreBatchItem{{Label: "a", Outcome: store.RestoreWaiting}})
	b, _, _ := r.GetRestoreBatch(second)
	if b.RetryOf != first {
		t.Fatalf("retryOf = %q", b.RetryOf)
	}
}
