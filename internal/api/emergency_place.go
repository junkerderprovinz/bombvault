package api

import (
	"context"
	"path"
	"slices"
	"strings"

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

// lookBelow finds the repositories at the one place the person named: the
// place itself, or the sections in the folders below it. What is not there is
// left out, and with nothing there the place itself says why.
func (s *Service) lookBelow(ctx context.Context, sess *emergencySession) error {
	at := emergencyPlace{kitLocation: typedLocation(sess.place)}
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
		loc := typedLocation(folderBelow(sess.place, f.folder))
		loc.Domain = f.domain
		if sess.byHand[sess.place] {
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
		name := path.Base(strings.ReplaceAll(sess.place, ":", "/"))
		i := slices.IndexFunc(sectionFolders, func(f struct{ folder, domain string }) bool { return f.folder == name })
		if i < 0 {
			return []emergencyPlace{at}
		}
		domains = []string{sectionFolders[i].domain}
	}
	out := make([]emergencyPlace, len(domains))
	for i, domain := range domains {
		out[i] = at
		out[i].Domain = domain
	}
	return out
}
