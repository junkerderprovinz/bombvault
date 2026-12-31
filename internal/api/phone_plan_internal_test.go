package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/group"
	"github.com/junkerderprovinz/bombvault/internal/keydeposit"
)

const phoneSettings = `{"on":true,"cadence":"daily 02:30","onlyWifi":true,"onlyCharging":true,"minBattery":30,
	"excluded":["org.example.game"],"folders":["DCIM"],"records":["sms"],"accounts":[],"wifi":true,"plans":[]}`

const phoneReport = `{"allowed":true,"state":"s1","settings":` + phoneSettings + `,
	"choices":{"apps":[{"package":"org.example.game","label":"Game"}],"folders":["DCIM","Music"],"records":["sms","calls"],"accounts":["contacts"],"wifi":true,"plans":[]},
	"needs":["calls"]}`

type phonePlanAnswer struct {
	OK     bool             `json:"ok"`
	Wanted *phonePlanWanted `json:"wanted"`
}

func reportPhonePlan(t *testing.T, in *instance, sender, kind, body string) (int, phonePlanAnswer) {
	t.Helper()
	status, raw := in.svc.callPeer(context.Background(), peerCall{Method: http.MethodPost, Path: "/api/group/peer/phone-plan", Body: []byte(body), Sender: sender, Kind: kind})
	var out phonePlanAnswer
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("status %d: %s", status, raw)
	}
	return status, out
}

func planOf(t *testing.T, in *instance, id string) map[string]any {
	t.Helper()
	status, out := in.do(t, http.MethodGet, "/api/group/members/"+id+"/phone-plan", nil)
	if status != http.StatusOK || out["ok"] != true {
		t.Fatalf("status %d: %v", status, out)
	}
	plan, _ := out["plan"].(map[string]any)
	return plan
}

func wantPhonePlan(t *testing.T, in *instance, id, state, settings string) (int, map[string]any) {
	t.Helper()
	return in.do(t, http.MethodPut, "/api/group/members/"+id+"/phone-plan", map[string]any{"state": state, "settings": json.RawMessage(settings)})
}

// reportWith is phoneReport with extra fields in front.
func reportWith(extra string) string {
	return strings.Replace(phoneReport, `{"allowed":true`, `{"allowed":true,`+extra, 1)
}

// reportingPhone is an instance with a listed phone that has reported once.
func reportingPhone(t *testing.T) *instance {
	t.Helper()
	in := newInstance(t, "tower", strings.Repeat("a1", 32))
	listPhone(t, in, "phone", true)
	if status, out := reportPhonePlan(t, in, "phone", group.KindPhone, phoneReport); status != http.StatusOK || !out.OK || out.Wanted != nil {
		t.Fatalf("first report: %d %+v", status, out)
	}
	return in
}

func TestAPhoneShowsWhatItBacksUpOnceItReports(t *testing.T) {
	in := newInstance(t, "tower", strings.Repeat("a1", 32))
	listPhone(t, in, "phone", true)
	if plan := planOf(t, in, "phone"); plan != nil {
		t.Fatalf("before the first report: %v", plan)
	}
	reportPhonePlan(t, in, "phone", group.KindPhone, phoneReport)
	plan := planOf(t, in, "phone")
	if at, _ := plan["reportedAt"].(float64); plan["state"] != "s1" || plan["wanted"] != nil || plan["outcome"] != nil || at == 0 {
		t.Fatalf("plan = %v", plan)
	}
	if settings, _ := plan["settings"].(map[string]any); settings["cadence"] != "daily 02:30" {
		t.Fatalf("settings = %v", settings)
	}
	if needs, _ := plan["needs"].([]any); len(needs) != 1 || needs[0] != "calls" {
		t.Fatalf("needs = %v", needs)
	}
}

func TestOnlyAListedPhoneMayReport(t *testing.T) {
	in := newInstance(t, "tower", strings.Repeat("a1", 32))
	listPhone(t, in, "phone", true)
	listPhone(t, in, "off", false)
	for _, c := range []struct{ sender, kind string }{
		{"stranger", group.KindPhone},
		{"off", group.KindPhone},
		{"phone", ""},
	} {
		if status, out := reportPhonePlan(t, in, c.sender, c.kind, phoneReport); status != http.StatusForbidden || out.OK {
			t.Errorf("%+v: status %d", c, status)
		}
		if _, found, err := in.st.PhonePlan(c.sender); err != nil || found {
			t.Errorf("%+v: kept a report, %v", c, err)
		}
	}
}

