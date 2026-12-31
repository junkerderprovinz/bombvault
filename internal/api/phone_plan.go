package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/group"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

const (
	// phonePlanCapability is named by an instance a phone can show its backups
	// to and fetch changes of its schedule and selection from.
	phonePlanCapability = "phone-plan"
	// phonePlanLimit is far above what a phone with a thousand apps reports.
	phonePlanLimit = 512 << 10
	// codePhonePlanMoved refuses a change made from an older state than the
	// phone last reported.
	codePhonePlanMoved = "phone-plan-moved"
)

var errPhonePlanMoved = errors.New("the phone has reported something newer since this page was opened")

// phonePlanSettings is everything about a phone's backups an instance may ask
// to change: when they run and what they hold. The phone checks each change
// against its own list of the same fields.
type phonePlanSettings struct {
	On           bool             `json:"on"`
	Cadence      string           `json:"cadence"`
	OnlyWifi     bool             `json:"onlyWifi"`
	OnlyCharging bool             `json:"onlyCharging"`
	MinBattery   int              `json:"minBattery"`
	Excluded     []string         `json:"excluded,omitzero"`
	Folders      []string         `json:"folders,omitzero"`
	Records      []string         `json:"records,omitzero"`
	Accounts     []string         `json:"accounts,omitzero"`
	Wifi         bool             `json:"wifi"`
	Plans        []phoneExtraPlan `json:"plans,omitzero"`
}

// phoneExtraPlan is when one of the phone's further plans runs, under the
// conditions of the main one.
type phoneExtraPlan struct {
	ID      string `json:"id"`
	Cadence string `json:"cadence"`
}

// phonePlanChoices is what the phone offers to choose from.
type phonePlanChoices struct {
	Apps []struct {
		Package string `json:"package"`
		Label   string `json:"label"`
	} `json:"apps,omitzero"`
	Folders  []string `json:"folders,omitzero"`
	Records  []string `json:"records,omitzero"`
	Accounts []string `json:"accounts,omitzero"`
	Wifi     bool     `json:"wifi"`
	Plans    []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"plans,omitzero"`
}

// phonePlanReport is what a phone says about its backups. State names the
// settings it was made from. Needs lists what is switched on but waits for
// Android's permission.
type phonePlanReport struct {
	State    string            `json:"state"`
	Settings phonePlanSettings `json:"settings"`
	Choices  phonePlanChoices  `json:"choices"`
	Needs    []string          `json:"needs,omitzero"`
}

// phonePlanWanted is a change that waits for the phone. State is the one the
// change was made from, and a phone that has moved on since refuses it.
type phonePlanWanted struct {
	ID       string            `json:"id"`
	At       int64             `json:"at"`
	State    string            `json:"state"`
	Settings phonePlanSettings `json:"settings"`
}

// phonePlanOutcome is what became of the change ID on the phone, with the
// phone's reason where it refused.
type phonePlanOutcome struct {
	ID     string `json:"id"`
	Result string `json:"result"`
	Reason string `json:"reason,omitempty"`
	At     int64  `json:"at"`
}

// handlePeerPhonePlan takes what a phone of the group reports about its
// backups and hands it the change that waits for it. A phone that does not
// agree to changes says so once, and nothing about it is kept.
// POST /api/group/peer/phone-plan
func (s *Service) handlePeerPhonePlan(w http.ResponseWriter, r *http.Request) {
	sender, ok := group.SenderOf(r.Context())
	if !ok || sender.Kind != group.KindPhone {
		writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "only a phone of the group may ask"})
		return
	}
	if !s.admitPhone(w, sender.ID) {
		return
	}
	var body struct {
		phonePlanReport
		Allowed bool              `json:"allowed"`
		Outcome *phonePlanOutcome `json:"outcome"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, phonePlanLimit)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "malformed report"})
		return
	}
	if !body.Allowed {
		if err := s.store.DropPhonePlan(sender.ID); err != nil {
			writeJSON(w, http.StatusInternalServerError, failEnvelope(err))
			return
		}
		writeJSON(w, http.StatusOK, okEnvelope(nil))
		return
	}
	wanted, err := s.takePhoneReport(sender.ID, body.phonePlanReport, body.Outcome)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"wanted": wanted}))
}

