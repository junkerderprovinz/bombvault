package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"slices"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// androidCheck is the running check of a place, or the last one since the
// engine started. Error is empty when everything it read was whole.
type androidCheck struct {
	Running   bool   `json:"running"`
	Repo      string `json:"repo"`
	Automatic bool   `json:"automatic"`
	Damaged   bool   `json:"damaged"`
	Error     string `json:"error"`
	ErrorCode string `json:"errorCode"`
	EndedAt   int64  `json:"endedAt,omitempty"`
}

// checkConditions have to hold while the phone checks its backups by itself.
var checkConditions = androidapps.Conditions{Charging: true, UnmeteredWifi: true}

// checkWatchPoll is how often a check looks whether the conditions still hold.
var checkWatchPoll = 15 * time.Second

// errCheckGaveWay is a check the phone started by itself and stopped again.
var errCheckGaveWay = errors.New("the check gave way")

func (s *Service) setAndroidCheck(c androidCheck) {
	s.android.mu.Lock()
	s.android.check = c
	s.android.mu.Unlock()
}

func (s *Service) androidCheckNow() androidCheck {
	s.android.mu.Lock()
	defer s.android.mu.Unlock()
	return s.android.check
}

// startAndroidCheck checks the index of the place repoID names and reads part
// of its backups in the background.
func (s *Service) startAndroidCheck(repoID string) error {
	repo, mode, err := s.androidRepoAndMode(repoID)
	if err != nil {
		return err
	}
	if localRepoMissing(repo) {
		return errors.New("there is no backup to check yet")
	}
	unlock, free := s.tryLockDomainFor("files", "check")
	if !free {
		return s.busyErr("files", errDomainBusy)
	}
	s.setAndroidCheck(androidCheck{Running: true, Repo: repoID})
	go func() {
		defer unlock()
		s.checkAndroidPlace(s.StopContext(), androidCheck{Repo: repoID}, repo, mode)
	}()
	return nil
}

// checkAndroidPlace reads part of the backups in repo while the caller holds
// the domain. Only a result is remembered: a place that could not be read
// through leaves the check still to do.
func (s *Service) checkAndroidPlace(ctx context.Context, c androidCheck, repo string, mode restic.Mode) {
	c.Running = true
	s.setAndroidCheck(c)
	percent, err := s.store.AndroidCheckPercent()
	if err == nil {
		err = s.readAndroidBackups(ctx, repo, percent, mode)
	}
	c.Running, c.EndedAt = false, time.Now().Unix()
	c.Damaged, c.Error, c.ErrorCode = isDamage(repo, err), scrubError(err), androidCode(err)
	switch {
	case err == nil || c.Damaged:
		if err := s.store.SaveAndroidCheck(store.AndroidCheck{Repo: c.Repo, At: c.EndedAt, Damaged: c.Damaged, Automatic: c.Automatic}); err != nil {
			log.Printf("android: noting the check: %v", err)
		}
	case c.Automatic:
		log.Printf("android: the check of the backups did not get through: %v", err)
		c = androidCheck{}
	}
	s.setAndroidCheck(c)
}

// isDamage is whether err means that a check found damage in repo. A card
// pulled out during the check looks like one full of missing files.
func isDamage(repo string, err error) bool {
	damaged := errors.Is(err, restic.ErrRepoDamaged) || errors.Is(err, restic.ErrSnapshotDamaged) && !isUnreachable(err)
	return damaged && !localRepoMissing(repo)
}

// checkAfterBackup checks each of the places a backup wrote to that had no
// check for a month.
func (s *Service) checkAfterBackup(places []string) {
	for _, repoID := range places {
		if s.checkIsDue(repoID, time.Now()) && s.mayCheckByItself() {
			s.checkByItself(repoID)
		}
	}
}

func (s *Service) checkIsDue(repoID string, now time.Time) bool {
	last, err := s.store.LastAndroidCheck(repoID)
	if err != nil {
		log.Printf("android: reading the last check: %v", err)
		return false
	}
	return last == nil || !time.Unix(last.At, 0).AddDate(0, 1, 0).After(now)
}

