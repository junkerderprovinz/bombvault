package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/parleyport/kit/fortress"
	"github.com/junkerderprovinz/parleyport/kit/group"
	"github.com/junkerderprovinz/parleyport/kit/lan"
	kitmember "github.com/junkerderprovinz/parleyport/kit/member"
	"github.com/junkerderprovinz/parleyport/kit/status"

	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// fakeImporter is a fortress with KnightLoader in knightLoaderContainer, which
// takes its backup back.
type fakeImporter struct {
	members  []fortress.Member
	reported map[string]string
	to       []string
	body     []byte
	n        int64
	fail     error
}

func newFakeImporter() *fakeImporter {
	return &fakeImporter{
		members: []fortress.Member{
			{ID: "t1", App: fortress.App{ID: "towertorch"}, Direct: true, Actions: []string{fortress.ImportAction}},
			{ID: "k1", App: fortress.App{ID: "knightloader", Name: "KnightLoader"}, Direct: true,
				Actions: []string{fortress.ExportAction, fortress.ImportAction}},
		},
		reported: map[string]string{"t1": "", "k1": knightLoaderContainer[:12]},
	}
}

func (f *fakeImporter) Members() []fortress.Member { return f.members }

func (f *fakeImporter) Status(_ context.Context, id, _ string) (status.Report, error) {
	return status.Report{Instance: status.Instance{Container: f.reported[id]}}, nil
}

func (f *fakeImporter) Import(_ context.Context, id string, backup io.Reader, n int64) error {
	f.to = append(f.to, id)
	if f.fail != nil {
		return f.fail
	}
	b, err := io.ReadAll(backup)
	f.body, f.n = b, n
	return err
}

// appContainerDocker answers for one running container.
type appContainerDocker struct {
	*placementDocker
	id      string
	running bool
}

func (d *appContainerDocker) Inspect(context.Context, string) (model.Inspect, error) {
	return model.Inspect{ID: d.id, Running: d.running}, nil
}

// appImportFixture is appExportFixture with the container running and restic
// telling the size of the app backup.
func appImportFixture(t *testing.T) (*placementFixture, *appExportEngine, *fakeImporter) {
	t.Helper()
	f, eng := appExportFixture(t)
	f.svc.docker = &appContainerDocker{placementDocker: f.dock, id: knightLoaderContainer, running: true}
	f.eng.files = map[string][]restic.FileEntry{"e1e1e1e1": {
		{Path: "/appexport", Type: "dir"},
		{Path: "/appexport/knightloader/knightloader", Type: "file", Size: int64(len(zipBackup))},
	}}
	return f, eng, newFakeImporter()
}

func importCode(err error) string {
	var refused *appImportRefusal
	if errors.As(err, &refused) {
		return refused.code
	}
	return ""
}

func TestTheOwnBackupGoesBackToTheAppInTheContainer(t *testing.T) {
	f, eng, im := appImportFixture(t)

	if err := f.svc.importAppExportTo(context.Background(), im, "knightloader", "local", "e1e1e1e1"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(im.to, []string{"k1"}) || !bytes.Equal(im.body, zipBackup) || im.n != int64(len(zipBackup)) {
		t.Fatalf("handed %v %d bytes announced as %d, want KnightLoader its backup", im.to, len(im.body), im.n)
	}
	if want := []string{"e1e1e1e1 /appexport/knightloader/knightloader"}; !slices.Equal(eng.dumped, want) {
		t.Fatalf("streamed %v, want %v", eng.dumped, want)
	}
}

// containerSource is the status of an app that says which container it is in.
type containerSource struct{ iconSource }

func (containerSource) Report(context.Context, string) (status.Report, error) {
	return status.Report{
		Contract: status.Contract, App: status.App{ID: "knightloader", Name: "KnightLoader", Version: "2.1.0"},
		Instance: status.Instance{Container: knightLoaderContainer[:12]},
	}, nil
}

// fortressWithKnightLoader opens a fortress of BombVault and a KnightLoader
// that hands take the backup it gets, both on one network, and returns
// KnightLoader's end of it.
func fortressWithKnightLoader(t *testing.T, f *placementFixture, take func([]byte)) *fortress.Fortress {
	t.Helper()
	sec := bytes.Repeat([]byte{7}, 16)
	open := func(cfg fortress.Config) (*fortress.Fortress, *lan.Service, lan.Peer) {
		ident, err := kitmember.NewIdentity(kitmember.KindInstance)
		if err != nil {
			t.Fatal(err)
		}
		mux := http.NewServeMux()
		srv := httptest.NewServer(mux)
		t.Cleanup(srv.Close)
		nearby := lan.New(lan.Config{})
		t.Cleanup(func() { _ = nearby.Close() })
		cfg.Secret, cfg.Identity, cfg.Relay, cfg.Store, cfg.LAN = sec, ident, group.RelayOff, &heldState{}, nearby
		cfg.Self = group.Self{Name: cfg.App.ID, Deployment: "container", DirectURL: srv.URL}
		fo, err := fortress.Open(cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = fo.Close() })
		mux.Handle(group.DirectPath, fo.DirectHandler())
		return fo, nearby, announcedUnder(fortress.Domain, sec, lan.Peer{ID: ident.ID(), Name: cfg.App.ID, URL: srv.URL, Deployment: "container"})
	}
	bv, bvNearby, bvPeer := open(f.svc.fortressConfig(fortress.Config{}, nil))
	kl, klNearby, klPeer := open(fortress.Config{
		App:    fortress.App{ID: "knightloader", Name: "KnightLoader", Version: "2.1.0"},
		Status: containerSource{},
		Import: func(_ context.Context, _ fortress.Caller, backup io.Reader, _ int64) error {
			b, err := io.ReadAll(backup)
			take(b)
			return err
		},
	})
	bvNearby.Observe(klPeer)
	klNearby.Observe(bvPeer)
	f.svc.house.mu.Lock()
	f.svc.house.f = bv
	f.svc.house.mu.Unlock()
	waitLong(t, "BombVault and KnightLoader to know what the other does", func() bool {
		known := func(p fortress.Permission) bool {
			return p.From == "bombvault" && p.To == "knightloader" && p.Action == fortress.ImportAction
		}
		return slices.ContainsFunc(bv.Permissions(), known) && slices.ContainsFunc(kl.Permissions(), known)
	})
	return kl
}

