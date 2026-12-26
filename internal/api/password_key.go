package api

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/secret"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// The login password opens this server's backups after a total loss. Every
// repository of its own has a second restic key for that password. restic
// alone gives the data back that way, but the definitions and the settings
// are sealed with keys of their own, so the user name of the password's key
// carries those, locked with the same password.

// passwordKeyUser starts the user name of every key added for a login
// password. The locked keys follow it.
const passwordKeyUser = "bombvault-password:"

// passwordKeysAtAppendOnly gives append-only locations a key as well, where
// the key of an older password stays for good.
const passwordKeysAtAppendOnly = true

// maxRepoKeys is how many keys a repository may have before none is added for
// a password. restic tries twenty and then gives up, so a repository that
// keeps every old key would shut out this server itself.
const maxRepoKeys = 16

const (
	passwordKeyListing = time.Minute
	// A key is added and removed under a lock restic waits five minutes for.
	passwordKeyChange = 6 * time.Minute
	passwordKeysEvery = time.Hour
)

// What the encryption card shows of a place besides store.PasswordKeyHeld and
// store.PasswordKeyOlder.
const (
	passwordKeyWaiting = "waiting"
	passwordKeyRemoval = "removal"
)

// passwordKeyRank orders the states by how much they ask of the person, for a
// location with several repositories.
var passwordKeyRank = map[string]int{store.PasswordKeyHeld: 0, store.PasswordKeyOlder: 1, passwordKeyWaiting: 2, passwordKeyRemoval: 3}

// errPasswordNoKey is a repository whose password opens it and leads nowhere
// else, such as one restic made with a password of its own.
var errPasswordNoKey = errors.New("this password opens the repository, but it does not lead to the key of the server that made it. Use that server's APP_KEY or its recovery kit")

// serverKeys are the two keys a restore needs: the one the backups and the
// definitions are under, and the APP_KEY the settings are sealed with. They
// are the backupKey and sealingKey of an emergency.
type serverKeys struct {
	BackupKey  string `json:"backupKey"`
	SealingKey string `json:"sealingKey"`
}

// lock returns the user name of a key for password.
func (k serverKeys) lock(password string) (string, error) {
	plain, err := json.Marshal(k)
	if err != nil {
		return "", err
	}
	locked, err := lockWith(plain, password, exportLockWork)
	if err != nil {
		return "", err
	}
	return passwordKeyUser + base64.StdEncoding.EncodeToString(locked), nil
}

// unlockServerKeys reads the user name of a key added for password.
func unlockServerKeys(user, password string) (serverKeys, bool) {
	locked, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(user, passwordKeyUser))
	if err != nil {
		return serverKeys{}, false
	}
	plain, err := unlockPart(locked, password)
	if err != nil {
		return serverKeys{}, false
	}
	var k serverKeys
	if json.Unmarshal(plain, &k) != nil || !foreignKeyRe.MatchString(k.BackupKey) || !foreignKeyRe.MatchString(k.SealingKey) {
		return serverKeys{}, false
	}
	return k, true
}

// keysBehind opens repo with a login password and returns the keys that
// password leads to. An append-only repository can hold several keys for one
// password, and the newest has the keys that counted last.
func (s *Service) keysBehind(ctx context.Context, repo string, mode restic.Mode, typed string) (serverKeys, error) {
	eng, err := s.sharedEngine()
	if err != nil {
		return serverKeys{}, err
	}
	mode.Encrypted, mode.Password = true, strings.TrimSpace(typed)
	keys, err := eng.Keys(ctx, repo, mode)
	if err != nil {
		return serverKeys{}, err
	}
	keys = slices.DeleteFunc(keys, func(k restic.Key) bool { return !strings.HasPrefix(k.UserName, passwordKeyUser) })
	slices.SortStableFunc(keys, func(a, b restic.Key) int { return cmp.Compare(b.Created, a.Created) })
	for _, k := range keys[:min(len(keys), maxRepoKeys)] {
		if found, ok := unlockServerKeys(k.UserName, mode.Password); ok {
			return found, nil
		}
	}
	return serverKeys{}, errPasswordNoKey
}

// passwordForKeys is the login password as restic reads it, which trims the
// file it comes in, and whether it is long enough to open backups with.
func passwordForKeys(typed string) (password string, longEnough bool) {
	password = strings.TrimSpace(typed)
	return password, utf8.RuneCountInString(password) >= secret.RecommendedPasswordLen
}

