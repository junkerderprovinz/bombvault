package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/config"
)

// cardPhone is a phone whose shared storage and memory card lie side by side
// below storage, as Android mounts them.
func cardPhone(t *testing.T) (f *resticFixture, card string) {
	t.Helper()
	f = newPhoneFixture(t)
	storage, card := f.root+"/storage/emulated/0", f.root+"/storage/1234-ABCD"
	for _, dir := range []string{storage, card} {
		if err := os.MkdirAll(filepath.FromSlash(dir), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []*config.Config{&f.svc.cfg, &f.h.cfg} {
		c.AndroidStorage, c.HostMountRoot = storage, storage
	}
	return f, card
}

func (f *resticFixture) onPhone(name, body string) {
	f.t.Helper()
	p := filepath.Join(filepath.FromSlash(f.svc.cfg.AndroidStorage), filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

func (f *resticFixture) placeOnCard(location string) (place, set string) {
	f.t.Helper()
	res := f.do(http.MethodPost, "/api/repos", map[string]any{"name": "Card", "repo": location})
	repo, _ := res["repo"].(map[string]any)
	if res["ok"] != true || repo == nil {
		f.t.Fatalf("the place on the card: %v", res)
	}
	place = repo["id"].(string)
	res = f.do(http.MethodPost, "/api/files/sets", map[string]any{"name": "DCIM", "path": "DCIM", "repo": place, "enabled": true, "excludes": []string{}})
	if res["ok"] == false {
		f.t.Fatalf("the folder: %v", res)
	}
	return place, res["id"].(string)
}

func TestAPlaceOnAMemoryCardHoldsBackupsAndGivesThemBack(t *testing.T) {
	f, card := cardPhone(t)
	f.onPhone("DCIM/beach.jpg", "waves")
	_, set := f.placeOnCard(card + "/BombVault")

	if res := f.do(http.MethodPost, "/api/files/backup-all", map[string]any{"ids": []string{set}}); res["ok"] != true {
		t.Fatalf("backup: %v", res)
	}
	f.wait()
	if _, err := os.Stat(filepath.Join(filepath.FromSlash(card), "BombVault", "config")); err != nil {
		t.Fatalf("no backups on the card: %v", err)
	}
	snaps, _ := f.do(http.MethodGet, "/api/files/sets/"+set+"/snapshots", nil)["snapshots"].([]any)
	if len(snaps) != 1 {
		t.Fatalf("snapshots = %v", snaps)
	}

	id := snaps[0].(map[string]any)["id"].(string)
	if res := f.do(http.MethodPost, "/api/files/sets/"+set+"/restore", map[string]any{"snapshotId": id, "confirm": true, "targetPath": "Restored"}); res["ok"] == false {
		t.Fatalf("restore: %v", res)
	}
	photo := filepath.Join(filepath.FromSlash(f.svc.cfg.AndroidStorage), "Restored", "beach.jpg")
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(50 * time.Millisecond) {
		if got, err := os.ReadFile(photo); err == nil && string(got) == "waves" { //nolint:gosec // G304: a file of this test
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the photo did not come back from the card")
		}
	}
}

func TestAMissingMemoryCardIsNamed(t *testing.T) {
	f, card := cardPhone(t)
	f.onPhone("DCIM/beach.jpg", "waves")
	place, set := f.placeOnCard(card + "/BombVault")
	if err := os.Rename(filepath.FromSlash(card), filepath.FromSlash(card)+"-out"); err != nil {
		t.Fatal(err)
	}

	room := f.do(http.MethodGet, "/api/android/storage?repo="+place, nil)
	if room["ok"] != false || room["code"] != codeCardMissing {
		t.Errorf("room = %v", room)
	}
	res := f.do(http.MethodPost, "/api/files/backup-all", map[string]any{"ids": []string{set}})
	f.wait()
	runs, _ := f.do(http.MethodGet, "/api/runs?limit=5", nil)["runs"].([]any)
	said := res["error"]
	if len(runs) > 0 {
		said = runs[0].(map[string]any)["error"]
	}
	if text, _ := said.(string); !strings.Contains(text, errCardMissing.Error()) {
		t.Errorf("backup said %v, runs %v", res, runs)
	}
	if _, err := os.Stat(filepath.FromSlash(card)); err == nil {
		t.Error("the backup made a folder where the card was")
	}
}

func TestAPlannedBackupIsCaughtUpOnceItsCardIsBack(t *testing.T) {
	f, card := cardPhone(t)
	f.onPhone("DCIM/beach.jpg", "waves")
	place, _ := f.placeOnCard(card + "/BombVault")
	f.plan(map[string]any{"name": "Folders", "folders": true, "cadence": "hours 6", "repo": place})
	out := filepath.FromSlash(card) + "-out"
	if err := os.Rename(filepath.FromSlash(card), out); err != nil {
		t.Fatal(err)
	}
	due := time.Now().Add(7 * time.Hour)
	f.svc.androidScheduleTick(due)
	if runs := f.history(); len(runs) != 0 {
		t.Fatalf("ran without the card: %v", runs)
	}
	if err := os.Rename(out, filepath.FromSlash(card)); err != nil {
		t.Fatal(err)
	}
	f.svc.androidScheduleTick(due)
	f.runEnd()
	if runs := f.history(); len(runs) != 1 || runs[0]["folders"] != float64(1) {
		t.Fatalf("got %v", runs)
	}
	f.svc.androidScheduleTick(time.Now())
	if runs := f.history(); len(runs) != 1 {
		t.Fatalf("ran again without being due: %v", runs)
	}
}

func TestOnlyAVolumeBesideTheSharedStorageIsAPlace(t *testing.T) {
	f, _ := cardPhone(t)
	for _, loc := range []string{f.root + "/elsewhere/BombVault", f.root + "/storage/emulated/1/BombVault", f.root + "/storage/1234-ABCD/../../BombVault"} {
		if res := f.do(http.MethodPost, "/api/repos", map[string]any{"name": "Out", "repo": loc}); res["ok"] != false {
			t.Errorf("%s: %v", loc, res)
		}
	}
}