func TestABackupGoesBackOnlyOnceTheAppAllowsItThere(t *testing.T) {
	f, _, _ := appImportFixture(t)
	taken := make(chan []byte, 1)
	kl := fortressWithKnightLoader(t, f, func(b []byte) { taken <- b })
	offered := func() bool {
		tl, err := f.svc.Timeline(context.Background(), "containers", "knightloader")
		if err != nil {
			t.Fatal(err)
		}
		return tl.Rows[1].AppExport.GiveBack
	}
	giveBack := func() map[string]any {
		return f.do(http.MethodPost, "/api/containers/knightloader/appexports/e1e1e1e1/import", map[string]any{})
	}

	if offered() {
		t.Fatal("the backup is offered back before KnightLoader allows it")
	}
	out := giveBack()
	if msg, _ := out["error"].(string); out["code"] != appImportPermissionOff || !strings.Contains(msg, "switched on in knightloader") {
		t.Fatalf("answered %v, want a refusal that sends to KnightLoader", out)
	}
	if len(taken) != 0 {
		t.Fatal("KnightLoader took a backup it does not allow")
	}

	if err := kl.SetPermission("bombvault", "knightloader", fortress.ImportAction, true); err != nil {
		t.Fatal(err)
	}
	waitLong(t, "the backup to be offered back", offered)
	_, rows, err := f.svc.TimelinePlace(context.Background(), "containers", "knightloader", "local")
	if err != nil {
		t.Fatal(err)
	}
	if !rows[1].AppExport.GiveBack {
		t.Fatal("reading its place alone does not offer the backup back")
	}
	if out := giveBack(); out["ok"] != true {
		t.Fatalf("answered %v once KnightLoader allows it", out)
	}
	if got := <-taken; !bytes.Equal(got, zipBackup) {
		t.Fatalf("KnightLoader took %q", got)
	}
}

func TestABackupGoesBackOnlyToItsOwnAppOnThisNetwork(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*placementFixture, *fakeImporter)
		want  string
	}{
		{"an app reached through the relay alone", func(_ *placementFixture, im *fakeImporter) { im.members[1].Direct = false }, appImportRelay},
		{"an app that takes no backups", func(_ *placementFixture, im *fakeImporter) { im.members[1].Actions = []string{fortress.ExportAction} }, appImportNoApp},
		{"another app in the container", func(_ *placementFixture, im *fakeImporter) { im.members[1].App.ID = "arrowloop" }, appImportOtherApp},
		{"a container that is stopped", func(f *placementFixture, _ *fakeImporter) { f.svc.docker.(*appContainerDocker).running = false }, appImportNotRunning},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, eng, im := appImportFixture(t)
			tc.setup(f, im)
			err := f.svc.importAppExportTo(context.Background(), im, "knightloader", "local", "e1e1e1e1")
			if got := importCode(err); got != tc.want {
				t.Fatalf("refused with %q (%v), want %q", got, err, tc.want)
			}
			if len(im.to) != 0 || len(eng.dumped) != 0 {
				t.Fatalf("handed %v and streamed %v", im.to, eng.dumped)
			}
		})
	}
}

