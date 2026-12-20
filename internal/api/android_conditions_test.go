package api_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func (p phone) writeDeviceState(t *testing.T, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(p.dir, "android", "conditions.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func deviceState(charging bool, at time.Time) string {
	return fmt.Sprintf(`{"charging":%v,"unmetered":true,"battery":80,"idle":true,"at":%d}`, charging, at.UnixMilli())
}

func (p phone) scheduled(t *testing.T, conditions string) {
	t.Helper()
	body := `{"name":"Nightly","select":{"user":true},"parts":["apk"],"cadence":"daily 04:00","conditions":` + conditions + `}`
	if m := p.call(t, http.MethodPost, "/api/android/templates", body); m["ok"] != true {
		t.Fatalf("create: %v", m)
	}
}

func (p phone) backedUp() bool {
	for _, l := range p.log.snapshot() {
		if strings.HasPrefix(l, "backup ") {
			return true
		}
	}
	return false
}

func TestADueRunWaitsWhileAConditionIsNotMet(t *testing.T) {
	p := newPhone(t, true)
	p.scheduled(t, `{"charging":true}`)
	now := time.Now().AddDate(0, 0, 1)
	p.writeDeviceState(t, deviceState(false, now))
	p.svc.AndroidScheduleTick(now)
	time.Sleep(100 * time.Millisecond)
	if p.backedUp() {
		t.Fatalf("ran while the phone was not charging: %v", p.log.snapshot())
	}
}

func TestADueRunStartsOnceTheConditionsHold(t *testing.T) {
	p := newPhone(t, true)
	p.scheduled(t, `{"charging":true,"unmeteredWifi":true,"minBattery":50}`)
	now := time.Now().AddDate(0, 0, 1)
	p.writeDeviceState(t, deviceState(false, now))
	p.svc.AndroidScheduleTick(now)
	p.writeDeviceState(t, deviceState(true, now))
	p.svc.AndroidScheduleTick(now.Add(time.Minute))
	run := p.finish(t)
	if run["total"].(float64) != 1 || !p.backedUp() {
		t.Fatalf("run = %v, commands %v", run, p.log.snapshot())
	}
}

func TestADueRunWithConditionsDoesNotStartWithoutOrWithAStaleDeviceState(t *testing.T) {
	p := newPhone(t, true)
	p.scheduled(t, `{"idle":true}`)
	now := time.Now().AddDate(0, 0, 1)
	p.svc.AndroidScheduleTick(now)
	p.writeDeviceState(t, deviceState(true, now.Add(-time.Hour)))
	p.svc.AndroidScheduleTick(now)
	time.Sleep(100 * time.Millisecond)
	if p.backedUp() {
		t.Fatalf("ran on an unknown device state: %v", p.log.snapshot())
	}
}

func TestADueRunWithoutConditionsIgnoresTheDeviceState(t *testing.T) {
	p := newPhone(t, true)
	p.scheduled(t, `{}`)
	p.svc.AndroidScheduleTick(time.Now().AddDate(0, 0, 1))
	p.finish(t)
	if !p.backedUp() {
		t.Fatalf("nothing ran: %v", p.log.snapshot())
	}
}

func TestTheConditionsOfATemplateAreSavedAndANonsenseBatteryLevelIsRefused(t *testing.T) {
	p := newPhone(t, true)
	p.scheduled(t, `{"idle":true,"minBattery":40}`)
	list := p.call(t, http.MethodGet, "/api/android/templates", "")["templates"].([]any)
	got := list[len(list)-1].(map[string]any)["conditions"].(map[string]any)
	if got["idle"] != true || got["minBattery"].(float64) != 40 {
		t.Fatalf("conditions = %v", got)
	}
	bad := `{"name":"Bad","select":{"user":true},"parts":["apk"],"conditions":{"minBattery":150}}`
	if m := p.call(t, http.MethodPost, "/api/android/templates", bad); m["ok"] != false {
		t.Fatalf("accepted %v", m)
	}
}
