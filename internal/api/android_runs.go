package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strconv"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
	"github.com/junkerderprovinz/bombvault/internal/errcode"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// itemsOf takes parts of each app, but no permissions of the packages in
// withoutPerms. An app with nothing left to take is not in the result.
func itemsOf(apps []androidapps.App, parts []androidapps.Part, repoID string, withoutPerms []string) []androidItem {
	fewer := slices.DeleteFunc(slices.Clone(parts), func(p androidapps.Part) bool { return p == androidapps.PartPermissions })
	items := make([]androidItem, 0, len(apps))
	for _, a := range apps {
		it := androidItem{app: a, parts: parts, repoID: repoID}
		if slices.Contains(withoutPerms, a.Package) {
			it.parts = fewer
		}
		if len(it.parts) > 0 {
			items = append(items, it)
		}
	}
	return items
}

// phoneItem is a part of the phone itself in a run.
func phoneItem(part androidapps.Part, repoID string) androidItem {
	return androidItem{app: androidapps.PhoneApp(part), parts: []androidapps.Part{part}, repoID: repoID}
}

// itemsOfVersions are the restores that put the given backups back, one for each
// app and place. An app that is gone from the phone is known by its backup.
func (s *Service) itemsOfVersions(ids []int64) ([]androidItem, error) {
	apps, err := androidapps.Load(s.cfg.DataDir)
	if err != nil {
		return nil, err
	}
	var items []androidItem
	for _, id := range ids {
		v, err := s.store.AndroidAppVersion(id)
		if err != nil {
			return nil, err
		}
		part := androidapps.Part(v.Part)
		i := slices.IndexFunc(items, func(it androidItem) bool { return it.app.Package == v.Package && it.repoID == v.Repo })
		if i < 0 {
			app := androidapps.App{Package: v.Package, Label: v.Label}
			if at := slices.IndexFunc(apps, func(a androidapps.App) bool { return a.Package == v.Package }); at >= 0 {
				app = apps[at]
			}
			items = append(items, androidItem{app: app, repoID: v.Repo, snaps: map[androidapps.Part]string{}})
			i = len(items) - 1
		}
		if _, twice := items[i].snaps[part]; twice {
			return nil, fmt.Errorf("%s: choose one backup of %s", cmp.Or(v.Label, v.Package), part)
		}
		items[i].app.Installer = cmp.Or(v.Installer, items[i].app.Installer)
		items[i].parts = append(items[i].parts, part)
		items[i].snaps[part] = v.SnapshotID
	}
	return items, nil
}

const androidRunCancelled = "cancelled"

// androidItemName is what the history calls app. The parts of the phone itself
// keep their key, which the phone app names in its own language.
func androidItemName(app androidapps.App) string {
	if androidapps.OfPhone(app.Package) {
		return app.Package
	}
	return cmp.Or(app.Label, app.Package)
}

// noteAndroidRun opens the history row of a run. A row that cannot be written
// costs the history an entry and the phone no backup.
func (s *Service) noteAndroidRun(run androidRun) store.AndroidRun {
	rec := store.AndroidRun{Kind: run.kind, Plan: run.plan}
	if len(run.items) == 1 && len(run.folders) == 0 {
		rec.Subject = androidItemName(run.items[0].app)
	}
	rec, err := s.store.StartAndroidRun(rec)
	if err != nil {
		log.Printf("android: noting the run: %v", err)
	}
	if run.kind == "restore" {
		for _, it := range run.items {
			rec.Bytes += s.restoredBytes(it)
		}
	}
	return rec
}

// restoredBytes is the size of the backups a restore puts back.
func (s *Service) restoredBytes(it androidItem) int64 {
	versions, err := s.store.AndroidAppVersions(it.app.Package)
	if err != nil {
		return 0
	}
	var size int64
	for _, p := range it.parts {
		i := slices.IndexFunc(versions, func(v store.AndroidAppVersion) bool {
			return v.Part == string(p) && v.Repo == it.repoID && (it.snaps == nil || sameSnapshot(v.SnapshotID, it.snaps[p]))
		})
		if i >= 0 {
			size += versions[i].Bytes
		}
	}
	return size
}

// cancelledAndroidRun marks a run as stopped before its end.
func (s *Service) cancelledAndroidRun(rec *store.AndroidRun) {
	rec.Status = androidRunCancelled
	s.setAndroidJob(func(j *androidJob) { j.Cancelled = true })
}

func (s *Service) finishAndroidRun(rec store.AndroidRun) {
	switch {
	case rec.Status == androidRunCancelled:
	case rec.Failed > 0:
		rec.Status = "failed"
	default:
		rec.Status = "success"
	}
	if err := s.store.FinishAndroidRun(rec); err != nil {
		log.Printf("android: noting the end of the run: %v", err)
	}
}

// noteMissingAttachments says in a run and its history that a backup is without
// n attachments of messages, which the phone lists and cannot read any more.
func (s *Service) noteMissingAttachments(rec *store.AndroidRun, app androidapps.App, n int) {
	line := fmt.Sprintf("%s: attachments the phone could not read, missing in the backup: %d", app.Label, n)
	if rec.Error == "" {
		rec.Error, rec.ErrorCode, rec.ErrorItem, rec.ErrorCount = line, codeAttachmentsMissing, androidItemName(app), int64(n)
	}
	s.setAndroidJob(func(j *androidJob) { j.Notes = append(j.Notes, line) })
}

const (
	codeNoRoot             = "no-root"
	codeRunGoing           = "run-going"
	codeCancelled          = "cancelled"
	codeAttachmentsMissing = "attachments-missing"
	codePhoneFull          = "phone-full"
)

// errRunGoing refuses a run of a phone while another one goes.
var errRunGoing = errors.New("another app run is going")