// passwordMark stands for the login password and the backup key in what is
// stored about the keys, empty without a password. It is made from the salted
// hash, so it gives nothing to guess the password against.
func (s *Service) passwordMark() (string, error) {
	hash, err := s.store.PasswordHashOf(ownerID)
	if err != nil || hash == "" {
		return "", err
	}
	sum := sha256.Sum256([]byte(hash + "\n" + s.resticHost()))
	return hex.EncodeToString(sum[:]), nil
}

// passwordOpens returns the mark of the login password while it is to open the
// backups, and an empty one while no password is.
func (s *Service) passwordOpens() (string, error) {
	settings, err := s.store.GetSettings()
	if err != nil || !settings.PasswordOpensBackups || s.cfg.Mode == config.ModeNode {
		return "", err
	}
	mark, err := s.passwordMark()
	if err != nil {
		return "", err
	}
	short, err := s.store.ShortPassword()
	if err != nil || short == mark {
		return "", err
	}
	return mark, nil
}

// passwordPlaces are the repositories the login password is to open: this
// server's own encrypted ones that are there. What a home placed here is under
// another password, and a storage location that is switched off is left alone.
func (s *Service) passwordPlaces() ([]RepoMode, error) {
	if _, err := s.backupKey(); err != nil {
		return nil, nil //nolint:nilerr // without its key this server opens no repository
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, err
	}
	off := map[string]bool{}
	for _, domain := range offsiteConfigDomains {
		if own, err := s.ownRepoFor(settings, domain); err == nil && own != "" && s.refuseOwnFolderOff(settings, domain) != nil {
			off[own] = true
		}
	}
	repos, err := s.OwnRepos()
	if err != nil {
		return nil, err
	}
	password := s.backupPassword()
	return slices.DeleteFunc(repos, func(r RepoMode) bool {
		return !r.Mode.Encrypted || r.Mode.Password != password || r.Mode.Sharing != restic.SharingNone ||
			off[r.Repo] || !s.repoIsThere(r.Repo) || (r.AppendOnly && !passwordKeysAtAppendOnly)
	}), nil
}

// repoIsThere reports whether a repository was made at repo, reachable or not.
func (s *Service) repoIsThere(repo string) bool {
	return s.recordedEstablishment(repo) != repoNeverEstablished || (!restic.IsRemoteRepo(repo) && !localRepoMissing(repo))
}

// openBackupsWith gives the repositories a key for the login password typed,
// in the background, and removes the keys of the passwords before it. The
// channel closes once every place was tried. A password heard meanwhile takes
// over from this one.
func (s *Service) openBackupsWith(typed string) <-chan struct{} {
	done := make(chan struct{})
	turn := s.passwordsHeard.Add(1)
	password, longEnough := passwordForKeys(typed)
	mark, err := s.passwordMark()
	if err == nil {
		short := ""
		if !longEnough {
			short = mark
		}
		err = s.store.SetShortPassword(short)
	}
	if err != nil {
		log.Printf("api: the login password does not open the backups yet: %v", err)
		close(done)
		return done
	}
	s.workOnPasswordKeys(func() {
		defer close(done)
		s.passwordKeyMu.Lock()
		defer s.passwordKeyMu.Unlock()
		ctx := s.StopContext()
		current := func() bool {
			opens, err := s.passwordOpens()
			return err == nil && opens != "" && opens == mark && ctx.Err() == nil && s.passwordsHeard.Load() == turn
		}
		if err := s.addPasswordKeys(ctx, password, mark, current); err != nil {
			log.Printf("api: the login password does not open every backup yet: %s", scrubError(err)) //nolint:gosec // G706: the error is scrubbed
		}
		if opens, err := s.passwordOpens(); err == nil && opens == "" {
			s.tidyPasswordKeysLocked(ctx)
		}
	})
	return done
}

// addPasswordKeys sees to every place that is not settled for mark while
// current holds. The caller holds passwordKeyMu.
func (s *Service) addPasswordKeys(ctx context.Context, password, mark string, current func() bool) error {
	if !current() {
		return nil
	}
	places, err := s.passwordPlaces()
	if err != nil {
		return err
	}
	known, err := s.passwordKeysByRepo()
	if err != nil {
		return err
	}
	places = slices.DeleteFunc(places, func(r RepoMode) bool { return known[r.Repo].Mark == mark })
	if len(places) == 0 {
		return nil
	}
	eng, err := s.sharedEngine()
	if err != nil {
		return err
	}
	for _, r := range places {
		if !current() {
			return nil
		}
		if err := s.addPasswordKey(ctx, eng, r, password, mark, current); err != nil {
			log.Printf("api: %s does not open with the login password yet: %s", shortRepoName(r.Repo), scrubError(err)) //nolint:gosec // G706: the name is shortened and the error scrubbed
		}
	}
	return nil
}

