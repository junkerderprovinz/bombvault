package api_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

const doneAndFailedBatch = `{"items":[
  {"label":"plex","request":{"kind":"container","name":"plex","snapshotId":"aaaa1111"},"choice":{"id":"plex"},"outcome":"done"},
  {"label":"nginx","request":{"kind":"container","name":"nginx","snapshotId":"bbbb2222"},"choice":{"id":"nginx"},"outcome":"waiting"}
]}`

func TestRestoreBatchRoutesRecordAnOutcomeAndLookItUpByRun(t *testing.T) {
	h, _ := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
	_, m := doJSON(t, h, http.MethodPost, "/api/restore/batches", doneAndFailedBatch)
	id, _ := m["id"].(string)
	if m["ok"] != true || id == "" {
		t.Fatalf("create: %v", m)
	}
	w, m := doJSON(t, h, http.MethodPut, "/api/restore/batches/"+id+"/items/1", `{"outcome":"failed","error":"disk full","runId":"run-9"}`)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("outcome: %d %v", w.Code, m)
	}
	_, m = doJSON(t, h, http.MethodGet, "/api/restore/batches/for-run/run-9", "")
	batch, _ := m["batch"].(map[string]any)
	if m["ok"] != true || batch["id"] != id || m["retryable"] != float64(1) {
		t.Fatalf("for run: %v", m)
	}
}

func TestRestoreBatchRoutesRefuseAnUnknownOutcome(t *testing.T) {
	h, _ := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
	_, m := doJSON(t, h, http.MethodPost, "/api/restore/batches", `{"items":[{"label":"plex","request":{},"choice":{},"outcome":"sideways"}]}`)
	if m["ok"] != false {
		t.Fatalf("create: %v", m)
	}
	_, m = doJSON(t, h, http.MethodPost, "/api/restore/batches", `{"items":[]}`)
	if m["ok"] != false {
		t.Fatalf("empty: %v", m)
	}
}

func TestRetryRefusesABatchWithNothingFailed(t *testing.T) {
	h, st := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
	id, err := st.CreateRestoreBatch("", []store.RestoreBatchItem{{Label: "plex", Outcome: store.RestoreDone}})
	if err != nil {
		t.Fatal(err)
	}
	_, m := doJSON(t, h, http.MethodPost, "/api/restore/batches/"+id+"/retry", `{}`)
	if m["ok"] != false || !strings.Contains(m["error"].(string), "nothing") {
		t.Fatalf("retry: %v", m)
	}
}

func TestRetryReportsTheItemsWhoseRestorePointIsGone(t *testing.T) {
	h, st := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
	id, err := st.CreateRestoreBatch("", []store.RestoreBatchItem{
		{Label: "plex", Request: `{"kind":"container","name":"plex","snapshotId":"aaaa1111"}`, Choice: `{}`, Outcome: store.RestoreFailed},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, m := doJSON(t, h, http.MethodPost, "/api/restore/batches/"+id+"/retry", `{}`)
	missing, _ := m["missing"].([]any)
	if m["ok"] != false || len(missing) != 1 || missing[0].(map[string]any)["label"] != "plex" {
		t.Fatalf("retry: %v", m)
	}
}

func TestRetryOfAnUnknownBatchIsRefused(t *testing.T) {
	h, _ := newTestRouter(t, &fakeServiceDocker{}, &fakeResticEngine{})
	_, m := doJSON(t, h, http.MethodPost, "/api/restore/batches/nope/retry", `{}`)
	if m["ok"] != false {
		t.Fatalf("retry: %v", m)
	}
}
