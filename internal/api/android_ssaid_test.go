package api_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
)

const deviceIDs = `<?xml version='1.0' encoding='UTF-8' standalone='yes' ?>
<settings version="-1">
  <setting id="7" name="10001" value="aaaa1111bbbb2222" package="org.example.notes" defaultValue="aaaa1111bbbb2222" defaultSysSet="true" tag="null" />
</settings>
`

// listingRunner answers the package lookup the way a phone with the app installed does.
type listingRunner struct{ phoneRunner }

func (r listingRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	out, err := r.phoneRunner.Run(ctx, name, args...)
	if name == "/system/bin/pm" && len(args) > 0 && args[0] == "list" {
		return "package:org.example.notes uid:10001", err
	}
	return out, err
}

// permissionsRepo restores a permissions file that carries a device ID.
type permissionsRepo struct{ phoneRepo }

func (r permissionsRepo) Restore(ctx context.Context, snapshot, target string) error {
	if err := r.phoneRepo.Restore(ctx, snapshot, target); err != nil || target == "/" {
		return err
	}
	return os.WriteFile(filepath.Join(target, "permissions.json"), []byte(`{"package":"org.example.notes","granted":[],"ssaid":"0123456789abcdef"}`), 0o600)
}

func phoneWithDeviceIDs(t *testing.T) (phone, string) {
	return phoneRestartingAfter(t, time.Millisecond)
}

func phoneRestartingAfter(t *testing.T, delay time.Duration) (phone, string) {
	t.Helper()
	p := newPhone(t, true)
	file := filepath.Join(t.TempDir(), "settings_ssaid.xml")
	if err := os.WriteFile(file, []byte(deviceIDs), 0o600); err != nil {
		t.Fatal(err)
	}
	p.svc.SetAndroidSSAIDFile(file, delay)
	p.svc.SetAndroidRunner(listingRunner{phoneRunner{p.log}})
	p.svc.SetAndroidRepoOpener(func(context.Context, string) (androidapps.Repo, error) { return permissionsRepo{phoneRepo{p.log}}, nil })
	return p, file
}

