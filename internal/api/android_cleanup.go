package api

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
	"github.com/junkerderprovinz/bombvault/internal/progress"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// The steps of a clean-up, in the order it takes them.
const (
	cleanupDeleting = "delete"
	cleanupPruning  = "prune"
)

// The codes of a clean-up that was refused as a whole.
const (
	codeCleanupEmpty     = "cleanup-empty"
	codeCleanupUnknown   = "cleanup-unknown"
	codeCleanupProtected = "cleanup-protected"
	codeCleanupNewest    = "cleanup-newest"
	// codeCleanupAppendOnly is a place that lets nothing be deleted.
	codeCleanupAppendOnly = "cleanup-append-only"
)

// cleanupRefusal is why none of the chosen backups were deleted.
type cleanupRefusal struct{ code, text string }

func (e *cleanupRefusal) Error() string { return e.text }

// androidCleanup is the running clean-up, or the last one. Freed is null
// where the place cannot be measured.
type androidCleanup struct {
	Running bool    `json:"running"`
	Step    string  `json:"step,omitempty"`
	Percent float64 `json:"percent"`
	Deleted int     `json:"deleted"`
	Freed   *int64  `json:"freed"`
	Error   string  `json:"error"`
	EndedAt int64   `json:"endedAt,omitempty"`
}

// phoneBackup is one snapshot of the phone as the clean-up lists it.
type phoneBackup struct {
	ID string `json:"id"`
	At int64  `json:"at"`
	// Bytes is what the backup holds, Added what it wrote. Data shared with
	// other backups stays, so Added is nearer to what deleting it frees.
	Bytes     int64  `json:"bytes"`
	Added     int64  `json:"added"`
	Package   string `json:"package,omitempty"`
	Part      string `json:"part,omitempty"`
	Set       string `json:"set,omitempty"`
	Protected bool   `json:"protected"`
	Newest    bool   `json:"newest"`
	// time orders backups made within the same second.
	time time.Time
}

func (b phoneBackup) item() string { return b.Package + "\n" + b.Part + "\n" + b.Set }

// packageRe is what Android takes as the name of an app. A tag can hold
// anything, and the name becomes part of the folders a restore writes to.
var packageRe = regexp.MustCompile(`^\w+(\.\w+)*$`)

func appOfTags(tags []string) (pkg, part string) {
	for _, t := range tags {
		if rest, ok := strings.CutPrefix(t, "app:"); ok {
			if p, q, found := strings.Cut(rest, ":"); found && packageRe.MatchString(p) {
				return p, q
			}
		}
	}
	return "", ""
}

// phoneBackupsIn picks the backups of this phone out of snaps, newest first. A
// repository shared with a server or another phone holds more than that.
func (s *Service) phoneBackupsIn(repoID string, snaps []restic.Snapshot) ([]phoneBackup, error) {
	repoID = strings.TrimSpace(repoID)
	sets, err := s.store.ListFileSets()
	if err != nil {
		return nil, err
	}
	versions := map[string][]store.AndroidAppVersion{}
	var out []phoneBackup
	for _, sn := range snaps {
		at := parseSnapshotTime(sn.Time)
		b := phoneBackup{ID: sn.ID, At: at.Unix(), Protected: slices.Contains(sn.Tags, restic.ProtectedTag), time: at}
		if sn.Summary != nil {
			b.Bytes = clampToInt64(sn.Summary.TotalBytesProcessed)
		}
		if pkg, part := appOfTags(sn.Tags); pkg != "" {
			if _, read := versions[pkg]; !read {
				if versions[pkg], err = s.store.AndroidAppVersions(pkg); err != nil {
					return nil, err
				}
			}
			i := slices.IndexFunc(versions[pkg], func(v store.AndroidAppVersion) bool {
				return v.Part == part && v.Repo == repoID && sameSnapshot(v.SnapshotID, sn.ID)
			})
			if i < 0 {
				continue
			}
			b.Package, b.Part = pkg, part
			b.Protected = b.Protected || versions[pkg][i].Protected
		} else {
			i := slices.IndexFunc(sets, func(set store.FileSet) bool {
				return set.Repo == repoID && slices.Contains(sn.Tags, "fileset:"+set.Name)
			})
			if i < 0 {
				continue
			}
			b.Set = sets[i].Name
		}
		out = append(out, b)
	}
	slices.SortStableFunc(out, func(a, b phoneBackup) int { return b.time.Compare(a.time) })
	seen := map[string]bool{}
	for i := range out {
		out[i].Newest = !seen[out[i].item()]
		seen[out[i].item()] = true
	}
	return out, nil
}

