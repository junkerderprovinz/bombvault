package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/remotes"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// destinationView is a destination as the off-site screens show it.
type destinationView struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Provider     string `json:"provider"`
	Mark         string `json:"mark,omitempty"`
	Repo         string `json:"repo"`
	CredsRef     string `json:"credsRef"`
	StorageClass string `json:"storageClass"`
	// StorageClasses are the classes the destination can be given.
	StorageClasses []string `json:"storageClasses"`
	Immutable      bool     `json:"immutable"`
	CreatedAt      int64    `json:"createdAt"`
	Domains        []string `json:"domains"`
	// Retention, Compression, the limits and Enabled are what the domain
	// targets take that keep none of their own.
	Retention     store.RetentionKeep `json:"retention"`
	Compression   string              `json:"compression"`
	LimitUpload   int                 `json:"limitUpload"`
	LimitDownload int                 `json:"limitDownload"`
	Connections   int                 `json:"connections"`
	Enabled       bool                `json:"enabled"`
	// OffPremises counts the destination as a site of its own.
	OffPremises bool `json:"offPremises"`
	// Adoptable are the targets typed in by hand whose repositories lie
	// under the destination.
	Adoptable []adoptableTarget `json:"adoptable"`
}

// adoptableTarget is a target typed in by hand that a destination can take over.
type adoptableTarget struct {
	ID      string `json:"id"`
	Domain  string `json:"domain"`
	Name    string `json:"name"`
	Repo    string `json:"repo"`
	Primary bool   `json:"primary"`
}

func (s *Service) destinationView(d store.OffsiteTarget) (destinationView, error) {
	derived, err := s.store.DestinationTargets(d.ID)
	if err != nil {
		return destinationView{}, err
	}
	domains := make([]string, 0, len(derived))
	for _, t := range derived {
		domains = append(domains, t.Domain)
	}
	all, err := s.store.ListOffsiteTargets()
	if err != nil {
		return destinationView{}, err
	}
	adoptable := []adoptableTarget{}
	for _, t := range all {
		if t.Enabled && t.DestinationID == "" && !slices.Contains(domains, t.Domain) && repoUnder(d.Repo, t.Repo) {
			adoptable = append(adoptable, adoptableTarget{ID: t.ID, Domain: t.Domain, Name: t.Name,
				Repo: scrubRepoLocation(t.Repo), Primary: t.SortOrder == 0})
		}
	}
	classes, _ := storageClassesAt(d.Provider)
	return destinationView{
		ID: d.ID, Name: d.Name, Provider: d.Provider, Mark: providerMark(d.Provider), Repo: scrubRepoLocation(d.Repo),
		CredsRef: d.CredsRef, StorageClass: d.StorageClass, StorageClasses: append([]string{}, classes...), Immutable: d.Immutable,
		CreatedAt: d.CreatedAt, Domains: domains, Adoptable: adoptable,
		Retention: targetKeep(d), Compression: normalizedCompression(d.Compression),
		LimitUpload: d.LimitUpload, LimitDownload: d.LimitDownload,
		Connections: d.Connections,
		Enabled:     d.Enabled, OffPremises: d.OffPremises,
	}, nil
}

// repoUnder reports whether repo is a folder below the destination at base.
func repoUnder(base, repo string) bool {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	repo = strings.TrimRight(strings.TrimSpace(repo), "/")
	if strings.HasSuffix(base, ":") {
		return len(repo) > len(base) && strings.HasPrefix(repo, base)
	}
	return strings.HasPrefix(repo, base+"/")
}

// AdoptIntoDestination hangs a target typed in by hand on the destination its
// repository lies under, after checking that the destination's sign-in opens
// that repository. The target keeps its repository and snapshots.
func (s *Service) AdoptIntoDestination(ctx context.Context, destID, targetID string) (store.OffsiteTarget, error) {
	d, ok, err := s.store.GetDestination(destID)
	if err != nil {
		return store.OffsiteTarget{}, err
	}
	if !ok {
		return store.OffsiteTarget{}, store.ErrNotDestination
	}
	t, ok, err := s.store.GetOffsiteTarget(targetID)
	if err != nil {
		return store.OffsiteTarget{}, err
	}
	if !ok {
		return store.OffsiteTarget{}, store.ErrNotOffsiteTarget
	}
	if !repoUnder(d.Repo, t.Repo) {
		return store.OffsiteTarget{}, fmt.Errorf("%s does not lie under %s", scrubRepoLocation(t.Repo), d.Name)
	}
	// Taking the destination's flag would let retention prune a repository
	// the user protected.
	if t.Immutable && !d.Immutable {
		return store.OffsiteTarget{}, fmt.Errorf("this target is append-only and %s is not: switch on append-only for %s first", d.Name, d.Name)
	}
	if err := s.destinationOpens(ctx, d, t); err != nil {
		return store.OffsiteTarget{}, err
	}
	domain := t.Domain
	return s.store.AdoptIntoDestination(t.ID, d.ID, func(st *store.Settings) { setOffsiteImmutableInSettings(st, domain, d.Immutable) })
}

// destinationOpens checks that the sign-in of d opens the repository t
// already holds.
func (s *Service) destinationOpens(ctx context.Context, d, t store.OffsiteTarget) error {
	settings, err := s.store.GetSettings()
	if err != nil {
		return err
	}
	probe := t
	probe.CredsRef, probe.StorageClass, probe.DestinationID = d.CredsRef, d.StorageClass, d.ID
	reachable, initialized, err := s.probeOffsiteRepo(ctx, t.Repo, s.offsiteModeForTarget(settings, probe))
	if _, other := errors.AsType[*otherEncryptionErr](err); other {
		return fmt.Errorf("%s: %w", scrubRepoLocation(t.Repo), err)
	}
	if err != nil || !reachable || !initialized {
		why := fmt.Errorf("the sign-in of %s does not open %s", d.Name, scrubRepoLocation(t.Repo))
		if err != nil {
			why = fmt.Errorf("%w: %s", why, scrubError(err))
		}
		return why
	}
	return nil
}

