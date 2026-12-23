package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"

	kitnotify "github.com/junkerderprovinz/parleyport/kit/notify"

	"github.com/junkerderprovinz/bombvault/internal/remotes"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// staysHome refuses somebody the turned off sign-in lets in when elsewhere
// says the request would use a stored secret at a place it is not stored for,
// or have this server run a command. Everybody else passes unasked.
func (h *Handler) staysHome(w http.ResponseWriter, r *http.Request, elsewhere func() (bool, error)) bool {
	if !letInBySwitch(r) {
		return true
	}
	away, err := elsewhere()
	switch {
	case err != nil:
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return false
	case away:
		h.signInAgain(w, r)
		return false
	}
	return true
}

// signInStaysHome is staysHome for a place that uses a saved sign-in.
func (h *Handler) signInStaysHome(w http.ResponseWriter, r *http.Request, p store.SignInPlace) bool {
	return h.staysHome(w, r, func() (bool, error) { return h.svc.placeTravels(p) })
}

// signInChange is what a request does to the saved sign-ins and the places
// they are used at.
type signInChange struct {
	// places are the ones the request adds or changes.
	places []store.SignInPlace
	// sets returns the saved sign-ins as the request leaves them.
	sets func([]CloudCredSet) []CloudCredSet
	// typed are the secrets the request brings along.
	typed []string
}

type sentSecret struct{ secret, server string }

// placeTravels is signInsTravel for one added or changed place.
func (s *Service) placeTravels(p store.SignInPlace) (bool, error) {
	return s.signInsTravel(signInChange{places: []store.SignInPlace{p}})
}

// signInsTravel reports whether a change would send a stored password to a
// server it is not sent to yet, or name a place that carries rclone options.
// Passwords are compared rather than the ids of their sign-ins, since editing
// a connection can copy one into a sign-in of its own.
func (s *Service) signInsTravel(c signInChange) (bool, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return false, err
	}
	stored, err := s.storedPlaces(settings)
	if err != nil {
		return false, err
	}
	for _, p := range c.places {
		if remotes.InlineRemote(p.Repo) && !slices.ContainsFunc(stored, func(o store.SignInPlace) bool { return o.Repo == p.Repo }) {
			return true, nil
		}
	}
	sets, err := s.decodeCloudCredSets(settings)
	if err != nil {
		return false, err
	}
	shared, err := s.decodeSharedBlob(settings.CloudConf)
	if err != nil {
		return false, err
	}
	sets, _, _ = foldShared(sets, shared)
	next := sets
	if c.sets != nil {
		next = c.sets(slices.Clone(sets))
	}
	known := map[sentSecret]bool{}
	for _, p := range stored {
		known[sentTo(sets, p)] = true
	}
	for _, p := range slices.Concat(stored, c.places) {
		sent := sentTo(next, p)
		if sent.secret != "" && !known[sent] && !slices.Contains(c.typed, sent.secret) {
			return true, nil
		}
	}
	return false, nil
}

// storedPlaces lists the places backups go to and come from, with the sign-in
// each one uses.
func (s *Service) storedPlaces(settings store.Settings) ([]store.SignInPlace, error) {
	rows, err := s.store.SignInPlaces()
	if err != nil {
		return nil, err
	}
	fields, err := s.settingsPlaces(settings)
	return append(rows, fields...), err
}

// settingsPlaces lists the own folders and off-site fields of settings. Their
// sign-ins are in the rows beside them.
func (s *Service) settingsPlaces(settings store.Settings) ([]store.SignInPlace, error) {
	out, err := s.ownFolderPlaces(settings)
	if err != nil {
		return nil, err
	}
	for _, domain := range offsiteConfigDomains {
		row, _, err := s.store.FieldOffsiteTarget(domain)
		if err != nil {
			return nil, err
		}
		out = append(out, store.SignInPlace{Repo: offsiteRepoFromSettings(domain, settings), CredsRef: row.CredsRef})
	}
	return out, nil
}

func (s *Service) ownFolderPlaces(settings store.Settings) ([]store.SignInPlace, error) {
	var out []store.SignInPlace
	for _, domain := range offsiteConfigDomains {
		row, _, err := s.store.PrimaryRemoteTarget(domain)
		if err != nil {
			return nil, err
		}
		out = append(out, store.SignInPlace{Repo: domainPathRaw(domain, settings), CredsRef: row.CredsRef})
	}
	return out, nil
}

