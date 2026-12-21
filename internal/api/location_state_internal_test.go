package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/errcode"
	"github.com/junkerderprovinz/bombvault/internal/locstate"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// containersFolder is the folder location the containers section writes to.
func containersFolder(t *testing.T, svc *Service) storageLocation {
	t.Helper()
	for _, loc := range locationsOf(t, svc, locationPath) {
		for _, sec := range loc.Sections {
			if sec.Domain == "containers" {
				return loc
			}
		}
	}
	t.Fatal("no folder location holds the containers")
	return storageLocation{}
}

func onlyLocation(t *testing.T, svc *Service, object string) storageLocation {
	t.Helper()
	locs := locationsOf(t, svc, object)
	if len(locs) != 1 {
		t.Fatalf("%d %s locations, want one", len(locs), object)
	}
	return locs[0]
}

func TestARemoteLocationThatOpensWithItsSignInIsConnected(t *testing.T) {
	svc, st, eng := newConnectionSvc(t, opensWithPassword("old"))
	restDestination(t, svc, st, "containers")
	loc := onlyLocation(t, svc, locationDestination)

	got, err := svc.CheckLocation(context.Background(), loc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != locstate.OK {
		t.Fatalf("got %+v, want connected", got)
	}
	if len(eng.probed) == 0 {
		t.Fatal("the repository was never opened")
	}
	shown := locationByID(t, svc, loc.ID)
	if shown.State == nil || shown.State.State != locstate.OK || shown.State.At == 0 {
		t.Fatalf("the list shows %+v, want the check with its time", shown.State)
	}
}

func TestARemoteLocationThatRefusesTheSignInSaysSo(t *testing.T) {
	svc, st, _ := newConnectionSvc(t, opensWithPassword("new"))
	restDestination(t, svc, st, "containers")
	loc := onlyLocation(t, svc, locationDestination)

	got, err := svc.CheckLocation(context.Background(), loc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != locstate.AuthFailed || got.Reason == "" {
		t.Fatalf("got %+v, want a refused sign-in with its reason", got)
	}
	if strings.Contains(got.Reason, ":old@") {
		t.Fatalf("the reason carries the password: %q", got.Reason)
	}
}

func TestALocationNobodyCheckedShowsNoState(t *testing.T) {
	svc, st, _ := newConnectionSvc(t, opensWithPassword("old"))
	restDestination(t, svc, st, "containers")
	if loc := onlyLocation(t, svc, locationDestination); loc.State != nil {
		t.Fatalf("an unchecked location shows %+v", loc.State)
	}
}

func TestCheckingAnUnknownLocationIsRefused(t *testing.T) {
	svc, _, _ := newConnectionSvc(t, opensWithPassword("old"))
	if _, err := svc.CheckLocation(context.Background(), "destination:gone"); !errors.Is(err, errNoSuchLocation) {
		t.Fatalf("got %v, want errNoSuchLocation", err)
	}
}

func localFolderSvc(t *testing.T) *Service {
	t.Helper()
	svc, st, _ := newConnectionSvc(t, func(string, []string) error {
		t.Error("restic was asked about a folder on this host")
		return nil
	})
	settings, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	svc.diskStat = func(string) (diskStatResult, error) { return diskStatResult{Free: 500 << 30, Total: 1 << 40}, nil }
	return svc
}

func TestAFolderOnThisHostIsCheckedWithoutOpeningIt(t *testing.T) {
	svc := localFolderSvc(t)
	if err := os.MkdirAll(filepath.Join(svc.cfg.HostMountRoot, "backups"), 0o750); err != nil {
		t.Fatal(err)
	}
	got, err := svc.CheckLocation(context.Background(), containersFolder(t, svc).ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != locstate.OK {
		t.Fatalf("got %+v, want connected", got)
	}
}

func TestAFolderThatIsGoneIsUnreachable(t *testing.T) {
	svc := localFolderSvc(t)
	got, err := svc.CheckLocation(context.Background(), containersFolder(t, svc).ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != locstate.Unreachable {
		t.Fatalf("got %+v, want unreachable", got)
	}
}

func TestAFolderOnAFullDiskIsFull(t *testing.T) {
	svc := localFolderSvc(t)
	if err := os.MkdirAll(filepath.Join(svc.cfg.HostMountRoot, "backups"), 0o750); err != nil {
		t.Fatal(err)
	}
	svc.diskStat = func(string) (diskStatResult, error) { return diskStatResult{Free: 1 << 20, Total: 1 << 40}, nil }
	got, err := svc.CheckLocation(context.Background(), containersFolder(t, svc).ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != locstate.Full || got.Code != errcode.DiskFull {
		t.Fatalf("got %+v, want full", got)
	}
}

func TestAnRcloneLocationIsAskedForItsRoomInsteadOfOpened(t *testing.T) {
	svc, st, _ := newConnectionSvc(t, func(string, []string) error {
		t.Error("the repository was opened although the remote answered")
		return nil
	})
	mustNamedRepo(t, st, store.OffsiteTarget{Name: "Drive", Repo: "rclone:gdrive:bombvault"})
	var asked string
	svc.rcloneAbout = func(_ context.Context, remote string) (aboutResult, error) {
		asked = remote
		total := int64(15 << 30)
		return aboutResult{Free: 10 << 30, Total: &total}, nil
	}
	got, err := svc.CheckLocation(context.Background(), onlyLocation(t, svc, locationRepo).ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != locstate.OK || asked != "gdrive:bombvault" {
		t.Fatalf("got %+v after asking %q", got, asked)
	}
}

func TestTheScheduleWaitsWhileABackupHoldsTheSection(t *testing.T) {
	svc, st, eng := newConnectionSvc(t, opensWithPassword("old"))
	svc.repoMu = map[string]*sync.Mutex{"containers": {}}
	restDestination(t, svc, st, "containers")

	unlock := svc.lockDomain("containers")
	svc.sweepLocations(context.Background())
	if len(eng.probed) != 0 {
		t.Fatal("the location was checked while a backup ran on it")
	}
	unlock()
	svc.sweepLocations(context.Background())
	if len(eng.probed) == 0 {
		t.Fatal("the location was not checked once the backup ended")
	}
}

func TestABackupOnASectionChecksItsLocationAgain(t *testing.T) {
	svc, st, eng := newConnectionSvc(t, opensWithPassword("old"))
	svc.repoMu = map[string]*sync.Mutex{"containers": {}}
	restDestination(t, svc, st, "containers")
	svc.sweepLocations(context.Background())
	before := len(eng.probed)

	svc.lockDomain("containers")()
	svc.sweepLocations(context.Background())
	if len(eng.probed) == before {
		t.Fatal("the location was not checked after the backup")
	}
}

func TestCheckNowAnswersWithTheState(t *testing.T) {
	svc, st, _ := newConnectionSvc(t, opensWithPassword("old"))
	restDestination(t, svc, st, "containers")
	loc := onlyLocation(t, svc, locationDestination)
	h := &Handler{svc: svc, store: st}

	req := httptest.NewRequest(http.MethodPost, "/api/storage/locations/"+loc.ID+"/check", nil)
	req.SetPathValue("id", loc.ID)
	w := httptest.NewRecorder()
	h.handleCheckStorageLocation(w, req)

	var body struct {
		OK    bool            `json:"ok"`
		State locstate.Result `json:"state"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !body.OK || body.State.State != locstate.OK || body.State.At == 0 {
		t.Fatalf("answered %s", w.Body.String())
	}
}
