package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/remotes"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestADomainRepositorySitsUnderItsDestination(t *testing.T) {
	for _, c := range []struct{ base, want string }{
		{"rclone:onedrive:", "rclone:onedrive:vms"},
		{"rclone:onedrive:BombVault/", "rclone:onedrive:BombVault/vms"},
		{"s3:https://s3.example.com/bucket", "s3:https://s3.example.com/bucket/vms"},
		{"rest:https://box:8000/bombvault/", "rest:https://box:8000/bombvault/vms"},
		{"remotes/NAS2/bv", "remotes/NAS2/bv/vms"},
	} {
		if got := destinationLocation(c.base, "vms"); got != c.want {
			t.Errorf("destinationLocation(%q) = %q, want %q", c.base, got, c.want)
		}
	}
}

func TestTheSelfBackupIsNotPutWhereARestServerKeepsItsConfig(t *testing.T) {
	if got := destinationLocation("rest:http://box:8000/", "config"); got != "rest:http://box:8000/selfbackup" {
		t.Errorf("self-backup location = %q, want it under selfbackup", got)
	}
}

func TestTheS3EndpointGetsAScheme(t *testing.T) {
	aws, _ := remotes.FindProvider("aws")
	wasabi, _ := remotes.FindProvider("wasabi")
	for _, c := range []struct {
		p        remotes.Provider
		settings map[string]string
		want     string
	}{
		{wasabi, map[string]string{"endpoint": "s3.eu-central-2.wasabisys.com/"}, "https://s3.eu-central-2.wasabisys.com"},
		{wasabi, map[string]string{"endpoint": "http://minio.lan:9000"}, "http://minio.lan:9000"},
		{aws, map[string]string{"region": "eu-west-1"}, "https://s3.eu-west-1.amazonaws.com"},
		{aws, nil, "https://s3.amazonaws.com"},
		{wasabi, map[string]string{"endpoint": "s3:http://192.168.2.51:9000/bombvault/dxp6800"}, "http://192.168.2.51:9000"},
		{wasabi, map[string]string{"endpoint": "s3:s3.eu-central-2.wasabisys.com/bucket"}, "https://s3.eu-central-2.wasabisys.com"},
		{wasabi, map[string]string{"endpoint": "https://acct.r2.cloudflarestorage.com/bucket"}, "https://acct.r2.cloudflarestorage.com"},
	} {
		got, err := s3Endpoint(c.p, c.settings)
		if err != nil || got != c.want {
			t.Errorf("s3Endpoint(%s, %v) = %q, %v, want %q", c.p.ID, c.settings, got, err, c.want)
		}
	}
	if _, err := s3Endpoint(wasabi, nil); err == nil {
		t.Error("a missing endpoint was accepted")
	}
}

func TestAResticAddressInTheEndpointFieldReachesRcloneAsTheServer(t *testing.T) {
	p, _ := remotes.FindProvider("s3")
	d, err := new(Service).draftFor(p, map[string]string{"endpoint": " s3:http://192.168.2.51:9000/bombvault/dxp6800 "})
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Settings["endpoint"]; got != "http://192.168.2.51:9000" {
		t.Fatalf("endpoint = %q", got)
	}
}

func TestARemoteSectionCannotSmuggleInAnotherRemote(t *testing.T) {
	if _, err := settingsSection("nas", "webdav", map[string]string{"url": "https://x\n[evil]\ntype = local"}); err == nil {
		t.Fatal("a value with a line break was written")
	}
	if _, err := settingsSection("nas", "webdav", map[string]string{"type": "local"}); err == nil {
		t.Fatal("a setting named type was written")
	}
	got, err := settingsSection("nas", "webdav", map[string]string{"vendor": "nextcloud", "url": "https://cloud"})
	if err != nil {
		t.Fatal(err)
	}
	if got != "[nas]\ntype = webdav\nurl = https://cloud\nvendor = nextcloud\n" {
		t.Fatalf("section = %q", got)
	}
}

