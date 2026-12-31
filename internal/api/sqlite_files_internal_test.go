package api

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// sqliteFixture backs up one container whose folder holds database files. Its
// repository keeps what each file held when the backup read it.
type sqliteFixture struct {
	*engineFixture
	t      *testing.T
	target string
	dir    string
	repo   *copyingEngine
	runs   int
	// selection stands for what the item is set up to back up.
	selection string
}

// copyingEngine is a repository of whole folders.
type copyingEngine struct {
	previewEngine
	snaps map[string]map[string][]byte
	dumps int
	lists int
}

func (e *copyingEngine) DumpRaw(_ context.Context, _, id, path string, w io.Writer, _ restic.Mode) error {
	e.dumps++
	data, ok := e.snaps[id][path]
	if !ok {
		return errors.New("path not found in snapshot")
	}
	_, err := w.Write(data)
	return err
}

func (e *copyingEngine) LsStreamNoLock(_ context.Context, _, id string, _ restic.Mode, onEntry func(restic.FileEntry)) error {
	e.lists++
	for p, data := range e.snaps[id] {
		onEntry(restic.FileEntry{Path: p, Type: "file", Size: int64(len(data))})
	}
	return nil
}

func (e *copyingEngine) Snapshot(_ context.Context, _, id string, _ restic.Mode) (restic.Snapshot, error) {
	if _, ok := e.snaps[id]; !ok {
		return restic.Snapshot{}, errors.New("no matching ID found")
	}
	return restic.Snapshot{ID: id}, nil
}

func newSQLiteFixture(t *testing.T) *sqliteFixture {
	t.Helper()
	f := &sqliteFixture{engineFixture: newEngineFixture(t), t: t, repo: &copyingEngine{snaps: map[string]map[string][]byte{}}}
	root := filepath.ToSlash(t.TempDir())
	f.svc.cfg = config.Config{HostMountRoot: root}
	f.svc.engine = f.repo
	f.now = time.Now().Unix()
	f.target = f.container(t, "sonarr")
	f.dir = root + "/appdata/sonarr"
	if err := os.MkdirAll(f.dir, 0o750); err != nil {
		t.Fatal(err)
	}
	return f
}

// backup runs one backup and the check after it. during runs while restic
// reads, and skip names files the backup leaves out.
func (f *sqliteFixture) backup(during func(), skip ...string) string {
	f.t.Helper()
	f.runs++
	run, err := f.st.StartRun(f.target, "backup")
	if err != nil {
		f.t.Fatal(err)
	}
	settings, err := f.st.GetSettings()
	if err != nil {
		f.t.Fatal(err)
	}
	settings.RestoreFolder = "restore"
	watch := f.svc.watchSQLiteFiles(settings, f.target, f.selection)
	files := map[string][]byte{}
	err = watch.during("", func() error {
		entries, err := os.ReadDir(f.dir)
		if err != nil {
			return err
		}
		for _, e := range entries {
			data, err := os.ReadFile(filepath.Join(f.dir, e.Name()))
			if err != nil {
				return err
			}
			files[f.dir+"/"+e.Name()] = data
		}
		if during != nil {
			during()
		}
		return nil
	})
	if err != nil {
		f.t.Fatal(err)
	}
	for _, name := range skip {
		delete(files, f.dir+"/"+name)
	}
	id := "snap-" + run
	f.repo.snaps[id] = files
	if err := f.st.FinishRunMeasured(run, "success", id, 1, "", nil, ""); err != nil {
		f.t.Fatal(err)
	}
	f.svc.checkSQLiteFiles(context.Background(), sqliteCheck{
		engine: f.repo, repo: "/repo", settings: settings, targetID: f.target, runID: run, snapshotID: id, watch: watch,
	})
	return run
}

func (f *sqliteFixture) database(name string) string {
	f.t.Helper()
	p := filepath.Join(f.dir, name)
	db, err := sql.Open("sqlite3", "file:"+filepath.ToSlash(p))
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	for _, stmt := range []string{
		"create table if not exists episodes(id integer primary key, title text)",
		`with recursive n(i) as (select 1 union all select i + 1 from n where i < 500)
			insert into episodes(title) select hex(zeroblob(60)) from n`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			f.t.Fatal(err)
		}
	}
	return p
}

// breakPage overwrites the third page of a database file, as a dying disk or a
// copy over a running app does.
func (f *sqliteFixture) breakPage(name string) {
	f.t.Helper()
	p := filepath.Join(f.dir, name)
	data, err := os.ReadFile(p) //nolint:gosec // G304: a file of the test
	if err != nil {
		f.t.Fatal(err)
	}
	copy(data[2*4096:], bytes.Repeat([]byte{0xa7}, 4096))
	f.write(name, data)
}

func (f *sqliteFixture) write(name string, data []byte) {
	f.t.Helper()
	p := filepath.Join(f.dir, name)
	if err := os.WriteFile(p, data, 0o600); err != nil { //nolint:gosec // G703: a file of the test
		f.t.Fatal(err)
	}
	// Two writes in one test can fall into the same tick of the clock.
	f.runs++
	at := time.Now().Add(time.Duration(f.runs) * time.Second)
	if err := os.Chtimes(p, at, at); err != nil {
		f.t.Fatal(err)
	}
}

