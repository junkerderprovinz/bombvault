package api_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// recordsRunner answers for the helper that reads and writes messages, calls
// and contacts.
type recordsRunner struct{ phoneRunner }

func (r recordsRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	out, err := r.phoneRunner.Run(ctx, name, args...)
	if strings.HasSuffix(name, "app_process") {
		return "7\n", err
	}
	return out, err
}

func phoneWithRecords(t *testing.T) phone {
	t.Helper()
	p := newPhone(t, true)
	p.svc.SetAndroidRunner(recordsRunner{phoneRunner{p.log}})
	return p
}

func (p phone) ran(command string) bool {
	return slices.ContainsFunc(p.log.snapshot(), func(l string) bool { return strings.Contains(l, command) })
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

func TestUnknownRecordsAreRefused(t *testing.T) {
	p := phoneWithRecords(t)
	if m := p.call(t, http.MethodPost, "/api/android/apps/backup", `{"records":["calendar"]}`); m["ok"] != false {
		t.Fatalf("start: %v", m)
	}
	if m := p.call(t, http.MethodPost, "/api/android/templates", `{"name":"x","records":["calendar"],"cadence":"off"}`); m["ok"] != false {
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

func TestTheRecordsOfThePhoneAreNoRemovedApp(t *testing.T) {
	p := phoneWithRecords(t)
	p.call(t, http.MethodPost, "/api/android/apps/backup", `{"records":["sms"]}`)
	p.finish(t)
	if got := p.call(t, http.MethodGet, "/api/android/removed", ""); got["ok"] == true && len(got["apps"].([]any)) != 0 {
		t.Fatalf("removed %v", got)
	}
}
