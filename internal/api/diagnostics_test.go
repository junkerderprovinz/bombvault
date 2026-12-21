package api_test

// GET /api/diagnostics: the bug report.
//
// A text made to be pasted into a bug report is the worst possible place for a
// credential, and it is also the text most likely to be posted in public. So it
// is gated like the recovery kit, and every part of it is checked on its own.

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/logring"
	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// reportPart is one folded part of the bug report: its name, the sentence
// beside the name, and the text inside the fence.
type reportPart struct{ name, about, body string }

// reportOf decodes the bug report from a response and splits it into the
// summary at its top and its folded parts, so assertions run against what a
// reader of the issue unfolds.
func reportOf(t *testing.T, raw []byte) (string, []reportPart) {
	t.Helper()
	var got struct {
		OK     bool   `json:"ok"`
		Report string `json:"report"`
	}
	if err := json.Unmarshal(raw, &got); err != nil || !got.OK {
		t.Fatalf("the answer holds no report: %v %s", err, raw)
	}
	chunks := strings.Split(got.Report, "<details><summary>")
	out := []reportPart{{name: "summary", body: chunks[0]}}
	for _, c := range chunks[1:] {
		title, rest, ok := strings.Cut(c, "</summary>\n\n")
		name, about, _ := strings.Cut(title, ": ")
		fence, rest, ok2 := strings.Cut(rest, "\n")
		fence = strings.TrimRight(fence, "abcdefghijklmnopqrstuvwxyz")
		body, _, ok3 := strings.Cut(rest, "\n"+fence+"\n\n</details>")
		if !ok || !ok2 || !ok3 || !strings.HasPrefix(fence, "```") {
			t.Fatalf("a part of the report is not folded as expected:\n%s", c)
		}
		out = append(out, reportPart{name, about, body})
	}
	return got.Report, out
}

// reportMembers is the bug report by part name, the summary under "summary".
func reportMembers(t *testing.T, raw []byte) map[string]string {
	t.Helper()
	_, parts := reportOf(t, raw)
	out := map[string]string{}
	for _, p := range parts {
		out[p.name] = p.body
	}
	return out
}

func TestDiagnosticsDownloadWithoutALoginPassword(t *testing.T) {
	h, _, svc := newTestRouterSvc(t, &fakeServiceDocker{}, &fakeResticEngine{})
	seedExportSecrets(t, svc)

	w := getRaw(t, h, "/api/diagnostics", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want the report: %s", w.Code, w.Body.String())
	}
	reportOf(t, w.Body.Bytes())
}

// TestDiagnosticsCarriesNoSecretInAnyMember is the test the whole feature hangs
// on. Every seeded credential is checked against every part, so a part added
// later cannot quietly become a leak.
func TestDiagnosticsCarriesNoSecretInAnyMember(t *testing.T) {
	h, _, svc := newTestRouterSvc(t, &fakeServiceDocker{}, &fakeResticEngine{})
	seedExportSecrets(t, svc)
	cookie := loginCookie(t, h, "correct horse battery staple")

	w := getRaw(t, h, "/api/diagnostics", cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", w.Code, w.Body.String())
	}
	members := reportMembers(t, w.Body.Bytes())
	for name, body := range members {
		for _, secret := range allSeededSecrets() {
			if strings.Contains(body, secret) {
				t.Fatalf("%s carries a stored secret. The bug report is made to be "+
					"posted in public.", name)
			}
		}
	}
}