func (s *Service) passwordKeysByRepo() (map[string]store.PasswordKey, error) {
	rows, err := s.store.PasswordKeys()
	if err != nil {
		return nil, err
	}
	out := make(map[string]store.PasswordKey, len(rows))
	for _, k := range rows {
		out[k.Repo] = k
	}
	return out, nil
}

// addPasswordKey has password open the repository of r and no older one,
// where its server lets go of the older key. The place stays unsettled when
// current ends meanwhile, since mark can then stand for a newer password.
func (s *Service) addPasswordKey(ctx context.Context, eng sharedEngine, r RepoMode, password, mark string, current func() bool) error {
	keys, err := s.keysOf(ctx, eng, r)
	if err != nil {
		return err
	}
	want := serverKeys{SealingKey: s.cfg.AppKey}
	if want.BackupKey, err = s.backupKey(); err != nil {
		return err
	}
	if err := s.store.SavePasswordKey(store.PasswordKey{Repo: r.Repo, State: store.PasswordKeyUnsettled, At: time.Now().Unix()}); err != nil {
		return err
	}
	ours := s.passwordKeysIn(keys)
	at := slices.IndexFunc(ours, func(k restic.Key) bool {
		found, ok := unlockServerKeys(k.UserName, password)
		return ok && found == want
	})
	if at < 0 {
		if len(keys) >= maxRepoKeys {
			return fmt.Errorf("it has %d keys already", len(keys))
		}
		user, err := want.lock(password)
		if err != nil {
			return err
		}
		kctx, cancel := context.WithTimeout(ctx, passwordKeyChange)
		err = eng.AddKey(kctx, r.Repo, r.Mode, password, s.resticHost(), user)
		cancel()
		if err != nil {
			return err
		}
		if keys, err = s.keysOf(ctx, eng, r); err != nil {
			return err
		}
		ours = s.passwordKeysIn(keys)
		if at = slices.IndexFunc(ours, func(k restic.Key) bool { return k.UserName == user }); at < 0 {
			return errors.New("the key was added and is not listed")
		}
	}
	row := store.PasswordKey{Repo: r.Repo, KeyID: ours[at].ID, State: store.PasswordKeyHeld, Mark: mark, At: time.Now().Unix()}
	if s.removeKeys(ctx, eng, r, slices.Delete(ours, at, at+1)) > 0 {
		row.State = store.PasswordKeyOlder
	}
	if !current() {
		return nil
	}
	return s.store.SavePasswordKey(row)
}

// keysOf lists the keys of a repository. A remote that refused its sign-in is
// left alone, as every run leaves it.
func (s *Service) keysOf(ctx context.Context, eng sharedEngine, r RepoMode) ([]restic.Key, error) {
	if remote := remoteOfRcloneRepo(r.Repo); remote != "" && s.restingSignIns.resting(remote, time.Now()) {
		return nil, errSignInResting{remote: remote}
	}
	ctx, cancel := context.WithTimeout(ctx, passwordKeyListing)
	defer cancel()
	return eng.Keys(ctx, r.Repo, r.Mode)
}

// passwordKeysIn picks the keys this server added for a login password.
func (s *Service) passwordKeysIn(keys []restic.Key) []restic.Key {
	var ours []restic.Key
	for _, k := range keys {
		if k.HostName == s.resticHost() && strings.HasPrefix(k.UserName, passwordKeyUser) {
			ours = append(ours, k)
		}
	}
	return ours
}

// removeKeys takes keys out of a repository and returns how many stay. An
// append-only one is not asked, since it refuses.
func (s *Service) removeKeys(ctx context.Context, eng sharedEngine, r RepoMode, keys []restic.Key) (left int) {
	if r.AppendOnly {
		return len(keys)
	}
	for _, k := range keys {
		kctx, cancel := context.WithTimeout(ctx, passwordKeyChange)
		err := eng.RemoveKey(kctx, r.Repo, r.Mode, k.ID)
		cancel()
		if err != nil {
			left++
			log.Printf("api: %s keeps the key of an older login password: %s", shortRepoName(r.Repo), scrubError(err)) //nolint:gosec // G706: the name is shortened and the error scrubbed
		}
	}
	return left
}

