package api

import (
	"context"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/restickey"
)

// sectionFolders are the folders below a backup place that hold the sections:
// the ones a new install starts with and the ones a storage location gets.
var sectionFolders = []struct{ folder, domain string }{
	{"container", "containers"},
	{"containers", "containers"},
	{"vms", "vms"},
	{"flash", "flash"},
	{"files", "files"},
	{"zfs", "zfs"},
	{"selfbackup", "config"},
	{"config", "config"},
}

func typedLocation(place string) kitLocation {
	if restic.IsRemoteRepo(place) {
		return kitLocation{Kind: kitOffsite, Location: place}
	}
	return kitLocation{Kind: kitLocal, Location: place, Folder: place}
}

func sectionOf(folder string) (domain string, ok bool) {
	for _, f := range sectionFolders {
		if f.folder == folder {
			return f.domain, true
		}
	}
	return "", false
}

// lookBelow finds the repositories at the one place the person named, or in
// the first folder further down with backups the key opens. With none there,
// the place itself says why.
func (s *Service) lookBelow(ctx context.Context, sess *emergencySession) error {
	if err := s.lookAt(ctx, sess, sess.place); err != nil || sess.places[0].State != placeMissing {
		return err
	}
	closest := sess.places
	for _, folder := range s.backupFolders(ctx, sess.place) {
		if err := s.lookAt(ctx, sess, folder); err != nil || slices.ContainsFunc(sess.places, isReadable) {
			return err
		}
		if closest[0].State == placeMissing {
			closest = sess.places
		}
	}
	sess.places = closest
	return nil
}

func isReadable(p emergencyPlace) bool { return p.State == placeReadable }

// lookAt finds the repositories at place: the place itself, or the sections
// in the folders right below it. What is not there is left out.
func (s *Service) lookAt(ctx context.Context, sess *emergencySession, place string) error {
	at := emergencyPlace{kitLocation: typedLocation(place)}
	sess.places = []emergencyPlace{at}
	if err := s.tryPlaces(ctx, sess, true); err != nil {
		return err
	}
	switch at = sess.places[0]; at.State {
	case placeReadable:
		sess.places = s.sectionsIn(ctx, sess, at)
		return nil
	case placeWrongKey, placeNeedsSignIn, placeUnreachable:
		return nil
	}
	var below []emergencyPlace
	for _, f := range sectionFolders {
		// A rest-server keeps the settings of a repository at its root there.
		if f.folder == "config" && at.Kind == kitOffsite {
			continue
		}
		loc := typedLocation(folderBelow(place, f.folder))
		loc.Domain = f.domain
		if sess.byHand[place] {
			sess.byHand[loc.Location] = true
		}
		below = append(below, emergencyPlace{kitLocation: loc})
	}
	sess.places = below
	if err := s.tryPlaces(ctx, sess, true); err != nil {
		return err
	}
	sess.places = slices.DeleteFunc(sess.places, func(p emergencyPlace) bool { return p.State == placeMissing })
	if len(sess.places) == 0 {
		sess.places = []emergencyPlace{at}
	}
	return nil
}

// searchDepth reaches the sections on a disk that holds a copy of a whole
// server, such as disk/tower/user/bombvault/files.
const searchDepth = 5

// backupFolders are the folders below a local place that hold sections, and
// the repositories there that are not called like one. A disk can be too big
// to walk to the end, so the search stops after placeProbe.
func (s *Service) backupFolders(ctx context.Context, place string) []string {
	if restic.IsRemoteRepo(place) {
		return nil
	}
	resolved, err := s.resolveRepo(place)
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, placeProbe)
	defer cancel()
	var folders []string
	root := hostfs.Native(resolved)
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return fs.SkipAll
		}
		rel, relErr := filepath.Rel(root, p)
		if err != nil || relErr != nil || !d.IsDir() || rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if holdsRepo(p) {
			folder := rel
			if _, ok := sectionOf(path.Base(rel)); ok {
				folder = path.Dir(rel)
			}
			if folder = folderBelow(place, folder); !slices.Contains(folders, folder) {
				folders = append(folders, folder)
			}
			return fs.SkipDir
		}
		if strings.Count(rel, "/")+1 >= searchDepth {
			return fs.SkipDir
		}
		return nil
	})
	return folders
}

func holdsRepo(dir string) bool {
	config, err := os.Stat(filepath.Join(dir, "config"))
	if err != nil || config.IsDir() {
		return false
	}
	keys, err := os.Stat(filepath.Join(dir, "keys"))
	return err == nil && keys.IsDir()
}

// sectionsIn is the repository at place once for every section it holds
// backups of, as its snapshots say, or as its folder is called while they say
// nothing.
func (s *Service) sectionsIn(ctx context.Context, sess *emergencySession, at emergencyPlace) []emergencyPlace {
	var domains []string
	if repo, mode, state := s.reachPlace(sess, at.kitLocation); state == "" {
		if sess.encrypted {
			mode.Encrypted, mode.Password = true, restickey.Derive(sess.backupKey)
		}
		lctx, cancel := context.WithTimeout(ctx, placeProbe)
		snaps, _ := s.listSnapshots(lctx, repo, mode)
		cancel()
		for _, tag := range identityTags(snaps) {
			if domain := identityDomain(tag); slices.Contains(offsiteConfigDomains, domain) && !slices.Contains(domains, domain) {
				domains = append(domains, domain)
			}
		}
	}
	if len(domains) == 0 {
		domain, ok := sectionOf(path.Base(strings.ReplaceAll(at.Location, ":", "/")))
		if !ok {
			return []emergencyPlace{at}
		}
		domains = []string{domain}
	}
	out := make([]emergencyPlace, len(domains))
	for i, domain := range domains {
		out[i] = at
		out[i].Domain = domain
	}
	return out
}