// TestDiagnosticsCarriesTheMembersSupportNeeds: the gate and the redaction are
// worth nothing if the file is empty. These are the four questions a support
// thread opens with: what does the host look like, how is it configured, what
// ran recently, and what is scheduled next.
func TestDiagnosticsCarriesTheMembersSupportNeeds(t *testing.T) {
	h, _, _ := newTestRouterSvc(t, &fakeServiceDocker{}, &fakeResticEngine{})
	cookie := loginCookie(t, h, "correct horse battery staple")

	w := getRaw(t, h, "/api/diagnostics", cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", w.Code, w.Body.String())
	}

	members := reportMembers(t, w.Body.Bytes())
	for _, want := range []string{
		"summary", "spike.json", "settings.json", "runs.json", "scheduler.json", "log.txt",
		"system.json", "process.json", "cpu-top.txt", "goroutines.txt", "heap.txt", "tools.json", "state.json",
	} {
		if _, ok := members[want]; !ok {
			t.Fatalf("the report is missing %s. Parts present: %v", want, memberNames(members))
		}
	}

	// The report has to say what it is, or a reader cannot tell it apart
	// from a configuration backup and may treat it as one.
	if !strings.Contains(members["summary"], "This is a bug report, not a backup") {
		t.Fatalf("the report must say it is not a backup: %s", members["summary"])
	}
}