// removeUnwantedPasswordKeys takes the keys back in the background when no
// login password is to open the backups any more.
func (s *Service) removeUnwantedPasswordKeys() {
	opens, err := s.passwordOpens()
	if err != nil || opens != "" {
		return
	}
	if rows, err := s.store.PasswordKeys(); err != nil || len(rows) == 0 {
		return
	}
	s.workOnPasswordKeys(func() { s.tidyPasswordKeys(s.StopContext()) })
}

// workOnPasswordKeys runs work in the background, and the card says so
// meanwhile.
func (s *Service) workOnPasswordKeys(work func()) {
	s.passwordKeyJobs.Add(1)
	s.passwordKeyWork.Go(func() {
		defer s.passwordKeyJobs.Add(-1)
		work()
	})
}

// StartPasswordKeys keeps trying the places where a key of a login password
// could not be removed, until the service stops.
func (s *Service) StartPasswordKeys() {
	go func() {
		ctx := s.StopContext()
		tick := time.NewTicker(passwordKeysEvery)
		defer tick.Stop()
		for {
			s.tidyPasswordKeys(ctx)
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}()
}

func (s *Service) tidyPasswordKeys(ctx context.Context) {
	s.passwordKeyMu.Lock()
	defer s.passwordKeyMu.Unlock()
	s.tidyPasswordKeysLocked(ctx)
}

// tidyPasswordKeysLocked removes what no login password needs. While one is to
// open the backups, that is the keys older passwords still have beside it,
// otherwise all of them. The caller holds passwordKeyMu.
func (s *Service) tidyPasswordKeysLocked(ctx context.Context) {
	opens, err := s.passwordOpens()
	if err != nil {
		log.Printf("api: the keys of the login password: %v", err)
		return
	}
	rows, err := s.store.PasswordKeys()
	if err != nil {
		log.Printf("api: the keys of the login password: %v", err)
		return
	}
	for _, row := range rows {
		if opens != "" && (row.State != store.PasswordKeyOlder || row.Mark != opens) {
			continue
		}
		if now, err := s.passwordOpens(); err != nil || now != opens || ctx.Err() != nil {
			return
		}
		if err := s.tidyPasswordKey(ctx, row, opens != ""); err != nil {
			log.Printf("api: %s may still open with a login password that is gone: %s", shortRepoName(row.Repo), scrubError(err)) //nolint:gosec // G706: the name is shortened and the error scrubbed
		}
	}
}

// tidyPasswordKey removes the keys of login passwords from one repository, all
// but the one row names when that is to stay.
func (s *Service) tidyPasswordKey(ctx context.Context, row store.PasswordKey, stays bool) error {
	r, known, err := s.repoOfPasswordKey(row.Repo)
	if err != nil {
		return err
	}
	if r.AppendOnly {
		if row.State == store.PasswordKeyOlder {
			return nil
		}
		row.State = store.PasswordKeyOlder
		return s.store.SavePasswordKey(row)
	}
	if !restic.IsRemoteRepo(row.Repo) && localRepoMissing(row.Repo) && (!s.repoEstablished(row.Repo) || s.destinationMounted(row.Repo)) {
		return s.store.ForgetPasswordKey(row.Repo)
	}
	if !stays {
		row.State, row.Mark = store.PasswordKeyUnsettled, ""
		if err := s.store.SavePasswordKey(row); err != nil {
			return err
		}
	}
	eng, err := s.sharedEngine()
	if err != nil {
		return err
	}
	keys, err := s.keysOf(ctx, eng, r)
	if err != nil {
		if !known {
			return errors.Join(err, s.store.ForgetPasswordKey(row.Repo))
		}
		return err
	}
	unwanted := slices.DeleteFunc(s.passwordKeysIn(keys), func(k restic.Key) bool { return stays && k.ID == row.KeyID })
	switch left := s.removeKeys(ctx, eng, r, unwanted); {
	case left > 0:
		return nil
	case stays:
		row.State, row.At = store.PasswordKeyHeld, time.Now().Unix()
		return s.store.SavePasswordKey(row)
	}
	return s.store.ForgetPasswordKey(row.Repo)
}

// repoOfPasswordKey is how a repository with a password's key opens. known is
// false for one the settings name no more, which is tried once with the
// default sign-in. Every such repository is under the backup password, even
// after encryption was switched off for new ones.
func (s *Service) repoOfPasswordKey(repo string) (r RepoMode, known bool, err error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return RepoMode{}, false, err
	}
	repos, err := s.OwnRepos()
	if err != nil {
		return RepoMode{}, false, err
	}
	targets, err := s.store.ListOffsiteTargets()
	if err != nil {
		return RepoMode{}, false, err
	}
	for _, t := range targets {
		if loc, err := s.resolveRepo(t.Repo); err == nil {
			repos = append(repos, RepoMode{Repo: loc, Mode: s.offsiteModeForTarget(settings, t), AppendOnly: t.Immutable})
		}
	}
	if named, ok := s.namedRepoForLocation(repo); ok {
		repos = append(repos, RepoMode{Repo: repo, Mode: s.primaryModeFor(settings, "", repo), AppendOnly: named.Immutable})
	}
	r = RepoMode{Repo: repo, Mode: s.ModeFor(settings)}
	if at := slices.IndexFunc(repos, func(o RepoMode) bool { return o.Repo == repo }); at >= 0 {
		r, known = repos[at], true
	}
	r.Mode.Encrypted, r.Mode.Password = true, s.backupPassword()
	return r, known, nil
}