func TestThePhoneFetchesAChangeUntilItSaysWhatBecameOfIt(t *testing.T) {
	in := reportingPhone(t)
	changed := strings.Replace(phoneSettings, "daily 02:30", "weekly Sun 04:00", 1)
	if status, out := wantPhonePlan(t, in, "phone", "s1", changed); status != http.StatusOK || out["ok"] != true {
		t.Fatalf("save: %d %v", status, out)
	}
	if plan := planOf(t, in, "phone"); plan["wanted"] == nil {
		t.Fatal("the page does not show the change as waiting")
	}

	_, first := reportPhonePlan(t, in, "phone", group.KindPhone, phoneReport)
	_, again := reportPhonePlan(t, in, "phone", group.KindPhone, phoneReport)
	if first.Wanted == nil || again.Wanted == nil || first.Wanted.ID != again.Wanted.ID {
		t.Fatalf("wanted = %+v, then %+v", first.Wanted, again.Wanted)
	}
	if first.Wanted.State != "s1" || first.Wanted.Settings.Cadence != "weekly Sun 04:00" {
		t.Fatalf("wanted = %+v", first.Wanted)
	}

	taken := strings.Replace(reportWith(`"outcome":{"id":"`+first.Wanted.ID+`","result":"taken"}`), `"s1"`, `"s2"`, 1)
	if _, out := reportPhonePlan(t, in, "phone", group.KindPhone, taken); out.Wanted != nil {
		t.Fatalf("a settled change is handed out again: %+v", out.Wanted)
	}
	plan := planOf(t, in, "phone")
	outcome, _ := plan["outcome"].(map[string]any)
	if at, _ := outcome["at"].(float64); plan["wanted"] != nil || outcome["result"] != "taken" || at == 0 {
		t.Fatalf("plan = %v", plan)
	}
	reportPhonePlan(t, in, "phone", group.KindPhone, strings.Replace(phoneReport, `"s1"`, `"s2"`, 1))
	if plan := planOf(t, in, "phone"); plan["outcome"] == nil {
		t.Fatal("the next report wiped what became of the change")
	}
}

func TestARefusedChangeIsShownWithItsReason(t *testing.T) {
	in := reportingPhone(t)
	wantPhonePlan(t, in, "phone", "s1", phoneSettings)
	_, out := reportPhonePlan(t, in, "phone", group.KindPhone, phoneReport)
	if out.Wanted == nil {
		t.Fatal("nothing to refuse")
	}
	reportPhonePlan(t, in, "phone", group.KindPhone, reportWith(`"outcome":{"id":"`+out.Wanted.ID+`","result":"refused","reason":"changed"}`))
	plan := planOf(t, in, "phone")
	if outcome, _ := plan["outcome"].(map[string]any); plan["wanted"] != nil || outcome["result"] != "refused" || outcome["reason"] != "changed" {
		t.Fatalf("plan = %v", plan)
	}
}

func TestAnAnswerToAnEarlierChangeLeavesTheNewerOneWaiting(t *testing.T) {
	in := reportingPhone(t)
	wantPhonePlan(t, in, "phone", "s1", phoneSettings)
	_, first := reportPhonePlan(t, in, "phone", group.KindPhone, phoneReport)
	wantPhonePlan(t, in, "phone", "s1", strings.Replace(phoneSettings, `"minBattery":30`, `"minBattery":50`, 1))
	if first.Wanted == nil {
		t.Fatal("the first change was not handed out")
	}
	_, out := reportPhonePlan(t, in, "phone", group.KindPhone, reportWith(`"outcome":{"id":"`+first.Wanted.ID+`","result":"taken"}`))
	if out.Wanted == nil || out.Wanted.ID == first.Wanted.ID || out.Wanted.Settings.MinBattery != 50 {
		t.Fatalf("wanted = %+v", out.Wanted)
	}
}

func TestAChangeNeedsTheStateThePhoneLastReported(t *testing.T) {
	in := reportingPhone(t)
	if status, out := wantPhonePlan(t, in, "phone", "s0", phoneSettings); status != http.StatusConflict || out["code"] != codePhonePlanMoved {
		t.Fatalf("status %d: %v", status, out)
	}
	if status, out := wantPhonePlan(t, in, "stranger", "s1", phoneSettings); status != http.StatusConflict || out["ok"] == true {
		t.Fatalf("a phone that never reported: %d %v", status, out)
	}
	if _, found, err := in.st.PhonePlan("stranger"); err != nil || found {
		t.Fatalf("a save made a plan for a phone that never reported: %v", err)
	}
	if plan := planOf(t, in, "phone"); plan["wanted"] != nil {
		t.Fatalf("a refused save is waiting: %v", plan["wanted"])
	}
}

