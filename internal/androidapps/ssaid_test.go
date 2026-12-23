package androidapps_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
)

const ssaidXML = `<?xml version='1.0' encoding='UTF-8' standalone='yes' ?>
<settings version="-1">
  <setting id="7" name="10231" value="aaaa1111bbbb2222" package="org.example.notes" defaultValue="aaaa1111bbbb2222" defaultSysSet="true" tag="null" />
  <setting id="9" name="10400" value="cccc3333dddd4444" package="org.example.other" defaultValue="cccc3333dddd4444" defaultSysSet="true" tag="null" />
</settings>
`

// capturingRepo keeps the content of what a backup hands to the repository,
// because the engine deletes its scratch files right after.
type capturingRepo struct {
	*fakeRepo
	saved map[string]string
}

func (c *capturingRepo) Backup(ctx context.Context, paths, tags, excludes []string) (androidapps.Result, error) {
	for _, p := range paths {
		if b, err := os.ReadFile(p); err == nil { //nolint:gosec // G304: the scratch file the engine wrote
			c.saved[filepath.Base(p)] = string(b)
		}
	}
	return c.fakeRepo.Backup(ctx, paths, tags, excludes)
}

// abxRunner stands in for abx2xml and xml2abx: the binary form is the plain
// text behind a magic header.
type abxRunner struct{ *fakeRunner }

func (a abxRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	out, err := a.fakeRunner.Run(ctx, name, args...)
	switch name {
	case "/system/bin/abx2xml":
		b, rErr := os.ReadFile(args[0])
		if rErr != nil {
			return "", rErr
		}
		return out, os.WriteFile(args[1], b[4:], 0o600) //nolint:gosec // G703: the scratch file the engine named
	case "/system/bin/xml2abx":
		b, rErr := os.ReadFile(args[0])
		if rErr != nil {
			return "", rErr
		}
		return out, os.WriteFile(args[1], append([]byte("ABX\x00"), b...), 0o600) //nolint:gosec // G703: as above
	}
	return out, err
}

func ssaidEngine(t *testing.T, content string) (*androidapps.Engine, *log, *fakeRunner, *fakeRepo, string) {
	t.Helper()
	e, l, run, repo := permsEngine(t)
	file := filepath.Join(t.TempDir(), "settings_ssaid.xml")
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	e.SSAIDFile = file
	return e, l, run, repo, file
}

func permissionsBackup(repo *fakeRepo, body string) {
	repo.latest["app:org.example.notes,app:org.example.notes:perms"] = "s-perms"
	repo.files["s-perms"] = []string{"/perms/org.example.notes/permissions.json"}
	repo.content = map[string]string{"/perms/org.example.notes/permissions.json": body}
}

func TestBackingUpPermissionsRecordsTheDeviceIDOfTheApp(t *testing.T) {
	e, l, _, repo, _ := ssaidEngine(t, ssaidXML)
	cap := &capturingRepo{fakeRepo: repo, saved: map[string]string{}}
	e.Repo = cap
	if _, err := e.BackupApp(context.Background(), notes, []androidapps.Part{androidapps.PartPermissions}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cap.saved["permissions.json"], `"ssaid":"aaaa1111bbbb2222"`) {
		t.Fatalf("saved %q", cap.saved["permissions.json"])
	}
	if l.index("/system/bin/setprop") >= 0 {
		t.Fatalf("a backup never restarts anything: %v", l.lines)
	}
}

func TestTheDeviceIDIsReadFromTheBinaryFormatThroughAbx2xml(t *testing.T) {
	e, l, run, repo, file := ssaidEngine(t, "ABX\x00"+ssaidXML)
	e.Runner = abxRunner{run}
	cap := &capturingRepo{fakeRepo: repo, saved: map[string]string{}}
	e.Repo = cap
	if _, err := e.BackupApp(context.Background(), notes, []androidapps.Part{androidapps.PartPermissions}); err != nil {
		t.Fatal(err)
	}
	if l.index("/system/bin/abx2xml ") < 0 || !strings.Contains(cap.saved["permissions.json"], "aaaa1111bbbb2222") {
		t.Fatalf("log %v saved %q", l.lines, cap.saved["permissions.json"])
	}
	if b, _ := os.ReadFile(file); !strings.HasPrefix(string(b), "ABX\x00") { //nolint:gosec // G304: a file of the test
		t.Fatal("a backup must not change the file")
	}
}

func TestAMissingDeviceIDFileIsNoReasonToFailThePermissionsBackup(t *testing.T) {
	e, _, _, repo, file := ssaidEngine(t, ssaidXML)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	cap := &capturingRepo{fakeRepo: repo, saved: map[string]string{}}
	e.Repo = cap
	if _, err := e.BackupApp(context.Background(), notes, []androidapps.Part{androidapps.PartPermissions}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(cap.saved["permissions.json"], "ssaid") {
		t.Fatalf("saved %q", cap.saved["permissions.json"])
	}
}

func TestRestoredDeviceIDsAreWrittenOnceAfterTheRunAndNotBefore(t *testing.T) {
	e, l, _, repo, file := ssaidEngine(t, ssaidXML)
	permissionsBackup(repo, `{"package":"org.example.notes","granted":[],"ssaid":"0123456789abcdef"}`)
	e.RestoreSSAID = true
	if err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartPermissions}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(file); string(b) != ssaidXML { //nolint:gosec // G304: a file of the test
		t.Fatal("the file changed before the run was over")
	}
	n, err := e.WriteSSAID(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	b, _ := os.ReadFile(file) //nolint:gosec // G304: a file of the test
	got := string(b)
	if !strings.Contains(got, `name="10333" value="0123456789abcdef" package="org.example.notes"`) {
		t.Fatalf("file %s", got)
	}
	if !strings.Contains(got, `id="7"`) || !strings.Contains(got, `value="cccc3333dddd4444"`) || strings.Contains(got, "aaaa1111bbbb2222\" package") {
		t.Fatalf("file %s", got)
	}
	if l.index("/system/bin/setprop") >= 0 {
		t.Fatalf("writing the file does not restart anything: %v", l.lines)
	}
}

func TestADeviceIDForAnAppWithoutAnEntryGetsANewOne(t *testing.T) {
	e, _, _, repo, file := ssaidEngine(t, strings.Replace(ssaidXML, `package="org.example.notes"`, `package="org.example.else"`, 1))
	permissionsBackup(repo, `{"package":"org.example.notes","granted":[],"ssaid":"0123456789abcdef"}`)
	e.RestoreSSAID = true
	if err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartPermissions}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.WriteSSAID(context.Background()); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(file) //nolint:gosec // G304: a file of the test
	if !strings.Contains(string(b), `id="10" name="10333" value="0123456789abcdef" package="org.example.notes"`) {
		t.Fatalf("file %s", b)
	}
}