func (p phone) restorePermissions(t *testing.T, body string) {
	t.Helper()
	p.backUp(t, `["perms"]`)
	id := int64(p.versions(t)[0].(map[string]any)["id"].(float64))
	if m := p.call(t, http.MethodPost, fmt.Sprintf("/api/android/versions/%d/restore", id), body); m["ok"] != true {
		t.Fatalf("restore: %v", m)
	}
	for i := 0; i < 200; i++ {
		run := p.call(t, http.MethodGet, "/api/android/status", "")["run"].(map[string]any)
		if run["running"] == false && run["kind"] == "restore" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the restore did not end")
}

func (p phone) restarted() bool {
	for i := 0; i < 100; i++ {
		for _, l := range p.log.snapshot() {
			if l == "/system/bin/setprop sys.powerctl reboot" {
				return true
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

func TestRestoringWithTheSwitchOnWritesTheDeviceIDAndRestartsThePhoneLast(t *testing.T) {
	p, file := phoneWithDeviceIDs(t)
	p.restorePermissions(t, `{"ssaid":true}`)
	if !p.restarted() {
		t.Fatalf("no restart: %v", p.log.snapshot())
	}
	b, _ := os.ReadFile(file) //nolint:gosec // G304: a file of the test
	if !strings.Contains(string(b), `value="0123456789abcdef"`) {
		t.Fatalf("file %s", b)
	}
	lines := p.log.snapshot()
	if lines[len(lines)-1] != "/system/bin/setprop sys.powerctl reboot" {
		t.Fatalf("the restart has to come last: %v", lines)
	}
}

func TestTheRestartWaitsForWhatIsRestoredAfterTheApps(t *testing.T) {
	p, file := phoneRestartingAfter(t, 200*time.Millisecond)
	p.restorePermissions(t, `{"ssaid":true}`)
	hold := make(chan struct{})
	p.svc.SetAndroidRepoOpener(func(context.Context, string) (androidapps.Repo, error) {
		<-hold
		return phoneRepo{p.log}, nil
	})
	if m := p.call(t, http.MethodPost, "/api/android/apps/backup", `{"packages":["org.example.notes"],"parts":["apk"]}`); m["ok"] != true {
		t.Fatalf("start: %v", m)
	}
	if err := os.WriteFile(file, []byte(deviceIDs), 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	if slices.Contains(p.log.snapshot(), "/system/bin/setprop sys.powerctl reboot") {
		t.Fatal("the phone restarted in the middle of the next run")
	}
	close(hold)
	if !p.restarted() {
		t.Fatalf("no restart: %v", p.log.snapshot())
	}
	if b, _ := os.ReadFile(file); !strings.Contains(string(b), `value="0123456789abcdef"`) { //nolint:gosec // G304: a file of the test
		t.Fatalf("Android wrote its own device IDs over the restored ones: %s", b)
	}
}

func TestTwoRestoresWithDeviceIDsCloseTogetherRestartThePhoneOnce(t *testing.T) {
	p, _ := phoneRestartingAfter(t, 400*time.Millisecond)
	p.restorePermissions(t, `{"ssaid":true}`)
	p.restorePermissions(t, `{"ssaid":true}`)
	if !p.restarted() {
		t.Fatalf("no restart: %v", p.log.snapshot())
	}
	time.Sleep(200 * time.Millisecond)
	restarts := 0
	for _, l := range p.log.snapshot() {
		if l == "/system/bin/setprop sys.powerctl reboot" {
			restarts++
		}
	}
	if restarts != 1 {
		t.Fatalf("%d restarts: %v", restarts, p.log.snapshot())
	}
}

func TestRestoringWithTheSwitchOffLeavesTheDeviceIDsAloneAndRestartsNothing(t *testing.T) {
	p, file := phoneWithDeviceIDs(t)
	p.restorePermissions(t, `{}`)
	time.Sleep(50 * time.Millisecond)
	if b, _ := os.ReadFile(file); string(b) != deviceIDs { //nolint:gosec // G304: a file of the test
		t.Fatalf("file %s", b)
	}
	for _, l := range p.log.snapshot() {
		if strings.Contains(l, "setprop") {
			t.Fatalf("restarted: %v", p.log.snapshot())
		}
	}
}

func TestABackupRecordsTheDeviceIDWithoutRestartingAnything(t *testing.T) {
	p, _ := phoneWithDeviceIDs(t)
	p.backUp(t, `["perms"]`)
	for _, l := range p.log.snapshot() {
		if strings.Contains(l, "setprop") {
			t.Fatalf("restarted: %v", p.log.snapshot())
		}
	}
}

func TestTheStatusSaysWhetherShizukuIsReady(t *testing.T) {
	p := newPhone(t, false)
	if p.call(t, http.MethodGet, "/api/android/status", "")["shizuku"] != false {
		t.Fatal("no state file, no Shizuku")
	}
	p.writeDeviceState(t, fmt.Sprintf(`{"shizuku":true,"at":%d}`, time.Now().UnixMilli()))
	if p.call(t, http.MethodGet, "/api/android/status", "")["shizuku"] != true {
		t.Fatal("ready Shizuku not shown")
	}
	p.writeDeviceState(t, fmt.Sprintf(`{"shizuku":true,"at":%d}`, time.Now().Add(-time.Hour).UnixMilli()))
	if p.call(t, http.MethodGet, "/api/android/status", "")["shizuku"] != false {
		t.Fatal("a stale state must not count")
	}
}

func TestWithShizukuAPhoneWithoutRootMayRestorePermissionsButNotBackThemUp(t *testing.T) {
	p := newPhone(t, false)
	p.writeDeviceState(t, fmt.Sprintf(`{"shizuku":true,"at":%d}`, time.Now().UnixMilli()))
	if m := p.call(t, http.MethodPost, "/api/android/apps/backup", `{"packages":["org.example.notes"],"parts":["perms"]}`); m["ok"] != false {
		t.Fatalf("backup: %v", m)
	}
	if m := p.call(t, http.MethodPost, "/api/android/apps/restore", `{"packages":["org.example.notes"],"parts":["apk","perms"]}`); m["ok"] != true {
		t.Fatalf("restore: %v", m)
	}
	p.finish(t)
}

func TestWithoutShizukuAPhoneWithoutRootStillRefusesPermissions(t *testing.T) {
	p := newPhone(t, false)
	if m := p.call(t, http.MethodPost, "/api/android/apps/restore", `{"packages":["org.example.notes"],"parts":["perms"]}`); m["ok"] != false {
		t.Fatalf("restore: %v", m)
	}
}
