package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/locstate"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// locationCheckPoll is how often the schedule looks for a location that is
// due, which is also how soon an added or edited location is checked.
const locationCheckPoll = time.Minute

func (s *Service) locationChecks() *locstate.Checker {
	s.locChecksOnce.Do(func() {
		open := func(ctx context.Context, loc locstate.Location) error {
			_, _, err := s.probeOffsiteRepo(ctx, loc.Where, loc.Mode)
			return err
		}
		s.locChecks = locstate.NewChecker(map[locstate.Kind]locstate.Probe{
			locstate.KindLocal:  locstate.Local{Room: s.localRoom, Unmounted: s.inHostMemory},
			locstate.KindRepo:   locstate.Repo{Open: open, Room: s.sftpRoom},
			locstate.KindRclone: locstate.Rclone{Room: s.rcloneRoom, Open: open},
		}, locstate.Options{Scrub: scrubError})
	})
	return s.locChecks
}

func (s *Service) localRoom(_ context.Context, loc locstate.Location) (locstate.Room, error) {
	res, err := s.diskStatFn()(loc.Where)
	if err != nil {
		return locstate.Room{}, err
	}
	return locstate.Room{Free: clampToInt64(res.Free), Total: clampToInt64(res.Total)}, nil
}

func (s *Service) sftpRoom(ctx context.Context, loc locstate.Location) (locstate.Room, error) {
	if remoteVolumeSource(loc.Where) != "sftp" {
		return locstate.Room{}, locstate.ErrNoRoom
	}
	return roomOfAbout(s.sftpAboutFn()(ctx, loc.Where))
}

func (s *Service) rcloneRoom(ctx context.Context, loc locstate.Location) (locstate.Room, error) {
	remote, err := rcloneRemoteOf(loc.Where)
	if err != nil {
		return locstate.Room{}, locstate.ErrNoRoom
	}
	return roomOfAbout(s.rcloneAboutFn()(ctx, remote))
}

func roomOfAbout(about aboutResult, err error) (locstate.Room, error) {
	if errors.Is(err, errAboutUnsupported) {
		return locstate.Room{}, locstate.ErrNoRoom
	}
	if err != nil {
		return locstate.Room{}, err
	}
	r := locstate.Room{Free: about.Free}
	if about.Total != nil {
		r.Total = *about.Total
	}
	return r, nil
}

// CheckLocation checks the storage location id now, switched off or not.
func (s *Service) CheckLocation(ctx context.Context, id string) (locstate.Result, error) {
	loc, err := s.StorageLocation(id)
	if err != nil {
		return locstate.Result{}, err
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return locstate.Result{}, err
	}
	return s.locationChecks().Check(ctx, s.probedLocation(settings, loc)), nil
}

// StartLocationChecks checks the storage locations on their schedule until
// ctx ends.
func (s *Service) StartLocationChecks(ctx context.Context) {
	go s.locationChecks().Run(ctx, locationCheckPoll, s.probedLocations)
}

func (s *Service) sweepLocations(ctx context.Context) {
	locs, err := s.probedLocations()
	if err != nil {
		log.Printf("api: list the storage locations to check: %v", err)
		return
	}
	s.locationChecks().Sweep(ctx, locs)
}

func (s *Service) probedLocations() ([]locstate.Location, error) {
	all, err := s.StorageLocations()
	if err != nil {
		return nil, err
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, err
	}
	out := make([]locstate.Location, 0, len(all))
	for _, loc := range all {
		out = append(out, s.probedLocation(settings, loc))
	}
	return out, nil
}

// probedLocation is loc as its probe reaches it. A location whose place
// cannot be worked out gets no kind, and its check says unknown.
func (s *Service) probedLocation(settings store.Settings, loc storageLocation) locstate.Location {
	out := locstate.Location{ID: loc.ID, Scheduled: loc.Enabled}
	for _, sec := range loc.Sections {
		if !slices.Contains(out.Domains, sec.Domain) {
			out.Domains = append(out.Domains, sec.Domain)
		}
		if _, busy := s.domainBusy(sec.Domain); busy {
			out.Busy = true
		}
	}
	repo, mode, err := s.locationPlace(settings, loc)
	if err != nil {
		return out
	}
	out.Where, out.Mode = repo, mode
	switch {
	case !restic.IsRemoteRepo(repo):
		out.Kind = locstate.KindLocal
	case isRcloneLocation(repo):
		out.Kind = locstate.KindRclone
	default:
		out.Kind = locstate.KindRepo
	}
	out.Version = placeVersion(out)
	return out
}

// locationPlace is the repository a location is reached at and the sign-in
// its runs use there: the destination's or target's own row, a named
// repository with its row, and a domain folder through its first section.
func (s *Service) locationPlace(settings store.Settings, loc storageLocation) (string, restic.Mode, error) {
	_, id, _ := strings.Cut(loc.ID, ":")
	var row store.OffsiteTarget
	var found bool
	var err error
	switch loc.Object {
	case locationDestination:
		row, found, err = s.store.GetDestination(id)
	case locationTarget:
		row, found, err = s.store.GetOffsiteTarget(id)
	case locationRepo:
		row, err = s.store.GetNamedRepo(id)
		found = err == nil
	case locationPath:
		if len(loc.Sections) == 0 {
			return "", restic.Mode{}, errNoSuchLocation
		}
		domain := loc.Sections[0].Domain
		repo, err := s.resolveRepo(domainPathRaw(domain, settings))
		if err != nil {
			return "", restic.Mode{}, err
		}
		return repo, s.primaryModeFor(settings, domain, repo), nil
	}
	if err != nil {
		return "", restic.Mode{}, err
	}
	if !found {
		return "", restic.Mode{}, errNoSuchLocation
	}
	repo, err := s.resolveRepo(row.Repo)
	if err != nil {
		return "", restic.Mode{}, err
	}
	if loc.Object == locationRepo {
		domain := ""
		if len(loc.Sections) > 0 {
			domain = loc.Sections[0].Domain
		}
		return repo, s.primaryModeFor(settings, domain, repo), nil
	}
	return repo, s.offsiteModeForTarget(settings, row), nil
}

// placeVersion changes when the address or the sign-in of a location does.
func placeVersion(loc locstate.Location) string {
	h := sha256.New()
	for _, part := range append([]string{string(loc.Kind), loc.Where, strconv.FormatBool(loc.Mode.Encrypted), loc.Mode.StorageClass}, loc.Mode.Env...) {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// handleCheckStorageLocation checks one storage location now and answers
// with its state. POST /api/storage/locations/{id}/check
func (h *Handler) handleCheckStorageLocation(w http.ResponseWriter, r *http.Request) {
	state, err := h.svc.CheckLocation(r.Context(), r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"state": state}))
}