func TestDiagnosticsCarriesNoPasswordANameHolds(t *testing.T) {
	h, st, _ := newTestRouterSvc(t, &fakeServiceDocker{}, &fakeResticEngine{})
	cookie := loginCookie(t, h, "correct horse battery staple")
	if _, err := st.MutateSettings(func(s *store.Settings) error {
		s.InstanceName = "https://bob:hunter2@nas.local"
		s.ContainersPath = "rest:https://bob:hunter2@nas.local:8000/containers"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	vm, err := st.UpsertVMTarget(store.VMTarget{Name: "bob:hunter2@nas"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.StartRun(vm.ID, "backup"); err != nil {
		t.Fatal(err)
	}

	w := getRaw(t, h, "/api/diagnostics", cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", w.Code, w.Body.String())
	}
	for name, body := range reportMembers(t, w.Body.Bytes()) {
		if strings.Contains(body, "hunter2") {
			t.Errorf("%s carries the password a name or a location holds", name)
		}
	}
}

func memberNames(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// TestDiagnosticsScrubsTheLog closes the loop the log member opens. Run errors
// are scrubbed because restic and rclone print their repository URL, credential
// and all, on failure, and the same output goes to the standard logger, which
// is what the ring records. A bundle that redacted the runs table and then
// shipped the identical string inside log.txt would be redacted in name only.
func TestDiagnosticsScrubsTheLog(t *testing.T) {
	h, _, _ := newTestRouterSvc(t, &fakeServiceDocker{}, &fakeResticEngine{})
	cookie := loginCookie(t, h, "correct horse battery staple")

	// main() is what tees the standard logger into the ring, and main does not
	// run here. Without this the ring stays empty, log.txt comes out blank, and
	// the assertion below would pass while proving nothing at all.
	prev := log.Writer()
	log.SetOutput(logring.Default.Tee(io.Discard))
	t.Cleanup(func() { log.SetOutput(prev) })

	// Exactly the shape restic fails with, written through the standard logger
	// so it travels the real path into the ring.
	const logged = "restic: Fatal: unable to open repository at rest:https://admin:LOGGED-PASSWORD@backup.example:8000/repo"
	log.Print(logged)

	w := getRaw(t, h, "/api/diagnostics", cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", w.Code, w.Body.String())
	}

	members := reportMembers(t, w.Body.Bytes())
	// The line has to be IN there, or this test is green because the bundle
	// carries no log rather than because it carries a redacted one.
	if !strings.Contains(members["log.txt"], "unable to open repository") {
		t.Fatalf("log.txt did not capture the logged line at all, so this test proves nothing: %q", members["log.txt"])
	}
	if strings.Contains(members["log.txt"], "LOGGED-PASSWORD") {
		t.Fatalf("log.txt carries a password that was logged during a failure.\n" +
			"The runs table is scrubbed for exactly this reason; the log has to be too.")
	}
}

// Every line the standard logger writes starts with a date whose slashes look
// like a path. The scrubber must leave it alone, or lines of different days can
// no longer be told apart, while a path later in the line is still hidden.
func TestDiagnosticsLogKeepsTheDateOfEachLine(t *testing.T) {
	h, _, _ := newTestRouterSvc(t, &fakeServiceDocker{}, &fakeResticEngine{})
	cookie := loginCookie(t, h, "correct horse battery staple")

	prev, prevFlags := log.Writer(), log.Flags()
	log.SetOutput(logring.Default.Tee(io.Discard))
	log.SetFlags(log.LstdFlags)
	t.Cleanup(func() { log.SetOutput(prev); log.SetFlags(prevFlags) })

	log.Print("api: dated line reading /mnt/user/secret/share")
	today := time.Now().Format("2006/01/02")

	w := getRaw(t, h, "/api/diagnostics", cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", w.Code, w.Body.String())
	}
	var line string
	for _, l := range strings.Split(reportMembers(t, w.Body.Bytes())["log.txt"], "\n") {
		if strings.Contains(l, "dated line reading") {
			line = l
		}
	}
	if !strings.HasPrefix(line, today+" ") {
		t.Fatalf("the line lost its date: %q", line)
	}
	if strings.Contains(line, "/mnt/user/secret") {
		t.Fatalf("the path after the date was not scrubbed: %q", line)
	}
}

// TestDiagnosticsCarriesDBDumpState: a dump that keeps failing is what a
// support thread opens with, so the bundle names every recognised database and
// how its last dump went. The reason detail stays out: it is the dump tool's
// own message and can quote a row.
func TestDiagnosticsCarriesDBDumpState(t *testing.T) {
	d := &fakeServiceDocker{
		listOut: []dockercli.ContainerInfo{
			{Name: "immich_postgres", Image: "postgres:16"},
			{Name: "plex", Image: "plexinc/pms-docker:latest"},
		},
		inspects: map[string]model.Inspect{
			"immich_postgres": {Running: true, Config: model.Config{
				Image: "postgres:16", Env: []string{"POSTGRES_PASSWORD=x"},
			}, Mounts: []model.Mount{
				{Type: "bind", Source: "/mnt/user/appdata/immich_postgres", Destination: "/var/lib/postgresql/data"},
			}},
		},
	}
	h, st := dbFieldsRouterHarness(t, d)

	if _, err := st.UpsertTarget(store.Target{ContainerName: "immich_postgres"}); err != nil {
		t.Fatal(err)
	}
	tg, err := st.GetTargetByContainer("immich_postgres")
	if err != nil {
		t.Fatal(err)
	}
	runID, err := st.StartRun(tg.ID, "dbdump")
	if err != nil {
		t.Fatal(err)
	}
	const detail = "role \"postgres\" does not exist"
	if err := st.FinishRun(runID, "failed", "", 0, "database dump failed: the database refused the login: "+detail); err != nil {
		t.Fatal(err)
	}
	importID, err := st.StartRun(tg.ID, "dbimport")
	if err != nil {
		t.Fatal(err)
	}
	const row = "Duplicate entry 'alice@example.com' for key 'email'"
	if err := st.FinishRun(importID, "failed", "", 0, store.ReasonDBImportFailed+
		": the previous data folder is kept at /host/mnt/user/appdata/immich_postgres.bombvault-before-import-20260917-021403; exit 1: ERROR 1062 (23000) at line 812: "+row); err != nil {
		t.Fatal(err)
	}

	cookie := loginCookie(t, h, "correct horse battery staple")
	w := getRaw(t, h, "/api/diagnostics", cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", w.Code, w.Body.String())
	}

	members := reportMembers(t, w.Body.Bytes())
	dump, ok := members["dbdump.json"]
	if !ok {
		t.Fatalf("the bundle is missing dbdump.json. Members present: %v", memberNames(members))
	}
	for _, want := range []string{"immich_postgres", "curated", "postgres", "stopped", "failed", "the database refused the login"} {
		if !strings.Contains(dump, want) {
			t.Errorf("dbdump.json does not name %q: %s", want, dump)
		}
	}
	if strings.Contains(dump, detail) {
		t.Errorf("dbdump.json carries the dump tool's own message, which can quote a row: %s", dump)
	}
	if strings.Contains(dump, "plex") {
		t.Errorf("dbdump.json lists a container that is not a database: %s", dump)
	}

	runs := members["runs.json"]
	for _, want := range []string{"the database refused the login", store.ReasonDBImportFailed} {
		if !strings.Contains(runs, want) {
			t.Errorf("runs.json does not name %q: %s", want, runs)
		}
	}
	for _, quoted := range []string{detail, "alice@example.com"} {
		if strings.Contains(runs, quoted) {
			t.Errorf("runs.json carries %q, which a database tool said and which can quote a row: %s", quoted, runs)
		}
	}
}

func TestDiagnosticsHasZFSFile(t *testing.T) {
	d := &fakeServiceDocker{}
	h, st := dbFieldsRouterHarness(t, d)

	s, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	s.ZFSEnabled = true
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	item, err := st.CreateZFSDataset(store.ZFSDataset{
		Dataset: "cache/appdata", Enabled: true, ExcludedChildren: []string{"cache/appdata/cachey"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetZFSCheck(item.ID, "ok", "", "/mnt/cache/appdata", 1); err != nil {
		t.Fatal(err)
	}
	if err := st.ReplaceZFSMembers(item.ID, []store.ZFSMember{
		{ItemID: item.ID, Dataset: "cache/appdata/secret", Outcome: "key-not-loaded"},
	}); err != nil {
		t.Fatal(err)
	}

	cookie := loginCookie(t, h, "correct horse battery staple")
	w := getRaw(t, h, "/api/diagnostics", cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", w.Code, w.Body.String())
	}

	members := reportMembers(t, w.Body.Bytes())
	zfsJSON, ok := members["zfs.json"]
	if !ok {
		t.Fatalf("the bundle is missing zfs.json. Members present: %v", memberNames(members))
	}
	for _, want := range []string{"cache/appdata", "cache/appdata/cachey", "key-not-loaded", "propagation", "mounts"} {
		if !strings.Contains(zfsJSON, want) {
			t.Errorf("zfs.json does not carry %q: %s", want, zfsJSON)
		}
	}
}

// The bundle has to say what detection currently holds against the history, so
// a report about a backup that looks wrong carries the finding that says so.
func TestDiagnosticsBundleHasAnomalies(t *testing.T) {
	h, st, _ := newTestRouterSvc(t, &fakeServiceDocker{}, &fakeResticEngine{})
	cookie := loginCookie(t, h, "correct horse battery staple")

	tg, err := st.UpsertTarget(store.Target{ContainerName: "plex"})
	if err != nil {
		t.Fatal(err)
	}
	seedAnomaly(t, st, store.Anomaly{
		ID: "shrink", Detector: "source", Metric: "source_bytes_shrink", Severity: "critical",
		ScopeKind: "item", ScopeID: tg.ID, TargetID: tg.ID, Domain: "container",
		LastSeenAt: time.Now().Unix(),
	})

	w := getRaw(t, h, "/api/diagnostics", cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", w.Code, w.Body.String())
	}
	members := reportMembers(t, w.Body.Bytes())
	file, ok := members["anomalies.json"]
	if !ok {
		t.Fatalf("the bundle is missing anomalies.json. Members present: %v", memberNames(members))
	}
	for _, want := range []string{`"summary"`, `"open"`, `"source_bytes_shrink"`} {
		if !strings.Contains(file, want) {
			t.Fatalf("anomalies.json must carry %s: %s", want, file)
		}
	}
}

// TestDiagnosticsCarriesOnlyMCPCounts: a key's name is the operator's own word
// for one of their machines, so the bundle reports how many keys there are and
// nothing else about them. The four-character hint is allowed and is what the
// MCP log lines carry instead of the name, so the assertion is on names and
// fingerprints.
func TestDiagnosticsCarriesOnlyMCPCounts(t *testing.T) {
	h, st, _ := newTestRouterSvc(t, &fakeServiceDocker{}, &fakeResticEngine{})

	// Without the tee the ring stays empty and log.txt proves nothing.
	prev := log.Writer()
	log.SetOutput(logring.Default.Tee(io.Discard))
	t.Cleanup(func() { log.SetOutput(prev) })

	const label = "Laptop"
	key, id := createMCPKey(t, h, label, true)
	if res := mcpCallTool(t, h, key, "get_health", ""); res.IsError {
		t.Fatalf("get_health: %v", res.Structured)
	}
	row, err := st.GetMCPKey(id)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := st.UpsertTarget(store.Target{ContainerName: "plex"}); err != nil {
		t.Fatal(err)
	}
	tg, err := st.GetTargetByContainer("plex")
	if err != nil {
		t.Fatal(err)
	}
	runID, err := st.StartRunWith(tg.ID, "backup", store.RunMeta{StartedVia: "mcp", StartedViaKey: id})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.FinishRun(runID, "success", "abc123", 1, ""); err != nil {
		t.Fatal(err)
	}

	cookie := loginCookie(t, h, "correct horse battery staple")
	w := getRaw(t, h, "/api/diagnostics", cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", w.Code, w.Body.String())
	}
	members := reportMembers(t, w.Body.Bytes())

	var mcp struct {
		ActiveKeys         int   `json:"activeKeys"`
		KeysAllowedToStart int   `json:"keysAllowedToStart"`
		UnusableKeys       int   `json:"unusableKeys"`
		LastUsedAt         int64 `json:"lastUsedAt"`
	}
	if err := json.Unmarshal([]byte(members["mcp.json"]), &mcp); err != nil {
		t.Fatalf("decode mcp.json: %v", err)
	}
	if mcp.ActiveKeys != 1 || mcp.KeysAllowedToStart != 1 || mcp.UnusableKeys != 0 {
		t.Errorf("mcp counts = %+v, want one active key that may start backups", mcp)
	}
	if mcp.LastUsedAt == 0 {
		t.Errorf("lastUsedAt is zero although a tool was called: %+v", mcp)
	}
	if !strings.Contains(members["summary"], "MCP keys, their names and what each key did") {
		t.Errorf("the report does not say that MCP keys were left out: %s", members["summary"])
	}

	runs := members["runs.json"]
	for _, want := range []string{`"startedVia": "mcp"`, `"startedViaKey": "` + id + `"`, `"startedViaLabel": ""`} {
		if !strings.Contains(runs, want) {
			t.Errorf("runs.json does not carry %s: %s", want, runs)
		}
	}

	// The MCP lines have to be in the log, or the name assertion below passes
	// because the bundle carries no MCP output rather than no names.
	if !strings.Contains(members["log.txt"], "tool get_health") {
		t.Fatalf("log.txt did not capture the tool call: %q", members["log.txt"])
	}
	for name, body := range members {
		for _, secret := range []string{label, row.Digest, key} {
			if strings.Contains(body, secret) {
				t.Errorf("%s carries the key's name or fingerprint. The report is made to be posted in public.", name)
			}
		}
	}
}

func TestDiagnosticsCountsTheKeysLogsWithoutCarryingThem(t *testing.T) {
	h, st, _ := newTestRouterSvc(t, &fakeServiceDocker{}, &fakeResticEngine{})
	key, id := createMCPKey(t, h, "Laptop", false)
	mcpCallTool(t, h, key, "get_health", "")
	mcpCallTool(t, h, key, "start_backup", `{"domain":"containers","item":"plex"}`)
	const marker = "feedfacefeedfacefeedfacefeedface"
	if err := st.RecordMCPKeyEvent(id, store.MCPKeyEvent{At: time.Now().Unix(), Tool: "cancel_backup", Outcome: "not_running", RunID: marker}); err != nil {
		t.Fatal(err)
	}

	cookie := loginCookie(t, h, "correct horse battery staple")
	w := getRaw(t, h, "/api/diagnostics", cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", w.Code, w.Body.String())
	}
	members := reportMembers(t, w.Body.Bytes())
	var mcp struct {
		ActivityEvents   int `json:"activityEvents"`
		ActivityRefusals int `json:"activityRefusals"`
	}
	if err := json.Unmarshal([]byte(members["mcp.json"]), &mcp); err != nil {
		t.Fatalf("decode mcp.json: %v", err)
	}
	if mcp.ActivityEvents != 3 || mcp.ActivityRefusals != 2 {
		t.Errorf("activity counts = %+v, want 3 events of which 2 were refused", mcp)
	}
	for name, body := range members {
		if strings.Contains(body, marker) {
			t.Errorf("%s carries an entry of a key's log", name)
		}
	}
}

// One bundle answers for all four of the database dumps, the ZFS domain,
// anomaly detection and the MCP keys, so a report about any of them arrives
// with its state and settings attached.
func TestDiagnosticsNamesDumpsZFSAnomaliesAndMCPTogether(t *testing.T) {
	h, st, _ := newTestRouterSvc(t, &fakeServiceDocker{}, &fakeResticEngine{})

	s, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	s.ZFSEnabled = true
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateZFSDataset(store.ZFSDataset{Dataset: "cache/appdata", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	tg, err := st.UpsertTarget(store.Target{ContainerName: "postgres"})
	if err != nil {
		t.Fatal(err)
	}
	seedAnomaly(t, st, store.Anomaly{
		ID: "shrink", Detector: "source", Metric: "dump_bytes_shrink", Severity: "critical",
		ScopeKind: "dump", ScopeID: tg.ID, TargetID: tg.ID, Domain: "container",
		LastSeenAt: time.Now().Unix(),
	})
	createMCPKey(t, h, "Laptop", false)

	cookie := loginCookie(t, h, "correct horse battery staple")
	w := getRaw(t, h, "/api/diagnostics", cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", w.Code, w.Body.String())
	}
	members := reportMembers(t, w.Body.Bytes())

	for member, wants := range map[string][]string{
		"dbdump.json":    {"["},
		"zfs.json":       {`"cache/appdata"`},
		"anomalies.json": {`"dump_bytes_shrink"`},
		"mcp.json":       {`"activeKeys": 1`},
		"settings.json":  {`"dbDumpsEnabled"`, `"zfsEnabled": true`, `"anomalyEnabled"`},
	} {
		body, ok := members[member]
		if !ok {
			t.Errorf("the report is missing %s. Parts present: %v", member, memberNames(members))
			continue
		}
		if strings.Contains(body, `"error"`) {
			t.Errorf("%s holds an error instead of the state: %s", member, body)
		}
		for _, want := range wants {
			if !strings.Contains(body, want) {
				t.Errorf("%s does not carry %s: %s", member, want, body)
			}
		}
	}
}

// reportParts are the parts of the bug report after its summary, in order.
var reportParts = []string{
	"system.json", "process.json", "cpu-top.txt", "goroutines.txt", "heap.txt", "tools.json", "state.json",
	"mcp.json", "spike.json", "settings.json", "dbdump.json", "zfs.json", "runs.json", "anomalies.json",
	"scheduler.json", "log.txt",
}

func diagnosticsReport(t *testing.T) (string, []reportPart) {
	t.Helper()
	h, _, _ := newTestRouterSvc(t, &fakeServiceDocker{}, &fakeResticEngine{})
	cookie := loginCookie(t, h, "correct horse battery staple")
	w := getRaw(t, h, "/api/diagnostics", cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", w.Code, w.Body.String())
	}
	return reportOf(t, w.Body.Bytes())
}

func diagnosticsBundle(t *testing.T) map[string]string {
	t.Helper()
	_, parts := diagnosticsReport(t)
	out := map[string]string{}
	for _, p := range parts {
		out[p.name] = p.body
	}
	return out
}

func TestTheBugReportHoldsItsPartsInTheirOrder(t *testing.T) {
	report, parts := diagnosticsReport(t)
	var names []string
	for _, p := range parts[1:] {
		names = append(names, p.name)
		if strings.TrimSpace(p.about) == "" {
			t.Errorf("the report says nothing about %s", p.name)
		}
	}
	if !slices.Equal(names, reportParts) {
		t.Fatalf("the report holds %q, want %q", names, reportParts)
	}
	for _, want := range []string{
		"the pairing and fortress phrases, member keys and names",
		"the values of environment variables, APP_KEY among them",
		"<details><summary>runs.json: The recent runs with their errors scrubbed.</summary>",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("the report does not say %q", want)
		}
	}
	if strings.Contains(report, "cpu.pprof") {
		t.Errorf("the report names the binary profile, which a text cannot carry")
	}
}

// The summary is what a reader of the issue sees before unfolding anything.
func TestDiagnosticsOpensWithASummaryToPaste(t *testing.T) {
	report, parts := diagnosticsReport(t)
	if !strings.HasPrefix(report, "## BombVault") {
		t.Fatalf("the report does not open with its summary:\n%.300s", report)
	}
	for _, want := range []string{"BombVault", "Uptime", "CPU", "Memory", "Goroutines", "Jobs running", "Failed runs"} {
		if !strings.Contains(parts[0].body, want) {
			t.Errorf("the summary does not say %q:\n%s", want, parts[0].body)
		}
	}
}

func TestDiagnosticsNamesEnvironmentVariablesWithoutTheirValues(t *testing.T) {
	t.Setenv("BOMBVAULT_DIAG_PROBE", "value-that-stays-at-home")
	members := diagnosticsBundle(t)
	if !strings.Contains(members["process.json"], "BOMBVAULT_DIAG_PROBE") {
		t.Fatalf("process.json does not name the variable: %s", members["process.json"])
	}
	for name, body := range members {
		if strings.Contains(body, "value-that-stays-at-home") {
			t.Errorf("%s carries the value of an environment variable", name)
		}
	}
}

// spinUntil keeps a CPU busy, so the profile has something to find.
func spinUntil(stop <-chan struct{}) int {
	n := 0
	for {
		select {
		case <-stop:
			return n
		default:
			n++
		}
	}
}

func TestDiagnosticsCarriesWhatTheProcessSpendsItsTimeOn(t *testing.T) {
	stop := make(chan struct{})
	go spinUntil(stop)
	members := diagnosticsBundle(t)
	close(stop)
	if !strings.Contains(members["cpu-top.txt"], "spinUntil") {
		t.Errorf("cpu-top.txt does not name the busy function: %s", members["cpu-top.txt"])
	}
	for member, want := range map[string]string{
		"cpu-top.txt":    "flat",
		"goroutines.txt": "goroutine profile: total",
		"heap.txt":       "heap profile",
		"process.json":   `"gomaxprocs"`,
		"system.json":    `"interfaces"`,
		"tools.json":     `"docker"`,
		"state.json":     `"mdns"`,
	} {
		if !strings.Contains(members[member], want) {
			t.Errorf("%s does not carry %s: %s", member, want, members[member])
		}
	}
}

func TestTheBugReportFitsAnIssueAndKeepsTheNewestLog(t *testing.T) {
	prev := log.Writer()
	log.SetOutput(logring.Default.Tee(io.Discard))
	t.Cleanup(func() { log.SetOutput(prev) })
	for i := range 2000 {
		log.Print(fmt.Sprintf("line %04d %s", i, strings.Repeat("x", 490)))
	}
	report, parts := diagnosticsReport(t)
	if n := len(report); n > 50_000 {
		t.Errorf("the report is %d characters, more than an issue takes beside its form", n)
	}
	var got string
	for _, p := range parts {
		if p.name == "log.txt" {
			got = p.body
		}
	}
	if !strings.Contains(got, "line 1999 ") || strings.Contains(got, "line 0000 ") {
		t.Errorf("the log does not keep its newest lines and leave out the oldest:\n%.200s", got)
	}
	if !strings.HasPrefix(got, "[older lines left out]") {
		t.Errorf("the log does not say lines were left out:\n%.200s", got)
	}
}

func TestTheBugReportNeedsTheSignIn(t *testing.T) {
	h, _, _ := newTestRouterSvc(t, &fakeServiceDocker{}, &fakeResticEngine{})
	loginCookie(t, h, "correct horse battery staple")
	if w := getRaw(t, h, "/api/diagnostics", nil); w.Code != http.StatusForbidden && w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d without a sign-in: %s", w.Code, w.Body.String())
	}
}