// sentTo returns the password a place is reached with and the server that gets
// it, or nothing for a place no saved sign-in is used at. An unknown sign-in
// counts as the default, which decodeCloudFor falls back to.
func sentTo(sets []CloudCredSet, p store.SignInPlace) sentSecret {
	repo := strings.TrimSpace(p.Repo)
	server := signInServer(repo)
	if server == "" {
		return sentSecret{}
	}
	i := -1
	if ref := strings.TrimSpace(p.CredsRef); ref != "" {
		i = slices.IndexFunc(sets, func(c CloudCredSet) bool { return c.ID == ref })
	}
	if i < 0 {
		i = defaultSetIndex(sets)
	}
	if i < 0 {
		return sentSecret{}
	}
	password := sets[i].S3Secret
	if strings.HasPrefix(repo, "rest:") {
		password = sets[i].RESTPassword
	}
	if password == "" {
		return sentSecret{}
	}
	return sentSecret{password, server}
}

// signInServer is the server a saved sign-in is used at for a repository, as
// scheme, host and port. It is empty where none is used, which includes a REST
// address with a login of its own.
func signInServer(repo string) string {
	addr, isRest := strings.CutPrefix(repo, "rest:")
	if !isRest {
		var isS3 bool
		if addr, isS3 = strings.CutPrefix(repo, "s3:"); !isS3 {
			return ""
		}
		addr = strings.TrimPrefix(addr, "//")
		if !strings.Contains(addr, "://") {
			addr = "https://" + addr
		}
	}
	u, err := url.Parse(addr)
	if err != nil || u.Host == "" {
		return repo
	}
	if isRest && u.User != nil {
		if _, own := u.User.Password(); own || u.User.Username() != "" {
			return ""
		}
	}
	scheme := strings.ToLower(u.Scheme)
	port := cmp.Or(u.Port(), map[string]string{"http": "80", "https": "443"}[scheme])
	return scheme + "://" + strings.ToLower(u.Hostname()) + ":" + port
}

// credSecrets lists the passwords in sets.
func credSecrets(sets []CloudCredSet) []string {
	var out []string
	for _, c := range sets {
		out = append(out, c.S3Secret, c.RESTPassword)
	}
	return out
}

// settingsTravel reports whether saving the settings form would send a stored
// sign-in to another server or change a command this container runs.
func (s *Service) settingsTravel(v settingsView, cur store.Settings) (bool, error) {
	if hookChanged(v.EverythingPreHook, v.EverythingPreHookClear, cur.EverythingPreHook) ||
		hookChanged(v.EverythingPostHook, v.EverythingPostHookClear, cur.EverythingPostHook) {
		return true, nil
	}
	next := cur
	applyOffsiteSettings(&next, v)
	next.ContainersPath, next.VMsPath, next.FlashPath = v.ContainersPath, v.VMsPath, v.FlashPath
	next.ConfigPath, next.FilesPath, next.ZFSPath = v.ConfigPath, v.FilesPath, v.ZFSPath
	places, err := s.settingsPlaces(next)
	if err != nil {
		return false, err
	}
	return s.signInsTravel(signInChange{places: places})
}

// fieldFallsToDefault reports whether deleting the target id would send the
// default sign-in to a server it is not used at. The next settings save makes
// the target of a section's off-site field again, without a sign-in.
func (s *Service) fieldFallsToDefault(id string) (bool, error) {
	t, ok, err := s.store.GetOffsiteTarget(id)
	if err != nil || !ok || t.SortOrder != 0 {
		return false, err
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return false, err
	}
	return s.placeTravels(store.SignInPlace{Repo: offsiteRepoFromSettings(t.Domain, settings)})
}

// hookChanged reports whether the settings form changes a stored command. The
// form never sees the command, so a blank field leaves it as it is.
func hookChanged(next string, clear bool, stored string) bool {
	if clear {
		return stored != ""
	}
	next = strings.TrimSpace(next)
	return next != "" && next != stored
}

