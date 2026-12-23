package api

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/remotes"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestAnEndedSignInIsToldFromAPlaceThatIsAway(t *testing.T) {
	for _, msg := range []string{
		`rclone about: 2026/12/20 10:00:00 CRITICAL: Failed to about: couldn't fetch token: invalid_grant: maybe token expired? - try refreshing with "rclone config reconnect gdrive:"`,
		`token expired and there's no refresh token - manually refresh with "rclone config reconnect box:"`,
		"trust token expired, please reauth",
		"sign in failed: incorrect username or password",
		"login with previous auth keys failed: Invalid or expired user session, please relogin",
		"pcloud error: Log in failed. (2000)",
		"unauthenticated: Must be authenticated to use '/drive' syntax",
		"list failed: 401 Unauthorized",
		"unexpected status code (401) response while doing GET to https://api.put.io/v2/account/info",
		"Incorrect login credentials. Please try again (Code=8002, Status=422)",
		"pd api: authentication failed",
		"kDrive error: error (not_authorized: Authorization required )",
		"expired_access_token/",
		"couldn't connect SSH: ssh: handshake failed: ssh: unable to authenticate, attempted methods [none password], no supported methods remain",
		"couldn't connect SMB: response error: The attempted logon is invalid. This is either due to a bad username or authentication information.",
		"operation error S3: ListObjectsV2, https response error StatusCode: 403, api error InvalidAccessKeyId: The key does not exist",
	} {
		if !isSignedOut(errors.New(msg)) {
			t.Errorf("not taken as an ended sign-in: %s", msg)
		}
	}
	for _, msg := range []string{
		`couldn't fetch token: Post "https://oauth2.googleapis.com/token": dial tcp: lookup oauth2.googleapis.com: no such host`,
		"login failed: dial tcp 10.0.0.1:443: i/o timeout",
		"failed to authenticate: net/http: TLS handshake timeout",
		"couldn't fetch token: oauth2: cannot fetch token: 503 Service Unavailable",
		"googleapi: Error 403: The user's Drive storage quota has been exceeded., storageQuotaExceeded",
		"error listing: directory not found",
		"the remote did not answer in time",
		"couldn't connect SMB: dial tcp 192.168.1.4:4401: connect: connection refused",
	} {
		if isSignedOut(errors.New(msg)) {
			t.Errorf("taken as an ended sign-in: %s", msg)
		}
	}
	if isSignedOut(nil) {
		t.Error("no error is an ended sign-in")
	}
}