// phoneCode is the code of an error only a phone has, empty for any other.
func phoneCode(err error) string {
	switch {
	case errors.Is(err, errCardMissing):
		return codeCardMissing
	case errors.Is(err, androidapps.ErrNoRoot):
		return codeNoRoot
	case errors.Is(err, errRunGoing):
		return codeRunGoing
	}
	return ""
}

// androidFailure is why an app or folder of a run failed. The phone app words
// the code in its own language and shows Error where there is none.
type androidFailure struct {
	Code string `json:"code"`
	Item string `json:"item"`
	// Count is how many bytes a phone without room for the backup lacks.
	Count int64  `json:"count"`
	Error string `json:"error"`
}

// androidCode is the code the history keeps for err.
func androidCode(err error) string {
	if code := phoneCode(err); code != "" {
		return code
	}
	switch {
	case errors.Is(err, context.Canceled):
		return codeCancelled
	case errors.Is(err, errSetPathMissing):
		return codeSetPathMissing
	}
	if code := errcode.ClassifyError(err); code != "" {
		return code
	}
	if isSignedOut(err) {
		return codeSignedOut
	}
	return ""
}

// failAndroidItem notes what went wrong with one app or folder of a run, which
// goes on with the next. The history keeps the first reason. label is what the
// sentence calls the item.
func (s *Service) failAndroidItem(rec *store.AndroidRun, name, label string, err error) {
	line := scrubError(err)
	if label != "" {
		line = label + ": " + line
	}
	failure := androidFailure{Code: androidCode(err), Item: name, Error: line}
	if full, ok := errors.AsType[androidapps.NoRoomError](err); ok {
		failure.Code, failure.Count = codePhoneFull, full.Missing
	}
	if rec.Failed == 0 {
		rec.Error, rec.ErrorCode, rec.ErrorItem, rec.ErrorCount = line, failure.Code, name, failure.Count
	}
	rec.Failed++
	s.setAndroidJob(func(j *androidJob) {
		j.Errors = append(j.Errors, line)
		j.Failures = append(j.Failures, failure)
	})
}

// countFiles adds one backup to the file counts of a run. had is how many files
// the backup before it read.
func countFiles(rec *store.AndroidRun, c androidapps.FileCounts, had int64) {
	rec.FilesNew += c.New
	rec.FilesChanged += c.Changed
	rec.FilesRemoved += max(0, had-(c.Total-c.New))
}

// backupAndroidFolders backs up the file sets of a run one after another.
func (s *Service) backupAndroidFolders(ctx context.Context, ids []string, keep int, rec *store.AndroidRun) {
	bctx := withKeepLast(WithBulkReplicateSuppressed(context.WithoutCancel(ctx)), keep)
	for _, id := range ids {
		if ctx.Err() != nil {
			s.cancelledAndroidRun(rec)
			break
		}
		s.backupAndroidFolder(ctx, bctx, id, rec)
		s.setAndroidJob(func(j *androidJob) { j.Done++ })
	}
	s.finishFilesBatch(bctx, ids)
}

// backupAndroidFolder backs up one file set under bctx. The end of ctx stops it
// at once, because a folder can take hours.
func (s *Service) backupAndroidFolder(ctx, bctx context.Context, id string, rec *store.AndroidRun) {
	set, err := s.store.GetFileSet(id)
	if err != nil {
		s.failAndroidItem(rec, "", "", err)
		return
	}
	s.setAndroidJob(func(j *androidJob) { j.Current = set.Name })
	had, _, err := s.store.LastSourceFiles(id)
	if err != nil {
		log.Printf("android: reading the last backup of %q: %v", set.Name, err)
	}
	defer context.AfterFunc(ctx, func() { s.CancelBackupRun("files:"+set.Name, "") })()
	sum, err := s.backupFileSetOneForBatch(bctx, id)
	switch {
	case IsBackupCancelled(err):
		s.cancelledAndroidRun(rec)
	case err != nil:
		s.failAndroidItem(rec, set.Name, set.Name, err)
	default:
		rec.Folders++
		rec.Bytes += sum.SourceBytes
		if sum.Measured {
			countFiles(rec, androidapps.FileCounts{Total: sum.SourceFiles, New: sum.FilesNew, Changed: sum.FilesChanged}, had)
		}
	}
}

// androidRunView is a run as the history and the last backup show it.
type androidRunView struct {
	ID           string `json:"id"`
	Kind         string `json:"kind"`
	Plan         string `json:"plan"`
	Subject      string `json:"subject"`
	Status       string `json:"status"`
	StartedAt    int64  `json:"startedAt"`
	FinishedAt   int64  `json:"finishedAt"`
	Apps         int    `json:"apps"`
	Folders      int    `json:"folders"`
	Failed       int    `json:"failed"`
	Bytes        int64  `json:"bytes"`
	FilesNew     int64  `json:"filesNew"`
	FilesChanged int64  `json:"filesChanged"`
	FilesRemoved int64  `json:"filesRemoved"`
	Error        string `json:"error"`
	ErrorCode    string `json:"errorCode"`
	ErrorItem    string `json:"errorItem"`
	ErrorCount   int64  `json:"errorCount"`
	Note         string `json:"note"`
}

const (
	usualAndroidRuns = 50
	mostAndroidRuns  = 1000
)

// GET /api/android/runs
func (h *Handler) handleAndroidRuns(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	limit := usualAndroidRuns
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > mostAndroidRuns {
			writeJSON(w, http.StatusBadRequest, failEnvelope(errors.New("limit between 1 and 1000")))
			return
		}
		limit = n
	}
	rows, err := h.svc.store.ListAndroidRuns(limit)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	out := make([]androidRunView, 0, len(rows))
	for _, a := range rows {
		out = append(out, androidRunView(a))
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"runs": out}))
}
