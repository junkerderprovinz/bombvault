package api

import (
	"cmp"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

var errUnknownRemote = errors.New("there is no rclone remote of that name")

// remoteUser is what stops working without an rclone remote: a storage
// location, a source that is read from, an old folder that still holds backups
// or another remote.
type remoteUser struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// remoteUsers lists the users of each remote in conf. A row the storage page
// hides goes by a name of its own.
func (s *Service) remoteUsers(conf string) (map[string][]remoteUser, error) {
	out := map[string][]remoteUser{}
	add := func(u remoteUser, remotes []string) {
		for _, remote := range remotes {
			if !slices.Contains(out[remote], u) {
				out[remote] = append(out[remote], u)
			}
		}
	}

	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, err
	}
	locations, err := s.StorageLocations()
	if err != nil {
		return nil, err
	}
	for _, l := range locations {
		for _, sec := range l.Sections {
			if sec.Use == useHome && sec.RepoID == "" {
				add(remoteUser{l.ID, l.Name}, remotesInLocation(domainPathRaw(sec.Domain, settings)))
			}
		}
	}
	for _, list := range []func() ([]store.OffsiteTarget, error){s.store.ListDestinations, s.store.ListOffsiteTargets, s.store.ListNamedRepos} {
		rows, err := list()
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			add(rowUser(locations, r), remotesInLocation(r.Repo))
		}
	}
	for _, domain := range offsiteConfigDomains {
		left, err := s.store.FormerOwnFolders(domain)
		if err != nil {
			return nil, err
		}
		for _, f := range left {
			add(remoteUser{"former:" + domain, scrubRepoLocation(f.Repo)}, remotesInLocation(f.Repo))
		}
	}
	sources, err := s.store.ListPullSources()
	if err != nil {
		return nil, err
	}
	for _, ps := range sources {
		add(remoteUser{"pull:" + ps.ID, ps.Name}, remotesInLocation(ps.Repo))
	}
	received, err := s.store.ListReceivedRepos()
	if err != nil {
		return nil, err
	}
	for _, rr := range received {
		add(remoteUser{"received:" + rr.ID, rr.Name}, remotesInLocation(rr.Repo))
	}
	for _, b := range splitRcloneSections(conf) {
		add(remoteUser{"remote:" + b.name, b.name}, remotesUnder(conf, b.name))
	}
	return out, nil
}

// RcloneUsers lists the users of every remote in the stored rclone config, an
// empty list for one nothing uses.
func (s *Service) RcloneUsers() (map[string][]remoteUser, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, err
	}
	conf, err := s.decodeRcloneConf(settings)
	if err != nil {
		return nil, err
	}
	users, err := s.remoteUsers(conf)
	if err != nil {
		return nil, err
	}
	out := map[string][]remoteUser{}
	for _, b := range splitRcloneSections(conf) {
		if b.name != "" {
			out[b.name] = append([]remoteUser{}, users[b.name]...)
		}
	}
	return out, nil
}

// rowUser is the storage location that lists the stored row r.
func rowUser(locations []storageLocation, r store.OffsiteTarget) remoteUser {
	for _, l := range locations {
		_, id, _ := strings.Cut(l.ID, ":")
		if id == r.ID || slices.ContainsFunc(l.Sections, func(sec locationSection) bool { return sec.TargetID == r.ID || sec.RepoID == r.ID }) {
			return remoteUser{l.ID, cmp.Or(l.Name, l.Where)}
		}
	}
	return remoteUser{r.ID, cmp.Or(r.Name, scrubRepoLocation(r.Repo))}
}

// remotesInLocation names the rclone remotes a repository location is reached
// through.
func remotesInLocation(loc string) []string {
	if !isRcloneLocation(loc) {
		return nil
	}
	loc = strings.TrimSpace(loc)
	if scheme := "rclone:"; len(loc) >= len(scheme) && strings.EqualFold(loc[:len(scheme)], scheme) {
		loc = loc[len(scheme):]
	}
	return remotesNamedIn(loc)
}

// namedRemoteRe finds the remote in front of a path such as nas:backups or
// nas,port=2222:backups, and the one a remote described in place wraps, as in
// :crypt,remote=nas:backups:folder.
var namedRemoteRe = regexp.MustCompile(`^([^:,]+)[:,]|,remote=["']?([^:,"']+)[:,]`)

func remotesNamedIn(path string) []string {
	var out []string
	for _, m := range namedRemoteRe.FindAllStringSubmatch(path, -1) {
		out = append(out, m[1]+m[2])
	}
	return out
}

// remotesUnder names the remotes the one called name is built on. rclone
// takes an option that nas.copy lacks from nas.
func remotesUnder(conf, name string) []string {
	options, _ := remoteOptions(conf, name)
	out := remotesNamedIn(strings.Trim(options["remote"], `"'`))
	combines := remoteType(conf, name) == "combine"
	for _, upstream := range append(spaceList(options["upstreams"]), spaceList(options["remotes"])...) {
		if combines {
			_, upstream, _ = strings.Cut(upstream, "=")
		}
		out = append(out, remotesNamedIn(upstream)...)
	}
	if i := strings.LastIndexByte(name, '.'); i > 0 {
		out = append(out, name[:i])
	}
	return out
}

// spaceList splits a list as rclone does, where an entry with a space in it
// stands in quotes.
func spaceList(value string) []string {
	r := csv.NewReader(strings.NewReader(value))
	r.Comma = ' '
	list, err := r.Read()
	if err != nil {
		return strings.Fields(value)
	}
	return list
}

// RemoveRcloneRemote deletes a remote from the stored rclone config unless
// something still uses it.
func (s *Service) RemoveRcloneRemote(name string) error {
	return s.editRcloneConf(func(conf string) (string, error) {
		if !slices.ContainsFunc(splitRcloneSections(conf), func(b rcloneBlock) bool { return b.name == name }) {
			return "", errUnknownRemote
		}
		users, err := s.remoteUsers(conf)
		if err != nil {
			return "", err
		}
		if len(users[name]) > 0 {
			names := make([]string, len(users[name]))
			for i, u := range users[name] {
				names[i] = u.Name
			}
			return "", fmt.Errorf("%s is still used by %s", name, strings.Join(names, ", "))
		}
		return replaceRcloneSection(conf, name, ""), nil
	})
}

// handleRemoveRcloneRemote deletes a remote nothing uses.
// DELETE /api/rclone/{name}
func (h *Handler) handleRemoveRcloneRemote(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.RemoveRcloneRemote(r.PathValue("name")); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}