// PrimaryFromDestination makes the folder a destination keeps for the domain
// the domain's primary off-site target. When the primary is already there, the
// destination's sign-in has to open the repository it holds, as for a
// takeover.
func (s *Service) PrimaryFromDestination(ctx context.Context, d store.OffsiteTarget, domain string) (store.OffsiteTarget, store.Settings, error) {
	loc := destinationLocation(d.Repo, domain)
	primary, ok, err := s.store.FieldOffsiteTarget(domain)
	if err != nil {
		return store.OffsiteTarget{}, store.Settings{}, err
	}
	if ok && primary.Enabled && primary.Repo == loc && primary.DestinationID != d.ID {
		if primary.Immutable && !d.Immutable {
			return store.OffsiteTarget{}, store.Settings{}, fmt.Errorf("this off-site copy is append-only and %s is not: switch on append-only for %s first", d.Name, d.Name)
		}
		if err := s.destinationOpens(ctx, d, primary); err != nil {
			return store.OffsiteTarget{}, store.Settings{}, err
		}
	}
	if _, err := s.store.PrimaryFromDestination(d.ID, domain, loc, func(st *store.Settings) {
		setOffsiteRepoInSettings(st, domain, loc)
		setOffsiteImmutableInSettings(st, domain, d.Immutable)
	}); err != nil {
		return store.OffsiteTarget{}, store.Settings{}, err
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return store.OffsiteTarget{}, store.Settings{}, err
	}
	// The sync fills in the retention and limits the settings give the primary.
	if err := s.syncPrimaryOffsiteTarget(domain, settings); err != nil {
		return store.OffsiteTarget{}, store.Settings{}, err
	}
	t, _, err := s.store.FieldOffsiteTarget(domain)
	return t, settings, err
}

// draftRequest is a destination as the wizard has it before saving.
type draftRequest struct {
	Provider string            `json:"provider"`
	Settings map[string]string `json:"settings"`
	// Dir is the folder a listing shows, a new folder goes into, or the
	// destination is saved at.
	Dir string `json:"dir"`
	// Folder is the name of a new folder.
	Folder       string `json:"folder"`
	Name         string `json:"name"`
	StorageClass string `json:"storageClass"`
	Immutable    bool   `json:"immutable"`
	// CredsRef names a saved sign-in an S3 service or a rest-server signs in
	// with instead of keys typed into the wizard.
	CredsRef string `json:"credsRef"`
	// Destination names the saved destination whose connection a form edits.
	// A folder walk then reaches its stored remote with the form laid over it,
	// since the page is never shown the secrets, hosts and user names in it.
	Destination string `json:"destination"`
	// savedRestPassword is the password of a saved rest-server sign-in. It
	// stays out of Settings so the address and the password never share a map.
	savedRestPassword string
}

// restPassword is the rest-server password of the draft: the saved sign-in's,
// or the one typed into the form.
func (r draftRequest) restPassword() string {
	return cmp.Or(r.savedRestPassword, r.Settings["pass"])
}

var errNotThroughRclone = errors.New("this kind of destination is not reached through rclone")

func findProvider(id string) (remotes.Provider, error) {
	p, ok := remotes.FindProvider(id)
	if !ok {
		return remotes.Provider{}, fmt.Errorf("unknown provider %q", id)
	}
	return p, nil
}

// sshKeyPath is the private key BombVault signs into hosts with.
func (s *Service) sshKeyPath() string { return filepath.Join(s.cfg.DataDir, "ssh", "id_ed25519") }

// draftFor turns the wizard's fields into an rclone remote. The provider's
// presets are applied last, so a form cannot talk a Nextcloud remote out of
// the dialect that makes it work. Values are trimmed later, where rclone's
// description says which ones are passwords.
//
// An SSH-key provider signs in with BombVault's key. A password typed as
// well stays: rclone tries the key first and the password after it, which
// is what a server that takes no keys needs.
func (s *Service) draftFor(p remotes.Provider, settings map[string]string) (remotes.Draft, error) {
	if p.Route != remotes.RouteRclone && p.Route != remotes.RouteS3 {
		return remotes.Draft{}, errNotThroughRclone
	}
	merged := make(map[string]string, len(settings)+len(p.Preset)+1)
	for k, v := range settings {
		if !strings.HasPrefix(k, setupAnswer) {
			merged[k] = v
		}
	}
	remotes.UnpackAuthorize(merged)
	maps.DeleteFunc(merged, func(k, _ string) bool {
		return slices.ContainsFunc(p.Unasked, func(name string) bool { return strings.EqualFold(k, name) })
	})
	maps.Copy(merged, p.Preset)
	if p.Route == remotes.RouteS3 {
		if strings.TrimSpace(merged["endpoint"]) != "" {
			merged["endpoint"] = s3Host(merged["endpoint"])
		}
		region := strings.TrimSpace(merged["region"])
		if region == "" {
			region = s3RegionOf(endpointHost(merged["endpoint"]))
			merged["region"] = region
		}
		// rclone creates an AWS bucket in us-east-1 unless it is told
		// otherwise, and AWS refuses that request at any other region.
		if merged["provider"] == "AWS" && strings.TrimSpace(merged["location_constraint"]) == "" && region != "us-east-1" {
			merged["location_constraint"] = region
		}
	}
	if p.Auth == remotes.AuthSSHKey {
		merged["key_file"] = s.sshKeyPath()
	}
	return remotes.Draft{Backend: p.Backend, Settings: merged}, nil
}

// DraftCheck is what a connection test of a draft found. Question is a choice
// rclone's setup needs before the remote can be reached, and HostKey the key
// an SFTP server showed, which the remote is pinned to.
type DraftCheck struct {
	Reachable   bool              `json:"reachable"`
	Initialized bool              `json:"initialized"`
	Question    *remotes.Question `json:"question,omitempty"`
	HostKey     *remotes.HostKey  `json:"hostKey,omitempty"`
}

// wizardDraft is the draft of a wizard's fields with what its earlier calls
// learned, and the name that is kept under.
func (s *Service) wizardDraft(p remotes.Provider, settings map[string]string) (remotes.Draft, string, error) {
	d, err := s.draftFor(p, settings)
	if err != nil {
		return remotes.Draft{}, "", err
	}
	key := draftKey(p.ID, "", settings)
	s.drafts.recall(key, &d)
	return d, key, nil
}

