// Package sqlitecheck tells a sound SQLite file from a broken one.
package sqlitecheck

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ncruces/go-sqlite3"
	_ "github.com/ncruces/go-sqlite3/driver" // registers the "sqlite3" driver
)

const header = "SQLite format 3\x00"

// Companions are the endings of the files SQLite keeps beside a database that
// is in use. They belong to it: without them the newest changes are missing, or
// a half-written one is not undone.
var Companions = []string{"-wal", "-journal"}

// IsDatabase reports whether the file at path begins like a SQLite database.
func IsDatabase(path string) (bool, error) {
	f, err := os.Open(path) //nolint:gosec // G304: the caller's own copy
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()
	head, err := io.ReadAll(io.LimitReader(f, int64(len(header))))
	return string(head) == header, err
}

// maxProblems is how many lines of a report are read. The first few that do not
// count must not hide one that does.
const maxProblems = 100

// rowRules are the beginnings of the report lines about a row that breaks a rule
// its table declares. Apps cause those with their own migrations, and nothing in
// the file is broken.
var rowRules = []string{"NULL value in ", "CHECK constraint failed ", "NUMERIC value in ", "TEXT value in ", "non-"}

// Check opens the copy of a database at path, together with its companions, and
// has SQLite go through its pages. It returns the first problem, or "" for a
// sound file. An error means that the file could not be judged. The copy is
// written to, because SQLite first brings in what the companions hold.
func Check(ctx context.Context, path string) (problem string, err error) {
	// The exclusive mode reads a write-ahead log without shared memory, which
	// a network share does not offer.
	dsn := url.URL{Scheme: "file", Opaque: (&url.URL{Path: filepath.ToSlash(path)}).EscapedPath(), RawQuery: "_pragma=locking_mode(exclusive)"}
	db, err := sql.Open("sqlite3", dsn.String())
	if err != nil {
		return "", err
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)

	rows, err := db.QueryContext(ctx, fmt.Sprintf("PRAGMA quick_check(%d)", maxProblems))
	if err != nil {
		return verdict(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return verdict(err)
		}
		if line == "ok" || slices.ContainsFunc(rowRules, func(r string) bool { return strings.HasPrefix(line, r) }) {
			continue
		}
		return strings.ReplaceAll(strings.TrimPrefix(line, "*** in database main ***\n"), "\n", ", "), nil
	}
	return verdict(rows.Err())
}

// verdict separates an error that says the file is broken from one that says
// nothing about it. A schema can also use a function or module only the app
// itself brings, and SQLite calls that malformed as well.
func verdict(err error) (string, error) {
	switch {
	case err == nil:
		return "", nil
	case errors.Is(err, sqlite3.CORRUPT_VTAB), strings.Contains(err.Error(), "unknown function"), strings.Contains(err.Error(), "no such "):
		return "", err
	case errors.Is(err, sqlite3.CORRUPT):
		return "the database is malformed", nil
	case errors.Is(err, sqlite3.NOTADB):
		return "its header is damaged", nil
	}
	return "", err
}
