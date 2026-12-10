package api

import (
	"cmp"
	"net/http"
	"slices"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// allSections are the sections a server backs up, in the order the status
// lists them.
var allSections = []string{"containers", "vms", "flash", "config", "files", zfsDomain}

// desktopSections are the sections an instance installed on a computer backs
// up: the folders of the people who use it and its whole disks.
var desktopSections = []string{"files", store.DisksDomain}

// Sections are the sections this instance backs up.
func (s *Service) Sections() []string {
	if s.platformFn().Kind() == platform.KindDesktop {
		return desktopSections
	}
	return allSections
}

func (s *Service) offers(domain string) bool {
	return slices.Contains(s.Sections(), domain)
}

// fitSections switches the sections this instance backs up on and every
// other one off. A desktop has no switch for its one section, so a save from
// a page built for a server cannot turn it into one.
func (s *Service) fitSections(cur *store.Settings) {
	if s.platformFn().Kind() != platform.KindDesktop {
		return
	}
	cur.ContainersEnabled = s.offers("containers")
	cur.VMsEnabled = s.offers("vms")
	cur.FlashEnabled = s.offers("flash")
	cur.ConfigEnabled = s.offers("config")
	cur.FilesEnabled = s.offers("files")
	cur.ZFSEnabled = s.offers(zfsDomain)
}

// FitSections brings the stored settings in line with the sections this
// instance backs up. On a desktop it also moves the sections off the folders a
// server would give them, which would lie below the root of the computer.
func (s *Service) FitSections() error {
	if s.platformFn().Kind() != platform.KindDesktop {
		return nil
	}
	_, err := s.store.MutateSettings(func(cur *store.Settings) error {
		s.fitSections(cur)
		s.fitSectionPaths(cur)
		return nil
	})
	return err
}

// fitSectionPaths gives the sections a desktop backs up its own folder in
// place of a server's, and drops the server folder of every other section,
// which would otherwise show up as a storage location. A restore that would go
// to the server's folder goes to the desktop's.
func (s *Service) fitSectionPaths(cur *store.Settings) {
	for domain, p := range map[string]*string{
		"containers": &cur.ContainersPath,
		"vms":        &cur.VMsPath,
		"flash":      &cur.FlashPath,
		"config":     &cur.ConfigPath,
		"files":      &cur.FilesPath,
		zfsDomain:    &cur.ZFSPath,
	} {
		if *p == store.DefaultSectionPath(domain) {
			*p = ""
		}
	}
	cur.FillSectionPaths(s.sectionRoot())
	if s.cfg.RestoreRoot != "" && cur.RestoreFolder == store.ServerRestoreFolder {
		cur.RestoreFolder = s.cfg.RestoreRoot
	}
}

// sectionRoot is the folder the sections keep their own repositories in
// unless somebody picked another place.
func (s *Service) sectionRoot() string {
	return cmp.Or(s.cfg.SectionRoot, store.ServerSectionRoot)
}

// serverOnlyRoutes are the path prefixes of what only a server does: its
// containers with their stacks and database dumps, its VMs and the SSH to
// their host, the flash drive, ZFS, the self-backup, receiving and pulling
// other servers' backups, and the host's own snapshots.
var serverOnlyRoutes = []string{
	"/api/containers", "/api/stacks", "/api/vms", "/api/vm", "/api/flash",
	"/api/zfs", "/api/config", "/api/receiver", "/api/pull", "/api/host-snapshots",
}

// codeSectionNotOffered is the code of the answer to a route of a section
// this instance does not back up.
const codeSectionNotOffered = "section-not-offered"

// offeredOnly answers the routes of mux of every section a desktop does not
// back up as not found, before next would hand them to a handler that looks
// for Docker, libvirt or the host's SSH. next keeps mux itself, which the
// sign-in gate reads the routes of a paired phone from.
func (h *Handler) offeredOnly(mux *http.ServeMux, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.svc != nil && h.svc.platformFn().Kind() == platform.KindDesktop && !h.svc.routeOffered(mux, r) {
			writeJSON(w, http.StatusNotFound, map[string]any{
				"ok": false, "code": codeSectionNotOffered,
				"error": "this computer only backs up its folders and disks",
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// routeOffered reports whether r belongs to a section this instance backs
// up, or to none.
func (s *Service) routeOffered(mux *http.ServeMux, r *http.Request) bool {
	for _, prefix := range serverOnlyRoutes {
		if r.URL.Path == prefix || strings.HasPrefix(r.URL.Path, prefix+"/") {
			return false
		}
	}
	_, pattern := mux.Handler(r)
	domain, ok := ownDomain(pattern, r.URL.Path)
	return !ok || s.offers(domain)
}

// ownDomain is the {domain} of a route that names one of this instance's
// sections. The fleet's routes name a member's section instead.
func ownDomain(pattern, urlPath string) (string, bool) {
	_, route, _ := strings.Cut(pattern, " ")
	if strings.HasPrefix(route, "/api/fleet/") {
		return "", false
	}
	at := slices.Index(strings.Split(route, "/"), "{domain}")
	if at < 0 {
		return "", false
	}
	return strings.Split(urlPath, "/")[at], true
}
