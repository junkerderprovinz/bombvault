package api

import (
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// within reports whether p is the folder dir or lies below it, and the path
// from dir down to p. The folders above p are compared with dir on disk, so a
// spelling the strings would miss, another case on Windows or a link, still
// counts. Levels of p that do not exist yet are passed over.
func within(p, dir string) (rel string, ok bool) {
	want, err := os.Stat(hostfs.Native(dir))
	if err != nil {
		return "", false
	}
	cur := filepath.Clean(hostfs.Native(p))
	for {
		if fi, err := os.Stat(cur); err == nil && os.SameFile(fi, want) {
			return filepath.ToSlash(rel), true
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", false
		}
		rel = filepath.Join(filepath.Base(cur), rel)
		cur = parent
	}
}

// refuseSetInsideRepo refuses a set folder that is a local repository or
// lies inside one: every backup would hold the backups before it.
func refuseSetInsideRepo(src, repo string) error {
	if restic.IsRemoteRepo(repo) {
		return nil
	}
	if _, inside := within(src, repo); inside {
		return errSetInsideRepo
	}
	return nil
}

// repoInsideFolders is where a local repository lies inside one of the
// folders a backup reads, spelled from that folder down as restic sees it.
// Only a repository that is there counts: within passes over the levels that
// are missing, so the path of one whose drive letter now points elsewhere
// would land on the folder above it.
func repoInsideFolders(repo string, folders []string) (string, bool) {
	if restic.IsRemoteRepo(repo) {
		return "", false
	}
	if _, err := os.Stat(filepath.Join(hostfs.Native(repo), "config")); err != nil {
		return "", false
	}
	for _, f := range folders {
		if rel, inside := within(repo, f); inside {
			return path.Join(f, rel), true
		}
	}
	return "", false
}

// reposInsideFolders is where repo and every other repository BombVault knows
// lie inside one of the folders a backup reads, each spelled as restic sees
// it. A backup of one set would otherwise hold the backups of another.
func (s *Service) reposInsideFolders(settings store.Settings, repo string, folders []string) ([]string, error) {
	live, err := s.liveRepos(settings)
	if err != nil {
		return nil, err
	}
	locs := []string{repo}
	for _, r := range live {
		locs = append(locs, r.loc)
	}
	var inside []string
	for _, loc := range locs {
		if p, ok := repoInsideFolders(loc, folders); ok && !slices.Contains(inside, p) {
			inside = append(inside, p)
		}
	}
	return inside, nil
}