// pinHostKey pins an sftp draft that names no host key to the key its server
// shows now, so rclone refuses a server that shows another one later. Without
// a pin rclone checks no host key at all. It returns the key it read.
func pinHostKey(ctx context.Context, d *remotes.Draft) (*remotes.HostKey, error) {
	setting := func(name string) string { return cmp.Or(strings.TrimSpace(d.Settings[name]), d.Stored[name]) }
	if d.Backend != "sftp" || setting("host_keys") != "" || setting("host") == "" {
		return nil, nil
	}
	key, err := remotes.ReadHostKey(ctx, setting("host"), setting("port"))
	if err != nil {
		return nil, err
	}
	if d.Settings == nil {
		d.Settings = map[string]string{}
	}
	d.Settings["host_keys"] = key.Pin
	return &key, nil
}

var (
	errPickShare  = errors.New("choose a share first: the server makes its shares, and the backups go into one of them")
	errShareMaker = errors.New("a share is made on the server itself, so pick one of its shares and make the folder in there")
)

// atShares reports whether dir is the list of a server's shares, where no
// destination can sit and no folder can be made.
func atShares(p remotes.Provider, dir string) bool {
	return p.Shares && strings.Trim(strings.TrimSpace(dir), "/") == ""
}

// CheckDraft reaches a destination that is not saved yet: through rclone for
// a remote, through restic for a rest-server, on the disk for a path.
func (s *Service) CheckDraft(ctx context.Context, req draftRequest) (DraftCheck, error) {
	p, err := findProvider(req.Provider)
	if err != nil {
		return DraftCheck{}, err
	}
	switch p.Route {
	case remotes.RouteRest:
		addr, err := restAddress(req.Settings["url"])
		if err != nil {
			return DraftCheck{}, err
		}
		mode, err := s.draftRestMode(req)
		if err != nil {
			return DraftCheck{}, err
		}
		if err := s.checkRestDepth(ctx, addr, req.Settings["user"], req.restPassword()); err != nil {
			return DraftCheck{}, err
		}
		reachable, initialized, err := s.probeOffsiteRepo(ctx, "rest:"+addr, mode)
		return DraftCheck{Reachable: reachable, Initialized: initialized}, draftRestLoginErr(err, req)
	case remotes.RoutePath:
		dir, err := s.resolveRepo(strings.TrimSpace(req.Settings["path"]))
		if err != nil {
			return DraftCheck{}, err
		}
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			return DraftCheck{}, errors.New("there is no folder at this path under the host data mount")
		}
		return DraftCheck{Reachable: true}, nil
	}
	d, key, err := s.wizardDraft(p, req.Settings)
	if err != nil {
		return DraftCheck{}, err
	}
	question, err := s.remotes().Setup(ctx, &d, setupAnswers(req.Settings))
	if err != nil || question != nil {
		s.drafts.keep(key, d)
		return DraftCheck{Question: question}, err
	}
	// The host key is read again on every test, so the one the wizard shows
	// is the one the server has now.
	delete(d.Settings, "host_keys")
	hostKey, err := pinHostKey(ctx, &d)
	if err != nil {
		return DraftCheck{}, err
	}
	_, err = s.remotes().Folders(ctx, "", &d, req.Dir)
	dropUsedCode(&d)
	s.drafts.keep(key, d)
	if err != nil {
		return DraftCheck{}, err
	}
	return DraftCheck{Reachable: true, HostKey: hostKey}, nil
}

// errDraftRestLogin is a rest-server that refused the login of the form, which
// was typed in a moment ago and is the one the test used.
var errDraftRestLogin = errors.New("the rest-server refused the login")

type draftRestLoginError struct{ msg string }

func (e *draftRestLoginError) Error() string { return e.msg }

func (e *draftRestLoginError) Is(target error) bool { return target == errDraftRestLogin }

// draftRestLoginErr names the likely cause of a 401 on the form: a typo in the
// user name or password, or none given. A mismatch between the user and the
// first folder of the address is named by restPathUserMismatch already.
func draftRestLoginErr(err error, req draftRequest) error {
	if err == nil || errors.Is(err, errRestPathUser) || !isAuthRefusal(strings.ToLower(err.Error())) {
		return err
	}
	if strings.TrimSpace(req.Settings["user"]) == "" && req.restPassword() == "" {
		return &draftRestLoginError{msg: "the rest-server asks for a user name and password (401). Fill in both, as the htpasswd file on the server has them."}
	}
	return &draftRestLoginError{msg: "the rest-server refused this user name and password (401). Check both for typos. " +
		"If the server runs with --private-repos, the address has to go on with the user name, as in https://host:8000/USER/."}
}

func (s *Service) draftRestMode(req draftRequest) (restic.Mode, error) {
	stored, err := s.store.GetSettings()
	if err != nil {
		return restic.Mode{}, err
	}
	mode := s.ModeFor(stored)
	mode.Env = cloudEnv(CloudCreds{RESTUser: req.Settings["user"], RESTPassword: req.restPassword()})
	return mode, nil
}

// DraftFolders lists the folders in req.Dir of a draft. At the top it also
// asks for the free space; free is nil when the backend does not report it.
func (s *Service) DraftFolders(ctx context.Context, req draftRequest) (folders []string, free *int64, err error) {
	p, err := findProvider(req.Provider)
	if err != nil {
		return nil, nil, err
	}
	d, key, saved, err := s.walkDraft(ctx, p, req)
	if err != nil {
		return nil, nil, err
	}
	defer func() { s.drafts.keep(key, d); s.keepSavedSignIn(saved, d.Learned) }()
	folders, err = s.remotes().Folders(ctx, "", &d, req.Dir)
	if err != nil || strings.Trim(req.Dir, "/") != "" {
		return folders, nil, err
	}
	if n, ok := s.remotes().Free(ctx, "", &d); ok {
		free = &n
	}
	return folders, free, nil
}

// DraftMakeFolder creates req.Folder in req.Dir of a draft. Among an SMB
// server's shares rclone reports a folder as made without making one.
func (s *Service) DraftMakeFolder(ctx context.Context, req draftRequest) (string, error) {
	p, err := findProvider(req.Provider)
	if err != nil {
		return "", err
	}
	if atShares(p, req.Dir) {
		return "", errShareMaker
	}
	d, key, saved, err := s.walkDraft(ctx, p, req)
	if err != nil {
		return "", err
	}
	defer func() { s.drafts.keep(key, d); s.keepSavedSignIn(saved, d.Learned) }()
	return s.remotes().MakeFolder(ctx, "", &d, req.Dir, req.Folder)
}

