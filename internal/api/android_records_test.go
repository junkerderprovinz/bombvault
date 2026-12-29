package api_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// recordsRunner answers for the helper that reads and writes messages, calls,
// contacts and calendars.
type recordsRunner struct {
	phoneRunner
	answer string
}

func (r recordsRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	out, err := r.phoneRunner.Run(ctx, name, args...)
	if strings.HasSuffix(name, "app_process") {
		return r.answer + "\n", err
	}
	return out, err
}

func phoneWithRecords(t *testing.T) phone { return phoneAnswering(t, `{"count":7}`) }

// phoneAnswering is a phone whose helper always gives the same answer.
func phoneAnswering(t *testing.T, answer string) phone {
	t.Helper()
	p := newPhone(t, true)
	p.svc.SetAndroidRunner(recordsRunner{phoneRunner{p.log}, answer})
	return p
}

func (p phone) ran(command string) bool {
	return slices.ContainsFunc(p.log.snapshot(), func(l string) bool { return strings.Contains(l, command) })
}

// readAccounts is whether the backup of part asked the helper for what the
// accounts hold.
func (p phone) readAccounts(part string) bool {
	return slices.ContainsFunc(p.log.snapshot(), func(l string) bool {
		return strings.Contains(l, "Records export "+part+" ") && strings.HasSuffix(l, " accounts")
	})
}

func TestABackupTakesTheChosenRecordsAlong(t *testing.T) {
	p := phoneWithRecords(t)
	if m := p.call(t, http.MethodPost, "/api/android/apps/backup", `{"records":["sms","contacts"]}`); m["ok"] != true {
		t.Fatalf("start: %v", m)
	}
	if run := p.finish(t); run["total"].(float64) != 2 {
		t.Fatalf("run %v", run)
	}
	if !p.ran("Records export sms ") || !p.ran("Records export contacts ") || p.ran("Records export calls ") {
		t.Fatalf("commands %v", p.log.snapshot())
	}
}

func TestTheHistoryCallsARecordOfThePhoneByItsPart(t *testing.T) {
	p := phoneWithRecords(t)
	p.call(t, http.MethodPost, "/api/android/apps/backup", `{"records":["calls"]}`)
	p.finish(t)
	runs := p.call(t, http.MethodGet, "/api/android/runs", "")["runs"].([]any)
	if len(runs) != 1 || runs[0].(map[string]any)["subject"] != "calls" {
		t.Fatalf("runs %v", runs)
	}
}

func TestTheHistoryTellsWhichAttachmentsAreMissing(t *testing.T) {
	p := phoneAnswering(t, `{"count":7,"unread":2}`)
	p.call(t, http.MethodPost, "/api/android/apps/backup", `{"records":["sms"]}`)
	if run := p.finish(t); len(run["errors"].([]any)) != 0 || len(run["notes"].([]any)) != 1 {
		t.Fatalf("run %v", run)
	}
	run := p.call(t, http.MethodGet, "/api/android/runs", "")["runs"].([]any)[0].(map[string]any)
	if run["status"] != "success" || run["error"] != "SMS: attachments the phone could not read, missing in the backup: 2" {
		t.Fatalf("run %v", run)
	}
	if run["errorCode"] != "attachments-missing" || run["errorItem"] != "sms" || run["errorCount"] != 2.0 {
		t.Fatalf("run %v", run)
	}
}

func TestAFailureCountsMoreThanAMissingAttachment(t *testing.T) {
	p := phoneAnswering(t, `{"count":7,"unread":2}`)
	p.call(t, http.MethodPost, "/api/android/apps/backup", `{"records":["sms"],"folders":["gone"]}`)
	p.finish(t)
	run := p.call(t, http.MethodGet, "/api/android/runs", "")["runs"].([]any)[0].(map[string]any)
	if run["status"] != "failed" || strings.Contains(run["error"].(string), "attachments") {
		t.Fatalf("run %v", run)
	}
}