// passwordKeyView is what the encryption card shows of the keys the login
// password has.
type passwordKeyView struct {
	// On is the setting, Busy a change of the keys that is under way, TooShort
	// a password that opens no backup because of its length.
	On       bool               `json:"on"`
	Busy     bool               `json:"busy"`
	TooShort bool               `json:"tooShort"`
	Places   []passwordKeyPlace `json:"places"`
}

// passwordKeyPlace is a storage location. State is held, older where an older
// password opens it too, waiting where the password does not open it yet, or
// removal where a key is still to be removed.
type passwordKeyPlace struct {
	Location string `json:"location"`
	State    string `json:"state"`
}

func (s *Service) passwordKeyState() (passwordKeyView, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return passwordKeyView{}, err
	}
	view := passwordKeyView{On: settings.PasswordOpensBackups, Busy: s.passwordKeyJobs.Load() > 0, Places: []passwordKeyPlace{}}
	mark, err := s.passwordMark()
	if err != nil {
		return passwordKeyView{}, err
	}
	short, err := s.store.ShortPassword()
	if err != nil {
		return passwordKeyView{}, err
	}
	view.TooShort = view.On && mark != "" && mark == short

	states, err := s.passwordKeyStates()
	if err != nil || len(states) == 0 {
		return view, err
	}
	locations, err := s.StorageLocations()
	if err != nil {
		return passwordKeyView{}, err
	}
	at := map[string]int{}
	for _, r := range states {
		key, name := r.Repo, scrubRepoLocation(s.toHostPath(r.Repo))
		if i := slices.IndexFunc(locations, func(l storageLocation) bool { return slices.Contains(l.repos, r.Repo) }); i >= 0 {
			key, name = locations[i].ID, locations[i].Name
		}
		if i, seen := at[key]; !seen {
			at[key] = len(view.Places)
			view.Places = append(view.Places, passwordKeyPlace{Location: name, State: r.State})
		} else if passwordKeyRank[r.State] > passwordKeyRank[view.Places[i].State] {
			view.Places[i].State = r.State
		}
	}
	return view, nil
}

// passwordKeyStates says per repository what became of the password's key. A
// place without a row for the present password waits for it.
func (s *Service) passwordKeyStates() ([]store.PasswordKey, error) {
	opens, err := s.passwordOpens()
	if err != nil {
		return nil, err
	}
	if opens == "" {
		rows, err := s.store.PasswordKeys()
		for i := range rows {
			if rows[i].State != store.PasswordKeyOlder {
				rows[i].State = passwordKeyRemoval
			}
		}
		return rows, err
	}
	places, err := s.passwordPlaces()
	if err != nil {
		return nil, err
	}
	known, err := s.passwordKeysByRepo()
	if err != nil {
		return nil, err
	}
	out := make([]store.PasswordKey, len(places))
	for i, r := range places {
		out[i] = store.PasswordKey{Repo: r.Repo, State: passwordKeyWaiting}
		if row := known[r.Repo]; row.Mark == opens {
			out[i].State = row.State
		}
	}
	return out, nil
}