func (f *sqliteFixture) finding() *store.Anomaly {
	f.t.Helper()
	f.pass(f.t)
	for _, row := range f.openRows(f.t) {
		if row.Metric == metricSQLiteDamaged && row.State == "open" {
			return &row
		}
	}
	return nil
}

func TestBrokenSQLiteFileIsReportedWithTheLastGoodBackup(t *testing.T) {
	f := newSQLiteFixture(t)
	f.database("sonarr.db")
	f.backup(nil)
	good := f.backup(nil)
	if row := f.finding(); row != nil {
		t.Fatalf("a sound file was reported: %+v", row)
	}

	f.breakPage("sonarr.db")
	bad := f.backup(nil)
	row := f.finding()
	if row == nil {
		t.Fatal("the broken file was not reported")
	}
	if row.Severity != "critical" || row.Detector != detectorIntegrity || row.LastGoodRunID != good || row.RunID != bad {
		t.Errorf("finding = %+v, want a critical integrity finding from %s with %s as the last good backup", row, bad, good)
	}
	held, reason, err := f.e.RetentionHeld(context.Background(), anomalyScope{Kind: anomalyScopeItem, ID: f.target})
	if err != nil || !held || reason != "a database file in it is damaged" {
		t.Errorf("held = %v, %q, %v, want the old backups kept", held, reason, err)
	}

	page, err := f.svc.ListAnomalies(context.Background(), store.AnomalyFilter{})
	if err != nil || len(page.Anomalies) != 1 {
		t.Fatalf("findings = %+v, %v", page.Anomalies, err)
	}
	line := anomalyMessageLine(page.Anomalies[0])
	for _, want := range []string{"database appdata/sonarr/sonarr.db", "sonarr", "is damaged. Restore a backup from before that, even if the app still seems to work. Last good backup: ", "until the file is fine again or you acknowledge this"} {
		if !strings.Contains(line, want) {
			t.Errorf("message = %q, want %q in it", line, want)
		}
	}
	if strings.Contains(line, "mark it as expected") {
		t.Errorf("message = %q, which offers what this finding does not have", line)
	}
}

func TestSQLiteFindingEndsWhenABackupHoldsASoundFileAgain(t *testing.T) {
	f := newSQLiteFixture(t)
	p := f.database("sonarr.db")
	sound, err := os.ReadFile(p) //nolint:gosec // G304: a file of the test
	if err != nil {
		t.Fatal(err)
	}
	f.backup(nil)
	f.breakPage("sonarr.db")
	f.backup(nil)
	row := f.finding()
	if row == nil || row.LastGoodRunID != "" {
		t.Fatalf("finding = %+v, want one that knows no good backup", row)
	}
	f.write("sonarr.db", sound)
	f.backup(nil)
	if row := f.finding(); row != nil {
		t.Errorf("the finding stayed open: %+v", row)
	}
}

func TestSQLiteFileWrittenDuringTheBackupIsNotJudged(t *testing.T) {
	f := newSQLiteFixture(t)
	f.database("sonarr.db")
	f.backup(nil)
	f.breakPage("sonarr.db")
	data, err := os.ReadFile(filepath.Join(f.dir, "sonarr.db"))
	if err != nil {
		t.Fatal(err)
	}
	f.backup(func() { f.write("sonarr.db", data) })
	if row := f.finding(); row != nil {
		t.Errorf("a file that changed while it was read was reported: %+v", row)
	}
	f.backup(func() { f.write("sonarr.db-wal", []byte("frames")) })
	if row := f.finding(); row != nil {
		t.Errorf("a file whose log appeared while it was read was reported: %+v", row)
	}
	if f.repo.dumps != 0 {
		t.Errorf("%d copies were read back, want none", f.repo.dumps)
	}
}

func TestSQLiteFileWithoutItsLogInTheBackupIsNotJudged(t *testing.T) {
	f := newSQLiteFixture(t)
	f.database("sonarr.db")
	f.backup(nil)
	f.breakPage("sonarr.db")
	f.write("sonarr.db-wal", []byte("frames"))
	f.backup(nil, "sonarr.db-wal")
	if row := f.finding(); row != nil {
		t.Errorf("a copy that misses its log was reported: %+v", row)
	}
}

func TestUnchangedSQLiteFileIsReadBackOnlyOnce(t *testing.T) {
	f := newSQLiteFixture(t)
	f.database("sonarr.db")
	f.backup(nil)
	f.backup(nil)
	last := f.backup(nil)
	files, _, err := f.st.SQLiteFiles(f.target)
	if err != nil || len(files) != 1 {
		t.Fatalf("files = %+v, %v", files, err)
	}
	if f.repo.dumps != 1 || f.repo.lists != 1 {
		t.Errorf("read back %d times and listed %d times, want once each", f.repo.dumps, f.repo.lists)
	}
	if files[0].LastGoodRunID != last {
		t.Errorf("last good backup = %s, want the newest one %s", files[0].LastGoodRunID, last)
	}
}