func TestAPhoneTooFullForItsPicturesTellsTheHistoryWhatIsMissing(t *testing.T) {
	p := phoneAnswering(t, `{"error":"too full","missing":2500000}`)
	p.call(t, http.MethodPost, "/api/android/apps/backup", `{"records":["sms"]}`)
	failure := p.finish(t)["failures"].([]any)[0].(map[string]any)
	if failure["code"] != "phone-full" || failure["item"] != "sms" || failure["count"] != 2500000.0 {
		t.Errorf("failure %v", failure)
	}
	run := p.call(t, http.MethodGet, "/api/android/runs", "")["runs"].([]any)[0].(map[string]any)
	if run["errorCode"] != "phone-full" || run["errorItem"] != "sms" || run["errorCount"] != 2500000.0 {
		t.Errorf("run %v", run)
	}
}

func TestUnknownRecordsAreRefused(t *testing.T) {
	p := phoneWithRecords(t)
	if m := p.call(t, http.MethodPost, "/api/android/apps/backup", `{"records":["photos"]}`); m["ok"] != false {
		t.Fatalf("start: %v", m)
	}
	if m := p.call(t, http.MethodPost, "/api/android/templates", `{"name":"x","records":["photos"],"cadence":"off"}`); m["ok"] != false {
		t.Fatalf("plan: %v", m)
	}
}

func TestAPlanTakesTheRecordsAlong(t *testing.T) {
	p := phoneWithRecords(t)
	m := p.call(t, http.MethodPost, "/api/android/templates", `{"name":"x","records":["calls"],"cadence":"off"}`)
	if m["ok"] != true {
		t.Fatalf("create: %v", m)
	}
	id := m["template"].(map[string]any)["id"].(string)
	if m := p.call(t, http.MethodPost, "/api/android/templates/"+id+"/run", "{}"); m["ok"] != true {
		t.Fatalf("run: %v", m)
	}
	p.finish(t)
	if !p.ran("Records export calls ") {
		t.Fatalf("commands %v", p.log.snapshot())
	}
}

func TestARunReadsTheAccountsItNames(t *testing.T) {
	p := phoneWithRecords(t)
	if m := p.call(t, http.MethodPost, "/api/android/apps/backup", `{"records":["contacts","calendar"],"accounts":["contacts"]}`); m["ok"] != true {
		t.Fatalf("start: %v", m)
	}
	p.finish(t)
	if !p.readAccounts("contacts") || p.readAccounts("calendar") {
		t.Fatalf("commands %v", p.log.snapshot())
	}
}

func TestAPlanReadsTheAccountsItNames(t *testing.T) {
	p := phoneWithRecords(t)
	m := p.call(t, http.MethodPost, "/api/android/templates", `{"name":"x","records":["calendar"],"accounts":["calendar"],"cadence":"off"}`)
	if m["ok"] != true {
		t.Fatalf("create: %v", m)
	}
	id := m["template"].(map[string]any)["id"].(string)
	if m := p.call(t, http.MethodPost, "/api/android/templates/"+id+"/run", "{}"); m["ok"] != true {
		t.Fatalf("run: %v", m)
	}
	p.finish(t)
	if !p.readAccounts("calendar") {
		t.Fatalf("commands %v", p.log.snapshot())
	}
}

func TestOnlyContactsAndEventsHaveAccounts(t *testing.T) {
	p := phoneWithRecords(t)
	if m := p.call(t, http.MethodPost, "/api/android/apps/backup", `{"records":["sms"],"accounts":["sms"]}`); m["ok"] != false {
		t.Fatalf("start: %v", m)
	}
	if m := p.call(t, http.MethodPost, "/api/android/templates", `{"name":"x","records":["sms"],"accounts":["sms"],"cadence":"off"}`); m["ok"] != false {
		t.Fatalf("plan: %v", m)
	}
}

