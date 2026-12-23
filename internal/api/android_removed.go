package api

import (
	"cmp"
	"context"
	"errors"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
)

// removedApp is an app that is gone from the phone while its backups are still
// there. IDs are the backups a clean-up deletes.
type removedApp struct {
	Package     string   `json:"package"`
	Label       string   `json:"label"`
	VersionName string   `json:"versionName"`
	IDs         []string `json:"ids"`
	Bytes       int64    `json:"bytes"`
}

// removedApps finds the apps this phone once backed up and has no more. An app
// known only from an old phone may still be on its way here and is not one.
func (s *Service) removedApps() (map[string]removedApp, error) {
	apps, err := androidapps.Load(s.cfg.DataDir)
	if err != nil {
		return nil, err
	}
	if len(apps) == 0 {
		return nil, errors.New("the list of installed apps is not there yet")
	}
	there := map[string]bool{}
	for _, a := range apps {
		there[a.Package] = true
	}
	versions, err := s.store.AndroidAppVersions("")
	if err != nil {
		return nil, err
	}
	removed := map[string]removedApp{}
	for _, v := range versions {
		if there[v.Package] || androidapps.OfPhone(v.Package) || v.Imported {
			continue
		}
		a := removed[v.Package]
		a.Package = v.Package
		a.Label, a.VersionName = cmp.Or(a.Label, v.Label), cmp.Or(a.VersionName, v.VersionName)
		removed[v.Package] = a
	}
	return removed, nil
}

// removedBackups picks the backups of removed apps made before a time, without
// the protected ones.
func removedBackups(list []phoneBackup, removed map[string]removedApp, before int64) []phoneBackup {
	return slices.DeleteFunc(slices.Clone(list), func(b phoneBackup) bool {
		_, gone := removed[b.Package]
		return !gone || b.Protected || b.At >= before
	})
}

// chosenRemovedApps picks every backup of packages that is not protected, and
// refuses when one of them is no removed app.
func (s *Service) chosenRemovedApps(list []phoneBackup, packages []string) ([]phoneBackup, error) {
	removed, err := s.removedApps()
	if err != nil {
		return nil, err
	}
	chosen := map[string]removedApp{}
	for _, pkg := range packages {
		a, ok := removed[pkg]
		if !ok {
			return nil, &cleanupRefusal{codeCleanupUnknown, "a chosen app is on the phone or has no backup, look at the list again"}
		}
		chosen[pkg] = a
	}
	out := removedBackups(list, chosen, math.MaxInt64)
	if len(out) == 0 {
		return nil, &cleanupRefusal{codeCleanupProtected, "a protected backup stays"}
	}
	return out, nil
}

// startAndroidCleanupPlan deletes the backups of removed apps that are as old as
// a template asks for.
func (s *Service) startAndroidCleanupPlan(t androidapps.Template, plan string) error {
	before := int64(math.MaxInt64)
	if t.OlderThanDays > 0 {
		before = time.Now().AddDate(0, 0, -t.OlderThanDays).Unix()
	}
	_, err := s.startAndroidCleanup(s.StopContext(), t.Repo, plan, func(list []phoneBackup) ([]phoneBackup, error) {
		removed, err := s.removedApps()
		return removedBackups(list, removed, before), err
	})
	return err
}

// listRemovedApps lists the removed apps with backups in the place repoID names,
// by name.
func (s *Service) listRemovedApps(ctx context.Context, repoID string) ([]removedApp, error) {
	removed, err := s.removedApps()
	if err != nil {
		return nil, err
	}
	list, err := s.androidBackups(ctx, repoID)
	if err != nil {
		return nil, err
	}
	for _, b := range removedBackups(list, removed, math.MaxInt64) {
		a := removed[b.Package]
		a.IDs = append(a.IDs, b.ID)
		a.Bytes += b.Added
		removed[b.Package] = a
	}
	out := []removedApp{}
	for _, a := range removed {
		if len(a.IDs) > 0 {
			a.Label = cmp.Or(a.Label, a.Package)
			out = append(out, a)
		}
	}
	slices.SortFunc(out, func(a, b removedApp) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Label), strings.ToLower(b.Label)), strings.Compare(a.Package, b.Package))
	})
	return out, nil
}

// GET /api/android/removed
func (h *Handler) handleAndroidRemoved(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	apps, err := h.svc.listRemovedApps(r.Context(), r.URL.Query().Get("repo"))
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"apps": apps}))
}