func TestSQLiteFileThatLostItsHeaderIsReported(t *testing.T) {
	f := newSQLiteFixture(t)
	f.database("sonarr.db")
	f.write("thumbs.db", []byte("\xd0\xcf\x11\xe0 some other format"))
	f.backup(nil)
	good := f.backup(nil)
	f.write("sonarr.db", make([]byte, 3*4096))
	f.write("thumbs.db", []byte("\xd0\xcf\x11\xe0 changed"))
	f.backup(nil)
	row := f.finding()
	if row == nil || row.LastGoodRunID != good || row.Observed != 1 {
		t.Fatalf("finding = %+v, want only sonarr.db with %s as its last good backup", row, good)
	}
}

func TestSQLiteFindingNamesNoGoodBackupThatIsGone(t *testing.T) {
	f := newSQLiteFixture(t)
	f.database("sonarr.db")
	f.backup(nil)
	good := f.backup(nil)
	delete(f.repo.snaps, "snap-"+good)
	f.breakPage("sonarr.db")
	f.backup(nil)
	row := f.finding()
	if row == nil || row.LastGoodRunID != "" || strings.Contains(row.Details, "lastGoodAt") {
		t.Errorf("finding = %+v, want one without a last good backup", row)
	}
}

func TestSQLiteFileLeftOutOfTheBackupIsForgotten(t *testing.T) {
	f := newSQLiteFixture(t)
	f.database("sonarr.db")
	f.backup(nil)
	f.breakPage("sonarr.db")
	f.backup(nil)
	if f.finding() == nil {
		t.Fatal("the broken file was not reported")
	}
	f.selection = "without the database"
	f.backup(nil, "sonarr.db")
	if files, _, err := f.st.SQLiteFiles(f.target); err != nil || len(files) != 0 {
		t.Errorf("files = %+v, %v, want none, because the backup holds none", files, err)
	}
	if row := f.finding(); row != nil {
		t.Errorf("the finding stayed open: %+v", row)
	}
}

func TestDeletedSQLiteFileEndsItsFinding(t *testing.T) {
	f := newSQLiteFixture(t)
	f.database("sonarr.db")
	f.backup(nil)
	f.breakPage("sonarr.db")
	f.backup(nil)
	if f.finding() == nil {
		t.Fatal("the broken file was not reported")
	}
	if err := os.Remove(filepath.Join(f.dir, "sonarr.db")); err != nil {
		t.Fatal(err)
	}
	f.backup(nil)
	if row := f.finding(); row != nil {
		t.Errorf("the finding about a file that is gone stayed open: %+v", row)
	}
}

func TestSQLiteCheckIsDueBySizeAndPlace(t *testing.T) {
	now := time.Unix(testNow, 0)
	yesterday, lastWeek := testNow-86400, testNow-8*86400
	for name, tc := range map[string]struct {
		bytes, checkedAt int64
		problem          string
		remote           bool
		want             bool
	}{
		"small, checked yesterday":            {bytes: 20 * mib, checkedAt: yesterday, want: true},
		"large, checked yesterday":            {bytes: 900 * mib, checkedAt: yesterday},
		"large, never checked":                {bytes: 900 * mib, want: true},
		"large, checked last week":            {bytes: 900 * mib, checkedAt: lastWeek, want: true},
		"large and broken, checked yesterday": {bytes: 900 * mib, checkedAt: yesterday, problem: "x", want: true},
		"huge":                                {bytes: 9 * gib, checkedAt: 0},
		"small and remote, checked yesterday": {bytes: 20 * mib, checkedAt: yesterday, remote: true},
		"small and remote, checked last week": {bytes: 20 * mib, checkedAt: lastWeek, remote: true, want: true},
		"large and remote":                    {bytes: 900 * mib, remote: true},
	} {
		t.Run(name, func(t *testing.T) {
			got := sqliteCheckDue(store.SQLiteFile{CheckedAt: tc.checkedAt, Problem: tc.problem}, tc.bytes, tc.remote, now)
			if got != tc.want {
				t.Errorf("due = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDetectSQLiteNamesTheFileWithTheOldestGoodBackup(t *testing.T) {
	found, absent := detectSQLite([]store.SQLiteFile{
		{Path: "/a.db", Problem: "x", RunID: "r9", BadRunID: "r9"},
		{Path: "/b.db", Problem: "x", RunID: "r9", BadRunID: "r8", LastGoodRunID: "r7", LastGoodAt: 700},
		{Path: "/c.db", Problem: "x", RunID: "r9", BadRunID: "r5", LastGoodRunID: "r4", LastGoodAt: 400},
		{Path: "/d.db", LastGoodRunID: "r1", LastGoodAt: 100},
	})
	if len(found) != 1 || len(absent) != 0 {
		t.Fatalf("found = %+v, absent = %+v, want one finding", found, absent)
	}
	got := found[0]
	if got.Details["file"] != "/c.db" || got.Observed != 3 || got.LastGoodRunID != "r4" || got.OnsetRunID != "r5" {
		t.Errorf("finding = %+v, want /c.db of three with r4 as the last good backup", got)
	}
}