func TestTheDeviceIDsGoIntoANewFileThatTakesThePlaceOfTheOldOne(t *testing.T) {
	e, _, _, repo, file := ssaidEngine(t, ssaidXML)
	permissionsBackup(repo, `{"package":"org.example.notes","granted":[],"ssaid":"0123456789abcdef"}`)
	e.RestoreSSAID = true
	if err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartPermissions}); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(file, 0o640); err != nil { //nolint:gosec // G302: a mode the engine would not pick itself
		t.Fatal(err)
	}
	before, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(t.TempDir(), "old.xml")
	if err := os.Link(file, old); err != nil {
		t.Fatal(err)
	}
	if _, err := e.WriteSSAID(context.Background()); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(old); string(b) != ssaidXML { //nolint:gosec // G304: a file of the test
		t.Fatalf("the old file was written to: %s", b)
	}
	after, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if after.Mode() != before.Mode() {
		t.Fatalf("mode %v, want %v", after.Mode(), before.Mode())
	}
	if left, _ := os.ReadDir(filepath.Dir(file)); len(left) != 1 {
		t.Fatalf("something stayed beside the file: %v", left)
	}
}

func TestTheBinaryFormatIsWrittenBackAsBinary(t *testing.T) {
	e, _, run, repo, file := ssaidEngine(t, "ABX\x00"+ssaidXML)
	e.Runner = abxRunner{run}
	permissionsBackup(repo, `{"package":"org.example.notes","granted":[],"ssaid":"0123456789abcdef"}`)
	e.RestoreSSAID = true
	if err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartPermissions}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.WriteSSAID(context.Background()); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(file) //nolint:gosec // G304: a file of the test
	if !strings.HasPrefix(string(b), "ABX\x00") || !strings.Contains(string(b), "0123456789abcdef") {
		t.Fatalf("file %q", b)
	}
}

func TestWithTheSwitchOffNoDeviceIDIsTouched(t *testing.T) {
	e, _, _, repo, file := ssaidEngine(t, ssaidXML)
	permissionsBackup(repo, `{"package":"org.example.notes","granted":[],"ssaid":"0123456789abcdef"}`)
	if err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartPermissions}); err != nil {
		t.Fatal(err)
	}
	n, err := e.WriteSSAID(context.Background())
	if err != nil || n != 0 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if b, _ := os.ReadFile(file); string(b) != ssaidXML { //nolint:gosec // G304: a file of the test
		t.Fatal("the file changed")
	}
}

func TestADeviceIDOfAnAppThatIsNotInstalledIsSkippedAndNoted(t *testing.T) {
	e, _, run, repo, file := ssaidEngine(t, ssaidXML)
	run.out["/system/bin/pm list packages"] = ""
	permissionsBackup(repo, `{"package":"org.example.notes","granted":[],"ssaid":"0123456789abcdef"}`)
	e.RestoreSSAID = true
	var seen []string
	e.Note = func(s string) { seen = append(seen, s) }
	if err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartPermissions}); err != nil {
		t.Fatal(err)
	}
	n, err := e.WriteSSAID(context.Background())
	if err != nil || n != 0 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if len(seen) != 1 || !strings.Contains(seen[0], "not installed") {
		t.Fatalf("notes %v", seen)
	}
	if b, _ := os.ReadFile(file); string(b) != ssaidXML { //nolint:gosec // G304: a file of the test
		t.Fatal("the file changed")
	}
}

func TestAMalformedDeviceIDInTheBackupIsNotWritten(t *testing.T) {
	e, _, _, repo, _ := ssaidEngine(t, ssaidXML)
	permissionsBackup(repo, `{"package":"org.example.notes","granted":[],"ssaid":"\" onload=\"x"}`)
	e.RestoreSSAID = true
	var seen []string
	e.Note = func(s string) { seen = append(seen, s) }
	if err := e.RestoreApp(context.Background(), notes, []androidapps.Part{androidapps.PartPermissions}); err != nil {
		t.Fatal(err)
	}
	n, _ := e.WriteSSAID(context.Background())
	if n != 0 || len(seen) != 1 {
		t.Fatalf("n=%d notes %v", n, seen)
	}
}

func TestThePhoneIsRestartedThroughInit(t *testing.T) {
	e, l, _, _, _ := ssaidEngine(t, ssaidXML)
	if err := e.RestartPhone(context.Background()); err != nil {
		t.Fatal(err)
	}
	if l.index("/system/bin/setprop sys.powerctl reboot") < 0 {
		t.Fatalf("log %v", l.lines)
	}
}