// decodeDraft reads a destination the wizard has not saved and fills in the
// saved sign-in it names. It answers the request itself when it returns false.
func (h *Handler) decodeDraft(w http.ResponseWriter, r *http.Request) (draftRequest, bool) {
	var req draftRequest
	if !decodeBody(w, r, &req) {
		return req, false
	}
	if err := h.svc.signInFromSaved(&req); err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return req, false
	}
	return req, h.staysHome(w, r, func() (bool, error) { return h.svc.draftTravels(r.Context(), req) })
}

// draftTravels reports whether reaching a draft would send a stored secret to
// another server or run a command.
func (s *Service) draftTravels(ctx context.Context, req draftRequest) (bool, error) {
	if settingsRunCommand(req.Settings) {
		return true, nil
	}
	p, err := findProvider(req.Provider)
	if err != nil {
		return false, err
	}
	if req.Destination != "" && p.Route == remotes.RouteRclone {
		d, ok, err := s.store.GetDestination(req.Destination)
		if err != nil {
			return false, err
		}
		if !ok || d.Provider != p.ID {
			return false, store.ErrNotDestination
		}
		return s.remoteTravels(ctx, p, d, req.Settings)
	}
	if req.CredsRef == "" {
		return false, nil
	}
	var repo string
	switch p.Route {
	case remotes.RouteRest:
		addr, err := restAddress(req.Settings["url"])
		if err != nil {
			return false, err
		}
		repo = "rest:" + addr
	case remotes.RouteS3:
		endpoint, err := s3Endpoint(p, req.Settings)
		if err != nil {
			return false, err
		}
		repo = "s3:" + endpoint
	}
	return s.placeTravels(store.SignInPlace{Repo: repo, CredsRef: req.CredsRef})
}

// connectionTravels reports whether an edit of a saved destination would send
// a stored secret to another server or run a command.
func (s *Service) connectionTravels(ctx context.Context, id string, e connectionEdit) (bool, error) {
	d, ok, err := s.store.GetDestination(id)
	if err != nil || !ok {
		return false, err
	}
	p, ok := remotes.FindProvider(d.Provider)
	switch {
	case !ok:
		return false, nil
	case settingsRunCommand(e.Settings):
		return true, nil
	case p.Route == remotes.RouteRclone:
		return s.remoteTravels(ctx, p, d, e.Settings)
	case p.Route != remotes.RouteS3 && p.Route != remotes.RouteRest:
		return false, nil
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return false, err
	}
	creds, err := s.decodeCloudFor(settings, d.CredsRef)
	if err != nil {
		return false, err
	}
	if _, d.Repo, err = editedSignIn(p, d.Repo, creds, e); err != nil {
		return false, err
	}
	return s.signInsTravel(signInChange{
		places: []store.SignInPlace{{Repo: d.Repo, CredsRef: d.CredsRef}},
		sets: func(sets []CloudCredSet) []CloudCredSet {
			for i := range sets {
				sets[i].RESTPassword = cmp.Or(e.Settings["pass"], sets[i].RESTPassword)
				sets[i].S3Secret = cmp.Or(e.Settings["secret_access_key"], sets[i].S3Secret)
			}
			return sets
		},
		typed: []string{e.Settings["pass"], e.Settings["secret_access_key"]},
	})
}

// remoteTravels reports whether a form laid over the rclone remote of d uses
// the stored password for a remote that says something else.
func (s *Service) remoteTravels(ctx context.Context, p remotes.Provider, d store.OffsiteTarget, form map[string]string) (bool, error) {
	remote, _, _ := strings.Cut(strings.TrimPrefix(d.Repo, "rclone:"), ":")
	stored, err := s.savedRemote(remote)
	if err != nil {
		return false, err
	}
	draft, err := s.draftFor(p, form)
	if err != nil {
		return false, err
	}
	options, err := s.layOver(ctx, stored, draft)
	if err != nil {
		return false, err
	}
	backends, err := s.remotes().Backends(ctx)
	if err != nil {
		return false, err
	}
	return remotes.SecretGoesAlong(backends[draft.Backend], stored, draft.Settings, options, p.Preset), nil
}

func settingsRunCommand(settings map[string]string) bool {
	for name, value := range settings {
		if remotes.RunsCommand(name, value) {
			return true
		}
	}
	return false
}

// copySource is where a pull source or a received repository is read from.
type copySource struct {
	repo, credsRef string
	// was is the location it is stored with.
	was string
	// keepsPassword says the edit leaves the stored restic password as it is.
	keepsPassword bool
}