// walkDraft is the remote a folder walk reaches: the wizard's fields, or the
// stored remote of the destination being edited with the form laid over it.
// key names what the walk learns, as wizardDraft does. saved is the stored
// remote when the walk signs in as it, so a sign-in rclone refreshes on the
// walk goes back there.
func (s *Service) walkDraft(ctx context.Context, p remotes.Provider, req draftRequest) (d remotes.Draft, key, saved string, err error) {
	if req.Destination != "" && p.Route == remotes.RouteRclone {
		d, key, saved, err = s.savedDraft(ctx, p, req)
	} else {
		d, key, err = s.wizardDraft(p, req.Settings)
	}
	if err != nil {
		return remotes.Draft{}, "", "", err
	}
	if _, err := pinHostKey(ctx, &d); err != nil {
		return remotes.Draft{}, "", "", err
	}
	return d, key, saved, nil
}

// savedDraft is the stored remote of the destination req edits with the form
// laid over it. A walk that signs in as the stored remote starts from its
// current sign-in, since a backup may have used up a token an earlier walk
// learned; only a sign-in the form changes is remembered, under the
// destination.
func (s *Service) savedDraft(ctx context.Context, p remotes.Provider, req draftRequest) (d remotes.Draft, key, saved string, err error) {
	dest, ok, err := s.store.GetDestination(req.Destination)
	if err != nil {
		return remotes.Draft{}, "", "", err
	}
	if !ok || dest.Provider != p.ID {
		return remotes.Draft{}, "", "", store.ErrNotDestination
	}
	remote, _, _ := strings.Cut(strings.TrimPrefix(dest.Repo, "rclone:"), ":")
	stored, err := s.savedRemote(remote)
	if err != nil {
		return remotes.Draft{}, "", "", err
	}
	form, err := s.draftFor(p, req.Settings)
	if err != nil {
		return remotes.Draft{}, "", "", err
	}
	options, err := s.layOver(ctx, stored, form)
	if err != nil {
		return remotes.Draft{}, "", "", err
	}
	if sameSignIn(options, stored) {
		saved = remote
	} else {
		key = draftKey(p.ID, dest.ID, req.Settings)
		s.drafts.recall(key, &form)
		if options, err = s.layOver(ctx, stored, form); err != nil {
			return remotes.Draft{}, "", "", err
		}
	}
	// Settings stays a map: a token rclone refreshes on the walk is learned
	// into it.
	return remotes.Draft{Backend: form.Backend, Settings: map[string]string{}, Stored: options}, key, saved, nil
}

// editRcloneConf changes the stored rclone config under a lock, so two saves
// cannot each drop the other's remote. Tokens and sessions rclone has written
// into its file are taken in first, because the edit rewrites that file from
// the stored config.
func (s *Service) editRcloneConf(edit func(conf string) (string, error)) error {
	s.rcloneConfMu.Lock()
	defer s.rcloneConfMu.Unlock()
	settings, err := s.store.GetSettings()
	if err != nil {
		return err
	}
	stored, err := s.decodeRcloneConf(settings)
	if err != nil {
		return err
	}
	next, err := edit(withRcloneRefreshes(stored, s.rcloneFile()))
	if err != nil {
		return err
	}
	if next == stored {
		return nil
	}
	return s.storeRcloneConf(next)
}

// storeDraft puts a draft into the rclone config as the remote name picks for
// it, and returns that name.
func (s *Service) storeDraft(ctx context.Context, d remotes.Draft, name func(conf string) string) (string, error) {
	settings, err := s.remotes().Settings(ctx, d)
	if err != nil {
		return "", err
	}
	var remote string
	err = s.editRcloneConf(func(conf string) (string, error) {
		remote = name(conf)
		section, err := settingsSection(remote, d.Backend, settings)
		if err != nil {
			return "", err
		}
		return replaceRcloneSection(conf, remote, section), nil
	})
	return remote, err
}

// freeRemoteName picks a remote name from the provider's id that the config
// does not use yet.
func freeRemoteName(conf, base string) string {
	taken := map[string]bool{}
	for _, b := range splitRcloneSections(conf) {
		taken[strings.ToLower(b.name)] = true
	}
	name := base
	for i := 2; taken[strings.ToLower(name)]; i++ {
		name = fmt.Sprintf("%s-%d", base, i)
	}
	return name
}

// s3Host turns what was pasted into the endpoint field into the server alone:
// a restic repository address such as s3:http://nas:9000/bucket/folder, or a
// bucket's address as a console shows it, such as
// https://<account>.r2.cloudflarestorage.com/bucket. The AWS SDK reads s3: as
// a URL scheme and puts a path in front of every request, and restic takes
// the first part of the path for the bucket.
func s3Host(ep string) string {
	rest := strings.TrimPrefix(strings.TrimSpace(ep), "s3:")
	scheme := ""
	if before, after, found := strings.Cut(rest, "://"); found {
		scheme, rest = before+"://", after
	}
	host, _, _ := strings.Cut(rest, "/")
	return scheme + host
}

// s3Endpoint is the host restic's S3 backend talks to, with its scheme.
func s3Endpoint(p remotes.Provider, settings map[string]string) (string, error) {
	ep := strings.TrimRight(s3Host(settings["endpoint"]), "/")
	if ep == "" && p.ID == "aws" {
		ep = "s3.amazonaws.com"
		if region := strings.TrimSpace(settings["region"]); region != "" {
			ep = "s3." + region + ".amazonaws.com"
		}
	}
	if ep == "" {
		return "", errors.New("the endpoint is missing")
	}
	if !strings.Contains(ep, "://") {
		ep = "https://" + ep
	}
	return ep, nil
}

