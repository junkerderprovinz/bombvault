package api

import (
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

func batchOf(items ...store.RestoreBatchItem) store.RestoreBatch {
	for i := range items {
		items[i].Idx = i
	}
	return store.RestoreBatch{ID: "b1", Items: items}
}

func allThere(RestoreCheckRequest) string { return "" }

func TestPlanRetryTakesOnlyFailedAndCancelledItemsWithTheirOptions(t *testing.T) {
	b := batchOf(
		store.RestoreBatchItem{Label: "plex", Request: `{"kind":"container","name":"plex","snapshotId":"s1","target":"beside"}`, Choice: `{"id":"plex"}`, Outcome: store.RestoreDone},
		store.RestoreBatchItem{Label: "nginx", Request: `{"kind":"container","name":"nginx","snapshotId":"s2","target":"beside"}`, Choice: `{"id":"nginx"}`, Outcome: store.RestoreFailed, Error: "boom"},
		store.RestoreBatchItem{Label: "vm1", Request: `{"kind":"vm","name":"vm1","snapshotId":"s3","backupFirst":true}`, Choice: `{"id":"vm1"}`, Outcome: store.RestoreCancelled},
		store.RestoreBatchItem{Label: "files", Request: `{"kind":"fileSet","name":"f","snapshotId":"s4"}`, Choice: `{"id":"f"}`, Outcome: store.RestoreSkipped},
	)
	var asked []string
	items, missing, err := planRetry(b, func(req RestoreCheckRequest) string {
		asked = append(asked, req.Name+"@"+req.SnapshotID+"/"+req.Target)
		return ""
	})
	if err != nil || len(missing) != 0 {
		t.Fatalf("err = %v, missing = %v", err, missing)
	}
	if len(items) != 2 || items[0].Label != "nginx" || items[1].Label != "vm1" {
		t.Fatalf("items = %+v", items)
	}
	if items[0].Choice != `{"id":"nginx"}` || items[0].Request != b.Items[1].Request {
		t.Fatalf("options changed: %+v", items[0])
	}
	if items[0].Outcome != store.RestoreWaiting || items[0].Error != "" || items[0].RunID != "" {
		t.Fatalf("a retried item starts clean: %+v", items[0])
	}
	if strings.Join(asked, ",") != "nginx@s2/beside,vm1@s3/" {
		t.Fatalf("checked %v", asked)
	}
}

func TestPlanRetryRefusesWhenNothingFailed(t *testing.T) {
	b := batchOf(
		store.RestoreBatchItem{Label: "plex", Outcome: store.RestoreDone},
		store.RestoreBatchItem{Label: "vm1", Outcome: store.RestoreSkipped},
	)
	if _, _, err := planRetry(b, allThere); err == nil || !strings.Contains(err.Error(), "nothing") {
		t.Fatalf("err = %v", err)
	}
}

func TestPlanRetryNamesEveryItemWhoseRestorePointIsGone(t *testing.T) {
	b := batchOf(
		store.RestoreBatchItem{Label: "plex", Request: `{"kind":"container","name":"plex","snapshotId":"gone1"}`, Outcome: store.RestoreFailed},
		store.RestoreBatchItem{Label: "nginx", Request: `{"kind":"container","name":"nginx","snapshotId":"here"}`, Outcome: store.RestoreFailed},
		store.RestoreBatchItem{Label: "vm1", Request: `{"kind":"vm","name":"vm1","snapshotId":"gone2"}`, Outcome: store.RestoreCancelled},
	)
	items, missing, err := planRetry(b, func(req RestoreCheckRequest) string {
		if strings.HasPrefix(req.SnapshotID, "gone") {
			return "snapshot " + req.SnapshotID + " not found"
		}
		return ""
	})
	if err != nil || items != nil {
		t.Fatalf("items = %v, err = %v", items, err)
	}
	if len(missing) != 2 || missing[0].Label != "plex" || missing[1].Label != "vm1" || !strings.Contains(missing[1].Error, "gone2") {
		t.Fatalf("missing = %+v", missing)
	}
}
