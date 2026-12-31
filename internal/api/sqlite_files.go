package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/sqlitecheck"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// Many apps keep everything in one SQLite file. A broken one is backed up like
// any other, until the last good copy has aged out. The check reads the copy in
// the backup and never opens the app's own file.

const (
	// sqliteCheckTimeout bounds what the check adds to one backup.
	sqliteCheckTimeout = 5 * time.Minute
	// sqliteListEvery is how often a backup is searched for new database files.
	sqliteListEvery = 7 * 24 * time.Hour
	// sqliteSlowEvery is how often a file is checked whose check takes a while
	// or costs traffic.
	sqliteSlowEvery      = 7 * 24 * time.Hour
	sqliteQuickBytes     = 200 << 20
	sqliteMaxBytes       = 4 << 30
	sqliteMaxRemoteBytes = 100 << 20
	// sqliteMaxFiles is how many files of one item are watched, the largest
	// first.
	sqliteMaxFiles      = 200
	sqliteSandboxPrefix = "bombvault-sqlite"
)

var sqliteExtensions = []string{".db", ".db3", ".sqlite", ".sqlite3"}

// sqliteOnDisk is what a database file and its companions look like on disk.
// Two looks with equal stamps saw the same content.
type sqliteOnDisk struct {
	stamps     string
	bytes      int64
	companions []string
}

// sqliteWatch notes which database files of an item held still while restic
// read them. The copy of a file that was being written can look broken although
// the file is fine.
type sqliteWatch struct {
	selection string
	files     []store.SQLiteFile
	listing   store.SQLiteListing
	readAt    time.Time
	resting   map[string]sqliteOnDisk
	gone      bool
}

// watchSQLiteFiles returns the watch for one backup of an item with the given
// selection fingerprint, or nil while nothing would be done with what it sees.
func (s *Service) watchSQLiteFiles(settings store.Settings, targetID, selection string) *sqliteWatch {
	if !settings.AnomalyEnabled {
		return nil
	}
	files, listing, err := s.store.SQLiteFiles(targetID)
	if err != nil {
		log.Printf("api: read the known database files of %s: %v", targetID, err) //nolint:gosec // G706: the id is the row's own
		return nil
	}
	return &sqliteWatch{selection: selection, files: files, listing: listing}
}

// during runs read, which has restic read the item below root, and looks at the
// known files right before and right after it.
func (w *sqliteWatch) during(root string, read func() error) error {
	if w == nil {
		return read()
	}
	w.readAt = time.Now()
	before := w.look(root)
	if err := read(); err != nil {
		return err
	}
	after := w.look(root)
	w.gone = len(after) < len(w.files)
	w.resting = after
	maps.DeleteFunc(w.resting, func(p string, d sqliteOnDisk) bool { return before[p].stamps != d.stamps })
	return nil
}

func (w *sqliteWatch) look(root string) map[string]sqliteOnDisk {
	out := map[string]sqliteOnDisk{}
	for _, f := range w.files {
		if d, ok := lookAtSQLite(hostfs.Native(root + f.Path)); ok {
			out[f.Path] = d
		}
	}
	return out
}

func lookAtSQLite(name string) (sqliteOnDisk, bool) {
	var d sqliteOnDisk
	for _, suffix := range append([]string{""}, sqlitecheck.Companions...) {
		info, err := os.Lstat(name + suffix)
		if errors.Is(err, fs.ErrNotExist) && suffix != "" {
			continue
		}
		if err != nil || !info.Mode().IsRegular() {
			return sqliteOnDisk{}, false
		}
		d.stamps += fmt.Sprintf("%s:%d@%d ", suffix, info.Size(), info.ModTime().UnixNano())
		d.bytes += info.Size()
		if suffix != "" && info.Size() > 0 {
			d.companions = append(d.companions, suffix)
		}
	}
	return d, true
}

// sqliteCheck is the backup whose database files are checked.
type sqliteCheck struct {
	engine     ResticEngine
	repo       string
	mode       restic.Mode
	settings   store.Settings
	targetID   string
	runID      string
	snapshotID string
	watch      *sqliteWatch
}

