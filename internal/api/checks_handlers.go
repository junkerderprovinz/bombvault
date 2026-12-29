package api

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

// itemChecks is what the item cards show about the checks of one item. Domain
// and name are the ones the anomaly list uses, so a card finds its row the
// same way it finds its findings.
type itemChecks struct {
	TargetID string           `json:"targetId"`
	Domain   string           `json:"domain"`
	Name     string           `json:"name"`
	Probe    *store.ItemProbe `json:"probe,omitempty"`
	// StartTest and StartTestBlocked are for containers only: the newest
	// start test, and why the container cannot be tested when it cannot.
	StartTest        *store.StartTest `json:"startTest,omitempty"`
	StartTestBlocked string           `json:"startTestBlocked,omitempty"`
}

// ItemChecks returns every item with the newest results of its checks.
func (s *Service) ItemChecks() ([]itemChecks, error) {
	refs, err := s.anomalyItemRefs()
	if err != nil {
		return nil, err
	}
	probes, err := s.store.LatestItemProbes()
	if err != nil {
		return nil, err
	}
	tests, err := s.store.LatestStartTests()
	if err != nil {
		return nil, err
	}
	sc, err := loadStartTestScope(s.store)
	if err != nil {
		return nil, err
	}
	blocked := make(map[string]string, len(sc.targets))
	for _, tg := range sc.targets {
		_, _, blocked[tg.ID] = s.startTestPlan(sc, tg)
	}
	out := []itemChecks{}
	for id, ref := range refs {
		row := itemChecks{TargetID: id, Domain: ref.Domain, Name: ref.Name, StartTestBlocked: blocked[id]}
		if p, ok := probes[id]; ok {
			row.Probe = &p
		}
		if t, ok := tests[id]; ok {
			row.StartTest = &t
		}
		out = append(out, row)
	}
	slices.SortFunc(out, func(a, b itemChecks) int { return strings.Compare(a.TargetID, b.TargetID) })
	return out, nil
}

// handleItemChecks answers GET /api/checks/items.
func (h *Handler) handleItemChecks(w http.ResponseWriter, _ *http.Request) {
	items, err := h.svc.ItemChecks()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"items": items}))
}

// drillPlan is what the settings say about the scheduled checks.
type drillPlan struct {
	on       bool
	schedule string
	percent  int
	offsite  bool
	start    bool
}

func drillPlanOf(s store.Settings) drillPlan {
	return drillPlan{s.DrillsEnabled, s.DrillsSchedule, s.DrillsSubsetPct, s.OffsiteDrillsEnabled, s.StartTestEnabled}
}

// handleDecideChecks answers POST /api/checks/decision, the question an
// installation from before the weekly check is asked once. Checks that were
// switched on since the page asked keep their plan.
func (h *Handler) handleDecideChecks(w http.ResponseWriter, r *http.Request) {
	var body struct {
		On bool `json:"on"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	s, err := h.store.MutateSettings(func(cur *store.Settings) error {
		cur.ChecksDecided = true
		if body.On && !cur.DrillsEnabled {
			cur.PlanChecks()
		}
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if err := h.scheduler.ReloadWithGates(s, h.dueGates()); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}

// handleProbeItem answers POST /api/checks/probe/{id}: a restore probe of the
// item's newest backup, run now.
func (h *Handler) handleProbeItem(w http.ResponseWriter, r *http.Request) {
	probe, err := h.svc.ProbeItem(r.Context(), r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusOK, checkRefusal(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"probe": probe}))
}

// handleStartTest answers POST /api/checks/starttest/{id}: a start test of the
// container, run now.
func (h *Handler) handleStartTest(w http.ResponseWriter, r *http.Request) {
	test, err := h.svc.RunStartTest(r.Context(), r.PathValue("id"))
	if err != nil {
		body := checkRefusal(err)
		var blocked startTestBlocked
		if errors.As(err, &blocked) {
			body["blocked"] = blocked.Code
		}
		writeJSON(w, http.StatusOK, body)
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"startTest": test}))
}

// checkRefusal is the envelope of a check that did not run. One refused while
// its section is busy names the section and what holds it, as a refused start
// does.
func checkRefusal(err error) map[string]any {
	if busyCode(err) != "" {
		return startRefusal(err)
	}
	return failEnvelope(err)
}
