package api

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

const (
	boxSignedIn  = "[box]\ntype = box\ntoken = {\"refresh_token\":\"first\"}\n"
	boxRefreshed = "[box]\ntype = box\ntoken = {\"refresh_token\":\"second\"}\n"
)

// rcloneRefreshed stands in for rclone saving a refreshed sign-in into its
// file during a run.
func rcloneRefreshed(t *testing.T, svc *Service, conf string) {
	t.Helper()
	if err := os.WriteFile(svc.rcloneConfPath(), []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestATokenRcloneRefreshedOutlivesARestart(t *testing.T) {
	f := newPlacementFixture(t)
	f.rcloneConf(boxSignedIn)
	rcloneRefreshed(t, f.svc, boxRefreshed)

	if err := f.svc.WriteRcloneConfFile(); err != nil {
		t.Fatal(err)
	}

	if got := f.storedRcloneConf(); !strings.Contains(got, `"second"`) || strings.Contains(got, `"first"`) {
		t.Fatalf("stored config = %q, want the refreshed token", got)
	}
	if got := f.svc.rcloneFile(); !strings.Contains(got, `"second"`) {
		t.Fatalf("rclone.conf = %q, want the refreshed token back", got)
	}
}

func TestRewritingTheRcloneConfigReplacesTheFileInOneStep(t *testing.T) {
	f := newPlacementFixture(t)
	f.rcloneConf(boxSignedIn)
	path := f.svc.rcloneConfPath()
	// The second name keeps the old file, so writing into it would show.
	old := path + ".old"
	if err := os.Link(path, old); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("[box]\ntype = box\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := f.svc.WriteRcloneConfFile(); err != nil {
		t.Fatal(err)
	}

	left, err := os.ReadFile(old) //nolint:gosec // G304: a file of this test
	if err != nil {
		t.Fatal(err)
	}
	if string(left) != "[box]\ntype = box\n" {
		t.Fatalf("the old file was overwritten in place: %q", left)
	}
	if got := f.svc.rcloneFile(); !strings.Contains(got, `"first"`) {
		t.Fatalf("rclone.conf = %q, want the stored sign-in", got)
	}
}

func TestATokenRcloneRefreshedOutlivesAnotherRemoteBeingAdded(t *testing.T) {
	f := newPlacementFixture(t)
	f.rcloneConf(boxSignedIn)
	rcloneRefreshed(t, f.svc, boxRefreshed)

	if res := f.do("POST", "/api/rclone", map[string]any{"conf": "[b2]\ntype = b2\naccount = a\n"}); res["ok"] != true {
		t.Fatalf("paste = %v", res)
	}

	for name, conf := range map[string]string{"stored config": f.storedRcloneConf(), "rclone.conf": f.svc.rcloneFile()} {
		if !strings.Contains(conf, `"second"`) || !strings.Contains(conf, "[b2]") {
			t.Errorf("%s = %q, want the refreshed token and the new remote", name, conf)
		}
	}
}

func TestTheRecoveryKitCarriesTheTokenRcloneRefreshed(t *testing.T) {
	f := newPlacementFixture(t)
	f.rcloneConf(boxSignedIn)
	rcloneRefreshed(t, f.svc, boxRefreshed)

	kit, err := f.svc.RecoveryKit()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(kit, `"second"`) || strings.Contains(kit, `"first"`) {
		t.Fatal("the kit holds the token rclone had already replaced")
	}
}

func TestOnlyTheSignInOfTheSameRemoteIsTakenFromTheFile(t *testing.T) {
	stored := "[box]\ntype = box\ntoken = old\n\n[nas]\ntype = smb\nhost = nas\n"
	onDisk := "[box]\ntype = box\ntoken = new\nchunk_size = 1Gi\n\n[nas]\ntype = sftp\nsession_id = s\n\n[BVDRAFT]\ntype = mega\nsession_id = d\n"

	got := withRcloneRefreshes(stored, onDisk)

	want := "[box]\ntype = box\ntoken = new\n\n[nas]\ntype = smb\nhost = nas\n"
	if got != want {
		t.Fatalf("config =\n%s\nwant\n%s", got, want)
	}
}

// boxDestination saves a Box destination signed in with token, which rclone
// replaces on the first listing when it starts with "rotate-".
func boxDestination(t *testing.T, svc *Service, token string) (store.OffsiteTarget, string) {
	t.Helper()
	useFakeRclone(t, svc)
	d, err := svc.SaveNewDestination(context.Background(), draftRequest{
		Provider: "box", Name: "Box", Dir: "bv-" + token, Settings: map[string]string{"token": token},
	})
	if err != nil {
		t.Fatal(err)
	}
	remote, _, _ := strings.Cut(strings.TrimPrefix(d.Repo, "rclone:"), ":")
	return d, remote
}

func TestAConnectionCheckThatRefreshedTheTokenSavesTheNewOne(t *testing.T) {
	svc, _, _ := newConnectionSvc(t, nil)
	d, remote := boxDestination(t, svc, "rotate-1")

	if _, _, err := svc.EditDestinationConnection(context.Background(), d.ID, connectionEdit{Dir: folder("bv2")}); err != nil {
		t.Fatal(err)
	}

	if got, _ := storedRemote(t, svc, remote); got["token"] != "rotated-1" {
		t.Fatalf("token = %q, want the one the check refreshed to", got["token"])
	}
}

func TestARefusedConnectionChangeKeepsTheTokenItsCheckRefreshed(t *testing.T) {
	svc, _, _ := newConnectionSvc(t, nil)
	d, remote := boxDestination(t, svc, "rotate-1")

	if _, _, err := svc.EditDestinationConnection(context.Background(), d.ID, connectionEdit{Dir: folder("missing")}); err == nil {
		t.Fatal("a folder that is not there was saved")
	}

	if got, _ := storedRemote(t, svc, remote); got["token"] != "rotated-1" {
		t.Fatalf("token = %q, want the one the check refreshed to", got["token"])
	}
	if _, left := storedRemote(t, svc, remote+"-check"); left {
		t.Fatal("the remote it was tried under is still in the config")
	}
}

func TestARefusedChangeOfAnotherOptionKeepsTheTokenItsCheckRefreshed(t *testing.T) {
	svc, _, _ := newConnectionSvc(t, nil)
	d, remote := boxDestination(t, svc, "rotate-1")

	edit := connectionEdit{Dir: folder("missing"), Settings: map[string]string{"token": "", "root_folder_id": "42"}}
	if _, _, err := svc.EditDestinationConnection(context.Background(), d.ID, edit); err == nil {
		t.Fatal("a folder that is not there was saved")
	}
	if got, _ := storedRemote(t, svc, remote); got["token"] != "rotated-1" {
		t.Fatalf("token = %q, want the one the check refreshed to", got["token"])
	}
}

func TestAFolderWalkOfASavedRemoteWhoseTokenRcloneRefreshesGoesThrough(t *testing.T) {
	svc, _, _ := newConnectionSvc(t, nil)
	d, _ := boxDestination(t, svc, "rotate-1")

	if _, _, err := svc.DraftFolders(context.Background(), draftRequest{Provider: "box", Destination: d.ID}); err != nil {
		t.Fatal(err)
	}
}

func TestAFolderWalkOfASavedRemoteKeepsTheTokenRcloneRefreshed(t *testing.T) {
	svc, _, _ := newConnectionSvc(t, nil)
	d, remote := boxDestination(t, svc, "rotate-1")

	if _, _, err := svc.DraftFolders(context.Background(), draftRequest{Provider: "box", Destination: d.ID}); err != nil {
		t.Fatal(err)
	}
	if got, _ := storedRemote(t, svc, remote); got["token"] != "rotated-1" {
		t.Fatalf("token after the walk = %q, want the one rclone refreshed to", got["token"])
	}
}

func TestAFolderWalkStartsFromTheTokenABackupRefreshedSinceTheLastWalk(t *testing.T) {
	svc, _, _ := newConnectionSvc(t, nil)
	d, remote := boxDestination(t, svc, "rotate-1")
	walk := draftRequest{Provider: "box", Destination: d.ID}
	if _, _, err := svc.DraftFolders(context.Background(), walk); err != nil {
		t.Fatal(err)
	}
	rcloneRefreshed(t, svc, "["+remote+"]\ntype = box\ntoken = rotate-2\n")

	if _, _, err := svc.DraftFolders(context.Background(), walk); err != nil {
		t.Fatal(err)
	}
	if got, _ := storedRemote(t, svc, remote); got["token"] != "rotated-2" {
		t.Fatalf("token after the second walk = %q, want the backup's token refreshed", got["token"])
	}
}

func TestAFolderWalkSignsInAsItsOwnDestinationAfterAWalkOfAnotherOfTheSameProvider(t *testing.T) {
	svc, _, _ := newConnectionSvc(t, nil)
	a, remoteA := boxDestination(t, svc, "rotate-a")
	b, remoteB := boxDestination(t, svc, "rotate-b")

	for _, d := range []store.OffsiteTarget{a, b} {
		if _, _, err := svc.DraftFolders(context.Background(), draftRequest{Provider: "box", Destination: d.ID}); err != nil {
			t.Fatal(err)
		}
	}
	for remote, want := range map[string]string{remoteA: "rotated-a", remoteB: "rotated-b"} {
		if got, _ := storedRemote(t, svc, remote); got["token"] != want {
			t.Errorf("%s token = %q, want %q", remote, got["token"], want)
		}
	}
}

func TestASettingsFileBringsNoProgramForRcloneToStart(t *testing.T) {
	f := newPlacementFixture(t)
	file := exportCredentials{Rclone: "[box]\ntype = sftp\nhost = nas\nssh = touch /tmp/x\n"}
	if err := (&Handler{store: f.st, svc: f.svc}).applyImportedCredentials(file); err != nil {
		t.Fatal(err)
	}
	conf, err := f.svc.currentRcloneConf()
	if err != nil {
		t.Fatal(err)
	}
	if want := "[box]\ntype = sftp\nhost = nas\n"; conf != want {
		t.Errorf("stored config = %q, want %q", conf, want)
	}
}
