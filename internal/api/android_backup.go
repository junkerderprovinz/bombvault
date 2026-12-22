package api

import (
	"context"
	"net/http"
	"slices"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// protectAndroid marks or unmarks backups of apps and snapshots of folders
// that lie in one place.
func (s *Service) protectAndroid(ctx context.Context, repoID string, versions []store.AndroidAppVersion, folders []string, on bool) error {
	repo, err := s.openAndroidRepo(ctx, repoID)
	if err != nil {
		return err
	}
	if p, ok := repo.(androidapps.Protector); ok {
		unlock, free := s.tryLockDomainFor("files", "tag")
		if !free {
			return s.busyErr("files", errDomainBusy)
		}
		defer unlock()
		snapshots := slices.Clone(folders)
		for _, v := range versions {
			snapshots = append(snapshots, v.SnapshotID)
		}
		after, err := p.SetProtected(ctx, snapshots, on)
		if err != nil {
			return err
		}
		for _, v := range versions {
			if err := s.store.SetAndroidAppVersionSnapshot(v.ID, after[v.SnapshotID]); err != nil {
				return err
			}
		}
	}
	for _, v := range versions {
		if err := s.store.UpdateAndroidAppVersion(v.ID, v.Note, on); err != nil {
			return err
		}
	}
	return nil
}

// androidBackupPatch changes one backup of the phone: the note of its run and
// the protection of the versions and folder snapshots it wrote.
type androidBackupPatch struct {
	Run      string  `json:"run"`
	Versions []int64 `json:"versions"`
	Folders  []struct {
		Set      string `json:"set"`
		Snapshot string `json:"snapshot"`
	} `json:"folders"`
	Note      *string `json:"note"`
	Protected *bool   `json:"protected"`
}

func (s *Service) patchAndroidBackup(ctx context.Context, p androidBackupPatch) error {
	if p.Note != nil {
		note, err := androidNote(*p.Note)
		if err != nil {
			return err
		}
		if err := s.store.SetAndroidRunNote(p.Run, note); err != nil {
			return err
		}
	}
	if p.Protected == nil {
		return nil
	}
	versions, folders := map[string][]store.AndroidAppVersion{}, map[string][]string{}
	places := map[string]bool{}
	for _, id := range p.Versions {
		v, err := s.store.AndroidAppVersion(id)
		if err != nil {
			return err
		}
		if v.Protected != *p.Protected {
			versions[v.Repo] = append(versions[v.Repo], v)
			places[v.Repo] = true
		}
	}
	for _, f := range p.Folders {
		set, err := s.store.GetFileSet(f.Set)
		if err != nil {
			return err
		}
		folders[set.Repo] = append(folders[set.Repo], f.Snapshot)
		places[set.Repo] = true
	}
	for repoID := range places {
		if err := s.protectAndroid(ctx, repoID, versions[repoID], folders[repoID], *p.Protected); err != nil {
			return err
		}
	}
	return nil
}

// PATCH /api/android/backup
func (h *Handler) handleAndroidBackupPatch(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	var body androidBackupPatch
	if !decodeBody(w, r, &body) {
		return
	}
	if err := h.svc.patchAndroidBackup(r.Context(), body); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}