// checkSQLiteFiles checks the database files in a backup that has just been
// written and puts the item up for the anomaly detection. It never fails the
// backup: a file it cannot judge waits for the next one.
func (s *Service) checkSQLiteFiles(ctx context.Context, in sqliteCheck) {
	w := in.watch
	if w == nil || in.snapshotID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, sqliteCheckTimeout)
	defer cancel()
	now := time.Now()
	defer s.anomalies.markScopesDirty([]anomalyScope{{Kind: anomalyScopeItem, ID: in.targetID}})

	files := slices.DeleteFunc(slices.Clone(w.files), func(f store.SQLiteFile) bool { return w.resting[f.Path].bytes == 0 })
	// A file can also stay on disk and be left out of the backup, so another
	// selection calls for a new search as well.
	if w.gone || w.selection != w.listing.Selection || now.Sub(time.Unix(w.listing.At, 0)) >= sqliteListEvery {
		held, err := s.listSQLiteFiles(ctx, in, now)
		if err != nil {
			log.Printf("api: search the backup of %s for database files: %v", in.targetID, err) //nolint:gosec // G706: the id is the row's own
			return
		}
		files = slices.DeleteFunc(files, func(f store.SQLiteFile) bool { return !slices.Contains(held, f.Path) })
	}
	slices.SortStableFunc(files, func(a, b store.SQLiteFile) int {
		return cmp.Compare(w.resting[a.Path].bytes, w.resting[b.Path].bytes)
	})
	for _, f := range files {
		d := w.resting[f.Path]
		sound := f.Problem == "" && f.LastGoodRunID != ""
		if f.CheckedAt == 0 || f.Content != d.stamps {
			if !sqliteCheckDue(f, d.bytes, restic.IsRemoteRepo(in.repo), now) {
				continue
			}
			database, problem, err := s.sqliteProblem(ctx, in, f, d)
			if ctx.Err() != nil {
				log.Printf("api: the database files of %s were not all checked: %v", in.targetID, ctx.Err()) //nolint:gosec // G706: the id is the row's own
				break
			}
			if err != nil {
				log.Printf("api: %s could not be checked: %v", f.Path, err)
				continue
			}
			if problem != "" {
				log.Printf("api: %s is damaged: %s", f.Path, problem)
			}
			sound = database && problem == ""
			if f.Problem == "" {
				f.BadRunID = in.runID
				if problem != "" && !s.stillHolds(ctx, in, f.LastGoodRunID) {
					f.LastGoodRunID, f.LastGoodAt = "", 0
				}
			}
			f.CheckedAt, f.Content, f.Problem = now.Unix(), d.stamps, problem
		}
		f.RunID, f.RunAt = in.runID, w.readAt.Unix()
		if f.Problem == "" {
			f.BadRunID = ""
		}
		if sound {
			f.LastGoodRunID, f.LastGoodAt = f.RunID, f.RunAt
		}
		if err := s.store.SaveSQLiteFile(f); err != nil {
			log.Printf("api: %v", err)
		}
	}
}

// stillHolds reports whether the repository still has the backup of a run. The
// keep rules can have deleted it while the file could not be judged.
func (s *Service) stillHolds(ctx context.Context, in sqliteCheck, runID string) bool {
	points, err := s.store.RestorePoints([]string{runID})
	if err != nil || points[runID].SnapshotID == "" {
		return false
	}
	_, err = in.engine.Snapshot(ctx, in.repo, points[runID].SnapshotID, in.mode)
	return err == nil
}

// sqliteCheckDue reports whether a file that changed is worth reading back from
// this backup. One that was broken is, as soon as it changes.
func sqliteCheckDue(f store.SQLiteFile, size int64, remote bool, now time.Time) bool {
	limit, quick := int64(sqliteMaxBytes), int64(sqliteQuickBytes)
	if remote {
		limit, quick = sqliteMaxRemoteBytes, 0
	}
	return size <= limit && (size <= quick || f.Problem != "" || now.Sub(time.Unix(f.CheckedAt, 0)) >= sqliteSlowEvery)
}

// sqliteProblem reads the copy of f back from the backup and has SQLite check
// it. It returns what is broken, or "" for a sound file. A file that never was a
// SQLite database, like the .db files of some other programs, is none and has no
// problem.
func (s *Service) sqliteProblem(ctx context.Context, in sqliteCheck, f store.SQLiteFile, d sqliteOnDisk) (database bool, problem string, err error) {
	sandbox, cleanup, err := s.newDrillSandbox(in.settings, sqliteSandboxPrefix)
	if err != nil {
		return false, "", err
	}
	defer cleanup()
	if free, err := s.diskFreeFn()(sandbox); err == nil && uint64(2*d.bytes) > free { //nolint:gosec // G115: a file size is positive
		return false, "", errors.New("not enough free space in the restore folder")
	}
	name := filepath.Join(sandbox, "copy.db")
	var copied int64
	for _, suffix := range append([]string{""}, d.companions...) {
		err := s.retryAfterUnlock(ctx, in.repo, in.mode, func() error {
			return writeFileFrom(name+suffix, func(w io.Writer) error {
				return in.engine.DumpRaw(ctx, in.repo, in.snapshotID, f.Path+suffix, w, in.mode)
			})
		})
		if err != nil {
			return false, "", err
		}
		info, err := os.Stat(name + suffix)
		if err != nil {
			return false, "", err
		}
		copied += info.Size()
	}
	if copied != d.bytes {
		return false, "", fmt.Errorf("the backup holds %d bytes of it, the disk %d", copied, d.bytes)
	}
	database, err = sqlitecheck.IsDatabase(name)
	if err != nil {
		return false, "", err
	}
	if !database {
		if f.LastGoodRunID != "" || f.Problem != "" {
			return true, "its header is damaged", nil
		}
		return false, "", nil
	}
	problem, err = sqlitecheck.Check(ctx, name)
	return true, problem, err
}

// listSQLiteFiles records and returns which files of a backup can be SQLite
// databases.
func (s *Service) listSQLiteFiles(ctx context.Context, in sqliteCheck, now time.Time) ([]string, error) {
	var found []restic.FileEntry
	err := in.engine.LsStreamNoLock(ctx, in.repo, in.snapshotID, in.mode, func(e restic.FileEntry) {
		if e.Type == "file" && e.Size > 0 && slices.Contains(sqliteExtensions, strings.ToLower(path.Ext(e.Path))) {
			found = append(found, e)
		}
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(found, func(a, b restic.FileEntry) int {
		return cmp.Or(cmp.Compare(b.Size, a.Size), cmp.Compare(a.Path, b.Path))
	})
	paths := make([]string, 0, min(len(found), sqliteMaxFiles))
	for _, e := range found[:min(len(found), sqliteMaxFiles)] {
		paths = append(paths, e.Path)
	}
	return paths, s.store.ListedSQLiteFiles(in.targetID, paths, store.SQLiteListing{At: now.Unix(), Selection: in.watch.selection})
}
