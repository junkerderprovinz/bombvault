package api

import (
	"fmt"
	"log"

	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// RepoMode is a repository and the mode restic opens it with.
type RepoMode struct {
	Repo string
	Mode restic.Mode
}

// OwnRepos lists the repositories the runs of this instance write to, each
// once: the own and named repositories of every section it has and every
// off-site copy that is switched on. A repository shared with other servers
// comes with the part this one has in it.
func (s *Service) OwnRepos() ([]RepoMode, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, fmt.Errorf("read settings: %w", err)
	}
	var out []RepoMode
	seen := map[string]bool{}
	add := func(loc string, mode restic.Mode) {
		if seen[loc] {
			return
		}
		seen[loc] = true
		if mode.Sharing == restic.SharingNone {
			mode.Sharing = s.sharingAt(loc)
		}
		out = append(out, RepoMode{Repo: loc, Mode: mode})
	}
	for _, domain := range offsiteConfigDomains {
		if !s.offers(domain) {
			continue
		}
		repos, _, err := s.domainReposInUse(settings, domain)
		if err != nil {
			log.Printf("api: the %s repositories could not be listed: %v", domain, err) //nolint:gosec // G706: domain is a fixed literal
			continue
		}
		for _, r := range repos {
			add(r.Loc, s.primaryModeFor(settings, domain, r.Loc))
		}
	}
	targets, err := s.store.ListOffsiteTargets()
	if err != nil {
		return out, err
	}
	for _, t := range targets {
		if !t.Enabled {
			continue
		}
		if loc, err := s.resolveRepo(t.Repo); err == nil {
			add(loc, s.offsiteModeForTarget(settings, t))
		}
	}
	return out, nil
}
