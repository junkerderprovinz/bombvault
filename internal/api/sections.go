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

// androidSections are the sections a phone backs up: the folders of its
// shared storage. Its apps have routes of their own.
var androidSections = []string{"files"}

// Sections are the sections this instance backs up.
func (s *Service) Sections() []string {
	switch s.platformFn().Kind() {
	case platform.KindDesktop:
		return desktopSections
	case platform.KindAndroid:
		return androidSections
	}
	return allSections
}

// singleHost is whether this instance backs up the one device it runs on,
// a computer or a phone, and not a server's sections.
func (s *Service) singleHost() bool {
	k := s.platformFn().Kind()
	return k == platform.KindDesktop || k == platform.KindAndroid
}

func (s *Service) offers(domain string) bool {
	return slices.Contains(s.Sections(), domain)
}

// fitSections switches the sections this instance backs up on and every
// other one off. A desktop or phone has no switch for its one section, so a
// save from a page built for a server cannot turn it into one.
func (s *Service) fitSections(cur *store.Settings) {
	if !s.singleHost() {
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
	if !s.singleHost() {
		return nil
	}
	_, err := s.store.MutateSettings(func(cur *store.Settings) error {
		s.fitSections(cur)
		s.fitSectionPaths(cur)
		if s.onAndroid() && !cur.ChecksDecided {
			// A phone checks its backups when somebody asks it to.
			cur.DrillsEnabled, cur.ChecksDecided = false, true
		}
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
		if h.svc != nil && h.svc.singleHost() && !h.svc.routeOffered(mux, r) {
			writeJSON(w, http.StatusNotFound, map[string]any{
				"ok": false, "code": codeSectionNotOffered,
				"error": h.svc.onlyBacksUp(),
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// onlyBacksUp is the refusal of a section the device does not back up.
func (s *Service) onlyBacksUp() string {
	if s.platformFn().Kind() == platform.KindAndroid {
		return "this phone only backs up its folders and apps"
	}
	return "this computer only backs up its folders and disks"
}

// routeOffered reports whether r belongs to a section this instance backs
// up, or to none.
func (s *Service) routeOffered(mux *http.ServeMux, r *http.Request) bool {
	for _, prefix := range serverOnlyRoutes {
		if r.URL.Path == prefix || strings.HasPrefix(r.URL.Path, prefix+"/") {
			return false
		}
	}
	if s.platformFn().Kind() == platform.KindAndroid && (r.URL.Path == "/api/disks" || strings.HasPrefix(r.URL.Path, "/api/disks/")) {
		return false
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
