package api

import (
	"errors"
	"maps"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// readPlace starts an emergency with key and the one place the backups are at,
// and returns what was found there as section@location.
func (f *placementFixture) readPlace(key, place string) (map[string]string, emergencyView) {
	f.t.Helper()
	res, view := f.emergency(http.MethodPost, "/api/emergency/read", map[string]any{"key": key, "place": place})
	if res["ok"] != true || view.Session == nil {
		f.t.Fatalf("read %s: %v", place, res)
	}
	found := map[string]string{}
	for _, p := range view.Session.Places {
		found[p.Domain+"@"+p.Location] = p.State
	}
	return found, view
}

func wantFound(t *testing.T, got, want map[string]string) {
	t.Helper()
	if !maps.Equal(got, want) {
		t.Fatalf("found %v, want %v", got, want)
	}
}

// nothingAt has the engine find no repository at the locations.
func (f *placementFixture) nothingAt(locations ...string) {
	for _, l := range locations {
		f.eng.opens[l] = false
	}
}

func TestOneFolderLeadsToTheSectionsBelowIt(t *testing.T) {
	f := newPlacementFixture(t)
	for _, folder := range []string{"container", "vms", "config"} {
		f.localRepo("user/bombvault/" + folder)
	}
	f.eng.opens[f.root+"/user/bombvault/vms"] = false
	f.eng.openErr[f.root+"/user/bombvault/vms"] = restic.ErrWrongPassword

	found, view := f.readPlace(oldKey, "user/bombvault/")
	wantFound(t, found, map[string]string{
		"containers@user/bombvault/container": placeReadable,
		"vms@user/bombvault/vms":              placeWrongKey,
		"config@user/bombvault/config":        placeReadable,
	})
	for _, p := range view.Session.Places {
		if p.Kind != kitLocal || p.Folder != p.Location {
			t.Errorf("%s is %+v, want a local folder", p.Location, p)
		}
	}
	if view.Session.Refusal != "" {
		t.Errorf("the key could not be taken over: %q", view.Session.Refusal)
	}
}

func TestOneAddressLeadsToTheSectionsBelowIt(t *testing.T) {
	f := newPlacementFixture(t)
	const base = "rest:http://box:8000/tower"
	f.nothingAt(base, base+"/container", base+"/vms", base+"/flash", base+"/zfs")
	f.eng.opens[base+"/files"] = false
	f.eng.openErr[base+"/files"] = errors.New("dial tcp: connection refused")

	res, view := f.emergency(http.MethodPost, "/api/emergency/read", map[string]any{
		"key": oldKey, "place": base, "creds": map[string]any{"restUser": "bv", "restPassword": "secret"},
	})
	if res["ok"] != true {
		t.Fatalf("read: %v", res)
	}
	want := map[string]string{"offsite/containers": placeReadable, "offsite/files": placeUnreachable, "offsite/config": placeReadable}
	if got := placeStates(view); !maps.Equal(got, want) {
		t.Fatalf("found %v, want %v", got, want)
	}
	at := slices.IndexFunc(view.Session.Places, func(p emergencyPlace) bool { return p.Domain == "config" })
	if got := view.Session.Places[at].Location; got != base+"/selfbackup" {
		t.Fatalf("the self-backup is looked for at %s", got)
	}
}

func TestAPlaceThatIsARepositoryItselfStandsForWhatItsBackupsAre(t *testing.T) {
	f := newPlacementFixture(t)
	mixed := f.localRepo("old/everything")
	f.eng.snaps[mixed] = []restic.Snapshot{
		{ID: "1", Tags: []string{"bombvault", "container:plex"}},
		{ID: "2", Tags: []string{"bombvault", "container:nginx"}},
		{ID: "3", Tags: []string{"bombvault", "config"}},
	}
	f.localRepo("old/vms")
	f.localRepo("old/mystery")

	found, _ := f.readPlace(oldKey, "old/everything")
	wantFound(t, found, map[string]string{"containers@old/everything": placeReadable, "config@old/everything": placeReadable})
	found, _ = f.readPlace(oldKey, "old/vms")
	wantFound(t, found, map[string]string{"vms@old/vms": placeReadable})
	found, _ = f.readPlace(oldKey, "old/mystery")
	wantFound(t, found, map[string]string{"@old/mystery": placeReadable})
}

// diskRepo makes a repository as restic lays one out, with its folder of keys.
func (f *placementFixture) diskRepo(rel string) string {
	f.t.Helper()
	loc := f.localRepo(rel)
	if err := os.MkdirAll(filepath.Join(filepath.FromSlash(loc), "keys"), 0o750); err != nil {
		f.t.Fatal(err)
	}
	return loc
}

func TestADiskLeadsToTheBackupsFurtherDown(t *testing.T) {
	f := newPlacementFixture(t)
	f.diskRepo("disk/user/bombvault/files")
	f.diskRepo("disk/user/bombvault/config")
	// An app with a file called config is no repository.
	f.localRepo("disk/apps/web")

	found, _ := f.readPlace(oldKey, "disk")
	wantFound(t, found, map[string]string{
		"files@disk/user/bombvault/files":   placeReadable,
		"config@disk/user/bombvault/config": placeReadable,
	})
}

func TestADiskWithTheBackupsOfTwoServersLeadsToTheOnesTheKeyOpens(t *testing.T) {
	f := newPlacementFixture(t)
	other := f.diskRepo("disk/attic/files")
	f.eng.opens[other] = false
	f.eng.openErr[other] = restic.ErrWrongPassword
	mine := f.diskRepo("disk/tower/files")

	found, _ := f.readPlace(oldKey, "disk")
	wantFound(t, found, map[string]string{"files@disk/tower/files": placeReadable})

	f.eng.opens[mine] = false
	f.eng.openErr[mine] = restic.ErrWrongPassword
	found, _ = f.readPlace(oldKey, "disk")
	wantFound(t, found, map[string]string{"files@disk/attic/files": placeWrongKey})
}

func TestADiskTakesTheLoginPasswordForTheBackupsFurtherDown(t *testing.T) {
	f, _ := newPasswordKeyFixture(t)
	f.change(testPassword, longPassword)
	fresh := f.freshInstall()
	disk := fresh.svc.cfg.HostMountRoot
	fresh.svc.cfg.HostMountRoot = path.Dir(disk)

	found, _ := fresh.readPlace(longPassword, path.Base(disk))
	wantFound(t, found, map[string]string{"files@" + path.Base(disk) + "/backups/files": placeReadable})
}

func TestAPlaceWithNothingInItSaysWhy(t *testing.T) {
	f := newPlacementFixture(t)
	if err := os.MkdirAll(filepath.Join(filepath.FromSlash(f.root), "empty"), 0o750); err != nil {
		t.Fatal(err)
	}
	found, view := f.readPlace(oldKey, "empty")
	wantFound(t, found, map[string]string{"@empty": placeMissing})
	if view.Session.Refusal != "adopt-nothing-readable" {
		t.Fatalf("a key that opened nothing could be adopted: %q", view.Session.Refusal)
	}

	found, _ = f.readPlace(oldKey, "s3:https://s3.example/bucket")
	wantFound(t, found, map[string]string{"@s3:https://s3.example/bucket": placeNeedsSignIn})

	const box = "rest:http://bv:secret@box:8000"
	f.eng.opens[box] = false
	f.eng.openErr[box] = errors.New("dial tcp: connection refused")
	found, _ = f.readPlace(oldKey, box)
	wantFound(t, found, map[string]string{"@" + box: placeUnreachable})
}

func TestOnePlaceTakesTheLoginPasswordOfTheOldServer(t *testing.T) {
	f, _ := newPasswordKeyFixture(t)
	f.change(testPassword, longPassword)
	fresh := f.freshInstall()

	found, view := fresh.readPlace(longPassword, "backups")
	wantFound(t, found, map[string]string{"files@backups/files": placeReadable})
	if !view.Session.Encrypted {
		t.Error("the backups read as unencrypted")
	}
	found, _ = fresh.readPlace(otherPassword, "backups")
	wantFound(t, found, map[string]string{"files@backups/files": placeWrongKey})
}

func TestARetryLooksThroughThePlaceAgain(t *testing.T) {
	f := newPlacementFixture(t)
	f.nothingAt("rclone:box:", "rclone:box:container", "rclone:box:containers", "rclone:box:vms", "rclone:box:flash", "rclone:box:zfs", "rclone:box:selfbackup")
	found, view := f.readPlace(oldKey, "rclone:box:")
	wantFound(t, found, map[string]string{"@rclone:box:": placeNeedsSignIn})
	if err := f.svc.SetRcloneConf("[box]\ntype = sftp"); err != nil {
		t.Fatal(err)
	}
	res, view := f.emergency(http.MethodPost, "/api/emergency/try-again", map[string]any{"session": view.Session.ID})
	if want := map[string]string{"offsite/files": placeReadable}; res["ok"] != true || !maps.Equal(placeStates(view), want) {
		t.Fatalf("try again: %v", res)
	}
}

func TestARetryKeepsTheKitsSignInForAPlaceThatWasOutOfReach(t *testing.T) {
	f := newPlacementFixture(t)
	down := wizardRepo + "/files"
	f.eng.opens[down] = false
	f.eng.openErr[down] = errors.New("dial tcp: connection refused")
	res, view := f.emergency(http.MethodPost, "/api/emergency/read", map[string]any{"kit": kitWithWizardLocation(t)})
	if res["ok"] != true {
		t.Fatalf("read: %v", res)
	}
	f.eng.opens[down] = true
	f.emergency(http.MethodPost, "/api/emergency/try-again", map[string]any{"session": view.Session.ID})
	sess, err := f.svc.currentEmergency()
	if err != nil {
		t.Fatal(err)
	}
	if sess.signInFor(down) == nil {
		t.Fatal("the place lost the sign-in the kit has for it")
	}
}

func TestAnEmergencySaysWhetherTheServerIsSetUp(t *testing.T) {
	setUp := func(change func(f *placementFixture)) bool {
		t.Helper()
		f := newPlacementFixture(t)
		settings, err := f.st.GetSettings()
		if err != nil {
			t.Fatal(err)
		}
		settings.ContainersPath, settings.VMsPath, settings.FilesPath = "user/bombvault/container", "user/bombvault/vms", "user/bombvault/files"
		if err := f.st.UpdateSettings(settings); err != nil {
			t.Fatal(err)
		}
		change(f)
		_, view := f.readPlace(oldKey, "nowhere")
		return view.Session.SetUp
	}
	settings := func(change func(*store.Settings)) func(*placementFixture) {
		return func(f *placementFixture) {
			if _, err := f.st.MutateSettings(func(s *store.Settings) error { change(s); return nil }); err != nil {
				t.Fatal(err)
			}
		}
	}
	if setUp(func(*placementFixture) {}) {
		t.Fatal("a new install reads as set up")
	}
	if setUp(settings(func(s *store.Settings) { s.InstanceName, s.VMsEnabled = "tower", true })) {
		t.Fatal("a name and a section switched on read as set up")
	}
	for name, change := range map[string]func(*placementFixture){
		"a backup":           func(f *placementFixture) { f.backupRun(f.container("nginx", "").ID, 1) },
		"a folder set":       func(f *placementFixture) { mustCreateFileSet(t, f.st) },
		"a storage location": func(f *placementFixture) { f.target("vms", "Box", "rest:http://box:8000/vms") },
		"a cloud sign-in": func(f *placementFixture) {
			if err := f.svc.SetCloudCreds(CloudCreds{S3KeyID: "id", S3Secret: "secret"}); err != nil {
				t.Fatal(err)
			}
		},
		"a schedule":     settings(func(s *store.Settings) { s.ContainersSchedule = "daily 03:00" }),
		"another folder": settings(func(s *store.Settings) { s.ZFSPath = "disk2/zfs" }),
	} {
		if !setUp(change) {
			t.Errorf("a server with %s reads as new", name)
		}
	}
}

func mustCreateFileSet(t *testing.T, st *store.Repo) {
	t.Helper()
	if _, err := st.CreateFileSet(store.FileSet{Name: "docs"}); err != nil {
		t.Fatal(err)
	}
}

func TestTheEmergencysOwnWorkDoesNotReadAsASetUpServer(t *testing.T) {
	f := newPlacementFixture(t)
	settings, err := f.st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.ContainersPath, settings.VMsPath, settings.FilesPath = "user/bombvault/container", "user/bombvault/vms", "user/bombvault/files"
	if err := f.st.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	f.emergency(http.MethodPost, "/api/emergency/read", map[string]any{"kit": kitOfTheOldInstall(t)})
	res, view := f.emergency(http.MethodPost, "/api/emergency/sign-ins", nil)
	if res["ok"] != true || view.Session.SetUp {
		t.Fatalf("after storing the kit's sign-ins: %v", res)
	}
}

func TestTheRefusalsOfAKeyNameNoAppKey(t *testing.T) {
	for _, err := range []error{errEmergencyKey, errPasswordNoKey, errForeignWrongKey} {
		if strings.Contains(err.Error(), "APP_KEY") {
			t.Errorf("%q names APP_KEY", err)
		}
	}
}
