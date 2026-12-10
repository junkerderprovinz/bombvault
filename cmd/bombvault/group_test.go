package main

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/secret"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// memberProbe records how an instance takes part in its group.
type memberProbe struct {
	calls  []string
	routes http.Handler
}

func (p *memberProbe) StartNodeGroup() { p.calls = append(p.calls, "start node group") }
func (p *memberProbe) StartGroup()     { p.calls = append(p.calls, "start group") }
func (p *memberProbe) StopGroup()      { p.calls = append(p.calls, "stop group") }
func (p *memberProbe) OpenNodeLinks()  { p.calls = append(p.calls, "open node links") }
func (p *memberProbe) CloseNodeLinks() { p.calls = append(p.calls, "close node links") }
func (p *memberProbe) CloseHomeLink()  { p.calls = append(p.calls, "close home link") }
func (p *memberProbe) ServeNodeAPI(h http.Handler) {
	p.calls, p.routes = append(p.calls, "serve node api"), h
}

func (p *memberProbe) OpenNodeHome() error {
	p.calls = append(p.calls, "open node home")
	return nil
}

func (p *memberProbe) took() []string {
	out := p.calls
	p.calls = nil
	return out
}

func TestANodeTakesPartInItsGroupOnlyToBeAdoptedAndReachItsHome(t *testing.T) {
	p := &memberProbe{}
	routes := http.NotFoundHandler()

	leave := joinGroup(true, p, routes)
	if got, want := p.took(), []string{"serve node api", "start node group"}; !slices.Equal(got, want) {
		t.Errorf("joining = %v, want %v", got, want)
	}
	leave()
	if got, want := p.took(), []string{"stop group"}; !slices.Equal(got, want) {
		t.Errorf("leaving = %v, want %v", got, want)
	}
}

func TestAFullInstanceKeepsItsNodesAndAnswersTheHomeThatPlansIt(t *testing.T) {
	p := &memberProbe{}
	routes := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })

	leave := joinGroup(false, p, routes)
	if got, want := p.took(), []string{"serve node api", "start group", "open node links", "open node home"}; !slices.Equal(got, want) {
		t.Errorf("joining = %v, want %v", got, want)
	}
	w := httptest.NewRecorder()
	p.routes.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/runs", nil))
	if w.Code != http.StatusTeapot {
		t.Errorf("a home's request ran through other routes than the app's: %d", w.Code)
	}
	leave()
	if got, want := p.took(), []string{"close home link", "close node links", "stop group"}; !slices.Equal(got, want) {
		t.Errorf("leaving = %v, want %v", got, want)
	}
}

func TestAFullInstanceAHomePlansLeavesItsContainersAndFoldersToThatHome(t *testing.T) {
	for _, planned := range []bool{false, true} {
		st := memStore(t)
		settings, err := st.GetSettings()
		if err != nil {
			t.Fatal(err)
		}
		settings.ContainersEnabled, settings.ContainersSchedule = true, "30 2 * * *"
		settings.FilesEnabled, settings.FilesSchedule = true, "30 3 * * *"
		settings.CatchUpMissed = true
		if err := st.UpdateSettings(settings); err != nil {
			t.Fatal(err)
		}
		if err := st.RecordScheduleJobRun(store.ScheduleJobDomainPass("containers"), time.Now().Add(-72*time.Hour)); err != nil {
			t.Fatal(err)
		}
		if err := st.RecordScheduleJobRun(store.ScheduleJobDomainPass("files"), time.Now().Add(-72*time.Hour)); err != nil {
			t.Fatal(err)
		}
		appKey := strings.Repeat("a", 64)
		if planned {
			keyEnc, err := secret.Encrypt(appKey, []byte(strings.Repeat("d", 64)))
			if err != nil {
				t.Fatal(err)
			}
			if err := st.SetNodeLinkHome(store.NodeLink{HomeID: "home-1", KeyEnc: keyEnc, HomeKey: []byte{2}, RelayMode: "project"}); err != nil {
				t.Fatal(err)
			}
			if err := st.SetNodeLinkAdopted("home-1", 1); err != nil {
				t.Fatal(err)
			}
			if err := st.SetNodePlanner("home-1"); err != nil {
				t.Fatal(err)
			}
		}
		svc := api.NewService(config.Config{AppKey: appKey, DataDir: t.TempDir()}, st, nil, nil, nil)
		if svc.PlannedByHome() != planned {
			t.Fatalf("planned by home = %v, want %v", !planned, planned)
		}
		s := newScheduler(config.ModeFull, svc, st)

		var out bytes.Buffer
		was := log.Writer()
		log.SetOutput(&out)
		s.CatchUpMissed(time.Now())
		log.SetOutput(was)
		for _, domain := range []string{"containers", "files"} {
			skipped := strings.Contains(out.String(), "schedule: "+domain+" job skipped: a home plans this instance")
			if skipped != planned {
				t.Errorf("planned %v: the %s round skipped = %v\n%s", planned, domain, skipped, out.String())
			}
		}
	}
}
