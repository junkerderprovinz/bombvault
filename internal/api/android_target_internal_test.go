package api

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func (f *resticFixture) versionOf(pkg, part string) any {
	f.t.Helper()
	for _, v := range f.appVersions() {
		if v["package"] == pkg && v["part"] == part {
			return v["id"]
		}
	}
	f.t.Fatalf("no %s of %s", part, pkg)
	return nil
}

func TestAnAppComesBackIntoAFolder(t *testing.T) {
	f := rootedPhone(t)
	f.write("org.notes", map[string]string{"apk/base.apk": "the apk", "data/db/rows": "rows"})
	f.write("Android", map[string]string{"data/org.notes/files/a": "shared", "media/org.notes/b": "pictures", "obb/org.notes/c": "levels"})
	f.svc.cfg.AndroidStorage = f.root + "/src"
	f.install(f.phoneApp("org.notes", "Notes", "1", 1))
	f.backUpApps([]string{"apk", "data", "extdata", "media"}, "org.notes")

	var ids []any
	for _, part := range []string{"apk", "data", "extdata", "media"} {
		ids = append(ids, f.versionOf("org.notes", part))
	}
	if res := f.do(http.MethodPost, "/api/android/apps/restore", map[string]any{"versions": ids, "target": "Old phone"}); res["ok"] != true {
		t.Fatalf("restore: %v", res)
	}
	f.runEnd()
	for name, want := range map[string]string{
		"app/base.apk": "the apk", "data/db/rows": "rows", "shared/files/a": "shared",
		"media/media/org.notes/b": "pictures", "media/obb/org.notes/c": "levels",
	} {
		got, err := os.ReadFile(filepath.Join(filepath.FromSlash(f.root), "Old phone", "org.notes", filepath.FromSlash(name))) //nolint:gosec // G304: a file of this test
		if err != nil || string(got) != want {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.FromSlash(f.root), "landed")); err == nil {
		t.Error("the restore wrote outside the folder")
	}
}

func TestDataComesBackIntoAFolderWithoutRoot(t *testing.T) {
	f := rootedPhone(t)
	f.write("org.notes", map[string]string{"data/a": "notes"})
	f.install(f.phoneApp("org.notes", "Notes", "1", 1))
	f.backUpApps([]string{"data"}, "org.notes")
	f.svc.cfg.AndroidRoot = false
	ids := []any{f.versionOf("org.notes", "data")}
	if res := f.do(http.MethodPost, "/api/android/apps/restore", map[string]any{"versions": ids}); res["ok"] != false {
		t.Fatalf("without root the data went back into the app: %v", res)
	}
	if res := f.do(http.MethodPost, "/api/android/apps/restore", map[string]any{"versions": ids, "target": "Old"}); res["ok"] != true {
		t.Fatalf("restore: %v", res)
	}
	f.runEnd()
	if got, err := os.ReadFile(filepath.Join(filepath.FromSlash(f.root), "Old", "org.notes", "data", "a")); err != nil || string(got) != "notes" { //nolint:gosec // G304: a file of this test
		t.Errorf("%q %v", got, err)
	}
}

func TestAnAppIsNotRestoredOutsideTheStorage(t *testing.T) {
	f := rootedPhone(t)
	f.write("org.notes", map[string]string{"data/a": "notes"})
	f.install(f.phoneApp("org.notes", "Notes", "1", 1))
	f.backUpApps([]string{"data"}, "org.notes")
	for _, target := range []string{"../else", "/data/local"} {
		res := f.do(http.MethodPost, "/api/android/apps/restore", map[string]any{"versions": []any{f.versionOf("org.notes", "data")}, "target": target})
		if res["ok"] != false {
			t.Errorf("%s: %v", target, res)
		}
	}
	if res := f.do(http.MethodPost, "/api/android/apps/restore", map[string]any{"packages": []string{"org.notes"}, "parts": []string{"data"}, "target": "Old"}); res["ok"] != false {
		t.Errorf("a folder without chosen backups was taken: %v", res)
	}
}