func TestTheRoomOfAPlaceSaysThatItsSignInEnded(t *testing.T) {
	f := newPhoneFixture(t)
	row, err := f.st.UpsertOffsiteTarget(store.OffsiteTarget{Role: store.RoleRepo, Name: "cloud", Repo: "rclone:cloud:phone", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	said := errors.New("rclone about: trust token expired, please reauth")
	f.svc.rcloneAbout = func(context.Context, string) (aboutResult, error) { return aboutResult{}, said }

	if out := f.do(http.MethodGet, "/api/android/storage?repo="+row.ID, nil); out["ok"] != false || out["code"] != codeSignedOut {
		t.Errorf("an ended sign-in answered %v", out)
	}
	said = errors.New("rclone about: dial tcp: lookup icloud.com: no such host")
	if out := f.do(http.MethodGet, "/api/android/storage?repo="+row.ID, nil); out["ok"] != false || out["code"] != nil {
		t.Errorf("a place that is away answered %v", out)
	}
}

func TestAPlaceThatReportsNoRoomIsAskedWhetherTheSignInHolds(t *testing.T) {
	svc, place := phonePlace(t, "koofr", "phone", map[string]string{"user": "anna@example.org", "password": "pw"})
	svc.rcloneAbout = func(context.Context, string) (aboutResult, error) { return aboutResult{}, errAboutUnsupported }

	if _, err := svc.androidRoom(context.Background(), place.ID); err != nil {
		t.Fatalf("err = %v while the sign-in holds", err)
	}
	endSignIn(t, svc, "koofr")
	svc.probedVolumes = nil
	if _, err := svc.androidRoom(context.Background(), place.ID); !isSignedOut(err) {
		t.Fatalf("err = %v, want the ended sign-in", err)
	}
}

// phonePlace connects a storage and makes the folder dir in it a place of the
// phone. Its repository opens through every remote.
func phonePlace(t *testing.T, provider, dir string, login map[string]string) (*Service, store.OffsiteTarget) {
	t.Helper()
	svc, st, _ := newConnectionSvc(t, func(string, []string) error { return nil })
	useFakeRclone(t, svc)
	got := connectPhone(t, svc, connectRequest{Provider: provider, Settings: login})
	place, err := st.UpsertOffsiteTarget(store.OffsiteTarget{Role: store.RoleRepo, Name: "cloud", Repo: got.Location + dir, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	return svc, place
}

// endSignIn makes the fake rclone refuse the sign-in a remote holds.
func endSignIn(t *testing.T, svc *Service, remote string) {
	t.Helper()
	if err := svc.editRcloneConf(func(conf string) (string, error) {
		section, _ := remoteOptions(conf, remote)
		section["description"] = "signed out"
		text, err := settingsSection(remote, remoteType(conf, remote), section)
		return replaceRcloneSection(conf, remote, text), err
	}); err != nil {
		t.Fatal(err)
	}
}

func remotesOf(t *testing.T, svc *Service) []string {
	t.Helper()
	conf, err := svc.currentRcloneConf()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, b := range splitRcloneSections(conf) {
		if b.name != "" {
			names = append(names, b.name)
		}
	}
	return names
}

func TestANewLoginGoesIntoTheRemoteOfThePlace(t *testing.T) {
	svc, place := phonePlace(t, "koofr", "phone", map[string]string{"user": "anna@example.org", "password": "old"})

	got := connectPhone(t, svc, connectRequest{Provider: "koofr", Repo: place.ID, Settings: map[string]string{"user": "anna@example.org", "password": "new"}})

	if got.Location != "rclone:koofr:phone" {
		t.Errorf("location = %q, want the one the place has", got.Location)
	}
	if remote, _ := storedRemote(t, svc, "koofr"); remote["password"] != "obscured-new" {
		t.Errorf("remote = %v", remote)
	}
	if names := remotesOf(t, svc); len(names) != 1 {
		t.Errorf("remotes = %v, want no second one", names)
	}
	if after, err := svc.store.GetNamedRepo(place.ID); err != nil || after.Repo != place.Repo {
		t.Errorf("place = %+v, %v", after, err)
	}
}

func TestICloudIsSignedIntoAgainWithAFreshCode(t *testing.T) {
	login := map[string]string{"apple_id": "anna@example.org", "password": "pw", "config_2fa": "123456"}
	svc, _, _ := newConnectionSvc(t, func(string, []string) error { return nil })
	useFakeRclone(t, svc)
	asked := maps.Clone(login)
	delete(asked, "config_2fa")
	connectPhone(t, svc, connectRequest{Provider: "icloud", Settings: asked})
	first := connectPhone(t, svc, connectRequest{Provider: "icloud", Settings: login})
	place, err := svc.store.UpsertOffsiteTarget(store.OffsiteTarget{Role: store.RoleRepo, Name: "cloud", Repo: first.Location + "phone", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.editRcloneConf(func(conf string) (string, error) {
		return withSignIn(conf, "icloud", map[string]string{"trust_token": "ended", "cookies": "old=1"}), nil
	}); err != nil {
		t.Fatal(err)
	}

	got := connectPhone(t, svc, connectRequest{Provider: "icloud", Repo: place.ID, Settings: asked})
	if got.Question == nil || got.Question.Name != "config_2fa" {
		t.Fatalf("connection = %+v, want a fresh code asked for", got)
	}
	if remote, _ := storedRemote(t, svc, "icloud"); remote["trust_token"] != "ended" {
		t.Errorf("remote = %v, want the old sign-in until the new one works", remote)
	}
	connectPhone(t, svc, connectRequest{Provider: "icloud", Repo: place.ID, Settings: login})

	if remote, _ := storedRemote(t, svc, "icloud"); remote["trust_token"] != "trusted-by-session-1" || remote["cookies"] != "c=1" {
		t.Errorf("remote = %v, want the new session", remote)
	}
}

func TestTheSessionOfTheOldPasswordIsNotUsedAgain(t *testing.T) {
	svc, place := phonePlace(t, "mega", "phone", map[string]string{"user": "anna@example.org", "pass": "old"})
	if err := svc.editRcloneConf(func(conf string) (string, error) {
		return withSignIn(conf, "mega", map[string]string{"session_id": "ended"}), nil
	}); err != nil {
		t.Fatal(err)
	}

	connectPhone(t, svc, connectRequest{Provider: "mega", Repo: place.ID, Settings: map[string]string{"user": "anna@example.org", "pass": "new"}})

	if remote, _ := storedRemote(t, svc, "mega"); remote["session_id"] != "session-of-anna@example.org" || remote["pass"] != "obscured-new" {
		t.Errorf("remote = %v", remote)
	}
}

func TestABrowserSignInRenewsThePlaceAndItsDrive(t *testing.T) {
	kDrives(t, `{"result":"success","data":{"drives":[{"id":1,"name":"Anna"},{"id":2,"name":"Work"}]}}`)
	svc, place := phonePlace(t, "kdrive", "phone", map[string]string{"token": `{"access_token":"old"}`, "drive_id": "2"})
	signInPhone(t, svc, "kdrive", "", nil)

	got := connectPhone(t, svc, connectRequest{Provider: "kdrive", Repo: place.ID, Settings: map[string]string{}})

	if got.Question != nil {
		t.Fatalf("question = %+v, the place has its drive", got.Question)
	}
	if remote, _ := storedRemote(t, svc, "kdrive"); remote["drive_id"] != "2" || !strings.Contains(remote["token"], "signed-in-at-kdrive") {
		t.Errorf("remote = %v", remote)
	}
	if phase, _ := svc.signInState(); phase != "none" {
		t.Errorf("phase = %s after the place took the sign-in", phase)
	}
}

func TestOnlyThePasswordOfAShareIsAskedForAgain(t *testing.T) {
	svc, st, _ := newConnectionSvc(t, func(string, []string) error { return nil })
	useFakeRclone(t, svc)
	got := connectPhone(t, svc, connectRequest{Provider: "smb", Name: "nas", Dir: "backups", Settings: map[string]string{"host": "nas.lan", "user": "anna", "pass": "old"}})
	place, err := st.UpsertOffsiteTarget(store.OffsiteTarget{Role: store.RoleRepo, Name: "nas", Repo: got.Location + "/phone", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}

	connectPhone(t, svc, connectRequest{Provider: "smb", Repo: place.ID, Settings: map[string]string{"pass": "new"}})

	if remote, _ := storedRemote(t, svc, "nas"); remote["pass"] != "obscured-new" || remote["host"] != "nas.lan" || remote["user"] != "anna" {
		t.Errorf("remote = %v", remote)
	}
}

func TestARenewalThatFailsKeepsTheOldLogin(t *testing.T) {
	login := map[string]string{"user": "anna@example.org", "password": "old"}
	renewal := map[string]string{"user": "eve@example.org", "password": "new"}
	for name, c := range map[string]struct {
		provider    string
		opens       error
		established bool
		settings    map[string]string
		want        error
	}{
		"refused":                        {"koofr", nil, true, map[string]string{"user": "anna@example.org", "password": "wrong"}, nil},
		"no repository there":            {"koofr", noRepository{}, true, renewal, errOtherAccount},
		"a repository of another key":    {"koofr", fmt.Errorf("Fatal: %w", restic.ErrWrongPassword), true, renewal, errOtherAccount},
		"the storage is of another kind": {"opendrive", nil, true, map[string]string{"username": "anna", "password": "new"}, errOtherKind},
	} {
		t.Run(name, func(t *testing.T) {
			svc, st, _ := newConnectionSvc(t, func(string, []string) error { return c.opens })
			useFakeRclone(t, svc)
			got := connectPhone(t, svc, connectRequest{Provider: "koofr", Settings: login})
			place, err := st.UpsertOffsiteTarget(store.OffsiteTarget{Role: store.RoleRepo, Name: "cloud", Repo: got.Location + "phone", Enabled: true})
			if err != nil {
				t.Fatal(err)
			}
			if c.established {
				svc.markRepoEstablished(place.Repo)
			}

			_, err = svc.connectRemote(context.Background(), connectRequest{Provider: c.provider, Repo: place.ID, Settings: c.settings})

			if err == nil || c.want != nil && !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
			if remote, _ := storedRemote(t, svc, "koofr"); remote["password"] != "obscured-old" || remote["user"] != "anna@example.org" {
				t.Errorf("remote = %v, want the old login", remote)
			}
			if names := remotesOf(t, svc); len(names) != 1 {
				t.Errorf("remotes = %v, want the try gone", names)
			}
		})
	}
}

func TestAPlaceWithoutABackupYetIsRenewed(t *testing.T) {
	svc, place := phonePlace(t, "koofr", "missing", map[string]string{"user": "anna@example.org", "password": "old"})
	svc.engine = &signInEngine{answer: func(string, []string) error { return noRepository{} }}

	connectPhone(t, svc, connectRequest{Provider: "koofr", Repo: place.ID, Settings: map[string]string{"user": "anna@example.org", "password": "new"}})

	if remote, _ := storedRemote(t, svc, "koofr"); remote["password"] != "obscured-new" {
		t.Errorf("remote = %v", remote)
	}
}

func TestALocalPlaceHasNoLoginToRenew(t *testing.T) {
	svc, st, _ := newConnectionSvc(t, nil)
	useFakeRclone(t, svc)
	place, err := st.UpsertOffsiteTarget(store.OffsiteTarget{Role: store.RoleRepo, Name: "card", Repo: "backups/files", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.connectRemote(context.Background(), connectRequest{Provider: "koofr", Repo: place.ID, Settings: map[string]string{}}); !errors.Is(err, errOtherKind) {
		t.Fatalf("err = %v", err)
	}
}

// TestRcloneWordsAnEndedSignInAsTheMarkersExpect asks the real rclone, where
// there is one, about a sign-in that has nothing to refresh it.
func TestRcloneWordsAnEndedSignInAsTheMarkersExpect(t *testing.T) {
	bin, err := exec.LookPath("rclone")
	if err != nil {
		t.Skip("rclone is not installed")
	}
	conf := t.TempDir() + "/rclone.conf"
	ended := "[box]\ntype = box\ntoken = {\"access_token\":\"ab12\",\"expiry\":\"2020-01-01T00:00:00Z\"}\n"
	if err := os.WriteFile(conf, []byte(ended), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := rcloneAbout(context.Background(), bin, "box:phone", "RCLONE_CONFIG="+conf); !isSignedOut(err) {
		t.Errorf("about: %v", err)
	}
	if _, err := (&remotes.Rclone{Bin: bin, Config: conf}).Folders(context.Background(), "box", nil, "phone"); !isSignedOut(err) {
		t.Errorf("lsjson: %v", err)
	}
}
