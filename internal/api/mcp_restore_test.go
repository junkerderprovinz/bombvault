package api_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

const restorePointID = "deadbeef12345678"

// mcpRestoreRig is a router with one folder set that has a restore point and
// one key that may request restores.
type mcpRestoreRig struct {
	h     http.Handler
	st    *store.Repo
	svc   *api.Service
	eng   *fakeResticEngine
	key   string
	keyID string
	setID string
}

func newMCPRestoreRig(t *testing.T) *mcpRestoreRig {
	t.Helper()
	eng := &fakeResticEngine{}
	h, st, svc, dir := newTestRouterSvcDir(t, &fakeServiceDocker{}, eng)
	s := mustSettings(t, st)
	s.FilesEnabled = true
	s.FilesPath = "backups/files"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	establishLocalRepo(t, dir, s.FilesPath)
	if err := os.MkdirAll(filepath.Join(dir, "data", "docs"), 0o750); err != nil {
		t.Fatal(err)
	}
	_, m := doJSON(t, h, http.MethodPost, "/api/files/sets", `{"name":"docs","path":"data/docs"}`)
	setID, _ := m["id"].(string)
	if setID == "" {
		t.Fatalf("create folder set: %v", m)
	}
	eng.snaps = []restic.Snapshot{{ID: restorePointID, Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:docs"}}}

	key, keyID := createMCPKey(t, h, "Laptop", true)
	rig := &mcpRestoreRig{h: h, st: st, svc: svc, eng: eng, key: key, keyID: keyID, setID: setID}
	rig.allow(t, keyID, true)
	return rig
}

func (r *mcpRestoreRig) allow(t *testing.T, keyID string, on bool) {
	t.Helper()
	w, m := doMCPKey(t, r.h, http.MethodPatch, "/api/mcp/keys/"+keyID, fmt.Sprintf(`{"canRequestRestores":%t}`, on))
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("set the permission: %d %v", w.Code, m)
	}
}

func (r *mcpRestoreRig) request(t *testing.T) mcpToolResult {
	t.Helper()
	return mcpCallTool(t, r.h, r.key, "request_restore",
		fmt.Sprintf(`{"domain":"files","item":"docs","restorePoint":%q}`, restorePointID))
}

// requestID asks for a restore and returns the id of the stored request.
func (r *mcpRestoreRig) requestID(t *testing.T) string {
	t.Helper()
	res := r.request(t)
	if res.IsError {
		t.Fatalf("request_restore: %v", res.Structured)
	}
	req, _ := res.Structured["request"].(map[string]any)
	id, _ := req["id"].(string)
	if id == "" {
		t.Fatalf("no request id in %v", res.Structured)
	}
	return id
}

func (r *mcpRestoreRig) state(t *testing.T, id string) map[string]any {
	t.Helper()
	res := mcpCallTool(t, r.h, r.key, "get_restore_request", fmt.Sprintf(`{"id":%q}`, id))
	if res.IsError {
		t.Fatalf("get_restore_request: %v", res.Structured)
	}
	req, _ := res.Structured["request"].(map[string]any)
	return req
}

func (r *mcpRestoreRig) restoreRuns(t *testing.T) []store.Run {
	t.Helper()
	runs, err := r.st.ListRuns(20)
	if err != nil {
		t.Fatal(err)
	}
	var out []store.Run
	for _, run := range runs {
		if run.Kind == "restore" {
			out = append(out, run)
		}
	}
	return out
}

func approvePath(id string) string { return "/api/mcp/restore-requests/" + id + "/approve" }

func TestRequestRestoreIsRefusedWithoutThePermission(t *testing.T) {
	rig := newMCPRestoreRig(t)
	rig.allow(t, rig.keyID, false)

	res := rig.request(t)
	if code := res.code(t); code != "not_permitted" {
		t.Fatalf("code = %q, want not_permitted (result %v)", code, res.Structured)
	}
	pending, err := rig.st.PendingRestoreRequests(1 << 40)
	if err != nil || len(pending) != 0 {
		t.Fatalf("a refused call left %v behind (%v)", pending, err)
	}
}

func TestANewKeyMayNotRequestRestores(t *testing.T) {
	rig := newMCPRestoreRig(t)
	key, _ := createMCPKey(t, rig.h, "Desktop", true)
	if code := mcpCallTool(t, rig.h, key, "request_restore",
		fmt.Sprintf(`{"domain":"files","item":"docs","restorePoint":%q}`, restorePointID)).code(t); code != "not_permitted" {
		t.Fatalf("a key created without the permission got %q", code)
	}
}

func TestRequestRestoreNeverRestoresByItself(t *testing.T) {
	rig := newMCPRestoreRig(t)

	id := rig.requestID(t)
	waitForBackupDone(t, rig.svc)

	if len(rig.eng.restored) != 0 || len(rig.restoreRuns(t)) != 0 {
		t.Fatalf("a request restored %v and started %d runs", rig.eng.restored, len(rig.restoreRuns(t)))
	}
	if got := rig.state(t, id); got["state"] != "pending" || got["reviewPath"] != "/restore?request="+id {
		t.Fatalf("request = %v, want pending with its review path", got)
	}
}

func TestRequestRestoreChecksLikeTheWebInterface(t *testing.T) {
	rig := newMCPRestoreRig(t)
	for name, args := range map[string]string{
		"a restore point of no known shape": `{"domain":"files","item":"docs","restorePoint":"latest"}`,
		"a domain without a request":        fmt.Sprintf(`{"domain":"flash","restorePoint":%q}`, restorePointID),
		"an unknown target":                 fmt.Sprintf(`{"domain":"files","item":"docs","restorePoint":%q,"target":"elsewhere"}`, restorePointID),
	} {
		if code := mcpCallTool(t, rig.h, rig.key, "request_restore", args).code(t); code != "invalid_argument" {
			t.Errorf("%s: code = %q, want invalid_argument", name, code)
		}
	}
	if code := mcpCallTool(t, rig.h, rig.key, "request_restore",
		fmt.Sprintf(`{"domain":"files","item":"ghost","restorePoint":%q}`, restorePointID)).code(t); code != "not_found" {
		t.Errorf("an unknown item gave %q, want not_found", code)
	}
	if code := mcpCallTool(t, rig.h, rig.key, "request_restore",
		`{"domain":"files","item":"docs","restorePoint":"0123456789abcdef"}`).code(t); code != "not_restorable" {
		t.Errorf("a restore point the repository lacks gave %q, want not_restorable", code)
	}
	if pending, _ := rig.st.PendingRestoreRequests(1 << 40); len(pending) != 0 {
		t.Fatalf("refused calls stored %v", pending)
	}
}

func TestApprovingARequestStartsExactlyOneRestore(t *testing.T) {
	rig := newMCPRestoreRig(t)
	id := rig.requestID(t)

	w, m := doMCPKey(t, rig.h, http.MethodPost, approvePath(id), "")
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("approve: %d %v", w.Code, m)
	}
	waitForBackupDone(t, rig.svc)
	_, again := doMCPKey(t, rig.h, http.MethodPost, approvePath(id), "")
	if again["ok"] != false || again["code"] != "restore-request-settled" {
		t.Fatalf("a second approval answered %v", again)
	}
	waitForBackupDone(t, rig.svc)

	if len(rig.eng.restored) != 1 {
		t.Fatalf("restored = %v, want exactly one restore", rig.eng.restored)
	}
	runs := rig.restoreRuns(t)
	if len(runs) != 1 || runs[0].StartedVia != "mcp" || runs[0].StartedViaKey != rig.keyID || runs[0].TargetID != rig.setID {
		t.Fatalf("runs = %+v, want one restore that names the MCP key", runs)
	}
	got := rig.state(t, id)
	if got["state"] != "finished" || got["runId"] != runs[0].ID {
		t.Fatalf("request = %v, want finished with the run id %s", got, runs[0].ID)
	}
}

