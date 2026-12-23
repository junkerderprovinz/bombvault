package androidapps_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
)

const recordsTool = "/system/bin/app_process -Djava.class.path=/data/app/bv/base.apk /system/bin bombvault.halleluja.design.Records "

// recordsRunner stands in for the helper, which writes the records to the file
// it is given.
type recordsRunner struct {
	*fakeRunner
	records, count string
}

func (r *recordsRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	if len(args) == 6 && args[3] == "export" {
		if err := os.WriteFile(args[5], []byte(r.records), 0o600); err != nil {
			return "", err
		}
		_, err := r.fakeRunner.Run(ctx, name, args...)
		return "WARNING: linker\n" + r.count + "\n", err
	}
	return r.fakeRunner.Run(ctx, name, args...)
}

func recordsEngine(t *testing.T, records, count string) (*androidapps.Engine, *log, *fakeRunner, *fakeRepo) {
	t.Helper()
	e, l, run, repo := newEngine(t)
	e.Runner = &recordsRunner{fakeRunner: run, records: records, count: count}
	e.APK = "/data/app/bv/base.apk"
	return e, l, run, repo
}

func TestMessagesAreBackedUpAsOneSnapshotThatLeavesNoFileBehind(t *testing.T) {
	e, l, _, _ := recordsEngine(t, `[{"body":"hi"}]`, "1")
	rep, err := e.BackupApp(context.Background(), androidapps.PhoneApp(androidapps.PartMessages), []androidapps.Part{androidapps.PartMessages})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Parts) != 1 || rep.Parts[0].Snapshot == "" || rep.Parts[0].Part != androidapps.PartMessages {
		t.Fatalf("report %+v", rep)
	}
	if l.index(recordsTool+"export sms ") < 0 {
		t.Fatalf("log %v", l.lines)
	}
	if at := l.index("restic backup "); at < 0 || !strings.Contains(l.lines[at], "tags=app:sms,app:sms:sms") {
		t.Fatalf("log %v", l.lines)
	}
	if left, _ := filepath.Glob(filepath.Join(e.Scratch, "*", "*")); len(left) != 0 {
		t.Fatalf("the messages stay on disk: %v", left)
	}
}

func TestAPhoneWithoutCallsMakesNoBackupOfThem(t *testing.T) {
	e, l, _, _ := recordsEngine(t, `[]`, "0")
	rep, err := e.BackupApp(context.Background(), androidapps.PhoneApp(androidapps.PartCalls), []androidapps.Part{androidapps.PartCalls})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Parts) != 1 || !rep.Parts[0].Skipped || l.index("restic backup ") >= 0 {
		t.Fatalf("report %+v, log %v", rep, l.lines)
	}
}

func TestContactsComeBackThroughTheHelper(t *testing.T) {
	e, l, run, repo := recordsEngine(t, "", "")
	repo.files["s-contacts"] = []string{"/records/contacts.json"}
	repo.content = map[string]string{"/records/contacts.json": `[{"name":"Ada"}]`}
	run.out[recordsTool+"import contacts "] = "1\n"
	err := e.RestoreAppFrom(context.Background(), androidapps.PhoneApp(androidapps.PartContacts), map[androidapps.Part]string{androidapps.PartContacts: "s-contacts"})
	if err != nil {
		t.Fatal(err)
	}
	if l.index(recordsTool+"import contacts ") < 0 {
		t.Fatalf("log %v", l.lines)
	}
	if left, _ := filepath.Glob(filepath.Join(e.Scratch, "*", "*")); len(left) != 0 {
		t.Fatalf("the contacts stay on disk: %v", left)
	}
}

func TestAHelperThatFailsFailsTheBackup(t *testing.T) {
	e, l, run, _ := recordsEngine(t, "", "")
	run.err = map[string]error{recordsTool: errors.New("no provider for sms")}
	_, err := e.BackupApp(context.Background(), androidapps.PhoneApp(androidapps.PartMessages), []androidapps.Part{androidapps.PartMessages})
	if err == nil || !strings.Contains(err.Error(), "no provider for sms") || l.index("restic backup ") >= 0 {
		t.Fatalf("error %v, log %v", err, l.lines)
	}
}