// endpointHost is the host name of an endpoint, with or without its scheme.
func endpointHost(ep string) string {
	if !strings.Contains(ep, "://") {
		ep = "https://" + ep
	}
	u, err := url.Parse(ep)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// storageClassesAt lists the storage classes a destination of the provider
// can be given. known is false for a provider the picker does not offer, which
// can take any class restic restores from.
func storageClassesAt(providerID string) (classes []string, known bool) {
	p, ok := remotes.FindProvider(providerID)
	if !ok || p.Route != remotes.RouteS3 {
		return restic.AllowedStorageClasses, false
	}
	return p.StorageClasses, true
}

// storageClassTaken refuses a storage class restic cannot restore from, and
// one the provider does not take: the save would pass and every upload fail.
func storageClassTaken(providerID, class string) error {
	if class == "" {
		return nil
	}
	if !restic.StorageClassAllowed(class) {
		return fmt.Errorf("unsupported storage class %s (allowed: %s)", class, strings.Join(restic.AllowedStorageClasses, ", "))
	}
	classes, known := storageClassesAt(providerID)
	if !known || slices.Contains(classes, class) {
		return nil
	}
	name := providerID
	if p, ok := remotes.FindProvider(providerID); ok {
		name = p.Name
	}
	if len(classes) == 0 {
		return fmt.Errorf("%s has no storage classes to choose from: leave the class at the default", name)
	}
	return fmt.Errorf("%s does not take the storage class %s (it takes %s)", name, class, strings.Join(classes, ", "))
}

// restReservedFolders are the names rest-server reads as a repository's own
// files and folders. A path segment named like one ends the repository path
// there, so neither a login nor a folder of an address can be called that.
var restReservedFolders = []string{"config", "data", "index", "keys", "locks", "snapshots"}

// errRestDestinationTooDeep refuses a rest-server address that leaves a
// section's folder under it no room: rest-server serves repositories at most
// two folders deep.
var errRestDestinationTooDeep = errors.New("this rest-server serves repositories at most two folders deep, and each section gets a folder of its own under this address, so the address can name one folder at most, such as http://nas:8000/tower")

// restAddress is the URL restic gets after "rest:" for what was typed into a
// rest-server destination's address field. It takes the rest:http://...
// form BombVault prints elsewhere, and an address without a scheme as plain
// http, which rest-server serves unless started with --tls.
func restAddress(typed string) (string, error) {
	addr := strings.TrimPrefix(strings.TrimRight(strings.TrimSpace(typed), "/"), "rest:")
	if addr == "" {
		return "", errors.New("the address is missing")
	}
	if !strings.Contains(addr, "://") {
		addr = "http://" + addr
	}
	u, err := url.Parse(addr)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("%q is not a rest-server address, which reads like http://nas:8000/tower", scrubSecrets(typed))
	}
	for _, seg := range pathElements(u.Path) {
		if slices.Contains(restReservedFolders, seg) {
			return "", fmt.Errorf("rest-server reads a folder called %s as part of a repository, so the address cannot have one; rename it on the server", seg)
		}
	}
	return addr, nil
}

// checkRestDepth asks the rest-server at addr whether a section's folder under
// it can hold a repository. Only an address two or more folders deep needs
// asking. rest-server answers a GET of a repository's root with 405 and a
// path deeper than it serves with 404, so only a 404 refuses: behind a
// reverse proxy that adds a path prefix the deeper address works.
func (s *Service) checkRestDepth(ctx context.Context, addr, user, pass string) error {
	u, err := url.Parse(addr)
	if err != nil || len(pathElements(u.Path)) < 2 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr+"/containers/", nil)
	if err != nil {
		return nil
	}
	if user != "" || pass != "" {
		req.SetBasicAuth(user, pass)
	}
	resp, err := s.restHTTPClient().Do(req)
	if err != nil {
		return nil
	}
	_ = resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return errRestDestinationTooDeep
	}
	return nil
}

// SaveNewDestination stores a destination the wizard checked. A remote's
// settings go into the rclone config and an S3 or rest-server login into a
// credential set of its own; either is taken back when the destination
// cannot be stored.
func (s *Service) SaveNewDestination(ctx context.Context, req draftRequest) (store.OffsiteTarget, error) {
	p, err := findProvider(req.Provider)
	if err != nil {
		return store.OffsiteTarget{}, err
	}
	dir := strings.Trim(strings.TrimSpace(req.Dir), "/")
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = p.Name
	}
	class := strings.ToUpper(strings.TrimSpace(req.StorageClass))
	if err := storageClassTaken(p.ID, class); err != nil {
		return store.OffsiteTarget{}, err
	}
	d := store.OffsiteTarget{Name: name, Provider: p.ID, Immutable: req.Immutable, StorageClass: class}
	var undo func()

	switch p.Route {
	case remotes.RouteRclone:
		if atShares(p, dir) {
			return store.OffsiteTarget{}, errPickShare
		}
		draft, _, err := s.wizardDraft(p, req.Settings)
		if err != nil {
			return store.OffsiteTarget{}, err
		}
		if err := finishDraft(&draft); err != nil {
			return store.OffsiteTarget{}, err
		}
		if _, err := pinHostKey(ctx, &draft); err != nil {
			return store.OffsiteTarget{}, err
		}
		remote, err := s.storeDraft(ctx, draft, func(conf string) string { return freeRemoteName(conf, p.ID) })
		if err != nil {
			return store.OffsiteTarget{}, err
		}
		d.Repo = "rclone:" + remotes.Join(remote, dir)
		undo = func() { s.removeRcloneRemote(remote) }
	case remotes.RouteS3:
		if dir == "" {
			return store.OffsiteTarget{}, errors.New("choose a bucket first")
		}
		ep, err := s3Endpoint(p, req.Settings)
		if err != nil {
			return store.OffsiteTarget{}, err
		}
		d.Repo = "s3:" + ep + "/" + dir
		if req.CredsRef != "" {
			d.CredsRef = req.CredsRef
			break
		}
		// The class stays on the destination alone, so setting it back to the
		// provider's default there takes effect.
		region := cmp.Or(strings.TrimSpace(req.Settings["region"]), s3RegionOf(endpointHost(ep)))
		if d.CredsRef, err = s.addCredSet(name, CloudCreds{
			S3KeyID: strings.TrimSpace(req.Settings["access_key_id"]), S3Secret: req.Settings["secret_access_key"],
			S3Region: region,
		}); err != nil {
			return store.OffsiteTarget{}, err
		}
		ref := d.CredsRef
		undo = func() { s.removeCredSet(ref) }
	case remotes.RouteRest:
		addr, err := restAddress(req.Settings["url"])
		if err != nil {
			return store.OffsiteTarget{}, err
		}
		d.Repo = "rest:" + addr
		if req.CredsRef != "" {
			d.CredsRef = req.CredsRef
			break
		}
		if d.CredsRef, err = s.addCredSet(name, CloudCreds{RESTUser: strings.TrimSpace(req.Settings["user"]), RESTPassword: req.restPassword()}); err != nil {
			return store.OffsiteTarget{}, err
		}
		ref := d.CredsRef
		undo = func() { s.removeCredSet(ref) }
	case remotes.RoutePath:
		d.Repo = strings.TrimRight(strings.TrimSpace(req.Settings["path"]), "/")
		if _, err := s.resolveRepo(d.Repo); err != nil {
			return store.OffsiteTarget{}, err
		}
	}

	err = s.destinationClash(d.Repo)
	var saved store.OffsiteTarget
	if err == nil {
		saved, err = s.store.SaveDestination(d)
	}
	if err != nil {
		if undo != nil {
			undo()
		}
		return store.OffsiteTarget{}, err
	}
	for _, domain := range offsiteConfigDomains {
		s.locationAddedAt(destinationLocation(saved.Repo, domain))
	}
	return saved, nil
}