// copySourceStaysHome is staysHome for a repository of another instance. One
// that names no sign-in uses none, not the default.
func (h *Handler) copySourceStaysHome(w http.ResponseWriter, r *http.Request, c copySource) bool {
	return h.staysHome(w, r, func() (bool, error) {
		repo, err := unhideLocation(strings.TrimSpace(c.repo), c.was)
		if err != nil {
			return false, err
		}
		if c.keepsPassword && !sameRepoLocation(repo, c.was) {
			return true, nil
		}
		if strings.TrimSpace(c.credsRef) == "" {
			return remotes.InlineRemote(repo), nil
		}
		return h.svc.placeTravels(store.SignInPlace{Repo: repo, CredsRef: c.credsRef})
	})
}

// mailTravels reports whether a mail channel would send its stored password
// with another kind of encryption. The kit keeps no secret for another server.
func (s *Service) mailTravels(next []kitnotify.Channel) (bool, error) {
	cur, err := s.NotifyConfig()
	if err != nil {
		return false, err
	}
	mode := func(m *kitnotify.SMTP) string { return cmp.Or(m.TLS, "starttls") }
	for _, c := range next {
		if c.SMTP == nil || c.SMTP.Password != kitnotify.RedactedValue {
			continue
		}
		i := slices.IndexFunc(cur.Channels, func(o kitnotify.Channel) bool { return o.ID == c.ID && o.SMTP != nil })
		if i >= 0 && mode(cur.Channels[i].SMTP) != mode(c.SMTP) {
			return true, nil
		}
	}
	return false, nil
}

// hooksHidden reports whether r is told only that an entry has commands. They
// can carry a password, so they show to a person who signed in.
func hooksHidden(r *http.Request) bool { return isPaired(r) || letInBySwitch(r) }

// withoutHooks blanks the commands of the containers in a node's answer and
// says which of them are set.
func withoutHooks(body []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var answer any
	if err := dec.Decode(&answer); err != nil {
		return nil, err
	}
	blankHooks(answer)
	return json.Marshal(answer)
}

func blankHooks(v any) {
	switch v := v.(type) {
	case []any:
		for _, e := range v {
			blankHooks(e)
		}
	case map[string]any:
		for _, e := range v {
			blankHooks(e)
		}
		for _, name := range []string{"preHook", "postHook"} {
			if text, ok := v[name].(string); ok {
				v[name] = ""
				v[name+"Set"] = text != ""
			}
		}
	}
}

// otherBackupKey reports whether key is not the one the backups are under.
func (s *Service) otherBackupKey(key string) bool {
	own, err := s.backupKey()
	return err != nil || key != own
}

// snapshotHooksDiffer reports whether a patch changes the commands around a
// dataset's snapshot or the container they run in.
func (s *Service) snapshotHooksDiffer(id string, p ZFSDatasetPatch) (bool, error) {
	if p.HookContainer == nil && p.PreSnapshot == nil && p.PostSnapshot == nil {
		return false, nil
	}
	d, err := s.store.GetZFSDataset(id)
	if err != nil {
		return false, err
	}
	container, pre, post := zfsPatchedHooks(d, p)
	return container != d.HookContainer || pre != d.PreSnapshot || post != d.PostSnapshot, nil
}

// receiverHostDiffers reports whether members would sign in to the receiver at
// another host.
func (s *Service) receiverHostDiffers(host string) (bool, error) {
	server, _, err := s.store.GetReceiverServer()
	host = strings.TrimSpace(host)
	return host != "" && host != server.Host, err
}

// nodeAddressDiffers reports whether nodes would sign in to the receiver at
// another address, or trust another certificate there.
func (s *Service) nodeAddressDiffers(addr, caPEM string) (bool, error) {
	if strings.TrimSpace(addr) == "" {
		return false, nil
	}
	server, _, err := s.store.GetReceiverServer()
	if err != nil {
		return false, err
	}
	if normal, err := checkNodeAddress(addr); err == nil {
		addr = normal
	}
	return addr != server.NodeURL || strings.TrimSpace(caPEM) != strings.TrimSpace(server.NodeCAPEM), nil
}