// androidBackups lists what this phone has in the place repoID names.
func (s *Service) androidBackups(ctx context.Context, repoID string) ([]phoneBackup, error) {
	repo, mode, err := s.androidRepoAndMode(repoID)
	if err != nil {
		return nil, err
	}
	if localRepoMissing(repo) {
		return nil, nil
	}
	snaps, err := s.engine.Snapshots(ctx, repo, mode)
	if err != nil {
		return nil, err
	}
	list, err := s.phoneBackupsIn(repoID, snaps)
	if err != nil {
		return nil, err
	}
	metas, err := s.engine.SnapshotsMeta(ctx, repo, mode)
	if err != nil {
		return nil, err
	}
	added := map[string]int64{}
	for _, m := range metas {
		if m.Summary != nil {
			added[m.ID] = clampToInt64(m.Summary.DataAdded)
		}
	}
	for i := range list {
		list[i].Added = added[list[i].ID]
	}
	return list, nil
}

func (s *Service) androidRepoAndMode(repoID string) (string, restic.Mode, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return "", restic.Mode{}, err
	}
	repo, err := s.androidRepoPlace(settings, repoID)
	if err != nil {
		return "", restic.Mode{}, err
	}
	return repo, s.primaryModeFor(settings, "files", repo), nil
}

// chosenForCleanup returns the backups ids name, or why one of them has to stay.
func chosenForCleanup(list []phoneBackup, ids []string) ([]phoneBackup, error) {
	if len(ids) == 0 {
		return nil, &cleanupRefusal{codeCleanupEmpty, "choose at least one backup"}
	}
	var out []phoneBackup
	for _, id := range ids {
		i := slices.IndexFunc(list, func(b phoneBackup) bool { return b.ID == id })
		switch {
		case i < 0:
			return nil, &cleanupRefusal{codeCleanupUnknown, "a chosen backup is not there any more, look at the list again"}
		case list[i].Protected:
			return nil, &cleanupRefusal{codeCleanupProtected, "a protected backup stays"}
		case list[i].Newest:
			return nil, &cleanupRefusal{codeCleanupNewest, "the newest backup stays"}
		}
		out = append(out, list[i])
	}
	return out, nil
}

// startAndroidCleanup deletes the backups choose picks and gives their space
// back. choose gets a fresh listing, made under the lock the clean-up deletes
// with. plan names the plan whose time had come, empty for a person. It returns
// how many will go.
func (s *Service) startAndroidCleanup(ctx context.Context, repoID, plan string, choose func([]phoneBackup) ([]phoneBackup, error)) (int, error) {
	repo, mode, err := s.androidRepoAndMode(repoID)
	if err != nil {
		return 0, err
	}
	if f := s.primaryAppendOnly("files", repo); f != appendOnlyNone {
		return 0, &cleanupRefusal{codeCleanupAppendOnly, appendOnlyRefusal(f).Error()}
	}
	unlock, free := s.tryLockDomainFor("files", "delete")
	if !free {
		return 0, s.busyErr("files", errDomainBusy)
	}
	chosen, err := func() ([]phoneBackup, error) {
		if localRepoMissing(repo) {
			return choose(nil)
		}
		snaps, err := s.engine.Snapshots(ctx, repo, mode)
		if err != nil {
			return nil, err
		}
		list, err := s.phoneBackupsIn(repoID, snaps)
		if err != nil {
			return nil, err
		}
		return choose(list)
	}()
	if err != nil || len(chosen) == 0 {
		unlock()
		return 0, err
	}
	s.setAndroidCleanup(func(c *androidCleanup) { *c = androidCleanup{Running: true, Step: cleanupDeleting} })
	s.deletePrunes.Add(1)
	go func() {
		defer s.deletePrunes.Done()
		defer unlock()
		rec := s.noteAndroidCleanup(plan, chosen)
		err := s.runAndroidCleanup(repoID, repo, mode, chosen)
		if freed := s.androidCleanupNow().Freed; freed != nil {
			rec.Bytes = *freed
		}
		if err != nil {
			rec.Failed, rec.Error = 1, scrubError(err)
		}
		s.finishAndroidRun(rec)
		s.setAndroidCleanup(func(c *androidCleanup) {
			c.Running, c.EndedAt, c.Error = false, time.Now().Unix(), scrubError(err)
		})
	}()
	return len(chosen), nil
}

// noteAndroidCleanup opens the history row of a clean-up, with the number of
// apps and folders it deletes backups of.
func (s *Service) noteAndroidCleanup(plan string, chosen []phoneBackup) store.AndroidRun {
	rec, err := s.store.StartAndroidRun(store.AndroidRun{Kind: "cleanup", Plan: plan})
	if err != nil {
		log.Printf("android: noting the clean-up: %v", err)
	}
	apps, sets := map[string]bool{}, map[string]bool{}
	for _, b := range chosen {
		if b.Package != "" {
			apps[b.Package] = true
		} else {
			sets[b.Set] = true
		}
	}
	rec.Apps, rec.Folders = len(apps), len(sets)
	return rec
}

