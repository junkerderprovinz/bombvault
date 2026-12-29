package androidapps_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
)

const recordsTool = "/system/bin/app_process -Djava.class.path=/data/app/bv/base.apk /system/bin bombvault.halleluja.design.Records "

// recordsRunner stands in for the helper, which writes the records to the file
// it is given and the pictures of messages next to it.
type recordsRunner struct {
	*fakeRunner
	records, answer string
	picture         string
	// beside are the names it found next to the file of an import.
	beside []string
}

func (r *recordsRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	if len(args) >= 6 && args[3] == "export" {
		if err := os.WriteFile(args[5], []byte(r.records), 0o600); err != nil {
			return "", err
		}
		if r.picture != "" {
			dir := filepath.Join(filepath.Dir(args[5]), "mms")
			if err := errors.Join(os.Mkdir(dir, 0o700), os.WriteFile(filepath.Join(dir, r.picture), []byte("png"), 0o600)); err != nil {
				return "", err
			}
		}
		_, err := r.fakeRunner.Run(ctx, name, args...)
		return "WARNING: linker\n" + r.answer + "\n", err
	}
	if len(args) >= 6 && args[3] == "import" {
		entries, err := os.ReadDir(filepath.Dir(args[5]))
		if err != nil {
			return "", err
		}
		for _, entry := range entries {
			r.beside = append(r.beside, entry.Name())
		}
	}
	return r.fakeRunner.Run(ctx, name, args...)
}

func recordsEngine(t *testing.T, records, answer string) (*androidapps.Engine, *log, *fakeRunner, *fakeRepo) {
	t.Helper()
	e, l, run, repo := newEngine(t)
	e.Runner = &recordsRunner{fakeRunner: run, records: records, answer: answer}
	e.APK = "/data/app/bv/base.apk"
	return e, l, run, repo
}