func TestTheRecordsOfThePhoneAreNoRemovedApp(t *testing.T) {
	p := phoneWithRecords(t)
	p.call(t, http.MethodPost, "/api/android/apps/backup", `{"records":["sms"]}`)
	p.finish(t)
	if got := p.call(t, http.MethodGet, "/api/android/removed", ""); got["ok"] == true && len(got["apps"].([]any)) != 0 {
		t.Fatalf("removed %v", got)
	}
}

// recordsRepo restores a file of each kind of records.
type recordsRepo struct{ phoneRepo }

func (r recordsRepo) Restore(_ context.Context, snapshot, target string) error {
	r.log.add("restore " + snapshot)
	for _, part := range androidapps.RecordParts {
		if err := os.WriteFile(filepath.Join(target, string(part)+".json"), []byte("[{}]"), 0o600); err != nil {
			return err
		}
	}
	return nil
}

// phoneWithoutRoot is a phone whose app reads and adds the records itself and
// logs what it was asked for.
func phoneWithoutRoot(t *testing.T) phone {
	t.Helper()
	// A socket address holds only about a hundred characters, too few for the
	// folder of t.TempDir.
	dir, err := os.MkdirTemp("", "bv")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	l, err := net.Listen("unix", filepath.Join(dir, "s"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	p := newPhoneWithRecordsAt(t, false, l.Addr().String())
	p.svc.SetAndroidRepoOpener(func(context.Context, string) (androidapps.Repo, error) { return recordsRepo{phoneRepo{p.log}}, nil })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			line, _ := bufio.NewReader(conn).ReadBytes('\n')
			var call struct{ Verb, Kind, File string }
			_ = json.Unmarshal(line, &call)
			p.log.add("app " + call.Verb + " " + call.Kind)
			if call.Verb == "export" {
				_ = os.WriteFile(call.File, []byte("[{}]"), 0o600)
			}
			_, _ = conn.Write([]byte(`{"count":1}` + "\n"))
			_ = conn.Close()
		}
	}()
	return p
}

// recordsPlan stores a plan with the given fields and returns its id.
func (p phone) recordsPlan(t *testing.T, fields string) string {
	t.Helper()
	m := p.call(t, http.MethodPost, "/api/android/templates", `{"name":"x",`+fields+`}`)
	if m["ok"] != true {
		t.Fatalf("create: %v", m)
	}
	return m["template"].(map[string]any)["id"].(string)
}

func (p phone) restoreNewest(t *testing.T, pkg string) map[string]any {
	t.Helper()
	versions := p.call(t, http.MethodGet, "/api/android/apps/"+pkg+"/versions", "")["versions"].([]any)
	if len(versions) == 0 {
		t.Fatalf("no version of %s", pkg)
	}
	id := int(versions[0].(map[string]any)["id"].(float64))
	return p.call(t, http.MethodPost, fmt.Sprintf("/api/android/versions/%d/restore", id), "{}")
}

func TestWithoutRootTheAppHandsOverTheRecordsOfABackup(t *testing.T) {
	p := phoneWithoutRoot(t)
	if m := p.call(t, http.MethodPost, "/api/android/apps/backup", `{"records":["sms","calls","contacts","calendar"]}`); m["ok"] != true {
		t.Fatalf("start: %v", m)
	}
	if run := p.finish(t); run["total"].(float64) != 4 || len(run["errors"].([]any)) != 0 {
		t.Fatalf("run %v", run)
	}
	for _, part := range androidapps.RecordParts {
		if !p.ran("app export " + string(part)) {
			t.Errorf("no %s in %v", part, p.log.snapshot())
		}
	}
	if p.ran("/system/bin/") {
		t.Errorf("a system command ran without root: %v", p.log.snapshot())
	}
}