func TestAChangeCarriesNothingButScheduleAndSelection(t *testing.T) {
	in := reportingPhone(t)
	for _, extra := range []string{`"keep":1`, `"password":"x"`, `"repo":"r"`, `"cleanup":true`} {
		settings := strings.Replace(phoneSettings, `{"on":true`, `{"on":true,`+extra, 1)
		if _, out := wantPhonePlan(t, in, "phone", "s1", settings); out["ok"] == true {
			t.Errorf("%s was taken", extra)
		}
	}
	if plan := planOf(t, in, "phone"); plan["wanted"] != nil {
		t.Fatalf("wanted = %v", plan["wanted"])
	}
}

func TestAWaitingChangeCanBeWithdrawn(t *testing.T) {
	in := reportingPhone(t)
	wantPhonePlan(t, in, "phone", "s1", phoneSettings)
	if status, out := in.do(t, http.MethodDelete, "/api/group/members/phone/phone-plan", nil); status != http.StatusOK || out["ok"] != true {
		t.Fatalf("withdraw: %d %v", status, out)
	}
	if _, out := reportPhonePlan(t, in, "phone", group.KindPhone, phoneReport); out.Wanted != nil {
		t.Fatalf("wanted = %+v", out.Wanted)
	}
}

func TestAPhoneThatStopsAgreeingTakesItsPlanAndTheWaitingChangeAlong(t *testing.T) {
	in := reportingPhone(t)
	wantPhonePlan(t, in, "phone", "s1", phoneSettings)
	if status, out := reportPhonePlan(t, in, "phone", group.KindPhone, `{"allowed":false}`); status != http.StatusOK || !out.OK || out.Wanted != nil {
		t.Fatalf("status %d: %+v", status, out)
	}
	if plan := planOf(t, in, "phone"); plan != nil {
		t.Fatalf("plan = %v", plan)
	}
	if _, out := reportPhonePlan(t, in, "phone", group.KindPhone, phoneReport); out.Wanted != nil {
		t.Fatalf("agreeing again brings the old change back: %+v", out.Wanted)
	}
}

func TestRemovingAPhonesCardDropsItsPlan(t *testing.T) {
	in := reportingPhone(t)
	if _, out := in.do(t, http.MethodDelete, "/api/group/members/phone", nil); out["ok"] != true {
		t.Fatalf("remove: %v", out)
	}
	if _, found, err := in.st.PhonePlan("phone"); err != nil || found {
		t.Fatalf("found %v, %v", found, err)
	}
}

func TestAPhoneThatLeavesTheGroupTakesItsPlanAlong(t *testing.T) {
	tower := newInstance(t, "tower", strings.Repeat("a1", 32))
	attic := newInstance(t, "attic", strings.Repeat("b2", 32))
	phrase, relayURL := groupOf(t, tower, attic)
	ph := joinPhone(t, relayURL, phrase, attic)
	if !listsMember(t, attic, ph.id) {
		t.Fatal("the phone has no row")
	}
	if _, raw := ph.ask(attic.id(t), ph.id, "/api/group/peer/phone-plan", []byte(phoneReport)); !strings.Contains(string(raw), `"ok":true`) {
		t.Fatalf("report: %s", raw)
	}
	if _, found, err := attic.st.PhonePlan(ph.id); err != nil || !found {
		t.Fatalf("the report was not kept: %v", err)
	}
	body, err := json.Marshal(ph.signed(ph.seed, attic, keydeposit.ProofLeave, nil))
	if err != nil {
		t.Fatal(err)
	}
	ph.ask(attic.id(t), ph.id, "/api/group/peer/leave", body)
	if _, found, err := attic.st.PhonePlan(ph.id); err != nil || found {
		t.Fatalf("found %v, %v", found, err)
	}
}

func TestTheStatusTellsAPhoneThatItsPlanCanBeChangedHere(t *testing.T) {
	if !slices.Contains(peerCapabilities, phonePlanCapability) {
		t.Fatalf("capabilities = %v", peerCapabilities)
	}
}

func TestAnOversizedReportIsRefused(t *testing.T) {
	in := newInstance(t, "tower", strings.Repeat("a1", 32))
	listPhone(t, in, "phone", true)
	big := strings.Replace(phoneReport, `"label":"Game"`, `"label":"`+strings.Repeat("x", phonePlanLimit)+`"`, 1)
	if status, out := reportPhonePlan(t, in, "phone", group.KindPhone, big); status != http.StatusBadRequest || out.OK {
		t.Fatalf("status %d", status)
	}
	if _, found, err := in.st.PhonePlan("phone"); err != nil || found {
		t.Fatalf("the report was kept, %v", err)
	}
}