// trustsMember reports whether the member id, or any member while id is empty,
// is given a stored password on nothing but its key: this instance asked it for
// a role or let it into something. A stranger with the group's words could
// otherwise come back under that id once the key is forgotten.
func (s *Service) trustsMember(id string) (bool, error) {
	roles, err := s.store.ListRoleRequests()
	if err != nil {
		return false, err
	}
	for _, q := range roles {
		if (id == "" || q.MemberID == id) &&
			(q.State == store.RoleAllowed || q.State == store.RoleAsked && q.Direction == store.RoleRequestOut) {
			return true, nil
		}
	}
	joins, err := s.store.ListSharedJoins(store.SharedJoinIn)
	return slices.ContainsFunc(joins, func(j store.SharedJoin) bool {
		return (id == "" || j.MemberID == id) && j.State == store.SharedJoinAllowed
	}), err
}

// importTravels reports whether applying a settings file would send a stored
// secret to another server or bring a remote that runs a command.
func (h *Handler) importTravels(exp settingsExport) (bool, error) {
	cur, err := h.store.GetSettings()
	if err != nil {
		return false, err
	}
	next := mergeImportedSettings(cur, exp.Settings, h.svc.sectionRoot())
	if exp.predatesZFS {
		keepZFSSettings(&next, cur)
	}
	change := signInChange{}
	if change.places, err = h.importedPlaces(exp, next); err != nil {
		return false, err
	}
	var password string
	if c := exp.Credentials; c != nil {
		if !remotes.PlainConf(c.Rclone) {
			return true, nil
		}
		password = c.MQTTPassword
		change.typed = append(credSecrets(c.SignIns), c.Cloud.S3Secret, c.Cloud.RESTPassword)
		change.sets = func(sets []CloudCredSet) []CloudCredSet {
			if len(c.SignIns) > 0 {
				return withImportedSignIns(sets, c.SignIns)
			}
			sets, _, _ = foldShared(sets, c.Cloud)
			return sets
		}
	}
	if ha := exp.HomeAssistant; ha != nil {
		broker, err := h.store.GetMQTTSettings()
		if err != nil {
			return false, err
		}
		after := broker
		after.Host, after.Port, after.Username, after.TLS = strings.TrimSpace(ha.Host), ha.Port, strings.TrimSpace(ha.Username), ha.TLS
		if err := h.sealBrokerPassword(broker, &after, password); err != nil {
			return false, err
		}
		if brokerLosesTLS(broker, after, password) {
			return true, nil
		}
	}
	return h.svc.signInsTravel(change)
}

// importedPlaces lists the places a settings file leaves behind, next being the
// settings it is merged into.
func (h *Handler) importedPlaces(exp settingsExport, next store.Settings) ([]store.SignInPlace, error) {
	places, err := h.svc.ownFolderPlaces(next)
	if err != nil {
		return nil, err
	}
	for _, domain := range offsiteConfigDomains {
		repo := offsiteRepoFromSettings(domain, next)
		var ref string
		for _, v := range exp.OffsiteTargets {
			if v.Domain != domain {
				continue
			}
			if sameRepoLocation(v.Repo, repo) {
				ref = v.CredsRef
				break
			}
			if v.SortOrder == 0 {
				ref = v.CredsRef
			}
		}
		places = append(places, store.SignInPlace{Repo: repo, CredsRef: ref})
	}
	targets, err := h.store.ListOffsiteTargets()
	if err != nil {
		return nil, err
	}
	destinations, err := h.store.ListDestinations()
	if err != nil {
		return nil, err
	}
	named, err := h.store.ListNamedRepos()
	if err != nil {
		return nil, err
	}
	was := map[string]string{}
	for _, row := range slices.Concat(targets, destinations, named) {
		was[row.ID] = row.Repo
	}
	for _, v := range slices.Concat(exp.OffsiteTargets, exp.Destinations, exp.NamedRepos) {
		places = append(places, store.SignInPlace{Repo: importedLocation(was[strings.TrimSpace(v.ID)], v.Repo), CredsRef: v.CredsRef})
	}
	// A repository in use keeps its location and takes the file's sign-in.
	for _, v := range exp.NamedRepos {
		id := strings.TrimSpace(v.ID)
		used, err := h.store.ItemsUsingNamedRepo(id)
		if err != nil {
			return nil, err
		}
		if used > 0 {
			places = append(places, store.SignInPlace{Repo: was[id], CredsRef: v.CredsRef})
		}
	}
	return places, nil
}
