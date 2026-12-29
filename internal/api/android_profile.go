package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"

	"github.com/junkerderprovinz/bombvault/internal/restic"
)

const (
	// phoneProfileTag marks the snapshot that holds what a new phone needs
	// besides the backups themselves.
	phoneProfileTag  = "phone:profile"
	phoneProfileFile = "phone.json"
	// maxPhoneSettings bounds what the app hands over, which is a few dozen
	// choices.
	maxPhoneSettings = 64 << 10
)

// phoneProfile is the phone as its backups describe it: its name, the names of
// its apps and the choices the app keeps, which the engine does not read.
type phoneProfile struct {
	Device   string            `json:"device"`
	Labels   map[string]string `json:"labels"`
	Settings map[string]string `json:"settings"`
}

// phoneChoices is the part of the profile the app hands over.
type phoneChoices struct {
	Device   string            `json:"device"`
	Settings map[string]string `json:"settings"`
}

func (s *Service) phoneChoicesPath() string {
	return filepath.Join(s.cfg.DataDir, "android", "choices.json")
}

func (s *Service) savePhoneChoices(c phoneChoices) error {
	body, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if len(body) > maxPhoneSettings {
		return errors.New("the settings are too large to go with a backup")
	}
	path := s.phoneChoicesPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, body, 0o600)
}

func (s *Service) currentPhoneProfile() (phoneProfile, error) {
	var c phoneChoices
	raw, err := os.ReadFile(s.phoneChoicesPath())
	if err == nil {
		err = json.Unmarshal(raw, &c)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return phoneProfile{}, err
	}
	apps, err := s.androidApps()
	if err != nil {
		return phoneProfile{}, err
	}
	p := phoneProfile{Device: c.Device, Settings: c.Settings, Labels: map[string]string{}}
	for _, a := range apps {
		if !a.System {
			p.Labels[a.Package] = cmp.Or(a.Label, a.Package)
		}
	}
	return p, nil
}

// keepPhoneProfile puts the profile beside the backups in r when it changed
// since the last time. A failure costs a later move its names and settings but
// no backup, so it is logged. The caller holds the folders' lock.
func (s *Service) keepPhoneProfile(ctx context.Context, r *resticAppRepo) {
	p, err := s.currentPhoneProfile()
	if err != nil {
		log.Printf("android: reading the phone's profile: %v", err)
		return
	}
	body, err := json.Marshal(p)
	if err != nil {
		log.Printf("android: writing the phone's profile: %v", err)
		return
	}
	s.android.mu.Lock()
	same := bytes.Equal(s.android.profiles[r.repo], body)
	s.android.mu.Unlock()
	if same {
		return
	}
	if err := s.writePhoneProfile(ctx, r, body); err != nil {
		log.Printf("android: backing up the phone's profile: %v", scrubError(err))
		return
	}
	s.android.mu.Lock()
	if s.android.profiles == nil {
		s.android.profiles = map[string][]byte{}
	}
	s.android.profiles[r.repo] = body
	s.android.mu.Unlock()
}

func (s *Service) writePhoneProfile(ctx context.Context, r *resticAppRepo, body []byte) error {
	dir := filepath.Join(s.cfg.DataDir, "android", "scratch", "profile")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // scratch space
	file := filepath.Join(dir, phoneProfileFile)
	if err := os.WriteFile(file, body, 0o600); err != nil {
		return err
	}
	if _, err := r.Backup(ctx, []string{file}, []string{phoneProfileTag}, nil); err != nil {
		return err
	}
	if s.primaryAppendOnly("files", r.repo) != appendOnlyNone {
		return nil
	}
	return s.forgetWithLockHeal(ctx, r.repo, restic.RetentionPolicy{KeepLast: 1}, r.mode, []string{phoneProfileTag}, false)
}

// keepPhoneProfileWithSets is keepPhoneProfile for the places the given folder
// sets are backed up to.
func (s *Service) keepPhoneProfileWithSets(ctx context.Context, ids []string) {
	if !s.onAndroid() {
		return
	}
	var places []string
	for _, id := range ids {
		if set, err := s.store.GetFileSet(id); err == nil && !slices.Contains(places, set.Repo) {
			places = append(places, set.Repo)
		}
	}
	defer s.lockDomain("files")()
	for _, repoID := range places {
		repo, mode, err := s.androidRepoAndMode(repoID)
		if err != nil || localRepoMissing(repo) {
			continue
		}
		s.keepPhoneProfile(ctx, &resticAppRepo{engine: s.engine, repo: repo, mode: mode})
	}
}

// readPhoneProfile reads the profile out of one snapshot.
func (s *Service) readPhoneProfile(ctx context.Context, repo, snapshot string, mode restic.Mode) (phoneProfile, error) {
	if err := os.MkdirAll(s.androidScratch(), 0o700); err != nil {
		return phoneProfile{}, err
	}
	dir, err := os.MkdirTemp(s.androidScratch(), "profile-")
	if err != nil {
		return phoneProfile{}, err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // scratch space
	if err := s.engine.RestoreAll(ctx, repo, snapshot, dir, mode); err != nil {
		return phoneProfile{}, err
	}
	var p phoneProfile
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.Name() != phoneProfileFile {
			return err
		}
		raw, err := os.ReadFile(path) //nolint:gosec // G304: a file this restore wrote into its own folder
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, &p)
	})
	return p, err
}

// PUT /api/android/choices
func (h *Handler) handleAndroidChoices(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	var body phoneChoices
	if !decodeBody(w, r, &body) {
		return
	}
	if err := h.svc.savePhoneChoices(body); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}