func TestMessagesAreBackedUpAsOneSnapshotThatLeavesNoFileBehind(t *testing.T) {
	e, l, _, _ := recordsEngine(t, `[{"body":"hi"}]`, `{"count":1}`)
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
	e, l, _, _ := recordsEngine(t, `[]`, `{"count":0}`)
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
	run.out[recordsTool+"import contacts "] = `{"count":1}` + "\n"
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

func TestThePicturesOfMessagesGoIntoTheSameBackup(t *testing.T) {
	e, l, run, _ := recordsEngine(t, "", "")
	e.Runner = &recordsRunner{fakeRunner: run, records: `[]`, answer: `{"count":1}`, picture: "ab12"}
	leftover := filepath.Join(e.Scratch, "records", "old.json")
	if err := errors.Join(os.Mkdir(filepath.Dir(leftover), 0o700), os.WriteFile(leftover, nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	if _, err := backUpRecords(context.Background(), e, androidapps.PartMessages); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(e.Scratch, "records")
	want := "restic backup " + filepath.Join(dir, "mms") + "," + filepath.Join(dir, "sms.json") + " tags="
	if l.index(want) < 0 {
		t.Fatalf("no %q in %v", want, l.lines)
	}
}

func TestRestoredMessagesLieNextToTheirPictures(t *testing.T) {
	e, _, run, repo := recordsEngine(t, "", "")
	runner := &recordsRunner{fakeRunner: run}
	e.Runner = runner
	repo.files["s-sms"] = []string{"/records/sms.json", "/records/mms.json", "/records/mms/ab12"}
	run.out[recordsTool+"import sms "] = `{"count":2,"unread":1}` + "\n"
	var notes []string
	e.Note = func(line string) { notes = append(notes, line) }
	err := e.RestoreAppFrom(context.Background(), androidapps.PhoneApp(androidapps.PartMessages), map[androidapps.Part]string{androidapps.PartMessages: "s-sms"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(runner.beside, ",") != "mms,mms.json,sms.json" {
		t.Fatalf("the helper found %v", runner.beside)
	}
	if len(notes) != 1 || notes[0] != "SMS: attachments missing in the backup: 1" {
		t.Fatalf("notes %v", notes)
	}
}

func TestABackupCountsTheAttachmentsThePhoneCannotRead(t *testing.T) {
	e, _, _, _ := recordsEngine(t, `[]`, `{"count":3,"unread":2}`)
	rep, err := backUpRecords(context.Background(), e, androidapps.PartMessages)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Parts[0].Snapshot == "" || rep.Parts[0].Unread != 2 {
		t.Fatalf("report %+v", rep)
	}
}

func TestAHelperThatGivesNoNumberFailsTheBackup(t *testing.T) {
	for _, answer := range []string{"", "Killed", `{}`} {
		e, l, _, _ := recordsEngine(t, `[]`, answer)
		_, err := backUpRecords(context.Background(), e, androidapps.PartCalls)
		if err == nil || !strings.Contains(err.Error(), "did not say how many Call log") || l.index("restic backup ") >= 0 {
			t.Fatalf("%q: error %v, log %v", answer, err, l.lines)
		}
	}
}

func TestTheHelperReadsAccountsOnlyWhereAsked(t *testing.T) {
	e, l, _, _ := recordsEngine(t, `[{}]`, `{"count":1}`)
	e.Accounts = []androidapps.Part{androidapps.PartContacts}
	for _, part := range []androidapps.Part{androidapps.PartContacts, androidapps.PartCalendar} {
		if _, err := backUpRecords(context.Background(), e, part); err != nil {
			t.Fatal(err)
		}
	}
	contacts, calendar := l.lines[l.index(recordsTool+"export contacts ")], l.lines[l.index(recordsTool+"export calendar ")]
	if !strings.HasSuffix(contacts, " accounts") || strings.HasSuffix(calendar, " accounts") {
		t.Fatalf("log %v", l.lines)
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

func TestAPhoneTooFullForThePicturesSaysHowMuchIsMissing(t *testing.T) {
	const answer = `{"error":"too full","missing":2500000}`
	helped, _, _, _ := recordsEngine(t, `[]`, answer)
	served, _, _ := rootlessEngine(t, recordsApp(t, func(appCall) string { return answer }))
	for name, e := range map[string]*androidapps.Engine{"the helper": helped, "the app": served} {
		t.Run(name, func(t *testing.T) {
			_, err := backUpRecords(context.Background(), e, androidapps.PartMessages)
			full, ok := errors.AsType[androidapps.NoRoomError](err)
			if !ok || full.Missing != 2500000 || !strings.Contains(err.Error(), "3 MB more is needed") {
				t.Fatalf("error %v", err)
			}
		})
	}
}

// appCall is what the engine asks the Android app.
type appCall struct {
	Verb, Kind, File string
	Accounts         bool
}

// recordsApp stands in for the Android app on a phone without root. It hands
// each call to answer, closes the connection and returns where it listens.
func recordsApp(t *testing.T, answer func(call appCall) string) string {
	t.Helper()
	// The folder of t.TempDir carries the test's name, and a socket address
	// holds only about a hundred characters.
	dir, err := os.MkdirTemp("", "bv")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	addr := filepath.Join(dir, "s")
	l, err := net.Listen("unix", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			line, _ := bufio.NewReader(conn).ReadBytes('\n')
			var call appCall
			if json.Unmarshal(line, &call) == nil {
				_, _ = conn.Write([]byte(answer(call)))
			}
			_ = conn.Close()
		}
	}()
	return addr
}

func rootlessEngine(t *testing.T, socket string) (*androidapps.Engine, *log, *fakeRepo) {
	t.Helper()
	e, l, _, repo := newEngine(t)
	e.InstallDir, e.RecordsSocket = t.TempDir(), socket
	return e, l, repo
}

func backUpRecords(ctx context.Context, e *androidapps.Engine, part androidapps.Part) (androidapps.Report, error) {
	return e.BackupApp(ctx, androidapps.PhoneApp(part), []androidapps.Part{part})
}

func TestWithoutRootTheAppExportsTheRecords(t *testing.T) {
	for _, part := range androidapps.RecordParts {
		t.Run(string(part), func(t *testing.T) {
			calls := make(chan appCall, 1)
			e, l, _ := rootlessEngine(t, recordsApp(t, func(call appCall) string {
				calls <- call
				if err := os.WriteFile(call.File, []byte(`[{},{}]`), 0o600); err != nil {
					return `{"error":"the file cannot be written"}`
				}
				return `{"count":2}` + "\n"
			}))
			rep, err := backUpRecords(context.Background(), e, part)
			if err != nil {
				t.Fatal(err)
			}
			if got := <-calls; got.Verb != "export" || got.Kind != string(part) || !filepath.IsAbs(got.File) || got.Accounts {
				t.Fatalf("call %v", got)
			}
			if len(rep.Parts) != 1 || rep.Parts[0].Snapshot == "" || rep.Parts[0].Part != part {
				t.Fatalf("report %+v", rep)
			}
			if len(l.lines) != 1 || !strings.HasPrefix(l.lines[0], "restic backup ") {
				t.Fatalf("log %v", l.lines)
			}
			if left, _ := filepath.Glob(filepath.Join(e.Scratch, "*", "*")); len(left) != 0 {
				t.Fatalf("the records stay on disk: %v", left)
			}
		})
	}
}

func TestWithoutRootTheAppIsAskedForAccounts(t *testing.T) {
	calls := make(chan appCall, 1)
	e, _, _ := rootlessEngine(t, recordsApp(t, func(call appCall) string {
		calls <- call
		return `{"count":0}` + "\n"
	}))
	e.Accounts = []androidapps.Part{androidapps.PartCalendar}
	if _, err := backUpRecords(context.Background(), e, androidapps.PartCalendar); err != nil {
		t.Fatal(err)
	}
	if got := <-calls; !got.Accounts {
		t.Fatalf("call %v", got)
	}
}

func TestWithoutRootAnEmptyCalendarIsSkipped(t *testing.T) {
	e, l, _ := rootlessEngine(t, recordsApp(t, func(appCall) string { return `{"count":0}` + "\n" }))
	rep, err := backUpRecords(context.Background(), e, androidapps.PartCalendar)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Parts) != 1 || !rep.Parts[0].Skipped || len(l.lines) != 0 {
		t.Fatalf("report %+v, log %v", rep, l.lines)
	}
}

func TestWithoutRootTheAppImportsTheRecords(t *testing.T) {
	calls := make(chan appCall, 1)
	var body []byte
	e, l, repo := rootlessEngine(t, recordsApp(t, func(call appCall) string {
		body, _ = os.ReadFile(call.File)
		calls <- call
		return `{"count":1}` + "\n"
	}))
	repo.files["s-cal"] = []string{"/records/calendar.json"}
	repo.content = map[string]string{"/records/calendar.json": `[{"title":"Dentist"}]`}
	err := e.RestoreAppFrom(context.Background(), androidapps.PhoneApp(androidapps.PartCalendar), map[androidapps.Part]string{androidapps.PartCalendar: "s-cal"})
	if err != nil {
		t.Fatal(err)
	}
	if got := <-calls; got.Verb != "import" || got.Kind != "calendar" || string(body) != `[{"title":"Dentist"}]` {
		t.Fatalf("call %v, file %s", got, body)
	}
	if len(l.lines) != 1 || !strings.HasPrefix(l.lines[0], "restic restore ") {
		t.Fatalf("log %v", l.lines)
	}
}

func TestWithoutRootAndWithoutTheAppRecordsAreNotRestored(t *testing.T) {
	e, l, _ := rootlessEngine(t, "")
	err := e.RestoreAppFrom(context.Background(), androidapps.PhoneApp(androidapps.PartMessages), map[androidapps.Part]string{androidapps.PartMessages: "s-sms"})
	if err == nil || !strings.Contains(err.Error(), "needs root") || len(l.lines) != 0 {
		t.Fatalf("error %v, log %v", err, l.lines)
	}
}

func TestTheAppsReasonFailsTheBackup(t *testing.T) {
	for name, c := range map[string]struct{ answer, want string }{
		"a missing permission": {`{"error":"Android does not allow reading SMS"}`, "Android does not allow reading SMS"},
		"no number":            {`{}`, "did not say how many SMS"},
		"no answer":            {"", "did not answer"},
	} {
		t.Run(name, func(t *testing.T) {
			e, l, _ := rootlessEngine(t, recordsApp(t, func(appCall) string { return c.answer }))
			_, err := backUpRecords(context.Background(), e, androidapps.PartMessages)
			if err == nil || !strings.Contains(err.Error(), c.want) || len(l.lines) != 0 {
				t.Fatalf("error %v, log %v", err, l.lines)
			}
		})
	}
}

func TestAnAppThatIsGoneFailsTheBackup(t *testing.T) {
	e, l, _ := rootlessEngine(t, filepath.Join(t.TempDir(), "s"))
	_, err := backUpRecords(context.Background(), e, androidapps.PartCalls)
	if err == nil || len(l.lines) != 0 {
		t.Fatalf("error %v, log %v", err, l.lines)
	}
}

func TestCancellingEndsTheWaitForTheApp(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	release := make(chan struct{})
	defer close(release)
	e, _, _ := rootlessEngine(t, recordsApp(t, func(appCall) string {
		cancel()
		<-release
		return ""
	}))
	ended := make(chan error, 1)
	go func() {
		_, err := backUpRecords(ctx, e, androidapps.PartContacts)
		ended <- err
	}()
	select {
	case err := <-ended:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("error %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the backup still waits for the app")
	}
}
