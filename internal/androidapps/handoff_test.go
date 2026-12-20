package androidapps_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
)

func handoffEngine(t *testing.T) (*androidapps.Engine, *log, *fakeRepo, string) {
	t.Helper()
	e, l, _, repo := newEngine(t)
	e.InstallDir = filepath.Join(t.TempDir(), "install")
	repo.latest["app:org.example.notes,app:org.example.notes:apk"] = "s-apk"
	repo.files["s-apk"] = []string{"/data/app/x/base.apk", "/data/app/x/split_config.arm64.apk", "/data/app/x/ignored.txt"}
	return e, l, repo, e.InstallDir
}

func TestAnApkOnlyBackupLeavesTheAppRunning(t *testing.T) {
	e, l, _, _ := newEngine(t)
	if _, err := e.BackupApp(context.Background(), notes, []androidapps.Part{androidapps.PartAPK}); err != nil {
		t.Fatal(err)
	}
	if l.index("/system/bin/am") >= 0 {
		t.Fatalf("the APK files are read while the app runs, and a phone without root cannot stop it: %v", l.lines)
	}
}

func TestRestoreWithoutRootLeavesTheApksForTheApp(t *testing.T) {
	e, l, _, dir := handoffEngine(t)
	handed := 0
	e.Handed = func() { handed++ }
	if err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartAPK}); err != nil {
		t.Fatal(err)
	}
	for _, line := range l.lines {
		if strings.HasPrefix(line, "/system/bin/") {
			t.Fatalf("no system command may run without root: %v", l.lines)
		}
	}
	var req struct {
		Package string   `json:"package"`
		Files   []string `json:"files"`
	}
	raw, err := os.ReadFile(filepath.Join(dir, "org.example.notes", "request.json")) //nolint:gosec // G304: a folder of the test
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		t.Fatal(err)
	}
	if req.Package != "org.example.notes" || len(req.Files) != 2 || req.Files[0] != "base.apk" || req.Files[1] != "split_config.arm64.apk" {
		t.Fatalf("request = %+v", req)
	}
	for _, f := range req.Files {
		if _, err := os.Stat(filepath.Join(dir, "org.example.notes", f)); err != nil {
			t.Fatalf("listed file is not there: %v", err)
		}
	}
	if handed != 1 {
		t.Fatalf("handed = %d", handed)
	}
}

func TestAnOlderHandoffOfTheSameAppIsReplaced(t *testing.T) {
	e, _, _, dir := handoffEngine(t)
	old := filepath.Join(dir, "org.example.notes", "split_old.apk")
	if err := os.MkdirAll(filepath.Dir(old), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartAPK}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); err == nil {
		t.Fatal("a leftover split of the older backup would be installed with the new one")
	}
}

func TestRestoreWithoutRootRefusesDataBeforeTouchingAnything(t *testing.T) {
	e, l, _, dir := handoffEngine(t)
	err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartAPK, androidapps.PartData})
	if err == nil || !strings.Contains(err.Error(), "needs root") {
		t.Fatalf("err = %v", err)
	}
	if len(l.lines) != 0 {
		t.Fatalf("commands ran: %v", l.lines)
	}
	if _, statErr := os.Stat(dir); statErr == nil {
		t.Fatal("a handoff was left behind")
	}
}

func TestAHandoffWithoutAnApkFailsAndLeavesNoRequest(t *testing.T) {
	e, _, repo, dir := handoffEngine(t)
	repo.files["s-apk"] = []string{"/data/app/x/readme.txt"}
	err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartAPK})
	if err == nil || !strings.Contains(err.Error(), "no APK") {
		t.Fatalf("err = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "org.example.notes", "request.json")); statErr == nil {
		t.Fatal("a request without files was left")
	}
}

type handoffRequest struct {
	Package string   `json:"package"`
	Files   []string `json:"files"`
	Grants  []string `json:"grants"`
}

func readHandoff(t *testing.T, dir string) handoffRequest {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "org.example.notes", "request.json")) //nolint:gosec // G304: a folder of the test
	if err != nil {
		t.Fatal(err)
	}
	var req handoffRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		t.Fatal(err)
	}
	return req
}

func withSavedPermissions(repo *fakeRepo) {
	repo.latest["app:org.example.notes,app:org.example.notes:perms"] = "s-perms"
	repo.files["s-perms"] = []string{"/perms/org.example.notes/permissions.json"}
	repo.content = map[string]string{"/perms/org.example.notes/permissions.json": `{"package":"org.example.notes","granted":["android.permission.CAMERA","android.permission.POST_NOTIFICATIONS"]}`}
}

func TestWithShizukuTheRequestCarriesThePermissionsToGrant(t *testing.T) {
	e, l, repo, dir := handoffEngine(t)
	withSavedPermissions(repo)
	e.Shizuku = true
	if err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartAPK, androidapps.PartPermissions}); err != nil {
		t.Fatal(err)
	}
	req := readHandoff(t, dir)
	if len(req.Files) != 2 || len(req.Grants) != 2 || req.Grants[0] != "android.permission.CAMERA" {
		t.Fatalf("request = %+v", req)
	}
	for _, line := range l.lines {
		if strings.HasPrefix(line, "/system/bin/") {
			t.Fatalf("the Android app runs the grants, not the engine: %v", l.lines)
		}
	}
}

func TestWithShizukuPermissionsAloneLeaveARequestWithoutFiles(t *testing.T) {
	e, _, repo, dir := handoffEngine(t)
	withSavedPermissions(repo)
	e.Shizuku = true
	if err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartPermissions}); err != nil {
		t.Fatal(err)
	}
	req := readHandoff(t, dir)
	if len(req.Files) != 0 || len(req.Grants) != 2 {
		t.Fatalf("request = %+v", req)
	}
}

func TestWithShizukuDataStillNeedsRoot(t *testing.T) {
	e, _, _, _ := handoffEngine(t)
	e.Shizuku = true
	err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartAPK, androidapps.PartData})
	if err == nil || !strings.Contains(err.Error(), "needs root") {
		t.Fatalf("err = %v", err)
	}
}

func TestWithShizukuNoAppWaitsForAConfirmation(t *testing.T) {
	e, _, _, _ := handoffEngine(t)
	e.Shizuku = true
	handed := 0
	e.Handed = func() { handed++ }
	if err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartAPK}); err != nil {
		t.Fatal(err)
	}
	if handed != 0 {
		t.Fatalf("handed = %d", handed)
	}
}