func TestWithoutRootAScheduleTakesTheCalendarAlong(t *testing.T) {
	p := phoneWithoutRoot(t)
	p.recordsPlan(t, `"records":["calendar"],"cadence":"daily 03:00"`)
	p.svc.AndroidScheduleTick(time.Now().AddDate(0, 0, 2))
	if run := p.finish(t); run["total"].(float64) != 1 || len(run["errors"].([]any)) != 0 || !p.ran("app export calendar") {
		t.Fatalf("run %v, commands %v", run, p.log.snapshot())
	}
}

func TestWithoutRootAPlanLeavesOutTheWifi(t *testing.T) {
	p := phoneWithoutRoot(t)
	id := p.recordsPlan(t, `"phone":true,"records":["sms"],"cadence":"off"`)
	if m := p.call(t, http.MethodPost, "/api/android/templates/"+id+"/run", "{}"); m["ok"] != true {
		t.Fatalf("run: %v", m)
	}
	if run := p.finish(t); run["total"].(float64) != 1 || !p.ran("app export sms") {
		t.Fatalf("run %v, commands %v", run, p.log.snapshot())
	}
}

func TestWithoutRootTheAppBringsTheRecordsBack(t *testing.T) {
	p := phoneWithoutRoot(t)
	p.call(t, http.MethodPost, "/api/android/apps/backup", `{"records":["calendar"]}`)
	p.finish(t)
	if m := p.restoreNewest(t, "calendar"); m["ok"] != true {
		t.Fatalf("restore: %v", m)
	}
	if run := p.finish(t); run["kind"] != "restore" || len(run["errors"].([]any)) != 0 || run["installs"].(float64) != 0 {
		t.Fatalf("run %v", run)
	}
	if !p.ran("app import calendar") || p.ran("/system/bin/") {
		t.Fatalf("commands %v", p.log.snapshot())
	}
}

func TestRecordsNeedRootWhereTheAppDoesNotHandThemOut(t *testing.T) {
	p := newPhone(t, false)
	if err := p.st.RecordAndroidAppBackup(store.AndroidAppBackup{Package: "calls", Part: "calls", SnapshotID: "snap", At: 1}); err != nil {
		t.Fatal(err)
	}
	id := p.recordsPlan(t, `"records":["contacts"],"cadence":"off"`)
	for name, m := range map[string]map[string]any{
		"backup":  p.call(t, http.MethodPost, "/api/android/apps/backup", `{"records":["sms"]}`),
		"restore": p.restoreNewest(t, "calls"),
		"plan":    p.call(t, http.MethodPost, "/api/android/templates/"+id+"/run", "{}"),
	} {
		if msg, _ := m["error"].(string); m["ok"] != false || !strings.Contains(msg, "root") {
			t.Errorf("%s: %v", name, m)
		}
	}
	if len(p.log.snapshot()) != 0 {
		t.Errorf("commands %v", p.log.snapshot())
	}
}

func TestTheStatusSaysWhetherRecordsCanBeBackedUp(t *testing.T) {
	for name, c := range map[string]struct {
		root   bool
		socket string
		want   bool
	}{
		"root":            {root: true, want: true},
		"the app":         {socket: "@org.example.vault.records", want: true},
		"neither of them": {},
	} {
		p := newPhoneWithRecordsAt(t, c.root, c.socket)
		if st := p.call(t, http.MethodGet, "/api/android/status", ""); st["records"] != c.want {
			t.Errorf("%s: %v", name, st)
		}
	}
}

func TestWithRootTheHelperReadsTheRecordsAlthoughTheAppCould(t *testing.T) {
	p := newPhoneWithRecordsAt(t, true, "@org.example.vault.records")
	p.svc.SetAndroidRunner(recordsRunner{phoneRunner{p.log}, `{"count":7}`})
	p.call(t, http.MethodPost, "/api/android/apps/backup", `{"records":["calendar"]}`)
	p.finish(t)
	if !p.ran("Records export calendar ") {
		t.Fatalf("commands %v", p.log.snapshot())
	}
}