func TestReplacingASectionKeepsTheOthers(t *testing.T) {
	conf := "[a]\ntype = s3\n\n[b]\ntype = webdav\n"
	if got := replaceRcloneSection(conf, "a", ""); got != "[b]\ntype = webdav\n" {
		t.Fatalf("removing a = %q", got)
	}
	if got := replaceRcloneSection(conf, "b", "[b]\ntype = smb\n"); got != "[a]\ntype = s3\n\n[b]\ntype = smb\n" {
		t.Fatalf("replacing b = %q", got)
	}
	if got := freeRemoteName(conf, "a"); got != "a-2" {
		t.Fatalf("freeRemoteName = %q, want a-2", got)
	}
}

func TestSectionNamesDifferingInCaseAreSeparateRemotes(t *testing.T) {
	conf := "[nas]\ntype = smb\n"
	if got := replaceRcloneSection(conf, "NAS", "[NAS]\ntype = webdav\n"); got != "[nas]\ntype = smb\n\n[NAS]\ntype = webdav\n" {
		t.Fatalf("adding NAS = %q", got)
	}
	if got := replaceRcloneSection(conf, "NAS", ""); got != conf {
		t.Fatalf("removing NAS = %q", got)
	}
}

func TestAPathDestinationIsDerivedPerDomain(t *testing.T) {
	svc, st, _ := newProbeSvc(t, nil)
	if err := os.MkdirAll(filepath.Join(svc.cfg.HostMountRoot, "remotes", "NAS2"), 0o750); err != nil {
		t.Fatal(err)
	}
	d, err := svc.SaveNewDestination(context.Background(), draftRequest{
		Provider: "path", Name: "Second NAS", Settings: map[string]string{"path": "remotes/NAS2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{store: st, svc: svc}
	call := func() map[string]any {
		req := jsonReq(http.MethodPost, "/api/offsite/destinations/"+d.ID+"/domains/flash", nil)
		req.SetPathValue("id", d.ID)
		req.SetPathValue("domain", "flash")
		rec := httptest.NewRecorder()
		h.handleDestinationForDomain(rec, req)
		return decodeEnvelope(t, rec)
	}
	first := call()
	if first["ok"] != true || first["created"] != true {
		t.Fatalf("first answer = %v", first)
	}
	target := first["target"].(map[string]any)
	if target["repo"] != "remotes/NAS2/flash" || target["name"] != "Second NAS" {
		t.Fatalf("target = %v", target)
	}
	if again := call(); again["created"] != false || again["target"].(map[string]any)["id"] != target["id"] {
		t.Fatalf("second answer = %v, want the same target", again)
	}
	if err := svc.DeleteDestination(d.ID); err == nil || !strings.Contains(err.Error(), "still copy") {
		t.Fatalf("deleting a destination in use: %v", err)
	}
}

func TestAnS3DestinationBringsItsOwnCredentials(t *testing.T) {
	svc, st, _ := newProbeSvc(t, nil)
	d, err := svc.SaveNewDestination(context.Background(), draftRequest{
		Provider: "s3", Dir: "/bucket/bv/", StorageClass: "standard",
		Settings: map[string]string{"endpoint": "s3.eu-central-2.wasabisys.com", "access_key_id": "AKID", "secret_access_key": "SECRET"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if d.Repo != "s3:https://s3.eu-central-2.wasabisys.com/bucket/bv" || d.StorageClass != "STANDARD" || d.Provider != "s3" {
		t.Fatalf("destination = %+v", d)
	}
	sets, err := svc.CloudCredSets()
	if err != nil || len(sets) != 1 || sets[0].ID != d.CredsRef || sets[0].S3KeyID != "AKID" || sets[0].S3Secret != "" {
		t.Fatalf("credential sets = %+v, %v, want one set named by the destination, its secret not shown", sets, err)
	}

	if err := svc.DeleteDestination(d.ID); err != nil {
		t.Fatal(err)
	}
	if sets, _ := svc.CloudCredSets(); len(sets) != 0 {
		t.Fatalf("credential sets after delete = %+v, want none", sets)
	}
	if _, ok, _ := st.GetDestination(d.ID); ok {
		t.Fatal("the destination is still there")
	}
}

func TestADestinationWhoseProviderLeftThePickerStillShows(t *testing.T) {
	svc, st, _ := newProbeSvc(t, nil)
	d, err := st.SaveDestination(store.OffsiteTarget{Name: "Premiumize", Provider: "premiumizeme", Repo: "rclone:premiumize:bv"})
	if err != nil {
		t.Fatal(err)
	}
	v, err := svc.destinationView(d)
	if err != nil || v.Name != "Premiumize" || v.Repo != "rclone:premiumize:bv" || v.Mark != "" {
		t.Fatalf("view = %+v, %v, want the destination as saved, without a mark", v, err)
	}
}

func TestTheRecoveryKitListsEachDestinationsRepositories(t *testing.T) {
	svc, st, _ := newProbeSvc(t, nil)
	d, err := st.SaveDestination(store.OffsiteTarget{Name: "Backblaze", Repo: "rclone:b2:bv"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.EnsureDestinationTarget(d.ID, "vms", "rclone:b2:bv/vms"); err != nil {
		t.Fatal(err)
	}
	kit, err := svc.RecoveryKit()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"## Destinations", "- Backblaze: rclone:b2:bv", "  vms: rclone:b2:bv/vms"} {
		if !strings.Contains(kit, want) {
			t.Errorf("the kit lacks %q", want)
		}
	}
}

func TestAnS3DestinationNeedsABucket(t *testing.T) {
	svc, _, _ := newProbeSvc(t, nil)
	_, err := svc.SaveNewDestination(context.Background(), draftRequest{
		Provider: "wasabi", Settings: map[string]string{"endpoint": "s3.wasabisys.com", "access_key_id": "a", "secret_access_key": "b"},
	})
	if err == nil || !strings.Contains(err.Error(), "bucket") {
		t.Fatalf("err = %v, want the bucket to be asked for", err)
	}
	if sets, _ := svc.CloudCredSets(); len(sets) != 0 {
		t.Fatalf("a refused destination left credential sets behind: %+v", sets)
	}
}

func TestAPresetBeatsTheForm(t *testing.T) {
	svc, _, _ := newProbeSvc(t, nil)
	p, _ := remotes.FindProvider("nextcloud")
	d, err := svc.draftFor(p, map[string]string{"vendor": "other", "url": "https://cloud"})
	if err != nil {
		t.Fatal(err)
	}
	if d.Settings["vendor"] != "nextcloud" || d.Settings["url"] != "https://cloud" || d.Backend != "webdav" {
		t.Fatalf("draft = %+v", d)
	}
	rest, _ := remotes.FindProvider("rest")
	if _, err := svc.draftFor(rest, nil); err == nil {
		t.Fatal("a rest-server was turned into an rclone remote")
	}
}

func TestARepositoryIsUnderADestinationOnlyBelowIt(t *testing.T) {
	for _, c := range []struct {
		base, repo string
		want       bool
	}{
		{"s3:http://nas:9000/bv/dxp", "s3:http://nas:9000/bv/dxp/container", true},
		{"s3:http://nas:9000/bv/dxp/", "s3:http://nas:9000/bv/dxp/a/b", true},
		{"rclone:b2:", "rclone:b2:containers", true},
		{"s3:http://nas:9000/bv/dxp", "s3:http://nas:9000/bv/dxp", false},
		{"s3:http://nas:9000/bv/dxp", "s3:http://nas:9000/bv/dxp6800/container", false},
		{"rclone:b2:", "rclone:b2:", false},
	} {
		if got := repoUnder(c.base, c.repo); got != c.want {
			t.Errorf("repoUnder(%q, %q) = %v, want %v", c.base, c.repo, got, c.want)
		}
	}
}

func TestAHandTypedPrimaryUnderADestinationIsOfferedAndTakenOver(t *testing.T) {
	const repo = "s3:http://nas:9000/bv/dxp/container"
	svc, st, _ := newProbeSvc(t, map[string]bool{repo: true})
	if _, err := st.MutateSettings(func(s *store.Settings) error { s.ContainersOffsite = repo; return nil }); err != nil {
		t.Fatal(err)
	}
	primary, err := st.UpsertOffsiteTarget(store.OffsiteTarget{Domain: "containers", Name: "Primary", Repo: repo, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	d, err := st.SaveDestination(store.OffsiteTarget{Name: "QNAP", Repo: "s3:http://nas:9000/bv/dxp"})
	if err != nil {
		t.Fatal(err)
	}

	v, err := svc.destinationView(d)
	if err != nil || len(v.Adoptable) != 1 || v.Adoptable[0].ID != primary.ID || !v.Adoptable[0].Primary {
		t.Fatalf("adoptable = %+v, %v, want the primary", v.Adoptable, err)
	}
	if _, err := svc.AdoptIntoDestination(context.Background(), d.ID, primary.ID); err != nil {
		t.Fatal(err)
	}
	v, err = svc.destinationView(d)
	if err != nil || len(v.Adoptable) != 0 || !slices.Equal(v.Domains, []string{"containers"}) {
		t.Fatalf("after adoption: domains %v, adoptable %+v, %v", v.Domains, v.Adoptable, err)
	}
	s, err := st.GetSettings()
	if err != nil || s.ContainersOffsite != repo {
		t.Fatalf("containers off-site field = %q, %v, want it kept", s.ContainersOffsite, err)
	}
	if err := svc.syncPrimaryOffsiteTarget("containers", s); err != nil {
		t.Fatal(err)
	}
	got, _, err := st.FieldOffsiteTarget("containers")
	if err != nil || got.ID != primary.ID || got.DestinationID != d.ID || got.Name != "QNAP" {
		t.Fatalf("primary after a settings save = %+v, %v, want it still following QNAP", got, err)
	}
}

func TestAPrimaryStopsFollowingItsDestinationWhenTheFieldMoves(t *testing.T) {
	svc, st, _ := newProbeSvc(t, nil)
	d, err := st.SaveDestination(store.OffsiteTarget{Name: "B2", Repo: "rclone:b2:bv", Immutable: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.PrimaryFromDestination(context.Background(), d, "vms"); err != nil {
		t.Fatal(err)
	}
	s, err := st.MutateSettings(func(s *store.Settings) error { s.VMsOffsite = "rest:http://other:8000/vms"; return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.syncPrimaryOffsiteTarget("vms", s); err != nil {
		t.Fatal(err)
	}
	got, _, err := st.FieldOffsiteTarget("vms")
	if err != nil || got.DestinationID != "" || got.Name != "vms" || got.Repo != "rest:http://other:8000/vms" {
		t.Fatalf("primary = %+v, %v, want a hand-typed primary named after the new location", got, err)
	}
	if v, err := svc.destinationView(d); err != nil || len(v.Domains) != 0 {
		t.Fatalf("B2 used by %v, %v, want no domain", v.Domains, err)
	}
}

func TestThePrimaryTakesTheFolderADestinationKeepsForTheDomain(t *testing.T) {
	svc, st, _ := newProbeSvc(t, nil)
	d, err := st.SaveDestination(store.OffsiteTarget{Name: "Mani", Repo: "s3:http://nas:9000/bv", CredsRef: "c1", Immutable: true})
	if err != nil {
		t.Fatal(err)
	}
	got, s, err := svc.PrimaryFromDestination(context.Background(), d, "config")
	if err != nil {
		t.Fatal(err)
	}
	const want = "s3:http://nas:9000/bv/selfbackup"
	if s.ConfigOffsite != want || !s.ConfigOffsiteImmutable {
		t.Fatalf("self-backup off-site field = %q, append-only %v, want %q and on", s.ConfigOffsite, s.ConfigOffsiteImmutable, want)
	}
	if got.Repo != want || got.SortOrder != 0 || got.DestinationID != d.ID || got.CredsRef != "c1" || !got.Immutable {
		t.Fatalf("primary = %+v, want it in the destination's folder following Mani", got)
	}
	if v, err := svc.destinationView(d); err != nil || !slices.Equal(v.Domains, []string{"config"}) {
		t.Fatalf("Mani used by %v, %v, want the self-backup", v.Domains, err)
	}
}

func TestAStaleFormCannotSwitchOffTheAppendOnlyFlagOfALinkedPrimary(t *testing.T) {
	svc, st, _ := newProbeSvc(t, nil)
	d, err := st.SaveDestination(store.OffsiteTarget{Name: "Box", Repo: "rest:http://box:8000/bv", Immutable: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.PrimaryFromDestination(context.Background(), d, "flash"); err != nil {
		t.Fatal(err)
	}
	linked, err := svc.linkedPrimaries()
	if err != nil {
		t.Fatal(err)
	}
	form := store.Settings{FlashOffsite: "rest:http://box:8000/bv/flash"}
	pinLinkedPrimaries(&form, linked)
	if !form.FlashOffsiteImmutable {
		t.Fatal("the form switched off the append-only flag of a primary that follows an append-only destination")
	}
	typed := store.Settings{FlashOffsite: "rest:http://elsewhere:8000/flash"}
	pinLinkedPrimaries(&typed, linked)
	if typed.FlashOffsiteImmutable {
		t.Fatal("a primary typed in elsewhere took the destination's flag")
	}
}

func TestATakeoverThatWouldLoseProtectionOrCannotSignInIsRefused(t *testing.T) {
	const repo = "rest:http://box:8000/bv/vms"
	svc, st, _ := newProbeSvc(t, map[string]bool{})
	guarded, err := st.CreateOffsiteTarget(store.OffsiteTarget{Domain: "vms", Name: "box", Repo: repo, Enabled: true, Immutable: true})
	if err != nil {
		t.Fatal(err)
	}
	plain, err := st.SaveDestination(store.OffsiteTarget{Name: "Box", Repo: "rest:http://box:8000/bv"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AdoptIntoDestination(context.Background(), plain.ID, guarded.ID); err == nil || !strings.Contains(err.Error(), "append-only") {
		t.Fatalf("taking an append-only target into a plain destination: %v", err)
	}
	locked, err := st.SaveDestination(store.OffsiteTarget{Name: "Locked box", Repo: "rest:http://box:8000/bv", Immutable: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AdoptIntoDestination(context.Background(), locked.ID, guarded.ID); err == nil || !strings.Contains(err.Error(), "does not open") {
		t.Fatalf("taking over a repository the sign-in cannot open: %v", err)
	}
	if got, _, _ := st.GetOffsiteTarget(guarded.ID); got.DestinationID != "" || got.Name != "box" {
		t.Fatalf("a refused takeover changed the target: %+v", got)
	}
}

func TestASectionRefusedForANestedLocationNamesThePlaceInTheWay(t *testing.T) {
	f := newPlacementFixture(t)
	s, _ := f.st.GetSettings()
	s.FlashOffsite = "s3:http://minio.example:9000/bv"
	if err := f.st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	d, err := f.st.SaveDestination(store.OffsiteTarget{Name: "MinIO", Repo: "s3:http://minio.example:9000/bv/box", Provider: "minio"})
	if err != nil {
		t.Fatal(err)
	}
	_, out := f.call(http.MethodPost, "/api/offsite/destinations/"+d.ID+"/domains/containers", nil)
	if out["code"] != "nested-location" || out["at"] != "s3:http://minio.example:9000/bv" {
		t.Fatalf("got %v, want the refusal to name the flash off-site field", out)
	}
}

func TestARestAddressIsTakenInTheFormsPeopleTypeIt(t *testing.T) {
	for typed, want := range map[string]string{
		"http://nas:8000/tower":          "http://nas:8000/tower",
		" rest:http://nas:8000/tower/ ":  "http://nas:8000/tower",
		"rest:https://nas/tower":         "https://nas/tower",
		"nas:8000/tower":                 "http://nas:8000/tower",
		"192.168.1.5:8000/tower":         "http://192.168.1.5:8000/tower",
		"https://bv:pw@nas:8000/tower":   "https://bv:pw@nas:8000/tower",
		"http://nas:8000/data-box/tower": "http://nas:8000/data-box/tower",
	} {
		got, err := restAddress(typed)
		if err != nil || got != want {
			t.Errorf("restAddress(%q) = %q, %v; want %q", typed, got, err, want)
		}
	}
}

func TestARestAddressRestServerCannotServeIsRefused(t *testing.T) {
	for _, typed := range []string{
		"",
		"rest:",
		"ftp://nas/tower",
		"http:///tower",
		"http://nas:8000/data",
		"rest:http://nas:8000/tower/config",
		"http://nas:8000/tower/snapshots/",
	} {
		if got, err := restAddress(typed); err == nil {
			t.Errorf("restAddress(%q) = %q, want a refusal", typed, got)
		}
	}
}

func TestANewRestDestinationStoresTheAddressResticReads(t *testing.T) {
	svc, _, _ := newConnectionSvc(t, func(string, []string) error { return nil })
	d, err := svc.SaveNewDestination(context.Background(), draftRequest{
		Provider: "rest", Name: "Box", Settings: map[string]string{"url": "rest:http://nas:8000/tower/", "user": "tower", "pass": "pw"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if d.Repo != "rest:http://nas:8000/tower" {
		t.Fatalf("repo = %q, want rest:http://nas:8000/tower", d.Repo)
	}
}

// fakeRestServer routes like rest-server: a repository is at most two folders
// deep, and a GET of its root answers 405. prefix is a path a reverse proxy in
// front of it strips.
func fakeRestServer(prefix string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := strings.CutPrefix(r.URL.Path, prefix)
		if !ok {
			http.NotFound(w, r)
			return
		}
		parts := strings.SplitN(p, "/", 4)
		if len(parts) == 4 && parts[3] == "" && r.Method == http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		http.NotFound(w, r)
	})
}

func TestARestDestinationTooDeepForItsSectionsIsRefusedAtTheTest(t *testing.T) {
	srv := httptest.NewServer(fakeRestServer(""))
	defer srv.Close()
	proxied := httptest.NewServer(fakeRestServer("/restic"))
	defer proxied.Close()

	svc, _, _ := newConnectionSvc(t, func(string, []string) error { return nil })
	ctx := context.Background()
	if err := svc.checkRestDepth(ctx, srv.URL+"/tower", "tower", "pw"); err != nil {
		t.Errorf("one folder deep: %v", err)
	}
	if err := svc.checkRestDepth(ctx, proxied.URL+"/restic/tower", "tower", "pw"); err != nil {
		t.Errorf("two folders behind a proxy prefix: %v", err)
	}
	_, err := svc.CheckDraft(ctx, draftRequest{Provider: "rest", Settings: map[string]string{"url": srv.URL + "/tower/bombvault", "user": "tower", "pass": "pw"}})
	if !errors.Is(err, errRestDestinationTooDeep) {
		t.Fatalf("two folders deep: %v, want errRestDestinationTooDeep", err)
	}
}

func TestARefusedRestLoginInTheWizardSaysToCheckTheLogin(t *testing.T) {
	f := newPlacementFixture(t)
	const repo = "rest:http://box:8000"
	f.eng.opens[repo] = false
	f.eng.openErr[repo] = errors.New("restic cat failed: Fatal: unable to open config file: unexpected HTTP response (401): 401 Unauthorized")

	for _, c := range []struct {
		settings map[string]string
		want     string
	}{
		{map[string]string{"url": "http://box:8000/", "user": "tower", "pass": "wrong"}, "refused this user name and password"},
		{map[string]string{"url": "http://box:8000/"}, "asks for a user name and password"},
	} {
		res := f.do("POST", "/api/offsite/drafts/check", map[string]any{"provider": "rest", "settings": c.settings})
		msg, _ := res["error"].(string)
		if res["ok"] != false || !strings.Contains(msg, c.want) || strings.Contains(msg, "credential set") {
			t.Errorf("check with %v = %v, want %q and nothing about saved rows", c.settings, res, c.want)
		}
	}
}