func (s *Service) runAndroidCleanup(repoID, repo string, mode restic.Mode, chosen []phoneBackup) (err error) {
	defer s.recoverOperation("clean-up", &err, nil)
	ctx := s.StopContext()
	before, measured := localRepoBytes(repo)
	ids := make([]string, len(chosen))
	for i, b := range chosen {
		ids[i] = b.ID
	}
	if err := s.retryAfterUnlock(ctx, repo, mode, func() error { return s.engine.Forget(ctx, repo, ids, false, mode) }); err != nil {
		return err
	}
	s.setForgot(repo, true)
	s.setAndroidCleanup(func(c *androidCleanup) { c.Step, c.Deleted = cleanupPruning, len(ids) })
	s.dropAndroidVersions(repoID, chosen)

	counted := progress.WithCountSink(ctx, func(c progress.CountProgress) {
		if c.Total > 0 {
			s.setAndroidCleanup(func(j *androidCleanup) { j.Percent = float64(c.Done) / float64(c.Total) * 100 })
		}
	})
	if err := s.retryAfterUnlock(counted, repo, mode, func() error { return s.engine.Prune(counted, repo, mode) }); err != nil {
		return fmt.Errorf("the backups are deleted, but their space is not free yet: %w", err)
	}
	s.setForgot(repo, false)
	makeLocalRepoReadable(repo, "")
	if after, ok := localRepoBytes(repo); ok && measured {
		freed := max(0, before-after)
		s.setAndroidCleanup(func(c *androidCleanup) { c.Freed = &freed })
	}
	return nil
}

// dropAndroidVersions takes the deleted backups out of the list the app shows.
func (s *Service) dropAndroidVersions(repoID string, deleted []phoneBackup) {
	repoID = strings.TrimSpace(repoID)
	for _, b := range deleted {
		if b.Package == "" {
			continue
		}
		versions, err := s.store.AndroidAppVersions(b.Package)
		if err == nil {
			var live []string
			for _, v := range versions {
				if v.Repo == repoID && v.Part == b.Part && !sameSnapshot(v.SnapshotID, b.ID) {
					live = append(live, v.SnapshotID)
				}
			}
			err = s.store.KeepAndroidAppVersions(b.Package, b.Part, repoID, live)
		}
		if err != nil {
			log.Printf("android: dropping a deleted version of %s: %v", b.Package, err)
		}
	}
}

// localRepoBytes is the size of a repository on the phone. A remote one has no
// size that can be read in passing.
func localRepoBytes(repo string) (int64, bool) {
	if restic.IsRemoteRepo(repo) {
		return 0, false
	}
	size, err := folderBytes(hostfs.Native(repo))
	return size, err == nil
}

func folderBytes(dir string) (int64, error) {
	var size int64
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		size += info.Size()
		return nil
	})
	return size, err
}

func (s *Service) setAndroidCleanup(f func(*androidCleanup)) {
	s.android.mu.Lock()
	f(&s.android.cleanup)
	s.android.mu.Unlock()
}

func (s *Service) androidCleanupNow() androidCleanup {
	s.android.mu.Lock()
	defer s.android.mu.Unlock()
	return s.android.cleanup
}

// GET /api/android/backups
func (h *Handler) handleAndroidBackups(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	list, err := h.svc.androidBackups(r.Context(), r.URL.Query().Get("repo"))
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if list == nil {
		list = []phoneBackup{}
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"backups": list}))
}

// GET /api/android/cleanup
func (h *Handler) handleAndroidCleanup(w http.ResponseWriter, _ *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"cleanup": h.svc.androidCleanupNow()}))
}

// POST /api/android/cleanup
func (h *Handler) handleStartAndroidCleanup(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) || !h.requireSignIn(w, r, "deleting backups") {
		return
	}
	var body struct {
		Repo      string   `json:"repo"`
		Snapshots []string `json:"snapshots"`
		// Packages are removed apps whose backups all go, in place of Snapshots.
		Packages []string `json:"packages"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	choose := func(list []phoneBackup) ([]phoneBackup, error) { return chosenForCleanup(list, body.Snapshots) }
	if len(body.Packages) > 0 {
		choose = func(list []phoneBackup) ([]phoneBackup, error) { return h.svc.chosenRemovedApps(list, body.Packages) }
	}
	n, err := h.svc.startAndroidCleanup(r.Context(), body.Repo, "", choose)
	if refused, ok := errors.AsType[*cleanupRefusal](err); ok {
		writeJSON(w, http.StatusOK, codedFailEnvelope(err, refused.code))
		return
	}
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"deleting": n}))
}
