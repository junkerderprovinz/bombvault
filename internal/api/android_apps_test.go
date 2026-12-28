package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/schedule"
	"github.com/junkerderprovinz/bombvault/internal/spike"
	"github.com/junkerderprovinz/bombvault/internal/store"
	"github.com/junkerderprovinz/bombvault/internal/virshcli"
)

type phoneLog struct {
	mu    sync.Mutex
	lines []string
	// block, when set, holds every command until it is closed.
	block chan struct{}
}

func (l *phoneLog) add(s string) {
	l.mu.Lock()
	l.lines = append(l.lines, s)
	l.mu.Unlock()
}

func (l *phoneLog) snapshot() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.lines...)
}

type phoneRunner struct{ log *phoneLog }

func (r phoneRunner) Run(_ context.Context, name string, args ...string) (string, error) {
	if r.log.block != nil {
		<-r.log.block
	}
	r.log.add(strings.TrimSpace(name + " " + strings.Join(args, " ")))
	return "", nil
}

type phoneRepo struct{ log *phoneLog }

func (r phoneRepo) Backup(_ context.Context, paths, tags, _ []string) (androidapps.Result, error) {
	r.log.add("backup " + strings.Join(paths, ",") + " " + strings.Join(tags, ","))
	return androidapps.Result{SnapshotID: "snap", Bytes: 2048}, nil
}
func (r phoneRepo) Latest(context.Context, []string) (string, error) { return "", nil }
func (r phoneRepo) Replace(_ context.Context, snapshot string) error {
	r.log.add("replace " + snapshot)
	return nil
}
func (r phoneRepo) Drop(context.Context, string) error            { return nil }
func (r phoneRepo) Extract(context.Context, string, string) error { return nil }
func (r phoneRepo) Restore(_ context.Context, snapshot, target string) error {
	r.log.add("restore " + snapshot + " " + target)
	if target == "/" {
		return nil
	}
	return os.WriteFile(filepath.Join(target, "base.apk"), []byte("apk"), 0o600)
}

func (r phoneRepo) SetProtected(_ context.Context, snapshots []string, on bool) (map[string]string, error) {
	after := map[string]string{}
	for _, id := range snapshots {
		r.log.add(fmt.Sprintf("protect %s %v", id, on))
		after[id] = id + "-p"
	}
	return after, nil
}

const ownPackage = "org.example.vault"

const phoneApps = `[
 {"package":"org.example.notes","label":"Notes","versionName":"2","versionCode":2,"uid":10001,"system":false,"apks":["/data/app/n/base.apk"],"dataDir":"/data/user/0/org.example.notes","icon":"icons/org.example.notes.png"},
 {"package":"com.android.settings","label":"Settings","versionName":"14","versionCode":34,"uid":1000,"system":true,"apks":["/system/Settings.apk"]}
]`

type phone struct {
	h   http.Handler
	dir string
	log *phoneLog
	svc *api.Service
	st  *store.Repo
}

func newPhone(t *testing.T, root bool) phone {
	t.Helper()
	return newPhoneWithRecordsAt(t, root, "")
}

// newPhoneWithRecordsAt is a phone whose app hands out messages, calls,
// contacts and calendars on the given socket.
func newPhoneWithRecordsAt(t *testing.T, root bool, socket string) phone {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "android", "icons"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "android", "apps.json"), []byte(phoneApps), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "android", "icons", "org.example.notes.png"), []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{
		AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir, HostSourceRoot: dir,
		AndroidStorage: dir, AndroidRoot: root, AndroidPackage: ownPackage, AndroidRecords: socket,
	}
	st := newMemStore(t)
	svc := api.NewService(cfg, st, dockercli.Absent{}, virshcli.Absent{}, &restic.Restic{})
	svc.SetPlatform(platform.Android{})
	l := &phoneLog{}
	svc.SetAndroidRunner(phoneRunner{l})
	svc.SetAndroidFileCheck(func(string) bool { return true })
	svc.SetAndroidRepoOpener(func(context.Context, string) (androidapps.Repo, error) { return phoneRepo{l}, nil })
	t.Cleanup(svc.WaitForSamples)
	h := api.NewHandler(cfg, st, dockercli.Absent{}, svc, schedule.New(nil, st.ListTargetsScheduleOrder), spike.DefaultProbes())
	return phone{h: h.Router(), dir: dir, log: l, svc: svc, st: st}
}

