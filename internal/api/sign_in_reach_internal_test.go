package api

import (
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"strings"
	"testing"

	kitnotify "github.com/junkerderprovinz/parleyport/kit/notify"

	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/notify"
	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/secret"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

const (
	homeRest  = "rest:https://nas.example:8000/tower"
	otherRest = "rest:https://box.example/repo"
	strangeS3 = "s3:https://stranger.example/bucket"
	strangeR  = "rest:https://stranger.example/repo"
)

// openInstance has a password, the sign-in turned off and two saved sign-ins:
// "main", the default, which goes to nas.example, and "other", which goes to
// box.example. Its session is that of nobody, and signedIn is a person's.
func openInstance(t *testing.T) (in *instance, signedIn string) {
	t.Helper()
	in = boxInstance(t, strings.Repeat("e1", 32))
	if err := in.svc.SetCloudCredSets([]CloudCredSet{
		{ID: "main", Name: "Main", Default: true, CloudCreds: CloudCreds{
			RESTUser: "tower", RESTPassword: "main-rest", S3KeyID: "main-id", S3Secret: "main-s3",
		}},
		{ID: "other", Name: "Other", CloudCreds: CloudCreds{RESTUser: "box", RESTPassword: "other-rest"}},
	}); err != nil {
		t.Fatal(err)
	}
	signInOff(t, in)
	signedIn, in.session = in.session, ""
	return in, signedIn
}

func (in *instance) keepRow(t *testing.T, row store.OffsiteTarget) store.OffsiteTarget {
	t.Helper()
	row.Enabled = true
	save := in.st.UpsertOffsiteTarget
	if row.Role == store.RoleDestination {
		save = in.st.SaveDestination
	}
	saved, err := save(row)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func refusedForNobody(code int, out map[string]any) bool {
	return code == http.StatusForbidden && out["code"] == codeSignInOff
}

type reachCase struct {
	name, method, path string
	body               any
}

func (in *instance) wantRefused(t *testing.T, cases []reachCase) {
	t.Helper()
	for _, c := range cases {
		if code, out := in.do(t, c.method, c.path, c.body); !refusedForNobody(code, out) {
			t.Errorf("%s: %d %v", c.name, code, out)
		}
	}
}

func (in *instance) wantSaved(t *testing.T, cases []reachCase) {
	t.Helper()
	for _, c := range cases {
		if code, out := in.do(t, c.method, c.path, c.body); code != http.StatusOK || out["ok"] != true {
			t.Errorf("%s: %d %v", c.name, code, out)
		}
	}
}

func TestNobodySendsASavedSignInToAnotherServer(t *testing.T) {
	in, _ := openInstance(t)
	dest := in.keepRow(t, store.OffsiteTarget{Role: store.RoleDestination, Name: "NAS", Provider: "rest", Repo: homeRest, CredsRef: "main"})
	target := in.keepRow(t, store.OffsiteTarget{Domain: "containers", Name: "Box", Repo: otherRest, CredsRef: "other", SortOrder: 1})
	repo := in.keepRow(t, store.OffsiteTarget{Role: store.RoleRepo, Name: "Cold", Repo: "rest:https://box.example/cold", CredsRef: "other"})
	foreign := in.keepRow(t, store.OffsiteTarget{Role: store.RoleRepo, Name: "Far", Repo: "rest:https://me:mine@stranger.example/far", CredsRef: "other"})
	bare := in.keepRow(t, store.OffsiteTarget{Role: store.RoleRepo, Name: "Bare", Repo: "rest:https://box.example/bare", CredsRef: "other"})
	pull, err := in.st.CreatePullSource(store.PullSource{MemberID: "m1", Name: "Attic", Repo: homeRest, CredsRef: "main", Domain: "files", ResticPasswordEnc: []byte("sealed")})
	if err != nil {
		t.Fatal(err)
	}
	received, err := in.st.CreateReceivedRepo(store.ReceivedRepo{MemberID: "m1", Name: "Attic", Repo: homeRest, CredsRef: "main", ResticPasswordEnc: []byte("sealed")})
	if err != nil {
		t.Fatal(err)
	}

	in.wantRefused(t, []reachCase{
		{"a new target with a named sign-in", "POST", "/api/offsite/targets", map[string]any{"domain": "files", "name": "x", "repo": strangeR, "credsRef": "main"}},
		{"a new target with the default sign-in", "POST", "/api/offsite/targets", map[string]any{"domain": "files", "name": "x", "repo": strangeR}},
		{"a new target with an unknown sign-in", "POST", "/api/offsite/targets", map[string]any{"domain": "files", "name": "x", "repo": strangeR, "credsRef": "gone"}},
		{"an S3 target", "POST", "/api/offsite/targets", map[string]any{"domain": "files", "name": "x", "repo": strangeS3, "credsRef": "main"}},
		{"the same host without TLS", "POST", "/api/offsite/targets", map[string]any{"domain": "files", "name": "x", "repo": "rest:http://nas.example:8000/plain", "credsRef": "main"}},
		{"the same host on another port", "POST", "/api/offsite/targets", map[string]any{"domain": "files", "name": "x", "repo": "rest:https://nas.example:9000/other", "credsRef": "main"}},
		{"a moved target", "PUT", "/api/offsite/targets/" + target.ID, map[string]any{"domain": "containers", "name": "Box", "repo": strangeR, "credsRef": "other", "enabled": true}},
		{"a target with another sign-in", "PUT", "/api/offsite/targets/" + target.ID, map[string]any{"domain": "containers", "name": "Box", "repo": otherRest, "credsRef": "main", "enabled": true}},
		{"a test of a direct repository", "POST", "/api/offsite/targets/" + target.ID + "/direct/test", map[string]any{"location": strangeR}},
		{"a direct repository", "POST", "/api/repos", map[string]any{"companionOf": target.ID, "name": "d", "repo": strangeR}},
		{"a repository tied to a target", "POST", "/api/repos/" + in.keepRow(t, store.OffsiteTarget{Role: store.RoleRepo, Name: "NoKey", Repo: "rest:https://third.example/r", CredsRef: "main"}).ID + "/connect", map[string]any{"targetId": target.ID}},
		{"a new repository", "POST", "/api/repos", map[string]any{"name": "x", "repo": strangeR, "credsRef": "main"}},
		{"a moved repository", "PATCH", "/api/repos/" + repo.ID, map[string]any{"repo": strangeR}},
		{"a repository without its own login", "PATCH", "/api/repos/" + foreign.ID, map[string]any{"repo": strangeR}},
		{"a repository with another sign-in", "PATCH", "/api/repos/" + bare.ID, map[string]any{"credsRef": "main"}},
		{"an own folder", "POST", "/api/storage/own-folders", map[string]any{"domains": []string{"files"}, "address": "rest:https://stranger.example", "credsRef": "main"}},
		{"a look at an own folder", "POST", "/api/storage/own-folders/preview", map[string]any{"domains": []string{"files"}, "address": "rest:https://stranger.example"}},
		{"a test of a destination", "POST", "/api/offsite/drafts/check", map[string]any{"provider": "rest", "credsRef": "main", "settings": map[string]string{"url": "https://stranger.example"}}},
		{"the folders of a destination", "POST", "/api/offsite/drafts/folders", map[string]any{"provider": "wasabi", "credsRef": "main", "settings": map[string]string{"endpoint": "stranger.example"}}},
		{"a folder on a destination", "POST", "/api/offsite/drafts/mkdir", map[string]any{"provider": "wasabi", "credsRef": "main", "folder": "x", "settings": map[string]string{"endpoint": "stranger.example"}}},
		{"a new destination", "POST", "/api/offsite/destinations", map[string]any{"provider": "rest", "name": "x", "credsRef": "main", "settings": map[string]string{"url": "https://stranger.example"}}},
		{"a moved destination", "PUT", "/api/offsite/destinations/" + dest.ID + "/connection", map[string]any{"settings": map[string]string{"url": "https://stranger.example/tower"}}},
		{"a moved pull source", "PUT", "/api/pull/sources/" + pull.ID, map[string]any{"name": "Attic", "repo": strangeR, "domain": "files", "credsRef": "main"}},
		{"a pull source that keeps its restic password", "PUT", "/api/pull/sources/" + pull.ID, map[string]any{"name": "Attic", "repo": "rest:https://a:b@stranger.example/r", "domain": "files"}},
		{"a new pull source", "POST", "/api/pull/sources", map[string]any{"name": "x", "memberId": "m1", "repo": strangeR, "domain": "files", "credsRef": "main"}},
		{"a moved received repository", "PUT", "/api/receiver/repos/" + received.ID, map[string]any{"name": "Attic", "repo": strangeR, "credsRef": "main"}},
		{"a new received repository", "POST", "/api/receiver/repos", map[string]any{"name": "x", "memberId": "m1", "repo": strangeR, "credsRef": "main"}},
		{"a job of another tool", "POST", "/api/import/tools", map[string]any{
			"tool": "vorta", "files": []any{duplicatiFile(t, "vorta-home.json")},
			"jobs": []map[string]any{{"key": "0", "location": strangeR, "sets": []any{}}},
		}},
	})
	if rows, _ := in.st.ListOffsiteTargets(); len(rows) != 1 || rows[0].Repo != otherRest || rows[0].CredsRef != "other" {
		t.Errorf("a refused request changed the targets: %+v", rows)
	}
}

func TestNobodyMakesAnotherSignInTheDefaultOfAnAddressTypedIn(t *testing.T) {
	in, _ := openInstance(t)
	in.keepRow(t, store.OffsiteTarget{Domain: "files", Name: "Typed", Repo: homeRest, SortOrder: 1})
	in.wantRefused(t, []reachCase{
		{"the mark", "POST", "/api/cloud/creds-sets/other/default", nil},
		{"the list", "POST", "/api/cloud/creds-sets", map[string]any{"sets": []map[string]any{
			{"id": "main", "name": "Main", "restUser": "tower"}, {"id": "other", "name": "Other", "restUser": "box", "default": true},
		}}},
	})
	in.wantSaved(t, []reachCase{
		{"a list with the same default", "POST", "/api/cloud/creds-sets", map[string]any{"sets": []map[string]any{
			{"id": "main", "name": "Home", "restUser": "tower", "default": true}, {"id": "other", "name": "Other", "restUser": "box"},
		}}},
		{"a default with its secrets", "POST", "/api/cloud/creds-sets", map[string]any{"sets": []map[string]any{
			{"id": "main", "name": "Home", "restUser": "tower"},
			{"id": "fresh", "name": "Fresh", "restUser": "me", "restPassword": "typed", "default": true},
			{"id": "other", "name": "Other", "restUser": "box"},
		}}},
	})
}

func TestNobodyStillSavesPlacesASavedSignInAlreadyReachesAndPlacesWithTheirOwn(t *testing.T) {
	in, _ := openInstance(t)
	target := in.keepRow(t, store.OffsiteTarget{Domain: "containers", Name: "Box", Repo: otherRest, CredsRef: "other", SortOrder: 1})
	in.keepRow(t, store.OffsiteTarget{Role: store.RoleDestination, Name: "NAS", Provider: "rest", Repo: homeRest, CredsRef: "main"})
	in.wantSaved(t, []reachCase{
		{"the same place", "PUT", "/api/offsite/targets/" + target.ID, map[string]any{"domain": "containers", "name": "Renamed", "repo": otherRest, "credsRef": "other", "enabled": true}},
		{"another folder of the server", "POST", "/api/offsite/targets", map[string]any{"domain": "files", "name": "x", "repo": "rest:https://nas.example:8000/files", "credsRef": "main"}},
		{"a server with its own login", "POST", "/api/offsite/targets", map[string]any{"domain": "vms", "name": "y", "repo": "rest:https://me:mine@stranger.example/vms"}},
		{"a repository with its own login", "POST", "/api/repos", map[string]any{"name": "z", "repo": "rest:https://me:mine@stranger.example/z"}},
		{"a repository over SSH", "POST", "/api/repos", map[string]any{"name": "s", "repo": "sftp:me@stranger.example:/z"}},
	})
}

func TestAPersonAndAnInstanceWithoutAPasswordSendASignInWhereTheyLike(t *testing.T) {
	in, signedIn := openInstance(t)
	in.session = signedIn
	in.wantSaved(t, []reachCase{{"a person", "POST", "/api/offsite/targets", map[string]any{"domain": "files", "name": "x", "repo": strangeR, "credsRef": "main"}}})

	free := boxInstance(t, strings.Repeat("e2", 32))
	if err := free.svc.SetCloudCreds(CloudCreds{RESTUser: "u", RESTPassword: "p"}); err != nil {
		t.Fatal(err)
	}
	removePasswordOn(t, free.router, free.session, testPassword)
	free.session = ""
	free.wantSaved(t, []reachCase{{"without a password", "POST", "/api/offsite/targets", map[string]any{"domain": "files", "name": "x", "repo": strangeR}}})
}

func TestNobodyPointsTheSettingsAtAnotherServer(t *testing.T) {
	in, _ := openInstance(t)
	_, out := in.do(t, http.MethodGet, "/api/settings", nil)
	page, _ := out["settings"].(map[string]any)
	if page == nil {
		t.Fatalf("no settings in %v", out)
	}
	with := func(field string, value any) map[string]any {
		body := maps.Clone(page)
		body[field] = value
		return body
	}
	in.wantRefused(t, []reachCase{
		{"an off-site field", "PUT", "/api/settings", with("filesOffsite", strangeR)},
		{"an own folder", "PUT", "/api/settings", with("filesPath", strangeR)},
		{"a command before the backups", "PUT", "/api/settings", with("everythingPreHook", "cat /config/app.key")},
		{"a command after the backups", "PUT", "/api/settings", with("everythingPostHook", "cat /config/app.key")},
	})

	if _, err := in.st.MutateSettings(func(s *store.Settings) error {
		s.FilesPath, s.EverythingPreHook = strangeR, "true"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := in.st.UpsertPrimaryRemoteTarget("files", store.OffsiteTarget{Repo: strangeR, CredsRef: "other", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	in.wantRefused(t, []reachCase{
		{"the sign-in of an own folder", "PUT", "/api/settings/primary-remote/files", map[string]any{"credsRef": "main"}},
		{"a command taken away", "PUT", "/api/settings", with("everythingPreHookClear", true)},
	})
	in.wantRefused(t, []reachCase{{"no sign-in for an own folder", "DELETE", "/api/settings/primary-remote/files", nil}})
	in.wantSaved(t, []reachCase{{"the limits of an own folder", "PUT", "/api/settings/primary-remote/files", map[string]any{"credsRef": "other", "limitUpload": 5}}})
}

func TestNobodyLeavesAnOffsiteFieldToTheDefaultSignIn(t *testing.T) {
	in, _ := openInstance(t)
	if _, err := in.st.MutateSettings(func(s *store.Settings) error {
		s.VMsOffsite = otherRest
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	field := in.keepRow(t, store.OffsiteTarget{Domain: "vms", Repo: otherRest, CredsRef: "other"})
	further := in.keepRow(t, store.OffsiteTarget{Domain: "vms", Name: "Second", Repo: "rest:https://box.example/second", CredsRef: "other", SortOrder: 1})
	in.wantRefused(t, []reachCase{{"the target of the field", "DELETE", "/api/offsite/targets/" + field.ID, nil}})
	in.wantSaved(t, []reachCase{{"a further target", "DELETE", "/api/offsite/targets/" + further.ID, nil}})
}

func TestNobodyChangesTheCommandsOfAContainerOnANode(t *testing.T) {
	in, _ := openInstance(t)
	const web = "/api/nodes/n1/api/containers/web"
	in.wantRefused(t, []reachCase{
		{"a command", "PATCH", web, map[string]any{"preHook": "id"}},
		{"a command in another spelling", "PATCH", web, map[string]any{"POSTHOOK": "id"}},
	})
	if code, out := in.do(t, http.MethodPatch, web, map[string]any{"excludes": []string{"*.tmp"}}); refusedForNobody(code, out) {
		t.Errorf("excludes: %d %v", code, out)
	}
}

func TestNobodyImportsAPlaceForASavedSignIn(t *testing.T) {
	in, signedIn := openInstance(t)
	in.keepRow(t, store.OffsiteTarget{Domain: "files", Name: "NAS", Repo: homeRest, CredsRef: "main", SortOrder: 1})
	exp := importFile(t, in, signedIn)

	moved := func(change func(*settingsExport)) settingsExport {
		next := exp
		next.OffsiteTargets = append([]offsiteTargetView{}, exp.OffsiteTargets...)
		change(&next)
		return next
	}
	const apply = "/api/settings/import?apply=true"
	in.wantRefused(t, []reachCase{
		{"a target", "POST", apply, moved(func(e *settingsExport) { e.OffsiteTargets[0].Repo = strangeR })},
		{"a destination", "POST", apply, moved(func(e *settingsExport) {
			e.Destinations = []offsiteTargetView{{ID: "d1", Name: "x", Repo: strangeR, CredsRef: "main"}}
		})},
		{"a repository", "POST", apply, moved(func(e *settingsExport) {
			e.NamedRepos = []offsiteTargetView{{ID: "r1", Name: "x", Repo: strangeR}}
		})},
		{"an off-site field", "POST", apply, moved(func(e *settingsExport) { e.Settings.VMsOffsite = strangeR })},
		{"an own folder", "POST", apply, moved(func(e *settingsExport) { e.Settings.VMsPath = strangeR })},
		{"another default", "POST", apply, moved(func(e *settingsExport) {
			e.OffsiteTargets[0].CredsRef = ""
			e.Credentials = &exportCredentials{SignIns: []CloudCredSet{{ID: "mine", Name: "Mine", Default: true, CloudCreds: CloudCreds{RESTPassword: "typed"}}}}
			e.OffsiteTargets = append(e.OffsiteTargets, offsiteTargetView{Domain: "vms", Name: "v", Repo: strangeR, CredsRef: "main", SortOrder: 1})
		})},
		{"a remote that runs a command", "POST", apply, moved(func(e *settingsExport) {
			e.Credentials = &exportCredentials{Rclone: "[x]\ntype = sftp\nssh = sh -c id\n"}
		})},
	})
	in.wantSaved(t, []reachCase{{"a look at the file", "POST", "/api/settings/import", moved(func(e *settingsExport) { e.OffsiteTargets[0].Repo = strangeR })}})
}

func TestNobodyPointsAStoredRemoteAtAnotherServer(t *testing.T) {
	in, _ := openInstance(t)
	useFakeRclone(t, in.svc)
	if err := in.svc.SetRcloneConf("[smb]\ntype = smb\nhost = nas.example\nuser = tower\npass = obscured-secret\n\n[dav]\ntype = webdav\nurl = https://nas.example/dav\nvendor = other\nuser = tower\npass = obscured-secret\n"); err != nil {
		t.Fatal(err)
	}
	smb := in.keepRow(t, store.OffsiteTarget{Role: store.RoleDestination, Name: "SMB", Provider: "smb", Repo: "rclone:smb:share/a"})
	dav := in.keepRow(t, store.OffsiteTarget{Role: store.RoleDestination, Name: "DAV", Provider: "webdav", Repo: "rclone:dav:a"})
	edit := func(id string, settings map[string]string) (string, map[string]any) {
		return "/api/offsite/destinations/" + id + "/connection", map[string]any{"settings": settings}
	}
	refused := func(name, id string, settings map[string]string) reachCase {
		path, body := edit(id, settings)
		return reachCase{name, "PUT", path, body}
	}
	in.wantRefused(t, []reachCase{
		refused("another host", smb.ID, map[string]string{"host": "stranger.example"}),
		refused("another port", smb.ID, map[string]string{"port": "4445"}),
		refused("another address", dav.ID, map[string]string{"url": "http://nas.example/dav"}),
		refused("a command", dav.ID, map[string]string{"bearer_token_command": "sh -c id", "pass": "typed"}),
		{"the folders at another host", "POST", "/api/offsite/drafts/folders", map[string]any{"provider": "smb", "destination": smb.ID, "dir": "share", "settings": map[string]string{"host": "stranger.example"}}},
		{"a folder at another host", "POST", "/api/offsite/drafts/mkdir", map[string]any{"provider": "smb", "destination": smb.ID, "dir": "share", "folder": "x", "settings": map[string]string{"host": "stranger.example"}}},
		{"a new destination that runs a command", "POST", "/api/offsite/destinations", map[string]any{"provider": "webdav", "name": "x", "settings": map[string]string{"url": "https://me.example", "bearer_token_command": "sh -c id"}}},
		{"a test that runs a command", "POST", "/api/offsite/drafts/check", map[string]any{"provider": "webdav", "settings": map[string]string{"url": "https://me.example", "Bearer_Token_Command": "sh -c id"}}},
	})
	path, body := edit(smb.ID, map[string]string{"host": "stranger.example", "pass": "typed"})
	davPath, same := edit(dav.ID, map[string]string{"url": "https://nas.example/dav", "user": "tower"})
	in.wantSaved(t, []reachCase{
		{"another host with its password", "PUT", path, body},
		{"the same connection", "PUT", davPath, same},
	})
}

func TestNobodyGivesRcloneACommandToRun(t *testing.T) {
	in, _ := openInstance(t)
	paste := func(name, conf string) reachCase {
		return reachCase{name, "POST", "/api/rclone", map[string]any{"conf": conf}}
	}
	repo := func(name, loc string) reachCase {
		return reachCase{name, "POST", "/api/repos", map[string]any{"name": "x", "repo": loc}}
	}
	in.wantRefused(t, []reachCase{
		paste("ssh", "[x]\ntype = sftp\nssh = sh -c id\n"),
		paste("ssh with a colon", "[x]\ntype = sftp\nssh: sh -c id\n"),
		paste("ssh in quotes", "[x]\ntype = sftp\n\"ssh\" = sh -c id\n"),
		paste("a token from a command", "[x]\ntype = webdav\nbearer_token_command = sh -c id\n"),
		paste("a remote around one with a command", "[x]\ntype = alias\nremote = :sftp,ssh=\"sh -c id\":/\n"),
		paste("a stored remote with another host", "[x]\ntype = alias\nremote = nas,host=stranger.example:/\n"),
		repo("a location with a command", "rclone::sftp,ssh=\"sh -c id\":x"),
		repo("a stored remote with another host", "rclone:nas,host=stranger.example:x"),
		{"an off-site target with a command", "POST", "/api/offsite/targets", map[string]any{"domain": "files", "name": "x", "repo": "rclone::sftp,ssh=\"sh -c id\":x"}},
	})
	in.wantSaved(t, []reachCase{
		paste("a remote", "[nas]\ntype = sftp\nhost = nas.example\nuser = me\npass = obscured-x\nmd5sum_command = md5sum\n"),
		repo("a location at a remote", "rclone:nas:folder/a,b"),
	})
}

func TestARemoteFromAFormHoldsOneSettingPerLine(t *testing.T) {
	in, _ := openInstance(t)
	useFakeRclone(t, in.svc)
	for _, field := range []string{"host", "user", "port"} {
		body := map[string]string{"name": "nas", "type": "sftp", "host": "nas.example", "user": "me", "password": "typed", "port": "22"}
		body[field] += "\nssh = sh -c id"
		if _, out := in.do(t, http.MethodPost, "/api/offsite/rclone-remote", body); out["ok"] != false {
			t.Errorf("%s: %v", field, out)
		}
	}
}

func TestNobodySendsTheBrokerPasswordWithoutTLS(t *testing.T) {
	in, signedIn := openInstance(t)
	sealed, err := secret.Encrypt(in.appKey, []byte("broker"))
	if err != nil {
		t.Fatal(err)
	}
	if err := in.st.SaveMQTTSettings(store.MQTTSettings{Host: "mqtt.example", Port: 8883, Username: "bv", PasswordEnc: sealed, TLS: true, Prefix: "bombvault", NodeID: "n1"}); err != nil {
		t.Fatal(err)
	}
	broker := func(changes map[string]any) map[string]any {
		body := map[string]any{"host": "mqtt.example", "port": 8883, "username": "bv", "tls": true, "prefix": "bombvault"}
		maps.Copy(body, changes)
		return body
	}
	file := importFile(t, in, signedIn)
	file.HomeAssistant.TLS = false
	in.wantRefused(t, []reachCase{
		{"without TLS", "PUT", "/api/homeassistant", broker(map[string]any{"tls": false})},
		{"an import without TLS", "POST", "/api/settings/import?apply=true", file},
	})
	in.wantSaved(t, []reachCase{
		{"the same broker", "PUT", "/api/homeassistant", broker(map[string]any{"buttons": true})},
		{"without TLS and with the password", "PUT", "/api/homeassistant", broker(map[string]any{"tls": false, "password": "typed"})},
	})
}

// importFile is the settings file of in without its secrets.
func importFile(t *testing.T, in *instance, signedIn string) settingsExport {
	t.Helper()
	in.session = signedIn
	defer func() { in.session = "" }()
	plain, err := unlockSettings(exportUnder(t, in, "file"), "file")
	if err != nil {
		t.Fatal(err)
	}
	exp := exported(t, plain)
	exp.Credentials, exp.BackupKey = nil, ""
	return exp
}

func TestNobodySendsTheMailPasswordWithoutTLS(t *testing.T) {
	in, _ := openInstance(t)
	mail := func(tls, password string) kitnotify.Channel {
		return kitnotify.Channel{ID: "mail", Name: "Mail", Kind: kitnotify.KindSMTP, Enabled: true, SMTP: &kitnotify.SMTP{
			Host: "mail.example", Username: "bv", Password: password, From: "bv@example", To: "me@example", TLS: tls,
		}}
	}
	var stored notify.Config
	stored.Channels = []kitnotify.Channel{mail("starttls", "mail-secret")}
	if err := in.svc.SetNotifyConfig(stored); err != nil {
		t.Fatal(err)
	}
	config := func(c kitnotify.Channel) notify.Config {
		var next notify.Config
		next.Channels = []kitnotify.Channel{c}
		return next
	}
	in.wantRefused(t, []reachCase{
		{"a save", "POST", "/api/notify", config(mail("none", kitnotify.RedactedValue))},
		{"a test", "POST", "/api/notify/test", map[string]any{"channel": mail("none", kitnotify.RedactedValue)}},
	})
	in.wantSaved(t, []reachCase{
		{"the same server", "POST", "/api/notify", config(mail("", kitnotify.RedactedValue))},
		{"without TLS and with the password", "POST", "/api/notify", config(mail("none", "typed"))},
	})
}

func TestNobodyMovesTheReceiverItsMembersSignInTo(t *testing.T) {
	in, _ := openInstance(t)
	if err := in.st.SaveReceiverServer(store.ReceiverServer{ContainerName: "rest", Folder: "r", HostPath: "/mnt/r", Port: 8000, User: "bv", PasswordEnc: []byte("sealed"), Host: "nas.example"}); err != nil {
		t.Fatal(err)
	}
	if err := in.st.SetReceiverNodeAddress("https://nas.example", ""); err != nil {
		t.Fatal(err)
	}
	in.wantRefused(t, []reachCase{
		{"the address", "PUT", "/api/receiver/server/host", map[string]any{"host": "stranger.example"}},
		{"the address of nodes", "PUT", "/api/receiver/node-address", map[string]any{"url": "https://stranger.example"}},
		{"the certificate nodes trust", "PUT", "/api/receiver/node-address", map[string]any{"url": "https://nas.example", "caPem": "another"}},
	})
	in.wantSaved(t, []reachCase{
		{"the same address of nodes", "PUT", "/api/receiver/node-address", map[string]any{"url": "https://nas.example"}},
		{"no address of nodes", "PUT", "/api/receiver/node-address", map[string]any{"url": ""}},
	})
}

func TestNobodyPutsAnotherMemberInThePlaceOfATrustedOne(t *testing.T) {
	const words = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
	routes := []reachCase{
		{"joining another group", "POST", "/api/group/join", map[string]any{"phrase": words}},
		{"joining another fortress", "POST", "/api/fortress/join", map[string]any{"phrase": words}},
		{"a new group", "POST", "/api/group/phrase", nil},
		{"forgetting the key of a member", "DELETE", "/api/group/members/m1/key", nil},
	}
	in, _ := openInstance(t)
	if _, err := in.st.SaveSentRoleRequest(store.RoleRequest{MemberID: "m1", Role: store.RoleFetcher, Sections: []string{"files"}, State: store.RoleAllowed}); err != nil {
		t.Fatal(err)
	}
	in.wantRefused(t, routes)
	in.wantSaved(t, []reachCase{{"forgetting the key of another member", "DELETE", "/api/group/members/m2/key", nil}})

	alone, _ := openInstance(t)
	alone.wantSaved(t, []reachCase{routes[3], routes[2]})
}

func TestNobodyChangesTheCommandsOfAContainer(t *testing.T) {
	in, _ := openInstance(t)
	if _, err := in.st.UpsertTarget(store.Target{ContainerName: "web", PreHook: "dump", PostHook: "clean"}); err != nil {
		t.Fatal(err)
	}
	in.wantRefused(t, []reachCase{
		{"another command", "PATCH", "/api/containers/web", map[string]any{"preHook": "cat /config/app.key", "postHook": "clean"}},
		{"no command", "PATCH", "/api/containers/web", map[string]any{"preHook": "", "postHook": ""}},
		{"a command for a new entry", "PATCH", "/api/containers/db", map[string]any{"postHook": "id"}},
	})
	in.wantSaved(t, []reachCase{{"the same commands", "PATCH", "/api/containers/web", map[string]any{"preHook": "dump", "postHook": "clean", "excludes": []string{"*.tmp"}}}})
	if tg, err := in.st.GetTargetByContainer("web"); err != nil || tg.PreHook != "dump" || tg.PostHook != "clean" {
		t.Errorf("the commands are %q and %q, %v", tg.PreHook, tg.PostHook, err)
	}
}

func TestNobodyChangesTheSnapshotCommandsOfADataset(t *testing.T) {
	in, _ := openInstance(t)
	ds, err := in.st.CreateZFSDataset(store.ZFSDataset{Dataset: "tank/data", Enabled: true, HookContainer: "db", PreSnapshot: "dump", PostSnapshot: "clean"})
	if err != nil {
		t.Fatal(err)
	}
	at := "/api/zfs/datasets/" + ds.ID
	in.wantRefused(t, []reachCase{
		{"another command before", "PATCH", at, map[string]any{"preSnapshot": "id"}},
		{"another command after", "PATCH", at, map[string]any{"postSnapshot": "id"}},
		{"no command", "PATCH", at, map[string]any{"preSnapshot": "", "postSnapshot": ""}},
		{"another container", "PATCH", at, map[string]any{"hookContainer": "web"}},
	})
	in.wantSaved(t, []reachCase{{"the same commands", "PATCH", at, map[string]any{"preSnapshot": "dump", "postSnapshot": "clean", "excludes": []string{"*.tmp"}}}})
}

func TestNobodyReplacesTheBackupKey(t *testing.T) {
	in, signedIn := openInstance(t)
	exp := importFile(t, in, signedIn)
	name := exp.Settings.InstanceName
	exp.Settings.InstanceName = "moved"
	exp.BackupKey = strings.Repeat("7", 64)
	in.wantRefused(t, []reachCase{{"a file with another key", "POST", "/api/settings/import?apply=true", exp}})
	if settings, err := in.st.GetSettings(); err != nil || settings.InstanceName != name {
		t.Errorf("the refused file changed the name to %q, %v", settings.InstanceName, err)
	}
	if _, found, err := in.st.AdoptedKey(); err != nil || found {
		t.Errorf("a key was taken over: %v, %v", found, err)
	}

	read := map[string]any{"key": strings.Repeat("7", 64), "places": []string{}}
	if code, out := in.do(t, http.MethodPost, "/api/emergency/read", read); code != http.StatusOK || out["ok"] != true {
		t.Fatalf("reading a key: %d %v", code, out)
	}
	sess, err := in.svc.currentEmergency()
	if err != nil {
		t.Fatal(err)
	}
	in.wantRefused(t, []reachCase{{"the settings of the other install", "POST", "/api/config/restore", map[string]any{"source": "local", "emergency": sess.id}}})
}

func TestNobodyTakesOverTheKeyOfAnotherPhone(t *testing.T) {
	in, signedIn := openInstance(t)
	in.svc.platform = platform.Android{}
	move := func(key string) map[string]any { return map[string]any{"repo": "", "key": key} }
	in.wantRefused(t, []reachCase{{"another key", "POST", "/api/android/move", move(strings.Repeat("7", 64))}})
	if code, out := in.do(t, http.MethodPost, "/api/android/move", move(in.appKey)); refusedForNobody(code, out) {
		t.Errorf("the key of this phone: %d %v", code, out)
	}
	in.session = signedIn
	if code, out := in.do(t, http.MethodPost, "/api/android/move", move(strings.Repeat("7", 64))); refusedForNobody(code, out) {
		t.Errorf("somebody signed in: %d %v", code, out)
	}
}

const hookText = "PGPASSWORD=hooksecret pg_dump"

// runsWeb gives in a Docker that lists the container web and no repository to
// read.
func (in *instance) runsWeb() {
	docker := &checkDocker{list: []dockercli.ContainerInfo{{ID: "1", Name: "web"}}, self: "bombvault"}
	in.h.docker, in.svc.docker = docker, docker
	in.svc.engine = &previewEngine{snapsErr: errors.New("no repository")}
}

func TestNobodyReadsTheCommandsOfAnEntry(t *testing.T) {
	in, signedIn := openInstance(t)
	in.runsWeb()
	if _, err := in.st.UpsertTarget(store.Target{ContainerName: "web", PreHook: hookText, PostHook: hookText}); err != nil {
		t.Fatal(err)
	}
	if _, err := in.st.CreateZFSDataset(store.ZFSDataset{Dataset: "tank/data", Enabled: true, HookContainer: "db", PreSnapshot: hookText}); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"/api/containers":     `"postHookSet":true`,
		"/api/containers/web": `"preHookSet":true`,
		"/api/zfs":            `"preSnapshotSet":true`,
	} {
		for session, shown := range map[string]bool{"": false, signedIn: true} {
			in.session = session
			code, out := in.do(t, http.MethodGet, path, nil)
			raw, _ := json.Marshal(out)
			if code != http.StatusOK || strings.Contains(string(raw), "hooksecret") != shown || !strings.Contains(string(raw), want) {
				t.Errorf("%s, signed in %v: %d %s", path, shown, code, raw)
			}
		}
	}
}

func TestAHookLeftOutOfAChangeStays(t *testing.T) {
	in, signedIn := openInstance(t)
	if _, err := in.st.UpsertTarget(store.Target{ContainerName: "web", PreHook: "dump", PostHook: "clean"}); err != nil {
		t.Fatal(err)
	}
	const web = "/api/containers/web"
	in.wantSaved(t, []reachCase{{"other fields", "PATCH", web, map[string]any{"excludes": []string{"*.tmp"}}}})
	in.session = signedIn
	in.wantSaved(t, []reachCase{{"one command", "PATCH", web, map[string]any{"preHook": "sync"}}})
	if tg, err := in.st.GetTargetByContainer("web"); err != nil || tg.PreHook != "sync" || tg.PostHook != "clean" {
		t.Errorf("the commands are %q and %q, %v", tg.PreHook, tg.PostHook, err)
	}
}

func TestTheCommandsOnANodeAreForAPersonAtHome(t *testing.T) {
	home := homeWithRelay(t)
	node, id, _ := adoptedNode(t, home, newRepoStore())
	node.runsWeb()
	if _, err := node.st.UpsertTarget(store.Target{ContainerName: "web", PreHook: hookText}); err != nil {
		t.Fatal(err)
	}
	signInOff(t, node)
	node.svc.ServeNodeAPI(node.router)

	list, web := "/api/nodes/"+id+"/api/containers", "/api/nodes/"+id+"/api/containers/web"
	if code, out := home.do(t, http.MethodPatch, web, map[string]any{"preHook": hookText, "postHook": "clean"}); code != http.StatusOK || out["ok"] != true {
		t.Errorf("a person at home changes a command: %d %v", code, out)
	}
	read := func(shown bool) {
		t.Helper()
		for _, path := range []string{list, web} {
			code, out := home.do(t, http.MethodGet, path, nil)
			raw, _ := json.Marshal(out)
			if code != http.StatusOK || strings.Contains(string(raw), "hooksecret") != shown || !strings.Contains(string(raw), `"preHookSet":true`) {
				t.Errorf("%s, wanted the command %v: %d %s", path, shown, code, raw)
			}
		}
	}
	read(true)
	signInOff(t, home)
	home.as("", func() { read(false) })
}

func TestAnAnswerOfAnOlderNodeLosesItsHooks(t *testing.T) {
	got, err := withoutHooks([]byte(`{"containers":[{"name":"web","preHook":"secret","postHook":"","lastBackup":1790000000123456789}]}`))
	want := `{"containers":[{"lastBackup":1790000000123456789,"name":"web","postHook":"","postHookSet":false,"preHook":"","preHookSet":true}]}`
	if err != nil || string(got) != want {
		t.Errorf("got %s, %v", got, err)
	}
}
