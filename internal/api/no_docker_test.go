package api_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/schedule"
	"github.com/junkerderprovinz/bombvault/internal/spike"
	"github.com/junkerderprovinz/bombvault/internal/virshcli"
)

func TestPagesReadWithoutDockerLogNothingAboutIt(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir, DataRootSegments: []string{"appdata"}}
	st := newMemStore(t)
	enableEveryKind(t, st, nil)
	svc := api.NewService(cfg, st, dockercli.Absent{}, virshcli.Absent{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	sched := schedule.New(func(string) error { return nil }, st.ListTargets)
	h := api.NewHandler(cfg, st, dockercli.Absent{}, svc, sched, spike.DefaultProbes()).Router()
	out := captureLog(func() {
		for _, path := range []string{"/api/items", "/api/coverage", "/api/containers/plex"} {
			doJSON(t, h, http.MethodGet, path, "")
		}
	})
	if strings.Contains(out, dockercli.ErrNoDocker.Error()) {
		t.Fatalf("reading the pages logged the missing Docker:\n%s", out)
	}
}