func TestTheAppsRefusalComesBackAsItsReason(t *testing.T) {
	for _, tc := range []struct {
		fail error
		want string
	}{
		{&fortress.Refusal{Status: 409, Code: "busy"}, appImportBusy},
		{&fortress.Refusal{Status: 409, Code: "version_too_new"}, appImportVersionTooNew},
		{&fortress.Refusal{Status: 409, Code: "wrong_app"}, appImportWrongApp},
		{&fortress.Refusal{Status: 409, Code: "key_missing"}, appImportKeyMissing},
		{&fortress.Refusal{Status: 409, Code: "bad_backup"}, appImportUnreadable},
		{&fortress.Refusal{Status: 400, Code: "stream_broken"}, appImportBroken},
		{&fortress.Refusal{Status: 409, Code: "something_else"}, appImportByApp},
		{fortress.ErrPermissionOff, appImportPermissionOff},
		{fortress.ErrNoSuchAction, appImportNoApp},
		{group.ErrNotDirect, appImportRelay},
		{group.ErrStreamBroken, appImportBroken},
	} {
		t.Run(tc.want, func(t *testing.T) {
			f, _, im := appImportFixture(t)
			im.fail = tc.fail
			err := f.svc.importAppExportTo(context.Background(), im, "knightloader", "local", "e1e1e1e1")
			if got := importCode(err); got != tc.want {
				t.Fatalf("refused with %q (%v), want %q", got, err, tc.want)
			}
		})
	}
}

func TestOnlyAnAppBackupOfThisContainerGoesBack(t *testing.T) {
	f, _, im := appImportFixture(t)
	err := f.svc.importAppExportTo(context.Background(), im, "knightloader", "local", "a1a1a1a1")
	if importCode(err) != appImportNotAnAppBackup || len(im.to) != 0 {
		t.Fatalf("got %v and handed %v, want the container's own backup refused", err, im.to)
	}
}

func TestGivingABackupBackWorksWithoutALoginPassword(t *testing.T) {
	f, _, _ := appImportFixture(t)
	code, out := f.call(http.MethodPost, "/api/containers/knightloader/appexports/e1e1e1e1/import", map[string]any{})
	if code != http.StatusOK || out["ok"] != false || out["code"] != appImportNoFortress {
		t.Fatalf("status %d with %v, want the refusal of a server in no fortress", code, out)
	}
}

func TestBombVaultAsksForThePermissionToGiveBackupsBack(t *testing.T) {
	svc, _ := newFortressSvc(t)
	if cfg := svc.fortressConfig(fortress.Config{}, nil); !slices.Contains(cfg.Uses, fortress.ImportAction) {
		t.Fatalf("uses %v, want %s among them", cfg.Uses, fortress.ImportAction)
	}
}

func TestASaveThatNamesARetiredSettingIsTaken(t *testing.T) {
	f := newPlacementFixture(t)
	settings := f.do(http.MethodGet, "/api/settings", nil)["settings"].(map[string]any)
	if _, there := settings["appImportEnabled"]; there {
		t.Fatal("the settings carry the retired setting")
	}
	settings["appImportEnabled"] = true
	settings["instanceName"] = "cellar"
	if res := f.do(http.MethodPut, "/api/settings", settings); res["ok"] != true {
		t.Fatalf("PUT: %v", res["error"])
	}
	if s, err := f.st.GetSettings(); err != nil || s.InstanceName != "cellar" {
		t.Fatalf("name = %q with %v, want the save to have gone through", s.InstanceName, err)
	}
}

func TestASettingsFileWithARetiredSettingImports(t *testing.T) {
	src, srcStore := newPortableHandler(t, appKeyA)
	seedSource(t, src, srcStore)
	body, _ := doExport(t, src, "")
	var file map[string]any
	if err := json.Unmarshal(body, &file); err != nil {
		t.Fatal(err)
	}
	settings := file["settings"].(map[string]any)
	if _, there := settings["appImportEnabled"]; there {
		t.Fatal("the export carries the retired setting")
	}
	settings["appImportEnabled"] = true
	older, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	dst, _ := newPortableHandler(t, appKeyB)
	if env := doImport(t, dst, older, "?apply=true"); env["ok"] != true {
		t.Fatalf("apply failed: %v", env)
	}
}