func TestADeclinedRequestRestoresNothing(t *testing.T) {
	rig := newMCPRestoreRig(t)
	id := rig.requestID(t)

	w, m := doMCPKey(t, rig.h, http.MethodPost, "/api/mcp/restore-requests/"+id+"/decline", "")
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("decline: %d %v", w.Code, m)
	}
	_, m = doMCPKey(t, rig.h, http.MethodPost, approvePath(id), "")
	if m["ok"] != false || m["code"] != "restore-request-settled" {
		t.Fatalf("an approval after the decline answered %v", m)
	}
	waitForBackupDone(t, rig.svc)
	if len(rig.eng.restored) != 0 || len(rig.restoreRuns(t)) != 0 {
		t.Fatalf("a declined request restored %v", rig.eng.restored)
	}
	if got := rig.state(t, id); got["state"] != "declined" {
		t.Fatalf("request = %v, want declined", got)
	}
}

func TestAnExpiredRequestCannotBeApproved(t *testing.T) {
	rig := newMCPRestoreRig(t)
	old, err := rig.st.CreateRestoreRequest(store.RestoreRequest{
		KeyID: rig.keyID, KeyLabel: "Laptop", Domain: "files", ItemID: rig.setID, ItemName: "docs",
		SnapshotID: restorePointID, Target: "replace", BackupFirst: true,
	}, 1000, store.RestoreRequestTTL)
	if err != nil {
		t.Fatal(err)
	}

	if got := rig.state(t, old.ID); got["state"] != "expired" {
		t.Fatalf("request = %v, want expired", got)
	}
	_, m := doMCPKey(t, rig.h, http.MethodPost, approvePath(old.ID), "")
	if m["ok"] != false || m["code"] != "restore-request-expired" {
		t.Fatalf("approving an expired request answered %v", m)
	}
	_, list := doMCPKey(t, rig.h, http.MethodGet, "/api/mcp/restore-requests", "")
	if reqs, _ := list["requests"].([]any); len(reqs) != 0 {
		t.Fatalf("the pending list shows %v", reqs)
	}
	waitForBackupDone(t, rig.svc)
	if len(rig.eng.restored) != 0 {
		t.Fatalf("an expired request restored %v", rig.eng.restored)
	}
}