func (p phone) call(t *testing.T, method, path, body string) map[string]any {
	t.Helper()
	_, m := doJSON(t, p.h, method, path, body)
	return m
}

func (p phone) finish(t *testing.T) map[string]any {
	t.Helper()
	for i := 0; i < 200; i++ {
		run := p.call(t, http.MethodGet, "/api/android/status", "")["run"].(map[string]any)
		if run["running"] == false && run["total"].(float64) > 0 {
			return run
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the run did not end")
	return nil
}

func TestThePhoneListsItsAppsWithIconsAndNoBackupsYet(t *testing.T) {
	p := newPhone(t, true)
	m := p.call(t, http.MethodGet, "/api/android/apps", "")
	apps := m["apps"].([]any)
	if len(apps) != 2 {
		t.Fatalf("apps = %v", apps)
	}
	first := apps[0].(map[string]any)
	if first["label"] != "Notes" || first["icon"] != "/api/android/icons/org.example.notes.png" || first["lastBackup"].(float64) != 0 {
		t.Fatalf("first app = %v", first)
	}
	if second := apps[1].(map[string]any); second["icon"] != nil || second["system"] != true {
		t.Fatalf("second app = %v", second)
	}
}

func TestTheIconIsServedAndNothingElse(t *testing.T) {
	p := newPhone(t, true)
	w := httptest.NewRecorder()
	p.h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/android/icons/org.example.notes.png", nil))
	if w.Code != http.StatusOK || w.Body.String() != "png" {
		t.Fatalf("icon: %d %q", w.Code, w.Body)
	}
	for _, name := range []string{"..%2Fapps.json", "apps.json", "x.png%2F..%2F..%2Fapps.json"} {
		w := httptest.NewRecorder()
		p.h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/android/icons/"+name, nil))
		if w.Code == http.StatusOK {
			t.Errorf("%s was served", name)
		}
	}
}

func TestABackupStopsTheAppFirstAndRecordsWhatItWrote(t *testing.T) {
	p := newPhone(t, true)
	m := p.call(t, http.MethodPost, "/api/android/apps/backup", `{"packages":["org.example.notes"],"parts":["apk","data"]}`)
	if m["ok"] != true {
		t.Fatalf("start: %v", m)
	}
	run := p.finish(t)
	if len(run["errors"].([]any)) != 0 || run["done"].(float64) != 1 {
		t.Fatalf("run = %v", run)
	}
	lines := p.log.snapshot()
	if len(lines) < 2 || lines[0] != "/system/bin/am stop-app org.example.notes" || !strings.HasPrefix(lines[1], "backup /data/app/n/base.apk") {
		t.Fatalf("order wrong: %v", lines)
	}
	first := p.call(t, http.MethodGet, "/api/android/apps", "")["apps"].([]any)[0].(map[string]any)
	if first["lastBackup"].(float64) == 0 || first["bytes"].(float64) != 4096 || len(first["parts"].([]any)) != 2 {
		t.Fatalf("after the backup: %v", first)
	}
}

func TestAnAppNamesTheReleaseOfItsNewestInstallerBackup(t *testing.T) {
	p := newPhone(t, true)
	backedUp := func(parts string) any {
		t.Helper()
		if m := p.call(t, http.MethodPost, "/api/android/apps/backup", `{"packages":["org.example.notes"],"parts":[`+parts+`]}`); m["ok"] != true {
			t.Fatalf("start: %v", m)
		}
		p.finish(t)
		return p.call(t, http.MethodGet, "/api/android/apps", "")["apps"].([]any)[0].(map[string]any)["backupVersionCode"]
	}
	if got := backedUp(`"data"`); got != float64(0) {
		t.Fatalf("a backup of the data alone names release %v", got)
	}
	installed := p.call(t, http.MethodGet, "/api/android/apps", "")["apps"].([]any)[0].(map[string]any)["versionCode"]
	if got := backedUp(`"apk","data"`); got != installed || installed == float64(0) {
		t.Fatalf("got release %v, installed is %v", got, installed)
	}
}

func TestThePhoneNeverBacksUpBombVaultItself(t *testing.T) {
	p := newPhone(t, true)
	own := strings.Replace(phoneApps, "org.example.notes", ownPackage, 1)
	if err := os.WriteFile(filepath.Join(p.dir, "android", "apps.json"), []byte(own), 0o600); err != nil {
		t.Fatal(err)
	}
	if apps := p.call(t, http.MethodGet, "/api/android/apps", "")["apps"].([]any); len(apps) != 1 {
		t.Fatalf("BombVault is in its own list: %v", apps)
	}
	if m := p.call(t, http.MethodPost, "/api/android/apps/backup", `{"packages":["`+ownPackage+`"],"parts":["data"]}`); m["ok"] == true {
		t.Fatalf("a run took BombVault along: %v", m)
	}
	if lines := p.log.snapshot(); len(lines) != 0 {
		t.Fatalf("BombVault was touched: %v", lines)
	}
}

func TestBackupsOfBombVaultItselfAreNotOffered(t *testing.T) {
	p := newPhone(t, true)
	for _, pkg := range []string{ownPackage, "org.example.notes"} {
		if err := p.st.RecordAndroidAppBackup(store.AndroidAppBackup{Package: pkg, Part: "apk", SnapshotID: "s-" + pkg, At: 1}); err != nil {
			t.Fatal(err)
		}
	}
	vs := p.call(t, http.MethodGet, "/api/android/versions", "")["versions"].([]any)
	if len(vs) != 1 || vs[0].(map[string]any)["package"] != "org.example.notes" {
		t.Fatalf("versions = %v", vs)
	}
}

func (p phone) partsOfNotes(t *testing.T) []any {
	t.Helper()
	p.finish(t)
	return p.call(t, http.MethodGet, "/api/android/apps", "")["apps"].([]any)[0].(map[string]any)["parts"].([]any)
}

func TestAnAppCanLeaveItsPermissionsOutOfABackup(t *testing.T) {
	for _, skip := range []string{"org.example.notes", "com.android.settings"} {
		p := newPhone(t, true)
		m := p.call(t, http.MethodPost, "/api/android/apps/backup",
			`{"packages":["org.example.notes"],"parts":["apk","perms"],"withoutPermissions":["`+skip+`"]}`)
		if m["ok"] != true {
			t.Fatalf("start: %v", m)
		}
		if parts := p.partsOfNotes(t); slices.Contains(parts, any("perms")) == (skip == "org.example.notes") {
			t.Errorf("without the permissions of %s: %v", skip, parts)
		}
	}
}

func TestAnAppWithNothingLeftToBackUpDoesNotRun(t *testing.T) {
	p := newPhone(t, true)
	m := p.call(t, http.MethodPost, "/api/android/apps/backup",
		`{"packages":["org.example.notes"],"parts":["perms"],"withoutPermissions":["org.example.notes"]}`)
	if m["ok"] != false || len(p.log.snapshot()) != 0 {
		t.Fatalf("answer %v, commands %v", m, p.log.snapshot())
	}
}

func TestAPlanRemembersWhosePermissionsStayOut(t *testing.T) {
	p := newPhone(t, true)
	m := p.call(t, http.MethodPost, "/api/android/templates",
		`{"name":"Mine","select":{"user":true},"parts":["apk","perms"],"withoutPermissions":["org.example.notes"]}`)
	id := m["template"].(map[string]any)["id"].(string)
	if run := p.call(t, http.MethodPost, "/api/android/templates/"+id+"/run", ""); run["ok"] != true {
		t.Fatalf("run: %v", run)
	}
	if parts := p.partsOfNotes(t); slices.Contains(parts, any("perms")) || len(parts) != 1 {
		t.Errorf("parts = %v", parts)
	}
}

func TestWithoutRootTheAppItselfIsBackedUpAndLeftRunning(t *testing.T) {
	p := newPhone(t, false)
	m := p.call(t, http.MethodPost, "/api/android/apps/backup", `{"packages":["org.example.notes"],"parts":["apk"]}`)
	if m["ok"] != true {
		t.Fatalf("answer %v", m)
	}
	p.finish(t)
	lines := p.log.snapshot()
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "backup /data/app/n/base.apk ") {
		t.Fatalf("commands %v", lines)
	}
	if st := p.call(t, http.MethodGet, "/api/android/status", ""); st["root"] != false {
		t.Fatalf("status = %v", st)
	}
}

func TestWithoutRootDataIsRefusedBeforeAnythingRuns(t *testing.T) {
	p := newPhone(t, false)
	for _, kind := range []string{"backup", "restore"} {
		m := p.call(t, http.MethodPost, "/api/android/apps/"+kind, `{"packages":["org.example.notes"],"parts":["apk","data"]}`)
		if m["ok"] != false || !strings.Contains(m["error"].(string), "root") || len(p.log.snapshot()) != 0 {
			t.Fatalf("%s: answer %v, commands %v", kind, m, p.log.snapshot())
		}
	}
}

func TestWithoutRootATemplateRunBacksUpOnlyItsAppPart(t *testing.T) {
	p := newPhone(t, false)
	m := p.call(t, http.MethodPost, "/api/android/templates", `{"name":"Both","select":{"user":true},"parts":["apk","data"]}`)
	id := m["template"].(map[string]any)["id"].(string)
	if run := p.call(t, http.MethodPost, "/api/android/templates/"+id+"/run", ""); run["ok"] != true {
		t.Fatalf("run: %v", run)
	}
	p.finish(t)
	lines := p.log.snapshot()
	if len(lines) != 1 || strings.Contains(lines[0], ":data") {
		t.Fatalf("commands %v", lines)
	}
}

func TestWithoutRootATemplateOfDataOnlyHasNothingToRun(t *testing.T) {
	p := newPhone(t, false)
	m := p.call(t, http.MethodPost, "/api/android/templates", `{"name":"Data","select":{"user":true},"parts":["data"]}`)
	id := m["template"].(map[string]any)["id"].(string)
	if run := p.call(t, http.MethodPost, "/api/android/templates/"+id+"/run", ""); run["ok"] != false {
		t.Fatalf("run: %v", run)
	}
}

func TestWithoutRootAScheduledTemplateStillRuns(t *testing.T) {
	p := newPhone(t, false)
	p.scheduled(t, `{}`)
	p.svc.AndroidScheduleTick(time.Now().AddDate(0, 0, 1))
	p.finish(t)
	if !p.backedUp() {
		t.Fatalf("nothing ran: %v", p.log.snapshot())
	}
}

func TestWithoutRootARestoreLeavesTheApksForTheAppAndCountsThem(t *testing.T) {
	p := newPhone(t, false)
	p.call(t, http.MethodPost, "/api/android/apps/backup", `{"packages":["org.example.notes"],"parts":["apk"]}`)
	p.finish(t)
	versions := p.call(t, http.MethodGet, "/api/android/apps/org.example.notes/versions", "")["versions"].([]any)
	id := int(versions[0].(map[string]any)["id"].(float64))
	if m := p.call(t, http.MethodPost, fmt.Sprintf("/api/android/versions/%d/restore", id), "{}"); m["ok"] != true {
		t.Fatalf("restore: %v", m)
	}
	var run map[string]any
	for i := 0; i < 200; i++ {
		run = p.call(t, http.MethodGet, "/api/android/status", "")["run"].(map[string]any)
		if run["running"] == false && run["kind"] == "restore" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if run["installs"].(float64) != 1 || len(run["errors"].([]any)) != 0 {
		t.Fatalf("run = %v", run)
	}
	if _, err := os.Stat(filepath.Join(p.dir, "android", "install", "org.example.notes", "request.json")); err != nil {
		t.Fatal(err)
	}
}

func TestTheReadyTemplatesCannotBeChangedOnlyCopied(t *testing.T) {
	p := newPhone(t, true)
	list := p.call(t, http.MethodGet, "/api/android/templates", "")["templates"].([]any)
	if len(list) != 3 {
		t.Fatalf("templates = %v", list)
	}
	if m := p.call(t, http.MethodPut, "/api/android/templates/apps-only", `{"name":"Apps only","select":{"user":true},"parts":["apk"]}`); m["ok"] != false {
		t.Fatalf("a ready template was changed: %v", m)
	}
	if m := p.call(t, http.MethodDelete, "/api/android/templates/apps-only", ""); m["ok"] == false {
		t.Logf("delete of a ready template: %v", m)
	}
	if list := p.call(t, http.MethodGet, "/api/android/templates", "")["templates"].([]any); len(list) != 3 {
		t.Fatalf("a ready template went away: %d", len(list))
	}
}

func TestATemplateRunPicksUpAnAppInstalledSinceTheLastRun(t *testing.T) {
	p := newPhone(t, true)
	body := `{"name":"My apps","select":{"user":true},"parts":["apk"]}`
	m := p.call(t, http.MethodPost, "/api/android/templates", body)
	if m["ok"] != true {
		t.Fatalf("create: %v", m)
	}
	id := m["template"].(map[string]any)["id"].(string)
	if dup := p.call(t, http.MethodPost, "/api/android/templates", body); dup["ok"] != false {
		t.Fatalf("a second template of that name was made: %v", dup)
	}
	p.call(t, http.MethodPost, "/api/android/templates/"+id+"/run", "")
	if run := p.finish(t); run["total"].(float64) != 1 || run["fresh"].(float64) != 1 {
		t.Fatalf("first run = %v", run)
	}
	apps := strings.TrimSuffix(strings.TrimSpace(phoneApps), "]") + `,{"package":"org.example.maps","label":"Maps","uid":10002,"system":false,"apks":["/data/app/m/base.apk"]}]`
	if err := os.WriteFile(filepath.Join(p.dir, "android", "apps.json"), []byte(apps), 0o600); err != nil {
		t.Fatal(err)
	}
	p.call(t, http.MethodPost, "/api/android/templates/"+id+"/run", "")
	var run map[string]any
	for i := 0; i < 200; i++ {
		run = p.call(t, http.MethodGet, "/api/android/status", "")["run"].(map[string]any)
		if run["running"] == false && run["total"].(float64) == 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if run["total"].(float64) != 2 || run["fresh"].(float64) != 1 {
		t.Fatalf("second run = %v, want the new app in it and named new", run)
	}
}

func TestAServerHasNoAppBackups(t *testing.T) {
	h, _, _ := desktopRouter(t, platform.Generic{})
	if w, m := doJSON(t, h, http.MethodGet, "/api/android/apps", ""); w.Code != http.StatusNotFound || m["code"] != "section-not-offered" {
		t.Fatalf("%d %v", w.Code, m)
	}
}

func TestTheStatusSaysWhetherTheStorageCanBeRead(t *testing.T) {
	p := newPhone(t, true)
	st := p.call(t, http.MethodGet, "/api/android/status", "")
	if st["storageAccess"] != true || st["root"] != true {
		t.Fatalf("status = %v", st)
	}
	short, _ := json.Marshal(st["shortcuts"])
	if !strings.Contains(string(short), "DCIM") {
		t.Fatalf("shortcuts = %s", short)
	}
}

func TestTheHealthCountsTheRunningJobs(t *testing.T) {
	p := newPhone(t, true)
	if m := p.call(t, http.MethodGet, "/api/health", ""); m["running"] != float64(0) {
		t.Fatalf("idle health = %v", m)
	}
	gate := make(chan struct{})
	p.log.block = gate
	p.call(t, http.MethodPost, "/api/android/apps/backup", `{"packages":["org.example.notes"],"parts":["apk"]}`)
	for i := 0; i < 200; i++ {
		if p.call(t, http.MethodGet, "/api/health", "")["running"] == float64(1) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if m := p.call(t, http.MethodGet, "/api/health", ""); m["running"] != float64(1) {
		t.Fatalf("health during a run = %v", m)
	}
	close(gate)
	p.finish(t)
	if m := p.call(t, http.MethodGet, "/api/health", ""); m["running"] != float64(0) {
		t.Fatalf("health after the run = %v", m)
	}
}

func (p phone) backUp(t *testing.T, parts string) {
	t.Helper()
	body := `{"packages":["org.example.notes"],"parts":` + parts + `}`
	if m := p.call(t, http.MethodPost, "/api/android/apps/backup", body); m["ok"] != true {
		t.Fatalf("start: %v", m)
	}
	p.finish(t)
}

func (p phone) versions(t *testing.T) []any {
	t.Helper()
	return p.call(t, http.MethodGet, "/api/android/apps/org.example.notes/versions", "")["versions"].([]any)
}

func TestEveryBackupIsAVersionTheAppCanList(t *testing.T) {
	p := newPhone(t, true)
	p.backUp(t, `["apk"]`)
	p.backUp(t, `["apk","data"]`)
	vs := p.versions(t)
	if len(vs) != 3 {
		t.Fatalf("versions = %v", vs)
	}
	first := vs[0].(map[string]any)
	if first["id"].(float64) == 0 || first["part"] == "" || first["bytes"].(float64) != 2048 || first["protected"] != false || first["note"] != "" {
		t.Fatalf("first = %v", first)
	}
	if apps := p.call(t, http.MethodGet, "/api/android/apps", "")["apps"].([]any); apps[0].(map[string]any)["parts"].([]any)[0] == nil {
		t.Fatalf("the app list still names the parts: %v", apps[0])
	}
}

func TestANoteAndProtectionAreSavedAndProtectionMarksTheSnapshot(t *testing.T) {
	p := newPhone(t, true)
	p.backUp(t, `["data"]`)
	id := p.versions(t)[0].(map[string]any)["id"].(float64)
	path := fmt.Sprintf("/api/android/versions/%d", int64(id))
	if m := p.call(t, http.MethodPatch, path, `{"note":"before the update","protected":true}`); m["ok"] != true {
		t.Fatalf("patch: %v", m)
	}
	v := p.versions(t)[0].(map[string]any)
	if v["note"] != "before the update" || v["protected"] != true || v["snapshot"] != "snap-p" {
		t.Fatalf("version = %v", v)
	}
	if m := p.call(t, http.MethodPatch, path, `{"note":"kept","protected":true}`); m["ok"] != true {
		t.Fatalf("patch: %v", m)
	}
	n := 0
	for _, l := range p.log.snapshot() {
		if strings.HasPrefix(l, "protect ") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("the snapshot is marked once, got %d: %v", n, p.log.snapshot())
	}
	if m := p.call(t, http.MethodPatch, "/api/android/versions/9999", `{"note":"x","protected":false}`); m["ok"] != false {
		t.Fatalf("a missing version was changed: %v", m)
	}
}

func TestLabelsAreSetPerAppAndListedForTheEditor(t *testing.T) {
	p := newPhone(t, true)
	if m := p.call(t, http.MethodPut, "/api/android/apps/org.example.notes/labels", `{"labels":["Banking","work","banking"]}`); m["ok"] != true {
		t.Fatalf("put: %v", m)
	}
	if m := p.call(t, http.MethodPut, "/api/android/apps/gone.app/labels", `{"labels":["old"]}`); m["ok"] != true {
		t.Fatalf("an uninstalled app keeps its labels: %v", m)
	}
	m := p.call(t, http.MethodGet, "/api/android/labels", "")
	names := m["labels"].([]any)
	if len(names) != 3 || names[0] != "Banking" || names[1] != "old" || names[2] != "work" {
		t.Fatalf("labels = %v", names)
	}
	first := p.call(t, http.MethodGet, "/api/android/apps", "")["apps"].([]any)[0].(map[string]any)
	if got := first["labels"].([]any); len(got) != 2 {
		t.Fatalf("the app lists its labels: %v", first)
	}
	if m := p.call(t, http.MethodPut, "/api/android/apps/org.example.notes/labels", `{"labels":["`+strings.Repeat("x", 60)+`"]}`); m["ok"] != false {
		t.Fatalf("an endless label was taken: %v", m)
	}
}

func TestThePreviewListsTheAppsARuleTakes(t *testing.T) {
	p := newPhone(t, true)
	p.call(t, http.MethodPut, "/api/android/apps/com.android.settings/labels", `{"labels":["Banking"]}`)
	m := p.call(t, http.MethodPost, "/api/android/templates/preview", `{"select":{"tags":["banking"]}}`)
	apps := m["apps"].([]any)
	if len(apps) != 1 || apps[0].(map[string]any)["package"] != "com.android.settings" {
		t.Fatalf("preview = %v", m)
	}
	if m := p.call(t, http.MethodPost, "/api/android/templates/preview", `{"select":{"updatedWithinDays":30}}`); len(m["apps"].([]any)) != 0 {
		t.Fatalf("a time limit alone takes nothing: %v", m)
	}
}

func TestATemplateRunTakesTheAppsOfItsLabelRule(t *testing.T) {
	p := newPhone(t, true)
	p.call(t, http.MethodPut, "/api/android/apps/org.example.notes/labels", `{"labels":["work"]}`)
	m := p.call(t, http.MethodPost, "/api/android/templates", `{"name":"Work","select":{"user":true,"tags":["work"]},"parts":["apk"]}`)
	if m["ok"] != true {
		t.Fatalf("create: %v", m)
	}
	p.call(t, http.MethodPost, "/api/android/templates/"+m["template"].(map[string]any)["id"].(string)+"/run", "")
	if run := p.finish(t); run["total"].(float64) != 1 {
		t.Fatalf("run = %v", run)
	}
}

func TestAnOlderVersionCanBePutBack(t *testing.T) {
	p := newPhone(t, true)
	p.backUp(t, `["data"]`)
	id := p.versions(t)[0].(map[string]any)["id"].(float64)
	m := p.call(t, http.MethodPost, fmt.Sprintf("/api/android/versions/%d/restore", int64(id)), "{}")
	if m["ok"] != true {
		t.Fatalf("restore: %v", m)
	}
	if run := p.finish(t); len(run["errors"].([]any)) != 0 || run["kind"] != "restore" {
		t.Fatalf("run = %v", run)
	}
	var restored bool
	for _, l := range p.log.snapshot() {
		restored = restored || l == "replace snap"
	}
	if !restored {
		t.Fatalf("the chosen snapshot was not restored: %v", p.log.snapshot())
	}
}

func TestACancelStopsTheRunAfterTheAppItIsOn(t *testing.T) {
	p := newPhone(t, true)
	gate := make(chan struct{})
	p.log.block = gate
	p.call(t, http.MethodPost, "/api/android/apps/backup", `{"packages":["org.example.notes","com.android.settings"],"parts":["apk","data"]}`)
	for i := 0; i < 200 && p.call(t, http.MethodGet, "/api/android/status", "")["run"].(map[string]any)["current"] == nil; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	m := p.call(t, http.MethodPost, "/api/android/cancel", "")
	if m["ok"] != true || m["cancelled"] != true {
		t.Fatalf("cancel answered %v", m)
	}
	close(gate)
	run := p.finish(t)
	if run["cancelled"] != true || run["done"].(float64) != 1 {
		t.Fatalf("run = %v", run)
	}
	for _, l := range p.log.snapshot() {
		if strings.Contains(l, "com.android.settings") {
			t.Fatalf("the second app was backed up, commands %v", p.log.snapshot())
		}
	}
}

func TestACancelWithNothingRunningIsHarmless(t *testing.T) {
	p := newPhone(t, true)
	m := p.call(t, http.MethodPost, "/api/android/cancel", "")
	if m["ok"] != true || m["cancelled"] != false {
		t.Fatalf("cancel answered %v", m)
	}
}
