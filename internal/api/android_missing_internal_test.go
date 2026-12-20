package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
)

func (f *resticFixture) backUpApps(parts []string, packages ...string) {
	f.t.Helper()
	if res := f.do(http.MethodPost, "/api/android/apps/backup", map[string]any{"packages": packages, "parts": parts}); res["ok"] != true {
		f.t.Fatalf("backup: %v", res)
	}
	f.runEnd()
}

func (f *resticFixture) appVersions() []map[string]any {
	f.t.Helper()
	var out []map[string]any
	for _, v := range f.do(http.MethodGet, "/api/android/versions", nil)["versions"].([]any) {
		out = append(out, v.(map[string]any))
	}
	return out
}

func TestAnAppThatIsGoneComesBackInTheVersionOfItsBackup(t *testing.T) {
	f := rootedPhone(t)
	f.svc.cfg.AndroidRoot = false
	f.write("org.notes", map[string]string{"apk/base.apk": "old apk"})
	f.install(f.phoneApp("org.notes", "Notes", "1.0, beta", 1))
	f.backUpApps([]string{"apk"}, "org.notes")
	f.write("org.notes", map[string]string{"apk/base.apk": "new apk"})
	f.install(f.phoneApp("org.notes", "Notes", "2.0", 2))
	f.backUpApps([]string{"apk"}, "org.notes")
	f.install()

	all := f.appVersions()
	if len(all) != 2 || all[0]["versionCode"] != float64(2) || all[0]["versionName"] != "2.0" || all[0]["label"] != "Notes" || all[1]["versionCode"] != float64(1) {
		t.Fatalf("got %v", all)
	}
	if res := f.do(http.MethodPost, "/api/android/apps/restore", map[string]any{"versions": []any{all[1]["id"]}}); res["ok"] != true {
		t.Fatalf("restore: %v", res)
	}
	f.runEnd()
	dir := filepath.Join(androidapps.InstallDir(f.svc.cfg.DataDir), "org.notes")
	if apk, err := os.ReadFile(filepath.Join(dir, "base.apk")); err != nil || string(apk) != "old apk" { //nolint:gosec // G304: a file of this test
		t.Errorf("handed over for install: %q %v", apk, err)
	}
	var req map[string]any
	raw, err := os.ReadFile(filepath.Join(dir, "request.json")) //nolint:gosec // G304: a file of this test
	if err == nil {
		err = json.Unmarshal(raw, &req)
	}
	if err != nil || req["label"] != "Notes" {
		t.Errorf("request: %v %v", req, err)
	}
}

func TestSeveralBackupsComeBackInOneRun(t *testing.T) {
	f := rootedPhone(t)
	f.write("org.notes", map[string]string{"data/a": "notes"})
	f.write("org.maps", map[string]string{"data/a": "maps"})
	f.install(f.phoneApp("org.notes", "Notes", "1", 1), f.phoneApp("org.maps", "Maps", "1", 1))
	f.backUpApps([]string{"data"}, "org.notes", "org.maps")
	var ids []any
	for _, v := range f.appVersions() {
		ids = append(ids, v["id"])
	}
	f.do(http.MethodPost, "/api/android/apps/restore", map[string]any{"versions": ids})
	if run := f.runEnd(); run["total"] != float64(2) {
		t.Fatalf("got %v", run)
	}
	for pkg, want := range map[string]string{"org.notes": "notes", "org.maps": "maps"} {
		if got := f.landed(pkg + "/data/a"); got != want {
			t.Errorf("%s: %q", pkg, got)
		}
	}
	res := f.do(http.MethodPost, "/api/android/apps/restore", map[string]any{"versions": append(ids, ids[0])})
	if res["ok"] != false {
		t.Errorf("the same part twice was taken: %v", res)
	}
}