func TestAnMCPKeyCannotApproveARequest(t *testing.T) {
	rig := newMCPRestoreRig(t)
	id := rig.requestID(t)
	session := enableLogin(t, rig.h)

	for _, header := range []string{"Authorization", "X-API-Key"} {
		r := httptest.NewRequest(http.MethodPost, approvePath(id), nil)
		r.Host = mcpTestHost
		r.Header.Set("Origin", "https://"+mcpTestHost)
		if header == "Authorization" {
			r.Header.Set(header, "Bearer "+rig.key)
		} else {
			r.Header.Set(header, rig.key)
		}
		w := httptest.NewRecorder()
		rig.h.ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("approve with the key in %s: status %d body %s", header, w.Code, w.Body.String())
		}
	}
	waitForBackupDone(t, rig.svc)
	if len(rig.eng.restored) != 0 {
		t.Fatalf("a key restored %v", rig.eng.restored)
	}
	if got := rig.state(t, id); got["state"] != "pending" {
		t.Fatalf("request = %v, want pending", got)
	}

	w, m := doMCPKeyJSON(t, rig.h, http.MethodPost, approvePath(id), "", mcpTestHost, session)
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("approve in the signed-in session: %d %v", w.Code, m)
	}
	waitForBackupDone(t, rig.svc)
}

func TestAKeyOnlyReadsItsOwnRequests(t *testing.T) {
	rig := newMCPRestoreRig(t)
	id := rig.requestID(t)
	other, _ := createMCPKey(t, rig.h, "Desktop", true)
	res := mcpCallTool(t, rig.h, other, "get_restore_request", fmt.Sprintf(`{"id":%q}`, id))
	if code := res.code(t); code != "not_found" {
		t.Fatalf("another key read the request: %q %v", code, strings.TrimSpace(res.Structured["error"].(map[string]any)["message"].(string)))
	}
}

func TestSwitchingTheKeyOffWithdrawsItsRequests(t *testing.T) {
	rig := newMCPRestoreRig(t)
	id := rig.requestID(t)

	rig.allow(t, rig.keyID, false)

	if got := rig.state(t, id); got["state"] != "withdrawn" {
		t.Fatalf("request = %v, want withdrawn", got)
	}
	_, m := doMCPKey(t, rig.h, http.MethodPost, approvePath(id), "")
	if m["ok"] != false || m["code"] != "restore-request-settled" {
		t.Fatalf("approving a withdrawn request answered %v", m)
	}
	waitForBackupDone(t, rig.svc)
	if len(rig.eng.restored) != 0 || len(rig.restoreRuns(t)) != 0 {
		t.Fatalf("a withdrawn request restored %v", rig.eng.restored)
	}
	_, list := doMCPKey(t, rig.h, http.MethodGet, "/api/mcp/restore-requests", "")
	if reqs, _ := list["requests"].([]any); len(reqs) != 0 {
		t.Fatalf("a withdrawn request is still listed: %v", reqs)
	}
}

func TestRevokingTheKeyWithdrawsItsRequests(t *testing.T) {
	rig := newMCPRestoreRig(t)
	id := rig.requestID(t)

	w, m := doMCPKey(t, rig.h, http.MethodPost, "/api/mcp/keys/"+rig.keyID+"/revoke", "")
	if w.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("revoke: %d %v", w.Code, m)
	}
	_, m = doMCPKey(t, rig.h, http.MethodPost, approvePath(id), "")
	if m["ok"] != false || m["code"] != "restore-request-settled" {
		t.Fatalf("approving a request of a revoked key answered %v", m)
	}
	if q, err := rig.st.GetRestoreRequest(id); err != nil || q.State != store.RestoreRequestWithdrawn {
		t.Fatalf("request = %+v, %v, want withdrawn", q, err)
	}
}