// takePhoneReport keeps report and returns the change that still waits after
// outcome settled the one it names.
func (s *Service) takePhoneReport(memberID string, report phonePlanReport, outcome *phonePlanOutcome) (*phonePlanWanted, error) {
	var wanted *phonePlanWanted
	err := s.store.MutatePhonePlan(memberID, func(p *store.PhonePlan) error {
		raw, err := json.Marshal(report)
		if err != nil {
			return err
		}
		p.Report, p.ReportedAt = string(raw), time.Now().Unix()
		if wanted, err = decodeKept[phonePlanWanted](p.Wanted); err != nil {
			return err
		}
		if wanted == nil || outcome == nil || outcome.ID != wanted.ID {
			return nil
		}
		outcome.At = p.ReportedAt
		if raw, err = json.Marshal(outcome); err != nil {
			return err
		}
		p.Outcome, p.Wanted, wanted = string(raw), "", nil
		return nil
	})
	return wanted, err
}

// decodeKept reads a JSON column that is empty while it holds nothing.
func decodeKept[T any](raw string) (*T, error) {
	if raw == "" {
		return nil, nil
	}
	v := new(T)
	return v, json.Unmarshal([]byte(raw), v)
}

// handleMemberPhonePlan returns what a phone backs up, with the change that
// waits for it and what became of the last one. The plan is null while the
// phone lets nobody change it from here.
// GET /api/group/members/{id}/phone-plan
func (h *Handler) handleMemberPhonePlan(w http.ResponseWriter, r *http.Request) {
	kept, found, err := h.store.PhonePlan(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if !found {
		writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"plan": nil}))
		return
	}
	var plan struct {
		phonePlanReport
		ReportedAt int64             `json:"reportedAt"`
		Wanted     *phonePlanWanted  `json:"wanted"`
		Outcome    *phonePlanOutcome `json:"outcome"`
	}
	plan.ReportedAt = kept.ReportedAt
	err = json.Unmarshal([]byte(kept.Report), &plan.phonePlanReport)
	if err == nil {
		plan.Wanted, err = decodeKept[phonePlanWanted](kept.Wanted)
	}
	if err == nil {
		plan.Outcome, err = decodeKept[phonePlanOutcome](kept.Outcome)
	}
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"plan": plan}))
}

// handleWantPhonePlan keeps a change for the phone to fetch, in place of one
// that still waits. PUT /api/group/members/{id}/phone-plan
func (h *Handler) handleWantPhonePlan(w http.ResponseWriter, r *http.Request) {
	var body struct {
		State    string            `json:"state"`
		Settings phonePlanSettings `json:"settings"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	id, err := randomHex(16)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	err = h.store.MutatePhonePlan(r.PathValue("id"), func(p *store.PhonePlan) error {
		report, err := decodeKept[phonePlanReport](p.Report)
		if err != nil {
			return err
		}
		if report == nil || report.State != body.State {
			return errPhonePlanMoved
		}
		raw, err := json.Marshal(phonePlanWanted{ID: id, At: time.Now().Unix(), State: body.State, Settings: body.Settings})
		p.Wanted, p.Outcome = string(raw), ""
		return err
	})
	if errors.Is(err, errPhonePlanMoved) {
		writeJSON(w, http.StatusConflict, codedFailEnvelope(errPhonePlanMoved, codePhonePlanMoved))
		return
	}
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}

// handleWithdrawPhonePlan takes back a change the phone has not fetched yet.
// DELETE /api/group/members/{id}/phone-plan
func (h *Handler) handleWithdrawPhonePlan(w http.ResponseWriter, r *http.Request) {
	_, found, err := h.store.PhonePlan(r.PathValue("id"))
	if err == nil && found {
		err = h.store.MutatePhonePlan(r.PathValue("id"), func(p *store.PhonePlan) error {
			p.Wanted = ""
			return nil
		})
	}
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}