// destinationClash refuses a destination that is, holds or lies inside a
// repository entries back up to or another destination. Its sections would
// land on those backups, and deleting the backups there would take them. A
// direct repository inside is left out: a destination holds the direct
// repositories of its targets, also those an earlier destination at the same
// place left behind. self names the destination being edited.
func (s *Service) destinationClash(repo string, self ...string) error {
	settings, err := s.store.GetSettings()
	if err != nil {
		return fmt.Errorf("read settings to check this location: %w", err)
	}
	loc, err := s.resolveRepo(repo)
	if err != nil {
		return err
	}
	live, err := s.liveRepos(settings)
	if err != nil {
		return fmt.Errorf("read the repositories to check this location: %w", err)
	}
	live = slices.DeleteFunc(live, func(r liveRepo) bool { return r.kind == liveTarget || r.direct && repoUnder(loc, r.loc) })
	if overlapsLive(s.placesNow(), loc, live, self...) {
		return errNestedLocation
	}
	return nil
}

func (s *Service) addCredSet(name string, c CloudCreds) (string, error) {
	id, err := randomHex(16)
	if err != nil {
		return "", err
	}
	err = s.editCloudCredSets(func(sets []CloudCredSet) []CloudCredSet {
		return append(sets, CloudCredSet{ID: id, Name: name, CloudCreds: c})
	})
	return id, err
}

// removeCredSet drops a credential set nothing refers to any more. The
// default stays: every location that names no sign-in uses it.
func (s *Service) removeCredSet(id string) {
	inUse, err := s.store.CredsRefsInUse()
	if err != nil || inUse[id] {
		return
	}
	_ = s.editCloudCredSets(func(sets []CloudCredSet) []CloudCredSet {
		return slices.DeleteFunc(sets, func(c CloudCredSet) bool { return c.ID == id && !c.Default })
	})
}

// removeRcloneRemote drops a remote no stored location refers to any more,
// a section's own folder included.
func (s *Service) removeRcloneRemote(remote string) {
	prefix := "rclone:" + remote + ":"
	settings, err := s.store.GetSettings()
	if err != nil {
		return
	}
	for _, domain := range offsiteConfigDomains {
		if strings.HasPrefix(strings.TrimSpace(domainPathRaw(domain, settings)), prefix) {
			return
		}
	}
	for _, list := range []func() ([]store.OffsiteTarget, error){s.store.ListOffsiteTargets, s.store.ListNamedRepos, s.store.ListDestinations} {
		rows, err := list()
		if err != nil {
			return
		}
		if slices.ContainsFunc(rows, func(t store.OffsiteTarget) bool { return strings.HasPrefix(t.Repo, prefix) }) {
			return
		}
	}
	_ = s.editRcloneConf(func(conf string) (string, error) {
		return replaceRcloneSection(conf, remote, ""), nil
	})
}

// DeleteDestination removes a destination no domain copies to, along with
// the remote or credential set it brought along.
func (s *Service) DeleteDestination(id string) error {
	d, ok, err := s.store.GetDestination(id)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	if homes, err := s.ownFoldersIn(d); err != nil {
		return err
	} else if len(homes) > 0 {
		return errOwnFolderThere
	}
	if err := s.store.DeleteDestinationIfUnused(id); err != nil {
		return err
	}
	s.dropDestinationSignIn(d)
	return nil
}

// destinationLocation is where a domain's repository sits under a
// destination. The self-backup's folder is not called config: at the root of
// a rest-server that path is the root repository's own config file, so a
// repository there could never be opened.
func destinationLocation(base, domain string) string {
	folder := domain
	if domain == "config" {
		folder = "selfbackup"
	}
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if strings.HasSuffix(base, ":") {
		return base + folder
	}
	return base + "/" + folder
}

// handleOffsiteProviders lists the providers the wizard offers and how
// rclone describes the settings of each one's backend.
// GET /api/offsite/providers
func (h *Handler) handleOffsiteProviders(w http.ResponseWriter, r *http.Request) {
	backends, err := h.svc.remotes().Backends(r.Context())
	answer := map[string]any{"providers": remotes.Providers(), "backends": backends}
	if err != nil {
		answer["backends"] = map[string]remotes.Backend{}
		answer["backendsError"] = err.Error()
	}
	writeJSON(w, http.StatusOK, okEnvelope(answer))
}

// handleCheckDraft tests a destination before it is saved.
// POST /api/offsite/drafts/check
func (h *Handler) handleCheckDraft(w http.ResponseWriter, r *http.Request) {
	var req draftRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if err := h.svc.signInFromSaved(&req); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	got, err := h.svc.CheckDraft(r.Context(), req)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	answer := map[string]any{"reachable": got.Reachable, "initialized": got.Initialized}
	if got.Question != nil {
		answer["question"] = got.Question
	}
	if got.HostKey != nil {
		answer["hostKey"] = got.HostKey
	}
	writeJSON(w, http.StatusOK, okEnvelope(answer))
}