func (s *Service) mayCheckByItself() bool {
	on, err := s.store.AndroidAutoCheck()
	return err == nil && on && checkConditions.Unmet(s.androidDeviceState(), time.Now()) == ""
}

// checkByItself checks a place as a follow-up, which ends for a backup or
// anything else that needs the domain.
func (s *Service) checkByItself(repoID string) {
	repo, mode, err := s.androidRepoAndMode(repoID)
	if err != nil {
		log.Printf("android: checking the backups: %v", err)
		return
	}
	ctx, stop := context.WithCancelCause(s.StopContext())
	defer stop(nil)
	unlock, ok := s.waitFollowUpLock(ctx, "files", "check", probeLockPoll, func() { stop(errCheckGaveWay) })
	if !ok {
		return
	}
	defer unlock()
	// Another backup can have checked the place during the wait.
	if !s.checkIsDue(repoID, time.Now()) || !s.mayCheckByItself() {
		return
	}
	go func() {
		t := time.NewTicker(checkWatchPoll)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if !s.mayCheckByItself() {
					stop(errCheckGaveWay)
				}
			}
		}
	}()
	s.checkAndroidPlace(ctx, androidCheck{Repo: repoID, Automatic: true}, repo, mode)
}

// placesOf are the places a run of backups writes to.
func (s *Service) placesOf(run androidRun) []string {
	var places []string
	for _, it := range run.items {
		places = append(places, it.repoID)
	}
	for _, id := range run.folders {
		if set, err := s.store.GetFileSet(id); err == nil {
			places = append(places, set.Repo)
		}
	}
	slices.Sort(places)
	return slices.Compact(places)
}

func (s *Service) readAndroidBackups(ctx context.Context, repo string, percent int, mode restic.Mode) (err error) {
	defer s.recoverOperation("check", &err, nil)
	return s.retryAfterUnlock(ctx, repo, mode, func() error { return s.checkNextPart(ctx, repo, percent, mode) })
}

// androidCheckView is the last check of a place that came to a result.
type androidCheckView struct {
	At        int64 `json:"at"`
	Damaged   bool  `json:"damaged"`
	Automatic bool  `json:"automatic"`
}

// GET /api/android/check
func (h *Handler) handleAndroidCheck(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	last, err := h.svc.store.LastAndroidCheck(r.URL.Query().Get("repo"))
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	auto, err := h.svc.store.AndroidAutoCheck()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	percent, err := h.svc.store.AndroidCheckPercent()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	out := map[string]any{"check": h.svc.androidCheckNow(), "auto": auto, "percent": percent}
	if last != nil {
		out["last"] = androidCheckView{last.At, last.Damaged, last.Automatic}
	}
	writeJSON(w, http.StatusOK, okEnvelope(out))
}

// PUT /api/android/check changes what the body names and leaves the rest.
func (h *Handler) handleSetAndroidCheck(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	var body struct {
		Auto    *bool `json:"auto"`
		Percent *int  `json:"percent"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if body.Percent != nil {
		if *body.Percent < 1 || *body.Percent > 100 {
			writeJSON(w, http.StatusBadRequest, failEnvelope(errors.New("a check reads between 1 and 100 percent of the backups")))
			return
		}
		if err := h.svc.store.SetAndroidCheckPercent(*body.Percent); err != nil {
			writeJSON(w, http.StatusOK, failEnvelope(err))
			return
		}
	}
	if body.Auto != nil {
		if err := h.svc.store.SetAndroidAutoCheck(*body.Auto); err != nil {
			writeJSON(w, http.StatusOK, failEnvelope(err))
			return
		}
	}
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}

// POST /api/android/check
func (h *Handler) handleStartAndroidCheck(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	var body struct {
		Repo string `json:"repo"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if err := h.svc.startAndroidCheck(body.Repo); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}
