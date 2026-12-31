package sqlitecheck_test

import (
	"bytes"
	"context"
	"database/sql"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/sqlitecheck"
)

func open(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func run(t *testing.T, db *sql.DB, stmts ...string) {
	t.Helper()
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
}

const fill = `with recursive n(i) as (select 1 union all select i + 1 from n where i < 2000)
insert into episodes(title) select 'episode ' || i || hex(zeroblob(40)) from n`

func library(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sonarr.db")
	db := open(t, path)
	run(t, db, "create table episodes(id integer primary key, title text)", "create index titles on episodes(title)", fill)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func overwrite(t *testing.T, path string, at int64, data []byte) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_RDWR, 0) //nolint:gosec // G304: a file of the test
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt(data, at); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestCheckPassesASoundFile(t *testing.T) {
	if problem, err := sqlitecheck.Check(context.Background(), library(t)); problem != "" || err != nil {
		t.Errorf("Check = %q, %v, want a sound file", problem, err)
	}
}

func TestCheckFindsDamage(t *testing.T) {
	for name, damage := range map[string]func(t *testing.T, path string){
		"a page of zeros":   func(t *testing.T, path string) { overwrite(t, path, 5*4096, make([]byte, 4096)) },
		"a page of noise":   func(t *testing.T, path string) { overwrite(t, path, 7*4096, bytes.Repeat([]byte{0xa7, 3}, 2048)) },
		"a header of zeros": func(t *testing.T, path string) { overwrite(t, path, 0, make([]byte, 100)) },
		"a file cut in half": func(t *testing.T, path string) {
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Truncate(path, info.Size()/2); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			path := library(t)
			damage(t, path)
			problem, err := sqlitecheck.Check(context.Background(), path)
			if err != nil || problem == "" {
				t.Errorf("Check = %q, %v, want the damage", problem, err)
			}
			if strings.Contains(problem, "episode ") {
				t.Errorf("Check = %q, which quotes a row", problem)
			}
		})
	}
}

// An app that is running keeps its newest rows in the -wal file. Copied
// together the two are one sound database, and the main file alone may not be.
func TestCheckReadsTheWriteAheadLogBesideTheFile(t *testing.T) {
	live := filepath.Join(t.TempDir(), "radarr.db")
	db := open(t, live)
	run(t, db, "pragma journal_mode=wal", "pragma wal_autocheckpoint=0",
		"create table episodes(id integer primary key, title text)", fill)

	dir := t.TempDir()
	for _, suffix := range []string{"", "-wal"} {
		copyFile(t, live+suffix, filepath.Join(dir, "radarr.db"+suffix))
	}
	if problem, err := sqlitecheck.Check(context.Background(), filepath.Join(dir, "radarr.db")); problem != "" || err != nil {
		t.Errorf("Check = %q, %v, want a sound file", problem, err)
	}
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	in, err := os.Open(from) //nolint:gosec // G304: a file of the test
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = in.Close() }()
	out, err := os.Create(to) //nolint:gosec // G304: a file of the test
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
}

// SQLite lets rows break a rule the table declares, for example after a
// migration that switched the checks off. The file itself is fine.
func TestCheckIgnoresRowsThatBreakADeclaredRule(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ha.db")
	db := open(t, path)
	run(t, db, "create table states(id integer primary key, state text, attributes text)",
		"insert into states values (1, null, 'x')",
		"pragma writable_schema=on",
		"update sqlite_schema set sql = 'create table states(id integer primary key, state text not null, attributes text check (attributes = ''y''))' where name = 'states'",
		"pragma writable_schema=reset")
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if problem, err := sqlitecheck.Check(context.Background(), path); problem != "" || err != nil {
		t.Errorf("Check = %q, %v, want a sound file", problem, err)
	}
}

// Search indexes are virtual tables of an extension that may be missing here.
func TestCheckJudgesAFileWithATableOfAMissingExtension(t *testing.T) {
	for name, damaged := range map[string]bool{"sound": false, "damaged": true} {
		t.Run(name, func(t *testing.T) {
			path := library(t)
			db := open(t, path)
			run(t, db,
				"pragma writable_schema=on",
				`insert into sqlite_schema(type, name, tbl_name, rootpage, sql)
					values('table', 'search', 'search', 0, 'CREATE VIRTUAL TABLE search USING appsearch(title)')`,
			)
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			if damaged {
				overwrite(t, path, 4*4096, bytes.Repeat([]byte{0xa7}, 4096))
			}
			problem, err := sqlitecheck.Check(context.Background(), path)
			if err != nil || (problem != "") != damaged {
				t.Errorf("Check = %q, %v, want damaged = %v", problem, err, damaged)
			}
		})
	}
}

func TestCheckLeavesAFileItCannotJudgeOpen(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if problem, err := sqlitecheck.Check(ctx, library(t)); problem != "" || err == nil {
		t.Errorf("Check = %q, %v, want an error and no verdict", problem, err)
	}
}

func TestIsDatabaseReadsTheHeader(t *testing.T) {
	other := filepath.Join(t.TempDir(), "other.db")
	empty := filepath.Join(t.TempDir(), "empty.db")
	for path, content := range map[string]string{other: "\x00\x05\x16\x07Berkeley DB of some size", empty: ""} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range map[string]bool{library(t): true, other: false, empty: false} {
		if got, err := sqlitecheck.IsDatabase(path); got != want || err != nil {
			t.Errorf("IsDatabase(%s) = %v, %v, want %v", filepath.Base(path), got, err, want)
		}
	}
}