// handleDraftFolders lists a folder of a destination before it is saved.
// POST /api/offsite/drafts/folders
func (h *Handler) handleDraftFolders(w http.ResponseWriter, r *http.Request) {
	var req draftRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if err := h.svc.signInFromSaved(&req); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	folders, free, err := h.svc.DraftFolders(r.Context(), req)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	body := map[string]any{"folders": folders}
	if free != nil {
		body["free"] = *free
	}
	writeJSON(w, http.StatusOK, okEnvelope(body))
}

// handleDraftMakeFolder creates a folder on a destination before it is saved.
// POST /api/offsite/drafts/mkdir
func (h *Handler) handleDraftMakeFolder(w http.ResponseWriter, r *http.Request) {
	var req draftRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if err := h.svc.signInFromSaved(&req); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	created, err := h.svc.DraftMakeFolder(r.Context(), req)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"dir": created}))
}

// handleListDestinations lists every destination.
// GET /api/offsite/destinations
func (h *Handler) handleListDestinations(w http.ResponseWriter, _ *http.Request) {
	list, err := h.store.ListDestinations()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	views := make([]destinationView, 0, len(list))
	for _, d := range list {
		v, err := h.svc.destinationView(d)
		if err != nil {
			writeJSON(w, http.StatusOK, failEnvelope(err))
			return
		}
		views = append(views, v)
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"destinations": views}))
}

// handleCreateDestination saves a destination the wizard set up.
// POST /api/offsite/destinations
func (h *Handler) handleCreateDestination(w http.ResponseWriter, r *http.Request) {
	var req draftRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if err := h.svc.signInFromSaved(&req); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	d, err := h.svc.SaveNewDestination(r.Context(), req)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	go h.svc.takeUpOldBackups(context.WithoutCancel(r.Context()), d)
	h.answerDestination(w, d)
}

// oldBackupsListTimeout bounds the listing of one section's folder at a
// destination just saved, so a slow remote holds no section up for long.
const oldBackupsListTimeout = 30 * time.Second

// takeUpOldBackups gives a destination just saved a target for each section
// with placement whose folder there holds backups already, such as a storage
// location removed and added again. The target starts unticked, so nothing is
// copied there until somebody ticks it, but the backups are listed for
// restore. A folder that is the section's own is left alone.
func (s *Service) takeUpOldBackups(ctx context.Context, d store.OffsiteTarget) {
	settings, err := s.store.GetSettings()
	if err != nil {
		log.Printf("api: destination %q: the settings could not be read, so no backups there were looked for: %v", d.Name, err) //nolint:gosec // G706: the name is %q-quoted
		return
	}
	for _, domain := range store.PlacementDomains {
		loc := destinationLocation(d.Repo, domain)
		repo, err := s.resolveRepo(loc)
		if err != nil {
			continue
		}
		if own, err := s.repoFor(settings, domain, "local"); err == nil && sameRepoLocation(own, repo) {
			continue
		}
		listCtx, cancel := context.WithTimeout(ctx, oldBackupsListTimeout)
		held, err := s.listTarget(listCtx, settings, store.OffsiteTarget{
			Domain: domain, Repo: loc, CredsRef: d.CredsRef, StorageClass: d.StorageClass, Provider: d.Provider, DestinationID: d.ID,
		})
		cancel()
		if err != nil || len(held) == 0 {
			continue
		}
		// Backups listed there mean a repository opened, which the guard covers.
		s.markRepoEstablished(repo)
		if _, _, err := s.store.EnsureDestinationTarget(d.ID, domain, loc); err != nil {
			log.Printf("api: destination %q: the backups of %s there could not be taken up: %v", d.Name, domain, err) //nolint:gosec // G706: the name is %q-quoted, the domain a fixed literal
		}
	}
}

// destinationEdit is what can change on a destination after it is saved. A
// setting behind a pointer stays as it is when the body leaves it out.
type destinationEdit struct {
	Name          string               `json:"name"`
	StorageClass  string               `json:"storageClass"`
	Immutable     bool                 `json:"immutable"`
	Retention     *store.RetentionKeep `json:"retention"`
	Compression   *string              `json:"compression"`
	LimitUpload   *int                 `json:"limitUpload"`
	LimitDownload *int                 `json:"limitDownload"`
	Connections   *int                 `json:"connections"`
	Enabled       *bool                `json:"enabled"`
	OffPremises   *bool                `json:"offPremises"`
}

// apply writes the edit's optional settings into d.
func (e destinationEdit) apply(d *store.OffsiteTarget) error {
	if e.Retention != nil {
		k := clampKeep(*e.Retention)
		d.RetentionKeepLast, d.RetentionKeepDaily, d.RetentionKeepWeekly = k.KeepLast, k.KeepDaily, k.KeepWeekly
		d.RetentionKeepMonthly, d.RetentionKeepYearly = k.KeepMonthly, k.KeepYearly
	}
	if e.Compression != nil {
		mode := strings.ToLower(strings.TrimSpace(*e.Compression))
		if _, err := restic.ParseCompression(mode); err != nil {
			return err
		}
		d.Compression = mode
	}
	if e.LimitUpload != nil {
		d.LimitUpload = max(0, *e.LimitUpload)
	}
	if e.LimitDownload != nil {
		d.LimitDownload = max(0, *e.LimitDownload)
	}
	if e.Connections != nil {
		if err := restic.CheckConnections(*e.Connections); err != nil {
			return err
		}
		d.Connections = *e.Connections
	}
	if e.Enabled != nil {
		d.Enabled = *e.Enabled
	}
	if e.OffPremises != nil {
		d.OffPremises = *e.OffPremises
	}
	return nil
}

