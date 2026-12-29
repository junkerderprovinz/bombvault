package api

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// placeRoom is how full a storage place is. The fields are null where the place
// cannot say.
type placeRoom struct {
	Used  *int64 `json:"used"`
	Free  *int64 `json:"free"`
	Total *int64 `json:"total"`
}

func roomOf(used, free, total int64) placeRoom {
	return placeRoom{Used: &used, Free: &free, Total: &total}
}

// androidRepoPlace is the repository a phone backs up to: the storage location
// repoID names, or the one its folders use.
func (s *Service) androidRepoPlace(settings store.Settings, repoID string) (string, error) {
	return s.itemRepoPath(repoID, func() (string, error) { return s.repoFor(settings, "files", "local") })
}

// androidRoom reads how full the place repoID names is.
func (s *Service) androidRoom(ctx context.Context, repoID string) (placeRoom, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return placeRoom{}, err
	}
	repo, err := s.androidRepoPlace(settings, repoID)
	if err != nil {
		return placeRoom{}, err
	}
	if !restic.IsRemoteRepo(repo) {
		if err := s.checkPhoneFolder(repo); err != nil {
			return placeRoom{}, err
		}
		res, err := s.diskStatFn()(nearestFolder(hostfs.Native(repo)))
		if err != nil {
			return placeRoom{}, nil //nolint:nilerr // a place that cannot say is an answer
		}
		return roomOf(clampToInt64(res.Used), clampToInt64(res.Free), clampToInt64(res.Total)), nil
	}
	if _, ok := parseReceiverAddress(repo); ok {
		return placeRoom{}, s.receiverLoginHolds(ctx, repo)
	}
	if remoteVolumeSource(repo) == "" {
		return placeRoom{}, nil
	}
	return s.remoteRoom(ctx, repo)
}

// remoteRoom asks a remote for its room and answers from the last reading while
// that is fresh, since the overview asks on every look.
func (s *Service) remoteRoom(ctx context.Context, repo string) (placeRoom, error) {
	key, now := remoteVolumeKey(repo), s.anomalies.nowUnix()
	v, ok := s.probedVolume(key)
	if !ok || now-v.sample.At >= capacityRefreshEvery {
		_, sample, err := s.probeVolume(ctx, domainRepoRef{Loc: repo}, map[string]int64{}, now)
		switch {
		case errors.Is(err, errAboutUnsupported):
			// Such a storage answers without looking at the sign-in.
			remote, dir, _ := strings.Cut(strings.TrimPrefix(repo, "rclone:"), ":")
			if _, err := s.remotes().Folders(ctx, remote, nil, dir); isSignedOut(err) {
				return placeRoom{}, err
			}
			v = probedVolume{sample: store.VolumeSample{At: now}, unsupported: true}
		case err != nil:
			return placeRoom{}, err
		default:
			v = probedVolume{sample: *sample}
		}
		s.keepProbedVolume(key, v)
	}
	if v.unsupported || v.sample.TotalBytes == nil {
		return placeRoom{}, nil
	}
	total := *v.sample.TotalBytes
	return roomOf(max(0, total-v.sample.FreeBytes), v.sample.FreeBytes, total), nil
}

// checkPhoneFolder refuses a place on the phone whose folder is gone or takes no
// files. One without a backup may still be missing, its first backup makes it.
func (s *Service) checkPhoneFolder(repo string) error {
	folder := hostfs.Native(repo)
	if _, err := os.Stat(folder); errors.Is(err, fs.ErrNotExist) && !s.repoEstablished(repo) { //nolint:gosec // G703: folder is a place this phone was set up to back up to
		return nil
	}
	// The permission bits of shared storage do not say what Android lets the app write.
	probe, err := os.CreateTemp(folder, ".bombvault-write-test-*")
	if err != nil {
		return fmt.Errorf("the folder of this place cannot be written: %w", err)
	}
	_ = probe.Close()
	return os.Remove(probe.Name()) //nolint:gosec // G703: the probe made above
}

// nearestFolder is path, or the closest folder above it that exists. A place
// has no folder of its own before its first backup.
func nearestFolder(path string) string {
	for {
		if _, err := os.Stat(path); err == nil { //nolint:gosec // G703: path is a place this phone was set up to back up to
			return path
		}
		up := filepath.Dir(path)
		if up == path {
			return path
		}
		path = up
	}
}

// GET /api/android/storage
func (h *Handler) handleAndroidStorage(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	room, err := h.svc.androidRoom(r.Context(), r.URL.Query().Get("repo"))
	if isSignedOut(err) {
		writeJSON(w, http.StatusOK, codedFailEnvelope(err, codeSignedOut))
		return
	}
	if errors.Is(err, errCardMissing) {
		writeJSON(w, http.StatusOK, codedFailEnvelope(err, codeCardMissing))
		return
	}
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"used": room.Used, "free": room.Free, "total": room.Total}))
}

// handleAndroidStorageLogin signs a place on a receiver in again with the
// login its server handed the phone.
// POST /api/android/storage/login
func (h *Handler) handleAndroidStorageLogin(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	var req struct {
		Repo     string `json:"repo"`
		Location string `json:"location"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	err := h.svc.renewReceiverLogin(r.Context(), req.Repo, req.Location)
	switch {
	case errors.Is(err, errOtherAccount):
		writeJSON(w, http.StatusOK, codedFailEnvelope(err, codeOtherAccount))
	case err != nil:
		writeJSON(w, http.StatusOK, failEnvelope(err))
	default:
		writeJSON(w, http.StatusOK, okEnvelope(nil))
	}
}