// handleUpdateDestination renames a destination or changes its storage class
// or append-only flag, for every domain that copies to it. Its keep-policy,
// compression, limits and switch reach the domain targets that keep none of
// their own. The answer lists what the change means for direct repositories.
// PUT /api/offsite/destinations/{id}
func (h *Handler) handleUpdateDestination(w http.ResponseWriter, r *http.Request) {
	d, ok, err := h.store.GetDestination(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": store.ErrNotDestination.Error()})
		return
	}
	var e destinationEdit
	if !decodeBody(w, r, &e) {
		return
	}
	class := strings.ToUpper(strings.TrimSpace(e.StorageClass))
	// A stored class the provider does not take stays while it is left as it
	// is, so the rest of the destination can still be edited.
	if class != d.StorageClass {
		if err := storageClassTaken(d.Provider, class); err != nil {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
			return
		}
	}
	if name := strings.TrimSpace(e.Name); name != "" {
		d.Name = name
	}
	d.StorageClass, d.Immutable = class, e.Immutable
	if err := e.apply(&d); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	before, err := h.store.DestinationTargets(d.ID)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	saved, err := h.store.SaveDestination(d)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	warnings := h.svc.destinationSaveWarnings(before)
	// A primary that follows the destination carries its append-only flag in
	// the settings as well, and the scheduler reads it there.
	s, err := h.svc.settleLinkedPrimaries()
	if err == nil {
		err = h.scheduler.ReloadWithGates(s, h.dueGates())
	}
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": scrubError(err)})
		return
	}
	v, err := h.svc.destinationView(saved)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"destination": v, "warnings": warnings}))
}

// destinationSaveWarnings is what a saved destination means for the direct
// repositories of its domain targets. before holds those targets as they were.
// The save stands either way, so a failed read is logged, not returned.
func (s *Service) destinationSaveWarnings(before []store.OffsiteTarget) []saveWarning {
	out := []saveWarning{}
	for _, was := range before {
		is, ok, err := s.store.GetOffsiteTarget(was.ID)
		if err == nil && ok {
			var ws []saveWarning
			ws, err = s.directSaveWarnings(was, is)
			out = append(out, ws...)
		}
		if err != nil {
			log.Printf("api: target %s: could not check its direct repository after its destination was saved: %v", was.ID, err) //nolint:gosec // G706: the id is store-generated
		}
	}
	return out
}

// handleDeleteDestination removes a destination no domain copies to.
// DELETE /api/offsite/destinations/{id}
func (h *Handler) handleDeleteDestination(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.DeleteDestination(r.PathValue("id")); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	h.replanAfterTargetChange()
	writeJSON(w, http.StatusOK, okEnvelope(nil))
}

// handleDestinationForDomain returns the domain's target under a destination,
// creating it the first time the destination is ticked in that domain. A new
// target starts unticked for every item, and the caller ticks it where it
// was asked for.
// POST /api/offsite/destinations/{id}/domains/{domain}
func (h *Handler) handleDestinationForDomain(w http.ResponseWriter, r *http.Request) {
	domain := r.PathValue("domain")
	if !validOffsiteDomain(domain) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": invalidOffsiteDomain})
		return
	}
	d, ok, err := h.store.GetDestination(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": store.ErrNotDestination.Error()})
		return
	}
	t := store.OffsiteTarget{Domain: domain, Repo: destinationLocation(d.Repo, domain)}
	if existing, err := h.store.DestinationTargets(d.ID); err == nil {
		if i := slices.IndexFunc(existing, func(x store.OffsiteTarget) bool { return x.Domain == domain }); i >= 0 {
			writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"target": shownTarget(existing[i]), "created": false}))
			return
		}
	}
	if err := h.rejectOffsiteTargetOnNamedRepo(t); err != nil {
		placementFail(w, err, nil)
		return
	}
	if err := h.nestedTargetLocation("", t); err != nil {
		placementFail(w, err, nil)
		return
	}
	stored, created, err := h.store.EnsureDestinationTarget(d.ID, domain, t.Repo)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if created {
		h.svc.locationAddedAt(stored.Repo)
	}
	h.replanAfterTargetChange()
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"target": shownTarget(stored), "created": created}))
}

// handleAdoptIntoDestination hangs a target typed in by hand on the
// destination its repository lies under.
// POST /api/offsite/destinations/{id}/adopt/{target}
func (h *Handler) handleAdoptIntoDestination(w http.ResponseWriter, r *http.Request) {
	if _, err := h.svc.AdoptIntoDestination(r.Context(), r.PathValue("id"), r.PathValue("target")); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	// Taking over a primary sets the domain's append-only flag, which the
	// scheduler reads.
	if s, err := h.store.GetSettings(); err == nil {
		if err := h.scheduler.ReloadWithGates(s, h.dueGates()); err != nil {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": scrubError(err)})
			return
		}
	}
	d, ok, err := h.store.GetDestination(r.PathValue("id"))
	if err != nil || !ok {
		writeJSON(w, http.StatusOK, failEnvelope(errors.Join(err, store.ErrNotDestination)))
		return
	}
	h.answerDestination(w, d)
}

// handlePrimaryFromDestination puts a domain's primary off-site copy into the
// folder a destination keeps for the domain. The answer carries the off-site
// field and append-only flag as the settings form shows them.
// POST /api/offsite/destinations/{id}/primary/{domain}
func (h *Handler) handlePrimaryFromDestination(w http.ResponseWriter, r *http.Request) {
	domain := r.PathValue("domain")
	if !validOffsiteDomain(domain) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": invalidOffsiteDomain})
		return
	}
	d, ok, err := h.store.GetDestination(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": store.ErrNotDestination.Error()})
		return
	}
	t := store.OffsiteTarget{Domain: domain, Repo: destinationLocation(d.Repo, domain)}
	if err := h.rejectOffsiteTargetOnNamedRepo(t); err != nil {
		placementFail(w, err, nil)
		return
	}
	primary, _, err := h.store.FieldOffsiteTarget(domain)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if err := h.nestedTargetLocation(primary.ID, t); err != nil {
		placementFail(w, err, nil)
		return
	}
	stored, s, err := h.svc.PrimaryFromDestination(r.Context(), d, domain)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	if err := h.scheduler.ReloadWithGates(s, h.dueGates()); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": scrubError(err)})
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{
		"target":    shownTarget(stored),
		"location":  scrubRepoLocation(offsiteRepoFromSettings(domain, s)),
		"immutable": offsiteImmutableFor(domain, s),
	}))
}

func (h *Handler) answerDestination(w http.ResponseWriter, d store.OffsiteTarget) {
	v, err := h.svc.destinationView(d)
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"destination": v}))
}

// providerMark is the mark of the provider a destination was set up with.
func providerMark(id string) string {
	p, _ := remotes.FindProvider(id)
	return p.Mark
}
